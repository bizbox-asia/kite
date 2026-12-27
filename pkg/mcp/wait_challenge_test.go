package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func waitChallengeFixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/persistent", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>Verify</title></head><body>Vui lòng xác minh bạn là người dùng thật</body></html>")
	})
	mux.HandleFunc("/cleared", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Verify</title></head><body>
<div id="gate">Vui lòng xác minh bạn là người dùng thật</div>
<script>setTimeout(() => { document.getElementById('gate').remove(); const d = document.createElement('div'); d.id = 'app'; d.textContent = 'Ready'; document.body.appendChild(d); }, 400);</script>
</body></html>`)
	})
	return httptest.NewServer(mux)
}

func TestWaitFailOnChallengeToolError(t *testing.T) {
	srv := waitChallengeFixtureServer(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/persistent"})

	res := h.call(2, "wait", map[string]any{
		"selector":          "#app",
		"fail_on_challenge": true,
		"timeout_ms":        10000,
	})
	if !h.isError(res) {
		t.Fatalf("wait succeeded, want challenge error: %s", h.text(res))
	}
	sc := diagnoseStructured(t, h, res)
	if sc["code"] != "challenge_required" {
		t.Fatalf("code = %v, want challenge_required (%+v)", sc["code"], sc)
	}
	if sc["provider"] == "" || sc["kind"] == "" {
		t.Fatalf("provider/kind missing: %+v", sc)
	}
	if _, ok := sc["hint"].(string); !ok {
		t.Fatalf("hint missing: %+v", sc)
	}
	actions, _ := sc["next_actions"].([]any)
	if len(actions) == 0 {
		t.Fatalf("next_actions missing: %+v", sc)
	}
	first, _ := actions[0].(map[string]any)
	if first["tool"] != "handoff" {
		t.Fatalf("next action = %+v, want handoff", first)
	}
}

func TestWaitTimeoutOnPersistentChallengeToolError(t *testing.T) {
	srv := waitChallengeFixtureServer(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/persistent"})

	res := h.call(2, "wait", map[string]any{"selector": "#app", "timeout_ms": 300})
	if !h.isError(res) {
		t.Fatalf("wait succeeded, want challenge error: %s", h.text(res))
	}
	sc := diagnoseStructured(t, h, res)
	if sc["code"] != "challenge_required" {
		t.Fatalf("code = %v, want challenge_required (%+v)", sc["code"], sc)
	}
	if sc["provider"] == "" || sc["kind"] == "" {
		t.Fatalf("provider/kind missing: %+v", sc)
	}
}

func TestWaitResumesAfterClearedChallengeTool(t *testing.T) {
	srv := waitChallengeFixtureServer(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/cleared"})

	res := h.call(2, "wait", map[string]any{"selector": "#app", "timeout_ms": 5000})
	if h.isError(res) {
		t.Fatalf("wait failed: %s", h.text(res))
	}
}
