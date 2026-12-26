package kite

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testBypassStrategy struct {
	name      string
	providers []string
	calls     atomic.Int32
	fn        func(ctx context.Context, page *Page, report ChallengeReport) error
}

func (s *testBypassStrategy) Name() string { return s.name }

func (s *testBypassStrategy) Supports(provider string) bool {
	for _, p := range s.providers {
		if p == provider {
			return true
		}
	}
	return false
}

func (s *testBypassStrategy) Bypass(ctx context.Context, page *Page, report ChallengeReport) error {
	s.calls.Add(1)
	if s.fn != nil {
		return s.fn(ctx, page, report)
	}
	return nil
}

func newBypassFixture(t *testing.T) *httptest.Server {
	t.Helper()
	writeHTML := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/turnstile", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title><div class="cf-turnstile"></div>`+
			`<button id="go" onclick="window.__clicks=(window.__clicks||0)+1">Go</button>`)
	})
	mux.HandleFunc("/hcaptcha", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title><div class="h-captcha"></div>`)
	})
	mux.HandleFunc("/recaptcha", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title><div class="g-recaptcha"></div>`)
	})
	mux.HandleFunc("/clean", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Home</title><h1>Welcome</h1>`)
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
	mux.HandleFunc("/click-checkbox", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title>
<style>html,body{margin:0;padding:0}</style>
<div id="widget" class="cf-turnstile" style="position:absolute;left:0;top:0;width:300px;height:65px;background:#eee">
  <input id="cb" type="checkbox" style="position:absolute;left:0;top:0;width:300px;height:65px;margin:0" onclick="document.getElementById('widget').remove()">
</div>`)
	})
	mux.HandleFunc("/reveal", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Home</title><button id="show" onclick="document.body.insertAdjacentHTML('beforeend', '<div class=\'h-captcha\'></div>')">Show challenge</button>`)
	})
	mux.HandleFunc("/token-turnstile", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title>
<style>html,body{margin:0;padding:0}</style>
<div class="cf-turnstile" id="widget" style="position:absolute;left:0;top:0;width:300px;height:80px;background:#eee">
  <div id="hit" style="position:absolute;left:0;top:0;width:64px;height:32px"
    onclick="document.querySelector('[name=cf-turnstile-response]').value='TOKEN'"></div>
  <input type="hidden" name="cf-turnstile-response" value="">
</div>`)
	})
	mux.HandleFunc("/delayed-turnstile", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title>
<style>html,body{margin:0;padding:0}</style>
<div class="cf-turnstile" id="widget" style="width:0;height:0;background:#eee">
  <div id="hit" style="position:absolute;left:0;top:0;width:300px;height:300px"
    onclick="document.querySelector('[name=cf-turnstile-response]').value='TOKEN'"></div>
  <input type="hidden" name="cf-turnstile-response" value="">
</div>
<script>
setTimeout(function () {
  var w = document.getElementById('widget');
  w.style.position = 'absolute'; w.style.left = '0'; w.style.top = '0';
  w.style.width = '300px'; w.style.height = '80px';
}, 300);
</script>`)
	})
	mux.HandleFunc("/solved-turnstile", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title><div class="cf-turnstile"><input type="hidden" name="cf-turnstile-response" value="TOKEN"></div>`)
	})
	mux.HandleFunc("/solved-recaptcha", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title><div class="g-recaptcha"><textarea name="g-recaptcha-response">TOKEN</textarea></div>`)
	})
	mux.HandleFunc("/solved-hcaptcha", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, `<!doctype html><title>Verify</title><div class="h-captcha"><textarea name="h-captcha-response">TOKEN</textarea></div>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestBypassRegistrySelection(t *testing.T) {
	reg := NewBypassRegistry()
	if got := reg.StrategyFor("cloudflare-turnstile"); got != nil {
		t.Fatalf("empty registry returned %v", got)
	}
	first := &testBypassStrategy{name: "first", providers: []string{"cloudflare-turnstile", "hcaptcha"}}
	second := &testBypassStrategy{name: "second", providers: []string{"cloudflare-turnstile"}}
	reg.Register(first)
	reg.Register(nil)
	reg.Register(second)
	if got := reg.StrategyFor("cloudflare-turnstile"); got == nil || got.Name() != "second" {
		t.Fatalf("turnstile strategy = %v, want second (last registered wins)", got)
	}
	if got := reg.StrategyFor("hcaptcha"); got == nil || got.Name() != "first" {
		t.Fatalf("hcaptcha strategy = %v, want first", got)
	}
	if got := reg.StrategyFor("http-403"); got != nil {
		t.Fatalf("http-403 strategy = %v, want nil", got)
	}

	ctor := NewBypassRegistry(first)
	if got := ctor.StrategyFor("hcaptcha"); got == nil || got.Name() != "first" {
		t.Fatalf("NewBypassRegistry strategy = %v, want first", got)
	}
}

func TestRedactCredentials(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		notWant string
	}{
		{
			in:      "proxy http://alice:secretpass@127.0.0.1:8080 failed",
			want:    "proxy http://[redacted]:[redacted]@127.0.0.1:8080 failed",
			notWant: "secretpass",
		},
		{
			in:      "https://bob:pw@example.com/path?token=abc123&x=1",
			want:    "https://[redacted]:[redacted]@example.com/path?token=[redacted]&x=1",
			notWant: "abc123",
		},
		{
			in:      "password=hunter2 api_key=xyz cookie=sessionid",
			want:    "password=[redacted] api_key=[redacted] cookie=[redacted]",
			notWant: "sessionid",
		},
		{
			in:      "Authorization: Bearer abcdef123456",
			want:    "Authorization: Bearer [redacted]",
			notWant: "abcdef123456",
		},
		{
			in:   "plain error text",
			want: "plain error text",
		},
	}
	for _, tc := range cases {
		got := RedactCredentials(tc.in)
		if got != tc.want {
			t.Errorf("RedactCredentials(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if tc.notWant != "" && strings.Contains(got, tc.notWant) {
			t.Errorf("RedactCredentials(%q) leaked %q", tc.in, tc.notWant)
		}
	}
}

func TestDetectChallengeIgnoresSolvedWidgets(t *testing.T) {
	srv := newBypassFixture(t)
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/clean")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/solved-turnstile", "/solved-recaptcha", "/solved-hcaptcha"} {
		if err := p.Navigate(ctx, srv.URL+path); err != nil {
			t.Fatalf("navigate %s: %v", path, err)
		}
		rep, err := p.DetectChallenge(ctx)
		if err != nil {
			t.Fatalf("%s DetectChallenge: %v", path, err)
		}
		if rep.Detected || rep.HumanHandoffRequired {
			t.Fatalf("%s report = %+v, want solved widget ignored", path, rep)
		}
		if rep.BypassStatus != BypassStatusNotAttempted {
			t.Fatalf("%s bypass_status = %q", path, rep.BypassStatus)
		}
	}
}

