package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writePolicyFile(t *testing.T, dir, content string) string {
	t.Helper()
	p := filepath.Join(dir, "kite.policy.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write policy: %v", err)
	}
	return p
}

func policyErrorCode(res ToolResult) string {
	sc, _ := res.StructuredContent.(map[string]any)
	code, _ := sc["code"].(string)
	return code
}

func TestPolicyLoadRejectsUnknownKeysAndBadVersion(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content string
		wantSub string
	}{
		{
			name:    "unknown top-level key",
			content: `{"version":1,"bogus":true}`,
			wantSub: "bogus",
		},
		{
			name:    "unknown nested key",
			content: `{"version":1,"tools":{"allow":["read"],"alow":["x"]}}`,
			wantSub: "alow",
		},
		{
			name:    "missing version",
			content: `{"tools":{"allow":["read"]}}`,
			wantSub: "version",
		},
		{
			name:    "unsupported version",
			content: `{"version":2}`,
			wantSub: "version",
		},
		{
			name:    "negative limit",
			content: `{"version":1,"limits":{"max_sessions":-1}}`,
			wantSub: "max_sessions",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := writePolicyFile(t, dir, tc.content)
			_, err := LoadPolicyFile(p)
			if err == nil {
				t.Fatalf("LoadPolicyFile(%s) succeeded, want error containing %q", tc.name, tc.wantSub)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantSub)) {
				t.Fatalf("LoadPolicyFile(%s) error = %v, want mention of %q", tc.name, err, tc.wantSub)
			}
		})
	}
}

func TestPolicyDeniedToolReturnsPolicyDeniedAndNeverRunsHandler(t *testing.T) {
	dir := t.TempDir()
	p := writePolicyFile(t, dir, `{"version":1,"tools":{"deny":["extract"]}}`)
	s := New(Options{OutputDir: t.TempDir(), PolicyPath: p, Stderr: io.Discard})
	defer func() { _ = s.Close() }()

	res, rpcErr := s.callTool(context.Background(), "extract", map[string]any{"mode": "tables"})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v, want tool error result", rpcErr)
	}
	if !res.IsError {
		t.Fatalf("denied extract succeeded: %+v", res)
	}
	if got := policyErrorCode(res); got != "policy_denied" {
		t.Fatalf("error code = %q, want policy_denied (%+v)", got, res.StructuredContent)
	}
	sc, _ := res.StructuredContent.(map[string]any)
	raw, _ := json.Marshal(sc)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	if actions, _ := decoded["next_actions"].([]any); len(actions) == 0 {
		t.Fatalf("policy_denied missing next_actions: %+v", sc)
	}
	if s.activeBrowser() != nil {
		t.Fatal("handler ran and launched a browser despite policy denial")
	}
}

