// Package kite is a browser-automation core built around the DevTools
// protocol. It favours cheap observation (mutation counters) over expensive
// DOM diffing, and it never waits without a bound.
//
// Files are grouped by responsibility:
//
//	options.go          Option, config and With* constructors
//	browser.go          Browser lifecycle, Close, options wiring
//	browser_targets.go  Target attach, prune, popup and child sessions
//	browser_events.go   Event loop, dispatch, dialogs, body capture, Observe
//	page.go             Page lifecycle, navigation, history, frames
//	oopif.go            Cross-origin iframe helpers
//	load.go             On-load combined content fetch
//	eval.go             Eval, EvalBatch, Value, AXTree, expression building
//	input.go            Click, Hover, Select, pointer move, target resolution
//	input_text.go       Fill, Type, Clear, Focus, Blur, human typing
//	input_pointer.go    Drag, Scroll, Wheel, Mouse, Drop
//	fill_form.go        Smart multi-field FillForm orchestration
//	fill_form_scripts.go DOM scripts for FillForm matching and validation
//	keyboard.go         Key tables, Press/KeyDown/KeyUp, modifiers and chords
//	human.go            Human-input Bezier/Fitts planning and profiles
//	pause.go            Human reading dwell and jittered pauses
//	actionability.go    Actionability checks and ref center/focus resolution
//	act.go              Observe-act-verify composite action
//	choose.go           Dropdown/combobox option selection helper
//	ref_recovery.go     Stale ref recovery across snapshots
//	extract*.go         Structured extraction, Schema.org, bind, expr, pagination, diff, follow
//	scroll_collect.go   Infinite scroll and virtualized list collector
//	assets.go           SSRF-checked, os.Root-confined bulk asset downloader
//	consent.go          Cookie/consent/newsletter banner detection and dismissal
//	snapshot.go         Snapshot, ref cache, Find, GetAttribute, ComputedStyle
//	snapshot_scripts.go DOM scripts for snapshot traversal
//	read.go             Read markdown extraction, pagination, diff
//	read_scripts.go     DOM scripts for read markdown extraction
//	grep.go             Grep and GetHTML
//	schema_org.go       Schema.org and JSON-LD parsers
//	wait.go             Wait predicates, Sleep, and Expect assertions
//	diagnose.go         Read-only page state classification and signals
//	challenge.go        CAPTCHA/anti-bot challenge detection
//	bypass.go           Opt-in pluggable challenge bypass registry
//	handoff.go          Human handoff checkpoint protocol
//	behavior.go         Input-trust and movement telemetry probe
//	event_log.go        EventLog ring buffers and queries
//	event_parsers.go    CDP event JSON parsers
//	har.go              HAR export
//	route.go            Request routing/mocking
//	storage.go          Cookies, localStorage, sessionStorage, state save/load
//	profile.go          Profile identity bundle
//	fingerprint.go      Deterministic fingerprint coherence noise
//	emulation.go        Viewport, media, UA, timezone, locale, network, geolocation
//	downloads.go        Download tracking and wait channel
//	uploads.go          Upload root resolution, file validation, and SetFiles
//	media.go            Screenshot and PDF
//	screencast.go       Screencast capture and MP4 encoding
//	performance.go      Tracing, trace analysis, heap snapshot
//	lighthouse.go       Lighthouse audit and validation
//	security.go         Secret redaction, env scrubbing, WS guard, safe file helpers
//	errors.go           KiteError taxonomy and classification
//	doctor.go           Environment diagnostics types, DoctorReport, RunDoctor
//	doctor_checks.go    Browser, CDP, directory, profile, and smoke checks
//	version.go          Package version constant
package kite
