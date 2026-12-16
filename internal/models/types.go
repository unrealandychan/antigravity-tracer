// SPDX-License-Identifier: Apache-2.0

package models

import "github.com/unrealandychan/antigravity-tracer/internal/pricing"

type HookEvent struct {
	TS               string   `json:"ts"`
	HookEventName    string   `json:"hookEventName"`
	EventLegacy      string   `json:"event,omitempty"`
	ConversationID   string   `json:"conversationId,omitempty"`
	TranscriptPath   string   `json:"transcriptPath,omitempty"`
	ModelName        string   `json:"modelName,omitempty"`
	Cwd              string   `json:"cwd,omitempty"`
	GitBranch        string   `json:"gitBranch,omitempty"`
	HeadSHA          string   `json:"headSha,omitempty"`
	ToolName         string   `json:"toolName,omitempty"`
	ToolCallID       string   `json:"toolCallId,omitempty"`
	HasError         bool     `json:"error,omitempty"`
	InitialNumSteps  *int     `json:"initialNumSteps,omitempty"`
	EndingNumSteps   *int     `json:"endingNumSteps,omitempty"`
	WorkspaceFolders []string `json:"workspaceFolders,omitempty"`
}

func (e HookEvent) EffectiveEventName() string {
	if e.HookEventName != "" {
		return e.HookEventName
	}
	return e.EventLegacy
}

type ConversationMeta struct {
	ConversationID       string   `json:"conversationId"`
	TranscriptPath       string   `json:"transcriptPath,omitempty"`
	ConvDir              string   `json:"convDir,omitempty"`
	Title                string   `json:"title"`
	UpdatedAtMs          int64    `json:"updatedAtMs,omitempty"`
	UpdatedAt            string   `json:"updatedAt"`
	SizeBytes            int64    `json:"sizeBytes,omitempty"`
	ModelName            string   `json:"modelName,omitempty"`
	Cwd                  *string  `json:"cwd"`
	GitBranch            string   `json:"gitBranch,omitempty"`
	HeadSHA              string   `json:"headSha,omitempty"`
	BranchSource         string   `json:"branchSource,omitempty"`
	IsSubagent           bool     `json:"isSubagent"`
	ParentConversationID string   `json:"parentConversationId,omitempty"`
	SpawnedChildIDs      []string `json:"spawnedChildIds,omitempty"`
}

type Summary struct {
	SessionCount                      int      `json:"sessionCount,omitempty"`
	Generations                       int      `json:"generations"`
	ParentGenerations                 int      `json:"parentGenerations"`
	SubagentGenerations               int      `json:"subagentGenerations"`
	UserTurns                         int      `json:"userTurns"`
	ToolCallCount                     int      `json:"toolCallCount"`
	ToolErrorCount                    int      `json:"toolErrorCount"`
	SubagentCount                     int      `json:"subagentCount"`
	CompactionCount                   int      `json:"compactionCount"`
	PricingConfidence                 string   `json:"pricingConfidence,omitempty"`
	EstimatedTurnCount                int      `json:"estimatedTurnCount,omitempty"`
	TotalNewInputTokens               int64    `json:"totalNewInputTokens"`
	TotalCacheReadTokens              int64    `json:"totalCacheReadTokens"`
	TotalPromptTokens                 int64    `json:"totalPromptTokens"`
	TotalOutputTokens                 int64    `json:"totalOutputTokens"`
	WarmNewInputTokens                int64    `json:"warmNewInputTokens"`
	WarmCacheReadTokens               int64    `json:"warmCacheReadTokens"`
	LatestContextTokens               int64    `json:"latestContextTokens"`
	PeakContextTokens                 int64    `json:"peakContextTokens"`
	MaxSubagentPeakContextTokens      int64    `json:"maxSubagentPeakContextTokens,omitempty"`
	TreePeakContextTokens             int64    `json:"treePeakContextTokens"`
	TreeLongContextGenerations        int      `json:"treeLongContextGenerations"`
	TreeSurchargeTurns                int      `json:"treeSurchargeTurns"`
	OverallCacheHitRate               float64  `json:"overallCacheHitRate"`
	WarmCacheHitRate                  *float64 `json:"warmCacheHitRate"`
	ActualCostUSD                     float64  `json:"actualCostUsd"`
	ParentCostUSD                     float64  `json:"parentCostUsd"`
	SubagentCostUSD                   float64  `json:"subagentCostUsd"`
	ParentCostSharePct                float64  `json:"parentCostSharePct"`
	SubagentCostSharePct              float64  `json:"subagentCostSharePct"`
	ListBaselineCostUSD               float64  `json:"listBaselineCostUsd"`
	CacheSavingsUSD                   float64  `json:"cacheSavingsUsd"`
	CacheSavingsPct                   float64  `json:"cacheSavingsPct"`
	FlashRightSizePotentialUSD        float64  `json:"flashRightSizePotentialUsd"`
	ReadOnlyFlashPotentialUSD         float64  `json:"readOnlyFlashPotentialUsd,omitempty"`
	SubagentReadOnlyFlashPotentialUSD float64  `json:"subagentReadOnlyFlashPotentialUsd,omitempty"`
	IsoFlashCostUSD                   float64  `json:"isoFlashCostUsd"`
	IsoProCostUSD                     float64  `json:"isoProCostUsd"`
}

