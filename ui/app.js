/* Antigravity Tracer — Local Session Telemetry HUD */
(function () {
  'use strict';

  const CLIFF_TOKENS = 200000;
  const WARN_TOKENS = 150000;
  const CRIT_TOKENS = 180000;

  const METRIC_GLOSSARY = {
    local_only: {
      title: '100% Local-Only Runtime',
      what: 'Reads local Antigravity transcripts strictly on 127.0.0.1 with zero outbound network calls.',
      why: 'Why it matters: Private source code, prompts, and cost data never leave your workstation.',
    },
    live_freshness: {
      title: 'Live 1s SSE Freshness',
      what: 'Real-time Server-Sent Events stream checking active transcripts, subagents, and local pricing every second.',
      why: 'Why it matters: New agent turns, cache drops, and subagent spend appear automatically with zero manual reload.',
    },
    auto_follow: {
      title: 'Auto-Follow Latest Session',
      what: 'Automatically switches the HUD when a newer local Antigravity conversation begins writing turns.',
      why: 'Why it matters: Keeps your live telemetry pinned to the conversation you are actively coding in.',
    },
    demo_mode: {
      title: 'Synthetic Demo Mode',
      what: 'Loads a deterministic, client-safe multi-agent dataset without reading personal local transcripts or ~/.gemini configs.',
      why: 'Why it matters: Lets you walk clients through every feature and rate-card recalculation with zero secret exposure.',
    },
    tips_toggle: {
      title: 'Metric Glossary Tooltips',
      what: 'Toggles plain-English metric explanations when hovering or focusing labeled telemetry elements.',
      why: 'Why it matters: Makes FinOps terms like 200K context guide and warm cache hit rate clear for every reader.',
    },
    local_export: {
      title: 'Sanitized Local Export',
      what: 'Downloads a local Markdown, JSON, or CSV telemetry summary with tokens, keys, emails, and home paths redacted.',
      why: 'Why it matters: Produces clean, client-shareable cost receipts with zero raw prompts or secrets.',
    },
    clearance_status: {
      title: 'Session Context Health Status',
      what: 'Instant context-hygiene status derived from 200K context headroom across the parent and all subagents: CLEAR, WATCH, or HIGH.',
      why: 'Why it matters: Gemini 4 & 3.x Flash are flat-priced to 1M, but crossing 200K increases latency and context rot (and triggers 1.5x–2x surcharges on Gemini 3.1/2.5 Pro).',
    },
    cost_reconciliation: {
      title: 'Parent + Subagent Cost Reconciliation',
      what: 'Exact mathematical split showing Parent turns plus recursive Subagent turns equaling the full Session Total.',
      why: 'Why it matters: Multi-agent swarms often spend 70–90% in child workers; reconciling both prevents hidden cost surprises.',
    },
    active_model: {
      title: 'Active Model Identifier',
      what: 'Most recent model recorded in the session transcript, mapped to its local pricing tier.',
      why: 'Why it matters: Model selection is the single largest multiplier on per-turn USD spend.',
    },
    workspace_cwd: {
      title: 'Session Workspace Directory',
      what: 'Local project directory associated with the inspected transcript.',
      why: 'Why it matters: Confirms which repository and branch are driving token usage.',
    },
    pricing_confidence: {
      title: 'Measured Tokens vs. Rate-Card USD',
      what: 'Token counts are measured verbatim from transcript_full.jsonl; USD is computed deterministically from your local pricing.json rate card.',
      why: 'Why it matters: Separates exact disk measurements from configurable pricing assumptions so every dollar is auditable.',
    },
    session_cost_usd: {
      title: 'Reconciled Session Cost (USD)',
      what: 'Combined Parent + Subagent cost computed from measured input, cache-read, and output tokens against your local rate card.',
      why: 'Why it matters: Tracks true end-to-end cost of the task including every spawned worker.',
    },
    context_cliff_200k: {
      title: '200K Context Hygiene Guide',
      what: 'Active parent context fill versus the 200,000-token context-rot benchmark, plus peak fill and >200K turns across the entire agent tree.',
      why: 'Why it matters: Gemini 4 (Carbon/Argon/Neon/Hydrogen) & 3.x Flash are flat-priced to 1M (no >200K surcharge), but staying under 200K prevents attention degradation and latency spikes. (Gemini 3.1 Pro & legacy 2.5 Pro still surcharge 1.5x–2x above 200K.)',
    },
    warm_cache_hit: {
      title: 'Warm Prompt Cache Hit Rate',
      what: 'Share of prompt tokens served from warm prefix cache across steady-state turns (excluding Turn 1 and post-compaction rebuilds).',
      why: 'Why it matters: Warm prefix caching cuts prompt input cost by 90–95% on Gemini 4 & 3.x; sudden drops reveal prefix mutations or TTL expiries.',
    },
    turns_subagents: {
      title: 'Turns, Subagents & Errors',
      what: 'Total billed LLM generations (including token-bearing checkpoints), spawned child agents, and detected tool/shell errors.',
      why: 'Why it matters: High turn counts paired with tool errors highlight retry loops burning extra tokens.',
    },
    turn_timeline: {
      title: 'Turn-by-Turn Context & Cache Profile',
      what: 'Stacked vector profile showing cached prompt tokens versus fresh uncached input per generation against the 200K context-hygiene guide line.',
      why: 'Why it matters: Makes context growth, compaction drops, and cold cache flushes immediately visible.',
    },
    turn_ledger: {
      title: 'Verifiable Turn Ledger',
      what: 'Exact generation-by-generation table of measured cached tokens, new input tokens, output tokens, and rate-card USD.',
      why: 'Why it matters: Lets engineers and clients audit every row and verify that individual turns sum to the agent total.',
    },
    measured_vs_estimated: {
      title: 'Measured vs. Estimated Provenance',
      what: 'Measured values come verbatim from transcript token fields; Estimated values apportion context categories by payload byte share.',
      why: 'Why it matters: Ensures heuristic breakdowns are never mistaken for official billing counters.',
    },
    turn_cache: {
      title: 'Cached Prompt Tokens',
      what: 'Measured prefix tokens served from prompt cache at discounted cache-read rates.',
      why: 'Why it matters: High cached share keeps long multi-turn sessions affordable.',
    },
    turn_input: {
      title: 'Fresh Uncached Input Tokens',
      what: 'Measured new prompt tokens billed at full input rate on this turn.',
      why: 'Why it matters: Spikes in new input signal large tool outputs, new files, or cold cache misses.',
    },
    turn_output: {
      title: 'Model Output Tokens',
      what: 'Measured generated tokens (reasoning, text, and tool call arguments) billed at output rate.',
      why: 'Why it matters: Output tokens carry the highest per-token rate on frontier models.',
    },
    turn_cost: {
      title: 'Turn Rate-Card Cost (USD)',
      what: 'Deterministic USD cost for this turn using your active local pricing.json tier rates (flat to 1M on Gemini 4 & 3.x Flash; >200K surcharge applies only to Gemini 3.1/2.5 Pro).',
      why: 'Why it matters: Pinpoints exact expensive turns so optimization targets real drivers.',
    },
    model_breakdown: {
      title: 'Measured Tokens by Model',
      what: 'Exact measured token totals and generation counts grouped by model identifier across the parent and all subagents.',
      why: 'Why it matters: Provides a clean reconciliation table verifying every token billed across mixed-model swarms.',
    },
    agent_reconciliation_gate: {
      title: 'Agent Reconciliation Gate',
      what: 'Interactive breakdown of the Parent session and every spawned Subagent showing turns, peak context, cache %, share, and exact USD.',
      why: 'Why it matters: Click any row to inspect that exact agent’s turn timeline and ledger while confirming every row sums to 100%.',
    },
    context_breakdown: {
      title: 'Estimated Context Breakdown',
      what: 'Byte-proportioned estimate showing how files, system rules, shell outputs, and subagent payloads fill the latest prompt window.',
      why: 'Why it matters: Identifies which input category is driving context growth and forward carry cost.',
    },
    avoidable_waste: {
      title: 'Avoidable Waste Total',
      what: 'Estimated extra USD spent on cold cache flushes and repeated identical file-range reads.',
      why: 'Why it matters: Highlights zero-quality-loss savings achievable through cache hygiene and scoped reads.',
    },
    waste_signals: {
      title: 'Waste & Reliability Signals',
      what: 'Specific cold cache misses, duplicate file reads, and >200K surcharge events (on Pro tiers that surcharge) detected in the session.',
      why: 'Why it matters: Gives concrete, turn-referenced actions to reduce token burn.',
    },
    tools_breakdown: {
      title: 'Tools & Reliability',
      what: 'Call counts, non-zero exit / tool errors, output volume, and estimated forward context carry cost per tool.',
      why: 'Why it matters: Verbose or failing commands inflate every subsequent turn in the conversation.',
    },
    carry_cost: {
      title: 'Estimated Forward Carry Cost',
      what: 'Estimated cumulative cost of re-sending a tool’s output tokens across subsequent turns until compaction or session end.',
      why: 'Why it matters: Large early outputs cost far more over a 30-turn session than their single-turn size implies.',
    },
    history_spend: {
      title: 'Total Local Window Spend',
      what: 'Reconciled USD spend across all indexed root sessions and their subagents inside the selected window.',
      why: 'Why it matters: Tracks local workstation burn trends across 7D, 30D, and All Indexed history.',
    },
    history_sessions: {
      title: 'Indexed Local Sessions',
      what: 'Count of root Antigravity sessions discovered on disk plus their child subagents and total generations.',
      why: 'Why it matters: Provides context for average spend per session and multi-agent delegation volume.',
    },
    history_cache: {
      title: 'Portfolio Warm Cache Efficiency',
      what: 'Weighted warm cache hit percentage and total USD saved versus uncached list baseline across the window.',
      why: 'Why it matters: Shows whether prompt caching stays consistently healthy across projects.',
    },
    daily_trend: {
      title: 'Daily Spend & Cache Trend',
      what: 'Combined bar-and-line chart comparing daily local USD spend against daily cache hit percentage.',
      why: 'Why it matters: Spots spend spikes caused by cache regressions or heavy multi-agent days.',
    },
    history_table: {
      title: 'Indexed Local Sessions Table',
      what: 'Filterable list of local sessions ranked by recency; click any row to inspect its live turn ledger.',
      why: 'Why it matters: Enables rapid post-session audits and cross-session comparison.',
    },
    workspaces_mix: {
      title: 'Workspace Cost Attribution',
      what: 'Local spend and cache efficiency grouped by project directory.',
      why: 'Why it matters: Shows which client repositories consume the largest share of local AI spend.',
    },
    model_tier_mix: {
      title: 'Model Tier Mix',
      what: 'Distribution of generations and USD spend across Gemini 4 (Carbon/Neon/Hydrogen), Gemini 3.x, Claude 5.5, and legacy tiers.',
      why: 'Why it matters: Verifies whether routine read-only tasks are routed to lighter tiers.',
    },
    pricing_rate_card: {
      title: 'Local Pricing Rate Card',
      what: 'Editable USD-per-1M-token rates stored locally in pricing.json (Gemini 4 & 3.x Flash are flat to 1M; >200K columns apply only to Gemini 3.1/2.5 Pro or custom overrides).',
      why: 'Why it matters: Lets you match custom negotiated rates or updated provider list prices with instant recalculation.',
    },
    turn0_doctor: {
      title: 'Turn-0 Context Tax Doctor',
      what: 'Audits static prompt overhead from local rules, plugins, skills, and MCP tool schemas against a 20K budget.',
      why: 'Why it matters: Turn-0 bloat is paid on every turn of every session and consumes working context headroom.',
    },
    budget_guardrail: {
      title: 'Local Session Budget & Context Guardrail',
      what: 'Opt-in local alerts for maximum session USD spend, context-rot / cold-cache /compact hints, and unbounded large-file reads.',
      why: 'Why it matters: Prevents runaway spend and context bloat at ingestion time while keeping every check 100% local.',
    },
    privacy_verification: {
      title: 'Local Privacy & Math Transparency',
      what: 'Summary of Antigravity Tracer’s zero-egress architecture, measured-vs-estimated discipline, and export redaction.',
      why: 'Why it matters: Gives security teams and clients clear assurance before adopting the tool locally.',
    },
    skill_triggers: {
      title: 'Skill Triggers & Slash Workflows',
      what: 'Tracks which SKILL.md instruction bundles and slash workflows (/swarm, /compact, etc.) were loaded during this session.',
      why: 'Why it matters: Bloated skills (>12 KB entry) and repeated skill reads add forward context carry cost on every remaining turn.',
    },
    top_context_consumers: {
      title: 'Top Context Consumers',
      what: 'Largest individual file reads, shell commands, and subagent payloads injected into the conversation context.',
      why: 'Why it matters: Pinpoints the exact files or commands driving prompt growth and forward carry spend.',
    },
    cold_miss_breakdown: {
      title: 'Prefix Cache Cold-Miss Breakdown',
      what: 'Groups prompt cache misses by root cause (prefix mutation, TTL expiry, model switch) and highlights the costliest parent turns.',
      why: 'Why it matters: Eliminating avoidable prefix mutations and mid-session model switches keeps prompt caching above 85%.',
    },
    duplicate_reads: {
      title: 'Duplicate File-Range Reads',
      what: 'Detects identical file line-range re-reads (exact repeats) versus normal multi-range sliced reads across turns.',
      why: 'Why it matters: Re-reading identical file ranges wastes input tokens and carries forward without adding new information.',
    },
    tool_kpis: {
      title: 'Tool Use & Latency KPIs',
      what: 'Session-tree tool volume, error rate, MCP server usage, and truncated output count.',
      why: 'Why it matters: High error or truncation rates signal noisy commands and retry loops burning tokens.',
    },
    history_tools: {
      title: 'Cross-Session Tool Use',
      what: 'Most-used tools ranked across all indexed sessions in the selected window with error counts, output bytes, and carry USD.',
      why: 'Why it matters: Highlights workstation-wide tool habits that drive recurring token overhead.',
    },
    history_skills: {
      title: 'Cross-Session Skill & Workflow Adoption',
      what: 'Aggregated skill reads and slash workflow counts across indexed sessions in the selected window.',
      why: 'Why it matters: Shows which skills deliver repeated value and which bloated skills warrant trimming.',
    },
    compact_readiness: {
      title: 'Context Cleaning & /compact Readiness',
      what: 'Deterministic guidance computed from active context size, idle time since the last transcript write, and warm prefix cache hit rate.',
      why: 'Why it matters: Compacting mid-burst breaks a warm 95% prefix cache, while compacting after a 5+ min idle gap clears bloat for free.',
    },
  };

  const tipEl = document.getElementById('metric-tooltip');
  const tipTitleEl = document.getElementById('metric-tooltip-title');
  const tipWhatEl = document.getElementById('metric-tooltip-what');
  const tipWhyEl = document.getElementById('metric-tooltip-why');

  const params = new URLSearchParams(window.location.search);
  const state = {
    compact: window.location.pathname.replace(/\/+$/, '') === '/hud' || params.get('compact') === '1' || params.get('compact') === 'true',
    route: 'live',
    demo: params.get('demo') === '1' || params.get('demo') === 'true',
    autoFollow: params.get('conversationId') ? false : true,
    conversationId: params.get('conversationId') || '',
    inspectedAgentId: '',
    inspectedPulse: null,
    workspace: params.get('workspace') || '',
    historyWindow: '7d',
    historySearch: '',
    tipsEnabled: true,
    showAllWaste: false,
    showAllTools: false,
    showAllSkills: false,
    showAllConsumers: false,
    rootPulse: null,
    overall: null,
    pricing: null,
    pricingDirty: false,
    audit: null,
    budget: null,
    budgetDirty: false,
    conversations: [],
    lastServerTimeMs: 0,
    lastReceivedAtMs: 0,
    sseStatus: 'connecting',
    sseSource: null,
    sseReconnectTimer: null,
  };

  function resolveRouteFromPath(pathname) {
    const clean = (pathname || '/').replace(/\/+$/, '') || '/';
    if (clean === '/hud') return 'hud';
    if (clean === '/history') return 'history';
    if (clean === '/diagnostics') return 'diagnostics';
    return 'live';
  }

  state.route = state.compact ? 'hud' : resolveRouteFromPath(window.location.pathname);

  function apiFetch(url, options) {
    if (window.sidecar && typeof window.sidecar.fetch === 'function') {
      return window.sidecar.fetch(url, options);
    }
    return window.fetch.call(window, url, options);
  }

  function esc(str) {
    return String(str == null ? '' : str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function fmtTokens(n) {
    const v = Number(n) || 0;
    if (v >= 1000000) return (v / 1000000).toFixed(2) + 'M';
    if (v >= 100000) return (v / 1000).toFixed(1) + 'K';
    if (v >= 10000) return (v / 1000).toFixed(1) + 'K';
    if (v >= 1000) return (v / 1000).toFixed(2) + 'K';
    return String(Math.round(v));
  }

  function fmtInt(n) {
    return Math.round(Number(n) || 0).toLocaleString('en-US');
  }

  function fmtUSD(v) {
    const n = Number(v) || 0;
    if (n >= 10) return '$' + n.toFixed(2);
    if (n >= 1) return '$' + n.toFixed(2);
    if (n >= 0.01) return '$' + n.toFixed(3);
    return '$' + n.toFixed(4);
  }

  function fmtUSDExact(v) {
    const n = Number(v) || 0;
    if (n >= 10) return '$' + n.toFixed(3);
    return '$' + n.toFixed(4);
  }

  function fmtBytes(b) {
    const n = Number(b) || 0;
    if (n >= 1048576) return (n / 1048576).toFixed(1) + ' MB';
    if (n >= 1024) return (n / 1024).toFixed(1) + ' KB';
    return n + ' B';
  }

  function fmtPct(v) {
    if (v == null || Number.isNaN(Number(v))) return '—';
    return Number(v).toFixed(1) + '%';
  }

  function fmtDurationMs(ms) {
    if (ms == null || Number.isNaN(Number(ms))) return '—';
    const n = Number(ms);
    if (n <= 0) return '—';
    if (n >= 60000) return (n / 60000).toFixed(1) + 'm';
    if (n >= 1000) return (n / 1000).toFixed(1) + 's';
    return Math.round(n) + 'ms';
  }

  function formatCauseLabel(cause) {
    if (cause === 'prefix_mutation') return 'Prefix Mutation';
    if (cause === 'ttl_expiry') return 'TTL Expiry';
    if (cause === 'model_switch') return 'Model Switch';
    if (cause === 'compaction') return 'Compaction';
    return String(cause || 'unknown').replace(/_/g, ' ');
  }

  function formatKindLabel(kind) {
    if (kind === 'file_reads') return 'File';
    if (kind === 'shell_outputs') return 'Shell';
    if (kind === 'subagent_mcp') return 'Sub/MCP';
    if (kind === 'system_schemas') return 'System';
    if (kind === 'model_thinking_output') return 'Output';
    if (kind === 'user_prompts') return 'Prompt';
    return kind ? String(kind).replace(/_/g, ' ') : 'Tool';
  }

  function formatCategoryBadge(cat) {
    const c = String(cat || 'other').toLowerCase();
    const extraCls = c === 'mcp' ? ' is-mcp' : c === 'shell' ? ' is-shell' : '';
    return '<span class="cat-pill' + extraCls + '">' + esc(c) + '</span>';
  }

  function renderSlashPillsHTML(workflows) {
    return (workflows || []).map(function (wf) {
      return (
        '<span class="workflow-pill">' +
        '<span>' + esc(wf.name) + '</span>' +
        '<span class="workflow-pill-count">' + fmtInt(wf.count) + '</span>' +
        '</span>'
      );
    }).join('');
  }

  function fmtRelTime(isoOrMs) {
    if (!isoOrMs) return '—';
    const ms = typeof isoOrMs === 'number' ? isoOrMs : Date.parse(isoOrMs);
    if (!ms || Number.isNaN(ms)) return '—';
    const diffSec = Math.max(0, Math.floor((Date.now() - ms) / 1000));
    if (diffSec < 60) return diffSec + 's ago';
    if (diffSec < 3600) return Math.floor(diffSec / 60) + 'm ago';
    if (diffSec < 86400) return Math.floor(diffSec / 3600) + 'h ago';
    return Math.floor(diffSec / 86400) + 'd ago';
  }

  function shortPath(p) {
    if (!p) return '—';
    const parts = String(p).replace(/\\/g, '/').split('/').filter(Boolean);
    if (parts.length <= 2) return '/' + parts.join('/');
    return '…/' + parts.slice(-2).join('/');
  }

  function confidenceLabel(conf, hasOverrides) {
    if (conf === 'estimated_auto') return '~Est (Auto)';
    if (conf === 'mixed') return '~Est (Mixed)';
    return hasOverrides ? 'Custom Card' : 'Rate Card';
  }

  // ==================== THEME & SIDECAR SYNC ====================
  function applyTheme(mode, persist) {
    const resolved = mode === 'dark' ? 'dark' : 'light';
    document.documentElement.setAttribute('data-theme', resolved);
    const sun = document.getElementById('theme-icon-sun');
    const moon = document.getElementById('theme-icon-moon');
    if (sun && moon) {
      sun.hidden = resolved === 'light';
      moon.hidden = resolved === 'dark';
    }
    if (persist) {
      try {
        localStorage.setItem('tracer_theme', resolved);
      } catch (_) {}
    }
  }

  function initTheme() {
    const forced = params.get('theme');
    if (forced === 'light' || forced === 'dark') {
      applyTheme(forced, false);
      return;
    }
    let stored = '';
    try {
      stored = localStorage.getItem('tracer_theme') || '';
    } catch (_) {}
    if (stored === 'light' || stored === 'dark') {
      applyTheme(stored, false);
      return;
    }
    const existing = document.documentElement.getAttribute('data-theme');
    if (existing === 'light' || existing === 'dark') {
      applyTheme(existing, false);
      return;
    }
    const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
    applyTheme(prefersDark ? 'dark' : 'light', false);
  }

  window.addEventListener('message', function (ev) {
    if (ev.data && ev.data.type === 'theme-change') {
      const payload = ev.data.payload || {};
      const tt = String(payload.themeType || '').toLowerCase();
      if (tt.includes('dark')) applyTheme('dark', false);
      else if (tt.includes('light')) applyTheme('light', false);
    }
  });

  if (window.sidecar && typeof window.sidecar.onWorkspaceChange === 'function') {
    window.sidecar.onWorkspaceChange(function (uris) {
      if (Array.isArray(uris) && uris.length > 0 && !state.conversationId) {
        state.workspace = uris[0];
        if (state.route === 'live' || state.compact) {
          connectStream();
        }
      }
    });
  }

  // ==================== TOOLTIPS ====================
  function showTooltipFor(target) {
    if (!state.tipsEnabled || !tipEl || !target) return;
    const key = target.getAttribute('data-tip');
    const entry = key && METRIC_GLOSSARY[key];
    if (!entry) return;
    tipTitleEl.textContent = entry.title;
    tipWhatEl.textContent = entry.what;
    tipWhyEl.textContent = entry.why;
    tipEl.hidden = false;

    const rect = target.getBoundingClientRect();
    const tw = tipEl.offsetWidth || 290;
    const th = tipEl.offsetHeight || 96;
    let left = rect.left;
    if (left + tw > window.innerWidth - 12) left = window.innerWidth - tw - 12;
    if (left < 12) left = 12;
    let top = rect.bottom + 8;
    if (top + th > window.innerHeight - 12) top = rect.top - th - 8;
    if (top < 12) top = 12;
    tipEl.style.left = left + 'px';
    tipEl.style.top = top + 'px';
  }

  function hideTooltip() {
    if (tipEl) tipEl.hidden = true;
  }

  document.addEventListener('pointerover', function (e) {
    const el = e.target && e.target.closest ? e.target.closest('[data-tip]') : null;
    if (el) showTooltipFor(el);
  });
  document.addEventListener('pointerout', function (e) {
    const el = e.target && e.target.closest ? e.target.closest('[data-tip]') : null;
    if (el) hideTooltip();
  });
  document.addEventListener('focusin', function (e) {
    const el = e.target && e.target.closest ? e.target.closest('[data-tip]') : null;
    if (el) showTooltipFor(el);
  });
  document.addEventListener('focusout', hideTooltip);

  // ==================== STATUS FRESHNESS CLOCK ====================
  function updateFreshnessClock() {
    const pill = document.getElementById('live-status-pill');
    const txt = document.getElementById('live-status-text');
    const hudPill = document.getElementById('hud-status-pill');
    const hudTxt = document.getElementById('hud-status-text');

    let cls = 'is-connecting';
    let label = 'Connecting...';
    let shortLabel = 'Syncing';

    if (state.demo) {
      cls = 'is-demo';
      label = 'Demo · Synthetic';
      shortLabel = 'Demo';
    } else if (state.sseStatus === 'reconnecting') {
      cls = 'is-reconnecting';
      label = 'Reconnecting...';
      shortLabel = 'Retry';
    } else if (state.rootPulse && state.rootPulse.mode === 'empty') {
      cls = 'is-empty';
      label = 'Local · No data';
      shortLabel = 'Empty';
    } else if (state.lastReceivedAtMs > 0) {
      const elapsedSec = Math.max(0, Math.floor((Date.now() - state.lastReceivedAtMs) / 1000));
      cls = 'is-live';
      label = elapsedSec <= 1 ? 'Live · Updated 1s' : 'Live · ' + elapsedSec + 's ago';
      shortLabel = elapsedSec <= 1 ? 'Live' : elapsedSec + 's';
    }

    if (pill && txt) {
      pill.className = 'status-pill ' + cls;
      txt.textContent = label;
    }
    if (hudPill && hudTxt) {
      hudPill.className = 'hud-status-pill ' + cls;
      hudTxt.textContent = shortLabel;
    }
  }

  // ==================== QUERY BUILDERS ====================
  function buildPulseQuery(overrideConvId) {
    const q = new URLSearchParams();
    if (state.demo) q.set('demo', '1');
    if (state.compact && !overrideConvId) q.set('compact', '1');
    const cid = overrideConvId !== undefined ? overrideConvId : state.conversationId;
    if (cid) {
      q.set('conversationId', cid);
    } else if (state.autoFollow) {
      q.set('autoFollow', '1');
    } else if (state.workspace) {
      q.set('workspace', state.workspace);
    }
    if (!state.compact) q.set('turns', '1');
    return q.toString();
  }

  function buildStreamQuery() {
    const q = new URLSearchParams();
    q.set('scope', state.route === 'history' ? 'overall' : 'pulse');
    if (state.demo) q.set('demo', '1');
    if (state.compact) q.set('compact', '1');
    if (state.route === 'history') {
      q.set('window', state.historyWindow);
    } else if (state.conversationId) {
      q.set('conversationId', state.conversationId);
    } else if (state.autoFollow) {
      q.set('autoFollow', '1');
    } else if (state.workspace) {
      q.set('workspace', state.workspace);
    }
    return q.toString();
  }

  // ==================== DATA FETCHERS ====================
  async function fetchLivePulse() {
    try {
      const res = await apiFetch('/api/pulse?' + buildPulseQuery());
      if (!res.ok) return;
      const data = await res.json();
      handlePulsePayload(data);
    } catch (_) {}
  }

  async function fetchInspectedSubagent(subId) {
    if (!subId) {
      state.inspectedAgentId = '';
      state.inspectedPulse = null;
      renderLiveView();
      return;
    }
    state.inspectedAgentId = subId;
    renderAgentGate();
    try {
      const res = await apiFetch('/api/pulse?' + buildPulseQuery(subId));
      if (!res.ok) return;
      const data = await res.json();
      if (state.inspectedAgentId === subId) {
        state.inspectedPulse = data;
        renderLiveView();
      }
    } catch (_) {}
  }

  async function fetchOverall() {
    try {
      const q = new URLSearchParams({ window: state.historyWindow });
      if (state.demo) q.set('demo', '1');
      const res = await apiFetch('/api/overall?' + q.toString());
      if (!res.ok) return;
      state.overall = await res.json();
      renderHistoryView();
    } catch (_) {}
  }

  function buildAuditQuery(bustCache) {
    const qAudit = new URLSearchParams();
    if (state.demo) qAudit.set('demo', '1');
    const ws = state.workspace || (state.rootPulse && state.rootPulse.cwd) || '';
    if (ws) qAudit.set('cwd', ws);
    if (bustCache) qAudit.set('_t', String(Date.now()));
    return qAudit.toString();
  }

  async function rescanDoctor() {
    const btn = document.getElementById('doctor-refresh-btn');
    const metaEl = document.getElementById('doctor-scan-meta');
    if (btn) {
      btn.disabled = true;
      btn.textContent = 'Scanning…';
    }
    if (metaEl) {
      metaEl.textContent = 'Scanning local rules, plugins, skills & MCP schemas on disk…';
    }
    try {
      const qs = buildAuditQuery(true);
      const aRes = await apiFetch('/api/audit' + (qs ? '?' + qs : ''), { cache: 'no-store' });
      if (!aRes.ok) throw new Error('HTTP ' + aRes.status);
      state.audit = await aRes.json();
      renderDoctorPanel();
      renderDiagnosticsSignalBand();
      if (btn) btn.textContent = 'Scanned ✓';
    } catch (err) {
      if (metaEl) metaEl.textContent = 'Re-scan failed: ' + (err && err.message ? err.message : 'local server unreachable');
      if (btn) btn.textContent = 'Retry';
    } finally {
      setTimeout(function () {
        if (btn) {
          btn.disabled = false;
          btn.textContent = 'Re-scan';
        }
      }, 1400);
    }
  }

  async function fetchDiagnostics() {
    const qs = buildAuditQuery(true);
    try {
      const [pRes, aRes, bRes] = await Promise.all([
        apiFetch('/api/pricing', { cache: 'no-store' }),
        apiFetch('/api/audit' + (qs ? '?' + qs : ''), { cache: 'no-store' }),
        apiFetch('/api/budget', { cache: 'no-store' }),
      ]);
      if (pRes.ok) {
        state.pricing = await pRes.json();
        if (!state.pricingDirty) renderPricingTable();
      }
      if (aRes.ok) {
        state.audit = await aRes.json();
        renderDoctorPanel();
      }
      if (bRes.ok) {
        state.budget = await bRes.json();
        if (!state.budgetDirty) renderBudgetForm();
      }
      renderDiagnosticsSignalBand();
    } catch (_) {}
  }

  // ==================== SSE STREAMING ====================
  function disconnectStream() {
    if (state.sseReconnectTimer) {
      clearTimeout(state.sseReconnectTimer);
      state.sseReconnectTimer = null;
    }
    if (state.sseSource) {
      try {
        state.sseSource.close();
      } catch (_) {}
      state.sseSource = null;
    }
  }

  function connectStream() {
    disconnectStream();
    if (state.route === 'diagnostics' && !state.compact) {
      fetchDiagnostics();
      return;
    }
    if (typeof EventSource === 'undefined') {
      if (state.route === 'history') fetchOverall();
      else fetchLivePulse();
      return;
    }
    state.sseStatus = 'connecting';
    updateFreshnessClock();

    const url = '/api/stream?' + buildStreamQuery();
    const es = new EventSource(url);
    state.sseSource = es;

    es.addEventListener('pulse', function (ev) {
      try {
        const data = JSON.parse(ev.data);
        state.sseStatus = 'live';
        handlePulsePayload(data);
      } catch (_) {}
    });

    es.addEventListener('overall', function (ev) {
      try {
        const data = JSON.parse(ev.data);
        state.sseStatus = 'live';
        state.lastReceivedAtMs = Date.now();
        state.overall = data;
        updateFreshnessClock();
        renderHistoryView();
      } catch (_) {}
    });

    es.addEventListener('conversations', function (ev) {
      try {
        const data = JSON.parse(ev.data);
        if (Array.isArray(data.conversations)) {
          state.conversations = data.conversations;
          renderSessionPicker();
        }
      } catch (_) {}
    });

    es.addEventListener('heartbeat', function (ev) {
      try {
        const data = JSON.parse(ev.data);
        state.sseStatus = 'live';
        state.lastServerTimeMs = data.serverTimeMs || Date.now();
        state.lastReceivedAtMs = Date.now();
        updateFreshnessClock();
      } catch (_) {}
    });

    es.onerror = function () {
      state.sseStatus = 'reconnecting';
      updateFreshnessClock();
      disconnectStream();
      state.sseReconnectTimer = setTimeout(function () {
        connectStream();
      }, 2500);
    };
  }

  function handlePulsePayload(data) {
    if (!data) return;
    const prevId = state.rootPulse && state.rootPulse.conversationId;
    state.rootPulse = data;
    state.lastServerTimeMs = data.serverTimeMs || Date.now();
    state.lastReceivedAtMs = Date.now();
    if (Array.isArray(data.conversations)) {
      state.conversations = data.conversations;
    }
    if (prevId && data.conversationId && prevId !== data.conversationId) {
      state.inspectedAgentId = '';
      state.inspectedPulse = null;
    }
    updateFreshnessClock();
    renderSessionPicker();
    if (state.compact) {
      renderCompactHud();
    } else {
      renderLiveView();
      if (state.inspectedAgentId) {
        refreshInspectedSubagentQuietly();
      }
    }
  }

  async function refreshInspectedSubagentQuietly() {
    const subId = state.inspectedAgentId;
    if (!subId) return;
    try {
      const res = await apiFetch('/api/pulse?' + buildPulseQuery(subId));
      if (!res.ok) return;
      const data = await res.json();
      if (state.inspectedAgentId === subId) {
        state.inspectedPulse = data;
        renderInspectedSection();
      }
    } catch (_) {}
  }

  // ==================== SESSION PICKER ====================
  function renderSessionPicker() {
    const sel = document.getElementById('session-select');
    if (!sel) return;
    const activeVal = state.conversationId || (state.rootPulse && state.rootPulse.conversationId) || '';
    const list = state.conversations || [];
    const frag = document.createDocumentFragment();
    if (list.length === 0) {
      const opt = document.createElement('option');
      opt.value = '';
      opt.textContent = state.demo ? 'Demo session (synthetic)' : 'Latest local session';
      frag.appendChild(opt);
    } else {
      list.forEach(function (c) {
        const opt = document.createElement('option');
        opt.value = c.conversationId;
        const label = (c.title || c.conversationId.slice(0, 8)).slice(0, 42);
        opt.textContent = label;
        frag.appendChild(opt);
      });
    }
    sel.innerHTML = '';
    sel.appendChild(frag);
    if (activeVal && Array.from(sel.options).some(function (o) { return o.value === activeVal; })) {
      sel.value = activeVal;
    }
  }

  // ==================== RENDER LIVE SESSION ====================
  function renderLiveView() {
    const p = state.rootPulse;
    const emptyEl = document.getElementById('empty-live-state');
    const contentEl = document.getElementById('live-content');
    if (!p || p.mode === 'empty') {
      if (emptyEl) emptyEl.hidden = false;
      if (contentEl) contentEl.hidden = true;
      renderEmptySignalBand();
      return;
    }
    if (emptyEl) emptyEl.hidden = true;
    if (contentEl) contentEl.hidden = false;

    renderLiveSignalBand(p);
    renderAgentGate();
    renderInspectedSection();
    renderModelBreakdown(p);
    renderSkillInsights(p);
    renderContextManagement(p);
    renderTools(p);
  }

  function renderEmptySignalBand() {
    document.getElementById('signal-clearance-pill').textContent = 'EMPTY';
    document.getElementById('signal-clearance-pill').className = 'clearance-pill';
    document.getElementById('session-title').textContent = 'No local transcripts indexed yet';
    document.getElementById('signal-reconciliation-line').textContent = 'Watching ~/.gemini/antigravity/brain on 127.0.0.1';
    document.getElementById('meta-model').textContent = '—';
    document.getElementById('meta-cwd').textContent = '—';
    document.getElementById('meta-branch').hidden = true;
    document.getElementById('kpi-cost-value').textContent = '$0.000';
    document.getElementById('kpi-cost-sub').textContent = 'Start a session or click Demo';
    document.getElementById('kpi-cliff-value').textContent = '0';
    document.getElementById('kpi-cliff-pct').textContent = '0%';
    document.getElementById('kpi-cliff-bar').style.width = '0%';
    document.getElementById('kpi-cliff-sub').textContent = '0 >200K turns';
    document.getElementById('kpi-cache-value').textContent = '—';
    document.getElementById('kpi-cache-sub').textContent = '0 turns · 0 tool calls';
    document.getElementById('kpi-errors-pill').hidden = true;
  }

  function computeClearance(summary) {
    const latest = Number(summary.latestContextTokens) || 0;
    const treePeak = Number(summary.treePeakContextTokens || summary.peakContextTokens) || 0;
    const cliffTurns = Number(summary.treeLongContextGenerations) || 0;
    if (latest >= CRIT_TOKENS || cliffTurns > 0) {
      return { code: 'HIGH', cls: 'is-crit', tag: cliffTurns > 0 ? cliffTurns + ' >200K' : 'Near 200K' };
    }
    if (latest >= WARN_TOKENS || treePeak >= WARN_TOKENS) {
      return { code: 'WATCH', cls: 'is-warn', tag: 'Watch 200K' };
    }
    return { code: 'CLEAR', cls: '', tag: 'Healthy' };
  }

  function renderLiveSignalBand(p) {
    const s = p.summary || {};
    const clearance = p.mode === 'demo' ? { code: 'DEMO', cls: '', tag: 'Healthy' } : computeClearance(s);
    const pillEl = document.getElementById('signal-clearance-pill');
    pillEl.textContent = clearance.code;
    pillEl.className = 'clearance-pill ' + clearance.cls;

    document.getElementById('session-title').textContent = p.title || 'Untitled Local Session';

    const parentCost = Number(s.parentCostUsd) || 0;
    const subCost = Number(s.subagentCostUsd) || 0;
    const totalCost = Number(s.actualCostUsd) || 0;
    const subCount = Number(s.subagentCount) || 0;
    const pShare = s.parentCostSharePct != null ? Number(s.parentCostSharePct).toFixed(1) : (totalCost > 0 ? ((parentCost / totalCost) * 100).toFixed(1) : '100.0');
    const sShare = s.subagentCostSharePct != null ? Number(s.subagentCostSharePct).toFixed(1) : (totalCost > 0 ? ((subCost / totalCost) * 100).toFixed(1) : '0.0');

    const eqText = subCount > 0
      ? 'Parent ' + fmtUSD(parentCost) + ' (' + pShare + '%) + ' + subCount + ' sub' + (subCount === 1 ? '' : 's') + ' ' + fmtUSD(subCost) + ' (' + sShare + '%) = ' + fmtUSD(totalCost)
      : 'Parent ' + fmtUSD(parentCost) + ' (100.0%) · Total ' + fmtUSD(totalCost);
    document.getElementById('signal-reconciliation-line').textContent = eqText;

    document.getElementById('meta-model').textContent = p.activeModel || 'auto';
    document.getElementById('meta-cwd').textContent = shortPath(p.cwd);
    const brEl = document.getElementById('meta-branch');
    const brSep = document.getElementById('meta-branch-sep');
    if (p.gitBranch) {
      brEl.textContent = p.gitBranch;
      brEl.hidden = false;
      if (brSep) brSep.hidden = false;
    } else {
      brEl.hidden = true;
      if (brSep) brSep.hidden = true;
    }
    const confTxt = confidenceLabel(s.pricingConfidence, p.pricing && p.pricing.hasOverrides);
    document.getElementById('meta-provenance').textContent = fmtTokens(s.totalPromptTokens) + ' prompt / ' + fmtTokens(s.totalOutputTokens) + ' out';

    // Col 2: Cost
    document.getElementById('kpi-cost-value').textContent = fmtUSD(totalCost);
    document.getElementById('kpi-cost-badge').textContent = confTxt;
    document.getElementById('kpi-cost-sub').textContent = 'Saved ' + fmtUSD(s.cacheSavingsUsd) + ' (' + fmtPct(s.cacheSavingsPct) + ') via cache';

    // Col 3: 200K Cliff Fill
    const latestCtx = Number(s.latestContextTokens) || 0;
    const fillPct = Math.min(100, (latestCtx / CLIFF_TOKENS) * 100);
    document.getElementById('kpi-cliff-value').textContent = fmtTokens(latestCtx);
    document.getElementById('kpi-cliff-pct').textContent = ((latestCtx / CLIFF_TOKENS) * 100).toFixed(1) + '%';
    const cliffBar = document.getElementById('kpi-cliff-bar');
    cliffBar.style.width = fillPct.toFixed(1) + '%';
    cliffBar.className = 'signal-track-fill ' + (latestCtx >= CRIT_TOKENS ? 'is-crit' : latestCtx >= WARN_TOKENS ? 'is-warn' : '');

    const cliffBadge = document.getElementById('kpi-cliff-badge');
    cliffBadge.textContent = clearance.tag;
    cliffBadge.className = 'signal-tag ' + clearance.cls;

    const treePeak = Number(s.treePeakContextTokens || s.peakContextTokens) || 0;
    const treeCliffTurns = Number(s.treeLongContextGenerations || (p.cacheInsights && p.cacheInsights.longContextGenerations)) || 0;
    const maxSubPeak = Number(s.maxSubagentPeakContextTokens) || 0;
    const subPeakNote = maxSubPeak > Number(s.peakContextTokens || 0)
      ? 'Sub peak ' + fmtTokens(maxSubPeak)
      : 'Peak ' + fmtTokens(treePeak);
    document.getElementById('kpi-cliff-sub').textContent = subPeakNote + ' · ' + treeCliffTurns + ' >200K · ' + (s.compactionCount || 0) + ' compact';

    // Col 4: Warm Cache & Tools
    const warmRate = s.warmCacheHitRate != null ? Number(s.warmCacheHitRate) : Number(s.overallCacheHitRate || 0);
    document.getElementById('kpi-cache-value').textContent = fmtPct(warmRate);
    const cacheBadge = document.getElementById('kpi-cache-badge');
    cacheBadge.textContent = warmRate >= 80 ? 'Warm' : warmRate >= 50 ? 'Mixed' : 'Cold';
    cacheBadge.className = 'signal-tag ' + (warmRate >= 80 ? '' : warmRate >= 50 ? 'is-warn' : 'is-crit');

    const errCount = Number(s.toolErrorCount) || 0;
    const errPill = document.getElementById('kpi-errors-pill');
    if (errCount > 0) {
      errPill.textContent = errCount + ' err';
      errPill.hidden = false;
    } else {
      errPill.hidden = true;
    }
    document.getElementById('kpi-cache-sub').textContent = (s.generations || 0) + ' turns · ' + (s.toolCallCount || 0) + ' tools · ' + (p.wasteLedger ? p.wasteLedger.coldMissCount || 0 : 0) + ' cold';
  }

  // ==================== AGENT RECONCILIATION GATE ====================
  function flattenSubagentTree(nodes, depth) {
    const out = [];
    (nodes || []).forEach(function (n) {
      out.push({ node: n, depth: depth });
      if (Array.isArray(n.children) && n.children.length > 0) {
        out.push.apply(out, flattenSubagentTree(n.children, depth + 1));
      }
    });
    return out;
  }

  function renderAgentGate() {
    const p = state.rootPulse;
    const listEl = document.getElementById('agent-gate-list');
    const footEl = document.getElementById('agent-gate-footer');
    const badgeEl = document.getElementById('gate-total-badge');
    if (!p || !listEl || !footEl) return;

    const s = p.summary || {};
    const ps = p.parentSummary || s;
    const totalCost = Number(s.actualCostUsd) || 0;
    const parentCost = Number(s.parentCostUsd != null ? s.parentCostUsd : ps.actualCostUsd) || 0;
    const parentShare = totalCost > 0 ? (parentCost / totalCost) * 100 : 100;
    const parentSelected = !state.inspectedAgentId;

    const arrowSvg = '<svg viewBox="0 0 16 16" fill="none"><path d="M3 8h10m0 0L9.2 4.2M13 8l-3.8 3.8" stroke="currentColor" stroke-width="1.8" stroke-linecap="square"/></svg>';
    const rootSvg = '<svg viewBox="0 0 16 16" fill="none"><rect x="3" y="3" width="10" height="10" stroke="currentColor" stroke-width="1.8"/></svg>';
    const subSvg = '<svg viewBox="0 0 16 16" fill="none"><path d="M4 3v6h8m0 0l-2.8-2.8M12 9l-2.8 2.8" stroke="currentColor" stroke-width="1.7" stroke-linecap="square"/></svg>';

    let html = '';
    const parentCliff = (Number(ps.peakContextTokens || s.peakContextTokens) || 0) >= CLIFF_TOKENS;
    html += '<button type="button" class="gate-row' + (parentSelected ? ' is-selected' : '') + '" data-agent-id="" role="listitem">';
    html += '<span class="gate-node-icon" aria-hidden="true">' + rootSvg + '</span>';
    html += '<span class="gate-info">';
    html += '<span class="gate-name-line"><span class="gate-name">Parent · Root Session</span>' + (parentCliff ? '<span class="gate-cliff-flag">&gt;200K</span>' : '') + '</span>';
    html += '<span class="gate-meta mono">' + (s.parentGenerations || ps.generations || 0) + ' turns · Peak ' + fmtTokens(ps.peakContextTokens || s.peakContextTokens) + ' · Warm ' + fmtPct(ps.warmCacheHitRate != null ? ps.warmCacheHitRate : ps.overallCacheHitRate) + '</span>';
    html += '<span class="gate-share-track"><span class="gate-share-fill" style="width:' + Math.min(100, parentShare).toFixed(1) + '%"></span></span>';
    html += '</span>';
    html += '<span class="gate-cost-col mono"><span class="gate-cost">' + fmtUSD(parentCost) + '</span><span class="gate-share-pct">' + parentShare.toFixed(1) + '%</span></span>';
    html += '<span class="gate-arrow" aria-hidden="true">' + arrowSvg + '</span>';
    html += '</button>';

    const treeList = Array.isArray(p.subagentTree) && p.subagentTree.length > 0
      ? flattenSubagentTree(p.subagentTree, 1)
      : (p.subagents || []).map(function (n) { return { node: n, depth: n.depth || 1 }; });

    let ownSum = parentCost;
    treeList.forEach(function (entry) {
      const n = entry.node;
      const cid = n.conversationId || n.childConversationId || '';
      const ownCost = Number(n.ownCostUsd != null ? n.ownCostUsd : n.actualCostUsd) || 0;
      ownSum += ownCost;
      const share = totalCost > 0 ? (ownCost / totalCost) * 100 : 0;
      const isSel = cid && state.inspectedAgentId === cid;
      const isNested = entry.depth > 1;
      const peak = Number(n.peakContextTokens) || 0;
      const hit = n.warmCacheHitRate != null ? n.warmCacheHitRate : n.overallCacheHitRate;
      const gens = n.ownGenerations || n.generations || 0;
      const errs = Number(n.ownToolErrors) || 0;
      const cliffFlag = peak >= CLIFF_TOKENS || (n.longContextGenerations || 0) > 0;
      const title = n.role || n.typeName || 'Subagent';

      html += '<button type="button" class="gate-row' + (isSel ? ' is-selected' : '') + (isNested ? ' is-nested' : '') + '" data-agent-id="' + esc(cid) + '" role="listitem"' + (cid ? '' : ' disabled') + '>';
      html += '<span class="gate-node-icon" aria-hidden="true">' + subSvg + '</span>';
      html += '<span class="gate-info">';
      html += '<span class="gate-name-line"><span class="gate-name">' + esc(title) + '</span>' + (cliffFlag ? '<span class="gate-cliff-flag">&gt;200K</span>' : '') + '</span>';
      html += '<span class="gate-meta mono">' + gens + ' turns · Peak ' + fmtTokens(peak) + ' · Warm ' + fmtPct(hit) + (errs > 0 ? ' · ' + errs + ' err' : '') + '</span>';
      html += '<span class="gate-share-track"><span class="gate-share-fill" style="width:' + Math.min(100, share).toFixed(1) + '%"></span></span>';
      html += '</span>';
      html += '<span class="gate-cost-col mono"><span class="gate-cost">' + fmtUSD(ownCost) + '</span><span class="gate-share-pct">' + share.toFixed(1) + '%</span></span>';
      html += '<span class="gate-arrow" aria-hidden="true">' + arrowSvg + '</span>';
      html += '</button>';
    });

    listEl.innerHTML = html;
    badgeEl.textContent = (1 + treeList.length) + ' agent' + (treeList.length === 0 ? '' : 's');
    footEl.innerHTML = '<span>Reconciled Total (' + (s.generations || 0) + ' turns)</span><span>' + fmtUSD(totalCost) + ' (100.0%)</span>';

    listEl.querySelectorAll('.gate-row').forEach(function (btn) {
      btn.addEventListener('click', function () {
        const aid = btn.getAttribute('data-agent-id') || '';
        fetchInspectedSubagent(aid);
      });
    });
  }

  // ==================== INSPECTED AGENT TIMELINE & TURN LEDGER ====================
  function renderInspectedSection() {
    const activePulse = state.inspectedAgentId && state.inspectedPulse ? state.inspectedPulse : state.rootPulse;
    if (!activePulse) return;

    const banner = document.getElementById('inspected-agent-banner');
    const timelineTitle = document.getElementById('timeline-heading');
    const ledgerTitle = document.getElementById('turn-ledger-heading');

    if (state.inspectedAgentId && state.inspectedPulse) {
      banner.hidden = false;
      const sum = activePulse.summary || {};
      document.getElementById('inspected-agent-title').textContent = 'Inspecting: ' + (activePulse.title || state.inspectedAgentId.slice(0, 8));
      document.getElementById('inspected-agent-meta').textContent =
        (activePulse.activeModel || 'auto') + ' · ' + (sum.generations || 0) + ' turns · Peak ' + fmtTokens(sum.peakContextTokens) + ' · Own Cost ' + fmtUSDExact(sum.actualCostUsd);
      timelineTitle.textContent = 'Subagent Context & Cache Profile';
      ledgerTitle.textContent = 'Subagent Verifiable Turn Ledger';
    } else {
      banner.hidden = true;
      timelineTitle.textContent = 'Turn-by-Turn Context & Cache Profile (Parent)';
      ledgerTitle.textContent = 'Verifiable Turn Ledger (Parent)';
    }

    renderTimelineChart(activePulse.turns || []);
    renderTurnLedger(activePulse);
  }

  function renderTimelineChart(turns) {
    const container = document.getElementById('timeline-chart-container');
    const readout = document.getElementById('timeline-hover-readout');
    if (!container) return;
    if (!turns || turns.length === 0) {
      container.innerHTML = '<div class="muted-sm" style="padding:28px 0">No billed turns recorded for this agent yet.</div>';
      if (readout) readout.textContent = 'No turns recorded yet';
      return;
    }

    const isNarrow = window.innerWidth <= 520;
    const W = isNarrow ? 420 : 760;
    const H = isNarrow ? 230 : 250;
    const padL = isNarrow ? 58 : 54;
    const padR = 14;
    const padT = 22;
    const padB = 28;
    const axisFont = isNarrow ? 12 : 11;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    let maxTok = CLIFF_TOKENS;
    turns.forEach(function (t) {
      const p = Number(t.promptTokens) || 0;
      if (p > maxTok) maxTok = p;
    });
    const yMax = Math.ceil(maxTok / 50000) * 50000;
    const yOf = function (v) {
      return padT + plotH - (Math.max(0, v) / yMax) * plotH;
    };

    const n = turns.length;
    const slotW = plotW / Math.max(1, n);
    const barW = Math.max(4, Math.min(34, slotW * 0.68));

    let svg = '<svg class="chart-svg" viewBox="0 0 ' + W + ' ' + H + '" preserveAspectRatio="xMidYMid meet">';
    const stepVal = yMax > 250000 ? 100000 : 50000;
    for (let gv = 0; gv <= yMax; gv += stepVal) {
      const gy = yOf(gv);
      svg += '<line x1="' + padL + '" y1="' + gy.toFixed(1) + '" x2="' + (W - padR) + '" y2="' + gy.toFixed(1) + '" stroke="var(--border-subtle)" stroke-width="1"/>';
      svg += '<text x="' + (padL - 8) + '" y="' + (gy + 4).toFixed(1) + '" text-anchor="end" font-size="' + axisFont + '" fill="var(--ink-muted)" font-family="var(--font-mono)">' + (gv === 0 ? '0' : fmtTokens(gv)) + '</text>';
    }

    const cliffY = yOf(CLIFF_TOKENS);
    svg += '<line x1="' + padL + '" y1="' + cliffY.toFixed(1) + '" x2="' + (W - padR) + '" y2="' + cliffY.toFixed(1) + '" stroke="var(--series-cliff)" stroke-width="1.6" stroke-dasharray="6 4"/>';
    svg += '<text x="' + (W - padR - 2) + '" y="' + (cliffY - 6).toFixed(1) + '" text-anchor="end" font-size="' + axisFont + '" font-weight="700" fill="var(--series-cliff)" font-family="var(--font-mono)">200K GUIDE</text>';

    const labelStep = n > 24 ? Math.ceil(n / 12) : n > 12 ? 2 : 1;
    turns.forEach(function (t, idx) {
      const cx = padL + idx * slotW + slotW / 2;
      const bx = cx - barW / 2;
      const cacheTok = Number(t.cacheReadTokens) || 0;
      const inTok = Number(t.inputTokens) || 0;
      const promptTok = Number(t.promptTokens) || (cacheTok + inTok);

      const yBase = yOf(0);
      const yCacheTop = yOf(cacheTok);
      const yPromptTop = yOf(promptTok);
      const hCache = Math.max(0, yBase - yCacheTop);
      const hIn = Math.max(0, yCacheTop - yPromptTop);
      const isCliff = promptTok >= CLIFF_TOKENS;
      const isCkpt = t.anomaly === 'checkpoint_summary';

      svg += '<g class="chart-hit" tabindex="0" data-turn-idx="' + idx + '">';
      svg += '<rect class="chart-bar-hi" x="' + (padL + idx * slotW).toFixed(1) + '" y="' + padT + '" width="' + slotW.toFixed(1) + '" height="' + plotH + '" fill="var(--accent-primary)" fill-opacity="0"/>';
      if (hCache > 0) {
        svg += '<rect x="' + bx.toFixed(1) + '" y="' + yCacheTop.toFixed(1) + '" width="' + barW.toFixed(1) + '" height="' + hCache.toFixed(1) + '" rx="2" fill="var(--series-cache)"/>';
      }
      if (hIn > 0) {
        svg += '<rect x="' + bx.toFixed(1) + '" y="' + yPromptTop.toFixed(1) + '" width="' + barW.toFixed(1) + '" height="' + hIn.toFixed(1) + '" rx="2" fill="' + (isCliff ? 'var(--series-cliff)' : 'var(--series-input)') + '"/>';
      }
      if (isCkpt) {
        svg += '<circle cx="' + cx.toFixed(1) + '" cy="' + (yPromptTop - 5).toFixed(1) + '" r="3.2" fill="var(--accent-primary)" stroke="var(--surface-card)" stroke-width="1"/>';
      }
      if (idx === 0 || idx === n - 1 || idx % labelStep === 0) {
        svg += '<text x="' + cx.toFixed(1) + '" y="' + (H - 8) + '" text-anchor="middle" font-size="' + axisFont + '" fill="var(--ink-muted)" font-family="var(--font-mono)">T' + t.generationIndex + '</text>';
      }
      svg += '</g>';
    });
    svg += '</svg>';
    container.innerHTML = svg;

    function showTurn(idx) {
      const t = turns[idx];
      if (!t || !readout) return;
      const tag = t.anomaly === 'checkpoint_summary' ? ' [CHECKPOINT]' : t.isLongContext ? ' [>200K]' : '';
      readout.textContent =
        'T' + t.generationIndex + tag + ' (' + (t.modelName || 'auto') + '): ' +
        fmtTokens(t.cacheReadTokens) + ' cached + ' + fmtTokens(t.inputTokens) + ' new = ' +
        fmtTokens(t.promptTokens) + ' (' + fmtPct(t.cacheHitRate) + ') · ' +
        fmtTokens(t.outputTokens) + ' out · ' + fmtUSDExact(t.actualCostUsd);
    }

    showTurn(turns.length - 1);
    container.querySelectorAll('.chart-hit').forEach(function (g) {
      const idx = Number(g.getAttribute('data-turn-idx'));
      g.addEventListener('pointerenter', function () { showTurn(idx); });
      g.addEventListener('focus', function () { showTurn(idx); });
    });
  }

  function renderTurnLedger(pulse) {
    const tbody = document.getElementById('turn-ledger-tbody');
    const tfoot = document.getElementById('turn-ledger-tfoot');
    const countBadge = document.getElementById('turn-ledger-count');
    if (!tbody || !tfoot) return;

    const turns = pulse.turns || [];
    countBadge.textContent = turns.length + ' turn' + (turns.length === 1 ? '' : 's');
    if (turns.length === 0) {
      tbody.innerHTML = '<tr><td colspan="9" class="muted-sm">No turns recorded.</td></tr>';
      tfoot.innerHTML = '';
      return;
    }

    let sumCache = 0;
    let sumIn = 0;
    let sumOut = 0;
    let sumPrompt = 0;
    let sumCost = 0;
    let rows = '';
    turns.forEach(function (t) {
      sumCache += Number(t.cacheReadTokens) || 0;
      sumIn += Number(t.inputTokens) || 0;
      sumOut += Number(t.outputTokens) || 0;
      sumPrompt += Number(t.promptTokens) || 0;
      sumCost += Number(t.actualCostUsd) || 0;

      const flags = [];
      if (t.isLongContext) flags.push('<span class="flag-pill is-crit">&gt;200K</span>');
      if (t.anomaly === 'checkpoint_summary') flags.push('<span class="flag-pill is-warn">Checkpoint</span>');
      else if (t.anomaly === 'compaction') flags.push('<span class="flag-pill">Compact</span>');
      else if (t.anomaly === 'cold_miss') flags.push('<span class="flag-pill is-warn">Cold</span>');
      if (t.pricingConfidence === 'estimated_auto') flags.push('<span class="flag-pill">~Est</span>');

      rows += '<tr>';
      rows += '<td class="mono">T' + t.generationIndex + '</td>';
      rows += '<td class="mono">' + esc(t.modelName || 'auto') + '</td>';
      rows += '<td class="num mono">' + fmtInt(t.cacheReadTokens) + '</td>';
      rows += '<td class="num mono">' + fmtInt(t.inputTokens) + '</td>';
      rows += '<td class="num mono">' + fmtInt(t.outputTokens) + '</td>';
      rows += '<td class="num mono">' + fmtInt(t.promptTokens) + '</td>';
      rows += '<td class="num mono">' + fmtPct(t.cacheHitRate) + '</td>';
      rows += '<td class="num mono">' + fmtUSDExact(t.actualCostUsd) + '</td>';
      rows += '<td>' + (flags.length ? flags.join(' ') : '<span class="muted-sm">—</span>') + '</td>';
      rows += '</tr>';
    });
    tbody.innerHTML = rows;

    const avgHit = sumPrompt > 0 ? (sumCache / sumPrompt) * 100 : 0;
    const ownTarget = state.inspectedAgentId
      ? (pulse.summary && pulse.summary.actualCostUsd)
      : (pulse.parentSummary && pulse.parentSummary.actualCostUsd);
    const displaySum = ownTarget != null ? ownTarget : sumCost;

    tfoot.innerHTML =
      '<tr>' +
      '<td colspan="2">Inspected Agent Sum (' + turns.length + ' turns)</td>' +
      '<td class="num mono">' + fmtInt(sumCache) + '</td>' +
      '<td class="num mono">' + fmtInt(sumIn) + '</td>' +
      '<td class="num mono">' + fmtInt(sumOut) + '</td>' +
      '<td class="num mono">' + fmtInt(sumPrompt) + '</td>' +
      '<td class="num mono">All-turn ' + fmtPct(avgHit) + '</td>' +
      '<td class="num mono">' + fmtUSDExact(displaySum) + '</td>' +
      '<td><span class="provenance-tag is-measured">Reconciled</span></td>' +
      '</tr>';
  }

  // ==================== MEASURED TOKENS BY MODEL ====================
  function renderModelBreakdown(p) {
    const tbody = document.getElementById('model-breakdown-tbody');
    const badge = document.getElementById('model-breakdown-badge');
    if (!tbody) return;
    const rows = p.modelBreakdown || [];
    badge.textContent = rows.length + ' model' + (rows.length === 1 ? '' : 's');
    if (rows.length === 0) {
      tbody.innerHTML = '<tr><td colspan="9" class="muted-sm">No model token records yet.</td></tr>';
      return;
    }
    tbody.innerHTML = rows.map(function (r) {
      const confText = r.pricingConfidence === 'estimated_auto' ? '~Est (Auto)' : 'Rate Card';
      const confCls = r.pricingConfidence === 'estimated_auto' ? 'flag-pill is-warn' : 'sub-meta-pill';
      return (
        '<tr>' +
        '<td class="mono"><strong>' + esc(r.modelName) + '</strong></td>' +
        '<td class="mono">' + esc(r.tierId) + '</td>' +
        '<td><span class="' + confCls + '">' + confText + '</span></td>' +
        '<td class="num mono">' + fmtInt(r.generations) + '</td>' +
        '<td class="num mono' + (r.longContextGenerations > 0 ? ' cell-err' : '') + '">' + fmtInt(r.longContextGenerations || 0) + '</td>' +
        '<td class="num mono">' + fmtInt(r.cacheReadTokens) + '</td>' +
        '<td class="num mono">' + fmtInt(r.inputTokens) + '</td>' +
        '<td class="num mono">' + fmtInt(r.outputTokens) + '</td>' +
        '<td class="num mono"><strong>' + fmtUSDExact(r.rateCardCostUsd) + '</strong></td>' +
        '</tr>'
      );
    }).join('');
  }

  // ==================== SKILL TRIGGERS & SLASH WORKFLOWS ====================
  function renderSkillInsights(p) {
    const badge = document.getElementById('skills-count-badge');
    const baselineEl = document.getElementById('skills-baseline-note');
    const slashWrap = document.getElementById('slash-workflows-wrap');
    const slashList = document.getElementById('slash-workflows-list');
    const emptyEl = document.getElementById('skills-empty-state');
    const tableWrap = document.getElementById('skills-table-wrap');
    const tbody = document.getElementById('skills-tbody');
    const expandBtn = document.getElementById('skills-expand-btn');
    if (!tbody || !badge) return;

    const si = p.skillInsights || {};
    const skills = Array.isArray(si.skills) ? si.skills : [];
    const workflows = Array.isArray(si.slashWorkflows) ? si.slashWorkflows : [];
    const baselineTok = Number(si.baselineSystemTokens) || 0;

    if (baselineEl) {
      if (baselineTok > 0) {
        baselineEl.textContent = 'Baseline ~' + fmtTokens(baselineTok);
        baselineEl.hidden = false;
      } else {
        baselineEl.hidden = true;
      }
    }

    if (skills.length === 0 && workflows.length === 0) {
      badge.textContent = '0 triggered';
      badge.className = 'panel-badge mono';
      if (slashWrap) slashWrap.hidden = true;
      if (emptyEl) emptyEl.hidden = false;
      if (tableWrap) tableWrap.hidden = true;
      if (expandBtn) expandBtn.hidden = true;
      tbody.innerHTML = '';
      return;
    }

    const bloatedCount = skills.filter(function (sk) { return Boolean(sk.isBloated); }).length;
    const badgeParts = [];
    if (skills.length > 0) badgeParts.push(skills.length + ' skill' + (skills.length === 1 ? '' : 's'));
    if (workflows.length > 0) badgeParts.push(workflows.length + ' slash');
    badge.textContent = badgeParts.join(' · ');
    badge.className = 'panel-badge mono' + (bloatedCount > 0 ? ' is-warn' : '');

    if (slashWrap && slashList) {
      if (workflows.length > 0) {
        slashWrap.hidden = false;
        slashList.innerHTML = renderSlashPillsHTML(workflows);
      } else {
        slashWrap.hidden = true;
        slashList.innerHTML = '';
      }
    }

    if (emptyEl) emptyEl.hidden = true;
    if (tableWrap) tableWrap.hidden = skills.length === 0;

    if (skills.length === 0) {
      tbody.innerHTML = '';
      if (expandBtn) expandBtn.hidden = true;
      return;
    }

    const visible = state.showAllSkills ? skills : skills.slice(0, 6);
    tbody.innerHTML = visible.map(function (sk) {
      const entryReads = Number(sk.entryReads) || 0;
      const refReads = Number(sk.referenceReads) || 0;
      const detailParts = [];
      if (entryReads > 0) detailParts.push(entryReads + ' entry');
      if (refReads > 0) detailParts.push(refReads + ' ref');
      const readsSub = detailParts.length > 0
        ? '<span class="cell-sub mono">' + detailParts.join(' · ') + '</span>'
        : '';
      const bloatBadge = sk.isBloated ? '<span class="flag-pill is-warn">Bloated</span>' : '';
      const scopeBadge = sk.scope ? '<span class="scope-tag mono">' + esc(sk.scope) + '</span>' : '';
      return (
        '<tr>' +
        '<td><div class="cell-stack">' +
          '<div class="cell-title-row"><strong class="mono">' + esc(sk.skillName || 'skill') + '</strong>' + bloatBadge + '</div>' +
          (scopeBadge ? '<div>' + scopeBadge + '</div>' : '') +
        '</div></td>' +
        '<td class="num mono"><div class="cell-stack" style="align-items:flex-end"><span>' + fmtInt(sk.readCount) + '</span>' + readsSub + '</div></td>' +
        '<td class="num mono">~' + fmtTokens(sk.estimatedTokens) + '</td>' +
        '<td class="num mono">' + fmtUSD(sk.carryCostUsd || 0) + '</td>' +
        '</tr>'
      );
    }).join('');

    if (expandBtn) {
      if (skills.length > 6) {
        expandBtn.hidden = false;
        expandBtn.textContent = state.showAllSkills ? 'Show fewer skills' : 'Show all ' + skills.length + ' skills';
      } else {
        expandBtn.hidden = true;
      }
    }
  }

  // ==================== CONTEXT CLEANING READINESS ====================
  function computeCompactReadiness(p) {
    const s = (p && p.summary) || {};
    const latestCtx = Number(s.latestContextTokens) || 0;
    const warmRate = s.warmCacheHitRate != null ? Number(s.warmCacheHitRate) : Number(s.overallCacheHitRate || 0);
    const hasWarmRate = s.warmCacheHitRate != null || s.overallCacheHitRate != null;
    const serverMs = Number(p && p.serverTimeMs) || state.lastServerTimeMs || Date.now();
    const mtimeMs = Number(p && p.transcriptMtimeMs) || 0;
    const idleMs = mtimeMs > 0 && serverMs >= mtimeMs ? (serverMs - mtimeMs) : 0;
    const idleMin = Math.floor(idleMs / 60000);

    let level = 'is-ok';
    let label = 'CLEAN — Low Context Pressure';
    let desc = 'Context fill (' + fmtTokens(latestCtx) + ') has ample headroom; keep reads scoped to stay clean.';

    if (latestCtx >= 170000) {
      level = latestCtx >= 190000 ? 'is-crit' : 'is-warn';
      label = 'ROT RISK — Run /compact';
      desc = 'Context is near/above 200K (' + fmtTokens(latestCtx) + '); compact at the next milestone to preserve reasoning accuracy.';
    } else if (latestCtx >= 120000 && idleMs >= 300000) {
      level = 'is-info';
      label = 'FREE /compact WINDOW (Cache Cold)';
      desc = 'Prefix cache already expired during ' + idleMin + 'm idle time; running /compact now clears bloat with zero extra cache-miss penalty.';
    } else if (latestCtx >= 100000 && warmRate >= 80) {
      level = 'is-ok';
      label = 'CACHE WARM — Keep Running';
      desc = 'Avoid mid-burst compaction while prefix cache is saving ~95% (' + warmRate.toFixed(1) + '% warm); wait for a milestone or idle gap.';
    }

    // Concise 1-line cache-safe hygiene tip grounded in live session data
    const wl = (p && p.wasteLedger) || {};
    const dupReads = Array.isArray(p && p.duplicateReads) ? p.duplicateReads : [];
    const exactDups = dupReads
      .filter(function (d) { return (Number(d.exactRepeats) || 0) > 0; })
      .sort(function (a, b) { return (Number(b.wastedTokens) || 0) - (Number(a.wastedTokens) || 0); });
    const tools = Array.isArray(p && p.toolBreakdown) ? p.toolBreakdown.slice() : [];
    tools.sort(function (a, b) { return (Number(b.carryCostUsd) || 0) - (Number(a.carryCostUsd) || 0) || (Number(b.totalOutputBytes) || 0) - (Number(a.totalOutputBytes) || 0); });
    const topTool = tools.length > 0 ? tools[0] : null;
    const skills = Array.isArray(p && p.skillInsights && p.skillInsights.skills) ? p.skillInsights.skills : [];
    const bloatedSkill = skills
      .filter(function (sk) { return Boolean(sk.isBloated); })
      .sort(function (a, b) { return (Number(b.carryCostUsd) || 0) - (Number(a.carryCostUsd) || 0); })[0] || null;

    let tip = 'Tip: Keep prefix stable mid-burst; prefer StartLine/EndLine reads and isolate noisy exploration in subagents.';
    const dupCount = Number(wl.duplicateReadCount) || 0;
    if (dupCount > 0 && exactDups.length > 0) {
      const topDupName = exactDups[0].shortName || shortPath(exactDups[0].path);
      tip = 'Tip: ' + dupCount + ' exact duplicate read' + (dupCount === 1 ? '' : 's') + ' (top: ' + topDupName + ') — use targeted StartLine/EndLine ranges instead of full re-reads.';
    } else if (topTool && ((Number(topTool.carryCostUsd) || 0) >= 0.02 || (Number(topTool.totalOutputBytes) || 0) >= 40960)) {
      tip = 'Tip: Heavy tool ' + topTool.name + ' (' + fmtBytes(topTool.totalOutputBytes) + ', ' + fmtUSD(topTool.carryCostUsd || 0) + ' carry) — scope reads with StartLine/EndLine or pipe verbose logs to scratch.';
    } else if (bloatedSkill) {
      tip = 'Tip: Bloated skill ' + bloatedSkill.skillName + ' (~' + fmtTokens(bloatedSkill.estimatedTokens) + ' tok) adds carry cost — move bulky reference tables to references/.';
    }

    const metaParts = [fmtTokens(latestCtx) + ' tok'];
    if (hasWarmRate) metaParts.push('Warm ' + warmRate.toFixed(1) + '%');
    if (idleMs >= 60000) metaParts.push('Idle ' + idleMin + 'm');

    return {
      level: level,
      label: label,
      desc: desc,
      tip: tip,
      meta: metaParts.join(' · '),
    };
  }

  function renderCompactReadiness(p) {
    const banner = document.getElementById('compact-readiness-banner');
    const pill = document.getElementById('compact-readiness-pill');
    const meta = document.getElementById('compact-readiness-meta');
    const desc = document.getElementById('compact-readiness-desc');
    const tip = document.getElementById('compact-readiness-tip');
    if (!banner || !pill || !desc || !tip) return;

    const r = computeCompactReadiness(p);
    banner.className = 'readiness-banner ' + r.level;
    pill.className = 'readiness-pill ' + r.level;
    pill.textContent = r.label;
    if (meta) meta.textContent = r.meta;
    desc.textContent = r.desc;
    tip.textContent = r.tip;
  }

  // ==================== CONTEXT MANAGEMENT & WASTE DEEP DIVE ====================
  function renderContextManagement(p) {
    renderCompactReadiness(p);
    const strip = document.getElementById('context-bar-strip');
    const list = document.getElementById('context-categories-list');
    const wasteBadge = document.getElementById('waste-total-badge');
    const wasteList = document.getElementById('waste-signals-list');
    const wasteBtn = document.getElementById('waste-expand-btn');

    const cats = (p.contextAttribution && p.contextAttribution.categories) || [];
    const palette = ['#0f766e', '#475569', '#1d4ed8', '#b45309', '#6d28d9', '#dc2626'];
    strip.innerHTML = cats.map(function (c, i) {
      const col = palette[i % palette.length];
      return '<span class="stacked-seg" style="width:' + Math.max(1, Number(c.sharePct) || 0) + '%;background:' + col + '" title="' + esc(c.label) + '"></span>';
    }).join('');

    list.innerHTML = cats.length === 0
      ? '<div class="muted-sm">No context attribution data yet.</div>'
      : cats.map(function (c, i) {
          const col = palette[i % palette.length];
          return (
            '<div class="category-row">' +
            '<span class="category-left"><i class="swatch" style="background:' + col + '"></i><span class="category-label">' + esc(c.label) + '</span></span>' +
            '<span class="category-right mono"><span>~' + fmtTokens(c.tokens) + '</span><span>' + Number(c.sharePct || 0).toFixed(1) + '%</span></span>' +
            '</div>'
          );
        }).join('');

    // Top Context Consumers
    const consumers = (p.contextAttribution && Array.isArray(p.contextAttribution.topConsumers)) ? p.contextAttribution.topConsumers : [];
    const consCountEl = document.getElementById('top-consumers-count');
    const consTbody = document.getElementById('top-consumers-tbody');
    const consBtn = document.getElementById('top-consumers-expand-btn');
    if (consCountEl) consCountEl.textContent = consumers.length + ' item' + (consumers.length === 1 ? '' : 's');
    if (consTbody) {
      if (consumers.length === 0) {
        consTbody.innerHTML = '<tr><td colspan="4" class="muted-sm">No context consumers recorded yet.</td></tr>';
        if (consBtn) consBtn.hidden = true;
      } else {
        const visibleCons = state.showAllConsumers ? consumers : consumers.slice(0, 5);
        consTbody.innerHTML = visibleCons.map(function (c) {
          return (
            '<tr>' +
            '<td><div class="cell-stack">' +
              '<span class="cell-truncate mono" title="' + esc(c.label) + '">' + esc(c.label) + '</span>' +
              '<div><span class="scope-tag">' + esc(formatKindLabel(c.kind)) + '</span></div>' +
            '</div></td>' +
            '<td class="num mono">' + fmtInt(c.calls) + '</td>' +
            '<td class="num mono">~' + fmtTokens(c.injectedTokens) + '</td>' +
            '<td class="num mono">' + fmtUSD(c.carryCostUsd || 0) + '</td>' +
            '</tr>'
          );
        }).join('');
        if (consBtn) {
          if (consumers.length > 5) {
            consBtn.hidden = false;
            consBtn.textContent = state.showAllConsumers ? 'Show fewer consumers' : 'Show all ' + consumers.length + ' consumers';
          } else {
            consBtn.hidden = true;
          }
        }
      }
    }

    // Prefix Cache Cold-Miss Breakdown
    const wl = p.wasteLedger || {};
    const ci = p.cacheInsights || {};
    const coldCount = Number(ci.coldMissCount != null ? ci.coldMissCount : wl.coldMissCount) || 0;
    const coldExtraUsd = Number(wl.coldMissExtraCostUsd) || 0;
    const coldBadge = document.getElementById('cold-miss-summary-badge');
    const causesEl = document.getElementById('cold-miss-causes-list');
    const eventsDetails = document.getElementById('cold-miss-events-details');
    const eventsCountEl = document.getElementById('cold-miss-events-count');
    const eventsTbody = document.getElementById('cold-miss-events-tbody');

    if (coldBadge) {
      coldBadge.textContent = coldCount + ' miss' + (coldCount === 1 ? '' : 'es') + (coldExtraUsd > 0 ? ' · +' + fmtUSD(coldExtraUsd) : '');
    }
    if (causesEl) {
      const byCause = ci.coldMissByCause || {};
      const entries = Object.keys(byCause)
        .map(function (k) { return { cause: k, count: Number(byCause[k]) || 0 }; })
        .filter(function (x) { return x.count > 0; })
        .sort(function (a, b) { return b.count - a.count; });
      if (entries.length === 0) {
        causesEl.innerHTML = '<span class="cause-pill is-ok">0 cold misses — prefix cache warm</span>';
      } else {
        causesEl.innerHTML = entries.map(function (x) {
          const sevCls = x.cause === 'model_switch' || x.count >= 5 ? 'is-crit' : 'is-warn';
          return '<span class="cause-pill ' + sevCls + '"><span>' + esc(formatCauseLabel(x.cause)) + '</span><strong class="mono">' + fmtInt(x.count) + '</strong></span>';
        }).join('');
      }
    }

    const coldEvents = Array.isArray(wl.coldMissEvents) ? wl.coldMissEvents.slice() : [];
    coldEvents.sort(function (a, b) { return (Number(b.extraCostUsd) || 0) - (Number(a.extraCostUsd) || 0); });
    if (eventsDetails && eventsTbody) {
      if (coldEvents.length === 0) {
        eventsDetails.hidden = true;
        eventsTbody.innerHTML = '';
      } else {
        eventsDetails.hidden = false;
        if (eventsCountEl) eventsCountEl.textContent = coldEvents.length + ' parent turn' + (coldEvents.length === 1 ? '' : 's');
        eventsTbody.innerHTML = coldEvents.slice(0, 8).map(function (ev) {
          return (
            '<tr>' +
            '<td class="mono">T' + fmtInt(ev.generationIndex) + '</td>' +
            '<td><span class="scope-tag">' + esc(formatCauseLabel(ev.cause)) + '</span></td>' +
            '<td class="num mono">' + fmtTokens(ev.promptTokens) + ' <span class="cell-sub">(' + fmtPct(ev.cacheHitRate) + ')</span></td>' +
            '<td class="num mono">+' + fmtUSD(ev.extraCostUsd) + '</td>' +
            '</tr>'
          );
        }).join('');
      }
    }

    // Duplicate File-Range Reads (distinguish exact repeats vs sliced multi-range reads)
    const dupReads = Array.isArray(p.duplicateReads) ? p.duplicateReads : [];
    const exactDups = dupReads.filter(function (d) { return (Number(d.exactRepeats) || 0) > 0; });
    const multiRange = dupReads.filter(function (d) { return (Number(d.exactRepeats) || 0) === 0 && (Number(d.readCount) || 0) >= 2; });
    const dupBadge = document.getElementById('dup-reads-badge');
    const dupList = document.getElementById('dup-reads-list');
    const dupCount = Number(wl.duplicateReadCount) || 0;
    const dupTokens = Number(wl.duplicateReadTokens) || 0;
    const dupCost = Number(wl.duplicateReadCostUsd) || 0;

    if (dupBadge) {
      if (dupCount > 0) {
        dupBadge.textContent = dupCount + ' exact · ~' + fmtTokens(dupTokens) + ' tok · ' + fmtUSD(dupCost);
      } else if (multiRange.length > 0) {
        dupBadge.textContent = '0 exact · ' + multiRange.length + ' multi-range';
      } else {
        dupBadge.textContent = '0 repeats';
      }
    }
    if (dupList) {
      if (exactDups.length > 0) {
        const sortedExact = exactDups.slice().sort(function (a, b) { return (Number(b.wastedTokens) || 0) - (Number(a.wastedTokens) || 0); });
        dupList.innerHTML = sortedExact.slice(0, 6).map(function (d) {
          const name = d.shortName || shortPath(d.path);
          return (
            '<div class="dup-row">' +
            '<span class="dup-row-main mono" title="' + esc(name) + '">' + esc(name) + '</span>' +
            '<span class="dup-row-meta mono">' +
              '<span class="flag-pill is-warn">' + fmtInt(d.exactRepeats) + '× repeat</span>' +
              '<span>~' + fmtTokens(d.wastedTokens || 0) + ' tok</span>' +
            '</span>' +
            '</div>'
          );
        }).join('');
      } else if (multiRange.length > 0) {
        const topMulti = multiRange.slice().sort(function (a, b) { return (Number(b.readCount) || 0) - (Number(a.readCount) || 0); }).slice(0, 4);
        dupList.innerHTML =
          '<div class="muted-sm">0 exact duplicate range reads. Top multi-range sliced files:</div>' +
          topMulti.map(function (d) {
            const name = d.shortName || shortPath(d.path);
            return (
              '<div class="dup-row">' +
              '<span class="dup-row-main mono" title="' + esc(name) + '">' + esc(name) + '</span>' +
              '<span class="dup-row-meta mono"><span>' + fmtInt(d.readCount) + ' ranges</span></span>' +
              '</div>'
            );
          }).join('');
      } else {
        dupList.innerHTML = '<div class="muted-sm">No duplicate file-range reads detected.</div>';
      }
    }

    // Waste Signals
    const totalWaste = Number(wl.totalWasteUsd) || 0;
    wasteBadge.textContent = 'Waste ' + fmtUSD(totalWaste);
    wasteBadge.className = 'panel-badge mono ' + (totalWaste >= 0.25 ? 'is-crit' : totalWaste > 0 ? 'is-warn' : 'is-ok');

    const items = [];
    if ((wl.coldMissCount || 0) > 0) {
      items.push({
        sev: 'is-warn',
        text: wl.coldMissCount + ' cold cache flush' + (wl.coldMissCount === 1 ? '' : 'es') + ' across session tree',
        cost: fmtUSD(wl.coldMissExtraCostUsd),
      });
    }
    if (dupCount > 0) {
      items.push({
        sev: 'is-warn',
        text: dupCount + ' duplicate file-range read' + (dupCount === 1 ? '' : 's') + ' (~' + fmtTokens(dupTokens) + ' tok)',
        cost: fmtUSD(dupCost),
      });
    }
    const surchargeTurns = (ci.surchargeLongContextGenerations) || 0;
    if (surchargeTurns > 0) {
      items.push({
        sev: 'is-crit',
        text: surchargeTurns + ' turn' + (surchargeTurns === 1 ? '' : 's') + ' exceeded 200K cliff surcharge',
        cost: '+' + fmtUSD(ci.surchargeExtraCostUsd || 0),
      });
    }
    (p.diagnostics || []).forEach(function (d) {
      items.push({
        sev: d.severity === 'critical' ? 'is-crit' : d.severity === 'warning' ? 'is-warn' : 'is-ok',
        text: d.message,
        cost: d.extraCostUsd > 0 ? '+' + fmtUSD(d.extraCostUsd) : '',
      });
    });

    if (items.length === 0) {
      wasteList.innerHTML = '<div class="signal-item"><div class="signal-item-main"><span class="signal-sev-dot is-ok"></span><span>No avoidable cache or duplicate-read waste detected.</span></div></div>';
      wasteBtn.hidden = true;
    } else {
      const visible = state.showAllWaste ? items : items.slice(0, 3);
      wasteList.innerHTML = visible.map(function (it) {
        return (
          '<div class="signal-item">' +
          '<div class="signal-item-main"><span class="signal-sev-dot ' + it.sev + '"></span><span>' + esc(it.text) + '</span></div>' +
          (it.cost ? '<span class="signal-item-cost mono">' + esc(it.cost) + '</span>' : '') +
          '</div>'
        );
      }).join('');
      if (items.length > 3) {
        wasteBtn.hidden = false;
        wasteBtn.textContent = state.showAllWaste ? 'Show fewer' : 'Show all (' + items.length + ')';
      } else {
        wasteBtn.hidden = true;
      }
    }
  }

  // ==================== ENHANCED TOOLS, LATENCY & RELIABILITY ====================
  function renderTools(p) {
    const tbody = document.getElementById('tools-tbody');
    const badge = document.getElementById('tools-count-badge');
    const scopeTag = document.getElementById('tools-scope-tag');
    const btn = document.getElementById('tools-expand-btn');
    if (!tbody) return;

    const s = p.summary || {};
    const ps = p.parentSummary || s;
    const ti = p.toolInsights || {};
    const list = Array.isArray(p.toolBreakdown) ? p.toolBreakdown : [];
    const parentCalls = Number(ps.toolCallCount) || list.reduce(function (a, b) { return a + (b.calls || 0); }, 0);
    const treeCalls = Number(s.toolCallCount) || parentCalls;
    const subCount = Number(s.subagentCount) || 0;
    const totalErrs = Number(s.toolErrorCount) || 0;
    const errRate = ti.errorRatePct != null ? Number(ti.errorRatePct) : (treeCalls > 0 ? (totalErrs / treeCalls) * 100 : 0);
    const mcpCalls = Number(ti.mcpCallCount) || 0;
    const truncCalls = Number(ti.truncatedCount) || 0;
    const truncExcess = Number(ti.truncatedExcessCarryUsd) || 0;

    if (badge) badge.textContent = fmtInt(treeCalls) + ' calls';
    if (scopeTag) {
      scopeTag.textContent = subCount > 0 ? 'Tree KPIs · Parent Table' : 'Session Breakdown';
    }

    const kpiTotal = document.getElementById('tools-kpi-total');
    const kpiTotalSub = document.getElementById('tools-kpi-total-sub');
    const kpiErrRate = document.getElementById('tools-kpi-err-rate');
    const kpiErrSub = document.getElementById('tools-kpi-err-sub');
    const kpiMcp = document.getElementById('tools-kpi-mcp');
    const kpiMcpSub = document.getElementById('tools-kpi-mcp-sub');
    const kpiTrunc = document.getElementById('tools-kpi-trunc');
    const kpiTruncSub = document.getElementById('tools-kpi-trunc-sub');

    if (kpiTotal) kpiTotal.textContent = fmtInt(treeCalls);
    if (kpiTotalSub) {
      kpiTotalSub.textContent = subCount > 0
        ? fmtInt(parentCalls) + ' parent · ' + fmtInt(Math.max(0, treeCalls - parentCalls)) + ' sub'
        : fmtInt(list.length) + ' distinct tools';
    }
    if (kpiErrRate) {
      kpiErrRate.textContent = fmtPct(errRate);
      kpiErrRate.className = 'mini-kpi-val mono' + (errRate >= 10 ? ' is-crit' : errRate >= 3 ? ' is-warn' : '');
    }
    if (kpiErrSub) kpiErrSub.textContent = fmtInt(totalErrs) + ' error' + (totalErrs === 1 ? '' : 's');
    if (kpiMcp) kpiMcp.textContent = fmtInt(mcpCalls);
    if (kpiMcpSub) kpiMcpSub.textContent = mcpCalls > 0 ? 'External MCP tools' : 'Built-in tools only';
    if (kpiTrunc) {
      kpiTrunc.textContent = fmtInt(truncCalls);
      kpiTrunc.className = 'mini-kpi-val mono' + (truncCalls > 0 ? ' is-warn' : '');
    }
    if (kpiTruncSub) {
      kpiTruncSub.textContent = truncExcess > 0 ? '+' + fmtUSD(truncExcess) + ' excess carry' : 'No capped outputs';
    }

    if (list.length === 0) {
      tbody.innerHTML = '<tr><td colspan="7" class="muted-sm">No tool calls recorded yet.</td></tr>';
      if (btn) btn.hidden = true;
    } else {
      const visible = state.showAllTools ? list : list.slice(0, 8);
      tbody.innerHTML = visible.map(function (t) {
        const p95 = fmtDurationMs(t.p95DurationMs);
        const maxD = fmtDurationMs(t.maxDurationMs);
        const latStr = (p95 === '—' && maxD === '—') ? '—' : p95 + ' / ' + maxD;
        const mcpSub = t.mcpServer ? '<span class="cell-sub mono">mcp:' + esc(t.mcpServer) + '</span>' : '';
        const truncTag = (t.truncatedCalls || 0) > 0 ? ' <span class="flag-pill is-warn">' + fmtInt(t.truncatedCalls) + ' trunc</span>' : '';
        return (
          '<tr>' +
          '<td><div class="cell-stack"><span class="mono"><strong>' + esc(t.name) + '</strong></span>' + mcpSub + '</div></td>' +
          '<td>' + formatCategoryBadge(t.category) + '</td>' +
          '<td class="num mono">' + fmtInt(t.calls) + truncTag + '</td>' +
          '<td class="num mono' + (t.errors > 0 ? ' cell-err' : '') + '">' + fmtInt(t.errors) + '</td>' +
          '<td class="num mono">' + latStr + '</td>' +
          '<td class="num mono">' + fmtBytes(t.totalOutputBytes) + '</td>' +
          '<td class="num mono">' + fmtUSD(t.carryCostUsd) + '</td>' +
          '</tr>'
        );
      }).join('');
      if (btn) {
        if (list.length > 8) {
          btn.hidden = false;
          btn.textContent = state.showAllTools ? 'Show fewer tools' : 'Show all ' + list.length + ' tools';
        } else {
          btn.hidden = true;
        }
      }
    }

    // Slowest & Largest Tool Calls highlight
    const slowest = Array.isArray(p.slowestTools) ? p.slowestTools : [];
    const largest = Array.isArray(p.largestTools) ? p.largestTools : [];
    const hlDetails = document.getElementById('tools-highlights-details');
    const hlBadge = document.getElementById('tools-highlights-badge');
    const slowBody = document.getElementById('slowest-tools-tbody');
    const largeBody = document.getElementById('largest-tools-tbody');

    if (hlBadge) {
      hlBadge.textContent = slowest.length + ' slowest · ' + largest.length + ' largest';
    }
    if (hlDetails) {
      hlDetails.hidden = slowest.length === 0 && largest.length === 0;
    }
    if (slowBody) {
      if (slowest.length === 0) {
        slowBody.innerHTML = '<tr><td colspan="4" class="muted-sm">No timed tool calls yet.</td></tr>';
      } else {
        slowBody.innerHTML = slowest.slice(0, 6).map(function (tc) {
          const errTag = tc.status === 'ERROR' ? ' <span class="flag-pill is-crit">ERR</span>' : '';
          const tgt = tc.target ? '<span class="cell-sub mono cell-truncate" title="' + esc(tc.target) + '">' + esc(tc.target) + '</span>' : '';
          return (
            '<tr>' +
            '<td class="mono">T' + fmtInt(tc.generationIndex) + '</td>' +
            '<td><div class="cell-stack"><span class="mono"><strong>' + esc(tc.name) + '</strong>' + errTag + '</span>' + tgt + '</div></td>' +
            '<td class="num mono"><strong>' + fmtDurationMs(tc.durationMs) + '</strong></td>' +
            '<td class="num mono">' + fmtBytes(tc.outputBytes) + '</td>' +
            '</tr>'
          );
        }).join('');
      }
    }
    if (largeBody) {
      if (largest.length === 0) {
        largeBody.innerHTML = '<tr><td colspan="4" class="muted-sm">No large tool outputs yet.</td></tr>';
      } else {
        largeBody.innerHTML = largest.slice(0, 6).map(function (tc) {
          const truncTag = tc.truncated ? ' <span class="flag-pill is-warn">Trunc</span>' : '';
          const tgt = tc.target ? '<span class="cell-sub mono cell-truncate" title="' + esc(tc.target) + '">' + esc(tc.target) + '</span>' : '';
          return (
            '<tr>' +
            '<td class="mono">T' + fmtInt(tc.generationIndex) + '</td>' +
            '<td><div class="cell-stack"><span class="mono"><strong>' + esc(tc.name) + '</strong>' + truncTag + '</span>' + tgt + '</div></td>' +
            '<td class="num mono"><strong>' + fmtBytes(tc.outputBytes) + '</strong></td>' +
            '<td class="num mono">' + (tc.carryCostUsd > 0 ? fmtUSD(tc.carryCostUsd) : '—') + '</td>' +
            '</tr>'
          );
        }).join('');
      }
    }
  }

  // ==================== RENDER LOCAL HISTORY ====================
  function renderHistoryView() {
    const o = state.overall;
    if (!o) return;
    const aw = o.activeWindow || (o.windows && o.windows.last7Days) || {};

    document.getElementById('hist-kpi-spend').textContent = fmtUSD(aw.actualCostUsd);
    document.getElementById('hist-kpi-daily').textContent = '7D avg ' + fmtUSD(o.dailyBurnAvg7dUsd) + '/day';
    document.getElementById('hist-kpi-sessions').textContent = fmtInt(aw.sessionCount);
    document.getElementById('hist-kpi-subagents').textContent = fmtInt(aw.subagentCount) + ' subagents · ' + fmtInt(aw.generations) + ' turns';
    const cacheVal = o.warmCacheHitPct != null ? o.warmCacheHitPct : aw.overallCacheHitRate;
    document.getElementById('hist-kpi-cache').textContent = fmtPct(cacheVal);
    document.getElementById('hist-kpi-savings').textContent = 'Saved ' + fmtUSD(aw.cacheSavingsUsd) + ' (' + fmtPct(aw.cacheSavingsPct) + ')';

    renderHistoryChart(o.dailyTrend || []);
    renderHistorySessionsTable(o.allSessions || o.topSessions || []);
    renderHistoryWorkspaces(o.workspaces || []);
    renderHistoryTiers(o.modelTiers || []);
    renderHistoryTools(o.toolBreakdown || [], aw);
    renderHistorySkills(o.skillInsights || {});
  }

  function renderHistoryChart(points) {
    const container = document.getElementById('history-chart-container');
    const readout = document.getElementById('history-hover-readout');
    if (!container) return;
    if (!points || points.length === 0) {
      container.innerHTML = '<div class="muted-sm" style="padding:28px 0">No indexed daily trend points in this window.</div>';
      return;
    }

    const W = 1180;
    const H = 240;
    const padL = 54;
    const padR = 46;
    const padT = 18;
    const padB = 28;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    let maxUsd = 0.05;
    points.forEach(function (pt) {
      const c = Number(pt.actualCostUsd) || 0;
      if (c > maxUsd) maxUsd = c;
    });
    const yCost = function (v) { return padT + plotH - (Math.max(0, v) / maxUsd) * plotH; };
    const yPct = function (pct) {
      const clamped = Math.max(0, Math.min(100, Number(pct) || 0));
      return padT + plotH - (clamped / 100) * plotH;
    };

    const n = points.length;
    const slotW = plotW / Math.max(1, n);
    const barW = Math.max(6, Math.min(36, slotW * 0.56));
    let svg = '<svg class="chart-svg" viewBox="0 0 ' + W + ' ' + H + '">';

    [0, 0.5, 1].forEach(function (frac) {
      const gy = padT + plotH * (1 - frac);
      svg += '<line x1="' + padL + '" y1="' + gy.toFixed(1) + '" x2="' + (W - padR) + '" y2="' + gy.toFixed(1) + '" stroke="var(--border-subtle)"/>';
      svg += '<text x="' + (padL - 8) + '" y="' + (gy + 4).toFixed(1) + '" text-anchor="end" font-size="11" fill="var(--ink-muted)" font-family="var(--font-mono)">' + fmtUSD(maxUsd * frac) + '</text>';
      svg += '<text x="' + (W - padR + 8) + '" y="' + (gy + 4).toFixed(1) + '" text-anchor="start" font-size="11" fill="var(--series-cache)" font-family="var(--font-mono)">' + Math.round(frac * 100) + '%</text>';
    });

    const linePts = [];
    const labelStep = n > 14 ? Math.ceil(n / 10) : 1;
    points.forEach(function (pt, idx) {
      const cx = padL + idx * slotW + slotW / 2;
      const bx = cx - barW / 2;
      const yTop = yCost(pt.actualCostUsd);
      const bh = Math.max(2, yCost(0) - yTop);
      const py = yPct(pt.overallCacheHitRate);
      if ((pt.sessionCount || 0) > 0) {
        linePts.push(cx.toFixed(1) + ',' + py.toFixed(1));
      }

      svg += '<g class="chart-hit" tabindex="0" data-day-idx="' + idx + '">';
      svg += '<rect class="chart-bar-hi" x="' + (padL + idx * slotW).toFixed(1) + '" y="' + padT + '" width="' + slotW.toFixed(1) + '" height="' + plotH + '" fill="var(--accent-primary)" fill-opacity="0"/>';
      if ((pt.actualCostUsd || 0) > 0) {
        svg += '<rect x="' + bx.toFixed(1) + '" y="' + yTop.toFixed(1) + '" width="' + barW.toFixed(1) + '" height="' + bh.toFixed(1) + '" rx="2" fill="var(--series-input)"/>';
      }
      if (idx === 0 || idx === n - 1 || idx % labelStep === 0) {
        svg += '<text x="' + cx.toFixed(1) + '" y="' + (H - 8) + '" text-anchor="middle" font-size="11" fill="var(--ink-muted)" font-family="var(--font-mono)">' + esc((pt.date || '').slice(5)) + '</text>';
      }
      svg += '</g>';
    });

    if (linePts.length > 1) {
      svg += '<polyline fill="none" stroke="var(--series-cache)" stroke-width="2.4" points="' + linePts.join(' ') + '"/>';
    }
    points.forEach(function (pt, idx) {
      if ((pt.sessionCount || 0) === 0) return;
      const cx = padL + idx * slotW + slotW / 2;
      const py = yPct(pt.overallCacheHitRate);
      svg += '<circle cx="' + cx.toFixed(1) + '" cy="' + py.toFixed(1) + '" r="3.8" fill="var(--series-cache)"/>';
    });
    svg += '</svg>';
    container.innerHTML = svg;

    function showDay(idx) {
      const pt = points[idx];
      if (!pt || !readout) return;
      readout.textContent = pt.date + ': ' + fmtUSD(pt.actualCostUsd) + ' · Cache ' + fmtPct(pt.overallCacheHitRate) + ' · ' + (pt.sessionCount || 0) + ' sessions · ' + (pt.generations || 0) + ' turns';
    }
    showDay(points.length - 1);
    container.querySelectorAll('.chart-hit').forEach(function (g) {
      const idx = Number(g.getAttribute('data-day-idx'));
      g.addEventListener('pointerenter', function () { showDay(idx); });
      g.addEventListener('focus', function () { showDay(idx); });
    });
  }

  function renderHistorySessionsTable(sessions) {
    const tbody = document.getElementById('history-sessions-tbody');
    const countEl = document.getElementById('history-session-count');
    if (!tbody) return;

    const q = state.historySearch.trim().toLowerCase();
    const filtered = q
      ? sessions.filter(function (s) {
          return (s.title || '').toLowerCase().includes(q) ||
            (s.cwd || '').toLowerCase().includes(q) ||
            (s.activeModel || '').toLowerCase().includes(q);
        })
      : sessions;

    countEl.textContent = filtered.length + ' session' + (filtered.length === 1 ? '' : 's');
    if (filtered.length === 0) {
      tbody.innerHTML = '<tr><td colspan="7" class="muted-sm">No matching local sessions found.</td></tr>';
      return;
    }

    tbody.innerHTML = filtered.map(function (s) {
      const cacheStr = s.warmCacheHitPct != null
        ? 'Warm ' + fmtPct(s.warmCacheHitPct)
        : 'All-turn ' + fmtPct(s.overallCacheHitRate);
      return (
        '<tr data-open-conv="' + esc(s.conversationId) + '">' +
        '<td><strong>' + esc((s.title || s.conversationId || 'Session').slice(0, 64)) + '</strong></td>' +
        '<td class="mono">' + esc(shortPath(s.cwd)) + '</td>' +
        '<td class="mono">' + esc(s.activeModel || 'auto') + '</td>' +
        '<td class="num mono">' + fmtInt(s.generations) + '</td>' +
        '<td class="num mono">' + cacheStr + '</td>' +
        '<td class="num mono"><strong>' + fmtUSD(s.actualCostUsd) + '</strong></td>' +
        '<td class="num mono">' + fmtRelTime(s.updatedAt || s.updatedAtMs) + '</td>' +
        '</tr>'
      );
    }).join('');

    tbody.querySelectorAll('tr[data-open-conv]').forEach(function (tr) {
      tr.addEventListener('click', function () {
        const cid = tr.getAttribute('data-open-conv');
        if (!cid) return;
        state.conversationId = cid;
        state.inspectedAgentId = '';
        state.inspectedPulse = null;
        state.autoFollow = false;
        syncAutoFollowButton();
        navigateTo('live', true);
      });
    });
  }

  function renderHistoryWorkspaces(list) {
    const tbody = document.getElementById('history-workspaces-tbody');
    if (!tbody) return;
    if (!list.length) {
      tbody.innerHTML = '<tr><td colspan="4" class="muted-sm">No workspace rollups yet.</td></tr>';
      return;
    }
    tbody.innerHTML = list.map(function (w) {
      return (
        '<tr>' +
        '<td class="mono">' + esc(shortPath(w.cwd || w.workspace)) + '</td>' +
        '<td class="num mono">' + fmtInt(w.sessionCount) + '</td>' +
        '<td class="num mono">' + fmtPct(w.overallCacheHitRate) + '</td>' +
        '<td class="num mono"><strong>' + fmtUSD(w.actualCostUsd) + '</strong></td>' +
        '</tr>'
      );
    }).join('');
  }

  function renderHistoryTiers(list) {
    const tbody = document.getElementById('history-tiers-tbody');
    if (!tbody) return;
    if (!list.length) {
      tbody.innerHTML = '<tr><td colspan="4" class="muted-sm">No model tier data yet.</td></tr>';
      return;
    }
    tbody.innerHTML = list.map(function (t) {
      return (
        '<tr>' +
        '<td><strong>' + esc(t.label || t.tierId) + '</strong></td>' +
        '<td class="num mono">' + fmtInt(t.generations) + '</td>' +
        '<td class="num mono">' + fmtPct(t.sharePct) + '</td>' +
        '<td class="num mono"><strong>' + fmtUSD(t.actualCostUsd) + '</strong></td>' +
        '</tr>'
      );
    }).join('');
  }

  function renderHistoryTools(list, activeWindow) {
    const tbody = document.getElementById('history-tools-tbody');
    const badge = document.getElementById('history-tools-badge');
    if (!tbody) return;
    const tools = Array.isArray(list) ? list : [];
    const totalCalls = (activeWindow && activeWindow.toolCallCount) || tools.reduce(function (a, b) { return a + (Number(b.calls) || 0); }, 0);
    const totalErrs = (activeWindow && activeWindow.toolErrorCount) || tools.reduce(function (a, b) { return a + (Number(b.errors) || 0); }, 0);
    if (badge) {
      badge.textContent = fmtInt(totalCalls) + ' calls' + (totalErrs > 0 ? ' · ' + fmtInt(totalErrs) + ' err' : '');
    }
    if (tools.length === 0) {
      tbody.innerHTML = '<tr><td colspan="5" class="muted-sm">No cross-session tool telemetry in this window.</td></tr>';
      return;
    }
    tbody.innerHTML = tools.slice(0, 10).map(function (t) {
      return (
        '<tr>' +
        '<td><div class="cell-title-row"><strong class="mono">' + esc(t.name) + '</strong>' + formatCategoryBadge(t.category) + '</div></td>' +
        '<td class="num mono">' + fmtInt(t.calls) + '</td>' +
        '<td class="num mono' + (t.errors > 0 ? ' cell-err' : '') + '">' + fmtInt(t.errors) + '</td>' +
        '<td class="num mono">' + fmtBytes(t.totalOutputBytes) + '</td>' +
        '<td class="num mono"><strong>' + fmtUSD(t.carryCostUsd) + '</strong></td>' +
        '</tr>'
      );
    }).join('');
  }

  function renderHistorySkills(si) {
    const badge = document.getElementById('history-skills-badge');
    const slashEl = document.getElementById('history-slash-list');
    const tbody = document.getElementById('history-skills-tbody');
    if (!tbody) return;
    const skills = Array.isArray(si && si.skills) ? si.skills : [];
    const workflows = Array.isArray(si && si.slashWorkflows) ? si.slashWorkflows : [];
    if (badge) {
      badge.textContent = skills.length + ' skill' + (skills.length === 1 ? '' : 's') + ' · ' + workflows.length + ' slash';
    }
    if (slashEl) {
      if (workflows.length > 0) {
        slashEl.hidden = false;
        slashEl.innerHTML = renderSlashPillsHTML(workflows.slice(0, 12));
      } else {
        slashEl.hidden = true;
        slashEl.innerHTML = '';
      }
    }
    if (skills.length === 0) {
      tbody.innerHTML = '<tr><td colspan="4" class="muted-sm">No skill triggers recorded in this window.</td></tr>';
      return;
    }
    tbody.innerHTML = skills.slice(0, 10).map(function (sk) {
      const bloatBadge = sk.isBloated ? '<span class="flag-pill is-warn">Bloated</span>' : '';
      const scopeBadge = sk.scope ? '<span class="scope-tag mono">' + esc(sk.scope) + '</span>' : '';
      return (
        '<tr>' +
        '<td><div class="cell-stack">' +
          '<div class="cell-title-row"><strong class="mono">' + esc(sk.skillName || 'skill') + '</strong>' + bloatBadge + '</div>' +
          (scopeBadge ? '<div>' + scopeBadge + '</div>' : '') +
        '</div></td>' +
        '<td class="num mono">' + fmtInt(sk.readCount) + '</td>' +
        '<td class="num mono">~' + fmtTokens(sk.estimatedTokens) + '</td>' +
        '<td class="num mono"><strong>' + fmtUSD(sk.carryCostUsd || 0) + '</strong></td>' +
        '</tr>'
      );
    }).join('');
  }

  // ==================== RENDER DIAGNOSTICS ====================
  function renderDiagnosticsSignalBand() {
    if (state.pricing) {
      document.getElementById('diag-signal-pricing').textContent = state.pricing.hasOverrides ? 'Custom' : 'Default';
    }
    if (state.audit) {
      document.getElementById('diag-signal-turn0').textContent = fmtTokens(state.audit.estimatedTurn0Tokens);
      document.getElementById('diag-signal-grade').textContent = 'Health Grade ' + (state.audit.grade || '—') + ' · Score ' + (state.audit.healthScore || 0) + '/100';
    }
    if (state.budget && state.budget.config) {
      const cfg = state.budget.config;
      document.getElementById('diag-signal-budget').textContent = cfg.enabled ? fmtUSD(cfg.maxSessionUsd) : 'Off';
    }
  }

  function renderPricingTable() {
    const tbody = document.getElementById('pricing-tbody');
    const badge = document.getElementById('pricing-status-badge');
    if (!tbody || !state.pricing) return;

    badge.textContent = state.pricing.hasOverrides ? 'Custom Overrides Active' : 'Default Reference Rates';
    badge.className = 'panel-badge ' + (state.pricing.hasOverrides ? 'is-warn' : 'is-ok');

    const order = [
      'gemini-4-carbon',
      'gemini-4-neon',
      'gemini-4-hydrogen',
      'gemini-3-pro',
      'gemini-3-flash',
      'claude-sonnet',
      'pro',
      'flash',
      'flash-lite',
    ];
    const tiers = state.pricing.tiers || {};
    tbody.innerHTML = order.map(function (id) {
      const t = tiers[id];
      if (!t) return '';
      const field = function (k, v) {
        return '<td class="num"><input type="number" step="0.005" min="0" class="rate-input" data-tier="' + id + '" data-field="' + k + '" value="' + Number(v || 0) + '" aria-label="' + esc(t.label + ' ' + k) + '"></td>';
      };
      return (
        '<tr>' +
        '<td><strong>' + esc(t.label || id) + '</strong><div class="muted-sm mono">' + esc(id) + '</div></td>' +
        field('inputPer1M', t.inputPer1M) +
        field('cacheReadPer1M', t.cacheReadPer1M) +
        field('outputPer1M', t.outputPer1M) +
        field('longInputPer1M', t.longInputPer1M) +
        field('longCacheReadPer1M', t.longCacheReadPer1M) +
        field('longOutputPer1M', t.longOutputPer1M) +
        '</tr>'
      );
    }).join('');

    tbody.querySelectorAll('.rate-input').forEach(function (inp) {
      inp.addEventListener('input', function () {
        state.pricingDirty = true;
      });
    });
  }

  function renderDoctorPanel() {
    const a = state.audit;
    if (!a) return;
    const gradeEl = document.getElementById('doctor-grade-badge');
    gradeEl.textContent = 'Grade ' + (a.grade || '—') + ' (' + (a.healthScore || 0) + ')';
    gradeEl.className = 'panel-badge mono ' + ((a.healthScore || 0) >= 80 ? 'is-ok' : (a.healthScore || 0) >= 60 ? 'is-warn' : 'is-crit');

    const rulesArr = a.rules || [];
    const pluginsArr = a.plugins || [];
    const skillsArr = a.skills || [];
    const mcpArr = a.mcpServers || [];
    const metaEl = document.getElementById('doctor-scan-meta');
    if (metaEl) {
      const scannedAt = a.generatedAt ? new Date(a.generatedAt).toLocaleTimeString() : new Date().toLocaleTimeString();
      const wsLabel = a.workspace ? shortPath(a.workspace) : 'global config';
      const carryStr = a.carry30TurnWarmProUsd != null ? ' · ~' + fmtUSD(a.carry30TurnWarmProUsd) + ' / 30-turn carry' : '';
      metaEl.textContent =
        (state.demo ? 'DEMO · ' : 'Scanned ' + scannedAt + ' · ') +
        wsLabel + ' · ' +
        rulesArr.length + ' rules · ' +
        pluginsArr.length + ' plugins · ' +
        skillsArr.length + ' skills · ' +
        mcpArr.length + ' MCP servers' + carryStr;
    }

    document.getElementById('doctor-total-tokens').textContent = fmtInt(a.estimatedTurn0Tokens);
    const rulesBudget = Number(a.rulesBudgetTokens) || 20000;
    const rulesTok = Number(a.alwaysOnRulesTokens) || 0;
    document.getElementById('doctor-rules-budget').textContent = 'Rules: ' + fmtTokens(rulesTok) + ' / ' + fmtTokens(rulesBudget);
    document.getElementById('doctor-cliff-share').textContent = '200K guide used: ' + fmtPct(a.cliffHeadroomConsumedPct);

    const bar = document.getElementById('doctor-budget-bar');
    const pct = Math.min(100, (rulesTok / rulesBudget) * 100);
    bar.style.width = pct.toFixed(1) + '%';
    bar.className = 'signal-track-fill ' + (a.rulesOverBudget ? 'is-crit' : pct > 75 ? 'is-warn' : '');

    document.getElementById('doctor-breakdown-grid').innerHTML =
      '<div class="doctor-mini-cell"><div class="metric-label-sm">Always-On Rules (' + rulesArr.length + ')</div><div class="doctor-mini-val mono">' + fmtTokens(a.alwaysOnRulesTokens) + '</div></div>' +
      '<div class="doctor-mini-cell"><div class="metric-label-sm">Skill Catalog (' + skillsArr.length + ')</div><div class="doctor-mini-val mono">' + fmtTokens(a.skillCatalogTokens) + '</div></div>' +
      '<div class="doctor-mini-cell"><div class="metric-label-sm">MCP Schemas (' + mcpArr.length + ')</div><div class="doctor-mini-val mono">' + fmtTokens(a.mcpSchemaTokens) + '</div></div>';

    const renderRem = function (r) {
      if (typeof r === 'string') {
        return '<div class="signal-item"><div class="signal-item-main"><span class="signal-sev-dot is-warn"></span><span>' + esc(r) + '</span></div></div>';
      }
      const sev = String(r.severity || 'MEDIUM').toUpperCase();
      const dotCls = sev === 'HIGH' ? 'is-crit' : 'is-warn';
      const reclaim = Number(r.reclaimableTurn0Tok) || 0;
      const saveUSD = Number(r.savings30TurnProUsd) || 0;
      const badgeParts = [];
      if (reclaim > 0) badgeParts.push('-' + fmtTokens(reclaim) + ' tok');
      if (saveUSD > 0) badgeParts.push(fmtUSD(saveUSD) + '/30t');
      const badgeHTML = badgeParts.length > 0
        ? '<span class="sub-meta-pill mono">' + esc(badgeParts.join(' · ')) + '</span>'
        : '';
      return (
        '<div class="signal-item">' +
          '<div class="signal-item-main">' +
            '<span class="signal-sev-dot ' + dotCls + '"></span>' +
            '<span><strong>[' + esc(sev) + '] ' + esc(r.title || 'Finding') + '</strong>' +
            (r.action ? '<br><span class="muted-sm">' + esc(r.action) + '</span>' : '') +
            '</span>' +
          '</div>' +
          badgeHTML +
        '</div>'
      );
    };

    const remEl = document.getElementById('doctor-remediations');
    const rems = a.remediations || [];
    if (rems.length === 0) {
      remEl.innerHTML = '<div class="signal-item"><div class="signal-item-main"><span class="signal-sev-dot is-ok"></span><span>Static Turn-0 prompt overhead is within healthy budget.</span></div></div>';
    } else {
      const topHTML = rems.slice(0, 6).map(renderRem).join('');
      const extraHTML = rems.length > 6
        ? '<details class="disclosure mt-12"><summary class="disclosure-summary compact-summary"><span class="subpanel-title">Show ' + (rems.length - 6) + ' more findings (' + rems.length + ' total)</span></summary><div class="signal-list mt-12">' +
          rems.slice(6, 40).map(renderRem).join('') +
          '</div></details>'
        : '';
      remEl.innerHTML = topHTML + extraHTML;
    }

    const items = [];
    mcpArr.forEach(function (m) {
      const eagerCnt = Number(m.eagerToolCount) || 0;
      const lazyCnt = m.lazyToolCount != null ? Number(m.lazyToolCount) : Math.max(0, (Number(m.toolCount) || 0) - eagerCnt);
      const modeTag = eagerCnt > 0 ? eagerCnt + ' eager, ' + lazyCnt + ' lazy' : lazyCnt + ' lazy';
      const tok = m.turn0EstTokens != null ? Number(m.turn0EstTokens) : Number(m.eagerEstTokens) || 0;
      items.push({
        kind: 'MCP',
        name: (m.serverName || m.name || 'mcp') + ' (' + modeTag + (m.largestToolName ? ', max: ' + m.largestToolName : '') + ')',
        tokens: tok,
      });
    });
    rulesArr.forEach(function (r) {
      items.push({
        kind: 'Rule',
        name: (r.displayPath || r.name || r.path || 'rule') + (r.scope ? ' [' + r.scope + ']' : ''),
        tokens: Number(r.estimatedTokens) || 0,
      });
    });
    pluginsArr.forEach(function (p) {
      items.push({
        kind: 'Plugin',
        name: (p.name || p.manifestName || 'plugin') + ' (' + (p.skillCount || 0) + ' skills)',
        tokens: Number(p.estimatedTokens) || 0,
      });
    });
    skillsArr.forEach(function (s) {
      const extra = s.isBloated ? ' · bloated (' + fmtTokens(s.onDemandTokens) + ' on-demand)' : '';
      const src = s.pluginName || s.scope || '';
      items.push({
        kind: 'Skill',
        name: (s.name || s.path || 'skill') + (src ? ' [' + src + ']' : '') + extra,
        tokens: Number(s.catalogTokens) || 0,
      });
    });
    items.sort(function (x, y) { return y.tokens - x.tokens; });

    document.getElementById('doctor-inventory-count').textContent = items.length + ' items';
    document.getElementById('doctor-inventory-body').innerHTML = items.length === 0
      ? '<div class="muted-sm">No local rules, plugins, skills, or MCP schemas detected.</div>'
      : items.slice(0, 50).map(function (it) {
          return '<div class="inventory-row"><span><strong>' + esc(it.kind) + '</strong> · ' + esc(it.name) + '</span><span class="mono">' + fmtTokens(it.tokens) + ' tok</span></div>';
        }).join('');
  }

  function renderBudgetForm() {
    const b = state.budget && state.budget.config;
    if (!b) return;
    document.getElementById('budget-enabled').checked = Boolean(b.enabled);
    document.getElementById('budget-max-usd').value = b.maxSessionUsd != null ? b.maxSessionUsd : 5.0;
    document.getElementById('budget-cliff-enabled').checked = Boolean(b.cliffWarnEnabled);
    document.getElementById('budget-cliff-tokens').value = b.cliffWarnTokens != null ? b.cliffWarnTokens : 180000;
    const bloatEnabledEl = document.getElementById('budget-bloat-enabled');
    const largeFileKbEl = document.getElementById('budget-large-file-kb');
    const kbVal = b.largeFileWarnKb != null && Number(b.largeFileWarnKb) > 0 ? Number(b.largeFileWarnKb) : 40;
    if (bloatEnabledEl) bloatEnabledEl.checked = Boolean(b.bloatGuardEnabled);
    if (largeFileKbEl) largeFileKbEl.value = kbVal;
    const badge = document.getElementById('budget-status-badge');
    const activeGuards = [];
    if (b.enabled) activeGuards.push(fmtUSD(b.maxSessionUsd));
    if (b.cliffWarnEnabled) activeGuards.push('Cliff');
    if (b.bloatGuardEnabled) activeGuards.push('Large-File ' + kbVal + 'KB');
    badge.textContent = activeGuards.length > 0 ? 'Active · ' + activeGuards.join(' + ') : 'Off';
    badge.className = 'panel-badge ' + (activeGuards.length > 0 ? 'is-ok' : '');
  }

  // ==================== ANALYSIS & RECOMMENDATIONS MODAL ====================
  function copyTextToClipboard(text) {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      return navigator.clipboard.writeText(text).then(function () { return true; }).catch(function () { return fallbackCopy(text); });
    }
    return Promise.resolve(fallbackCopy(text));
  }

  function fallbackCopy(text) {
    try {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.setAttribute('readonly', '');
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand('copy');
      document.body.removeChild(ta);
      return ok;
    } catch (_) {
      return false;
    }
  }

  function buildAdvisorBundle(focusMode) {
    const p = state.rootPulse;
    const a = state.audit;
    const recs = [];
    let topBloatedSkill = null;
    let topColdCause = null;
    let topHeavyTool = null;

    if (p && p.mode !== 'empty') {
      const s = p.summary || {};
      const gov = p.governance || {};
      const wl = p.wasteLedger || {};
      const ci = p.cacheInsights || {};
      const si = p.skillInsights || {};
      const warm = s.warmCacheHitRate != null ? Number(s.warmCacheHitRate) : Number(s.overallCacheHitRate || 0);

      // Identify top cold-miss cause
      const byCause = ci.coldMissByCause || {};
      const causeEntries = Object.keys(byCause)
        .map(function (k) { return { cause: k, count: Number(byCause[k]) || 0 }; })
        .filter(function (x) { return x.count > 0; })
        .sort(function (a, b) { return b.count - a.count; });
      if (causeEntries.length > 0) {
        topColdCause = causeEntries[0];
      }

      // Identify top bloated triggered skill
      const skills = Array.isArray(si.skills) ? si.skills : [];
      const bloatedSkills = skills
        .filter(function (sk) { return Boolean(sk.isBloated); })
        .sort(function (a, b) { return (Number(b.carryCostUsd) || 0) - (Number(a.carryCostUsd) || 0) || (Number(b.bytesRead) || 0) - (Number(a.bytesRead) || 0); });
      if (bloatedSkills.length > 0) {
        topBloatedSkill = bloatedSkills[0];
      }

      // Identify top heavy tool
      const tools = Array.isArray(p.toolBreakdown) ? p.toolBreakdown.slice() : [];
      tools.sort(function (a, b) { return (Number(b.carryCostUsd) || 0) - (Number(a.carryCostUsd) || 0) || (Number(b.totalOutputBytes) || 0) - (Number(a.totalOutputBytes) || 0); });
      if (tools.length > 0) {
        topHeavyTool = tools[0];
      }

      const coldCount = Number(ci.coldMissCount != null ? ci.coldMissCount : wl.coldMissCount) || 0;
      const coldExtraUsd = Number(wl.coldMissExtraCostUsd) || 0;
      if (warm > 0 && warm < 80) {
        const causeHint = topColdCause
          ? ' Primary cause: ' + formatCauseLabel(topColdCause.cause) + ' (' + topColdCause.count + '/' + coldCount + ').'
          : '';
        recs.push({
          sev: warm < 60 ? 'HIGH' : 'MEDIUM',
          title: 'Warm prefix cache hit rate is ' + warm.toFixed(1) + '% (target >= 80%)',
          action: 'Avoid mid-session model switches, prefix mutations, and long idle gaps (>5 min) to preserve prefix cache hits.' + causeHint,
          impact: coldExtraUsd > 0 ? fmtUSD(coldExtraUsd) + ' cold-miss overhead' : '',
        });
      } else if (topColdCause && coldCount > 0 && coldExtraUsd >= 0.05) {
        recs.push({
          sev: coldExtraUsd >= 0.5 ? 'HIGH' : 'MEDIUM',
          title: coldCount + ' prefix cache cold miss' + (coldCount === 1 ? '' : 'es') + ' — top cause: ' + formatCauseLabel(topColdCause.cause) + ' (' + topColdCause.count + ')',
          action: 'Stabilize system prompt/tool prefix and avoid mid-session config or model changes to prevent cache flushes.',
          impact: '+' + fmtUSD(coldExtraUsd) + ' extra',
        });
      }

      if (topBloatedSkill) {
        recs.push({
          sev: (topBloatedSkill.carryCostUsd || 0) >= 0.1 ? 'HIGH' : 'MEDIUM',
          title: 'Bloated skill triggered: ' + topBloatedSkill.skillName + ' (~' + fmtTokens(topBloatedSkill.estimatedTokens) + ' tok, ' + fmtInt(topBloatedSkill.readCount) + ' reads)',
          action: 'Trim ' + topBloatedSkill.skillName + ' SKILL.md below 12 KB and move reference material into on-demand files.',
          impact: (topBloatedSkill.carryCostUsd || 0) > 0 ? fmtUSD(topBloatedSkill.carryCostUsd) + ' carry' : '',
        });
      }

      if (topHeavyTool && ((topHeavyTool.carryCostUsd || 0) >= 0.02 || (topHeavyTool.errors || 0) >= 3 || (topHeavyTool.totalOutputBytes || 0) >= 65536)) {
        recs.push({
          sev: (topHeavyTool.carryCostUsd || 0) >= 0.5 || (topHeavyTool.errors || 0) >= 5 ? 'HIGH' : 'MEDIUM',
          title: 'Top heavy tool: ' + topHeavyTool.name + ' (' + fmtInt(topHeavyTool.calls) + ' calls, ' + fmtBytes(topHeavyTool.totalOutputBytes) + (topHeavyTool.errors > 0 ? ', ' + fmtInt(topHeavyTool.errors) + ' err' : '') + ')',
          action: 'Scope ' + topHeavyTool.name + ' outputs with line ranges, head/tail limits, or quieter flags to reduce forward carry tokens.',
          impact: (topHeavyTool.carryCostUsd || 0) > 0 ? fmtUSD(topHeavyTool.carryCostUsd) + ' carry' : '',
        });
      }

      if ((wl.duplicateReadCount || 0) > 0) {
        recs.push({
          sev: wl.duplicateReadCount >= 5 ? 'HIGH' : 'MEDIUM',
          title: wl.duplicateReadCount + ' duplicate file-range read(s) (~' + fmtTokens(wl.duplicateReadTokens || 0) + ' tok)',
          action: 'Use targeted StartLine/EndLine on read_file instead of re-reading identical ranges across turns.',
          impact: (wl.duplicateReadCostUsd || 0) > 0 ? fmtUSD(wl.duplicateReadCostUsd) + ' waste' : '',
        });
      }

      const surchargeTurns = Number(ci.surchargeLongContextGenerations || s.treeSurchargeTurns) || 0;
      const surchargeExtraUsd = Number(ci.surchargeExtraCostUsd) || 0;
      if ((s.latestContextTokens || 0) >= 160000 || surchargeTurns > 0) {
        recs.push({
          sev: surchargeTurns > 0 ? 'HIGH' : 'MEDIUM',
          title: surchargeTurns > 0
            ? 'Context reached ' + fmtTokens(s.treePeakContextTokens || s.latestContextTokens) + ' tokens (' + surchargeTurns + ' >200K Pro surcharge turns)'
            : 'Context reached ' + fmtTokens(s.treePeakContextTokens || s.latestContextTokens) + ' tokens (context-rot zone; flat-priced on Gemini 4)',
          action: surchargeTurns > 0
            ? 'Run /compact between milestones to keep context crisp and avoid >200K Pro surcharge tiers.'
            : 'Gemini 4 has no >200K price surcharge, but running /compact at milestones or after 5m idle cuts latency and per-turn token carry.',
          impact: surchargeExtraUsd > 0 ? fmtUSD(surchargeExtraUsd) + ' surcharge' : '',
        });
      }

      if ((gov.recommendations || []).length > 0) {
        gov.recommendations.slice(0, 3).forEach(function (gr) {
          const title = gr.title || gr.headline || gr.summary || '';
          const act = gr.corporateAction || gr.action || gr.recommendation || gr.finding || gr.detail || '';
          if (!title) return;
          const dup = recs.some(function (x) { return x.title === title; });
          if (!dup) {
            const savUsd = gr.estimatedSavingsUsd != null ? Number(gr.estimatedSavingsUsd) : Number(gr.potentialSavingsUsd || 0);
            recs.push({
              sev: String(gr.priority || gr.severity || 'MEDIUM').toUpperCase(),
              title: title,
              action: act,
              impact: savUsd > 0 ? fmtUSD(savUsd) + ' potential' : '',
            });
          }
        });
      }
    }

    if (a && (a.remediations || []).length > 0) {
      a.remediations.slice(0, 4).forEach(function (r) {
        recs.push({
          sev: String(r.severity || 'MEDIUM').toUpperCase(),
          title: r.title || 'Turn-0 context tax finding',
          action: r.action || '',
          impact: (r.reclaimableTurn0Tok > 0 ? '-' + fmtTokens(r.reclaimableTurn0Tok) + ' tok' : '') +
            (r.savings30TurnProUsd > 0 ? ' · ' + fmtUSD(r.savings30TurnProUsd) + '/30t' : ''),
        });
      });
    }

    const cid = (p && p.conversationId) || '';
    const ws = (a && a.workspace) || (p && p.cwd) || '';
    const s = (p && p.summary) || {};
    const wl = (p && p.wasteLedger) || {};
    const ci = (p && p.cacheInsights) || {};
    const promptLines = ['/tracer-analyze'];
    if (focusMode === 'doctor') {
      promptLines.push('Focus on my Turn-0 Context Tax Doctor findings and propose concrete fixes I can approve.');
    } else {
      promptLines.push('Analyze my current session spend, cache efficiency, tool usage, skill triggers, subagent tree, and Turn-0 context tax, then give a ranked optimization plan.');
    }
    if (cid) promptLines.push('Conversation ID: ' + cid);
    if (ws) promptLines.push('Workspace: ' + shortPath(ws));
    if (p && p.mode !== 'empty') {
      const warm = s.warmCacheHitRate != null ? Number(s.warmCacheHitRate) : Number(s.overallCacheHitRate || 0);
      promptLines.push('Observed session: ' + fmtUSD(s.actualCostUsd) + ' across ' + (s.generations || 0) + ' turns (' + (s.subagentCount || 0) + ' subagents, ' + warm.toFixed(1) + '% warm cache, peak ' + fmtTokens(s.treePeakContextTokens || s.peakContextTokens) + ' tok).');
      if (topColdCause) {
        const coldTot = Number(ci.coldMissCount != null ? ci.coldMissCount : wl.coldMissCount) || topColdCause.count;
        promptLines.push('Top cold-miss cause: ' + formatCauseLabel(topColdCause.cause) + ' (' + topColdCause.count + '/' + coldTot + ' misses, ' + fmtUSD(wl.coldMissExtraCostUsd || 0) + ' extra).');
      }
      if (topBloatedSkill) {
        promptLines.push('Top bloated skill: ' + topBloatedSkill.skillName + ' (' + (topBloatedSkill.scope || 'local') + ', ' + fmtInt(topBloatedSkill.readCount) + ' reads, ~' + fmtTokens(topBloatedSkill.estimatedTokens) + ' tok, ' + fmtUSD(topBloatedSkill.carryCostUsd || 0) + ' carry).');
      }
      if (topHeavyTool) {
        promptLines.push('Top heavy tool: ' + topHeavyTool.name + ' (' + fmtInt(topHeavyTool.calls) + ' calls, ' + fmtInt(topHeavyTool.errors || 0) + ' err, ' + fmtBytes(topHeavyTool.totalOutputBytes) + ', ' + fmtUSD(topHeavyTool.carryCostUsd || 0) + ' carry).');
      }
    }
    if (a) {
      promptLines.push('Observed Turn-0 tax: ' + fmtInt(a.estimatedTurn0Tokens) + ' tok (Grade ' + (a.grade || '—') + ', ' + (a.remediations || []).length + ' findings, ~' + fmtUSD(a.carry30TurnWarmProUsd) + '/30-turn carry).');
    }

    const mdLines = [
      '### Antigravity Tracer — Analysis & Recommendations',
      '',
    ];
    if (p && p.mode !== 'empty') {
      mdLines.push('- **Session:** `' + (cid ? cid.slice(0, 8) : 'active') + '` · **' + fmtUSD(s.actualCostUsd) + '** (' + (s.generations || 0) + ' turns, ' + (s.subagentCount || 0) + ' subagents)');
      if (topColdCause) {
        mdLines.push('- **Top Cold-Miss Cause:** ' + formatCauseLabel(topColdCause.cause) + ' (' + topColdCause.count + ' misses, ' + fmtUSD(wl.coldMissExtraCostUsd || 0) + ' extra)');
      }
      if (topBloatedSkill) {
        mdLines.push('- **Top Bloated Skill:** `' + topBloatedSkill.skillName + '` (~' + fmtTokens(topBloatedSkill.estimatedTokens) + ' tok, ' + fmtUSD(topBloatedSkill.carryCostUsd || 0) + ' carry)');
      }
      if (topHeavyTool) {
        mdLines.push('- **Top Heavy Tool:** `' + topHeavyTool.name + '` (' + fmtInt(topHeavyTool.calls) + ' calls, ' + fmtBytes(topHeavyTool.totalOutputBytes) + ', ' + fmtUSD(topHeavyTool.carryCostUsd || 0) + ' carry)');
      }
    }
    if (a) {
      mdLines.push('- **Turn-0 Context Tax:** **' + fmtInt(a.estimatedTurn0Tokens) + ' tok** (Grade ' + (a.grade || '—') + ', ~' + fmtUSD(a.carry30TurnWarmProUsd) + ' / 30 turns)');
    }
    mdLines.push('');
    recs.forEach(function (r, idx) {
      mdLines.push((idx + 1) + '. **[' + r.sev + '] ' + r.title + '**' + (r.impact ? ' (' + r.impact + ')' : '') + (r.action ? ' — ' + r.action : ''));
    });

    return {
      recs: recs,
      prompt: promptLines.join('\n'),
      markdown: mdLines.join('\n'),
    };
  }

  async function openAdvisorModal(focusMode) {
    const modal = document.getElementById('advisor-modal');
    if (!modal) return;
    const strip = document.getElementById('advisor-summary-strip');
    const list = document.getElementById('advisor-recs-list');
    const promptEl = document.getElementById('advisor-prompt-text');
    const fb = document.getElementById('advisor-feedback');

    modal.hidden = false;
    if (fb) fb.textContent = '';
    if (list) list.innerHTML = '<div class="muted-sm">Loading fresh local telemetry &amp; Turn-0 audit…</div>';

    const tasks = [];
    if (!state.audit) {
      const qs = buildAuditQuery(true);
      tasks.push(
        apiFetch('/api/audit' + (qs ? '?' + qs : ''), { cache: 'no-store' })
          .then(function (r) { return r.ok ? r.json() : null; })
          .then(function (d) { if (d) state.audit = d; })
          .catch(function () {})
      );
    }
    if (!state.rootPulse) {
      tasks.push(fetchLivePulse());
    }
    if (tasks.length > 0) {
      await Promise.all(tasks);
    }

    const bundle = buildAdvisorBundle(focusMode);
    const p = state.rootPulse;
    const a = state.audit;
    const s = (p && p.summary) || {};
    const chips = [];
    if (p && p.mode !== 'empty') {
      chips.push('Session: ' + fmtUSD(s.actualCostUsd) + ' (' + (s.generations || 0) + ' turns)');
      const warm = s.warmCacheHitRate != null ? Number(s.warmCacheHitRate) : Number(s.overallCacheHitRate || 0);
      chips.push('Warm Cache: ' + warm.toFixed(1) + '%');
    }
    if (a) {
      chips.push('Turn-0 Tax: ' + fmtInt(a.estimatedTurn0Tokens) + ' tok (Grade ' + (a.grade || '—') + ')');
      chips.push('Findings: ' + (a.remediations || []).length);
    }
    if (strip) {
      strip.innerHTML = chips.map(function (c) { return '<span>' + esc(c) + '</span>'; }).join('');
    }
    if (list) {
      list.innerHTML = bundle.recs.length === 0
        ? '<div class="signal-item"><div class="signal-item-main"><span class="signal-sev-dot is-ok"></span><span>No major efficiency issues detected. Session cache and Turn-0 overhead look healthy.</span></div></div>'
        : bundle.recs.slice(0, 8).map(function (r) {
            const dotCls = r.sev === 'HIGH' ? 'is-crit' : 'is-warn';
            return (
              '<div class="signal-item">' +
                '<div class="signal-item-main">' +
                  '<span class="signal-sev-dot ' + dotCls + '"></span>' +
                  '<span><strong>[' + esc(r.sev) + '] ' + esc(r.title) + '</strong>' +
                  (r.action ? '<br><span class="muted-sm">' + esc(r.action) + '</span>' : '') +
                  '</span>' +
                '</div>' +
                (r.impact ? '<span class="sub-meta-pill mono">' + esc(r.impact) + '</span>' : '') +
              '</div>'
            );
          }).join('');
    }
    if (promptEl) {
      promptEl.value = bundle.prompt;
      promptEl.dataset.markdown = bundle.markdown;
    }
  }

  function closeAdvisorModal() {
    const modal = document.getElementById('advisor-modal');
    if (modal) modal.hidden = true;
  }

  // ==================== COMPACT SIDEBAR HUD (/hud) ====================
  function renderCompactHud() {
    const p = state.rootPulse;
    const hudOpen = document.getElementById('hud-open-full');
    if (hudOpen) {
      hudOpen.href = state.demo ? '/?demo=true' : '/';
    }
    if (!p || p.mode === 'empty') {
      document.getElementById('hud-clearance-pill').textContent = 'EMPTY';
      document.getElementById('hud-session-title').textContent = 'Waiting for local session';
      document.getElementById('hud-cliff-value').textContent = '0';
      document.getElementById('hud-cliff-pct').textContent = '0%';
      document.getElementById('hud-cliff-bar').style.width = '0%';
      document.getElementById('hud-cost').textContent = '$0.00';
      document.getElementById('hud-cache').textContent = '—';
      document.getElementById('hud-turns').textContent = '0';
      document.getElementById('hud-reconcile-line').textContent = 'Parent $0.00 + 0 subs $0.00';
      return;
    }

    const s = p.summary || {};
    const clearance = p.mode === 'demo' ? { code: 'DEMO', cls: '' } : computeClearance(s);
    const pill = document.getElementById('hud-clearance-pill');
    pill.textContent = clearance.code;
    pill.className = 'clearance-pill is-sm ' + clearance.cls;

    document.getElementById('hud-model').textContent = p.activeModel || 'auto';
    document.getElementById('hud-session-title').textContent = p.title || 'Local Session';

    const latest = Number(s.latestContextTokens) || 0;
    const pct = Math.min(100, (latest / CLIFF_TOKENS) * 100);
    document.getElementById('hud-cliff-value').textContent = fmtTokens(latest);
    document.getElementById('hud-cliff-pct').textContent = Math.round((latest / CLIFF_TOKENS) * 100) + '%';
    const bar = document.getElementById('hud-cliff-bar');
    bar.style.width = pct.toFixed(1) + '%';
    bar.className = 'signal-track-fill ' + (latest >= CRIT_TOKENS ? 'is-crit' : latest >= WARN_TOKENS ? 'is-warn' : '');

    const treePeak = Number(s.treePeakContextTokens || s.peakContextTokens) || 0;
    document.getElementById('hud-cliff-meta').textContent = 'Tree peak ' + fmtTokens(treePeak) + ' · ' + (s.compactionCount || 0) + ' compact';

    document.getElementById('hud-cost').textContent = fmtUSD(s.actualCostUsd);
    const warm = s.warmCacheHitRate != null ? s.warmCacheHitRate : s.overallCacheHitRate;
    document.getElementById('hud-cache').textContent = warm != null ? Math.round(Number(warm)) + '%' : '—';
    document.getElementById('hud-turns').textContent = String(s.generations || 0);
    document.getElementById('hud-reconcile-line').textContent =
      'Parent ' + fmtUSD(s.parentCostUsd) + ' + ' + (s.subagentCount || 0) + ' subs ' + fmtUSD(s.subagentCostUsd);

    const sigBox = document.getElementById('hud-signal-box');
    const sigTxt = document.getElementById('hud-signal-text');
    const alerts = (p.hud && p.hud.activeAlerts) || [];
    if (alerts.length > 0) {
      sigBox.className = 'hud-signal ' + (alerts[0].severity === 'critical' ? 'is-crit' : 'is-warn');
      sigTxt.textContent = alerts[0].message;
    } else if ((s.toolErrorCount || 0) > 0) {
      sigBox.className = 'hud-signal is-warn';
      sigTxt.textContent = s.toolErrorCount + ' tool/shell error(s) detected in session tree.';
    } else if ((p.wasteLedger && p.wasteLedger.duplicateReadCount) > 0) {
      sigBox.className = 'hud-signal is-warn';
      sigTxt.textContent = p.wasteLedger.duplicateReadCount + ' duplicate file-range read(s) (~' + fmtTokens(p.wasteLedger.duplicateReadTokens) + ' tok).';
    } else {
      sigBox.className = 'hud-signal';
      sigTxt.textContent = 'Cache warm (' + fmtPct(warm) + ') · Local zero-egress tracking active.';
    }
  }

  // ==================== ROUTING & CONTROLS ====================
  function syncAutoFollowButton() {
    const btn = document.getElementById('autofollow-btn');
    if (!btn) return;
    btn.classList.toggle('is-active', state.autoFollow);
    btn.setAttribute('aria-pressed', state.autoFollow ? 'true' : 'false');
  }

  function syncDemoButton() {
    const btn = document.getElementById('demo-mode-btn');
    if (!btn) return;
    btn.classList.toggle('is-active', state.demo);
    btn.setAttribute('aria-pressed', state.demo ? 'true' : 'false');
  }

  function navigateTo(route, pushHistory) {
    if (state.compact) return;
    state.route = route;
    document.getElementById('view-live').hidden = route !== 'live';
    document.getElementById('view-history').hidden = route !== 'history';
    document.getElementById('view-diagnostics').hidden = route !== 'diagnostics';
    document.getElementById('view-hud').hidden = true;

    document.getElementById('signal-band-live').hidden = route !== 'live';
    document.getElementById('signal-band-history').hidden = route !== 'history';
    document.getElementById('signal-band-diagnostics').hidden = route !== 'diagnostics';

    document.querySelectorAll('.nav-tab').forEach(function (a) {
      const isAct = a.getAttribute('data-route') === route;
      a.classList.toggle('is-active', isAct);
      if (isAct) a.setAttribute('aria-current', 'page');
      else a.removeAttribute('aria-current');
    });

    if (pushHistory && window.history && typeof window.history.pushState === 'function') {
      const targetPath = route === 'history' ? '/history' : route === 'diagnostics' ? '/diagnostics' : '/';
      const q = new URLSearchParams();
      if (state.demo) q.set('demo', 'true');
      if (route === 'live' && state.conversationId) q.set('conversationId', state.conversationId);
      const nextUrl = targetPath + (q.toString() ? '?' + q.toString() : '');
      window.history.pushState({ route: route }, '', nextUrl);
    }

    if (route === 'diagnostics') {
      disconnectStream();
      updateFreshnessClock();
      fetchDiagnostics();
    } else if (route === 'history') {
      updateFreshnessClock();
      fetchOverall();
      connectStream();
    } else {
      updateFreshnessClock();
      fetchLivePulse();
      connectStream();
    }
  }

  function bindEvents() {
    document.querySelectorAll('[data-route]').forEach(function (a) {
      a.addEventListener('click', function (e) {
        if (e.metaKey || e.ctrlKey || e.shiftKey) return;
        e.preventDefault();
        navigateTo(a.getAttribute('data-route'), true);
      });
    });

    window.addEventListener('popstate', function () {
      if (!state.compact) navigateTo(resolveRouteFromPath(window.location.pathname), false);
    });

    const sel = document.getElementById('session-select');
    if (sel) {
      sel.addEventListener('change', function () {
        state.conversationId = sel.value || '';
        state.inspectedAgentId = '';
        state.inspectedPulse = null;
        state.autoFollow = !state.conversationId;
        syncAutoFollowButton();
        if (state.route !== 'live') navigateTo('live', true);
        else {
          fetchLivePulse();
          connectStream();
        }
      });
    }

    const afBtn = document.getElementById('autofollow-btn');
    if (afBtn) {
      afBtn.addEventListener('click', function () {
        state.autoFollow = !state.autoFollow;
        if (state.autoFollow) {
          state.conversationId = '';
          state.inspectedAgentId = '';
          state.inspectedPulse = null;
        }
        syncAutoFollowButton();
        fetchLivePulse();
        connectStream();
      });
    }

    const demoBtn = document.getElementById('demo-mode-btn');
    if (demoBtn) {
      demoBtn.addEventListener('click', function () {
        state.demo = !state.demo;
        state.conversationId = '';
        state.inspectedAgentId = '';
        state.inspectedPulse = null;
        syncDemoButton();
        updateFreshnessClock();
        navigateTo(state.route, true);
      });
    }

    const emptyDemoBtn = document.getElementById('empty-open-demo-btn');
    if (emptyDemoBtn) {
      emptyDemoBtn.addEventListener('click', function () {
        state.demo = true;
        syncDemoButton();
        updateFreshnessClock();
        navigateTo('live', true);
      });
    }

    const emptyRetryBtn = document.getElementById('empty-retry-btn');
    if (emptyRetryBtn) {
      emptyRetryBtn.addEventListener('click', function () {
        fetchLivePulse();
        connectStream();
      });
    }

    const backParentBtn = document.getElementById('back-to-parent-btn');
    if (backParentBtn) {
      backParentBtn.addEventListener('click', function () {
        fetchInspectedSubagent('');
      });
    }

    const tipsBtn = document.getElementById('tips-toggle-btn');
    if (tipsBtn) {
      tipsBtn.addEventListener('click', function () {
        state.tipsEnabled = !state.tipsEnabled;
        document.body.classList.toggle('tips-disabled', !state.tipsEnabled);
        tipsBtn.classList.toggle('is-active', state.tipsEnabled);
        tipsBtn.setAttribute('aria-pressed', state.tipsEnabled ? 'true' : 'false');
        if (!state.tipsEnabled) hideTooltip();
      });
    }

    const themeToggle = function () {
      const cur = document.documentElement.getAttribute('data-theme');
      applyTheme(cur === 'dark' ? 'light' : 'dark', true);
    };
    const themeBtn = document.getElementById('theme-toggle-btn');
    if (themeBtn) themeBtn.addEventListener('click', themeToggle);
    const hudThemeBtn = document.getElementById('hud-theme-btn');
    if (hudThemeBtn) hudThemeBtn.addEventListener('click', themeToggle);

    // Export popover
    const exportBtn = document.getElementById('export-btn');
    const exportMenu = document.getElementById('export-menu');
    if (exportBtn && exportMenu) {
      exportBtn.addEventListener('click', function (e) {
        e.stopPropagation();
        const open = !exportMenu.hidden;
        if (open) {
          exportMenu.hidden = true;
          exportBtn.setAttribute('aria-expanded', 'false');
          return;
        }
        const rect = exportBtn.getBoundingClientRect();
        exportMenu.hidden = false;
        exportBtn.setAttribute('aria-expanded', 'true');
        exportMenu.style.top = (rect.bottom + 6) + 'px';
        exportMenu.style.left = Math.max(12, Math.min(window.innerWidth - 252, rect.right - 240)) + 'px';
      });
      document.addEventListener('click', function (e) {
        if (!exportMenu.hidden && !exportMenu.contains(e.target) && e.target !== exportBtn) {
          exportMenu.hidden = true;
          exportBtn.setAttribute('aria-expanded', 'false');
        }
      });
      exportMenu.querySelectorAll('[data-export-format]').forEach(function (item) {
        item.addEventListener('click', function () {
          const fmt = item.getAttribute('data-export-format');
          const q = new URLSearchParams({
            format: fmt,
            scope: state.route === 'history' ? 'account' : 'session',
          });
          if (state.demo) q.set('demo', '1');
          const cid = state.inspectedAgentId || state.conversationId || (state.rootPulse && state.rootPulse.conversationId);
          if (cid && state.route !== 'history') q.set('conversationId', cid);
          window.location.href = '/api/export?' + q.toString();
          exportMenu.hidden = true;
          exportBtn.setAttribute('aria-expanded', 'false');
        });
      });
    }

    const wasteBtn = document.getElementById('waste-expand-btn');
    if (wasteBtn) {
      wasteBtn.addEventListener('click', function () {
        state.showAllWaste = !state.showAllWaste;
        if (state.rootPulse) renderContextManagement(state.rootPulse);
      });
    }

    const consBtn = document.getElementById('top-consumers-expand-btn');
    if (consBtn) {
      consBtn.addEventListener('click', function () {
        state.showAllConsumers = !state.showAllConsumers;
        if (state.rootPulse) renderContextManagement(state.rootPulse);
      });
    }

    const skillsBtn = document.getElementById('skills-expand-btn');
    if (skillsBtn) {
      skillsBtn.addEventListener('click', function () {
        state.showAllSkills = !state.showAllSkills;
        if (state.rootPulse) renderSkillInsights(state.rootPulse);
      });
    }

    const toolsBtn = document.getElementById('tools-expand-btn');
    if (toolsBtn) {
      toolsBtn.addEventListener('click', function () {
        state.showAllTools = !state.showAllTools;
        if (state.rootPulse) renderTools(state.rootPulse);
      });
    }

    // History controls
    document.querySelectorAll('.seg-btn[data-window]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        state.historyWindow = btn.getAttribute('data-window');
        document.querySelectorAll('.seg-btn[data-window]').forEach(function (b) {
          const act = b === btn;
          b.classList.toggle('is-active', act);
          b.setAttribute('aria-pressed', act ? 'true' : 'false');
        });
        fetchOverall();
        connectStream();
      });
    });

    const histSearch = document.getElementById('history-search');
    if (histSearch) {
      histSearch.addEventListener('input', function () {
        state.historySearch = histSearch.value || '';
        if (state.overall) renderHistorySessionsTable(state.overall.allSessions || state.overall.topSessions || []);
      });
    }

    // Pricing save & reset
    const savePricingBtn = document.getElementById('pricing-save-btn');
    if (savePricingBtn) {
      savePricingBtn.addEventListener('click', async function () {
        const fb = document.getElementById('pricing-feedback');
        const tiersPayload = {};
        document.querySelectorAll('.rate-input').forEach(function (inp) {
          const tid = inp.getAttribute('data-tier');
          const field = inp.getAttribute('data-field');
          if (!tiersPayload[tid]) tiersPayload[tid] = Object.assign({}, (state.pricing && state.pricing.tiers && state.pricing.tiers[tid]) || { id: tid });
          tiersPayload[tid][field] = Number(inp.value) || 0;
        });
        try {
          const res = await apiFetch('/api/pricing', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ currency: 'USD', tiers: tiersPayload }),
          });
          if (!res.ok) throw new Error('Save failed');
          state.pricing = await res.json();
          state.pricingDirty = false;
          renderPricingTable();
          renderDiagnosticsSignalBand();
          fetchLivePulse();
          if (state.overall) fetchOverall();
          fb.textContent = 'Rate card saved locally — all session and history USD figures recalculated.';
          fb.className = 'inline-feedback';
          fb.hidden = false;
        } catch (err) {
          fb.textContent = 'Could not save rate card: ' + err.message;
          fb.className = 'inline-feedback is-error';
          fb.hidden = false;
        }
      });
    }

    const resetPricingBtn = document.getElementById('pricing-reset-btn');
    if (resetPricingBtn) {
      resetPricingBtn.addEventListener('click', async function () {
        const fb = document.getElementById('pricing-feedback');
        try {
          const res = await apiFetch('/api/pricing/reset', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: '{}',
          });
          if (!res.ok) throw new Error('Reset failed');
          state.pricing = await res.json();
          state.pricingDirty = false;
          renderPricingTable();
          renderDiagnosticsSignalBand();
          fetchLivePulse();
          if (state.overall) fetchOverall();
          fb.textContent = 'Reset to default reference rates — all USD figures recalculated.';
          fb.className = 'inline-feedback';
          fb.hidden = false;
        } catch (err) {
          fb.textContent = 'Could not reset rate card: ' + err.message;
          fb.className = 'inline-feedback is-error';
          fb.hidden = false;
        }
      });
    }

    const hudOpenBtn = document.getElementById('hud-open-full');
    if (hudOpenBtn) {
      hudOpenBtn.addEventListener('click', async function (e) {
        const inSidecar = window.location.protocol === 'plugin:' || Boolean(window.sidecar);
        if (!inSidecar) return;
        e.preventDefault();
        const labelSpan = hudOpenBtn.querySelector('span');
        const origText = labelSpan ? labelSpan.textContent : 'Open Full Console';
        const targetPath = hudOpenBtn.getAttribute('href') || '/';
        if (labelSpan) labelSpan.textContent = 'Opening…';
        try {
          const res = await apiFetch('/api/open', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ path: targetPath }),
          });
          if (!res.ok) throw new Error('open failed');
          if (labelSpan) labelSpan.textContent = 'Opened in Browser';
        } catch (_) {
          if (labelSpan) labelSpan.textContent = 'Run: tracer open';
        }
        setTimeout(function () {
          if (labelSpan) labelSpan.textContent = origText;
        }, 2000);
      });
    }

    const doctorRefreshBtn = document.getElementById('doctor-refresh-btn');
    if (doctorRefreshBtn) {
      doctorRefreshBtn.addEventListener('click', rescanDoctor);
    }

    const advisorOpenBtn = document.getElementById('advisor-open-btn');
    if (advisorOpenBtn) {
      advisorOpenBtn.addEventListener('click', function () { openAdvisorModal('session'); });
    }
    const doctorAnalyzeBtn = document.getElementById('doctor-analyze-btn');
    if (doctorAnalyzeBtn) {
      doctorAnalyzeBtn.addEventListener('click', function () { openAdvisorModal('doctor'); });
    }
    const hudAnalyzeBtn = document.getElementById('hud-analyze-btn');
    if (hudAnalyzeBtn) {
      hudAnalyzeBtn.addEventListener('click', function () { openAdvisorModal('session'); });
    }
    const advisorCloseBtn = document.getElementById('advisor-close-btn');
    if (advisorCloseBtn) {
      advisorCloseBtn.addEventListener('click', closeAdvisorModal);
    }
    const advisorModal = document.getElementById('advisor-modal');
    if (advisorModal) {
      advisorModal.addEventListener('click', function (e) {
        if (e.target === advisorModal) closeAdvisorModal();
      });
    }
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') closeAdvisorModal();
    });
    const copyPromptBtn = document.getElementById('advisor-copy-prompt-btn');
    if (copyPromptBtn) {
      copyPromptBtn.addEventListener('click', async function () {
        const promptEl = document.getElementById('advisor-prompt-text');
        const fb = document.getElementById('advisor-feedback');
        if (!promptEl) return;
        const ok = await copyTextToClipboard(promptEl.value);
        if (fb) fb.textContent = ok ? 'Copied /tracer-analyze prompt — paste into Antigravity chat to run!' : 'Select and copy the prompt above.';
      });
    }
    const copyMdBtn = document.getElementById('advisor-copy-md-btn');
    if (copyMdBtn) {
      copyMdBtn.addEventListener('click', async function () {
        const promptEl = document.getElementById('advisor-prompt-text');
        const fb = document.getElementById('advisor-feedback');
        if (!promptEl) return;
        const ok = await copyTextToClipboard(promptEl.dataset.markdown || promptEl.value);
        if (fb) fb.textContent = ok ? 'Copied Markdown recommendations report.' : 'Copy failed.';
      });
    }

    const budgetForm = document.getElementById('budget-form');
    if (budgetForm) {
      budgetForm.addEventListener('input', function () { state.budgetDirty = true; });
      budgetForm.addEventListener('submit', async function (e) {
        e.preventDefault();
        const fb = document.getElementById('budget-feedback');
        const largeFileKbRaw = Number(document.getElementById('budget-large-file-kb').value);
        const largeFileWarnKb = Number.isFinite(largeFileKbRaw) && largeFileKbRaw >= 10
          ? Math.min(2000, Math.round(largeFileKbRaw))
          : 40;
        const payload = {
          enabled: document.getElementById('budget-enabled').checked,
          maxSessionUsd: Number(document.getElementById('budget-max-usd').value) || 5.0,
          cliffWarnEnabled: document.getElementById('budget-cliff-enabled').checked,
          cliffWarnTokens: Number(document.getElementById('budget-cliff-tokens').value) || 180000,
          bloatGuardEnabled: document.getElementById('budget-bloat-enabled').checked,
          largeFileWarnKb: largeFileWarnKb,
        };
        try {
          const res = await apiFetch('/api/budget', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload),
          });
          if (!res.ok) throw new Error('Failed');
          state.budget = await res.json();
          state.budgetDirty = false;
          renderBudgetForm();
          renderDiagnosticsSignalBand();
          fb.textContent = 'Saved locally.';
        } catch (_) {
          fb.textContent = 'Save failed.';
        }
      });
    }
  }

  // ==================== BOOT ====================
  initTheme();
  bindEvents();
  syncAutoFollowButton();
  syncDemoButton();

  if (state.compact) {
    document.body.classList.add('is-compact');
    document.getElementById('view-live').hidden = true;
    document.getElementById('view-history').hidden = true;
    document.getElementById('view-diagnostics').hidden = true;
    document.getElementById('view-hud').hidden = false;
    fetchLivePulse();
    connectStream();
  } else {
    navigateTo(state.route, false);
  }

  setInterval(updateFreshnessClock, 1000);
})();
