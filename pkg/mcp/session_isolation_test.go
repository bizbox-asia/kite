package mcp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/pkg/kite"
)

func launchTestBrowser(t *testing.T, ctx context.Context) *kite.Browser {
	t.Helper()
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	b, err := kite.Launch(ctx, kite.WithHeadless(true), kite.WithNoSandbox(true))
	if err != nil {
		t.Fatalf("launch test browser: %v", err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

// TestEnsureBrowserLaunchesOutsideServerLock proves that a slow browser launch
// does not hold Server.mu and therefore does not block other tool calls.
func TestEnsureBrowserLaunchesOutsideServerLock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pre := launchTestBrowser(t, ctx)

	srv := New(Options{OutputDir: t.TempDir()})
	defer func() { _ = srv.Close() }()

	started := make(chan struct{})
	release := make(chan struct{})
	srv.launchBrowser = func(ctx context.Context, opts ...kite.Option) (*kite.Browser, error) {
		close(started)
		<-release
		return pre, nil
	}

	pageErr := make(chan error, 1)
	go func() {
		_, err := srv.currentPage(ctx)
		pageErr <- err
	}()
	<-started

	start := time.Now()
	res, rpcErr := srv.callTool(ctx, "session", map[string]any{"action": "list"})
	elapsed := time.Since(start)
	if rpcErr != nil || res.IsError {
		t.Fatalf("session list during launch failed: res=%+v rpcErr=%v", res, rpcErr)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("session list blocked for %s while a browser launch was in progress; Server.mu is held during launch", elapsed)
	}
	close(release)
	if err := <-pageErr; err != nil {
		t.Fatalf("currentPage after launch: %v", err)
	}
}

// TestConcurrentCurrentPageLaunchesOnce proves that concurrent tool calls in
// one session share a single launch and a single page.
func TestConcurrentCurrentPageLaunchesOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pre := launchTestBrowser(t, ctx)

	srv := New(Options{OutputDir: t.TempDir()})
	defer func() { _ = srv.Close() }()

	var launches atomic.Int32
	srv.launchBrowser = func(ctx context.Context, opts ...kite.Option) (*kite.Browser, error) {
		launches.Add(1)
		time.Sleep(150 * time.Millisecond)
		return pre, nil
	}

	const n = 4
	pages := make([]*kite.Page, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			pages[i], errs[i] = srv.currentPage(ctx)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("currentPage[%d]: %v", i, err)
		}
	}
	for i := 1; i < n; i++ {
		if pages[i] != pages[0] {
			t.Fatalf("currentPage[%d] returned a different page than [0]", i)
		}
	}
	if got := launches.Load(); got != 1 {
		t.Fatalf("launches = %d, want 1", got)
	}
	srv.mu.Lock()
	sess := srv.sessions[srv.activeSession]
	srv.mu.Unlock()
	sess.mu.Lock()
	pageCount := len(sess.pages)
	sess.mu.Unlock()
	if pageCount != 1 {
		t.Fatalf("pages = %d, want 1", pageCount)
	}
}

// TestSessionsKeepIndependentBrowsersAndPages proves that switching sessions
// swaps the active browser/page handles and that each session keeps its own
// browser and page.
func TestSessionsKeepIndependentBrowsersAndPages(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	first := launchTestBrowser(t, ctx)
	second := launchTestBrowser(t, ctx)

	srv := New(Options{OutputDir: t.TempDir(), AllowPrivateNet: true})
	defer func() { _ = srv.Close() }()

	var mu sync.Mutex
	queue := []*kite.Browser{first, second}
	var launches atomic.Int32
	srv.launchBrowser = func(ctx context.Context, opts ...kite.Option) (*kite.Browser, error) {
		launches.Add(1)
		mu.Lock()
		defer mu.Unlock()
		if len(queue) == 0 {
			return nil, fmt.Errorf("no test browser left")
		}
		b := queue[0]
		queue = queue[1:]
		return b, nil
	}

	if r := callToolOK(t, ctx, srv, "session", map[string]any{"action": "open", "id": "acct-a"}); r == nil {
		t.Fatal("open acct-a failed")
	}
	if r := callToolOK(t, ctx, srv, "session", map[string]any{"action": "open", "id": "acct-b"}); r == nil {
		t.Fatal("open acct-b failed")
	}

	// acct-a uses the first browser, acct-b the second.
	if r := callToolOK(t, ctx, srv, "session", map[string]any{"action": "switch", "id": "acct-a"}); r == nil {
		t.Fatal("switch acct-a failed")
	}
	pageA, err := srv.currentPage(ctx)
	if err != nil {
		t.Fatalf("currentPage A: %v", err)
	}
	if r := callToolOK(t, ctx, srv, "session", map[string]any{"action": "switch", "id": "acct-b"}); r == nil {
		t.Fatal("switch acct-b failed")
	}
	pageB, err := srv.currentPage(ctx)
	if err != nil {
		t.Fatalf("currentPage B: %v", err)
	}
	if pageA == pageB {
		t.Fatal("acct-a and acct-b share the same page")
	}

	srv.mu.Lock()
	sessA := srv.sessions["acct-a"]
	sessB := srv.sessions["acct-b"]
	srv.mu.Unlock()
	activeBrowser := srv.activeBrowser()
	if sessA == nil || sessB == nil {
		t.Fatal("missing session entries")
	}
	sessA.mu.Lock()
	browserA := sessA.browser
	sessA.mu.Unlock()
	sessB.mu.Lock()
	browserB := sessB.browser
	sessB.mu.Unlock()
	if browserA != first || browserB != second {
		t.Fatalf("session browsers = (%p, %p), want (%p, %p)", browserA, browserB, first, second)
	}
	if activeBrowser != second {
		t.Fatalf("active browser = %p, want second %p", activeBrowser, second)
	}
	if got := launches.Load(); got != 2 {
		t.Fatalf("launches = %d, want 2", got)
	}

	// Pages must still work independently after switching back and forth.
	srvHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><body><h1>" + r.URL.Path + "</h1></body></html>"))
	}))
	defer srvHTTP.Close()
	if err := pageA.Navigate(ctx, srvHTTP.URL+"/a"); err != nil {
		t.Fatalf("navigate A: %v", err)
	}
	if err := pageB.Navigate(ctx, srvHTTP.URL+"/b"); err != nil {
		t.Fatalf("navigate B: %v", err)
	}
	gotA, err := pageA.Eval(ctx, "document.querySelector('h1').textContent")
	if err != nil || gotA.String() != "/a" {
		t.Fatalf("pageA title = %q err=%v, want /a", gotA.String(), err)
	}
	gotB, err := pageB.Eval(ctx, "document.querySelector('h1').textContent")
	if err != nil || gotB.String() != "/b" {
		t.Fatalf("pageB title = %q err=%v, want /b", gotB.String(), err)
	}
}

func callToolOK(t *testing.T, ctx context.Context, srv *Server, name string, args map[string]any) any {
	t.Helper()
	res, rpcErr := srv.callTool(ctx, name, args)
	if rpcErr != nil || res.IsError {
		return nil
	}
	return res
}
