package launcher

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestHelperProcess is not a real test: it is re-executed as a child process by
// TestKillProcessTreeKillsChildren and TestCloseKillsProcessTree.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("KITE_LAUNCHER_HELPER") != "1" {
		return
	}
	if os.Getenv("KITE_LAUNCHER_GRANDCHILD") == "1" {
		for {
			time.Sleep(time.Second)
		}
	}
	goFile := os.Getenv("KITE_LAUNCHER_GOFILE")
	grandPIDFile := os.Getenv("KITE_LAUNCHER_GRANDCHILDPID")
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(goFile); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), "KITE_LAUNCHER_HELPER=1", "KITE_LAUNCHER_GRANDCHILD=1")
	if err := cmd.Start(); err != nil {
		os.Exit(2)
	}
	_ = os.WriteFile(grandPIDFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	for {
		time.Sleep(time.Second)
	}
}

func TestValidateExtraArgsRejectsSplitProxyServerCredentials(t *testing.T) {
	if err := ValidateExtraArgs([]string{"--proxy-server", "http://user:pass@127.0.0.1:8080"}, false); err == nil {
		t.Fatalf("expected split --proxy-server with credentials to be rejected")
	}
	if err := ValidateExtraArgs([]string{"--proxy-server", "http://127.0.0.1:8080"}, false); err != nil {
		t.Fatalf("unexpected error for credential-free split --proxy-server: %v", err)
	}
	args := launchArgs(Options{ExtraArgs: []string{"--proxy-server", "http://127.0.0.1:8080"}}, t.TempDir(), 0)
	if !slices.Contains(args, "--webrtc-ip-handling-policy=disable_non_proxied_udp") {
		t.Fatalf("expected WebRTC policy flag for split --proxy-server, got %v", args)
	}
}

func TestLaunchArgsWindowSizeFromProfile(t *testing.T) {
	line := strings.Join(launchArgs(Options{WindowSize: "1000,700"}, "profile", 0), " ")
	if !strings.Contains(line, "--window-size=1000,700") {
		t.Fatalf("missing profile window size: %s", line)
	}
	if strings.Contains(line, "--window-size=1440,900") {
		t.Fatalf("default window size should not be added when WindowSize is set: %s", line)
	}

	// Explicit ExtraArgs --window-size wins over the profile value.
	override := strings.Join(launchArgs(Options{
		WindowSize: "1000,700",
		ExtraArgs:  []string{"--window-size=1280,720"},
	}, "profile", 0), " ")
	if !strings.Contains(override, "--window-size=1280,720") || strings.Contains(override, "--window-size=1000,700") {
		t.Fatalf("explicit --window-size not preserved: %s", override)
	}
}

func TestIsPortCollisionStderr(t *testing.T) {
	cases := []string{
		`[123:456:0101/000000.000:ERROR:net\socket\tcp_socket_win.cc:590] bind() returned an error: Only one usage of each socket address (protocol/network address/port) is normally permitted. (0x2740)`,
		`[ERROR:content\browser\devtools\devtools_http_handler.cc:329] Cannot start http server for devtools.`,
		`[ERROR:socket_posix.cc] bind() failed: Address already in use (98)`,
		`Failed to start http server: Address already in use`,
	}
	for _, c := range cases {
		if !isPortCollisionStderr(c) {
			t.Errorf("isPortCollisionStderr(%q) = false, want true", c)
		}
	}
	if isPortCollisionStderr("DevTools listening on ws://127.0.0.1:9222/devtools/browser/x") {
		t.Error("normal startup output flagged as port collision")
	}
}

// TestLaunchRetriesOnPortCollision forces the first Launch attempt onto an
// occupied port (IPv4 + IPv6 loopback) and verifies Launch retries with a new
// port and succeeds.
func TestLaunchRetriesOnPortCollision(t *testing.T) {
	if _, ok := LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	// Occupy one port on both loopback families so Chromium cannot bind it.
	ln4, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln4.Close() }()
	port := ln4.Addr().(*net.TCPAddr).Port
	ln6, err := net.Listen("tcp6", fmt.Sprintf("[::1]:%d", port))
	if err != nil {
		// If IPv6 loopback is unavailable, the IPv4 collision still trips
		// Chromium's bind error on most platforms, but don't depend on it.
		t.Logf("ipv6 listen unavailable: %v", err)
	}
	if ln6 != nil {
		defer func() { _ = ln6.Close() }()
	}

	orig := freePortFunc
	var calls atomic.Int32
	freePortFunc = func() (int, error) {
		if calls.Add(1) == 1 {
			return port, nil
		}
		return freePort()
	}
	defer func() { freePortFunc = orig }()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, err := Launch(ctx, Options{Headless: true, NoSandbox: true})
	if err != nil {
		t.Fatalf("Launch did not retry on port collision: %v", err)
	}
	defer func() { _ = b.Close() }()
	if b.WSURL == "" {
		t.Fatal("Launch returned empty WSURL after retry")
	}
	if got := calls.Load(); got < 2 {
		t.Fatalf("freePort calls = %d, want >= 2 (retry expected)", got)
	}
	if b.Port == port {
		t.Fatalf("browser reused occupied port %d", port)
	}
}

