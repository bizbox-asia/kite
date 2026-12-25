package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMultiSessionManagerLifecycle(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
	defer func() { _ = s.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Create two logical sessions without launching browsers yet.
	resA, rpcErr := s.callTool(ctx, "session", map[string]any{
		"action":      "open",
		"id":          "acct-a",
		"profile_dir": t.TempDir(),
	})
	if rpcErr != nil || resA.IsError {
		t.Fatalf("open acct-a failed: res=%+v rpcErr=%v", resA, rpcErr)
	}
	resB, rpcErr := s.callTool(ctx, "session", map[string]any{
		"action":      "open",
		"id":          "acct-b",
		"profile_dir": t.TempDir(),
	})
	if rpcErr != nil || resB.IsError {
		t.Fatalf("open acct-b failed: res=%+v rpcErr=%v", resB, rpcErr)
	}

	// List sessions
	listRes, rpcErr := s.callTool(ctx, "session", map[string]any{"action": "list"})
	if rpcErr != nil || listRes.IsError {
		t.Fatalf("list failed: res=%+v rpcErr=%v", listRes, rpcErr)
	}
	var sessions []map[string]any
	if err := json.Unmarshal([]byte(listRes.Content[0].Text), &sessions); err != nil {
		t.Fatalf("unmarshal list: %v (%q)", err, listRes.Content[0].Text)
	}
	if len(sessions) < 2 {
		t.Fatalf("expected >= 2 sessions, got %+v", sessions)
	}

	// Switch back to acct-a
	swRes, rpcErr := s.callTool(ctx, "session", map[string]any{"action": "switch", "id": "acct-a"})
	if rpcErr != nil || swRes.IsError || !strings.Contains(swRes.Content[0].Text, "acct-a") {
		t.Fatalf("switch acct-a = %+v rpcErr=%v", swRes, rpcErr)
	}

	// Close acct-b
	clRes, rpcErr := s.callTool(ctx, "session", map[string]any{"action": "close", "id": "acct-b"})
	if rpcErr != nil || clRes.IsError {
		t.Fatalf("close acct-b = %+v rpcErr=%v", clRes, rpcErr)
	}
}