type SubagentSummary struct {
	Count             int     `json:"count"`
	Generations       int     `json:"generations"`
	TotalPromptTokens int64   `json:"totalPromptTokens"`
	TotalOutputTokens int64   `json:"totalOutputTokens"`
	ActualCostUSD     float64 `json:"actualCostUsd"`
	CacheSavingsUSD   float64 `json:"cacheSavingsUsd"`
	IsoFlashCostUSD   float64 `json:"isoFlashCostUsd"`
	IsoProCostUSD     float64 `json:"isoProCostUsd"`
}

type Turn struct {
	GenerationIndex         int     `json:"generationIndex"`
	UserTurn                int     `json:"userTurn"`
	StepIndex               int     `json:"stepIndex"`
	CreatedAt               *string `json:"createdAt"`
	ModelName               string  `json:"modelName"`
	ModelTier               string  `json:"modelTier"`
	PricingConfidence       string  `json:"pricingConfidence,omitempty"`
	IsLongContext           bool    `json:"isLongContext"`
	HasLongContextSurcharge bool    `json:"hasLongContextSurcharge,omitempty"`
	IsReadOnlyExploration   bool    `json:"isReadOnlyExploration,omitempty"`
	InputTokens             int64   `json:"inputTokens"`
	CacheReadTokens         int64   `json:"cacheReadTokens"`
	OutputTokens            int64   `json:"outputTokens"`
	PromptTokens            int64   `json:"promptTokens"`
	CacheHitRate            float64 `json:"cacheHitRate"`
	ActualCostUSD           float64 `json:"actualCostUsd"`
	ListBaselineCostUSD     float64 `json:"listBaselineCostUsd"`
	CacheSavingsUSD         float64 `json:"cacheSavingsUsd"`
	CumulativeCostUSD       float64 `json:"cumulativeCostUsd"`
	IsoFlashCostUSD         float64 `json:"isoFlashCostUsd"`
	IsoProCostUSD           float64 `json:"isoProCostUsd"`
	Anomaly                 *string `json:"anomaly"`
	ToolCallCount           int     `json:"toolCallCount"`
	ThinkingChars           int     `json:"thinkingChars"`
}

type ContextCategory struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	Color    string  `json:"color"`
	Tokens   int64   `json:"tokens"`
	SharePct float64 `json:"sharePct"`
}

type ContextConsumer struct {
	Label          string  `json:"label"`
	Kind           string  `json:"kind"`
	Calls          int     `json:"calls"`
	Bytes          int64   `json:"bytes"`
	InjectedTokens int64   `json:"injectedTokens"`
	GenerationBorn int     `json:"generationBorn,omitempty"`
	CarryCostUSD   float64 `json:"carryCostUsd"`
}

