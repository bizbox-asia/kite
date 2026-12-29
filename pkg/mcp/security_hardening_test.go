package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestMCPRedactTelemetrySecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/secret" {
			w.Header().Set("Set-Cookie", "session=topsecretcookie; HttpOnly")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <script>
		    console.log("Bearer ghp_supersecret12345");
		    fetch("/secret", {
		      method: "POST",
		      headers: {
		        "Authorization": "Bearer secret-jwt-token",
		        "X-Api-Key": "sk-live-9999"
		      },
		      body: "token=secret"
		    });
		  </script>
		</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{
		OutputDir: t.TempDir(),
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
			kite.WithRuntimeEvents(true),
		},
	})
	defer h.stop()
	h.initialize()

	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})
	callOKText(t, h, 2, "wait", map[string]any{"network_idle": true})

	netOut := callOKText(t, h, 3, "list_network_requests", map[string]any{})
	for _, leaked := range []string{"secret-jwt-token", "sk-live-9999", "topsecretcookie"} {
		if strings.Contains(netOut, leaked) {
			t.Fatalf("network telemetry leaked secret %q:\n%s", leaked, netOut)
		}
	}
	if !strings.Contains(netOut, "[redacted]") {
		t.Fatalf("expected [redacted] in network telemetry:\n%s", netOut)
	}

	conOut := callOKText(t, h, 4, "list_console_messages", map[string]any{})
	if strings.Contains(conOut, "ghp_supersecret12345") {
		t.Fatalf("console telemetry leaked bearer token:\n%s", conOut)
	}
	if !strings.Contains(conOut, "[redacted]") {
		t.Fatalf("expected [redacted] in console telemetry:\n%s", conOut)
	}
}

func TestMCPURLPolicySSRF(t *testing.T) {
	srv := New(Options{OutputDir: t.TempDir()})
	ctx := context.Background()

	blocked := []string{
		"http://127.0.0.1:8080/",
		"http://localhost:8080/",
		"http://10.0.0.1/",
		"http://192.168.1.1/",
		"http://169.254.169.254/latest/meta-data/",
		"http://metadata.google.internal/",
		"file:///etc/passwd",
	}
	for _, u := range blocked {
		res, rpcErr := srv.callTool(ctx, "navigate", map[string]any{"url": u})
		if rpcErr != nil || !res.IsError {
			t.Fatalf("navigate(%q) should be blocked when AllowPrivateNet=false, got res=%+v err=%v", u, res, rpcErr)
		}
		resTab, rpcErr := srv.callTool(ctx, "tabs", map[string]any{"action": "new", "url": u})
		if rpcErr != nil || !resTab.IsError {
			t.Fatalf("tabs new(%q) should be blocked when AllowPrivateNet=false, got res=%+v err=%v", u, resTab, rpcErr)
		}
	}

	if err := validateNavigationURL("https://example.com/path", false); err != nil {
		t.Fatalf("public https URL should be allowed: %v", err)
	}
	if err := validateNavigationURL("http://127.0.0.1:8080/", true); err != nil {
		t.Fatalf("loopback should be allowed when AllowPrivateNet=true: %v", err)
	}
}

func TestPathPolicyReadFileCap(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "huge.bin")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(33 * 1024 * 1024); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	p := PathPolicy{Root: dir}
	if _, _, err := p.ReadFile("huge.bin"); err == nil {
		t.Fatal("expected ReadFile to reject >32 MiB file")
	}
}

func TestRedactNetworkEntryTreatsValidUTF8AsText(t *testing.T) {
	payload := []byte(`{"token":"supersecret"}`)
	e := redactNetworkEntry(kite.NetworkEntry{
		URL:        "https://example.com/x",
		MimeType:   "application/octet-stream",
		BodyBase64: true,
		Body:       base64.StdEncoding.EncodeToString(payload),
	})
	decoded, err := base64.StdEncoding.DecodeString(e.Body)
	if err != nil {
		t.Fatalf("redacted body no longer valid base64: %v", err)
	}
	if strings.Contains(string(decoded), "supersecret") || !strings.Contains(string(decoded), "[redacted]") {
		t.Fatalf("valid UTF-8 octet-stream body not redacted: %s", decoded)
	}
}

func TestActRedactsConsoleAndNetworkErrors(t *testing.T) {
	const secret = "actsecret123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<button id="leak" onclick="console.error('token=actsecret123'); fetch('/missing?token=actsecret123')">Leak</button>
</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})
	snapText := callOKText(t, h, 2, "snapshot", map[string]any{})
	ref := refFor(t, snapText, `button "Leak"`)
	res := h.call(3, "act", map[string]any{"action": "click", "ref": ref, "snapshot": false})
	if h.isError(res) {
		t.Fatalf("act failed: %s", h.text(res))
	}
	out := h.text(res)
	if strings.Contains(out, secret) {
		t.Fatalf("act result leaked secret: %s", out)
	}
	if !strings.Contains(out, "[redacted]") {
		t.Fatalf("act result missing redaction marker: %s", out)
	}
	if !strings.Contains(out, "consoleErrors") || !strings.Contains(out, "networkErrors") {
		t.Fatalf("act result missing collected errors: %s", out)
	}

	// IncludeSecrets keeps raw values.
	h2, _ := newHarnessWith(t, Options{OutputDir: t.TempDir(), IncludeSecrets: true})
	defer h2.stop()
	h2.initialize()
	callOKText(t, h2, 1, "navigate", map[string]any{"url": srv.URL})
	snap2 := callOKText(t, h2, 2, "snapshot", map[string]any{})
	ref2 := refFor(t, snap2, `button "Leak"`)
	out2 := callOKText(t, h2, 3, "act", map[string]any{"action": "click", "ref": ref2, "snapshot": false})
	if !strings.Contains(out2, secret) {
		t.Fatalf("IncludeSecrets act result lost secret: %s", out2)
	}
}

