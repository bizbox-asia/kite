package mcp

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMCPResourcesAndToolTimeouts(t *testing.T) {
	outDir := t.TempDir()
	h, baseURL := newHarnessWith(t, Options{OutputDir: outDir})
	h.initialize()

	// 1. Save a text artifact and a binary PNG artifact
	if err := os.MkdirAll(filepath.Join(outDir, "notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "notes", "hi.txt"), []byte("hello-resource"), 0o600); err != nil {
		t.Fatal(err)
	}
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	if err := os.WriteFile(filepath.Join(outDir, "notes", "pic.png"), png, 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. resources/list
	h.send(map[string]any{"jsonrpc": "2.0", "id": 10, "method": "resources/list"})
	rList := h.recv()
	resMap, _ := rList["result"].(map[string]any)
	resources, _ := resMap["resources"].([]any)
	if len(resources) < 2 {
		t.Fatalf("expected >=2 resources, got %#v", rList)
	}

	// 3. resources/read text + binary blob
	h.send(map[string]any{"jsonrpc": "2.0", "id": 11, "method": "resources/read", "params": map[string]any{"uri": "kite://artifacts/notes/hi.txt"}})
	rTxt := h.recv()
	cTxt, _ := rTxt["result"].(map[string]any)["contents"].([]any)
	if len(cTxt) != 1 || cTxt[0].(map[string]any)["text"] != "hello-resource" {
		t.Fatalf("unexpected text resource: %#v", rTxt)
	}

	h.send(map[string]any{"jsonrpc": "2.0", "id": 12, "method": "resources/read", "params": map[string]any{"uri": "kite://artifacts/notes/pic.png"}})
	rPng := h.recv()
	cPng, _ := rPng["result"].(map[string]any)["contents"].([]any)
	if len(cPng) != 1 || cPng[0].(map[string]any)["blob"] != base64.StdEncoding.EncodeToString(png) {
		t.Fatalf("unexpected png blob resource: %#v", rPng)
	}

	// 4. Traversal rejected
	h.send(map[string]any{"jsonrpc": "2.0", "id": 13, "method": "resources/read", "params": map[string]any{"uri": "kite://artifacts/../secret.txt"}})
	rBad := h.recv()
	if rBad["error"] == nil {
		t.Fatalf("expected error on traversal URI, got %#v", rBad)
	}

	// 5. Dynamic page resource
	h.call(14, "navigate", map[string]any{"url": baseURL})
	h.send(map[string]any{"jsonrpc": "2.0", "id": 15, "method": "resources/read", "params": map[string]any{"uri": "kite://page/current/read"}})
	rPage := h.recv()
	if rPage["error"] != nil {
		t.Fatalf("kite://page/current/read failed: %#v", rPage)
	}

	// 6. toolTimeout 3m floor for slow tools
	s := New(Options{})
	for _, nm := range []string{"pdf", "heap_snapshot", "export_har", "screenshot"} {
		if d := s.toolTimeout(nm, nil); d < 3*time.Minute {
			t.Errorf("toolTimeout(%q) = %v, want >= 3m", nm, d)
		}
	}
	if d := s.toolTimeout("read", map[string]any{"scroll_steps": 3.0}); d < 3*time.Minute {
		t.Errorf("toolTimeout(read scroll_steps=3) = %v, want >= 3m", d)
	}
	if d := s.toolTimeout("read", nil); d != 30*time.Second {
		t.Errorf("toolTimeout(plain read) = %v, want 30s", d)
	}
	_ = json.Valid
	_ = strings.Contains
}
