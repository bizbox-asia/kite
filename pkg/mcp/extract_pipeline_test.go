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

func TestOutputDeliveryParamsAcceptedByValidation(t *testing.T) {
	defs := toolDefs()
	byName := make(map[string]Tool, len(defs))
	for _, d := range defs {
		byName[d.Name] = d
	}
	tools := []string{
		"extract", "grep", "get_html", "observe",
		"list_console_messages", "list_network_requests",
		"get_network_request", "fingerprint_report",
		"clipboard", "evaluate", "evaluate_batch",
	}
	for _, name := range tools {
		tool, ok := byName[name]
		if !ok {
			t.Fatalf("missing tool %q", name)
		}
		args := map[string]any{
			"save_to":    "out.txt",
			"max_inline": 2048.0,
			"offset":     0.0,
			"max_chars":  500.0,
		}
		switch name {
		case "grep":
			args["pattern"] = "foo"
		case "get_network_request":
			args["id"] = "req-1"
		case "clipboard":
			args["action"] = "read"
		case "evaluate":
			args["script"] = "1+1"
		case "evaluate_batch":
			args["scripts"] = []any{"1+1"}
		}
		if err := validateToolArgs(tool, args); err != nil {
			t.Errorf("%s rejected outputDeliveryProps: %v", name, err)
		}
	}
	if err := validateToolArgs(byName["extract"], map[string]any{"mode": "tables", "max_inline": 512.0}); err == nil {
		t.Errorf("expected extract max_inline=512 to fail validation")
	}
}

func TestToolOutputSchemaPublished(t *testing.T) {
	h, _ := newHarness(t)
	h.initialize()
	h.send(map[string]any{"jsonrpc": "2.0", "id": 10, "method": "tools/list"})
	resp := h.recv()
	result, _ := resp["result"].(map[string]any)
	rawTools, _ := result["tools"].([]any)

	need := map[string]bool{
		"extract":        false,
		"read":           false,
		"grep":           false,
		"snapshot":       false,
		"evaluate":       false,
		"evaluate_batch": false,
		"observe":        false,
	}
	for _, item := range rawTools {
		tl, _ := item.(map[string]any)
		name, _ := tl["name"].(string)
		if _, ok := need[name]; ok {
			osMap, _ := tl["outputSchema"].(map[string]any)
			if len(osMap) == 0 || osMap["type"] != "object" {
				t.Errorf("tool %q missing valid outputSchema: %#v", name, tl["outputSchema"])
			}
			need[name] = true
		}
	}
	for name, seen := range need {
		if !seen {
			t.Errorf("tool %q missing from tools/list", name)
		}
	}
}

func TestExtractSaveToAndEvaluateDeliverTextOutput(t *testing.T) {
	h, baseURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": baseURL + "/tables"})

	res := h.call(2, "extract", map[string]any{
		"mode":    "tables",
		"save_to": "tables.json",
	})
	if h.isError(res) {
		t.Fatalf("extract save_to failed: %v", h.text(res))
	}
	rMap, _ := res["result"].(map[string]any)
	sc, _ := rMap["structuredContent"].(map[string]any)
	if sc["saved_to"] == nil {
		t.Fatalf("expected structuredContent.saved_to, got %#v", rMap["structuredContent"])
	}

	esc := h.call(3, "extract", map[string]any{
		"mode":    "tables",
		"save_to": "../escape.json",
	})
	if !h.isError(esc) {
		t.Fatalf("expected path escape error")
	}

	ev := h.call(4, "evaluate", map[string]any{
		"script":     "() => 'x'.repeat(5000)",
		"max_inline": 1024,
	})
	if h.isError(ev) {
		t.Fatalf("evaluate failed: %s", h.text(ev))
	}
	if !strings.Contains(h.text(ev), "Saved to ") {
		t.Fatalf("expected auto-save message, got %q", h.text(ev))
	}
	evMap, _ := ev["result"].(map[string]any)
	evSC, _ := evMap["structuredContent"].(map[string]any)
	if evSC["truncated"] != true {
		t.Fatalf("expected truncated structuredContent, got %#v", evMap["structuredContent"])
	}
}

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
