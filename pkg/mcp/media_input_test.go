package mcp

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPScreenshotInline(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/form"})
	resp := h.call(2, "screenshot", map[string]any{"name": "inline-shot", "inline": true})
	if h.isError(resp) {
		t.Fatalf("screenshot inline failed: %s", h.text(resp))
	}
	raw, err := json.Marshal(resp["result"])
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Data     string `json:"data"`
			MimeType string `json:"mimeType"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Content) != 2 {
		t.Fatalf("content len = %d, want 2 (text + image): %+v", len(res.Content), res.Content)
	}
	if res.Content[0].Type != "text" || !strings.Contains(res.Content[0].Text, "Saved to ") {
		t.Fatalf("first block = %+v", res.Content[0])
	}
	img := res.Content[1]
	if img.Type != "image" || img.MimeType != "image/png" || img.Data == "" {
		t.Fatalf("image block = %+v", img)
	}
	decoded, err := base64.StdEncoding.DecodeString(img.Data)
	if err != nil || len(decoded) < 8 || string(decoded[:4]) != "\x89PNG" {
		t.Fatalf("invalid PNG base64 (len=%d err=%v)", len(decoded), err)
	}
}

func TestMCPTypeToolUnicode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <input id="box" type="text" aria-label="Message" />
		</body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	ref := ""
	for _, line := range strings.Split(snap, "\n") {
		if strings.Contains(line, "textbox") {
			if idx := strings.Index(line, "[ref="); idx >= 0 {
				rest := line[idx+5:]
				if end := strings.Index(rest, "]"); end > 0 {
					ref = rest[:end]
					break
				}
			}
		}
	}
	if ref == "" {
		t.Fatalf("no textbox ref in snapshot:\n%s", snap)
	}

	callOKText(t, h, 3, "type", map[string]any{"ref": ref, "text": "Xin chào "})
	callOKText(t, h, 4, "type", map[string]any{"text": "日本語 🚀"})
	got := callOKText(t, h, 5, "evaluate", map[string]any{"script": "document.getElementById('box').value"})
	if got != "Xin chào 日本語 🚀" {
		t.Fatalf("typed value = %q, want %q", got, "Xin chào 日本語 🚀")
	}
}
