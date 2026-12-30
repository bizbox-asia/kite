package mcp

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func formatExtractOutput(res kite.ExtractResult, format string, csvSafe bool) (string, error) {
	switch format {
	case "", "json":
		if res.Shape != nil {
			b, err := json.Marshal(res.Shape)
			return string(b), err
		}
		b, err := json.Marshal(res)
		return string(b), err
	case "compact":
		return formatExtractCompact(res)
	case "jsonl":
		var buf bytes.Buffer
		for _, it := range res.Items {
			b, err := json.Marshal(it)
			if err != nil {
				return "", err
			}
			buf.Write(b)
			buf.WriteByte('\n')
		}
		return buf.String(), nil
	case "csv":
		return formatExtractCSV(res, csvSafe)
	default:
		return "", fmt.Errorf("extract: unknown format %q", format)
	}
}

func formatExtractCompact(res kite.ExtractResult) (string, error) {
	if len(res.Items) > 0 {
		keySet := make(map[string]bool)
		for _, it := range res.Items {
			for k := range it {
				keySet[k] = true
			}
		}
		cols := make([]string, 0, len(keySet))
		for k := range keySet {
			cols = append(cols, k)
		}
		sort.Strings(cols)
		rows := make([][]any, len(res.Items))
		for i, it := range res.Items {
			row := make([]any, len(cols))
			for j, c := range cols {
				row[j] = it[c]
			}
			rows[i] = row
		}
		b, err := json.Marshal(map[string]any{
			"columns": cols,
			"rows":    rows,
		})
		return string(b), err
	}
	b, err := json.Marshal(res)
	return string(b), err
}

func projectExtractResult(res kite.ExtractResult, selectFields []string, excludeEmpty bool) kite.ExtractResult {
	if len(selectFields) == 0 && !excludeEmpty {
		return res
	}
	want := make(map[string]bool, len(selectFields))
	for _, f := range selectFields {
		want[f] = true
	}
	out := make([]map[string]any, 0, len(res.Items))
	for _, it := range res.Items {
		proj := make(map[string]any, len(it))
		for k, v := range it {
			if len(want) > 0 && !want[k] {
				continue
			}
			if excludeEmpty && (v == nil || v == "") {
				continue
			}
			proj[k] = v
		}
		out = append(out, proj)
	}
	res.Items = out
	return res
}

func previewExtractJSON(res kite.ExtractResult, savedPath string, maxBytes int) string {
	if maxBytes <= 0 || maxBytes > 4000 {
		maxBytes = 4000
	}
	total := len(res.Items)
	limit := total
	if limit > 10 {
		limit = 10
	}
	for limit > 0 {
		b, err := json.Marshal(map[string]any{
			"items":       res.Items[:limit],
			"truncated":   true,
			"total_items": total,
			"saved_to":    savedPath,
		})
		if err == nil && len(b) <= maxBytes {
			return string(b)
		}
		limit--
	}
	b, _ := json.Marshal(map[string]any{
		"items":       []any{},
		"truncated":   true,
		"total_items": total,
		"saved_to":    savedPath,
	})
	return string(b)
}

func formatExtractCSV(res kite.ExtractResult, csvSafe bool) (string, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	if len(res.Items) > 0 {
		keySet := make(map[string]bool)
		for _, it := range res.Items {
			for k := range it {
				keySet[k] = true
			}
		}
		cols := make([]string, 0, len(keySet))
		for k := range keySet {
			cols = append(cols, k)
		}
		sort.Strings(cols)
		if err := w.Write(cols); err != nil {
			return "", err
		}
		row := make([]string, len(cols))
		for _, it := range res.Items {
			for i, c := range cols {
				row[i] = csvCell(it[c], csvSafe)
			}
			if err := w.Write(row); err != nil {
				return "", err
			}
		}
	} else if len(res.Tables) > 0 {
		t := res.Tables[0]
		if len(t.Headers) > 0 {
			hdr := make([]string, len(t.Headers))
			for i, h := range t.Headers {
				hdr[i] = sanitizeCSVCell(h, csvSafe)
			}
			if err := w.Write(hdr); err != nil {
				return "", err
			}
		}
		var row []string
		for _, r := range t.Rows {
			if cap(row) < len(r) {
				row = make([]string, len(r))
			} else {
				row = row[:len(r)]
			}
			for i, cell := range r {
				row[i] = sanitizeCSVCell(cell, csvSafe)
			}
			if err := w.Write(row); err != nil {
				return "", err
			}
		}
	}
	w.Flush()
	return buf.String(), w.Error()
}

func csvCell(v any, csvSafe bool) string {
	if v == nil {
		return ""
	}
	switch tv := v.(type) {
	case string:
		return sanitizeCSVCell(tv, csvSafe)
	case kite.MoneyValue:
		if tv.Raw != "" {
			return sanitizeCSVCell(tv.Raw, csvSafe)
		}
		b, _ := json.Marshal(tv)
		return sanitizeCSVCell(string(b), csvSafe)
	case *kite.MoneyValue:
		if tv == nil {
			return ""
		}
		if tv.Raw != "" {
			return sanitizeCSVCell(tv.Raw, csvSafe)
		}
		b, _ := json.Marshal(tv)
		return sanitizeCSVCell(string(b), csvSafe)
	case []any, map[string]any, []map[string]any:
		b, _ := json.Marshal(tv)
		return sanitizeCSVCell(string(b), csvSafe)
	default:
		rv := reflect.ValueOf(v)
		for rv.Kind() == reflect.Ptr && !rv.IsNil() {
			rv = rv.Elem()
		}
		switch rv.Kind() {
		case reflect.Struct, reflect.Map, reflect.Slice, reflect.Array:
			b, _ := json.Marshal(v)
			return sanitizeCSVCell(string(b), csvSafe)
		}
		return sanitizeCSVCell(fmt.Sprint(tv), csvSafe)
	}
}

func sanitizeCSVCell(s string, csvSafe bool) string {
	if !csvSafe || s == "" {
		return s
	}
	if strings.ContainsAny(s[:1], "=+-@\t\r") {
		return "'" + s
	}
	return s
}

func validateSchemaName(name string) error {
	if name == "" || len(name) > 100 {
		return &kite.KiteError{Code: kite.ErrCodePathRejected, Message: "schema name must be 1..100 characters"}
	}
	if strings.ContainsAny(name, `/\:*?"<>|`+"\x00") || strings.Contains(name, "..") {
		return &kite.KiteError{Code: kite.ErrCodePathRejected, Message: fmt.Sprintf("invalid schema name %q", name)}
	}
	return nil
}
