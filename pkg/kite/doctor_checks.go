package kite

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

func checkBrowser(browserPath string, detect func() (string, bool)) DoctorCheck {
	const name = "browser"
	if browserPath != "" {
		return checkBrowserFile(name, browserPath, "--bin")
	}
	if env := os.Getenv("KITE_BROWSER"); env != "" {
		if res := checkBrowserFile(name, env, "KITE_BROWSER"); res.Status == StatusOK {
			return res
		} else if path, ok := detect(); ok {
			return DoctorCheck{
				Name:    name,
				Status:  StatusWarning,
				Message: fmt.Sprintf("%s; ignored, auto-detected %s", res.Message, path),
			}
		} else {
			return DoctorCheck{
				Name:    name,
				Status:  StatusError,
				Message: res.Message + "; auto-detection found no Chromium-family browser",
			}
		}
	}
	path, ok := detect()
	if !ok {
		return DoctorCheck{
			Name:    name,
			Status:  StatusError,
			Message: "no Chromium-family browser found; install Chrome, Brave, Edge or Chromium, or set KITE_BROWSER",
		}
	}
	return DoctorCheck{Name: name, Status: StatusOK, Message: "found browser: " + path}
}

func checkBrowserFile(name, path, source string) DoctorCheck {
	st, err := os.Stat(path)
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("%s=%q: %v", source, path, err)}
	}
	if st.IsDir() {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("%s=%q is a directory, not a browser executable", source, path)}
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("%s=%q is not executable", source, path)}
	}
	return DoctorCheck{Name: name, Status: StatusOK, Message: fmt.Sprintf("found browser via %s: %s", source, path)}
}

func checkCDP(ctx context.Context, endpoint string, timeout time.Duration, connect func(context.Context, string) (*Browser, error)) DoctorCheck {
	const name = "cdp"
	if !strings.HasPrefix(endpoint, "ws://") && !strings.HasPrefix(endpoint, "wss://") &&
		!strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("invalid CDP endpoint %q: must start with ws://, wss://, http://, or https://", endpoint)}
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	b, err := connect(cctx, endpoint)
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot connect to %s: %v", endpoint, err)}
	}
	defer func() { _ = b.Close() }()
	targets, err := b.ListTargets(cctx)
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("connected to %s but ListTargets failed: %v", endpoint, err)}
	}
	return DoctorCheck{Name: name, Status: StatusOK, Message: fmt.Sprintf("connected to %s (%d page target(s))", endpoint, len(targets))}
}

func checkDirectory(name, path string, fix bool) DoctorCheck {
	abs, err := filepath.Abs(path)
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("resolve %q: %v", path, err)}
	}
	st, err := os.Stat(abs)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if !fix {
			return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("%s does not exist yet (run with --fix to create it)", abs)}
		}
		if err := os.MkdirAll(abs, 0o700); err != nil {
			return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot create %s: %v", abs, err)}
		}
		return DoctorCheck{Name: name, Status: StatusFixed, Message: fmt.Sprintf("created %s (0700)", abs)}
	case err != nil:
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("stat %s: %v", abs, err)}
	case !st.IsDir():
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("%s exists but is not a directory", abs)}
	}

	probe, err := os.CreateTemp(abs, ".kite-doctor-*")
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("%s is not writable: %v", abs, err)}
	}
	probeName := probe.Name()
	_ = probe.Close()
	if err := os.Remove(probeName); err != nil {
		return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("wrote %s but could not remove it: %v", probeName, err)}
	}

	if runtime.GOOS != "windows" {
		perm := st.Mode().Perm()
		if perm&0o077 != 0 {
			if !fix {
				return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("%s has permissions %04o (wider than 0700; run with --fix to tighten)", abs, perm)}
			}
			if err := os.Chmod(abs, 0o700); err != nil {
				return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot tighten permissions of %s: %v", abs, err)}
			}
			return DoctorCheck{Name: name, Status: StatusFixed, Message: fmt.Sprintf("tightened permissions of %s from %04o to 0700", abs, perm)}
		}
	}
	return DoctorCheck{Name: name, Status: StatusOK, Message: fmt.Sprintf("%s exists and is writable", abs)}
}

func doctorUploadRoots(roots []string) ([]string, error) {
	if len(roots) == 0 {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("resolve current directory: %w", err)
		}
		return []string{filepath.Join(cwd, "uploads")}, nil
	}
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, fmt.Errorf("upload root %q: %w", root, err)
		}
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = real
		}
		out = append(out, abs)
	}
	if len(out) == 0 {
		return nil, errors.New("no upload root configured")
	}
	return out, nil
}

