package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

type consoleJSON struct {
	RuntimeEventsEnabled bool            `json:"runtime_events_enabled"`
	Messages             []consoleEntry  `json:"messages"`
	Errors               []pageErrorJSON `json:"errors"`
	Warning              string          `json:"warning"`
}

type consoleEntry struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type pageErrorJSON struct {
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Level  string `json:"level"`
	Text   string `json:"text"`
	URL    string `json:"url"`
	Stack  string `json:"stack"`
}

func getConsoleMessages(t *testing.T, h *harness, id int, args map[string]any) consoleJSON {
	t.Helper()
	text := callOKText(t, h, id, "list_console_messages", args)
	var out consoleJSON
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("console json: %v (%s)", err, text)
	}
	return out
}

func TestMCPConsoleMessagesIncludesErrors(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/errors"})
	var all consoleJSON
	for i := 0; i < 60; i++ {
		all = getConsoleMessages(t, h, 10+i, map[string]any{})
		hasBoom := false
		for _, e := range all.Errors {
			if strings.Contains(e.Text, "boom") {
				hasBoom = true
			}
		}
		if hasBoom {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !all.RuntimeEventsEnabled {
		t.Fatal("runtime_events_enabled = false, want true")
	}
	foundBad := false
	for _, m := range all.Messages {
		if m.Type == "error" && m.Text == "bad" {
			foundBad = true
		}
	}
	if !foundBad {
		t.Fatalf("messages = %+v, want error bad", all.Messages)
	}
	foundException, found404 := false, false
	for _, e := range all.Errors {
		if e.Kind == "exception" && strings.Contains(e.Text, "boom") {
			foundException = true
		}
		if e.Kind == "log" && e.Source == "network" && strings.Contains(e.Text, "404") {
			found404 = true
		}
	}
	if !foundException || !found404 {
		t.Fatalf("errors = %+v, want boom exception and 404 log", all.Errors)
	}

	onlyError := getConsoleMessages(t, h, 200, map[string]any{"levels": []string{"error"}})
	if len(onlyError.Messages) == 0 || len(onlyError.Errors) == 0 {
		t.Fatalf("levels=[error] = %+v", onlyError)
	}
	for _, m := range onlyError.Messages {
		if strings.ToLower(m.Type) != "error" {
			t.Errorf("levels=[error] returned message %+v", m)
		}
	}
	for _, e := range onlyError.Errors {
		if strings.ToLower(e.Level) != "error" {
			t.Errorf("levels=[error] returned error %+v", e)
		}
	}
	onlyLog := getConsoleMessages(t, h, 201, map[string]any{"levels": []string{"log"}})
	if len(onlyLog.Messages) != 0 || len(onlyLog.Errors) != 0 {
		t.Fatalf("levels=[log] = %+v, want empty", onlyLog)
	}
}

func TestMCPConsoleMessagesRuntimeDisabled(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{
		OutputDir: t.TempDir(),
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
		},
	})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/errors"})
	out := getConsoleMessages(t, h, 2, map[string]any{})
	if out.RuntimeEventsEnabled {
		t.Fatal("runtime_events_enabled = true, want false")
	}
	if len(out.Messages) != 0 || len(out.Errors) != 0 {
		t.Fatalf("messages/errors should be empty: %+v", out)
	}
	if !strings.Contains(out.Warning, "runtime events disabled") {
		t.Fatalf("warning = %q", out.Warning)
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
		t.Fatalf("server not alive: %q", got)
	}
}
