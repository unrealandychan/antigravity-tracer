// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/analyzer"
	"github.com/unrealandychan/antigravity-tracer/internal/compare"
	"github.com/unrealandychan/antigravity-tracer/internal/doctor"
	"github.com/unrealandychan/antigravity-tracer/internal/exporter"
	"github.com/unrealandychan/antigravity-tracer/internal/guard"
	"github.com/unrealandychan/antigravity-tracer/internal/insights"
	"github.com/unrealandychan/antigravity-tracer/internal/lifecycle"
	"github.com/unrealandychan/antigravity-tracer/internal/mcp"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
	"github.com/unrealandychan/antigravity-tracer/internal/server"
)

type cliArgs struct {
	command          string
	subAction        string
	conversationID   string
	baseline         string
	window           string
	cwd              string
	branch           string
	host             string
	port             int
	markdown         bool
	demo             bool
	account          bool
	overall          bool
	global           bool
	full             bool
	hud              bool
	exportFormat     string
	exportScope      string
	outputPath       string
	jsonOut          bool
	intervalSec      float64
	maxUSD            *float64
	cliffWarnTokens   *int64
	cliffWarnEnabled  *bool
	bloatGuardEnabled *bool
	largeFileWarnKB   *int
	askEvery          *bool
	tierID           string
	rateInput        *float64
	rateCache        *float64
	rateOutput       *float64
	rateLongInput    *float64
	rateLongCache    *float64
	rateLongOutput   *float64
	currency         string
	fromFile         string
	reset            bool
	parseErr         error
	help             bool
	version          bool
}

func isStdoutTTY() bool {
	st, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (st.Mode() & os.ModeCharDevice) != 0
}

func isStdinTTY() bool {
	st, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (st.Mode() & os.ModeCharDevice) != 0
}

var useColor = isStdoutTTY() && os.Getenv("NO_COLOR") == ""

