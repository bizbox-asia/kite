package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fillFormSmartFixture(t *testing.T) *httptest.Server {
	t.Helper()
	page := `<!doctype html><html><body>
<form id="smart-form" onsubmit="event.preventDefault(); window.__smart_submitted = true;">
  <label for="fullname">Full Name</label><input id="fullname" name="full_name">
  <input id="email" type="email" placeholder="Email address">
  <input id="phone" aria-label="Phone Number" name="phone">
  <input id="postal" name="postal_code">
  <label for="bio">Bio</label><textarea id="bio"></textarea>
  <input id="agree" type="checkbox" name="agree">
  <fieldset><legend>Plan</legend>
    <label><input type="radio" name="plan" value="free"> Free</label>
    <label><input type="radio" name="plan" value="pro"> Pro</label>
  </fieldset>
  <select id="country" aria-label="Country">
    <option value="">Choose...</option>
    <option value="us">United States</option>
    <option value="vn">Vietnam</option>
  </select>
  <input id="city" role="combobox" aria-label="City" aria-expanded="false" aria-controls="city-list" autocomplete="off">
  <ul id="city-list" role="listbox" style="display:none">
    <li role="option">Hanoi</li>
    <li role="option">Da Nang</li>
  </ul>
  <input id="required_note" name="required_note" required aria-label="Required Note">
  <input id="aria_field" aria-label="Aria Field" aria-invalid="true" aria-errormessage="aria_err">
  <div id="aria_err">ARIA says fix me</div>
  <button type="submit">Submit</button>
</form>
<script>
const city = document.getElementById('city');
const cityList = document.getElementById('city-list');
city.addEventListener('click', () => {
  cityList.style.display = 'block';
  city.setAttribute('aria-expanded', 'true');
});
cityList.addEventListener('click', (e) => {
  const o = e.target.closest('[role="option"]');
  if (!o) return;
  city.value = o.textContent.trim();
  cityList.style.display = 'none';
  city.setAttribute('aria-expanded', 'false');
});
</script>
</body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, page)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFillFormSmartKeyValueMapAndValidationReadback(t *testing.T) {
	srv := fillFormSmartFixture(t)
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/form")
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.FillForm(ctx, FillFormOptions{Values: map[string]any{
		"Full Name":     "Alice",
		"Email address": "alice@example.com",
		"Phone Number":  "+84901234567",
		"postal_code":   "700000",
		"Bio":           "Hello there",
		"agree":         true,
		"plan":          "Pro",
		"Country":       "Vietnam",
		"City":          "Da Nang",
		"Missing Field": "ignored",
	}})
	if err != nil {
		t.Fatalf("FillForm failed: %v", err)
	}
	if res.Filled != 9 {
		t.Fatalf("Filled = %d, want 9 (results=%+v unmatched=%v)", res.Filled, res.Results, res.Unmatched)
	}
	if len(res.Unmatched) != 1 || res.Unmatched[0] != "Missing Field" {
		t.Fatalf("Unmatched = %v, want [Missing Field]", res.Unmatched)
	}
	if len(res.ValidationErrors) == 0 {
		t.Fatalf("ValidationErrors empty, want HTML5 + ARIA validation errors")
	}
	joined := strings.ToLower(strings.Join(res.ValidationErrors, " | "))
	if !strings.Contains(joined, "required") {
		t.Fatalf("ValidationErrors = %v, want required field error", res.ValidationErrors)
	}
	if !strings.Contains(joined, "aria says fix me") {
		t.Fatalf("ValidationErrors = %v, want ARIA error message", res.ValidationErrors)
	}
	if res.Submitted {
		t.Fatal("Submitted = true for invalid form, want false")
	}

	v, err := p.Eval(ctx, `JSON.stringify({
		fullname: document.getElementById('fullname').value,
		email: document.getElementById('email').value,
		phone: document.getElementById('phone').value,
		postal: document.getElementById('postal').value,
		bio: document.getElementById('bio').value,
		agree: document.getElementById('agree').checked,
		plan: [...document.querySelectorAll('input[name=plan]')].filter(r => r.checked).map(r => r.value),
		country: document.getElementById('country').value,
		city: document.getElementById('city').value
	})`)
	if err != nil {
		t.Fatal(err)
	}
	var dom map[string]any
	if err := json.Unmarshal([]byte(v.String()), &dom); err != nil {
		t.Fatalf("eval json: %v (%s)", err, v.String())
	}
	if dom["fullname"] != "Alice" || dom["email"] != "alice@example.com" || dom["phone"] != "+84901234567" ||
		dom["postal"] != "700000" || dom["bio"] != "Hello there" || dom["agree"] != true ||
		dom["country"] != "vn" || dom["city"] != "Da Nang" {
		t.Fatalf("filled DOM = %+v", dom)
	}
	plan, _ := dom["plan"].([]any)
	if len(plan) != 1 || plan[0] != "pro" {
		t.Fatalf("selected radio plan = %v, want [pro]", dom["plan"])
	}
}

func TestFillFormExplicitKeyPlaceholderAriaLabelFields(t *testing.T) {
	srv := fillFormSmartFixture(t)
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/form")
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.FillForm(ctx, FillFormOptions{
		Fields: []FillField{
			{Key: "postal_code", Value: "12345"},
			{Placeholder: "Email address", Value: "bob@example.com"},
			{AriaLabel: "Phone Number", Value: "555-0100"},
		},
	})
	if err != nil {
		t.Fatalf("FillForm failed: %v", err)
	}
	if res.Filled != 3 || len(res.Unmatched) != 0 {
		t.Fatalf("FillForm result = %+v, want 3 filled, 0 unmatched", res)
	}
	v, err := p.Eval(ctx, `document.getElementById('postal').value + '|' + document.getElementById('email').value + '|' + document.getElementById('phone').value`)
	if err != nil {
		t.Fatal(err)
	}
	if got := v.String(); got != "12345|bob@example.com|555-0100" {
		t.Fatalf("dom values = %q", got)
	}
}
