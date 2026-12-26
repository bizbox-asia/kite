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

func FuzzValidateNavigationURL(f *testing.F) {
	f.Add("http://127.0.0.1/", false)
	f.Add("http://2130706433/", false)
	f.Add("https://example.com/path", true)
	f.Fuzz(func(t *testing.T, raw string, allowPrivate bool) {
		if len(raw) > 512 {
			return
		}
		// Only fuzz non-DNS/syntax/IP paths when !allowPrivate? Keep allowPrivate=true or IP literals fast.
		if allowPrivate {
			_ = validateNavigationURL(raw, true)
		} else {
			_ = isNonCanonicalIPv4(raw)
		}
	})
}
