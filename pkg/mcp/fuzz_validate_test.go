package mcp

import (
	"encoding/json"
	"testing"
)

func FuzzValidateToolArgs(f *testing.F) {
	f.Add("navigate", `{"url":"https://example.com"}`)
	f.Add("press_key", `{"key":"a","modifiers":["Control"]}`)
	f.Add("read", `{"max_chars":"bad"}`)
	srv := New(Options{})
	f.Fuzz(func(t *testing.T, toolName, rawJSON string) {
		var args map[string]any
		if json.Unmarshal([]byte(rawJSON), &args) != nil {
			return
		}
		if tool, ok := srv.toolByName(toolName); ok {
			_ = validateToolArgs(tool, args)
		}
	})
}
