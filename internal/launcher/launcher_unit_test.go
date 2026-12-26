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

func TestLaunchArgsNoRemoteAllowOrigins(t *testing.T) {
	args := launchArgs(Options{Headless: true}, t.TempDir(), 9222)
	for _, a := range args {
		if strings.HasPrefix(a, "--remote-allow-origins") {
			t.Fatalf("launchArgs must not emit %q", a)
		}
	}
}

func TestValidateExtraArgs(t *testing.T) {
	bad := []string{
		"--remote-allow-origins=*",
		"--remote-debugging-port=9222",
		"--remote-debugging-address=0.0.0.0",
		"--remote-debugging-pipe",
		"--user-data-dir=/tmp/evil",
		"--disable-web-security",
		"--allow-running-insecure-content",
		"--load-extension=/tmp/ext",
		"--disable-extensions-except=/tmp/ext",
	}
	for _, flag := range bad {
		if err := ValidateExtraArgs([]string{flag}, false); err == nil {
			t.Errorf("ValidateExtraArgs(%q, false) = nil, want error", flag)
		}
		if err := ValidateExtraArgs([]string{flag}, true); err != nil {
			t.Errorf("ValidateExtraArgs(%q, true) = %v, want nil", flag, err)
		}
	}
	if err := ValidateExtraArgs([]string{"--proxy-server=http://alice:pw@127.0.0.1:8080"}, false); err == nil {
		t.Fatal("expected --proxy-server with embedded credentials to be rejected")
	}
	if err := ValidateExtraArgs([]string{"--fingerprint=1234", "--window-size=1280,720"}, false); err != nil {
		t.Fatalf("safe extra args failed: %v", err)
	}
}

func TestBrowserCloseIdempotentAndSafe(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "prof")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	close(done)
	b := &Browser{
		UserDataDir: dir,
		ownDir:      true,
		done:        done,
	}
	if err := b.Close(); err != nil {
		t.Fatalf("first Close failed: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected profile dir %s to be removed after exited Close", dir)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}

	// If process is still alive (done not closed), profile dir must not be removed.
	aliveDir := filepath.Join(t.TempDir(), "alive-prof")
	if err := os.MkdirAll(aliveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	aliveDone := make(chan struct{})
	bAlive := &Browser{
		UserDataDir: aliveDir,
		ownDir:      true,
		done:        aliveDone,
	}
	_ = bAlive.Close()
	if _, err := os.Stat(aliveDir); err != nil {
		t.Fatalf("expected alive profile dir %s to remain intact, stat err=%v", aliveDir, err)
	}
}

func TestCleanStaleDevToolsActivePort(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, "DevToolsActivePort")
	if err := os.WriteFile(stale, []byte("9999\n/devtools/browser/stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	removeStaleDevToolsPort(dir)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("expected stale DevToolsActivePort to be removed, err=%v", err)
	}
}
