package mcp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExpectTimeoutMsPollsUntilCondition(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div id="out">pending</div>
<script>setTimeout(() => { document.getElementById('out').textContent = 'done'; }, 400);</script></body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir(), AllowPrivateNet: true})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	if res := h.call(2, "expect", map[string]any{"text": "done", "timeout_ms": 50}); !h.isError(res) {
		t.Fatalf("expect with 50ms timeout should fail while text is pending: %s", h.text(res))
	}
	if res := h.call(3, "expect", map[string]any{"text": "done", "timeout_ms": 3000}); h.isError(res) {
		t.Fatalf("expect with 3000ms timeout should pass: %s", h.text(res))
	}
}
