// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/analyzer"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

type TurnCurvePoint struct {
	Turn           int     `json:"turn"`
	CumActualUSD   float64 `json:"cumActualUsd"`
	CumIsoFlashUSD float64 `json:"cumIsoFlashUsd"`
	CumIsoProUSD   float64 `json:"cumIsoProUsd"`
	ContextTokens  int64   `json:"contextTokens"`
	CacheHitPct    float64 `json:"cacheHitPct"`
}

type SessionProfile struct {
	ConversationID            string           `json:"conversationId"`
	Title                     string           `json:"title"`
	BucketID                  string           `json:"bucketId"`
	BucketLabel               string           `json:"bucketLabel"`
	ActiveModel               string           `json:"activeModel"`
	ModelTier                 string           `json:"modelTier"`
	FinopsGrade               string           `json:"finopsGrade"`
	FinopsScore               int              `json:"finopsScore"`
	Generations               int              `json:"generations"`
	ParentGenerations         int              `json:"parentGenerations"`
	UserTurns                 int              `json:"userTurns"`
	ToolCalls                 int              `json:"toolCalls"`
	SubagentCount             int              `json:"subagentCount"`
	ActualCostUSD             float64          `json:"actualCostUsd"`
	CostPerTurnUSD            float64          `json:"costPerTurnUsd"`
	CostPerUserTurnUSD        float64          `json:"costPerUserTurnUsd"`
	CostPerToolCallUSD        float64          `json:"costPerToolCallUsd"`
	IsoFlashCostUSD           float64          `json:"isoFlashCostUsd"`
	IsoFlashCostPerTurnUSD    float64          `json:"isoFlashCostPerTurnUsd"`
	IsoProCostUSD             float64          `json:"isoProCostUsd"`
	IsoProCostPerTurnUSD      float64          `json:"isoProCostPerTurnUsd"`
	WarmCacheHitPct           *float64         `json:"warmCacheHitPct"`
	OverallCacheHitPct        float64          `json:"overallCacheHitPct"`
	AvoidableWasteUSD         float64          `json:"avoidableWasteUsd"`
	AvoidableWastePct         float64          `json:"avoidableWastePct"`
	CliffExposurePct          float64          `json:"cliffExposurePct"`
	SurchargeCliffPct         float64          `json:"surchargeCliffPct,omitempty"`
	ContextSlopeTokensPerTurn int64            `json:"contextSlopeTokensPerTurn"`
	PeakContextTokens         int64            `json:"peakContextTokens"`
	TurnCurve                 []TurnCurvePoint `json:"turnCurve"`
}

type CohortQuartileRef struct {
	IsoRefCostPerTurnUSD   float64 `json:"isoRefCostPerTurnUsd"`
	IsoFlashCostPerTurnUSD float64 `json:"isoFlashCostPerTurnUsd"`
	WarmCacheHitPct        float64 `json:"warmCacheHitPct"`
	AvoidableWastePct      float64 `json:"avoidableWastePct"`
}

type Deltas struct {
	ReferenceTier            string  `json:"referenceTier"`
	IsoRefCostPerTurnA       float64 `json:"isoRefCostPerTurnA"`
	IsoRefCostPerTurnB       float64 `json:"isoRefCostPerTurnB"`
	IsoCostPerTurnDiffPct    float64 `json:"isoCostPerTurnDiffPct"`
	ActualCostPerTurnDiffPct float64 `json:"actualCostPerTurnDiffPct"`
	CostPerUserTurnDiffPct   float64 `json:"costPerUserTurnDiffPct"`
	WarmCacheHitDiffPts      float64 `json:"warmCacheHitDiffPts"`
	AvoidableWasteDiffPts    float64 `json:"avoidableWasteDiffPts"`
	CliffExposureDiffPts     float64 `json:"cliffExposureDiffPts"`
	ContextSlopeDiffPct      float64 `json:"contextSlopeDiffPct"`
}

type Verdict struct {
	Status    string `json:"status"` // "more_efficient" | "on_par" | "less_efficient"
	BadgeText string `json:"badgeText"`
	Headline  string `json:"headline"`
	Detail    string `json:"detail"`
}

type CandidateItem struct {
	ConversationID string  `json:"conversationId"`
	Title          string  `json:"title"`
	BucketID       string  `json:"bucketId"`
	BucketLabel    string  `json:"bucketLabel"`
	ActiveModel    string  `json:"activeModel"`
	Generations    int     `json:"generations"`
	SubagentCount  int     `json:"subagentCount"`
	ActualCostUSD  float64 `json:"actualCostUsd"`
	Grade          string  `json:"grade"`
}

type Report struct {
	Mode               string             `json:"mode"`
	GeneratedAt        string             `json:"generatedAt"`
	BaselineKind       string             `json:"baselineKind"` // "cohort" | "session"
	BaselineID         string             `json:"baselineId"`
	CohortPeerCount    int                `json:"cohortPeerCount"`
	CohortFallbackUsed bool               `json:"cohortFallbackUsed"`
	SessionA           SessionProfile     `json:"sessionA"`
	Target             SessionProfile     `json:"target"`
	CohortTopQuartile  *CohortQuartileRef `json:"cohortTopQuartile,omitempty"`
	Deltas             Deltas             `json:"deltas"`
	Verdict            Verdict            `json:"verdict"`
	Candidates         []CandidateItem    `json:"candidates"`
}

