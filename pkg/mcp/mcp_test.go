package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/pkg/kite"
)

const formHTML = `<!doctype html><html><head><title>kite-mcp</title></head><body>
<h1>Form</h1>
<input id=q placeholder="Search">
<input id=q2 placeholder="Second">
<input id=f type=file aria-label="Upload">
<select id=sel2><option value=a>Alpha</option><option value=b>Beta</option></select>
<button id=go type="button">Go</button>
<div id=out></div>
<script>
console.log('page-ready', 1);
fetch('/data').catch(() => {});
document.getElementById('go').addEventListener('click', () => {
  document.getElementById('out').textContent = 'clicked:' + document.getElementById('q').value;
});
</script></body></html>`

const framesHTML = `<!doctype html><html><head><title>kite-frames</title></head><body>
<h1>Frames</h1>
<input id=top placeholder="Top field">
<iframe id=f1 name=one title="Frame one" srcdoc='<button id=fb onclick="parent.document.title=&#39;frame-clicked&#39;">Frame B</button><input id=fi placeholder="Frame field">'></iframe>
</body></html>`

type harness struct {
	t          *testing.T
	enc        *json.Encoder
	br         *bufio.Reader
	inW        *io.PipeWriter
	done       chan error
	uploadRoot string
	outDir     string
}

func newHarness(t *testing.T) (*harness, string) {
	t.Helper()
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{UploadRoots: []string{root}})
	h.uploadRoot = root
	return h, srvURL
}

func newHarnessWith(t *testing.T, opts Options) (*harness, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping browser integration test in -short mode")
	}
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	if opts.OutputDir == "" {
		opts.OutputDir = t.TempDir()
	}
	if opts.BrowserOptions == nil {
		opts.BrowserOptions = []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
			kite.WithRuntimeEvents(true),
		}
	}
	opts.AllowPrivateNet = true
	srvURL := newFixtureServer(t)

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := New(opts)
	done := make(chan error, 1)
	go func() {
		err := s.Serve(context.Background(), inR, outW)
		_ = outW.Close()
		done <- err
	}()
	return &harness{t: t, enc: json.NewEncoder(inW), br: bufio.NewReader(outR), inW: inW, done: done, outDir: opts.OutputDir}, srvURL
}

func (h *harness) send(v any) {
	h.t.Helper()
	if err := h.enc.Encode(v); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) recv() map[string]any {
	h.t.Helper()
	line, err := h.br.ReadBytes('\n')
	if err != nil {
		h.t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil {
		h.t.Fatal(err)
	}
	return m
}

func (h *harness) call(id int, name string, args map[string]any) map[string]any {
	h.t.Helper()
	h.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args}})
	return h.recv()
}

func (h *harness) text(resp map[string]any) string {
	h.t.Helper()
	res, ok := resp["result"].(map[string]any)
	if !ok {
		h.t.Fatalf("no result: %+v", resp)
	}
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		h.t.Fatalf("empty content: %+v", res)
	}
	block, _ := content[0].(map[string]any)
	text, _ := block["text"].(string)
	return text
}

func (h *harness) isError(resp map[string]any) bool {
	res, _ := resp["result"].(map[string]any)
	v, _ := res["isError"].(bool)
	return v
}

func (h *harness) initialize() {
	h.t.Helper()
	h.send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{
		"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test", "version": "1"},
	}})
	init := h.recv()
	initResult, _ := init["result"].(map[string]any)
	serverInfo, _ := initResult["serverInfo"].(map[string]any)
	if serverInfo["name"] != "Kite MCP" {
		h.t.Fatalf("serverInfo: %+v", init)
	}
	h.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
}

func (h *harness) stop() {
	h.t.Helper()
	_ = h.inW.Close()
	select {
	case err := <-h.done:
		if err != nil {
			h.t.Fatalf("serve: %v", err)
		}
	case <-time.After(30 * time.Second):
		h.t.Fatal("server did not stop after stdin closed")
	}
}

