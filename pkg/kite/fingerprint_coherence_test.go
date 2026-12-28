package kite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestResolveFingerprintSeedAndLanguageCoherence(t *testing.T) {
	if got := resolveFingerprintSeed("explicit", &ProfileIdentity{FingerprintSeed: "profile-seed"}); got != "explicit" {
		t.Fatalf("explicit seed = %q, want explicit", got)
	}
	if got := resolveFingerprintSeed("", &ProfileIdentity{FingerprintSeed: "profile-seed"}); got != "profile-seed" {
		t.Fatalf("profile seed = %q, want profile-seed", got)
	}
	p1 := resolveFingerprintSeed("", &ProfileIdentity{ProfileID: "profile-one"})
	p2 := resolveFingerprintSeed("", &ProfileIdentity{ProfileID: "profile-one"})
	p3 := resolveFingerprintSeed("", &ProfileIdentity{ProfileID: "profile-two"})
	if p1 == "" || p1 != p2 || p1 == p3 {
		t.Fatalf("profile-derived seeds = %q/%q/%q, want stable non-empty and distinct per profile", p1, p2, p3)
	}
	r1 := resolveFingerprintSeed("", nil)
	r2 := resolveFingerprintSeed("", nil)
	if r1 == "" || r2 == "" || r1 == r2 {
		t.Fatalf("random seeds = %q/%q, want distinct non-empty", r1, r2)
	}

	got := effectiveLanguageTags("vi-VN", "")
	if !reflect.DeepEqual(got, []string{"vi-VN", "vi"}) {
		t.Fatalf("locale tags = %v, want [vi-VN vi]", got)
	}
	if got := effectiveLanguageTags("", "ja-JP,ja;q=0.9"); !reflect.DeepEqual(got, []string{"ja-JP", "ja"}) {
		t.Fatalf("accept tags = %v, want [ja-JP ja]", got)
	}
	if got := effectiveLanguageTags("vi-VN", "en-US,en;q=0.9"); !reflect.DeepEqual(got, []string{"vi-VN", "vi"}) {
		t.Fatalf("conflicting tags = %v, want locale to win [vi-VN vi]", got)
	}
	if got := effectiveLocale("", "ja-JP,ja;q=0.9"); got != "ja-JP" {
		t.Fatalf("effectiveLocale from accept = %q, want ja-JP", got)
	}
	if got := effectiveLocale("vi-VN", "en-US,en;q=0.9"); got != "vi-VN" {
		t.Fatalf("effectiveLocale conflict = %q, want vi-VN", got)
	}
	if got := cdpAcceptLanguage("vi-VN", ""); got != "vi-VN,vi" {
		t.Fatalf("cdpAcceptLanguage = %q, want vi-VN,vi", got)
	}
	if got := cdpAcceptLanguage("", "ja-JP,ja;q=0.9"); got != "ja-JP,ja" {
		t.Fatalf("cdpAcceptLanguage from accept = %q, want ja-JP,ja", got)
	}
}

