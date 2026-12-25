package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCappedBuffer(t *testing.T) {
	b := &cappedBuffer{max: 8}
	if _, err := b.Write([]byte("12345")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write([]byte("67890")); err != nil {
		t.Fatal(err)
	}
	if got := b.String(); len(got) > 8 || got != "12345678" {
		t.Fatalf("cappedBuffer = %q (len=%d), want 12345678", got, len(got))
	}
}

func TestHasFlagAndMergeDisableSpoofing(t *testing.T) {
	args := []string{"--headless", "--disable-blink-features=FooBar"}
	if !hasFlag(args, "--headless") {
		t.Fatal("hasFlag should match --headless")
	}
	if !hasFlag(args, "--disable-blink-features") {
		t.Fatal("hasFlag should match prefix --disable-blink-features=")
	}
	if hasFlag(args, "--proxy-server") {
		t.Fatal("hasFlag should not match missing flag")
	}

	merged := mergeDisableSpoofing([]string{"--headless", "--disable-spoofing=canvas", "--disable-spoofing=font,canvas"})
	joined := strings.Join(merged, " ")
	if !strings.Contains(joined, "--disable-spoofing=canvas,font") {
		t.Fatalf("mergeDisableSpoofing = %v", merged)
	}
}

func TestFreePortAndIsFileAndClose(t *testing.T) {
	port, err := freePort()
	if err != nil || port <= 0 {
		t.Fatalf("freePort = %d err=%v", port, err)
	}

	dir := t.TempDir()
	if isFile(dir) {
		t.Fatal("isFile should be false for directory")
	}
	f := filepath.Join(dir, "x.txt")
	if err := os.WriteFile(f, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !isFile(f) {
		t.Fatal("isFile should be true for regular file")
	}

	var b Browser
	if err := b.Close(); err != nil {
		t.Fatalf("Close on empty Browser should not fail: %v", err)
	}
}