type ContextAttribution struct {
	IsEstimated           bool              `json:"isEstimated"`
	Methodology           string            `json:"methodology,omitempty"`
	TotalAttributedTokens int64             `json:"totalAttributedTokens"`
	Categories            []ContextCategory `json:"categories"`
	TopConsumers          []ContextConsumer `json:"topConsumers"`
}

type ModelUsageRow struct {
	ModelName              string  `json:"modelName"`
	TierID                 string  `json:"tierId"`
	PricingConfidence      string  `json:"pricingConfidence"`
	Generations            int     `json:"generations"`
	LongContextGenerations int     `json:"longContextGenerations,omitempty"`
	InputTokens            int64   `json:"inputTokens"`
	CacheReadTokens        int64   `json:"cacheReadTokens"`
	PromptTokens           int64   `json:"promptTokens"`
	OutputTokens           int64   `json:"outputTokens"`
	RateCardCostUSD        float64 `json:"rateCardCostUsd"`
}

type ColdMissEvent struct {
	GenerationIndex int     `json:"generationIndex"`
	StepIndex       int     `json:"stepIndex"`
	Cause           string  `json:"cause"`
	PromptTokens    int64   `json:"promptTokens"`
	CacheHitRate    float64 `json:"cacheHitRate"`
	ExtraCostUSD    float64 `json:"extraCostUsd"`
}

type WasteLedger struct {
	TotalWasteUSD        float64         `json:"totalWasteUsd"`
	ColdMissCount        int             `json:"coldMissCount"`
	ColdMissExtraCostUSD float64         `json:"coldMissExtraCostUsd"`
	ColdMissEvents       []ColdMissEvent `json:"coldMissEvents,omitempty"`
	DuplicateReadCount   int             `json:"duplicateReadCount"`
	DuplicateReadTokens  int64           `json:"duplicateReadTokens,omitempty"`
	DuplicateReadCostUSD float64         `json:"duplicateReadCostUsd"`
}

type SkillUsage struct {
	SkillName       string  `json:"skillName"`
	Scope           string  `json:"scope"`
	ReadCount       int     `json:"readCount"`
	EntryReads      int     `json:"entryReads,omitempty"`
	RepeatReads     int     `json:"repeatReads,omitempty"`
	ReferenceReads  int     `json:"referenceReads,omitempty"`
	BytesRead       int64   `json:"bytesRead"`
	EntryBytes      int64   `json:"entryBytes,omitempty"`
	EstimatedTokens int64   `json:"estimatedTokens"`
	CarryCostUSD    float64 `json:"carryCostUsd,omitempty"`
	IsBloated       bool    `json:"isBloated"`
}

type SlashWorkflowUsage struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type SkillInsights struct {
	BaselineSystemTokens int64                `json:"baselineSystemTokens"`
	Skills               []SkillUsage         `json:"skills"`
	SlashWorkflows       []SlashWorkflowUsage `json:"slashWorkflows"`
}

type ToolInsights struct {
	ErrorRatePct            float64 `json:"errorRatePct"`
	TruncatedCount          int     `json:"truncatedCount"`
	MCPCallCount            int     `json:"mcpCallCount"`
	TruncatedExcessCarryUSD float64 `json:"truncatedExcessCarryUsd,omitempty"`
}

type CacheInsights struct {
	OverallCacheHitRate             float64        `json:"overallCacheHitRate"`
	WarmCacheHitRate                *float64       `json:"warmCacheHitRate"`
	ColdMissCount                   int            `json:"coldMissCount"`
	ColdMissByCause                 map[string]int `json:"coldMissByCause"`
	LongContextGenerations          int            `json:"longContextGenerations"`
	SurchargeLongContextGenerations int            `json:"surchargeLongContextGenerations,omitempty"`
	SurchargeExtraCostUSD           float64        `json:"surchargeExtraCostUsd,omitempty"`
}

