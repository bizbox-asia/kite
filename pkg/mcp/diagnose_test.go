package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func diagnoseFixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	page := func(title, body string, status int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			if status != 0 {
				w.WriteHeader(status)
			}
			_, _ = fmt.Fprintf(w, "<!doctype html><html><head><title>%s</title></head><body>%s</body></html>", title, body)
		}
	}
	long := strings.Repeat("Readable article content. ", 20)
	mux.HandleFunc("/ok", page("Home", "<h1>Welcome</h1><p>"+long+"</p><a href=\"/next\">Next</a>", 0))
	mux.HandleFunc("/login", page("Sign in", `<form action="/login"><input type="email" name="email"><input type="password" name="password"><button>Sign in</button></form>`, 0))
	mux.HandleFunc("/mfa", page("Verify", `<p>Enter the verification code</p><input autocomplete="one-time-code" name="code">`, 0))
	mux.HandleFunc("/consent", page("Article", `<div id="onetrust-banner-sdk">We value your privacy</div><p>`+long+`</p>`, 0))
	mux.HandleFunc("/paywall", page("Premium", `<p>Subscribe to continue reading this article.</p><p>`+long+`</p>`, 0))
	mux.HandleFunc("/form-errors", page("Checkout", `<div role="alert">Email is invalid</div><p>`+long+`</p>`, 0))
	mux.HandleFunc("/success", page("Done", `<div class="success">Order saved</div><p>`+long+`</p>`, 0))
	mux.HandleFunc("/empty", page("Blank", "", 0))
	mux.HandleFunc("/missing", page("Not found", "Page not found", http.StatusNotFound))
	mux.HandleFunc("/limited", page("Slow down", "Too many requests", http.StatusTooManyRequests))
	mux.HandleFunc("/broken", page("Error", "Internal error", http.StatusInternalServerError))
	mux.HandleFunc("/challenge", page("Just a moment...", `<div class="cf-turnstile"></div>`, 0))
	return httptest.NewServer(mux)
}

func diagnoseStructured(t *testing.T, h *harness, resp map[string]any) map[string]any {
	t.Helper()
	res, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result: %+v", resp)
	}
	sc, ok := res["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("structuredContent = %T, want map; res=%+v text=%q", res["structuredContent"], res, h.text(resp))
	}
	return sc
}

func TestDiagnoseToolStates(t *testing.T) {
	srv := diagnoseFixtureServer(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()

	cases := []struct {
		path string
		want string
	}{
		{"/ok", "ok"},
		{"/login", "login_required"},
		{"/mfa", "mfa_required"},
		{"/consent", "consent_required"},
		{"/paywall", "paywall"},
		{"/form-errors", "form_errors"},
		{"/success", "success"},
		{"/empty", "empty"},
		{"/missing", "not_found"},
		{"/limited", "rate_limited"},
		{"/broken", "server_error"},
		{"/challenge", "challenge"},
	}
	id := 0
	for _, tc := range cases {
		t.Run(strings.TrimPrefix(tc.path, "/"), func(t *testing.T) {
			id++
			callOKText(t, h, id, "navigate", map[string]any{"url": srv.URL + tc.path})
			id++
			res := h.call(id, "diagnose", map[string]any{})
			if h.isError(res) {
				t.Fatalf("diagnose failed: %s", h.text(res))
			}
			sc := diagnoseStructured(t, h, res)
			if got := sc["state"]; got != tc.want {
				t.Fatalf("state = %v, want %s (evidence %v)", got, tc.want, sc["evidence"])
			}
			evidence, _ := sc["evidence"].([]any)
			if len(evidence) == 0 {
				t.Fatal("diagnose returned no evidence")
			}
		})
	}
}

func TestDiagnoseIncludeScreenshot(t *testing.T) {
	outDir := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: outDir})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})

	res := h.call(2, "diagnose", map[string]any{"include_screenshot": true})
	if h.isError(res) {
		t.Fatalf("diagnose failed: %s", h.text(res))
	}
	sc := diagnoseStructured(t, h, res)
	shot, _ := sc["screenshot"].(string)
	if shot == "" {
		t.Fatalf("structuredContent.screenshot missing: %+v", sc)
	}
	st, err := os.Stat(shot)
	if err != nil || st.Size() == 0 {
		t.Fatalf("screenshot %q: %v", shot, err)
	}
	if rel, err := filepath.Rel(outDir, shot); err != nil || strings.HasPrefix(rel, "..") {
		t.Fatalf("screenshot %q is outside output dir %q (rel %q, err %v)", shot, outDir, rel, err)
	}
}
