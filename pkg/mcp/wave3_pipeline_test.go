package mcp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractSchemaValidationPaginationAndCSVExport(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="row"><span class="name">=cmd|'calc'!A0</span><span class="price">10</span></div>
<div class="row"><span class="name">Item2</span><span class="price">20</span></div>
<a rel="next" href="/p2">Next</a>
</body></html>`))
	})
	mux.HandleFunc("/p2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="row"><span class="name">Item2</span><span class="price">20</span></div>
<div class="row"><span class="name">Item3</span><span class="price">30</span></div>
<a rel="next" href="/p1">Loop</a>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	outDir := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: outDir})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL + "/p1"})

	// Multi-page pagination + dedupe + CSV formula-safe export
	csvRes := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".row",
		"fields": map[string]any{
			"name":  map[string]any{"selector": ".name"},
			"price": map[string]any{"selector": ".price", "type": "number"},
		},
		"dedupe_by": []any{"name"},
		"format":    "csv",
		"save_to":   "out.csv",
		"pagination": map[string]any{
			"rel_next":  true,
			"max_pages": 5,
		},
	})
	if h.isError(csvRes) {
		t.Fatalf("paginated csv extract failed: %s", h.text(csvRes))
	}
	rawCSV, err := os.ReadFile(filepath.Join(outDir, "out.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCSV), "'=cmd") || !strings.Contains(string(rawCSV), "Item3") {
		t.Fatalf("csv missing formula neutralization or page 2 item:\n%s", string(rawCSV))
	}

	// output_schema + strict_schema -> ErrCodeSchemaMismatch
	bad := h.call(3, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".row",
		"fields": map[string]any{
			"name": map[string]any{"selector": ".name"},
		},
		"output_schema": map[string]any{
			"type":     "object",
			"required": []any{"name", "missing_req"},
			"properties": map[string]any{
				"name":        map[string]any{"type": "string"},
				"missing_req": map[string]any{"type": "string"},
			},
		},
		"strict_schema": true,
	})
	if !h.isError(bad) {
		t.Fatalf("expected strict_schema error")
	}
	bMap, _ := bad["result"].(map[string]any)
	bSC, _ := bMap["structuredContent"].(map[string]any)
	if bSC["code"] != "schema_mismatch" {
		t.Fatalf("expected schema_mismatch code, got %#v", bSC)
	}
}