const fp122ProbeJS = `async () => {
	const fnv = (bytes) => {
		let h = 2166136261 >>> 0;
		for (let i = 0; i < bytes.length; i++) {
			h ^= bytes[i];
			h = Math.imul(h, 16777619) >>> 0;
		}
		return (h >>> 0).toString(16);
	};
	const fnvStr = (s) => {
		let h = 2166136261 >>> 0;
		for (let i = 0; i < s.length; i++) {
			h ^= s.charCodeAt(i);
			h = Math.imul(h, 16777619) >>> 0;
		}
		return (h >>> 0).toString(16);
	};
	// Canvas 2D surface
	const c = document.createElement('canvas'); c.width = 120; c.height = 40;
	const ctx = c.getContext('2d');
	ctx.fillStyle = '#f60'; ctx.fillRect(0, 0, 120, 40);
	ctx.fillStyle = '#069'; ctx.font = '14px Arial'; ctx.fillText('Kite 122', 8, 24);
	const canvasPixels = fnv(new Uint8Array(ctx.getImageData(0, 0, 120, 40).data.buffer));
	const canvasDataURL = fnvStr(c.toDataURL());
	// WebGL surface
	const glc = document.createElement('canvas'); glc.width = 16; glc.height = 16;
	const gl = glc.getContext('webgl');
	let glInfo = '', glPixels = '';
	if (gl) {
		const ext = gl.getExtension('WEBGL_debug_renderer_info');
		const vendor = ext ? gl.getParameter(ext.UNMASKED_VENDOR_WEBGL) : gl.getParameter(gl.VENDOR);
		const renderer = ext ? gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER);
		glInfo = fnvStr(String(vendor) + '|' + String(renderer) + '|' + String(gl.getParameter(gl.VENDOR)) + '|' + String(gl.getParameter(gl.RENDERER)));
		gl.clearColor(0.2, 0.4, 0.6, 1.0); gl.clear(gl.COLOR_BUFFER_BIT);
		const px = new Uint8Array(16 * 16 * 4);
		gl.readPixels(0, 0, 16, 16, gl.RGBA, gl.UNSIGNED_BYTE, px);
		glPixels = fnv(px);
	}
	// AudioContext surface
	let audio = '';
	const OAC = window.OfflineAudioContext || window.webkitOfflineAudioContext;
	if (OAC) {
		const ac = new OAC(1, 1024, 44100);
		const osc = ac.createOscillator(); osc.type = 'triangle'; osc.frequency.value = 440;
		const gain = ac.createGain(); gain.gain.value = 0.5;
		osc.connect(gain); gain.connect(ac.destination); osc.start(0);
		const buf = await ac.startRendering();
		const ch = buf.getChannelData(0);
		const u = new Uint32Array(ch.buffer, ch.byteOffset, ch.length);
		let h = 2166136261 >>> 0;
		for (let i = 0; i < u.length; i++) { h ^= u[i]; h = Math.imul(h, 16777619) >>> 0; }
		audio = (h >>> 0).toString(16);
	}
	// ClientRects surface
	const div = document.createElement('div');
	div.id = 'fp122-rect'; div.className = 'rect-probe';
	div.style.cssText = 'position:fixed;left:40px;top:30px;width:123.45px;height:37.25px';
	div.textContent = 'rect probe';
	document.body.appendChild(div);
	const r = div.getBoundingClientRect();
	const cr = div.getClientRects()[0];
	const rectStr = [r.left, r.top, r.width, r.height, cr.left, cr.top, cr.width, cr.height].map(v => String(v)).join('|');
	const rect = fnvStr(rectStr);
	div.remove();
	return JSON.stringify({ canvasPixels, canvasDataURL, glInfo, glPixels, audio, rect });
}`

type fp122Result struct {
	CanvasPixels  string `json:"canvasPixels"`
	CanvasDataURL string `json:"canvasDataURL"`
	GLInfo        string `json:"glInfo"`
	GLPixels      string `json:"glPixels"`
	Audio         string `json:"audio"`
	Rect          string `json:"rect"`
}

func probeFP122(t *testing.T, ctx context.Context, p *Page) fp122Result {
	t.Helper()
	v, err := p.Eval(ctx, fp122ProbeJS)
	if err != nil {
		t.Fatalf("fingerprint probe: %v", err)
	}
	var res fp122Result
	if err := json.Unmarshal([]byte(v.String()), &res); err != nil {
		t.Fatalf("decode fingerprint probe %q: %v", v.String(), err)
	}
	return res
}

