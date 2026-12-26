package kite

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPointerEventsAriaDisabledBuildExprAndFillFormControls(t *testing.T) {
	// 1. buildExpr with trailing // comment
	expr, err := buildExpr("x => x + 1 // trailing comment", []any{41})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(expr, "\n)(") {
		t.Fatalf("buildExpr should insert newline before )( when script has // comment, got %q", expr)
	}

	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}

	// 2. pointer-events:none -> ErrElementPointerEvents, aria-disabled -> ErrElementDisabled
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '' +
			'<button id="pe" style="pointer-events:none">PE</button>' +
			'<button id="ad" aria-disabled="true">AD</button>' +
			'<form><select name="color"><option value="red">Red</option><option value="blue">Blue</option></select>' +
			'<input type="checkbox" name="agree"></form>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	peRef := refAfter(t, snap.Tree, `button "PE"`)
	adRef := refAfter(t, snap.Tree, `button "AD"`)

	if err := p.Click(ctx, peRef, 200*time.Millisecond); !errors.Is(err, ErrElementPointerEvents) {
		t.Fatalf("pointer-events:none err = %v, want ErrElementPointerEvents", err)
	}
	if err := p.Click(ctx, adRef, 200*time.Millisecond); !errors.Is(err, ErrElementDisabled) {
		t.Fatalf("aria-disabled err = %v, want ErrElementDisabled", err)
	}

	// 3. checkRefGen enforced on Focus/Blur/ScrollIntoView/GetHTML after Reload
	if err := p.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.Focus(ctx, peRef); !errors.Is(err, ErrStaleRef) {
		t.Fatalf("Focus stale ref = %v, want ErrStaleRef", err)
	}
	if _, err := p.GetHTML(ctx, peRef); !errors.Is(err, ErrStaleRef) {
		t.Fatalf("GetHTML stale ref = %v, want ErrStaleRef", err)
	}

	// 4. FillForm handles <select> and <input type="checkbox">
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '' +
			'<form><select name="color"><option value="red">Red</option><option value="blue">Blue</option></select>' +
			'<input type="checkbox" name="agree"></form>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	ffRes, err := p.FillForm(ctx, FillFormOptions{
		Fields: []FillField{
			{Name: "color", Value: "blue"},
			{Name: "agree", Value: "true"},
		},
	})
	if err != nil {
		t.Fatalf("FillForm: %v", err)
	}
	if ffRes.Filled != 2 {
		t.Fatalf("FillForm Filled = %d, want 2", ffRes.Filled)
	}
}
