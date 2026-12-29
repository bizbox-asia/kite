package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNavigateReturnExtractRedactsSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<script type="application/json">{"apiKey":"sk-secret1234567890","token":"tok-abc"}</script>
</head><body>
<script>window.__INITIAL_STATE__ = { apiKey: "sk-secret1234567890", token: "tok-abc" };</script>
<form action="/login"><input type="password" name="pw" value="hunter2"></form>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	getOnLoad := func(resp map[string]any) map[string]any {
		t.Helper()
		if h.isError(resp) {
			t.Fatalf("navigate failed: %s", h.text(resp))
		}
		resMap, _ := resp["result"].(map[string]any)
		sc, _ := resMap["structuredContent"].(map[string]any)
		onLoad, _ := sc["on_load"].(map[string]any)
		if onLoad == nil {
			t.Fatalf("expected on_load, got %#v", sc)
		}
		return onLoad
	}

	// Forms: password value is redacted by default.
	nav := h.call(1, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode": "forms",
		},
	})
	onLoad := getOnLoad(nav)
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
	resMap, _ := nav["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc["redirected"] == true {
		t.Fatalf("expected redirected not true on same URL without trailing slash, got %#v", sc["redirected"])
	}

	// Embedded JSON secrets are redacted too.
	jsonNav := h.call(2, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode": "json",
		},
	})
	jsonOnLoad := getOnLoad(jsonNav)
	embedded, _ := jsonOnLoad["embedded"].([]any)
	if len(embedded) < 2 {
		t.Fatalf("expected embedded JSON (script + window_state), got %#v", jsonOnLoad)
	}
	sawWindowState := false
	for _, rawEd := range embedded {
		ed, _ := rawEd.(map[string]any)
		data, _ := ed["data"].(map[string]any)
		if data["apiKey"] != "[redacted]" || data["token"] != "[redacted]" {
			t.Fatalf("expected embedded secrets redacted, got %#v", ed)
		}
		if ed["kind"] == "window_state" {
			sawWindowState = true
		}
	}
	if !sawWindowState {
		t.Fatalf("expected window_state in embedded JSON, got %#v", embedded)
	}

	// IncludeSecrets=true preserves raw values for both forms and embedded JSON.
	hSecret, _ := newHarnessWith(t, Options{OutputDir: t.TempDir(), IncludeSecrets: true})
	hSecret.initialize()
	secretNav := hSecret.call(1, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode": "forms",
		},
	})
	if hSecret.isError(secretNav) {
		t.Fatalf("secret navigate failed: %s", hSecret.text(secretNav))
	}
	secretResMap, _ := secretNav["result"].(map[string]any)
	secretSC, _ := secretResMap["structuredContent"].(map[string]any)
	secretOnLoad, _ := secretSC["on_load"].(map[string]any)
	secretForms, _ := secretOnLoad["forms"].([]any)
	secretForm0, _ := secretForms[0].(map[string]any)
	secretFields, _ := secretForm0["fields"].([]any)
	secretF0, _ := secretFields[0].(map[string]any)
	if secretF0["value"] != "hunter2" {
		t.Fatalf("expected IncludeSecrets=true to preserve password, got %#v", secretF0["value"])
	}
	secretJSONNav := hSecret.call(2, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode": "json",
		},
	})
	secretJSONResMap, _ := secretJSONNav["result"].(map[string]any)
	secretJSONSC, _ := secretJSONResMap["structuredContent"].(map[string]any)
	secretJSONOnLoad, _ := secretJSONSC["on_load"].(map[string]any)
	secretEmbedded, _ := secretJSONOnLoad["embedded"].([]any)
	preserved := 0
	for _, rawEd := range secretEmbedded {
		ed, _ := rawEd.(map[string]any)
		data, _ := ed["data"].(map[string]any)
		if data["apiKey"] == "sk-secret1234567890" {
			preserved++
		}
	}
	if preserved < 2 {
		t.Fatalf("expected IncludeSecrets=true to preserve embedded apiKey in all sources, got %#v", secretEmbedded)
	}
}

