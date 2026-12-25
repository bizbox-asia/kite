package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func challengeStructured(t *testing.T, resp map[string]any) map[string]any {
	t.Helper()
	res, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result: %+v", resp)
	}
	sc, ok := res["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("no structuredContent: %+v", resp)
	}
	return sc
}

func TestMCPChallengeNavigateActAndCheck(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/turnstile", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Verify</title>
<button id="go" onclick="window.__clicks=(window.__clicks||0)+1">Go</button>
<div class="cf-turnstile"></div>`)
	})
	mux.HandleFunc("/blocked", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `<!doctype html><title>Attention Required! | Cloudflare</title><div id="cf-wrapper">Sorry, you have been blocked</div>`)
	})
	mux.HandleFunc("/clean", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Home</title><h1>Welcome</h1>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	// navigate to Turnstile page: structured human handoff signal + text hint.
	resp := h.call(1, "navigate", map[string]any{"url": srv.URL + "/turnstile"})
	if h.isError(resp) {
		t.Fatalf("navigate failed: %s", h.text(resp))
	}
	if text := h.text(resp); !strings.Contains(text, "human_handoff_required") || !strings.Contains(text, "cloudflare-turnstile") {
		t.Fatalf("navigate text = %q, want human_handoff_required", text)
	}
	sc := challengeStructured(t, resp)
	if sc["human_handoff_required"] != true || sc["url"] != srv.URL+"/turnstile" {
		t.Fatalf("navigate structuredContent = %+v", sc)
	}
	ch, _ := sc["challenge"].(map[string]any)
	if ch["provider"] != "cloudflare-turnstile" || ch["kind"] != "captcha" || ch["detected"] != true {
		t.Fatalf("navigate challenge = %+v", ch)
	}

	// Never auto-bypass: navigate must not interact with the page.
	if got := callOKText(t, h, 2, "evaluate", map[string]any{"script": "window.__clicks || 0"}); got != "0" {
		t.Fatalf("challenge was clicked automatically: clicks=%s", got)
	}

	// act returns the structured signal both in text JSON and structuredContent.
	snap := callOKText(t, h, 3, "snapshot", map[string]any{})
	ref := refFor(t, snap, `button "Go"`)
	actResp := h.call(4, "act", map[string]any{"action": "click", "ref": ref, "snapshot": false})
	if h.isError(actResp) {
		t.Fatalf("act failed: %s", h.text(actResp))
	}
	var actRes kite.ActResult
	if err := json.Unmarshal([]byte(h.text(actResp)), &actRes); err != nil {
		t.Fatalf("act json: %v (%s)", err, h.text(actResp))
	}
	if !actRes.HumanHandoffRequired || actRes.Challenge == nil || actRes.Challenge.Provider != "cloudflare-turnstile" {
		t.Fatalf("act result = %+v, want human handoff", actRes)
	}
	actSC := challengeStructured(t, actResp)
	if actSC["human_handoff_required"] != true {
		t.Fatalf("act structuredContent = %+v", actSC)
	}

	// 403 challenge page.
	resp = h.call(5, "navigate", map[string]any{"url": srv.URL + "/blocked"})
	if h.isError(resp) {
		t.Fatalf("navigate /blocked failed: %s", h.text(resp))
	}
	sc = challengeStructured(t, resp)
	if sc["human_handoff_required"] != true {
		t.Fatalf("/blocked structuredContent = %+v", sc)
	}
	blockedCh, _ := sc["challenge"].(map[string]any)
	if blockedCh["provider"] != "cloudflare" || blockedCh["kind"] != "challenge" || blockedCh["status_code"] != float64(http.StatusForbidden) {
		t.Fatalf("/blocked challenge = %+v", blockedCh)
	}

	// check_challenge helper returns the same structured report.
	checkResp := h.call(6, "check_challenge", map[string]any{})
	if h.isError(checkResp) {
		t.Fatalf("check_challenge failed: %s", h.text(checkResp))
	}
	var checkRep kite.ChallengeReport
	if err := json.Unmarshal([]byte(h.text(checkResp)), &checkRep); err != nil {
		t.Fatalf("check_challenge json: %v (%s)", err, h.text(checkResp))
	}
	if !checkRep.Detected || !checkRep.HumanHandoffRequired || checkRep.Provider != "cloudflare" || checkRep.StatusCode != http.StatusForbidden {
		t.Fatalf("check_challenge report = %+v", checkRep)
	}
	checkSC := challengeStructured(t, checkResp)
	if checkSC["human_handoff_required"] != true || checkSC["provider"] != "cloudflare" {
		t.Fatalf("check_challenge structuredContent = %+v", checkSC)
	}

	// Clean page: explicit false, no challenge object, no handoff hint.
	resp = h.call(7, "navigate", map[string]any{"url": srv.URL + "/clean"})
	if h.isError(resp) {
		t.Fatalf("navigate /clean failed: %s", h.text(resp))
	}
	if text := h.text(resp); strings.Contains(text, "human_handoff_required") {
		t.Fatalf("clean navigate text = %q, want no handoff hint", text)
	}
	sc = challengeStructured(t, resp)
	if sc["human_handoff_required"] != false {
		t.Fatalf("clean structuredContent = %+v", sc)
	}
	if _, hasChallenge := sc["challenge"]; hasChallenge {
		t.Fatalf("clean structuredContent has challenge: %+v", sc)
	}
}
