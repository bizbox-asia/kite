package mcp

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestAdversarialAllToolsNoPanic(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
	defer func() { _ = s.Close() }()

	// Use an already-cancelled context so tools that attempt to launch a browser
	// fail fast without spawning Chrome while still exercising arg validation.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	adversarialPayloads := []map[string]any{
		nil,
		{},
		{"ref": 123, "url": []any{1, 2}, "value": true, "paths": "not-json", "timeout_ms": -999},
		{"action": "\x00bad", "max_inline": math.Inf(1), "offset": -1, "max_chars": -1},
		{"selector": "", "pattern": "***", "fields": "{bad-json", "scripts": []any{1, 2, 3}},
	}

	for _, d := range toolDefs() {
		for i, args := range adversarialPayloads {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("tool %q panicked on adversarial payload #%d: %v", d.Name, i, r)
					}
				}()
				cctx, ccancel := context.WithTimeout(ctx, 100*time.Millisecond)
				_, _ = s.callTool(cctx, d.Name, args)
				ccancel()
			}()
		}
	}
}

func FuzzMCPHandleJSONRPC(f *testing.F) {
	f.Add([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`))
	f.Add([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	f.Add([]byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":"bad"}`))
	f.Add([]byte(`{"jsonrpc":"2.0","id":null,"method":"unknown"}`))
	f.Add([]byte(`{}`))

	s := New(Options{OutputDir: f.TempDir()})
	defer func() { _ = s.Close() }()

	f.Fuzz(func(t *testing.T, data []byte) {
		var req request
		if err := json.Unmarshal(data, &req); err != nil {
			return
		}
		if req.Method == "tools/call" {
			return
		}
		_ = s.handle(context.Background(), req)
	})
}

func FuzzPathPolicyOutputPath(f *testing.F) {
	f.Add("ok.txt")
	f.Add("../escape.txt")
	f.Add("..\\..\\Startup\\x.bat")
	f.Add("CON.txt")
	f.Add("a\x00b.txt")
	f.Add("/dev/stdout")
	f.Add(`\\server\share\x`)

	p := PathPolicy{Root: f.TempDir()}
	f.Fuzz(func(t *testing.T, rel string) {
		_, _ = p.OutputPath(rel)
		_, _ = p.ReadPath(rel)
	})
}
