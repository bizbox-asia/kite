package kite

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func snapshotAt(t *testing.T, p *Page) Snapshot {
	t.Helper()
	snap, err := p.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestClickReportsObscured(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/occlusion")
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snapshotAt(t, p).Tree, `button "Target"`)
	err = p.Click(ctx, ref, 300*time.Millisecond)
	if err == nil {
		t.Fatal("click through overlay should fail")
	}
	if !errors.Is(err, ErrElementObscured) {
		t.Fatalf("error does not wrap ErrElementObscured: %v", err)
	}
	if !strings.Contains(err.Error(), "obscured") || !strings.Contains(err.Error(), "overlay") {
		t.Fatalf("error = %v, want obscured/overlay", err)
	}
	v, _ := p.Eval(ctx, "JSON.stringify([window.__targetClicks, window.__overlayClicks])")
	if v.String() != "[0,0]" {
		t.Fatalf("click counters = %s, want [0,0]", v.String())
	}
}

func TestClickAfterOverlayRemoved(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/occlusion")
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snapshotAt(t, p).Tree, `button "Target"`)
	if _, err := p.Eval(ctx, "document.getElementById('overlay').remove()"); err != nil {
		t.Fatal(err)
	}
	if err := p.Click(ctx, ref); err != nil {
		t.Fatal(err)
	}
	v, _ := p.Eval(ctx, "JSON.stringify([window.__targetClicks, window.__overlayClicks])")
	if v.String() != "[1,0]" {
		t.Fatalf("click counters = %s, want [1,0]", v.String())
	}
}

func TestClickForceSkipsOcclusionCheck(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/occlusion")
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snapshotAt(t, p).Tree, `button "Target"`)
	if err := p.ClickWith(ctx, ref, ClickOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	v, _ := p.Eval(ctx, "JSON.stringify([window.__targetClicks, window.__overlayClicks])")
	if v.String() != "[0,1]" {
		t.Fatalf("click counters = %s, want [0,1]", v.String())
	}
}