type GovernancePillars struct {
	CacheEfficiency     int `json:"cacheEfficiency"`
	ContextHygiene      int `json:"contextHygiene"`
	ModelRouting        int `json:"modelRouting"`
	ToolSkillDiscipline int `json:"toolSkillDiscipline"`
}

type RecommendationEvidence struct {
	RuleID                 string             `json:"ruleId"`
	Scope                  string             `json:"scope"`
	PricingConfidence      string             `json:"pricingConfidence"`
	WaterfallStage         int                `json:"waterfallStage"`
	WaterfallSavingsUSD    float64            `json:"waterfallSavingsUsd"`
	ObservedMetrics        map[string]float64 `json:"observedMetrics"`
	AllowedControlSurfaces []string           `json:"allowedControlSurfaces"`
	QualityBoundary        string             `json:"qualityBoundary"`
	VerificationCheck      string             `json:"verificationCheck"`
}

type RubricDimensionResult struct {
	Dimension string `json:"dimension"`
	Passed    bool   `json:"passed"`
	Violation string `json:"violation,omitempty"`
}

type RubricVerdict struct {
	Passed     bool                    `json:"passed"`
	Score      int                     `json:"score"`
	MaxScore   int                     `json:"maxScore"`
	Dimensions []RubricDimensionResult `json:"dimensions"`
}

type Recommendation struct {
	ID                  string                  `json:"id"`
	Kind                string                  `json:"kind"`
	Priority            string                  `json:"priority"`
	Category            string                  `json:"category"`
	Title               string                  `json:"title"`
	Finding             string                  `json:"finding"`
	CorporateAction     string                  `json:"corporateAction"`
	EstimatedSavingsUSD float64                 `json:"estimatedSavingsUsd"`
	EstimatedSavingsPct float64                 `json:"estimatedSavingsPct"`
	Evidence            *RecommendationEvidence `json:"evidence,omitempty"`
}

type GovernanceReport struct {
	Score                         int               `json:"score"`
	Grade                         string            `json:"grade"`
	Pillars                       GovernancePillars `json:"pillars"`
	ExecutiveHeadline             string            `json:"executiveHeadline"`
	TotalOptimizationPotentialUSD float64           `json:"totalOptimizationPotentialUsd"`
	Recommendations               []Recommendation  `json:"recommendations"`
}

type ToolCall struct {
	Index           int     `json:"index"`
	GenerationIndex int     `json:"generationIndex"`
	StepIndex       int     `json:"stepIndex,omitempty"`
	Name            string  `json:"name"`
	Category        string  `json:"category,omitempty"`
	MCPServer       *string `json:"mcpServer,omitempty"`
	Target          string  `json:"target"`
	Status          string  `json:"status"`
	StartedAt       *string `json:"startedAt,omitempty"`
	CompletedAt     *string `json:"completedAt,omitempty"`
	DurationMs      *int64  `json:"durationMs"`
	OutputBytes     int64   `json:"outputBytes"`
	Truncated       bool    `json:"truncated,omitempty"`
	CarryCostUSD    float64 `json:"carryCostUsd,omitempty"`
}

type ToolBreakdown struct {
	Name             string  `json:"name"`
	Category         string  `json:"category"`
	MCPServer        *string `json:"mcpServer"`
	Calls            int     `json:"calls"`
	Errors           int     `json:"errors"`
	TruncatedCalls   int     `json:"truncatedCalls"`
	TotalDurationMs  int64   `json:"totalDurationMs,omitempty"`
	TimedCalls       int     `json:"timedCalls,omitempty"`
	MaxDurationMs    int64   `json:"maxDurationMs,omitempty"`
	AvgDurationMs    *int64  `json:"avgDurationMs"`
	P50DurationMs    *int64  `json:"p50DurationMs"`
	P95DurationMs    *int64  `json:"p95DurationMs"`
	TotalOutputBytes int64   `json:"totalOutputBytes"`
	CarryCostUSD     float64 `json:"carryCostUsd"`
}

