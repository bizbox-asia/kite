package kite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIssue91NestedRequiredStatsReturnedAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="row"><span class="name">  Alpha  </span></div>
<div class="row"><span class="name">Beta</span><div class="sub"><span class="k">V1</span></div></div>
<div class="row"><span class="name">Gamma</span><div class="sub"><span class="k">V2</span></div></div>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Nested Required: true on empty slice/map + Stats.Returned after ItemOffset/Limit + Trim: false
	trimFalse := false
	res, err := p.Extract(ctx, ExtractOptions{
		Mode:       "schema",
		Selector:   ".row",
		ItemOffset: 1,
		Limit:      1,
		Fields: map[string]ExtractField{
			"name": {Selector: ".name", Trim: &trimFalse},
			"subs": {
				ItemSelector: ".sub",
				All:          true,
				Required:     true,
				Fields: map[string]ExtractField{
					"k": {Selector: ".k"},
				},
			},
		},
		ValidationMode: "warn",
	})
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}
	if res.Stats == nil {
		t.Fatalf("expected non-nil Stats")
	}
	if res.Stats.MissingRequired != 1 {
		t.Fatalf("expected MissingRequired=1 for empty nested slice, got %d", res.Stats.MissingRequired)
	}
	if res.Stats.Returned != 1 || len(res.Items) != 1 {
		t.Fatalf("expected Stats.Returned=1 and len(Items)=1, got Stats.Returned=%d len=%d", res.Stats.Returned, len(res.Items))
	}

	// Nested non-All Required on an empty sub-object must also report an issue.
	nestedRes, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".row",
		Fields: map[string]ExtractField{
			"variant": {
				ItemSelector: ".nope",
				Required:     true,
				Fields:       map[string]ExtractField{"x": {Selector: ".x"}},
			},
		},
		ValidationMode: "partial",
	})
	if err != nil {
		t.Fatal(err)
	}
	if nestedRes.Stats == nil || nestedRes.Stats.MissingRequired != 3 {
		t.Fatalf("expected nested non-All MissingRequired=3, got %#v", nestedRes.Stats)
	}

	// Verify Trim: false preserves whitespace on row 0
	rawRes, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".row",
		Limit:    1,
		Fields: map[string]ExtractField{
			"name": {Selector: ".name", Trim: &trimFalse},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := rawRes.Items[0]["name"].(string); !strings.HasPrefix(name, "  ") || !strings.HasSuffix(name, "  ") {
		t.Fatalf("expected Trim:false to preserve leading/trailing spaces, got %q", name)
	}

	// 2. Strict validation error -> ClassifyError maps to ErrCodeSchemaMismatch and keeps partial data.
	strictRes, strictErr := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".row",
		Fields: map[string]ExtractField{
			"subs": {ItemSelector: ".sub", All: true, Required: true, Fields: map[string]ExtractField{"k": {Selector: ".k"}}},
		},
		ValidationMode: "strict",
	})
	if strictErr == nil {
		t.Fatal("expected strict validation error")
	}
	var valErr *ExtractValidationError
	if !errors.As(strictErr, &valErr) {
		t.Fatalf("expected *ExtractValidationError, got %T", strictErr)
	}
	if len(strictRes.Issues) == 0 || len(strictRes.Items) == 0 {
		t.Fatalf("expected partial result with issues and items, got issues=%d items=%d", len(strictRes.Issues), len(strictRes.Items))
	}
	if !strings.Contains(strictErr.Error(), "subs") {
		t.Fatalf("expected error message to include failing field details, got %q", strictErr.Error())
	}
	if ke := ClassifyError(strictErr); ke.Code != ErrCodeSchemaMismatch || ke.Retryable {
		t.Fatalf("ClassifyError(*ExtractValidationError) = %#v, want code=%s retryable=false", ke, ErrCodeSchemaMismatch)
	}

	// 3. Wait MinCount > 0 without Selector
	if wErr := p.Wait(ctx, WaitOptions{MinCount: 2}); wErr == nil || !strings.Contains(wErr.Error(), "selector") {
		t.Fatalf("expected Wait MinCount without Selector error, got %v", wErr)
	}
}

func TestExtractSameOriginAndCrossOriginFrame(t *testing.T) {
	crossSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Cross Frame</title></head><body>
<script>window.__INITIAL_STATE__ = { cross: "yes" };</script>
<table><thead><tr><th>Col</th></tr></thead><tbody><tr><td>CrossOriginCell</td></tr></tbody></table>
</body></html>`))
	}))
	defer crossSrv.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/frame", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Inner Frame</title>
<meta name="description" content="Frame Desc">
<script type="application/json">{"frameKey":"frameVal"}</script>
<script>window.__INITIAL_STATE__ = { frame: "one" };</script>
</head><body>
<a href="/local">Local</a>
<a href="https://example.com.evil.com/phish">Lookalike</a>
<form action="/f"><input name="q" value="1"></form>
<table><tr><th>Col</th></tr><tr><td>Val</td></tr></table>
</body></html>`))
	})
	mux.HandleFunc("/frame2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Inner Frame 2</title><link rel="next" href="/frame2?page=3"></head><body><span class="t">second</span></body></html>`))
	})
	crossURL := strings.Replace(crossSrv.URL, "127.0.0.1", "localhost", 1)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Main</title></head><body>
