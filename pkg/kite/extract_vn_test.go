package kite

import "testing"

func TestParseNumberVietnameseMultipliers(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"1,5 triệu", 1500000},
		{"2 nghìn", 2000},
		{"150k", 150000},
		{"1.250.000đ", 1250000},
		{"1,5 tỷ", 1500000000},
	}
	for _, tc := range cases {
		got, ok := ParseNumber(tc.in)
		if !ok || got != tc.want {
			t.Errorf("ParseNumber(%q) = (%v, %v), want (%v, true)", tc.in, got, ok, tc.want)
		}
	}
}

func TestExtractMoneyAndNumberRange(t *testing.T) {
	eval := func(raw, typ, rng string) (any, bool) {
		return evalScalarSpec(raw, ExtractField{Type: typ, Range: rng}, "", false, &FieldDiagnostics{})
	}
	for _, tc := range []struct {
		raw, typ, rng string
		wantAmount    float64
		wantCurrency  string
	}{
		{"100-200k", "money", "min", 100000, ""},
		{"100-200k", "money", "max", 200000, ""},
		{"100-200k", "number", "max", 200000, ""},
		{"1.200.000₫ - 1.500.000₫", "money", "max", 1500000, "VND"},
		{"1,5 - 2 triệu", "money", "min", 1500000, ""},
	} {
		got, ok := eval(tc.raw, tc.typ, tc.rng)
		if !ok {
			t.Errorf("eval(%q,%s,%s) failed", tc.raw, tc.typ, tc.rng)
			continue
		}
		switch v := got.(type) {
		case MoneyValue:
			if v.Amount != tc.wantAmount || v.Currency != tc.wantCurrency || v.Raw != tc.raw {
				t.Errorf("money(%q,%s) = %+v, want amount=%v currency=%q raw kept", tc.raw, tc.rng, v, tc.wantAmount, tc.wantCurrency)
			}
		case float64:
			if v != tc.wantAmount {
				t.Errorf("number(%q,%s) = %v, want %v", tc.raw, tc.rng, v, tc.wantAmount)
			}
		default:
			t.Errorf("eval(%q,%s) type = %T, want MoneyValue or float64", tc.raw, tc.rng, got)
		}
	}
}

func TestExtractMapKeyNormalizeAndDedupe(t *testing.T) {
	fields := map[string]ExtractField{
		"specs": {Map: true, Type: "number", KeyNormalize: "case_ascii"},
	}
	raw := map[string]rawFieldMatch{
		"specs": {Matched: true, MapPairs: [][2]string{{"Giá bán", "100"}, {"Giá Bán", "200"}}},
	}
	item := processRawItem(raw, fields, "", false, map[string]FieldDiagnostics{}, nil, nil)
	vals, ok := item["specs"].(map[string]any)
	if !ok {
		t.Fatalf("specs = %T, want map", item["specs"])
	}
	if len(vals) != 1 {
		t.Fatalf("specs keys = %v, want single merged gia_ban", vals)
	}
	if got := vals["gia_ban"]; got != float64(200) {
		t.Fatalf("specs[gia_ban] = %#v, want 200", got)
	}

	dedupeFields := map[string]ExtractField{
		"name": {KeyNormalize: "case_ascii"},
	}
	items := []map[string]any{{"name": "Giá Bán"}, {"name": "Giá bán"}}
	deduped, _, stats, err := postProcessExtractItems(items, dedupeFields, ExtractOptions{DedupeBy: []string{"name"}})
	if err != nil {
		t.Fatalf("postProcessExtractItems: %v", err)
	}
	if len(deduped) != 1 || stats.DroppedDuplicates != 1 {
		t.Fatalf("deduped len=%d dropped=%d, want 1 and 1", len(deduped), stats.DroppedDuplicates)
	}
}

func TestExtractNormalizerValidation(t *testing.T) {
	badRange := map[string]ExtractField{"price": {Selector: ".price", Type: "money", Range: "avg"}}
	if err := validateExtractFields(badRange, 0); err == nil {
		t.Fatal("invalid range accepted")
	}
	badKey := map[string]ExtractField{"specs": {Map: true, KeyNormalize: "unknown"}}
	if err := validateExtractFields(badKey, 0); err == nil {
		t.Fatal("invalid keyNormalize accepted")
	}
}
