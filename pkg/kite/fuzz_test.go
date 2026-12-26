package kite

import (
	"testing"
)

func FuzzMatchGlob(f *testing.F) {
	f.Add("https://example.com/*", "https://example.com/api/v1")
	f.Add("*.js", "https://cdn.example.com/app.js")
	f.Add("*", "anything")
	f.Fuzz(func(t *testing.T, pattern, target string) {
		_, _ = normalizeGlobPattern(pattern)
		_ = matchGlob(pattern, target)
	})
}

func FuzzPaginateRead(f *testing.F) {
	f.Add("# Title\n\n[link](https://example.com)\n\n```go\nfmt.Println()\n```\n", 0, 20)
	f.Add("hello world", 5, 10)
	f.Fuzz(func(t *testing.T, full string, offset, maxChars int) {
		if offset < 0 {
			offset = 0
		}
		if maxChars < 0 {
			maxChars = 0
		}
		_ = PaginateRead(full, offset, maxChars)
	})
}

func FuzzBuildExpr(f *testing.F) {
	f.Add("x => x + 1", "hello")
	f.Add("() => document.title // cmt", "arg")
	f.Add("document.title", "")
	f.Fuzz(func(t *testing.T, script, arg string) {
		_, _ = buildExpr(script, []any{arg})
	})
}
