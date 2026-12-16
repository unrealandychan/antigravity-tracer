// SPDX-License-Identifier: Apache-2.0

package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/unrealandychan/antigravity-tracer/internal/meta"
	"github.com/unrealandychan/antigravity-tracer/internal/models"
)

const (
	DefaultDigestCron    = "0 9 * * 1"
	DigestSidecarID      = "tracer-weekly-digest"
	DigestDisplayName    = "Antigravity Tracer Weekly Digest"
	DigestDescription    = "Scheduled 7-day local portfolio spend, Git branch attribution, and Turn-0 context-tax digest."
	automationsDashboard = "sidecar://dashboard"
)

var (
	ianaZoneRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+.-]*(?:/[A-Za-z0-9_+.-]+)*$`)
	cronTokenRe = regexp.MustCompile(`^[A-Za-z0-9*,/-]+$`)
)

type ScheduleOptions struct {
	ConfigDir  string
	PluginRoot string
	Cron       string
}

type digestAgentPermissions struct {
	AccessGrants []string `json:"access_grants"`
}

type digestSidecarManifest struct {
	Builtin          string                 `json:"builtin"`
	Args             []string               `json:"args"`
	RestartPolicy    string                 `json:"restart_policy"`
	DisplayName      string                 `json:"display_name"`
	Description      string                 `json:"description"`
	AgentPermissions digestAgentPermissions `json:"agent_permissions"`
}

func isValidIANAZone(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 96 || strings.Contains(s, "..") {
		return false
	}
	return ianaZoneRe.MatchString(s)
}

func extractZoneFromPath(p string) string {
	norm := filepath.ToSlash(strings.TrimSpace(p))
	const marker = "/zoneinfo/"
	idx := strings.Index(norm, marker)
	if idx < 0 {
		return ""
	}
	sub := norm[idx+len(marker):]
	for _, prefix := range []string{"posix/", "right/"} {
		sub = strings.TrimPrefix(sub, prefix)
	}
	if isValidIANAZone(sub) {
		return sub
	}
	return ""
}

func DetectLocalTimezone() string {
	if envTZ := strings.TrimPrefix(strings.TrimSpace(os.Getenv("TZ")), ":"); isValidIANAZone(envTZ) {
		return envTZ
	}
	if raw, err := os.ReadFile("/etc/timezone"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			cand := strings.TrimSpace(line)
			if cand == "" || strings.HasPrefix(cand, "#") {
				continue
			}
			if isValidIANAZone(cand) {
				return cand
			}
			break
		}
	}
	if link, err := os.Readlink("/etc/localtime"); err == nil {
		if z := extractZoneFromPath(link); z != "" {
			return z
		}
	}
	if resolved, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if z := extractZoneFromPath(resolved); z != "" {
			return z
		}
	}
	return "UTC"
}

func validateCronField(field string, minVal, maxVal int) error {
	if field == "" || !cronTokenRe.MatchString(field) {
		return fmt.Errorf("invalid cron token %q", field)
	}
	if strings.HasPrefix(field, ",") || strings.HasSuffix(field, ",") ||
		strings.HasPrefix(field, "-") || strings.HasSuffix(field, "-") ||
		strings.HasPrefix(field, "/") || strings.HasSuffix(field, "/") {
		return fmt.Errorf("malformed cron field %q", field)
	}
	if n, err := strconv.Atoi(field); err == nil {
		if n < minVal || n > maxVal {
			return fmt.Errorf("cron field %d out of range [%d..%d]", n, minVal, maxVal)
		}
	}
	return nil
}

func NormalizeDigestCron(raw string) (string, error) {
	if strings.ContainsAny(raw, "\r\n\x00") {
		return "", errors.New("cron expression must not contain newlines or control characters")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		trimmed = DefaultDigestCron
	}

	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return "", errors.New("empty cron expression")
	}

	var zone string
	var cronFields []string
	if strings.HasPrefix(fields[0], "CRON_TZ=") {
		zone = strings.TrimPrefix(fields[0], "CRON_TZ=")
		if !isValidIANAZone(zone) {
			return "", fmt.Errorf("invalid IANA timezone in %q", fields[0])
		}
		cronFields = fields[1:]
	} else {
		zone = DetectLocalTimezone()
		cronFields = fields
	}

	if len(cronFields) != 5 {
		return "", fmt.Errorf("expected 5 cron fields (minute hour day-of-month month day-of-week), got %d", len(cronFields))
	}

	bounds := [5][2]int{
		{0, 59},
		{0, 23},
		{1, 31},
		{1, 12},
		{0, 7},
	}
	for i, cf := range cronFields {
		if err := validateCronField(cf, bounds[i][0], bounds[i][1]); err != nil {
			return "", err
		}
	}

	return "CRON_TZ=" + zone + " " + strings.Join(cronFields, " "), nil
}

func resolveScheduleConfigDir(explicit string) (string, error) {
	cfgDir := strings.TrimSpace(explicit)
	if cfgDir == "" {
		cfgDir = strings.TrimSpace(os.Getenv("ANTIGRAVITY_CONFIG_DIR"))
	}
	if cfgDir == "" {
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			return "", errors.New("unable to resolve ~/.gemini/config directory")
		}
		cfgDir = filepath.Join(home, ".gemini", "config")
	}
	abs, err := filepath.Abs(cfgDir)
	if err != nil {
		return filepath.Clean(cfgDir), nil
	}
	return filepath.Clean(abs), nil
}

func resolveDigestSidecarPath(opts ScheduleOptions) (string, error) {
	cfgDir, err := resolveScheduleConfigDir(opts.ConfigDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "sidecars", DigestSidecarID, "sidecar.json"), nil
}

func parseCronTimezone(spec string) string {
	fields := strings.Fields(strings.TrimSpace(spec))
	if len(fields) > 0 && strings.HasPrefix(fields[0], "CRON_TZ=") {
		return strings.TrimPrefix(fields[0], "CRON_TZ=")
	}
	return ""
}

func buildWeeklyDigestPrompt(tracerBin string) string {
	return fmt.Sprintf(
		"Run the weekly Antigravity Tracer digest: inspect 7-day local spend via get_account_finops(window=\"7d\") (or `%s overall -w 7d --full`), active Git branch attribution via get_branch_finops (or `%s pr`), and Turn-0 customization overhead via audit_context_tax (or `%s audit`). Summarize total spend, warm prefix-cache efficiency, branch $/commit, Turn-0 context tax, and top non-overlapping actions while keeping Pro reserved for architecture, security review, and multi-file code edits.",
		tracerBin,
		tracerBin,
		tracerBin,
	)
}

func InstallDigestSchedule(opts ScheduleOptions) (models.DigestScheduleStatus, error) {
	normCron, err := NormalizeDigestCron(opts.Cron)
	if err != nil {
		return models.DigestScheduleStatus{}, err
	}
	sidecarPath, err := resolveDigestSidecarPath(opts)
	if err != nil {
		return models.DigestScheduleStatus{}, err
	}

	pluginRoot := strings.TrimSpace(opts.PluginRoot)
	if pluginRoot == "" {
		pluginRoot = meta.ResolvePluginRoot()
	}
	if absRoot, aerr := filepath.Abs(pluginRoot); aerr == nil {
		pluginRoot = filepath.Clean(absRoot)
	}
	tracerBin := filepath.Join(pluginRoot, "bin", "tracer")

	manifest := digestSidecarManifest{
		Builtin: "schedule",
		Args: []string{
			normCron,
			"agentapi",
			"new-conversation",
			"--",
			buildWeeklyDigestPrompt(tracerBin),
		},
		RestartPolicy: "always",
		DisplayName:   DigestDisplayName,
		Description:   DigestDescription,
		AgentPermissions: digestAgentPermissions{
			AccessGrants: []string{
				"mcp(antigravity-tracer_tracer/get_account_finops)",
				"mcp(antigravity-tracer_tracer/compare_sessions)",
				"mcp(antigravity-tracer_tracer/audit_context_tax)",
				"mcp(antigravity-tracer_tracer/get_branch_finops)",
				fmt.Sprintf("command(%s overall)", tracerBin),
				fmt.Sprintf("command(%s audit)", tracerBin),
				fmt.Sprintf("command(%s pr)", tracerBin),
			},
		},
	}

	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return models.DigestScheduleStatus{}, err
	}
	// Only write sidecars/tracer-weekly-digest/sidecar.json. Antigravity UI owns user_config.json exclusively.
	if err := meta.AtomicWriteFile(sidecarPath, append(encoded, '\n'), 0o600); err != nil {
		return models.DigestScheduleStatus{}, err
	}
	return GetDigestScheduleStatus(opts), nil
}

func GetDigestScheduleStatus(opts ScheduleOptions) models.DigestScheduleStatus {
	sidecarPath, err := resolveDigestSidecarPath(opts)
	if err != nil {
		return models.DigestScheduleStatus{
			Installed:      false,
			DisplayName:    DigestDisplayName,
			ActivationHint: fmt.Sprintf("Run 'tracer schedule install' and enable %q in %s.", DigestDisplayName, automationsDashboard),
		}
	}

	st, serr := os.Stat(sidecarPath)
	if serr != nil || st.IsDir() {
		return models.DigestScheduleStatus{
			Installed:      false,
			SidecarPath:    sidecarPath,
			DisplayName:    DigestDisplayName,
			ActivationHint: fmt.Sprintf("Run 'tracer schedule install' and enable %q in %s.", DigestDisplayName, automationsDashboard),
		}
	}

	raw, rerr := os.ReadFile(sidecarPath)
	if rerr != nil {
		return models.DigestScheduleStatus{
			Installed:      false,
			SidecarPath:    sidecarPath,
			DisplayName:    DigestDisplayName,
			ActivationHint: fmt.Sprintf("Run 'tracer schedule install' and enable %q in %s.", DigestDisplayName, automationsDashboard),
		}
	}

	var parsed digestSidecarManifest
	_ = json.Unmarshal(raw, &parsed)

	var cronSpec string
	if len(parsed.Args) > 0 {
		cronSpec = strings.TrimSpace(parsed.Args[0])
	}
	tz := parseCronTimezone(cronSpec)
	displayName := strings.TrimSpace(parsed.DisplayName)
	if displayName == "" {
		displayName = DigestDisplayName
	}
	upd := st.ModTime().UTC().Format(time.RFC3339Nano)

	return models.DigestScheduleStatus{
		Installed:      true,
		SidecarPath:    sidecarPath,
		CronSpec:       cronSpec,
		Timezone:       tz,
		DisplayName:    displayName,
		ActivationHint: fmt.Sprintf("Enable %q in the Antigravity Automations dashboard (%s).", displayName, automationsDashboard),
		UpdatedAt:      &upd,
	}
}

func RemoveDigestSchedule(opts ScheduleOptions) (models.DigestScheduleStatus, error) {
	sidecarPath, err := resolveDigestSidecarPath(opts)
	if err != nil {
		return models.DigestScheduleStatus{}, err
	}
	if rerr := os.Remove(sidecarPath); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		return models.DigestScheduleStatus{}, rerr
	}
	_ = os.Remove(filepath.Dir(sidecarPath))
	return GetDigestScheduleStatus(opts), nil
}

func FormatScheduleCLI(st models.DigestScheduleStatus, useColor bool) string {
	ansi := func(code, s string) string {
		if !useColor {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	cBold := func(s string) string { return ansi("1", s) }
	cDim := func(s string) string { return ansi("2", s) }
	cEmerald := func(s string) string { return ansi("32", s) }
	cCyan := func(s string) string { return ansi("36", s) }

	badge := cDim("NOT INSTALLED")
	if st.Installed {
		badge = cEmerald("INSTALLED")
	}

	dispName := st.DisplayName
	if dispName == "" {
		dispName = DigestDisplayName
	}

	lines := []string{
		fmt.Sprintf("%s  [%s]", cBold("Antigravity Tracer — Weekly Scheduled FinOps Digest"), badge),
		strings.Repeat("─", 76),
		fmt.Sprintf("Automation Name : %s", cBold(dispName)),
		fmt.Sprintf("Sidecar File    : %s", st.SidecarPath),
	}
	if st.Installed {
		lines = append(lines,
			fmt.Sprintf("Cron Schedule   : %s", cCyan(st.CronSpec)),
			fmt.Sprintf("Dashboard       : %s", cCyan(automationsDashboard)),
			strings.Repeat("─", 76),
			fmt.Sprintf("Next step: Open %s and enable %s.", cCyan(automationsDashboard), cBold(dispName)),
		)
	} else {
		lines = append(lines,
			fmt.Sprintf("Dashboard       : %s", cCyan(automationsDashboard)),
			strings.Repeat("─", 76),
			cDim(fmt.Sprintf("Run 'pulse schedule install --cron %q' to generate sidecar.json, then enable %q in %s.", DefaultDigestCron, dispName, automationsDashboard)),
		)
	}
	return strings.Join(lines, "\n")
}
