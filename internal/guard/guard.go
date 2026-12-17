// SPDX-License-Identifier: Apache-2.0

package guard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/gitref"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

const (
	DefaultCliffWarnTokens    int64 = 170_000
	DefaultLargeFileWarnKB    int   = 40
	coldCacheCompactMinTokens int64 = 120_000
	coldCacheIdleThresholdMs  int64 = 5 * 60 * 1000
	maxHookStdinBytes               = 256 * 1024
	watermarkSchemaVersion          = 2
)

var (
	modelSettingRe = regexp.MustCompile(`(?i)changed setting ` + "`Model Selection`" + ` from [^\n]+? to ([^\n.]+)\.`)
	slugStripRe    = regexp.MustCompile(`[^a-z0-9._-]`)
	convIDTokenRe  = regexp.MustCompile(`(?i)\\?"conversationId\\?"\s*:\s*\\?"([A-Za-z0-9._-]{3,128})\\?"`)
)

type SaveBudgetPayload struct {
	Reset                bool     `json:"reset,omitempty"`
	Enabled              *bool    `json:"enabled,omitempty"`
	MaxSessionUSD        *float64 `json:"maxSessionUsd,omitempty"`
	AskEveryExceededTool *bool    `json:"askEveryExceededTool,omitempty"`
	CliffWarnEnabled     *bool    `json:"cliffWarnEnabled,omitempty"`
	CliffWarnTokens      *int64   `json:"cliffWarnTokens,omitempty"`
	BloatGuardEnabled    *bool    `json:"bloatGuardEnabled,omitempty"`
	LargeFileWarnKB      *int     `json:"largeFileWarnKb,omitempty"`
}

type rawBudgetDisk struct {
	Enabled              *bool    `json:"enabled"`
	MaxSessionUSD        *float64 `json:"maxSessionUsd"`
	AskEveryExceededTool *bool    `json:"askEveryExceededTool"`
	CliffWarnEnabled     *bool    `json:"cliffWarnEnabled"`
	CliffWarnTokens      *int64   `json:"cliffWarnTokens"`
	BloatGuardEnabled    *bool    `json:"bloatGuardEnabled"`
	LargeFileWarnKB      *int     `json:"largeFileWarnKb"`
	UpdatedAt            *string  `json:"updatedAt"`
}

func defaultBudgetConfig() models.BudgetConfig {
	return models.BudgetConfig{
		Enabled:              false,
		MaxSessionUSD:        0,
		AskEveryExceededTool: false,
		CliffWarnEnabled:     false,
		CliffWarnTokens:      DefaultCliffWarnTokens,
		BloatGuardEnabled:    false,
		LargeFileWarnKB:      DefaultLargeFileWarnKB,
		Source:               "default",
	}
}

func loadDiskBudgetConfig(dataDir string, allowHomeFallback bool) models.BudgetConfig {
	cfg := defaultBudgetConfig()
	var candidatePaths []struct {
		path   string
		source string
	}
	if strings.TrimSpace(dataDir) != "" {
		candidatePaths = append(candidatePaths, struct {
			path   string
			source string
		}{
			path:   filepath.Join(dataDir, "budgets.json"),
			source: "file",
		})
	}
	if allowHomeFallback && strings.TrimSpace(os.Getenv("TRACER_DATA_DIR")) == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			candidatePaths = append(candidatePaths, struct {
				path   string
				source string
			}{
				path:   filepath.Join(home, ".gemini", "antigravity", "tracer", "budgets.json"),
				source: "fallback_file",
			})
		}
	}

	for _, cand := range candidatePaths {
		raw, err := os.ReadFile(cand.path)
		if err != nil {
			continue
		}
		var disk rawBudgetDisk
		if json.Unmarshal(raw, &disk) != nil {
			continue
		}
		if disk.Enabled != nil {
			cfg.Enabled = *disk.Enabled
		}
		if disk.MaxSessionUSD != nil {
			cfg.MaxSessionUSD = clampNonNegativeUSD(*disk.MaxSessionUSD)
		}
		if disk.AskEveryExceededTool != nil {
			cfg.AskEveryExceededTool = *disk.AskEveryExceededTool
		}
		if disk.CliffWarnEnabled != nil {
			cfg.CliffWarnEnabled = *disk.CliffWarnEnabled
		}
		if disk.CliffWarnTokens != nil {
			if *disk.CliffWarnTokens > 0 {
				cfg.CliffWarnTokens = *disk.CliffWarnTokens
			} else {
				cfg.CliffWarnTokens = DefaultCliffWarnTokens
			}
		}
		if disk.BloatGuardEnabled != nil {
			cfg.BloatGuardEnabled = *disk.BloatGuardEnabled
		}
		if disk.LargeFileWarnKB != nil {
			if *disk.LargeFileWarnKB > 0 {
				cfg.LargeFileWarnKB = *disk.LargeFileWarnKB
			} else {
				cfg.LargeFileWarnKB = DefaultLargeFileWarnKB
			}
		}
		cfg.UpdatedAt = disk.UpdatedAt
		cfg.Source = cand.source
		break
	}
	return cfg
}

