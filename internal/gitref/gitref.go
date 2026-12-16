// SPDX-License-Identifier: Apache-2.0

package gitref

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	maxParentWalk   = 32
	maxGitMetaBytes = 4096
	maxHeadBytes    = 512
	maxPackedBytes  = 8 * 1024 * 1024
)

type Ref struct {
	Found       bool   `json:"found"`
	RepoRoot    string `json:"repoRoot,omitempty"`
	GitDir      string `json:"gitDir,omitempty"`
	CommonDir   string `json:"commonDir,omitempty"`
	Branch      string `json:"branch,omitempty"`
	HeadSHA     string `json:"headSha,omitempty"`
	HeadMtimeMs int64  `json:"headMtimeMs,omitempty"`
	IsDetached  bool   `json:"isDetached,omitempty"`
	IsWorktree  bool   `json:"isWorktree,omitempty"`
}

func (r Ref) PredatesSessionUpdate(sessionUpdatedAtMs int64) bool {
	return r.Found && r.Branch != "" && r.HeadMtimeMs > 0 && sessionUpdatedAtMs >= r.HeadMtimeMs
}

func Resolve(cwd string) Ref {
	trimmed := strings.TrimSpace(cwd)
	if trimmed == "" {
		return Ref{}
	}
	absDir, err := filepath.Abs(trimmed)
	if err != nil {
		return Ref{}
	}

	dir := filepath.Clean(absDir)
	var repoRoot string
	var dotStat os.FileInfo
	for depth := 0; depth < maxParentWalk; depth++ {
		st, statErr := os.Stat(filepath.Join(dir, ".git"))
		if statErr == nil {
			repoRoot = dir
			dotStat = st
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if repoRoot == "" || dotStat == nil {
		return Ref{}
	}

	dotGit := filepath.Join(repoRoot, ".git")
	var gitDir string
	isWorktree := false

	if dotStat.IsDir() {
		gitDir = dotGit
	} else if dotStat.Mode().IsRegular() && dotStat.Size() > 0 && dotStat.Size() < maxGitMetaBytes {
		raw, rerr := readBoundedFile(dotGit, maxGitMetaBytes)
		if rerr != nil {
			return Ref{}
		}
		firstLine := strings.TrimSpace(firstLineOf(string(raw)))
		if !strings.HasPrefix(firstLine, "gitdir:") {
			return Ref{}
		}
		target := strings.TrimSpace(strings.TrimPrefix(firstLine, "gitdir:"))
		if target == "" {
			return Ref{}
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(repoRoot, target)
		}
		gitDir = filepath.Clean(target)
		if stGit, serr := os.Stat(gitDir); serr != nil || !stGit.IsDir() {
			return Ref{}
		}
		isWorktree = true
	} else {
		return Ref{}
	}

	commonDir := resolveCommonDir(gitDir)
	headPath := filepath.Join(gitDir, "HEAD")
	headSt, err := os.Stat(headPath)
	if err != nil || !headSt.Mode().IsRegular() || headSt.Size() <= 0 || headSt.Size() >= maxHeadBytes {
		return Ref{}
	}
	headMtimeMs := headSt.ModTime().UnixMilli()

	rawHead, err := readBoundedFile(headPath, maxHeadBytes)
	if err != nil {
		return Ref{}
	}
	headContent := strings.TrimSpace(firstLineOf(string(rawHead)))
	if headContent == "" {
		return Ref{}
	}

	if strings.HasPrefix(headContent, "ref:") {
		refName := strings.TrimSpace(strings.TrimPrefix(headContent, "ref:"))
		if !isSafeRefName(refName) {
			return Ref{}
		}
		branch := strings.TrimPrefix(refName, "refs/heads/")
		if branch == "" {
			return Ref{}
		}
		fullSHA := resolveRefSHA(gitDir, commonDir, refName, 0)
		shortSHA := ""
		if len(fullSHA) >= 12 {
			shortSHA = fullSHA[:12]
		}
		return Ref{
			Found:       true,
			RepoRoot:    repoRoot,
			GitDir:      gitDir,
			CommonDir:   commonDir,
			Branch:      branch,
			HeadSHA:     shortSHA,
			HeadMtimeMs: headMtimeMs,
			IsWorktree:  isWorktree,
		}
	}

	if isHexSHA(headContent) {
		sha := strings.ToLower(headContent)
		return Ref{
			Found:       true,
			RepoRoot:    repoRoot,
			GitDir:      gitDir,
			CommonDir:   commonDir,
			Branch:      "detached@" + sha[:8],
			HeadSHA:     sha[:12],
			HeadMtimeMs: headMtimeMs,
			IsDetached:  true,
			IsWorktree:  isWorktree,
		}
	}

	return Ref{}
}

func CountBranchCommits(ctx context.Context, repoRoot, branch string, timeout time.Duration) (count int, aheadOfBase bool, ok bool) {
	root := strings.TrimSpace(repoRoot)
	br := strings.TrimSpace(branch)
	if root == "" || br == "" || strings.HasPrefix(br, "detached@") || strings.HasPrefix(br, "-") || !isSafeRefName(br) {
		return 0, false, false
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 {
		timeout = 600 * time.Millisecond
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ref := Resolve(root)
	if ref.Found {
		root = ref.RepoRoot
	}

	if baseRef := detectDistinctBaseRef(ref.GitDir, ref.CommonDir, br); baseRef != "" {
		if n, revOK := gitRevListCount(runCtx, root, baseRef+".."+br); revOK && n > 0 {
			return n, true, true
		}
	}

	if n, revOK := gitRevListCount(runCtx, root, br); revOK {
		return n, false, true
	}
	return 0, false, false
}

func gitRevListCount(ctx context.Context, repoRoot, revSpec string) (int, bool) {
	cmd := exec.CommandContext(ctx, "git", "-C", repoRoot, "rev-list", "--count", revSpec)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func detectDistinctBaseRef(gitDir, commonDir, branch string) string {
	if gitDir == "" {
		return ""
	}
	type candidate struct {
		fullRef   string
		shortName string
	}
	var cands []candidate

	if sym := readSymbolicRef(gitDir, commonDir, "refs/remotes/origin/HEAD"); sym != "" && isSafeRefName(sym) {
		short := strings.TrimPrefix(sym, "refs/remotes/")
		short = strings.TrimPrefix(short, "refs/heads/")
		cands = append(cands, candidate{fullRef: sym, shortName: short})
	}
	cands = append(cands,
		candidate{fullRef: "refs/remotes/origin/main", shortName: "origin/main"},
		candidate{fullRef: "refs/heads/main", shortName: "main"},
		candidate{fullRef: "refs/remotes/origin/master", shortName: "origin/master"},
		candidate{fullRef: "refs/heads/master", shortName: "master"},
	)

	seen := make(map[string]bool, len(cands))
	for _, c := range cands {
		if seen[c.fullRef] {
			continue
		}
		seen[c.fullRef] = true
		if c.shortName == branch || c.fullRef == "refs/heads/"+branch || c.fullRef == branch {
			continue
		}
		if resolveRefSHA(gitDir, commonDir, c.fullRef, 0) != "" {
			return c.shortName
		}
	}
	return ""
}

func readSymbolicRef(gitDir, commonDir, refName string) string {
	for _, base := range []string{gitDir, commonDir} {
		if base == "" {
			continue
		}
		raw, err := readBoundedFile(filepath.Join(base, filepath.FromSlash(refName)), maxHeadBytes)
		if err != nil {
			continue
		}
		line := strings.TrimSpace(firstLineOf(string(raw)))
		if strings.HasPrefix(line, "ref:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "ref:"))
		}
	}
	return ""
}

func resolveCommonDir(gitDir string) string {
	commonFile := filepath.Join(gitDir, "commondir")
	st, err := os.Stat(commonFile)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() >= maxGitMetaBytes {
		return gitDir
	}
	raw, err := readBoundedFile(commonFile, maxGitMetaBytes)
	if err != nil {
		return gitDir
	}
	rel := strings.TrimSpace(firstLineOf(string(raw)))
	if rel == "" {
		return gitDir
	}
	if !filepath.IsAbs(rel) {
		rel = filepath.Join(gitDir, rel)
	}
	cand := filepath.Clean(rel)
	if stCand, serr := os.Stat(cand); serr == nil && stCand.IsDir() {
		return cand
	}
	return gitDir
}

func resolveRefSHA(gitDir, commonDir, refName string, depth int) string {
	if depth > 4 || !isSafeRefName(refName) {
		return ""
	}
	relPath := filepath.FromSlash(refName)
	for i, base := range []string{gitDir, commonDir} {
		if base == "" || (i == 1 && commonDir == gitDir) {
			continue
		}
		raw, err := readBoundedFile(filepath.Join(base, relPath), maxHeadBytes)
		if err != nil {
			continue
		}
		val := strings.TrimSpace(firstLineOf(string(raw)))
		if strings.HasPrefix(val, "ref:") {
			nextRef := strings.TrimSpace(strings.TrimPrefix(val, "ref:"))
			return resolveRefSHA(gitDir, commonDir, nextRef, depth+1)
		}
		if isHexSHA(val) {
			return strings.ToLower(val)
		}
	}
	if commonDir == "" {
		return ""
	}
	return lookupPackedRef(filepath.Join(commonDir, "packed-refs"), refName)
}

func lookupPackedRef(packedPath, refName string) string {
	st, err := os.Stat(packedPath)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > maxPackedBytes {
		return ""
	}
	f, err := os.Open(packedPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] == '#' || line[0] == '^' {
			continue
		}
		sp := bytes.IndexByte(line, ' ')
		if sp <= 0 {
			continue
		}
		shaBytes := line[:sp]
		nameBytes := bytes.TrimSpace(line[sp+1:])
		if string(nameBytes) == refName && isHexSHABytes(shaBytes) {
			return strings.ToLower(string(shaBytes))
		}
	}
	return ""
}

func readBoundedFile(path string, maxBytes int64) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() >= maxBytes {
		if err != nil {
			return nil, err
		}
		return nil, os.ErrInvalid
	}
	return os.ReadFile(path)
}

func firstLineOf(s string) string {
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		s = s[:nl]
	}
	return strings.TrimRight(s, "\r")
}

func isSafeRefName(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "-") || strings.Contains(ref, "..") {
		return false
	}
	return !strings.ContainsAny(ref, "\\\x00 \t\r\n")
}

func isHexSHA(s string) bool {
	return isHexSHABytes([]byte(s))
}

func isHexSHABytes(b []byte) bool {
	if len(b) != 40 && len(b) != 64 {
		return false
	}
	for _, c := range b {
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}
