package kite

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestStealthCIDetectionSuite(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body><h1>Stealth Fixture</h1></body></html>`)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.FingerprintReport(ctx)
	if err != nil {
		t.Fatalf("FingerprintReport failed: %v", err)
	}
	if rep.Stealth.Webdriver {
		t.Errorf("expected navigator.webdriver=false, got true")
	}
	if rep.Stealth.RuntimeLeak {
		t.Errorf("expected RuntimeLeak=false by default, got true")
	}
	if !rep.Stealth.UAPlatformMatch {
		t.Errorf("expected UAPlatformMatch=true, got false (ua=%q platform=%q)", rep.Stealth.UserAgent, rep.Stealth.Platform)
	}
	if rep.Timezone == "" || rep.Locale == "" {
		t.Errorf("expected non-empty Timezone/Locale, got tz=%q locale=%q", rep.Timezone, rep.Locale)
	}
	if rep.HardwareConcurrency <= 0 || rep.DPR <= 0 {
		t.Errorf("expected positive HardwareConcurrency/DPR, got hc=%d dpr=%v", rep.HardwareConcurrency, rep.DPR)
	}
	if rep.Audit.RuntimeEventsEnabled {
		t.Errorf("expected Audit.RuntimeEventsEnabled=false by default")
	}
}

func TestStealthLiveSiteCheck(t *testing.T) {
	if os.Getenv("KITE_LIVE_STEALTH") != "1" {
		t.Skip("set KITE_LIVE_STEALTH=1 to run live stealth check")
	}
	target := os.Getenv("KITE_LIVE_STEALTH_URL")
	if target == "" {
		target = "https://bot.sannysoft.com"
	}
	b, err := Launch(context.Background(), WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	p, err := b.Page(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.FingerprintReport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Stealth.OK {
		t.Fatalf("live stealth check warnings: %v", rep.Stealth.Warnings)
	}
}
