package mcp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionListInstalledProfiles(t *testing.T) {
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()

	res := h.call(1, "session", map[string]any{"action": "list_installed_profiles"})
	if h.isError(res) {
		t.Fatalf("list_installed_profiles failed: %s", h.text(res))
	}
	sc, _ := res["result"].(map[string]any)["structuredContent"].(map[string]any)
	if _, ok := sc["count"]; !ok {
		t.Fatalf("expected count in structuredContent, got %#v", sc)
	}
}

func TestSessionOpenWithProfileDirectoryAndClone(t *testing.T) {
	outDir := t.TempDir()
	profRoot := filepath.Join(outDir, "profiles")
	srcRoot := filepath.Join(profRoot, "browser-copy")
	if err := os.MkdirAll(filepath.Join(srcRoot, "Profile 1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcRoot, "Local State"), []byte(`{"profile":{"info_cache":{"Profile 1":{"name":"Work"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcRoot, "Profile 1", "Preferences"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Cloned Session</title></head><body>ok</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: outDir, ProfileRoot: profRoot})
	h.initialize()

	openRes := h.call(1, "session", map[string]any{
		"action":            "open",
		"id":                "cloned",
		"profile_dir":       "browser-copy",
		"profile_directory": "Profile 1",
		"clone_profile":     true,
	})
	if h.isError(openRes) {
		t.Fatalf("session open failed: %s", h.text(openRes))
	}

	navRes := h.call(2, "navigate", map[string]any{"url": srv.URL})
	if h.isError(navRes) {
		t.Fatalf("navigate in cloned profile failed: %s", h.text(navRes))
	}

	badRes := h.call(3, "session", map[string]any{
		"action":            "open",
		"id":                "bad",
		"profile_dir":       "browser-copy",
		"installed_browser": "chrome",
	})
	if !h.isError(badRes) {
		t.Fatalf("expected error when passing both profile_dir and installed_browser")
	}
}
