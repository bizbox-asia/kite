package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func TestMCPOfflineProtocolAndHelpers(t *testing.T) {
	s := New(Options{})
	in := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"unknown/method"}`,
		`{bad json`,
	}, "\n") + "\n")
	var out bytes.Buffer
	if err := s.Serve(context.Background(), in, &out); err != nil {
		t.Fatalf("Serve err=%v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 responses, got %d:\n%s", len(lines), out.String())
	}

	var listResp struct {
		Result struct {
			Tools []Tool `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Result.Tools) < 60 {
		t.Fatalf("tools/list count = %d", len(listResp.Result.Tools))
	}

	if !strings.Contains(lines[3], "-32601") || !strings.Contains(lines[4], "-32700") {
		t.Fatalf("unexpected error responses: %v | %v", lines[3], lines[4])
	}

	if v, err := argString(map[string]any{"k": "val"}, "k"); err != nil || v != "val" {
		t.Fatalf("argString = %q err=%v", v, err)
	}
	if _, err := argString(map[string]any{}, "k"); err == nil {
		t.Fatal("argString should fail on missing key")
	}
	if n, ok := numberArg(map[string]any{"n": json.Number("12")}, "n"); !ok || n != 12 {
		t.Fatalf("numberArg = %v ok=%v", n, ok)
	}
	if !isHTTP("https://example.com") || isHTTP("ftp://example.com") {
		t.Fatal("isHTTP mismatch")
	}
	if _, err := validatePDFFileName("report"); err != nil {
		t.Fatalf("validatePDFFileName = %v", err)
	}
}

func TestMCPCancelledNotification(t *testing.T) {
	s := New(Options{})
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

	_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"})
	var initResp map[string]any
	if err := dec.Decode(&initResp); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_ = enc.Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      10,
		"method":  "tools/call",
		"params":  map[string]any{"name": "wait", "arguments": map[string]any{"time": 10}},
	})
	time.Sleep(50 * time.Millisecond)
	_ = enc.Encode(map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/cancelled",
		"params":  map[string]any{"requestId": 10},
	})

	var cancelResp map[string]any
	if err := dec.Decode(&cancelResp); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	_ = inW.Close()
	<-done

	if elapsed > 2*time.Second {
		t.Fatalf("cancelled wait took %s, expected prompt cancellation", elapsed)
	}
	raw, _ := json.Marshal(cancelResp)
	if !strings.Contains(string(raw), "context canceled") {
		t.Fatalf("expected context canceled in response, got %s", raw)
	}
}

func TestMCPConcurrentToolsCall(t *testing.T) {
	s := New(Options{})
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

	_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"})
	var initResp map[string]any
	if err := dec.Decode(&initResp); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_ = enc.Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params":  map[string]any{"name": "wait", "arguments": map[string]any{"time": 0.25}},
	})
	_ = enc.Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params":  map[string]any{"name": "wait", "arguments": map[string]any{"time": 0.25}},
	})

	var r1, r2 map[string]any
	if err := dec.Decode(&r1); err != nil {
		t.Fatal(err)
	}
	if err := dec.Decode(&r2); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	_ = inW.Close()
	<-done

	if elapsed > 420*time.Millisecond {
		t.Fatalf("two 250ms waits took %s, expected concurrent execution", elapsed)
	}
}