func TestClickCheckboxBypassTokenAndOffset(t *testing.T) {
	srv := newBypassFixture(t)
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(ClickCheckboxBypass{}),
		WithBypassTimeout(2*time.Second),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/token-turnstile")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Detected || !rep.BypassAttempted || rep.BypassStatus != BypassStatusSucceeded ||
		rep.BypassProvider != "click-checkbox" || rep.HumanHandoffRequired {
		t.Fatalf("report = %+v, want token-verified click-checkbox success", rep)
	}
	v, err := p.Eval(ctx, "document.querySelector('[name=cf-turnstile-response]').value")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "TOKEN" {
		t.Fatalf("turnstile token = %q, want TOKEN", v.String())
	}
}

func TestClickCheckboxBypassWaitsForDelayedWidget(t *testing.T) {
	srv := newBypassFixture(t)
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(ClickCheckboxBypass{}),
		WithBypassTimeout(2*time.Second),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/delayed-turnstile")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Detected || !rep.BypassAttempted || rep.BypassStatus != BypassStatusSucceeded ||
		rep.BypassProvider != "click-checkbox" || rep.HumanHandoffRequired {
		t.Fatalf("report = %+v, want success after delayed widget appears", rep)
	}
	v, err := p.Eval(ctx, "document.querySelector('[name=cf-turnstile-response]').value")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "TOKEN" {
		t.Fatalf("turnstile token = %q, want TOKEN", v.String())
	}
}

