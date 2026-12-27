package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newRefRecoveryFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>Recovery</title></head><body>%s</body></html>", body)
		}
	}
	swap := func(js string) string {
		return `<script>
window.mutate = () => {
  const o = document.getElementById('t');
  const stub = document.createElement('button'); stub.textContent = 'Stub';
  o.parentNode.insertBefore(stub, o);
  o.remove();
  ` + js + `
};
</script>`
	}
	mux.HandleFunc("/click", page(`<button id="t" onclick="window.__hit=(window.__hit||0)+1">Save Book</button>`+swap(`
  const b = document.createElement('button'); b.id='t'; b.textContent='Save Book'; b.onclick=()=>{window.__hit=(window.__hit||0)+1}; document.body.appendChild(b);
`)))
	mux.HandleFunc("/fill", page(`<input id="t" aria-label="Full Name">`+swap(`
  const i = document.createElement('input'); i.id='t'; i.setAttribute('aria-label','Full Name'); document.body.appendChild(i);
`)))
	mux.HandleFunc("/type", page(`<input id="t" aria-label="Notes">`+swap(`
  const i = document.createElement('input'); i.id='t'; i.setAttribute('aria-label','Notes'); document.body.appendChild(i);
`)))
	mux.HandleFunc("/hover", page(`<button id="t" aria-label="Menu">Menu</button>`+swap(`
  const b = document.createElement('button'); b.id='t'; b.setAttribute('aria-label','Menu'); b.textContent='Menu'; document.body.appendChild(b);
`)))
	mux.HandleFunc("/select", page(`<select id="t" aria-label="Color"><option value="r">Red</option><option value="b">Blue</option></select>`+swap(`
  const s = document.createElement('select'); s.id='t'; s.setAttribute('aria-label','Color');
  s.innerHTML='<option value="r">Red</option><option value="b">Blue</option>'; document.body.appendChild(s);
`)))
	mux.HandleFunc("/act", page(`<button id="t" onclick="window.__hit=(window.__hit||0)+1">Act Now</button>`+swap(`
  const b = document.createElement('button'); b.id='t'; b.textContent='Act Now'; b.onclick=()=>{window.__hit=(window.__hit||0)+1}; document.body.appendChild(b);
`)))
	mux.HandleFunc("/expect", page(`<input id="t" aria-label="Status" value="ready">`+swap(`
  const i = document.createElement('input'); i.id='t'; i.setAttribute('aria-label','Status'); i.value='ready'; document.body.appendChild(i);
`)))
	mux.HandleFunc("/ambiguous", page(`<button id="t">Save Book</button>`+swap(`
  for (let k=0;k<2;k++){ const b=document.createElement('button'); b.textContent='Save Book'; b.onclick=()=>{window.__hit=(window.__hit||0)+1}; document.body.appendChild(b); }
`)))
	mux.HandleFunc("/gone", page(`<button id="t">Save Book</button>`+swap(`
  const b=document.createElement('button'); b.textContent='Other'; document.body.appendChild(b);
`)))
	return httptest.NewServer(mux)
}

func recoveryStructured(t *testing.T, h *harness, resp map[string]any) map[string]any {
	t.Helper()
	if h.isError(resp) {
		t.Fatalf("tool error: %s", h.text(resp))
	}
	res, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result: %+v", resp)
	}
	sc, ok := res["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("structuredContent = %T, want map; text=%q", res["structuredContent"], h.text(resp))
	}
	return sc
}

