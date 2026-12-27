package kite

import (
	"encoding/json"
	"fmt"
)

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
