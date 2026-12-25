package kite

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIframeSnapshot(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	// srcdoc content loads asynchronously.
	for i := 0; i < 40; i++ {
		v, err := p.Eval(ctx, "(() => { const f = document.querySelector('iframe'); return !!(f && f.contentDocument && f.contentDocument.getElementById('inner')); })()")
		if err == nil && v.String() == "true" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	innerRef := refAfter(t, snap.Tree, `textbox "Inner field"`)
	if err := p.Fill(ctx, innerRef, "inside"); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "document.querySelector('iframe').contentDocument.getElementById('inner').value")
	if err != nil || v.String() != "inside" {
		t.Fatalf("iframe value = %q err=%v", v.String(), err)
	}
}

func TestIframeClick(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/iframe")
	if err != nil {
		t.Fatal(err)
	}
	var snap Snapshot
	for i := 0; i < 40; i++ {
		snap, err = p.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(snap.Tree, `button "IB"`) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	ref := refAfter(t, snap.Tree, `button "IB"`)
	if err := p.Click(ctx, ref, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "document.querySelector('iframe').contentDocument.title")
	if err != nil || v.String() != "inner-clicked" {
		t.Fatalf("iframe title = %q err=%v (click missed the iframe target)", v.String(), err)
	}
}

func TestFrames(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// F-01: page without iframes lists only main.
	p0, err := b.Page(ctx, base+"/")
	if err != nil {
		t.Fatal(err)
	}
	frames, err := p0.Frames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || frames[0].Ref != "main" || frames[0].Parent != "" ||
		!frames[0].SameOrigin || frames[0].URL != base+"/" || frames[0].Title != "kite-bench" {
		t.Fatalf("no-iframe frames = %+v", frames)
	}

	// F-05: dynamic iframe add/remove is reflected immediately.
	if _, err := p0.Eval(ctx, `() => {
		const f = document.createElement('iframe');
		f.id = 'dyn';
		f.srcdoc = '<title>dyn</title><p>hi</p>';
		document.body.appendChild(f);
	}`); err != nil {
		t.Fatal(err)
	}
	frames = waitFrames(t, p0, 2)
	if frames[1].Ref != "f1" || frames[1].Title != "dyn" || frames[1].Parent != "main" || !frames[1].SameOrigin {
		t.Fatalf("dynamic frame = %+v", frames[1])
	}
	if _, err := p0.Eval(ctx, `() => document.getElementById('dyn').remove()`); err != nil {
		t.Fatal(err)
	}
	if frames, err = p0.Frames(ctx); err != nil || len(frames) != 1 {
		t.Fatalf("after remove frames = %+v err=%v", frames, err)
	}

	// F-02/F-03: main, f1, nested f2, sibling f3 in pre-order with info.
	p, err := b.Page(ctx, base+"/frames")
	if err != nil {
		t.Fatal(err)
	}
	frames = waitFrames(t, p, 4)
	want := []struct{ ref, parent, name, title, url string }{
		{"main", "", "", "kite-frames", base + "/frames"},
		{"f1", "main", "one", "inner1", base + "/frames/inner1"},
		{"f2", "f1", "deep", "inner2", base + "/frames/inner2"},
		{"f3", "main", "two", "inner3", base + "/frames/inner3"},
	}
	for i, w := range want {
		f := frames[i]
		if f.Ref != w.ref || f.Parent != w.parent || f.Name != w.name || f.Title != w.title || f.URL != w.url || !f.SameOrigin {
			t.Errorf("frame[%d] = %+v, want %+v", i, f, w)
		}
	}

	// F-06: snapshot scoped to f1 includes its nested frame but not the top page or siblings.
	snap, err := p.Snapshot(ctx, SnapshotOptions{Frame: "f1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, wantNode := range []string{`button "One B"`, `textbox "One In"`, `button "Deep B"`} {
		if !strings.Contains(snap.Tree, wantNode) {
			t.Errorf("frame snapshot missing %s:\n%s", wantNode, snap.Tree)
		}
	}
	for _, absent := range []string{"Top field", `button "Two B"`, "Frames Root"} {
		if strings.Contains(snap.Tree, absent) {
			t.Errorf("frame snapshot unexpectedly contains %q:\n%s", absent, snap.Tree)
		}
	}
	if snap.RefCount != len(snap.Nodes) || snap.RefCount == 0 {
		t.Errorf("frame snapshot refs=%d nodes=%d", snap.RefCount, len(snap.Nodes))
	}

	// F-07: fill and click refs returned by the frame-scoped snapshot.
	innerRef := refAfter(t, snap.Tree, `textbox "One In"`)
	if err := p.Fill(ctx, innerRef, "inside"); err != nil {
		t.Fatal(err)
	}
	if v, err := p.Eval(ctx, `document.querySelector('#f1').contentDocument.querySelector('#i1').value`); err != nil || v.String() != "inside" {
		t.Fatalf("iframe fill value = %q err=%v", v.String(), err)
	}
	deepRef := refAfter(t, snap.Tree, `button "Deep B"`)
	if err := p.Click(ctx, deepRef, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if v, err := p.Eval(ctx, `document.querySelector('#f1').contentDocument.querySelector('#f2').contentDocument.title`); err != nil || v.String() != "deep-clicked" {
		t.Fatalf("nested iframe title = %q err=%v", v.String(), err)
	}

	// F-08: frame "main" is the whole page.
	mainSnap, err := p.Snapshot(ctx, SnapshotOptions{Frame: "main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, wantNode := range []string{"Top field", `button "Two B"`} {
		if !strings.Contains(mainSnap.Tree, wantNode) {
			t.Errorf("main snapshot missing %s", wantNode)
		}
	}

	// F-09: unknown frame is an error, not a panic.
	if _, err := p.Snapshot(ctx, SnapshotOptions{Frame: "f9"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown frame err = %v", err)
	}

	// F-11: frame cannot be combined with ref or selector.
	if _, err := p.Snapshot(ctx, SnapshotOptions{Frame: "f1", Selector: "#q"}); err == nil {
		t.Fatal("frame+selector should error")
	}
	if _, err := p.Snapshot(ctx, SnapshotOptions{Frame: "f1", Ref: "e1"}); err == nil {
		t.Fatal("frame+ref should error")
	}

	// F-12: navigation drops the old frame refs.
	if err := p.Navigate(ctx, base+"/"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Snapshot(ctx, SnapshotOptions{Frame: "f1"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("stale frame err = %v", err)
	}
}

func TestFramesCrossOrigin(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html><head><title>external</title></head><body><h1>External</h1><iframe src="/child"></iframe></body></html>`)
	}))
	defer other.Close()

	p, err := b.Page(ctx, base+"/")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `(src) => {
		const f = document.createElement('iframe');
		f.id = 'ext';
		f.name = 'ext';
		f.src = src;
		document.body.appendChild(f);
	}`, other.URL); err != nil {
		t.Fatal(err)
	}

	var frames []FrameInfo
	for i := 0; i < 80; i++ {
		frames, err = p.Frames(ctx)
		if err == nil && len(frames) == 2 && !frames[1].SameOrigin {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(frames) != 2 {
		t.Fatalf("cross-origin frames = %+v (nested frame must not be listed)", frames)
	}
	f := frames[1]
	if f.Ref != "f1" || f.Parent != "main" || f.Name != "ext" || f.URL != other.URL || f.Title != "" || f.SameOrigin {
		t.Fatalf("cross-origin frame = %+v", f)
	}
	if _, err := p.Snapshot(ctx, SnapshotOptions{Frame: "f1"}); err == nil || !strings.Contains(err.Error(), "cross-origin") {
		t.Fatalf("cross-origin snapshot err = %v", err)
	}
}
