package launcher

import (
	"strings"
	"testing"
)

func TestLaunchArgs(t *testing.T) {
	args := launchArgs(Options{
		Locale:    "vi-VN",
		ExtraArgs: []string{"--proxy-server=http://127.0.0.1:8899"},
	}, "profile", 1234)
	line := strings.Join(args, " ")
	for _, want := range []string{
		"--remote-debugging-port=1234",
		"--lang=vi-VN",
		"--webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--window-size=1440,900",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in %s", want, line)
		}
	}
	for _, bad := range []string{
		"--enable-automation", "--disable-popup-blocking", "--remote-debugging-port=0",
		// Nothing may weaken or bypass TLS: the browser's own ClientHello
		// (JA3/JA4) is the fingerprint we want to keep.
		"--ignore-certificate-errors", "--ssl-version-min", "--ssl-version-max", "--cipher-suite-blacklist",
	} {
		if strings.Contains(line, bad) {
			t.Errorf("unexpected %q in %s", bad, line)
		}
	}

	// An explicit policy wins over the automatic one.
	explicit := launchArgs(Options{ExtraArgs: []string{
		"--proxy-server=http://127.0.0.1:8899",
		"--webrtc-ip-handling-policy=default",
	}}, "profile", 0)
	joined := strings.Join(explicit, " ")
	if strings.Count(joined, "--webrtc-ip-handling-policy") != 1 || !strings.Contains(joined, "--webrtc-ip-handling-policy=default") {
		t.Fatalf("explicit policy not respected: %s", joined)
	}

	// WithProxy adds --proxy-server and the WebRTC leak policy.
	viaProxy := strings.Join(launchArgs(Options{Proxy: "http://proxy.local:8899"}, "profile", 0), " ")
	for _, want := range []string{
		"--proxy-server=http://proxy.local:8899",
		"--webrtc-ip-handling-policy=disable_non_proxied_udp",
	} {
		if !strings.Contains(viaProxy, want) {
			t.Errorf("WithProxy missing %q in %s", want, viaProxy)
		}
	}

	// Pipe mode: no debugging port, headless: default window size for stealth hygiene (S08).
	pipe := strings.Join(launchArgs(Options{Headless: true}, "profile", 0), " ")
	if strings.Contains(pipe, "--remote-debugging-port") {
		t.Errorf("pipe mode should not set a debugging port: %s", pipe)
	}
	if !strings.Contains(pipe, "--window-size=1440,900") {
		t.Errorf("headless should set default window size: %s", pipe)
	}

	// No proxy: no WebRTC policy is injected at all.
	plain := strings.Join(launchArgs(Options{}, "profile", 0), " ")
	if strings.Contains(plain, "webrtc-ip-handling-policy") {
		t.Errorf("webrtc policy without proxy: %s", plain)
	}

	// The automatic switch is the one Chromium actually reads, exactly once;
	// the legacy --force- variant is a measured no-op and must never be added
	// automatically (see docs/internal/ANTIDETECT.md Vòng 6).
	auto := strings.Join(launchArgs(Options{Proxy: "http://proxy.local:8899"}, "profile", 0), " ")
	if got := strings.Count(auto, "--webrtc-ip-handling-policy"); got != 1 {
		t.Errorf("webrtc policy count = %d, want 1: %s", got, auto)
	}
	if strings.Contains(auto, "--force-webrtc-ip-handling-policy") {
		t.Errorf("legacy force switch added automatically: %s", auto)
	}

	// An explicit legacy --force- policy is respected too: no second policy.
	forced := strings.Join(launchArgs(Options{
		Proxy:     "http://proxy.local:8899",
		ExtraArgs: []string{"--force-webrtc-ip-handling-policy=default"},
	}, "profile", 0), " ")
	if strings.Contains(forced, "--webrtc-ip-handling-policy") {
		t.Errorf("auto policy added despite explicit force policy: %s", forced)
	}
	if !strings.Contains(forced, "--force-webrtc-ip-handling-policy=default") {
		t.Errorf("explicit force policy lost: %s", forced)
	}

	// Repeated --disable-spoofing flags are merged into one: Chromium keeps
	// only the last occurrence, which silently re-enables earlier spoofs
	// (measured: =canvas then =font -> canvas spoof on -> renderer crash).
	spoof := launchArgs(Options{ExtraArgs: []string{
		"--disable-spoofing=canvas",
		"--disable-spoofing=font",
		"--disable-spoofing=canvas",
	}}, "profile", 0)
	spoofLine := strings.Join(spoof, " ")
	if got := strings.Count(spoofLine, "--disable-spoofing"); got != 1 {
		t.Errorf("disable-spoofing count = %d, want 1: %s", got, spoofLine)
	}
	if !strings.Contains(spoofLine, "--disable-spoofing=canvas,font") {
		t.Errorf("merged spoofing flags wrong: %s", spoofLine)
	}
}
