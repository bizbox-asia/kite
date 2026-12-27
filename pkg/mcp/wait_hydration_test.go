package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func waitHydrationFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/hydrate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Hydrate</title></head><body>
<div id="list"></div>
<script>
let n = 0;
const t = setInterval(() => {
  n++;
  const d = document.createElement('div');
  d.className = 'card';
  d.textContent = 'card ' + n;
  document.getElementById('list').appendChild(d);
  if (n >= 5) clearInterval(t);
}, 80);
</script>
</body></html>`)
	})
	mux.HandleFunc("/jsonld", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>JSON-LD</title></head><body>
<div id="x">loading</div>
<script>
setTimeout(() => {
  const s = document.createElement('script');
  s.type = 'application/ld+json';
  s.textContent = JSON.stringify({"@context":"https://schema.org","@type":"Product","name":"Late"});
  document.head.appendChild(s);
}, 150);
</script>
</body></html>`)
	})
	mux.HandleFunc("/no-jsonld", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>No JSON-LD</title></head><body><div>plain</div></body></html>`)
	})
	return httptest.NewServer(mux)
}

func waitErrorStructured(t *testing.T, h *harness, resp map[string]any) map[string]any {
	t.Helper()
	if !h.isError(resp) {
		t.Fatalf("wait succeeded, want error: %s", h.text(resp))
	}
	res, _ := resp["result"].(map[string]any)
	sc, ok := res["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("structuredContent = %T, want map; text=%q", res["structuredContent"], h.text(resp))
	}
	return sc
}

func TestWaitMinCountTool(t *testing.T) {
	srv := waitHydrationFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/hydrate"})

	callOKText(t, h, 2, "wait", map[string]any{"selector": ".card", "min_count": 3, "timeout_ms": 5000})
	got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "document.querySelectorAll('.card').length"})
	if got != "3" && got != "4" && got != "5" {
		t.Fatalf(".card count after min_count wait = %s, want >= 3", got)
	}

	resp := h.call(4, "wait", map[string]any{"selector": ".card", "min_count": 6, "timeout_ms": 200})
	sc := waitErrorStructured(t, h, resp)
	if sc["code"] != "timeout" {
		t.Fatalf("code = %#v, want timeout", sc["code"])
	}
}

func TestWaitHasJSONLDTool(t *testing.T) {
	srv := waitHydrationFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/jsonld"})

	callOKText(t, h, 2, "wait", map[string]any{"has_jsonld": true, "timeout_ms": 5000})
	got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "document.querySelectorAll('script[type=\"application/ld+json\"]').length"})
	if got != "1" {
		t.Fatalf("jsonld script count = %s, want 1", got)
	}

	callOKText(t, h, 4, "navigate", map[string]any{"url": srv.URL + "/no-jsonld"})
	resp := h.call(5, "wait", map[string]any{"has_jsonld": true, "timeout_ms": 200})
	sc := waitErrorStructured(t, h, resp)
	if sc["code"] != "timeout" {
		t.Fatalf("missing jsonld code = %#v, want timeout", sc["code"])
	}
}

func TestWaitMinCountRequiresSelector(t *testing.T) {
	srv := waitHydrationFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/hydrate"})

	resp := h.call(2, "wait", map[string]any{"min_count": 3, "timeout_ms": 500})
	sc := waitErrorStructured(t, h, resp)
	if sc["code"] != "invalid_arg" {
		t.Fatalf("code = %#v, want invalid_arg (%+v)", sc["code"], sc)
	}
}