// startHelperWithGrandchild starts TestHelperProcess which in turn spawns a
// grandchild process, waits until the grandchild pid is reported and alive,
// and returns the parent Browser handle plus the grandchild pid.
func startHelperWithGrandchild(t *testing.T) (*Browser, int) {
	t.Helper()
	dir := t.TempDir()
	goFile := filepath.Join(dir, "go")
	grandPIDFile := filepath.Join(dir, "grandchild.pid")

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(),
		"KITE_LAUNCHER_HELPER=1",
		"KITE_LAUNCHER_GOFILE="+goFile,
		"KITE_LAUNCHER_GRANDCHILDPID="+grandPIDFile,
	)
	configureProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	b := &Browser{cmd: cmd, done: make(chan struct{})}
	attachProcessTree(b)
	go func() {
		b.waitErr = cmd.Wait()
		close(b.done)
	}()
	t.Cleanup(func() {
		killProcessTree(b)
		releaseProcessTree(b)
		_ = os.Remove(goFile)
	})

	if err := os.WriteFile(goFile, []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	var grandPID int
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(grandPIDFile)
		if err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && pid > 0 {
				grandPID = pid
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if grandPID == 0 {
		t.Fatal("helper did not report grandchild pid")
	}
	aliveDeadline := time.Now().Add(5 * time.Second)
	for !ProcessAlive(grandPID) && time.Now().Before(aliveDeadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !ProcessAlive(grandPID) {
		t.Fatalf("grandchild %d not alive before kill", grandPID)
	}
	return b, grandPID
}

// TestKillProcessTreeKillsChildren verifies that the browser process and a
// child it spawns after startup are both terminated by killProcessTree.
func TestKillProcessTreeKillsChildren(t *testing.T) {
	b, grandPID := startHelperWithGrandchild(t)

	killProcessTree(b)
	select {
	case <-b.done:
	case <-time.After(10 * time.Second):
		t.Fatal("helper process did not exit after killProcessTree")
	}
	killDeadline := time.Now().Add(5 * time.Second)
	for ProcessAlive(grandPID) && time.Now().Before(killDeadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if ProcessAlive(grandPID) {
		t.Fatalf("grandchild %d still alive after killProcessTree", grandPID)
	}
}

// TestCloseKillsProcessTree verifies Browser.Close terminates both the process
// tree and its spawned children, removes the PID marker and the owned profile.
func TestCloseKillsProcessTree(t *testing.T) {
	b, grandPID := startHelperWithGrandchild(t)
	profileDir := t.TempDir()
	b.UserDataDir = profileDir
	b.ownDir = true
	writePIDMarker(profileDir, b.cmd.Process.Pid)
	pidPath := filepath.Join(profileDir, PidFileName)
	parentPID := b.cmd.Process.Pid

	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-b.done:
	default:
		t.Fatal("browser process did not exit after Close")
	}
	deadline := time.Now().Add(5 * time.Second)
	for ProcessAlive(grandPID) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if ProcessAlive(grandPID) {
		t.Fatalf("grandchild %d still alive after Close", grandPID)
	}
	if ProcessAlive(parentPID) {
		t.Fatalf("browser process %d still alive after Close", parentPID)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("PID marker still present after Close (err=%v)", err)
	}
	if _, err := os.Stat(profileDir); !os.IsNotExist(err) {
		t.Fatalf("owned profile dir still present after Close (err=%v)", err)
	}
}

func TestLaunchWritesPIDMarkerAndCleansUp(t *testing.T) {
	if _, ok := LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, err := Launch(ctx, Options{Headless: true, NoSandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	pidPath := b.UserDataDir + string(os.PathSeparator) + PidFileName
	data, err := os.ReadFile(pidPath)
	if err != nil {
		_ = b.Close()
		t.Fatalf("PID marker not written: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		_ = b.Close()
		t.Fatalf("PID marker content = %q err=%v", string(data), err)
	}
	if !ProcessAlive(pid) {
		_ = b.Close()
		t.Fatalf("ProcessAlive(%d) = false, want true for running browser", pid)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("PID marker still present after Close (err=%v)", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for ProcessAlive(pid) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if ProcessAlive(pid) {
		t.Fatalf("browser process %d still alive after Close", pid)
	}
}
