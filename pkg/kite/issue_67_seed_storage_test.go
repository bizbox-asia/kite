package kite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeSeedStateFile(t *testing.T, origins ...OriginStorage) string {
	t.Helper()
	data, err := json.Marshal(StorageState{Version: 1, Origins: origins})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newOtherOriginServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><body><h1>other</h1></body></html>"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func waitSeedsFlushed(t *testing.T, p *Page) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for p.hasStorageSeeds() && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if p.hasStorageSeeds() {
		t.Fatal("seed script was not removed after the first document load")
	}
}

// TestIssue67SeedStorageIsOneShot verifies that LoadState's init script is
// removed via Page.removeScriptToEvaluateOnNewDocument after the first document
// load and does not overwrite later storage changes.
func TestIssue67SeedStorageIsOneShot(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	other := newOtherOriginServer(t)

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	statePath := writeSeedStateFile(t, OriginStorage{
		Origin:         other.URL,
		LocalStorage:   map[string]string{"seedKey": "seeded"},
		SessionStorage: map[string]string{"sessKey": "seeded"},
	})
	if err := p.LoadState(ctx, statePath); err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if !p.hasStorageSeeds() {
		t.Fatal("LoadState did not register a pending seed script")
	}

	if err := p.Navigate(ctx, other.URL+"/page1"); err != nil {
		t.Fatalf("navigate page1: %v", err)
	}
	waitSeedsFlushed(t, p)

	v, err := p.Eval(ctx, "JSON.stringify([localStorage.getItem('seedKey'), sessionStorage.getItem('sessKey')])")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != `["seeded","seeded"]` {
		t.Fatalf("seeded storage = %s, want [\"seeded\",\"seeded\"]", v.String())
	}

	// Change storage, then navigate within the same origin: the seed script
	// must not run again and overwrite the change.
	if _, err := p.Eval(ctx, "localStorage.setItem('seedKey','changed'); sessionStorage.setItem('sessKey','changed'); true"); err != nil {
		t.Fatal(err)
	}
	if err := p.Navigate(ctx, other.URL+"/page2"); err != nil {
		t.Fatalf("navigate page2: %v", err)
	}
	v, err = p.Eval(ctx, "JSON.stringify([localStorage.getItem('seedKey'), sessionStorage.getItem('sessKey')])")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != `["changed","changed"]` {
		t.Fatalf("storage after second navigation = %s, want [\"changed\",\"changed\"] (seed re-ran)", v.String())
	}
}

// TestIssue67SeedStorageOneShotOnJSNavigation verifies removal also happens
// when the navigation is triggered from page JavaScript (event-driven path).
func TestIssue67SeedStorageOneShotOnJSNavigation(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	other := newOtherOriginServer(t)

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	statePath := writeSeedStateFile(t, OriginStorage{
		Origin:       other.URL,
		LocalStorage: map[string]string{"seedKey": "seeded"},
	})
	if err := p.LoadState(ctx, statePath); err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if _, err := p.Eval(ctx, `(u) => { location.href = u; return true; }`, other.URL+"/js-nav"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for p.hasStorageSeeds() && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if p.hasStorageSeeds() {
		t.Fatal("seed script was not removed after a JS-triggered navigation")
	}
	v, err := p.Eval(ctx, "localStorage.getItem('seedKey')")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "seeded" {
		t.Fatalf("localStorage seedKey = %q, want seeded", v.String())
	}
}
