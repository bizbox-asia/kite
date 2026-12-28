package main

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
)

func parseMainFlagsForTest(t *testing.T, args []string) (mainCLI, string, error) {
	t.Helper()
	old := flag.CommandLine
	fs := flag.NewFlagSet("kite-mcp", flag.ContinueOnError)
	var stderr bytes.Buffer
	fs.SetOutput(&stderr)
	flag.CommandLine = fs
	defer func() { flag.CommandLine = old }()
	build := registerMainFlags()
	if err := fs.Parse(args); err != nil {
		return mainCLI{}, stderr.String(), err
	}
	return build(), stderr.String(), nil
}

func TestParseMainFlagsIncludesNewFlags(t *testing.T) {
	cli, stderr, err := parseMainFlagsForTest(t, []string{
		"--max-sessions", "3",
		"--accept-language", "vi-VN,vi;q=0.9",
		"--proxy", "http://127.0.0.1:8080",
		"--proxy-bypass", "localhost, .internal",
		"--cdp", "http://127.0.0.1:9222",
	})
	if err != nil {
		t.Fatalf("parseMainFlags: %v (stderr=%s)", err, stderr)
	}
	if cli.options.MaxSessions != 3 {
		t.Fatalf("MaxSessions = %d, want 3", cli.options.MaxSessions)
	}
	cliPolicy, _, err := parseMainFlagsForTest(t, []string{"--policy", "kite.policy.json"})
	if err != nil {
		t.Fatalf("parse --policy: %v", err)
	}
	if cliPolicy.options.PolicyPath != "kite.policy.json" {
		t.Fatalf("PolicyPath = %q, want kite.policy.json", cliPolicy.options.PolicyPath)
	}
	if cli.options.CDPEndpoint != "http://127.0.0.1:9222" {
		t.Fatalf("CDPEndpoint = %q", cli.options.CDPEndpoint)
	}
	// accept-language + proxy + proxy-bypass
	if len(cli.options.BrowserOptions) != 3 {
		t.Fatalf("BrowserOptions count = %d, want 3", len(cli.options.BrowserOptions))
	}
}

func TestParseMainFlagsProxyBypassWithoutProxy(t *testing.T) {
	cli, _, err := parseMainFlagsForTest(t, []string{"--proxy-bypass", "localhost,.lan"})
	if err != nil {
		t.Fatalf("parseMainFlags: %v", err)
	}
	if len(cli.options.BrowserOptions) != 1 {
		t.Fatalf("BrowserOptions count = %d, want 1 (proxy-bypass)", len(cli.options.BrowserOptions))
	}
}

func TestParseMainFlagsDocAndDefaults(t *testing.T) {
	cli, _, err := parseMainFlagsForTest(t, []string{"--headless", "--output-dir", "out", "--max-sessions", "0"})
	if err != nil {
		t.Fatalf("parseMainFlags: %v", err)
	}
	if cli.showVersion {
		t.Fatal("showVersion should be false by default")
	}
	if cli.options.MaxSessions != 0 || cli.options.OutputDir != "out" || len(cli.options.BrowserOptions) != 1 {
		t.Fatalf("unexpected options: %+v (browser opts=%d)", cli.options, len(cli.options.BrowserOptions))
	}
}

func TestParseMainFlagsHelpListsNewFlags(t *testing.T) {
	_, stderr, err := parseMainFlagsForTest(t, []string{"--help"})
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("parseMainFlags(--help) err = %v, want flag.ErrHelp", err)
	}
	for _, want := range []string{"-max-sessions", "-accept-language", "-proxy-bypass", "-allow-unsafe-args", "-profile-root", "-download-dir", "/json/version", "-policy", "-human-profile"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("help missing %q:\n%s", want, stderr)
		}
	}
}

func TestParseMainFlagsHumanProfile(t *testing.T) {
	cli, stderr, err := parseMainFlagsForTest(t, []string{"--human-input", "--human-profile", "slow"})
	if err != nil {
		t.Fatalf("parse --human-input --human-profile: %v (stderr=%s)", err, stderr)
	}
	if len(cli.options.BrowserOptions) != 2 {
		t.Fatalf("BrowserOptions count = %d, want 2 (human-input + human-profile)", len(cli.options.BrowserOptions))
	}
	if _, _, err := parseMainFlagsForTest(t, []string{"--human-profile", "warp"}); err == nil {
		t.Fatal("invalid --human-profile accepted, want parse error")
	}
}
