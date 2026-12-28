package mcp

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func wave4Fixture(t *testing.T) (*httptest.Server, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	var visits, flowVisits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/shot", func(w http.ResponseWriter, r *http.Request) {
		visits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><style>body{margin:0}#box{width:120px;height:60px;background:#f00}</style></head><body>
<div id="box">Box</div></body></html>`)
	})
	mux.HandleFunc("/retry", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body><div id="late"></div>
<script>setTimeout(() => { document.getElementById('late').innerHTML = '<span id="ready">ok</span>'; }, 250);</script>
</body></html>`)
	})
	mux.HandleFunc("/flowpage", func(w http.ResponseWriter, r *http.Request) {
		flowVisits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body><h1>Flow Page</h1></body></html>`)
	})
	mux.HandleFunc("/expr", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body>
<div class="prod">
  <span class="name">Widget</span>
  <span class="sku">A-1</span>
  <span class="price">10</span>
  <span class="qty">3</span>
  <span class="phone">+84 (28) 123-4567</span>
  <span class="dash">abc-def</span>
</div></body></html>`)
	})
	return httptest.NewServer(mux), &visits, &flowVisits
}

func TestWave4ScreenshotTargetingAndDelivery(t *testing.T) {
	srv, _, _ := wave4Fixture(t)
	defer srv.Close()
	outDir := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: outDir})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/shot"})

	resp := h.call(2, "screenshot", map[string]any{
		"name":     "ignored-name",
		"selector": "#box",
		"save_to":  "shots/box.png",
		"inline":   false,
	})
	if h.isError(resp) {
		t.Fatalf("screenshot selector failed: %s", h.text(resp))
	}
	resMap, _ := resp["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc == nil {
		t.Fatalf("screenshot missing structuredContent: %s", h.text(resp))
	}
	if sc["saved_to"] == nil || sc["bytes"] == nil || sc["format"] != "png" {
		t.Fatalf("screenshot structuredContent = %+v", sc)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "shots", "box.png"))
	if err != nil {
		t.Fatalf("custom save_to file missing: %v", err)
	}
	if len(data) < 24 || string(data[1:4]) != "PNG" {
		t.Fatalf("screenshot file is not PNG (%d bytes)", len(data))
	}
	w := binary.BigEndian.Uint32(data[16:20])
	hh := binary.BigEndian.Uint32(data[20:24])
	if w < 80 || w > 180 || hh < 30 || hh > 120 {
		t.Fatalf("element screenshot dimensions = %dx%d, want about 120x60", w, hh)
	}
	if sc["width"] != float64(w) || sc["height"] != float64(hh) {
		t.Fatalf("screenshot structured dims = %v x %v, want %dx%d", sc["width"], sc["height"], w, hh)
	}

	tools := listTools(t, h, 3)
	shot := toolByName(tools, "screenshot")
	props, _ := shot["inputSchema"].(map[string]any)["properties"].(map[string]any)
	for _, key := range []string{"selector", "save_to"} {
		if props[key] == nil {
			t.Fatalf("screenshot schema missing %q", key)
		}
	}
}

func TestWave4DualEraMCPDiscoverAndStatelessMeta(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir(), Stderr: os.Stderr})
	defer func() { _ = s.Close() }()

	resp := s.handle(context.Background(), request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "server/discover",
	})
	if resp == nil || resp.Error != nil {
		t.Fatalf("server/discover failed: %+v", resp)
	}
	res, _ := resp.Result.(map[string]any)
	info, _ := res["serverInfo"].(map[string]any)
	if info == nil || info["name"] != "Kite MCP" {
		t.Fatalf("server/discover serverInfo = %+v (%+v)", info, res)
	}
	if instr, _ := res["instructions"].(string); instr == "" {
		t.Fatalf("server/discover missing instructions: %+v", res)
	}
	versions, _ := res["supportedProtocolVersions"].([]string)
	if len(versions) < 3 {
		t.Fatalf("supportedProtocolVersions = %+v, want 3", res["supportedProtocolVersions"])
	}
	if res["protocolVersion"] != "2025-06-18" {
		t.Fatalf("discover protocolVersion = %v, want 2025-06-18", res["protocolVersion"])
	}

	for _, pv := range []string{"2024-11-05", "2025-03-26", "2025-06-18"} {
		initResp := s.handle(context.Background(), request{
			JSONRPC: "2.0",
			ID:      json.RawMessage("2"),
			Method:  "initialize",
			Params:  json.RawMessage(fmt.Sprintf(`{"protocolVersion":%q}`, pv)),
		})
		initRes, _ := initResp.Result.(map[string]any)
		if initRes["protocolVersion"] != pv {
			t.Fatalf("initialize(%s) protocolVersion = %v", pv, initRes["protocolVersion"])
		}
	}

	// Stateless request with _meta must still work.
	listResp := s.handle(context.Background(), request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("3"),
		Method:  "tools/list",
		Params:  json.RawMessage(`{"_meta":{"protocolVersion":"2025-06-18"}}`),
	})
	if listResp == nil || listResp.Error != nil {
		t.Fatalf("tools/list with _meta failed: %+v", listResp)
	}
}

