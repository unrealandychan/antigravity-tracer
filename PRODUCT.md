# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Software engineers, technical leads, and client engineering teams running local Antigravity coding agent sessions who want transparent, real-time visibility into context window consumption, prompt cache efficiency, and session spend directly on their workstation.

## Product Purpose

Antigravity Tracer is a 100% local-only telemetry HUD and FinOps diagnostics console for Antigravity agent sessions. It reads local session transcripts directly from disk on `127.0.0.1`, computes deterministic per-turn token and USD cost ledgers, surfaces 200K long-context cliff risks and prompt cache efficiency in real time, and lets engineers verify every number or export sanitized local summaries with zero cloud egress.

Success means an engineer or client evaluator can open the HUD at any moment—in a full desktop browser or a 300px IDE sidecar pane—and within three seconds know:
1. How close the active session is to the 200K long-context pricing cliff.
2. Whether prompt caching is warm and how much USD it is saving.
3. Exact session spend, model tier, and pricing confidence (`Exact` vs `~Est`).
4. Which tools, duplicate reads, or Turn-0 rules/skills/MCP schemas are driving context bloat.

## Positioning

Unlike cloud-hosted LLM observability suites or enterprise fleet collectors that require API proxies, remote databases, or telemetry shipping, Antigravity Tracer runs strictly offline on loopback (`127.0.0.1`) with zero external network calls, zero CDN dependencies, and a verifiable turn-by-turn ledger computed straight from local transcripts.

## Operating Context

- **Primary workspace**: Local developer workstation running the `tracer` Go binary (`127.0.0.1`), viewed either in a desktop browser (`1280×800`+) or embedded inside the Antigravity IDE Sidecar AuxPane (`300px–360px` wide).
- **Lighting conditions**: Used continuously across bright office/daylight (Light theme) and dim developer IDE environments (Dark theme); requires seamless parity across both modes and live theme synchronization with the host IDE via `postMessage`.
- **Client walkthroughs**: Supports an instant `?demo=true` synthetic demonstration mode so teams can explore realistic multi-turn sessions, subagents, cache dynamics, and rate-card recalculations without exposing personal local transcripts.

## Capabilities and Constraints

- **3-View Console + Compact Sidebar HUD**:
  - **Live Session (`/`)**: 4-KPI executive strip, turn-by-turn cached vs. uncached context timeline with 200K cliff marker, context breakdown & waste signals, tool & subagent rollup, and collapsible verifiable turn ledger.
  - **History (`/history`)**: 7D / 30D / All local spend summaries, daily spend & cache trend chart, clickable local sessions table, workspace breakdown, and model tier mix.
  - **Rate Card & Doctor (`/diagnostics`)**: Editable local pricing rate card (`flash-lite`, `flash`, `balanced-medium`, `pro`) with instant recalculation and default reset, Turn-0 Context Tax Doctor (rules, skills, plugins, MCP schemas vs. 20K budget), local session budget guardrail, and local privacy/accuracy attestation.
  - **Compact Sidebar HUD (`/hud` or `?compact=1`)**: Zero-overflow `300px` live glance view with 200K fill gauge, 3 tight KPI tiles, top alert/action line, and one-click link to the full console.
- **Technical constraints**:
  - Pure vanilla HTML, CSS, and JavaScript embedded into the Go binary via `ui/embed.go`.
  - Zero external CDNs, zero external font fetches, zero third-party runtime scripts (100% offline-ready).
  - Real-time Server-Sent Events (`/api/stream`) with graceful auto-reconnect, live 1-second relative freshness clock (`Updated Xs ago`), zero layout shift, and preservation of open disclosures, scroll position, and active form inputs.
  - Strict local privacy: sanitized Markdown/JSON/CSV exports via `/api/export` with automatic redaction and zero raw prompt leakage.

## Brand Commitments

- **Product Name**: Antigravity Tracer (`Local Only` provenance badge).
- **Voice**: Precision instrument—calm, factual, verifiable, plain-English explanations for every metric (`Why it matters: ...`), zero hype or enterprise jargon.
- **Visual Assets**: Minimal geometric telemetry waveform emblem (`ui/logo.svg`, `assets/logo.svg`).

## Evidence on Hand

- Live local transcript parser and deterministic Go pricing/analytics engine exposed via `/api/pulse`, `/api/overall`, `/api/pricing`, `/api/audit`, `/api/budget`, `/api/export`, and `/api/stream`.
- Deterministic synthetic demo dataset (`?demo=true`) built into the backend for safe client walkthroughs and visual QA.
- Inferred assumptions (derived from the project specification): Target browser support is modern Chromium/Firefox/Safari and Antigravity IDE webview; no user accounts, cloud sync, or multi-user authentication exist by design.

## Product Principles

1. **Verifiable over opaque**: Every headline KPI traces directly to an auditable turn-by-turn token and cost ledger with explicit `Exact` vs `~Est` confidence.
2. **Local privacy by architecture**: Zero outbound requests, zero external assets, and explicit on-screen local-only provenance.
3. **Calm operational clarity**: Prioritize scanability, tabular numeric alignment, and progressive disclosure over decorative chrome or sprawling navigation.
4. **Live without disruption**: Continuous SSE updates keep telemetry fresh to the second without shifting layout, resetting scroll, or clobbering user input.

## Accessibility & Inclusion

- WCAG AA contrast (≥4.5:1 body text, ≥3:1 large text and UI indicators) across both Light and Dark themes.
- Full keyboard navigation, visible focus rings, semantic landmarks, ARIA attributes for live regions and tabs, and plain-English metric glossary tooltips with an explicit Tips toggle.
