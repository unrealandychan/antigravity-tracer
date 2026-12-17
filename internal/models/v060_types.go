// SPDX-License-Identifier: Apache-2.0

package models

import "github.com/unrealandychan/antigravity-tracer/internal/pricing"

type RuleFileTax struct {
	Path              string  `json:"path"`
	DisplayPath       string  `json:"displayPath,omitempty"`
	Scope             string  `json:"scope"`
	Kind              string  `json:"kind,omitempty"`
	Trigger           string  `json:"trigger,omitempty"`
	RawBytes          int64   `json:"rawBytes"`
	EffectiveBytes    int64   `json:"effectiveBytes"`
	Truncated         bool    `json:"truncated,omitempty"`
	EstimatedTokens   int64   `json:"estimatedTokens"`
	Carry30TurnProUSD float64 `json:"carry30TurnProUsd"`
}

type PluginTaxItem struct {
	Name              string   `json:"name"`
	ManifestName      string   `json:"manifestName,omitempty"`
	Version           string   `json:"version,omitempty"`
	Scope             string   `json:"scope,omitempty"`
	Path              string   `json:"path"`
	Enabled           bool     `json:"enabled"`
	NameMismatch      bool     `json:"nameMismatch,omitempty"`
	InvalidKeys       []string `json:"invalidKeys,omitempty"`
	AlwaysOnRulesCnt  int      `json:"alwaysOnRulesCnt,omitempty"`
	AlwaysOnRuleToks  int64    `json:"alwaysOnRuleToks,omitempty"`
	SkillCount        int      `json:"skillCount"`
	BloatedSkills     []string `json:"bloatedSkills,omitempty"`
	OversizedStrict   []string `json:"oversizedStrict,omitempty"`
	AgentCount        int      `json:"agentCount"`
	HookCount         int      `json:"hookCount"`
	SidecarCount      int      `json:"sidecarCount"`
	CatalogBytes      int64    `json:"catalogBytes"`
	EstimatedTokens   int64    `json:"estimatedTokens"`
	Carry30TurnProUSD float64  `json:"carry30TurnProUsd"`
}

type SkillTaxItem struct {
	Name                string  `json:"name"`
	Scope               string  `json:"scope"`
	PluginName          string  `json:"pluginName,omitempty"`
	Path                string  `json:"path"`
	DescriptionBytes    int64   `json:"descriptionBytes"`
	EntryBytes          int64   `json:"entryBytes"`
	CatalogTokens       int64   `json:"catalogTokens"`
	OnDemandTokens      int64   `json:"onDemandTokens"`
	HasReferences       bool    `json:"hasReferences,omitempty"`
	IsBloated           bool    `json:"isBloated"`
	ExceedsValidatorMax bool    `json:"exceedsValidatorMax,omitempty"`
	Carry30TurnProUSD   float64 `json:"carry30TurnProUsd"`
}

type MCPServerTaxItem struct {
	ServerName        string  `json:"serverName"`
	Path              string  `json:"path"`
	ToolCount         int     `json:"toolCount"`
	EagerToolCount    int     `json:"eagerToolCount,omitempty"`
	LazyToolCount     int     `json:"lazyToolCount,omitempty"`
	SchemaBytes       int64   `json:"schemaBytes"`
	EagerSchemaBytes  int64   `json:"eagerSchemaBytes,omitempty"`
	InstructionsBytes int64   `json:"instructionsBytes,omitempty"`
	LargestToolName   string  `json:"largestToolName,omitempty"`
	LargestToolBytes  int64   `json:"largestToolBytes,omitempty"`
	EagerEstTokens    int64   `json:"eagerEstTokens"`
	LazyCatalogToks   int64   `json:"lazyCatalogToks"`
	Turn0EstTokens    int64   `json:"turn0EstTokens"`
	Carry30TurnProUSD float64 `json:"carry30TurnProUsd"`
}

type TaxRemediation struct {
	ID                  string  `json:"id"`
	Severity            string  `json:"severity"`
	Layer               string  `json:"layer"`
	Title               string  `json:"title"`
	Action              string  `json:"action"`
	TargetURI           string  `json:"targetUri,omitempty"`
	TargetPath          string  `json:"targetPath,omitempty"`
	ReclaimableTurn0Tok int64   `json:"reclaimableTurn0Tok"`
	Savings30TurnProUSD float64 `json:"savings30TurnProUsd"`
}

