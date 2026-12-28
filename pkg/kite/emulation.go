package kite

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Resize overrides the page viewport in CSS pixels. Passing a non-positive
// width or height clears the override and returns to the real window size.
func (p *Page) Resize(ctx context.Context, width, height int) error {
	if width <= 0 || height <= 0 {
		return p.b.conn.Call(ctx, p.SessionID, "Emulation.clearDeviceMetricsOverride", nil, nil)
	}
	return p.b.conn.Call(ctx, p.SessionID, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             width,
		"height":            height,
		"deviceScaleFactor": 1,
		"mobile":            false,
	}, nil)
}

// EmulateMedia overrides the CSS media type ("screen", "print", ...) and/or
// the prefers-color-scheme value ("light", "dark"). Empty strings leave the
// corresponding setting untouched; passing both empty resets the media
// emulation.
func (p *Page) EmulateMedia(ctx context.Context, media, colorScheme string) error {
	params := map[string]any{}
	if media != "" {
		params["media"] = media
	}
	if colorScheme != "" {
		params["features"] = []map[string]string{{"name": "prefers-color-scheme", "value": colorScheme}}
	}
	return p.b.conn.Call(ctx, p.SessionID, "Emulation.setEmulatedMedia", params, nil)
}

var chromeVersionRE = regexp.MustCompile(`Chrome/([\d.]+)`)

// userAgentMetadata derives Client Hints metadata from a Chrome UA string so
// that an overridden user agent does not end up with empty brands, which is a
// known automation signal (F4).
func userAgentMetadata(ua string) map[string]any {
	m := chromeVersionRE.FindStringSubmatch(ua)
	if m == nil {
		return nil
	}
	full := m[1]
	major := strings.SplitN(full, ".", 2)[0]
	platform, platformVersion := "Windows", "10.0.0"
	mobile := strings.Contains(ua, "Android") || strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad")
	switch {
	case strings.Contains(ua, "Macintosh") || strings.Contains(ua, "Mac OS X"):
		platform, platformVersion = "macOS", "13.0.0"
	case strings.Contains(ua, "Android"):
		platform, platformVersion = "Android", "13.0.0"
	case strings.Contains(ua, "Linux"):
		platform, platformVersion = "Linux", "6.0.0"
	}
	return map[string]any{
		"brands": []map[string]string{
			{"brand": "Not.A/Brand", "version": "99"},
			{"brand": "Chromium", "version": major},
			{"brand": "Google Chrome", "version": major},
		},
		"fullVersionList": []map[string]string{
			{"brand": "Not.A/Brand", "version": "99.0.0.0"},
			{"brand": "Chromium", "version": full},
			{"brand": "Google Chrome", "version": full},
		},
		"fullVersion":     full,
		"platform":        platform,
		"platformVersion": platformVersion,
		"architecture":    "x86",
		"model":           "",
		"mobile":          mobile,
		"bitness":         "64",
		"wow64":           false,
	}
}

// platformForUA maps a UA string to the legacy navigator.platform value.
func platformForUA(ua string) string {
	switch {
	case strings.Contains(ua, "iPhone"):
		return "iPhone"
	case strings.Contains(ua, "iPad"):
		return "iPad"
	case strings.Contains(ua, "Windows"):
		return "Win32"
	case strings.Contains(ua, "Macintosh"):
		return "MacIntel"
	case strings.Contains(ua, "Android"):
		return "Linux armv8l"
	case strings.Contains(ua, "Linux"):
		return "Linux x86_64"
	}
	return ""
}

// SetUserAgent overrides the user agent reported by the page. For Chrome UA
// strings it also sets coherent Client Hints metadata and platform.
func (p *Page) SetUserAgent(ctx context.Context, userAgent string) error {
	return p.setUserAgentOverride(ctx, userAgent, "")
}

