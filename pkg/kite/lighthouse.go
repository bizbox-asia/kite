package kite

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	"github.com/bizbox-asia/kite/internal/launcher"
)

// LighthouseOptions configures LighthouseAudit.
type LighthouseOptions struct {
	// Categories restricts the Lighthouse categories: performance,
	// accessibility, best-practices, seo, pwa (default: Lighthouse's own set).
	Categories []string
	// ChromeFlags are passed to the Chrome that Lighthouse launches.
	ChromeFlags string
	// BinPath overrides the lighthouse executable (KITE_LIGHTHOUSE also works).
	BinPath string
	// AllowUserInfo permits credentials in the audited URL.
	AllowUserInfo bool
	// NoSandbox passes --no-sandbox to the Chrome launched by Lighthouse.
	NoSandbox bool
}

func lighthouseChromeFlags(opt LighthouseOptions) string {
	if opt.ChromeFlags != "" {
		return opt.ChromeFlags
	}
	if opt.NoSandbox {
		return "--headless=new --no-sandbox --disable-gpu"
	}
	return "--headless=new --disable-gpu"
}

var validLighthouseCategories = map[string]bool{
	"performance":    true,
	"accessibility":  true,
	"best-practices": true,
	"seo":            true,
	"pwa":            true,
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

// ValidateLighthouseURL checks that raw is a safe http(s) URL that may be
// passed to Lighthouse. An optional LighthouseOptions can allow userinfo.
func ValidateLighthouseURL(raw string, opts ...LighthouseOptions) error {
	opt := LighthouseOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if raw == "" {
		return errors.New("invalid lighthouse URL: empty")
	}
	if strings.HasPrefix(raw, "-") {
		return fmt.Errorf("invalid lighthouse URL %q: must not start with '-'", raw)
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return fmt.Errorf("invalid lighthouse URL %q: control character or whitespace", raw)
		}
	}
	if strings.ContainsAny(raw, "<>|^\"`") {
		return fmt.Errorf("invalid lighthouse URL %q: contains an unsafe character", raw)
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] == '%' {
			if i+2 >= len(raw) || !isHexDigit(raw[i+1]) || !isHexDigit(raw[i+2]) {
				return fmt.Errorf("invalid lighthouse URL %q: invalid percent escape", raw)
			}
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid lighthouse URL %q: %w", raw, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("invalid lighthouse URL %q: scheme must be http or https", raw)
	}
	if u.Host == "" || u.Hostname() == "" {
		return fmt.Errorf("invalid lighthouse URL %q: missing host", raw)
	}
	if u.User != nil && !opt.AllowUserInfo {
		return fmt.Errorf("invalid lighthouse URL %q: userinfo is not allowed", raw)
	}
	if err := validateLighthouseHost(u.Hostname()); err != nil {
		return fmt.Errorf("invalid lighthouse URL %q: %w", raw, err)
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("invalid lighthouse URL %q: invalid port %q", raw, port)
		}
	}
	return nil
}

func validateLighthouseHost(host string) error {
	if host == "" {
		return errors.New("empty host")
	}
	for _, r := range host {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '.' || r == ':' {
			continue
		}
		return fmt.Errorf("invalid host character %q", r)
	}
	return nil
}

// ValidateLighthouseCategories checks that every category is one of
// performance, accessibility, best-practices, seo or pwa.
func ValidateLighthouseCategories(cats []string) error {
	for _, c := range cats {
		if !validLighthouseCategories[c] {
			return fmt.Errorf("invalid lighthouse category %q", c)
		}
	}
	return nil
}

func validateLighthouseCategories(cats []string) error { return ValidateLighthouseCategories(cats) }