type DuplicateRead struct {
	Path         string `json:"path"`
	ShortName    string `json:"shortName"`
	ReadCount    int    `json:"readCount"`
	ExactRepeats int    `json:"exactRepeats"`
	WastedTokens int64  `json:"wastedTokens"`
}

type SubagentNode struct {
	StepIndex                    int            `json:"stepIndex,omitempty"`
	GenerationIndex              int            `json:"generationIndex,omitempty"`
	ConversationID               string         `json:"conversationId,omitempty"`
	ChildConversationID          *string        `json:"childConversationId,omitempty"`
	ChildTranscriptPath          *string        `json:"childTranscriptPath,omitempty"`
	TypeName                     string         `json:"typeName"`
	Role                         string         `json:"role"`
	RequestedModel               string         `json:"requestedModel,omitempty"`
	Model                        string         `json:"model"`
	ActiveModel                  string         `json:"activeModel,omitempty"`
	PricingConfidence            string         `json:"pricingConfidence,omitempty"`
	IsReadOnly                   bool           `json:"isReadOnly,omitempty"`
	SurchargeCliffGenerations    int            `json:"surchargeCliffGenerations,omitempty"`
	CreatedAt                    *string        `json:"createdAt,omitempty"`
	Depth                        int            `json:"depth"`
	OwnGenerations               int            `json:"ownGenerations,omitempty"`
	OwnNewInputTokens            int64          `json:"ownNewInputTokens,omitempty"`
	OwnCacheReadTokens           int64          `json:"ownCacheReadTokens,omitempty"`
	OwnWarmNewInputTokens        int64          `json:"ownWarmNewInputTokens,omitempty"`
	OwnWarmCacheReadTokens       int64          `json:"ownWarmCacheReadTokens,omitempty"`
	OwnPromptTokens              int64          `json:"ownPromptTokens,omitempty"`
	OwnOutputTokens              int64          `json:"ownOutputTokens,omitempty"`
	OwnCostUSD                   float64        `json:"ownCostUsd,omitempty"`
	OwnListBaselineUSD           float64        `json:"ownListBaselineUsd,omitempty"`
	OwnCacheSavingsUSD           float64        `json:"ownCacheSavingsUsd,omitempty"`
	OwnFlashPotentialUSD         float64        `json:"ownFlashPotentialUsd,omitempty"`
	OwnReadOnlyFlashPotentialUSD float64        `json:"ownReadOnlyFlashPotentialUsd,omitempty"`
	OwnSurchargeCostUSD          float64        `json:"ownSurchargeCostUsd,omitempty"`
	OwnColdMissCostUSD           float64        `json:"ownColdMissCostUsd,omitempty"`
	OwnDupReadCostUSD            float64        `json:"ownDupReadCostUsd,omitempty"`
	OwnSkillBloatCostUSD         float64        `json:"ownSkillBloatCostUsd,omitempty"`
	OwnIsoFlashCostUSD           float64        `json:"ownIsoFlashCostUsd,omitempty"`
	OwnIsoProCostUSD             float64        `json:"ownIsoProCostUsd,omitempty"`
	OwnToolCalls                 int            `json:"ownToolCalls,omitempty"`
	OwnToolErrors                int            `json:"ownToolErrors,omitempty"`
	Generations                  int            `json:"generations"`
	TotalPromptTokens            int64          `json:"totalPromptTokens"`
	TotalOutputTokens            int64          `json:"totalOutputTokens"`
	LatestContextTokens          int64          `json:"latestContextTokens"`
	PeakContextTokens            int64          `json:"peakContextTokens"`
	LongContextGenerations       int            `json:"longContextGenerations,omitempty"`
	OverallCacheHitRate          float64        `json:"overallCacheHitRate"`
	WarmCacheHitRate             *float64       `json:"warmCacheHitRate"`
	ActualCostUSD                float64        `json:"actualCostUsd"`
	CostSharePct                 float64        `json:"costSharePct"`
	CacheSavingsUSD              float64        `json:"cacheSavingsUsd"`
	IsoFlashCostUSD              float64        `json:"isoFlashCostUsd"`
	IsoProCostUSD                float64        `json:"isoProCostUsd"`
	Children                     []SubagentNode `json:"children"`
}

