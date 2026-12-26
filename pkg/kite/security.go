package kite

import (
	"fmt"
	"os"
	"path/filepath"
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
	secretJSONRE        = regexp.MustCompile(`(?i)("(?:api[_-]?key|apikey|token|access_token|refresh_token|client_secret|secret|password|passwd|pwd|authorization|cookie|auth)"\s*:\s*)"[^"]*"`)
	secretJWTRE         = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
	secretPrefixRE      = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{10,}|ghp_[A-Za-z0-9]{10,}|gho_[A-Za-z0-9]{10,}|github_pat_[A-Za-z0-9_]{10,}|AKIA[0-9A-Z]{16}|xox[baprs]-[A-Za-z0-9-]{8,}|glpat-[A-Za-z0-9_-]{10,}|(?:sk|rk)_live_[A-Za-z0-9]{10,})\b`)
)

// RedactSecrets scrubs URL credentials, Bearer/Basic tokens, known API key
// prefixes, JWTs, sensitive query/form parameters, and JSON secret fields from
// error messages and telemetry.
func RedactSecrets(s string) string {
	s = secretURLUserPassRE.ReplaceAllString(s, "${1}[redacted]:[redacted]@")
	s = secretURLCredsRE.ReplaceAllString(s, "${1}[redacted]@")
	s = secretBearerRE.ReplaceAllString(s, "$1 [redacted]")
	s = secretQueryRE.ReplaceAllString(s, "${1}${2}=[redacted]")
	s = secretJSONRE.ReplaceAllString(s, `${1}"[redacted]"`)
	s = secretJWTRE.ReplaceAllString(s, "[redacted-jwt]")
	s = secretPrefixRE.ReplaceAllString(s, "[redacted]")
	return s
}

func writeFileAtomic0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kite-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		// Windows may refuse replacing an existing file with os.Rename.
		if removeErr := os.Remove(path); removeErr == nil {
			if err2 := os.Rename(tmpName, path); err2 == nil {
				_ = os.Chmod(path, 0o600)
				return nil
			}
		}
		cleanup()
		return err
	}
	_ = os.Chmod(path, 0o600)
	return nil
}
