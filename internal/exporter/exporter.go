// SPDX-License-Identifier: Apache-2.0

package exporter

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/analyzer"
	"github.com/unrealandychan/antigravity-tracer/internal/insights"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

// PseudonymousHash produces a deterministic 16-char hex digest for local export identifiers.
func PseudonymousHash(input string) string {
	if input == "" {
		input = "anonymous"
	}
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])[:16]
}

// BatchOptions controls local sanitized report export.
type BatchOptions struct {
	Scope          string // "session" or "account"
	ConversationID string
	Demo           bool
	DataDir        string
	Window         string // "7d", "30d", or "all"
}

type SanitizedTurnRow struct {
	GenerationIndex   int     `json:"generationIndex"`
	UserTurn          int     `json:"userTurn"`
	CreatedAt         *string `json:"createdAt,omitempty"`
	ModelName         string  `json:"modelName"`
	ModelTier         string  `json:"modelTier"`
	PricingConfidence string  `json:"pricingConfidence"`
	IsLongContext     bool    `json:"isLongContext"`
	InputTokens       int64   `json:"inputTokens"`
	CacheReadTokens   int64   `json:"cacheReadTokens"`
	OutputTokens      int64   `json:"outputTokens"`
	PromptTokens      int64   `json:"promptTokens"`
	CacheHitRatePct   float64 `json:"cacheHitRatePct"`
	ActualCostUSD     float64 `json:"actualCostUsd"`
	CacheSavingsUSD   float64 `json:"cacheSavingsUsd"`
	ToolCallCount     int     `json:"toolCallCount"`
}

type SanitizedSessionExport struct {
	Tool              string             `json:"tool"`
	Version           string             `json:"version"`
	PrivacyMode       string             `json:"privacyMode"`
	Scope             string             `json:"scope"`
	GeneratedAt       string             `json:"generatedAt"`
	ConversationID    string             `json:"conversationId"`
	Title             string             `json:"title"`
	Workspace         string             `json:"workspace,omitempty"`
	GitBranch         string             `json:"gitBranch,omitempty"`
	ActiveModel       string             `json:"activeModel"`
	PricingConfidence string             `json:"pricingConfidence"`
	Summary           models.Summary     `json:"summary"`
	WasteLedger       models.WasteLedger `json:"wasteLedger"`
	Turns             []SanitizedTurnRow `json:"turns"`
}

type SanitizedAccountRow struct {
	ConversationID      string   `json:"conversationId"`
	Title               string   `json:"title"`
	Workspace           string   `json:"workspace,omitempty"`
	GitBranch           string   `json:"gitBranch,omitempty"`
	UpdatedAt           string   `json:"updatedAt"`
	ActiveModel         string   `json:"activeModel,omitempty"`
	Generations         int      `json:"generations"`
	SubagentCount       int      `json:"subagentCount"`
	TotalPromptTokens   int64    `json:"totalPromptTokens"`
	OverallCacheHitRate float64  `json:"overallCacheHitRate"`
	WarmCacheHitPct     *float64 `json:"warmCacheHitPct,omitempty"`
	ActualCostUSD       float64  `json:"actualCostUsd"`
	CacheSavingsUSD     float64  `json:"cacheSavingsUsd"`
	WasteUSD            float64  `json:"wasteUsd"`
	PricingConfidence   string   `json:"pricingConfidence,omitempty"`
	Grade               string   `json:"grade"`
	Score               int      `json:"score"`
}

type SanitizedAccountExport struct {
	Tool                 string                     `json:"tool"`
	Version              string                     `json:"version"`
	PrivacyMode          string                     `json:"privacyMode"`
	Scope                string                     `json:"scope"`
	Window               string                     `json:"window"`
	GeneratedAt          string                     `json:"generatedAt"`
	RootSessionCount     int                        `json:"rootSessionCount"`
	SubagentSessionCount int                        `json:"subagentSessionCount"`
	ActiveWindow         models.AccountWindowBucket `json:"activeWindow"`
	ModelTiers           []models.ModelTierSlice    `json:"modelTiers"`
	Sessions             []SanitizedAccountRow      `json:"sessions"`
}

