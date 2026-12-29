package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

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