type ContextTaxAudit struct {
	GeneratedAt              string             `json:"generatedAt"`
	Workspace                string             `json:"workspace,omitempty"`
	Rules                    []RuleFileTax      `json:"rules"`
	Plugins                  []PluginTaxItem    `json:"plugins"`
	Skills                   []SkillTaxItem     `json:"skills"`
	MCPServers               []MCPServerTaxItem `json:"mcpServers"`
	AlwaysOnRulesTokens      int64              `json:"alwaysOnRulesTokens"`
	RulesBudgetTokens        int64              `json:"rulesBudgetTokens"`
	RulesOverBudget          bool               `json:"rulesOverBudget,omitempty"`
	SkillCatalogTokens       int64              `json:"skillCatalogTokens"`
	BloatedSkillCount        int                `json:"bloatedSkillCount"`
	MCPSchemaTokens          int64              `json:"mcpSchemaTokens"`
	MCPWorstCaseSchemaTokens int64              `json:"mcpWorstCaseSchemaTokens,omitempty"`
	EstimatedTurn0Tokens     int64              `json:"estimatedTurn0Tokens"`
	CliffHeadroomConsumedPct float64            `json:"cliffHeadroomConsumedPct"`
	Turn1UncachedProUSD      float64            `json:"turn1UncachedProUsd"`
	Carry30TurnWarmProUSD    float64            `json:"carry30TurnWarmProUsd"`
	Carry30TurnColdProUSD    float64            `json:"carry30TurnColdProUsd"`
	HealthScore              int                `json:"healthScore"`
	Grade                    string             `json:"grade"`
	Remediations             []TaxRemediation   `json:"remediations"`
}

type BranchSlice struct {
	Branch                   string              `json:"branch"`
	HeadSHA                  string              `json:"headSha,omitempty"`
	BranchSource             string              `json:"branchSource,omitempty"`
	Workspace                string              `json:"workspace,omitempty"`
	IsDetached               bool                `json:"isDetached,omitempty"`
	SessionCount             int                 `json:"sessionCount"`
	SubagentCount            int                 `json:"subagentCount"`
	Generations              int                 `json:"generations"`
	UserTurns                int                 `json:"userTurns,omitempty"`
	CommitCount              int                 `json:"commitCount,omitempty"`
	CommitsAheadOfBase       bool                `json:"commitsAheadOfBase,omitempty"`
	CostPerCommitUSD         float64             `json:"costPerCommitUsd,omitempty"`
	TotalPromptTokens        int64               `json:"totalPromptTokens"`
	TotalOutputTokens        int64               `json:"totalOutputTokens"`
	OverallCacheHitRate      float64             `json:"overallCacheHitRate"`
	WarmCacheHitPct          *float64            `json:"warmCacheHitPct,omitempty"`
	ActualCostUSD            float64             `json:"actualCostUsd"`
	ParentCostUSD            float64             `json:"parentCostUsd"`
	SubagentCostUSD          float64             `json:"subagentCostUsd"`
	CacheSavingsUSD          float64             `json:"cacheSavingsUsd"`
	WasteUSD                 float64             `json:"wasteUsd,omitempty"`
	IsoFlashCostUSD          float64             `json:"isoFlashCostUsd,omitempty"`
	IsoProCostUSD            float64             `json:"isoProCostUsd,omitempty"`
	OptimizationPotentialUSD float64             `json:"optimizationPotentialUsd,omitempty"`
	Grade                    string              `json:"grade,omitempty"`
	Score                    int                 `json:"score,omitempty"`
	UpdatedAt                string              `json:"updatedAt,omitempty"`
	Sessions                 []AccountSessionRow `json:"sessions,omitempty"`
}

type BranchFinops struct {
	Mode              string           `json:"mode"`
	GeneratedAt       string           `json:"generatedAt"`
	Workspace         string           `json:"workspace,omitempty"`
	RepoRoot          string           `json:"repoRoot,omitempty"`
	TargetBranch      string           `json:"targetBranch,omitempty"`
	HeadSHA           string           `json:"headSha,omitempty"`
	Global            bool             `json:"global,omitempty"`
	ActiveSlice       BranchSlice      `json:"activeSlice"`
	AllBranches       []BranchSlice    `json:"allBranches"`
	UnattributedCount int              `json:"unattributedCount"`
	UnattributedUSD   float64          `json:"unattributedUsd"`
	Governance        GovernanceReport `json:"governance"`
	PRMarkdownSummary string           `json:"prMarkdownSummary"`
}

type BudgetConfig struct {
	Enabled              bool    `json:"enabled"`
	MaxSessionUSD        float64 `json:"maxSessionUsd"`
	AskEveryExceededTool bool    `json:"askEveryExceededTool"`
	CliffWarnEnabled     bool    `json:"cliffWarnEnabled"`
	CliffWarnTokens      int64   `json:"cliffWarnTokens"`
	BloatGuardEnabled    bool    `json:"bloatGuardEnabled"`
	LargeFileWarnKB      int     `json:"largeFileWarnKb"`
	Source               string  `json:"source,omitempty"`
	UpdatedAt            *string `json:"updatedAt,omitempty"`
}

