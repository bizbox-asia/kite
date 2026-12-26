package kite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	maxTraceBytes        = 128 << 20
	maxHeapSnapshotBytes = 128 << 20
)

// StartTrace begins a browser-wide performance trace. Categories are Chrome
// trace categories; empty uses Chrome's default set.
func (b *Browser) StartTrace(ctx context.Context, categories ...string) error {
	b.traceMu.Lock()
	if b.traceState == "running" {
		b.traceMu.Unlock()
		return errors.New("trace already running")
	}
	b.traceChunks = nil
	b.traceBytes = 0
	b.traceOverflow = false
	b.traceState = "running"
	b.traceDone = make(chan struct{})
	b.traceMu.Unlock()

	params := map[string]any{"transferMode": "ReportEvents"}
	if len(categories) > 0 {
		params["traceConfig"] = map[string]any{"includedCategories": categories}
	}
	if err := b.conn.Call(ctx, "", "Tracing.start", params, nil); err != nil {
		b.traceMu.Lock()
		b.traceState = ""
		b.traceDone = nil
		b.traceMu.Unlock()
		return err
	}
	return nil
}

// StopTrace ends the trace and returns the collected trace events as a JSON
// array. It always returns within the context deadline.
func (b *Browser) StopTrace(ctx context.Context) (json.RawMessage, error) {
	b.traceMu.Lock()
	state := b.traceState
	done := b.traceDone
	b.traceMu.Unlock()
	if state == "" || done == nil {
		return nil, errors.New("no trace running")
	}
	if state == "running" {
		if err := b.conn.Call(ctx, "", "Tracing.end", nil, nil); err != nil {
			return nil, err
		}
		select {
		case <-done:
		case <-ctx.Done():
			b.traceMu.Lock()
			b.traceChunks = nil
			b.traceBytes = 0
			b.traceState = ""
			b.traceDone = nil
			b.traceMu.Unlock()
			return nil, ctx.Err()
		}
	}
	b.traceMu.Lock()
	chunks := b.traceChunks
	overflow := b.traceOverflow
	b.traceChunks = nil
	b.traceBytes = 0
	b.traceOverflow = false
	b.traceState = ""
	b.traceDone = nil
	b.traceMu.Unlock()

	if overflow {
		return nil, fmt.Errorf("trace exceeded %d byte cap", maxTraceBytes)
	}
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i, c := range chunks {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.Write(c)
	}
	buf.WriteByte(']')
	return buf.Bytes(), nil
}

// collectTrace appends one Tracing.dataCollected chunk. It runs on the CDP
// read loop, so it only takes a short lock and never calls back into Call.
func (b *Browser) collectTrace(raw json.RawMessage) {
	var e struct {
		Value []json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return
	}
	const maxTraceChunks = 100_000
	b.traceMu.Lock()
	if b.traceState == "running" && !b.traceOverflow && len(b.traceChunks) < maxTraceChunks {
		rem := maxTraceChunks - len(b.traceChunks)
		if len(e.Value) > rem {
			e.Value = e.Value[:rem]
		}
		for _, item := range e.Value {
			if b.traceBytes+len(item) > maxTraceBytes {
				b.traceOverflow = true
				break
			}
			b.traceChunks = append(b.traceChunks, item)
			b.traceBytes += len(item)
		}
	}
	b.traceMu.Unlock()
}

