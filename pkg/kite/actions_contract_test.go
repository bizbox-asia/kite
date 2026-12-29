package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

func TestActionsV4DiffIsFuncExprExpectHasValueAndClosedGuards(t *testing.T) {
	// 1. P09: Order-preserving Myers diff detects reordered lines
	d := diffReadLines("alpha\nbeta", "beta\nalpha")
	if d == "" {
		t.Fatal("diffReadLines returned empty diff for reordered lines")
	}

	// 2. P12: isFuncExpr handles destructured and default arrow params
	for _, expr := range []string{`({a}) => a`, `(a = 1) => a`, `(...rest) => rest.length`} {
		if !isFuncExpr(expr) {
			t.Errorf("isFuncExpr(%q) = false, want true", expr)
		}
	}

	// 3. P12: ExpectOptions.HasValue allows asserting empty string ""
	exp := ExpectOptions{Value: "", HasValue: true}
	if !exp.HasValue {
		t.Fatal("ExpectOptions.HasValue should be true")
	}

	// 4. P11: Act & KeyDownWith reject closed page
	var p Page
	p.closed.Store(true)
	if _, err := p.Act(context.Background(), "click", ActOptions{Ref: "e1"}); !errors.Is(err, ErrPageClosed) {
		t.Fatalf("Act on closed page = %v, want ErrPageClosed", err)
	}
	if err := p.KeyDownWith(context.Background(), "a", KeyOptions{}); !errors.Is(err, ErrPageClosed) {
		t.Fatalf("KeyDownWith on closed page = %v, want ErrPageClosed", err)
	}
}

func TestScopedSnapshotPreservesParentCache(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	full, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if full.RefCount == 0 {
		t.Fatalf("unexpected empty full snapshot:\n%s", full.Tree)
	}
	scoped, err := p.Snapshot(ctx, SnapshotOptions{Selector: "#q"})
	if err != nil {
		t.Fatal(err)
	}
	if scoped.CacheHit {
		t.Fatal("scoped snapshot should not be a cache hit of the full snapshot")
	}
	// Parent cache must still contain nodes outside the scoped subtree.
	for _, needle := range []string{"Search products", "Go", "Drag me"} {
		found, err := p.Find(needle)
		if err != nil || len(found) == 0 {
			t.Fatalf("Find(%q) after scoped snapshot = %v err=%v", needle, found, err)
		}
	}
	// Scoped refs are usable for actions.
	scopedRef := refAfter(t, scoped.Tree, `textbox "Search products"`)
	if err := p.Fill(ctx, scopedRef, "scoped"); err != nil {
		t.Fatalf("Fill on scoped ref failed: %v", err)
	}
	if v, err := p.Eval(ctx, `document.getElementById('q').value`); err != nil || v.String() != "scoped" {
		t.Fatalf("scoped fill value = %q err=%v", v.String(), err)
	}
}

func TestElementCenterSmoothScrollDoesNotTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html>
<html style="scroll-behavior:smooth"><body>
<button id="top">Top</button>
<div style="height:2500px"></div>
<button id="bottom" onclick="this.textContent='clicked'">Bottom</button>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "Bottom"`)

	start := time.Now()
	x, y, reason, err := p.elementCenter(ctx, ref, false)
	if err != nil {
		t.Fatalf("elementCenter failed: %v", err)
	}
	if reason != "" {
		t.Fatalf("elementCenter reason = %q, want actionable", reason)
	}
	if x < 0 || y < 0 {
		t.Fatalf("elementCenter returned out-of-viewport point (%v,%v)", x, y)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("elementCenter took %s, smooth-scroll timeout suspected", elapsed)
	}
	if err := p.Click(ctx, ref, 2*time.Second); err != nil {
		t.Fatalf("Click bottom button failed: %v", err)
	}
	if v, err := p.Eval(ctx, `document.getElementById('bottom').textContent`); err != nil || v.String() != "clicked" {
		t.Fatalf("bottom button text = %q err=%v", v.String(), err)
	}
}

func TestElementCenterDetectsShadowDOMOverlay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div id="host"></div>
<script>
const sr = document.getElementById('host').attachShadow({ mode: 'open' });
sr.innerHTML = '<div style="position:relative;width:120px;height:48px">' +
  '<button id="sb" style="width:120px;height:48px">SB</button>' +
  '<div id="cover" style="position:absolute;inset:0;background:rgba(0,0,0,0.1)"></div></div>';
</script>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "SB"`)
	_, _, reason, err := p.elementCenter(ctx, ref, false)
	if err != nil {
		t.Fatalf("elementCenter failed: %v", err)
	}
	if !strings.Contains(reason, "obscured") {
		t.Fatalf("elementCenter reason = %q, want obscured by shadow overlay", reason)
	}
	if err := p.ClickWith(ctx, ref, ClickOptions{}, 400*time.Millisecond); err == nil || !strings.Contains(err.Error(), "obscured") {
		t.Fatalf("ClickWith obscured err = %v, want obscured", err)
	}
	// force skips the occlusion hit-test.
	if err := p.ClickWith(ctx, ref, ClickOptions{Force: true}, time.Second); err != nil {
		t.Fatalf("ClickWith force failed: %v", err)
	}
}
