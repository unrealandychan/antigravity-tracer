---
name: Antigravity Tracer
description: Signal Band Wayfinder — international concourse signage clarity for local-only AI session cost and 200K cliff auditing.
colors:
  signal-yellow: "#f5c518"
  signal-yellow-hover: "#e5b60e"
  sign-black: "#0b0b0b"
  sign-black-hover: "#23272e"
  signal-ink-muted: "#2d2608"
  cache-teal: "#0f766e"
  cache-teal-dark: "#14b8a6"
  cache-teal-tint: "#e6f6f4"
  cliff-red: "#dc2626"
  cliff-red-ink: "#b91c1c"
  cliff-red-dark: "#f87171"
  cliff-red-tint: "#fee2e2"
  caution-amber: "#9a3412"
  caution-amber-dark: "#fbbf24"
  caution-amber-tint: "#ffedd5"
  nav-surface: "#181a1e"
  nav-border: "#272b33"
  nav-ink: "#f8f9fa"
  nav-ink-muted: "#a1a8b3"
  light-canvas: "#f7f7f5"
  light-card: "#ffffff"
  light-subtle: "#f4f4f0"
  light-hover: "#ecece6"
  light-active: "#fef9c3"
  light-border: "#d8d8d2"
  light-ink-secondary: "#434a54"
  light-ink-muted: "#59616d"
  dark-canvas: "#111315"
  dark-subtle: "#1f2228"
  dark-hover: "#252931"
  dark-active: "#272415"
  dark-border: "#2b303a"
  dark-ink-primary: "#f3f4f6"
  dark-ink-secondary: "#c2c8d1"
  dark-ink-muted: "#9aa2af"
  dark-series-input: "#cbd5e1"
typography:
  display:
    fontFamily: "\"Source Sans 3\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "1.9375rem"
    fontWeight: 800
    lineHeight: 1.05
    letterSpacing: "-0.025em"
    fontFeature: "tnum"
  headline:
    fontFamily: "\"Source Sans 3\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "1.1875rem"
    fontWeight: 800
    lineHeight: 1.18
    letterSpacing: "-0.02em"
  title:
    fontFamily: "\"Source Sans 3\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 700
    lineHeight: 1.3
    letterSpacing: "-0.01em"
  body:
    fontFamily: "\"Source Sans 3\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.45
  label:
    fontFamily: "\"Source Sans 3\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "0.75rem"
    fontWeight: 700
    lineHeight: 1.25
  mono:
    fontFamily: "ui-monospace, \"SFMono-Regular\", \"JetBrains Mono\", Menlo, Consolas, monospace"
    fontSize: "0.75rem"
    fontWeight: 600
    lineHeight: 1.35
    fontFeature: "tnum"
rounded:
  micro: "3px"
  sm: "4px"
  md: "8px"
  full: "50%"
spacing:
  2xs: "4px"
  xs: "8px"
  sm: "12px"
  md: "16px"
  lg: "20px"
  xl: "28px"
