---
name: tracer
description: >-
  Opens the local Antigravity Tracer HUD and console, renders inline chat cost
  receipts, compares sessions, configures local session USD budgets, audits
  Turn-0 context tax, and exports sanitized local Markdown, CSV, or JSON reports.
---

# Antigravity Tracer HUD, Cost Receipt & Diagnostics

Use the `antigravity-tracer_tracer` MCP resources and tools or the `tracer` CLI to inspect local context usage, prefix cache efficiency, token costs, and Turn-0 prompt overhead. All reads stay 100% local on `127.0.0.1` with zero outbound network egress. Keep bulky telemetry out of `pro` coding sessions by reading `tracer://` MCP resources or delegating to `invoke_subagent` with `TypeName: "tracer-auditor"` and `Model: "flash"`.

1. **Inline chat cost receipt and counterfactual simulator.**
   - In **Antigravity desktop**, run `tracer widget -c <convId> -o <artifactDir>/tracer-receipt.html` to generate an interactive card inside the conversation artifact directory, and embed `<agent-embed src="file:///<artifactDir>/tracer-receipt.html"></agent-embed>` in your reply.
   - In **`agy` CLI** or a terminal session where `<agent-embed>` does not render, run `tracer status` or `tracer scorecard` for clean ANSI output.

2. **Live Sidecar HUD and 3-view console.**
   - Call `open_tracer_dashboard` with `openBrowser: true` when requested, and share `url`, `[Tracer HUD](sidecar://antigravity-tracer/tracer/hud)`, and `[Tracer Console](sidecar://antigravity-tracer/tracer/)`.

3. **Zero-schema session, cohort, branch, and history inspection.**
   - **Session HUD and waterfall.** Read `tracer://session/hud` and `tracer://waterfall/current`, or call `get_session_pulse` with `includeRawTurns: true` only when turn-by-turn tables are needed.
   - **Fair cohort comparison.** Call `compare_sessions` with `baseline: "cohort"` or a Session B UUID for Iso-Model `$/turn`, warm cache hit %, avoidable waste %, and >200K cliff exposure %.
   - **Local history, Git branch, and Turn-0 doctor.** Call `get_account_finops` (`"7d"`, `"30d"`, `"all"`), `get_branch_finops`, or `audit_context_tax`.

4. **Local session budgets and sanitized exports.**
   - **Budgets and 200K cliff guard.** Run `tracer budget status`, `tracer budget set --max-usd 5.00 --enable-cliff-warn`, or `tracer budget reset`.
   - **Sanitized local export.** Call `export_finops_report` (or `tracer export`) with `format` set to `"markdown"`, `"csv"`, or `"json"`. All exports strip raw prompts and redact credentials, emails, and home paths.

## Mandatory Reporting Rubric

1. **Exact numeric provenance.** Cite only figures present in `evidence` or `summary`. State explicitly when `"auto"` or unrecognized model turns use `"estimated_auto"` or `"mixed"` pricing.
2. **Waterfall non-overlap.** Never sum stages beyond `governance.totalOptimizationPotentialUsd`. Keep `kind: "reliability"` guardrails at `$0` direct savings.
3. **Verified control allowlist.** Recommend only real Antigravity controls: `SKILL.md`, `references/*.md`, `AGENTS.md`, `GEMINI.md`, `.agents/plugins.json`, `mcp_config.json`, `hooks.json`, `budgets.json`, `sidecar.json`, `/compact`, `StartLine`/`EndLine` on `read_file`, and `Model: "flash"` on read-only `invoke_subagent` calls.
4. **Task-quality boundary.** Pair any `flash` routing or compaction advice with a guardrail preserving `pro` or `inherit` for code-writing, multi-file debugging, and architecture synthesis.
5. **Observable verification predicate.** End with a concrete next-session metric target such as `WarmCacheHitPct >= 80%`, `DuplicateReadCount == 0`, `SurchargeLongContextGenerations == 0`, or `EstimatedTurn0Tokens < 15000`.
