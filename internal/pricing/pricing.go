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
	gemini3Re         = regexp.MustCompile(`gemini[-_ ]?3([._-][0-9]+)?`)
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
	TierIdxGemini4Carbon   = 0
	TierIdxGemini4Neon     = 1
	TierIdxGemini4Hydrogen = 2
	TierIdxGemini3Pro      = 3
	TierIdxGemini3Flash    = 4
	TierIdxClaudeSonnet    = 5
	TierIdxPro             = 6
	TierIdxFlash           = 7
	TierIdxFlashLite       = 8

	// Backward-compatible alias for balanced/medium callers.
	TierIdxBalancedMedium = TierIdxGemini4Hydrogen

	NumTiers = 9
)

type TokenBucket struct {
	Generations   int32 `json:"g,omitempty"`
	UncachedInput int64 `json:"u,omitempty"`
	CacheRead     int64 `json:"c,omitempty"`
	Output        int64 `json:"o,omitempty"`
}

type TierMatrix [NumTiers][2]TokenBucket
type TokenMatrix [NumTiers][2]int64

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

// OrderedTierIDs returns all rate-card tier IDs in Gemini 4.0-first display order.
func OrderedTierIDs() []string {
	return []string{
		"gemini-4-carbon",
		"gemini-4-neon",
		"gemini-4-hydrogen",
		"gemini-3-pro",
		"gemini-3-flash",
		"claude-sonnet",
		"pro",
		"flash",
		"flash-lite",
	}
}

