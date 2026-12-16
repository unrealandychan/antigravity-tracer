// SPDX-License-Identifier: Apache-2.0

package pricing

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/meta"
)

const LongContextThresholdTokens = 200_000

const (
	ConfidenceExact         = "exact"
	ConfidenceEstimatedAuto = "estimated_auto"
)

var (
	openaiReasoningRe = regexp.MustCompile(`(^|[-_./])o[134]($|[-_./])`)
	liteTokenRe       = regexp.MustCompile(`(^|[-_./])(lite|mini|nano)($|[-_./])`)
)

type Tier struct {
	ID                 string  `json:"id,omitempty"`
	Label              string  `json:"label,omitempty"`
	InputPer1M         float64 `json:"inputPer1M"`
	CacheReadPer1M     float64 `json:"cacheReadPer1M"`
	OutputPer1M        float64 `json:"outputPer1M"`
	LongInputPer1M     float64 `json:"longInputPer1M"`
	LongCacheReadPer1M float64 `json:"longCacheReadPer1M"`
	LongOutputPer1M    float64 `json:"longOutputPer1M"`
}

type Config struct {
	Currency                   string          `json:"currency"`
	LongContextThresholdTokens int             `json:"longContextThresholdTokens"`
	HasOverrides               bool            `json:"hasOverrides"`
	UpdatedAt                  *string         `json:"updatedAt"`
	Tiers                      map[string]Tier `json:"tiers"`
}

type Rates struct {
	InRate    float64 `json:"inRate"`
	CacheRate float64 `json:"cacheRate"`
	OutRate   float64 `json:"outRate"`
}

type PricedGeneration struct {
	TierID                     string  `json:"tierId"`
	TierLabel                  string  `json:"tierLabel"`
	PricingConfidence          string  `json:"pricingConfidence,omitempty"`
	IsLongContext              bool    `json:"isLongContext"`
	HasLongContextSurcharge    bool    `json:"hasLongContextSurcharge"`
	Rates                      Rates   `json:"rates"`
	UncachedInputCostUSD       float64 `json:"uncachedInputCostUsd"`
	CacheReadCostUSD           float64 `json:"cacheReadCostUsd"`
	OutputCostUSD              float64 `json:"outputCostUsd"`
	ActualCostUSD              float64 `json:"actualCostUsd"`
	ListBaselineCostUSD        float64 `json:"listBaselineCostUsd"`
	CacheSavingsUSD            float64 `json:"cacheSavingsUsd"`
	CacheSavingsPct            float64 `json:"cacheSavingsPct"`
	IdealWarmCostUSD           float64 `json:"idealWarmCostUsd"`
	FlashCounterfactualUSD     float64 `json:"flashCounterfactualUsd"`
	ProCounterfactualUSD       float64 `json:"proCounterfactualUsd"`
	RawActualCostUSD           float64 `json:"-"`
	RawListBaselineCostUSD     float64 `json:"-"`
	RawCacheSavingsUSD         float64 `json:"-"`
	RawFlashCounterfactualUSD  float64 `json:"-"`
	RawProCounterfactualUSD    float64 `json:"-"`
}

const (
	TierIdxFlashLite      = 0
	TierIdxFlash          = 1
	TierIdxBalancedMedium = 2
	TierIdxPro            = 3
)

type TokenBucket struct {
	Generations   int32 `json:"g,omitempty"`
	UncachedInput int64 `json:"u,omitempty"`
	CacheRead     int64 `json:"c,omitempty"`
	Output        int64 `json:"o,omitempty"`
}

type PricedPortfolio struct {
	ActualCostUSD        float64
	ListBaselineCostUSD  float64
	CacheSavingsUSD      float64
	CacheSavingsPct      float64
	IsoFlashCostUSD      float64
	IsoProCostUSD        float64
	TotalNewInputTokens  int64
	TotalCacheReadTokens int64
	TotalPromptTokens    int64
	TotalOutputTokens    int64
	Generations          int
}