func newDoctorProfile(opts DoctorOptions) ProfileIdentity {
	now := time.Now().UTC()
	id := ProfileIdentity{
		Version:        1,
		ProfileID:      fmt.Sprintf("profile-%d", now.UnixNano()),
		CreatedAt:      now.Format(time.RFC3339Nano),
		Proxy:          opts.Proxy,
		Timezone:       opts.Timezone,
		Locale:         opts.Locale,
		AcceptLanguage: opts.AcceptLanguage,
		UserAgent:      opts.UserAgent,
	}
	if opts.ViewportWidth > 0 && opts.ViewportHeight > 0 {
		id.Viewport = fmt.Sprintf("%dx%d", opts.ViewportWidth, opts.ViewportHeight)
	}
	return id
}

// doctorProfileConfig mirrors the identity fields that resolveProfileForLaunch
// checks for conflicts with an existing kite-profile.json.
func doctorProfileConfig(opts DoctorOptions) config {
	return config{
		proxy:          opts.Proxy,
		timezone:       opts.Timezone,
		locale:         opts.Locale,
		acceptLanguage: opts.AcceptLanguage,
		userAgent:      opts.UserAgent,
		viewportW:      opts.ViewportWidth,
		viewportH:      opts.ViewportHeight,
	}
}

func validateBrowserProxy(raw string) error {
	if strings.ContainsAny(raw, " \t\r\n") {
		return fmt.Errorf("invalid proxy %q: whitespace is not allowed", raw)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid proxy %q: %v", raw, err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks4", "socks5", "socks5h":
	default:
		return fmt.Errorf("invalid proxy %q: scheme must be http, https, socks4, socks5 or socks5h", raw)
	}
	if u.Host == "" || u.Hostname() == "" {
		return fmt.Errorf("invalid proxy %q: missing host", raw)
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("invalid proxy %q: invalid port %q", raw, port)
		}
	}
	return nil
}

func redactProxy(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<invalid>"
	}
	return u.Redacted()
}

func checkBrowserConfig(opts DoctorOptions) DoctorCheck {
	const name = "browser-config"
	var issues []string
	proxy := opts.Proxy
	if proxy == "" {
		for _, a := range opts.ExtraArgs {
			if strings.HasPrefix(a, "--proxy-server=") {
				proxy = strings.TrimPrefix(a, "--proxy-server=")
				break
			}
		}
	}
	if proxy != "" {
		if err := validateBrowserProxy(proxy); err != nil {
			issues = append(issues, err.Error())
		}
	}
	if opts.Timezone != "" {
		if _, err := time.LoadLocation(opts.Timezone); err != nil {
			issues = append(issues, fmt.Sprintf("invalid timezone %q: %v", opts.Timezone, err))
		}
	}
	if opts.Locale != "" && strings.ContainsAny(opts.Locale, " \t\r\n") {
		issues = append(issues, fmt.Sprintf("invalid locale %q: whitespace is not allowed", opts.Locale))
	}
	if opts.UserAgent != "" && strings.ContainsAny(opts.UserAgent, "\r\n") {
		issues = append(issues, "invalid user-agent: newlines are not allowed")
	}
	for i, a := range opts.ExtraArgs {
		if strings.TrimSpace(a) == "" {
			issues = append(issues, fmt.Sprintf("extra-args[%d] is empty", i))
		}
	}
	if len(issues) > 0 {
		return DoctorCheck{Name: name, Status: StatusError, Message: "invalid browser configuration: " + strings.Join(issues, "; ")}
	}
	parts := make([]string, 0, 6)
	if proxy != "" {
		parts = append(parts, "proxy="+redactProxy(proxy))
	}
	if opts.Timezone != "" {
		parts = append(parts, "timezone="+opts.Timezone)
	}
	if opts.Locale != "" {
		parts = append(parts, "locale="+opts.Locale)
	}
	if opts.UserAgent != "" {
		parts = append(parts, "userAgent=set")
	}
	if opts.Pipe {
		parts = append(parts, "pipe=true (sets navigator.webdriver)")
	}
	if len(opts.ExtraArgs) > 0 {
		parts = append(parts, fmt.Sprintf("extraArgs=%d", len(opts.ExtraArgs)))
	}
	if len(parts) == 0 {
		return DoctorCheck{Name: name, Status: StatusSkipped, Message: "no browser identity flags provided"}
	}
	return DoctorCheck{Name: name, Status: StatusOK, Message: strings.Join(parts, ", ")}
}

