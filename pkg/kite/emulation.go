package kite

import (
	"context"
	"regexp"
	"strings"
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
	params := map[string]any{}
	if userAgent != "" {
		params["userAgent"] = userAgent
		if md := userAgentMetadata(userAgent); md != nil {
			params["userAgentMetadata"] = md
			if plat := platformForUA(userAgent); plat != "" {
				params["platform"] = plat
			}
		}
	} else {
		v, err := p.Eval(ctx, "navigator.userAgent")
		if err != nil {
			return err
		}
		params["userAgent"] = v.String()
	}
	if acceptLanguage != "" {
		params["acceptLanguage"] = acceptLanguage
	}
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
	if err := p.b.conn.Call(ctx, "", "Browser.grantPermissions", map[string]any{
		"permissions": []string{"geolocation"},
	}, nil); err != nil {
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
	v, err := p.Eval(ctx, `() => {
		let runtimeLeak = false;
		const prev = Error.prepareStackTrace;
		Error.prepareStackTrace = () => { runtimeLeak = true; return ''; };
		console.debug(new Error('kite_stealth_probe'));
		Error.prepareStackTrace = prev;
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

// ResetIdentity clears timezone, locale, geolocation, viewport, and extra
// header overrides on the page.
func (p *Page) ResetIdentity(ctx context.Context) error {
	for _, fn := range []func() error{
		func() error { return p.SetTimezone(ctx, "") },
		func() error { return p.SetLocale(ctx, "") },
		func() error { return p.b.conn.Call(ctx, p.SessionID, "Emulation.clearGeolocationOverride", nil, nil) },
		func() error { return p.Resize(ctx, 0, 0) },
		func() error { return p.SetExtraHeaders(ctx, nil) },
	} {
		if err := fn(); err != nil {
			return err
		}
	}
	return nil
}
