package kite

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

const testUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36"

func TestProfileIdentityRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := ProfileIdentity{
		Version:        1,
		ProfileID:      "ny-shop",
		CreatedAt:      "2026-01-01T00:00:00Z",
		Timezone:       "America/New_York",
		Locale:         "en-US",
		AcceptLanguage: "en-US,en;q=0.9",
		Proxy:          "http://127.0.0.1:8888",
		UserAgent:      testUA,
		Viewport:       "1280x720",
		DPR:            1,
	}
	if err := WriteProfileIdentity(dir, want); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "kite-profile.json")
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("profile mode = %o, want 600", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("leftover temp file %s", e.Name())
		}
	}
	got, err := ReadProfileIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.ProfileID != want.ProfileID || got.Timezone != want.Timezone || got.Locale != want.Locale ||
		got.AcceptLanguage != want.AcceptLanguage || got.Proxy != want.Proxy || got.UserAgent != want.UserAgent ||
		got.Viewport != want.Viewport {
		t.Fatalf("round trip = %+v, want %+v", got, want)
	}
	if err := os.WriteFile(path, []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadProfileIdentity(dir); err == nil || !strings.Contains(err.Error(), "kite-profile.json") {
		t.Fatalf("bad json error = %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadProfileIdentity(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing error = %v, want os.ErrNotExist", err)
	}
	bad := want
	bad.Version = 999
	if err := WriteProfileIdentity(dir, bad); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadProfileIdentity(dir); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("version error = %v", err)
	}
}

func TestProfileConflictDetection(t *testing.T) {
	saved := ProfileIdentity{
		Version:   1,
		ProfileID: "ny-shop",
		Timezone:  "America/New_York",
		Locale:    "en-US",
		Proxy:     "http://127.0.0.1:8888",
		UserAgent: testUA,
	}
	if err := checkProfileConflict(saved, config{}); err != nil {
		t.Fatalf("empty config conflict: %v", err)
	}
	if err := checkProfileConflict(saved, config{timezone: "America/New_York"}); err != nil {
		t.Fatalf("matching timezone conflict: %v", err)
	}
	err := checkProfileConflict(saved, config{timezone: "Asia/Tokyo"})
	if err == nil || !strings.Contains(err.Error(), "America/New_York") || !strings.Contains(err.Error(), "Asia/Tokyo") || !strings.Contains(err.Error(), "profile") {
		t.Fatalf("timezone conflict = %v", err)
	}
	err = checkProfileConflict(saved, config{locale: "vi-VN"})
	if err == nil || !strings.Contains(err.Error(), "en-US") || !strings.Contains(err.Error(), "vi-VN") {
		t.Fatalf("locale conflict = %v", err)
	}
	if err := checkProfileConflict(saved, config{userAgent: "other"}); err == nil {
		t.Fatal("UA conflict expected")
	}
	if err := checkProfileConflict(saved, config{proxy: "http://127.0.0.1:9999"}); err == nil {
		t.Fatal("proxy conflict expected")
	}
	if err := checkProfileConflict(saved, config{timezone: "Asia/Tokyo", identityOverride: true}); err != nil {
		t.Fatalf("override should skip conflict: %v", err)
	}
}

func TestProfileAutoLoad(t *testing.T) {
	dir := t.TempDir()
	seed := ProfileIdentity{
		Version:        1,
		ProfileID:      "ny-shop",
		CreatedAt:      "2026-01-01T00:00:00Z",
		Timezone:       "America/New_York",
		Locale:         "en-US",
		AcceptLanguage: "en-US,en;q=0.9",
		UserAgent:      testUA,
	}
	if err := WriteProfileIdentity(dir, seed); err != nil {
		t.Fatal(err)
	}
	b, base := newTestBrowser(t, WithUserDataDir(dir))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	tz, err := p.Eval(ctx, "Intl.DateTimeFormat().resolvedOptions().timeZone")
	if err != nil || tz.String() != "America/New_York" {
		t.Fatalf("timezone = %q err=%v", tz.String(), err)
	}
	off, err := p.Eval(ctx, "new Date('2026-01-15T00:00:00Z').getTimezoneOffset()")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := off.Int(); n != 300 {
		t.Fatalf("offset = %d, want 300", n)
	}
	lang, err := p.Eval(ctx, "navigator.language")
	if err != nil || lang.String() != "en-US" {
		t.Fatalf("language = %q err=%v", lang.String(), err)
	}
	ua, err := p.Eval(ctx, "navigator.userAgent")
	if err != nil || ua.String() != testUA {
		t.Fatalf("userAgent = %q err=%v", ua.String(), err)
	}
	brands, err := p.Eval(ctx, "JSON.stringify(navigator.userAgentData.brands)")
	if err != nil || !strings.Contains(brands.String(), "157") {
		t.Fatalf("brands = %q err=%v", brands.String(), err)
	}
	got, err := ReadProfileIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastUsed == "" || got.Timezone != "America/New_York" {
		t.Fatalf("profile after launch = %+v", got)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(filepath.Join(dir, "kite-profile.json")); err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("profile mode after launch: %v err=%v", st, err)
		}
	}
}

