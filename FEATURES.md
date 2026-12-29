# Kite Features

> [English](FEATURES.md) | [Tiếng Việt](FEATURES.vi.md)

Kite is a browser automation and web data engine built for AI agents and automated workflows. It turns live web pages into clean text, structured data, and deterministic actions — running locally with strict security defaults.

---

## Core Capabilities (`v0.1.2`)

### Page Understanding & Content Extraction
- **Compact Accessibility Snapshots:** Maps interactive elements (buttons, inputs, links) into numbered references from the page's accessibility tree, enabling accurate actions with minimal token overhead.
- **LLM-Ready Markdown Reading:** Converts noisy web pages into clean Markdown across full-page, main-content, or article views, with built-in pagination for long documents.
- **In-Page Search & Element Discovery:** Search page text by keyword or pattern (`grep`) and locate UI controls by semantic role, label, or text.
- **Tables & Selector-Based Extraction:** Extracts HTML tables into structured rows or collects lists and objects using CSS selectors and attribute rules.
- **Same-Origin Frame Support:** Lists embedded frames (`iframe`) and supports reading and interacting inside same-origin frames.

### Deterministic Browser Control
- **Actionability-Guarded Interactions:** Clicks, fills, types, selects, hovers, scrolls, and drags only after elements are visible, stable, and ready for input.
- **Multi-Field Form Automation:** Populates multiple inputs, dropdowns, and checkboxes in a single call.
- **Verified Actions (`act`):** Executes an interaction and immediately validates the expected outcome while returning a concise diff of what changed on the page.
- **Multi-Tab & Navigation Control:** Creates, lists, switches, and closes tabs alongside back, forward, reload, and redirect-aware navigation.
- **File Uploads & Dialog Policy:** Uploads files from confined workspace paths and enforces a deny-by-default policy for browser alerts, confirms, and prompts.

### Multi-Session, Profiles & Anti-Detect
- **Isolated Browser Sessions:** Runs multiple independent browser sessions concurrently, each with separate cookies, storage, and configuration.
- **Portable Auth State:** Saves and restores session state (cookies and web storage) so authenticated workflows resume without re-logging in.
- **Existing Installed Browser Profiles:** Discovers Chrome, Edge, Brave, and Chromium profiles on the host and launches them via `--profile-directory` or safe isolated profile cloning (`WithInstalledProfile`, `WithCloneProfile`, MCP `session` `list_installed_profiles`; see [docs/EXISTING_PROFILES.md](docs/EXISTING_PROFILES.md)).
- **Device & Geolocation Profiles:** Configures reusable profiles with viewport presets, mobile/touch emulation, locale, timezone, geolocation, and dedicated proxies.
- **Stealth Hygiene & Challenge Detection:** Reduces automation fingerprints, verifies device/WebRTC leak posture, and detects human-verification gates (CAPTCHA / anti-bot challenges) early.

### Network, Media & Performance Diagnostics
- **Screenshots, PDF & Screencasts:** Captures viewport or full-page screenshots, exports pages to PDF, and records interaction screencasts.
- **Request Interception & Mocking:** Blocks heavy assets for faster loads or fulfills/aborts matching network requests for testing.
- **Network, Console & HAR Export:** Inspects HTTP/WebSocket traffic, console logs, and page errors, with standard HAR export for offline debugging.
- **Controlled Downloads & Web Audits:** Manages downloads into an allowed directory, tracks Core Web Vitals (`LCP`, `CLS`, `INP`, `TTFB`), and runs Lighthouse and performance trace audits.

### Security & Operational Guardrails
- **Automatic Secret Redaction:** Scrubs passwords, bearer tokens, cookies, and API keys from network logs, error outputs, HAR exports, and profile views.
- **Workspace & SSRF Protection:** Confines all file reads and writes to designated directories, disables unintended downloads by default, and blocks navigation to internal/private network addresses.
- **Environment Diagnostics (`doctor`):** Checks local browser binaries, permissions, and runtime configuration before execution.

---

## Roadmap (Planned & In Progress)

