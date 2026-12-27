package kite

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// MoneyValue represents a parsed monetary amount with optional ISO-4217 currency code.
type MoneyValue struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency,omitempty"`
	Raw      string  `json:"raw"`
}

var (
	reZeroWidth = strings.NewReplacer(
		"\u200b", "",
		"\u200c", "",
		"\u200d", "",
		"\ufeff", "",
		"\u00ad", "",
		"\u00a0", " ",
	)
	reMultiWS     = regexp.MustCompile(`\s+`)
	reDigits      = regexp.MustCompile(`[^\d.-]+`)
	reMoneyAmount = regexp.MustCompile(`[-+]?\d[\d.,\s]*\d|[-+]?\d+`)
	reISOCurr     = regexp.MustCompile(`\b(USD|EUR|GBP|VND|JPY|CNY|KRW|AUD|CAD|SGD|THB|CHF|INR)\b`)
	reNonIdent    = regexp.MustCompile(`[^a-z0-9]+`)
)

// cleanExtractText removes invisible zero-width chars, normalizes NBSP, and collapses whitespace.
func cleanExtractText(s string, raw bool) string {
	if raw || s == "" {
		return s
	}
	s = reZeroWidth.Replace(s)
	return strings.TrimSpace(reMultiWS.ReplaceAllString(s, " "))
}

// applyTransforms runs ordered string transforms on an extracted scalar value.
func applyTransforms(s string, transforms []string) string {
	for _, tr := range transforms {
		switch {
		case tr == "trim":
			s = strings.TrimSpace(s)
		case tr == "collapse_ws":
			s = strings.TrimSpace(reMultiWS.ReplaceAllString(s, " "))
		case tr == "lower":
			s = strings.ToLower(s)
		case tr == "upper":
			s = strings.ToUpper(s)
		case tr == "digits":
			s = reDigits.ReplaceAllString(s, "")
		case strings.HasPrefix(tr, "strip_prefix:"):
			s = strings.TrimPrefix(s, strings.TrimPrefix(tr, "strip_prefix:"))
		case strings.HasPrefix(tr, "strip_suffix:"):
			s = strings.TrimSuffix(s, strings.TrimSuffix(tr, "strip_suffix:"))
		case strings.HasPrefix(tr, "split:"):
			sep := strings.TrimPrefix(tr, "split:")
			if sep != "" {
				if idx := strings.Index(s, sep); idx >= 0 {
					s = strings.TrimSpace(s[:idx])
				}
			}
		}
	}
	return s
}

