package kite

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestActClickExpectSnapshot(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/act")
	if err != nil {
		t.Fatal(err)
	}
	snap1, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap1.Tree, `button "Go"`)
	start := time.Now()
	res, err := p.Act(ctx, "click", ActOptions{
		Ref: ref, Expect: &ExpectOptions{Selector: ".toast"}, Snapshot: true, Timeout: 3 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 140*time.Millisecond {
		t.Fatalf("act returned too early: %s", elapsed)
	}
	if !res.ExpectOK || res.Result != "Clicked "+ref {
		t.Fatalf("result = %+v", res)
	}
	if !strings.Contains(res.Snapshot, `button "Saved"`) {
		t.Fatalf("snapshot = %q", res.Snapshot)
	}
	if !strings.Contains(res.Diff, "Saved") {
		t.Fatalf("diff = %q", res.Diff)
	}
	v, err := p.Eval(ctx, "document.querySelectorAll('.toast').length")
	if err != nil || v.String() != "1" {
		t.Fatalf("toast count = %q err=%v", v.String(), err)
	}
}

func TestActExpectFailureReportsDiff(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/act")
	if err != nil {
		t.Fatal(err)
	}
	snap1, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap1.Tree, `button "Go"`)
	start := time.Now()
	res, err := p.Act(ctx, "click", ActOptions{
		Ref: ref, Expect: &ExpectOptions{Selector: ".never"}, Snapshot: true, Timeout: 400 * time.Millisecond,
	})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected expect failure")
	}
	if !strings.Contains(err.Error(), ".never") || !strings.Contains(err.Error(), "expect") {
		t.Fatalf("error = %v", err)
	}
	if elapsed < 350*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("elapsed = %s", elapsed)
	}
	if res.Diff == "" && (!strings.Contains(err.Error(), "diff") || !strings.Contains(err.Error(), "Saved")) {
		t.Fatalf("no diff evidence: res=%+v err=%v", res, err)
	}
	v, _ := p.Eval(ctx, "document.querySelectorAll('.toast').length")
	if v.String() != "1" {
		t.Fatalf("action did not run, toast=%q", v.String())
	}
}

