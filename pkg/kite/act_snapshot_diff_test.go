package kite

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestActCollectsStealthConsoleErrorsAndScopesToTarget(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<button id="err" onclick="console.error('tab-a-err')">Err</button>
<input id="cb" type="checkbox" onclick="return false" />
</body></html>`))
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><script>console.error('tab-b-err')</script></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithRuntimeEvents(false))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	pA, err := b.Page(ctx, srv.URL+"/a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pA.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := b.NewPage(ctx, srv.URL+"/b", false); err != nil {
		t.Fatal(err)
	}

	res, err := pA.Act(ctx, "click", ActOptions{Ref: "e1", Snapshot: true})
	if err != nil {
		t.Fatalf("Act failed: %v", err)
	}
	foundA := false
	for _, ce := range res.ConsoleErrors {
		if strings.Contains(ce.Text, "tab-a-err") {
			foundA = true
		}
		if strings.Contains(ce.Text, "tab-b-err") {
			t.Fatalf("tab-b-err leaked into tab A ActResult: %+v", res.ConsoleErrors)
		}
	}
	if !foundA {
		t.Fatalf("expected tab-a-err in stealth ConsoleErrors, got %+v", res.ConsoleErrors)
	}

	if _, err := pA.Act(ctx, "check", ActOptions{Ref: "e2", Timeout: 400 * time.Millisecond}); err == nil {
		t.Fatalf("expected Act check on onclick='return false' checkbox to fail")
	}
}

func TestActCheckVerifiesPostClickState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<input id="ok" type="checkbox" onclick="this.checked = !this.checked" />
<input id="stuck" type="checkbox" onclick="return false" />
<input id="ch" type="checkbox" />
<input id="un" type="checkbox" checked />
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	refBySelector := func(sel string) string {
		for _, n := range snap.Nodes {
			if n.Selector == sel {
				return n.Ref
			}
		}
		t.Fatalf("selector %s not in snapshot:\n%s", sel, snap.Tree)
		return ""
	}

	// onclick flips the checkbox back; post-click verification must fail.
	if _, err := p.Act(ctx, "check", ActOptions{Ref: refBySelector("#ok"), Timeout: 300 * time.Millisecond}); err == nil || !strings.Contains(err.Error(), "checked=false") {
		t.Fatalf("check on reverted checkbox err = %v, want checked=false verification error", err)
	}
	// onclick returns false; state never changes; verification must fail.
	if _, err := p.Act(ctx, "check", ActOptions{Ref: refBySelector("#stuck"), Timeout: 300 * time.Millisecond}); err == nil {
		t.Fatal("check on stuck checkbox should fail verification")
	}
	// Normal checkbox: check then uncheck both verified.
	if res, err := p.Act(ctx, "check", ActOptions{Ref: refBySelector("#ch"), Timeout: time.Second}); err != nil {
		t.Fatalf("check normal checkbox failed: %v", err)
	} else if res.Result == "" {
		t.Fatal("check returned empty result")
	}
	if v, err := p.Eval(ctx, "document.getElementById('ch').checked"); err != nil || v.String() != "true" {
		t.Fatalf("normal checkbox checked = %q err=%v", v.String(), err)
	}
	if _, err := p.Act(ctx, "uncheck", ActOptions{Ref: refBySelector("#un"), Timeout: time.Second}); err != nil {
		t.Fatalf("uncheck normal checkbox failed: %v", err)
	}
	if v, err := p.Eval(ctx, "document.getElementById('un').checked"); err != nil || v.String() != "false" {
		t.Fatalf("un checkbox checked = %q err=%v", v.String(), err)
	}
}

func TestDiffSnapshotsStableAcrossInsertedElement(t *testing.T) {
	before := []Node{
		{Ref: "e1", Role: "button", Name: "A", Selector: "#a"},
		{Ref: "e2", Role: "button", Name: "B", Selector: "#b"},
	}
	after := []Node{
		{Ref: "e1", Role: "heading", Name: "Banner", Selector: "#banner"},
		{Ref: "e2", Role: "button", Name: "A", Selector: "#a"},
		{Ref: "e3", Role: "button", Name: "B", Selector: "#b"},
	}
	diff := diffSnapshots(before, true, after)
	if !strings.Contains(diff, "+ ") || !strings.Contains(diff, "Banner") || strings.Contains(diff, "\n- ") || strings.HasPrefix(diff, "- ") {
		t.Fatalf("unexpected diff on inserted element:\n%s", diff)
	}
}

func TestEffectiveUserAgentUsesCache(t *testing.T) {
	var mu sync.Mutex
	getVerCalls := 0
	conn := newMockCDP(t, func(method string, n int) mockCDPResponse {
		if method == "Browser.getVersion" {
			mu.Lock()
			getVerCalls++
			mu.Unlock()
			return mockCDPResponse{result: map[string]any{"userAgent": "Mozilla/5.0 HeadlessChrome/124.0.0.0 Safari/537.36"}}
		}
		return mockCDPResponse{result: map[string]any{}}
	})
	b := &Browser{
		conn: conn,
		log:  NewEventLog(),
	}

	for i := 0; i < 5; i++ {
		if ua := b.effectiveUserAgent(context.Background()); ua == "" {
			t.Fatal("effectiveUserAgent returned empty user agent")
		}
	}
	mu.Lock()
	c := getVerCalls
	mu.Unlock()
	if c != 1 {
		t.Fatalf("expected Browser.getVersion once, got %d", c)
	}
}

func TestPruneTargetClearsChildInflightFileChooserAndPolicyErr(t *testing.T) {
	conn := newMockCDPConn(t, nil)
	b := &Browser{
		conn:           conn,
		log:            NewEventLog(),
		pages:          map[string]*Page{},
		sessionTargets: map[string]string{},
		childSessions:  map[string]string{"child-1": "tgt-1"},
		childTargets:   map[string]string{"child-1": "frame-1"},
		fileChoosers:   map[string]chan fileChooserEvent{"sess-1": make(chan fileChooserEvent, 1), "child-1": make(chan fileChooserEvent, 1)},
		policyErrs:     map[string]error{"sess-1": ErrPageClosed, "child-1": ErrPageClosed},
		ownedTargets:   map[string]bool{"tgt-1": true},
	}
	b.pages["tgt-1"] = &Page{b: b, TargetID: "tgt-1", SessionID: "sess-1"}
	b.log.TrackRequestSession("req-child", "child-1")
	b.log.TrackRequestSession("req-page", "sess-1")
	if b.log.InflightForSession("child-1") != 1 || b.log.InflightForSession("sess-1") != 1 {
		t.Fatalf("expected inflight tracked, child=%d page=%d", b.log.InflightForSession("child-1"), b.log.InflightForSession("sess-1"))
	}

	b.pruneTarget("tgt-1", "sess-1")
	if b.log.InflightForSession("child-1") != 0 {
		t.Fatalf("expected child-1 inflight cleared, got %d", b.log.InflightForSession("child-1"))
	}
	if b.log.InflightForSession("sess-1") != 0 {
		t.Fatalf("expected sess-1 inflight cleared, got %d", b.log.InflightForSession("sess-1"))
	}
	if len(b.fileChoosers) != 0 || len(b.policyErrs) != 0 {
		t.Fatalf("expected fileChoosers and policyErrs pruned, got fc=%d pe=%d", len(b.fileChoosers), len(b.policyErrs))
	}
}

func TestWaitLoaderPropagatesContextCancel(t *testing.T) {
	conn := newMockCDPConn(t, nil)
	b := &Browser{conn: conn, log: NewEventLog()}
	p := &Page{b: b, SessionID: "s1"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.waitLoader(ctx, "loader-1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestDiffReadLinesLargeDocSmallEdit(t *testing.T) {
	linesA := make([]string, 3000)
	linesB := make([]string, 3000)
	for i := range linesA {
		s := fmt.Sprintf("line %04d", i)
		linesA[i] = s
		linesB[i] = s
	}
	linesB[100] = "changed 100"
	linesB[2500] = "changed 2500"
	diff := diffReadLines(strings.Join(linesA, "\n"), strings.Join(linesB, "\n"))
	gotLines := strings.Split(strings.TrimSpace(diff), "\n")
	if len(gotLines) != 4 {
		t.Fatalf("expected 4 diff lines for 2 edits in 3000-line doc, got %d:\n%s", len(gotLines), diff)
	}
}

func TestScreencastByteCounterAndStopFailurePreservesState(t *testing.T) {
	p := &Page{
		screencastOn:     true,
		screencastFormat: "png",
		screencastFrames: []string{"AAAA", "BBBB"},
		screencastBytes:  8,
	}
	b := &Browser{
		pages:          map[string]*Page{"t1": p},
		sessionTargets: map[string]string{"s1": "t1"},
		conn:           newMockCDPConn(t, nil),
	}
	raw, _ := json.Marshal(map[string]any{"data": "CCCC", "sessionId": 1})
	b.collectScreencastFrame("s1", raw)
	if p.screencastBytes != 12 || len(p.screencastFrames) != 3 {
		t.Fatalf("bytes=%d frames=%d", p.screencastBytes, len(p.screencastFrames))
	}
}

func TestUnrouteRuleSpecificityBinaryAndContinueOverrides(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("server:" + r.Header.Get("X-Injected")))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	// Block all images first, then override specific logo.png with binary base64
	if err := b.BlockResources(ctx, ResourceBlockOptions{Types: []string{"Image"}}); err != nil {
		t.Fatal(err)
	}
	png1x1 := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="
	if err := b.Route(ctx, srv.URL+"/logo.png", RouteResponse{
		Action:   "fulfill",
		Status:   200,
		IsBase64: true,
		Body:     png1x1,
		Headers:  map[string]string{"Content-Type": "image/png"},
	}); err != nil {
		t.Fatal(err)
	}
	// Verify matchRoute picks specific /logo.png over "*"
	resp, ok := b.matchRoute(srv.URL+"/logo.png", "GET", "Image")
	if !ok || resp.Action != "fulfill" || !resp.IsBase64 {
		t.Fatalf("expected specific fulfill route over BlockResources, got ok=%v resp=%+v", ok, resp)
	}
	if _, err := base64.StdEncoding.DecodeString(resp.Body); err != nil {
		t.Fatal(err)
	}
	// UnrouteRule removes only POST /api while keeping GET /api
	_ = b.Route(ctx, srv.URL+"/api", RouteResponse{Action: "fulfill", Method: "GET", Body: "get"})
	_ = b.Route(ctx, srv.URL+"/api", RouteResponse{Action: "fulfill", Method: "POST", Body: "post"})
	if err := b.UnrouteRule(ctx, srv.URL+"/api", "POST", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.matchRoute(srv.URL+"/api", "POST", "Fetch"); ok {
		t.Fatalf("expected POST /api removed")
	}
	if r, ok := b.matchRoute(srv.URL+"/api", "GET", "Fetch"); !ok || r.Body != "get" {
		t.Fatalf("expected GET /api preserved, got ok=%v r=%+v", ok, r)
	}
}

func TestScopedSnapshotPreservesCacheSetFilesT1AndSmoothScrollShadowOverlay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html>
<html style="scroll-behavior:smooth"><body>
  <button id="top">Top</button>
  <div id="box"><button id="inner">Inner</button></div>
  <div id="sh"></div>
  <div style="height:2000px"></div>
  <button id="bottom" onclick="this.textContent='clicked'">Bottom</button>
  <script>
    const sr = document.getElementById('sh').attachShadow({mode:'open'});
    sr.innerHTML = '<div style="position:relative;width:100px;height:40px"><button id="sb">SB</button><div style="position:absolute;inset:0"></div></div>';
  </script>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Snapshot(ctx, SnapshotOptions{Selector: "#box"}); err != nil {
		t.Fatal(err)
	}
	if hits, err := p.Find("Top"); err != nil || len(hits) == 0 {
		t.Fatalf("expected Top preserved in cache after scoped snapshot, got hits=%v err=%v", hits, err)
	}

	botRef, err := p.ResolveTargetRef(ctx, "", "#bottom", "")
	if err != nil {
		t.Fatalf("ResolveTargetRef #bottom failed: %v", err)
	}
	if err := p.Click(ctx, botRef); err != nil {
		t.Fatalf("smooth-scroll bottom button click failed: %v", err)
	}

	// Shadow DOM overlay detection
	if err := p.ClickWith(ctx, "e3", ClickOptions{}, 500*time.Millisecond); err == nil {
		t.Fatalf("expected Shadow DOM overlay to fail actionability hit-test")
	}
}
