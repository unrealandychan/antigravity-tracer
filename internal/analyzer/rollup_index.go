// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/gitref"
	"github.com/unrealandychan/antigravity-tracer/internal/guard"
	"github.com/unrealandychan/antigravity-tracer/internal/insights"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

const rollupIndexVersion = 5

var (
	gitCheckoutBranchRe = regexp.MustCompile(`(?m)\bgit\s+(?:checkout\s+-[bB]|switch\s+-[cC])\s+['"]?([A-Za-z0-9._/@-]+)['"]?`)
	gitSwitchedBranchRe = regexp.MustCompile(`(?m)Switched to (?:a new )?branch ['"]([^'"\r\n]+)['"]`)
	gitOnBranchRe       = regexp.MustCompile(`(?m)^On branch ([A-Za-z0-9._/@-]+)\s*$`)
)

func isValidGitBranchName(b string) bool {
	b = strings.TrimSpace(b)
	if b == "" || len(b) > 200 || strings.HasPrefix(b, "-") || strings.HasPrefix(b, "/") || strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".lock") {
		return false
	}
	if strings.Contains(b, "..") || strings.Contains(b, "//") || strings.ContainsAny(b, " \t\r\n~^:?*[\\") {
		return false
	}
	return true
}

func extractTranscriptGitBranch(text string) string {
	if text == "" || (!strings.Contains(text, "branch") && !strings.Contains(text, "git ")) {
		return ""
	}
	var last string
	if matches := gitCheckoutBranchRe.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		if cand := matches[len(matches)-1][1]; isValidGitBranchName(cand) {
			last = cand
		}
	}
	if matches := gitSwitchedBranchRe.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		if cand := matches[len(matches)-1][1]; isValidGitBranchName(cand) {
			last = cand
		}
	}
	if matches := gitOnBranchRe.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		if cand := matches[len(matches)-1][1]; isValidGitBranchName(cand) {
			last = cand
		}
	}
	return last
}

type PendingToolCall struct {
	Name           string `json:"n"`
	Category       string `json:"c"`
	MCPServer      string `json:"m,omitempty"`
	RangeKey       string `json:"rk,omitempty"`
	IsDupRead      bool   `json:"dr,omitempty"`
	SkillName      string `json:"sn,omitempty"`
	SkillScope     string `json:"ss,omitempty"`
	IsEntrySkillMd bool   `json:"se,omitempty"`
}

type TailCursorState struct {
	FirstStepSeen     bool              `json:"fs,omitempty"`
	FirstStepType     string            `json:"ft,omitempty"`
	CurrentTurnModel  string            `json:"cm,omitempty"`
	PrevTurnModel     string            `json:"pm,omitempty"`
	PrevPromptTokens  int64             `json:"pp,omitempty"`
	PrevCreatedMs     int64             `json:"pt,omitempty"`
	PendingUserBytes  int64             `json:"ub,omitempty"`
	PendingCompaction bool              `json:"pc,omitempty"`
	ActiveDupTokens   int64             `json:"adt,omitempty"`
	ActiveTruncTokens int64             `json:"att,omitempty"`
	ActiveSkillTokens map[string]int64  `json:"ast,omitempty"`
	SeenReadRanges    map[string]bool   `json:"sr,omitempty"`
	PendingTools      []PendingToolCall `json:"pq,omitempty"`
}

type RollupSkillStat struct {
	SkillName      string      `json:"n"`
	Scope          string      `json:"s"`
	ReadCount      int         `json:"r"`
	BytesRead      int64       `json:"b"`
	EntryBytes     int64       `json:"eb,omitempty"`
	EntryReads     int         `json:"er,omitempty"`
	ReferenceReads int         `json:"rr,omitempty"`
	CarryTokens    [4][2]int64 `json:"ct,omitempty"`
}

type RollupToolStat struct {
	Name             string      `json:"n"`
	Category         string      `json:"c"`
	MCPServer        string      `json:"m,omitempty"`
	Calls            int         `json:"cl"`
	Errors           int         `json:"er,omitempty"`
	TruncatedCalls   int         `json:"tr,omitempty"`
	TotalOutputBytes int64       `json:"ob,omitempty"`
	ActiveCarryTok   int64       `json:"act,omitempty"`
	CarryTokens      [4][2]int64 `json:"ct,omitempty"`
}

type SessionSummaryRecord struct {
	ConversationID       string                               `json:"id"`
	TranscriptPath       string                               `json:"tp"`
	ConvDir              string                               `json:"cd,omitempty"`
	MtimeNano            int64                                `json:"mt"`
	Size                 int64                                `json:"sz"`
	ByteOffset           int64                                `json:"bo"`
	Title                string                               `json:"ti"`
	Cwd                  string                               `json:"cw,omitempty"`
	GitBranch            string                               `json:"gb,omitempty"`
	HeadSHA              string                               `json:"sha,omitempty"`
	BranchSource         string                               `json:"gbs,omitempty"`
	ActiveModel          string                               `json:"am,omitempty"`
	StartedAt            string                               `json:"sa,omitempty"`
	UpdatedAt            string                               `json:"ua"`
	UpdatedAtMs          int64                                `json:"um"`
	IsLikelySubagent     bool                                 `json:"sub,omitempty"`
	IsReadOnlySubagent   bool                                 `json:"ros,omitempty"`
	HasNonReadOnlyTool   bool                                 `json:"nrt,omitempty"`
	ReadOnlyToolCalls    int                                  `json:"rtc,omitempty"`
	SpawnedChildIDs      []string                             `json:"ch,omitempty"`
	Buckets              [4][2]pricing.TokenBucket            `json:"bk"`
	ReadOnlyBuckets      [4][2]pricing.TokenBucket            `json:"rob,omitempty"`
	DayBuckets           map[string][4][2]pricing.TokenBucket `json:"db,omitempty"`
	WarmNewInputTokens   int64                                `json:"wn,omitempty"`
	WarmCacheReadTokens  int64                                `json:"wc,omitempty"`
	PeakContextTokens    int64                                `json:"pk,omitempty"`
	LatestContextTokens  int64                                `json:"lc,omitempty"`
	BaselineSystemTokens int64                                `json:"bs,omitempty"`
	UserTurns            int                                  `json:"ut,omitempty"`
	Generations          int                                  `json:"gn,omitempty"`
	EstimatedTurns       int                                  `json:"et,omitempty"`
	LongContextTurns     int                                  `json:"lt,omitempty"`
	SurchargeTurns       int                                  `json:"st,omitempty"`
	ToolCalls            int                                  `json:"tc,omitempty"`
	ToolErrors           int                                  `json:"te,omitempty"`
	TruncatedCalls       int                                  `json:"trc,omitempty"`
	MCPCalls             int                                  `json:"mcp,omitempty"`
	Compactions          int                                  `json:"cp,omitempty"`
	ColdMissCount        int                                  `json:"cmc,omitempty"`
	ColdMissByCause      map[string]int                       `json:"cmb,omitempty"`
	ColdMissExcessNew    [4][2]int64                          `json:"cme,omitempty"`
	DuplicateReads       int                                  `json:"drc,omitempty"`
	DuplicateReadTokens  int64                                `json:"drt,omitempty"`
	DupReadCarryTokens   [4][2]int64                          `json:"drcy,omitempty"`
	TruncCarryTokens     [4][2]int64                          `json:"trcy,omitempty"`
	Skills               []RollupSkillStat                    `json:"sk,omitempty"`
	Slash                []models.SlashWorkflowUsage          `json:"sl,omitempty"`
	Tools                []RollupToolStat                     `json:"tl,omitempty"`
	Tail                 TailCursorState                      `json:"tail"`
}

type RollupIndexDoc struct {
	Version int                             `json:"version"`
	Entries map[string]SessionSummaryRecord `json:"entries"`
}

type rollupMemCacheItem struct {
	mtimeNano int64
	size      int64
	entries   map[string]SessionSummaryRecord
}

var (
	rollupMu       sync.Mutex
	rollupMemCache = make(map[string]rollupMemCacheItem)
)

func cloneSessionSummaryRecord(src SessionSummaryRecord) SessionSummaryRecord {
	cp := src
	if src.SpawnedChildIDs != nil {
		cp.SpawnedChildIDs = append([]string(nil), src.SpawnedChildIDs...)
	}
	if src.DayBuckets != nil {
		cp.DayBuckets = make(map[string][4][2]pricing.TokenBucket, len(src.DayBuckets))
		for k, v := range src.DayBuckets {
			cp.DayBuckets[k] = v
		}
	}
	if src.ColdMissByCause != nil {
		cp.ColdMissByCause = make(map[string]int, len(src.ColdMissByCause))
		for k, v := range src.ColdMissByCause {
			cp.ColdMissByCause[k] = v
		}
	}
	if src.Skills != nil {
		cp.Skills = append([]RollupSkillStat(nil), src.Skills...)
	}
	if src.Slash != nil {
		cp.Slash = append([]models.SlashWorkflowUsage(nil), src.Slash...)
	}
	if src.Tools != nil {
		cp.Tools = append([]RollupToolStat(nil), src.Tools...)
	}
	if src.Tail.ActiveSkillTokens != nil {
		cp.Tail.ActiveSkillTokens = make(map[string]int64, len(src.Tail.ActiveSkillTokens))
		for k, v := range src.Tail.ActiveSkillTokens {
			cp.Tail.ActiveSkillTokens[k] = v
		}
	}
	if src.Tail.SeenReadRanges != nil {
		cp.Tail.SeenReadRanges = make(map[string]bool, len(src.Tail.SeenReadRanges))
		for k, v := range src.Tail.SeenReadRanges {
			cp.Tail.SeenReadRanges[k] = v
		}
	}
	if src.Tail.PendingTools != nil {
		cp.Tail.PendingTools = append([]PendingToolCall(nil), src.Tail.PendingTools...)
	}
	return cp
}

func cloneRollupEntries(src map[string]SessionSummaryRecord) map[string]SessionSummaryRecord {
	cp := make(map[string]SessionSummaryRecord, len(src))
	for k, v := range src {
		cp[k] = cloneSessionSummaryRecord(v)
	}
	return cp
}

func loadRollupIndex(dataDir string) map[string]SessionSummaryRecord {
	if dataDir == "" {
		return make(map[string]SessionSummaryRecord)
	}
	indexPath := filepath.Join(dataDir, "rollup-index.json")
	st, err := os.Stat(indexPath)
	if err != nil {
		return make(map[string]SessionSummaryRecord)
	}
	mt := st.ModTime().UnixNano()
	sz := st.Size()

	rollupMu.Lock()
	if hit, ok := rollupMemCache[indexPath]; ok && hit.mtimeNano == mt && hit.size == sz {
		cp := cloneRollupEntries(hit.entries)
		rollupMu.Unlock()
		return cp
	}
	rollupMu.Unlock()

	raw, err := os.ReadFile(indexPath)
	if err != nil {
		return make(map[string]SessionSummaryRecord)
	}
	var doc RollupIndexDoc
	if json.Unmarshal(raw, &doc) != nil || doc.Version != rollupIndexVersion || doc.Entries == nil {
		return make(map[string]SessionSummaryRecord)
	}

	rollupMu.Lock()
	rollupMemCache[indexPath] = rollupMemCacheItem{mtimeNano: mt, size: sz, entries: cloneRollupEntries(doc.Entries)}
	rollupMu.Unlock()

	return cloneRollupEntries(doc.Entries)
}

