package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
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

func TestRunDoctorHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{"--help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("help exit code = %d, want 0", code)
	}
	for _, want := range []string{
		"Usage: kite-mcp doctor", "-fix", "-json", "-strict", "-output-dir", "-upload-root",
		"-user-data-dir", "-bin", "-cdp", "-no-sandbox", "-pipe", "-proxy", "-timezone",
		"-locale", "-accept-language", "-user-agent", "-extra-args", "-smoke", "-timeout", "-stale-profile-age",
	} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("help missing %q:\n%s", want, stderr.String())
		}
	}
}

func TestRunDoctorJSONRepairs(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	outDir := filepath.Join(root, "out")
	upDir := filepath.Join(root, "up")
	profDir := filepath.Join(root, "prof")

	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--json", "--smoke=false",
		"--bin", fakeBin,
		"--output-dir", outDir,
		"--upload-root", upDir,
		"--user-data-dir", profDir,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var report kite.DoctorReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v\n%s", err, stdout.String())
	}
	if !report.OK || !report.Fix || report.Summary.Fixed < 3 || report.Summary.Errors != 0 {
		t.Fatalf("report = %+v", report)
	}
	seen := map[string]bool{}
	for _, c := range report.Checks {
		seen[c.Name] = true
	}
	for _, name := range []string{"platform", "browser", "output-dir", "upload-root", "profile", "temp-profiles"} {
		if !seen[name] {
			t.Errorf("report missing check %q", name)
		}
	}
	for _, dir := range []string{outDir, upDir, profDir} {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			t.Errorf("%s not created: %v", dir, err)
		}
	}
}

func TestRunDoctorNoFix(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	outDir := filepath.Join(root, "out")
	upDir := filepath.Join(root, "up")

	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--json", "--fix=false", "--smoke=false",
		"--bin", fakeBin,
		"--output-dir", outDir,
		"--upload-root", upDir,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var report kite.DoctorReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v", err)
	}
	if !report.OK || report.Fix || report.Summary.Warnings < 2 {
		t.Fatalf("report = %+v", report)
	}
	for _, dir := range []string{outDir, upDir} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("--fix=false created %s (err=%v)", dir, err)
		}
	}
}

func TestRunDoctorStrictFailsOnWarnings(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	outDir := filepath.Join(root, "out")

	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--json", "--fix=false", "--strict", "--smoke=false",
		"--bin", fakeBin,
		"--output-dir", outDir,
		"--upload-root", filepath.Join(root, "up"),
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var report kite.DoctorReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v", err)
	}
	if !report.OK || report.Summary.Warnings == 0 {
		t.Fatalf("report = %+v, want OK with warnings", report)
	}
}

func TestRunDoctorErrors(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	outFile := filepath.Join(root, "out-file")
	if err := os.WriteFile(outFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	upDir := filepath.Join(root, "up")
	if err := os.MkdirAll(upDir, 0o700); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--json", "--smoke=false",
		"--bin", fakeBin,
		"--output-dir", outFile,
		"--upload-root", upDir,
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var report kite.DoctorReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v", err)
	}
	if report.OK || report.Summary.Errors == 0 {
		t.Fatalf("report = %+v, want NOT OK with errors", report)
	}
}

func TestRunDoctorProfileConflict(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	profDir := filepath.Join(root, "prof")
	if err := kite.WriteProfileIdentity(profDir, kite.ProfileIdentity{
		Version: 1, ProfileID: "ny-shop", CreatedAt: "2026-01-01T00:00:00Z",
		Timezone: "America/New_York", Locale: "en-US",
	}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--json", "--smoke=false",
		"--bin", fakeBin,
		"--output-dir", filepath.Join(root, "out"),
		"--upload-root", filepath.Join(root, "up"),
		"--user-data-dir", profDir,
		"--timezone", "Asia/Tokyo",
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var report kite.DoctorReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v", err)
	}
	if report.OK {
		t.Fatalf("report = %+v, want NOT OK", report)
	}
	var profileCheck *kite.DoctorCheck
	for i := range report.Checks {
		if report.Checks[i].Name == "profile" {
			profileCheck = &report.Checks[i]
		}
	}
	if profileCheck == nil || profileCheck.Status != kite.StatusError ||
		!strings.Contains(profileCheck.Message, "profile conflict") ||
		!strings.Contains(profileCheck.Message, "America/New_York") ||
		!strings.Contains(profileCheck.Message, "Asia/Tokyo") {
		t.Fatalf("profile check = %+v, want profile conflict", profileCheck)
	}
	got, err := kite.ReadProfileIdentity(profDir)
	if err != nil || got.Timezone != "America/New_York" {
		t.Fatalf("profile was rewritten: %+v (err=%v)", got, err)
	}
}

