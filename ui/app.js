/* Antigravity Tracer — Local Telemetry HUD Client
 * Pure vanilla JavaScript. Zero external dependencies. 100% offline-ready.
 */
(function () {
  'use strict';

  const METRIC_GLOSSARY = {
    local_only: {
      title: '100% Local-Only Telemetry',
      what: 'All transcript parsing, cost math, and exports run strictly on 127.0.0.1 loopback with zero outbound network traffic.',
      why: 'Why it matters: Your prompts, source code paths, and local agent history never leave your workstation.',
    },
    live_freshness: {
      title: 'Live Stream & Freshness Clock',
      what: 'Shows the Server-Sent Events (/api/stream) connection state and elapsed seconds since the latest verified local update.',
      why: 'Why it matters: Confirms the HUD is actively tracking disk writes in real time without manual reloads.',
    },
    session_picker: {
      title: 'Local Session Picker',
      what: 'Switches the Live Session inspector between any discovered local transcript in your Antigravity brain directories.',
      why: 'Why it matters: Lets you audit historical or parallel sessions immediately alongside the active conversation.',
    },
    auto_follow: {
      title: 'Auto-Follow Active Session',
      what: 'Automatically locks onto the most recently updated local root transcript whenever a new conversation starts or writes a turn.',
      why: 'Why it matters: Keeps the HUD pinned to your live work without having to re-select sessions manually.',
    },
    demo_mode: {
      title: 'Synthetic Demo Mode',
      what: 'Loads a deterministic synthetic multi-turn session with subagents, cache dynamics, and long-context turns (?demo=true).',
      why: 'Why it matters: Enables safe client walkthroughs and UI verification without exposing real local transcripts.',
    },
    tips_toggle: {
      title: 'Metric Glossary Tooltips',
      what: 'Toggles plain-English hover definitions across KPIs, chart axes, table columns, and controls.',
      why: 'Why it matters: Makes every token, cache, and FinOps number immediately legible to new evaluators.',
    },
    theme_toggle: {
      title: 'Light / Dark Theme Switch',
      what: 'Switches between precision Light and Dark palettes and remembers your preference in localStorage.',
      why: 'Why it matters: Preserves high-contrast legibility in both daylight reviews and dark IDE workspaces.',
    },
    export_data: {
      title: 'Sanitized Local Export',
      what: 'Downloads a redacted Markdown, JSON, or CSV report via /api/export with secrets, emails, and home paths stripped.',
      why: 'Why it matters: Lets you share verifiable cost and efficiency summaries safely without leaking raw prompts or credentials.',
    },
    pricing_confidence: {
      title: 'Pricing Confidence Provenance',
      what: 'Indicates whether every turn matched a known model tier rate (Exact) or fell back to an estimated auto-routed tier (~Est).',
      why: 'Why it matters: Prevents silent billing illusions by flagging unmapped or auto-selected models transparently.',
    },
    budget_guardrail: {
      title: 'Local Budget Guardrail',
      what: 'Optional workstation-only session USD cap and 200K long-context cliff warning configured in Rate Card & Doctor.',
      why: 'Why it matters: Catches runaway agent loops or unintended >200K surcharge turns before spend compounds.',
    },
    context_fill: {
      title: 'Context Fill vs 200K Cliff',
      what: 'Latest prompt token size compared against the 200,000-token long-context pricing threshold (warn at 150K, critical at 180K+).',
      why: 'Why it matters: Crossing 200K tokens triggers long-context rate jumps on frontier models and increases per-turn carry cost.',
    },
    warm_cache_hit: {
      title: 'Warm Cache Hit Rate',
      what: 'Percentage of prompt tokens served from the warm prompt cache on steady-state turns (excluding cold Turn 1 and post-compaction rebuilds).',
      why: 'Why it matters: High warm cache hit rates typically cut effective prompt spend by 70–90% over uncached list prices.',
    },
    session_cost: {
      title: 'Session Cost (USD)',
      what: 'Deterministic sum of per-turn uncached input, cache read, and output token charges across parent and child subagent turns.',
      why: 'Why it matters: Provides an exact, auditable cost baseline calculated from your local rate card.',
    },
    turns_subagents: {
      title: 'Turns & Child Subagents',
      what: 'Total LLM generations executed in the session plus discovered child subagents (including swarm workers) and tool error counts.',
      why: 'Why it matters: Highlights multi-agent fan-out and noisy retry loops that multiply token volume.',
    },
    governance_score: {
      title: 'Session Efficiency Grade',
      what: 'Composite score (0–100, Grade A–F) balancing warm cache efficiency, context hygiene, model routing, and tool discipline.',
      why: 'Why it matters: Summarizes overall operational health in one glance before drilling into specific waste signals.',
    },
    turn_timeline: {
      title: 'Turn-by-Turn Context & Cache Timeline',
      what: 'Chronological stacked bar chart of cached prompt tokens and new uncached input tokens per generation relative to the 200K cliff.',
      why: 'Why it matters: Reveals exactly when context grew, where compactions dropped size, and which turns suffered cold cache flushes.',
    },
    cached_prompt_tokens: {
      title: 'Cached Prompt Tokens',
      what: 'Prompt prefix tokens read from the model provider prompt cache at discounted cache-read rates.',
      why: 'Why it matters: Stable prefixes keep cached tokens high and shield long multi-turn sessions from linear cost blowups.',
    },
    new_input_tokens: {
      title: 'Uncached New Input Tokens',
      what: 'Fresh prompt tokens billed at full input rates (new user text, tool outputs, or rebuilt prefix after a cache miss).',
      why: 'Why it matters: Spikes in uncached input tokens pinpoint cache invalidations or oversized file/command outputs.',
    },
    cliff_threshold: {
      title: '200K Long-Context Cliff',
      what: 'Horizontal reference marker at 200,000 prompt tokens where long-context pricing multipliers take effect.',
      why: 'Why it matters: Compacting or starting a fresh session before crossing 200K avoids paying premium rates on the entire prompt.',
    },
    context_breakdown: {
      title: 'Context Token Breakdown',
      what: 'Attributed share of prompt tokens across Turn-0 overhead, tool outputs, files, skills, and conversation history.',
      why: 'Why it matters: Shows which category is actually filling your context window so optimization focuses on the biggest driver.',
    },
    waste_ledger: {
      title: 'Avoidable Waste Total',
      what: 'Estimated extra USD spend caused by cold cache misses and avoidable exact duplicate file reads within the same session.',
      why: 'Why it matters: Quantifies immediately recoverable spend without degrading answer quality.',
    },
    waste_signals: {
      title: 'Waste Signals & Diagnostics',
      what: 'Actionable findings detected in the transcript: cold cache flushes, duplicate file reads, long-context surcharges, and compaction events.',
      why: 'Why it matters: Turns raw telemetry into concrete fixes you can apply on the next prompt or workflow.',
    },
    cold_misses: {
      title: 'Cold Cache Flushes',
      what: 'Warm turns where cache hit rate collapsed due to TTL expiry, prefix mutation, or mid-session model switching.',
      why: 'Why it matters: Re-billing a 100K+ prompt uncached can cost 5–10x a normal warm turn.',
    },
    duplicate_reads: {
      title: 'Duplicate File Reads',
      what: 'Repeated reads of the same unmodified file range before compaction or an intervening file edit.',
      why: 'Why it matters: Redundant file reads bloat every subsequent turn until the session compacts.',
    },
    surcharge_turns: {
      title: 'Long-Context Surcharge Turns',
      what: 'Number of generations billed above the 200K threshold on a tier with higher long-context rates.',
      why: 'Why it matters: Even a handful of >200K turns can dominate total session spend.',
    },
    tool_rollup: {
      title: 'Tools & Subagent Rollup',
      what: 'Per-tool invocation counts, errors, output volume, and carried context cost across the session.',
      why: 'Why it matters: Identifies noisy commands or verbose MCP responses that keep inflating prompt carry cost.',
    },
    tool_name: {
      title: 'Tool Identifier',
      what: 'Built-in agent tool or MCP server tool invoked during this session.',
      why: 'Why it matters: Pinpoints exact tools responsible for errors or oversized outputs.',
    },
    tool_calls: {
      title: 'Tool Call Count',
      what: 'Total number of times the agent executed this tool in the active session.',
      why: 'Why it matters: High call counts on search or command tools can indicate looping exploration.',
    },
    tool_errors: {
      title: 'Tool Error Count',
      what: 'Invocations that returned a non-zero exit status or tool execution error.',
      why: 'Why it matters: Tool errors consume turns and inject stack traces into context without advancing the task.',
    },
    tool_output: {
      title: 'Total Tool Output Size',
      what: 'Cumulative bytes returned by this tool and injected into the conversation transcript.',
      why: 'Why it matters: Large unfiltered logs or file dumps persist across subsequent turns and accelerate the 200K cliff.',
    },
    tool_carry_cost: {
      title: 'Attributed Carry Cost (USD)',
      what: 'Estimated USD spent re-carrying this tool output across later turns in the session.',
      why: 'Why it matters: A single verbose output injected on Turn 3 costs far more over 30 turns than one injected on Turn 29.',
    },
    subagent_rollup: {
      title: 'Subagent & Swarm Rollup',
      what: 'Child agent transcripts spawned by this session, including their independent turns, cache rates, and USD cost.',
      why: 'Why it matters: Prevents hidden spend in delegated subagents from being missed in session totals.',
    },
    turn_ledger: {
      title: 'Verifiable Turn Ledger',
      what: 'Complete per-generation audit table listing exact input, cache read, prompt total, output, and USD cost for every turn.',
      why: 'Why it matters: Lets engineers and clients independently verify that every headline KPI matches the underlying transcript math.',
    },
    turn_index: {
      title: 'Generation Index',
      what: 'Sequential LLM generation number in chronological order (including priced checkpoint summaries when present).',
      why: 'Why it matters: Maps each row directly back to its bar on the timeline chart and transcript step.',
    },
    turn_model: {
      title: 'Model & Pricing Tier',
      what: 'Exact model identifier recorded in the transcript and the local rate-card tier used to price it.',
      why: 'Why it matters: Confirms mid-session model switches and verifies tier classification accuracy.',
    },
    prompt_tokens: {
      title: 'Total Prompt Tokens',
      what: 'Sum of new uncached input tokens plus cache-read tokens sent to the model on that turn.',
      why: 'Why it matters: Determines the exact context fill percentage and whether the 200K surcharge applies.',
    },
    turn_cache_pct: {
      title: 'Turn Cache Hit %',
      what: 'Share of this turn prompt tokens satisfied from the prompt cache (cacheRead / promptTokens).',
      why: 'Why it matters: Quickly isolates individual turns where caching warmed up or flushed cold.',
    },
    output_tokens: {
      title: 'Output Tokens',
      what: 'Completion tokens generated by the model on this turn.',
      why: 'Why it matters: Output tokens carry the highest per-1M unit rate on most model tiers.',
    },
    turn_cost: {
      title: 'Turn Cost (USD)',
      what: 'Exact USD charge for this single generation computed from your active local rate card.',
      why: 'Why it matters: Makes expensive single turns immediately visible during audit.',
    },
    cumulative_cost: {
      title: 'Cumulative Session Cost',
      what: 'Running total of parent session USD spend through this generation.',
      why: 'Why it matters: Tracks spend velocity across the lifecycle of the conversation.',
    },
    turn_flags: {
      title: 'Turn Flags & Anomalies',
      what: 'Badges marking >200K long-context turns, cold misses, compaction drops, checkpoint summaries, or estimated rates.',
      why: 'Why it matters: Calls out non-routine billing or context events without scanning raw numbers.',
    },
    history_window: {
      title: 'History Time Window',
      what: 'Filters local aggregate spend, sessions, daily trend, and model mix across the last 7 days, 30 days, or all indexed history.',
      why: 'Why it matters: Separates recent sprint burn from long-term workstation averages.',
    },
    history_total_spend: {
      title: 'Total Local Spend',
      what: 'Combined USD cost of all local root and subagent sessions inside the selected time window.',
      why: 'Why it matters: Establishes your workstation FinOps baseline and 7-day average daily burn rate.',
    },
    history_sessions: {
      title: 'Indexed Local Sessions',
      what: 'Count of root conversations plus child subagent transcripts analyzed in the selected window.',
      why: 'Why it matters: Gives volume context for total spend and average cost per session.',
    },
    history_avg_cache: {
      title: 'Average Warm Cache Hit %',
      what: 'Weighted warm prompt cache efficiency across all sessions in the selected time window.',
      why: 'Why it matters: Shows whether prompt caching is consistently healthy across your workflows.',
    },
    history_cache_savings: {
      title: 'Cumulative Cache Savings',
      what: 'Total USD saved by prompt cache hits compared to paying uncached list input prices.',
      why: 'Why it matters: Demonstrates the tangible financial return of cache-friendly session hygiene.',
    },
    daily_spend_trend: {
      title: 'Daily Spend & Cache Trend',
      what: 'Day-by-day bars of local USD spend overlaid with daily prompt cache hit percentage.',
      why: 'Why it matters: Surfaces spend spikes and correlates them with cache efficiency dips.',
    },
    local_sessions_table: {
      title: 'Local Sessions Table',
      what: 'Searchable list of local transcripts; click any row to load that session directly into Live Session.',
      why: 'Why it matters: Makes drilling from high-level spend down to a single turn ledger one click.',
    },
    workspaces_mix: {
      title: 'Spend by Workspace',
      what: 'Local spend, session counts, and cache efficiency grouped by repository or project directory.',
      why: 'Why it matters: Identifies which codebases consume the most agent tokens.',
    },
    model_tier_mix: {
      title: 'Model Tier Mix',
      what: 'Share of spend and generations across Flash-Lite, Flash, Balanced Medium, and Pro tiers.',
      why: 'Why it matters: Reveals opportunities to route lightweight read-only tasks to faster, lower-cost tiers.',
    },
    pricing_rate_card: {
      title: 'Local Pricing Rate Card',
      what: 'Editable USD per 1M token prices stored locally in pricing.json for all four model tiers.',
      why: 'Why it matters: Lets teams match custom negotiated rates or provider pricing with instant recalculation.',
    },
    rate_input: {
      title: 'Standard Input Rate',
      what: 'USD per 1M uncached input tokens when prompt size is at or below 200,000 tokens.',
      why: 'Why it matters: Sets the baseline cost for fresh prompts and cold cache starts.',
    },
    rate_cache_read: {
      title: 'Standard Cache Read Rate',
      what: 'USD per 1M cached prompt tokens when prompt size is at or below 200,000 tokens.',
      why: 'Why it matters: Determines exact warm-turn carry cost and calculated cache savings.',
    },
    rate_output: {
      title: 'Standard Output Rate',
      what: 'USD per 1M completion tokens generated when prompt size is at or below 200,000 tokens.',
      why: 'Why it matters: Governs the cost of long code generation and reasoning responses.',
    },
    rate_long_input: {
      title: 'Long-Context Input Rate (>200K)',
      what: 'USD per 1M uncached input tokens once a turn prompt exceeds 200,000 tokens.',
      why: 'Why it matters: Accurately prices long-context surcharge turns past the 200K cliff.',
    },
    rate_long_cache: {
      title: 'Long-Context Cache Read Rate (>200K)',
      what: 'USD per 1M cached prompt tokens once a turn prompt exceeds 200,000 tokens.',
      why: 'Why it matters: Captures elevated cache carry cost in ultra-long sessions.',
    },
    rate_long_output: {
      title: 'Long-Context Output Rate (>200K)',
      what: 'USD per 1M output tokens once a turn prompt exceeds 200,000 tokens.',
      why: 'Why it matters: Ensures >200K completion charges match provider billing tiers.',
    },
    turn0_doctor: {
      title: 'Turn-0 Context Tax Doctor',
      what: 'Audits static always-on rules, skill catalogs, plugins, and MCP tool schemas loaded before your first prompt.',
      why: 'Why it matters: Bloated Turn-0 instructions eat into your 200K cliff headroom on every single turn of every session.',
    },
    turn0_budget: {
      title: '20K Turn-0 Static Budget',
      what: 'Estimated static prompt tokens loaded at Turn 0 compared against a healthy 20,000-token ceiling.',
      why: 'Why it matters: Staying under 20K preserves 90% of the 200K window for real code and conversation.',
    },
    budget_cap_usd: {
      title: 'Max Session Spend Cap',
      what: 'Optional local USD threshold that flags or prompts when a single session exceeds your chosen budget.',
      why: 'Why it matters: Protects against unexpected spend during long autonomous agent runs.',
    },
    cliff_warn_tokens: {
      title: 'Cliff Warning Threshold',
      what: 'Prompt token level (default 180,000) where the local guardrail warns before hitting the 200K cliff.',
      why: 'Why it matters: Gives you lead time to compact or summarize before long-context rates activate.',
    },
    local_privacy: {
      title: 'Local Privacy & Accuracy Attestation',
      what: 'Summary of Antigravity Tracer architectural guarantees: loopback-only binding, zero egress, deterministic math, and export redaction.',
      why: 'Why it matters: Gives security reviewers and clients clear verification of how local telemetry is handled.',
    },
  };

  const tipEl = document.getElementById('metric-tooltip');
  const tipTitleEl = document.getElementById('metric-tooltip-title');
  const tipWhatEl = document.getElementById('metric-tooltip-what');
  const tipWhyEl = document.getElementById('metric-tooltip-why');

  const params = new URLSearchParams(window.location.search);
  const sidecarToken = params.get('token') || '';
  const forcedTheme = params.get('theme') === 'light' || params.get('theme') === 'dark' ? params.get('theme') : '';

  const state = {
    route: 'live',
    compact: false,
    demo: params.get('demo') === 'true' || params.get('demo') === '1',
    conversationId: params.get('conversationId') || '',
    workspace: params.get('workspace') || '',
    autoFollow: !params.get('conversationId'),
    historyWindow: '30d',
    historySearch: '',
    showAllDiagnostics: false,
    showAllTools: false,
    pricingDirty: false,
    budgetDirty: false,
    pricingConfig: null,
    budgetData: null,
    auditData: null,
    pulse: null,
    overall: null,
    conversations: [],
    sse: null,
    sseStatus: 'connecting',
    sseReconnectTimer: null,
    sseBackoffMs: 1500,
    lastSyncMs: 0,
    serverClockOffsetMs: 0,
    freshness: null,
    activeTipTarget: null,
  };

  function escapeHtml(raw) {
    return String(raw == null ? '' : raw)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function apiFetch(url, options) {
    const opts = options ? Object.assign({}, options) : {};
    const headers = new Headers(opts.headers || {});
    if (sidecarToken && !headers.has('X-Sidecar-Token')) {
      headers.set('X-Sidecar-Token', sidecarToken);
    }
    opts.headers = headers;
    if (window.sidecar && typeof window.sidecar.fetch === 'function') {
      return window.sidecar.fetch(url, opts);
    }
    return window.fetch.call(window, url, opts);
  }

  function fmtTokens(n) {
    const num = Number(n) || 0;
    const abs = Math.abs(num);
    if (abs >= 1e6) return (num / 1e6).toFixed(2) + 'M';
    if (abs >= 1e4) return (num / 1e3).toFixed(1) + 'K';
    if (abs >= 1e3) return (num / 1e3).toFixed(2) + 'K';
    return Math.round(num).toLocaleString('en-US');
  }

  function fmtExactInt(n) {
    return Math.round(Number(n) || 0).toLocaleString('en-US');
  }

  function fmtUSD(v) {
    const num = Number(v) || 0;
    const abs = Math.abs(num);
    if (abs === 0) return '$0.00';
    if (abs < 0.01) return '$' + num.toFixed(4);
    if (abs < 10) return '$' + num.toFixed(3);
    return '$' + num.toFixed(2);
  }

  function fmtPct(v) {
    if (v == null || Number.isNaN(Number(v))) return '—';
    return Number(v).toFixed(1) + '%';
  }

  function fmtRatePct(pct) {
    if (pct == null || Number.isNaN(Number(pct))) return '—';
    return Number(pct).toFixed(1) + '%';
  }

  function fmtBytes(b) {
    const num = Number(b) || 0;
    if (num >= 1024 * 1024) return (num / (1024 * 1024)).toFixed(1) + ' MB';
    if (num >= 1024) return (num / 1024).toFixed(1) + ' KB';
    return num + ' B';
  }

  function shortWorkspace(p) {
    if (!p) return '—';
    const clean = String(p).replace(/\/+$/, '');
    const parts = clean.split('/').filter(Boolean);
    if (parts.length <= 2) return clean;
    return '…/' + parts.slice(-2).join('/');
  }

  function tierDisplayLabel(tierId) {
    const map = {
      'flash-lite': 'Flash-Lite',
      flash: 'Flash',
      'balanced-medium': 'Balanced Medium',
      pro: 'Pro',
    };
    return map[tierId] || tierId || '—';
  }

  function confidenceBadgeInfo(conf, isDemo) {
    if (isDemo) return { text: 'Demo', cls: 'badge-info', pillCls: '' };
    if (conf === 'estimated_auto' || conf === 'estimated_flash_floor') {
      return { text: '~Est (Auto)', cls: 'badge-warn', pillCls: 'pill-warn' };
    }
    if (conf === 'mixed') {
      return { text: '~Est (Mixed)', cls: 'badge-warn', pillCls: 'pill-warn' };
    }
    return { text: 'Exact', cls: 'badge-ok', pillCls: 'pill-ok' };
  }

  function gradeBadgeClass(grade) {
    const g = String(grade || '').toUpperCase();
    if (g.startsWith('A')) return 'badge-ok';
    if (g.startsWith('B')) return 'badge-info';
    if (g.startsWith('C')) return 'badge-warn';
    if (g.startsWith('D') || g.startsWith('F')) return 'badge-crit';
    return 'badge-neutral';
  }

  function contextStateClass(tokens) {
    if (tokens >= 180000) return 'crit';
    if (tokens >= 150000) return 'warn';
    return 'ok';
  }

  function showGlobalBanner(msg) {
    const el = document.getElementById('global-banner');
    if (!el) return;
    if (!msg) {
      el.textContent = '';
      el.classList.add('is-hidden');
      return;
    }
    el.textContent = msg;
    el.classList.remove('is-hidden');
  }

  // ==================== THEME MANAGEMENT ====================
  function resolveInitialTheme() {
    if (forcedTheme) return forcedTheme;
    try {
      const saved = window.localStorage.getItem('tracer_theme');
      if (saved === 'light' || saved === 'dark') return saved;
    } catch {
      // Ignore storage access errors in restricted webviews.
    }
    const existing = document.documentElement.getAttribute('data-theme');
    if (existing === 'light' || existing === 'dark') return existing;
    if (typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: light)').matches) {
      return 'light';
    }
    return 'dark';
  }

  function applyTheme(mode, persist) {
    const next = mode === 'light' ? 'light' : 'dark';
    document.documentElement.setAttribute('data-theme', next);
    if (persist) {
      try {
        window.localStorage.setItem('tracer_theme', next);
      } catch {
        // Ignore storage error.
      }
    }
    const sun = document.getElementById('theme-icon-sun');
    const moon = document.getElementById('theme-icon-moon');
    if (sun && moon) {
      sun.classList.toggle('is-hidden', next === 'light');
      moon.classList.toggle('is-hidden', next === 'dark');
    }
  }

  function detectThemeFromMessage(payload) {
    const tt = String((payload && payload.themeType) || '').toLowerCase();
    if (tt.includes('light')) return 'light';
    if (tt.includes('dark') || tt.includes('hc-black')) return 'dark';
    const vars = (payload && payload.cssVariables) || {};
    const bg = String(vars['--background'] || '').trim();
    const hex = bg.match(/^#([0-9a-f]{3}|[0-9a-f]{6})$/i);
    if (hex) {
      let h = hex[1];
      if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
      const r = parseInt(h.slice(0, 2), 16);
      const g = parseInt(h.slice(2, 4), 16);
      const b = parseInt(h.slice(4, 6), 16);
      return 0.299 * r + 0.587 * g + 0.114 * b > 150 ? 'light' : 'dark';
    }
    return '';
  }

  window.addEventListener('message', (event) => {
    if (event.data && event.data.type === 'theme-change' && !forcedTheme) {
      const detected = detectThemeFromMessage(event.data.payload);
      if (detected) applyTheme(detected, false);
    }
  });

  // ==================== ROUTING ====================
  function detectRouteFromLocation() {
    const path = window.location.pathname.replace(/\/+$/, '') || '/';
    const q = new URLSearchParams(window.location.search);
    const compactParam = q.get('compact') === '1' || q.get('compact') === 'true';
    const hudPath = path === '/hud';
    state.compact = hudPath || compactParam;
    if (path === '/history') {
      state.route = 'history';
    } else if (path === '/diagnostics') {
      state.route = 'diagnostics';
    } else {
      state.route = 'live';
    }
  }

  function buildUrlForRoute(route) {
    let base = '/';
    if (route === 'history') base = '/history';
    else if (route === 'diagnostics') base = '/diagnostics';
    else if (route === 'hud') base = '/hud';

    const q = new URLSearchParams();
    if (state.demo) q.set('demo', 'true');
    if (forcedTheme) q.set('theme', forcedTheme);
    if (sidecarToken) q.set('token', sidecarToken);
    if (!state.autoFollow && state.conversationId) q.set('conversationId', state.conversationId);
    const qs = q.toString();
    return qs ? base + '?' + qs : base;
  }

  function syncRouteUI() {
    document.body.classList.toggle('hud-compact', state.compact);

    const navTabs = document.querySelectorAll('.nav-tab');
    navTabs.forEach((tab) => {
      const active = tab.getAttribute('data-route') === state.route;
      tab.classList.toggle('is-active', active);
      if (active) tab.setAttribute('aria-current', 'page');
      else tab.removeAttribute('aria-current');
    });

    const viewMap = {
      live: document.getElementById('view-live'),
      history: document.getElementById('view-history'),
      diagnostics: document.getElementById('view-diagnostics'),
    };
    Object.keys(viewMap).forEach((k) => {
      if (viewMap[k]) viewMap[k].classList.toggle('is-hidden', k !== state.route);
    });

    const demoBtn = document.getElementById('demo-mode-btn');
    if (demoBtn) {
      demoBtn.classList.toggle('is-active', state.demo);
      demoBtn.setAttribute('aria-pressed', String(state.demo));
    }

    const afBtn = document.getElementById('autofollow-btn');
    if (afBtn) {
      afBtn.classList.toggle('is-active', state.autoFollow);
      afBtn.setAttribute('aria-pressed', String(state.autoFollow));
    }

    const openConsoleBtn = document.getElementById('hud-open-console-btn');
    if (openConsoleBtn) {
      openConsoleBtn.setAttribute('href', buildUrlForRoute('live'));
    }
  }

  function navigateTo(route, push) {
    state.route = route;
    if (route !== 'hud') state.compact = false;
    if (push) {
      const url = buildUrlForRoute(route);
      if (window.location.pathname + window.location.search !== url) {
        window.history.pushState({ route }, '', url);
      }
    }
    syncRouteUI();
    connectStreamAndFetch();
  }

  // ==================== FRESHNESS CLOCK (ZERO LAYOUT SHIFT) ====================
  function recordSyncTimestamp(payload) {
    const now = Date.now();
    state.lastSyncMs = now;
    if (payload && typeof payload.serverTimeMs === 'number' && payload.serverTimeMs > 0) {
      state.serverClockOffsetMs = payload.serverTimeMs - now;
    }
    if (payload && payload.freshness) {
      state.freshness = payload.freshness;
    }
    renderFreshnessBadge();
  }

  function formatAgoSeconds(sec) {
    if (sec < 60) return sec + 's ago';
    if (sec < 3600) return Math.floor(sec / 60) + 'm ago';
    return Math.floor(sec / 3600) + 'h ago';
  }

  function renderFreshnessBadge() {
    const pill = document.getElementById('live-status-pill');
    const text = document.getElementById('live-status-text');
    const hudPill = document.getElementById('hud-status-pill');
    const hudText = document.getElementById('hud-status-text');

    let statusCls = 'status-connecting';
    let label = 'Connecting…';
    let shortLabel = 'Connecting';

    if (state.demo) {
      statusCls = 'status-demo';
      label = 'Demo · Synthetic data';
      shortLabel = 'Demo';
    } else if (state.sseStatus === 'reconnecting') {
      statusCls = 'status-reconnecting';
      label = 'Reconnecting…';
      shortLabel = 'Reconnecting';
    } else if (state.lastSyncMs > 0) {
      const elapsedSec = Math.max(0, Math.floor((Date.now() - state.lastSyncMs) / 1000));
      const fStatus = state.freshness && state.freshness.status;
      if (fStatus === 'idle') {
        statusCls = 'status-idle';
        label = 'Idle · Updated ' + formatAgoSeconds(elapsedSec);
        shortLabel = 'Idle · ' + elapsedSec + 's';
      } else if (fStatus === 'empty') {
        statusCls = 'status-idle';
        label = 'Ready · Updated ' + formatAgoSeconds(elapsedSec);
        shortLabel = 'Ready';
      } else {
        statusCls = 'status-live';
        label = 'Live · Updated ' + formatAgoSeconds(elapsedSec);
        shortLabel = 'Live · ' + elapsedSec + 's';
      }
    }

    if (pill && text) {
      pill.className = 'status-pill ' + statusCls;
      text.textContent = label;
    }
    if (hudPill && hudText) {
      hudPill.className = 'status-pill hud-status ' + statusCls;
      hudText.textContent = shortLabel;
    }
  }

  // ==================== SSE & DATA FETCHING ====================
  function buildQueryParams(extra) {
    const q = new URLSearchParams();
    if (state.demo) q.set('demo', '1');
    if (state.compact) q.set('compact', '1');
    if (state.autoFollow) {
      q.set('autoFollow', '1');
    } else if (state.conversationId) {
      q.set('conversationId', state.conversationId);
    }
    if (state.workspace && !state.conversationId) {
      q.set('workspace', state.workspace);
    }
    if (sidecarToken) {
      q.set('token', sidecarToken);
    }
    if (extra) {
      Object.keys(extra).forEach((k) => {
        if (extra[k] != null && extra[k] !== '') q.set(k, String(extra[k]));
      });
    }
    return q.toString();
  }

  function closeStream() {
    if (state.sseReconnectTimer) {
      clearTimeout(state.sseReconnectTimer);
      state.sseReconnectTimer = null;
    }
    if (state.sse) {
      try {
        state.sse.close();
      } catch {
        // Ignore close error.
      }
      state.sse = null;
    }
  }

  function openStream() {
    closeStream();
    if (typeof window.EventSource !== 'function') return;

    const scope = !state.compact && state.route === 'history' ? 'overall' : 'pulse';
    const extra = { scope };
    if (scope === 'overall') extra.window = state.historyWindow;
    const url = '/api/stream?' + buildQueryParams(extra);

    const es = new window.EventSource(url);
    state.sse = es;

    es.addEventListener('open', () => {
      state.sseStatus = 'connected';
      state.sseBackoffMs = 1500;
      renderFreshnessBadge();
    });

    es.addEventListener('pulse', (ev) => {
      try {
        const data = JSON.parse(ev.data);
        state.sseStatus = 'connected';
        state.pulse = data;
        if (Array.isArray(data.conversations)) {
          state.conversations = data.conversations;
          renderSessionPicker();
        }
        recordSyncTimestamp(data);
        if (state.compact) {
          renderCompactHud(data);
        } else if (state.route === 'live') {
          renderLiveSession(data);
        }
      } catch {
        // Ignore malformed SSE payload.
      }
    });

    es.addEventListener('overall', (ev) => {
      try {
        const data = JSON.parse(ev.data);
        state.sseStatus = 'connected';
        state.overall = data;
        recordSyncTimestamp(data);
        if (!state.compact && state.route === 'history') {
          renderHistoryView(data);
        }
      } catch {
        // Ignore malformed SSE payload.
      }
    });

    es.addEventListener('conversations', (ev) => {
      try {
        const data = JSON.parse(ev.data);
        if (Array.isArray(data.conversations)) {
          state.conversations = data.conversations;
          renderSessionPicker();
        }
        recordSyncTimestamp(data);
      } catch {
        // Ignore malformed payload.
      }
    });

    es.addEventListener('heartbeat', (ev) => {
      try {
        const data = JSON.parse(ev.data);
        state.sseStatus = 'connected';
        recordSyncTimestamp(data);
      } catch {
        // Ignore malformed payload.
      }
    });

    es.onerror = () => {
      if (state.sse !== es) return;
      state.sseStatus = 'reconnecting';
      renderFreshnessBadge();
      try {
        es.close();
      } catch {
        // Ignore close error.
      }
      state.sse = null;
      const delay = state.sseBackoffMs;
      state.sseBackoffMs = Math.min(5000, Math.round(state.sseBackoffMs * 1.5));
      state.sseReconnectTimer = setTimeout(() => {
        openStream();
      }, delay);
    };
  }

  async function fetchPulseNow() {
    try {
      const qs = buildQueryParams({ turns: state.compact ? '' : '1' });
      const res = await apiFetch('/api/pulse?' + qs);
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const data = await res.json();
      state.pulse = data;
      if (Array.isArray(data.conversations)) {
        state.conversations = data.conversations;
        renderSessionPicker();
      }
      showGlobalBanner('');
      recordSyncTimestamp(data);
      if (state.compact) {
        renderCompactHud(data);
      } else {
        renderLiveSession(data);
      }
    } catch (err) {
      showGlobalBanner('Unable to read local telemetry (/api/pulse): ' + err.message);
    }
  }

  async function fetchOverallNow() {
    try {
      const qs = buildQueryParams({ window: state.historyWindow });
      const res = await apiFetch('/api/overall?' + qs);
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const data = await res.json();
      state.overall = data;
      showGlobalBanner('');
      recordSyncTimestamp(data);
      renderHistoryView(data);
    } catch (err) {
      showGlobalBanner('Unable to load local history (/api/overall): ' + err.message);
    }
  }

  async function fetchDiagnosticsNow(forceFormReset) {
    try {
      const auditParams = new URLSearchParams();
      if (state.workspace) auditParams.set('workspace', state.workspace);
      if (state.demo) auditParams.set('demo', '1');
      const auditQs = auditParams.toString() ? '?' + auditParams.toString() : '';
      const [pRes, aRes, bRes] = await Promise.all([
        apiFetch('/api/pricing'),
        apiFetch('/api/audit' + auditQs),
        apiFetch('/api/budget'),
      ]);
      if (pRes.ok) {
        state.pricingConfig = await pRes.json();
        if (forceFormReset || !state.pricingDirty) {
          renderPricingTable(state.pricingConfig);
        }
      }
      if (aRes.ok) {
        state.auditData = await aRes.json();
        renderContextDoctor(state.auditData);
      }
      if (bRes.ok) {
        state.budgetData = await bRes.json();
        if (forceFormReset || !state.budgetDirty) {
          renderBudgetForm(state.budgetData);
        }
      }
      showGlobalBanner('');
    } catch (err) {
      showGlobalBanner('Unable to load diagnostics endpoints: ' + err.message);
    }
  }

  async function fetchBudgetBannerOnly() {
    try {
      const res = await apiFetch('/api/budget');
      if (!res.ok) return;
      state.budgetData = await res.json();
      renderLiveBudgetBadge();
    } catch {
      // Non-critical.
    }
  }

  function connectStreamAndFetch() {
    if (state.compact) {
      fetchPulseNow();
      openStream();
      return;
    }
    if (state.route === 'live') {
      fetchPulseNow();
      fetchBudgetBannerOnly();
      openStream();
    } else if (state.route === 'history') {
      fetchOverallNow();
      openStream();
    } else if (state.route === 'diagnostics') {
      fetchDiagnosticsNow(false);
      openStream();
    }
  }

  // ==================== SESSION PICKER ====================
  function renderSessionPicker() {
    const sel = document.getElementById('session-picker');
    if (!sel) return;
    const isFocused = document.activeElement === sel;
    if (isFocused) return;

    const currentActiveId = state.autoFollow
      ? (state.pulse && state.pulse.conversationId) || ''
      : state.conversationId;

    const roots = (state.conversations || []).filter((c) => !c.isSubagent);
    const list = roots.length > 0 ? roots : state.conversations || [];

    const frag = document.createDocumentFragment();
    const defOpt = document.createElement('option');
    defOpt.value = '';
    defOpt.textContent = state.demo ? 'Demo session (synthetic)' : 'Latest active session';
    frag.appendChild(defOpt);

    list.slice(0, 40).forEach((c) => {
      const opt = document.createElement('option');
      opt.value = c.conversationId;
      const title = (c.title || c.conversationId || 'Session').trim();
      const shortTitle = title.length > 38 ? title.slice(0, 37) + '…' : title;
      opt.textContent = shortTitle;
      frag.appendChild(opt);
    });

    sel.innerHTML = '';
    sel.appendChild(frag);
    sel.value = state.autoFollow ? '' : currentActiveId;
  }

  // ==================== VIEW 1: LIVE SESSION ====================
  function renderLiveBudgetBadge() {
    const pill = document.getElementById('live-budget-pill');
    if (!pill) return;
    const cfg = state.budgetData && state.budgetData.config;
    const pulse = state.pulse;
    if (!cfg || !cfg.enabled || !cfg.maxSessionUsd || !pulse || pulse.mode === 'empty') {
      pill.classList.add('is-hidden');
      return;
    }
    const spent = (pulse.summary && pulse.summary.actualCostUsd) || 0;
    const cap = cfg.maxSessionUsd;
    const pct = cap > 0 ? (spent / cap) * 100 : 0;
    pill.textContent = 'Budget ' + fmtUSD(spent) + ' / ' + fmtUSD(cap) + ' (' + pct.toFixed(0) + '%)';
    pill.className = 'budget-inline' + (pct >= 100 ? ' is-crit' : pct >= 80 ? ' is-warn' : '');
  }

  function renderLiveSession(data) {
    const emptyEl = document.getElementById('live-empty-state');
    const contentEl = document.getElementById('live-content');
    const titleEl = document.getElementById('live-session-title');
    const modelPill = document.getElementById('live-model-pill');
    const wsPill = document.getElementById('live-workspace-pill');
    const branchPill = document.getElementById('live-branch-pill');
    const provPill = document.getElementById('live-provenance-pill');

    if (!data || data.mode === 'empty') {
      if (titleEl) titleEl.textContent = 'Antigravity Tracer';
      if (modelPill) modelPill.textContent = 'No active session';
      if (wsPill) wsPill.textContent = 'Waiting for local transcript';
      if (branchPill) branchPill.classList.add('is-hidden');
      if (provPill) {
        provPill.textContent = 'Empty';
        provPill.className = 'sub-meta-pill';
      }
      if (emptyEl) emptyEl.classList.remove('is-hidden');
      if (contentEl) contentEl.classList.add('is-hidden');
      return;
    }

    if (emptyEl) emptyEl.classList.add('is-hidden');
    if (contentEl) contentEl.classList.remove('is-hidden');

    const sum = data.summary || {};
    const hud = data.hud || {};
    const isDemo = data.mode === 'demo' || state.demo;
    const conf = confidenceBadgeInfo(sum.pricingConfidence, isDemo);

    if (titleEl) titleEl.textContent = data.title || 'Untitled Local Session';
    if (modelPill) {
      modelPill.textContent = data.activeModel || 'unknown-model';
      modelPill.title = data.activeModel || '';
    }
    if (wsPill) {
      wsPill.textContent = shortWorkspace(data.cwd);
      wsPill.title = data.cwd || '';
    }
    if (branchPill) {
      if (data.gitBranch) {
        branchPill.textContent = data.gitBranch;
        branchPill.classList.remove('is-hidden');
      } else {
        branchPill.classList.add('is-hidden');
      }
    }
    if (provPill) {
      provPill.textContent = isDemo ? 'Demo · Synthetic' : 'Live · ' + conf.text;
      provPill.className = 'sub-meta-pill ' + conf.pillCls;
    }

    renderLiveBudgetBadge();

    // KPI 1: Context Fill vs 200K Cliff
    const threshold = hud.contextThresholdTokens || 200000;
    const latestCtx = sum.latestContextTokens || hud.activeContextTokens || 0;
    const peakCtx = sum.peakContextTokens || hud.peakContextTokens || latestCtx;
    const fillPct = threshold > 0 ? (latestCtx / threshold) * 100 : 0;
    const ctxState = contextStateClass(latestCtx);

    const kpiCtxVal = document.getElementById('kpi-context-value');
    const kpiCtxPct = document.getElementById('kpi-context-pct');
    const kpiCtxBadge = document.getElementById('kpi-context-badge');
    const kpiCtxBar = document.getElementById('kpi-context-bar');
    const kpiCtxMeter = document.getElementById('kpi-context-meter');
    const kpiCtxSub = document.getElementById('kpi-context-sub');

    if (kpiCtxVal) kpiCtxVal.textContent = fmtTokens(latestCtx) + ' / ' + fmtTokens(threshold);
    if (kpiCtxPct) kpiCtxPct.textContent = fillPct.toFixed(1) + '%';
    if (kpiCtxBadge) {
      kpiCtxBadge.textContent = ctxState === 'crit' ? (latestCtx > threshold ? 'Over 200K' : 'Critical') : ctxState === 'warn' ? 'Warning' : 'Healthy';
      kpiCtxBadge.className = 'badge badge-' + ctxState;
    }
    if (kpiCtxBar) {
      kpiCtxBar.style.width = Math.min(100, Math.max(0, fillPct)).toFixed(1) + '%';
      kpiCtxBar.className = 'cliff-gauge-fill state-' + ctxState;
    }
    if (kpiCtxMeter) kpiCtxMeter.setAttribute('aria-valuenow', String(Math.round(latestCtx)));
    if (kpiCtxSub) {
      const compactions = sum.compactionCount || 0;
      kpiCtxSub.textContent = 'Peak ' + fmtTokens(peakCtx) + ' · ' + compactions + (compactions === 1 ? ' compaction' : ' compactions');
    }

    // KPI 2: Warm Cache Hit %
    const warmRate = sum.warmCacheHitRate != null ? sum.warmCacheHitRate : sum.overallCacheHitRate;
    const warmPct = Number(warmRate) || 0;
    const cacheState = warmPct >= 75 ? 'ok' : warmPct >= 45 ? 'warn' : 'crit';
    const coldMisses = (data.cacheInsights && data.cacheInsights.coldMissCount) || (data.wasteLedger && data.wasteLedger.coldMissCount) || 0;

    const kpiCacheVal = document.getElementById('kpi-cache-value');
    const kpiCacheSav = document.getElementById('kpi-cache-savings');
    const kpiCacheBadge = document.getElementById('kpi-cache-badge');
    const kpiCacheSub = document.getElementById('kpi-cache-sub');

    if (kpiCacheVal) kpiCacheVal.textContent = warmPct.toFixed(1) + '%';
    if (kpiCacheSav) kpiCacheSav.textContent = 'Saved ' + fmtUSD(sum.cacheSavingsUsd);
    if (kpiCacheBadge) {
      kpiCacheBadge.textContent = warmPct >= 75 ? 'Warm' : warmPct >= 45 ? 'Mixed' : 'Cold';
      kpiCacheBadge.className = 'badge badge-' + cacheState;
    }
    if (kpiCacheSub) {
      kpiCacheSub.textContent = 'Overall ' + fmtRatePct(sum.overallCacheHitRate) + ' · ' + coldMisses + (coldMisses === 1 ? ' cold miss' : ' cold misses');
    }

    // KPI 3: Session Cost USD
    const tierLabel = tierDisplayLabel((data.pricing && data.pricing.activeTierRates && data.pricing.activeTierRates.id) || hud.modelTier);
    const kpiCostVal = document.getElementById('kpi-cost-value');
    const kpiCostTier = document.getElementById('kpi-cost-tier');
    const kpiCostBadge = document.getElementById('kpi-cost-badge');
    const kpiCostSub = document.getElementById('kpi-cost-sub');

    if (kpiCostVal) kpiCostVal.textContent = fmtUSD(sum.actualCostUsd);
    if (kpiCostTier) kpiCostTier.textContent = tierLabel;
    if (kpiCostBadge) {
      kpiCostBadge.textContent = conf.text;
      kpiCostBadge.className = 'badge ' + conf.cls;
    }
    if (kpiCostSub) {
      if ((sum.subagentCostUsd || 0) > 0) {
        kpiCostSub.textContent = 'Parent ' + fmtUSD(sum.parentCostUsd) + ' · Subagents ' + fmtUSD(sum.subagentCostUsd);
      } else {
        kpiCostSub.textContent = 'List baseline ' + fmtUSD(sum.listBaselineCostUsd) + ' · ' + fmtTokens(sum.totalOutputTokens) + ' out';
      }
    }

    // KPI 4: Turns & Subagents
    const gov = data.governance || {};
    const kpiTurnsVal = document.getElementById('kpi-turns-value');
    const kpiSubUnit = document.getElementById('kpi-subagents-unit');
    const kpiGradeBadge = document.getElementById('kpi-grade-badge');
    const kpiTurnsSub = document.getElementById('kpi-turns-sub');

    if (kpiTurnsVal) kpiTurnsVal.textContent = fmtExactInt(sum.generations);
    if (kpiSubUnit) {
      const sc = sum.subagentCount || 0;
      kpiSubUnit.textContent = sc + (sc === 1 ? ' subagent' : ' subagents');
    }
    if (kpiGradeBadge) {
      kpiGradeBadge.textContent = gov.grade ? 'Grade ' + gov.grade : 'Grade —';
      kpiGradeBadge.className = 'badge ' + gradeBadgeClass(gov.grade);
    }
    if (kpiTurnsSub) {
      const tc = sum.toolCallCount || 0;
      const te = sum.toolErrorCount || 0;
      kpiTurnsSub.textContent = fmtExactInt(tc) + ' tool calls · ' + fmtExactInt(te) + (te === 1 ? ' error' : ' errors');
    }

    renderTurnTimeline(data.turns || [], threshold);
    renderContextBreakdownAndWaste(data);
    renderToolsAndSubagents(data);
    renderTurnLedger(data.turns || []);
  }

  function renderTurnTimeline(turns, cliffTokens) {
    const container = document.getElementById('timeline-chart-container');
    const readout = document.getElementById('timeline-readout');
    if (!container) return;

    if (!turns || turns.length === 0) {
      container.innerHTML = '<div class="chart-empty">No priced LLM turns recorded yet in this session.</div>';
      if (readout) readout.textContent = 'Waiting for first generation…';
      return;
    }

    const W = 840;
    const H = 224;
    const padL = 52;
    const padR = 16;
    const padT = 18;
    const padB = 30;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    const cliff = cliffTokens || 200000;
    const peakPrompt = turns.reduce((m, t) => Math.max(m, t.promptTokens || (t.inputTokens || 0) + (t.cacheReadTokens || 0)), 0);
    const maxY = Math.max(cliff * 1.08, peakPrompt * 1.12, 50000);
    const yScale = (val) => padT + plotH - (Math.min(maxY, Math.max(0, val)) / maxY) * plotH;

    // Grid ticks
    const step = maxY > 300000 ? 100000 : 50000;
    let gridSvg = '';
    for (let v = 0; v <= maxY; v += step) {
      const y = yScale(v).toFixed(1);
      gridSvg += `<line x1="${padL}" y1="${y}" x2="${W - padR}" y2="${y}" stroke="var(--chart-grid)" stroke-width="1"/>`;
      gridSvg += `<text x="${padL - 8}" y="${(Number(y) + 3.5).toFixed(1)}" text-anchor="end" fill="var(--chart-axis)" font-size="10.5" font-family="var(--font-mono)">${v === 0 ? '0' : fmtTokens(v)}</text>`;
    }

    // 150K warning and 200K cliff lines
    const warnY = yScale(150000).toFixed(1);
    const cliffY = yScale(cliff).toFixed(1);
    const refSvg = `
      <line x1="${padL}" y1="${warnY}" x2="${W - padR}" y2="${warnY}" stroke="var(--chart-warn)" stroke-opacity="0.45" stroke-width="1" stroke-dasharray="3 4"/>
      <line x1="${padL}" y1="${cliffY}" x2="${W - padR}" y2="${cliffY}" stroke="var(--chart-cliff)" stroke-width="1.4" stroke-dasharray="5 4"/>
      <text x="${W - padR - 4}" y="${(Number(cliffY) - 5).toFixed(1)}" text-anchor="end" fill="var(--chart-cliff)" font-size="10" font-weight="600" font-family="var(--font-mono)">200K Cliff</text>
    `;

    // Stacked bars
    const count = turns.length;
    const slotW = plotW / count;
    const barW = Math.max(2, Math.min(24, slotW * 0.68));
    const labelEvery = Math.max(1, Math.ceil(count / 12));

    let barsSvg = '';
    let hitsSvg = '';

    turns.forEach((t, idx) => {
      const cached = Math.max(0, t.cacheReadTokens || 0);
      const uncached = Math.max(0, t.inputTokens || 0);
      const total = t.promptTokens || cached + uncached;
      const cx = padL + idx * slotW + slotW / 2;
      const bx = (cx - barW / 2).toFixed(1);

      const baseLineY = yScale(0);
      const cacheTopY = yScale(cached);
      const totalTopY = yScale(total);

      const cacheH = Math.max(0, baseLineY - cacheTopY);
      const inputH = Math.max(0, cacheTopY - totalTopY);

      if (cacheH > 0.3) {
        barsSvg += `<rect x="${bx}" y="${cacheTopY.toFixed(1)}" width="${barW.toFixed(1)}" height="${cacheH.toFixed(1)}" rx="1.5" fill="var(--chart-cache)"/>`;
      }
      if (inputH > 0.3) {
        const inputColor = t.isLongContext ? 'var(--chart-cliff)' : 'var(--chart-input)';
        barsSvg += `<rect x="${bx}" y="${totalTopY.toFixed(1)}" width="${barW.toFixed(1)}" height="${inputH.toFixed(1)}" rx="1.5" fill="${inputColor}"/>`;
      }

      if (t.anomaly === 'checkpoint_summary' || t.anomaly === 'compaction_drop') {
        barsSvg += `<circle cx="${cx.toFixed(1)}" cy="${Math.max(padT + 4, totalTopY - 5).toFixed(1)}" r="2.8" fill="var(--chart-warn)"/>`;
      }

      if (idx === 0 || idx === count - 1 || idx % labelEvery === 0) {
        barsSvg += `<text x="${cx.toFixed(1)}" y="${H - 8}" text-anchor="middle" fill="var(--chart-axis)" font-size="10.5" font-family="var(--font-mono)">T${t.generationIndex || idx + 1}</text>`;
      }

      hitsSvg += `<rect class="chart-hit" tabindex="0" data-turn-idx="${idx}" x="${(padL + idx * slotW).toFixed(1)}" y="${padT}" width="${slotW.toFixed(1)}" height="${plotH}" aria-label="Turn ${t.generationIndex || idx + 1}: ${fmtTokens(total)} prompt tokens"/>`;
    });

    container.innerHTML = `<svg class="chart-svg" viewBox="0 0 ${W} ${H}" role="img" aria-label="Turn-by-turn cached and uncached prompt token timeline">${gridSvg}${barsSvg}${refSvg}${hitsSvg}</svg>`;

    const updateReadout = (idx) => {
      const t = turns[idx];
      if (!t || !readout) return;
      const flag = t.anomaly ? ' · ' + t.anomaly.replace(/_/g, ' ') : t.isLongContext ? ' · >200K cliff' : '';
      readout.textContent =
        'T' + (t.generationIndex || idx + 1) +
        ' (' + (t.modelName || tierDisplayLabel(t.modelTier)) + '): ' +
        fmtTokens(t.cacheReadTokens) + ' cached + ' +
        fmtTokens(t.inputTokens) + ' new = ' +
        fmtTokens(t.promptTokens) + ' (' + fmtRatePct(t.cacheHitRate) + ') · ' +
        fmtTokens(t.outputTokens) + ' out · ' + fmtUSD(t.actualCostUsd) + flag;
    };

    const hits = container.querySelectorAll('.chart-hit');
    hits.forEach((rect) => {
      const idx = Number(rect.getAttribute('data-turn-idx'));
      rect.addEventListener('mouseenter', () => updateReadout(idx));
      rect.addEventListener('focus', () => updateReadout(idx));
    });

    // Show latest turn summary by default
    updateReadout(turns.length - 1);
  }

  function renderContextBreakdownAndWaste(data) {
    const attr = data.contextAttribution || {};
    const cats = Array.isArray(attr.categories) ? attr.categories : [];
    const waste = data.wasteLedger || {};
    const cacheIns = data.cacheInsights || {};
    const diags = Array.isArray(data.diagnostics) ? data.diagnostics : [];

    const wastePill = document.getElementById('waste-total-pill');
    if (wastePill) {
      const totalWaste = waste.totalWasteUsd || 0;
      wastePill.textContent = 'Waste ' + fmtUSD(totalWaste);
      wastePill.className = 'badge mono ' + (totalWaste >= 0.25 ? 'badge-crit' : totalWaste > 0.02 ? 'badge-warn' : 'badge-ok');
    }

    const barEl = document.getElementById('context-bar-stacked');
    const listEl = document.getElementById('context-categories-list');
    const palette = ['#3b82f6', '#10b981', '#f59e0b', '#6366f1', '#ec4899', '#64748b'];

    if (barEl && listEl) {
      if (cats.length === 0) {
        barEl.innerHTML = '';
        listEl.innerHTML = '<div class="muted-text">No context attribution breakdown available for this session.</div>';
      } else {
        barEl.innerHTML = cats
          .map((c, i) => {
            const color = c.color || palette[i % palette.length];
            const pct = Math.max(0, Number(c.sharePct) || 0);
            return `<div class="stacked-seg" style="width:${pct.toFixed(1)}%;background-color:${escapeHtml(color)}" title="${escapeHtml(c.label)}: ${pct.toFixed(1)}%"></div>`;
          })
          .join('');

        listEl.innerHTML = cats
          .map((c, i) => {
            const color = c.color || palette[i % palette.length];
            const pct = Number(c.sharePct) || 0;
            return `<div class="breakdown-row">
              <span class="breakdown-label"><i class="breakdown-dot" style="background-color:${escapeHtml(color)}"></i>${escapeHtml(c.label || c.id)}</span>
              <span class="breakdown-vals mono"><span>${fmtTokens(c.tokens)}</span><span>${pct.toFixed(1)}%</span></span>
            </div>`;
          })
          .join('');
      }
    }

    const summaryEl = document.getElementById('waste-signals-summary');
    if (summaryEl) {
      const coldCnt = waste.coldMissCount || cacheIns.coldMissCount || 0;
      const dupCnt = waste.duplicateReadCount || (Array.isArray(data.duplicateReads) ? data.duplicateReads.length : 0);
      const surCnt = cacheIns.surchargeLongContextGenerations || cacheIns.longContextGenerations || 0;

      summaryEl.innerHTML = `
        <div class="signal-metric" data-tip="cold_misses">
          <span class="signal-metric-label">Cold Flushes</span>
          <span class="signal-metric-val mono">${fmtExactInt(coldCnt)} · ${fmtUSD(waste.coldMissExtraCostUsd)}</span>
        </div>
        <div class="signal-metric" data-tip="duplicate_reads">
          <span class="signal-metric-label">Duplicate Reads</span>
          <span class="signal-metric-val mono">${fmtExactInt(dupCnt)} · ${fmtUSD(waste.duplicateReadCostUsd)}</span>
        </div>
        <div class="signal-metric" data-tip="surcharge_turns">
          <span class="signal-metric-label">&gt;200K Turns</span>
          <span class="signal-metric-val mono">${fmtExactInt(surCnt)} · ${fmtUSD(cacheIns.surchargeExtraCostUsd)}</span>
        </div>
      `;
    }

    const diagListEl = document.getElementById('diagnostics-list');
    const expandBtn = document.getElementById('diagnostics-expand-btn');
    if (diagListEl && expandBtn) {
      const items = [];
      diags.forEach((d) => {
        items.push({
          severity: d.severity || 'info',
          message: d.message || d.kind,
          cost: d.extraCostUsd || 0,
        });
      });

      const recs = (data.governance && Array.isArray(data.governance.recommendations) ? data.governance.recommendations : []);
      if (items.length === 0 && recs.length > 0) {
        recs.forEach((r) => {
          items.push({
            severity: r.priority === 'high' ? 'warning' : 'info',
            message: r.title + (r.finding ? ' — ' + r.finding : ''),
            cost: r.estimatedSavingsUsd || 0,
          });
        });
      }

      if (items.length === 0) {
        diagListEl.innerHTML = '<div class="signal-row"><div class="signal-row-main"><span class="signal-dot sev-ok"></span><span>No active context waste or cache flush signals detected.</span></div></div>';
        expandBtn.classList.add('is-hidden');
      } else {
        const limit = state.showAllDiagnostics ? items.length : 4;
        diagListEl.innerHTML = items
          .slice(0, limit)
          .map((it) => {
            const sevCls =
              it.severity === 'critical' || it.severity === 'error'
                ? 'sev-crit'
                : it.severity === 'warning' || it.severity === 'warn'
                ? 'sev-warn'
                : 'sev-info';
            const costHtml = it.cost > 0 ? `<span class="signal-cost mono">+${fmtUSD(it.cost)}</span>` : '';
            return `<div class="signal-row">
              <div class="signal-row-main">
                <span class="signal-dot ${sevCls}" aria-hidden="true"></span>
                <span>${escapeHtml(it.message)}</span>
              </div>
              ${costHtml}
            </div>`;
          })
          .join('');

        if (items.length > 4) {
          expandBtn.classList.remove('is-hidden');
          expandBtn.textContent = state.showAllDiagnostics ? 'Show fewer signals' : 'Show all ' + items.length + ' signals';
        } else {
          expandBtn.classList.add('is-hidden');
        }
      }
    }
  }

  function renderToolsAndSubagents(data) {
    const tools = Array.isArray(data.toolBreakdown) ? data.toolBreakdown : [];
    const tbody = document.getElementById('tools-tbody');
    const summaryPill = document.getElementById('tools-summary-pill');
    const expandBtn = document.getElementById('tools-expand-btn');

    const totalCalls = tools.reduce((acc, t) => acc + (t.calls || 0), 0);
    if (summaryPill) summaryPill.textContent = fmtExactInt(totalCalls) + ' calls';

    if (tbody) {
      if (tools.length === 0) {
        tbody.innerHTML = '<tr><td colspan="5" class="muted-text">No tool invocations recorded in this session.</td></tr>';
        if (expandBtn) expandBtn.classList.add('is-hidden');
      } else {
        const limit = state.showAllTools ? tools.length : 6;
        tbody.innerHTML = tools
          .slice(0, limit)
          .map((t) => {
            const errCls = t.errors > 0 ? 'num err-nonzero' : 'num';
            const mcpTag = t.mcpServer ? ` <span class="badge badge-neutral">MCP</span>` : '';
            return `<tr>
              <td><span class="mono">${escapeHtml(t.name)}</span>${mcpTag}</td>
              <td class="num">${fmtExactInt(t.calls)}</td>
              <td class="${errCls}">${fmtExactInt(t.errors)}</td>
              <td class="num">${fmtBytes(t.totalOutputBytes)}</td>
              <td class="num">${fmtUSD(t.carryCostUsd)}</td>
            </tr>`;
          })
          .join('');

        if (expandBtn) {
          if (tools.length > 6) {
            expandBtn.classList.remove('is-hidden');
            expandBtn.textContent = state.showAllTools ? 'Show top 6 tools' : 'Show all ' + tools.length + ' tools';
          } else {
            expandBtn.classList.add('is-hidden');
          }
        }
      }
    }

    // Subagent rollup (prefer hierarchical subagentTree to avoid duplicating descendants)
    const subContainer = document.getElementById('subagents-container');
    const subCostPill = document.getElementById('subagents-cost-pill');
    const hasTree = Array.isArray(data.subagentTree) && data.subagentTree.length > 0;
    const treeOrFlat = hasTree ? data.subagentTree : (Array.isArray(data.subagents) ? data.subagents : []);
    const subSum = data.subagentSummary || {};

    if (subCostPill) {
      subCostPill.textContent = treeOrFlat.length > 0 ? fmtExactInt(subSum.count || treeOrFlat.length) + ' child · ' + fmtUSD(subSum.actualCostUsd) : '';
    }

    if (subContainer) {
      if (treeOrFlat.length === 0) {
        subContainer.innerHTML = '<div class="muted-text">No child subagents or swarm workers spawned in this session.</div>';
      } else {
        const rows = [];
        if (hasTree) {
          const walk = (nodes, depth) => {
            nodes.forEach((n) => {
              rows.push({ node: n, depth });
              if (Array.isArray(n.children) && n.children.length > 0) {
                walk(n.children, depth + 1);
              }
            });
          };
          walk(treeOrFlat, 0);
        } else {
          treeOrFlat.forEach((n) => rows.push({ node: n, depth: n.depth ? Math.max(0, n.depth - 1) : 0 }));
        }

        subContainer.innerHTML = `
          <div class="table-wrap">
            <table class="data-table">
              <thead>
                <tr>
                  <th scope="col">Subagent</th>
                  <th scope="col">Model</th>
                  <th scope="col" class="num">Turns</th>
                  <th scope="col" class="num">Cache %</th>
                  <th scope="col" class="num">Cost</th>
                </tr>
              </thead>
              <tbody>
                ${rows
                  .map(({ node, depth }) => {
                    const pad = depth * 12;
                    const label = node.role || node.typeName || 'subagent';
                    return `<tr>
                      <td style="padding-left:${10 + pad}px">
                        <span class="mono">${escapeHtml(label)}</span>
                      </td>
                      <td class="mono muted-text">${escapeHtml(node.activeModel || node.model || '—')}</td>
                      <td class="num">${fmtExactInt(node.generations)}</td>
                      <td class="num">${fmtRatePct(node.overallCacheHitRate)}</td>
                      <td class="num">${fmtUSD(node.actualCostUsd)}</td>
                    </tr>`;
                  })
                  .join('')}
              </tbody>
            </table>
          </div>
        `;
      }
    }
  }

  function renderTurnLedger(turns) {
    const tbody = document.getElementById('turn-ledger-tbody');
    const countBadge = document.getElementById('turn-ledger-count');
    if (countBadge) countBadge.textContent = fmtExactInt(turns.length) + (turns.length === 1 ? ' turn' : ' turns');
    if (!tbody) return;

    if (!turns || turns.length === 0) {
      tbody.innerHTML = '<tr><td colspan="10" class="muted-text">No turns recorded.</td></tr>';
      return;
    }

    tbody.innerHTML = turns
      .map((t, idx) => {
        const flags = [];
        if (t.isLongContext) flags.push('<span class="badge badge-crit">&gt;200K</span>');
        if (t.anomaly === 'checkpoint_summary') flags.push('<span class="badge badge-info">Checkpoint</span>');
        else if (t.anomaly) flags.push(`<span class="badge badge-warn">${escapeHtml(t.anomaly.replace(/_/g, ' '))}</span>`);
        if (t.pricingConfidence === 'estimated_auto' || t.pricingConfidence === 'estimated_flash_floor') {
          flags.push('<span class="badge badge-warn">~Est</span>');
        }
        return `<tr>
          <td class="num">T${fmtExactInt(t.generationIndex || idx + 1)}</td>
          <td>
            <span class="mono">${escapeHtml(t.modelName || '—')}</span>
            <span class="muted-text"> (${escapeHtml(tierDisplayLabel(t.modelTier))})</span>
          </td>
          <td class="num">${fmtExactInt(t.inputTokens)}</td>
          <td class="num">${fmtExactInt(t.cacheReadTokens)}</td>
          <td class="num">${fmtExactInt(t.promptTokens)}</td>
          <td class="num">${fmtRatePct(t.cacheHitRate)}</td>
          <td class="num">${fmtExactInt(t.outputTokens)}</td>
          <td class="num">${fmtUSD(t.actualCostUsd)}</td>
          <td class="num">${fmtUSD(t.cumulativeCostUsd)}</td>
          <td>${flags.length ? flags.join(' ') : '<span class="muted-text">—</span>'}</td>
        </tr>`;
      })
      .join('');
  }

  // ==================== VIEW 2: LOCAL HISTORY ====================
  function renderHistoryView(data) {
    if (!data) return;
    const win = data.activeWindow || (data.windows && data.windows.last30Days) || {};
    const labelMap = { '7d': '7D', '30d': '30D', all: 'All' };

    const winBadge = document.getElementById('hist-window-badge');
    if (winBadge) winBadge.textContent = labelMap[state.historyWindow] || '30D';

    const spendEl = document.getElementById('hist-spend-value');
    const burnEl = document.getElementById('hist-burn-rate');
    const spendSub = document.getElementById('hist-spend-sub');
    if (spendEl) spendEl.textContent = fmtUSD(win.actualCostUsd);
    if (burnEl) burnEl.textContent = fmtUSD(data.dailyBurnAvg7dUsd) + '/day (7D)';
    if (spendSub) spendSub.textContent = 'List baseline ' + fmtUSD(win.listBaselineCostUsd);

    const sessEl = document.getElementById('hist-sessions-value');
    const subEl = document.getElementById('hist-subagents-unit');
    const sessSub = document.getElementById('hist-sessions-sub');
    if (sessEl) sessEl.textContent = fmtExactInt(win.sessionCount || data.rootSessionCount);
    if (subEl) {
      const sc = win.subagentCount || data.subagentSessionCount || 0;
      subEl.textContent = fmtExactInt(sc) + ' subagents';
    }
    if (sessSub) {
      sessSub.textContent = fmtExactInt(win.generations) + ' generations · ' + fmtExactInt(win.toolCallCount) + ' tool calls';
    }

    const cacheEl = document.getElementById('hist-cache-value');
    const cacheSub = document.getElementById('hist-cache-sub');
    const warmPct = data.warmCacheHitPct != null ? fmtPct(data.warmCacheHitPct) : fmtRatePct(win.overallCacheHitRate);
    if (cacheEl) cacheEl.textContent = warmPct;
    if (cacheSub) cacheSub.textContent = 'Overall hit rate ' + fmtRatePct(win.overallCacheHitRate);

    const savEl = document.getElementById('hist-savings-value');
    const savPctEl = document.getElementById('hist-savings-pct');
    if (savEl) savEl.textContent = fmtUSD(win.cacheSavingsUsd);
    if (savPctEl) savPctEl.textContent = fmtPct(win.cacheSavingsPct);

    renderDailyTrendChart(data.dailyTrend || []);
    renderHistorySessionsTable(data.allSessions && data.allSessions.length > 0 ? data.allSessions : data.topSessions || []);
    renderWorkspacesTable(data.workspaces || []);
    renderModelTierMix(data.modelTiers || []);
  }

  function renderDailyTrendChart(points) {
    const container = document.getElementById('history-trend-container');
    const readout = document.getElementById('history-trend-readout');
    if (!container) return;

    if (!points || points.length === 0) {
      container.innerHTML = '<div class="chart-empty">No daily local spend points in this time window.</div>';
      if (readout) readout.textContent = 'No daily data yet.';
      return;
    }

    const W = 840;
    const H = 204;
    const padL = 54;
    const padR = 44;
    const padT = 16;
    const padB = 28;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    const maxCost = Math.max(0.1, points.reduce((m, p) => Math.max(m, p.actualCostUsd || 0), 0) * 1.15);
    const yCost = (v) => padT + plotH - (Math.min(maxCost, Math.max(0, v)) / maxCost) * plotH;
    const yPct = (pct) => padT + plotH - (Math.min(100, Math.max(0, pct || 0)) / 100) * plotH;

    let gridSvg = '';
    for (let i = 0; i <= 4; i++) {
      const frac = i / 4;
      const y = (padT + plotH - frac * plotH).toFixed(1);
      gridSvg += `<line x1="${padL}" y1="${y}" x2="${W - padR}" y2="${y}" stroke="var(--chart-grid)" stroke-width="1"/>`;
      gridSvg += `<text x="${padL - 8}" y="${(Number(y) + 3.5).toFixed(1)}" text-anchor="end" fill="var(--chart-axis)" font-size="10.5" font-family="var(--font-mono)">${fmtUSD(maxCost * frac)}</text>`;
      gridSvg += `<text x="${W - padR + 8}" y="${(Number(y) + 3.5).toFixed(1)}" text-anchor="start" fill="var(--chart-axis)" font-size="10" font-family="var(--font-mono)">${Math.round(frac * 100)}%</text>`;
    }

    const count = points.length;
    const slotW = plotW / count;
    const barW = Math.max(4, Math.min(28, slotW * 0.56));
    const labelEvery = Math.max(1, Math.ceil(count / 8));

    let barsSvg = '';
    let lineCoords = [];
    let dotsSvg = '';
    let hitsSvg = '';

    points.forEach((p, idx) => {
      const cx = padL + idx * slotW + slotW / 2;
      const bx = (cx - barW / 2).toFixed(1);
      const topY = yCost(p.actualCostUsd || 0);
      const barH = Math.max(0, yCost(0) - topY);

      if (barH > 0.3) {
        barsSvg += `<rect x="${bx}" y="${topY.toFixed(1)}" width="${barW.toFixed(1)}" height="${barH.toFixed(1)}" rx="2" fill="var(--chart-input)" fill-opacity="0.85"/>`;
      }

      const py = yPct(p.overallCacheHitRate || 0);
      lineCoords.push(`${cx.toFixed(1)},${py.toFixed(1)}`);
      dotsSvg += `<circle cx="${cx.toFixed(1)}" cy="${py.toFixed(1)}" r="2.8" fill="var(--chart-cache)"/>`;

      if (idx === 0 || idx === count - 1 || idx % labelEvery === 0) {
        const shortDate = String(p.date || '').slice(5) || p.date;
        barsSvg += `<text x="${cx.toFixed(1)}" y="${H - 8}" text-anchor="middle" fill="var(--chart-axis)" font-size="10.5" font-family="var(--font-mono)">${escapeHtml(shortDate)}</text>`;
      }

      hitsSvg += `<rect class="chart-hit" tabindex="0" data-day-idx="${idx}" x="${(padL + idx * slotW).toFixed(1)}" y="${padT}" width="${slotW.toFixed(1)}" height="${plotH}" aria-label="${escapeHtml(p.date)}: ${fmtUSD(p.actualCostUsd)}"/>`;
    });

    const lineSvg = lineCoords.length > 1
      ? `<polyline fill="none" stroke="var(--chart-cache)" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" points="${lineCoords.join(' ')}"/>`
      : '';

    container.innerHTML = `<svg class="chart-svg" viewBox="0 0 ${W} ${H}" role="img" aria-label="Daily spend and cache hit percentage trend">${gridSvg}${barsSvg}${lineSvg}${dotsSvg}${hitsSvg}</svg>`;

    const updateReadout = (idx) => {
      const p = points[idx];
      if (!p || !readout) return;
      readout.textContent =
        p.date + ': ' + fmtUSD(p.actualCostUsd) +
        ' spend · Saved ' + fmtUSD(p.cacheSavingsUsd) +
        ' · Cache ' + fmtRatePct(p.overallCacheHitRate) +
        ' · ' + fmtExactInt(p.sessionCount) + ' sessions';
    };

    container.querySelectorAll('.chart-hit').forEach((rect) => {
      const idx = Number(rect.getAttribute('data-day-idx'));
      rect.addEventListener('mouseenter', () => updateReadout(idx));
      rect.addEventListener('focus', () => updateReadout(idx));
    });
    updateReadout(points.length - 1);
  }

  function renderHistorySessionsTable(sessions) {
    const tbody = document.getElementById('history-sessions-tbody');
    const countBadge = document.getElementById('history-sessions-count');
    if (!tbody) return;

    const query = state.historySearch.trim().toLowerCase();
    const filtered = (sessions || []).filter((s) => {
      if (!query) return true;
      const hay = [s.title, s.cwd, s.activeModel, s.gitBranch, s.conversationId].join(' ').toLowerCase();
      return hay.includes(query);
    });

    if (countBadge) countBadge.textContent = fmtExactInt(filtered.length);

    if (filtered.length === 0) {
      tbody.innerHTML = '<tr><td colspan="7" class="muted-text">No local sessions match the current filter.</td></tr>';
      return;
    }

    tbody.innerHTML = filtered
      .slice(0, 60)
      .map((s) => {
        const cacheVal = s.warmCacheHitPct != null ? fmtPct(s.warmCacheHitPct) : fmtRatePct(s.overallCacheHitRate);
        const estFlag = s.isEstimatedRate || s.pricingConfidence === 'estimated_auto' ? ' <span class="badge badge-warn">~Est</span>' : '';
        const branchTxt = s.gitBranch ? ' · ' + s.gitBranch : '';
        return `<tr data-session-id="${escapeHtml(s.conversationId)}" tabindex="0" role="button" aria-label="Inspect session ${escapeHtml(s.title || s.conversationId)}">
          <td>
            <span class="cell-title">${escapeHtml(s.title || s.conversationId)}</span>
            <span class="cell-sub mono">${escapeHtml(shortWorkspace(s.cwd) + branchTxt)}</span>
          </td>
          <td class="mono">${escapeHtml(s.activeModel || '—')}${estFlag}</td>
          <td class="num">${fmtExactInt(s.generations || s.userTurns)}</td>
          <td class="num">${fmtTokens(s.totalPromptTokens)}</td>
          <td class="num">${cacheVal}</td>
          <td class="num">${fmtUSD(s.actualCostUsd)}</td>
          <td class="num"><span class="badge ${gradeBadgeClass(s.grade)}">${escapeHtml(s.grade || '—')}</span></td>
        </tr>`;
      })
      .join('');

    tbody.querySelectorAll('tr[data-session-id]').forEach((row) => {
      const openSession = () => {
        const id = row.getAttribute('data-session-id');
        if (!id) return;
        state.conversationId = id;
        state.autoFollow = false;
        navigateTo('live', true);
      };
      row.addEventListener('click', openSession);
      row.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          openSession();
        }
      });
    });
  }

  function renderWorkspacesTable(workspaces) {
    const tbody = document.getElementById('workspaces-tbody');
    if (!tbody) return;
    if (!workspaces || workspaces.length === 0) {
      tbody.innerHTML = '<tr><td colspan="4" class="muted-text">No workspace rollups yet.</td></tr>';
      return;
    }
    tbody.innerHTML = workspaces
      .slice(0, 12)
      .map((w) => `<tr>
        <td class="mono" title="${escapeHtml(w.workspace)}">${escapeHtml(shortWorkspace(w.workspace))}</td>
        <td class="num">${fmtExactInt(w.sessionCount)}</td>
        <td class="num">${fmtRatePct(w.overallCacheHitRate)}</td>
        <td class="num">${fmtUSD(w.actualCostUsd)}</td>
      </tr>`)
      .join('');
  }

  function renderModelTierMix(tiers) {
    const container = document.getElementById('model-tiers-container');
    if (!container) return;
    if (!tiers || tiers.length === 0) {
      container.innerHTML = '<div class="muted-text">No model tier usage recorded in this window.</div>';
      return;
    }
    container.innerHTML = `<div class="tier-mix-list">${tiers
      .map((t) => {
        const share = Math.min(100, Math.max(0, Number(t.sharePct) || 0));
        return `<div class="tier-mix-row">
          <div class="tier-mix-head">
            <span><strong>${escapeHtml(t.label || tierDisplayLabel(t.tierId))}</strong> <span class="muted-text mono">(${fmtExactInt(t.generations)} turns)</span></span>
            <span class="mono">${fmtUSD(t.actualCostUsd)} · ${share.toFixed(1)}%</span>
          </div>
          <div class="tier-mix-bar"><div class="tier-mix-fill" style="width:${share.toFixed(1)}%"></div></div>
        </div>`;
      })
      .join('')}</div>`;
  }

  // ==================== VIEW 3: RATE CARD & DOCTOR ====================
  const TIER_ORDER = ['flash-lite', 'flash', 'balanced-medium', 'pro'];

  function renderPricingTable(cfg) {
    const tbody = document.getElementById('pricing-tbody');
    const overrideBadge = document.getElementById('pricing-override-badge');
    if (!tbody || !cfg || !cfg.tiers) return;

    if (overrideBadge) {
      overrideBadge.textContent = cfg.hasOverrides ? 'Custom Local Overrides' : 'Default Rates';
      overrideBadge.className = 'badge ' + (cfg.hasOverrides ? 'badge-info' : 'badge-neutral');
    }

    tbody.innerHTML = TIER_ORDER.map((id) => {
      const t = cfg.tiers[id];
      if (!t) return '';
      return `<tr data-tier="${escapeHtml(id)}">
        <td><strong>${escapeHtml(t.label || tierDisplayLabel(id))}</strong><div class="cell-sub mono">${escapeHtml(id)}</div></td>
        <td class="num"><input class="rate-input" type="number" step="0.01" min="0" data-field="inputPer1M" value="${Number(t.inputPer1M || 0)}" aria-label="${escapeHtml(id)} input per 1M"/></td>
        <td class="num"><input class="rate-input" type="number" step="0.005" min="0" data-field="cacheReadPer1M" value="${Number(t.cacheReadPer1M || 0)}" aria-label="${escapeHtml(id)} cache read per 1M"/></td>
        <td class="num"><input class="rate-input" type="number" step="0.01" min="0" data-field="outputPer1M" value="${Number(t.outputPer1M || 0)}" aria-label="${escapeHtml(id)} output per 1M"/></td>
        <td class="num"><input class="rate-input" type="number" step="0.01" min="0" data-field="longInputPer1M" value="${Number(t.longInputPer1M || 0)}" aria-label="${escapeHtml(id)} long input per 1M"/></td>
        <td class="num"><input class="rate-input" type="number" step="0.005" min="0" data-field="longCacheReadPer1M" value="${Number(t.longCacheReadPer1M || 0)}" aria-label="${escapeHtml(id)} long cache read per 1M"/></td>
        <td class="num"><input class="rate-input" type="number" step="0.01" min="0" data-field="longOutputPer1M" value="${Number(t.longOutputPer1M || 0)}" aria-label="${escapeHtml(id)} long output per 1M"/></td>
      </tr>`;
    }).join('');

    tbody.querySelectorAll('.rate-input').forEach((inp) => {
      inp.addEventListener('input', () => {
        state.pricingDirty = true;
      });
    });
  }

  async function savePricingCard() {
    const tbody = document.getElementById('pricing-tbody');
    const statusEl = document.getElementById('pricing-status-msg');
    if (!tbody) return;

    const tiers = {};
    tbody.querySelectorAll('tr[data-tier]').forEach((row) => {
      const id = row.getAttribute('data-tier');
      const existing = (state.pricingConfig && state.pricingConfig.tiers && state.pricingConfig.tiers[id]) || { id, label: tierDisplayLabel(id) };
      const entry = Object.assign({}, existing);
      row.querySelectorAll('.rate-input').forEach((inp) => {
        const field = inp.getAttribute('data-field');
        const val = parseFloat(inp.value);
        entry[field] = Number.isFinite(val) && val >= 0 ? val : 0;
      });
      tiers[id] = entry;
    });

    if (statusEl) {
      statusEl.className = 'inline-status';
      statusEl.textContent = 'Saving…';
    }
    try {
      const res = await apiFetch('/api/pricing', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ currency: 'USD', tiers }),
      });
      if (!res.ok) throw new Error('HTTP ' + res.status);
      state.pricingConfig = await res.json();
      state.pricingDirty = false;
      renderPricingTable(state.pricingConfig);
      if (statusEl) statusEl.textContent = 'Saved & recalculated.';
      fetchPulseNow();
    } catch (err) {
      if (statusEl) {
        statusEl.className = 'inline-status is-error';
        statusEl.textContent = 'Save failed: ' + err.message;
      }
    }
  }

  async function resetPricingCard() {
    const statusEl = document.getElementById('pricing-status-msg');
    if (statusEl) {
      statusEl.className = 'inline-status';
      statusEl.textContent = 'Resetting…';
    }
    try {
      const res = await apiFetch('/api/pricing/reset', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}',
      });
      if (!res.ok) throw new Error('HTTP ' + res.status);
      state.pricingConfig = await res.json();
      state.pricingDirty = false;
      renderPricingTable(state.pricingConfig);
      if (statusEl) statusEl.textContent = 'Reset to defaults.';
      fetchPulseNow();
    } catch (err) {
      if (statusEl) {
        statusEl.className = 'inline-status is-error';
        statusEl.textContent = 'Reset failed: ' + err.message;
      }
    }
  }

  function renderContextDoctor(audit) {
    if (!audit) return;
    const gradeEl = document.getElementById('doctor-grade-badge');
    const tokLabel = document.getElementById('doctor-tokens-label');
    const barEl = document.getElementById('doctor-budget-bar');
    const meterEl = document.getElementById('doctor-budget-meter');
    const subMeta = document.getElementById('doctor-sub-meta');
    const tilesEl = document.getElementById('doctor-breakdown-tiles');
    const remEl = document.getElementById('doctor-remediations-wrap');
    const invEl = document.getElementById('doctor-inventory-body');

    const budget = audit.rulesBudgetTokens || 20000;
    const totalTok = audit.estimatedTurn0Tokens || 0;
    const pct = budget > 0 ? (totalTok / budget) * 100 : 0;
    const barState = pct > 100 ? 'crit' : pct > 75 ? 'warn' : 'ok';

    if (gradeEl) {
      gradeEl.textContent = 'Grade ' + (audit.grade || '—') + ' (' + (audit.healthScore != null ? audit.healthScore : '—') + '/100)';
      gradeEl.className = 'badge ' + gradeBadgeClass(audit.grade);
    }
    if (tokLabel) tokLabel.textContent = fmtExactInt(totalTok) + ' / ' + fmtExactInt(budget) + ' tok';
    if (barEl) {
      barEl.style.width = Math.min(100, Math.max(0, pct)).toFixed(1) + '%';
      barEl.className = 'cliff-gauge-fill state-' + barState;
    }
    if (meterEl) meterEl.setAttribute('aria-valuenow', String(Math.round(totalTok)));
    if (subMeta) {
      subMeta.textContent =
        '200K cliff headroom consumed: ' + (Number(audit.cliffHeadroomConsumedPct) || 0).toFixed(1) + '%' +
        ' · 30-turn warm Pro carry: ' + fmtUSD(audit.carry30TurnWarmProUsd);
    }

    const pluginsTok = (audit.plugins || []).reduce((acc, p) => acc + (p.estimatedTokens || 0), 0);
    if (tilesEl) {
      tilesEl.innerHTML = `
        <div class="signal-metric">
          <span class="signal-metric-label">Always-On Rules</span>
          <span class="signal-metric-val mono">${fmtTokens(audit.alwaysOnRulesTokens)}</span>
        </div>
        <div class="signal-metric">
          <span class="signal-metric-label">Skill Catalog</span>
          <span class="signal-metric-val mono">${fmtTokens(audit.skillCatalogTokens)}</span>
        </div>
        <div class="signal-metric">
          <span class="signal-metric-label">Plugins</span>
          <span class="signal-metric-val mono">${fmtTokens(pluginsTok)}</span>
        </div>
        <div class="signal-metric">
          <span class="signal-metric-label">MCP Schemas</span>
          <span class="signal-metric-val mono">${fmtTokens(audit.mcpSchemaTokens)}</span>
        </div>
      `;
    }

    if (remEl) {
      const rems = Array.isArray(audit.remediations) ? audit.remediations : [];
      if (rems.length === 0) {
        remEl.innerHTML = '<div class="signal-row"><div class="signal-row-main"><span class="signal-dot sev-ok"></span><span>Turn-0 static context overhead is within healthy budget bounds.</span></div></div>';
      } else {
        remEl.innerHTML = rems
          .slice(0, 6)
          .map((r) => {
            const sev = r.severity === 'critical' || r.severity === 'high' ? 'sev-crit' : r.severity === 'warning' || r.severity === 'medium' ? 'sev-warn' : 'sev-info';
            return `<div class="signal-row">
              <div class="signal-row-main">
                <span class="signal-dot ${sev}"></span>
                <span><strong>${escapeHtml(r.title)}</strong> — ${escapeHtml(r.action)}</span>
              </div>
              <span class="signal-cost mono">-${fmtTokens(r.reclaimableTurn0Tok)} tok</span>
            </div>`;
          })
          .join('');
      }
    }

    if (invEl) {
      const rules = Array.isArray(audit.rules) ? audit.rules : [];
      const skills = Array.isArray(audit.skills) ? audit.skills : [];
      const plugins = Array.isArray(audit.plugins) ? audit.plugins : [];
      const mcps = Array.isArray(audit.mcpServers) ? audit.mcpServers : [];

      invEl.innerHTML = `
        <div>
          <h3 class="subsection-heading">Rules (${rules.length}) &amp; MCP Servers (${mcps.length})</h3>
          <div class="table-wrap">
            <table class="data-table">
              <thead><tr><th>Source</th><th class="num">Tokens</th></tr></thead>
              <tbody>
                ${rules.slice(0, 10).map((r) => `<tr><td class="mono">${escapeHtml(r.displayPath || shortWorkspace(r.path))}</td><td class="num">${fmtTokens(r.estimatedTokens)}</td></tr>`).join('')}
                ${mcps.slice(0, 10).map((m) => `<tr><td class="mono">MCP: ${escapeHtml(m.serverName)} (${m.toolCount} tools)</td><td class="num">${fmtTokens(m.eagerEstTokens || m.lazyCatalogToks)}</td></tr>`).join('')}
                ${rules.length + mcps.length === 0 ? '<tr><td colspan="2" class="muted-text">None detected.</td></tr>' : ''}
              </tbody>
            </table>
          </div>
        </div>
        <div>
          <h3 class="subsection-heading">Skills (${skills.length}) &amp; Plugins (${plugins.length})</h3>
          <div class="table-wrap">
            <table class="data-table">
              <thead><tr><th>Name</th><th class="num">Catalog Tok</th></tr></thead>
              <tbody>
                ${skills.slice(0, 10).map((s) => `<tr><td class="mono">${escapeHtml(s.name)}${s.isBloated ? ' <span class="badge badge-warn">Bloated</span>' : ''}</td><td class="num">${fmtTokens(s.catalogTokens)}</td></tr>`).join('')}
                ${plugins.slice(0, 10).map((p) => `<tr><td class="mono">Plugin: ${escapeHtml(p.name)}</td><td class="num">${fmtTokens(p.estimatedTokens)}</td></tr>`).join('')}
                ${skills.length + plugins.length === 0 ? '<tr><td colspan="2" class="muted-text">None detected.</td></tr>' : ''}
              </tbody>
            </table>
          </div>
        </div>
      `;
    }
  }

  function renderBudgetForm(data) {
    if (!data || !data.config) return;
    const cfg = data.config;
    const enabled = document.getElementById('budget-enabled');
    const maxUsd = document.getElementById('budget-max-usd');
    const askEvery = document.getElementById('budget-ask-every');
    const cliffWarn = document.getElementById('budget-cliff-warn');
    const cliffTok = document.getElementById('budget-cliff-tokens');
    const wmEl = document.getElementById('budget-active-watermark');

    if (enabled) enabled.checked = Boolean(cfg.enabled);
    if (maxUsd) maxUsd.value = cfg.maxSessionUsd != null ? String(cfg.maxSessionUsd) : '5';
    if (askEvery) askEvery.checked = Boolean(cfg.askEveryExceededTool);
    if (cliffWarn) cliffWarn.checked = cfg.cliffWarnEnabled !== false;
    if (cliffTok) cliffTok.value = String(cfg.cliffWarnTokens || 180000);

    if (wmEl) {
      if (data.activeSession && data.activeSession.conversationId) {
        const a = data.activeSession;
        wmEl.textContent =
          'Active watermark: ' + fmtUSD(a.totalCostUsd) + ' · ' +
          fmtTokens(a.latestContextTokens) + ' ctx · ' +
          fmtExactInt(a.generations) + ' turns';
        wmEl.classList.remove('is-hidden');
      } else {
        wmEl.classList.add('is-hidden');
      }
    }
  }

  async function saveBudgetForm(ev) {
    ev.preventDefault();
    const statusEl = document.getElementById('budget-status-msg');
    if (statusEl) {
      statusEl.className = 'inline-status';
      statusEl.textContent = 'Saving…';
    }
    const payload = {
      enabled: Boolean(document.getElementById('budget-enabled').checked),
      maxSessionUsd: parseFloat(document.getElementById('budget-max-usd').value) || 0,
      askEveryExceededTool: Boolean(document.getElementById('budget-ask-every').checked),
      cliffWarnEnabled: Boolean(document.getElementById('budget-cliff-warn').checked),
      cliffWarnTokens: parseInt(document.getElementById('budget-cliff-tokens').value, 10) || 180000,
    };
    try {
      const res = await apiFetch('/api/budget', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      if (!res.ok) throw new Error('HTTP ' + res.status);
      state.budgetData = await res.json();
      state.budgetDirty = false;
      renderBudgetForm(state.budgetData);
      if (statusEl) statusEl.textContent = 'Guardrail saved.';
    } catch (err) {
      if (statusEl) {
        statusEl.className = 'inline-status is-error';
        statusEl.textContent = 'Save failed: ' + err.message;
      }
    }
  }

  // ==================== COMPACT SIDEBAR HUD (/hud) ====================
  function renderCompactHud(data) {
    const titleEl = document.getElementById('hud-session-title');
    const modelEl = document.getElementById('hud-model-badge');
    const confEl = document.getElementById('hud-confidence-badge');
    const ctxReadout = document.getElementById('hud-context-readout');
    const ctxBar = document.getElementById('hud-context-bar');
    const ctxSub = document.getElementById('hud-context-sub');
    const costEl = document.getElementById('hud-cost-val');
    const cacheEl = document.getElementById('hud-cache-val');
    const turnsEl = document.getElementById('hud-turns-val');
    const sigDot = document.getElementById('hud-signal-dot');
    const sigText = document.getElementById('hud-signal-text');

    if (!data || data.mode === 'empty') {
      if (titleEl) titleEl.textContent = 'No active local session';
      if (modelEl) modelEl.textContent = 'Idle';
      if (confEl) confEl.textContent = 'Local';
      if (ctxReadout) ctxReadout.textContent = '0 / 200K';
      if (ctxBar) ctxBar.style.width = '0%';
      if (ctxSub) ctxSub.textContent = 'Start a session to stream telemetry';
      if (costEl) costEl.textContent = '$0.00';
      if (cacheEl) cacheEl.textContent = '—';
      if (turnsEl) turnsEl.textContent = '0';
      if (sigDot) sigDot.className = 'signal-dot sev-info';
      if (sigText) sigText.textContent = 'Listening for local transcripts on 127.0.0.1.';
      return;
    }

    const sum = data.summary || {};
    const hud = data.hud || {};
    const isDemo = data.mode === 'demo' || state.demo;
    const conf = confidenceBadgeInfo(sum.pricingConfidence, isDemo);

    const threshold = hud.contextThresholdTokens || 200000;
    const latestCtx = sum.latestContextTokens || hud.activeContextTokens || 0;
    const peakCtx = sum.peakContextTokens || hud.peakContextTokens || latestCtx;
    const fillPct = threshold > 0 ? (latestCtx / threshold) * 100 : 0;
    const ctxState = contextStateClass(latestCtx);

    if (titleEl) {
      titleEl.textContent = data.title || 'Local Session';
      titleEl.title = data.title || '';
    }
    if (modelEl) modelEl.textContent = data.activeModel || hud.activeModel || '—';
    if (confEl) {
      confEl.textContent = conf.text;
      confEl.className = 'sub-meta-pill ' + conf.pillCls;
    }
    if (ctxReadout) ctxReadout.textContent = fmtTokens(latestCtx) + ' / ' + fmtTokens(threshold) + ' (' + fillPct.toFixed(0) + '%)';
    if (ctxBar) {
      ctxBar.style.width = Math.min(100, Math.max(0, fillPct)).toFixed(1) + '%';
      ctxBar.className = 'cliff-gauge-fill state-' + ctxState;
    }
    if (ctxSub) {
      const compactions = sum.compactionCount || 0;
      ctxSub.textContent = 'Peak ' + fmtTokens(peakCtx) + ' · ' + compactions + ' compact';
    }

    if (costEl) costEl.textContent = fmtUSD(sum.actualCostUsd || hud.sessionCostUsd);
    const warmRate = sum.warmCacheHitRate != null ? sum.warmCacheHitRate : sum.overallCacheHitRate;
    if (cacheEl) cacheEl.textContent = warmRate != null ? (Number(warmRate).toFixed(0) + '%') : '—';
    if (turnsEl) turnsEl.textContent = fmtExactInt(sum.generations || data.turnCount || 0);

    // Top signal / action line
    const alerts = Array.isArray(hud.activeAlerts) ? hud.activeAlerts : [];
    const recs = (data.governance && Array.isArray(data.governance.recommendations) ? data.governance.recommendations : []);
    if (alerts.length > 0) {
      const a = alerts[0];
      const sev = a.severity === 'critical' || a.severity === 'error' ? 'sev-crit' : a.severity === 'warning' ? 'sev-warn' : 'sev-info';
      if (sigDot) sigDot.className = 'signal-dot ' + sev;
      if (sigText) sigText.textContent = a.message;
    } else if (recs.length > 0) {
      if (sigDot) sigDot.className = 'signal-dot sev-warn';
      if (sigText) sigText.textContent = recs[0].title;
    } else {
      if (sigDot) sigDot.className = 'signal-dot sev-ok';
      if (sigText) sigText.textContent = 'Context healthy · Cache saving ' + fmtUSD(sum.cacheSavingsUsd);
    }
  }

  // ==================== EXPORT POPOVER ====================
  function positionAndToggleExportMenu(forceOpen) {
    const btn = document.getElementById('export-menu-btn');
    const menu = document.getElementById('export-menu');
    if (!btn || !menu) return;

    const shouldOpen = forceOpen != null ? forceOpen : menu.classList.contains('is-hidden');
    if (!shouldOpen) {
      menu.classList.add('is-hidden');
      btn.setAttribute('aria-expanded', 'false');
      return;
    }

    menu.classList.remove('is-hidden');
    btn.setAttribute('aria-expanded', 'true');
    const rect = btn.getBoundingClientRect();
    const menuW = menu.offsetWidth || 224;
    const left = Math.max(12, Math.min(window.innerWidth - menuW - 12, rect.right - menuW));
    const top = Math.min(window.innerHeight - 160, rect.bottom + 6);
    menu.style.left = left + 'px';
    menu.style.top = top + 'px';
  }

  async function triggerExport(format) {
    positionAndToggleExportMenu(false);
    const scope = state.route === 'history' ? 'account' : 'session';
    const q = new URLSearchParams();
    q.set('format', format);
    q.set('scope', scope);
    if (state.demo) q.set('demo', '1');
    const convId = !state.autoFollow && state.conversationId
      ? state.conversationId
      : (state.pulse && state.pulse.conversationId) || '';
    if (scope === 'session' && convId) q.set('conversationId', convId);

    try {
      const res = await apiFetch('/api/export?' + q.toString());
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const blob = await res.blob();
      const ext = format === 'markdown' ? 'md' : format;
      const fileName = 'antigravity-tracer-' + scope + '.' + ext;
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = fileName;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (err) {
      showGlobalBanner('Export failed: ' + err.message);
    }
  }

  // ==================== METRIC GLOSSARY TOOLTIPS ====================
  function showTooltipFor(target) {
    if (!tipEl || document.body.classList.contains('tips-disabled')) return;
    const key = target.getAttribute('data-tip');
    const entry = key && METRIC_GLOSSARY[key];
    if (!entry) return;

    state.activeTipTarget = target;
    if (tipTitleEl) tipTitleEl.textContent = entry.title;
    if (tipWhatEl) tipWhatEl.textContent = entry.what;
    if (tipWhyEl) tipWhyEl.textContent = entry.why;

    tipEl.classList.remove('is-hidden');
    tipEl.setAttribute('aria-hidden', 'false');

    const rect = target.getBoundingClientRect();
    const tw = tipEl.offsetWidth || 300;
    const th = tipEl.offsetHeight || 110;
    let left = rect.left + rect.width / 2 - tw / 2;
    left = Math.max(10, Math.min(window.innerWidth - tw - 10, left));
    let top = rect.bottom + 8;
    if (top + th > window.innerHeight - 10) {
      top = Math.max(10, rect.top - th - 8);
    }
    tipEl.style.left = left + 'px';
    tipEl.style.top = top + 'px';
  }

  function hideTooltip() {
    if (!tipEl) return;
    state.activeTipTarget = null;
    tipEl.classList.add('is-hidden');
    tipEl.setAttribute('aria-hidden', 'true');
  }

  function initTooltips() {
    let savedDisabled = false;
    try {
      savedDisabled = window.localStorage.getItem('tracer_tips_disabled') === '1';
    } catch {
      // Ignore storage error.
    }
    document.body.classList.toggle('tips-disabled', savedDisabled);
    const tipsBtn = document.getElementById('tips-toggle-btn');
    if (tipsBtn) {
      tipsBtn.classList.toggle('is-active', !savedDisabled);
      tipsBtn.setAttribute('aria-pressed', String(!savedDisabled));
      tipsBtn.addEventListener('click', () => {
        const nextDisabled = !document.body.classList.contains('tips-disabled');
        document.body.classList.toggle('tips-disabled', nextDisabled);
        tipsBtn.classList.toggle('is-active', !nextDisabled);
        tipsBtn.setAttribute('aria-pressed', String(!nextDisabled));
        if (nextDisabled) hideTooltip();
        try {
          window.localStorage.setItem('tracer_tips_disabled', nextDisabled ? '1' : '0');
        } catch {
          // Ignore.
        }
      });
    }

    document.addEventListener('pointerover', (e) => {
      const el = e.target && e.target.closest ? e.target.closest('[data-tip]') : null;
      if (el) showTooltipFor(el);
    });
    document.addEventListener('pointerout', (e) => {
      if (!state.activeTipTarget) return;
      const related = e.relatedTarget && e.relatedTarget.closest ? e.relatedTarget.closest('[data-tip]') : null;
      if (related !== state.activeTipTarget) hideTooltip();
    });
    document.addEventListener('focusin', (e) => {
      const el = e.target && e.target.closest ? e.target.closest('[data-tip]') : null;
      if (el) showTooltipFor(el);
    });
    document.addEventListener('focusout', () => hideTooltip());
  }

  // ==================== WIRE EVENTS & BOOT ====================
  function bindEvents() {
    document.querySelectorAll('[data-route]').forEach((link) => {
      link.addEventListener('click', (e) => {
        e.preventDefault();
        const route = link.getAttribute('data-route');
        if (route) navigateTo(route, true);
      });
    });

    window.addEventListener('popstate', () => {
      detectRouteFromLocation();
      syncRouteUI();
      connectStreamAndFetch();
    });

    const toggleTheme = () => {
      const current = document.documentElement.getAttribute('data-theme');
      applyTheme(current === 'light' ? 'dark' : 'light', true);
    };
    const themeBtn = document.getElementById('theme-toggle-btn');
    if (themeBtn) themeBtn.addEventListener('click', toggleTheme);
    const hudThemeBtn = document.getElementById('hud-theme-btn');
    if (hudThemeBtn) hudThemeBtn.addEventListener('click', toggleTheme);

    const toggleDemo = () => {
      state.demo = !state.demo;
      const url = buildUrlForRoute(state.compact ? 'hud' : state.route);
      window.history.replaceState({}, '', url);
      syncRouteUI();
      connectStreamAndFetch();
    };
    const demoBtn = document.getElementById('demo-mode-btn');
    if (demoBtn) demoBtn.addEventListener('click', toggleDemo);
    const emptyDemoBtn = document.getElementById('empty-demo-btn');
    if (emptyDemoBtn) {
      emptyDemoBtn.addEventListener('click', () => {
        if (!state.demo) toggleDemo();
      });
    }

    const afBtn = document.getElementById('autofollow-btn');
    if (afBtn) {
      afBtn.addEventListener('click', () => {
        state.autoFollow = !state.autoFollow;
        if (state.autoFollow) {
          state.conversationId = '';
        } else if (state.pulse && state.pulse.conversationId) {
          state.conversationId = state.pulse.conversationId;
        }
        window.history.replaceState({}, '', buildUrlForRoute(state.route));
        syncRouteUI();
        renderSessionPicker();
        connectStreamAndFetch();
      });
    }

    const picker = document.getElementById('session-picker');
    if (picker) {
      picker.addEventListener('change', () => {
        const val = picker.value;
        if (!val) {
          state.autoFollow = true;
          state.conversationId = '';
        } else {
          state.autoFollow = false;
          state.conversationId = val;
        }
        window.history.replaceState({}, '', buildUrlForRoute(state.route));
        syncRouteUI();
        connectStreamAndFetch();
      });
    }

    const diagExpand = document.getElementById('diagnostics-expand-btn');
    if (diagExpand) {
      diagExpand.addEventListener('click', () => {
        state.showAllDiagnostics = !state.showAllDiagnostics;
        if (state.pulse) renderContextBreakdownAndWaste(state.pulse);
      });
    }

    const toolsExpand = document.getElementById('tools-expand-btn');
    if (toolsExpand) {
      toolsExpand.addEventListener('click', () => {
        state.showAllTools = !state.showAllTools;
        if (state.pulse) renderToolsAndSubagents(state.pulse);
      });
    }

    // History window toggle
    document.querySelectorAll('.seg-btn[data-window]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const w = btn.getAttribute('data-window');
        if (!w || w === state.historyWindow) return;
        state.historyWindow = w;
        document.querySelectorAll('.seg-btn[data-window]').forEach((b) => {
          const act = b.getAttribute('data-window') === w;
          b.classList.toggle('is-active', act);
          b.setAttribute('aria-pressed', String(act));
        });
        connectStreamAndFetch();
      });
    });

    // History search filter
    const searchInput = document.getElementById('history-search-input');
    if (searchInput) {
      searchInput.addEventListener('input', () => {
        state.historySearch = searchInput.value;
        if (state.overall) {
          const list = state.overall.allSessions && state.overall.allSessions.length > 0
            ? state.overall.allSessions
            : state.overall.topSessions || [];
          renderHistorySessionsTable(list);
        }
      });
    }

    // Pricing & Doctor & Budget actions
    const savePricingBtn = document.getElementById('pricing-save-btn');
    if (savePricingBtn) savePricingBtn.addEventListener('click', savePricingCard);
    const resetPricingBtn = document.getElementById('pricing-reset-btn');
    if (resetPricingBtn) resetPricingBtn.addEventListener('click', resetPricingCard);
    const doctorRefreshBtn = document.getElementById('doctor-refresh-btn');
    if (doctorRefreshBtn) doctorRefreshBtn.addEventListener('click', () => fetchDiagnosticsNow(false));

    const budgetForm = document.getElementById('budget-form');
    if (budgetForm) {
      budgetForm.addEventListener('submit', saveBudgetForm);
      budgetForm.addEventListener('input', () => {
        state.budgetDirty = true;
      });
      budgetForm.addEventListener('change', () => {
        state.budgetDirty = true;
      });
    }

    // Export popover
    const exportBtn = document.getElementById('export-menu-btn');
    if (exportBtn) {
      exportBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        positionAndToggleExportMenu();
      });
    }
    document.querySelectorAll('#export-menu [data-export-format]').forEach((item) => {
      item.addEventListener('click', () => {
        const fmt = item.getAttribute('data-export-format');
        if (fmt) triggerExport(fmt);
      });
    });
    document.addEventListener('click', (e) => {
      const menu = document.getElementById('export-menu');
      const btn = document.getElementById('export-menu-btn');
      if (!menu || menu.classList.contains('is-hidden')) return;
      if (!menu.contains(e.target) && e.target !== btn) {
        positionAndToggleExportMenu(false);
      }
    });
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        positionAndToggleExportMenu(false);
        hideTooltip();
      }
    });

    // Sidecar workspace sync
    if (window.sidecar && typeof window.sidecar.onWorkspaceChange === 'function') {
      window.sidecar.onWorkspaceChange((uris) => {
        if (Array.isArray(uris) && uris.length > 0 && uris[0] !== state.workspace) {
          state.workspace = uris[0];
          if (state.autoFollow) connectStreamAndFetch();
        }
      });
    }
  }

  function boot() {
    applyTheme(resolveInitialTheme(), false);
    detectRouteFromLocation();
    initTooltips();
    bindEvents();
    syncRouteUI();
    connectStreamAndFetch();

    // Update live relative freshness badge every 1s with zero layout shift
    window.setInterval(renderFreshnessBadge, 1000);
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }
})();
