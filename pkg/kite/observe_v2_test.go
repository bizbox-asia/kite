package kite

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestReadLinkFidelityAndWithRefs(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '' +
			'<a href="/home" title="Home Title"><img src="/logo.png" alt="LogoAlt"></a> ' +
			'<a href="javascript:alert(1)">BadLink</a> ' +
			'<button id="act">Go</button>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}

	plain, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain, "[LogoAlt](/home \"Home Title\")") {
		t.Fatalf("expected image-alt link with title, got %q", plain)
	}
	if strings.Contains(plain, "javascript:") {
		t.Fatalf("javascript: href should be neutralized, got %q", plain)
	}
	if strings.Contains(plain, "[ref=") {
		t.Fatalf("default Read should not emit refs: %q", plain)
	}

	withRefs, err := p.Read(ctx, ReadOptions{WithRefs: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(withRefs, "[ref=e") {
		t.Fatalf("Read(WithRefs: true) missing inline refs: %q", withRefs)
	}
}

func TestContentEditableSnapshotAndFill(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '<div id="ed" contenteditable="true" aria-label="Bio">old</div>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snap.Tree, `textbox "Bio"`) {
		t.Fatalf("expected contenteditable in snapshot: %s", snap.Tree)
	}
	ref := refAfter(t, snap.Tree, `textbox "Bio"`)
	if err := p.Fill(ctx, ref, "new bio text"); err != nil {
		t.Fatalf("Fill on contenteditable failed: %v", err)
	}
	if v, _ := p.Eval(ctx, `document.getElementById('ed').innerText`); strings.TrimSpace(v.String()) != "new bio text" {
		t.Fatalf("contenteditable text = %q, want new bio text", v.String())
	}
}

func TestScopedSnapshotPreservesExistingRefs(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '<button id="out">Outside</button><div id="box"><button id="in">Inside</button></div>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	full, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	outRef := refAfter(t, full.Tree, `button "Outside"`)

	scoped, err := p.Snapshot(ctx, SnapshotOptions{Selector: "#box"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(scoped.Tree, "Outside") || !strings.Contains(scoped.Tree, "Inside") {
		t.Fatalf("scoped tree unexpected: %s", scoped.Tree)
	}
	// Existing ref from outside the subtree must still be clickable.
	if err := p.Click(ctx, outRef); err != nil {
		t.Fatalf("existing ref %s broken after scoped snapshot: %v", outRef, err)
	}
}
