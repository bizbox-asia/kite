// Package launcher starts a Chromium-family browser and resolves its
// DevTools endpoint (WebSocket port or CDP pipe).
package launcher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Options controls how the browser is started.
type Options struct {
	BinPath         string
	UserDataDir     string
	Headless        bool
	NoSandbox       bool
	Proxy           string
	Locale          string
	ExtraArgs       []string
	AllowUnsafeArgs bool
	KeepProfile     bool

	// Pipe uses --remote-debugging-pipe instead of a WebSocket port
	// (fds 3/4 on Unix, inherited handles on Windows).
	Pipe bool
}

// Browser is a running browser process.
type Browser struct {
	cmd         *exec.Cmd
	UserDataDir string
	Port        int
	WSURL       string
	// Pipe is set instead of WSURL when Options.Pipe was used.
	Pipe io.ReadWriteCloser

	keepProfile bool
	ownDir      bool
	done        chan struct{}
	waitErr     error
	closeOnce   sync.Once
	closeErr    error
}

// LookPath finds a Chromium-family browser. KITE_BROWSER overrides the search.
func LookPath() (string, bool) {
	if p := os.Getenv("KITE_BROWSER"); p != "" {
		if isFile(p) {
			return p, true
		}
	}
	candidates := []string{
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates,
			filepath.Join(local, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(local, `BraveSoftware\Brave-Browser\Application\brave.exe`),
		)
	}
	if runtime.GOOS != "windows" {
		candidates = append(candidates,
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/usr/bin/google-chrome",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/usr/bin/brave-browser",
		)
	}
	for _, c := range candidates {
		if isFile(c) {
			return c, true
		}
	}
	for _, name := range []string{"chrome", "google-chrome", "chromium", "chromium-browser", "brave", "msedge"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, true
		}
	}
	return "", false
}

// ValidateExtraArgs rejects Chromium flags that bypass Kite's security or
// confinement controls unless allowUnsafe is true.
func ValidateExtraArgs(args []string, allowUnsafe bool) error {
	if allowUnsafe {
		return nil
	}
	denyPrefixes := []string{
		"--remote-allow-origins",
		"--remote-debugging-port",
		"--remote-debugging-address",
		"--remote-debugging-pipe",
		"--user-data-dir",
		"--disable-web-security",
		"--allow-running-insecure-content",
		"--load-extension",
		"--disable-extensions-except",
		"--no-sandbox",
		"--ignore-certificate-errors",
		"--proxy-pac-url",
		"--proxy-bypass-list",
		"--host-resolver-rules",
		"--js-flags",
		"--log-net-log",
		"--crash-dumps-dir",
		"--disk-cache-dir",
	}
	for _, raw := range args {
		a := strings.TrimSpace(raw)
		if a == "" {
			continue
		}
		lower := strings.ToLower(a)
		for _, p := range denyPrefixes {
			if lower == p || strings.HasPrefix(lower, p+"=") {
				return fmt.Errorf("unsafe browser flag %q rejected (pass --allow-unsafe-args to override)", raw)
			}
		}
		if strings.HasPrefix(lower, "--proxy-server=") {
			val := strings.TrimPrefix(a, a[:len("--proxy-server=")])
			if strings.Contains(val, "@") {
				return fmt.Errorf("unsafe --proxy-server with embedded credentials rejected (use Kite proxy option instead)")
			}
		}
	}
	return nil
}

// ScrubEnv filters environ to a minimal allowlist of OS/browser variables so
// host API keys and tokens are not inherited by child processes.
func ScrubEnv(environ []string) []string {
	allowExact := map[string]bool{
		"PATH": true, "HOME": true, "USERPROFILE": true, "HOMEDRIVE": true, "HOMEPATH": true,
		"SYSTEMROOT": true, "WINDIR": true, "COMSPEC": true, "PATHEXT": true,
		"TEMP": true, "TMP": true, "TMPDIR": true,
		"LOCALAPPDATA": true, "APPDATA": true, "PROGRAMFILES": true, "PROGRAMFILES(X86)": true,
		"PROGRAMDATA": true, "COMMONPROGRAMFILES": true,
		"DISPLAY": true, "WAYLAND_DISPLAY": true, "XAUTHORITY": true, "DBUS_SESSION_BUS_ADDRESS": true,
		"LANG": true, "TZ": true, "SSL_CERT_FILE": true, "SSL_CERT_DIR": true,
		"KITE_BROWSER": true, "FONTCONFIG_PATH": true, "FONTCONFIG_FILE": true,
	}
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		idx := strings.IndexByte(kv, '=')
		if idx <= 0 {
			continue
		}
		upper := strings.ToUpper(kv[:idx])
		if allowExact[upper] || strings.HasPrefix(upper, "XDG_") || strings.HasPrefix(upper, "LC_") {
			out = append(out, kv)
		}
	}
	return out
}

