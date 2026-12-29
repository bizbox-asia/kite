package mcp

func stateMediaToolDefs() []Tool {
	return []Tool{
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
	}
}