func (p *Page) setUserAgentOverride(ctx context.Context, userAgent, acceptLanguage string) error {
	if userAgent == "" {
		v, err := p.evalInternal(ctx, "navigator.userAgent")
		if err != nil {
			return err
		}
		userAgent = v.String()
	}
	params := userAgentOverrideParams(userAgent, acceptLanguage)
	return p.b.conn.Call(ctx, p.SessionID, "Network.setUserAgentOverride", params, nil)
}

// SetTimezone overrides the page time zone; an empty value clears it.
func (p *Page) SetTimezone(ctx context.Context, tz string) error {
	return p.b.conn.Call(ctx, p.SessionID, "Emulation.setTimezoneOverride", map[string]any{"timezoneId": tz}, nil)
}

// SetLocale overrides the JS locale; an empty value clears it.
func (p *Page) SetLocale(ctx context.Context, locale string) error {
	return p.b.conn.Call(ctx, p.SessionID, "Emulation.setLocaleOverride", map[string]any{"locale": locale}, nil)
}

// EmulateNetworkConditions throttles the page network. Throughput is in bytes
// per second; pass -1 to leave a direction unlimited and offline to cut the
// network entirely.
func (p *Page) EmulateNetworkConditions(ctx context.Context, offline bool, latencyMs, downloadBps, uploadBps int) error {
	return p.b.conn.Call(ctx, p.SessionID, "Network.emulateNetworkConditions", map[string]any{
		"offline":            offline,
		"latency":            latencyMs,
		"downloadThroughput": downloadBps,
		"uploadThroughput":   uploadBps,
	}, nil)
}

// SetGeolocation overrides the geolocation reported to the page. It also
// grants the geolocation permission: without it getCurrentPosition() never
// resolves (measured: "Timeout expired" even though the override was set).
func (p *Page) SetGeolocation(ctx context.Context, latitude, longitude, accuracy float64) error {
	permParams := map[string]any{
		"permissions": []string{"geolocation"},
	}
	if origin, err := p.Origin(ctx); err == nil && (strings.HasPrefix(origin, "http://") || strings.HasPrefix(origin, "https://")) {
		permParams["origin"] = origin
	}
	if err := p.b.conn.Call(ctx, "", "Browser.grantPermissions", permParams, nil); err != nil {
		return err
	}
	return p.b.conn.Call(ctx, p.SessionID, "Emulation.setGeolocationOverride", map[string]any{
		"latitude":  latitude,
		"longitude": longitude,
		"accuracy":  accuracy,
	}, nil)
}

func acceptLanguageForLocale(locale string) string {
	loc := strings.TrimSpace(locale)
	if loc == "" {
		return ""
	}
	if base, _, ok := strings.Cut(loc, "-"); ok && base != "" {
		return loc + "," + base + ";q=0.9"
	}
	return loc
}

// SetExtraHeaders sets extra HTTP headers on all requests from this page.
// Passing an empty map clears extra headers.
func (p *Page) SetExtraHeaders(ctx context.Context, headers map[string]string) error {
	if headers == nil {
		headers = map[string]string{}
	}
	return p.b.conn.Call(ctx, p.SessionID, "Network.setExtraHTTPHeaders", map[string]any{
		"headers": headers,
	}, nil)
}

// StealthReport summarizes runtime anti-detect coherence checks for a page.
type StealthReport struct {
	Webdriver       bool     `json:"webdriver"`
	RuntimeLeak     bool     `json:"runtime_leak"`
	UAPlatformMatch bool     `json:"ua_platform_match"`
	UserAgent       string   `json:"user_agent"`
	Platform        string   `json:"platform"`
	Languages       []string `json:"languages"`
	OK              bool     `json:"ok"`
	Warnings        []string `json:"warnings,omitempty"`
}

