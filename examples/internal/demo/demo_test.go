package demo

import (
	"reflect"
	"testing"
)

func TestText(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{nil, ""},
		{"  hello  ", "hello"},
		{float64(42), "42"},
		{3.5, "3.5"},
		{true, "true"},
		{map[string]any{"name": "x"}, ""},
	}
	for _, tc := range cases {
		if got := Text(tc.in); got != tc.want {
			t.Errorf("Text(%#v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNames(t *testing.T) {
	got := Names([]any{
		"Ada Lovelace",
		map[string]any{"@type": "Person", "name": "Alan Turing"},
		map[string]any{"@type": "Organization"},
	})
	want := []string{"Ada Lovelace", "Alan Turing"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Names = %v, want %v", got, want)
	}
	if got := Names(map[string]any{"name": "Grace Hopper"}); !reflect.DeepEqual(got, []string{"Grace Hopper"}) {
		t.Fatalf("Names(object) = %v", got)
	}
}

func TestFindTypeAndFindAll(t *testing.T) {
	items := []map[string]any{
		{"@type": "Organization", "name": "Bizbox"},
		{"@type": []any{"Book", "Product"}, "name": "Go Book"},
		{"@type": "Book", "name": "Second Book"},
	}
	if item := FindType(items, "book"); item == nil || item["name"] != "Go Book" {
		t.Fatalf("FindType = %+v", item)
	}
	if item := FindType(items, "Movie"); item != nil {
		t.Fatalf("FindType(Movie) = %+v, want nil", item)
	}
	if got := FindAll(items, "Book"); len(got) != 2 {
		t.Fatalf("FindAll(Book) = %+v, want 2", got)
	}
}

func TestResolveHref(t *testing.T) {
	base := "https://example.test/news/index.html"
	cases := map[string]string{
		"":                  "",
		"/news/go":          "https://example.test/news/go",
		"movie.html":        "https://example.test/news/movie.html",
		"https://other/xyz": "https://other/xyz",
	}
	for in, want := range cases {
		if got := ResolveHref(base, in); got != want {
			t.Errorf("ResolveHref(%q) = %q, want %q", in, got, want)
		}
	}
	if got := ResolveHref("", "/x"); got != "/x" {
		t.Errorf("ResolveHref(empty base) = %q", got)
	}
}

func TestDurationMinutes(t *testing.T) {
	cases := map[string]int{
		"PT2H28M": 148,
		"PT148M":  148,
		"PT1H":    60,
		"PT90S":   2,
		"bad":     0,
		"":        0,
	}
	for in, want := range cases {
		if got := DurationMinutes(in); got != want {
			t.Errorf("DurationMinutes(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestFixturesEmbedded(t *testing.T) {
	for _, name := range []string{"book.html", "movie.html", "news.html"} {
		data, err := fixtureHTML(name)
		if err != nil {
			t.Fatalf("fixture %s: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("fixture %s is empty", name)
		}
	}
}
