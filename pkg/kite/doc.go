// Package kite is a browser-automation core built around the DevTools
// protocol. It favours cheap observation (mutation counters) over expensive
// DOM diffing, and it never waits without a bound.
//
// Files are grouped by responsibility:
//
//	options.go        Option, config and With* constructors
//	browser.go        Browser lifecycle, targets, attach, event loop, events
//	page.go           Page lifecycle, navigation, history, waits, frames
//	eval.go           Eval, EvalBatch, Value, AXTree, expression building
//	input.go          Click, Hover, Fill, Type, Select, Drag, Scroll, Mouse, Drop
//	keyboard.go       Key tables, Press/KeyDown/KeyUp, modifiers and chords
//	actionability.go Actionability checks and ref center/focus resolution
//	snapshot.go      Snapshot, ref cache, Find, GetAttribute, ComputedStyle
//	read.go           Read markdown extraction, pagination, Grep, GetHTML
//	wait.go           Wait predicates, Sleep, and Expect assertions
//	events.go         EventLog, console/network/error capture
//	route.go          Request routing/mocking
//	storage.go       Cookies, localStorage, sessionStorage, state save/load
//	profile.go        Profile identity bundle
//	emulation.go      Viewport, media, UA, timezone, locale, network, geolocation
//	media.go          Screenshot and PDF
//	screencast.go     Screencast capture and MP4 encoding
//	performance.go    Tracing, trace analysis, heap snapshot
//	lighthouse.go     Lighthouse audit and validation
//	act.go            Observe-act-verify composite action
//	uploads.go        Upload root resolution, file validation, and SetFiles
//	doctor.go         Environment diagnostics types, DoctorReport, RunDoctor
//	doctor_checks.go Browser, CDP, directory, profile, temp-profile and smoke checks
package kite
