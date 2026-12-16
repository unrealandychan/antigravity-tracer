// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/gitref"
	"github.com/unrealandychan/antigravity-tracer/internal/insights"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

type BranchOptions struct {
	Branch           string
	Cwd              string
	DataDir          string
	BrainDirs        []string
	Global           bool
	Demo             bool
	IncludeGitRevCnt bool
}

type branchAccumulator struct {
	branch        string
	headSHA       string
	branchSource  string
	workspace     string
	updatedAt     string
	updatedAtMs   int64
	sessionCount  int
	subagentCount int
	userTurns     int
	toolCalls     int
	toolErrors    int
	truncCalls    int
	mcpCalls      int
	warmNew       int64
	warmCache     int64
	coldCnt       int
	dupCnt        int
	dupTok        int64
	longTurns     int
	surTurns      int
	estTurns      int
	peakCtx       int64
	baselineSum   int64
	parentMat     [4][2]pricing.TokenBucket
	subMat        [4][2]pricing.TokenBucket
	roMat         [4][2]pricing.TokenBucket
	subROMat      [4][2]pricing.TokenBucket
	coldEx        [4][2]int64
	dupMat        [4][2]int64
	truncMat      [4][2]int64
	causes        map[string]int
	skills        map[string]*RollupSkillStat
	slash         map[string]int
	slashOrder    []string
	tools         map[string]*RollupToolStat
	sessions      []models.AccountSessionRow
}

func branchSourceRank(src string) int {
	switch src {
	case "hook":
		return 3
	case "transcript":
		return 2
	case "head_mtime":
		return 1
	default:
		return 0
	}
}