func TestPolicyToolsAllowDefaultDenyAndReloadOnMtime(t *testing.T) {
	dir := t.TempDir()
	p := writePolicyFile(t, dir, `{"version":1,"tools":{"allow":["navigate","read","extract"]}}`)
	s := New(Options{OutputDir: t.TempDir(), PolicyPath: p, Stderr: io.Discard})
	defer func() { _ = s.Close() }()

	// Non-empty allow list means default-deny.
	res, rpcErr := s.callTool(context.Background(), "kite_capabilities", map[string]any{})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	if !res.IsError || policyErrorCode(res) != "policy_denied" {
		t.Fatalf("default-deny failed: isError=%v sc=%+v", res.IsError, res.StructuredContent)
	}

	// Deny always wins over allow.
	p2 := writePolicyFile(t, dir, `{"version":1,"tools":{"allow":["kite_capabilities"],"deny":["kite_capabilities"]}}`)
	if _, err := LoadPolicyFile(p2); err != nil {
		t.Fatalf("load policy: %v", err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(p2, future, future); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	res, _ = s.callTool(context.Background(), "kite_capabilities", map[string]any{})
	if !res.IsError || policyErrorCode(res) != "policy_denied" {
		t.Fatalf("deny-wins failed: isError=%v sc=%+v", res.IsError, res.StructuredContent)
	}

	// Editing the file takes effect on the next call without restart.
	writePolicyFile(t, dir, `{"version":1,"tools":{"allow":["kite_capabilities"]}}`)
	future = future.Add(2 * time.Second)
	if err := os.Chtimes(p2, future, future); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	res, _ = s.callTool(context.Background(), "kite_capabilities", map[string]any{})
	if res.IsError || rpcErr != nil {
		t.Fatalf("reloaded policy still denied: %+v", res)
	}
}

func TestPolicyHostAllowBlocksNavigateAndRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redir" {
			target := "http://" + strings.Replace(r.Host, "127.0.0.1", "localhost", 1) + "/ok"
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><title>Policy</title></head><body><h1>OK</h1></body></html>`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	p := writePolicyFile(t, dir, `{"version":1,"hosts":{"allow":["127.0.0.1"]}}`)
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir(), PolicyPath: p})
	defer h.stop()
	h.initialize()

	otherHostURL := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	resp := h.call(1, "navigate", map[string]any{"url": otherHostURL})
	if !h.isError(resp) {
		t.Fatalf("navigate to host outside hosts.allow succeeded: %s", h.text(resp))
	}
	sc := diagnoseStructured(t, h, resp)
	if sc["code"] != "policy_denied" {
		t.Fatalf("outside-host code = %v, want policy_denied (%+v)", sc["code"], sc)
	}

	callOKText(t, h, 2, "navigate", map[string]any{"url": srv.URL + "/ok"})

	resp = h.call(3, "navigate", map[string]any{"url": srv.URL + "/redir"})
	if !h.isError(resp) {
		t.Fatalf("redirect to host outside hosts.allow succeeded: %s", h.text(resp))
	}
	sc = diagnoseStructured(t, h, resp)
	if sc["code"] != "policy_denied" {
		t.Fatalf("redirect code = %v, want policy_denied (%+v)", sc["code"], sc)
	}
}

func TestPolicyCannotEnablePrivateNetWhenFlagOff(t *testing.T) {
	dir := t.TempDir()
	p := writePolicyFile(t, dir, `{"version":1,"hosts":{"allow":["*"],"allow_private_net":true}}`)
	s := New(Options{OutputDir: t.TempDir(), PolicyPath: p, AllowPrivateNet: false, Stderr: io.Discard})
	defer func() { _ = s.Close() }()

	res, rpcErr := s.callTool(context.Background(), "navigate", map[string]any{"url": "http://127.0.0.1:1/"})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	if !res.IsError {
		t.Fatalf("policy enabled private net despite CLI flag off: %+v", res)
	}
	if got := policyErrorCode(res); got != "policy_denied" {
		t.Fatalf("code = %q, want policy_denied (%+v)", got, res.StructuredContent)
	}
	if s.effectiveAllowPrivateNet() {
		t.Fatal("effective allow_private_net = true when CLI flag is off")
	}
}

func TestPolicyPathsLimitsAndSecretsNarrowEffectiveConfig(t *testing.T) {
	base := t.TempDir()
	dir := t.TempDir()
	p := writePolicyFile(t, dir, `{"version":1,"paths":{"output_dir":"narrow"},"limits":{"max_sessions":2,"max_pages":5,"max_body_bytes":4096},"secrets":{"include":false}}`)
	s := New(Options{
		OutputDir:       base,
		PolicyPath:      p,
		MaxSessions:     8,
		MaxBodyBytes:    65536,
		CaptureBodies:   true,
		IncludeSecrets:  true,
		AllowPrivateNet: false,
		Stderr:          io.Discard,
	})
	defer func() { _ = s.Close() }()

	wantRoot := filepath.Join(base, "narrow")
	if root, err := s.pathPolicy().rootDir(); err != nil || filepath.Clean(root) != filepath.Clean(wantRoot) {
		t.Fatalf("effective output root = %q, err=%v; want %q", root, err, wantRoot)
	}
	if _, err := s.pathPolicy().WriteFile("x.txt", []byte("hi")); err != nil {
		t.Fatalf("write under narrowed output dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wantRoot, "x.txt")); err != nil {
		t.Fatalf("expected file under narrowed root: %v", err)
	}
	cap := s.capabilities()
	if !cap.Policy.Active {
		t.Fatal("capabilities policy.active = false, want true")
	}
	if cap.Flags.MaxSessions != 2 {
		t.Fatalf("capabilities flags.max_sessions = %d, want 2", cap.Flags.MaxSessions)
	}
	if cap.Limits.MaxPages != 5 || cap.Limits.MaxBodyBytes != 4096 {
		t.Fatalf("capabilities limits = %+v, want max_pages=5 max_body_bytes=4096", cap.Limits)
	}
	if cap.Flags.IncludeSecrets {
		t.Fatal("policy secrets.include=false did not narrow capabilities include_secrets")
	}
	if s.includeSecrets() {
		t.Fatal("effective includeSecrets = true, want false")
	}
}

func TestPolicyOutputDirOutsideCLIRootFailsClosed(t *testing.T) {
	base := t.TempDir()
	other := t.TempDir()
	dir := t.TempDir()
	p := writePolicyFile(t, dir, fmt.Sprintf(`{"version":1,"paths":{"output_dir":%q}}`, other))
	s := New(Options{OutputDir: base, PolicyPath: p, Stderr: io.Discard})
	defer func() { _ = s.Close() }()

	if _, err := s.pathPolicy().WriteFile("escape.txt", []byte("x")); err == nil {
		t.Fatal("write succeeded even though policy output_dir is outside --output-dir")
	}
}
