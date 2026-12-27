package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newItemsFromMCPFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/graph", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Graph</title>
<script type="application/ld+json">{"@context":"https://schema.org","@graph":[
 {"@type":"Product","sku":"A-1","name":"Alpha","offers":{"price":"10.00","priceCurrency":"USD"}},
 {"@type":"Product","sku":"B-2","name":"Beta","offers":{"price":"20.00","priceCurrency":"USD"}},
 {"@type":"Product","sku":"C-3","name":"Gamma","offers":{"price":"30.00","priceCurrency":"USD"}}
]}</script>
</head><body><h1 class="page-title">Catalogue</h1></body></html>`)
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>State</title></head><body>
<script type="application/json" id="state">{"data":{"items":[{"name":"Emb A"},{"name":"Emb B"}]}}</script>
</body></html>`)
	})
	return httptest.NewServer(mux)
}

func TestExtractItemsFromToolJSONLD(t *testing.T) {
	srv := newItemsFromMCPFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/graph"})

	resp := h.call(2, "extract", map[string]any{
		"mode":       "schema",
		"items_from": map[string]any{"kind": "jsonld", "path": "@graph"},
		"fields": map[string]any{
			"sku":   map[string]any{"source": "json", "jsonPath": "sku"},
			"title": map[string]any{"source": "json", "jsonPath": "name"},
			"price": map[string]any{"source": "json", "jsonPath": "offers.price", "type": "money"},
			"nested": map[string]any{
				"source":   "json",
				"jsonPath": "offers",
				"fields":   map[string]any{"currency": map[string]any{"source": "json", "jsonPath": "priceCurrency"}},
			},
			"page_title": map[string]any{"selector": ".page-title"},
		},
	})
	out := extractResultJSON(t, h, resp)
	items, _ := out["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3 (%+v)", len(items), out)
	}
	first, _ := items[0].(map[string]any)
	if first["sku"] != "A-1" || first["title"] != "Alpha" || first["page_title"] != "Catalogue" {
		t.Fatalf("item[0] = %+v", first)
	}
	nested, _ := first["nested"].(map[string]any)
	if nested["currency"] != "USD" {
		t.Fatalf("nested = %+v, want currency USD", nested)
	}

	callOKText(t, h, 3, "navigate", map[string]any{"url": srv.URL + "/state"})
	resp = h.call(4, "extract", map[string]any{
		"mode":       "schema",
		"items_from": map[string]any{"kind": "embedded_json", "path": "data.items", "jsonSource": "state"},
		"fields":     map[string]any{"name": map[string]any{"source": "json", "jsonPath": "name"}},
	})
	out = extractResultJSON(t, h, resp)
	items, _ = out["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("embedded items = %d, want 2 (%+v)", len(items), out)
	}

	// Missing path returns empty + warning, not an error.
	resp = h.call(5, "extract", map[string]any{
		"mode":       "schema",
		"items_from": map[string]any{"kind": "jsonld", "path": "missing.path"},
		"fields":     map[string]any{"sku": map[string]any{"source": "json", "jsonPath": "sku"}},
	})
	out = extractResultJSON(t, h, resp)
	if items, _ := out["items"].([]any); len(items) != 0 {
		t.Fatalf("missing path items = %+v, want empty", items)
	}
	diag, _ := out["diagnostics"].(map[string]any)
	warns, _ := diag["warnings"].([]any)
	found := false
	for _, w := range warns {
		if s, _ := w.(string); strings.Contains(s, "items_from") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing path diagnostics = %+v, want items_from warning", out["diagnostics"])
	}
}

func TestExtractItemsFromToolNonArrayAndUnknownKind(t *testing.T) {
	srv := newItemsFromMCPFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/state"})

	nonArray := h.call(2, "extract", map[string]any{
		"mode":       "schema",
		"items_from": map[string]any{"kind": "embedded_json", "path": "data"},
		"fields":     map[string]any{"name": map[string]any{"source": "json", "jsonPath": "name"}},
	})
	sc := waitErrorStructured(t, h, nonArray)
	if sc["code"] != "invalid_arg" {
		t.Fatalf("non-array code = %#v, want invalid_arg (%+v)", sc["code"], sc)
	}

	unknown := h.call(3, "extract", map[string]any{
		"mode":       "schema",
		"items_from": map[string]any{"kind": "bogus", "path": "data.items"},
		"fields":     map[string]any{"name": map[string]any{"source": "json", "jsonPath": "name"}},
	})
	sc = waitErrorStructured(t, h, unknown)
	if sc["code"] != "invalid_arg" {
		t.Fatalf("unknown kind code = %#v, want invalid_arg (%+v)", sc["code"], sc)
	}
}
