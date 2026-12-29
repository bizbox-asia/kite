package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/cdp"
)

func TestEventLogRing(t *testing.T) {
	l := NewEventLog()
	total := eventCap + 50
	for i := 0; i < total; i++ {
		l.UpsertRequest(NetworkEntry{ID: fmt.Sprint(i), Status: i})
	}

	got := l.Network()
	if len(got) != eventCap {
		t.Fatalf("len = %d, want %d", len(got), eventCap)
	}
	if got[0].ID != "50" {
		t.Fatalf("oldest = %s, want 50", got[0].ID)
	}
	if got[len(got)-1].ID != fmt.Sprint(total-1) {
		t.Fatalf("newest = %s, want %d", got[len(got)-1].ID, total-1)
	}
	for i := 0; i < len(got)-1; i++ {
		if got[i].Status+1 != got[i+1].Status {
			t.Fatalf("order broken at %d: %d then %d", i, got[i].Status, got[i+1].Status)
		}
	}

	if _, ok := l.NetworkByID("0"); ok {
		t.Fatal("evicted id 0 still present")
	}
	if e, ok := l.NetworkByID("60"); !ok || e.Status != 60 {
		t.Fatalf("id 60 = %+v ok=%v", e, ok)
	}
	l.UpsertRequest(NetworkEntry{ID: "60", URL: "https://example.com", SessionID: "s1", TargetID: "t1"})
	if e, _ := l.NetworkByID("60"); e.Status != 60 || e.URL != "https://example.com" || e.SessionID != "s1" || e.TargetID != "t1" {
		t.Fatalf("merge = %+v", e)
	}

	for i := 0; i < eventCap+10; i++ {
		l.AddConsole(ConsoleEntry{Text: fmt.Sprint(i)})
	}
	if c := l.Console(); len(c) != eventCap || c[len(c)-1].Text != fmt.Sprint(eventCap+9) {
		t.Fatalf("console len = %d", len(c))
	}
}

func TestInflightTracking(t *testing.T) {
	l := NewEventLog()
	l.TrackRequest("a")
	l.TrackRequest("a")
	l.TrackRequest("b")
	if got := l.Inflight(); got != 2 {
		t.Fatalf("inflight = %d, want 2", got)
	}
	l.FinishRequest("a")
	l.FinishRequest("a")
	if got := l.Inflight(); got != 1 {
		t.Fatalf("inflight = %d, want 1", got)
	}
	l.FinishRequest("b")
	if got := l.Inflight(); got != 0 {
		t.Fatalf("inflight = %d, want 0", got)
	}
}