// LighthouseAudit runs Lighthouse against url, writes the JSON report to
// outPath and returns the report bytes. Lighthouse launches its own browser.
func LighthouseAudit(ctx context.Context, url, outPath string, opts ...LighthouseOptions) ([]byte, error) {
	opt := LighthouseOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if err := ValidateLighthouseURL(url, opt); err != nil {
		return nil, err
	}
	if err := validateLighthouseCategories(opt.Categories); err != nil {
		return nil, err
	}
	bin := opt.BinPath
	if bin == "" {
		bin = os.Getenv("KITE_LIGHTHOUSE")
	}
	if bin == "" {
		var err error
		bin, err = exec.LookPath("lighthouse")
		if err != nil {
			return nil, fmt.Errorf("lighthouse audit: lighthouse not found (npm install -g lighthouse): %w", err)
		}
	}
	if outPath == "" {
		outPath = filepath.Join("tmp", "lighthouse", "lh.json")
	}
	if strings.HasPrefix(filepath.Base(outPath), "-") {
		return nil, fmt.Errorf("lighthouse audit: invalid output path %q", outPath)
	}
	tmpDir, err := os.MkdirTemp("", "kite-lh-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	_ = os.Chmod(tmpDir, 0o700)
	tmpOut := filepath.Join(tmpDir, "lh.json")
	chromeFlags := lighthouseChromeFlags(opt)
	if opt.ChromeFlags != "" {
		if err := launcher.ValidateExtraArgs(strings.Fields(opt.ChromeFlags), false); err != nil {
			return nil, fmt.Errorf("lighthouse chrome_flags: %w", err)
		}
	}
	args := []string{
		url,
		"--output=json",
		"--output-path=" + tmpOut,
		"--chrome-flags=" + chromeFlags,
		"--quiet",
	}
	if len(opt.Categories) > 0 {
		args = append(args, "--only-categories="+strings.Join(opt.Categories, ","))
	}

	cmd, err := lighthouseCommand(ctx, bin, args...)
	if err != nil {
		return nil, err
	}
	stderr := &limitedBuffer{max: 64 * 1024}
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		msg := RedactSecrets(strings.TrimSpace(stderr.buf.String()))
		if len(msg) > 500 {
			msg = msg[len(msg)-500:]
		}
		return nil, fmt.Errorf("lighthouse audit: %w: %s", err, msg)
	}
	data, err := os.ReadFile(tmpOut)
	if err != nil {
		return nil, err
	}
	if err := writeFileAtomic0600(outPath, data); err != nil {
		return nil, err
	}
	return data, nil
}

var dp0JSRe = regexp.MustCompile(`(?i)%dp0%[\\/]([^"\r\n]+\.js)`)

// resolveNpmShim resolves a Windows npm .cmd shim to node.exe plus the CLI
// JavaScript entry point so no untrusted argument ever passes through cmd.exe.
func resolveNpmShim(bin string) (node, script string, err error) {
	abs, err := filepath.Abs(bin)
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", "", fmt.Errorf("lighthouse: read shim %q: %w", bin, err)
	}
	dir := filepath.Dir(abs)
	if m := dp0JSRe.FindSubmatch(data); len(m) == 2 {
		rel := strings.ReplaceAll(string(m[1]), `\`, `/`)
		candidate := filepath.Join(dir, filepath.FromSlash(rel))
		if fi, statErr := os.Stat(candidate); statErr == nil && fi.Mode().IsRegular() {
			script = candidate
		}
	}
	if script == "" {
		base := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
		candidate := filepath.Join(dir, "node_modules", base, "cli", "index.js")
		if fi, statErr := os.Stat(candidate); statErr == nil && fi.Mode().IsRegular() {
			script = candidate
		}
	}
	if script == "" {
		return "", "", fmt.Errorf("lighthouse: cannot safely resolve Windows shim %q without cmd.exe; set KITE_LIGHTHOUSE or BinPath to a native executable", bin)
	}
	if local := filepath.Join(dir, "node.exe"); fileExists(local) {
		return local, script, nil
	}
	if found, lookErr := exec.LookPath("node"); lookErr == nil {
		return found, script, nil
	}
	return "", "", fmt.Errorf("lighthouse: cannot resolve npm shim %q: node executable not found", bin)
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

func lighthouseCommand(ctx context.Context, bin string, args ...string) (*exec.Cmd, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		switch strings.ToLower(filepath.Ext(bin)) {
		case ".cmd", ".bat":
			node, script, err := resolveNpmShim(bin)
			if err != nil {
				return nil, err
			}
			cmd = exec.CommandContext(ctx, node, append([]string{script}, args...)...)
		}
	}
	if cmd == nil {
		cmd = exec.CommandContext(ctx, bin, args...)
	}
	cmd.Env = scrubChildEnv(os.Environ())
	return cmd, nil
}

// commandContext builds a command without ever routing arguments through
// cmd.exe. For unresolvable Windows .cmd/.bat shims it returns a directly
// invoked command (which fails to start) rather than a shell command.
func commandContext(ctx context.Context, bin string, args ...string) *exec.Cmd {
	cmd, err := lighthouseCommand(ctx, bin, args...)
	if err != nil {
		return exec.CommandContext(ctx, bin, args...)
	}
	return cmd
}
