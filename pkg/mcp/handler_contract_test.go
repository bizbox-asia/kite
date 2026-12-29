package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestActHandlerHonorsForce verifies the act tool forwards `force` to
// kite.ActOptions: a click on an obscured element fails without it and
// succeeds with it.
func TestActHandlerHonorsForce(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/occlusion"})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	ref := refFor(t, snap, `button "Target"`)

	msg := callErrorText(t, h, 3, "act", map[string]any{
		"action": "click", "ref": ref, "snapshot": false, "timeout_ms": 300,
	})
	if !strings.Contains(msg, "obscured") {
		t.Fatalf("act without force error = %q, want obscured", msg)
	}
	if got := callOKText(t, h, 4, "act", map[string]any{
		"action": "click", "ref": ref, "force": true, "snapshot": false, "timeout_ms": 3000,
	}); !strings.Contains(got, `"result":"Clicked `+ref+`"`) {
		t.Fatalf("act with force = %q", got)
	}
}

// TestActHandlerHonorsExpectTimeoutMs verifies the nested expect.timeout_ms
// controls how long the expectation is polled, independently of act timeout_ms.
func TestActHandlerHonorsExpectTimeoutMs(t *testing.T) {
	// Open /act and schedule a DOM change that lands well after the post-action
	// settle period, so the expectation can only pass if it keeps polling.
	open := func(t *testing.T) (*harness, string) {
		h, srvURL := newHarness(t)
		t.Cleanup(h.stop)
		h.initialize()
		callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/act"})
		snap := callOKText(t, h, 2, "snapshot", map[string]any{})
		ref := refFor(t, snap, `button "Go"`)
		callOKText(t, h, 3, "evaluate", map[string]any{
			"script": "setTimeout(() => document.body.insertAdjacentHTML('beforeend', '<div class=late-expect>x</div>'), 900); true",
		})
		return h, ref
	}

	t.Run("short timeout fails fast", func(t *testing.T) {
		h, ref := open(t)
		start := time.Now()
		msg := callErrorText(t, h, 4, "act", map[string]any{
			"action": "click", "ref": ref, "snapshot": false, "timeout_ms": 5000,
			"expect": map[string]any{"selector": ".late-expect", "timeout_ms": 100},
		})
		if !strings.Contains(msg, ".late-expect") {
			t.Fatalf("short expect timeout error = %q", msg)
		}
		if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
			t.Fatalf("short expect.timeout_ms took %s, want fast failure", elapsed)
		}
	})

	t.Run("long timeout waits for late DOM", func(t *testing.T) {
		h, ref := open(t)
		if got := callOKText(t, h, 4, "act", map[string]any{
			"action": "click", "ref": ref, "snapshot": false, "timeout_ms": 5000,
			"expect": map[string]any{"selector": ".late-expect", "timeout_ms": 5000},
		}); !strings.Contains(got, `"expectOk":true`) {
			t.Fatalf("long expect timeout result = %q", got)
		}
	})
}

