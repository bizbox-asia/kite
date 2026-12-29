package kite

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestUserAgentMetadataCoherence pins UA-CH coherence (#2): for every Chrome
// UA family the metadata must agree with the UA string itself, because a
// spoofed UA with metadata left at a different platform is a detection tell.
func TestUserAgentMetadataCoherence(t *testing.T) {
	const full = "157.0.6099.109"
	const major = "157"

	cases := []struct {
		name        string
		ua          string
		nilMetadata bool
		platform    string
		legacyPlat  string
		mobile      bool
	}{
		{
			name:       "windows",
			ua:         "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + full + " Safari/537.36",
			platform:   "Windows",
			legacyPlat: "Win32",
		},
		{
			name:       "macos",
			ua:         "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + full + " Safari/537.36",
			platform:   "macOS",
			legacyPlat: "MacIntel",
		},
		{
			name:       "android",
			ua:         "Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + full + " Mobile Safari/537.36",
			platform:   "Android",
			legacyPlat: "Linux armv8l",
			mobile:     true,
		},
		{
			name:       "linux",
			ua:         "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + full + " Safari/537.36",
			platform:   "Linux",
			legacyPlat: "Linux x86_64",
		},
		{
			name:        "non-chrome",
			ua:          "KiteTest/1.0",
			nilMetadata: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			md := userAgentMetadata(tc.ua)
			if tc.nilMetadata {
				if md != nil {
					t.Fatalf("metadata = %v, want nil for non-Chrome UA", md)
				}
				if got := platformForUA(tc.ua); got != "" {
					t.Fatalf("platformForUA = %q, want empty", got)
				}
				return
			}
			if md == nil {
				t.Fatal("metadata is nil for Chrome UA")
			}
			if got := md["platform"]; got != tc.platform {
				t.Errorf("metadata platform = %v, want %s", got, tc.platform)
			}
			if got := md["mobile"]; got != tc.mobile {
				t.Errorf("metadata mobile = %v, want %v", got, tc.mobile)
			}
			if got := md["fullVersion"]; got != full {
				t.Errorf("fullVersion = %v, want %s", got, full)
			}
			if got := platformForUA(tc.ua); got != tc.legacyPlat {
				t.Errorf("platformForUA = %q, want %q", got, tc.legacyPlat)
			}

			brands, ok := md["brands"].([]map[string]string)
			if !ok {
				t.Fatalf("brands has type %T", md["brands"])
			}
			seen := map[string]string{}
			for _, b := range brands {
				seen[b["brand"]] = b["version"]
			}
			// Both the Chromium and the Google Chrome brand must carry the
			// UA's major version; an empty or stale brand set is the F4 tell.
			for _, brand := range []string{"Chromium", "Google Chrome"} {
				if got := seen[brand]; got != major {
					t.Errorf("brand %s version = %q, want %q (brands %v)", brand, got, major, brands)
				}
			}
			fullList, ok := md["fullVersionList"].([]map[string]string)
			if !ok {
				t.Fatalf("fullVersionList has type %T", md["fullVersionList"])
			}
			for _, b := range fullList {
				if b["brand"] == "Chromium" || b["brand"] == "Google Chrome" {
					if b["version"] != full {
						t.Errorf("fullVersionList %s = %q, want %s", b["brand"], b["version"], full)
					}
				}
			}
			if strings.Contains(strings.Join(brandNames(brands), ","), "Brave") {
				t.Errorf("metadata leaks Brave brand: %v", brands)
			}
		})
	}
}

func brandNames(brands []map[string]string) []string {
	names := make([]string, 0, len(brands))
	for _, b := range brands {
		names = append(names, b["brand"])
	}
	return names
}

