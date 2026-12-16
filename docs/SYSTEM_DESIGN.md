# Antigravity Tracer — System Design & Architecture

> **100% local-only, zero-dependency Go 1.22 telemetry engine, live SSE HUD, CLI, and MCP server for Antigravity agent sessions.**

## TL;DR Architecture At a Glance

Antigravity Tracer is a single local Go binary (`bin/tracer-core`) that watches your workstation's `transcript_full.jsonl` files read-only and computes exact per-turn token counts, prefix-cache efficiency, subagent rollups, and deterministic USD costs. All state (`pricing.json`, `budgets.json`, `rollup-index.json`, and `events.jsonl`) stays in your local data directory with zero outbound network calls. From that one engine, Tracer feeds four local interfaces simultaneously: a 1-second SSE Web Console (`127.0.0.1:18970`), an IDE Sidecar (`/hud`), a Terminal CLI (`tracer`), and a Stdio MCP server (`tracer://`).

```mermaid
flowchart LR
    DISK["Local Disk: transcript_full.jsonl & Rules"]
    CORE["Go Binary (bin/tracer-core): Analyzer, 9-Tier Pricing, Rollup Index & Guard Hooks"]
    WEB["Web Console & Sidecar (127.0.0.1:18970)"]
    CLI["CLI & Stdio MCP (tracer / tracer://)"]

    DISK --> CORE
    CORE --> WEB
    CORE --> CLI
```

*Read on below for the complete engineering specification—covering design invariants, package layout, token semantics, recursive subagent DAG reconciliation, pricing rules, SSE streaming, and the security boundary.*

---

## 1. Design Goals & Invariants

1. **Zero Outbound Egress:** Strictly binds to loopback (`127.0.0.1`). Makes zero external HTTP/HTTPS calls, downloads zero remote assets/fonts, and ships zero cloud collectors or telemetry beacons.
2. **Single Zero-Dependency Binary:** Compiled with the Go 1.22 standard library only (`go.mod` has zero third-party runtime dependencies). All web assets (`index.html`, `styles.css`, `app.js`, `logo.svg`, and the self-hosted `Source Sans 3` WOFF2 font) are embedded into the binary via `//go:embed`.
3. **Verifiable Token & Cost Accounting:** Every displayed token count comes verbatim from local Antigravity transcripts; every USD figure is computed deterministically from measured tokens multiplied by the local `pricing.json` rate card, with explicit separation between **Measured** counters and **Estimated** heuristics.
4. **Exact Cross-View Parity:** Unrounded `float64` turn costs are summed before rounding once at the summary boundary so Live Session (`/api/pulse`), Local History (`/api/overall`), CLI (`tracer status` / `tracer overall`), and MCP (`tracer://`) agree to `$0.000000`.
5. **Race-Free 1-Second Live Freshness:** Active transcripts, spawned subagents, local hook events, budgets, and rate-card edits propagate to the browser and IDE Sidecar within ~1 second without stale caches or data races.

---

## 2. High-Level Architecture

