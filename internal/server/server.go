// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/analyzer"
	"github.com/unrealandychan/antigravity-tracer/internal/compare"
	"github.com/unrealandychan/antigravity-tracer/internal/doctor"
	"github.com/unrealandychan/antigravity-tracer/internal/exporter"
	"github.com/unrealandychan/antigravity-tracer/internal/guard"
	"github.com/unrealandychan/antigravity-tracer/internal/insights"
	"github.com/unrealandychan/antigravity-tracer/internal/lifecycle"
	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
	"github.com/unrealandychan/antigravity-tracer/internal/pricing"
	"github.com/unrealandychan/antigravity-tracer/ui"
)

const fallbackPreloadShim = `// Antigravity Sidecar & standalone browser preload bridge.
(function () {
  function detectColorMode(themeType, bgRaw) {
    const tt = String(themeType || '').toLowerCase();
    if (tt.includes('light')) return 'light';
    if (tt.includes('dark') || tt.includes('hc-black')) return 'dark';
    const bg = String(bgRaw || '').trim();
    const hex = bg.match(/^#([0-9a-f]{3}|[0-9a-f]{6})$/i);
    if (hex) {
      let h = hex[1];
      if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
      const r = parseInt(h.slice(0, 2), 16);
      const g = parseInt(h.slice(2, 4), 16);
      const b = parseInt(h.slice(4, 6), 16);
      return (0.299 * r + 0.587 * g + 0.114 * b) > 150 ? 'light' : 'dark';
    }
    const rgb = bg.match(/rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/i);
    if (rgb) {
      const lum = 0.299 * Number(rgb[1]) + 0.587 * Number(rgb[2]) + 0.114 * Number(rgb[3]);
      return lum > 150 ? 'light' : 'dark';
    }
    return '';
  }

  function applyThemeAttr(mode) {
    if (!mode || !document.documentElement) return;
    if (typeof document.documentElement.setAttribute === 'function') {
      document.documentElement.setAttribute('data-theme', mode);
    }
  }

  const params = new URLSearchParams(window.location.search);
  const forcedTheme = params.get('theme');
  if (forcedTheme === 'light' || forcedTheme === 'dark') {
    applyThemeAttr(forcedTheme);
  } else {
    let stored = '';
    try { stored = window.localStorage.getItem('tracer-theme') || ''; } catch {}
    if (stored === 'light' || stored === 'dark') {
      applyThemeAttr(stored);
    } else if (typeof window.matchMedia === 'function') {
      applyThemeAttr(window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark');
    }
  }

  window.addEventListener('message', (event) => {
    if (event.data && event.data.type === 'theme-change') {
      const payload = event.data.payload || {};
      const vars = payload.cssVariables || {};
      const rootStyle = document.documentElement && document.documentElement.style;
      if (rootStyle && typeof rootStyle.setProperty === 'function') {
        Object.keys(vars).forEach((k) => {
          rootStyle.setProperty(k, vars[k]);
        });
      }
      if (forcedTheme !== 'light' && forcedTheme !== 'dark') {
        const detected = detectColorMode(payload.themeType || vars['--theme-type'], vars['--background']);
        if (detected) applyThemeAttr(detected);
      }
    }
  });

  if (window.sidecar) return;
  const token = params.get('token') || '';
  const conversationId = params.get('conversationId') || '';
  const inHostFrame = Boolean(token) || window.parent !== window;
  if (!inHostFrame) return;

  const nativeFetch = window.fetch.bind(window);
  let currentWorkspaceUris = [];
  let hasInitialWorkspace = false;
  const workspaceListeners = new Set();
  let resolveInitialWorkspace;
  const initialWorkspacePromise = new Promise((resolve) => {
    resolveInitialWorkspace = resolve;
  });

  window.addEventListener('message', (event) => {
    if (event.data && event.data.type === 'workspace-change') {
      const payload = event.data.payload || {};
      const nextUris = Array.isArray(payload.workspaceUris) ? payload.workspaceUris.slice() : [];
      currentWorkspaceUris = nextUris;
      hasInitialWorkspace = true;
      if (resolveInitialWorkspace) resolveInitialWorkspace();
      workspaceListeners.forEach((fn) => {
        try {
          fn(currentWorkspaceUris.slice());
        } catch {
          // Ignore listener error.
        }
      });
    }
  });

  function sidecarFetch(url, options) {
    const opts = options ? Object.assign({}, options) : {};
    const headers = new Headers(opts.headers || {});
    if (token) {
      headers.set('X-Sidecar-Token', token);
    }
    opts.headers = headers;
    return nativeFetch(url, opts);
  }

  window.sidecar = {
    conversationId: conversationId || null,
    fetch: sidecarFetch,
    async getWorkspaceUris() {
      await initialWorkspacePromise;
      return currentWorkspaceUris.slice();
    },
    onWorkspaceChange(listener) {
      if (typeof listener !== 'function') return function () {};
      workspaceListeners.add(listener);
      if (hasInitialWorkspace) {
        queueMicrotask(() => listener(currentWorkspaceUris.slice()));
      }
      return function () {
        workspaceListeners.delete(listener);
      };
    },
    ui: {
      toggleAuxPane(request) {
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({ type: 'toggle-aux-pane', payload: request }, '*');
        }
      },
      toggleConversation(convId) {
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({ type: 'toggle-conversation', payload: { conversationId: convId } }, '*');
        }
      },
    },
  };
})();
`

