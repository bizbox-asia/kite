package kite

import (
	"context"
	"testing"
	"time"
)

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
