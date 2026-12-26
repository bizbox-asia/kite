package kite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestStopTraceAfterEarlyTracingCompleteAndHeapCap(t *testing.T) {
	conn := newMockCDPConn(t, nil)
	b := &Browser{conn: conn}
	if err := b.StartTrace(context.Background()); err != nil {
		t.Fatal(err)
	}
	b.collectTrace(json.RawMessage(`{"value":[{"name":"evt1"}]}`))
	b.finishTrace()
	data, err := b.StopTrace(context.Background())
	if err != nil {
		t.Fatalf("StopTrace after early finishTrace failed: %v", err)
	}
	if !strings.Contains(string(data), "evt1") {
		t.Fatalf("unexpected trace data: %s", string(data))
	}

	// Heap chunk byte cap
	pg := &Page{b: b, SessionID: "s1", heapOn: true}
	b.pages = map[string]*Page{"t1": pg}
	b.sessionTargets = map[string]string{"s1": "t1"}
	pg.heapBytes = maxHeapSnapshotBytes - 4
	raw, _ := json.Marshal(map[string]any{"chunk": "12345678"})
	b.collectHeapChunk("s1", raw)
	if !pg.heapTruncated {
		t.Fatalf("expected heapTruncated=true when exceeding maxHeapSnapshotBytes")
	}
}

func TestCheckCDPAcceptsHTTP(t *testing.T) {
	chk := checkCDP(context.Background(), "http://127.0.0.1:9222", 1, func(ctx context.Context, ep string) (*Browser, error) {
		return nil, ErrPageClosed
	})
	if strings.Contains(chk.Message, "must start with ws://") {
		t.Fatalf("checkCDP should accept http://, got %+v", chk)
	}
}
