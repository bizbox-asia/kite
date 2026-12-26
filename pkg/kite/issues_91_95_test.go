package kite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIssue91NestedRequiredStatsReturnedAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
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

	// 2. Strict validation error -> ClassifyError maps to ErrCodeSchemaMismatch
	_, strictErr := p.Extract(ctx, ExtractOptions{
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
	if ke := ClassifyError(strictErr); ke.Code != ErrCodeSchemaMismatch || ke.Retryable {
		t.Fatalf("ClassifyError(*ExtractValidationError) = %#v, want code=%s retryable=false", ke, ErrCodeSchemaMismatch)
	}

	// 3. Wait MinCount > 0 without Selector
	if wErr := p.Wait(ctx, WaitOptions{MinCount: 2}); wErr == nil || !strings.Contains(wErr.Error(), "selector") {
		t.Fatalf("expected Wait MinCount without Selector error, got %v", wErr)
	}
}

func TestExtractSameOriginAndCrossOriginFrame(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/frame", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Inner Frame</title>
<meta name="description" content="Frame Desc">
<script type="application/json">{"frameKey":"frameVal"}</script>
</head><body>
<a href="/local">Local</a>
<a href="https://example.com.evil.com/phish">Lookalike</a>
<form action="/f"><input name="q" value="1"></form>
<table><tr><th>Col</th></tr><tr><td>Val</td></tr></table>
</body></html>`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Main</title></head><body>
<iframe id="f1" src="/frame"></iframe>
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

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := p.Frames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var frameRef string
	for _, f := range frames {
		if f.Ref != "" && f.Ref != "main" {
			frameRef = f.Ref
			break
		}
	}
	if frameRef == "" {
		t.Fatalf("expected child frame ref, got %#v", frames)
	}

	// WithRefs + non-main Frame guard
	if _, err := p.Extract(ctx, ExtractOptions{Mode: "tables", Frame: frameRef, WithRefs: true}); err == nil {
		t.Fatal("expected error for WithRefs + non-main Frame")
	}

	// Frame consistency across metadata, links, forms, json, tables
	metaRes, err := p.Extract(ctx, ExtractOptions{Mode: "metadata", Frame: frameRef})
	if err != nil || metaRes.Metadata == nil || metaRes.Metadata.Title != "Inner Frame" {
		t.Fatalf("metadata in frame failed: err=%v res=%#v", err, metaRes.Metadata)
	}
	linksRes, err := p.Extract(ctx, ExtractOptions{Mode: "links", Frame: frameRef, SameOriginOnly: true})
	if err != nil {
		t.Fatalf("links in frame failed: %v", err)
	}
	if len(linksRes.Links) != 1 || !strings.HasSuffix(linksRes.Links[0].URL, "/local") {
		t.Fatalf("expected only same-origin /local link, got %#v", linksRes.Links)
	}
	formsRes, err := p.Extract(ctx, ExtractOptions{Mode: "forms", Frame: frameRef})
	if err != nil || len(formsRes.Forms) != 1 {
		t.Fatalf("forms in frame failed: err=%v forms=%#v", err, formsRes.Forms)
	}
	jsonRes, err := p.Extract(ctx, ExtractOptions{Mode: "json", Frame: frameRef})
	if err != nil || len(jsonRes.Embedded) != 1 {
		t.Fatalf("json in frame failed: err=%v embedded=%#v", err, jsonRes.Embedded)
	}
}

func TestExtractCacheInvalidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<table><tr><th>K</th></tr><tr><td id="cell">One</td></tr></table>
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
	opts := ExtractOptions{Mode: "tables"}
	r1, err := p.Extract(ctx, opts)
	if err != nil || r1.CacheHit {
		t.Fatalf("1st Extract: err=%v cacheHit=%v", err, r1.CacheHit)
	}
	r2, err := p.Extract(ctx, opts)
	if err != nil || !r2.CacheHit {
		t.Fatalf("expected CacheHit=true on 2nd Extract, err=%v cacheHit=%v", err, r2.CacheHit)
	}
	if _, err := p.Eval(ctx, `document.getElementById('cell').textContent = 'Two'`); err != nil {
		t.Fatal(err)
	}
	r3, err := p.Extract(ctx, opts)
	if err != nil || r3.CacheHit {
		t.Fatalf("expected CacheHit=false after DOM mutation, err=%v cacheHit=%v", err, r3.CacheHit)
	}
}

func TestReadStructuredSingleRoundtrip(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Page A</title></head><body><h1>A</h1><table><tr><th>C</th></tr><tr><td>1</td></tr></table><a rel="next" href="/b">Next</a></body></html>`))
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Page B</title></head><body><h1>B</h1></body></html>`))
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
	r1, err := p.ReadStructured(ctx, opts)
	if err != nil || r1.CacheHit || r1.Markdown == "" || r1.Metadata == nil || r1.Extract == nil || r1.Pagination == nil {
		t.Fatalf("ReadStructured 1 failed: err=%v res=%#v", err, r1)
	}
	r2, err := p.ReadStructured(ctx, opts)
	if err != nil || !r2.CacheHit {
		t.Fatalf("expected CacheHit=true on unchanged ReadStructured, err=%v cacheHit=%v", err, r2.CacheHit)
	}
	if err := p.Navigate(ctx, srv.URL+"/b"); err != nil {
		t.Fatal(err)
	}
	r3, err := p.ReadStructured(ctx, opts)
	if err != nil || r3.CacheHit || r3.Title != "Page B" {
		t.Fatalf("expected cache invalidation on URL change, err=%v cacheHit=%v title=%q", err, r3.CacheHit, r3.Title)
	}
}

func TestReadAndSnapshotNoExtraMutEval(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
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
	md1, err := p.Read(ctx)
	if err != nil || !strings.Contains(md1, "Hello") {
		t.Fatalf("Read 1 failed: err=%v md=%q", err, md1)
	}
	md2, err := p.Read(ctx)
	if err != nil || md2 != md1 {
		t.Fatalf("Read 2 cache mismatch: err=%v", err)
	}
	s1, err := p.Snapshot(ctx)
	if err != nil || s1.CacheHit {
		t.Fatalf("Snapshot 1 failed: err=%v cacheHit=%v", err, s1.CacheHit)
	}
	s2, err := p.Snapshot(ctx)
	if err != nil || !s2.CacheHit {
		t.Fatalf("expected Snapshot 2 CacheHit=true, err=%v cacheHit=%v", err, s2.CacheHit)
	}
}

func TestDetectPaginationVariants(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<nav aria-label="pagination">
  <a href="/p?page=1">1</a>
  <a href="/p?page=2">2</a>
  <a rel="next" href="/p?page=2">Next</a>
</nav></body></html>`))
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
	pg, err := p.Pagination(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(pg.NextURL, "/p?page=2") {
		t.Fatalf("expected NextURL ending with /p?page=2, got %#v", pg)
	}
}

