package kite

import (
	"context"
	"strings"
	"testing"
)

func TestScrubChildEnvAndEncoderValidation(t *testing.T) {
	in := []string{
		"PATH=/usr/bin",
		"HOME=/home/u",
		"AWS_SECRET_ACCESS_KEY=supersecret",
		"GITHUB_TOKEN=ghp_123",
		"OPENAI_API_KEY=sk-123",
		"TEMP=/tmp",
	}
	got := scrubChildEnv(in)
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "PATH=/usr/bin") || !strings.Contains(joined, "TEMP=/tmp") {
		t.Fatalf("scrubChildEnv dropped safe vars: %v", got)
	}
	for _, secret := range []string{"AWS_SECRET_ACCESS_KEY", "GITHUB_TOKEN", "OPENAI_API_KEY"} {
		if strings.Contains(joined, secret) {
			t.Fatalf("scrubChildEnv leaked %s: %v", secret, got)
		}
	}

	if err := validateFFmpegEncoder("libx264"); err != nil {
		t.Fatalf("valid encoder rejected: %v", err)
	}
	for _, bad := range []string{"", "-c:v", "libx264;rm", "a b"} {
		if err := validateFFmpegEncoder(bad); err == nil {
			t.Errorf("validateFFmpegEncoder(%q) = nil, want error", bad)
		}
	}
}

func TestRedactSecretsExtended(t *testing.T) {
	cases := []struct {
		in   string
		leak string
	}{
		{"connect http://alice:pw@proxy.local:8080 failed", "pw"},
		{"https://api.example.com/v1?api_key=mysecret&x=1", "mysecret"},
		{"https://api.example.com/v1?token=tok123", "tok123"},
		{"Authorization: Bearer ghp_abc123", "ghp_abc123"},
	}
	for _, tc := range cases {
		out := RedactSecrets(tc.in)
		if strings.Contains(out, tc.leak) {
			t.Errorf("RedactSecrets(%q) = %q, still contains %q", tc.in, out, tc.leak)
		}
	}
}

func TestRouteAndGlobCaps(t *testing.T) {
	if _, err := normalizeGlobPattern(strings.Repeat("a", 513)); err == nil {
		t.Fatal("expected >512 char glob to fail")
	}
	if _, err := normalizeGlobPattern(strings.Repeat("*a", 9)); err == nil {
		t.Fatal("expected >8 wildcards glob to fail")
	}
	collapsed, err := normalizeGlobPattern("https://a.test/***path**")
	if err != nil || collapsed != "https://a.test/*path*" {
		t.Fatalf("collapsed = %q err=%v", collapsed, err)
	}

	b := newBrowser(nil)
	defer close(b.stopEvents)
	for i := 0; i < maxRouteRules; i++ {
		if err := b.Route(context.Background(), "https://example.com/"+string(rune('a'+i%26))+strings.Repeat("x", i), RouteResponse{Body: "ok"}); err != nil {
			t.Fatalf("Route #%d failed: %v", i, err)
		}
	}
	if err := b.Route(context.Background(), "https://example.com/overflow", RouteResponse{Body: "ok"}); err == nil {
		t.Fatal("expected Route past maxRouteRules to fail")
	}
}
