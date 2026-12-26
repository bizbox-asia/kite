package kite

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

// CheckStatus is the outcome of one doctor check.
type CheckStatus string

const (
	// StatusOK means the check passed without changes.
	StatusOK CheckStatus = "ok"
	// StatusFixed means the check found a problem and fixed it.
	StatusFixed CheckStatus = "fixed"
	// StatusWarning means something optional is missing or needs attention.
	StatusWarning CheckStatus = "warning"
	// StatusError means a problem could not be fixed automatically.
	StatusError CheckStatus = "error"
	// StatusSkipped means the check did not apply.
	StatusSkipped CheckStatus = "skipped"
)

// DoctorOptions configures RunDoctor.
type DoctorOptions struct {
	// Fix applies safe automatic repairs. When false, checks are read-only.
	Fix bool
	// OutputDir is the MCP output root (default <cwd>/tmp).
	OutputDir string
	// UploadRoots are the allowed upload roots (default <cwd>/uploads).
	UploadRoots []string
	// UserDataDir is an optional persistent browser profile directory.
	UserDataDir string
	// BrowserPath overrides browser auto-detection.
	BrowserPath string
	// CDPEndpoint checks an existing browser instead of launching one.
	CDPEndpoint string
	// Smoke launches a headless browser and evaluates a trivial script.
	Smoke bool
	// NoSandbox passes --no-sandbox to the smoke-test browser.
	NoSandbox bool
	// Pipe uses the CDP pipe transport for the smoke-test browser.
	Pipe bool
	// Proxy, Timezone, Locale, UserAgent and AcceptLanguage mirror the
	// identity options of Launch. They are validated, compared against
	// UserDataDir (fail-closed conflict check) and applied to the smoke test.
	Proxy          string
	Timezone       string
	Locale         string
	UserAgent      string
	AcceptLanguage string
	ViewportWidth  int
	ViewportHeight int
	// ExtraArgs are extra browser flags applied to the smoke test.
	ExtraArgs []string
	// Timeout bounds browser and CDP checks (default 30s).
	Timeout time.Duration
	// TempDir overrides os.TempDir() when scanning stale kite-profile-* dirs.
	TempDir string
	// StaleProfileAge is how old an unused kite-profile-* temp dir must be
	// before doctor removes it (default 24h).
	StaleProfileAge time.Duration
}

// DoctorCheck is one diagnostic result.
type DoctorCheck struct {
	Name    string      `json:"name"`
	Status  CheckStatus `json:"status"`
	Message string      `json:"message"`
}

// DoctorSummary counts check statuses.
type DoctorSummary struct {
	OK       int `json:"ok"`
	Fixed    int `json:"fixed"`
	Warnings int `json:"warnings"`
	Errors   int `json:"errors"`
	Skipped  int `json:"skipped"`
}

// DoctorReport is the result of RunDoctor.
type DoctorReport struct {
	OK        bool          `json:"ok"`
	Platform  string        `json:"platform"`
	GoVersion string        `json:"goVersion"`
	Fix       bool          `json:"fix"`
	Summary   DoctorSummary `json:"summary"`
	Checks    []DoctorCheck `json:"checks"`
}

// doctorHooks allows tests to replace environment lookups without touching the
// process environment or the network.
type doctorHooks struct {
	lookBrowser func() (string, bool)
	lookExec    func(string) (string, error)
	connect     func(context.Context, string) (*Browser, error)
}

func defaultDoctorHooks() doctorHooks {
	return doctorHooks{
		lookBrowser: launcher.LookPath,
		lookExec:    exec.LookPath,
		connect:     Connect,
	}
}

// RunDoctor checks the local Kite environment and applies safe automatic fixes
// when opts.Fix is true. It never panics on missing files, missing browsers or
// unavailable optional tools; every outcome is reported as a DoctorCheck.
func RunDoctor(ctx context.Context, opts DoctorOptions) DoctorReport {
	return runDoctor(ctx, opts, defaultDoctorHooks())
}