components:
  nav-topbar:
    backgroundColor: "{colors.sign-black}"
    textColor: "{colors.nav-ink}"
    height: "48px"
    padding: "0 20px"
  signal-band:
    backgroundColor: "{colors.signal-yellow}"
    textColor: "{colors.sign-black}"
    padding: "13px 20px"
  button-primary:
    backgroundColor: "{colors.sign-black}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
    height: "34px"
    padding: "0 14px"
  button-primary-hover:
    backgroundColor: "{colors.sign-black-hover}"
    textColor: "#ffffff"
  button-secondary:
    backgroundColor: "{colors.light-card}"
    textColor: "{colors.sign-black}"
    rounded: "{rounded.sm}"
    height: "34px"
    padding: "0 14px"
  button-secondary-hover:
    backgroundColor: "{colors.light-hover}"
    textColor: "{colors.sign-black}"
  button-accent:
    backgroundColor: "{colors.signal-yellow}"
    textColor: "{colors.sign-black}"
    rounded: "{rounded.sm}"
    height: "30px"
    padding: "0 9px"
  button-accent-hover:
    backgroundColor: "{colors.signal-yellow-hover}"
    textColor: "{colors.sign-black}"
  control-input:
    backgroundColor: "{colors.light-card}"
    textColor: "{colors.sign-black}"
    rounded: "{rounded.sm}"
    height: "34px"
    padding: "0 10px"
  clearance-pill:
    backgroundColor: "{colors.sign-black}"
    textColor: "{colors.signal-yellow}"
    typography: "{typography.mono}"
    rounded: "{rounded.sm}"
    padding: "2px 8px"
  provenance-tag-measured:
    backgroundColor: "{colors.cache-teal-tint}"
    textColor: "{colors.cache-teal}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    padding: "2px 7px"
  provenance-tag-estimated:
    backgroundColor: "{colors.caution-amber-tint}"
    textColor: "{colors.caution-amber}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    padding: "2px 7px"
  panel:
    backgroundColor: "{colors.light-card}"
    textColor: "{colors.sign-black}"
    rounded: "{rounded.md}"
    padding: "16px 18px"
  gate-row:
    backgroundColor: "{colors.light-subtle}"
    textColor: "{colors.sign-black}"
    rounded: "{rounded.sm}"
    padding: "10px 12px"
  gate-row-selected:
    backgroundColor: "{colors.light-active}"
    textColor: "{colors.sign-black}"
    rounded: "{rounded.sm}"
    padding: "9px 11px"
---

# Design System: Antigravity Tracer

## Overview

**Creative North Star: "The Signal Band Wayfinder"**

Antigravity Tracer applies international airport concourse wayfinding to local-only AI session telemetry and FinOps auditing. Rather than scattering metrics across generic white SaaS cards, the interface pins every critical decision—clearance status, the exact `Parent + Subagents = Total` reconciliation equation, 200K long-context cliff headroom, and warm prompt cache efficiency—into one unmistakable Schiphol-yellow sticky status band directly beneath a permanent Sign-Black navigation bar.

Below that high-visibility wayfinding header, the operational workspace drops into calm, clinical ledger restraint. Matte off-white light surfaces and charcoal dark surfaces share crisp 1px hairlines, 2px structural borders on table headers and active inspection frames, black inset square pictograms with white geometric vectors, and strictly tabular numeric columns. Every asset—including the variable Source Sans 3 typeface and inline vector charts—is self-hosted and embedded locally on `127.0.0.1` with zero external network requests or CDN dependencies.

The system explicitly rejects decorative blur or glassmorphism, pastel gradients, multi-shadow elevation stacks, emoji icons, and eyebrow kickers above headings. Visual authority comes from disciplined color zoning, honest separation between `Measured` transcript counts and `Estimated` attributions, and layout stability under 1-second live SSE updates.

**Key Characteristics:**
- Permanent Sign-Black navigation bar paired with a full-width sticky Schiphol-Yellow Signal Band that communicates clearance (`CLEAR`, `WATCH`, `CLIFF`, `DEMO`) within three seconds.
- Crisp Light (`data-theme="light"`) and Dark (`data-theme="dark"`) operational workspace parity with host IDE theme synchronization.
- Black inset square pictograms with white geometric inline SVG arrows and telemetry emblems, never emoji or icon fonts.
- Self-hosted humanist grotesque sans-serif (`Source Sans 3` variable WOFF2) paired with system monospace and strict `tabular-nums` alignment across every live figure.
- Flat, hairline-bordered operational panels at rest, reserving drop shadows exclusively for fixed-position floating portals.

## Colors

The palette divides cleanly into a high-contrast Sign-Black and Schiphol-Yellow wayfinding band, two strictly semantic telemetry accents (Cache Teal and Cliff Red/Caution Amber), and calm matte Light and Dark operational neutrals.