func LoadBudgetConfig(dataDir string) models.BudgetConfig {
	cfg := loadDiskBudgetConfig(dataDir, true)

	if rawMax := strings.TrimSpace(os.Getenv("TRACER_MAX_SESSION_USD")); rawMax != "" {
		if v, err := strconv.ParseFloat(rawMax, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 {
			cfg.Enabled = true
			cfg.MaxSessionUSD = pricing.RoundUSD(v)
			cfg.Source = "env_override"
		}
	}
	if rawCliff := strings.TrimSpace(os.Getenv("TRACER_CLIFF_WARN_TOKENS")); rawCliff != "" {
		if v, err := strconv.ParseInt(rawCliff, 10, 64); err == nil && v > 0 {
			cfg.CliffWarnEnabled = true
			cfg.CliffWarnTokens = v
			cfg.Source = "env_override"
		}
	}
	return cfg
}

func SaveBudgetConfig(dataDir string, payload SaveBudgetPayload) (models.BudgetConfig, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	if _, err := meta.EnsureDataDir(dataDir); err != nil {
		return models.BudgetConfig{}, err
	}
	cfgPath := filepath.Join(dataDir, "budgets.json")
	if payload.Reset {
		_ = os.Remove(cfgPath)
		return LoadBudgetConfig(dataDir), nil
	}

	next := loadDiskBudgetConfig(dataDir, false)
	if payload.MaxSessionUSD != nil {
		v := clampNonNegativeUSD(*payload.MaxSessionUSD)
		next.MaxSessionUSD = v
		if v > 0 && payload.Enabled == nil {
			next.Enabled = true
		}
	}
	if payload.Enabled != nil {
		next.Enabled = *payload.Enabled
	}
	if payload.AskEveryExceededTool != nil {
		next.AskEveryExceededTool = *payload.AskEveryExceededTool
	}
	if payload.CliffWarnTokens != nil {
		if *payload.CliffWarnTokens > 0 {
			next.CliffWarnTokens = *payload.CliffWarnTokens
		} else {
			next.CliffWarnTokens = DefaultCliffWarnTokens
		}
	}
	if payload.CliffWarnEnabled != nil {
		next.CliffWarnEnabled = *payload.CliffWarnEnabled
	}
	if payload.LargeFileWarnKB != nil {
		if *payload.LargeFileWarnKB > 0 {
			next.LargeFileWarnKB = *payload.LargeFileWarnKB
		} else {
			next.LargeFileWarnKB = DefaultLargeFileWarnKB
		}
	}
	if payload.BloatGuardEnabled != nil {
		next.BloatGuardEnabled = *payload.BloatGuardEnabled
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	next.UpdatedAt = &now
	next.Source = ""

	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return models.BudgetConfig{}, err
	}
	if err := meta.AtomicWriteFile(cfgPath, b, 0o600); err != nil {
		return models.BudgetConfig{}, err
	}
	return LoadBudgetConfig(dataDir), nil
}

func AdvanceWatermark(dataDir, convID, transcriptPath, cwd, gitBranch, headSHA, hookModel string) (models.SessionWatermark, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = meta.ResolveDataDir(true)
	}
	cleanID, ok := sanitizeConvID(convID)
	if !ok {
		return models.SessionWatermark{}, errors.New("invalid conversation ID")
	}

	wm, exists := loadRawWatermark(dataDir, cleanID)
	if !exists {
		wm = models.SessionWatermark{
			ConversationID:          cleanID,
			SchemaVersion:           watermarkSchemaVersion,
			LastCliffWarnCompaction: -1,
		}
	} else if wm.SchemaVersion != watermarkSchemaVersion {
		resetWatermarkScanState(&wm)
		wm.SchemaVersion = watermarkSchemaVersion
	}
	if transcriptPath != "" {
		wm.TranscriptPath = transcriptPath
	}
	if cwd != "" {
		wm.Cwd = cwd
	}
	if gitBranch != "" {
		wm.GitBranch = gitBranch
	}
	if headSHA != "" {
		wm.HeadSHA = headSHA
	}
	if hookModel != "" && wm.ActiveModel == "" {
		wm.ActiveModel = hookModel
	}

	if wm.TranscriptPath != "" {
		if err := scanTranscriptDelta(&wm, hookModel); err != nil && !errors.Is(err, os.ErrNotExist) {
			return models.SessionWatermark{}, err
		}
	}

	pCfg := pricing.LoadConfig(dataDir)
	repriceWatermark(dataDir, &wm, &pCfg)

	now := time.Now().UTC()
	wm.UpdatedAt = now.Format(time.RFC3339Nano)
	wm.UpdatedAtMs = now.UnixMilli()

	if err := saveWatermark(dataDir, wm); err != nil {
		return wm, err
	}
	return wm, nil
}

func ReadSessionWatermark(dataDir, convID string) (models.SessionWatermark, bool) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = meta.ResolveDataDir(true)
	}
	cleanID, ok := sanitizeConvID(convID)
	if !ok {
		return models.SessionWatermark{}, false
	}
	wm, exists := loadRawWatermark(dataDir, cleanID)
	if !exists {
		return models.SessionWatermark{}, false
	}
	pCfg := pricing.LoadConfig(dataDir)
	repriceWatermark(dataDir, &wm, &pCfg)
	return wm, true
}

