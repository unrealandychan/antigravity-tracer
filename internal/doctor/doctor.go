// SPDX-License-Identifier: Apache-2.0

package doctor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
)

const (
	RuleFileCapBytes         int64 = 24_000
	DefaultRulesBudgetTokens int64 = 20_000
	SkillBloatThresholdBytes int64 = 5_120
	SkillStrictMaxBytes      int64 = 12_288
	SkillDescWarnBytes       int   = 512
	MCPHeavySchemaBytes      int64 = 16_384
	MCPLargeToolBytes        int64 = 4_096
	MCPManyToolsThreshold    int   = 15
	CliffThresholdTokens     int64 = 200_000
)

var allowedPluginManifestKeys = map[string]bool{
	"name":             true,
	"displayName":      true,
	"version":          true,
	"description":      true,
	"logo":             true,
	"suggestedPrompts": true,
	"disabled":         true,
}

type AuditOptions struct {
	Cwd             string
	HomeDir         string
	GeminiConfigDir string
	AppDataDir      string
	DataDir         string
}

type auditPaths struct {
	cwd             string
	home            string
	geminiConfigDir string
	appDataDir      string
	dataDir         string
}

type pluginConfigEntry struct {
	hasEntry bool
	enabled  bool
}

type frontmatterDoc struct {
	scalars map[string]string
	lists   map[string][]string
}

func resolveAuditPaths(opts AuditOptions) auditPaths {
	cwd := strings.TrimSpace(opts.Cwd)
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	if cwd != "" {
		if abs, err := filepath.Abs(cwd); err == nil {
			cwd = filepath.Clean(abs)
		} else {
			cwd = filepath.Clean(cwd)
		}
	}

	home := strings.TrimSpace(opts.HomeDir)
	if home == "" {
		if hd, err := os.UserHomeDir(); err == nil {
			home = hd
		}
	}
	if home != "" {
		if abs, err := filepath.Abs(home); err == nil {
			home = filepath.Clean(abs)
		} else {
			home = filepath.Clean(home)
		}
	}

	geminiCfg := strings.TrimSpace(opts.GeminiConfigDir)
	if geminiCfg == "" && home != "" {
		geminiCfg = filepath.Join(home, ".gemini", "config")
	}
	if geminiCfg != "" {
		if abs, err := filepath.Abs(geminiCfg); err == nil {
			geminiCfg = filepath.Clean(abs)
		} else {
			geminiCfg = filepath.Clean(geminiCfg)
		}
	}

	appData := strings.TrimSpace(opts.AppDataDir)
	if appData == "" {
		if envApp := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); envApp != "" {
			appData = envApp
		} else if home != "" {
			candidates := []string{
				filepath.Join(home, ".gemini", "antigravity"),
				filepath.Join(home, ".gemini", "antigravity-cli"),
				filepath.Join(home, ".gemini", "jetski"),
			}
			appData = candidates[0]
			for _, cand := range candidates {
				if st, err := os.Stat(filepath.Join(cand, "mcp")); err == nil && st.IsDir() {
					appData = cand
					break
				}
			}
		}
	}
	if appData != "" {
		if abs, err := filepath.Abs(appData); err == nil {
			appData = filepath.Clean(abs)
		} else {
			appData = filepath.Clean(appData)
		}
	}

	dataDir := strings.TrimSpace(opts.DataDir)
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}

	return auditPaths{
		cwd:             cwd,
		home:            home,
		geminiConfigDir: geminiCfg,
		appDataDir:      appData,
		dataDir:         dataDir,
	}
}

func canonicalPath(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	cleaned := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil && resolved != "" {
		return filepath.Clean(resolved)
	}
	if abs, err := filepath.Abs(cleaned); err == nil {
		return filepath.Clean(abs)
	}
	return cleaned
}

func warmCarry30ProUSD(tokens int64, pro pricing.Tier) float64 {
	if tokens <= 0 {
		return 0
	}
	tokM := float64(tokens) / 1_000_000.0
	turn1 := pricing.RoundUSD(tokM * pro.InputPer1M)
	return pricing.RoundUSD(turn1 + 29.0*tokM*pro.CacheReadPer1M)
}

func displayRelOrHome(path, cwd, home string) string {
	if cwd != "" {
		sep := string(filepath.Separator)
		if path == cwd {
			return "."
		}
		if strings.HasPrefix(path, cwd+sep) {
			if rel, err := filepath.Rel(cwd, path); err == nil {
				return filepath.ToSlash(rel)
			}
		}
	}
	if home != "" {
		sep := string(filepath.Separator)
		if path == home {
			return "~"
		}
		if strings.HasPrefix(path, home+sep) {
			return "~/" + filepath.ToSlash(strings.TrimPrefix(path, home+sep))
		}
	}
	return filepath.ToSlash(path)
}

