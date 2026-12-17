// SPDX-License-Identifier: Apache-2.0

package internal_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/analyzer"
	"github.com/unrealandychan/antigravity-tracer/internal/compare"
	"github.com/unrealandychan/antigravity-tracer/internal/doctor"
	"github.com/unrealandychan/antigravity-tracer/internal/exporter"
	"github.com/unrealandychan/antigravity-tracer/internal/guard"
	"github.com/unrealandychan/antigravity-tracer/internal/insights"
	"github.com/unrealandychan/antigravity-tracer/internal/mcp"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
	"github.com/unrealandychan/antigravity-tracer/internal/server"
	"github.com/unrealandychan/antigravity-tracer/ui"
)

func mustWriteFile(t *testing.T, p string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func makeTranscriptStep(step map[string]any) string {
	b, _ := json.Marshal(step)
	return string(b) + "\n"
}

func TestPricingModernModelsAndConfidence(t *testing.T) {
	cases := []struct {
		model     string
		wantTier  string
		wantConf  string
		wantIsEst bool
	}{
		{"gemini-4-carbon-high", "gemini-4-carbon", "exact", false},
		{"gemini-4-carbon-medium", "gemini-4-carbon", "exact", false},
		{"gemini-4-argon-low", "gemini-4-carbon", "exact", false},
		{"gemini-4-neon-medium", "gemini-4-neon", "exact", false},
		{"gemini-4-neon-high", "gemini-4-neon", "exact", false},
		{"gemini-4-neon-xhigh", "gemini-4-neon", "exact", false},
		{"gemini-pro-orchestrator", "gemini-4-neon", "exact", false},
		{"gemini-4-hydrogen-high", "gemini-4-hydrogen", "exact", false},
		{"gemini-4-hydrogen-medium", "gemini-4-hydrogen", "exact", false},
		{"gemini-4-balanced-medium", "gemini-4-hydrogen", "exact", false},
		{"gemini-4-medium", "gemini-4-hydrogen", "exact", false},
		{"gemini-3.1-pro-high", "gemini-3-pro", "exact", false},
		{"gemini-3-pro", "gemini-3-pro", "exact", false},
		{"gemini-3.8-flash-medium", "gemini-3-flash", "exact", false},
		{"gemini-3.8-flash-high", "gemini-3-flash", "exact", false},
		{"gemini-3.7-flash-low", "gemini-3-flash", "exact", false},
		{"claude-opus-5-5-max", "gemini-4-carbon", "exact", false},
		{"claude-opus-4", "gemini-4-carbon", "exact", false},
		{"claude-sonnet-5-5-high", "claude-sonnet", "exact", false},
		{"claude-sonnet-4", "claude-sonnet", "exact", false},
		{"claude-3.5-haiku", "flash", "exact", false},
		{"gemini-2.5-pro", "pro", "exact", false},
		{"gemini-2.5-flash", "flash", "exact", false},
		{"gemini-2.5-flash-lite", "flash-lite", "exact", false},
		{"gpt-4o-mini", "flash-lite", "exact", false},
		{"gpt-5", "gemini-4-neon", "exact", false},
		{"gpt-4o", "gemini-4-neon", "exact", false},
		{"o3", "gemini-4-neon", "exact", false},
		{"auto", "flash", "estimated_auto", true},
		{"inherit", "flash", "estimated_auto", true},
		{"", "flash", "estimated_auto", true},
		{"mystery-custom-llm", "flash", "estimated_auto", true},
	}

	cfg := pricing.LoadConfig("")
	for _, tc := range cases {
		gotTier := pricing.ClassifyModelTier(tc.model)
		gotEst := pricing.IsEstimatedModelTier(tc.model)
		gen := pricing.PriceGeneration(tc.model, 10_000, 90_000, 1_000, &cfg)
		if gotTier != tc.wantTier {
			t.Errorf("ClassifyModelTier(%q) = %q, want %q", tc.model, gotTier, tc.wantTier)
		}
		if gotEst != tc.wantIsEst {
			t.Errorf("IsEstimatedModelTier(%q) = %v, want %v", tc.model, gotEst, tc.wantIsEst)
		}
		if gen.PricingConfidence != tc.wantConf {
			t.Errorf("PriceGeneration(%q).PricingConfidence = %q, want %q", tc.model, gen.PricingConfidence, tc.wantConf)
		}
	}

	// Verify >200K surcharge applies to Gemini 3.1 Pro & Gemini 2.5 Pro, NOT Gemini 4 Neon/Carbon or Gemini 3.8 Flash.
	pro3Long := pricing.PriceGeneration("gemini-3.1-pro-high", 50_000, 200_000, 2_000, &cfg)
	if !pro3Long.IsLongContext || !pro3Long.HasLongContextSurcharge {
		t.Fatalf("expected gemini-3.1-pro >200K turn to have long-context surcharge: %+v", pro3Long)
	}
	wantPro3Long := pricing.RoundUSD((50_000.0/1e6)*4.0 + (200_000.0/1e6)*0.4 + (2_000.0/1e6)*18.0)
	if math.Abs(pro3Long.ActualCostUSD-wantPro3Long) > 1e-6 {
		t.Fatalf("gemini-3.1-pro >200K cost = %.6f, want %.6f", pro3Long.ActualCostUSD, wantPro3Long)
	}

	neonLong := pricing.PriceGeneration("gemini-4-neon-medium", 50_000, 200_000, 2_000, &cfg)
	if !neonLong.IsLongContext || neonLong.HasLongContextSurcharge {
		t.Fatalf("expected gemini-4-neon >200K turn to have NO surcharge (flat across 1M): %+v", neonLong)
	}
	wantNeonLong := pricing.RoundUSD((50_000.0/1e6)*3.0 + (200_000.0/1e6)*0.15 + (2_000.0/1e6)*15.0)
	if math.Abs(neonLong.ActualCostUSD-wantNeonLong) > 1e-6 {
		t.Fatalf("gemini-4-neon >200K cost = %.6f, want %.6f", neonLong.ActualCostUSD, wantNeonLong)
	}

	carbonLong := pricing.PriceGeneration("gemini-4-carbon-high", 50_000, 200_000, 2_000, &cfg)
	if !carbonLong.IsLongContext || carbonLong.HasLongContextSurcharge {
		t.Fatalf("expected gemini-4-carbon >200K turn to have NO surcharge (flat across 1M): %+v", carbonLong)
	}
	wantCarbonLong := pricing.RoundUSD((50_000.0/1e6)*4.0 + (200_000.0/1e6)*0.20 + (2_000.0/1e6)*20.0)
	if math.Abs(carbonLong.ActualCostUSD-wantCarbonLong) > 1e-6 {
		t.Fatalf("gemini-4-carbon >200K cost = %.6f, want %.6f", carbonLong.ActualCostUSD, wantCarbonLong)
	}

	flashLong := pricing.PriceGeneration("gemini-3.8-flash-medium", 50_000, 200_000, 2_000, &cfg)
	if !flashLong.IsLongContext || flashLong.HasLongContextSurcharge {
		t.Fatalf("expected gemini-3.8-flash >200K turn to have NO surcharge: %+v", flashLong)
	}
	wantFlashLong := pricing.RoundUSD((50_000.0/1e6)*0.75 + (200_000.0/1e6)*0.075 + (2_000.0/1e6)*3.75)
	if math.Abs(flashLong.ActualCostUSD-wantFlashLong) > 1e-6 {
		t.Fatalf("gemini-3.8-flash >200K cost = %.6f, want %.6f", flashLong.ActualCostUSD, wantFlashLong)
	}

	// Verify SaveConfig + Reset.
	tmpData := t.TempDir()
	customRate := 9.99
	saved, err := pricing.SaveConfig(tmpData, pricing.SavePayload{
		Currency: "USD",
		Tiers: map[string]map[string]*float64{
			"pro": {"inputPer1M": &customRate},
		},
	})
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if !saved.HasOverrides || saved.Tiers["pro"].InputPer1M != 9.99 {
		t.Fatalf("expected custom pro override 9.99, got %+v", saved.Tiers["pro"])
	}
	resetCfg, err := pricing.SaveConfig(tmpData, pricing.SavePayload{Reset: true})
	if err != nil {
		t.Fatalf("Reset SaveConfig: %v", err)
	}
	if resetCfg.HasOverrides || resetCfg.Tiers["pro"].InputPer1M != 1.25 {
		t.Fatalf("expected reset pro default 1.25, got %+v", resetCfg.Tiers["pro"])
	}
}

func TestAnalyzerAccuracyCheckpointSwarmWarmCacheAndParity(t *testing.T) {
	tmpBrain := t.TempDir()
	tmpData := t.TempDir()
	t.Setenv("TRACER_BRAIN_DIRS", tmpBrain)
	t.Setenv("TRACER_DATA_DIR", tmpData)

	parentID := "11111111-1111-1111-1111-111111111111"
	subID := "22222222-2222-2222-2222-222222222222"
	swarmID := "33333333-3333-3333-3333-333333333333"

	subPath := filepath.Join(tmpBrain, subID, ".system_generated", "logs", "transcript_full.jsonl")
	swarmPath := filepath.Join(tmpBrain, swarmID, ".system_generated", "logs", "transcript_full.jsonl")
	parentPath := filepath.Join(tmpBrain, parentID, ".system_generated", "logs", "transcript_full.jsonl")

	// Subagent via invoke_subagent: 1 flash turn.
	subJSONL := makeTranscriptStep(map[string]any{
		"step_index": 0, "type": "SYSTEM_MESSAGE", "created_at": "2026-12-15T10:00:05Z", "content": "Investigate module",
	}) + makeTranscriptStep(map[string]any{
		"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": "2026-12-15T10:00:06Z",
		"model": "gemini-3.8-flash-medium", "input_tokens": 10_000, "cache_read_tokens": 0, "output_tokens": 500,
	})
	mustWriteFile(t, subPath, subJSONL)

	// Swarm worker via swarm{action:"add"} (snake_case conversation_id): 1 pro (neon) turn.
	swarmJSONL := makeTranscriptStep(map[string]any{
		"step_index": 0, "type": "SYSTEM_MESSAGE", "created_at": "2026-12-15T10:00:10Z", "content": "Swarm task",
	}) + makeTranscriptStep(map[string]any{
		"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": "2026-12-15T10:00:12Z",
		"model": "gemini-4-neon-high", "input_tokens": 12_000, "cache_read_tokens": 8_000, "output_tokens": 600,
	})
	mustWriteFile(t, swarmPath, swarmJSONL)

	// Parent session:
	// Turn 1 (cold warmup): pro, 20K in, 0 cache, 1K out; reads /repo/app.go
	// Turn 2 (warm): pro, 5K in, 20K cache, 1K out (80% warm cache hit); edits /repo/app.go then reads /repo/app.go (NOT duplicate after edit!), spawns invoke_subagent & swarm worker
	// CHECKPOINT with real tokens: pro, 210K in, 0 cache, 2K out (>200K long-context surcharge!)
	// Turn 4 (post-compaction cold start): pro, 15K in, 0 cache, 500 out — MUST BE EXCLUDED from WarmCacheHitRate!
	// Turn 5 (warm post-compaction): pro, 2K in, 18K cache, 500 out (90% warm cache hit)
	parentJSONL := strings.Join([]string{
		makeTranscriptStep(map[string]any{
			"step_index": 0, "type": "USER_INPUT", "created_at": "2026-12-15T10:00:00Z", "content": "Refactor app.go safely",
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": "2026-12-15T10:00:02Z",
			"model": "gemini-3-pro", "input_tokens": 20_000, "cache_read_tokens": 0, "output_tokens": 1_000,
			"tool_calls": []map[string]any{
				{"name": "read_file", "args": map[string]any{"Path": "/repo/app.go", "StartLine": "1", "EndLine": "50"}},
			},
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 2, "type": "TOOL_RESULT", "status": "DONE", "created_at": "2026-12-15T10:00:03Z", "content": strings.Repeat("a", 4000),
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 3, "type": "PLANNER_RESPONSE", "created_at": "2026-12-15T10:00:04Z",
			"model": "gemini-3-pro", "input_tokens": 5_000, "cache_read_tokens": 20_000, "output_tokens": 1_000,
			"tool_calls": []map[string]any{
				{"name": "edit_file", "args": map[string]any{"Path": "/repo/app.go"}},
				{"name": "read_file", "args": map[string]any{"Path": "/repo/app.go", "StartLine": "1", "EndLine": "50"}},
				{"name": "invoke_subagent", "args": map[string]any{"TypeName": "explorer", "Role": "Explore", "Model": "gemini-3.8-flash-medium"}},
				{"name": "swarm", "args": map[string]any{"action": "add", "name": "worker-a", "model": "gemini-4-neon-high"}},
			},
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 4, "type": "TOOL_RESULT", "status": "DONE", "created_at": "2026-12-15T10:00:04Z", "content": "edited",
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 5, "type": "TOOL_RESULT", "status": "DONE", "created_at": "2026-12-15T10:00:04Z", "content": strings.Repeat("b", 4000),
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 6, "type": "TOOL_RESULT", "status": "DONE", "created_at": "2026-12-15T10:00:07Z",
			"content": fmt.Sprintf("Created the following subagent:\n{\n  \"conversationId\": \"%s\",\n  \"logAbsoluteUri\": \"file://%s\"\n}", subID, subPath),
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 7, "type": "TOOL_RESULT", "status": "DONE", "created_at": "2026-12-15T10:00:13Z",
			"content": fmt.Sprintf("{\"name\":\"worker-a\",\"model\":\"gemini-4-neon-high\",\"conversation_id\":\"%s\"}", swarmID),
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 8, "type": "CHECKPOINT", "created_at": "2026-12-15T10:00:20Z",
			"model": "gemini-3-pro", "input_tokens": 210_000, "cache_read_tokens": 0, "output_tokens": 2_000,
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 9, "type": "PLANNER_RESPONSE", "created_at": "2026-12-15T10:00:25Z",
			"model": "gemini-3-pro", "input_tokens": 15_000, "cache_read_tokens": 0, "output_tokens": 500,
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 10, "type": "PLANNER_RESPONSE", "created_at": "2026-12-15T10:00:30Z",
			"model": "gemini-3-pro", "input_tokens": 2_000, "cache_read_tokens": 18_000, "output_tokens": 500,
		}),
	}, "")
	mustWriteFile(t, parentPath, parentJSONL)

	pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
		ConversationID:    parentID,
		DataDir:           tmpData,
		AllowDemoFallback: false,
	})
	finops := analyzer.GetAccountFinops(analyzer.AccountOptions{
		DataDir:           tmpData,
		Window:            "all",
		AllowDemoFallback: false,
	})

	// 1. Subagent + Swarm discovery: both children rolled up, only 1 root session in portfolio!
	if pulse.Summary.SubagentCount != 2 {
		t.Fatalf("expected 2 subagents (invoke_subagent + swarm worker), got %d", pulse.Summary.SubagentCount)
	}
	if finops.RootSessionCount != 1 || finops.SubagentSessionCount != 2 {
		t.Fatalf("expected 1 root + 2 subagent sessions, got %d roots + %d subs", finops.RootSessionCount, finops.SubagentSessionCount)
	}

	// 2. CHECKPOINT with tokens included in parent turns (5 total parent turns: 4 PLANNER_RESPONSE + 1 CHECKPOINT)
	if len(pulse.Turns) != 5 {
		t.Fatalf("expected 5 parent turns (including billed CHECKPOINT), got %d", len(pulse.Turns))
	}
	if pulse.Turns[2].Anomaly == nil || *pulse.Turns[2].Anomaly != "checkpoint_summary" {
		t.Fatalf("expected turn #3 to have anomaly=checkpoint_summary, got %v", pulse.Turns[2].Anomaly)
	}

	// 3. Re-read after edit_file must NOT be counted as duplicate read!
	if pulse.WasteLedger.DuplicateReadCount != 0 {
		t.Fatalf("expected 0 duplicate reads after edit_file invalidated seen range, got %d", pulse.WasteLedger.DuplicateReadCount)
	}

	// 4. WarmCacheHitRate must exclude Turn 1 AND post-compaction Turn 4!
	// Parent warm turns: Turn 2 (5K new, 20K cache) + Turn 5 (2K new, 18K cache) = 38K / 45K = 84.44%
	if pulse.ParentSummary.WarmCacheHitRate == nil {
		t.Fatalf("expected non-nil parent WarmCacheHitRate")
	}
	wantWarm := pricing.Round2((38_000.0 / 45_000.0) * 100.0)
	if math.Abs(*pulse.ParentSummary.WarmCacheHitRate-wantWarm) > 0.05 {
		t.Fatalf("parent WarmCacheHitRate = %.2f%%, want %.2f%% (post-compaction cold turn must be excluded)", *pulse.ParentSummary.WarmCacheHitRate, wantWarm)
	}

	// 5. Exact USD math & zero-drift parity between /api/pulse and /api/overall!
	if math.Abs(pulse.Summary.ActualCostUSD-finops.ActiveWindow.ActualCostUSD) > 1e-6 {
		t.Fatalf("cost mismatch between pulse (%.6f) and overall (%.6f)", pulse.Summary.ActualCostUSD, finops.ActiveWindow.ActualCostUSD)
	}
	if pulse.Summary.TotalPromptTokens != finops.ActiveWindow.TotalPromptTokens {
		t.Fatalf("prompt tokens mismatch: pulse=%d overall=%d", pulse.Summary.TotalPromptTokens, finops.ActiveWindow.TotalPromptTokens)
	}
	if pulse.Summary.PricingConfidence != "exact" {
		t.Fatalf("expected exact pricing confidence across pro/flash-medium/neon-high, got %q", pulse.Summary.PricingConfidence)
	}
}