func pathWithinRepo(candidatePath, repoRoot string) bool {
	if candidatePath == "" || repoRoot == "" {
		return false
	}
	normCand := normalizeWorkspacePath(candidatePath)
	normRepo := normalizeWorkspacePath(repoRoot)
	if normCand == "" || normRepo == "" {
		return false
	}
	if normCand == normRepo {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(normCand, normRepo+sep)
}

func GetBranchFinops(opts BranchOptions) models.BranchFinops {
	dataDir := strings.TrimSpace(opts.DataDir)
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	cwd := strings.TrimSpace(opts.Cwd)
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	normCwd := normalizeWorkspacePath(cwd)

	if opts.Demo {
		return buildDemoBranchFinops(dataDir, normCwd, strings.TrimSpace(opts.Branch), opts.Global)
	}

	gitRef := gitref.Resolve(normCwd)
	repoRoot := ""
	if gitRef.Found && gitRef.RepoRoot != "" {
		repoRoot = normalizeWorkspacePath(gitRef.RepoRoot)
	}
	workspaceLabel := normCwd
	if repoRoot != "" {
		workspaceLabel = repoRoot
	}

	synced := SyncRollupIndex(DiscoverOptions{BrainDirs: opts.BrainDirs, DataDir: dataDir})
	pCfg := pricing.LoadConfig(dataDir)

	explicitBranch := strings.TrimSpace(opts.Branch)
	treeMatchesScope := func(rootID string, rootRec SessionSummaryRecord) bool {
		if opts.Global || repoRoot == "" {
			return true
		}
		if pathWithinRepo(rootRec.Cwd, repoRoot) {
			return true
		}
		hasAnyCwd := strings.TrimSpace(rootRec.Cwd) != ""
		visited := map[string]bool{rootID: true}
		var checkChildren func(cid string) bool
		checkChildren = func(cid string) bool {
			for _, childID := range synced.ChildrenByID[cid] {
				if visited[childID] {
					continue
				}
				visited[childID] = true
				if cRec, ok := synced.Records[childID]; ok {
					if strings.TrimSpace(cRec.Cwd) != "" {
						hasAnyCwd = true
						if pathWithinRepo(cRec.Cwd, repoRoot) {
							return true
						}
					}
					if checkChildren(childID) {
						return true
					}
				}
			}
			return false
		}
		if checkChildren(rootID) {
			return true
		}
		if !hasAnyCwd && explicitBranch != "" && rootRec.GitBranch == explicitBranch {
			return true
		}
		return false
	}

	aggByBranch := make(map[string]*branchAccumulator)
	var unattributedCount int
	var unattributedUSD float64
	var latestBranch string
	var latestBranchMs int64

	for id, rootRec := range synced.Records {
		metaItem := synced.Conversations[id]
		if _, hasParent := synced.ParentByChild[id]; hasParent {
			continue
		}
		if rootRec.IsLikelySubagent || (metaItem != nil && metaItem.IsSubagent) {
			continue
		}
		if !treeMatchesScope(id, rootRec) {
			continue
		}

		var treeParentMat, treeSubMat, treeCombMat [4][2]pricing.TokenBucket
		var treeROMat, treeSubROMat [4][2]pricing.TokenBucket
		var treeColdEx, treeDupMat, treeTruncMat [4][2]int64
		var treeWarmNew, treeWarmCache, treeDupTok, treePeakCtx int64
		var treeSubs, treeColdCnt, treeDupCnt, treeLongTurns, treeSurTurns, treeEstTurns int
		var treeTools, treeErrs, treeTruncCalls, treeMCPCalls int

		visited := make(map[string]bool)
		var collectTree func(cid string, isRoot bool)
		collectTree = func(cid string, isRoot bool) {
			if visited[cid] {
				return
			}
			visited[cid] = true
			r, ok := synced.Records[cid]
			if !ok {
				return
			}
			if isRoot {
				addBucketsInto(&treeParentMat, r.Buckets)
				addBucketsInto(&treeROMat, r.ReadOnlyBuckets)
			} else {
				treeSubs++
				addBucketsInto(&treeSubMat, r.Buckets)
				if r.IsReadOnlySubagent && r.EstimatedTurns == 0 {
					addBucketsInto(&treeSubROMat, r.Buckets)
				} else {
					addBucketsInto(&treeSubROMat, r.ReadOnlyBuckets)
				}
			}
			addBucketsInto(&treeCombMat, r.Buckets)
			addInt64MatrixInto(&treeColdEx, r.ColdMissExcessNew)
			addInt64MatrixInto(&treeDupMat, r.DupReadCarryTokens)
			addInt64MatrixInto(&treeTruncMat, r.TruncCarryTokens)
			treeWarmNew += r.WarmNewInputTokens
			treeWarmCache += r.WarmCacheReadTokens
			treeColdCnt += r.ColdMissCount
			treeDupCnt += r.DuplicateReads
			treeDupTok += r.DuplicateReadTokens
			treeLongTurns += r.LongContextTurns
			treeSurTurns += r.SurchargeTurns
			treeEstTurns += r.EstimatedTurns
			treeTools += r.ToolCalls
			treeErrs += r.ToolErrors
			treeTruncCalls += r.TruncatedCalls
			treeMCPCalls += r.MCPCalls
			if r.PeakContextTokens > treePeakCtx {
				treePeakCtx = r.PeakContextTokens
			}
			for _, childID := range synced.ChildrenByID[cid] {
				collectTree(childID, false)
			}
		}
		collectTree(id, true)
		treeSurTurns = countSurchargeTurns(treeCombMat, &pCfg)

		cPriced := pricing.PriceTokenBuckets(treeCombMat, &pCfg)
		if strings.TrimSpace(rootRec.GitBranch) == "" {
			unattributedCount++
			unattributedUSD = pricing.RoundUSD(unattributedUSD + cPriced.ActualCostUSD)
			continue
		}

		branchName := rootRec.GitBranch
		if rootRec.UpdatedAtMs > latestBranchMs {
			latestBranchMs = rootRec.UpdatedAtMs
			latestBranch = branchName
		}

		agg := aggByBranch[branchName]
		if agg == nil {
			ws := workspaceLabel
			if ws == "" {
				ws = rootRec.Cwd
			}
			agg = &branchAccumulator{
				branch:    branchName,
				workspace: ws,
				causes:    map[string]int{"model_switch": 0, "ttl_expiry": 0, "prefix_mutation": 0, "compaction": 0},
				skills:    make(map[string]*RollupSkillStat),
				slash:     make(map[string]int),
				tools:     make(map[string]*RollupToolStat),
			}
			aggByBranch[branchName] = agg
		}

		agg.sessionCount++
		agg.subagentCount += treeSubs
		agg.userTurns += rootRec.UserTurns
		agg.toolCalls += treeTools
		agg.toolErrors += treeErrs
		agg.truncCalls += treeTruncCalls
		agg.mcpCalls += treeMCPCalls
		agg.warmNew += treeWarmNew
		agg.warmCache += treeWarmCache
		agg.coldCnt += treeColdCnt
		agg.dupCnt += treeDupCnt
		agg.dupTok += treeDupTok
		agg.longTurns += treeLongTurns
		agg.surTurns += treeSurTurns
		agg.estTurns += treeEstTurns
		agg.baselineSum += rootRec.BaselineSystemTokens
		if treePeakCtx > agg.peakCtx {
			agg.peakCtx = treePeakCtx
		}
		if rootRec.UpdatedAtMs >= agg.updatedAtMs {
			agg.updatedAtMs = rootRec.UpdatedAtMs
			agg.updatedAt = rootRec.UpdatedAt
			if rootRec.HeadSHA != "" {
				agg.headSHA = rootRec.HeadSHA
			}
		} else if agg.headSHA == "" && rootRec.HeadSHA != "" {
			agg.headSHA = rootRec.HeadSHA
		}
		if branchSourceRank(rootRec.BranchSource) > branchSourceRank(agg.branchSource) {
			agg.branchSource = rootRec.BranchSource
		}
		if agg.workspace == "" && rootRec.Cwd != "" {
			agg.workspace = rootRec.Cwd
		}

		addBucketsInto(&agg.parentMat, treeParentMat)
		addBucketsInto(&agg.subMat, treeSubMat)
		addBucketsInto(&agg.roMat, treeROMat)
		addBucketsInto(&agg.subROMat, treeSubROMat)
		addInt64MatrixInto(&agg.coldEx, treeColdEx)
		addInt64MatrixInto(&agg.dupMat, treeDupMat)
		addInt64MatrixInto(&agg.truncMat, treeTruncMat)

		mergeTreeArtifacts := make(map[string]bool)
		var collectMeta func(cid string)
		collectMeta = func(cid string) {
			if mergeTreeArtifacts[cid] {
				return
			}
			mergeTreeArtifacts[cid] = true
			r, ok := synced.Records[cid]
			if !ok {
				return
			}
			for cause, cnt := range r.ColdMissByCause {
				agg.causes[cause] += cnt
			}
			for _, sk := range r.Skills {
				prev := agg.skills[sk.SkillName]
				if prev == nil {
					cp := RollupSkillStat{SkillName: sk.SkillName, Scope: sk.Scope}
					prev = &cp
					agg.skills[sk.SkillName] = prev
				}
				prev.ReadCount += sk.ReadCount
				prev.BytesRead += sk.BytesRead
				if sk.EntryBytes > prev.EntryBytes {
					prev.EntryBytes = sk.EntryBytes
				}
				prev.EntryReads += sk.EntryReads
				prev.ReferenceReads += sk.ReferenceReads
				addInt64MatrixInto(&prev.CarryTokens, sk.CarryTokens)
			}
			for _, wf := range r.Slash {
				if agg.slash[wf.Name] == 0 {
					agg.slashOrder = append(agg.slashOrder, wf.Name)
				}
				agg.slash[wf.Name] += wf.Count
			}
			for _, tl := range r.Tools {
				prev := agg.tools[tl.Name]
				if prev == nil {
					cp := RollupToolStat{Name: tl.Name, Category: tl.Category, MCPServer: tl.MCPServer}
					prev = &cp
					agg.tools[tl.Name] = prev
				}
				prev.Calls += tl.Calls
				prev.Errors += tl.Errors
				prev.TruncatedCalls += tl.TruncatedCalls
				prev.TotalOutputBytes += tl.TotalOutputBytes
				addInt64MatrixInto(&prev.CarryTokens, tl.CarryTokens)
			}
			for _, childID := range synced.ChildrenByID[cid] {
				collectMeta(childID)
			}
		}
		collectMeta(id)

		hit := 0.0
		if cPriced.TotalPromptTokens > 0 {
			hit = pricing.Round2((float64(cPriced.TotalCacheReadTokens) / float64(cPriced.TotalPromptTokens)) * 100.0)
		}
		var warmPtr *float64
		if treeWarmNew+treeWarmCache > 0 {
			w := pricing.Round2((float64(treeWarmCache) / float64(treeWarmNew+treeWarmCache)) * 100.0)
			warmPtr = &w
		}
		wasteUSD := pricing.RoundUSD(priceColdMissExcessMatrix(treeColdEx, &pCfg) + priceTokenCarryMatrix(treeDupMat, &pCfg))
		pConf := "exact"
		if treeEstTurns > 0 {
			if treeEstTurns >= cPriced.Generations && cPriced.Generations > 0 {
				pConf = "estimated_auto"
			} else {
				pConf = "mixed"
			}
		}
		isEst := pricing.IsEstimatedModelTier(rootRec.ActiveModel) || pConf == "estimated_auto"
		rowGov := insights.BuildGovernanceReport(insights.GovernanceInput{
			Scope: "session",
			Summary: models.Summary{
				SessionCount:         1,
				Generations:          cPriced.Generations,
				SubagentCount:        treeSubs,
				ToolCallCount:        treeTools,
				ToolErrorCount:       treeErrs,
				TotalNewInputTokens:  cPriced.TotalNewInputTokens,
				TotalCacheReadTokens: cPriced.TotalCacheReadTokens,
				TotalPromptTokens:    cPriced.TotalPromptTokens,
				TotalOutputTokens:    cPriced.TotalOutputTokens,
				OverallCacheHitRate:  hit,
				WarmCacheHitRate:     warmPtr,
				ActualCostUSD:        cPriced.ActualCostUSD,
				CacheSavingsUSD:      cPriced.CacheSavingsUSD,
				PricingConfidence:    pConf,
			},
			CacheInsights: models.CacheInsights{
				OverallCacheHitRate:             hit,
				WarmCacheHitRate:                warmPtr,
				SurchargeLongContextGenerations: treeSurTurns,
			},
			WasteLedger: models.WasteLedger{
				TotalWasteUSD:      wasteUSD,
				DuplicateReadCount: treeDupCnt,
			},
			PricingConfig: &pCfg,
		})
		actModel := rootRec.ActiveModel
		if actModel == "" {
			actModel = "auto"
		}
		agg.sessions = append(agg.sessions, models.AccountSessionRow{
			ConversationID:      id,
			Title:               rootRec.Title,
			Cwd:                 rootRec.Cwd,
			GitBranch:           rootRec.GitBranch,
			HeadSHA:             rootRec.HeadSHA,
			BranchSource:        rootRec.BranchSource,
			UpdatedAt:           rootRec.UpdatedAt,
			ActiveModel:         actModel,
			UserTurns:           rootRec.UserTurns,
			Generations:         cPriced.Generations,
			SubagentCount:       treeSubs,
			TotalPromptTokens:   cPriced.TotalPromptTokens,
			OverallCacheHitRate: hit,
			WarmCacheHitPct:     warmPtr,
			ActualCostUSD:       cPriced.ActualCostUSD,
			CacheSavingsUSD:     cPriced.CacheSavingsUSD,
			WasteUSD:            wasteUSD,
			IsoFlashCostUSD:     cPriced.IsoFlashCostUSD,
			IsoProCostUSD:       cPriced.IsoProCostUSD,
			IsEstimatedRate:     isEst,
			PricingConfidence:   pConf,
			Grade:               rowGov.Grade,
			Score:               rowGov.Score,
		})
	}

	targetBranch := explicitBranch
	if targetBranch == "" && gitRef.Found && gitRef.Branch != "" {
		targetBranch = gitRef.Branch
	}
	if targetBranch == "" {
		targetBranch = latestBranch
	}

	govByBranch := make(map[string]models.GovernanceReport, len(aggByBranch))
	allBranches := make([]models.BranchSlice, 0, len(aggByBranch))

	for bName, agg := range aggByBranch {
		if gitRef.Found && gitRef.Branch == bName && agg.headSHA == "" && gitRef.HeadSHA != "" {
			agg.headSHA = gitRef.HeadSHA
		}
		slice, gov := finalizeBranchAccumulator(agg, &pCfg)
		govByBranch[bName] = gov
		allBranches = append(allBranches, slice)
	}

	sort.Slice(allBranches, func(i, j int) bool {
		if allBranches[i].ActualCostUSD != allBranches[j].ActualCostUSD {
			return allBranches[i].ActualCostUSD > allBranches[j].ActualCostUSD
		}
		if allBranches[i].UpdatedAt != allBranches[j].UpdatedAt {
			return allBranches[i].UpdatedAt > allBranches[j].UpdatedAt
		}
		return allBranches[i].Branch < allBranches[j].Branch
	})

	var activeSlice models.BranchSlice
	var activeGov models.GovernanceReport
	foundActive := false
	for idx := range allBranches {
		if allBranches[idx].Branch == targetBranch {
			activeSlice = allBranches[idx]
			activeGov = govByBranch[targetBranch]
			foundActive = true
			break
		}
	}
	if !foundActive {
		headSHA := ""
		if gitRef.Found && (targetBranch == "" || targetBranch == gitRef.Branch) {
			headSHA = gitRef.HeadSHA
		}
		activeGov = insights.BuildGovernanceReport(insights.GovernanceInput{
			Scope:         "branch",
			PricingConfig: &pCfg,
		})
		activeSlice = models.BranchSlice{
			Branch:     targetBranch,
			HeadSHA:    headSHA,
			Workspace:  workspaceLabel,
			IsDetached: strings.HasPrefix(targetBranch, "detached@"),
			Grade:      activeGov.Grade,
			Score:      activeGov.Score,
			Sessions:   []models.AccountSessionRow{},
		}
	}

	if opts.IncludeGitRevCnt && repoRoot != "" && targetBranch != "" && !activeSlice.IsDetached {
		if cnt, ahead, ok := gitref.CountBranchCommits(context.Background(), repoRoot, targetBranch, 600*time.Millisecond); ok {
			activeSlice.CommitCount = cnt
			activeSlice.CommitsAheadOfBase = ahead
			if cnt > 0 {
				activeSlice.CostPerCommitUSD = pricing.RoundUSD(activeSlice.ActualCostUSD / float64(cnt))
			}
			for i := range allBranches {
				if allBranches[i].Branch == targetBranch {
					allBranches[i].CommitCount = activeSlice.CommitCount
					allBranches[i].CommitsAheadOfBase = activeSlice.CommitsAheadOfBase
					allBranches[i].CostPerCommitUSD = activeSlice.CostPerCommitUSD
					break
				}
			}
		}
	}

	mode := "live"
	if len(allBranches) == 0 && unattributedCount == 0 {
		mode = "empty"
	}
	topSHA := activeSlice.HeadSHA
	if topSHA == "" && gitRef.Found && targetBranch == gitRef.Branch {
		topSHA = gitRef.HeadSHA
	}

	report := models.BranchFinops{
		Mode:              mode,
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339Nano),
		Workspace:         workspaceLabel,
		RepoRoot:          repoRoot,
		TargetBranch:      targetBranch,
		HeadSHA:           topSHA,
		Global:            opts.Global,
		ActiveSlice:       activeSlice,
		AllBranches:       allBranches,
		UnattributedCount: unattributedCount,
		UnattributedUSD:   unattributedUSD,
		Governance:        activeGov,
	}
	report.PRMarkdownSummary = buildBranchPRMarkdown(report)
	return report
}

