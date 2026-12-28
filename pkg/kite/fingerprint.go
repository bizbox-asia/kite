package kite

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// resolveFingerprintSeed picks the per-session fingerprint seed: an explicit
// override wins, then a profile's FingerprintSeed, then a stable seed derived
// from the profile ID, and finally a random per-session seed.
func resolveFingerprintSeed(explicit string, profile *ProfileIdentity) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	if profile != nil {
		if s := strings.TrimSpace(profile.FingerprintSeed); s != "" {
			return s
		}
		if id := strings.TrimSpace(profile.ProfileID); id != "" {
			sum := sha256.Sum256([]byte("kite-profile-seed:" + id))
			return hex.EncodeToString(sum[:8])
		}
	}
	return randomFingerprintSeed()
}

func randomFingerprintSeed() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return hex.EncodeToString(buf[:])
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("kite-fallback-seed:%d", time.Now().UnixNano())))
	return hex.EncodeToString(sum[:8])
}

// parseAcceptLanguageTags extracts clean ordered language tags from an
// Accept-Language header value (dropping q parameters).
func parseAcceptLanguageTags(raw string) []string {
	var tags []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		tag := strings.TrimSpace(part)
		if idx := strings.Index(tag, ";"); idx >= 0 {
			tag = strings.TrimSpace(tag[:idx])
		}
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		tags = append(tags, tag)
	}
	return tags
}

// effectiveLanguageTags derives navigator.languages/Accept-Language tags.
// An explicit locale is authoritative and expands to [locale, base]; otherwise
// explicit Accept-Language tags are used.
func effectiveLanguageTags(locale, acceptLanguage string) []string {
	if loc := strings.TrimSpace(locale); loc != "" {
		tags := []string{loc}
		if base, _, ok := strings.Cut(loc, "-"); ok && base != "" && !strings.EqualFold(base, loc) {
			tags = append(tags, base)
		}
		return tags
	}
	return parseAcceptLanguageTags(acceptLanguage)
}

// effectiveLocale returns the locale to apply to Intl/browser JS: explicit
// locale first, else the primary Accept-Language tag.
func effectiveLocale(locale, acceptLanguage string) string {
	if loc := strings.TrimSpace(locale); loc != "" {
		return loc
	}
	tags := parseAcceptLanguageTags(acceptLanguage)
	if len(tags) > 0 {
		return tags[0]
	}
	return ""
}

// cdpAcceptLanguage produces the clean tag list to pass to CDP's
// Network.setUserAgentOverride acceptLanguage field. Passing quality params
// through CDP duplicates them (";q=0.9;q=0.9") and pollutes navigator.languages.
func cdpAcceptLanguage(locale, acceptLanguage string) string {
	return strings.Join(effectiveLanguageTags(locale, acceptLanguage), ",")
}

type fpGPUIdentity struct {
	vendor   string
	renderer string
}

func seededGPUIdentity(seed string) fpGPUIdentity {
	sum := sha256.Sum256([]byte("kite-gpu:" + seed))
	b := sum[:]
	families := []struct {
		name   string
		prefix string
		models []string
	}{
		{"NVIDIA", "Google Inc. (NVIDIA)", []string{
			"NVIDIA GeForce GTX 1660 SUPER", "NVIDIA GeForce RTX 3050",
			"NVIDIA GeForce RTX 3060", "NVIDIA GeForce RTX 3070",
			"NVIDIA GeForce RTX 4060", "NVIDIA GeForce RTX 4070",
		}},
		{"Intel", "Google Inc. (Intel)", []string{
			"Intel(R) UHD Graphics 620", "Intel(R) UHD Graphics 630",
			"Intel(R) UHD Graphics 730", "Intel(R) Iris(R) Xe Graphics",
		}},
		{"AMD", "Google Inc. (AMD)", []string{
			"AMD Radeon RX 580", "AMD Radeon RX 5700 XT",
			"AMD Radeon RX 6700 XT", "AMD Radeon RX 7600",
		}},
	}
	fam := families[int(b[0])%len(families)]
	model := fam.models[int(b[1])%len(fam.models)]
	drv := fmt.Sprintf("%d.%d.%d.%d",
		27+int(b[2])%6,
		20+int(b[3])%15,
		int(b[4])*7+int(b[5])%7,
		int(b[6])*31+int(b[7])%31)
	hexID := fmt.Sprintf("0x0000%04X", (uint16(b[8])<<8)|uint16(b[9]))
	var renderer string
	switch fam.name {
	case "NVIDIA":
		renderer = fmt.Sprintf("ANGLE (NVIDIA, %s Direct3D11 vs_5_0 ps_5_0, D3D11-%s)", model, drv)
	case "AMD":
		renderer = fmt.Sprintf("ANGLE (AMD, %s Direct3D11 vs_5_0 ps_5_0, D3D11-%s)", model, drv)
	default:
		renderer = fmt.Sprintf("ANGLE (Intel, %s (%s) Direct3D11 vs_5_0 ps_5_0, D3D11-%s)", model, hexID, drv)
	}
	return fpGPUIdentity{vendor: fam.prefix, renderer: renderer}
}