func TestWave4StepRetryPolicyRunFlowAndBatch(t *testing.T) {
	srv, _, _ := wave4Fixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/retry"})

	flowResp := h.call(2, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{"tool": "wait", "args": map[string]any{
				"selector": "#ready", "timeout_ms": 100,
			}, "retry": map[string]any{
				"max_attempts": 3,
				"backoff_ms":   250,
				"retry_on":     []any{"timeout"},
			}},
		},
	})
	if h.isError(flowResp) {
		t.Fatalf("run_flow retry failed: %s", h.text(flowResp))
	}
	var flowOut map[string]any
	if err := json.Unmarshal([]byte(h.text(flowResp)), &flowOut); err != nil {
		t.Fatalf("flow output json: %v (%s)", err, h.text(flowResp))
	}
	steps, _ := flowOut["steps"].([]any)
	step0, _ := steps[0].(map[string]any)
	if step0["is_error"] == true {
		t.Fatalf("retried flow step = %+v", step0)
	}
	if attempts, _ := step0["attempts"].(float64); attempts < 2 {
		t.Fatalf("flow step attempts = %v, want >= 2 (%+v)", step0["attempts"], step0)
	}

	// A delayed node makes the first batch wait attempt fail, then retry succeeds.
	callOKText(t, h, 3, "evaluate", map[string]any{"script": "setTimeout(() => { document.getElementById('late').insertAdjacentHTML('beforeend', '<span id=ready2>ok</span>'); }, 250); true"})
	batchResp := h.call(4, "batch", map[string]any{
		"snapshot": false,
		"steps": []any{
			map[string]any{"tool": "wait", "args": map[string]any{
				"selector": "#ready2", "timeout_ms": 100,
			}, "retry": map[string]any{
				"max_attempts": 2,
				"backoff_ms":   300,
				"retry_on":     []any{"timeout"},
			}},
		},
	})
	if h.isError(batchResp) {
		t.Fatalf("batch retry failed: %s", h.text(batchResp))
	}
	var batchOut map[string]any
	if err := json.Unmarshal([]byte(h.text(batchResp)), &batchOut); err != nil {
		t.Fatal(err)
	}
	if batchOut["ok"] != true {
		t.Fatalf("batch retry output = %+v", batchOut)
	}
	bSteps, _ := batchOut["steps"].([]any)
	bStep0, _ := bSteps[0].(map[string]any)
	if attempts, _ := bStep0["attempts"].(float64); attempts < 2 {
		t.Fatalf("batch step attempts = %v, want >= 2 (%+v)", bStep0["attempts"], bStep0)
	}
}