type SessionWatermark struct {
	ConversationID          string                    `json:"conversationId"`
	TranscriptPath          string                    `json:"transcriptPath,omitempty"`
	Cwd                     string                    `json:"cwd,omitempty"`
	GitBranch               string                    `json:"gitBranch,omitempty"`
	HeadSHA                 string                    `json:"headSha,omitempty"`
	ActiveModel             string                    `json:"activeModel,omitempty"`
	CurrentTurnModel        string                    `json:"currentTurnModel,omitempty"`
	ByteOffset              int64                     `json:"byteOffset"`
	Generations             int                       `json:"generations"`
	Compactions             int                       `json:"compactions"`
	PendingCompaction       bool                      `json:"pendingCompaction,omitempty"`
	PrevPromptTokens        int64                     `json:"prevPromptTokens,omitempty"`
	LatestContextTokens     int64                     `json:"latestContextTokens"`
	PeakContextTokens       int64                     `json:"peakContextTokens"`
	SchemaVersion           int                `json:"schemaVersion,omitempty"`
	Buckets                 pricing.TierMatrix `json:"buckets"`
	SpawnedChildIDs         []string                  `json:"spawnedChildIds,omitempty"`
	OwnCostUSD              float64                   `json:"ownCostUsd"`
	SubagentCostUSD         float64                   `json:"subagentCostUsd,omitempty"`
	TotalCostUSD            float64                   `json:"totalCostUsd"`
	AskedMaxUSD             float64                   `json:"askedMaxUsd,omitempty"`
	LastCliffWarnCompaction int                       `json:"lastCliffWarnCompaction"`
	UpdatedAt               string                    `json:"updatedAt"`
	UpdatedAtMs             int64                     `json:"updatedAtMs,omitempty"`
}

type WidgetCompactionPoint struct {
	Label                       string  `json:"label"`
	ThresholdTokens             int64   `json:"thresholdTokens"`
	CompactionSavingsUSD        float64 `json:"compactionSavingsUsd"`
	ResidualReadOnlyFlashMaxUSD float64 `json:"residualReadOnlyFlashMaxUsd"`
	SimulatedCostUSD            float64 `json:"simulatedCostUsd"`
}

type WidgetModel struct {
	GeneratedAt                   string                    `json:"generatedAt"`
	ConversationID                string                    `json:"conversationId,omitempty"`
	Title                         string                    `json:"title"`
	GitBranch                     string                    `json:"gitBranch,omitempty"`
	ActiveModel                   string                    `json:"activeModel"`
	PricingConfidence             string                    `json:"pricingConfidence,omitempty"`
	Generations                   int                       `json:"generations"`
	SubagentCount                 int                       `json:"subagentCount"`
	LatestContextTokens           int64                     `json:"latestContextTokens"`
	PeakContextTokens             int64                     `json:"peakContextTokens"`
	ContextFillPct                float64                   `json:"contextFillPct"`
	WarmCacheHitPct               *float64                  `json:"warmCacheHitPct,omitempty"`
	OverallCacheHitPct            float64                   `json:"overallCacheHitPct"`
	ActualCostUSD                 float64                   `json:"actualCostUsd"`
	ParentCostUSD                 float64                   `json:"parentCostUsd"`
	SubagentCostUSD               float64                   `json:"subagentCostUsd"`
	CacheSavingsUSD               float64                   `json:"cacheSavingsUsd"`
	WasteUSD                      float64                   `json:"wasteUsd"`
	Grade                         string                    `json:"grade"`
	Score                         int                       `json:"score"`
	Headline                      string                    `json:"headline,omitempty"`
	TotalOptimizationPotentialUSD float64                   `json:"totalOptimizationPotentialUsd"`
	DefaultCompactTarget          int64                     `json:"defaultCompactTarget"`
	DefaultFlashRoutePct          int                       `json:"defaultFlashRoutePct"`
	CompactionCurve               [10]WidgetCompactionPoint `json:"compactionCurve"`
}

type DigestScheduleStatus struct {
	Installed      bool    `json:"installed"`
	SidecarPath    string  `json:"sidecarPath"`
	CronSpec       string  `json:"cronSpec,omitempty"`
	Timezone       string  `json:"timezone,omitempty"`
	DisplayName    string  `json:"displayName,omitempty"`
	ActivationHint string  `json:"activationHint,omitempty"`
	UpdatedAt      *string `json:"updatedAt,omitempty"`
}
