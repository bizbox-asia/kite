package mcp

import (
	"fmt"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// parseHumanPauseArgs decodes and validates human_pause tool arguments.
func parseHumanPauseArgs(args map[string]any) (kite.HumanPauseOptions, error) {
	var opts kite.HumanPauseOptions
	if raw, ok := args["min_ms"]; ok && raw != nil {
		ms, isNum := raw.(float64)
		if !isNum {
			return opts, fmt.Errorf("human_pause: min_ms must be a number")
		}
		opts.MinMs = ms
	}
	if raw, ok := args["max_ms"]; ok && raw != nil {
		ms, isNum := raw.(float64)
		if !isNum {
			return opts, fmt.Errorf("human_pause: max_ms must be a number")
		}
		opts.MaxMs = ms
	}
	if raw, ok := args["drift"]; ok && raw != nil {
		drift, isBool := raw.(bool)
		if !isBool {
			return opts, fmt.Errorf("human_pause: drift must be a boolean")
		}
		opts.Drift = drift
	}
	return kite.NormalizeHumanPauseOptions(opts)
}

// parseStepReadDwell decodes the optional per-step read_dwell object used by
// run_flow steps.
func parseStepReadDwell(step map[string]any) (*kite.HumanPauseOptions, error) {
	raw, ok := step["read_dwell"]
	if !ok || raw == nil {
		return nil, nil
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("read_dwell must be an object {min_ms, max_ms, drift}")
	}
	for k := range obj {
		switch k {
		case "min_ms", "max_ms", "drift":
		default:
			return nil, fmt.Errorf("unknown read_dwell field %q", k)
		}
	}
	opts, err := parseHumanPauseArgs(obj)
	if err != nil {
		return nil, err
	}
	return &opts, nil
}
