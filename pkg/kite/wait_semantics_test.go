package kite

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestWaitHiddenNeverExisted(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := p.WaitForState(ctx, "#x", StateHidden, 300*time.Millisecond); err != nil {
		t.Fatalf("hidden never existed = %v", err)
	}
	if time.Since(start) > 150*time.Millisecond {
		t.Fatalf("hidden waited %s, want immediate", time.Since(start))
	}
	if err := p.WaitForState(ctx, "#x", StateDetached, 300*time.Millisecond); err != nil {
		t.Fatalf("detached never existed = %v", err)
	}
	if err := p.WaitForState(ctx, "#x", StateVisible, 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), `wait visible "#x" timeout`) {
		t.Fatalf("visible never existed err = %v", err)
	}
	if err := p.WaitForState(ctx, "#x", StateAttached, 300*time.Millisecond); err == nil {
		t.Fatal("attached never existed should fail")
	}
}

func TestWaitVisibleDefinition(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/waits")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#ok", StateVisible, time.Second); err != nil {
		t.Fatalf("#ok visible = %v", err)
	}
	for _, sel := range []string{"#zero", "#ah", "#inert", "#none"} {
		if err := p.WaitForState(ctx, sel, StateVisible, 200*time.Millisecond); err == nil {
			t.Errorf("%s should not be visible", sel)
		}
	}
	if _, err := p.Eval(ctx, "() => { const el = document.getElementById('zero'); el.style.width='10px'; el.style.height='10px'; return true; }"); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#zero", StateVisible, time.Second); err != nil {
		t.Fatalf("#zero visible after resize = %v", err)
	}
}

func TestWaitEnabledEditableChecked(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/waits2")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#b", StateEnabled, 150*time.Millisecond); err == nil {
		t.Fatal("#b should be disabled initially")
	}
	if _, err := p.Eval(ctx, "setTimeout(() => { document.getElementById('b').disabled = false; }, 250)"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := p.WaitForState(ctx, "#b", StateEnabled, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 200*time.Millisecond {
		t.Fatalf("enabled returned too early: %s", time.Since(start))
	}

	if err := p.WaitForState(ctx, "#i", StateEditable, 150*time.Millisecond); err == nil {
		t.Fatal("#i should be readonly initially")
	}
	if _, err := p.Eval(ctx, "setTimeout(() => { document.getElementById('i').readOnly = false; }, 250)"); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#i", StateEditable, 2*time.Second); err != nil {
		t.Fatal(err)
	}

	if err := p.WaitForState(ctx, "#c", StateChecked, 150*time.Millisecond); err == nil {
		t.Fatal("#c should be unchecked initially")
	}
	if _, err := p.Eval(ctx, "setTimeout(() => { document.getElementById('c').checked = true; }, 250)"); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#c", StateChecked, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#c", StateUnchecked, 150*time.Millisecond); err == nil {
		t.Fatal("#c should be checked now")
	}
	if _, err := p.Eval(ctx, "document.getElementById('c').checked = false"); err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#c", StateUnchecked, time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestWaitStable(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/stable")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := p.WaitForState(ctx, "#stable", StateStable, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 400*time.Millisecond {
		t.Fatalf("stable returned while moving after %s", elapsed)
	}
	start = time.Now()
	if err := p.WaitForState(ctx, "#static", StateStable, time.Second); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Fatalf("static stable took %s", elapsed)
	}
}

func TestWaitForAndSemantics(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		const d = document.createElement('div');
		d.id = 'late';
		d.textContent = 'late';
		document.body.appendChild(d);
		setTimeout(() => {
			const s = document.createElement('span');
			s.id = 'done';
			s.textContent = 'Done';
			document.body.appendChild(s);
		}, 300);
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := p.WaitFor(ctx, "#late", "Done", 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
		t.Fatalf("WaitFor returned before text appeared: %s", elapsed)
	}
	if err := p.WaitFor(ctx, "#late", "Never", 300*time.Millisecond); err == nil {
		t.Fatal("WaitFor with missing text should time out")
	}
	if err := p.WaitFor(ctx, "", "Done", time.Second); err != nil {
		t.Fatalf("WaitFor text only = %v", err)
	}
}

func TestWaitDetachedNeverExistedAndRemoved(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		const d = document.createElement('div');
		d.id = 'gone';
		document.body.appendChild(d);
		setTimeout(() => d.remove(), 200);
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := p.WaitForState(ctx, "#gone", StateDetached, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 150*time.Millisecond {
		t.Fatalf("detached returned before element was removed: %s", elapsed)
	}
	if err := p.Navigate(ctx, base+"/form"); err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	if err := p.WaitForState(ctx, "#never", StateDetached, 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 150*time.Millisecond {
		t.Fatalf("detached never existed waited %s", elapsed)
	}
}

func TestWaitDeepShadowAndFrame(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/deep")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WaitForState(ctx, "#deep", StateVisible, 2*time.Second); err != nil {
		t.Fatalf("deep shadow wait = %v", err)
	}
	if err := p.Navigate(ctx, base+"/frames"); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(ctx, WaitOptions{Selector: "#i1", Frame: "f1", State: StateVisible, Timeout: 2 * time.Second}); err != nil {
		t.Fatalf("frame wait = %v", err)
	}
}

func TestWaitURLAndTextHiddenCore(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/url-text")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(ctx, WaitOptions{URL: "/next", Timeout: 300 * time.Millisecond}); err == nil {
		t.Fatal("URL wait should time out before pushState")
	}
	if _, err := p.Eval(ctx, "setTimeout(() => history.pushState({}, '', '/next'), 100)"); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(ctx, WaitOptions{URL: "/next", Timeout: 2 * time.Second}); err != nil {
		t.Fatalf("URL wait = %v", err)
	}
	if err := p.Wait(ctx, WaitOptions{Text: "Loading", TextHidden: true, Timeout: 300 * time.Millisecond}); err == nil {
		t.Fatal("text_hidden should time out while Loading exists")
	}
	if _, err := p.Eval(ctx, "setTimeout(() => document.getElementById('loading').remove(), 100)"); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(ctx, WaitOptions{Text: "Loading", TextHidden: true, Timeout: 2 * time.Second}); err != nil {
		t.Fatalf("text_hidden wait = %v", err)
	}
	if err := p.Wait(ctx, WaitOptions{Text: "NotThere", TextHidden: true, Timeout: 300 * time.Millisecond}); err != nil {
		t.Fatalf("text_hidden never existed = %v", err)
	}
}
