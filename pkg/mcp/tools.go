package mcp

func toolDefs() []Tool {
	core := coreToolDefs()
	stateMedia := stateMediaToolDefs()
	interactFlow := interactFlowToolDefs()
	defs := make([]Tool, 0, len(core)+len(stateMedia)+len(interactFlow))
	defs = append(defs, core...)
	defs = append(defs, stateMedia...)
	defs = append(defs, interactFlow...)
	for i := range defs {
		if len(defs[i].OutputSchema) == 0 {
			defs[i].OutputSchema = genericOutputSchema(defs[i].Name + " structured output")
		}
	}
	annotateTools(defs)
	return defs
}

// ToolDefs returns a copy of all MCP tool definitions with titles and
// annotations.
func ToolDefs() []Tool {
	defs := toolDefs()
	out := make([]Tool, len(defs))
	copy(out, defs)
	return out
}

func flowConditionSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"description":          "Safe declarative predicate over a prior step output, current URL, or current diagnose state (no JS eval)",
		"additionalProperties": true,
		"properties": map[string]any{
			"source":   stringProp("Source: steps.N.path, steps.last.path, url[.path|hostname|path|query|...], or diagnose[.state|.confidence|.evidence]"),
			"field":    stringProp("Alias of source"),
			"ref":      stringProp("Alias of source"),
			"path":     stringProp("Alias of source"),
			"op":       enumProp("Predicate operator", "equals", "contains", "exists", "state_in", "not_equals"),
			"operator": stringProp("Alias of op"),
			"value":    map[string]any{"description": "Operand for equals, contains, exists, or state_in"},
			"equals":   map[string]any{"description": "Shorthand equals operand"},
			"contains": map[string]any{"description": "Shorthand contains operand"},
			"exists":   map[string]any{"description": "Shorthand exists boolean"},
			"state_in": map[string]any{
				"type":        "array",
				"description": "Shorthand state_in list",
				"items":       map[string]any{},
			},
		},
	}
}

func flowBranchStepItemSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"tool": stringProp("Target MCP tool name"),
			"args": map[string]any{"type": "object", "additionalProperties": true, "description": "Arguments for the branch step tool"},
			"read_dwell": map[string]any{
				"type":                 "object",
				"description":          "Reading pause after this branch step",
				"additionalProperties": false,
				"properties": map[string]any{
					"min_ms": numberProp("Minimum jittered pause in ms (default 250)"),
					"max_ms": numberProp("Maximum jittered pause in ms (default 800)"),
					"drift":  boolProp("Emit small bounded pointer micro-drift events during the pause"),
				},
			},
			"retry": map[string]any{
				"type":                 "object",
				"description":          "Per-step retry policy for transient failures",
				"additionalProperties": false,
				"properties": map[string]any{
					"max":          map[string]any{"type": "number", "minimum": 1, "maximum": 5, "description": "Total attempts including the first (max 5)"},
					"max_attempts": map[string]any{"type": "number", "minimum": 1, "maximum": 5, "description": "Alias of max (total attempts including the first)"},
					"backoff_ms":   map[string]any{"type": "number", "minimum": 0, "maximum": 10000, "description": "Delay between attempts in ms (default 0, max 10000)"},
					"on_codes":     stringsArrayProp("Error codes to retry (default transient: timeout, element_not_actionable, cdp_error, navigation_failed, rate_limited)"),
					"retry_on":     stringsArrayProp("Alias of on_codes"),
				},
			},
		},
		"required": []string{"tool"},
	}
}

func objectSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func stringProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func numberProp(desc string) map[string]any {
	return map[string]any{"type": "number", "description": desc}
}

func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func arrayProp(desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": map[string]any{"type": "object"}}
}

func stringsArrayProp(desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": map[string]any{"type": "string"}}
}

func enumProp(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

func modifierArrayProp(desc string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": desc,
		"items":       map[string]any{"type": "string", "enum": []string{"Alt", "Control", "Meta", "Shift"}},
	}
}

// humanArgsProps are the per-call human-input override parameters shared by
// click, fill, hover, drag, scroll, type, act and mouse.
func humanArgsProps() map[string]any {
	return map[string]any{
		"human":         boolProp("Force human-like motion for this call (true) or instant (false); default inherits --human-input"),
		"human_profile": enumProp("Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)", "natural", "slow", "careful"),
		"move_ms": map[string]any{
			"type":        "number",
			"minimum":     0,
			"description": "Override the total glide duration in milliseconds for this call",
		},
	}
}

