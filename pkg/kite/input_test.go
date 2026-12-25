package kite

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAdvancedClick(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		window.__events = [];
		const go = document.getElementById('go');
		go.addEventListener('click', e => window.__events.push('click:' + e.detail + ':' + e.shiftKey));
		go.addEventListener('dblclick', () => window.__events.push('dblclick'));
		go.addEventListener('contextmenu', e => { e.preventDefault(); window.__events.push('context'); });
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "Go"`)

	if err := p.ClickWith(ctx, ref, ClickOptions{ClickCount: 2, Modifiers: []string{"Shift"}}); err != nil {
		t.Fatal(err)
	}
	if err := p.ClickWith(ctx, ref, ClickOptions{Button: "right"}); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "JSON.stringify(window.__events)")
	if err != nil {
		t.Fatal(err)
	}
	got := v.String()
	for _, want := range []string{`"click:1:true"`, `"click:2:true"`, `"dblclick"`, `"context"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
}

func TestKeyAndMouse(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		window.__keys = [];
		document.addEventListener('keydown', e => window.__keys.push('down:' + e.key));
		document.addEventListener('keyup', e => window.__keys.push('up:' + e.key));
		window.__mouse = [];
		document.addEventListener('mousedown', e => window.__mouse.push('down:' + Math.round(e.clientX) + ',' + Math.round(e.clientY) + ':' + e.button));
		document.addEventListener('mouseup', e => window.__mouse.push('up:' + Math.round(e.clientX) + ',' + Math.round(e.clientY)));
		return true;
	}`); err != nil {
		t.Fatal(err)
	}

	if err := p.KeyDown(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := p.KeyUp(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := p.KeyDown(ctx, "Enter"); err != nil {
		t.Fatal(err)
	}
	if err := p.KeyUp(ctx, "Enter"); err != nil {
		t.Fatal(err)
	}
	if err := p.Mouse(ctx, MouseAction{Action: "click", X: 40, Y: 50, Button: "right"}); err != nil {
		t.Fatal(err)
	}

	v, err := p.Eval(ctx, "JSON.stringify({ keys: window.__keys, mouse: window.__mouse })")
	if err != nil {
		t.Fatal(err)
	}
	got := v.String()
	for _, want := range []string{`down:a`, `up:a`, `down:Enter`, `up:Enter`, `down:40,50:2`, `up:40,50`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}

func TestDrop(t *testing.T) {
	uploadRoot := t.TempDir()
	b, base := newTestBrowser(t, WithUploadRoots(uploadRoot))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		const go = document.getElementById('go');
		go.addEventListener('dragover', e => e.preventDefault());
		go.addEventListener('drop', e => {
			e.preventDefault();
			document.title = 'dropped:' + e.dataTransfer.files.length + ':' + e.dataTransfer.getData('text/plain');
		});
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "Go"`)

	file := filepath.Join(uploadRoot, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.Drop(ctx, ref, DropData{Files: []string{file}, Items: []DragItem{{MimeType: "text/plain", Data: "hello"}}}); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "document.title")
	if err != nil || v.String() != "dropped:1:hello" {
		t.Fatalf("title = %q err=%v", v.String(), err)
	}
}

func TestHumanMouseTrajectory(t *testing.T) {
	b, base := newTestBrowser(t, WithHumanInput(true))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `window.__moves = 0; document.addEventListener('mousemove', () => window.__moves++, true); true`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "Go"`)
	if err := p.Click(ctx, ref); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "window.__moves")
	if err != nil {
		t.Fatal(err)
	}
	n, err := v.Int()
	if err != nil {
		t.Fatal(err)
	}
	if n < 5 {
		t.Fatalf("human click dispatched %d mousemove events, want >= 5", n)
	}
}

func TestFillSpecialInputs(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/inputs")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `window.__ev = [];
		for (const id of ['t', 'n']) {
			const el = document.getElementById(id);
			el.addEventListener('input', () => window.__ev.push(id + ':input'));
			el.addEventListener('change', () => window.__ev.push(id + ':change'));
		} true`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	timeRef := refAfter(t, snap.Tree, "Delivery time")
	if err := p.Fill(ctx, timeRef, "19:30"); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "document.getElementById('t').value")
	if err != nil || v.String() != "19:30" {
		t.Fatalf("time value = %q err=%v, want 19:30", v.String(), err)
	}
	ev, err := p.Eval(ctx, "JSON.stringify(window.__ev)")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ev.String(), "t:input") || !strings.Contains(ev.String(), "t:change") {
		t.Fatalf("events = %s, want t:input and t:change", ev.String())
	}

	numRef := refAfter(t, snap.Tree, "Quantity")
	if err := p.Fill(ctx, numRef, "42"); err != nil {
		t.Fatal(err)
	}
	nv, err := p.Eval(ctx, "document.getElementById('n').value")
	if err != nil || nv.String() != "42" {
		t.Fatalf("number value = %q err=%v, want 42", nv.String(), err)
	}
	// A value the control rejects must be an error, not a silent success.
	if err := p.Fill(ctx, numRef, "abc"); err == nil {
		t.Fatal("fill invalid number: want error")
	}
}

func TestHumanTyping(t *testing.T) {
	b, base := newTestBrowser(t, WithHumanInput(true))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `window.__keys = 0; document.addEventListener('keydown', () => window.__keys++, true); true`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `textbox "Search products"`)
	if err := p.Fill(ctx, ref, "hello"); err != nil {
		t.Fatal(err)
	}
	keys, err := p.Eval(ctx, "window.__keys")
	if err != nil {
		t.Fatal(err)
	}
	n, _ := keys.Int()
	if n != 5 {
		t.Fatalf("keydown events = %d, want 5 (one per character)", n)
	}
	val, err := p.Eval(ctx, "document.getElementById('q').value")
	if err != nil || val.String() != "hello" {
		t.Fatalf("value = %q err=%v", val.String(), err)
	}
}

func waitFrames(t *testing.T, p *Page, want int) []FrameInfo {
	t.Helper()
	ctx := context.Background()
	var last []FrameInfo
	for i := 0; i < 80; i++ {
		frames, err := p.Frames(ctx)
		if err == nil {
			last = frames
			ok := len(frames) == want
			if ok {
				for _, f := range frames {
					if f.Ref != "main" && f.SameOrigin && f.Title == "" {
						ok = false
					}
				}
			}
			if ok {
				return frames
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("frames = %+v, want %d ready frames", last, want)
	return nil
}

func TestTypeUnicodeAndFocused(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := ""
	for _, n := range snap.Nodes {
		if n.Role == "textbox" {
			ref = n.Ref
			break
		}
	}
	if ref == "" {
		t.Fatalf("no textbox ref in snapshot")
	}

	if err := p.Type(ctx, ref, "Tiếng Việt "); err != nil {
		t.Fatalf("Type with ref: %v", err)
	}
	if err := p.Type(ctx, "", "日本語 🚀"); err != nil {
		t.Fatalf("Type without ref (focused): %v", err)
	}
	v, err := p.Eval(ctx, `document.querySelector('input').value`)
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "Tiếng Việt 日本語 🚀" {
		t.Fatalf("got %q, want %q", v.String(), "Tiếng Việt 日本語 🚀")
	}
}