type Diagnostic struct {
	Severity     string  `json:"severity"`
	Kind         string  `json:"kind"`
	StepIndex    *int    `json:"stepIndex"`
	Cause        string  `json:"cause,omitempty"`
	ExtraCostUSD float64 `json:"extraCostUsd,omitempty"`
	Message      string  `json:"message"`
}

type BackgroundTask struct {
	TaskID    string `json:"taskId"`
	SizeBytes int64  `json:"sizeBytes"`
	UpdatedAt string `json:"updatedAt"`
	Status    string `json:"status"`
}

type ProcessInfo struct {
	PID         int     `json:"pid"`
	PPID        int     `json:"ppid"`
	CPUPercent  float64 `json:"cpuPercent"`
	RSSMiB      float64 `json:"rssMiB"`
	Elapsed     string  `json:"elapsed"`
	Command     string  `json:"command"`
	ArgsPreview string  `json:"argsPreview"`
}

type PulsePricing struct {
	Currency        string       `json:"currency"`
	HasOverrides    bool         `json:"hasOverrides"`
	ActiveTierRates pricing.Tier `json:"activeTierRates"`
}

type HudAlert struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type FreshnessInfo struct {
	Status              string `json:"status"`
	AgeMs               int64  `json:"ageMs"`
	ActiveTurnStreaming bool   `json:"activeTurnStreaming"`
}

type HudModel struct {
	Version                string     `json:"version"`
	DiskVersion            string     `json:"diskVersion"`
	ReloadRequired         bool       `json:"reloadRequired"`
	ConversationID         *string    `json:"conversationId"`
	Title                  string     `json:"title"`
	Cwd                    *string    `json:"cwd"`
	CwdMatched             bool       `json:"cwdMatched"`
	ActiveModel            string     `json:"activeModel"`
	ModelTier              string     `json:"modelTier"`
	IsEstimatedModelRate   bool       `json:"isEstimatedModelRate"`
	ActiveContextTokens    int64      `json:"activeContextTokens"`
	PeakContextTokens      int64      `json:"peakContextTokens"`
	TotalSessionTokens     int64      `json:"totalSessionTokens"`
	ContextThresholdTokens int64      `json:"contextThresholdTokens"`
	ContextFillPct         float64    `json:"contextFillPct"`
	ContextState           string     `json:"contextState"`
	HasLongContextRateJump bool       `json:"hasLongContextRateJump"`
	HasLongContextCliff    bool       `json:"hasLongContextCliff"`
	ContextLabel           string     `json:"contextLabel"`
	WarmCacheHitPct        *float64   `json:"warmCacheHitPct"`
	OverallCacheHitPct     float64    `json:"overallCacheHitPct"`
	CacheState             string     `json:"cacheState"`
	SessionCostUSD         float64    `json:"sessionCostUsd"`
	CacheSavingsUSD        float64    `json:"cacheSavingsUsd"`
	SubagentCount          int        `json:"subagentCount"`
	SubagentCostUSD        float64    `json:"subagentCostUsd"`
	ActiveAlerts           []HudAlert `json:"activeAlerts"`
	UpdateNotice           *string    `json:"updateNotice"`
}

