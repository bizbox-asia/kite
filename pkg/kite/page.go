package kite

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bizbox-asia/kite/internal/cdp"
)

// ErrPageClosed is returned when operating on a closed or destroyed page.
var ErrPageClosed = errors.New("page closed")

// ErrStaleRef is returned when a ref belongs to an older snapshot generation
// or navigation.
var ErrStaleRef = errors.New("stale ref: take a new snapshot")

// Page is one attached tab.
type Page struct {
	b            *Browser
	TargetID     string
	SessionID    string
	ownerSession string
	closed       atomic.Bool
	closedCh     chan struct{}
	opMu         sync.Mutex

	mu              sync.RWMutex
	cache           map[string]int
	cacheNodes      []cachedNode
	snapGen         uint64
	refGen          map[string]uint64
	refIdentities   map[uint64]map[string]Node
	refSnapURL      map[uint64]string
	refFrames       map[string]string
	hasLastSnap     bool
	lastSnapMut     int64
	lastSnapTime    float64
	lastSnapOpts    SnapshotOptions
	lastSnap        Snapshot
	hasLastRead     bool
	lastReadMut     int64
	lastReadTime    float64
	lastReadOpts    ReadOptions
	lastReadFull    string
	hasLastLoad     bool
	lastLoadMut     int64
	lastLoadTime    float64
	lastLoadKey     string
	lastLoadRes     PageLoadResult
	hasLastExtract  bool
	lastExtractMut  int64
	lastExtractTime float64
	lastExtractKey  string
	lastExtractURL  string
	lastExtractRes  ExtractResult

	worldMu         sync.Mutex
	mainFrameID     string
	isolatedWorldID int
	frameWorlds     map[string]int
	rtHelpers       map[string]bool

	mouseX, mouseY   float64
	mouseInit        bool
	heldModifiers    map[string]bool
	includeSensitive bool

	screencastMu     sync.Mutex
	screencastOn     bool
	screencastFormat string
	screencastFrames []string
	screencastBytes  int

	heapMu        sync.Mutex
	heapOn        bool
	heapChunks    []string
	heapBytes     int
	heapMaxBytes  int
	heapTruncated bool
	heapDone      chan struct{}

	seedMu       sync.Mutex
	storageSeeds []storageSeed
	mainFrameURL string

	// stealthProbe is > 0 while CheckStealth is running its Runtime-leak probe
	// so the probe's synthetic console message is not captured into EventLog.
	stealthProbe atomic.Int32
}

// WindowID returns the OS window id that hosts the page.
func (p *Page) WindowID(ctx context.Context) (int, error) {
	var res struct {
		WindowID int `json:"windowId"`
	}
	if err := p.b.conn.Call(ctx, "", "Browser.getWindowForTarget", map[string]any{"targetId": p.TargetID}, &res); err != nil {
		return 0, err
	}
	return res.WindowID, nil
}

// Closed reports whether the page has been closed or destroyed.
func (p *Page) Closed() bool {
	return p.closed.Load()
}

// closeSignal returns a channel closed when the page is marked closed.
func (p *Page) closeSignal() <-chan struct{} {
	p.mu.Lock()
	if p.closedCh == nil {
		p.closedCh = make(chan struct{})
		if p.closed.Load() {
			close(p.closedCh)
		}
	}
	ch := p.closedCh
	p.mu.Unlock()
	return ch
}

// setClosed marks the page closed and wakes waiters on closeSignal.
func (p *Page) setClosed() {
	p.closed.Store(true)
	p.mu.Lock()
	if p.closedCh != nil {
		select {
		case <-p.closedCh:
		default:
			close(p.closedCh)
		}
	}
	p.mu.Unlock()
}

// OwnerSession returns the logical session ID that owns this page (if any).
func (p *Page) OwnerSession() string {
	return p.ownerSession
}

