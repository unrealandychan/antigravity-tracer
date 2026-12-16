---
version: 1
slug: "ui-index-html"
primary_target: "ui/index.html"
related_targets: ["ui/app.js","ui/styles.css"]
---

# Surface Brief — Antigravity Tracer Local HUD

- **Scope:** Full 3-view local web console (`/` Live Session, `/history` Local History, `/diagnostics` Rate Card & Doctor) and compact IDE sidebar (`/hud`, `~300px`).
- **Visitor mode:** Operate
- **Audience & job:** Software engineers, technical leads, and client evaluators auditing live local Antigravity sessions on `127.0.0.1`. Within three seconds they must reconcile exact measured tokens, `Parent + Subagents = Total` spend, `200K` cliff headroom across the whole agent tree, and warm cache efficiency, then drill into any subagent or turn ledger on demand.
- **Constraints:** 100% local-only zero-egress (`127.0.0.1`), pure embedded vanilla HTML/CSS/JS via `ui/embed.go`, zero external CDNs or font fetches, 1s SSE live streaming with zero layout shift, Light & Dark theme parity + Sidecar `postMessage` sync, zero horizontal overflow at `300px` (`/hud`) and `1280px+`.

## Direction contract

- **THESIS:** Antigravity Tracer owns the **Signal Band Wayfinder**—an international airport concourse wayfinding grammar applied to local AI cost auditing, refusing the generic white-card SaaS observability template by pinning live session clearance, reconciled `Parent + Subagents = Total` spend, and `200K` cliff headroom into one unmistakable Schiphol-yellow sticky status band above a calm, clinical ledger workspace.
- **OWN-WORLD:** Sign-black (`#0B0B0B` / `#111315`) primary navigation bar with yellow active indicator; Schiphol yellow (`#F5C518`) strictly reserved for the sticky wayfinding status band, active agent indicators, and compact `/hud` clearance header; black inset square pictograms with crisp white geometric SVG icons and edge-locked directional arrows; calm matte off-white (`#F7F7F5` / `#FFFFFF`) Light workspace and charcoal (`#111315` / `#181A1E`) Dark workspace separated by 1px hairline rules; deep teal (`#0F766E` / `#14B8A6`) for cached prompt savings, signal red (`#DC2626` / `#EF4444`) strictly for the `200K` cliff and tool errors, humanist grotesque sans + tabular lining figures.
- **STORY:** The visitor lands on Live Session, immediately sees whether the session is CLEAR, WATCH, or CLIFF and reads the exact equation `Parent + Subagents = Total`, distinguishes `Measured` transcript tokens from `Rate Card` USD estimates at a glance, clicks any row in the **Agent Reconciliation Gate** to inspect that exact agent's turn timeline and verifiable turn ledger in place, and jumps cleanly to History or Rate Card & Doctor without losing live 1s SSE tracking.
- **FIRST VIEWPORT:** A `48px` Sign-Black top navigation bar (`Antigravity Tracer`, `Local Only`, 3 tabs `Live Session | History | Rate Card & Doctor`, live `● Live · Xs ago` pill, Session Picker, `Auto-follow`, `Demo`, `Tips`, Theme toggle, `Export`) sits flush above the full-width sticky Schiphol-Yellow **Signal Band** (4 ruled columns: clearance badge + session title + reconciliation equation; monumental Reconciled Cost with rate-card badge; monumental 200K Cliff Fill with peak subagent note; monumental Warm Cache % with tool/error count). Immediately below, a 2-column operational workspace (`1.55fr / 1fr`) pairs the Turn-by-Turn Context & Cache Profile + collapsible verifiable Turn Ledger on the left with the interactive **Agent Reconciliation Gate** (Parent + clickable Subagent rows totaling 100% of session cost) and clearly labeled `Estimated` Context Breakdown & Waste Signals on the right.
- **FORM:** Signal Band Wayfinder (`wayfinding-cartography-signage-terminal-yellow-wayfinding`), competitive challenger selected by the user from the direction roll (`seed:5ce4d439461b00dc`), code-led build anchored to `.impeccable/mocks/decision/challenger-wayfinding.html` and calibrated against the Schiphol Wayfinding QUALITY BAR board. Signature interaction: clicking Parent or any Subagent in the Agent Reconciliation Gate switches the active timeline and turn ledger in place with crisp black-framed active highlighting and edge-locked directional arrows, plus instant rate-card recalculation across every USD figure.
- **FINISH:** unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