func TestProfileExportRedactsIdentity(t *testing.T) {
	profRoot := t.TempDir()
	outDir := t.TempDir()
	profDir := filepath.Join(profRoot, "p1")
	if err := os.MkdirAll(profDir, 0o700); err != nil {
		t.Fatal(err)
	}
	idJSON, _ := json.Marshal(map[string]any{
		"version":   1,
		"profileId": "p1",
		"proxy":     "http://alice:supersecret@proxy.example.com:8080",
		"headers":   map[string]string{"Authorization": "Bearer topsecret"},
	})
	if err := os.WriteFile(filepath.Join(profDir, "kite-profile.json"), idJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	h, _ := newHarnessWith(t, Options{OutputDir: outDir, ProfileRoot: profRoot})
	defer h.stop()
	h.initialize()

	text := callOKText(t, h, 1, "profile_export", map[string]any{"dir": "p1"})
	if strings.Contains(text, "supersecret") || strings.Contains(text, "topsecret") {
		t.Fatalf("profile_export stdout leaked secrets: %s", text)
	}
	if !strings.Contains(text, "[redacted]") {
		t.Fatalf("profile_export stdout missing redaction marker: %s", text)
	}
	if res := h.call(2, "profile_export", map[string]any{"dir": "p1", "out": "exported/profile.json"}); h.isError(res) {
		t.Fatalf("profile_export out failed: %s", h.text(res))
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "exported", "profile.json"))
	if err != nil {
		t.Fatalf("read exported profile: %v", err)
	}
	if strings.Contains(string(raw), "supersecret") || strings.Contains(string(raw), "topsecret") {
		t.Fatalf("profile_export file leaked secrets: %s", raw)
	}
}

func TestTabsListRedactsURLAndTitle(t *testing.T) {
	const secret = "tabsecret123"
	h, baseURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": baseURL + "/?token=" + secret})
	callOKText(t, h, 2, "evaluate", map[string]any{"script": "document.title = 'token=" + secret + "'"})
	list := callOKText(t, h, 3, "tabs", map[string]any{"action": "list"})
	if strings.Contains(list, secret) {
		t.Fatalf("tabs list leaked secret: %s", list)
	}
	if !strings.Contains(list, "[redacted]") {
		t.Fatalf("tabs list missing redaction marker: %s", list)
	}
}

func TestLoadStateToolRejectsTraversalAndSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	state := `{"version":1,"cookies":[],"origins":[]}`
	if err := os.WriteFile(filepath.Join(outside, "state.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ok.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	symlinkOK := os.Symlink(filepath.Join(outside, "state.json"), filepath.Join(root, "link.json")) == nil

	h, baseURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": baseURL})

	if res := h.call(2, "load_state", map[string]any{"path": "../escape.json"}); !h.isError(res) {
		t.Fatalf("load_state traversal succeeded unexpectedly: %s", h.text(res))
	} else if !strings.Contains(h.text(res), "escape") {
		t.Fatalf("load_state traversal error = %q, want escape error", h.text(res))
	}
	if res := h.call(3, "load_state", map[string]any{"path": "ok.json"}); h.isError(res) {
		t.Fatalf("load_state valid file failed: %s", h.text(res))
	}
	if symlinkOK {
		if res := h.call(4, "load_state", map[string]any{"path": "link.json"}); !h.isError(res) {
			t.Fatalf("load_state symlink escape succeeded unexpectedly: %s", h.text(res))
		}
	} else {
		t.Log("symlink creation unavailable; skipped symlink escape assertion")
	}
}

func TestLighthouseSymlinkParentRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "lh")); err != nil {
		t.Skipf("symlink requires Developer Mode or admin on Windows: %v", err)
	}
	pp := PathPolicy{Root: root}
	if _, err := pp.WriteFile("lh/report.json", []byte(`{"ok":true}`)); err == nil {
		t.Fatal("WriteFile through symlink parent escaping root should fail")
	}
	// A regular parent inside root still works.
	if _, err := pp.WriteFile("reports/report.json", []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("WriteFile inside root failed: %v", err)
	}
}

func TestScreenshotInlineOmissionNotice(t *testing.T) {
	small := deliverScreenshot("screenshots/a.png", []byte{1, 2, 3}, "png")
	if len(small.Content) != 2 || small.Content[1].Type != "image" || small.Content[1].MimeType != "image/png" {
		t.Fatalf("small screenshot result = %+v", small)
	}
	bigData := make([]byte, maxInlineScreenshotBytes+1)
	big := deliverScreenshot("screenshots/big.png", bigData, "png")
	if len(big.Content) != 1 {
		t.Fatalf("big screenshot should only have text content: %+v", big)
	}
	msg := big.Content[0].Text
	for _, want := range []string{"inline image omitted", "2097153", "2097152", "format=jpeg/webp"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("omission notice %q missing %q", msg, want)
		}
	}
}

func TestResourcesTemplatesList(t *testing.T) {
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	h.send(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "resources/templates/list"})
	resp := h.recv()
	result, _ := resp["result"].(map[string]any)
	raw, _ := json.Marshal(result["resourceTemplates"])
	if !strings.Contains(string(raw), "kite://artifacts/{path}") {
		t.Fatalf("resources/templates/list = %s", raw)
	}
}