func TestNonSpawnConversationIDMentionsNeverCreateChildLinksOrCycles(t *testing.T) {
	tmpBrain := t.TempDir()
	tmpData := t.TempDir()
	t.Setenv("TRACER_BRAIN_DIRS", tmpBrain)
	t.Setenv("TRACER_DATA_DIR", tmpData)

	parentID := "aaaa1111-1111-1111-1111-111111111111"
	workerID := "bbbb2222-2222-2222-2222-222222222222"
	otherID := "cccc3333-3333-3333-3333-333333333333"

	parentPath := filepath.Join(tmpBrain, parentID, ".system_generated", "logs", "transcript_full.jsonl")
	workerPath := filepath.Join(tmpBrain, workerID, ".system_generated", "logs", "transcript_full.jsonl")
	otherPath := filepath.Join(tmpBrain, otherID, ".system_generated", "logs", "transcript_full.jsonl")

	// Parent legitimately spawns workerID via swarm{action:"add"}.
	parentJSONL := strings.Join([]string{
		makeTranscriptStep(map[string]any{
			"step_index": 0, "type": "USER_INPUT", "created_at": "2026-12-16T10:00:00Z",
			"content": fmt.Sprintf("Inspect session {\"conversation_id\": \"%s\"} without spawning it", otherID),
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": "2026-12-16T10:00:01Z",
			"model": "gemini-4-neon-high", "input_tokens": 10_000, "cache_read_tokens": 0, "output_tokens": 500,
			"tool_calls": []map[string]any{
				{"name": "swarm", "args": map[string]any{"action": "add", "name": "worker", "model": "gemini-3.8-flash-high"}},
				{"name": "run_command", "args": map[string]any{"CommandLine": "tracer status --json"}},
			},
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 2, "type": "GENERIC", "status": "DONE", "created_at": "2026-12-16T10:00:02Z",
			"content": fmt.Sprintf("{\"name\":\"worker\",\"conversation_id\":\"%s\"}", workerID),
		}),
		// run_command output mentions otherID — must NOT link otherID as a child!
		makeTranscriptStep(map[string]any{
			"step_index": 3, "type": "GENERIC", "status": "DONE", "created_at": "2026-12-16T10:00:03Z",
			"content": fmt.Sprintf("{\"conversationId\":\"%s\",\"conversation_id\":\"%s\"}", otherID, otherID),
		}),
	}, "")
	mustWriteFile(t, parentPath, parentJSONL)

	// Worker runs a command that mentions parentID — previously caused a 2-cycle (parent <-> worker) and double-counted allSessions!
	workerJSONL := strings.Join([]string{
		makeTranscriptStep(map[string]any{
			"step_index": 0, "type": "SYSTEM_MESSAGE", "created_at": "2026-12-16T10:00:02Z", "content": "Assigned task",
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": "2026-12-16T10:00:03Z",
			"model": "gemini-3.8-flash-high", "input_tokens": 20_000, "cache_read_tokens": 10_000, "output_tokens": 1_000,
			"tool_calls": []map[string]any{
				{"name": "run_command", "args": map[string]any{"CommandLine": "cat status.json"}},
			},
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 2, "type": "GENERIC", "status": "DONE", "created_at": "2026-12-16T10:00:04Z",
			"content": fmt.Sprintf("{\"conversation_id\":\"%s\"}", parentID),
		}),
	}, "")
	mustWriteFile(t, workerPath, workerJSONL)

	// Unrelated root session otherID.
	otherJSONL := strings.Join([]string{
		makeTranscriptStep(map[string]any{
			"step_index": 0, "type": "USER_INPUT", "created_at": "2026-12-16T10:01:00Z", "content": "Standalone root session",
		}),
		makeTranscriptStep(map[string]any{
			"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": "2026-12-16T10:01:01Z",
			"model": "gemini-3.8-flash-medium", "input_tokens": 5_000, "cache_read_tokens": 0, "output_tokens": 400,
		}),
	}, "")
	mustWriteFile(t, otherPath, otherJSONL)

	finops := analyzer.GetAccountFinops(analyzer.AccountOptions{
		DataDir:           tmpData,
		Window:            "all",
		AllowDemoFallback: false,
	})
	if finops.RootSessionCount != 2 || finops.SubagentSessionCount != 1 {
		t.Fatalf("expected 2 roots + 1 subagent (no cycle, no false child link), got %d roots + %d subs", finops.RootSessionCount, finops.SubagentSessionCount)
	}
	var sumSessions float64
	for _, s := range finops.AllSessions {
		sumSessions += s.ActualCostUSD
	}
	if math.Abs(pricing.RoundUSD(sumSessions)-finops.ActiveWindow.ActualCostUSD) > 1e-6 {
		t.Fatalf("sum(allSessions)=%.6f != activeWindow=%.6f (cycle or double-count detected)", sumSessions, finops.ActiveWindow.ActualCostUSD)
	}
}