func TestStdioE2E(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()

	// tools/list: canonical tools only
	h.send(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	listResult, _ := h.recv()["result"].(map[string]any)
	tools, _ := listResult["tools"].([]any)
	if len(tools) < 35 {
		t.Fatalf("tools = %d, want >= 35 (canonical)", len(tools))
	}

	// navigate + snapshot
	if text := h.text(h.call(3, "navigate", map[string]any{"url": srvURL})); !strings.Contains(text, "Navigated") {
		t.Fatalf("navigate = %q", text)
	}
	snap := h.text(h.call(4, "snapshot", map[string]any{}))
	searchRef := refFor(t, snap, `textbox "Search"`)
	buttonRef := refFor(t, snap, `button "Go"`)

	// fill + cached attribute + find
	if h.isError(h.call(5, "fill", map[string]any{"ref": searchRef, "value": "hello"})) {
		t.Fatal("fill failed")
	}
	if got := h.text(h.call(6, "get_attribute", map[string]any{"ref": searchRef, "name": "value"})); got != "hello" {
		t.Fatalf("value = %q", got)
	}
	if got := h.text(h.call(7, "find", map[string]any{"pattern": "Search"})); !strings.Contains(got, "Search") {
		t.Fatalf("find = %q", got)
	}

	// click + eval
	if h.isError(h.call(8, "click", map[string]any{"ref": buttonRef})) {
		t.Fatal("click failed")
	}
	if got := h.text(h.call(9, "evaluate", map[string]any{"script": "document.getElementById('out').textContent"})); got != "clicked:hello" {
		t.Fatalf("out = %q", got)
	}

	// missing args: tool error, server keeps running
	if !h.isError(h.call(10, "click", map[string]any{})) {
		t.Fatal("missing ref should be a tool error")
	}
	// unknown tool: JSON-RPC error
	h.send(map[string]any{"jsonrpc": "2.0", "id": 11, "method": "tools/call",
		"params": map[string]any{"name": "nope", "arguments": map[string]any{}}})
	if h.recv()["error"] == nil {
		t.Fatal("unknown tool should be a JSON-RPC error")
	}
	// still alive
	if got := h.text(h.call(12, "evaluate", map[string]any{"script": "1 + 1"})); got != "2" {
		t.Fatalf("eval after errors = %q", got)
	}
	// Empty results keep an explicit shape instead of an empty text block,
	// which MCP clients reject as an invalid tool result.
	if got := h.text(h.call(13, "evaluate", map[string]any{"script": "''"})); got != `""` {
		t.Fatalf("empty string eval = %q, want %q", got, `""`)
	}
	if got := h.text(h.call(14, "evaluate", map[string]any{"script": "null"})); got != "null" {
		t.Fatalf("null eval = %q, want null", got)
	}
	if got := h.text(h.call(15, "evaluate", map[string]any{"script": "undefined"})); got != "undefined" {
		t.Fatalf("undefined eval = %q, want undefined", got)
	}
}

func TestToolNames(t *testing.T) {
	want := map[string]bool{
		"navigate": true, "snapshot": true, "list_frames": true, "evaluate": true,
		"click": true, "fill": true, "get_attribute": true, "get_css_styles": true,
		"expect": true, "find": true, "read": true, "grep": true, "wait": true,
		"tabs": true, "get_cookies": true, "set_cookies": true,
		"local_storage": true, "session_storage": true,
		"save_state": true, "load_state": true,
		"route": true, "unroute": true, "list_routes": true,
		"screenshot": true, "pdf": true,
		"trace_start": true, "trace_stop": true, "trace_analyze": true, "trace_export": true,
		"screencast_start": true, "screencast_stop": true,
		"heap_snapshot": true, "lighthouse_audit": true,
		"list_network_requests": true, "get_network_request": true,
		"list_console_messages": true,
		"go_back":               true, "go_forward": true, "reload": true,
		"press_key": true, "key_down": true, "key_up": true,
		"mouse": true, "drop": true, "select_option": true,
		"hover": true, "scroll": true, "drag": true,
		"handle_dialog": true, "upload_file": true, "get_html": true,
		"clear_cookies": true, "fill_form": true, "resize": true,
		"emulate": true, "close_browser": true,
		"act":                 true,
		"type":                true,
		"extract":             true,
		"export_har":          true,
		"performance_metrics": true,
		"downloads":           true,
		"fingerprint_report":  true,
		"session":             true,
		"check_challenge":     true,
		"diagnose":            true,
		"web_vitals":          true,
		"evaluate_batch":      true,
		"profile_create":      true, "profile_show": true, "profile_export": true, "profile_list": true,
		"permissions": true, "clipboard": true, "observe": true, "batch": true, "run_flow": true,
		"kite_capabilities": true,
		"handoff":           true,
		"human_pause":       true,
		"behavior_probe":    true,
		"dismiss_consent":   true,
		"wait_idle":         true,
		"parallel_tabs":     true,
		"scroll_collect":    true,
		"watch_extract":     true,
		"download_assets":   true,
	}

	defs := toolDefs()
	if len(defs) != len(want) {
		t.Fatalf("tools = %d, want %d", len(defs), len(want))
	}
	seen := make(map[string]bool, len(defs))
	for _, d := range defs {
		if strings.HasPrefix(d.Name, "kite_") && d.Name != "kite_capabilities" {
			t.Errorf("tool %q still has the old kite_ prefix", d.Name)
		}
		if seen[d.Name] {
			t.Errorf("duplicate tool %q", d.Name)
		}
		if !want[d.Name] {
			t.Errorf("unexpected tool %q", d.Name)
		}
		seen[d.Name] = true
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("missing tool %q", name)
		}
	}
}