### Primary
- **Schiphol Signal Yellow** (`#f5c518`, hover `#e5b60e` light / `#eab308` dark): Reserved exclusively for the sticky wayfinding Signal Band, the active navigation tab indicator, the topbar Export button, selected Agent Reconciliation Gate icons, the compact sidebar HUD header, keyboard focus rings, text selection, and dark-mode primary action buttons.
- **Sign Black** (`#0b0b0b`, hover `#23272e`): Permanent ground for the top navigation bar, ink inside the Signal Yellow band, fill for inset square pictograms and clearance pills, primary CTA buttons in Light mode, and 2px structural framing on active selections and table headers.
- **Signal Ink Muted** (`#2d2608`): High-contrast dark olive-brown ink used for secondary labels, denominator units (`/ 200K`), and metadata lines inside the Schiphol-Yellow Signal Band.

### Secondary
- **Cache Teal** (`#0f766e` light / `#14b8a6` dark, light tint `#e6f6f4`, dark status ink `#2dd4bf`): Denotes warm prompt cache prompt bars, cache hit trend lines, Agent Reconciliation Gate share fills, `Measured Tokens` provenance tags, healthy status badges, and inline disclosure links.

### Tertiary
- **Cliff Red** (`#dc2626` chart & fill, `#b91c1c` light ink & critical badge fill, `#f87171` dark, light tint `#fee2e2`): Strictly reserved for the 200K long-context pricing cliff reference line, over-cliff stacked bars, `CLIFF` clearance pills, tool error counters, and critical waste alerts.
- **Caution Amber** (`#9a3412` light, `#fbbf24` dark, light tint `#ffedd5`, dark yellow-band badge `#7c2d12`): Marks pre-cliff warning thresholds (150K–180K), `WATCH` clearance states, `Estimated` byte-ratio provenance tags, custom rate-card overrides, and cold cache or duplicate-read warnings.

### Neutral
- **Navigation Chrome (Shared Light & Dark)**: Dark graphite control surface (`#181a1e`), subtle dark divider (`#272b33`, dark `#262a32`), crisp off-white navigation ink (`#f8f9fa`), and muted steel navigation tab ink (`#a1a8b3`).
- **Light Operational Workspace**: Calm matte off-white canvas (`#f7f7f5`), pure white flat panels (`#ffffff`), warm stone subtle insets (`#f4f4f0`), interactive hover wash (`#ecece6`), pale yellow active selection tint (`#fef9c3`), 1px hairline border (`#d8d8d2`), slate secondary ink (`#434a54`), and muted helper ink (`#59616d`).
- **Dark Operational Workspace**: Deep charcoal canvas (`#111315`, also reused as uncached input bar fill in Light mode), raised graphite panels (`#181a1e`), inset row surface (`#1f2228`), interactive hover wash (`#252931`), muted warm-black active selection tint (`#272415`), 1px hairline border (`#2b303a`), crisp primary ink (`#f3f4f6`), cool secondary ink (`#c2c8d1`), muted axis ink (`#9aa2af`), and pale slate uncached input series (`#cbd5e1`).

### Named Rules
**The Signal Band Reserve Rule.** Schiphol Signal Yellow (`#f5c518`) never fills body panels, chart bars, or generic cards; it is strictly reserved for wayfinding bands, active state markers, focus rings, and primary accent triggers so its glare retains immediate operational urgency.

**The Semantic Series Rule.** Teal always means cached efficiency or verified measurements, Red always means 200K cliff breach or tool errors, and Amber always means warning thresholds or estimated heuristics; never swap these hues across views or themes.

## Typography

**Display Font:** Source Sans 3 (self-hosted variable WOFF2, weights 200–900, fallback `-apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`)
**Body Font:** Source Sans 3 (with `-apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`)
**Label/Mono Font:** System Monospace (`ui-monospace, "SFMono-Regular", "JetBrains Mono", Menlo, Consolas, monospace`)

**Character:** Humanist grotesque clarity inspired by European transit signage—open apertures and confident extrabold weights make monumental KPI figures instantly readable at a glance, while tabular monospace grounds every token count, USD figure, and model identifier in auditable column alignment.

