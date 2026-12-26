package kite

import (
	"strings"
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

func FuzzDiffReadLines(f *testing.F) {
	f.Add("a\nb\nc", "b\na\nd")
	f.Add("", "hello")
	f.Fuzz(func(t *testing.T, prev, curr string) {
		if len(prev) > 4096 || len(curr) > 4096 {
			return
		}
		_ = diffReadLines(prev, curr)
	})
}

func FuzzCookieDomainPathMatch(f *testing.F) {
	f.Add(".example.com", "sub.example.com", "/admin", "/a")
	f.Add("sub.example.com", "sub.example.com", "/a/b", "/a")
	f.Fuzz(func(t *testing.T, cd, td, reqPath, cookiePath string) {
		_ = cookieDomainMatches(cd, td)
		_ = cookiePathMatches(reqPath, cookiePath)
	})
}

func FuzzParseWebRTCCandidateIPs(f *testing.F) {
	f.Add("candidate:1 1 UDP 2122252543 198.51.100.2 54321 typ srflx")
	f.Add("candidate:2 1 UDP 2122252543 2001:db8::42 54322 typ host")
	f.Fuzz(func(t *testing.T, line string) {
		_ = parseWebRTCCandidateIPs(strings.Split(line, "\n"))
	})
}

func FuzzRedactSecrets(f *testing.F) {
	f.Add("https://user:pass@example.com/?token=abc")
	f.Add(`{"password":"secret","api_key":"sk-1234567890abcdef"}`)
	f.Fuzz(func(t *testing.T, s string) {
		_ = RedactSecrets(s)
	})
}