// humanClickArgsProps are the per-call human overrides for tools that dispatch
// clicks (click, act, mouse), including pre-click dwell and press-hold timing.
func humanClickArgsProps() map[string]any {
	props := humanArgsProps()
	props["pre_click_dwell_ms"] = map[string]any{
		"type":        "number",
		"minimum":     0,
		"description": "Pre-click hover pause before mousePressed in ms (profile defaults: natural 70, slow 110, careful 150)",
	}
	props["hold_ms"] = map[string]any{
		"type":        "number",
		"minimum":     0,
		"description": "Mouse press-to-release hold duration in ms (profile defaults: natural 70, slow 90, careful 120)",
	}
	return props
}

// humanDragArgsProps are the per-call human overrides for drag, including
// grab and release dwell timing.
func humanDragArgsProps() map[string]any {
	props := humanArgsProps()
	props["grab_dwell_ms"] = map[string]any{
		"type":        "number",
		"minimum":     0,
		"description": "Pause after mousePressed before the drag path starts in ms (profile defaults: natural 70, slow 110, careful 150)",
	}
	props["release_dwell_ms"] = map[string]any{
		"type":        "number",
		"minimum":     0,
		"description": "Pause after the drag path before mouseReleased in ms (profile defaults: natural 70, slow 100, careful 140)",
	}
	return props
}

// humanScrollArgsProps are the per-call human overrides for scroll, including
// the inertial wheel burst duration.
func humanScrollArgsProps() map[string]any {
	props := humanArgsProps()
	props["duration_ms"] = map[string]any{
		"type":        "number",
		"minimum":     0,
		"description": "Total human inertial wheel burst duration in ms (profile defaults: natural 420, slow 720, careful 1100)",
	}
	return props
}

func typoRateProp() map[string]any {
	return map[string]any{
		"type":        "number",
		"minimum":     0,
		"maximum":     1,
		"description": "Probability (0-1) per character of a simulated typo self-corrected with Backspace; default 0 (off)",
	}
}

// humanTypingArgsProps are the per-call human overrides for type/fill,
// including opt-in typo self-correction.
func humanTypingArgsProps() map[string]any {
	props := humanArgsProps()
	props["typo_rate"] = typoRateProp()
	return props
}

// humanActArgsProps merges click timing overrides with fill typo controls.
func humanActArgsProps() map[string]any {
	props := humanClickArgsProps()
	props["typo_rate"] = typoRateProp()
	return props
}

func outputDeliveryProps() map[string]any {
	return map[string]any{
		"save_to":    stringProp("Write full output to this path (relative to --output-dir)"),
		"max_inline": map[string]any{"type": "number", "minimum": 1024, "maximum": 4194304, "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536"},
		"offset":     map[string]any{"type": "integer", "minimum": 0, "description": "Rune offset into the output (default 0)"},
		"max_chars":  map[string]any{"type": "integer", "minimum": 0, "description": "Max runes in this chunk (0 = no limit)"},
	}
}