func saveRollupIndex(dataDir string, entries map[string]SessionSummaryRecord) {
	if dataDir == "" {
		return
	}
	indexPath := filepath.Join(dataDir, "rollup-index.json")
	doc := RollupIndexDoc{
		Version: rollupIndexVersion,
		Entries: entries,
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return
	}
	if meta.AtomicWriteFile(indexPath, raw, 0o600) == nil {
		if st, err := os.Stat(indexPath); err == nil {
			rollupMu.Lock()
			rollupMemCache[indexPath] = rollupMemCacheItem{mtimeNano: st.ModTime().UnixNano(), size: st.Size(), entries: cloneRollupEntries(entries)}
			rollupMu.Unlock()
		}
		legacyPath := filepath.Join(dataDir, "transcript-index.json")
		_ = os.Remove(legacyPath)
	}
}

func newBlankSummaryRecord(convID, transcriptPath, convDir string) SessionSummaryRecord {
	return SessionSummaryRecord{
		ConversationID:  convID,
		TranscriptPath:  transcriptPath,
		ConvDir:         convDir,
		Title:           "Session Transcript",
		SpawnedChildIDs: []string{},
		DayBuckets:      make(map[string][4][2]pricing.TokenBucket),
		ColdMissByCause: map[string]int{},
		Tail: TailCursorState{
			ActiveSkillTokens: make(map[string]int64),
			SeenReadRanges:    make(map[string]bool),
		},
	}
}

func resetActiveCarry(rec *SessionSummaryRecord) {
	rec.Tail.ActiveDupTokens = 0
	rec.Tail.ActiveTruncTokens = 0
	for k := range rec.Tail.ActiveSkillTokens {
		delete(rec.Tail.ActiveSkillTokens, k)
	}
	for i := range rec.Tools {
		rec.Tools[i].ActiveCarryTok = 0
	}
}

func addSpawnedChildID(rec *SessionSummaryRecord, id string) {
	if id == "" {
		return
	}
	for _, existing := range rec.SpawnedChildIDs {
		if existing == id {
			return
		}
	}
	rec.SpawnedChildIDs = append(rec.SpawnedChildIDs, id)
}

func applyLineToRecord(rec *SessionSummaryRecord, line []byte, loc *time.Location) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return
	}
	lineStr := string(trimmed)
	if strings.Contains(lineStr, "Created the following subagent") || strings.Contains(lineStr, `"invoke_subagent"`) || strings.Contains(lineStr, "conversationId") || strings.Contains(lineStr, "conversation_id") {
		for _, m := range spawnEscapedRe.FindAllStringSubmatch(lineStr, -1) {
			addSpawnedChildID(rec, m[1])
		}
		for _, m := range spawnLineIDRe.FindAllStringSubmatch(lineStr, -1) {
			if m[1] != rec.ConversationID {
				addSpawnedChildID(rec, m[1])
			}
		}
	}

	var step rawStep
	if json.Unmarshal(trimmed, &step) != nil {
		return
	}

	if !rec.Tail.FirstStepSeen && step.Type != "" {
		rec.Tail.FirstStepSeen = true
		rec.Tail.FirstStepType = step.Type
	}
	if step.CreatedAt != "" {
		if rec.StartedAt == "" {
			rec.StartedAt = step.CreatedAt
		}
	}

	if rec.DayBuckets == nil {
		rec.DayBuckets = make(map[string][4][2]pricing.TokenBucket)
	}
	if rec.ColdMissByCause == nil {
		rec.ColdMissByCause = make(map[string]int)
	}
	if rec.Tail.ActiveSkillTokens == nil {
		rec.Tail.ActiveSkillTokens = make(map[string]int64)
	}
	if rec.Tail.SeenReadRanges == nil {
		rec.Tail.SeenReadRanges = make(map[string]bool)
	}

	switch step.Type {
	case "USER_INPUT":
		rec.Tail.PendingTools = nil
		rec.UserTurns++
		contentStr := step.Content
		if rec.Title == "" || rec.Title == "Session Transcript" || rec.Title == "Delegated Subagent Session" {
			cleaned := strings.ReplaceAll(contentStr, "<USER_REQUEST>", "")
			if idx := strings.Index(cleaned, "</USER_REQUEST>"); idx >= 0 {
				cleaned = cleaned[:idx]
			}
			cleaned = strings.Join(strings.Fields(cleaned), " ")
			if cleaned != "" {
				runes := []rune(cleaned)
				if len(runes) > 72 {
					rec.Title = string(runes[:69]) + "..."
				} else {
					rec.Title = cleaned
				}
			}
		}
		if m := modelSettingRe.FindStringSubmatch(contentStr); m != nil {
			if slug := normalizeDisplayModelSlug(m[1]); slug != "" {
				rec.Tail.CurrentTurnModel = slug
			}
		}
		for _, wf := range insights.ParseSlashWorkflowsFromInput(contentStr) {
			found := false
			for i := range rec.Slash {
				if rec.Slash[i].Name == wf {
					rec.Slash[i].Count++
					found = true
					break
				}
			}
			if !found {
				rec.Slash = append(rec.Slash, models.SlashWorkflowUsage{Name: wf, Count: 1})
			}
		}
		rec.Tail.PendingUserBytes += int64(len(contentStr))

	case "CONTEXT_SUMMARY", "CHECKPOINT":
		rec.Tail.PendingTools = nil
		rec.Compactions++
		rec.Tail.PendingCompaction = true
		resetActiveCarry(rec)
		clear(rec.Tail.SeenReadRanges)

		inTok, cacheTok, outTok := extractStepTokens(step)
		if inTok > 0 || cacheTok > 0 || outTok > 0 {
			stepTsMs, hasStepTs := parseISOToMs(step.CreatedAt)
			turnModel := strings.TrimSpace(step.ModelName)
			if turnModel == "" {
				turnModel = strings.TrimSpace(step.Model)
			}
			if strings.EqualFold(turnModel, "inherit") || turnModel == "" {
				if rec.Tail.CurrentTurnModel != "" {
					turnModel = rec.Tail.CurrentTurnModel
				} else if rec.ActiveModel != "" {
					turnModel = rec.ActiveModel
				} else {
					turnModel = "auto"
				}
			}
			promptTok := inTok + cacheTok
			tierID := pricing.ClassifyModelTier(turnModel)
			tierIdx := pricing.TierIndex(tierID)
			isLong := promptTok > pricing.LongContextThresholdTokens
			cliffIdx := 0
			if isLong {
				cliffIdx = 1
				rec.LongContextTurns++
				if tierID == "pro" || tierID == "balanced-medium" {
					rec.SurchargeTurns++
				}
			}
			if pricing.IsEstimatedModelTier(turnModel) {
				rec.EstimatedTurns++
			}
			bk := &rec.Buckets[tierIdx][cliffIdx]
			bk.Generations++
			bk.UncachedInput += inTok
			bk.CacheRead += cacheTok
			bk.Output += outTok

			dayKey := ""
			if hasStepTs {
				dayKey = time.UnixMilli(stepTsMs).In(loc).Format("2006-01-02")
			} else if rec.UpdatedAtMs > 0 {
				dayKey = time.UnixMilli(rec.UpdatedAtMs).In(loc).Format("2006-01-02")
			}
			if dayKey != "" {
				db := rec.DayBuckets[dayKey]
				db[tierIdx][cliffIdx].Generations++
				db[tierIdx][cliffIdx].UncachedInput += inTok
				db[tierIdx][cliffIdx].CacheRead += cacheTok
				db[tierIdx][cliffIdx].Output += outTok
				rec.DayBuckets[dayKey] = db
			}
			rec.Generations++
			rec.LatestContextTokens = promptTok
			if promptTok > rec.PeakContextTokens {
				rec.PeakContextTokens = promptTok
			}
			rec.Tail.PrevPromptTokens = promptTok
		}

	case "PLANNER_RESPONSE":
		rec.Tail.PendingTools = nil
		stepTsMs, hasStepTs := parseISOToMs(step.CreatedAt)
		stepExplicitModel := strings.TrimSpace(step.ModelName)
		if stepExplicitModel == "" {
			stepExplicitModel = strings.TrimSpace(step.Model)
		}
		if strings.EqualFold(stepExplicitModel, "inherit") {
			stepExplicitModel = ""
		}
		turnModel := rec.Tail.CurrentTurnModel
		if stepExplicitModel != "" {
			turnModel = stepExplicitModel
		}
		if turnModel == "" {
			if rec.ActiveModel != "" {
				turnModel = rec.ActiveModel
			} else {
				turnModel = "auto"
			}
		}
		rec.ActiveModel = turnModel

		inTok, cacheTok, outTok := extractStepTokens(step)
		promptTok := inTok + cacheTok

		tierID := pricing.ClassifyModelTier(turnModel)
		tierIdx := pricing.TierIndex(tierID)
		isLong := promptTok > pricing.LongContextThresholdTokens
		cliffIdx := 0
		if isLong {
			cliffIdx = 1
			rec.LongContextTurns++
			if tierID == "pro" || tierID == "balanced-medium" {
				rec.SurchargeTurns++
			}
		}
		isEst := pricing.IsEstimatedModelTier(turnModel)
		if isEst {
			rec.EstimatedTurns++
		}

		compactedThisTurn := false
		if rec.Tail.PendingCompaction {
			compactedThisTurn = true
			rec.Tail.PendingCompaction = false
			resetActiveCarry(rec)
		} else if rec.Generations > 0 && rec.Tail.PrevPromptTokens > 10000 && promptTok < int64(float64(rec.Tail.PrevPromptTokens)*0.65) {
			compactedThisTurn = true
			rec.Compactions++
			resetActiveCarry(rec)
			clear(rec.Tail.SeenReadRanges)
		}

		if rec.Generations == 0 {
			estUser := int64(math.Round(float64(rec.Tail.PendingUserBytes) / 4.0))
			if estUser > promptTok {
				estUser = promptTok
			}
			base := promptTok - estUser
			if base < 0 {
				base = 0
			}
			rec.BaselineSystemTokens = base
		} else if !compactedThisTurn {
			rec.WarmNewInputTokens += inTok
			rec.WarmCacheReadTokens += cacheTok
			if true {
				if rec.Tail.ActiveDupTokens > 0 {
					rec.DupReadCarryTokens[tierIdx][cliffIdx] += rec.Tail.ActiveDupTokens
				}
				if rec.Tail.ActiveTruncTokens > 0 {
					rec.TruncCarryTokens[tierIdx][cliffIdx] += rec.Tail.ActiveTruncTokens
				}
				for skIdx := range rec.Skills {
					if tok := rec.Tail.ActiveSkillTokens[rec.Skills[skIdx].SkillName]; tok > 0 {
						rec.Skills[skIdx].CarryTokens[tierIdx][cliffIdx] += tok
					}
				}
				for tlIdx := range rec.Tools {
					if rec.Tools[tlIdx].ActiveCarryTok > 0 {
						rec.Tools[tlIdx].CarryTokens[tierIdx][cliffIdx] += rec.Tools[tlIdx].ActiveCarryTok
					}
				}

				cacheHitRatio := 0.0
				if promptTok > 0 {
					cacheHitRatio = float64(cacheTok) / float64(promptTok)
				}
				if promptTok >= 6144 && cacheHitRatio < 0.50 {
					cause := "prefix_mutation"
					var gapSec float64
					if rec.Tail.PrevCreatedMs > 0 && hasStepTs {
						gapSec = float64(stepTsMs-rec.Tail.PrevCreatedMs) / 1000.0
					}
					if rec.Tail.PrevTurnModel != "" && turnModel != "" && rec.Tail.PrevTurnModel != turnModel {
						cause = "model_switch"
					} else if gapSec >= 300 {
						cause = "ttl_expiry"
					}
					rec.ColdMissCount++
					rec.ColdMissByCause[cause]++
					targetCached := int64(math.Round(float64(promptTok) * 0.88))
					if targetCached > cacheTok {
						rec.ColdMissExcessNew[tierIdx][cliffIdx] += targetCached - cacheTok
					}
				}
			}
		}
		rec.Tail.PendingUserBytes = 0

		isReadOnlyExp := len(step.ToolCalls) > 0
		for _, call := range step.ToolCalls {
			if insights.IsReadOnlyInspectionTool(call.Name) {
				rec.ReadOnlyToolCalls++
			} else {
				isReadOnlyExp = false
				if call.Name != "send_message" {
					rec.HasNonReadOnlyTool = true
				}
			}
		}

		bk := &rec.Buckets[tierIdx][cliffIdx]
		bk.Generations++
		bk.UncachedInput += inTok
		bk.CacheRead += cacheTok
		bk.Output += outTok

		if !isEst && isReadOnlyExp && (tierID == "pro" || tierID == "balanced-medium") {
			rob := &rec.ReadOnlyBuckets[tierIdx][cliffIdx]
			rob.Generations++
			rob.UncachedInput += inTok
			rob.CacheRead += cacheTok
			rob.Output += outTok
		}

		dayKey := ""
		if hasStepTs {
			dayKey = time.UnixMilli(stepTsMs).In(loc).Format("2006-01-02")
		} else if rec.UpdatedAtMs > 0 {
			dayKey = time.UnixMilli(rec.UpdatedAtMs).In(loc).Format("2006-01-02")
		}
		if dayKey != "" {
			db := rec.DayBuckets[dayKey]
			db[tierIdx][cliffIdx].Generations++
			db[tierIdx][cliffIdx].UncachedInput += inTok
			db[tierIdx][cliffIdx].CacheRead += cacheTok
			db[tierIdx][cliffIdx].Output += outTok
			rec.DayBuckets[dayKey] = db
		}

		rec.Generations++
		rec.LatestContextTokens = promptTok
		if promptTok > rec.PeakContextTokens {
			rec.PeakContextTokens = promptTok
		}
		rec.Tail.PrevTurnModel = turnModel
		rec.Tail.PrevPromptTokens = promptTok
		if hasStepTs {
			rec.Tail.PrevCreatedMs = stepTsMs
		}

		for _, call := range step.ToolCalls {
			strArgs := make(map[string]string, len(call.Args))
			for k, v := range call.Args {
				strArgs[k] = unquoteArg(v)
			}
			if rec.Cwd == "" {
				if argCwd := strings.TrimSpace(strArgs["Cwd"]); argCwd != "" {
					rec.Cwd = argCwd
				} else if argCwd := strings.TrimSpace(strArgs["cwd"]); argCwd != "" {
					rec.Cwd = argCwd
				}
			}
			if cmdLine := strArgs["CommandLine"]; cmdLine != "" && rec.BranchSource != "hook" {
				if br := extractTranscriptGitBranch(cmdLine); br != "" {
					rec.GitBranch = br
					rec.BranchSource = "transcript"
				}
			}
			tc := insights.ClassifyToolCategory(call.Name, strArgs)
			tName := call.Name
			if tName == "" {
				tName = "tool"
			}
			mcpSrv := ""
			if tc.MCPServer != nil {
				mcpSrv = *tc.MCPServer
			}
			rec.ToolCalls++
			if tc.Category == "mcp" {
				rec.MCPCalls++
			}

			pt := PendingToolCall{
				Name:      tName,
				Category:  tc.Category,
				MCPServer: mcpSrv,
			}
			if cleanPath := strArgs["Path"]; cleanPath != "" {
				normPath := filepath.Clean(cleanPath)
				if call.Name == "edit_file" || call.Name == "write_file" {
					prefix := normPath + ":"
					for k := range rec.Tail.SeenReadRanges {
						if strings.HasPrefix(k, prefix) {
							delete(rec.Tail.SeenReadRanges, k)
						}
					}
				}
				if call.Name == "read_file" || call.Name == "view_file" {
					startL := strArgs["StartLine"]
					if startL == "" {
						startL = "1"
					}
					endL := strArgs["EndLine"]
					if endL == "" {
						endL = "EOF"
					}
					rk := fmt.Sprintf("%s:%s-%s", normPath, startL, endL)
					pt.RangeKey = rk
					if rec.Tail.SeenReadRanges[rk] {
						pt.IsDupRead = true
					}
					rec.Tail.SeenReadRanges[rk] = true
					if skRef := insights.ParseSkillReadPath(cleanPath); skRef != nil {
						pt.SkillName = skRef.SkillName
						pt.SkillScope = skRef.Scope
						pt.IsEntrySkillMd = skRef.IsEntrySkillMd
					}
				}
			}

			foundTool := false
			for idx := range rec.Tools {
				if rec.Tools[idx].Name == tName {
					rec.Tools[idx].Calls++
					foundTool = true
					break
				}
			}
			if !foundTool {
				rec.Tools = append(rec.Tools, RollupToolStat{
					Name:      tName,
					Category:  tc.Category,
					MCPServer: mcpSrv,
					Calls:     1,
				})
			}
			rec.Tail.PendingTools = append(rec.Tail.PendingTools, pt)
		}

	default:
		if len(rec.Tail.PendingTools) > 0 {
			pt := rec.Tail.PendingTools[0]
			rec.Tail.PendingTools = rec.Tail.PendingTools[1:]

			outBytes := int64(len(step.Content))
			estTok := int64(math.Round(float64(outBytes) / 4.0))
			isErr := strings.EqualFold(step.Status, "ERROR")
			isTrunc := len(step.TruncatedFields) > 0
			if isErr {
				rec.ToolErrors++
			}
			if isTrunc {
				rec.TruncatedCalls++
				if outBytes > 16384 {
					rec.Tail.ActiveTruncTokens += int64(math.Round(float64(outBytes-16384) / 4.0))
				}
			}
			if pt.IsDupRead {
				rec.DuplicateReads++
				rec.DuplicateReadTokens += estTok
				rec.Tail.ActiveDupTokens += estTok
			}
			if pt.SkillName != "" {
				skIdx := -1
				for i := range rec.Skills {
					if rec.Skills[i].SkillName == pt.SkillName {
						skIdx = i
						break
					}
				}
				if skIdx < 0 {
					rec.Skills = append(rec.Skills, RollupSkillStat{
						SkillName: pt.SkillName,
						Scope:     pt.SkillScope,
					})
					skIdx = len(rec.Skills) - 1
				}
				sk := &rec.Skills[skIdx]
				sk.ReadCount++
				sk.BytesRead += outBytes
				if pt.IsEntrySkillMd {
					sk.EntryReads++
					if outBytes > sk.EntryBytes {
						sk.EntryBytes = outBytes
					}
				} else {
					sk.ReferenceReads++
				}
				rec.Tail.ActiveSkillTokens[pt.SkillName] += estTok
			}
			for i := range rec.Tools {
				if rec.Tools[i].Name == pt.Name {
					if isErr {
						rec.Tools[i].Errors++
					}
					if isTrunc {
						rec.Tools[i].TruncatedCalls++
					}
					rec.Tools[i].TotalOutputBytes += outBytes
					rec.Tools[i].ActiveCarryTok += estTok
					break
				}
			}
			if childID, _ := parseSubagentReference(step.Content); childID != nil {
				addSpawnedChildID(rec, *childID)
			}
			if rec.BranchSource != "hook" {
				if br := extractTranscriptGitBranch(step.Content); br != "" {
					rec.GitBranch = br
					rec.BranchSource = "transcript"
				}
			}
		}
	}

	isSub := (rec.UserTurns == 0 || rec.Title == "Session Transcript" || rec.Title == "Delegated Subagent Session") && rec.Tail.FirstStepType == "SYSTEM_MESSAGE"
	rec.IsLikelySubagent = isSub
	if isSub && (rec.Title == "" || rec.Title == "Session Transcript") {
		rec.Title = "Delegated Subagent Session"
	}
	rec.IsReadOnlySubagent = rec.ReadOnlyToolCalls >= 1 && !rec.HasNonReadOnlyTool
}

