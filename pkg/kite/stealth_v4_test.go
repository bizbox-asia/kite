package kite

import (
	"context"
	"testing"
	"time"
)

func boolPtr(b bool) *bool { return &b }

func TestStealthV4DoctorSocks5hDeviceBoolPtrAndWebRTCTimeout(t *testing.T) {
	// 1. P17: validateBrowserProxy accepts socks5h
	if err := validateBrowserProxy("socks5h://127.0.0.1:1080"); err != nil {
		t.Fatalf("validateBrowserProxy(socks5h) = %v, want nil", err)
	}

	// 2. P14: DeviceOptions Mobile/HasTouch *bool override-to-false + WebRTCProbeOptions.Timeout
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}

	if err := p.EmulateDevice(ctx, DeviceOptions{
		Device:   "iphone-15",
		Mobile:   boolPtr(false),
		HasTouch: boolPtr(false),
	}); err != nil {
		t.Fatalf("EmulateDevice override-to-false: %v", err)
	}
	v, err := p.Eval(ctx, "navigator.maxTouchPoints")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int(); err != nil || n != 0 {
		t.Fatalf("expected maxTouchPoints=0 after HasTouch=false override, got %v (err=%v)", n, err)
	}

	rep, err := p.CheckWebRTCLeakWith(ctx, WebRTCProbeOptions{Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatalf("CheckWebRTCLeakWith: %v", err)
	}
	if rep.Status == "" {
		t.Fatal("expected non-empty WebRTCLeakReport status")
	}
}
