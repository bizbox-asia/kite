package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestExtractNormalizeDedupeAndValidation(t *testing.T) {
	items := []map[string]any{
		{"title": "Alpha\u200b Item\u00a0", "url": "https://x.com/p/1#top", "price": 10.0, "status": "ok", "sku": "S1"},
		{"title": "Alpha Item", "url": "https://x.com/p/1/", "price": 10.0, "status": "ok", "sku": "S1"},
		{"title": "Beta", "url": "https://x.com/p/2", "price": -5.0, "status": "bad", "sku": ""},
	}
	fields := map[string]ExtractField{
		"sku":    {Required: true},
		"price":  {Min: ptrFloat(0)},
		"status": {Enum: []string{"ok", "pending"}},
	}
	out, issues, stats, err := postProcessExtractItems(items, fields, ExtractOptions{
		DedupeBy:       []string{"url"},
		ValidationMode: "partial",
	})
	if err != nil {
		t.Fatalf("partial mode unexpected err: %v", err)
	}
	if len(out) != 2 || stats.DroppedDuplicates != 1 || len(issues) != 3 {
		t.Fatalf("out=%d stats=%+v issues=%+v", len(out), stats, issues)
	}
	if out[0]["title"] != "Alpha Item" {
		t.Fatalf("title not normalized: %q", out[0]["title"])
	}

	_, _, _, err = postProcessExtractItems(items, fields, ExtractOptions{
		DedupeBy:       []string{"url"},
		ValidationMode: "strict",
		MinItems:       5,
	})
	var vErr *ExtractValidationError
	if !errors.As(err, &vErr) || len(vErr.Issues) < 4 {
		t.Fatalf("expected ExtractValidationError with >=4 issues, got %v", err)
	}
}

func ptrFloat(v float64) *float64 { return &v }

func TestExtractJSONPath(t *testing.T) {
	doc := map[string]any{
		"props": map[string]any{
			"pageProps": map[string]any{
				"items": []any{
					map[string]any{"name": "A", "price": 10},
					map[string]any{"name": "B", "price": 20},
				},
			},
		},
	}
	v, ok := extractJSONPath(doc, "props.pageProps.items[1].price")
	if !ok || v != 20 {
		t.Fatalf("extractJSONPath=%v ok=%v", v, ok)
	}
	all, ok := extractJSONPath(doc, "props.pageProps.items[*].name")
	if !ok {
		t.Fatalf("wildcard path failed")
	}
	arr, _ := all.([]any)
	if len(arr) != 2 || arr[0] != "A" || arr[1] != "B" {
		t.Fatalf("wildcard=%#v", all)
	}
}

func TestWaitMinCountJSONLDShadowOOPIFAndEmbeddedJSON(t *testing.T) {
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><table><thead><tr><th>Col</th></tr></thead><tbody><tr><td>CrossOriginCell</td></tr></tbody></table></body></html>`))
	}))
	defer srvB.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/products.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"products":[{"name":"API Shoe","token":"secret-tok"}]}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<script id="__NEXT_DATA__" type="application/json">{"props":{"title":"NextStore"}}</script>
</head><body>
<div id="host"></div>
<div id="list"></div>
<iframe id="child" src="` + srvB.URL + `"></iframe>
<script>
  window.__INITIAL_STATE__ = { user: "alice", apiKey: "secret-key" };
  const host = document.getElementById('host');
  const sr = host.attachShadow({ mode: 'open' });
  sr.innerHTML = '<div class="shadow-item"><span class="name">ShadowWidget</span></div>';
  setTimeout(() => {
    document.getElementById('list').innerHTML = '<div class="item">1</div><div class="item">2</div><div class="item">3</div>';
    const s = document.createElement('script');
    s.type = 'application/ld+json';
    s.textContent = '{"@type":"ItemList"}';
    document.head.appendChild(s);
    fetch('/api/products.json');
  }, 120);
</script></body></html>`))
	})
	srvA := httptest.NewServer(mux)
	defer srvA.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithCaptureBodies(64*1024))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srvA.URL)
	if err != nil {
		t.Fatal(err)
	}

	if err := p.Wait(ctx, WaitOptions{Selector: ".item", MinCount: 3, HasJSONLD: true, Timeout: 5 * time.Second}); err != nil {
		t.Fatalf("Wait MinCount+HasJSONLD failed: %v", err)
	}

	// Shadow DOM piercing
	shRes, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: "#host >>> .shadow-item",
		Fields:   map[string]ExtractField{"name": {Selector: ".name"}},
	})
	if err != nil || len(shRes.Items) != 1 || shRes.Items[0]["name"] != "ShadowWidget" {
		t.Fatalf("shadow extract err=%v items=%#v", err, shRes.Items)
	}

	// Cross-origin iframe extraction
	frRes, err := p.Extract(ctx, ExtractOptions{Mode: "tables", Frame: "f1"})
	if err != nil || len(frRes.Tables) != 1 || frRes.Tables[0].Rows[0][0] != "CrossOriginCell" {
		t.Fatalf("OOPIF extract err=%v tables=%+v", err, frRes.Tables)
	}

	// Embedded + Network JSON extraction
	jsRes, err := p.Extract(ctx, ExtractOptions{
		Mode:               "json",
		IncludeNetworkJSON: true,
		NetworkURLContains: "/api/products.json",
	})
	if err != nil || len(jsRes.Embedded) < 2 {
		t.Fatalf("json extract err=%v embedded=%+v", err, jsRes.Embedded)
	}
}