func DefaultTiers() map[string]Tier {
	return map[string]Tier{
		"flash-lite": {
			ID:                 "flash-lite",
			Label:              "Flash-Lite / Mini Tier",
			InputPer1M:         0.1,
			CacheReadPer1M:     0.025,
			OutputPer1M:        0.4,
			LongInputPer1M:     0.1,
			LongCacheReadPer1M: 0.025,
			LongOutputPer1M:    0.4,
		},
		"flash": {
			ID:                 "flash",
			Label:              "Flash Tier (Default / Auto)",
			InputPer1M:         0.3,
			CacheReadPer1M:     0.075,
			OutputPer1M:        2.5,
			LongInputPer1M:     0.3,
			LongCacheReadPer1M: 0.075,
			LongOutputPer1M:    2.5,
		},
		"balanced-medium": {
			ID:                 "balanced-medium",
			Label:              "Balanced / Medium Tier",
			InputPer1M:         0.6,
			CacheReadPer1M:     0.15,
			OutputPer1M:        3.5,
			LongInputPer1M:     1.2,
			LongCacheReadPer1M: 0.3,
			LongOutputPer1M:    7.0,
		},
		"pro": {
			ID:                 "pro",
			Label:              "Pro / Frontier Tier",
			InputPer1M:         1.25,
			CacheReadPer1M:     0.3125,
			OutputPer1M:        10.0,
			LongInputPer1M:     2.5,
			LongCacheReadPer1M: 0.625,
			LongOutputPer1M:    15.0,
		},
	}
}

func RoundUSD(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1_000_000) / 1_000_000
}

func Round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

// classifyModelWithConfidence deterministically maps model names (including Gemini 4/3/2.5,
// effort-suffixed models like gemini-3.8-flash-medium / gemini-4-neon-high, Claude, and GPT)
// to one of the 4 rate tiers and reports whether the classification is exact or estimated_auto.
func classifyModelWithConfidence(modelName string) (string, bool) {
	raw := strings.ToLower(strings.TrimSpace(modelName))
	if raw == "" || raw == "auto" || raw == "inherit" || raw == "none" {
		return "flash", true
	}
	// 1. Flash-Lite / Mini / Nano (use token boundaries so "gemini" never matches "mini"!)
	if strings.Contains(raw, "flash-lite") || strings.Contains(raw, "flash_lite") || liteTokenRe.MatchString(raw) {
		return "flash-lite", false
	}
	// 2. Flash / Haiku (must precede effort-suffix check like "-medium")
	if strings.Contains(raw, "flash") || strings.Contains(raw, "haiku") {
		return "flash", false
	}
	// 3. Explicit Balanced tier
	if strings.Contains(raw, "balanced") {
		return "balanced-medium", false
	}
	// 4. Pro / Ultra / Neon / Frontier / Claude Opus & Sonnet / GPT frontier & reasoning
	if strings.Contains(raw, "pro") || strings.Contains(raw, "ultra") ||
		strings.Contains(raw, "neon") || strings.Contains(raw, "frontier") ||
		strings.Contains(raw, "opus") || strings.Contains(raw, "sonnet") ||
		strings.Contains(raw, "gpt-5") || strings.Contains(raw, "gpt-4o") ||
		openaiReasoningRe.MatchString(raw) {
		return "pro", false
	}
	// 5. Generic Medium tier (when not already matched as flash or pro/neon)
	if strings.Contains(raw, "medium") {
		return "balanced-medium", false
	}
	// 6. Unknown / unrecognized model string: fall back to Flash floor transparently
	return "flash", true
}

func IsEstimatedModelTier(modelName string) bool {
	_, isEstimated := classifyModelWithConfidence(modelName)
	return isEstimated
}

func TierIndex(tierID string) int {
	switch strings.ToLower(strings.TrimSpace(tierID)) {
	case "flash-lite":
		return TierIdxFlashLite
	case "flash":
		return TierIdxFlash
	case "balanced-medium":
		return TierIdxBalancedMedium
	case "pro":
		return TierIdxPro
	default:
		switch ClassifyModelTier(tierID) {
		case "flash-lite":
			return TierIdxFlashLite
		case "balanced-medium":
			return TierIdxBalancedMedium
		case "pro":
			return TierIdxPro
		default:
			return TierIdxFlash
		}
	}
}

func TierIDFromIndex(idx int) string {
	switch idx {
	case TierIdxFlashLite:
		return "flash-lite"
	case TierIdxFlash:
		return "flash"
	case TierIdxBalancedMedium:
		return "balanced-medium"
	case TierIdxPro:
		return "pro"
	default:
		return "flash"
	}
}