func finalizeBranchAccumulator(agg *branchAccumulator, pCfg *pricing.Config) (models.BranchSlice, models.GovernanceReport) {
	var combMat [4][2]pricing.TokenBucket
	addBucketsInto(&combMat, agg.parentMat)
	addBucketsInto(&combMat, agg.subMat)

	pPriced := pricing.PriceTokenBuckets(agg.parentMat, pCfg)
	sPriced := pricing.PriceTokenBuckets(agg.subMat, pCfg)
	cPriced := pricing.PriceTokenBuckets(combMat, pCfg)

	hit := 0.0
	if cPriced.TotalPromptTokens > 0 {
		hit = pricing.Round2((float64(cPriced.TotalCacheReadTokens) / float64(cPriced.TotalPromptTokens)) * 100.0)
	}
	var warmPtr *float64
	warmVal := hit
	if agg.warmNew+agg.warmCache > 0 {
		warmVal = pricing.Round2((float64(agg.warmCache) / float64(agg.warmNew+agg.warmCache)) * 100.0)
		warmPtr = &warmVal
	}

	coldCost := priceColdMissExcessMatrix(agg.coldEx, pCfg)
	dupCost := priceTokenCarryMatrix(agg.dupMat, pCfg)
	truncCost := priceTokenCarryMatrix(agg.truncMat, pCfg)
	surchargeCost := priceSurchargeDelta(combMat, pCfg)
	flashRightSize := priceFlashDeltaMatrix(combMat, pCfg)
	roFlashSave := priceFlashDeltaMatrix(agg.roMat, pCfg)
	subROFlashSave := priceFlashDeltaMatrix(agg.subROMat, pCfg)
	wasteUSD := pricing.RoundUSD(coldCost + dupCost)

	skillsOut := make([]models.SkillUsage, 0, len(agg.skills))
	for _, sk := range agg.skills {
		estTok := int64(math.Round(float64(sk.BytesRead) / 4.0))
		repeatReads := 0
		if sk.EntryReads > agg.sessionCount && agg.sessionCount > 0 {
			repeatReads = sk.EntryReads - agg.sessionCount
		}
		skillsOut = append(skillsOut, models.SkillUsage{
			SkillName:       sk.SkillName,
			Scope:           sk.Scope,
			ReadCount:       sk.ReadCount,
			BytesRead:       sk.BytesRead,
			EstimatedTokens: estTok,
			CarryCostUSD:    priceTokenCarryMatrix(sk.CarryTokens, pCfg),
			EntryBytes:      sk.EntryBytes,
			EntryReads:      sk.EntryReads,
			RepeatReads:     repeatReads,
			ReferenceReads:  sk.ReferenceReads,
			IsBloated:       sk.EntryBytes > 12*1024,
		})
	}
	sort.Slice(skillsOut, func(i, j int) bool {
		if skillsOut[i].CarryCostUSD != skillsOut[j].CarryCostUSD {
			return skillsOut[i].CarryCostUSD > skillsOut[j].CarryCostUSD
		}
		return skillsOut[i].BytesRead > skillsOut[j].BytesRead
	})

	slashOut := make([]models.SlashWorkflowUsage, 0, len(agg.slashOrder))
	for _, name := range agg.slashOrder {
		slashOut = append(slashOut, models.SlashWorkflowUsage{Name: name, Count: agg.slash[name]})
	}
	avgBaseline := int64(9200)
	if agg.sessionCount > 0 && agg.baselineSum > 0 {
		avgBaseline = agg.baselineSum / int64(agg.sessionCount)
	}
	skillInsights := models.SkillInsights{
		BaselineSystemTokens: avgBaseline,
		Skills:               skillsOut,
		SlashWorkflows:       slashOut,
	}

	errPct := 0.0
	if agg.toolCalls > 0 {
		errPct = math.Round((float64(agg.toolErrors)/float64(agg.toolCalls))*1000.0) / 10.0
	}
	toolInsights := models.ToolInsights{
		ErrorRatePct:            errPct,
		TruncatedCount:          agg.truncCalls,
		MCPCallCount:            agg.mcpCalls,
		TruncatedExcessCarryUSD: truncCost,
	}
	cacheInsights := models.CacheInsights{
		OverallCacheHitRate:             hit,
		WarmCacheHitRate:                &warmVal,
		ColdMissCount:                   agg.coldCnt,
		ColdMissByCause:                 agg.causes,
		LongContextGenerations:          agg.longTurns,
		SurchargeLongContextGenerations: agg.surTurns,
		SurchargeExtraCostUSD:           surchargeCost,
	}
	wasteLedger := models.WasteLedger{
		TotalWasteUSD:        wasteUSD,
		ColdMissCount:        agg.coldCnt,
		ColdMissExtraCostUSD: coldCost,
		DuplicateReadCount:   agg.dupCnt,
		DuplicateReadTokens:  agg.dupTok,
		DuplicateReadCostUSD: dupCost,
	}
	pConf := "exact"
	if agg.estTurns > 0 {
		if agg.estTurns >= cPriced.Generations && cPriced.Generations > 0 {
			pConf = "estimated_auto"
		} else {
			pConf = "mixed"
		}
	}

	govSummary := models.Summary{
		SessionCount:                      agg.sessionCount,
		Generations:                       cPriced.Generations,
		ParentGenerations:                 pPriced.Generations,
		SubagentGenerations:               sPriced.Generations,
		UserTurns:                         agg.userTurns,
		ToolCallCount:                     agg.toolCalls,
		ToolErrorCount:                    agg.toolErrors,
		SubagentCount:                     agg.subagentCount,
		TotalNewInputTokens:               cPriced.TotalNewInputTokens,
		TotalCacheReadTokens:              cPriced.TotalCacheReadTokens,
		TotalPromptTokens:                 cPriced.TotalPromptTokens,
		TotalOutputTokens:                 cPriced.TotalOutputTokens,
		WarmNewInputTokens:                agg.warmNew,
		WarmCacheReadTokens:               agg.warmCache,
		PeakContextTokens:                 agg.peakCtx,
		OverallCacheHitRate:               hit,
		WarmCacheHitRate:                  &warmVal,
		ActualCostUSD:                     cPriced.ActualCostUSD,
		ParentCostUSD:                     pPriced.ActualCostUSD,
		SubagentCostUSD:                   sPriced.ActualCostUSD,
		ListBaselineCostUSD:               cPriced.ListBaselineCostUSD,
		CacheSavingsUSD:                   cPriced.CacheSavingsUSD,
		CacheSavingsPct:                   cPriced.CacheSavingsPct,
		FlashRightSizePotentialUSD:        flashRightSize,
		ReadOnlyFlashPotentialUSD:         roFlashSave,
		SubagentReadOnlyFlashPotentialUSD: subROFlashSave,
		PricingConfidence:                 pConf,
		EstimatedTurnCount:                agg.estTurns,
		IsoFlashCostUSD:                   cPriced.IsoFlashCostUSD,
		IsoProCostUSD:                     cPriced.IsoProCostUSD,
	}
	gov := insights.BuildGovernanceReport(insights.GovernanceInput{
		Scope:         "branch",
		Summary:       govSummary,
		CacheInsights: cacheInsights,
		SkillInsights: skillInsights,
		ToolInsights:  toolInsights,
		WasteLedger:   wasteLedger,
		SubagentCount: agg.subagentCount,
		PricingConfig: pCfg,
	})

	sort.Slice(agg.sessions, func(i, j int) bool {
		if agg.sessions[i].ActualCostUSD != agg.sessions[j].ActualCostUSD {
			return agg.sessions[i].ActualCostUSD > agg.sessions[j].ActualCostUSD
		}
		return agg.sessions[i].UpdatedAt > agg.sessions[j].UpdatedAt
	})

	slice := models.BranchSlice{
		Branch:                   agg.branch,
		HeadSHA:                  agg.headSHA,
		BranchSource:             agg.branchSource,
		Workspace:                agg.workspace,
		IsDetached:               strings.HasPrefix(agg.branch, "detached@"),
		SessionCount:             agg.sessionCount,
		SubagentCount:            agg.subagentCount,
		Generations:              cPriced.Generations,
		UserTurns:                agg.userTurns,
		TotalPromptTokens:        cPriced.TotalPromptTokens,
		TotalOutputTokens:        cPriced.TotalOutputTokens,
		OverallCacheHitRate:      hit,
		WarmCacheHitPct:          warmPtr,
		ActualCostUSD:            cPriced.ActualCostUSD,
		ParentCostUSD:            pPriced.ActualCostUSD,
		SubagentCostUSD:          sPriced.ActualCostUSD,
		CacheSavingsUSD:          cPriced.CacheSavingsUSD,
		WasteUSD:                 wasteUSD,
		IsoFlashCostUSD:          cPriced.IsoFlashCostUSD,
		IsoProCostUSD:            cPriced.IsoProCostUSD,
		OptimizationPotentialUSD: gov.TotalOptimizationPotentialUSD,
		Grade:                    gov.Grade,
		Score:                    gov.Score,
		UpdatedAt:                agg.updatedAt,
		Sessions:                 agg.sessions,
	}
	return slice, gov
}

