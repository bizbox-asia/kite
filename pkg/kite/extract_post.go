package kite

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// ExtractIssue describes one validation failure on an extracted item or collection.
type ExtractIssue struct {
	ItemIndex int    `json:"itemIndex"`
	Field     string `json:"field,omitempty"`
	Rule      string `json:"rule"`
	Message   string `json:"message"`
	Raw       string `json:"raw,omitempty"`
}

// ExtractStats summarizes item counts, drops, and validation errors.
type ExtractStats struct {
	TotalMatched      int `json:"totalMatched"`
	Returned          int `json:"returned"`
	DroppedHidden     int `json:"droppedHidden"`
	DroppedDuplicates int `json:"droppedDuplicates"`
	ValidationErrors  int `json:"validationErrors"`
	MissingRequired   int `json:"missingRequired"`
}

// ExtractValidationError is returned when ValidationMode == "strict" and validation fails.
type ExtractValidationError struct {
	Issues  []ExtractIssue `json:"issues"`
	Partial ExtractResult  `json:"partial"`
}

func (e *ExtractValidationError) Error() string {
	msg := fmt.Sprintf("extract: validation failed with %d issue(s)", len(e.Issues))
	for i, is := range e.Issues {
		if i >= 3 {
			break
		}
		prefix := fmt.Sprintf("item[%d]", is.ItemIndex)
		if is.ItemIndex < 0 {
			prefix = "collection"
		}
		if is.Field != "" {
			prefix += "." + is.Field
		}
		msg += fmt.Sprintf("; %s: %s", prefix, is.Message)
	}
	return msg
}

func postProcessExtractItems(items []map[string]any, fields map[string]ExtractField, opts ExtractOptions) ([]map[string]any, []ExtractIssue, ExtractStats, error) {
	stats := ExtractStats{TotalMatched: len(items)}
	rawClean := opts.TextClean == "raw"

	// 1. Normalize string values unless raw or Trim is explicitly false
	if !rawClean {
		for _, item := range items {
			for k, v := range item {
				if spec, ok := fields[k]; ok && spec.Trim != nil && !*spec.Trim {
					continue
				}
				if s, ok := v.(string); ok {
					item[k] = cleanExtractText(s, false)
				}
			}
		}
	}

	// 2. Deduplicate
	deduped := items
	if len(opts.DedupeBy) > 0 {
		seen := make(map[string]bool, len(items))
		deduped = make([]map[string]any, 0, len(items))
		for _, item := range items {
			key := buildDedupeKey(item, opts.DedupeBy, fields)
			if seen[key] {
				stats.DroppedDuplicates++
				continue
			}
			seen[key] = true
			deduped = append(deduped, item)
		}
	}

	// 3. Validate fields + collection bounds
	var issues []ExtractIssue
	for idx, item := range deduped {
		for fname, spec := range fields {
			val, exists := item[fname]
			empty := !exists || isEmptyExtractValue(val)
			if spec.Required && empty {
				stats.MissingRequired++
				stats.ValidationErrors++
				issues = append(issues, ExtractIssue{
					ItemIndex: idx,
					Field:     fname,
					Rule:      "required",
					Message:   fmt.Sprintf("required field %q is missing or empty", fname),
				})
				continue
			}
			if empty {
				continue
			}
			if spec.Pattern != "" {
				s := fmt.Sprint(val)
				if re, err := compileExtractRegex(spec.Pattern); err == nil && !re.MatchString(s) {
					stats.ValidationErrors++
					issues = append(issues, ExtractIssue{
						ItemIndex: idx,
						Field:     fname,
						Rule:      "pattern",
						Message:   fmt.Sprintf("field %q value %q does not match pattern %q", fname, s, spec.Pattern),
						Raw:       s,
					})
				}
			}
			if len(spec.Enum) > 0 {
				s := fmt.Sprint(val)
				okEnum := false
				for _, e := range spec.Enum {
					if s == e {
						okEnum = true
						break
					}
				}
				if !okEnum {
					stats.ValidationErrors++
					issues = append(issues, ExtractIssue{
						ItemIndex: idx,
						Field:     fname,
						Rule:      "enum",
						Message:   fmt.Sprintf("field %q value %q not in enum %v", fname, s, spec.Enum),
						Raw:       s,
					})
				}
			}
			if spec.Min != nil || spec.Max != nil {
				if num, ok := toFloat64Val(val); ok {
					if spec.Min != nil && num < *spec.Min {
						stats.ValidationErrors++
						issues = append(issues, ExtractIssue{
							ItemIndex: idx,
							Field:     fname,
							Rule:      "min",
							Message:   fmt.Sprintf("field %q value %v < min %v", fname, num, *spec.Min),
						})
					}
					if spec.Max != nil && num > *spec.Max {
						stats.ValidationErrors++
						issues = append(issues, ExtractIssue{
							ItemIndex: idx,
							Field:     fname,
							Rule:      "max",
							Message:   fmt.Sprintf("field %q value %v > max %v", fname, num, *spec.Max),
						})
					}
				}
			}
		}
	}

	if opts.MinItems > 0 && len(deduped) < opts.MinItems {
		stats.ValidationErrors++
		issues = append(issues, ExtractIssue{
			ItemIndex: -1,
			Rule:      "min_items",
			Message:   fmt.Sprintf("expected at least %d items, got %d", opts.MinItems, len(deduped)),
		})
	}
	if opts.MaxItems > 0 && len(deduped) > opts.MaxItems {
		stats.ValidationErrors++
		issues = append(issues, ExtractIssue{
			ItemIndex: -1,
			Rule:      "max_items",
			Message:   fmt.Sprintf("expected at most %d items, got %d", opts.MaxItems, len(deduped)),
		})
	}

	stats.Returned = len(deduped)
	if opts.ValidationMode == "strict" && len(issues) > 0 {
		return deduped, issues, stats, &ExtractValidationError{
			Issues:  issues,
			Partial: ExtractResult{Items: deduped, Issues: issues, Stats: &stats},
		}
	}
	return deduped, issues, stats, nil
}

func buildDedupeKey(item map[string]any, keys []string, fields map[string]ExtractField) string {
	if len(keys) == 1 && keys[0] == "*" {
		b, _ := json.Marshal(item)
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	var parts []string
	for _, k := range keys {
		raw := fmt.Sprint(item[k])
		v := strings.TrimSpace(strings.ToLower(raw))
		if spec, ok := fields[k]; ok && spec.KeyNormalize == "case_ascii" {
			v = normalizeKeyCaseASCII(raw)
		}
		if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
			if u, err := url.Parse(v); err == nil {
				u.Fragment = ""
				u.Path = strings.TrimRight(u.Path, "/")
				v = u.String()
			}
		}
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, "|")
}

func toFloat64Val(v any) (float64, bool) {
	switch tv := v.(type) {
	case float64:
		return tv, true
	case int:
		return float64(tv), true
	case MoneyValue:
		return tv.Amount, true
	case string:
		return ParseNumber(tv)
	default:
		return 0, false
	}
}

func isEmptyExtractValue(v any) bool {
	if v == nil {
		return true
	}
	switch tv := v.(type) {
	case string:
		return tv == ""
	case map[string]any:
		return len(tv) == 0
	case []any:
		return len(tv) == 0
	case []string:
		return len(tv) == 0
	case []map[string]any:
		return len(tv) == 0
	default:
		return false
	}
}