### Hierarchy
- **Display** (`800`, `1.9375rem` / `31px`, line-height `1.05`, tracking `-0.025em`, `tabular-nums`): Monumental headline KPI figures inside the sticky Signal Band (Reconciled Cost, 200K Cliff Fill, Warm Cache %), scaling cleanly to `28px` for Turn-0 Doctor overhead and `24px` in the compact `/hud` sidebar.
- **Headline** (`800`, `1.1875rem` / `19px`, line-height `1.18`, tracking `-0.02em`): Active session title and view headings inside the Signal Band, plus `18px` empty-state headings.
- **Title** (`700`, `0.9375rem` / `15px`, line-height `1.3`, tracking `-0.01em`): Operational panel headers (`Turn-by-Turn Context & Cache Profile`, `Agent Reconciliation Gate`, `Verifiable Turn Ledger`), paired with `14px` brand wordmark and `13px` subpanel titles.
- **Body** (`400`, `0.875rem` / `14px`, line-height `1.45`, empty-state measure capped at `68ch`): Base UI prose, privacy attestations, and panel descriptions; dense operational controls, nav tabs, gate names, and table cells sit at `13px` (weights `500`–`700`).
- **Label** (`700`, `0.75rem` / `12px`, line-height `1.25`): Strict `12px` minimum HTML type floor across all Signal Band labels, table column headers, badges, provenance tags, form field labels, and muted helper copy.
- **Mono** (`600`, `0.75rem` / `12px`, line-height `1.35`, `tabular-nums`): Exact reconciliation equations, live freshness pill, clearance badges (`CLEAR`, `WATCH`, `CLIFF`, `letter-spacing: 0.04em`), rate-card inputs, model identifiers, and every numeric table cell.

### Named Rules
**The Tabular Lock Rule.** Every live counter, cost figure, percentage, table numeric column, and 1-second freshness clock uses `font-variant-numeric: tabular-nums` so numbers align vertically and never jitter horizontally during SSE ticks.

**The 12px Floor Rule.** No HTML label, badge, table header, or metadata string drops below `12px` (`0.75rem`), ensuring immediate legibility in both desktop browsers and `300px` IDE sidecar panes.

## Layout

Antigravity Tracer organizes telemetry into a three-tier vertical stack capped at `1380px` max-width with `20px` horizontal gutters and a `16px` grid rhythm:

1. **Primary Navigation Bar (`48px` sticky)**: Single-row Sign-Black bar keeping brand identity, the `Local Only` provenance pill, and 3 route tabs (`Live Session`, `History`, `Rate Card & Doctor`) on the left, with fixed-width live freshness pill (`min-width: 142px`), session picker (`152px`), utility toggles (`Auto-follow`, `Demo`, `Tips`, theme toggle), and Signal Yellow `Export` trigger on the right.
2. **Sticky Signal Band (pinned at `top: 48px`)**: Full-width Schiphol-Yellow band divided by subtle vertical rules (`rgba(11, 11, 11, 0.22)`) into 4 unequal desktop columns (`minmax(360px, 1.75fr) minmax(195px, 0.98fr) minmax(220px, 1.05fr) minmax(185px, 0.92fr)`).
3. **Operational Workspace (`20px` top, `44px` bottom padding)**: Live Session uses an asymmetric 2-column grid (`minmax(0, 1.52fr) minmax(340px, 1fr)`, `16px` gap) pairing the turn timeline, collapsible turn ledger, and model breakdown on the left with the interactive Agent Reconciliation Gate, estimated context breakdown, and tools table on the right. History and Diagnostics use full-width primary panels above balanced `2-column` grids (`repeat(2, minmax(0, 1fr))`).

