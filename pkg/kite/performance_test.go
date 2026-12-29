package kite

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPerformanceTrace(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.StopTrace(ctx); err == nil {
		t.Fatal("stop without start should fail")
	}
	if err := b.StartTrace(ctx); err != nil {
		t.Fatal(err)
	}
	if err := b.StartTrace(ctx); err == nil {
		t.Fatal("double start should fail")
	}
	if _, err := p.Eval(ctx, `() => {
		for (let i = 0; i < 200; i++) document.body.appendChild(document.createElement('div'));
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	trace, err := b.StopTrace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(trace) || len(trace) < 100 {
		t.Fatalf("trace invalid or too small: %d bytes", len(trace))
	}
	var events []map[string]any
	if err := json.Unmarshal(trace, &events); err != nil {
		t.Fatal(err)
	}
	hasPh := false
	for _, e := range events {
		if _, ok := e["ph"]; ok {
			hasPh = true
			break
		}
	}
	if len(events) == 0 || !hasPh {
		t.Fatalf("trace has %d events, ph=%v", len(events), hasPh)
	}
	insight, err := AnalyzeTrace(trace)
	if err != nil {
		t.Fatal(err)
	}
	if insight.EventCount == 0 || len(insight.ByCategory) == 0 {
		t.Fatalf("insight = %+v", insight)
	}
}

func TestAnalyzeTrace(t *testing.T) {
	trace := json.RawMessage(`[
		{"cat":"devtools.timeline","name":"FunctionCall","ph":"X","ts":1000,"dur":60000},
		{"cat":"blink,devtools.timeline","name":"Layout","ph":"X","ts":2000,"dur":30000},
		{"cat":"v8","name":"v8.run","ph":"X","ts":3000,"dur":20000},
		{"cat":"devtools.timeline","name":"FunctionCall","ph":"X","ts":4000,"dur":10000},
		{"cat":"toplevel","name":"TracingStartedInBrowser","ph":"I","ts":0}
	]`)
	in, err := AnalyzeTrace(trace)
	if err != nil {
		t.Fatal(err)
	}
	if in.EventCount != 5 {
		t.Fatalf("event count = %d", in.EventCount)
	}
	if in.ByCategory["devtools.timeline"] != 2 || in.ByCategory["blink"] != 1 || in.ByCategory["v8"] != 1 || in.ByCategory["toplevel"] != 1 {
		t.Fatalf("categories = %+v", in.ByCategory)
	}
	if len(in.LongTasks) != 1 || in.LongTasks[0].Name != "FunctionCall" || in.LongTasks[0].DurMs != 60 {
		t.Fatalf("long tasks = %+v", in.LongTasks)
	}
	if in.ScriptingMs != 90 || in.RenderingMs != 30 {
		t.Fatalf("scripting=%v rendering=%v", in.ScriptingMs, in.RenderingMs)
	}
	if _, err := AnalyzeTrace(json.RawMessage(`{"nope":1}`)); err == nil {
		t.Fatal("non-array trace should fail")
	}
}

func TestPackageTrace(t *testing.T) {
	raw := json.RawMessage(`[{"cat":"v8","name":"v8.run","ph":"X","ts":1,"dur":2000}]`)
	pkg, err := PackageTrace(raw, TraceMeta{URL: "https://example.com", Title: "Example", Note: "n1"})
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(pkg) {
		t.Fatal("exported trace is not valid JSON")
	}
	var doc struct {
		TraceEvents     []map[string]any `json:"traceEvents"`
		DisplayTimeUnit string           `json:"displayTimeUnit"`
		Metadata        struct {
			Source string `json:"source"`
			URL    string `json:"url"`
			Title  string `json:"title"`
			Note   string `json:"note"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(pkg, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.TraceEvents) != 1 || doc.DisplayTimeUnit != "ms" {
		t.Fatalf("exported = %+v", doc)
	}
	if doc.Metadata.Source != "Kite" || doc.Metadata.URL != "https://example.com" || doc.Metadata.Title != "Example" || doc.Metadata.Note != "n1" {
		t.Fatalf("metadata = %+v", doc.Metadata)
	}
	// The exported document is still analyzable.
	in, err := AnalyzeTrace(pkg)
	if err != nil || in.EventCount != 1 || in.ScriptingMs != 2 {
		t.Fatalf("insight = %+v err=%v", in, err)
	}
	if _, err := PackageTrace(json.RawMessage(`{"nope":1}`), TraceMeta{}); err == nil {
		t.Fatal("non-array trace should fail")
	}
}

func TestHeapSnapshot(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	data, err := p.HeapSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) || len(data) < 1000 {
		t.Fatalf("heap snapshot invalid or too small: %d bytes", len(data))
	}
	var snap struct {
		Snapshot struct {
			Meta struct {
				NodeFields []string `json:"node_fields"`
			} `json:"meta"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Snapshot.Meta.NodeFields) == 0 {
		t.Fatal("heap snapshot missing node_fields")
	}
}

func TestHeapSnapshotByteCapAndDisconnect(t *testing.T) {
	t.Run("byte cap", func(t *testing.T) {
		conn := newEventMockCDP(t, func(send func(any), method string, n int) map[string]any {
			if method == "HeapProfiler.takeHeapSnapshot" {
				send(map[string]any{
					"method":    "HeapProfiler.addHeapSnapshotChunk",
					"sessionId": "s1",
					"params":    map[string]any{"chunk": "0123456789abcdef0123456789"},
				})
				send(map[string]any{
					"method":    "HeapProfiler.reportHeapSnapshotProgress",
					"sessionId": "s1",
					"params":    map[string]any{"finished": true},
				})
			}
			return map[string]any{}
		})
		b := newBrowser(conn)
		p := &Page{b: b, SessionID: "s1", heapMaxBytes: 16}
		b.pages["t1"] = p
		b.sessionTargets["s1"] = "t1"
		if _, err := p.HeapSnapshot(context.Background()); err == nil || !strings.Contains(err.Error(), "exceeded 16 byte cap") {
			t.Fatalf("HeapSnapshot err = %v, want byte cap error", err)
		}
	})

	t.Run("conn done", func(t *testing.T) {
		called := make(chan struct{}, 1)
		conn := newEventMockCDP(t, func(send func(any), method string, n int) map[string]any {
			if method == "HeapProfiler.takeHeapSnapshot" {
				select {
				case called <- struct{}{}:
				default:
				}
			}
			return map[string]any{}
		})
		b := newBrowser(conn)
		p := &Page{b: b, SessionID: "s1"}
		b.pages["t1"] = p
		b.sessionTargets["s1"] = "t1"
		errCh := make(chan error, 1)
		go func() {
			_, err := p.HeapSnapshot(context.Background())
			errCh <- err
		}()
		select {
		case <-called:
		case <-time.After(3 * time.Second):
			t.Fatal("takeHeapSnapshot was not called")
		}
		if err := b.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		select {
		case err := <-errCh:
			if err == nil {
				t.Fatal("HeapSnapshot should fail when the connection closes")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("HeapSnapshot did not abort on conn.Done()")
		}
	})

	t.Run("page closed", func(t *testing.T) {
		called := make(chan struct{}, 1)
		conn := newEventMockCDP(t, func(send func(any), method string, n int) map[string]any {
			if method == "HeapProfiler.takeHeapSnapshot" {
				select {
				case called <- struct{}{}:
				default:
				}
			}
			return map[string]any{}
		})
		b := newBrowser(conn)
		p := &Page{b: b, SessionID: "s1"}
		b.pages["t1"] = p
		b.sessionTargets["s1"] = "t1"
		errCh := make(chan error, 1)
		go func() {
			_, err := p.HeapSnapshot(context.Background())
			errCh <- err
		}()
		select {
		case <-called:
		case <-time.After(3 * time.Second):
			t.Fatal("takeHeapSnapshot was not called")
		}
		p.setClosed()
		select {
		case err := <-errCh:
			if !errors.Is(err, ErrPageClosed) {
				t.Fatalf("HeapSnapshot err = %v, want ErrPageClosed", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("HeapSnapshot did not abort on page close")
		}
	})
}

func TestStopTraceAfterEarlyTracingComplete(t *testing.T) {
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
