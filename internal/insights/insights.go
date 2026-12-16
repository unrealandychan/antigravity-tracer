// SPDX-License-Identifier: Apache-2.0

package insights

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

var (
	skillPathRe   = regexp.MustCompile(`/(?:(builtin)/skills|plugins/([^/]+)/skills|(\.agents?|_agents?)/skills|\.gemini/config/skills)/([^/]+)/(.+)$`)
	genericSkRe   = regexp.MustCompile(`(?i)/skills/([^/]+)/(SKILL\.md|references/.+|docs/.+)$`)
	entrySkRe     = regexp.MustCompile(`(?i)(?:^|/)SKILL\.md$`)
	userReqRe     = regexp.MustCompile(`(?s)<USER_REQUEST>(.*?)</USER_REQUEST>`)
	slashTokenRe  = regexp.MustCompile(`^/([a-zA-Z0-9_:-]{2,48})$`)
	slashBannerRe = regexp.MustCompile(`(/[a-zA-Z0-9_:-]+)\s+is\s+a\s+\[Slash Command\]`)
)

type SkillPathMatch struct {
	SkillName      string
	Scope          string
	File           string
	IsEntrySkillMd bool
}

func ParseSkillReadPath(cleanPath string) *SkillPathMatch {
	if cleanPath == "" {
		return nil
	}
	normalized := strings.ReplaceAll(cleanPath, "\\", "/")
	if m := skillPathRe.FindStringSubmatch(normalized); m != nil {
		isBuiltin, pluginName, workspaceDotDir, skillName, relFile := m[1], m[2], m[3], m[4], m[5]
		scope := "global"
		if isBuiltin != "" {
			scope = "builtin"
		} else if pluginName != "" {
			scope = "plugin:" + pluginName
		} else if workspaceDotDir != "" {
			scope = "workspace"
		}
		return &SkillPathMatch{
			SkillName:      skillName,
			Scope:          scope,
			File:           relFile,
			IsEntrySkillMd: entrySkRe.MatchString(relFile),
		}
	}
	if m := genericSkRe.FindStringSubmatch(normalized); m != nil {
		return &SkillPathMatch{
			SkillName:      m[1],
			Scope:          "workspace",
			File:           m[2],
			IsEntrySkillMd: strings.EqualFold(m[2], "SKILL.md"),
		}
	}
	return nil
}

var ignoredSlashPrefixes = map[string]bool{
	"home": true, "usr": true, "tmp": true, "var": true,
	"etc": true, "opt": true, "dev": true, "proc": true,
}

func ParseSlashWorkflowsFromInput(content string) []string {
	if content == "" {
		return []string{}
	}
	var out []string
	seen := make(map[string]bool)
	add := func(wf string) {
		if !seen[wf] {
			seen[wf] = true
			out = append(out, wf)
		}
	}

	body := content
	if m := userReqRe.FindStringSubmatch(content); m != nil {
		body = m[1]
	}
	for _, tok := range strings.Fields(body) {
		if m := slashTokenRe.FindStringSubmatch(tok); m != nil {
			cand := m[1]
			if !ignoredSlashPrefixes[strings.ToLower(cand)] {
				add("/" + cand)
			}
		}
	}
	for _, m := range slashBannerRe.FindAllStringSubmatch(content, -1) {
		add(m[1])
	}
	if out == nil {
		return []string{}
	}
	return out
}

type ToolClass struct {
	Category  string
	MCPServer *string
}

