package kite

import (
	"time"

	"github.com/bizbox-asia/kite/internal/proxyfwd"
)

// Option configures Launch.
type Option func(*config)

type config struct {
	binPath             string
	headless            bool
	noSandbox           bool
	proxy               string
	proxyRules          []proxyfwd.OriginRule
	proxyBypass         []string
	userDataDir         string
	profileDir          string
	cloneProfile        bool
	installedBrowser    string
	useInstalledProfile bool
	keepProfile         bool
	pipe                bool
	extraArgs           []string
	allowUnsafeArgs     bool
	userAgent           string
	viewportW           int
	viewportH           int
	runtimeEvents       bool
	humanInput          bool
	humanProfile        string
	timezone            string
	locale              string
	acceptLanguage      string
	fingerprintSeed     string
	extraHeaders        map[string]string
	uploadRoots         []string
	navigateSettle      bool
	identityOverride    bool
	maxBodyBytes        int
	urlPolicy           func(string) error
	verifyExitIP        bool
	exitIPEndpoint      string
	runWarmup           bool

	autoBypass        bool
	bypassStrategies  []BypassStrategy
	bypassTimeout     time.Duration
	bypassMaxAttempts int
	bypassAudit       func(BypassAuditEvent)
}

// WithBinary sets the browser executable.
func WithBinary(path string) Option { return func(c *config) { c.binPath = path } }

// WithHeadless runs the browser without a window.
func WithHeadless(v bool) Option { return func(c *config) { c.headless = v } }

// WithNoSandbox disables the browser sandbox.
func WithNoSandbox(v bool) Option { return func(c *config) { c.noSandbox = v } }

// WithProxy sets the browser proxy (e.g. socks5://127.0.0.1:1080).
func WithProxy(proxy string) Option { return func(c *config) { c.proxy = proxy } }

// WithProxyRules sets per-origin proxy routing rules (pattern -> upstream URL).
func WithProxyRules(rules ...proxyfwd.OriginRule) Option {
	return func(c *config) { c.proxyRules = append(c.proxyRules, rules...) }
}

// WithProxyBypass sets hostnames/wildcards that bypass the upstream proxy.
func WithProxyBypass(hosts ...string) Option {
	return func(c *config) { c.proxyBypass = append(c.proxyBypass, hosts...) }
}

// WithUserDataDir reuses a profile directory.
func WithUserDataDir(dir string) Option { return func(c *config) { c.userDataDir = dir } }

// WithProfileDirectory selects a Chromium profile subdirectory (such as "Default"
// or "Profile 1") inside UserDataDir.
func WithProfileDirectory(name string) Option { return func(c *config) { c.profileDir = name } }

// WithCloneProfile clones the target profile into an isolated temporary directory
// before launch, leaving the source profile untouched and avoiding lock conflicts
// when the source browser is already running.
func WithCloneProfile(v bool) Option { return func(c *config) { c.cloneProfile = v } }

// WithInstalledProfile discovers and uses an existing installed Chromium-family
// browser profile (e.g. browser="chrome", profileDir="Default" or "Profile 1").
func WithInstalledProfile(browser, profileDir string) Option {
	return func(c *config) {
		c.useInstalledProfile = true
		c.installedBrowser = browser
		c.profileDir = profileDir
	}
}

// WithKeepProfile keeps the profile directory when the browser closes.
func WithKeepProfile(v bool) Option { return func(c *config) { c.keepProfile = v } }

// WithPipe uses the CDP pipe transport instead of a WebSocket port.
func WithPipe(v bool) Option { return func(c *config) { c.pipe = v } }

// WithExtraArgs adds raw browser command-line flags.
func WithExtraArgs(args []string) Option { return func(c *config) { c.extraArgs = args } }

// WithAllowUnsafeArgs permits Chromium flags in WithExtraArgs that bypass Kite's
// default security/confinement controls (such as --disable-web-security or
// --user-data-dir). Off by default.
func WithAllowUnsafeArgs(v bool) Option { return func(c *config) { c.allowUnsafeArgs = v } }

// WithRuntimeEvents enables the CDP Runtime domain, which is what delivers
// console messages and uncaught exceptions. It is off by default because
// anti-bot scripts detect an enabled Runtime domain (error serialization
// side effects); pages still evaluate scripts without it.
func WithRuntimeEvents(v bool) Option { return func(c *config) { c.runtimeEvents = v } }

// WithHumanInput makes pointer moves glide in several jittered steps instead
// of a single teleport, which looks less machine-driven to behavioural bot
// detection. It is off by default because it trades latency for realism.
func WithHumanInput(v bool) Option { return func(c *config) { c.humanInput = v } }

// WithHumanProfile selects the human-input speed preset: natural (default
// when WithHumanInput is enabled), slow, or careful. It takes effect when
// human input is enabled via WithHumanInput or a per-call override.
func WithHumanProfile(profile string) Option {
	return func(c *config) { c.humanProfile = profile }
}

// WithTimezone overrides the page time zone (e.g. "Asia/Ho_Chi_Minh") so it
// matches the proxy exit instead of the host machine.
func WithTimezone(tz string) Option { return func(c *config) { c.timezone = tz } }

// WithLocale overrides the browser language (e.g. "vi-VN"), applied to the
// Accept-Language header, navigator.language and Intl.
func WithLocale(loc string) Option { return func(c *config) { c.locale = loc } }

