// SPDX-License-Identifier: Apache-2.0

package exporter

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	pemBlockRe     = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	bearerTokenRe  = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._\-+/=]{12,}`)
	googleKeyRe    = regexp.MustCompile(`\b(AIza[0-9A-Za-z\-_]{30,}|ya29\.[0-9A-Za-z\-_]{24,})`)
	vendorTokenRe  = regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9\-_]{16,}|xox[baprs]-[A-Za-z0-9\-]{16,}|AKIA[0-9A-Z]{16})`)
	envSecretKvRe  = regexp.MustCompile(`(?im)\b([A-Z0-9_]*(?:SECRET|PASSWORD|PASSWD|TOKEN|API_KEY|PRIVATE_KEY)[A-Z0-9_]*)\s*([:=])\s*([^\s"']+|"[^"]*"|'[^']*')`)
	emailRe        = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	unixHomeRe     = regexp.MustCompile(`(?:/home/[A-Za-z0-9._\-]+|/Users/[A-Za-z0-9._\-]+)`)
	winHomeRe      = regexp.MustCompile(`(?i)[A-Z]:\\Users\\[A-Za-z0-9._\-]+`)
	skillPathMatch = regexp.MustCompile(`(?i)[/\\]skills[/\\]([a-z0-9._\-]+)[/\\]skill\.md$`)
)

// RedactSensitiveText scrubs credentials, OAuth/API tokens, private keys, secret assignments,
// email addresses, and local home directory paths before writing any local export.
func RedactSensitiveText(input string) string {
	if input == "" {
		return ""
	}
	out := pemBlockRe.ReplaceAllString(input, "[REDACTED_PRIVATE_KEY]")
	out = bearerTokenRe.ReplaceAllString(out, "Bearer [REDACTED_TOKEN]")
	out = googleKeyRe.ReplaceAllString(out, "[REDACTED_CREDENTIAL]")
	out = vendorTokenRe.ReplaceAllString(out, "[REDACTED_API_TOKEN]")
	out = envSecretKvRe.ReplaceAllString(out, "$1$2[REDACTED_SECRET]")
	out = emailRe.ReplaceAllString(out, "[REDACTED_EMAIL]")
	if home, err := os.UserHomeDir(); err == nil && home != "" && home != "/" {
		out = strings.ReplaceAll(out, home, "~")
	}
	out = unixHomeRe.ReplaceAllString(out, "~")
	out = winHomeRe.ReplaceAllString(out, "~")
	return out
}

// RedactPath replaces local user home directories with ~ and scrubs embedded secrets.
func RedactPath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	return RedactSensitiveText(trimmed)
}

// ExtractSkillSlugFromTarget extracts a clean skill name when a tool target points to a SKILL.md file,
// never returning raw workstation directory paths.
func ExtractSkillSlugFromTarget(target string) string {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return ""
	}
	if m := skillPathMatch.FindStringSubmatch(trimmed); len(m) == 2 {
		return m[1]
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/skill.md") || strings.HasSuffix(lower, `\skill.md`) {
		dir := filepath.Base(filepath.Dir(trimmed))
		if dir != "." && dir != "/" && dir != "" {
			return dir
		}
	}
	return ""
}
