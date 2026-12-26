package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNavigateReturnExtractRedactsSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<script type="application/json">{"apiKey":"sk-secret1234567890","token":"tok-abc"}</script>
</head><body>
<form action="/login"><input type="password" name="pw" value="hunter2"></form>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()

	nav := h.call(1, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode": "forms",
		},
	})
	if h.isError(nav) {
		t.Fatalf("navigate failed: %s", h.text(nav))
	}
	resMap, _ := nav["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	onLoad, _ := sc["on_load"].(map[string]any)
	forms, _ := onLoad["forms"].([]any)
	if len(forms) == 0 {
		t.Fatalf("expected forms in on_load, got %#v", onLoad)
	}
	form0, _ := forms[0].(map[string]any)
	fields, _ := form0["fields"].([]any)
	if len(fields) == 0 {
		t.Fatalf("expected fields in form, got %#v", form0)
	}
	f0, _ := fields[0].(map[string]any)
	if f0["value"] != "[redacted]" {
		t.Fatalf("expected password field redacted, got %#v", f0["value"])
	}
	if sc["redirected"] == true {
		t.Fatalf("expected redirected not true on same URL without trailing slash, got %#v", sc["redirected"])
	}
}

func TestNavigateReturnExtractSnakeCaseOptions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="card"><span class="t">A</span></div>
<div class="card"><span class="t">B</span></div>
<div class="card"><span class="t">C</span></div>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()

	nav := h.call(1, "navigate", map[string]any{
		"url":    srv.URL + "/",
		"return": "extract",
		"extract": map[string]any{
			"mode":        "schema",
			"selector":    ".card",
			"item_offset": 1,
			"limit":       1,
			"fields": map[string]any{
				"title": map[string]any{"selector": ".t"},
			},
		},
	})
	if h.isError(nav) {
		t.Fatalf("navigate failed: %s", h.text(nav))
	}
	resMap, _ := nav["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	onLoad, _ := sc["on_load"].(map[string]any)
	items, _ := onLoad["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 item after item_offset=1, limit=1, got %d (%#v)", len(items), items)
	}
	it0, _ := items[0].(map[string]any)
	if it0["title"] != "B" {
		t.Fatalf("expected title=B, got %#v", it0)
	}
}

func TestNavigateOnLoadErrorsAreReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><p>hi</p></body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()

	nav := h.call(1, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"fields": "invalid-not-an-object",
		},
	})
	if h.isError(nav) {
		t.Fatalf("navigate itself should succeed even on on_load_error, got %s", h.text(nav))
	}
	txt := h.text(nav)
	if !strings.Contains(txt, "on_load_error") {
		t.Fatalf("expected on_load_error in text, got %q", txt)
	}
	resMap, _ := nav["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc["on_load_error"] == nil || sc["on_load_error"] == "" {
		t.Fatalf("expected non-empty on_load_error in structuredContent, got %#v", sc)
	}
}

func TestExtractOutputSchemaValidationWarnAndStrict(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="row"><span class="name"></span><span class="price">10</span></div>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL})

	// 1. Non-strict: succeeds and attaches schemaViolations
	warnRes := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".row",
		"fields": map[string]any{
			"name":  map[string]any{"selector": ".name"},
			"price": map[string]any{"selector": ".price", "type": "number"},
		},
		"output_schema": map[string]any{
			"type":     "object",
			"required": []any{"name", "missing_field"},
			"properties": map[string]any{
				"name":          map[string]any{"type": "string", "minLength": 2},
				"missing_field": map[string]any{"type": "string"},
			},
		},
	})
	if h.isError(warnRes) {
		t.Fatalf("non-strict extract should not fail: %s", h.text(warnRes))
	}
	resMap, _ := warnRes["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	viols, _ := sc["schemaViolations"].([]any)
	if len(viols) < 2 {
		t.Fatalf("expected >=2 schemaViolations (missing_field + minLength), got %#v", sc["schemaViolations"])
	}

	// 2. Strict: fails with SCHEMA_MISMATCH
	strictRes := h.call(3, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".row",
		"fields": map[string]any{
			"name":  map[string]any{"selector": ".name"},
			"price": map[string]any{"selector": ".price", "type": "number"},
		},
		"output_schema": map[string]any{
			"type":     "object",
			"required": []any{"missing_field"},
		},
		"strict_schema": true,
	})
	if !h.isError(strictRes) {
		t.Fatalf("expected strict_schema error, got %#v", strictRes)
	}
}

func TestValidateJSONValueFormatsAndBounds(t *testing.T) {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"empty_ok", "missing_req"},
		"properties": map[string]any{
			"empty_ok": map[string]any{"type": "string"},
			"email":    map[string]any{"type": "string", "format": "email"},
			"count":    map[string]any{"type": "integer", "minimum": 1.0, "maximum": 5.0},
			"tags":     map[string]any{"type": "array", "minItems": 1.0},
		},
	}
	val := map[string]any{
		"empty_ok": "",
		"email":    "not-an-email",
		"count":    10.0,
		"tags":     []any{},
	}
	viols := validateJSONValue("root", schema, val)
	// Should NOT complain about empty_ok being missing; SHOULD complain about missing_req, email format, count max, tags minItems.
	var msgs []string
	for _, v := range viols {
		msgs = append(msgs, v.Path+":"+v.Rule)
	}
	joined := strings.Join(msgs, ",")
	if strings.Contains(joined, "empty_ok") {
		t.Fatalf("empty_ok present as empty string should satisfy required, got %v", msgs)
	}
	for _, want := range []string{"missing_req:required", "email:format", "count:maximum", "tags:minItems"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected violation %q in %v", want, msgs)
		}
	}
}

func TestExtractPaginationNextSelector(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="item"><span class="n">One</span></div>
<a class="next-btn" href="/p2">Next</a>
</body></html>`))
	})
	mux.HandleFunc("/p2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="item"><span class="n">Two</span></div>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": srv.URL + "/p1"})

	res := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".item",
		"fields": map[string]any{
			"name": map[string]any{"selector": ".n"},
		},
		"pagination": map[string]any{
			"next_selector": ".next-btn",
			"max_pages":     3,
		},
	})
	if h.isError(res) {
		t.Fatalf("next_selector pagination failed: %s", h.text(res))
	}
	resMap, _ := res["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	items, _ := sc["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 items across 2 pages via next_selector, got %d (%#v)", len(items), sc)
	}
}