func profileSummary(id ProfileIdentity) string {
	parts := make([]string, 0, 6)
	if id.ProfileID != "" {
		parts = append(parts, "profileId="+id.ProfileID)
	}
	if id.Timezone != "" {
		parts = append(parts, "timezone="+id.Timezone)
	}
	if id.Locale != "" {
		parts = append(parts, "locale="+id.Locale)
	}
	if id.AcceptLanguage != "" {
		parts = append(parts, "acceptLanguage="+id.AcceptLanguage)
	}
	if id.Proxy != "" {
		parts = append(parts, "proxy=set")
	}
	if id.UserAgent != "" {
		parts = append(parts, "userAgent=set")
	}
	if id.Viewport != "" {
		parts = append(parts, "viewport="+id.Viewport)
	}
	if len(parts) == 0 {
		return "empty identity"
	}
	return strings.Join(parts, ", ")
}

func checkProfile(dir string, fix bool, opts DoctorOptions) DoctorCheck {
	const name = "profile"
	abs, err := filepath.Abs(dir)
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("resolve %q: %v", dir, err)}
	}
	st, err := os.Stat(abs)
	if errors.Is(err, os.ErrNotExist) {
		if !fix {
			return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("%s does not exist (run with --fix to create a fresh profile)", abs)}
		}
		if err := os.MkdirAll(abs, 0o700); err != nil {
			return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot create %s: %v", abs, err)}
		}
		id := newDoctorProfile(opts)
		if err := WriteProfileIdentity(abs, id); err != nil {
			return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot write profile in %s: %v", abs, err)}
		}
		return DoctorCheck{Name: name, Status: StatusFixed, Message: fmt.Sprintf("created %s with kite-profile.json (%s)", abs, profileSummary(id))}
	}
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("stat %s: %v", abs, err)}
	}
	if !st.IsDir() {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("%s exists but is not a directory", abs)}
	}

	var fixes, warnings []string
	if entries, err := os.ReadDir(abs); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasPrefix(e.Name(), ".kite-profile-") || !strings.HasSuffix(e.Name(), ".tmp") {
				continue
			}
			p := filepath.Join(abs, e.Name())
			if !fix {
				warnings = append(warnings, "leftover temp file "+e.Name()+" (run with --fix to remove)")
				continue
			}
			if err := os.Remove(p); err != nil {
				warnings = append(warnings, fmt.Sprintf("cannot remove %s: %v", p, err))
			} else {
				fixes = append(fixes, "removed leftover "+e.Name())
			}
		}
	}

	id, readErr := ReadProfileIdentity(abs)
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			if !fix {
				return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("%s is missing (Launch fails until it exists; run with --fix or pass explicit identity options)", filepath.Join(abs, profileFileName))}
			}
			fresh := newDoctorProfile(opts)
			if err := WriteProfileIdentity(abs, fresh); err != nil {
				return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot create %s: %v", filepath.Join(abs, profileFileName), err)}
			}
			fixes = append(fixes, "created missing kite-profile.json")
			msg := fmt.Sprintf("%s: %s (%s)", abs, strings.Join(fixes, "; "), profileSummary(fresh))
			if len(warnings) > 0 {
				msg += "; warnings: " + strings.Join(warnings, "; ")
			}
			return DoctorCheck{Name: name, Status: StatusFixed, Message: msg}
		}
		if !fix {
			return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("invalid profile in %s: %v (run with --fix to back it up and create a fresh profile)", abs, readErr)}
		}
		profilePath := filepath.Join(abs, profileFileName)
		backup := filepath.Join(abs, fmt.Sprintf("%s.corrupt-%d", profileFileName, time.Now().UnixNano()))
		if err := os.Rename(profilePath, backup); err != nil {
			return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot back up invalid profile %s: %v", profilePath, err)}
		}
		fresh := newDoctorProfile(opts)
		if err := WriteProfileIdentity(abs, fresh); err != nil {
			return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("backed up invalid profile to %s but cannot write a new one: %v", backup, err)}
		}
		fixes = append(fixes, fmt.Sprintf("replaced invalid kite-profile.json (backup: %s)", backup))
		return DoctorCheck{Name: name, Status: StatusFixed, Message: fmt.Sprintf("%s: %s (%s)", abs, strings.Join(fixes, "; "), profileSummary(fresh))}
	}

	changed := false
	if id.ProfileID == "" || id.CreatedAt == "" {
		if !fix {
			warnings = append(warnings, "missing profileId or createdAt (run with --fix to repair)")
		} else {
			if id.ProfileID == "" {
				id.ProfileID = fmt.Sprintf("profile-%d", time.Now().UnixNano())
			}
			if id.CreatedAt == "" {
				id.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			}
			if err := WriteProfileIdentity(abs, id); err != nil {
				return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot repair %s: %v", filepath.Join(abs, profileFileName), err)}
			}
			changed = true
			fixes = append(fixes, "filled missing profileId/createdAt")
		}
	}

	profilePath := filepath.Join(abs, profileFileName)
	if runtime.GOOS != "windows" {
		if fst, err := os.Stat(profilePath); err == nil {
			if perm := fst.Mode().Perm(); perm&0o077 != 0 {
				if !fix {
					warnings = append(warnings, fmt.Sprintf("kite-profile.json permissions %04o are wider than 0600 (run with --fix)", perm))
				} else if err := os.Chmod(profilePath, 0o600); err != nil {
					return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot tighten %s: %v", profilePath, err)}
				} else {
					changed = true
					fixes = append(fixes, fmt.Sprintf("tightened kite-profile.json from %04o to 0600", perm))
				}
			}
		}
	}
	if id.Viewport != "" {
		if _, _, ok := parseViewport(id.Viewport); !ok {
			warnings = append(warnings, fmt.Sprintf("stored viewport %q is invalid (expected WxH); Launch ignores it", id.Viewport))
		}
	}
	if err := checkProfileConflict(id, doctorProfileConfig(opts)); err != nil {
		msg := fmt.Sprintf("%s: %v (fail-closed: pass matching identity flags or update the profile with profile_create)", abs, err)
		if len(fixes) > 0 {
			msg += "; applied fixes: " + strings.Join(fixes, "; ")
		}
		return DoctorCheck{Name: name, Status: StatusError, Message: msg}
	}

	if changed || len(fixes) > 0 {
		msg := fmt.Sprintf("%s: %s (%s)", abs, strings.Join(fixes, "; "), profileSummary(id))
		if len(warnings) > 0 {
			msg += "; warnings: " + strings.Join(warnings, "; ")
		}
		return DoctorCheck{Name: name, Status: StatusFixed, Message: msg}
	}
	if len(warnings) > 0 {
		return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("%s: %s (%s)", abs, strings.Join(warnings, "; "), profileSummary(id))}
	}
	return DoctorCheck{Name: name, Status: StatusOK, Message: fmt.Sprintf("valid profile at %s (%s)", abs, profileSummary(id))}
}

