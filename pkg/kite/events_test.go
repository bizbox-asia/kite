package kite

import (
	"context"
	"fmt"
	"strings"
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
