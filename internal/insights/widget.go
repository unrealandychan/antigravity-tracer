// SPDX-License-Identifier: Apache-2.0

package insights

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

var widgetCompactionSteps = [10]struct {
	label     string
	threshold int64
}{
	{label: "Off", threshold: 0},
	{label: "200K", threshold: 200_000},
	{label: "190K", threshold: 190_000},
	{label: "180K", threshold: 180_000},
	{label: "170K", threshold: 170_000},
	{label: "160K", threshold: 160_000},
	{label: "150K", threshold: 150_000},
	{label: "140K", threshold: 140_000},
	{label: "130K", threshold: 130_000},
	{label: "120K", threshold: 120_000},
}

func flattenSubagentNodes(pulse *models.SessionPulse) []models.SubagentNode {
	if pulse == nil {
		return nil
	}
	if len(pulse.Subagents) > 0 {
		return pulse.Subagents
	}
	if len(pulse.SubagentTree) == 0 {
		return nil
	}
	var out []models.SubagentNode
	var walk func(nodes []models.SubagentNode)
	walk = func(nodes []models.SubagentNode) {
		for _, n := range nodes {
			out = append(out, n)
			if len(n.Children) > 0 {
				walk(n.Children)
			}
		}
	}
	walk(pulse.SubagentTree)
	return out
}

func computeSubagentReadOnlyFlashUSD(pulse *models.SessionPulse, subNodes []models.SubagentNode, actualCost float64, pricingConf string) float64 {
	if pulse == nil || pricingConf == "estimated_auto" {
		return 0
	}
	subCount := pulse.Summary.SubagentCount
	if len(subNodes) > subCount {
		subCount = len(subNodes)
	}
	isHighFanout := subCount >= 2 && actualCost > 0 && (pulse.Summary.SubagentCostUSD/actualCost) > 0.35

	if len(subNodes) == 0 {
		if pulse.Summary.SubagentReadOnlyFlashPotentialUSD > 0 {
			return pulse.Summary.SubagentReadOnlyFlashPotentialUSD
		}
		return 0
	}

	var total float64
	for _, d := range subNodes {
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
		if dConf == "estimated_auto" || pricing.IsFlashTier(tID) {
			continue
		}
		ownFlashPot := d.OwnFlashPotentialUSD
		if ownFlashPot == 0 && len(d.Children) == 0 && ownCost > 0 && d.IsoFlashCostUSD > 0 {
			ownFlashPot = math.Max(0, ownCost-d.IsoFlashCostUSD)
		}
		if d.IsReadOnly && ownFlashPot > 0 {
			total += math.Min(ownCost, ownFlashPot)
		} else if isHighFanout && d.OwnReadOnlyFlashPotentialUSD > 0 {
			total += math.Min(ownCost, d.OwnReadOnlyFlashPotentialUSD)
		}
	}
	return total
}