func TestChallengeAutoBypassOffByDefault(t *testing.T) {
	srv := newBypassFixture(t)
	strat := &testBypassStrategy{name: "mock-checkbox", providers: []string{"cloudflare-turnstile"}}
	b, _ := newTestBrowser(t, WithBypassStrategy(strat))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL+"/turnstile")
	if err != nil {
		t.Fatal(err)
	}

	rep, err := p.DetectChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Detected || !rep.HumanHandoffRequired || rep.BypassAttempted ||
		rep.BypassStatus != BypassStatusNotAttempted || rep.BypassProvider != "" || rep.BypassError != "" {
		t.Fatalf("DetectChallenge report = %+v, want detected + not_attempted + human handoff", rep)
	}

	// HandleChallenge without WithAutoBypass(true) must behave exactly like S19.
	rep, err = p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Detected || !rep.HumanHandoffRequired || rep.BypassAttempted ||
		rep.BypassStatus != BypassStatusNotAttempted || rep.BypassProvider != "" || rep.BypassError != "" {
		t.Fatalf("HandleChallenge report = %+v, want detected + not_attempted + human handoff", rep)
	}
	if calls := strat.calls.Load(); calls != 0 {
		t.Fatalf("strategy called %d times without opt-in, want 0", calls)
	}
	v, err := p.Eval(ctx, "window.__clicks || 0")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "0" {
		t.Fatalf("page interacted with without opt-in: clicks=%s", v.String())
	}
}

func TestDetectChallengeNeverBypasses(t *testing.T) {
	srv := newBypassFixture(t)
	strat := &testBypassStrategy{
		name:      "mock-checkbox",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *Page, report ChallengeReport) error {
			_, err := page.Eval(ctx, "() => { document.querySelectorAll('.cf-turnstile').forEach(e => e.remove()); return true; }")
			return err
		},
	}
	b, _ := newTestBrowser(t, WithAutoBypass(true), WithBypassStrategy(strat))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL+"/turnstile")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.DetectChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Detected || !rep.HumanHandoffRequired || rep.BypassAttempted ||
		rep.BypassStatus != BypassStatusNotAttempted {
		t.Fatalf("DetectChallenge with auto-bypass enabled = %+v, want pure detection", rep)
	}
	if calls := strat.calls.Load(); calls != 0 {
		t.Fatalf("DetectChallenge called bypass strategy %d times, want 0", calls)
	}
}

func TestChallengeAutoBypassSuccessMock(t *testing.T) {
	srv := newBypassFixture(t)
	var mu sync.Mutex
	var events []BypassAuditEvent
	audit := func(ev BypassAuditEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}
	strat := &testBypassStrategy{
		name:      "mock-checkbox",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *Page, report ChallengeReport) error {
			_, err := page.Eval(ctx, "() => { document.querySelectorAll('.cf-turnstile').forEach(e => e.remove()); return true; }")
			return err
		},
	}
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(strat),
		WithBypassTimeout(2*time.Second),
		WithBypassAudit(audit),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL+"/turnstile")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Detected || rep.Provider != "cloudflare-turnstile" || rep.Kind != ChallengeKindCaptcha {
		t.Fatalf("report detection fields = %+v", rep)
	}
	if !rep.BypassAttempted || rep.BypassStatus != BypassStatusSucceeded ||
		rep.BypassProvider != "mock-checkbox" || rep.BypassAttempts != 1 {
		t.Fatalf("report bypass fields = %+v, want succeeded via mock-checkbox", rep)
	}
	if rep.HumanHandoffRequired || rep.BypassError != "" {
		t.Fatalf("report handoff/error = handoff:%v err:%q, want false/empty", rep.HumanHandoffRequired, rep.BypassError)
	}
	if rep.BypassLatencyMs < 0 {
		t.Fatalf("BypassLatencyMs = %d", rep.BypassLatencyMs)
	}
	if calls := strat.calls.Load(); calls != 1 {
		t.Fatalf("strategy calls = %d, want 1", calls)
	}
	v, err := p.Eval(ctx, "document.querySelectorAll('.cf-turnstile').length")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "0" {
		t.Fatalf("challenge widget still present after bypass: %s", v.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) != 1 {
		t.Fatalf("audit events = %d, want 1: %+v", len(events), events)
	}
	ev := events[0]
	if ev.Status != BypassStatusSucceeded || ev.Attempt != 1 ||
		ev.Strategy != "mock-checkbox" || ev.Provider != "cloudflare-turnstile" ||
		ev.Timestamp == "" || ev.URL != srv.URL+"/turnstile" {
		t.Fatalf("audit event = %+v", ev)
	}
}

