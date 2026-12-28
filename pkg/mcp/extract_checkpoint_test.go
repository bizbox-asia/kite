package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func crawlPaginationFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	for i := 1; i <= 6; i++ {
		idx := i
		mux.HandleFunc(fmt.Sprintf("/p/%d", idx), func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			next := ""
			if idx < 6 {
				next = fmt.Sprintf(`<a rel="next" href="/p/%d">Next</a>`, idx+1)
			}
			_, _ = fmt.Fprintf(w, `<!doctype html><html><body>
<div class="row"><span class="n">Name %d</span><span class="u">https://shop.test/item/%d</span></div>%s</body></html>`, idx, idx, next)
		})
	}
	mux.HandleFunc("/e/1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div class="row"><span class="n">Name 1</span><span class="u">https://shop.test/item/1</span></div><a rel="next" href="/e/2">Next</a></body></html>`))
	})
	mux.HandleFunc("/e/2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`<!doctype html><html><body><h1>Not found</h1><a rel="next" href="/e/3">Next</a></body></html>`))
	})
	mux.HandleFunc("/e/3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div class="row"><span class="n">Name 3</span><span class="u">https://shop.test/item/3</span></div><a rel="next" href="/e/4">Next</a></body></html>`))
	})
	mux.HandleFunc("/e/4", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div class="row"><span class="n">Name 4</span><span class="u">https://shop.test/item/4</span></div></body></html>`))
	})
	mux.HandleFunc("/click", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div id="list"><div class="row"><span class="n">Click 1</span></div></div>
<button id="next">Next</button>
<script>
let page = 1;
document.getElementById('next').addEventListener('click', () => {
  page++;
  if (page > 3) { document.getElementById('next').disabled = true; return; }
  document.getElementById('list').innerHTML = '<div class="row"><span class="n">Click ' + page + '</span></div>';
});
</script></body></html>`))
	})
	return httptest.NewServer(mux)
}

func crawlExtractArgs(base string, maxPages int) map[string]any {
	return map[string]any{
		"mode":      "schema",
		"selector":  ".row",
		"fields":    map[string]any{"name": map[string]any{"selector": ".n"}, "url": map[string]any{"selector": ".u"}},
		"dedupe_by": []any{"url"},
		"stream_to": "crawl/items.jsonl",
		"pagination": map[string]any{
			"rel_next":   true,
			"max_pages":  maxPages,
			"checkpoint": map[string]any{"path": "crawl/checkpoint.json", "resume": true},
		},
	}
}

func extractSC(t *testing.T, h *harness, resp map[string]any) map[string]any {
	t.Helper()
	if h.isError(resp) {
		t.Fatalf("extract failed: %s", h.text(resp))
	}
	resMap, _ := resp["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc == nil {
		t.Fatalf("extract missing structuredContent: %s", h.text(resp))
	}
	return sc
}

func TestExtractCheckpointResumeAndStreamAppend(t *testing.T) {
	srv := crawlPaginationFixture(t)
	defer srv.Close()
	outDir := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: outDir})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/p/1"})

	first := extractSC(t, h, h.call(2, "extract", crawlExtractArgs(srv.URL, 2)))
	if first["next_url"] != srv.URL+"/p/3" {
		t.Fatalf("first next_url = %v, want %s/p/3 (%+v)", first["next_url"], srv.URL, first)
	}
	items1, _ := first["items"].([]any)
	if len(items1) != 2 {
		t.Fatalf("first items = %d, want 2 (%+v)", len(items1), first)
	}

	streamPath := filepath.Join(outDir, "crawl", "items.jsonl")
	data, err := os.ReadFile(streamPath)
	if err != nil {
		t.Fatalf("stream file missing: %v", err)
	}
	if lines := nonEmptyLines(string(data)); len(lines) != 2 {
		t.Fatalf("stream lines after first call = %d, want 2 (%q)", len(lines), data)
	}

	cpPath := filepath.Join(outDir, "crawl", "checkpoint.json")
	cpRaw, err := os.ReadFile(cpPath)
	if err != nil {
		t.Fatalf("checkpoint missing: %v", err)
	}
	var cp map[string]any
	if err := json.Unmarshal(cpRaw, &cp); err != nil {
		t.Fatalf("checkpoint is not JSON: %v (%s)", err, cpRaw)
	}
	if cp["cursor"] != srv.URL+"/p/3" || cp["page"] != float64(2) || cp["lines"] != float64(2) {
		t.Fatalf("checkpoint = %+v, want cursor=page3 page=2 lines=2", cp)
	}
	if seen, _ := cp["seen_hashes"].([]any); len(seen) != 2 {
		t.Fatalf("checkpoint seen_hashes = %+v, want 2", cp["seen_hashes"])
	}

	second := extractSC(t, h, h.call(3, "extract", crawlExtractArgs(srv.URL, 2)))
	if second["resumed_from"] != srv.URL+"/p/3" {
		t.Fatalf("second resumed_from = %v, want %s/p/3 (%+v)", second["resumed_from"], srv.URL, second)
	}
	items2, _ := second["items"].([]any)
	if len(items2) != 2 {
		t.Fatalf("second items = %d, want 2 (%+v)", len(items2), second)
	}
	// Second call visits pages 3 and 4, so it must leave a next_url to page 5.
	if second["next_url"] != srv.URL+"/p/5" {
		t.Fatalf("second next_url = %v, want %s/p/5", second["next_url"], srv.URL)
	}

	data, err = os.ReadFile(streamPath)
	if err != nil {
		t.Fatalf("stream file after resume missing: %v", err)
	}
	lines := nonEmptyLines(string(data))
	if len(lines) != 4 {
		t.Fatalf("stream lines after resume = %d, want 4 (%q)", len(lines), data)
	}
	seenNames := map[string]bool{}
	for _, line := range lines {
		var item map[string]any
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			t.Fatalf("bad stream line %q: %v", line, err)
		}
		name, _ := item["name"].(string)
		if seenNames[name] {
			t.Fatalf("duplicate streamed item %q in %q", name, data)
		}
		seenNames[name] = true
	}
	if !seenNames["Name 1"] || !seenNames["Name 2"] || !seenNames["Name 3"] || !seenNames["Name 4"] {
		t.Fatalf("streamed names = %v, want Name 1..4", seenNames)
	}

	cpRaw, _ = os.ReadFile(cpPath)
	_ = json.Unmarshal(cpRaw, &cp)
	if cp["page"] != float64(4) || cp["lines"] != float64(4) || cp["cursor"] != srv.URL+"/p/5" {
		t.Fatalf("checkpoint after resume = %+v, want page=4 lines=4 cursor=page5", cp)
	}
}

func TestExtractPaginationContinuesOnPageError(t *testing.T) {
	srv := crawlPaginationFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/e/1"})

	resp := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".row",
		"fields":   map[string]any{"name": map[string]any{"selector": ".n"}, "url": map[string]any{"selector": ".u"}},
		"pagination": map[string]any{
			"rel_next":        true,
			"max_pages":       4,
			"on_page_error":   "continue",
			"stop_when_empty": false,
		},
	})
	sc := extractSC(t, h, resp)
	items, _ := sc["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3 from pages 1,3,4 (%+v)", len(items), sc)
	}
	errs, _ := sc["page_errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("page_errors = %+v, want 1", sc["page_errors"])
	}
	e0, _ := errs[0].(map[string]any)
	if !strings.HasSuffix(fmt.Sprint(e0["url"]), "/e/2") {
		t.Fatalf("page error url = %v, want /e/2", e0["url"])
	}
	if msg, _ := e0["error"].(string); !strings.Contains(strings.ToLower(msg), "404") {
		t.Fatalf("page error message = %q, want 404", msg)
	}
}

func TestExtractClickPaginationSameURLCrawlsAllPages(t *testing.T) {
	srv := crawlPaginationFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/click"})

	sc := extractSC(t, h, h.call(2, "extract", map[string]any{
		"mode":      "schema",
		"selector":  ".row",
		"fields":    map[string]any{"name": map[string]any{"selector": ".n"}},
		"dedupe_by": []any{"name"},
		"pagination": map[string]any{
			"next_selector":    "#next",
			"max_pages":        3,
			"stop_on_same_url": true,
		},
	}))
	items, _ := sc["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("click pagination items = %d, want 3 (%+v)", len(items), sc)
	}
	if got := sc["pagesVisited"]; got != float64(3) {
		t.Fatalf("pagesVisited = %v, want 3 (%+v)", got, sc)
	}
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}