func resolveDataDir(opts BatchOptions) string {
	if strings.TrimSpace(opts.DataDir) != "" {
		return opts.DataDir
	}
	return meta.ResolveDataDir(false)
}

func buildSessionPulse(opts BatchOptions) models.SessionPulse {
	return analyzer.GetSessionPulse(analyzer.PulseOptions{
		ConversationID:       opts.ConversationID,
		Demo:                 opts.Demo,
		DataDir:              resolveDataDir(opts),
		IncludeLiveProcesses: false,
		AllowDemoFallback:    opts.Demo,
	})
}

func buildAccountFinops(opts BatchOptions) models.AccountFinops {
	return analyzer.GetAccountFinops(analyzer.AccountOptions{
		Demo:              opts.Demo,
		DataDir:           resolveDataDir(opts),
		Window:            opts.Window,
		AllowDemoFallback: opts.Demo,
	})
}

func sanitizeTitle(title string) string {
	return RedactSensitiveText(strings.TrimSpace(title))
}

// ExportMarkdown renders a local-only sanitized Markdown report with zero raw prompts or secrets.
func ExportMarkdown(opts BatchOptions) string {
	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope == "" {
		if strings.TrimSpace(opts.ConversationID) != "" {
			scope = "session"
		} else {
			scope = "account"
		}
	}

	var md string
	if scope == "session" {
		pulse := buildSessionPulse(opts)
		cid := "none"
		if pulse.ConversationID != nil {
			cid = *pulse.ConversationID
		}
		md = insights.RenderExecutiveMarkdown(insights.ExecutiveReportInput{
			Scope:          "session",
			GeneratedAt:    pulse.GeneratedAt,
			ConversationID: cid,
			Title:          sanitizeTitle(pulse.Title),
			Summary:        pulse.Summary,
			CacheInsights:  pulse.CacheInsights,
			SkillInsights:  pulse.SkillInsights,
			ToolBreakdown:  pulse.ToolBreakdown,
			Governance:     pulse.Governance,
		})
	} else {
		finops := buildAccountFinops(opts)
		aw := finops.ActiveWindow
		sum := models.Summary{
			SessionCount:               aw.SessionCount,
			Generations:                aw.Generations,
			SubagentCount:              aw.SubagentCount,
			ToolCallCount:              aw.ToolCallCount,
			ToolErrorCount:             aw.ToolErrorCount,
			TotalNewInputTokens:        aw.TotalNewInputTokens,
			TotalCacheReadTokens:       aw.TotalCacheReadTokens,
			TotalPromptTokens:          aw.TotalPromptTokens,
			TotalOutputTokens:          aw.TotalOutputTokens,
			OverallCacheHitRate:        aw.OverallCacheHitRate,
			WarmCacheHitRate:           finops.WarmCacheHitPct,
			ActualCostUSD:              aw.ActualCostUSD,
			ParentCostUSD:              aw.ParentCostUSD,
			SubagentCostUSD:            aw.SubagentCostUSD,
			ListBaselineCostUSD:        aw.ListBaselineCostUSD,
			CacheSavingsUSD:            aw.CacheSavingsUSD,
			CacheSavingsPct:            aw.CacheSavingsPct,
			FlashRightSizePotentialUSD: aw.FlashRightSizePotentialUSD,
		}
		md = insights.RenderExecutiveMarkdown(insights.ExecutiveReportInput{
			Scope:         "account",
			GeneratedAt:   finops.GeneratedAt,
			Summary:       sum,
			CacheInsights: finops.CacheInsights,
			SkillInsights: finops.SkillInsights,
			ToolBreakdown: finops.ToolBreakdown,
			Governance:    finops.Governance,
		})
	}
	return RedactSensitiveText(md)
}

