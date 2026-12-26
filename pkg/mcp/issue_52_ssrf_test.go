package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/pkg/kite"
)

func newHarnessWithNetworkPolicy(t *testing.T, opts Options) *harness {
	t.Helper()
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	if opts.BrowserOptions == nil {
		opts.BrowserOptions = []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
			kite.WithRuntimeEvents(true),
		}
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := New(opts)
	done := make(chan error, 1)
	go func() {
		err := s.Serve(context.Background(), inR, outW)
		_ = outW.Close()
		done <- err
	}()
	return &harness{t: t, enc: json.NewEncoder(inW), dec: json.NewDecoder(outR), inW: inW, done: done}
}

func TestIssue52SSRFRedirectGuardBlocksAndAllows(t *testing.T) {
	var hits atomic.Int64
	secret := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = fmt.Fprint(w, "INTERNAL-SECRET")
	}))
	defer secret.Close()

	// Blocked by default (AllowPrivateNet=false).
	h := newHarnessWithNetworkPolicy(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "route", map[string]any{
		"pattern": "https://93.184.216.34/redir",
		"status":  302,
		"headers": map[string]any{"Location": secret.URL + "/secret"},
	})
	resp := h.call(2, "navigate", map[string]any{"url": "https://93.184.216.34/redir"})
	if !h.isError(resp) {
		t.Fatalf("redirect to loopback succeeded, want error: %+v", resp)
	}
	msg := h.text(resp)
	if !strings.Contains(msg, "--allow-private-net") {
		t.Fatalf("blocked redirect error = %q, want --allow-private-net hint", msg)
	}
	if !strings.Contains(msg, "127.0.0.1") {
		t.Fatalf("blocked redirect error = %q, want blocked IP", msg)
	}
	rawResp, _ := json.Marshal(resp["result"])
	if !strings.Contains(string(rawResp), `"code":"policy_denied"`) {
		t.Fatalf("blocked redirect result = %s, want structured policy_denied", rawResp)
	}
	if hits.Load() != 0 {
		t.Fatalf("redirect target was contacted %d times, want 0 (must fail before loading)", hits.Load())
	}

	callOKText(t, h, 3, "route", map[string]any{
		"pattern": "https://93.184.216.34/tabs-redir",
		"status":  302,
		"headers": map[string]any{"Location": secret.URL + "/secret-tabs"},
	})
	tabsMsg := callErrorText(t, h, 4, "tabs", map[string]any{"action": "new", "url": "https://93.184.216.34/tabs-redir"})
	if !strings.Contains(tabsMsg, "--allow-private-net") || !strings.Contains(tabsMsg, "127.0.0.1") {
		t.Fatalf("tabs new blocked redirect error = %q, want --allow-private-net and blocked IP", tabsMsg)
	}
	if hits.Load() != 0 {
		t.Fatalf("tabs new redirect target was contacted %d times, want 0", hits.Load())
	}

	// Allowed with AllowPrivateNet=true.
	h2 := newHarnessWithNetworkPolicy(t, Options{
		OutputDir:       t.TempDir(),
		AllowPrivateNet: true,
	})
	defer h2.stop()
	h2.initialize()
	callOKText(t, h2, 1, "route", map[string]any{
		"pattern": "https://93.184.216.34/allowed",
		"status":  302,
		"headers": map[string]any{"Location": secret.URL + "/allowed"},
	})
	callOKText(t, h2, 2, "navigate", map[string]any{"url": "https://93.184.216.34/allowed"})
	body := callOKText(t, h2, 3, "evaluate", map[string]any{"script": "document.body.innerText"})
	if !strings.Contains(body, "INTERNAL-SECRET") {
		t.Fatalf("redirect target body = %q, want INTERNAL-SECRET", body)
	}
	if hits.Load() == 0 {
		t.Fatal("allowed redirect never contacted target")
	}
}

func TestIssue52SSRFValidationFailsClosedOnDNSFailure(t *testing.T) {
	err := validateNavigationURL("http://definitely-not-a-real-host.invalid/", false)
	if err == nil {
		t.Fatal("validateNavigationURL accepted unresolvable host, want fail-closed error")
	}
	if !strings.Contains(err.Error(), "--allow-private-net") {
		t.Fatalf("DNS failure error = %q, want --allow-private-net hint", err)
	}
	for _, raw := range []string{"http://127.0.0.1/", "http://[::1]/", "http://10.0.0.1/", "http://169.254.169.254/", "http://100.64.0.1/"} {
		if err := validateNavigationURL(raw, false); err == nil {
			t.Errorf("validateNavigationURL(%q,false) = nil, want blocked", raw)
		}
	}
}
