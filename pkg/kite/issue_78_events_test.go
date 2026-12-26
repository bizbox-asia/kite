package kite

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