// Navigate loads url and waits until the document is ready. By default it also
// waits for the adaptive DOM settle period; use WithNavigateSettle(false) or
// SetNavigateSettle(false) to return at readyState "complete".
func (p *Page) Navigate(ctx context.Context, url string) error {
	if p.closed.Load() {
		return ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	p.b.clearURLPolicyError(p.SessionID)
	var res struct {
		ErrorText string `json:"errorText"`
		LoaderID  string `json:"loaderId"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.navigate", map[string]any{"url": url}, &res); err != nil {
		if pe := p.b.takeURLPolicyError(p.SessionID); pe != nil {
			return pe
		}
		return err
	}
	p.resetIsolatedWorld()
	if res.ErrorText != "" {
		if pe := p.b.takeURLPolicyError(p.SessionID); pe != nil {
			return pe
		}
		return fmt.Errorf("navigate %s: %s", url, res.ErrorText)
	}
	p.invalidateCache()
	p.bumpSnapGen()
	var waitErr error
	if p.b.NavigateSettle() {
		waitErr = p.WaitReady(ctx)
	} else if res.LoaderID != "" {
		if err := p.waitLoader(ctx, res.LoaderID); err != nil {
			waitErr = err
		} else {
			_, waitErr = p.waitDocumentComplete(ctx)
		}
	} else {
		_, waitErr = p.waitDocumentComplete(ctx)
	}
	if pe := p.b.takeURLPolicyError(p.SessionID); pe != nil {
		return pe
	}
	p.flushStorageSeedsForCurrentOrigin(ctx)
	return waitErr
}

// waitDocumentComplete waits until document.readyState == "complete" and
// returns the current mutation counter.
func (p *Page) waitDocumentComplete(ctx context.Context) (int64, error) {
	for {
		v, err := p.evalInternal(ctx, "({r: document.readyState, n: window.__kite_mut ? window.__kite_mut.n : -1})")
		if err != nil {
			return 0, err
		}
		var st struct {
			R string `json:"r"`
			N int64  `json:"n"`
		}
		if err := v.Unmarshal(&st); err != nil {
			return 0, err
		}
		if st.R == "complete" {
			return st.N, nil
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// waitNavigationReady honors the browser's navigate-settle setting.
func (p *Page) waitNavigationReady(ctx context.Context) error {
	if p.b.NavigateSettle() {
		return p.WaitReady(ctx)
	}
	_, err := p.waitDocumentComplete(ctx)
	return err
}

// frameLoaderID returns the current main-frame loader id, which changes when a
// new document commits.
func (p *Page) frameLoaderID(ctx context.Context) (string, error) {
	var res struct {
		FrameTree struct {
			Frame struct {
				LoaderID string `json:"loaderId"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.getFrameTree", nil, &res); err != nil {
		return "", err
	}
	return res.FrameTree.Frame.LoaderID, nil
}

// waitLoader waits until the main frame reports loaderID. If the CDP endpoint
// does not support Page.getFrameTree, it falls back to the readyState wait.
func (p *Page) waitLoader(ctx context.Context, loaderID string) error {
	if loaderID == "" {
		return nil
	}
	for {
		got, err := p.frameLoaderID(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrPageClosed) {
				return err
			}
			return nil
		}
		if got == loaderID {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// WaitReady waits for document.readyState == "complete" and a quiet DOM.
func (p *Page) WaitReady(ctx context.Context) error {
	initMut, err := p.waitDocumentComplete(ctx)
	if err != nil {
		return err
	}
	return p.waitSettleFrom(ctx, initMut)
}

// WaitSettle waits for the DOM to go quiet with an adaptive quiet period:
// 100 ms on an idle page, 300 ms once mutations are observed. It gives up
// after 10 s, so a busy page can never hang the caller.
func (p *Page) WaitSettle(ctx context.Context) error {
	last, err := p.mutationCount(ctx)
	if err != nil {
		return err
	}
	return p.waitSettleFrom(ctx, last)
}

func (p *Page) waitSettleFrom(ctx context.Context, last int64) error {
	const (
		idleQuiet = 100 * time.Millisecond
		busyQuiet = 300 * time.Millisecond
		poll      = 25 * time.Millisecond
		maxWait   = 10 * time.Second
	)
	start := time.Now()
	stableSince := start
	quiet := idleQuiet
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		if time.Since(stableSince) >= quiet {
			return nil
		}
		if time.Since(start) >= maxWait {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		n, err := p.mutationCount(ctx)
		if err != nil {
			return err
		}
		if n != last {
			last = n
			stableSince = time.Now()
			if time.Since(start) < time.Second {
				quiet = busyQuiet
			}
		}
	}
}

// WaitStable waits until the DOM has not mutated for quiet, giving up (without
// error) after max so a busy page can never hang the caller.
func (p *Page) WaitStable(ctx context.Context, quiet, max time.Duration) error {
	if quiet <= 0 {
		quiet = 300 * time.Millisecond
	}
	if max <= 0 {
		max = 10 * time.Second
	}
	deadline := time.Now().Add(max)
	last := int64(-2)
	stableSince := time.Now()
	for {
		n, err := p.mutationCount(ctx)
		if err != nil {
			return err
		}
		if n != last {
			last = n
			stableSince = time.Now()
		}
		if time.Since(stableSince) >= quiet {
			return nil
		}
		if time.Now().After(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (p *Page) mutationCount(ctx context.Context) (int64, error) {
	v, err := p.evalInternal(ctx, "window.__kite_mut ? window.__kite_mut.n : -1")
	if err != nil {
		return 0, err
	}
	return v.Int()
}

// Close closes the tab. The page is only marked closed after the browser
// confirms the target is closed or gone; a failed call leaves the page usable
// so the caller can retry.
func (p *Page) Close(ctx context.Context) error {
	if p.closed.Load() {
		return nil
	}
	if !p.b.Managed() && !p.b.IsOwned(p.TargetID) {
		return fmt.Errorf("refusing to close page %s: tab was not created by this session (owned=false)", p.TargetID)
	}
	var res struct {
		Success bool `json:"success"`
	}
	err := p.b.conn.Call(ctx, "", "Target.closeTarget", map[string]any{"targetId": p.TargetID}, &res)
	if err != nil {
		if !isTargetGoneError(err) {
			return err
		}
	} else if !res.Success {
		// Endpoints that report success=false when the target no longer exists:
		// verify the target is gone before treating the page as closed.
		exists, lerr := p.targetExists(ctx)
		if lerr != nil {
			return fmt.Errorf("close page %s: %w", p.TargetID, lerr)
		}
		if exists {
			return fmt.Errorf("close page %s: browser refused to close target", p.TargetID)
		}
	}
	p.setClosed()
	p.b.pruneTarget(p.TargetID, p.SessionID)
	return nil
}

// isTargetGoneError reports whether err means the target no longer exists.
func isTargetGoneError(err error) bool {
	var cdpErr *cdp.Error
	if !errors.As(err, &cdpErr) {
		return false
	}
	msg := strings.ToLower(cdpErr.Message)
	return strings.Contains(msg, "no target") ||
		strings.Contains(msg, "target closed") ||
		strings.Contains(msg, "session closed") ||
		strings.Contains(msg, "not found")
}

// targetExists reports whether the page target is still listed by the browser.
func (p *Page) targetExists(ctx context.Context) (bool, error) {
	var res struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
		} `json:"targetInfos"`
	}
	if err := p.b.conn.Call(ctx, "", "Target.getTargets", nil, &res); err != nil {
		return false, err
	}
	for _, t := range res.TargetInfos {
		if t.TargetID == p.TargetID {
			return true, nil
		}
	}
	return false, nil
}

// FrameInfo describes one frame of a page. The root frame has ref "main";
// child iframes get "f1", "f2", ... in pre-order document order.
type FrameInfo struct {
	Ref        string `json:"ref"`
	Parent     string `json:"parent,omitempty"`
	Name       string `json:"name,omitempty"`
	URL        string `json:"url,omitempty"`
	Title      string `json:"title,omitempty"`
	SameOrigin bool   `json:"same_origin"`
}

// Frames lists the main frame and every descendant iframe in pre-order.
// It also records the iframe elements in window.__kite_frames so a later
// Snapshot with Frame set can scope to one of them.
func (p *Page) Frames(ctx context.Context) ([]FrameInfo, error) {
	v, err := p.evalInternal(ctx, framesScript)
	if err != nil {
		return nil, err
	}
	var frames []FrameInfo
	if err := v.Unmarshal(&frames); err != nil {
		return nil, err
	}
	return frames, nil
}

// framesScript builds the frame list and the ref -> iframe element map. Only
// same-origin frames expose their child document; cross-origin frames are
// still listed (sameOrigin false) but not descended into.
const framesScript = `() => {
  const out = [{
    ref: 'main', parent: '', name: '',
    url: location.href, title: document.title, same_origin: true
  }];
  const map = {};
  let n = 0;
  const walk = (doc, parent) => {
    if (!doc) return;
    for (const el of doc.querySelectorAll('iframe, frame')) {
      const ref = 'f' + (++n);
      map[ref] = el;
      const name = el.getAttribute('name') || el.getAttribute('id') || el.getAttribute('title') || '';
      let child = null;
      let same = false;
      try { child = el.contentWindow && el.contentWindow.document; same = !!child; } catch (e) { same = false; }
      let url = el.getAttribute('src') || 'about:blank';
      let title = '';
      if (same) {
        try {
          url = child.location.href || url;
          title = child.title || '';
        } catch (e) {}
      }
      out.push({ ref, parent, name, url, title, same_origin: same });
      if (same && child.body) walk(child, ref);
    }
  };
  walk(document, 'main');
  window.__kite_frames = map;
  return out;
}`

// GoBack navigates one entry back in history and waits for the page.
func (p *Page) GoBack(ctx context.Context) error { return p.navigateHistory(ctx, -1) }

// GoForward navigates one entry forward in history and waits for the page.
func (p *Page) GoForward(ctx context.Context) error { return p.navigateHistory(ctx, 1) }

func (p *Page) navigateHistory(ctx context.Context, delta int) error {
	if p.closed.Load() {
		return ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	var hist struct {
		CurrentIndex int `json:"currentIndex"`
		Entries      []struct {
			ID int `json:"id"`
		} `json:"entries"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.getNavigationHistory", nil, &hist); err != nil {
		return err
	}
	idx := hist.CurrentIndex + delta
	if idx < 0 || idx >= len(hist.Entries) {
		return fmt.Errorf("no history entry at index %d", idx)
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.navigateToHistoryEntry", map[string]any{"entryId": hist.Entries[idx].ID}, nil); err != nil {
		return err
	}
	p.resetIsolatedWorld()
	p.bumpSnapGen()
	p.invalidateCache()
	err := p.waitNavigationReady(ctx)
	p.flushStorageSeedsForCurrentOrigin(ctx)
	return err
}

// Reload reloads the current page and waits for it.
func (p *Page) Reload(ctx context.Context) error {
	if p.closed.Load() {
		return ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.reload", map[string]any{}, nil); err != nil {
		return err
	}
	p.resetIsolatedWorld()
	p.bumpSnapGen()
	p.invalidateCache()
	err := p.waitNavigationReady(ctx)
	p.flushStorageSeedsForCurrentOrigin(ctx)
	return err
}
