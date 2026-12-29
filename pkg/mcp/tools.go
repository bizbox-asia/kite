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
		"description":          "Predicate over prior step output, url, or diagnose state",
		"additionalProperties": true,
		"properties": map[string]any{
			"source":   stringProp("steps.N.path, steps.last.path, url[.*], or diagnose[.*]"),
			"field":    stringProp("Alias of source"),
			"ref":      stringProp("Alias of source"),
			"path":     stringProp("Alias of source"),
			"op":       enumProp("Operator", "equals", "contains", "exists", "state_in", "not_equals"),
			"operator": stringProp("Alias of op"),
			"value":    map[string]any{"description": "Operand"},
			"equals":   map[string]any{"description": "Equals operand"},
			"contains": map[string]any{"description": "Contains operand"},
			"exists":   map[string]any{"description": "Exists boolean"},
			"state_in": map[string]any{"type": "array", "description": "Allowed states", "items": map[string]any{}},
		},
	}
}

func flowBranchStepItemSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"tool": stringProp("Tool name"),
			"args": map[string]any{"type": "object", "additionalProperties": true, "description": "Tool args"},
			"read_dwell": map[string]any{
				"type":                 "object",
				"description":          "Post-step pause",
				"additionalProperties": false,
				"properties": map[string]any{
					"min_ms": numberProp("Min ms (250)"),
					"max_ms": numberProp("Max ms (800)"),
					"drift":  boolProp("Micro-drift"),
				},
			},
			"retry": map[string]any{
				"type":                 "object",
				"description":          "Retry policy",
				"additionalProperties": false,
				"properties": map[string]any{
					"max":          map[string]any{"type": "number", "minimum": 1, "maximum": 5, "description": "Attempts (max 5)"},
					"max_attempts": map[string]any{"type": "number", "minimum": 1, "maximum": 5, "description": "Alias of max"},
					"backoff_ms":   map[string]any{"type": "number", "minimum": 0, "maximum": 10000, "description": "Backoff ms"},
					"on_codes":     stringsArrayProp("Retry error codes"),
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

func humanArgsProps() map[string]any {
	return map[string]any{
		"human":         boolProp("Human-like motion override"),
		"human_profile": enumProp("Speed: natural, slow, careful", "natural", "slow", "careful"),
		"move_ms":       map[string]any{"type": "number", "minimum": 0, "description": "Glide ms"},
	}
}

func humanClickArgsProps() map[string]any {
	props := humanArgsProps()
	props["pre_click_dwell_ms"] = map[string]any{"type": "number", "minimum": 0, "description": "Pre-click hover ms"}
	props["hold_ms"] = map[string]any{"type": "number", "minimum": 0, "description": "Press-hold ms"}
	return props
}

func humanDragArgsProps() map[string]any {
	props := humanArgsProps()
	props["grab_dwell_ms"] = map[string]any{"type": "number", "minimum": 0, "description": "Grab dwell ms"}
	props["release_dwell_ms"] = map[string]any{"type": "number", "minimum": 0, "description": "Release dwell ms"}
	return props
}

func humanScrollArgsProps() map[string]any {
	props := humanArgsProps()
	props["duration_ms"] = map[string]any{"type": "number", "minimum": 0, "description": "Wheel burst ms"}
	return props
}

func typoRateProp() map[string]any {
	return map[string]any{"type": "number", "minimum": 0, "maximum": 1, "description": "Typo probability (0-1)"}
}

func humanTypingArgsProps() map[string]any {
	props := humanArgsProps()
	props["typo_rate"] = typoRateProp()
	return props
}

func humanActArgsProps() map[string]any {
	props := humanClickArgsProps()
	props["typo_rate"] = typoRateProp()
	return props
}

func outputDeliveryProps() map[string]any {
	return map[string]any{
		"save_to":    stringProp("Save path under --output-dir"),
		"max_inline": map[string]any{"type": "number", "minimum": 1024, "maximum": 4194304, "description": "Auto-save threshold bytes (65536)"},
		"offset":     map[string]any{"type": "integer", "minimum": 0, "description": "Rune offset"},
		"max_chars":  map[string]any{"type": "integer", "minimum": 0, "description": "Max runes (0=all)"},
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

// extractFieldsRefSchema references extract.fields without duplicating the
// full 5 KB rule schema inside follow, scroll_collect, parallel_tabs, and watch_extract.
func extractFieldsRefSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"description":          "Field extraction rules (same schema as extract.fields)",
		"additionalProperties": map[string]any{"type": "object"},
	}
}

func extractFieldsSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "Output field name -> extraction rule",
		"additionalProperties": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"selector":      stringProp("CSS selector"),
				"selectors":     stringsArrayProp("Fallback CSS selectors"),
				"xpath":         stringProp("Relative XPath"),
				"attr":          stringProp("Attribute name"),
				"textMode":      enumProp("Text mode", "inner_text", "text_content", "inner_html", "outer_html", "src_lazy"),
				"all":           boolProp("Return array"),
				"type":          enumProp("Coerce type", "string", "int", "number", "bool", "money", "date", "url", "html", "json"),
				"regex":         stringProp("Go regexp"),
				"regexGroup":    numberProp("Capture group"),
				"transforms":    stringsArrayProp("trim, collapse_ws, lower, upper, digits, split:<sep>, replace:<old>:<new>, regex_replace:<pat>:<rep>, strip_prefix, strip_suffix, basename, dirname, first, last"),
				"default":       map[string]any{"description": "Fallback value"},
				"nullOnMiss":    boolProp("Null on miss"),
				"resolveUrl":    boolProp("Resolve relative URL"),
				"itemSelector":  stringProp("Nested item selector"),
				"fields":        map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "object"}, "description": "Nested fields"},
				"required":      boolProp("Required"),
				"pattern":       stringProp("Validation regexp"),
				"enum":          stringsArrayProp("Allowed values"),
				"min":           numberProp("Min value"),
				"max":           numberProp("Max value"),
				"trim":          boolProp("Trim (default true)"),
				"ref":           boolProp("Bind ref eN"),
				"source":        enumProp("Origin", "dom", "json", "const", "template", "expr"),
				"jsonPath":      stringProp("JSONPath for source=json"),
				"jsonSource":    stringProp("JSON source filter"),
				"value":         map[string]any{"description": "Literal for source=const"},
				"template":      stringProp("{field} template"),
				"expr":          stringProp("Safe expr (concat, split, fallback, regex_replace, math)"),
				"map":           boolProp("Dynamic key map mode"),
				"keySelector":   stringProp("Map key selector"),
				"keyAttr":       stringProp("Map key attr"),
				"valueSelector": stringProp("Map value selector"),
				"valueAttr":     stringProp("Map value attr"),
				"range":         enumProp("Range bound", "min", "max"),
				"keyNormalize":  enumProp("Key normalize", "case_ascii"),
				"when": map[string]any{
					"type":                 "object",
					"description":          "Conditional emit",
					"additionalProperties": false,
					"properties": map[string]any{
						"field":         stringProp("Sibling field"),
						"present":       boolProp("Non-empty check"),
						"equals":        map[string]any{"description": "Equals"},
						"not_equals":    map[string]any{"description": "Not equals"},
						"notEquals":     map[string]any{"description": "Alias of not_equals"},
						"matches":       stringProp("Regexp"),
						"in":            map[string]any{"type": "array", "description": "Allowed list", "items": map[string]any{}},
						"gt":            numberProp("Greater than"),
						"lt":            numberProp("Less than"),
						"when_selector": stringProp("Visible selector"),
						"whenSelector":  stringProp("Alias of when_selector"),
						"else":          map[string]any{"description": "Else value"},
					},
				},
				"when_selector": stringProp("Visible selector (alias)"),
				"whenSelector":  stringProp("Alias of when_selector"),
				"else":          map[string]any{"description": "Else value"},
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
