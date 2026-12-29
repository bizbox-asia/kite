package mcp

import (
	"os"
	"path/filepath"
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

func TestOutputPropsAndDeliverForFindCookiesStorage(t *testing.T) {
	outDir := t.TempDir()
	h, baseURL := newHarnessWith(t, Options{OutputDir: outDir})
	defer h.stop()
	h.initialize()

	// Every deliverTextOutput-backed tool exposes the output delivery props.
	tools := listTools(t, h, 1)
	for _, name := range []string{"find", "get_cookies", "local_storage", "session_storage", "evaluate", "evaluate_batch", "read", "grep"} {
		tl := toolByName(tools, name)
		if tl == nil {
			t.Fatalf("tool %s missing from tools/list", name)
		}
		props, _ := tl["inputSchema"].(map[string]any)["properties"].(map[string]any)
		for _, prop := range []string{"save_to", "max_inline", "offset", "max_chars"} {
			if props[prop] == nil {
				t.Errorf("tool %s schema missing %q", name, prop)
			}
		}
	}

	h.call(2, "navigate", map[string]any{"url": baseURL})
	h.call(3, "snapshot", map[string]any{})

	// find save_to + offset/max_chars
	if res := h.call(4, "find", map[string]any{"pattern": "Search", "save_to": "out/find.json"}); h.isError(res) {
		t.Fatalf("find save_to failed: %s", h.text(res))
	}
	findData, err := os.ReadFile(filepath.Join(outDir, "out", "find.json"))
	if err != nil || !strings.Contains(string(findData), "Search") {
		t.Fatalf("find save_to file = %q err=%v", string(findData), err)
	}
	if got := h.text(h.call(5, "find", map[string]any{"pattern": "Search", "offset": 0, "max_chars": 1})); !strings.HasPrefix(got, "[") || !strings.Contains(got, "pass offset=1") {
		t.Fatalf("find paginated = %q, want first char of JSON array with footer", got)
	}

	// local_storage get all with save_to + per-key read
	if res := h.call(6, "local_storage", map[string]any{"key": "k1", "value": "v1"}); h.isError(res) {
		t.Fatalf("local_storage set failed: %s", h.text(res))
	}
	if got := h.text(h.call(7, "local_storage", map[string]any{"key": "k1"})); got != "v1" {
		t.Fatalf("local_storage key read = %q", got)
	}
	if got := h.text(h.call(15, "local_storage", map[string]any{"key": "k1", "offset": 0, "max_chars": 1})); !strings.HasPrefix(got, "v") || !strings.Contains(got, "pass offset=1") {
		t.Fatalf("local_storage paginated = %q, want v with footer", got)
	}
	if res := h.call(8, "local_storage", map[string]any{"save_to": "out/local.json"}); h.isError(res) {
		t.Fatalf("local_storage save_to failed: %s", h.text(res))
	}
	localData, err := os.ReadFile(filepath.Join(outDir, "out", "local.json"))
	if err != nil || !strings.Contains(string(localData), `"k1":"v1"`) {
		t.Fatalf("local_storage save_to file = %q err=%v", string(localData), err)
	}

	// session_storage set/get + save_to
	if res := h.call(9, "session_storage", map[string]any{"key": "s1", "value": "sv1"}); h.isError(res) {
		t.Fatalf("session_storage set failed: %s", h.text(res))
	}
	if got := h.text(h.call(10, "session_storage", map[string]any{"key": "s1"})); got != "sv1" {
		t.Fatalf("session_storage key read = %q", got)
	}
	if res := h.call(11, "session_storage", map[string]any{"save_to": "out/session.json"}); h.isError(res) {
		t.Fatalf("session_storage save_to failed: %s", h.text(res))
	}
	sessData, err := os.ReadFile(filepath.Join(outDir, "out", "session.json"))
	if err != nil || !strings.Contains(string(sessData), `"s1":"sv1"`) {
		t.Fatalf("session_storage save_to file = %q err=%v", string(sessData), err)
	}

	// get_cookies with save_to
	h.call(12, "set_cookies", map[string]any{"cookies": []any{
		map[string]any{"name": "c1", "value": "cv1", "url": baseURL},
	}})
	if res := h.call(13, "get_cookies", map[string]any{"name": "c1", "save_to": "out/cookies.json"}); h.isError(res) {
		t.Fatalf("get_cookies save_to failed: %s", h.text(res))
	}
	cookieData, err := os.ReadFile(filepath.Join(outDir, "out", "cookies.json"))
	if err != nil || !strings.Contains(string(cookieData), `"c1"`) {
		t.Fatalf("get_cookies save_to file = %q err=%v", string(cookieData), err)
	}
}
