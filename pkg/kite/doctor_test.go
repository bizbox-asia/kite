package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

func writeFakeBrowser(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "fake-browser.exe")
	if err := os.WriteFile(path, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func findCheck(t *testing.T, report DoctorReport, name string) DoctorCheck {
	t.Helper()
	for _, c := range report.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("check %q not found in %+v", name, report.Checks)
	return DoctorCheck{}
}

func TestRunDoctorRepairsDirectoriesAndProfile(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	outDir := filepath.Join(root, "out")
	upDir := filepath.Join(root, "up")
	profDir := filepath.Join(root, "prof")
	tempDir := filepath.Join(root, "temp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}

	report := RunDoctor(context.Background(), DoctorOptions{
		Fix:         true,
		OutputDir:   outDir,
		UploadRoots: []string{upDir},
		UserDataDir: profDir,
		BrowserPath: fakeBin,
		Smoke:       false,
		TempDir:     tempDir,
	})

	if !report.OK || report.Summary.Errors != 0 {
		t.Fatalf("report = %+v, want OK with no errors", report)
	}
	for _, name := range []string{"output-dir", "upload-root", "profile"} {
		if c := findCheck(t, report, name); c.Status != StatusFixed {
			t.Errorf("%s check = %+v, want status %q", name, c, StatusFixed)
		}
	}
	for _, dir := range []string{outDir, upDir, profDir} {
		st, err := os.Stat(dir)
		if err != nil || !st.IsDir() {
			t.Fatalf("dir %s not created: %v", dir, err)
		}
		if runtime.GOOS != "windows" && st.Mode().Perm() != 0o700 {
			t.Errorf("%s mode = %04o, want 0700", dir, st.Mode().Perm())
		}
	}
	id, err := ReadProfileIdentity(profDir)
	if err != nil {
		t.Fatalf("profile not valid after repair: %v", err)
	}
	if id.Version != 1 || id.ProfileID == "" || id.CreatedAt == "" {
		t.Fatalf("repaired profile = %+v", id)
	}
}

func TestRunDoctorReadOnlyReportsWithoutChanging(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	outDir := filepath.Join(root, "out")
	upDir := filepath.Join(root, "up")
	profDir := filepath.Join(root, "prof")
	tempDir := filepath.Join(root, "temp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}

	report := RunDoctor(context.Background(), DoctorOptions{
		Fix:         false,
		OutputDir:   outDir,
		UploadRoots: []string{upDir},
		UserDataDir: profDir,
		BrowserPath: fakeBin,
		Smoke:       false,
		TempDir:     tempDir,
	})

	if !report.OK {
		t.Fatalf("read-only report should not fail: %+v", report)
	}
	if report.Summary.Warnings < 3 {
		t.Fatalf("warnings = %d, want >= 3: %+v", report.Summary.Warnings, report.Checks)
	}
	for _, name := range []string{"output-dir", "upload-root", "profile"} {
		if c := findCheck(t, report, name); c.Status != StatusWarning {
			t.Errorf("%s check = %+v, want status %q", name, c, StatusWarning)
		}
	}
	for _, dir := range []string{outDir, upDir, profDir} {
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("read-only doctor created %s (err=%v)", dir, err)
		}
	}
}

func TestRunDoctorOutputDirIsFileFails(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	filePath := filepath.Join(root, "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	upDir := filepath.Join(root, "up")
	if err := os.MkdirAll(upDir, 0o700); err != nil {
		t.Fatal(err)
	}
	tempDir := filepath.Join(root, "temp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}

	report := RunDoctor(context.Background(), DoctorOptions{
		Fix:         true,
		OutputDir:   filePath,
		UploadRoots: []string{upDir},
		BrowserPath: fakeBin,
		Smoke:       false,
		TempDir:     tempDir,
	})

	if report.OK || report.Summary.Errors == 0 {
		t.Fatalf("report = %+v, want NOT OK with error", report)
	}
	c := findCheck(t, report, "output-dir")
	if c.Status != StatusError || !strings.Contains(c.Message, "not a directory") {
		t.Fatalf("output-dir check = %+v", c)
	}
}

func TestCheckProfileRepairsInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, profileFileName)
	if err := os.WriteFile(path, []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := checkProfile(dir, true, DoctorOptions{})
	if c.Status != StatusFixed {
		t.Fatalf("checkProfile = %+v, want fixed", c)
	}
	id, err := ReadProfileIdentity(dir)
	if err != nil {
		t.Fatalf("profile not repaired: %v", err)
	}
	if id.ProfileID == "" || id.CreatedAt == "" {
		t.Fatalf("repaired profile = %+v", id)
	}
	backups, err := filepath.Glob(filepath.Join(dir, profileFileName+".corrupt-*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v (err=%v), want 1", backups, err)
	}
	backupData, err := os.ReadFile(backups[0])
	if err != nil || string(backupData) != "{bad json" {
		t.Fatalf("backup content = %q (err=%v)", backupData, err)
	}

	dir2 := t.TempDir()
	path2 := filepath.Join(dir2, profileFileName)
	if err := os.WriteFile(path2, []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	c2 := checkProfile(dir2, false, DoctorOptions{})
	if c2.Status != StatusError || !strings.Contains(c2.Message, "invalid profile") {
		t.Fatalf("read-only checkProfile = %+v, want invalid profile error", c2)
	}
	if data, _ := os.ReadFile(path2); string(data) != "{bad json" {
		t.Fatalf("read-only doctor modified corrupt profile: %q", data)
	}
}

func TestCheckProfileCreatesWithIdentityOptions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	opts := DoctorOptions{
		Proxy:          "http://127.0.0.1:8888",
		Timezone:       "Asia/Ho_Chi_Minh",
		Locale:         "vi-VN",
		UserAgent:      "Mozilla/5.0 Test",
		AcceptLanguage: "vi-VN,vi;q=0.9",
		ViewportWidth:  1280,
		ViewportHeight: 720,
	}
	c := checkProfile(dir, true, opts)
	if c.Status != StatusFixed {
		t.Fatalf("checkProfile = %+v, want fixed", c)
	}
	id, err := ReadProfileIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	if id.Proxy != opts.Proxy || id.Timezone != opts.Timezone || id.Locale != opts.Locale ||
		id.UserAgent != opts.UserAgent || id.AcceptLanguage != opts.AcceptLanguage || id.Viewport != "1280x720" {
		t.Fatalf("created profile = %+v, want identity from options", id)
	}
}

func TestCheckProfileConflictFailsClosed(t *testing.T) {
	dir := t.TempDir()
	saved := ProfileIdentity{
		Version: 1, ProfileID: "ny-shop", CreatedAt: "2026-01-01T00:00:00Z",
		Timezone: "America/New_York", Locale: "en-US", Proxy: "http://127.0.0.1:8888",
	}
	if err := WriteProfileIdentity(dir, saved); err != nil {
		t.Fatal(err)
	}
	c := checkProfile(dir, true, DoctorOptions{Timezone: "Asia/Tokyo"})
	if c.Status != StatusError {
		t.Fatalf("checkProfile = %+v, want profile conflict error", c)
	}
	for _, want := range []string{"profile conflict", "America/New_York", "Asia/Tokyo"} {
		if !strings.Contains(c.Message, want) {
			t.Errorf("conflict message %q missing %q", c.Message, want)
		}
	}
	got, err := ReadProfileIdentity(dir)
	if err != nil || got.Timezone != "America/New_York" {
		t.Fatalf("conflict check rewrote profile: %+v (err=%v)", got, err)
	}
	if c := checkProfile(dir, true, DoctorOptions{Timezone: "America/New_York", Locale: "en-US"}); c.Status != StatusOK {
		t.Fatalf("matching options = %+v, want ok", c)
	}
	proxyConflict := checkProfile(dir, true, DoctorOptions{Proxy: "http://127.0.0.1:9999"})
	if proxyConflict.Status != StatusError || !strings.Contains(proxyConflict.Message, "proxy") {
		t.Fatalf("proxy conflict = %+v, want error", proxyConflict)
	}
}

func TestCheckBrowserConfig(t *testing.T) {
	if c := checkBrowserConfig(DoctorOptions{}); c.Status != StatusSkipped {
		t.Fatalf("empty config = %+v, want skipped", c)
	}
	c := checkBrowserConfig(DoctorOptions{
		Proxy:     "http://user:secret@127.0.0.1:8888",
		Timezone:  "Asia/Ho_Chi_Minh",
		Locale:    "vi-VN",
		UserAgent: "Mozilla/5.0",
		Pipe:      true,
		ExtraArgs: []string{"--fingerprint=1"},
	})
	if c.Status != StatusOK {
		t.Fatalf("valid config = %+v, want ok", c)
	}
	if strings.Contains(c.Message, "secret") {
		t.Fatalf("browser-config leaked proxy password: %s", c.Message)
	}
	cases := []struct {
		name string
		opts DoctorOptions
		want string
	}{
		{"proxy scheme", DoctorOptions{Proxy: "ftp://127.0.0.1:21"}, "scheme"},
		{"proxy host", DoctorOptions{Proxy: "http://"}, "host"},
		{"proxy whitespace", DoctorOptions{Proxy: "http://127.0.0.1:8080 x"}, "whitespace"},
		{"proxy via extra-args", DoctorOptions{ExtraArgs: []string{"--proxy-server=bad"}}, "proxy"},
		{"timezone", DoctorOptions{Timezone: "Not/AZone"}, "timezone"},
		{"locale", DoctorOptions{Locale: "vi VN"}, "locale"},
		{"user-agent", DoctorOptions{UserAgent: "Mozilla\nTest"}, "user-agent"},
		{"empty extra arg", DoctorOptions{ExtraArgs: []string{""}}, "extra-args"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := checkBrowserConfig(tc.opts)
			if c.Status != StatusError || !strings.Contains(c.Message, tc.want) {
				t.Fatalf("checkBrowserConfig(%+v) = %+v, want error containing %q", tc.opts, c, tc.want)
			}
		})
	}
	if c := checkBrowserConfig(DoctorOptions{ExtraArgs: []string{"--proxy-server=socks5://127.0.0.1:1080"}}); c.Status != StatusOK {
		t.Fatalf("valid proxy in extra-args = %+v, want ok", c)
	}
}

func TestRunDoctorAttachModeSkipsBrowserBinary(t *testing.T) {
	root := t.TempDir()
	tempDir := filepath.Join(root, "temp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}
	failConnect := func(context.Context, string) (*Browser, error) { return nil, errors.New("boom") }
	report := runDoctor(context.Background(), DoctorOptions{
		Fix:         true,
		CDPEndpoint: "ws://127.0.0.1:1/devtools/browser/x",
		OutputDir:   filepath.Join(root, "out"),
		UploadRoots: []string{filepath.Join(root, "up")},
		Smoke:       true,
		TempDir:     tempDir,
		Timeout:     time.Second,
	}, doctorHooks{connect: failConnect})
	if c := findCheck(t, report, "browser"); c.Status != StatusSkipped {
		t.Fatalf("browser check = %+v, want skipped in attach mode", c)
	}
	if c := findCheck(t, report, "cdp"); c.Status != StatusError {
		t.Fatalf("cdp check = %+v, want error", c)
	}
	for _, c := range report.Checks {
		if c.Name == "browser-smoke" {
			t.Fatalf("smoke check should not run in attach mode: %+v", c)
		}
	}

	report = runDoctor(context.Background(), DoctorOptions{
		Fix:         true,
		CDPEndpoint: "ws://127.0.0.1:1/devtools/browser/x",
		BrowserPath: filepath.Join(root, "missing-browser.exe"),
		OutputDir:   filepath.Join(root, "out"),
		UploadRoots: []string{filepath.Join(root, "up")},
		Smoke:       true,
		TempDir:     tempDir,
		Timeout:     time.Second,
	}, doctorHooks{connect: failConnect})
	if c := findCheck(t, report, "browser"); c.Status != StatusWarning || !strings.Contains(c.Message, "ignored in attach mode") {
		t.Fatalf("browser check with --bin in attach mode = %+v, want warning", c)
	}
}

func TestRunDoctorPipeSmoke(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	root := t.TempDir()
	tempDir := filepath.Join(root, "temp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}
	report := RunDoctor(context.Background(), DoctorOptions{
		Fix:         true,
		OutputDir:   filepath.Join(root, "out"),
		UploadRoots: []string{filepath.Join(root, "up")},
		Smoke:       true,
		NoSandbox:   true,
		Pipe:        true,
		Timeout:     60 * time.Second,
		TempDir:     tempDir,
	})
	if !report.OK {
		t.Fatalf("report = %+v, want OK", report)
	}
	if c := findCheck(t, report, "browser-smoke"); c.Status != StatusOK {
		t.Fatalf("browser-smoke check = %+v, want ok", c)
	}
}

func TestCheckProfileMissingIdentityFile(t *testing.T) {
	dir := t.TempDir()
	if c := checkProfile(dir, false, DoctorOptions{}); c.Status != StatusError || !strings.Contains(c.Message, "is missing") {
		t.Fatalf("read-only checkProfile = %+v, want missing error", c)
	}
	if c := checkProfile(dir, true, DoctorOptions{}); c.Status != StatusFixed {
		t.Fatalf("checkProfile = %+v, want fixed", c)
	}
	if _, err := ReadProfileIdentity(dir); err != nil {
		t.Fatalf("profile not created: %v", err)
	}
}

func TestCheckProfileAndDirectoryPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits are not enforced on Windows")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if c := checkDirectory("output-dir", dir, false); c.Status != StatusWarning {
		t.Fatalf("read-only checkDirectory = %+v, want warning", c)
	}
	if c := checkDirectory("output-dir", dir, true); c.Status != StatusFixed {
		t.Fatalf("checkDirectory = %+v, want fixed", c)
	}
	st, err := os.Stat(dir)
	if err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %v (err=%v), want 0700", st.Mode().Perm(), err)
	}

	if err := WriteProfileIdentity(dir, newDoctorProfile(DoctorOptions{})); err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(dir, profileFileName)
	if err := os.Chmod(profilePath, 0o644); err != nil {
		t.Fatal(err)
	}
	if c := checkProfile(dir, false, DoctorOptions{}); c.Status != StatusWarning {
		t.Fatalf("read-only checkProfile = %+v, want warning", c)
	}
	if c := checkProfile(dir, true, DoctorOptions{}); c.Status != StatusFixed {
		t.Fatalf("checkProfile = %+v, want fixed", c)
	}
	if st, err := os.Stat(profilePath); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("profile mode = %v (err=%v), want 0600", st.Mode().Perm(), err)
	}
}