func TestStaleRefAutoRecoveryActions(t *testing.T) {
	srv := newRefRecoveryFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()

	cases := []struct {
		name      string
		path      string
		label     string
		action    func(ref string) map[string]any
		verifyJS  string
		verifyVal string
	}{
		{"click", "/click", `button "Save Book"`, func(ref string) map[string]any {
			return map[string]any{"tool": "click", "args": map[string]any{"ref": ref}}
		}, "String(window.__hit || 0)", "1"},
		{"fill", "/fill", `textbox "Full Name"`, func(ref string) map[string]any {
			return map[string]any{"tool": "fill", "args": map[string]any{"ref": ref, "value": "Ada"}}
		}, "document.getElementById('t').value", "Ada"},
		{"type", "/type", `textbox "Notes"`, func(ref string) map[string]any {
			return map[string]any{"tool": "type", "args": map[string]any{"ref": ref, "text": "hello"}}
		}, "document.getElementById('t').value", "hello"},
		{"hover", "/hover", `button "Menu"`, func(ref string) map[string]any {
			return map[string]any{"tool": "hover", "args": map[string]any{"ref": ref}}
		}, "document.getElementById('t').textContent", "Menu"},
		{"select_option", "/select", `combobox "Color"`, func(ref string) map[string]any {
			return map[string]any{"tool": "select_option", "args": map[string]any{"ref": ref, "values": []any{"b"}}}
		}, "document.getElementById('t').value", "b"},
		{"act", "/act", `button "Act Now"`, func(ref string) map[string]any {
			return map[string]any{"tool": "act", "args": map[string]any{"action": "click", "ref": ref, "snapshot": false}}
		}, "String(window.__hit || 0)", "1"},
		{"expect", "/expect", `textbox "Status"`, func(ref string) map[string]any {
			return map[string]any{"tool": "expect", "args": map[string]any{"ref": ref, "value": "ready"}}
		}, "document.getElementById('t').value", "ready"},
	}
	id := 1
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id++
			callOKText(t, h, id, "navigate", map[string]any{"url": srv.URL + tc.path})
			id++
			snap := callOKText(t, h, id, "snapshot", map[string]any{})
			ref := refFor(t, snap, tc.label)
			id++
			callOKText(t, h, id, "evaluate", map[string]any{"script": "window.mutate()"})

			id++
			call := tc.action(ref)
			resp := h.call(id, call["tool"].(string), call["args"].(map[string]any))
			sc := recoveryStructured(t, h, resp)
			if sc["recovered"] != true {
				t.Fatalf("recovered = %#v, want true (%+v)", sc["recovered"], sc)
			}
			newRef, _ := sc["new_ref"].(string)
			if newRef == "" || newRef == ref {
				t.Fatalf("new_ref = %q, want a new ref different from %q", newRef, ref)
			}
			if gen, ok := sc["snapshot_generation"].(float64); !ok || gen == 0 {
				t.Fatalf("snapshot_generation = %#v, want > 0", sc["snapshot_generation"])
			}
			id++
			if got := callOKText(t, h, id, "evaluate", map[string]any{"script": tc.verifyJS}); got != tc.verifyVal {
				t.Fatalf("verify %s = %q, want %q", tc.verifyJS, got, tc.verifyVal)
			}
		})
	}
}

func TestStaleRefAutoRecoveryFailsClosed(t *testing.T) {
	srv := newRefRecoveryFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	id := 1

	for _, tc := range []struct {
		name string
		path string
		args func(ref string) map[string]any
	}{
		{"target gone", "/gone", func(ref string) map[string]any { return map[string]any{"ref": ref} }},
		{"ambiguous match", "/ambiguous", func(ref string) map[string]any { return map[string]any{"ref": ref} }},
		{"auto_recover false", "/click", func(ref string) map[string]any { return map[string]any{"ref": ref, "auto_recover": false} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id++
			callOKText(t, h, id, "navigate", map[string]any{"url": srv.URL + tc.path})
			id++
			snap := callOKText(t, h, id, "snapshot", map[string]any{})
			ref := refFor(t, snap, `button "Save Book"`)
			id++
			callOKText(t, h, id, "evaluate", map[string]any{"script": "window.mutate()"})
			id++
			resp := h.call(id, "click", tc.args(ref))
			if !h.isError(resp) {
				t.Fatalf("click succeeded, want stale_ref error: %s", h.text(resp))
			}
			res, _ := resp["result"].(map[string]any)
			sc, _ := res["structuredContent"].(map[string]any)
			if sc["code"] != "stale_ref" {
				t.Fatalf("code = %#v, want stale_ref (%+v)", sc["code"], sc)
			}
			id++
			if got := callOKText(t, h, id, "evaluate", map[string]any{"script": "String(window.__hit || 0)"}); got != "0" {
				t.Fatalf("__hit = %q, want 0", got)
			}
		})
	}
}

func TestAutoRecoverSchemaOnActions(t *testing.T) {
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	tools := listTools(t, h, 1)
	for _, name := range []string{"click", "fill", "type", "hover", "select_option", "act", "expect"} {
		def := toolByName(tools, name)
		if def == nil {
			t.Fatalf("tool %q missing", name)
		}
		schema, _ := def["inputSchema"].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		prop, _ := props["auto_recover"].(map[string]any)
		if prop == nil || prop["type"] != "boolean" {
			t.Errorf("tool %q missing boolean auto_recover property: %+v", name, prop)
		}
	}
}