func TestConsoleAndNetworkCapture(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/events")
	if err != nil {
		t.Fatal(err)
	}
	var console []ConsoleEntry
	var data *NetworkEntry
	for i := 0; i < 60; i++ {
		console = b.Console()
		for _, e := range b.Network() {
			if strings.Contains(e.URL, "/data") && e.Status == 200 {
				entry := e
				data = &entry
			}
		}
		if len(console) >= 2 && data != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(console) < 2 {
		t.Fatalf("console = %+v", console)
	}
	if !strings.Contains(console[0].Text, "hello") {
		t.Fatalf("first console = %+v", console[0])
	}
	if data == nil {
		t.Fatalf("no /data request with status 200: %+v", b.Network())
	}
	if got, ok := b.NetworkRequest(data.ID); !ok || got.Status != 200 {
		t.Fatalf("network by id = %+v ok=%v", got, ok)
	}
	for _, e := range console {
		if e.TargetID != p.TargetID || e.SessionID != p.SessionID {
			t.Fatalf("console attribution = %+v, page %s/%s", e, p.TargetID, p.SessionID)
		}
	}
	if data.TargetID != p.TargetID || data.SessionID != p.SessionID {
		t.Fatalf("network attribution = %+v, page %s/%s", data, p.TargetID, p.SessionID)
	}
	if len(data.RequestHeaders) == 0 || len(data.ResponseHeaders) == 0 {
		t.Fatalf("headers not captured: %+v", data)
	}
	if err := b.WaitNetworkIdle(ctx, 100*time.Millisecond, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	body, b64, err := b.NetworkRequestBody(ctx, data.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b64 || body != "payload" {
		t.Fatalf("body = %q base64=%v", body, b64)
	}
}

func TestPriorityEventsAndDropCounter(t *testing.T) {
	b := &Browser{
		events:         make(chan cdp.Event, 2),
		priorityEvents: make(chan cdp.Event, 4),
		stopEvents:     make(chan struct{}),
		log:            NewEventLog(),
	}
	defer close(b.stopEvents)

	// Fill the non-critical buffer without an active consumer and overflow it.
	for i := 0; i < 5; i++ {
		b.dispatchEvent(cdp.Event{Method: "Runtime.consoleAPICalled"})
	}
	if got := b.DroppedEvents(); got != 3 {
		t.Fatalf("DroppedEvents() = %d, want 3", got)
	}
	// Critical events must still enqueue into priorityEvents without dropping.
	b.dispatchEvent(cdp.Event{Method: "Page.javascriptDialogOpening"})
	b.dispatchEvent(cdp.Event{Method: "Fetch.requestPaused"})
	if len(b.priorityEvents) != 2 {
		t.Fatalf("priorityEvents len = %d, want 2", len(b.priorityEvents))
	}
	if got := b.DroppedEvents(); got != 3 {
		t.Fatalf("DroppedEvents() changed after critical events: %d", got)
	}
}

func sumNetworkBodyBytes(entries []NetworkEntry) int {
	total := 0
	for _, e := range entries {
		total += len(e.Body)
	}
	return total
}

func TestIssue70SinceFiltersWrappedRingAndTracksBodyBytes(t *testing.T) {
	l := NewEventLog()
	for i := 1; i <= eventCap+50; i++ {
		l.AddConsole(ConsoleEntry{Type: "log", Text: fmt.Sprintf("msg-%d", i)})
	}
	all := l.Console()
	if len(all) != eventCap {
		t.Fatalf("console len = %d, want %d", len(all), eventCap)
	}
	if all[len(all)-1].Text != fmt.Sprintf("msg-%d", eventCap+50) {
		t.Fatalf("last console text = %q", all[len(all)-1].Text)
	}
	cut := all[len(all)-10].Seq - 1
	got := l.ConsoleSince(cut)
	if len(got) != 10 {
		t.Fatalf("ConsoleSince len = %d, want 10", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i].Seq <= got[i-1].Seq {
			t.Fatalf("ConsoleSince not chronological: %+v", got)
		}
	}
	if len(l.ConsoleSince(0)) != eventCap {
		t.Fatalf("ConsoleSince(0) len = %d, want %d", len(l.ConsoleSince(0)), eventCap)
	}

	// bodyBytes accounting with eviction
	chunk := strings.Repeat("x", 3*1024*1024)
	for i := 0; i < 8; i++ {
		l.UpsertRequest(NetworkEntry{ID: fmt.Sprintf("r%d", i), URL: fmt.Sprintf("https://example.com/%d", i), Body: chunk})
	}
	net := l.Network()
	total := sumNetworkBodyBytes(net)
	if l.bodyBytes != total {
		t.Fatalf("bodyBytes = %d, want %d", l.bodyBytes, total)
	}
	if total > maxEventLogBodyBytes {
		t.Fatalf("network body total = %d, want <= %d", total, maxEventLogBodyBytes)
	}
	if total == 0 {
		t.Fatal("all bodies evicted, want some kept")
	}
	evicted := 0
	for _, e := range net {
		if e.BodyCaptureStatus == "evicted" {
			evicted++
		}
	}
	if evicted == 0 {
		t.Fatal("expected some evicted bodies")
	}

	// Upsert replacing a body updates bodyBytes
	lastID := net[len(net)-1].ID
	l.UpsertRequest(NetworkEntry{ID: lastID, Body: "small"})
	net = l.Network()
	total = sumNetworkBodyBytes(net)
	if l.bodyBytes != total {
		t.Fatalf("bodyBytes after update = %d, want %d", l.bodyBytes, total)
	}

	// NetworkSince filtering
	latest := l.LatestSeq()
	if got := l.NetworkSince(latest); len(got) != 0 {
		t.Fatalf("NetworkSince(latest) len = %d, want 0", len(got))
	}
	gotNet := l.NetworkSince(latest - 1)
	if len(gotNet) == 0 {
		t.Fatal("NetworkSince(latest-1) returned no entries")
	}
	for _, e := range gotNet {
		if e.Seq <= latest-1 {
			t.Fatalf("NetworkSince returned stale seq: %+v", e)
		}
	}

	l.Reset()
	if l.bodyBytes != 0 {
		t.Fatalf("bodyBytes after Reset = %d, want 0", l.bodyBytes)
	}
	if len(l.NetworkSince(0)) != 0 || len(l.ConsoleSince(0)) != 0 {
		t.Fatal("since queries not empty after Reset")
	}
}

func TestIssue70EventLogSinceConcurrent(t *testing.T) {
	l := NewEventLog()
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 300; i++ {
				l.AddConsole(ConsoleEntry{Type: "log", Text: fmt.Sprintf("g%d-%d", g, i)})
				l.UpsertRequest(NetworkEntry{ID: fmt.Sprintf("g%d-%d", g, i%17), URL: "https://example.com/", Body: strings.Repeat("x", 1024)})
				l.AddError(PageError{Text: "e"})
				l.AddDialog(DialogEvent{Type: "alert", Message: "m"})
				l.RecordWSFrame("", "", "sent", []byte(`{"requestId":"ws1","response":{"payloadData":"p"}}`))
				_ = l.ConsoleSince(int64(i))
				_ = l.NetworkSince(int64(i))
				_ = l.ErrorsSince(int64(i))
				_ = l.WebSocketsSince(int64(i))
				_ = l.DialogsSince(int64(i))
				_ = l.LatestSeq()
			}
		}(g)
	}
	wg.Wait()
	if total := sumNetworkBodyBytes(l.Network()); l.bodyBytes != total {
		t.Fatalf("bodyBytes = %d, want %d after concurrent updates", l.bodyBytes, total)
	}
}

func TestEventLogBodyBudgetIncremental(t *testing.T) {
	l := NewEventLog()
	big := strings.Repeat("a", 6*1024*1024)
	l.UpsertRequest(NetworkEntry{ID: "a", URL: "https://example.com/a", Body: big})
	l.UpsertRequest(NetworkEntry{ID: "b", URL: "https://example.com/b", Body: big})

	l.mu.Lock()
	before := l.bodyBytes
	l.mu.Unlock()
	if before != 2*len(big) {
		t.Fatalf("bodyBytes after 2 inserts = %d, want %d", before, 2*len(big))
	}

	// Updating an existing entry with the same body must not double count.
	l.UpsertRequest(NetworkEntry{ID: "b", Status: 200})
	l.mu.Lock()
	afterUpdate := l.bodyBytes
	l.mu.Unlock()
	if afterUpdate != before {
		t.Fatalf("bodyBytes after status update = %d, want %d", afterUpdate, before)
	}

	// Third entry pushes the total over the budget; the oldest bodies are evicted.
	l.UpsertRequest(NetworkEntry{ID: "c", URL: "https://example.com/c", Body: big})
	l.mu.Lock()
	now := l.bodyBytes
	l.mu.Unlock()
	if now > maxEventLogBodyBytes {
		t.Fatalf("bodyBytes = %d, want <= %d", now, maxEventLogBodyBytes)
	}
	if e, ok := l.NetworkByID("c"); !ok || len(e.Body) != len(big) {
		t.Fatalf("newest body was not preserved: ok=%v len=%d", ok, len(e.Body))
	}
	if e, ok := l.NetworkByID("a"); !ok || e.Body != "" || e.BodyCaptureStatus != "evicted" {
		t.Fatalf("oldest body not evicted: ok=%v bodyLen=%d status=%q", ok, len(e.Body), e.BodyCaptureStatus)
	}
	total := 0
	for _, e := range l.Network() {
		total += len(e.Body)
	}
	if total != now {
		t.Fatalf("incremental bodyBytes = %d, actual total = %d", now, total)
	}
}

func TestWaitForNetworkWakesImmediately(t *testing.T) {
	b := &Browser{log: NewEventLog()}
	p := &Page{b: b, SessionID: "sess-1"}
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := p.WaitForNetwork(context.Background(), NetworkMatchOptions{URLContains: "/wake"}, 3*time.Second)
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	signalAt := time.Now()
	b.log.UpsertRequest(NetworkEntry{ID: "r1", URL: "http://example.test/wake", Method: "GET", Status: 200, SessionID: "sess-1"})
	b.signalNetNotify()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("WaitForNetwork returned error: %v", err)
		}
		if elapsed := time.Since(signalAt); elapsed > 500*time.Millisecond {
			t.Fatalf("WaitForNetwork woke after %s, want immediate wake", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WaitForNetwork did not wake on notification")
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("WaitForNetwork took %s", elapsed)
	}
}

func TestWaitDownloadIgnoresPriorCompletedWhenUsingCursor(t *testing.T) {
	b := &Browser{downloads: map[string]*DownloadEntry{}, downloadDir: filepath.Join(t.TempDir(), "dl")}
	b.recordDownloadBegin("s1", json.RawMessage(`{"guid":"g1","url":"https://example.com/1.zip","suggestedFilename":"1.zip"}`))
	b.recordDownloadProgress(json.RawMessage(`{"guid":"g1","state":"completed","receivedBytes":1,"totalBytes":1}`))

	cursor := b.DownloadCursor()
	if cursor == 0 {
		t.Fatal("DownloadCursor = 0 after a completed download")
	}
	g1, ok := b.DownloadByGUID("g1")
	if !ok || g1.Seq != cursor {
		t.Fatalf("g1 = %+v, want Seq == cursor %d", g1, cursor)
	}

	// With the cursor, the prior completed download is ignored.
	tctx, tcancel := context.WithTimeout(context.Background(), time.Second)
	defer tcancel()
	if d, err := b.WaitDownload(tctx, 200*time.Millisecond, cursor); err == nil {
		t.Fatalf("WaitDownload with cursor returned prior download %+v", d)
	}

	// A new download completing after the cursor wakes the waiter immediately.
	go func() {
		time.Sleep(60 * time.Millisecond)
		b.recordDownloadBegin("s1", json.RawMessage(`{"guid":"g2","url":"https://example.com/2.zip","suggestedFilename":"2.zip"}`))
		b.recordDownloadProgress(json.RawMessage(`{"guid":"g2","state":"completed","receivedBytes":2,"totalBytes":2}`))
	}()
	start := time.Now()
	got, err := b.WaitDownload(context.Background(), 3*time.Second, cursor)
	if err != nil {
		t.Fatalf("WaitDownload after new download: %v", err)
	}
	if got.GUID != "g2" || got.Seq <= cursor {
		t.Fatalf("WaitDownload = %+v, want g2 with Seq > %d", got, cursor)
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("WaitDownload took %s, want prompt wake", elapsed)
	}

	// Session scoping filters downloads by CDP session.
	b.recordDownloadBegin("other-session", json.RawMessage(`{"guid":"g3","url":"https://example.com/3.zip","suggestedFilename":"3.zip"}`))
	b.recordDownloadProgress(json.RawMessage(`{"guid":"g3","state":"completed","receivedBytes":3,"totalBytes":3}`))
	if d, err := b.WaitDownloadForSession(context.Background(), "s1", 200*time.Millisecond, cursor); err != nil || d.GUID != "g2" {
		t.Fatalf("WaitDownloadForSession(s1) = %+v err=%v, want g2", d, err)
	}
	if d, err := b.WaitDownloadForSession(context.Background(), "other-session", 200*time.Millisecond, cursor); err != nil || d.GUID != "g3" {
		t.Fatalf("WaitDownloadForSession(other-session) = %+v err=%v, want g3", d, err)
	}
}

func TestEventLogSeqCursorAndReset(t *testing.T) {
	l := NewEventLog()
	l.UpsertRequest(NetworkEntry{ID: "r1", URL: "https://a.test"})
	l.AddConsole(ConsoleEntry{Type: "log", Text: "c1"})
	l.UpsertRequest(NetworkEntry{ID: "r2", URL: "https://b.test"})
	l.AddConsole(ConsoleEntry{Type: "warn", Text: "c2"})

	nets := l.Network()
	if len(nets) != 2 || nets[0].Seq <= 0 || nets[1].Seq <= nets[0].Seq {
		t.Fatalf("expected monotonic Seq on NetworkEntry, got %+v", nets)
	}
	sinceNet := l.NetworkSince(nets[0].Seq)
	if len(sinceNet) != 1 || sinceNet[0].ID != "r2" {
		t.Fatalf("NetworkSince(%d) = %+v", nets[0].Seq, sinceNet)
	}

	cons := l.Console()
	if len(cons) != 2 || cons[0].Seq <= 0 || cons[1].Seq <= cons[0].Seq {
		t.Fatalf("expected monotonic Seq on ConsoleEntry, got %+v", cons)
	}
	sinceCon := l.ConsoleSince(cons[0].Seq)
	if len(sinceCon) != 1 || sinceCon[0].Text != "c2" {
		t.Fatalf("ConsoleSince(%d) = %+v", cons[0].Seq, sinceCon)
	}

	l.Reset()
	if len(l.Network()) != 0 || len(l.Console()) != 0 {
		t.Fatalf("expected empty EventLog after Reset")
	}
}

func TestWebSocketCaptureRing(t *testing.T) {
	l := NewEventLog()
	l.RecordWSCreated("s1", "t1", json.RawMessage(`{"requestId":"ws1","url":"wss://echo.test/ws"}`))
	l.RecordWSFrame("s1", "t1", "sent", json.RawMessage(`{"requestId":"ws1","timestamp":10.5,"response":{"opcode":1,"payloadData":"hello"}}`))
	l.RecordWSFrame("s1", "t1", "received", json.RawMessage(`{"requestId":"ws1","timestamp":11.5,"response":{"opcode":1,"payloadData":"world"}}`))

	ws := l.WebSockets()
	if len(ws) != 2 {
		t.Fatalf("WebSockets len = %d, want 2", len(ws))
	}
	if ws[0].URL != "wss://echo.test/ws" || ws[0].Direction != "sent" || ws[0].Payload != "hello" {
		t.Fatalf("ws[0] = %+v", ws[0])
	}
	if ws[1].Direction != "received" || ws[1].Payload != "world" {
		t.Fatalf("ws[1] = %+v", ws[1])
	}
}

func TestRouteMethodResourceTypeAndBlockResources(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html>
			<img id="im" src="/pic.png">
			<script>
				window.runPost = () => fetch('/api', {method:'POST'}).then(r => r.text());
				window.runGet = () => fetch('/api', {method:'GET'}).then(r => r.text());
				window.runTracker = () => fetch('/tracker.js').then(() => 'ok').catch(() => 'blocked');
			</script>`)
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "real-"+r.Method)
	})
	mux.HandleFunc("/pic.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("png"))
	})
	mux.HandleFunc("/tracker.js", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "console.log('tracked')")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Mock only POST /api, let GET /api pass through; block images and *tracker*.
	if err := b.Route(ctx, "*/api*", RouteResponse{Method: "POST", Status: 200, Body: "mocked-post"}); err != nil {
		t.Fatal(err)
	}
	if err := b.BlockResources(ctx, ResourceBlockOptions{Types: []string{"image"}, URLs: []string{"*tracker*"}}); err != nil {
		t.Fatal(err)
	}

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Eval(ctx, `window.runPost()`); v.String() != "mocked-post" {
		t.Fatalf("POST /api = %q, want mocked-post", v.String())
	}
	if v, _ := p.Eval(ctx, `window.runGet()`); v.String() != "real-GET" {
		t.Fatalf("GET /api = %q, want real-GET", v.String())
	}
	if v, _ := p.Eval(ctx, `window.runTracker()`); v.String() != "blocked" {
		t.Fatalf("tracker = %q, want blocked", v.String())
	}
}
