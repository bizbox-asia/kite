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

	cases := []struct {
		name string
		args map[string]any
	}{
		{"extract", map[string]any{"mode": "tables"}},
		{"read", map[string]any{"structured": true, "metadata": true}},
		{"grep", map[string]any{"pattern": "Form", "metadata": true}},
		{"snapshot", map[string]any{}},
		{"evaluate", map[string]any{"script": "1+1"}},
		{"evaluate_batch", map[string]any{"scripts": []any{"1+1", "2+2"}}},
		{"observe", map[string]any{}},
	}
	for i, tc := range cases {
		resp := h.call(10+i, tc.name, tc.args)
		if h.isError(resp) {
			t.Fatalf("%s failed: %s", tc.name, h.text(resp))
		}
		resMap, _ := resp["result"].(map[string]any)
		sc, _ := resMap["structuredContent"].(map[string]any)
		if sc == nil {
			t.Fatalf("%s returned no structuredContent", tc.name)
		}
		if viols := validateJSONValue(tc.name, schemas[tc.name], sc); len(viols) > 0 {
			t.Fatalf("%s structuredContent failed outputSchema: %#v", tc.name, viols)
		}
	}
}

func TestExtractCSVAndJSONLExportViaPathPolicy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><table><thead><tr><th>Name</th><th>Price</th><th>Formula</th></tr></thead><tbody><tr><td>Widget</td><td>$12.50</td><td>=SUM(A1:A2)</td></tr></tbody></table></body></html>`))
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
			"name":    map[string]any{"selector": "td:nth-child(1)"},
			"price":   map[string]any{"selector": "td:nth-child(2)", "type": "money"},
			"formula": map[string]any{"selector": "td:nth-child(3)"},
		},
		"format":  "csv",
		"save_to": "export.csv",
	})
	if h.isError(csvRes) {
		t.Fatalf("csv export failed: %s", h.text(csvRes))
	}
	rawCSV, err := os.ReadFile(filepath.Join(outDir, "export.csv"))
	if err != nil {
		t.Fatalf("expected export.csv: %v", err)
	}
	csvText := string(rawCSV)
	if !strings.Contains(csvText, "$12.50") || !strings.Contains(csvText, "Widget") {
		t.Fatalf("expected CSV to contain Widget and money cell $12.50, got %q", csvText)
	}
	if !strings.Contains(csvText, "'=SUM(A1:A2)") {
		t.Fatalf("expected CSV formula neutralization for =SUM(A1:A2), got %q", csvText)
	}

	jsonlRes := h.call(3, "extract", map[string]any{
		"mode":     "schema",
		"selector": "table tbody tr",
		"fields": map[string]any{
			"name":  map[string]any{"selector": "td:nth-child(1)"},
			"price": map[string]any{"selector": "td:nth-child(2)", "type": "money"},
		},
		"format":  "jsonl",
		"save_to": "export.jsonl",
	})
	if h.isError(jsonlRes) {
		t.Fatalf("jsonl export failed: %s", h.text(jsonlRes))
	}
	rawJSONL, err := os.ReadFile(filepath.Join(outDir, "export.jsonl"))
	if err != nil {
		t.Fatalf("expected export.jsonl: %v", err)
	}
	jsonlText := strings.TrimSpace(string(rawJSONL))
	if jsonlText == "" || strings.Contains(jsonlText, "\n") {
		t.Fatalf("expected exactly one JSONL record line, got %q", jsonlText)
	}
	if !strings.Contains(jsonlText, `"name":"Widget"`) || !strings.Contains(jsonlText, `"amount":12.5`) || !strings.Contains(jsonlText, `"raw":"$12.50"`) {
		t.Fatalf("unexpected JSONL record: %q", jsonlText)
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
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Auto Page</title></head><body>
<table><thead><tr><th>Name</th></tr></thead><tbody><tr><td>One</td></tr></tbody></table>
<form action="/login"><input type="password" name="pw" value="hunter2"></form>
<a href="/local">Local</a><a href="https://external.example/x">External</a>
</body></html>`))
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
	forms, _ := sc["forms"].([]any)
	if len(forms) != 1 {
		t.Fatalf("expected 1 form in mode=auto, got %#v", sc["forms"])
	}
	form0, _ := forms[0].(map[string]any)
	fields, _ := form0["fields"].([]any)
	f0, _ := fields[0].(map[string]any)
	if f0["value"] != "[redacted]" {
		t.Fatalf("expected password redacted in mode=auto, got %#v", f0)
	}
	links, _ := sc["links"].([]any)
	if len(links) != 2 {
		t.Fatalf("expected 2 links in mode=auto, got %#v", sc["links"])
	}
}

func TestReadStructuredAndEnrichedFrontmatter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head>
<title>Enriched</title>
<meta name="description" content="Great widget">
<meta name="author" content="Alice">
<meta property="article:published_time" content="2026-05-01T10:00:00Z">
<link rel="canonical" href="/products/widget">
<script type="application/ld+json">{"@type":"Product","name":"Widget"}</script>
</head><body>
<h1>Enriched</h1>
<table><thead><tr><th>K</th></tr></thead><tbody><tr><td>V</td></tr></tbody></table>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL})

	rd := h.call(2, "read", map[string]any{
		"metadata":        true,
		"metadata_format": "rich",
		"structured":      true,
	})
	if h.isError(rd) {
		t.Fatalf("read failed: %s", h.text(rd))
	}
	md := h.text(rd)
	for _, want := range []string{"canonical:", "author:", "published_at:", "schema_types:"} {
		if !strings.Contains(md, want) {
			t.Fatalf("rich frontmatter missing %q:\n%s", want, md)
		}
	}
	resMap, _ := rd["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc["markdown"] == nil || sc["metadata"] == nil || sc["tables"] == nil || sc["links"] == nil {
		t.Fatalf("read structuredContent missing fields: %#v", sc)
	}
}

// Alias tests preserve the TDD names from #80-#87 (#95) where the behavior is
// covered by a consolidated test.

func TestExtractSaveToAndAutoSaveStructured(t *testing.T) {
	TestExtractSaveToAndEvaluateDeliverTextOutput(t)
}

func TestEvaluateUsesDeliverTextOutput(t *testing.T) {
	TestExtractSaveToAndEvaluateDeliverTextOutput(t)
}

func TestExtractCompactColumnarAndProjection(t *testing.T) {
	TestExtractCompactPreviewAndSchemaRef(t)
}

func TestExtractAutoSavePreviewIsValidJSON(t *testing.T) {
	TestExtractCompactPreviewAndSchemaRef(t)
}

func TestExtractSchemaRefRoundtripAndConfinement(t *testing.T) {
	TestExtractCompactPreviewAndSchemaRef(t)
}