type SessionPulse struct {
	Mode                 string             `json:"mode"`
	FallbackReason       *string            `json:"fallbackReason"`
	ConversationID       *string            `json:"conversationId"`
	Title                string             `json:"title"`
	Cwd                  *string            `json:"cwd"`
	CwdMatched           bool               `json:"cwdMatched"`
	GitBranch            string             `json:"gitBranch,omitempty"`
	HeadSHA              string             `json:"headSha,omitempty"`
	ParentConversationID *string            `json:"parentConversationId,omitempty"`
	IsSubagentSession    bool               `json:"isSubagentSession,omitempty"`
	ActiveModel          string             `json:"activeModel"`
	GeneratedAt          string             `json:"generatedAt"`
	ServerTimeMs         int64              `json:"serverTimeMs"`
	TranscriptMtimeMs    int64              `json:"transcriptMtimeMs"`
	Freshness            *FreshnessInfo     `json:"freshness,omitempty"`
	Pricing              PulsePricing       `json:"pricing"`
	Conversations        []ConversationMeta `json:"conversations"`
	Summary              Summary            `json:"summary"`
	ParentSummary        Summary            `json:"parentSummary"`
	SubagentSummary      SubagentSummary    `json:"subagentSummary"`
	Turns                []Turn             `json:"turns"`
	ModelBreakdown       []ModelUsageRow    `json:"modelBreakdown"`
	ContextAttribution   ContextAttribution `json:"contextAttribution"`
	WasteLedger          WasteLedger        `json:"wasteLedger"`
	SkillInsights        SkillInsights      `json:"skillInsights"`
	ToolInsights         ToolInsights       `json:"toolInsights"`
	CacheInsights        CacheInsights      `json:"cacheInsights"`
	Governance           GovernanceReport   `json:"governance"`
	ToolBreakdown        []ToolBreakdown    `json:"toolBreakdown"`
	SlowestTools         []ToolCall         `json:"slowestTools"`
	LargestTools         []ToolCall         `json:"largestTools"`
	ToolWaterfall        []ToolCall         `json:"toolWaterfall"`
	DuplicateReads       []DuplicateRead    `json:"duplicateReads"`
	Subagents            []SubagentNode     `json:"subagents"`
	SubagentTree         []SubagentNode     `json:"subagentTree"`
	Diagnostics          []Diagnostic       `json:"diagnostics"`
	Tasks                []BackgroundTask   `json:"tasks"`
	Processes            []ProcessInfo      `json:"processes"`
	ProcessesSampled     bool               `json:"processesSampled,omitempty"`
	Hud                  *HudModel          `json:"hud,omitempty"`
}

type AccountWindowBucket struct {
	SessionCount               int     `json:"sessionCount"`
	Generations                int     `json:"generations"`
	SubagentCount              int     `json:"subagentCount"`
	ToolCallCount              int     `json:"toolCallCount"`
	ToolErrorCount             int     `json:"toolErrorCount"`
	TotalNewInputTokens        int64   `json:"totalNewInputTokens"`
	TotalCacheReadTokens       int64   `json:"totalCacheReadTokens"`
	TotalPromptTokens          int64   `json:"totalPromptTokens"`
	TotalOutputTokens          int64   `json:"totalOutputTokens"`
	ActualCostUSD              float64 `json:"actualCostUsd"`
	ParentCostUSD              float64 `json:"parentCostUsd"`
	SubagentCostUSD            float64 `json:"subagentCostUsd"`
	ListBaselineCostUSD        float64 `json:"listBaselineCostUsd"`
	CacheSavingsUSD            float64 `json:"cacheSavingsUsd"`
	CacheSavingsPct            float64 `json:"cacheSavingsPct"`
	OverallCacheHitRate        float64 `json:"overallCacheHitRate"`
	FlashRightSizePotentialUSD float64 `json:"flashRightSizePotentialUsd"`
}

type AccountWindows struct {
	Today      AccountWindowBucket `json:"today"`
	Last7Days  AccountWindowBucket `json:"last7Days"`
	Last30Days AccountWindowBucket `json:"last30Days"`
	AllIndexed AccountWindowBucket `json:"allIndexed"`
}

type DailySpendPoint struct {
	Date                string  `json:"date"`
	SessionCount        int     `json:"sessionCount"`
	Generations         int     `json:"generations"`
	TotalPromptTokens   int64   `json:"totalPromptTokens"`
	TotalOutputTokens   int64   `json:"totalOutputTokens"`
	ActualCostUSD       float64 `json:"actualCostUsd"`
	CacheSavingsUSD     float64 `json:"cacheSavingsUsd"`
	OverallCacheHitRate float64 `json:"overallCacheHitRate"`
}

