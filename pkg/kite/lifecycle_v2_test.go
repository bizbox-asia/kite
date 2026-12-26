package kite

import (
	"context"
	"testing"
	"time"
)

func TestChildSessionAttributionAndReloadResetsGen(t *testing.T) {
	// 1. Target.attachedToTarget -> childSessions -> targetForSession -> pruneTarget
	b := &Browser{
		pages:          map[string]*Page{"t1": {TargetID: "t1", SessionID: "s1"}},
		sessionTargets: map[string]string{"s1": "t1"},
		ownedTargets:   map[string]bool{"t1": true},
		childSessions:  map[string]string{},
		log:            NewEventLog(),
	}
	b.recordChildSession("s1", "child-sess-1", "oopif-1")
	if got := b.targetForSession("child-sess-1"); got != "t1" {
		t.Fatalf("targetForSession(child-sess-1) = %q, want t1", got)
	}
	b.pruneTarget("t1", "s1")
	if got := b.targetForSession("child-sess-1"); got != "" {
		t.Fatalf("after pruneTarget, targetForSession(child-sess-1) = %q, want empty", got)
	}

	// 2. Reload bumps snapGen so prior refs become stale
	br, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := br.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if len(snap.Nodes) > 0 {
		if err := p.checkRefGen(snap.Nodes[0].Ref); err == nil {
			t.Fatal("expected checkRefGen to reject ref after Reload")
		}
	}
}