// Launch starts a browser and waits until its DevTools endpoint is ready.
func Launch(ctx context.Context, opts Options) (*Browser, error) {
	if err := ValidateExtraArgs(opts.ExtraArgs, opts.AllowUnsafeArgs); err != nil {
		return nil, err
	}
	bin := opts.BinPath
	if bin == "" {
		var ok bool
		bin, ok = LookPath()
		if !ok {
			return nil, errors.New("no Chromium browser found: set BinPath or KITE_BROWSER")
		}
	}

	dir := opts.UserDataDir
	ownDir := false
	if dir == "" {
		var err error
		dir, err = os.MkdirTemp("", "kite-profile-")
		if err != nil {
			return nil, err
		}
		ownDir = true
	}

	debugPort := 0
	if !opts.Pipe {
		removeStaleDevToolsPort(dir)
		port, err := freePort()
		if err != nil {
			return nil, err
		}
		debugPort = port
	}
	args := launchArgs(opts, dir, debugPort)

	var pipe *pipePair
	var inR, inW, outR, outW *os.File
	if opts.Pipe {
		var err error
		inR, inW, err = os.Pipe()
		if err != nil {
			return nil, err
		}
		outR, outW, err = os.Pipe()
		if err != nil {
			_ = inR.Close()
			_ = inW.Close()
			return nil, err
		}
		args = append(args, pipeArgs(inR, outW)...)
		pipe = &pipePair{r: outR, w: inW}
	}

	cmd := exec.Command(bin, args...)
	cmd.Env = ScrubEnv(os.Environ())
	stderr := &cappedBuffer{max: 64 << 10}
	cmd.Stderr = stderr
	if opts.Pipe {
		if err := configurePipe(cmd, inR, inW, outR, outW); err != nil {
			_ = pipe.Close()
			_ = inR.Close()
			_ = outW.Close()
			return nil, err
		}
	}
	if err := cmd.Start(); err != nil {
		if opts.Pipe {
			_ = pipe.Close()
			_ = inR.Close()
			_ = outW.Close()
		}
		if ownDir && !opts.KeepProfile {
			_ = os.RemoveAll(dir)
		}
		return nil, fmt.Errorf("start %s: %w", bin, err)
	}
	if opts.Pipe {
		_ = inR.Close()
		_ = outW.Close()
	}

	var pipeIO io.ReadWriteCloser
	if pipe != nil {
		pipeIO = pipe
	}
	b := &Browser{
		cmd:         cmd,
		UserDataDir: dir,
		Pipe:        pipeIO,
		Port:        debugPort,
		keepProfile: opts.KeepProfile,
		ownDir:      ownDir,
		done:        make(chan struct{}),
	}
	go func() {
		b.waitErr = cmd.Wait()
		close(b.done)
	}()

	if opts.Pipe {
		return b, nil
	}

	if err := b.waitReady(ctx, stderr); err != nil {
		_ = cmd.Process.Kill()
		<-b.done
		if ownDir && !opts.KeepProfile {
			_ = os.RemoveAll(dir)
		}
		return nil, err
	}
	return b, nil
}

// pipePair exposes the inherited CDP pipe ends as one ReadWriteCloser.
type pipePair struct {
	r *os.File
	w *os.File
}

func (p *pipePair) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipePair) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *pipePair) Close() error {
	err := p.w.Close()
	if e := p.r.Close(); err == nil {
		err = e
	}
	return err
}

