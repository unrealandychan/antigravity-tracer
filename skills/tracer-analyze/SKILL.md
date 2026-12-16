---
name: tracer-analyze
description: >-
  Analyzes local Antigravity session token usage, prefix cache efficiency,
  subagent spend, and Turn-0 context tax, then produces prioritized optimization
  recommendations with concrete next-step fixes. Use when the user asks to
  analyze token usage, reduce session cost, diagnose cache misses or context
  bloat, or invokes /tracer-analyze from the Tracer UI.
---

# Antigravity Tracer Analysis & Recommendations

Use this skill to diagnose token spend, cache misses, subagent overhead, and Turn-0 static context tax using 100% local telemetry (`127.0.0.1`, zero outbound network egress), then deliver a prioritized optimization plan and optionally apply approved fixes.

## 1. Gather Grounded Local Evidence

Prefer zero-schema MCP resources (`tracer://`) or compact CLI JSON so analysis stays lightweight:

1. **Active session & optimization waterfall:** Read `tracer://session/hud` and `tracer://waterfall/current` (or call `get_session_pulse` / run `tracer status --json`). If the user passed a specific conversation UUID from the Tracer UI, pass `conversationId`.
2. **Turn-0 Context Tax Doctor:** Read `tracer://audit/context-tax` (or call `audit_context_tax` / run `tracer audit --json` with the active workspace `cwd`).
3. **Cohort & 7-day trend (optional when diagnosing recurring patterns):** Call `compare_sessions` with `baseline: "cohort"` and read `tracer://overall/7d`.

## 2. Diagnose Across 4 Non-Overlapping Lenses

1. **Turn-0 Static Context Tax:** Identify top overhead across always-on rules (`>20K` budget), bloated `SKILL.md` files (`>12 KB`), and heavy MCP server tool schemas (prefer lazy-loaded MCP tools or `resources/read` URIs).
2. **Prefix Cache & Cold Misses:** Inspect `WarmCacheHitPct` (target `>= 80%`), cold-miss causes (idle TTL expiry, mid-session model switches, compaction churn), and duplicate file-range reads.
3. **Context Growth & `>200K` Cliff Exposure:** Check peak context vs. `200K`, compaction cadence, and whether long-context surcharges apply (note: Gemini 4 and Gemini 3.x Flash are flat across 1M; Gemini 3.1 Pro and Gemini 2.5 Pro surcharge above 200K).
4. **Subagent & Model Right-Sizing:** Inspect `Parent + Subagents = Session Total` reconciliation and flag read-only exploration subagents running on frontier tiers (`gemini-4-carbon` / `gemini-4-neon`) that can safely run on `Model: "flash"` (`gemini-3.8-flash`).

## 3. Context Cleaning Strategy (Cache-Safe Rules)

Apply these five rules whenever recommending context cleanup so you never trade a small token reduction for an expensive prefix-cache flush:

1. **Cache-Safe vs. Cache-Destroying Rule:** Never mutate, edit, or cherry-pick-prune earlier turns inside a warm prefix while `WarmCacheHitPct >= 80%`. Prefix KV caches match strictly from Turn 0 forward — mutating the middle invalidates the cache and forces full uncached re-ingestion across the entire prompt.
2. **Ingestion-Time Output Hygiene:** Stop bloat *before* it enters context. Pass `StartLine`/`EndLine` on `read_file` / `view_file` for large files, redirect verbose test/build logs to scratch files (`> scratch/out.log 2>&1 | tail -n 40`), and enable Tracer's opt-in Large-File Read Guard (`tracer budget set --enable-bloat-guard --large-file-kb 40`).
3. **Opportunistic Cold-Cache `/compact`:**
   - **Rot / Cliff Risk (`>= 170K` tokens):** Run `/compact` at the next logical milestone to preserve reasoning accuracy and avoid `>200K` surcharges.
   - **Free Cold-Cache Window (`>= 120K` tokens and idle `>= 5 min`):** The KV prefix cache already expired during idle time — running `/compact` now clears context bloat with zero extra cache-miss penalty.
   - **Warm Burst (`100K–169K` tokens and `WarmCacheHitPct >= 80%`):** Keep running; wait for a milestone or idle gap instead of breaking a 95% cache discount mid-burst.
4. **Sub-Agent Isolation:** Delegate broad codebase searches, noisy test runs, and exploratory audits to short-lived subagents (`Model: "flash"` for read-only tasks) so raw tool outputs stay isolated and only a concise summary returns to the parent context.
5. **Prefix Stability:** Keep system rules, MCP server tool schemas, and the active model fixed throughout a burst — mid-session model switches or rule edits flush the entire prefix cache.

## 4. Deliver a Prioritized Recommendation Plan

Rank recommendations by **USD and token impact** and follow all 5 quality gates:

1. **Exact numeric provenance:** Cite only measured token/USD values from the telemetry above. Flag `"estimated_auto"` when model names were `"auto"` or unrecognized.
2. **Non-overlapping savings:** Never sum stage savings above `governance.totalOptimizationPotentialUsd`. Keep reliability guardrails at `$0` direct savings.
3. **Verified controls only:** Recommend only real Antigravity controls (`SKILL.md`, `references/*.md`, `AGENTS.md`, `GEMINI.md`, `.agents/rules/*.md`, `mcp_config.json`, `budgets.json`, `pricing.json`, `/compact`, `StartLine`/`EndLine` on `read_file`, `Model: "flash"` on read-only `invoke_subagent`, `tracer budget set --enable-cliff-warn --enable-bloat-guard`, `/tracer-pricing`).
4. **Task-quality boundary:** Never recommend downgrading primary code-writing, multi-file debugging, or architecture synthesis turns away from frontier/inherit tiers.
5. **Observable verification target:** End with measurable next-session targets (e.g., `WarmCacheHitPct >= 80%`, `DuplicateReadCount == 0`, `EstimatedTurn0Tokens < 15000`).

## 5. Offer Concrete Execution

After presenting the ranked plan, ask the user which fixes they want applied directly — for example:
- Moving bulky reference tables out of oversized `SKILL.md` files into `references/*.md`
- Scoping always-on rules into glob-matched `.agents/rules/*.md`
- Enabling local session budget, cold-cache `/compact` coach, and large-file read guardrails via `tracer budget set --max-usd <N> --enable-cliff-warn --enable-bloat-guard --large-file-kb 40`
- Updating local rate-card assumptions via `/tracer-pricing`
