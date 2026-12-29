package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPToolsetProfiles(t *testing.T) {
	full := New(Options{OutputDir: t.TempDir()})
	core := New(Options{OutputDir: t.TempDir(), Toolset: "core"})
	scrape := New(Options{OutputDir: t.TempDir(), Toolset: "scrape"})

	if len(full.tools) < 75 {
		t.Fatalf("full tools = %d, want >= 75", len(full.tools))
	}
	if len(core.tools) >= 25 || len(core.tools) < 10 {
		t.Fatalf("core tools = %d, want 10..24", len(core.tools))
	}
	if len(scrape.tools) >= 20 || len(scrape.tools) < 8 {
		t.Fatalf("scrape tools = %d, want 8..19", len(scrape.tools))
	}
	fullBytes, _ := json.Marshal(full.tools)
	coreBytes, _ := json.Marshal(core.tools)
	if len(coreBytes) >= len(fullBytes)/2 {
		t.Fatalf("core schema size (%d) should be < 50%% of full (%d)", len(coreBytes), len(fullBytes))
	}
}

func TestMCPArtifactMemoryCacheHit(t *testing.T) {
	dir := t.TempDir()
	s := New(Options{OutputDir: dir})
	payload := strings.Repeat("Z", 2048)
	res := s.deliverTextOutput(map[string]any{"max_inline": float64(1024)}, "auto/mem.txt", payload)
	if res.IsError {
		t.Fatalf("deliverTextOutput failed: %+v", res)
	}
	// Delete the file from disk to prove resources/read hits the in-memory cache.
	if err := os.Remove(filepath.Join(dir, "auto", "mem.txt")); err != nil {
		t.Fatalf("remove disk file: %v", err)
	}
	params, _ := json.Marshal(map[string]any{"uri": "kite://artifacts/auto/mem.txt"})
	out, rpcErr := s.readResource(context.Background(), params)
	if rpcErr != nil {
		t.Fatalf("readResource failed after disk delete: %+v", rpcErr)
	}
	contents, _ := out["contents"].([]map[string]any)
	if len(contents) != 1 || contents[0]["text"] != payload {
		t.Fatalf("unexpected memory cache content: %+v", out)
	}
}

func TestMCPPromptsListAndGet(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
	initResp := s.handle(context.Background(), request{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "initialize"})
	initMap, _ := initResp.Result.(map[string]any)
	caps, _ := initMap["capabilities"].(map[string]any)
	if _, ok := caps["prompts"]; !ok {
		t.Fatalf("initialize capabilities missing prompts: %+v", caps)
	}

	listResp := s.handle(context.Background(), request{JSONRPC: "2.0", ID: json.RawMessage("2"), Method: "prompts/list"})
	if listResp.Error != nil {
		t.Fatalf("prompts/list error: %+v", listResp.Error)
	}
	rawList, _ := json.Marshal(listResp.Result)
	if !strings.Contains(string(rawList), "scrape_product") {
		t.Fatalf("prompts/list missing scrape_product: %s", string(rawList))
	}

	getParams, _ := json.Marshal(map[string]any{
		"name":      "scrape_product",
		"arguments": map[string]any{"url": "https://shop.example/p/1"},
	})
	getResp := s.handle(context.Background(), request{JSONRPC: "2.0", ID: json.RawMessage("3"), Method: "prompts/get", Params: getParams})
	if getResp.Error != nil {
		t.Fatalf("prompts/get error: %+v", getResp.Error)
	}
	rawGet, _ := json.Marshal(getResp.Result)
	if !strings.Contains(string(rawGet), "https://shop.example/p/1") {
		t.Fatalf("prompts/get did not interpolate url: %s", string(rawGet))
	}
}

func TestMCPNavigateWithExtractAndRunFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<title>Flow Product</title>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"Flow Kite","sku":"FK-7","offers":{"price":"55.00","priceCurrency":"USD"}}
</script>
</head><body><h1 id="hdr">Flow Kite</h1></body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarness(t)

	// 1. navigate + inline extract (1-call flow)
	navRes := h.call(1, "navigate", map[string]any{
		"url": srv.URL,
		"extract": map[string]any{
			"mode":        "schema_org",
			"schema_type": "Product",
		},
	})
	if h.isError(navRes) {
		t.Fatalf("navigate with extract failed: %s", h.text(navRes))
	}
	navJSON, _ := json.Marshal(navRes)
	if !strings.Contains(string(navJSON), "Flow Kite") || !strings.Contains(string(navJSON), "FK-7") {
		t.Fatalf("navigate with extract missing product payload: %s", string(navJSON))
	}

	// 2. run_flow multi-step batch in 1 call
	flowRes := h.call(2, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{"tool": "navigate", "args": map[string]any{"url": srv.URL}},
			map[string]any{"tool": "wait", "args": map[string]any{"selector": "#hdr"}},
			map[string]any{"tool": "extract", "args": map[string]any{"mode": "schema_org", "schema_type": "Product"}},
		},
	})
	if h.isError(flowRes) {
		t.Fatalf("run_flow failed: %s", h.text(flowRes))
	}
	flowTxt := h.text(flowRes)
	if !strings.Contains(flowTxt, "Flow Kite") || !strings.Contains(flowTxt, "FK-7") {
		t.Fatalf("run_flow missing extracted output: %s", flowTxt)
	}
}
