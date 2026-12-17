// SPDX-License-Identifier: Apache-2.0

package insights

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/unrealandychan/antigravity-tracer/internal/models"
)

var (
	dollarAmountRe      = regexp.MustCompile(`\$([0-9][0-9,]*(?:\.[0-9]+)?)`)
	savingsClaimRe      = regexp.MustCompile(`(?i)(?:save|saves|saving|savings(?:\s+of)?|reclaim|reclaims|reduce\s+spend\s+by|optimization\s+potential(?:\s+of|:)?|total\s+savings(?:\s+of|:)?|combined\s+savings(?:\s+of|:)?|potential\s+savings(?:\s+of|:)?)[^$\n]{0,40}\$([0-9][0-9,]*(?:\.[0-9]+)?)`)
	trailingTotalSaveRe = regexp.MustCompile(`(?i)\$([0-9][0-9,]*(?:\.[0-9]+)?)\s+(?:in\s+)?(?:total|combined|overall|aggregate|additional|optimization|potential)\s+(?:savings|optimization|potential)`)
	configFileTokenRe   = regexp.MustCompile(`(?i)(?:[A-Za-z0-9_./*-]+\.(?:ya?ml|toml|json))`)
	cliLongFlagRe       = regexp.MustCompile(`--[a-z0-9][a-z0-9-]*`)
	slashCommandProseRe = regexp.MustCompile(`(?:^|[\s` + "`" + `(])(/[-a-z0-9_:]{2,36})\b`)
	routingMentionRe    = regexp.MustCompile(`(?i)\b(?:flash-lite|flash_lite|gemini[-\s.]*[0-9.]*[-\s.]*flash|model:\s*flash|to\s+flash|use\s+flash|pin[^.\n]{0,30}flash|route[^.\n]{0,30}flash|tier[^.\n]{0,30}flash|downgrade\s+model)\b`)
	qualityGuardrailRe  = regexp.MustCompile(`(?i)\b(?:architect(?:ure|ural)?|security|debug(?:ging)?|multi-file|complex\s+reasoning|frontier|keep[^.\n]{0,40}pro|retain[^.\n]{0,40}pro|reserve[^.\n]{0,40}pro|preserve[^.\n]{0,40}pro|quality\s+boundary|quality\s+guardrail|code-writing|code-mutating|write/edit)\b`)
	verificationCheckRe = regexp.MustCompile(`(?i)(?:warmcachehitpct|warm\s+cache\s+hit|cache\s+hit\s+rate|duplicatereadcount|duplicate\s+read|activecontexttokens|active\s+context|peakcontexttokens|surchargelongcontextgenerations|coldmisscount|cold\s+miss|carrycostusd|carry\s+cost|errorratepct|truncatedcount|estimatedturn0tokens|tracer\s+(?:status|overall|compare|scorecard|watch|audit|pr|budget|widget|export)|get_session_pulse|compare_sessions|get_account_finops|audit_context_tax|get_branch_finops|next[- ]session)`)
	realizedCacheSaveRe = regexp.MustCompile(`(?i)(?:prefix[- ]cache\s+savings|cache\s+savings)[^$\n]{0,40}\$([0-9][0-9,]*(?:\.[0-9]+)?)|\$([0-9][0-9,]*(?:\.[0-9]+)?)\s+saved\s+via[^.\n]{0,30}prefix\s+cach`)
)

var allowedConfigBasenames = map[string]bool{
	"plugins.json":           true,
	"plugin.json":            true,
	"config.json":            true,
	"mcp_config.json":        true,
	"hooks.json":             true,
	"sidecar.json":           true,
	"budgets.json":           true,
	"pricing.json":           true,
	"session_events.json":    true,
	"generation_ledger.json": true,
	"skill_tool_usage.json":  true,
	"transcript-index.json":  true,
	"rollup-index.json":      true,
}

var allowedCLIFlags = map[string]bool{
	"--conversation":       true,
	"--baseline":           true,
	"--global":             true,
	"--all":                true,
	"--overall":            true,
	"--window":             true,
	"--full":               true,
	"--account":            true,
	"--export":             true,
	"--out":                true,
	"--format":             true,
	"--scope":              true,
	"--demo":               true,
	"--json":               true,
	"--hud":                true,
	"--interval":           true,
	"--version":            true,
	"--help":               true,
	"--reporter":           true,
	"--cwd":                true,
	"--branch":             true,
	"--markdown":           true,
	"--max-usd":            true,
	"--cliff-warn-tokens":  true,
	"--enable-cliff-warn":  true,
	"--disable-cliff-warn": true,
	"--enable-bloat-guard": true,
	"--disable-bloat-guard": true,
	"--large-file-kb":      true,
	"--tier":               true,
	"--input":              true,
	"--cache":              true,
	"--output":             true,
	"--long-input":         true,
	"--long-cache":         true,
	"--long-output":        true,
	"--currency":           true,
	"--from-file":          true,
	"--ask-every":          true,
	"--reset":              true,
	"--port":               true,
	"--host":               true,
}

