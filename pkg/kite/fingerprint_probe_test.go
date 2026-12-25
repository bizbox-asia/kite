package kite

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fpProbeJS collects the fingerprint surface that the #8 (hardwareConcurrency/
// deviceMemory) and #9 (font list) options target, plus the coherence signals
// that must stay plausible: canvas hash, WebGL renderer, UA-CH brands,
// timezone, language, screen and viewport.
const fpProbeJS = `() => {
	const c = document.createElement('canvas'); c.width = 200; c.height = 50;
	const ctx = c.getContext('2d');
	ctx.textBaseline = 'top'; ctx.font = '14px Arial';
	ctx.fillStyle = '#f60'; ctx.fillRect(125, 1, 62, 20);
	ctx.fillStyle = '#069'; ctx.fillText('Kite fingerprint 🌍', 2, 15);
	ctx.fillStyle = 'rgba(102,204,0,0.7)'; ctx.fillText('Kite fingerprint 🌍', 4, 17);
	const data = c.toDataURL(); let h = 0;
	for (let i = 0; i < data.length; i++) h = (h * 31 + data.charCodeAt(i)) | 0;
	const gl = document.createElement('canvas').getContext('webgl');
	let renderer = null;
	if (gl) { const ext = gl.getExtension('WEBGL_debug_renderer_info'); if (ext) renderer = gl.getParameter(ext.UNMASKED_RENDERER_WEBGL); }
	const span = document.createElement('span');
	span.style.cssText = 'position:absolute;left:-9999px;top:0;white-space:nowrap;visibility:hidden;font-size:72px';
	span.textContent = 'mmmmmmmmmmlli'; document.body.appendChild(span);
	const width = f => { span.style.fontFamily = f; return span.offsetWidth; };
	const mono = width('monospace'), serif = width('serif'), sans = width('sans-serif');
	// A font that cannot exist gives the pure fallback width: any candidate
	// wider/narrower than it was actually matched by the engine.
	const bogus = width('"NoSuchFontKite123", monospace');
	const candidates = ['Arial', 'Segoe UI', 'Calibri', 'Consolas', 'Tahoma', 'Verdana', 'Times New Roman'];
	const detected = candidates.filter(f => width('"' + f + '", monospace') !== bogus);
	const fontWidths = { monospace: mono, serif: serif, sansSerif: sans, bogus, arial: width('"Arial", monospace'), segoeUI: width('"Segoe UI", monospace') };
	span.remove();
	const uad = navigator.userAgentData;
	return JSON.stringify({
		webdriver: navigator.webdriver,
		ua: navigator.userAgent,
		brands: uad ? uad.brands : null,
		platform: navigator.platform,
		timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
		tzOffsetMin: new Date().getTimezoneOffset(),
		language: navigator.language,
		hardwareConcurrency: navigator.hardwareConcurrency,
		deviceMemory: navigator.deviceMemory,
		screenW: screen.width, screenH: screen.height, dpr: devicePixelRatio,
		innerW: innerWidth, innerH: innerHeight,
		webglRenderer: renderer,
		canvasHash: h,
		fontWidths,
		detectedFonts: detected,
		gpc: navigator.globalPrivacyControl ?? null
	});
}`

// probeOptions builds the opt-in launch options of the fingerprint harness:
// extra Chromium flags, and the headed / Runtime-off variants so a run can be
// compared with the production defaults.
func probeOptions() []Option {
	var extra []Option
	if raw := os.Getenv("KITE_FP_ARGS"); raw != "" {
		extra = append(extra, WithExtraArgs(strings.Split(raw, "|")))
	}
	if os.Getenv("KITE_FP_HEADED") == "1" {
		extra = append(extra, WithHeadless(false))
	}
	if os.Getenv("KITE_FP_RUNTIME") == "0" {
		extra = append(extra, WithRuntimeEvents(false))
	}
	return extra
}

type fpRun struct {
	Pass int            `json:"pass"`
	Vals map[string]any `json:"vals"`
}

