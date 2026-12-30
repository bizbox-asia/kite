package kite

import (
	"encoding/json"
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
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		s = secretURLUserPassRE.ReplaceAllString(s, "${1}[redacted]:[redacted]@")
		s = secretURLCredsRE.ReplaceAllString(s, "${1}[redacted]@")
	}
	if strings.IndexByte(s, ' ') >= 0 && (strings.IndexByte(s, 'b') >= 0 || strings.IndexByte(s, 'B') >= 0) {
		s = secretBearerRE.ReplaceAllString(s, "$1 [redacted]")
	}
	if strings.IndexByte(s, '=') >= 0 {
		s = secretQueryRE.ReplaceAllString(s, "${1}${2}=[redacted]")
	}
	if strings.IndexByte(s, '"') >= 0 && strings.IndexByte(s, ':') >= 0 {
		s = secretJSONRE.ReplaceAllString(s, `${1}"[redacted]"`)
	}
	if strings.Contains(s, "eyJ") {
		s = secretJWTRE.ReplaceAllString(s, "[redacted-jwt]")
	}
	if strings.IndexByte(s, '-') >= 0 || strings.IndexByte(s, '_') >= 0 || strings.Contains(s, "AKIA") {
		s = secretPrefixRE.ReplaceAllString(s, "[redacted]")
	}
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

// buildWebSocketGuardScript derives an init-script guard for WebSocket hosts
// from the URL policy callback by probing representative private/loopback
// hosts. Callbacks that reject a category cause that category to be blocked in
// page JavaScript before a handshake can leave the browser.
func buildWebSocketGuardScript(fn func(string) error) string {
	if fn == nil {
		return ""
	}
	probes := map[string][]string{
		"localhost":   {"http://localhost/", "http://localhost/ws"},
		"loopback4":   {"http://127.0.0.1/", "http://127.0.0.1/ws"},
		"loopback6":   {"http://[::1]/", "http://[::1]/ws"},
		"private10":   {"http://10.0.0.1/"},
		"private192":  {"http://192.168.0.1/"},
		"private172":  {"http://172.16.0.1/"},
		"linklocal":   {"http://169.254.169.254/"},
		"dotlocal":    {"http://kite-probe.local/"},
		"dotinternal": {"http://kite-probe.internal/"},
	}
	cfg := map[string]bool{}
	any := false
	for name, urls := range probes {
		for _, raw := range urls {
			if err := fn(raw); err != nil {
				cfg[name] = true
				any = true
				break
			}
		}
	}
	if !any {
		return ""
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return ""
	}
	const tmpl = `(() => {
  if (window.__kite_ws_guard_installed) return;
  try {
    Object.defineProperty(window, '__kite_ws_guard_installed', { value: true, configurable: false });
    const cfg = %s;
    const NativeWS = window.WebSocket;
    if (typeof NativeWS !== 'function') return;
    const isBlocked = (rawURL) => {
      let u;
      try { u = new URL(String(rawURL), location.href); } catch (e) { return false; }
      if (u.protocol !== 'ws:' && u.protocol !== 'wss:') return false;
      let host = (u.hostname || '').toLowerCase();
      if (host.startsWith('[') && host.endsWith(']')) host = host.slice(1, -1);
      if (cfg.localhost && (host === 'localhost' || host.endsWith('.localhost'))) return true;
      if (cfg.loopback4 && (/^127\./.test(host) || /^0\./.test(host))) return true;
      if (cfg.loopback6 && host === '::1') return true;
      if (cfg.private10 && /^10\./.test(host)) return true;
      if (cfg.private192 && /^192\.168\./.test(host)) return true;
      if (cfg.private172) {
        const m = /^172\.(\d+)\./.exec(host);
        if (m) { const n = +m[1]; if (n >= 16 && n <= 31) return true; }
      }
      if (cfg.linklocal && (/^169\.254\./.test(host) || /^fe80:/i.test(host))) return true;
      if (cfg.dotlocal && (host === 'local' || host.endsWith('.local'))) return true;
      if (cfg.dotinternal && (host === 'internal' || host.endsWith('.internal'))) return true;
      return false;
    };
    const GuardedWebSocket = function(url, protocols) {
      if (isBlocked(url)) {
        throw new DOMException('WebSocket blocked by URL policy', 'SecurityError');
      }
      if (arguments.length > 1) return new NativeWS(url, protocols);
      return new NativeWS(url);
    };
    GuardedWebSocket.prototype = NativeWS.prototype;
    for (const key of ['CONNECTING', 'OPEN', 'CLOSING', 'CLOSED']) {
      if (key in NativeWS) GuardedWebSocket[key] = NativeWS[key];
    }
    window.WebSocket = GuardedWebSocket;
  } catch (e) {}
})();`
	return fmt.Sprintf(tmpl, string(b))
}

func (b *Browser) webSocketGuardScript() string {
	b.routeMu.RLock()
	defer b.routeMu.RUnlock()
	return b.wsGuardSource
}
