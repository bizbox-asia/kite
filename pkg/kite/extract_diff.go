package kite

import (
	"fmt"
	"reflect"
	"sort"
)

// ChangedItem reports a single keyed item whose fields differed from baseline.
type ChangedItem struct {
	Key    string         `json:"key"`
	Fields []string       `json:"fields"`
	Before map[string]any `json:"before"`
	After  map[string]any `json:"after"`
}

// DiffResult summarizes differences between a saved baseline and current items.
type DiffResult struct {
	KeyField string           `json:"key_field"`
	Added    []map[string]any `json:"added"`
	Removed  []map[string]any `json:"removed"`
	Changed  []ChangedItem    `json:"changed"`
}

// DiffExtractedItems compares prev and curr items keyed by keyField.
func DiffExtractedItems(prev, curr []map[string]any, keyField string) (DiffResult, error) {
	if keyField == "" {
		return DiffResult{}, &KiteError{Code: ErrCodeInvalidArg, Message: "watch_extract: key_field is required"}
	}
	res := DiffResult{
		KeyField: keyField,
		Added:    []map[string]any{},
		Removed:  []map[string]any{},
		Changed:  []ChangedItem{},
	}
	prevMap := make(map[string]map[string]any, len(prev))
	prevOrder := make([]string, 0, len(prev))
	for _, it := range prev {
		k := fmt.Sprint(it[keyField])
		if _, exists := prevMap[k]; !exists {
			prevOrder = append(prevOrder, k)
		}
		prevMap[k] = it
	}
	currMap := make(map[string]map[string]any, len(curr))
	for _, it := range curr {
		k := fmt.Sprint(it[keyField])
		currMap[k] = it
		before, existed := prevMap[k]
		if !existed {
			res.Added = append(res.Added, it)
			continue
		}
		fields := diffItemFields(before, it)
		if len(fields) > 0 {
			res.Changed = append(res.Changed, ChangedItem{
				Key:    k,
				Fields: fields,
				Before: before,
				After:  it,
			})
		}
	}
	for _, k := range prevOrder {
		if _, exists := currMap[k]; !exists {
			res.Removed = append(res.Removed, prevMap[k])
		}
	}
	return res, nil
}

func diffItemFields(a, b map[string]any) []string {
	seen := make(map[string]bool, len(a)+len(b))
	var changed []string
	for k, va := range a {
		seen[k] = true
		vb, ok := b[k]
		if !ok || !reflect.DeepEqual(va, vb) {
			changed = append(changed, k)
		}
	}
	for k := range b {
		if !seen[k] {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	return changed
}