func ReadActiveOrWatermark(dataDir, convID string) (models.SessionWatermark, bool) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = meta.ResolveDataDir(true)
	}
	if strings.TrimSpace(convID) != "" {
		return ReadSessionWatermark(dataDir, convID)
	}
	wmDir := filepath.Join(dataDir, "watermarks")
	entries, err := os.ReadDir(wmDir)
	if err != nil {
		return models.SessionWatermark{}, false
	}

	var all []models.SessionWatermark
	childSet := make(map[string]bool)
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(ent.Name(), ".json")
		wm, ok := loadRawWatermark(dataDir, id)
		if !ok {
			continue
		}
		if wm.UpdatedAtMs == 0 {
			if info, ierr := ent.Info(); ierr == nil {
				wm.UpdatedAtMs = info.ModTime().UnixMilli()
			}
		}
		for _, cid := range wm.SpawnedChildIDs {
			childSet[cid] = true
		}
		all = append(all, wm)
	}
	if len(all) == 0 {
		return models.SessionWatermark{}, false
	}

	var bestID string
	var bestMs int64 = -1
	for _, wm := range all {
		if childSet[wm.ConversationID] {
			continue
		}
		if wm.UpdatedAtMs > bestMs {
			bestMs = wm.UpdatedAtMs
			bestID = wm.ConversationID
		}
	}
	if bestID == "" {
		for _, wm := range all {
			if wm.UpdatedAtMs > bestMs {
				bestMs = wm.UpdatedAtMs
				bestID = wm.ConversationID
			}
		}
	}
	return ReadSessionWatermark(dataDir, bestID)
}

func RunHookCLI(args []string, stdin io.Reader, stdout io.Writer, onStop func(dataDir, convID string)) int {
	activeEvent := "Unknown"
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		activeEvent = strings.TrimSpace(args[0])
	}
	if stdout == nil {
		stdout = os.Stdout
	}

	emitted := false
	emit := func(line string) {
		emitted = true
		_, _ = fmt.Fprintln(stdout, line)
	}

	defer func() {
		if r := recover(); r != nil && !emitted {
			if activeEvent == "PreToolUse" || activeEvent == "Stop" {
				_, _ = fmt.Fprintln(stdout, `{"decision":"allow"}`)
			} else {
				_, _ = fmt.Fprintln(stdout, `{}`)
			}
		}
	}()

	payload := readHookPayload(stdin)
	if ev := strFromMap(payload, "hook_event_name", "hookEventName", "event"); (activeEvent == "" || activeEvent == "Unknown") && ev != "" {
		activeEvent = ev
	}

	convID := strFromMap(payload, "conversation_id", "conversationId", "session_id", "sessionId")
	transcriptPath := strFromMap(payload, "transcriptPath", "transcript_path")
	modelName := strFromMap(payload, "modelName", "model_name", "model")
	toolName, toolCallID := extractToolCallMeta(payload)
	workspaceCwd, workspaceFolders := extractWorkspaceCwd(payload)
	initialSteps := intPtrFromMap(payload, "initialNumSteps", "initial_num_steps")
	endingSteps := intPtrFromMap(payload, "endingNumSteps", "ending_num_steps")
	hasErr := extractErrorFlag(payload)

	dataDir := meta.ResolveDataDir(true)

	if activeEvent == "PreToolUse" {
		cfg := LoadBudgetConfig(dataDir)
		if cfg.Enabled && cfg.MaxSessionUSD > 0 && convID != "" {
			if wm, ok := ReadSessionWatermark(dataDir, convID); ok {
				if wm.TotalCostUSD >= cfg.MaxSessionUSD && (cfg.AskEveryExceededTool || math.Abs(wm.AskedMaxUSD-cfg.MaxSessionUSD) > 1e-6) {
					wm.AskedMaxUSD = cfg.MaxSessionUSD
					_ = saveWatermark(dataDir, wm)
					reason := fmt.Sprintf(
						"Antigravity Tracer session budget cap ($%.2f) reached: current session spend is $%.2f (own $%.2f + subagents $%.2f). Approve to continue.",
						cfg.MaxSessionUSD,
						wm.TotalCostUSD,
						wm.OwnCostUSD,
						wm.SubagentCostUSD,
					)
					out, err := json.Marshal(struct {
						Decision string `json:"decision"`
						Reason   string `json:"reason"`
					}{
						Decision: "ask",
						Reason:   reason,
					})
					if err == nil {
						emit(string(out))
						return 0
					}
				}
			}
		}
		if reason, ask := checkBloatGuard(cfg, toolName, payload, workspaceCwd); ask {
			out, err := json.Marshal(struct {
				Decision string `json:"decision"`
				Reason   string `json:"reason"`
			}{
				Decision: "ask",
				Reason:   reason,
			})
			if err == nil {
				emit(string(out))
				return 0
			}
		}
		emit(`{"decision":"allow"}`)
		return 0
	}

	if activeEvent == "PreInvocation" {
		cfg := LoadBudgetConfig(dataDir)
		if cfg.CliffWarnEnabled && cfg.CliffWarnTokens > 0 && convID != "" {
			if wm, ok := ReadSessionWatermark(dataDir, convID); ok {
				effModel := wm.ActiveModel
				if effModel == "" {
					effModel = modelName
				}
				if wm.LatestContextTokens >= cfg.CliffWarnTokens && wm.LastCliffWarnCompaction != wm.Compactions {
					wm.LastCliffWarnCompaction = wm.Compactions
					_ = saveWatermark(dataDir, wm)
					modelLabel := effModel
					if strings.TrimSpace(modelLabel) == "" {
						modelLabel = "auto"
					}
					var msg string
					if shouldWarnCliff(dataDir, effModel) {
						msg = fmt.Sprintf(
							"[Antigravity Tracer] Active context reached %.1fK / 200K tokens on %s (above >200K, Pro input & cache-read rates double 2x). Consider running /compact before continuing heavy multi-turn work.",
							float64(wm.LatestContextTokens)/1000.0,
							modelLabel,
						)
					} else {
						msg = fmt.Sprintf(
							"[Antigravity Tracer] Active context reached %.1fK tokens on %s (flat-priced on Gemini 4, but >170K–200K increases latency and context rot). Consider running /compact at the next milestone.",
							float64(wm.LatestContextTokens)/1000.0,
							modelLabel,
						)
					}
					// Emit ephemeralMessage rather than systemMessage so Turn-0 prefix cache stays intact.
					out, err := json.Marshal(struct {
						InjectSteps []struct {
							EphemeralMessage string `json:"ephemeralMessage"`
						} `json:"injectSteps"`
					}{
						InjectSteps: []struct {
							EphemeralMessage string `json:"ephemeralMessage"`
						}{{EphemeralMessage: msg}},
					})
					if err == nil {
						emit(string(out))
						return 0
					}
				} else if wm.LatestContextTokens >= coldCacheCompactMinTokens &&
					wm.LatestContextTokens < cfg.CliffWarnTokens &&
					wm.UpdatedAtMs > 0 &&
					time.Now().UTC().UnixMilli()-wm.UpdatedAtMs >= coldCacheIdleThresholdMs &&
					wm.LastCliffWarnCompaction < wm.Compactions {
					wm.LastCliffWarnCompaction = wm.Compactions
					_ = saveWatermark(dataDir, wm)
					msg := fmt.Sprintf(
						"Antigravity Tracer context cleaning hint: session context is %dK tokens and the prefix cache expired during idle time (>5m). Running /compact now reclaims context with zero extra cache-miss penalty.",
						int64(math.Round(float64(wm.LatestContextTokens)/1000.0)),
					)
					out, err := json.Marshal(struct {
						InjectSteps []struct {
							EphemeralMessage string `json:"ephemeralMessage"`
						} `json:"injectSteps"`
					}{
						InjectSteps: []struct {
							EphemeralMessage string `json:"ephemeralMessage"`
						}{{EphemeralMessage: msg}},
					})
					if err == nil {
						emit(string(out))
						return 0
					}
				}
			}
		}
		emit(`{}`)
		return 0
	}

	gitRef := gitref.Resolve(workspaceCwd)
	ev := models.HookEvent{
		TS:               time.Now().UTC().Format(time.RFC3339Nano),
		HookEventName:    activeEvent,
		EventLegacy:      activeEvent,
		ConversationID:   convID,
		TranscriptPath:   transcriptPath,
		ModelName:        modelName,
		Cwd:              workspaceCwd,
		GitBranch:        gitRef.Branch,
		HeadSHA:          gitRef.HeadSHA,
		ToolName:         toolName,
		ToolCallID:       toolCallID,
		HasError:         hasErr,
		InitialNumSteps:  initialSteps,
		EndingNumSteps:   endingSteps,
		WorkspaceFolders: workspaceFolders,
	}
	appendHookEvent(dataDir, ev)

	if activeEvent == "PostInvocation" || activeEvent == "Stop" {
		if convID != "" {
			tp := transcriptPath
			if tp == "" {
				if prev, ok := loadRawWatermark(dataDir, convID); ok {
					tp = prev.TranscriptPath
				}
			}
			if tp != "" {
				_, _ = AdvanceWatermark(dataDir, convID, tp, workspaceCwd, gitRef.Branch, gitRef.HeadSHA, modelName)
			}
		}
	}

	if activeEvent == "Stop" {
		if onStop != nil {
			onStop(dataDir, convID)
		}
		emit(`{"decision":"allow"}`)
		return 0
	}

	emit(`{}`)
	return 0
}

