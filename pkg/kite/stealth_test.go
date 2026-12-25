package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExtraHeadersAndAcceptLanguageCoherence(t *testing.T) {
	var gotHeader, gotAcceptLang string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Kite-Trace")
		gotAcceptLang = r.Header.Get("Accept-Language")
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><body>ok</body></html>"))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	b, err := Launch(ctx,
		WithHeadless(true),
		WithNoSandbox(true),
		WithLocale("vi-VN"),
		WithExtraHeaders(map[string]string{"X-Kite-Trace": "yes"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if gotHeader != "yes" {
		t.Fatalf("X-Kite-Trace = %q, want yes", gotHeader)
	}
	if !strings.HasPrefix(gotAcceptLang, "vi-VN") {
		t.Fatalf("Accept-Language = %q, want prefix vi-VN", gotAcceptLang)
	}

	if err := p.SetExtraHeaders(ctx, map[string]string{"X-Kite-Trace": "updated"}); err != nil {
		t.Fatalf("SetExtraHeaders err=%v", err)
	}
	if err := p.Navigate(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	if gotHeader != "updated" {
		t.Fatalf("updated X-Kite-Trace = %q, want updated", gotHeader)
	}
}

func TestCheckStealthAndResetIdentity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	b, err := Launch(ctx,
		WithHeadless(true),
		WithNoSandbox(true),
		WithUserAgent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"),
		WithTimezone("Asia/Tokyo"),
		WithLocale("ja-JP"),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := p.CheckStealth(ctx)
	if err != nil {
		t.Fatalf("CheckStealth err=%v", err)
	}
	if rep.Webdriver {
		t.Fatalf("expected Webdriver=false, got %+v", rep)
	}
	if rep.RuntimeLeak {
		t.Fatalf("expected RuntimeLeak=false, got %+v", rep)
	}
	if !rep.UAPlatformMatch || rep.Platform != "MacIntel" {
		t.Fatalf("expected UAPlatformMatch=true and MacIntel, got %+v", rep)
	}
	if !rep.OK {
		t.Fatalf("expected OK=true, got %+v", rep)
	}

	if err := p.ResetIdentity(ctx); err != nil {
		t.Fatalf("ResetIdentity err=%v", err)
	}
}