// WithUserAgent overrides the browser user agent.
func WithUserAgent(ua string) Option { return func(c *config) { c.userAgent = ua } }

// WithViewport sets the page viewport.
func WithViewport(width, height int) Option {
	return func(c *config) { c.viewportW, c.viewportH = width, height }
}

// WithNavigateSettle controls whether navigations wait for the adaptive DOM
// settle period (100 ms quiet, 300 ms after mutations) after the document
// reaches readyState "complete". The default is true. Setting it to false
// makes Navigate/GoBack/GoForward/Reload return as soon as the document is
// complete, so callers can use their own WaitFor/Expect condition instead.
func WithNavigateSettle(v bool) Option {
	return func(c *config) { c.navigateSettle = v }
}

// WithIdentityOverride allows contradictory identity options to override a
// saved profile without rewriting its stored identity. It also permits using
// a user-data-dir that has no kite-profile.json.
func WithIdentityOverride(v bool) Option {
	return func(c *config) { c.identityOverride = v }
}

// WithAcceptLanguage sets the Accept-Language value sent to pages.
func WithAcceptLanguage(v string) Option {
	return func(c *config) { c.acceptLanguage = v }
}

// WithFingerprintSeed explicitly overrides the per-session fingerprint seed
// used for deterministic Canvas/WebGL/Audio/ClientRects noise. Without it, a
// saved profile's fingerprintSeed is used, or a random per-session seed.
func WithFingerprintSeed(seed string) Option {
	return func(c *config) { c.fingerprintSeed = seed }
}

// WithVerifyExitIP makes Launch verify that the browser's exit IP (fetched
// from the plain-text IP echo endpoint) matches ProfileIdentity.ExpectedExitIP.
// It requires a profile via WithUserDataDir.
func WithVerifyExitIP(v bool) Option {
	return func(c *config) { c.verifyExitIP = v }
}

// WithExitIPEndpoint overrides the plain-text IP echo URL used by
// WithVerifyExitIP (default https://api.ipify.org).
func WithExitIPEndpoint(endpoint string) Option {
	return func(c *config) { c.exitIPEndpoint = endpoint }
}

// WithRunWarmup makes Launch visit each ProfileIdentity.Warmup URL in order
// after the browser starts.
func WithRunWarmup(v bool) Option {
	return func(c *config) { c.runWarmup = v }
}

// WithExtraHeaders sets extra HTTP headers sent on every request from attached pages.
func WithExtraHeaders(headers map[string]string) Option {
	return func(c *config) {
		if len(headers) == 0 {
			return
		}
		cp := make(map[string]string, len(headers))
		for k, v := range headers {
			cp[k] = v
		}
		c.extraHeaders = cp
	}
}

// WithUploadRoots restricts files accepted by upload_file/drop and
// SetFiles/Drop. It may be called multiple times to allow several roots. When
// no root is configured, <cwd>/uploads is used.
func WithUploadRoots(roots ...string) Option {
	return func(c *config) { c.uploadRoots = append(c.uploadRoots, roots...) }
}

// WithURLPolicy installs a callback that validates every intercepted HTTP(S)
// request URL (including navigation redirects). Returning an error blocks the
// request before it reaches the target.
func WithURLPolicy(fn func(string) error) Option {
	return func(c *config) { c.urlPolicy = fn }
}

// WithCaptureBodies enables opt-in eager response-body capture up to
// maxBodyBytes per text-like response (0 = disabled; negative uses 64 KiB).
func WithCaptureBodies(maxBodyBytes int) Option {
	return func(c *config) {
		if maxBodyBytes < 0 {
			maxBodyBytes = 64 * 1024
		}
		c.maxBodyBytes = maxBodyBytes
	}
}

// WithAutoBypass enables opt-in automatic handling of detected CAPTCHA and
// anti-bot challenges on Page.HandleChallenge (and MCP navigate/act/
// check_challenge). It is off by default: when false, challenges are only
// reported with human_handoff_required=true and never interacted with. When
// enabled without WithBypassStrategy, the built-in ClickCheckboxBypass
// strategy is used.
func WithAutoBypass(v bool) Option { return func(c *config) { c.autoBypass = v } }

// WithBypassStrategy registers pluggable challenge bypass handlers. It has no
// effect unless WithAutoBypass(true) is also set. Strategies are consulted in
// order and the last one that Supports the detected provider wins.
func WithBypassStrategy(strategies ...BypassStrategy) Option {
	return func(c *config) { c.bypassStrategies = append(c.bypassStrategies, strategies...) }
}

// WithBypassTimeout sets the strict per-attempt timeout for auto-bypass
// (default DefaultBypassTimeout = 5s).
func WithBypassTimeout(d time.Duration) Option {
	return func(c *config) { c.bypassTimeout = d }
}

// WithBypassMaxAttempts sets the bounded number of bypass attempts per
// challenge (default 1, capped at MaxBypassAttempts = 3).
func WithBypassMaxAttempts(n int) Option {
	return func(c *config) { c.bypassMaxAttempts = n }
}

// WithBypassAudit registers a callback for every auto-bypass attempt (and for
// unsupported providers when auto-bypass is enabled). It is never called when
// auto-bypass is off.
func WithBypassAudit(fn func(BypassAuditEvent)) Option {
	return func(c *config) { c.bypassAudit = fn }
}
