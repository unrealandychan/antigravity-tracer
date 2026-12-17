// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/gitref"
	"github.com/unrealandychan/antigravity-tracer/internal/guard"
	"github.com/unrealandychan/antigravity-tracer/internal/insights"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

var (
	uuidRe         = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	createdAtRe    = regexp.MustCompile(`Created At:\s*([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(?:Z|[+-][0-9]{2}:?[0-9]{2}))`)
	completedAtRe  = regexp.MustCompile(`Completed At:\s*([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(?:Z|[+-][0-9]{2}:?[0-9]{2}))`)
	subagentIDRe   = regexp.MustCompile(`(?i)"(?:conversationId|conversation_id)"\s*:\s*"([0-9a-f-]{36})"`)
	subagentURIRe  = regexp.MustCompile(`(?i)"(?:logAbsoluteUri|log_absolute_uri)"\s*:\s*"(file://[^"]+)"`)
	spawnEscapedRe = regexp.MustCompile(`(?i)"Created the following subagent:\\n\{\\n\s*\\"conversationId\\":\s*\\?"([0-9a-f-]{36})\\?"`)
	swarmNameRe    = regexp.MustCompile(`(?i)"name"\s*:\s*"([^"]+)"`)
	swarmModelRe   = regexp.MustCompile(`(?i)"model"\s*:\s*"([^"]+)"`)
	modelSettingRe = regexp.MustCompile(`(?i)changed setting ` + "`Model Selection`" + ` from [^\n]+? to ([^\n.]+)\.`)
	slugStripRe    = regexp.MustCompile(`[^a-z0-9._-]`)
	psLineRe       = regexp.MustCompile(`^(\d+)\s+(\d+)\s+([0-9.]+)\s+(\d+)\s+(\S+)\s+(\S+)\s+(.*)$`)
	procCmdRe      = regexp.MustCompile(`(?i)(node|python|go|uv|vite|npm|pnpm|cargo|pytest|vitest|playwright|mcp|sidecar|antigravity|tracer)`)
	secretKVRe     = regexp.MustCompile(`(?i)(token|key|secret|password)=([^\s&]+)`)
	secretBearerRe = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._-]+`)
	nonZeroExitRe  = regexp.MustCompile(`(?m)^Command exited with code ([1-9][0-9]*)\b`)
)

func isToolResultError(status, content string) bool {
	if strings.EqualFold(status, "ERROR") || strings.EqualFold(status, "FAILED") {
		return true
	}
	if content == "" {
		return false
	}
	if nonZeroExitRe.MatchString(content) {
		return true
	}
	trimmed := strings.TrimSpace(content)
	if strings.HasPrefix(trimmed, "Error:") || strings.HasPrefix(trimmed, "ERROR:") {
		return true
	}
	return false
}

func buildModelBreakdownFromTurns(turns []models.Turn, subPulses []models.SessionPulse) []models.ModelUsageRow {
	type acc struct {
		row models.ModelUsageRow
		raw float64
	}
	byModel := make(map[string]*acc)
	addTurn := func(t models.Turn) {
		name := strings.TrimSpace(t.ModelName)
		if name == "" {
			name = "auto"
		}
		a := byModel[name]
		if a == nil {
			conf := t.PricingConfidence
			if conf == "" {
				if pricing.IsEstimatedModelTier(name) {
					conf = pricing.ConfidenceEstimatedAuto
				} else {
					conf = pricing.ConfidenceExact
				}
			}
			a = &acc{
				row: models.ModelUsageRow{
					ModelName:         name,
					TierID:            t.ModelTier,
					PricingConfidence: conf,
				},
			}
			byModel[name] = a
		}
		a.row.Generations++
		if t.IsLongContext {
			a.row.LongContextGenerations++
		}
		a.row.InputTokens += t.InputTokens
		a.row.CacheReadTokens += t.CacheReadTokens
		a.row.PromptTokens += t.PromptTokens
		a.row.OutputTokens += t.OutputTokens
		a.raw += t.ActualCostUSD
	}
	for _, t := range turns {
		addTurn(t)
	}
	for _, sp := range subPulses {
		for _, t := range sp.Turns {
			addTurn(t)
		}
	}
	out := make([]models.ModelUsageRow, 0, len(byModel))
	for _, a := range byModel {
		a.row.RateCardCostUSD = pricing.RoundUSD(a.raw)
		out = append(out, a.row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RateCardCostUSD != out[j].RateCardCostUSD {
			return out[i].RateCardCostUSD > out[j].RateCardCostUSD
		}
		return out[i].ModelName < out[j].ModelName
	})
	return out
}

func assignSubagentCostShares(nodes []models.SubagentNode, totalCost float64) {
	for i := range nodes {
		if totalCost > 0 {
			nodes[i].CostSharePct = pricing.Round2((nodes[i].ActualCostUSD / totalCost) * 100.0)
		}
		if len(nodes[i].Children) > 0 {
			assignSubagentCostShares(nodes[i].Children, totalCost)
		}
	}
}

type hookCacheEntry struct {
	mtimeNano int64
	size      int64
	events    []models.HookEvent
}

var (
	cacheMu              sync.Mutex
	transcriptParseCache = make(map[string][]byte)
	hookEventsCache      = make(map[string]hookCacheEntry)
)

func DiscoverBrainDirs() []string {
	raw := strings.TrimSpace(os.Getenv("TRACER_BRAIN_DIRS"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("PULSE_BRAIN_DIRS"))
	}
	if raw != "" {
		var out []string
		for _, part := range strings.Split(raw, ":") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				if abs, err := filepath.Abs(p); err == nil {
					out = append(out, abs)
				} else {
					out = append(out, p)
				}
			}
		}
		return out
	}

	home, _ := os.UserHomeDir()
	var candidates []string
	if execDataDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_EXECUTABLE_DATA_DIR")); execDataDir != "" {
		// Under Antigravity 2.0 Sidecar runtime, ANTIGRAVITY_EXECUTABLE_DATA_DIR points to
		// <appData>/sidecar_data/<plugin>/<sidecar>/data. Walk up to <appData>/brain.
		for d := filepath.Clean(execDataDir); d != filepath.Dir(d); d = filepath.Dir(d) {
			if filepath.Base(d) == "sidecar_data" {
				candidates = append(candidates, filepath.Join(filepath.Dir(d), "brain"))
				break
			}
		}
	}
	if appDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); appDir != "" {
		candidates = append(candidates, filepath.Join(appDir, "brain"))
	}
	if home != "" {
		geminiRoot := filepath.Join(home, ".gemini")
		candidates = append(candidates,
			filepath.Join(geminiRoot, "antigravity", "brain"),
			filepath.Join(geminiRoot, "antigravity-cli", "brain"),
			filepath.Join(geminiRoot, "antigravity-ide", "brain"),
			filepath.Join(geminiRoot, "jetski", "brain"),
		)
		if entries, err := os.ReadDir(geminiRoot); err == nil {
			for _, ent := range entries {
				if ent.IsDir() {
					candidates = append(candidates, filepath.Join(geminiRoot, ent.Name(), "brain"))
				}
			}
		}
	}
	seen := make(map[string]bool)
	var unique []string
	for _, dir := range candidates {
		abs, err := filepath.Abs(dir)
		if err != nil || seen[abs] {
			continue
		}
		if st, err := os.Stat(abs); err == nil && st.IsDir() {
			seen[abs] = true
			unique = append(unique, abs)
		}
	}
	return unique
}

func ReadHookEvents(dataDir string) []models.HookEvent {
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	eventsPath := filepath.Join(dataDir, "events.jsonl")
	st, err := os.Stat(eventsPath)
	if err != nil {
		cacheMu.Lock()
		delete(hookEventsCache, eventsPath)
		cacheMu.Unlock()
		return []models.HookEvent{}
	}

	mtime := st.ModTime().UnixNano()
	size := st.Size()
	cacheMu.Lock()
	if hit, ok := hookEventsCache[eventsPath]; ok && hit.mtimeNano == mtime && hit.size == size {
		copied := make([]models.HookEvent, len(hit.events))
		copy(copied, hit.events)
		cacheMu.Unlock()
		return copied
	}
	cacheMu.Unlock()

	f, err := os.Open(eventsPath)
	if err != nil {
		return []models.HookEvent{}
	}
	defer f.Close()

	var events []models.HookEvent
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var ev models.HookEvent
		if json.Unmarshal(line, &ev) == nil {
			ev.HookEventName = ev.EffectiveEventName()
			events = append(events, ev)
		}
	}
	if events == nil {
		events = []models.HookEvent{}
	}

	cacheMu.Lock()
	hookEventsCache[eventsPath] = hookCacheEntry{mtimeNano: mtime, size: size, events: events}
	cacheMu.Unlock()

	copied := make([]models.HookEvent, len(events))
	copy(copied, events)
	return copied
}

func resolveBestTranscriptPath(convDir string, candidatePath string) string {
	fullCand := filepath.Join(convDir, ".system_generated", "logs", "transcript_full.jsonl")
	if st, err := os.Stat(fullCand); err == nil && !st.IsDir() {
		return fullCand
	}
	if candidatePath != "" {
		if st, err := os.Stat(candidatePath); err == nil && !st.IsDir() {
			return candidatePath
		}
	}
	compactCand := filepath.Join(convDir, ".system_generated", "logs", "transcript.jsonl")
	if st, err := os.Stat(compactCand); err == nil && !st.IsDir() {
		return compactCand
	}
	return ""
}

type DiscoverOptions struct {
	BrainDirs []string
	DataDir   string
}

func DiscoverAllConversationsMap(opts DiscoverOptions) map[string]*models.ConversationMeta {
	return SyncRollupIndex(opts).Conversations
}

type ListOptions struct {
	BrainDirs        []string
	DataDir          string
	Limit            int
	IncludeSubagents bool
}

func ListConversations(opts ListOptions) []models.ConversationMeta {
	limit := opts.Limit
	if limit <= 0 {
		limit = 25
	}
	byID := DiscoverAllConversationsMap(DiscoverOptions{BrainDirs: opts.BrainDirs, DataDir: opts.DataDir})
	out := make([]models.ConversationMeta, 0, len(byID))
	for _, item := range byID {
		if !opts.IncludeSubagents && item.IsSubagent {
			continue
		}
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAtMs > out[j].UpdatedAtMs
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func unquoteArg(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if len(s) >= 2 && strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
			var inner string
			if json.Unmarshal([]byte(s), &inner) == nil {
				return inner
			}
			return s[1 : len(s)-1]
		}
		return s
	}
	return strings.Trim(string(raw), `"`)
}