func ClassifyToolCategory(toolName string, args map[string]string) ToolClass {
	if strings.HasPrefix(toolName, "mcp_") || toolName == "call_mcp_tool" || toolName == "list_resources" || toolName == "read_resource" {
		srv := "mcp"
		if strings.HasPrefix(toolName, "mcp_") {
			rest := toolName[4:]
			parts := strings.SplitN(rest, "_", 2)
			if parts[0] != "" {
				srv = parts[0]
			}
		} else if rawSrv, ok := args["ServerName"]; ok && rawSrv != "" {
			srv = strings.Trim(rawSrv, `"`)
		}
		return ToolClass{Category: "mcp", MCPServer: &srv}
	}
	switch toolName {
	case "read_file", "view_file", "view_file_outline", "view_code_item", "edit_file", "write_file", "grep_search", "find_by_name", "list_dir":
		return ToolClass{Category: "filesystem"}
	case "run_command", "manage_task":
		return ToolClass{Category: "shell"}
	case "invoke_subagent", "define_subagent", "manage_subagents", "send_message", "swarm", "read_board", "post_message", "swarm_wait":
		return ToolClass{Category: "subagent"}
	default:
		return ToolClass{Category: "interactive"}
	}
}

func IsReadOnlyInspectionTool(toolName string) bool {
	switch strings.TrimSpace(toolName) {
	case "read_file", "view_file", "view_file_outline", "view_code_item",
		"grep_search", "find_by_name", "list_dir", "list_resources", "read_resource":
		return true
	default:
		return false
	}
}