func buildBranchPRMarkdown(report models.BranchFinops) string {
	s := report.ActiveSlice
	branchLabel := s.Branch
	if branchLabel == "" {
		branchLabel = "(unassigned)"
	}
	if s.HeadSHA != "" {
		branchLabel = fmt.Sprintf("`%s` (`%s`)", branchLabel, s.HeadSHA)
	} else {
		branchLabel = fmt.Sprintf("`%s`", branchLabel)
	}

	warmStr := fmt.Sprintf("%.1f%%", s.OverallCacheHitRate)
	if s.WarmCacheHitPct != nil {
		warmStr = fmt.Sprintf("%.1f%%", *s.WarmCacheHitPct)
	}

	commitRow := ""
	if s.CommitCount > 0 {
		aheadNote := "total reachable"
		if s.CommitsAheadOfBase {
			aheadNote = "ahead of base"
		}
		commitRow = fmt.Sprintf("| **Commits** | %d (%s) · **$%.4f / commit** |\n", s.CommitCount, aheadNote, s.CostPerCommitUSD)
	}

	lines := []string{
		"### Antigravity Tracer — Branch FinOps Summary",
		"",
		"| Metric | Value |",
		"| :--- | :--- |",
		fmt.Sprintf("| **Branch** | %s |", branchLabel),
		fmt.Sprintf("| **Sessions** | %d root + %d subagent (%d generations) |", s.SessionCount, s.SubagentCount, s.Generations),
	}
	if commitRow != "" {
		lines = append(lines, strings.TrimSuffix(commitRow, "\n"))
	}
	lines = append(lines,
		fmt.Sprintf("| **Actual Spend** | **$%.4f** (Parent $%.4f · Subagents $%.4f) |", s.ActualCostUSD, s.ParentCostUSD, s.SubagentCostUSD),
		fmt.Sprintf("| **Prefix Cache Saved** | $%.4f (%s warm hit rate) |", s.CacheSavingsUSD, warmStr),
		fmt.Sprintf("| **Avoidable Waste** | $%.4f |", s.WasteUSD),
		fmt.Sprintf("| **Hygiene Grade** | **%s** (%d/100) |", s.Grade, s.Score),
	)
	if s.OptimizationPotentialUSD > 0 {
		lines = append(lines, "", fmt.Sprintf("> Reclaimable waterfall optimization potential on this branch: **$%.4f**.", s.OptimizationPotentialUSD))
	}
	return strings.Join(lines, "\n")
}

