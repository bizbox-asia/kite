package kite

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// FillField describes one field for FillForm. Key and Label/Placeholder/AriaLabel/Name
// fields are matched against form controls by name, label, placeholder, or aria-label.
type FillField struct {
	Ref         string `json:"ref,omitempty"`
	Label       string `json:"label,omitempty"`
	Name        string `json:"name,omitempty"`
	Selector    string `json:"selector,omitempty"`
	Key         string `json:"key,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	AriaLabel   string `json:"aria_label,omitempty"`
	Value       string `json:"value"`
}

// FillFieldResult is the per-field outcome of FillForm.
type FillFieldResult struct {
	Target string `json:"target"`
	OK     bool   `json:"ok"`
	Valid  bool   `json:"valid"`
	Error  string `json:"error,omitempty"`
}

// FillFormOptions configures FillForm.
type FillFormOptions struct {
	Fields []FillField `json:"fields"`
	// Values is an optional key-value object mapping control labels,
	// placeholders, aria-labels, or names to values.
	Values map[string]any `json:"values,omitempty"`
	Submit bool           `json:"submit,omitempty"`
	Human  *HumanOptions  `json:"human,omitempty"`
}

// FillFormResult summarizes FillForm.
type FillFormResult struct {
	Filled           int               `json:"filled"`
	Unmatched        []string          `json:"unmatched"`
	ValidationErrors []string          `json:"validation_errors"`
	Results          []FillFieldResult `json:"results"`
	Submitted        bool              `json:"submitted,omitempty"`
}

func fillFormValueString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, fillFormValueString(item))
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(v)
	}
}

func fillFormCheckboxChecked(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	return v == "true" || v == "1" || v == "on" || v == "yes" || v == "checked"
}

func fillFormNorm(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, "\u00a0", " ")), " "))
}

// FillForm fills multiple fields (by ref, label, name, placeholder,
// aria-label, or CSS selector) and optionally submits the enclosing form.
// Fields may also be supplied as a key-value map in FillFormOptions.Values.
func (p *Page) FillForm(ctx context.Context, opts FillFormOptions) (FillFormResult, error) {
	res := FillFormResult{
		Results:          make([]FillFieldResult, 0, len(opts.Fields)+len(opts.Values)),
		Unmatched:        []string{},
		ValidationErrors: []string{},
	}
	fields := append([]FillField{}, opts.Fields...)
	if len(opts.Values) > 0 {
		keys := make([]string, 0, len(opts.Values))
		for k := range opts.Values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fields = append(fields, FillField{Key: k, Value: fillFormValueString(opts.Values[k])})
		}
	}
	var lastRef string
	for _, f := range fields {
		target := f.Ref
		label := f.Key
		if label == "" {
			label = f.Label
		}
		if label == "" {
			label = f.Name
		}
		if label == "" {
			label = f.Placeholder
		}
		if label == "" {
			label = f.AriaLabel
		}
		if label == "" {
			label = f.Selector
		}
		if label == "" {
			label = f.Ref
		}
		kind := ""
		var radios []fillFormRadioOption
		if target != "" {
			kind = p.fillFormControlKind(ctx, target)
		} else if f.Selector != "" {
			resolved, err := p.ResolveTargetRef(ctx, "", f.Selector, "")
			if err != nil || resolved == "" {
				res.Unmatched = append(res.Unmatched, label)
				errText := ""
				if err != nil {
					errText = err.Error()
				} else {
					errText = "field not found"
				}
				res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: errText})
				continue
			}
			target = resolved
			kind = p.fillFormControlKind(ctx, target)
		} else {
			key := f.Key
			if key == "" {
				key = f.Label
			}
			if key == "" {
				key = f.Name
			}
			if key == "" {
				key = f.Placeholder
			}
			if key == "" {
				key = f.AriaLabel
			}
			if key == "" {
				res.Unmatched = append(res.Unmatched, label)
				res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: "empty field key"})
				continue
			}
			info, err := p.resolveFillFormControl(ctx, key)
			if err != nil {
				return res, err
			}
			if info.Kind == "missing" || (info.Ref == "" && len(info.Radios) == 0) {
				res.Unmatched = append(res.Unmatched, key)
				res.Results = append(res.Results, FillFieldResult{Target: key, OK: false, Error: "field not matched"})
				continue
			}
			kind = info.Kind
			target = info.Ref
			radios = info.Radios
		}
		if kind == "missing" {
			res.Unmatched = append(res.Unmatched, label)
			res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: "field not found"})
			continue
		}
		if kind == "radio_group" {
			want := fillFormNorm(f.Value)
			chosen := ""
			for _, opt := range radios {
				if fillFormNorm(opt.Value) == want || fillFormNorm(opt.Label) == want {
					chosen = opt.Ref
					break
				}
			}
			if chosen == "" && want != "" {
				for _, opt := range radios {
					if strings.Contains(fillFormNorm(opt.Label), want) || strings.Contains(fillFormNorm(opt.Value), want) {
						chosen = opt.Ref
						break
					}
				}
			}
			if chosen == "" {
				res.Unmatched = append(res.Unmatched, label)
				res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: "radio option not matched"})
				continue
			}
			target = chosen
			kind = "radio"
		}
		var fillErr error
		switch kind {
		case "select":
			_, fillErr = p.SelectWith(ctx, target, SelectOptions{Values: []string{f.Value}, CaseInsensitive: true})
		case "checkbox", "radio":
			checked := fillFormCheckboxChecked(f.Value)
			if kind == "radio" {
				val := strings.ToLower(strings.TrimSpace(f.Value))
				checked = checked || (val != "" && val != "false" && val != "0" && val != "no" && val != "off")
			}
			if err := p.waitRef(ctx, target, 0); err != nil {
				fillErr = err
			} else if kind == "radio" && checked {
				fillErr = p.setFillFormRadio(ctx, target)
			} else {
				_, fillErr = p.evalInternal(ctx, `(ref, checked) => {
					const el = window.__kite_refs && window.__kite_refs[ref];
					if (!el) return false;
					if (el.checked !== checked) {
						el.checked = checked;
						el.dispatchEvent(new Event('input', { bubbles: true }));
						el.dispatchEvent(new Event('change', { bubbles: true }));
					}
					return true;
				}`, target, checked)
				if fillErr == nil {
					p.invalidateCache()
				}
			}
		case "combobox":
			_, fillErr = p.chooseOption(ctx, ActOptions{Ref: target, Value: f.Value, Human: opts.Human}, DefaultActionTimeout)
		default:
			fillErr = p.FillWith(ctx, target, f.Value, opts.Human)
		}
		if fillErr != nil {
			res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: fillErr.Error()})
			return res, fillErr
		}
		lastRef = target
		valid := p.fillFormFieldValid(ctx, target)
		res.Filled++
		res.Results = append(res.Results, FillFieldResult{Target: label, OK: true, Valid: valid})
	}
	res.ValidationErrors = p.fillFormValidationErrors(ctx)
	if opts.Submit && lastRef != "" && len(res.ValidationErrors) == 0 {
		v, err := p.evalInternal(ctx, `(ref) => {
			const el = window.__kite_refs && window.__kite_refs[ref];
			const form = el && (el.form || el.closest('form'));
			if (!form) return false;
			if (form.requestSubmit) form.requestSubmit(); else form.submit();
			return true;
		}`, lastRef)
		if err != nil {
			return res, err
		}
		_ = v.Unmarshal(&res.Submitted)
	}
	return res, nil
}