type Options struct {
	SessionAID string
	Baseline   string // "" or "cohort" -> cohort median; otherwise specific conversationId
	Demo       bool
	DataDir    string
	PreferCwd  string
	Limit      int
}

func ClassifyBucket(generations, subagentCount int) (string, string) {
	if generations > 30 || subagentCount > 0 {
		return "deep_swarm", "Deep / Multi-Agent Swarm"
	}
	if generations <= 5 {
		return "quick", "Quick Task (<=5 turns)"
	}
	return "standard", "Standard Session (6-30 turns)"
}

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10.0) / 10.0
}

func pctDiff(a, b float64) float64 {
	if b <= 0.000001 {
		if a <= 0.000001 {
			return 0
		}
		return 100.0
	}
	return round1(((a - b) / b) * 100.0)
}

func medianFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := make([]float64, len(vals))
	copy(cp, vals)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2.0
}

func quantileFloat(vals []float64, q float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := make([]float64, len(vals))
	copy(cp, vals)
	sort.Float64s(cp)
	pos := q * float64(len(cp)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi || hi >= len(cp) {
		return cp[lo]
	}
	frac := pos - float64(lo)
	return cp[lo]*(1.0-frac) + cp[hi]*frac
}

func BuildProfileFromPulse(p models.SessionPulse) SessionProfile {
	s := p.Summary
	cid := "unknown"
	if p.ConversationID != nil && *p.ConversationID != "" {
		cid = *p.ConversationID
	}
	gens := s.Generations
	denomGens := math.Max(1.0, float64(gens))
	parentGens := s.ParentGenerations
	if parentGens <= 0 {
		parentGens = len(p.Turns)
	}
	denomUsers := math.Max(1.0, float64(s.UserTurns))
	denomTools := math.Max(1.0, float64(s.ToolCallCount))

	bucketID, bucketLabel := ClassifyBucket(gens, s.SubagentCount)

	isoFlash := s.IsoFlashCostUSD
	isoPro := s.IsoProCostUSD
	if isoFlash == 0 && s.ActualCostUSD > 0 && len(p.Turns) > 0 {
		for _, t := range p.Turns {
			isoFlash += t.IsoFlashCostUSD
			isoPro += t.IsoProCostUSD
		}
		isoFlash = pricing.RoundUSD(isoFlash)
		isoPro = pricing.RoundUSD(isoPro)
	}

	var warmPtr *float64
	if s.WarmCacheHitRate != nil {
		v := round1(*s.WarmCacheHitRate)
		warmPtr = &v
	} else if p.CacheInsights.WarmCacheHitRate != nil {
		v := round1(*p.CacheInsights.WarmCacheHitRate)
		warmPtr = &v
	}

	wasteUSD := pricing.RoundUSD(p.WasteLedger.ColdMissExtraCostUSD + p.WasteLedger.DuplicateReadCostUSD)
	wastePct := 0.0
	if s.ActualCostUSD > 0.00001 {
		wastePct = math.Min(100.0, round1((wasteUSD/s.ActualCostUSD)*100.0))
	}
	cliffPct := math.Min(100.0, round1((float64(p.CacheInsights.LongContextGenerations)/denomGens)*100.0))
	surchargeCliffPct := math.Min(100.0, round1((float64(p.CacheInsights.SurchargeLongContextGenerations)/denomGens)*100.0))
	slope := int64(math.Round(float64(s.TotalNewInputTokens) / denomGens))

	curve := make([]TurnCurvePoint, 0, len(p.Turns))
	var cumAct, cumFlash, cumPro float64
	for idx, t := range p.Turns {
		cumAct = pricing.RoundUSD(cumAct + t.ActualCostUSD)
		cumFlash = pricing.RoundUSD(cumFlash + t.IsoFlashCostUSD)
		cumPro = pricing.RoundUSD(cumPro + t.IsoProCostUSD)
		curve = append(curve, TurnCurvePoint{
			Turn:           idx + 1,
			CumActualUSD:   cumAct,
			CumIsoFlashUSD: cumFlash,
			CumIsoProUSD:   cumPro,
			ContextTokens:  t.PromptTokens,
			CacheHitPct:    round1(t.CacheHitRate),
		})
	}

	grade := p.Governance.Grade
	if grade == "" {
		grade = "B"
	}
	score := p.Governance.Score
	if score == 0 {
		score = 80
	}
	actMod := p.ActiveModel
	if actMod == "" {
		actMod = "auto"
	}

	return SessionProfile{
		ConversationID:            cid,
		Title:                     p.Title,
		BucketID:                  bucketID,
		BucketLabel:               bucketLabel,
		ActiveModel:               actMod,
		ModelTier:                 pricing.ClassifyModelTier(actMod),
		FinopsGrade:               grade,
		FinopsScore:               score,
		Generations:               gens,
		ParentGenerations:         parentGens,
		UserTurns:                 s.UserTurns,
		ToolCalls:                 s.ToolCallCount,
		SubagentCount:             s.SubagentCount,
		ActualCostUSD:             pricing.RoundUSD(s.ActualCostUSD),
		CostPerTurnUSD:            pricing.RoundUSD(s.ActualCostUSD / denomGens),
		CostPerUserTurnUSD:        pricing.RoundUSD(s.ActualCostUSD / denomUsers),
		CostPerToolCallUSD:        pricing.RoundUSD(s.ActualCostUSD / denomTools),
		IsoFlashCostUSD:           pricing.RoundUSD(isoFlash),
		IsoFlashCostPerTurnUSD:    pricing.RoundUSD(isoFlash / denomGens),
		IsoProCostUSD:             pricing.RoundUSD(isoPro),
		IsoProCostPerTurnUSD:      pricing.RoundUSD(isoPro / denomGens),
		WarmCacheHitPct:           warmPtr,
		OverallCacheHitPct:        round1(s.OverallCacheHitRate),
		AvoidableWasteUSD:         wasteUSD,
		AvoidableWastePct:         wastePct,
		CliffExposurePct:          cliffPct,
		SurchargeCliffPct:         surchargeCliffPct,
		ContextSlopeTokensPerTurn: slope,
		PeakContextTokens:         s.PeakContextTokens,
		TurnCurve:                 curve,
	}
}

func buildCohortMedianProfile(peers []SessionProfile, label string, bucketID, bucketLabel string, horizonTurns int, refTier string) (SessionProfile, CohortQuartileRef) {
	var (
		gens, pGens, uTurns, tools, subs []float64
		actCost, cpt, cpu, cptool        []float64
		isoF, isoFpt, isoP, isoPpt       []float64
		warmHits, ovHits                 []float64
		wasteUSD, wastePct, cliffPct     []float64
		surchargeCliffPct                []float64
		slopes, peaks, scores            []float64
	)

	for _, pr := range peers {
		gens = append(gens, float64(pr.Generations))
		pGens = append(pGens, float64(pr.ParentGenerations))
		uTurns = append(uTurns, float64(pr.UserTurns))
		tools = append(tools, float64(pr.ToolCalls))
		subs = append(subs, float64(pr.SubagentCount))
		actCost = append(actCost, pr.ActualCostUSD)
		cpt = append(cpt, pr.CostPerTurnUSD)
		cpu = append(cpu, pr.CostPerUserTurnUSD)
		cptool = append(cptool, pr.CostPerToolCallUSD)
		isoF = append(isoF, pr.IsoFlashCostUSD)
		isoFpt = append(isoFpt, pr.IsoFlashCostPerTurnUSD)
		isoP = append(isoP, pr.IsoProCostUSD)
		isoPpt = append(isoPpt, pr.IsoProCostPerTurnUSD)
		if pr.WarmCacheHitPct != nil {
			warmHits = append(warmHits, *pr.WarmCacheHitPct)
		}
		ovHits = append(ovHits, pr.OverallCacheHitPct)
		wasteUSD = append(wasteUSD, pr.AvoidableWasteUSD)
		wastePct = append(wastePct, pr.AvoidableWastePct)
		cliffPct = append(cliffPct, pr.CliffExposurePct)
		surchargeCliffPct = append(surchargeCliffPct, pr.SurchargeCliffPct)
		slopes = append(slopes, float64(pr.ContextSlopeTokensPerTurn))
		peaks = append(peaks, float64(pr.PeakContextTokens))
		scores = append(scores, float64(pr.FinopsScore))
	}

	medScore := int(math.Round(medianFloat(scores)))
	medGrade := "D"
	switch {
	case medScore >= 90:
		medGrade = "A"
	case medScore >= 80:
		medGrade = "B"
	case medScore >= 68:
		medGrade = "C"
	}

	var medWarmPtr *float64
	if len(warmHits) > 0 {
		w := round1(medianFloat(warmHits))
		medWarmPtr = &w
	}

	medPGens := int(math.Round(medianFloat(pGens)))
	curveLen := horizonTurns
	if medPGens > curveLen {
		curveLen = medPGens
	}
	if curveLen > 2000 {
		curveLen = 2000
	}
	if curveLen < 1 {
		curveLen = 1
	}

	curve := make([]TurnCurvePoint, 0, curveLen)
	var prevAct, prevFlash, prevPro float64
	for t := 1; t <= curveLen; t++ {
		var cAct, cFlash, cPro, cCtx, cHit []float64
		for _, pr := range peers {
			if len(pr.TurnCurve) == 0 {
				continue
			}
			if t <= len(pr.TurnCurve) {
				pt := pr.TurnCurve[t-1]
				cAct = append(cAct, pt.CumActualUSD)
				cFlash = append(cFlash, pt.CumIsoFlashUSD)
				cPro = append(cPro, pt.CumIsoProUSD)
				cCtx = append(cCtx, float64(pt.ContextTokens))
				cHit = append(cHit, pt.CacheHitPct)
			} else {
				// Project linearly using peer's average per-parent-turn increment so median curve stays smooth
				last := pr.TurnCurve[len(pr.TurnCurve)-1]
				n := float64(len(pr.TurnCurve))
				cAct = append(cAct, (last.CumActualUSD/n)*float64(t))
				cFlash = append(cFlash, (last.CumIsoFlashUSD/n)*float64(t))
				cPro = append(cPro, (last.CumIsoProUSD/n)*float64(t))
				cCtx = append(cCtx, float64(last.ContextTokens))
				cHit = append(cHit, last.CacheHitPct)
			}
		}
		mAct := pricing.RoundUSD(math.Max(prevAct, medianFloat(cAct)))
		mFlash := pricing.RoundUSD(math.Max(prevFlash, medianFloat(cFlash)))
		mPro := pricing.RoundUSD(math.Max(prevPro, medianFloat(cPro)))
		prevAct, prevFlash, prevPro = mAct, mFlash, mPro
		curve = append(curve, TurnCurvePoint{
			Turn:           t,
			CumActualUSD:   mAct,
			CumIsoFlashUSD: mFlash,
			CumIsoProUSD:   mPro,
			ContextTokens:  int64(math.Round(medianFloat(cCtx))),
			CacheHitPct:    round1(medianFloat(cHit)),
		})
	}

	topRef := pricing.RoundUSD(quantileFloat(isoFpt, 0.25))
	if refTier == "pro" {
		topRef = pricing.RoundUSD(quantileFloat(isoPpt, 0.25))
	}
	topWarm := 0.0
	if len(warmHits) > 0 {
		topWarm = round1(quantileFloat(warmHits, 0.75)) // higher cache hit is better!
	}
	qRef := CohortQuartileRef{
		IsoRefCostPerTurnUSD:   topRef,
		IsoFlashCostPerTurnUSD: pricing.RoundUSD(quantileFloat(isoFpt, 0.25)),
		WarmCacheHitPct:        topWarm,
		AvoidableWastePct:      round1(quantileFloat(wastePct, 0.25)),
	}

	return SessionProfile{
		ConversationID:            "cohort",
		Title:                     label,
		BucketID:                  bucketID,
		BucketLabel:               bucketLabel,
		ActiveModel:               "cohort-median",
		ModelTier:                 refTier,
		FinopsGrade:               medGrade,
		FinopsScore:               medScore,
		Generations:               int(math.Round(medianFloat(gens))),
		ParentGenerations:         medPGens,
		UserTurns:                 int(math.Round(medianFloat(uTurns))),
		ToolCalls:                 int(math.Round(medianFloat(tools))),
		SubagentCount:             int(math.Round(medianFloat(subs))),
		ActualCostUSD:             pricing.RoundUSD(medianFloat(actCost)),
		CostPerTurnUSD:            pricing.RoundUSD(medianFloat(cpt)),
		CostPerUserTurnUSD:        pricing.RoundUSD(medianFloat(cpu)),
		CostPerToolCallUSD:        pricing.RoundUSD(medianFloat(cptool)),
		IsoFlashCostUSD:           pricing.RoundUSD(medianFloat(isoF)),
		IsoFlashCostPerTurnUSD:    pricing.RoundUSD(medianFloat(isoFpt)),
		IsoProCostUSD:             pricing.RoundUSD(medianFloat(isoP)),
		IsoProCostPerTurnUSD:      pricing.RoundUSD(medianFloat(isoPpt)),
		WarmCacheHitPct:           medWarmPtr,
		OverallCacheHitPct:        round1(medianFloat(ovHits)),
		AvoidableWasteUSD:         pricing.RoundUSD(medianFloat(wasteUSD)),
		AvoidableWastePct:         round1(medianFloat(wastePct)),
		CliffExposurePct:          round1(medianFloat(cliffPct)),
		SurchargeCliffPct:         round1(medianFloat(surchargeCliffPct)),
		ContextSlopeTokensPerTurn: int64(math.Round(medianFloat(slopes))),
		PeakContextTokens:         int64(math.Round(medianFloat(peaks))),
		TurnCurve:                 curve,
	}, qRef
}

func chooseReferenceTier(a, b SessionProfile) string {
	if pricing.IsFrontierTier(a.ModelTier) || pricing.IsFrontierTier(b.ModelTier) || a.SurchargeCliffPct > 0 || b.SurchargeCliffPct > 0 {
		return "pro"
	}
	return "flash"
}

func computeDeltasAndVerdict(a, target SessionProfile, baselineKind string) (Deltas, Verdict) {
	refTier := chooseReferenceTier(a, target)
	isoA := a.IsoFlashCostPerTurnUSD
	isoB := target.IsoFlashCostPerTurnUSD
	if refTier == "pro" {
		isoA = a.IsoProCostPerTurnUSD
		isoB = target.IsoProCostPerTurnUSD
	}

	isoDiff := pctDiff(isoA, isoB)
	actDiff := pctDiff(a.CostPerTurnUSD, target.CostPerTurnUSD)
	userDiff := pctDiff(a.CostPerUserTurnUSD, target.CostPerUserTurnUSD)

	warmA := a.OverallCacheHitPct
	if a.WarmCacheHitPct != nil {
		warmA = *a.WarmCacheHitPct
	}
	warmB := target.OverallCacheHitPct
	if target.WarmCacheHitPct != nil {
		warmB = *target.WarmCacheHitPct
	}
	warmDiffPts := round1(warmA - warmB)
	wasteDiffPts := round1(a.AvoidableWastePct - target.AvoidableWastePct)
	cliffDiffPts := round1(a.CliffExposurePct - target.CliffExposurePct)
	slopeDiffPct := pctDiff(float64(a.ContextSlopeTokensPerTurn), float64(target.ContextSlopeTokensPerTurn))

	deltas := Deltas{
		ReferenceTier:            refTier,
		IsoRefCostPerTurnA:       isoA,
		IsoRefCostPerTurnB:       isoB,
		IsoCostPerTurnDiffPct:    isoDiff,
		ActualCostPerTurnDiffPct: actDiff,
		CostPerUserTurnDiffPct:   userDiff,
		WarmCacheHitDiffPts:      warmDiffPts,
		AvoidableWasteDiffPts:    wasteDiffPts,
		CliffExposureDiffPts:     cliffDiffPts,
		ContextSlopeDiffPct:      slopeDiffPct,
	}

	targetShort := "cohort"
	targetFull := "its cohort median"
	if baselineKind == "session" {
		targetShort = "Session B"
		targetFull = fmt.Sprintf("Session B (%s)", truncateLabel(target.Title, 36))
	}

	status := "on_par"
	if isoDiff <= -8.0 && wasteDiffPts <= 6.0 {
		status = "more_efficient"
	} else if isoDiff >= 8.0 || wasteDiffPts >= 10.0 {
		status = "less_efficient"
	}

	var badge string
	switch {
	case math.Abs(isoDiff) < 4.0 && status == "on_par":
		badge = fmt.Sprintf("On par vs. %s", targetShort)
	case isoDiff < 0:
		badge = fmt.Sprintf("%.0f%% iso-$/turn vs. %s", isoDiff, targetShort)
	default:
		badge = fmt.Sprintf("+%.0f%% iso-$/turn vs. %s", isoDiff, targetShort)
	}

	tierLabel := "Flash"
	if refTier == "pro" {
		tierLabel = "Frontier (Neon)"
	}

	var headline string
	switch status {
	case "more_efficient":
		headline = fmt.Sprintf("Session A is %.1f%% leaner per turn than %s on equalized %s pricing ($%.4f vs. $%.4f/turn).", math.Abs(isoDiff), targetFull, tierLabel, isoA, isoB)
	case "less_efficient":
		if isoDiff > 0 {
			headline = fmt.Sprintf("Session A uses +%.1f%% more normalized %s spend per turn than %s ($%.4f vs. $%.4f/turn).", isoDiff, tierLabel, targetFull, isoA, isoB)
		} else {
			headline = fmt.Sprintf("Session A carries +%.1f pts higher avoidable cache/read waste than %s (%.1f%% vs. %.1f%%).", wasteDiffPts, targetFull, a.AvoidableWastePct, target.AvoidableWastePct)
		}
	default:
		headline = fmt.Sprintf("Session A tracks within %.1f%% of %s on equalized %s pricing ($%.4f vs. $%.4f/turn).", math.Abs(isoDiff), targetFull, tierLabel, isoA, isoB)
	}

	// Build driver sentence separating model choice from prompt/cache hygiene
	var reasons []string
	if math.Abs(actDiff-isoDiff) >= 18.0 {
		if actDiff > isoDiff {
			reasons = append(reasons, fmt.Sprintf("raw $/turn looks higher (%+.0f%%) primarily due to running `%s` rather than worse context hygiene", actDiff, a.ActiveModel))
		} else {
			reasons = append(reasons, fmt.Sprintf("routing to `%s` cut actual $/turn (%+.0f%%) beyond prompt-size differences alone", a.ActiveModel, actDiff))
		}
	}
	if math.Abs(warmDiffPts) >= 4.0 {
		if warmDiffPts > 0 {
			reasons = append(reasons, fmt.Sprintf("warm prefix caching improved by +%.1f pts (%.1f%% vs. %.1f%%)", warmDiffPts, warmA, warmB))
		} else {
			reasons = append(reasons, fmt.Sprintf("warm prefix caching trailed by %.1f pts (%.1f%% vs. %.1f%%)", math.Abs(warmDiffPts), warmA, warmB))
		}
	}
	if math.Abs(wasteDiffPts) >= 4.0 {
		if wasteDiffPts > 0 {
			reasons = append(reasons, fmt.Sprintf("avoidable cold-miss/duplicate-read waste rose to %.1f%% of spend", a.AvoidableWastePct))
		} else {
			reasons = append(reasons, fmt.Sprintf("avoidable waste stayed low at %.1f%% of spend", a.AvoidableWastePct))
		}
	}
	if a.SurchargeCliffPct > 0 && round1(a.SurchargeCliffPct-target.SurchargeCliffPct) >= 5.0 {
		reasons = append(reasons, fmt.Sprintf("%.0f%% of turns crossed the 200K 1.5x-2x surcharge cliff", a.SurchargeCliffPct))
	} else if cliffDiffPts >= 5.0 {
		if a.SurchargeCliffPct > 0 {
			reasons = append(reasons, fmt.Sprintf("%.0f%% of turns exceeded 200K tokens (%.0f%% paid the 1.5x-2x Pro surcharge)", a.CliffExposurePct, a.SurchargeCliffPct))
		} else {
			reasons = append(reasons, fmt.Sprintf("%.0f%% of turns crossed the 200K context-rot guide (flat-priced to 1M)", a.CliffExposurePct))
		}
	} else if math.Abs(slopeDiffPct) >= 15.0 {
		if slopeDiffPct < 0 {
			reasons = append(reasons, fmt.Sprintf("context growth slope was %.0f%% gentler (%d new tok/turn)", math.Abs(slopeDiffPct), a.ContextSlopeTokensPerTurn))
		} else {
			reasons = append(reasons, fmt.Sprintf("context grew +%.0f%% faster (%d new tok/turn)", slopeDiffPct, a.ContextSlopeTokensPerTurn))
		}
	}

	detail := "Warm cache hit rate, avoidable waste, and context growth per turn are all closely aligned."
	if len(reasons) > 0 {
		joined := strings.Join(reasons, "; ")
		detail = strings.ToUpper(joined[:1]) + joined[1:] + "."
	}

	return deltas, Verdict{
		Status:    status,
		BadgeText: badge,
		Headline:  headline,
		Detail:    detail,
	}
}

func truncateLabel(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max-3]) + "..."
}