func normalizeDisplayModelSlug(rawLabel string) string {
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

func parseISOToMs(iso string) (int64, bool) {
	if iso == "" {
		return 0, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999999999-0700"} {
		if t, err := time.Parse(layout, iso); err == nil {
			return t.UnixMilli(), true
		}
	}
	return 0, false
}

func ParseStepTimestamps(content string, fallbackISO string) (*string, *string, *int64) {
	createdMs, hasCreated := parseISOToMs(fallbackISO)
	var completedMs int64
	hasCompleted := false

	if content != "" {
		if m := createdAtRe.FindStringSubmatch(content); m != nil {
			if ms, ok := parseISOToMs(m[1]); ok {
				createdMs = ms
				hasCreated = true
			}
		}
		if m := completedAtRe.FindStringSubmatch(content); m != nil {
			if ms, ok := parseISOToMs(m[1]); ok {
				completedMs = ms
				hasCompleted = true
			}
		}
	}
	var startedAt *string
	if hasCreated {
		s := time.UnixMilli(createdMs).UTC().Format(time.RFC3339Nano)
		startedAt = &s
	} else if fallbackISO != "" {
		s := fallbackISO
		startedAt = &s
	}
	var completedAt *string
	if hasCompleted {
		s := time.UnixMilli(completedMs).UTC().Format(time.RFC3339Nano)
		completedAt = &s
	}
	var dur *int64
	if hasCreated && hasCompleted && completedMs >= createdMs {
		d := completedMs - createdMs
		dur = &d
	}
	return startedAt, completedAt, dur
}

func parseSubagentReference(resultContent string) (*string, *string) {
	if resultContent == "" || (!strings.Contains(resultContent, "conversationId") && !strings.Contains(resultContent, "conversation_id")) {
		return nil, nil
	}
	var childID *string
	if m := subagentIDRe.FindStringSubmatch(resultContent); m != nil {
		id := m[1]
		childID = &id
	}
	var childPath *string
	if m := subagentURIRe.FindStringSubmatch(resultContent); m != nil {
		rawURI := m[1]
		if u, err := url.Parse(rawURI); err == nil && u.Scheme == "file" {
			p := u.Path
			childPath = &p
		} else {
			p := strings.TrimPrefix(rawURI, "file://")
			childPath = &p
		}
	}
	return childID, childPath
}

func parseAllSubagentIDs(resultContent string) []string {
	if resultContent == "" || (!strings.Contains(resultContent, "conversationId") && !strings.Contains(resultContent, "conversation_id")) {
		return nil
	}
	matches := subagentIDRe.FindAllStringSubmatch(resultContent, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		id := m[1]
		if _, exists := seen[id]; !exists {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

type rawToolCall struct {
	Name string                     `json:"name"`
	Args map[string]json.RawMessage `json:"args"`
}

type rawUsage struct {
	InputTokens     int64 `json:"input_tokens"`
	CacheReadTokens int64 `json:"cache_read_tokens"`
	OutputTokens    int64 `json:"output_tokens"`
	ThinkingTokens  int64 `json:"thinking_tokens"`
	ThoughtsTokens  int64 `json:"thoughts_tokens"`
}

type rawStep struct {
	StepIndex       *int          `json:"step_index"`
	Type            string        `json:"type"`
	Status          string        `json:"status"`
	CreatedAt       string        `json:"created_at"`
	Content         string        `json:"content"`
	Thinking        string        `json:"thinking"`
	Model           string        `json:"model"`
	ModelName       string        `json:"model_name"`
	InputTokens     int64         `json:"input_tokens"`
	CacheReadTokens int64         `json:"cache_read_tokens"`
	OutputTokens    int64         `json:"output_tokens"`
	ThinkingTokens  int64         `json:"thinking_tokens"`
	ThoughtsTokens  int64         `json:"thoughts_tokens"`
	Usage           *rawUsage     `json:"usage"`
	TruncatedFields []string      `json:"truncated_fields"`
	ToolCalls       []rawToolCall `json:"tool_calls"`
}

func extractStepTokens(step rawStep) (int64, int64, int64) {
	inTok := step.InputTokens
	cacheTok := step.CacheReadTokens
	outTok := step.OutputTokens
	thinkTok := step.ThinkingTokens
	if thinkTok == 0 {
		thinkTok = step.ThoughtsTokens
	}
	if inTok == 0 && cacheTok == 0 && outTok == 0 && thinkTok == 0 && step.Usage != nil {
		inTok = step.Usage.InputTokens
		cacheTok = step.Usage.CacheReadTokens
		outTok = step.Usage.OutputTokens
		thinkTok = step.Usage.ThinkingTokens
		if thinkTok == 0 {
			thinkTok = step.Usage.ThoughtsTokens
		}
	}
	if thinkTok > 0 {
		outTok += thinkTok
	}
	return inTok, cacheTok, outTok
}

type AnalyzeOptions struct {
	ConversationID       string
	HookEvents           []models.HookEvent
	ConvDir              string
	DataDir              string
	PricingConfig        *pricing.Config
	InheritedModel       string
	IncludeLiveProcesses bool
}

func AnalyzeTranscriptReader(r io.Reader, opts AnalyzeOptions) models.SessionPulse {
	convID := opts.ConversationID
	if convID == "" {
		convID = "unknown"
	}
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	var pCfg pricing.Config
	if opts.PricingConfig != nil {
		pCfg = *opts.PricingConfig
	} else {
		pCfg = pricing.LoadConfig(dataDir)
	}

	var steps []rawStep
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 32*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var st rawStep
		if json.Unmarshal(line, &st) == nil {
			steps = append(steps, st)
		}
	}

	type hookLatency struct {
		toolName   string
		durationMs int64
	}
	var hookLatencyList []hookLatency
	preToolStarts := make(map[string]int64)
	hookModelsByStep := make(map[int]string)
	type hookModelEntry struct {
		tsMs      int64
		modelName string
	}
	var hookModelsTimeline []hookModelEntry

	activeModel := opts.InheritedModel
	activeCwd := ""
	activeGitBranch := ""
	activeHeadSHA := ""
	hasHookBranch := false

	for _, ev := range opts.HookEvents {
		if ev.ConversationID != "" && ev.ConversationID != convID {
			continue
		}
		if ev.Cwd != "" {
			activeCwd = ev.Cwd
		}
		if ev.GitBranch != "" {
			activeGitBranch = ev.GitBranch
			hasHookBranch = true
		}
		if ev.HeadSHA != "" {
			activeHeadSHA = ev.HeadSHA
		}
		if ev.ModelName != "" {
			activeModel = ev.ModelName
			if ev.InitialNumSteps != nil {
				hookModelsByStep[*ev.InitialNumSteps] = ev.ModelName
			}
			if ms, ok := parseISOToMs(ev.TS); ok {
				hookModelsTimeline = append(hookModelsTimeline, hookModelEntry{tsMs: ms, modelName: ev.ModelName})
			}
		}
		if ev.HookEventName == "PreToolUse" && ev.ToolCallID != "" {
			if ms, ok := parseISOToMs(ev.TS); ok {
				preToolStarts[ev.ToolCallID] = ms
			}
		} else if ev.HookEventName == "PostToolUse" && ev.ToolCallID != "" {
			if startMs, exists := preToolStarts[ev.ToolCallID]; exists {
				if endMs, ok := parseISOToMs(ev.TS); ok && endMs >= startMs {
					tName := ev.ToolName
					if tName == "" {
						tName = "tool"
					}
					hookLatencyList = append(hookLatencyList, hookLatency{toolName: tName, durationMs: endMs - startMs})
				}
			}
		}
	}

	turns := make([]models.Turn, 0, 16)
	toolCalls := make([]models.ToolCall, 0, 32)
	type fileReadInfo struct {
		count        int
		exactRepeats int
		repeatBytes  int64
		ranges       map[string]bool
	}
	fileReads := make(map[string]*fileReadInfo)
	var fileReadOrder []string

	type carryEvent struct {
		genIdx    int
		bytes     int64
		skillName string
	}
	var skillReadEvents []carryEvent
	var dupReadEvents []carryEvent

	skillMap := make(map[string]*models.SkillUsage)
	slashCounts := make(map[string]int)
	var slashOrder []string

	subagents := make([]models.SubagentNode, 0)
	stepErrCount := 0
	diagnostics := make([]models.Diagnostic, 0)
	coldMissEvents := make([]models.ColdMissEvent, 0)
	coldMissByCause := map[string]int{
		"model_switch":    0,
		"ttl_expiry":      0,
		"prefix_mutation": 0,
		"compaction":      0,
	}

	attrTokens := map[string]int64{
		"system_schemas":        0,
		"file_reads":            0,
		"shell_outputs":         0,
		"subagent_mcp":          0,
		"user_prompts":          0,
		"model_thinking_output": 0,
	}
	type pendingWeight struct {
		bucket      string
		bytes       int64
		consumerKey string
	}
	var pendingWeights []pendingWeight
	consumerMap := make(map[string]*models.ContextConsumer)

	currentTurnModel := opts.InheritedModel
	pendingCompaction := false
	var (
		totalNewInputTokens          int64
		totalCacheReadTokens         int64
		totalOutputTokens            int64
		totalActualCostUSD           float64
		totalListBaselineCostUSD     float64
		totalCacheSavingsUSD         float64
		totalFlashCounterfactual     float64
		totalProCounterfactual       float64
		warmNewInputTokens           int64
		warmCacheReadTokens          int64
		longContextGenerations       int
		surchargeLongCtxGenerations  int
		surchargeExtraCostUSD        float64
		estimatedTurnCount           int
		exactFlashRightSizePotential float64
		readOnlyFlashPotential       float64
		peakContextTokens            int64
		compactionCount              int
		userTurnNumber               int
		baselineSystemTokens         int64
		cumulativeCostUSD            float64
	)

	for i := 0; i < len(steps); i++ {
		step := steps[i]
		stepIdxVal := i
		if step.StepIndex != nil {
			stepIdxVal = *step.StepIndex
		}

		switch step.Type {
		case "USER_INPUT":
			userTurnNumber++
			contentStr := step.Content
			if m := modelSettingRe.FindStringSubmatch(contentStr); m != nil {
				if slug := normalizeDisplayModelSlug(m[1]); slug != "" {
					currentTurnModel = slug
				}
			}
			for _, wf := range insights.ParseSlashWorkflowsFromInput(contentStr) {
				if slashCounts[wf] == 0 {
					slashOrder = append(slashOrder, wf)
				}
				slashCounts[wf]++
			}
			pendingWeights = append(pendingWeights, pendingWeight{
				bucket: "user_prompts",
				bytes:  int64(len(contentStr)),
			})

		case "SYSTEM_MESSAGE":
			pendingWeights = append(pendingWeights, pendingWeight{
				bucket:      "subagent_mcp",
				bytes:       int64(len(step.Content)),
				consumerKey: "Subagent / System Messages",
			})

		case "ERROR_MESSAGE":
			stepErrCount++
			pendingWeights = append(pendingWeights, pendingWeight{
				bucket:      "subagent_mcp",
				bytes:       int64(len(step.Content)),
				consumerKey: "Platform / Tool Error",
			})

		case "CONTEXT_SUMMARY", "CHECKPOINT":
			compactionCount++
			pendingCompaction = true
			for _, fr := range fileReads {
				clear(fr.ranges)
			}
			idxCopy := stepIdxVal
			diagnostics = append(diagnostics, models.Diagnostic{
				Severity:  "info",
				Kind:      "compaction",
				StepIndex: &idxCopy,
				Message:   fmt.Sprintf("Context checkpoint / compaction recorded at step #%d.", stepIdxVal),
			})
			inTok, cacheTok, outTok := extractStepTokens(step)
			if inTok > 0 || cacheTok > 0 || outTok > 0 {
				turnModel := strings.TrimSpace(step.ModelName)
				if turnModel == "" {
					turnModel = strings.TrimSpace(step.Model)
				}
				if strings.EqualFold(turnModel, "inherit") || turnModel == "" {
					if currentTurnModel != "" {
						turnModel = currentTurnModel
					} else if activeModel != "" {
						turnModel = activeModel
					} else {
						turnModel = "auto"
					}
				}
				promptTok := inTok + cacheTok
				cacheHitRatio := 0.0
				if promptTok > 0 {
					cacheHitRatio = float64(cacheTok) / float64(promptTok)
				}
				priced := pricing.PriceGeneration(turnModel, inTok, cacheTok, outTok, &pCfg)
				cumulativeCostUSD += priced.RawActualCostUSD
				totalActualCostUSD += priced.RawActualCostUSD
				totalListBaselineCostUSD += priced.RawListBaselineCostUSD
				totalCacheSavingsUSD += priced.RawCacheSavingsUSD
				totalFlashCounterfactual += priced.RawFlashCounterfactualUSD
				totalProCounterfactual += priced.RawProCounterfactualUSD
				if priced.IsLongContext {
					longContextGenerations++
				}
				if priced.HasLongContextSurcharge {
					surchargeLongCtxGenerations++
					tRates, ok := pCfg.Tiers[priced.TierID]
					if !ok {
						tRates = pCfg.Tiers["flash"]
					}
					extraSurcharge := (math.Max(0, tRates.LongInputPer1M-tRates.InputPer1M)*float64(inTok) +
						math.Max(0, tRates.LongCacheReadPer1M-tRates.CacheReadPer1M)*float64(cacheTok) +
						math.Max(0, tRates.LongOutputPer1M-tRates.OutputPer1M)*float64(outTok)) / 1_000_000.0
					surchargeExtraCostUSD += extraSurcharge
				}
				pricingConf := priced.PricingConfidence
				if pricingConf == pricing.ConfidenceEstimatedAuto {
					estimatedTurnCount++
				}
				totalNewInputTokens += inTok
				totalCacheReadTokens += cacheTok
				totalOutputTokens += outTok
				if promptTok > peakContextTokens {
					peakContextTokens = promptTok
				}
				var createdPtr *string
				if step.CreatedAt != "" {
					c := step.CreatedAt
					createdPtr = &c
				}
				uTurn := userTurnNumber
				if uTurn < 1 {
					uTurn = 1
				}
				anom := "checkpoint_summary"
				turns = append(turns, models.Turn{
					GenerationIndex:         len(turns) + 1,
					UserTurn:                uTurn,
					StepIndex:               stepIdxVal,
					CreatedAt:               createdPtr,
					ModelName:               turnModel,
					ModelTier:               priced.TierID,
					PricingConfidence:       pricingConf,
					IsLongContext:           priced.IsLongContext,
					HasLongContextSurcharge: priced.HasLongContextSurcharge,
					InputTokens:             inTok,
					CacheReadTokens:         cacheTok,
					OutputTokens:            outTok,
					PromptTokens:            promptTok,
					CacheHitRate:            pricing.Round2(cacheHitRatio * 100.0),
					ActualCostUSD:           priced.ActualCostUSD,
					ListBaselineCostUSD:     priced.ListBaselineCostUSD,
					CacheSavingsUSD:         priced.CacheSavingsUSD,
					CumulativeCostUSD:       pricing.RoundUSD(cumulativeCostUSD),
					IsoFlashCostUSD:         priced.FlashCounterfactualUSD,
					IsoProCostUSD:           priced.ProCounterfactualUSD,
					Anomaly:                 &anom,
					ToolCallCount:           0,
					ThinkingChars:           len([]rune(step.Thinking)),
				})
			}

		case "PLANNER_RESPONSE":
			stepTsMs, hasStepTs := parseISOToMs(step.CreatedAt)
			stepExplicitModel := strings.TrimSpace(step.ModelName)
			if stepExplicitModel == "" {
				stepExplicitModel = strings.TrimSpace(step.Model)
			}
			if strings.EqualFold(stepExplicitModel, "inherit") {
				stepExplicitModel = ""
			}
			turnModel := currentTurnModel
			if stepExplicitModel != "" {
				turnModel = stepExplicitModel
			}
			if hm, ok := hookModelsByStep[stepIdxVal]; ok {
				turnModel = hm
			} else if hasStepTs && len(hookModelsTimeline) > 0 {
				for _, hme := range hookModelsTimeline {
					if hme.tsMs <= stepTsMs+5000 {
						turnModel = hme.modelName
					}
				}
			}
			if turnModel == "" {
				if activeModel != "" {
					turnModel = activeModel
				} else {
					turnModel = "auto"
				}
			}
			activeModel = turnModel

			inTok, cacheTok, outTok := extractStepTokens(step)
			promptTok := inTok + cacheTok
			cacheHitRatio := 0.0
			if promptTok > 0 {
				cacheHitRatio = float64(cacheTok) / float64(promptTok)
			}

			priced := pricing.PriceGeneration(turnModel, inTok, cacheTok, outTok, &pCfg)
			cumulativeCostUSD += priced.RawActualCostUSD
			totalActualCostUSD += priced.RawActualCostUSD
			totalListBaselineCostUSD += priced.RawListBaselineCostUSD
			totalCacheSavingsUSD += priced.RawCacheSavingsUSD
			totalFlashCounterfactual += priced.RawFlashCounterfactualUSD
			totalProCounterfactual += priced.RawProCounterfactualUSD
			if priced.IsLongContext {
				longContextGenerations++
			}
			if priced.HasLongContextSurcharge {
				surchargeLongCtxGenerations++
				tRates, ok := pCfg.Tiers[priced.TierID]
				if !ok {
					tRates = pCfg.Tiers["flash"]
				}
				extraSurcharge := (math.Max(0, tRates.LongInputPer1M-tRates.InputPer1M)*float64(inTok) +
					math.Max(0, tRates.LongCacheReadPer1M-tRates.CacheReadPer1M)*float64(cacheTok) +
					math.Max(0, tRates.LongOutputPer1M-tRates.OutputPer1M)*float64(outTok)) / 1_000_000.0
				surchargeExtraCostUSD += extraSurcharge
			}

			pricingConf := priced.PricingConfidence
			if pricingConf == pricing.ConfidenceEstimatedAuto {
				estimatedTurnCount++
			}
			isReadOnlyExp := len(step.ToolCalls) > 0
			for _, call := range step.ToolCalls {
				if !insights.IsReadOnlyInspectionTool(call.Name) {
					isReadOnlyExp = false
					break
				}
			}
			if pricingConf == pricing.ConfidenceExact && !pricing.IsFlashTier(priced.TierID) {
				turnFlashSave := math.Max(0, priced.RawActualCostUSD-priced.RawFlashCounterfactualUSD)
				exactFlashRightSizePotential += turnFlashSave
				if isReadOnlyExp {
					readOnlyFlashPotential += turnFlashSave
				}
			}

			var prevTurn *models.Turn
			if len(turns) > 0 {
				prevTurn = &turns[len(turns)-1]
			}
			compactedThisTurn := false
			var turnAnomaly *string
			if pendingCompaction {
				compactedThisTurn = true
				anom := "compaction"
				turnAnomaly = &anom
				pendingCompaction = false
			} else if prevTurn != nil && prevTurn.PromptTokens > 10000 && promptTok < int64(float64(prevTurn.PromptTokens)*0.65) {
				compactedThisTurn = true
				compactionCount++
				for _, fr := range fileReads {
					clear(fr.ranges)
				}
				anom := "compaction"
				turnAnomaly = &anom
				idxCopy := stepIdxVal
				diagnostics = append(diagnostics, models.Diagnostic{
					Severity:  "info",
					Kind:      "compaction_drop",
					StepIndex: &idxCopy,
					Message:   fmt.Sprintf("Context window compacted from %s to %s tokens at generation #%d.", insights.FormatInt(prevTurn.PromptTokens), insights.FormatInt(promptTok), len(turns)+1),
				})
			}

			if prevTurn == nil {
				var userBytes int64
				for _, w := range pendingWeights {
					userBytes += w.bytes
				}
				estUser := int64(math.Round(float64(userBytes) / 4.0))
				if estUser > promptTok {
					estUser = promptTok
				}
				baselineSystemTokens = promptTok - estUser
				if baselineSystemTokens < 0 {
					baselineSystemTokens = 0
				}
				attrTokens["system_schemas"] += baselineSystemTokens
				attrTokens["user_prompts"] += estUser
			} else {
				if !compactedThisTurn {
					warmNewInputTokens += inTok
					warmCacheReadTokens += cacheTok
				}
				deltaTok := promptTok - prevTurn.PromptTokens
				var totalPendBytes int64
				for _, w := range pendingWeights {
					totalPendBytes += w.bytes
				}
				if deltaTok > 0 && totalPendBytes > 0 {
					for _, item := range pendingWeights {
						share := int64(math.Round((float64(item.bytes) / float64(totalPendBytes)) * float64(deltaTok)))
						attrTokens[item.bucket] += share
						if item.consumerKey != "" {
							c := consumerMap[item.consumerKey]
							if c == nil {
								c = &models.ContextConsumer{
									Label:          item.consumerKey,
									Kind:           item.bucket,
									GenerationBorn: len(turns),
								}
								consumerMap[item.consumerKey] = c
							}
							c.Calls++
							c.Bytes += item.bytes
							c.InjectedTokens += share
						}
					}
				}
			}
			pendingWeights = pendingWeights[:0]

			if !compactedThisTurn && prevTurn != nil && promptTok >= 6144 && cacheHitRatio < 0.50 {
				cause := "prefix_mutation"
				var gapSec float64
				if prevTurn.CreatedAt != nil {
					if prevMs, ok := parseISOToMs(*prevTurn.CreatedAt); ok && hasStepTs {
						gapSec = float64(stepTsMs-prevMs) / 1000.0
					}
				}
				if prevTurn.ModelName != "" && turnModel != "" && prevTurn.ModelName != turnModel {
					cause = "model_switch"
				} else if gapSec >= 300 {
					cause = "ttl_expiry"
				}
				coldMissByCause[cause]++
				anom := cause
				turnAnomaly = &anom
				extra := pricing.RoundUSD(math.Max(0, priced.ActualCostUSD-priced.IdealWarmCostUSD))
				hitPct1 := math.Round(cacheHitRatio*1000.0) / 10.0
				coldMissEvents = append(coldMissEvents, models.ColdMissEvent{
					GenerationIndex: len(turns) + 1,
					StepIndex:       stepIdxVal,
					Cause:           cause,
					PromptTokens:    promptTok,
					CacheHitRate:    hitPct1,
					ExtraCostUSD:    extra,
				})
				causeHuman := map[string]string{
					"model_switch":    fmt.Sprintf("Mid-session model switch (%s -> %s)", prevTurn.ModelName, turnModel),
					"ttl_expiry":      fmt.Sprintf("Idle pause (%dm) expired prefix cache TTL", int(math.Round(gapSec/60.0))),
					"prefix_mutation": "System prompt / active customization prefix mutation",
				}[cause]
				idxCopy := stepIdxVal
				diagnostics = append(diagnostics, models.Diagnostic{
					Severity:     "warning",
					Kind:         "cache_miss",
					StepIndex:    &idxCopy,
					Cause:        cause,
					ExtraCostUSD: extra,
					Message:      fmt.Sprintf("Low prefix cache hit rate (%.1f%%) on generation #%d (%s tokens · +$%.4f extra). Root cause: %s.", cacheHitRatio*100.0, len(turns)+1, insights.FormatInt(promptTok), extra, causeHuman),
				})
			}

			totalNewInputTokens += inTok
			totalCacheReadTokens += cacheTok
			totalOutputTokens += outTok
			if promptTok > peakContextTokens {
				peakContextTokens = promptTok
			}

			callsJSONBytes, _ := json.Marshal(step.ToolCalls)
			pendingWeights = append(pendingWeights, pendingWeight{
				bucket: "model_thinking_output",
				bytes:  int64(len(step.Thinking) + len(step.Content) + len(callsJSONBytes)),
			})

			var createdPtr *string
			if step.CreatedAt != "" {
				c := step.CreatedAt
				createdPtr = &c
			}
			uTurn := userTurnNumber
			if uTurn < 1 {
				uTurn = 1
			}
			turns = append(turns, models.Turn{
				GenerationIndex:         len(turns) + 1,
				UserTurn:                uTurn,
				StepIndex:               stepIdxVal,
				CreatedAt:               createdPtr,
				ModelName:               turnModel,
				ModelTier:               priced.TierID,
				PricingConfidence:       pricingConf,
				IsLongContext:           priced.IsLongContext,
				HasLongContextSurcharge: priced.HasLongContextSurcharge,
				IsReadOnlyExploration:   isReadOnlyExp,
				InputTokens:             inTok,
				CacheReadTokens:         cacheTok,
				OutputTokens:            outTok,
				PromptTokens:            promptTok,
				CacheHitRate:            pricing.Round2(cacheHitRatio * 100.0),
				ActualCostUSD:           priced.ActualCostUSD,
				ListBaselineCostUSD:     priced.ListBaselineCostUSD,
				CacheSavingsUSD:         priced.CacheSavingsUSD,
				CumulativeCostUSD:       pricing.RoundUSD(cumulativeCostUSD),
				IsoFlashCostUSD:         priced.FlashCounterfactualUSD,
				IsoProCostUSD:           priced.ProCounterfactualUSD,
				Anomaly:                 turnAnomaly,
				ToolCallCount:           len(step.ToolCalls),
				ThinkingChars:           len([]rune(step.Thinking)),
			})

			for cIdx, call := range step.ToolCalls {
				var resultStep *rawStep
				if i+1+cIdx < len(steps) {
					cand := &steps[i+1+cIdx]
					if cand.Type != "PLANNER_RESPONSE" && cand.Type != "USER_INPUT" {
						resultStep = cand
					}
				}
				resContent := ""
				fallbackISO := step.CreatedAt
				resStatus := step.Status
				if resStatus == "" {
					resStatus = "DONE"
				}
				resStepIdx := stepIdxVal
				truncated := false
				if resultStep != nil {
					resContent = resultStep.Content
					if resultStep.CreatedAt != "" {
						fallbackISO = resultStep.CreatedAt
					}
					if resultStep.Status != "" {
						resStatus = resultStep.Status
					}
					if isToolResultError(resStatus, resContent) {
						resStatus = "ERROR"
					}
					if resultStep.StepIndex != nil {
						resStepIdx = *resultStep.StepIndex
					}
					truncated = len(resultStep.TruncatedFields) > 0
				}

				startedAt, completedAt, durationMs := ParseStepTimestamps(resContent, fallbackISO)
				strArgs := make(map[string]string, len(call.Args))
				for k, v := range call.Args {
					strArgs[k] = unquoteArg(v)
				}
				if activeCwd == "" {
					if argCwd := strings.TrimSpace(strArgs["Cwd"]); argCwd != "" {
						activeCwd = argCwd
					} else if argCwd := strings.TrimSpace(strArgs["cwd"]); argCwd != "" {
						activeCwd = argCwd
					}
				}
				if !hasHookBranch {
					if cmdL := strArgs["CommandLine"]; cmdL != "" {
						if br := extractTranscriptGitBranch(cmdL); br != "" {
							activeGitBranch = br
						}
					}
					if resContent != "" {
						if br := extractTranscriptGitBranch(resContent); br != "" {
							activeGitBranch = br
						}
					}
				}
				toolClass := insights.ClassifyToolCategory(call.Name, strArgs)
				outputBytes := int64(len(resContent))

				targetLabel := ""
				contextBucket := "subagent_mcp"
				consumerLabel := call.Name
				if consumerLabel == "" {
					consumerLabel = "tool"
				}
				if toolClass.Category == "filesystem" {
					contextBucket = "file_reads"
				} else if toolClass.Category == "shell" {
					contextBucket = "shell_outputs"
				}

				cleanPath := strArgs["Path"]
				if cleanPath == "" {
					cleanPath = strArgs["AbsolutePath"]
				}
				if cleanPath != "" {
					targetLabel = filepath.Base(cleanPath)
					if targetLabel == "" || targetLabel == "." || targetLabel == "/" {
						targetLabel = cleanPath
					}
					consumerLabel = fmt.Sprintf("%s: %s", call.Name, targetLabel)

					normPath := filepath.Clean(cleanPath)
					if call.Name == "edit_file" || call.Name == "write_file" {
						if fr := fileReads[normPath]; fr != nil {
							clear(fr.ranges)
						}
					}
					if call.Name == "read_file" || call.Name == "view_file" {
						startL := strArgs["StartLine"]
						if startL == "" {
							startL = "1"
						}
						endL := strArgs["EndLine"]
						if endL == "" {
							endL = "EOF"
						}
						offset := strArgs["ByteOffset"]
						if offset == "" {
							offset = strArgs["ContentOffset"]
						}
						rangeKey := fmt.Sprintf("%s:%s-%s", normPath, startL, endL)
						if offset != "" {
							rangeKey = fmt.Sprintf("%s@%s", rangeKey, offset)
						}
						fr := fileReads[normPath]
						if fr == nil {
							fr = &fileReadInfo{ranges: make(map[string]bool)}
							fileReads[normPath] = fr
							fileReadOrder = append(fileReadOrder, normPath)
						}
						fr.count++
						if fr.ranges[rangeKey] && outputBytes >= 256 && resStatus != "ERROR" {
							fr.exactRepeats++
							fr.repeatBytes += outputBytes
							dupReadEvents = append(dupReadEvents, carryEvent{genIdx: len(turns), bytes: outputBytes})
						}
						if resStatus != "ERROR" && outputBytes >= 256 {
							fr.ranges[rangeKey] = true
						}

						if skRef := insights.ParseSkillReadPath(cleanPath); skRef != nil {
							sk := skillMap[skRef.SkillName]
							if sk == nil {
								sk = &models.SkillUsage{
									SkillName: skRef.SkillName,
									Scope:     skRef.Scope,
								}
								skillMap[skRef.SkillName] = sk
							}
							sk.ReadCount++
							sk.BytesRead += outputBytes
							if skRef.IsEntrySkillMd {
								sk.EntryReads++
								if outputBytes > sk.EntryBytes {
									sk.EntryBytes = outputBytes
								}
							} else {
								sk.ReferenceReads++
							}
							skillReadEvents = append(skillReadEvents, carryEvent{
								genIdx:    len(turns),
								bytes:     outputBytes,
								skillName: skRef.SkillName,
							})
						}
					}
				} else if ts := strArgs["toolSummary"]; ts != "" {
					targetLabel = ts
					lbl := call.Name
					if lbl == "" {
						lbl = "tool"
					}
					consumerLabel = lbl + ": " + targetLabel
				} else if cmdL := strArgs["CommandLine"]; cmdL != "" {
					if len(cmdL) > 60 {
						targetLabel = cmdL[:60]
					} else {
						targetLabel = cmdL
					}
					consumerLabel = "run_command: " + targetLabel
				} else if tl := strArgs["ToolName"]; tl != "" {
					srv := strArgs["ServerName"]
					if srv == "" {
						srv = "mcp"
					}
					targetLabel = srv + "/" + tl
					consumerLabel = "mcp: " + targetLabel
				} else if q := strArgs["query"]; q != "" {
					if len(q) > 60 {
						targetLabel = q[:60]
					} else {
						targetLabel = q
					}
				} else if role := strArgs["Role"]; role != "" {
					targetLabel = role
					consumerLabel = "subagent: " + targetLabel
				}

				if call.Name == "invoke_subagent" {
					rawSubMod := strArgs["Model"]
					if rawSubMod == "" {
						rawSubMod = "inherit"
					}
					resolvedSubMod := rawSubMod
					if rawSubMod == "inherit" {
						resolvedSubMod = turnModel
					}
					childID, childPath := parseSubagentReference(resContent)
					tName := strArgs["TypeName"]
					if tName == "" {
						tName = "subagent"
					}
					rName := strArgs["Role"]
					if rName == "" {
						rName = "Subagent"
					}
					subagents = append(subagents, models.SubagentNode{
						StepIndex:           stepIdxVal,
						GenerationIndex:     len(turns),
						TypeName:            tName,
						Role:                rName,
						RequestedModel:      rawSubMod,
						Model:               resolvedSubMod,
						ChildConversationID: childID,
						ChildTranscriptPath: childPath,
						CreatedAt:           createdPtr,
						Children:            []models.SubagentNode{},
					})
				} else if call.Name == "swarm" && strings.EqualFold(strArgs["action"], "add") {
					childID, childPath := parseSubagentReference(resContent)
					rName := strArgs["name"]
					if rName == "" {
						if m := swarmNameRe.FindStringSubmatch(resContent); len(m) == 2 {
							rName = m[1]
						}
					}
					if rName == "" {
						rName = "swarm-worker"
					}
					rawSubMod := strArgs["model"]
					if rawSubMod == "" {
						if m := swarmModelRe.FindStringSubmatch(resContent); len(m) == 2 {
							rawSubMod = m[1]
						}
					}
					if rawSubMod == "" {
						rawSubMod = "inherit"
					}
					resolvedSubMod := rawSubMod
					if strings.EqualFold(rawSubMod, "inherit") {
						resolvedSubMod = turnModel
					}
					if childID != nil || childPath != nil {
						subagents = append(subagents, models.SubagentNode{
							StepIndex:           stepIdxVal,
							GenerationIndex:     len(turns),
							TypeName:            "swarm",
							Role:                rName,
							RequestedModel:      rawSubMod,
							Model:               resolvedSubMod,
							ChildConversationID: childID,
							ChildTranscriptPath: childPath,
							CreatedAt:           createdPtr,
							Children:            []models.SubagentNode{},
						})
					}
				}

				cKey := ""
				if outputBytes >= 512 {
					cKey = consumerLabel
				}
				pendingWeights = append(pendingWeights, pendingWeight{
					bucket:      contextBucket,
					bytes:       outputBytes,
					consumerKey: cKey,
				})

				cName := call.Name
				if cName == "" {
					cName = "unknown_tool"
				}
				toolCalls = append(toolCalls, models.ToolCall{
					Index:           len(toolCalls) + 1,
					GenerationIndex: len(turns),
					StepIndex:       resStepIdx,
					Name:            cName,
					Category:        toolClass.Category,
					MCPServer:       toolClass.MCPServer,
					Target:          targetLabel,
					Status:          resStatus,
					StartedAt:       startedAt,
					CompletedAt:     completedAt,
					DurationMs:      durationMs,
					OutputBytes:     outputBytes,
					Truncated:       truncated,
				})
			}
		}
	}

	if len(hookLatencyList) > 0 {
		hIdx := 0
		for idx := range toolCalls {
			if toolCalls[idx].DurationMs == nil && hIdx < len(hookLatencyList) {
				d := hookLatencyList[hIdx].durationMs
				toolCalls[idx].DurationMs = &d
				hIdx++
			}
		}
	}

	avgTierID := pricing.ClassifyModelTier(activeModel)
	avgTier, ok := pCfg.Tiers[avgTierID]
	if !ok {
		avgTier = pCfg.Tiers["flash"]
	}

	type genRateInfo struct {
		inRate    float64
		cacheRate float64
		isCompact bool
	}
	turnRateTable := make([]genRateInfo, len(turns))
	for idx, t := range turns {
		tr, hasTier := pCfg.Tiers[t.ModelTier]
		if !hasTier {
			tr = pCfg.Tiers["flash"]
		}
		inR, cacheR := tr.InputPer1M, tr.CacheReadPer1M
		if t.IsLongContext {
			inR, cacheR = tr.LongInputPer1M, tr.LongCacheReadPer1M
		}
		isComp := t.Anomaly != nil && *t.Anomaly == "compaction"
		turnRateTable[idx] = genRateInfo{
			inRate:    inR,
			cacheRate: cacheR,
			isCompact: isComp,
		}
	}

	genEstToolTok := make([]float64, len(turns)+1)
	for _, tc := range toolCalls {
		if tc.GenerationIndex >= 1 && tc.GenerationIndex <= len(turns) && tc.OutputBytes > 0 {
			genEstToolTok[tc.GenerationIndex] += float64(tc.OutputBytes) / 4.0
		}
	}

	forwardCarryCost := func(genIdx int, bytes int64) float64 {
		if bytes <= 0 || genIdx < 1 || genIdx >= len(turns) {
			return 0
		}
		if turnRateTable[genIdx].isCompact {
			return 0
		}
		estTok := float64(bytes) / 4.0
		availNew := float64(turns[genIdx].InputTokens)
		if availNew <= 0 {
			availNew = float64(turns[genIdx].PromptTokens)
		}
		if availNew <= 0 {
			return 0
		}
		if genEstToolTok[genIdx] > availNew && genEstToolTok[genIdx] > 0 {
			estTok *= availNew / genEstToolTok[genIdx]
		} else if estTok > availNew {
			estTok = availNew
		}
		cost := (estTok / 1_000_000.0) * turnRateTable[genIdx].inRate
		for k := genIdx + 1; k < len(turns); k++ {
			if turnRateTable[k].isCompact {
				break
			}
			carried := estTok
			if pTok := float64(turns[k].PromptTokens); pTok >= 0 && carried > pTok {
				carried = pTok
			}
			cost += (carried / 1_000_000.0) * turnRateTable[k].cacheRate
		}
		return cost
	}

	for idx := range toolCalls {
		tc := &toolCalls[idx]
		tc.CarryCostUSD = pricing.RoundUSD(forwardCarryCost(tc.GenerationIndex, tc.OutputBytes))
	}

	duplicateReads := make([]models.DuplicateRead, 0)
	var duplicateReadBytes int64
	for _, fp := range fileReadOrder {
		info := fileReads[fp]
		if info.count >= 2 {
			duplicateReadBytes += info.repeatBytes
			duplicateReads = append(duplicateReads, models.DuplicateRead{
				Path:         fp,
				ShortName:    filepath.Base(fp),
				ReadCount:    info.count,
				ExactRepeats: info.exactRepeats,
				WastedTokens: int64(math.Round(float64(info.repeatBytes) / 4.0)),
			})
		}
	}
	sort.SliceStable(duplicateReads, func(i, j int) bool {
		return duplicateReads[i].ReadCount > duplicateReads[j].ReadCount
	})
	limitDups := len(duplicateReads)
	if limitDups > 3 {
		limitDups = 3
	}
	for _, dup := range duplicateReads[:limitDups] {
		if dup.ExactRepeats > 0 {
			diagnostics = append(diagnostics, models.Diagnostic{
				Severity: "warning",
				Kind:     "duplicate_read",
				Message:  fmt.Sprintf("Duplicate identical file read on %q (%d total reads, %d exact range repeat · ~%s wasted tokens).", dup.ShortName, dup.ReadCount, dup.ExactRepeats, insights.FormatInt(dup.WastedTokens)),
			})
		}
	}

	type toolAgg struct {
		tb        models.ToolBreakdown
		durations []int64
	}
	toolAggMap := make(map[string]*toolAgg)
	for _, tc := range toolCalls {
		agg := toolAggMap[tc.Name]
		if agg == nil {
			agg = &toolAgg{
				tb: models.ToolBreakdown{
					Name:      tc.Name,
					Category:  tc.Category,
					MCPServer: tc.MCPServer,
				},
			}
			toolAggMap[tc.Name] = agg
		}
		agg.tb.Calls++
		if tc.Status == "ERROR" {
			agg.tb.Errors++
		}
		if tc.Truncated {
			agg.tb.TruncatedCalls++
		}
		if tc.DurationMs != nil {
			d := *tc.DurationMs
			agg.durations = append(agg.durations, d)
			agg.tb.TotalDurationMs += d
			agg.tb.TimedCalls++
			if d > agg.tb.MaxDurationMs {
				agg.tb.MaxDurationMs = d
			}
		}
		agg.tb.TotalOutputBytes += tc.OutputBytes
		agg.tb.CarryCostUSD = pricing.RoundUSD(agg.tb.CarryCostUSD + tc.CarryCostUSD)
	}

	toolBreakdown := make([]models.ToolBreakdown, 0, len(toolAggMap))
	for _, agg := range toolAggMap {
		sort.Slice(agg.durations, func(i, j int) bool { return agg.durations[i] < agg.durations[j] })
		if agg.tb.TimedCalls > 0 {
			avg := int64(math.Round(float64(agg.tb.TotalDurationMs) / float64(agg.tb.TimedCalls)))
			agg.tb.AvgDurationMs = &avg
		}
		agg.tb.P50DurationMs = insights.Percentile(agg.durations, 50)
		agg.tb.P95DurationMs = insights.Percentile(agg.durations, 95)
		toolBreakdown = append(toolBreakdown, agg.tb)
	}
	sort.Slice(toolBreakdown, func(i, j int) bool {
		if toolBreakdown[i].Calls != toolBreakdown[j].Calls {
			return toolBreakdown[i].Calls > toolBreakdown[j].Calls
		}
		return toolBreakdown[i].Name < toolBreakdown[j].Name
	})

	slowestTools := make([]models.ToolCall, 0)
	for _, tc := range toolCalls {
		if tc.DurationMs != nil {
			slowestTools = append(slowestTools, tc)
		}
	}
	sort.SliceStable(slowestTools, func(i, j int) bool {
		return *slowestTools[i].DurationMs > *slowestTools[j].DurationMs
	})
	if len(slowestTools) > 6 {
		slowestTools = slowestTools[:6]
	}

	largestTools := make([]models.ToolCall, len(toolCalls))
	copy(largestTools, toolCalls)
	sort.SliceStable(largestTools, func(i, j int) bool {
		return largestTools[i].OutputBytes > largestTools[j].OutputBytes
	})
	if len(largestTools) > 6 {
		largestTools = largestTools[:6]
	}

	waterfall := toolCalls
	if len(waterfall) > 30 {
		waterfall = waterfall[len(waterfall)-30:]
	}

	totalPromptTokens := totalNewInputTokens + totalCacheReadTokens
	overallHitRate := 0.0
	if totalPromptTokens > 0 {
		overallHitRate = (float64(totalCacheReadTokens) / float64(totalPromptTokens)) * 100.0
	}
	warmPromptTokens := warmNewInputTokens + warmCacheReadTokens
	var warmHitRate *float64
	if warmPromptTokens > 0 {
		v := pricing.Round2((float64(warmCacheReadTokens) / float64(warmPromptTokens)) * 100.0)
		warmHitRate = &v
	}
	var latestContextTokens int64
	if len(turns) > 0 {
		latestContextTokens = turns[len(turns)-1].PromptTokens
	}
	roundedActual := pricing.RoundUSD(totalActualCostUSD)
	roundedList := pricing.RoundUSD(totalListBaselineCostUSD)
	roundedSavings := pricing.RoundUSD(totalCacheSavingsUSD)
	roundedIsoFlash := pricing.RoundUSD(totalFlashCounterfactual)
	roundedIsoPro := pricing.RoundUSD(totalProCounterfactual)
	roundedSurcharge := pricing.RoundUSD(surchargeExtraCostUSD)

	cacheSavingsPct := 0.0
	if roundedList > 0 {
		cacheSavingsPct = (roundedSavings / roundedList) * 100.0
	}
	flashRightSizePotential := pricing.RoundUSD(exactFlashRightSizePotential)
	readOnlyFlashPotUSD := pricing.RoundUSD(readOnlyFlashPotential)
	summaryPricingConf := pricing.ConfidenceExact
	if len(turns) > 0 {
		if estimatedTurnCount == len(turns) {
			summaryPricingConf = pricing.ConfidenceEstimatedAuto
		} else if estimatedTurnCount > 0 {
			summaryPricingConf = "mixed"
		}
	} else if pricing.IsEstimatedModelTier(activeModel) {
		summaryPricingConf = pricing.ConfidenceEstimatedAuto
	}

	var sumAttr int64
	for _, v := range attrTokens {
		sumAttr += v
	}
	denomAttr := sumAttr
	if denomAttr < 1 {
		denomAttr = 1
	}
	catSpecs := []struct{ id, label, color string }{
		{"system_schemas", "System, Rules & Tool Schemas", "#818cf8"},
		{"file_reads", "Workspace & Skill File Reads", "#38bdf8"},
		{"shell_outputs", "Shell & Command Outputs", "#10b981"},
		{"subagent_mcp", "Subagent & MCP Payloads", "#f59e0b"},
		{"model_thinking_output", "Model Thinking & Tool Args", "#c084fc"},
		{"user_prompts", "User Prompts", "#fb7185"},
	}
	categories := make([]models.ContextCategory, 0, len(catSpecs))
	for _, cs := range catSpecs {
		tok := attrTokens[cs.id]
		categories = append(categories, models.ContextCategory{
			ID:       cs.id,
			Label:    cs.label,
			Color:    cs.color,
			Tokens:   tok,
			SharePct: math.Round((float64(tok)/float64(denomAttr))*1000.0) / 10.0,
		})
	}
	topConsumers := make([]models.ContextConsumer, 0, len(consumerMap))
	for _, c := range consumerMap {
		var rawCost float64
		born := c.GenerationBorn
		if born >= 0 && born < len(turns) && c.InjectedTokens > 0 && !turnRateTable[born].isCompact {
			tok := float64(c.InjectedTokens)
			rawCost = (tok / 1_000_000.0) * turnRateTable[born].inRate
			for k := born + 1; k < len(turns); k++ {
				if turnRateTable[k].isCompact {
					break
				}
				rawCost += (tok / 1_000_000.0) * turnRateTable[k].cacheRate
			}
		}
		cc := *c
		cc.CarryCostUSD = pricing.RoundUSD(rawCost)
		topConsumers = append(topConsumers, cc)
	}
	sort.Slice(topConsumers, func(i, j int) bool {
		if topConsumers[i].CarryCostUSD != topConsumers[j].CarryCostUSD {
			return topConsumers[i].CarryCostUSD > topConsumers[j].CarryCostUSD
		}
		if topConsumers[i].InjectedTokens != topConsumers[j].InjectedTokens {
			return topConsumers[i].InjectedTokens > topConsumers[j].InjectedTokens
		}
		return topConsumers[i].Label < topConsumers[j].Label
	})
	if len(topConsumers) > 8 {
		topConsumers = topConsumers[:8]
	}

	var coldMissExtraSum float64
	for _, e := range coldMissEvents {
		coldMissExtraSum += e.ExtraCostUSD
	}
	coldMissExtraSum = pricing.RoundUSD(coldMissExtraSum)
	dupReadTokens := int64(math.Round(float64(duplicateReadBytes) / 4.0))
	var dupReadCostRaw float64
	for _, ev := range dupReadEvents {
		dupReadCostRaw += forwardCarryCost(ev.genIdx, ev.bytes)
	}
	dupReadCost := pricing.RoundUSD(dupReadCostRaw)
	dupCountSum := 0
	for _, d := range duplicateReads {
		dupCountSum += d.ExactRepeats
	}
	wasteLedger := models.WasteLedger{
		TotalWasteUSD:        pricing.RoundUSD(coldMissExtraSum + dupReadCost),
		ColdMissCount:        len(coldMissEvents),
		ColdMissExtraCostUSD: coldMissExtraSum,
		ColdMissEvents:       coldMissEvents,
		DuplicateReadCount:   dupCountSum,
		DuplicateReadTokens:  dupReadTokens,
		DuplicateReadCostUSD: dupReadCost,
	}

	skillCarryBySkill := make(map[string]float64, len(skillMap))
	for _, ev := range skillReadEvents {
		skillCarryBySkill[ev.skillName] += forwardCarryCost(ev.genIdx, ev.bytes)
	}
	skillsList := make([]models.SkillUsage, 0, len(skillMap))
	for _, sk := range skillMap {
		item := *sk
		if item.EntryReads > 1 {
			item.RepeatReads = item.EntryReads - 1
		}
		item.EstimatedTokens = int64(math.Round(float64(item.BytesRead) / 4.0))
		item.CarryCostUSD = pricing.RoundUSD(skillCarryBySkill[item.SkillName])
		item.IsBloated = item.EntryBytes > 12*1024
		skillsList = append(skillsList, item)
	}
	sort.Slice(skillsList, func(i, j int) bool {
		if skillsList[i].BytesRead != skillsList[j].BytesRead {
			return skillsList[i].BytesRead > skillsList[j].BytesRead
		}
		return skillsList[i].SkillName < skillsList[j].SkillName
	})

	slashWorkflows := make([]models.SlashWorkflowUsage, 0, len(slashOrder))
	for _, wf := range slashOrder {
		slashWorkflows = append(slashWorkflows, models.SlashWorkflowUsage{Name: wf, Count: slashCounts[wf]})
	}
	sort.Slice(slashWorkflows, func(i, j int) bool {
		if slashWorkflows[i].Count != slashWorkflows[j].Count {
			return slashWorkflows[i].Count > slashWorkflows[j].Count
		}
		return slashWorkflows[i].Name < slashWorkflows[j].Name
	})
	skillInsights := models.SkillInsights{
		BaselineSystemTokens: baselineSystemTokens,
		Skills:               skillsList,
		SlashWorkflows:       slashWorkflows,
	}

	toolErrCount := stepErrCount
	truncCount := 0
	mcpCount := 0
	var truncExcessRaw float64
	for _, tc := range toolCalls {
		if tc.Status == "ERROR" {
			toolErrCount++
		}
		if tc.Truncated {
			truncCount++
			if tc.OutputBytes > 8192 && tc.CarryCostUSD > 0 {
				truncExcessRaw += tc.CarryCostUSD * (float64(tc.OutputBytes-8192) / float64(tc.OutputBytes))
			}
		}
		if tc.Category == "mcp" {
			mcpCount++
		}
	}
	errRatePct := 0.0
	if len(toolCalls) > 0 {
		errRatePct = math.Round((float64(toolErrCount)/float64(len(toolCalls)))*1000.0) / 10.0
	}
	toolInsights := models.ToolInsights{
		ErrorRatePct:            errRatePct,
		TruncatedCount:          truncCount,
		MCPCallCount:            mcpCount,
		TruncatedExcessCarryUSD: pricing.RoundUSD(truncExcessRaw),
	}

	cacheInsights := models.CacheInsights{
		OverallCacheHitRate:             pricing.Round2(overallHitRate),
		WarmCacheHitRate:                warmHitRate,
		ColdMissCount:                   len(coldMissEvents),
		ColdMissByCause:                 coldMissByCause,
		LongContextGenerations:          longContextGenerations,
		SurchargeLongContextGenerations: surchargeLongCtxGenerations,
		SurchargeExtraCostUSD:           roundedSurcharge,
	}

	summary := models.Summary{
		Generations:                len(turns),
		ParentGenerations:          len(turns),
		SubagentGenerations:        0,
		UserTurns:                  userTurnNumber,
		ToolCallCount:              len(toolCalls),
		ToolErrorCount:             toolErrCount,
		SubagentCount:              len(subagents),
		CompactionCount:            compactionCount,
		PricingConfidence:          summaryPricingConf,
		EstimatedTurnCount:         estimatedTurnCount,
		TotalNewInputTokens:        totalNewInputTokens,
		TotalCacheReadTokens:       totalCacheReadTokens,
		TotalPromptTokens:          totalPromptTokens,
		TotalOutputTokens:          totalOutputTokens,
		WarmNewInputTokens:         warmNewInputTokens,
		WarmCacheReadTokens:        warmCacheReadTokens,
		LatestContextTokens:        latestContextTokens,
		PeakContextTokens:          peakContextTokens,
		TreePeakContextTokens:      peakContextTokens,
		TreeLongContextGenerations: longContextGenerations,
		TreeSurchargeTurns:         surchargeLongCtxGenerations,
		OverallCacheHitRate:        pricing.Round2(overallHitRate),
		WarmCacheHitRate:           warmHitRate,
		ActualCostUSD:              roundedActual,
		ParentCostUSD:              roundedActual,
		SubagentCostUSD:            0,
		ParentCostSharePct:         100.0,
		SubagentCostSharePct:       0.0,
		ListBaselineCostUSD:        roundedList,
		CacheSavingsUSD:            roundedSavings,
		CacheSavingsPct:            pricing.Round2(cacheSavingsPct),
		FlashRightSizePotentialUSD: flashRightSizePotential,
		ReadOnlyFlashPotentialUSD:  readOnlyFlashPotUSD,
		IsoFlashCostUSD:            roundedIsoFlash,
		IsoProCostUSD:              roundedIsoPro,
	}

	governance := insights.BuildGovernanceReport(insights.GovernanceInput{
		Scope:         "session",
		Summary:       summary,
		CacheInsights: cacheInsights,
		SkillInsights: skillInsights,
		ToolInsights:  toolInsights,
		WasteLedger:   wasteLedger,
		SubagentCount: len(subagents),
		Turns:         turns,
		ToolCalls:     toolCalls,
		SubagentNodes: subagents,
		PricingConfig: &pCfg,
	})

	tasks := []models.BackgroundTask{}
	if opts.ConvDir != "" {
		tasks = InspectBackgroundTasks(opts.ConvDir)
	}
	processes := []models.ProcessInfo{}
	if opts.IncludeLiveProcesses {
		processes = SampleWorkspaceProcesses(activeCwd)
	}

	if activeModel == "" {
		activeModel = "auto"
	}
	var cwdPtr *string
	if activeCwd != "" {
		c := activeCwd
		cwdPtr = &c
	}
	cidCopy := convID

	return models.SessionPulse{
		Mode:           "live",
		ConversationID: &cidCopy,
		Cwd:            cwdPtr,
		CwdMatched:     false,
		GitBranch:      activeGitBranch,
		HeadSHA:        activeHeadSHA,
		ActiveModel:    activeModel,
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339Nano),
		Pricing: models.PulsePricing{
			Currency:        pCfg.Currency,
			HasOverrides:    pCfg.HasOverrides,
			ActiveTierRates: avgTier,
		},
		Conversations:   []models.ConversationMeta{},
		Summary:         summary,
		ParentSummary:   summary,
		SubagentSummary: models.SubagentSummary{},
		Turns:           turns,
		ModelBreakdown:  buildModelBreakdownFromTurns(turns, nil),
		ContextAttribution: models.ContextAttribution{
			IsEstimated:           true,
			Methodology:           "Byte-proportioned estimate scaled to measured latest prompt tokens",
			TotalAttributedTokens: sumAttr,
			Categories:            categories,
			TopConsumers:          topConsumers,
		},
		WasteLedger:      wasteLedger,
		SkillInsights:    skillInsights,
		ToolInsights:     toolInsights,
		CacheInsights:    cacheInsights,
		Governance:       governance,
		ToolBreakdown:    toolBreakdown,
		SlowestTools:     slowestTools,
		LargestTools:     largestTools,
		ToolWaterfall:    waterfall,
		DuplicateReads:   duplicateReads,
		Subagents:        subagents,
		SubagentTree:     []models.SubagentNode{},
		Diagnostics:      diagnostics,
		Tasks:            tasks,
		Processes:        processes,
		ProcessesSampled: opts.IncludeLiveProcesses,
	}
}

func AnalyzeTranscriptText(rawJSONL string, opts AnalyzeOptions) models.SessionPulse {
	return AnalyzeTranscriptReader(strings.NewReader(rawJSONL), opts)
}

func ComputeFreshness(mode string, transcriptMtimeMs, serverTimeMs int64) *models.FreshnessInfo {
	switch mode {
	case "demo":
		return &models.FreshnessInfo{Status: "demo", AgeMs: 0, ActiveTurnStreaming: false}
	case "empty":
		return &models.FreshnessInfo{Status: "empty", AgeMs: 0, ActiveTurnStreaming: false}
	}
	if transcriptMtimeMs <= 0 {
		return &models.FreshnessInfo{Status: "idle", AgeMs: 0, ActiveTurnStreaming: false}
	}
	age := serverTimeMs - transcriptMtimeMs
	if age < 0 {
		age = 0
	}
	status := "idle"
	if age <= 60_000 {
		status = "live"
	}
	return &models.FreshnessInfo{
		Status:              status,
		AgeMs:               age,
		ActiveTurnStreaming: age <= 5_000,
	}
}

func fileStampKey(p string) string {
	if p == "" {
		return "0:0"
	}
	st, err := os.Stat(p)
	if err != nil {
		return "0:0"
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
}

func analyzeTranscriptCached(transcriptPath, conversationID, convDir string, hookEvents []models.HookEvent, dataDir string, pCfg *pricing.Config, inheritedModel string, includeLiveProcesses bool) (models.SessionPulse, error) {
	st, err := os.Stat(transcriptPath)
	if err != nil {
		return models.SessionPulse{}, err
	}
	pricingSig := "default"
	if pCfg != nil {
		if rawP, merr := json.Marshal(pCfg.Tiers); merr == nil {
			pricingSig = pCfg.Currency + "|" + string(rawP)
		}
	}
	pricingFileSig := fileStampKey(filepath.Join(dataDir, "pricing.json"))
	eventsFileSig := fileStampKey(filepath.Join(dataDir, "events.jsonl"))
	hookCount := 0
	for _, ev := range hookEvents {
		if ev.ConversationID == conversationID {
			hookCount++
		}
	}
	cacheKey := fmt.Sprintf("%s:%d:%d:%s:%s:%s:%d:%s", transcriptPath, st.ModTime().UnixNano(), st.Size(), pricingFileSig, pricingSig, eventsFileSig, hookCount, inheritedModel)

	now := time.Now().UTC()
	nowMs := now.UnixMilli()
	mtimeMs := st.ModTime().UnixMilli()

	cacheMu.Lock()
	rawCached, hit := transcriptParseCache[cacheKey]
	cacheMu.Unlock()
	if hit {
		var cloned models.SessionPulse
		if json.Unmarshal(rawCached, &cloned) == nil {
			cloned.GeneratedAt = now.Format(time.RFC3339Nano)
			cloned.ServerTimeMs = nowMs
			cloned.TranscriptMtimeMs = mtimeMs
			cloned.Freshness = ComputeFreshness("live", mtimeMs, nowMs)
			if convDir != "" {
				cloned.Tasks = InspectBackgroundTasks(convDir)
			}
			if includeLiveProcesses {
				cwd := ""
				if cloned.Cwd != nil {
					cwd = *cloned.Cwd
				}
				cloned.Processes = SampleWorkspaceProcesses(cwd)
				cloned.ProcessesSampled = true
			}
			return cloned, nil
		}
	}

	f, err := os.Open(transcriptPath)
	if err != nil {
		return models.SessionPulse{}, err
	}
	parsed := AnalyzeTranscriptReader(f, AnalyzeOptions{
		ConversationID:       conversationID,
		HookEvents:           hookEvents,
		ConvDir:              convDir,
		DataDir:              dataDir,
		PricingConfig:        pCfg,
		InheritedModel:       inheritedModel,
		IncludeLiveProcesses: false,
	})
	_ = f.Close()

	parsed.GeneratedAt = now.Format(time.RFC3339Nano)
	parsed.ServerTimeMs = nowMs
	parsed.TranscriptMtimeMs = mtimeMs
	parsed.Freshness = ComputeFreshness("live", mtimeMs, nowMs)

	if serialized, err := json.Marshal(parsed); err == nil {
		cacheMu.Lock()
		if len(transcriptParseCache) > 200 {
			for k := range transcriptParseCache {
				delete(transcriptParseCache, k)
				break
			}
		}
		transcriptParseCache[cacheKey] = serialized
		cacheMu.Unlock()
	}

	if includeLiveProcesses {
		cwd := ""
		if parsed.Cwd != nil {
			cwd = *parsed.Cwd
		}
		parsed.Processes = SampleWorkspaceProcesses(cwd)
		parsed.ProcessesSampled = true
	}
	return parsed, nil
}

func buildSubagentRollupRecursive(parentPulse *models.SessionPulse, allConvMap map[string]*models.ConversationMeta, hookEvents []models.HookEvent, dataDir string, pCfg *pricing.Config, visited map[string]bool, depth int) ([]models.SubagentNode, []models.SubagentNode, []models.SessionPulse) {
	treeNodes := make([]models.SubagentNode, 0, len(parentPulse.Subagents))
	flatDesc := make([]models.SubagentNode, 0)
	ownPulses := make([]models.SessionPulse, 0)

	leafPricingConf := func(modelName string) string {
		if pricing.IsEstimatedModelTier(modelName) {
			return pricing.ConfidenceEstimatedAuto
		}
		return pricing.ConfidenceExact
	}

	for _, sub := range parentPulse.Subagents {
		var childID string
		if sub.ChildConversationID != nil {
			childID = *sub.ChildConversationID
		}
		var childEntry *models.ConversationMeta
		if childID != "" {
			childEntry = allConvMap[childID]
		}
		resolvedTranscript := ""
		if childEntry != nil {
			resolvedTranscript = childEntry.TranscriptPath
		}
		if resolvedTranscript == "" && sub.ChildTranscriptPath != nil && *sub.ChildTranscriptPath != "" {
			if st, err := os.Stat(*sub.ChildTranscriptPath); err == nil && !st.IsDir() {
				childConvDir := filepath.Clean(filepath.Join(filepath.Dir(*sub.ChildTranscriptPath), "..", ".."))
				resolvedTranscript = resolveBestTranscriptPath(childConvDir, *sub.ChildTranscriptPath)
				cid := childID
				if cid == "" {
					cid = filepath.Base(childConvDir)
				}
				childEntry = &models.ConversationMeta{
					ConversationID: cid,
					TranscriptPath: resolvedTranscript,
					ConvDir:        childConvDir,
				}
			}
		}

		effectiveInherited := sub.Model
		if sub.Model == "" || sub.Model == "inherit" || (sub.RequestedModel == "inherit" && sub.Model == "auto" && parentPulse.ActiveModel != "" && parentPulse.ActiveModel != "auto") {
			effectiveInherited = parentPulse.ActiveModel
		}

		if resolvedTranscript == "" || (childID != "" && visited[childID]) || depth > 5 {
			leaf := sub
			if effectiveInherited != "" {
				leaf.Model = effectiveInherited
			}
			leaf.PricingConfidence = leafPricingConf(leaf.Model)
			leaf.Depth = depth
			leaf.Children = []models.SubagentNode{}
			treeNodes = append(treeNodes, leaf)
			flatDesc = append(flatDesc, leaf)
			continue
		}

		if childID != "" {
			visited[childID] = true
		}
		childPulse, err := analyzeTranscriptCached(resolvedTranscript, childEntry.ConversationID, childEntry.ConvDir, hookEvents, dataDir, pCfg, effectiveInherited, false)
		if err != nil {
			leaf := sub
			if effectiveInherited != "" {
				leaf.Model = effectiveInherited
			}
			leaf.PricingConfidence = leafPricingConf(leaf.Model)
			leaf.Depth = depth
			leaf.Children = []models.SubagentNode{}
			treeNodes = append(treeNodes, leaf)
			flatDesc = append(flatDesc, leaf)
			continue
		}

		nestedTree, nestedFlat, nestedPulses := buildSubagentRollupRecursive(&childPulse, allConvMap, hookEvents, dataDir, pCfg, visited, depth+1)
		ownS := childPulse.Summary

		var childrenCost, childrenSavings, childrenIsoFlash, childrenIsoPro float64
		var childrenPrompt, childrenOutput int64
		var childrenGens int
		for _, d := range nestedFlat {
			childrenCost += d.OwnCostUSD
			childrenSavings += d.OwnCacheSavingsUSD
			childrenIsoFlash += d.OwnIsoFlashCostUSD
			childrenIsoPro += d.OwnIsoProCostUSD
			childrenPrompt += d.OwnPromptTokens
			childrenOutput += d.OwnOutputTokens
			childrenGens += d.OwnGenerations
		}

		resolvedAct := childPulse.ActiveModel
		if resolvedAct == "" {
			resolvedAct = effectiveInherited
		}
		if resolvedAct == "" {
			resolvedAct = sub.Model
		}

		inspCalls := 0
		allReadOnlyOrMsg := true
		for _, tb := range childPulse.ToolBreakdown {
			if insights.IsReadOnlyInspectionTool(tb.Name) {
				inspCalls += tb.Calls
			} else if tb.Name != "send_message" {
				allReadOnlyOrMsg = false
			}
		}
		isSubReadOnly := inspCalls >= 1 && allReadOnlyOrMsg

		var subSkillBloat float64
		for _, sk := range childPulse.SkillInsights.Skills {
			subSkillBloat += insights.SkillAvoidableSavingsUSD(sk)
		}

		ownReadOnlyFlash := ownS.ReadOnlyFlashPotentialUSD
		if isSubReadOnly && ownS.FlashRightSizePotentialUSD > ownReadOnlyFlash {
			ownReadOnlyFlash = ownS.FlashRightSizePotentialUSD
		}
		nodeConf := ownS.PricingConfidence
		if nodeConf == "" {
			nodeConf = leafPricingConf(resolvedAct)
		}

		node := sub
		node.ConversationID = childEntry.ConversationID
		node.Depth = depth
		node.Model = resolvedAct
		node.ActiveModel = resolvedAct
		node.PricingConfidence = nodeConf
		node.IsReadOnly = isSubReadOnly
		node.SurchargeCliffGenerations = childPulse.CacheInsights.SurchargeLongContextGenerations
		node.OwnGenerations = ownS.Generations
		node.OwnNewInputTokens = ownS.TotalNewInputTokens
		node.OwnCacheReadTokens = ownS.TotalCacheReadTokens
		node.OwnWarmNewInputTokens = ownS.WarmNewInputTokens
		node.OwnWarmCacheReadTokens = ownS.WarmCacheReadTokens
		node.OwnPromptTokens = ownS.TotalPromptTokens
		node.OwnOutputTokens = ownS.TotalOutputTokens
		node.OwnCostUSD = ownS.ActualCostUSD
		node.OwnListBaselineUSD = ownS.ListBaselineCostUSD
		node.OwnCacheSavingsUSD = ownS.CacheSavingsUSD
		node.OwnFlashPotentialUSD = ownS.FlashRightSizePotentialUSD
		node.OwnReadOnlyFlashPotentialUSD = ownReadOnlyFlash
		node.OwnSurchargeCostUSD = childPulse.CacheInsights.SurchargeExtraCostUSD
		node.OwnColdMissCostUSD = childPulse.WasteLedger.ColdMissExtraCostUSD
		node.OwnDupReadCostUSD = childPulse.WasteLedger.DuplicateReadCostUSD
		node.OwnSkillBloatCostUSD = pricing.RoundUSD(subSkillBloat)
		node.OwnIsoFlashCostUSD = ownS.IsoFlashCostUSD
		node.OwnIsoProCostUSD = ownS.IsoProCostUSD
		node.OwnToolCalls = ownS.ToolCallCount
		node.OwnToolErrors = ownS.ToolErrorCount
		node.Generations = ownS.Generations + childrenGens
		node.TotalPromptTokens = ownS.TotalPromptTokens + childrenPrompt
		node.TotalOutputTokens = ownS.TotalOutputTokens + childrenOutput
		node.LatestContextTokens = ownS.LatestContextTokens
		node.PeakContextTokens = ownS.PeakContextTokens
		node.LongContextGenerations = childPulse.CacheInsights.LongContextGenerations
		node.OverallCacheHitRate = ownS.OverallCacheHitRate
		node.WarmCacheHitRate = ownS.WarmCacheHitRate
		node.ActualCostUSD = pricing.RoundUSD(ownS.ActualCostUSD + childrenCost)
		node.CacheSavingsUSD = pricing.RoundUSD(ownS.CacheSavingsUSD + childrenSavings)
		node.IsoFlashCostUSD = pricing.RoundUSD(ownS.IsoFlashCostUSD + childrenIsoFlash)
		node.IsoProCostUSD = pricing.RoundUSD(ownS.IsoProCostUSD + childrenIsoPro)
		node.Children = nestedTree

		treeNodes = append(treeNodes, node)
		flatDesc = append(flatDesc, node)
		flatDesc = append(flatDesc, nestedFlat...)
		ownPulses = append(ownPulses, childPulse)
		ownPulses = append(ownPulses, nestedPulses...)
	}

	return treeNodes, flatDesc, ownPulses
}

func InspectBackgroundTasks(convDir string) []models.BackgroundTask {
	tasksDir := filepath.Join(convDir, ".system_generated", "tasks")
	entries, err := os.ReadDir(tasksDir)
	if err != nil {
		return []models.BackgroundTask{}
	}
	var out []models.BackgroundTask
	nowMs := time.Now().UnixMilli()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		fullPath := filepath.Join(tasksDir, entry.Name())
		st, err := os.Stat(fullPath)
		if err != nil {
			continue
		}
		tail := ""
		if f, err := os.Open(fullPath); err == nil {
			off := st.Size() - 512
			if off < 0 {
				off = 0
			}
			buf := make([]byte, 512)
			n, _ := f.ReadAt(buf, off)
			tail = string(buf[:n])
			_ = f.Close()
		}
		status := "idle"
		if strings.Contains(strings.ToLower(tail), "command exited with code") {
			status = "completed"
		} else if nowMs-st.ModTime().UnixMilli() < 30000 {
			status = "running"
		}
		out = append(out, models.BackgroundTask{
			TaskID:    strings.TrimSuffix(entry.Name(), ".log"),
			SizeBytes: st.Size(),
			UpdatedAt: st.ModTime().UTC().Format(time.RFC3339Nano),
			Status:    status,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	if len(out) > 10 {
		out = out[:10]
	}
	if out == nil {
		return []models.BackgroundTask{}
	}
	return out
}

func redactCLISecrets(cmd string) string {
	s := secretKVRe.ReplaceAllString(cmd, "$1=[REDACTED]")
	return secretBearerRe.ReplaceAllString(s, "Bearer [REDACTED]")
}

func SampleWorkspaceProcesses(activeCwd string) []models.ProcessInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-eo", "pid=,ppid=,pcpu=,rss=,etime=,comm=,args=")
	raw, err := cmd.Output()
	if err != nil {
		return []models.ProcessInfo{}
	}
	var rows []models.ProcessInfo
	for _, rawLine := range strings.Split(string(raw), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		m := psLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pid, _ := strconv.Atoi(m[1])
		ppid, _ := strconv.Atoi(m[2])
		cpu, _ := strconv.ParseFloat(m[3], 64)
		rssKB, _ := strconv.ParseFloat(m[4], 64)
		elapsed, comm, args := m[5], m[6], m[7]

		matchesCwd := activeCwd != "" && strings.Contains(args, activeCwd)
		if !matchesCwd && !procCmdRe.MatchString(comm) && !procCmdRe.MatchString(args) {
			continue
		}
		if strings.Contains(args, "ps -eo pid=") {
			continue
		}
		preview := redactCLISecrets(args)
		if len(preview) > 96 {
			preview = preview[:96]
		}
		rows = append(rows, models.ProcessInfo{
			PID:         pid,
			PPID:        ppid,
			CPUPercent:  cpu,
			RSSMiB:      math.Round((rssKB/1024.0)*10.0) / 10.0,
			Elapsed:     elapsed,
			Command:     comm,
			ArgsPreview: preview,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CPUPercent != rows[j].CPUPercent {
			return rows[i].CPUPercent > rows[j].CPUPercent
		}
		return rows[i].RSSMiB > rows[j].RSSMiB
	})
	if len(rows) > 12 {
		rows = rows[:12]
	}
	if rows == nil {
		return []models.ProcessInfo{}
	}
	return rows
}

func normalizeWorkspacePath(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return filepath.Clean(abs)
}

func matchWorkspaceDistance(sessionCwd *string, preferCwd string) (int, int, bool) {
	if sessionCwd == nil || *sessionCwd == "" || preferCwd == "" {
		return 0, 0, false
	}
	sess := normalizeWorkspacePath(*sessionCwd)
	pref := normalizeWorkspacePath(preferCwd)
	if sess == "" || pref == "" {
		return 0, 0, false
	}
	sep := string(filepath.Separator)
	if pref == sess || strings.HasPrefix(pref, sess+sep) {
		return 2, len(sess), true
	}
	if strings.HasPrefix(sess, pref+sep) {
		return 1, len(pref), true
	}
	return 0, 0, false
}

func buildEmptySessionPulse(dataDir, preferCwd string) models.SessionPulse {
	pCfg := pricing.LoadConfig(dataDir)
	summary := models.Summary{}
	cacheInsights := models.CacheInsights{
		ColdMissByCause: map[string]int{"model_switch": 0, "ttl_expiry": 0, "prefix_mutation": 0, "compaction": 0},
	}
	skillInsights := models.SkillInsights{
		Skills:         []models.SkillUsage{},
		SlashWorkflows: []models.SlashWorkflowUsage{},
	}
	toolInsights := models.ToolInsights{}
	wasteLedger := models.WasteLedger{
		ColdMissEvents: []models.ColdMissEvent{},
	}
	gov := insights.BuildGovernanceReport(insights.GovernanceInput{
		Scope:         "session",
		Summary:       summary,
		CacheInsights: cacheInsights,
		SkillInsights: skillInsights,
		ToolInsights:  toolInsights,
		WasteLedger:   wasteLedger,
	})
	var cwdPtr *string
	if norm := normalizeWorkspacePath(preferCwd); norm != "" {
		cwdPtr = &norm
	}
	now := time.Now().UTC()
	empty := models.SessionPulse{
		Mode:              "empty",
		Title:             "No active session",
		Cwd:               cwdPtr,
		CwdMatched:        false,
		ActiveModel:       "auto",
		GeneratedAt:       now.Format(time.RFC3339Nano),
		ServerTimeMs:      now.UnixMilli(),
		TranscriptMtimeMs: 0,
		Freshness:         ComputeFreshness("empty", 0, now.UnixMilli()),
		Pricing: models.PulsePricing{
			Currency:        pCfg.Currency,
			HasOverrides:    pCfg.HasOverrides,
			ActiveTierRates: pCfg.Tiers["flash"],
		},
		Conversations: []models.ConversationMeta{},
		Summary:       summary,
		ParentSummary: summary,
		Turns:          []models.Turn{},
		ModelBreakdown: []models.ModelUsageRow{},
		ContextAttribution: models.ContextAttribution{
			IsEstimated:  true,
			Methodology:  "Byte-proportioned estimate scaled to measured latest prompt tokens",
			Categories:   []models.ContextCategory{},
			TopConsumers: []models.ContextConsumer{},
		},
		WasteLedger:      wasteLedger,
		SkillInsights:    skillInsights,
		ToolInsights:     toolInsights,
		CacheInsights:    cacheInsights,
		Governance:       gov,
		ToolBreakdown:    []models.ToolBreakdown{},
		SlowestTools:     []models.ToolCall{},
		LargestTools:     []models.ToolCall{},
		ToolWaterfall:    []models.ToolCall{},
		DuplicateReads:   []models.DuplicateRead{},
		Subagents:        []models.SubagentNode{},
		SubagentTree:     []models.SubagentNode{},
		Diagnostics:      []models.Diagnostic{},
		Tasks:            []models.BackgroundTask{},
		Processes:        []models.ProcessInfo{},
		ProcessesSampled: true,
	}
	hud := insights.BuildEngineerHudModel(&empty, meta.ReadDiskVersion())
	empty.Hud = &hud
	return empty
}

type PulseOptions struct {
	ConversationID       string
	Demo                 bool
	DataDir              string
	PreferCwd            string
	IncludeLiveProcesses bool
	AllowDemoFallback    bool
	AllConvMap           map[string]*models.ConversationMeta
}

func GetSessionPulse(opts PulseOptions) models.SessionPulse {
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	if opts.Demo {
		if strings.HasPrefix(opts.ConversationID, "demo-sub-") {
			return GetDemoSubagentTelemetry(dataDir, opts.ConversationID)
		}
		return GetDemoTelemetry(dataDir, nil)
	}

	allConvMap := opts.AllConvMap
	if allConvMap == nil {
		allConvMap = DiscoverAllConversationsMap(DiscoverOptions{DataDir: dataDir})
	}

	var allRoots []*models.ConversationMeta
	for _, c := range allConvMap {
		if !c.IsSubagent {
			allRoots = append(allRoots, c)
		}
	}
	sort.Slice(allRoots, func(i, j int) bool {
		return allRoots[i].UpdatedAtMs > allRoots[j].UpdatedAtMs
	})
	roots := allRoots
	if len(roots) > 30 {
		roots = roots[:30]
	}

	var selected *models.ConversationMeta
	cwdMatched := false

	if opts.ConversationID != "" {
		selected = allConvMap[opts.ConversationID]
		if selected != nil && opts.PreferCwd != "" {
			_, _, cwdMatched = matchWorkspaceDistance(selected.Cwd, opts.PreferCwd)
		}
	}

	if selected == nil && opts.PreferCwd != "" && len(allRoots) > 0 {
		type scoredCand struct {
			c        *models.ConversationMeta
			kind     int
			matchLen int
		}
		var scored []scoredCand
		for _, c := range allRoots {
			if k, ml, ok := matchWorkspaceDistance(c.Cwd, opts.PreferCwd); ok {
				scored = append(scored, scoredCand{c: c, kind: k, matchLen: ml})
			}
		}
		if len(scored) > 0 {
			sort.Slice(scored, func(i, j int) bool {
				if scored[i].kind != scored[j].kind {
					return scored[i].kind > scored[j].kind
				}
				if scored[i].matchLen != scored[j].matchLen {
					return scored[i].matchLen > scored[j].matchLen
				}
				return scored[i].c.UpdatedAtMs > scored[j].c.UpdatedAtMs
			})
			selected = scored[0].c
			cwdMatched = true
		}
	}

	if selected == nil && len(roots) > 0 {
		selected = roots[0]
	}
	if selected == nil && len(allConvMap) > 0 {
		var anyList []*models.ConversationMeta
		for _, c := range allConvMap {
			anyList = append(anyList, c)
		}
		sort.Slice(anyList, func(i, j int) bool {
			return anyList[i].UpdatedAtMs > anyList[j].UpdatedAtMs
		})
		selected = anyList[0]
	}

	if selected == nil {
		if !opts.AllowDemoFallback {
			return buildEmptySessionPulse(dataDir, opts.PreferCwd)
		}
		reason := "No local session transcripts found yet — showing interactive Local Demo Mode."
		return GetDemoTelemetry(dataDir, &reason)
	}

	hookEvents := ReadHookEvents(dataDir)
	pCfg := pricing.LoadConfig(dataDir)
	pulse, err := analyzeTranscriptCached(selected.TranscriptPath, selected.ConversationID, selected.ConvDir, hookEvents, dataDir, &pCfg, "", opts.IncludeLiveProcesses)
	if err != nil {
		if !opts.AllowDemoFallback {
			return buildEmptySessionPulse(dataDir, opts.PreferCwd)
		}
		reason := "Unable to read local session transcript — showing interactive Local Demo Mode."
		return GetDemoTelemetry(dataDir, &reason)
	}

	visited := map[string]bool{selected.ConversationID: true}
	treeNodes, flatDesc, subPulses := buildSubagentRollupRecursive(&pulse, allConvMap, hookEvents, dataDir, &pCfg, visited, 1)

	if len(flatDesc) > 0 {
		var subNew, subCache, subWarmNew, subWarmCache, subOut, maxSubPeak int64
		var subCost, subList, subSave, subFlash, subSubROFlash, subIsoFlash, subIsoPro float64
		var subGens, subTools, subErrs, subEstTurns int
		for _, d := range flatDesc {
			subNew += d.OwnNewInputTokens
			subCache += d.OwnCacheReadTokens
			subWarmNew += d.OwnWarmNewInputTokens
			subWarmCache += d.OwnWarmCacheReadTokens
			subOut += d.OwnOutputTokens
			subCost += d.OwnCostUSD
			subList += d.OwnListBaselineUSD
			subSave += d.OwnCacheSavingsUSD
			subFlash += d.OwnFlashPotentialUSD
			subSubROFlash += d.OwnReadOnlyFlashPotentialUSD
			subIsoFlash += d.OwnIsoFlashCostUSD
			subIsoPro += d.OwnIsoProCostUSD
			subGens += d.OwnGenerations
			subTools += d.OwnToolCalls
			subErrs += d.OwnToolErrors
			if d.PeakContextTokens > maxSubPeak {
				maxSubPeak = d.PeakContextTokens
			}
		}
		for _, sp := range subPulses {
			subEstTurns += sp.Summary.EstimatedTurnCount
			pulse.WasteLedger.ColdMissCount += sp.WasteLedger.ColdMissCount
			pulse.WasteLedger.ColdMissExtraCostUSD = pricing.RoundUSD(pulse.WasteLedger.ColdMissExtraCostUSD + sp.WasteLedger.ColdMissExtraCostUSD)
			pulse.WasteLedger.DuplicateReadCount += sp.WasteLedger.DuplicateReadCount
			pulse.WasteLedger.DuplicateReadTokens += sp.WasteLedger.DuplicateReadTokens
			pulse.WasteLedger.DuplicateReadCostUSD = pricing.RoundUSD(pulse.WasteLedger.DuplicateReadCostUSD + sp.WasteLedger.DuplicateReadCostUSD)
			pulse.WasteLedger.TotalWasteUSD = pricing.RoundUSD(pulse.WasteLedger.ColdMissExtraCostUSD + pulse.WasteLedger.DuplicateReadCostUSD)

			pulse.CacheInsights.ColdMissCount += sp.CacheInsights.ColdMissCount
			if pulse.CacheInsights.ColdMissByCause == nil {
				pulse.CacheInsights.ColdMissByCause = map[string]int{"model_switch": 0, "ttl_expiry": 0, "prefix_mutation": 0, "compaction": 0}
			}
			for cause, cnt := range sp.CacheInsights.ColdMissByCause {
				pulse.CacheInsights.ColdMissByCause[cause] += cnt
			}
			pulse.CacheInsights.LongContextGenerations += sp.CacheInsights.LongContextGenerations
			pulse.CacheInsights.SurchargeLongContextGenerations += sp.CacheInsights.SurchargeLongContextGenerations
			pulse.CacheInsights.SurchargeExtraCostUSD = pricing.RoundUSD(pulse.CacheInsights.SurchargeExtraCostUSD + sp.CacheInsights.SurchargeExtraCostUSD)

			pulse.ToolInsights.TruncatedCount += sp.ToolInsights.TruncatedCount
			pulse.ToolInsights.MCPCallCount += sp.ToolInsights.MCPCallCount
			pulse.ToolInsights.TruncatedExcessCarryUSD = pricing.RoundUSD(pulse.ToolInsights.TruncatedExcessCarryUSD + sp.ToolInsights.TruncatedExcessCarryUSD)

			if len(sp.SkillInsights.Skills) > 0 {
				skillIdx := make(map[string]int, len(pulse.SkillInsights.Skills))
				for idx, existing := range pulse.SkillInsights.Skills {
					skillIdx[existing.SkillName] = idx
				}
				for _, sk := range sp.SkillInsights.Skills {
					if idx, ok := skillIdx[sk.SkillName]; ok {
						cur := &pulse.SkillInsights.Skills[idx]
						cur.ReadCount += sk.ReadCount
						cur.BytesRead += sk.BytesRead
						cur.EstimatedTokens += sk.EstimatedTokens
						cur.CarryCostUSD = pricing.RoundUSD(cur.CarryCostUSD + sk.CarryCostUSD)
						if sk.EntryBytes > cur.EntryBytes {
							cur.EntryBytes = sk.EntryBytes
						}
						cur.EntryReads += sk.EntryReads
						cur.ReferenceReads += sk.ReferenceReads
						cur.RepeatReads += sk.RepeatReads
						cur.IsBloated = cur.IsBloated || sk.IsBloated
					} else {
						skillIdx[sk.SkillName] = len(pulse.SkillInsights.Skills)
						pulse.SkillInsights.Skills = append(pulse.SkillInsights.Skills, sk)
					}
				}
			}
		}
		if len(pulse.SkillInsights.Skills) > 1 {
			sort.Slice(pulse.SkillInsights.Skills, func(i, j int) bool {
				if pulse.SkillInsights.Skills[i].BytesRead != pulse.SkillInsights.Skills[j].BytesRead {
					return pulse.SkillInsights.Skills[i].BytesRead > pulse.SkillInsights.Skills[j].BytesRead
				}
				return pulse.SkillInsights.Skills[i].SkillName < pulse.SkillInsights.Skills[j].SkillName
			})
		}

		subCost = pricing.RoundUSD(subCost)
		subList = pricing.RoundUSD(subList)
		subSave = pricing.RoundUSD(subSave)
		subFlash = pricing.RoundUSD(subFlash)
		subSubROFlash = pricing.RoundUSD(subSubROFlash)
		subIsoFlash = pricing.RoundUSD(subIsoFlash)
		subIsoPro = pricing.RoundUSD(subIsoPro)
		subPrompt := subNew + subCache

		pSum := pulse.ParentSummary
		combPrompt := pSum.TotalPromptTokens + subPrompt
		combCache := pSum.TotalCacheReadTokens + subCache
		combWarmNew := pSum.WarmNewInputTokens + subWarmNew
		combWarmCache := pSum.WarmCacheReadTokens + subWarmCache
		combWarmPrompt := combWarmNew + combWarmCache
		var combWarmHitRate *float64
		if combWarmPrompt > 0 {
			v := pricing.Round2((float64(combWarmCache) / float64(combWarmPrompt)) * 100.0)
			combWarmHitRate = &v
		}
		combOverallHitRate := 0.0
		if combPrompt > 0 {
			combOverallHitRate = pricing.Round2((float64(combCache) / float64(combPrompt)) * 100.0)
		}
		combActual := pricing.RoundUSD(pSum.ActualCostUSD + subCost)
		combList := pricing.RoundUSD(pSum.ListBaselineCostUSD + subList)
		combSave := pricing.RoundUSD(pSum.CacheSavingsUSD + subSave)
		combSavePct := 0.0
		if combList > 0 {
			combSavePct = pricing.Round2((combSave / combList) * 100.0)
		}
		combTools := pSum.ToolCallCount + subTools
		combErrs := pSum.ToolErrorCount + subErrs
		if combTools > 0 {
			pulse.ToolInsights.ErrorRatePct = math.Round((float64(combErrs)/float64(combTools))*1000.0) / 10.0
		}
		combEstTurns := pSum.EstimatedTurnCount + subEstTurns
		combGens := pSum.Generations + subGens
		combPricingConf := pSum.PricingConfidence
		if combEstTurns > 0 {
			if combEstTurns >= combGens {
				combPricingConf = pricing.ConfidenceEstimatedAuto
			} else {
				combPricingConf = "mixed"
			}
		} else if combPricingConf == "" {
			combPricingConf = pricing.ConfidenceExact
		}

		assignSubagentCostShares(treeNodes, combActual)
		assignSubagentCostShares(flatDesc, combActual)
		pulse.SubagentTree = treeNodes
		pulse.Subagents = flatDesc
		pulse.ModelBreakdown = buildModelBreakdownFromTurns(pulse.Turns, subPulses)
		pulse.SubagentSummary = models.SubagentSummary{
			Count:             len(flatDesc),
			Generations:       subGens,
			TotalPromptTokens: subPrompt,
			TotalOutputTokens: subOut,
			ActualCostUSD:     subCost,
			CacheSavingsUSD:   subSave,
			IsoFlashCostUSD:   subIsoFlash,
			IsoProCostUSD:     subIsoPro,
		}
		combSum := pSum
		treePeak := pSum.PeakContextTokens
		if maxSubPeak > treePeak {
			treePeak = maxSubPeak
		}
		parentSharePct := 100.0
		subSharePct := 0.0
		if combActual > 0 {
			parentSharePct = pricing.Round2((pSum.ActualCostUSD / combActual) * 100.0)
			subSharePct = pricing.Round2((subCost / combActual) * 100.0)
		}
		combSum.Generations = combGens
		combSum.ParentGenerations = pSum.Generations
		combSum.SubagentGenerations = subGens
		combSum.ToolCallCount = combTools
		combSum.ToolErrorCount = combErrs
		combSum.SubagentCount = len(flatDesc)
		combSum.MaxSubagentPeakContextTokens = maxSubPeak
		combSum.TreePeakContextTokens = treePeak
		combSum.TreeLongContextGenerations = pulse.CacheInsights.LongContextGenerations
		combSum.TreeSurchargeTurns = pulse.CacheInsights.SurchargeLongContextGenerations
		combSum.TotalNewInputTokens = pSum.TotalNewInputTokens + subNew
		combSum.TotalCacheReadTokens = combCache
		combSum.TotalPromptTokens = combPrompt
		combSum.TotalOutputTokens = pSum.TotalOutputTokens + subOut
		combSum.WarmNewInputTokens = combWarmNew
		combSum.WarmCacheReadTokens = combWarmCache
		combSum.OverallCacheHitRate = combOverallHitRate
		combSum.WarmCacheHitRate = combWarmHitRate
		combSum.ActualCostUSD = combActual
		combSum.ParentCostUSD = pSum.ActualCostUSD
		combSum.SubagentCostUSD = subCost
		combSum.ParentCostSharePct = parentSharePct
		combSum.SubagentCostSharePct = subSharePct
		combSum.ListBaselineCostUSD = combList
		combSum.CacheSavingsUSD = combSave
		combSum.CacheSavingsPct = combSavePct
		combSum.FlashRightSizePotentialUSD = pricing.RoundUSD(pSum.FlashRightSizePotentialUSD + subFlash)
		combSum.ReadOnlyFlashPotentialUSD = pSum.ReadOnlyFlashPotentialUSD
		combSum.SubagentReadOnlyFlashPotentialUSD = subSubROFlash
		combSum.PricingConfidence = combPricingConf
		combSum.EstimatedTurnCount = combEstTurns
		combSum.IsoFlashCostUSD = pricing.RoundUSD(pSum.IsoFlashCostUSD + subIsoFlash)
		combSum.IsoProCostUSD = pricing.RoundUSD(pSum.IsoProCostUSD + subIsoPro)
		pulse.Summary = combSum

		pulse.CacheInsights.OverallCacheHitRate = combOverallHitRate
		pulse.CacheInsights.WarmCacheHitRate = combWarmHitRate
		pulse.Governance = insights.BuildGovernanceReport(insights.GovernanceInput{
			Scope:         "session",
			Summary:       pulse.Summary,
			CacheInsights: pulse.CacheInsights,
			SkillInsights: pulse.SkillInsights,
			ToolInsights:  pulse.ToolInsights,
			WasteLedger:   pulse.WasteLedger,
			Turns:         pulse.Turns,
			ToolCalls:     pulse.ToolWaterfall,
			SubagentNodes: flatDesc,
			SubagentCount: len(flatDesc),
			PricingConfig: &pCfg,
		})
	}

	pulse.Title = selected.Title
	if selected.Cwd != nil {
		pulse.Cwd = selected.Cwd
	}
	pulse.CwdMatched = cwdMatched
	if selected.GitBranch != "" {
		pulse.GitBranch = selected.GitBranch
	}
	if selected.HeadSHA != "" {
		pulse.HeadSHA = selected.HeadSHA
	}
	if pulse.GitBranch == "" {
		if wm, ok := guard.ReadSessionWatermark(dataDir, selected.ConversationID); ok {
			if wm.GitBranch != "" {
				pulse.GitBranch = wm.GitBranch
			}
			if pulse.HeadSHA == "" && wm.HeadSHA != "" {
				pulse.HeadSHA = wm.HeadSHA
			}
		}
	}
	if pulse.GitBranch == "" && pulse.Cwd != nil && *pulse.Cwd != "" {
		ref := gitref.Resolve(*pulse.Cwd)
		if ref.PredatesSessionUpdate(selected.UpdatedAtMs) {
			pulse.GitBranch = ref.Branch
			pulse.HeadSHA = ref.HeadSHA
		}
	}
	if selected.ParentConversationID != "" {
		pid := selected.ParentConversationID
		pulse.ParentConversationID = &pid
	}
	pulse.IsSubagentSession = selected.IsSubagent

	dropdown := make([]*models.ConversationMeta, 0, len(roots)+1)
	if selected.IsSubagent {
		found := false
		for _, r := range roots {
			if r.ConversationID == selected.ConversationID {
				found = true
				break
			}
		}
		if !found {
			dropdown = append(dropdown, selected)
		}
	}
	dropdown = append(dropdown, roots...)
	convOut := make([]models.ConversationMeta, 0, len(dropdown))
	for _, c := range dropdown {
		t := c.Title
		if c.IsSubagent {
			t = "[Subagent] " + t
		}
		convOut = append(convOut, models.ConversationMeta{
			ConversationID: c.ConversationID,
			Title:          t,
			UpdatedAt:      c.UpdatedAt,
			IsSubagent:     c.IsSubagent,
			Cwd:            c.Cwd,
			GitBranch:      c.GitBranch,
			HeadSHA:        c.HeadSHA,
			BranchSource:   c.BranchSource,
		})
	}
	pulse.Conversations = convOut

	now := time.Now().UTC()
	nowMs := now.UnixMilli()
	maxMtimeMs := pulse.TranscriptMtimeMs
	if selected.UpdatedAtMs > maxMtimeMs {
		maxMtimeMs = selected.UpdatedAtMs
	}
	for _, c := range allConvMap {
		if c.ParentConversationID == selected.ConversationID && c.UpdatedAtMs > maxMtimeMs {
			maxMtimeMs = c.UpdatedAtMs
		}
	}
	pulse.GeneratedAt = now.Format(time.RFC3339Nano)
	pulse.ServerTimeMs = nowMs
	pulse.TranscriptMtimeMs = maxMtimeMs
	pulse.Freshness = ComputeFreshness(pulse.Mode, maxMtimeMs, nowMs)

	hud := insights.BuildEngineerHudModel(&pulse, meta.ReadDiskVersion())
	pulse.Hud = &hud
	return pulse
}

type AccountOptions struct {
	Demo              bool
	DataDir           string
	BrainDirs         []string
	Limit             int
	Window            string
	AllowDemoFallback bool
}

func GetAccountFinops(opts AccountOptions) models.AccountFinops {
	return BuildOverallFinops(opts)
}

func strPtr(s string) *string     { return &s }
func intPtr(v int) *int           { return &v }
func int64Ptr(v int64) *int64     { return &v }
func floatPtr(v float64) *float64 { return &v }

func GetDemoTelemetry(dataDir string, fallbackReason *string) models.SessionPulse {
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	pCfg := pricing.LoadConfig(dataDir)

	type rawDemoTurn struct {
		gen, uTurn, step int
		ts, model        string
		in, cache, out   int64
		tools, think     int
		anom             *string
	}
	rawTurns := []rawDemoTurn{
		{1, 1, 1, "2026-11-15T07:00:02Z", "gemini-4-balanced-medium", 28400, 0, 620, 3, 410, nil},
		{2, 1, 5, "2026-11-15T07:00:09Z", "gemini-4-balanced-medium", 6200, 28400, 510, 2, 350, nil},
		{3, 1, 8, "2026-11-15T07:00:18Z", "gemini-4-balanced-medium", 3100, 34600, 890, 2, 580, nil},
		{4, 2, 12, "2026-11-15T07:01:04Z", "gemini-4-balanced-medium", 2450, 37700, 740, 3, 490, nil},
		{5, 2, 16, "2026-11-15T07:01:22Z", "gemini-3-pro", 31800, 12400, 680, 2, 610, strPtr("model_switch")},
		{6, 3, 20, "2026-11-15T07:02:05Z", "gemini-3-pro", 3900, 44200, 920, 2, 430, nil},
		{7, 3, 24, "2026-11-15T07:02:38Z", "gemini-3-pro", 4200, 18500, 540, 1, 290, strPtr("compaction")},
		{8, 4, 27, "2026-11-15T07:03:02Z", "gemini-3-pro", 1850, 22700, 810, 1, 360, nil},
	}

	var cum, parentActual, parentList, parentSave, parentIsoFlash, parentIsoPro float64
	var parentROFlashPotential, demoColdMissExtraUSD float64
	var parentNew, parentCache, parentOut int64
	turns := make([]models.Turn, 0, len(rawTurns))
	for _, rt := range rawTurns {
		prompt := rt.in + rt.cache
		hit := 0.0
		if prompt > 0 {
			hit = pricing.Round2((float64(rt.cache) / float64(prompt)) * 100.0)
		}
		pr := pricing.PriceGeneration(rt.model, rt.in, rt.cache, rt.out, &pCfg)
		cum = pricing.RoundUSD(cum + pr.ActualCostUSD)
		parentActual = pricing.RoundUSD(parentActual + pr.ActualCostUSD)
		parentList = pricing.RoundUSD(parentList + pr.ListBaselineCostUSD)
		parentSave = pricing.RoundUSD(parentSave + pr.CacheSavingsUSD)
		parentIsoFlash = pricing.RoundUSD(parentIsoFlash + pr.FlashCounterfactualUSD)
		parentIsoPro = pricing.RoundUSD(parentIsoPro + pr.ProCounterfactualUSD)
		if rt.gen <= 3 && !pricing.IsFlashTier(pr.TierID) {
			parentROFlashPotential = pricing.RoundUSD(parentROFlashPotential + math.Max(0, pr.ActualCostUSD-pr.FlashCounterfactualUSD))
		}
		if rt.anom != nil && *rt.anom == "model_switch" && prompt > 0 {
			idealUncached := 0.12 * float64(prompt)
			if float64(rt.in) > idealUncached {
				reclaimed := float64(rt.in) - idealUncached
				demoColdMissExtraUSD = pricing.RoundUSD(demoColdMissExtraUSD + (reclaimed/1_000_000.0)*math.Max(0, pr.Rates.InRate-pr.Rates.CacheRate))
			}
		}
		parentNew += rt.in
		parentCache += rt.cache
		parentOut += rt.out
		turns = append(turns, models.Turn{
			GenerationIndex:         rt.gen,
			UserTurn:                rt.uTurn,
			StepIndex:               rt.step,
			CreatedAt:               strPtr(rt.ts),
			ModelName:               rt.model,
			ModelTier:               pr.TierID,
			IsLongContext:           pr.IsLongContext,
			HasLongContextSurcharge: pr.HasLongContextSurcharge,
			PricingConfidence:       pr.PricingConfidence,
			IsReadOnlyExploration:   rt.gen <= 3,
			InputTokens:             rt.in,
			CacheReadTokens:         rt.cache,
			OutputTokens:            rt.out,
			PromptTokens:            prompt,
			CacheHitRate:            hit,
			ActualCostUSD:           pr.ActualCostUSD,
			ListBaselineCostUSD:     pr.ListBaselineCostUSD,
			CacheSavingsUSD:         pr.CacheSavingsUSD,
			CumulativeCostUSD:       cum,
			IsoFlashCostUSD:         pr.FlashCounterfactualUSD,
			IsoProCostUSD:           pr.ProCounterfactualUSD,
			Anomaly:                 rt.anom,
			ToolCallCount:           rt.tools,
			ThinkingChars:           rt.think,
		})
	}

	subSynthPulse := GetDemoSubagentTelemetry(dataDir, "demo-sub-synthesizer")
	subSecPulse := GetDemoSubagentTelemetry(dataDir, "demo-sub-security")
	subReadPulse := GetDemoSubagentTelemetry(dataDir, "demo-sub-readiness")
	subSynthSum := subSynthPulse.Summary
	subSecSum := subSecPulse.Summary
	subReadSum := subReadPulse.Summary

	subTotalPrompt := subSynthSum.TotalPromptTokens + subSecSum.TotalPromptTokens + subReadSum.TotalPromptTokens
	subTotalCache := subSynthSum.TotalCacheReadTokens + subSecSum.TotalCacheReadTokens + subReadSum.TotalCacheReadTokens
	subTotalOut := subSynthSum.TotalOutputTokens + subSecSum.TotalOutputTokens + subReadSum.TotalOutputTokens
	subCostUSD := pricing.RoundUSD(subSynthSum.ActualCostUSD + subSecSum.ActualCostUSD + subReadSum.ActualCostUSD)
	subSaveUSD := pricing.RoundUSD(subSynthSum.CacheSavingsUSD + subSecSum.CacheSavingsUSD + subReadSum.CacheSavingsUSD)
	subIsoFlash := pricing.RoundUSD(subSynthSum.IsoFlashCostUSD + subSecSum.IsoFlashCostUSD + subReadSum.IsoFlashCostUSD)
	subIsoPro := pricing.RoundUSD(subSynthSum.IsoProCostUSD + subSecSum.IsoProCostUSD + subReadSum.IsoProCostUSD)

	subTree := []models.SubagentNode{
		{
			ConversationID:               "demo-sub-synthesizer",
			Role:                         "Architecture Synthesizer",
			TypeName:                     "synthesizer",
			Model:                        subSynthPulse.ActiveModel,
			ActiveModel:                  subSynthPulse.ActiveModel,
			PricingConfidence:            "exact",
			IsReadOnly:                   true,
			Depth:                        1,
			OwnGenerations:               subSynthSum.Generations,
			OwnNewInputTokens:            subSynthSum.TotalNewInputTokens,
			OwnCacheReadTokens:           subSynthSum.TotalCacheReadTokens,
			OwnPromptTokens:              subSynthSum.TotalPromptTokens,
			OwnOutputTokens:              subSynthSum.TotalOutputTokens,
			OwnCostUSD:                   subSynthSum.ActualCostUSD,
			OwnCacheSavingsUSD:           subSynthSum.CacheSavingsUSD,
			OwnFlashPotentialUSD:         pricing.RoundUSD(math.Max(0, subSynthSum.ActualCostUSD-subSynthSum.IsoFlashCostUSD)),
			OwnReadOnlyFlashPotentialUSD: pricing.RoundUSD(math.Max(0, subSynthSum.ActualCostUSD-subSynthSum.IsoFlashCostUSD)),
			OwnToolCalls:                 subSynthSum.ToolCallCount,
			OwnToolErrors:                subSynthSum.ToolErrorCount,
			Generations:                  subSynthSum.Generations + subSecSum.Generations + subReadSum.Generations,
			TotalPromptTokens:            subTotalPrompt,
			TotalOutputTokens:            subTotalOut,
			LatestContextTokens:          subSynthSum.LatestContextTokens,
			PeakContextTokens:            subSynthSum.PeakContextTokens,
			OverallCacheHitRate:          subSynthSum.OverallCacheHitRate,
			WarmCacheHitRate:             subSynthSum.WarmCacheHitRate,
			ActualCostUSD:                subCostUSD,
			CacheSavingsUSD:              subSaveUSD,
			IsoFlashCostUSD:              subIsoFlash,
			IsoProCostUSD:                subIsoPro,
			Children: []models.SubagentNode{
				{
					ConversationID:      "demo-sub-security",
					Role:                "Security Schema Auditor",
					TypeName:            "auditor",
					Model:               subSecPulse.ActiveModel,
					ActiveModel:         subSecPulse.ActiveModel,
					PricingConfidence:   "exact",
					IsReadOnly:          true,
					Depth:               2,
					OwnGenerations:      subSecSum.Generations,
					OwnNewInputTokens:   subSecSum.TotalNewInputTokens,
					OwnCacheReadTokens:  subSecSum.TotalCacheReadTokens,
					OwnPromptTokens:     subSecSum.TotalPromptTokens,
					OwnOutputTokens:     subSecSum.TotalOutputTokens,
					OwnCostUSD:          subSecSum.ActualCostUSD,
					OwnCacheSavingsUSD:  subSecSum.CacheSavingsUSD,
					OwnToolCalls:        subSecSum.ToolCallCount,
					OwnToolErrors:       subSecSum.ToolErrorCount,
					Generations:         subSecSum.Generations,
					TotalPromptTokens:   subSecSum.TotalPromptTokens,
					TotalOutputTokens:   subSecSum.TotalOutputTokens,
					LatestContextTokens: subSecSum.LatestContextTokens,
					PeakContextTokens:   subSecSum.PeakContextTokens,
					OverallCacheHitRate: subSecSum.OverallCacheHitRate,
					WarmCacheHitRate:    subSecSum.WarmCacheHitRate,
					ActualCostUSD:       subSecSum.ActualCostUSD,
					CacheSavingsUSD:     subSecSum.CacheSavingsUSD,
					Children:            []models.SubagentNode{},
				},
				{
					ConversationID:      "demo-sub-readiness",
					Role:                "Implementation Readiness Reviewer",
					TypeName:            "reviewer",
					Model:               subReadPulse.ActiveModel,
					ActiveModel:         subReadPulse.ActiveModel,
					PricingConfidence:   "exact",
					IsReadOnly:          true,
					Depth:               2,
					OwnGenerations:      subReadSum.Generations,
					OwnNewInputTokens:   subReadSum.TotalNewInputTokens,
					OwnCacheReadTokens:  subReadSum.TotalCacheReadTokens,
					OwnPromptTokens:     subReadSum.TotalPromptTokens,
					OwnOutputTokens:     subReadSum.TotalOutputTokens,
					OwnCostUSD:          subReadSum.ActualCostUSD,
					OwnCacheSavingsUSD:  subReadSum.CacheSavingsUSD,
					OwnToolCalls:        subReadSum.ToolCallCount,
					OwnToolErrors:       subReadSum.ToolErrorCount,
					Generations:         subReadSum.Generations,
					TotalPromptTokens:   subReadSum.TotalPromptTokens,
					TotalOutputTokens:   subReadSum.TotalOutputTokens,
					LatestContextTokens: subReadSum.LatestContextTokens,
					PeakContextTokens:   subReadSum.PeakContextTokens,
					OverallCacheHitRate: subReadSum.OverallCacheHitRate,
					WarmCacheHitRate:    subReadSum.WarmCacheHitRate,
					ActualCostUSD:       subReadSum.ActualCostUSD,
					CacheSavingsUSD:     subReadSum.CacheSavingsUSD,
					Children:            []models.SubagentNode{},
				},
			},
		},
	}

	totalActual := pricing.RoundUSD(parentActual + subCostUSD)
	assignSubagentCostShares(subTree, totalActual)
	totalList := pricing.RoundUSD(parentList + subSynthSum.ListBaselineCostUSD + subSecSum.ListBaselineCostUSD + subReadSum.ListBaselineCostUSD)
	totalSave := pricing.RoundUSD(parentSave + subSaveUSD)
	totalPrompt := parentNew + parentCache + subTotalPrompt
	totalCache := parentCache + subTotalCache
	warmHit := 83.4
	parentSharePct := pricing.Round2((parentActual / totalActual) * 100.0)
	subSharePct := pricing.Round2((subCostUSD / totalActual) * 100.0)
	maxSubPeakDemo := subSynthSum.PeakContextTokens
	if subSecSum.PeakContextTokens > maxSubPeakDemo {
		maxSubPeakDemo = subSecSum.PeakContextTokens
	}
	if subReadSum.PeakContextTokens > maxSubPeakDemo {
		maxSubPeakDemo = subReadSum.PeakContextTokens
	}

	summary := models.Summary{
		Generations:                       len(turns) + subSynthSum.Generations + subSecSum.Generations + subReadSum.Generations,
		ParentGenerations:                 len(turns),
		SubagentGenerations:               subSynthSum.Generations + subSecSum.Generations + subReadSum.Generations,
		UserTurns:                         4,
		ToolCallCount:                     24,
		ToolErrorCount:                    1,
		SubagentCount:                     3,
		CompactionCount:                   1,
		TotalNewInputTokens:               totalPrompt - totalCache,
		TotalCacheReadTokens:              totalCache,
		TotalPromptTokens:                 totalPrompt,
		TotalOutputTokens:                 parentOut + subTotalOut,
		LatestContextTokens:               24550,
		PeakContextTokens:                 48100,
		MaxSubagentPeakContextTokens:      maxSubPeakDemo,
		TreePeakContextTokens:             48100,
		TreeLongContextGenerations:        0,
		TreeSurchargeTurns:                0,
		OverallCacheHitRate:               pricing.Round2((float64(totalCache) / float64(totalPrompt)) * 100.0),
		WarmCacheHitRate:                  &warmHit,
		ActualCostUSD:                     totalActual,
		ParentCostUSD:                     parentActual,
		SubagentCostUSD:                   subCostUSD,
		ParentCostSharePct:                parentSharePct,
		SubagentCostSharePct:              subSharePct,
		ListBaselineCostUSD:               totalList,
		CacheSavingsUSD:                   totalSave,
		CacheSavingsPct:                   pricing.Round2((totalSave / totalList) * 100.0),
		FlashRightSizePotentialUSD:        pricing.RoundUSD(totalActual * 0.42),
		ReadOnlyFlashPotentialUSD:         parentROFlashPotential,
		SubagentReadOnlyFlashPotentialUSD: subTree[0].OwnReadOnlyFlashPotentialUSD,
		PricingConfidence:                 "exact",
		IsoFlashCostUSD:                   pricing.RoundUSD(parentIsoFlash + subIsoFlash),
		IsoProCostUSD:                     pricing.RoundUSD(parentIsoPro + subIsoPro),
	}

	skillInsights := models.SkillInsights{
		BaselineSystemTokens: 9800,
		Skills: []models.SkillUsage{
			{SkillName: "egm-brainstorm", Scope: "plugin:egm", ReadCount: 1, BytesRead: 14800, EstimatedTokens: 3700, CarryCostUSD: 0.0086, EntryBytes: 14800, EntryReads: 1, IsBloated: true},
			{SkillName: "plugin", Scope: "builtin", ReadCount: 1, BytesRead: 8400, EstimatedTokens: 2100, CarryCostUSD: 0.0032, EntryBytes: 8400, EntryReads: 1, IsBloated: false},
			{SkillName: "tracer", Scope: "plugin:antigravity-tracer", ReadCount: 1, BytesRead: 1920, EstimatedTokens: 480, CarryCostUSD: 0.0007, EntryBytes: 1920, EntryReads: 1, IsBloated: false},
		},
		SlashWorkflows: []models.SlashWorkflowUsage{
			{Name: "/egm:egm-brainstorm", Count: 1},
			{Name: "/grill-me", Count: 1},
		},
	}

	cacheInsights := models.CacheInsights{
		OverallCacheHitRate:    summary.OverallCacheHitRate,
		WarmCacheHitRate:       &warmHit,
		ColdMissCount:          1,
		ColdMissByCause:        map[string]int{"model_switch": 1, "ttl_expiry": 0, "prefix_mutation": 0, "compaction": 0},
		LongContextGenerations: 0,
	}

	demoDupReadCostUSD := 0.0044
	wasteLedger := models.WasteLedger{
		TotalWasteUSD:        pricing.RoundUSD(demoColdMissExtraUSD + demoDupReadCostUSD),
		ColdMissCount:        1,
		ColdMissExtraCostUSD: demoColdMissExtraUSD,
		ColdMissEvents:       []models.ColdMissEvent{{GenerationIndex: 5, StepIndex: 16, Cause: "model_switch", PromptTokens: 44200, CacheHitRate: 28.1, ExtraCostUSD: demoColdMissExtraUSD}},
		DuplicateReadCount:   1,
		DuplicateReadTokens:  3700,
		DuplicateReadCostUSD: demoDupReadCostUSD,
	}
	toolInsights := models.ToolInsights{ErrorRatePct: 4.2, TruncatedCount: 1, MCPCallCount: 2, TruncatedExcessCarryUSD: 0.0021}
	subFlat := append([]models.SubagentNode{subTree[0]}, subTree[0].Children...)
	gov := insights.BuildGovernanceReport(insights.GovernanceInput{
		Scope:         "session",
		Summary:       summary,
		CacheInsights: cacheInsights,
		SkillInsights: skillInsights,
		ToolInsights:  toolInsights,
		WasteLedger:   wasteLedger,
		Turns:         turns,
		SubagentNodes: subFlat,
		SubagentCount: len(subFlat),
		PricingConfig: &pCfg,
	})

	now := time.Now().UTC()
	nowISO := now.Format(time.RFC3339Nano)
	nowMs := now.UnixMilli()
	twoMinAgoISO := now.Add(-2 * time.Minute).Format(time.RFC3339Nano)
	parentSum := summary
	parentSum.Generations = len(turns)
	parentSum.ParentGenerations = len(turns)
	parentSum.SubagentGenerations = 0
	parentSum.SubagentCount = 0
	parentSum.TotalNewInputTokens = parentNew
	parentSum.TotalCacheReadTokens = parentCache
	parentSum.TotalPromptTokens = parentNew + parentCache
	parentSum.TotalOutputTokens = parentOut
	parentSum.ActualCostUSD = parentActual
	parentSum.ParentCostUSD = parentActual
	parentSum.SubagentCostUSD = 0
	parentSum.ParentCostSharePct = 100.0
	parentSum.SubagentCostSharePct = 0.0
	parentSum.IsoFlashCostUSD = parentIsoFlash
	parentSum.IsoProCostUSD = parentIsoPro

	demoModelRows := buildModelBreakdownFromTurns(turns, []models.SessionPulse{subSynthPulse, subSecPulse, subReadPulse})

	demo := models.SessionPulse{
		Mode:              "demo",
		FallbackReason:    fallbackReason,
		ConversationID:    strPtr("demo-local-session"),
		Title:             "Demo Showcase: Multi-Agent API Router Refactor & Cache Audit",
		Cwd:               strPtr("/workspace/order-router"),
		CwdMatched:        false,
		GitBranch:         "feat/cache-tuning",
		HeadSHA:           "a1b2c3d4e5f6",
		ActiveModel:       "gemini-3-pro",
		GeneratedAt:       nowISO,
		ServerTimeMs:      nowMs,
		TranscriptMtimeMs: nowMs,
		Freshness:         ComputeFreshness("demo", nowMs, nowMs),
		Pricing: models.PulsePricing{
			Currency:        pCfg.Currency,
			HasOverrides:    pCfg.HasOverrides,
			ActiveTierRates: pCfg.Tiers[pricing.ClassifyModelTier("gemini-3-pro")],
		},
		Conversations: []models.ConversationMeta{
			{ConversationID: "demo-local-session", Title: "Demo Showcase: Multi-Agent API Router Refactor & Cache Audit", UpdatedAt: nowISO, UpdatedAtMs: nowMs, Cwd: strPtr("/workspace/order-router"), GitBranch: "feat/cache-tuning", HeadSHA: "a1b2c3d4e5f6", BranchSource: "hook"},
		},
		Summary:       summary,
		ParentSummary: parentSum,
		SubagentSummary: models.SubagentSummary{
			Count:             3,
			Generations:       subSynthSum.Generations + subSecSum.Generations + subReadSum.Generations,
			TotalPromptTokens: subTotalPrompt,
			TotalOutputTokens: subTotalOut,
			ActualCostUSD:     subCostUSD,
			CacheSavingsUSD:   subSaveUSD,
			IsoFlashCostUSD:   subIsoFlash,
			IsoProCostUSD:     subIsoPro,
		},
		Turns:          turns,
		ModelBreakdown: demoModelRows,
		ContextAttribution: models.ContextAttribution{
			IsEstimated:           true,
			Methodology:           "Byte-proportioned estimate scaled to measured latest prompt tokens",
			TotalAttributedTokens: 48100,
			Categories: []models.ContextCategory{
				{ID: "file_reads", Label: "Workspace & Skill File Reads", Color: "#38bdf8", Tokens: 17400, SharePct: 36.2},
				{ID: "system_schemas", Label: "System, Rules & Tool Schemas", Color: "#818cf8", Tokens: 9800, SharePct: 20.4},
				{ID: "shell_outputs", Label: "Shell & Command Outputs", Color: "#10b981", Tokens: 8900, SharePct: 18.5},
				{ID: "subagent_mcp", Label: "Subagent & MCP Payloads", Color: "#f59e0b", Tokens: 6200, SharePct: 12.9},
				{ID: "model_thinking_output", Label: "Model Thinking & Tool Args", Color: "#c084fc", Tokens: 4300, SharePct: 8.9},
				{ID: "user_prompts", Label: "User Prompts", Color: "#fb7185", Tokens: 1500, SharePct: 3.1},
			},
			TopConsumers: []models.ContextConsumer{
				{Label: "read_file: router.ts", Kind: "file_reads", Calls: 3, Bytes: 37200, InjectedTokens: 9300, CarryCostUSD: 0.0184},
				{Label: "run_command: Integration test suite", Kind: "shell_outputs", Calls: 1, Bytes: 24800, InjectedTokens: 6200, CarryCostUSD: 0.0112},
				{Label: "read_file: SKILL.md (egm-brainstorm)", Kind: "file_reads", Calls: 1, Bytes: 14800, InjectedTokens: 3700, CarryCostUSD: 0.0086},
				{Label: "subagent: EGM Architecture Synthesizer", Kind: "subagent_mcp", Calls: 1, Bytes: 13600, InjectedTokens: 3400, CarryCostUSD: 0.0064},
			},
		},
		WasteLedger:   wasteLedger,
		SkillInsights: skillInsights,
		ToolInsights:  toolInsights,
		CacheInsights: cacheInsights,
		Governance:    gov,
		ToolBreakdown: []models.ToolBreakdown{
			{Name: "read_file", Category: "filesystem", Calls: 9, Errors: 0, TruncatedCalls: 0, AvgDurationMs: int64Ptr(88), P50DurationMs: int64Ptr(82), P95DurationMs: int64Ptr(175), MaxDurationMs: 180, TotalOutputBytes: 63000, CarryCostUSD: 0.0294},
			{Name: "run_command", Category: "shell", Calls: 6, Errors: 1, TruncatedCalls: 1, AvgDurationMs: int64Ptr(3420), P50DurationMs: int64Ptr(2800), P95DurationMs: int64Ptr(8420), MaxDurationMs: 8420, TotalOutputBytes: 51200, CarryCostUSD: 0.0198},
			{Name: "edit_file", Category: "filesystem", Calls: 4, Errors: 0, TruncatedCalls: 0, AvgDurationMs: int64Ptr(135), P50DurationMs: int64Ptr(130), P95DurationMs: int64Ptr(190), MaxDurationMs: 190, TotalOutputBytes: 2400, CarryCostUSD: 0.0012},
			{Name: "invoke_subagent", Category: "subagent", Calls: 3, Errors: 0, TruncatedCalls: 0, AvgDurationMs: int64Ptr(3100), P50DurationMs: int64Ptr(3050), P95DurationMs: int64Ptr(3600), MaxDurationMs: 3600, TotalOutputBytes: 9600, CarryCostUSD: 0.0064},
			{Name: "mcp_docs_search", Category: "mcp", MCPServer: strPtr("docs"), Calls: 2, Errors: 0, TruncatedCalls: 0, AvgDurationMs: int64Ptr(640), P50DurationMs: int64Ptr(610), P95DurationMs: int64Ptr(670), MaxDurationMs: 670, TotalOutputBytes: 8400, CarryCostUSD: 0.0041},
		},
		SlowestTools: []models.ToolCall{
			{Index: 9, GenerationIndex: 4, Name: "run_command", Target: "Integration test suite", Status: "DONE", DurationMs: int64Ptr(8420), OutputBytes: 24800},
			{Index: 12, GenerationIndex: 5, Name: "invoke_subagent", Target: "EGM Architecture Synthesizer", Status: "DONE", DurationMs: int64Ptr(3600), OutputBytes: 13600},
			{Index: 6, GenerationIndex: 3, Name: "run_command", Target: "Typecheck workspace", Status: "ERROR", DurationMs: int64Ptr(3210), OutputBytes: 4800},
		},
		LargestTools: []models.ToolCall{
			{Index: 9, GenerationIndex: 4, Name: "run_command", Target: "Integration test suite", Status: "DONE", DurationMs: int64Ptr(8420), OutputBytes: 24800},
			{Index: 2, GenerationIndex: 1, Name: "read_file", Target: "router.ts", Status: "DONE", DurationMs: int64Ptr(145), OutputBytes: 22400},
			{Index: 3, GenerationIndex: 1, Name: "read_file", Target: "SKILL.md", Status: "DONE", DurationMs: int64Ptr(75), OutputBytes: 14800},
		},
		ToolWaterfall: []models.ToolCall{
			{Index: 1, GenerationIndex: 1, Name: "read_file", Target: "SKILL.md", Status: "DONE", DurationMs: int64Ptr(75), OutputBytes: 14800},
			{Index: 2, GenerationIndex: 1, Name: "read_file", Target: "router.ts", Status: "DONE", DurationMs: int64Ptr(145), OutputBytes: 22400},
			{Index: 6, GenerationIndex: 3, Name: "run_command", Target: "Typecheck workspace", Status: "ERROR", DurationMs: int64Ptr(3210), OutputBytes: 4800},
			{Index: 8, GenerationIndex: 4, Name: "edit_file", Target: "router.ts", Status: "DONE", DurationMs: int64Ptr(190), OutputBytes: 640},
			{Index: 9, GenerationIndex: 4, Name: "run_command", Target: "Integration test suite", Status: "DONE", DurationMs: int64Ptr(8420), OutputBytes: 24800},
			{Index: 10, GenerationIndex: 4, Name: "read_file", Target: "router.ts", Status: "DONE", DurationMs: int64Ptr(110), OutputBytes: 14800},
			{Index: 12, GenerationIndex: 5, Name: "invoke_subagent", Target: "EGM Architecture Synthesizer", Status: "DONE", DurationMs: int64Ptr(3600), OutputBytes: 13600},
			{Index: 15, GenerationIndex: 7, Name: "mcp_docs_search", Target: "api_rate_limits", Status: "DONE", DurationMs: int64Ptr(640), OutputBytes: 8400},
			{Index: 16, GenerationIndex: 8, Name: "run_command", Target: "Verify clean build", Status: "DONE", DurationMs: int64Ptr(1950), OutputBytes: 2100},
		},
		DuplicateReads: []models.DuplicateRead{
			{Path: "src/api/router.ts", ShortName: "router.ts", ReadCount: 3, ExactRepeats: 1, WastedTokens: 3700},
		},
		Subagents:    subFlat,
		SubagentTree: subTree,
		Diagnostics: []models.Diagnostic{
			{Severity: "warning", Kind: "cache_miss", StepIndex: intPtr(16), Message: "Low prefix cache hit rate (28.1%) on generation #5 (44,200 tokens · +$0.0318 extra). Root cause: Mid-session model switch (gemini-4-balanced-medium -> gemini-3-pro)."},
			{Severity: "info", Kind: "compaction_drop", StepIndex: intPtr(24), Message: "Context window compacted from 48,100 to 22,700 tokens at generation #7, reclaiming 52.8% of context window."},
			{Severity: "warning", Kind: "duplicate_read", StepIndex: nil, Message: "Duplicate identical file read on \"router.ts\" (3 total reads, 1 exact range repeat · ~3,700 wasted tokens)."},
		},
		Tasks: []models.BackgroundTask{
			{TaskID: "task-dev-server", SizeBytes: 8420, UpdatedAt: nowISO, Status: "running"},
			{TaskID: "task-integration-suite", SizeBytes: 19400, UpdatedAt: twoMinAgoISO, Status: "completed"},
		},
		Processes: []models.ProcessInfo{
			{PID: 48210, PPID: 48100, CPUPercent: 1.4, RSSMiB: 16.8, Elapsed: "04:18", Command: "tracer-core", ArgsPreview: "tracer-core serve"},
			{PID: 48305, PPID: 48100, CPUPercent: 0.8, RSSMiB: 24.0, Elapsed: "01:42", Command: "go", ArgsPreview: "go test ./..."},
		},
		ProcessesSampled: true,
	}
	hud := insights.BuildEngineerHudModel(&demo, meta.ReadDiskVersion())
	demo.Hud = &hud
	return demo
}

func GetDemoSubagentTelemetry(dataDir string, subID string) models.SessionPulse {
	pCfg := pricing.LoadConfig(dataDir)
	now := time.Now().UTC()
	nowISO := now.Format(time.RFC3339Nano)
	nowMs := now.UnixMilli()

	type subSpec struct {
		title string
		model string
		turns [][3]int64
	}
	specs := map[string]subSpec{
		"demo-sub-synthesizer": {
			title: "Subagent · Architecture Synthesizer",
			model: "gemini-4-balanced-medium",
			turns: [][3]int64{{6100, 0, 420}, {1200, 10800, 460}, {900, 14200, 420}},
		},
		"demo-sub-security": {
			title: "Subagent · Security Schema Auditor",
			model: "gemini-3.8-flash",
			turns: [][3]int64{{6200, 0, 380}, {1300, 10400, 390}, {900, 12400, 350}},
		},
		"demo-sub-readiness": {
			title: "Subagent · Implementation Readiness Reviewer",
			model: "gemini-3.8-flash",
			turns: [][3]int64{{5800, 0, 340}, {1104, 10196, 330}, {800, 11900, 310}},
		},
	}
	sp, ok := specs[subID]
	if !ok {
		return GetDemoTelemetry(dataDir, nil)
	}
	var turns []models.Turn
	var totalIn, totalCache, totalOut, warmIn, warmCache, peakCtx, latestCtx int64
	var actualUSD, listUSD, saveUSD, isoFlashUSD, isoProUSD float64
	for i, tup := range sp.turns {
		inTok, cacheTok, outTok := tup[0], tup[1], tup[2]
		promptTok := inTok + cacheTok
		if promptTok > peakCtx {
			peakCtx = promptTok
		}
		latestCtx = promptTok
		totalIn += inTok
		totalCache += cacheTok
		totalOut += outTok
		if i > 0 {
			warmIn += inTok
			warmCache += cacheTok
		}
		p := pricing.PriceGeneration(sp.model, inTok, cacheTok, outTok, &pCfg)
		actualUSD += p.RawActualCostUSD
		listUSD += p.RawListBaselineCostUSD
		saveUSD += p.RawCacheSavingsUSD
		isoFlashUSD += p.RawFlashCounterfactualUSD
		isoProUSD += p.RawProCounterfactualUSD
		hitRate := 0.0
		if promptTok > 0 {
			hitRate = pricing.Round2((float64(cacheTok) / float64(promptTok)) * 100.0)
		}
		ts := now.Add(-time.Duration((len(sp.turns)-i)*25) * time.Second).Format(time.RFC3339Nano)
		turns = append(turns, models.Turn{
			GenerationIndex:     i + 1,
			UserTurn:            1,
			StepIndex:           (i + 1) * 3,
			CreatedAt:           &ts,
			ModelName:           sp.model,
			ModelTier:           p.TierID,
			PricingConfidence:   p.PricingConfidence,
			IsLongContext:       p.IsLongContext,
			InputTokens:         inTok,
			CacheReadTokens:     cacheTok,
			OutputTokens:        outTok,
			PromptTokens:        promptTok,
			CacheHitRate:        hitRate,
			ActualCostUSD:       p.ActualCostUSD,
			ListBaselineCostUSD: p.ListBaselineCostUSD,
			CacheSavingsUSD:     p.CacheSavingsUSD,
			CumulativeCostUSD:   pricing.RoundUSD(actualUSD),
			IsoFlashCostUSD:     p.FlashCounterfactualUSD,
			IsoProCostUSD:       p.ProCounterfactualUSD,
			ToolCallCount:       2,
		})
	}
	totalPrompt := totalIn + totalCache
	overallHit := 0.0
	if totalPrompt > 0 {
		overallHit = pricing.Round2((float64(totalCache) / float64(totalPrompt)) * 100.0)
	}
	var warmPtr *float64
	if warmIn+warmCache > 0 {
		v := pricing.Round2((float64(warmCache) / float64(warmIn+warmCache)) * 100.0)
		warmPtr = &v
	}
	roundedAct := pricing.RoundUSD(actualUSD)
	roundedList := pricing.RoundUSD(listUSD)
	roundedSave := pricing.RoundUSD(saveUSD)
	savePct := 0.0
	if roundedList > 0 {
		savePct = pricing.Round2((roundedSave / roundedList) * 100.0)
	}
	sum := models.Summary{
		Generations:          len(turns),
		ParentGenerations:    len(turns),
		UserTurns:            1,
		ToolCallCount:        len(turns) * 2,
		ToolErrorCount:       0,
		PricingConfidence:    "exact",
		TotalNewInputTokens:  totalIn,
		TotalCacheReadTokens: totalCache,
		TotalPromptTokens:    totalPrompt,
		TotalOutputTokens:    totalOut,
		WarmNewInputTokens:   warmIn,
		WarmCacheReadTokens:  warmCache,
		LatestContextTokens:  latestCtx,
		PeakContextTokens:    peakCtx,
		TreePeakContextTokens: peakCtx,
		OverallCacheHitRate:  overallHit,
		WarmCacheHitRate:     warmPtr,
		ActualCostUSD:        roundedAct,
		ParentCostUSD:        roundedAct,
		ParentCostSharePct:   100.0,
		ListBaselineCostUSD:  roundedList,
		CacheSavingsUSD:      roundedSave,
		CacheSavingsPct:      savePct,
		IsoFlashCostUSD:      pricing.RoundUSD(isoFlashUSD),
		IsoProCostUSD:        pricing.RoundUSD(isoProUSD),
	}
	parentID := "demo-local-session"
	subPulse := models.SessionPulse{
		Mode:                 "demo",
		ConversationID:       &subID,
		ParentConversationID: &parentID,
		IsSubagentSession:    true,
		Title:                sp.title,
		Cwd:                  strPtr("/workspace/order-router"),
		GitBranch:            "feat/cache-tuning",
		ActiveModel:          sp.model,
		GeneratedAt:          nowISO,
		ServerTimeMs:         nowMs,
		TranscriptMtimeMs:    nowMs,
		Freshness:            ComputeFreshness("demo", nowMs, nowMs),
		Pricing: models.PulsePricing{
			Currency:        pCfg.Currency,
			HasOverrides:    pCfg.HasOverrides,
			ActiveTierRates: pCfg.Tiers[pricing.ClassifyModelTier(sp.model)],
		},
		Summary:        sum,
		ParentSummary:  sum,
		Turns:          turns,
		ModelBreakdown: buildModelBreakdownFromTurns(turns, nil),
		ContextAttribution: models.ContextAttribution{
			IsEstimated:           true,
			Methodology:           "Byte-proportioned estimate scaled to measured latest prompt tokens",
			TotalAttributedTokens: latestCtx,
			Categories: []models.ContextCategory{
				{ID: "file_reads", Label: "Workspace & Skill File Reads", Color: "#0F766E", Tokens: latestCtx * 45 / 100, SharePct: 45.0},
				{ID: "system_schemas", Label: "System, Rules & Tool Schemas", Color: "#1E5AA8", Tokens: latestCtx * 35 / 100, SharePct: 35.0},
				{ID: "model_thinking_output", Label: "Model Thinking & Tool Args", Color: "#B45309", Tokens: latestCtx * 20 / 100, SharePct: 20.0},
			},
			TopConsumers: []models.ContextConsumer{},
		},
		CacheInsights: models.CacheInsights{
			OverallCacheHitRate: overallHit,
			WarmCacheHitRate:    warmPtr,
			ColdMissByCause:     map[string]int{"model_switch": 0, "ttl_expiry": 0, "prefix_mutation": 0, "compaction": 0},
		},
		ToolBreakdown: []models.ToolBreakdown{
			{Name: "read_file", Category: "filesystem", Calls: 4, TotalOutputBytes: 18400, CarryCostUSD: pricing.RoundUSD(roundedAct * 0.45)},
			{Name: "send_message", Category: "subagent", Calls: 2, TotalOutputBytes: 1600, CarryCostUSD: pricing.RoundUSD(roundedAct * 0.08)},
		},
		Subagents:    []models.SubagentNode{},
		SubagentTree: []models.SubagentNode{},
		Diagnostics:  []models.Diagnostic{},
		Tasks:        []models.BackgroundTask{},
		Processes:    []models.ProcessInfo{},
	}
	hud := insights.BuildEngineerHudModel(&subPulse, meta.ReadDiskVersion())
	subPulse.Hud = &hud
	return subPulse
}