func ClassifyModelTier(modelName string) string {
	tierID, _ := classifyModelWithConfidence(modelName)
	return tierID
}

// TierHasLongContextSurcharge reports whether a tier's live rates jump above 200K tokens.
func TierHasLongContextSurcharge(tier Tier) bool {
	return tier.LongInputPer1M > tier.InputPer1M ||
		tier.LongCacheReadPer1M > tier.CacheReadPer1M ||
		tier.LongOutputPer1M > tier.OutputPer1M
}

func LoadConfig(dataDir string) Config {
	tiers := DefaultTiers()
	currency := "USD"
	var updatedAt *string
	hasOverrides := false

	if dataDir != "" {
		cfgPath := filepath.Join(dataDir, "pricing.json")
		if raw, err := os.ReadFile(cfgPath); err == nil {
			var parsed struct {
				Currency  string                         `json:"currency"`
				UpdatedAt *string                        `json:"updatedAt"`
				Tiers     map[string]map[string]*float64 `json:"tiers"`
			}
			if json.Unmarshal(raw, &parsed) == nil {
				for tierID, ov := range parsed.Tiers {
					t, ok := tiers[tierID]
					if !ok || ov == nil {
						continue
					}
					apply := func(k string, dst *float64) {
						if val, exists := ov[k]; exists && val != nil && *val >= 0 && !math.IsNaN(*val) {
							*dst = *val
							hasOverrides = true
						}
					}
					apply("inputPer1M", &t.InputPer1M)
					apply("cacheReadPer1M", &t.CacheReadPer1M)
					apply("outputPer1M", &t.OutputPer1M)
					apply("longInputPer1M", &t.LongInputPer1M)
					apply("longCacheReadPer1M", &t.LongCacheReadPer1M)
					apply("longOutputPer1M", &t.LongOutputPer1M)
					tiers[tierID] = t
				}
				if c := strings.ToUpper(strings.TrimSpace(parsed.Currency)); c != "" {
					if len(c) > 6 {
						c = c[:6]
					}
					currency = c
				}
				updatedAt = parsed.UpdatedAt
			}
		}
	}

	return Config{
		Currency:                   currency,
		LongContextThresholdTokens: LongContextThresholdTokens,
		HasOverrides:               hasOverrides,
		UpdatedAt:                  updatedAt,
		Tiers:                      tiers,
	}
}

type SavePayload struct {
	Reset    bool                           `json:"reset"`
	Currency string                         `json:"currency"`
	Tiers    map[string]map[string]*float64 `json:"tiers"`
}

func SaveConfig(dataDir string, payload SavePayload) (Config, error) {
	if _, err := meta.EnsureDataDir(dataDir); err != nil {
		return Config{}, err
	}
	cfgPath := filepath.Join(dataDir, "pricing.json")
	if payload.Reset {
		_ = os.Remove(cfgPath)
		return LoadConfig(dataDir), nil
	}

	current := LoadConfig(dataDir)
	nextTiers := make(map[string]map[string]float64, len(current.Tiers))
	for tierID, base := range current.Tiers {
		inc := payload.Tiers[tierID]
		sanitize := func(k string, fallback float64) (float64, bool) {
			if inc != nil {
				if v, ok := inc[k]; ok && v != nil && *v >= 0 && !math.IsNaN(*v) {
					return RoundUSD(*v), true
				}
			}
			return fallback, false
		}
		inPer1M, hasIn := sanitize("inputPer1M", base.InputPer1M)
		cachePer1M, hasCache := sanitize("cacheReadPer1M", base.CacheReadPer1M)
		outPer1M, hasOut := sanitize("outputPer1M", base.OutputPer1M)

		longInFallback := base.LongInputPer1M
		if hasIn && (inc == nil || inc["longInputPer1M"] == nil) {
			longInFallback = inPer1M
		}
		longCacheFallback := base.LongCacheReadPer1M
		if hasCache && (inc == nil || inc["longCacheReadPer1M"] == nil) {
			longCacheFallback = cachePer1M
		}
		longOutFallback := base.LongOutputPer1M
		if hasOut && (inc == nil || inc["longOutputPer1M"] == nil) {
			longOutFallback = outPer1M
		}

		longIn, _ := sanitize("longInputPer1M", longInFallback)
		longCache, _ := sanitize("longCacheReadPer1M", longCacheFallback)
		longOut, _ := sanitize("longOutputPer1M", longOutFallback)

		nextTiers[tierID] = map[string]float64{
			"inputPer1M":         inPer1M,
			"cacheReadPer1M":     cachePer1M,
			"outputPer1M":        outPer1M,
			"longInputPer1M":     longIn,
			"longCacheReadPer1M": longCache,
			"longOutputPer1M":    longOut,
		}
	}

	currency := strings.ToUpper(strings.TrimSpace(payload.Currency))
	if currency == "" {
		currency = "USD"
	} else if len(currency) > 6 {
		currency = currency[:6]
	}

	saved := map[string]any{
		"currency":  currency,
		"updatedAt": time.Now().UTC().Format(time.RFC3339Nano),
		"tiers":     nextTiers,
	}
	b, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return Config{}, err
	}
	if err := meta.AtomicWriteFile(cfgPath, b, 0o600); err != nil {
		return Config{}, err
	}
	return LoadConfig(dataDir), nil
}

