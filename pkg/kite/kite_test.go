package kite

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

func TestNavigateEvalAXTree(t *testing.T) {
	b, url := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	title, err := p.Eval(ctx, "document.title")
	if err != nil {
		t.Fatal(err)
	}
	if title.String() != "kite-bench" {
		t.Fatalf("title = %q", title.String())
	}

	count, err := p.Eval(ctx, "() => document.querySelectorAll('li').length")
	if err != nil {
		t.Fatal(err)
	}
	n, err := count.Int()
	if err != nil {
		t.Fatal(err)
	}
	if n != 500 {
		t.Fatalf("li count = %d", n)
	}

	nodes, err := p.AXTree(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) == 0 {
		t.Fatal("empty AX tree")
	}
}

func TestEvalFunctionWithArgs(t *testing.T) {
	b, url := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "k => k + 1", 41)
	if err != nil {
		t.Fatal(err)
	}
	n, err := v.Int()
	if err != nil || n != 42 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestSnapshotRefsAndActions(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	searchRef := refAfter(t, snap.Tree, `textbox "Search products"`)
	buttonRef := refAfter(t, snap.Tree, `button "Go"`)

	if err := p.Fill(ctx, searchRef, "hello"); err != nil {
		t.Fatal(err)
	}
	if got, err := p.GetAttribute(ctx, searchRef, "value"); err != nil || got != "hello" {
		t.Fatalf("value = %q err=%v", got, err)
	}
	if out, err := p.Eval(ctx, "document.getElementById('out').textContent"); err != nil || out.String() != "typing:hello" {
		t.Fatalf("out = %q err=%v (input event not fired)", out.String(), err)
	}

	// Type appends at the caret; the cache value must follow.
	if err := p.Type(ctx, searchRef, "!"); err != nil {
		t.Fatal(err)
	}
	if got, err := p.GetAttribute(ctx, searchRef, "value"); err != nil || got != "hello!" {
		t.Fatalf("value after type = %q err=%v", got, err)
	}

	if err := p.Click(ctx, buttonRef); err != nil {
		t.Fatal(err)
	}
	if out, err := p.Eval(ctx, "document.getElementById('out').textContent"); err != nil || out.String() != "clicked:hello!" {
		t.Fatalf("out = %q err=%v (click not dispatched)", out.String(), err)
	}
	// Click invalidated the cache: GetAttribute falls back to a live read.
	if got, err := p.GetAttribute(ctx, searchRef, "value"); err != nil || got != "hello!" {
		t.Fatalf("live value = %q err=%v", got, err)
	}

	snap2, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Find answers from the cached snapshot, without the browser.
	found, err := p.Find("Search products")
	if err != nil || len(found) == 0 {
		t.Fatalf("find = %+v err=%v", found, err)
	}
	selectRef := refAfter(t, snap2.Tree, `combobox`)
	selected, err := p.Select(ctx, selectRef, "b")
	if err != nil || len(selected) != 1 || selected[0] != "b" {
		t.Fatalf("selected = %v err=%v", selected, err)
	}
	if v, err := p.Eval(ctx, "document.getElementById('sel').value"); err != nil || v.String() != "b" {
		t.Fatalf("select value = %q err=%v", v.String(), err)
	}
	dragRef := refAfter(t, snap2.Tree, `button "Drag me"`)
	if err := p.Drag(ctx, dragRef, searchRef); err != nil {
		t.Fatal(err)
	}
	if out, err := p.Eval(ctx, "document.getElementById('out').textContent"); err != nil || out.String() != "up" {
		t.Fatalf("out after drag = %q err=%v", out.String(), err)
	}

	if err := p.Click(ctx, "e9999", 100*time.Millisecond); !errors.Is(err, ErrUnknownRef) {
		t.Fatalf("unknown ref err = %v", err)
	}

	// Navigation replaces the document: old refs must be rejected.
	if err := p.Navigate(ctx, base+"/form"); err != nil {
		t.Fatal(err)
	}
	if err := p.Click(ctx, buttonRef, 100*time.Millisecond); !errors.Is(err, ErrUnknownRef) {
		t.Fatalf("stale ref err = %v", err)
	}
}

func TestMultiWindow(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p1, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := b.NewPage(ctx, base, true)
	if err != nil {
		t.Fatal(err)
	}
	w1, err := p1.WindowID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w2, err := p2.WindowID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if w1 == w2 {
		t.Fatalf("new window expected, both tabs in window %d", w1)
	}
	p3, err := b.NewPage(ctx, base, false)
	if err != nil {
		t.Fatal(err)
	}
	w3, err := p3.WindowID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if w3 != w1 && w3 != w2 {
		t.Fatalf("tab without new_window created a third window %d (existing %d, %d)", w3, w1, w2)
	}
}

