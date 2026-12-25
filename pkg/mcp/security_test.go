package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPLighthouseURLValidation(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	payloads := []string{
		"https://example.com/& calc.exe",
		"file:///C:/Windows/win.ini",
		"--output-path=x",
	}
	for i, payload := range payloads {
		msg := callErrorText(t, h, 10+i, "lighthouse_audit", map[string]any{"url": payload, "path": "lh.json"})
		if !strings.Contains(strings.ToLower(msg), "invalid") || !strings.Contains(msg, "URL") {
			t.Errorf("payload %q error = %q", payload, msg)
		}
		if _, err := os.Stat(filepath.Join(root, "lh.json")); !os.IsNotExist(err) {
			t.Fatalf("lh.json was created for payload %q: %v", payload, err)
		}
		if got := callOKText(t, h, 100+i, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
			t.Fatalf("server not alive after %q: %q", payload, got)
		}
	}
}
