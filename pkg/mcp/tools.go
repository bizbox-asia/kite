package mcp

func toolDefs() []Tool {
	defs := []Tool{
		{
			Name:         "navigate",
			Description:  "Navigate the current tab to an http(s) URL, optionally returning parsed page content or structured data in the same call.",
			OutputSchema: genericOutputSchema("Navigation outcome and optional on_load data"),
			InputSchema: objectSchema(map[string]any{
				"url":        stringProp("URL to open"),
				"return":     enumProp("Optional on-load content to return: none (default), metadata, read, snapshot, extract, or auto", "none", "metadata", "read", "snapshot", "extract", "auto"),
				"read_mode":  enumProp("Read mode when return=read: full (default), main, or article", "full", "main", "article"),
				"extract":    map[string]any{"type": "object", "description": "ExtractOptions when return=extract"},
				"max_chars":  map[string]any{"type": "integer", "minimum": 0, "description": "Max runes for inline return=read/snapshot text"},
				"offset":     map[string]any{"type": "integer", "minimum": 0, "description": "Rune offset for on-load read/snapshot text"},
				"save_to":    stringProp("Write on-load read/snapshot/extract output to this path inside --output-dir"),
				"max_inline": map[string]any{"type": "number", "minimum": 1024, "maximum": 4194304, "description": "Auto-save on-load output when it exceeds this many bytes"},
			}, "url"),
		},
		{
			Name:         "snapshot",
			Description:  "Capture a compact accessibility snapshot of the page. Interactive nodes carry [ref=eN] handles used by click/fill.",
			OutputSchema: snapshotOutputSchema(),
			InputSchema: objectSchema(map[string]any{
				"mode":           enumProp("Node set: full (default) or interactive only", "full", "interactive"),
				"depth":          numberProp("Max tree depth (default 14)"),
				"max_nodes":      numberProp("Max refs/nodes to capture (default 400, max 2000)"),
				"compact":        boolProp("Emit a denser line format without YAML list/bracket framing"),
				"diff":           boolProp("Return a diff against the previous cached snapshot"),
				"ref":            stringProp("Scope the snapshot to this ref from the previous snapshot"),
				"selector":       stringProp("Scope the snapshot to the first match of this CSS selector"),
				"frame":          stringProp("Scope the snapshot to one frame from list_frames (main, f1, ...)"),
				"save_to":        stringProp("Write the snapshot to this file (relative to --output-dir) instead of returning it"),
				"max_inline":     numberProp("Auto-save to snapshots/ when the snapshot exceeds this many bytes: range [1024, 4194304], default 65536"),
				"offset":         map[string]any{"type": "integer", "minimum": 0, "description": "Rune offset into the snapshot text (default 0)"},
				"max_chars":      map[string]any{"type": "integer", "minimum": 0, "description": "Max runes in this snapshot chunk (0 = no limit)"},
				"closed_details": enumProp("Content of closed <details>: expand (default), mark or omit", "expand", "mark", "omit"),
				"include_hidden": boolProp("Include display:none/visibility:hidden/content-visibility:hidden elements"),
			}),
		},
		{
			Name:        "list_frames",
			Description: "List the main frame and every iframe in pre-order document order (refs main, f1, f2, ...). Pass a frame ref to snapshot to scope the snapshot and its refs to that frame.",
			InputSchema: objectSchema(outputDeliveryProps()),
		},
		{
			Name:         "evaluate",
			Description:  "Evaluate a JavaScript expression in the page (or against a snapshot ref or frame ref). A function expression is invoked with optional args, e.g. \"k => k + 1\".",
			OutputSchema: genericOutputSchema("JavaScript evaluation result or saved file envelope"),
			InputSchema: objectSchema(mergeProps(map[string]any{
				"script": stringProp("JavaScript expression or function"),
				"ref":    stringProp("Optional snapshot ref; passes the resolved DOM element as first argument"),
				"frame":  stringProp("Optional frame ref from list_frames (main, f1, ...) to evaluate inside"),
				"args":   map[string]any{"type": "array", "description": "Optional arguments passed to a function script"},
			}, outputDeliveryProps()), "script"),
		},
		{
			Name:         "evaluate_batch",
			Description:  "Evaluate multiple JavaScript expressions in a single CDP roundtrip and return an array of results.",
			OutputSchema: genericOutputSchema("Batch evaluation results or saved file envelope"),
			InputSchema: objectSchema(mergeProps(map[string]any{
				"scripts": stringsArrayProp("JavaScript expressions to evaluate in order"),
			}, outputDeliveryProps()), "scripts"),
		},
		{
			Name:        "click",
			Description: "Click an element by ref, CSS selector, or visible text.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"ref":          stringProp("Ref from snapshot, e.g. e12"),
				"selector":     stringProp("CSS selector fallback when ref is omitted"),
				"text":         stringProp("Visible text fallback when ref and selector are omitted"),
				"timeout_ms":   numberProp("Max time to wait for the element to be actionable (default 5000)"),
				"button":       enumProp("Mouse button", "left", "right", "middle"),
				"click_count":  numberProp("Number of clicks (2 = double click)"),
				"offset_x":     numberProp("Horizontal offset in pixels from element center"),
				"offset_y":     numberProp("Vertical offset in pixels from element center"),
				"modifiers":    modifierArrayProp("Modifier keys held: Alt, Control, Meta, Shift"),
				"force":        boolProp("Skip the occlusion hit-test"),
				"auto_recover": boolProp("Re-resolve a stale ref once after re-snapshot (default true)"),
			}, humanClickArgsProps())),
		},
		{
			Name:        "fill",
			Description: "Focus an input by ref, CSS selector, or visible text, select its content and insert text.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"ref":          stringProp("Ref from snapshot"),
				"selector":     stringProp("CSS selector fallback when ref is omitted"),
				"text":         stringProp("Visible text/label fallback when ref and selector are omitted"),
				"value":        stringProp("Text to insert"),
				"timeout_ms":   numberProp("Max time to wait for the element to be actionable (default 5000)"),
				"auto_recover": boolProp("Re-resolve a stale ref once after re-snapshot (default true)"),
			}, humanTypingArgsProps()), "value"),
		},
		{
			Name:        "type",
			Description: "Insert text (including Unicode/IME characters) at the caret without replacing existing content. Focuses ref if provided, otherwise types into the currently focused element.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"ref":          stringProp("Optional ref from snapshot to focus before typing"),
				"text":         stringProp("Text to insert (Unicode/IME supported)"),
				"timeout_ms":   numberProp("Max time to wait for ref if provided (default 5000)"),
				"auto_recover": boolProp("Re-resolve a stale ref once after re-snapshot (default true)"),
			}, humanTypingArgsProps()), "text"),
		},
		{
			Name:        "get_attribute",
			Description: "Read an attribute (or the checked/value/disabled property) of a ref from the latest snapshot.",
			InputSchema: objectSchema(map[string]any{
				"ref":  stringProp("Ref from snapshot"),
				"name": stringProp("Attribute or property name"),
			}, "ref", "name"),
		},
		{
			Name:        "get_css_styles",
			Description: "Read computed CSS properties of a ref. Omit properties to return all of them.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"ref":        stringProp("Ref from snapshot"),
				"properties": stringsArrayProp("Property names to return (e.g. display, color)"),
			}, outputDeliveryProps()), "ref"),
		},
		{
			Name:        "expect",
			Description: "Assert page state: selector exists (optionally with an exact count including 0), text is present, or a ref's value/state matches.",
			InputSchema: objectSchema(map[string]any{
				"selector":     stringProp("CSS selector that must match"),
				"count":        numberProp("Exact number of selector matches (supports 0)"),
				"text":         stringProp("Substring that must appear in body innerText"),
				"ref":          stringProp("Ref that must exist"),
				"value":        stringProp("Expected value of ref (requires ref)"),
				"visible":      boolProp("Assert ref/selector visibility"),
				"enabled":      boolProp("Assert ref/selector enabled state"),
				"checked":      boolProp("Assert ref/selector checked state"),
				"frame":        stringProp("Frame ref from list_frames (main, f1, ...)"),
				"timeout_ms":   numberProp("Poll/retry timeout in ms (default 2000)"),
				"auto_recover": boolProp("Re-resolve a stale ref once after re-snapshot (default true)"),
			}),
		},
		{
			Name:        "find",
			Description: "Search the latest snapshot cache by name, role or value (case-insensitive substring).",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"pattern": stringProp("Substring to search for"),
			}, outputDeliveryProps()), "pattern"),
		},
		{
			Name:         "read",
			Description:  "Extract the visible page (or a subtree) as compact markdown with rune-safe pagination and auto-save.",
			OutputSchema: readOutputSchema(),
			InputSchema: objectSchema(map[string]any{
				"selector":        stringProp("CSS selector to scope the read"),
				"offset":          numberProp("Rune offset into the markdown (default 0)"),
				"max_chars":       numberProp("Max runes in this chunk (0 = no limit)"),
				"save_to":         stringProp("Write the full markdown to this path (relative to --output-dir)"),
				"max_inline":      numberProp("Auto-save full markdown to reads/ when it exceeds this many bytes (default 65536)"),
				"closed_details":  enumProp("Content of closed <details>: expand (default), mark or omit", "expand", "mark", "omit"),
				"include_hidden":  boolProp("Include display:none/visibility:hidden/content-visibility:hidden elements"),
				"frame":           stringProp("Frame ref from list_frames (main, f1, ...)"),
				"mode":            enumProp("Extraction mode: full (default), main, or article", "full", "main", "article"),
				"metadata":        boolProp("Prepend YAML frontmatter with title and url"),
				"metadata_format": enumProp("YAML frontmatter richness: minimal (default) or rich", "minimal", "rich"),
				"with_refs":       boolProp("Embed inline [ref=eN] markers on interactive elements"),
				"diff":            boolProp("Return only lines changed since the previous read on this page"),
				"wait_ms":         numberProp("Milliseconds to wait before extracting"),
				"scroll_steps":    numberProp("Scroll down N viewport heights before extracting so lazy content loads"),
				"structured":      boolProp("Also include metadata, jsonld, tables, links, and pagination in structuredContent"),
			}),
		},
		{
			Name:         "extract",
			Description:  "Extract structured HTML tables, metadata, key-value groups, repeating cards, links, forms, embedded JSON, or schema-mapped fields as JSON/JSONL/CSV without writing custom JavaScript.",
			OutputSchema: genericOutputSchema("Extracted structured data or saved file envelope"),
			InputSchema: objectSchema(mergeProps(map[string]any{
				"mode":        enumProp("Extraction mode: tables, schema, schema_org, metadata, kv, cards, links, forms, json, state, or auto", "tables", "schema", "schema_org", "metadata", "kv", "cards", "links", "forms", "json", "state", "auto"),
				"schema_type": enumProp("Target Schema.org type when mode=schema_org: Auto (default), Product, Article, Event, JobPosting, LocalBusiness, or BreadcrumbList", "Auto", "Product", "Article", "Event", "JobPosting", "LocalBusiness", "BreadcrumbList"),
				"schema_map":  map[string]any{"type": "object", "description": "Dynamic runtime field mapping rules when mode=schema_org (e.g. {\"title\": [\"schema:name\", \"og:title\"]})"},
				"selector":    stringProp("CSS selector for container elements (schema) or table elements (tables)"),
				"fields":      extractFieldsSchema(),
				"items_from": map[string]any{
					"type":                 "object",
					"description":          "Extract records from a JSON array (embedded state, captured network JSON, JSON-LD @graph) instead of DOM containers",
					"additionalProperties": false,
					"properties": map[string]any{
						"kind":       enumProp("JSON source kind", "jsonld", "embedded_json", "network_json"),
						"path":       stringProp("Dot/bracket JSONPath to the array within the source (e.g. @graph or data.items)"),
						"jsonSource": stringProp("Optional substring filter over source kind/id/url"),
						"filter":     stringProp("Optional regex/substring filter applied to serialized array elements"),
					},
				},
				"result":               enumProp("Top-level result: items (default) or shape (dynamic mapped structure in result.shape)", "items", "shape"),
				"include_hidden":       boolProp("Include display:none/visibility:hidden/content-visibility:hidden elements"),
				"table_format":         enumProp("Table row format: rows (default), records, or both", "rows", "records", "both"),
				"text_clean":           enumProp("Cell/text cleaning: default or raw", "default", "raw"),
				"include_diagnostics":  boolProp("Include field-level match and warning diagnostics (default true)"),
				"frame":                stringProp("Frame ref from list_frames (main, f1, ...)"),
				"shadow_dom":           enumProp("Open shadow DOM traversal: open (default) or none", "open", "none"),
				"wait_ms":              numberProp("Milliseconds to wait before extracting"),
				"scroll_steps":         numberProp("Scroll down N viewport heights before extracting"),
				"limit":                numberProp("Max items to return (0 = unlimited)"),
				"item_offset":          numberProp("Skip the first N extracted items"),
				"auto_fields":          stringsArrayProp("Canonical fields to auto-map (e.g. title, price, sku, author)"),
				"include_pagination":   boolProp("Detect pagination links, page numbers, and load-more refs"),
				"same_origin_only":     boolProp("Filter discovered links to same-origin URLs in links/auto mode"),
				"include_network_json": boolProp("Correlate captured XHR JSON bodies in mode=json"),
				"network_url_contains": stringProp("Filter correlated network JSON by URL substring"),
				"json_path":            stringProp("Dot/bracket JSONPath filter in mode=json"),
				"max_json_bytes":       numberProp("Max bytes per embedded JSON source (default 1048576)"),
				"urls":                 stringsArrayProp("Extract over multiple known URLs with per-URL error isolation and _url provenance"),
				"url_concurrency":      numberProp("Concurrent URLs for multi-URL extract (default 1, capped at 8)"),
				"per_url_timeout_ms":   numberProp("Per-URL timeout in ms for multi-URL extract (default 15000)"),
				"fail_fast":            boolProp("Stop and return the first URL error when true (default false)"),
				"dedupe_by":            stringsArrayProp("Field names to deduplicate items by (or ['*'] for full item hash)"),
				"stream_to":            stringProp("Append each accepted pagination item as a JSON line to this file inside --output-dir"),
				"validation_mode":      enumProp("Field validation mode: partial (default) or strict", "partial", "strict"),
				"min_items":            numberProp("Minimum expected items"),
				"max_items":            numberProp("Maximum expected items"),
				"output_schema":        map[string]any{"type": "object", "description": "JSON Schema to validate extracted items against"},
				"strict_schema":        boolProp("Return schema_mismatch error when output_schema validation fails"),
				"format":               enumProp("Output serialization format: json (default), compact, jsonl, or csv", "json", "compact", "jsonl", "csv"),
				"csv_safe":             boolProp("Neutralize spreadsheet formula prefixes in CSV output (default true)"),
				"select_fields":        stringsArrayProp("Project only these field names from extracted items"),
				"exclude_empty":        boolProp("Omit empty/null fields from extracted items"),
				"with_refs":            boolProp("Bind matched elements for fields with ref=true into window.__kite_refs"),
				"save_schema_as":       stringProp("Save this extraction template under extract-schemas/<name>.json"),
				"schema_ref":           stringProp("Load a previously saved extraction template by name"),
				"pagination": map[string]any{
					"type":        "object",
					"description": "Multi-page extraction options",
					"properties": map[string]any{
						"next_selector":        stringProp("CSS selector for next page button/link"),
						"rel_next":             boolProp("Follow rel=next links automatically"),
						"max_pages":            numberProp("Max pages to crawl (1..20)"),
						"wait_ms":              numberProp("Wait ms per page"),
						"scroll_steps":         numberProp("Scroll steps per page"),
						"stop_when_empty":      boolProp("Stop when a page returns 0 items (default true)"),
						"stop_on_same_url":     boolProp("Stop when URL repeats (default true)"),
						"stop_on_no_new_items": boolProp("Stop when a page adds no new items (default true)"),
						"on_page_error":        enumProp("Per-page failure handling: fail (default) or continue", "fail", "continue"),
						"checkpoint": map[string]any{
							"type":                 "object",
							"description":          "Resumable crawl checkpoint file {cursor,page,seen_hashes,written_path,lines}",
							"additionalProperties": false,
							"properties": map[string]any{
								"path":   stringProp("Checkpoint file path inside --output-dir"),
								"resume": boolProp("Resume from the checkpoint cursor when the file exists"),
							},
							"required": []string{"path"},
						},
					},
				},
			}, outputDeliveryProps())),
		},
		{
			Name:         "grep",
			Description:  "Find lines matching a pattern in the page text or the cached snapshot, optionally with line number and offset metadata.",
			OutputSchema: genericOutputSchema("Grep matches or saved file envelope"),
			InputSchema: objectSchema(mergeProps(map[string]any{
				"pattern":           stringProp("Substring (or regex) to search for"),
				"over":              enumProp("Where to search", "content", "read", "snapshot"),
				"regex":             boolProp("Treat pattern as a regular expression"),
				"limit":             numberProp("Max matching lines (default 50)"),
				"context":           numberProp("Lines of surrounding context before and after each match (default 0)"),
				"case_sensitive":    boolProp("Make substring and regex matching case-sensitive"),
				"frame":             stringProp("Frame ref from list_frames (main, f1, ...)"),
				"metadata":          boolProp("Return structured {line, offset, text} metadata for each match"),
				"with_line_numbers": boolProp("Alias for metadata: return structured line and offset metadata"),
			}, outputDeliveryProps()), "pattern"),
		},
		{
			Name:        "wait",
			Description: "Wait for a CSS selector, text in the page, or a duration (seconds).",
			InputSchema: objectSchema(map[string]any{
				"selector":          stringProp("CSS selector to wait for"),
				"state":             enumProp("Selector state to wait for (requires selector)", "visible", "hidden", "attached", "detached", "enabled", "editable", "checked", "unchecked", "stable"),
				"text":              stringProp("Substring that must appear in document.body.innerText"),
				"text_hidden":       boolProp("Wait until text is absent"),
				"url":               stringProp("Wait until location.href contains this value (or glob with *)"),
				"frame":             stringProp("Frame ref for wait (main, f1, ...)"),
				"js":                stringProp("JavaScript expression that must become truthy"),
				"network_idle":      boolProp("Wait until the network is idle"),
				"idle_ms":           numberProp("Quiet window in ms for network_idle (default 300)"),
				"network_url":       stringProp("Wait for a captured network request whose URL contains this substring"),
				"network_method":    stringProp("Filter network_url wait by HTTP method"),
				"network_status":    numberProp("Filter network_url wait by HTTP status code"),
				"min_count":         numberProp("Wait until at least N visible elements match selector (requires selector)"),
				"has_jsonld":        boolProp("Wait until a valid application/ld+json script tag is present"),
				"time":              numberProp("Sleep duration in seconds; cannot be combined with other wait conditions"),
				"timeout_ms":        numberProp("Timeout for waits (default 30000)"),
				"fail_on_challenge": boolProp("Abort the wait immediately when a CAPTCHA/anti-bot challenge is detected"),
			}),
		},
		{
			Name:         "human_pause",
			Description:  "Pause for a jittered idle reading dwell (alias: read_dwell), optionally emitting small bounded pointer micro-drift mouseMoved events during the pause.",
			OutputSchema: genericOutputSchema("Human pause duration and drift event count"),
			InputSchema: objectSchema(map[string]any{
				"min_ms": numberProp("Minimum jittered pause in ms (default 250 when both bounds are omitted)"),
				"max_ms": numberProp("Maximum jittered pause in ms (default 800 when both bounds are omitted)"),
				"drift":  boolProp("Emit small bounded pointer micro-drift mouseMoved events during the pause"),
			}),
		},
		{
			Name:        "tabs",
			Description: "Manage tabs: list, open a new one, switch, or close.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"action":     enumProp("Tab action", "list", "new", "switch", "close"),
				"id":         stringProp("Page id from action=list"),
				"url":        stringProp("URL for action=new (http/https only)"),
				"new_window": boolProp("Open action=new in a new OS window"),
			}, outputDeliveryProps())),
		},
		{
			Name:        "get_cookies",
			Description: "List cookies visible to the current page, optionally filtered by domain, url, or name.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"domain": stringProp("Filter cookies matching this domain"),
				"url":    stringProp("Filter cookies matching this URL"),
				"name":   stringProp("Filter cookies with this exact name"),
			}, outputDeliveryProps())),
		},
		{
			Name:        "set_cookies",
			Description: "Set cookies. Accepts an array of {name,value,domain,path,url,secure,httpOnly,...} or a JSON-encoded string of it.",
			InputSchema: objectSchema(map[string]any{
				"cookies": arrayProp("Array of cookie objects"),
			}, "cookies"),
		},
		{
			Name:        "local_storage",
			Description: "Get or set localStorage. Omit key to dump all. Pass key+value to set.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"key":   stringProp("localStorage key"),
				"value": stringProp("Value to set (omit to get)"),
			}, outputDeliveryProps())),
		},
		{
			Name:        "session_storage",
			Description: "Get or set sessionStorage. Omit key to dump all. Pass key+value to set.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"key":   stringProp("sessionStorage key"),
				"value": stringProp("Value to set (omit to get)"),
			}, outputDeliveryProps())),
		},
		{
			Name:        "save_state",
			Description: "Save cookies and web storage (per origin) to a JSON file.",
			InputSchema: objectSchema(map[string]any{
				"path":    stringProp("File path"),
				"origins": stringsArrayProp("Origins to persist (default: current origin)"),
			}, "path"),
		},
		{
			Name:        "load_state",
			Description: "Restore cookies and localStorage from a file written by save_state.",
			InputSchema: objectSchema(map[string]any{
				"path": stringProp("File path"),
			}, "path"),
		},
		{
			Name:        "route",
			Description: "Mock network responses matching a URL glob pattern (e.g. */api/*). Supports abort, pass-through and delay.",
			InputSchema: objectSchema(map[string]any{
				"pattern":            stringProp("URL glob pattern"),
				"body":               stringProp("Response body"),
				"status":             numberProp("HTTP status (default 200)"),
				"content_type":       stringProp("Content-Type header"),
				"headers":            map[string]any{"type": "object", "description": "Extra response headers", "additionalProperties": map[string]any{"type": "string"}},
				"action":             enumProp("Route action", "fulfill", "abort", "continue"),
				"method":             stringProp("Optional HTTP method filter (e.g. POST)"),
				"resource_type":      stringProp("Optional CDP ResourceType filter (e.g. Image, Script, Stylesheet, Font)"),
				"delay_ms":           numberProp("Delay before applying the action"),
				"continue_headers":   map[string]any{"type": "object", "description": "Request headers to override when action=continue", "additionalProperties": map[string]any{"type": "string"}},
				"continue_post_data": stringProp("Request body to override when action=continue"),
				"body_base64":        map[string]any{"description": "Base64-encoded binary response body (string), or true to treat body as base64"},
			}, "pattern"),
		},
		{
			Name:        "unroute",
			Description: "Remove a mocked route by id or pattern. Omit id and pattern to remove all.",
			InputSchema: objectSchema(map[string]any{
				"id":      stringProp("Route id returned by route or list_routes"),
				"pattern": stringProp("Pattern previously passed to route"),
			}),
		},
		{
			Name:        "list_routes",
			Description: "List the registered routes in match order.",
			InputSchema: objectSchema(outputDeliveryProps()),
		},
		{
			Name:        "screenshot",
			Description: "Capture a screenshot (viewport, full page or one element) and save it under tmp/screenshots.",
			InputSchema: objectSchema(map[string]any{
				"name":      stringProp("File name without extension (default screenshot-<unixnano>)"),
				"full_page": boolProp("Capture the full scrollable page"),
				"ref":       stringProp("Capture only this element ref"),
				"selector":  stringProp("Capture only the element matching this CSS selector"),
				"save_to":   stringProp("Write the screenshot to this path inside --output-dir instead of screenshots/<name>.<format>"),
				"format":    enumProp("Image format", "png", "jpeg", "webp"),
				"quality":   numberProp("JPEG/WebP quality 0-100"),
				"inline":    boolProp("Also return the image inline as an MCP image content block"),
			}),
		},
		{
			Name:        "pdf",
			Description: "Print the current page to a PDF file inside the output directory.",
			InputSchema: objectSchema(map[string]any{
				"file_path": stringProp("Output directory relative to --output-dir (default pdfs)"),
				"file_name": stringProp("File name ending in .pdf (default page-<unixnano>.pdf)"),
			}),
		},
		{
			Name:        "trace_start",
			Description: "Start a browser-wide performance trace.",
			InputSchema: objectSchema(map[string]any{
				"categories": stringsArrayProp("Trace categories (default: Chrome's default set)"),
			}),
		},
		{
			Name:        "trace_stop",
			Description: "Stop the trace and save the collected events as JSON.",
			InputSchema: objectSchema(map[string]any{
				"path": stringProp("Output file (default tmp/traces/trace-<unix>.json)"),
			}),
		},
		{
			Name:        "trace_analyze",
			Description: "Summarize a saved trace: event counts by category, long tasks (> 50 ms) and scripting/rendering time.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"path": stringProp("Trace JSON file written by trace_stop"),
			}, outputDeliveryProps()), "path"),
		},
		{
			Name:        "trace_export",
			Description: "Package a saved trace into a DevTools-loadable JSON document with metadata.",
			InputSchema: objectSchema(map[string]any{
				"path":  stringProp("Input trace JSON written by trace_stop"),
				"out":   stringProp("Output file (default <path>.exported.json)"),
				"url":   stringProp("Page URL metadata"),
				"title": stringProp("Page title metadata"),
				"note":  stringProp("Free-form note"),
			}, "path"),
		},
		{
			Name:        "screencast_start",
			Description: "Start recording page frames (screencast).",
			InputSchema: objectSchema(map[string]any{
				"format":          enumProp("Frame format", "png", "jpeg"),
				"quality":         numberProp("JPEG quality 0-100"),
				"max_width":       numberProp("Max frame width"),
				"max_height":      numberProp("Max frame height"),
				"every_nth_frame": numberProp("Record every nth frame"),
			}),
		},
		{
			Name:        "screencast_stop",
			Description: "Stop recording, write the frames to a directory and optionally encode them into an MP4.",
			InputSchema: objectSchema(map[string]any{
				"dir":   stringProp("Output directory (default tmp/screencast)"),
				"video": boolProp("Encode the frames into video.mp4 with ffmpeg"),
				"fps":   numberProp("Video frame rate (default 10)"),
			}),
		},
		{
			Name:        "heap_snapshot",
			Description: "Capture a V8 heap snapshot of the page and save it as JSON.",
			InputSchema: objectSchema(map[string]any{
				"path": stringProp("Output file (default tmp/heap/heap-<unix>.json)"),
			}),
		},
		{
			Name:        "lighthouse_audit",
			Description: "Run Lighthouse on a URL (default: the current page) and save the JSON report.",
			InputSchema: objectSchema(map[string]any{
				"url":        stringProp("URL to audit (default: current page URL)"),
				"path":       stringProp("Output JSON file (default tmp/lighthouse/lh-<unix>.json)"),
				"categories": stringsArrayProp("Lighthouse categories: performance, accessibility, best-practices, seo"),
			}),
		},
		{
			Name:        "list_network_requests",
			Description: "List captured network requests (or WebSocket frames when type=websocket) with optional filters, capture metadata, and clear.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"type":          enumProp("Traffic type: http (default), websocket, or all", "http", "websocket", "all"),
				"since_seq":     numberProp("Only return entries with seq > since_seq"),
				"url_contains":  stringProp("Filter by URL substring (HTTP and WebSocket)"),
				"method":        stringProp("Filter by HTTP method (HTTP only)"),
				"status":        numberProp("Filter by HTTP status code (HTTP only)"),
				"resource_type": stringProp("Filter by CDP resourceType (HTTP only)"),
				"limit":         numberProp("Max entries to return"),
				"clear":         boolProp("Clear captured network/console logs after reading"),
			}, outputDeliveryProps())),
		},
		{
			Name:        "get_network_request",
			Description: "Show one captured network request by id, with headers, optional response body, and optional body_path export.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"id":        stringProp("Request id from list_network_requests"),
				"body":      boolProp("Include the response body (fetched on demand)"),
				"body_path": stringProp("Write response body to this path inside --output-dir"),
			}, outputDeliveryProps()), "id"),
		},
		{
			Name:        "list_console_messages",
			Description: "Return captured console messages and page errors (exceptions, network/CSP log entries).",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"since_seq": numberProp("Only return messages/errors with seq > since_seq"),
				"levels":    stringsArrayProp("Optional levels to filter by, e.g. [\"error\"]"),
				"limit":     numberProp("Max messages to return"),
				"clear":     boolProp("Clear captured console/error logs after reading"),
			}, outputDeliveryProps())),
		},
		{
			Name:        "go_back",
			Description: "Go back in browser history.",
			InputSchema: objectSchema(map[string]any{}),
		},
		{
			Name:        "go_forward",
			Description: "Go forward in browser history.",
			InputSchema: objectSchema(map[string]any{}),
		},
		{
			Name:        "reload",
			Description: "Reload the current page.",
			InputSchema: objectSchema(map[string]any{}),
		},
		{
			Name:        "press_key",
			Description: "Press a keyboard key (Enter, Tab, ArrowLeft), a chord like Control+Shift+R, or type one character.",
			InputSchema: objectSchema(map[string]any{
				"key":       stringProp("Key name, chord, or single character"),
				"modifiers": modifierArrayProp("Extra modifiers held during the key press"),
			}, "key"),
		},
		{
			Name:        "key_down",
			Description: "Dispatch a keyDown event (named key or one character).",
			InputSchema: objectSchema(map[string]any{
				"key":       stringProp("Key name or single character"),
				"modifiers": modifierArrayProp("Extra modifiers held during the keyDown event"),
			}, "key"),
		},
		{
			Name:        "key_up",
			Description: "Dispatch a keyUp event (named key or one character).",
			InputSchema: objectSchema(map[string]any{
				"key":       stringProp("Key name or single character"),
				"modifiers": modifierArrayProp("Extra modifiers held during the keyUp event"),
			}, "key"),
		},
		{
			Name:        "mouse",
			Description: "Dispatch a raw mouse event at viewport coordinates.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"action":      enumProp("Mouse action", "move", "click", "down", "up"),
				"x":           numberProp("Viewport x"),
				"y":           numberProp("Viewport y"),
				"button":      enumProp("Mouse button", "left", "right", "middle"),
				"click_count": numberProp("Click count"),
				"modifiers":   stringsArrayProp("Modifier keys held: Alt, Control, Meta, Shift"),
			}, humanClickArgsProps()), "x", "y"),
		},
		{
			Name:        "drop",
			Description: "Dispatch an HTML5 file/MIME drop on a ref. Files must be inside an upload root.",
			InputSchema: objectSchema(map[string]any{
				"ref":       stringProp("Ref of the drop target"),
				"files":     stringsArrayProp("File paths inside an upload root (default <cwd>/uploads)"),
				"text":      stringProp("Text payload to drop"),
				"mime_type": stringProp("MIME type for text (default text/plain)"),
			}, "ref"),
		},
		{
			Name:        "select_option",
			Description: "Select options of a native <select> by value or visible text.",
			InputSchema: objectSchema(map[string]any{
				"ref":              stringProp("Ref of the select element"),
				"values":           stringsArrayProp("Option values or texts to select"),
				"case_insensitive": boolProp("Match option values/texts case-insensitively"),
				"timeout_ms":       numberProp("Max time to wait for the ref to be actionable (default 5000)"),
				"auto_recover":     boolProp("Re-resolve a stale ref once after re-snapshot (default true)"),
			}, "ref", "values"),
		},
		{
			Name:        "hover",
			Description: "Move the mouse over an element by ref.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"ref":          stringProp("Ref from snapshot"),
				"timeout_ms":   numberProp("Max time to wait for the ref to be actionable (default 5000)"),
				"auto_recover": boolProp("Re-resolve a stale ref once after re-snapshot (default true)"),
			}, humanArgsProps()), "ref"),
		},
		{
			Name:        "scroll",
			Description: "Scroll a ref into view, scroll a container ref by x/y, dispatch a mouse wheel event, or scroll the page by x/y pixels.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"ref":   stringProp("Ref to scroll into view (or container ref when x/y are also given)"),
				"x":     numberProp("Horizontal pixels"),
				"y":     numberProp("Vertical pixels"),
				"wheel": boolProp("Dispatch a native mouseWheel event instead of scrollBy"),
			}, humanScrollArgsProps())),
		},
		{
			Name:        "drag",
			Description: "Drag from one element to another by ref.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"start_ref":  stringProp("Ref to drag from"),
				"end_ref":    stringProp("Ref to drop on"),
				"timeout_ms": numberProp("Max time to wait for refs to be actionable (default 5000)"),
			}, humanDragArgsProps()), "start_ref", "end_ref"),
		},
		{
			Name:        "handle_dialog",
			Description: "Set how JavaScript dialogs (alert/confirm/prompt/beforeunload) are answered, or list captured dialog events. Default is deny (accept=false).",
			InputSchema: objectSchema(map[string]any{
				"accept":      boolProp("true to accept, false to dismiss (default false)"),
				"prompt_text": stringProp("Text for a prompt dialog"),
				"dialog_type": enumProp("Optional dialog type filter", "alert", "confirm", "prompt", "beforeunload"),
				"one_shot":    boolProp("Revert to deny-by-default after handling one matching dialog"),
				"list":        boolProp("Return logged dialog events instead of changing policy"),
			}),
		},
		{
			Name:        "upload_file",
			Description: "Set files on an <input type=file> (by ref or CSS selector, including hidden inputs) or via a button/element that opens a file chooser (trigger_ref). Files must be inside an upload root.",
			InputSchema: objectSchema(map[string]any{
				"ref":         stringProp("Ref of the file input"),
				"selector":    stringProp("CSS selector of an <input type=file> (works even when display:none)"),
				"trigger_ref": stringProp("Ref of a button/element to click that opens the native file chooser"),
				"paths":       stringsArrayProp("File paths inside an upload root (default <cwd>/uploads)"),
			}, "paths"),
		},
		{
			Name:        "get_html",
			Description: "Get the outer HTML of a ref, or of the whole document when ref is omitted.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"ref": stringProp("Ref from snapshot"),
			}, outputDeliveryProps())),
		},
		{
			Name:        "clear_cookies",
			Description: "Clear all browser cookies, or only those matching optional domain, url, or name filters.",
			InputSchema: objectSchema(map[string]any{
				"domain": stringProp("Only clear cookies matching this domain"),
				"url":    stringProp("Only clear cookies matching this URL"),
				"name":   stringProp("Only clear cookies with this exact name"),
			}),
		},
		{
			Name:        "fill_form",
			Description: "Fill form controls by label, placeholder, aria-label, or name using a key-value object (or by ref/name/label/placeholder/aria-label/selector field list), supporting text inputs, checkboxes, radios, selects and ARIA comboboxes; returns filled/unmatched/validation_errors.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"fields": map[string]any{
					"type":        []string{"array", "object"},
					"description": "Array of {ref|name|label|placeholder|aria_label|selector|key, value} OR a key-value object mapping control labels/placeholders/aria-labels/names to values",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"ref":         stringProp("Ref from snapshot"),
							"name":        stringProp("Form field name attribute"),
							"label":       stringProp("Associated <label> text"),
							"placeholder": stringProp("Placeholder text"),
							"aria_label":  stringProp("ARIA label text"),
							"selector":    stringProp("CSS selector"),
							"key":         stringProp("Control lookup key matched by label, placeholder, aria-label, or name"),
							"value":       stringProp("Value to fill/select/toggle"),
						},
						"required": []string{"value"},
					},
					"additionalProperties": true,
				},
				"values": map[string]any{
					"type":                 "object",
					"description":          "Key-value object mapping control labels, placeholders, aria-labels, or names to values",
					"additionalProperties": true,
				},
				"submit": boolProp("Submit the enclosing form after filling when validation passes"),
			}, humanTypingArgsProps())),
		},
		{
			Name:        "resize",
			Description: "Resize the page viewport (CSS px). A non-positive width or height clears the override.",
			InputSchema: objectSchema(map[string]any{
				"width":  numberProp("Viewport width"),
				"height": numberProp("Viewport height"),
			}, "width", "height"),
		},
		{
			Name:        "emulate",
			Description: "Emulate device preset, viewport/DPR/touch, media/color scheme, user agent, network conditions or geolocation. Only the groups present in the arguments are applied.",
			InputSchema: objectSchema(map[string]any{
				"device":              enumProp("Device preset", "iphone-15", "pixel-8", "ipad", "desktop-1080p", "macbook-air"),
				"width":               numberProp("Viewport width in CSS pixels"),
				"height":              numberProp("Viewport height in CSS pixels"),
				"device_scale_factor": numberProp("Device pixel ratio (default 1)"),
				"mobile":              boolProp("Emulate mobile viewport and touch"),
				"has_touch":           boolProp("Enable touch event emulation"),
				"media":               enumProp("CSS media type", "screen", "print"),
				"color_scheme":        enumProp("prefers-color-scheme", "light", "dark"),
				"user_agent":          stringProp("User agent override"),
				"offline":             boolProp("Cut the network entirely"),
				"latency_ms":          numberProp("Network latency in ms"),
				"download_kbps":       numberProp("Download speed in kilobit/s"),
				"upload_kbps":         numberProp("Upload speed in kilobit/s"),
				"latitude":            numberProp("Geolocation latitude"),
				"longitude":           numberProp("Geolocation longitude"),
				"accuracy":            numberProp("Geolocation accuracy in meters (default 1)"),
			}),
		},
		{
			Name:        "permissions",
			Description: "Grant, deny, or reset browser permissions for an origin.",
			InputSchema: objectSchema(map[string]any{
				"action": enumProp("Permission action", "grant", "deny", "reset"),
				"origin": stringProp("Origin URL (optional; defaults to all/current)"),
				"permissions": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Permission names (e.g. geolocation, notifications, clipboardReadWrite)",
				},
			}, "action"),
		},
		{
			Name:        "clipboard",
			Description: "Read or write the browser clipboard (reads and writes capped at 64 KiB).",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"action": enumProp("Clipboard action", "read", "write"),
				"text":   stringProp("Text to write when action=write"),
			}, outputDeliveryProps()), "action"),
		},
		{
			Name:         "observe",
			Description:  "Return a unified telemetry bundle (console, page errors, network, WebSockets, dialogs) since a sequence cursor.",
			OutputSchema: genericOutputSchema("Unified telemetry bundle or saved file envelope"),
			InputSchema: objectSchema(mergeProps(map[string]any{
				"since_seq": numberProp("Only include events with seq > since_seq"),
				"clear":     boolProp("Clear captured logs after reading"),
			}, outputDeliveryProps())),
		},
		{
			Name:        "close_browser",
			Description: "Close the browser this server launched. In attach mode only detaches and leaves the browser running.",
			InputSchema: objectSchema(map[string]any{}),
		},
		{
			Name:         "kite_capabilities",
			Description:  "Report this Kite instance's version, active toolset and tools, effective flags, limits, output paths, policy status, and contract version. Read-only.",
			OutputSchema: genericOutputSchema("Kite instance capabilities and effective configuration"),
			InputSchema:  objectSchema(map[string]any{}),
		},
		{
			Name:         "act",
			Description:  "Perform one action, wait for settle, optionally verify an expectation, capture a snapshot/diff and new console/network errors in one call.",
			OutputSchema: genericOutputSchema("Action outcome, snapshot/diff, and console/network errors"),
			InputSchema: objectSchema(mergeProps(map[string]any{
				"action":        enumProp("Action to perform", "click", "fill", "press", "select", "check", "uncheck", "toggle", "choose"),
				"ref":           stringProp("Ref from snapshot"),
				"selector":      stringProp("CSS selector fallback when ref is omitted"),
				"text":          stringProp("Visible text fallback when ref and selector are omitted"),
				"value":         stringProp("Text to fill, key to press, option to select, or ARIA option label to choose"),
				"exact":         boolProp("For action=choose: require an exact normalized option match (default false)"),
				"force":         boolProp("Skip occlusion hit-test for click actions"),
				"snapshot_mode": enumProp("Snapshot detail mode: full (default), interactive, compact, diff, or none", "full", "interactive", "compact", "diff", "none"),
				"max_inline":    map[string]any{"type": "number", "minimum": 1024, "maximum": 4194304, "description": "Auto-save snapshot when it exceeds this many bytes (default 65536)"},
				"expect": map[string]any{
					"type":        "object",
					"description": "Expectation to poll after the action",
					"properties": map[string]any{
						"selector":   stringProp("CSS selector that must match"),
						"ref":        stringProp("Ref to assert against (defaults to act's ref)"),
						"text":       stringProp("Substring that must appear in body innerText"),
						"count":      numberProp("Exact selector count"),
						"value":      stringProp("Expected value of ref"),
						"visible":    boolProp("Expected visibility state"),
						"enabled":    boolProp("Expected enabled state"),
						"checked":    boolProp("Expected checked state"),
						"frame":      stringProp("Frame ref (main, f1, ...)"),
						"timeout_ms": numberProp("Expectation polling timeout in ms"),
					},
				},
				"timeout_ms":   numberProp("Timeout for action/expect in ms (default 5000)"),
				"auto_recover": boolProp("Re-resolve a stale ref once after re-snapshot (default true)"),
				"snapshot":     boolProp("Capture a fresh snapshot after the action (default true)"),
				"max_chars":    numberProp("Truncate the returned snapshot to this many runes"),
			}, humanActArgsProps()), "action"),
		},
		{
			Name:        "profile_create",
			Description: "Create or update a profile identity file (<dir>/kite-profile.json).",
			InputSchema: objectSchema(map[string]any{
				"dir":             stringProp("Profile directory"),
				"profile_id":      stringProp("Optional custom profileId"),
				"timezone":        stringProp("IANA timezone, e.g. America/New_York"),
				"locale":          stringProp("Browser locale, e.g. en-US"),
				"accept_language": stringProp("Accept-Language header"),
				"proxy":           stringProp("Proxy URL"),
				"user_agent":      stringProp("User-Agent string"),
			}, "dir"),
		},
		{
			Name:        "profile_show",
			Description: "Read and return the profile identity JSON for a directory.",
			InputSchema: objectSchema(map[string]any{
				"dir": stringProp("Profile directory"),
			}, "dir"),
		},
		{
			Name:        "profile_export",
			Description: "Export a profile identity as JSON, optionally to a file in the output directory.",
			InputSchema: objectSchema(map[string]any{
				"dir": stringProp("Profile directory"),
				"out": stringProp("Optional output path (relative to the output directory)"),
			}, "dir"),
		},
		{
			Name:        "profile_list",
			Description: "List profile identities found one directory level below root.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"root": stringProp("Parent directory containing profile directories"),
			}, outputDeliveryProps()), "root"),
		},
		{
			Name:        "export_har",
			Description: "Export captured network traffic as a HAR 1.2 JSON file. Secrets are redacted by default; --include-secrets preserves raw values.",
			InputSchema: objectSchema(map[string]any{
				"path":     stringProp("Output path inside --output-dir (default har/trace-<timestamp>.har)"),
				"all_tabs": boolProp("Include network entries from all tabs instead of only the current page"),
			}),
		},
		{
			Name:        "performance_metrics",
			Description: "Collect Chromium Performance.getMetrics values for the current page.",
			InputSchema: objectSchema(outputDeliveryProps()),
		},
		{
			Name:        "downloads",
			Description: "Opt in to and manage browser downloads (disabled by default): enable, list, wait, or get.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"action":     enumProp("Download action", "enable", "list", "wait", "get"),
				"dir":        stringProp("Download directory inside --output-dir for action=enable (default downloads)"),
				"guid":       stringProp("Download GUID for action=get"),
				"timeout_ms": numberProp("Timeout for action=wait (default 30000)"),
				"after_seq":  numberProp("For action=wait: ignore downloads whose terminal seq is <= this cursor"),
			}, outputDeliveryProps()), "action"),
		},
		{
			Name:        "fingerprint_report",
			Description: "Run stealth self-checks (navigator.webdriver, Runtime leak, UA/platform coherence) and return fingerprint + audit telemetry.",
			InputSchema: objectSchema(outputDeliveryProps()),
		},
		{
			Name:         "behavior_probe",
			Description:  "Inspect recent mouse/key event isTrusted flags, pointer movementX/Y velocity/curvature variance, and timing entropy; return structured diagnostics and warnings if automation signals look synthetic. Read-only.",
			OutputSchema: genericOutputSchema("Behavioral trust report: trust flags, movement/velocity/curvature variance, timing entropy, synthetic verdict and warnings"),
			InputSchema: objectSchema(map[string]any{
				"reset": boolProp("Clear the recorded input-event log after reading it"),
			}),
		},
		{
			Name:        "session",
			Description: "Manage isolated multi-profile browser sessions: open, switch, list, close, or list_installed_profiles.",
			InputSchema: objectSchema(map[string]any{
				"action":            enumProp("Session action", "open", "switch", "list", "close", "list_installed_profiles"),
				"id":                stringProp("Session ID for open/switch/close"),
				"profile_dir":       stringProp("User data directory for action=open"),
				"profile_directory": stringProp("Chromium profile subdirectory inside profile_dir or installed_browser (e.g. Default, Profile 1)"),
				"installed_browser": stringProp("Use an existing installed browser profile (chrome, edge, brave, chromium) for action=open"),
				"clone_profile":     boolProp("Clone the selected profile into an isolated temporary directory before launch (default true when installed_browser is set)"),
				"identity_override": boolProp("Allow overriding existing kite-profile.json identity fields"),
				"proxy":             stringProp("Proxy URL for action=open"),
				"timezone":          stringProp("Timezone override for action=open"),
				"locale":            stringProp("Locale override for action=open"),
				"user_agent":        stringProp("User-Agent override for action=open"),
			}, "action"),
		},
		{
			Name:         "check_challenge",
			Description:  "Check whether the current page presents a CAPTCHA or anti-bot challenge. Requires human handoff by default; with --auto-bypass enabled, runs the configured bypass strategy and reports the bypass outcome.",
			OutputSchema: genericOutputSchema("Challenge detection and bypass status"),
			InputSchema:  objectSchema(map[string]any{}),
		},
		{
			Name:         "handoff",
			Description:  "Pause for a human to complete a CAPTCHA, 2FA/OTP or consent step in the visible browser, then resume when resume_on conditions hold. Requires headful mode; returns headful_required under --headless.",
			OutputSchema: genericOutputSchema("Handoff status, matched condition, page URL, elapsed time and initial challenge report"),
			InputSchema: objectSchema(map[string]any{
				"timeout_ms":            numberProp("Max time to wait for the human in ms (default 600000)"),
				"poll_ms":               numberProp("Poll interval in ms (default 250)"),
				"auto_detect_challenge": boolProp("Detect an initial challenge and resume once it clears"),
				"resume_on": map[string]any{
					"type":                 "object",
					"description":          "Conditions that must all hold before resuming",
					"additionalProperties": false,
					"properties": map[string]any{
						"url_glob":      stringProp("Location URL/path must contain this value or match a glob with *"),
						"selector_gone": stringProp("CSS selector that must be absent/detached"),
						"text":          stringProp("Substring that must appear in document.body.innerText"),
						"js":            stringProp("JavaScript expression that must become truthy"),
					},
				},
			}),
		},
		{
			Name:         "diagnose",
			Description:  "Classify the current page before acting: ok, login_required, mfa_required, consent_required, paywall, challenge, rate_limited, not_found, server_error, empty, form_errors, success or unknown, with confidence and evidence. Read-only.",
			OutputSchema: genericOutputSchema("Page state classification with confidence and evidence"),
			InputSchema: objectSchema(map[string]any{
				"include_screenshot": boolProp("Also save a screenshot of the page under the output directory"),
			}),
		},
		{
			Name:         "web_vitals",
			Description:  "Collect Core Web Vitals (TTFB, FCP, LCP, CLS, INP) for the current page.",
			OutputSchema: genericOutputSchema("Core Web Vitals report"),
			InputSchema:  objectSchema(outputDeliveryProps()),
		},
		{
			Name:         "run_flow",
			Description:  "Execute a multi-step tool pipeline (e.g. navigate -> wait -> extract/read) in a single MCP roundtrip and return per-step results plus the final output.",
			OutputSchema: genericOutputSchema("Flow step results and final output"),
			InputSchema: objectSchema(mergeProps(map[string]any{
				"steps": map[string]any{
					"type":        "array",
					"description": "Ordered tool steps ({tool, args}), max 20",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"tool": stringProp("Target MCP tool name"),
							"args": map[string]any{"type": "object", "additionalProperties": true, "description": "Arguments for the tool"},
							"read_dwell": map[string]any{
								"type":                 "object",
								"description":          "Reading pause after this step (human_pause/read_dwell with optional pointer micro-drift)",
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
							"on_error": map[string]any{
								"type":        "array",
								"description": "Fallback step(s) executed when retries are exhausted or the error code is not retryable",
								"items": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"tool": stringProp("Target MCP tool name"),
										"args": map[string]any{"type": "object", "additionalProperties": true, "description": "Arguments for the fallback tool"},
									},
									"required": []string{"tool"},
								},
							},
							"if": flowConditionSchema(),
							"then": map[string]any{
								"type":        "array",
								"description": "Steps executed when the if predicate matches",
								"items":       flowBranchStepItemSchema(),
							},
							"else": map[string]any{
								"type":        "array",
								"description": "Steps executed when the if predicate does not match",
								"items":       flowBranchStepItemSchema(),
							},
						},
					},
				},
				"stop_on_error": boolProp("Stop immediately when a step fails (default true)"),
				"dry_run":       boolProp("Validate the plan statically without launching a browser or running steps"),
				"checkpoint": map[string]any{
					"type":                 "object",
					"description":          "Save flow progress after each step and resume from the next step (skips completed side effects)",
					"additionalProperties": false,
					"properties": map[string]any{
						"path":   stringProp("Checkpoint file path inside --output-dir"),
						"resume": boolProp("Resume from the checkpoint when the file exists"),
					},
					"required": []string{"path"},
				},
				"outputs": map[string]any{
					"type":                 "object",
					"description":          "Named outputs resolved from step results after the flow finishes ({{steps.N.path}} or {{steps.last.text}})",
					"additionalProperties": map[string]any{"type": "string"},
				},
			}, outputDeliveryProps()), "steps"),
		},
		{
			Name:        "batch",
			Description: "Execute up to 25 UI/navigation/wait actions sequentially in a single call, returning per-step results, one trailing snapshot/diff, and redacted errors.",
			InputSchema: objectSchema(mergeProps(map[string]any{
				"steps": map[string]any{
					"type":        "array",
					"description": "Ordered action steps ({tool, args}), max 25",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"tool": enumProp("Step tool name", "navigate", "click", "fill", "type", "press_key", "select_option", "hover", "scroll", "wait", "expect", "fill_form", "act"),
							"args": map[string]any{"type": "object", "additionalProperties": true, "description": "Arguments for the step tool"},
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
					},
				},
				"stop_on_error": boolProp("Stop immediately on first failing step (default true)"),
				"dry_run":       boolProp("Validate the plan statically without launching a browser or running steps"),
				"snapshot":      boolProp("Capture a trailing snapshot after all steps complete (default true)"),
				"snapshot_mode": enumProp("Trailing snapshot mode: compact (default), interactive, full, diff, or none", "compact", "interactive", "full", "diff", "none"),
				"max_inline":    map[string]any{"type": "number", "minimum": 1024, "maximum": 4194304, "description": "Auto-save trailing snapshot when it exceeds this many bytes (default 65536)"},
			}, outputDeliveryProps()), "steps"),
		},
	}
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