// ExportCSV renders a local-only sanitized CSV (per-turn for session scope, per-session for account scope).
func ExportCSV(opts BatchOptions) string {
	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope == "" {
		if strings.TrimSpace(opts.ConversationID) != "" {
			scope = "session"
		} else {
			scope = "account"
		}
	}

	var buf strings.Builder
	w := csv.NewWriter(&buf)

	if scope == "session" {
		pulse := buildSessionPulse(opts)
		cid := ""
		if pulse.ConversationID != nil {
			cid = *pulse.ConversationID
		}
		_ = w.Write([]string{
			"conversation_id", "generation", "user_turn", "created_at", "model_name", "model_tier",
			"pricing_confidence", "is_long_context", "input_tokens", "cache_read_tokens",
			"output_tokens", "prompt_tokens", "cache_hit_pct", "actual_cost_usd", "cache_savings_usd", "tool_calls",
		})
		for _, t := range pulse.Turns {
			created := ""
			if t.CreatedAt != nil {
				created = *t.CreatedAt
			}
			_ = w.Write([]string{
				cid,
				strconv.Itoa(t.GenerationIndex),
				strconv.Itoa(t.UserTurn),
				created,
				RedactSensitiveText(t.ModelName),
				t.ModelTier,
				t.PricingConfidence,
				strconv.FormatBool(t.IsLongContext),
				strconv.FormatInt(t.InputTokens, 10),
				strconv.FormatInt(t.CacheReadTokens, 10),
				strconv.FormatInt(t.OutputTokens, 10),
				strconv.FormatInt(t.PromptTokens, 10),
				fmt.Sprintf("%.2f", t.CacheHitRate),
				fmt.Sprintf("%.6f", t.ActualCostUSD),
				fmt.Sprintf("%.6f", t.CacheSavingsUSD),
				strconv.Itoa(t.ToolCallCount),
			})
		}
		w.Flush()
		return RedactSensitiveText(buf.String())
	}

	finops := buildAccountFinops(opts)
	_ = w.Write([]string{
		"conversation_id", "title", "workspace", "git_branch", "updated_at", "active_model",
		"generations", "subagent_count", "total_prompt_tokens", "overall_cache_hit_pct",
		"warm_cache_hit_pct", "actual_cost_usd", "cache_savings_usd", "waste_usd", "pricing_confidence", "grade", "score",
	})
	rows := finops.AllSessions
	if len(rows) == 0 {
		rows = finops.TopSessions
	}
	for _, s := range rows {
		warm := ""
		if s.WarmCacheHitPct != nil {
			warm = fmt.Sprintf("%.2f", *s.WarmCacheHitPct)
		}
		_ = w.Write([]string{
			s.ConversationID,
			sanitizeTitle(s.Title),
			RedactPath(s.Cwd),
			RedactSensitiveText(s.GitBranch),
			s.UpdatedAt,
			RedactSensitiveText(s.ActiveModel),
			strconv.Itoa(s.Generations),
			strconv.Itoa(s.SubagentCount),
			strconv.FormatInt(s.TotalPromptTokens, 10),
			fmt.Sprintf("%.2f", s.OverallCacheHitRate),
			warm,
			fmt.Sprintf("%.6f", s.ActualCostUSD),
			fmt.Sprintf("%.6f", s.CacheSavingsUSD),
			fmt.Sprintf("%.6f", s.WasteUSD),
			s.PricingConfidence,
			s.Grade,
			strconv.Itoa(s.Score),
		})
	}
	w.Flush()
	return RedactSensitiveText(buf.String())
}

