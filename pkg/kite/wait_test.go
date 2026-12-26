package kite

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestActionAutoWait(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/waitref")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "Late"`)

	// Too short: the button is still disabled, so the action must time out.
	if err := p.Click(ctx, ref, 100*time.Millisecond); !errors.Is(err, ErrElementDisabled) {
		t.Fatalf("short timeout err = %v", err)
	}
	// Long enough: the button enables after 400 ms.
	if err := p.Click(ctx, ref, 3*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestWaitExtensions(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => { const d = document.createElement('div'); d.id = 'waited'; d.style.width = '10px'; d.style.height = '10px'; document.body.appendChild(d); return true; }`); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#waited", StateVisible, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, "document.getElementById('waited').style.display = 'none'"); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#waited", StateHidden, 2*time.Second); err != nil {
		t.Fatal(err)
	}

	if _, err := p.Eval(ctx, "setTimeout(() => window.__kite_flag = 1, 200)"); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForFunc(ctx, "window.__kite_flag === 1", 2*time.Second); err != nil {
		t.Fatal(err)
	}

	if _, err := p.Eval(ctx, `() => { fetch('/slow'); return true; }`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && b.Inflight() == 0; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if b.Inflight() == 0 {
		t.Fatal("slow request not tracked")
	}
	start := time.Now()
	if err := b.WaitNetworkIdle(ctx, 100*time.Millisecond, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
		t.Fatalf("network idle returned early: %s", elapsed)
	}
	if got := b.Inflight(); got != 0 {
		t.Fatalf("inflight after idle = %d", got)
	}
}
