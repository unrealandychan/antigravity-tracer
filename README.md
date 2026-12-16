# Antigravity Tracer

**100% local-only, zero-dependency Go telemetry HUD, session cost tracer, and context-hygiene coach for Antigravity.**

Antigravity Tracer reads your local conversation transcripts on disk (`~/.gemini/antigravity/brain/`) and gives you live token counts, prefix-cache hit rates, subagent cost reconciliation, context-cleaning readiness, and deterministic USD estimates — strictly on `127.0.0.1` with zero external network calls.

> **Want the full engineering spec?** See [docs/SYSTEM_DESIGN.md](docs/SYSTEM_DESIGN.md) for the complete technical design, token accounting formulas, subagent DAG reconciliation, 1-second SSE protocol, and security model.

---

## How It Works (30-Second Overview)

Antigravity writes every turn's measured token counts and tool calls to local JSONL transcripts. A single zero-dependency Go binary reads those files incrementally and serves four local surfaces at once:

```mermaid
flowchart LR
    SRC["1. Local Disk Source: transcript_full.jsonl files (~/.gemini/*/brain)"]
    ENG["2. Single Go Binary (bin/tracer-core): Parser, 9-Tier Gemini 4.0 Pricing, Incremental rollup-index.json & Opt-In Hooks"]
    WEB["Web Console (127.0.0.1:18970)"]
    HUD["IDE Sidecar HUD (/hud)"]
    CLI["Terminal CLI (tracer)"]
    MCP["Stdio MCP Server (tracer://)"]

    SRC --> ENG
    ENG --> WEB
    ENG --> HUD
    ENG --> CLI
    ENG --> MCP
```

1. **Source:** Reads local `transcript_full.jsonl` files (falling back to `transcript.jsonl`) and local config files read-only. Never touches the network.
2. **Engine (`bin/tracer-core`):** Parses exact per-turn tokens, applies a customizable 9-tier Gemini 4.0–era rate card (`pricing.json`), caches multi-session history incrementally (`rollup-index.json`), and evaluates opt-in local guardrails (`budgets.json`).
3. **4 Local Surfaces:** Streams live 1-second SSE updates to the **Web Console** and **IDE Sidecar (`/hud`)**, prints instant summaries in the **Terminal CLI**, and exposes zero-schema `tracer://` resources over **Stdio MCP**.

---

## Codebase Map

| Directory | What It Does (Plain English) |
| :--- | :--- |
| `cmd/tracer` | Single Go CLI entrypoint that launches the dashboard, terminal commands, MCP server, and local hooks. |
| `internal/analyzer` | Reads local transcripts, rolls up subagent & swarm trees without double-counting, and maintains the fast incremental history index. |
| `internal/pricing` | Maps model names to the 9-tier Gemini 4.0–era rate card, computes exact unrounded turn costs, and saves local `pricing.json` overrides. |
| `internal/guard` | Opt-in local safety hooks: session USD cap alerts, pre-200K Cliff Coach, cold-cache `/compact` hints, and the Large-File Read Guard. |
| `internal/doctor` | Audits static Turn-0 prompt overhead (rules, plugins, skills, and MCP schemas) against a 20K token budget. |
| `ui/` & `skills/` | Embedded zero-CDN web console + `/hud` sidebar (bundled into the Go binary via `//go:embed`) and the `/tracer`, `/tracer-analyze`, and `/tracer-pricing` skills. |

---

## Quick Start

### Prerequisites
- Go `>= 1.22`

### Build & Run Locally

```bash
# Build bin/tracer-core and install plugin + CLI symlinks locally
./install.sh

# Or build directly with Make
make build

# Check the active session in your terminal
./bin/tracer status

# Launch the localhost web console (auto-starts/reuses 127.0.0.1:18970)
./bin/tracer open

# Or run the local HTTP/SSE server in the foreground
./bin/tracer serve --port 18970
```

Preview every view with synthetic multi-agent data (zero personal transcripts read):

```text
http://127.0.0.1:18970/?demo=true
```