func TestFingerprintDeterministicPerSessionAndSeeded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Session A: default random per-session seed.
	bA, baseA := newTestBrowser(t)
	pA, err := bA.Page(ctx, baseA+"/form")
	if err != nil {
		t.Fatal(err)
	}
	a1 := probeFP122(t, ctx, pA)
	a2 := probeFP122(t, ctx, pA)
	if a1 != a2 {
		t.Fatalf("repeated probes in same session differ:\n%+v\n%+v", a1, a2)
	}
	if a1.GLInfo == "" || a1.GLPixels == "" || a1.Audio == "" || a1.Rect == "" || a1.CanvasPixels == "" || a1.CanvasDataURL == "" {
		t.Fatalf("incomplete fingerprint probe (webgl=%v audio=%v): %+v", a1.GLInfo != "", a1.Audio != "", a1)
	}
	if err := pA.Reload(ctx); err != nil {
		t.Fatalf("reload: %v", err)
	}
	aReload := probeFP122(t, ctx, pA)
	if aReload != a1 {
		t.Fatalf("fingerprint changed after reload in same session:\nbefore=%+v\nafter=%+v", a1, aReload)
	}

	// Session B: separate browser launch must differ.
	bB, baseB := newTestBrowser(t)
	pB, err := bB.Page(ctx, baseB+"/form")
	if err != nil {
		t.Fatal(err)
	}
	b1 := probeFP122(t, ctx, pB)
	diffFields := map[string][2]string{
		"canvasPixels":  {a1.CanvasPixels, b1.CanvasPixels},
		"canvasDataURL": {a1.CanvasDataURL, b1.CanvasDataURL},
		"glInfo":        {a1.GLInfo, b1.GLInfo},
		"glPixels":      {a1.GLPixels, b1.GLPixels},
		"audio":         {a1.Audio, b1.Audio},
		"rect":          {a1.Rect, b1.Rect},
	}
	for name, pair := range diffFields {
		if pair[0] == pair[1] {
			t.Errorf("distinct sessions produced identical %s (%q)", name, pair[0])
		}
	}

	// Explicit seed override: identical seed => identical fingerprints across sessions.
	bC, baseC := newTestBrowser(t, WithFingerprintSeed("kite-seed-122"))
	pC, err := bC.Page(ctx, baseC+"/form")
	if err != nil {
		t.Fatal(err)
	}
	bD, baseD := newTestBrowser(t, WithFingerprintSeed("kite-seed-122"))
	pD, err := bD.Page(ctx, baseD+"/form")
	if err != nil {
		t.Fatal(err)
	}
	c1 := probeFP122(t, ctx, pC)
	d1 := probeFP122(t, ctx, pD)
	if c1 != d1 {
		t.Fatalf("explicit same seed produced different fingerprints:\n%+v\n%+v", c1, d1)
	}
	if bA.FingerprintSeed() == "" || bB.FingerprintSeed() == "" || bA.FingerprintSeed() == bB.FingerprintSeed() {
		t.Fatalf("default session seeds = %q/%q, want distinct non-empty", bA.FingerprintSeed(), bB.FingerprintSeed())
	}
	if bC.FingerprintSeed() != "kite-seed-122" || bD.FingerprintSeed() != "kite-seed-122" {
		t.Fatalf("override seeds = %q/%q, want kite-seed-122", bC.FingerprintSeed(), bD.FingerprintSeed())
	}
}

