package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// callExtraTool dispatches the tools beyond the core navigate/snapshot set.
// handled is false when name is not one of them.
func (s *Server) callExtraTool(ctx context.Context, name string, args map[string]any) (ToolResult, bool, *rpcError) {
	if res, handled, rpcErr := s.callExtraObserve(ctx, name, args); handled {
		return res, true, rpcErr
	}
	if res, handled, rpcErr := s.callExtraReadExtract(ctx, name, args); handled {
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
	b, _, err := s.ensureBrowserSession(ctx)
	return b, err
}

// ensureBrowserSession returns the active session's live browser and the
// session it belongs to. Browser launches are serialized per session via
// browserSession.launchMu and never hold Server.mu, so one slow launch does
// not block other tool calls or sessions.
func (s *Server) ensureBrowserSession(ctx context.Context) (*kite.Browser, *browserSession, error) {
	s.mu.Lock()
	sess := s.ensureSessionLocked()
	s.mu.Unlock()

	sess.launchMu.Lock()
	defer sess.launchMu.Unlock()

	// Fast path: the session already has a live browser.
	s.mu.Lock()
	sess.mu.Lock()
	cur := sess.browser
	sess.mu.Unlock()
	if cur != nil && cur.Alive() {
		s.mu.Unlock()
		return cur, sess, nil
	}
	if cur != nil {
		sess.mu.Lock()
		if sess.browser == cur {
			sess.browser = nil
			sess.page = nil
			sess.pages = map[string]*kite.Page{}
		}
		sess.mu.Unlock()
	}
	baseOpts := s.opts.BrowserOptions
	if len(sess.opts) > 0 {
		baseOpts = sess.opts
	}
	launchOpts := append([]kite.Option{}, baseOpts...)
	sessionID := sess.id
	if s.sessions[sessionID] != sess {
		s.mu.Unlock()
		return nil, sess, fmt.Errorf("session %q closed during launch", sessionID)
	}
	s.mu.Unlock()

	if cur != nil {
		_ = cur.Close()
	}

	uploadRoots := s.effectiveUploadRoots()
	var b *kite.Browser
	var err error
	if s.opts.CDPEndpoint != "" {
		if err := validateCDPEndpoint(s.opts.CDPEndpoint); err != nil {
			return nil, sess, err
		}
		b, err = kite.Connect(ctx, s.opts.CDPEndpoint)
		if err == nil {
			if len(uploadRoots) > 0 {
				b.SetUploadRoots(uploadRoots...)
			}
			if s.opts.NavigateSettle != nil {
				b.SetNavigateSettle(*s.opts.NavigateSettle)
			}
		}
	} else {
		if len(uploadRoots) > 0 {
			launchOpts = append(launchOpts, kite.WithUploadRoots(uploadRoots...))
		}
		if s.opts.NavigateSettle != nil {
			launchOpts = append(launchOpts, kite.WithNavigateSettle(*s.opts.NavigateSettle))
		}
		if maxBody, ok := captureBodyBytes(s.opts); ok {
			if cap := s.effectiveMaxBodyBytes(); cap < maxBody {
				maxBody = cap
			}
			launchOpts = append(launchOpts, kite.WithCaptureBodies(maxBody))
		}
		if s.launchBrowser != nil {
			b, err = s.launchBrowser(ctx, launchOpts...)
		} else {
			b, err = kite.Launch(ctx, launchOpts...)
		}
	}
	if err != nil {
		return nil, sess, err
	}
	if err := s.configureURLPolicy(ctx, b); err != nil {
		_ = b.Close()
		return nil, sess, err
	}
	if s.opts.DownloadDir == "" && s.opts.CDPEndpoint == "" {
		_ = b.SetDownloadDir(ctx, "")
	}
	s.configureAutoBypass(b)

	s.mu.Lock()
	if s.sessions[sessionID] != sess {
		s.mu.Unlock()
		_ = b.Close()
		return nil, sess, fmt.Errorf("session %q closed during launch", sessionID)
	}
	sess.mu.Lock()
	sess.browser = b
	if sess.pages == nil {
		sess.pages = map[string]*kite.Page{}
	}
	sess.mu.Unlock()
	s.mu.Unlock()

	if s.opts.DownloadDir != "" {
		dir, err := s.pathPolicy().EnsureDir(s.opts.DownloadDir)
		if err == nil {
			_ = b.SetDownloadDir(ctx, dir)
		}
	}
	return b, sess, nil
}

func captureBodyBytes(opts Options) (int, bool) {
	if !opts.CaptureBodies && opts.MaxBodyBytes <= 0 {
		return 0, false
	}
	maxBody := opts.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = 64 * 1024
	}
	return maxBody, true
}

// configureURLPolicy installs the SSRF navigation guard on the browser,
// including redirect targets.
func (s *Server) configureURLPolicy(ctx context.Context, b *kite.Browser) error {
	if b == nil {
		return nil
	}
	return b.SetURLPolicyWithContext(ctx, func(raw string) error {
		lower := strings.ToLower(strings.TrimSpace(raw))
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			return nil
		}
		return s.validateURLPolicy(raw)
	})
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

func isBlockedSSRFIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 0.0.0.0/8 ("this network"), CGNAT 100.64.0.0/10, 192.0.0.0/24, 198.18.0.0/15
		if ip4[0] == 0 {
			return true
		}
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 {
			return true
		}
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return true
		}
	} else if ip16 := ip.To16(); ip16 != nil {
		// NAT64 64:ff9b::/96
		if ip16[0] == 0x00 && ip16[1] == 0x64 && ip16[2] == 0xff && ip16[3] == 0x9b &&
			ip16[4] == 0 && ip16[5] == 0 && ip16[6] == 0 && ip16[7] == 0 &&
			ip16[8] == 0 && ip16[9] == 0 && ip16[10] == 0 && ip16[11] == 0 {
			return true
		}
	}
	return false
}

func isNonCanonicalIPv4(host string) bool {
	if host == "" {
		return false
	}
	if _, err := strconv.ParseUint(host, 0, 32); err == nil {
		return true
	}
	if strings.HasPrefix(host, "0x") || strings.HasPrefix(host, "0X") {
		return true
	}
	parts := strings.Split(host, ".")
	if len(parts) >= 2 && len(parts) <= 4 {
		allNum := true
		hasNonCanonical := len(parts) < 4
		for _, p := range parts {
			if p == "" {
				allNum = false
				break
			}
			if _, err := strconv.ParseUint(p, 0, 32); err != nil {
				allNum = false
				break
			}
			if (len(p) > 1 && p[0] == '0') || strings.HasPrefix(p, "0x") || strings.HasPrefix(p, "0X") {
				hasNonCanonical = true
			}
		}
		if allNum && hasNonCanonical {
			return true
		}
	}
	return false
}

func ssrfPolicyError(format string, args ...any) error {
	return &kite.KiteError{
		Code:    kite.ErrCodePolicyDenied,
		Message: fmt.Sprintf(format, args...),
	}
}

func validateNavigationURL(raw string, allowPrivate bool) error {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return &kite.KiteError{
			Code:    kite.ErrCodeInvalidArg,
			Message: fmt.Sprintf("invalid URL %q: only http and https are supported", raw),
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return &kite.KiteError{
			Code:    kite.ErrCodeInvalidArg,
			Message: fmt.Sprintf("invalid URL %q", raw),
		}
	}
	if allowPrivate {
		return nil
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return ssrfPolicyError("navigation to private/local host %q is blocked (pass --allow-private-net to allow)", host)
	}
	if isNonCanonicalIPv4(host) {
		return ssrfPolicyError("navigation to non-canonical IPv4 host %q is blocked (pass --allow-private-net to allow)", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedSSRFIP(ip) {
			return ssrfPolicyError("navigation to private/loopback IP %q is blocked (pass --allow-private-net to allow)", host)
		}
		return nil
	}
	dnsCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(dnsCtx, host)
	if err != nil {
		return ssrfPolicyError("navigation to %q could not be resolved: %v (pass --allow-private-net to allow private/local hosts)", host, err)
	}
	for _, a := range addrs {
		if isBlockedSSRFIP(a.IP) {
			return ssrfPolicyError("navigation to %q resolved to blocked IP %q (pass --allow-private-net to allow)", host, a.IP.String())
		}
	}
	return nil
}

// validateNavigationRedirects preflights the redirect chain for tools such as
// lighthouse_audit that run an external browser which cannot share Kite's
// Fetch-based guard. Every redirect target is validated before it is followed.
func validateNavigationRedirects(ctx context.Context, rawURL string, allowPrivate bool) error {
	return validateNavigationRedirectsWithCheck(ctx, rawURL, allowPrivate, nil)
}

func validateNavigationRedirectsWithCheck(ctx context.Context, rawURL string, allowPrivate bool, check func(string) error) error {
	if allowPrivate && check == nil {
		return nil
	}
	if check != nil {
		if err := check(rawURL); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", "bytes=0-0")
	var blocked error
	tr := &http.Transport{
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			host, port, splitErr := net.SplitHostPort(addr)
			if splitErr != nil {
				return nil, splitErr
			}
			if ip := net.ParseIP(host); ip != nil {
				if !allowPrivate && isBlockedSSRFIP(ip) {
					blocked = ssrfPolicyError("navigation to blocked IP %q is blocked", host)
					return nil, blocked
				}
				return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(dctx, network, addr)
			}
			ips, lErr := net.DefaultResolver.LookupIPAddr(dctx, host)
			if lErr != nil {
				return nil, lErr
			}
			for _, ip := range ips {
				if !allowPrivate && isBlockedSSRFIP(ip.IP) {
					blocked = ssrfPolicyError("navigation to %q resolved to blocked IP %q", host, ip.IP.String())
					return nil, blocked
				}
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("no IP addresses for %q", host)
			}
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(dctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: tr,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if check != nil {
				if err := check(next.URL.String()); err != nil {
					blocked = err
					return err
				}
			}
			if err := validateNavigationURL(next.URL.String(), allowPrivate); err != nil {
				blocked = err
				return err
			}
			return nil
		},
	}
	resp, doErr := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if blocked != nil {
		return blocked
	}
	if doErr != nil {
		return ssrfPolicyError("navigation preflight failed: %v", doErr)
	}
	return nil
}
