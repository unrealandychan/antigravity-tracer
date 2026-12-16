// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/unrealandychan/antigravity-tracer/internal/analyzer"
	"github.com/unrealandychan/antigravity-tracer/internal/compare"
	"github.com/unrealandychan/antigravity-tracer/internal/doctor"
	"github.com/unrealandychan/antigravity-tracer/internal/exporter"
	"github.com/unrealandychan/antigravity-tracer/internal/insights"
	"github.com/unrealandychan/antigravity-tracer/internal/lifecycle"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type toolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type resourceReadParams struct {
	URI string `json:"uri"`
}

var resourceDefinitions = []map[string]any{
	{
		"uri":         "tracer://session/hud",
		"name":        "Active Session Tracer HUD",
		"description": "Active local session HUD, context fill toward 200K, warm cache hit %, USD spend, subagents, and alerts.",
		"mimeType":    "application/json",
	},
	{
		"uri":         "tracer://overall/7d",
		"name":        "7-Day Local History Rollup",
		"description": "7-day local multi-session rollup, daily burn average, cache efficiency, and top sessions.",
		"mimeType":    "application/json",
	},
	{
		"uri":         "tracer://waterfall/current",
		"name":        "Active Session Optimization Waterfall",
		"description": "Active session 4-stage optimization waterfall, waste ledger, and context attribution.",
		"mimeType":    "application/json",
	},
	{
		"uri":         "tracer://audit/context-tax",
		"name":        "Turn-0 Context Tax Audit",
		"description": "Static Turn-0 context tax audit across rules, plugins, skills, and MCP schemas.",
		"mimeType":    "application/json",
	},
}

var toolDefinitions = []map[string]any{
	{
		"name":        "get_session_pulse",
		"description": "Returns a concise, low-token local JSON telemetry digest for the active Antigravity conversation (200K cliff fill, prefix cache hit rate, USD spend & cache savings, context attribution, waste ledger, recursive subagent rollup, skills/MCP usage, and recommendations). Defaults to compact output without raw per-turn arrays.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"conversationId": map[string]any{
					"type":        "string",
					"description": "Optional conversation UUID. Defaults to the current workspace or most recently active session.",
				},
				"demo": map[string]any{
					"type":        "boolean",
					"description": "Set to true to inspect synthetic demo telemetry.",
				},
				"includeRawTurns": map[string]any{
					"type":        "boolean",
					"description": "Set to true only when turn-by-turn arrays and full tool waterfalls are explicitly needed.",
				},
			},
		},
	},
	{
		"name":        "compare_sessions",
		"description": "Performs a fair, scale-free efficiency comparison between Session A (defaults to the active session) and either its automatic complexity Cohort Median or a specific Session B.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"sessionA": map[string]any{
					"type":        "string",
					"description": "Optional Session A conversation UUID. Defaults to the current workspace or latest root session.",
				},
				"baseline": map[string]any{
					"type":        "string",
					"description": "Comparison baseline: 'cohort' (default automatic complexity bucket median) or a specific Session B conversation UUID.",
				},
				"demo": map[string]any{
					"type":        "boolean",
					"description": "Set to true to compare synthetic demo sessions across Pro and Flash tiers.",
				},
			},
		},
	},
	{
		"name":        "get_account_finops",
		"description": "Returns local multi-session history aggregation (Today, Last 7 Days, Last 30 Days, All Indexed Sessions), daily spend trend, workspace and model-tier breakdowns, session leaderboard, cache savings, and governance recommendations.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"window": map[string]any{
					"type":        "string",
					"enum":        []string{"7d", "30d", "all"},
					"description": "History time window filter ('7d', '30d', or 'all'; default 'all').",
				},
				"demo": map[string]any{
					"type":        "boolean",
					"description": "Set to true to inspect synthetic demo history data.",
				},
				"limit": map[string]any{
					"type":        "number",
					"description": "Optional max session rows to include in allSessions (0 = all indexed root sessions).",
				},
			},
		},
	},
	{
		"name":        "export_finops_report",
		"description": "Generates a local-only sanitized report in Markdown ('markdown'), CSV ('csv'), or JSON ('json') format with secrets/emails/home paths redacted and zero raw prompts, optionally saving it to a local file path.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"format": map[string]any{
					"type":        "string",
					"enum":        []string{"markdown", "csv", "json"},
					"description": "Export format (default: markdown).",
				},
				"scope": map[string]any{
					"type":        "string",
					"enum":        []string{"account", "session"},
					"description": "Scope of export (default: account).",
				},
				"conversationId": map[string]any{
					"type":        "string",
					"description": "Optional conversation ID when scope is 'session'.",
				},
				"outputPath": map[string]any{
					"type":        "string",
					"description": "Optional local file path to save the exported report.",
				},
			},
		},
	},
	{
		"name":        "open_tracer_dashboard",
		"description": "Ensures the local Antigravity Tracer dashboard web server is running on 127.0.0.1 (reusing the active daemon or spawning it cleanly on 127.0.0.1:18970) and returns its live HUD & dashboard URLs.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"openBrowser": map[string]any{
					"type":        "boolean",
					"description": "Set to true to also launch the system web browser automatically.",
				},
				"hud": map[string]any{
					"type":        "boolean",
					"description": "When openBrowser is true, open the compact /hud view instead of the full view.",
				},
			},
		},
	},
	{
		"name":        "audit_context_tax",
		"description": "Audits static Turn-0 context tax across workspace and global rules (AGENTS.md, .agents/rules), enabled plugins, active skills, and MCP tool schemas, reporting 200K cliff headroom consumed and prioritized remediations.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"cwd": map[string]any{
					"type":        "string",
					"description": "Optional workspace directory path to audit. Defaults to the current working directory.",
				},
			},
		},
	},
	{
		"name":        "get_branch_finops",
		"description": "Returns Git branch-level spend attribution (session count, subagent rollup, commits ahead of base, $/commit, cache efficiency, avoidable waste, and ready-to-paste PR Markdown summary).",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"branch": map[string]any{
					"type":        "string",
					"description": "Optional Git branch name filter. Defaults to the active repository branch.",
				},
				"cwd": map[string]any{
					"type":        "string",
					"description": "Optional repository or workspace directory path.",
				},
				"global": map[string]any{
					"type":        "boolean",
					"description": "Set to true to aggregate branch attribution across all indexed workspaces.",
				},
				"demo": map[string]any{
					"type":        "boolean",
					"description": "Set to true to inspect synthetic demo branch attribution.",
				},
			},
		},
	},
}