func TestNavigateReturnExtractSnakeCaseOptions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="card"><span class="t">A</span></div>
<div class="card"><span class="t">B</span></div>
<div class="card"><span class="t">A</span></div>
<div class="card"><span class="t">C</span></div>
<div class="card" style="display:none"><span class="t">Hidden</span></div>
<table><thead><tr><th>K</th></tr></thead><tbody><tr><td>V</td></tr></tbody></table>
<a href="/local">Local</a><a href="https://external.example/x">External</a>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	onLoadOf := func(resp map[string]any) map[string]any {
		t.Helper()
		if h.isError(resp) {
			t.Fatalf("navigate failed: %s", h.text(resp))
		}
		resMap, _ := resp["result"].(map[string]any)
		sc, _ := resMap["structuredContent"].(map[string]any)
		onLoad, _ := sc["on_load"].(map[string]any)
		if onLoad == nil {
			t.Fatalf("expected on_load, got %#v", sc)
		}
		return onLoad
	}

	// include_hidden + dedupe_by
	hid := h.call(1, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode":           "schema",
			"selector":       ".card",
			"include_hidden": true,
			"dedupe_by":      []any{"title"},
			"fields": map[string]any{
				"title": map[string]any{"selector": ".t"},
			},
		},
	})
	hidItems, _ := onLoadOf(hid)["items"].([]any)
	if len(hidItems) != 4 {
		t.Fatalf("expected 4 items (A, B, C, Hidden) after include_hidden+dedupe_by, got %d (%#v)", len(hidItems), hidItems)
	}
	hasHidden := false
	for _, it := range hidItems {
		m, _ := it.(map[string]any)
		if m["title"] == "Hidden" {
			hasHidden = true
		}
	}
	if !hasHidden {
		t.Fatalf("expected hidden card with include_hidden=true, got %#v", hidItems)
	}

	// item_offset + limit
	page := h.call(2, "navigate", map[string]any{
		"url":    srv.URL,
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
	items, _ := onLoadOf(page)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 item after item_offset=1, limit=1, got %d (%#v)", len(items), items)
	}
	if it0, _ := items[0].(map[string]any); it0["title"] != "B" {
		t.Fatalf("expected title=B, got %#v", it0)
	}

	// with_refs + ref field
	refs := h.call(3, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode":      "schema",
			"selector":  ".card",
			"with_refs": true,
			"limit":     1,
			"fields": map[string]any{
				"el": map[string]any{"selector": ".t", "ref": true},
			},
		},
	})
	refItems, _ := onLoadOf(refs)["items"].([]any)
	if len(refItems) != 1 {
		t.Fatalf("expected 1 ref item, got %#v", refItems)
	}
	refItem, _ := refItems[0].(map[string]any)
	if refStr, _ := refItem["el"].(string); !strings.HasPrefix(refStr, "e") {
		t.Fatalf("expected eN ref from with_refs, got %#v", refItem)
	}

	// table_format
	tbl := h.call(4, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode":         "tables",
			"table_format": "records",
		},
	})
	tables, _ := onLoadOf(tbl)["tables"].([]any)
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %#v", tables)
	}
	tbl0, _ := tables[0].(map[string]any)
	records, _ := tbl0["records"].([]any)
	if len(records) != 1 {
		t.Fatalf("expected records for table_format=records, got %#v", tbl0)
	}

	// same_origin_only
	links := h.call(5, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode":             "links",
			"same_origin_only": true,
		},
	})
	linkItems, _ := onLoadOf(links)["links"].([]any)
	if len(linkItems) != 1 {
		t.Fatalf("expected only same-origin link, got %#v", linkItems)
	}
	link0, _ := linkItems[0].(map[string]any)
	if u, _ := link0["url"].(string); !strings.HasSuffix(u, "/local") {
		t.Fatalf("expected /local link, got %#v", link0)
	}

	// validation_mode + min_items: error is reported via on_load_error.
	strict := h.call(6, "navigate", map[string]any{
		"url":    srv.URL,
		"return": "extract",
		"extract": map[string]any{
			"mode":            "schema",
			"selector":        ".card",
			"validation_mode": "strict",
			"min_items":       10,
			"fields": map[string]any{
				"title": map[string]any{"selector": ".t"},
			},
		},
	})
	if h.isError(strict) {
		t.Fatalf("navigate should stay successful with on_load_error: %s", h.text(strict))
	}
	strictResMap, _ := strict["result"].(map[string]any)
	strictSC, _ := strictResMap["structuredContent"].(map[string]any)
	if msg, _ := strictSC["on_load_error"].(string); !strings.Contains(msg, "expected at least 10 items") {
		t.Fatalf("expected on_load_error with validation details, got %#v", strictSC)
	}
}

func TestNavigateOnLoadErrorsAreReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><p>hi</p></body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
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

func TestNavigateReturnModesAndRedirectFinalURL(t *testing.T) {
	pageHTML := `<!doctype html><html><head><title>Page Title</title>
<meta name="description" content="Desc">
<link rel="next" href="/page2">
</head><body><h1>Heading</h1>
<table><thead><tr><th>A</th></tr></thead><tbody><tr><td>1</td></tr></tbody></table>
</body></html>`
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(pageHTML))
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(pageHTML))
	})
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/page", http.StatusFound)
	})
	mux.HandleFunc("/challenge", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Just a moment...</title></head><body><div class="cf-turnstile"></div></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	navCall := func(id int, url string, extra map[string]any) map[string]any {
		t.Helper()
		args := map[string]any{"url": url}
		for k, v := range extra {
			args[k] = v
		}
		resp := h.call(id, "navigate", args)
		if h.isError(resp) {
			t.Fatalf("navigate %s failed: %s", url, h.text(resp))
		}
		resMap, _ := resp["result"].(map[string]any)
		sc, _ := resMap["structuredContent"].(map[string]any)
		return sc
	}

	// return=none + URL normalization must not look like a redirect.
	sc := navCall(1, srv.URL, map[string]any{"return": "none"})
	if sc["final_url"] != srv.URL+"/" || sc["title"] != "Page Title" {
		t.Fatalf("normalization navigate: %#v", sc)
	}
	if sc["redirected"] == true {
		t.Fatalf("expected redirected=false for URL normalization, got %#v", sc["redirected"])
	}
	if sc["on_load"] != nil {
		t.Fatalf("expected no on_load for return=none, got %#v", sc["on_load"])
	}

	// Real redirect.
	sc = navCall(2, srv.URL+"/old", map[string]any{"return": "none"})
	if sc["redirected"] != true || sc["final_url"] != srv.URL+"/page" || sc["title"] != "Page Title" {
		t.Fatalf("redirect navigate: %#v", sc)
	}

	// return=metadata
	sc = navCall(3, srv.URL+"/page", map[string]any{"return": "metadata"})
	meta, _ := sc["on_load"].(map[string]any)
	if meta["title"] != "Page Title" || meta["url"] != srv.URL+"/page" {
		t.Fatalf("return=metadata: %#v", sc)
	}

	// return=read
	sc = navCall(4, srv.URL+"/page", map[string]any{"return": "read"})
	if md, _ := sc["on_load"].(string); !strings.Contains(md, "Heading") {
		t.Fatalf("return=read: %#v", sc)
	}

	// return=snapshot
	sc = navCall(5, srv.URL+"/page", map[string]any{"return": "snapshot"})
	if snap, _ := sc["on_load"].(string); !strings.Contains(snap, "Heading") {
		t.Fatalf("return=snapshot: %#v", sc)
	}

	// return=extract
	sc = navCall(6, srv.URL+"/page", map[string]any{"return": "extract", "extract": map[string]any{"mode": "tables"}})
	ex, _ := sc["on_load"].(map[string]any)
	if tables, _ := ex["tables"].([]any); len(tables) != 1 {
		t.Fatalf("return=extract: %#v", sc)
	}

	// return=auto
	sc = navCall(7, srv.URL+"/page", map[string]any{"return": "auto"})
	auto, _ := sc["on_load"].(map[string]any)
	if auto["metadata"] == nil || auto["extract"] == nil || auto["pagination"] == nil {
		t.Fatalf("return=auto: %#v", sc)
	}

	// human_handoff_required skips on_load.
	sc = navCall(8, srv.URL+"/challenge", map[string]any{"return": "read"})
	if sc["human_handoff_required"] != true {
		t.Fatalf("expected human_handoff_required=true, got %#v", sc)
	}
	if sc["on_load"] != nil {
		t.Fatalf("expected on_load to be skipped during human handoff, got %#v", sc["on_load"])
	}

	// URL normalization helper: default ports compare equal, real paths differ.
	if !sameNormalizedURL("http://example.com:80/a", "http://example.com/a") {
		t.Fatalf("expected default http port to normalize")
	}
	if !sameNormalizedURL("https://example.com:443/a", "https://example.com/a") {
		t.Fatalf("expected default https port to normalize")
	}
	if sameNormalizedURL("http://example.com/a", "http://example.com/b") {
		t.Fatalf("expected different paths not to normalize equal")
	}
}

