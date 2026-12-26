package mcp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNavigateReturnModesAndReadStructured(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusFound)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>New Page</title>
<meta name="description" content="Desc">
<script type="application/ld+json">{"@type":"Article","headline":"Hi"}</script>
</head><body><h1>Heading</h1><table><thead><tr><th>A</th></tr></thead><tbody><tr><td>1</td></tr></tbody></table><a href="/p2">Next</a></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()

	nav := h.call(1, "navigate", map[string]any{
		"url":    srv.URL + "/old",
		"return": "auto",
	})
	if h.isError(nav) {
		t.Fatalf("navigate failed: %s", h.text(nav))
	}
	resMap, _ := nav["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc["final_url"] != srv.URL+"/new" || sc["redirected"] != true || sc["title"] != "New Page" {
		t.Fatalf("navigate structuredContent=%#v", sc)
	}
	if sc["on_load"] == nil {
		t.Fatalf("expected on_load in structuredContent, got %#v", sc)
	}

	rd := h.call(2, "read", map[string]any{
		"metadata":   true,
		"structured": true,
	})
	if h.isError(rd) {
		t.Fatalf("read failed: %s", h.text(rd))
	}
	rdMap, _ := rd["result"].(map[string]any)
	rdSC, _ := rdMap["structuredContent"].(map[string]any)
	if rdSC["markdown"] == nil || rdSC["metadata"] == nil || rdSC["tables"] == nil || rdSC["links"] == nil {
		t.Fatalf("read structuredContent missing fields: %#v", rdSC)
	}
}