func TestClickActionabilityReasons(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		html  string
		label string
		want  string
	}{
		{"pointer-events", `<button id=pe style="width:120px;height:40px;pointer-events:none">PE</button>`, `button "PE"`, "pointer-events"},
		{"inert", `<div inert><button id=in style="width:120px;height:40px">Inert</button></div>`, `button "Inert"`, "inert"},
		{"aria-hidden self", `<button id=ah aria-hidden="true" style="width:120px;height:40px">AH</button>`, `button "AH"`, "aria-hidden"},
		{"aria-hidden ancestor", `<div aria-hidden="true"><button id=ah2 style="width:120px;height:40px">AH2</button></div>`, `button "AH2"`, "aria-hidden"},
		{"outside-viewport", `<button id=off style="position:fixed;left:-9999px;top:-9999px;width:20px;height:20px">Off</button>`, `button "Off"`, "outside-viewport"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := p.Eval(ctx, "(html) => { document.body.innerHTML = html; return true; }", tc.html); err != nil {
				t.Fatal(err)
			}
			ref := refAfter(t, snapshotAt(t, p).Tree, tc.label)
			err := p.Click(ctx, ref, 300*time.Millisecond)
			if err == nil {
				t.Fatalf("click succeeded, want %q error", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestClickWaitsForOcclusionToClear(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/occlusion")
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snapshotAt(t, p).Tree, `button "Target"`)
	if _, err := p.Eval(ctx, "setTimeout(() => document.getElementById('overlay').remove(), 400)"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := p.Click(ctx, ref, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 350*time.Millisecond {
		t.Fatalf("click succeeded before overlay removal: %s", elapsed)
	}
	v, _ := p.Eval(ctx, "window.__targetClicks")
	if n, _ := v.Int(); n != 1 {
		t.Fatalf("targetClicks = %d, want 1", n)
	}
}

func TestHoverReportsObscured(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/occlusion")
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snapshotAt(t, p).Tree, `button "Target"`)
	if err := p.Hover(ctx, ref, 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), "obscured") {
		t.Fatalf("hover error = %v, want obscured", err)
	}
	if _, err := p.Eval(ctx, "document.getElementById('overlay').remove()"); err != nil {
		t.Fatal(err)
	}
	if err := p.Hover(ctx, ref); err != nil {
		t.Fatalf("hover after overlay removal = %v", err)
	}
}

func TestIframeOcclusion(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/iframe-occlusion")
	if err != nil {
		t.Fatal(err)
	}
	var ref string
	for i := 0; i < 60; i++ {
		snap, err := p.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(snap.Tree, "\n") {
			if strings.Contains(line, `button "IB"`) {
				ref = refAfter(t, snap.Tree, `button "IB"`)
				break
			}
		}
		if ref != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if ref == "" {
		t.Fatal("iframe button never appeared")
	}
	readClicks := func() int64 {
		v, err := p.Eval(ctx, "document.getElementById('f').contentWindow.__ibClicks || 0")
		if err != nil {
			t.Fatal(err)
		}
		n, _ := v.Int()
		return n
	}
	if err := p.Click(ctx, ref, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := readClicks(); got != 1 {
		t.Fatalf("iframe clicks = %d, want 1", got)
	}
	if _, err := p.Eval(ctx, "document.getElementById('overlay').style.display = 'block'"); err != nil {
		t.Fatal(err)
	}
	if err := p.Click(ctx, ref, 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), "obscured") {
		t.Fatalf("obscured iframe click err = %v", err)
	}
	if got := readClicks(); got != 1 {
		t.Fatalf("iframe clicks after obscured click = %d, want 1", got)
	}
	if _, err := p.Eval(ctx, "document.getElementById('overlay').style.display = 'none'"); err != nil {
		t.Fatal(err)
	}
	if err := p.Click(ctx, ref, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := readClicks(); got != 2 {
		t.Fatalf("iframe clicks after remove = %d, want 2", got)
	}
}

func TestShadowDomOcclusion(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/shadow-occlusion")
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snapshotAt(t, p).Tree, `button "Shadow"`)
	if err := p.Click(ctx, ref, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if v, err := p.Eval(ctx, "window.__sbClicks"); err != nil || v.String() != "1" {
		t.Fatalf("shadow clicks = %q err=%v", v.String(), err)
	}
	if _, err := p.Eval(ctx, "document.getElementById('overlay').style.display = 'block'"); err != nil {
		t.Fatal(err)
	}
	if err := p.Click(ctx, ref, 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), "obscured") {
		t.Fatalf("obscured shadow click err = %v", err)
	}
	if err := p.ClickWith(ctx, ref, ClickOptions{Force: true}); err != nil {
		t.Fatalf("force shadow click = %v", err)
	}
}

func TestFillRejectsReadonlyAriaDisabledInertAndClear(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '' +
			'<input id="ro" readonly value="locked" aria-label="RO">' +
			'<input id="ad" aria-disabled="true" aria-label="AD">' +
			'<div inert><input id="in" aria-label="IN"></div>' +
			'<input id="ok" value="initial" aria-label="OK">';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap := snapshotAt(t, p)
	for _, tc := range []struct {
		label string
		want  string
	}{
		{`textbox "RO"`, "readonly"},
		{`textbox "AD"`, "aria-disabled"},
		{`textbox "IN"`, "inert"},
	} {
		ref := refAfter(t, snap.Tree, tc.label)
		err := p.Fill(ctx, ref, "x", 250*time.Millisecond)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Fill(%s) err = %v, want %q", tc.label, err, tc.want)
		}
	}
	okRef := refAfter(t, snap.Tree, `textbox "OK"`)
	if err := p.Clear(ctx, okRef); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if v, _ := p.Eval(ctx, `document.getElementById('ok').value`); v.String() != "" {
		t.Fatalf("expected cleared value, got %q", v.String())
	}
}

func TestSelectorAndTextTargetingAndFocusBlur(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		window.__clicked = 0;
		document.body.innerHTML = '<input id="nm"><button id="go" onclick="window.__clicked++">Save Changes</button>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	inRef, err := p.ResolveTargetRef(ctx, "", "#nm", "")
	if err != nil {
		t.Fatalf("ResolveTargetRef(selector) err=%v", err)
	}
	if err := p.Fill(ctx, inRef, "alice"); err != nil {
		t.Fatalf("Fill by selector ref failed: %v", err)
	}
	if err := p.Focus(ctx, inRef); err != nil {
		t.Fatalf("Focus failed: %v", err)
	}
	if err := p.Blur(ctx, inRef); err != nil {
		t.Fatalf("Blur failed: %v", err)
	}
	btnRef, err := p.ResolveTargetRef(ctx, "", "", "Save Changes")
	if err != nil {
		t.Fatalf("ResolveTargetRef(text) err=%v", err)
	}
	if err := p.Click(ctx, btnRef); err != nil {
		t.Fatalf("Click by text ref failed: %v", err)
	}
	if v, _ := p.Eval(ctx, `window.__clicked`); v.String() != "1" {
		t.Fatalf("expected __clicked=1, got %q", v.String())
	}
}

func TestSemanticFillFormAndSubmit(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		window.__submitted = false;
		document.body.innerHTML = '<form onsubmit="event.preventDefault(); window.__submitted = true;">' +
			'<label for="em">Email</label><input id="em" name="email" type="email" required>' +
			'<button type="submit">Submit</button></form>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	res, err := p.FillForm(ctx, FillFormOptions{
		Fields: []FillField{{Label: "Email", Value: "user@example.com"}},
		Submit: true,
	})
	if err != nil {
		t.Fatalf("FillForm failed: %v", err)
	}
	if res.Filled != 1 || !res.Submitted {
		t.Fatalf("FillForm result = %+v", res)
	}
	if v, _ := p.Eval(ctx, `window.__submitted`); v.String() != "true" {
		t.Fatalf("expected form submitted, got %q", v.String())
	}
}