func FormatBudgetCLI(cfg models.BudgetConfig, activeWM *models.SessionWatermark, useColor bool) string {
	ansi := func(code, s string) string {
		if !useColor {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	cBold := func(s string) string { return ansi("1", s) }
	cDim := func(s string) string { return ansi("2", s) }
	cEmerald := func(s string) string { return ansi("32", s) }
	cAmber := func(s string) string { return ansi("33", s) }
	cCyan := func(s string) string { return ansi("36", s) }

	anyActive := (cfg.Enabled && cfg.MaxSessionUSD > 0) || cfg.CliffWarnEnabled || cfg.BloatGuardEnabled
	badge := cDim("PASSIVE / OPT-IN")
	if anyActive {
		badge = cEmerald("ARMED")
	}
	src := cfg.Source
	if src == "" {
		src = "default"
	}

	capStatus := cDim("Disabled (opt-in via 'tracer budget set --max-usd 5.00')")
	if cfg.Enabled && cfg.MaxSessionUSD > 0 {
		mode := "ask once per cap"
		if cfg.AskEveryExceededTool {
			mode = "ask on every exceeded tool"
		}
		capStatus = cCyan(fmt.Sprintf("$%.2f (%s)", cfg.MaxSessionUSD, mode))
	}

	cliffTok := cfg.CliffWarnTokens
	if cliffTok <= 0 {
		cliffTok = DefaultCliffWarnTokens
	}
	cliffStatus := cDim(fmt.Sprintf("Disabled (threshold %.1fK · opt-in via '--enable-cliff-warn')", float64(cliffTok)/1000.0))
	if cfg.CliffWarnEnabled {
		cliffStatus = cCyan(fmt.Sprintf("Enabled @ %.1fK tokens (once per /compact epoch · ephemeralMessage)", float64(cliffTok)/1000.0))
	}

	largeKB := cfg.LargeFileWarnKB
	if largeKB <= 0 {
		largeKB = DefaultLargeFileWarnKB
	}
	bloatStatus := cDim(fmt.Sprintf("Disabled (threshold %d KB · opt-in via '--enable-bloat-guard')", largeKB))
	if cfg.BloatGuardEnabled {
		bloatStatus = cCyan(fmt.Sprintf("Enabled >%d KB unbounded reads (PreToolUse)", largeKB))
	}

	lines := []string{
		fmt.Sprintf("%s  [%s · source: %s]", cBold("Antigravity Tracer — Session Budget & Circuit Breakers"), badge, src),
		strings.Repeat("─", 74),
		fmt.Sprintf("Session USD Cap (PreToolUse)     : %s", capStatus),
		fmt.Sprintf(">200K Cliff Guard (PreInvocation): %s", cliffStatus),
		fmt.Sprintf("Bloat Guard (PreToolUse)         : %s", bloatStatus),
	}

	if activeWM != nil && activeWM.ConversationID != "" {
		branchPart := ""
		if activeWM.GitBranch != "" {
			branchPart = " · branch " + activeWM.GitBranch
		}
		mod := activeWM.ActiveModel
		if mod == "" {
			mod = "auto"
		}
		spendLine := fmt.Sprintf("$%.4f (own $%.4f + subagents $%.4f)", activeWM.TotalCostUSD, activeWM.OwnCostUSD, activeWM.SubagentCostUSD)
		if cfg.Enabled && cfg.MaxSessionUSD > 0 && activeWM.TotalCostUSD >= cfg.MaxSessionUSD {
			spendLine = cAmber(spendLine + " [CAP EXCEEDED]")
		}
		lines = append(lines,
			strings.Repeat("─", 74),
			fmt.Sprintf("Active Watermark : %s (%s · %d gens · %d compactions%s)", activeWM.ConversationID, mod, activeWM.Generations, activeWM.Compactions, branchPart),
			fmt.Sprintf("Live Spend       : %s · Context %.1fK / 200K", spendLine, float64(activeWM.LatestContextTokens)/1000.0),
		)
	}
	return strings.Join(lines, "\n")
}

type wmRawUsage struct {
	InputTokens     int64 `json:"input_tokens"`
	InputTokensAlt  int64 `json:"inputTokens"`
	CacheReadTokens int64 `json:"cache_read_tokens"`
	CacheReadAlt    int64 `json:"cacheReadTokens"`
	OutputTokens    int64 `json:"output_tokens"`
	OutputTokensAlt int64 `json:"outputTokens"`
}

type wmRawToolCall struct {
	Name string                     `json:"name"`
	Args map[string]json.RawMessage `json:"args"`
}

type wmRawStep struct {
	Type             string          `json:"type"`
	Content          string          `json:"content"`
	Model            string          `json:"model"`
	ModelSnake       string          `json:"model_name"`
	ModelCamel       string          `json:"modelName"`
	InputTokens      int64           `json:"input_tokens"`
	InputTokensCamel int64           `json:"inputTokens"`
	CacheReadTokens  int64           `json:"cache_read_tokens"`
	CacheReadCamel   int64           `json:"cacheReadTokens"`
	OutputTokens     int64           `json:"output_tokens"`
	OutputCamel      int64           `json:"outputTokens"`
	Usage            *wmRawUsage     `json:"usage"`
	ToolCallsSnake   []wmRawToolCall `json:"tool_calls"`
	ToolCallsCamel   []wmRawToolCall `json:"toolCalls"`
}

func scanTranscriptDelta(wm *models.SessionWatermark, hookModel string) error {
	f, err := os.Open(wm.TranscriptPath)
	if err != nil {
		return err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return err
	}
	fileSize := st.Size()

	if wm.ByteOffset > 0 {
		validOffset := wm.ByteOffset <= fileSize
		if validOffset {
			var b [1]byte
			if n, rerr := f.ReadAt(b[:], wm.ByteOffset-1); rerr != nil || n != 1 || b[0] != '\n' {
				validOffset = false
			}
		}
		if !validOffset {
			resetWatermarkScanState(wm)
		}
	} else if wm.ByteOffset < 0 {
		resetWatermarkScanState(wm)
	}

	if fileSize == 0 || wm.ByteOffset == fileSize {
		return nil
	}
	if _, err := f.Seek(wm.ByteOffset, io.SeekStart); err != nil {
		return err
	}

	buf := make([]byte, 64*1024)
	var pending []byte
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			for len(chunk) > 0 {
				nl := bytes.IndexByte(chunk, '\n')
				if nl < 0 {
					pending = append(pending, chunk...)
					break
				}
				var fullLine []byte
				if len(pending) > 0 {
					pending = append(pending, chunk[:nl]...)
					fullLine = pending
				} else {
					fullLine = chunk[:nl]
				}
				applyTranscriptStep(wm, fullLine, hookModel)
				wm.ByteOffset += int64(len(fullLine)) + 1
				if len(pending) > 0 {
					pending = pending[:0]
				}
				chunk = chunk[nl+1:]
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	return nil
}

func resetWatermarkScanState(wm *models.SessionWatermark) {
	wm.SchemaVersion = watermarkSchemaVersion
	wm.ByteOffset = 0
	wm.Buckets = pricing.TierMatrix{}
	wm.Generations = 0
	wm.Compactions = 0
	wm.PrevPromptTokens = 0
	wm.LatestContextTokens = 0
	wm.PeakContextTokens = 0
	wm.CurrentTurnModel = ""
	wm.SpawnedChildIDs = nil
	wm.LastCliffWarnCompaction = -1
}

func applyTranscriptStep(wm *models.SessionWatermark, rawLine []byte, hookModel string) {
	trimmed := bytes.TrimSpace(rawLine)
	if len(trimmed) == 0 {
		return
	}
	lineStr := string(trimmed)
	if strings.Contains(lineStr, "conversationId") {
		for _, m := range convIDTokenRe.FindAllStringSubmatch(lineStr, -1) {
			addChildWatermarkID(wm, m[1])
		}
	}

	var step wmRawStep
	if json.Unmarshal(trimmed, &step) != nil {
		return
	}

	calls := step.ToolCallsSnake
	if len(calls) == 0 {
		calls = step.ToolCallsCamel
	}
	for _, call := range calls {
		if call.Name == "invoke_subagent" {
			for _, k := range []string{"ConversationID", "conversationId", "conversation_id"} {
				if rawVal, ok := call.Args[k]; ok {
					var s string
					if json.Unmarshal(rawVal, &s) == nil {
						addChildWatermarkID(wm, s)
					}
				}
			}
		}
	}
	if strings.Contains(step.Content, "conversationId") {
		for _, m := range convIDTokenRe.FindAllStringSubmatch(step.Content, -1) {
			addChildWatermarkID(wm, m[1])
		}
	}

	stepModel := firstExplicitModel(step.ModelSnake, step.ModelCamel, step.Model)
	switch step.Type {
	case "USER_INPUT":
		if m := modelSettingRe.FindStringSubmatch(step.Content); m != nil {
			if slug := normalizeModelSlug(m[1]); slug != "" {
				wm.CurrentTurnModel = slug
				wm.ActiveModel = slug
			}
		}
		if stepModel != "" {
			wm.CurrentTurnModel = stepModel
			wm.ActiveModel = stepModel
		}
		return

	case "CONTEXT_SUMMARY", "CHECKPOINT":
		wm.Compactions++
		wm.PendingCompaction = true
		return
	}

	inTok := step.InputTokens
	if inTok == 0 {
		inTok = step.InputTokensCamel
	}
	cacheTok := step.CacheReadTokens
	if cacheTok == 0 {
		cacheTok = step.CacheReadCamel
	}
	outTok := step.OutputTokens
	if outTok == 0 {
		outTok = step.OutputCamel
	}
	if inTok == 0 && cacheTok == 0 && outTok == 0 && step.Usage != nil {
		inTok = step.Usage.InputTokens
		if inTok == 0 {
			inTok = step.Usage.InputTokensAlt
		}
		cacheTok = step.Usage.CacheReadTokens
		if cacheTok == 0 {
			cacheTok = step.Usage.CacheReadAlt
		}
		outTok = step.Usage.OutputTokens
		if outTok == 0 {
			outTok = step.Usage.OutputTokensAlt
		}
	}

	if step.Type != "PLANNER_RESPONSE" && inTok <= 0 && cacheTok <= 0 && outTok <= 0 {
		return
	}

	turnModel := stepModel
	if turnModel == "" {
		turnModel = wm.CurrentTurnModel
	}
	if turnModel == "" {
		turnModel = strings.TrimSpace(hookModel)
	}
	if turnModel == "" {
		turnModel = wm.ActiveModel
	}
	if turnModel == "" {
		turnModel = "auto"
	}
	wm.ActiveModel = turnModel

	promptTok := inTok + cacheTok
	if wm.PendingCompaction {
		wm.PendingCompaction = false
	} else if promptTok > 0 && wm.PrevPromptTokens > 10_000 && promptTok < int64(float64(wm.PrevPromptTokens)*0.65) {
		wm.Compactions++
	}

	tierIdx := pricing.TierIndex(pricing.ClassifyModelTier(turnModel))
	cliffIdx := 0
	if promptTok > pricing.LongContextThresholdTokens {
		cliffIdx = 1
	}

	bk := &wm.Buckets[tierIdx][cliffIdx]
	bk.Generations++
	bk.UncachedInput += inTok
	bk.CacheRead += cacheTok
	bk.Output += outTok

	wm.Generations++
	wm.LatestContextTokens = promptTok
	if promptTok > wm.PeakContextTokens {
		wm.PeakContextTokens = promptTok
	}
	if promptTok > 0 {
		wm.PrevPromptTokens = promptTok
	}
}

func repriceWatermark(dataDir string, wm *models.SessionWatermark, pCfg *pricing.Config) {
	priced := pricing.PriceTokenBuckets(wm.Buckets, pCfg)
	wm.OwnCostUSD = priced.ActualCostUSD

	visited := map[string]bool{wm.ConversationID: true}
	var subCost float64
	for _, childID := range wm.SpawnedChildIDs {
		subCost += sumChildWatermarkUSD(dataDir, childID, pCfg, visited)
	}
	wm.SubagentCostUSD = pricing.RoundUSD(subCost)
	wm.TotalCostUSD = pricing.RoundUSD(wm.OwnCostUSD + wm.SubagentCostUSD)
}

func sumChildWatermarkUSD(dataDir, childID string, pCfg *pricing.Config, visited map[string]bool) float64 {
	cleanID, ok := sanitizeConvID(childID)
	if !ok || visited[cleanID] {
		return 0
	}
	visited[cleanID] = true
	childWM, exists := loadRawWatermark(dataDir, cleanID)
	if !exists {
		return 0
	}
	total := pricing.PriceTokenBuckets(childWM.Buckets, pCfg).ActualCostUSD
	for _, grandID := range childWM.SpawnedChildIDs {
		total += sumChildWatermarkUSD(dataDir, grandID, pCfg, visited)
	}
	return total
}

func shouldWarnCliff(dataDir, modelName string) bool {
	if pricing.IsEstimatedModelTier(modelName) {
		return true
	}
	pCfg := pricing.LoadConfig(dataDir)
	tierID := pricing.ClassifyModelTier(modelName)
	tier, ok := pCfg.Tiers[tierID]
	if !ok {
		return true
	}
	return tier.LongInputPer1M > tier.InputPer1M ||
		tier.LongCacheReadPer1M > tier.CacheReadPer1M ||
		tier.LongOutputPer1M > tier.OutputPer1M
}

func loadRawWatermark(dataDir, convID string) (models.SessionWatermark, bool) {
	cleanID, ok := sanitizeConvID(convID)
	if !ok {
		return models.SessionWatermark{}, false
	}
	p := filepath.Join(dataDir, "watermarks", cleanID+".json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return models.SessionWatermark{}, false
	}
	wm := models.SessionWatermark{
		ConversationID:          cleanID,
		LastCliffWarnCompaction: -1,
	}
	if json.Unmarshal(raw, &wm) != nil {
		return models.SessionWatermark{}, false
	}
	wm.ConversationID = cleanID
	return wm, true
}

func saveWatermark(dataDir string, wm models.SessionWatermark) error {
	cleanID, ok := sanitizeConvID(wm.ConversationID)
	if !ok {
		return errors.New("invalid conversation ID")
	}
	wm.ConversationID = cleanID
	p := filepath.Join(dataDir, "watermarks", cleanID+".json")
	b, err := json.Marshal(wm)
	if err != nil {
		return err
	}
	return meta.AtomicWriteFile(p, b, 0o600)
}

func appendHookEvent(dataDir string, ev models.HookEvent) {
	eventsFile := filepath.Join(dataDir, "events.jsonl")
	lineBytes, err := json.Marshal(ev)
	if err != nil {
		return
	}
	if _, derr := meta.EnsureDataDir(dataDir); derr != nil {
		return
	}
	if f, ferr := os.OpenFile(eventsFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); ferr == nil {
		_, _ = f.Write(append(lineBytes, '\n'))
		_ = f.Close()
		_ = os.Chmod(eventsFile, 0o600)
	}
	if st, serr := os.Stat(eventsFile); serr == nil && st.Size() > meta.MaxEventsBytes {
		if rawAll, rerr := os.ReadFile(eventsFile); rerr == nil {
			lines := strings.Split(string(rawAll), "\n")
			if compacted := meta.CompactEventLines(lines, meta.MaxEventsBytes); compacted != "" {
				_ = meta.AtomicWriteFile(eventsFile, []byte(compacted), 0o600)
			}
		}
	}
}

func readHookPayload(stdin io.Reader) map[string]any {
	payload := make(map[string]any)
	if stdin == nil {
		return payload
	}
	if f, ok := stdin.(*os.File); ok {
		if st, err := f.Stat(); err == nil && (st.Mode()&os.ModeCharDevice) != 0 {
			return payload
		}
	}
	b, err := io.ReadAll(io.LimitReader(stdin, maxHookStdinBytes))
	if err != nil {
		return payload
	}
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) > 0 {
		_ = json.Unmarshal(trimmed, &payload)
	}
	return payload
}

func extractWorkspaceCwd(payload map[string]any) (string, []string) {
	wsPaths := slicePathsFromKey(payload, "workspacePaths")
	wsFolders := slicePathsFromKey(payload, "workspaceFolders")

	seen := make(map[string]bool, len(wsPaths)+len(wsFolders))
	var combined []string
	for _, p := range append(wsPaths, wsFolders...) {
		if !seen[p] {
			seen[p] = true
			combined = append(combined, p)
		}
	}

	// Antigravity invokes plugin hooks with the plugin directory as process cwd, so payload workspace fields take precedence.
	if explicit := strFromMap(payload, "cwd"); explicit != "" {
		return normalizeLocalPath(explicit), combined
	}
	if len(wsPaths) > 0 {
		return wsPaths[0], combined
	}
	if len(wsFolders) > 0 {
		return wsFolders[0], combined
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd, combined
	}
	return "", combined
}

func slicePathsFromKey(payload map[string]any, key string) []string {
	raw, exists := payload[key]
	if !exists || raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range items {
		switch v := item.(type) {
		case string:
			if p := normalizeLocalPath(v); p != "" {
				out = append(out, p)
			}
		case map[string]any:
			if p := normalizeLocalPath(strFromMap(v, "path", "uri")); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func normalizeLocalPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "file://") {
		if u, err := url.Parse(s); err == nil && u.Path != "" {
			return u.Path
		}
		return strings.TrimPrefix(s, "file://")
	}
	return s
}

func extractToolCallMeta(payload map[string]any) (string, string) {
	tName := strFromMap(payload, "tool_name", "toolName")
	tID := strFromMap(payload, "tool_use_id", "toolUseId", "toolCallId", "tool_call_id", "id")
	for _, nestedKey := range []string{"toolCall", "tool_call"} {
		if tc, ok := payload[nestedKey].(map[string]any); ok {
			if tName == "" {
				tName = strFromMap(tc, "name", "tool_name", "toolName")
			}
			if tID == "" {
				tID = strFromMap(tc, "id", "tool_use_id", "toolUseId", "toolCallId")
			}
		}
	}
	return tName, tID
}

func extractToolCallArgs(payload map[string]any) map[string]any {
	decodeMap := func(raw any) map[string]any {
		switch v := raw.(type) {
		case map[string]any:
			return v
		case string:
			trimmed := strings.TrimSpace(v)
			if trimmed == "" {
				return nil
			}
			var m map[string]any
			if json.Unmarshal([]byte(trimmed), &m) == nil {
				return m
			}
		}
		return nil
	}
	for _, nestedKey := range []string{"toolCall", "tool_call"} {
		if tc, ok := payload[nestedKey].(map[string]any); ok {
			for _, argKey := range []string{"args", "arguments", "input", "tool_input", "toolInput"} {
				if m := decodeMap(tc[argKey]); m != nil {
					return m
				}
			}
		}
	}
	for _, argKey := range []string{"tool_input", "toolInput", "args", "arguments", "input"} {
		if m := decodeMap(payload[argKey]); m != nil {
			return m
		}
	}
	return nil
}

func hasLineBoundArg(args map[string]any, keys ...string) bool {
	for _, k := range keys {
		raw, ok := args[k]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			s := strings.TrimSpace(v)
			if s != "" && s != "0" {
				return true
			}
		case float64:
			if v > 0 {
				return true
			}
		case int:
			if v > 0 {
				return true
			}
		case int64:
			if v > 0 {
				return true
			}
		case json.Number:
			if n, err := v.Int64(); err == nil && n > 0 {
				return true
			}
		}
	}
	return false
}

func isKnownMassiveGeneratedFile(base string) bool {
	lower := strings.ToLower(strings.TrimSpace(base))
	switch lower {
	case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "transcript_full.jsonl":
		return true
	}
	return strings.HasSuffix(lower, ".min.js") || strings.HasSuffix(lower, ".min.css")
}

func checkBloatGuard(cfg models.BudgetConfig, toolName string, payload map[string]any, workspaceCwd string) (string, bool) {
	if !cfg.BloatGuardEnabled {
		return "", false
	}
	baseTool := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(toolName)), "default_api:")
	if baseTool != "read_file" && baseTool != "view_file" {
		return "", false
	}
	args := extractToolCallArgs(payload)
	if len(args) == 0 {
		return "", false
	}
	if hasLineBoundArg(args, "StartLine", "startLine", "start_line") ||
		hasLineBoundArg(args, "EndLine", "endLine", "end_line") {
		return "", false
	}

	rawPath := normalizeLocalPath(strFromMap(args, "Path", "AbsolutePath", "path", "absolutePath", "absolute_path", "file_path", "filePath"))
	if rawPath == "" {
		return "", false
	}
	targetPath := rawPath
	if !filepath.IsAbs(targetPath) && strings.TrimSpace(workspaceCwd) != "" {
		targetPath = filepath.Join(workspaceCwd, targetPath)
	}
	base := filepath.Base(targetPath)
	if base == "" || base == "." || base == "/" || base == string(filepath.Separator) {
		return "", false
	}

	warnKB := cfg.LargeFileWarnKB
	if warnKB <= 0 {
		warnKB = DefaultLargeFileWarnKB
	}
	thresholdBytes := int64(warnKB) * 1024

	var sizeBytes int64
	var hasStat bool
	if st, err := os.Stat(targetPath); err == nil && !st.IsDir() {
		sizeBytes = st.Size()
		hasStat = true
	}
	exceedsSize := hasStat && sizeBytes > thresholdBytes
	knownMassive := isKnownMassiveGeneratedFile(base)
	if !exceedsSize && !knownMassive {
		return "", false
	}

	if hasStat && sizeBytes > 0 {
		sizeKB := float64(sizeBytes) / 1024.0
		estTokens := (sizeBytes + 3) / 4
		return fmt.Sprintf(
			"Antigravity Tracer context hygiene guard: reading %s (%.1f KB) without StartLine/EndLine will carry ~%d tokens forward across upcoming turns. Prefer targeted StartLine/EndLine reads, or approve to read the full file.",
			base,
			sizeKB,
			estTokens,
		), true
	}
	return fmt.Sprintf(
		"Antigravity Tracer context hygiene guard: reading %s (generated file) without StartLine/EndLine can carry thousands of tokens forward across upcoming turns. Prefer targeted StartLine/EndLine reads, or approve to read the full file.",
		base,
	), true
}

