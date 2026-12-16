# Antigravity Tracer

**100% local-only, zero-dependency Go live telemetry HUD, session cost tracer, and Turn-0 context doctor for Antigravity.**

Antigravity Tracer reads your local conversation transcripts on disk (`~/.gemini/antigravity/brain/`) and streams live context fill, prefix-cache hit rates, token counts, subagent rollups, and deterministic USD cost estimates over `http://127.0.0.1:18970`.

> **Architecture Deep-Dive:** See [docs/SYSTEM_DESIGN.md](docs/SYSTEM_DESIGN.md) for the complete system design, data-flow diagrams, token accounting semantics, subagent/swarm DAG reconciliation, caching model, and security boundary.

---

## Privacy & Zero-Egress Guarantee

- **Strictly localhost (`127.0.0.1`)**: The server refuses non-loopback bind addresses and enforces local-origin & `Sec-Fetch-Site` protections on mutating endpoints.
- **Zero outbound network calls**: No cloud sync, no telemetry beacons, no remote update checks, and no external CDN or web-font fetches in the embedded UI.
- **Sanitized local exports**: `markdown`, `csv`, and `json` exports never include raw user prompts and automatically redact API keys, Bearer tokens, private keys, email addresses, and local home directory paths.
- **Local storage only**: All state (`pricing.json`, `budgets.json`, `rollup-index.json`, `events.jsonl`) stays inside `~/.gemini/antigravity-tracer-data` (configurable via `TRACER_DATA_DIR`).

---

## Accuracy Methodology

- **Exact token accounting**: Prompt tokens equal `input_tokens + cache_read_tokens` per generation (verified against Antigravity `transcript_full.jsonl` logs). Compaction `CHECKPOINT` records that carry real LLM token usage are billed and shown in the Turn Ledger.
- **Modern model classification with explicit provenance**:
  - `flash-lite`: `flash-lite`, `flash_lite`, `lite`, `mini`, `nano`
  - `flash`: `flash`, `haiku` (evaluated before effort suffixes like `-medium`/`-high` so `gemini-3.8-flash-medium` stays in `flash`)
  - `balanced-medium`: `balanced`, or standalone `medium`
  - `pro`: `pro`, `ultra`, `neon`, `frontier`, `opus`, `sonnet`, `gpt-5`, `gpt-4o`, `o1`, `o3`, `o4`
  - Unrecognized or `"auto"` / `"inherit"` model strings default to the `flash` floor and are transparently stamped `pricingConfidence: "estimated_auto"` (never silently labeled `"exact"`).
- **Warm cache purity**: Turn 1 and the first generation immediately following a compaction (`CHECKPOINT` or >35% prompt drop) are excluded from Warm Cache Hit % so cold starts do not distort steady-state cache efficiency.
- **Recursive subagent & swarm rollup**: Discovers both `invoke_subagent` (`conversationId`) and swarm worker (`conversation_id`) children without double-counting, rolling up tokens and USD cost into the parent session.
- **Zero-drift math**: Unrounded float64 turn costs are summed before rounding once at the session summary, guaranteeing exact parity between `/api/pulse` and `/api/overall`.
- **1-second live SSE updates**: `/api/stream` checks file `mtime + size` across active parent/subagent transcripts, `pricing.json`, `events.jsonl`, and `budgets.json` every second and pushes updates immediately with `serverTimeMs`, `transcriptMtimeMs`, and `freshness` metadata plus 5-second keepalive heartbeats.

---

## Quickstart

### Prerequisites
- Go `>= 1.22`

### Build & Run Locally

```bash
# Build the binary and install plugin/CLI symlinks locally
./install.sh

# Or build directly with Make
make build

# Inspect the active session in your terminal
./bin/tracer status

# Launch the localhost 3-view HUD + compact sidebar
./bin/tracer open
# Or run in the foreground on a custom local port
./bin/tracer serve --port 18970
```

Preview the interactive walkthrough without local transcripts using Demo Mode:

```text
http://127.0.0.1:18970/?demo=true
```