func buildDemoBranchFinops(dataDir, cwd, requestedBranch string, global bool) models.BranchFinops {
	dp := GetDemoTelemetry(dataDir, nil)
	ws := cwd
	if ws == "" {
		ws = "/workspace/acme-finops-router"
	}
	mainBranch := requestedBranch
	if mainBranch == "" {
		mainBranch = "feat/finops-v060"
	}
	warmFeat := 83.4
	warmMain := 86.2
	nowISO := dp.GeneratedAt

	featSlice := models.BranchSlice{
		Branch:                   mainBranch,
		HeadSHA:                  "a1b2c3d4e5f6",
		BranchSource:             "hook",
		Workspace:                ws,
		SessionCount:             2,
		SubagentCount:            dp.Summary.SubagentCount,
		Generations:              dp.Summary.Generations + 6,
		UserTurns:                dp.Summary.UserTurns + 2,
		CommitCount:              4,
		CommitsAheadOfBase:       true,
		ActualCostUSD:            pricing.RoundUSD(dp.Summary.ActualCostUSD + 0.0420),
		ParentCostUSD:            pricing.RoundUSD(dp.Summary.ParentCostUSD + 0.0420),
		SubagentCostUSD:          dp.Summary.SubagentCostUSD,
		CacheSavingsUSD:          pricing.RoundUSD(dp.Summary.CacheSavingsUSD + 0.0510),
		WasteUSD:                 dp.WasteLedger.TotalWasteUSD,
		IsoFlashCostUSD:          pricing.RoundUSD(dp.Summary.IsoFlashCostUSD + 0.0110),
		IsoProCostUSD:            pricing.RoundUSD(dp.Summary.IsoProCostUSD + 0.0420),
		TotalPromptTokens:        dp.Summary.TotalPromptTokens + 112000,
		TotalOutputTokens:        dp.Summary.TotalOutputTokens + 2400,
		OverallCacheHitRate:      dp.Summary.OverallCacheHitRate,
		WarmCacheHitPct:          &warmFeat,
		OptimizationPotentialUSD: dp.Governance.TotalOptimizationPotentialUSD,
		Grade:                    dp.Governance.Grade,
		Score:                    dp.Governance.Score,
		UpdatedAt:                nowISO,
		Sessions: []models.AccountSessionRow{
			{
				ConversationID:      "demo-local-session",
				Title:               dp.Title,
				Cwd:                 ws,
				GitBranch:           mainBranch,
				HeadSHA:             "a1b2c3d4e5f6",
				BranchSource:        "hook",
				UpdatedAt:           nowISO,
				ActiveModel:         dp.ActiveModel,
				UserTurns:           dp.Summary.UserTurns,
				Generations:         dp.Summary.Generations,
				SubagentCount:       dp.Summary.SubagentCount,
				TotalPromptTokens:   dp.Summary.TotalPromptTokens,
				OverallCacheHitRate: dp.Summary.OverallCacheHitRate,
				WarmCacheHitPct:     &warmFeat,
				ActualCostUSD:       dp.Summary.ActualCostUSD,
				CacheSavingsUSD:     dp.Summary.CacheSavingsUSD,
				WasteUSD:            dp.WasteLedger.TotalWasteUSD,
				IsoFlashCostUSD:     dp.Summary.IsoFlashCostUSD,
				IsoProCostUSD:       dp.Summary.IsoProCostUSD,
				PricingConfidence:   "exact",
				Grade:               dp.Governance.Grade,
				Score:               dp.Governance.Score,
			},
		},
	}
	featSlice.CostPerCommitUSD = pricing.RoundUSD(featSlice.ActualCostUSD / 4.0)

	baseSlice := models.BranchSlice{
		Branch:              "main",
		HeadSHA:             "90e1f2a3b4c5",
		BranchSource:        "hook",
		Workspace:           ws,
		SessionCount:        1,
		SubagentCount:       0,
		Generations:         6,
		UserTurns:           3,
		CommitCount:         18,
		CommitsAheadOfBase:  false,
		CostPerCommitUSD:    pricing.RoundUSD(0.0195 / 18.0),
		TotalPromptTokens:   92400,
		TotalOutputTokens:   1850,
		OverallCacheHitRate: 79.4,
		WarmCacheHitPct:     &warmMain,
		ActualCostUSD:       0.0195,
		ParentCostUSD:       0.0195,
		SubagentCostUSD:     0,
		CacheSavingsUSD:     0.0164,
		IsoFlashCostUSD:     0.0195,
		IsoProCostUSD:       0.0790,
		Grade:               "A",
		Score:               96,
		UpdatedAt:           time.Now().Add(-18 * time.Hour).UTC().Format(time.RFC3339Nano),
		Sessions:            []models.AccountSessionRow{},
	}

	report := models.BranchFinops{
		Mode:              "demo",
		GeneratedAt:       nowISO,
		Workspace:         ws,
		RepoRoot:          ws,
		TargetBranch:      mainBranch,
		HeadSHA:           featSlice.HeadSHA,
		Global:            global,
		ActiveSlice:       featSlice,
		AllBranches:       []models.BranchSlice{featSlice, baseSlice},
		UnattributedCount: 0,
		UnattributedUSD:   0,
		Governance:        dp.Governance,
	}
	report.PRMarkdownSummary = buildBranchPRMarkdown(report)
	return report
}

