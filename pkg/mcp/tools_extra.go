package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// callExtraTool dispatches the tools beyond the core navigate/snapshot set.
// handled is false when name is not one of them.
func (s *Server) callExtraTool(ctx context.Context, name string, args map[string]any) (ToolResult, bool, *rpcError) {
	if res, handled, rpcErr := s.callExtraObserve(ctx, name, args); handled {
		return res, true, rpcErr
	}
	if res, handled, rpcErr := s.callExtraInteract(ctx, name, args); handled {
		return res, true, rpcErr
	}
	if res, handled, rpcErr := s.callExtraState(ctx, name, args); handled {
		return res, true, rpcErr
	}
	return s.callExtraMedia(ctx, name, args)
}

func (s *Server) ensureBrowser(ctx context.Context) (*kite.Browser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.browser != nil {
		if s.browser.Alive() {
			return s.browser, nil
		}
		_ = s.browser.Close()
		s.browser = nil
		s.page = nil
		s.pages = map[string]*kite.Page{}
	}
	var b *kite.Browser
	var err error
	if s.opts.CDPEndpoint != "" {
		if err := validateCDPEndpoint(s.opts.CDPEndpoint); err != nil {
			return nil, err
		}
		b, err = kite.Connect(ctx, s.opts.CDPEndpoint)
		if err == nil {
			if len(s.opts.UploadRoots) > 0 {
				b.SetUploadRoots(s.opts.UploadRoots...)
			}
			if s.opts.NavigateSettle != nil {
				b.SetNavigateSettle(*s.opts.NavigateSettle)
			}
		}
	} else {
		sess := s.ensureSessionLocked()
		baseOpts := s.opts.BrowserOptions
		if len(sess.opts) > 0 {
			baseOpts = sess.opts
		}
		launchOpts := append([]kite.Option{}, baseOpts...)
		if len(s.opts.UploadRoots) > 0 {
			launchOpts = append(launchOpts, kite.WithUploadRoots(s.opts.UploadRoots...))
		}
		if s.opts.NavigateSettle != nil {
			launchOpts = append(launchOpts, kite.WithNavigateSettle(*s.opts.NavigateSettle))
		}
		b, err = kite.Launch(ctx, launchOpts...)
	}
	if err != nil {
		return nil, err
	}
	s.configureAutoBypass(b)
	s.browser = b
	s.syncActiveSessionLocked()
	if s.opts.DownloadDir != "" {
		dir, err := s.pathPolicy().EnsureDir(s.opts.DownloadDir)
		if err == nil {
			_ = b.SetDownloadDir(ctx, dir)
		}
	}
	return b, nil
}

// configureAutoBypass applies the MCP server's opt-in auto-bypass settings and
// audit log hook to a browser, for both launched and attached browsers.
func (s *Server) configureAutoBypass(b *kite.Browser) {
	if b == nil {
		return
	}
	if s.opts.AutoBypass || len(s.opts.BypassStrategies) > 0 ||
		s.opts.BypassTimeout > 0 || s.opts.BypassMaxAttempts > 0 {
		b.ConfigureAutoBypass(kite.AutoBypassConfig{
			Enabled:     s.opts.AutoBypass,
			Strategies:  s.opts.BypassStrategies,
			Timeout:     s.opts.BypassTimeout,
			MaxAttempts: s.opts.BypassMaxAttempts,
		})
	}
	b.SetBypassAudit(s.auditBypass)
}

func (s *Server) auditBypass(ev kite.BypassAuditEvent) {
	url := kite.RedactCredentials(ev.URL)
	errText := kite.RedactCredentials(ev.Error)
	s.logStderr("challenge_bypass: provider=%s kind=%s strategy=%s status=%s attempt=%d latency_ms=%d url=%q error=%q",
		ev.Provider, ev.Kind, ev.Strategy, ev.Status, ev.Attempt, ev.LatencyMs, url, errText)
}

func pageInfo(ctx context.Context, p *kite.Page) (url, title string, err error) {
	v, err := p.Eval(ctx, "({ url: location.href, title: document.title })")
	if err != nil {
		return "", "", err
	}
	var info struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if err := v.Unmarshal(&info); err != nil {
		return "", "", err
	}
	return info.URL, info.Title, nil
}

func jsonText(v any) ToolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return toolError(err)
	}
	return toolText(string(b))
}

func stringOr(args map[string]any, key, def string) string {
	if v, ok := args[key].(string); ok && v != "" {
		return v
	}
	return def
}

func numberArg(args map[string]any, key string) (float64, bool) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return 0, false
	}
	switch n := raw.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// decodeArg accepts either a JSON value or a JSON-encoded string for key.
func decodeArg[T any](args map[string]any, key string) (T, error) {
	var out T
	raw, ok := args[key]
	if !ok || raw == nil {
		return out, fmt.Errorf("missing %s", key)
	}
	if s, isString := raw.(string); isString {
		if err := json.Unmarshal([]byte(s), &out); err != nil {
			return out, fmt.Errorf("%s: %w", key, err)
		}
		return out, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return out, fmt.Errorf("%s: %w", key, err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, fmt.Errorf("%s: %w", key, err)
	}
	return out, nil
}

func isHTTP(raw string) bool {
	return len(raw) >= 7 && (raw[:7] == "http://" || (len(raw) >= 8 && raw[:8] == "https://"))
}

func validateNavigationURL(raw string, allowPrivate bool) error {
	if !isHTTP(raw) {
		return fmt.Errorf("invalid URL %q: only http and https are supported", raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid URL %q", raw)
	}
	if allowPrivate {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("navigation to private/local host %q is blocked (pass --allow-private-net to allow)", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
			return fmt.Errorf("navigation to private/loopback IP %q is blocked (pass --allow-private-net to allow)", host)
		}
	}
	return nil
}