func downsampleTurnCurve(curve []TurnCurvePoint, maxPoints int) []TurnCurvePoint {
	if maxPoints < 2 || len(curve) <= maxPoints {
		return curve
	}
	out := make([]TurnCurvePoint, 0, maxPoints)
	lastIdx := len(curve) - 1
	prevPicked := -1
	for i := 0; i < maxPoints; i++ {
		idx := int(math.Round((float64(i) / float64(maxPoints-1)) * float64(lastIdx)))
		if idx <= prevPicked {
			idx = prevPicked + 1
		}
		if idx > lastIdx {
			idx = lastIdx
		}
		out = append(out, curve[idx])
		prevPicked = idx
		if idx == lastIdx {
			break
		}
	}
	return out
}

func buildDemoPeerProfiles(dataDir string) []SessionProfile {
	pCfg := pricing.LoadConfig(dataDir)
	makeSynthetic := func(id, title, model string, grade string, score int, uTurns, tools, subs int, wasteUSD float64, longTurns int, raw [][3]int64) SessionProfile {
		var cumAct, cumFlash, cumPro float64
		var totIn, totCache, totOut, warmIn, warmCache, peak int64
		curve := make([]TurnCurvePoint, 0, len(raw))
		for idx, tok := range raw {
			inT, cacheT, outT := tok[0], tok[1], tok[2]
			prompt := inT + cacheT
			if prompt > peak {
				peak = prompt
			}
			if idx > 0 {
				warmIn += inT
				warmCache += cacheT
			}
			totIn += inT
			totCache += cacheT
			totOut += outT
			pr := pricing.PriceGeneration(model, inT, cacheT, outT, &pCfg)
			cumAct = pricing.RoundUSD(cumAct + pr.ActualCostUSD)
			cumFlash = pricing.RoundUSD(cumFlash + pr.FlashCounterfactualUSD)
			cumPro = pricing.RoundUSD(cumPro + pr.ProCounterfactualUSD)
			hit := 0.0
			if prompt > 0 {
				hit = round1((float64(cacheT) / float64(prompt)) * 100.0)
			}
			curve = append(curve, TurnCurvePoint{
				Turn:           idx + 1,
				CumActualUSD:   cumAct,
				CumIsoFlashUSD: cumFlash,
				CumIsoProUSD:   cumPro,
				ContextTokens:  prompt,
				CacheHitPct:    hit,
			})
		}
		gens := len(raw) + subs*3
		bID, bLabel := ClassifyBucket(gens, subs)
		warmDenom := warmIn + warmCache
		var warmPtr *float64
		if warmDenom > 0 {
			w := round1((float64(warmCache) / float64(warmDenom)) * 100.0)
			warmPtr = &w
		}
		totPrompt := totIn + totCache
		ovHit := 0.0
		if totPrompt > 0 {
			ovHit = round1((float64(totCache) / float64(totPrompt)) * 100.0)
		}
		// Scale subagent overhead proportionally
		if subs > 0 {
			subIn := int64(subs * 6500)
			subCache := int64(subs * 18000)
			subOut := int64(subs * 950)
			subPr := pricing.PriceGeneration("gemini-3.8-flash", subIn, subCache, subOut, &pCfg)
			cumAct = pricing.RoundUSD(cumAct + subPr.ActualCostUSD)
			cumFlash = pricing.RoundUSD(cumFlash + subPr.FlashCounterfactualUSD)
			cumPro = pricing.RoundUSD(cumPro + subPr.ProCounterfactualUSD)
			totIn += subIn
		}
		dg := float64(gens)
		wastePct := 0.0
		if cumAct > 0 {
			wastePct = math.Min(100.0, round1((wasteUSD/cumAct)*100.0))
		}
		cliffPct := round1((float64(longTurns) / float64(len(raw))) * 100.0)
		return SessionProfile{
			ConversationID:            id,
			Title:                     title,
			BucketID:                  bID,
			BucketLabel:               bLabel,
			ActiveModel:               model,
			ModelTier:                 pricing.ClassifyModelTier(model),
			FinopsGrade:               grade,
			FinopsScore:               score,
			Generations:               gens,
			ParentGenerations:         len(raw),
			UserTurns:                 uTurns,
			ToolCalls:                 tools,
			SubagentCount:             subs,
			ActualCostUSD:             cumAct,
			CostPerTurnUSD:            pricing.RoundUSD(cumAct / dg),
			CostPerUserTurnUSD:        pricing.RoundUSD(cumAct / float64(uTurns)),
			CostPerToolCallUSD:        pricing.RoundUSD(cumAct / float64(tools)),
			IsoFlashCostUSD:           cumFlash,
			IsoFlashCostPerTurnUSD:    pricing.RoundUSD(cumFlash / dg),
			IsoProCostUSD:             cumPro,
			IsoProCostPerTurnUSD:      pricing.RoundUSD(cumPro / dg),
			WarmCacheHitPct:           warmPtr,
			OverallCacheHitPct:        ovHit,
			AvoidableWasteUSD:         wasteUSD,
			AvoidableWastePct:         wastePct,
			CliffExposurePct:          cliffPct,
			ContextSlopeTokensPerTurn: int64(math.Round(float64(totIn) / dg)),
			PeakContextTokens:         peak,
			TurnCurve:                 curve,
		}
	}

	return []SessionProfile{
		makeSynthetic(
			"demo-peer-clean-swarm",
			"Peer Benchmark: Warm-Cached Go Migration Swarm (Flash Subagents)",
			"gemini-3-pro", "A", 93, 4, 21, 2, 0.0021, 0,
			[][3]int64{
				{22000, 0, 540}, {3400, 22000, 480}, {2600, 25400, 620}, {2100, 28000, 590},
				{2800, 30100, 640}, {1900, 32900, 510}, {2200, 34800, 580}, {1600, 37000, 610},
			},
		),
		makeSynthetic(
			"demo-peer-bloated-swarm",
			"Peer Benchmark: Uncompacted Monorepo Audit (200K Cliff + Cold Resets)",
			"gemini-3-pro", "D", 61, 5, 31, 3, 0.0940, 2,
			[][3]int64{
				{38000, 0, 820}, {29000, 38000, 790}, {48000, 18000, 910}, {42000, 66000, 880},
				{54000, 108000, 960}, {39000, 162000, 1040}, {28000, 188000, 920}, {24000, 206000, 890},
			},
		),
		makeSynthetic(
			"demo-peer-moderate-swarm",
			"Peer Benchmark: OAuth Middleware Review & Subagent Security Pass",
			"gemini-4-balanced-medium", "B", 84, 4, 20, 2, 0.0195, 0,
			[][3]int64{
				{26000, 0, 590}, {5800, 26000, 530}, {4900, 31800, 710}, {19500, 14000, 660},
				{4100, 33500, 680}, {3600, 37600, 620}, {3100, 41200, 590}, {2500, 44300, 640},
			},
		),
		makeSynthetic(
			"demo-peer-flash-feature",
			"Standard Feature: REST Pagination Endpoint & Unit Tests",
			"gemini-3.8-flash", "A", 95, 3, 12, 0, 0.0008, 0,
			[][3]int64{
				{18500, 0, 460}, {2900, 18500, 520}, {2400, 21400, 490},
				{1900, 23800, 440}, {2100, 25700, 510}, {1400, 27800, 420},
			},
		),
	}
}