**Responsive & Compact Sidecar Behavior:**
- **`≤ 1180px`**: Topbar wraps gracefully; Signal Band unsticks (`position: static`) and shifts to a 2-column grid with the session identity cell spanning the full top row.
- **`≤ 960px`**: Asymmetric Live Session workspace and 2-column reference grids stack into a single vertical column.
- **`≤ 840px`**: Topbar tabs and utility controls stack cleanly; Signal Band and Doctor mini-grids collapse to 1 column.
- **`≤ 520px`**: Padding tightens (`14px 12px`), Agent Reconciliation Gate drops its right directional arrow to preserve text room, and wide ledger tables display an inline horizontal scroll cue.
- **Compact Sidebar HUD (`/hud`, `~300px`)**: Hides the full topbar and desktop Signal Band in favor of a zero-overflow vertical stack: a `44px` Sign-Black mini-bar, a dedicated Schiphol-Yellow clearance & 200K fill band, a tight 3-column KPI tile row (`Total USD`, `Cache %`, `Turns`), a single-line reconciliation summary, top alert box, and a full-width `Open Full Console` action.

## Elevation & Depth

Antigravity Tracer is flat by default. All operational panels, table containers, inset Agent Reconciliation Gate rows, and compact HUD tiles carry zero drop shadows at rest. Depth and hierarchy come instead from architectural contrast: the dark Sign-Black topbar anchors the viewport, the Signal-Yellow band projects forward through high luminance and a crisp `2px solid` bottom rule, and operational panels separate from the matte canvas via `1px solid` hairlines (`#d8d8d2` light / `#2b303a` dark). Selected inspection states use a `2px solid` strong border (`#0b0b0b` light / `#f5c518` dark) paired with a subtle tinted wash rather than lifted shadows.

Only floating fixed-position portals that escape overflow clipping (the sanitized Export popover menu and the hover/focus metric glossary tooltip) carry shadows.

### Shadow Vocabulary
- **Overlay Portal — Light** (`box-shadow: 0 10px 28px rgba(11, 11, 11, 0.18), 0 2px 6px rgba(11, 11, 11, 0.1)`): Applied strictly to fixed-position floating menus and metric glossary tooltips on the Light theme.
- **Overlay Portal — Dark** (`box-shadow: 0 14px 36px rgba(0, 0, 0, 0.52), 0 3px 10px rgba(0, 0, 0, 0.34)`): Deeper ambient separation for fixed-position floating menus and metric glossary tooltips on the Dark theme.

### Named Rules
**The Flat-Workspace Rule.** Operational panels, KPI bands, tables, and interactive rows never use `box-shadow` at rest or on hover; borders (`1px` subtle, `2px` strong) and tonal surface shifts do all structural work.

## Shapes

The form language is architectural and crisp, evoking machined airport signage panels rather than soft consumer pills:
- **Micro corners (`3px`)**: Progress tracks, 200K cliff meter rails, segmented tab pills, stacked attribution strips, and compact inline table flag chips (`>200K`, `Checkpoint`, `Cold`).
- **Control & badge corners (`4px`)**: Every button, text input, rate-card field, dropdown select, inset square pictogram box (`22px`, `28px`, `40px`), clearance badge, provenance tag, Agent Reconciliation Gate row, and compact HUD tile.
- **Container corners (`8px`)**: Primary operational panels, inspected-subagent banners, empty-state panels, and floating overlay portals.
- **Circular indicators (`50%`)**: Exclusively `7px`–`8px` status and severity dots (`Live`, `Demo`, `Reconnecting`, waste alert dots).
- **Structural borders**: `1px solid` hairlines enclose panels and rows; `2px solid` heavy ink rules mark the bottom edge of the Signal Band, table headers (`thead th`), reconciled table footers (`tfoot td`), empty-state frames, and active subagent selection borders.

## Components

Every component pairs tactile border crispness with immediate keyboard and hover feedback (`120ms`–`150ms ease` transitions, `220ms cubic-bezier(0.22, 1, 0.36, 1)` on progress fills, collapsing to `0.01ms` under `prefers-reduced-motion: reduce`), and every interactive element exposes a `2px solid #f5c518` focus ring with `2px` offset.

