package mcp

import (
	"context"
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