func TestLocalOnlyExporterAndStrictRedaction(t *testing.T) {
	sensitive := strings.Join([]string{
		"Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.payload.sig",
		"API_KEY=super_secret_value_12345",
		"token " + "sk-" + "abcdef1234567890abcdef1234",
		"email alice.dev@example.com",
		"path /home/alice/projects/secret-app",
		"-----" + "BEGIN " + "RSA PRIVATE KEY" + "-----\nMIIEowIBAAKCAQEA\n-----" + "END " + "RSA PRIVATE KEY" + "-----",
	}, "\n")

	redacted := exporter.RedactSensitiveText(sensitive)
	for _, leaked := range []string{"eyJhbGci", "super_secret_value_12345", "sk-abcdef", "alice.dev@example.com", "/home/alice", "MIIEowIBAAKCAQEA"} {
		if strings.Contains(redacted, leaked) {
			t.Fatalf("redactor leaked %q in output:\n%s", leaked, redacted)
		}
	}

	tmpData := t.TempDir()
	opts := exporter.BatchOptions{Scope: "session", Demo: true, DataDir: tmpData}
	md := exporter.ExportMarkdown(opts)
	csvOut := exporter.ExportCSV(opts)
	jsonOut := exporter.ExportJSON(opts)

	if !strings.Contains(md, "Antigravity Tracer") || !strings.Contains(md, "local-only-sanitized") {
		t.Fatalf("unexpected markdown export:\n%s", md)
	}
	if !strings.Contains(csvOut, "conversation_id,generation,user_turn") {
		t.Fatalf("unexpected CSV header:\n%s", csvOut)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &parsed); err != nil {
		t.Fatalf("invalid JSON export: %v", err)
	}
	if parsed["privacyMode"] != "local-only-sanitized" || parsed["tool"] != "antigravity-tracer" {
		t.Fatalf("unexpected JSON export metadata: %+v", parsed)
	}
}

func TestHTTPServerRoutesSecurityPricingResetAndEmptyState(t *testing.T) {
	tmpBrain := t.TempDir()
	tmpData := t.TempDir()
	t.Setenv("TRACER_BRAIN_DIRS", tmpBrain)
	t.Setenv("TRACER_DATA_DIR", tmpData)

	// Reject non-loopback bind host.
	if _, err := server.Start(server.Options{Host: "0.0.0.0", Port: 0}); err == nil {
		t.Fatalf("expected server.Start to refuse non-loopback host 0.0.0.0")
	}

	var port int
	handler := server.NewHandler(tmpData, false, "", func() int { return port })
	ts := httptest.NewServer(handler)
	defer ts.Close()
	_, _ = fmt.Sscanf(ts.URL, "http://127.0.0.1:%d", &port)

	// SPA routes return 200 HTML.
	for _, route := range []string{"/", "/history", "/diagnostics", "/hud"} {
		resp, err := http.Get(ts.URL + route)
		if err != nil {
			t.Fatalf("GET %s: %v", route, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", route, resp.StatusCode)
		}
	}

	// Deleted enterprise routes must 404.
	for _, gone := range []string{"/admin", "/api/admin/overview", "/api/enterprise/config", "/api/enterprise/sync"} {
		resp, err := http.Get(ts.URL + gone)
		if err != nil {
			t.Fatalf("GET %s: %v", gone, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected removed route %s to 404, got %d", gone, resp.StatusCode)
		}
	}

	// Empty brain dir returns truthful mode: "empty", NOT fake demo.
	resp, err := http.Get(ts.URL + "/api/pulse")
	if err != nil {
		t.Fatalf("GET /api/pulse: %v", err)
	}
	var emptyPulse models.SessionPulse
	_ = json.NewDecoder(resp.Body).Decode(&emptyPulse)
	resp.Body.Close()
	if emptyPulse.Mode != "empty" {
		t.Fatalf("expected mode=empty on empty brain dir, got %q", emptyPulse.Mode)
	}

	// Cross-site request blocked.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/pulse", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	csResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("cross-site request: %v", err)
	}
	csResp.Body.Close()
	if csResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site request, got %d", csResp.StatusCode)
	}

	// POST /api/pricing and POST /api/pricing/reset work on localhost.
	saveReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/pricing", strings.NewReader(`{"tiers":{"pro":{"inputPer1M":2.5}}}`))
	saveReq.Header.Set("Content-Type", "application/json")
	saveResp, err := http.DefaultClient.Do(saveReq)
	if err != nil {
		t.Fatalf("POST /api/pricing: %v", err)
	}
	var savedCfg pricing.Config
	_ = json.NewDecoder(saveResp.Body).Decode(&savedCfg)
	saveResp.Body.Close()
	if saveResp.StatusCode != http.StatusOK || !savedCfg.HasOverrides || savedCfg.Tiers["pro"].InputPer1M != 2.5 {
		t.Fatalf("unexpected POST /api/pricing response: status=%d cfg=%+v", saveResp.StatusCode, savedCfg)
	}

	resetReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/pricing/reset", strings.NewReader(`{}`))
	resetReq.Header.Set("Content-Type", "application/json")
	resetResp, err := http.DefaultClient.Do(resetReq)
	if err != nil {
		t.Fatalf("POST /api/pricing/reset: %v", err)
	}
	var resetCfg pricing.Config
	_ = json.NewDecoder(resetResp.Body).Decode(&resetCfg)
	resetResp.Body.Close()
	if resetResp.StatusCode != http.StatusOK || resetCfg.HasOverrides || resetCfg.Tiers["pro"].InputPer1M != 1.25 {
		t.Fatalf("unexpected POST /api/pricing/reset response: status=%d cfg=%+v", resetResp.StatusCode, resetCfg)
	}

	// Sanitized local export endpoints.
	for _, format := range []string{"markdown", "csv", "json"} {
		expResp, err := http.Get(ts.URL + "/api/export?demo=1&scope=session&format=" + format)
		if err != nil {
			t.Fatalf("GET /api/export format=%s: %v", format, err)
		}
		body, _ := io.ReadAll(expResp.Body)
		expResp.Body.Close()
		if expResp.StatusCode != http.StatusOK || len(body) == 0 {
			t.Fatalf("GET /api/export format=%s status=%d len=%d", format, expResp.StatusCode, len(body))
		}
	}

	// Demo /api/audit returns synthetic demo data without reading host ~/.gemini.
	auditResp, err := http.Get(ts.URL + "/api/audit?demo=1")
	if err != nil {
		t.Fatalf("GET /api/audit?demo=1: %v", err)
	}
	var demoAudit models.ContextTaxAudit
	_ = json.NewDecoder(auditResp.Body).Decode(&demoAudit)
	auditResp.Body.Close()
	if auditResp.StatusCode != http.StatusOK || demoAudit.Workspace != "/workspace/order-router" || demoAudit.EstimatedTurn0Tokens <= 0 {
		t.Fatalf("unexpected demo audit response: status=%d audit=%+v", auditResp.StatusCode, demoAudit)
	}

	// Self-contained widget HTML must have zero external http/https CDN URLs.
	wResp, err := http.Get(ts.URL + "/api/widget?demo=1")
	if err != nil {
		t.Fatalf("GET /api/widget?demo=1: %v", err)
	}
	wBody, _ := io.ReadAll(wResp.Body)
	wResp.Body.Close()
	if wResp.StatusCode != http.StatusOK || strings.Contains(string(wBody), "http://") || strings.Contains(string(wBody), "https://") {
		t.Fatalf("widget HTML must be 100%% offline with zero external URLs (status=%d)", wResp.StatusCode)
	}
}