### Views
- **Live Session** (`/`): Sticky Schiphol-Yellow **Signal Band** (Clearance status, `Parent + Subagents = Total` reconciliation equation, 200K Cliff Fill, Warm Cache & Errors), Turn-by-Turn Context & Cache Profile SVG, clickable **Agent Reconciliation Gate** (inspect Parent or any Subagent in place), Measured Tokens by Model, Estimated Context Breakdown & Waste Signals, Tools & Reliability, and collapsible Verifiable Turn Ledger.
- **Local History** (`/history`): `7D | 30D | All Indexed` window toggle, reconciled summary Signal Band, Daily Spend & Cache Trend chart, clickable Indexed Local Sessions table, and Workspaces / Model Tier mix.
- **Rate Card & Doctor** (`/diagnostics`): Editable local Gemini 4.0–era 9-tier pricing rate card (`GET/POST /api/pricing`, `POST /api/pricing/reset`, `tracer pricing`, `/tracer-pricing` skill), Turn-0 Context Tax Doctor (`/api/audit`), local session budget guardrail (`/api/budget`), and privacy/accuracy verification card.
- **Compact Sidebar HUD** (`/hud`): Zero-overflow ~300px live sidebar widget for Antigravity Sidecar or narrow panes.

---

## CLI Reference

| Command | Description |
| :--- | :--- |
| `tracer [status] [options]` | Print compact 2-line live session HUD (`--full` for full scorecard, `--json` for JSON, `--global` across workspaces) |
| `tracer watch [--interval 2]` | Live terminal ticker for CLI or tmux panes |
| `tracer overall [-w 7d\|30d\|all]` | Local multi-session history rollup (`--full` for full breakdown) |
| `tracer open [--hud] [--demo]` | Start/reuse the `127.0.0.1` daemon and open the dashboard |
| `tracer serve [--port N]` | Run the localhost HTTP/SSE server in the foreground |
| `tracer audit [--cwd <dir>]` | Audit static Turn-0 prompt context tax (rules, plugins, skills, MCP schemas) |
| `tracer pr [--branch <name>] [--markdown]` | Git branch spend attribution and PR-ready Markdown receipt |
| `tracer budget [status\|set\|reset]` | Configure optional local session USD cap (`--max-usd`) and >200K cliff warning |
| `tracer pricing [status\|set\|reset]` | View, update (`--tier`, `--input`, `--cache`, `--output`, `--from-file`), or reset local model pricing rates |
| `tracer widget [-o <file.html>]` | Render self-contained inline `<agent-embed>` cost receipt widget |
| `tracer export -f markdown\|csv\|json` | Export sanitized local report (`--scope session\|account`, `-o <file>`) |
| `tracer compare [-b cohort\|<id>]` | Compare a session fairly against its complexity cohort median or Session B |
| `tracer restart` | Restart the standalone localhost daemon and refresh the IDE Sidecar |
| `tracer mcp` | Run the stdio JSON-RPC 2.0 MCP server (`tracer://` resources & tools) |
| `tracer hook <EventName>` | Lifecycle hook receiver (`SessionStart`, `PreInvocation`, `PreToolUse`, `PostInvocation`, `Stop`) |
| `tracer version` | Print installed version |

### Environment Variables

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `TRACER_DATA_DIR` | `~/.gemini/antigravity-tracer-data` | Directory for local pricing overrides, budgets, events, and rollup index |
| `TRACER_BRAIN_DIRS` | Auto-discovered under `~/.gemini/*/brain` | Colon-separated brain transcript directories |
| `TRACER_PORT` | `18970` | Preferred localhost HTTP/SSE port |
| `TRACER_HOST` | `127.0.0.1` | Loopback bind host (non-loopback hosts are rejected) |
| `TRACER_NO_BROWSER` | `0` | Set to `1` to prevent `tracer open` from launching a browser |

---

## Antigravity Plugin & Sidecar Setup

Running `./install.sh` builds `bin/tracer-core` (invoked via the `bin/tracer` POSIX launcher) and links this repository into `~/.gemini/config/plugins/antigravity-tracer`.

The plugin ships ready-to-use manifests:
- `plugin.json` — Plugin metadata (`antigravity-tracer`)
- `sidecars/tracer/sidecar.json` — Registers **Tracer HUD** (`/hud` sidebar) and **Tracer Console** (`/` aux pane)
- `mcp_config.json` — Registers the local stdio MCP server (`tracer://session/hud`, `tracer://overall/7d`, `tracer://waterfall/current`, `tracer://audit/context-tax`)
- `hooks.json` — Local lifecycle hooks for workspace/branch attribution and optional budget/cliff warnings
- `skills/tracer/SKILL.md`, `skills/tracer-analyze/SKILL.md`, `skills/tracer-pricing/SKILL.md` & `agents/tracer-auditor.md` — Local telemetry skill, analysis & recommendations skill (`/tracer-analyze`, also triggerable from the UI), pricing rate-card updater skill (`/tracer-pricing`), and Flash-tier auditor agent

---

## Development & Verification

```bash
make vet
make test      # Runs go test -race -count=1 ./...
make build     # Builds bin/tracer-core (invoked via bin/tracer)
```

---

## License

Apache License 2.0 — see [LICENSE](LICENSE).
