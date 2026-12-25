package kite

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestErrPageClosedAndTargetDestroyed(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if p.Closed() {
		t.Fatal("new page should not be closed")
	}
	if err := p.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if !p.Closed() {
		t.Fatal("closed page should report Closed()==true")
	}
	if _, err := p.Eval(ctx, "1+1"); !errors.Is(err, ErrPageClosed) {
		t.Fatalf("Eval on closed page = %v, want ErrPageClosed", err)
	}
}

func TestSingleflightAttachConcurrent(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	// Remove from b.pages temporarily to test concurrent attach() calls on same targetID.
	b.mu.Lock()
	delete(b.pages, p.TargetID)
	b.mu.Unlock()

	var wg sync.WaitGroup
	pages := make([]*Page, 4)
	errs := make([]error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			pages[idx], errs[idx] = b.attach(ctx, p.TargetID)
		}(i)
	}
	wg.Wait()
	for i := 0; i < 4; i++ {
		if errs[i] != nil {
			t.Fatalf("attach[%d] err = %v", i, errs[i])
		}
		if pages[i] != pages[0] {
			t.Fatalf("attach[%d] returned different *Page pointer (%p != %p)", i, pages[i], pages[0])
		}
	}
}
