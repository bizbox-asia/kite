package mcp

import (
	"os"
	"strings"
	"testing"
)

func TestUnifiedMaxInlineBounds(t *testing.T) {
	if got, err := parseMaxInlineArg(nil); err != nil || got != 65536 {
		t.Fatalf("default max_inline = %d err=%v, want 65536", got, err)
	}
	if _, err := parseMaxInlineArg(map[string]any{"max_inline": float64(512)}); err == nil {
		t.Fatal("expected max_inline < 1024 to fail")
	}
	if _, err := parseMaxInlineArg(map[string]any{"max_inline": float64(5 * 1024 * 1024)}); err == nil {
		t.Fatal("expected max_inline > 4 MiB to fail")
	}
}

func TestDeliverTextOutputSaveToAndAutoSave(t *testing.T) {
	dir := t.TempDir()
	s := New(Options{OutputDir: dir})

	// Explicit save_to
	res := s.deliverTextOutput(map[string]any{"save_to": "out/data.txt"}, "auto/fallback.txt", "hello world")
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	if !strings.Contains(res.Content[0].Text, "Saved") {
		t.Fatalf("expected Saved message, got %q", res.Content[0].Text)
	}

	// Traversal rejected
	bad := s.deliverTextOutput(map[string]any{"save_to": "../escape.txt"}, "auto/fallback.txt", "hello")
	if !bad.IsError {
		t.Fatal("expected traversal save_to to fail")
	}

	// Auto-save when > max_inline
	big := strings.Repeat("a", 2048)
	auto := s.deliverTextOutput(map[string]any{"max_inline": float64(1024)}, "auto/big.txt", big)
	if auto.IsError {
		t.Fatalf("auto-save failed: %+v", auto)
	}
	if !strings.Contains(auto.Content[0].Text, "Saved") {
		t.Fatalf("expected auto-save path in output, got %q", auto.Content[0].Text)
	}
	if _, err := os.Stat(dir + "/auto/big.txt"); err != nil {
		t.Fatalf("expected auto-saved file at %s/auto/big.txt: %v", dir, err)
	}
}