func TestChallengeAutoBypassFailureRedactsSecrets(t *testing.T) {
	srv := newBypassFixture(t)
	var events []BypassAuditEvent
	strat := &testBypassStrategy{
		name:      "mock-fail",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *Page, report ChallengeReport) error {
			return errors.New("solver failed for http://alice:secretpass@127.0.0.1:8080 token=abc123")
		},
	}
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(strat),
		WithBypassAudit(func(ev BypassAuditEvent) { events = append(events, ev) }),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL+"/turnstile")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.BypassAttempted || rep.BypassStatus != BypassStatusFailed ||
		rep.BypassProvider != "mock-fail" || rep.BypassAttempts != 1 {
		t.Fatalf("report bypass fields = %+v, want failed via mock-fail", rep)
	}
	if !rep.HumanHandoffRequired {
		t.Fatalf("HumanHandoffRequired = false after failed bypass: %+v", rep)
	}
	if !strings.Contains(rep.BypassError, "http://[redacted]:[redacted]@127.0.0.1:8080") ||
		!strings.Contains(rep.BypassError, "token=[redacted]") {
		t.Fatalf("BypassError not redacted: %q", rep.BypassError)
	}
	for _, secret := range []string{"secretpass", "abc123"} {
		if strings.Contains(rep.BypassError, secret) {
			t.Fatalf("BypassError leaked %q: %q", secret, rep.BypassError)
		}
	}
	if len(events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(events))
	}
	if events[0].Status != BypassStatusFailed || events[0].Error == "" ||
		strings.Contains(events[0].Error, "secretpass") || strings.Contains(events[0].Error, "abc123") {
		t.Fatalf("audit event not redacted: %+v", events[0])
	}
}

func TestChallengeAutoBypassTimeout(t *testing.T) {
	srv := newBypassFixture(t)
	strat := &testBypassStrategy{
		name:      "slow-solver",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *Page, report ChallengeReport) error {
			// Deliberately ignore ctx to prove Kite enforces the timeout.
			time.Sleep(2 * time.Second)
			return nil
		},
	}
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(strat),
		WithBypassTimeout(150*time.Millisecond),
		WithBypassMaxAttempts(1),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL+"/turnstile")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	rep, err := p.HandleChallenge(ctx)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if elapsed > time.Second {
		t.Fatalf("HandleChallenge took %s, want bounded by 150ms timeout", elapsed)
	}
	if !rep.BypassAttempted || rep.BypassStatus != BypassStatusFailed || !rep.HumanHandoffRequired {
		t.Fatalf("report = %+v, want failed bypass + handoff", rep)
	}
	if !strings.Contains(strings.ToLower(rep.BypassError), "timed out") {
		t.Fatalf("BypassError = %q, want timeout reason", rep.BypassError)
	}
}

