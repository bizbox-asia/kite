package kite

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/bizbox-asia/kite/internal/launcher"
)

func scrubChildEnv(environ []string) []string {
	out := launcher.ScrubEnv(environ)
	for _, kv := range environ {
		idx := strings.IndexByte(kv, '=')
		if idx <= 0 {
			continue
		}
		upper := strings.ToUpper(kv[:idx])
		if upper == "NODE_PATH" || upper == "KITE_LIGHTHOUSE" || upper == "KITE_FFMPEG" || upper == "KITE_FFMPEG_ENCODER" {
			out = append(out, kv)
		}
	}
	return out
}

func validateFFmpegEncoder(enc string) error {
	if enc == "" || strings.HasPrefix(enc, "-") {
		return fmt.Errorf("invalid ffmpeg encoder %q", enc)
	}
	for _, r := range enc {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return fmt.Errorf("invalid ffmpeg encoder %q", enc)
		}
	}
	return nil
}

var (
	secretURLUserPassRE = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/@\s:]+):([^/@\s]+)@`)
	secretURLCredsRE    = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/@\s:]+)@`)
	secretBearerRE      = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{4,}`)
	secretQueryRE       = regexp.MustCompile(`(?i)([?&;\s"']|\b)(api[_-]?key|apikey|token|access_token|secret|password|passwd|pwd|authorization|cookie|auth)=([^&\s"'<>]+)`)
	secretJSONRE        = regexp.MustCompile(`(?i)("(?:api[_-]?key|apikey|token|access_token|secret|password|passwd|pwd|authorization|cookie|auth)"\s*:\s*)"[^"]*"`)
	secretPrefixRE      = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{10,}|ghp_[A-Za-z0-9]{10,}|gho_[A-Za-z0-9]{10,}|github_pat_[A-Za-z0-9_]{10,}|AKIA[0-9A-Z]{16})\b`)
)

// RedactSecrets scrubs URL credentials, Bearer/Basic tokens, known API key
// prefixes, sensitive query/form parameters, and JSON secret fields from error
// messages and telemetry.
func RedactSecrets(s string) string {
	s = secretURLUserPassRE.ReplaceAllString(s, "${1}[redacted]:[redacted]@")
	s = secretURLCredsRE.ReplaceAllString(s, "${1}[redacted]@")
	s = secretBearerRE.ReplaceAllString(s, "$1 [redacted]")
	s = secretQueryRE.ReplaceAllString(s, "${1}${2}=[redacted]")
	s = secretJSONRE.ReplaceAllString(s, `${1}"[redacted]"`)
	s = secretPrefixRE.ReplaceAllString(s, "[redacted]")
	return s
}

var _ = errors.New