// ExportJSON renders a local-only sanitized JSON payload with zero raw prompts or credentials.
func ExportJSON(opts BatchOptions) string {
	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope == "" {
		if strings.TrimSpace(opts.ConversationID) != "" {
			scope = "session"
		} else {
			scope = "account"
		}
	}

	nowISO := time.Now().UTC().Format(time.RFC3339Nano)

	if scope == "session" {
		pulse := buildSessionPulse(opts)
		cid := ""
		if pulse.ConversationID != nil {
			cid = *pulse.ConversationID
		}
		ws := ""
		if pulse.Cwd != nil {
			ws = RedactPath(*pulse.Cwd)
		}
		turns := make([]SanitizedTurnRow, 0, len(pulse.Turns))
		for _, t := range pulse.Turns {
			turns = append(turns, SanitizedTurnRow{
				GenerationIndex:   t.GenerationIndex,
				UserTurn:          t.UserTurn,
				CreatedAt:         t.CreatedAt,
				ModelName:         RedactSensitiveText(t.ModelName),
				ModelTier:         t.ModelTier,
				PricingConfidence: t.PricingConfidence,
				IsLongContext:     t.IsLongContext,
				InputTokens:       t.InputTokens,
				CacheReadTokens:   t.CacheReadTokens,
				OutputTokens:      t.OutputTokens,
				PromptTokens:      t.PromptTokens,
				CacheHitRatePct:   pricing.Round2(t.CacheHitRate),
				ActualCostUSD:     t.ActualCostUSD,
				CacheSavingsUSD:   t.CacheSavingsUSD,
				ToolCallCount:     t.ToolCallCount,
			})
		}
		doc := SanitizedSessionExport{
			Tool:              meta.ServiceName,
			Version:           meta.ReadDiskVersion(),
			PrivacyMode:       "local-only-sanitized",
			Scope:             "session",
			GeneratedAt:       nowISO,
			ConversationID:    cid,
			Title:             sanitizeTitle(pulse.Title),
			Workspace:         ws,
			GitBranch:         RedactSensitiveText(pulse.GitBranch),
			ActiveModel:       RedactSensitiveText(pulse.ActiveModel),
			PricingConfidence: pulse.Summary.PricingConfidence,
			Summary:           pulse.Summary,
			WasteLedger:       pulse.WasteLedger,
			Turns:             turns,
		}
		raw, _ := json.MarshalIndent(doc, "", "  ")
		return RedactSensitiveText(string(raw)) + "\n"
	}

	finops := buildAccountFinops(opts)
	rows := finops.AllSessions
	if len(rows) == 0 {
		rows = finops.TopSessions
	}
	sanitizedRows := make([]SanitizedAccountRow, 0, len(rows))
	for _, s := range rows {
		sanitizedRows = append(sanitizedRows, SanitizedAccountRow{
			ConversationID:      s.ConversationID,
			Title:               sanitizeTitle(s.Title),
			Workspace:           RedactPath(s.Cwd),
			GitBranch:           RedactSensitiveText(s.GitBranch),
			UpdatedAt:           s.UpdatedAt,
			ActiveModel:         RedactSensitiveText(s.ActiveModel),
			Generations:         s.Generations,
			SubagentCount:       s.SubagentCount,
			TotalPromptTokens:   s.TotalPromptTokens,
			OverallCacheHitRate: s.OverallCacheHitRate,
			WarmCacheHitPct:     s.WarmCacheHitPct,
			ActualCostUSD:       s.ActualCostUSD,
			CacheSavingsUSD:     s.CacheSavingsUSD,
			WasteUSD:            s.WasteUSD,
			PricingConfidence:   s.PricingConfidence,
			Grade:               s.Grade,
			Score:               s.Score,
		})
	}
	doc := SanitizedAccountExport{
		Tool:                 meta.ServiceName,
		Version:              meta.ReadDiskVersion(),
		PrivacyMode:          "local-only-sanitized",
		Scope:                "account",
		Window:               finops.ScopeWindow,
		GeneratedAt:          nowISO,
		RootSessionCount:     finops.RootSessionCount,
		SubagentSessionCount: finops.SubagentSessionCount,
		ActiveWindow:         finops.ActiveWindow,
		ModelTiers:           finops.ModelTiers,
		Sessions:             sanitizedRows,
	}
	raw, _ := json.MarshalIndent(doc, "", "  ")
	return RedactSensitiveText(string(raw)) + "\n"
}