func scanTranscriptIntoRecord(rec *SessionSummaryRecord, startOffset int64, loc *time.Location) error {
	f, err := os.Open(rec.TranscriptPath)
	if err != nil {
		return err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return err
	}
	fileSize := st.Size()
	if fileSize == 0 {
		rec.ByteOffset = 0
		rec.Size = 0
		rec.MtimeNano = st.ModTime().UnixNano()
		return nil
	}

	if startOffset > 0 {
		if startOffset > fileSize {
			startOffset = 0
		} else {
			var b1 [1]byte
			if n, rerr := f.ReadAt(b1[:], startOffset-1); rerr != nil || n != 1 || b1[0] != '\n' {
				startOffset = 0
			}
		}
	}
	if startOffset == 0 {
		fresh := newBlankSummaryRecord(rec.ConversationID, rec.TranscriptPath, rec.ConvDir)
		fresh.Cwd = rec.Cwd
		if rec.ActiveModel != "" && fresh.ActiveModel == "" {
			fresh.ActiveModel = rec.ActiveModel
		}
		if rec.BranchSource == "hook" && rec.GitBranch != "" {
			fresh.GitBranch = rec.GitBranch
			fresh.HeadSHA = rec.HeadSHA
			fresh.BranchSource = "hook"
		}
		*rec = fresh
	}

	if _, err := f.Seek(startOffset, io.SeekStart); err != nil {
		return err
	}

	consumed := startOffset
	buf := make([]byte, 64*1024)
	var pending []byte

	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			for len(chunk) > 0 {
				nl := bytes.IndexByte(chunk, '\n')
				if nl < 0 {
					pending = append(pending, chunk...)
					break
				}
				var fullLine []byte
				if len(pending) > 0 {
					pending = append(pending, chunk[:nl]...)
					fullLine = pending
				} else {
					fullLine = chunk[:nl]
				}
				applyLineToRecord(rec, fullLine, loc)
				consumed += int64(len(fullLine)) + 1
				if len(pending) > 0 {
					pending = pending[:0]
				}
				chunk = chunk[nl+1:]
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}

	if consumed == 0 && len(pending) > 0 {
		trimmed := bytes.TrimSpace(pending)
		if len(trimmed) > 1 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' {
			applyLineToRecord(rec, trimmed, loc)
			consumed = int64(len(pending))
		}
	}

	rec.ByteOffset = consumed
	rec.Size = fileSize
	rec.MtimeNano = st.ModTime().UnixNano()
	rec.UpdatedAtMs = st.ModTime().UnixMilli()
	rec.UpdatedAt = st.ModTime().UTC().Format(time.RFC3339Nano)
	return nil
}

type SyncedPortfolioIndex struct {
	Conversations map[string]*models.ConversationMeta
	Records       map[string]SessionSummaryRecord
	ParentByChild map[string]string
	ChildrenByID  map[string][]string
}

