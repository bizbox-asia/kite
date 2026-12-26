package kite

import (
	"context"
	"testing"
	"time"
)

func TestIsolatedWorldNoMainWorldGlobalsAndEvalWithRef(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}

	// Trigger snapshot, read, frames, and text-ref resolution.
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if _, err := p.Read(ctx); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if _, err := p.Frames(ctx); err != nil {
		t.Fatalf("Frames: %v", err)
	}

	// Main world must have zero __kite_* globals.
	v, err := p.Eval(ctx, `Object.keys(window).filter(k => k.startsWith('__kite'))`)
	if err != nil {
		t.Fatalf("Eval keys: %v", err)
	}
	var leaked []string
	if err := v.Unmarshal(&leaked); err != nil {
		t.Fatal(err)
	}
	if len(leaked) != 0 {
		t.Fatalf("main world leaked __kite_* globals: %v", leaked)
	}

	// User Eval runs in main world.
	mv, err := p.Eval(ctx, `(() => { window.__userMainVar = 'ok'; return window.__userMainVar; })()`)
	if err != nil || mv.String() != "ok" {
		t.Fatalf("main world Eval = %v, err=%v", mv, err)
	}

	// EvalWithRef resolves isolated-world ref into main-world DOM element.
	if len(snap.Nodes) == 0 {
		t.Fatal("expected at least one snapshot node")
	}
	tag, err := p.EvalWithRef(ctx, snap.Nodes[0].Ref, `(el) => el.tagName`)
	if err != nil {
		t.Fatalf("EvalWithRef: %v", err)
	}
	if tag.String() == "" {
		t.Fatal("EvalWithRef returned empty tagName")
	}
}
