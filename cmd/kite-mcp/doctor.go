package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// runDoctor implements the `kite-mcp doctor` subcommand and returns the
// process exit code: 0 when no errors remain, 1 when checks fail, 2 on usage
// errors.
func runDoctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("kite-mcp doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)

	fix := fs.Bool("fix", true, "apply safe automatic fixes")
	jsonOut := fs.Bool("json", false, "print the report as JSON")
	strict := fs.Bool("strict", false, "exit non-zero when warnings remain")
	outputDir := fs.String("output-dir", "", "output root to check (default: <cwd>/tmp)")
	var uploadRoots []string
	fs.Func("upload-root", "upload root to check (repeatable or comma-separated; default: <cwd>/uploads)", func(v string) error {
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				uploadRoots = append(uploadRoots, part)
			}
		}
		return nil
	})
	userDataDir := fs.String("user-data-dir", "", "persistent browser profile directory to validate/repair")
	bin := fs.String("bin", "", "browser executable to check (default: auto-detect)")
	cdp := fs.String("cdp", "", "DevTools endpoint to check (attach mode): ws:// URL, or http:// / https:// for /json/version discovery")
	noSandbox := fs.Bool("no-sandbox", false, "pass --no-sandbox to the smoke-test browser")
	pipe := fs.Bool("pipe", false, "use CDP pipe transport for the smoke-test browser")
	proxy := fs.String("proxy", "", "browser proxy URL to validate, e.g. http://host:port or socks5://host:port")
	timezone := fs.String("timezone", "", "page time zone to validate, e.g. Asia/Ho_Chi_Minh")
	locale := fs.String("locale", "", "browser language to validate, e.g. vi-VN")
	acceptLanguage := fs.String("accept-language", "", "Accept-Language value to validate, e.g. vi-VN,vi;q=0.9")
	userAgent := fs.String("user-agent", "", "User-Agent override to validate")
	extraArgs := fs.String("extra-args", "", "comma-separated extra browser flags for the smoke test")
	smoke := fs.Bool("smoke", true, "launch a headless browser and evaluate 1 + 1")
	timeout := fs.Duration("timeout", 30*time.Second, "timeout for browser/CDP checks")
	staleProfileAge := fs.Duration("stale-profile-age", 24*time.Hour, "minimum age before an unused kite-profile-* temp dir is removed")

	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: kite-mcp doctor [flags]")
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Check the local Kite environment and auto-fix safe problems.")
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Flags (both -flag and --flag are accepted):")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "kite-mcp doctor: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return 2
	}

	var extra []string
	if *extraArgs != "" {
		extra = strings.Split(*extraArgs, ",")
	}
	report := kite.RunDoctor(context.Background(), kite.DoctorOptions{
		Fix:             *fix,
		OutputDir:       *outputDir,
		UploadRoots:     uploadRoots,
		UserDataDir:     *userDataDir,
		BrowserPath:     *bin,
		CDPEndpoint:     *cdp,
		Smoke:           *smoke,
		NoSandbox:       *noSandbox,
		Pipe:            *pipe,
		Proxy:           *proxy,
		Timezone:        *timezone,
		Locale:          *locale,
		AcceptLanguage:  *acceptLanguage,
		UserAgent:       *userAgent,
		ExtraArgs:       extra,
		Timeout:         *timeout,
		StaleProfileAge: *staleProfileAge,
	})

	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(stderr, "kite-mcp doctor: encode report: %v\n", err)
			return 1
		}
	} else {
		renderDoctorReport(stdout, report)
	}

	if !report.OK {
		return 1
	}
	if *strict && report.Summary.Warnings > 0 {
		return 1
	}
	return 0
}

func renderDoctorReport(w io.Writer, r kite.DoctorReport) {
	fmt.Fprintf(w, "Kite doctor (%s, %s, fix=%t)\n\n", r.Platform, r.GoVersion, r.Fix)
	for _, c := range r.Checks {
		fmt.Fprintf(w, "  [%-7s] %-15s %s\n", c.Status, c.Name, c.Message)
	}
	fmt.Fprintf(w, "\nSummary: ok=%d fixed=%d warnings=%d errors=%d skipped=%d\n",
		r.Summary.OK, r.Summary.Fixed, r.Summary.Warnings, r.Summary.Errors, r.Summary.Skipped)
	if r.OK {
		fmt.Fprintln(w, "Result: PASS")
	} else {
		fmt.Fprintln(w, "Result: FAIL")
	}
}
