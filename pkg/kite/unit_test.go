package kite

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildExprAndValue(t *testing.T) {
	expr, err := buildExpr("x => x + 1", []any{41})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(expr, "(x => x + 1)(41)") {
		t.Fatalf("buildExpr = %q", expr)
	}

	plain, err := buildExpr("document.title", nil)
	if err != nil || plain != "document.title" {
		t.Fatalf("plain buildExpr = %q err=%v", plain, err)
	}

	vStr := Value{raw: json.RawMessage(`"hello"`)}
	if vStr.String() != "hello" {
		t.Fatalf("Value.String = %q", vStr.String())
	}
	vNum := Value{raw: json.RawMessage(`42`)}
	if n, err := vNum.Int(); err != nil || n != 42 {
		t.Fatalf("Value.Int = %d err=%v", n, err)
	}
	vBool := Value{raw: json.RawMessage(`true`)}
	var b bool
	if err := vBool.Unmarshal(&b); err != nil || !b {
		t.Fatalf("Value.Unmarshal bool = %v err=%v", b, err)
	}
}

func TestPatternToRegexpAndTruthyAndDiff(t *testing.T) {
	re, err := patternToRegexp("https://*.example.com/api/*")
	if err != nil {
		t.Fatal(err)
	}
	if !re.MatchString("https://sub.example.com/api/v1") || re.MatchString("https://evil.com/api/v1") {
		t.Fatalf("patternToRegexp match mismatch")
	}

	for _, tc := range []struct {
		in   any
		want bool
	}{
		{nil, false},
		{false, false},
		{true, true},
		{"", false},
		{"ok", true},
		{0.0, false},
		{1.5, true},
	} {
		if got := truthy(tc.in); got != tc.want {
			t.Errorf("truthy(%#v) = %v, want %v", tc.in, got, tc.want)
		}
	}

	snap := Snapshot{
		URL:   "https://example.com",
		Title: "Ex",
		Tree:  "- button \"Go\" [ref=e1]",
		Nodes: []Node{{Ref: "e1", Role: "button", Name: "Go"}},
	}
	if s := snap.String(); !strings.Contains(s, "[ref=e1]") || !strings.Contains(s, "Ex") {
		t.Fatalf("Snapshot.String = %q", s)
	}

	diff := diffSnapshots(
		[]Node{{Ref: "e1", Role: "textbox", Value: "Old"}},
		true,
		[]Node{{Ref: "e1", Role: "textbox", Value: "New"}},
	)
	if !strings.Contains(diff, "New") {
		t.Fatalf("diffSnapshots = %q", diff)
	}
}

func TestInputAndFenceHelpers(t *testing.T) {
	if got := modifiersMask([]string{"Alt", "Ctrl", "Meta", "Shift"}); got != 15 {
		t.Fatalf("modifiersMask = %d, want 15", got)
	}
	if buttonsMask("right") != 2 || buttonsMask("middle") != 4 || buttonsMask("left") != 1 {
		t.Fatal("buttonsMask mismatch")
	}
	if got := acceptLanguageForLocale("vi-VN"); got != "vi-VN,vi;q=0.9" {
		t.Fatalf("acceptLanguageForLocale = %q", got)
	}
	if ch, n := fencePrefix("````go"); ch != '`' || n != 4 {
		t.Fatalf("fencePrefix = %q, %d", ch, n)
	}
}