func TestExtractOutputSchemaValidationWarnAndStrict(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/many", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		rows := ""
		for i := 0; i < 40; i++ {
			rows += `<div class="row"><span class="name">A fairly long product name that makes the JSON output exceed one kilobyte easily</span></div>`
		}
		_, _ = w.Write([]byte(`<!doctype html><html><body>` + rows + `</body></html>`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="row"><span class="name"></span><span class="price">10</span></div>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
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

	// 1b. Non-strict + save_to must still report schemaViolations.
	saveRes := h.call(3, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".row",
		"fields": map[string]any{
			"name": map[string]any{"selector": ".name"},
		},
		"output_schema": map[string]any{
			"type":     "object",
			"required": []any{"missing_field"},
		},
		"save_to": "schema-violations.json",
	})
	if h.isError(saveRes) {
		t.Fatalf("non-strict save_to extract should not fail: %s", h.text(saveRes))
	}
	saveMap, _ := saveRes["result"].(map[string]any)
	saveSC, _ := saveMap["structuredContent"].(map[string]any)
	if sv, _ := saveSC["schemaViolations"].([]any); len(sv) == 0 {
		t.Fatalf("expected schemaViolations when save_to is used, got %#v", saveSC)
	}

	// 1c. JSON-encoded string output_schema is honored.
	strRes := h.call(4, "extract", map[string]any{
		"mode":          "schema",
		"selector":      ".row",
		"fields":        map[string]any{"name": map[string]any{"selector": ".name"}},
		"output_schema": `{"type":"object","required":["missing_field"]}`,
	})
	if h.isError(strRes) {
		t.Fatalf("JSON-string output_schema should work: %s", h.text(strRes))
	}
	strMap, _ := strRes["result"].(map[string]any)
	strSC, _ := strMap["structuredContent"].(map[string]any)
	if sv, _ := strSC["schemaViolations"].([]any); len(sv) == 0 {
		t.Fatalf("expected schemaViolations from JSON-encoded output_schema, got %#v", strSC)
	}

	// 1d. Non-strict + auto-save (output exceeds max_inline) must also report schemaViolations.
	h.call(5, "navigate", map[string]any{"url": srv.URL + "/many"})
	autoRes := h.call(6, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".row",
		"fields":   map[string]any{"name": map[string]any{"selector": ".name"}},
		"output_schema": map[string]any{
			"type":     "object",
			"required": []any{"missing_field"},
		},
		"max_inline": 1024,
	})
	if h.isError(autoRes) {
		t.Fatalf("non-strict auto-save extract should not fail: %s", h.text(autoRes))
	}
	autoMap, _ := autoRes["result"].(map[string]any)
	autoSC, _ := autoMap["structuredContent"].(map[string]any)
	if autoSC["truncated"] != true {
		t.Fatalf("expected auto-save truncated=true, got %#v", autoSC)
	}
	if sv, _ := autoSC["schemaViolations"].([]any); len(sv) == 0 {
		t.Fatalf("expected schemaViolations when output is auto-saved, got %#v", autoSC)
	}

	// 2. Strict: fails with SCHEMA_MISMATCH
	strictRes := h.call(7, "extract", map[string]any{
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
	strictMap, _ := strictRes["result"].(map[string]any)
	strictSC, _ := strictMap["structuredContent"].(map[string]any)
	if strictSC["code"] != "schema_mismatch" {
		t.Fatalf("expected schema_mismatch code, got %#v", strictSC)
	}
	if sv, _ := strictSC["violations"].([]any); len(sv) == 0 {
		t.Fatalf("expected violations in strict error, got %#v", strictSC)
	}

	// 3. Strict field validation: schema_mismatch code + issue details in structuredContent.
	h.call(8, "navigate", map[string]any{"url": srv.URL})
	valErrRes := h.call(9, "extract", map[string]any{
		"mode":            "schema",
		"selector":        ".row",
		"fields":          map[string]any{"name": map[string]any{"selector": ".name"}},
		"validation_mode": "strict",
		"min_items":       10,
	})
	if !h.isError(valErrRes) {
		t.Fatalf("expected strict validation error, got %#v", valErrRes)
	}
	valErrMap, _ := valErrRes["result"].(map[string]any)
	valErrSC, _ := valErrMap["structuredContent"].(map[string]any)
	if valErrSC["code"] != "schema_mismatch" {
		t.Fatalf("expected schema_mismatch code for validation error, got %#v", valErrSC)
	}
	if issues, _ := valErrSC["issues"].([]any); len(issues) == 0 {
		t.Fatalf("expected issues in strict validation error, got %#v", valErrSC)
	}
}

func TestValidateJSONValueFormatsAndBounds(t *testing.T) {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"empty_ok", "missing_req"},
		"properties": map[string]any{
			"empty_ok": map[string]any{"type": "string"},
			"email":    map[string]any{"type": "string", "format": "email"},
			"uri":      map[string]any{"type": "string", "format": "uri"},
			"dt":       map[string]any{"type": "string", "format": "date-time"},
			"code":     map[string]any{"type": "string", "minLength": 3.0, "maxLength": 5.0, "pattern": "^[A-Z]+$"},
			"score":    map[string]any{"type": "number", "minimum": 1.0, "maximum": 5.0},
			"count":    map[string]any{"type": "integer", "minimum": 1.0, "maximum": 5.0},
			"tags":     map[string]any{"type": "array", "minItems": 1.0, "maxItems": 2.0, "items": map[string]any{"type": "string"}},
			"status":   map[string]any{"type": "string", "enum": []any{"ok", "pending"}},
			"nested": map[string]any{
				"type":     "object",
				"required": []any{"x"},
				"properties": map[string]any{
					"x": map[string]any{"type": "integer"},
				},
			},
		},
	}
	val := map[string]any{
		"empty_ok": "",
		"email":    "not-an-email",
		"uri":      "not a uri",
		"dt":       "not-a-date",
		"code":     "a",
		"score":    10.0,
		"count":    0.0,
		"tags":     []any{},
		"status":   "bad",
		"nested":   map[string]any{"x": "nope"},
	}
	viols := validateJSONValue("root", schema, val)
	var msgs []string
	for _, v := range viols {
		msgs = append(msgs, v.Path+":"+v.Rule)
	}
	joined := strings.Join(msgs, ",")
	if strings.Contains(joined, "empty_ok") {
		t.Fatalf("empty_ok present as empty string should satisfy required, got %v", msgs)
	}
	for _, want := range []string{
		"missing_req:required",
		"email:format",
		"uri:format",
		"dt:format",
		"code:minLength",
		"score:maximum",
		"count:minimum",
		"tags:minItems",
		"status:enum",
		"root.nested.x:type",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected violation %q in %v", want, msgs)
		}
	}

	// maxItems / maxLength / minimum
	val2 := map[string]any{
		"empty_ok":    "x",
		"missing_req": "present",
		"code":        "TOOLONG",
		"score":       0.5,
		"tags":        []any{"a", "b", "c"},
	}
	viols2 := validateJSONValue("root", schema, val2)
	var msgs2 []string
	for _, v := range viols2 {
		msgs2 = append(msgs2, v.Path+":"+v.Rule)
	}
	joined2 := strings.Join(msgs2, ",")
	for _, want := range []string{"code:maxLength", "score:minimum", "tags:maxItems"} {
		if !strings.Contains(joined2, want) {
			t.Fatalf("expected violation %q in %v", want, msgs2)
		}
	}

	// 50-violation cap
	many := make([]any, 100)
	for i := range many {
		many[i] = "not-a-number"
	}
	capped := validateJSONValue("items", map[string]any{
		"type":  "array",
		"items": map[string]any{"type": "number"},
	}, many)
	if len(capped) != 50 {
		t.Fatalf("expected 50-violation cap, got %d", len(capped))
	}
}

func TestExtractPaginationNextSelector(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/p1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="item"><span class="n">One</span></div>
<a class="next-btn" href="/p2">Next</a>
</body></html>`))
	})
	mux.HandleFunc("/p2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="item"><span class="n">Two</span></div>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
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
