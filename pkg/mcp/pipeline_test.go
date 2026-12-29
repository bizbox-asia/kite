package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionBudgetGuardrailsFailClosed(t *testing.T) {
	h, _ := newHarnessWith(t, Options{
		OutputDir: t.TempDir(),
		MaxCalls:  2,
	})
	defer h.stop()
	h.initialize()

	// First two calls allowed (kite_capabilities is exempt).
	if r := h.call(2, "list_routes", map[string]any{}); h.isError(r) {
		t.Fatalf("call 1 failed: %s", h.text(r))
	}
	if r := h.call(3, "list_routes", map[string]any{}); h.isError(r) {
		t.Fatalf("call 2 failed: %s", h.text(r))
	}
	// Third call must fail closed with budget_exceeded and next_actions.
	r := h.call(4, "list_routes", map[string]any{})
	if !h.isError(r) {
		t.Fatalf("expected budget_exceeded on call 3, got: %s", h.text(r))
	}
	resMap, _ := r["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc["code"] != "budget_exceeded" {
		t.Fatalf("expected structuredContent.code=budget_exceeded, got: %+v", sc)
	}
	caps := callOKText(t, h, 5, "kite_capabilities", map[string]any{})
	if !strings.Contains(caps, `"max_calls":2`) {
		t.Fatalf("capabilities missing max_calls=2: %s", caps)
	}
}

func TestParallelTabsErrorIsolation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/a":
			_, _ = w.Write([]byte(`<!doctype html><html><body><span class="t">Alpha</span></body></html>`))
		case "/b":
			_, _ = w.Write([]byte(`<!doctype html><html><body><span class="t">Beta</span></body></html>`))
		}
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	res := h.call(2, "parallel_tabs", map[string]any{
		"concurrency": 2,
		"tasks": []any{
			map[string]any{"url": srv.URL + "/a", "mode": "read"},
			map[string]any{"url": srv.URL + "/b", "mode": "read"},
			map[string]any{"url": "file:///etc/passwd", "mode": "read"},
		},
	})
	if h.isError(res) {
		t.Fatalf("parallel_tabs failed: %s", h.text(res))
	}
	var out struct {
		Results []struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(h.text(res)), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Results) != 3 || !out.Results[0].OK || !out.Results[1].OK || out.Results[2].OK {
		t.Fatalf("unexpected parallel_tabs results: %+v", out.Results)
	}
}

func TestWatchExtractBaselineDiffAndDownloadAssets(t *testing.T) {
	outDir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list1":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="it"><span class="k">1</span><span class="p">10</span></div>
<div class="it"><span class="k">2</span><span class="p">20</span></div>
</body></html>`))
		case "/list2":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="it"><span class="k">2</span><span class="p">25</span></div>
<div class="it"><span class="k">3</span><span class="p">30</span></div>
</body></html>`))
		case "/img.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("png-data"))
		}
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: outDir})
	defer h.stop()
	h.initialize()

	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/list1"})
	callOKText(t, h, 2, "watch_extract", map[string]any{
		"baseline_path":   "baselines/items.json",
		"key_field":       "k",
		"update_baseline": true,
		"selector":        ".it",
		"fields": map[string]any{
			"k": map[string]any{"selector": ".k"},
			"p": map[string]any{"selector": ".p"},
		},
	})
	callOKText(t, h, 3, "navigate", map[string]any{"url": srv.URL + "/list2"})
	raw := callOKText(t, h, 4, "watch_extract", map[string]any{
		"baseline_path": "baselines/items.json",
		"key_field":     "k",
		"selector":      ".it",
		"fields": map[string]any{
			"k": map[string]any{"selector": ".k"},
			"p": map[string]any{"selector": ".p"},
		},
	})
	var diff map[string]any
	if err := json.Unmarshal([]byte(raw), &diff); err != nil {
		t.Fatal(err)
	}
	if len(diff["added"].([]any)) != 1 || len(diff["removed"].([]any)) != 1 || len(diff["changed"].([]any)) != 1 {
		t.Fatalf("unexpected diff: %+v", diff)
	}

	// Reject path traversal on watch_extract.
	if r := h.call(5, "watch_extract", map[string]any{"baseline_path": "../escape.json", "key_field": "k"}); !h.isError(r) {
		t.Fatalf("expected path traversal rejection, got %s", h.text(r))
	}

	// download_assets saves confined files and blocks traversal.
	dlRaw := callOKText(t, h, 6, "download_assets", map[string]any{
		"urls":     []any{srv.URL + "/img.png"},
		"save_dir": "assets",
	})
	if !strings.Contains(dlRaw, "img.png") {
		t.Fatalf("download_assets = %s", dlRaw)
	}
	if _, err := os.Stat(filepath.Join(outDir, "assets", "img.png")); err != nil {
		t.Fatalf("downloaded asset missing: %v", err)
	}
	if r := h.call(7, "download_assets", map[string]any{"urls": []any{srv.URL + "/img.png"}, "save_dir": "../evil"}); !h.isError(r) {
		t.Fatalf("expected save_dir traversal rejection, got %s", h.text(r))
	}
}