### Structured Data & Smart Mapping
- [x] **Typed Field DSL & Normalization:** Coerce raw text into typed numbers, prices with ISO currencies, booleans, ISO dates, and resolved absolute URLs ([#80](https://github.com/bizbox-asia/kite/issues/80))
- [x] **Standard Metadata Harvesting:** Extract structured page metadata including `JSON-LD`, `OpenGraph`, `Twitter Cards`, `Microdata`, and canonical/feed/pagination links ([#80](https://github.com/bizbox-asia/kite/issues/80))
- [x] **Complex Tables, Spec Sheets & Auto-Cards:** Expand `colspan`/`rowspan` grids, guard nested tables, parse `<dl>`/key-value pairs, auto-detect repeating cards, and report field-level miss diagnostics ([#82](https://github.com/bizbox-asia/kite/issues/82))
- [x] **Heuristic Auto-Mapping & Discovery:** Automatically map canonical fields (`title`, `price`, `rating`, `author`, `sku`, etc.) with confidence scores and synthesize extraction schemas for repeating containers ([#83](https://github.com/bizbox-asia/kite/issues/83))
- [x] **Single-Roundtrip Load & Parse:** Combine page navigation with immediate Markdown, metadata, table, and pagination-cursor extraction in one call ([#84](https://github.com/bizbox-asia/kite/issues/84))
- [x] **Schema Validation, Deduplication & Item Waits:** Normalize whitespace/invisible characters, deduplicate records, wait for dynamic list hydration (`MinCount` / `HasJSONLD`), and validate outputs against JSON Schema ([#85](https://github.com/bizbox-asia/kite/issues/85))
- [x] **Multi-Page Crawling, SPA State & CSV/JSONL Export:** Follow pagination automatically, pierce `Shadow DOM` and cross-origin `iframe`s, read embedded SPA/XHR JSON, and export formula-safe CSV/JSONL ([#86](https://github.com/bizbox-asia/kite/issues/86))
- [x] **Readability Scoring, Action Binding & Reusable Templates:** Score article blocks accurately, bind clickable refs to extracted rows, emit compact columnar JSON, and save reusable extraction schemas ([#87](https://github.com/bizbox-asia/kite/issues/87))

### Reliability, Performance & Protocol
- [x] **Child-Frame Policy, Proxy Resilience & Process Cleanup:** Enforce interception policies inside cross-origin frames and workers, keep long-lived proxy tunnels stable, and terminate full browser process trees cleanly ([#72](https://github.com/bizbox-asia/kite/issues/72), [#77](https://github.com/bizbox-asia/kite/issues/77))
- [x] **Zero-Leak Redaction & Binary Fidelity:** Close remaining redaction gaps, keep binary responses (images/PDFs) intact, and enforce strict path confinement on state imports and audits ([#73](https://github.com/bizbox-asia/kite/issues/73))
- [x] **Concurrency Safety & Strict Schema Validation:** Serialize overlapping session operations cleanly with panic recovery and reject typos in nested tool arguments ([#74](https://github.com/bizbox-asia/kite/issues/74))
- [x] **Multi-Step Action Batches & Token Controls:** Execute sequences of UI actions in a single turn, slim verbose responses, and standardize file-saving and pagination parameters across reading tools ([#75](https://github.com/bizbox-asia/kite/issues/75), [#81](https://github.com/bizbox-asia/kite/issues/81))
- [x] **Stream-Isolated Logging & Stable Diffs:** Clear console and network logs independently and anchor snapshot diffs to stable element identities ([#76](https://github.com/bizbox-asia/kite/issues/76))
- [x] **High-Speed Diffs & Full Route Overrides:** Optimize large-document diffing and support binary mock bodies and request header/payload overrides ([#78](https://github.com/bizbox-asia/kite/issues/78))
- [x] **MCP Resources & Output Schemas:** Expose saved artifacts via standard `MCP Resources` (`resources/list`, `resources/read`) and publish machine-readable `outputSchema` definitions ([#79](https://github.com/bizbox-asia/kite/issues/79))
- [x] **Agent Recovery, Diagnosis, Handoff & Policy (`v0.1.5`):** Structured `next_actions` in tool errors, `diagnose` page classifier, challenge-aware `wait` & `handoff` human-in-the-loop pause/resume, `run_flow` piping & `dry_run`, `--policy` fail-closed governance, `--audit-log`, and `kite_capabilities` ([#96](https://github.com/bizbox-asia/kite/issues/96)–[#112](https://github.com/bizbox-asia/kite/issues/112))

### Roadmap ([docs/ROADMAP.md](docs/ROADMAP.md))

#### Human Action & Slow Mouse
- [ ] **Slow Bezier Mouse Glide, Overshoot & Dwell:** Fitts's-law cubic Bezier trajectories, sub-pixel jitter, overshoot/settle, and `natural`/`slow`/`careful` speed presets ([#116](https://github.com/bizbox-asia/kite/issues/116))
- [ ] **Human Press-Hold & Click Cadence:** Natural pre-click hover pause and `mousePressed` → `mouseReleased` hold duration ([#117](https://github.com/bizbox-asia/kite/issues/117))
- [ ] **Curved Human Drag & Slider Motion:** Curved eased drag with `grab_dwell` and `release_dwell` ([#118](https://github.com/bizbox-asia/kite/issues/118))
- [ ] **Smooth Inertial Wheel Scrolling:** Multi-pulse decelerating `mouseWheel` bursts ([#119](https://github.com/bizbox-asia/kite/issues/119))
- [ ] **Human Typing Cadence & Typo Correction:** Word-boundary/digraph pacing and opt-in `typo_rate` with `Backspace` correction ([#120](https://github.com/bizbox-asia/kite/issues/120))
- [ ] **Idle Reading Dwell & Pointer Micro-Drift:** `human_pause` / `read_dwell` with subtle viewport pointer drift ([#121](https://github.com/bizbox-asia/kite/issues/121))

#### Stealth & Behavioral Coherence
- [ ] **Deterministic Fingerprint & Locale Coherence:** Session-seeded Canvas/WebGL/Audio/ClientRects noise aligned with `locale`, `timezone`, and `Intl` ([#122](https://github.com/bizbox-asia/kite/issues/122))
- [ ] **Behavioral Telemetry & Trust Probe:** `behavior_probe` inspecting `isTrusted`, `movementX/Y` variance, and input timing entropy ([#123](https://github.com/bizbox-asia/kite/issues/123))

#### Agent Flow & Smart Form
- [ ] **Per-Step Retry & Fallback (`run_flow`):** Step-level `retry` policies and `on_error` fallback branches ([#124](https://github.com/bizbox-asia/kite/issues/124))
- [ ] **Conditional Branching (`run_flow`):** Declarative `if`/`then`/`else` branching over `diagnose`, `extract`, or URL state ([#125](https://github.com/bizbox-asia/kite/issues/125))
- [ ] **Smart Form Filler (`fill_form`):** Auto-match controls by label, placeholder, ARIA label, or name with validation error readback ([#126](https://github.com/bizbox-asia/kite/issues/126))
- [ ] **Consent & Cookie Banner Auto-Dismiss:** `dismiss_consent` and optional auto-dismiss preferring reject/necessary-only buttons ([#127](https://github.com/bizbox-asia/kite/issues/127))
- [ ] **DOM & Network Settle Wait (`wait_idle`):** Combined network quiet and DOM mutation quiet window ([#128](https://github.com/bizbox-asia/kite/issues/128))
- [ ] **Session Budget & Token Guardrails:** Per-session `max_calls`, `max_bytes_out`, and `max_wall_ms` enforcement ([#129](https://github.com/bizbox-asia/kite/issues/129))
- [ ] **Multi-Tab Parallel Worker Pool:** Bounded `parallel_tabs` execution with per-task error isolation ([#130](https://github.com/bizbox-asia/kite/issues/130))

#### Extract, Follow & Watch
- [ ] **Infinite Scroll Collector (`scroll_collect`):** Incremental feed scrolling, extraction, and deduplication until end-of-feed ([#131](https://github.com/bizbox-asia/kite/issues/131))
- [ ] **Detail-Page Enrichment (`follow`):** Concurrent detail-page fetching and field merging per extracted item ([#132](https://github.com/bizbox-asia/kite/issues/132))
- [ ] **Baseline Diff & `watch_extract`:** Compare extracted items against a `PathPolicy`-confined baseline (`added`/`removed`/`changed`) ([#133](https://github.com/bizbox-asia/kite/issues/133))
- [ ] **Bulk Media & Asset Downloader (`download_assets`):** SSRF-checked, `PathPolicy`-confined asset downloads with SHA-256 deduplication ([#134](https://github.com/bizbox-asia/kite/issues/134))
- [ ] **Safe `expr` Computed Field Transforms:** Declarative `concat`, `split`, `math`, `fallback`, and `regex_replace` transforms without arbitrary JS `eval` ([#135](https://github.com/bizbox-asia/kite/issues/135))
