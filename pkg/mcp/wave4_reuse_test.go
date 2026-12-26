package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractCompactPreviewAndSchemaRef(t *testing.T) {
	var rowsHTML strings.Builder
	for i := 1; i <= 25; i++ {
		rowsHTML.WriteString(fmt.Sprintf(`<div class="card"><h3>Item %d</h3><span class="price">$%d</span><span class="empty"></span></div>`, i, i*10))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>` + rowsHTML.String() + `</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL})

	// 1. Compact columnar + select_fields + exclude_empty + save_schema_as
	cmpRes := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".card",
		"fields": map[string]any{
			"title": map[string]any{"selector": "h3"},
			"price": map[string]any{"selector": ".price", "type": "money"},
			"empty": map[string]any{"selector": ".empty"},
		},
		"format":         "compact",
		"select_fields":  []any{"title", "price"},
		"exclude_empty":  true,
		"limit":          5,
		"item_offset":    2,
		"save_schema_as": "products",
	})
	if h.isError(cmpRes) {
		t.Fatalf("compact extract failed: %s", h.text(cmpRes))
	}
	var cmpObj map[string]any
	if err := json.Unmarshal([]byte(h.text(cmpRes)), &cmpObj); err != nil {
		t.Fatalf("compact output not valid JSON: %v\n%s", err, h.text(cmpRes))
	}
	cols, _ := cmpObj["columns"].([]any)
	rows, _ := cmpObj["rows"].([]any)
	if len(cols) != 2 || len(rows) != 5 {
		t.Fatalf("unexpected compact cols=%v rows=%d", cols, len(rows))
	}

	// 2. Auto-save preview is valid JSON
	autoRes := h.call(3, "extract", map[string]any{
		"mode":       "schema",
		"selector":   ".card",
		"schema_ref": "products",
		"max_inline": 1024,
	})
	if h.isError(autoRes) {
		t.Fatalf("schema_ref extract failed: %s", h.text(autoRes))
	}
	aMap, _ := autoRes["result"].(map[string]any)
	aSC, _ := aMap["structuredContent"].(map[string]any)
	if aSC["truncated"] != true {
		t.Fatalf("expected truncated=true, got %#v", aSC)
	}
	prevStr, _ := aSC["preview"].(string)
	var prevJSON map[string]any
	if err := json.Unmarshal([]byte(prevStr), &prevJSON); err != nil {
		t.Fatalf("auto-save preview is not valid JSON: %v\n%s", err, prevStr)
	}

	// 3. Path traversal in schema_ref rejected
	badRef := h.call(4, "extract", map[string]any{
		"schema_ref": "../secret",
	})
	if !h.isError(badRef) {
		t.Fatalf("expected path rejection for ../secret")
	}
}