func TestLocaleTimezoneProfileCoherence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept-Language")
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><head><title>locale</title></head><body>ok</body></html>"))
	}))
	defer srv.Close()

	// Profile with locale + timezone + fingerprint seed (no explicit AcceptLanguage):
	// everything must auto-align with the profile locale and seed.
	dir := t.TempDir()
	profile := ProfileIdentity{
		Version:         1,
		ProfileID:       "coherence-profile",
		CreatedAt:       "2026-01-01T00:00:00Z",
		Timezone:        "Asia/Tokyo",
		Locale:          "vi-VN",
		FingerprintSeed: "profile-fp-122",
	}
	if err := WriteProfileIdentity(dir, profile); err != nil {
		t.Fatal(err)
	}
	bProfile, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithRuntimeEvents(true), WithUserDataDir(dir))
	if err != nil {
		t.Fatalf("profile launch: %v", err)
	}
	defer func() { _ = bProfile.Close() }()
	if got := bProfile.FingerprintSeed(); got != "profile-fp-122" {
		t.Fatalf("profile fingerprint seed = %q, want profile-fp-122", got)
	}
	pProfile, err := bProfile.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	assertLocaleCoherence := func(label string, p *Page, accept, wantLang string, wantLangs []string) {
		t.Helper()
		headerTags := stripAcceptLanguageParams(accept)
		if !reflect.DeepEqual(headerTags, wantLangs) {
			t.Fatalf("%s Accept-Language = %q -> tags %v, want %v", label, accept, headerTags, wantLangs)
		}
		if strings.Contains(accept, ";q=0.9;q=") {
			t.Fatalf("%s Accept-Language has duplicated quality params: %q", label, accept)
		}
		v, err := p.Eval(ctx, `JSON.stringify({
			lang: navigator.language,
			langs: Array.from(navigator.languages || []),
			intlLocale: Intl.DateTimeFormat().resolvedOptions().locale,
			tz: Intl.DateTimeFormat().resolvedOptions().timeZone,
			off: new Date('2026-01-15T00:00:00Z').getTimezoneOffset(),
			short: new Intl.DateTimeFormat(undefined, { timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone }).resolvedOptions().timeZone
		})`)
		if err != nil {
			t.Fatalf("%s eval: %v", label, err)
		}
		var got struct {
			Lang       string   `json:"lang"`
			Langs      []string `json:"langs"`
			IntlLocale string   `json:"intlLocale"`
			TZ         string   `json:"tz"`
			Off        int      `json:"off"`
			ShortTZ    string   `json:"short"`
		}
		if err := json.Unmarshal([]byte(v.String()), &got); err != nil {
			t.Fatalf("%s decode %q: %v", label, v.String(), err)
		}
		if got.Lang != wantLang {
			t.Fatalf("%s navigator.language = %q, want %q", label, got.Lang, wantLang)
		}
		if !reflect.DeepEqual(got.Langs, wantLangs) {
			t.Fatalf("%s navigator.languages = %v, want %v", label, got.Langs, wantLangs)
		}
		wantPrefix := strings.Split(wantLang, "-")[0]
		if !strings.HasPrefix(got.IntlLocale, wantPrefix) {
			t.Fatalf("%s Intl locale = %q, want %q*", label, got.IntlLocale, wantPrefix)
		}
		if got.TZ != "Asia/Tokyo" || got.ShortTZ != "Asia/Tokyo" {
			t.Fatalf("%s timezone = %q / %q, want Asia/Tokyo", label, got.TZ, got.ShortTZ)
		}
		if got.Off != -540 {
			t.Fatalf("%s timezone offset = %d, want -540 for Asia/Tokyo", label, got.Off)
		}
	}
	assertLocaleCoherence("profile", pProfile, gotAccept, "vi-VN", []string{"vi-VN", "vi"})

	// Accept-Language-only launch auto-aligns Intl locale, navigator.languages and header.
	bAccept, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithRuntimeEvents(true),
		WithTimezone("Asia/Tokyo"), WithAcceptLanguage("ja-JP,ja;q=0.9"))
	if err != nil {
		t.Fatalf("accept-language launch: %v", err)
	}
	defer func() { _ = bAccept.Close() }()
	pAccept, err := bAccept.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	assertLocaleCoherence("accept-only", pAccept, gotAccept, "ja-JP", []string{"ja-JP", "ja"})
}

func stripAcceptLanguageParams(header string) []string {
	var out []string
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(part)
		if idx := strings.Index(tag, ";"); idx >= 0 {
			tag = strings.TrimSpace(tag[:idx])
		}
		if tag != "" {
			out = append(out, tag)
		}
	}
	return out
}
