package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newHandoffFixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>Handoff</title></head><body>%s</body></html>", body)
		}
	}
	mux.HandleFunc("/gate", page(`<div id="gate">Complete verification</div><script>
setTimeout(() => { const g = document.getElementById('gate'); if (g) g.remove(); document.body.insertAdjacentHTML('beforeend', '<div id="dashboard">Welcome to dashboard</div>'); }, 200);
</script>`))
	mux.HandleFunc("/never", page(`<div id="gate">Still blocked</div>`))
	mux.HandleFunc("/challenge", page(`<div class="cf-turnstile"></div><script>
setTimeout(() => { const el = document.querySelector('.cf-turnstile'); if (el) el.remove(); }, 200);
</script>`))
	return httptest.NewServer(mux)
}

func TestHandoffToolResumedAndTimeout(t *testing.T) {
	srv := newHandoffFixtureServer(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/gate"})
	callOKText(t, h, 2, "handoff", map[string]any{
		"timeout_ms": 5000,
		"poll_ms":    20,
		"resume_on": map[string]any{
			"url_glob":      "/gate*",
			"selector_gone": "#gate",
			"text":          "Welcome to dashboard",
		},
	})
	// Read structuredContent through a new call? Verify via evaluate state after resume.
	got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "document.body.innerText.includes('Welcome to dashboard')"})
	if got != "true" {
		t.Fatalf("page after handoff = %q, want dashboard text", got)
	}

	callOKText(t, h, 4, "navigate", map[string]any{"url": srv.URL + "/never"})
	resp := h.call(5, "handoff", map[string]any{
		"timeout_ms": 220,
		"poll_ms":    20,
		"resume_on":  map[string]any{"selector_gone": "#gate"},
	})
	if h.isError(resp) {
		t.Fatalf("handoff timeout returned tool error: %s", h.text(resp))
	}
	out := extractResultJSON(t, h, resp)
	if out["status"] != "timeout" || out["matched"] != false {
		t.Fatalf("timeout handoff result = %+v", out)
	}
}

func TestHandoffToolResumeResultShape(t *testing.T) {
	srv := newHandoffFixtureServer(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/gate"})
	resp := h.call(2, "handoff", map[string]any{
		"timeout_ms": 5000,
		"poll_ms":    20,
		"resume_on":  map[string]any{"selector_gone": "#gate"},
	})
	if h.isError(resp) {
		t.Fatalf("handoff failed: %s", h.text(resp))
	}
	out := extractResultJSON(t, h, resp)
	if out["status"] != "resumed" || out["matched"] != true {
		t.Fatalf("handoff result = %+v, want resumed matched", out)
	}
	if url, _ := out["url"].(string); !strings.Contains(url, "/gate") {
		t.Fatalf("handoff url = %q, want /gate", url)
	}
	if _, ok := out["elapsed_ms"]; !ok {
		t.Fatalf("handoff result missing elapsed_ms: %+v", out)
	}
	if _, ok := out["challenge_before"]; !ok {
		t.Fatalf("handoff result missing challenge_before key: %+v", out)
	}
}

func TestHandoffToolAutoDetectChallenge(t *testing.T) {
	srv := newHandoffFixtureServer(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/challenge"})
	resp := h.call(2, "handoff", map[string]any{
		"timeout_ms":            5000,
		"poll_ms":               20,
		"auto_detect_challenge": true,
	})
	if h.isError(resp) {
		t.Fatalf("handoff failed: %s", h.text(resp))
	}
	out := extractResultJSON(t, h, resp)
	if out["status"] != "resumed" || out["matched"] != true {
		t.Fatalf("handoff result = %+v, want resumed", out)
	}
	cb, _ := out["challenge_before"].(map[string]any)
	if cb == nil || cb["detected"] != true || cb["provider"] != "cloudflare-turnstile" {
		t.Fatalf("challenge_before = %+v, want detected cloudflare-turnstile", out["challenge_before"])
	}
}

func TestHandoffToolHeadlessReturnsTypedError(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir(), Headless: true, Stderr: io.Discard})
	params, _ := json.Marshal(map[string]any{
		"name":      "handoff",
		"arguments": map[string]any{"timeout_ms": 600000},
	})
	resp := s.handle(context.Background(), request{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "tools/call", Params: params})
	if resp == nil || resp.Error != nil {
		t.Fatalf("handoff rpc error: %+v", resp)
	}
	tr, ok := resp.Result.(ToolResult)
	if !ok || !tr.IsError {
		t.Fatalf("handoff headless result = %+v, want tool error", resp.Result)
	}
	sc, _ := tr.StructuredContent.(map[string]any)
	if sc["code"] != "headful_required" {
		t.Fatalf("headless code = %#v, want headful_required (%+v)", sc["code"], sc)
	}
	if hint, _ := sc["hint"].(string); !strings.Contains(strings.ToLower(hint), "headless") {
		t.Fatalf("headless hint = %q", hint)
	}
}