func TestExtraToolsE2E(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()

	if text := h.text(h.call(2, "navigate", map[string]any{"url": srvURL})); !strings.Contains(text, "Navigated") {
		t.Fatalf("navigate = %q", text)
	}
	if got := h.text(h.call(3, "wait", map[string]any{"text": "Form", "timeout_ms": 5000})); got != "Wait succeeded" {
		t.Fatalf("wait = %q", got)
	}
	if got := h.text(h.call(31, "wait", map[string]any{"selector": "h1", "state": "visible", "timeout_ms": 5000})); got != "Wait succeeded" {
		t.Fatalf("wait state = %q", got)
	}
	if got := h.text(h.call(32, "wait", map[string]any{"js": "document.querySelector('h1') !== null", "timeout_ms": 5000})); got != "Wait succeeded" {
		t.Fatalf("wait js = %q", got)
	}
	if got := h.text(h.call(33, "wait", map[string]any{"network_idle": true, "timeout_ms": 10000})); got != "Wait succeeded" {
		t.Fatalf("wait network idle = %q", got)
	}
	if !h.isError(h.call(34, "wait", map[string]any{"state": "visible"})) {
		t.Fatal("state without selector should be a tool error")
	}

	if got := h.text(h.call(35, "resize", map[string]any{"width": 480, "height": 320})); !strings.Contains(got, "480x320") {
		t.Fatalf("resize = %q", got)
	}
	if got := h.text(h.call(36, "evaluate", map[string]any{"script": "window.innerWidth + 'x' + window.innerHeight"})); got != "480x320" {
		t.Fatalf("viewport after resize = %q", got)
	}
	if got := h.text(h.call(37, "emulate", map[string]any{"color_scheme": "dark"})); !strings.Contains(got, "media") {
		t.Fatalf("emulate = %q", got)
	}
	if got := h.text(h.call(38, "evaluate", map[string]any{"script": "matchMedia('(prefers-color-scheme: dark)').matches"})); got != "true" {
		t.Fatalf("dark scheme = %q", got)
	}

	if got := h.text(h.call(39, "snapshot", map[string]any{"mode": "interactive"})); strings.Contains(got, "heading") {
		t.Fatalf("interactive snapshot still has heading: %q", got)
	}
	if got := h.text(h.call(40, "screenshot", map[string]any{"name": "mcp-e2e-el", "format": "jpeg", "quality": 80})); !strings.Contains(got, ".jpeg") {
		t.Fatalf("screenshot jpeg = %q", got)
	}

	snap2 := h.text(h.call(41, "snapshot", map[string]any{}))
	searchRef2 := refFor(t, snap2, `textbox "Search"`)
	if got := h.text(h.call(42, "get_css_styles", map[string]any{"ref": searchRef2, "properties": []string{"display"}})); !strings.Contains(got, "display") {
		t.Fatalf("css styles = %q", got)
	}
	if got := h.text(h.call(43, "expect", map[string]any{"selector": "h1", "count": 1, "text": "Form"})); !strings.Contains(got, "satisfied") {
		t.Fatalf("expect = %q", got)
	}
	if !h.isError(h.call(44, "expect", map[string]any{"selector": "#nope"})) {
		t.Fatal("expect should fail for missing selector")
	}
	_ = h.call(45, "evaluate", map[string]any{"script": "sessionStorage.setItem('s','sv')"})
	if got := h.text(h.call(46, "session_storage", map[string]any{"key": "s"})); got != "sv" {
		t.Fatalf("sessionStorage = %q", got)
	}
	if got := h.text(h.call(47, "mouse", map[string]any{"action": "move", "x": 10, "y": 10})); !strings.Contains(got, "Mouse move") {
		t.Fatalf("mouse = %q", got)
	}
	if resp := h.call(48, "key_down", map[string]any{"key": "Shift"}); h.isError(resp) || !strings.Contains(h.text(resp), "Shift") {
		t.Fatalf("key down = %v", resp)
	}
	if resp := h.call(49, "key_up", map[string]any{"key": "Shift"}); h.isError(resp) {
		t.Fatalf("key up = %v", resp)
	}
	if !h.isError(h.call(50, "drop", map[string]any{"ref": searchRef2})) {
		t.Fatal("drop without payload should be a tool error")
	}

	// tabs: new -> list -> close
	if h.isError(h.call(4, "tabs", map[string]any{"action": "new", "url": srvURL, "new_window": true})) {
		t.Fatal("tabs new failed")
	}
	list := h.text(h.call(5, "tabs", map[string]any{"action": "list"}))
	if !strings.Contains(list, `"current":true`) || !strings.Contains(list, `"id"`) || !strings.Contains(list, `"window":`) {
		t.Fatalf("tabs list = %q", list)
	}
	if h.isError(h.call(6, "tabs", map[string]any{"action": "close"})) {
		t.Fatal("tabs close failed")
	}

	// localStorage
	_ = h.call(7, "evaluate", map[string]any{"script": "localStorage.setItem('a','b')"})
	if got := h.text(h.call(8, "local_storage", map[string]any{"key": "a"})); got != "b" {
		t.Fatalf("localStorage = %q", got)
	}

	// route mock
	if h.isError(h.call(9, "route", map[string]any{"pattern": "*mock*", "body": "mocked", "content_type": "text/plain"})) {
		t.Fatal("route failed")
	}
	if got := h.text(h.call(10, "evaluate", map[string]any{"script": "fetch('/mock').then(r => r.text())"})); got != "mocked" {
		t.Fatalf("mocked fetch = %q", got)
	}
	_ = h.call(11, "unroute", map[string]any{})

	// screenshot + pdf
	shot := h.text(h.call(12, "screenshot", map[string]any{"name": "mcp-e2e"}))
	if !strings.HasPrefix(shot, "Saved to ") {
		t.Fatalf("screenshot = %q", shot)
	}
	if _, err := os.Stat(filepath.Join(h.outDir, "screenshots", "mcp-e2e.png")); err != nil {
		t.Fatalf("screenshot file: %v", err)
	}
	pdfDir := "e2e-out"
	if got := h.text(h.call(13, "pdf", map[string]any{"file_path": pdfDir, "file_name": "e2e"})); !strings.Contains(got, "e2e.pdf") {
		t.Fatalf("pdf = %q", got)
	}
	if _, err := os.Stat(filepath.Join(h.outDir, pdfDir, "e2e.pdf")); err != nil {
		t.Fatalf("pdf file: %v", err)
	}

	// network + console capture
	_ = h.call(14, "wait", map[string]any{"time": 0.3})
	if net := h.text(h.call(15, "list_network_requests", map[string]any{})); net == "[]" {
		t.Fatal("no network requests captured")
	}
	_ = h.call(51, "evaluate", map[string]any{"script": "fetch('/data').then(r => r.text())"})
	_ = h.call(52, "wait", map[string]any{"network_idle": true, "timeout_ms": 10000})
	net := h.text(h.call(53, "list_network_requests", map[string]any{}))
	var entries []map[string]any
	if err := json.Unmarshal([]byte(net), &entries); err != nil {
		t.Fatalf("network json: %v", err)
	}
	dataID := ""
	for _, e := range entries {
		if url, _ := e["url"].(string); strings.Contains(url, "/data") {
			dataID, _ = e["id"].(string)
		}
	}
	if dataID == "" {
		t.Fatalf("no /data request in %s", net)
	}
	if got := h.text(h.call(54, "get_network_request", map[string]any{"id": dataID, "body": true})); !strings.Contains(got, `"body":"payload"`) {
		t.Fatalf("network body = %s", got)
	}
	if got := h.text(h.call(55, "read", map[string]any{"max_chars": 200})); !strings.Contains(got, "Form") {
		t.Fatalf("read = %q", got)
	}
	if got := h.text(h.call(56, "grep", map[string]any{"pattern": "Form"})); !strings.Contains(got, "Form") {
		t.Fatalf("grep = %q", got)
	}
	if got := h.text(h.call(57, "route", map[string]any{"pattern": "*hdr*", "body": "ok", "headers": map[string]any{"X-Kite": "yes"}, "delay_ms": 10})); !strings.Contains(got, "Routed") {
		t.Fatalf("route advanced = %q", got)
	}
	if got := h.text(h.call(58, "list_routes", map[string]any{})); !strings.Contains(got, "*hdr*") {
		t.Fatalf("route list = %q", got)
	}
	if !h.isError(h.call(59, "route", map[string]any{"pattern": "*x*", "action": "nope"})) {
		t.Fatal("unknown route action should be a tool error")
	}
	_ = h.call(60, "unroute", map[string]any{"pattern": "*hdr*"})
	origin := h.text(h.call(61, "evaluate", map[string]any{"script": "location.origin"}))
	statePath := "state-e2e.json"
	if got := h.text(h.call(62, "save_state", map[string]any{"path": statePath, "origins": []string{origin}})); !strings.Contains(got, "Saved") {
		t.Fatalf("save state = %q", got)
	}
	defer func() { _ = os.Remove(filepath.Join("tmp", statePath)) }()
	tracePath := "e2e/trace.json"
	if got := h.text(h.call(63, "trace_start", map[string]any{})); !strings.Contains(got, "Trace started") {
		t.Fatalf("trace start = %q", got)
	}
	_ = h.call(64, "wait", map[string]any{"time": 0.1})
	if got := h.text(h.call(65, "trace_stop", map[string]any{"path": tracePath})); !strings.Contains(got, "Saved trace") {
		t.Fatalf("trace stop = %q", got)
	}
	traceAbs := filepath.Join(h.outDir, filepath.FromSlash(tracePath))
	if st, err := os.Stat(traceAbs); err != nil || st.Size() < 100 {
		t.Fatalf("trace file: %v", err)
	}
	if got := h.text(h.call(74, "trace_analyze", map[string]any{"path": tracePath})); !strings.Contains(got, "eventCount") {
		t.Fatalf("trace insight = %q", got)
	}
	exportPath := "e2e/trace-exported.json"
	if got := h.text(h.call(75, "trace_export", map[string]any{"path": tracePath, "out": exportPath, "url": "https://example.com", "title": "Example"})); !strings.Contains(got, "Exported trace") {
		t.Fatalf("trace export = %q", got)
	}
	exportAbs := filepath.Join(h.outDir, filepath.FromSlash(exportPath))
	if b, err := os.ReadFile(exportAbs); err != nil || !strings.Contains(string(b), "traceEvents") {
		t.Fatalf("exported trace file: %v", err)
	}
	scDir := "e2e/screencast"
	scAbs := filepath.Join(h.outDir, filepath.FromSlash(scDir))
	if got := h.text(h.call(66, "screencast_start", map[string]any{"format": "png", "max_width": 320, "max_height": 200})); !strings.Contains(got, "started") {
		t.Fatalf("screencast start = %q", got)
	}
	_ = h.call(67, "evaluate", map[string]any{"script": "document.body.style.background = 'red'"})
	_ = h.call(68, "wait", map[string]any{"time": 0.3})
	videoArgs := map[string]any{"dir": scDir}
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		videoArgs["video"] = true
	}
	stopMsg := h.text(h.call(69, "screencast_stop", videoArgs))
	if !strings.Contains(stopMsg, "frames") {
		t.Fatalf("screencast stop = %q", stopMsg)
	}
	if videoArgs["video"] == true && !strings.Contains(stopMsg, "video.mp4") {
		t.Fatalf("screencast video = %q", stopMsg)
	}
	scEntries, err := os.ReadDir(scAbs)
	if err != nil || len(scEntries) == 0 {
		t.Fatalf("screencast frames: %v %d", err, len(scEntries))
	}
	if got := h.text(h.call(70, "snapshot", map[string]any{"selector": "#q"})); !strings.Contains(got, "textbox") || strings.Contains(got, "heading") {
		t.Fatalf("scoped snapshot = %q", got)
	}
	snapPath := "e2e/snap.txt"
	if got := h.text(h.call(71, "snapshot", map[string]any{"save_to": snapPath})); !strings.Contains(got, "Snapshot saved to") {
		t.Fatalf("saved snapshot = %q", got)
	}
	if st, err := os.Stat(filepath.Join(h.outDir, filepath.FromSlash(snapPath))); err != nil || st.Size() < 10 {
		t.Fatalf("snapshot file: %v", err)
	}
	if resp := h.call(170, "evaluate", map[string]any{"script": "(() => { for (let i = 0; i < 80; i++) { const b = document.createElement('button'); b.textContent = 'pad-' + i + '-' + 'x'.repeat(40); document.body.appendChild(b); } return true; })()"}); h.isError(resp) {
		t.Fatalf("pad evaluate failed: %s", h.text(resp))
	}
	autosaved := h.text(h.call(72, "snapshot", map[string]any{"max_inline": 1024}))
	if !strings.Contains(autosaved, "Snapshot saved to") {
		t.Fatalf("auto-saved snapshot = %q", autosaved)
	}
	if m := regexp.MustCompile(`Snapshot saved to (\S+)`).FindStringSubmatch(autosaved); len(m) == 2 {
		defer func() { _ = os.Remove(m[1]) }()
	}
	heapPath := "e2e/heap.json"
	if got := h.text(h.call(73, "heap_snapshot", map[string]any{"path": heapPath})); !strings.Contains(got, "Saved heap snapshot") {
		t.Fatalf("heap snapshot = %q", got)
	}
	if st, err := os.Stat(filepath.Join(h.outDir, filepath.FromSlash(heapPath))); err != nil || st.Size() < 1000 {
		t.Fatalf("heap file: %v", err)
	}
	lhPath := "e2e/lh.json"
	if got := h.text(h.call(76, "lighthouse_audit", map[string]any{"url": srvURL, "path": lhPath, "categories": []string{"accessibility"}})); !strings.Contains(got, "Saved Lighthouse report") {
		t.Fatalf("lighthouse = %q", got)
	}
	if st, err := os.Stat(filepath.Join(h.outDir, filepath.FromSlash(lhPath))); err != nil || st.Size() < 1000 {
		t.Fatalf("lighthouse file: %v", err)
	}
	if con := h.text(h.call(16, "list_console_messages", map[string]any{})); !strings.Contains(con, "page-ready") {
		t.Fatalf("console = %q", con)
	}

	// extended tool surface: press, get_html, fill_form, selector, hover,
	// scroll, file_upload, reload
	snap := h.text(h.call(17, "snapshot", map[string]any{}))
	searchRef := refFor(t, snap, `textbox "Search"`)
	secondRef := refFor(t, snap, `textbox "Second"`)
	uploadRef := refFor(t, snap, `textbox "Upload"`)
	selectRef := refFor(t, snap, `combobox`)

	if got := h.text(h.call(18, "press_key", map[string]any{"key": "Tab"})); got != "Pressed Tab" {
		t.Fatalf("press = %q", got)
	}
	if got := h.text(h.call(19, "get_html", map[string]any{})); !strings.Contains(got, "<html") {
		t.Fatalf("get_html = %.80q", got)
	}
	if got := h.text(h.call(20, "fill_form", map[string]any{"fields": []any{
		map[string]any{"ref": searchRef, "value": "batch1"},
		map[string]any{"ref": secondRef, "value": "batch2"},
	}})); !strings.Contains(got, `"filled":2`) {
		t.Fatalf("fill_form = %q", got)
	}
	if got := h.text(h.call(21, "get_attribute", map[string]any{"ref": searchRef, "name": "value"})); got != "batch1" {
		t.Fatalf("value = %q", got)
	}
	if got := h.text(h.call(22, "select_option", map[string]any{"ref": selectRef, "values": []any{"b"}})); got != `["b"]` {
		t.Fatalf("selector = %q", got)
	}
	if h.isError(h.call(23, "hover", map[string]any{"ref": searchRef})) {
		t.Fatal("hover failed")
	}
	if got := h.text(h.call(24, "scroll", map[string]any{"ref": searchRef})); got != "Scrolled" {
		t.Fatalf("scroll = %q", got)
	}
	upload := filepath.Join(h.uploadRoot, "upload.txt")
	if err := os.WriteFile(upload, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := h.text(h.call(25, "upload_file", map[string]any{"ref": uploadRef, "paths": []any{upload}})); got != "Files set" {
		t.Fatalf("file_upload = %q", got)
	}
	if got := h.text(h.call(26, "evaluate", map[string]any{"script": "document.getElementById('f').files.length"})); got != "1" {
		t.Fatalf("files.length = %q", got)
	}
	if got := h.text(h.call(27, "reload", map[string]any{})); got != "Reloaded" {
		t.Fatalf("reload = %q", got)
	}
}