func TestRunDoctorMissingProfileUsesIdentityFlags(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	profDir := filepath.Join(root, "prof")

	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--json", "--smoke=false",
		"--bin", fakeBin,
		"--output-dir", filepath.Join(root, "out"),
		"--upload-root", filepath.Join(root, "up"),
		"--user-data-dir", profDir,
		"--proxy", "socks5://127.0.0.1:1080",
		"--timezone", "Asia/Ho_Chi_Minh",
		"--locale", "vi-VN",
		"--user-agent", "Mozilla/5.0 Test",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	id, err := kite.ReadProfileIdentity(profDir)
	if err != nil {
		t.Fatal(err)
	}
	if id.Proxy != "socks5://127.0.0.1:1080" || id.Timezone != "Asia/Ho_Chi_Minh" ||
		id.Locale != "vi-VN" || id.UserAgent != "Mozilla/5.0 Test" {
		t.Fatalf("created profile = %+v", id)
	}
}

func TestRunDoctorInvalidBrowserConfig(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)

	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--json", "--smoke=false",
		"--bin", fakeBin,
		"--output-dir", filepath.Join(root, "out"),
		"--upload-root", filepath.Join(root, "up"),
		"--proxy", "ftp://127.0.0.1:21",
		"--timezone", "Not/AZone",
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var report kite.DoctorReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v", err)
	}
	var configCheck *kite.DoctorCheck
	for i := range report.Checks {
		if report.Checks[i].Name == "browser-config" {
			configCheck = &report.Checks[i]
		}
	}
	if configCheck == nil || configCheck.Status != kite.StatusError ||
		!strings.Contains(configCheck.Message, "scheme") ||
		!strings.Contains(configCheck.Message, "timezone") {
		t.Fatalf("browser-config check = %+v", configCheck)
	}
}

func TestRunDoctorAttachMode(t *testing.T) {
	root := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--json", "--smoke=false",
		"--cdp", "http://127.0.0.1:9222",
		"--output-dir", filepath.Join(root, "out"),
		"--upload-root", filepath.Join(root, "up"),
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (invalid cdp); stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var report kite.DoctorReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v", err)
	}
	var browserCheck, cdpCheck *kite.DoctorCheck
	for i := range report.Checks {
		switch report.Checks[i].Name {
		case "browser":
			browserCheck = &report.Checks[i]
		case "cdp":
			cdpCheck = &report.Checks[i]
		}
	}
	if browserCheck == nil || browserCheck.Status != kite.StatusSkipped {
		t.Fatalf("browser check = %+v, want skipped in attach mode", browserCheck)
	}
	if cdpCheck == nil || cdpCheck.Status != kite.StatusError {
		t.Fatalf("cdp check = %+v, want error for invalid endpoint", cdpCheck)
	}
}

func TestRunDoctorBadArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runDoctor([]string{"--nope"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown flag exit code = %d, want 2", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runDoctor([]string{"extra"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unexpected arg exit code = %d, want 2", code)
	}
}

func TestRunDoctorHumanOutput(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	outDir := filepath.Join(root, "out")
	upDir := filepath.Join(root, "up")

	var stdout, stderr bytes.Buffer
	code := runDoctor([]string{
		"--smoke=false",
		"--bin", fakeBin,
		"--output-dir", outDir,
		"--upload-root", upDir,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"Kite doctor", "[fixed", "output-dir", "upload-root", "Result: PASS"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestDoctorSubcommandEndToEnd(t *testing.T) {
	root := t.TempDir()
	fakeBin := writeFakeBrowser(t, root)
	outDir := filepath.Join(root, "out")
	upDir := filepath.Join(root, "up")
	profDir := filepath.Join(root, "prof")

	cmd := exec.Command("go", "run", ".", "doctor", "--json", "--smoke=false",
		"--bin", fakeBin, "--output-dir", outDir, "--upload-root", upDir, "--user-data-dir", profDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kite-mcp doctor failed: %v\n%s", err, out)
	}
	var report kite.DoctorReport
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("invalid json from kite-mcp doctor: %v\n%s", err, out)
	}
	if !report.OK || report.Summary.Fixed < 3 {
		t.Fatalf("report = %+v", report)
	}
}
