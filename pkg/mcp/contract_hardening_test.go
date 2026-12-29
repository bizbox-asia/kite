package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestRedactionAcrossEvalBatchProfileTabsAndBinaryBody(t *testing.T) {
	// 1. redactNetworkEntry preserves binary PNG bytes
	pngBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0xff, 't', 'o', 'k', 'e', 'n', '='}
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	redacted := redactNetworkEntry(kite.NetworkEntry{
		URL:        "https://example.com/img.png",
		MimeType:   "image/png",
		BodyBase64: true,
		Body:       b64,
	})
	if redacted.Body != b64 {
		t.Fatalf("binary image/png body corrupted: got %q want %q", redacted.Body, b64)
	}

	// 2. profile_show / profile_list / profile_export redact proxy credentials and headers
	profRoot := t.TempDir()
	outDir := t.TempDir()
	profDir := filepath.Join(profRoot, "p1")
	if err := os.MkdirAll(profDir, 0o700); err != nil {
		t.Fatal(err)
	}
	idJSON, _ := json.Marshal(kite.ProfileIdentity{
		Version:   1,
		ProfileID: "p1",
		Proxy:     "http://alice:supersecret@proxy.example.com:8080",
		Headers:   map[string]string{"Authorization": "Bearer topsecret"},
	})
	if err := os.WriteFile(filepath.Join(profDir, "kite-profile.json"), idJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	h, _ := newHarnessWith(t, Options{
		OutputDir:   outDir,
		ProfileRoot: profRoot,
	})
	h.initialize()

	ps := h.call(1, "profile_show", map[string]any{"dir": "p1"})
	if h.isError(ps) || strings.Contains(h.text(ps), "supersecret") || strings.Contains(h.text(ps), "topsecret") {
		t.Fatalf("profile_show leaked secrets: %s", h.text(ps))
	}
	pl := h.call(2, "profile_list", map[string]any{"root": "."})
	if h.isError(pl) || strings.Contains(h.text(pl), "supersecret") {
		t.Fatalf("profile_list leaked proxy credentials: %s", h.text(pl))
	}

	// 3. evaluate_batch scrubs error text
	eb := h.call(3, "evaluate_batch", map[string]any{
		"scripts": []any{`() => { throw new Error("http://bob:hunter2@x.test"); }`},
	})
	if h.isError(eb) || strings.Contains(h.text(eb), "hunter2") {
		t.Fatalf("evaluate_batch leaked error secret: %s", h.text(eb))
	}
}

func TestValidateNavigationRedirectsUsesGET(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		http.Redirect(w, r, "http://127.0.0.1:9999/internal", http.StatusFound)
	}))
	defer srv.Close()

	if err := validateNavigationRedirects(context.Background(), srv.URL, false); err == nil {
		t.Fatalf("expected GET redirect to 127.0.0.1 to be blocked even when HEAD returns 405")
	}
}

func TestValidateNavigationRedirectsFailsClosedOnDNSError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://nonexistent-kite-ssrf-check.invalid/", http.StatusFound)
	}))
	defer srv.Close()

	if err := validateNavigationRedirects(context.Background(), srv.URL, false); err == nil {
		t.Fatalf("expected redirect to unresolvable host to fail closed")
	}
}

func TestActExpectContractsNestedSchemaAndPermissions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<input id="inp" value="abc" />
<button id="btn" onclick="document.getElementById('inp').value=''">Clear</button>
<div style="position:relative">
  <button id="occ" onclick="document.getElementById('inp').value='forced'">Occ</button>
  <div style="position:absolute;inset:0;background:rgba(0,0,0,0.1)"></div>
