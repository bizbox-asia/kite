package mcp

import (
	"net/http"
	"net/http/httptest"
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
