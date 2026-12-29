package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fillFormSmartPage() string {
	return `<!doctype html><html><body>
<form id="smart-form" onsubmit="event.preventDefault(); window.__smart_submitted = true;">
  <label for="fullname">Full Name</label><input id="fullname" name="full_name">
  <input id="email" type="email" placeholder="Email address">
  <input id="phone" aria-label="Phone Number" name="phone">
  <label for="bio">Bio</label><textarea id="bio"></textarea>
  <input id="agree" type="checkbox" name="agree">
  <label><input type="radio" name="plan" value="free"> Free</label>
  <label><input type="radio" name="plan" value="pro"> Pro</label>
  <select id="country" aria-label="Country"><option value="us">United States</option><option value="vn">Vietnam</option></select>
  <input id="required_note" name="required_note" required aria-label="Required Note">
  <input id="aria_field" aria-label="Aria Field" aria-invalid="true" aria-errormessage="aria_err">
  <div id="aria_err">ARIA says fix me</div>
  <button type="submit">Submit</button>
</form>
</body></html>`
}

func TestMCPFillFormSmartObjectStructuredContentAndValidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, fillFormSmartPage())
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	resp := h.call(2, "fill_form", map[string]any{
		"fields": map[string]any{
			"Full Name":     "Alice",
			"Email address": "alice@example.com",
			"Phone Number":  "+84901234567",
			"Bio":           "Hello",
			"agree":         true,
			"plan":          "Pro",
			"Country":       "Vietnam",
			"Missing Field": "ignored",
		},
		"human":  false,
		"submit": false,
	})
	if h.isError(resp) {
		t.Fatalf("fill_form failed: %s", h.text(resp))
	}
	resMap, _ := resp["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc == nil {
		t.Fatalf("fill_form missing structuredContent: %s", h.text(resp))
	}
	if sc["filled"] != float64(7) {
		t.Fatalf("structuredContent.filled = %v, want 7 (%+v)", sc["filled"], sc)
	}
	unmatched, _ := sc["unmatched"].([]any)
	foundMissing := false
	for _, u := range unmatched {
		if s, _ := u.(string); s == "Missing Field" {
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Fatalf("structuredContent.unmatched = %v, want Missing Field", unmatched)
	}
	validationErrs, _ := sc["validation_errors"].([]any)
	if len(validationErrs) == 0 {
		t.Fatalf("structuredContent.validation_errors empty: %+v", sc)
	}
	joinedLower := strings.ToLower(fmt.Sprint(validationErrs))
	if !strings.Contains(joinedLower, "required") || !strings.Contains(joinedLower, "aria says fix me") {
		t.Fatalf("validation_errors = %v, want required + ARIA messages", validationErrs)
	}
	if sc["submitted"] == true {
		t.Fatalf("submitted = true for invalid form: %+v", sc)
	}

	// Verify DOM side effects through evaluate.
	dom := callOKText(t, h, 3, "evaluate", map[string]any{"script": `JSON.stringify({
		fullname: document.getElementById('fullname').value,
		email: document.getElementById('email').value,
		phone: document.getElementById('phone').value,
		bio: document.getElementById('bio').value,
		agree: document.getElementById('agree').checked,
		plan: [...document.querySelectorAll('input[name=plan]')].filter(r => r.checked).map(r => r.value),
		country: document.getElementById('country').value
	})`})
	var got map[string]any
	if err := json.Unmarshal([]byte(dom), &got); err != nil {
		t.Fatalf("eval json: %v (%s)", err, dom)
	}
	if got["fullname"] != "Alice" || got["email"] != "alice@example.com" || got["phone"] != "+84901234567" ||
		got["bio"] != "Hello" || got["agree"] != true || got["country"] != "vn" {
		t.Fatalf("filled DOM = %+v", got)
	}
	plan, _ := got["plan"].([]any)
	if len(plan) != 1 || plan[0] != "pro" {
		t.Fatalf("selected radio = %v, want [pro]", got["plan"])
	}
}

func TestMCPFillFormHumanOptionAndValuesAlias(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, fillFormSmartPage())
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})
	resp := h.call(2, "fill_form", map[string]any{
		"values": map[string]any{"Phone Number": "12"},
		"human":  true,
	})
	if h.isError(resp) {
		t.Fatalf("fill_form human failed: %s", h.text(resp))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(h.text(resp)), &out); err != nil {
		t.Fatalf("fill_form json: %v (%s)", err, h.text(resp))
	}
	if out["filled"] != float64(1) {
		t.Fatalf("fill_form human filled = %v, want 1 (%+v)", out["filled"], out)
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "document.getElementById('phone').value"}); got != "12" {
		t.Fatalf("phone value = %q, want 12", got)
	}
}

func TestFillFormSchemaSupportsObjectFieldsAndHuman(t *testing.T) {
	defs := ToolDefs()
	var found *Tool
	for i := range defs {
		if defs[i].Name == "fill_form" {
			found = &defs[i]
			break
		}
	}
	if found == nil {
		t.Fatal("fill_form tool missing")
	}
	props, _ := found.InputSchema["properties"].(map[string]any)
	for _, key := range []string{"fields", "values", "submit", "human"} {
		if props[key] == nil {
			t.Errorf("fill_form schema missing %q", key)
		}
	}
	if err := validateToolArgs(*found, map[string]any{
		"fields": map[string]any{"Email": "a@b.c"},
		"human":  true,
		"submit": false,
	}); err != nil {
		t.Fatalf("fill_form schema rejected key-value object fields: %v", err)
	}
}