func SyncRollupIndex(opts DiscoverOptions) SyncedPortfolioIndex {
	brainDirs := opts.BrainDirs
	if len(brainDirs) == 0 {
		brainDirs = DiscoverBrainDirs()
	}
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}

	byID := make(map[string]*models.ConversationMeta)
	mtimeByID := make(map[string]int64)

	for _, brainDir := range brainDirs {
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || !uuidRe.MatchString(entry.Name()) {
				continue
			}
			convDir := filepath.Join(brainDir, entry.Name())
			tp := resolveBestTranscriptPath(convDir, "")
			if tp == "" {
				continue
			}
			st, err := os.Stat(tp)
			if err != nil {
				continue
			}
			ms := st.ModTime().UnixMilli()
			prev := byID[entry.Name()]
			if prev == nil || ms > prev.UpdatedAtMs {
				byID[entry.Name()] = &models.ConversationMeta{
					ConversationID: entry.Name(),
					TranscriptPath: tp,
					ConvDir:        convDir,
					UpdatedAtMs:    ms,
					UpdatedAt:      st.ModTime().UTC().Format(time.RFC3339Nano),
					SizeBytes:      st.Size(),
				}
				mtimeByID[entry.Name()] = st.ModTime().UnixNano()
			}
		}
	}

	type hookGitMeta struct {
		branch string
		sha    string
	}
	hookGitByID := make(map[string]hookGitMeta)

	for _, ev := range ReadHookEvents(dataDir) {
		if ev.ConversationID != "" && (ev.GitBranch != "" || ev.HeadSHA != "") {
			cur := hookGitByID[ev.ConversationID]
			if ev.GitBranch != "" {
				cur.branch = ev.GitBranch
			}
			if ev.HeadSHA != "" {
				cur.sha = ev.HeadSHA
			}
			hookGitByID[ev.ConversationID] = cur
		}
		if ev.ConversationID != "" && ev.TranscriptPath != "" {
			if stCheck, err := os.Stat(ev.TranscriptPath); err == nil && !stCheck.IsDir() {
				convDir := filepath.Clean(filepath.Join(filepath.Dir(ev.TranscriptPath), "..", ".."))
				bestPath := resolveBestTranscriptPath(convDir, ev.TranscriptPath)
				if bestPath == "" {
					continue
				}
				st, err := os.Stat(bestPath)
				if err != nil {
					continue
				}
				ms := st.ModTime().UnixMilli()
				prev := byID[ev.ConversationID]
				if prev == nil || ms >= prev.UpdatedAtMs {
					var cwdPtr *string
					if ev.Cwd != "" {
						c := ev.Cwd
						cwdPtr = &c
					} else if prev != nil {
						cwdPtr = prev.Cwd
					}
					mod := ev.ModelName
					if mod == "" && prev != nil {
						mod = prev.ModelName
					}
					byID[ev.ConversationID] = &models.ConversationMeta{
						ConversationID: ev.ConversationID,
						TranscriptPath: bestPath,
						ConvDir:        convDir,
						UpdatedAtMs:    ms,
						UpdatedAt:      st.ModTime().UTC().Format(time.RFC3339Nano),
						SizeBytes:      st.Size(),
						ModelName:      mod,
						Cwd:            cwdPtr,
					}
					mtimeByID[ev.ConversationID] = st.ModTime().UnixNano()
				} else {
					if ev.Cwd != "" {
						c := ev.Cwd
						prev.Cwd = &c
					}
					if ev.ModelName != "" {
						prev.ModelName = ev.ModelName
					}
				}
				continue
			}
		}
		if ev.ConversationID != "" {
			if existing, ok := byID[ev.ConversationID]; ok {
				if ev.Cwd != "" {
					c := ev.Cwd
					existing.Cwd = &c
				}
				if ev.ModelName != "" {
					existing.ModelName = ev.ModelName
				}
			}
		}
	}

	if wmEntries, err := os.ReadDir(filepath.Join(dataDir, "watermarks")); err == nil {
		for _, ent := range wmEntries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
				continue
			}
			cid := strings.TrimSuffix(ent.Name(), ".json")
			if wm, ok := guard.ReadSessionWatermark(dataDir, cid); ok {
				if wm.GitBranch != "" || wm.HeadSHA != "" {
					cur := hookGitByID[cid]
					if cur.branch == "" && wm.GitBranch != "" {
						cur.branch = wm.GitBranch
					}
					if cur.sha == "" && wm.HeadSHA != "" {
						cur.sha = wm.HeadSHA
					}
					hookGitByID[cid] = cur
				}
				if wm.Cwd != "" {
					if existing, ok := byID[cid]; ok && (existing.Cwd == nil || *existing.Cwd == "") {
						c := wm.Cwd
						existing.Cwd = &c
					}
				}
			}
		}
	}

	records := loadRollupIndex(dataDir)
	dirty := false
	loc := time.Now().Location()

	for id := range records {
		if _, exists := byID[id]; !exists {
			delete(records, id)
			dirty = true
		}
	}

	for id, metaItem := range byID {
		mt := mtimeByID[id]
		rec, exists := records[id]
		if !exists || rec.TranscriptPath != metaItem.TranscriptPath {
			rec = newBlankSummaryRecord(id, metaItem.TranscriptPath, metaItem.ConvDir)
			if metaItem.Cwd != nil {
				rec.Cwd = *metaItem.Cwd
			}
			if metaItem.ModelName != "" {
				rec.ActiveModel = metaItem.ModelName
			}
			_ = scanTranscriptIntoRecord(&rec, 0, loc)
			records[id] = rec
			dirty = true
		} else if rec.MtimeNano != mt || rec.Size != metaItem.SizeBytes {
			startOff := rec.ByteOffset
			if metaItem.SizeBytes < rec.ByteOffset {
				startOff = 0
			}
			_ = scanTranscriptIntoRecord(&rec, startOff, loc)
			if metaItem.Cwd != nil && *metaItem.Cwd != "" {
				rec.Cwd = *metaItem.Cwd
			}
			if metaItem.ModelName != "" && (rec.ActiveModel == "" || rec.ActiveModel == "auto") {
				rec.ActiveModel = metaItem.ModelName
			}
			records[id] = rec
			dirty = true
		} else {
			metaChanged := false
			if metaItem.Cwd != nil && *metaItem.Cwd != "" && rec.Cwd != *metaItem.Cwd {
				rec.Cwd = *metaItem.Cwd
				metaChanged = true
			}
			if metaItem.ModelName != "" && (rec.ActiveModel == "" || rec.ActiveModel == "auto") && rec.ActiveModel != metaItem.ModelName {
				rec.ActiveModel = metaItem.ModelName
				metaChanged = true
			}
			if metaChanged {
				records[id] = rec
				dirty = true
			}
		}

		if rec.Cwd != "" && metaItem.Cwd == nil {
			c := rec.Cwd
			metaItem.Cwd = &c
		}
		if rec.ActiveModel != "" && metaItem.ModelName == "" {
			metaItem.ModelName = rec.ActiveModel
		}
		metaItem.Title = rec.Title
		metaItem.IsSubagent = rec.IsLikelySubagent
		if rec.SpawnedChildIDs == nil {
			metaItem.SpawnedChildIDs = []string{}
		} else {
			metaItem.SpawnedChildIDs = rec.SpawnedChildIDs
		}
	}

	parentByChild := make(map[string]string)
	childrenByID := make(map[string][]string)
	for id, rec := range records {
		for _, childID := range rec.SpawnedChildIDs {
			if _, ok := byID[childID]; ok && childID != id {
				parentByChild[childID] = id
				childrenByID[id] = append(childrenByID[id], childID)
			}
		}
	}
	for childID, parentID := range parentByChild {
		if child, ok := byID[childID]; ok {
			child.IsSubagent = true
			child.ParentConversationID = parentID
		}
	}

	for id, hg := range hookGitByID {
		if hg.branch == "" {
			continue
		}
		rec, ok := records[id]
		if !ok {
			continue
		}
		sha := rec.HeadSHA
		if hg.sha != "" {
			sha = hg.sha
		}
		if rec.GitBranch != hg.branch || rec.HeadSHA != sha || rec.BranchSource != "hook" {
			rec.GitBranch = hg.branch
			rec.HeadSHA = sha
			rec.BranchSource = "hook"
			records[id] = rec
			dirty = true
		}
	}

	propagateParentBranches := func() {
		visitedProp := make(map[string]bool)
		var walk func(parentID string)
		walk = func(parentID string) {
			if visitedProp[parentID] {
				return
			}
			visitedProp[parentID] = true
			pRec, ok := records[parentID]
			if !ok {
				return
			}
			for _, childID := range childrenByID[parentID] {
				cRec, cExists := records[childID]
				if !cExists {
					continue
				}
				changed := false
				if cRec.GitBranch == "" && pRec.GitBranch != "" {
					cRec.GitBranch = pRec.GitBranch
					cRec.HeadSHA = pRec.HeadSHA
					cRec.BranchSource = pRec.BranchSource
					changed = true
				}
				if cRec.Cwd == "" && pRec.Cwd != "" {
					cRec.Cwd = pRec.Cwd
					changed = true
				}
				if changed {
					records[childID] = cRec
					dirty = true
				}
				walk(childID)
			}
		}
		for id := range records {
			if _, hasParent := parentByChild[id]; !hasParent {
				walk(id)
			}
		}
		for id := range records {
			walk(id)
		}
	}

	propagateParentBranches()

	gitRefCache := make(map[string]gitref.Ref)
	resolveCachedGitRef := func(cwd string) gitref.Ref {
		clean := filepath.Clean(cwd)
		if cached, ok := gitRefCache[clean]; ok {
			return cached
		}
		resolved := gitref.Resolve(clean)
		gitRefCache[clean] = resolved
		return resolved
	}

	for id, rec := range records {
		if _, hasParent := parentByChild[id]; hasParent {
			continue
		}
		if rec.GitBranch != "" || strings.TrimSpace(rec.Cwd) == "" {
			continue
		}
		ref := resolveCachedGitRef(rec.Cwd)
		if ref.PredatesSessionUpdate(rec.UpdatedAtMs) {
			rec.GitBranch = ref.Branch
			rec.HeadSHA = ref.HeadSHA
			rec.BranchSource = "head_mtime"
			records[id] = rec
			dirty = true
		}
	}

	propagateParentBranches()

	for id, metaItem := range byID {
		if rec, ok := records[id]; ok {
			if rec.Cwd != "" && metaItem.Cwd == nil {
				c := rec.Cwd
				metaItem.Cwd = &c
			}
			metaItem.GitBranch = rec.GitBranch
			metaItem.HeadSHA = rec.HeadSHA
			metaItem.BranchSource = rec.BranchSource
		}
	}

	if dirty {
		saveRollupIndex(dataDir, records)
	}

	return SyncedPortfolioIndex{
		Conversations: byID,
		Records:       records,
		ParentByChild: parentByChild,
		ChildrenByID:  childrenByID,
	}
}

func priceTokenCarryMatrix(tok [4][2]int64, cfg *pricing.Config) float64 {
	var tiers map[string]pricing.Tier
	if cfg != nil && len(cfg.Tiers) > 0 {
		tiers = cfg.Tiers
	} else {
		tiers = pricing.DefaultTiers()
	}
	var sum float64
	for tIdx := 0; tIdx < 4; tIdx++ {
		tier, ok := tiers[pricing.TierIDFromIndex(tIdx)]
		if !ok {
			tier = tiers["flash"]
		}
		if tok[tIdx][0] > 0 {
			sum += (float64(tok[tIdx][0]) / 1_000_000.0) * tier.CacheReadPer1M
		}
		if tok[tIdx][1] > 0 {
			sum += (float64(tok[tIdx][1]) / 1_000_000.0) * tier.LongCacheReadPer1M
		}
	}
	return pricing.RoundUSD(sum)
}