```mermaid
flowchart LR
    subgraph Disk["Local Workstation Disk (Read-Only Inputs)"]
        B["Transcripts: ~/.gemini/*/brain/uuid/.system_generated/logs/transcript_full.jsonl"]
        R["Local Rules, Skills, Plugins & MCP Configs"]
    end

    subgraph State["Local Tracer Data (~/.gemini/antigravity-tracer-data)"]
        IDX["rollup-index.json (incremental cache)"]
        EV["events.jsonl (lifecycle hooks)"]
        PRC["pricing.json (local 9-tier rate card)"]
        BDG["budgets.json (local guardrails)"]
    end

    subgraph Engine["Go Core (cmd/tracer + internal/*)"]
        DISC["Rollup Indexer — incremental tail scan"]
        AN["Transcript Analyzer & Subagent/Swarm DAG Builder"]
        PR["Pricing Engine — 9-tier Gemini 4.0 + >200K cliff"]
        IN["Insights, Waste Ledger, Compare & Turn-0 Doctor"]
        EXP["Sanitized Local Exporter (Markdown / CSV / JSON)"]
    end

    subgraph Surfaces["Local-Only Delivery Surfaces"]
        HTTP["Loopback HTTP + 1s SSE Server (127.0.0.1:18970)"]
        UI["Embedded Vanilla SPA + /hud (go:embed ui/*)"]
        CLI["CLI Commands (status / watch / overall / audit / pr / budget / pricing)"]
        MCP["Stdio JSON-RPC 2.0 MCP Server (tracer:// resources & tools)"]
    end

    B --> DISC
    B --> AN
    EV --> DISC
    EV --> AN
    IDX <--> DISC
    PRC --> PR
    BDG --> HTTP
    R --> IN

    DISC --> AN
    AN --> PR
    PR --> IN
    IN --> EXP

    IN --> HTTP
    HTTP --> UI
    IN --> CLI
    IN --> MCP
```

---

## 3. Repository & Package Map

| Path | Responsibility |
| :--- | :--- |
| `cmd/tracer/main.go` | Single binary entrypoint dispatching CLI subcommands (`status`, `watch`, `overall`, `open`, `serve`, `audit`, `pr`, `budget`, `widget`, `export`, `compare`, `restart`, `mcp`, `hook`, `version`). |
| `internal/meta/` | Plugin root & data directory resolution (`TRACER_DATA_DIR`), semver parsing, atomic `0600` file writes, and runtime daemon metadata. |
| `internal/models/` | Canonical JSON contracts (`SessionPulse`, `Summary`, `Turn`, `SubagentNode`, `ModelUsageRow`, `ContextAttribution`, `WasteLedger`, `AccountFinops`, `FreshnessInfo`, `HudModel`). |
| `internal/pricing/` | Model-family tier classifier (`classifyModelWithConfidence`), 9-tier Gemini 4.0–era default rate card (Gemini 4 Carbon/Argon/Neon/Hydrogen, Gemini 3.x Flash/Pro, Claude 5.5, and legacy Gemini 2.5 tiers), `pricing.json` load/save/reset, and unrounded `Raw*` generation pricing. |
| `internal/analyzer/rollup_index.go` | Incremental byte-offset transcript scanner (`rollup-index.json` v9), deep-cloned concurrency-safe `rollupMemCache`, `AccountFinops` (`7d` / `30d` / `all`) rollups, and reconciled synthetic demo history. |
| `internal/analyzer/analyzer.go` | Full single-session parser, `CHECKPOINT` billing, tool error & duplicate-read detection, byte-proportioned `ContextAttribution`, recursive `buildSubagentRollupRecursive`, `ModelBreakdown`, and demo session/subagent fixtures. |
| `internal/analyzer/branch_finops.go` | Git branch attribution (`/pulse-pr` / `tracer pr`), associating sessions and commits with local spend and cache hit rates. |
| `internal/insights/` | Tool categorization, skill bloat detection, 4-stage residual optimization waterfall, 5-gate narrative rubric, `HudModel` builder, and self-contained offline HTML `<agent-embed>` receipt generator (`widget.go`). |
| `internal/compare/` | Iso-Model normalized session-vs-cohort and session-vs-session benchmarking. |
| `internal/doctor/` | Local Turn-0 Context Tax auditor scanning rules, plugins, skills, and MCP schemas against the 20K static rules budget (with isolated synthetic demo audit for `?demo=true`). |
| `internal/guard/` | Opt-in local safety hooks (`budgets.json`): session USD cap alerts, pre-200K Cliff Coach, cold-cache `/compact` hints (`PreInvocation`), and Large-File Read Guard (`PreToolUse`). |
| `internal/exporter/` | Local-only sanitized `markdown`, `csv`, and `json` report generator backed by `redactor.go`. |
| `internal/server/` | Loopback-enforced HTTP server, SPA routing (`/`, `/history`, `/diagnostics`, `/hud`), REST APIs, Sidecar `/preload.js` bridge, and 1-second `/api/stream` SSE broadcaster. |
| `internal/mcp/` | Stdio JSON-RPC 2.0 MCP server exposing `tracer://` zero-schema resources and read-only tools. |
| `internal/lifecycle/` | Daemon PID management, localhost health checks, port reuse, and optional local digest scheduling. |
| `internal/gitref/` | Safe local `git` branch/SHA/commit inspection for session attribution. |
| `ui/` | Embedded vanilla HTML/CSS/JS Signal Band Wayfinder console, compact `~300px` `/hud` sidebar, `logo.svg`, and self-hosted `fonts/source-sans-3.woff2`. |
| `plugin.json`, `sidecars/`, `hooks.json`, `mcp_config.json`, `skills/`, `agents/` | Antigravity plugin manifests wiring the IDE Sidecar panes, local lifecycle hooks, stdio MCP server, skill prompt, and Flash-tier `tracer-auditor` subagent. |