func normalizeWorkspaceQuery(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return ""
	}
	if strings.HasPrefix(val, "file://") {
		if u, err := url.Parse(val); err == nil && u.Path != "" {
			return u.Path
		}
	}
	return val
}

func resolveSessionAndWorkspace(query url.Values, explicitID string, isSidecar bool) (string, string) {
	convID := strings.TrimSpace(explicitID)
	if convID == "" {
		convID = strings.TrimSpace(query.Get("conversationId"))
	}
	autoFollow := isTruthyQuery(query, "autoFollow")
	if convID == "" && !autoFollow {
		convID = strings.TrimSpace(os.Getenv("ANTIGRAVITY_CONVERSATION_ID"))
	}
	if convID == "" && !autoFollow {
		convID = strings.TrimSpace(os.Getenv("ANTIGRAVITY_SIDECAR_CONVERSATION_ID"))
	}
	if convID != "" {
		return convID, ""
	}
	if ws := normalizeWorkspaceQuery(query.Get("workspace")); ws != "" {
		return "", ws
	}
	if autoFollow || isSidecar {
		// Auto-follow resolves strictly to the most recently updated local session across all brain dirs.
		return "", ""
	}
	cwd, _ := os.Getwd()
	return "", cwd
}

type Options struct {
	Host string
	Port int
}

