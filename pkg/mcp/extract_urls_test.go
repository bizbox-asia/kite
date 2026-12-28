package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func multiURLFixture(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	started := 0
	both := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/good", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body>
<div class="card"><h1>Alpha</h1><span class="price">$10.00</span></div>
<div class="card"><h1>Beta</h1><span class="price">$20.00</span></div>
</body></html>`)
	})
	mux.HandleFunc("/notfound", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(3000 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body><div class="card"><h1>Slow</h1></div></body></html>`)
	})
	for i := 1; i <= 2; i++ {
		idx := i
		mux.HandleFunc(fmt.Sprintf("/c%d", idx), func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			started++
			if started == 2 {
				close(both)
			}
			mu.Unlock()
			select {
			case <-both:
			case <-time.After(3 * time.Second):
			case <-r.Context().Done():
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, `<!doctype html><html><body><div class="card"><h1>Parallel %d</h1></div></body></html>`, idx)
		})
	}
	mux.HandleFunc("/p1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body><div class="card"><h1>Page 1</h1></div><a rel="next" href="/p1/2">Next</a></body></html>`)
	})
	mux.HandleFunc("/p1/2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body><div class="card"><h1>Page 2</h1></div></body></html>`)
	})
	return httptest.NewServer(mux)
}

func multiURLExtractSC(t *testing.T, h *harness, resp map[string]any) map[string]any {
	t.Helper()
	if h.isError(resp) {
		t.Fatalf("multi-url extract failed: %s", h.text(resp))
	}
	resMap, _ := resp["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc == nil {
		t.Fatalf("multi-url extract missing structuredContent: %s", h.text(resp))
	}
	return sc
}

func TestExtractMultiURLIsolatesPerURLErrors(t *testing.T) {
	srv := multiURLFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	sc := multiURLExtractSC(t, h, h.call(1, "extract", map[string]any{
		"urls":               []any{srv.URL + "/good", srv.URL + "/notfound", srv.URL + "/slow"},
		"url_concurrency":    1,
		"per_url_timeout_ms": 2000,
		"fail_fast":          false,
		"mode":               "schema",
		"selector":           ".card",
		"fields": map[string]any{
			"title": map[string]any{"selector": "h1"},
			"price": map[string]any{"selector": ".price", "type": "money"},
		},
	}))
	items, _ := sc["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2 from good URL (%+v)", len(items), sc)
	}
	goodURL := srv.URL + "/good"
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		if item["_url"] != goodURL {
			t.Fatalf("item _url = %v, want %s (%+v)", item["_url"], goodURL, item)
		}
	}
	errs, _ := sc["errors"].([]any)
	if len(errs) != 2 {
		t.Fatalf("errors = %+v, want 2", sc["errors"])
	}
	codes := map[string]bool{}
	for _, raw := range errs {
		e, _ := raw.(map[string]any)
		code, _ := e["code"].(string)
		codes[code] = true
		if u, _ := e["url"].(string); u == "" || (u != srv.URL+"/notfound" && u != srv.URL+"/slow") {
			t.Fatalf("error url = %q", u)
		}
		if msg, _ := e["message"].(string); msg == "" {
			t.Fatalf("error missing message: %+v", e)
		}
	}
	if !codes["not_found"] || !codes["timeout"] {
		t.Fatalf("error codes = %v, want not_found and timeout (%+v)", codes, errs)
	}
	if sc["pages_fetched"] != float64(1) {
		t.Fatalf("pages_fetched = %v, want 1", sc["pages_fetched"])
	}
}

func TestExtractMultiURLFailFastReturnsTypedError(t *testing.T) {
	srv := multiURLFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	resp := h.call(1, "extract", map[string]any{
		"urls":      []any{srv.URL + "/notfound", srv.URL + "/good"},
		"fail_fast": true,
		"mode":      "schema",
		"selector":  ".card",
		"fields":    map[string]any{"title": map[string]any{"selector": "h1"}},
	})
	if !h.isError(resp) {
		t.Fatalf("fail_fast succeeded, want error: %s", h.text(resp))
	}
	sc := diagnoseStructured(t, h, resp)
	if sc["code"] != "not_found" {
		t.Fatalf("fail_fast code = %v, want not_found (%+v)", sc["code"], sc)
	}
}

func TestExtractMultiURLConcurrencyAndPaginationCompose(t *testing.T) {
	srv := multiURLFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	sc := multiURLExtractSC(t, h, h.call(1, "extract", map[string]any{
		"urls":               []any{srv.URL + "/c1", srv.URL + "/c2"},
		"url_concurrency":    2,
		"per_url_timeout_ms": 5000,
		"mode":               "schema",
		"selector":           ".card",
		"fields":             map[string]any{"title": map[string]any{"selector": "h1"}},
	}))
	items, _ := sc["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("parallel items = %d, want 2 (%+v)", len(items), sc)
	}

	sc = multiURLExtractSC(t, h, h.call(2, "extract", map[string]any{
		"urls":     []any{srv.URL + "/p1"},
		"mode":     "schema",
		"selector": ".card",
		"fields":   map[string]any{"title": map[string]any{"selector": "h1"}},
		"pagination": map[string]any{
			"rel_next":  true,
			"max_pages": 2,
		},
	}))
	items, _ = sc["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("paginated per-url items = %d, want 2 (%+v)", len(items), sc)
	}
	if sc["pages_fetched"] != float64(2) {
		t.Fatalf("paginated pages_fetched = %v, want 2", sc["pages_fetched"])
	}
}
