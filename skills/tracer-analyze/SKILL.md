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

## 3. Deliver a Prioritized Recommendation Plan

Rank recommendations by **USD and token impact** and follow all 5 quality gates:

1. **Exact numeric provenance:** Cite only measured token/USD values from the telemetry above. Flag `"estimated_auto"` when model names were `"auto"` or unrecognized.
2. **Non-overlapping savings:** Never sum stage savings above `governance.totalOptimizationPotentialUsd`. Keep reliability guardrails at `$0` direct savings.
3. **Verified controls only:** Recommend only real Antigravity controls (`SKILL.md`, `references/*.md`, `AGENTS.md`, `GEMINI.md`, `.agents/rules/*.md`, `mcp_config.json`, `budgets.json`, `pricing.json`, `/compact`, `StartLine`/`EndLine` on `read_file`, `Model: "flash"` on read-only `invoke_subagent`, `tracer budget set`, `/tracer-pricing`).
4. **Task-quality boundary:** Never recommend downgrading primary code-writing, multi-file debugging, or architecture synthesis turns away from frontier/inherit tiers.
5. **Observable verification target:** End with measurable next-session targets (e.g., `WarmCacheHitPct >= 80%`, `DuplicateReadCount == 0`, `EstimatedTurn0Tokens < 15000`).

## 4. Offer Concrete Execution

After presenting the ranked plan, ask the user which fixes they want applied directly — for example:
- Moving bulky reference tables out of oversized `SKILL.md` files into `references/*.md`
- Scoping always-on rules into glob-matched `.agents/rules/*.md`
- Enabling a local session budget / cliff guardrail via `tracer budget set --max-usd <N> --enable-cliff-warn`
- Updating local rate-card assumptions via `/tracer-pricing`