func sendJSON(w io.Writer, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = w.Write(append(raw, '\n'))
}

func sendResponse(w io.Writer, id json.RawMessage, result any) {
	sendJSON(w, map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	})
}

func sendError(w io.Writer, id json.RawMessage, code int, message string) {
	sendJSON(w, map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}

func strArg(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	if v, ok := args[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func boolArg(args map[string]any, key string) bool {
	if args == nil {
		return false
	}
	v, _ := args[key].(bool)
	return v
}

func intArg(args map[string]any, key string, def int) int {
	if args == nil {
		return def
	}
	if f, ok := args[key].(float64); ok && f > 0 {
		return int(f)
	}
	return def
}

func RunStdioServer(r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		hasID := len(req.ID) > 0 && string(req.ID) != "null"

		switch req.Method {
		case "initialize":
			if hasID {
				sendResponse(w, req.ID, map[string]any{
					"protocolVersion": "2024-11-05",
					"capabilities": map[string]any{
						"tools":     map[string]any{},
						"resources": map[string]any{},
					},
					"serverInfo": map[string]any{
						"name":    meta.ServiceName,
						"version": meta.ReadDiskVersion(),
					},
				})
			}
		case "notifications/initialized":
		case "ping":
			if hasID {
				sendResponse(w, req.ID, map[string]any{})
			}
		case "resources/list":
			if hasID {
				sendResponse(w, req.ID, map[string]any{"resources": resourceDefinitions})
			}
		case "resources/read":
			var rParams resourceReadParams
			_ = json.Unmarshal(req.Params, &rParams)
			uri := strings.TrimSpace(rParams.URI)
			dataDir := meta.ResolveDataDir(false)
			cwd, _ := os.Getwd()

			var (
				rawJSON []byte
				known   = true
			)
			switch uri {
			case "tracer://session/hud":
				pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
					DataDir:              dataDir,
					PreferCwd:            cwd,
					IncludeLiveProcesses: false,
					AllowDemoFallback:    false,
				})
				hud := insights.BuildEngineerHudModel(&pulse, "")
				if pulse.Hud != nil {
					hud = *pulse.Hud
				}
				rawJSON, _ = json.MarshalIndent(map[string]any{
					"version":         hud.Version,
					"mode":            pulse.Mode,
					"conversationId":  pulse.ConversationID,
					"title":           pulse.Title,
					"gitBranch":       pulse.GitBranch,
					"headSha":         pulse.HeadSHA,
					"activeModel":     pulse.ActiveModel,
					"serverTimeMs":    pulse.ServerTimeMs,
					"freshness":       pulse.Freshness,
					"hud":             hud,
					"summary":         pulse.Summary,
					"subagentSummary": pulse.SubagentSummary,
				}, "", "  ")

			case "tracer://overall/7d":
				finops := analyzer.GetAccountFinops(analyzer.AccountOptions{
					DataDir:           dataDir,
					Window:            "7d",
					AllowDemoFallback: false,
				})
				rawJSON, _ = json.MarshalIndent(map[string]any{
					"version":              meta.ReadDiskVersion(),
					"mode":                 finops.Mode,
					"generatedAt":          finops.GeneratedAt,
					"serverTimeMs":         finops.ServerTimeMs,
					"scopeWindow":          finops.ScopeWindow,
					"activeWindow":         finops.ActiveWindow,
					"rootSessionCount":     finops.RootSessionCount,
					"subagentSessionCount": finops.SubagentSessionCount,
					"dailyBurnAvg7dUsd":    finops.DailyBurnAvg7dUSD,
					"warmCacheHitPct":      finops.WarmCacheHitPct,
					"windows":              finops.Windows,
					"dailyTrend":           finops.DailyTrend,
					"topSessions":          finops.TopSessions,
					"governance":           finops.Governance,
				}, "", "  ")

			case "tracer://waterfall/current":
				pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
					DataDir:              dataDir,
					PreferCwd:            cwd,
					IncludeLiveProcesses: false,
					AllowDemoFallback:    false,
				})
				rawJSON, _ = json.MarshalIndent(map[string]any{
					"version":            meta.ReadDiskVersion(),
					"mode":               pulse.Mode,
					"conversationId":     pulse.ConversationID,
					"title":              pulse.Title,
					"gitBranch":          pulse.GitBranch,
					"activeModel":        pulse.ActiveModel,
					"summary":            pulse.Summary,
					"governance":         pulse.Governance,
					"wasteLedger":        pulse.WasteLedger,
					"contextAttribution": pulse.ContextAttribution,
					"cacheInsights":      pulse.CacheInsights,
					"skillInsights":      pulse.SkillInsights,
					"toolInsights":       pulse.ToolInsights,
				}, "", "  ")

			case "tracer://audit/context-tax":
				audit := doctor.AuditContextTax(doctor.AuditOptions{
					Cwd:     cwd,
					DataDir: dataDir,
				})
				rawJSON, _ = json.MarshalIndent(audit, "", "  ")

			default:
				known = false
			}

			if hasID {
				if !known {
					sendError(w, req.ID, -32602, "Unknown resource URI: "+uri)
				} else {
					sendResponse(w, req.ID, map[string]any{
						"contents": []map[string]any{
							{
								"uri":      uri,
								"mimeType": "application/json",
								"text":     string(rawJSON),
							},
						},
					})
				}
			}
		case "tools/list":
			if hasID {
				sendResponse(w, req.ID, map[string]any{"tools": toolDefinitions})
			}
		case "tools/call":
			var params toolCallParams
			_ = json.Unmarshal(req.Params, &params)
			dataDir := meta.ResolveDataDir(false)
			cwd, _ := os.Getwd()

			handleTool := func() (string, bool) {
				switch params.Name {
				case "get_session_pulse":
					demo := boolArg(params.Arguments, "demo")
					pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
						ConversationID:       strArg(params.Arguments, "conversationId"),
						Demo:                 demo,
						DataDir:              dataDir,
						PreferCwd:            cwd,
						IncludeLiveProcesses: false,
						AllowDemoFallback:    demo,
					})
					digest := insights.BuildCompactPulseDigest(&pulse, pulse.Hud, boolArg(params.Arguments, "includeRawTurns"))
					b, _ := json.MarshalIndent(digest, "", "  ")
					return string(b), false

				case "compare_sessions":
					cmp := compare.CompareSessions(compare.Options{
						SessionAID: strArg(params.Arguments, "sessionA"),
						Baseline:   strArg(params.Arguments, "baseline"),
						Demo:       boolArg(params.Arguments, "demo"),
						DataDir:    dataDir,
						PreferCwd:  cwd,
					})
					b, _ := json.MarshalIndent(cmp, "", "  ")
					return string(b), false

				case "get_account_finops":
					demo := boolArg(params.Arguments, "demo")
					finops := analyzer.GetAccountFinops(analyzer.AccountOptions{
						Demo:              demo,
						DataDir:           dataDir,
						Window:            strArg(params.Arguments, "window"),
						Limit:             intArg(params.Arguments, "limit", 0),
						AllowDemoFallback: demo,
					})
					compact := map[string]any{
						"version":              meta.ReadDiskVersion(),
						"mode":                 finops.Mode,
						"generatedAt":          finops.GeneratedAt,
						"serverTimeMs":         finops.ServerTimeMs,
						"scopeWindow":          finops.ScopeWindow,
						"activeWindow":         finops.ActiveWindow,
						"rootSessionCount":     finops.RootSessionCount,
						"subagentSessionCount": finops.SubagentSessionCount,
						"dailyBurnAvg7dUsd":    finops.DailyBurnAvg7dUSD,
						"warmCacheHitPct":      finops.WarmCacheHitPct,
						"windows":              finops.Windows,
						"dailyTrend":           finops.DailyTrend,
						"workspaces":           finops.Workspaces,
						"modelTiers":           finops.ModelTiers,
						"topSessions":          finops.TopSessions,
						"allSessions":          finops.AllSessions,
						"cacheInsights":        finops.CacheInsights,
						"wasteLedger":          finops.WasteLedger,
						"governance":           finops.Governance,
						"topSkills":            finops.SkillInsights.Skills,
						"slashWorkflows":       finops.SkillInsights.SlashWorkflows,
						"topTools":             finops.ToolBreakdown,
					}
					b, _ := json.MarshalIndent(compact, "", "  ")
					return string(b), false

				case "export_finops_report":
					format := strings.ToLower(strArg(params.Arguments, "format"))
					if format == "" {
						format = "markdown"
					}
					scope := strings.ToLower(strArg(params.Arguments, "scope"))
					if scope == "" {
						scope = "account"
					}
					bOpts := exporter.BatchOptions{
						Scope:          scope,
						ConversationID: strArg(params.Arguments, "conversationId"),
						DataDir:        dataDir,
					}
					var content string
					switch format {
					case "csv":
						content = exporter.ExportCSV(bOpts)
					case "json":
						content = exporter.ExportJSON(bOpts)
					default:
						content = exporter.ExportMarkdown(bOpts)
					}
					if outPath := strArg(params.Arguments, "outputPath"); outPath != "" {
						resolved, err := filepath.Abs(outPath)
						if err != nil {
							return err.Error(), true
						}
						if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
							return err.Error(), true
						}
						if err := os.WriteFile(resolved, []byte(content), 0o600); err != nil {
							return err.Error(), true
						}
						preview := content
						if len(preview) > 1200 {
							preview = preview[:1200]
						}
						b, _ := json.MarshalIndent(map[string]any{
							"savedTo": resolved,
							"format":  format,
							"bytes":   len(content),
							"preview": preview,
						}, "", "  ")
						return string(b), false
					}
					return content, false

				case "open_tracer_dashboard":
					started, err := lifecycle.EnsureDashboardRunning(lifecycle.EnsureOptions{DataDir: dataDir})
					if err != nil {
						return err.Error(), true
					}
					hudURL := started.URL + "/hud"
					wantHud := boolArg(params.Arguments, "hud")
					targetURL := started.URL
					if wantHud {
						targetURL = hudURL
					}
					if boolArg(params.Arguments, "openBrowser") {
						lifecycle.OpenBrowserURL(targetURL)
					}
					b, _ := json.MarshalIndent(map[string]any{
						"url":     started.URL,
						"hudUrl":  hudURL,
						"port":    started.Port,
						"reused":  started.Reused,
						"version": started.Version,
						"message": fmt.Sprintf("Antigravity Tracer live at %s (compact HUD: %s).", started.URL, hudURL),
					}, "", "  ")
					return string(b), false

				case "audit_context_tax":
					targetCwd := strArg(params.Arguments, "cwd")
					if targetCwd == "" {
						targetCwd = cwd
					}
					audit := doctor.AuditContextTax(doctor.AuditOptions{
						Cwd:     targetCwd,
						DataDir: dataDir,
					})
					b, _ := json.MarshalIndent(audit, "", "  ")
					return string(b), false

				case "get_branch_finops":
					targetCwd := strArg(params.Arguments, "cwd")
					if targetCwd == "" {
						targetCwd = cwd
					}
					report := analyzer.GetBranchFinops(analyzer.BranchOptions{
						Branch:           strArg(params.Arguments, "branch"),
						Cwd:              targetCwd,
						DataDir:          dataDir,
						Global:           boolArg(params.Arguments, "global"),
						Demo:             boolArg(params.Arguments, "demo"),
						IncludeGitRevCnt: true,
					})
					b, _ := json.MarshalIndent(report, "", "  ")
					return string(b), false

				default:
					return fmt.Sprintf("Unknown tool: %s", params.Name), true
				}
			}

			text, isErr := handleTool()
			if hasID {
				res := map[string]any{
					"content": []map[string]any{
						{"type": "text", "text": text},
					},
				}
				if isErr {
					res["isError"] = true
				}
				sendResponse(w, req.ID, res)
			}

		default:
			if hasID {
				sendError(w, req.ID, -32601, fmt.Sprintf("Method not found: %s", req.Method))
			}
		}
	}
	return scanner.Err()
}
