package kite

import (
	"context"
	"testing"
	"time"
)

func TestIssue57SelectWithFailurePreservesMultiSelection(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '<select id="sel" multiple aria-label="Colors">' +
			'<option value="r" selected>Red</option>' +
			'<option value="g" disabled>Green</option>' +
			'<option value="b">Blue</option>' +
			'</select>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `combobox "Colors"`)

	selected := func() string {
		t.Helper()
		v, err := p.Eval(ctx, `Array.from(document.querySelectorAll('#sel option')).filter(o => o.selected).map(o => o.value).join(',')`)
		if err != nil {
			t.Fatal(err)
		}
		return v.String()
	}

	if _, err := p.SelectWith(ctx, ref, SelectOptions{Values: []string{"missing"}}); err == nil {
		t.Fatal("SelectWith(missing) succeeded, want error")
	}
	if got := selected(); got != "r" {
		t.Fatalf("selection after no-match SelectWith = %q, want %q (previous selection was wiped)", got, "r")
	}
	if _, err := p.SelectWith(ctx, ref, SelectOptions{Values: []string{"g"}}); err == nil {
		t.Fatal("SelectWith(disabled) succeeded, want error")
	}
	if got := selected(); got != "r" {
		t.Fatalf("selection after disabled SelectWith = %q, want %q (previous selection was wiped)", got, "r")
	}
	if _, err := p.SelectWith(ctx, ref, SelectOptions{Values: []string{"b"}}); err != nil {
		t.Fatalf("SelectWith(b) failed: %v", err)
	}
	if got := selected(); got != "b" {
		t.Fatalf("selection after successful SelectWith = %q, want %q", got, "b")
	}
}

func TestIssue60ReadClipboardCapsAt64KiB(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WriteClipboard(ctx, "seed"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, "async () => { await navigator.clipboard.writeText('a'.repeat(70000)); return true; }"); err != nil {
		t.Fatal(err)
	}
	got, err := p.ReadClipboard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > maxClipboardBytes {
		t.Fatalf("ReadClipboard returned %d bytes, want capped at %d bytes", len(got), maxClipboardBytes)
	}
	if len(got) == 0 {
		t.Fatal("ReadClipboard returned empty text, want capped content")
	}
}

func TestIssue61EmulateDeviceValidationAndTouchReset(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}

	if err := p.EmulateDevice(ctx, DeviceOptions{Width: 400}); err == nil {
		t.Fatal("EmulateDevice(Width=400) returned nil, want validation error (height missing)")
	}
	if err := p.EmulateDevice(ctx, DeviceOptions{Height: 400}); err == nil {
		t.Fatal("EmulateDevice(Height=400) returned nil, want validation error (width missing)")
	}

	if err := p.EmulateDevice(ctx, DeviceOptions{Device: "iphone-15"}); err != nil {
		t.Fatalf("EmulateDevice(iphone-15): %v", err)
	}
	touchOn, err := p.Eval(ctx, "navigator.maxTouchPoints > 0 || 'ontouchstart' in window")
	if err != nil {
		t.Fatal(err)
	}
	if touchOn.String() != "true" {
		t.Fatalf("touch after iphone-15 = %q, want true", touchOn.String())
	}
	if err := p.EmulateDevice(ctx, DeviceOptions{Device: "desktop-1080p"}); err != nil {
		t.Fatalf("EmulateDevice(desktop-1080p): %v", err)
	}
	touchOff, err := p.Eval(ctx, "navigator.maxTouchPoints > 0 || 'ontouchstart' in window")
	if err != nil {
		t.Fatal(err)
	}
	if touchOff.String() != "false" {
		t.Fatalf("touch after desktop-1080p = %q, want false (stale touch emulation not disabled)", touchOff.String())
	}
}

func TestIssue61EmulateDeviceWidthOnlyDoesNotSilentlyNoop(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	before, err := p.Eval(ctx, "window.innerWidth")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.EmulateDevice(ctx, DeviceOptions{Width: 400}); err != nil {
		t.Logf("EmulateDevice(Width only) returned error (acceptable): %v", err)
		return
	}
	after, err := p.Eval(ctx, "window.innerWidth")
	if err != nil {
		t.Fatal(err)
	}
	if after.String() == before.String() {
		t.Fatalf("EmulateDevice(Width=400) returned nil but viewport stayed %s (silent no-op)", after.String())
	}
}
