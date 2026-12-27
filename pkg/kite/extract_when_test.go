package kite

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func whenBoolPtr(v bool) *bool        { return &v }
func whenFloatPtr(v float64) *float64 { return &v }

func TestExtractWhenConditionOperators(t *testing.T) {
	item := map[string]any{
		"discount_percent": 10,
		"title":            "Sale Book",
		"tags":             "sale, book",
		"salary":           "100-200k",
	}
	cases := []struct {
		name      string
		cond      FieldCondition
		selectorM bool
		want      bool
	}{
		{"present true", FieldCondition{Field: "title", Present: whenBoolPtr(true)}, false, true},
		{"present false on missing", FieldCondition{Field: "missing", Present: whenBoolPtr(true)}, false, false},
		{"present false succeeds missing", FieldCondition{Field: "missing", Present: whenBoolPtr(false)}, false, true},
		{"equals", FieldCondition{Field: "discount_percent", Equals: float64(10)}, false, true},
		{"equals false", FieldCondition{Field: "discount_percent", Equals: float64(5)}, false, false},
		{"not_equals", FieldCondition{Field: "title", NotEquals: "Normal"}, false, true},
		{"matches", FieldCondition{Field: "title", Matches: `^Sale`}, false, true},
		{"matches false", FieldCondition{Field: "title", Matches: `^Normal`}, false, false},
		{"in", FieldCondition{Field: "tags", In: []any{"sale", "promo"}}, false, true},
		{"in substring", FieldCondition{Field: "tags", In: []any{"sale"}}, false, true},
		{"gt", FieldCondition{Field: "discount_percent", Gt: whenFloatPtr(5)}, false, true},
		{"gt false", FieldCondition{Field: "discount_percent", Gt: whenFloatPtr(10)}, false, false},
		{"lt", FieldCondition{Field: "discount_percent", Lt: whenFloatPtr(20)}, false, true},
		{"lt false", FieldCondition{Field: "discount_percent", Lt: whenFloatPtr(10)}, false, false},
		{"when_selector true", FieldCondition{WhenSelector: ".badge.sale"}, true, true},
		{"when_selector false", FieldCondition{WhenSelector: ".badge.sale"}, false, false},
		{"combined AND pass", FieldCondition{Field: "title", Matches: `^Sale`, WhenSelector: ".badge.sale"}, true, true},
		{"combined AND fail", FieldCondition{Field: "title", Matches: `^Sale`, WhenSelector: ".badge.sale"}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// When
			got := evalFieldCondition(tc.cond, "target", item, tc.selectorM)
			// Then
			if got != tc.want {
				t.Fatalf("evalFieldCondition(%+v) = %v, want %v", tc.cond, got, tc.want)
			}
		})
	}
}

func TestExtractWhenAppliesAfterPass1(t *testing.T) {
	// Given
	fields := map[string]ExtractField{
		"discount_percent": {Selector: ".discount"},
		"original_price":   {Selector: ".old-price", When: &FieldCondition{Field: "discount_percent", Present: whenBoolPtr(true)}},
		"conditional_note": {Source: "const", Value: "x", When: &FieldCondition{Field: "title", Matches: "Never"}, Else: "n/a", ElseSet: true},
		"title":            {Selector: ".title"},
	}
	raw := map[string]rawFieldMatch{
		"discount_percent": {Matched: true, Scalar: "10"},
		"original_price":   {Matched: true, Scalar: "120000"},
		"title":            {Matched: true, Scalar: "Sale"},
	}
	item := processRawItem(raw, fields, "", false, map[string]FieldDiagnostics{}, nil, nil)
	if _, ok := item["original_price"]; !ok {
		t.Fatalf("original_price omitted when condition true: %+v", item)
	}
	if got := item["conditional_note"]; got != "n/a" {
		t.Fatalf("conditional_note = %#v, want else value n/a", got)
	}

	// Condition false without else omits the key.
	raw2 := map[string]rawFieldMatch{
		"discount_percent": {Matched: false},
		"original_price":   {Matched: true, Scalar: "120000"},
		"title":            {Matched: true, Scalar: "Sale"},
	}
	item2 := processRawItem(raw2, fields, "", false, map[string]FieldDiagnostics{}, nil, nil)
	if _, ok := item2["original_price"]; ok {
		t.Fatalf("original_price present when condition false: %+v", item2)
	}
}

func TestExtractWhenValidation(t *testing.T) {
	// Unknown operator in JSON is rejected.
	var field ExtractField
	err := json.Unmarshal([]byte(`{"selector":".x","when":{"field":"title","bogus":true}}`), &field)
	if err == nil || !strings.Contains(err.Error(), "invalid when operator") {
		t.Fatalf("unknown operator unmarshal err = %v, want invalid when operator", err)
	}

	// Self-reference returns invalid_arg.
	self := map[string]ExtractField{
		"price": {Selector: ".price", When: &FieldCondition{Field: "price", Present: whenBoolPtr(true)}},
	}
	if err := validateExtractFields(self, 0); err == nil {
		t.Fatal("self-referencing when accepted")
	} else {
		var ke *KiteError
		if !errors.As(err, &ke) || ke.Code != ErrCodeInvalidArg {
			t.Fatalf("self-ref error = %v, want invalid_arg KiteError", err)
		}
	}

	// Invalid matches regex is rejected.
	bad := map[string]ExtractField{
		"price": {Selector: ".price", When: &FieldCondition{Field: "title", Matches: "["}},
	}
	if err := validateExtractFields(bad, 0); err == nil {
		t.Fatal("invalid when matches regex accepted")
	}
}