func TestSSELivePushAutoFollowAndConcurrencyRace(t *testing.T) {
	tmpBrain := t.TempDir()
	tmpData := t.TempDir()
	t.Setenv("TRACER_BRAIN_DIRS", tmpBrain)
	t.Setenv("TRACER_DATA_DIR", tmpData)

	conv1 := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	conv1Path := filepath.Join(tmpBrain, conv1, ".system_generated", "logs", "transcript_full.jsonl")
	mustWriteFile(t, conv1Path,
		makeTranscriptStep(map[string]any{"step_index": 0, "type": "USER_INPUT", "created_at": "2026-12-16T10:00:00Z", "content": "Initial task"})+
			makeTranscriptStep(map[string]any{"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": "2026-12-16T10:00:01Z", "model": "gemini-3-pro", "input_tokens": 10_000, "cache_read_tokens": 0, "output_tokens": 500}),
	)

	var port int
	handler := server.NewHandler(tmpData, false, "", func() int { return port })
	ts := httptest.NewServer(handler)
	defer ts.Close()
	_, _ = fmt.Sscanf(ts.URL, "http://127.0.0.1:%d", &port)

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/stream?autoFollow=1", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE connect: %v", err)
	}
	defer resp.Body.Close()

	type sseMsg struct {
		event string
		data  string
	}
	msgCh := make(chan sseMsg, 32)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		var curEvent string
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				curEvent = strings.TrimSpace(strings.TrimPrefix(line, "event: "))
			} else if strings.HasPrefix(line, "data: ") {
				msgCh <- sseMsg{event: curEvent, data: strings.TrimPrefix(line, "data: ")}
				curEvent = ""
			}
		}
	}()

	// Wait for initial pulse (1 generation).
	gotInitial := false
	for !gotInitial {
		select {
		case m := <-msgCh:
			if m.event == "pulse" {
				var p models.SessionPulse
				if err := json.Unmarshal([]byte(m.data), &p); err != nil {
					t.Fatalf("decode initial SSE pulse: %v", err)
				}
				if p.Summary.Generations == 1 && p.ServerTimeMs > 0 && p.Freshness != nil {
					gotInitial = true
				}
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for initial SSE pulse")
		}
	}

	// Append Turn 2 to transcript on disk and verify SSE pushes 2 generations within 3s.
	f, err := os.OpenFile(conv1Path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open append: %v", err)
	}
	_, _ = f.WriteString(makeTranscriptStep(map[string]any{
		"step_index": 2, "type": "PLANNER_RESPONSE", "created_at": "2026-12-16T10:00:05Z",
		"model": "gemini-3-pro", "input_tokens": 2_000, "cache_read_tokens": 10_000, "output_tokens": 400,
	}))
	_ = f.Close()

	gotTurn2 := false
	deadline := time.After(3500 * time.Millisecond)
	for !gotTurn2 {
		select {
		case m := <-msgCh:
			if m.event == "pulse" {
				var p models.SessionPulse
				if json.Unmarshal([]byte(m.data), &p) == nil && p.Summary.Generations == 2 {
					gotTurn2 = true
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for SSE live push after appending turn 2")
		}
	}

	// Concurrent reads across /api/pulse and /api/overall to verify zero data races under -race.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			r, err := http.Get(ts.URL + "/api/pulse?autoFollow=1")
			if err == nil {
				_, _ = io.Copy(io.Discard, r.Body)
				r.Body.Close()
			}
		}()
		go func() {
			defer wg.Done()
			r, err := http.Get(ts.URL + "/api/overall?window=all")
			if err == nil {
				_, _ = io.Copy(io.Discard, r.Body)
				r.Body.Close()
			}
		}()
	}
	wg.Wait()
}

func TestMCPStdioServerResourcesAndTools(t *testing.T) {
	tmpBrain := t.TempDir()
	tmpData := t.TempDir()
	t.Setenv("TRACER_BRAIN_DIRS", tmpBrain)
	t.Setenv("TRACER_DATA_DIR", tmpData)

	reqs := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"tracer://session/hud"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_session_pulse","arguments":{"demo":true}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"export_finops_report","arguments":{"format":"json","scope":"session"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := mcp.RunStdioServer(strings.NewReader(reqs), &out); err != nil {
		t.Fatalf("RunStdioServer: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 JSON-RPC responses, got %d:\n%s", len(lines), out.String())
	}
	if !strings.Contains(lines[0], `"antigravity-tracer"`) {
		t.Fatalf("expected antigravity-tracer in initialize response: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"tracer://session/hud"`) {
		t.Fatalf("expected tracer:// resource URI in resources/list: %s", lines[1])
	}
}

func TestGuardBudgetAndDoctorAuditAndWaterfall(t *testing.T) {
	tmpData := t.TempDir()
	maxUSD := 2.50
	cliffWarn := true
	saved, err := guard.SaveBudgetConfig(tmpData, guard.SaveBudgetPayload{
		MaxSessionUSD:    &maxUSD,
		CliffWarnEnabled: &cliffWarn,
	})
	if err != nil {
		t.Fatalf("SaveBudgetConfig: %v", err)
	}
	if !saved.Enabled || saved.MaxSessionUSD != 2.50 || !saved.CliffWarnEnabled {
		t.Fatalf("unexpected saved budget config: %+v", saved)
	}

	// Context Tax Doctor on temp workspace with AGENTS.md
	tmpWs := t.TempDir()
	mustWriteFile(t, filepath.Join(tmpWs, "AGENTS.md"), strings.Repeat("Rule line for local agent.\n", 40))
	audit := doctor.AuditContextTax(doctor.AuditOptions{
		Cwd:             tmpWs,
		HomeDir:         tmpWs,
		GeminiConfigDir: filepath.Join(tmpWs, ".gemini", "config"),
		AppDataDir:      filepath.Join(tmpWs, ".gemini", "antigravity"),
		DataDir:         tmpData,
	})
	if audit.EstimatedTurn0Tokens <= 0 || len(audit.Rules) == 0 {
		t.Fatalf("expected non-zero Turn-0 audit tokens for AGENTS.md, got %+v", audit)
	}

	// Waterfall conservation & fair compare on demo telemetry.
	demo := analyzer.GetDemoTelemetry(tmpData, nil)
	if demo.Governance.TotalOptimizationPotentialUSD > demo.Summary.ActualCostUSD+1e-6 {
		t.Fatalf("waterfall optimization potential (%.6f) exceeded actual cost (%.6f)",
			demo.Governance.TotalOptimizationPotentialUSD, demo.Summary.ActualCostUSD)
	}
	cmp := compare.CompareSessions(compare.Options{Demo: true, DataDir: tmpData})
	if cmp.SessionA.Generations == 0 || cmp.Target.Generations == 0 {
		t.Fatalf("expected non-empty demo comparison: %+v", cmp)
	}
}

func TestEventCompactionAndWebUIGlossaryInvariants(t *testing.T) {
	lines := make([]string, 0, 50)
	for i := 0; i < 50; i++ {
		lines = append(lines, fmt.Sprintf(`{"ts":"2026-12-16T10:00:%02dZ","conversationId":"c-%d","cwd":"/repo/app"}`, i%60, i%5))
	}
	compacted := meta.CompactEventLines(lines, 512)
	if len(compacted) == 0 || len(compacted) > 512 {
		t.Fatalf("CompactEventLines returned %d bytes, want (0, 512]", len(compacted))
	}

	// Verify embedded UI invariants (aligned with @ui-designer contract in #6).
	html := string(ui.IndexHTML)
	css := string(ui.StylesCSS)
	js := string(ui.AppJS)

	for _, needle := range []string{`id="metric-tooltip"`, `id="tips-toggle-btn"`, `data-tip=`} {
		if !strings.Contains(html, needle) {
			t.Errorf("ui/index.html missing required element %q", needle)
		}
	}
	for _, needle := range []string{`.metric-tooltip`, `body:not(.tips-disabled)`, `:root[data-theme="light"]`, `--surface-card:`, `--ink-primary:`} {
		if !strings.Contains(css, needle) {
			t.Errorf("ui/styles.css missing required rule %q", needle)
		}
	}
	for _, needle := range []string{`const METRIC_GLOSSARY = {`, `theme-change`, `data-theme`, `window.fetch.call(window`} {
		if !strings.Contains(js, needle) {
			t.Errorf("ui/app.js missing required token %q", needle)
		}
	}

	// Check every data-tip key referenced in HTML/JS exists in METRIC_GLOSSARY.
	startIdx := strings.Index(js, "const METRIC_GLOSSARY = {")
	endIdx := strings.Index(js, "const tipEl = document.getElementById('metric-tooltip');")
	if startIdx < 0 || endIdx <= startIdx {
		t.Fatalf("could not locate METRIC_GLOSSARY block in ui/app.js")
	}
	glossaryBlock := js[startIdx:endIdx]
	keyRe := regexp.MustCompile(`(?m)^\s*([a-zA-Z0-9_]+)\s*:\s*\{`)
	defined := make(map[string]bool)
	for _, m := range keyRe.FindAllStringSubmatch(glossaryBlock, -1) {
		defined[m[1]] = true
	}
	if len(defined) < 25 {
		t.Errorf("expected at least 25 METRIC_GLOSSARY entries, got %d", len(defined))
	}
	tipAttrRe := regexp.MustCompile(`data-tip="([a-zA-Z0-9_]+)"`)
	for _, src := range []string{html, js} {
		for _, m := range tipAttrRe.FindAllStringSubmatch(src, -1) {
			if !defined[m[1]] {
				t.Errorf("data-tip=%q is not defined in METRIC_GLOSSARY", m[1])
			}
		}
	}
}