// ParseNumber parses US ("1,234.56") and EU ("1.234,56") formatted numbers.
func ParseNumber(s string) (float64, bool) {
	s = cleanExtractText(s, false)
	if s == "" {
		return 0, false
	}
	m := reMoneyAmount.FindString(s)
	if m == "" {
		return 0, false
	}
	numStr := strings.ReplaceAll(strings.TrimSpace(m), " ", "")
	lastDot := strings.LastIndexByte(numStr, '.')
	lastComma := strings.LastIndexByte(numStr, ',')

	switch {
	case lastDot >= 0 && lastComma >= 0:
		if lastComma > lastDot {
			// EU: 1.234,56
			numStr = strings.ReplaceAll(numStr, ".", "")
			numStr = strings.ReplaceAll(numStr, ",", ".")
		} else {
			// US: 1,234.56
			numStr = strings.ReplaceAll(numStr, ",", "")
		}
	case lastComma >= 0:
		after := len(numStr) - lastComma - 1
		if after == 3 && strings.Count(numStr, ",") >= 1 {
			// Thousands separator: 1,234 or 1,234,567
			numStr = strings.ReplaceAll(numStr, ",", "")
		} else {
			// Decimal comma: 12,50
			numStr = strings.ReplaceAll(numStr, ",", ".")
		}
	case lastDot >= 0:
		dots := strings.Count(numStr, ".")
		after := len(numStr) - lastDot - 1
		if dots > 1 || (dots == 1 && after == 3 && len(numStr) >= 5 && !strings.HasPrefix(numStr, "0.")) {
			// Heuristic for EU thousands like 250.000
			// Keep 1.234 as 1.234 unless part of money or multiple dots, wait: 250.000 -> 250000
			if dots > 1 || (len(strings.Split(numStr, ".")[0]) >= 2 && after == 3) {
				numStr = strings.ReplaceAll(numStr, ".", "")
			}
		}
	}

	v, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// ParseMoney parses a currency amount and ISO-4217 currency code from text.
func ParseMoney(s string) (MoneyValue, bool) {
	raw := cleanExtractText(s, false)
	if raw == "" {
		return MoneyValue{}, false
	}
	curr := ""
	switch {
	case strings.Contains(raw, "₫") || strings.Contains(strings.ToLower(raw), "đ"):
		// Vietnamese prices are commonly written with the "đ" letter (U+0111),
		// not only the "₫" currency sign.
		curr = "VND"
	case strings.Contains(raw, "€"):
		curr = "EUR"
	case strings.Contains(raw, "£"):
		curr = "GBP"
	case strings.Contains(raw, "¥"):
		curr = "JPY"
	case strings.Contains(raw, "$"):
		curr = "USD"
	default:
		if m := reISOCurr.FindString(strings.ToUpper(raw)); m != "" {
			curr = m
		}
	}
	amt, ok := ParseNumber(raw)
	if !ok {
		return MoneyValue{}, false
	}
	return MoneyValue{Amount: amt, Currency: curr, Raw: raw}, true
}

// ParseBool parses common boolean and availability phrases.
func ParseBool(s string) (bool, bool) {
	v := strings.ToLower(cleanExtractText(s, false))
	switch v {
	case "true", "yes", "y", "1", "on", "in stock", "available", "enabled":
		return true, true
	case "false", "no", "n", "0", "off", "out of stock", "unavailable", "disabled", "sold out":
		return false, true
	default:
		return false, false
	}
}

// ParseISODate parses common date/time formats into RFC3339 or YYYY-MM-DD.
func ParseISODate(s string) (string, bool) {
	v := cleanExtractText(s, false)
	if v == "" {
		return "", false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC().Format(time.RFC3339), true
		}
	}
	dateLayouts := []string{
		"2006-01-02",
		"2006/01/02",
		"January 2, 2006",
		"Jan 2, 2006",
		"2 January 2006",
		"2 Jan 2006",
		"02/01/2006",
		"01/02/2006",
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

// ResolveExtractURL resolves a raw link/image URL against baseURI and strips javascript: URIs.
func ResolveExtractURL(raw, baseURI string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") {
		return ""
	}
	if strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") || strings.HasPrefix(lower, "data:") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.IsAbs() {
		return u.String()
	}
	if baseURI == "" {
		return raw
	}
	b, err := url.Parse(baseURI)
	if err != nil {
		return raw
	}
	return b.ResolveReference(u).String()
}

func coerceTypedValue(raw string, typ string) (any, bool) {
	switch typ {
	case "", "string", "html":
		return raw, true
	case "int":
		n, ok := ParseNumber(raw)
		if !ok {
			return nil, false
		}
		return int(n), true
	case "number":
		n, ok := ParseNumber(raw)
		if !ok {
			return nil, false
		}
		return n, true
	case "bool":
		b, ok := ParseBool(raw)
		if !ok {
			return nil, false
		}
		return b, true
	case "money":
		mv, ok := ParseMoney(raw)
		if !ok {
			return nil, false
		}
		return mv, true
	case "date":
		d, ok := ParseISODate(raw)
		if !ok {
			return nil, false
		}
		return d, true
	case "url":
		return raw, raw != ""
	case "json":
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, false
		}
		return v, true
	default:
		return raw, true
	}
}

func normalizeHeaderKey(h string, idx int) string {
	h = strings.ToLower(cleanExtractText(h, false))
	var b strings.Builder
	for _, r := range h {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	k := strings.Trim(reNonIdent.ReplaceAllString(b.String(), "_"), "_")
	if k == "" {
		return "col_" + strconv.Itoa(idx+1)
	}
	return k
}

func dedupeHeaderKeys(headers []string, colCount int) []string {
	if colCount < len(headers) {
		colCount = len(headers)
	}
	keys := make([]string, colCount)
	seen := make(map[string]int, colCount)
	for i := 0; i < colCount; i++ {
		h := ""
		if i < len(headers) {
			h = headers[i]
		}
		base := normalizeHeaderKey(h, i)
		seen[base]++
		if seen[base] == 1 {
			keys[i] = base
		} else {
			keys[i] = base + "_" + strconv.Itoa(seen[base])
		}
	}
	return keys
}