var allowedSlashCommands = map[string]bool{
	"/compact":          true,
	"/goal":             true,
	"/schedule":         true,
	"/browser":          true,
	"/plan":             true,
	"/grill-me":         true,
	"/teamwork-preview": true,
	"/learn":            true,
	"/boost":            true,
	"/automation":       true,
	"/plugin":           true,
	"/tracer":           true,
	"/tracer-analyze":   true,
	"/tracer-pricing":   true,
	"/hud":              true,
}

func IsAllowedCLIFlag(flag string) bool {
	return allowedCLIFlags[strings.ToLower(strings.TrimSpace(flag))]
}

func IsAllowedSlashCommand(cmd string) bool {
	return allowedSlashCommands[strings.ToLower(strings.TrimSpace(cmd))]
}

func IsAllowedConfigBasename(name string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false
	}
	return allowedConfigBasenames[strings.ToLower(filepath.Base(trimmed))]
}

func isDollarMetricKey(key string) bool {
	low := strings.ToLower(key)
	return strings.Contains(low, "usd") ||
		strings.Contains(low, "cost") ||
		strings.Contains(low, "spend") ||
		strings.Contains(low, "saving") ||
		strings.Contains(low, "waste") ||
		strings.Contains(low, "potential")
}

func collectGroundedDollarValues(gov models.GovernanceReport) []float64 {
	vals := []float64{0.0, gov.TotalOptimizationPotentialUSD}
	extractFromText := func(s string) {
		for _, m := range dollarAmountRe.FindAllStringSubmatch(s, -1) {
			clean := strings.ReplaceAll(m[1], ",", "")
			if v, err := strconv.ParseFloat(clean, 64); err == nil {
				vals = append(vals, v)
			}
		}
	}
	extractFromText(gov.ExecutiveHeadline)
	for _, r := range gov.Recommendations {
		vals = append(vals, r.EstimatedSavingsUSD)
		extractFromText(r.Finding)
		if r.Evidence != nil {
			vals = append(vals, r.Evidence.WaterfallSavingsUSD)
			for k, v := range r.Evidence.ObservedMetrics {
				if isDollarMetricKey(k) {
					vals = append(vals, v)
				}
			}
		}
	}
	return vals
}

func parseDollarMatches(prose string, re *regexp.Regexp) []struct {
	raw      string
	val      float64
	decimals int
} {
	var out []struct {
		raw      string
		val      float64
		decimals int
	}
	for _, m := range re.FindAllStringSubmatch(prose, -1) {
		if len(m) < 2 {
			continue
		}
		numStr := strings.ReplaceAll(m[1], ",", "")
		v, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			continue
		}
		dec := 0
		if dot := strings.IndexByte(numStr, '.'); dot >= 0 {
			dec = len(numStr) - dot - 1
		}
		out = append(out, struct {
			raw      string
			val      float64
			decimals int
		}{raw: "$" + m[1], val: v, decimals: dec})
	}
	return out
}

