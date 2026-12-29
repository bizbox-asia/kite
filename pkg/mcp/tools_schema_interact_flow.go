package mcp

func interactFlowToolDefs() []Tool {
	return []Tool{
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
				"action":          enumProp("Action to perform", "click", "fill", "press", "select", "check", "uncheck", "toggle", "choose"),
				"ref":             stringProp("Ref from snapshot"),
				"selector":        stringProp("CSS selector fallback when ref is omitted"),
				"text":            stringProp("Visible text fallback when ref and selector are omitted"),
				"value":           stringProp("Text to fill, key to press, option to select, or ARIA option label to choose"),
				"exact":           boolProp("For action=choose: require an exact normalized option match (default false)"),
				"force":           boolProp("Skip occlusion hit-test for click actions"),
				"dismiss_consent": boolProp("Best-effort dismiss blocking cookie/consent overlay before acting (prefers reject/necessary-only)"),
				"snapshot_mode":   enumProp("Snapshot detail mode: full (default), interactive, compact, diff, or none", "full", "interactive", "compact", "diff", "none"),
				"max_inline":      map[string]any{"type": "number", "minimum": 1024, "maximum": 4194304, "description": "Auto-save snapshot when it exceeds this many bytes (default 65536)"},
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
		{
			Name:         "dismiss_consent",
			Description:  "Detect and dismiss cookie/consent/newsletter overlays, preferring reject, necessary-only, and close controls without accepting tracking cookies.",
			OutputSchema: genericOutputSchema("Consent overlay detection and dismissal outcome"),
			InputSchema: objectSchema(map[string]any{
				"allow_accept": boolProp("Fall back to clicking an accept-all button only when no reject/necessary-only/close control exists (default false)"),
			}),
		},
		{
			Name:        "wait_idle",
			Description: "Wait until both active network requests <= max_inflight and DOM mutation counter (__kite_mut) stay unchanged for idle_ms continuously.",
			InputSchema: objectSchema(map[string]any{
				"idle_ms":      numberProp("Continuous quiet window in ms (default 300)"),
				"max_inflight": numberProp("Maximum allowed inflight network requests (default 0)"),
				"timeout_ms":   numberProp("Wait timeout in ms (default 30000)"),
			}),
		},
		{
			Name:         "parallel_tabs",
			Description:  "Run independent read, extract, diagnose, or metadata tasks concurrently across a bounded pool of tabs with per-task error isolation and SSRF enforcement.",
			OutputSchema: genericOutputSchema("Per-task parallel tab results"),
			InputSchema: objectSchema(map[string]any{
				"tasks": map[string]any{
					"type":        "array",
					"description": "Tasks ({url, mode?, selector?, fields?, read_mode?}), max 32",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"url":       stringProp("Target http(s) URL"),
							"mode":      enumProp("Task mode", "read", "extract", "diagnose", "metadata"),
							"selector":  stringProp("CSS selector for extract mode"),
							"fields":    extractFieldsRefSchema(),
							"read_mode": enumProp("Read mode", "full", "main", "article"),
						},
						"required": []string{"url"},
					},
				},
				"concurrency": numberProp("Max concurrent tabs (default 3, max 8)"),
				"timeout_ms":  numberProp("Per-task timeout in ms (default 20000)"),
			}, "tasks"),
		},
		{
			Name:         "scroll_collect",
			Description:  "Incrementally scroll an infinite or virtualized feed, extract and deduplicate items across scroll cycles, and stop at end-of-feed, max_items, or max_scrolls.",
			OutputSchema: genericOutputSchema("Collected deduplicated items and stop reason"),
			InputSchema: objectSchema(mergeProps(map[string]any{
				"selector":        stringProp("CSS selector for repeating item containers"),
				"fields":          extractFieldsRefSchema(),
				"dedupe_by":       stringsArrayProp("Field names to deduplicate items by (default ['*'])"),
				"max_scrolls":     numberProp("Max scroll cycles (default 10, max 100)"),
				"max_items":       numberProp("Stop once this many unique items are collected (0 = unlimited)"),
				"scroll_pause_ms": numberProp("Pause in ms after each scroll (default 200)"),
				"frame":           stringProp("Optional frame ref"),
			}, humanScrollArgsProps()), "selector"),
		},
		{
			Name:         "watch_extract",
			Description:  "Extract structured items and diff them against a PathPolicy-confined baseline file, returning added, removed, and changed records.",
			OutputSchema: genericOutputSchema("Baseline diff (added, removed, changed)"),
			InputSchema: objectSchema(map[string]any{
				"baseline_path":   stringProp("Baseline JSON path inside --output-dir"),
				"key_field":       stringProp("Unique item field used to match records"),
				"update_baseline": boolProp("Atomically update the baseline file with current items (default false)"),
				"mode":            enumProp("Extraction mode (default schema)", "schema", "tables", "cards", "links", "auto"),
				"selector":        stringProp("CSS selector for item containers"),
				"fields":          extractFieldsRefSchema(),
			}, "baseline_path", "key_field"),
		},
		{
			Name:         "download_assets",
			Description:  "Download images, PDFs, or files from explicit URLs or extracted fields with SSRF checks, PathPolicy confinement, and SHA-256 deduplication.",
			OutputSchema: genericOutputSchema("Downloaded, skipped, and failed assets"),
			InputSchema: objectSchema(map[string]any{
				"urls": stringsArrayProp("Explicit http(s) asset URLs to download"),
				"from_extract": map[string]any{
					"type":        "object",
					"description": "Extract asset URLs from the current page",
					"properties": map[string]any{
						"selector": stringProp("CSS selector matching elements"),
						"field":    stringProp("Output field name"),
						"attr":     stringProp("Attribute to read (default src)"),
					},
					"required": []string{"selector", "field"},
				},
				"save_dir":    stringProp("Target directory inside --output-dir"),
				"max_bytes":   numberProp("Max bytes per downloaded asset (default 10 MiB)"),
				"concurrency": numberProp("Concurrent downloads (default 3, max 8)"),
				"dedupe":      boolProp("Skip duplicate payloads by SHA-256 (default true)"),
			}, "save_dir"),
		},
	}
}
