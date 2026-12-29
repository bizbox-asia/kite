package kite

import (
	"reflect"
	"testing"
)

func TestDiffExtractedItems(t *testing.T) {
	prev := []map[string]any{
		{"sku": "A", "name": "Alpha", "price": 10},
		{"sku": "B", "name": "Beta", "price": 20},
		{"sku": "C", "name": "Gamma", "price": 30},
	}
	curr := []map[string]any{
		{"sku": "A", "name": "Alpha", "price": 10},
		{"sku": "B", "name": "Beta", "price": 25},
		{"sku": "D", "name": "Delta", "price": 40},
	}

	diff, err := DiffExtractedItems(prev, curr, "sku")
	if err != nil {
		t.Fatalf("DiffExtractedItems: %v", err)
	}
	if len(diff.Added) != 1 || diff.Added[0]["sku"] != "D" {
		t.Fatalf("added = %#v", diff.Added)
	}
	if len(diff.Removed) != 1 || diff.Removed[0]["sku"] != "C" {
		t.Fatalf("removed = %#v", diff.Removed)
	}
	if len(diff.Changed) != 1 || diff.Changed[0].Key != "B" {
		t.Fatalf("changed = %#v", diff.Changed)
	}
	if !reflect.DeepEqual(diff.Changed[0].Fields, []string{"price"}) {
		t.Fatalf("changed fields = %#v, want [price]", diff.Changed[0].Fields)
	}
}

func TestDiffExtractedItemsRequiresKeyField(t *testing.T) {
	if _, err := DiffExtractedItems(nil, nil, ""); err == nil {
		t.Fatal("expected error for empty key field")
	}
}
