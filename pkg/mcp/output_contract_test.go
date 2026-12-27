package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAllToolsHaveObjectOutputSchema(t *testing.T) {
	defs := ToolDefs()
	if len(defs) == 0 {
		t.Fatal("no tool definitions")
	}
	for _, d := range defs {
		if len(d.OutputSchema) == 0 {
			t.Errorf("tool %q missing outputSchema", d.Name)
			continue
		}
		if d.OutputSchema["type"] != "object" {
			t.Errorf("tool %q outputSchema type = %v, want object", d.Name, d.OutputSchema["type"])
		}
	}
}

func newOutputContractFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Delivery</title></head><body>
<h1>Delivery Page</h1>
<p>Alpha beta gamma delta epsilon zeta eta theta iota kappa lambda.</p>
<ul><li>Alpha</li><li>Beta</li></ul>
<table><thead><tr><th>Name</th><th>Price</th></tr></thead><tbody><tr><td>Widget</td><td>$12.50</td></tr></tbody></table>
</body></html>`)
	})
	return httptest.NewServer(mux)
}

func TestSaveToDeliveryCoreTools(t *testing.T) {
	srv := newOutputContractFixture(t)
	defer srv.Close()
	outDir := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: outDir})
	defer h.stop()
	h.initialize()

	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	checkSaved := func(resp map[string]any, rel string) {
		t.Helper()
		if h.isError(resp) {
			t.Fatalf("%s failed: %s", rel, h.text(resp))
		}
		path := filepath.Join(outDir, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil || len(data) == 0 {
			t.Fatalf("saved file %s = %d bytes, err=%v", rel, len(data), err)
		}
		resMap, _ := resp["result"].(map[string]any)
		sc, _ := resMap["structuredContent"].(map[string]any)
		if sc == nil || sc["saved_to"] == nil {
			t.Fatalf("%s structuredContent missing saved_to: %#v", rel, resMap["structuredContent"])
		}
	}

	checkSaved(h.call(2, "snapshot", map[string]any{"save_to": "deliv/snap.txt"}), "deliv/snap.txt")
	checkSaved(h.call(3, "find", map[string]any{"pattern": "Alpha", "save_to": "deliv/find.json"}), "deliv/find.json")
	checkSaved(h.call(4, "read", map[string]any{"save_to": "deliv/read.md"}), "deliv/read.md")
	checkSaved(h.call(5, "navigate", map[string]any{"url": srv.URL, "return": "read", "save_to": "deliv/nav.md"}), "deliv/nav.md")
	checkSaved(h.call(6, "extract", map[string]any{"mode": "tables", "save_to": "deliv/tables.json"}), "deliv/tables.json")
}

func TestTextToolsEnvelopeStructuredContent(t *testing.T) {
	srv := newOutputContractFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})
	callOKText(t, h, 2, "snapshot", map[string]any{})

	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"tabs", map[string]any{"action": "list"}},
		{"list_routes", map[string]any{}},
		{"list_frames", map[string]any{}},
		{"performance_metrics", map[string]any{}},
		{"find", map[string]any{"pattern": "Alpha"}},
	} {
		resp := h.call(3, tc.name, tc.args)
		if h.isError(resp) {
			t.Fatalf("%s failed: %s", tc.name, h.text(resp))
		}
		res, _ := resp["result"].(map[string]any)
		sc, ok := res["structuredContent"].(map[string]any)
		if !ok {
			t.Fatalf("%s structuredContent = %T, want object map", tc.name, res["structuredContent"])
		}
		if sc["ok"] != true {
			t.Fatalf("%s structuredContent.ok = %#v, want true (%+v)", tc.name, sc["ok"], sc)
		}
		if _, exists := sc["data"]; !exists {
			t.Fatalf("%s structuredContent missing data: %+v", tc.name, sc)
		}
	}
}

func TestSnapshotOffsetMaxCharsAndSchema(t *testing.T) {
	srv := newOutputContractFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	tools := listTools(t, h, 1)
	snapTool := toolByName(tools, "snapshot")
	schema, _ := snapTool["inputSchema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	for _, key := range []string{"offset", "max_chars", "save_to", "max_inline"} {
		if props[key] == nil {
			t.Fatalf("snapshot schema missing %q", key)
		}
	}

	callOKText(t, h, 2, "navigate", map[string]any{"url": srv.URL})
	resp := h.call(3, "snapshot", map[string]any{"offset": 5, "max_chars": 20})
	if h.isError(resp) {
		t.Fatalf("snapshot offset failed: %s", h.text(resp))
	}
	txt := h.text(resp)
	if utf8.RuneCountInString(txt) > 40 {
		t.Fatalf("snapshot max_chars output too long: %d runes (%q)", utf8.RuneCountInString(txt), txt)
	}
	res, _ := resp["result"].(map[string]any)
	sc, _ := res["structuredContent"].(map[string]any)
	if sc == nil {
		t.Fatal("snapshot missing structuredContent")
	}
}

func TestNavigateReturnSaveToText(t *testing.T) {
	srv := newOutputContractFixture(t)
	defer srv.Close()
	outDir := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: outDir})
	defer h.stop()
	h.initialize()
	resp := h.call(1, "navigate", map[string]any{"url": srv.URL, "return": "read", "save_to": "nav.md"})
	if h.isError(resp) {
		t.Fatalf("navigate return save_to failed: %s", h.text(resp))
	}
	data, err := os.ReadFile(filepath.Join(outDir, "nav.md"))
	if err != nil || !strings.Contains(string(data), "Delivery Page") {
		t.Fatalf("saved navigate read = %q err=%v", data, err)
	}
	res, _ := resp["result"].(map[string]any)
	sc, _ := res["structuredContent"].(map[string]any)
	if sc == nil || sc["saved_to"] == nil {
		t.Fatalf("navigate structuredContent missing saved_to: %#v", res["structuredContent"])
	}
	if _, ok := sc["on_load"]; !ok {
		// JSON decode on_load key may be omitted; structuredContent map from Go struct uses on_load.
		t.Fatalf("navigate structuredContent missing on_load: %+v", sc)
	}
	// Keep json import used for this contract check.
	raw, _ := json.Marshal(sc)
	if !strings.Contains(string(raw), "saved_to") {
		t.Fatalf("navigate structuredContent JSON = %s", raw)
	}
}