// PerformanceMetrics enables Performance if needed and returns Chromium's
// Performance.getMetrics values keyed by metric name.
func (p *Page) PerformanceMetrics(ctx context.Context) (map[string]float64, error) {
	if err := p.b.conn.Call(ctx, p.SessionID, "Performance.enable", nil, nil); err != nil {
		return nil, err
	}
	var res struct {
		Metrics []struct {
			Name  string  `json:"name"`
			Value float64 `json:"value"`
		} `json:"metrics"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Performance.getMetrics", nil, &res); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(res.Metrics))
	for _, m := range res.Metrics {
		out[m.Name] = m.Value
	}
	return out, nil
}

// WebVitalsReport holds Core Web Vitals and navigation timing metrics. Unmeasured
// metrics have nil pointers and are listed in Unmeasured.
type WebVitalsReport struct {
	TTFB       *float64 `json:"ttfb_ms,omitempty"`
	FCP        *float64 `json:"fcp_ms,omitempty"`
	LCP        *float64 `json:"lcp_ms,omitempty"`
	CLS        *float64 `json:"cls,omitempty"`
	INP        *float64 `json:"inp_ms,omitempty"`
	Unmeasured []string `json:"unmeasured,omitempty"`
}

// WebVitals collects TTFB, FCP, LCP, CLS, and INP from the page's Performance
// timeline without fabricating 0 for unmeasured vitals.
func (p *Page) WebVitals(ctx context.Context) (WebVitalsReport, error) {
	v, err := p.evalMainReadOnly(ctx, `async () => {
		const out = { ttfb: null, fcp: null, lcp: null, cls: null, inp: null };
		try {
			const nav = performance.getEntriesByType('navigation');
			if (nav && nav.length > 0 && nav[0].responseStart >= 0) {
				out.ttfb = nav[0].responseStart;
			}
			for (const pe of performance.getEntriesByType('paint') || []) {
				if (pe.name === 'first-contentful-paint') out.fcp = pe.startTime;
			}
		} catch (_) {}
		const lcpEntries = [];
		const shiftEntries = [];
		const eventEntries = [];
		const observers = [];
		const observe = (type, opts) => {
			try {
				const obs = new PerformanceObserver((list) => {
					for (const e of list.getEntries()) collect(e);
				});
				obs.observe(Object.assign({ type, buffered: true }, opts || {}));
				observers.push(obs);
			} catch (_) {}
		};
		const collect = (e) => {
			if (!e) return;
			if (e.entryType === 'largest-contentful-paint') lcpEntries.push(e);
			else if (e.entryType === 'layout-shift') shiftEntries.push(e);
			else if (e.entryType === 'event' || e.entryType === 'first-input') eventEntries.push(e);
		};
		observe('largest-contentful-paint');
		observe('layout-shift');
		observe('event', { durationThreshold: 16 });
		observe('first-input');
		await new Promise((resolve) => {
			let done = false;
			const fin = () => { if (!done) { done = true; resolve(); } };
			setTimeout(fin, 150);
			if (typeof requestAnimationFrame === 'function') {
				requestAnimationFrame(() => setTimeout(fin, 50));
			} else {
				setTimeout(fin, 50);
			}
		});
		for (const obs of observers) {
			try {
				for (const e of obs.takeRecords()) collect(e);
				obs.disconnect();
			} catch (_) {}
		}
		if (lcpEntries.length > 0) {
			out.lcp = lcpEntries[lcpEntries.length - 1].startTime;
		}
		if (shiftEntries.length > 0) {
			let cls = 0;
			for (const s of shiftEntries) { if (!s.hadRecentInput) cls += s.value; }
			out.cls = cls;
		}
		if (eventEntries.length > 0) {
			let inp = null;
			for (const e of eventEntries) {
				if (typeof e.duration === 'number' && (inp === null || e.duration > inp)) inp = e.duration;
			}
			if (inp !== null) out.inp = inp;
		}
		return out;
	}`)
	if err != nil {
		return WebVitalsReport{}, err
	}
	var raw struct {
		TTFB *float64 `json:"ttfb"`
		FCP  *float64 `json:"fcp"`
		LCP  *float64 `json:"lcp"`
		CLS  *float64 `json:"cls"`
		INP  *float64 `json:"inp"`
	}
	if err := v.Unmarshal(&raw); err != nil {
		return WebVitalsReport{}, err
	}
	rep := WebVitalsReport{
		TTFB: raw.TTFB,
		FCP:  raw.FCP,
		LCP:  raw.LCP,
		CLS:  raw.CLS,
		INP:  raw.INP,
	}
	if rep.TTFB == nil {
		rep.Unmeasured = append(rep.Unmeasured, "TTFB")
	}
	if rep.FCP == nil {
		rep.Unmeasured = append(rep.Unmeasured, "FCP")
	}
	if rep.LCP == nil {
		rep.Unmeasured = append(rep.Unmeasured, "LCP")
	}
	if rep.CLS == nil {
		rep.Unmeasured = append(rep.Unmeasured, "CLS")
	}
	if rep.INP == nil {
		rep.Unmeasured = append(rep.Unmeasured, "INP")
	}
	return rep, nil
}

func (b *Browser) finishTrace() {
	b.traceMu.Lock()
	if b.traceState == "running" {
		b.traceState = "complete"
		if b.traceDone != nil {
			close(b.traceDone)
		}
	}
	b.traceMu.Unlock()
}

// LongTask is one trace event longer than 50 ms.
type LongTask struct {
	Name  string  `json:"name"`
	Cat   string  `json:"cat"`
	DurMs float64 `json:"durMs"`
}

// TraceInsight summarizes a performance trace.
type TraceInsight struct {
	EventCount int            `json:"eventCount"`
	ByCategory map[string]int `json:"byCategory"`
	// LongTasks are the slowest complete events over 50 ms (top 10).
	LongTasks []LongTask `json:"longTasks"`
	// ScriptingMs and RenderingMs are approximate totals (nested events are
	// summed independently, so treat them as relative indicators).
	ScriptingMs float64 `json:"scriptingMs"`
	RenderingMs float64 `json:"renderingMs"`
}

type traceEvent struct {
	Cat  string  `json:"cat"`
	Name string  `json:"name"`
	Ph   string  `json:"ph"`
	Dur  float64 `json:"dur"`
}

// AnalyzeTrace summarizes a trace JSON array: event counts per category, the
// longest tasks (> 50 ms) and approximate scripting/rendering time. It also
// accepts an exported document ({"traceEvents": [...]}).
func AnalyzeTrace(trace json.RawMessage) (TraceInsight, error) {
	var events []traceEvent
	if err := json.Unmarshal(trace, &events); err != nil {
		var doc struct {
			TraceEvents []traceEvent `json:"traceEvents"`
		}
		if err2 := json.Unmarshal(trace, &doc); err2 != nil || doc.TraceEvents == nil {
			return TraceInsight{}, fmt.Errorf("trace insight: %w", err)
		}
		events = doc.TraceEvents
	}
	insight := TraceInsight{EventCount: len(events), ByCategory: map[string]int{}}
	for _, e := range events {
		cat := e.Cat
		if i := strings.IndexByte(cat, ','); i >= 0 {
			cat = cat[:i]
		}
		if cat == "" {
			cat = "uncategorized"
		}
		insight.ByCategory[cat]++
		if e.Ph != "X" || e.Dur <= 0 {
			continue
		}
		switch e.Name {
		case "FunctionCall", "EvaluateScript", "v8.run":
			insight.ScriptingMs += e.Dur / 1000
		case "Layout", "UpdateLayoutTree", "Paint", "CompositeLayers", "PrePaint":
			insight.RenderingMs += e.Dur / 1000
		}
		if e.Dur > 50_000 {
			insight.LongTasks = append(insight.LongTasks, LongTask{Name: e.Name, Cat: e.Cat, DurMs: e.Dur / 1000})
		}
	}
	sort.Slice(insight.LongTasks, func(i, j int) bool { return insight.LongTasks[i].DurMs > insight.LongTasks[j].DurMs })
	if len(insight.LongTasks) > 10 {
		insight.LongTasks = insight.LongTasks[:10]
	}
	return insight, nil
}

// TraceMeta is descriptive metadata attached to an exported trace.
type TraceMeta struct {
	URL   string
	Title string
	Note  string
}

// TraceMetadata is the metadata section of an exported trace document.
type TraceMetadata struct {
	Source string `json:"source"`
	URL    string `json:"url,omitempty"`
	Title  string `json:"title,omitempty"`
	Note   string `json:"note,omitempty"`
	Date   string `json:"date,omitempty"`
}

// TraceExport is a DevTools-loadable trace document.
type TraceExport struct {
	TraceEvents     json.RawMessage `json:"traceEvents"`
	DisplayTimeUnit string          `json:"displayTimeUnit"`
	Metadata        TraceMetadata   `json:"metadata"`
}

// PackageTrace wraps a trace event array into a DevTools-loadable document
// ({"traceEvents": [...], "metadata": {...}}).
func PackageTrace(trace json.RawMessage, meta TraceMeta) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(trace)
	if len(trimmed) == 0 || trimmed[0] != '[' || !json.Valid(trimmed) {
		return nil, errors.New("package trace: expected a JSON array of trace events")
	}
	doc := TraceExport{
		TraceEvents:     trimmed,
		DisplayTimeUnit: "ms",
		Metadata: TraceMetadata{
			Source: "Kite",
			URL:    meta.URL,
			Title:  meta.Title,
			Note:   meta.Note,
			Date:   time.Now().UTC().Format(time.RFC3339),
		},
	}
	return json.Marshal(doc)
}

// heapCap returns the maximum heap snapshot size for this page. It is 128 MiB
// unless a test sets a smaller heapMaxBytes.
func (p *Page) heapCap() int {
	if p.heapMaxBytes > 0 {
		return p.heapMaxBytes
	}
	return maxHeapSnapshotBytes
}

// HeapSnapshot captures the JavaScript heap of the page as a V8 heap
// snapshot JSON document. It returns only when the snapshot is complete, the
// context ends, the connection drops, or the page closes.
func (p *Page) HeapSnapshot(ctx context.Context) (json.RawMessage, error) {
	if p.closed.Load() {
		return nil, ErrPageClosed
	}
	p.heapMu.Lock()
	if p.heapDone != nil {
		p.heapMu.Unlock()
		return nil, errors.New("heap snapshot already running")
	}
	p.heapOn = true
	p.heapChunks = nil
	p.heapBytes = 0
	p.heapTruncated = false
	done := make(chan struct{})
	p.heapDone = done
	p.heapMu.Unlock()

	reset := func() {
		p.heapMu.Lock()
		p.heapOn = false
		p.heapChunks = nil
		p.heapBytes = 0
		p.heapTruncated = false
		p.heapDone = nil
		p.heapMu.Unlock()
	}

	if err := p.b.conn.Call(ctx, p.SessionID, "HeapProfiler.enable", nil, nil); err != nil {
		reset()
		return nil, err
	}
	defer func() {
		dCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = p.b.conn.Call(dCtx, p.SessionID, "HeapProfiler.disable", nil, nil)
		cancel()
	}()
	if err := p.b.conn.Call(ctx, p.SessionID, "HeapProfiler.takeHeapSnapshot", map[string]any{"reportProgress": true}, nil); err != nil {
		reset()
		return nil, err
	}
	closedCh := p.closeSignal()
	select {
	case <-done:
	case <-ctx.Done():
		reset()
		return nil, ctx.Err()
	case <-p.b.conn.Done():
		reset()
		return nil, p.b.conn.Err()
	case <-closedCh:
		reset()
		return nil, ErrPageClosed
	}

	p.heapMu.Lock()
	chunks := p.heapChunks
	totalBytes := p.heapBytes
	truncated := p.heapTruncated
	p.heapChunks = nil
	p.heapBytes = 0
	p.heapTruncated = false
	p.heapOn = false
	p.heapDone = nil
	p.heapMu.Unlock()

	if truncated {
		return nil, fmt.Errorf("heap snapshot exceeded %d byte cap", p.heapCap())
	}
	var buf bytes.Buffer
	buf.Grow(totalBytes)
	for _, c := range chunks {
		buf.WriteString(c)
	}
	raw := buf.Bytes()
	if !json.Valid(raw) {
		return nil, fmt.Errorf("heap snapshot: invalid JSON (%d bytes)", len(raw))
	}
	return json.RawMessage(raw), nil
}

// collectHeapChunk appends one heap snapshot chunk. It runs on the CDP read
// loop and only takes a short lock.
func (b *Browser) collectHeapChunk(sessionID string, raw json.RawMessage) {
	var e struct {
		Chunk string `json:"chunk"`
	}
	if err := json.Unmarshal(raw, &e); err != nil || e.Chunk == "" {
		return
	}
	pg := b.pageForSession(sessionID)
	if pg == nil {
		return
	}
	pg.heapMu.Lock()
	if pg.heapOn && !pg.heapTruncated {
		if pg.heapBytes+len(e.Chunk) > pg.heapCap() {
			pg.heapTruncated = true
		} else {
			pg.heapChunks = append(pg.heapChunks, e.Chunk)
			pg.heapBytes += len(e.Chunk)
		}
	}
	pg.heapMu.Unlock()
}

// heapSnapshotProgress closes the wait channel once V8 reports the snapshot
// as finished.
func (b *Browser) heapSnapshotProgress(sessionID string, raw json.RawMessage) {
	var e struct {
		Finished bool `json:"finished"`
	}
	if err := json.Unmarshal(raw, &e); err != nil || !e.Finished {
		return
	}
	pg := b.pageForSession(sessionID)
	if pg == nil {
		return
	}
	pg.heapMu.Lock()
	if pg.heapDone != nil {
		close(pg.heapDone)
		pg.heapDone = nil
	}
	pg.heapMu.Unlock()
}