func TestResizeAndEmulate(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Resize(ctx, 480, 320); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "window.innerWidth + 'x' + window.innerHeight")
	if err != nil || v.String() != "480x320" {
		t.Fatalf("viewport = %q err=%v", v.String(), err)
	}
	if err := p.Resize(ctx, 0, 0); err != nil {
		t.Fatal(err)
	}

	if err := p.EmulateMedia(ctx, "", "dark"); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "matchMedia('(prefers-color-scheme: dark)').matches")
	if err != nil || v.String() != "true" {
		t.Fatalf("dark scheme = %q err=%v", v.String(), err)
	}
	if err := p.EmulateMedia(ctx, "print", ""); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "matchMedia('print').matches")
	if err != nil || v.String() != "true" {
		t.Fatalf("print media = %q err=%v", v.String(), err)
	}
	if err := p.EmulateMedia(ctx, "screen", "light"); err != nil {
		t.Fatal(err)
	}

	if err := p.SetUserAgent(ctx, "KiteTest/1.0"); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "navigator.userAgent")
	if err != nil || v.String() != "KiteTest/1.0" {
		t.Fatalf("user agent = %q err=%v", v.String(), err)
	}

	if err := p.EmulateNetworkConditions(ctx, false, 300, -1, -1); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := p.Eval(ctx, "fetch('/data').then(r => r.text())"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 200*time.Millisecond {
		t.Fatalf("throttled fetch too fast: %s", elapsed)
	}
	if err := p.EmulateNetworkConditions(ctx, false, 0, -1, -1); err != nil {
		t.Fatal(err)
	}

	if err := p.SetGeolocation(ctx, 10.5, 106.5, 1); err != nil {
		t.Fatal(err)
	}
	// The override only works together with the granted permission; a
	// timeout here means the permission was missing.
	pos, err := p.Eval(ctx, "() => new Promise(r => navigator.geolocation.getCurrentPosition(p => r(p.coords.latitude + ',' + p.coords.longitude), e => r('err:' + e.message), { timeout: 3000 }))")
	if err != nil || pos.String() != "10.5,106.5" {
		t.Fatalf("geolocation = %q err=%v, want 10.5,106.5", pos.String(), err)
	}
}

func TestTimezoneLocaleOverride(t *testing.T) {
	b, base := newTestBrowser(t, WithTimezone("Asia/Tokyo"), WithLocale("vi-VN"))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	tz, err := p.Eval(ctx, "Intl.DateTimeFormat().resolvedOptions().timeZone")
	if err != nil {
		t.Fatal(err)
	}
	if tz.String() != "Asia/Tokyo" {
		t.Fatalf("timezone = %q, want Asia/Tokyo", tz.String())
	}
	lang, err := p.Eval(ctx, "navigator.language")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(lang.String(), "vi") {
		t.Fatalf("navigator.language = %q, want vi*", lang.String())
	}
	loc, err := p.Eval(ctx, "Intl.DateTimeFormat().resolvedOptions().locale")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(loc.String(), "vi") {
		t.Fatalf("Intl locale = %q, want vi*", loc.String())
	}
	// The numeric offset must agree with the zone name: a spoofed name with
	// an unspoofed offset is an instant automation tell. Asia/Tokyo is UTC+9,
	// so getTimezoneOffset (UTC minus local) is -540.
	off, err := p.Eval(ctx, "new Date('2026-01-15T00:00:00Z').getTimezoneOffset()")
	if err != nil {
		t.Fatal(err)
	}
	n, err := off.Int()
	if err != nil {
		t.Fatal(err)
	}
	if n != -540 {
		t.Fatalf("timezone offset = %d, want -540 for Asia/Tokyo", n)
	}
}

// TestTimezoneLocaleAttachOverride covers the post-attach path (#3) used by
// emulate: overriding a page that is already open must take effect
// without a relaunch, and the offset must stay coherent with the zone name.
func TestTimezoneLocaleAttachOverride(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetTimezone(ctx, "America/New_York"); err != nil {
		t.Fatal(err)
	}
	tz, err := p.Eval(ctx, "Intl.DateTimeFormat().resolvedOptions().timeZone")
	if err != nil || tz.String() != "America/New_York" {
		t.Fatalf("timezone = %q err=%v, want America/New_York", tz.String(), err)
	}
	off, err := p.Eval(ctx, "new Date('2026-01-15T00:00:00Z').getTimezoneOffset()")
	if err != nil {
		t.Fatal(err)
	}
	n, err := off.Int()
	if err != nil {
		t.Fatal(err)
	}
	// America/New_York is UTC-5 in January (EST): offset +300.
	if n != 300 {
		t.Fatalf("timezone offset = %d, want 300 for America/New_York in January", n)
	}
	if err := p.SetLocale(ctx, "ja-JP"); err != nil {
		t.Fatal(err)
	}
	loc, err := p.Eval(ctx, "Intl.DateTimeFormat().resolvedOptions().locale")
	if err != nil || !strings.HasPrefix(loc.String(), "ja") {
		t.Fatalf("Intl locale = %q err=%v, want ja*", loc.String(), err)
	}
}

