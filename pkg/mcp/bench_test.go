package mcp

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/pkg/kite"
)

// mcpBench drives a real Server over io.Pipe with JSON-RPC framing, so the
// benchmarks include the exact stdio request/response path used by clients.
type mcpBench struct {
	b    *testing.B
	enc  *json.Encoder
	dec  *json.Decoder
	inW  *io.PipeWriter
	done chan error
	id   int
	url  string
}

func newMCPBench(b *testing.B, opts Options) *mcpBench {
	b.Helper()
	if _, ok := launcher.LookPath(); !ok {
		b.Skip("no chromium browser")
	}
	if opts.OutputDir == "" {
		opts.OutputDir = b.TempDir()
	}
	opts.AllowPrivateNet = true
	if opts.BrowserOptions == nil {
		opts.BrowserOptions = []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
		}
	}
	srvURL := newFixtureServer(b)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := New(opts)
	done := make(chan error, 1)
	go func() {
		err := s.Serve(context.Background(), inR, outW)
		_ = outW.Close()
		done <- err
	}()
	h := &mcpBench{
		b:    b,
		enc:  json.NewEncoder(inW),
		dec:  json.NewDecoder(outR),
		inW:  inW,
		done: done,
		url:  srvURL,
	}
	b.Cleanup(func() {
		_ = inW.Close()
		select {
		case err := <-done:
			if err != nil {
				b.Errorf("mcp serve: %v", err)
			}
		case <-time.After(30 * time.Second):
			b.Error("mcp server did not stop after stdin closed")
		}
	})
	h.initialize()
	return h
}

func (h *mcpBench) initialize() {
	h.b.Helper()
	h.request("initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "bench", "version": "1"},
	})
	if err := h.enc.Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		h.b.Fatal(err)
	}
}

func (h *mcpBench) request(method string, params any) map[string]any {
	h.b.Helper()
	h.id++
	req := map[string]any{"jsonrpc": "2.0", "id": h.id, "method": method}
	if params != nil {
		req["params"] = params
	}
	if err := h.enc.Encode(req); err != nil {
		h.b.Fatal(err)
	}
	var resp map[string]any
	if err := h.dec.Decode(&resp); err != nil {
		h.b.Fatal(err)
	}
	return resp
}

func (h *mcpBench) call(name string, args map[string]any) map[string]any {
	h.b.Helper()
	return h.request("tools/call", map[string]any{"name": name, "arguments": args})
}

func (h *mcpBench) callText(name string, args map[string]any) string {
	h.b.Helper()
	resp := h.call(name, args)
	if resp["error"] != nil {
		h.b.Fatalf("%s RPC error: %v", name, resp["error"])
	}
	res, _ := resp["result"].(map[string]any)
	if res == nil {
		h.b.Fatalf("%s: missing result: %v", name, resp)
	}
	if isErr, _ := res["isError"].(bool); isErr {
		h.b.Fatalf("%s tool error: %v", name, res["content"])
	}
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		return ""
	}
	block, _ := content[0].(map[string]any)
	text, _ := block["text"].(string)
	return text
}

func benchRef(b *testing.B, snap, label string) string {
	b.Helper()
	for _, line := range strings.Split(snap, "\n") {
		if strings.Contains(line, label) {
			if m := refRe.FindStringSubmatch(line); len(m) == 2 {
				return m[1]
			}
		}
	}
	b.Fatalf("no ref for %s in:\n%s", label, snap)
	return ""
}

func BenchmarkMCPPing(b *testing.B) {
	h := newMCPBench(b, Options{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if resp := h.request("ping", nil); resp["error"] != nil {
			b.Fatal(resp["error"])
		}
	}
}

func BenchmarkMCPToolsList(b *testing.B) {
	h := newMCPBench(b, Options{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if resp := h.request("tools/list", nil); resp["error"] != nil {
			b.Fatal(resp["error"])
		}
	}
}

func BenchmarkMCPNavigateNoSettle(b *testing.B) {
	settle := false
	h := newMCPBench(b, Options{NavigateSettle: &settle})
	h.callText("navigate", map[string]any{"url": h.url})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := h.callText("navigate", map[string]any{"url": h.url}); got == "" {
			b.Fatal("empty navigate response")
		}
	}
}

func BenchmarkMCPEval(b *testing.B) {
	h := newMCPBench(b, Options{})
	h.callText("navigate", map[string]any{"url": h.url})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := h.callText("evaluate", map[string]any{"script": "1 + 1"}); got != "2" {
			b.Fatalf("evaluate = %q, want 2", got)
		}
	}
}

func BenchmarkMCPFindCached(b *testing.B) {
	h := newMCPBench(b, Options{})
	h.callText("navigate", map[string]any{"url": h.url})
	h.callText("snapshot", map[string]any{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := h.callText("find", map[string]any{"pattern": "Search"}); got == "" {
			b.Fatal("empty find response")
		}
	}
}

func BenchmarkMCPGetAttributeCached(b *testing.B) {
	h := newMCPBench(b, Options{})
	h.callText("navigate", map[string]any{"url": h.url})
	ref := benchRef(b, h.callText("snapshot", map[string]any{}), `textbox "Search"`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := h.callText("get_attribute", map[string]any{"ref": ref, "name": "placeholder"}); got != "Search" {
			b.Fatalf("placeholder = %q, want Search", got)
		}
	}
}

func BenchmarkMCPRead(b *testing.B) {
	h := newMCPBench(b, Options{})
	h.callText("navigate", map[string]any{"url": h.url + "/longread"})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := h.callText("read", map[string]any{}); got == "" {
			b.Fatal("empty read response")
		}
	}
}

func BenchmarkMCPActFill(b *testing.B) {
	h := newMCPBench(b, Options{})
	h.callText("navigate", map[string]any{"url": h.url})
	ref := benchRef(b, h.callText("snapshot", map[string]any{}), `textbox "Search"`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := h.callText("act", map[string]any{"action": "fill", "ref": ref, "value": "hello"}); got == "" {
			b.Fatal("empty act response")
		}
	}
}

// BenchmarkCallToolFindDirect measures the server-side dispatch + core Find +
// JSON result marshaling without stdio framing, to separate MCP framing cost
// from tool work.
func BenchmarkCallToolFindDirect(b *testing.B) {
	ctx := context.Background()
	s := New(Options{
		OutputDir: b.TempDir(),
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
		},
	})
	b.Cleanup(func() { _ = s.Close() })
	url := newFixtureServer(b)
	if _, rpcErr := s.callTool(ctx, "navigate", map[string]any{"url": url}); rpcErr != nil {
		b.Fatal(rpcErr)
	}
	if _, rpcErr := s.callTool(ctx, "snapshot", map[string]any{}); rpcErr != nil {
		b.Fatal(rpcErr)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, rpcErr := s.callTool(ctx, "find", map[string]any{"pattern": "Search"})
		if rpcErr != nil || res.IsError {
			b.Fatalf("find: %+v rpcErr=%v", res, rpcErr)
		}
	}
}