func AuditContextTax(opts AuditOptions) models.ContextTaxAudit {
	paths := resolveAuditPaths(opts)
	pCfg := pricing.LoadConfig(paths.dataDir)
	proTier, ok := pCfg.Tiers["pro"]
	if !ok {
		proTier = pricing.DefaultTiers()["pro"]
	}

	seenFiles := make(map[string]bool)
	seenPluginDirs := make(map[string]bool)

	rules := make([]models.RuleFileTax, 0, 8)
	plugins := make([]models.PluginTaxItem, 0, 8)
	skills := make([]models.SkillTaxItem, 0, 16)
	mcpServers := make([]models.MCPServerTaxItem, 0, 8)
	remediations := make([]models.TaxRemediation, 0, 8)

	var alwaysOnRulesTokens int64
	var skillCatalogTokens int64
	var bloatedSkillCount int
	var mcpSchemaTokens int64

	addRuleFile := func(filePath, scope, kind string, forceAlwaysOn bool) (int64, bool) {
		canon := canonicalPath(filePath)
		if canon == "" || seenFiles[canon] {
			return 0, false
		}
		st, err := os.Stat(filePath)
		if err != nil || !st.Mode().IsRegular() {
			return 0, false
		}
		raw, err := os.ReadFile(filePath)
		if err != nil {
			return 0, false
		}
		seenFiles[canon] = true

		rawBytes := st.Size()
		effBytes := rawBytes
		truncated := false
		if effBytes > RuleFileCapBytes {
			effBytes = RuleFileCapBytes
			truncated = true
		}
		estTok := (effBytes + 3) / 4

		trigger := "always_on"
		if !forceAlwaysOn {
			trigger = classifyRuleTrigger(raw)
		}

		carry := 0.0
		if trigger == "always_on" {
			alwaysOnRulesTokens += estTok
			carry = warmCarry30ProUSD(estTok, proTier)
		}
		disp := displayRelOrHome(filePath, paths.cwd, paths.home)
		rules = append(rules, models.RuleFileTax{
			Path:              filePath,
			DisplayPath:       disp,
			Scope:             scope,
			Kind:              kind,
			Trigger:           trigger,
			RawBytes:          rawBytes,
			EffectiveBytes:    effBytes,
			Truncated:         truncated,
			EstimatedTokens:   estTok,
			Carry30TurnProUSD: carry,
		})

		if truncated {
			reclaim := int64(0)
			if trigger == "always_on" && estTok > 2_000 {
				reclaim = estTok - 2_000
			}
			remediations = append(remediations, models.TaxRemediation{
				ID:                  "tax-rule-truncated-" + sanitizeSlug(disp),
				Severity:            "HIGH",
				Layer:               "rules",
				Title:               fmt.Sprintf("Rule file %s (%s B) exceeds Antigravity's 24,000-byte per-file cap", filepath.Base(filePath), formatIntCommas(rawBytes)),
				Action:              fmt.Sprintf("Split %s into targeted glob-scoped `.agents/rules/*.md` files or on-demand `skills/*/references/*.md` so trailing instructions are not silently truncated at 24 KB.", disp),
				TargetPath:          filePath,
				ReclaimableTurn0Tok: reclaim,
			})
		}
		return estTok, trigger == "always_on"
	}

	addSkillFile := func(skillDir, scope, pluginName string) (models.SkillTaxItem, bool) {
		skillMdPath := filepath.Join(skillDir, "SKILL.md")
		canon := canonicalPath(skillMdPath)
		if canon == "" || seenFiles[canon] {
			return models.SkillTaxItem{}, false
		}
		st, err := os.Stat(skillMdPath)
		if err != nil || !st.Mode().IsRegular() {
			return models.SkillTaxItem{}, false
		}
		raw, err := os.ReadFile(skillMdPath)
		if err != nil {
			return models.SkillTaxItem{}, false
		}
		seenFiles[canon] = true

		fm := parseFrontmatter(raw)
		skillName := strings.TrimSpace(fm.scalars["name"])
		if skillName == "" {
			skillName = filepath.Base(skillDir)
		}
		desc := strings.TrimSpace(fm.scalars["description"])
		entryBytes := st.Size()
		catTok := int64((len(skillName) + len(desc) + 32 + 3) / 4)
		onDemandTok := (entryBytes + 3) / 4
		hasRefs := isDirFollowSymlink(filepath.Join(skillDir, "references")) || isDirFollowSymlink(filepath.Join(skillDir, "scripts"))
		isBloated := entryBytes > SkillBloatThresholdBytes
		exceedsStrict := entryBytes > SkillStrictMaxBytes
		carry := warmCarry30ProUSD(catTok, proTier)

		item := models.SkillTaxItem{
			Name:                skillName,
			Scope:               scope,
			PluginName:          pluginName,
			Path:                skillMdPath,
			DescriptionBytes:    int64(len(desc)),
			EntryBytes:          entryBytes,
			CatalogTokens:       catTok,
			OnDemandTokens:      onDemandTok,
			HasReferences:       hasRefs,
			IsBloated:           isBloated,
			ExceedsValidatorMax: exceedsStrict,
			Carry30TurnProUSD:   carry,
		}
		skills = append(skills, item)
		skillCatalogTokens += catTok
		if isBloated {
			bloatedSkillCount++
		}

		targetURI := ""
		if pluginName != "" {
			targetURI = "customization://" + pluginName
		}

		if exceedsStrict {
			remediations = append(remediations, models.TaxRemediation{
				ID:                  "tax-skill-strict-" + sanitizeSlug(skillName),
				Severity:            "HIGH",
				Layer:               "skills",
				Title:               fmt.Sprintf("Skill %q (%s B) exceeds strict 12 KB validator cap", skillName, formatIntCommas(entryBytes)),
				Action:              fmt.Sprintf("Compact `%s/SKILL.md` under 5 KB and move detailed examples or schemas into `%s/references/*.md` for progressive disclosure.", skillName, skillName),
				TargetURI:           targetURI,
				TargetPath:          skillMdPath,
				ReclaimableTurn0Tok: 0,
			})
		} else if isBloated {
			remediations = append(remediations, models.TaxRemediation{
				ID:                  "tax-skill-bloated-" + sanitizeSlug(skillName),
				Severity:            "MEDIUM",
				Layer:               "skills",
				Title:               fmt.Sprintf("Skill %q (%s B) exceeds 5 KB progressive-disclosure target", skillName, formatIntCommas(entryBytes)),
				Action:              fmt.Sprintf("Move reference tables and lengthy templates out of `%s/SKILL.md` into `%s/references/` so invocations carry a lean entrypoint.", skillName, skillName),
				TargetURI:           targetURI,
				TargetPath:          skillMdPath,
				ReclaimableTurn0Tok: 0,
			})
		}

		if len(desc) > SkillDescWarnBytes {
			reclaimDesc := int64((len(desc) - 256 + 3) / 4)
			if reclaimDesc < 1 {
				reclaimDesc = 1
			}
			sev := "LOW"
			if len(desc) > 1024 {
				sev = "MEDIUM"
			}
			remediations = append(remediations, models.TaxRemediation{
				ID:                  "tax-skill-desc-" + sanitizeSlug(skillName),
				Severity:            sev,
				Layer:               "skills",
				Title:               fmt.Sprintf("Skill %q frontmatter description (%d B) bloats Turn-0 skill catalog", skillName, len(desc)),
				Action:              fmt.Sprintf("Trim `description` in `%s/SKILL.md` to <250 bytes of trigger keywords so every Turn-0 prompt carries a compact catalog entry.", skillName),
				TargetURI:           targetURI,
				TargetPath:          skillMdPath,
				ReclaimableTurn0Tok: reclaimDesc,
			})
		}

		return item, true
	}

	if paths.home != "" {
		userGeminiDir := filepath.Join(paths.home, ".gemini")
		addRuleFile(filepath.Join(userGeminiDir, "GEMINI.md"), "user", "gemini_md", true)
		addRuleFile(filepath.Join(userGeminiDir, "AGENTS.md"), "user", "agents_md", true)
		for _, mdPath := range sortedMarkdownFiles(filepath.Join(userGeminiDir, "rules")) {
			addRuleFile(mdPath, "user", "rule_md", false)
		}
	}

	if paths.cwd != "" {
		for _, ancDir := range ancestorChain(paths.cwd, paths.home) {
			scope := "ancestor"
			if ancDir == paths.cwd {
				scope = "workspace"
			} else if paths.home != "" && ancDir == paths.home {
				scope = "user"
			}
			addRuleFile(filepath.Join(ancDir, "GEMINI.md"), scope, "gemini_md", true)
			addRuleFile(filepath.Join(ancDir, "AGENTS.md"), scope, "agents_md", true)
			for _, mdPath := range sortedMarkdownFiles(filepath.Join(ancDir, ".agents", "rules")) {
				addRuleFile(mdPath, scope, "rule_md", false)
			}
		}
	}

	pluginCfgMap := loadReadOnlyPluginConfig(paths.geminiConfigDir)
	pluginRoots := make([]struct {
		dir   string
		scope string
	}, 0, 2)
	if paths.geminiConfigDir != "" {
		pluginRoots = append(pluginRoots, struct {
			dir   string
			scope string
		}{dir: filepath.Join(paths.geminiConfigDir, "plugins"), scope: "user"})
	}
	if paths.cwd != "" {
		pluginRoots = append(pluginRoots, struct {
			dir   string
			scope string
		}{dir: filepath.Join(paths.cwd, ".agents", "plugins"), scope: "workspace"})
	}

	for _, pr := range pluginRoots {
		for _, plugDir := range sortedSubdirsFollowSymlink(pr.dir) {
			canonPlug := canonicalPath(plugDir)
			if canonPlug == "" || seenPluginDirs[canonPlug] {
				continue
			}
			seenPluginDirs[canonPlug] = true

			dirName := filepath.Base(plugDir)
			manifestPath := filepath.Join(plugDir, "plugin.json")
			if !isRegularFile(manifestPath) {
				alt := filepath.Join(plugDir, ".gemini-plugin", "plugin.json")
				if isRegularFile(alt) {
					manifestPath = alt
				}
			}

			manifestName, version, manifestDisabled, invalidKeys := inspectPluginManifest(manifestPath)
			enabled := !manifestDisabled
			if cfgEntry, exists := pluginCfgMap[dirName]; exists && cfgEntry.hasEntry {
				enabled = cfgEntry.enabled
			}

			nameMismatch := manifestName != "" && manifestName != dirName
			ruleFiles := sortedMarkdownFiles(filepath.Join(plugDir, "rules"))
			var plugRuleCnt int
			var plugRuleToks int64
			for _, rf := range ruleFiles {
				if enabled {
					tok, isAlwaysOn := addRuleFile(rf, "plugin:"+dirName, "plugin_rule_md", false)
					if isAlwaysOn {
						plugRuleCnt++
						plugRuleToks += tok
					}
				} else {
					if raw, err := os.ReadFile(rf); err == nil && classifyRuleTrigger(raw) == "always_on" {
						eff := int64(len(raw))
						if eff > RuleFileCapBytes {
							eff = RuleFileCapBytes
						}
						plugRuleCnt++
						plugRuleToks += (eff + 3) / 4
					}
				}
			}

			skillDirs := sortedSubdirsFollowSymlink(filepath.Join(plugDir, "skills"))
			var plugSkillCnt int
			var plugCatBytes int64
			var plugCatToks int64
			var bloatedNames []string
			var strictNames []string
			for _, sd := range skillDirs {
				smPath := filepath.Join(sd, "SKILL.md")
				st, err := os.Stat(smPath)
				if err != nil || !st.Mode().IsRegular() {
					continue
				}
				plugSkillCnt++
				if enabled {
					if skItem, added := addSkillFile(sd, "plugin", dirName); added {
						plugCatBytes += int64(len(skItem.Name)) + skItem.DescriptionBytes
						plugCatToks += skItem.CatalogTokens
						if skItem.IsBloated {
							bloatedNames = append(bloatedNames, skItem.Name)
						}
						if skItem.ExceedsValidatorMax {
							strictNames = append(strictNames, skItem.Name)
						}
					}
				} else {
					sName := filepath.Base(sd)
					if st.Size() > SkillBloatThresholdBytes {
						bloatedNames = append(bloatedNames, sName)
					}
					if st.Size() > SkillStrictMaxBytes {
						strictNames = append(strictNames, sName)
					}
				}
			}

			agentCnt := len(sortedMarkdownFiles(filepath.Join(plugDir, "agents")))
			hookCnt := countHookHandlers(filepath.Join(plugDir, "hooks.json"))
			sidecarCnt := countPluginSidecars(filepath.Join(plugDir, "sidecars"))

			estTok := int64(0)
			carryUSD := 0.0
			if enabled {
				estTok = plugRuleToks + plugCatToks
				carryUSD = warmCarry30ProUSD(estTok, proTier)
			}

			plugins = append(plugins, models.PluginTaxItem{
				Name:              dirName,
				ManifestName:      manifestName,
				Version:           version,
				Scope:             pr.scope,
				Path:              plugDir,
				Enabled:           enabled,
				NameMismatch:      nameMismatch,
				InvalidKeys:       invalidKeys,
				AlwaysOnRulesCnt:  plugRuleCnt,
				AlwaysOnRuleToks:  plugRuleToks,
				SkillCount:        plugSkillCnt,
				BloatedSkills:     bloatedNames,
				OversizedStrict:   strictNames,
				AgentCount:        agentCnt,
				HookCount:         hookCnt,
				SidecarCount:      sidecarCnt,
				CatalogBytes:      plugCatBytes,
				EstimatedTokens:   estTok,
				Carry30TurnProUSD: carryUSD,
			})

			customURI := "customization://" + dirName
			if nameMismatch {
				remediations = append(remediations, models.TaxRemediation{
					ID:                  "tax-plugin-name-mismatch-" + sanitizeSlug(dirName),
					Severity:            "MEDIUM",
					Layer:               "plugins",
					Title:               fmt.Sprintf("Plugin directory %q mismatches manifest name %q", dirName, manifestName),
					Action:              fmt.Sprintf("Align `plugin.json` `\"name\"` with directory basename %q because `agy plugin enable/disable` keys `config.json` on directory basename.", dirName),
					TargetURI:           customURI,
					TargetPath:          manifestPath,
					ReclaimableTurn0Tok: 0,
				})
			}
			if len(invalidKeys) > 0 {
				remediations = append(remediations, models.TaxRemediation{
					ID:                  "tax-plugin-invalid-keys-" + sanitizeSlug(dirName),
					Severity:            "MEDIUM",
					Layer:               "plugins",
					Title:               fmt.Sprintf("Plugin %q manifest contains non-standard key(s): %s", dirName, strings.Join(invalidKeys, ", ")),
					Action:              fmt.Sprintf("Remove unsupported key(s) (%s) from `%s` so `agy plugin validate --strict` passes cleanly.", strings.Join(invalidKeys, ", "), displayRelOrHome(manifestPath, paths.cwd, paths.home)),
					TargetURI:           customURI,
					TargetPath:          manifestPath,
					ReclaimableTurn0Tok: 0,
				})
			}
			if enabled && plugRuleToks > 0 {
				sev := "MEDIUM"
				if plugRuleToks >= 2_500 {
					sev = "HIGH"
				}
				remediations = append(remediations, models.TaxRemediation{
					ID:                  "tax-plugin-always-on-rules-" + sanitizeSlug(dirName),
					Severity:            sev,
					Layer:               "plugins",
					Title:               fmt.Sprintf("Active plugin %q injects %s Turn-0 tokens via always-on `rules/`", dirName, formatIntCommas(plugRuleToks)),
					Action:              fmt.Sprintf("Migrate `%s/rules/*.md` into progressive-disclosure `skills/` (or disable unused plugin via `%s`) so every chat avoids Turn-0 rule tax.", dirName, customURI),
					TargetURI:           customURI,
					TargetPath:          filepath.Join(plugDir, "rules"),
					ReclaimableTurn0Tok: plugRuleToks,
				})
			}
		}
	}

	skillRoots := make([]struct {
		dir   string
		scope string
	}, 0, 3)
	if paths.cwd != "" {
		skillRoots = append(skillRoots, struct {
			dir   string
			scope string
		}{dir: filepath.Join(paths.cwd, ".agents", "skills"), scope: "workspace"})
	}
	if paths.home != "" {
		skillRoots = append(skillRoots,
			struct {
				dir   string
				scope string
			}{dir: filepath.Join(paths.home, ".gemini", "skills"), scope: "user"},
			struct {
				dir   string
				scope string
			}{dir: filepath.Join(paths.home, ".agents", "skills"), scope: "user"},
		)
	}
	for _, sr := range skillRoots {
		for _, sd := range sortedSubdirsFollowSymlink(sr.dir) {
			addSkillFile(sd, sr.scope, "")
		}
	}

	if paths.appDataDir != "" {
		seenMCPDirs := make(map[string]bool)
		mcpRoot := filepath.Join(paths.appDataDir, "mcp")
		for _, srvDir := range sortedSubdirsFollowSymlink(mcpRoot) {
			canonSrv := canonicalPath(srvDir)
			if canonSrv == "" || seenMCPDirs[canonSrv] {
				continue
			}
			seenMCPDirs[canonSrv] = true

			srvName := filepath.Base(srvDir)
			entries, err := os.ReadDir(srvDir)
			if err != nil {
				continue
			}
			var schemaBytes int64
			var instrBytes int64
			var toolCount int
			var largestBytes int64
			var largestName string

			for _, ent := range entries {
				full := filepath.Join(srvDir, ent.Name())
				st, serr := os.Stat(full)
				if serr != nil || !st.Mode().IsRegular() {
					continue
				}
				if strings.EqualFold(ent.Name(), "instructions.md") {
					instrBytes = st.Size()
					continue
				}
				if !strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
					continue
				}
				sz := st.Size()
				toolCount++
				schemaBytes += sz
				if sz > largestBytes {
					largestBytes = sz
					largestName = strings.TrimSuffix(ent.Name(), ".json")
				}
			}
			if toolCount == 0 && instrBytes == 0 {
				continue
			}

			eagerTok := (schemaBytes + 3) / 4
			lazyTok := int64(12 * toolCount)
			carryUSD := warmCarry30ProUSD(eagerTok, proTier)
			mcpSchemaTokens += eagerTok

			mcpServers = append(mcpServers, models.MCPServerTaxItem{
				ServerName:        srvName,
				Path:              srvDir,
				ToolCount:         toolCount,
				SchemaBytes:       schemaBytes,
				InstructionsBytes: instrBytes,
				LargestToolName:   largestName,
				LargestToolBytes:  largestBytes,
				EagerEstTokens:    eagerTok,
				LazyCatalogToks:   lazyTok,
				Carry30TurnProUSD: carryUSD,
			})

			if schemaBytes > MCPHeavySchemaBytes || largestBytes > MCPLargeToolBytes || toolCount > MCPManyToolsThreshold {
				reclaim := eagerTok - lazyTok
				if reclaim < 0 {
					reclaim = 0
				}
				sev := "MEDIUM"
				if schemaBytes > 24_576 || toolCount >= 25 {
					sev = "HIGH"
				}
				remediations = append(remediations, models.TaxRemediation{
					ID:                  "tax-mcp-schema-" + sanitizeSlug(srvName),
					Severity:            sev,
					Layer:               "mcp",
					Title:               fmt.Sprintf("MCP server %q exposes %d tool schema(s) (%s B · ~%s eager tokens)", srvName, toolCount, formatIntCommas(schemaBytes), formatIntCommas(eagerTok)),
					Action:              fmt.Sprintf("Prefer lazy-loaded MCP tools or zero-schema MCP `resources/read` URIs on %q (largest schema `%s`: %s B) to reclaim up to %s Turn-0 tokens.", srvName, largestName, formatIntCommas(largestBytes), formatIntCommas(reclaim)),
					TargetURI:           "customization://mcp/" + srvName,
					TargetPath:          srvDir,
					ReclaimableTurn0Tok: reclaim,
				})
			}
		}
	}

	rulesOverBudget := alwaysOnRulesTokens > DefaultRulesBudgetTokens
	if rulesOverBudget {
		excess := alwaysOnRulesTokens - DefaultRulesBudgetTokens
		remediations = append(remediations, models.TaxRemediation{
			ID:                  "tax-rules-over-budget",
			Severity:            "HIGH",
			Layer:               "rules",
			Title:               fmt.Sprintf("Always-on rules (%s tok) exceed Antigravity's 20,000-token inline budget", formatIntCommas(alwaysOnRulesTokens)),
			Action:              "Demote domain-specific instructions from `AGENTS.md`/`GEMINI.md` into glob-scoped `.agents/rules/*.md` (`globs: [...]`) or on-demand `skills/*/SKILL.md`.",
			TargetPath:          paths.cwd,
			ReclaimableTurn0Tok: excess,
		})
	}

	for i := range remediations {
		remediations[i].Savings30TurnProUSD = warmCarry30ProUSD(remediations[i].ReclaimableTurn0Tok, proTier)
	}

	sevRank := map[string]int{"HIGH": 0, "MEDIUM": 1, "LOW": 2}
	sort.SliceStable(remediations, func(i, j int) bool {
		ri, okI := sevRank[remediations[i].Severity]
		if !okI {
			ri = 3
		}
		rj, okJ := sevRank[remediations[j].Severity]
		if !okJ {
			rj = 3
		}
		if ri != rj {
			return ri < rj
		}
		if remediations[i].Savings30TurnProUSD != remediations[j].Savings30TurnProUSD {
			return remediations[i].Savings30TurnProUSD > remediations[j].Savings30TurnProUSD
		}
		return remediations[i].ID < remediations[j].ID
	})

	estTurn0 := alwaysOnRulesTokens + skillCatalogTokens + mcpSchemaTokens
	cliffPct := pricing.Round2((float64(estTurn0) / float64(CliffThresholdTokens)) * 100.0)
	tokM := float64(estTurn0) / 1_000_000.0
	turn1Pro := pricing.RoundUSD(tokM * proTier.InputPer1M)
	warm30Pro := pricing.RoundUSD(turn1Pro + 29.0*tokM*proTier.CacheReadPer1M)
	cold30Pro := pricing.RoundUSD(30.0 * tokM * proTier.InputPer1M)

	score, grade := computeTaxHealthScore(estTurn0, remediations)

	return models.ContextTaxAudit{
		GeneratedAt:              time.Now().UTC().Format(time.RFC3339Nano),
		Workspace:                paths.cwd,
		Rules:                    rules,
		Plugins:                  plugins,
		Skills:                   skills,
		MCPServers:               mcpServers,
		AlwaysOnRulesTokens:      alwaysOnRulesTokens,
		RulesBudgetTokens:        DefaultRulesBudgetTokens,
		RulesOverBudget:          rulesOverBudget,
		SkillCatalogTokens:       skillCatalogTokens,
		BloatedSkillCount:        bloatedSkillCount,
		MCPSchemaTokens:          mcpSchemaTokens,
		EstimatedTurn0Tokens:     estTurn0,
		CliffHeadroomConsumedPct: cliffPct,
		Turn1UncachedProUSD:      turn1Pro,
		Carry30TurnWarmProUSD:    warm30Pro,
		Carry30TurnColdProUSD:    cold30Pro,
		HealthScore:              score,
		Grade:                    grade,
		Remediations:             remediations,
	}
}

