package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type mcpBypassStrategy struct {
	name      string
	providers []string
	calls     atomic.Int32
	fn        func(ctx context.Context, page *kite.Page, report kite.ChallengeReport) error
}

func (s *mcpBypassStrategy) Name() string { return s.name }

func (s *mcpBypassStrategy) Supports(provider string) bool {
	for _, p := range s.providers {
		if p == provider {
			return true
		}
	}
	return false
}

func (s *mcpBypassStrategy) Bypass(ctx context.Context, page *kite.Page, report kite.ChallengeReport) error {
	s.calls.Add(1)
	if s.fn != nil {
		return s.fn(ctx, page, report)
	}
	return nil
}

func newMCPBypassFixture(t *testing.T) *httptest.Server {
	t.Helper()
	writeHTML := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/turnstile", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title><button id="go" onclick="window.__clicks=(window.__clicks||0)+1">Go</button><div class="cf-turnstile"></div>`)
	})
	mux.HandleFunc("/clean", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Home</title><h1>Welcome</h1>`)
	})
	mux.HandleFunc("/reveal", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Home</title><button id="show" onclick="document.body.insertAdjacentHTML('beforeend', '<div class=\'h-captcha\'></div>')">Show challenge</button>`)
	})
	mux.HandleFunc("/solved", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title><div class="cf-turnstile"><input type="hidden" name="cf-turnstile-response" value="TOKEN"></div>`)
	})
	mux.HandleFunc("/click-checkbox", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title>
<style>html,body{margin:0;padding:0}</style>
<div id="widget" class="cf-turnstile" style="position:absolute;left:0;top:0;width:300px;height:65px;background:#eee">
  <input id="cb" type="checkbox" style="position:absolute;left:0;top:0;width:300px;height:65px;margin:0" onclick="document.getElementById('widget').remove()">
</div>`)
	})
	blocked := func(w http.ResponseWriter, r *http.Request, cookie, body403 string) {
		if c, err := r.Cookie(cookie); err == nil && c.Value == "ok" {
			writeHTML(w, `<!doctype html><title>Home</title><h1>Welcome</h1>`)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, body403)
	}
	mux.HandleFunc("/blocked", func(w http.ResponseWriter, r *http.Request) {
		blocked(w, r, "kite_bypass_blocked",
			`<!doctype html><title>Attention Required! | Cloudflare</title><div id="cf-wrapper">Sorry, you have been blocked</div>`)
	})
	mux.HandleFunc("/forbidden", func(w http.ResponseWriter, r *http.Request) {
		blocked(w, r, "kite_bypass_forbidden",
			`<!doctype html><title>403 Forbidden</title><h1>Access Denied</h1>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func removeChallenges(ctx context.Context, page *kite.Page, report kite.ChallengeReport) error {
	_, err := page.Eval(ctx, "() => { document.querySelectorAll('.cf-turnstile,.h-captcha,.g-recaptcha').forEach(e => e.remove()); return true; }")
	return err
}

func TestMCPAutoBypassOffByDefault(t *testing.T) {
	srv := newMCPBypassFixture(t)
	strat := &mcpBypassStrategy{name: "mock-checkbox", providers: []string{"cloudflare-turnstile"}, fn: removeChallenges}
	var stderr syncBuffer
	h, _ := newHarnessWith(t, Options{
		OutputDir:        t.TempDir(),
		Stderr:           &stderr,
		AutoBypass:       false,
		BypassStrategies: []kite.BypassStrategy{strat},
	})
	defer h.stop()
	h.initialize()

	tools := listTools(t, h, 90)
	if check := toolByName(tools, "check_challenge"); check == nil {
		t.Fatal("check_challenge tool missing")
	} else if ann, _ := check["annotations"].(map[string]any); ann["readOnlyHint"] != true {
		t.Fatalf("check_challenge readOnlyHint = %v without --auto-bypass, want true", ann["readOnlyHint"])
	}

	resp := h.call(1, "navigate", map[string]any{"url": srv.URL + "/turnstile"})
	if h.isError(resp) {
		t.Fatalf("navigate failed: %s", h.text(resp))
	}
	if text := h.text(resp); !strings.Contains(text, "human_handoff_required") || !strings.Contains(text, "cloudflare-turnstile") {
		t.Fatalf("navigate text = %q, want human handoff", text)
	}
	sc := challengeStructured(t, resp)
	if sc["human_handoff_required"] != true || sc["bypass_attempted"] != false || sc["bypass_status"] != kite.BypassStatusNotAttempted {
		t.Fatalf("navigate structuredContent = %+v", sc)
	}
	ch, _ := sc["challenge"].(map[string]any)
	if ch["provider"] != "cloudflare-turnstile" || ch["bypass_attempted"] != false || ch["bypass_status"] != kite.BypassStatusNotAttempted {
		t.Fatalf("navigate challenge = %+v", ch)
	}
	if got := strat.calls.Load(); got != 0 {
		t.Fatalf("strategy calls = %d without opt-in, want 0", got)
	}
	if got := callOKText(t, h, 2, "evaluate", map[string]any{"script": "window.__clicks || 0"}); got != "0" {
		t.Fatalf("challenge was clicked without opt-in: clicks=%s", got)
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want no bypass audit log without opt-in", stderr.String())
	}

	checkResp := h.call(3, "check_challenge", map[string]any{})
	if h.isError(checkResp) {
		t.Fatalf("check_challenge failed: %s", h.text(checkResp))
	}
	checkSC := challengeStructured(t, checkResp)
	if checkSC["human_handoff_required"] != true || checkSC["bypass_attempted"] != false ||
		checkSC["bypass_status"] != kite.BypassStatusNotAttempted {
		t.Fatalf("check_challenge structuredContent = %+v", checkSC)
	}
	if got := strat.calls.Load(); got != 0 {
		t.Fatalf("strategy calls after check_challenge = %d, want 0", got)
	}

	// A widget whose response token is already populated is solved, not a
	// challenge: no handoff, no challenge object, and no bypass call.
	resp = h.call(4, "navigate", map[string]any{"url": srv.URL + "/solved"})
	if h.isError(resp) {
		t.Fatalf("navigate /solved failed: %s", h.text(resp))
	}
	solvedSC := challengeStructured(t, resp)
	if solvedSC["human_handoff_required"] != false || solvedSC["bypass_attempted"] != false {
		t.Fatalf("/solved structuredContent = %+v, want clean", solvedSC)
	}
	if _, hasChallenge := solvedSC["challenge"]; hasChallenge {
		t.Fatalf("/solved structuredContent has challenge: %+v", solvedSC)
	}
	if got := strat.calls.Load(); got != 0 {
		t.Fatalf("strategy calls after /solved = %d, want 0", got)
	}
}

func TestMCPAutoBypassSuccessNavigateActAndCheck(t *testing.T) {
	srv := newMCPBypassFixture(t)
	strat := &mcpBypassStrategy{
		name:      "mock-checkbox",
		providers: []string{"cloudflare-turnstile", "hcaptcha"},
		fn:        removeChallenges,
	}
	var stderr syncBuffer
	h, _ := newHarnessWith(t, Options{
		OutputDir:        t.TempDir(),
		Stderr:           &stderr,
		AutoBypass:       true,
		BypassStrategies: []kite.BypassStrategy{strat},
		BypassTimeout:    5 * time.Second,
	})
	defer h.stop()
	h.initialize()

	tools := listTools(t, h, 90)
	if check := toolByName(tools, "check_challenge"); check == nil {
		t.Fatal("check_challenge tool missing")
	} else if ann, _ := check["annotations"].(map[string]any); ann["readOnlyHint"] != false {
		t.Fatalf("check_challenge readOnlyHint = %v with --auto-bypass, want false", ann["readOnlyHint"])
	}

	resp := h.call(1, "navigate", map[string]any{"url": srv.URL + "/turnstile"})
	if h.isError(resp) {
		t.Fatalf("navigate failed: %s", h.text(resp))
	}
	text := h.text(resp)
	if !strings.Contains(text, "bypassed") || strings.Contains(text, "human_handoff_required") {
		t.Fatalf("navigate text = %q, want bypassed without handoff", text)
	}
	sc := challengeStructured(t, resp)
	if sc["human_handoff_required"] != false || sc["bypass_attempted"] != true ||
		sc["bypass_status"] != kite.BypassStatusSucceeded || sc["bypass_provider"] != "mock-checkbox" {
		t.Fatalf("navigate structuredContent = %+v", sc)
	}
	ch, _ := sc["challenge"].(map[string]any)
	if ch["detected"] != true || ch["provider"] != "cloudflare-turnstile" ||
		ch["bypass_attempted"] != true || ch["bypass_status"] != kite.BypassStatusSucceeded ||
		ch["bypass_provider"] != "mock-checkbox" || ch["human_handoff_required"] != false {
		t.Fatalf("navigate challenge = %+v", ch)
	}
	if got := strat.calls.Load(); got != 1 {
		t.Fatalf("strategy calls = %d, want 1", got)
	}
	if logText := stderr.String(); !strings.Contains(logText, "challenge_bypass:") || !strings.Contains(logText, "status=succeeded") {
		t.Fatalf("stderr audit log = %q, want challenge_bypass succeeded", logText)
	}

	// check_challenge on the now-clean page reports no challenge.
	checkResp := h.call(2, "check_challenge", map[string]any{})
	if h.isError(checkResp) {
		t.Fatalf("check_challenge failed: %s", h.text(checkResp))
	}
	checkSC := challengeStructured(t, checkResp)
	if checkSC["detected"] != false || checkSC["human_handoff_required"] != false {
		t.Fatalf("check_challenge structuredContent = %+v, want clean page", checkSC)
	}

	// act: the clicked button injects an hCaptcha widget; auto-bypass handles it
	// and the act result reflects the bypass outcome.
	callOKText(t, h, 3, "navigate", map[string]any{"url": srv.URL + "/reveal"})
	snap := callOKText(t, h, 4, "snapshot", map[string]any{})
	ref := refFor(t, snap, `button "Show challenge"`)
	actResp := h.call(5, "act", map[string]any{"action": "click", "ref": ref, "snapshot": false})
	if h.isError(actResp) {
		t.Fatalf("act failed: %s", h.text(actResp))
	}
	var actRes kite.ActResult
	if err := json.Unmarshal([]byte(h.text(actResp)), &actRes); err != nil {
		t.Fatalf("act json: %v (%s)", err, h.text(actResp))
	}
	if actRes.HumanHandoffRequired || !actRes.BypassAttempted ||
		actRes.BypassStatus != kite.BypassStatusSucceeded || actRes.BypassProvider != "mock-checkbox" {
		t.Fatalf("act result = %+v, want bypass succeeded", actRes)
	}
	if actRes.Challenge == nil || !actRes.Challenge.Detected ||
		actRes.Challenge.Provider != "hcaptcha" ||
		actRes.Challenge.BypassStatus != kite.BypassStatusSucceeded ||
		actRes.Challenge.HumanHandoffRequired {
		t.Fatalf("act challenge = %+v", actRes.Challenge)
	}
	actSC := challengeStructured(t, actResp)
	if actSC["human_handoff_required"] != false || actSC["bypass_attempted"] != true ||
		actSC["bypass_status"] != kite.BypassStatusSucceeded || actSC["bypass_provider"] != "mock-checkbox" {
		t.Fatalf("act structuredContent = %+v", actSC)
	}
}

func TestMCPAutoBypassBuiltinDefaultStrategy(t *testing.T) {
	srv := newMCPBypassFixture(t)
	var stderr syncBuffer
	h, _ := newHarnessWith(t, Options{
		OutputDir:  t.TempDir(),
		Stderr:     &stderr,
		AutoBypass: true, // no BypassStrategies: use the built-in click-checkbox strategy
	})
	defer h.stop()
	h.initialize()

	resp := h.call(1, "navigate", map[string]any{"url": srv.URL + "/click-checkbox"})
	if h.isError(resp) {
		t.Fatalf("navigate failed: %s", h.text(resp))
	}
	sc := challengeStructured(t, resp)
	if sc["human_handoff_required"] != false || sc["bypass_attempted"] != true ||
		sc["bypass_status"] != kite.BypassStatusSucceeded || sc["bypass_provider"] != "click-checkbox" {
		t.Fatalf("navigate structuredContent = %+v, want builtin click-checkbox success", sc)
	}
	ch, _ := sc["challenge"].(map[string]any)
	if ch["provider"] != "cloudflare-turnstile" || ch["bypass_status"] != kite.BypassStatusSucceeded ||
		ch["bypass_provider"] != "click-checkbox" || ch["human_handoff_required"] != false {
		t.Fatalf("navigate challenge = %+v", ch)
	}
	if logText := stderr.String(); !strings.Contains(logText, "challenge_bypass:") ||
		!strings.Contains(logText, "strategy=click-checkbox") || !strings.Contains(logText, "status=succeeded") {
		t.Fatalf("stderr audit log = %q", logText)
	}
}

func TestMCPAutoBypassFailureRedactionAndAudit(t *testing.T) {
	srv := newMCPBypassFixture(t)
	strat := &mcpBypassStrategy{
		name:      "mock-fail",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *kite.Page, report kite.ChallengeReport) error {
			return fmt.Errorf("solver failed for http://alice:secretpass@127.0.0.1:8080 token=abc123")
		},
	}
	var stderr syncBuffer
	h, _ := newHarnessWith(t, Options{
		OutputDir:        t.TempDir(),
		Stderr:           &stderr,
		AutoBypass:       true,
		BypassStrategies: []kite.BypassStrategy{strat},
		BypassTimeout:    5 * time.Second,
	})
	defer h.stop()
	h.initialize()

	resp := h.call(1, "navigate", map[string]any{"url": srv.URL + "/turnstile"})
	if h.isError(resp) {
		t.Fatalf("navigate failed: %s", h.text(resp))
	}
	text := h.text(resp)
	if !strings.Contains(text, "human_handoff_required") || !strings.Contains(text, "bypass_failed") {
		t.Fatalf("navigate text = %q, want handoff + bypass_failed", text)
	}
	for _, secret := range []string{"secretpass", "abc123"} {
		if strings.Contains(text, secret) {
			t.Fatalf("navigate text leaked %q: %q", secret, text)
		}
	}
	sc := challengeStructured(t, resp)
	if sc["human_handoff_required"] != true || sc["bypass_attempted"] != true ||
		sc["bypass_status"] != kite.BypassStatusFailed || sc["bypass_provider"] != "mock-fail" {
		t.Fatalf("navigate structuredContent = %+v", sc)
	}
	bypassErr, _ := sc["bypass_error"].(string)
	if !strings.Contains(bypassErr, "[redacted]:[redacted]@") || !strings.Contains(bypassErr, "token=[redacted]") {
		t.Fatalf("bypass_error not redacted: %q", bypassErr)
	}
	for _, secret := range []string{"secretpass", "abc123"} {
		if strings.Contains(bypassErr, secret) {
			t.Fatalf("bypass_error leaked %q: %q", secret, bypassErr)
		}
	}
	logText := stderr.String()
	if !strings.Contains(logText, "challenge_bypass:") || !strings.Contains(logText, "status=failed") ||
		!strings.Contains(logText, "[redacted]") {
		t.Fatalf("stderr audit log = %q, want redacted failed audit entry", logText)
	}
	for _, secret := range []string{"secretpass", "abc123"} {
		if strings.Contains(logText, secret) {
			t.Fatalf("stderr audit log leaked %q: %q", secret, logText)
		}
	}

	// check_challenge also reports the failed attempt (and does not hang).
	checkResp := h.call(2, "check_challenge", map[string]any{})
	if h.isError(checkResp) {
		t.Fatalf("check_challenge failed: %s", h.text(checkResp))
	}
	checkSC := challengeStructured(t, checkResp)
	if checkSC["human_handoff_required"] != true || checkSC["bypass_attempted"] != true ||
		checkSC["bypass_status"] != kite.BypassStatusFailed {
		t.Fatalf("check_challenge structuredContent = %+v", checkSC)
	}
	if got := strat.calls.Load(); got != 2 {
		t.Fatalf("strategy calls = %d, want 2", got)
	}
}

func TestMCPAutoBypassTimeoutDoesNotHang(t *testing.T) {
	srv := newMCPBypassFixture(t)
	strat := &mcpBypassStrategy{
		name:      "slow-solver",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *kite.Page, report kite.ChallengeReport) error {
			// Ignore ctx on purpose: Kite must still honor the timeout.
			time.Sleep(2 * time.Second)
			return nil
		},
	}
	var stderr syncBuffer
	h, _ := newHarnessWith(t, Options{
		OutputDir:         t.TempDir(),
		Stderr:            &stderr,
		AutoBypass:        true,
		BypassStrategies:  []kite.BypassStrategy{strat},
		BypassTimeout:     150 * time.Millisecond,
		BypassMaxAttempts: 1,
	})
	defer h.stop()
	h.initialize()

	// Warm up the browser first so elapsed measures navigate + bypass only, not
	// the initial browser launch.
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/clean"})

	start := time.Now()
	resp := h.call(2, "navigate", map[string]any{"url": srv.URL + "/turnstile"})
	elapsed := time.Since(start)
	if h.isError(resp) {
		t.Fatalf("navigate failed: %s", h.text(resp))
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("navigate took %s, want timeout-bounded", elapsed)
	}
	sc := challengeStructured(t, resp)
	if sc["human_handoff_required"] != true || sc["bypass_attempted"] != true ||
		sc["bypass_status"] != kite.BypassStatusFailed {
		t.Fatalf("navigate structuredContent = %+v, want failed timeout + handoff", sc)
	}
	bypassErr, _ := sc["bypass_error"].(string)
	if !strings.Contains(strings.ToLower(bypassErr), "timed out") {
		t.Fatalf("bypass_error = %q, want timeout reason", bypassErr)
	}
	if logText := stderr.String(); !strings.Contains(logText, "challenge_bypass:") || !strings.Contains(logText, "status=failed") {
		t.Fatalf("stderr audit log = %q", logText)
	}
}

func TestMCPAutoBypassUnsupportedProvider(t *testing.T) {
	srv := newMCPBypassFixture(t)
	strat := &mcpBypassStrategy{name: "recaptcha-only", providers: []string{"recaptcha"}}
	var stderr syncBuffer
	h, _ := newHarnessWith(t, Options{
		OutputDir:        t.TempDir(),
		Stderr:           &stderr,
		AutoBypass:       true,
		BypassStrategies: []kite.BypassStrategy{strat},
	})
	defer h.stop()
	h.initialize()

	resp := h.call(1, "navigate", map[string]any{"url": srv.URL + "/turnstile"})
	if h.isError(resp) {
		t.Fatalf("navigate failed: %s", h.text(resp))
	}
	sc := challengeStructured(t, resp)
	if sc["human_handoff_required"] != true || sc["bypass_attempted"] != false ||
		sc["bypass_status"] != kite.BypassStatusUnsupported {
		t.Fatalf("navigate structuredContent = %+v, want unsupported + handoff", sc)
	}
	bypassErr, _ := sc["bypass_error"].(string)
	if !strings.Contains(bypassErr, "cloudflare-turnstile") {
		t.Fatalf("bypass_error = %q, want provider name", bypassErr)
	}
	if strat.calls.Load() != 0 {
		t.Fatalf("strategy calls = %d, want 0", strat.calls.Load())
	}
	if logText := stderr.String(); !strings.Contains(logText, "challenge_bypass:") || !strings.Contains(logText, "status=unsupported") {
		t.Fatalf("stderr audit log = %q", logText)
	}

	// 403 Cloudflare page with a recaptcha-only strategy is unsupported too.
	resp = h.call(2, "navigate", map[string]any{"url": srv.URL + "/blocked"})
	if h.isError(resp) {
		t.Fatalf("navigate /blocked failed: %s", h.text(resp))
	}
	sc = challengeStructured(t, resp)
	if sc["human_handoff_required"] != true || sc["bypass_attempted"] != false ||
		sc["bypass_status"] != kite.BypassStatusUnsupported {
		t.Fatalf("/blocked structuredContent = %+v, want unsupported + handoff", sc)
	}
}

func TestMCPAutoBypass403ChallengePages(t *testing.T) {
	srv := newMCPBypassFixture(t)
	strat := &mcpBypassStrategy{
		name:      "cookie-reload",
		providers: []string{"cloudflare", "http-403"},
		fn: func(ctx context.Context, page *kite.Page, report kite.ChallengeReport) error {
			cookie := "kite_bypass_blocked"
			if strings.HasSuffix(report.URL, "/forbidden") {
				cookie = "kite_bypass_forbidden"
			}
			if _, err := page.Eval(ctx, "(name) => { document.cookie = name + '=ok; path=/'; return true; }", cookie); err != nil {
				return err
			}
			return page.Navigate(ctx, report.URL)
		},
	}
	var stderr syncBuffer
	h, _ := newHarnessWith(t, Options{
		OutputDir:        t.TempDir(),
		Stderr:           &stderr,
		AutoBypass:       true,
		BypassStrategies: []kite.BypassStrategy{strat},
		BypassTimeout:    5 * time.Second,
	})
	defer h.stop()
	h.initialize()

	for i, tc := range []struct {
		path     string
		provider string
	}{
		{"/blocked", "cloudflare"},
		{"/forbidden", "http-403"},
	} {
		resp := h.call(10+i, "navigate", map[string]any{"url": srv.URL + tc.path})
		if h.isError(resp) {
			t.Fatalf("navigate %s failed: %s", tc.path, h.text(resp))
		}
		sc := challengeStructured(t, resp)
		if sc["human_handoff_required"] != false || sc["bypass_attempted"] != true ||
			sc["bypass_status"] != kite.BypassStatusSucceeded || sc["bypass_provider"] != "cookie-reload" {
			t.Fatalf("%s structuredContent = %+v, want bypass succeeded", tc.path, sc)
		}
		ch, _ := sc["challenge"].(map[string]any)
		if ch["detected"] != true || ch["provider"] != tc.provider ||
			ch["status_code"] != float64(http.StatusForbidden) ||
			ch["bypass_status"] != kite.BypassStatusSucceeded ||
			ch["human_handoff_required"] != false {
			t.Fatalf("%s challenge = %+v", tc.path, ch)
		}
	}
	if got := strat.calls.Load(); got != 2 {
		t.Fatalf("strategy calls = %d, want 2", got)
	}
	if logText := stderr.String(); strings.Count(logText, "challenge_bypass:") != 2 ||
		!strings.Contains(logText, "status=succeeded") {
		t.Fatalf("stderr audit log = %q, want 2 succeeded entries", logText)
	}
}

func TestMCPAutoBypassCheckChallengeReportsAttempt(t *testing.T) {
	srv := newMCPBypassFixture(t)
	var solveCalls atomic.Int32
	strat := &mcpBypassStrategy{
		name:      "second-time",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *kite.Page, report kite.ChallengeReport) error {
			if solveCalls.Add(1) == 1 {
				return fmt.Errorf("solver not ready yet")
			}
			return removeChallenges(ctx, page, report)
		},
	}
	var stderr syncBuffer
	h, _ := newHarnessWith(t, Options{
		OutputDir:        t.TempDir(),
		Stderr:           &stderr,
		AutoBypass:       true,
		BypassStrategies: []kite.BypassStrategy{strat},
		BypassTimeout:    5 * time.Second,
	})
	defer h.stop()
	h.initialize()

	resp := h.call(1, "navigate", map[string]any{"url": srv.URL + "/turnstile"})
	if h.isError(resp) {
		t.Fatalf("navigate failed: %s", h.text(resp))
	}
	sc := challengeStructured(t, resp)
	if sc["human_handoff_required"] != true || sc["bypass_status"] != kite.BypassStatusFailed {
		t.Fatalf("navigate structuredContent = %+v, want failed first attempt", sc)
	}

	checkResp := h.call(2, "check_challenge", map[string]any{})
	if h.isError(checkResp) {
		t.Fatalf("check_challenge failed: %s", h.text(checkResp))
	}
	checkSC := challengeStructured(t, checkResp)
	if checkSC["human_handoff_required"] != false || checkSC["bypass_attempted"] != true ||
		checkSC["bypass_status"] != kite.BypassStatusSucceeded || checkSC["bypass_provider"] != "second-time" {
		t.Fatalf("check_challenge structuredContent = %+v, want succeeded second attempt", checkSC)
	}
	if got := strat.calls.Load(); got != 2 {
		t.Fatalf("strategy calls = %d, want 2", got)
	}
	if logText := stderr.String(); strings.Count(logText, "challenge_bypass:") != 2 ||
		!strings.Contains(logText, "status=failed") || !strings.Contains(logText, "status=succeeded") {
		t.Fatalf("stderr audit log = %q, want failed then succeeded entries", logText)
	}
}