const tempProfilePrefix = "kite-profile-"

// tempProfileAlive reports whether a profile is still owned by a running
// browser, either via the PID marker written by launcher.Launch or via the
// DevTools port in DevToolsActivePort.
func tempProfileAlive(dir string) bool {
	if data, err := os.ReadFile(filepath.Join(dir, launcher.PidFileName)); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && launcher.ProcessAlive(pid) {
			return true
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "DevToolsActivePort"))
	if err != nil {
		return false
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		return false
	}
	port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || port < 1 || port > 65535 {
		return false
	}
	client := http.Client{Timeout: 300 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func directorySize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, infoErr := d.Info(); infoErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func checkTempProfiles(tempDir string, age time.Duration, fix bool) DoctorCheck {
	const name = "temp-profiles"
	if tempDir == "" {
		tempDir = os.TempDir()
	}
	abs, err := filepath.Abs(tempDir)
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("resolve temp dir %q: %v", tempDir, err)}
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusError, Message: fmt.Sprintf("cannot read temp dir %s: %v", abs, err)}
	}
	now := time.Now()
	stale := make([]string, 0, 4)
	var totalBytes int64
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), tempProfilePrefix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) < age {
			continue
		}
		dir := filepath.Join(abs, e.Name())
		if tempProfileAlive(dir) {
			continue
		}
		stale = append(stale, dir)
		totalBytes += directorySize(dir)
	}
	if len(stale) == 0 {
		return DoctorCheck{Name: name, Status: StatusOK, Message: fmt.Sprintf("no stale %s* directories in %s", tempProfilePrefix, abs)}
	}
	sort.Strings(stale)
	if !fix {
		return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("found %d stale %s* director%s in %s (%d bytes; run with --fix to remove)", len(stale), tempProfilePrefix, plural(len(stale), "y", "ies"), abs, totalBytes)}
	}
	removed := 0
	var firstErr error
	for _, dir := range stale {
		if err := os.RemoveAll(dir); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		removed++
	}
	if removed == 0 {
		return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("cannot remove %d stale %s* director%s: %v", len(stale), tempProfilePrefix, plural(len(stale), "y", "ies"), firstErr)}
	}
	if firstErr != nil {
		return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("removed %d/%d stale %s* directories from %s; %d bytes freed; error: %v", removed, len(stale), tempProfilePrefix, abs, totalBytes, firstErr)}
	}
	return DoctorCheck{Name: name, Status: StatusFixed, Message: fmt.Sprintf("removed %d stale %s* director%s from %s (%d bytes freed)", removed, tempProfilePrefix, plural(removed, "y", "ies"), abs, totalBytes)}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func checkOptionalTool(name, envVar, hint string, lookExec func(string) (string, error)) DoctorCheck {
	if env := os.Getenv(envVar); env != "" {
		st, err := os.Stat(env)
		if err != nil {
			return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("%s=%q does not exist (%s)", envVar, env, hint)}
		}
		if st.IsDir() {
			return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("%s=%q is a directory (%s)", envVar, env, hint)}
		}
		if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
			return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("%s=%q is not executable (%s)", envVar, env, hint)}
		}
		return DoctorCheck{Name: name, Status: StatusOK, Message: fmt.Sprintf("%s=%s", envVar, env)}
	}
	path, err := lookExec(name)
	if err != nil {
		return DoctorCheck{Name: name, Status: StatusWarning, Message: fmt.Sprintf("not found (%s)", hint)}
	}
	return DoctorCheck{Name: name, Status: StatusOK, Message: path}
}