### Views
- **Live Session (`/`):** Calm Slate & Cobalt-Blue sticky **Signal Band** (`CLEAR` / `WATCH` / `CLIFF`, `Parent + Subagents = Total` equation, 200K Cliff Fill gauge, Warm Cache & Errors), Turn-by-Turn Context & Cache Profile SVG, clickable **Agent Reconciliation Gate** (inspect Parent or any Subagent in place), **Skill Triggers & Slash Workflows**, **Context Management & Waste** (with the live **Context Cleaning Readiness Banner**, Top Context Consumers, Cold-Miss Breakdown, and Duplicate File-Range Reads), **Tools, Latency & Reliability**, and collapsible **Verifiable Turn Ledger**.
- **Local History (`/history`):** `7D | 30D | All Indexed` window toggle, Daily Spend & Cache Trend chart, clickable Indexed Local Sessions table, Workspaces & Model Tier Mix, plus Cross-Session Top Tools and Skill & Workflow Adoption.
- **Rate Card & Doctor (`/diagnostics`):** Editable 9-tier Gemini 4.0–era local pricing rate card (`pricing.json`), Turn-0 Context Tax Doctor (`/api/audit`), Local Session Budget & Large-File Read Guardrails (`/api/budget`), and Privacy & Math Transparency card.
- **Compact Sidebar HUD (`/hud`):** Zero-overflow ~300px live sidebar widget for the Antigravity IDE Sidecar or narrow panes.

---

## Context Cleaning & Performance Guide

### Why Mid-Session Pruning Hurts KV Cache
Frontier models rely on **prefix-matching KV caches** (discounting cached prompt tokens by **90–95%**). Editing, reordering, or cherry-pick-deleting earlier turns mid-burst breaks the prefix match from that point onward, forcing the model to re-process the entire prompt at full uncached input rates.

Instead of mutating warm prefixes, keep context lean and fast with **5 cache-safe cleaning techniques**:

1. **Ingestion-Time Output Hygiene:** Stop bloat *before* it enters context. Read large files with targeted `StartLine`/`EndLine` ranges, and redirect verbose build/test logs to scratch files (`command > scratch/test.log 2>&1 | tail -n 40`).
2. **Opportunistic Cold-Cache `/compact`:**
   - **Rot / Cliff Risk (`>= 170K` tokens):** Run `/compact` at the next milestone to protect reasoning accuracy and avoid `>200K` surcharges.
   - **Free Cold-Cache Window (`>= 120K` tokens after `>= 5 min` idle):** Your prefix cache already expired during idle time — running `/compact` clears accumulated bloat with **zero extra cache-miss penalty**.
   - **Warm Burst (`100K–169K` tokens with `>= 80%` warm cache):** Keep running; wait for a milestone or idle gap rather than breaking a 95% cache discount mid-burst.
3. **Sub-Agent Isolation:** Offload noisy repo searches, broad audits, and verbose test runs to fresh subagents (`Model: "flash"` for read-only work) so only the concise summary enters the parent session.
4. **Prefix Stability:** Keep system rules, MCP tool schemas, and the active model steady during a work burst — mid-session model switches or rule edits flush the entire prefix cache.
5. **Turn-0 Hygiene:** Run `tracer audit` (or open `/diagnostics`) to keep always-on rules under `20K` tokens and move bulky `SKILL.md` reference tables into on-demand `references/*.md` files.

### Enable Tracer's Cliff Coach & Large-File Read Guard
Both hooks are **opt-in** and run 100% locally via `budgets.json`:

```bash
# Enable pre-200K cliff + cold-cache /compact hints AND large-file read warnings (default 40 KB)
tracer budget set --enable-cliff-warn --enable-bloat-guard --large-file-kb 40

# Optional: also set a local per-session USD warning cap
tracer budget set --max-usd 5.00 --enable-cliff-warn --enable-bloat-guard --large-file-kb 40
```

- **Cliff Coach (`PreInvocation`):** Warns before crossing your cliff threshold and emits a one-time cold-cache `/compact` hint when context is `>= 120K` after `>= 5 min` idle.
- **Large-File Read Guard (`PreToolUse`):** Prompts before unbounded `read_file` / `view_file` calls (missing `StartLine`/`EndLine`) on files above your KB threshold or massive generated files (`package-lock.json`, `yarn.lock`, `*.min.js`, etc.).
- You can also toggle both controls visually under **`/diagnostics` → Local Session Budget Guardrail**.

---

## CLI Reference