// TestFingerprintProbe is the Phase-1 harness for #8/#9. It measures the same
// signals 3 times, reloads, measures 3 more times, on two hostnames, and writes
// one JSON record. It is opt-in so `go test ./...` stays fast:
//
//	KITE_FP_PROBE=1 KITE_BROWSER=<exe> KITE_FP_OUT=tmp/research/fp-probe-x.json \
//	(archived research records live in docs/internal/research/)
//	  KITE_FP_ARGS="--fingerprint=20261223|--disable-spoofing=canvas" \
//	  go test -count=1 -run TestFingerprintProbe -v .
func TestFingerprintProbe(t *testing.T) {
	if os.Getenv("KITE_FP_PROBE") == "" {
		t.Skip("fingerprint probe harness: set KITE_FP_PROBE=1 to run")
	}
	b, base := newTestBrowser(t, probeOptions()...)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	record := map[string]any{
		"binary":  os.Getenv("KITE_BROWSER"),
		"args":    os.Getenv("KITE_FP_ARGS"),
		"date":    time.Now().Format(time.RFC3339),
		"origins": []any{},
	}
	origins := []struct{ label, url string }{
		{"127.0.0.1", base + "/form"},
		{"localhost", strings.Replace(base, "127.0.0.1", "localhost", 1) + "/form"},
	}
	for _, o := range origins {
		p, err := b.Page(ctx, o.url)
		if err != nil {
			t.Fatal(err)
		}
		var runs []fpRun
		collect := func(pass int) {
			v, err := p.Eval(ctx, fpProbeJS)
			if err != nil {
				t.Fatal(err)
			}
			var vals map[string]any
			if err := json.Unmarshal([]byte(v.String()), &vals); err != nil {
				t.Fatal(err)
			}
			runs = append(runs, fpRun{Pass: pass, Vals: vals})
		}
		for i := 1; i <= 3; i++ {
			collect(i)
		}
		if err := p.Reload(ctx); err != nil {
			t.Fatal(err)
		}
		for i := 4; i <= 6; i++ {
			collect(i)
		}
		record["origins"] = append(record["origins"].([]any), map[string]any{"origin": o.label, "runs": runs})
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("fingerprint probe record:\n%s", data)
	if out := os.Getenv("KITE_FP_OUT"); out != "" {
		if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("written to %s", out)
	}
}

// TestDetectorSites runs public bot-detection pages on the configured binary
// and stores their text plus the interesting lines, so two binaries/flags can
// be compared. Opt-in like TestFingerprintProbe:
//
//	KITE_FP_PROBE=1 KITE_BROWSER=<exe> KITE_FP_LABEL=brave \
//	  go test -count=1 -run TestDetectorSites -v .
func TestDetectorSites(t *testing.T) {
	if os.Getenv("KITE_FP_PROBE") == "" {
		t.Skip("detector harness: set KITE_FP_PROBE=1 to run")
	}
	b, _ := newTestBrowser(t, probeOptions()...)
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()

	label := os.Getenv("KITE_FP_LABEL")
	if label == "" {
		label = "browser"
	}
	interesting := []string{"headless", "stealth", "lies", "trust", "webdriver", "runtime", "mainworld", "passed", "failed", "missing", "present", "bot", "detect"}
	sites := []struct {
		name string
		url  string
	}{
		{"creepjs", "https://abrahamjuliot.github.io/creepjs/"},
		{"sannysoft", "https://bot.sannysoft.com/"},
		{"rebrowser", "https://bot-detector.rebrowser.net/"},
	}
	for _, site := range sites {
		p, err := b.Page(ctx, site.url)
		if err != nil {
			t.Logf("%s: open: %v", site.name, err)
			continue
		}
		time.Sleep(6 * time.Second) // let the detector's JS compute scores
		v, err := p.Eval(ctx, "document.body.innerText")
		if err != nil {
			t.Logf("%s: eval: %v", site.name, err)
			continue
		}
		text := v.String()
		if err := os.WriteFile(filepath.Join("..", "..", "tmp", "research", "detector-"+label+"-"+site.name+".txt"), []byte(text), 0o644); err != nil {
			t.Logf("%s: write: %v", site.name, err)
		}
		var kept []string
		for _, line := range strings.Split(text, "\n") {
			low := strings.ToLower(line)
			for _, pat := range interesting {
				if strings.Contains(low, pat) {
					kept = append(kept, strings.TrimSpace(line))
					break
				}
			}
			if len(kept) >= 40 {
				break
			}
		}
		t.Logf("[%s/%s]\n%s", label, site.name, strings.Join(kept, "\n"))
	}
}
