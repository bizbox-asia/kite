package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func readAuditLines(t *testing.T, paths ...string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var entry map[string]any
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				f.Close()
				t.Fatalf("audit line %q invalid JSON: %v", line, err)
			}
			out = append(out, entry)
		}
		if err := sc.Err(); err != nil {
			f.Close()
			t.Fatalf("scan %s: %v", path, err)
		}
		_ = f.Close()
	}
	return out
}

func TestAuditLoggerRotationRedactionAndMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit", "kite.jsonl")

	logger := newAuditLogger(path, 600, 3)
	if logger == nil {
		t.Fatal("newAuditLogger returned nil")
	}
	for i := 0; i < 8; i++ {
		logger.log(auditEntry{
			Event:     "tools/call",
			Tool:      "evaluate",
			Session:   "default",
			Result:    "ok",
			ErrorCode: "",
			Bytes:     20,
		})
	}
	logger.log(auditEntry{
		Event:     "ssrf_blocked",
		Tool:      "navigate",
		Session:   "secret:sk-test1234567890abc",
		Result:    "denied",
		ErrorCode: "policy_denied",
		Rule:      "ssrf_private_net",
		Target:    "http://alice:secretpass@127.0.0.1:8080/?api_key=supersecret123",
	})
	logger.close()

	rotated, err := filepath.Glob(path + "*")
	if err != nil {
		t.Fatal(err)
	}
	if len(rotated) < 2 || len(rotated) > 4 {
		t.Fatalf("rotated files = %v, want current + 1..3 rotated", rotated)
	}
	lines := readAuditLines(t, rotated...)
	if len(lines) != 9 {
		t.Fatalf("audit entries = %d, want 9", len(lines))
	}
	seenSeq := map[float64]bool{}
	for _, line := range lines {
		seq, _ := line["seq"].(float64)
		if seq <= 0 || seenSeq[seq] {
			t.Fatalf("bad or duplicate seq %v in %+v", line["seq"], line)
		}
		seenSeq[seq] = true
	}
	var allRaw strings.Builder
	for _, p := range rotated {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read audit file %s: %v", p, err)
		}
		allRaw.Write(b)
	}
	if strings.Contains(allRaw.String(), "secretpass") || strings.Contains(allRaw.String(), "supersecret123") || strings.Contains(allRaw.String(), "sk-test1234567890abc") {
		t.Fatalf("secret leaked into audit log: %s", allRaw.String())
	}
	if st, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("audit file mode = %o, want 600", st.Mode().Perm())
	}
}

func newAuditHarness(t *testing.T, opts Options) *harness {
	t.Helper()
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

func TestAuditLogToolCallsAndDenials(t *testing.T) {
	auditPath := filepath.Join(t.TempDir(), "audit", "calls.jsonl")
	h := newAuditHarness(t, Options{
		OutputDir:       t.TempDir(),
		AllowPrivateNet: false,
		Stderr:          io.Discard,
		AuditLog:        auditPath,
		AuditMaxMB:      10,
	})
	h.initialize()

	callOKText(t, h, 1, "evaluate", map[string]any{"script": "1+1"})
	badPath := h.call(2, "snapshot", map[string]any{"save_to": "../escape.txt"})
	if !h.isError(badPath) {
		t.Fatalf("snapshot traversal succeeded: %s", h.text(badPath))
	}
	ssrf := h.call(3, "navigate", map[string]any{"url": "http://alice:secretpass@127.0.0.1:8080/path?api_key=supersecret123"})
	if !h.isError(ssrf) {
		t.Fatalf("SSRF navigate succeeded: %s", h.text(ssrf))
	}
	h.stop()

	raw, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	for _, secret := range []string{"secretpass", "supersecret123"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("secret %q leaked into audit log: %s", secret, raw)
		}
	}
	lines := readAuditLines(t, auditPath)
	callCount := 0
	var pathEvent, ssrfEvent map[string]any
	for _, line := range lines {
		event, _ := line["event"].(string)
		switch event {
		case "tools/call":
			callCount++
			if ts, _ := line["ts"].(string); ts == "" {
				t.Errorf("tools/call missing ts: %+v", line)
			}
			if _, ok := line["duration_ms"]; !ok {
				t.Errorf("tools/call missing duration_ms: %+v", line)
			}
			if _, ok := line["bytes"]; !ok {
				t.Errorf("tools/call missing bytes: %+v", line)
			}
			switch line["tool"] {
			case "evaluate":
				if line["result"] != "ok" || line["error_code"] != "" {
					t.Errorf("evaluate audit line = %+v, want ok with empty error_code", line)
				}
			case "snapshot":
				if line["result"] != "error" || line["error_code"] != "path_rejected" {
					t.Errorf("snapshot audit line = %+v, want path_rejected", line)
				}
			case "navigate":
				// one ok navigate and one SSRF navigate
			}
		case "path_rejected":
			pathEvent = line
		case "ssrf_blocked":
			ssrfEvent = line
		}
	}
	if callCount != 3 {
		t.Fatalf("tools/call audit lines = %d, want 3 (%+v)", callCount, lines)
	}
	if pathEvent == nil {
		t.Fatalf("missing path_rejected event: %+v", lines)
	}
	if rule, _ := pathEvent["rule"].(string); rule == "" {
		t.Errorf("path_rejected missing rule: %+v", pathEvent)
	}
	if target, _ := pathEvent["target"].(string); !strings.Contains(target, "../escape.txt") {
		t.Errorf("path_rejected target = %q, want traversal target", target)
	}
	if ssrfEvent == nil {
		t.Fatalf("missing ssrf_blocked event: %+v", lines)
	}
	if rule, _ := ssrfEvent["rule"].(string); rule == "" {
		t.Errorf("ssrf_blocked missing rule: %+v", ssrfEvent)
	}
	if target, _ := ssrfEvent["target"].(string); !strings.Contains(target, "127.0.0.1") || !strings.Contains(target, "[redacted]") {
		t.Errorf("ssrf_blocked target = %q, want redacted loopback target", target)
	}
}

func TestAuditLogPanicProducesOneLine(t *testing.T) {
	auditPath := filepath.Join(t.TempDir(), "panic.jsonl")
	s := New(Options{OutputDir: t.TempDir(), AllowPrivateNet: true, Stderr: io.Discard, AuditLog: auditPath})
	s.launchBrowser = func(ctx context.Context, opts ...kite.Option) (*kite.Browser, error) {
		panic("kaboom")
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := s.Serve(context.Background(), inR, outW)
		_ = outW.Close()
		done <- err
	}()
	enc := json.NewEncoder(inW)
	dec := json.NewDecoder(outR)
	if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}); err != nil {
		t.Fatal(err)
	}
	var initResp map[string]any
	if err := dec.Decode(&initResp); err != nil {
		t.Fatal(err)
	}
	if err := enc.Encode(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": "navigate", "arguments": map[string]any{"url": "https://example.com"}},
	}); err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if err := dec.Decode(&resp); err != nil {
		t.Fatalf("decode panic response: %v", err)
	}
	_ = inW.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not stop")
	}
	lines := readAuditLines(t, auditPath)
	if len(lines) != 1 {
		t.Fatalf("audit lines after panic = %d, want 1 (%+v)", len(lines), lines)
	}
	if lines[0]["event"] != "tools/call" || lines[0]["tool"] != "navigate" || lines[0]["result"] != "error" || lines[0]["error_code"] != "internal" {
		t.Fatalf("panic audit line = %+v", lines[0])
	}
}
