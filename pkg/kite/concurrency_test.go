package kite

import (
	"context"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"
)

// TestConcurrentPages measures that independent pages navigate truly in
// parallel. The /slow endpoint sleeps 300 ms server-side, so serial loads pay
// that cost one by one while N pages overlap it.
func TestConcurrentPages(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	const pages, rounds = 4, 4
	load := func(p *Page, n int) ([]time.Duration, error) {
		lats := make([]time.Duration, 0, n)
		for i := 0; i < n; i++ {
			start := time.Now()
			if err := p.Navigate(ctx, base+"/slow"); err != nil {
				return nil, err
			}
			lats = append(lats, time.Since(start))
		}
		return lats, nil
	}
	avg := func(lats []time.Duration) time.Duration {
		var sum time.Duration
		for _, l := range lats {
			sum += l
		}
		return sum / time.Duration(len(lats))
	}

	// Serial baseline: one page performs every load.
	serialPage, err := b.Page(ctx, "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	serialStart := time.Now()
	serialLats, err := load(serialPage, pages*rounds)
	if err != nil {
		t.Fatal(err)
	}
	serialWall := time.Since(serialStart)

	// Parallel: `pages` pages each perform `rounds` loads at the same time.
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([][]time.Duration, pages)
	errs := make([]error, pages)
	for i := 0; i < pages; i++ {
		p, err := b.Page(ctx, "about:blank")
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func(i int, p *Page) {
			defer wg.Done()
			<-start
			results[i], errs[i] = load(p, rounds)
		}(i, p)
	}
	parStart := time.Now()
	close(start)
	wg.Wait()
	parWall := time.Since(parStart)
	var parLats []time.Duration
	for i := range results {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		parLats = append(parLats, results[i]...)
	}

	// Control: the test server itself handles the same 4 requests concurrently,
	// so a low browser speedup is a browser-side property, not a slow server.
	ctlStart := time.Now()
	var ctlWg sync.WaitGroup
	for i := 0; i < pages; i++ {
		ctlWg.Add(1)
		go func() {
			defer ctlWg.Done()
			resp, err := http.Get(base + "/slow")
			if err != nil {
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}()
	}
	ctlWg.Wait()
	ctlWall := time.Since(ctlStart)

	speedup := float64(serialWall) / float64(parWall)
	t.Logf("loads=%d serial: wall=%s avg=%s | parallel(%d pages): wall=%s avg=%s | speedup=%.2fx | http control(%d reqs): wall=%s",
		pages*rounds, serialWall.Round(time.Millisecond), avg(serialLats).Round(time.Millisecond),
		pages, parWall.Round(time.Millisecond), avg(parLats).Round(time.Millisecond), speedup, pages, ctlWall.Round(time.Millisecond))
	for i, lats := range results {
		t.Logf("page %d: %v", i, lats)
	}

	// The server must overlap the control requests (~300 ms, not 4x300 ms)...
	if ctlWall > 900*time.Millisecond {
		t.Fatalf("http control wall = %s, want < 900ms: the server serialized requests", ctlWall)
	}
	// ...each browser load must pay the server-side 300 ms sleep...
	if got := avg(serialLats); got < 250*time.Millisecond {
		t.Fatalf("serial avg = %s, want >= 250ms (server sleeps 300ms)", got)
	}
	// ...and parallel pages must overlap it better than serial. Measured range
	// 1.30x-1.50x: same-origin navigations from one browser profile serialize
	// far more than the server does (connection reuse), so the bar is the
	// measured floor with headroom for noise, not the ideal 4x.
	if speedup < 1.2 {
		t.Fatalf("speedup = %.2fx, want >= 1.2x with %d parallel pages", speedup, pages)
	}
}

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