<iframe id="f1" src="/frame"></iframe>
<iframe id="f2" src="` + crossURL + `"></iframe>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := p.Frames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var sameRef, crossRef string
	for _, f := range frames {
		if f.Ref == "" || f.Ref == "main" {
			continue
		}
		if f.SameOrigin && sameRef == "" {
			sameRef = f.Ref
		} else if !f.SameOrigin && crossRef == "" {
			crossRef = f.Ref
		}
	}
	if sameRef == "" || crossRef == "" {
		t.Fatalf("expected same-origin and cross-origin frame refs, got %#v", frames)
	}

	// WithRefs + non-main Frame guard
	if _, err := p.Extract(ctx, ExtractOptions{Mode: "tables", Frame: sameRef, WithRefs: true}); err == nil {
		t.Fatal("expected error for WithRefs + non-main Frame")
	}

	// Frame consistency across metadata, links, forms, json, tables
	metaRes, err := p.Extract(ctx, ExtractOptions{Mode: "metadata", Frame: sameRef})
	if err != nil || metaRes.Metadata == nil || metaRes.Metadata.Title != "Inner Frame" {
		t.Fatalf("metadata in frame failed: err=%v res=%#v", err, metaRes.Metadata)
	}
	linksRes, err := p.Extract(ctx, ExtractOptions{Mode: "links", Frame: sameRef, SameOriginOnly: true})
	if err != nil {
		t.Fatalf("links in frame failed: %v", err)
	}
	if len(linksRes.Links) != 1 || !strings.HasSuffix(linksRes.Links[0].URL, "/local") {
		t.Fatalf("expected only same-origin /local link, got %#v", linksRes.Links)
	}
	formsRes, err := p.Extract(ctx, ExtractOptions{Mode: "forms", Frame: sameRef})
	if err != nil || len(formsRes.Forms) != 1 {
		t.Fatalf("forms in frame failed: err=%v forms=%#v", err, formsRes.Forms)
	}

	// Embedded JSON in a same-origin frame must also see the frame's main-world globals.
	sameJSON, err := p.Extract(ctx, ExtractOptions{Mode: "json", Frame: sameRef})
	if err != nil || len(sameJSON.Embedded) < 2 {
		t.Fatalf("json in frame failed: err=%v embedded=%#v", err, sameJSON.Embedded)
	}
	foundWindowState := false
	for _, ed := range sameJSON.Embedded {
		if ed.Kind == "window_state" && ed.ID == "__INITIAL_STATE__" {
			foundWindowState = true
		}
	}
	if !foundWindowState {
		t.Fatalf("expected window_state from same-origin frame, got %#v", sameJSON.Embedded)
	}

	// Cross-origin (OOPIF) frame tables and window_state.
	crossTables, err := p.Extract(ctx, ExtractOptions{Mode: "tables", Frame: crossRef})
	if err != nil || len(crossTables.Tables) != 1 || crossTables.Tables[0].Rows[0][0] != "CrossOriginCell" {
		t.Fatalf("cross-origin tables failed: err=%v tables=%#v", err, crossTables.Tables)
	}
	crossJSON, err := p.Extract(ctx, ExtractOptions{Mode: "json", Frame: crossRef})
	if err != nil || len(crossJSON.Embedded) != 1 || crossJSON.Embedded[0].Kind != "window_state" {
		t.Fatalf("cross-origin window_state failed: err=%v embedded=%#v", err, crossJSON.Embedded)
	}

	// Auto mode with Frame must read metadata and tables from the frame.
	autoRes, err := p.Extract(ctx, ExtractOptions{Mode: "auto", Frame: sameRef})
	if err != nil || autoRes.Metadata == nil || autoRes.Metadata.Title != "Inner Frame" || len(autoRes.Tables) != 1 {
		t.Fatalf("auto in frame failed: err=%v metadata=%#v tables=%d", err, autoRes.Metadata, len(autoRes.Tables))
	}

	// Navigating the iframe must invalidate the cached frame execution world.
	if _, err := p.Eval(ctx, `document.getElementById('f1').src = '/frame2'`); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var afterMeta *PageMetadata
	for time.Now().Before(deadline) {
		r, rErr := p.Extract(ctx, ExtractOptions{Mode: "metadata", Frame: sameRef})
		if rErr == nil && r.Metadata != nil && r.Metadata.Title == "Inner Frame 2" {
			afterMeta = r.Metadata
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if afterMeta == nil {
		t.Fatalf("expected re-extraction from navigated iframe to see Inner Frame 2")
	}

	// Metadata + IncludePagination must also stay scoped to the frame.
	framePgRes, err := p.Extract(ctx, ExtractOptions{Mode: "metadata", Frame: sameRef, IncludePagination: true})
	if err != nil || framePgRes.Pagination == nil || !strings.HasSuffix(framePgRes.Pagination.NextURL, "/frame2?page=3") {
		t.Fatalf("expected pagination from frame, err=%v pagination=%#v", err, framePgRes.Pagination)
	}
}

func TestExtractCacheInvalidation(t *testing.T) {
	var loads atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := loads.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<!doctype html><html><body>
<table><thead><tr><th>K</th></tr></thead><tbody><tr><td id="cell">Load %d</td></tr></tbody></table>
</body></html>`, n)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	opts := ExtractOptions{Mode: "tables"}
	r1, err := p.Extract(ctx, opts)
	if err != nil || r1.CacheHit {
		t.Fatalf("1st Extract: err=%v cacheHit=%v", err, r1.CacheHit)
	}
	first := r1.Tables[0].Rows[0][0]
	r2, err := p.Extract(ctx, opts)
	if err != nil || !r2.CacheHit {
		t.Fatalf("expected CacheHit=true on 2nd Extract, err=%v cacheHit=%v", err, r2.CacheHit)
	}
	// Reload is a navigation: invalidateCache() must drop the Extract cache.
	if err := p.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	r3, err := p.Extract(ctx, opts)
	if err != nil || r3.CacheHit {
		t.Fatalf("expected CacheHit=false after Reload, err=%v cacheHit=%v", err, r3.CacheHit)
	}
	if got := r3.Tables[0].Rows[0][0]; got == first {
		t.Fatalf("expected fresh content after Reload, still %q", got)
	}
	if _, err := p.Eval(ctx, `document.getElementById('cell').textContent = 'Two'`); err != nil {
		t.Fatal(err)
	}
	r4, err := p.Extract(ctx, opts)
	if err != nil || r4.CacheHit {
		t.Fatalf("expected CacheHit=false after DOM mutation, err=%v cacheHit=%v", err, r4.CacheHit)
	}
	if got := r4.Tables[0].Rows[0][0]; got != "Two" {
		t.Fatalf("expected updated cell value Two, got %q", got)
	}
}

func TestReadStructuredSingleRoundtrip(t *testing.T) {
	var reloadLoads atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Page A</title></head><body><h1>A</h1><table><tr><th>C</th></tr><tr><td>1</td></tr></table><a rel="next" href="/b">Next</a></body></html>`))
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Page B</title></head><body><h1>B</h1></body></html>`))
	})
	mux.HandleFunc("/reload", func(w http.ResponseWriter, r *http.Request) {
		n := reloadLoads.Add(1)
		script := ""
		if n == 1 {
			script = `<script>setTimeout(() => location.reload(), 400)</script>`
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<!doctype html><html><head><title>Load %d</title></head><body><h1>Load %d</h1>%s</body></html>`, n, n, script)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL+"/a")
	if err != nil {
		t.Fatal(err)
	}
	opts := LoadOptions{
		IncludeMarkdown:   true,
		IncludeMetadata:   true,
		IncludeTables:     true,
		IncludePagination: true,
	}
	evalCallCount.Store(0)
	r1, err := p.ReadStructured(ctx, opts)
	if err != nil || r1.CacheHit || r1.Markdown == "" || r1.Metadata == nil || r1.Extract == nil || r1.Pagination == nil {
		t.Fatalf("ReadStructured 1 failed: err=%v res=%#v", err, r1)
	}
	if got := evalCallCount.Load(); got != 1 {
		t.Fatalf("expected ReadStructured to use 1 Runtime.evaluate roundtrip, got %d", got)
	}
	r2, err := p.ReadStructured(ctx, opts)
	if err != nil || !r2.CacheHit {
		t.Fatalf("expected CacheHit=true on unchanged ReadStructured, err=%v cacheHit=%v", err, r2.CacheHit)
	}
	// ReadStructured populated the Read cache so a following diff read reports no changes.
	if diff, dErr := p.Read(ctx, ReadOptions{Diff: true}); dErr != nil || diff != "" {
		t.Fatalf("expected empty diff after ReadStructured, diff=%q err=%v", diff, dErr)
	}
	// Read option validation matches Read for the single-roundtrip path.
	if _, badErr := p.ReadStructured(ctx, LoadOptions{IncludeMarkdown: true, Read: ReadOptions{Offset: -1}}); badErr == nil || !strings.Contains(badErr.Error(), "offset must be >= 0") {
		t.Fatalf("expected offset validation error, got %v", badErr)
	}
	if err := p.Navigate(ctx, srv.URL+"/b"); err != nil {
		t.Fatal(err)
	}
	r3, err := p.ReadStructured(ctx, opts)
	if err != nil || r3.CacheHit || r3.Title != "Page B" {
		t.Fatalf("expected cache invalidation on URL change, err=%v cacheHit=%v title=%q", err, r3.CacheHit, r3.Title)
	}

	// Page-initiated reload of the same URL must also invalidate the cache.
	if err := p.Navigate(ctx, srv.URL+"/reload"); err != nil {
		t.Fatal(err)
	}
	reloadOpts := LoadOptions{IncludeMarkdown: true, IncludeMetadata: true}
	rr1, err := p.ReadStructured(ctx, reloadOpts)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	rr2, err := p.ReadStructured(ctx, reloadOpts)
	if err != nil {
		t.Fatal(err)
	}
	if rr2.CacheHit {
		t.Fatalf("expected cache miss after page-initiated same-URL reload, got title=%q", rr2.Title)
	}
	if rr2.Title == rr1.Title {
		t.Fatalf("expected fresh title after reload, still %q", rr2.Title)
	}
}

