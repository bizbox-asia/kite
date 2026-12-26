package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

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
