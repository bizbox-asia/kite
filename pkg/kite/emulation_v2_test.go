package kite

import (
	"context"
	"strings"
	"testing"
	"time"
)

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
