package kite

import (
	"testing"
)

func TestParseMoney(t *testing.T) {
	cases := []struct {
		in       string
		wantOK   bool
		wantAmt  float64
		wantCurr string
	}{
		{"$1,299.99", true, 1299.99, "USD"},
		{"€ 1.234,50", true, 1234.50, "EUR"},
		{"₫ 250.000", true, 250000, "VND"},
		{"250.000 VND", true, 250000, "VND"},
		{"199.000đ", true, 199000, "VND"},
		{"£19", true, 19, "GBP"},
		{"¥1,500", true, 1500, "JPY"},
		{"USD 49.5", true, 49.5, "USD"},
		{"free", false, 0, ""},
		{"", false, 0, ""},
	}
	for _, tc := range cases {
		got, ok := ParseMoney(tc.in)
		if ok != tc.wantOK {
			t.Errorf("ParseMoney(%q) ok=%v, want %v (got=%+v)", tc.in, ok, tc.wantOK, got)
			continue
		}
		if !ok {
			continue
		}
		if got.Amount != tc.wantAmt || got.Currency != tc.wantCurr {
			t.Errorf("ParseMoney(%q) = %+v, want {Amount:%v Currency:%q}", tc.in, got, tc.wantAmt, tc.wantCurr)
		}
	}
}

func TestParseNumberAndBool(t *testing.T) {
	numCases := []struct {
		in     string
		wantOK bool
		want   float64
	}{
		{"1,234.56", true, 1234.56},
		{"1.234,56", true, 1234.56},
		{"-42", true, -42},
		{"99.5%", true, 99.5},
		{"abc", false, 0},
	}
	for _, tc := range numCases {
		got, ok := ParseNumber(tc.in)
		if ok != tc.wantOK || (ok && got != tc.want) {
			t.Errorf("ParseNumber(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}

	boolCases := []struct {
		in     string
		wantOK bool
		want   bool
	}{
		{"yes", true, true},
		{"true", true, true},
		{"In Stock", true, true},
		{"1", true, true},
		{"no", true, false},
		{"false", true, false},
		{"out of stock", true, false},
		{"0", true, false},
		{"maybe", false, false},
	}
	for _, tc := range boolCases {
		got, ok := ParseBool(tc.in)
		if ok != tc.wantOK || (ok && got != tc.want) {
			t.Errorf("ParseBool(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestParseISODate(t *testing.T) {
	cases := []struct {
		in     string
		wantOK bool
		want   string
	}{
		{"2026-04-12T08:30:00Z", true, "2026-04-12T08:30:00Z"},
		{"2026-04-12", true, "2026-04-12"},
		{"April 12, 2026", true, "2026-04-12"},
		{"2026/04/12", true, "2026-04-12"},
		{"not a date", false, ""},
	}
	for _, tc := range cases {
		got, ok := ParseISODate(tc.in)
		if ok != tc.wantOK || (ok && got != tc.want) {
			t.Errorf("ParseISODate(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestResolveExtractURL(t *testing.T) {
	base := "https://shop.example.com/catalog/item.html"
	cases := []struct {
		raw  string
		want string
	}{
		{"/p/1", "https://shop.example.com/p/1"},
		{"//cdn.example.com/a.jpg", "https://cdn.example.com/a.jpg"},
		{"sub/img.png", "https://shop.example.com/catalog/sub/img.png"},
		{"mailto:hi@example.com", "mailto:hi@example.com"},
		{"javascript:void(0)", ""},
	}
	for _, tc := range cases {
		if got := ResolveExtractURL(tc.raw, base); got != tc.want {
			t.Errorf("ResolveExtractURL(%q, %q) = %q, want %q", tc.raw, base, got, tc.want)
		}
	}
}