func (b *Browser) waitReady(ctx context.Context, stderr *cappedBuffer) error {
	path := filepath.Join(b.UserDataDir, "DevToolsActivePort")
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-b.done:
			return fmt.Errorf("browser exited during startup: %v: %s", b.waitErr, stderr.String())
		default:
		}

		if data, err := os.ReadFile(path); err == nil {
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) >= 2 {
				port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
				if err == nil {
					b.Port = port
					b.WSURL = fmt.Sprintf("ws://127.0.0.1:%d%s", port, strings.TrimSpace(lines[1]))
					return nil
				}
			}
		}
		// With an explicitly assigned port Chromium may not write
		// DevToolsActivePort; ask the HTTP endpoint instead.
		if b.Port != 0 {
			if ws := probeVersion(b.Port); ws != "" {
				b.WSURL = ws
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout waiting for DevToolsActivePort in %s: %s", b.UserDataDir, stderr.String())
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Close stops the browser and removes the temporary profile (unless kept).
func (b *Browser) Close() error {
	b.closeOnce.Do(func() {
		if b.Pipe != nil {
			_ = b.Pipe.Close()
			b.Pipe = nil
		}
		exited := b.done == nil
		if b.done != nil {
			select {
			case <-b.done:
				exited = true
			case <-time.After(500 * time.Millisecond):
			}
		}
		if !exited && b.cmd != nil && b.cmd.Process != nil {
			_ = b.cmd.Process.Kill()
			select {
			case <-b.done:
				exited = true
			case <-time.After(5 * time.Second):
			}
		}
		var errs []error
		if exited && b.waitErr != nil && !isExpectedExit(b.waitErr) {
			errs = append(errs, b.waitErr)
		}
		// Never delete the profile directory while the browser process may still be running.
		if exited && b.ownDir && !b.keepProfile && b.UserDataDir != "" {
			if err := os.RemoveAll(b.UserDataDir); err != nil && !os.IsNotExist(err) {
				errs = append(errs, err)
			}
		}
		b.closeErr = errors.Join(errs...)
	})
	return b.closeErr
}

func isExpectedExit(err error) bool {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return true
	}
	return false
}

func removeStaleDevToolsPort(dir string) {
	if dir == "" {
		return
	}
	_ = os.Remove(filepath.Join(dir, "DevToolsActivePort"))
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// launchArgs assembles the Chromium command line (before pipe handles).
// debugPort 0 means the pipe transport, so no remote-debugging port is added.
func launchArgs(opts Options, dir string, debugPort int) []string {
	args := []string{
		"--user-data-dir=" + dir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-backgrounding-occluded-windows",
		"--disable-renderer-backgrounding",
		"--disable-features=CalculateNativeWinOcclusion,HttpsUpgrades",
		"--disable-dev-shm-usage",
		"--mute-audio",
	}
	if debugPort != 0 {
		args = append(args, fmt.Sprintf("--remote-debugging-port=%d", debugPort))
	}
	if opts.Headless {
		args = append(args, "--headless=new")
	}
	if opts.NoSandbox {
		args = append(args, "--no-sandbox")
	}
	proxy := opts.Proxy
	if proxy == "" {
		for _, a := range opts.ExtraArgs {
			if strings.HasPrefix(a, "--proxy-server=") {
				proxy = strings.TrimPrefix(a, "--proxy-server=")
				break
			}
		}
	}
	if opts.Proxy != "" {
		args = append(args, "--proxy-server="+opts.Proxy)
	}
	if proxy != "" && !hasFlag(args, "--webrtc-ip-handling-policy") && !hasFlag(opts.ExtraArgs, "--webrtc-ip-handling-policy") && !hasFlag(opts.ExtraArgs, "--force-webrtc-ip-handling-policy") {
		args = append(args, "--webrtc-ip-handling-policy=disable_non_proxied_udp")
	}
	if opts.Locale != "" && !hasFlag(args, "--lang") && !hasFlag(opts.ExtraArgs, "--lang") {
		args = append(args, "--lang="+opts.Locale)
	}
	if !hasFlag(args, "--window-size") && !hasFlag(opts.ExtraArgs, "--window-size") {
		args = append(args, "--window-size=1440,900")
	}
	args = append(args, opts.ExtraArgs...)
	args = mergeDisableSpoofing(args)
	return append(args, "about:blank")
}

// mergeDisableSpoofing collapses repeated --disable-spoofing flags into one.
// Chromium keeps only the last occurrence, so passing =canvas and =font as
// separate flags silently re-enables the earlier spoof (measured: canvas
// spoof back on -> renderer crash). Values are merged in first-seen order.
func mergeDisableSpoofing(args []string) []string {
	const flag = "--disable-spoofing="
	first := -1
	var merged []string
	seen := map[string]bool{}
	for i, a := range args {
		if !strings.HasPrefix(a, flag) {
			continue
		}
		if first == -1 {
			first = i
		}
		for _, v := range strings.Split(strings.TrimPrefix(a, flag), ",") {
			v = strings.TrimSpace(v)
			if v == "" || seen[v] {
				continue
			}
			seen[v] = true
			merged = append(merged, v)
		}
	}
	if first == -1 || len(merged) == 0 {
		return args
	}
	out := make([]string, 0, len(args))
	for i, a := range args {
		switch {
		case strings.HasPrefix(a, flag):
			if i == first {
				out = append(out, flag+strings.Join(merged, ","))
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

// hasFlag reports whether args already contains flag, either bare or as
// flag=value.
func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag || strings.HasPrefix(a, flag+"=") {
			return true
		}
	}
	return false
}

// freePort reserves and releases a local TCP port for --remote-debugging-port.
// A concrete port keeps navigator.webdriver false; port 0 turns it on.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

var probeHTTPClient = &http.Client{Timeout: 500 * time.Millisecond}

// probeVersion returns the browser WebSocket URL from /json/version, or ""
// while the endpoint is still unavailable.
func probeVersion(port int) string {
	resp, err := probeHTTPClient.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var v struct {
		WS string `json:"webSocketDebuggerUrl"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&v) != nil {
		return ""
	}
	return v.WS
}

// cappedBuffer keeps the first max bytes written to it.
type cappedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := c.max - c.buf.Len(); room > 0 {
		if len(p) > room {
			c.buf.Write(p[:room])
		} else {
			c.buf.Write(p)
		}
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}