type Instance struct {
	Server  *http.Server
	Host    string
	Port    int
	URL     string
	HUDURL  string
	Mode    string
	DataDir string
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	setSecurityHeaders(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_, _ = w.Write(raw)
}

func readJSONBody(r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = 256 * 1024
	}
	limited := io.LimitReader(r.Body, maxBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return err
	}
	if int64(len(raw)) > maxBytes {
		return fmt.Errorf("request body too large")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func constantTimeEquals(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func isAllowedLocalEndpoint(headerVal string, boundPort int) bool {
	if headerVal == "" {
		return false
	}
	expectedPort := strconv.Itoa(boundPort)
	return headerVal == "127.0.0.1:"+expectedPort ||
		headerVal == "localhost:"+expectedPort ||
		headerVal == "[::1]:"+expectedPort
}

func isAllowedLocalOrigin(originHeader string, boundPort int) bool {
	if originHeader == "" {
		return true
	}
	u, err := url.Parse(originHeader)
	if err != nil || u.Scheme != "http" {
		return false
	}
	return isAllowedLocalEndpoint(u.Host, boundPort)
}

func isTruthyQuery(q url.Values, key string) bool {
	v := strings.ToLower(strings.TrimSpace(q.Get(key)))
	return v == "1" || v == "true"
}

type overallCacheEntry struct {
	fingerprint string
	rawJSON     []byte
}

func statStamp(p string) string {
	st, err := os.Stat(p)
	if err != nil {
		return "0:0"
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
}

// collectLiveTranscriptFingerprint stats all transcript files under every discovered brain dir
// plus pricing.json, events.jsonl, and budgets.json so neither nested transcript appends nor
// subagent updates nor config saves can ever serve stale data.
func collectLiveTranscriptFingerprint(dataDir string) (string, string) {
	var dataB strings.Builder
	var convB strings.Builder

	dataB.WriteString(statStamp(filepath.Join(dataDir, "pricing.json")))
	dataB.WriteByte('|')
	dataB.WriteString(statStamp(filepath.Join(dataDir, "events.jsonl")))
	dataB.WriteByte('|')
	dataB.WriteString(statStamp(filepath.Join(dataDir, "budgets.json")))

	type fileEntry struct {
		id    string
		stamp string
	}
	var entries []fileEntry

	for _, bd := range analyzer.DiscoverBrainDirs() {
		dataB.WriteByte('|')
		dataB.WriteString(statStamp(bd))
		dirEntries, err := os.ReadDir(bd)
		if err != nil {
			continue
		}
		for _, ent := range dirEntries {
			if !ent.IsDir() {
				continue
			}
			convDir := filepath.Join(bd, ent.Name())
			fullP := filepath.Join(convDir, ".system_generated", "logs", "transcript_full.jsonl")
			st, err := os.Stat(fullP)
			if err != nil || st.IsDir() {
				compactP := filepath.Join(convDir, ".system_generated", "logs", "transcript.jsonl")
				st, err = os.Stat(compactP)
				if err != nil || st.IsDir() {
					continue
				}
			}
			stamp := fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
			entries = append(entries, fileEntry{id: ent.Name(), stamp: stamp})
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].id < entries[j].id
	})
	for _, e := range entries {
		dataB.WriteByte('|')
		dataB.WriteString(e.id)
		dataB.WriteByte('=')
		dataB.WriteString(e.stamp)

		convB.WriteString(e.id)
		convB.WriteByte('=')
		convB.WriteString(e.stamp)
		convB.WriteByte(';')
	}
	return dataB.String(), convB.String()
}

func computeOverallFingerprint(dataDir, window string, demo bool, limit int) string {
	var b strings.Builder
	b.WriteString(window)
	if demo {
		b.WriteString("|demo|")
	} else {
		b.WriteString("|live|")
	}
	b.WriteString(strconv.Itoa(limit))
	b.WriteByte('|')
	b.WriteString(time.Now().Format("2006-01-02"))
	b.WriteByte('|')
	if !demo {
		liveFP, _ := collectLiveTranscriptFingerprint(dataDir)
		b.WriteString(liveFP)
	} else {
		b.WriteString(statStamp(filepath.Join(dataDir, "pricing.json")))
	}
	return b.String()
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || h == "127.0.0.1" || h == "localhost" || h == "::1" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func NewHandler(dataDir string, isSidecar bool, sidecarToken string, boundPortFn func() int) http.Handler {
	startedVersion := meta.ReadDiskVersion()
	var overallMu sync.RWMutex
	overallCache := make(map[string]overallCacheEntry)

	getOverallBytes := func(window string, demo bool, limit int) ([]byte, error) {
		normWin := analyzer.NormalizeOverallWindow(window)
		cacheKey := fmt.Sprintf("%s|%v|%d", normWin, demo, limit)
		fp := computeOverallFingerprint(dataDir, normWin, demo, limit)

		overallMu.RLock()
		cached, hasCached := overallCache[cacheKey]
		overallMu.RUnlock()

		if hasCached && fp == cached.fingerprint {
			return cached.rawJSON, nil
		}

		finops := analyzer.GetAccountFinops(analyzer.AccountOptions{
			Demo:              demo,
			DataDir:           dataDir,
			Window:            normWin,
			Limit:             limit,
			AllowDemoFallback: demo,
		})
		finops.ServerTimeMs = time.Now().UTC().UnixMilli()
		raw, err := json.Marshal(finops)
		if err != nil {
			return nil, err
		}

		overallMu.Lock()
		overallCache[cacheKey] = overallCacheEntry{
			fingerprint: fp,
			rawJSON:     raw,
		}
		overallMu.Unlock()
		return raw, nil
	}

	buildPulseResponse := func(query url.Values) (any, models.SessionPulse) {
		wantCompact := isTruthyQuery(query, "compact")
		includeTurns := isTruthyQuery(query, "turns")
		includeProcs := isTruthyQuery(query, "processes") && !wantCompact
		convID, preferCwd := resolveSessionAndWorkspace(query, "", isSidecar)
		demo := isTruthyQuery(query, "demo")

		pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
			ConversationID:       convID,
			Demo:                 demo,
			DataDir:              dataDir,
			PreferCwd:            preferCwd,
			IncludeLiveProcesses: includeProcs,
			AllowDemoFallback:    demo,
		})
		hud := insights.BuildEngineerHudModel(&pulse, startedVersion)
		pulse.Hud = &hud

		if wantCompact {
			digest := insights.BuildCompactPulseDigest(&pulse, &hud, includeTurns)
			digest["compact"] = true
			digest["generatedAt"] = pulse.GeneratedAt
			digest["serverTimeMs"] = pulse.ServerTimeMs
			digest["transcriptMtimeMs"] = pulse.TranscriptMtimeMs
			digest["freshness"] = pulse.Freshness
			digest["fallbackReason"] = pulse.FallbackReason
			digest["parentConversationId"] = pulse.ParentConversationID
			digest["conversations"] = pulse.Conversations
			digest["parentSummary"] = pulse.ParentSummary
			digest["subagentSummary"] = pulse.SubagentSummary
			digest["governance"] = pulse.Governance
			digest["turnCount"] = len(pulse.Turns)
			return digest, pulse
		}
		return pulse, pulse
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		boundPort := boundPortFn()
		pathname := r.URL.Path
		query := r.URL.Query()

		if !isSidecar && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Cross-site requests are forbidden."})
			return
		}

		if isSidecar && sidecarToken != "" && strings.HasPrefix(pathname, "/api/") && pathname != "/api/health" {
			provided := r.Header.Get("X-Sidecar-Token")
			if provided == "" {
				provided = query.Get("token")
			}
			if !constantTimeEquals(provided, sidecarToken) {
				writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Invalid sidecar UI token."})
				return
			}
		}

		if r.Method == http.MethodPost && !isSidecar {
			hostHdr := r.Header.Get("Host")
			if hostHdr == "" {
				hostHdr = r.Host
			}
			if !isAllowedLocalEndpoint(hostHdr, boundPort) || !isAllowedLocalOrigin(r.Header.Get("Origin"), boundPort) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "Forbidden origin or host header."})
				return
			}
			ct := strings.ToLower(r.Header.Get("Content-Type"))
			if pathname != "/api/pricing/reset" && !strings.Contains(ct, "application/json") {
				writeJSON(w, http.StatusUnsupportedMediaType, map[string]any{"error": "Content-Type must be application/json."})
				return
			}
		}

		switch pathname {
		case "/", "/index.html",
			"/history", "/history/",
			"/diagnostics", "/diagnostics/",
			"/hud", "/hud/":
			setSecurityHeaders(w)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(ui.IndexHTML)
			return

		case "/preload.js":
			setSecurityHeaders(w)
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(fallbackPreloadShim))
			return

		case "/styles.css":
			setSecurityHeaders(w)
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(ui.StylesCSS)
			return

		case "/app.js":
			setSecurityHeaders(w)
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(ui.AppJS)
			return

		case "/logo.svg":
			setSecurityHeaders(w)
			w.Header().Set("Content-Type", "image/svg+xml")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(ui.LogoSVG)
			return

		case "/fonts/source-sans-3.woff2":
			setSecurityHeaders(w)
			w.Header().Set("Content-Type", "font/woff2")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(ui.FontSourceSans3WOFF2)
			return

		case "/api/health":
			diskVersion := meta.ReadDiskVersion()
			mode := "standalone"
			if isSidecar {
				mode = "sidecar_http"
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"status":         "ok",
				"service":        meta.ServiceName,
				"version":        startedVersion,
				"diskVersion":    diskVersion,
				"reloadRequired": diskVersion != startedVersion,
				"mode":           mode,
				"pid":            os.Getpid(),
				"serverTimeMs":   time.Now().UTC().UnixMilli(),
			})
			return

		case "/api/conversations":
			convs := analyzer.ListConversations(analyzer.ListOptions{Limit: 40, DataDir: dataDir})
			writeJSON(w, http.StatusOK, map[string]any{
				"conversations": convs,
				"serverTimeMs":  time.Now().UTC().UnixMilli(),
			})
			return

		case "/api/pulse":
			out, _ := buildPulseResponse(query)
			writeJSON(w, http.StatusOK, out)
			return

		case "/api/compare":
			sessionA, preferCwd := resolveSessionAndWorkspace(query, query.Get("sessionA"), isSidecar)
			baseline := strings.TrimSpace(query.Get("baseline"))
			demo := isTruthyQuery(query, "demo")
			cmp := compare.CompareSessions(compare.Options{
				SessionAID: sessionA,
				Baseline:   baseline,
				Demo:       demo,
				DataDir:    dataDir,
				PreferCwd:  preferCwd,
			})
			writeJSON(w, http.StatusOK, cmp)
			return

		case "/api/overall", "/api/finops":
			limit := 0
			if l, err := strconv.Atoi(query.Get("limit")); err == nil && l > 0 {
				limit = l
			}
			raw, err := getOverallBytes(query.Get("window"), isTruthyQuery(query, "demo"), limit)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			setSecurityHeaders(w)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(raw)
			return

		case "/api/pricing":
			if r.Method == http.MethodGet {
				writeJSON(w, http.StatusOK, pricing.LoadConfig(dataDir))
				return
			}
			if r.Method == http.MethodPost {
				var body pricing.SavePayload
				if err := readJSONBody(r, &body, 256*1024); err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
					return
				}
				saved, err := pricing.SaveConfig(dataDir, body)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
					return
				}
				overallMu.Lock()
				clear(overallCache)
				overallMu.Unlock()
				writeJSON(w, http.StatusOK, saved)
				return
			}

		case "/api/open":
			if r.Method == http.MethodPost {
				var body struct {
					Path string `json:"path"`
				}
				_ = readJSONBody(r, &body, 8*1024)
				safePath := strings.TrimSpace(body.Path)
				if safePath == "" || !strings.HasPrefix(safePath, "/") || strings.HasPrefix(safePath, "//") {
					safePath = "/"
				}
				started, err := lifecycle.EnsureDashboardRunning(lifecycle.EnsureOptions{DataDir: dataDir})
				if err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
					return
				}
				targetURL := started.URL + safePath
				lifecycle.OpenBrowserURL(targetURL)
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":     true,
					"url":    targetURL,
					"port":   started.Port,
					"reused": started.Reused,
				})
				return
			}

		case "/api/pricing/reset":
			if r.Method == http.MethodPost {
				saved, err := pricing.SaveConfig(dataDir, pricing.SavePayload{Reset: true})
				if err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
					return
				}
				overallMu.Lock()
				clear(overallCache)
				overallMu.Unlock()
				writeJSON(w, http.StatusOK, saved)
				return
			}

		case "/api/audit":
			if r.Method == http.MethodGet {
				if isTruthyQuery(query, "demo") {
					writeJSON(w, http.StatusOK, doctor.BuildDemoContextTaxAudit())
					return
				}
				targetCwd := normalizeWorkspaceQuery(query.Get("cwd"))
				if targetCwd == "" {
					targetCwd = normalizeWorkspaceQuery(query.Get("workspace"))
				}
				if targetCwd == "" && !isSidecar {
					targetCwd, _ = os.Getwd()
				}
				audit := doctor.AuditContextTax(doctor.AuditOptions{
					Cwd:     targetCwd,
					DataDir: dataDir,
				})
				writeJSON(w, http.StatusOK, audit)
				return
			}

		case "/api/pr":
			if r.Method == http.MethodGet {
				targetCwd := normalizeWorkspaceQuery(query.Get("cwd"))
				if targetCwd == "" {
					targetCwd = normalizeWorkspaceQuery(query.Get("workspace"))
				}
				if targetCwd == "" && !isSidecar {
					targetCwd, _ = os.Getwd()
				}
				report := analyzer.GetBranchFinops(analyzer.BranchOptions{
					Branch:           strings.TrimSpace(query.Get("branch")),
					Cwd:              targetCwd,
					DataDir:          dataDir,
					Global:           isTruthyQuery(query, "global"),
					Demo:             isTruthyQuery(query, "demo"),
					IncludeGitRevCnt: true,
				})
				writeJSON(w, http.StatusOK, report)
				return
			}

		case "/api/budget":
			convID := strings.TrimSpace(query.Get("conversationId"))
			if r.Method == http.MethodGet {
				var activeWM *models.SessionWatermark
				if wm, ok := guard.ReadActiveOrWatermark(dataDir, convID); ok {
					activeWM = &wm
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"config":        guard.LoadBudgetConfig(dataDir),
					"activeSession": activeWM,
				})
				return
			}
			if r.Method == http.MethodPost {
				var body guard.SaveBudgetPayload
				if err := readJSONBody(r, &body, 256*1024); err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
					return
				}
				saved, err := guard.SaveBudgetConfig(dataDir, body)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
					return
				}
				var activeWM *models.SessionWatermark
				if wm, ok := guard.ReadActiveOrWatermark(dataDir, convID); ok {
					activeWM = &wm
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"config":        saved,
					"activeSession": activeWM,
				})
				return
			}

		case "/api/widget":
			if r.Method == http.MethodGet {
				convID, preferCwd := resolveSessionAndWorkspace(query, "", isSidecar)
				if cw := normalizeWorkspaceQuery(query.Get("cwd")); cw != "" && convID == "" {
					preferCwd = cw
				}
				if isTruthyQuery(query, "global") && convID == "" {
					preferCwd = ""
				}
				demo := isTruthyQuery(query, "demo")
				pulse := analyzer.GetSessionPulse(analyzer.PulseOptions{
					ConversationID:       convID,
					Demo:                 demo,
					DataDir:              dataDir,
					PreferCwd:            preferCwd,
					IncludeLiveProcesses: false,
					AllowDemoFallback:    demo,
				})
				hud := insights.BuildEngineerHudModel(&pulse, startedVersion)
				pulse.Hud = &hud
				pCfg := pricing.LoadConfig(dataDir)
				wm := insights.BuildWidgetModel(&pulse, &pCfg)
				if isTruthyQuery(query, "json") {
					writeJSON(w, http.StatusOK, wm)
					return
				}
				htmlDoc := insights.RenderWidgetHTML(wm)
				setSecurityHeaders(w)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(htmlDoc))
				return
			}

		case "/api/export":
			if r.Method == http.MethodGet {
				format := strings.ToLower(strings.TrimSpace(query.Get("format")))
				if format == "" {
					format = "markdown"
				}
				scope := strings.ToLower(strings.TrimSpace(query.Get("scope")))
				if scope == "" {
					if strings.TrimSpace(query.Get("conversationId")) != "" {
						scope = "session"
					} else {
						scope = "account"
					}
				}
				bOpts := exporter.BatchOptions{
					Scope:          scope,
					ConversationID: query.Get("conversationId"),
					Demo:           isTruthyQuery(query, "demo"),
					DataDir:        dataDir,
					Window:         query.Get("window"),
				}
				dateStamp := time.Now().UTC().Format("2006-01-02")
				setSecurityHeaders(w)
				switch format {
				case "csv":
					csvOut := exporter.ExportCSV(bOpts)
					w.Header().Set("Content-Type", "text/csv; charset=utf-8")
					w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="antigravity-tracer-%s-%s.csv"`, scope, dateStamp))
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(csvOut))
					return
				case "json":
					jsonOut := exporter.ExportJSON(bOpts)
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="antigravity-tracer-%s-%s.json"`, scope, dateStamp))
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(jsonOut))
					return
				default:
					md := exporter.ExportMarkdown(bOpts)
					w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
					w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="antigravity-tracer-%s-%s.md"`, scope, dateStamp))
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(md))
					return
				}
			}

		case "/api/stream":
			flusher, ok := w.(http.Flusher)
			if !ok {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Streaming unsupported"})
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache, no-transform")
			w.Header().Set("Connection", "keep-alive")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.WriteHeader(http.StatusOK)

			demo := isTruthyQuery(query, "demo")
			streamScope := strings.ToLower(strings.TrimSpace(query.Get("scope")))
			streamWindow := query.Get("window")

			writeEvent := func(eventName string, raw []byte) error {
				if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventName, raw); err != nil {
					return err
				}
				flusher.Flush()
				return nil
			}

			var (
				lastDataFP        string
				lastConvFP        string
				lastMtimeMs       int64
				lastMode          = "live"
				lastSentAt        time.Time
			)

			pushData := func() error {
				if streamScope == "overall" || streamScope == "account" {
					raw, err := getOverallBytes(streamWindow, demo, 0)
					if err != nil {
						return err
					}
					lastSentAt = time.Now()
					if demo {
						lastMode = "demo"
					}
					return writeEvent("overall", raw)
				}
				out, pulse := buildPulseResponse(query)
				raw, err := json.Marshal(out)
				if err != nil {
					return err
				}
				lastMtimeMs = pulse.TranscriptMtimeMs
				lastMode = pulse.Mode
				lastSentAt = time.Now()
				return writeEvent("pulse", raw)
			}

			pushConversations := func() error {
				convs := analyzer.ListConversations(analyzer.ListOptions{Limit: 40, DataDir: dataDir})
				raw, err := json.Marshal(map[string]any{
					"conversations": convs,
					"serverTimeMs":  time.Now().UTC().UnixMilli(),
				})
				if err != nil {
					return err
				}
				return writeEvent("conversations", raw)
			}

			pushHeartbeat := func() error {
				nowMs := time.Now().UTC().UnixMilli()
				raw, err := json.Marshal(map[string]any{
					"serverTimeMs":      nowMs,
					"transcriptMtimeMs": lastMtimeMs,
					"freshness":         analyzer.ComputeFreshness(lastMode, lastMtimeMs, nowMs),
				})
				if err != nil {
					return err
				}
				lastSentAt = time.Now()
				return writeEvent("heartbeat", raw)
			}

			lastDataFP, lastConvFP = collectLiveTranscriptFingerprint(dataDir)
			if err := pushData(); err != nil {
				return
			}
			if !demo {
				if err := pushConversations(); err != nil {
					return
				}
			}

			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-r.Context().Done():
					return
				case <-ticker.C:
					curDataFP, curConvFP := collectLiveTranscriptFingerprint(dataDir)
					pushed := false
					if !demo && curConvFP != lastConvFP {
						lastConvFP = curConvFP
						if err := pushConversations(); err != nil {
							return
						}
						pushed = true
					}
					if curDataFP != lastDataFP {
						lastDataFP = curDataFP
						if err := pushData(); err != nil {
							return
						}
						pushed = true
					}
					if !pushed && time.Since(lastSentAt) >= 5*time.Second {
						if err := pushHeartbeat(); err != nil {
							return
						}
					}
				}
			}
		}

		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Not found"})
	})
}

func Start(opts Options) (*Instance, error) {
	sidecarPortRaw := strings.TrimSpace(os.Getenv("ANTIGRAVITY_SIDECAR_WEB_PORT"))
	sidecarToken := os.Getenv("ANTIGRAVITY_SIDECAR_UI_TOKEN")
	isSidecar := sidecarPortRaw != "" || sidecarToken != ""

	host := strings.TrimSpace(opts.Host)
	if host == "" {
		host = strings.TrimSpace(os.Getenv("TRACER_HOST"))
		if host == "" {
			host = "127.0.0.1"
		}
	}
	// Guarantee strict localhost-only binding (zero external network exposure).
	if !isLoopbackHost(host) {
		return nil, fmt.Errorf("refusing to bind non-loopback host %q: Antigravity Tracer is strictly local-only (127.0.0.1)", host)
	}

	preferredPort := opts.Port
	if sidecarPortRaw != "" {
		if p, err := strconv.Atoi(sidecarPortRaw); err == nil {
			preferredPort = p
		}
	} else if opts.Port == 0 && os.Getenv("TRACER_PORT") != "" {
		if p, err := strconv.Atoi(strings.TrimSpace(os.Getenv("TRACER_PORT"))); err == nil {
			preferredPort = p
		}
	} else if opts.Port == 0 && os.Getenv("PORT") != "" {
		if p, err := strconv.Atoi(strings.TrimSpace(os.Getenv("PORT"))); err == nil {
			preferredPort = p
		}
	} else if opts.Port == 0 {
		preferredPort = 18970
	}
	if sidecarPortRaw == "" && opts.Port < 0 {
		preferredPort = 0
	}

	dataDir := meta.ResolveDataDir(false)
	_, _ = meta.EnsureDataDir(dataDir)

	var boundPort int
	handler := NewHandler(dataDir, isSidecar, sidecarToken, func() int { return boundPort })

	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(preferredPort)))
	if err != nil {
		var errno syscall.Errno
		if !isSidecar && preferredPort != 0 && errors.As(err, &errno) && errno == syscall.EADDRINUSE {
			ln, err = net.Listen("tcp", net.JoinHostPort(host, "0"))
		}
		if err != nil {
			return nil, err
		}
	}

	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		boundPort = tcpAddr.Port
	}
	mode := "standalone"
	if isSidecar {
		mode = "sidecar_http"
	}
	srvURL := fmt.Sprintf("http://%s:%d", host, boundPort)
	hudURL := srvURL + "/hud"

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	if !isSidecar {
		stateBytes, _ := json.MarshalIndent(map[string]any{
			"service":   meta.ServiceName,
			"version":   meta.ReadDiskVersion(),
			"mode":      mode,
			"host":      host,
			"port":      boundPort,
			"url":       srvURL,
			"hudUrl":    hudURL,
			"pid":       os.Getpid(),
			"startedAt": time.Now().UTC().Format(time.RFC3339Nano),
		}, "", "  ")
		_ = meta.AtomicWriteFile(filepath.Join(dataDir, "server.json"), stateBytes, 0o600)
	}

	go func() {
		_ = srv.Serve(ln)
	}()

	return &Instance{
		Server:  srv,
		Host:    host,
		Port:    boundPort,
		URL:     srvURL,
		HUDURL:  hudURL,
		Mode:    mode,
		DataDir: dataDir,
	}, nil
}

func Run(opts Options) error {
	inst, err := Start(opts)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[antigravity-tracer] v%s (%s) listening on %s (HUD: %s)\n",
		meta.ReadDiskVersion(), inst.Mode, inst.URL, inst.HUDURL)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return inst.Server.Shutdown(ctx)
}
