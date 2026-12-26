package kite

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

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
