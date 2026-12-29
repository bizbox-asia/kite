package kite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBrowserLivenessAndDisconnect(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if !b.Alive() {
		t.Fatal("new browser should be Alive()")
	}
	st := b.Status()
	if !st.Alive || !st.Managed {
		t.Fatalf("unexpected initial status: %+v", st)
	}
	if b.DisconnectErr() != nil {
		t.Fatalf("unexpected initial DisconnectErr: %v", b.DisconnectErr())
	}

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate abrupt browser crash/disconnect by closing the underlying transport.
	if err := b.conn.Close(); err != nil {
		t.Fatalf("conn close: %v", err)
	}

	select {
	case <-b.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Browser.Done() did not close after disconnect")
	}

	if b.Alive() {
		t.Fatal("Alive() = true after disconnect")
	}
	if b.DisconnectErr() == nil {
		t.Fatal("DisconnectErr() = nil after disconnect")
	}
	stAfter := b.Status()
	if stAfter.Alive || stAfter.DisconnectErr == "" {
		t.Fatalf("unexpected status after disconnect: %+v", stAfter)
	}

	callCtx, callCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer callCancel()
	if _, err := p.Eval(callCtx, "1+1"); err == nil {
		t.Fatal("Eval on disconnected browser should fail")
	}
}

func TestRuntimeFreeConsoleAndErrorCapture(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <h1>Runtime-Free Capture</h1>
		  <script>
		    console.log('rf-log', 123);
		    console.warn('rf-warn');
		    console.error('rf-error');
		    setTimeout(() => { throw new Error('rf-uncaught'); }, 10);
		    setTimeout(() => { Promise.reject(new Error('rf-rejected')); }, 20);
		  </script>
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

	if b.RuntimeEventsEnabled() {
		t.Fatal("expected RuntimeEventsEnabled() == false by default")
	}

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = Sleep(ctx, 150*time.Millisecond)
	if err := p.CollectConsoleAndErrors(ctx); err != nil {
		t.Fatalf("CollectConsoleAndErrors: %v", err)
	}

	console := b.Console()
	var sawLog, sawWarn, sawErr bool
	for _, entry := range console {
		if entry.Type == "log" && strings.Contains(entry.Text, "rf-log 123") {
			sawLog = true
		}
		if entry.Type == "warning" && strings.Contains(entry.Text, "rf-warn") {
			sawWarn = true
		}
		if entry.Type == "error" && strings.Contains(entry.Text, "rf-error") {
			sawErr = true
		}
	}
	if !sawLog || !sawWarn || !sawErr {
		t.Fatalf("missing runtime-free console entries (log=%v warn=%v err=%v): %+v", sawLog, sawWarn, sawErr, console)
	}

	errs := b.Errors()
	var sawUncaught, sawRejected bool
	for _, e := range errs {
		if strings.Contains(e.Text, "rf-uncaught") {
			sawUncaught = true
		}
		if strings.Contains(e.Text, "rf-rejected") {
			sawRejected = true
		}
	}
	if !sawUncaught || !sawRejected {
		t.Fatalf("missing runtime-free page errors (uncaught=%v rejected=%v): %+v", sawUncaught, sawRejected, errs)
	}

	// Ensure Runtime.enable leak is still absent.
	v, err := p.Eval(ctx, stealthProbe)
	if err != nil {
		t.Fatalf("stealthProbe err=%v", err)
	}
	var probe struct {
		C2 bool `json:"c2"`
	}
	if err := json.Unmarshal([]byte(v.String()), &probe); err != nil {
		t.Fatalf("unmarshal probe: %v", err)
	}
	if probe.C2 {
		t.Fatal("Runtime.enable leak detected (c2=true)")
	}
}

func TestDialogOneShotCASAndRouteListFields(t *testing.T) {
	b := &Browser{}
	b.SetDialogPolicy(DialogPolicy{Accept: true, DialogType: "alert", OneShot: true})

	var accepts atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.resolveDialogPolicy("alert").Accept {
				accepts.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := accepts.Load(); got != 1 {
		t.Fatalf("OneShot concurrent accepts = %d, want 1", got)
	}

	b.routes = []routeRule{{
		pattern: "https://example.com/*",
		resp:    RouteResponse{Action: "fulfill", Method: "POST", ResourceType: "Fetch", Status: 201},
	}}
	list := b.RouteList()
	if len(list) != 1 || list[0].Method != "POST" || list[0].ResourceType != "Fetch" {
		t.Fatalf("RouteList() = %+v, want Method=POST ResourceType=Fetch", list)
	}
}

func TestEventLogResetAllAndBodyBudget(t *testing.T) {
	log := NewEventLog()
	log.AddConsole(ConsoleEntry{Text: "hi"})
	log.AddError(PageError{Text: "err"})
	b := &Browser{log: log}
	b.recordDialogEvent("s1", "t1", json.RawMessage(`{"type":"alert","message":"yo"}`), DialogPolicy{})
	b.ResetAllEvents()
	if len(log.Console()) != 0 || len(log.Errors()) != 0 || len(b.Dialogs()) != 0 {
		t.Fatalf("ResetAllEvents did not clear all buffers")
	}

	// Body budget cap (16 MiB): inserting 20 x 1 MiB bodies should keep total <= 16 MiB
	big := strings.Repeat("a", 1024*1024)
	for i := 0; i < 20; i++ {
		id := string(rune('a'+i)) + "-req"
		log.UpsertRequest(NetworkEntry{
			ID:                id,
			URL:               "https://example.com/" + id,
			Method:            "GET",
			Body:              big,
			BodyCaptureStatus: "ok",
		})
	}
	totalBytes := 0
	for _, e := range log.Network() {
		totalBytes += len(e.Body)
	}
	if totalBytes > 16*1024*1024 {
		t.Fatalf("EventLog total body bytes = %d, want <= 16 MiB", totalBytes)
	}
}

func TestWithCaptureBodiesEagerCapture(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hello":"eager-body"}`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithCaptureBodies(4096))
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = p

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range b.Network() {
			if strings.Contains(e.Body, "eager-body") {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("expected eager body capture for text/json response, got %+v", b.Network())
}
