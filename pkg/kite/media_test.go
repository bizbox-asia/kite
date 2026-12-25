package kite

import (
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestScreenshotOptions(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/links")
	if err != nil {
		t.Fatal(err)
	}
	viewport, err := p.Screenshot(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	full, err := p.Screenshot(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	vw, vh := pngSize(t, viewport)
	fw, fh := pngSize(t, full)
	if fh <= vh {
		t.Fatalf("full-page height %d <= viewport height %d", fh, vh)
	}
	if fw <= 0 || fw > vw {
		t.Fatalf("full-page width %d outside (0, viewport %d]", fw, vw)
	}

	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `heading "Links"`)
	el, err := p.CaptureScreenshot(ctx, ScreenshotOptions{Ref: ref})
	if err != nil {
		t.Fatal(err)
	}
	ew, eh := pngSize(t, el)
	if ew >= vw || eh >= vh {
		t.Fatalf("element shot %dx%d not smaller than viewport %dx%d", ew, eh, vw, vh)
	}

	jpg, err := p.CaptureScreenshot(ctx, ScreenshotOptions{Format: "jpeg", Quality: 80})
	if err != nil {
		t.Fatal(err)
	}
	if len(jpg) < 2 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
		t.Fatalf("not a JPEG: % x", jpg[:4])
	}
}

func TestScreenshotIframeElementBox(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/inner" {
			_, _ = w.Write([]byte(`<!doctype html><html><body style="margin:0;background:#fff;">
			  <button id="btn" style="margin:20px;width:140px;height:44px;background:#00add8;border:0;">Inside</button>
			</body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<!doctype html><html><body style="margin:0;background:#eee;">
		  <div style="height:100px;"></div>
		  <iframe src="/inner" style="margin-left:150px;width:300px;height:120px;border:0;"></iframe>
		</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx, SnapshotOptions{Frame: "f1"})
	if err != nil {
		t.Fatal(err)
	}
	ref := ""
	for _, n := range snap.Nodes {
		if strings.Contains(n.Name, "Inside") {
			ref = n.Ref
			break
		}
	}
	if ref == "" {
		t.Fatalf("missing button ref in iframe snapshot: %s", snap.String())
	}

	shot, err := p.CaptureScreenshot(ctx, ScreenshotOptions{Ref: ref})
	if err != nil {
		t.Fatalf("CaptureScreenshot iframe ref err=%v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(shot))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if cfg.Width < 130 || cfg.Width > 150 || cfg.Height < 38 || cfg.Height > 52 {
		t.Fatalf("unexpected iframe element screenshot dimensions: %dx%d", cfg.Width, cfg.Height)
	}
	// Verify the captured pixels actually contain the #00add8 button color (not #eee background).
	img, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		t.Fatal(err)
	}
	r, g, bl, _ := img.At(4, 4).RGBA()
	if uint8(r>>8) > 30 || uint8(g>>8) < 150 || uint8(bl>>8) < 190 {
		t.Fatalf("iframe element screenshot missed button color at (4,4): rgb(%d,%d,%d)", r>>8, g>>8, bl>>8)
	}
}