func TestUserAgentMetadata(t *testing.T) {
	const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36"
	b, base := newTestBrowser(t, WithUserAgent(ua))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Eval(ctx, "navigator.userAgent")
	if err != nil || got.String() != ua {
		t.Fatalf("userAgent = %q err=%v", got.String(), err)
	}
	brands, err := p.Eval(ctx, "JSON.stringify(navigator.userAgentData.brands)")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(brands.String(), "Google Chrome") || !strings.Contains(brands.String(), "157") {
		t.Fatalf("brands = %s", brands.String())
	}
	plat, err := p.Eval(ctx, "navigator.platform")
	if err != nil || plat.String() != "Win32" {
		t.Fatalf("platform = %q err=%v", plat.String(), err)
	}
}

// TestFillSpecialInputs pins the Fill fallback: Chromium ignores text
// insertion for input types like time, so Fill must detect the no-op, set the
// value through the native setter, dispatch input/change, and report an error
// when the control still rejects the value.

func TestPermissionsClipboardEmulateDeviceAndStealthUA(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}

	// 1. S08: HeadlessChrome UA normalization + non-zero viewport
	v, err := p.Eval(ctx, "({ua: navigator.userAgent, w: window.outerWidth, h: window.outerHeight})")
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		UA string `json:"ua"`
		W  int    `json:"w"`
		H  int    `json:"h"`
	}
	if err := v.Unmarshal(&info); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(info.UA, "HeadlessChrome") {
		t.Errorf("navigator.userAgent still contains HeadlessChrome: %q", info.UA)
	}
	if info.W < 800 || info.H < 600 {
		t.Errorf("expected headless window size >= 800x600, got %dx%d", info.W, info.H)
	}

	// 2. A18: Permissions & Clipboard (including 64 KiB cap)
	if err := p.SetPermissions(ctx, base, []string{"geolocation"}, "grant"); err != nil {
		t.Fatalf("SetPermissions grant: %v", err)
	}
	if err := p.SetPermissions(ctx, base, []string{"geolocation"}, "deny"); err != nil {
		t.Fatalf("SetPermissions deny: %v", err)
	}
	if err := p.SetPermissions(ctx, base, nil, "reset"); err != nil {
		t.Fatalf("SetPermissions reset: %v", err)
	}

	if err := p.WriteClipboard(ctx, strings.Repeat("a", 64*1024+1)); err == nil {
		t.Fatal("expected error when clipboard text exceeds 64 KiB")
	}
	if err := p.WriteClipboard(ctx, "kite-clipboard-ok"); err != nil {
		t.Fatalf("WriteClipboard: %v", err)
	}
	gotClip, err := p.ReadClipboard(ctx)
	if err != nil {
		t.Fatalf("ReadClipboard: %v", err)
	}
	if gotClip != "kite-clipboard-ok" {
		t.Errorf("ReadClipboard = %q, want kite-clipboard-ok", gotClip)
	}

	// 3. A19: EmulateDevice preset + touch/DPR
	if err := p.EmulateDevice(ctx, DeviceOptions{Device: "iphone-15"}); err != nil {
		t.Fatalf("EmulateDevice: %v", err)
	}
	dv, err := p.Eval(ctx, "({w: window.screen.width, dpr: window.devicePixelRatio, touch: 'ontouchstart' in window || navigator.maxTouchPoints > 0, ua: navigator.userAgent})")
	if err != nil {
		t.Fatal(err)
	}
	var dev struct {
		W     int     `json:"w"`
		DPR   float64 `json:"dpr"`
		Touch bool    `json:"touch"`
		UA    string  `json:"ua"`
	}
	if err := dv.Unmarshal(&dev); err != nil {
		t.Fatal(err)
	}
	if dev.W != 393 || dev.DPR != 3 || !dev.Touch || !strings.Contains(dev.UA, "iPhone") {
		t.Errorf("unexpected iphone-15 emulation: %+v", dev)
	}
}
