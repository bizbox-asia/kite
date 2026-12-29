package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestSessionManagementToolsSerializedAndContextCancellable(t *testing.T) {
	for _, name := range []string{"session", "tabs", "close_browser"} {
		if !isSessionManagementTool(name) {
			t.Errorf("isSessionManagementTool(%q) = false, want true", name)
		}
	}
	if isSessionManagementTool("navigate") {
		t.Error("navigate should not be serialized by the session management lock")
	}

	s := New(Options{OutputDir: t.TempDir()})
	release, err := s.acquireSessionToolLock(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	type outcome struct {
		res    ToolResult
		rpcErr *rpcError
	}
	outCh := make(chan outcome, 1)
	go func() {
		res, rpcErr := s.callTool(ctx, "session", map[string]any{"action": "list"})
		outCh <- outcome{res, rpcErr}
	}()

	select {
	case o := <-outCh:
		t.Fatalf("session call did not wait for the management lock: %+v %+v", o.res, o.rpcErr)
	case <-time.After(150 * time.Millisecond):
	}
	cancel()
	select {
	case o := <-outCh:
		if o.rpcErr != nil || !o.res.IsError || !strings.Contains(o.res.Content[0].Text, "context canceled") {
			t.Fatalf("canceled lock wait = res=%+v rpcErr=%v", o.res, o.rpcErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("session call did not return promptly after context cancellation")
	}
	release()

	res, rpcErr := s.callTool(context.Background(), "session", map[string]any{"action": "list"})
	if rpcErr != nil || res.IsError {
		t.Fatalf("session list after release failed: res=%+v rpcErr=%v", res, rpcErr)
	}
}

func TestServePanicRecoveryReturnsToolError(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir(), AllowPrivateNet: true, Stderr: io.Discard})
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
	var panicResp map[string]any
	if err := dec.Decode(&panicResp); err != nil {
		t.Fatalf("decode panic response: %v", err)
	}
	raw, _ := json.Marshal(panicResp)
	if !strings.Contains(string(raw), "internal panic: kaboom") || !strings.Contains(string(raw), `"isError":true`) {
		t.Fatalf("panic response = %s", raw)
	}

	// The server keeps serving requests after recovering from the panic.
	if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "ping"}); err != nil {
		t.Fatal(err)
	}
	var pingResp map[string]any
	if err := dec.Decode(&pingResp); err != nil {
		t.Fatalf("decode ping after panic: %v", err)
	}
	if pingResp["id"] != float64(3) {
		t.Fatalf("ping response = %+v", pingResp)
	}
	_ = inW.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not stop after stdin closed")
	}
}

func TestSemaphoreCancellationReleasesWaitingCall(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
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

	// Saturate the 16-slot semaphore with sleeps that need no browser.
	const slots = 16
	for i := 0; i < slots; i++ {
		if err := enc.Encode(map[string]any{
			"jsonrpc": "2.0", "id": 10 + i, "method": "tools/call",
			"params": map[string]any{"name": "wait", "arguments": map[string]any{"time": 0.5}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Give the first 16 calls time to acquire all semaphore slots before the
	// 17th arrives, so the 17th is deterministically the one that waits.
	time.Sleep(150 * time.Millisecond)
	if err := enc.Encode(map[string]any{
		"jsonrpc": "2.0", "id": 100, "method": "tools/call",
		"params": map[string]any{"name": "wait", "arguments": map[string]any{"time": 0.2}},
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := enc.Encode(map[string]any{
		"jsonrpc": "2.0", "method": "notifications/cancelled",
		"params": map[string]any{"requestId": 100},
	}); err != nil {
		t.Fatal(err)
	}

	gotIDs := make([]int, 0, slots)
	for i := 0; i < slots; i++ {
		var resp map[string]any
		if err := dec.Decode(&resp); err != nil {
			t.Fatalf("decode response %d: %v", i, err)
		}
		id, _ := resp["id"].(float64)
		if int(id) == 100 {
			t.Fatalf("canceled call executed after a slot freed: %+v", resp)
		}
		gotIDs = append(gotIDs, int(id))
	}
	sort.Ints(gotIDs)
	for i, id := range gotIDs {
		if id != 10+i {
			t.Fatalf("response ids = %v, want 10..%d", gotIDs, 10+slots-1)
		}
	}

	// If the canceled 17th call were still queued it would run now and produce
	// a response with id 100 after its 0.2s sleep.
	extra := make(chan map[string]any, 1)
	go func() {
		var resp map[string]any
		if err := dec.Decode(&resp); err == nil {
			extra <- resp
		}
	}()
	select {
	case resp := <-extra:
		t.Fatalf("unexpected response after canceling waiting call: %+v", resp)
	case <-time.After(500 * time.Millisecond):
	}

	_ = inW.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not stop after stdin closed")
	}
}

func TestConcurrentSessionAndTabsCalls(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pre := launchTestBrowser(t, ctx)

	srv := New(Options{OutputDir: t.TempDir(), AllowPrivateNet: true})
	defer func() { _ = srv.Close() }()
	srv.launchBrowser = func(ctx context.Context, opts ...kite.Option) (*kite.Browser, error) {
		return pre, nil
	}
	for _, id := range []string{"s1", "s2"} {
		res, rpcErr := srv.callTool(ctx, "session", map[string]any{"action": "open", "id": id})
		if rpcErr != nil || res.IsError {
			t.Fatalf("session open %s failed: res=%+v rpcErr=%v", id, res, rpcErr)
		}
	}
	if res, rpcErr := srv.callTool(ctx, "session", map[string]any{"action": "switch", "id": "s1"}); rpcErr != nil || res.IsError {
		t.Fatalf("session switch failed: res=%+v rpcErr=%v", res, rpcErr)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 64)
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 4; i++ {
				var res ToolResult
				var rpcErr *rpcError
				switch worker {
				case 0, 1:
					res, rpcErr = srv.callTool(ctx, "tabs", map[string]any{"action": "list"})
				case 2:
					res, rpcErr = srv.callTool(ctx, "session", map[string]any{"action": "list"})
				case 3:
					id := "s1"
					if i%2 == 1 {
						id = "s2"
					}
					res, rpcErr = srv.callTool(ctx, "session", map[string]any{"action": "switch", "id": id})
				}
				if rpcErr != nil || res.IsError {
					errCh <- fmt.Errorf("worker %d iter %d: rpcErr=%v res=%+v", worker, i, rpcErr, res)
				}
			}
		}(worker)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}

	// After concurrent switching, session list still reports both sessions.
	res, rpcErr := srv.callTool(ctx, "session", map[string]any{"action": "list"})
	if rpcErr != nil || res.IsError {
		t.Fatalf("session list after concurrency: res=%+v rpcErr=%v", res, rpcErr)
	}
	txt := res.Content[0].Text
	for _, want := range []string{`"id":"s1"`, `"id":"s2"`} {
		if !strings.Contains(txt, want) {
			t.Fatalf("session list missing %s: %s", want, txt)
		}
	}
}
