package kite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestKeyDefTable(t *testing.T) {
	valid := []string{
		"Enter", "Tab", "Escape", "Esc", "Backspace", "Delete", "Insert",
		"ArrowLeft", "ArrowUp", "ArrowRight", "ArrowDown", "Home", "End",
		"PageUp", "PageDown", "Space", "CapsLock", "F1", "F6", "F12",
		"Shift", "Control", "Ctrl", "Alt", "Meta", "Cmd", "a", "A", "1",
	}
	for _, k := range valid {
		if _, ok := keyDefFor(k); !ok {
			t.Errorf("keyDefFor(%q) not ok", k)
		}
	}
	checks := []struct {
		in   string
		key  string
		code string
		vk   int
	}{
		{"Esc", "Escape", "Escape", 27},
		{"Ctrl", "Control", "ControlLeft", 17},
		{"Cmd", "Meta", "MetaLeft", 91},
		{"Shift", "Shift", "ShiftLeft", 16},
		{"Alt", "Alt", "AltLeft", 18},
		{"CapsLock", "CapsLock", "CapsLock", 20},
		{"Insert", "Insert", "Insert", 45},
		{"F1", "F1", "F1", 112},
		{"F12", "F12", "F12", 123},
		{"a", "a", "KeyA", 65},
		{"A", "A", "KeyA", 65},
	}
	for _, c := range checks {
		def, ok := keyDefFor(c.in)
		if !ok {
			t.Errorf("keyDefFor(%q) failed", c.in)
			continue
		}
		if def.key != c.key || def.code != c.code || def.vk != c.vk {
			t.Errorf("keyDefFor(%q) = %+v, want key=%q code=%q vk=%d", c.in, def, c.key, c.code, c.vk)
		}
	}
	for _, bad := range []string{"Foobar", "Shift+", ""} {
		if _, ok := keyDefFor(bad); ok {
			t.Errorf("keyDefFor(%q) should fail", bad)
		}
	}
}

func TestKeyChordParsing(t *testing.T) {
	cases := []struct {
		chord string
		mods  []string
		key   string
		code  string
	}{
		{"Control+Shift+R", []string{"Control", "Shift"}, "R", "KeyR"},
		{"Meta+a", []string{"Meta"}, "a", "KeyA"},
		{"Alt+ArrowLeft", []string{"Alt"}, "ArrowLeft", "ArrowLeft"},
		{"Shift+Tab", []string{"Shift"}, "Tab", "Tab"},
		{"Ctrl+Esc", []string{"Control"}, "Escape", "Escape"},
		{"Control+Control+A", []string{"Control"}, "A", "KeyA"},
	}
	for _, c := range cases {
		mods, def, err := parseChord(c.chord)
		if err != nil {
			t.Errorf("parseChord(%q) err=%v", c.chord, err)
			continue
		}
		if strings.Join(mods, ",") != strings.Join(c.mods, ",") || def.key != c.key || def.code != c.code {
			t.Errorf("parseChord(%q) = %v %+v, want %v %s/%s", c.chord, mods, def, c.mods, c.key, c.code)
		}
	}
	if _, _, err := parseChord("Hyper+A"); err == nil || !strings.Contains(err.Error(), `unknown modifier "Hyper"`) {
		t.Fatalf("Hyper err = %v", err)
	}
	if _, _, err := parseChord("Shift+"); err == nil {
		t.Fatal("trailing + should fail")
	}
}

func readKeyEvents(t *testing.T, p *Page) []string {
	t.Helper()
	v, err := p.Eval(context.Background(), "JSON.stringify(window.__ev)")
	if err != nil {
		t.Fatal(err)
	}
	var ev []string
	if err := json.Unmarshal([]byte(v.String()), &ev); err != nil {
		t.Fatal(err)
	}
	return ev
}