func extractErrorFlag(payload map[string]any) bool {
	if eVal, exists := payload["error"]; exists && eVal != nil && eVal != false && eVal != "" {
		return true
	}
	if isErr, ok := payload["is_error"].(bool); ok && isErr {
		return true
	}
	if isErr, ok := payload["isError"].(bool); ok && isErr {
		return true
	}
	return false
}

func strFromMap(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func intPtrFromMap(m map[string]any, keys ...string) *int {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			n := int(v)
			return &n
		case int:
			n := v
			return &n
		}
	}
	return nil
}

func sanitizeConvID(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 128 || s == "." || s == ".." {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isAlpha && !isDigit && c != '-' && c != '_' && c != '.' {
			return "", false
		}
	}
	return s, true
}

func addChildWatermarkID(wm *models.SessionWatermark, rawID string) {
	clean, ok := sanitizeConvID(rawID)
	if !ok || clean == wm.ConversationID {
		return
	}
	for _, existing := range wm.SpawnedChildIDs {
		if existing == clean {
			return
		}
	}
	wm.SpawnedChildIDs = append(wm.SpawnedChildIDs, clean)
}

func firstExplicitModel(candidates ...string) string {
	for _, c := range candidates {
		s := strings.TrimSpace(c)
		if s == "" || strings.EqualFold(s, "inherit") || strings.EqualFold(s, "none") {
			continue
		}
		return s
	}
	return ""
}

func normalizeModelSlug(rawLabel string) string {
	cleaned := strings.TrimSpace(rawLabel)
	if cleaned == "" || strings.EqualFold(cleaned, "none") {
		return ""
	}
	s := strings.ToLower(cleaned)
	s = strings.ReplaceAll(s, "(", "")
	s = strings.ReplaceAll(s, ")", "")
	s = strings.Join(strings.Fields(s), "-")
	return slugStripRe.ReplaceAllString(s, "")
}

func clampNonNegativeUSD(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return pricing.RoundUSD(v)
}