// buildFingerprintScript builds the init script that applies deterministic
// per-seed Canvas/WebGL/Audio/ClientRects noise and aligns navigator.languages.
func buildFingerprintScript(seed string, languages []string) string {
	seedLit, _ := json.Marshal(seed)
	langsLit, _ := json.Marshal(languages)
	if langsLit == nil || string(langsLit) == "null" {
		langsLit = []byte("[]")
	}
	gpu := seededGPUIdentity(seed)
	vendorLit, _ := json.Marshal(gpu.vendor)
	rendererLit, _ := json.Marshal(gpu.renderer)
	script := fingerprintScriptTemplate
	script = strings.ReplaceAll(script, "__SEED_LIT__", string(seedLit))
	script = strings.ReplaceAll(script, "__VENDOR_LIT__", string(vendorLit))
	script = strings.ReplaceAll(script, "__RENDERER_LIT__", string(rendererLit))
	script = strings.ReplaceAll(script, "__LANGS_LIT__", string(langsLit))
	return script
}

const fingerprintScriptTemplate = `(function (SEED, GPU_VENDOR, GPU_RENDERER, LANGUAGES) {
  try {
    var fpMark = Symbol.for('kite.fp.installed');
    if (window[fpMark]) return;
    try { Object.defineProperty(window, fpMark, { value: true, configurable: true, enumerable: false }); } catch (e) { window[fpMark] = true; }

    var seedStr = String(SEED);
    function hashStr(s) {
      var h = 2166136261 >>> 0;
      for (var i = 0; i < s.length; i++) {
        h ^= s.charCodeAt(i);
        h = Math.imul(h, 16777619) >>> 0;
      }
      return h >>> 0;
    }
    function mulberry32(a) {
      return function () {
        a |= 0; a = (a + 0x6D2B79F5) | 0;
        var t = Math.imul(a ^ (a >>> 15), 1 | a);
        t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
      };
    }
    var seedBase = hashStr('kite:' + seedStr);
    function pixNoise(i, ch) {
      var x = (Math.imul(i + 1, 0x9E3779B1) ^ seedBase ^ Math.imul(ch + 1, 0x85EBCA6B)) >>> 0;
      x ^= x >>> 16; x = Math.imul(x, 0x7FEB352D) >>> 0;
      x ^= x >>> 15; x = Math.imul(x, 0x846CA68B) >>> 0;
      x ^= x >>> 16;
      return x >>> 0;
    }
    function noiseDelta(i, ch) {
      var h = pixNoise(i, ch);
      if ((h & 1) === 0) return 0;
      return (h & 2) ? 1 : -1;
    }
    function clampByte(v) { return v < 0 ? 0 : (v > 255 ? 255 : v); }
    function applyCanvasNoise(data) {
      if (!data || typeof data.length !== 'number') return;
      var pixels = data.length >>> 2;
      for (var i = 0; i < pixels; i++) {
        var o = i * 4;
        if (data[o + 3] === 0) continue;
        for (var c = 0; c < 3; c++) {
          var d = noiseDelta(i, 16 + c);
          if (d !== 0) data[o + c] = clampByte(data[o + c] + d);
        }
      }
    }

    if (window.CanvasRenderingContext2D && CanvasRenderingContext2D.prototype.getImageData) {
      var c2d = CanvasRenderingContext2D.prototype;
      var origGet = c2d.getImageData;
      c2d.getImageData = function () {
        var img = origGet.apply(this, arguments);
        try { applyCanvasNoise(img.data); } catch (e) {}
        return img;
      };
      var elemProto = window.HTMLCanvasElement && HTMLCanvasElement.prototype;
      if (elemProto && elemProto.toDataURL) {
        var origToDataURL = elemProto.toDataURL;
        var noisyClone = function (src) {
          var clone = document.createElement('canvas');
          clone.width = src.width; clone.height = src.height;
          var cx = clone.getContext('2d');
          if (!cx) return null;
          cx.drawImage(src, 0, 0);
          var img = origGet.call(cx, 0, 0, clone.width, clone.height);
          applyCanvasNoise(img.data);
          cx.putImageData(img, 0, 0);
          return clone;
        };
        elemProto.toDataURL = function () {
          try {
            if (!this.width || !this.height) return origToDataURL.apply(this, arguments);
            var clone = noisyClone(this);
            if (!clone) return origToDataURL.apply(this, arguments);
            return origToDataURL.apply(clone, arguments);
          } catch (e) { return origToDataURL.apply(this, arguments); }
        };
        if (elemProto.toBlob) {
          var origToBlob = elemProto.toBlob;
          elemProto.toBlob = function (cb) {
            var rest = Array.prototype.slice.call(arguments, 1);
            try {
              if (!this.width || !this.height) return origToBlob.apply(this, arguments);
              var clone = noisyClone(this);
              if (!clone) return origToBlob.apply(this, arguments);
              return origToBlob.apply(clone, [cb].concat(rest));
            } catch (e) { return origToBlob.apply(this, arguments); }
          };
        }
      }
    }

    function wrapGLProto(proto) {
      if (!proto) return;
      var own = function (name) { return Object.prototype.hasOwnProperty.call(proto, name); };
      try {
        if (own('getParameter')) {
          var origGP = proto.getParameter;
          proto.getParameter = function (p) {
            if (p === 0x1F00 || p === 0x9245) return GPU_VENDOR;
            if (p === 0x1F01 || p === 0x9246) return GPU_RENDERER;
            return origGP.apply(this, arguments);
          };
        }
        if (own('readPixels')) {
          var origRP = proto.readPixels;
          proto.readPixels = function (x, y, w, h, format, type, pixels) {
            var ret = origRP.apply(this, arguments);
            try {
              if (pixels && pixels.byteLength && pixels.BYTES_PER_ELEMENT === 1 && format === 0x1908 && type === 0x1401) {
                var bytes = pixels instanceof Uint8Array ? pixels : new Uint8Array(pixels.buffer, pixels.byteOffset || 0, pixels.byteLength);
                var n = bytes.length >>> 2;
                for (var i = 0; i < n; i++) {
                  var o = i * 4;
                  if (bytes[o + 3] === 0) continue;
                  for (var c = 0; c < 3; c++) {
                    var d = noiseDelta(i, 0x900 + c);
                    if (d !== 0) bytes[o + c] = clampByte(bytes[o + c] + d);
                  }
                }
              }
            } catch (e) {}
            return ret;
          };
        }
      } catch (e) {}
    }
    if (window.WebGLRenderingContext) wrapGLProto(WebGLRenderingContext.prototype);
    if (window.WebGL2RenderingContext) wrapGLProto(WebGL2RenderingContext.prototype);

    if (window.AudioBuffer && AudioBuffer.prototype.getChannelData) {
      var origGCD = AudioBuffer.prototype.getChannelData;
      AudioBuffer.prototype.getChannelData = function (channel) {
        var arr = origGCD.call(this, channel);
        try {
          var out = new Float32Array(arr.length);
          var rnd = mulberry32(hashStr('audio:' + seedStr + ':' + channel));
          for (var i = 0; i < arr.length; i++) {
            var n = rnd();
            out[i] = arr[i] * (1 + (n - 0.5) * 4e-6);
          }
          return out;
        } catch (e) { return arr; }
      };
    }

    function makeRect(l, t, w, h) {
      try { return new DOMRect(l, t, w, h); } catch (e) {
        var r = { x: l, y: t, left: l, top: t, width: w, height: h, right: l + w, bottom: t + h };
        r.toJSON = function () { return { x: r.x, y: r.y, left: r.left, top: r.top, width: r.width, height: r.height, right: r.right, bottom: r.bottom }; };
        return r;
      }
    }
    function noisyRect(el, idx, base) {
      var tag = (el && el.tagName) || '';
      var id = (el && el.id) || '';
      var cls = (el && typeof el.className === 'string') ? el.className : '';
      var key = 'rect:' + seedStr + ':' + tag + '|' + id + '|' + cls + '|' + idx + '|' +
        base.left.toFixed(2) + ',' + base.top.toFixed(2) + ',' + base.width + ',' + base.height;
      var rnd = mulberry32(hashStr(key));
      var amp = 0.05;
      var w = Math.max(0, base.width + (rnd() - 0.5) * 2 * amp);
      var h = Math.max(0, base.height + (rnd() - 0.5) * 2 * amp);
      var l = base.left + (rnd() - 0.5) * 2 * amp;
      var t = base.top + (rnd() - 0.5) * 2 * amp;
      return makeRect(l, t, w, h);
    }
    if (window.Element && Element.prototype.getBoundingClientRect) {
      var origGBR = Element.prototype.getBoundingClientRect;
      Element.prototype.getBoundingClientRect = function () {
        var base = origGBR.call(this);
        try { return noisyRect(this, 0, base); } catch (e) { return base; }
      };
      if (Element.prototype.getClientRects) {
        var origGCR = Element.prototype.getClientRects;
        Element.prototype.getClientRects = function () {
          var list = origGCR.call(this);
          try {
            var out = [];
            for (var i = 0; i < list.length; i++) out.push(noisyRect(this, i, list[i]));
            out.item = function (i) { return out[i] || null; };
            return out;
          } catch (e) { return list; }
        };
      }
    }

    if (LANGUAGES && LANGUAGES.length) {
      try {
        Object.defineProperty(Navigator.prototype, 'language', { get: function () { return LANGUAGES[0]; }, configurable: true });
        Object.defineProperty(Navigator.prototype, 'languages', { get: function () { return Object.freeze(LANGUAGES.slice()); }, configurable: true });
      } catch (e) {}
    }
  } catch (e) {}
})(__SEED_LIT__, __VENDOR_LIT__, __RENDERER_LIT__, __LANGS_LIT__);`

func (b *Browser) fingerprintScript() string {
	if b.fingerprintSeed == "" {
		return ""
	}
	return buildFingerprintScript(b.fingerprintSeed, effectiveLanguageTags(b.locale, b.acceptLanguage))
}