</div>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL})
	h.call(2, "snapshot", map[string]any{})

	// 1. Nested typo rejected by validateNestedObject
	badTypo := h.call(3, "act", map[string]any{
		"action": "click",
		"ref":    "e2",
		"expect": map[string]any{"selctor": "#inp"},
	})
	if !h.isError(badTypo) || !strings.Contains(h.text(badTypo), "selector") {
		t.Fatalf("expected typo error suggesting selector, got: %s", h.text(badTypo))
	}

	// 2. expect with count: 0 passes when selector is absent
	c0 := h.call(4, "act", map[string]any{
		"action": "click",
		"ref":    "e2",
		"expect": map[string]any{"selector": ".nonexistent", "count": 0},
	})
	if h.isError(c0) {
		t.Fatalf("expected count:0 to pass, got: %s", h.text(c0))
	}

	// 3. expect with value: "" checks empty value (and passes after #btn cleared #inp)
	ev := h.call(5, "expect", map[string]any{
		"ref":   "e1",
		"value": "",
	})
	if h.isError(ev) {
		t.Fatalf("expected empty value check to pass, got: %s", h.text(ev))
	}

	// 4. act force: false fails with obscured, force: true skips occlusion hit-test
	noForce := h.call(6, "act", map[string]any{
		"action": "click",
		"ref":    "e3",
		"force":  false,
	})
	if !h.isError(noForce) {
		t.Fatalf("expected occluded click with force:false to fail")
	}
	fc := h.call(7, "act", map[string]any{
		"action": "click",
		"ref":    "e3",
		"force":  true,
	})
	if h.isError(fc) {
		t.Fatalf("expected act force:true to succeed, got: %s", h.text(fc))
	}

	// 5. permissions JSON-encoded string decodes properly
	pm := h.call(8, "permissions", map[string]any{
		"action":      "grant",
		"permissions": `["geolocation"]`,
	})
	if h.isError(pm) {
		t.Fatalf("permissions JSON string failed: %s", h.text(pm))
	}
}

func TestSessionOpenValidationInAttachMode(t *testing.T) {
	s := New(Options{CDPEndpoint: "ws://127.0.0.1:9222/devtools/browser/1"})
	res := s.sessionTool(context.Background(), map[string]any{
		"action":      "open",
		"id":          "s1",
		"profile_dir": t.TempDir(),
	})
	if !res.IsError {
		t.Fatalf("expected invalid_arg when opening session with profile_dir in attach mode")
	}
}

func TestBatchToolAndActTokenControls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<input id="u" /><input id="p" />
<button id="go" onclick="document.getElementById('out').textContent=document.getElementById('u').value">Go</button>
<div id="out"></div>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()

	bRes := h.call(1, "batch", map[string]any{
		"steps": []any{
			map[string]any{"tool": "navigate", "args": map[string]any{"url": srv.URL}},
			map[string]any{"tool": "fill", "args": map[string]any{"selector": "#u", "value": "alice"}},
			map[string]any{"tool": "click", "args": map[string]any{"selector": "#go"}},
			map[string]any{"tool": "expect", "args": map[string]any{"selector": "#out", "text": "alice"}},
		},
		"snapshot_mode": "compact",
	})
	if h.isError(bRes) {
		t.Fatalf("batch failed: %s", h.text(bRes))
	}
	sc, _ := bRes["result"].(map[string]any)["structuredContent"].(map[string]any)
	steps, _ := sc["steps"].([]any)
	if len(steps) != 4 {
		t.Fatalf("expected 4 step results, got %#v", sc)
	}

	// Disallowed step rejected immediately
	bad := h.call(2, "batch", map[string]any{
		"steps": []any{map[string]any{"tool": "session", "args": map[string]any{"action": "list"}}},
	})
	if !h.isError(bad) {
		t.Fatalf("expected disallowed tool in batch to fail")
	}

	// act with selector fallback + snapshot_mode=diff
	aRes := h.call(3, "act", map[string]any{
		"action":        "fill",
		"selector":      "#p",
		"value":         "pw",
		"snapshot_mode": "diff",
	})
	if h.isError(aRes) {
		t.Fatalf("act with selector fallback failed: %s", h.text(aRes))
	}
}

func TestConsoleAndNetworkClearDoNotCrossClear(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			_, _ = w.Write([]byte("pong"))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><script>console.log("hello-c"); fetch('/ping');</script></body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL})

	// Clear console -> network entries must remain
	c1 := h.call(2, "list_console_messages", map[string]any{"clear": true})
	if h.isError(c1) || !strings.Contains(h.text(c1), "hello-c") {
		t.Fatalf("c1=%s", h.text(c1))
	}
	var cObj map[string]any
	if err := json.Unmarshal([]byte(h.text(c1)), &cObj); err != nil || cObj["seq"] == nil {
		t.Fatalf("expected seq in consoleResult, got %s", h.text(c1))
	}

	n1 := h.call(3, "list_network_requests", map[string]any{"clear": true})
	if h.isError(n1) || !strings.Contains(h.text(n1), "/ping") {
		t.Fatalf("network entries wiped by console clear! n1=%s", h.text(n1))
	}
}
