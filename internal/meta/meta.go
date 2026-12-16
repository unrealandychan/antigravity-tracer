// SPDX-License-Identifier: Apache-2.0

package meta

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	ServiceName    = "antigravity-tracer"
	Version        = "1.0.0"
	MaxEventsBytes = 2 * 1024 * 1024
)

var semverRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$`)

type Semver struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
}

var (
	pluginRootOnce   sync.Once
	cachedPluginRoot string

	diskVerMu       sync.Mutex
	cachedDiskMtime int64 = -1
	cachedDiskVer         = Version

	migMu              sync.Mutex
	checkedMigEnvCache = make(map[string]bool)
)

// ResolvePluginRoot locates the plugin root directory containing plugin.json.
func ResolvePluginRoot() string {
	if env := strings.TrimSpace(os.Getenv("TRACER_PLUGIN_ROOT")); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs
		}
	}
	pluginRootOnce.Do(func() {
		if exe, err := os.Executable(); err == nil {
			if realExe, err := filepath.EvalSymlinks(exe); err == nil {
				exe = realExe
			}
			// Typically <root>/bin/tracer-core -> parent of parent is <root>
			cand := filepath.Clean(filepath.Join(filepath.Dir(exe), ".."))
			if fileExists(filepath.Join(cand, "plugin.json")) {
				cachedPluginRoot = cand
				return
			}
		}
		if wd, err := os.Getwd(); err == nil {
			dir := wd
			for i := 0; i < 5; i++ {
				if fileExists(filepath.Join(dir, "plugin.json")) {
					cachedPluginRoot = dir
					return
				}
				parent := filepath.Dir(dir)
				if parent == dir {
					break
				}
				dir = parent
			}
		}
		home, _ := os.UserHomeDir()
		if home != "" {
			def := filepath.Join(home, ".gemini", "config", "plugins", "antigravity-tracer")
			if fileExists(filepath.Join(def, "plugin.json")) {
				cachedPluginRoot = def
				return
			}
		}
		cachedPluginRoot = "."
	})
	return cachedPluginRoot
}

// ReadVersionAtRoot reads plugin.json version from an explicit plugin root directory.
func ReadVersionAtRoot(pluginRoot string) string {
	manifestPath := filepath.Join(pluginRoot, "plugin.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return Version
	}
	var doc struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &doc); err == nil && strings.TrimSpace(doc.Version) != "" {
		return strings.TrimSpace(doc.Version)
	}
	return Version
}

// ReadDiskVersion returns the mtime-cached plugin.json version from ResolvePluginRoot().
func ReadDiskVersion() string {
	root := ResolvePluginRoot()
	manifestPath := filepath.Join(root, "plugin.json")
	st, err := os.Stat(manifestPath)
	if err != nil {
		return cachedDiskVer
	}
	mtime := st.ModTime().UnixNano()
	diskVerMu.Lock()
	defer diskVerMu.Unlock()
	if mtime != cachedDiskMtime {
		cachedDiskVer = ReadVersionAtRoot(root)
		cachedDiskMtime = mtime
	}
	return cachedDiskVer
}

func ParseSemver(raw string) (Semver, bool) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(strings.TrimPrefix(cleaned, "v"), "V")
	m := semverRe.FindStringSubmatch(cleaned)
	if m == nil {
		return Semver{}, false
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	pat, _ := strconv.Atoi(m[3])
	return Semver{
		Major:      maj,
		Minor:      min,
		Patch:      pat,
		Prerelease: m[4],
	}, true
}

func CompareSemver(a, b string) int {
	pa, oka := ParseSemver(a)
	pb, okb := ParseSemver(b)
	if !oka && !okb {
		return strings.Compare(a, b)
	}
	if !oka {
		return -1
	}
	if !okb {
		return 1
	}
	if pa.Major != pb.Major {
		if pa.Major > pb.Major {
			return 1
		}
		return -1
	}
	if pa.Minor != pb.Minor {
		if pa.Minor > pb.Minor {
			return 1
		}
		return -1
	}
	if pa.Patch != pb.Patch {
		if pa.Patch > pb.Patch {
			return 1
		}
		return -1
	}
	if pa.Prerelease == "" && pb.Prerelease != "" {
		return 1
	}
	if pa.Prerelease != "" && pb.Prerelease == "" {
		return -1
	}
	return strings.Compare(pa.Prerelease, pb.Prerelease)
}

func EnsureDataDir(dirPath string) (string, error) {
	if err := os.MkdirAll(dirPath, 0o700); err != nil {
		return dirPath, err
	}
	_ = os.Chmod(dirPath, 0o700)
	return dirPath, nil
}

// AtomicWriteFile writes content atomically via temp file + rename (0600),
// with graceful in-place fallback for bind-mounted files inside Linux sandboxes (EBUSY/EXDEV/EPERM).
func AtomicWriteFile(filePath string, content []byte, mode os.FileMode) error {
	if mode == 0 {
		mode = 0o600
	}
	if _, err := EnsureDataDir(filepath.Dir(filePath)); err != nil {
		return err
	}
	tmpPath := fmt.Sprintf("%s.%d.%d.%06x.tmp", filePath, os.Getpid(), time.Now().UnixNano(), rand.Intn(0xffffff))
	if err := os.WriteFile(tmpPath, content, mode); err != nil {
		return err
	}
	_ = os.Chmod(tmpPath, mode)
	if err := os.Rename(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		var errno syscall.Errno
		if errors.As(err, &errno) && (errno == syscall.EBUSY || errno == syscall.EXDEV || errno == syscall.EPERM) {
			if werr := os.WriteFile(filePath, content, mode); werr != nil {
				return werr
			}
			_ = os.Chmod(filePath, mode)
			return nil
		}
		return err
	}
	return nil
}

type eventLineEntry struct {
	line   string
	convID string
	tsMs   int64
	idx    int
}

// CompactEventLines retains the latest metadata anchor per conversationId plus newest tail lines under maxBytes.
func CompactEventLines(rawLines []string, maxBytes int) string {
	if maxBytes <= 0 {
		maxBytes = MaxEventsBytes
	}
	entries := make([]eventLineEntry, 0, len(rawLines))
	latestIdxByConv := make(map[string]int)
	latestCwdIdxByConv := make(map[string]int)

	for _, rawLine := range rawLines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			continue
		}
		var parsed struct {
			TS             string `json:"ts"`
			ConversationID string `json:"conversationId"`
			Cwd            string `json:"cwd"`
		}
		if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
			continue
		}
		var tsMs int64
		if parsed.TS != "" {
			if t, err := time.Parse(time.RFC3339Nano, parsed.TS); err == nil {
				tsMs = t.UnixMilli()
			}
		}
		idx := len(entries)
		entries = append(entries, eventLineEntry{
			line:   trimmed,
			convID: parsed.ConversationID,
			tsMs:   tsMs,
			idx:    idx,
		})
		if parsed.ConversationID != "" {
			prevIdx, exists := latestIdxByConv[parsed.ConversationID]
			if !exists || tsMs >= entries[prevIdx].tsMs {
				latestIdxByConv[parsed.ConversationID] = idx
			}
			if strings.TrimSpace(parsed.Cwd) != "" {
				prevCwdIdx, cwdExists := latestCwdIdxByConv[parsed.ConversationID]
				if !cwdExists || tsMs >= entries[prevCwdIdx].tsMs {
					latestCwdIdxByConv[parsed.ConversationID] = idx
				}
			}
		}
	}

	if len(entries) == 0 {
		return ""
	}

	var fullBuilder strings.Builder
	for _, e := range entries {
		fullBuilder.WriteString(e.line)
		fullBuilder.WriteByte('\n')
	}
	if fullBuilder.Len() <= maxBytes {
		return fullBuilder.String()
	}

	keepIndices := make(map[int]bool, len(latestIdxByConv)*2)
	anchorBytes := 0
	for _, idx := range latestCwdIdxByConv {
		keepIndices[idx] = true
		anchorBytes += len(entries[idx].line) + 1
	}
	for _, idx := range latestIdxByConv {
		if !keepIndices[idx] {
			keepIndices[idx] = true
			anchorBytes += len(entries[idx].line) + 1
		}
	}

	budgetForTail := maxBytes - anchorBytes
	if budgetForTail < maxBytes/4 {
		budgetForTail = maxBytes / 4
	}
	tailBytes := 0
	for i := len(entries) - 1; i >= 0; i-- {
		if keepIndices[i] {
			continue
		}
		lineBytes := len(entries[i].line) + 1
		if tailBytes+lineBytes > budgetForTail {
			break
		}
		keepIndices[i] = true
		tailBytes += lineBytes
	}

	orderedIndices := make([]int, 0, len(keepIndices))
	for idx := range keepIndices {
		orderedIndices = append(orderedIndices, idx)
	}
	sort.Ints(orderedIndices)

	for len(orderedIndices) > 1 {
		totalLen := 0
		for _, idx := range orderedIndices {
			totalLen += len(entries[idx].line) + 1
		}
		if totalLen <= maxBytes {
			break
		}
		orderedIndices = orderedIndices[1:]
	}

	var out strings.Builder
	for _, idx := range orderedIndices {
		out.WriteString(entries[idx].line)
		out.WriteByte('\n')
	}
	return out.String()
}

func collectLegacyCandidateDirs(targetDir string) []string {
	resolvedTarget, _ := filepath.Abs(targetDir)
	rawCandidates := []string{
		os.Getenv("TRACER_LEGACY_DATA_DIR"),
		os.Getenv("PLUGIN_DATA"),
		os.Getenv("ANTIGRAVITY_EXECUTABLE_DATA_DIR"),
	}
	seen := make(map[string]bool)
	var unique []string
	for _, raw := range rawCandidates {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		resolved, err := filepath.Abs(trimmed)
		if err != nil || resolved == resolvedTarget || seen[resolved] {
			continue
		}
		if dirExists(resolved) {
			seen[resolved] = true
			unique = append(unique, resolved)
		}
	}
	return unique
}

func MigrateLegacyDataDir(targetDir string) error {
	resolvedTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return err
	}
	if _, err := EnsureDataDir(resolvedTarget); err != nil {
		return err
	}
	markerPath := filepath.Join(resolvedTarget, "migration-v0.3.json")
	if fileExists(markerPath) {
		return nil
	}

	candidates := collectLegacyCandidateDirs(resolvedTarget)
	if len(candidates) == 0 {
		// Return without writing marker so later calls WITH TRACER_LEGACY_DATA_DIR still migrate.
		return nil
	}

	var copiedConfigs []string
	for _, cfgName := range []string{"pricing.json", "budgets.json"} {
		dstPath := filepath.Join(resolvedTarget, cfgName)
		var newestSrc string
		var newestMtime int64 = -1
		for _, srcDir := range candidates {
			srcPath := filepath.Join(srcDir, cfgName)
			if st, err := os.Stat(srcPath); err == nil && !st.IsDir() {
				if st.ModTime().UnixNano() > newestMtime {
					newestMtime = st.ModTime().UnixNano()
					newestSrc = srcPath
				}
			}
		}
		if newestSrc == "" {
			continue
		}
		shouldCopy := !fileExists(dstPath)
		if !shouldCopy {
			if dstSt, err := os.Stat(dstPath); err == nil && newestMtime > dstSt.ModTime().UnixNano() {
				shouldCopy = true
			}
		}
		if shouldCopy {
			if content, err := os.ReadFile(newestSrc); err == nil && json.Valid(content) {
				if AtomicWriteFile(dstPath, content, 0o600) == nil {
					copiedConfigs = append(copiedConfigs, cfgName)
				}
			}
		}
	}

	mergedEventsCount := 0
	var legacyEvents []string
	for _, dir := range candidates {
		evPath := filepath.Join(dir, "events.jsonl")
		if fileExists(evPath) {
			legacyEvents = append(legacyEvents, evPath)
		}
	}
	if len(legacyEvents) > 0 {
		dstEvents := filepath.Join(resolvedTarget, "events.jsonl")
		seenLines := make(map[string]bool)
		type timedLine struct {
			line string
			tsMs int64
			seq  int
		}
		var records []timedLine
		seq := 0
		collect := func(p string) {
			raw, err := os.ReadFile(p)
			if err != nil {
				return
			}
			for _, line := range strings.Split(string(raw), "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || seenLines[trimmed] {
					continue
				}
				var obj struct {
					TS string `json:"ts"`
				}
				if json.Unmarshal([]byte(trimmed), &obj) != nil {
					continue
				}
				seenLines[trimmed] = true
				var tsMs int64
				if obj.TS != "" {
					if t, err := time.Parse(time.RFC3339Nano, obj.TS); err == nil {
						tsMs = t.UnixMilli()
					}
				}
				records = append(records, timedLine{line: trimmed, tsMs: tsMs, seq: seq})
				seq++
			}
		}
		for _, src := range legacyEvents {
			collect(src)
		}
		if fileExists(dstEvents) {
			collect(dstEvents)
		}
		if len(records) > 0 {
			sort.Slice(records, func(i, j int) bool {
				if records[i].tsMs != records[j].tsMs {
					return records[i].tsMs < records[j].tsMs
				}
				return records[i].seq < records[j].seq
			})
			lines := make([]string, len(records))
			for i, r := range records {
				lines[i] = r.line
			}
			compacted := CompactEventLines(lines, MaxEventsBytes)
			if compacted != "" {
				_ = AtomicWriteFile(dstEvents, []byte(compacted), 0o600)
				mergedEventsCount = len(records)
			}
		}
	}

	marker := map[string]any{
		"version":           Version,
		"migratedAt":        time.Now().UTC().Format(time.RFC3339Nano),
		"migratedSources":   candidates,
		"copiedConfigs":     copiedConfigs,
		"mergedEventsCount": mergedEventsCount,
	}
	if b, err := json.MarshalIndent(marker, "", "  "); err == nil {
		_ = AtomicWriteFile(markerPath, b, 0o600)
	}
	return nil
}

// ResolveDataDir returns the unified Tracer data directory (running non-destructive migration unless skipMigration is true).
func ResolveDataDir(skipMigration bool) string {
	var targetDir string
	envDir := strings.TrimSpace(os.Getenv("TRACER_DATA_DIR"))
	if envDir == "" {
		envDir = strings.TrimSpace(os.Getenv("PULSE_DATA_DIR"))
	}
	if envDir != "" {
		abs, err := filepath.Abs(envDir)
		if err == nil {
			targetDir = abs
		} else {
			targetDir = envDir
		}
	} else {
		home, _ := os.UserHomeDir()
		targetDir = filepath.Join(home, ".gemini", "antigravity-tracer-data")
	}
	_, _ = EnsureDataDir(targetDir)

	if !skipMigration {
		envKey := strings.Join([]string{
			targetDir,
			os.Getenv("TRACER_LEGACY_DATA_DIR"),
			os.Getenv("PLUGIN_DATA"),
			os.Getenv("ANTIGRAVITY_EXECUTABLE_DATA_DIR"),
		}, "|")
		migMu.Lock()
		alreadyChecked := checkedMigEnvCache[envKey]
		if !alreadyChecked {
			checkedMigEnvCache[envKey] = true
		}
		migMu.Unlock()
		if !alreadyChecked {
			_ = MigrateLegacyDataDir(targetDir)
		}
	}
	return targetDir
}

// ResetMigrationCacheForTests clears the in-process migration check set during unit tests.
func ResetMigrationCacheForTests() {
	migMu.Lock()
	checkedMigEnvCache = make(map[string]bool)
	migMu.Unlock()
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
