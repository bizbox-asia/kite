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
	if isCleanASCII(s) {
		return s
	}
	s = reZeroWidth.Replace(s)
	return strings.TrimSpace(reMultiWS.ReplaceAllString(s, " "))
}

func isCleanASCII(s string) bool {
	n := len(s)
	if n == 0 {
		return true
	}
	if s[0] <= ' ' || s[n-1] <= ' ' {
		return false
	}
	prevSpace := false
	for i := 0; i < n; i++ {
		c := s[i]
		if c < ' ' || c >= 0x80 {
			return false
		}
		if c == ' ' {
			if prevSpace {
				return false
			}
			prevSpace = true
		} else {
			prevSpace = false
		}
	}
	return true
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
		case strings.HasPrefix(tr, "replace:"):
			rest := strings.TrimPrefix(tr, "replace:")
			if old, newVal, ok := strings.Cut(rest, ":"); ok {
				s = strings.ReplaceAll(s, old, newVal)
			}
		case strings.HasPrefix(tr, "regex_replace:"):
			rest := strings.TrimPrefix(tr, "regex_replace:")
			if pat, repl, ok := strings.Cut(rest, ":"); ok {
				if re, err := compileExtractRegex(pat); err == nil {
					s = re.ReplaceAllString(s, repl)
				}
			}
		case tr == "basename":
			if idx := strings.LastIndexAny(s, `/\`); idx >= 0 {
				s = s[idx+1:]
			}
		case tr == "dirname":
			if idx := strings.LastIndexAny(s, `/\`); idx > 0 {
				s = s[:idx]
			}
		case tr == "first":
			if f := strings.Fields(s); len(f) > 0 {
				s = f[0]
			}
		case tr == "last":
			if f := strings.Fields(s); len(f) > 0 {
				s = f[len(f)-1]
			}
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

// ParseNumber parses US ("1,234.56") and EU ("1.234,56") formatted numbers,
// Vietnamese multipliers ("1,5 triệu", "2 nghìn", "150k", "1,5 tỷ"), and
// ranges (returns the lower bound by default; use ParseNumberBound/Range field
// for explicit min/max).
func ParseNumber(s string) (float64, bool) {
	return parseNumberBound(s, "")
}

func parseNumberBound(s, rangeSel string) (float64, bool) {
	s = cleanExtractText(s, false)
	if s == "" {
		return 0, false
	}
	if left, right, isRange := splitNumberRange(s); isRange {
		lv, lok, lm := parseNumberValueToken(left)
		rv, rok, rm := parseNumberValueToken(right)
		if lok && rok {
			if lm == 1 && rm != 1 {
				lv *= rm
			}
			if rangeSel == "max" {
				return rv, true
			}
			return lv, true
		}
	}
	v, ok, _ := parseNumberValueToken(s)
	return v, ok
}

func parseNumberValueToken(s string) (float64, bool, float64) {
	s = cleanExtractText(s, false)
	if s == "" {
		return 0, false, 1
	}
	loc := reMoneyAmount.FindStringIndex(s)
	if loc == nil {
		return 0, false, 1
	}
	numStr := s[loc[0]:loc[1]]
	suffix := s[loc[1]:]
	mult := numberMultiplier(suffix)
	v, ok := parseNumericString(numStr)
	if !ok {
		return 0, false, 1
	}
	return v * mult, true, mult
}

func parseNumericString(numStr string) (float64, bool) {
	numStr = strings.ReplaceAll(strings.TrimSpace(numStr), " ", "")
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
			// Decimal comma: 12,50 or 1,5
			numStr = strings.ReplaceAll(numStr, ",", ".")
		}
	case lastDot >= 0:
		dots := strings.Count(numStr, ".")
		after := len(numStr) - lastDot - 1
		if dots > 1 || (dots == 1 && after == 3 && len(numStr) >= 5 && !strings.HasPrefix(numStr, "0.")) {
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

func numberMultiplier(suffix string) float64 {
	trimmed := strings.TrimLeftFunc(suffix, unicode.IsSpace)
	lower := strings.ToLower(trimmed)
	for _, m := range []struct {
		word string
		mult float64
	}{
		{"nghìn", 1e3}, {"nghin", 1e3}, {"ngàn", 1e3}, {"ngan", 1e3},
		{"triệu", 1e6}, {"trieu", 1e6},
		{"tỷ", 1e9}, {"ty", 1e9},
		{"k", 1e3},
	} {
		if !strings.HasPrefix(lower, m.word) {
			continue
		}
		rest := lower[len(m.word):]
		if rest == "" {
			return m.mult
		}
		var first rune
		for _, r := range rest {
			first = r
			break
		}
		if !unicode.IsLetter(first) && !unicode.IsDigit(first) {
			return m.mult
		}
	}
	return 1
}

func isRangeDash(r rune) bool {
	return r == '-' || r == '–' || r == '—' || r == '−'
}

// splitNumberRange splits "100-200k", "1.200.000₫ - 1.500.000₫" or
// "1,5 - 2 triệu" into left and right numeric tokens (each keeping its suffix).
func splitNumberRange(s string) (string, string, bool) {
	loc := reMoneyAmount.FindStringIndex(s)
	if loc == nil {
		return "", "", false
	}
	firstEnd := loc[1]
	rest := s[firstEnd:]
	sepIdx, sepLen := findRangeSeparator(rest)
	if sepIdx < 0 {
		return "", "", false
	}
	leftSuffix := rest[:sepIdx]
	after := strings.TrimLeftFunc(rest[sepIdx+sepLen:], unicode.IsSpace)
	loc2 := reMoneyAmount.FindStringIndex(after)
	if loc2 == nil {
		return "", "", false
	}
	prefix := strings.TrimSpace(after[:loc2[0]])
	if prefix != "" && !isCurrencyPrefix(prefix) {
		return "", "", false
	}
	left := s[:firstEnd] + leftSuffix
	right := after[loc2[0]:]
	return left, right, true
}

func findRangeSeparator(rest string) (int, int) {
	bestIdx := -1
	bestLen := 0
	for i, r := range rest {
		if isRangeDash(r) {
			if bestIdx < 0 || i < bestIdx {
				bestIdx = i
				bestLen = len(string(r))
			}
			break
		}
	}
	lower := strings.ToLower(rest)
	for _, word := range []string{" đến ", " den ", " to "} {
		if idx := strings.Index(lower, word); idx >= 0 && (bestIdx < 0 || idx < bestIdx) {
			bestIdx = idx
			bestLen = len(word)
		}
	}
	return bestIdx, bestLen
}

func isCurrencyPrefix(prefix string) bool {
	for _, r := range prefix {
		switch r {
		case '$', '€', '£', '¥', '₫', 'đ', 'Đ':
		default:
			if !unicode.IsSpace(r) {
				return false
			}
		}
	}
	return true
}

// ParseMoney parses a currency amount and ISO-4217 currency code from text.
func ParseMoney(s string) (MoneyValue, bool) {
	return parseMoneyBound(s, "")
}

func parseMoneyBound(s, rangeSel string) (MoneyValue, bool) {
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
	amt, ok := parseNumberBound(raw, rangeSel)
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
	return coerceTypedValueWithRange(raw, typ, "")
}

func coerceTypedValueWithRange(raw string, typ string, rangeSel string) (any, bool) {
	switch typ {
	case "", "string", "html":
		return raw, true
	case "int":
		n, ok := parseNumberBound(raw, rangeSel)
		if !ok {
			return nil, false
		}
		return int(n), true
	case "number":
		n, ok := parseNumberBound(raw, rangeSel)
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
		mv, ok := parseMoneyBound(raw, rangeSel)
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
	h = cleanExtractText(h, false)
	var b strings.Builder
	b.Grow(len(h))
	prevUnder := true // trim leading underscores
	for _, r := range h {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if r >= 'A' && r <= 'Z' {
				r += 'a' - 'A'
			} else if r >= 0x80 {
				r = unicode.ToLower(r)
			}
			b.WriteRune(r)
			prevUnder = false
		} else if !prevUnder {
			b.WriteByte('_')
			prevUnder = true
		}
	}
	k := strings.TrimSuffix(b.String(), "_")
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

// vietnameseASCII folds Vietnamese precomposed characters to their ASCII base.
var vietnameseASCII = map[rune]rune{
	'à': 'a', 'á': 'a', 'ạ': 'a', 'ả': 'a', 'ã': 'a',
	'â': 'a', 'ầ': 'a', 'ấ': 'a', 'ậ': 'a', 'ẩ': 'a', 'ẫ': 'a',
	'ă': 'a', 'ằ': 'a', 'ắ': 'a', 'ặ': 'a', 'ẳ': 'a', 'ẵ': 'a',
	'è': 'e', 'é': 'e', 'ẹ': 'e', 'ẻ': 'e', 'ẽ': 'e',
	'ê': 'e', 'ề': 'e', 'ế': 'e', 'ệ': 'e', 'ể': 'e', 'ễ': 'e',
	'ì': 'i', 'í': 'i', 'ị': 'i', 'ỉ': 'i', 'ĩ': 'i',
	'ò': 'o', 'ó': 'o', 'ọ': 'o', 'ỏ': 'o', 'õ': 'o',
	'ô': 'o', 'ồ': 'o', 'ố': 'o', 'ộ': 'o', 'ổ': 'o', 'ỗ': 'o',
	'ơ': 'o', 'ờ': 'o', 'ớ': 'o', 'ợ': 'o', 'ở': 'o', 'ỡ': 'o',
	'ù': 'u', 'ú': 'u', 'ụ': 'u', 'ủ': 'u', 'ũ': 'u',
	'ư': 'u', 'ừ': 'u', 'ứ': 'u', 'ự': 'u', 'ử': 'u', 'ữ': 'u',
	'ỳ': 'y', 'ý': 'y', 'ỵ': 'y', 'ỷ': 'y', 'ỹ': 'y',
	'đ': 'd', 'ð': 'd',
}

// normalizeKeyCaseASCII folds case and Vietnamese diacritics to ASCII and
// replaces runs of non [a-z0-9] characters with a single underscore.
// "Giá bán" -> "gia_ban".
func normalizeKeyCaseASCII(s string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if mapped, ok := vietnameseASCII[r]; ok {
			r = mapped
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if b.Len() > 0 && !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.TrimRight(b.String(), "_")
}