func TestExtractPaginationStopsOnChallenge(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="row"><span class="n">One</span></div>
<a rel="next" href="/p2">Next</a>
</body></html>`))
	})
	mux.HandleFunc("/p2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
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
	if len(res.Items) != 1 || res.StoppedReason != "challenge_required" {
		t.Fatalf("expected 1 item and challenge_required stop reason, got items=%d reason=%q", len(res.Items), res.StoppedReason)
	}
}

func TestExtractPaginationAndDedupe(t *testing.T) {
	mux := http.NewServeMux()
	for i := 1; i <= 2; i++ {
		idx := i
		mux.HandleFunc(fmt.Sprintf("/p%d", idx), func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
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
		DedupeBy: []string{"name"},
	}, PaginationOptions{RelNext: true, MaxPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 3 || res.DedupedCount != 1 {
		t.Fatalf("expected 3 deduped items (1 dropped), got items=%d deduped=%d", len(res.Items), res.DedupedCount)
	}
}

func TestExtractEmptyContainerWarning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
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
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<meta property="article:published_time" content="2026-01-02T03:04:05Z">
<script type="application/ld+json">{"@type":"Article","headline":"News"}</script>
</head><body>
<div class="card"><h3>One</h3><span class="p">$10</span></div>
<div class="card"><h3>Two</h3><span class="p">$20</span></div>
<div class="card"><h3>Three</h3><span class="p">$30</span></div>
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
	if len(res.Metadata.JSONLD) != 1 {
		t.Fatalf("expected 1 JSON-LD block, got %d", len(res.Metadata.JSONLD))
	}
	if len(res.SuggestedSchemas) == 0 {
		t.Fatalf("expected SuggestedSchemas from repeated .card elements")
	}
}

func TestAutoExtractEcommerceAndArticle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<meta property="article:published_time" content="2026-05-01T10:00:00Z">
</head><body>
<h1>Super Gadget</h1>
<dl><dt>SKU</dt><dd>GAD-9000</dd><dt>Brand</dt><dd>Acme</dd></dl>
<span class="price">$49.99</span>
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
	mapped, err := p.AutoExtract(ctx, "title", "sku", "brand", "price", "published_at")
	if err != nil {
		t.Fatal(err)
	}
	if mapped["sku"].Value != "GAD-9000" {
		t.Fatalf("expected sku from KV harvest = GAD-9000, got %#v", mapped["sku"])
	}
	if mapped["brand"].Value != "Acme" {
		t.Fatalf("expected brand from KV harvest = Acme, got %#v", mapped["brand"])
	}
	if mapped["published_at"].Value != "2026-05-01T10:00:00Z" {
		t.Fatalf("expected published_at from article:published_time, got %#v", mapped["published_at"])
	}
}
