package kite

import "github.com/bizbox-asia/kite/internal/proxyfwd"

// Option configures Launch.
type Option func(*config)

type config struct {
	binPath          string
	headless         bool
	noSandbox        bool
	proxy            string
	proxyRules       []proxyfwd.OriginRule
	proxyBypass      []string
	userDataDir      string
	keepProfile      bool
	pipe             bool
	extraArgs        []string
	allowUnsafeArgs  bool
	userAgent        string
	viewportW        int
	viewportH        int
	runtimeEvents    bool
	humanInput       bool
	timezone         string
	locale           string
	acceptLanguage   string
	extraHeaders     map[string]string
	uploadRoots      []string
	navigateSettle   bool
	identityOverride bool
	maxBodyBytes     int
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