### Buttons
Decisive, low-radius operational triggers with crisp borders and zero drop shadows.
- **Shape:** Crisp rectangular controls (`4px` radius, `34px` standard height, `28px` small variant, `30px` topbar utility controls).
- **Primary:** Sign-Black fill (`#0b0b0b`) with pure white text in Light mode; Schiphol Signal Yellow fill (`#f5c518`) with Sign-Black text in Dark mode (`padding: 0 14px`, `13px`, weight `700`).
- **Hover / Focus:** Smooth `150ms ease` background shift (`#23272e` light / `#e5b60e` dark) and `2px solid #f5c518` `:focus-visible` outline (`outline-offset: 2px`).
- **Secondary & Utility:** Flat card-background fill (`#ffffff` light / `#181a1e` dark) with `1px solid` subtle border shifting to strong ink border and hover surface on hover. Topbar utility buttons use `#181a1e` fill on Sign-Black with a `#272b33` border, toggling to yellow-bordered `#26220e` with `#f5c518` text when active (`Auto-follow`, `Tips`, `Demo`).
- **Accent (Topbar Export):** Schiphol Signal Yellow fill (`#f5c518`) with Sign-Black text (`#0b0b0b`) and inline download vector icon (`30px` height, `padding: 0 9px`).

### Chips
Compact, rectangular provenance and clearance tags that carry data honesty without pill bloat.
- **Style:** `4px` radius (`3px` for dense table flags), `12px` bold type (`padding: 2px 7px` or `2px 8px`).
- **Clearance Badges:** Monospace uppercase codes inside the Signal Band—Sign-Black fill with Signal Yellow text for `CLEAR` / `DEMO` / `ARCHIVE` / `DIAGNOSTICS`, deep amber (`#7c2d12`) with white text for `WATCH`, and crimson (`#b91c1c`) with white text for `CLIFF`.
- **Provenance Tags:** Semantic tinted fills distinguishing `Measured Tokens` (`#e6f6f4` / `#0f766e` light) from `Estimated · Byte Ratio` (`#ffedd5` / `#9a3412` light), alongside neutral `1px`-bordered count badges (`0 turns`, `100%`).

### Cards / Containers
Calm, flat ledger containers designed to keep dense tables and charts scannable.
- **Corner Style:** Clean architectural corners (`8px` radius).
- **Background:** Pure white (`#ffffff`) on Light canvas; raised graphite (`#181a1e`) on Dark canvas.
- **Shadow Strategy:** Strictly flat (`box-shadow: none`), matching the Flat-Workspace Rule.
- **Border:** `1px solid` hairline (`#d8d8d2` light / `#2b303a` dark); empty-state and active subagent inspection banners escalate to `2px solid` strong border (`#0b0b0b` light / `#f5c518` dark).
- **Internal Padding:** `16px 18px` desktop (`14px 12px` on `≤ 520px`), with `12px` header bottom spacing.

### Inputs / Fields
Structured local configuration fields built for keyboard entry and tabular numerical alignment.
- **Style:** `4px` radius, `1px solid` subtle border, `34px` height (`padding: 0 10px`) for search and budget inputs; compact `92px × 30px` right-aligned monospace fields (`#f4f4f0` / `#1f2228` fill) for USD-per-1M rate-card cells.
- **Focus:** Border shifts to primary ink on `:focus`, paired with the global `2px solid #f5c518` `:focus-visible` outline (`outline-offset: 2px`).
- **Select & Segmented Controls:** Topbar session select uses dark graphite (`#181a1e`, `30px` height, `152px` width); History time-window switcher wraps `7D`, `30D`, and `All Indexed` inside a `4px`-padded `1px`-bordered tray with primary-accent active button fill.

### Navigation
Permanent high-contrast Sign-Black rail keeping route context and live stream controls pinned above every view.
- **Style & Typography:** `48px` sticky bar (`#0b0b0b`, `1px solid #272b33` bottom rule). Brand lockup pairs the `24px` geometric waveform emblem (`4px` radius), `14px` bold title, and dark-teal `Local Only` badge (`#1a2e2a` fill, `#5eead4` text).
- **Default / Hover / Active States:** Route tabs (`13px`, weight `500`) render in muted steel (`#a1a8b3`), brighten to `#f8f9fa` on hover, and lock to bold (`700`) Signal Yellow (`#f5c518`) with a flush `3px solid #f5c518` bottom indicator when active.
- **Mobile Treatment:** Wraps into stacked rows below `1180px` and full-width tab + utility rows below `840px` without clipping controls.