---

## 4. Data Ingestion & Token Accounting Truth

### 4.1 Transcript Discovery & Preference Order
Tracer auto-discovers local Antigravity brain directories (or honors `TRACER_BRAIN_DIRS`) and inspects each `<conversation-uuid>/.system_generated/logs/` directory:
1. Prefers `transcript_full.jsonl` (untruncated tool outputs and complete step metadata).
2. Falls back to `transcript.jsonl` if the full log is unavailable.

### 4.2 Exact Token Semantics (Verified Against Server-Side Schemas)
Each billed `PLANNER_RESPONSE` (and token-bearing `CHECKPOINT` / `CONTEXT_SUMMARY`) record is parsed via `extractStepTokens`:

- **Prompt Tokens (`promptTokens = input_tokens + cache_read_tokens`):**
  Local Antigravity transcripts record `input_tokens` as **fresh uncached input only**, separate from `cache_read_tokens` (unlike server-side cloud inference logs where `prompt_token_count` includes `cached_content_token_count`). Adding `input_tokens + cache_read_tokens` reconstructs the exact server-equivalent total prompt size for every turn.
- **Output & Thinking Tokens (`outputTokens`):**
  Local `output_tokens` already encompasses full model reasoning/thinking tokens plus visible response and tool-call argument tokens. If an explicit separate `thinking_tokens` or `thoughts_tokens` field is present, `extractStepTokens` adds it cleanly without double-counting.
- **Compaction `CHECKPOINT` Billing:**
  When Antigravity compacts context, a `CHECKPOINT` / `CONTEXT_SUMMARY` step that carries non-zero token fields represents a real billed LLM summary generation. Tracer bills those tokens, marks the turn `anomaly: "checkpoint_summary"`, and shows it in the Verifiable Turn Ledger so turn rows sum exactly to the agent total. Zero-token checkpoints remain metadata-only.
- **Warm vs. All-Turn Cache Purity:**
  Turn 1 (initial cold prompt) and the first turn immediately following a compaction (`compactedThisTurn`) rebuild the prompt prefix from scratch. Both are excluded from `WarmCacheHitRate` while retained in `OverallCacheHitRate` (`All-turn`), and the UI labels both explicitly (`Warm XX.X%` vs. `All-turn XX.X%`).
- **Measured vs. Estimated Provenance:**
  - **Measured:** `inputTokens`, `cacheReadTokens`, `promptTokens`, `outputTokens`, `ModelBreakdown`, and turn-level token rows come verbatim from disk.
  - **Estimated:** `ContextAttribution` (`isEstimated: true`) apportions the latest measured prompt window across categories (`file_reads`, `system_schemas`, `shell_outputs`, `subagent_mcp`, `model_thinking_output`, `user_prompts`) by payload byte ratios, and is explicitly badged `Estimated · Byte Ratio` in the UI.
