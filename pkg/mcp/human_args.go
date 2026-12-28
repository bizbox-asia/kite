package mcp

import (
	"fmt"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// parseHumanArgs decodes the per-call human overrides accepted by click, fill,
// hover, drag, scroll, type, act and mouse. It returns nil when none are set.
func parseHumanArgs(args map[string]any) (*kite.HumanOptions, error) {
	var opts *kite.HumanOptions
	ensure := func() *kite.HumanOptions {
		if opts == nil {
			opts = &kite.HumanOptions{}
		}
		return opts
	}
	if raw, ok := args["human"]; ok && raw != nil {
		b, isBool := raw.(bool)
		if !isBool {
			return nil, fmt.Errorf("human must be a boolean")
		}
		ensure().Enabled = &b
	}
	if raw, ok := args["human_profile"]; ok && raw != nil {
		p, isStr := raw.(string)
		if !isStr {
			return nil, fmt.Errorf("human_profile must be a string")
		}
		if p != "" {
			if _, err := kite.HumanProfileSpecFor(p); err != nil {
				return nil, err
			}
			ensure().Profile = p
		}
	}
	if raw, ok := args["move_ms"]; ok && raw != nil {
		ms, isNum := raw.(float64)
		if !isNum {
			return nil, fmt.Errorf("move_ms must be a number")
		}
		if ms < 0 {
			return nil, fmt.Errorf("move_ms must be >= 0")
		}
		if ms > 0 {
			ensure().MoveMs = ms
		}
	}
	if raw, ok := args["pre_click_dwell_ms"]; ok && raw != nil {
		ms, isNum := raw.(float64)
		if !isNum {
			return nil, fmt.Errorf("pre_click_dwell_ms must be a number")
		}
		if ms < 0 {
			return nil, fmt.Errorf("pre_click_dwell_ms must be >= 0")
		}
		dwell := ms
		ensure().PreClickDwellMs = &dwell
	}
	if raw, ok := args["hold_ms"]; ok && raw != nil {
		ms, isNum := raw.(float64)
		if !isNum {
			return nil, fmt.Errorf("hold_ms must be a number")
		}
		if ms < 0 {
			return nil, fmt.Errorf("hold_ms must be >= 0")
		}
		hold := ms
		ensure().HoldMs = &hold
	}
	if raw, ok := args["grab_dwell_ms"]; ok && raw != nil {
		ms, isNum := raw.(float64)
		if !isNum {
			return nil, fmt.Errorf("grab_dwell_ms must be a number")
		}
		if ms < 0 {
			return nil, fmt.Errorf("grab_dwell_ms must be >= 0")
		}
		grab := ms
		ensure().GrabDwellMs = &grab
	}
	if raw, ok := args["release_dwell_ms"]; ok && raw != nil {
		ms, isNum := raw.(float64)
		if !isNum {
			return nil, fmt.Errorf("release_dwell_ms must be a number")
		}
		if ms < 0 {
			return nil, fmt.Errorf("release_dwell_ms must be >= 0")
		}
		release := ms
		ensure().ReleaseDwellMs = &release
	}
	if raw, ok := args["duration_ms"]; ok && raw != nil {
		ms, isNum := raw.(float64)
		if !isNum {
			return nil, fmt.Errorf("duration_ms must be a number")
		}
		if ms < 0 {
			return nil, fmt.Errorf("duration_ms must be >= 0")
		}
		if ms > 0 {
			duration := ms
			ensure().WheelDurationMs = &duration
		}
	}
	if raw, ok := args["typo_rate"]; ok && raw != nil {
		rate, isNum := raw.(float64)
		if !isNum {
			return nil, fmt.Errorf("typo_rate must be a number")
		}
		if rate < 0 || rate > 1 {
			return nil, fmt.Errorf("typo_rate must be between 0 and 1")
		}
		r := rate
		ensure().TypoRate = &r
	}
	return opts, nil
}