### Signal Band & 200K Cliff Gauge
Signature sticky wayfinding banner spanning `100%` width below the topbar (`#f5c518`, `2px solid #0b0b0b` bottom rule).
- **Identity Cell:** Combines a `28px × 28px` Sign-Black inset square pictogram (white directional arrow), uppercase monospace clearance badge, `19px` extrabold session heading, monospace `Parent + Subagents = Total` equation, and active model/workspace metadata.
- **200K Cliff Progress Track:** `7px` rounded (`3px`) recessed bar (`rgba(11, 11, 11, 0.2)` on yellow, subtle surface with `1px` border on operational panels) with vertical `2px` threshold ticks at `75%` (`150K` warning) and `90%` (`180K` critical). Fill animates smoothly over `220ms` (`cubic-bezier(0.22, 1, 0.36, 1)`), shifting from Sign-Black (or Cache Teal on panels) to Caution Amber (`#9a3412`) and Cliff Red (`#dc2626`).

### Agent Reconciliation Gate
Signature interactive drill-down list reconciling `100%` of session spend across Parent and recursive Subagent rows.
- **Row Anatomy:** Full-width clickable button (`4px` radius, `10px 12px` padding) structured as a 4-track grid: `24px` inset square icon box, agent name + optional `>200K` flag + monospace turn/peak/cache line + `5px` proportional share track, right-aligned tabular USD cost and percentage share, and an edge-locked `16px` right directional arrow. Nested subagents indent `16px` (`10px` on narrow screens).
- **Selected State:** Clicking any row switches the adjacent Turn-by-Turn Context Profile and Verifiable Turn Ledger in place, highlighting the selected row with a `2px solid` strong border (`#0b0b0b` light / `#f5c518` dark), tinted active surface (`#fef9c3` light / `#272415` dark), inverted Signal-Yellow icon box, and an inline inspection banner with a one-click `Return to Parent Session` trigger.
- **Reconciled Footer:** Anchored by a `2px solid` top border summarizing exact total turns and `100.0%` reconciled USD.

## Do's and Don'ts

### Do:
- **Do** keep Schiphol Signal Yellow (`#f5c518`) strictly scoped to the sticky Signal Band, compact `/hud` clearance header, active navigation/selection accents, Export CTA, and keyboard focus rings.
- **Do** pair every numeric figure, token count, USD cell, and 1-second freshness timer with `tabular-nums` and fixed-width containers where live updates occur (`min-width: 142px` on the live status pill) so SSE ticks cause zero layout shift.
- **Do** label data provenance explicitly on every analytical surface (`Measured Tokens` in Cache Teal versus `Estimated · Byte Ratio` in Caution Amber) and maintain `Parent + Subagents = Total` reconciliation to `100.0%`.
- **Do** serve every typeface (`Source Sans 3` variable WOFF2), emblem, and inline SVG chart locally from embedded assets on `127.0.0.1` with full Light and Dark theme parity and WCAG AA contrast.
- **Do** preserve open disclosures, inspected subagent selection, scroll position, and dirty rate-card or budget form inputs across 1-second live SSE updates.

### Don't:
- **Don't** apply drop shadows to operational panels, KPI cells, tables, or Agent Reconciliation Gate rows; shadows belong strictly to fixed-position floating overlays (`--shadow-overlay`).
- **Don't** introduce external CDNs, remote font stylesheets, outbound telemetry beacons, glassmorphism/backdrop blurs, decorative gradients, eyebrow kickers above headings, or unicode emojis in place of inline geometric SVG pictograms.
- **Don't** drop HTML labels, badges, or table headers below the `12px` floor or allow horizontal overflow inside the `300px` compact `/hud` sidebar.
- **Don't** repurpose Cliff Red (`#dc2626` / `#b91c1c`) or Cache Teal (`#0f766e` / `#14b8a6`) for generic branding or non-semantic decoration.