- **Tool Error & Duplicate-Read Accuracy:**
  - `isToolResultError(status, content)` detects `"ERROR"`/`"FAILED"` statuses, non-zero shell exit codes (`Command exited with code <N>` where `N != 0`), error-prefixed tool responses, and `ERROR_MESSAGE` steps.
  - Repeated `read_file` calls on the same `filepath.Clean(path):StartLine-EndLine` range are cleared whenever `edit_file`/`write_file` mutates the file or compaction occurs, and tiny/failed reads (`< 256` bytes) are excluded from avoidable duplicate-read counts.

---

## 5. Recursive Subagent & Swarm DAG Reconciliation

Multi-agent sessions often spend 70–90% of total tokens in spawned child conversations. Tracer reconciles the entire tree without double-counting:

1. **Strict Spawn-Tool Gating (`IsSpawnTool`):**
   Child conversation UUIDs are extracted **only** from tool results of pending `invoke_subagent` (camelCase `"conversationId"`) or `swarm` with `action == "add"` (snake_case `"conversation_id"`) calls—never from arbitrary lines mentioning a UUID. This prevents false parent-child edges and cyclic double-counting in `overall`.
2. **Recursive Rollup (`buildSubagentRollupRecursive`):**
   Walks the child graph with a `visited` cycle guard, computing each node's own tokens/cost and descendant subtree totals, plus `CostSharePct`, `PeakContextTokens`, `LatestContextTokens`, `WarmCacheHitRate`, and `LongContextGenerations`.
3. **Root Session Reconciliation:**
   Combines `ParentSummary` + flattened unique descendants into `Summary`:
   - `ActualCostUSD = ParentCostUSD + SubagentCostUSD` (`ParentCostSharePct + SubagentCostSharePct = 100%`)
   - `TreePeakContextTokens = max(Parent Peak, MaxSubagentPeakContextTokens)`
   - `TreeLongContextGenerations` & `TreeSurchargeTurns` aggregate `>200K` turns across the full tree so subagent cliff crossings are never hidden.
4. **In-Place Agent Inspection:**
   Clicking any row in the UI's **Agent Reconciliation Gate** queries `/api/pulse?conversationId=<childId>&turns=1`, switching the Turn Profile and Verifiable Turn Ledger to that child's exact transcript while preserving the root session's Signal Band.

---

## 6. Pricing & Rate-Card Engine