func runDoctor(ctx context.Context, opts DoctorOptions, hooks doctorHooks) DoctorReport {
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.StaleProfileAge <= 0 {
		opts.StaleProfileAge = 24 * time.Hour
	}
	defaults := defaultDoctorHooks()
	if hooks.lookBrowser == nil {
		hooks.lookBrowser = defaults.lookBrowser
	}
	if hooks.lookExec == nil {
		hooks.lookExec = defaults.lookExec
	}
	if hooks.connect == nil {
		hooks.connect = defaults.connect
	}

	report := DoctorReport{
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
		GoVersion: runtime.Version(),
		Fix:       opts.Fix,
		Checks:    make([]DoctorCheck, 0, 12),
	}
	add := func(c DoctorCheck) { report.Checks = append(report.Checks, c) }

	add(DoctorCheck{
		Name:    "platform",
		Status:  StatusOK,
		Message: fmt.Sprintf("%s/%s, %s", runtime.GOOS, runtime.GOARCH, runtime.Version()),
	})

	if opts.CDPEndpoint != "" {
		add(checkCDP(ctx, opts.CDPEndpoint, opts.Timeout, hooks.connect))
		if opts.BrowserPath != "" {
			add(DoctorCheck{Name: "browser", Status: StatusWarning, Message: fmt.Sprintf("--bin %q is ignored in attach mode (--cdp is set)", opts.BrowserPath)})
		} else {
			add(DoctorCheck{Name: "browser", Status: StatusSkipped, Message: "attach mode (--cdp): local browser binary not required"})
		}
	} else {
		add(checkBrowser(opts.BrowserPath, hooks.lookBrowser))
	}

	add(checkBrowserConfig(opts))

	outputRoot := opts.OutputDir
	if outputRoot == "" {
		cwd, err := os.Getwd()
		if err != nil {
			add(DoctorCheck{Name: "output-dir", Status: StatusError, Message: fmt.Sprintf("resolve current directory: %v", err)})
		} else {
			outputRoot = filepath.Join(cwd, "tmp")
			add(checkDirectory("output-dir", outputRoot, opts.Fix))
		}
	} else {
		add(checkDirectory("output-dir", outputRoot, opts.Fix))
	}
	if outputRoot != "" {
		add(checkDirectory("profile-root", filepath.Join(outputRoot, "profiles"), opts.Fix))
	}

	roots, err := doctorUploadRoots(opts.UploadRoots)
	if err != nil {
		add(DoctorCheck{Name: "upload-root", Status: StatusError, Message: err.Error()})
	} else {
		for _, root := range roots {
			add(checkDirectory("upload-root", root, opts.Fix))
		}
	}

	if opts.UserDataDir != "" {
		add(checkProfile(opts.UserDataDir, opts.Fix, opts))
	}

	add(checkTempProfiles(opts.TempDir, opts.StaleProfileAge, opts.Fix))

	if opts.Smoke && opts.CDPEndpoint == "" {
		for _, c := range checkSmokeChecks(ctx, opts) {
			add(c)
		}
	}

	add(checkOptionalTool("lighthouse", "KITE_LIGHTHOUSE", "lighthouse_audit needs it: npm install -g lighthouse", hooks.lookExec))
	add(checkOptionalTool("ffmpeg", "KITE_FFMPEG", "screencast_stop with video=true needs it: install ffmpeg", hooks.lookExec))

	for _, c := range report.Checks {
		switch c.Status {
		case StatusOK:
			report.Summary.OK++
		case StatusFixed:
			report.Summary.Fixed++
		case StatusWarning:
			report.Summary.Warnings++
		case StatusError:
			report.Summary.Errors++
		case StatusSkipped:
			report.Summary.Skipped++
		}
	}
	report.OK = report.Summary.Errors == 0
	return report
}
