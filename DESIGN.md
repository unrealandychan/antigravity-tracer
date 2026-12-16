---
name: Antigravity Tracer
description: Precision local-only telemetry HUD and FinOps diagnostics console (Operate mode, Light & Dark parity).
colors:
  dark-ground: "#0b1018"
  dark-topbar: "#0f1622"
  dark-card: "#111927"
  dark-subtle: "#162132"
  dark-border-subtle: "#1e2a3d"
  dark-border-default: "#29384f"
  dark-ink-primary: "#f1f5f9"
  dark-ink-secondary: "#b4c2d4"
  dark-ink-muted: "#8b9db5"
  light-ground: "#f5f7fa"
  light-card: "#ffffff"
  light-subtle: "#eef2f6"
  light-border-subtle: "#e2e8f0"
  light-border-default: "#cbd5e1"
  light-ink-primary: "#0f172a"
  light-ink-secondary: "#334155"
  light-ink-muted: "#526277"
  accent-primary: "#2563eb"
  accent-primary-hover: "#1d4ed8"
  accent-primary-ink-dark: "#60a5fa"
  accent-ok-dark: "#10b981"
  accent-ok-light: "#059669"
  accent-warn-dark: "#f59e0b"
  accent-warn-light: "#d97706"
  accent-crit-dark: "#ef4444"
  accent-crit-light: "#dc2626"
typography:
  headline:
    fontFamily: "-apple-system, BlinkMacSystemFont, Segoe UI, Roboto, Helvetica Neue, Arial, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 650
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  title:
    fontFamily: "-apple-system, BlinkMacSystemFont, Segoe UI, Roboto, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.96875rem"
    fontWeight: 650
    lineHeight: 1.35
    letterSpacing: "-0.01em"
  kpi:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, Liberation Mono, Courier New, monospace"
    fontSize: "1.5rem"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.025em"
  body:
    fontFamily: "-apple-system, BlinkMacSystemFont, Segoe UI, Roboto, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "-apple-system, BlinkMacSystemFont, Segoe UI, Roboto, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 600
    lineHeight: 1.4
rounded:
  sm: "6px"
  md: "10px"
  lg: "12px"
  pill: "999px"
spacing:
  xs: "6px"
  sm: "10px"
  md: "16px"
  lg: "20px"
components:
  button-primary:
    backgroundColor: "{colors.accent-primary}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
    height: "31px"
    padding: "0 11px"
  button-primary-hover:
    backgroundColor: "{colors.accent-primary-hover}"
    textColor: "#ffffff"
  panel-dark:
    backgroundColor: "{colors.dark-card}"
    textColor: "{colors.dark-ink-primary}"
    rounded: "{rounded.lg}"
    padding: "18px 20px"
  panel-light:
    backgroundColor: "{colors.light-card}"
    textColor: "{colors.light-ink-primary}"
    rounded: "{rounded.lg}"
    padding: "18px 20px"
---

# Design System — Antigravity Tracer

## Overview

Antigravity Tracer uses **Operate mode** precision restraint: a calm, ultra-legible local telemetry HUD designed for engineers and client evaluators auditing real-time agent sessions. Visual identity lives in hairline alignment, tabular numbers, clear semantic states, and honest provenance badges (`Local Only`, `Exact` vs `~Est`, `Live` vs `Demo`) rather than decorative chrome.

Every asset is embedded directly into the local Go binary with zero external CDNs, zero external font fetches, and full offline Light and Dark theme parity (`data-theme="light|dark"`).

## Colors

The palette follows a **Restrained** strategy: cool instrument slate neutrals paired with four strictly semantic accents.

### Neutrals (Light & Dark Parity)
- **Dark theme (`data-theme="dark"`)**: Deep slate ground (`#0b1018`), topbar (`#0f1622`), card surface (`#111927`), subtle surface (`#162132`), hairline borders (`#1e2a3d` / `#29384f`), primary ink (`#f1f5f9`), secondary ink (`#b4c2d4`), muted ink (`#8b9db5`).
- **Light theme (`data-theme="light"`)**: Crisp slate-paper ground (`#f5f7fa`), pure white cards (`#ffffff`), subtle surface (`#eef2f6`), hairline borders (`#e2e8f0` / `#cbd5e1`), primary ink (`#0f172a`), secondary ink (`#334155`), muted ink (`#526277`).

### Semantic Roles
- **Primary Cobalt (`#2563eb` fill, `#1d4ed8` hover, `#60a5fa` dark text ink / `#1d4ed8` light text ink)**: Active navigation selection, primary actions (`Export`, `Save & Recalculate`), and uncached input token series. All button and text pairings satisfy WCAG AA (≥ 4.5:1).
- **Cache Emerald (`#10b981` dark / `#059669` light)**: Warm prompt cache hits, cache USD savings, healthy gauges, and live SSE indicator.
- **Caution Amber (`#f59e0b` dark / `#d97706` light)**: 150K–180K context fill warning threshold, `~Est` model pricing provenance, SSE reconnecting state, and warning diagnostics.
- **Critical Crimson (`#ef4444` dark / `#dc2626` light)**: 180K–200K+ long-context cliff breach, tool error counts, and critical waste alerts.

