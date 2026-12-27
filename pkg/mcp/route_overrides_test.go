package mcp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newRouteOverrideFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Routes</title></head><body><h1>Routes</h1></body></html>`)
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"method": r.Method,
			"header": r.Header.Get("X-Kite"),
			"body":   string(body),
		})
	})
	mux.HandleFunc("/one", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("real-one"))
	})
	mux.HandleFunc("/two", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("real-two"))
	})
	return httptest.NewServer(mux)
}

func routeResultID(t *testing.T, h *harness, resp map[string]any) string {
	t.Helper()
	if h.isError(resp) {
		t.Fatalf("route failed: %s", h.text(resp))
	}
	res, _ := resp["result"].(map[string]any)
	sc, ok := res["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("route structuredContent = %T, want map", res["structuredContent"])
	}
	id, _ := sc["id"].(string)
	if id == "" {
		t.Fatalf("route structuredContent missing id: %+v", sc)
	}
	return id
}

func TestRouteContinueOverridesTool(t *testing.T) {
	srv := newRouteOverrideFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/"})
	callOKText(t, h, 2, "route", map[string]any{
		"pattern":            "*/echo",
		"action":             "continue",
		"method":             "POST",
		"continue_headers":   map[string]any{"X-Kite": "1", "X-Overridden": "yes"},
		"continue_post_data": "overridden-body",
	})

	got := callOKText(t, h, 3, "evaluate", map[string]any{
		"script": `fetch('/echo', {method:'POST', headers:{'Content-Type':'text/plain'}, body:'original'}).then(r => r.text())`,
	})
	if !strings.Contains(got, `"body":"overridden-body"`) || !strings.Contains(got, `"header":"1"`) || !strings.Contains(got, `"method":"POST"`) {
		t.Fatalf("continue override response = %q", got)
	}
}

func TestRouteBodyBase64Tool(t *testing.T) {
	srv := newRouteOverrideFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/"})

	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01, 0xfe, 0xff}
	encoded := base64.StdEncoding.EncodeToString(png)
	callOKText(t, h, 2, "route", map[string]any{
		"pattern":      "*/pixel.png",
		"content_type": "image/png",
		"body_base64":  encoded,
	})
	got := callOKText(t, h, 3, "evaluate", map[string]any{
		"script": `fetch('/pixel.png').then(r => r.arrayBuffer()).then(b => { const a = new Uint8Array(b); let s = ''; for (const x of a) s += String.fromCharCode(x); return btoa(s); })`,
	})
	if got != encoded {
		t.Fatalf("fulfilled base64 body = %q, want %q", got, encoded)
	}

	// bool flag variant: body + body_base64:true
	callOKText(t, h, 4, "route", map[string]any{
		"pattern":     "*/flag.png",
		"body":        encoded,
		"body_base64": true,
	})
	got = callOKText(t, h, 5, "evaluate", map[string]any{
		"script": `fetch('/flag.png').then(r => r.arrayBuffer()).then(b => { const a = new Uint8Array(b); let s = ''; for (const x of a) s += String.fromCharCode(x); return btoa(s); })`,
	})
	if got != encoded {
		t.Fatalf("fulfilled bool base64 body = %q, want %q", got, encoded)
	}
}

func TestRouteIDListAndUnrouteByID(t *testing.T) {
	srv := newRouteOverrideFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/"})

	id1 := routeResultID(t, h, h.call(2, "route", map[string]any{"pattern": "*/one", "body": "mocked-one"}))
	id2 := routeResultID(t, h, h.call(3, "route", map[string]any{"pattern": "*/two", "body": "mocked-two"}))
	if id1 == id2 {
		t.Fatalf("route ids collision: %q", id1)
	}

	listRaw := callOKText(t, h, 4, "list_routes", map[string]any{})
	var routes []map[string]any
	if err := json.Unmarshal([]byte(listRaw), &routes); err != nil {
		t.Fatalf("list_routes invalid JSON: %v (%q)", err, listRaw)
	}
	seen := map[string]bool{}
	for _, r := range routes {
		if id, _ := r["id"].(string); id != "" {
			seen[id] = true
		}
	}
	if !seen[id1] || !seen[id2] {
		t.Fatalf("list_routes missing ids %q/%q: %s", id1, id2, listRaw)
	}

	callOKText(t, h, 5, "unroute", map[string]any{"id": id1})
	listRaw = callOKText(t, h, 6, "list_routes", map[string]any{})
	routes = nil
	if err := json.Unmarshal([]byte(listRaw), &routes); err != nil {
		t.Fatalf("list_routes after unroute invalid JSON: %v (%q)", err, listRaw)
	}
	if len(routes) != 1 {
		t.Fatalf("routes after unroute by id = %d, want 1 (%s)", len(routes), listRaw)
	}
	if id, _ := routes[0]["id"].(string); id != id2 {
		t.Fatalf("remaining route id = %q, want %q", id, id2)
	}

	one := callOKText(t, h, 7, "evaluate", map[string]any{"script": `fetch('/one').then(r => r.text())`})
	if one != "real-one" {
		t.Fatalf("fetch /one after unroute = %q, want real-one", one)
	}
	two := callOKText(t, h, 8, "evaluate", map[string]any{"script": `fetch('/two').then(r => r.text())`})
	if two != "mocked-two" {
		t.Fatalf("fetch /two after unroute = %q, want mocked-two", two)
	}
}
