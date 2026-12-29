# Kite MCP Tools

Total: 87 tools.

### `navigate`

- Title: Navigate to URL
- Description: Navigate the current tab to an http(s) URL, optionally returning parsed page content or structured data in the same call.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "dismiss_consent": {
      "description": "Best-effort dismiss cookie/consent overlay after navigation (prefers reject/necessary-only)",
      "type": "boolean"
    },
    "extract": {
      "description": "ExtractOptions when return=extract",
      "type": "object"
    },
    "max_chars": {
      "description": "Max runes for inline return=read/snapshot text",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save on-load output when it exceeds this many bytes",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset for on-load read/snapshot text",
      "minimum": 0,
      "type": "integer"
    },
    "read_mode": {
      "description": "Read mode when return=read: full (default), main, or article",
      "enum": [
        "full",
        "main",
        "article"
      ],
      "type": "string"
    },
    "return": {
      "description": "Optional on-load content to return: none (default), metadata, read, snapshot, extract, or auto",
      "enum": [
        "none",
        "metadata",
        "read",
        "snapshot",
        "extract",
        "auto"
      ],
      "type": "string"
    },
    "save_to": {
      "description": "Write on-load read/snapshot/extract output to this path inside --output-dir",
      "type": "string"
    },
    "url": {
      "description": "URL to open",
      "type": "string"
    }
  },
  "required": [
    "url"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Navigation outcome and optional on_load data",
  "type": "object"
}
```

### `snapshot`

- Title: Snapshot page
- Description: Capture a compact accessibility snapshot of the page. Interactive nodes carry [ref=eN] handles used by click/fill.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "closed_details": {
      "description": "Content of closed \u003cdetails\u003e: expand (default), mark or omit",
      "enum": [
        "expand",
        "mark",
        "omit"
      ],
      "type": "string"
    },
    "compact": {
      "description": "Emit a denser line format without YAML list/bracket framing",
      "type": "boolean"
    },
    "depth": {
      "description": "Max tree depth (default 14)",
      "type": "number"
    },
    "diff": {
      "description": "Return a diff against the previous cached snapshot",
      "type": "boolean"
    },
    "frame": {
      "description": "Scope the snapshot to one frame from list_frames (main, f1, ...)",
      "type": "string"
    },
    "include_hidden": {
      "description": "Include display:none/visibility:hidden/content-visibility:hidden elements",
      "type": "boolean"
    },
    "max_chars": {
      "description": "Max runes in this snapshot chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save to snapshots/ when the snapshot exceeds this many bytes: range [1024, 4194304], default 65536",
      "type": "number"
    },
    "max_nodes": {
      "description": "Max refs/nodes to capture (default 400, max 2000)",
      "type": "number"
    },
    "mode": {
      "description": "Node set: full (default) or interactive only",
      "enum": [
        "full",
        "interactive"
      ],
      "type": "string"
    },
    "offset": {
      "description": "Rune offset into the snapshot text (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "ref": {
      "description": "Scope the snapshot to this ref from the previous snapshot",
      "type": "string"
    },
    "save_to": {
      "description": "Write the snapshot to this file (relative to --output-dir) instead of returning it",
      "type": "string"
    },
    "selector": {
      "description": "Scope the snapshot to the first match of this CSS selector",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "properties": {
    "bytes": {
      "description": "Byte size if saved",
      "type": "number"
    },
    "ref_count": {
      "description": "Number of refs in snapshot",
      "type": "number"
    },
    "saved_to": {
      "description": "File path if saved",
      "type": "string"
    },
    "title": {
      "description": "Current page title",
      "type": "string"
    },
    "tree": {
      "description": "Rendered snapshot text",
      "type": "string"
    },
    "url": {
      "description": "Current page URL",
      "type": "string"
    }
  },
  "type": "object"
}
```

### `list_frames`

- Title: List frames
- Description: List the main frame and every iframe in pre-order document order (refs main, f1, f2, ...). Pass a frame ref to snapshot to scope the snapshot and its refs to that frame.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "list_frames structured output",
  "type": "object"
}
```

### `evaluate`

- Title: Evaluate JavaScript
- Description: Evaluate a JavaScript expression in the page (or against a snapshot ref or frame ref). A function expression is invoked with optional args, e.g. "k => k + 1".
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "args": {
      "description": "Optional arguments passed to a function script",
      "type": "array"
    },
    "frame": {
      "description": "Optional frame ref from list_frames (main, f1, ...) to evaluate inside",
      "type": "string"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "ref": {
      "description": "Optional snapshot ref; passes the resolved DOM element as first argument",
      "type": "string"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "script": {
      "description": "JavaScript expression or function",
      "type": "string"
    }
  },
  "required": [
    "script"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "JavaScript evaluation result or saved file envelope",
  "type": "object"
}
```

### `evaluate_batch`

- Title: Evaluate JavaScript batch
- Description: Evaluate multiple JavaScript expressions in a single CDP roundtrip and return an array of results.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "scripts": {
      "description": "JavaScript expressions to evaluate in order",
      "items": {
        "type": "string"
      },
      "type": "array"
    }
  },
  "required": [
    "scripts"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Batch evaluation results or saved file envelope",
  "type": "object"
}
```

### `click`

- Title: Click element
- Description: Click an element by ref, CSS selector, or visible text.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "auto_recover": {
      "description": "Re-resolve a stale ref once after re-snapshot (default true)",
      "type": "boolean"
    },
    "button": {
      "description": "Mouse button",
      "enum": [
        "left",
        "right",
        "middle"
      ],
      "type": "string"
    },
    "click_count": {
      "description": "Number of clicks (2 = double click)",
      "type": "number"
    },
    "force": {
      "description": "Skip the occlusion hit-test",
      "type": "boolean"
    },
    "hold_ms": {
      "description": "Mouse press-to-release hold duration in ms (profile defaults: natural 70, slow 90, careful 120)",
      "minimum": 0,
      "type": "number"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "modifiers": {
      "description": "Modifier keys held: Alt, Control, Meta, Shift",
      "items": {
        "enum": [
          "Alt",
          "Control",
          "Meta",
          "Shift"
        ],
        "type": "string"
      },
      "type": "array"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "offset_x": {
      "description": "Horizontal offset in pixels from element center",
      "type": "number"
    },
    "offset_y": {
      "description": "Vertical offset in pixels from element center",
      "type": "number"
    },
    "pre_click_dwell_ms": {
      "description": "Pre-click hover pause before mousePressed in ms (profile defaults: natural 70, slow 110, careful 150)",
      "minimum": 0,
      "type": "number"
    },
    "ref": {
      "description": "Ref from snapshot, e.g. e12",
      "type": "string"
    },
    "selector": {
      "description": "CSS selector fallback when ref is omitted",
      "type": "string"
    },
    "text": {
      "description": "Visible text fallback when ref and selector are omitted",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Max time to wait for the element to be actionable (default 5000)",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "click structured output",
  "type": "object"
}
```

### `fill`

- Title: Fill input
- Description: Focus an input by ref, CSS selector, or visible text, select its content and insert text.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "auto_recover": {
      "description": "Re-resolve a stale ref once after re-snapshot (default true)",
      "type": "boolean"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "ref": {
      "description": "Ref from snapshot",
      "type": "string"
    },
    "selector": {
      "description": "CSS selector fallback when ref is omitted",
      "type": "string"
    },
    "text": {
      "description": "Visible text/label fallback when ref and selector are omitted",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Max time to wait for the element to be actionable (default 5000)",
      "type": "number"
    },
    "typo_rate": {
      "description": "Probability (0-1) per character of a simulated typo self-corrected with Backspace; default 0 (off)",
      "maximum": 1,
      "minimum": 0,
      "type": "number"
    },
    "value": {
      "description": "Text to insert",
      "type": "string"
    }
  },
  "required": [
    "value"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "fill structured output",
  "type": "object"
}
```

### `type`

- Title: Type text
- Description: Insert text (including Unicode/IME characters) at the caret without replacing existing content. Focuses ref if provided, otherwise types into the currently focused element.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "auto_recover": {
      "description": "Re-resolve a stale ref once after re-snapshot (default true)",
      "type": "boolean"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "ref": {
      "description": "Optional ref from snapshot to focus before typing",
      "type": "string"
    },
    "text": {
      "description": "Text to insert (Unicode/IME supported)",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Max time to wait for ref if provided (default 5000)",
      "type": "number"
    },
    "typo_rate": {
      "description": "Probability (0-1) per character of a simulated typo self-corrected with Backspace; default 0 (off)",
      "maximum": 1,
      "minimum": 0,
      "type": "number"
    }
  },
  "required": [
    "text"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "type structured output",
  "type": "object"
}
```

### `get_attribute`

- Title: Get attribute
- Description: Read an attribute (or the checked/value/disabled property) of a ref from the latest snapshot.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "name": {
      "description": "Attribute or property name",
      "type": "string"
    },
    "ref": {
      "description": "Ref from snapshot",
      "type": "string"
    }
  },
  "required": [
    "ref",
    "name"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "get_attribute structured output",
  "type": "object"
}
```

### `get_css_styles`

- Title: Get CSS styles
- Description: Read computed CSS properties of a ref. Omit properties to return all of them.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "properties": {
      "description": "Property names to return (e.g. display, color)",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "ref": {
      "description": "Ref from snapshot",
      "type": "string"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "required": [
    "ref"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "get_css_styles structured output",
  "type": "object"
}
```

### `expect`

- Title: Expect page state
- Description: Assert page state: selector exists (optionally with an exact count including 0), text is present, or a ref's value/state matches.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "auto_recover": {
      "description": "Re-resolve a stale ref once after re-snapshot (default true)",
      "type": "boolean"
    },
    "checked": {
      "description": "Assert ref/selector checked state",
      "type": "boolean"
    },
    "count": {
      "description": "Exact number of selector matches (supports 0)",
      "type": "number"
    },
    "enabled": {
      "description": "Assert ref/selector enabled state",
      "type": "boolean"
    },
    "frame": {
      "description": "Frame ref from list_frames (main, f1, ...)",
      "type": "string"
    },
    "ref": {
      "description": "Ref that must exist",
      "type": "string"
    },
    "selector": {
      "description": "CSS selector that must match",
      "type": "string"
    },
    "text": {
      "description": "Substring that must appear in body innerText",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Poll/retry timeout in ms (default 2000)",
      "type": "number"
    },
    "value": {
      "description": "Expected value of ref (requires ref)",
      "type": "string"
    },
    "visible": {
      "description": "Assert ref/selector visibility",
      "type": "boolean"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "expect structured output",
  "type": "object"
}
```

### `find`

- Title: Find in snapshot
- Description: Search the latest snapshot cache by name, role or value (case-insensitive substring).
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "pattern": {
      "description": "Substring to search for",
      "type": "string"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "required": [
    "pattern"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "find structured output",
  "type": "object"
}
```

### `read`

