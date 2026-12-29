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

func TestCookieDomainScopingWebRTCIPv6AndDevicePresets(t *testing.T) {
	// 1. N16: cookieDomainMatches directional scoping
	if !cookieDomainMatches("sub.example.com", "sub.example.com") {
		t.Fatal("exact domain should match")
	}
	if !cookieDomainMatches("a.sub.example.com", "sub.example.com") {
		t.Fatal("child subdomain should match parent target")
	}
	if cookieDomainMatches(".example.com", "sub.example.com") {
		t.Fatal("parent .example.com cookie must NOT match child target sub.example.com")
	}

	// 2. N16: WebRTC IPv4 + IPv6 candidate IP parsing
	cands := []string{
		"candidate:1 1 UDP 2122252543 198.51.100.2 54321 typ srflx",
		"candidate:2 1 UDP 2122252543 2001:db8::42 54322 typ host",
		"candidate:3 1 UDP 2122252543 127.0.0.1 54323 typ host",
		"candidate:4 1 UDP 2122252543 fe80::1 54324 typ host",
		"candidate:5 1 UDP 2122252543 abc.local 54325 typ host",
	}
	leaked := parseWebRTCCandidateIPs(cands)
	if len(leaked) != 2 || leaked[0] != "198.51.100.2" || leaked[1] != "2001:db8::42" {
		t.Fatalf("parseWebRTCCandidateIPs = %v, want [198.51.100.2 2001:db8::42]", leaked)
	}

	// 3. N15: iPhone/iPad platformForUA & desktop presets
	if got := platformForUA("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)"); got != "iPhone" {
		t.Fatalf("platformForUA(iPhone) = %q, want iPhone", got)
	}
	if _, ok := devicePresets["desktop-1080p"]; !ok {
		t.Fatal("expected desktop-1080p preset in devicePresets")
	}
	if _, ok := devicePresets["macbook-air"]; !ok {
		t.Fatal("expected macbook-air preset in devicePresets")
	}

	// 4. N14: evalMainReadOnly preserves snapshot cache
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := p.evalMainReadOnly(ctx, "document.title"); err != nil {
		t.Fatal(err)
	}
	snap2, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !snap2.CacheHit {
		t.Fatal("expected evalMainReadOnly to preserve snapshot cache")
	}
}

func boolPtr(b bool) *bool { return &b }

func TestStealthV4DoctorSocks5hDeviceBoolPtrAndWebRTCTimeout(t *testing.T) {
	// 1. P17: validateBrowserProxy accepts socks5h
	if err := validateBrowserProxy("socks5h://127.0.0.1:1080"); err != nil {
		t.Fatalf("validateBrowserProxy(socks5h) = %v, want nil", err)
	}

	// 2. P14: DeviceOptions Mobile/HasTouch *bool override-to-false + WebRTCProbeOptions.Timeout
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}

	if err := p.EmulateDevice(ctx, DeviceOptions{
		Device:   "iphone-15",
		Mobile:   boolPtr(false),
		HasTouch: boolPtr(false),
	}); err != nil {
		t.Fatalf("EmulateDevice override-to-false: %v", err)
	}
	v, err := p.Eval(ctx, "navigator.maxTouchPoints")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int(); err != nil || n != 0 {
		t.Fatalf("expected maxTouchPoints=0 after HasTouch=false override, got %v (err=%v)", n, err)
	}

	rep, err := p.CheckWebRTCLeakWith(ctx, WebRTCProbeOptions{Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatalf("CheckWebRTCLeakWith: %v", err)
	}
	if rep.Status == "" {
		t.Fatal("expected non-empty WebRTCLeakReport status")
	}
}