var refRe = regexp.MustCompile(`\[ref=(e\d+)\]`)

func refFor(t *testing.T, snap, label string) string {
	t.Helper()
	for _, line := range strings.Split(snap, "\n") {
		if strings.Contains(line, label) {
			if m := refRe.FindStringSubmatch(line); len(m) == 2 {
				return m[1]
			}
		}
	}
	t.Fatalf("no ref for %s in:\n%s", label, snap)
	return ""
}

func TestMCPFrames(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()

	// F-13: list_frames is registered and snapshot exposes the frame option.
	h.send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	listResult, _ := h.recv()["result"].(map[string]any)
	tools, _ := listResult["tools"].([]any)
	hasFrames, hasFrameProp := false, false
	for _, raw := range tools {
		tool, _ := raw.(map[string]any)
		switch tool["name"] {
		case "list_frames":
			hasFrames = true
		case "snapshot":
			schema, _ := tool["inputSchema"].(map[string]any)
			props, _ := schema["properties"].(map[string]any)
			_, hasFrameProp = props["frame"]
		}
	}
	if !hasFrames || !hasFrameProp {
		t.Fatalf("tools/list: list_frames=%v snapshot.frame=%v", hasFrames, hasFrameProp)
	}

	if got := h.text(h.call(2, "navigate", map[string]any{"url": srvURL + "/frames"})); !strings.Contains(got, "Navigated") {
		t.Fatalf("navigate = %q", got)
	}
	ready := false
	for i := 0; i < 60; i++ {
		got := h.text(h.call(3+i, "evaluate", map[string]any{"script": "(() => { const f = document.getElementById('f1'); return !!(f && f.contentDocument && f.contentDocument.getElementById('fi')); })()"}))
		if got == "true" {
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatal("iframe never became ready")
	}

	framesText := h.text(h.call(100, "list_frames", map[string]any{}))
	var frames []map[string]any
	if err := json.Unmarshal([]byte(framesText), &frames); err != nil {
		t.Fatalf("list_frames json: %v (%q)", err, framesText)
	}
	if len(frames) != 2 || frames[0]["ref"] != "main" || frames[1]["ref"] != "f1" ||
		frames[1]["same_origin"] != true || frames[1]["parent"] != "main" {
		t.Fatalf("list_frames = %s", framesText)
	}

	// F-14: snapshot scoped to f1, action through its refs.
	snap := h.text(h.call(101, "snapshot", map[string]any{"frame": "f1"}))
	if !strings.Contains(snap, `textbox "Frame field"`) || !strings.Contains(snap, `button "Frame B"`) {
		t.Fatalf("frame snapshot = %q", snap)
	}
	if strings.Contains(snap, "Top field") || strings.Contains(snap, "Frames") {
		t.Fatalf("frame snapshot leaked top page: %q", snap)
	}
	ref := refFor(t, snap, `textbox "Frame field"`)
	if h.isError(h.call(102, "fill", map[string]any{"ref": ref, "value": "in-frame"})) {
		t.Fatal("frame fill failed")
	}
	if got := h.text(h.call(103, "evaluate", map[string]any{"script": "document.getElementById('f1').contentDocument.getElementById('fi').value"})); got != "in-frame" {
		t.Fatalf("frame fill value = %q", got)
	}

	// F-15: unknown frame is a tool error.
	bad := h.call(104, "snapshot", map[string]any{"frame": "f9"})
	if !h.isError(bad) || !strings.Contains(h.text(bad), "not found") {
		t.Fatalf("unknown frame result = %v", bad)
	}
}

func TestValidateCDPEndpoint(t *testing.T) {
	valid := []string{
		"",
		"ws://127.0.0.1:9222/devtools/browser/abc",
		"wss://remote.example.com/devtools/browser/abc",
		"http://127.0.0.1:9222",
	}
	for _, u := range valid {
		if err := validateCDPEndpoint(u); err != nil {
			t.Errorf("validateCDPEndpoint(%q) = %v, want nil", u, err)
		}
	}
	invalid := []string{
		"file:///etc/passwd",
		"ftp://127.0.0.1:9222",
		"ws:///nohost",
		"://bad",
		"ws://127.0.0.1:9222/bad\npath",
	}
	for _, u := range invalid {
		if err := validateCDPEndpoint(u); err == nil {
			t.Errorf("validateCDPEndpoint(%q) = nil, want error", u)
		}
	}
}

func TestToolCallTimeoutSelection(t *testing.T) {
	s := New(Options{})
	if got := s.toolTimeout("click", nil); got != 30*time.Second {
		t.Fatalf("default click timeout = %v, want 30s", got)
	}
	if got := s.toolTimeout("navigate", nil); got != 3*time.Minute {
		t.Fatalf("default navigate timeout = %v, want 3m", got)
	}
	if got := s.toolTimeout("wait", map[string]any{"timeout_ms": float64(240000)}); got < 240*time.Second {
		t.Fatalf("wait timeout with timeout_ms = %v, want >= 240s", got)
	}
	s2 := New(Options{CallTimeout: 5 * time.Second})
	if got := s2.toolTimeout("click", nil); got != 5*time.Second {
		t.Fatalf("custom click timeout = %v, want 5s", got)
	}
}

func TestInitializeNegotiationAndInstructions(t *testing.T) {
	s := New(Options{})
	resp := s.handle(context.Background(), request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":"2025-03-26"}`),
	})
	m, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("unexpected initialize result: %T", resp.Result)
	}
	if m["protocolVersion"] != "2025-03-26" {
		t.Fatalf("protocolVersion = %v, want 2025-03-26", m["protocolVersion"])
	}
	if instr, _ := m["instructions"].(string); instr == "" {
		t.Fatal("expected non-empty instructions in initialize result")
	}
}

