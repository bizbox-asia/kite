package kite

import (
	"context"
	"encoding/json"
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