// CheckStealth inspects navigator.webdriver, Runtime.enable serialization
// leaks, and UA/platform coherence on the current page.
func (p *Page) CheckStealth(ctx context.Context) (StealthReport, error) {
	if p.b.runtimeEvents {
		// Filter the probe's synthetic console message in dispatchEvent while
		// the probe is in flight.
		p.stealthProbe.Add(1)
		defer p.stealthProbe.Add(-1)
	}
	v, err := p.evalMainReadOnly(ctx, `() => {
		let runtimeLeak = false;
		const prev = Error.prepareStackTrace;
		Error.prepareStackTrace = () => { runtimeLeak = true; return ''; };
		console.debug(new Error('kite_stealth_probe'));
		Error.prepareStackTrace = prev;
		// Runtime-free capture wraps console.debug and buffers the probe here;
		// drop it again so stealth checks do not appear in console output.
		const buf = window.__kite_rf_buf;
		if (buf && Array.isArray(buf.console)) {
			for (let i = buf.console.length - 1; i >= 0; i--) {
				const t = buf.console[i] && buf.console[i].text;
				if (t === 'kite_stealth_probe' || t === 'Error: kite_stealth_probe') {
					buf.console.splice(i, 1);
					break;
				}
			}
		}
		return {
			webdriver: !!navigator.webdriver,
			runtimeLeak,
			userAgent: navigator.userAgent || '',
			platform: navigator.platform || '',
			languages: Array.from(navigator.languages || [])
		};
	}`)
	if err != nil {
		return StealthReport{}, err
	}
	var raw struct {
		Webdriver   bool     `json:"webdriver"`
		RuntimeLeak bool     `json:"runtimeLeak"`
		UserAgent   string   `json:"userAgent"`
		Platform    string   `json:"platform"`
		Languages   []string `json:"languages"`
	}
	if err := v.Unmarshal(&raw); err != nil {
		return StealthReport{}, err
	}
	wantPlat := platformForUA(raw.UserAgent)
	match := wantPlat == "" || raw.Platform == wantPlat
	rep := StealthReport{
		Webdriver:       raw.Webdriver,
		RuntimeLeak:     raw.RuntimeLeak,
		UAPlatformMatch: match,
		UserAgent:       raw.UserAgent,
		Platform:        raw.Platform,
		Languages:       raw.Languages,
	}
	if rep.Webdriver {
		rep.Warnings = append(rep.Warnings, "navigator.webdriver is true")
	}
	if rep.RuntimeLeak {
		rep.Warnings = append(rep.Warnings, "CDP Runtime domain serialization leak detected")
	}
	if !rep.UAPlatformMatch {
		rep.Warnings = append(rep.Warnings, "navigator.platform does not match User-Agent")
	}
	rep.OK = len(rep.Warnings) == 0
	return rep, nil
}

// AuditManifest records the browser-level stealth/runtime configuration.
type AuditManifest struct {
	Timestamp            string `json:"timestamp"`
	RuntimeEventsEnabled bool   `json:"runtime_events_enabled"`
	HumanInput           bool   `json:"human_input"`
	FingerprintSeed      string `json:"fingerprint_seed,omitempty"`
	TimezoneOverride     string `json:"timezone_override,omitempty"`
	LocaleOverride       string `json:"locale_override,omitempty"`
}

// FingerprintReport combines CheckStealth with navigator/screen/WebGL/Intl
// fingerprint telemetry and the browser audit manifest.
type FingerprintReport struct {
	Stealth             StealthReport  `json:"stealth"`
	Behavior            BehaviorReport `json:"behavior"`
	Timezone            string         `json:"timezone"`
	Locale              string         `json:"locale"`
	HardwareConcurrency int            `json:"hardware_concurrency"`
	DeviceMemory        float64        `json:"device_memory,omitempty"`
	ScreenWidth         int            `json:"screen_width"`
	ScreenHeight        int            `json:"screen_height"`
	DPR                 float64        `json:"dpr"`
	WebGLVendor         string         `json:"webgl_vendor,omitempty"`
	WebGLRenderer       string         `json:"webgl_renderer,omitempty"`
	PluginsCount        int            `json:"plugins_count"`
	HeadlessUA          bool           `json:"headless_ua"`
	Audit               AuditManifest  `json:"audit"`
}