func TestInsightsRubricAllowsCleanLocalNarrative(t *testing.T) {
	demo := analyzer.GetDemoTelemetry(t.TempDir(), nil)
	narrative := fmt.Sprintf(
		"Session spend is $%.4f with %.1f%% warm cache hit rate. Route read-only exploration subagents to Flash via `.agents/agents/explorer.md` while keeping Pro for code-writing and architecture. Verify WarmCacheHitPct >= 80%% via `tracer status`.",
		demo.Summary.ActualCostUSD,
		*demo.Summary.WarmCacheHitRate,
	)
	verdict := insights.ValidateRecommendationNarrative(narrative, demo.Governance)
	if !verdict.Passed {
		t.Fatalf("expected clean local narrative to pass rubric: %+v", verdict)
	}
}

func TestAccuracyToolErrorsReconciliationAndDemoSubagentInspection(t *testing.T) {
	// 1. Non-zero shell exit code + ERROR_MESSAGE step + tiny duplicate read filter
	raw := strings.Join([]string{
		`{"step_index":0,"type":"USER_INPUT","content":"Run tests","created_at":"2026-12-16T10:00:00Z"}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","model":"gemini-4-neon-high","input_tokens":10000,"cache_read_tokens":0,"output_tokens":200,"created_at":"2026-12-16T10:00:02Z","tool_calls":[{"name":"run_command","args":{"CommandLine":"go test ./..."}},{"name":"read_file","args":{"Path":"/tmp/a.go"}},{"name":"read_file","args":{"Path":"/tmp/a.go"}}]}`,
		`{"step_index":2,"type":"GENERIC","status":"DONE","content":"Command exited with code 1.\nFAIL pkg","created_at":"2026-12-16T10:00:03Z"}`,
		`{"step_index":3,"type":"GENERIC","status":"DONE","content":"short err","created_at":"2026-12-16T10:00:04Z"}`,
		`{"step_index":4,"type":"GENERIC","status":"DONE","content":"short err","created_at":"2026-12-16T10:00:05Z"}`,
		`{"step_index":5,"type":"ERROR_MESSAGE","content":"Provider rate limit retry","created_at":"2026-12-16T10:00:06Z"}`,
	}, "\n")
	p := analyzer.AnalyzeTranscriptText(raw, analyzer.AnalyzeOptions{ConversationID: "err-test", DataDir: t.TempDir()})
	if p.Summary.ToolErrorCount != 2 {
		t.Fatalf("expected 2 errors (1 non-zero shell exit + 1 ERROR_MESSAGE), got %d", p.Summary.ToolErrorCount)
	}
	if p.WasteLedger.DuplicateReadCount != 0 {
		t.Fatalf("expected tiny <256B repeated read to be filtered, got %d", p.WasteLedger.DuplicateReadCount)
	}
	if !p.ContextAttribution.IsEstimated {
		t.Fatalf("expected ContextAttribution.IsEstimated == true")
	}
	if len(p.ModelBreakdown) != 1 || p.ModelBreakdown[0].PromptTokens != 10000 {
		t.Fatalf("unexpected ModelBreakdown: %+v", p.ModelBreakdown)
	}

	// 2. Demo reconciliation + clickable subagent inspection
	tmpData := t.TempDir()
	demo := analyzer.GetSessionPulse(analyzer.PulseOptions{Demo: true, DataDir: tmpData})
	if math.Abs((demo.Summary.ParentCostUSD+demo.Summary.SubagentCostUSD)-demo.Summary.ActualCostUSD) > 0.000002 {
		t.Fatalf("demo Parent+Subagent cost mismatch: %.6f + %.6f != %.6f", demo.Summary.ParentCostUSD, demo.Summary.SubagentCostUSD, demo.Summary.ActualCostUSD)
	}
	if len(demo.Subagents) == 0 || demo.Subagents[0].CostSharePct <= 0 || demo.Subagents[0].PeakContextTokens <= 0 {
		t.Fatalf("expected enriched demo subagent reconciliation metrics, got %+v", demo.Subagents)
	}
	sub := analyzer.GetSessionPulse(analyzer.PulseOptions{Demo: true, ConversationID: "demo-sub-synthesizer", DataDir: tmpData})
	if !sub.IsSubagentSession || len(sub.Turns) != 3 || sub.ParentConversationID == nil || *sub.ParentConversationID != "demo-local-session" {
		t.Fatalf("expected clickable demo subagent turn ledger, got isSub=%v turns=%d parent=%v", sub.IsSubagentSession, len(sub.Turns), sub.ParentConversationID)
	}
}

func TestViewFileAbsolutePathSkillAndDuplicateDetection(t *testing.T) {
	bigBody := strings.Repeat("skill guidance line with useful detail\n", 15)
	raw := strings.Join([]string{
		`{"step_index":0,"type":"USER_INPUT","content":"/compact then /swarm","created_at":"2026-12-16T10:00:00Z"}`,
		`{"step_index":1,"type":"USER_INPUT","content":"/swarm again","created_at":"2026-12-16T10:00:01Z"}`,
		fmt.Sprintf(`{"step_index":2,"type":"PLANNER_RESPONSE","model":"gemini-3-pro","input_tokens":12000,"cache_read_tokens":0,"output_tokens":300,"created_at":"2026-12-16T10:00:02Z","tool_calls":[{"name":"view_file","args":{"AbsolutePath":"/workspace/.gemini/config/skills/impeccable/SKILL.md","StartLine":"1","EndLine":"100"}},{"name":"view_file","args":{"AbsolutePath":"/workspace/.gemini/config/skills/impeccable/SKILL.md","StartLine":"1","EndLine":"100"}},{"name":"view_file","args":{"AbsolutePath":"/workspace/.gemini/config/skills/impeccable/references/layout.md"}}]}`,),
		fmt.Sprintf(`{"step_index":3,"type":"GENERIC","status":"DONE","content":%q,"created_at":"2026-12-16T10:00:03Z"}`, bigBody),
		fmt.Sprintf(`{"step_index":4,"type":"GENERIC","status":"DONE","content":%q,"created_at":"2026-12-16T10:00:04Z"}`, bigBody),
		fmt.Sprintf(`{"step_index":5,"type":"GENERIC","status":"DONE","content":%q,"created_at":"2026-12-16T10:00:05Z"}`, bigBody),
	}, "\n")

	p := analyzer.AnalyzeTranscriptText(raw, analyzer.AnalyzeOptions{ConversationID: "view-file-test", DataDir: t.TempDir()})
	if len(p.SkillInsights.Skills) != 1 {
		t.Fatalf("expected 1 skill triggered via view_file AbsolutePath, got %+v", p.SkillInsights.Skills)
	}
	sk := p.SkillInsights.Skills[0]
	if sk.SkillName != "impeccable" || sk.ReadCount != 3 || sk.EntryReads != 2 || sk.ReferenceReads != 1 {
		t.Fatalf("unexpected skill stats: %+v", sk)
	}
	if p.WasteLedger.DuplicateReadCount != 1 {
		t.Fatalf("expected 1 duplicate read for repeated view_file AbsolutePath, got %d", p.WasteLedger.DuplicateReadCount)
	}
	if len(p.SkillInsights.SlashWorkflows) != 2 || p.SkillInsights.SlashWorkflows[0].Name != "/swarm" || p.SkillInsights.SlashWorkflows[0].Count != 2 {
		t.Fatalf("expected sorted slashWorkflows with /swarm first, got %+v", p.SkillInsights.SlashWorkflows)
	}
	for _, c := range p.ContextAttribution.TopConsumers {
		if strings.HasPrefix(c.Label, "run_command:") {
			t.Fatalf("view_file consumer should not be mislabeled as run_command: %+v", c)
		}
	}
}

