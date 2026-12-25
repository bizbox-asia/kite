package mcp

import (
	"encoding/json"
	"testing"
)

func callOKText(t *testing.T, h *harness, id int, name string, args map[string]any) string {
	t.Helper()
	resp := h.call(id, name, args)
	if h.isError(resp) {
		t.Fatalf("%s failed: %s", name, h.text(resp))
	}
	return h.text(resp)
}

func callErrorText(t *testing.T, h *harness, id int, name string, args map[string]any) string {
	t.Helper()
	resp := h.call(id, name, args)
	if !h.isError(resp) {
		t.Fatalf("%s succeeded, want error: %s", name, h.text(resp))
	}
	return h.text(resp)
}

func listTools(t *testing.T, h *harness, id int) []map[string]any {
	t.Helper()
	h.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/list"})
	resp := h.recv()
	result, _ := resp["result"].(map[string]any)
	raw, _ := json.Marshal(result["tools"])
	var tools []map[string]any
	if err := json.Unmarshal(raw, &tools); err != nil {
		t.Fatalf("decode tools: %v", err)
	}
	return tools
}

func toolByName(tools []map[string]any, name string) map[string]any {
	for _, tool := range tools {
		if tool["name"] == name {
			return tool
		}
	}
	return nil
}
