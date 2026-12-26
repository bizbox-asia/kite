package kite

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDistinctActionabilitySentinels(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '' +
			'<button id="dis" disabled>Dis</button>' +
			'<div inert><button id="in">Inert</button></div>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}

	disRef := refAfter(t, snap.Tree, `button "Dis"`)
	err = p.Click(ctx, disRef, 200*time.Millisecond)
	if !errors.Is(err, ErrElementDisabled) || errors.Is(err, ErrUnknownRef) {
		t.Fatalf("disabled click err = %v, want ErrElementDisabled (not ErrUnknownRef)", err)
	}
	if ke := ClassifyError(err); ke.Code != ErrCodeElementNotActionable {
		t.Fatalf("ClassifyError(disabled) = %+v, want element_not_actionable", ke)
	}

	inRef := refAfter(t, snap.Tree, `button "Inert"`)
	err = p.Click(ctx, inRef, 200*time.Millisecond)
	if !errors.Is(err, ErrElementInert) || errors.Is(err, ErrUnknownRef) {
		t.Fatalf("inert click err = %v, want ErrElementInert (not ErrUnknownRef)", err)
	}
}

func TestSelectOptionParityMultiClearCaseAndDisabled(t *testing.T) {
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
			'<option value="g">Green</option>' +
			'<option value="b" disabled>Blue</option>' +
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

	// Multi-select clears prior "r" and matches "green" case-insensitively.
	got, err := p.SelectWith(ctx, ref, SelectOptions{Values: []string{"green"}, CaseInsensitive: true})
	if err != nil {
		t.Fatalf("SelectWith failed: %v", err)
	}
	if len(got) != 1 || got[0] != "g" {
		t.Fatalf("SelectWith = %v, want [g]", got)
	}

	// Selecting disabled option must fail.
	if _, err := p.SelectWith(ctx, ref, SelectOptions{Values: []string{"b"}}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("disabled option err = %v, want disabled error", err)
	}
}
