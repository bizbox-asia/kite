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

func TestClassifyPageSignals(t *testing.T) {
	tests := []struct {
		name string
		sig  pageSignals
		want PageState
	}{
		{"rate limited", pageSignals{Status: 429, Text: "Too many requests"}, PageStateRateLimited},
		{"not found", pageSignals{Status: 404, Text: "Page not found"}, PageStateNotFound},
		{"server error", pageSignals{Status: 500, Text: "Internal error"}, PageStateServerError},
		{"server error 503", pageSignals{Status: 503, Text: "Unavailable"}, PageStateServerError},
		{"mfa code", pageSignals{OTPInput: true, Text: "Enter the verification code"}, PageStateMFARequired},
		{"login password", pageSignals{PasswordInput: true, Text: "Sign in to continue"}, PageStateLoginRequired},
		{"login form", pageSignals{LoginForm: true, EmailInput: true, Text: "Log in"}, PageStateLoginRequired},
		{"consent", pageSignals{ConsentBanner: true, Text: "We value your privacy"}, PageStateConsentRequired},
		{"paywall", pageSignals{Paywall: true, Text: "Subscribe to continue reading"}, PageStatePaywall},
		{"form errors", pageSignals{FormErrors: []string{"Email is invalid"}, Text: "Check the form"}, PageStateFormErrors},
		{"success", pageSignals{SuccessMarker: true, Text: "Thank you for your order"}, PageStateSuccess},
		{"empty", pageSignals{Title: "Blank", BodyLen: 0}, PageStateEmpty},
		{"ok", pageSignals{Title: "Home", Text: "Welcome home", BodyLen: 120, Interactive: 3}, PageStateOK},
		{"unknown", pageSignals{}, PageStateUnknown},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// When
			got := classifyPageSignals(tc.sig)

			// Then
			if got.State != tc.want {
				t.Fatalf("state = %q, want %q (evidence %v)", got.State, tc.want, got.Evidence)
			}
			if got.State != PageStateUnknown && len(got.Evidence) == 0 {
				t.Fatal("non-unknown state must carry evidence")
			}
			if got.Confidence < 0 || got.Confidence > 1 {
				t.Fatalf("confidence = %v, want 0..1", got.Confidence)
			}
		})
	}
}

func TestClassifyPageSignalsStatusBeatsBodyMarkers(t *testing.T) {
	// Given a 429 page that also happens to contain a password input
	sig := pageSignals{Status: 429, PasswordInput: true, Text: "slow down"}

	// When
	got := classifyPageSignals(sig)

	// Then the transport-level state wins
	if got.State != PageStateRateLimited {
		t.Fatalf("state = %q, want rate_limited", got.State)
	}
}

func TestPageStateDeclared(t *testing.T) {
	// Every state the classifier can return must be in AllPageStates.
	declared := make(map[PageState]bool, len(AllPageStates()))
	for _, s := range AllPageStates() {
		declared[s] = true
	}
	for _, s := range []PageState{
		PageStateOK, PageStateLoginRequired, PageStateMFARequired,
		PageStateConsentRequired, PageStatePaywall, PageStateChallenge,
		PageStateRateLimited, PageStateNotFound, PageStateServerError,
		PageStateEmpty, PageStateFormErrors, PageStateSuccess, PageStateUnknown,
	} {
		if !declared[s] {
			t.Errorf("state %q is not in AllPageStates()", s)
		}
	}
}

func TestDiagnoseStates(t *testing.T) {
	mux := http.NewServeMux()
	page := func(title, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprintf(w, "<!doctype html><html><head><title>%s</title></head><body>%s</body></html>", title, body)
		}
	}
	mux.HandleFunc("/clean", page("Home", `<h1>Welcome</h1><p>`+strings.Repeat("Real content. ", 20)+`</p><a href="/next">Next</a>`))
	mux.HandleFunc("/login", page("Sign in", `<form action="/login"><input type="email" name="email"><input type="password" name="password"><button>Sign in</button></form>`))
	mux.HandleFunc("/turnstile", page("Just a moment...", `<div class="cf-turnstile"></div>`))
	mux.HandleFunc("/consent", page("Article", `<div id="onetrust-banner-sdk">We value your privacy</div><p>`+strings.Repeat("Article. ", 20)+`</p>`))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/clean")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path string
		want PageState
	}{
		{"/clean", PageStateOK},
		{"/login", PageStateLoginRequired},
		{"/turnstile", PageStateChallenge},
		{"/consent", PageStateConsentRequired},
	} {
		if err := p.Navigate(ctx, srv.URL+tc.path); err != nil {
			t.Fatal(err)
		}
		got, err := p.Diagnose(ctx)
		if err != nil {
			t.Fatalf("%s: %v", tc.path, err)
		}
		if got.State != tc.want {
			t.Fatalf("%s: state = %q, want %q (evidence %v)", tc.path, got.State, tc.want, got.Evidence)
		}
		if len(got.Evidence) == 0 {
			t.Fatalf("%s: empty evidence", tc.path)
		}
	}
}
