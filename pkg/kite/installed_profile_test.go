package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLaunchWithProfileDirectoryAndClone(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser launch in -short mode")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Profile OK</title></head><body><script>localStorage.setItem('k','from-kite');</script></body></html>`))
	}))
	defer srv.Close()

	srcRoot := t.TempDir()
	profSub := filepath.Join(srcRoot, "Profile 1")
	if err := os.MkdirAll(profSub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcRoot, "Local State"), []byte(`{"profile":{"info_cache":{"Profile 1":{"name":"Work"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profSub, "Preferences"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Simulate an active lock in source profile to verify CloneProfile bypasses it
	if err := os.WriteFile(filepath.Join(srcRoot, "SingletonLock"), []byte("locked"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx,
		WithHeadless(true),
		WithNoSandbox(true),
		WithUserDataDir(srcRoot),
		WithProfileDirectory("Profile 1"),
		WithCloneProfile(true),
	)
	if err != nil {
		t.Fatalf("Launch with cloned Profile 1 failed: %v", err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, `document.title`)
	if err != nil || v.String() != "Profile OK" {
		t.Fatalf("unexpected title: v=%q err=%v", v.String(), err)
	}
	// Source profile must not have kite-profile.json written into it when cloned
	if _, err := os.Stat(filepath.Join(srcRoot, "kite-profile.json")); !os.IsNotExist(err) {
		t.Fatalf("expected source profile untouched, got err=%v", err)
	}
}

func TestLaunchWithProfileDirectory_DirectNoKiteProfileJSON(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser launch in -short mode")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Direct Profile OK</title></head><body>ok</body></html>`))
	}))
	defer srv.Close()

	srcRoot := t.TempDir()
	profSub := filepath.Join(srcRoot, "Profile 1")
	if err := os.MkdirAll(profSub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profSub, "Preferences"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx,
		WithHeadless(true),
		WithNoSandbox(true),
		WithUserDataDir(srcRoot),
		WithProfileDirectory("Profile 1"),
	)
	if err != nil {
		t.Fatalf("direct Launch with ProfileDirectory failed without kite-profile.json: %v", err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, `document.title`)
	if err != nil || v.String() != "Direct Profile OK" {
		t.Fatalf("unexpected title: v=%q err=%v", v.String(), err)
	}
}

func TestWithInstalledProfile_UnknownErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := Launch(ctx, WithHeadless(true), WithInstalledProfile("nonexistent-browser-xyz", "Profile 999"))
	if err == nil {
		t.Fatal("expected error for unknown installed browser/profile")
	}
}
