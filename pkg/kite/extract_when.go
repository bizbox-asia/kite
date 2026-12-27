package kite

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FieldCondition makes a field conditional on sibling fields or on a selector
// match in the same container. All set operators must hold (AND).
type FieldCondition struct {
	Field        string   `json:"field,omitempty"`
	Present      *bool    `json:"present,omitempty"`
	Equals       any      `json:"equals,omitempty"`
	NotEquals    any      `json:"not_equals,omitempty"`
	Matches      string   `json:"matches,omitempty"`
	In           []any    `json:"in,omitempty"`
	Gt           *float64 `json:"gt,omitempty"`
	Lt           *float64 `json:"lt,omitempty"`
	WhenSelector string   `json:"when_selector,omitempty"`
	Else         any      `json:"else,omitempty"`
	ElseSet      bool     `json:"-"`
}

var fieldConditionKeys = map[string]bool{
	"field": true, "present": true, "equals": true, "not_equals": true, "notEquals": true,
	"matches": true, "in": true, "gt": true, "lt": true,
	"when_selector": true, "whenSelector": true, "else": true,
}

// UnmarshalJSON accepts snake_case and camelCase aliases, rejects unknown
// operators, and records whether "else" was present (including explicit null).
func (c *FieldCondition) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for key := range raw {
		if !fieldConditionKeys[key] {
			return fmt.Errorf("invalid when operator %q", key)
		}
	}
	type alias FieldCondition
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*c = FieldCondition(a)
	if _, ok := raw["else"]; ok {
		c.ElseSet = true
	}
	if rawAlt, ok := raw["notEquals"]; ok && c.NotEquals == nil {
		if err := json.Unmarshal(rawAlt, &c.NotEquals); err != nil {
			return err
		}
	}
	if rawAlt, ok := raw["whenSelector"]; ok && c.WhenSelector == "" {
		if err := json.Unmarshal(rawAlt, &c.WhenSelector); err != nil {
			return err
		}
	}
	return nil
}

// UnmarshalJSON records whether a field-level "else" was present.
func (f *ExtractField) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	type alias ExtractField
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*f = ExtractField(a)
	if _, ok := raw["else"]; ok {
		f.ElseSet = true
	}
	if rawAlt, ok := raw["whenSelector"]; ok && f.WhenSelector == "" {
		if err := json.Unmarshal(rawAlt, &f.WhenSelector); err != nil {
			return err
		}
	}
	return nil
}

func conditionForField(spec ExtractField) (FieldCondition, bool) {
	var cond FieldCondition
	has := false
	if spec.When != nil {
		cond = *spec.When
		has = true
	}
	if spec.WhenSelector != "" {
		cond.WhenSelector = spec.WhenSelector
		has = true
	}
	if spec.ElseSet || spec.Else != nil {
		cond.Else = spec.Else
		cond.ElseSet = true
		has = true
	}
	return cond, has
}

func validateFieldCondition(fieldKey string, cond FieldCondition) error {
	hasOp := cond.Present != nil || cond.Equals != nil || cond.NotEquals != nil ||
		cond.Matches != "" || len(cond.In) > 0 || cond.Gt != nil || cond.Lt != nil
	if !hasOp && cond.WhenSelector == "" {
		return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q when requires at least one condition", fieldKey)}
	}
	if hasOp && cond.Field == "" {
		return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q when comparison operators require field", fieldKey)}
	}
	if cond.Field == fieldKey {
		return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q when cannot reference itself", fieldKey)}
	}
	if cond.Matches != "" {
		if _, err := compileExtractRegex(cond.Matches); err != nil {
			return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: field %q when.matches invalid regex: %v", fieldKey, err)}
		}
	}
	return nil
}

func toFloat64Value(v any) (float64, bool) {
	switch tv := v.(type) {
	case float64:
		return tv, true
	case int:
		return float64(tv), true
	case int64:
		return float64(tv), true
	case MoneyValue:
		return tv.Amount, true
	case string:
		return ParseNumber(tv)
	default:
		return 0, false
	}
}

func formatConditionValue(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func valuesEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return formatConditionValue(a) == formatConditionValue(b)
}

// evalFieldCondition evaluates cond against the pass-1 item values and the
// when_selector match flag gathered for the container.
func evalFieldCondition(cond FieldCondition, specKey string, item map[string]any, whenSelectorMatched bool) bool {
	if cond.WhenSelector != "" && !whenSelectorMatched {
		return false
	}
	if cond.Field == "" {
		return true
	}
	val, exists := item[cond.Field]
	if cond.Present != nil {
		nonEmpty := exists && !isEmptyExtractValue(val)
		if *cond.Present != nonEmpty {
			return false
		}
	}
	if cond.Equals != nil && !valuesEqual(val, cond.Equals) {
		return false
	}
	if cond.NotEquals != nil && valuesEqual(val, cond.NotEquals) {
		return false
	}
	if cond.Matches != "" {
		if !exists || val == nil {
			return false
		}
		re, err := compileExtractRegex(cond.Matches)
		if err != nil || !re.MatchString(formatConditionValue(val)) {
			return false
		}
	}
	if len(cond.In) > 0 {
		found := false
		for _, want := range cond.In {
			if exists && valuesEqual(val, want) {
				found = true
				break
			}
			if exists {
				if s, ok := val.(string); ok {
					if w, ok := want.(string); ok && strings.Contains(s, w) {
						found = true
						break
					}
				}
			}
		}
		if !found {
			return false
		}
	}
	if cond.Gt != nil || cond.Lt != nil {
		num, ok := toFloat64Value(val)
		if !ok {
			return false
		}
		if cond.Gt != nil && !(num > *cond.Gt) {
			return false
		}
		if cond.Lt != nil && !(num < *cond.Lt) {
			return false
		}
	}
	return true
}