func ansi(code, s string) string {
	if !useColor {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func cBold(s string) string    { return ansi("1", s) }
func cDim(s string) string     { return ansi("2", s) }
func cCyan(s string) string    { return ansi("36", s) }
func cEmerald(s string) string { return ansi("32", s) }
func cAmber(s string) string   { return ansi("33", s) }
func cRose(s string) string    { return ansi("31", s) }

func fmtCompactTokens(n int64) string {
	v := float64(n)
	if v >= 1_000_000 {
		return fmt.Sprintf("%.2fM", v/1_000_000.0)
	}
	if v >= 1_000 {
		return fmt.Sprintf("%.1fK", v/1_000.0)
	}
	return strconv.FormatInt(n, 10)
}

func fmtUSD(v float64) string {
	if v >= 10 {
		return fmt.Sprintf("$%.2f", v)
	}
	if v >= 1 {
		return fmt.Sprintf("$%.3f", v)
	}
	return fmt.Sprintf("$%.4f", v)
}

func renderBar(pct float64, width int, state string) string {
	if width <= 0 {
		width = 10
	}
	clamped := math.Max(0, math.Min(100, pct))
	filled := int(math.Round((clamped / 100.0) * float64(width)))
	raw := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
	switch state {
	case "critical":
		return cRose(raw)
	case "warning":
		return cAmber(raw)
	default:
		return cCyan(raw)
	}
}

func parseArgs(argv []string) cliArgs {
	out := cliArgs{
		command:     "status",
		intervalSec: 2.0,
	}
	knownSubcommands := map[string]bool{
		"status":    true,
		"watch":     true,
		"overall":   true,
		"scorecard": true,
		"compare":   true,
		"open":      true,
		"serve":     true,
		"audit":     true,
		"pr":        true,
		"budget":    true,
		"pricing":   true,
		"widget":    true,
		"mcp":       true,
		"hook":      true,
		"export":    true,
		"restart":   true,
		"version":   true,
	}

	startIdx := 0
	if len(argv) > 0 && !strings.HasPrefix(argv[0], "-") && knownSubcommands[argv[0]] {
		out.command = argv[0]
		if out.command == "overall" {
			out.overall = true
		}
		if out.command == "version" {
			out.version = true
		}
		startIdx = 1
	}

	for i := startIdx; i < len(argv); i++ {
		rawArg := argv[i]
		if !strings.HasPrefix(rawArg, "-") {
			if out.subAction == "" && (out.command == "budget" || out.command == "pricing") {
				if rawArg == "status" || rawArg == "set" || rawArg == "reset" {
					out.subAction = rawArg
				}
			}
			continue
		}

		a := rawArg
		inlineVal := ""
		hasInline := false
		if strings.HasPrefix(rawArg, "--") {
			if k, v, ok := strings.Cut(rawArg, "="); ok {
				a = k
				inlineVal = v
				hasInline = true
			}
		}
		nextVal := func() (string, bool) {
			if hasInline {
				return inlineVal, true
			}
			if i+1 < len(argv) {
				i++
				return argv[i], true
			}
			return "", false
		}

		switch a {
		case "-c", "--conversation":
			if v, ok := nextVal(); ok {
				out.conversationID = v
			}
		case "-b", "--baseline":
			if v, ok := nextVal(); ok {
				out.baseline = v
			}
		case "-w", "--window":
			if v, ok := nextVal(); ok {
				out.window = v
			}
		case "--cwd":
			if v, ok := nextVal(); ok {
				out.cwd = v
			}
		case "--branch":
			if v, ok := nextVal(); ok {
				out.branch = v
			}
		case "--host":
			if v, ok := nextVal(); ok {
				out.host = v
			}
		case "-p", "--port":
			if v, ok := nextVal(); ok {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 65535 {
					out.parseErr = fmt.Errorf("invalid --port value %q", v)
				} else {
					out.port = n
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --port")
			}
		case "--markdown":
			out.markdown = true
		case "-d", "--demo":
			out.demo = true
		case "-a", "--account":
			out.account = true
		case "--all", "--overall":
			out.overall = true
		case "-g", "--global":
			out.global = true
		case "--full":
			out.full = true
			if out.command == "status" {
				out.command = "scorecard"
			}
		case "--hud":
			out.hud = true
		case "-f", "--format":
			if v, ok := nextVal(); ok {
				out.exportFormat = v
			}
		case "--scope":
			if v, ok := nextVal(); ok {
				out.exportScope = v
			}
		case "-e", "--export":
			if hasInline {
				out.exportFormat = inlineVal
			} else if i+1 < len(argv) && !strings.HasPrefix(argv[i+1], "-") {
				i++
				out.exportFormat = argv[i]
			} else {
				out.exportFormat = "markdown"
			}
		case "-o", "--out":
			if v, ok := nextVal(); ok {
				out.outputPath = v
			}
		case "-j", "--json":
			out.jsonOut = true
		case "--interval":
			if v, ok := nextVal(); ok {
				if sec, err := strconv.ParseFloat(v, 64); err == nil && sec >= 0.5 {
					out.intervalSec = sec
				}
			}
		case "--max-usd":
			if v, ok := nextVal(); ok {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
					out.parseErr = fmt.Errorf("invalid --max-usd value %q: must be a non-negative number", v)
				} else {
					out.maxUSD = &f
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --max-usd")
			}
		case "--cliff-warn-tokens":
			if v, ok := nextVal(); ok {
				n, err := strconv.ParseInt(v, 10, 64)
				if err != nil || n <= 0 {
					out.parseErr = fmt.Errorf("invalid --cliff-warn-tokens value %q: must be a positive integer", v)
				} else {
					out.cliffWarnTokens = &n
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --cliff-warn-tokens")
			}
		case "--enable-cliff-warn":
			t := true
			out.cliffWarnEnabled = &t
		case "--disable-cliff-warn":
			f := false
			out.cliffWarnEnabled = &f
		case "--enable-bloat-guard":
			t := true
			out.bloatGuardEnabled = &t
		case "--disable-bloat-guard":
			f := false
			out.bloatGuardEnabled = &f
		case "--large-file-kb":
			if v, ok := nextVal(); ok {
				n, err := strconv.Atoi(v)
				if err != nil || n <= 0 {
					out.parseErr = fmt.Errorf("invalid --large-file-kb value %q: must be a positive integer", v)
				} else {
					out.largeFileWarnKB = &n
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --large-file-kb")
			}
		case "--ask-every":
			t := true
			out.askEvery = &t
		case "--tier":
			if v, ok := nextVal(); ok {
				out.tierID = strings.ToLower(strings.TrimSpace(v))
			} else {
				out.parseErr = fmt.Errorf("missing value for --tier")
			}
		case "--input":
			if v, ok := nextVal(); ok {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
					out.parseErr = fmt.Errorf("invalid --input value %q: must be a non-negative number", v)
				} else {
					out.rateInput = &f
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --input")
			}
		case "--cache":
			if v, ok := nextVal(); ok {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
					out.parseErr = fmt.Errorf("invalid --cache value %q: must be a non-negative number", v)
				} else {
					out.rateCache = &f
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --cache")
			}
		case "--output":
			if v, ok := nextVal(); ok {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
					out.parseErr = fmt.Errorf("invalid --output value %q: must be a non-negative number", v)
				} else {
					out.rateOutput = &f
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --output")
			}
		case "--long-input":
			if v, ok := nextVal(); ok {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
					out.parseErr = fmt.Errorf("invalid --long-input value %q: must be a non-negative number", v)
				} else {
					out.rateLongInput = &f
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --long-input")
			}
		case "--long-cache":
			if v, ok := nextVal(); ok {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
					out.parseErr = fmt.Errorf("invalid --long-cache value %q: must be a non-negative number", v)
				} else {
					out.rateLongCache = &f
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --long-cache")
			}
		case "--long-output":
			if v, ok := nextVal(); ok {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
					out.parseErr = fmt.Errorf("invalid --long-output value %q: must be a non-negative number", v)
				} else {
					out.rateLongOutput = &f
				}
			} else {
				out.parseErr = fmt.Errorf("missing value for --long-output")
			}
		case "--currency":
			if v, ok := nextVal(); ok {
				out.currency = strings.ToUpper(strings.TrimSpace(v))
			} else {
				out.parseErr = fmt.Errorf("missing value for --currency")
			}
		case "--from-file":
			if v, ok := nextVal(); ok {
				out.fromFile = v
			} else {
				out.parseErr = fmt.Errorf("missing value for --from-file")
			}
		case "--reset":
			out.reset = true
		case "-v", "--version":
			out.version = true
		case "-h", "--help":
			out.help = true
		default:
			out.parseErr = fmt.Errorf("unknown flag %q (run 'tracer --help' for usage)", a)
		}
	}
	return out
}

func printHelp() {
	fmt.Printf(`%s v%s — 100%% Local-Only Live Telemetry HUD & Token Cost Tracer

Usage:
  tracer [status] [options]        Print compact 2-line local HUD summary (default)
  tracer watch [options]           Live terminal status ticker for CLI / tmux panes
  tracer overall [options]         Print compact local multi-session history HUD (or --full)
  tracer open [--hud]              Start/reuse localhost Tracer server (127.0.0.1) and open URL
  tracer serve [--port N]          Run localhost HTTP/SSE server in foreground (127.0.0.1 only)
  tracer audit [options]           Audit static Turn-0 context tax across rules, plugins, skills & MCP
  tracer pr [options]              Print Git branch spend attribution and PR summary (--markdown)
  tracer budget [status|set|reset] Manage local session USD cap and >200K cliff warnings
  tracer pricing [status|set|reset] View, update, or reset local model pricing rates (pricing.json)
  tracer widget [options]          Render self-contained inline <agent-embed> cost receipt HTML
  tracer export [options]          Export sanitized local report (markdown | csv | json)
  tracer compare [options]         Compare Session A against its Cohort Median or Session B
  tracer restart                   Restart standalone local server and signal IDE Sidecar
  tracer mcp                       Run stdio JSON-RPC 2.0 MCP server
  tracer hook <EventName>          Lifecycle hook event receiver
  tracer version                   Print version

Options:
  -c, --conversation <id>          Inspect or export a specific conversation UUID
  -b, --baseline <cohort|id>       Comparison baseline for 'tracer compare' (default: cohort)
  --cwd <dir>                      Explicit workspace or repository directory path
  --branch <name>                  Target Git branch name for 'tracer pr'
  --markdown                       Print PR-ready Markdown summary for 'tracer pr'
  -p, --port <N>                   Local port for 'tracer serve' (default: 18970)
  --host <addr>                    Loopback host for 'tracer serve' (default: 127.0.0.1)
  --max-usd <N>                    Set local session USD cap for 'tracer budget'
  --cliff-warn-tokens <N>          Set >200K cliff warning threshold tokens (default: 170000)
  --enable-cliff-warn              Enable PreInvocation ephemeral cliff warning
  --disable-cliff-warn             Disable PreInvocation ephemeral cliff warning
  --enable-bloat-guard             Enable PreToolUse large-file unbounded read guard
  --disable-bloat-guard            Disable PreToolUse large-file unbounded read guard
  --large-file-kb <N>              Set large-file read warning threshold in KB (default: 40)
  --ask-every                      Prompt on every tool call above --max-usd
  --reset                          Reset budget config to passive defaults
  --all, --overall                 Inspect all indexed local sessions
  -w, --window <7d|30d|all>        History window for 'tracer overall' (default: all)
  -g, --global                     Allow fallback across all workspaces
  --full                           Print full session or history scorecard
  -f, --format <md|csv|json>       Export format for 'tracer export' (markdown | csv | json)
  --scope <session|account>        Export scope for 'tracer export'
  -o, --out <file>                 Write exported report or widget HTML to local file path
  --interval <sec>                 Refresh interval in seconds for 'tracer watch'
  -d, --demo                       Use synthetic demo telemetry
  -j, --json                       Emit machine-readable JSON
  -v, --version                    Print version
  -h, --help                       Show this help message
`, cBold("Antigravity Tracer"), meta.ReadDiskVersion())
}

func renderCompactHudStatus(pulse *models.SessionPulse, preferCwd string, allowGlobal bool) string {
	var hud models.HudModel
	if pulse.Hud != nil {
		hud = *pulse.Hud
	} else {
		hud = insights.BuildEngineerHudModel(pulse, "")
	}

	if pulse.Mode == "empty" || (!allowGlobal && preferCwd != "" && !pulse.CwdMatched && pulse.Mode != "demo") {
		base := filepath.Base(preferCwd)
		if base == "" || base == "." {
			base = "current directory"
		}
		return fmt.Sprintf("%s %s · %s",
			cBold("TRACER"),
			cDim("No active Antigravity session matched "+base),
			cDim("Pass --global to inspect latest session across all workspaces"))
	}

	bar := renderBar(hud.ContextFillPct, 10, hud.ContextState)
	ctxValue := fmt.Sprintf("%s/200K (%.0f%%)", fmtCompactTokens(hud.ActiveContextTokens), hud.ContextFillPct)

	var cacheLabel string
	if hud.WarmCacheHitPct == nil {
		cacheLabel = cDim("Cache: Warmup (Turn 1)")
	} else if hud.CacheState == "healthy" {
		cacheLabel = cEmerald(fmt.Sprintf("Cache: %.1f%%", *hud.WarmCacheHitPct))
	} else if hud.CacheState == "warning" {
		cacheLabel = cAmber(fmt.Sprintf("Cache: %.1f%%", *hud.WarmCacheHitPct))
	} else {
		cacheLabel = cRose(fmt.Sprintf("Cache: %.1f%%", *hud.WarmCacheHitPct))
	}

	spendPrefix := ""
	estSuffix := ""
	if hud.IsEstimatedModelRate {
		spendPrefix = "~"
		estSuffix = " (est auto)"
	}
	spendStr := fmt.Sprintf("Spend: %s%s%s", spendPrefix, fmtUSD(hud.SessionCostUSD), estSuffix)
	savedStr := cEmerald(fmt.Sprintf("Saved: %s", fmtUSD(hud.CacheSavingsUSD)))

	line1 := fmt.Sprintf("%s [%s] %s · %s · %s · %s",
		cBold("TRACER"), bar, ctxValue, cacheLabel, cBold(spendStr), savedStr)

	title := pulse.Title
	if title == "" && pulse.ConversationID != nil {
		title = *pulse.ConversationID
	}
	if title == "" {
		title = "Session"
	}
	if len(title) > 46 {
		title = title[:46]
	}

	subPart := ""
	if hud.SubagentCount > 0 {
		subPart = fmt.Sprintf(" · Sub(%d): %s", hud.SubagentCount, fmtUSD(hud.SubagentCostUSD))
	}
	modelLabel := pulse.ActiveModel
	if modelLabel == "" {
		modelLabel = "auto"
	}
	line2 := cDim(fmt.Sprintf("  %s · %s · %d gens · Grade %s (%d)%s",
		title, modelLabel, pulse.Summary.Generations, pulse.Governance.Grade, pulse.Governance.Score, subPart))

	extra := []string{line1, line2}
	for _, a := range hud.ActiveAlerts {
		if a.Severity == "critical" {
			extra = append(extra, cRose("  ! "+a.Message))
		} else {
			extra = append(extra, cAmber("  ! "+a.Message))
		}
	}
	return strings.Join(extra, "\n")
}

func renderCompareCLI(cmp compare.Report) string {
	a := cmp.SessionA
	b := cmp.Target
	d := cmp.Deltas
	v := cmp.Verdict
	refLabel := "Flash"
	if d.ReferenceTier == "pro" || d.ReferenceTier == "gemini-pro" {
		refLabel = "Pro"
	}

	badge := cCyan(v.BadgeText)
	if v.Status == "more_efficient" {
		badge = cEmerald(v.BadgeText)
	} else if v.Status == "less_efficient" {
		badge = cAmber(v.BadgeText)
	}

	warmA := a.OverallCacheHitPct
	if a.WarmCacheHitPct != nil {
		warmA = *a.WarmCacheHitPct
	}
	warmB := b.OverallCacheHitPct
	if b.WarmCacheHitPct != nil {
		warmB = *b.WarmCacheHitPct
	}

	baselineDesc := fmt.Sprintf("%s (%d peers)", b.Title, cmp.CohortPeerCount)
	if cmp.BaselineKind == "session" {
		baselineDesc = fmt.Sprintf("%s (%s)", b.Title, b.ConversationID)
	}

	lines := []string{
		fmt.Sprintf("%s  [%s]", cBold("Antigravity Tracer — Fair Session Comparison"), badge),
		fmt.Sprintf("Session A : %s (%s · %d gens · %d sub)", cBold(a.Title), a.ActiveModel, a.Generations, a.SubagentCount),
		fmt.Sprintf("Baseline  : %s  [Bucket: %s]", baselineDesc, a.BucketLabel),
		strings.Repeat("─", 78),
		fmt.Sprintf("  %-30s  %-14s  %-14s  %s", "Normalized Metric", "Session A", "Baseline", "Delta"),
		fmt.Sprintf("  %-30s  %-14s  %-14s  %+.1f%%",
			"Iso-Model $/Turn (@ "+refLabel+")", fmtUSD(d.IsoRefCostPerTurnA), fmtUSD(d.IsoRefCostPerTurnB), d.IsoCostPerTurnDiffPct),
		fmt.Sprintf("  %-30s  %-14s  %-14s  %+.1f%%",
			"Actual $/Turn", fmtUSD(a.CostPerTurnUSD), fmtUSD(b.CostPerTurnUSD), d.ActualCostPerTurnDiffPct),
		fmt.Sprintf("  %-30s  %-14s  %-14s  %+.1f%%",
			"Spend / User Prompt", fmtUSD(a.CostPerUserTurnUSD), fmtUSD(b.CostPerUserTurnUSD), d.CostPerUserTurnDiffPct),
		fmt.Sprintf("  %-30s  %-14s  %-14s  %+.1f pts",
			"Warm Cache Hit % (Turn 2+)", fmt.Sprintf("%.1f%%", warmA), fmt.Sprintf("%.1f%%", warmB), d.WarmCacheHitDiffPts),
		fmt.Sprintf("  %-30s  %-14s  %-14s  %+.1f pts",
			"Avoidable Waste %", fmt.Sprintf("%.1f%%", a.AvoidableWastePct), fmt.Sprintf("%.1f%%", b.AvoidableWastePct), d.AvoidableWasteDiffPts),
		fmt.Sprintf("  %-30s  %-14s  %-14s  %+.1f pts",
			">200K Cliff Exposure %", fmt.Sprintf("%.1f%%", a.CliffExposurePct), fmt.Sprintf("%.1f%%", b.CliffExposurePct), d.CliffExposureDiffPts),
		fmt.Sprintf("  %-30s  %-14s  %-14s  %+.1f%%",
			"Context Growth Slope", fmtCompactTokens(a.ContextSlopeTokensPerTurn)+"/t", fmtCompactTokens(b.ContextSlopeTokensPerTurn)+"/t", d.ContextSlopeDiffPct),
		strings.Repeat("─", 78),
		fmt.Sprintf("%s %s", cBold("Verdict:"), v.Headline),
		cDim("  " + v.Detail),
	}
	return strings.Join(lines, "\n")
}

func renderFullScorecard(pulse *models.SessionPulse) string {
	s := pulse.Summary
	gov := pulse.Governance
	wl := pulse.WasteLedger
	cid := "n/a"
	if pulse.ConversationID != nil {
		cid = *pulse.ConversationID
	}
	warmStr := "Warmup (Turn 1)"
	if s.WarmCacheHitRate != nil {
		warmStr = fmt.Sprintf("%.1f%%", *s.WarmCacheHitRate)
	}

	lines := []string{
		fmt.Sprintf("%s  [GRADE %s · %d/100]", cBold("Antigravity Tracer — Session Scorecard"), gov.Grade, gov.Score),
		fmt.Sprintf("Session: %s (%s)", cBold(pulse.Title), cid),
		fmt.Sprintf("Model  : %s (%s) · Generations: %d (Parent %d + Subagent %d)", pulse.ActiveModel, s.PricingConfidence, s.Generations, s.ParentGenerations, s.SubagentGenerations),
		strings.Repeat("─", 72),
		fmt.Sprintf("Actual Spend      : %s  (Parent %s · Subagents %s)", cBold(fmtUSD(s.ActualCostUSD)), fmtUSD(s.ParentCostUSD), fmtUSD(s.SubagentCostUSD)),
		fmt.Sprintf("Prefix Cache Saved: %s  (%.1f%% saved vs. %s uncached list)", cEmerald(fmtUSD(s.CacheSavingsUSD)), s.CacheSavingsPct, fmtUSD(s.ListBaselineCostUSD)),
		fmt.Sprintf("Iso-Model Counter.: %s @ Flash · %s @ Pro", fmtUSD(s.IsoFlashCostUSD), fmtUSD(s.IsoProCostUSD)),
		fmt.Sprintf("Warm Cache Hit    : %s  (Overall: %.1f%%)", warmStr, s.OverallCacheHitRate),
		fmt.Sprintf("Context Window    : %s active · %s peak · %d compactions", fmtCompactTokens(pulse.ParentSummary.LatestContextTokens), fmtCompactTokens(pulse.ParentSummary.PeakContextTokens), s.CompactionCount),
		fmt.Sprintf("Avoidable Waste   : %s  (Cold misses: %d · Duplicate reads: %d)", fmtUSD(wl.TotalWasteUSD), wl.ColdMissCount, wl.DuplicateReadCount),
		strings.Repeat("─", 72),
		cBold("Top Recommendations:"),
	}
	limit := minInt(4, len(gov.Recommendations))
	for _, r := range gov.Recommendations[:limit] {
		sav := ""
		if r.EstimatedSavingsUSD > 0 {
			sav = fmt.Sprintf(" (~%s)", fmtUSD(r.EstimatedSavingsUSD))
		}
		lines = append(lines,
			fmt.Sprintf("  [%s] %s%s", r.Priority, cBold(r.Title), sav),
			cDim("      "+r.CorporateAction),
		)
	}
	return strings.Join(lines, "\n")
}

func renderCompactOverallStatus(finops models.AccountFinops) string {
	aw := finops.ActiveWindow
	winLabel := "ALL"
	if finops.ScopeWindow == "7d" {
		winLabel = "7D"
	} else if finops.ScopeWindow == "30d" {
		winLabel = "30D"
	}
	warmPct := aw.OverallCacheHitRate
	if finops.WarmCacheHitPct != nil {
		warmPct = *finops.WarmCacheHitPct
	}
	cacheCol := cEmerald(fmt.Sprintf("Warm Cache: %.1f%%", warmPct))
	if warmPct < 60 {
		cacheCol = cRose(fmt.Sprintf("Warm Cache: %.1f%%", warmPct))
	} else if warmPct < 80 {
		cacheCol = cAmber(fmt.Sprintf("Warm Cache: %.1f%%", warmPct))
	}

	subShare := 0.0
	if aw.ActualCostUSD > 0 {
		subShare = (aw.SubagentCostUSD / aw.ActualCostUSD) * 100.0
	}
	line1 := fmt.Sprintf("%s [%s] %d roots (+%d sub) · %s · %s · %s",
		cBold("TRACER OVERALL"),
		cCyan(winLabel),
		aw.SessionCount,
		aw.SubagentCount,
		cacheCol,
		cBold("Spend: "+fmtUSD(aw.ActualCostUSD)),
		cEmerald("Saved: "+fmtUSD(aw.CacheSavingsUSD)),
	)
	line2 := cDim(fmt.Sprintf("  Today: %s · 7d avg: %s/day · %d gens · Sub share: %.0f%% · Grade %s (%d)",
		fmtUSD(finops.Windows.Today.ActualCostUSD),
		fmtUSD(finops.DailyBurnAvg7dUSD),
		aw.Generations,
		subShare,
		finops.Governance.Grade,
		finops.Governance.Score,
	))
	return line1 + "\n" + line2
}

func renderAccountSummary(finops models.AccountFinops) string {
	w := finops.Windows
	warmPct := w.AllIndexed.OverallCacheHitRate
	if finops.WarmCacheHitPct != nil {
		warmPct = *finops.WarmCacheHitPct
	}
	lines := []string{
		fmt.Sprintf("%s  [GRADE %s · %d/100 · Scope: %s]",
			cBold("Antigravity Tracer — Local History Summary"),
			finops.Governance.Grade,
			finops.Governance.Score,
			strings.ToUpper(finops.ScopeWindow)),
		fmt.Sprintf("Indexed Local     : %d root sessions + %d subagent sessions · Warm Cache: %.1f%% · 7d Avg Burn: %s/day",
			finops.RootSessionCount, finops.SubagentSessionCount, warmPct, fmtUSD(finops.DailyBurnAvg7dUSD)),
		strings.Repeat("─", 76),
		fmt.Sprintf("Today (Local)     : %d sessions · %s spend · %s saved · %.1f%% cache",
			w.Today.SessionCount, cBold(fmtUSD(w.Today.ActualCostUSD)), cEmerald(fmtUSD(w.Today.CacheSavingsUSD)), w.Today.OverallCacheHitRate),
		fmt.Sprintf("Last 7 Days       : %d sessions · %s spend · %s saved · %.1f%% cache",
			w.Last7Days.SessionCount, cBold(fmtUSD(w.Last7Days.ActualCostUSD)), cEmerald(fmtUSD(w.Last7Days.CacheSavingsUSD)), w.Last7Days.OverallCacheHitRate),
		fmt.Sprintf("Last 30 Days      : %d sessions · %s spend · %s saved · %.1f%% cache",
			w.Last30Days.SessionCount, cBold(fmtUSD(w.Last30Days.ActualCostUSD)), cEmerald(fmtUSD(w.Last30Days.CacheSavingsUSD)), w.Last30Days.OverallCacheHitRate),
		fmt.Sprintf("All Indexed Roots : %d sessions · %s spend · %s saved · %.1f%% cache",
			w.AllIndexed.SessionCount, cBold(fmtUSD(w.AllIndexed.ActualCostUSD)), cEmerald(fmtUSD(w.AllIndexed.CacheSavingsUSD)), w.AllIndexed.OverallCacheHitRate),
	}
	if len(finops.ModelTiers) > 0 {
		lines = append(lines, strings.Repeat("─", 76), cBold("Model Tier Breakdown:"))
		for _, mt := range finops.ModelTiers {
			lines = append(lines, fmt.Sprintf("  • %-22s  %s (%.1f%%) · %d gens · %s tokens",
				mt.TierID, fmtUSD(mt.ActualCostUSD), mt.SharePct, mt.Generations, fmtCompactTokens(mt.TotalPromptTokens)))
		}
	}
	if len(finops.Workspaces) > 0 {
		lines = append(lines, strings.Repeat("─", 76), cBold("Top Workspaces:"))
		for _, ws := range finops.Workspaces[:minInt(5, len(finops.Workspaces))] {
			lines = append(lines, fmt.Sprintf("  • %-36s  %d sess · %s · %.1f%% cache",
				ws.Workspace, ws.SessionCount, fmtUSD(ws.ActualCostUSD), ws.OverallCacheHitRate))
		}
	}
	if len(finops.TopSessions) > 0 {
		lines = append(lines, strings.Repeat("─", 76), cBold("Top-Spend Sessions:"))
		for _, s := range finops.TopSessions[:minInt(6, len(finops.TopSessions))] {
			lines = append(lines, fmt.Sprintf("  • %s (%s) — %s · %d gens · Waste %s · Grade %s",
				s.Title, s.ConversationID[:minInt(8, len(s.ConversationID))], fmtUSD(s.ActualCostUSD), s.Generations, fmtUSD(s.WasteUSD), s.Grade))
		}
	}
	return strings.Join(lines, "\n")
}

func renderContextTaxAuditCLI(audit models.ContextTaxAudit) string {
	lines := []string{
		fmt.Sprintf("%s  [GRADE %s · %d/100]", cBold("Antigravity Tracer — Turn-0 Context Tax Doctor"), audit.Grade, audit.HealthScore),
		fmt.Sprintf("Workspace         : %s", audit.Workspace),
		strings.Repeat("─", 76),
		fmt.Sprintf("Est. Turn-0 Tax   : %s tokens (%.1f%% of 200K context guide)", cBold(fmtCompactTokens(audit.EstimatedTurn0Tokens)), audit.CliffHeadroomConsumedPct),
		fmt.Sprintf("Always-On Rules   : %s / %s budget (%d files)", fmtCompactTokens(audit.AlwaysOnRulesTokens), fmtCompactTokens(audit.RulesBudgetTokens), len(audit.Rules)),
		fmt.Sprintf("Skills Catalog    : %s tokens (%d skills · %d bloated)", fmtCompactTokens(audit.SkillCatalogTokens), len(audit.Skills), audit.BloatedSkillCount),
		fmt.Sprintf("MCP Schemas       : %s tokens (%d servers)", fmtCompactTokens(audit.MCPSchemaTokens), len(audit.MCPServers)),
		fmt.Sprintf("30-Turn Frontier  : %s warm · %s cold", fmtUSD(audit.Carry30TurnWarmProUSD), fmtUSD(audit.Carry30TurnColdProUSD)),
	}
	if len(audit.Remediations) > 0 {
		lines = append(lines, strings.Repeat("─", 76), cBold("Prioritized Remediations:"))
		for _, rem := range audit.Remediations[:minInt(6, len(audit.Remediations))] {
			tokTag := "(on-demand)"
			if rem.ReclaimableTurn0Tok > 0 {
				tokTag = fmt.Sprintf("(-%s Turn-0 tok)", fmtCompactTokens(rem.ReclaimableTurn0Tok))
			}
			lines = append(lines,
				fmt.Sprintf("  [%s] %s %s", strings.ToUpper(rem.Severity), cBold(rem.Title), tokTag),
				cDim("      "+rem.Action),
			)
		}
	}
	return strings.Join(lines, "\n")
}

func renderBranchFinopsCLI(rep models.BranchFinops) string {
	as := rep.ActiveSlice
	warm := as.OverallCacheHitRate
	if as.WarmCacheHitPct != nil {
		warm = *as.WarmCacheHitPct
	}
	lines := []string{
		fmt.Sprintf("%s  [Branch: %s]", cBold("Antigravity Tracer — Git Branch Spend Attribution"), cCyan(as.Branch)),
		fmt.Sprintf("Sessions          : %d roots (+%d subagents) · %d generations · %d commits", as.SessionCount, as.SubagentCount, as.Generations, as.CommitCount),
		fmt.Sprintf("Spend & Cache     : %s actual · %s saved · %.1f%% warm cache · %s/commit",
			cBold(fmtUSD(as.ActualCostUSD)), cEmerald(fmtUSD(as.CacheSavingsUSD)), warm, fmtUSD(as.CostPerCommitUSD)),
	}
	return strings.Join(lines, "\n")
}

func renderBudgetCLI(cfg models.BudgetConfig, wm *models.SessionWatermark) string {
	status := "passive (disabled)"
	if cfg.Enabled && cfg.MaxSessionUSD > 0 {
		status = fmt.Sprintf("ACTIVE · cap %s", fmtUSD(cfg.MaxSessionUSD))
	}
	cliff := "disabled"
	if cfg.CliffWarnEnabled {
		cliff = fmt.Sprintf("ACTIVE · warn at %s tokens", fmtCompactTokens(cfg.CliffWarnTokens))
	}
	largeKB := cfg.LargeFileWarnKB
	if largeKB <= 0 {
		largeKB = guard.DefaultLargeFileWarnKB
	}
	bloat := fmt.Sprintf("disabled (threshold %d KB)", largeKB)
	if cfg.BloatGuardEnabled {
		bloat = fmt.Sprintf("ACTIVE · warn >%d KB unbounded reads", largeKB)
	}
	lines := []string{
		cBold("Antigravity Tracer — Local Budget Guardrail"),
		fmt.Sprintf("Session USD Cap   : %s", status),
		fmt.Sprintf("200K Cliff Warn   : %s", cliff),
		fmt.Sprintf("Bloat Guard       : %s", bloat),
		fmt.Sprintf("Ask Every Tool    : %v", cfg.AskEveryExceededTool),
	}
	if wm != nil {
		lines = append(lines,
			strings.Repeat("─", 60),
			fmt.Sprintf("Active Session    : %s · %s total · %s context", wm.ConversationID, fmtUSD(wm.TotalCostUSD), fmtCompactTokens(wm.LatestContextTokens)),
		)
	}
	return strings.Join(lines, "\n")
}

func renderPricingCLI(cfg pricing.Config, cfgPath string) string {
	mode := "default (Gemini 4.0-era reference rates)"
	if cfg.HasOverrides {
		mode = fmt.Sprintf("custom overrides (%s)", cfgPath)
	}
	lines := []string{
		fmt.Sprintf("%s  [%s]", cBold("Antigravity Tracer — Local Pricing Rate Card"), cfg.Currency),
		fmt.Sprintf("Source            : %s", mode),
		strings.Repeat("─", 88),
		fmt.Sprintf("%-18s %-34s %7s %7s %7s  %s", "TIER ID", "LABEL", "IN/1M", "CCH/1M", "OUT/1M", ">200K"),
		strings.Repeat("─", 88),
	}
	for _, id := range pricing.OrderedTierIDs() {
		t, ok := cfg.Tiers[id]
		if !ok {
			continue
		}
		longStr := "flat"
		if pricing.TierHasLongContextSurcharge(t) {
			longStr = fmt.Sprintf("$%.2f/$%.2f/$%.2f", t.LongInputPer1M, t.LongCacheReadPer1M, t.LongOutputPer1M)
		}
		label := t.Label
		if r := []rune(label); len(r) > 34 {
			label = string(r[:33]) + "…"
		}
		lines = append(lines, fmt.Sprintf("%-18s %-34s $%6.2f $%6.3f $%6.2f  %s",
			id, label, t.InputPer1M, t.CacheReadPer1M, t.OutputPer1M, longStr))
	}
	lines = append(lines,
		strings.Repeat("─", 88),
		cDim("Update: tracer pricing set --tier <id> --input <N> --cache <N> --output <N>  |  Reset: tracer pricing reset"),
	)
	return strings.Join(lines, "\n")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func runWatchLoop(args cliArgs, dataDir string) int {
	isTTY := isStdoutTTY()
	interval := time.Duration(args.intervalSec * float64(time.Second))
	cwd, _ := os.Getwd()
	preferCwd := cwd
	if args.global {
		preferCwd = ""
	}
	allowGlobal := args.global || args.conversationID != "" || args.demo

	tick := func() {
		var firstLine string
		if args.overall || args.account {
			finops := analyzer.GetAccountFinops(analyzer.AccountOptions{
				Demo:              args.demo,
				DataDir:           dataDir,
				Window:            args.window,
				AllowDemoFallback: args.demo,
			})
			firstLine = strings.SplitN(renderCompactOverallStatus(finops), "\n", 2)[0]
		} else {
			pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
				ConversationID:       args.conversationID,
				Demo:                 args.demo,
				DataDir:              dataDir,
				PreferCwd:            preferCwd,
				IncludeLiveProcesses: false,
				AllowDemoFallback:    args.demo,
			})
			rendered := renderCompactHudStatus(&pulse, preferCwd, allowGlobal)
			firstLine = strings.SplitN(rendered, "\n", 2)[0]
		}
		stamp := time.Now().Format("15:04:05")
		if isTTY {
			fmt.Fprintf(os.Stdout, "\r\x1b[2K%s %s", cDim("["+stamp+"]"), firstLine)
		} else {
			fmt.Printf("[%s] %s\n", stamp, firstLine)
		}
	}

	tick()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-sigCh:
			if isTTY {
				fmt.Fprintln(os.Stdout)
			}
			return 0
		case <-ticker.C:
			tick()
		}
	}
}

func main() {
	rawArgv := os.Args[1:]
	if len(rawArgv) > 0 && rawArgv[0] == "hook" {
		var stdinReader io.Reader = strings.NewReader("")
		if !isStdinTTY() {
			stdinReader = os.Stdin
		}
		os.Exit(guard.RunHookCLI(rawArgv[1:], stdinReader, os.Stdout, nil))
	}
	if len(rawArgv) > 0 && rawArgv[0] == "mcp" {
		if err := mcp.RunStdioServer(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		return
	}

	args := parseArgs(rawArgv)
	if args.help {
		printHelp()
		return
	}
	if args.version {
		fmt.Println(meta.ReadDiskVersion())
		return
	}
	if args.parseErr != nil {
		fmt.Fprintln(os.Stderr, args.parseErr.Error())
		os.Exit(1)
	}

	if args.command == "serve" {
		if err := server.Run(server.Options{Host: args.host, Port: args.port}); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		return
	}

	dataDir := meta.ResolveDataDir(false)
	pluginRoot := meta.ResolvePluginRoot()

	if args.command == "restart" {
		stopped := lifecycle.StopStandaloneDaemon(dataDir, 0)
		sidecarManifest := filepath.Join(pluginRoot, "sidecars", "tracer", "sidecar.json")
		now := time.Now()
		_ = os.Chtimes(sidecarManifest, now, now)
		started, err := lifecycle.EnsureDashboardRunning(lifecycle.EnsureOptions{
			DataDir:    dataDir,
			PluginRoot: pluginRoot,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		res := map[string]any{
			"stopped": stopped,
			"started": started,
			"hudUrl":  started.URL + "/hud",
		}
		if args.jsonOut {
			printJSON(res)
		} else {
			fmt.Printf("Antigravity Tracer restarted -> %s (HUD: %s)\n", started.URL, started.URL+"/hud")
		}
		return
	}

	if args.command == "open" {
		started, err := lifecycle.EnsureDashboardRunning(lifecycle.EnsureOptions{
			DataDir:    dataDir,
			PluginRoot: pluginRoot,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		targetURL := started.URL
		if args.hud {
			targetURL = started.URL + "/hud"
		}
		if args.demo {
			targetURL += "?demo=true"
		}
		if os.Getenv("TRACER_NO_BROWSER") != "1" {
			lifecycle.OpenBrowserURL(targetURL)
		}
		if args.jsonOut {
			printJSON(map[string]any{
				"url":     started.URL,
				"hudUrl":  started.URL + "/hud",
				"openUrl": targetURL,
				"port":    started.Port,
				"reused":  started.Reused,
				"version": started.Version,
			})
		} else {
			fmt.Printf("Antigravity Tracer -> %s (compact HUD: %s)\n", started.URL, started.URL+"/hud")
		}
		return
	}

	if args.command == "watch" {
		os.Exit(runWatchLoop(args, dataDir))
	}

	if args.command == "export" || args.exportFormat != "" {
		format := strings.ToLower(strings.TrimSpace(args.exportFormat))
		if format == "" {
			format = "markdown"
		}
		scope := strings.ToLower(strings.TrimSpace(args.exportScope))
		if scope == "" {
			if args.conversationID != "" {
				scope = "session"
			} else {
				scope = "account"
			}
		}
		bOpts := exporter.BatchOptions{
			Scope:          scope,
			ConversationID: args.conversationID,
			Demo:           args.demo,
			DataDir:        dataDir,
			Window:         args.window,
		}
		var out string
		switch format {
		case "csv":
			out = exporter.ExportCSV(bOpts)
		case "json":
			out = exporter.ExportJSON(bOpts)
		default:
			out = exporter.ExportMarkdown(bOpts)
		}
		if args.outputPath != "" {
			resolved, err := filepath.Abs(args.outputPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, err.Error())
				os.Exit(1)
			}
			if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
				fmt.Fprintln(os.Stderr, err.Error())
				os.Exit(1)
			}
			if err := os.WriteFile(resolved, []byte(out), 0o600); err != nil {
				fmt.Fprintln(os.Stderr, err.Error())
				os.Exit(1)
			}
			if args.jsonOut {
				printJSON(map[string]any{"savedTo": resolved, "format": format, "scope": scope, "bytes": len(out)})
			} else {
				fmt.Printf("Saved sanitized %s export (%d bytes) -> %s\n", format, len(out), resolved)
			}
		} else {
			fmt.Print(out)
		}
		return
	}

	if args.command == "audit" {
		targetCwd := args.cwd
		if targetCwd == "" {
			targetCwd, _ = os.Getwd()
		}
		audit := doctor.AuditContextTax(doctor.AuditOptions{
			Cwd:     targetCwd,
			DataDir: dataDir,
		})
		if args.jsonOut {
			printJSON(audit)
		} else {
			fmt.Println(renderContextTaxAuditCLI(audit))
		}
		return
	}

	if args.command == "pr" {
		targetCwd := args.cwd
		if targetCwd == "" {
			targetCwd, _ = os.Getwd()
		}
		rep := analyzer.GetBranchFinops(analyzer.BranchOptions{
			Branch:           args.branch,
			Cwd:              targetCwd,
			DataDir:          dataDir,
			Global:           args.global,
			Demo:             args.demo,
			IncludeGitRevCnt: true,
		})
		if args.jsonOut {
			printJSON(rep)
		} else if args.markdown {
			fmt.Println(rep.PRMarkdownSummary)
		} else {
			fmt.Println(renderBranchFinopsCLI(rep))
		}
		return
	}

	if args.command == "budget" {
		action := args.subAction
		if action == "" {
			if args.reset {
				action = "reset"
			} else if args.maxUSD != nil || args.cliffWarnTokens != nil || args.cliffWarnEnabled != nil || args.askEvery != nil || args.bloatGuardEnabled != nil || args.largeFileWarnKB != nil {
				action = "set"
			} else {
				action = "status"
			}
		}
		var cfg models.BudgetConfig
		var err error
		switch action {
		case "reset":
			cfg, err = guard.SaveBudgetConfig(dataDir, guard.SaveBudgetPayload{Reset: true})
		case "set":
			cfg, err = guard.SaveBudgetConfig(dataDir, guard.SaveBudgetPayload{
				MaxSessionUSD:        args.maxUSD,
				CliffWarnTokens:      args.cliffWarnTokens,
				CliffWarnEnabled:     args.cliffWarnEnabled,
				AskEveryExceededTool: args.askEvery,
				BloatGuardEnabled:    args.bloatGuardEnabled,
				LargeFileWarnKB:      args.largeFileWarnKB,
			})
		default:
			cfg = guard.LoadBudgetConfig(dataDir)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		var activeWM *models.SessionWatermark
		if wm, ok := guard.ReadActiveOrWatermark(dataDir, args.conversationID); ok {
			activeWM = &wm
		}
		if args.jsonOut {
			printJSON(map[string]any{"config": cfg, "activeSession": activeWM})
		} else {
			fmt.Println(renderBudgetCLI(cfg, activeWM))
		}
		return
	}

	if args.command == "pricing" {
		hasRateFlag := args.rateInput != nil || args.rateCache != nil || args.rateOutput != nil ||
			args.rateLongInput != nil || args.rateLongCache != nil || args.rateLongOutput != nil ||
			args.currency != "" || args.fromFile != ""
		action := args.subAction
		if action == "" {
			if args.reset {
				action = "reset"
			} else if hasRateFlag {
				action = "set"
			} else {
				action = "status"
			}
		}
		var cfg pricing.Config
		var err error
		switch action {
		case "reset":
			cfg, err = pricing.SaveConfig(dataDir, pricing.SavePayload{Reset: true})
		case "set":
			if args.fromFile != "" {
				raw, rerr := os.ReadFile(args.fromFile)
				if rerr != nil {
					fmt.Fprintf(os.Stderr, "failed to read --from-file %q: %v\n", args.fromFile, rerr)
					os.Exit(1)
				}
				var payload pricing.SavePayload
				if uerr := json.Unmarshal(raw, &payload); uerr != nil {
					fmt.Fprintf(os.Stderr, "invalid pricing JSON in %q: %v\n", args.fromFile, uerr)
					os.Exit(1)
				}
				cfg, err = pricing.SaveConfig(dataDir, payload)
			} else {
				payload := pricing.SavePayload{
					Currency: args.currency,
					Tiers:    map[string]map[string]*float64{},
				}
				if args.tierID != "" {
					validTiers := pricing.DefaultTiers()
					tierKey := args.tierID
					if tierKey == "balanced-medium" {
						tierKey = "gemini-4-hydrogen"
					}
					if _, ok := validTiers[tierKey]; !ok {
						fmt.Fprintf(os.Stderr, "unknown --tier %q (valid: %s)\n", args.tierID, strings.Join(pricing.OrderedTierIDs(), ", "))
						os.Exit(1)
					}
					ov := map[string]*float64{}
					if args.rateInput != nil {
						ov["inputPer1M"] = args.rateInput
					}
					if args.rateCache != nil {
						ov["cacheReadPer1M"] = args.rateCache
					}
					if args.rateOutput != nil {
						ov["outputPer1M"] = args.rateOutput
					}
					if args.rateLongInput != nil {
						ov["longInputPer1M"] = args.rateLongInput
					}
					if args.rateLongCache != nil {
						ov["longCacheReadPer1M"] = args.rateLongCache
					}
					if args.rateLongOutput != nil {
						ov["longOutputPer1M"] = args.rateLongOutput
					}
					if len(ov) == 0 && args.currency == "" {
						fmt.Fprintln(os.Stderr, "provide at least one rate flag (--input, --cache, --output, --long-input, --long-cache, --long-output) or --currency")
						os.Exit(1)
					}
					payload.Tiers[tierKey] = ov
				} else if args.currency == "" {
					fmt.Fprintln(os.Stderr, "pricing set requires --tier <tierId> (or --from-file <path.json> or --currency <code>)")
					os.Exit(1)
				}
				cfg, err = pricing.SaveConfig(dataDir, payload)
			}
		default:
			cfg = pricing.LoadConfig(dataDir)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		if args.jsonOut {
			printJSON(map[string]any{
				"configPath": filepath.Join(dataDir, "pricing.json"),
				"config":     cfg,
			})
		} else {
			fmt.Println(renderPricingCLI(cfg, filepath.Join(dataDir, "pricing.json")))
		}
		return
	}

	if args.command == "widget" {
		preferCwd := args.cwd
		if preferCwd == "" && !args.global && args.conversationID == "" {
			preferCwd, _ = os.Getwd()
		}
		pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
			ConversationID:       args.conversationID,
			Demo:                 args.demo,
			DataDir:              dataDir,
			PreferCwd:            preferCwd,
			IncludeLiveProcesses: false,
			AllowDemoFallback:    args.demo,
		})
		pCfg := pricing.LoadConfig(dataDir)
		wm := insights.BuildWidgetModel(&pulse, &pCfg)
		if args.jsonOut {
			printJSON(wm)
			return
		}
		htmlDoc := insights.RenderWidgetHTML(wm)
		if args.outputPath != "" {
			resolved, err := filepath.Abs(args.outputPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, err.Error())
				os.Exit(1)
			}
			if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
				fmt.Fprintln(os.Stderr, err.Error())
				os.Exit(1)
			}
			if err := os.WriteFile(resolved, []byte(htmlDoc), 0o600); err != nil {
				fmt.Fprintln(os.Stderr, err.Error())
				os.Exit(1)
			}
			fmt.Printf("Saved inline widget HTML -> %s\n", resolved)
		} else {
			fmt.Print(htmlDoc)
		}
		return
	}

	if args.command == "compare" {
		preferCwd := args.cwd
		if preferCwd == "" && !args.global && args.conversationID == "" {
			preferCwd, _ = os.Getwd()
		}
		cmp := compare.CompareSessions(compare.Options{
			SessionAID: args.conversationID,
			Baseline:   args.baseline,
			Demo:       args.demo,
			DataDir:    dataDir,
			PreferCwd:  preferCwd,
		})
		if args.jsonOut {
			printJSON(cmp)
		} else {
			fmt.Println(renderCompareCLI(cmp))
		}
		return
	}

	if args.overall || args.account {
		finops := analyzer.GetAccountFinops(analyzer.AccountOptions{
			Demo:              args.demo,
			DataDir:           dataDir,
			Window:            args.window,
			AllowDemoFallback: args.demo,
		})
		if args.jsonOut {
			printJSON(finops)
		} else if args.full || args.account {
			fmt.Println(renderAccountSummary(finops))
		} else {
			fmt.Println(renderCompactOverallStatus(finops))
		}
		return
	}

	cwd := args.cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	preferCwd := cwd
	if args.global || args.conversationID != "" {
		preferCwd = ""
	}
	allowGlobal := args.global || args.conversationID != "" || args.demo
	pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
		ConversationID:       args.conversationID,
		Demo:                 args.demo,
		DataDir:              dataDir,
		PreferCwd:            preferCwd,
		IncludeLiveProcesses: false,
		AllowDemoFallback:    args.demo,
	})
	if args.jsonOut {
		printJSON(pulse)
	} else if args.command == "scorecard" || args.full {
		fmt.Println(renderFullScorecard(&pulse))
	} else {
		fmt.Println(renderCompactHudStatus(&pulse, preferCwd, allowGlobal))
	}
}