// TestHandlerContractForAlignmentArgs exercises the handler side of the args
// added by #70: click/fill by selector and text, fill_form by
// name/label/selector with submit, and profile_create profile_id.
func TestHandlerContractForAlignmentArgs(t *testing.T) {
	root := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: root, UploadRoots: []string{root}})
	defer h.stop()
	h.initialize()

	formHTML := `<!doctype html><html><head><title>form</title></head><body>
<form action="/submitted" method="get">
  <label for="email">Email</label><input id="email" name="email">
  <label for="fullname">Full Name</label><input id="fullname" name="fullname">
  <input id="note" name="note">
  <select id="sel" name="sel"><option value="a">Alpha</option><option value="b">Beta</option></select>
  <button id="go" type="button" onclick="document.title='clicked:'+document.getElementById('note').value">Go</button>
  <button id="submit" type="submit">Submit</button>
</form></body></html>`
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/submitted" {
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>submitted</title></head><body><h1>Submitted</h1></body></html>`))
			return
		}
		_, _ = w.Write([]byte(formHTML))
	}))
	defer site.Close()

	callOKText(t, h, 1, "navigate", map[string]any{"url": site.URL + "/"})

	// click + fill by CSS selector
	callOKText(t, h, 2, "click", map[string]any{"selector": "#note"})
	callOKText(t, h, 3, "fill", map[string]any{"selector": "#note", "value": "abc"})
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "document.querySelector('#note').value"}); got != "abc" {
		t.Fatalf("fill by selector value = %q, want abc", got)
	}
	// click by visible text
	callOKText(t, h, 5, "click", map[string]any{"text": "Go"})
	if got := callOKText(t, h, 6, "evaluate", map[string]any{"script": "document.title"}); got != "clicked:abc" {
		t.Fatalf("click by text title = %q, want clicked:abc", got)
	}

	// fill_form by name, label, selector (select) + submit
	res := callOKText(t, h, 7, "fill_form", map[string]any{
		"fields": []any{
			map[string]any{"name": "email", "value": "a@b.c"},
			map[string]any{"label": "Full Name", "value": "Alice"},
			map[string]any{"selector": "#sel", "value": "b"},
			map[string]any{"selector": "#note", "value": "note1"},
		},
		"submit": true,
	})
	if !strings.Contains(res, `"filled":4`) || !strings.Contains(res, `"submitted":true`) {
		t.Fatalf("fill_form result = %q, want filled=4 submitted=true", res)
	}
	callOKText(t, h, 8, "wait", map[string]any{"text": "Submitted", "timeout_ms": 5000})
	if got := callOKText(t, h, 9, "evaluate", map[string]any{"script": "location.search"}); !strings.Contains(got, "email=a%40b.c") ||
		!strings.Contains(got, "fullname=Alice") || !strings.Contains(got, "sel=b") || !strings.Contains(got, "note=note1") {
		t.Fatalf("submitted query = %q", got)
	}

	// profile_create profile_id
	if got := callOKText(t, h, 10, "profile_create", map[string]any{"dir": "acct", "profile_id": "custom-70"}); !strings.Contains(got, "Created profile") {
		t.Fatalf("profile_create = %q", got)
	}
	raw := callOKText(t, h, 11, "profile_show", map[string]any{"dir": "acct"})
	var id struct {
		ProfileID string `json:"profileId"`
	}
	if err := json.Unmarshal([]byte(raw), &id); err != nil {
		t.Fatalf("profile_show JSON: %v (%q)", err, raw)
	}
	if id.ProfileID != "custom-70" {
		t.Fatalf("profileId = %q, want custom-70", id.ProfileID)
	}
}

func TestExpectTimeoutMsPollsUntilCondition(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div id="out">pending</div>
<script>setTimeout(() => { document.getElementById('out').textContent = 'done'; }, 400);</script></body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir(), AllowPrivateNet: true})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	if res := h.call(2, "expect", map[string]any{"text": "done", "timeout_ms": 50}); !h.isError(res) {
		t.Fatalf("expect with 50ms timeout should fail while text is pending: %s", h.text(res))
	}
	if res := h.call(3, "expect", map[string]any{"text": "done", "timeout_ms": 3000}); h.isError(res) {
		t.Fatalf("expect with 3000ms timeout should pass: %s", h.text(res))
	}
}

func TestToolHandlersCoverAllTools(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
	core := map[string]bool{
		"run_flow": true, "kite_capabilities": true, "navigate": true, "snapshot": true,
		"evaluate": true, "evaluate_batch": true, "click": true, "fill": true,
		"get_attribute": true, "get_css_styles": true, "find": true, "expect": true,
	}
	for _, def := range s.tools {
		if core[def.Name] {
			continue
		}
		if _, ok := s.toolHandlers[def.Name]; !ok {
			t.Errorf("tool %q missing from Server.toolHandlers", def.Name)
		}
	}
}
