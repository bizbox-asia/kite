# Changelog

All notable changes to Kite are documented in this file.
Releases are automated via [`.github/workflows/release.yml`](.github/workflows/release.yml) on `v*` tags (`make cross`, SHA-256 `checksums.txt`, GitHub Release, and npm `@bizbox/kite-mcp` publish).

## [Unreleased]

## [0.1.7] - 2026-12-30

### Added
- **Agent Flow, Budget & Parallelism (`pkg/kite`, `pkg/mcp`, #127–#130)**: Added `dismiss_consent` cookie/overlay auto-dismissal, `wait_idle` combined network + DOM quiet wait, per-session budget guardrails (`max_calls`, `max_bytes_out`, `max_wall_ms`), and `parallel_tabs` bounded multi-tab worker pool (87 MCP tools total).
- **Extraction Pipelines & Computed Transforms (`pkg/kite`, `pkg/mcp`, #131–#135)**: Added `scroll_collect` infinite/virtualized list collector, `follow` detail-page enrichment, `watch_extract` baseline diffing, `download_assets` bulk downloader with SSRF + `PathPolicy` + SHA-256 deduplication, and safe `expr` mini-DSL for computed field transforms.

### Performance & Refactoring
- **MCP & Browser Hot-Path Optimizations**: Coalesced attach init scripts/evals and parallelized UA/header setup in `Browser.attachOnce`; pre-serialized `tools/list` JSON and deduplicated nested extract schemas; eliminated fast-path `validateToolArgs` slice allocations/sorts; and guarded `audit`/`policy` overhead in `tools/call`.
- **Architecture & Tests**: Added `AGENTS.md` conventions, O(1) `toolHandlers` dispatch map, shared `mutProbe` cache helper, domain-split MCP/Kite files, and consolidated domain test files.

## [0.1.6] - 2026-12-29

### Added
- **Existing Installed Browser Profiles (`internal/launcher`, `pkg/kite`, `pkg/mcp`, `cmd/kite-mcp`)**: Added `DiscoverInstalledProfiles`, `ResolveInstalledProfile`, `DiscoverProfilesInDir`, and `CloneProfile` (Chrome, Edge, Brave, Chromium on Windows/macOS/Linux); `WithProfileDirectory`, `WithCloneProfile`, and `WithInstalledProfile` Go options; `--profile-dir`, `--installed-browser`, and `--clone-profile` CLI flags; MCP `session` `action: "list_installed_profiles"` and `installed_browser`/`profile_directory`/`clone_profile` on `open`; and docs in `docs/EXISTING_PROFILES.md` / `docs/EXISTING_PROFILES.vi.md`.
- **Human input simulation (`pkg/kite`, `pkg/mcp`, #116–#121)**: Profile-driven `natural`/`slow`/`careful` human input (`--human-profile`) with Fitts's-law Bezier pointer glide, overshoot and pre-click dwell, press-hold click cadence, curved drag/grab/release timing, inertial wheel bursts, variable typing cadence with opt-in typo self-correction, and `human_pause` / `run_flow` `read_dwell` reading pauses with pointer micro-drift. Per-call MCP overrides (`human`, `move_ms`, `pre_click_dwell_ms`, `hold_ms`, `grab_dwell_ms`, `release_dwell_ms`, `typo_rate`).
- **Stealth coherence & behavior probe (`pkg/kite`, `pkg/mcp`, #122–#123)**: Deterministic per-session/profile-seed Canvas/WebGL/Audio/ClientRects noise aligned with `locale`, `timezone`, `Intl`, and `Accept-Language`; `behavior_probe` MCP tool and `FingerprintReport.Behavior` telemetry inspecting `isTrusted`, pointer velocity/curvature variance, and timing entropy with synthetic-automation warnings.
- **Flow retry policy & fallback (`pkg/mcp`, #124)**: `run_flow` per-step `retry: {max, backoff_ms, on_codes}` (legacy `max_attempts`/`retry_on` aliases retained) with bounded backoff, code-matched retries, and `on_error` fallback steps plus dry-run validation; matching alias support in `batch`.
- **Conditional flow branching (`pkg/mcp`, #125)**: `run_flow` `if`/`then`/`else` steps with declarative predicates (`equals`, `contains`, `exists`, `state_in`) over prior step outputs (`steps.N.path` / `steps.last.path`), current URL, or current `diagnose` state; no arbitrary JS eval; dry-run validates conditions, branch steps, and schemas statically.
- **Smart form filler (`pkg/kite`, `pkg/mcp`, #126)**: `fill_form` accepts a key-value object (`fields`/`values`) mapped to controls by label, placeholder, aria-label, or name, supports text inputs, checkboxes, radios, selects, ARIA comboboxes, optional `submit` and `human`, and returns `{filled, unmatched, validation_errors}` from HTML5 constraint validation and ARIA `aria-invalid` state.
- **MCP surface**: `human_pause` and `behavior_probe` tools added (81 tools total); README and `docs/TOOLS.md` regenerated.

## [0.1.5] - 2026-12-28

### Added
- **Agent recovery & diagnosis (`pkg/kite`, `pkg/mcp`)**: Structured `next_actions`/`docs_url` in every tool error, `diagnose` page-state classifier, challenge-aware `wait` with Vietnamese CAPTCHA cues, stale-ref auto-recovery (`auto_recover`, `snapshot_generation`), `wait` `min_count`/`has_jsonld`, and `handoff` human-in-the-loop tool with headful guard.
- **Extraction upgrades (`pkg/kite`, `pkg/mcp`)**: `items_from` JSON/JSON-LD array sources, Vietnamese number/key normalizers, `when` conditional fields, field `expr` safe expression source, transforms `replace`/`regex_replace`/`basename`/`dirname`/`first`/`last`, checkpointed resumable streaming crawl (`pagination.checkpoint`, `on_page_error`, `stream_to`), and multi-URL extraction (`urls`, `url_concurrency`, `per_url_timeout_ms`, `fail_fast`, `_url`, per-URL errors).
- **Workflow & automation**: `batch`/`run_flow` `dry_run` preview, `run_flow` step output piping (`{{steps.N.path}}`, `{{steps.last.text}}`, `outputs`), per-step retry policies, flow checkpoints (`next_step` resume without re-running completed side effects), `act {action:"choose"}` ARIA combobox support with keyboard fallback and `option_not_found` candidates.
- **MCP output & protocol contract**: Every tool has object `outputSchema` and `structuredContent`; shared `{ok,data,...}` envelope and `save_to`/`max_inline`/`offset`/`max_chars` delivery on core/list tools; snapshot paging; `server/discover` + three protocol revisions; `kite_capabilities` and dynamic `initialize.instructions`; screenshot `selector`, custom `save_to`, dimensions and delivery metadata.
- **Governance & security**: `--policy` fail-closed operator policy (tools/hosts/paths/secrets/limits, mtime reload), JSONL audit log (`--audit-log`, rotation, redaction), route overrides + `unroute{id}`/route IDs, subresource + `WebSocket`/`EventSource` SSRF hardening with init-script guard, and artifact memory cache bounds.

### Changed
- Extracted pagination continues on click/cookie pagination with unchanged URLs, records per-page errors, and persists dedupe hashes/lines in checkpoints.
- README/docs regenerated for 79 MCP tools and all new flags/error codes.

## [0.1.4] - 2026-12-27

### Added
- **Schema.org Normalization & Struct Mapping (`pkg/kite`)**: Added `BuildSchemaGraph` (`@graph`/`@id` cycle-safe resolution, `@type` normalization, Microdata & OpenGraph merge), canonical structs (`SchemaThing`, `SchemaProduct`, `SchemaArticle`, `SchemaEvent`, `SchemaJobPosting`, `SchemaLocalBusiness`, `SchemaOffer`, `SchemaRating`), `Page.ExtractSchemaOrg`, `Page.ApplySchemaMap`, and Go generic struct binding (`BindMap[T]`, `AutoExtractAs[T]`, `ExtractAs[T]`) with `kite:"..."` tags and cached `reflect.Type` inspection.
- **Dynamic Shape & MCP `schema_org` Mode (`pkg/mcp`)**: Added `extract` `mode: "schema_org"` (`schema_type`, `schema_map`) and `result: "shape"` dynamic mapping (`docs/DYNAMIC_MAPPING.md`), plus inline `navigate` `extract` execution in a single roundtrip.
- **MCP Toolsets, `run_flow`, Prompts & Warm Startup (`cmd/kite-mcp`, `pkg/mcp`)**: Added `--toolset` (`full`, `core`, `scrape`, `interact`, `audit`) to shrink schema token overhead, `run_flow` (76th MCP tool) for multi-step pipelines in one call, built-in MCP Prompts (`prompts/list`, `prompts/get` for `scrape_product`, `extract_table`, `login_and_save_state`), and `--warm` (`Server.WarmUp`).
- **Social Listing Example & Schemas (`examples/social-listing`)**: Added unified `SocialListing` struct, metadata-cascade extraction (`ExtractSocialFromMetadata`, `PlatformFeedOptions`), offline fixtures/tests, and MCP JSON templates (`schemas/tiktok.json`, `youtube.json`, `threads.json`, `facebook.json`).

### Performance & Security
- **In-Page Runtime Cache & Memory Artifact Ring**: Added `window.__kite_rt` helper caching per isolated world (`evalRuntimeHelper` used by `Read`/`Extract`) and bounded in-memory artifact caching (32 entries / 16 MiB) for `resources/read`.
- **Hardening**: Enforced active `--toolset` filtering on `tools/call`, added recursive secret redaction across `extract` `Items`/`Shape` and `SchemaOrgResult`, and preserved `save_to`/`max_inline` `StructuredContent` envelopes.

## [0.1.3] - 2026-12-27

### Security & Reliability
- **Atomic exclusive writes**: `PathPolicy.WriteFile` with `AllowOverwrite=false` now opens the target directly with `O_CREATE|O_EXCL|O_WRONLY` (`0600`), eliminating the `Stat` -> `Rename` TOCTOU race.
- **Fail-closed redirect preflight**: `validateNavigationRedirects` now fails closed on DNS/network errors instead of returning `nil`.
- **Browser goroutine & lifecycle hardening**: Tracked async `captureBodyAsync`, `collectScreencastFrame`, and delayed `applyRoute` goroutines via `workerWG` + `lifeContext()`, and synchronized lazy `b.log` initialization in `recordDialogEvent`.

### Performance & Refactoring
- **Hot-path optimizations**: Replaced `reflect.DeepEqual` under `EventLog.mu` with `mergeNetworkEntry` change tracking, preallocated `diffReadLines` fallback slice, added bounded regex caches for extraction and JSON schema validation, and collapsed `PathPolicy.ReadFile` to a single `os.OpenRoot`.
- **Codebase organization**: Removed mirror state on `mcp.Server`, added O(1) `toolIndex` lookup, unified `checkNumericRange`, split `browser.go` / `events.go` / `read.go` / `extract.go` / `tools_observe.go` by responsibility, and merged `extract_pagination.go` + `security.go`.
- **Testing & Docs**: Added `testing.Short()` guards for fast unit runs (`go test -short -race ./...`), defaulted MCP test `OutputDir` to `t.TempDir()`, synced `README.md` / `FEATURES.md` / `CHANGELOG.md` (75 tools, `#72–#87` completed), and removed duplicate `docs/CHANGELOG.md`.

## [0.1.2] - 2026-12-26

### Added
- **Typed Error Taxonomy & Retry Hints (`#27`)**: `KiteError`, `ClassifyError`, and `StructuredContent` on MCP `toolError` with credential/path scrubbing.
- **Concurrency & Graceful Lifecycle (`#26`, `#43`, `#66`)**: Per-`Page` `opMu`, `PageForSession`/`PagesForSession` isolation, bounded `Fetch.requestPaused` worker pool, `Target.attachedToTarget` tracking, and graceful `Browser.Close()` draining.
- **Observe, Read & Actionability (`#25`, `#35`, `#36`, `#37`, `#45`, `#46`, `#63`, `#68`)**: Link fidelity (`alt`/title/`javascript:` neutralization), `read {with_refs: true}`, `grep` line/offset metadata & Shadow DOM support, `snapGen`/`ErrStaleRef`, distinct actionability errors/retry, `select_option` parity, and `ExpectOptions.HasValue` / `NetworkMatchOptions.SinceSeq`.
- **Network, Events & Web Vitals (`#28`, `#44`, `#53`–`#56`, `#59`, `#67`)**: Opt-in bounded response-body capture + `body_path`, network/console/WS filters & `clear`, `PerformanceObserver`-based `web_vitals` (`TTFB`, `FCP`, `LCP`, `CLS`, `INP`), bounded screencast/downloads, and atomic `EventLog` seq snapshots.
- **Proxy Auth Forwarder, Stealth & Profile Identity (`#29`, `#30`, `#38`, `#39`, `#47`, `#58`, `#61`, `#69`)**: Loopback HTTP/CONNECT + SOCKS5 forwarder (`socks5h` doctor support), isolated-world automation globals, auto-attached child session stealth propagation, `ProfileIdentity` wired at launch, `*bool` `DeviceOptions`, origin-scoped geolocation, and `ResetIdentity`.
- **MCP Protocol, Schema & QA (`#9`–`#23`, `#31`–`#32`, `#40`, `#48`, `#50`–`#51`, `#62`, `#70`–`#71`)**: 75 MCP tools, strict `inputSchema` validation (with JSON-string argument decoding), frame-scoped `evaluate`, per-session concurrency mutex, `gendocs -check`, `govulncheck`, and fuzz targets.

### Security
- **Dialog, Exec, Net & Uploads (`#33`, `#34`, `#65`)**: Deny-by-default one-shot dialog policy, env scrubbing, unified `RedactSecrets` across HAR/WS/observe/downloads, shared `0600` atomic writes, `0700` Lighthouse temp dirs, and hardened upload base / `ValidateExtraArgs`.
- **Proxy, SSRF & Path Confinement (`#41`, `#42`, `#49`, `#52`, `#64`)**: `os.Root`-confined profile/session paths, session caps, redirect SSRF validation, special-IP/trailing-dot SSRF checks, SOCKS5 `Proxy-Authorization` isolation, and RFC 9110 hop-by-hop header stripping.

## [0.1.1] - 2026-12-25
- Switched license to PolyForm Noncommercial 1.0.0.
- Added `@bizbox/kite-mcp` npm packaging with `optionalDependencies` across Windows, macOS, and Linux.
- Updated 11-language READMEs and agent quick-install scripts.

## [0.1.0] - 2026-12-24
- Initial Go browser automation core (`pkg/kite`) and MCP stdio server (`pkg/mcp`, `cmd/kite-mcp`).
- Native CDP WebSocket & pipe transports, compact DOM snapshot refs, markdown `read`/`grep`/`extract`, route mocking, performance traces, screencast/video, Lighthouse, and anti-detect defaults.