func priceColdMissExcessMatrix(excessNew [4][2]int64, cfg *pricing.Config) float64 {
	var tiers map[string]pricing.Tier
	if cfg != nil && len(cfg.Tiers) > 0 {
		tiers = cfg.Tiers
	} else {
		tiers = pricing.DefaultTiers()
	}
	var sum float64
	for tIdx := 0; tIdx < 4; tIdx++ {
		tier, ok := tiers[pricing.TierIDFromIndex(tIdx)]
		if !ok {
			tier = tiers["flash"]
		}
		if excessNew[tIdx][0] > 0 {
			diff := math.Max(0, tier.InputPer1M-tier.CacheReadPer1M)
			sum += (float64(excessNew[tIdx][0]) / 1_000_000.0) * diff
		}
		if excessNew[tIdx][1] > 0 {
			diff := math.Max(0, tier.LongInputPer1M-tier.LongCacheReadPer1M)
			sum += (float64(excessNew[tIdx][1]) / 1_000_000.0) * diff
		}
	}
	return pricing.RoundUSD(sum)
}

func priceSurchargeDelta(buckets [4][2]pricing.TokenBucket, cfg *pricing.Config) float64 {
	var tiers map[string]pricing.Tier
	if cfg != nil && len(cfg.Tiers) > 0 {
		tiers = cfg.Tiers
	} else {
		tiers = pricing.DefaultTiers()
	}
	var sum float64
	for tIdx := 0; tIdx < 4; tIdx++ {
		b := buckets[tIdx][1]
		if b.Generations == 0 {
			continue
		}
		tier, ok := tiers[pricing.TierIDFromIndex(tIdx)]
		if !ok {
			continue
		}
		dIn := math.Max(0, tier.LongInputPer1M-tier.InputPer1M)
		dCache := math.Max(0, tier.LongCacheReadPer1M-tier.CacheReadPer1M)
		dOut := math.Max(0, tier.LongOutputPer1M-tier.OutputPer1M)
		sum += (float64(b.UncachedInput)*dIn + float64(b.CacheRead)*dCache + float64(b.Output)*dOut) / 1_000_000.0
	}
	return pricing.RoundUSD(sum)
}

func priceFlashDeltaMatrix(buckets [4][2]pricing.TokenBucket, cfg *pricing.Config) float64 {
	var sum float64
	for _, tIdx := range []int{pricing.TierIdxBalancedMedium, pricing.TierIdxPro} {
		var sub [4][2]pricing.TokenBucket
		sub[tIdx] = buckets[tIdx]
		if sub[tIdx][0].Generations == 0 && sub[tIdx][1].Generations == 0 {
			continue
		}
		pr := pricing.PriceTokenBuckets(sub, cfg)
		if pr.ActualCostUSD > pr.IsoFlashCostUSD {
			sum += pr.ActualCostUSD - pr.IsoFlashCostUSD
		}
	}
	return pricing.RoundUSD(sum)
}

func addBucketsInto(dst *[4][2]pricing.TokenBucket, src [4][2]pricing.TokenBucket) {
	for t := 0; t < 4; t++ {
		for c := 0; c < 2; c++ {
			dst[t][c].Generations += src[t][c].Generations
			dst[t][c].UncachedInput += src[t][c].UncachedInput
			dst[t][c].CacheRead += src[t][c].CacheRead
			dst[t][c].Output += src[t][c].Output
		}
	}
}

func addInt64MatrixInto(dst *[4][2]int64, src [4][2]int64) {
	for t := 0; t < 4; t++ {
		for c := 0; c < 2; c++ {
			dst[t][c] += src[t][c]
		}
	}
}

func NormalizeOverallWindow(w string) string {
	switch strings.ToLower(strings.TrimSpace(w)) {
	case "7d", "7", "week":
		return "7d"
	case "30d", "30", "month":
		return "30d"
	default:
		return "all"
	}
}

func buildWindowBucketFromMatrices(parentMat, subMat [4][2]pricing.TokenBucket, rootSessions, subSessions, toolCalls, toolErrs int, flashRightSize float64, pCfg *pricing.Config) models.AccountWindowBucket {
	var combMat [4][2]pricing.TokenBucket
	addBucketsInto(&combMat, parentMat)
	addBucketsInto(&combMat, subMat)

	pPriced := pricing.PriceTokenBuckets(parentMat, pCfg)
	sPriced := pricing.PriceTokenBuckets(subMat, pCfg)
	cPriced := pricing.PriceTokenBuckets(combMat, pCfg)

	hit := 0.0
	if cPriced.TotalPromptTokens > 0 {
		hit = pricing.Round2((float64(cPriced.TotalCacheReadTokens) / float64(cPriced.TotalPromptTokens)) * 100.0)
	}
	return models.AccountWindowBucket{
		SessionCount:               rootSessions,
		Generations:                cPriced.Generations,
		SubagentCount:              subSessions,
		ToolCallCount:              toolCalls,
		ToolErrorCount:             toolErrs,
		TotalNewInputTokens:        cPriced.TotalNewInputTokens,
		TotalCacheReadTokens:       cPriced.TotalCacheReadTokens,
		TotalPromptTokens:          cPriced.TotalPromptTokens,
		TotalOutputTokens:          cPriced.TotalOutputTokens,
		ActualCostUSD:              cPriced.ActualCostUSD,
		ParentCostUSD:              pPriced.ActualCostUSD,
		SubagentCostUSD:            sPriced.ActualCostUSD,
		ListBaselineCostUSD:        cPriced.ListBaselineCostUSD,
		CacheSavingsUSD:            cPriced.CacheSavingsUSD,
		CacheSavingsPct:            cPriced.CacheSavingsPct,
		OverallCacheHitRate:        hit,
		FlashRightSizePotentialUSD: flashRightSize,
	}
}