func TestChallengeAutoBypassRetriesAndCap(t *testing.T) {
	srv := newBypassFixture(t)
	var calls atomic.Int32
	flaky := &testBypassStrategy{
		name:      "flaky-solver",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *Page, report ChallengeReport) error {
			if calls.Add(1) < 2 {
				return errors.New("temporary solver error")
			}
			_, err := page.Eval(ctx, "() => { document.querySelectorAll('.cf-turnstile').forEach(e => e.remove()); return true; }")
			return err
		},
	}
	var events []BypassAuditEvent
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(flaky),
		WithBypassMaxAttempts(2),
		WithBypassAudit(func(ev BypassAuditEvent) { events = append(events, ev) }),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL+"/turnstile")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.BypassAttempted || rep.BypassStatus != BypassStatusSucceeded ||
		rep.BypassAttempts != 2 || rep.HumanHandoffRequired || rep.BypassError != "" {
		t.Fatalf("report = %+v, want success on attempt 2", rep)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
	if len(events) != 2 || events[0].Status != BypassStatusFailed || events[0].Attempt != 1 ||
		events[1].Status != BypassStatusSucceeded || events[1].Attempt != 2 {
		t.Fatalf("audit events = %+v, want failed attempt 1 then succeeded attempt 2", events)
	}

	// Attempts are capped at MaxBypassAttempts even when configured higher.
	alwaysFail := &testBypassStrategy{
		name:      "always-fail",
		providers: []string{"cloudflare-turnstile"},
		fn: func(ctx context.Context, page *Page, report ChallengeReport) error {
			return errors.New("permanent failure")
		},
	}
	b.ConfigureAutoBypass(AutoBypassConfig{
		Enabled:     true,
		Strategies:  []BypassStrategy{alwaysFail},
		Timeout:     time.Second,
		MaxAttempts: 10,
	})
	if err := p.Navigate(ctx, srv.URL+"/turnstile"); err != nil {
		t.Fatal(err)
	}
	rep, err = p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.BypassStatus != BypassStatusFailed || !rep.HumanHandoffRequired {
		t.Fatalf("capped report = %+v, want failed + handoff", rep)
	}
	if got := alwaysFail.calls.Load(); got != int32(MaxBypassAttempts) {
		t.Fatalf("alwaysFail calls = %d, want capped at %d", got, MaxBypassAttempts)
	}
	if rep.BypassAttempts != MaxBypassAttempts {
		t.Fatalf("report attempts = %d, want %d", rep.BypassAttempts, MaxBypassAttempts)
	}
}

func TestChallengeAutoBypassUnsupportedProvider(t *testing.T) {
	srv := newBypassFixture(t)
	strat := &testBypassStrategy{name: "recaptcha-only", providers: []string{"recaptcha"}}
	var events []BypassAuditEvent
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(strat),
		WithBypassAudit(func(ev BypassAuditEvent) { events = append(events, ev) }),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL+"/turnstile")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.BypassAttempted || rep.BypassStatus != BypassStatusUnsupported || !rep.HumanHandoffRequired {
		t.Fatalf("report = %+v, want unsupported + handoff", rep)
	}
	if !strings.Contains(rep.BypassError, "cloudflare-turnstile") {
		t.Fatalf("BypassError = %q, want provider name", rep.BypassError)
	}
	if strat.calls.Load() != 0 {
		t.Fatalf("strategy called %d times for unsupported provider", strat.calls.Load())
	}
	if len(events) != 1 || events[0].Status != BypassStatusUnsupported || events[0].Provider != "cloudflare-turnstile" {
		t.Fatalf("audit events = %+v", events)
	}

	// 403 Cloudflare page is also unsupported by a recaptcha-only strategy.
	if err := p.Navigate(ctx, srv.URL+"/blocked"); err != nil {
		t.Fatal(err)
	}
	rep, err = p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.BypassAttempted || rep.BypassStatus != BypassStatusUnsupported || !rep.HumanHandoffRequired {
		t.Fatalf("/blocked report = %+v, want unsupported + handoff", rep)
	}
}

