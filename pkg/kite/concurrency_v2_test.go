package kite

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestPerSessionPageIsolation(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p1, err := b.PageForSession(ctx, "agent-1", base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := b.PageForSession(ctx, "agent-2", base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if p1.OwnerSession() != "agent-1" || p2.OwnerSession() != "agent-2" {
		t.Fatalf("owners = %q, %q", p1.OwnerSession(), p2.OwnerSession())
	}
	list1 := b.PagesForSession("agent-1")
	list2 := b.PagesForSession("agent-2")
	if len(list1) != 1 || list1[0].TargetID != p1.TargetID {
		t.Fatalf("PagesForSession(agent-1) = %+v", list1)
	}
	if len(list2) != 1 || list2[0].TargetID != p2.TargetID {
		t.Fatalf("PagesForSession(agent-2) = %+v", list2)
	}
}

func TestPageOpMutexAndGracefulClose(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = p.Snapshot(ctx)
		}()
	}
	wg.Wait()

	if err := b.Close(); err != nil {
		t.Fatalf("graceful Close failed: %v", err)
	}
	// Idempotent second close.
	if err := b.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}
}