func computeTaxHealthScore(estTurn0 int64, remediations []models.TaxRemediation) (int, string) {
	score := 100
	if estTurn0 > 10_000 {
		pen := int((estTurn0 - 10_000) / 2_500)
		if pen > 25 {
			pen = 25
		}
		score -= pen
	}
	for _, r := range remediations {
		switch r.Severity {
		case "HIGH":
			score -= 12
		case "MEDIUM":
			score -= 5
		case "LOW":
			score -= 2
		}
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	grade := "F"
	switch {
	case score >= 90:
		grade = "A"
	case score >= 80:
		grade = "B"
	case score >= 70:
		grade = "C"
	case score >= 60:
		grade = "D"
	}
	return score, grade
}

func FormatAuditCLI(audit models.ContextTaxAudit, useColor bool) string {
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

	gradeBadge := fmt.Sprintf("%s (%d/100)", audit.Grade, audit.HealthScore)
	switch audit.Grade {
	case "A", "B":
		gradeBadge = cEmerald(gradeBadge)
	case "C", "D":
		gradeBadge = cAmber(gradeBadge)
	default:
		gradeBadge = cRose(gradeBadge)
	}

	ws := audit.Workspace
	if ws == "" {
		ws = "(current directory)"
	}

	rulesStatus := fmt.Sprintf("%s / %s tok", formatIntCommas(audit.AlwaysOnRulesTokens), formatIntCommas(audit.RulesBudgetTokens))
	if audit.RulesOverBudget {
		rulesStatus = cRose(rulesStatus + " [OVER BUDGET]")
	} else {
		rulesStatus = cEmerald(rulesStatus)
	}

	activePlugins := 0
	disabledPlugins := 0
	for _, p := range audit.Plugins {
		if p.Enabled {
			activePlugins++
		} else {
			disabledPlugins++
		}
	}
	totalMCPTools := 0
	for _, m := range audit.MCPServers {
		totalMCPTools += m.ToolCount
	}

	lines := []string{
		fmt.Sprintf("%s  [Hygiene Grade: %s]", cBold("Antigravity Tracer — Turn-0 Context Tax Audit"), gradeBadge),
		strings.Repeat("─", 78),
		fmt.Sprintf("Workspace                 : %s", ws),
		fmt.Sprintf("Estimated Turn-0 Overhead : %s tokens (%.2f%% of 200K Pro cliff headroom)", cCyan(formatIntCommas(audit.EstimatedTurn0Tokens)), audit.CliffHeadroomConsumedPct),
		fmt.Sprintf("30-Turn Pro Carry Cost    : Turn 1 $%.4f · Warm 30t %s · Cold 30t %s", audit.Turn1UncachedProUSD, cCyan(fmt.Sprintf("$%.4f", audit.Carry30TurnWarmProUSD)), cAmber(fmt.Sprintf("$%.4f", audit.Carry30TurnColdProUSD))),
		strings.Repeat("─", 78),
		cBold("Layer Breakdown"),
		fmt.Sprintf("  1. Rules       : %d file(s) · Always-on %s", len(audit.Rules), rulesStatus),
		fmt.Sprintf("  2. Plugins     : %d active, %d disabled", activePlugins, disabledPlugins),
		fmt.Sprintf("  3. Skills      : %d active skill(s) (%d bloated >5 KB) · Catalog %s tok", len(audit.Skills), audit.BloatedSkillCount, formatIntCommas(audit.SkillCatalogTokens)),
		fmt.Sprintf("  4. MCP Schemas : %d server(s), %d tool(s) · Eager worst-case %s tok", len(audit.MCPServers), totalMCPTools, formatIntCommas(audit.MCPSchemaTokens)),
	}

	if len(audit.Remediations) == 0 {
		lines = append(lines,
			strings.Repeat("─", 78),
			cEmerald("Zero actionable Turn-0 customization bloat detected."),
		)
		return strings.Join(lines, "\n")
	}

	lines = append(lines, strings.Repeat("─", 78), cBold(fmt.Sprintf("Top Remediations (%d)", len(audit.Remediations))))
	maxRem := len(audit.Remediations)
	if maxRem > 8 {
		maxRem = 8
	}
	for i := 0; i < maxRem; i++ {
		r := audit.Remediations[i]
		sev := "[" + r.Severity + "]"
		switch r.Severity {
		case "HIGH":
			sev = cRose(sev)
		case "MEDIUM":
			sev = cAmber(sev)
		default:
			sev = cDim(sev)
		}
		savingsPart := ""
		if r.ReclaimableTurn0Tok > 0 {
			savingsPart = fmt.Sprintf(" (-%s tok · saves $%.4f / 30t Pro)", formatIntCommas(r.ReclaimableTurn0Tok), r.Savings30TurnProUSD)
		}
		lines = append(lines, fmt.Sprintf("  %s %s%s", sev, r.Title, cCyan(savingsPart)))
		lines = append(lines, fmt.Sprintf("      %s", r.Action))
		if r.TargetURI != "" {
			lines = append(lines, fmt.Sprintf("      %s %s", cDim("URI:"), r.TargetURI))
		}
	}
	return strings.Join(lines, "\n")
}

func ancestorChain(cwd, home string) []string {
	stopRoot := filepath.VolumeName(cwd) + string(filepath.Separator)
	if home != "" {
		sep := string(filepath.Separator)
		if cwd == home || strings.HasPrefix(cwd, home+sep) {
			stopRoot = home
		}
	}
	var rev []string
	cur := cwd
	for depth := 0; depth < 64; depth++ {
		rev = append(rev, cur)
		if cur == stopRoot {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func loadReadOnlyPluginConfig(geminiConfigDir string) map[string]pluginConfigEntry {
	out := make(map[string]pluginConfigEntry)
	if geminiConfigDir == "" {
		return out
	}
	raw, err := os.ReadFile(filepath.Join(geminiConfigDir, "config.json"))
	if err != nil {
		return out
	}
	var doc struct {
		Plugins map[string]json.RawMessage `json:"plugins"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return out
	}
	for name, val := range doc.Plugins {
		var b bool
		if json.Unmarshal(val, &b) == nil {
			out[name] = pluginConfigEntry{hasEntry: true, enabled: b}
			continue
		}
		var obj struct {
			Enabled *bool `json:"enabled"`
		}
		if json.Unmarshal(val, &obj) == nil && obj.Enabled != nil {
			out[name] = pluginConfigEntry{hasEntry: true, enabled: *obj.Enabled}
		}
	}
	return out
}

func inspectPluginManifest(manifestPath string) (name, version string, disabled bool, invalidKeys []string) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return "", "", false, nil
	}
	var rawMap map[string]json.RawMessage
	if json.Unmarshal(raw, &rawMap) != nil {
		return "", "", false, nil
	}
	for k, v := range rawMap {
		switch k {
		case "name":
			_ = json.Unmarshal(v, &name)
			name = strings.TrimSpace(name)
		case "version":
			_ = json.Unmarshal(v, &version)
			version = strings.TrimSpace(version)
		case "disabled":
			_ = json.Unmarshal(v, &disabled)
		}
		if !allowedPluginManifestKeys[k] {
			invalidKeys = append(invalidKeys, k)
		}
	}
	sort.Strings(invalidKeys)
	return name, version, disabled, invalidKeys
}

func countHookHandlers(hooksPath string) int {
	raw, err := os.ReadFile(hooksPath)
	if err != nil {
		return 0
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return 0
	}
	cnt := 0
	for _, groupRaw := range top {
		var group map[string]json.RawMessage
		if json.Unmarshal(groupRaw, &group) != nil {
			continue
		}
		for k, evRaw := range group {
			if k == "enabled" {
				continue
			}
			var arr []json.RawMessage
			if json.Unmarshal(evRaw, &arr) == nil {
				cnt += len(arr)
			}
		}
	}
	return cnt
}

func countPluginSidecars(sidecarsRoot string) int {
	cnt := 0
	for _, d := range sortedSubdirsFollowSymlink(sidecarsRoot) {
		if isRegularFile(filepath.Join(d, "sidecar.json")) {
			cnt++
		}
	}
	return cnt
}

func classifyRuleTrigger(raw []byte) string {
	fm := parseFrontmatter(raw)
	if hasNonEmptyGlob(fm, "globs") || hasNonEmptyGlob(fm, "paths") || strings.EqualFold(fm.scalars["trigger"], "glob") {
		return "glob"
	}
	trig := strings.ToLower(strings.TrimSpace(fm.scalars["trigger"]))
	alwaysApply := strings.ToLower(strings.TrimSpace(fm.scalars["alwaysapply"]))
	if alwaysApply == "" {
		alwaysApply = strings.ToLower(strings.TrimSpace(fm.scalars["always_apply"]))
	}
	if trig == "manual" || alwaysApply == "false" {
		return "manual"
	}
	return "always_on"
}

func hasNonEmptyGlob(fm frontmatterDoc, key string) bool {
	for _, item := range fm.lists[key] {
		if strings.TrimSpace(item) != "" {
			return true
		}
	}
	val := strings.TrimSpace(fm.scalars[key])
	return val != "" && val != "[]" && val != "null" && val != "~"
}

func parseFrontmatter(raw []byte) frontmatterDoc {
	doc := frontmatterDoc{
		scalars: make(map[string]string),
		lists:   make(map[string][]string),
	}
	trimmed := bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	lines := strings.Split(string(trimmed), "\n")
	if len(lines) < 3 || strings.TrimRight(lines[0], "\r \t") != "---" {
		return doc
	}
	endIdx := -1
	for i := 1; i < len(lines); i++ {
		t := strings.TrimRight(lines[i], "\r \t")
		if t == "---" || t == "..." {
			endIdx = i
			break
		}
	}
	if endIdx < 1 {
		return doc
	}

	var activeKey string
	var blockFold bool
	for i := 1; i < endIdx; i++ {
		line := strings.TrimRight(lines[i], "\r")
		trimLeft := strings.TrimSpace(line)
		if trimLeft == "" || strings.HasPrefix(trimLeft, "#") {
			continue
		}
		isIndented := len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
		if isIndented && activeKey != "" {
			if strings.HasPrefix(trimLeft, "- ") || trimLeft == "-" {
				item := unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimLeft, "-")))
				if item != "" {
					doc.lists[activeKey] = append(doc.lists[activeKey], item)
				}
				continue
			}
			if blockFold || doc.scalars[activeKey] != "" {
				if doc.scalars[activeKey] == "" {
					doc.scalars[activeKey] = trimLeft
				} else {
					doc.scalars[activeKey] += " " + trimLeft
				}
				continue
			}
		}

		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			activeKey = ""
			blockFold = false
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:colon]))
		rest := strings.TrimSpace(line[colon+1:])
		activeKey = key
		blockFold = false

		if rest == "|" || rest == ">" || rest == "|-" || rest == ">-" {
			blockFold = true
			doc.scalars[key] = ""
			continue
		}
		if strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]") {
			inner := strings.TrimSpace(rest[1 : len(rest)-1])
			if inner != "" {
				for _, part := range strings.Split(inner, ",") {
					cleaned := unquoteYAML(strings.TrimSpace(part))
					if cleaned != "" {
						doc.lists[key] = append(doc.lists[key], cleaned)
					}
				}
			}
			doc.scalars[key] = rest
			continue
		}
		doc.scalars[key] = unquoteYAML(rest)
	}
	return doc
}

func unquoteYAML(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func sortedMarkdownFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, ent := range entries {
		if !strings.HasSuffix(strings.ToLower(ent.Name()), ".md") {
			continue
		}
		full := filepath.Join(dir, ent.Name())
		if st, serr := os.Stat(full); serr == nil && st.Mode().IsRegular() {
			out = append(out, full)
		}
	}
	sort.Strings(out)
	return out
}

func sortedSubdirsFollowSymlink(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, ent := range entries {
		full := filepath.Join(dir, ent.Name())
		if isDirFollowSymlink(full) {
			out = append(out, full)
		}
	}
	sort.Strings(out)
	return out
}

func isDirFollowSymlink(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isRegularFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// BuildDemoContextTaxAudit returns a synthetic Turn-0 audit without inspecting host ~/.gemini files.
func BuildDemoContextTaxAudit() models.ContextTaxAudit {
	return models.ContextTaxAudit{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Workspace:   "/workspace/order-router",
		Rules: []models.RuleFileTax{
			{
				Path:              "/workspace/order-router/AGENTS.md",
				DisplayPath:       "AGENTS.md",
				Scope:             "workspace",
				Kind:              "always_on",
				Trigger:           "always_on",
				RawBytes:          11200,
				EffectiveBytes:    11200,
				EstimatedTokens:   2800,
				Carry30TurnProUSD: 0.0289,
			},
			{
				Path:              "/workspace/order-router/.agents/rules/testing.md",
				DisplayPath:       ".agents/rules/testing.md",
				Scope:             "workspace",
				Kind:              "always_on",
				Trigger:           "always_on",
				RawBytes:          6400,
				EffectiveBytes:    6400,
				EstimatedTokens:   1600,
				Carry30TurnProUSD: 0.0165,
			},
		},
		Plugins: []models.PluginTaxItem{
			{
				Name:              "antigravity-tracer",
				ManifestName:      "antigravity-tracer",
				Version:           meta.ReadDiskVersion(),
				Scope:             "local",
				Path:              "~/.gemini/config/plugins/antigravity-tracer",
				Enabled:           true,
				SkillCount:        1,
				AgentCount:        1,
				HookCount:         5,
				SidecarCount:      1,
				CatalogBytes:      1920,
				EstimatedTokens:   480,
				Carry30TurnProUSD: 0.0050,
			},
			{
				Name:              "code-review-kit",
				ManifestName:      "code-review-kit",
				Version:           "1.2.0",
				Scope:             "local",
				Path:              "~/.gemini/config/plugins/code-review-kit",
				Enabled:           true,
				SkillCount:        2,
				BloatedSkills:     []string{"deep-audit"},
				CatalogBytes:      4800,
				EstimatedTokens:   1200,
				Carry30TurnProUSD: 0.0124,
			},
		},
		Skills: []models.SkillTaxItem{
			{
				Name:              "deep-audit",
				Scope:             "plugin:code-review-kit",
				PluginName:        "code-review-kit",
				Path:              "~/.gemini/config/plugins/code-review-kit/skills/deep-audit/SKILL.md",
				DescriptionBytes:  420,
				EntryBytes:        14800,
				CatalogTokens:     105,
				OnDemandTokens:    3700,
				IsBloated:         true,
				Carry30TurnProUSD: 0.0382,
			},
			{
				Name:              "tracer",
				Scope:             "plugin:antigravity-tracer",
				PluginName:        "antigravity-tracer",
				Path:              "~/.gemini/config/plugins/antigravity-tracer/skills/tracer/SKILL.md",
				DescriptionBytes:  240,
				EntryBytes:        1920,
				CatalogTokens:     60,
				OnDemandTokens:    480,
				IsBloated:         false,
				Carry30TurnProUSD: 0.0050,
			},
		},
		MCPServers: []models.MCPServerTaxItem{
			{
				ServerName:        "docs",
				Path:              "/workspace/order-router/mcp_config.json",
				ToolCount:         6,
				SchemaBytes:       9600,
				LargestToolName:   "search_api_docs",
				LargestToolBytes:  2400,
				EagerEstTokens:    2400,
				LazyCatalogToks:   420,
				Carry30TurnProUSD: 0.0248,
			},
			{
				ServerName:        "tracer",
				Path:              "~/.gemini/config/plugins/antigravity-tracer/mcp_config.json",
				ToolCount:         7,
				SchemaBytes:       7200,
				LargestToolName:   "get_session_pulse",
				LargestToolBytes:  1450,
				EagerEstTokens:    1800,
				LazyCatalogToks:   380,
				Carry30TurnProUSD: 0.0186,
			},
		},
		AlwaysOnRulesTokens:      4400,
		RulesBudgetTokens:        DefaultRulesBudgetTokens,
		RulesOverBudget:          false,
		SkillCatalogTokens:       1680,
		BloatedSkillCount:        1,
		MCPSchemaTokens:          4200,
		EstimatedTurn0Tokens:     10280,
		CliffHeadroomConsumedPct: 5.1,
		Turn1UncachedProUSD:      0.0129,
		Carry30TurnWarmProUSD:    0.1060,
		Carry30TurnColdProUSD:    0.3855,
		HealthScore:              88,
		Grade:                    "A",
		Remediations: []models.TaxRemediation{
			{
				ID:                  "demo-skill-split",
				Severity:            "medium",
				Layer:               "skills",
				Title:               "Split oversized SKILL.md (deep-audit) into progressive references",
				Action:              "Move extended checklists from SKILL.md into references/*.md so only a concise entrypoint loads on Turn 1.",
				ReclaimableTurn0Tok: 2100,
				Savings30TurnProUSD: 0.0217,
			},
			{
				ID:                  "demo-rule-glob",
				Severity:            "low",
				Layer:               "rules",
				Title:               "Scope testing.md rule with glob trigger",
				Action:              "Add a glob frontmatter trigger (e.g. **/*_test.go) so testing rules only inject when editing test files.",
				ReclaimableTurn0Tok: 1600,
				Savings30TurnProUSD: 0.0165,
			},
		},
	}
}

func sanitizeSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "item"
	}
	return res
}

func formatIntCommas(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		out = append(out, ',')
	}
	for i := rem; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, ',')
		}
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}