func TestProfileMismatchFailsBeforeLaunch(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	dir := t.TempDir()
	seed := ProfileIdentity{
		Version: 1, ProfileID: "ny-shop", CreatedAt: "2026-01-01T00:00:00Z",
		Timezone: "America/New_York", Locale: "en-US", UserAgent: testUA,
	}
	if err := WriteProfileIdentity(dir, seed); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	missing := filepath.Join(t.TempDir(), "missing-browser.exe")
	_, err := Launch(ctx, WithHeadless(true), WithUserDataDir(dir), WithTimezone("Asia/Tokyo"), WithBinary(missing))
	if err == nil {
		t.Fatal("conflicting profile should fail")
	}
	for _, want := range []string{"America/New_York", "Asia/Tokyo", "profile"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "start ") {
		t.Errorf("error %q suggests launcher was invoked", err)
	}
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithUserDataDir(dir), WithTimezone("Asia/Tokyo"), WithIdentityOverride(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, "data:text/html,<title>override</title>")
	if err != nil {
		t.Fatal(err)
	}
	tz, err := p.Eval(ctx, "Intl.DateTimeFormat().resolvedOptions().timeZone")
	if err != nil || tz.String() != "Asia/Tokyo" {
		t.Fatalf("override timezone = %q err=%v", tz.String(), err)
	}
	got, err := ReadProfileIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Timezone != "America/New_York" {
		t.Fatalf("override rewrote profile timezone: %q", got.Timezone)
	}
}

func TestProfileMissingFailsClosed(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dir := t.TempDir()
	_, err := Launch(ctx, WithHeadless(true), WithUserDataDir(dir))
	if err == nil {
		t.Fatal("missing profile without identity should fail closed")
	}
	if !strings.Contains(err.Error(), "kite-profile.json") && !strings.Contains(strings.ToLower(err.Error()), "profile") {
		t.Fatalf("missing profile error = %v", err)
	}

	dir2 := t.TempDir()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithUserDataDir(dir2), WithTimezone("Asia/Tokyo"), WithLocale("ja-JP"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, "data:text/html,<title>created</title>")
	if err != nil {
		t.Fatal(err)
	}
	tz, err := p.Eval(ctx, "Intl.DateTimeFormat().resolvedOptions().timeZone")
	if err != nil || tz.String() != "Asia/Tokyo" {
		t.Fatalf("created timezone = %q err=%v", tz.String(), err)
	}
	lang, err := p.Eval(ctx, "navigator.language")
	if err != nil || !strings.HasPrefix(lang.String(), "ja") {
		t.Fatalf("created language = %q err=%v", lang.String(), err)
	}
	path := filepath.Join(dir2, "kite-profile.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var id ProfileIdentity
	if err := json.Unmarshal(data, &id); err != nil {
		t.Fatal(err)
	}
	if id.Timezone != "Asia/Tokyo" || id.Locale != "ja-JP" || id.Version != 1 {
		t.Fatalf("created profile = %+v", id)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("created profile mode: %v err=%v", st, err)
		}
	}
}