func DefaultTiers() map[string]Tier {
	return map[string]Tier{
		"gemini-4-carbon": {
			ID:                 "gemini-4-carbon",
			Label:              "Gemini 4 Carbon / Argon / Opus 5.5",
			InputPer1M:         4.0,
			CacheReadPer1M:     0.2,
			OutputPer1M:        20.0,
			LongInputPer1M:     4.0,
			LongCacheReadPer1M: 0.2,
			LongOutputPer1M:    20.0,
		},
		"gemini-4-neon": {
			ID:                 "gemini-4-neon",
			Label:              "Gemini 4 Neon (Frontier)",
			InputPer1M:         3.0,
			CacheReadPer1M:     0.15,
			OutputPer1M:        15.0,
			LongInputPer1M:     3.0,
			LongCacheReadPer1M: 0.15,
			LongOutputPer1M:    15.0,
		},
		"gemini-4-hydrogen": {
			ID:                 "gemini-4-hydrogen",
			Label:              "Gemini 4 Hydrogen (Balanced)",
			InputPer1M:         1.5,
			CacheReadPer1M:     0.075,
			OutputPer1M:        7.5,
			LongInputPer1M:     1.5,
			LongCacheReadPer1M: 0.075,
			LongOutputPer1M:    7.5,
		},
		"gemini-3-pro": {
			ID:                 "gemini-3-pro",
			Label:              "Gemini 3.1 Pro",
			InputPer1M:         2.0,
			CacheReadPer1M:     0.2,
			OutputPer1M:        12.0,
			LongInputPer1M:     4.0,
			LongCacheReadPer1M: 0.4,
			LongOutputPer1M:    18.0,
		},
		"gemini-3-flash": {
			ID:                 "gemini-3-flash",
			Label:              "Gemini 3.x Flash (3.6–3.8)",
			InputPer1M:         0.75,
			CacheReadPer1M:     0.075,
			OutputPer1M:        3.75,
			LongInputPer1M:     0.75,
			LongCacheReadPer1M: 0.075,
			LongOutputPer1M:    3.75,
		},
		"claude-sonnet": {
			ID:                 "claude-sonnet",
			Label:              "Claude Sonnet 5.5",
			InputPer1M:         2.0,
			CacheReadPer1M:     0.1,
			OutputPer1M:        10.0,
			LongInputPer1M:     2.0,
			LongCacheReadPer1M: 0.1,
			LongOutputPer1M:    10.0,
		},
		"pro": {
			ID:                 "pro",
			Label:              "Gemini 2.5 Pro (Legacy)",
			InputPer1M:         1.25,
			CacheReadPer1M:     0.125,
			OutputPer1M:        10.0,
			LongInputPer1M:     2.5,
			LongCacheReadPer1M: 0.25,
			LongOutputPer1M:    15.0,
		},
		"flash": {
			ID:                 "flash",
			Label:              "Gemini 2.5 Flash (Legacy / Auto)",
			InputPer1M:         0.3,
			CacheReadPer1M:     0.03,
			OutputPer1M:        2.5,
			LongInputPer1M:     0.3,
			LongCacheReadPer1M: 0.03,
			LongOutputPer1M:    2.5,
		},
		"flash-lite": {
			ID:                 "flash-lite",
			Label:              "Flash-Lite / Mini",
			InputPer1M:         0.1,
			CacheReadPer1M:     0.01,
			OutputPer1M:        0.4,
			LongInputPer1M:     0.1,
			LongCacheReadPer1M: 0.01,
			LongOutputPer1M:    0.4,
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

// IsFlashTier reports whether a tier is a lightweight/Flash tier that should not be
// flagged for "downgrade to Flash" right-sizing recommendations.
func IsFlashTier(tierID string) bool {
	switch strings.ToLower(strings.TrimSpace(tierID)) {
	case "flash-lite", "flash", "gemini-3-flash":
		return true
	default:
		return false
	}
}

// IsFrontierTier reports whether a tier is above the Flash class (Hydrogen, Pro, Sonnet, Neon, Carbon).
func IsFrontierTier(tierID string) bool {
	return !IsFlashTier(tierID)
}

// FlashCounterfactualTier returns the Gemini 4.0-era Flash reference tier (Gemini 3.x Flash)
// used for right-size counterfactual comparisons.
func FlashCounterfactualTier(tiers map[string]Tier) Tier {
	if t, ok := tiers["gemini-3-flash"]; ok {
		return t
	}
	if t, ok := tiers["flash"]; ok {
		return t
	}
	return DefaultTiers()["gemini-3-flash"]
}

// FrontierCounterfactualTier returns the Gemini 4.0-era Frontier reference tier (Gemini 4 Neon)
// used for Iso-Model frontier comparisons.
func FrontierCounterfactualTier(tiers map[string]Tier) Tier {
	if t, ok := tiers["gemini-4-neon"]; ok {
		return t
	}
	if t, ok := tiers["pro"]; ok {
		return t
	}
	return DefaultTiers()["gemini-4-neon"]
}

// classifyModelWithConfidence deterministically maps model names (Gemini 4 Carbon/Argon/Neon/Hydrogen,
// Gemini 3.x Flash/Pro, Gemini 2.5, Claude 5.5, GPT, and effort-suffixed variants)
// to one of the 9 rate-card tiers and reports whether the classification is exact or estimated_auto.
func classifyModelWithConfidence(modelName string) (string, bool) {
	raw := strings.ToLower(strings.TrimSpace(modelName))
	if raw == "" || raw == "auto" || raw == "inherit" || raw == "none" {
		return "flash", true
	}
	// 1. Flash-Lite / Mini / Nano (use token boundaries so "gemini" never matches "mini"!)
	if strings.Contains(raw, "flash-lite") || strings.Contains(raw, "flash_lite") || liteTokenRe.MatchString(raw) {
		return "flash-lite", false
	}
	// 2. Gemini 4 explicit codenames (must precede effort-suffix checks like "-medium")
	if strings.Contains(raw, "carbon") || strings.Contains(raw, "argon") {
		return "gemini-4-carbon", false
	}
	if strings.Contains(raw, "neon") || strings.Contains(raw, "orchestrator") {
		return "gemini-4-neon", false
	}
	if strings.Contains(raw, "hydrogen") {
		return "gemini-4-hydrogen", false
	}
	// 3. Claude 5.5 / 4 / 3.5 families
	if strings.Contains(raw, "opus") {
		return "gemini-4-carbon", false
	}
	if strings.Contains(raw, "sonnet") {
		return "claude-sonnet", false
	}
	if strings.Contains(raw, "haiku") {
		return "flash", false
	}
	// 4. Gemini 3.x Flash & Pro (must precede generic flash/pro checks)
	if gemini3Re.MatchString(raw) {
		if strings.Contains(raw, "flash") {
			return "gemini-3-flash", false
		}
		if strings.Contains(raw, "pro") {
			return "gemini-3-pro", false
		}
	}
	// 5. Legacy / generic Flash
	if strings.Contains(raw, "flash") {
		return "flash", false
	}
	// 6. Explicit Balanced tier
	if strings.Contains(raw, "balanced") {
		return "gemini-4-hydrogen", false
	}
	// 7. Legacy / generic Pro
	if strings.Contains(raw, "pro") {
		return "pro", false
	}
	// 8. Ultra / Frontier / GPT reasoning
	if strings.Contains(raw, "ultra") {
		return "gemini-4-carbon", false
	}
	if strings.Contains(raw, "frontier") || strings.Contains(raw, "gpt-5") || strings.Contains(raw, "gpt-4o") || openaiReasoningRe.MatchString(raw) {
		return "gemini-4-neon", false
	}
	// 9. Generic Medium tier (when not already matched above)
	if strings.Contains(raw, "medium") {
		return "gemini-4-hydrogen", false
	}
	// 10. Unknown / unrecognized model string: fall back to Flash floor transparently
	return "flash", true
}

func IsEstimatedModelTier(modelName string) bool {
	_, isEstimated := classifyModelWithConfidence(modelName)
	return isEstimated
}

func TierIndex(tierID string) int {
	switch strings.ToLower(strings.TrimSpace(tierID)) {
	case "gemini-4-carbon":
		return TierIdxGemini4Carbon
	case "gemini-4-neon":
		return TierIdxGemini4Neon
	case "gemini-4-hydrogen", "balanced-medium":
		return TierIdxGemini4Hydrogen
	case "gemini-3-pro":
		return TierIdxGemini3Pro
	case "gemini-3-flash":
		return TierIdxGemini3Flash
	case "claude-sonnet":
		return TierIdxClaudeSonnet
	case "pro":
		return TierIdxPro
	case "flash":
		return TierIdxFlash
	case "flash-lite":
		return TierIdxFlashLite
	default:
		switch ClassifyModelTier(tierID) {
		case "gemini-4-carbon":
			return TierIdxGemini4Carbon
		case "gemini-4-neon":
			return TierIdxGemini4Neon
		case "gemini-4-hydrogen":
			return TierIdxGemini4Hydrogen
		case "gemini-3-pro":
			return TierIdxGemini3Pro
		case "gemini-3-flash":
			return TierIdxGemini3Flash
		case "claude-sonnet":
			return TierIdxClaudeSonnet
		case "pro":
			return TierIdxPro
		case "flash-lite":
			return TierIdxFlashLite
		default:
			return TierIdxFlash
		}
	}
}

func TierIDFromIndex(idx int) string {
	switch idx {
	case TierIdxGemini4Carbon:
		return "gemini-4-carbon"
	case TierIdxGemini4Neon:
		return "gemini-4-neon"
	case TierIdxGemini4Hydrogen:
		return "gemini-4-hydrogen"
	case TierIdxGemini3Pro:
		return "gemini-3-pro"
	case TierIdxGemini3Flash:
		return "gemini-3-flash"
	case TierIdxClaudeSonnet:
		return "claude-sonnet"
	case TierIdxPro:
		return "pro"
	case TierIdxFlash:
		return "flash"
	case TierIdxFlashLite:
		return "flash-lite"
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
					targetID := tierID
					if targetID == "balanced-medium" {
						if _, hasHyd := parsed.Tiers["gemini-4-hydrogen"]; hasHyd {
							continue
						}
						targetID = "gemini-4-hydrogen"
					}
					t, ok := tiers[targetID]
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
					tiers[targetID] = t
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
		if inc == nil && tierID == "gemini-4-hydrogen" {
			inc = payload.Tiers["balanced-medium"]
		}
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

// PriceAtTier computes exact USD cost for a single generation if priced under a specific reference tier.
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

	flashTier := FlashCounterfactualTier(tiers)
	frontierTier := FrontierCounterfactualTier(tiers)
	rawFlash := priceAtTierRaw(flashTier, inputTokens, cacheReadTokens, outputTokens)
	rawPro := priceAtTierRaw(frontierTier, inputTokens, cacheReadTokens, outputTokens)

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

func PriceTokenBuckets(buckets TierMatrix, cfg *Config) PricedPortfolio {
	var tiers map[string]Tier
	if cfg != nil && len(cfg.Tiers) > 0 {
		tiers = cfg.Tiers
	} else {
		tiers = DefaultTiers()
	}

	flashTier := FlashCounterfactualTier(tiers)
	frontierTier := FrontierCounterfactualTier(tiers)

	var (
		actual, listBase, isoFlash, isoPro float64
		totalNew, totalCache, totalOut     int64
		gens                               int
	)

	for tierIdx := 0; tierIdx < NumTiers; tierIdx++ {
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
			pIn, pCache, pOut := tierRatesForContext(frontierTier, isLong)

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