func TestContextCleaningBloatGuardAndColdCacheCompactCoach(t *testing.T) {
	tmpData := t.TempDir()
	tmpWs := t.TempDir()
	t.Setenv("TRACER_DATA_DIR", tmpData)

	// 1. Verify passive defaults & /api/budget persistence + reset.
	defCfg := guard.LoadBudgetConfig(tmpData)
	if defCfg.BloatGuardEnabled || defCfg.LargeFileWarnKB != guard.DefaultLargeFileWarnKB {
		t.Fatalf("expected passive default BloatGuardEnabled=false LargeFileWarnKB=%d, got %+v", guard.DefaultLargeFileWarnKB, defCfg)
	}

	var port int
	handler := server.NewHandler(tmpData, false, "", func() int { return port })
	ts := httptest.NewServer(handler)
	defer ts.Close()
	_, _ = fmt.Sscanf(ts.URL, "http://127.0.0.1:%d", &port)

	saveReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/budget", strings.NewReader(`{"bloatGuardEnabled":true,"largeFileWarnKb":60,"cliffWarnEnabled":true}`))
	saveReq.Header.Set("Content-Type", "application/json")
	saveResp, err := http.DefaultClient.Do(saveReq)
	if err != nil {
		t.Fatalf("POST /api/budget: %v", err)
	}
	var postBody struct {
		Config models.BudgetConfig `json:"config"`
	}
	_ = json.NewDecoder(saveResp.Body).Decode(&postBody)
	saveResp.Body.Close()
	if saveResp.StatusCode != http.StatusOK || !postBody.Config.BloatGuardEnabled || postBody.Config.LargeFileWarnKB != 60 || !postBody.Config.CliffWarnEnabled {
		t.Fatalf("unexpected POST /api/budget response: status=%d cfg=%+v", saveResp.StatusCode, postBody.Config)
	}

	resetReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/budget", strings.NewReader(`{"reset":true}`))
	resetReq.Header.Set("Content-Type", "application/json")
	resetResp, err := http.DefaultClient.Do(resetReq)
	if err != nil {
		t.Fatalf("POST /api/budget reset: %v", err)
	}
	var resetBody struct {
		Config models.BudgetConfig `json:"config"`
	}
	_ = json.NewDecoder(resetResp.Body).Decode(&resetBody)
	resetResp.Body.Close()
	if resetResp.StatusCode != http.StatusOK || resetBody.Config.BloatGuardEnabled || resetBody.Config.LargeFileWarnKB != 40 {
		t.Fatalf("unexpected reset /api/budget response: status=%d cfg=%+v", resetResp.StatusCode, resetBody.Config)
	}

	// Prepare test files in tmpWs.
	largePath := filepath.Join(tmpWs, "big_dump.log")
	mustWriteFile(t, largePath, strings.Repeat("x", 50*1024))
	smallPath := filepath.Join(tmpWs, "small.go")
	mustWriteFile(t, smallPath, "package small\n")
	lockPath := filepath.Join(tmpWs, "package-lock.json")
	mustWriteFile(t, lockPath, `{"lockfileVersion":3}`)
	minJSPath := filepath.Join(tmpWs, "vendor.min.js")
	mustWriteFile(t, minJSPath, "var a=1;")

	runHook := func(event string, hookPayload map[string]any) map[string]any {
		t.Helper()
		b, err := json.Marshal(hookPayload)
		if err != nil {
			t.Fatalf("marshal hook payload: %v", err)
		}
		var out bytes.Buffer
		code := guard.RunHookCLI([]string{event}, bytes.NewReader(b), &out, nil)
		if code != 0 {
			t.Fatalf("RunHookCLI(%s) exited %d", event, code)
		}
		var parsed map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &parsed); err != nil {
			t.Fatalf("unmarshal hook stdout %q: %v", out.String(), err)
		}
		return parsed
	}

	// 2. BloatGuardEnabled OFF -> allows unbounded large file.
	res := runHook("PreToolUse", map[string]any{
		"cwd": tmpWs,
		"toolCall": map[string]any{
			"name": "read_file",
			"args": map[string]any{"Path": largePath},
		},
	})
	if res["decision"] != "allow" {
		t.Fatalf("expected decision=allow when BloatGuardEnabled=false, got %+v", res)
	}

	// 3. Enable BloatGuardEnabled=true (40 KB default).
	bloatOn := true
	if _, err := guard.SaveBudgetConfig(tmpData, guard.SaveBudgetPayload{BloatGuardEnabled: &bloatOn}); err != nil {
		t.Fatalf("SaveBudgetConfig enable bloat guard: %v", err)
	}

	// 3a. Unbounded large file via read_file -> ask with basename only (no directory leak).
	res = runHook("PreToolUse", map[string]any{
		"cwd": tmpWs,
		"toolCall": map[string]any{
			"name": "read_file",
			"args": map[string]any{"Path": largePath},
		},
	})
	reason, _ := res["reason"].(string)
	if res["decision"] != "ask" || !strings.Contains(reason, "big_dump.log") || !strings.Contains(reason, "50.0 KB") || !strings.Contains(reason, "tokens") {
		t.Fatalf("expected decision=ask with basename/size/tokens, got %+v", res)
	}
	if strings.Contains(reason, tmpWs) || strings.Contains(reason, filepath.Dir(largePath)) || strings.Contains(reason, "/home/") {
		t.Fatalf("reason leaked directory path: %q", reason)
	}

	// 3b. Unbounded relative path resolved against cwd via view_file AbsolutePath/Path -> ask.
	res = runHook("PreToolUse", map[string]any{
		"cwd": tmpWs,
		"toolCall": map[string]any{
			"name": "view_file",
			"args": map[string]any{"AbsolutePath": "big_dump.log"},
		},
	})
	if res["decision"] != "ask" {
		t.Fatalf("expected view_file relative large file resolved against cwd to ask, got %+v", res)
	}

	// 3c. Known massive generated files (package-lock.json, *.min.js) -> ask even if small.
	for _, genPath := range []string{lockPath, minJSPath} {
		res = runHook("PreToolUse", map[string]any{
			"cwd": tmpWs,
			"toolCall": map[string]any{
				"name": "read_file",
				"args": map[string]any{"Path": genPath},
			},
		})
		rStr, _ := res["reason"].(string)
		if res["decision"] != "ask" || !strings.Contains(rStr, filepath.Base(genPath)) || strings.Contains(rStr, tmpWs) {
			t.Fatalf("expected generated file %s to ask with basename only, got %+v", filepath.Base(genPath), res)
		}
	}

	// 3d. Bounded read with StartLine/EndLine -> allow cleanly.
	res = runHook("PreToolUse", map[string]any{
		"cwd": tmpWs,
		"toolCall": map[string]any{
			"name": "read_file",
			"args": map[string]any{"Path": largePath, "StartLine": 1, "EndLine": 80},
		},
	})
	if res["decision"] != "allow" {
		t.Fatalf("expected bounded StartLine/EndLine read to allow, got %+v", res)
	}

	res = runHook("PreToolUse", map[string]any{
		"cwd": tmpWs,
		"toolCall": map[string]any{
			"name": "view_file",
			"args": map[string]any{"AbsolutePath": largePath, "StartLine": "10"},
		},
	})
	if res["decision"] != "allow" {
		t.Fatalf("expected bounded StartLine read to allow, got %+v", res)
	}

	// 3e. Small normal file without bounds -> allow cleanly.
	res = runHook("PreToolUse", map[string]any{
		"cwd": tmpWs,
		"toolCall": map[string]any{
			"name": "read_file",
			"args": map[string]any{"Path": smallPath},
		},
	})
	if res["decision"] != "allow" {
		t.Fatalf("expected small normal file to allow, got %+v", res)
	}

	// 4. Opportunistic Cold-Cache /compact Coach on PreInvocation.
	cliffOn := true
	cliffTok := int64(170_000)
	if _, err := guard.SaveBudgetConfig(tmpData, guard.SaveBudgetPayload{
		CliffWarnEnabled: &cliffOn,
		CliffWarnTokens:  &cliffTok,
	}); err != nil {
		t.Fatalf("SaveBudgetConfig enable cliff warn: %v", err)
	}

	convID := "cold-cache-coach-session"
	wmPath := filepath.Join(tmpData, "watermarks", convID+".json")
	writeWM := func(wm models.SessionWatermark) {
		t.Helper()
		b, err := json.Marshal(wm)
		if err != nil {
			t.Fatalf("marshal watermark: %v", err)
		}
		mustWriteFile(t, wmPath, string(b))
	}

	// 4a. Warm cache (idle 1m < 5m, 135K context) -> silent `{}`.
	writeWM(models.SessionWatermark{
		ConversationID:          convID,
		ActiveModel:             "gemini-4-neon-high",
		Compactions:             0,
		LatestContextTokens:     135_000,
		LastCliffWarnCompaction: -1,
		UpdatedAtMs:             time.Now().UTC().Add(-1 * time.Minute).UnixMilli(),
	})
	res = runHook("PreInvocation", map[string]any{"conversationId": convID})
	if _, hasSteps := res["injectSteps"]; hasSteps {
		t.Fatalf("expected no PreInvocation hint while cache is warm (<5m idle), got %+v", res)
	}

	// 4b. Cold cache (idle 6m >= 5m, 135K context < 170K) -> emits ephemeral cleaning hint once.
	writeWM(models.SessionWatermark{
		ConversationID:          convID,
		ActiveModel:             "gemini-4-neon-high",
		Compactions:             0,
		LatestContextTokens:     135_000,
		LastCliffWarnCompaction: -1,
		UpdatedAtMs:             time.Now().UTC().Add(-6 * time.Minute).UnixMilli(),
	})
	res = runHook("PreInvocation", map[string]any{"conversationId": convID})
	steps, ok := res["injectSteps"].([]any)
	if !ok || len(steps) != 1 {
		t.Fatalf("expected 1 injectStep for cold-cache /compact coach, got %+v", res)
	}
	stepMap, _ := steps[0].(map[string]any)
	msg, _ := stepMap["ephemeralMessage"].(string)
	if !strings.Contains(msg, "135K tokens") || !strings.Contains(msg, "zero extra cache-miss penalty") {
		t.Fatalf("unexpected cold-cache cleaning hint message: %q", msg)
	}

	// 4c. Second PreInvocation in same compaction epoch -> silent `{}` (once per compaction epoch).
	res = runHook("PreInvocation", map[string]any{"conversationId": convID})
	if _, hasSteps := res["injectSteps"]; hasSteps {
		t.Fatalf("expected cold-cache coach to fire at most once per compaction epoch, got %+v", res)
	}

	// 4d. Existing >= CliffWarnTokens warning on Pro model still intact in next epoch.
	writeWM(models.SessionWatermark{
		ConversationID:          convID,
		ActiveModel:             "gemini-3-pro",
		Compactions:             1,
		LatestContextTokens:     175_000,
		LastCliffWarnCompaction: 0,
		UpdatedAtMs:             time.Now().UTC().Add(-10 * time.Second).UnixMilli(),
	})
	res = runHook("PreInvocation", map[string]any{"conversationId": convID})
	steps, ok = res["injectSteps"].([]any)
	if !ok || len(steps) != 1 {
		t.Fatalf("expected existing >=CliffWarnTokens warning to remain intact, got %+v", res)
	}
	stepMap, _ = steps[0].(map[string]any)
	msg, _ = stepMap["ephemeralMessage"].(string)
	if !strings.Contains(msg, "175.0K / 200K") {
		t.Fatalf("unexpected cliff warning message: %q", msg)
	}
}