func checkSmokeChecks(ctx context.Context, opts DoctorOptions) []DoctorCheck {
	const name = "browser-smoke"
	cctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	var stealth StealthReport
	try := func(noSandbox bool) error {
		launchOpts := []Option{WithHeadless(true)}
		if opts.BrowserPath != "" {
			launchOpts = append(launchOpts, WithBinary(opts.BrowserPath))
		}
		if opts.Pipe {
			launchOpts = append(launchOpts, WithPipe(true))
		}
		if opts.Proxy != "" {
			launchOpts = append(launchOpts, WithProxy(opts.Proxy))
		}
		if opts.Timezone != "" {
			launchOpts = append(launchOpts, WithTimezone(opts.Timezone))
		}
		if opts.Locale != "" {
			launchOpts = append(launchOpts, WithLocale(opts.Locale))
		}
		if opts.AcceptLanguage != "" {
			launchOpts = append(launchOpts, WithAcceptLanguage(opts.AcceptLanguage))
		}
		if opts.UserAgent != "" {
			launchOpts = append(launchOpts, WithUserAgent(opts.UserAgent))
		}
		if opts.ViewportWidth > 0 && opts.ViewportHeight > 0 {
			launchOpts = append(launchOpts, WithViewport(opts.ViewportWidth, opts.ViewportHeight))
		}
		if len(opts.ExtraArgs) > 0 {
			launchOpts = append(launchOpts, WithExtraArgs(opts.ExtraArgs))
		}
		if noSandbox {
			launchOpts = append(launchOpts, WithNoSandbox(true))
		}
		b, err := Launch(cctx, launchOpts...)
		if err != nil {
			return err
		}
		defer func() { _ = b.Close() }()
		p, err := b.NewPage(cctx, "", false)
		if err != nil {
			return err
		}
		v, err := p.Eval(cctx, "1 + 1")
		if err != nil {
			return err
		}
		if got := v.String(); got != "2" {
			return fmt.Errorf("eval 1 + 1 = %q, want \"2\"", got)
		}
		rep, err := p.CheckStealth(cctx)
		if err != nil {
			return err
		}
		stealth = rep
		return nil
	}
	err := try(opts.NoSandbox)
	if err == nil {
		return []DoctorCheck{
			{Name: name, Status: StatusOK, Message: "launched headless browser and evaluated 1 + 1 = 2"},
			stealthDoctorCheck(stealth),
		}
	}
	if !opts.NoSandbox {
		if retryErr := try(true); retryErr == nil {
			return []DoctorCheck{
				{Name: name, Status: StatusWarning, Message: fmt.Sprintf("browser only launched with --no-sandbox (first attempt: %v); pass --no-sandbox to kite-mcp", err)},
				stealthDoctorCheck(stealth),
			}
		}
	}
	return []DoctorCheck{
		{Name: name, Status: StatusError, Message: fmt.Sprintf("browser launch smoke test failed: %v", err)},
		{Name: "stealth", Status: StatusSkipped, Message: "browser smoke test failed"},
	}
}

func stealthDoctorCheck(rep StealthReport) DoctorCheck {
	const name = "stealth"
	if !rep.OK {
		return DoctorCheck{Name: name, Status: StatusWarning, Message: strings.Join(rep.Warnings, "; ")}
	}
	return DoctorCheck{
		Name:   name,
		Status: StatusOK,
		Message: fmt.Sprintf("navigator.webdriver=false, no Runtime serialization leak, UA/platform coherent (%s on %s)",
			rep.UserAgent, rep.Platform),
	}
}