func mergeProps(base, extra map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func extractFieldsSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "Map of output field names to extraction rules",
		"additionalProperties": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"selector":      stringProp("CSS selector relative to container"),
				"selectors":     stringsArrayProp("Ordered fallback CSS selectors"),
				"xpath":         stringProp("Relative XPath expression"),
				"attr":          stringProp("Attribute name to read instead of text"),
				"textMode":      enumProp("Text extraction mode", "inner_text", "text_content", "inner_html", "outer_html", "src_lazy"),
				"all":           boolProp("Return all matching values as an array"),
				"type":          enumProp("Coerce extracted value type", "string", "int", "number", "bool", "money", "date", "url", "html", "json"),
				"regex":         stringProp("Go regexp to extract value before type coercion"),
				"regexGroup":    numberProp("Capture group index (default 1 if present)"),
				"transforms":    stringsArrayProp("Ordered transforms: trim, collapse_ws, lower, upper, digits, split:<sep>, replace:<old>:<new>, regex_replace:<pattern>:<replacement>, strip_prefix:<s>, strip_suffix:<s>, basename, dirname, first, last"),
				"default":       map[string]any{"description": "Fallback value when element is missing or empty"},
				"nullOnMiss":    boolProp("Return null instead of empty string when missing"),
				"resolveUrl":    boolProp("Resolve relative URLs against document baseURI"),
				"itemSelector":  stringProp("CSS selector for nested repeating sub-items"),
				"fields":        map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "object"}, "description": "Nested field definitions"},
				"required":      boolProp("Mark field as required"),
				"pattern":       stringProp("Validation regexp"),
				"enum":          stringsArrayProp("Allowed enum values"),
				"min":           numberProp("Minimum numeric value"),
				"max":           numberProp("Maximum numeric value"),
				"trim":          boolProp("Trim whitespace (default true)"),
				"ref":           boolProp("Bind matched element in window.__kite_refs and return eN ref"),
				"source":        enumProp("Value origin: dom (default), json (embedded/network JSON), const, template, or expr (safe expression over sibling fields)", "dom", "json", "const", "template", "expr"),
				"jsonPath":      stringProp("Dot/bracket JSONPath into embedded/network JSON when source=json (supports a.b[0].c and items[*].name)"),
				"jsonSource":    stringProp("Filter embedded JSON source by kind/id/source substring when source=json (e.g. application_json, window_state, network_json)"),
				"value":         map[string]any{"description": "Literal value returned when source=const"},
				"template":      stringProp("Template with {field} placeholders over sibling fields when source=template"),
				"expr":          stringProp("Safe expression over sibling fields when source=expr (e.g. price * qty, name + \" (\" + sku + \")\", x > 10 ? \"high\" : \"low\")"),
				"map":           boolProp("Turn repeating elements (itemSelector or selector) into an object with dynamic keys"),
				"keySelector":   stringProp("CSS selector for the key element in map mode (default: element text)"),
				"keyAttr":       stringProp("Attribute to read for map keys instead of text"),
				"valueSelector": stringProp("CSS selector for the value element in map mode (default: element text minus the key)"),
				"valueAttr":     stringProp("Attribute to read for map values instead of text"),
				"range":         enumProp("Return this bound when a number/money value is a range: min or max", "min", "max"),
				"keyNormalize":  enumProp("Normalize dynamic map keys and dedupe_by values: case_ascii", "case_ascii"),
				"when": map[string]any{
					"type":                 "object",
					"description":          "Conditional emission: all set operators must hold against pass-1 sibling values or a container selector",
					"additionalProperties": false,
					"properties": map[string]any{
						"field":         stringProp("Sibling field name to test"),
						"present":       boolProp("Field must be present/non-empty (true) or missing/empty (false)"),
						"equals":        map[string]any{"description": "Field must equal this value"},
						"not_equals":    map[string]any{"description": "Field must not equal this value"},
						"notEquals":     map[string]any{"description": "Alias for not_equals"},
						"matches":       stringProp("Go regexp the field value must match"),
						"in":            map[string]any{"type": "array", "description": "Field value must equal/contain one of these values", "items": map[string]any{"description": "Allowed value"}},
						"gt":            numberProp("Field numeric value must be greater than this"),
						"lt":            numberProp("Field numeric value must be less than this"),
						"when_selector": stringProp("CSS selector that must match a visible element in the container"),
						"whenSelector":  stringProp("Alias for when_selector"),
						"else":          map[string]any{"description": "Value emitted when the condition is false (default: omit the key)"},
					},
				},
				"when_selector": stringProp("CSS selector that must match a visible element in the container (alias for when.when_selector)"),
				"whenSelector":  stringProp("Alias for when_selector"),
				"else":          map[string]any{"description": "Value emitted when the condition is false (default: omit the key)"},
			},
		},
	}
}

func genericOutputSchema(desc string) map[string]any {
	return map[string]any{
		"type":        "object",
		"description": desc,
	}
}

func snapshotOutputSchema() map[string]any {
	return objectSchema(map[string]any{
		"url":       stringProp("Current page URL"),
		"title":     stringProp("Current page title"),
		"ref_count": numberProp("Number of refs in snapshot"),
		"saved_to":  stringProp("File path if saved"),
		"bytes":     numberProp("Byte size if saved"),
		"tree":      stringProp("Rendered snapshot text"),
	})
}

func readOutputSchema() map[string]any {
	return objectSchema(map[string]any{
		"markdown":  stringProp("Extracted markdown chunk"),
		"saved_to":  stringProp("File path if saved"),
		"bytes":     numberProp("Byte size if saved"),
		"truncated": boolProp("True when auto-saved due to max_inline"),
		"preview":   stringProp("Preview chunk when auto-saved"),
	})
}