// FingerprintReport collects stealth, environment, and audit telemetry for the
// current page.
func (p *Page) FingerprintReport(ctx context.Context) (FingerprintReport, error) {
	stealth, err := p.CheckStealth(ctx)
	if err != nil {
		return FingerprintReport{}, err
	}
	behavior, err := p.BehaviorProbe(ctx)
	if err != nil {
		return FingerprintReport{}, err
	}
	v, err := p.evalMainReadOnly(ctx, `() => {
		let vendor = '', renderer = '';
		try {
			const c = document.createElement('canvas');
			const gl = c.getContext('webgl') || c.getContext('experimental-webgl');
			if (gl) {
				const dbg = gl.getExtension('WEBGL_debug_renderer_info');
				if (dbg) {
					vendor = String(gl.getParameter(dbg.UNMASKED_VENDOR_WEBGL) || '');
					renderer = String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) || '');
				}
			}
		} catch (_) {}
		return {
			timezone: (Intl.DateTimeFormat().resolvedOptions().timeZone) || '',
			locale: navigator.language || '',
			hc: Number(navigator.hardwareConcurrency || 0),
			dm: Number(navigator.deviceMemory || 0),
			sw: Number(screen.width || 0),
			sh: Number(screen.height || 0),
			dpr: Number(window.devicePixelRatio || 1),
			vendor,
			renderer,
			plugins: navigator.plugins ? navigator.plugins.length : 0
		};
	}`)
	if err != nil {
		return FingerprintReport{}, err
	}
	var env struct {
		Timezone string  `json:"timezone"`
		Locale   string  `json:"locale"`
		HC       int     `json:"hc"`
		DM       float64 `json:"dm"`
		SW       int     `json:"sw"`
		SH       int     `json:"sh"`
		DPR      float64 `json:"dpr"`
		Vendor   string  `json:"vendor"`
		Renderer string  `json:"renderer"`
		Plugins  int     `json:"plugins"`
	}
	if err := v.Unmarshal(&env); err != nil {
		return FingerprintReport{}, err
	}
	return FingerprintReport{
		Stealth:             stealth,
		Behavior:            behavior,
		Timezone:            env.Timezone,
		Locale:              env.Locale,
		HardwareConcurrency: env.HC,
		DeviceMemory:        env.DM,
		ScreenWidth:         env.SW,
		ScreenHeight:        env.SH,
		DPR:                 env.DPR,
		WebGLVendor:         env.Vendor,
		WebGLRenderer:       env.Renderer,
		PluginsCount:        env.Plugins,
		HeadlessUA:          strings.Contains(stealth.UserAgent, "HeadlessChrome"),
		Audit: AuditManifest{
			Timestamp:            time.Now().UTC().Format(time.RFC3339Nano),
			RuntimeEventsEnabled: p.b.RuntimeEventsEnabled(),
			HumanInput:           p.b.humanInput,
			FingerprintSeed:      p.b.fingerprintSeed,
			TimezoneOverride:     p.b.timezone,
			LocaleOverride:       effectiveLocale(p.b.locale, p.b.acceptLanguage),
		},
	}, nil
}