func TestReadAndSnapshotNoExtraMutEval(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><h1>Hello</h1><button id="b">Click</button></body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	evalCallCount.Store(0)
	md1, err := p.Read(ctx)
	if err != nil || !strings.Contains(md1, "Hello") {
		t.Fatalf("Read 1 failed: err=%v md=%q", err, md1)
	}
	if got := evalCallCount.Load(); got != 1 {
		t.Fatalf("expected Read to use 1 Runtime.evaluate (inline mut), got %d", got)
	}
	md2, err := p.Read(ctx)
	if err != nil || md2 != md1 {
		t.Fatalf("Read 2 cache mismatch: err=%v", err)
	}
	evalCallCount.Store(0)
	s1, err := p.Snapshot(ctx)
	if err != nil || s1.CacheHit {
		t.Fatalf("Snapshot 1 failed: err=%v cacheHit=%v", err, s1.CacheHit)
	}
	if got := evalCallCount.Load(); got != 1 {
		t.Fatalf("expected Snapshot to use 1 Runtime.evaluate (inline mut), got %d", got)
	}
	s2, err := p.Snapshot(ctx)
	if err != nil || !s2.CacheHit {
		t.Fatalf("expected Snapshot 2 CacheHit=true, err=%v cacheHit=%v", err, s2.CacheHit)
	}
}