### 6.1 Model Classification Priority (`internal/pricing/pricing.go`)
Reasoning-effort suffixes (`-minimal`, `-low`, `-medium`, `-high`, `-xhigh`, `-max`) do **not** alter per-token API pricing (internal thinking tokens are billed natively at the model's output token rate). `classifyModelWithConfidence` classifies strictly by model family in order:

1. **Flash-Lite (`flash-lite`)**: `flash-lite`, `flash_lite`, or token-bounded `(^|[-_./])(lite|mini|nano)($|[-_./])` (ensuring `"gemini"` never falsely matches `"mini"`).
2. **Gemini 4 Frontier & Balanced** (evaluated **before** `-medium`/`-high` effort suffixes):
   - `carbon`, `argon` → `gemini-4-carbon`
   - `neon`, `orchestrator` → `gemini-4-neon`
   - `hydrogen` → `gemini-4-hydrogen`
3. **Claude 5.5 / 4 / 3.5**: `opus` → `gemini-4-carbon`, `sonnet` → `claude-sonnet`, `haiku` → `flash`.
4. **Gemini 3.x (`gemini-3*`)**: `flash` → `gemini-3-flash`, `pro` → `gemini-3-pro`.
5. **Legacy / Generic Tiers**: `flash` → `flash`, `balanced` → `gemini-4-hydrogen`, `pro` → `pro`, `ultra` → `gemini-4-carbon`, `frontier`/`gpt-5`/`gpt-4o`/`o1|o3|o4` → `gemini-4-neon`, standalone `medium` → `gemini-4-hydrogen`.
6. **Fallback (`flash`, `pricingConfidence: "estimated_auto"`)**: `""`, `"auto"`, `"inherit"`, `"none"`, or unrecognized slugs—never silently stamped `"exact"`.

### 6.2 Default Reference Rate Card (USD per 1M Tokens — Gemini 4.0 Era)
Default tiers follow official 2026 Gemini 4 / Gemini 3.x / Claude 5.5 / legacy Gemini 2.5 API list rates. Gemini 4 (`carbon`, `argon`, `neon`, `hydrogen`), Gemini 3.x Flash, and Claude 5.5 are **flat across 1M context** (no `>200K` surcharge); only `gemini-3-pro` and legacy `pro` (`gemini-2.5-pro`) apply a `>200K` surcharge:

| Tier ID | Models | Input | Cache Read | Output | `>200K` Input | `>200K` Cache | `>200K` Output |
| :--- | :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| `gemini-4-carbon` | Gemini 4 Carbon / Argon / Claude Opus 5.5 | `$4.00` | `$0.20` (95% off) | `$20.00` | `$4.00` | `$0.20` | `$20.00` |
| `gemini-4-neon` | Gemini 4 Neon / Orchestrator | `$3.00` | `$0.15` (95% off) | `$15.00` | `$3.00` | `$0.15` | `$15.00` |
| `gemini-4-hydrogen` | Gemini 4 Hydrogen (Balanced) | `$1.50` | `$0.075` (95% off) | `$7.50` | `$1.50` | `$0.075` | `$7.50` |
| `gemini-3-pro` | Gemini 3.1 Pro | `$2.00` | `$0.20` (90% off) | `$12.00` | `$4.00` | `$0.40` | `$18.00` |
| `gemini-3-flash` | Gemini 3.6–3.8 Flash (Dec 2026 promo) | `$0.75` | `$0.075` (90% off) | `$3.75` | `$0.75` | `$0.075` | `$3.75` |
| `claude-sonnet` | Claude Sonnet 5.5 | `$2.00` | `$0.10` (95% off) | `$10.00` | `$2.00` | `$0.10` | `$10.00` |
| `pro` | Gemini 2.5 Pro (Legacy) | `$1.25` | `$0.125` (90% off) | `$10.00` | `$2.50` | `$0.25` | `$15.00` |
| `flash` | Gemini 2.5 Flash (Legacy / Auto) | `$0.30` | `$0.03` (90% off) | `$2.50` | `$0.30` | `$0.03` | `$2.50` |
| `flash-lite` | Flash-Lite / Mini | `$0.10` | `$0.01` (90% off) | `$0.40` | `$0.10` | `$0.01` | `$0.40` |

Users can override any rate locally via `POST /api/pricing` (saved atomically to `pricing.json`) or revert via `POST /api/pricing/reset`. Surcharge turn counts are computed dynamically against the active rate card (`countSurchargeTurns`), and raw `float64` turn costs are summed before single summary rounding (`pricing.RoundUSD`) to guarantee zero rounding drift between `/api/pulse` and `/api/overall`.

---

## 7. Caching, Concurrency & 1-Second Live SSE

### 7.1 Incremental Rollup Index (`rollup-index.json`, v9)
Scanning hundreds of multi-megabyte transcripts from byte 0 on every refresh would be slow. Instead, `SyncRollupIndex` persists per-conversation tail state (`LastOffset`, `LastMtimeNs`, `LastSize`, `Buckets[tier][longCtx]`, `DayBuckets`, `Tail.PendingTools`, `Tail.SeenReadRanges`):
- When a transcript grows, only the appended bytes from `LastOffset` are scanned.
- If a file shrinks or `rollupIndexVersion` bumps, it rescans cleanly from byte 0.
- `rollupMemCache` stores deep-cloned records (`cloneSessionSummaryRecord` / `cloneRollupEntries`) keyed by `mtimeNano + size`, preventing concurrent map mutation races under `-race`.

### 7.2 Real-Time SSE Streaming Lifecycle (`/api/stream`)

```mermaid
sequenceDiagram
    participant Browser as HUD / IDE Sidecar
    participant Server as Loopback Server (127.0.0.1)
    participant FS as Local Transcripts & Data Dir

    Browser->>Server: GET /api/stream?scope=pulse&autoFollow=1
    Server->>FS: Stat brain dirs, active + child transcripts, pricing/events/budgets
    Server-->>Browser: event: pulse (initial snapshot + serverTimeMs + freshness)
    Server-->>Browser: event: conversations (sorted session list)

    loop Every 1 second
        Server->>FS: Recompute fingerprint (mtime + size across tree & configs)
        alt Transcript appended or rate card changed
            Server->>FS: Incremental tail scan / re-analyze
            Server-->>Browser: event: pulse (updated exact tokens & USD)
        else New root conversation detected (autoFollow=1)
            Server-->>Browser: event: conversations + event: pulse (switched session)
        else Idle (every 5th tick)
            Server-->>Browser: event: heartbeat (serverTimeMs + freshness)
        end
    end
```

---

## 8. Embedded UI & Antigravity Sidecar Integration

- **Calm Slate & Cobalt-Blue Shell (`ui/`):** Permanent Slate (`#18202C` light / `#11161F` dark) top navigation bar + sticky Slate Signal Band (`#EEF2F7` light / `#1C2330` dark) with Cobalt-Blue (`#2563EB` / `#3B82F6`) accents carrying clearance status (`CLEAR` / `WATCH` / `CLIFF`), reconciled `Parent + Subagents = Total` equation, 200K cliff fill gauge, and warm cache/error counters above clean Light (`#F8FAFC`) and Dark (`#121720`) workspaces, plus the live **Context Cleaning Readiness Banner** inside Context Management.
- **Self-Hosted Typography:** Embeds SIL OFL 1.1 `Source Sans 3` variable WOFF2 (`29 KB`) at `ui/fonts/source-sans-3.woff2`, served locally from `/fonts/source-sans-3.woff2` with zero external network requests.
- **3 Views + Compact `/hud`:** Live Session (`/`), Local History (`/history`), Rate Card & Doctor (`/diagnostics`), and zero-overflow `~300px` Sidebar HUD (`/hud` or `?compact=1`).
- **Sidecar Bridge (`/preload.js`):** Injects `window.sidecar.fetch` (`X-Sidecar-Token`), synchronizes host IDE `theme-change` and `workspace-change` `postMessage` events, and preserves open disclosures, scroll position, inspected subagent selection, and dirty form inputs across 1-second SSE ticks.
- **Isolated Demo Mode (`?demo=true`):** Serves deterministic synthetic sessions, clickable subagent turn ledgers, reconciled 5-session history, and synthetic Turn-0 audit without reading host transcripts or `~/.gemini/` configs.

---

## 9. Security, Privacy & Redaction Boundary

1. **Loopback Enforcement:** `server.Start` rejects any host outside `127.0.0.1`, `localhost`, or `::1`.
2. **Local CSRF & Sidecar Auth:** Mutating `POST` routes verify local `Host`/`Origin`, reject cross-site `Sec-Fetch-Site` headers, and validate `X-Sidecar-Token` using constant-time comparison when running under Sidecar mode.
3. **Response Hardening:** Every response sets `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and `Cache-Control: no-store` (except immutable embedded font caching).
4. **Export Redactor (`internal/exporter/redactor.go`):** Before writing local `markdown`, `csv`, or `json` exports, `RedactSensitiveText` strips Bearer tokens, JWTs, `API_KEY`/`SECRET`/`TOKEN` key-value pairs, `sk-*` keys, PEM private key blocks, email addresses, and `/home/<user>` or `/Users/<user>` filesystem paths. Raw user prompts are never exported.