## Typography

- **100% Offline System Stacks**:
  - UI Sans (`--font-sans`): `-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif` for headings, tabs, buttons, labels, and prose.
  - Telemetry Mono (`--font-mono`): `ui-monospace, "SFMono-Regular", Menlo, Monaco, Consolas, "Liberation Mono", monospace` exclusively for token measurements, USD costs, model identifiers, workspace paths, and ledger cells.
- **Fixed `rem` Scale** (no fluid display scaling; 12px / `0.75rem` strict minimum floor):
  - Page Heading: `1.25rem` (650 weight, `-0.02em` tracking)
  - KPI Value: `1.5rem` mono (700 weight, `-0.025em` tracking, `tabular-nums`)
  - Panel Heading: `0.96875rem` (650 weight, `-0.01em` tracking)
  - Body / Nav: `0.875rem` (line-height `1.5`)
  - Controls / Tables: `0.8125rem`
  - Badges / Labels / Table Headers: `0.75rem` (minimum floor)
- **Numeric Discipline**: Every numeric readout, gauge, table column, and ticking freshness timer uses `font-variant-numeric: tabular-nums` to eliminate jitter during 1-second SSE ticks.

## Layout

- **3-View Console Architecture** (max-width `1360px`, `20px` horizontal gutters, `18px` vertical section rhythm):
  - Single-row sticky top bar (`54px` min-height) with Brand + `Local Only` badge, 3 primary view tabs (`Live Session`, `History`, `Rate Card & Doctor`), and right-aligned utility controls (`Live` status pill, Session Picker + `Auto-follow`, `Demo`, `Tips`, `Light/Dark`, `Export`).
  - Unified 4-KPI executive strip (`repeat(4, minmax(0, 1fr))`) collapsing cleanly to 2×2 at `≤ 1120px` and 1 column at `≤ 840px`.
  - 2-column reference grids (`repeat(2, minmax(0, 1fr))`) collapsing to 1 column at `≤ 840px`.
- **Compact Sidebar HUD (`/hud` or `?compact=1`)**:
  - Dedicated vertical stack engineered for `300px–320px` IDE sidecar panes with zero horizontal overflow (`min-width: 0`, ellipsis truncation, 3-column tight KPI tile grid, and `Open Full Console` action).

## Elevation & Depth

- **Single Elevation Declaration**: All panels, KPI strips, and tables use crisp `1px solid var(--border-subtle)` hairlines with zero drop shadows (no ghost cards, no nested cards).
- **Floating Overlays Only**: Only true floating portals (`#export-menu` popover and `#metric-tooltip` glossary portal, both `position: fixed`) carry soft layered shadows (`--shadow-overlay`) so they cleanly escape parent overflow containers.

## Shapes

- Controls, inputs, badges, and inline tags: `6px` (`--radius-sm`)
- Compact HUD tiles, popovers, and tooltips: `10px` (`--radius-md`)
- Primary console panels and KPI strip container: `12px` (`--radius-lg`)
- Status pills, badges, and progress gauge bars: `999px` (`--radius-pill`)

## Components

- **Live Status Pill (`#live-status-pill`)**: Fixed minimum width (`158px`) with 1-second ticking relative freshness (`● Live · Updated 1s ago`) to prevent horizontal layout shift.
- **200K Cliff Gauge (`.cliff-gauge`)**: `7px` rounded track with subtle `150K` warning tick (`75%`) and `180K` critical tick (`90%`), dynamically colored (`ok` / `warn` / `crit`).
- **Inline SVG Charts**: Zero-dependency responsive vector charts (`Turn-by-Turn Context & Cache Timeline` and `Daily Spend & Cache Trend`) with keyboard-focusable hit targets and fixed-height hover readout bars.
- **Progressive Disclosure**: Collapsible `<details>` Turn Ledger (`#turn-ledger-details`) and Turn-0 Doctor inventory, plus "Show all" toggles on waste signals and tools—all preserving open/expanded state across live SSE pushes.
- **Metric Glossary Tooltips (`#metric-tooltip`)**: Plain-English `title`, `what`, and `Why it matters:` explanations attached via `[data-tip]`, toggleable via `#tips-toggle-btn`.

## Do's and Don'ts

- **Do** keep all data updates non-destructive: preserve open drawers, scroll positions, search filters, and dirty rate-card/budget inputs during live SSE updates.
- **Do** surface exact pricing provenance (`Exact` vs `~Est (Auto)`) and zero-egress privacy explicitly.
- **Do** pair every interactive control with visible `:focus-visible` rings, hover/active states, and WCAG AA contrast in both Light and Dark themes.
- **Don't** add external CDN links, third-party font stylesheets, decorative glass/blur layers, gradient text, eyebrow kickers above headings, or unicode emojis in place of inline SVG icons.
- **Don't** introduce horizontal overflow on `/hud` at `300px` width or let 1-second freshness updates shift adjacent toolbar controls.