- Title: Read page as markdown
- Description: Extract the visible page (or a subtree) as compact markdown with rune-safe pagination and auto-save.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "closed_details": {
      "description": "Content of closed \u003cdetails\u003e: expand (default), mark or omit",
      "enum": [
        "expand",
        "mark",
        "omit"
      ],
      "type": "string"
    },
    "diff": {
      "description": "Return only lines changed since the previous read on this page",
      "type": "boolean"
    },
    "frame": {
      "description": "Frame ref from list_frames (main, f1, ...)",
      "type": "string"
    },
    "include_hidden": {
      "description": "Include display:none/visibility:hidden/content-visibility:hidden elements",
      "type": "boolean"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "type": "number"
    },
    "max_inline": {
      "description": "Auto-save full markdown to reads/ when it exceeds this many bytes (default 65536)",
      "type": "number"
    },
    "metadata": {
      "description": "Prepend YAML frontmatter with title and url",
      "type": "boolean"
    },
    "metadata_format": {
      "description": "YAML frontmatter richness: minimal (default) or rich",
      "enum": [
        "minimal",
        "rich"
      ],
      "type": "string"
    },
    "mode": {
      "description": "Extraction mode: full (default), main, or article",
      "enum": [
        "full",
        "main",
        "article"
      ],
      "type": "string"
    },
    "offset": {
      "description": "Rune offset into the markdown (default 0)",
      "type": "number"
    },
    "save_to": {
      "description": "Write the full markdown to this path (relative to --output-dir)",
      "type": "string"
    },
    "scroll_steps": {
      "description": "Scroll down N viewport heights before extracting so lazy content loads",
      "type": "number"
    },
    "selector": {
      "description": "CSS selector to scope the read",
      "type": "string"
    },
    "structured": {
      "description": "Also include metadata, jsonld, tables, links, and pagination in structuredContent",
      "type": "boolean"
    },
    "wait_ms": {
      "description": "Milliseconds to wait before extracting",
      "type": "number"
    },
    "with_refs": {
      "description": "Embed inline [ref=eN] markers on interactive elements",
      "type": "boolean"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "properties": {
    "bytes": {
      "description": "Byte size if saved",
      "type": "number"
    },
    "markdown": {
      "description": "Extracted markdown chunk",
      "type": "string"
    },
    "preview": {
      "description": "Preview chunk when auto-saved",
      "type": "string"
    },
    "saved_to": {
      "description": "File path if saved",
      "type": "string"
    },
    "truncated": {
      "description": "True when auto-saved due to max_inline",
      "type": "boolean"
    }
  },
  "type": "object"
}
```

### `extract`

- Title: Extract structured data
- Description: Extract structured HTML tables, metadata, key-value groups, repeating cards, links, forms, embedded JSON, or schema-mapped fields as JSON/JSONL/CSV without writing custom JavaScript.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "auto_fields": {
      "description": "Canonical fields to auto-map (e.g. title, price, sku, author)",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "csv_safe": {
      "description": "Neutralize spreadsheet formula prefixes in CSV output (default true)",
      "type": "boolean"
    },
    "dedupe_by": {
      "description": "Field names to deduplicate items by (or ['*'] for full item hash)",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "exclude_empty": {
      "description": "Omit empty/null fields from extracted items",
      "type": "boolean"
    },
    "fail_fast": {
      "description": "Stop and return the first URL error when true (default false)",
      "type": "boolean"
    },
    "fields": {
      "additionalProperties": {
        "properties": {
          "all": {
            "description": "Return all matching values as an array",
            "type": "boolean"
          },
          "attr": {
            "description": "Attribute name to read instead of text",
            "type": "string"
          },
          "default": {
            "description": "Fallback value when element is missing or empty"
          },
          "else": {
            "description": "Value emitted when the condition is false (default: omit the key)"
          },
          "enum": {
            "description": "Allowed enum values",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "expr": {
            "description": "Safe expression over sibling fields when source=expr (e.g. price * qty, name + \" (\" + sku + \")\", x \u003e 10 ? \"high\" : \"low\")",
            "type": "string"
          },
          "fields": {
            "additionalProperties": {
              "type": "object"
            },
            "description": "Nested field definitions",
            "type": "object"
          },
          "itemSelector": {
            "description": "CSS selector for nested repeating sub-items",
            "type": "string"
          },
          "jsonPath": {
            "description": "Dot/bracket JSONPath into embedded/network JSON when source=json (supports a.b[0].c and items[*].name)",
            "type": "string"
          },
          "jsonSource": {
            "description": "Filter embedded JSON source by kind/id/source substring when source=json (e.g. application_json, window_state, network_json)",
            "type": "string"
          },
          "keyAttr": {
            "description": "Attribute to read for map keys instead of text",
            "type": "string"
          },
          "keyNormalize": {
            "description": "Normalize dynamic map keys and dedupe_by values: case_ascii",
            "enum": [
              "case_ascii"
            ],
            "type": "string"
          },
          "keySelector": {
            "description": "CSS selector for the key element in map mode (default: element text)",
            "type": "string"
          },
          "map": {
            "description": "Turn repeating elements (itemSelector or selector) into an object with dynamic keys",
            "type": "boolean"
          },
          "max": {
            "description": "Maximum numeric value",
            "type": "number"
          },
          "min": {
            "description": "Minimum numeric value",
            "type": "number"
          },
          "nullOnMiss": {
            "description": "Return null instead of empty string when missing",
            "type": "boolean"
          },
          "pattern": {
            "description": "Validation regexp",
            "type": "string"
          },
          "range": {
            "description": "Return this bound when a number/money value is a range: min or max",
            "enum": [
              "min",
              "max"
            ],
            "type": "string"
          },
          "ref": {
            "description": "Bind matched element in window.__kite_refs and return eN ref",
            "type": "boolean"
          },
          "regex": {
            "description": "Go regexp to extract value before type coercion",
            "type": "string"
          },
          "regexGroup": {
            "description": "Capture group index (default 1 if present)",
            "type": "number"
          },
          "required": {
            "description": "Mark field as required",
            "type": "boolean"
          },
          "resolveUrl": {
            "description": "Resolve relative URLs against document baseURI",
            "type": "boolean"
          },
          "selector": {
            "description": "CSS selector relative to container",
            "type": "string"
          },
          "selectors": {
            "description": "Ordered fallback CSS selectors",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "source": {
            "description": "Value origin: dom (default), json (embedded/network JSON), const, template, or expr (safe expression over sibling fields)",
            "enum": [
              "dom",
              "json",
              "const",
              "template",
              "expr"
            ],
            "type": "string"
          },
          "template": {
            "description": "Template with {field} placeholders over sibling fields when source=template",
            "type": "string"
          },
          "textMode": {
            "description": "Text extraction mode",
            "enum": [
              "inner_text",
              "text_content",
              "inner_html",
              "outer_html",
              "src_lazy"
            ],
            "type": "string"
          },
          "transforms": {
            "description": "Ordered transforms: trim, collapse_ws, lower, upper, digits, split:\u003csep\u003e, replace:\u003cold\u003e:\u003cnew\u003e, regex_replace:\u003cpattern\u003e:\u003creplacement\u003e, strip_prefix:\u003cs\u003e, strip_suffix:\u003cs\u003e, basename, dirname, first, last",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "trim": {
            "description": "Trim whitespace (default true)",
            "type": "boolean"
          },
          "type": {
            "description": "Coerce extracted value type",
            "enum": [
              "string",
              "int",
              "number",
              "bool",
              "money",
              "date",
              "url",
              "html",
              "json"
            ],
            "type": "string"
          },
          "value": {
            "description": "Literal value returned when source=const"
          },
          "valueAttr": {
            "description": "Attribute to read for map values instead of text",
            "type": "string"
          },
          "valueSelector": {
            "description": "CSS selector for the value element in map mode (default: element text minus the key)",
            "type": "string"
          },
          "when": {
            "additionalProperties": false,
            "description": "Conditional emission: all set operators must hold against pass-1 sibling values or a container selector",
            "properties": {
              "else": {
                "description": "Value emitted when the condition is false (default: omit the key)"
              },
              "equals": {
                "description": "Field must equal this value"
              },
              "field": {
                "description": "Sibling field name to test",
                "type": "string"
              },
              "gt": {
                "description": "Field numeric value must be greater than this",
                "type": "number"
              },
              "in": {
                "description": "Field value must equal/contain one of these values",
                "items": {
                  "description": "Allowed value"
                },
                "type": "array"
              },
              "lt": {
                "description": "Field numeric value must be less than this",
                "type": "number"
              },
              "matches": {
                "description": "Go regexp the field value must match",
                "type": "string"
              },
              "notEquals": {
                "description": "Alias for not_equals"
              },
              "not_equals": {
                "description": "Field must not equal this value"
              },
              "present": {
                "description": "Field must be present/non-empty (true) or missing/empty (false)",
                "type": "boolean"
              },
              "whenSelector": {
                "description": "Alias for when_selector",
                "type": "string"
              },
              "when_selector": {
                "description": "CSS selector that must match a visible element in the container",
                "type": "string"
              }
            },
            "type": "object"
          },
          "whenSelector": {
            "description": "Alias for when_selector",
            "type": "string"
          },
          "when_selector": {
            "description": "CSS selector that must match a visible element in the container (alias for when.when_selector)",
            "type": "string"
          },
          "xpath": {
            "description": "Relative XPath expression",
            "type": "string"
          }
        },
        "type": "object"
      },
      "description": "Map of output field names to extraction rules",
      "type": "object"
    },
    "follow": {
      "description": "Enrich each extracted item by fetching a detail URL in bounded parallel tabs",
      "properties": {
        "concurrency": {
          "description": "Concurrent detail fetches (default 2, max 8)",
          "type": "number"
        },
        "fields": {
          "additionalProperties": {
            "properties": {
              "all": {
                "description": "Return all matching values as an array",
                "type": "boolean"
              },
              "attr": {
                "description": "Attribute name to read instead of text",
                "type": "string"
              },
              "default": {
                "description": "Fallback value when element is missing or empty"
              },
              "else": {
                "description": "Value emitted when the condition is false (default: omit the key)"
              },
              "enum": {
                "description": "Allowed enum values",
                "items": {
                  "type": "string"
                },
                "type": "array"
              },
              "expr": {
                "description": "Safe expression over sibling fields when source=expr (e.g. price * qty, name + \" (\" + sku + \")\", x \u003e 10 ? \"high\" : \"low\")",
                "type": "string"
              },
              "fields": {
                "additionalProperties": {
                  "type": "object"
                },
                "description": "Nested field definitions",
                "type": "object"
              },
              "itemSelector": {
                "description": "CSS selector for nested repeating sub-items",
                "type": "string"
              },
              "jsonPath": {
                "description": "Dot/bracket JSONPath into embedded/network JSON when source=json (supports a.b[0].c and items[*].name)",
                "type": "string"
              },
              "jsonSource": {
                "description": "Filter embedded JSON source by kind/id/source substring when source=json (e.g. application_json, window_state, network_json)",
                "type": "string"
              },
              "keyAttr": {
                "description": "Attribute to read for map keys instead of text",
                "type": "string"
              },
              "keyNormalize": {
                "description": "Normalize dynamic map keys and dedupe_by values: case_ascii",
                "enum": [
                  "case_ascii"
                ],
                "type": "string"
              },
              "keySelector": {
                "description": "CSS selector for the key element in map mode (default: element text)",
                "type": "string"
              },
              "map": {
                "description": "Turn repeating elements (itemSelector or selector) into an object with dynamic keys",
                "type": "boolean"
              },
              "max": {
                "description": "Maximum numeric value",
                "type": "number"
              },
              "min": {
                "description": "Minimum numeric value",
                "type": "number"
              },
              "nullOnMiss": {
                "description": "Return null instead of empty string when missing",
                "type": "boolean"
              },
              "pattern": {
                "description": "Validation regexp",
                "type": "string"
              },
              "range": {
                "description": "Return this bound when a number/money value is a range: min or max",
                "enum": [
                  "min",
                  "max"
                ],
                "type": "string"
              },
              "ref": {
                "description": "Bind matched element in window.__kite_refs and return eN ref",
                "type": "boolean"
              },
              "regex": {
                "description": "Go regexp to extract value before type coercion",
                "type": "string"
              },
              "regexGroup": {
                "description": "Capture group index (default 1 if present)",
                "type": "number"
              },
              "required": {
                "description": "Mark field as required",
                "type": "boolean"
              },
              "resolveUrl": {
                "description": "Resolve relative URLs against document baseURI",
                "type": "boolean"
              },
              "selector": {
                "description": "CSS selector relative to container",
                "type": "string"
              },
              "selectors": {
                "description": "Ordered fallback CSS selectors",
                "items": {
                  "type": "string"
                },
                "type": "array"
              },
              "source": {
                "description": "Value origin: dom (default), json (embedded/network JSON), const, template, or expr (safe expression over sibling fields)",
                "enum": [
                  "dom",
                  "json",
                  "const",
                  "template",
                  "expr"
                ],
                "type": "string"
              },
              "template": {
                "description": "Template with {field} placeholders over sibling fields when source=template",
                "type": "string"
              },
              "textMode": {
                "description": "Text extraction mode",
                "enum": [
                  "inner_text",
                  "text_content",
                  "inner_html",
                  "outer_html",
                  "src_lazy"
                ],
                "type": "string"
              },
              "transforms": {
                "description": "Ordered transforms: trim, collapse_ws, lower, upper, digits, split:\u003csep\u003e, replace:\u003cold\u003e:\u003cnew\u003e, regex_replace:\u003cpattern\u003e:\u003creplacement\u003e, strip_prefix:\u003cs\u003e, strip_suffix:\u003cs\u003e, basename, dirname, first, last",
                "items": {
                  "type": "string"
                },
                "type": "array"
              },
              "trim": {
                "description": "Trim whitespace (default true)",
                "type": "boolean"
              },
              "type": {
                "description": "Coerce extracted value type",
                "enum": [
                  "string",
                  "int",
                  "number",
                  "bool",
                  "money",
                  "date",
                  "url",
                  "html",
                  "json"
                ],
                "type": "string"
              },
              "value": {
                "description": "Literal value returned when source=const"
              },
              "valueAttr": {
                "description": "Attribute to read for map values instead of text",
                "type": "string"
              },
              "valueSelector": {
                "description": "CSS selector for the value element in map mode (default: element text minus the key)",
                "type": "string"
              },
              "when": {
                "additionalProperties": false,
                "description": "Conditional emission: all set operators must hold against pass-1 sibling values or a container selector",
                "properties": {
                  "else": {
                    "description": "Value emitted when the condition is false (default: omit the key)"
                  },
                  "equals": {
                    "description": "Field must equal this value"
                  },
                  "field": {
                    "description": "Sibling field name to test",
                    "type": "string"
                  },
                  "gt": {
                    "description": "Field numeric value must be greater than this",
                    "type": "number"
                  },
                  "in": {
                    "description": "Field value must equal/contain one of these values",
                    "items": {
                      "description": "Allowed value"
                    },
                    "type": "array"
                  },
                  "lt": {
                    "description": "Field numeric value must be less than this",
                    "type": "number"
                  },
                  "matches": {
                    "description": "Go regexp the field value must match",
                    "type": "string"
                  },
                  "notEquals": {
                    "description": "Alias for not_equals"
                  },
                  "not_equals": {
                    "description": "Field must not equal this value"
                  },
                  "present": {
                    "description": "Field must be present/non-empty (true) or missing/empty (false)",
                    "type": "boolean"
                  },
                  "whenSelector": {
                    "description": "Alias for when_selector",
                    "type": "string"
                  },
                  "when_selector": {
                    "description": "CSS selector that must match a visible element in the container",
                    "type": "string"
                  }
                },
                "type": "object"
              },
              "whenSelector": {
                "description": "Alias for when_selector",
                "type": "string"
              },
              "when_selector": {
                "description": "CSS selector that must match a visible element in the container (alias for when.when_selector)",
                "type": "string"
              },
              "xpath": {
                "description": "Relative XPath expression",
                "type": "string"
              }
            },
            "type": "object"
          },
          "description": "Map of output field names to extraction rules",
          "type": "object"
        },
        "on_error": {
          "description": "Failure handling per item: record (default) or skip",
          "enum": [
            "record",
            "skip"
          ],
          "type": "string"
        },
        "per_url_timeout_ms": {
          "description": "Per-URL fetch timeout in ms (default 15000)",
          "type": "number"
        },
        "url_field": {
          "description": "Field holding each item's detail URL",
          "type": "string"
        }
      },
      "required": [
        "url_field",
        "fields"
      ],
      "type": "object"
    },
    "format": {
      "description": "Output serialization format: json (default), compact, jsonl, or csv",
      "enum": [
        "json",
        "compact",
        "jsonl",
        "csv"
      ],
      "type": "string"
    },
    "frame": {
      "description": "Frame ref from list_frames (main, f1, ...)",
      "type": "string"
    },
    "include_diagnostics": {
      "description": "Include field-level match and warning diagnostics (default true)",
      "type": "boolean"
    },
    "include_hidden": {
      "description": "Include display:none/visibility:hidden/content-visibility:hidden elements",
      "type": "boolean"
    },
    "include_network_json": {
      "description": "Correlate captured XHR JSON bodies in mode=json",
      "type": "boolean"
    },
    "include_pagination": {
      "description": "Detect pagination links, page numbers, and load-more refs",
      "type": "boolean"
    },
    "item_offset": {
      "description": "Skip the first N extracted items",
      "type": "number"
    },
    "items_from": {
      "additionalProperties": false,
      "description": "Extract records from a JSON array (embedded state, captured network JSON, JSON-LD @graph) instead of DOM containers",
      "properties": {
        "filter": {
          "description": "Optional regex/substring filter applied to serialized array elements",
          "type": "string"
        },
        "jsonSource": {
          "description": "Optional substring filter over source kind/id/url",
          "type": "string"
        },
        "kind": {
          "description": "JSON source kind",
          "enum": [
            "jsonld",
            "embedded_json",
            "network_json"
          ],
          "type": "string"
        },
        "path": {
          "description": "Dot/bracket JSONPath to the array within the source (e.g. @graph or data.items)",
          "type": "string"
        }
      },
      "type": "object"
    },
    "json_path": {
      "description": "Dot/bracket JSONPath filter in mode=json",
      "type": "string"
    },
    "limit": {
      "description": "Max items to return (0 = unlimited)",
      "type": "number"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "max_items": {
      "description": "Maximum expected items",
      "type": "number"
    },
    "max_json_bytes": {
      "description": "Max bytes per embedded JSON source (default 1048576)",
      "type": "number"
    },
    "min_items": {
      "description": "Minimum expected items",
      "type": "number"
    },
    "mode": {
      "description": "Extraction mode: tables, schema, schema_org, metadata, kv, cards, links, forms, json, state, or auto",
      "enum": [
        "tables",
        "schema",
        "schema_org",
        "metadata",
        "kv",
        "cards",
        "links",
        "forms",
        "json",
        "state",
        "auto"
      ],
      "type": "string"
    },
    "network_url_contains": {
      "description": "Filter correlated network JSON by URL substring",
      "type": "string"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "output_schema": {
      "description": "JSON Schema to validate extracted items against",
      "type": "object"
    },
    "pagination": {
      "description": "Multi-page extraction options",
      "properties": {
        "checkpoint": {
          "additionalProperties": false,
          "description": "Resumable crawl checkpoint file {cursor,page,seen_hashes,written_path,lines}",
          "properties": {
            "path": {
              "description": "Checkpoint file path inside --output-dir",
              "type": "string"
            },
            "resume": {
              "description": "Resume from the checkpoint cursor when the file exists",
              "type": "boolean"
            }
          },
          "required": [
            "path"
          ],
          "type": "object"
        },
        "max_pages": {
          "description": "Max pages to crawl (1..20)",
          "type": "number"
        },
        "next_selector": {
          "description": "CSS selector for next page button/link",
          "type": "string"
        },
        "on_page_error": {
          "description": "Per-page failure handling: fail (default) or continue",
          "enum": [
            "fail",
            "continue"
          ],
          "type": "string"
        },
        "rel_next": {
          "description": "Follow rel=next links automatically",
          "type": "boolean"
        },
        "scroll_steps": {
          "description": "Scroll steps per page",
          "type": "number"
        },
        "stop_on_no_new_items": {
          "description": "Stop when a page adds no new items (default true)",
          "type": "boolean"
        },
        "stop_on_same_url": {
          "description": "Stop when URL repeats (default true)",
          "type": "boolean"
        },
        "stop_when_empty": {
          "description": "Stop when a page returns 0 items (default true)",
          "type": "boolean"
        },
        "wait_ms": {
          "description": "Wait ms per page",
          "type": "number"
        }
      },
      "type": "object"
    },
    "per_url_timeout_ms": {
      "description": "Per-URL timeout in ms for multi-URL extract (default 15000)",
      "type": "number"
    },
    "result": {
      "description": "Top-level result: items (default) or shape (dynamic mapped structure in result.shape)",
      "enum": [
        "items",
        "shape"
      ],
      "type": "string"
    },
    "same_origin_only": {
      "description": "Filter discovered links to same-origin URLs in links/auto mode",
      "type": "boolean"
    },
    "save_schema_as": {
      "description": "Save this extraction template under extract-schemas/\u003cname\u003e.json",
      "type": "string"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "schema_map": {
      "description": "Dynamic runtime field mapping rules when mode=schema_org (e.g. {\"title\": [\"schema:name\", \"og:title\"]})",
      "type": "object"
    },
    "schema_ref": {
      "description": "Load a previously saved extraction template by name",
      "type": "string"
    },
    "schema_type": {
      "description": "Target Schema.org type when mode=schema_org: Auto (default), Product, Article, Event, JobPosting, LocalBusiness, or BreadcrumbList",
      "enum": [
        "Auto",
        "Product",
        "Article",
        "Event",
        "JobPosting",
        "LocalBusiness",
        "BreadcrumbList"
      ],
      "type": "string"
    },
    "scroll_steps": {
      "description": "Scroll down N viewport heights before extracting",
      "type": "number"
    },
    "select_fields": {
      "description": "Project only these field names from extracted items",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "selector": {
      "description": "CSS selector for container elements (schema) or table elements (tables)",
      "type": "string"
    },
    "shadow_dom": {
      "description": "Open shadow DOM traversal: open (default) or none",
      "enum": [
        "open",
        "none"
      ],
      "type": "string"
    },
    "stream_to": {
      "description": "Append each accepted pagination item as a JSON line to this file inside --output-dir",
      "type": "string"
    },
    "strict_schema": {
      "description": "Return schema_mismatch error when output_schema validation fails",
      "type": "boolean"
    },
    "table_format": {
      "description": "Table row format: rows (default), records, or both",
      "enum": [
        "rows",
        "records",
        "both"
      ],
      "type": "string"
    },
    "text_clean": {
      "description": "Cell/text cleaning: default or raw",
      "enum": [
        "default",
        "raw"
      ],
      "type": "string"
    },
    "url_concurrency": {
      "description": "Concurrent URLs for multi-URL extract (default 1, capped at 8)",
      "type": "number"
    },
    "urls": {
      "description": "Extract over multiple known URLs with per-URL error isolation and _url provenance",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "validation_mode": {
      "description": "Field validation mode: partial (default) or strict",
      "enum": [
        "partial",
        "strict"
      ],
      "type": "string"
    },
    "wait_ms": {
      "description": "Milliseconds to wait before extracting",
      "type": "number"
    },
    "with_refs": {
      "description": "Bind matched elements for fields with ref=true into window.__kite_refs",
      "type": "boolean"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Extracted structured data or saved file envelope",
  "type": "object"
}
```

