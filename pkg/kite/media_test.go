package kite

import (
	"context"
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