func TestPipeTransport(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithPipe(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "1 + 1")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.Int(); err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestEvalBatch(t *testing.T) {
	b, url := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.EvalBatch(ctx,
		EvalTask{Script: "1 + 1"},
		EvalTask{Script: "k => k * 2", Args: []any{21}},
		EvalTask{Script: "(() => { throw new Error('boom') })()"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 {
		t.Fatalf("len = %d", len(res))
	}
	if n, err := res[0].Result().Int(); !res[0].OK || err != nil || n != 2 {
		t.Fatalf("task 0 = %+v", res[0])
	}
	if n, err := res[1].Result().Int(); !res[1].OK || err != nil || n != 42 {
		t.Fatalf("task 1 = %+v", res[1])
	}
	if res[2].OK || !strings.Contains(res[2].Error, "boom") {
		t.Fatalf("task 2 = %+v", res[2])
	}
}

func TestShadowDOMSnapshot(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/shadow")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `textbox "Shadow field"`)
	if err := p.Fill(ctx, ref, "in-shadow"); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "document.getElementById('host').shadowRoot.getElementById('sh').value")
	if err != nil || v.String() != "in-shadow" {
		t.Fatalf("shadow value = %q err=%v", v.String(), err)
	}
}

func TestSnapshotOptions(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	full, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(full.Tree, "heading") {
		t.Fatalf("full snapshot missing heading:\n%s", full.Tree)
	}
	inter, err := p.Snapshot(ctx, SnapshotOptions{Mode: "interactive"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(inter.Tree, "heading") {
		t.Fatalf("interactive snapshot still has heading:\n%s", inter.Tree)
	}
	if !strings.Contains(inter.Tree, "textbox") {
		t.Fatalf("interactive snapshot missing textbox:\n%s", inter.Tree)
	}

	// Nested landmark → navigation → link: the link sits at depth 2.
	if _, err := p.Eval(ctx, `() => {
		const m = document.createElement('main');
		const nav = document.createElement('nav');
		const a = document.createElement('a');
		a.href = '#';
		a.textContent = 'deep link';
		nav.appendChild(a);
		m.appendChild(nav);
		document.body.appendChild(m);
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	shallow, err := p.Snapshot(ctx, SnapshotOptions{Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(shallow.Tree, "navigation") || strings.Contains(shallow.Tree, `link "deep link"`) {
		t.Fatalf("depth=1 snapshot:\n%s", shallow.Tree)
	}
	deep, err := p.Snapshot(ctx, SnapshotOptions{Depth: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(deep.Tree, `link "deep link"`) {
		t.Fatalf("depth=3 snapshot missing deep link:\n%s", deep.Tree)
	}

	// Element-scoped snapshots.
	scoped, err := p.Snapshot(ctx, SnapshotOptions{Selector: "#q"})
	if err != nil || !strings.Contains(scoped.Tree, "textbox") || strings.Contains(scoped.Tree, "heading") {
		t.Fatalf("selector snapshot = %q err=%v", scoped.Tree, err)
	}
	if _, err := p.Snapshot(ctx, SnapshotOptions{Selector: "#nope"}); err == nil {
		t.Fatal("missing selector should fail")
	}
	if _, err := p.Snapshot(ctx, SnapshotOptions{Ref: "e1", Selector: "#q"}); err == nil {
		t.Fatal("ref+selector should fail")
	}
	cur, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	refScoped, err := p.Snapshot(ctx, SnapshotOptions{Ref: cur.Nodes[0].Ref})
	if err != nil || !strings.Contains(refScoped.Tree, cur.Nodes[0].Role) {
		t.Fatalf("ref snapshot = %q err=%v", refScoped.Tree, err)
	}
}

func pngSize(t *testing.T, b []byte) (int, int) {
	t.Helper()
	if len(b) < 24 || string(b[1:4]) != "PNG" {
		t.Fatalf("not a PNG (%d bytes)", len(b))
	}
	w := int(b[16])<<24 | int(b[17])<<16 | int(b[18])<<8 | int(b[19])
	h := int(b[20])<<24 | int(b[21])<<16 | int(b[22])<<8 | int(b[23])
	return w, h
}

func TestQueryHelpers(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `textbox "Search products"`)

	styles, err := p.ComputedStyle(ctx, ref, "display", "visibility")
	if err != nil {
		t.Fatal(err)
	}
	if styles["display"] == "" || styles["visibility"] != "visible" {
		t.Fatalf("styles = %+v", styles)
	}
	if _, err := p.ComputedStyle(ctx, "e9999"); !errors.Is(err, ErrUnknownRef) {
		t.Fatalf("unknown ref style err = %v", err)
	}

	if err := p.Expect(ctx, ExpectOptions{Selector: "h1", Count: 1, Text: "Form"}); err != nil {
		t.Fatal(err)
	}
	if err := p.Expect(ctx, ExpectOptions{Selector: "#nope"}); err == nil {
		t.Fatal("missing selector should fail")
	}
	if err := p.Fill(ctx, ref, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := p.Expect(ctx, ExpectOptions{Ref: ref, Value: "hello"}); err != nil {
		t.Fatal(err)
	}
	if err := p.Expect(ctx, ExpectOptions{Ref: ref, Value: "wrong"}); err == nil {
		t.Fatal("wrong value should fail")
	}
}

func TestNoRuntimeLeakByDefault(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	p, err := b.Page(ctx, "data:text/html,<title>probe</title>")
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, stealthProbe)
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		C1 struct {
			File string `json:"file"`
			Msg  string `json:"msg"`
		} `json:"c1"`
		C2 bool `json:"c2"`
	}
	if err := json.Unmarshal([]byte(v.String()), &probe); err != nil {
		t.Fatal(err)
	}
	if probe.C2 {
		t.Fatal("Runtime.enable leak: console.debug serialization ran Error.prepareStackTrace")
	}
	t.Logf("c1=%+v c2=%v (no Runtime leak expected)", probe.C1, probe.C2)
}
