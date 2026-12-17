// SPDX-License-Identifier: Apache-2.0

package insights

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

var AllowedControlSurfacesAllowlist = []string{
	"/compact",
	"/tracer",
	"/tracer-analyze",
	"/tracer-pricing",
	".agents/plugins.json",
	".agents/agents/*.md",
	"SKILL.md",
	"references/*.md",
	"AGENTS.md",
	"budgets.json",
	"hooks.json",
	"sidecar.json",
	"config.json",
	"customization://<plugin>",
	"sidecar://dashboard",
	"read_file StartLine/EndLine",
	"Rate Card",
}

const minActionableSavingsUSD = 0.0001

type residualTurn struct {
	tierID       string
	pricingConf  string
	isLong       bool
	hasSurcharge bool
	isReadOnly   bool
	isColdMiss   bool
	resIn        float64
	resCache     float64
	out          float64
	rateIn       float64
	rateCache    float64
	rateOut      float64
}

type residualSubagent struct {
	node        models.SubagentNode
	tierID      string
	pricingConf string
	ownCost     float64
	resCost     float64
	resFlashPot float64
}

func resolveSummaryPricingConfidence(in GovernanceInput) string {
	if in.Summary.PricingConfidence != "" {
		return in.Summary.PricingConfidence
	}
	if len(in.Turns) == 0 {
		return "exact"
	}
	estCnt := 0
	for _, t := range in.Turns {
		if t.PricingConfidence == "estimated_auto" || (t.PricingConfidence == "" && pricing.IsEstimatedModelTier(t.ModelName)) {
			estCnt++
		}
	}
	if estCnt > 0 && estCnt == len(in.Turns) {
		return "estimated_auto"
	}
	if estCnt > 0 {
		return "mixed"
	}
	return "exact"
}

func SkillAvoidableSavingsUSD(sk models.SkillUsage) float64 {
	if sk.CarryCostUSD <= 0 || sk.BytesRead <= 0 {
		return 0
	}
	rep := sk.RepeatReads
	if rep == 0 && sk.EntryReads > 1 {
		rep = sk.EntryReads - 1
	}
	entryBytes := sk.EntryBytes
	if entryBytes == 0 && sk.IsBloated && sk.ReferenceReads == 0 {
		entryBytes = sk.BytesRead
	}
	var avoidableBytes int64
	if sk.IsBloated && entryBytes > 5120 {
		avoidableBytes += entryBytes - 5120
	}
	if rep > 0 {
		if entryBytes > 0 {
			avoidableBytes += int64(rep) * entryBytes
		} else {
			rc := sk.ReadCount
			if rc < 1 {
				rc = 1
			}
			avoidableBytes += (sk.BytesRead * int64(rep)) / int64(rc)
		}
	}
	minKeep := int64(0)
	if entryBytes > 0 {
		minKeep = entryBytes
		if minKeep > 5120 {
			minKeep = 5120
		}
	}
	maxAvoidable := sk.BytesRead - minKeep
	if maxAvoidable < 0 {
		maxAvoidable = 0
	}
	if avoidableBytes > maxAvoidable {
		avoidableBytes = maxAvoidable
	}
	if avoidableBytes <= 0 {
		return 0
	}
	return sk.CarryCostUSD * (float64(avoidableBytes) / float64(sk.BytesRead))
}

func pctOfSpend(savings, totalSpend float64) float64 {
	if totalSpend <= 0 || savings <= 0 {
		return 0
	}
	return round1((savings / totalSpend) * 100.0)
}