func priceAtTierRaw(tier Tier, inputTokens, cacheReadTokens, outputTokens int64) float64 {
	promptTokens := inputTokens + cacheReadTokens
	isLong := promptTokens > LongContextThresholdTokens
	inRate, cacheRate, outRate := tierRatesForContext(tier, isLong)
	return (float64(inputTokens)/1_000_000.0)*inRate +
		(float64(cacheReadTokens)/1_000_000.0)*cacheRate +
		(float64(outputTokens)/1_000_000.0)*outRate
}

// PriceAtTier computes exact USD cost for a single generation if priced under a specific reference tier (e.g. "flash" or "pro").
func PriceAtTier(tier Tier, inputTokens, cacheReadTokens, outputTokens int64) float64 {
	return RoundUSD(priceAtTierRaw(tier, inputTokens, cacheReadTokens, outputTokens))
}

func PriceGeneration(modelName string, inputTokens, cacheReadTokens, outputTokens int64, cfg *Config) PricedGeneration {
	var tiers map[string]Tier
	if cfg != nil && len(cfg.Tiers) > 0 {
		tiers = cfg.Tiers
	} else {
		tiers = DefaultTiers()
	}

	tierID, isEstimated := classifyModelWithConfidence(modelName)
	tier, ok := tiers[tierID]
	if !ok {
		tier = tiers["flash"]
	}
	promptTokens := inputTokens + cacheReadTokens
	isLong := promptTokens > LongContextThresholdTokens
	hasSurcharge := isLong && TierHasLongContextSurcharge(tier)

	inRate, cacheRate, outRate := tierRatesForContext(tier, isLong)

	uncachedInCost := (float64(inputTokens) / 1_000_000.0) * inRate
	cacheReadCost := (float64(cacheReadTokens) / 1_000_000.0) * cacheRate
	outCost := (float64(outputTokens) / 1_000_000.0) * outRate

	actual := uncachedInCost + cacheReadCost + outCost
	listBase := (float64(promptTokens)/1_000_000.0)*inRate + outCost
	savings := math.Max(0, listBase-actual)
	savingsPct := 0.0
	if listBase > 0 {
		savingsPct = (savings / listBase) * 100.0
	}

	warmTargetCached := float64(promptTokens) * 0.88
	warmTargetNew := float64(promptTokens) * 0.12
	idealWarm := (warmTargetNew/1_000_000.0)*inRate + (warmTargetCached/1_000_000.0)*cacheRate + outCost

	flashTier := tiers["flash"]
	proTier := tiers["pro"]
	rawFlash := priceAtTierRaw(flashTier, inputTokens, cacheReadTokens, outputTokens)
	rawPro := priceAtTierRaw(proTier, inputTokens, cacheReadTokens, outputTokens)

	pricingConf := ConfidenceExact
	if isEstimated {
		pricingConf = ConfidenceEstimatedAuto
	}

	return PricedGeneration{
		TierID:                    tierID,
		TierLabel:                 tier.Label,
		PricingConfidence:         pricingConf,
		IsLongContext:             isLong,
		HasLongContextSurcharge:   hasSurcharge,
		Rates:                     Rates{InRate: inRate, CacheRate: cacheRate, OutRate: outRate},
		UncachedInputCostUSD:      RoundUSD(uncachedInCost),
		CacheReadCostUSD:          RoundUSD(cacheReadCost),
		OutputCostUSD:             RoundUSD(outCost),
		ActualCostUSD:             RoundUSD(actual),
		ListBaselineCostUSD:       RoundUSD(listBase),
		CacheSavingsUSD:           RoundUSD(savings),
		CacheSavingsPct:           Round2(savingsPct),
		IdealWarmCostUSD:          RoundUSD(idealWarm),
		FlashCounterfactualUSD:    RoundUSD(rawFlash),
		ProCounterfactualUSD:      RoundUSD(rawPro),
		RawActualCostUSD:          actual,
		RawListBaselineCostUSD:    listBase,
		RawCacheSavingsUSD:        savings,
		RawFlashCounterfactualUSD: rawFlash,
		RawProCounterfactualUSD:   rawPro,
	}
}