func TestDetectPaginationVariants(t *testing.T) {
	pages := map[string]string{
		"/rel":           `<a rel="next" href="/p2">Next</a>`,
		"/rel-link":      `<link rel="next" href="/p2">`,
		"/aria":          `<a aria-label="Next page" href="/aria2">›</a>`,
		"/aria-disabled": `<button aria-label="Next page" disabled>Next</button>`,
		"/numeric":       `<nav><a aria-current="page">2</a><a href="/p3">3</a></nav>`,
		"/vi":            `<a href="/vi2">Tiếp theo</a>`,
		"/es":            `<a href="/es2">Siguiente</a>`,
		"/jp":            `<a href="/jp2">次へ</a>`,
		"/load":          `<button>Xem thêm</button>`,
		"/summary":       `Showing 21–40 of 120 <a href="/p3">Next ›</a>`,
		"/pages":         `Page 2 of 5`,
		"/aria2":         `<p>Page 2</p>`,
	}
	mux := http.NewServeMux()
	for path, inner := range pages {
		body := inner
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"></head><body>` + body + `</body></html>`))
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL+"/rel")
	if err != nil {
		t.Fatal(err)
	}
	check := func(path string) PaginationInfo {
		t.Helper()
		if err := p.Navigate(ctx, srv.URL+path); err != nil {
			t.Fatal(err)
		}
		pg, err := p.Pagination(ctx)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return pg
	}

	pg := check("/rel-link")
	if pg.Pattern != "rel_next" || !pg.HasMore || !strings.HasSuffix(pg.NextURL, "/p2") || pg.NextRef != "" {
		t.Fatalf("link rel=next: %#v", pg)
	}
	pg = check("/rel")
	if pg.Pattern != "rel_next" || !pg.HasMore || !strings.HasSuffix(pg.NextURL, "/p2") || pg.NextRef == "" {
		t.Fatalf("anchor rel=next: %#v", pg)
	}
	pg = check("/aria")
	if pg.Pattern != "aria" || !pg.HasMore || !strings.HasSuffix(pg.NextURL, "/aria2") || pg.NextRef == "" {
		t.Fatalf("aria next: %#v", pg)
	}
	pg = check("/aria-disabled")
	if pg.HasMore || pg.Pattern != "disabled_end" || pg.NextRef != "" {
		t.Fatalf("aria disabled: %#v", pg)
	}
	pg = check("/numeric")
	if pg.Pattern != "numeric" || !pg.HasMore || pg.CurrentPage != 2 || !strings.HasSuffix(pg.NextURL, "/p3") || pg.NextRef == "" {
		t.Fatalf("numeric pager: %#v", pg)
	}
	for _, path := range []string{"/vi", "/es", "/jp"} {
		pg = check(path)
		if !pg.HasMore || pg.NextRef == "" {
			t.Fatalf("localized next %s: %#v", path, pg)
		}
	}
	pg = check("/load")
	if !pg.HasMore || pg.Pattern != "load_more" || pg.LoadMoreRef == "" || pg.LoadMoreText != "Xem thêm" {
		t.Fatalf("load more: %#v", pg)
	}
	pg = check("/summary")
	if !pg.HasMore || pg.TotalItems != 120 || !strings.HasSuffix(pg.NextURL, "/p3") || pg.NextRef == "" {
		t.Fatalf("summary: %#v", pg)
	}
	pg = check("/pages")
	if pg.CurrentPage != 2 || pg.TotalPages != 5 || pg.TotalItems != 0 {
		t.Fatalf("page-of summary: %#v", pg)
	}

	// NextRef must be bound in window.__kite_refs and clickable.
	pg = check("/aria")
	if err := p.Click(ctx, pg.NextRef); err != nil {
		t.Fatalf("click NextRef: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	gotURL := ""
	for time.Now().Before(deadline) {
		v, vErr := p.evalInternal(ctx, "location.href")
		if vErr == nil {
			gotURL = v.String()
			if strings.HasSuffix(gotURL, "/aria2") {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.HasSuffix(gotURL, "/aria2") {
		t.Fatalf("expected NextRef click to navigate to /aria2, got %q", gotURL)
	}
}

func TestExtractPaginationStopsOnChallenge(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="row"><span class="n">One</span></div>
<a rel="next" href="/p2">Next</a>
</body></html>`))
	})
	mux.HandleFunc("/p2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Just a moment...</title></head><body>
<div id="cf-challenge-running">Checking your browser</div>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL+"/p1")
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.ExtractPaginated(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".row",
		Fields:   map[string]ExtractField{"name": {Selector: ".n"}},
	}, PaginationOptions{RelNext: true, MaxPages: 5})
	if err != nil {
		t.Fatalf("ExtractPaginated failed: %v", err)
	}
	if len(res.Items) != 1 || res.StoppedReason != "challenge_required" || res.Challenge == nil {
		t.Fatalf("expected 1 item, challenge_required stop reason and challenge report, got items=%d reason=%q challenge=%#v", len(res.Items), res.StoppedReason, res.Challenge)
	}
}

func TestExtractPaginationAndDedupe(t *testing.T) {
	mux := http.NewServeMux()
	// /p1 -> /p2 with shared + unique items (rel=next + DedupeBy).
	for i := 1; i <= 2; i++ {
		idx := i
		mux.HandleFunc(fmt.Sprintf("/p%d", idx), func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			next := ""
			if idx == 1 {
				next = `<a rel="next" href="/p2">Next</a>`
			}
			_, _ = w.Write([]byte(fmt.Sprintf(`<!doctype html><html><body>
<div class="row"><span class="n">Shared</span></div>
<div class="row"><span class="n">Unique%d</span></div>
%s</body></html>`, idx, next)))
		})
	}
	// /cap/N for max_pages cap at 20.
	for i := 1; i <= 25; i++ {
		idx := i
		mux.HandleFunc(fmt.Sprintf("/cap/%d", idx), func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			next := ""
			if idx < 25 {
				next = fmt.Sprintf(`<a rel="next" href="/cap/%d">Next</a>`, idx+1)
			}
			_, _ = w.Write([]byte(fmt.Sprintf(`<!doctype html><html><body>
<div class="row"><span class="n">Item %d</span></div>%s</body></html>`, idx, next)))
		})
	}
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div class="row"><span class="n">Loop</span></div><a rel="next" href="/loop">Next</a></body></html>`))
	})
	mux.HandleFunc("/empty1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div class="row"><span class="n">Only</span></div><a rel="next" href="/empty2">Next</a></body></html>`))
	})
	mux.HandleFunc("/empty2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><p>no rows</p></body></html>`))
	})
	mux.HandleFunc("/same1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div class="row"><span class="n">Same</span></div><a rel="next" href="/same2">Next</a></body></html>`))
	})
	mux.HandleFunc("/same2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div class="row"><span class="n">Same</span></div></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL+"/p1")
	if err != nil {
		t.Fatal(err)
	}
	exOpts := func() ExtractOptions {
		return ExtractOptions{
			Mode:     "schema",
			Selector: ".row",
			Fields:   map[string]ExtractField{"name": {Selector: ".n"}},
		}
	}

	// 1. Cross-page DedupeBy.
	o := exOpts()
	o.DedupeBy = []string{"name"}
	res, err := p.ExtractPaginated(ctx, o, PaginationOptions{RelNext: true, MaxPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 3 || res.DedupedCount != 1 || res.PagesVisited != 2 {
		t.Fatalf("expected 3 deduped items (1 dropped) over 2 pages, got items=%d deduped=%d pages=%d", len(res.Items), res.DedupedCount, res.PagesVisited)
	}

	// 2. max_pages is capped at 20.
	if err := p.Navigate(ctx, srv.URL+"/cap/1"); err != nil {
		t.Fatal(err)
	}
	res, err = p.ExtractPaginated(ctx, exOpts(), PaginationOptions{RelNext: true, MaxPages: 50})
	if err != nil {
		t.Fatal(err)
	}
	if res.PagesVisited != 20 || len(res.Items) != 20 || res.StoppedReason != "max_pages" {
		t.Fatalf("expected max_pages cap at 20, got pages=%d items=%d reason=%q", res.PagesVisited, len(res.Items), res.StoppedReason)
	}

	// 3. stop_on_same_url loop detection.
	if err := p.Navigate(ctx, srv.URL+"/loop"); err != nil {
		t.Fatal(err)
	}
	res, err = p.ExtractPaginated(ctx, exOpts(), PaginationOptions{RelNext: true, MaxPages: 5})
	if err != nil {
		t.Fatal(err)
	}
	if res.StoppedReason != "duplicate_url" || res.PagesVisited != 1 {
		t.Fatalf("expected duplicate_url after 1 page, got reason=%q pages=%d", res.StoppedReason, res.PagesVisited)
	}

	// 4. stop_when_empty.
	if err := p.Navigate(ctx, srv.URL+"/empty1"); err != nil {
		t.Fatal(err)
	}
	res, err = p.ExtractPaginated(ctx, exOpts(), PaginationOptions{RelNext: true, MaxPages: 5})
	if err != nil {
		t.Fatal(err)
	}
	if res.StoppedReason != "empty_page" || res.PagesVisited != 2 || len(res.Items) != 1 {
		t.Fatalf("expected empty_page on page 2, got reason=%q pages=%d items=%d", res.StoppedReason, res.PagesVisited, len(res.Items))
	}

	// 5. stop_on_no_new_items using the full-item hash when DedupeBy is empty.
	if err := p.Navigate(ctx, srv.URL+"/same1"); err != nil {
		t.Fatal(err)
	}
	res, err = p.ExtractPaginated(ctx, exOpts(), PaginationOptions{RelNext: true, MaxPages: 5})
	if err != nil {
		t.Fatal(err)
	}
	if res.StoppedReason != "no_new_items" || res.PagesVisited != 2 {
		t.Fatalf("expected no_new_items after page 2, got reason=%q pages=%d", res.StoppedReason, res.PagesVisited)
	}
}

func TestExtractEmptyContainerWarning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div class="hid" style="display:none"><span class="t">X</span></div></body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	r1, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".missing",
		Fields:   map[string]ExtractField{"t": {Selector: ".t"}},
	})
	if err != nil || r1.Diagnostics == nil || len(r1.Diagnostics.Warnings) == 0 {
		t.Fatalf("expected empty container warning, got err=%v diag=%#v", err, r1.Diagnostics)
	}
	r2, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".hid",
		Fields:   map[string]ExtractField{"t": {Selector: ".t"}},
	})
	if err != nil || r2.Diagnostics == nil || len(r2.Diagnostics.Warnings) == 0 {
		t.Fatalf("expected hidden container warning, got err=%v diag=%#v", err, r2.Diagnostics)
	}
}

