package kite

import (
	"errors"
	"reflect"
	"testing"
)

func TestExtractExprMiniDSLTransforms(t *testing.T) {
	item := map[string]any{
		"first": "Ada",
		"last":  "Lovelace",
		"price": 100.0,
		"qty":   3.0,
		"tags":  "alpha,beta,gamma",
		"alt":   "",
		"name":  "Item #1234",
	}

	got, ok := evalExtractExpression(`concat(first, " ", last)`, item)
	if !ok || got != "Ada Lovelace" {
		t.Fatalf("concat = %#v (ok=%v)", got, ok)
	}
	got, ok = evalExtractExpression(`price * qty`, item)
	if !ok || got != 300.0 {
		t.Fatalf("math = %#v (ok=%v)", got, ok)
	}
	got, ok = evalExtractExpression(`fallback(alt, "default")`, item)
	if !ok || got != "default" {
		t.Fatalf("fallback = %#v (ok=%v)", got, ok)
	}
	got, ok = evalExtractExpression(`split(tags, ",", 1)`, item)
	if !ok || got != "beta" {
		t.Fatalf("split idx = %#v (ok=%v)", got, ok)
	}
	got, ok = evalExtractExpression(`split(tags, ",")`, item)
	if !ok || !reflect.DeepEqual(got, []string{"alpha", "beta", "gamma"}) {
		t.Fatalf("split slice = %#v (ok=%v)", got, ok)
	}
	got, ok = evalExtractExpression(`regex_replace(name, "[^0-9]", "")`, item)
	if !ok || got != "1234" {
		t.Fatalf("regex_replace = %#v (ok=%v)", got, ok)
	}
}

func TestExtractExprRejectsInvalidOperatorWithInvalidArg(t *testing.T) {
	for _, expr := range []string{
		`evil_fn(price)`,
		`regex_replace(name, "[invalid", "")`,
		`split("a,b")`,
	} {
		err := validateExtractExpression(expr)
		if err == nil {
			t.Fatalf("expected error for %q", expr)
		}
		var ke *KiteError
		if !errors.As(err, &ke) || ke.Code != ErrCodeInvalidArg {
			t.Fatalf("expr %q err = %T (%v), want KiteError invalid_arg", expr, err, err)
		}
	}
}