func TestEvaluateArgsAndBatch(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})

	got := callOKText(t, h, 2, "evaluate", map[string]any{
		"script": "(a, b) => a + b",
		"args":   []any{19, 23},
	})
	if got != "42" {
		t.Fatalf("evaluate with args = %q, want 42", got)
	}

	batch := callOKText(t, h, 3, "evaluate_batch", map[string]any{
		"scripts": []any{"1 + 1", "2 * 3", "'ok'"},
	})
	var out []any
	if err := json.Unmarshal([]byte(batch), &out); err != nil {
		t.Fatalf("unmarshal evaluate_batch: %v (%q)", err, batch)
	}
	if len(out) != 3 || fmt.Sprint(out[0]) != "2" || fmt.Sprint(out[1]) != "6" || fmt.Sprint(out[2]) != "ok" {
		t.Fatalf("evaluate_batch = %+v", out)
	}
}

func TestToolErrorStructuredContent(t *testing.T) {
	res := toolError(fmt.Errorf("proxy http://alice:secretpass@127.0.0.1:8080 failed"))
	if !res.IsError {
		t.Fatal("expected IsError=true")
	}
	if strings.Contains(res.Content[0].Text, "secretpass") {
		t.Fatalf("secret leaked in text: %q", res.Content[0].Text)
	}
	sc, ok := res.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("expected StructuredContent map, got %T", res.StructuredContent)
	}
	if sc["code"] != "proxy_failed" || sc["retryable"] != true {
		t.Fatalf("StructuredContent = %+v", sc)
	}
	if strings.Contains(fmt.Sprint(sc["message"]), "secretpass") {
		t.Fatalf("secret leaked in StructuredContent: %+v", sc)
	}
}