func FormatBranchCLI(report models.BranchFinops, useColor bool) string {
	ansi := func(code, s string) string {
		if !useColor {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	cBold := func(s string) string { return ansi("1", s) }
	cDim := func(s string) string { return ansi("2", s) }
	cEmerald := func(s string) string { return ansi("32", s) }
	cAmber := func(s string) string { return ansi("33", s) }
	cRose := func(s string) string { return ansi("31", s) }
	cCyan := func(s string) string { return ansi("36", s) }

	s := report.ActiveSlice
	gradeBadge := fmt.Sprintf("%s (%d/100)", s.Grade, s.Score)
	switch s.Grade {
	case "A", "B":
		gradeBadge = cEmerald(gradeBadge)
	case "C", "D":
		gradeBadge = cAmber(gradeBadge)
	default:
		gradeBadge = cRose(gradeBadge)
	}

	branchName := report.TargetBranch
	if branchName == "" {
		branchName = "(no git branch detected)"
	}
	if report.HeadSHA != "" {
		branchName = fmt.Sprintf("%s @ %s", branchName, report.HeadSHA)
	}
	scopeLabel := report.RepoRoot
	if scopeLabel == "" {
		scopeLabel = report.Workspace
	}
	if report.Global {
		scopeLabel = "global (all workspaces)"
	} else if scopeLabel == "" {
		scopeLabel = "(current workspace)"
	}

	warmStr := fmt.Sprintf("%.1f%% overall", s.OverallCacheHitRate)
	if s.WarmCacheHitPct != nil {
		warmStr = fmt.Sprintf("%.1f%% warm (%.1f%% overall)", *s.WarmCacheHitPct, s.OverallCacheHitRate)
	}

	lines := []string{
		fmt.Sprintf("%s  [Hygiene Grade: %s]", cBold("Antigravity Tracer — Git Branch FinOps Attribution"), gradeBadge),
		strings.Repeat("─", 78),
		fmt.Sprintf("Target Branch    : %s", cCyan(branchName)),
		fmt.Sprintf("Repository Scope : %s", scopeLabel),
		fmt.Sprintf("Sessions         : %d root + %d subagent (%d generations · %s prompt tok)", s.SessionCount, s.SubagentCount, s.Generations, insights.FormatInt(s.TotalPromptTokens)),
	}
	if s.CommitCount > 0 {
		aheadLabel := "reachable"
		if s.CommitsAheadOfBase {
			aheadLabel = "ahead of base"
		}
		lines = append(lines, fmt.Sprintf("Branch Commits   : %d (%s) · %s", s.CommitCount, aheadLabel, cCyan(fmt.Sprintf("$%.4f / commit", s.CostPerCommitUSD))))
	}
	lines = append(lines,
		fmt.Sprintf("Actual Spend     : %s (Parent $%.4f · Subagents $%.4f)", cBold(fmt.Sprintf("$%.4f", s.ActualCostUSD)), s.ParentCostUSD, s.SubagentCostUSD),
		fmt.Sprintf("Cache Efficiency : $%.4f saved · %s", s.CacheSavingsUSD, warmStr),
		fmt.Sprintf("Avoidable Waste  : $%.4f · Optimization Potential $%.4f", s.WasteUSD, s.OptimizationPotentialUSD),
	)

	if len(s.Sessions) > 0 {
		lines = append(lines, strings.Repeat("─", 78), cBold(fmt.Sprintf("Sessions on %s (%d)", s.Branch, len(s.Sessions))))
		maxRows := len(s.Sessions)
		if maxRows > 6 {
			maxRows = 6
		}
		for i := 0; i < maxRows; i++ {
			row := s.Sessions[i]
			src := row.BranchSource
			if src == "" {
				src = "auto"
			}
			lines = append(lines, fmt.Sprintf("  • $%.4f  [%s]  %s  %s", row.ActualCostUSD, row.Grade, row.Title, cDim(fmt.Sprintf("(%d gen, %d sub, %s)", row.Generations, row.SubagentCount, src))))
		}
	}

	if len(report.AllBranches) > 1 {
		lines = append(lines, strings.Repeat("─", 78), cBold(fmt.Sprintf("All Attributed Branches (%d)", len(report.AllBranches))))
		maxB := len(report.AllBranches)
		if maxB > 8 {
			maxB = 8
		}
		for i := 0; i < maxB; i++ {
			b := report.AllBranches[i]
			marker := " "
			if b.Branch == report.TargetBranch {
				marker = "*"
			}
			lines = append(lines, fmt.Sprintf(" %s %-28s  $%.4f  (%d sess, %d sub, Grade %s)", marker, b.Branch, b.ActualCostUSD, b.SessionCount, b.SubagentCount, b.Grade))
		}
	}

	if report.UnattributedCount > 0 {
		lines = append(lines,
			strings.Repeat("─", 78),
			cDim(fmt.Sprintf("Note: %d pre-checkout/unattributed session(s) ($%.4f) excluded rather than misattributed.", report.UnattributedCount, report.UnattributedUSD)),
		)
	}
	return strings.Join(lines, "\n")
}
