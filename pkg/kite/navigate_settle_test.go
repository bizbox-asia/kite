package kite

import (
	"context"
	"testing"
	"time"
)

func TestNavigateSettleOption(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	fastBrowser, fastBase := newTestBrowser(t, WithNavigateSettle(false))
	if fastBrowser.NavigateSettle() {
		t.Fatal("NavigateSettle() = true, want false")
	}
	fastPage, err := fastBrowser.Page(ctx, fastBase+"/form")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := fastPage.Navigate(ctx, fastBase+"/timers"); err != nil {
		t.Fatal(err)
	}
	fastElapsed := time.Since(start)
	title, err := fastPage.Eval(ctx, "document.title")
	if err != nil || title.String() != "timers" {
		t.Fatalf("title immediately after fast Navigate = %q err=%v", title.String(), err)
	}

	slowBrowser, slowBase := newTestBrowser(t)
	if !slowBrowser.NavigateSettle() {
		t.Fatal("default NavigateSettle() = false, want true")
	}
	slowPage, err := slowBrowser.Page(ctx, slowBase+"/form")
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	if err := slowPage.Navigate(ctx, slowBase+"/timers"); err != nil {
		t.Fatal(err)
	}
	slowElapsed := time.Since(start)

	if slowElapsed < 250*time.Millisecond {
		t.Fatalf("default Navigate returned before /timers settled: %s", slowElapsed)
	}
	if fastElapsed >= slowElapsed/2 {
		t.Fatalf("fast Navigate = %s, default = %s; expected fast < half of default", fastElapsed, slowElapsed)
	}

	slowBrowser.SetNavigateSettle(false)
	if slowBrowser.NavigateSettle() {
		t.Fatal("SetNavigateSettle(false) did not stick")
	}
	start = time.Now()
	if err := slowPage.Navigate(ctx, slowBase+"/form"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed >= slowElapsed/2 {
		t.Fatalf("SetNavigateSettle(false) navigate took %s, default took %s", elapsed, slowElapsed)
	}
}

func TestNavigateSettleStillWaitsForDocumentComplete(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	b, base := newTestBrowser(t, WithNavigateSettle(false))
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Navigate(ctx, base+"/form"); err != nil {
		t.Fatal(err)
	}
	ready, err := p.Eval(ctx, "document.readyState")
	if err != nil || ready.String() != "complete" {
		t.Fatalf("readyState after Navigate = %q err=%v", ready.String(), err)
	}
}