func TestProfilePersistence(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html><head><title>profile</title></head><body><p>profile</p></body></html>`)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dir := t.TempDir()
	opts := []Option{WithHeadless(true), WithNoSandbox(true), WithUserDataDir(dir), WithKeepProfile(true), WithTimezone("UTC"), WithLocale("en-US")}

	b1, err := Launch(ctx, opts...)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := b1.Page(ctx, srv.URL)
	if err != nil {
		_ = b1.Close()
		t.Fatal(err)
	}
	if _, err := p1.Eval(ctx, "localStorage.setItem('persisted', '42')"); err != nil {
		_ = b1.Close()
		t.Fatal(err)
	}
	if err := b1.Close(); err != nil {
		t.Fatal(err)
	}

	b2, err := Launch(ctx, opts...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b2.Close() }()
	p2, err := b2.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	v, err := p2.Eval(ctx, "localStorage.getItem('persisted')")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "42" {
		t.Fatalf("persisted localStorage = %q, want 42", v.String())
	}
}

func writeProfileDir(t *testing.T, id ProfileIdentity) string {
	t.Helper()
	dir := t.TempDir()
	if id.Version == 0 {
		id.Version = 1
	}
	if id.ProfileID == "" {
		id.ProfileID = "profile-69"
	}
	if id.CreatedAt == "" {
		id.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if err := WriteProfileIdentity(dir, id); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestIssue69ProfileLaunchWiring verifies that ProfileIdentity fields are wired
// at Launch: WindowSize -> --window-size, DPR, HardwareConcurrency, Headers,
// Geolocation + Permissions.
func TestIssue69ProfileLaunchWiring(t *testing.T) {
	var header atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header.Store(r.Header.Get("X-Profile"))
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><body>ok</body></html>"))
	}))
	defer srv.Close()

	dir := writeProfileDir(t, ProfileIdentity{
		WindowSize:          "1000,700",
		DPR:                 2,
		HardwareConcurrency: 4,
		Headers:             map[string]string{"X-Profile": "yes"},
		Geolocation:         &Geolocation{Latitude: 10.5, Longitude: 20.5, Accuracy: 10},
		Permissions:         []string{"geolocation"},
	})
	b, _ := newTestBrowser(t, WithUserDataDir(dir))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/")
	if err != nil {
		t.Fatal(err)
	}

	v, err := p.Eval(ctx, `({hc: navigator.hardwareConcurrency, dpr: devicePixelRatio, ow: window.outerWidth, oh: window.outerHeight})`)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		HC  int     `json:"hc"`
		DPR float64 `json:"dpr"`
		OW  int     `json:"ow"`
		OH  int     `json:"oh"`
	}
	if err := v.Unmarshal(&env); err != nil {
		t.Fatal(err)
	}
	if env.HC != 4 || env.DPR != 2 || env.OW != 1000 || env.OH != 700 {
		t.Fatalf("profile env = %+v, want hc=4 dpr=2 outer=1000x700", env)
	}
	if h, _ := header.Load().(string); h != "yes" {
		t.Fatalf("X-Profile header = %q, want yes", h)
	}

	geo, err := p.Eval(ctx, `async () => await new Promise((resolve) => {
		const timer = setTimeout(() => resolve({status: 'timeout'}), 2000);
		navigator.geolocation.getCurrentPosition(
			(pos) => { clearTimeout(timer); resolve({status: 'ok', lat: pos.coords.latitude, lon: pos.coords.longitude}); },
			(e) => { clearTimeout(timer); resolve({status: 'err', code: e.code, message: e.message}); }
		);
	})`)
	if err != nil {
		t.Fatal(err)
	}
	var pos struct {
		Status string  `json:"status"`
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
		Code   int     `json:"code"`
		Msg    string  `json:"message"`
	}
	if err := geo.Unmarshal(&pos); err != nil {
		t.Fatal(err)
	}
	if pos.Status != "ok" || pos.Lat != 10.5 || pos.Lon != 20.5 {
		t.Fatalf("geolocation = %+v, want ok at 10.5,20.5", pos)
	}
}

// TestIssue69ProfileDPRWithoutViewport verifies DPR applies even when the
// profile does not define a Viewport.
func TestIssue69ProfileDPRWithoutViewport(t *testing.T) {
	dir := writeProfileDir(t, ProfileIdentity{DPR: 2.5})
	b, base := newTestBrowser(t, WithUserDataDir(dir))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "({dpr: devicePixelRatio, w: window.innerWidth, h: window.innerHeight})")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		DPR float64 `json:"dpr"`
		W   int     `json:"w"`
		H   int     `json:"h"`
	}
	if err := v.Unmarshal(&got); err != nil {
		t.Fatal(err)
	}
	if got.DPR != 2.5 || got.W <= 0 || got.H <= 0 {
		t.Fatalf("got %+v, want dpr=2.5 with a positive viewport", got)
	}
}

func TestIssue69VerifyExitIP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("127.0.0.1\n"))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	dirOK := writeProfileDir(t, ProfileIdentity{ExpectedExitIP: "127.0.0.1"})
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithUserDataDir(dirOK),
		WithVerifyExitIP(true), WithExitIPEndpoint(srv.URL+"/ip"))
	if err != nil {
		t.Fatalf("verify exit IP match: %v", err)
	}
	_ = b.Close()

	dirBad := writeProfileDir(t, ProfileIdentity{ExpectedExitIP: "10.9.9.9"})
	if _, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithUserDataDir(dirBad),
		WithVerifyExitIP(true), WithExitIPEndpoint(srv.URL+"/ip")); err == nil ||
		!strings.Contains(err.Error(), "verify exit IP") ||
		!strings.Contains(err.Error(), "10.9.9.9") ||
		!strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("verify exit IP mismatch error = %v", err)
	}

	if _, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithVerifyExitIP(true)); err == nil ||
		!strings.Contains(err.Error(), "requires a profile") {
		t.Fatalf("verify exit IP without profile error = %v", err)
	}
}

func TestIssue69RunWarmup(t *testing.T) {
	var mu sync.Mutex
	var visited []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/w") {
			mu.Lock()
			visited = append(visited, r.URL.Path)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><body>warm</body></html>"))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	dirOn := writeProfileDir(t, ProfileIdentity{Warmup: []string{srv.URL + "/w1", srv.URL + "/w2"}})
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithUserDataDir(dirOn), WithRunWarmup(true))
	if err != nil {
		t.Fatalf("warmup launch: %v", err)
	}
	_ = b.Close()
	mu.Lock()
	got := strings.Join(visited, ",")
	visited = nil
	mu.Unlock()
	if got != "/w1,/w2" {
		t.Fatalf("warmup visited %q, want /w1,/w2", got)
	}

	// Without WithRunWarmup the profile warmup list must not be visited.
	dirOff := writeProfileDir(t, ProfileIdentity{Warmup: []string{srv.URL + "/w3"}})
	b2, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithUserDataDir(dirOff))
	if err != nil {
		t.Fatalf("launch without warmup: %v", err)
	}
	_ = b2.Close()
	mu.Lock()
	got = strings.Join(visited, ",")
	mu.Unlock()
	if got != "" {
		t.Fatalf("warmup ran without WithRunWarmup: %q", got)
	}
}

func TestIssue69CheckStealthDoesNotPolluteConsole(t *testing.T) {
	for _, runtimeEvents := range []bool{true, false} {
		name := "runtimeEvents=true"
		if !runtimeEvents {
			name = "runtimeEvents=false"
		}
		t.Run(name, func(t *testing.T) {
			b, base := newTestBrowser(t, WithRuntimeEvents(runtimeEvents))
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			p, err := b.Page(ctx, base+"/form")
			if err != nil {
				t.Fatal(err)
			}
			before := len(b.Console())
			rep, err := p.CheckStealth(ctx)
			if err != nil {
				t.Fatalf("CheckStealth: %v", err)
			}
			if rep.Webdriver {
				t.Fatalf("navigator.webdriver = true: %+v", rep)
			}
			if !runtimeEvents {
				if err := p.CollectConsoleAndErrors(ctx); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(200 * time.Millisecond)
			for _, e := range b.Console()[before:] {
				if strings.Contains(e.Text, "kite_stealth_probe") {
					t.Fatalf("CheckStealth leaked console entry: %+v", e)
				}
			}
		})
	}
}

func TestIssue69DoctorPIDMarkerLiveness(t *testing.T) {
	root := t.TempDir()
	liveDir := filepath.Join(root, tempProfilePrefix+"live")
	deadDir := filepath.Join(root, tempProfilePrefix+"dead")
	for _, dir := range []string{liveDir, deadDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(liveDir, launcher.PidFileName), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deadDir, launcher.PidFileName), []byte("2147483647"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	for _, dir := range []string{liveDir, deadDir} {
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if !tempProfileAlive(liveDir) {
		t.Fatal("tempProfileAlive(liveDir) = false, want true for a live PID marker")
	}
	if tempProfileAlive(deadDir) {
		t.Fatal("tempProfileAlive(deadDir) = true, want false for a dead PID marker")
	}
	c := checkTempProfiles(root, 24*time.Hour, false)
	if c.Status != StatusWarning || !strings.Contains(c.Message, "1 stale") {
		t.Fatalf("checkTempProfiles = %+v, want warning for 1 stale dir", c)
	}
	c = checkTempProfiles(root, 24*time.Hour, true)
	if c.Status != StatusFixed || !strings.Contains(c.Message, "removed 1 stale") {
		t.Fatalf("checkTempProfiles fix = %+v, want fixed 1", c)
	}
	if _, err := os.Stat(liveDir); err != nil {
		t.Fatalf("live profile dir was removed: %v", err)
	}
	if _, err := os.Stat(deadDir); !os.IsNotExist(err) {
		t.Fatalf("dead profile dir still exists: %v", err)
	}
}

func TestIssue69DoctorProfileRootAndStealthChecks(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	root := t.TempDir()
	outDir := filepath.Join(root, "out")
	upDir := filepath.Join(root, "up")
	tempDir := filepath.Join(root, "temp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}
	report := RunDoctor(context.Background(), DoctorOptions{
		Fix:         true,
		OutputDir:   outDir,
		UploadRoots: []string{upDir},
		Smoke:       true,
		NoSandbox:   true,
		Timeout:     60 * time.Second,
		TempDir:     tempDir,
	})
	if !report.OK {
		t.Fatalf("report = %+v, want OK", report)
	}
	pr := findCheck(t, report, "profile-root")
	if pr.Status != StatusFixed {
		t.Fatalf("profile-root check = %+v, want fixed", pr)
	}
	if st, err := os.Stat(filepath.Join(outDir, "profiles")); err != nil || !st.IsDir() {
		t.Fatalf("profile-root dir not created: %v", err)
	}
	sc := findCheck(t, report, "stealth")
	if sc.Status != StatusOK {
		t.Fatalf("stealth check = %+v, want ok", sc)
	}
}
