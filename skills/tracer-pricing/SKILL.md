---
name: tracer-pricing
description: >-
  Views, updates, web-syncs, or resets local Antigravity Tracer token pricing
  rates (USD per 1M tokens) in pricing.json across Gemini 4, Gemini 3.x, Claude
  5.5, and legacy tiers. Use when the user asks to update pricing, sync latest
  model rates, change token prices, apply custom/enterprise rates, or reset the
  rate card.
---

# Antigravity Tracer Pricing Rate Card Updater

Use this skill to inspect, customize, verify against official provider docs, or reset the local rate card stored in `pricing.json`. The `tracer` binary itself remains 100% local-only (`127.0.0.1`, zero outbound network egress); updates apply immediately across Live Session, History, and Git branch rollups without re-scanning transcripts.

## Supported Rate-Card Tier IDs

- `gemini-4-carbon` — Gemini 4 Carbon / Argon / Claude Opus 5.5
- `gemini-4-neon` — Gemini 4 Neon / Orchestrator
- `gemini-4-hydrogen` — Gemini 4 Hydrogen (Balanced)
- `gemini-3-pro` — Gemini 3.1 Pro (`>200K` surcharge supported)
- `gemini-3-flash` — Gemini 3.6–3.8 Flash
- `claude-sonnet` — Claude Sonnet 5.5
- `pro` — Gemini 2.5 Pro (Legacy, `>200K` surcharge supported)
- `flash` — Gemini 2.5 Flash (Legacy / Auto fallback)
- `flash-lite` — Flash-Lite / Mini

## Workflow

1. **Inspect active rates and local models first.**
   - Run `tracer pricing status --json` to read the active `pricing.json` config (`hasOverrides`, `currency`, `tiers`) and exact file path.
   - Optionally run `agy models` to see which models are currently available in Antigravity on this machine.

2. **Choose the update path requested by the user.**
   - **Manual / custom rates (e.g., enterprise discount, promo-to-standard transition, custom currency):**
     - Show a concise **Before → After** table for the changed tier(s).
     - Apply single-tier updates with:
       ```bash
       tracer pricing set --tier <tierId> --input <usd> --cache <usd> --output <usd> [--long-input <usd> --long-cache <usd> --long-output <usd>] [--currency USD]
       ```
     - For multi-tier batch updates, write a temporary JSON payload (`{"currency":"USD","tiers":{...}}`) and apply atomically via:
       ```bash
       tracer pricing set --from-file <path.json>
       ```
     - *(Note: When `--input` / `--cache` / `--output` is passed without `--long-*`, Tracer automatically keeps `long*` aligned with the new base rate unless `--long-*` is explicitly specified.)*
   - **Web-verified refresh from official provider docs:**
     - Search official pricing pages (`ai.google.dev/gemini-api/docs/pricing`, `cloud.google.com/vertex-ai/generative-ai/pricing`, `claude.com/pricing`).
     - Present a **Before → After** diff table with source URLs and **wait for user confirmation** before writing changes.
     - **Privacy rule:** Never include local file paths, transcripts, conversation IDs, or spend figures in web search queries.
   - **Reset to built-in Gemini 4.0–era defaults:**
     - Run `tracer pricing reset`.

3. **Verify live recalculation.**
   - Run `tracer pricing status` and `tracer status` (or `tracer overall`) to confirm the updated rates are active and report the recalculated spend.
   - If the user also uses **Antigravity Pulse** and wants matching figures, offer to apply the same override to Pulse via `pulse pricing set ...` (or its `/api/pricing` Rate Card modal).