func TestKeyChordModifiers(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/keys")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Press(ctx, "Control+a"); err != nil {
		t.Fatal(err)
	}
	ev := readKeyEvents(t, p)
	if len(ev) != 4 {
		t.Fatalf("events = %v, want 4", ev)
	}
	if !strings.HasPrefix(ev[0], "down:Control:ControlLeft") {
		t.Errorf("ev[0] = %q", ev[0])
	}
	if ev[1] != "down:a:KeyA:ctrl=1:shift=0" {
		t.Errorf("ev[1] = %q", ev[1])
	}
	if ev[2] != "up:a:KeyA:ctrl=1:shift=0" {
		t.Errorf("ev[2] = %q", ev[2])
	}
	if !strings.HasPrefix(ev[3], "up:Control:ControlLeft") {
		t.Errorf("ev[3] = %q", ev[3])
	}
}

func TestShiftTabFocus(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/keys")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, "document.getElementById('c').focus()"); err != nil {
		t.Fatal(err)
	}
	if err := p.Press(ctx, "Shift+Tab"); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "document.activeElement.id")
	if err != nil || v.String() != "b" {
		t.Fatalf("active after Shift+Tab = %q err=%v", v.String(), err)
	}
	if err := p.Press(ctx, "Tab"); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "document.activeElement.id")
	if err != nil || v.String() != "c" {
		t.Fatalf("active after Tab = %q err=%v", v.String(), err)
	}
	ev := readKeyEvents(t, p)
	shiftTab := false
	plainTab := false
	for _, e := range ev {
		if strings.HasPrefix(e, "down:Tab:Tab") && strings.Contains(e, "shift=1") {
			shiftTab = true
		}
		if strings.HasPrefix(e, "down:Tab:Tab") && strings.Contains(e, "shift=0") {
			plainTab = true
		}
	}
	if !shiftTab || !plainTab {
		t.Fatalf("events = %v", ev)
	}
}

func TestFunctionKeyF5(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/keys")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		window.__f5 = '';
		document.addEventListener('keydown', e => {
			if (e.key === 'F5') { e.preventDefault(); window.__f5 = e.code + ':' + e.keyCode; }
		});
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	href, _ := p.Eval(ctx, "location.href")
	if err := p.Press(ctx, "F5"); err != nil {
		t.Fatal(err)
	}
	got, err := p.Eval(ctx, "window.__f5")
	if err != nil || got.String() != "F5:116" {
		t.Fatalf("F5 handler = %q err=%v", got.String(), err)
	}
	after, _ := p.Eval(ctx, "location.href")
	if after.String() != href.String() {
		t.Fatalf("F5 navigated from %q to %q", href.String(), after.String())
	}
}

func TestKeyDownModifierHeld(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/keys")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.KeyDown(ctx, "Shift"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"a"} {
		if err := p.KeyDown(ctx, k); err != nil {
			t.Fatal(err)
		}
		if err := p.KeyUp(ctx, k); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.KeyUp(ctx, "Shift"); err != nil {
		t.Fatal(err)
	}
	if err := p.KeyDown(ctx, "Control"); err != nil {
		t.Fatal(err)
	}
	if err := p.Press(ctx, "c"); err != nil {
		t.Fatal(err)
	}
	if err := p.KeyUp(ctx, "Control"); err != nil {
		t.Fatal(err)
	}
	ev := readKeyEvents(t, p)
	joined := strings.Join(ev, "\n")
	for _, want := range []string{
		"down:a:KeyA:ctrl=0:shift=1",
		"down:c:KeyC:ctrl=1:shift=0",
		"down:Shift:ShiftLeft",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("events missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "unknown key") {
		t.Fatalf("unexpected error in events: %s", joined)
	}
}

func TestPressWithOptions(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/keys")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.PressWith(ctx, "r", KeyOptions{Modifiers: []string{"Control", "Shift"}}); err != nil {
		t.Fatal(err)
	}
	ev := readKeyEvents(t, p)
	joined := strings.Join(ev, "\n")
	if !strings.Contains(joined, ":KeyR:ctrl=1:shift=1") {
		t.Fatalf("events = %v", ev)
	}
}