type WorkspaceSlice struct {
	Workspace           string  `json:"workspace"`
	SessionCount        int     `json:"sessionCount"`
	Generations         int     `json:"generations"`
	TotalPromptTokens   int64   `json:"totalPromptTokens"`
	ActualCostUSD       float64 `json:"actualCostUsd"`
	CacheSavingsUSD     float64 `json:"cacheSavingsUsd"`
	OverallCacheHitRate float64 `json:"overallCacheHitRate"`
}

type ModelTierSlice struct {
	TierID            string  `json:"tierId"`
	Label             string  `json:"label"`
	Generations       int     `json:"generations"`
	TotalPromptTokens int64   `json:"totalPromptTokens"`
	TotalOutputTokens int64   `json:"totalOutputTokens"`
	ActualCostUSD     float64 `json:"actualCostUsd"`
	CacheSavingsUSD   float64 `json:"cacheSavingsUsd"`
	SharePct          float64 `json:"sharePct"`
}

type AccountSessionRow struct {
	ConversationID      string   `json:"conversationId"`
	Title               string   `json:"title"`
	Cwd                 string   `json:"cwd,omitempty"`
	GitBranch           string   `json:"gitBranch,omitempty"`
	HeadSHA             string   `json:"headSha,omitempty"`
	BranchSource        string   `json:"branchSource,omitempty"`
	UpdatedAt           string   `json:"updatedAt"`
	ActiveModel         string   `json:"activeModel,omitempty"`
	UserTurns           int      `json:"userTurns,omitempty"`
	Generations         int      `json:"generations,omitempty"`
	SubagentCount       int      `json:"subagentCount"`
	TotalPromptTokens   int64    `json:"totalPromptTokens"`
	OverallCacheHitRate float64  `json:"overallCacheHitRate"`
	WarmCacheHitPct     *float64 `json:"warmCacheHitPct,omitempty"`
	ActualCostUSD       float64  `json:"actualCostUsd"`
	CacheSavingsUSD     float64  `json:"cacheSavingsUsd"`
	WasteUSD            float64  `json:"wasteUsd,omitempty"`
	IsoFlashCostUSD     float64  `json:"isoFlashCostUsd,omitempty"`
	IsoProCostUSD       float64  `json:"isoProCostUsd,omitempty"`
	IsEstimatedRate     bool     `json:"isEstimatedRate,omitempty"`
	PricingConfidence   string   `json:"pricingConfidence,omitempty"`
	Grade               string   `json:"grade"`
	Score               int      `json:"score,omitempty"`
}

type AccountFinops struct {
	Mode                 string              `json:"mode"`
	GeneratedAt          string              `json:"generatedAt"`
	ServerTimeMs         int64               `json:"serverTimeMs"`
	ScopeWindow          string              `json:"scopeWindow,omitempty"`
	ActiveWindow         AccountWindowBucket `json:"activeWindow"`
	RootSessionCount     int                 `json:"rootSessionCount"`
	SubagentSessionCount int                 `json:"subagentSessionCount"`
	DailyBurnAvg7dUSD    float64             `json:"dailyBurnAvg7dUsd"`
	WarmCacheHitPct      *float64            `json:"warmCacheHitPct,omitempty"`
	Windows              AccountWindows      `json:"windows"`
	DailyTrend           []DailySpendPoint   `json:"dailyTrend,omitempty"`
	Workspaces           []WorkspaceSlice    `json:"workspaces,omitempty"`
	ModelTiers           []ModelTierSlice    `json:"modelTiers,omitempty"`
	TopSessions          []AccountSessionRow `json:"topSessions"`
	AllSessions          []AccountSessionRow `json:"allSessions,omitempty"`
	SkillInsights        SkillInsights       `json:"skillInsights"`
	ToolBreakdown        []ToolBreakdown     `json:"toolBreakdown"`
	CacheInsights        CacheInsights       `json:"cacheInsights"`
	WasteLedger          *WasteLedger        `json:"wasteLedger,omitempty"`
	Governance           GovernanceReport    `json:"governance"`
}
