package kite

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRandomizeProfileIdentityDiversity(t *testing.T) {
	a := RandomizeProfileIdentity("seed-a", ProfileIdentity{Timezone: "America/New_York", Locale: "en-US"})
	b := RandomizeProfileIdentity("seed-b", ProfileIdentity{Timezone: "America/New_York", Locale: "en-US"})
	if a.FingerprintSeed == "" || b.FingerprintSeed == "" || a.FingerprintSeed == b.FingerprintSeed {
		t.Fatalf("expected distinct non-empty seeds, got a=%q b=%q", a.FingerprintSeed, b.FingerprintSeed)
	}
	if a.Timezone != "America/New_York" || a.Locale != "en-US" {
		t.Fatalf("expected explicit timezone/locale preserved, got %+v", a)
	}
	if a.WindowSize == "" || a.HardwareConcurrency == 0 || a.UserAgent == "" {
		t.Fatalf("expected coherent randomized defaults, got %+v", a)
	}
}

func TestDetectChallengeProviders(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/clean", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Home</title><h1>Welcome</h1>`)
	})
	mux.HandleFunc("/turnstile", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Just a moment...</title><div class="cf-turnstile"></div>`)
	})
	mux.HandleFunc("/recaptcha", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Verify</title><div class="g-recaptcha"></div>`)
	})
	mux.HandleFunc("/hcaptcha", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Verify</title><div class="h-captcha"></div>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/clean")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.DetectChallenge(ctx)
	if err != nil || rep.Detected || rep.HumanHandoffRequired {
		t.Fatalf("clean page report = %+v err=%v", rep, err)
	}

	for _, tc := range []struct {
		path     string
		provider string
	}{
		{"/turnstile", "cloudflare-turnstile"},
		{"/recaptcha", "recaptcha"},
		{"/hcaptcha", "hcaptcha"},
	} {
		if err := p.Navigate(ctx, srv.URL+tc.path); err != nil {
			t.Fatal(err)
		}
		rep, err := p.DetectChallenge(ctx)
		if err != nil {
			t.Fatalf("%s DetectChallenge err=%v", tc.path, err)
		}
		if !rep.Detected || !rep.HumanHandoffRequired || rep.Provider != tc.provider {
			t.Fatalf("%s report = %+v, want Detected=true HumanHandoffRequired=true Provider=%q", tc.path, rep, tc.provider)
		}
	}
}