func TestChallengeAutoBypass403Pages(t *testing.T) {
	srv := newBypassFixture(t)
	strat := &testBypassStrategy{
		name:      "cookie-reload",
		providers: []string{"cloudflare", "http-403"},
		fn: func(ctx context.Context, page *Page, report ChallengeReport) error {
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
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(strat),
		WithBypassTimeout(5*time.Second),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/clean")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path     string
		provider string
	}{
		{"/blocked", "cloudflare"},
		{"/forbidden", "http-403"},
	} {
		if err := p.Navigate(ctx, srv.URL+tc.path); err != nil {
			t.Fatalf("navigate %s: %v", tc.path, err)
		}
		rep, err := p.HandleChallenge(ctx)
		if err != nil {
			t.Fatalf("HandleChallenge %s: %v", tc.path, err)
		}
		if !rep.Detected || rep.Provider != tc.provider || rep.StatusCode != http.StatusForbidden {
			t.Fatalf("%s detection = %+v, want provider %q status 403", tc.path, rep, tc.provider)
		}
		if !rep.BypassAttempted || rep.BypassStatus != BypassStatusSucceeded ||
			rep.BypassProvider != "cookie-reload" || rep.HumanHandoffRequired {
			t.Fatalf("%s bypass = %+v, want succeeded via cookie-reload", tc.path, rep)
		}
	}
}

func TestClickCheckboxBypassBuiltin(t *testing.T) {
	cb := ClickCheckboxBypass{}
	if cb.Name() != "click-checkbox" {
		t.Fatalf("Name = %q", cb.Name())
	}
	for _, provider := range []string{"cloudflare-turnstile", "recaptcha", "hcaptcha"} {
		if !cb.Supports(provider) {
			t.Errorf("ClickCheckboxBypass.Supports(%q) = false, want true", provider)
		}
	}
	for _, provider := range []string{"datadome", "perimeterx", "cloudflare", "http-403"} {
		if cb.Supports(provider) {
			t.Errorf("ClickCheckboxBypass.Supports(%q) = true, want false", provider)
		}
	}

	srv := newBypassFixture(t)
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(cb),
		WithBypassTimeout(5*time.Second),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/click-checkbox")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Detected || !rep.BypassAttempted || rep.BypassStatus != BypassStatusSucceeded ||
		rep.BypassProvider != "click-checkbox" || rep.HumanHandoffRequired {
		t.Fatalf("builtin click-checkbox report = %+v", rep)
	}
	v, err := p.Eval(ctx, "document.querySelectorAll('.cf-turnstile').length")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "0" {
		t.Fatalf("widget still present after builtin bypass: %s", v.String())
	}

	// With auto-bypass enabled and no explicit strategy, the built-in
	// click-checkbox strategy is used.
	b.ConfigureAutoBypass(AutoBypassConfig{Enabled: true, Timeout: 5 * time.Second})
	if err := p.Navigate(ctx, srv.URL+"/click-checkbox"); err != nil {
		t.Fatal(err)
	}
	rep, err = p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.BypassStatus != BypassStatusSucceeded || rep.BypassProvider != "click-checkbox" || rep.HumanHandoffRequired {
		t.Fatalf("default strategy report = %+v, want builtin click-checkbox success", rep)
	}
}

func TestChallengeAutoBypassRestoresHandoffOnVerifyFailure(t *testing.T) {
	srv := newBypassFixture(t)
	// Strategy claims success but does nothing; verification must keep handoff.
	strat := &testBypassStrategy{name: "noop", providers: []string{"cloudflare-turnstile"}}
	b, _ := newTestBrowser(t,
		WithAutoBypass(true),
		WithBypassStrategy(strat),
		WithBypassTimeout(250*time.Millisecond),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/turnstile")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.HandleChallenge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.BypassAttempted || rep.BypassStatus != BypassStatusFailed || !rep.HumanHandoffRequired {
		t.Fatalf("report = %+v, want failed verification + handoff", rep)
	}
	if !strings.Contains(rep.BypassError, "still present") && !strings.Contains(strings.ToLower(rep.BypassError), "timed out") {
		t.Fatalf("BypassError = %q, want verification failure reason", rep.BypassError)
	}
	if strat.calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", strat.calls.Load())
	}
}