// WebRTCLeakReport summarizes an SDP/ICE candidate leak self-test.
type WebRTCLeakReport struct {
	Status     string   `json:"status"` // "pass", "fail", or "skipped"
	Candidates []string `json:"candidates,omitempty"`
	LeakedIPs  []string `json:"leaked_ips,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

// WebRTCProbeOptions configures CheckWebRTCLeakWith.
type WebRTCProbeOptions struct {
	STUNServers []string
	Timeout     time.Duration
}

func parseWebRTCCandidateIPs(cands []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, c := range cands {
		fields := strings.Fields(c)
		if len(fields) < 5 {
			continue
		}
		addr := fields[4]
		if strings.HasSuffix(strings.ToLower(addr), ".local") {
			continue
		}
		ip := net.ParseIP(addr)
		if ip == nil {
			continue
		}
		if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
			continue
		}
		s := ip.String()
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// CheckWebRTCLeak creates a local RTCPeerConnection offer and inspects any
// gathered ICE/SDP candidates for non-loopback host/srflx IP leaks (IPv4 + IPv6).
func (p *Page) CheckWebRTCLeak(ctx context.Context) (WebRTCLeakReport, error) {
	return p.CheckWebRTCLeakWith(ctx, WebRTCProbeOptions{})
}

// CheckWebRTCLeakWith runs the WebRTC leak probe with optional STUN servers.
func (p *Page) CheckWebRTCLeakWith(ctx context.Context, opts WebRTCProbeOptions) (WebRTCLeakReport, error) {
	var iceServers []map[string]any
	if len(opts.STUNServers) > 0 {
		iceServers = []map[string]any{{"urls": opts.STUNServers}}
	} else {
		iceServers = []map[string]any{}
	}
	timeoutMs := int(opts.Timeout.Milliseconds())
	if timeoutMs <= 0 {
		timeoutMs = 400
	}
	v, err := p.evalMainReadOnly(ctx, `async (iceServers, timeoutMs) => {
		if (typeof RTCPeerConnection === 'undefined') {
			return { status: 'skipped', reason: 'RTCPeerConnection unavailable' };
		}
		const cands = [];
		const pc = new RTCPeerConnection({ iceServers });
		try {
			pc.createDataChannel('probe');
			await new Promise((resolve) => {
				let done = false;
				const finish = () => { if (!done) { done = true; resolve(); } };
				const timer = setTimeout(finish, timeoutMs);
				pc.onicecandidate = (ev) => {
					if (!ev || !ev.candidate) {
						clearTimeout(timer);
						finish();
						return;
					}
					const c = ev.candidate.candidate || '';
					if (c) cands.push(c);
				};
				pc.createOffer().then(o => pc.setLocalDescription(o)).catch(() => {
					clearTimeout(timer);
					finish();
				});
			});
		} finally {
			pc.close();
		}
		return { status: 'pass', candidates: cands };
	}`, iceServers, timeoutMs)
	if err != nil {
		return WebRTCLeakReport{}, err
	}
	var rep WebRTCLeakReport
	if err := v.Unmarshal(&rep); err != nil {
		return WebRTCLeakReport{}, err
	}
	if rep.Status == "skipped" {
		return rep, nil
	}
	rep.LeakedIPs = parseWebRTCCandidateIPs(rep.Candidates)
	if len(rep.LeakedIPs) > 0 {
		rep.Status = "fail"
	} else {
		rep.Status = "pass"
	}
	return rep, nil
}

// applyCurrentViewportDPR overrides devicePixelRatio using the page's current
// inner size. It is used when a profile sets DPR without an explicit viewport.
func (p *Page) applyCurrentViewportDPR(ctx context.Context, dpr float64) error {
	if dpr <= 0 {
		return nil
	}
	v, err := p.evalInternal(ctx, "({w: window.innerWidth, h: window.innerHeight})")
	if err != nil {
		return err
	}
	var size struct {
		W int `json:"w"`
		H int `json:"h"`
	}
	if err := v.Unmarshal(&size); err != nil {
		return err
	}
	if size.W <= 0 || size.H <= 0 {
		return nil
	}
	return p.b.conn.Call(ctx, p.SessionID, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             size.W,
		"height":            size.H,
		"deviceScaleFactor": dpr,
		"mobile":            false,
	}, nil)
}

// ResetIdentity clears timezone, locale, geolocation, viewport, and extra
// header overrides on the page.
func (p *Page) ResetIdentity(ctx context.Context) error {
	for _, fn := range []func() error{
		func() error { return p.SetTimezone(ctx, "") },
		func() error { return p.SetLocale(ctx, "") },
		func() error { return p.b.conn.Call(ctx, p.SessionID, "Emulation.clearGeolocationOverride", nil, nil) },
		func() error { return p.Resize(ctx, 0, 0) },
		func() error {
			return p.b.conn.Call(ctx, p.SessionID, "Emulation.setTouchEmulationEnabled", map[string]any{"enabled": false}, nil)
		},
		func() error {
			if p.b.hardwareConcurrency > 0 {
				return p.b.conn.Call(ctx, p.SessionID, "Emulation.setHardwareConcurrencyOverride", map[string]any{"hardwareConcurrency": runtime.NumCPU()}, nil)
			}
			return nil
		},
		func() error {
			return p.b.conn.Call(ctx, p.SessionID, "Emulation.setEmulatedMedia", map[string]any{}, nil)
		},
		func() error { return p.SetExtraHeaders(ctx, nil) },
	} {
		if err := fn(); err != nil {
			return err
		}
	}
	return nil
}

const maxClipboardBytes = 64 * 1024

// SetPermissions grants, denies, or resets browser permissions for an origin.
// setting must be "grant", "deny", or "reset" (defaults to "grant").
func (p *Page) SetPermissions(ctx context.Context, origin string, permissions []string, setting string) error {
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("permissions: invalid origin %q (want http(s)://host)", origin)
		}
	}
	if setting == "" {
		setting = "grant"
	}
	switch setting {
	case "reset":
		params := map[string]any{}
		if origin != "" {
			params["origin"] = origin
		}
		return p.b.conn.Call(ctx, "", "Browser.resetPermissions", params, nil)
	case "grant":
		if len(permissions) == 0 {
			return fmt.Errorf("permissions: at least one permission is required for grant")
		}
		params := map[string]any{"permissions": permissions}
		if origin != "" {
			params["origin"] = origin
		}
		return p.b.conn.Call(ctx, "", "Browser.grantPermissions", params, nil)
	case "deny":
		if len(permissions) == 0 {
			return fmt.Errorf("permissions: at least one permission is required for deny")
		}
		for _, perm := range permissions {
			params := map[string]any{
				"permission": map[string]any{"name": perm},
				"setting":    "denied",
			}
			if origin != "" {
				params["origin"] = origin
			}
			if err := p.b.conn.Call(ctx, "", "Browser.setPermission", params, nil); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("permissions: unknown setting %q (want grant, deny, or reset)", setting)
	}
}

func (p *Page) ensureClipboardPermission(ctx context.Context) {
	v, err := p.evalInternal(ctx, "window.location.origin")
	if err != nil {
		return
	}
	origin := v.String()
	if strings.HasPrefix(origin, "http://") || strings.HasPrefix(origin, "https://") {
		_ = p.b.conn.Call(ctx, "", "Browser.grantPermissions", map[string]any{
			"origin":      origin,
			"permissions": []string{"clipboardReadWrite", "clipboardSanitizedWrite"},
		}, nil)
	}
}

// ReadClipboard reads text from the browser clipboard, capped at 64 KiB.
func (p *Page) ReadClipboard(ctx context.Context) (string, error) {
	p.ensureClipboardPermission(ctx)
	v, err := p.evalInternal(ctx, "async () => await navigator.clipboard.readText()")
	if err != nil {
		return "", err
	}
	return truncateUTF8Bytes(v.String(), maxClipboardBytes), nil
}

func truncateUTF8Bytes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	end := max
	for end > 0 && !utf8.ValidString(s[:end]) {
		end--
	}
	return s[:end]
}

// WriteClipboard writes text (capped at 64 KiB) to the browser clipboard.
func (p *Page) WriteClipboard(ctx context.Context, text string) error {
	if len(text) > maxClipboardBytes {
		return fmt.Errorf("clipboard: text exceeds %d byte limit (%d bytes)", maxClipboardBytes, len(text))
	}
	p.ensureClipboardPermission(ctx)
	_, err := p.evalInternal(ctx, "async (t) => { await navigator.clipboard.writeText(t); return true; }", text)
	return err
}

// DeviceOptions configures EmulateDevice.
type DeviceOptions struct {
	Device            string
	Width             int
	Height            int
	DeviceScaleFactor float64
	Mobile            *bool
	HasTouch          *bool
	UserAgent         string
}

func ptrBool(b bool) *bool { return &b }

var devicePresets = map[string]DeviceOptions{
	"iphone-15": {
		Width:             393,
		Height:            852,
		DeviceScaleFactor: 3,
		Mobile:            ptrBool(true),
		HasTouch:          ptrBool(true),
		UserAgent:         "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
	},
	"pixel-8": {
		Width:             412,
		Height:            915,
		DeviceScaleFactor: 2.625,
		Mobile:            ptrBool(true),
		HasTouch:          ptrBool(true),
		UserAgent:         "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36",
	},
	"ipad": {
		Width:             820,
		Height:            1180,
		DeviceScaleFactor: 2,
		Mobile:            ptrBool(true),
		HasTouch:          ptrBool(true),
		UserAgent:         "Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
	},
	"desktop-1080p": {
		Width:             1920,
		Height:            1080,
		DeviceScaleFactor: 1,
		Mobile:            ptrBool(false),
		HasTouch:          ptrBool(false),
	},
	"macbook-air": {
		Width:             1440,
		Height:            900,
		DeviceScaleFactor: 2,
		Mobile:            ptrBool(false),
		HasTouch:          ptrBool(false),
	},
}

// EmulateDevice applies a device preset and/or explicit viewport, DPR, mobile,
// touch, and user-agent overrides.
func (p *Page) EmulateDevice(ctx context.Context, opts DeviceOptions) error {
	if (opts.Width != 0 || opts.Height != 0) && (opts.Width <= 0 || opts.Height <= 0) {
		return fmt.Errorf("emulate: width and height must be provided together and be > 0 (got width=%d height=%d)", opts.Width, opts.Height)
	}
	eff := opts
	if opts.Device != "" {
		preset, ok := devicePresets[strings.ToLower(opts.Device)]
		if !ok {
			names := make([]string, 0, len(devicePresets))
			for name := range devicePresets {
				names = append(names, name)
			}
			sort.Strings(names)
			return fmt.Errorf("emulate: unknown device preset %q (want %s)", opts.Device, strings.Join(names, ", "))
		}
		eff = preset
		if opts.Width > 0 && opts.Height > 0 {
			eff.Width = opts.Width
			eff.Height = opts.Height
		}
		if opts.DeviceScaleFactor > 0 {
			eff.DeviceScaleFactor = opts.DeviceScaleFactor
		}
		if opts.Mobile != nil {
			eff.Mobile = opts.Mobile
		}
		if opts.HasTouch != nil {
			eff.HasTouch = opts.HasTouch
		}
		if opts.UserAgent != "" {
			eff.UserAgent = opts.UserAgent
		}
	}
	mobile := eff.Mobile != nil && *eff.Mobile
	hasTouch := eff.HasTouch != nil && *eff.HasTouch
	if eff.Width > 0 && eff.Height > 0 {
		dpr := eff.DeviceScaleFactor
		if dpr <= 0 {
			dpr = 1
		}
		if err := p.b.conn.Call(ctx, p.SessionID, "Emulation.setDeviceMetricsOverride", map[string]any{
			"width":             eff.Width,
			"height":            eff.Height,
			"deviceScaleFactor": dpr,
			"mobile":            mobile,
		}, nil); err != nil {
			return err
		}
	}
	// Always sync touch emulation, including disabling stale touch state when
	// switching from a touch preset back to a desktop preset.
	touchEnabled := hasTouch || mobile
	touchParams := map[string]any{"enabled": touchEnabled}
	if touchEnabled {
		touchParams["maxTouchPoints"] = 1
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Emulation.setTouchEmulationEnabled", touchParams, nil); err != nil {
		return err
	}
	if eff.UserAgent != "" {
		if err := p.SetUserAgent(ctx, eff.UserAgent); err != nil {
			return err
		}
	}
	return nil
}
