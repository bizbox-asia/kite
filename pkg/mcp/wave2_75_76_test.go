package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