func ValidateRecommendationNarrative(prose string, gov models.GovernanceReport) models.RubricVerdict {
	trimmed := strings.TrimSpace(prose)
	grounded := collectGroundedDollarValues(gov)

	hasActionable := false
	for _, r := range gov.Recommendations {
		if r.Kind != "baseline" && r.ID != "gov-healthy-baseline" {
			hasActionable = true
			break
		}
	}

	provPassed := trimmed != ""
	provViolation := ""
	if !provPassed {
		provViolation = "narrative prose is empty"
	} else {
		for _, dm := range parseDollarMatches(trimmed, dollarAmountRe) {
			tol := 0.010001
			if dm.decimals >= 4 {
				tol = 0.000501
			}
			matched := false
			for _, g := range grounded {
				if math.Abs(dm.val-g) <= tol {
					matched = true
					break
				}
			}
			if !matched {
				provPassed = false
				provViolation = fmt.Sprintf("ungrounded dollar figure %s does not match any emitted recommendation or observed USD metric", dm.raw)
				break
			}
		}
	}

	nonOverlapPassed := trimmed != ""
	nonOverlapViolation := ""
	if !nonOverlapPassed {
		nonOverlapViolation = "narrative prose is empty"
	} else {
		maxAllowed := gov.TotalOptimizationPotentialUSD + 0.001
		var realizedVals []float64
		for _, rm := range realizedCacheSaveRe.FindAllStringSubmatch(trimmed, -1) {
			for idx := 1; idx < len(rm); idx++ {
				if rm[idx] == "" {
					continue
				}
				if rv, err := strconv.ParseFloat(strings.ReplaceAll(rm[idx], ",", ""), 64); err == nil {
					realizedVals = append(realizedVals, rv)
				}
			}
		}
		claims := append(parseDollarMatches(trimmed, savingsClaimRe), parseDollarMatches(trimmed, trailingTotalSaveRe)...)
		for _, cl := range claims {
			isRealizedCache := false
			for _, rv := range realizedVals {
				if math.Abs(cl.val-rv) <= 0.000501 {
					isRealizedCache = true
					break
				}
			}
			if isRealizedCache {
				continue
			}
			if cl.val > maxAllowed {
				nonOverlapPassed = false
				nonOverlapViolation = fmt.Sprintf("claimed savings %s exceeds non-overlapping waterfall total $%.4f", cl.raw, gov.TotalOptimizationPotentialUSD)
				break
			}
		}
	}

	surfacePassed := trimmed != ""
	surfaceViolation := ""
	lowerProse := strings.ToLower(trimmed)
	if !surfacePassed {
		surfaceViolation = "narrative prose is empty"
	} else if strings.Contains(lowerProse, ".antigravity/") || strings.Contains(lowerProse, ".antigravity\\") {
		surfacePassed = false
		surfaceViolation = "invented .antigravity/ directory path is outside real Antigravity control surfaces"
	} else {
		for _, cfgTok := range configFileTokenRe.FindAllString(trimmed, -1) {
			base := strings.ToLower(filepath.Base(cfgTok))
			if !allowedConfigBasenames[base] {
				surfacePassed = false
				surfaceViolation = fmt.Sprintf("invented config file %q is not a real Antigravity or Tracer configuration surface", cfgTok)
				break
			}
		}
		if surfacePassed {
			for _, fl := range cliLongFlagRe.FindAllString(lowerProse, -1) {
				if !allowedCLIFlags[fl] {
					surfacePassed = false
					surfaceViolation = fmt.Sprintf("invented CLI flag %q is not supported by Antigravity or Tracer", fl)
					break
				}
			}
		}
		if surfacePassed {
			for _, sm := range slashCommandProseRe.FindAllStringSubmatch(lowerProse, -1) {
				cmd := sm[1]
				if strings.HasPrefix(cmd, "/home") || strings.HasPrefix(cmd, "/usr") || strings.HasPrefix(cmd, "/tmp") || strings.HasPrefix(cmd, "/var") || strings.HasPrefix(cmd, "/etc") || strings.HasPrefix(cmd, "/api") {
					continue
				}
				if !allowedSlashCommands[cmd] && !strings.HasPrefix(cmd, "/egm") {
					surfacePassed = false
					surfaceViolation = fmt.Sprintf("invented slash command %q is not a valid Antigravity control surface", cmd)
					break
				}
			}
		}
		if surfacePassed && hasActionable {
			hasValidSurface := false
			realTokens := []string{
				"/compact", "/tracer", "/tracer-analyze", "/tracer-pricing",
				".agents/plugins.json", "plugins.json", "config.json", "mcp_config.json",
				"hooks.json", "budgets.json", "sidecar.json", ".agents/agents/",
				"customization://", "sidecar://dashboard",
				"skill.md", "references/", "agents.md",
				"startline", "endline", "read_file", "invoke_subagent", "pricing modal", "rate card",
			}
			for _, rt := range realTokens {
				if strings.Contains(lowerProse, rt) {
					hasValidSurface = true
					break
				}
			}
			if !hasValidSurface {
				surfacePassed = false
				surfaceViolation = "actionable narrative did not cite any real Antigravity control surface"
			}
		}
	}

	qualityPassed := trimmed != ""
	qualityViolation := ""
	if !qualityPassed {
		qualityViolation = "narrative prose is empty"
	} else if routingMentionRe.MatchString(trimmed) {
		if !qualityGuardrailRe.MatchString(trimmed) {
			qualityPassed = false
			qualityViolation = "narrative recommends Flash/tier routing without stating a task-quality boundary preserving Pro/frontier models for complex work"
		}
	}

	verifyPassed := trimmed != ""
	verifyViolation := ""
	if !verifyPassed {
		verifyViolation = "narrative prose is empty"
	} else if hasActionable {
		if !verificationCheckRe.MatchString(trimmed) {
			verifyPassed = false
			verifyViolation = "actionable narrative omits a concrete observable Tracer metric or CLI/MCP verification check"
		}
	}

	dims := []models.RubricDimensionResult{
		{Dimension: "numeric_provenance", Passed: provPassed, Violation: provViolation},
		{Dimension: "waterfall_non_overlap", Passed: nonOverlapPassed, Violation: nonOverlapViolation},
		{Dimension: "control_surface_allowlist", Passed: surfacePassed, Violation: surfaceViolation},
		{Dimension: "task_quality_boundary", Passed: qualityPassed, Violation: qualityViolation},
		{Dimension: "observable_verification", Passed: verifyPassed, Violation: verifyViolation},
	}

	score := 0
	for _, d := range dims {
		if d.Passed {
			score++
		}
	}

	return models.RubricVerdict{
		Passed:     score == len(dims),
		Score:      score,
		MaxScore:   len(dims),
		Dimensions: dims,
	}
}