func CompareSessions(opts Options) Report {
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 35
	}
	baselineReq := strings.TrimSpace(opts.Baseline)
	if baselineReq == "" {
		baselineReq = "cohort"
	}

	var allProfiles []SessionProfile
	mode := "live"

	if opts.Demo {
		mode = "demo"
		demoPulse := analyzer.GetDemoTelemetry(dataDir, nil)
		allProfiles = append(allProfiles, BuildProfileFromPulse(demoPulse))
		allProfiles = append(allProfiles, buildDemoPeerProfiles(dataDir)...)
	} else {
		allConvMap := analyzer.DiscoverAllConversationsMap(analyzer.DiscoverOptions{DataDir: dataDir})
		var roots []*models.ConversationMeta
		for _, c := range allConvMap {
			if !c.IsSubagent {
				roots = append(roots, c)
			}
		}
		sort.Slice(roots, func(i, j int) bool {
			return roots[i].UpdatedAtMs > roots[j].UpdatedAtMs
		})
		if len(roots) > limit {
			roots = roots[:limit]
		}
		if len(roots) == 0 {
			mode = "demo"
			demoPulse := analyzer.GetDemoTelemetry(dataDir, nil)
			allProfiles = append(allProfiles, BuildProfileFromPulse(demoPulse))
			allProfiles = append(allProfiles, buildDemoPeerProfiles(dataDir)...)
		} else {
			// Resolve default Session A via GetSessionPulse (respecting PreferCwd!)
			activePulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
				ConversationID:       opts.SessionAID,
				DataDir:              dataDir,
				PreferCwd:            opts.PreferCwd,
				IncludeLiveProcesses: false,
				AllowDemoFallback:    false,
				AllConvMap:           allConvMap,
			})
			seen := make(map[string]bool)
			if activePulse.ConversationID != nil && *activePulse.ConversationID != "" {
				profA := BuildProfileFromPulse(activePulse)
				allProfiles = append(allProfiles, profA)
				seen[profA.ConversationID] = true
			}
			for _, r := range roots {
				if seen[r.ConversationID] {
					continue
				}
				p := analyzer.GetSessionPulse(analyzer.PulseOptions{
					ConversationID:       r.ConversationID,
					DataDir:              dataDir,
					IncludeLiveProcesses: false,
					AllowDemoFallback:    false,
					AllConvMap:           allConvMap,
				})
				if p.ConversationID != nil {
					allProfiles = append(allProfiles, BuildProfileFromPulse(p))
					seen[*p.ConversationID] = true
				}
			}
			if baselineReq != "cohort" && !seen[baselineReq] {
				if _, exists := allConvMap[baselineReq]; exists {
					p := analyzer.GetSessionPulse(analyzer.PulseOptions{
						ConversationID:       baselineReq,
						DataDir:              dataDir,
						IncludeLiveProcesses: false,
						AllowDemoFallback:    false,
						AllConvMap:           allConvMap,
					})
					if p.ConversationID != nil {
						allProfiles = append(allProfiles, BuildProfileFromPulse(p))
						seen[*p.ConversationID] = true
					}
				}
			}
		}
	}

	sessionA := allProfiles[0]
	if opts.SessionAID != "" {
		for _, pr := range allProfiles {
			if pr.ConversationID == opts.SessionAID {
				sessionA = pr
				break
			}
		}
	}

	candidates := make([]CandidateItem, 0, len(allProfiles))
	for _, pr := range allProfiles {
		candidates = append(candidates, CandidateItem{
			ConversationID: pr.ConversationID,
			Title:          pr.Title,
			BucketID:       pr.BucketID,
			BucketLabel:    pr.BucketLabel,
			ActiveModel:    pr.ActiveModel,
			Generations:    pr.Generations,
			SubagentCount:  pr.SubagentCount,
			ActualCostUSD:  pr.ActualCostUSD,
			Grade:          pr.FinopsGrade,
		})
	}

	// Build peer list (excluding Session A unless Session A is the sole session)
	var otherPeers []SessionProfile
	var sameBucketPeers []SessionProfile
	for _, pr := range allProfiles {
		if pr.ConversationID == sessionA.ConversationID {
			continue
		}
		otherPeers = append(otherPeers, pr)
		if pr.BucketID == sessionA.BucketID {
			sameBucketPeers = append(sameBucketPeers, pr)
		}
	}

	var target SessionProfile
	var topQuartile *CohortQuartileRef
	baselineKind := "cohort"
	baselineID := "cohort"
	cohortPeerCount := 0
	cohortFallbackUsed := false

	if baselineReq != "cohort" {
		for _, pr := range allProfiles {
			if pr.ConversationID == baselineReq {
				target = pr
				baselineKind = "session"
				baselineID = pr.ConversationID
				break
			}
		}
	}

	// Compute cohort pool (used for target when baselineKind=="cohort" AND for CohortTopQuartile reference)
	var cohortPool []SessionProfile
	var cohortLabel string
	if len(sameBucketPeers) >= 3 {
		cohortPool = sameBucketPeers
		cohortLabel = fmt.Sprintf("%s Median (n=%d)", sessionA.BucketLabel, len(sameBucketPeers))
	} else if len(otherPeers) > 0 {
		if len(sameBucketPeers) > 0 && len(otherPeers) == len(sameBucketPeers) {
			cohortPool = sameBucketPeers
			cohortLabel = fmt.Sprintf("%s Median (n=%d)", sessionA.BucketLabel, len(sameBucketPeers))
		} else {
			cohortPool = otherPeers
			cohortFallbackUsed = true
			cohortLabel = fmt.Sprintf("All Indexed Sessions Median (n=%d)", len(otherPeers))
		}
	} else {
		cohortPool = []SessionProfile{sessionA}
		cohortFallbackUsed = true
		cohortLabel = "Single-Session Self Baseline (n=1)"
	}
	cohortPeerCount = len(cohortPool)

	refHint := "flash"
	if pricing.IsFrontierTier(sessionA.ModelTier) || sessionA.SurchargeCliffPct > 0 {
		refHint = "pro"
	}
	cohortProfile, qRef := buildCohortMedianProfile(cohortPool, cohortLabel, sessionA.BucketID, sessionA.BucketLabel, len(sessionA.TurnCurve), refHint)
	topQuartile = &qRef

	if baselineKind == "cohort" {
		target = cohortProfile
	}

	deltas, verdict := computeDeltasAndVerdict(sessionA, target, baselineKind)
	sessionA.TurnCurve = downsampleTurnCurve(sessionA.TurnCurve, 80)
	target.TurnCurve = downsampleTurnCurve(target.TurnCurve, 80)

	return Report{
		Mode:               mode,
		GeneratedAt:        time.Now().UTC().Format(time.RFC3339Nano),
		BaselineKind:       baselineKind,
		BaselineID:         baselineID,
		CohortPeerCount:    cohortPeerCount,
		CohortFallbackUsed: cohortFallbackUsed,
		SessionA:           sessionA,
		Target:             target,
		CohortTopQuartile:  topQuartile,
		Deltas:             deltas,
		Verdict:            verdict,
		Candidates:         candidates,
	}
}
