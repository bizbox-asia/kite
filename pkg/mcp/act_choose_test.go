package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func chooseFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/choose", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body>
<input id="city" role="combobox" aria-label="City" aria-expanded="false" aria-controls="city-list" autocomplete="off" />
<ul id="city-list" role="listbox" style="display:none">
<li role="option" id="opt-hn">Hà Nội</li>
<li role="option" id="opt-dn">Đà Nẵng</li>
<li role="option" id="opt-hcm">Ho Chi Minh City (SGN)</li>
</ul>
<script>
const city = document.getElementById('city');
const cityList = document.getElementById('city-list');
city.addEventListener('click', () => { cityList.style.display = 'block'; city.setAttribute('aria-expanded', 'true'); });
cityList.addEventListener('click', (e) => {
  const o = e.target.closest('[role="option"]');
  if (!o) return;
  city.value = o.textContent.trim();
  cityList.style.display = 'none';
  city.setAttribute('aria-expanded', 'false');
});
</script></body></html>`)
	})
	mux.HandleFunc("/virtual", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body>
<input id="vcity" role="combobox" aria-label="Virtual city" aria-expanded="false" aria-controls="vlist" autocomplete="off" />
<ul id="vlist" role="listbox" style="display:none"></ul>
<script>
const vopts = ["Hà Nội", "Huế", "Đà Nẵng", "Nha Trang", "Đà Lạt", "Cần Thơ", "Hải Phòng", "Vũng Tàu"];
let active = -1, open = false;
const vinput = document.getElementById('vcity');
const vlist = document.getElementById('vlist');
function render() {
  vlist.innerHTML = '';
  if (active >= 0 && active < vopts.length) {
    const li = document.createElement('li');
    li.setAttribute('role', 'option');
    li.id = 'vopt-' + active;
    li.setAttribute('aria-selected', 'true');
    li.textContent = vopts[active];
    vlist.appendChild(li);
    vinput.setAttribute('aria-activedescendant', li.id);
  }
}
vinput.addEventListener('click', () => {
  open = true; vlist.style.display = 'block'; vinput.setAttribute('aria-expanded', 'true');
  if (active < 0) active = 0;
  render();
});
vinput.addEventListener('keydown', (e) => {
  if (!open) return;
  if (e.key === 'ArrowDown') { e.preventDefault(); active = Math.min(vopts.length - 1, active + 1); render(); }
  if (e.key === 'Enter') {
    e.preventDefault();
    if (active >= 0) vinput.value = vopts[active];
    open = false; vlist.style.display = 'none'; vinput.setAttribute('aria-expanded', 'false');
    vinput.removeAttribute('aria-activedescendant');
  }
});
</script></body></html>`)
	})
	mux.HandleFunc("/closed", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body>
<input id="closed" role="combobox" aria-label="Closed box" aria-expanded="false" />
</body></html>`)
	})
	return httptest.NewServer(mux)
}

func TestActChooseARIAComboboxSelectsOption(t *testing.T) {
	srv := chooseFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/choose"})
	ref := refFor(t, callOKText(t, h, 2, "snapshot", map[string]any{}), `combobox "City"`)

	resp := h.call(3, "act", map[string]any{
		"action":     "choose",
		"ref":        ref,
		"value":      "Hà Nội",
		"timeout_ms": 2000,
		"snapshot":   false,
	})
	if h.isError(resp) {
		t.Fatalf("act choose failed: %s", h.text(resp))
	}
	var res struct {
		Action string `json:"action"`
		Result string `json:"result"`
	}
	if err := json.Unmarshal([]byte(h.text(resp)), &res); err != nil {
		t.Fatalf("act json: %v (%s)", err, h.text(resp))
	}
	if res.Action != "choose" || !strings.Contains(res.Result, "Hà Nội") {
		t.Fatalf("act choose result = %+v", res)
	}
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "document.getElementById('city').value"}); got != "Hà Nội" {
		t.Fatalf("combobox value = %q, want Hà Nội", got)
	}
}

func TestActChooseVirtualizedKeyboardFallback(t *testing.T) {
	srv := chooseFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/virtual"})
	ref := refFor(t, callOKText(t, h, 2, "snapshot", map[string]any{}), `combobox "Virtual city"`)
	resp := h.call(3, "act", map[string]any{
		"action":     "choose",
		"ref":        ref,
		"value":      "Cần Thơ",
		"timeout_ms": 3000,
		"snapshot":   false,
	})
	if h.isError(resp) {
		t.Fatalf("virtual choose failed: %s", h.text(resp))
	}
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "document.getElementById('vcity').value"}); got != "Cần Thơ" {
		t.Fatalf("virtual combobox value = %q, want Cần Thơ", got)
	}
}

func TestActChooseClosedComboboxAndNoMatchErrors(t *testing.T) {
	srv := chooseFixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/closed"})
	closedRef := refFor(t, callOKText(t, h, 2, "snapshot", map[string]any{}), `combobox "Closed box"`)
	closed := h.call(3, "act", map[string]any{
		"action":     "choose",
		"ref":        closedRef,
		"value":      "Anything",
		"timeout_ms": 300,
		"snapshot":   false,
	})
	if !h.isError(closed) {
		t.Fatalf("closed combobox choose succeeded: %s", h.text(closed))
	}
	if sc := diagnoseStructured(t, h, closed); sc["code"] != "element_not_actionable" {
		t.Fatalf("closed combobox code = %v, want element_not_actionable (%+v)", sc["code"], sc)
	}

	callOKText(t, h, 4, "navigate", map[string]any{"url": srv.URL + "/choose"})
	ref := refFor(t, callOKText(t, h, 5, "snapshot", map[string]any{}), `combobox "City"`)
	noMatch := h.call(6, "act", map[string]any{
		"action":     "choose",
		"ref":        ref,
		"value":      "Sài Gòn",
		"timeout_ms": 400,
		"snapshot":   false,
	})
	if !h.isError(noMatch) {
		t.Fatalf("no-match choose succeeded: %s", h.text(noMatch))
	}
	sc := diagnoseStructured(t, h, noMatch)
	if sc["code"] != "option_not_found" {
		t.Fatalf("no-match code = %v, want option_not_found (%+v)", sc["code"], sc)
	}
	msg, _ := sc["message"].(string)
	if !strings.Contains(msg, "Hà Nội") || !strings.Contains(msg, "Đà Nẵng") {
		t.Fatalf("no-match message missing visible candidates: %q", msg)
	}
}