func TestToolsListGoldenSchemaAndNewToolsCoverage(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	tools := listTools(t, h, 1)
	if len(tools) != 81 {
		t.Fatalf("tools/list len = %d, want 81", len(tools))
	}
	for _, tool := range tools {
		name, _ := tool["name"].(string)
		if name == "" {
			t.Fatal("tool with empty name in tools/list")
		}
		if desc, _ := tool["description"].(string); desc == "" {
			t.Errorf("tool %q missing description", name)
		}
		schema, ok := tool["inputSchema"].(map[string]any)
		if !ok || schema["type"] != "object" {
			t.Errorf("tool %q invalid inputSchema: %+v", name, tool["inputSchema"])
		}
		if _, hasProps := schema["properties"].(map[string]any); !hasProps {
			t.Errorf("tool %q inputSchema missing properties", name)
		}
	}

	callOKText(t, h, 2, "navigate", map[string]any{"url": srvURL})
	if got := callOKText(t, h, 3, "performance_metrics", map[string]any{}); !strings.Contains(got, "Timestamp") && !strings.Contains(got, "Documents") {
		t.Fatalf("performance_metrics = %q", got)
	}
	if got := callOKText(t, h, 4, "web_vitals", map[string]any{}); !strings.Contains(got, "ttfb_ms") {
		t.Fatalf("web_vitals = %q", got)
	}
	if got := callOKText(t, h, 5, "check_challenge", map[string]any{}); !strings.Contains(got, `"detected":false`) {
		t.Fatalf("check_challenge = %q", got)
	}
	if got := callOKText(t, h, 6, "fingerprint_report", map[string]any{}); !strings.Contains(got, `"stealth"`) {
		t.Fatalf("fingerprint_report = %q", got)
	}
	if got := callOKText(t, h, 7, "export_har", map[string]any{}); !strings.Contains(got, "Saved HAR") {
		t.Fatalf("export_har = %q", got)
	}
	if got := callOKText(t, h, 8, "downloads", map[string]any{"action": "list"}); got != "[]" {
		t.Fatalf("downloads list = %q", got)
	}
	callErrorText(t, h, 9, "downloads", map[string]any{"action": "get", "guid": "missing"})
}
