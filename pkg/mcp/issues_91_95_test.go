package mcp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractAndReadStructuredContentMatchesOutputSchema(t *testing.T) {
	h, baseURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()

	h.send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	listResp := h.recv()
	resObj, _ := listResp["result"].(map[string]any)
	rawTools, _ := resObj["tools"].([]any)
	schemas := map[string]map[string]any{}
	for _, item := range rawTools {
		tl, _ := item.(map[string]any)
		name, _ := tl["name"].(string)
		if osMap, ok := tl["outputSchema"].(map[string]any); ok {
			schemas[name] = osMap
		}
	}

	h.call(2, "navigate", map[string]any{"url": baseURL + "/tables"})

	ex := h.call(3, "extract", map[string]any{"mode": "tables"})
	if h.isError(ex) {
		t.Fatalf("extract failed: %s", h.text(ex))
	}
	exSC, _ := ex["result"].(map[string]any)["structuredContent"]
	if viols := validateJSONValue("extract", schemas["extract"], exSC); len(viols) > 0 {
		t.Fatalf("extract structuredContent failed outputSchema: %#v", viols)
	}

	rd := h.call(4, "read", map[string]any{"structured": true, "metadata": true})
	if h.isError(rd) {
		t.Fatalf("read failed: %s", h.text(rd))
	}
	rdSC, _ := rd["result"].(map[string]any)["structuredContent"]
	if viols := validateJSONValue("read", schemas["read"], rdSC); len(viols) > 0 {
		t.Fatalf("read structuredContent failed outputSchema: %#v", viols)
	}
}

func TestExtractCSVAndJSONLExportViaPathPolicy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><table><thead><tr><th>Name</th><th>Price</th></tr></thead><tbody><tr><td>Widget</td><td>$12.50</td></tr></tbody></table></body></html>`))
	}))
	defer srv.Close()

	outDir := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: outDir})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL})

	csvRes := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": "table tbody tr",
		"fields": map[string]any{
			"name":  map[string]any{"selector": "td:nth-child(1)"},
			"price": map[string]any{"selector": "td:nth-child(2)", "type": "money"},
		},
		"format":  "csv",
		"save_to": "export.csv",
	})
	if h.isError(csvRes) {
		t.Fatalf("csv export failed: %s", h.text(csvRes))
	}
	if _, err := os.Stat(filepath.Join(outDir, "export.csv")); err != nil {
		t.Fatalf("expected export.csv: %v", err)
	}

	jsonlRes := h.call(3, "extract", map[string]any{
		"mode":     "schema",
		"selector": "table tbody tr",
		"fields": map[string]any{
			"name": map[string]any{"selector": "td:nth-child(1)"},
		},
		"format":  "jsonl",
		"save_to": "export.jsonl",
	})
	if h.isError(jsonlRes) {
		t.Fatalf("jsonl export failed: %s", h.text(jsonlRes))
	}
	rawJSONL, err := os.ReadFile(filepath.Join(outDir, "export.jsonl"))
	if err != nil || !strings.Contains(string(rawJSONL), "{") {
		t.Fatalf("expected jsonl content, err=%v raw=%q", err, string(rawJSONL))
	}

	bad := h.call(4, "extract", map[string]any{
		"mode":    "tables",
		"save_to": "../escape.csv",
	})
	if !h.isError(bad) {
		t.Fatalf("expected PathPolicy rejection for ../escape.csv")
	}
}

func TestMCPExtractAutoAndEmptyArgsCompat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Auto Page</title></head><body><table><thead><tr><th>Name</th></tr></thead><tbody><tr><td>One</td></tr></tbody></table></body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL})

	empty := h.call(2, "extract", map[string]any{})
	if !h.isError(empty) {
		t.Fatalf("expected error on empty extract args")
	}

	auto := h.call(3, "extract", map[string]any{"mode": "auto"})
	if h.isError(auto) {
		t.Fatalf("extract mode=auto failed: %s", h.text(auto))
	}
	sc, _ := auto["result"].(map[string]any)["structuredContent"].(map[string]any)
	if sc["tables"] == nil || sc["metadata"] == nil {
		t.Fatalf("expected tables and metadata in mode=auto, got %#v", sc)
	}
}
