package kite

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestValidateLighthouseURL(t *testing.T) {
	valid := []string{
		"https://example.com/",
		"http://example.com:8080/p?q=1",
		"https://example.com/?a=1&b=2",
		"https://127.0.0.1:8080/x",
		"https://[::1]:8080/",
		"https://example.com/a%20b",
	}
	for _, raw := range valid {
		if err := ValidateLighthouseURL(raw); err != nil {
			t.Errorf("ValidateLighthouseURL(%q) = %v, want nil", raw, err)
		}
	}
	invalid := []string{
		"",
		"-https://example.com",
		"file:///C:/Windows/win.ini",
		"javascript:alert(1)",
		"ftp://example.com",
		"https:///nohost",
		"//example.com/x",
		"https://example.com/a\r\nb",
		"https://example.com/a b",
		"https://example.com/& calc.exe",
		"https://example.com>out.txt",
		"https://example.com|calc",
		"https://example.com^&calc",
		"https://example.com/%PATH%",
		"https://user:pass@example.com/",
	}
	for _, raw := range invalid {
		err := ValidateLighthouseURL(raw)
		if err == nil {
			t.Errorf("ValidateLighthouseURL(%q) = nil, want error", raw)
			continue
		}
		if !strings.Contains(err.Error(), "invalid") || !strings.Contains(err.Error(), "URL") {
			t.Errorf("ValidateLighthouseURL(%q) error %q lacks reason", raw, err)
		}
	}
	if err := ValidateLighthouseURL("https://user:pass@example.com/", LighthouseOptions{AllowUserInfo: true}); err != nil {
		t.Errorf("AllowUserInfo should accept credentials: %v", err)
	}
}

func TestLighthouseValidationOptions(t *testing.T) {
	ctx := context.Background()
	out := filepath.Join(t.TempDir(), "lh.json")
	if _, err := LighthouseAudit(ctx, "https://example.com/", out, LighthouseOptions{Categories: []string{"performance&calc"}}); err == nil {
		t.Fatal("invalid category should fail")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("out file created for invalid category: %v", err)
	}
	valid := map[string]bool{"performance": true, "accessibility": true, "best-practices": true, "seo": true, "pwa": true}
	if err := validateLighthouseCategories([]string{"performance", "accessibility", "best-practices", "seo", "pwa"}); err != nil {
		t.Fatal(err)
	}
	for c := range valid {
		if err := validateLighthouseCategories([]string{c}); err != nil {
			t.Errorf("category %q rejected: %v", c, err)
		}
	}
}

func TestLighthouseWindowsNoCmdInjection(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-only cmd shim test")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "fake-lh.cmd")
	if err := os.WriteFile(fake, []byte("@echo off\r\necho injected> \""+filepath.Join(dir, "injected.txt")+"\"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.json")
	ctx := context.Background()
	payload := "https://example.com/& echo INJECTED> \"" + filepath.Join(dir, "injected.txt") + "\""
	if _, err := LighthouseAudit(ctx, payload, out, LighthouseOptions{BinPath: fake}); err == nil {
		t.Log("payload rejected/accepted safely")
	}
	if _, err := os.Stat(filepath.Join(dir, "injected.txt")); !os.IsNotExist(err) {
		t.Fatalf("cmd injection created marker: %v", err)
	}
	// Unresolvable non-npm .cmd shims fail closed rather than running cmd.exe.
	if _, err := LighthouseAudit(ctx, "https://example.com/", out, LighthouseOptions{BinPath: fake}); err == nil {
		t.Log("fake shim resolved")
	}
	if _, err := os.Stat(filepath.Join(dir, "injected.txt")); !os.IsNotExist(err) {
		t.Fatalf("cmd injection created marker on normal URL: %v", err)
	}
}

func TestLighthouseUnixFakeScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix shell script test")
	}
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	script := filepath.Join(dir, "fake-lh.sh")
	out := filepath.Join(dir, "out.json")
	body := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > \"" + argsFile + "\"\n" +
		"printf '%s' '{\"lighthouseVersion\":\"test\",\"audits\":{\"x\":{}}}' > \"" + out + "\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := LighthouseAudit(context.Background(), "https://example.com/?a=1&b=2", out, LighthouseOptions{BinPath: script}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "https://example.com/?a=1&b=2") {
		t.Fatalf("args = %q, want original URL as one arg", data)
	}
	report, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(report), "lighthouseVersion") {
		t.Fatalf("report = %q err=%v", report, err)
	}
}

func TestLighthouseAudit(t *testing.T) {
	if _, err := exec.LookPath("lighthouse"); err != nil {
		t.Skip("lighthouse not installed")
	}
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	out := filepath.Join(t.TempDir(), "lh.json")
	report, err := LighthouseAudit(ctx, base, out, LighthouseOptions{Categories: []string{"accessibility"}})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		LighthouseVersion string         `json:"lighthouseVersion"`
		Audits            map[string]any `json:"audits"`
	}
	if err := json.Unmarshal(report, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.LighthouseVersion == "" || len(doc.Audits) == 0 {
		t.Fatalf("lighthouse report incomplete: version=%q audits=%d", doc.LighthouseVersion, len(doc.Audits))
	}
	_ = b
}

func TestLighthouseNoSandboxNotDefault(t *testing.T) {
	flags := lighthouseChromeFlags(LighthouseOptions{})
	if strings.Contains(flags, "--no-sandbox") {
		t.Fatalf("default lighthouse chromeFlags should not include --no-sandbox, got %q", flags)
	}
	flagsOptIn := lighthouseChromeFlags(LighthouseOptions{NoSandbox: true})
	if !strings.Contains(flagsOptIn, "--no-sandbox") {
		t.Fatalf("NoSandbox=true should include --no-sandbox, got %q", flagsOptIn)
	}
}