func TestActFill(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/act")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `textbox "Name"`)
	res, err := p.Act(ctx, "fill", ActOptions{Ref: ref, Value: "hello", Snapshot: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Result != "Filled "+ref || !strings.Contains(res.Snapshot, `value="hello"`) {
		t.Fatalf("result = %+v", res)
	}
	v, err := p.Eval(ctx, "document.getElementById('name').value")
	if err != nil || v.String() != "hello" {
		t.Fatalf("DOM value = %q err=%v", v.String(), err)
	}
	if c, _ := p.Eval(ctx, "window.__targetClicks || 0"); c.String() != "0" {
		t.Fatalf("unexpected target clicks = %q", c.String())
	}
}

func TestActSelectAndPress(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/act")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		const sel = document.createElement('select');
		sel.id = 'sel';
		sel.innerHTML = '<option value=a>A</option><option value=b>B</option>';
		document.body.appendChild(sel);
		window.__enterCount = 0;
		document.getElementById('name').addEventListener('keydown', e => { if (e.key === 'Enter') window.__enterCount++; });
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	selRef := refAfter(t, snap.Tree, `combobox`)
	res, err := p.Act(ctx, "select", ActOptions{Ref: selRef, Value: "b", Snapshot: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Result, `["b"]`) {
		t.Fatalf("select result = %q", res.Result)
	}
	if v, _ := p.Eval(ctx, "document.getElementById('sel').value"); v.String() != "b" {
		t.Fatalf("select DOM value = %q", v.String())
	}
	inputRef := refAfter(t, snap.Tree, `textbox "Name"`)
	if _, err := p.Eval(ctx, "document.getElementById('name').focus()"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Act(ctx, "press", ActOptions{Ref: inputRef, Value: "Enter", Snapshot: false}); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Eval(ctx, "window.__enterCount"); v.String() != "1" {
		t.Fatalf("enter count = %q, want 1", v.String())
	}
}

func TestActNavigationSettle(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.insertAdjacentHTML('beforeend', '<a id="link" href="/second">Second</a>');
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `link "Second"`)
	res, err := p.Act(ctx, "click", ActOptions{
		Ref: ref, Expect: &ExpectOptions{Text: "Second Page"}, Snapshot: true, Timeout: 3 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Snapshot, "Second Page") {
		t.Fatalf("snapshot = %q", res.Snapshot)
	}
	if v, _ := p.Eval(ctx, "location.pathname"); v.String() != "/second" {
		t.Fatalf("pathname = %q, want /second", v.String())
	}
}

func TestActCollectsNewErrors(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/act-errors")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "Err"`)
	res, err := p.Act(ctx, "click", ActOptions{Ref: ref, Snapshot: true, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	foundConsole := false
	for _, c := range res.ConsoleErrors {
		if strings.Contains(c.Text, "act-boom") {
			foundConsole = true
		}
	}
	if !foundConsole {
		t.Fatalf("console errors = %+v", res.ConsoleErrors)
	}
	foundNet := false
	for _, n := range res.NetworkErrors {
		if strings.Contains(n.URL, "/missing-404.png") && (n.Status == 404 || n.Failed != "") {
			foundNet = true
		}
	}
	if !foundNet {
		t.Fatalf("network errors = %+v", res.NetworkErrors)
	}
}

func TestActValidation(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/act")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Act(ctx, "nope", ActOptions{}); err == nil {
		t.Fatal("unknown action should fail")
	}
	if _, err := p.Act(ctx, "click", ActOptions{}); err == nil {
		t.Fatal("click without ref should fail")
	}
	if _, err := p.Act(ctx, "fill", ActOptions{Ref: "e9999"}); err == nil {
		t.Fatal("fill with unknown ref should fail")
	}
}

func TestActCheckUncheckToggleAndSnapshotCheckedFalse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><label><input id="cb" type="checkbox" aria-label="Agree"> Agree</label>`)
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snap.Tree, "checked=false") {
		t.Fatalf("expected explicit checked=false in snapshot tree: %s", snap.Tree)
	}
	ref := refAfter(t, snap.Tree, `checkbox "Agree"`)

	// check (and idempotent second check)
	if _, err := p.Act(ctx, "check", ActOptions{Ref: ref}); err != nil {
		t.Fatalf("act check failed: %v", err)
	}
	if _, err := p.Act(ctx, "check", ActOptions{Ref: ref}); err != nil {
		t.Fatalf("second act check failed: %v", err)
	}
	if v, _ := p.Eval(ctx, "document.getElementById('cb').checked"); v.String() != "true" {
		t.Fatalf("expected checked=true, got %q", v.String())
	}

	// uncheck
	if _, err := p.Act(ctx, "uncheck", ActOptions{Ref: ref}); err != nil {
		t.Fatalf("act uncheck failed: %v", err)
	}
	if v, _ := p.Eval(ctx, "document.getElementById('cb').checked"); v.String() != "false" {
		t.Fatalf("expected checked=false, got %q", v.String())
	}

	// toggle
	if _, err := p.Act(ctx, "toggle", ActOptions{Ref: ref}); err != nil {
		t.Fatalf("act toggle failed: %v", err)
	}
	if v, _ := p.Eval(ctx, "document.getElementById('cb').checked"); v.String() != "true" {
		t.Fatalf("expected checked=true after toggle, got %q", v.String())
	}
}

func TestExpectCountZeroAndAutoRetry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><div id="gone">hi</div><script>setTimeout(() => { document.getElementById('gone').remove(); }, 120);</script>`)
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Expect(ctx, ExpectOptions{Selector: "#gone", Count: 0, HasCount: true, Timeout: 2 * time.Second}); err != nil {
		t.Fatalf("Expect count=0 with auto-retry failed: %v", err)
	}
}

func TestPointerWheelAndContainerScroll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html>
			<div id="box" style="width:120px;height:120px;overflow:auto">
				<div style="height:600px">tall</div>
			</div>
			<button id="b">B</button>`)
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Wheel(ctx, 50, 50, 0, 120); err != nil {
		t.Fatalf("Wheel failed: %v", err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "B"`)
	if err := p.ClickWith(ctx, ref, ClickOptions{OffsetX: 2, OffsetY: 2}, 2*time.Second); err != nil {
		t.Fatalf("ClickWith offset failed: %v", err)
	}
}
