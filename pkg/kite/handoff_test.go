package kite

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newHandoffFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>Handoff</title></head><body>%s</body></html>", body)
		}
	}
	mux.HandleFunc("/gate", page(`<div id="gate">Complete verification</div>`))
	mux.HandleFunc("/challenge", page(`<div class="cf-turnstile"></div>`))
	return httptest.NewServer(mux)
}

func TestHandoffResumesWhenHumanFlipsCondition(t *testing.T) {
	srv := newHandoffFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/gate")
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		time.Sleep(250 * time.Millisecond)
		_, _ = p.Eval(ctx, `() => { const g = document.getElementById('gate'); if (g) g.remove(); document.body.insertAdjacentHTML('beforeend', '<div id="dashboard">Welcome</div>'); return true; }`)
	}()

	res, err := p.Handoff(ctx, HandoffOptions{
		Timeout: 5 * time.Second,
		Poll:    20 * time.Millisecond,
		ResumeOn: HandoffResumeOn{
			SelectorGone: "#gate",
			Text:         "Welcome",
			URLGlob:      "/gate*",
		},
	})
	if err != nil {
		t.Fatalf("Handoff: %v", err)
	}
	if res.Status != HandoffStatusResumed || !res.Matched {
		t.Fatalf("handoff result = %+v, want resumed matched", res)
	}
	if !strings.Contains(res.URL, "/gate") {
		t.Fatalf("handoff URL = %q, want /gate", res.URL)
	}
	if res.ElapsedMs < 100 {
		t.Fatalf("handoff elapsed_ms = %d, want it waited for the flip", res.ElapsedMs)
	}
	if res.ChallengeBefore != nil {
		t.Fatalf("challenge_before = %+v, want nil when auto_detect_challenge is false", res.ChallengeBefore)
	}
}

func TestHandoffResumesOnJSFlip(t *testing.T) {
	srv := newHandoffFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/gate")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `window.__done = false`); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		_, _ = p.Eval(ctx, `window.__done = true`)
	}()
	res, err := p.Handoff(ctx, HandoffOptions{
		Timeout:  5 * time.Second,
		Poll:     20 * time.Millisecond,
		ResumeOn: HandoffResumeOn{JS: "window.__done === true", URLGlob: "/gate"},
	})
	if err != nil {
		t.Fatalf("Handoff: %v", err)
	}
	if res.Status != HandoffStatusResumed || !res.Matched {
		t.Fatalf("handoff result = %+v, want resumed", res)
	}
}

func TestHandoffTimeoutAtDeadline(t *testing.T) {
	srv := newHandoffFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/gate")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res, err := p.Handoff(ctx, HandoffOptions{
		Timeout:  250 * time.Millisecond,
		Poll:     20 * time.Millisecond,
		ResumeOn: HandoffResumeOn{SelectorGone: "#gate"},
	})
	if err != nil {
		t.Fatalf("Handoff timeout returned error: %v", err)
	}
	if res.Status != HandoffStatusTimeout || res.Matched {
		t.Fatalf("handoff result = %+v, want timeout unmatched", res)
	}
	if elapsed := time.Since(start); elapsed < 200*time.Millisecond {
		t.Fatalf("handoff returned early: %s", elapsed)
	}
	if res.ElapsedMs < 200 {
		t.Fatalf("elapsed_ms = %d, want >= 200", res.ElapsedMs)
	}
}

func TestHandoffCancelledByContext(t *testing.T) {
	srv := newHandoffFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/gate")
	if err != nil {
		t.Fatal(err)
	}
	callCtx, callCancel := context.WithCancel(ctx)
	go func() {
		time.Sleep(120 * time.Millisecond)
		callCancel()
	}()
	res, err := p.Handoff(callCtx, HandoffOptions{
		Timeout:  5 * time.Second,
		Poll:     20 * time.Millisecond,
		ResumeOn: HandoffResumeOn{SelectorGone: "#gate"},
	})
	if err != nil {
		t.Fatalf("Handoff cancelled returned error: %v", err)
	}
	if res.Status != HandoffStatusCancelled || res.Matched {
		t.Fatalf("handoff result = %+v, want cancelled unmatched", res)
	}
}

func TestHandoffAutoDetectChallengeClears(t *testing.T) {
	srv := newHandoffFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/challenge")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		_, _ = p.Eval(ctx, `() => { const el = document.querySelector('.cf-turnstile'); if (el) el.remove(); return true; }`)
	}()
	res, err := p.Handoff(ctx, HandoffOptions{
		Timeout:             5 * time.Second,
		Poll:                20 * time.Millisecond,
		AutoDetectChallenge: true,
	})
	if err != nil {
		t.Fatalf("Handoff: %v", err)
	}
	if res.Status != HandoffStatusResumed || !res.Matched {
		t.Fatalf("handoff result = %+v, want resumed after challenge cleared", res)
	}
	if res.ChallengeBefore == nil || !res.ChallengeBefore.Detected || res.ChallengeBefore.Provider != "cloudflare-turnstile" {
		t.Fatalf("challenge_before = %+v, want detected cloudflare-turnstile", res.ChallengeBefore)
	}
}
