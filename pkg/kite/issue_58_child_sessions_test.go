package kite

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIssue58WorkerRunsWithoutRuntimeEvents(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>WorkerRF</title><script>
const w = new Worker('/worker.js');
</script>`)
	})
	mux.HandleFunc("/worker.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = fmt.Fprint(w, `fetch("/worker-rf-fetch").then(() => console.log("done"));`)
	})
	mux.HandleFunc("/worker-rf-fetch", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "ok")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	b, _ := newTestBrowser(t, WithRuntimeEvents(false))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := b.Page(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range b.Network() {
			if strings.Contains(e.URL, "/worker-rf-fetch") {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("worker without runtime events did not run/fetch: network=%+v", b.Network())
}

func TestIssue58WorkerAutoAttachCaptureAndAttribution(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Worker</title><script>
const w = new Worker('/worker.js');
</script>`)
	})
	mux.HandleFunc("/worker.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = fmt.Fprint(w, `console.log("worker-log"); fetch("/worker-fetch").then(r => r.text()).then(t => console.log("worker-fetch-done", t));`)
	})
	mux.HandleFunc("/worker-fetch", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprint(w, "worker-ok")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	type hit struct {
		TargetID  string
		SessionID string
		Text      string
	}
	deadline := time.Now().Add(5 * time.Second)
	var netHit, conHit *hit
	for time.Now().Before(deadline) {
		for _, e := range b.Network() {
			if strings.Contains(e.URL, "/worker-fetch") {
				netHit = &hit{TargetID: e.TargetID, SessionID: e.SessionID, Text: e.URL}
			}
		}
		for _, c := range b.Console() {
			if strings.Contains(c.Text, "worker-log") {
				conHit = &hit{TargetID: c.TargetID, SessionID: c.SessionID, Text: c.Text}
			}
		}
		if netHit != nil && conHit != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if netHit == nil || conHit == nil {
		t.Fatalf("worker auto-attach capture: network=%v console=%v (network=%+v console=%+v)", netHit != nil, conHit != nil, b.Network(), b.Console())
	}
	if netHit.TargetID != p.TargetID {
		t.Fatalf("worker network TargetID = %q, want parent page %q", netHit.TargetID, p.TargetID)
	}
	if conHit.TargetID != p.TargetID {
		t.Fatalf("worker console TargetID = %q, want parent page %q", conHit.TargetID, p.TargetID)
	}
	if netHit.SessionID == "" || netHit.SessionID == p.SessionID {
		t.Fatalf("worker network SessionID = %q, want an auto-attached child session different from page session %q", netHit.SessionID, p.SessionID)
	}
	if conHit.SessionID == "" || conHit.SessionID == p.SessionID {
		t.Fatalf("worker console SessionID = %q, want an auto-attached child session different from page session %q", conHit.SessionID, p.SessionID)
	}
}

func TestIssue58WorkerStealthOverridesPropagate(t *testing.T) {
	var (
		mu          sync.Mutex
		gotTrace    string
		gotTraceSet bool
	)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>WorkerStealth</title><script>
const w = new Worker('/worker.js');
</script>`)
	})
	mux.HandleFunc("/worker.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = fmt.Fprint(w, `console.log("worker-env", Intl.DateTimeFormat().resolvedOptions().timeZone, navigator.language, navigator.userAgent); fetch("/worker-fetch").then(r => r.text());`)
	})
	mux.HandleFunc("/worker-fetch", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotTrace = r.Header.Get("X-Kite-Trace")
		gotTraceSet = gotTrace != ""
		mu.Unlock()
		_, _ = fmt.Fprint(w, "ok")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	const wantUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	b, _ := newTestBrowser(t,
		WithTimezone("Asia/Tokyo"),
		WithLocale("ja-JP"),
		WithUserAgent(wantUA),
		WithExtraHeaders(map[string]string{"X-Kite-Trace": "worker-yes"}),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := b.Page(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	var envLine string
	for time.Now().Before(deadline) {
		for _, c := range b.Console() {
			if strings.Contains(c.Text, "worker-env") {
				envLine = c.Text
			}
		}
		mu.Lock()
		headerOK := gotTraceSet
		mu.Unlock()
		if envLine != "" && headerOK {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if envLine == "" {
		t.Fatalf("worker env console line not captured: %+v", b.Console())
	}
	for _, want := range []string{"Asia/Tokyo", "ja-JP", "Chrome/124.0.0.0"} {
		if !strings.Contains(envLine, want) {
			t.Errorf("worker env line %q missing %q", envLine, want)
		}
	}
	mu.Lock()
	trace := gotTrace
	mu.Unlock()
	if trace != "worker-yes" {
		t.Fatalf("worker fetch X-Kite-Trace = %q, want worker-yes", trace)
	}
}

func TestIssue58OOPIFAndPopupChildSessions(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oopif-fetch" {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = fmt.Fprint(w, "oopif-ok")
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>inner</title><script>console.log("oopif-log"); fetch("/oopif-fetch").then(r=>r.text());</script>`)
	}))
	defer inner.Close()
	_, innerPort, err := net.SplitHostPort(strings.TrimPrefix(inner.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	innerURL := "http://localhost:" + innerPort + "/child"

	outerMux := http.NewServeMux()
	outerMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, `<!doctype html><title>outer</title><body>
<iframe src="%s"></iframe>
<button id="open" onclick="window.__popup = window.open('/popup')">open</button></body>`, innerURL)
	})
	outerMux.HandleFunc("/popup", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>popup</title><script>console.log("popup-log"); fetch("/popup-fetch").then(r=>r.text());</script>`)
	})
	outerMux.HandleFunc("/popup-fetch", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprint(w, "popup-ok")
	})
	outer := httptest.NewServer(outerMux)
	defer outer.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, outer.URL)
	if err != nil {
		t.Fatal(err)
	}
	// Open the popup through a real click (user gesture).
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "open"`)
	if err := p.Click(ctx, ref); err != nil {
		t.Fatalf("click open: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	hasOOPIF, hasPopup := false, false
	for time.Now().Before(deadline) {
		for _, c := range b.Console() {
			if strings.Contains(c.Text, "oopif-log") {
				hasOOPIF = true
			}
		}
		if v, vErr := p.Eval(ctx, "String(window.__popup)"); vErr == nil && v.String() == "[object Window]" {
			pages, pErr := b.Pages(ctx)
			if pErr == nil {
				for _, pg := range pages {
					if pg.TargetID == p.TargetID {
						continue
					}
					title, tErr := pg.Eval(ctx, "document.title")
					if tErr == nil && title.String() == "popup" {
						hasPopup = true
					}
				}
			}
		}
		if hasOOPIF && hasPopup {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !hasOOPIF || !hasPopup {
		frames, _ := p.Frames(ctx)
		t.Fatalf("child capture: oopif=%v popup=%v console=%+v frames=%+v", hasOOPIF, hasPopup, b.Console(), frames)
	}
}
