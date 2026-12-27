package kite

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"time"
)

type fieldSpec struct {
	index       []int
	name        string
	autoField   string
	schemaPaths []string
	kvKeys      []string
	selector    string
	attr        string
	textMode    string
	typ         string
	regex       string
	all         bool
	resolveURL  bool
	required    bool
	isExtra     bool
	isIgnored   bool
	fieldType   reflect.Type
}

type structSpec struct {
	typ        reflect.Type
	fields     []fieldSpec
	extraIndex []int
	hasExtra   bool
}

var structSpecCache sync.Map // map[reflect.Type]*structSpec

func inspectStructSpec(t reflect.Type) (*structSpec, error) {
	if t == nil || t.Kind() != reflect.Struct {
		name := "<nil>"
		if t != nil {
			name = t.String()
		}
		return nil, fmt.Errorf("bind: target type %s must be a struct", name)
	}
	if cached, ok := structSpecCache.Load(t); ok {
		return cached.(*structSpec), nil
	}
	spec := &structSpec{typ: t}
	collectStructFields(t, nil, spec, make(map[reflect.Type]bool))
	actual, _ := structSpecCache.LoadOrStore(t, spec)
	return actual.(*structSpec), nil
}

func collectStructFields(t reflect.Type, prefix []int, spec *structSpec, visited map[reflect.Type]bool) {
	if visited[t] {
		return
	}
	visited[t] = true
	defer delete(visited, t)

	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		idx := append(append([]int(nil), prefix...), i)
		if sf.Anonymous {
			ft := sf.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				collectStructFields(ft, idx, spec, visited)
				continue
			}
		}
		fs := parseFieldTag(sf, idx)
		if fs.isIgnored {
			continue
		}
		if fs.isExtra {
			spec.hasExtra = true
			spec.extraIndex = idx
			continue
		}
		spec.fields = append(spec.fields, fs)
	}
}

func parseFieldTag(sf reflect.StructField, idx []int) fieldSpec {
	fs := fieldSpec{
		index:     idx,
		fieldType: sf.Type,
	}
	if jTag := sf.Tag.Get("json"); jTag != "" {
		name := strings.Split(jTag, ",")[0]
		if name != "" && name != "-" {
			fs.name = name
		}
	}
	if fs.name == "" {
		fs.name = toSnakeCase(sf.Name)
	}

	kTag := sf.Tag.Get("kite")
	if kTag == "-" {
		fs.isIgnored = true
		return fs
	}
	if kTag == "" {
		return fs
	}
	for _, part := range strings.Split(kTag, ",") {
		part = strings.TrimSpace(part)
		switch {
		case part == "extra":
			fs.isExtra = true
		case part == "all":
			fs.all = true
		case part == "resolveUrl":
			fs.resolveURL = true
		case part == "required":
			fs.required = true
		case strings.HasPrefix(part, "auto:"):
			fs.autoField = strings.TrimPrefix(part, "auto:")
		case strings.HasPrefix(part, "schema:"):
			raw := strings.TrimPrefix(part, "schema:")
			for _, p := range strings.Split(raw, "|") {
				if p = strings.TrimSpace(p); p != "" {
					fs.schemaPaths = append(fs.schemaPaths, p)
				}
			}
		case strings.HasPrefix(part, "kv:"):
			raw := strings.TrimPrefix(part, "kv:")
			for _, k := range strings.Split(raw, "|") {
				if k = strings.TrimSpace(k); k != "" {
					fs.kvKeys = append(fs.kvKeys, strings.ToLower(k))
				}
			}
		case strings.HasPrefix(part, "selector:"):
			fs.selector = strings.TrimPrefix(part, "selector:")
		case strings.HasPrefix(part, "attr:"):
			fs.attr = strings.TrimPrefix(part, "attr:")
		case strings.HasPrefix(part, "textMode:"):
			fs.textMode = strings.TrimPrefix(part, "textMode:")
		case strings.HasPrefix(part, "type:"):
			fs.typ = strings.TrimPrefix(part, "type:")
		case strings.HasPrefix(part, "regex:"):
			fs.regex = strings.TrimPrefix(part, "regex:")
		}
	}
	return fs
}

func toSnakeCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r + ('a' - 'A'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// BindMap decodes src into a typed Go struct T using kite/json tags and
// extract_parse coercion rules.
func BindMap[T any](src map[string]any, baseURI string) (T, error) {
	var zero T
	spec, err := inspectStructSpec(reflect.TypeOf(zero))
	if err != nil {
		return zero, err
	}
	rv := reflect.New(spec.typ).Elem()
	used := make(map[string]bool, len(spec.fields))
	if err := bindStructFields(rv, spec, src, baseURI, used); err != nil {
		return zero, err
	}
	if spec.hasExtra && len(src) > 0 {
		extra := make(map[string]any)
		for k, v := range src {
			if !used[k] && !strings.HasPrefix(k, "@") {
				extra[k] = v
			}
		}
		if len(extra) > 0 {
			rv.FieldByIndex(spec.extraIndex).Set(reflect.ValueOf(extra))
		}
	}
	return rv.Interface().(T), nil
}

func fieldByIndexAlloc(v reflect.Value, index []int) reflect.Value {
	for _, i := range index {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(i)
	}
	return v
}

func bindStructFields(rv reflect.Value, spec *structSpec, src map[string]any, baseURI string, used map[string]bool) error {
	for _, fs := range spec.fields {
		raw, matchedKey, found := lookupFieldSource(src, fs)
		if !found || raw == nil {
			continue
		}
		if matchedKey != "" && used != nil {
			used[matchedKey] = true
		}
		if fs.regex != "" {
			if re, err := compileExtractRegex(fs.regex); err == nil {
				s := fmt.Sprint(raw)
				if sub := re.FindStringSubmatch(s); len(sub) > 1 {
					raw = sub[1]
				} else if len(sub) == 1 {
					raw = sub[0]
				}
			}
		}
		fv := fieldByIndexAlloc(rv, fs.index)
		_ = setCoercedValue(fv, raw, fs, baseURI)
	}
	return nil
}

func lookupFieldSource(src map[string]any, fs fieldSpec) (any, string, bool) {
	for _, path := range fs.schemaPaths {
		if v, ok := lookupDotPath(src, path); ok {
			top := strings.Split(path, ".")[0]
			return v, top, true
		}
	}
	if fs.name != "" {
		if v, ok := src[fs.name]; ok {
			return v, fs.name, true
		}
	}
	if fs.autoField != "" {
		if v, ok := src[fs.autoField]; ok {
			return v, fs.autoField, true
		}
	}
	return nil, "", false
}

func lookupDotPath(src map[string]any, path string) (any, bool) {
	if src == nil || path == "" {
		return nil, false
	}
	parts := strings.Split(path, ".")
	var cur any = src
	for _, part := range parts {
		switch tv := cur.(type) {
		case map[string]any:
			v, ok := tv[part]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			if len(tv) == 0 {
				return nil, false
			}
			if m, ok := tv[0].(map[string]any); ok {
				v, ok := m[part]
				if !ok {
					return nil, false
				}
				cur = v
			} else {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return cur, cur != nil
}

var (
	moneyType = reflect.TypeOf(MoneyValue{})
	timeType  = reflect.TypeOf(time.Time{})
)

func setCoercedValue(dst reflect.Value, raw any, fs fieldSpec, baseURI string) bool {
	if !dst.CanSet() || raw == nil {
		return false
	}
	if dst.Kind() == reflect.Pointer {
		if s, ok := raw.(string); ok && strings.TrimSpace(s) == "" {
			return false
		}
		elem := reflect.New(dst.Type().Elem())
		if !setCoercedValue(elem.Elem(), raw, fs, baseURI) {
			return false
		}
		dst.Set(elem)
		return true
	}

	if dst.Type() == moneyType {
		mv, ok := coerceMoney(raw)
		if !ok {
			return false
		}
		dst.Set(reflect.ValueOf(mv))
		return true
	}
	if dst.Type() == timeType {
		iso, ok := ParseISODate(fmt.Sprint(raw))
		if !ok {
			return false
		}
		var tm time.Time
		var err error
		if len(iso) == 10 {
			tm, err = time.Parse("2006-01-02", iso)
		} else {
			tm, err = time.Parse(time.RFC3339, iso)
		}
		if err != nil {
			return false
		}
		dst.Set(reflect.ValueOf(tm))
		return true
	}

	if dst.Kind() == reflect.Slice {
		return setSliceValue(dst, raw, fs, baseURI)
	}
	if dst.Kind() == reflect.Struct {
		if m, ok := raw.(map[string]any); ok {
			subSpec, err := inspectStructSpec(dst.Type())
			if err != nil {
				return false
			}
			_ = bindStructFields(dst, subSpec, m, baseURI, nil)
			return true
		}
		return false
	}

	switch dst.Kind() {
	case reflect.String:
		s := cleanExtractText(fmt.Sprint(raw), false)
		if fs.typ == "date" {
			if iso, ok := ParseISODate(s); ok {
				s = iso
			}
		} else if fs.resolveURL || fs.typ == "url" {
			s = ResolveExtractURL(s, baseURI)
		}
		dst.SetString(s)
		return s != ""
	case reflect.Int, reflect.Int64:
		if n, ok := parseAnyFloat(raw); ok {
			dst.SetInt(int64(math.Round(n)))
			return true
		}
	case reflect.Float64:
		if n, ok := parseAnyFloat(raw); ok {
			dst.SetFloat(n)
			return true
		}
	case reflect.Bool:
		switch tv := raw.(type) {
		case bool:
			dst.SetBool(tv)
			return true
		default:
			if b, ok := ParseBool(fmt.Sprint(raw)); ok {
				dst.SetBool(b)
				return true
			}
		}
	case reflect.Interface:
		dst.Set(reflect.ValueOf(raw))
		return true
	}
	return false
}

func setSliceValue(dst reflect.Value, raw any, fs fieldSpec, baseURI string) bool {
	elemType := dst.Type().Elem()
	var items []any
	switch tv := raw.(type) {
	case []any:
		items = tv
	case []string:
		items = make([]any, len(tv))
		for i, s := range tv {
			items[i] = s
		}
	case string:
		if fs.name == "keywords" {
			for _, part := range strings.Split(tv, ",") {
				if p := strings.TrimSpace(part); p != "" {
					items = append(items, p)
				}
			}
		} else {
			items = []any{tv}
		}
	default:
		items = []any{raw}
	}
	slice := reflect.MakeSlice(dst.Type(), 0, len(items))
	for _, it := range items {
		el := reflect.New(elemType).Elem()
		if setCoercedValue(el, it, fs, baseURI) {
			slice = reflect.Append(slice, el)
		}
	}
	if slice.Len() == 0 {
		return false
	}
	dst.Set(slice)
	return true
}

func coerceMoney(raw any) (MoneyValue, bool) {
	switch tv := raw.(type) {
	case MoneyValue:
		return tv, true
	case *MoneyValue:
		if tv != nil {
			return *tv, true
		}
	case map[string]any:
		if amt, ok := parseAnyFloat(tv["amount"]); ok {
			curr, _ := tv["currency"].(string)
			r, _ := tv["raw"].(string)
			return MoneyValue{Amount: amt, Currency: curr, Raw: r}, true
		}
		if amt, ok := parseAnyFloat(tv["price"]); ok {
			curr, _ := tv["priceCurrency"].(string)
			return MoneyValue{Amount: amt, Currency: curr}, true
		}
	default:
		return ParseMoney(fmt.Sprint(raw))
	}
	return MoneyValue{}, false
}

// AutoExtractAs runs Page.AutoExtract and binds the resolved fields into T.
func AutoExtractAs[T any](ctx context.Context, p *Page) (T, map[string]MappedField, error) {
	var zero T
	spec, err := inspectStructSpec(reflect.TypeOf(zero))
	if err != nil {
		return zero, nil, err
	}
	var wantFields []string
	seen := make(map[string]bool)
	for _, fs := range spec.fields {
		key := fs.autoField
		if key == "" {
			key = fs.name
		}
		if key != "" && !seen[key] {
			seen[key] = true
			wantFields = append(wantFields, key)
		}
	}
	mapped, err := p.AutoExtract(ctx, wantFields...)
	if err != nil {
		return zero, nil, err
	}
	flat := make(map[string]any, len(mapped))
	for k, mf := range mapped {
		flat[k] = mf.Value
	}
	out, err := BindMap[T](flat, "")
	if err != nil {
		return zero, mapped, err
	}
	return out, mapped, nil
}

// ExtractAs runs Page.Extract (synthesizing opts.Fields from T's kite tags when
// opts.Fields is empty) and decodes each extracted item into []T.
func ExtractAs[T any](ctx context.Context, p *Page, opts ExtractOptions) ([]T, ExtractResult, error) {
	var zero T
	spec, err := inspectStructSpec(reflect.TypeOf(zero))
	if err != nil {
		return nil, ExtractResult{}, err
	}
	if len(opts.Fields) == 0 {
		opts.Fields = make(map[string]ExtractField, len(spec.fields))
		for _, fs := range spec.fields {
			if fs.selector == "" && fs.attr == "" && fs.textMode == "" {
				continue
			}
			opts.Fields[fs.name] = ExtractField{
				Selector:   fs.selector,
				Attr:       fs.attr,
				TextMode:   fs.textMode,
				Type:       fs.typ,
				Regex:      fs.regex,
				All:        fs.all,
				ResolveURL: fs.resolveURL,
				Required:   fs.required,
			}
		}
	}
	res, err := p.Extract(ctx, opts)
	if err != nil {
		return nil, res, err
	}
	baseURI := ""
	if res.Diagnostics != nil {
		baseURI = res.Diagnostics.URL
	}
	out := make([]T, 0, len(res.Items))
	for _, item := range res.Items {
		v, bErr := BindMap[T](item, baseURI)
		if bErr != nil {
			return nil, res, bErr
		}
		out = append(out, v)
	}
	return out, res, nil
}