func tierRatesForContext(tier Tier, isLong bool) (float64, float64, float64) {
	if isLong {
		return tier.LongInputPer1M, tier.LongCacheReadPer1M, tier.LongOutputPer1M
	}
	return tier.InputPer1M, tier.CacheReadPer1M, tier.OutputPer1M
}

func PriceTokenBuckets(buckets [4][2]TokenBucket, cfg *Config) PricedPortfolio {
	var tiers map[string]Tier
	if cfg != nil && len(cfg.Tiers) > 0 {
		tiers = cfg.Tiers
	} else {
		tiers = DefaultTiers()
	}

	flashTier := tiers["flash"]
	proTier := tiers["pro"]

	var (
		actual, listBase, isoFlash, isoPro float64
		totalNew, totalCache, totalOut     int64
		gens                               int
	)

	for tierIdx := 0; tierIdx < 4; tierIdx++ {
		tier, ok := tiers[TierIDFromIndex(tierIdx)]
		if !ok {
			tier = flashTier
		}
		for longIdx := 0; longIdx < 2; longIdx++ {
			b := buckets[tierIdx][longIdx]
			if b.Generations == 0 && b.UncachedInput == 0 && b.CacheRead == 0 && b.Output == 0 {
				continue
			}
			isLong := longIdx == 1
			inRate, cacheRate, outRate := tierRatesForContext(tier, isLong)
			fIn, fCache, fOut := tierRatesForContext(flashTier, isLong)
			pIn, pCache, pOut := tierRatesForContext(proTier, isLong)

			prompt := b.UncachedInput + b.CacheRead
			uM := float64(b.UncachedInput) / 1_000_000.0
			cM := float64(b.CacheRead) / 1_000_000.0
			pM := float64(prompt) / 1_000_000.0
			oM := float64(b.Output) / 1_000_000.0

			actual += uM*inRate + cM*cacheRate + oM*outRate
			listBase += pM*inRate + oM*outRate
			isoFlash += uM*fIn + cM*fCache + oM*fOut
			isoPro += uM*pIn + cM*pCache + oM*pOut

			totalNew += b.UncachedInput
			totalCache += b.CacheRead
			totalOut += b.Output
			gens += int(b.Generations)
		}
	}

	savings := math.Max(0, listBase-actual)
	savingsPct := 0.0
	if listBase > 0 {
		savingsPct = (savings / listBase) * 100.0
	}

	return PricedPortfolio{
		ActualCostUSD:        RoundUSD(actual),
		ListBaselineCostUSD:  RoundUSD(listBase),
		CacheSavingsUSD:      RoundUSD(savings),
		CacheSavingsPct:      Round2(savingsPct),
		IsoFlashCostUSD:      RoundUSD(isoFlash),
		IsoProCostUSD:        RoundUSD(isoPro),
		TotalNewInputTokens:  totalNew,
		TotalCacheReadTokens: totalCache,
		TotalPromptTokens:    totalNew + totalCache,
		TotalOutputTokens:    totalOut,
		Generations:          gens,
	}
}