func TestRecommendationValidityInvariants(t *testing.T) {
	pCfg := pricing.LoadConfig(t.TempDir())

	// 1. Control-surface allowlist & rubric brand/flag accuracy (zero stale pulse leaks).
	for _, surf := range insights.AllowedControlSurfacesAllowlist {
		if strings.Contains(strings.ToLower(surf), "pulse") {
			t.Fatalf("stale pulse control surface leaked in allowlist: %q", surf)
		}
	}
	for _, slash := range []string{"/tracer", "/tracer-analyze", "/tracer-pricing", "/compact"} {
		if !insights.IsAllowedSlashCommand(slash) {
			t.Fatalf("expected Tracer slash command %q to be allowed", slash)
		}
	}
	for _, disallowed := range []string{"/pulse-doctor", "/pulse-pr", "/tracer-doctor", "/tracer-pr"} {
		if insights.IsAllowedSlashCommand(disallowed) {
			t.Fatalf("nonexistent slash command %q must not be allowed in Tracer", disallowed)
		}
	}
	for _, flag := range []string{"--enable-bloat-guard", "--disable-bloat-guard", "--large-file-kb", "--tier", "--input", "--cache", "--output", "--currency", "--from-file"} {
		if !insights.IsAllowedCLIFlag(flag) {
			t.Fatalf("real Tracer CLI flag %q must be allowed in rubric", flag)
		}
	}

	// 2. Full 4-stage waterfall check: math non-overlap, zero stale pulse strings, Gemini 4.0 & 5m TTL accuracy.
	warm55 := 55.0
	ttlCause := "ttl_expiry"
	allStagesGov := insights.BuildGovernanceReport(insights.GovernanceInput{
		Scope: "session",
		Summary: models.Summary{
			Generations:         5,
			ActualCostUSD:       1.50,
			SubagentCostUSD:     0.65,
			PeakContextTokens:   230_000,
			WarmCacheHitRate:    &warm55,
			OverallCacheHitRate: 52.0,
			ToolCallCount:       20,
			ToolErrorCount:      3,
			PricingConfidence:   "exact",
		},
		CacheInsights: models.CacheInsights{
			WarmCacheHitRate:                &warm55,
			ColdMissCount:                   2,
			ColdMissByCause:                 map[string]int{"ttl_expiry": 2},
			LongContextGenerations:          1,
			SurchargeLongContextGenerations: 1,
			SurchargeExtraCostUSD:           0.22,
		},
		SkillInsights: models.SkillInsights{
			Skills: []models.SkillUsage{
				{SkillName: "heavy-skill", IsBloated: true, EntryBytes: 18_000, CarryCostUSD: 0.05},
			},
		},
		ToolInsights: models.ToolInsights{
			ErrorRatePct:            15.0,
			TruncatedCount:          2,
			TruncatedExcessCarryUSD: 0.04,
		},
		WasteLedger: models.WasteLedger{
			DuplicateReadCount:   3,
			DuplicateReadCostUSD: 0.03,
			ColdMissCount:        2,
			ColdMissExtraCostUSD: 0.18,
		},
		Turns: []models.Turn{
			{GenerationIndex: 1, ModelName: "gemini-3-pro", ModelTier: "gemini-3-pro", PricingConfidence: "exact", IsLongContext: true, HasLongContextSurcharge: true, InputTokens: 30_000, CacheReadTokens: 200_000, OutputTokens: 1_500, PromptTokens: 230_000, ActualCostUSD: 0.40},
			{GenerationIndex: 2, ModelName: "gemini-4-neon-high", ModelTier: "gemini-4-neon", PricingConfidence: "exact", IsReadOnlyExploration: true, InputTokens: 10_000, CacheReadTokens: 80_000, OutputTokens: 1_000, PromptTokens: 90_000, ActualCostUSD: 0.12},
			{GenerationIndex: 3, ModelName: "gemini-4-neon-high", ModelTier: "gemini-4-neon", PricingConfidence: "exact", Anomaly: &ttlCause, InputTokens: 80_000, CacheReadTokens: 10_000, OutputTokens: 1_000, PromptTokens: 90_000, ActualCostUSD: 0.28},
		},
		SubagentNodes: []models.SubagentNode{
			{ConversationID: "sub-1", ActiveModel: "gemini-4-neon-high", PricingConfidence: "exact", IsReadOnly: true, OwnCostUSD: 0.65, OwnReadOnlyFlashPotentialUSD: 0.42},
		},
		SubagentCount: 1,
		PricingConfig: &pCfg,
	})

	sumSavings := 0.0
	var sawCliff, sawTTL, sawRouting bool
	for _, r := range allStagesGov.Recommendations {
		if math.IsNaN(r.EstimatedSavingsUSD) || r.EstimatedSavingsUSD < 0 {
			t.Fatalf("invalid negative/NaN savings on %s: %v", r.ID, r.EstimatedSavingsUSD)
		}
		if r.Kind == "reliability" && r.EstimatedSavingsUSD != 0 {
			t.Fatalf("reliability rec %s must have $0 savings, got %v", r.ID, r.EstimatedSavingsUSD)
		}
		if r.Kind == "cost_savings" {
			sumSavings += r.EstimatedSavingsUSD
		}
		texts := []string{r.Title, r.Finding, r.CorporateAction}
		if r.Evidence != nil {
			texts = append(texts, r.Evidence.VerificationCheck, r.Evidence.QualityBoundary)
			texts = append(texts, r.Evidence.AllowedControlSurfaces...)
		}
		for _, txt := range texts {
			low := strings.ToLower(txt)
			for _, bad := range []string{"pulse status", "pulse compare", "/pulse-", "pulse://"} {
				if strings.Contains(low, bad) {
					t.Fatalf("stale pulse reference %q leaked in rec %s: %q", bad, r.ID, txt)
				}
			}
		}
		if r.ID == "gov-context-cliff" {
			sawCliff = true
			if strings.Contains(r.Finding, "Pro/Balanced") || strings.Contains(r.CorporateAction, "Pro and Balanced") {
				t.Fatalf("gov-context-cliff must not claim Balanced pays >200K surcharge: %q | %q", r.Finding, r.CorporateAction)
			}
		}
		if r.ID == "gov-prefix-cache" {
			sawTTL = true
			if strings.Contains(r.CorporateAction, ">30m idle") || !strings.Contains(r.CorporateAction, ">5m idle") {
				t.Fatalf("gov-prefix-cache TTL advice must say >5m idle, got: %q", r.CorporateAction)
			}
		}
		if r.ID == "gov-model-routing" {
			sawRouting = true
		}
	}
	if !sawCliff || !sawTTL || !sawRouting {
		t.Fatalf("expected cliff=%v ttl=%v routing=%v recommendations to fire", sawCliff, sawTTL, sawRouting)
	}
	if math.Abs(pricing.RoundUSD(sumSavings)-allStagesGov.TotalOptimizationPotentialUSD) > 1e-5 {
		t.Fatalf("waterfall sum %.6f != TotalOptimizationPotentialUSD %.6f", sumSavings, allStagesGov.TotalOptimizationPotentialUSD)
	}
	if allStagesGov.TotalOptimizationPotentialUSD > 1.50+1e-6 {
		t.Fatalf("TotalOptimizationPotentialUSD %.6f exceeded actualCostUsd 1.50", allStagesGov.TotalOptimizationPotentialUSD)
	}

	// 3. Gemini 4 flat-to-1M: Rollup index captures ReadOnlyBuckets & emits gov-model-routing,
	//    and CompareSessions never claims "2x rate cliff" on flat Gemini 4 >200K turns.
	tmpAppData := t.TempDir()
	tmpData := t.TempDir()
	convID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	convDir := filepath.Join(tmpAppData, "brain", convID, ".system_generated", "logs")
	ts1 := time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339Nano)
	ts2 := time.Now().UTC().Add(-1 * time.Minute).Format(time.RFC3339Nano)
	transcript := makeTranscriptStep(map[string]any{
		"step_index": 0, "type": "USER_INPUT", "created_at": ts1, "content": "Audit router",
	}) + makeTranscriptStep(map[string]any{
		"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": ts2,
		"model": "gemini-4-neon-high", "input_tokens": 240_000, "cache_read_tokens": 10_000, "output_tokens": 1_200,
		"tool_calls": []map[string]any{
			{"name": "read_file", "args": map[string]any{"Path": "/repo/main.go"}},
		},
	})
	mustWriteFile(t, filepath.Join(convDir, "transcript_full.jsonl"), transcript)
	brainDir := filepath.Join(tmpAppData, "brain")
	t.Setenv("TRACER_BRAIN_DIRS", brainDir)

	overall := analyzer.GetAccountFinops(analyzer.AccountOptions{Window: "all", DataDir: tmpData, BrainDirs: []string{brainDir}})
	var sawOverallRouting, sawOverallCliff bool
	for _, r := range overall.Governance.Recommendations {
		if r.ID == "gov-model-routing" && r.EstimatedSavingsUSD > 0 {
			sawOverallRouting = true
		}
		if r.ID == "gov-context-cliff" {
			sawOverallCliff = true
		}
	}
	if !sawOverallRouting {
		t.Fatalf("expected rollup /api/overall to emit gov-model-routing for Gemini 4 Neon read-only turn, got %+v", overall.Governance.Recommendations)
	}
	if sawOverallCliff {
		t.Fatalf("flat-priced Gemini 4 Neon >200K turn must NOT emit gov-context-cliff")
	}

	// Compare two sessions: Session A on Gemini 4 Neon >200K vs Session B on small context.
	convB := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	convBDir := filepath.Join(tmpAppData, "brain", convB, ".system_generated", "logs")
	transcriptB := makeTranscriptStep(map[string]any{
		"step_index": 0, "type": "USER_INPUT", "created_at": ts1, "content": "Quick check",
	}) + makeTranscriptStep(map[string]any{
		"step_index": 1, "type": "PLANNER_RESPONSE", "created_at": ts2,
		"model": "gemini-4-neon-high", "input_tokens": 12_000, "cache_read_tokens": 40_000, "output_tokens": 500,
	})
	mustWriteFile(t, filepath.Join(convBDir, "transcript_full.jsonl"), transcriptB)

	cmp := compare.CompareSessions(compare.Options{SessionAID: convID, Baseline: convB, DataDir: tmpData})
	if cmp.SessionA.SurchargeCliffPct != 0 {
		t.Fatalf("expected SurchargeCliffPct=0 for flat-priced Gemini 4 Neon, got %v", cmp.SessionA.SurchargeCliffPct)
	}
	if strings.Contains(strings.ToLower(cmp.Verdict.Detail), "2x rate cliff") || strings.Contains(strings.ToLower(cmp.Verdict.Detail), "surcharge cliff") {
		t.Fatalf("compare verdict falsely claimed surcharge/2x cliff on flat Gemini 4: %q", cmp.Verdict.Detail)
	}

	// 4. Doctor MCP lazy vs eager Turn-0 accounting, disabled-plugin filtering, and capped on-demand skill penalties.
	homeDir := t.TempDir()
	wsDir := filepath.Join(homeDir, "ws")
	cfgDir := filepath.Join(homeDir, ".gemini", "config")
	docAppData := filepath.Join(homeDir, ".gemini", "antigravity")
	mustWriteFile(t, filepath.Join(wsDir, "AGENTS.md"), strings.Repeat("Rule line.\n", 20))
	mustWriteFile(t, filepath.Join(cfgDir, "config.json"), `{"plugins":{"lazy-plug":{"enabled":true},"eager-plug":{"enabled":true},"off-plug":{"enabled":false}}}`)

	// Enabled lazy plugin with 40 lazy tools (~60KB on disk, 0 eager)
	mustWriteFile(t, filepath.Join(cfgDir, "plugins", "lazy-plug", "plugin.json"), `{"name":"lazy-plug","version":"1.0.0"}`)
	mustWriteFile(t, filepath.Join(cfgDir, "plugins", "lazy-plug", "mcp_config.json"), `{"mcpServers":{"lazy":{"url":"https://example.invalid/mcp"}}}`)
	for i := 1; i <= 40; i++ {
		mustWriteFile(t, filepath.Join(docAppData, "mcp", "lazy-plug_lazy", fmt.Sprintf("tool_%02d.json", i)), fmt.Sprintf(`{"name":"tool_%02d","desc":%q}`, i, strings.Repeat("A", 1_500)))
	}
	// Enabled eager plugin with 1 large eager tool (6KB) and 1 lazy tool (2KB)
	mustWriteFile(t, filepath.Join(cfgDir, "plugins", "eager-plug", "plugin.json"), `{"name":"eager-plug","version":"1.0.0"}`)
	mustWriteFile(t, filepath.Join(cfgDir, "plugins", "eager-plug", "mcp_config.json"), `{"mcpServers":{"eager":{"url":"https://example.invalid/mcp","tools":{"big_tool":{"eager":true}}}}}`)
	mustWriteFile(t, filepath.Join(docAppData, "mcp", "eager-plug_eager", "big_tool.json"), fmt.Sprintf(`{"name":"big_tool","desc":%q}`, strings.Repeat("B", 6_000)))
	mustWriteFile(t, filepath.Join(docAppData, "mcp", "eager-plug_eager", "small_tool.json"), fmt.Sprintf(`{"name":"small_tool","desc":%q}`, strings.Repeat("C", 2_000)))
	// Disabled plugin whose cached MCP dir must be skipped
	mustWriteFile(t, filepath.Join(cfgDir, "plugins", "off-plug", "plugin.json"), `{"name":"off-plug","version":"1.0.0"}`)
	mustWriteFile(t, filepath.Join(cfgDir, "plugins", "off-plug", "mcp_config.json"), `{"mcpServers":{"srv":{"url":"https://example.invalid/mcp","tools":{"t1":{"eager":true}}}}}`)
	mustWriteFile(t, filepath.Join(docAppData, "mcp", "off-plug_srv", "t1.json"), fmt.Sprintf(`{"name":"t1","desc":%q}`, strings.Repeat("D", 10_000)))
	// 25 bloated on-demand skills to confirm score is NOT slammed to 0 (F)
	for i := 1; i <= 25; i++ {
		mustWriteFile(t, filepath.Join(wsDir, ".agents", "skills", fmt.Sprintf("bloated-%02d", i), "SKILL.md"),
			fmt.Sprintf("---\nname: bloated-%02d\ndescription: Short description.\n---\n%s\n", i, strings.Repeat("S", 14_000)))
	}

	docAudit := doctor.AuditContextTax(doctor.AuditOptions{
		Cwd:             wsDir,
		HomeDir:         homeDir,
		GeminiConfigDir: cfgDir,
		AppDataDir:      docAppData,
		DataDir:         tmpData,
	})
	var foundLazy, foundEager, foundOff bool
	for _, m := range docAudit.MCPServers {
		switch m.ServerName {
		case "lazy-plug_lazy":
			foundLazy = true
			if m.EagerToolCount != 0 || m.LazyToolCount != 40 || m.Turn0EstTokens != 480 {
				t.Fatalf("lazy MCP server must bill 12 tok/tool (480), not eager schemas: %+v", m)
			}
		case "eager-plug_eager":
			foundEager = true
			if m.EagerToolCount != 1 || m.LazyToolCount != 1 || m.Turn0EstTokens < 1_500 || m.Turn0EstTokens > 1_600 {
				t.Fatalf("eager MCP server should bill full eager tool + 12 lazy tok, got %+v", m)
			}
		case "off-plug_srv":
			foundOff = true
		}
	}
	if !foundLazy || !foundEager || foundOff {
		t.Fatalf("unexpected MCP servers (lazy=%v eager=%v off=%v): %+v", foundLazy, foundEager, foundOff, docAudit.MCPServers)
	}
	for _, rem := range docAudit.Remediations {
		if rem.ID == "tax-mcp-schema-lazy-plug-lazy" {
			t.Fatalf("already-lazy MCP server must NOT trigger eager schema remediation: %+v", rem)
		}
	}
	if docAudit.HealthScore < 65 {
		t.Fatalf("expected on-demand skill penalty cap to keep Turn-0 health score realistic (>=65), got %d (%s)", docAudit.HealthScore, docAudit.Grade)
	}

	// 5. Demo audit & demo telemetry & widget post-compaction KV cache rehydration.
	demoAudit := doctor.BuildDemoContextTaxAudit()
	if demoAudit.EstimatedTurn0Tokens != demoAudit.AlwaysOnRulesTokens+demoAudit.SkillCatalogTokens+demoAudit.MCPSchemaTokens {
		t.Fatalf("demo audit token sum mismatch: %+v", demoAudit)
	}
	if demoAudit.Carry30TurnColdProUSD <= demoAudit.Carry30TurnWarmProUSD || demoAudit.Carry30TurnWarmProUSD <= demoAudit.Turn1UncachedProUSD {
		t.Fatalf("demo audit carry order invalid: t1=%v warm=%v cold=%v", demoAudit.Turn1UncachedProUSD, demoAudit.Carry30TurnWarmProUSD, demoAudit.Carry30TurnColdProUSD)
	}
	for _, rem := range demoAudit.Remediations {
		if rem.Severity != strings.ToUpper(rem.Severity) {
			t.Fatalf("demo audit remediation severity must be uppercase, got %q", rem.Severity)
		}
		if rem.Layer == "skills" && rem.ReclaimableTurn0Tok != 0 {
			t.Fatalf("on-demand demo skill remediation must have 0 Turn-0 reclaimable tokens, got %+v", rem)
		}
	}

	demoPulse := analyzer.GetDemoTelemetry(tmpData, nil)
	if demoPulse.Pricing.ActiveTierRates.InputPer1M != pCfg.Tiers["gemini-3-pro"].InputPer1M {
		t.Fatalf("demo telemetry ActiveTierRates must match gemini-3-pro ($2.00/1M), got %+v", demoPulse.Pricing.ActiveTierRates)
	}
	for _, r := range demoPulse.Governance.Recommendations {
		if r.ID == "gov-prefix-cache" && r.EstimatedSavingsUSD > demoPulse.WasteLedger.ColdMissExtraCostUSD+1e-6 {
			t.Fatalf("demo gov-prefix-cache savings (%.6f) exceeded ColdMissExtraCostUSD (%.6f)", r.EstimatedSavingsUSD, demoPulse.WasteLedger.ColdMissExtraCostUSD)
		}
	}

	// Widget: compacting a single >160K flat Gemini 4 turn must charge uncached prefix rehydration (no fake profit).
	neonTier := pCfg.Tiers["gemini-4-neon"]
	singleTurnPulse := &models.SessionPulse{
		ActiveModel: "gemini-4-neon-high",
		Summary: models.Summary{
			ActualCostUSD:     pricing.PriceAtTier(neonTier, 10_000, 170_000, 1_000),
			ParentCostUSD:     pricing.PriceAtTier(neonTier, 10_000, 170_000, 1_000),
			PeakContextTokens: 180_000,
			PricingConfidence: "exact",
		},
		Turns: []models.Turn{
			{GenerationIndex: 1, ModelName: "gemini-4-neon-high", ModelTier: "gemini-4-neon", PricingConfidence: "exact", InputTokens: 10_000, CacheReadTokens: 170_000, OutputTokens: 1_000, PromptTokens: 180_000},
		},
	}
	wModel := insights.BuildWidgetModel(singleTurnPulse, &pCfg)
	// Point 7 is 160K threshold: compacting a single warm turn breaks KV cache, so savings must be 0 (not positive!).
	for _, pt := range wModel.CompactionCurve {
		if pt.ThresholdTokens == 160_000 && pt.CompactionSavingsUSD > 0 {
			t.Fatalf("single warm Gemini 4 turn compacted at 160K must not show fake savings after KV rehydration cost, got %.6f", pt.CompactionSavingsUSD)
		}
	}

	// 6. UI advisor bundle reads real models.Recommendation fields.
	js := string(ui.AppJS)
	for _, needle := range []string{"gr.corporateAction", "gr.priority", "gr.estimatedSavingsUsd", "m.turn0EstTokens"} {
		if !strings.Contains(js, needle) {
			t.Fatalf("ui/app.js missing required field reference %q", needle)
		}
	}
}
