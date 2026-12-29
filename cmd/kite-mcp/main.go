// Command kite-mcp serves Kite over the Model Context Protocol on stdio.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/bizbox-asia/kite/pkg/kite"
	kitemcp "github.com/bizbox-asia/kite/pkg/mcp"
)

// mainCLI holds the parsed kite-mcp command-line configuration.
type mainCLI struct {
	showVersion bool
	options     kitemcp.Options
}

// registerMainFlags declares all kite-mcp flags on flag.CommandLine and returns
// a builder that converts the parsed values into mainCLI. It is separated from
// main so flag wiring can be tested with a fresh FlagSet.
func registerMainFlags() func() mainCLI {
	showVersion := flag.Bool("version", false, "print kite-mcp version and exit")
	headless := flag.Bool("headless", false, "run the browser without a window")
	bin := flag.String("bin", "", "browser executable (default: auto-detect)")
	cdp := flag.String("cdp", "", "attach to a running browser at this DevTools endpoint (ws:// URL, or http:// / https:// for /json/version discovery)")
	pipe := flag.Bool("pipe", false, "use the CDP pipe transport instead of a WebSocket port (note: pipe sets navigator.webdriver)")
	noSandbox := flag.Bool("no-sandbox", false, "disable the browser sandbox")
	runtimeEvents := flag.Bool("runtime-events", false, "enable the CDP Runtime domain (console/exception capture, detectable by anti-bot scripts)")
	humanInput := flag.Bool("human-input", false, "glide the mouse like a person (slower, less bot-like); combine with --human-profile")
	humanProfile := ""
	flag.Func("human-profile", "human-input speed preset: natural (default, ~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and dwell)", func(v string) error {
		if _, err := kite.HumanProfileSpecFor(v); err != nil {
			return err
		}
		humanProfile = v
		return nil
	})
	userDataDir := flag.String("user-data-dir", "", "reuse this browser profile directory")
	profileDir := flag.String("profile-dir", "", "Chromium profile subdirectory inside --user-data-dir (e.g. Default or Profile 1)")
	installedBrowser := flag.String("installed-browser", "", "discover and use an existing installed browser profile (chrome, edge, brave, chromium)")
	cloneProfile := flag.Bool("clone-profile", false, "clone the selected profile into an isolated temporary directory before launch")
	keepProfile := flag.Bool("keep-profile", false, "keep the profile directory after the browser closes")
	timezone := flag.String("timezone", "", "page time zone, e.g. Asia/Ho_Chi_Minh (match your proxy exit)")
	locale := flag.String("locale", "", "browser language, e.g. vi-VN")
	acceptLanguage := flag.String("accept-language", "", "Accept-Language header sent to pages, e.g. vi-VN,vi;q=0.9")
	proxy := flag.String("proxy", "", "browser proxy URL, e.g. http://host:port or socks5://host:port (WebRTC leak policy is added automatically)")
	proxyBypass := flag.String("proxy-bypass", "", "comma-separated hostnames/wildcards that bypass --proxy, e.g. localhost,.internal")
	userAgent := flag.String("user-agent", "", "override the user agent (also sets coherent Client Hints metadata and navigator.platform)")
	extraArgs := flag.String("extra-args", "", "comma-separated extra browser flags, e.g. --fingerprint=1234,--fingerprint-platform=windows")
	allowUnsafeArgs := flag.Bool("allow-unsafe-args", false, "allow Chromium flags in --extra-args that bypass Kite security/confinement controls")
	outputDir := flag.String("output-dir", "", "confine file outputs to this directory (default: <cwd>/tmp)")
	profileRoot := flag.String("profile-root", "", "confine profile_* and session.profile_dir to this directory (default: <output-dir>/profiles)")
	downloadDir := flag.String("download-dir", "", "opt in to browser downloads inside --output-dir (default: downloads disabled)")
	maxSessions := flag.Int("max-sessions", 0, "maximum concurrent browser sessions (0 = default 8, capped at 32)")
	allowAbsolute := flag.Bool("allow-absolute-paths", false, "allow absolute output paths inside --output-dir")
	overwrite := flag.Bool("overwrite", false, "allow overwriting existing output files")
	var uploadRoots []string
	flag.Func("upload-root", "directory allowed for upload_file/drop (repeatable; default: <cwd>/uploads)", func(v string) error {
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				uploadRoots = append(uploadRoots, part)
			}
		}
		return nil
	})
	includeSecrets := flag.Bool("include-secrets", false, "return plaintext password values from snapshot/get_attribute (unsafe; off by default)")
	allowPrivateNet := flag.Bool("allow-private-net", false, "allow navigation to loopback, private, and link-local addresses")
	navigateSettle := flag.Bool("navigate-settle", true, "wait for adaptive DOM quiet after Navigate completes (false = return at readyState complete)")
	callTimeout := flag.Duration("call-timeout", 0, "default per-call timeout for MCP tools/call (0 = 30s default; negative disables)")
	autoBypass := flag.Bool("auto-bypass", false, "opt in to automatic handling of detected CAPTCHA/anti-bot challenges via a registered bypass strategy (off by default = detect + human handoff only)")
	bypassTimeout := flag.Duration("bypass-timeout", 0, "strict per-attempt timeout for --auto-bypass (0 = 5s default)")
	bypassMaxAttempts := flag.Int("bypass-max-attempts", 0, "maximum --auto-bypass attempts per challenge (0 = 1 default, capped at 3)")
	captureBodies := flag.Bool("capture-bodies", false, "capture response bodies eagerly for text-like responses (off by default)")
	maxBodyBytes := flag.Int("max-body-bytes", 0, "per-response eager body capture cap in bytes (0 = 64 KiB default when --capture-bodies is set)")
	toolset := flag.String("toolset", "full", "MCP toolset profile: full (default, 81 tools), core, scrape, interact, or audit")
	auditLog := flag.String("audit-log", "", "append structured JSONL audit records of every tool call and security denial to this file")
	auditMaxMB := flag.Int("audit-max-mb", 10, "rotate the audit log after this many MiB (default 10, keeps 3 rotated files)")
	policyPath := flag.String("policy", "", "fail-closed operator policy JSON file that can only narrow flags, tools, hosts, paths, secrets and limits")
	maxCalls := flag.Int("max-calls", 0, "maximum MCP tool calls per session (0 = unlimited)")
	maxBytesOut := flag.Int("max-bytes-out", 0, "maximum output bytes per session (0 = unlimited)")
	maxWallMs := flag.Int("max-wall-ms", 0, "maximum wall-clock milliseconds per session (0 = unlimited)")
	warm := flag.Bool("warm", false, "pre-launch and warm the browser on startup so the first tool call is instant")

	return func() mainCLI {
		var opts []kite.Option
		if *headless {
			opts = append(opts, kite.WithHeadless(true))
		}
		if *bin != "" {
			opts = append(opts, kite.WithBinary(*bin))
		}
		if *pipe {
			opts = append(opts, kite.WithPipe(true))
		}
		if *noSandbox {
			opts = append(opts, kite.WithNoSandbox(true))
		}
		if *runtimeEvents {
			opts = append(opts, kite.WithRuntimeEvents(true))
		}
		if *humanInput {
			opts = append(opts, kite.WithHumanInput(true))
		}
		if humanProfile != "" {
			opts = append(opts, kite.WithHumanProfile(humanProfile))
		}
		if *installedBrowser != "" {
			opts = append(opts, kite.WithInstalledProfile(*installedBrowser, *profileDir))
		} else {
			if *userDataDir != "" {
				opts = append(opts, kite.WithUserDataDir(*userDataDir))
			}
			if *profileDir != "" {
				opts = append(opts, kite.WithProfileDirectory(*profileDir))
			}
		}
		if *cloneProfile {
			opts = append(opts, kite.WithCloneProfile(true))
		}
		if *keepProfile {
			opts = append(opts, kite.WithKeepProfile(true))
		}
		if *timezone != "" {
			opts = append(opts, kite.WithTimezone(*timezone))
		}
		if *locale != "" {
			opts = append(opts, kite.WithLocale(*locale))
		}
		if *acceptLanguage != "" {
			opts = append(opts, kite.WithAcceptLanguage(*acceptLanguage))
		}
		if *proxy != "" {
			opts = append(opts, kite.WithProxy(*proxy))
		}
		if bypass := splitCommaList(*proxyBypass); len(bypass) > 0 {
			opts = append(opts, kite.WithProxyBypass(bypass...))
		}
		if *userAgent != "" {
			opts = append(opts, kite.WithUserAgent(*userAgent))
		}
		if *extraArgs != "" {
			opts = append(opts, kite.WithExtraArgs(strings.Split(*extraArgs, ",")))
		}
		if *allowUnsafeArgs {
			opts = append(opts, kite.WithAllowUnsafeArgs(true))
		}

		return mainCLI{
			showVersion: *showVersion,
			options: kitemcp.Options{
				CDPEndpoint:        *cdp,
				BrowserOptions:     opts,
				Headless:           *headless,
				OutputDir:          *outputDir,
				ProfileRoot:        *profileRoot,
				MaxSessions:        *maxSessions,
				DownloadDir:        *downloadDir,
				AllowAbsolutePaths: *allowAbsolute,
				Overwrite:          *overwrite,
				UploadRoots:        uploadRoots,
				IncludeSecrets:     *includeSecrets,
				AllowPrivateNet:    *allowPrivateNet,
				NavigateSettle:     navigateSettle,
				CallTimeout:        *callTimeout,
				AutoBypass:         *autoBypass,
				BypassTimeout:      *bypassTimeout,
				BypassMaxAttempts:  *bypassMaxAttempts,
				CaptureBodies:      *captureBodies,
				MaxBodyBytes:       *maxBodyBytes,
				Toolset:            *toolset,
				Warm:               *warm,
				AuditLog:           *auditLog,
				AuditMaxMB:         *auditMaxMB,
				PolicyPath:         *policyPath,
				MaxCalls:           *maxCalls,
				MaxBytesOut:        *maxBytesOut,
				MaxWallMs:          *maxWallMs,
			},
		}
	}
}

func splitCommaList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "doctor" {
		os.Exit(runDoctor(os.Args[2:], os.Stdout, os.Stderr))
	}

	buildCLI := registerMainFlags()
	if err := flag.CommandLine.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		os.Exit(2)
	}
	cli := buildCLI()
	if cli.showVersion {
		fmt.Printf("kite-mcp %s\n", kite.Version)
		return
	}
	if err := kitemcp.ValidatePolicyFile(cli.options.PolicyPath); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	server := kitemcp.New(cli.options)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cli.options.Warm {
		go func() { _ = server.WarmUp(ctx) }()
	}
	if err := server.Serve(ctx, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