func Percentile(sortedValues []int64, p float64) *int64 {
	if len(sortedValues) == 0 {
		return nil
	}
	idx := int(math.Ceil((p/100.0)*float64(len(sortedValues)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sortedValues) {
		idx = len(sortedValues) - 1
	}
	val := sortedValues[idx]
	return &val
}

func FormatInt(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10) / 10
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type GovernanceInput struct {
	Scope         string
	Summary       models.Summary
	CacheInsights models.CacheInsights
	SkillInsights models.SkillInsights
	ToolInsights  models.ToolInsights
	WasteLedger   models.WasteLedger
	SubagentCount int
	Turns         []models.Turn
	ToolCalls     []models.ToolCall
	SubagentNodes []models.SubagentNode
	PricingConfig *pricing.Config
}

func BuildGovernanceReport(in GovernanceInput) models.GovernanceReport {
	scope := in.Scope
	if scope == "" {
		scope = "session"
	}
	s := in.Summary
	warmHit := s.OverallCacheHitRate
	hasWarmHit := false
	if in.CacheInsights.WarmCacheHitRate != nil {
		warmHit = *in.CacheInsights.WarmCacheHitRate
		hasWarmHit = true
	} else if s.WarmCacheHitRate != nil {
		warmHit = *s.WarmCacheHitRate
		hasWarmHit = true
	}

	totalSpend := s.ActualCostUSD
	surchargeTurns := in.CacheInsights.SurchargeLongContextGenerations

	sessCount := s.SessionCount
	if sessCount < 1 {
		sessCount = 1
	}
	warmGenerations := s.Generations - sessCount
	if warmGenerations < 0 {
		warmGenerations = 0
	}

	cacheScore := 85
	if warmGenerations > 0 {
		cacheScore = clampInt(int(math.Round((warmHit/90.0)*100.0)), 0, 100)
	}

	dupReadsPerSession := float64(in.WasteLedger.DuplicateReadCount) / float64(sessCount)
	surchargePerSession := float64(surchargeTurns) / float64(sessCount)
	peakPenalty := 0.0
	if s.PeakContextTokens > 200_000 {
		peakPenalty = math.Min(12.0, (float64(s.PeakContextTokens-200_000)/25_000.0)*4.0)
	} else if s.PeakContextTokens > 160_000 {
		peakPenalty = 2.0
	}
	hygieneScore := clampInt(int(math.Round(100.0-dupReadsPerSession*6.0-surchargePerSession*7.0-peakPenalty)), 20, 100)

	recommendations, totalOpt, stage4Savings := runCounterfactualWaterfall(in, scope, warmHit, hasWarmHit)

	surchargeRatio := 0.0
	if s.Generations > 0 {
		surchargeRatio = float64(surchargeTurns) / float64(s.Generations)
	}
	rightSizeRatio := 0.0
	if totalSpend > 0 {
		rightSizeRatio = stage4Savings / totalSpend
	}
	routingScore := clampInt(int(math.Round(100.0-surchargeRatio*60.0-rightSizeRatio*35.0)), 25, 100)

	toolErrRate := 0.0
	if s.ToolCallCount > 0 {
		toolErrRate = float64(s.ToolErrorCount) / float64(s.ToolCallCount)
	}
	bloatedSkills := 0
	repeatSkillReads := 0
	for _, sk := range in.SkillInsights.Skills {
		if sk.IsBloated {
			bloatedSkills++
		}
		rep := sk.RepeatReads
		if rep == 0 && sk.EntryReads > 1 {
			rep = sk.EntryReads - 1
		}
		repeatSkillReads += rep
	}
	repeatPerSession := float64(repeatSkillReads) / float64(sessCount)
	disciplineScore := clampInt(int(math.Round(100.0-toolErrRate*150.0-float64(bloatedSkills)*12.0-repeatPerSession*6.0)), 30, 100)

	overallScore := int(math.Round(
		float64(cacheScore)*0.40 +
			float64(hygieneScore)*0.25 +
			float64(routingScore)*0.20 +
			float64(disciplineScore)*0.15,
	))
	grade := "D"
	switch {
	case overallScore >= 90:
		grade = "A"
	case overallScore >= 80:
		grade = "B"
	case overallScore >= 68:
		grade = "C"
	}

	scopeLabel := "Session"
	if scope == "account" {
		scopeLabel = "Workspace Portfolio"
	}
	execHeadline := fmt.Sprintf(
		"%s FinOps Grade %s (%d/100): $%.4f net spend ($%.4f saved via %.1f%% prefix caching; $%.4f additional optimization potential identified).",
		scopeLabel, grade, overallScore, totalSpend, s.CacheSavingsUSD, s.OverallCacheHitRate, totalOpt,
	)

	return models.GovernanceReport{
		Score: overallScore,
		Grade: grade,
		Pillars: models.GovernancePillars{
			CacheEfficiency:     cacheScore,
			ContextHygiene:      hygieneScore,
			ModelRouting:        routingScore,
			ToolSkillDiscipline: disciplineScore,
		},
		ExecutiveHeadline:             execHeadline,
		TotalOptimizationPotentialUSD: totalOpt,
		Recommendations:               recommendations,
	}
}

type ExecutiveReportInput struct {
	Scope          string
	GeneratedAt    string
	ConversationID string
	Title          string
	Summary        models.Summary
	CacheInsights  models.CacheInsights
	SkillInsights  models.SkillInsights
	ToolBreakdown  []models.ToolBreakdown
	Governance     models.GovernanceReport
}

func RenderExecutiveMarkdown(in ExecutiveReportInput) string {
	isAccount := in.Scope == "account"
	s := in.Summary
	gov := in.Governance
	genAt := in.GeneratedAt
	if genAt == "" {
		genAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	grade := gov.Grade
	if grade == "" {
		grade = "B"
	}

	var scopeDesc string
	if isAccount {
		scopeDesc = fmt.Sprintf("Local Multi-Session Rollup (%d root sessions)", s.SessionCount)
	} else {
		title := in.Title
		if title == "" {
			title = "Session"
		}
		scopeDesc = fmt.Sprintf("Conversation `%s` (%s)", in.ConversationID, title)
	}

	warmRate := s.OverallCacheHitRate
	if in.CacheInsights.WarmCacheHitRate != nil {
		warmRate = *in.CacheInsights.WarmCacheHitRate
	} else if s.WarmCacheHitRate != nil {
		warmRate = *s.WarmCacheHitRate
	}

	lines := []string{
		"# Antigravity Tracer — Local FinOps & Telemetry Summary",
		"",
		fmt.Sprintf("- **Generated At**: %s", genAt),
		fmt.Sprintf("- **Scope**: %s", scopeDesc),
		fmt.Sprintf("- **Privacy Mode**: `local-only-sanitized` (zero outbound telemetry)"),
		fmt.Sprintf("- **Efficiency Grade**: **%s (%d/100)**", grade, gov.Score),
		"",
		fmt.Sprintf("> %s", gov.ExecutiveHeadline),
		"",
		"## 1. Financial & Token KPIs",
		"",
		"| Metric | Value |",
		"| :--- | :--- |",
		fmt.Sprintf("| **Net Estimated Spend** | `$%.4f` (Parent: `$%.4f` · Subagents: `$%.4f`) |", s.ActualCostUSD, s.ParentCostUSD, s.SubagentCostUSD),
		fmt.Sprintf("| **Uncached List Baseline** | `$%.4f` |", s.ListBaselineCostUSD),
		fmt.Sprintf("| **Prefix Cache Savings** | `$%.4f` (`%.1f%%` saved vs. uncached) |", s.CacheSavingsUSD, s.CacheSavingsPct),
		fmt.Sprintf("| **Additional Optimization Potential** | `$%.4f` |", gov.TotalOptimizationPotentialUSD),
		fmt.Sprintf("| **Overall / Warm Cache Hit Rate** | `%.1f%%` overall · `%.1f%%` warm turns |", s.OverallCacheHitRate, warmRate),
		fmt.Sprintf("| **Prompt Tokens (Cached + New)** | `%s` (`%s` cached + `%s` uncached) |", FormatInt(s.TotalPromptTokens), FormatInt(s.TotalCacheReadTokens), FormatInt(s.TotalNewInputTokens)),
		fmt.Sprintf("| **Output Tokens** | `%s` |", FormatInt(s.TotalOutputTokens)),
		fmt.Sprintf("| **Generations / Subagents / Tools** | `%d` generations · `%d` subagents · `%d` tool calls |", s.Generations, s.SubagentCount, s.ToolCallCount),
		"",
		"## 2. Prioritized Corporate Recommendations",
		"",
	}

	for _, rec := range gov.Recommendations {
		var badgeTag string
		switch {
		case rec.Kind == "reliability":
			badgeTag = "Reliability Guardrail"
		case rec.Kind == "baseline" || rec.EstimatedSavingsUSD < minActionableSavingsUSD:
			badgeTag = "Healthy Baseline"
		default:
			badgeTag = fmt.Sprintf("Est. Savings: $%.4f", rec.EstimatedSavingsUSD)
		}
		lines = append(lines,
			fmt.Sprintf("### [%s] %s *(Category: %s · %s)*", rec.Priority, rec.Title, rec.Category, badgeTag),
			fmt.Sprintf("- **Observed Finding**: %s", rec.Finding),
			fmt.Sprintf("- **Recommended Corporate Policy**: %s", rec.CorporateAction),
			"",
		)
	}

	if len(in.SkillInsights.Skills) > 0 || len(in.SkillInsights.SlashWorkflows) > 0 {
		lines = append(lines, "## 3. Skills & Slash Workflow Adoption", "")
		if len(in.SkillInsights.SlashWorkflows) > 0 {
			parts := make([]string, 0, len(in.SkillInsights.SlashWorkflows))
			for _, wf := range in.SkillInsights.SlashWorkflows {
				parts = append(parts, fmt.Sprintf("`%s` (×%d)", wf.Name, wf.Count))
			}
			lines = append(lines, "- **Slash Workflows Invoked**: "+strings.Join(parts, ", "))
		}
		if len(in.SkillInsights.Skills) > 0 {
			lines = append(lines,
				"",
				"| Skill | Scope | Reads | Payload Injected | Est. Tokens | Status |",
				"| :--- | :--- | :--- | :--- | :--- | :--- |",
			)
			for _, sk := range in.SkillInsights.Skills {
				status := "Optimal"
				if sk.IsBloated {
					status = "Bloated (>12KB)"
				} else if sk.ReadCount > 1 {
					status = "Re-read"
				}
				lines = append(lines, fmt.Sprintf(
					"| `%s` | `%s` | %d× | %.1f KiB | ~%s | %s |",
					sk.SkillName, sk.Scope, sk.ReadCount, float64(sk.BytesRead)/1024.0, FormatInt(sk.EstimatedTokens), status,
				))
			}
			lines = append(lines, "")
		}
	}

	if len(in.ToolBreakdown) > 0 {
		lines = append(lines,
			"## 4. Tool & MCP Ecosystem Footprint",
			"",
			"| Tool | Category | Calls | Errors | p95 Latency | Total Payload | Carry Cost |",
			"| :--- | :--- | :--- | :--- | :--- | :--- | :--- |",
		)
		limit := len(in.ToolBreakdown)
		if limit > 12 {
			limit = 12
		}
		for _, tb := range in.ToolBreakdown[:limit] {
			cat := tb.Category
			if cat == "" {
				cat = "tool"
			}
			p95 := "n/a"
			if tb.P95DurationMs != nil {
				p95 = fmt.Sprintf("%dms", *tb.P95DurationMs)
			}
			lines = append(lines, fmt.Sprintf(
				"| `%s` | `%s` | %d | %d | %s | %.1f KiB | `$%.4f` |",
				tb.Name, cat, tb.Calls, tb.Errors, p95, float64(tb.TotalOutputBytes)/1024.0, tb.CarryCostUSD,
			))
		}
		lines = append(lines, "")
	}

	return strings.Join(lines, "\n")
}

func BuildEngineerHudModel(pulse *models.SessionPulse, diskVersion string) models.HudModel {
	if diskVersion == "" {
		diskVersion = meta.ReadDiskVersion()
	}
	var s, pSum models.Summary
	activeModel := "auto"
	var tierRates pricing.Tier
	hasRates := false
	if pulse != nil {
		s = pulse.Summary
		pSum = pulse.ParentSummary
		if pulse.ActiveModel != "" {
			activeModel = pulse.ActiveModel
		}
		if pulse.Pricing.ActiveTierRates.InputPer1M > 0 || pulse.Pricing.ActiveTierRates.OutputPer1M > 0 {
			tierRates = pulse.Pricing.ActiveTierRates
			hasRates = true
		}
	}
	modelTier := pricing.ClassifyModelTier(activeModel)
	if !hasRates {
		defs := pricing.DefaultTiers()
		if t, ok := defs[modelTier]; ok {
			tierRates = t
		} else {
			tierRates = defs["flash"]
		}
	}
	isEstimatedModelRate := pulse == nil || pricing.IsEstimatedModelTier(pulse.ActiveModel) || pulse.Summary.PricingConfidence == pricing.ConfidenceEstimatedAuto

	activeContextTokens := pSum.LatestContextTokens
	peakContextTokens := pSum.PeakContextTokens
	totalSessionTokens := s.TotalPromptTokens + s.TotalOutputTokens
	const thresholdTokens int64 = pricing.LongContextThresholdTokens
	contextFillPct := round1((float64(activeContextTokens) / float64(thresholdTokens)) * 100.0)
	contextState := "normal"
	if activeContextTokens >= thresholdTokens {
		contextState = "critical"
	} else if activeContextTokens >= 160_000 {
		contextState = "warning"
	}

	hasLongContextRateJump := tierRates.LongInputPer1M > tierRates.InputPer1M
	contextLabel := "200K Context Window"
	if hasLongContextRateJump {
		contextLabel = "200K Rate Cliff (2x)"
	}

	var warmCacheHitPct *float64
	if pulse != nil {
		var raw *float64
		if s.WarmCacheHitRate != nil {
			raw = s.WarmCacheHitRate
		} else if pulse.CacheInsights.WarmCacheHitRate != nil {
			raw = pulse.CacheInsights.WarmCacheHitRate
		}
		if raw != nil {
			v := round1(*raw)
			warmCacheHitPct = &v
		}
	}
	overallCacheHitPct := round1(s.OverallCacheHitRate)
	cacheState := "warmup"
	if warmCacheHitPct != nil {
		switch {
		case *warmCacheHitPct >= 75:
			cacheState = "healthy"
		case *warmCacheHitPct >= 50:
			cacheState = "warning"
		default:
			cacheState = "cold"
		}
	}

	sessionCost := pricing.RoundUSD(s.ActualCostUSD)
	cacheSavings := pricing.RoundUSD(s.CacheSavingsUSD)
	subCount := s.SubagentCount
	subCost := pricing.RoundUSD(s.SubagentCostUSD)

	activeAlerts := make([]models.HudAlert, 0, 3)
	if activeContextTokens >= thresholdTokens {
		msg := fmt.Sprintf("Active context (%dK) reached 200K — run /compact to trim prompt carry.", int(math.Round(float64(activeContextTokens)/1000.0)))
		if hasLongContextRateJump {
			msg = fmt.Sprintf("Active context (%dK) reached 200K — 2x long-context pricing active; run /compact.", int(math.Round(float64(activeContextTokens)/1000.0)))
		}
		activeAlerts = append(activeAlerts, models.HudAlert{
			Code:     "context_200k",
			Severity: "critical",
			Message:  msg,
		})
	} else if activeContextTokens >= 160_000 {
		msg := fmt.Sprintf("Active context at %dK / 200K (%.0f%%).", int(math.Round(float64(activeContextTokens)/1000.0)), contextFillPct)
		if hasLongContextRateJump {
			msg = fmt.Sprintf("Approaching 200K rate cliff (%dK / 200K · %.0f%%) — consider /compact soon.", int(math.Round(float64(activeContextTokens)/1000.0)), contextFillPct)
		}
		activeAlerts = append(activeAlerts, models.HudAlert{
			Code:     "context_160k",
			Severity: "warning",
			Message:  msg,
		})
	}

	if pulse != nil && len(pulse.Turns) >= 2 {
		last := pulse.Turns[len(pulse.Turns)-1]
		isCompaction := last.Anomaly != nil && *last.Anomaly == "compaction"
		if !isCompaction && last.PromptTokens >= 6144 && last.CacheHitRate < 50 {
			causeStr := "prefix reset"
			if last.Anomaly != nil && *last.Anomaly != "" {
				causeStr = strings.ReplaceAll(*last.Anomaly, "_", " ")
			}
			activeAlerts = append(activeAlerts, models.HudAlert{
				Code:     "cold_cache_miss",
				Severity: "warning",
				Message:  fmt.Sprintf("Cold prefix-cache hit (%.1f%%) on turn #%d (%s).", last.CacheHitRate, last.GenerationIndex, causeStr),
			})
		}
	}

	if pulse != nil && pulse.WasteLedger.DuplicateReadCount > 0 {
		activeAlerts = append(activeAlerts, models.HudAlert{
			Code:     "duplicate_read",
			Severity: "warning",
			Message:  fmt.Sprintf("%d duplicate file-range read(s) (~%s wasted tokens).", pulse.WasteLedger.DuplicateReadCount, FormatInt(pulse.WasteLedger.DuplicateReadTokens)),
		})
	}

	reloadRequired := meta.CompareSemver(diskVersion, meta.Version) > 0
	var updateNotice *string
	if reloadRequired {
		msg := fmt.Sprintf("Updated to v%s on disk (running v%s) — reload Sidecar or window to activate", diskVersion, meta.Version)
		updateNotice = &msg
	}

	var convID, cwd *string
	title := "No active session"
	cwdMatched := false
	if pulse != nil {
		convID = pulse.ConversationID
		if pulse.Title != "" {
			title = pulse.Title
		}
		cwd = pulse.Cwd
		cwdMatched = pulse.CwdMatched
	}

	return models.HudModel{
		Version:                meta.Version,
		DiskVersion:            diskVersion,
		ReloadRequired:         reloadRequired,
		ConversationID:         convID,
		Title:                  title,
		Cwd:                    cwd,
		CwdMatched:             cwdMatched,
		ActiveModel:            activeModel,
		ModelTier:              modelTier,
		IsEstimatedModelRate:   isEstimatedModelRate,
		ActiveContextTokens:    activeContextTokens,
		PeakContextTokens:      peakContextTokens,
		TotalSessionTokens:     totalSessionTokens,
		ContextThresholdTokens: thresholdTokens,
		ContextFillPct:         contextFillPct,
		ContextState:           contextState,
		HasLongContextRateJump: hasLongContextRateJump,
		HasLongContextCliff:    hasLongContextRateJump,
		ContextLabel:           contextLabel,
		WarmCacheHitPct:        warmCacheHitPct,
		OverallCacheHitPct:     overallCacheHitPct,
		CacheState:             cacheState,
		SessionCostUSD:         sessionCost,
		CacheSavingsUSD:        cacheSavings,
		SubagentCount:          subCount,
		SubagentCostUSD:        subCost,
		ActiveAlerts:           activeAlerts,
		UpdateNotice:           updateNotice,
	}
}

func BuildCompactPulseDigest(pulse *models.SessionPulse, hud *models.HudModel, includeRawTurns bool) map[string]any {
	var resolvedHud models.HudModel
	if hud != nil {
		resolvedHud = *hud
	} else if pulse != nil && pulse.Hud != nil {
		resolvedHud = *pulse.Hud
	} else {
		resolvedHud = BuildEngineerHudModel(pulse, "")
	}

	if pulse == nil {
		return map[string]any{
			"version": resolvedHud.Version,
			"mode":    "empty",
			"hud":     resolvedHud,
		}
	}

	nonZeroCats := make([]models.ContextCategory, 0, len(pulse.ContextAttribution.Categories))
	for _, c := range pulse.ContextAttribution.Categories {
		if c.Tokens > 0 {
			nonZeroCats = append(nonZeroCats, c)
		}
	}
	topCons := pulse.ContextAttribution.TopConsumers
	if len(topCons) > 5 {
		topCons = topCons[:5]
	}
	topTools := pulse.ToolBreakdown
	if len(topTools) > 6 {
		topTools = topTools[:6]
	}
	slowTools := pulse.SlowestTools
	if len(slowTools) > 4 {
		slowTools = slowTools[:4]
	}

	digest := map[string]any{
		"version":           resolvedHud.Version,
		"mode":              pulse.Mode,
		"conversationId":    pulse.ConversationID,
		"title":             pulse.Title,
		"cwd":               pulse.Cwd,
		"cwdMatched":        pulse.CwdMatched,
		"activeModel":       pulse.ActiveModel,
		"finopsGrade":       fmt.Sprintf("%s (%d/100)", pulse.Governance.Grade, pulse.Governance.Score),
		"executiveHeadline": pulse.Governance.ExecutiveHeadline,
		"hud":               resolvedHud,
		"summary":           pulse.Summary,
		"contextAttribution": map[string]any{
			"categories":   nonZeroCats,
			"topConsumers": topCons,
		},
		"wasteLedger":              pulse.WasteLedger,
		"skillInsights":            pulse.SkillInsights,
		"subagentTree":             pulse.SubagentTree,
		"topTools":                 topTools,
		"slowestTools":             slowTools,
		"corporateRecommendations": pulse.Governance.Recommendations,
		"diagnostics":              pulse.Diagnostics,
	}
	if includeRawTurns {
		digest["turns"] = pulse.Turns
		digest["toolWaterfall"] = pulse.ToolWaterfall
	}
	return digest
}