func TestWave4RunFlowCheckpointResume(t *testing.T) {
	srv, _, flowVisits := wave4Fixture(t)
	defer srv.Close()
	outDir := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: outDir})
	defer h.stop()
	h.initialize()

	steps := []any{
		map[string]any{"tool": "navigate", "args": map[string]any{"url": srv.URL + "/flowpage"}},
		map[string]any{"tool": "evaluate", "args": map[string]any{"script": "window.__step1 = (window.__step1 || 0) + 1; 'ready'"}},
		map[string]any{"tool": "evaluate", "args": map[string]any{"script": "if (!window.__go) throw new Error('not-yet'); 'done-' + window.__step1"}},
	}
	args := map[string]any{
		"steps": steps,
		"checkpoint": map[string]any{
			"path":   "flows/checkpoint.json",
			"resume": true,
		},
		"outputs": map[string]any{"s1": "{{steps.1.text}}"},
	}
	first := h.call(1, "run_flow", args)
	if !h.isError(first) {
		t.Fatalf("first flow succeeded, want step 2 failure: %s", h.text(first))
	}
	cpPath := filepath.Join(outDir, "flows", "checkpoint.json")
	cpRaw, err := os.ReadFile(cpPath)
	if err != nil {
		t.Fatalf("flow checkpoint missing after failure: %v", err)
	}
	var cp map[string]any
	if err := json.Unmarshal(cpRaw, &cp); err != nil {
		t.Fatalf("flow checkpoint not JSON: %v (%s)", err, cpRaw)
	}
	if cp["next_step"] != float64(2) {
		t.Fatalf("checkpoint next_step = %v, want 2 (%s)", cp["next_step"], cpRaw)
	}
	if flowVisits.Load() != 1 {
		t.Fatalf("flow page visits after first call = %d, want 1", flowVisits.Load())
	}

	callOKText(t, h, 2, "evaluate", map[string]any{"script": "window.__go = true; true"})
	second := h.call(3, "run_flow", args)
	if h.isError(second) {
		t.Fatalf("resumed flow failed: %s", h.text(second))
	}
	outText := h.text(second)
	if !strings.Contains(outText, "done-1") {
		t.Fatalf("resumed flow output missing done-1: %s", outText)
	}
	if flowVisits.Load() != 1 {
		t.Fatalf("resumed flow re-ran navigate (visits=%d)", flowVisits.Load())
	}
	var secondOut map[string]any
	_ = json.Unmarshal([]byte(outText), &secondOut)
	if secondOut["resumed_from"] != float64(2) {
		t.Fatalf("resumed_from = %v, want 2 (%+v)", secondOut["resumed_from"], secondOut)
	}
	outputs, _ := secondOut["outputs"].(map[string]any)
	if outputs["s1"] != "ready" {
		t.Fatalf("resumed outputs = %+v, want s1=ready", outputs)
	}
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "window.__step1"}); got != "1" {
		t.Fatalf("step1 re-ran (window.__step1=%q)", got)
	}
}

func TestWave4ExtractExprSourceAndTransformGaps(t *testing.T) {
	srv, _, _ := wave4Fixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/expr"})

	resp := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".prod",
		"fields": map[string]any{
			"name":  map[string]any{"selector": ".name"},
			"sku":   map[string]any{"selector": ".sku"},
			"price": map[string]any{"selector": ".price", "type": "number"},
			"qty":   map[string]any{"selector": ".qty", "type": "number"},
			"total": map[string]any{"source": "expr", "expr": "price * qty + 2"},
			"label": map[string]any{"source": "expr", "expr": `name + " (" + sku + ")"`},
			"grade": map[string]any{"source": "expr", "expr": `total > 20 ? "high" : "low"`},
			"phone": map[string]any{"selector": ".phone", "transforms": []any{"regex_replace:[^0-9]+:"}},
			"dash":  map[string]any{"selector": ".dash", "transforms": []any{"replace:-:+"}},
		},
	})
	if h.isError(resp) {
		t.Fatalf("expr extract failed: %s", h.text(resp))
	}
	resMap, _ := resp["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	items, _ := sc["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %+v", sc["items"])
	}
	item, _ := items[0].(map[string]any)
	if item["total"] != float64(32) {
		t.Fatalf("total = %#v, want 32", item["total"])
	}
	if item["label"] != "Widget (A-1)" {
		t.Fatalf("label = %#v", item["label"])
	}
	if item["grade"] != "high" {
		t.Fatalf("grade = %#v", item["grade"])
	}
	if item["phone"] != "84281234567" {
		t.Fatalf("phone = %#v, want 84281234567", item["phone"])
	}
	if item["dash"] != "abc+def" {
		t.Fatalf("dash = %#v, want abc+def", item["dash"])
	}

	bad := h.call(3, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".prod",
		"fields": map[string]any{
			"bad": map[string]any{"source": "expr", "expr": "price *"},
		},
	})
	if !h.isError(bad) {
		t.Fatalf("invalid expr succeeded")
	}
	if bsc := diagnoseStructured(t, h, bad); bsc["code"] != "invalid_arg" {
		t.Fatalf("invalid expr code = %v, want invalid_arg (%+v)", bsc["code"], bsc)
	}

	tools := listTools(t, h, 4)
	extractTool := toolByName(tools, "extract")
	fieldsProp, _ := extractTool["inputSchema"].(map[string]any)["properties"].(map[string]any)["fields"].(map[string]any)
	addl, _ := fieldsProp["additionalProperties"].(map[string]any)
	props, _ := addl["properties"].(map[string]any)
	if props["expr"] == nil {
		t.Fatalf("extract field schema missing expr")
	}
	src, _ := props["source"].(map[string]any)
	if !strings.Contains(fmt.Sprint(src["enum"]), "expr") {
		t.Fatalf("extract source enum missing expr: %+v", src["enum"])
	}
}

// Keep time import used if retry timing assertions are expanded.
var _ = time.Second
