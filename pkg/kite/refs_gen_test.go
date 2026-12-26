package kite

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSnapshotGenErrStaleRefAndCacheInvalidation(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	s1, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s1.Generation == 0 {
		t.Fatal("expected Snapshot.Generation > 0")
	}
	oldRef := s1.Nodes[0].Ref
	if s1.Nodes[0].Selector == "" {
		t.Fatalf("expected structural Selector metadata on Node: %+v", s1.Nodes[0])
	}

	// Eval should invalidate snapshot cache.
	if _, err := p.Eval(ctx, "1+1"); err != nil {
		t.Fatal(err)
	}
	if p.hasLastSnap {
		t.Fatal("expected Eval to invalidate snapshot cache")
	}

	// Navigate increments generation; oldRef must return ErrStaleRef.
	if err := p.Navigate(ctx, base+"/static500"); err != nil {
		t.Fatal(err)
	}
	if err := p.Click(ctx, oldRef, 100*time.Millisecond); !errors.Is(err, ErrStaleRef) {
		t.Fatalf("Click on old-gen ref = %v, want ErrStaleRef", err)
	}
}

func TestEvalWithRef(t *testing.T) {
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
	ref := refAfter(t, snap.Tree, `button`)
	v, err := p.EvalWithRef(ctx, ref, `el => el.tagName.toLowerCase()`)
	if err != nil {
		t.Fatalf("EvalWithRef failed: %v", err)
	}
	if v.String() != "button" {
		t.Fatalf("EvalWithRef = %q, want button", v.String())
	}
}
