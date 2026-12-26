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
	secretURLCredsRE = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/@\s]+)@`)
	secretBearerRE   = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{4,}`)
	secretQueryRE    = regexp.MustCompile(`(?i)([?&](?:api_key|apikey|token|access_token|secret|password|passwd|auth)=)([^&\s]+)`)
)

// RedactSecrets scrubs URL credentials, Bearer/Basic tokens, and sensitive
// query parameters from error messages and stderr output.
func RedactSecrets(s string) string {
	s = secretURLCredsRE.ReplaceAllString(s, "${1}[redacted]@")
	s = secretBearerRE.ReplaceAllString(s, "$1 [redacted]")
	s = secretQueryRE.ReplaceAllString(s, "${1}[redacted]")
	return s
}

var _ = errors.New