func runCounterfactualWaterfall(in GovernanceInput, scope string, warmHit float64, hasWarmHit bool) ([]models.Recommendation, float64, float64) {
	tiers := pricing.DefaultTiers()
	if in.PricingConfig != nil && len(in.PricingConfig.Tiers) > 0 {
		tiers = in.PricingConfig.Tiers
	}
	flashTier := pricing.FlashCounterfactualTier(tiers)
	s := in.Summary
	pricingConf := resolveSummaryPricingConfidence(in)

	totalSpend := s.ActualCostUSD
	if totalSpend <= 0 && len(in.Turns) > 0 {
		for _, t := range in.Turns {
			totalSpend += t.ActualCostUSD
		}
		for _, d := range in.SubagentNodes {
			totalSpend += d.OwnCostUSD
		}
		totalSpend = pricing.RoundUSD(totalSpend)
	}
	remainingBudget := pricing.RoundUSD(math.Max(0, totalSpend))

	resTurns := make([]residualTurn, 0, len(in.Turns))
	for _, t := range in.Turns {
		tierID := t.ModelTier
		if tierID == "" {
			tierID = pricing.ClassifyModelTier(t.ModelName)
		}
		tier, ok := tiers[tierID]
		if !ok {
			tier = flashTier
			tierID = "flash"
		}
		tConf := t.PricingConfidence
		if tConf == "" {
			if pricing.IsEstimatedModelTier(t.ModelName) {
				tConf = "estimated_auto"
			} else {
				tConf = "exact"
			}
		}
		isLong := t.IsLongContext || (t.InputTokens+t.CacheReadTokens) > pricing.LongContextThresholdTokens
		hasSurcharge := t.HasLongContextSurcharge || (isLong && (tier.LongInputPer1M > tier.InputPer1M ||
			tier.LongCacheReadPer1M > tier.CacheReadPer1M ||
			tier.LongOutputPer1M > tier.OutputPer1M))

		rIn, rCache, rOut := tier.InputPer1M, tier.CacheReadPer1M, tier.OutputPer1M
		if isLong {
			rIn, rCache, rOut = tier.LongInputPer1M, tier.LongCacheReadPer1M, tier.LongOutputPer1M
		}
		isCold := t.Anomaly != nil && (*t.Anomaly == "model_switch" || *t.Anomaly == "ttl_expiry" || *t.Anomaly == "prefix_mutation")

		resTurns = append(resTurns, residualTurn{
			tierID:       tierID,
			pricingConf:  tConf,
			isLong:       isLong,
			hasSurcharge: hasSurcharge,
			isReadOnly:   t.IsReadOnlyExploration,
			isColdMiss:   isCold,
			resIn:        float64(t.InputTokens),
			resCache:     float64(t.CacheReadTokens),
			out:          float64(t.OutputTokens),
			rateIn:       rIn,
			rateCache:    rCache,
			rateOut:      rOut,
		})
	}

	resSubs := make([]residualSubagent, 0, len(in.SubagentNodes))
	for _, d := range in.SubagentNodes {
		ownCost := d.OwnCostUSD
		if ownCost == 0 && len(d.Children) == 0 && d.ActualCostUSD > 0 {
			ownCost = d.ActualCostUSD
		}
		dConf := d.PricingConfidence
		if dConf == "" {
			if pricing.IsEstimatedModelTier(d.Model) {
				dConf = "estimated_auto"
			} else {
				dConf = "exact"
			}
		}
		tID := pricing.ClassifyModelTier(d.Model)
		ownFlashPot := d.OwnFlashPotentialUSD
		if ownFlashPot == 0 && len(d.Children) == 0 && ownCost > 0 && d.IsoFlashCostUSD > 0 && dConf != "estimated_auto" && !pricing.IsFlashTier(tID) {
			ownFlashPot = math.Max(0, ownCost-d.IsoFlashCostUSD)
		}
		resSubs = append(resSubs, residualSubagent{
			node:        d,
			tierID:      tID,
			pricingConf: dConf,
			ownCost:     ownCost,
			resCost:     ownCost,
			resFlashPot: ownFlashPot,
		})
	}

	recommendations := make([]models.Recommendation, 0, 5)
	summaryResidualRatio := 1.0

	var bloatedNames, repeatedNames []string
	repeatSkillReads := 0
	rawSkillSavings := 0.0
	totalSkillCarryUSD := 0.0
	for _, sk := range in.SkillInsights.Skills {
		totalSkillCarryUSD += sk.CarryCostUSD
		rep := sk.RepeatReads
		if rep == 0 && sk.EntryReads > 1 {
			rep = sk.EntryReads - 1
		}
		if sk.IsBloated {
			bloatedNames = append(bloatedNames, sk.SkillName)
		}
		if rep > 0 {
			repeatSkillReads += rep
			repeatedNames = append(repeatedNames, sk.SkillName)
		}
		rawSkillSavings += SkillAvoidableSavingsUSD(sk)
	}

	stage1ReclaimedUSD := 0.0
	baselineSys := in.SkillInsights.BaselineSystemTokens
	if len(bloatedNames) > 0 || repeatSkillReads > 0 || baselineSys > 22000 {
		skillSavings := pricing.RoundUSD(math.Min(rawSkillSavings, remainingBudget))
		names := strings.Join(bloatedNames, ", ")
		if names == "" {
			names = strings.Join(repeatedNames, ", ")
		}
		var finding string
		if len(bloatedNames) > 0 {
			finding = fmt.Sprintf("Oversized skill entrypoint(s) (%s) injected >12 KB inline, carrying $%.4f in excess prompt tokens.", names, skillSavings)
		} else if repeatSkillReads > 0 {
			finding = fmt.Sprintf("Skill entrypoint(s) (%s) were re-read %d time(s) in the same trajectory.", names, repeatSkillReads)
		} else {
			finding = fmt.Sprintf("Baseline Turn #1 system and customization overhead reached %s tokens before workspace files were inspected.", FormatInt(baselineSys))
		}
		kind := "cost_savings"
		prio := "LOW"
		if len(bloatedNames) > 0 {
			prio = "MEDIUM"
		}
		if skillSavings >= minActionableSavingsUSD {
			remainingBudget = pricing.RoundUSD(math.Max(0, remainingBudget-skillSavings))
			stage1ReclaimedUSD += skillSavings
		} else {
			kind = "reliability"
			skillSavings = 0
		}
		recommendations = append(recommendations, models.Recommendation{
			ID:                  "gov-skills-disclosure",
			Kind:                kind,
			Priority:            prio,
			Category:            "Skills & Rules Architecture",
			Title:               "Enforce Progressive Disclosure across corporate SKILL.md & AGENTS.md bundles",
			Finding:             finding,
			CorporateAction:     "Keep corporate `SKILL.md` entrypoints under 150 lines (<5 KB) and move detailed schemas or examples into `references/*.md` loaded on demand; audit `always_on` rules in `AGENTS.md`.",
			EstimatedSavingsUSD: skillSavings,
			EstimatedSavingsPct: pctOfSpend(skillSavings, totalSpend),
			Evidence: &models.RecommendationEvidence{
				RuleID:              "gov-skills-disclosure",
				Scope:               scope,
				PricingConfidence:   pricingConf,
				WaterfallStage:      1,
				WaterfallSavingsUSD: skillSavings,
				ObservedMetrics: map[string]float64{
					"actualCostUsd":        totalSpend,
					"skillCarryCostUsd":    pricing.RoundUSD(totalSkillCarryUSD),
					"bloatedSkillCount":    float64(len(bloatedNames)),
					"repeatSkillReadCount": float64(repeatSkillReads),
					"baselineSystemTokens": float64(baselineSys),
				},
				AllowedControlSurfaces: []string{"SKILL.md", "references/*.md", "AGENTS.md", ".agents/plugins.json"},
				QualityBoundary:        "Preserve domain rules in on-demand `references/*.md` files so task accuracy stays intact while shrinking Turn #1 prompt carry.",
				VerificationCheck:      "Confirm `IsBloated == false`, `RepeatReads == 0`, and lower `CarryCostUSD` on skill reads via `get_session_pulse` in the next session.",
			},
		})
	}

	truncExcessCarry := in.ToolInsights.TruncatedExcessCarryUSD
	if len(in.ToolCalls) > 0 {
		var fromCalls float64
		for _, tc := range in.ToolCalls {
			if tc.Truncated && tc.OutputBytes > 8192 && tc.CarryCostUSD > 0 {
				fromCalls += tc.CarryCostUSD * (float64(tc.OutputBytes-8192) / float64(tc.OutputBytes))
			}
		}
		if fromCalls > truncExcessCarry {
			truncExcessCarry = fromCalls
		}
	}
	dupReads := in.WasteLedger.DuplicateReadCount
	truncatedCalls := in.ToolInsights.TruncatedCount
	errRate := in.ToolInsights.ErrorRatePct
	rawHygieneSavings := in.WasteLedger.DuplicateReadCostUSD + truncExcessCarry
	hygieneSavings := pricing.RoundUSD(math.Min(rawHygieneSavings, remainingBudget))

	if hygieneSavings >= minActionableSavingsUSD && (dupReads >= 2 || truncatedCalls >= 2) {
		remainingBudget = pricing.RoundUSD(math.Max(0, remainingBudget-hygieneSavings))
		stage1ReclaimedUSD += hygieneSavings
		prio := "MEDIUM"
		if hygieneSavings >= 0.02 {
			prio = "HIGH"
		}
		recommendations = append(recommendations, models.Recommendation{
			ID:                  "gov-tool-mcp-hygiene",
			Kind:                "cost_savings",
			Priority:            prio,
			Category:            "Tool & MCP Payload Hygiene",
			Title:               "Curb duplicate file reads, verbose CLI logs, and oversized MCP tool payloads",
			Finding:             fmt.Sprintf("%d exact duplicate file-range read(s), %d truncated (>46 KB) tool output(s), and %.1f%% tool error rate added $%.4f in avoidable prompt carry.", dupReads, truncatedCalls, errRate, hygieneSavings),
			CorporateAction:     "Use `read_file StartLine/EndLine` targeted reads instead of re-reading full files, pass quiet test flags in `AGENTS.md`, and cap MCP tool responses to compact digests.",
			EstimatedSavingsUSD: hygieneSavings,
			EstimatedSavingsPct: pctOfSpend(hygieneSavings, totalSpend),
			Evidence: &models.RecommendationEvidence{
				RuleID:              "gov-tool-mcp-hygiene",
				Scope:               scope,
				PricingConfidence:   pricingConf,
				WaterfallStage:      1,
				WaterfallSavingsUSD: hygieneSavings,
				ObservedMetrics: map[string]float64{
					"actualCostUsd":           totalSpend,
					"duplicateReadCostUsd":    in.WasteLedger.DuplicateReadCostUSD,
					"truncatedExcessCarryUsd": pricing.RoundUSD(truncExcessCarry),
					"duplicateReadCount":      float64(dupReads),
					"truncatedToolCount":      float64(truncatedCalls),
					"toolErrorRatePct":        errRate,
				},
				AllowedControlSurfaces: []string{"read_file StartLine/EndLine", "AGENTS.md", ".agents/plugins.json"},
				QualityBoundary:        "Read exact symbol line ranges rather than skipping necessary code inspection so implementation context remains complete.",
				VerificationCheck:      "Check `DuplicateReadCount == 0` and `TruncatedCount == 0` via `tracer status` or `get_session_pulse` on subsequent sessions.",
			},
		})
	} else if errRate >= 8.0 {
		recommendations = append(recommendations, models.Recommendation{
			ID:                  "gov-tool-mcp-hygiene",
			Kind:                "reliability",
			Priority:            "MEDIUM",
			Category:            "Tool & MCP Payload Hygiene",
			Title:               "Reduce elevated tool and MCP execution error rate",
			Finding:             fmt.Sprintf("Observed %.1f%% tool error rate across %d tool execution(s) (%d failed call(s)).", errRate, s.ToolCallCount, s.ToolErrorCount),
			CorporateAction:     "Document sandbox-compatible build and test commands in `AGENTS.md` and validate MCP server schemas in `.agents/plugins.json`.",
			EstimatedSavingsUSD: 0,
			EstimatedSavingsPct: 0,
			Evidence: &models.RecommendationEvidence{
				RuleID:              "gov-tool-mcp-hygiene",
				Scope:               scope,
				PricingConfidence:   pricingConf,
				WaterfallStage:      1,
				WaterfallSavingsUSD: 0,
				ObservedMetrics: map[string]float64{
					"actualCostUsd":    totalSpend,
					"toolErrorRatePct": errRate,
					"toolCallCount":    float64(s.ToolCallCount),
					"toolErrorCount":   float64(s.ToolErrorCount),
				},
				AllowedControlSurfaces: []string{"AGENTS.md", ".agents/plugins.json"},
				QualityBoundary:        "Fix failing tool invocations via workspace rules without disabling required build or test verification steps.",
				VerificationCheck:      "Confirm `ErrorRatePct < 5.0` in `ToolInsights` on the next session via `get_session_pulse`.",
			},
		})
	}

	if stage1ReclaimedUSD > 0 {
		var subStage1Pool float64
		for _, rs := range resSubs {
			subStage1Pool += rs.node.OwnSkillBloatCostUSD + rs.node.OwnDupReadCostUSD
		}
		subClaim := math.Min(stage1ReclaimedUSD, subStage1Pool)
		parentClaim := stage1ReclaimedUSD - subClaim

		if subClaim > 0 && subStage1Pool > 0 {
			for i := range resSubs {
				w := resSubs[i].node.OwnSkillBloatCostUSD + resSubs[i].node.OwnDupReadCostUSD
				if w <= 0 || resSubs[i].resCost <= 0 {
					continue
				}
				ded := math.Min(resSubs[i].resCost, subClaim*(w/subStage1Pool))
				prev := resSubs[i].resCost
				resSubs[i].resCost = math.Max(0, prev-ded)
				if prev > 0 {
					resSubs[i].resFlashPot *= resSubs[i].resCost / prev
				}
			}
		}

		if len(resTurns) > 0 && parentClaim > 0 {
			startIdx := 1
			if len(resTurns) == 1 {
				startIdx = 0
			}
			warmPromptCost := 0.0
			for i := startIdx; i < len(resTurns); i++ {
				warmPromptCost += (resTurns[i].resIn/1_000_000.0)*resTurns[i].rateIn + (resTurns[i].resCache/1_000_000.0)*resTurns[i].rateCache
			}
			if warmPromptCost > 0 {
				keep := math.Max(0, 1.0-(parentClaim/warmPromptCost))
				for i := startIdx; i < len(resTurns); i++ {
					resTurns[i].resIn *= keep
					resTurns[i].resCache *= keep
				}
			}
		}

		if totalSpend > 0 {
			summaryResidualRatio = math.Max(0, remainingBudget/totalSpend)
		}
	}

	surchargeTurns := in.CacheInsights.SurchargeLongContextGenerations
	rawCliffSavings := 0.0
	if len(resTurns) > 0 {
		counted := 0
		for i := range resTurns {
			if !resTurns[i].hasSurcharge {
				continue
			}
			counted++
			tier := tiers[resTurns[i].tierID]
			dIn := math.Max(0, tier.LongInputPer1M-tier.InputPer1M)
			dCache := math.Max(0, tier.LongCacheReadPer1M-tier.CacheReadPer1M)
			dOut := math.Max(0, tier.LongOutputPer1M-tier.OutputPer1M)
			rawCliffSavings += (resTurns[i].resIn/1_000_000.0)*dIn +
				(resTurns[i].resCache/1_000_000.0)*dCache +
				(resTurns[i].out/1_000_000.0)*dOut
		}
		for i := range resSubs {
			counted += resSubs[i].node.SurchargeCliffGenerations
			if resSubs[i].node.OwnSurchargeCostUSD > 0 && resSubs[i].ownCost > 0 {
				rawCliffSavings += resSubs[i].node.OwnSurchargeCostUSD * (resSubs[i].resCost / resSubs[i].ownCost)
			}
		}
		if counted > surchargeTurns {
			surchargeTurns = counted
		}
	} else if surchargeTurns > 0 {
		if in.CacheInsights.SurchargeExtraCostUSD > 0 {
			rawCliffSavings = in.CacheInsights.SurchargeExtraCostUSD * summaryResidualRatio
		} else if s.Generations > 0 && totalSpend > 0 {
			frac := float64(surchargeTurns) / float64(s.Generations)
			rawCliffSavings = (totalSpend * summaryResidualRatio) * frac * 0.50
		}
	}

	cliffSavings := pricing.RoundUSD(math.Min(rawCliffSavings, remainingBudget))
	if surchargeTurns > 0 && cliffSavings >= minActionableSavingsUSD {
		remainingBudget = pricing.RoundUSD(math.Max(0, remainingBudget-cliffSavings))
		for i := range resTurns {
			if resTurns[i].hasSurcharge {
				tier := tiers[resTurns[i].tierID]
				resTurns[i].rateIn = tier.InputPer1M
				resTurns[i].rateCache = tier.CacheReadPer1M
				resTurns[i].rateOut = tier.OutputPer1M
				resTurns[i].isLong = false
			}
		}
		for i := range resSubs {
			if resSubs[i].node.OwnSurchargeCostUSD > 0 && resSubs[i].ownCost > 0 {
				ded := math.Min(resSubs[i].resCost, resSubs[i].node.OwnSurchargeCostUSD*(resSubs[i].resCost/resSubs[i].ownCost))
				prev := resSubs[i].resCost
				resSubs[i].resCost = math.Max(0, prev-ded)
				if prev > 0 {
					resSubs[i].resFlashPot *= resSubs[i].resCost / prev
				}
			}
		}
		if totalSpend > 0 {
			summaryResidualRatio = math.Max(0, remainingBudget/totalSpend)
		}

		prio := "MEDIUM"
		if cliffSavings >= 0.02 || surchargeTurns >= 2 {
			prio = "HIGH"
		}
		recommendations = append(recommendations, models.Recommendation{
			ID:                  "gov-context-cliff",
			Kind:                "cost_savings",
			Priority:            prio,
			Category:            "Long-Context Rate Cliff Policy",
			Title:               fmt.Sprintf("Compact before the 200K surcharge cliff (%d surcharge turn(s))", surchargeTurns),
			Finding:             fmt.Sprintf("%d Gemini 3.1/2.5 Pro generation(s) crossed 200K prompt tokens where long-context tier pricing jumps 1.5x-2x, adding $%.4f in surcharge spend.", surchargeTurns, cliffSavings),
			CorporateAction:     "Run `/compact` proactively around 150K to 160K context tokens on Gemini 3.1/2.5 Pro sessions (Gemini 4 & 3.x Flash are flat-priced to 1M), and delegate bulk file searches to subagents configured in `.agents/agents/*.md`.",
			EstimatedSavingsUSD: cliffSavings,
			EstimatedSavingsPct: pctOfSpend(cliffSavings, totalSpend),
			Evidence: &models.RecommendationEvidence{
				RuleID:              "gov-context-cliff",
				Scope:               scope,
				PricingConfidence:   pricingConf,
				WaterfallStage:      2,
				WaterfallSavingsUSD: cliffSavings,
				ObservedMetrics: map[string]float64{
					"actualCostUsd":                   totalSpend,
					"surchargeExtraCostUsd":           cliffSavings,
					"surchargeLongContextGenerations": float64(surchargeTurns),
					"peakContextTokens":               float64(s.PeakContextTokens),
				},
				AllowedControlSurfaces: []string{"/compact", ".agents/agents/*.md", "read_file StartLine/EndLine"},
				QualityBoundary:        "Checkpoint completed subtasks with `/compact` before 160K tokens rather than truncating active architecture or security context mid-edit.",
				VerificationCheck:      "Verify `SurchargeLongContextGenerations == 0` and `ActiveContextTokens < 180000` via `tracer status`.",
			},
		})
	}

	coldMissCount := in.CacheInsights.ColdMissCount
	rawCacheSavings := 0.0
	if len(resTurns) > 0 {
		matchedCold := 0
		for i := range resTurns {
			if !resTurns[i].isColdMiss {
				continue
			}
			matchedCold++
			prompt := resTurns[i].resIn + resTurns[i].resCache
			idealUncached := 0.12 * prompt
			if resTurns[i].resIn > idealUncached {
				reclaimed := resTurns[i].resIn - idealUncached
				rawCacheSavings += (reclaimed / 1_000_000.0) * math.Max(0, resTurns[i].rateIn-resTurns[i].rateCache)
				resTurns[i].resIn = idealUncached
				resTurns[i].resCache = 0.88 * prompt
			}
		}
		for i := range resSubs {
			if resSubs[i].node.OwnColdMissCostUSD > 0 && resSubs[i].ownCost > 0 {
				matchedCold++
				ded := math.Min(resSubs[i].resCost, resSubs[i].node.OwnColdMissCostUSD*(resSubs[i].resCost/resSubs[i].ownCost))
				rawCacheSavings += ded
				prev := resSubs[i].resCost
				resSubs[i].resCost = math.Max(0, prev-ded)
				if prev > 0 {
					resSubs[i].resFlashPot *= resSubs[i].resCost / prev
				}
			}
		}
		if matchedCold == 0 && coldMissCount > 0 && in.WasteLedger.ColdMissExtraCostUSD > 0 {
			rawCacheSavings = in.WasteLedger.ColdMissExtraCostUSD * summaryResidualRatio
		}
	} else {
		rawCacheSavings = in.WasteLedger.ColdMissExtraCostUSD * summaryResidualRatio
	}

	cacheSavings := pricing.RoundUSD(math.Min(rawCacheSavings, remainingBudget))
	if (coldMissCount > 0 || (hasWarmHit && warmHit < 78.0 && in.WasteLedger.ColdMissExtraCostUSD >= minActionableSavingsUSD)) && cacheSavings >= minActionableSavingsUSD {
		remainingBudget = pricing.RoundUSD(math.Max(0, remainingBudget-cacheSavings))
		if totalSpend > 0 {
			summaryResidualRatio = math.Max(0, remainingBudget/totalSpend)
		}

		topCause := "prefix_mutation"
		bestCnt := 0
		for _, k := range []string{"model_switch", "ttl_expiry", "prefix_mutation"} {
			if c := in.CacheInsights.ColdMissByCause[k]; c > bestCnt {
				bestCnt = c
				topCause = k
			}
		}
		causeAdvice := map[string]string{
			"model_switch":    "Keep one primary model per parent thread instead of switching models mid-session; delegate read-only subagent passes via `.agents/agents/*.md` (`Model: flash`) so the parent KV prefix stays warm.",
			"ttl_expiry":      "Long idle pauses expired ephemeral KV caches; run `/compact` before resuming stale threads (>5m idle) so re-hydration processes a compact summary instead of re-billing the full raw prefix.",
			"prefix_mutation": "Mid-session changes to enabled plugins, MCP servers, or dynamic `always_on` rules mutated the system prompt prefix; pin workspace customizations via `.agents/plugins.json` and `AGENTS.md`.",
		}[topCause]

		prio := "MEDIUM"
		if cacheSavings >= 0.01 || (hasWarmHit && warmHit < 65.0) {
			prio = "HIGH"
		}
		recommendations = append(recommendations, models.Recommendation{
			ID:                  "gov-prefix-cache",
			Kind:                "cost_savings",
			Priority:            prio,
			Category:            "Prefix Cache Governance",
			Title:               fmt.Sprintf("Eliminate warm-session KV cache flushes (%.1f%% warm hit rate)", warmHit),
			Finding:             fmt.Sprintf("%d avoidable warm-context cache reset(s) detected (primary cause: %s), adding $%.4f in residual uncached input charges.", coldMissCount, strings.ReplaceAll(topCause, "_", " "), cacheSavings),
			CorporateAction:     causeAdvice,
			EstimatedSavingsUSD: cacheSavings,
			EstimatedSavingsPct: pctOfSpend(cacheSavings, totalSpend),
			Evidence: &models.RecommendationEvidence{
				RuleID:              "gov-prefix-cache",
				Scope:               scope,
				PricingConfidence:   pricingConf,
				WaterfallStage:      3,
				WaterfallSavingsUSD: cacheSavings,
				ObservedMetrics: map[string]float64{
					"actualCostUsd":        totalSpend,
					"cacheSavingsUsd":      s.CacheSavingsUSD,
					"coldMissExtraCostUsd": in.WasteLedger.ColdMissExtraCostUSD,
					"coldMissCount":        float64(coldMissCount),
					"warmCacheHitPct":      warmHit,
				},
				AllowedControlSurfaces: []string{".agents/plugins.json", ".agents/agents/*.md", "/compact", "AGENTS.md"},
				QualityBoundary:        "Delegate auxiliary tasks to subagents instead of toggling parent models mid-thread so frontier reasoning retains a warm KV prefix.",
				VerificationCheck:      "Confirm `WarmCacheHitPct >= 80%` and `ColdMissCount == 0` via `tracer status` or `get_session_pulse`.",
			},
		})
	}

	stage4TotalSavings := 0.0
	rawRoutingSavings := 0.0
	readOnlyProTurnCount := 0
	if pricingConf != "estimated_auto" {
		if len(resTurns) > 0 {
			for _, rt := range resTurns {
				if rt.pricingConf != "exact" || !rt.isReadOnly || pricing.IsFlashTier(rt.tierID) {
					continue
				}
				readOnlyProTurnCount++
				fIn, fCache, fOut := flashTier.InputPer1M, flashTier.CacheReadPer1M, flashTier.OutputPer1M
				if rt.isLong {
					fIn, fCache, fOut = flashTier.LongInputPer1M, flashTier.LongCacheReadPer1M, flashTier.LongOutputPer1M
				}
				curCost := (rt.resIn/1_000_000.0)*rt.rateIn + (rt.resCache/1_000_000.0)*rt.rateCache + (rt.out/1_000_000.0)*rt.rateOut
				flCost := (rt.resIn/1_000_000.0)*fIn + (rt.resCache/1_000_000.0)*fCache + (rt.out/1_000_000.0)*fOut
				rawRoutingSavings += math.Max(0, curCost-flCost)
			}
		} else if s.ReadOnlyFlashPotentialUSD > 0 {
			rawRoutingSavings = s.ReadOnlyFlashPotentialUSD * summaryResidualRatio
			readOnlyProTurnCount = 1
		}
	}

	routingSavings := pricing.RoundUSD(math.Min(rawRoutingSavings, remainingBudget))
	if routingSavings >= minActionableSavingsUSD {
		remainingBudget = pricing.RoundUSD(math.Max(0, remainingBudget-routingSavings))
		stage4TotalSavings += routingSavings
		prio := "MEDIUM"
		if routingSavings >= 0.02 {
			prio = "HIGH"
		}
		recommendations = append(recommendations, models.Recommendation{
			ID:                  "gov-model-routing",
			Kind:                "cost_savings",
			Priority:            prio,
			Category:            "Model Tier Routing Policy",
			Title:               "Delegate read-only exploration loops to Gemini Flash while keeping Pro for complex work",
			Finding:             fmt.Sprintf("%d verified read-only inspection generation(s) ran on higher-cost Frontier/Pro tiers, representing $%.4f in quality-bounded routing savings.", readOnlyProTurnCount, routingSavings),
			CorporateAction:     "Configure read-only search and repository exploration agents with `Model: flash` in `.agents/agents/*.md`, while keeping architecture design, security review, and multi-file code edits on Pro.",
			EstimatedSavingsUSD: routingSavings,
			EstimatedSavingsPct: pctOfSpend(routingSavings, totalSpend),
			Evidence: &models.RecommendationEvidence{
				RuleID:              "gov-model-routing",
				Scope:               scope,
				PricingConfidence:   "exact",
				WaterfallStage:      4,
				WaterfallSavingsUSD: routingSavings,
				ObservedMetrics: map[string]float64{
					"actualCostUsd":             totalSpend,
					"readOnlyFlashPotentialUsd": routingSavings,
					"readOnlyProTurnCount":      float64(readOnlyProTurnCount),
				},
				AllowedControlSurfaces: []string{".agents/agents/*.md", "AGENTS.md"},
				QualityBoundary:        "Keep architecture, security-sensitive logic, multi-file debugging, and code-writing turns on Pro/frontier tiers; route only read-only file and search exploration to Flash.",
				VerificationCheck:      "Compare normalized `Iso-Model $/Turn` and `ParentCostUSD` via `tracer compare` after routing read-only exploration to Flash.",
			},
		})
	}

	isHighFanout := in.SubagentCount >= 2 && totalSpend > 0 && (s.SubagentCostUSD/totalSpend) > 0.35
	rawFanoutSavings := 0.0
	eligibleSubCount := 0
	if len(resSubs) > 0 {
		for _, rs := range resSubs {
			if rs.pricingConf == "estimated_auto" || pricing.IsFlashTier(rs.tierID) {
				continue
			}
			if rs.node.IsReadOnly && rs.resFlashPot > 0 {
				eligibleSubCount++
				rawFanoutSavings += math.Min(rs.resCost, rs.resFlashPot)
			} else if isHighFanout && rs.node.OwnReadOnlyFlashPotentialUSD > 0 && rs.ownCost > 0 {
				eligibleSubCount++
				rawFanoutSavings += math.Min(rs.resCost, rs.node.OwnReadOnlyFlashPotentialUSD*(rs.resCost/rs.ownCost))
			}
		}
	} else if pricingConf != "estimated_auto" && s.SubagentReadOnlyFlashPotentialUSD > 0 {
		rawFanoutSavings = s.SubagentReadOnlyFlashPotentialUSD * summaryResidualRatio
		eligibleSubCount = in.SubagentCount
		if eligibleSubCount < 1 {
			eligibleSubCount = 1
		}
	}

	fanoutSavings := pricing.RoundUSD(math.Min(rawFanoutSavings, remainingBudget))
	if eligibleSubCount > 0 && fanoutSavings >= minActionableSavingsUSD {
		remainingBudget = pricing.RoundUSD(math.Max(0, remainingBudget-fanoutSavings))
		stage4TotalSavings += fanoutSavings
		subSharePct := 0.0
		if totalSpend > 0 {
			subSharePct = (s.SubagentCostUSD / totalSpend) * 100.0
		}
		prio := "MEDIUM"
		if subSharePct > 60.0 || fanoutSavings >= 0.02 {
			prio = "HIGH"
		}
		recommendations = append(recommendations, models.Recommendation{
			ID:                  "gov-subagent-fanout",
			Kind:                "cost_savings",
			Priority:            prio,
			Category:            "Multi-Agent Fan-Out Governance",
			Title:               fmt.Sprintf("Pin read-only subagents to Gemini Flash (%d eligible subagent(s))", eligibleSubCount),
			Finding:             fmt.Sprintf("%d non-Flash delegated subagent(s) accounted for $%.4f of $%.4f total spend with $%.4f in verified Flash tiering savings.", eligibleSubCount, s.SubagentCostUSD, totalSpend, fanoutSavings),
			CorporateAction:     "Pin read-only reviewer and researcher subagents to `Model: flash` in `.agents/agents/*.md` instead of `inherit`, while keeping complex implementation and security-audit subagents on Pro.",
			EstimatedSavingsUSD: fanoutSavings,
			EstimatedSavingsPct: pctOfSpend(fanoutSavings, totalSpend),
			Evidence: &models.RecommendationEvidence{
				RuleID:              "gov-subagent-fanout",
				Scope:               scope,
				PricingConfidence:   pricingConf,
				WaterfallStage:      4,
				WaterfallSavingsUSD: fanoutSavings,
				ObservedMetrics: map[string]float64{
					"actualCostUsd":        totalSpend,
					"subagentCostUsd":      s.SubagentCostUSD,
					"subagentCount":        float64(in.SubagentCount),
					"eligibleSubagentCnt":  float64(eligibleSubCount),
					"subagentFlashSaveUsd": fanoutSavings,
				},
				AllowedControlSurfaces: []string{".agents/agents/*.md", "AGENTS.md"},
				QualityBoundary:        "Keep code-mutating, architecture, and deep security-critic subagents on Pro; tier only read-only inspection subagents to Flash.",
				VerificationCheck:      "Check `SubagentCostUSD` and subagent model tiers in `get_session_pulse` or `tracer scorecard` on the next swarm run.",
			},
		})
	}

	if len(recommendations) == 0 {
		recommendations = append(recommendations, models.Recommendation{
			ID:                  "gov-healthy-baseline",
			Kind:                "baseline",
			Priority:            "LOW",
			Category:            "Local Efficiency Benchmark",
			Title:               "Session meets prefix-cache and context-hygiene targets",
			Finding:             fmt.Sprintf("Warm prefix cache hit rate is %.1f%% with zero actionable cost-leakage anomalies.", warmHit),
			CorporateAction:     "Export a sanitized local summary via `tracer export --format markdown` or review custom rates in the Rate Card.",
			EstimatedSavingsUSD: 0,
			EstimatedSavingsPct: 0,
			Evidence: &models.RecommendationEvidence{
				RuleID:              "gov-healthy-baseline",
				Scope:               scope,
				PricingConfidence:   pricingConf,
				WaterfallStage:      0,
				WaterfallSavingsUSD: 0,
				ObservedMetrics: map[string]float64{
					"actualCostUsd":   totalSpend,
					"cacheSavingsUsd": s.CacheSavingsUSD,
					"warmCacheHitPct": warmHit,
				},
				AllowedControlSurfaces: []string{"Rate Card"},
				QualityBoundary:        "Maintain current model tiering and progressive disclosure practices without sacrificing engineering velocity.",
				VerificationCheck:      "Monitor `WarmCacheHitPct` and `ActiveContextTokens` via `tracer status`.",
			},
		})
	}

	prioRank := map[string]int{"HIGH": 0, "MEDIUM": 1, "LOW": 2}
	sort.SliceStable(recommendations, func(i, j int) bool {
		ri, okI := prioRank[recommendations[i].Priority]
		if !okI {
			ri = 3
		}
		rj, okJ := prioRank[recommendations[j].Priority]
		if !okJ {
			rj = 3
		}
		if ri != rj {
			return ri < rj
		}
		return recommendations[i].EstimatedSavingsUSD > recommendations[j].EstimatedSavingsUSD
	})

	totalOpt := 0.0
	for _, r := range recommendations {
		if r.Kind == "cost_savings" {
			totalOpt += r.EstimatedSavingsUSD
		}
	}
	totalOpt = pricing.RoundUSD(totalOpt)

	return recommendations, totalOpt, pricing.RoundUSD(stage4TotalSavings)
}
