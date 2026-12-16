// SPDX-License-Identifier: Apache-2.0

package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/meta"
)

var (
	psLineRe       = regexp.MustCompile(`^\s*(\d+)\s+(.*)$`)
	tracerProcArgs = regexp.MustCompile(`(antigravity-tracer|tracer-core|bin/tracer)`)
)

type ServerState struct {
	Service   string `json:"service"`
	Version   string `json:"version"`
	Mode      string `json:"mode"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	URL       string `json:"url"`
	HUDURL    string `json:"hudUrl"`
	PID       int    `json:"pid"`
	StartedAt string `json:"startedAt"`
}

type HealthProbeResult struct {
	Alive   bool
	Version string
	Mode    string
	PID     int
}

type StopResult struct {
	WasRunning  bool   `json:"wasRunning"`
	Stopped     bool   `json:"stopped"`
	PreviousPID int    `json:"previousPid"`
	Port        int    `json:"port"`
	Reason      string `json:"reason,omitempty"`
}

type EnsureOptions struct {
	DataDir       string
	PreferredPort int
	PluginRoot    string
}

type EnsureResult struct {
	URL     string `json:"url"`
	Port    int    `json:"port"`
	Reused  bool   `json:"reused"`
	Version string `json:"version"`
}

func DefaultStandalonePort() int {
	if raw := strings.TrimSpace(os.Getenv("TRACER_PORT")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 65535 {
			return n
		}
	}
	return 18970
}

func IsValidPulseHealthPayload(parsed map[string]any) bool {
	if parsed == nil {
		return false
	}
	status, _ := parsed["status"].(string)
	if status != "ok" {
		return false
	}
	svc, _ := parsed["service"].(string)
	if svc == meta.ServiceName {
		return true
	}
	ver, _ := parsed["version"].(string)
	mode, _ := parsed["mode"].(string)
	if ver == "0.2.0" && (mode == "standalone" || mode == "sidecar_http" || mode == "sidecar_sdk") {
		return true
	}
	return false
}

func ProbePulseHealth(port int, timeoutMs int) HealthProbeResult {
	if port <= 0 || port > 65535 {
		return HealthProbeResult{}
	}
	if timeoutMs <= 0 {
		timeoutMs = 700
	}
	client := &http.Client{Timeout: time.Duration(timeoutMs) * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
	if err != nil {
		return HealthProbeResult{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return HealthProbeResult{}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return HealthProbeResult{}
	}
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return HealthProbeResult{}
	}
	if !IsValidPulseHealthPayload(parsed) {
		return HealthProbeResult{}
	}
	ver, _ := parsed["version"].(string)
	mode, _ := parsed["mode"].(string)
	pid := 0
	if pFloat, ok := parsed["pid"].(float64); ok && pFloat > 0 {
		pid = int(pFloat)
	}
	return HealthProbeResult{
		Alive:   true,
		Version: ver,
		Mode:    mode,
		PID:     pid,
	}
}

func ReadServerState(dataDir string) (*ServerState, bool) {
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "server.json"))
	if err != nil {
		return nil, false
	}
	var st ServerState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, false
	}
	return &st, true
}

func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil
}

func IsVerifiedPulseProcess(pid int) bool {
	if pid <= 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "uid=,args=")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return false
	}
	m := psLineRe.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	procUID, err := strconv.Atoi(m[1])
	if err != nil || procUID != os.Getuid() {
		return false
	}
	return tracerProcArgs.MatchString(m[2])
}

func StopStandaloneDaemon(dataDir string, preferredPort int) StopResult {
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	if preferredPort <= 0 {
		preferredPort = DefaultStandalonePort()
	}

	serverInfo, hasState := ReadServerState(dataDir)
	port := preferredPort
	if hasState && serverInfo.Port > 0 {
		port = serverInfo.Port
	}
	health := ProbePulseHealth(port, 600)

	pid := 0
	if health.PID > 0 {
		pid = health.PID
	} else if hasState && serverInfo.PID > 0 {
		pid = serverInfo.PID
	}

	if !health.Alive && (pid <= 0 || !IsProcessAlive(pid)) {
		return StopResult{WasRunning: false, Stopped: false, Port: port}
	}

	if pid <= 0 || !IsVerifiedPulseProcess(pid) {
		return StopResult{
			WasRunning:  health.Alive,
			Stopped:     false,
			PreviousPID: pid,
			Port:        port,
			Reason:      "pid_unverified",
		}
	}

	_ = syscall.Kill(pid, syscall.SIGTERM)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !IsProcessAlive(pid) {
			break
		}
		time.Sleep(80 * time.Millisecond)
	}
	if IsProcessAlive(pid) && IsVerifiedPulseProcess(pid) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		time.Sleep(60 * time.Millisecond)
	}

	_ = os.Remove(filepath.Join(dataDir, "server.json"))
	return StopResult{
		WasRunning:  true,
		Stopped:     !IsProcessAlive(pid),
		PreviousPID: pid,
		Port:        port,
	}
}

func resolveDaemonCommand(pluginRoot string) (string, []string) {
	if pluginRoot == "" {
		pluginRoot = meta.ResolvePluginRoot()
	}
	coreBin := filepath.Join(pluginRoot, "bin", "tracer-core")
	if st, err := os.Stat(coreBin); err == nil && !st.IsDir() {
		return coreBin, []string{"serve"}
	}
	wrapperBin := filepath.Join(pluginRoot, "bin", "tracer")
	if st, err := os.Stat(wrapperBin); err == nil && !st.IsDir() {
		return wrapperBin, []string{"serve"}
	}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Base(exe)
		if strings.HasPrefix(base, "tracer") {
			return exe, []string{"serve"}
		}
	}
	return wrapperBin, []string{"serve"}
}

func EnsureDashboardRunning(opts EnsureOptions) (EnsureResult, error) {
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = meta.ResolveDataDir(false)
	}
	preferredPort := opts.PreferredPort
	if preferredPort <= 0 {
		preferredPort = DefaultStandalonePort()
	}
	pluginRoot := opts.PluginRoot
	if pluginRoot == "" {
		pluginRoot = meta.ResolvePluginRoot()
	}

	direct := ProbePulseHealth(preferredPort, 600)
	if direct.Alive {
		return EnsureResult{
			URL:     fmt.Sprintf("http://127.0.0.1:%d", preferredPort),
			Port:    preferredPort,
			Reused:  true,
			Version: direct.Version,
		}, nil
	}

	if existing, ok := ReadServerState(dataDir); ok && existing.Port > 0 && existing.Port != preferredPort {
		cachedProbe := ProbePulseHealth(existing.Port, 600)
		if cachedProbe.Alive {
			return EnsureResult{
				URL:     fmt.Sprintf("http://127.0.0.1:%d", existing.Port),
				Port:    existing.Port,
				Reused:  true,
				Version: cachedProbe.Version,
			}, nil
		}
	}

	_, _ = meta.EnsureDataDir(dataDir)
	binPath, args := resolveDaemonCommand(pluginRoot)
	cmd := exec.Command(binPath, args...)
	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ANTIGRAVITY_SIDECAR_WEB_PORT=") || strings.HasPrefix(kv, "ANTIGRAVITY_SIDECAR_UI_TOKEN=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"TRACER_DATA_DIR="+dataDir,
		"TRACER_PORT="+strconv.Itoa(preferredPort),
		"TRACER_PLUGIN_ROOT="+pluginRoot,
	)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err == nil {
		cmd.Stdin = devNull
		cmd.Stdout = devNull
		cmd.Stderr = devNull
	}
	if err := cmd.Start(); err != nil {
		if devNull != nil {
			_ = devNull.Close()
		}
		return EnsureResult{}, fmt.Errorf("failed to start Tracer server (%s): %w", binPath, err)
	}
	if devNull != nil {
		_ = devNull.Close()
	}
	_ = cmd.Process.Release()

	deadline := time.Now().Add(4500 * time.Millisecond)
	for time.Now().Before(deadline) {
		probe := ProbePulseHealth(preferredPort, 400)
		if probe.Alive {
			return EnsureResult{
				URL:     fmt.Sprintf("http://127.0.0.1:%d", preferredPort),
				Port:    preferredPort,
				Reused:  false,
				Version: probe.Version,
			}, nil
		}
		if latest, ok := ReadServerState(dataDir); ok && latest.Port > 0 && latest.Port != preferredPort {
			dynProbe := ProbePulseHealth(latest.Port, 400)
			if dynProbe.Alive {
				return EnsureResult{
					URL:     fmt.Sprintf("http://127.0.0.1:%d", latest.Port),
					Port:    latest.Port,
					Reused:  false,
					Version: dynProbe.Version,
				}, nil
			}
		}
		time.Sleep(120 * time.Millisecond)
	}

	return EnsureResult{}, fmt.Errorf("failed to bind Antigravity Tracer server on 127.0.0.1:%d within 4.5s", preferredPort)
}

func OpenBrowserURL(targetURL string) {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, targetURL)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0); err == nil {
		cmd.Stdin = devNull
		cmd.Stdout = devNull
		cmd.Stderr = devNull
		defer func() { _ = devNull.Close() }()
	}
	_ = cmd.Start()
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
}