func BuildWidgetModel(pulse *models.SessionPulse, pCfg *pricing.Config) models.WidgetModel {
	var safePulse models.SessionPulse
	if pulse != nil {
		safePulse = *pulse
	}

	var hud models.HudModel
	if safePulse.Hud != nil {
		hud = *safePulse.Hud
	} else {
		hud = BuildEngineerHudModel(&safePulse, "")
	}

	tiers := pricing.DefaultTiers()
	if pCfg != nil && len(pCfg.Tiers) > 0 {
		tiers = pCfg.Tiers
	}
	flashTier := pricing.FlashCounterfactualTier(tiers)

	subNodes := flattenSubagentNodes(&safePulse)
	pricingConf := resolveSummaryPricingConfidence(GovernanceInput{
		Summary: safePulse.Summary,
		Turns:   safePulse.Turns,
	})

	actualCost := safePulse.Summary.ActualCostUSD
	if actualCost <= 0 && (len(safePulse.Turns) > 0 || len(subNodes) > 0) {
		for _, t := range safePulse.Turns {
			if t.ActualCostUSD > 0 {
				actualCost += t.ActualCostUSD
				continue
			}
			inPrompt := t.InputTokens
			cachePrompt := t.CacheReadTokens
			pr := pricing.PriceGeneration(t.ModelName, inPrompt, cachePrompt, t.OutputTokens, pCfg)
			actualCost += pr.ActualCostUSD
		}
		for _, sn := range subNodes {
			if sn.OwnCostUSD > 0 {
				actualCost += sn.OwnCostUSD
			} else if len(sn.Children) == 0 && sn.ActualCostUSD > 0 {
				actualCost += sn.ActualCostUSD
			}
		}
	}
	actualCost = pricing.RoundUSD(math.Max(0, actualCost))

	latestCtx := hud.ActiveContextTokens
	if latestCtx <= 0 && safePulse.Summary.LatestContextTokens > 0 {
		latestCtx = safePulse.Summary.LatestContextTokens
	}
	peakCtx := hud.PeakContextTokens
	if safePulse.Summary.PeakContextTokens > peakCtx {
		peakCtx = safePulse.Summary.PeakContextTokens
	}
	for _, t := range safePulse.Turns {
		p := t.PromptTokens
		if p <= 0 {
			p = t.InputTokens + t.CacheReadTokens
		}
		if p > peakCtx {
			peakCtx = p
		}
	}
	if latestCtx <= 0 && len(safePulse.Turns) > 0 {
		last := safePulse.Turns[len(safePulse.Turns)-1]
		latestCtx = last.PromptTokens
		if latestCtx <= 0 {
			latestCtx = last.InputTokens + last.CacheReadTokens
		}
	}
	contextFillPct := round1((float64(latestCtx) / float64(pricing.LongContextThresholdTokens)) * 100.0)

	subROFlashUSD := computeSubagentReadOnlyFlashUSD(&safePulse, subNodes, actualCost, pricingConf)

	var curve [10]models.WidgetCompactionPoint
	for idx, step := range widgetCompactionSteps {
		target := step.threshold
		if len(safePulse.Turns) == 0 {
			rawRO := 0.0
			if pricingConf != "estimated_auto" {
				rawRO = safePulse.Summary.ReadOnlyFlashPotentialUSD + subROFlashUSD
			}
			resFlash := pricing.RoundUSD(math.Max(0, math.Min(actualCost, rawRO)))
			curve[idx] = models.WidgetCompactionPoint{
				Label:                       step.label,
				ThresholdTokens:             target,
				CompactionSavingsUSD:        0,
				ResidualReadOnlyFlashMaxUSD: resFlash,
				SimulatedCostUSD:            actualCost,
			}
			continue
		}

		if target == 0 {
			var rawTurnFlash float64
			if pricingConf != "estimated_auto" {
				for _, t := range safePulse.Turns {
					tConf := t.PricingConfidence
					if tConf == "" {
						if pricing.IsEstimatedModelTier(t.ModelName) {
							tConf = "estimated_auto"
						} else {
							tConf = "exact"
						}
					}
					tierID := t.ModelTier
					if tierID == "" {
						tierID = pricing.ClassifyModelTier(t.ModelName)
					}
					if tConf != "exact" || !t.IsReadOnlyExploration || pricing.IsFlashTier(tierID) {
						continue
					}
					tier, ok := tiers[tierID]
					if !ok {
						continue
					}
					prompt := t.InputTokens + t.CacheReadTokens
					isLong := t.IsLongContext || prompt > pricing.LongContextThresholdTokens
					rIn, rCache, rOut := tier.InputPer1M, tier.CacheReadPer1M, tier.OutputPer1M
					fIn, fCache, fOut := flashTier.InputPer1M, flashTier.CacheReadPer1M, flashTier.OutputPer1M
					if isLong {
						rIn, rCache, rOut = tier.LongInputPer1M, tier.LongCacheReadPer1M, tier.LongOutputPer1M
						fIn, fCache, fOut = flashTier.LongInputPer1M, flashTier.LongCacheReadPer1M, flashTier.LongOutputPer1M
					}
					curCost := (float64(t.InputTokens)/1_000_000.0)*rIn +
						(float64(t.CacheReadTokens)/1_000_000.0)*rCache +
						(float64(t.OutputTokens)/1_000_000.0)*rOut
					flCost := (float64(t.InputTokens)/1_000_000.0)*fIn +
						(float64(t.CacheReadTokens)/1_000_000.0)*fCache +
						(float64(t.OutputTokens)/1_000_000.0)*fOut
					rawTurnFlash += math.Max(0, curCost-flCost)
				}
			}
			resFlash := pricing.RoundUSD(math.Max(0, math.Min(actualCost, rawTurnFlash+subROFlashUSD)))
			curve[idx] = models.WidgetCompactionPoint{
				Label:                       step.label,
				ThresholdTokens:             0,
				CompactionSavingsUSD:        0,
				ResidualReadOnlyFlashMaxUSD: resFlash,
				SimulatedCostUSD:            actualCost,
			}
			continue
		}

		var (
			droppedCarryTokens int64
			prevActualPrompt   int64
			simCompactions     int
			actualParentCost   float64
			simParentCost      float64
			rawTurnFlash       float64
		)
		retainedTokens := int64(float64(target) * 0.35)
		if retainedTokens < 16_000 {
			retainedTokens = 16_000
		}

		for _, t := range safePulse.Turns {
			actualIn := t.InputTokens
			actualCache := t.CacheReadTokens
			actualPrompt := t.PromptTokens
			if actualPrompt <= 0 {
				actualPrompt = actualIn + actualCache
			}
			outTok := t.OutputTokens

			isRealCompaction := (t.Anomaly != nil && *t.Anomaly == "compaction") ||
				(actualPrompt > 0 && prevActualPrompt > 10_000 && actualPrompt < int64(float64(prevActualPrompt)*0.65))
			if isRealCompaction {
				droppedCarryTokens = 0
			}
			if actualPrompt > 0 {
				prevActualPrompt = actualPrompt
			}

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

			isActualLong := t.IsLongContext || actualPrompt > pricing.LongContextThresholdTokens
			actInRate, actCacheRate, actOutRate := tier.InputPer1M, tier.CacheReadPer1M, tier.OutputPer1M
			if isActualLong {
				actInRate, actCacheRate, actOutRate = tier.LongInputPer1M, tier.LongCacheReadPer1M, tier.LongOutputPer1M
			}
			actualParentCost += (float64(actualIn)/1_000_000.0)*actInRate +
				(float64(actualCache)/1_000_000.0)*actCacheRate +
				(float64(outTok)/1_000_000.0)*actOutRate

			dropFromCache := droppedCarryTokens
			if dropFromCache > actualCache {
				dropFromCache = actualCache
			}
			remDrop := droppedCarryTokens - dropFromCache
			dropFromIn := remDrop
			if dropFromIn > actualIn {
				dropFromIn = actualIn
			}

			simCache := actualCache - dropFromCache
			simIn := actualIn - dropFromIn
			simPrompt := simIn + simCache

			compactedThisTurn := false
			if simPrompt > target {
				simCompactions++
				compactedThisTurn = true
				simParentCost += (2500.0 / 1_000_000.0) * tier.OutputPer1M
				if simCache > retainedTokens {
					simCache = retainedTokens
				}
				if simIn+simCache > target {
					maxIn := target - simCache
					if maxIn < 0 {
						maxIn = 0
					}
					simIn = maxIn
				}
				simPrompt = simIn + simCache
			}

			if actualPrompt > simPrompt {
				droppedCarryTokens = actualPrompt - simPrompt
			} else if simCompactions == 0 {
				droppedCarryTokens = 0
			}

			billIn, billCache := simIn, simCache
			if compactedThisTurn {
				billIn = simIn + simCache
				billCache = 0
			}
			simTurnCost := pricing.PriceAtTier(tier, billIn, billCache, outTok)
			simParentCost += simTurnCost

			if pricingConf != "estimated_auto" && tConf == "exact" && t.IsReadOnlyExploration && !pricing.IsFlashTier(tierID) {
				simFlashCost := pricing.PriceAtTier(flashTier, billIn, billCache, outTok)
				rawTurnFlash += math.Max(0, simTurnCost-simFlashCost)
			}
		}

		rawCompSavings := 0.0
		if simCompactions > 0 && actualParentCost > simParentCost {
			rawCompSavings = actualParentCost - simParentCost
		}
		compSavings := pricing.RoundUSD(math.Max(0, math.Min(actualCost, rawCompSavings)))
		maxResidual := pricing.RoundUSD(math.Max(0, actualCost-compSavings))
		resFlash := pricing.RoundUSD(math.Max(0, math.Min(maxResidual, rawTurnFlash+subROFlashUSD)))
		if curve[0].ResidualReadOnlyFlashMaxUSD > 0 && resFlash > curve[0].ResidualReadOnlyFlashMaxUSD {
			resFlash = curve[0].ResidualReadOnlyFlashMaxUSD
		}
		simTotal := pricing.RoundUSD(math.Max(0, actualCost-compSavings))

		curve[idx] = models.WidgetCompactionPoint{
			Label:                       step.label,
			ThresholdTokens:             target,
			CompactionSavingsUSD:        compSavings,
			ResidualReadOnlyFlashMaxUSD: resFlash,
			SimulatedCostUSD:            simTotal,
		}
	}

	defaultCompactTarget := int64(0)
	selectedCurveIdx := 0
	if peakCtx > 160_000 && curve[5].CompactionSavingsUSD > 0 {
		defaultCompactTarget = 160_000
		selectedCurveIdx = 5
	}
	defaultFlashPct := 0
	if curve[selectedCurveIdx].ResidualReadOnlyFlashMaxUSD > 0 {
		defaultFlashPct = 100
	}

	genAt := safePulse.GeneratedAt
	if genAt == "" {
		genAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	var convID string
	if safePulse.ConversationID != nil {
		convID = *safePulse.ConversationID
	}
	title := strings.TrimSpace(safePulse.Title)
	if title == "" {
		title = strings.TrimSpace(hud.Title)
	}
	if title == "" {
		title = "Active Session"
	}
	activeModel := strings.TrimSpace(hud.ActiveModel)
	if activeModel == "" {
		activeModel = strings.TrimSpace(safePulse.ActiveModel)
	}
	if activeModel == "" {
		activeModel = "auto"
	}
	grade := strings.TrimSpace(safePulse.Governance.Grade)
	if grade == "" {
		grade = "A"
	}
	headline := strings.TrimSpace(safePulse.Governance.ExecutiveHeadline)
	if len(safePulse.Governance.Recommendations) > 0 && strings.TrimSpace(safePulse.Governance.Recommendations[0].Title) != "" {
		headline = strings.TrimSpace(safePulse.Governance.Recommendations[0].Title)
	}

	subCount := hud.SubagentCount
	if safePulse.Summary.SubagentCount > subCount {
		subCount = safePulse.Summary.SubagentCount
	}

	return models.WidgetModel{
		GeneratedAt:                   genAt,
		ConversationID:                convID,
		Title:                         title,
		GitBranch:                     strings.TrimSpace(safePulse.GitBranch),
		ActiveModel:                   activeModel,
		PricingConfidence:             pricingConf,
		Generations:                   safePulse.Summary.Generations,
		SubagentCount:                 subCount,
		LatestContextTokens:           latestCtx,
		PeakContextTokens:             peakCtx,
		ContextFillPct:                contextFillPct,
		WarmCacheHitPct:               hud.WarmCacheHitPct,
		OverallCacheHitPct:            hud.OverallCacheHitPct,
		ActualCostUSD:                 actualCost,
		ParentCostUSD:                 pricing.RoundUSD(safePulse.Summary.ParentCostUSD),
		SubagentCostUSD:               pricing.RoundUSD(safePulse.Summary.SubagentCostUSD),
		CacheSavingsUSD:               pricing.RoundUSD(safePulse.Summary.CacheSavingsUSD),
		WasteUSD:                      pricing.RoundUSD(safePulse.WasteLedger.TotalWasteUSD),
		Grade:                         grade,
		Score:                         safePulse.Governance.Score,
		Headline:                      headline,
		TotalOptimizationPotentialUSD: pricing.RoundUSD(safePulse.Governance.TotalOptimizationPotentialUSD),
		DefaultCompactTarget:          defaultCompactTarget,
		DefaultFlashRoutePct:          defaultFlashPct,
		CompactionCurve:               curve,
	}
}

func formatWidgetTokens(n int64) string {
	v := float64(n)
	if v >= 1_000_000 {
		return fmt.Sprintf("%.2fM", v/1_000_000.0)
	}
	if v >= 1_000 {
		return fmt.Sprintf("%.1fK", v/1_000.0)
	}
	return fmt.Sprintf("%d", n)
}

func formatWidgetUSD(v float64) string {
	if v >= 10 {
		return fmt.Sprintf("$%.2f", v)
	}
	return fmt.Sprintf("$%.4f", v)
}

func RenderWidgetHTML(wm models.WidgetModel) string {
	curveBytes, _ := json.Marshal(wm.CompactionCurve)
	safeCurveJSON := strings.ReplaceAll(string(curveBytes), "</", `<\/`)

	defaultIdx := 0
	for i, pt := range wm.CompactionCurve {
		if pt.ThresholdTokens == wm.DefaultCompactTarget {
			defaultIdx = i
			break
		}
	}
	initPt := wm.CompactionCurve[defaultIdx]
	initSaved := initPt.CompactionSavingsUSD + (float64(wm.DefaultFlashRoutePct)/100.0)*initPt.ResidualReadOnlyFlashMaxUSD
	if initSaved > wm.ActualCostUSD {
		initSaved = wm.ActualCostUSD
	}
	initProjected := math.Max(0, wm.ActualCostUSD-initSaved)

	warmStr := "Warmup"
	if wm.WarmCacheHitPct != nil {
		warmStr = fmt.Sprintf("%.1f%%", *wm.WarmCacheHitPct)
	}

	branchPill := ""
	if wm.GitBranch != "" {
		branchPill = fmt.Sprintf(
			`<span class="pill">%s</span>`,
			html.EscapeString(wm.GitBranch),
		)
	}

	subMeta := fmt.Sprintf("%d gens", wm.Generations)
	if wm.SubagentCount > 0 {
		subMeta = fmt.Sprintf("%d gens · %d sub", wm.Generations, wm.SubagentCount)
	}

	titleEsc := html.EscapeString(wm.Title)
	modelEsc := html.EscapeString(wm.ActiveModel)
	gradeEsc := html.EscapeString(fmt.Sprintf("Grade %s (%d)", wm.Grade, wm.Score))

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <style>
    :root {
      --bg: transparent;
      --card-bg: var(--card, #11161f);
      --tile-bg: var(--secondary, #18202c);
      --fg: var(--foreground, #e6edf3);
      --muted: var(--muted-foreground, #8b949e);
      --border-col: var(--border, rgba(148, 163, 184, 0.22));
      --accent-col: var(--primary, #38bdf8);
      --accent-bg: var(--accent, rgba(56, 189, 248, 0.14));
    }
    @media (prefers-color-scheme: light) {
      :root {
        --card-bg: var(--card, #ffffff);
        --tile-bg: var(--secondary, #f8fafc);
        --fg: var(--foreground, #0f172a);
        --muted: var(--muted-foreground, #475569);
        --border-col: var(--border, #e2e8f0);
        --accent-col: var(--primary, #0284c7);
        --accent-bg: var(--accent, rgba(2, 132, 199, 0.1));
      }
    }
    * { box-sizing: border-box; }
    body { margin: 0; padding: 14px; background: var(--bg); color: var(--fg); font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; font-variant-numeric: tabular-nums; }
    .card { background: var(--card-bg); border: 1px solid var(--border-col); border-radius: 12px; padding: 14px; }
    .hdr { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; padding-bottom: 10px; margin-bottom: 12px; border-bottom: 1px solid var(--border-col); }
    .title { margin: 0; font-size: 13px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 1; min-width: 140px; }
    .pills { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
    .pill { font-size: 11px; font-weight: 500; padding: 2px 8px; border-radius: 6px; background: var(--tile-bg); color: var(--muted); border: 1px solid var(--border-col); }
    .pill-grade { background: var(--accent-bg); color: var(--fg); border-color: var(--accent-col); font-weight: 600; }
    .kpis { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; margin-bottom: 12px; }
    @media (min-width: 520px) { .kpis { grid-template-columns: repeat(4, minmax(0, 1fr)); } }
    .tile { background: var(--tile-bg); border: 1px solid var(--border-col); border-radius: 8px; padding: 9px 10px; }
    .k-lbl { font-size: 11px; color: var(--muted); }
    .k-val { font-size: 13px; font-weight: 600; margin: 2px 0; }
    .k-val-accent { color: var(--accent-col); }
    .k-sub { font-size: 11px; color: var(--muted); }
    .sim { background: var(--tile-bg); border: 1px solid var(--border-col); border-radius: 8px; padding: 11px 12px; margin-bottom: 10px; }
    .sim-hdr { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 8px; padding-bottom: 8px; margin-bottom: 8px; border-bottom: 1px solid var(--border-col); font-size: 11px; color: var(--muted); }
    .sim-row { margin-bottom: 8px; }
    .sim-row:last-child { margin-bottom: 0; }
    .sim-lbl { display: flex; justify-content: space-between; font-size: 11px; margin-bottom: 4px; }
    .sim-val { font-weight: 600; }
    input[type=range] { width: 100%%; accent-color: var(--accent-col); cursor: pointer; }
    .note { margin: 0; font-size: 11px; color: var(--muted); }
  </style>
</head>
<body>
  <div class="card">
    <div class="hdr">
      <h2 class="title">%s</h2>
      <div class="pills">
        %s
        <span class="pill">%s</span>
        <span class="pill pill-grade">%s</span>
      </div>
    </div>

    <div class="kpis">
      <div class="tile">
        <div class="k-lbl">Actual Spend</div>
        <div class="k-val">%s</div>
        <div class="k-sub">%s</div>
      </div>
      <div class="tile">
        <div class="k-lbl">Context Fill / 200K</div>
        <div class="k-val">%s (%.0f%%)</div>
        <div class="k-sub">Peak %s</div>
      </div>
      <div class="tile">
        <div class="k-lbl">Warm Cache Hit %%</div>
        <div class="k-val">%s</div>
        <div class="k-sub">Overall %.1f%%</div>
      </div>
      <div class="tile">
        <div class="k-lbl">Prefix Cache Saved</div>
        <div class="k-val k-val-accent">%s</div>
        <div class="k-sub">Waste %s</div>
      </div>
    </div>

    <div class="sim">
      <div class="sim-hdr">
        <div>Projected Spend: <span id="projectedUsd" class="k-val">%s</span></div>
        <div>Counterfactual Reclaimed: <span id="reclaimedUsd" class="k-val k-val-accent">%s</span></div>
      </div>

      <div class="sim-row">
        <div class="sim-lbl">
          <label for="flashSlider">Read-only turns/subagents on Flash</label>
          <span id="flashPctOut" class="sim-val">%d%%</span>
        </div>
        <input id="flashSlider" type="range" min="0" max="100" step="5" value="%d">
      </div>

      <div class="sim-row">
        <div class="sim-lbl">
          <label for="compactSlider">Proactive /compact ceiling</label>
          <span id="compactTargetOut" class="sim-val">%s</span>
        </div>
        <input id="compactSlider" type="range" min="0" max="9" step="1" value="%d">
      </div>
    </div>

    <p class="note">Keep Pro/Frontier for code-writing, security review, and multi-file debugging.</p>
  </div>

  <script>
    (function () {
      var actual = %.6f;
      var curve = %s;
      var flashEl = document.getElementById('flashSlider');
      var compactEl = document.getElementById('compactSlider');
      var flashOut = document.getElementById('flashPctOut');
      var compactOut = document.getElementById('compactTargetOut');
      var projOut = document.getElementById('projectedUsd');
      var recOut = document.getElementById('reclaimedUsd');

      function fmtUsd(v) {
        if (v >= 10) return '$' + v.toFixed(2);
        return '$' + v.toFixed(4);
      }

      function sync() {
        var flashPct = Number(flashEl.value) || 0;
        var idx = Number(compactEl.value) || 0;
        var pt = curve[idx] || curve[0];
        var saved = pt.compactionSavingsUsd + (flashPct / 100) * pt.residualReadOnlyFlashMaxUsd;
        if (saved > actual) saved = actual;
        if (saved < 0) saved = 0;
        var projected = Math.max(0, actual - saved);
        flashOut.textContent = flashPct + '%%';
        compactOut.textContent = pt.label;
        projOut.textContent = fmtUsd(projected);
        recOut.textContent = fmtUsd(saved);
      }

      flashEl.addEventListener('input', sync);
      compactEl.addEventListener('input', sync);
      sync();
    })();
  </script>
</body>
</html>`,
		titleEsc,
		branchPill,
		modelEsc,
		gradeEsc,
		formatWidgetUSD(wm.ActualCostUSD),
		html.EscapeString(subMeta),
		formatWidgetTokens(wm.LatestContextTokens),
		wm.ContextFillPct,
		formatWidgetTokens(wm.PeakContextTokens),
		html.EscapeString(warmStr),
		wm.OverallCacheHitPct,
		formatWidgetUSD(wm.CacheSavingsUSD),
		formatWidgetUSD(wm.WasteUSD),
		formatWidgetUSD(initProjected),
		formatWidgetUSD(initSaved),
		wm.DefaultFlashRoutePct,
		wm.DefaultFlashRoutePct,
		html.EscapeString(initPt.Label),
		defaultIdx,
		wm.ActualCostUSD,
		safeCurveJSON,
	)
}