func TestExtractDiscoverMetadataJSONLDAndSuggestions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<meta property="article:published_time" content="2026-01-02T03:04:05Z">
<meta property="article:author" content="https://example.com/author">
<script type="application/ld+json">{"@type":"Article","headline":"News"}</script>
</head><body>
<div itemscope itemtype="https://schema.org/Product"><span itemprop="name">Thing</span></div>
<div class="card"><h3>One</h3><span class="p">$10</span></div>
<div class="card"><h3>Two</h3><span class="p">$20</span></div>
<div class="card"><h3>Three</h3><span class="p">$30</span></div>
<a href="/dup">One</a><a href="/dup">Two</a><a href="/other">Other</a>
<form action="/login"><input type="password" name="pw" value="hunter2"></form>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Extract(ctx, ExtractOptions{Mode: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Metadata == nil || res.Metadata.Meta["article:published_time"] != "2026-01-02T03:04:05Z" {
		t.Fatalf("expected article:published_time in Metadata.Meta, got %#v", res.Metadata)
	}
	if res.Metadata.PublishedAt != "2026-01-02T03:04:05Z" || res.Metadata.Author != "https://example.com/author" {
		t.Fatalf("expected PublishedAt/Author from property meta, got %#v", res.Metadata)
	}
	if len(res.Metadata.JSONLD) != 1 {
		t.Fatalf("expected 1 JSON-LD block, got %d", len(res.Metadata.JSONLD))
	}
	if len(res.Metadata.Microdata) != 1 {
		t.Fatalf("expected 1 microdata item, got %#v", res.Metadata.Microdata)
	}
	if len(res.SuggestedSchemas) == 0 {
		t.Fatalf("expected SuggestedSchemas from repeated .card elements")
	}
	dupCount := 0
	for _, l := range res.Links {
		if strings.HasSuffix(l.URL, "/dup") {
			dupCount++
		}
	}
	if dupCount != 1 {
		t.Fatalf("expected links to be deduplicated, got %d /dup links in %#v", dupCount, res.Links)
	}
	if len(res.Forms) != 1 || len(res.Forms[0].Fields) != 1 || res.Forms[0].Fields[0].Type != "password" {
		t.Fatalf("expected discovered form with password field, got %#v", res.Forms)
	}
}

func TestAutoExtractEcommerceAndArticle(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/product", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Super Gadget</title>
<script type="application/ld+json">{"@type":"Product","name":"Super Gadget","description":"A great gadget","sku":"GAD-9000","brand":{"name":"Acme"},"image":"/img/gadget.png","offers":{"price":"49.99","priceCurrency":"USD","availability":"https://schema.org/InStock"},"aggregateRating":{"ratingValue":"4.5","reviewCount":"123"}}</script>
</head><body>
<h1>Super Gadget</h1>
<dl><dt>SKU</dt><dd>GAD-9000</dd><dt>Brand</dt><dd>Acme</dd></dl>
<span class="price">$49.99</span>
</body></html>`))
	})
	mux.HandleFunc("/article", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>My Article</title>
<script type="application/ld+json">{"@type":"Article","headline":"My Article","description":"Article desc","author":{"name":"Alice"},"datePublished":"2026-05-01T10:00:00Z","dateModified":"2026-05-02T10:00:00Z","image":"/img/a.png"}</script>
<script type="application/ld+json">{"@type":"BreadcrumbList","itemListElement":[{"name":"Home"},{"name":"News"}]}</script>
</head><body><h1>My Article</h1></body></html>`))
	})
	mux.HandleFunc("/kv", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>KV Page</title></head><body>
<dl><dt>SKU</dt><dd>KV-100</dd><dt>Brand</dt><dd>KvBrand</dd></dl>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL+"/product")
	if err != nil {
		t.Fatal(err)
	}
	product, err := p.AutoExtract(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if product["title"].Value != "Super Gadget" || product["description"].Value != "A great gadget" {
		t.Fatalf("product title/description=%#v / %#v", product["title"], product["description"])
	}
	if product["sku"].Value != "GAD-9000" || product["brand"].Value != "Acme" {
		t.Fatalf("product sku/brand=%#v / %#v", product["sku"], product["brand"])
	}
	mv, ok := product["price"].Value.(MoneyValue)
	if !ok || mv.Amount != 49.99 || mv.Currency != "USD" {
		t.Fatalf("product price=%#v", product["price"])
	}
	if product["currency"].Value != "USD" || product["availability"].Value != "https://schema.org/InStock" {
		t.Fatalf("product currency/availability=%#v / %#v", product["currency"], product["availability"])
	}
	if product["rating"].Value != 4.5 || product["review_count"].Value != 123 {
		t.Fatalf("product rating/review_count=%#v / %#v", product["rating"], product["review_count"])
	}
	if product["image"].Value != srv.URL+"/img/gadget.png" {
		t.Fatalf("product image=%#v", product["image"])
	}

	if err := p.Navigate(ctx, srv.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	article, err := p.AutoExtract(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if article["title"].Value != "My Article" || article["author"].Value != "Alice" {
		t.Fatalf("article title/author=%#v / %#v", article["title"], article["author"])
	}
	if article["published_at"].Value != "2026-05-01T10:00:00Z" || article["modified_at"].Value != "2026-05-02T10:00:00Z" {
		t.Fatalf("article published/modified=%#v / %#v", article["published_at"], article["modified_at"])
	}
	if article["description"].Value != "Article desc" {
		t.Fatalf("article description=%#v", article["description"])
	}
	crumbs, ok := article["breadcrumbs"].Value.([]string)
	if !ok || len(crumbs) != 2 || crumbs[0] != "Home" || crumbs[1] != "News" {
		t.Fatalf("article breadcrumbs=%#v", article["breadcrumbs"])
	}

	// AutoExtract KV cascade must harvest <dl> pairs.
	if err := p.Navigate(ctx, srv.URL+"/kv"); err != nil {
		t.Fatal(err)
	}
	mapped, err := p.AutoExtract(ctx, "sku", "brand")
	if err != nil {
		t.Fatal(err)
	}
	if mapped["sku"].Value != "KV-100" || mapped["brand"].Value != "KvBrand" {
		t.Fatalf("expected KV harvest sku=KV-100 brand=KvBrand, got sku=%#v brand=%#v", mapped["sku"], mapped["brand"])
	}
}

func TestExtractEmbeddedAndNetworkJSON(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/products.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"products":[{"name":"API Shoe","token":"secret-tok"}]}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<script id="__NEXT_DATA__" type="application/json">{"props":{"title":"NextStore"}}</script>
<script type="application/json" id="app-state">{"page":"home"}</script>
</head><body>
<script>
window.__INITIAL_STATE__ = { user: "alice", apiKey: "secret-key" };
setTimeout(() => fetch('/api/products.json'), 50);
</script>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithCaptureBodies(64*1024))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		captured := false
		for _, ne := range b.Network() {
			if strings.Contains(ne.URL, "/api/products.json") && ne.Body != "" {
				captured = true
				break
			}
		}
		if captured {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("network body for /api/products.json was not captured: %#v", b.Network())
		}
		time.Sleep(50 * time.Millisecond)
	}

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:               "json",
		IncludeNetworkJSON: true,
		NetworkURLContains: "/api/products.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, ed := range res.Embedded {
		kinds[ed.Kind]++
	}
	for _, want := range []string{"next_data", "application_json", "window_state", "network_json"} {
		if kinds[want] == 0 {
			t.Fatalf("expected embedded kind %q, got %#v", want, res.Embedded)
		}
	}
	var winState *EmbeddedData
	for i := range res.Embedded {
		if res.Embedded[i].Kind == "window_state" {
			winState = &res.Embedded[i]
		}
	}
	data, _ := winState.Data.(map[string]any)
	if data["user"] != "alice" || data["apiKey"] != "secret-key" {
		t.Fatalf("unexpected window_state data: %#v", winState.Data)
	}

	filtered, err := p.Extract(ctx, ExtractOptions{
		Mode:               "json",
		IncludeNetworkJSON: true,
		NetworkURLContains: "/api/products.json",
		JSONPath:           "products[*].name",
	})
	if err != nil || len(filtered.Embedded) == 0 {
		t.Fatalf("jsonPath filter failed: err=%v embedded=%#v", err, filtered.Embedded)
	}
	names, _ := filtered.Embedded[0].Data.([]any)
	if len(names) != 1 || names[0] != "API Shoe" {
		t.Fatalf("expected JSONPath products[*].name = [API Shoe], got %#v", filtered.Embedded[0].Data)
	}
}