func TestCheckProfileRepairsTempFiles(t *testing.T) {
	dir := t.TempDir()
	if err := WriteProfileIdentity(dir, newDoctorProfile(DoctorOptions{})); err != nil {
		t.Fatal(err)
	}
	tmpFile := filepath.Join(dir, ".kite-profile-123.tmp")
	if err := os.WriteFile(tmpFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := checkProfile(dir, true, DoctorOptions{})
	if c.Status != StatusFixed || !strings.Contains(c.Message, "removed leftover") {
		t.Fatalf("checkProfile = %+v, want fixed leftover", c)
	}
	if _, err := os.Stat(tmpFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file still exists: %v", err)
	}
}

func TestCheckTempProfiles(t *testing.T) {
	tmp := t.TempDir()
	oldTime := time.Now().Add(-48 * time.Hour)

	oldDir := filepath.Join(tmp, tempProfilePrefix+"old")
	recentDir := filepath.Join(tmp, tempProfilePrefix+"recent")
	unrelatedDir := filepath.Join(tmp, "other-dir")
	activeDir := filepath.Join(tmp, tempProfilePrefix+"active")
	for _, dir := range []string{oldDir, recentDir, unrelatedDir, activeDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "data.bin"), []byte("0123456789"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{oldDir, unrelatedDir, activeDir} {
		if err := os.Chtimes(dir, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
	}
	oldDir2 := filepath.Join(tmp, tempProfilePrefix+"old2")
	if err := os.MkdirAll(oldDir2, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(oldDir2, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"webSocketDebuggerUrl":"ws://127.0.0.1/devtools/browser/x"}`))
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(activeDir, "DevToolsActivePort"), []byte(u.Port()+"\n/devtools/browser/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(activeDir, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	c := checkTempProfiles(tmp, 24*time.Hour, false)
	if c.Status != StatusWarning || !strings.Contains(c.Message, "2 stale") {
		t.Fatalf("read-only checkTempProfiles = %+v, want warning for 2 stale dirs", c)
	}
	if _, err := os.Stat(oldDir); err != nil {
		t.Fatalf("read-only removed %s: %v", oldDir, err)
	}

	c = checkTempProfiles(tmp, 24*time.Hour, true)
	if c.Status != StatusFixed || !strings.Contains(c.Message, "removed 2 stale") {
		t.Fatalf("checkTempProfiles = %+v, want fixed 2", c)
	}
	if _, err := os.Stat(oldDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale dir still exists: %v", err)
	}
	if _, err := os.Stat(oldDir2); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("second stale dir still exists: %v", err)
	}
	for _, dir := range []string{recentDir, unrelatedDir, activeDir} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s was removed: %v", dir, err)
		}
	}

	if c := checkTempProfiles(tmp, 24*time.Hour, true); c.Status != StatusOK {
		t.Fatalf("second checkTempProfiles = %+v, want ok", c)
	}
}

func TestCheckBrowser(t *testing.T) {
	root := t.TempDir()
	valid := writeFakeBrowser(t, root)
	missing := filepath.Join(root, "missing-browser.exe")
	noDetect := func() (string, bool) { return "", false }
	found := func() (string, bool) { return valid, true }

	t.Setenv("KITE_BROWSER", "")
	t.Run("valid --bin", func(t *testing.T) {
		c := checkBrowser(valid, noDetect)
		if c.Status != StatusOK || !strings.Contains(c.Message, valid) {
			t.Fatalf("check = %+v", c)
		}
	})
	t.Run("missing --bin", func(t *testing.T) {
		if c := checkBrowser(missing, noDetect); c.Status != StatusError {
			t.Fatalf("check = %+v, want error", c)
		}
	})
	t.Run("directory --bin", func(t *testing.T) {
		if c := checkBrowser(root, noDetect); c.Status != StatusError || !strings.Contains(c.Message, "directory") {
			t.Fatalf("check = %+v, want directory error", c)
		}
	})
	t.Run("auto detect", func(t *testing.T) {
		if c := checkBrowser("", found); c.Status != StatusOK {
			t.Fatalf("check = %+v, want ok", c)
		}
		if c := checkBrowser("", noDetect); c.Status != StatusError {
			t.Fatalf("check = %+v, want error", c)
		}
	})
	t.Run("valid KITE_BROWSER", func(t *testing.T) {
		t.Setenv("KITE_BROWSER", valid)
		if c := checkBrowser("", noDetect); c.Status != StatusOK || !strings.Contains(c.Message, "KITE_BROWSER") {
			t.Fatalf("check = %+v, want ok via KITE_BROWSER", c)
		}
	})
	t.Run("invalid KITE_BROWSER falls back", func(t *testing.T) {
		t.Setenv("KITE_BROWSER", missing)
		c := checkBrowser("", found)
		if c.Status != StatusWarning || !strings.Contains(c.Message, "auto-detected") {
			t.Fatalf("check = %+v, want warning with auto-detect", c)
		}
		if c := checkBrowser("", noDetect); c.Status != StatusError {
			t.Fatalf("check = %+v, want error", c)
		}
	})
}

func TestCheckOptionalTool(t *testing.T) {
	errLook := func(string) (string, error) { return "", errors.New("not found") }
	okLook := func(string) (string, error) { return "/opt/tool", nil }
	dir := t.TempDir()
	valid := filepath.Join(dir, "tool")
	if err := os.WriteFile(valid, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(valid, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("KITE_TEST_TOOL", "")
	if c := checkOptionalTool("tool", "KITE_TEST_TOOL", "hint", errLook); c.Status != StatusWarning || !strings.Contains(c.Message, "not found") {
		t.Fatalf("missing tool = %+v, want warning", c)
	}
	if c := checkOptionalTool("tool", "KITE_TEST_TOOL", "hint", okLook); c.Status != StatusOK {
		t.Fatalf("found tool = %+v, want ok", c)
	}
	t.Setenv("KITE_TEST_TOOL", filepath.Join(dir, "missing"))
	if c := checkOptionalTool("tool", "KITE_TEST_TOOL", "hint", okLook); c.Status != StatusWarning || !strings.Contains(c.Message, "does not exist") {
		t.Fatalf("missing env override = %+v, want warning", c)
	}
	t.Setenv("KITE_TEST_TOOL", valid)
	if c := checkOptionalTool("tool", "KITE_TEST_TOOL", "hint", errLook); c.Status != StatusOK {
		t.Fatalf("valid env override = %+v, want ok", c)
	}
}

func TestCheckCDPErrors(t *testing.T) {
	if c := checkCDP(context.Background(), "http://127.0.0.1:9222", time.Second, Connect); c.Status != StatusError || !strings.Contains(c.Message, "ws://") {
		t.Fatalf("invalid scheme = %+v", c)
	}
	failConnect := func(context.Context, string) (*Browser, error) { return nil, errors.New("boom") }
	if c := checkCDP(context.Background(), "ws://127.0.0.1:1/devtools/browser/x", time.Second, failConnect); c.Status != StatusError || !strings.Contains(c.Message, "cannot connect") {
		t.Fatalf("failed connect = %+v", c)
	}
}

func TestCheckCDPSuccess(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	proc, err := launcher.Launch(ctx, launcher.Options{Headless: true, NoSandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = proc.Close() }()

	c := checkCDP(ctx, proc.WSURL, 10*time.Second, Connect)
	if c.Status != StatusOK || !strings.Contains(c.Message, "connected to") {
		t.Fatalf("checkCDP = %+v, want ok", c)
	}
}

func TestRunDoctorSmoke(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	root := t.TempDir()
	tempDir := filepath.Join(root, "temp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		t.Fatal(err)
	}
	report := RunDoctor(context.Background(), DoctorOptions{
		Fix:         true,
		OutputDir:   filepath.Join(root, "out"),
		UploadRoots: []string{filepath.Join(root, "up")},
		Smoke:       true,
		NoSandbox:   true,
		Timeout:     60 * time.Second,
		TempDir:     tempDir,
	})
	if !report.OK {
		t.Fatalf("report = %+v, want OK", report)
	}
	c := findCheck(t, report, "browser-smoke")
	if c.Status != StatusOK || !strings.Contains(c.Message, "1 + 1 = 2") {
		t.Fatalf("browser-smoke check = %+v, want ok", c)
	}
}