| Command | Description |
| :--- | :--- |
| `tracer [status] [options]` | Compact 2-line live session HUD (`--full` scorecard, `--json` JSON, `--global` across workspaces) |
| `tracer watch [--interval 2]` | Live terminal ticker for CLI or tmux panes |
| `tracer overall [-w 7d\|30d\|all]` | Local multi-session history rollup (`--full` breakdown) |
| `tracer open [--hud] [--demo]` | Start/reuse the `127.0.0.1` daemon and open the web console |
| `tracer serve [--port N]` | Run the localhost HTTP/SSE server in the foreground |
| `tracer audit [--cwd <dir>]` | Audit static Turn-0 prompt context tax (rules, plugins, skills, MCP schemas) |
| `tracer pr [--branch <name>] [--markdown]` | Git branch spend attribution and PR-ready Markdown receipt |
| `tracer budget [status\|set\|reset]` | Configure local USD cap (`--max-usd`), Cliff Coach (`--enable-cliff-warn`), and Large-File Guard (`--enable-bloat-guard`, `--large-file-kb`) |
| `tracer pricing [status\|set\|reset]` | View, update (`--tier`, `--input`, `--cache`, `--output`, `--from-file`), or reset local model rates |
| `tracer widget [-o <file.html>]` | Render self-contained inline `<agent-embed>` cost receipt widget |
| `tracer export -f markdown\|csv\|json` | Export sanitized local report (`--scope session\|account`, `-o <file>`) |
| `tracer compare [-b cohort\|<id>]` | Compare a session fairly against its complexity cohort median or another session |
| `tracer restart` | Restart the standalone localhost daemon and refresh the IDE Sidecar |
| `tracer mcp` | Run the stdio JSON-RPC 2.0 MCP server (`tracer://` resources & tools) |
| `tracer hook <EventName>` | Lifecycle hook receiver (`SessionStart`, `PreInvocation`, `PreToolUse`, `PostInvocation`, `Stop`) |
| `tracer version` | Print installed version |

### Environment Variables

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `TRACER_DATA_DIR` | `~/.gemini/antigravity-tracer-data` | Local directory for `pricing.json`, `budgets.json`, `events.jsonl`, and `rollup-index.json` |
| `TRACER_BRAIN_DIRS` | Auto-discovered under `~/.gemini/*/brain` | Colon-separated brain transcript directories |
| `TRACER_PORT` | `18970` | Preferred localhost HTTP/SSE port |
| `TRACER_HOST` | `127.0.0.1` | Loopback bind host (non-loopback hosts are rejected) |
| `TRACER_NO_BROWSER` | `0` | Set to `1` to prevent `tracer open` from launching a browser |

---

## Skills & Antigravity Plugin Setup

Running `./install.sh` builds `bin/tracer-core` and links this repository into `~/.gemini/config/plugins/antigravity-tracer`.

### Included Skills
- **`/tracer`** (`skills/tracer/SKILL.md`) — Quick local telemetry lookup via zero-schema `tracer://` MCP resources or compact CLI JSON.
- **`/tracer-analyze`** (`skills/tracer-analyze/SKILL.md`) — Grounded session spend, cache efficiency, Turn-0 tax, and cache-safe context-cleaning recommendations (also launchable from the **Analyze** button in the UI).
- **`/tracer-pricing`** (`skills/tracer-pricing/SKILL.md`) — Guided local rate-card inspection and updates for `pricing.json`.

### Plugin Manifests
- `plugin.json` — Plugin metadata (`antigravity-tracer`)
- `sidecars/tracer/sidecar.json` — Registers **Tracer HUD** (`/hud` sidebar) and **Tracer Console** (`/` aux pane)
- `mcp_config.json` — Registers the local stdio MCP server (`tracer://session/hud`, `tracer://overall/7d`, `tracer://waterfall/current`, `tracer://audit/context-tax`)
- `hooks.json` — Local lifecycle hooks for workspace/branch attribution, Cliff Coach, and Large-File Read Guard
- `agents/tracer-auditor.md` — Flash-tier auditor subagent for lightweight telemetry checks

---

## Privacy & Accuracy Guarantee

- **Strictly localhost (`127.0.0.1`):** Refuses non-loopback bind addresses and enforces local-origin & `Sec-Fetch-Site` checks on all `POST` endpoints.
- **Zero outbound network calls:** No cloud sync, no analytics beacons, no remote update checks, and no external CDN or font fetches (self-hosted `Source Sans 3` is embedded inside the binary).
- **Sanitized local exports:** `markdown`, `csv`, and `json` exports never include raw user prompts and automatically redact API keys, Bearer tokens, private keys, emails, and home paths.
- **Exact, verifiable math:** Prompt tokens equal verbatim `input_tokens + cache_read_tokens` from disk; unrounded `float64` turn costs are summed before single summary rounding so Live Session, History, CLI, and MCP agree to the fraction of a cent. Measured counters are always separated from `Estimated` byte-ratio breakdowns.

---

## Development & Verification

```bash
make check     # Runs ui-check, go vet, go test -race -count=1 ./..., make build, and plugin validation
make test      # Runs go test -race -count=1 ./...
make build     # Builds bin/tracer-core (invoked via bin/tracer)
```

---

## License

Apache License 2.0 — see [LICENSE](LICENSE).