// Alias tests preserve the TDD names from #80-#87 (#95) where the behavior is
// covered by a consolidated test.

func TestExtractPageMetadata(t *testing.T) { TestExtractPageMetadataAndRichFrontmatter(t) }

func TestReadRichMetadataFrontmatter(t *testing.T) { TestExtractPageMetadataAndRichFrontmatter(t) }

func TestExtractTableNestedAndSpans(t *testing.T) { TestExtractTablesKVAutoCardsAndDiagnostics(t) }

func TestExtractKeyValueAndDL(t *testing.T) { TestExtractTablesKVAutoCardsAndDiagnostics(t) }

func TestExtractAutoDetectCards(t *testing.T) { TestExtractTablesKVAutoCardsAndDiagnostics(t) }

func TestExtractDiagnosticsMissFallbackAndHidden(t *testing.T) {
	TestExtractTablesKVAutoCardsAndDiagnostics(t)
}

func TestExtractNormalizeAndDedupe(t *testing.T) { TestExtractNormalizeDedupeAndValidation(t) }

func TestExtractValidationPartialAndStrict(t *testing.T) { TestExtractNormalizeDedupeAndValidation(t) }

func TestWaitMinCountAndJSONLD(t *testing.T) { TestWaitMinCountJSONLDShadowOOPIFAndEmbeddedJSON(t) }

func TestExtractShadowDOM(t *testing.T) { TestWaitMinCountJSONLDShadowOOPIFAndEmbeddedJSON(t) }