func BuildOverallFinops(opts AccountOptions) models.AccountFinops {
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	scopeWindow := NormalizeOverallWindow(opts.Window)

	if opts.Demo {
		return buildDemoAccountFinops(dataDir, scopeWindow)
	}

	synced := SyncRollupIndex(DiscoverOptions{BrainDirs: opts.BrainDirs, DataDir: dataDir})
	if len(synced.Records) == 0 {
		if opts.AllowDemoFallback {
			return buildDemoAccountFinops(dataDir, scopeWindow)
		}
		nowEmpty := time.Now().UTC()
		return models.AccountFinops{
			Mode:         "empty",
			GeneratedAt:  nowEmpty.Format(time.RFC3339Nano),
			ServerTimeMs: nowEmpty.UnixMilli(),
			ScopeWindow:  scopeWindow,
			TopSessions: []models.AccountSessionRow{},
			AllSessions: []models.AccountSessionRow{},
			DailyTrend:  []models.DailySpendPoint{},
			Workspaces:  []models.WorkspaceSlice{},
			ModelTiers:  []models.ModelTierSlice{},
			Governance: insights.BuildGovernanceReport(insights.GovernanceInput{
				Scope: "account",
			}),
		}
	}

	pCfg := pricing.LoadConfig(dataDir)
	now := time.Now()
	loc := now.Location()
	todayStr := now.In(loc).Format("2006-01-02")
	cutoff7dStr := now.In(loc).AddDate(0, 0, -6).Format("2006-01-02")
	cutoff30dStr := now.In(loc).AddDate(0, 0, -29).Format("2006-01-02")

	inScopeDate := func(dayStr string) bool {
		switch scopeWindow {
		case "7d":
			return dayStr >= cutoff7dStr
		case "30d":
			return dayStr >= cutoff30dStr
		default:
			return true
		}
	}

	rootOf := func(id string) string {
		cur := id
		seen := map[string]bool{cur: true}
		for {
			parent, ok := synced.ParentByChild[cur]
			if !ok || parent == "" || seen[parent] {
				return cur
			}
			seen[parent] = true
			cur = parent
		}
	}

	var (
		todayParentMat, todaySubMat  [4][2]pricing.TokenBucket
		d7ParentMat, d7SubMat        [4][2]pricing.TokenBucket
		d30ParentMat, d30SubMat      [4][2]pricing.TokenBucket
		allParentMat, allSubMat      [4][2]pricing.TokenBucket
		scopeParentMat, scopeSubMat  [4][2]pricing.TokenBucket
		scopeROBuckets, scopeSubRO   [4][2]pricing.TokenBucket
		scopeColdExcess, scopeDupMat [4][2]int64
		scopeTruncMat                [4][2]int64
	)

	todayRoots := make(map[string]bool)
	todaySubs := make(map[string]bool)
	d7Roots := make(map[string]bool)
	d7Subs := make(map[string]bool)
	d30Roots := make(map[string]bool)
	d30Subs := make(map[string]bool)
	allRoots := make(map[string]bool)
	allSubs := make(map[string]bool)
	scopeRoots := make(map[string]bool)
	scopeSubs := make(map[string]bool)

	type dayAgg struct {
		mat   [4][2]pricing.TokenBucket
		roots map[string]bool
	}
	dailyMap := make(map[string]*dayAgg)

	var (
		allTools, allToolErrs         int
		d7Tools, d7ToolErrs           int
		d30Tools, d30ToolErrs         int
		todayTools, todayToolErrs     int
		scopeTools, scopeToolErrs     int
		scopeTrunc, scopeMCP          int
		scopeWarmNew, scopeWarmCache  int64
		scopeColdCnt, scopeDupCnt     int
		scopeDupTok, scopeBaselineSum int64
		scopeLongTurns, scopeSurTurns int
		scopeEstTurns, scopePeakCtx   int
	)
	aggCauses := map[string]int{"model_switch": 0, "ttl_expiry": 0, "prefix_mutation": 0, "compaction": 0}
	aggSkills := make(map[string]*RollupSkillStat)
	aggSlash := make(map[string]int)
	var slashOrder []string
	aggTools := make(map[string]*RollupToolStat)

	for id, rec := range synced.Records {
		metaItem := synced.Conversations[id]
		isSub := rec.IsLikelySubagent || (metaItem != nil && metaItem.IsSubagent)
		rID := rootOf(id)
		if isSub {
			allSubs[id] = true
			addBucketsInto(&allSubMat, rec.Buckets)
		} else {
			allRoots[id] = true
			addBucketsInto(&allParentMat, rec.Buckets)
		}
		allTools += rec.ToolCalls
		allToolErrs += rec.ToolErrors

		sessLastDay := time.UnixMilli(rec.UpdatedAtMs).In(loc).Format("2006-01-02")
		hasToday := false
		has7d := false
		has30d := false
		hasScope := scopeWindow == "all"

		if len(rec.DayBuckets) > 0 {
			for dayStr, db := range rec.DayBuckets {
				da := dailyMap[dayStr]
				if da == nil {
					da = &dayAgg{roots: make(map[string]bool)}
					dailyMap[dayStr] = da
				}
				addBucketsInto(&da.mat, db)
				da.roots[rID] = true

				if dayStr == todayStr {
					hasToday = true
					if isSub {
						addBucketsInto(&todaySubMat, db)
					} else {
						addBucketsInto(&todayParentMat, db)
					}
				}
				if dayStr >= cutoff7dStr {
					has7d = true
					if isSub {
						addBucketsInto(&d7SubMat, db)
					} else {
						addBucketsInto(&d7ParentMat, db)
					}
				}
				if dayStr >= cutoff30dStr {
					has30d = true
					if isSub {
						addBucketsInto(&d30SubMat, db)
					} else {
						addBucketsInto(&d30ParentMat, db)
					}
				}
				if inScopeDate(dayStr) {
					hasScope = true
					if scopeWindow != "all" {
						if isSub {
							addBucketsInto(&scopeSubMat, db)
						} else {
							addBucketsInto(&scopeParentMat, db)
						}
					}
				}
			}
		} else if sessLastDay != "" {
			if sessLastDay == todayStr {
				hasToday = true
			}
			if sessLastDay >= cutoff7dStr {
				has7d = true
			}
			if sessLastDay >= cutoff30dStr {
				has30d = true
			}
			if inScopeDate(sessLastDay) {
				hasScope = true
			}
		}

		if hasToday {
			todayRoots[rID] = true
			if isSub {
				todaySubs[id] = true
			}
			todayTools += rec.ToolCalls
			todayToolErrs += rec.ToolErrors
		}
		if has7d {
			d7Roots[rID] = true
			if isSub {
				d7Subs[id] = true
			}
			d7Tools += rec.ToolCalls
			d7ToolErrs += rec.ToolErrors
		}
		if has30d {
			d30Roots[rID] = true
			if isSub {
				d30Subs[id] = true
			}
			d30Tools += rec.ToolCalls
			d30ToolErrs += rec.ToolErrors
		}

		if scopeWindow == "all" {
			if isSub {
				addBucketsInto(&scopeSubMat, rec.Buckets)
			} else {
				addBucketsInto(&scopeParentMat, rec.Buckets)
			}
		}
		if hasScope {
			scopeRoots[rID] = true
			if isSub {
				scopeSubs[id] = true
			}
			scopeTools += rec.ToolCalls
			scopeToolErrs += rec.ToolErrors
			scopeTrunc += rec.TruncatedCalls
			scopeMCP += rec.MCPCalls
			scopeWarmNew += rec.WarmNewInputTokens
			scopeWarmCache += rec.WarmCacheReadTokens
			scopeColdCnt += rec.ColdMissCount
			scopeDupCnt += rec.DuplicateReads
			scopeDupTok += rec.DuplicateReadTokens
			scopeLongTurns += rec.LongContextTurns
			scopeSurTurns += rec.SurchargeTurns
			scopeEstTurns += rec.EstimatedTurns
			if !isSub {
				scopeBaselineSum += rec.BaselineSystemTokens
			}
			if int(rec.PeakContextTokens) > scopePeakCtx {
				scopePeakCtx = int(rec.PeakContextTokens)
			}
			addInt64MatrixInto(&scopeColdExcess, rec.ColdMissExcessNew)
			addInt64MatrixInto(&scopeDupMat, rec.DupReadCarryTokens)
			addInt64MatrixInto(&scopeTruncMat, rec.TruncCarryTokens)
			if isSub {
				if rec.IsReadOnlySubagent && rec.EstimatedTurns == 0 {
					addBucketsInto(&scopeSubRO, rec.Buckets)
				} else {
					addBucketsInto(&scopeSubRO, rec.ReadOnlyBuckets)
				}
			} else {
				addBucketsInto(&scopeROBuckets, rec.ReadOnlyBuckets)
			}
			for cause, cnt := range rec.ColdMissByCause {
				aggCauses[cause] += cnt
			}
			for _, sk := range rec.Skills {
				prev := aggSkills[sk.SkillName]
				if prev == nil {
					cp := RollupSkillStat{SkillName: sk.SkillName, Scope: sk.Scope}
					prev = &cp
					aggSkills[sk.SkillName] = prev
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
			for _, wf := range rec.Slash {
				if aggSlash[wf.Name] == 0 {
					slashOrder = append(slashOrder, wf.Name)
				}
				aggSlash[wf.Name] += wf.Count
			}
			for _, tl := range rec.Tools {
				prev := aggTools[tl.Name]
				if prev == nil {
					cp := RollupToolStat{Name: tl.Name, Category: tl.Category, MCPServer: tl.MCPServer}
					prev = &cp
					aggTools[tl.Name] = prev
				}
				prev.Calls += tl.Calls
				prev.Errors += tl.Errors
				prev.TruncatedCalls += tl.TruncatedCalls
				prev.TotalOutputBytes += tl.TotalOutputBytes
				addInt64MatrixInto(&prev.CarryTokens, tl.CarryTokens)
			}
		}
	}

	var allComb, d7Comb, d30Comb, todayComb, scopeComb [4][2]pricing.TokenBucket
	addBucketsInto(&allComb, allParentMat)
	addBucketsInto(&allComb, allSubMat)
	addBucketsInto(&d7Comb, d7ParentMat)
	addBucketsInto(&d7Comb, d7SubMat)
	addBucketsInto(&d30Comb, d30ParentMat)
	addBucketsInto(&d30Comb, d30SubMat)
	addBucketsInto(&todayComb, todayParentMat)
	addBucketsInto(&todayComb, todaySubMat)
	addBucketsInto(&scopeComb, scopeParentMat)
	addBucketsInto(&scopeComb, scopeSubMat)

	todayWin := buildWindowBucketFromMatrices(todayParentMat, todaySubMat, len(todayRoots), len(todaySubs), todayTools, todayToolErrs, priceFlashDeltaMatrix(todayComb, &pCfg), &pCfg)
	d7Win := buildWindowBucketFromMatrices(d7ParentMat, d7SubMat, len(d7Roots), len(d7Subs), d7Tools, d7ToolErrs, priceFlashDeltaMatrix(d7Comb, &pCfg), &pCfg)
	d30Win := buildWindowBucketFromMatrices(d30ParentMat, d30SubMat, len(d30Roots), len(d30Subs), d30Tools, d30ToolErrs, priceFlashDeltaMatrix(d30Comb, &pCfg), &pCfg)
	allWin := buildWindowBucketFromMatrices(allParentMat, allSubMat, len(allRoots), len(allSubs), allTools, allToolErrs, priceFlashDeltaMatrix(allComb, &pCfg), &pCfg)
	activeWin := allWin
	if scopeWindow == "7d" {
		activeWin = d7Win
	} else if scopeWindow == "30d" {
		activeWin = d30Win
	}

	trendDays := 14
	if scopeWindow == "7d" {
		trendDays = 7
	} else if scopeWindow == "30d" {
		trendDays = 30
	}
	dailyTrend := make([]models.DailySpendPoint, 0, trendDays)
	for i := trendDays - 1; i >= 0; i-- {
		dStr := now.In(loc).AddDate(0, 0, -i).Format("2006-01-02")
		da := dailyMap[dStr]
		if da == nil {
			dailyTrend = append(dailyTrend, models.DailySpendPoint{Date: dStr})
			continue
		}
		pr := pricing.PriceTokenBuckets(da.mat, &pCfg)
		hit := 0.0
		if pr.TotalPromptTokens > 0 {
			hit = pricing.Round2((float64(pr.TotalCacheReadTokens) / float64(pr.TotalPromptTokens)) * 100.0)
		}
		dailyTrend = append(dailyTrend, models.DailySpendPoint{
			Date:                dStr,
			SessionCount:        len(da.roots),
			Generations:         pr.Generations,
			TotalPromptTokens:   pr.TotalPromptTokens,
			TotalOutputTokens:   pr.TotalOutputTokens,
			ActualCostUSD:       pr.ActualCostUSD,
			CacheSavingsUSD:     pr.CacheSavingsUSD,
			OverallCacheHitRate: hit,
		})
	}

	tierOrder := []int{pricing.TierIdxPro, pricing.TierIdxBalancedMedium, pricing.TierIdxFlash, pricing.TierIdxFlashLite}
	modelTiers := make([]models.ModelTierSlice, 0, 4)
	for _, tIdx := range tierOrder {
		var single [4][2]pricing.TokenBucket
		single[tIdx] = scopeComb[tIdx]
		if single[tIdx][0].Generations == 0 && single[tIdx][1].Generations == 0 {
			continue
		}
		pr := pricing.PriceTokenBuckets(single, &pCfg)
		tID := pricing.TierIDFromIndex(tIdx)
		label := tID
		if tCfg, ok := pCfg.Tiers[tID]; ok && tCfg.Label != "" {
			label = tCfg.Label
		}
		share := 0.0
		if activeWin.ActualCostUSD > 0 {
			share = pricing.Round2((pr.ActualCostUSD / activeWin.ActualCostUSD) * 100.0)
		}
		modelTiers = append(modelTiers, models.ModelTierSlice{
			TierID:            tID,
			Label:             label,
			Generations:       pr.Generations,
			TotalPromptTokens: pr.TotalPromptTokens,
			TotalOutputTokens: pr.TotalOutputTokens,
			ActualCostUSD:     pr.ActualCostUSD,
			CacheSavingsUSD:   pr.CacheSavingsUSD,
			SharePct:          share,
		})
	}

	type wsAcc struct {
		sessions int
		mat      [4][2]pricing.TokenBucket
	}
	wsMap := make(map[string]*wsAcc)
	sessionRows := make([]models.AccountSessionRow, 0, len(scopeRoots))

	for rootID := range scopeRoots {
		rootRec, ok := synced.Records[rootID]
		if !ok {
			continue
		}
		var treeMat [4][2]pricing.TokenBucket
		var treeColdEx, treeDupMat [4][2]int64
		var treeWarmNew, treeWarmCache int64
		var treeSubs, treeDupCnt, treeSurCnt, treeEstCnt, treeTools, treeErrs int

		visited := make(map[string]bool)
		var collectTree func(cid string, isRoot bool)
		collectTree = func(cid string, isRoot bool) {
			if visited[cid] {
				return
			}
			visited[cid] = true
			r, exists := synced.Records[cid]
			if !exists {
				return
			}
			if !isRoot {
				treeSubs++
			}
			if scopeWindow == "all" {
				addBucketsInto(&treeMat, r.Buckets)
			} else {
				for dayStr, db := range r.DayBuckets {
					if inScopeDate(dayStr) {
						addBucketsInto(&treeMat, db)
					}
				}
			}
			addInt64MatrixInto(&treeColdEx, r.ColdMissExcessNew)
			addInt64MatrixInto(&treeDupMat, r.DupReadCarryTokens)
			treeWarmNew += r.WarmNewInputTokens
			treeWarmCache += r.WarmCacheReadTokens
			treeDupCnt += r.DuplicateReads
			treeSurCnt += r.SurchargeTurns
			treeEstCnt += r.EstimatedTurns
			treeTools += r.ToolCalls
			treeErrs += r.ToolErrors
			for _, childID := range synced.ChildrenByID[cid] {
				collectTree(childID, false)
			}
		}
		collectTree(rootID, true)

		treeSurCnt = countSurchargeTurns(treeMat, &pCfg)
		pr := pricing.PriceTokenBuckets(treeMat, &pCfg)
		if pr.Generations == 0 && scopeWindow != "all" {
			continue
		}
		hit := 0.0
		if pr.TotalPromptTokens > 0 {
			hit = pricing.Round2((float64(pr.TotalCacheReadTokens) / float64(pr.TotalPromptTokens)) * 100.0)
		}
		var warmPtr *float64
		if treeWarmNew+treeWarmCache > 0 {
			w := pricing.Round2((float64(treeWarmCache) / float64(treeWarmNew+treeWarmCache)) * 100.0)
			warmPtr = &w
		}
		wasteUSD := pricing.RoundUSD(priceColdMissExcessMatrix(treeColdEx, &pCfg) + priceTokenCarryMatrix(treeDupMat, &pCfg))
		isEst := pricing.IsEstimatedModelTier(rootRec.ActiveModel) || (pr.Generations > 0 && treeEstCnt >= pr.Generations)
		pConf := pricing.ConfidenceExact
		if treeEstCnt > 0 {
			if treeEstCnt >= pr.Generations {
				pConf = pricing.ConfidenceEstimatedAuto
			} else {
				pConf = "mixed"
			}
		}

		rowGov := insights.BuildGovernanceReport(insights.GovernanceInput{
			Scope: "session",
			Summary: models.Summary{
				SessionCount:         1,
				Generations:          pr.Generations,
				SubagentCount:        treeSubs,
				ToolCallCount:        treeTools,
				ToolErrorCount:       treeErrs,
				TotalNewInputTokens:  pr.TotalNewInputTokens,
				TotalCacheReadTokens: pr.TotalCacheReadTokens,
				TotalPromptTokens:    pr.TotalPromptTokens,
				TotalOutputTokens:    pr.TotalOutputTokens,
				OverallCacheHitRate:  hit,
				WarmCacheHitRate:     warmPtr,
				ActualCostUSD:        pr.ActualCostUSD,
				CacheSavingsUSD:      pr.CacheSavingsUSD,
				PricingConfidence:    pConf,
			},
			CacheInsights: models.CacheInsights{
				OverallCacheHitRate:             hit,
				WarmCacheHitRate:                warmPtr,
				SurchargeLongContextGenerations: treeSurCnt,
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
		wsKey := strings.TrimSpace(rootRec.Cwd)
		if wsKey == "" {
			wsKey = "(unassigned workspace)"
		}
		wAcc := wsMap[wsKey]
		if wAcc == nil {
			wAcc = &wsAcc{}
			wsMap[wsKey] = wAcc
		}
		wAcc.sessions++
		addBucketsInto(&wAcc.mat, treeMat)

		sessionRows = append(sessionRows, models.AccountSessionRow{
			ConversationID:      rootID,
			Title:               rootRec.Title,
			Cwd:                 rootRec.Cwd,
			GitBranch:           rootRec.GitBranch,
			HeadSHA:             rootRec.HeadSHA,
			BranchSource:        rootRec.BranchSource,
			UpdatedAt:           rootRec.UpdatedAt,
			ActiveModel:         actModel,
			UserTurns:           rootRec.UserTurns,
			Generations:         pr.Generations,
			SubagentCount:       treeSubs,
			TotalPromptTokens:   pr.TotalPromptTokens,
			OverallCacheHitRate: hit,
			WarmCacheHitPct:     warmPtr,
			ActualCostUSD:       pr.ActualCostUSD,
			CacheSavingsUSD:     pr.CacheSavingsUSD,
			WasteUSD:            wasteUSD,
			IsoFlashCostUSD:     pr.IsoFlashCostUSD,
			IsoProCostUSD:       pr.IsoProCostUSD,
			IsEstimatedRate:     isEst,
			PricingConfidence:   pConf,
			Grade:               rowGov.Grade,
			Score:               rowGov.Score,
		})
	}

	sort.Slice(sessionRows, func(i, j int) bool {
		if sessionRows[i].ActualCostUSD != sessionRows[j].ActualCostUSD {
			return sessionRows[i].ActualCostUSD > sessionRows[j].ActualCostUSD
		}
		return sessionRows[i].UpdatedAt > sessionRows[j].UpdatedAt
	})

	allSessions := sessionRows
	if opts.Limit > 0 && len(allSessions) > opts.Limit {
		allSessions = allSessions[:opts.Limit]
	}
	topSessions := sessionRows
	if len(topSessions) > 8 {
		topSessions = topSessions[:8]
	}

	workspaces := make([]models.WorkspaceSlice, 0, len(wsMap))
	for wsName, wa := range wsMap {
		pr := pricing.PriceTokenBuckets(wa.mat, &pCfg)
		hit := 0.0
		if pr.TotalPromptTokens > 0 {
			hit = pricing.Round2((float64(pr.TotalCacheReadTokens) / float64(pr.TotalPromptTokens)) * 100.0)
		}
		workspaces = append(workspaces, models.WorkspaceSlice{
			Workspace:           wsName,
			SessionCount:        wa.sessions,
			Generations:         pr.Generations,
			TotalPromptTokens:   pr.TotalPromptTokens,
			ActualCostUSD:       pr.ActualCostUSD,
			CacheSavingsUSD:     pr.CacheSavingsUSD,
			OverallCacheHitRate: hit,
		})
	}
	sort.Slice(workspaces, func(i, j int) bool {
		return workspaces[i].ActualCostUSD > workspaces[j].ActualCostUSD
	})

	var warmPctPtr *float64
	warmVal := activeWin.OverallCacheHitRate
	if scopeWarmNew+scopeWarmCache > 0 {
		warmVal = pricing.Round2((float64(scopeWarmCache) / float64(scopeWarmNew+scopeWarmCache)) * 100.0)
		warmPctPtr = &warmVal
	}

	coldCost := priceColdMissExcessMatrix(scopeColdExcess, &pCfg)
	dupCost := priceTokenCarryMatrix(scopeDupMat, &pCfg)
	truncCost := priceTokenCarryMatrix(scopeTruncMat, &pCfg)
	surchargeCost := priceSurchargeDelta(scopeComb, &pCfg)
	roFlashSave := priceFlashDeltaMatrix(scopeROBuckets, &pCfg)
	subROFlashSave := priceFlashDeltaMatrix(scopeSubRO, &pCfg)

	skillsOut := make([]models.SkillUsage, 0, len(aggSkills))
	for _, sk := range aggSkills {
		estTok := int64(math.Round(float64(sk.BytesRead) / 4.0))
		repeatReads := 0
		if sk.EntryReads > len(scopeRoots) && len(scopeRoots) > 0 {
			repeatReads = sk.EntryReads - len(scopeRoots)
		}
		skillsOut = append(skillsOut, models.SkillUsage{
			SkillName:       sk.SkillName,
			Scope:           sk.Scope,
			ReadCount:       sk.ReadCount,
			BytesRead:       sk.BytesRead,
			EstimatedTokens: estTok,
			CarryCostUSD:    priceTokenCarryMatrix(sk.CarryTokens, &pCfg),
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

	slashOut := make([]models.SlashWorkflowUsage, 0, len(slashOrder))
	for _, name := range slashOrder {
		slashOut = append(slashOut, models.SlashWorkflowUsage{Name: name, Count: aggSlash[name]})
	}

	avgBaseline := int64(9200)
	if len(scopeRoots) > 0 && scopeBaselineSum > 0 {
		avgBaseline = scopeBaselineSum / int64(len(scopeRoots))
	}
	skillInsights := models.SkillInsights{
		BaselineSystemTokens: avgBaseline,
		Skills:               skillsOut,
		SlashWorkflows:       slashOut,
	}

	toolsOut := make([]models.ToolBreakdown, 0, len(aggTools))
	for _, tl := range aggTools {
		var mcpPtr *string
		if tl.MCPServer != "" {
			s := tl.MCPServer
			mcpPtr = &s
		}
		toolsOut = append(toolsOut, models.ToolBreakdown{
			Name:             tl.Name,
			Category:         tl.Category,
			MCPServer:        mcpPtr,
			Calls:            tl.Calls,
			Errors:           tl.Errors,
			TruncatedCalls:   tl.TruncatedCalls,
			TotalOutputBytes: tl.TotalOutputBytes,
			CarryCostUSD:     priceTokenCarryMatrix(tl.CarryTokens, &pCfg),
		})
	}
	sort.Slice(toolsOut, func(i, j int) bool {
		return toolsOut[i].Calls > toolsOut[j].Calls
	})

	errPct := 0.0
	if scopeTools > 0 {
		errPct = math.Round((float64(scopeToolErrs)/float64(scopeTools))*1000.0) / 10.0
	}
	toolInsights := models.ToolInsights{
		ErrorRatePct:            errPct,
		TruncatedCount:          scopeTrunc,
		MCPCallCount:            scopeMCP,
		TruncatedExcessCarryUSD: truncCost,
	}
	scopeSurTurns = countSurchargeTurns(scopeComb, &pCfg)
	cacheInsights := models.CacheInsights{
		OverallCacheHitRate:             activeWin.OverallCacheHitRate,
		WarmCacheHitRate:                &warmVal,
		ColdMissCount:                   scopeColdCnt,
		ColdMissByCause:                 aggCauses,
		LongContextGenerations:          scopeLongTurns,
		SurchargeLongContextGenerations: scopeSurTurns,
		SurchargeExtraCostUSD:           surchargeCost,
	}
	wasteLedger := models.WasteLedger{
		TotalWasteUSD:        pricing.RoundUSD(coldCost + dupCost),
		ColdMissCount:        scopeColdCnt,
		ColdMissExtraCostUSD: coldCost,
		DuplicateReadCount:   scopeDupCnt,
		DuplicateReadTokens:  scopeDupTok,
		DuplicateReadCostUSD: dupCost,
	}

	acctPricingConf := pricing.ConfidenceExact
	if scopeEstTurns > 0 {
		if scopeEstTurns >= activeWin.Generations && activeWin.Generations > 0 {
			acctPricingConf = pricing.ConfidenceEstimatedAuto
		} else {
			acctPricingConf = "mixed"
		}
	}

	govSummary := models.Summary{
		SessionCount:                      activeWin.SessionCount,
		Generations:                       activeWin.Generations,
		SubagentCount:                     activeWin.SubagentCount,
		ToolCallCount:                     activeWin.ToolCallCount,
		ToolErrorCount:                    activeWin.ToolErrorCount,
		TotalNewInputTokens:               activeWin.TotalNewInputTokens,
		TotalCacheReadTokens:              activeWin.TotalCacheReadTokens,
		TotalPromptTokens:                 activeWin.TotalPromptTokens,
		TotalOutputTokens:                 activeWin.TotalOutputTokens,
		WarmNewInputTokens:                scopeWarmNew,
		WarmCacheReadTokens:               scopeWarmCache,
		PeakContextTokens:                 int64(scopePeakCtx),
		OverallCacheHitRate:               activeWin.OverallCacheHitRate,
		WarmCacheHitRate:                  &warmVal,
		ActualCostUSD:                     activeWin.ActualCostUSD,
		ParentCostUSD:                     activeWin.ParentCostUSD,
		SubagentCostUSD:                   activeWin.SubagentCostUSD,
		ListBaselineCostUSD:               activeWin.ListBaselineCostUSD,
		CacheSavingsUSD:                   activeWin.CacheSavingsUSD,
		CacheSavingsPct:                   activeWin.CacheSavingsPct,
		FlashRightSizePotentialUSD:        activeWin.FlashRightSizePotentialUSD,
		ReadOnlyFlashPotentialUSD:         roFlashSave,
		SubagentReadOnlyFlashPotentialUSD: subROFlashSave,
		PricingConfidence:                 acctPricingConf,
		EstimatedTurnCount:                scopeEstTurns,
	}
	gov := insights.BuildGovernanceReport(insights.GovernanceInput{
		Scope:         "account",
		Summary:       govSummary,
		CacheInsights: cacheInsights,
		SkillInsights: skillInsights,
		ToolInsights:  toolInsights,
		WasteLedger:   wasteLedger,
		SubagentCount: activeWin.SubagentCount,
		PricingConfig: &pCfg,
	})

	return models.AccountFinops{
		Mode:                 "live",
		GeneratedAt:          now.UTC().Format(time.RFC3339Nano),
		ServerTimeMs:         now.UTC().UnixMilli(),
		ScopeWindow:          scopeWindow,
		ActiveWindow:         activeWin,
		RootSessionCount:     len(allRoots),
		SubagentSessionCount: len(allSubs),
		DailyBurnAvg7dUSD:    pricing.RoundUSD(d7Win.ActualCostUSD / 7.0),
		WarmCacheHitPct:      warmPctPtr,
		Windows: models.AccountWindows{
			Today:      todayWin,
			Last7Days:  d7Win,
			Last30Days: d30Win,
			AllIndexed: allWin,
		},
		DailyTrend:    dailyTrend,
		Workspaces:    workspaces,
		ModelTiers:    modelTiers,
		TopSessions:   topSessions,
		AllSessions:   allSessions,
		SkillInsights: skillInsights,
		ToolBreakdown: toolsOut,
		CacheInsights: cacheInsights,
		WasteLedger:   &wasteLedger,
		Governance:    gov,
	}
}

func countSurchargeTurns(mat [4][2]pricing.TokenBucket, cfg *pricing.Config) int {
	total := 0
	for tierIdx := 0; tierIdx < 4; tierIdx++ {
		gens := int(mat[tierIdx][1].Generations)
		if gens == 0 {
			continue
		}
		tID := pricing.TierIDFromIndex(tierIdx)
		var tier pricing.Tier
		if cfg != nil && cfg.Tiers != nil {
			tier = cfg.Tiers[tID]
		} else {
			tier = pricing.DefaultTiers()[tID]
		}
		if pricing.TierHasLongContextSurcharge(tier) {
			total += gens
		}
	}
	return total
}

func buildDemoAccountFinops(dataDir, scopeWindow string) models.AccountFinops {
	dp := GetDemoTelemetry(dataDir, nil)
	cid := "demo-local-session"
	if dp.ConversationID != nil && *dp.ConversationID != "" {
		cid = *dp.ConversationID
	}
	cwd := "/workspace/order-router"
	if dp.Cwd != nil && *dp.Cwd != "" {
		cwd = *dp.Cwd
	}
	warm := 83.4
	todayBucket := models.AccountWindowBucket{
		SessionCount:               1,
		Generations:                dp.Summary.Generations,
		SubagentCount:              dp.Summary.SubagentCount,
		ToolCallCount:              dp.Summary.ToolCallCount,
		ToolErrorCount:             dp.Summary.ToolErrorCount,
		TotalNewInputTokens:        dp.Summary.TotalNewInputTokens,
		TotalCacheReadTokens:       dp.Summary.TotalCacheReadTokens,
		TotalPromptTokens:          dp.Summary.TotalPromptTokens,
		TotalOutputTokens:          dp.Summary.TotalOutputTokens,
		ActualCostUSD:              dp.Summary.ActualCostUSD,
		ParentCostUSD:              dp.Summary.ParentCostUSD,
		SubagentCostUSD:            dp.Summary.SubagentCostUSD,
		ListBaselineCostUSD:        dp.Summary.ListBaselineCostUSD,
		CacheSavingsUSD:            dp.Summary.CacheSavingsUSD,
		CacheSavingsPct:            dp.Summary.CacheSavingsPct,
		OverallCacheHitRate:        dp.Summary.OverallCacheHitRate,
		FlashRightSizePotentialUSD: dp.Summary.FlashRightSizePotentialUSD,
	}
	scaleBucket := func(mult int) models.AccountWindowBucket {
		f := float64(mult)
		return models.AccountWindowBucket{
			SessionCount:               mult,
			Generations:                dp.Summary.Generations * mult,
			SubagentCount:              dp.Summary.SubagentCount * mult,
			ToolCallCount:              dp.Summary.ToolCallCount * mult,
			ToolErrorCount:             dp.Summary.ToolErrorCount * mult,
			TotalNewInputTokens:        dp.Summary.TotalNewInputTokens * int64(mult),
			TotalCacheReadTokens:       dp.Summary.TotalCacheReadTokens * int64(mult),
			TotalPromptTokens:          dp.Summary.TotalPromptTokens * int64(mult),
			TotalOutputTokens:          dp.Summary.TotalOutputTokens * int64(mult),
			ActualCostUSD:              pricing.RoundUSD(dp.Summary.ActualCostUSD * f),
			ParentCostUSD:              pricing.RoundUSD(dp.Summary.ParentCostUSD * f),
			SubagentCostUSD:            pricing.RoundUSD(dp.Summary.SubagentCostUSD * f),
			ListBaselineCostUSD:        pricing.RoundUSD(dp.Summary.ListBaselineCostUSD * f),
			CacheSavingsUSD:            pricing.RoundUSD(dp.Summary.CacheSavingsUSD * f),
			CacheSavingsPct:            dp.Summary.CacheSavingsPct,
			OverallCacheHitRate:        dp.Summary.OverallCacheHitRate,
			FlashRightSizePotentialUSD: pricing.RoundUSD(dp.Summary.FlashRightSizePotentialUSD * f),
		}
	}
	d7 := scaleBucket(4)
	d30 := scaleBucket(9)
	allB := scaleBucket(12)
	active := allB
	if scopeWindow == "7d" {
		active = d7
	} else if scopeWindow == "30d" {
		active = d30
	}

	now := time.Now()
	trend := make([]models.DailySpendPoint, 0, 7)
	weights := []float64{0.35, 0.60, 0.45, 0.80, 0.55, 0.25, 1.00}
	for i := 6; i >= 0; i-- {
		w := weights[6-i]
		sessCnt := 1
		if w > 0.5 {
			sessCnt = 2
		}
		trend = append(trend, models.DailySpendPoint{
			Date:                now.AddDate(0, 0, -i).Format("2006-01-02"),
			SessionCount:        sessCnt,
			Generations:         int(math.Max(2, math.Round(float64(dp.Summary.Generations)*w))),
			TotalPromptTokens:   int64(math.Round(float64(dp.Summary.TotalPromptTokens) * w)),
			TotalOutputTokens:   int64(math.Round(float64(dp.Summary.TotalOutputTokens) * w)),
			ActualCostUSD:       pricing.RoundUSD(dp.Summary.ActualCostUSD * w),
			CacheSavingsUSD:     pricing.RoundUSD(dp.Summary.CacheSavingsUSD * w),
			OverallCacheHitRate: dp.Summary.OverallCacheHitRate,
		})
	}

	rows := []models.AccountSessionRow{
		{
			ConversationID:      cid,
			Title:               dp.Title,
			Cwd:                 cwd,
			GitBranch:           dp.GitBranch,
			HeadSHA:             dp.HeadSHA,
			BranchSource:        "hook",
			UpdatedAt:           dp.GeneratedAt,
			ActiveModel:         dp.ActiveModel,
			UserTurns:           dp.Summary.UserTurns,
			Generations:         dp.Summary.Generations,
			SubagentCount:       dp.Summary.SubagentCount,
			TotalPromptTokens:   dp.Summary.TotalPromptTokens,
			OverallCacheHitRate: dp.Summary.OverallCacheHitRate,
			WarmCacheHitPct:     &warm,
			ActualCostUSD:       dp.Summary.ActualCostUSD,
			CacheSavingsUSD:     dp.Summary.CacheSavingsUSD,
			WasteUSD:            dp.WasteLedger.TotalWasteUSD,
			IsoFlashCostUSD:     dp.Summary.IsoFlashCostUSD,
			IsoProCostUSD:       dp.Summary.IsoProCostUSD,
			PricingConfidence:   "exact",
			Grade:               dp.Governance.Grade,
			Score:               dp.Governance.Score,
		},
		{
			ConversationID:      "demo-peer-billing",
			Title:               "API Rate-Limiter & Cache Warmup Optimization",
			Cwd:                 "/workspace/billing-service",
			UpdatedAt:           now.Add(-6 * time.Hour).UTC().Format(time.RFC3339Nano),
			ActiveModel:         "gemini-3-pro",
			UserTurns:           5,
			Generations:         14,
			SubagentCount:       1,
			TotalPromptTokens:   286000,
			OverallCacheHitRate: 81.2,
			WarmCacheHitPct:     floatPtr(87.5),
			ActualCostUSD:       0.1480,
			CacheSavingsUSD:     0.1920,
			WasteUSD:            0.0080,
			IsoFlashCostUSD:     0.0390,
			IsoProCostUSD:       0.1480,
			PricingConfidence:   "exact",
			Grade:               "A",
			Score:               94,
		},
		{
			ConversationID:      "demo-peer-triage",
			Title:               "Quick CLI Flag Triage & Unit Test Verification",
			Cwd:                 cwd,
			UpdatedAt:           now.Add(-22 * time.Hour).UTC().Format(time.RFC3339Nano),
			ActiveModel:         "gemini-3.8-flash",
			UserTurns:           3,
			Generations:         6,
			SubagentCount:       0,
			TotalPromptTokens:   92400,
			OverallCacheHitRate: 79.4,
			WarmCacheHitPct:     floatPtr(86.1),
			ActualCostUSD:       0.0195,
			CacheSavingsUSD:     0.0164,
			WasteUSD:            0.0,
			IsoFlashCostUSD:     0.0195,
			IsoProCostUSD:       0.0790,
			PricingConfidence:   "exact",
			Grade:               "A",
			Score:               96,
		},
	}

	return models.AccountFinops{
		Mode:                 "demo",
		GeneratedAt:          dp.GeneratedAt,
		ServerTimeMs:         dp.ServerTimeMs,
		ScopeWindow:          scopeWindow,
		ActiveWindow:         active,
		RootSessionCount:     12,
		SubagentSessionCount: 18,
		DailyBurnAvg7dUSD:    pricing.RoundUSD(d7.ActualCostUSD / 7.0),
		WarmCacheHitPct:      &warm,
		Windows: models.AccountWindows{
			Today:      todayBucket,
			Last7Days:  d7,
			Last30Days: d30,
			AllIndexed: allB,
		},
		DailyTrend: trend,
		Workspaces: []models.WorkspaceSlice{
			{Workspace: cwd, SessionCount: 8, Generations: 112, TotalPromptTokens: 2840000, ActualCostUSD: pricing.RoundUSD(active.ActualCostUSD * 0.68), CacheSavingsUSD: pricing.RoundUSD(active.CacheSavingsUSD * 0.68), OverallCacheHitRate: 76.4},
			{Workspace: "/workspace/billing-service", SessionCount: 4, Generations: 54, TotalPromptTokens: 1210000, ActualCostUSD: pricing.RoundUSD(active.ActualCostUSD * 0.32), CacheSavingsUSD: pricing.RoundUSD(active.CacheSavingsUSD * 0.32), OverallCacheHitRate: 81.2},
		},
		ModelTiers: []models.ModelTierSlice{
			{TierID: "pro", Label: "Pro / Frontier Tier", Generations: 78, TotalPromptTokens: 1920000, TotalOutputTokens: 48000, ActualCostUSD: pricing.RoundUSD(active.ActualCostUSD * 0.62), CacheSavingsUSD: pricing.RoundUSD(active.CacheSavingsUSD * 0.65), SharePct: 62.0},
			{TierID: "balanced-medium", Label: "Balanced / Medium Tier", Generations: 46, TotalPromptTokens: 1140000, TotalOutputTokens: 29000, ActualCostUSD: pricing.RoundUSD(active.ActualCostUSD * 0.26), CacheSavingsUSD: pricing.RoundUSD(active.CacheSavingsUSD * 0.24), SharePct: 26.0},
			{TierID: "flash", Label: "Flash Tier (Default / Auto)", Generations: 42, TotalPromptTokens: 990000, TotalOutputTokens: 24000, ActualCostUSD: pricing.RoundUSD(active.ActualCostUSD * 0.12), CacheSavingsUSD: pricing.RoundUSD(active.CacheSavingsUSD * 0.11), SharePct: 12.0},
		},
		TopSessions:   rows,
		AllSessions:   rows,
		SkillInsights: dp.SkillInsights,
		ToolBreakdown: dp.ToolBreakdown,
		CacheInsights: dp.CacheInsights,
		WasteLedger:   &dp.WasteLedger,
		Governance:    dp.Governance,
	}
}
