package mcp

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileConfinementSessionCapAndSSRF(t *testing.T) {
	// 1. N01: Profile confinement & session cap
	outRoot := t.TempDir()
	profRoot := t.TempDir()
	outsideDir := filepath.Join(t.TempDir(), "evil-profile")

	h, _ := newHarnessWith(t, Options{
		OutputDir:   outRoot,
		ProfileRoot: profRoot,
		MaxSessions: 2,
	})
	defer h.stop()
	h.initialize()

	if msg := callErrorText(t, h, 1, "profile_create", map[string]any{"dir": "../escape"}); !strings.Contains(msg, "outside") && !strings.Contains(msg, "escape") {
		t.Errorf("expected path confinement error for ../escape, got %q", msg)
	}
	if msg := callErrorText(t, h, 2, "profile_create", map[string]any{"dir": outsideDir}); msg == "" {
		t.Error("expected path confinement error for absolute outsideDir")
	}
	if msg := callErrorText(t, h, 3, "session", map[string]any{"action": "open", "id": "s2", "profile_dir": "../escape"}); msg == "" {
		t.Error("expected session open to reject ../escape profile_dir")
	}

	// Valid relative profile_dir inside ProfileRoot succeeds; exceeding MaxSessions=2 fails.
	callOKText(t, h, 4, "session", map[string]any{"action": "open", "id": "s2", "profile_dir": "shop-a"})
	if msg := callErrorText(t, h, 5, "session", map[string]any{"action": "open", "id": "s3"}); !strings.Contains(msg, "max") && !strings.Contains(msg, "limit") {
		t.Errorf("expected max sessions error for s3, got %q", msg)
	}

	// 2. N02: SSRF gaps in validateNavigationURL & lighthouse_audit
	ssrfCases := []string{
		"HTTP://127.0.0.1/",
		"http://localhost./",
		"http://foo.internal./",
		"http://0.1.2.3/",
		"http://198.18.0.1/",
		"http://[64:ff9b::127.0.0.1]/",
		"http://2130706433/",
		"http://0x7f000001/",
		"http://0177.0.0.1/",
		"http://127.1/",
		"http://100.64.0.1/",
		"http://169.254.169.254/latest/meta-data/",
	}
	for _, u := range ssrfCases {
		if err := validateNavigationURL(u, false); err == nil {
			t.Errorf("validateNavigationURL(%q, false) = nil, want error", u)
		}
	}
	if msg := callErrorText(t, h, 6, "lighthouse_audit", map[string]any{"url": "http://169.254.169.254/latest"}); msg == "" {
		t.Error("expected lighthouse_audit to block metadata IP when !AllowPrivateNet")
	}
}