### `grep`

- Title: Grep page text
- Description: Find lines matching a pattern in the page text or the cached snapshot, optionally with line number and offset metadata.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "case_sensitive": {
      "description": "Make substring and regex matching case-sensitive",
      "type": "boolean"
    },
    "context": {
      "description": "Lines of surrounding context before and after each match (default 0)",
      "type": "number"
    },
    "frame": {
      "description": "Frame ref from list_frames (main, f1, ...)",
      "type": "string"
    },
    "limit": {
      "description": "Max matching lines (default 50)",
      "type": "number"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "metadata": {
      "description": "Return structured {line, offset, text} metadata for each match",
      "type": "boolean"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "over": {
      "description": "Where to search",
      "enum": [
        "content",
        "read",
        "snapshot"
      ],
      "type": "string"
    },
    "pattern": {
      "description": "Substring (or regex) to search for",
      "type": "string"
    },
    "regex": {
      "description": "Treat pattern as a regular expression",
      "type": "boolean"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "with_line_numbers": {
      "description": "Alias for metadata: return structured line and offset metadata",
      "type": "boolean"
    }
  },
  "required": [
    "pattern"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Grep matches or saved file envelope",
  "type": "object"
}
```

### `wait`

- Title: Wait for condition
- Description: Wait for a CSS selector, text in the page, or a duration (seconds).
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "fail_on_challenge": {
      "description": "Abort the wait immediately when a CAPTCHA/anti-bot challenge is detected",
      "type": "boolean"
    },
    "frame": {
      "description": "Frame ref for wait (main, f1, ...)",
      "type": "string"
    },
    "has_jsonld": {
      "description": "Wait until a valid application/ld+json script tag is present",
      "type": "boolean"
    },
    "idle_ms": {
      "description": "Quiet window in ms for network_idle (default 300)",
      "type": "number"
    },
    "js": {
      "description": "JavaScript expression that must become truthy",
      "type": "string"
    },
    "max_inflight": {
      "description": "Allow up to N active network requests during idle wait (default 0)",
      "type": "number"
    },
    "min_count": {
      "description": "Wait until at least N visible elements match selector (requires selector)",
      "type": "number"
    },
    "network_idle": {
      "description": "Wait until the network is idle",
      "type": "boolean"
    },
    "network_method": {
      "description": "Filter network_url wait by HTTP method",
      "type": "string"
    },
    "network_status": {
      "description": "Filter network_url wait by HTTP status code",
      "type": "number"
    },
    "network_url": {
      "description": "Wait for a captured network request whose URL contains this substring",
      "type": "string"
    },
    "selector": {
      "description": "CSS selector to wait for",
      "type": "string"
    },
    "state": {
      "description": "Selector state to wait for (requires selector)",
      "enum": [
        "visible",
        "hidden",
        "attached",
        "detached",
        "enabled",
        "editable",
        "checked",
        "unchecked",
        "stable"
      ],
      "type": "string"
    },
    "text": {
      "description": "Substring that must appear in document.body.innerText",
      "type": "string"
    },
    "text_hidden": {
      "description": "Wait until text is absent",
      "type": "boolean"
    },
    "time": {
      "description": "Sleep duration in seconds; cannot be combined with other wait conditions",
      "type": "number"
    },
    "timeout_ms": {
      "description": "Timeout for waits (default 30000)",
      "type": "number"
    },
    "url": {
      "description": "Wait until location.href contains this value (or glob with *)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "wait structured output",
  "type": "object"
}
```

### `human_pause`

- Title: Human reading pause
- Description: Pause for a jittered idle reading dwell (alias: read_dwell), optionally emitting small bounded pointer micro-drift mouseMoved events during the pause.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "drift": {
      "description": "Emit small bounded pointer micro-drift mouseMoved events during the pause",
      "type": "boolean"
    },
    "max_ms": {
      "description": "Maximum jittered pause in ms (default 800 when both bounds are omitted)",
      "type": "number"
    },
    "min_ms": {
      "description": "Minimum jittered pause in ms (default 250 when both bounds are omitted)",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Human pause duration and drift event count",
  "type": "object"
}
```

### `tabs`

- Title: Manage tabs
- Description: Manage tabs: list, open a new one, switch, or close.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "action": {
      "description": "Tab action",
      "enum": [
        "list",
        "new",
        "switch",
        "close"
      ],
      "type": "string"
    },
    "id": {
      "description": "Page id from action=list",
      "type": "string"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "new_window": {
      "description": "Open action=new in a new OS window",
      "type": "boolean"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "url": {
      "description": "URL for action=new (http/https only)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "tabs structured output",
  "type": "object"
}
```

### `get_cookies`

- Title: Get cookies
- Description: List cookies visible to the current page, optionally filtered by domain, url, or name.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "domain": {
      "description": "Filter cookies matching this domain",
      "type": "string"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "name": {
      "description": "Filter cookies with this exact name",
      "type": "string"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "url": {
      "description": "Filter cookies matching this URL",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "get_cookies structured output",
  "type": "object"
}
```

### `set_cookies`

- Title: Set cookies
- Description: Set cookies. Accepts an array of {name,value,domain,path,url,secure,httpOnly,...} or a JSON-encoded string of it.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "cookies": {
      "description": "Array of cookie objects",
      "items": {
        "type": "object"
      },
      "type": "array"
    }
  },
  "required": [
    "cookies"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "set_cookies structured output",
  "type": "object"
}
```

### `local_storage`

- Title: Local storage
- Description: Get or set localStorage. Omit key to dump all. Pass key+value to set.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "key": {
      "description": "localStorage key",
      "type": "string"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "value": {
      "description": "Value to set (omit to get)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "local_storage structured output",
  "type": "object"
}
```

### `session_storage`

- Title: Session storage
- Description: Get or set sessionStorage. Omit key to dump all. Pass key+value to set.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "key": {
      "description": "sessionStorage key",
      "type": "string"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "value": {
      "description": "Value to set (omit to get)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "session_storage structured output",
  "type": "object"
}
```

### `save_state`

- Title: Save storage state
- Description: Save cookies and web storage (per origin) to a JSON file.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "origins": {
      "description": "Origins to persist (default: current origin)",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "path": {
      "description": "File path",
      "type": "string"
    }
  },
  "required": [
    "path"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "save_state structured output",
  "type": "object"
}
```

### `load_state`

- Title: Load storage state
- Description: Restore cookies and localStorage from a file written by save_state.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "path": {
      "description": "File path",
      "type": "string"
    }
  },
  "required": [
    "path"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "load_state structured output",
  "type": "object"
}
```

### `route`

- Title: Mock network route
- Description: Mock network responses matching a URL glob pattern (e.g. */api/*). Supports abort, pass-through and delay.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "action": {
      "description": "Route action",
      "enum": [
        "fulfill",
        "abort",
        "continue"
      ],
      "type": "string"
    },
    "body": {
      "description": "Response body",
      "type": "string"
    },
    "body_base64": {
      "description": "Base64-encoded binary response body (string), or true to treat body as base64"
    },
    "content_type": {
      "description": "Content-Type header",
      "type": "string"
    },
    "continue_headers": {
      "additionalProperties": {
        "type": "string"
      },
      "description": "Request headers to override when action=continue",
      "type": "object"
    },
    "continue_post_data": {
      "description": "Request body to override when action=continue",
      "type": "string"
    },
    "delay_ms": {
      "description": "Delay before applying the action",
      "type": "number"
    },
    "headers": {
      "additionalProperties": {
        "type": "string"
      },
      "description": "Extra response headers",
      "type": "object"
    },
    "method": {
      "description": "Optional HTTP method filter (e.g. POST)",
      "type": "string"
    },
    "pattern": {
      "description": "URL glob pattern",
      "type": "string"
    },
    "resource_type": {
      "description": "Optional CDP ResourceType filter (e.g. Image, Script, Stylesheet, Font)",
      "type": "string"
    },
    "status": {
      "description": "HTTP status (default 200)",
      "type": "number"
    }
  },
  "required": [
    "pattern"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "route structured output",
  "type": "object"
}
```

### `unroute`

- Title: Remove network route
- Description: Remove a mocked route by id or pattern. Omit id and pattern to remove all.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "id": {
      "description": "Route id returned by route or list_routes",
      "type": "string"
    },
    "pattern": {
      "description": "Pattern previously passed to route",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "unroute structured output",
  "type": "object"
}
```

### `list_routes`

- Title: List routes
- Description: List the registered routes in match order.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "list_routes structured output",
  "type": "object"
}
```

### `screenshot`

- Title: Capture screenshot
- Description: Capture a screenshot (viewport, full page or one element) and save it under tmp/screenshots.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "format": {
      "description": "Image format",
      "enum": [
        "png",
        "jpeg",
        "webp"
      ],
      "type": "string"
    },
    "full_page": {
      "description": "Capture the full scrollable page",
      "type": "boolean"
    },
    "inline": {
      "description": "Also return the image inline as an MCP image content block",
      "type": "boolean"
    },
    "name": {
      "description": "File name without extension (default screenshot-\u003cunixnano\u003e)",
      "type": "string"
    },
    "quality": {
      "description": "JPEG/WebP quality 0-100",
      "type": "number"
    },
    "ref": {
      "description": "Capture only this element ref",
      "type": "string"
    },
    "save_to": {
      "description": "Write the screenshot to this path inside --output-dir instead of screenshots/\u003cname\u003e.\u003cformat\u003e",
      "type": "string"
    },
    "selector": {
      "description": "Capture only the element matching this CSS selector",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "screenshot structured output",
  "type": "object"
}
```

### `pdf`

- Title: Print page to PDF
- Description: Print the current page to a PDF file inside the output directory.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "file_name": {
      "description": "File name ending in .pdf (default page-\u003cunixnano\u003e.pdf)",
      "type": "string"
    },
    "file_path": {
      "description": "Output directory relative to --output-dir (default pdfs)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "pdf structured output",
  "type": "object"
}
```

### `trace_start`

- Title: Start trace
- Description: Start a browser-wide performance trace.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "categories": {
      "description": "Trace categories (default: Chrome's default set)",
      "items": {
        "type": "string"
      },
      "type": "array"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "trace_start structured output",
  "type": "object"
}
```

### `trace_stop`

- Title: Stop trace
- Description: Stop the trace and save the collected events as JSON.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "path": {
      "description": "Output file (default tmp/traces/trace-\u003cunix\u003e.json)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "trace_stop structured output",
  "type": "object"
}
```

### `trace_analyze`

- Title: Analyze trace
- Description: Summarize a saved trace: event counts by category, long tasks (> 50 ms) and scripting/rendering time.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "path": {
      "description": "Trace JSON file written by trace_stop",
      "type": "string"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "required": [
    "path"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "trace_analyze structured output",
  "type": "object"
}
```

### `trace_export`

- Title: Export trace
- Description: Package a saved trace into a DevTools-loadable JSON document with metadata.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "note": {
      "description": "Free-form note",
      "type": "string"
    },
    "out": {
      "description": "Output file (default \u003cpath\u003e.exported.json)",
      "type": "string"
    },
    "path": {
      "description": "Input trace JSON written by trace_stop",
      "type": "string"
    },
    "title": {
      "description": "Page title metadata",
      "type": "string"
    },
    "url": {
      "description": "Page URL metadata",
      "type": "string"
    }
  },
  "required": [
    "path"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "trace_export structured output",
  "type": "object"
}
```

### `screencast_start`

- Title: Start screencast
- Description: Start recording page frames (screencast).
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "every_nth_frame": {
      "description": "Record every nth frame",
      "type": "number"
    },
    "format": {
      "description": "Frame format",
      "enum": [
        "png",
        "jpeg"
      ],
      "type": "string"
    },
    "max_height": {
      "description": "Max frame height",
      "type": "number"
    },
    "max_width": {
      "description": "Max frame width",
      "type": "number"
    },
    "quality": {
      "description": "JPEG quality 0-100",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "screencast_start structured output",
  "type": "object"
}
```

### `screencast_stop`

- Title: Stop screencast
- Description: Stop recording, write the frames to a directory and optionally encode them into an MP4.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "dir": {
      "description": "Output directory (default tmp/screencast)",
      "type": "string"
    },
    "fps": {
      "description": "Video frame rate (default 10)",
      "type": "number"
    },
    "video": {
      "description": "Encode the frames into video.mp4 with ffmpeg",
      "type": "boolean"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "screencast_stop structured output",
  "type": "object"
}
```

### `heap_snapshot`

- Title: Capture heap snapshot
- Description: Capture a V8 heap snapshot of the page and save it as JSON.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "path": {
      "description": "Output file (default tmp/heap/heap-\u003cunix\u003e.json)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "heap_snapshot structured output",
  "type": "object"
}
```

### `lighthouse_audit`

- Title: Run Lighthouse audit
- Description: Run Lighthouse on a URL (default: the current page) and save the JSON report.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "categories": {
      "description": "Lighthouse categories: performance, accessibility, best-practices, seo",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "path": {
      "description": "Output JSON file (default tmp/lighthouse/lh-\u003cunix\u003e.json)",
      "type": "string"
    },
    "url": {
      "description": "URL to audit (default: current page URL)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "lighthouse_audit structured output",
  "type": "object"
}
```

### `list_network_requests`

- Title: List network requests
- Description: List captured network requests (or WebSocket frames when type=websocket) with optional filters, capture metadata, and clear.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "clear": {
      "description": "Clear captured network/console logs after reading",
      "type": "boolean"
    },
    "limit": {
      "description": "Max entries to return",
      "type": "number"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "method": {
      "description": "Filter by HTTP method (HTTP only)",
      "type": "string"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "resource_type": {
      "description": "Filter by CDP resourceType (HTTP only)",
      "type": "string"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "since_seq": {
      "description": "Only return entries with seq \u003e since_seq",
      "type": "number"
    },
    "status": {
      "description": "Filter by HTTP status code (HTTP only)",
      "type": "number"
    },
    "type": {
      "description": "Traffic type: http (default), websocket, or all",
      "enum": [
        "http",
        "websocket",
        "all"
      ],
      "type": "string"
    },
    "url_contains": {
      "description": "Filter by URL substring (HTTP and WebSocket)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "list_network_requests structured output",
  "type": "object"
}
```

### `get_network_request`

- Title: Get network request
- Description: Show one captured network request by id, with headers, optional response body, and optional body_path export.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "body": {
      "description": "Include the response body (fetched on demand)",
      "type": "boolean"
    },
    "body_path": {
      "description": "Write response body to this path inside --output-dir",
      "type": "string"
    },
    "id": {
      "description": "Request id from list_network_requests",
      "type": "string"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "required": [
    "id"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "get_network_request structured output",
  "type": "object"
}
```

### `list_console_messages`

- Title: List console messages and errors
- Description: Return captured console messages and page errors (exceptions, network/CSP log entries).
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "clear": {
      "description": "Clear captured console/error logs after reading",
      "type": "boolean"
    },
    "levels": {
      "description": "Optional levels to filter by, e.g. [\"error\"]",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "limit": {
      "description": "Max messages to return",
      "type": "number"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "since_seq": {
      "description": "Only return messages/errors with seq \u003e since_seq",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "list_console_messages structured output",
  "type": "object"
}
```

### `go_back`

- Title: Go back
- Description: Go back in browser history.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {},
  "type": "object"
}
```

Output schema:

```json
{
  "description": "go_back structured output",
  "type": "object"
}
```

### `go_forward`

- Title: Go forward
- Description: Go forward in browser history.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {},
  "type": "object"
}
```

Output schema:

```json
{
  "description": "go_forward structured output",
  "type": "object"
}
```

### `reload`

- Title: Reload page
- Description: Reload the current page.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {},
  "type": "object"
}
```

Output schema:

```json
{
  "description": "reload structured output",
  "type": "object"
}
```

### `press_key`

- Title: Press key
- Description: Press a keyboard key (Enter, Tab, ArrowLeft), a chord like Control+Shift+R, or type one character.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "key": {
      "description": "Key name, chord, or single character",
      "type": "string"
    },
    "modifiers": {
      "description": "Extra modifiers held during the key press",
      "items": {
        "enum": [
          "Alt",
          "Control",
          "Meta",
          "Shift"
        ],
        "type": "string"
      },
      "type": "array"
    }
  },
  "required": [
    "key"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "press_key structured output",
  "type": "object"
}
```

### `key_down`

- Title: Key down
- Description: Dispatch a keyDown event (named key or one character).
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "key": {
      "description": "Key name or single character",
      "type": "string"
    },
    "modifiers": {
      "description": "Extra modifiers held during the keyDown event",
      "items": {
        "enum": [
          "Alt",
          "Control",
          "Meta",
          "Shift"
        ],
        "type": "string"
      },
      "type": "array"
    }
  },
  "required": [
    "key"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "key_down structured output",
  "type": "object"
}
```

### `key_up`

- Title: Key up
- Description: Dispatch a keyUp event (named key or one character).
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "key": {
      "description": "Key name or single character",
      "type": "string"
    },
    "modifiers": {
      "description": "Extra modifiers held during the keyUp event",
      "items": {
        "enum": [
          "Alt",
          "Control",
          "Meta",
          "Shift"
        ],
        "type": "string"
      },
      "type": "array"
    }
  },
  "required": [
    "key"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "key_up structured output",
  "type": "object"
}
```

### `mouse`

- Title: Mouse event
- Description: Dispatch a raw mouse event at viewport coordinates.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "action": {
      "description": "Mouse action",
      "enum": [
        "move",
        "click",
        "down",
        "up"
      ],
      "type": "string"
    },
    "button": {
      "description": "Mouse button",
      "enum": [
        "left",
        "right",
        "middle"
      ],
      "type": "string"
    },
    "click_count": {
      "description": "Click count",
      "type": "number"
    },
    "hold_ms": {
      "description": "Mouse press-to-release hold duration in ms (profile defaults: natural 70, slow 90, careful 120)",
      "minimum": 0,
      "type": "number"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "modifiers": {
      "description": "Modifier keys held: Alt, Control, Meta, Shift",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "pre_click_dwell_ms": {
      "description": "Pre-click hover pause before mousePressed in ms (profile defaults: natural 70, slow 110, careful 150)",
      "minimum": 0,
      "type": "number"
    },
    "x": {
      "description": "Viewport x",
      "type": "number"
    },
    "y": {
      "description": "Viewport y",
      "type": "number"
    }
  },
  "required": [
    "x",
    "y"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "mouse structured output",
  "type": "object"
}
```

### `drop`

- Title: Drop files or text
- Description: Dispatch an HTML5 file/MIME drop on a ref. Files must be inside an upload root.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "files": {
      "description": "File paths inside an upload root (default \u003ccwd\u003e/uploads)",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "mime_type": {
      "description": "MIME type for text (default text/plain)",
      "type": "string"
    },
    "ref": {
      "description": "Ref of the drop target",
      "type": "string"
    },
    "text": {
      "description": "Text payload to drop",
      "type": "string"
    }
  },
  "required": [
    "ref"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "drop structured output",
  "type": "object"
}
```

### `select_option`

- Title: Select option
- Description: Select options of a native <select> by value or visible text.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "auto_recover": {
      "description": "Re-resolve a stale ref once after re-snapshot (default true)",
      "type": "boolean"
    },
    "case_insensitive": {
      "description": "Match option values/texts case-insensitively",
      "type": "boolean"
    },
    "ref": {
      "description": "Ref of the select element",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Max time to wait for the ref to be actionable (default 5000)",
      "type": "number"
    },
    "values": {
      "description": "Option values or texts to select",
      "items": {
        "type": "string"
      },
      "type": "array"
    }
  },
  "required": [
    "ref",
    "values"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "select_option structured output",
  "type": "object"
}
```

### `hover`

- Title: Hover element
- Description: Move the mouse over an element by ref.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "auto_recover": {
      "description": "Re-resolve a stale ref once after re-snapshot (default true)",
      "type": "boolean"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "ref": {
      "description": "Ref from snapshot",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Max time to wait for the ref to be actionable (default 5000)",
      "type": "number"
    }
  },
  "required": [
    "ref"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "hover structured output",
  "type": "object"
}
```

### `scroll`

- Title: Scroll page or element
- Description: Scroll a ref into view, scroll a container ref by x/y, dispatch a mouse wheel event, or scroll the page by x/y pixels.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "duration_ms": {
      "description": "Total human inertial wheel burst duration in ms (profile defaults: natural 420, slow 720, careful 1100)",
      "minimum": 0,
      "type": "number"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "ref": {
      "description": "Ref to scroll into view (or container ref when x/y are also given)",
      "type": "string"
    },
    "wheel": {
      "description": "Dispatch a native mouseWheel event instead of scrollBy",
      "type": "boolean"
    },
    "x": {
      "description": "Horizontal pixels",
      "type": "number"
    },
    "y": {
      "description": "Vertical pixels",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "scroll structured output",
  "type": "object"
}
```

### `drag`

- Title: Drag element
- Description: Drag from one element to another by ref.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "end_ref": {
      "description": "Ref to drop on",
      "type": "string"
    },
    "grab_dwell_ms": {
      "description": "Pause after mousePressed before the drag path starts in ms (profile defaults: natural 70, slow 110, careful 150)",
      "minimum": 0,
      "type": "number"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "release_dwell_ms": {
      "description": "Pause after the drag path before mouseReleased in ms (profile defaults: natural 70, slow 100, careful 140)",
      "minimum": 0,
      "type": "number"
    },
    "start_ref": {
      "description": "Ref to drag from",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Max time to wait for refs to be actionable (default 5000)",
      "type": "number"
    }
  },
  "required": [
    "start_ref",
    "end_ref"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "drag structured output",
  "type": "object"
}
```

### `handle_dialog`

- Title: Handle dialog
- Description: Set how JavaScript dialogs (alert/confirm/prompt/beforeunload) are answered, or list captured dialog events. Default is deny (accept=false).
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "accept": {
      "description": "true to accept, false to dismiss (default false)",
      "type": "boolean"
    },
    "dialog_type": {
      "description": "Optional dialog type filter",
      "enum": [
        "alert",
        "confirm",
        "prompt",
        "beforeunload"
      ],
      "type": "string"
    },
    "list": {
      "description": "Return logged dialog events instead of changing policy",
      "type": "boolean"
    },
    "one_shot": {
      "description": "Revert to deny-by-default after handling one matching dialog",
      "type": "boolean"
    },
    "prompt_text": {
      "description": "Text for a prompt dialog",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "handle_dialog structured output",
  "type": "object"
}
```

### `upload_file`

- Title: Upload files
- Description: Set files on an <input type=file> (by ref or CSS selector, including hidden inputs) or via a button/element that opens a file chooser (trigger_ref). Files must be inside an upload root.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "paths": {
      "description": "File paths inside an upload root (default \u003ccwd\u003e/uploads)",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "ref": {
      "description": "Ref of the file input",
      "type": "string"
    },
    "selector": {
      "description": "CSS selector of an \u003cinput type=file\u003e (works even when display:none)",
      "type": "string"
    },
    "trigger_ref": {
      "description": "Ref of a button/element to click that opens the native file chooser",
      "type": "string"
    }
  },
  "required": [
    "paths"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "upload_file structured output",
  "type": "object"
}
```

### `get_html`

- Title: Get HTML
- Description: Get the outer HTML of a ref, or of the whole document when ref is omitted.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "ref": {
      "description": "Ref from snapshot",
      "type": "string"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "get_html structured output",
  "type": "object"
}
```

### `clear_cookies`

- Title: Clear cookies
- Description: Clear all browser cookies, or only those matching optional domain, url, or name filters.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "domain": {
      "description": "Only clear cookies matching this domain",
      "type": "string"
    },
    "name": {
      "description": "Only clear cookies with this exact name",
      "type": "string"
    },
    "url": {
      "description": "Only clear cookies matching this URL",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "clear_cookies structured output",
  "type": "object"
}
```

### `fill_form`

- Title: Fill form
- Description: Fill form controls by label, placeholder, aria-label, or name using a key-value object (or by ref/name/label/placeholder/aria-label/selector field list), supporting text inputs, checkboxes, radios, selects and ARIA comboboxes; returns filled/unmatched/validation_errors.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "fields": {
      "additionalProperties": true,
      "description": "Array of {ref|name|label|placeholder|aria_label|selector|key, value} OR a key-value object mapping control labels/placeholders/aria-labels/names to values",
      "items": {
        "properties": {
          "aria_label": {
            "description": "ARIA label text",
            "type": "string"
          },
          "key": {
            "description": "Control lookup key matched by label, placeholder, aria-label, or name",
            "type": "string"
          },
          "label": {
            "description": "Associated \u003clabel\u003e text",
            "type": "string"
          },
          "name": {
            "description": "Form field name attribute",
            "type": "string"
          },
          "placeholder": {
            "description": "Placeholder text",
            "type": "string"
          },
          "ref": {
            "description": "Ref from snapshot",
            "type": "string"
          },
          "selector": {
            "description": "CSS selector",
            "type": "string"
          },
          "value": {
            "description": "Value to fill/select/toggle",
            "type": "string"
          }
        },
        "required": [
          "value"
        ],
        "type": "object"
      },
      "type": [
        "array",
        "object"
      ]
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "submit": {
      "description": "Submit the enclosing form after filling when validation passes",
      "type": "boolean"
    },
    "typo_rate": {
      "description": "Probability (0-1) per character of a simulated typo self-corrected with Backspace; default 0 (off)",
      "maximum": 1,
      "minimum": 0,
      "type": "number"
    },
    "values": {
      "additionalProperties": true,
      "description": "Key-value object mapping control labels, placeholders, aria-labels, or names to values",
      "type": "object"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "fill_form structured output",
  "type": "object"
}
```

### `resize`

- Title: Resize viewport
- Description: Resize the page viewport (CSS px). A non-positive width or height clears the override.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "height": {
      "description": "Viewport height",
      "type": "number"
    },
    "width": {
      "description": "Viewport width",
      "type": "number"
    }
  },
  "required": [
    "width",
    "height"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "resize structured output",
  "type": "object"
}
```

### `emulate`

- Title: Emulate device or network
- Description: Emulate device preset, viewport/DPR/touch, media/color scheme, user agent, network conditions or geolocation. Only the groups present in the arguments are applied.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "accuracy": {
      "description": "Geolocation accuracy in meters (default 1)",
      "type": "number"
    },
    "color_scheme": {
      "description": "prefers-color-scheme",
      "enum": [
        "light",
        "dark"
      ],
      "type": "string"
    },
    "device": {
      "description": "Device preset",
      "enum": [
        "iphone-15",
        "pixel-8",
        "ipad",
        "desktop-1080p",
        "macbook-air"
      ],
      "type": "string"
    },
    "device_scale_factor": {
      "description": "Device pixel ratio (default 1)",
      "type": "number"
    },
    "download_kbps": {
      "description": "Download speed in kilobit/s",
      "type": "number"
    },
    "has_touch": {
      "description": "Enable touch event emulation",
      "type": "boolean"
    },
    "height": {
      "description": "Viewport height in CSS pixels",
      "type": "number"
    },
    "latency_ms": {
      "description": "Network latency in ms",
      "type": "number"
    },
    "latitude": {
      "description": "Geolocation latitude",
      "type": "number"
    },
    "longitude": {
      "description": "Geolocation longitude",
      "type": "number"
    },
    "media": {
      "description": "CSS media type",
      "enum": [
        "screen",
        "print"
      ],
      "type": "string"
    },
    "mobile": {
      "description": "Emulate mobile viewport and touch",
      "type": "boolean"
    },
    "offline": {
      "description": "Cut the network entirely",
      "type": "boolean"
    },
    "upload_kbps": {
      "description": "Upload speed in kilobit/s",
      "type": "number"
    },
    "user_agent": {
      "description": "User agent override",
      "type": "string"
    },
    "width": {
      "description": "Viewport width in CSS pixels",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "emulate structured output",
  "type": "object"
}
```

### `permissions`

- Title: Manage browser permissions
- Description: Grant, deny, or reset browser permissions for an origin.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "action": {
      "description": "Permission action",
      "enum": [
        "grant",
        "deny",
        "reset"
      ],
      "type": "string"
    },
    "origin": {
      "description": "Origin URL (optional; defaults to all/current)",
      "type": "string"
    },
    "permissions": {
      "description": "Permission names (e.g. geolocation, notifications, clipboardReadWrite)",
      "items": {
        "type": "string"
      },
      "type": "array"
    }
  },
  "required": [
    "action"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "permissions structured output",
  "type": "object"
}
```

### `clipboard`

- Title: Read or write clipboard
- Description: Read or write the browser clipboard (reads and writes capped at 64 KiB).
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "action": {
      "description": "Clipboard action",
      "enum": [
        "read",
        "write"
      ],
      "type": "string"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "text": {
      "description": "Text to write when action=write",
      "type": "string"
    }
  },
  "required": [
    "action"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "clipboard structured output",
  "type": "object"
}
```

### `observe`

- Title: Observe unified telemetry
- Description: Return a unified telemetry bundle (console, page errors, network, WebSockets, dialogs) since a sequence cursor.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "clear": {
      "description": "Clear captured logs after reading",
      "type": "boolean"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "since_seq": {
      "description": "Only include events with seq \u003e since_seq",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Unified telemetry bundle or saved file envelope",
  "type": "object"
}
```

### `close_browser`

- Title: Close browser
- Description: Close the browser this server launched. In attach mode only detaches and leaves the browser running.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {},
  "type": "object"
}
```

Output schema:

```json
{
  "description": "close_browser structured output",
  "type": "object"
}
```

### `kite_capabilities`

- Title: Kite capabilities
- Description: Report this Kite instance's version, active toolset and tools, effective flags, limits, output paths, policy status, and contract version. Read-only.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {},
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Kite instance capabilities and effective configuration",
  "type": "object"
}
```

### `act`

- Title: Act on page and verify
- Description: Perform one action, wait for settle, optionally verify an expectation, capture a snapshot/diff and new console/network errors in one call.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "action": {
      "description": "Action to perform",
      "enum": [
        "click",
        "fill",
        "press",
        "select",
        "check",
        "uncheck",
        "toggle",
        "choose"
      ],
      "type": "string"
    },
    "auto_recover": {
      "description": "Re-resolve a stale ref once after re-snapshot (default true)",
      "type": "boolean"
    },
    "dismiss_consent": {
      "description": "Best-effort dismiss blocking cookie/consent overlay before acting (prefers reject/necessary-only)",
      "type": "boolean"
    },
    "exact": {
      "description": "For action=choose: require an exact normalized option match (default false)",
      "type": "boolean"
    },
    "expect": {
      "description": "Expectation to poll after the action",
      "properties": {
        "checked": {
          "description": "Expected checked state",
          "type": "boolean"
        },
        "count": {
          "description": "Exact selector count",
          "type": "number"
        },
        "enabled": {
          "description": "Expected enabled state",
          "type": "boolean"
        },
        "frame": {
          "description": "Frame ref (main, f1, ...)",
          "type": "string"
        },
        "ref": {
          "description": "Ref to assert against (defaults to act's ref)",
          "type": "string"
        },
        "selector": {
          "description": "CSS selector that must match",
          "type": "string"
        },
        "text": {
          "description": "Substring that must appear in body innerText",
          "type": "string"
        },
        "timeout_ms": {
          "description": "Expectation polling timeout in ms",
          "type": "number"
        },
        "value": {
          "description": "Expected value of ref",
          "type": "string"
        },
        "visible": {
          "description": "Expected visibility state",
          "type": "boolean"
        }
      },
      "type": "object"
    },
    "force": {
      "description": "Skip occlusion hit-test for click actions",
      "type": "boolean"
    },
    "hold_ms": {
      "description": "Mouse press-to-release hold duration in ms (profile defaults: natural 70, slow 90, careful 120)",
      "minimum": 0,
      "type": "number"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "max_chars": {
      "description": "Truncate the returned snapshot to this many runes",
      "type": "number"
    },
    "max_inline": {
      "description": "Auto-save snapshot when it exceeds this many bytes (default 65536)",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "pre_click_dwell_ms": {
      "description": "Pre-click hover pause before mousePressed in ms (profile defaults: natural 70, slow 110, careful 150)",
      "minimum": 0,
      "type": "number"
    },
    "ref": {
      "description": "Ref from snapshot",
      "type": "string"
    },
    "selector": {
      "description": "CSS selector fallback when ref is omitted",
      "type": "string"
    },
    "snapshot": {
      "description": "Capture a fresh snapshot after the action (default true)",
      "type": "boolean"
    },
    "snapshot_mode": {
      "description": "Snapshot detail mode: full (default), interactive, compact, diff, or none",
      "enum": [
        "full",
        "interactive",
        "compact",
        "diff",
        "none"
      ],
      "type": "string"
    },
    "text": {
      "description": "Visible text fallback when ref and selector are omitted",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Timeout for action/expect in ms (default 5000)",
      "type": "number"
    },
    "typo_rate": {
      "description": "Probability (0-1) per character of a simulated typo self-corrected with Backspace; default 0 (off)",
      "maximum": 1,
      "minimum": 0,
      "type": "number"
    },
    "value": {
      "description": "Text to fill, key to press, option to select, or ARIA option label to choose",
      "type": "string"
    }
  },
  "required": [
    "action"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Action outcome, snapshot/diff, and console/network errors",
  "type": "object"
}
```

### `profile_create`

- Title: Create profile
- Description: Create or update a profile identity file (<dir>/kite-profile.json).
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "accept_language": {
      "description": "Accept-Language header",
      "type": "string"
    },
    "dir": {
      "description": "Profile directory",
      "type": "string"
    },
    "locale": {
      "description": "Browser locale, e.g. en-US",
      "type": "string"
    },
    "profile_id": {
      "description": "Optional custom profileId",
      "type": "string"
    },
    "proxy": {
      "description": "Proxy URL",
      "type": "string"
    },
    "timezone": {
      "description": "IANA timezone, e.g. America/New_York",
      "type": "string"
    },
    "user_agent": {
      "description": "User-Agent string",
      "type": "string"
    }
  },
  "required": [
    "dir"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "profile_create structured output",
  "type": "object"
}
```

### `profile_show`

- Title: Show profile
- Description: Read and return the profile identity JSON for a directory.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "dir": {
      "description": "Profile directory",
      "type": "string"
    }
  },
  "required": [
    "dir"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "profile_show structured output",
  "type": "object"
}
```

### `profile_export`

- Title: Export profile
- Description: Export a profile identity as JSON, optionally to a file in the output directory.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "dir": {
      "description": "Profile directory",
      "type": "string"
    },
    "out": {
      "description": "Optional output path (relative to the output directory)",
      "type": "string"
    }
  },
  "required": [
    "dir"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "profile_export structured output",
  "type": "object"
}
```

### `profile_list`

- Title: List profiles
- Description: List profile identities found one directory level below root.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "root": {
      "description": "Parent directory containing profile directories",
      "type": "string"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "required": [
    "root"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "profile_list structured output",
  "type": "object"
}
```

### `export_har`

- Title: Export HAR
- Description: Export captured network traffic as a HAR 1.2 JSON file. Secrets are redacted by default; --include-secrets preserves raw values.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "all_tabs": {
      "description": "Include network entries from all tabs instead of only the current page",
      "type": "boolean"
    },
    "path": {
      "description": "Output path inside --output-dir (default har/trace-\u003ctimestamp\u003e.har)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "export_har structured output",
  "type": "object"
}
```

### `performance_metrics`

- Title: Get performance metrics
- Description: Collect Chromium Performance.getMetrics values for the current page.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "performance_metrics structured output",
  "type": "object"
}
```

### `downloads`

- Title: Manage downloads
- Description: Opt in to and manage browser downloads (disabled by default): enable, list, wait, or get.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "action": {
      "description": "Download action",
      "enum": [
        "enable",
        "list",
        "wait",
        "get"
      ],
      "type": "string"
    },
    "after_seq": {
      "description": "For action=wait: ignore downloads whose terminal seq is \u003c= this cursor",
      "type": "number"
    },
    "dir": {
      "description": "Download directory inside --output-dir for action=enable (default downloads)",
      "type": "string"
    },
    "guid": {
      "description": "Download GUID for action=get",
      "type": "string"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "timeout_ms": {
      "description": "Timeout for action=wait (default 30000)",
      "type": "number"
    }
  },
  "required": [
    "action"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "downloads structured output",
  "type": "object"
}
```

### `fingerprint_report`

- Title: Get fingerprint report
- Description: Run stealth self-checks (navigator.webdriver, Runtime leak, UA/platform coherence) and return fingerprint + audit telemetry.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "fingerprint_report structured output",
  "type": "object"
}
```

### `behavior_probe`

- Title: Probe behavioral trust
- Description: Inspect recent mouse/key event isTrusted flags, pointer movementX/Y velocity/curvature variance, and timing entropy; return structured diagnostics and warnings if automation signals look synthetic. Read-only.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "reset": {
      "description": "Clear the recorded input-event log after reading it",
      "type": "boolean"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Behavioral trust report: trust flags, movement/velocity/curvature variance, timing entropy, synthetic verdict and warnings",
  "type": "object"
}
```

### `session`

- Title: Manage browser sessions
- Description: Manage isolated multi-profile browser sessions: open, switch, list, close, or list_installed_profiles.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "action": {
      "description": "Session action",
      "enum": [
        "open",
        "switch",
        "list",
        "close",
        "list_installed_profiles"
      ],
      "type": "string"
    },
    "clone_profile": {
      "description": "Clone the selected profile into an isolated temporary directory before launch (default true when installed_browser is set)",
      "type": "boolean"
    },
    "id": {
      "description": "Session ID for open/switch/close",
      "type": "string"
    },
    "identity_override": {
      "description": "Allow overriding existing kite-profile.json identity fields",
      "type": "boolean"
    },
    "installed_browser": {
      "description": "Use an existing installed browser profile (chrome, edge, brave, chromium) for action=open",
      "type": "string"
    },
    "locale": {
      "description": "Locale override for action=open",
      "type": "string"
    },
    "profile_dir": {
      "description": "User data directory for action=open",
      "type": "string"
    },
    "profile_directory": {
      "description": "Chromium profile subdirectory inside profile_dir or installed_browser (e.g. Default, Profile 1)",
      "type": "string"
    },
    "proxy": {
      "description": "Proxy URL for action=open",
      "type": "string"
    },
    "timezone": {
      "description": "Timezone override for action=open",
      "type": "string"
    },
    "user_agent": {
      "description": "User-Agent override for action=open",
      "type": "string"
    }
  },
  "required": [
    "action"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "session structured output",
  "type": "object"
}
```

### `check_challenge`

- Title: Check bot challenge
- Description: Check whether the current page presents a CAPTCHA or anti-bot challenge. Requires human handoff by default; with --auto-bypass enabled, runs the configured bypass strategy and reports the bypass outcome.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {},
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Challenge detection and bypass status",
  "type": "object"
}
```

### `handoff`

- Title: Handoff to human
- Description: Pause for a human to complete a CAPTCHA, 2FA/OTP or consent step in the visible browser, then resume when resume_on conditions hold. Requires headful mode; returns headful_required under --headless.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "auto_detect_challenge": {
      "description": "Detect an initial challenge and resume once it clears",
      "type": "boolean"
    },
    "poll_ms": {
      "description": "Poll interval in ms (default 250)",
      "type": "number"
    },
    "resume_on": {
      "additionalProperties": false,
      "description": "Conditions that must all hold before resuming",
      "properties": {
        "js": {
          "description": "JavaScript expression that must become truthy",
          "type": "string"
        },
        "selector_gone": {
          "description": "CSS selector that must be absent/detached",
          "type": "string"
        },
        "text": {
          "description": "Substring that must appear in document.body.innerText",
          "type": "string"
        },
        "url_glob": {
          "description": "Location URL/path must contain this value or match a glob with *",
          "type": "string"
        }
      },
      "type": "object"
    },
    "timeout_ms": {
      "description": "Max time to wait for the human in ms (default 600000)",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Handoff status, matched condition, page URL, elapsed time and initial challenge report",
  "type": "object"
}
```

### `diagnose`

- Title: Diagnose page state
- Description: Classify the current page before acting: ok, login_required, mfa_required, consent_required, paywall, challenge, rate_limited, not_found, server_error, empty, form_errors, success or unknown, with confidence and evidence. Read-only.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "include_screenshot": {
      "description": "Also save a screenshot of the page under the output directory",
      "type": "boolean"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Page state classification with confidence and evidence",
  "type": "object"
}
```

### `web_vitals`

- Title: Get Web Vitals
- Description: Collect Core Web Vitals (TTFB, FCP, LCP, CLS, INP) for the current page.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`

Input schema:

```json
{
  "properties": {
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Core Web Vitals report",
  "type": "object"
}
```

### `run_flow`

- Title: Run tool flow
- Description: Execute a multi-step tool pipeline (e.g. navigate -> wait -> extract/read) in a single MCP roundtrip and return per-step results plus the final output.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "checkpoint": {
      "additionalProperties": false,
      "description": "Save flow progress after each step and resume from the next step (skips completed side effects)",
      "properties": {
        "path": {
          "description": "Checkpoint file path inside --output-dir",
          "type": "string"
        },
        "resume": {
          "description": "Resume from the checkpoint when the file exists",
          "type": "boolean"
        }
      },
      "required": [
        "path"
      ],
      "type": "object"
    },
    "dry_run": {
      "description": "Validate the plan statically without launching a browser or running steps",
      "type": "boolean"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "outputs": {
      "additionalProperties": {
        "type": "string"
      },
      "description": "Named outputs resolved from step results after the flow finishes ({{steps.N.path}} or {{steps.last.text}})",
      "type": "object"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "steps": {
      "description": "Ordered tool steps ({tool, args}), max 20",
      "items": {
        "properties": {
          "args": {
            "additionalProperties": true,
            "description": "Arguments for the tool",
            "type": "object"
          },
          "else": {
            "description": "Steps executed when the if predicate does not match",
            "items": {
              "properties": {
                "args": {
                  "additionalProperties": true,
                  "description": "Arguments for the branch step tool",
                  "type": "object"
                },
                "read_dwell": {
                  "additionalProperties": false,
                  "description": "Reading pause after this branch step",
                  "properties": {
                    "drift": {
                      "description": "Emit small bounded pointer micro-drift events during the pause",
                      "type": "boolean"
                    },
                    "max_ms": {
                      "description": "Maximum jittered pause in ms (default 800)",
                      "type": "number"
                    },
                    "min_ms": {
                      "description": "Minimum jittered pause in ms (default 250)",
                      "type": "number"
                    }
                  },
                  "type": "object"
                },
                "retry": {
                  "additionalProperties": false,
                  "description": "Per-step retry policy for transient failures",
                  "properties": {
                    "backoff_ms": {
                      "description": "Delay between attempts in ms (default 0, max 10000)",
                      "maximum": 10000,
                      "minimum": 0,
                      "type": "number"
                    },
                    "max": {
                      "description": "Total attempts including the first (max 5)",
                      "maximum": 5,
                      "minimum": 1,
                      "type": "number"
                    },
                    "max_attempts": {
                      "description": "Alias of max (total attempts including the first)",
                      "maximum": 5,
                      "minimum": 1,
                      "type": "number"
                    },
                    "on_codes": {
                      "description": "Error codes to retry (default transient: timeout, element_not_actionable, cdp_error, navigation_failed, rate_limited)",
                      "items": {
                        "type": "string"
                      },
                      "type": "array"
                    },
                    "retry_on": {
                      "description": "Alias of on_codes",
                      "items": {
                        "type": "string"
                      },
                      "type": "array"
                    }
                  },
                  "type": "object"
                },
                "tool": {
                  "description": "Target MCP tool name",
                  "type": "string"
                }
              },
              "required": [
                "tool"
              ],
              "type": "object"
            },
            "type": "array"
          },
          "if": {
            "additionalProperties": true,
            "description": "Safe declarative predicate over a prior step output, current URL, or current diagnose state (no JS eval)",
            "properties": {
              "contains": {
                "description": "Shorthand contains operand"
              },
              "equals": {
                "description": "Shorthand equals operand"
              },
              "exists": {
                "description": "Shorthand exists boolean"
              },
              "field": {
                "description": "Alias of source",
                "type": "string"
              },
              "op": {
                "description": "Predicate operator",
                "enum": [
                  "equals",
                  "contains",
                  "exists",
                  "state_in",
                  "not_equals"
                ],
                "type": "string"
              },
              "operator": {
                "description": "Alias of op",
                "type": "string"
              },
              "path": {
                "description": "Alias of source",
                "type": "string"
              },
              "ref": {
                "description": "Alias of source",
                "type": "string"
              },
              "source": {
                "description": "Source: steps.N.path, steps.last.path, url[.path|hostname|path|query|...], or diagnose[.state|.confidence|.evidence]",
                "type": "string"
              },
              "state_in": {
                "description": "Shorthand state_in list",
                "items": {},
                "type": "array"
              },
              "value": {
                "description": "Operand for equals, contains, exists, or state_in"
              }
            },
            "type": "object"
          },
          "on_error": {
            "description": "Fallback step(s) executed when retries are exhausted or the error code is not retryable",
            "items": {
              "properties": {
                "args": {
                  "additionalProperties": true,
                  "description": "Arguments for the fallback tool",
                  "type": "object"
                },
                "tool": {
                  "description": "Target MCP tool name",
                  "type": "string"
                }
              },
              "required": [
                "tool"
              ],
              "type": "object"
            },
            "type": "array"
          },
          "read_dwell": {
            "additionalProperties": false,
            "description": "Reading pause after this step (human_pause/read_dwell with optional pointer micro-drift)",
            "properties": {
              "drift": {
                "description": "Emit small bounded pointer micro-drift events during the pause",
                "type": "boolean"
              },
              "max_ms": {
                "description": "Maximum jittered pause in ms (default 800)",
                "type": "number"
              },
              "min_ms": {
                "description": "Minimum jittered pause in ms (default 250)",
                "type": "number"
              }
            },
            "type": "object"
          },
          "retry": {
            "additionalProperties": false,
            "description": "Per-step retry policy for transient failures",
            "properties": {
              "backoff_ms": {
                "description": "Delay between attempts in ms (default 0, max 10000)",
                "maximum": 10000,
                "minimum": 0,
                "type": "number"
              },
              "max": {
                "description": "Total attempts including the first (max 5)",
                "maximum": 5,
                "minimum": 1,
                "type": "number"
              },
              "max_attempts": {
                "description": "Alias of max (total attempts including the first)",
                "maximum": 5,
                "minimum": 1,
                "type": "number"
              },
              "on_codes": {
                "description": "Error codes to retry (default transient: timeout, element_not_actionable, cdp_error, navigation_failed, rate_limited)",
                "items": {
                  "type": "string"
                },
                "type": "array"
              },
              "retry_on": {
                "description": "Alias of on_codes",
                "items": {
                  "type": "string"
                },
                "type": "array"
              }
            },
            "type": "object"
          },
          "then": {
            "description": "Steps executed when the if predicate matches",
            "items": {
              "properties": {
                "args": {
                  "additionalProperties": true,
                  "description": "Arguments for the branch step tool",
                  "type": "object"
                },
                "read_dwell": {
                  "additionalProperties": false,
                  "description": "Reading pause after this branch step",
                  "properties": {
                    "drift": {
                      "description": "Emit small bounded pointer micro-drift events during the pause",
                      "type": "boolean"
                    },
                    "max_ms": {
                      "description": "Maximum jittered pause in ms (default 800)",
                      "type": "number"
                    },
                    "min_ms": {
                      "description": "Minimum jittered pause in ms (default 250)",
                      "type": "number"
                    }
                  },
                  "type": "object"
                },
                "retry": {
                  "additionalProperties": false,
                  "description": "Per-step retry policy for transient failures",
                  "properties": {
                    "backoff_ms": {
                      "description": "Delay between attempts in ms (default 0, max 10000)",
                      "maximum": 10000,
                      "minimum": 0,
                      "type": "number"
                    },
                    "max": {
                      "description": "Total attempts including the first (max 5)",
                      "maximum": 5,
                      "minimum": 1,
                      "type": "number"
                    },
                    "max_attempts": {
                      "description": "Alias of max (total attempts including the first)",
                      "maximum": 5,
                      "minimum": 1,
                      "type": "number"
                    },
                    "on_codes": {
                      "description": "Error codes to retry (default transient: timeout, element_not_actionable, cdp_error, navigation_failed, rate_limited)",
                      "items": {
                        "type": "string"
                      },
                      "type": "array"
                    },
                    "retry_on": {
                      "description": "Alias of on_codes",
                      "items": {
                        "type": "string"
                      },
                      "type": "array"
                    }
                  },
                  "type": "object"
                },
                "tool": {
                  "description": "Target MCP tool name",
                  "type": "string"
                }
              },
              "required": [
                "tool"
              ],
              "type": "object"
            },
            "type": "array"
          },
          "tool": {
            "description": "Target MCP tool name",
            "type": "string"
          }
        },
        "type": "object"
      },
      "type": "array"
    },
    "stop_on_error": {
      "description": "Stop immediately when a step fails (default true)",
      "type": "boolean"
    }
  },
  "required": [
    "steps"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Flow step results and final output",
  "type": "object"
}
```

### `batch`

- Title: Run action batch
- Description: Execute up to 25 UI/navigation/wait actions sequentially in a single call, returning per-step results, one trailing snapshot/diff, and redacted errors.
- Annotations: `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "dry_run": {
      "description": "Validate the plan statically without launching a browser or running steps",
      "type": "boolean"
    },
    "max_chars": {
      "description": "Max runes in this chunk (0 = no limit)",
      "minimum": 0,
      "type": "integer"
    },
    "max_inline": {
      "description": "Auto-save when output exceeds this many bytes: range [1024, 4194304], default 65536",
      "maximum": 4194304,
      "minimum": 1024,
      "type": "number"
    },
    "offset": {
      "description": "Rune offset into the output (default 0)",
      "minimum": 0,
      "type": "integer"
    },
    "save_to": {
      "description": "Write full output to this path (relative to --output-dir)",
      "type": "string"
    },
    "snapshot": {
      "description": "Capture a trailing snapshot after all steps complete (default true)",
      "type": "boolean"
    },
    "snapshot_mode": {
      "description": "Trailing snapshot mode: compact (default), interactive, full, diff, or none",
      "enum": [
        "compact",
        "interactive",
        "full",
        "diff",
        "none"
      ],
      "type": "string"
    },
    "steps": {
      "description": "Ordered action steps ({tool, args}), max 25",
      "items": {
        "properties": {
          "args": {
            "additionalProperties": true,
            "description": "Arguments for the step tool",
            "type": "object"
          },
          "retry": {
            "additionalProperties": false,
            "description": "Per-step retry policy for transient failures",
            "properties": {
              "backoff_ms": {
                "description": "Delay between attempts in ms (default 0, max 10000)",
                "maximum": 10000,
                "minimum": 0,
                "type": "number"
              },
              "max": {
                "description": "Total attempts including the first (max 5)",
                "maximum": 5,
                "minimum": 1,
                "type": "number"
              },
              "max_attempts": {
                "description": "Alias of max (total attempts including the first)",
                "maximum": 5,
                "minimum": 1,
                "type": "number"
              },
              "on_codes": {
                "description": "Error codes to retry (default transient: timeout, element_not_actionable, cdp_error, navigation_failed, rate_limited)",
                "items": {
                  "type": "string"
                },
                "type": "array"
              },
              "retry_on": {
                "description": "Alias of on_codes",
                "items": {
                  "type": "string"
                },
                "type": "array"
              }
            },
            "type": "object"
          },
          "tool": {
            "description": "Step tool name",
            "enum": [
              "navigate",
              "click",
              "fill",
              "type",
              "press_key",
              "select_option",
              "hover",
              "scroll",
              "wait",
              "expect",
              "fill_form",
              "act"
            ],
            "type": "string"
          }
        },
        "required": [
          "tool"
        ],
        "type": "object"
      },
      "type": "array"
    },
    "stop_on_error": {
      "description": "Stop immediately on first failing step (default true)",
      "type": "boolean"
    }
  },
  "required": [
    "steps"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "batch structured output",
  "type": "object"
}
```

### `dismiss_consent`

- Title: Dismiss consent banner
- Description: Detect and dismiss cookie/consent/newsletter overlays, preferring reject, necessary-only, and close controls without accepting tracking cookies.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "allow_accept": {
      "description": "Fall back to clicking an accept-all button only when no reject/necessary-only/close control exists (default false)",
      "type": "boolean"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Consent overlay detection and dismissal outcome",
  "type": "object"
}
```

### `wait_idle`

- Title: Wait for DOM and network idle
- Description: Wait until both active network requests <= max_inflight and DOM mutation counter (__kite_mut) stay unchanged for idle_ms continuously.
- Annotations: `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "idle_ms": {
      "description": "Continuous quiet window in ms (default 300)",
      "type": "number"
    },
    "max_inflight": {
      "description": "Maximum allowed inflight network requests (default 0)",
      "type": "number"
    },
    "timeout_ms": {
      "description": "Wait timeout in ms (default 30000)",
      "type": "number"
    }
  },
  "type": "object"
}
```

Output schema:

```json
{
  "description": "wait_idle structured output",
  "type": "object"
}
```

### `parallel_tabs`

- Title: Run tasks across parallel tabs
- Description: Run independent read, extract, diagnose, or metadata tasks concurrently across a bounded pool of tabs with per-task error isolation and SSRF enforcement.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "concurrency": {
      "description": "Max concurrent tabs (default 3, max 8)",
      "type": "number"
    },
    "tasks": {
      "description": "Tasks ({url, mode?, selector?, fields?, read_mode?}), max 32",
      "items": {
        "properties": {
          "fields": {
            "additionalProperties": {
              "properties": {
                "all": {
                  "description": "Return all matching values as an array",
                  "type": "boolean"
                },
                "attr": {
                  "description": "Attribute name to read instead of text",
                  "type": "string"
                },
                "default": {
                  "description": "Fallback value when element is missing or empty"
                },
                "else": {
                  "description": "Value emitted when the condition is false (default: omit the key)"
                },
                "enum": {
                  "description": "Allowed enum values",
                  "items": {
                    "type": "string"
                  },
                  "type": "array"
                },
                "expr": {
                  "description": "Safe expression over sibling fields when source=expr (e.g. price * qty, name + \" (\" + sku + \")\", x \u003e 10 ? \"high\" : \"low\")",
                  "type": "string"
                },
                "fields": {
                  "additionalProperties": {
                    "type": "object"
                  },
                  "description": "Nested field definitions",
                  "type": "object"
                },
                "itemSelector": {
                  "description": "CSS selector for nested repeating sub-items",
                  "type": "string"
                },
                "jsonPath": {
                  "description": "Dot/bracket JSONPath into embedded/network JSON when source=json (supports a.b[0].c and items[*].name)",
                  "type": "string"
                },
                "jsonSource": {
                  "description": "Filter embedded JSON source by kind/id/source substring when source=json (e.g. application_json, window_state, network_json)",
                  "type": "string"
                },
                "keyAttr": {
                  "description": "Attribute to read for map keys instead of text",
                  "type": "string"
                },
                "keyNormalize": {
                  "description": "Normalize dynamic map keys and dedupe_by values: case_ascii",
                  "enum": [
                    "case_ascii"
                  ],
                  "type": "string"
                },
                "keySelector": {
                  "description": "CSS selector for the key element in map mode (default: element text)",
                  "type": "string"
                },
                "map": {
                  "description": "Turn repeating elements (itemSelector or selector) into an object with dynamic keys",
                  "type": "boolean"
                },
                "max": {
                  "description": "Maximum numeric value",
                  "type": "number"
                },
                "min": {
                  "description": "Minimum numeric value",
                  "type": "number"
                },
                "nullOnMiss": {
                  "description": "Return null instead of empty string when missing",
                  "type": "boolean"
                },
                "pattern": {
                  "description": "Validation regexp",
                  "type": "string"
                },
                "range": {
                  "description": "Return this bound when a number/money value is a range: min or max",
                  "enum": [
                    "min",
                    "max"
                  ],
                  "type": "string"
                },
                "ref": {
                  "description": "Bind matched element in window.__kite_refs and return eN ref",
                  "type": "boolean"
                },
                "regex": {
                  "description": "Go regexp to extract value before type coercion",
                  "type": "string"
                },
                "regexGroup": {
                  "description": "Capture group index (default 1 if present)",
                  "type": "number"
                },
                "required": {
                  "description": "Mark field as required",
                  "type": "boolean"
                },
                "resolveUrl": {
                  "description": "Resolve relative URLs against document baseURI",
                  "type": "boolean"
                },
                "selector": {
                  "description": "CSS selector relative to container",
                  "type": "string"
                },
                "selectors": {
                  "description": "Ordered fallback CSS selectors",
                  "items": {
                    "type": "string"
                  },
                  "type": "array"
                },
                "source": {
                  "description": "Value origin: dom (default), json (embedded/network JSON), const, template, or expr (safe expression over sibling fields)",
                  "enum": [
                    "dom",
                    "json",
                    "const",
                    "template",
                    "expr"
                  ],
                  "type": "string"
                },
                "template": {
                  "description": "Template with {field} placeholders over sibling fields when source=template",
                  "type": "string"
                },
                "textMode": {
                  "description": "Text extraction mode",
                  "enum": [
                    "inner_text",
                    "text_content",
                    "inner_html",
                    "outer_html",
                    "src_lazy"
                  ],
                  "type": "string"
                },
                "transforms": {
                  "description": "Ordered transforms: trim, collapse_ws, lower, upper, digits, split:\u003csep\u003e, replace:\u003cold\u003e:\u003cnew\u003e, regex_replace:\u003cpattern\u003e:\u003creplacement\u003e, strip_prefix:\u003cs\u003e, strip_suffix:\u003cs\u003e, basename, dirname, first, last",
                  "items": {
                    "type": "string"
                  },
                  "type": "array"
                },
                "trim": {
                  "description": "Trim whitespace (default true)",
                  "type": "boolean"
                },
                "type": {
                  "description": "Coerce extracted value type",
                  "enum": [
                    "string",
                    "int",
                    "number",
                    "bool",
                    "money",
                    "date",
                    "url",
                    "html",
                    "json"
                  ],
                  "type": "string"
                },
                "value": {
                  "description": "Literal value returned when source=const"
                },
                "valueAttr": {
                  "description": "Attribute to read for map values instead of text",
                  "type": "string"
                },
                "valueSelector": {
                  "description": "CSS selector for the value element in map mode (default: element text minus the key)",
                  "type": "string"
                },
                "when": {
                  "additionalProperties": false,
                  "description": "Conditional emission: all set operators must hold against pass-1 sibling values or a container selector",
                  "properties": {
                    "else": {
                      "description": "Value emitted when the condition is false (default: omit the key)"
                    },
                    "equals": {
                      "description": "Field must equal this value"
                    },
                    "field": {
                      "description": "Sibling field name to test",
                      "type": "string"
                    },
                    "gt": {
                      "description": "Field numeric value must be greater than this",
                      "type": "number"
                    },
                    "in": {
                      "description": "Field value must equal/contain one of these values",
                      "items": {
                        "description": "Allowed value"
                      },
                      "type": "array"
                    },
                    "lt": {
                      "description": "Field numeric value must be less than this",
                      "type": "number"
                    },
                    "matches": {
                      "description": "Go regexp the field value must match",
                      "type": "string"
                    },
                    "notEquals": {
                      "description": "Alias for not_equals"
                    },
                    "not_equals": {
                      "description": "Field must not equal this value"
                    },
                    "present": {
                      "description": "Field must be present/non-empty (true) or missing/empty (false)",
                      "type": "boolean"
                    },
                    "whenSelector": {
                      "description": "Alias for when_selector",
                      "type": "string"
                    },
                    "when_selector": {
                      "description": "CSS selector that must match a visible element in the container",
                      "type": "string"
                    }
                  },
                  "type": "object"
                },
                "whenSelector": {
                  "description": "Alias for when_selector",
                  "type": "string"
                },
                "when_selector": {
                  "description": "CSS selector that must match a visible element in the container (alias for when.when_selector)",
                  "type": "string"
                },
                "xpath": {
                  "description": "Relative XPath expression",
                  "type": "string"
                }
              },
              "type": "object"
            },
            "description": "Map of output field names to extraction rules",
            "type": "object"
          },
          "mode": {
            "description": "Task mode",
            "enum": [
              "read",
              "extract",
              "diagnose",
              "metadata"
            ],
            "type": "string"
          },
          "read_mode": {
            "description": "Read mode",
            "enum": [
              "full",
              "main",
              "article"
            ],
            "type": "string"
          },
          "selector": {
            "description": "CSS selector for extract mode",
            "type": "string"
          },
          "url": {
            "description": "Target http(s) URL",
            "type": "string"
          }
        },
        "required": [
          "url"
        ],
        "type": "object"
      },
      "type": "array"
    },
    "timeout_ms": {
      "description": "Per-task timeout in ms (default 20000)",
      "type": "number"
    }
  },
  "required": [
    "tasks"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Per-task parallel tab results",
  "type": "object"
}
```

### `scroll_collect`

- Title: Collect infinite scroll list
- Description: Incrementally scroll an infinite or virtualized feed, extract and deduplicate items across scroll cycles, and stop at end-of-feed, max_items, or max_scrolls.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "dedupe_by": {
      "description": "Field names to deduplicate items by (default ['*'])",
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "duration_ms": {
      "description": "Total human inertial wheel burst duration in ms (profile defaults: natural 420, slow 720, careful 1100)",
      "minimum": 0,
      "type": "number"
    },
    "fields": {
      "additionalProperties": {
        "properties": {
          "all": {
            "description": "Return all matching values as an array",
            "type": "boolean"
          },
          "attr": {
            "description": "Attribute name to read instead of text",
            "type": "string"
          },
          "default": {
            "description": "Fallback value when element is missing or empty"
          },
          "else": {
            "description": "Value emitted when the condition is false (default: omit the key)"
          },
          "enum": {
            "description": "Allowed enum values",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "expr": {
            "description": "Safe expression over sibling fields when source=expr (e.g. price * qty, name + \" (\" + sku + \")\", x \u003e 10 ? \"high\" : \"low\")",
            "type": "string"
          },
          "fields": {
            "additionalProperties": {
              "type": "object"
            },
            "description": "Nested field definitions",
            "type": "object"
          },
          "itemSelector": {
            "description": "CSS selector for nested repeating sub-items",
            "type": "string"
          },
          "jsonPath": {
            "description": "Dot/bracket JSONPath into embedded/network JSON when source=json (supports a.b[0].c and items[*].name)",
            "type": "string"
          },
          "jsonSource": {
            "description": "Filter embedded JSON source by kind/id/source substring when source=json (e.g. application_json, window_state, network_json)",
            "type": "string"
          },
          "keyAttr": {
            "description": "Attribute to read for map keys instead of text",
            "type": "string"
          },
          "keyNormalize": {
            "description": "Normalize dynamic map keys and dedupe_by values: case_ascii",
            "enum": [
              "case_ascii"
            ],
            "type": "string"
          },
          "keySelector": {
            "description": "CSS selector for the key element in map mode (default: element text)",
            "type": "string"
          },
          "map": {
            "description": "Turn repeating elements (itemSelector or selector) into an object with dynamic keys",
            "type": "boolean"
          },
          "max": {
            "description": "Maximum numeric value",
            "type": "number"
          },
          "min": {
            "description": "Minimum numeric value",
            "type": "number"
          },
          "nullOnMiss": {
            "description": "Return null instead of empty string when missing",
            "type": "boolean"
          },
          "pattern": {
            "description": "Validation regexp",
            "type": "string"
          },
          "range": {
            "description": "Return this bound when a number/money value is a range: min or max",
            "enum": [
              "min",
              "max"
            ],
            "type": "string"
          },
          "ref": {
            "description": "Bind matched element in window.__kite_refs and return eN ref",
            "type": "boolean"
          },
          "regex": {
            "description": "Go regexp to extract value before type coercion",
            "type": "string"
          },
          "regexGroup": {
            "description": "Capture group index (default 1 if present)",
            "type": "number"
          },
          "required": {
            "description": "Mark field as required",
            "type": "boolean"
          },
          "resolveUrl": {
            "description": "Resolve relative URLs against document baseURI",
            "type": "boolean"
          },
          "selector": {
            "description": "CSS selector relative to container",
            "type": "string"
          },
          "selectors": {
            "description": "Ordered fallback CSS selectors",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "source": {
            "description": "Value origin: dom (default), json (embedded/network JSON), const, template, or expr (safe expression over sibling fields)",
            "enum": [
              "dom",
              "json",
              "const",
              "template",
              "expr"
            ],
            "type": "string"
          },
          "template": {
            "description": "Template with {field} placeholders over sibling fields when source=template",
            "type": "string"
          },
          "textMode": {
            "description": "Text extraction mode",
            "enum": [
              "inner_text",
              "text_content",
              "inner_html",
              "outer_html",
              "src_lazy"
            ],
            "type": "string"
          },
          "transforms": {
            "description": "Ordered transforms: trim, collapse_ws, lower, upper, digits, split:\u003csep\u003e, replace:\u003cold\u003e:\u003cnew\u003e, regex_replace:\u003cpattern\u003e:\u003creplacement\u003e, strip_prefix:\u003cs\u003e, strip_suffix:\u003cs\u003e, basename, dirname, first, last",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "trim": {
            "description": "Trim whitespace (default true)",
            "type": "boolean"
          },
          "type": {
            "description": "Coerce extracted value type",
            "enum": [
              "string",
              "int",
              "number",
              "bool",
              "money",
              "date",
              "url",
              "html",
              "json"
            ],
            "type": "string"
          },
          "value": {
            "description": "Literal value returned when source=const"
          },
          "valueAttr": {
            "description": "Attribute to read for map values instead of text",
            "type": "string"
          },
          "valueSelector": {
            "description": "CSS selector for the value element in map mode (default: element text minus the key)",
            "type": "string"
          },
          "when": {
            "additionalProperties": false,
            "description": "Conditional emission: all set operators must hold against pass-1 sibling values or a container selector",
            "properties": {
              "else": {
                "description": "Value emitted when the condition is false (default: omit the key)"
              },
              "equals": {
                "description": "Field must equal this value"
              },
              "field": {
                "description": "Sibling field name to test",
                "type": "string"
              },
              "gt": {
                "description": "Field numeric value must be greater than this",
                "type": "number"
              },
              "in": {
                "description": "Field value must equal/contain one of these values",
                "items": {
                  "description": "Allowed value"
                },
                "type": "array"
              },
              "lt": {
                "description": "Field numeric value must be less than this",
                "type": "number"
              },
              "matches": {
                "description": "Go regexp the field value must match",
                "type": "string"
              },
              "notEquals": {
                "description": "Alias for not_equals"
              },
              "not_equals": {
                "description": "Field must not equal this value"
              },
              "present": {
                "description": "Field must be present/non-empty (true) or missing/empty (false)",
                "type": "boolean"
              },
              "whenSelector": {
                "description": "Alias for when_selector",
                "type": "string"
              },
              "when_selector": {
                "description": "CSS selector that must match a visible element in the container",
                "type": "string"
              }
            },
            "type": "object"
          },
          "whenSelector": {
            "description": "Alias for when_selector",
            "type": "string"
          },
          "when_selector": {
            "description": "CSS selector that must match a visible element in the container (alias for when.when_selector)",
            "type": "string"
          },
          "xpath": {
            "description": "Relative XPath expression",
            "type": "string"
          }
        },
        "type": "object"
      },
      "description": "Map of output field names to extraction rules",
      "type": "object"
    },
    "frame": {
      "description": "Optional frame ref",
      "type": "string"
    },
    "human": {
      "description": "Force human-like motion for this call (true) or instant (false); default inherits --human-input",
      "type": "boolean"
    },
    "human_profile": {
      "description": "Human speed preset for this call: natural (~250-650ms), slow (~600-1400ms), or careful (~1000-2200ms with overshoot and pre-click dwell)",
      "enum": [
        "natural",
        "slow",
        "careful"
      ],
      "type": "string"
    },
    "max_items": {
      "description": "Stop once this many unique items are collected (0 = unlimited)",
      "type": "number"
    },
    "max_scrolls": {
      "description": "Max scroll cycles (default 10, max 100)",
      "type": "number"
    },
    "move_ms": {
      "description": "Override the total glide duration in milliseconds for this call",
      "minimum": 0,
      "type": "number"
    },
    "scroll_pause_ms": {
      "description": "Pause in ms after each scroll (default 200)",
      "type": "number"
    },
    "selector": {
      "description": "CSS selector for repeating item containers",
      "type": "string"
    }
  },
  "required": [
    "selector"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Collected deduplicated items and stop reason",
  "type": "object"
}
```

### `watch_extract`

- Title: Diff extract against baseline
- Description: Extract structured items and diff them against a PathPolicy-confined baseline file, returning added, removed, and changed records.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "baseline_path": {
      "description": "Baseline JSON path inside --output-dir",
      "type": "string"
    },
    "fields": {
      "additionalProperties": {
        "properties": {
          "all": {
            "description": "Return all matching values as an array",
            "type": "boolean"
          },
          "attr": {
            "description": "Attribute name to read instead of text",
            "type": "string"
          },
          "default": {
            "description": "Fallback value when element is missing or empty"
          },
          "else": {
            "description": "Value emitted when the condition is false (default: omit the key)"
          },
          "enum": {
            "description": "Allowed enum values",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "expr": {
            "description": "Safe expression over sibling fields when source=expr (e.g. price * qty, name + \" (\" + sku + \")\", x \u003e 10 ? \"high\" : \"low\")",
            "type": "string"
          },
          "fields": {
            "additionalProperties": {
              "type": "object"
            },
            "description": "Nested field definitions",
            "type": "object"
          },
          "itemSelector": {
            "description": "CSS selector for nested repeating sub-items",
            "type": "string"
          },
          "jsonPath": {
            "description": "Dot/bracket JSONPath into embedded/network JSON when source=json (supports a.b[0].c and items[*].name)",
            "type": "string"
          },
          "jsonSource": {
            "description": "Filter embedded JSON source by kind/id/source substring when source=json (e.g. application_json, window_state, network_json)",
            "type": "string"
          },
          "keyAttr": {
            "description": "Attribute to read for map keys instead of text",
            "type": "string"
          },
          "keyNormalize": {
            "description": "Normalize dynamic map keys and dedupe_by values: case_ascii",
            "enum": [
              "case_ascii"
            ],
            "type": "string"
          },
          "keySelector": {
            "description": "CSS selector for the key element in map mode (default: element text)",
            "type": "string"
          },
          "map": {
            "description": "Turn repeating elements (itemSelector or selector) into an object with dynamic keys",
            "type": "boolean"
          },
          "max": {
            "description": "Maximum numeric value",
            "type": "number"
          },
          "min": {
            "description": "Minimum numeric value",
            "type": "number"
          },
          "nullOnMiss": {
            "description": "Return null instead of empty string when missing",
            "type": "boolean"
          },
          "pattern": {
            "description": "Validation regexp",
            "type": "string"
          },
          "range": {
            "description": "Return this bound when a number/money value is a range: min or max",
            "enum": [
              "min",
              "max"
            ],
            "type": "string"
          },
          "ref": {
            "description": "Bind matched element in window.__kite_refs and return eN ref",
            "type": "boolean"
          },
          "regex": {
            "description": "Go regexp to extract value before type coercion",
            "type": "string"
          },
          "regexGroup": {
            "description": "Capture group index (default 1 if present)",
            "type": "number"
          },
          "required": {
            "description": "Mark field as required",
            "type": "boolean"
          },
          "resolveUrl": {
            "description": "Resolve relative URLs against document baseURI",
            "type": "boolean"
          },
          "selector": {
            "description": "CSS selector relative to container",
            "type": "string"
          },
          "selectors": {
            "description": "Ordered fallback CSS selectors",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "source": {
            "description": "Value origin: dom (default), json (embedded/network JSON), const, template, or expr (safe expression over sibling fields)",
            "enum": [
              "dom",
              "json",
              "const",
              "template",
              "expr"
            ],
            "type": "string"
          },
          "template": {
            "description": "Template with {field} placeholders over sibling fields when source=template",
            "type": "string"
          },
          "textMode": {
            "description": "Text extraction mode",
            "enum": [
              "inner_text",
              "text_content",
              "inner_html",
              "outer_html",
              "src_lazy"
            ],
            "type": "string"
          },
          "transforms": {
            "description": "Ordered transforms: trim, collapse_ws, lower, upper, digits, split:\u003csep\u003e, replace:\u003cold\u003e:\u003cnew\u003e, regex_replace:\u003cpattern\u003e:\u003creplacement\u003e, strip_prefix:\u003cs\u003e, strip_suffix:\u003cs\u003e, basename, dirname, first, last",
            "items": {
              "type": "string"
            },
            "type": "array"
          },
          "trim": {
            "description": "Trim whitespace (default true)",
            "type": "boolean"
          },
          "type": {
            "description": "Coerce extracted value type",
            "enum": [
              "string",
              "int",
              "number",
              "bool",
              "money",
              "date",
              "url",
              "html",
              "json"
            ],
            "type": "string"
          },
          "value": {
            "description": "Literal value returned when source=const"
          },
          "valueAttr": {
            "description": "Attribute to read for map values instead of text",
            "type": "string"
          },
          "valueSelector": {
            "description": "CSS selector for the value element in map mode (default: element text minus the key)",
            "type": "string"
          },
          "when": {
            "additionalProperties": false,
            "description": "Conditional emission: all set operators must hold against pass-1 sibling values or a container selector",
            "properties": {
              "else": {
                "description": "Value emitted when the condition is false (default: omit the key)"
              },
              "equals": {
                "description": "Field must equal this value"
              },
              "field": {
                "description": "Sibling field name to test",
                "type": "string"
              },
              "gt": {
                "description": "Field numeric value must be greater than this",
                "type": "number"
              },
              "in": {
                "description": "Field value must equal/contain one of these values",
                "items": {
                  "description": "Allowed value"
                },
                "type": "array"
              },
              "lt": {
                "description": "Field numeric value must be less than this",
                "type": "number"
              },
              "matches": {
                "description": "Go regexp the field value must match",
                "type": "string"
              },
              "notEquals": {
                "description": "Alias for not_equals"
              },
              "not_equals": {
                "description": "Field must not equal this value"
              },
              "present": {
                "description": "Field must be present/non-empty (true) or missing/empty (false)",
                "type": "boolean"
              },
              "whenSelector": {
                "description": "Alias for when_selector",
                "type": "string"
              },
              "when_selector": {
                "description": "CSS selector that must match a visible element in the container",
                "type": "string"
              }
            },
            "type": "object"
          },
          "whenSelector": {
            "description": "Alias for when_selector",
            "type": "string"
          },
          "when_selector": {
            "description": "CSS selector that must match a visible element in the container (alias for when.when_selector)",
            "type": "string"
          },
          "xpath": {
            "description": "Relative XPath expression",
            "type": "string"
          }
        },
        "type": "object"
      },
      "description": "Map of output field names to extraction rules",
      "type": "object"
    },
    "key_field": {
      "description": "Unique item field used to match records",
      "type": "string"
    },
    "mode": {
      "description": "Extraction mode (default schema)",
      "enum": [
        "schema",
        "tables",
        "cards",
        "links",
        "auto"
      ],
      "type": "string"
    },
    "selector": {
      "description": "CSS selector for item containers",
      "type": "string"
    },
    "update_baseline": {
      "description": "Atomically update the baseline file with current items (default false)",
      "type": "boolean"
    }
  },
  "required": [
    "baseline_path",
    "key_field"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Baseline diff (added, removed, changed)",
  "type": "object"
}
```

### `download_assets`

- Title: Download media assets
- Description: Download images, PDFs, or files from explicit URLs or extracted fields with SSRF checks, PathPolicy confinement, and SHA-256 deduplication.
- Annotations: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}`

Input schema:

```json
{
  "properties": {
    "concurrency": {
      "description": "Concurrent downloads (default 3, max 8)",
      "type": "number"
    },
    "dedupe": {
      "description": "Skip duplicate payloads by SHA-256 (default true)",
      "type": "boolean"
    },
    "from_extract": {
      "description": "Extract asset URLs from the current page",
      "properties": {
        "attr": {
          "description": "Attribute to read (default src)",
          "type": "string"
        },
        "field": {
          "description": "Output field name",
          "type": "string"
        },
        "selector": {
          "description": "CSS selector matching elements",
          "type": "string"
        }
      },
      "required": [
        "selector",
        "field"
      ],
      "type": "object"
    },
    "max_bytes": {
      "description": "Max bytes per downloaded asset (default 10 MiB)",
      "type": "number"
    },
    "save_dir": {
      "description": "Target directory inside --output-dir",
      "type": "string"
    },
    "urls": {
      "description": "Explicit http(s) asset URLs to download",
      "items": {
        "type": "string"
      },
      "type": "array"
    }
  },
  "required": [
    "save_dir"
  ],
  "type": "object"
}
```

Output schema:

```json
{
  "description": "Downloaded, skipped, and failed assets",
  "type": "object"
}
```

