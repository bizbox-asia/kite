# Kite Roadmap

> [English](ROADMAP.md) | [Tiếng Việt](ROADMAP.vi.md)

This document tracks Kite's shipped milestones and active feature roadmap across `pkg/kite`, `pkg/mcp`, and `cmd/kite-mcp`.

---

## Shipped & In-Progress Baseline

- **`v0.1.2`–`v0.1.3` (Hardening & Reliability)**: Typed error taxonomy, per-page concurrency isolation, proxy auth forwarder, SSRF/redirect preflight, secret redaction, atomic `0600` writes, and MCP protocol/schema validation (`#9`–`#79`).
- **`v0.1.4` (Structured Data & Dynamic Mapping)**: Typed field DSL, metadata harvesting (`JSON-LD`, `OpenGraph`, `Microdata`), `Schema.org` graph & `BindMap[T]`, `AutoExtract`, single-roundtrip `ReadStructured`, pagination, CSV/JSONL export, `--toolset`, `run_flow`, and MCP prompts (`#80`–`#87`).
- **`v0.1.5` (Agent Recovery, Governance & Pipelines)**: Structured `next_actions` in errors, `diagnose` classifier, Vietnamese challenge `wait`, stale-ref auto-recovery, `handoff`, `items_from`, unified `outputSchema`/`structuredContent`, `--policy`, `--audit-log`, route overrides, subresource/WebSocket SSRF hardening, and `kite_capabilities` (`#96`–`#112`).
- **Open Wave 3 Carryover (`#113`–`#115`)**:
  - [ ] Checkpointed streaming crawl ([#113](https://github.com/bizbox-asia/kite/issues/113))
  - [ ] Multi-URL extraction with per-URL error isolation ([#114](https://github.com/bizbox-asia/kite/issues/114))
  - [ ] `act {action:"choose"}` for ARIA comboboxes ([#115](https://github.com/bizbox-asia/kite/issues/115))

---

## Active Roadmap (`#116`–`#135`)

### Human Action Default Contract
- **Fast by default**: Standard `click`, `hover`, `drag`, `scroll`, `type`, `fill`, and `act` remain instant unless `--human-input` is set or a per-call override (`human: true`, `human_profile`, `move_ms`) is provided.
- **Presets**: `natural` (~250–650 ms, default when enabled), `slow` (~600–1400 ms), `careful` (~1000–2200 ms with overshoot and pre-click dwell).

### Wave 1 — Human Action & Slow Mouse
- [ ] **Slow Bezier mouse glide, overshoot & dwell** (`pkg/kite`, `pkg/mcp`) — Fitts's-law cubic Bezier trajectories, sub-pixel jitter, optional overshoot/settle, and `--human-profile` / per-call overrides ([#116](https://github.com/bizbox-asia/kite/issues/116))
- [ ] **Human press-hold & click cadence** (`pkg/kite`) — Pre-click hover pause (`pre_click_dwell_ms`) and natural `mousePressed` → `mouseReleased` hold duration ([#117](https://github.com/bizbox-asia/kite/issues/117))
- [ ] **Curved human drag & slider motion** (`pkg/kite`, `pkg/mcp`) — Curved eased drag path with `grab_dwell` and `release_dwell` ([#118](https://github.com/bizbox-asia/kite/issues/118))
- [ ] **Smooth inertial mouse wheel scrolling** (`pkg/kite`, `pkg/mcp`) — Multi-pulse decelerating `mouseWheel` bursts with jittered delays ([#119](https://github.com/bizbox-asia/kite/issues/119))
- [ ] **Human typing cadence & optional typo correction** (`pkg/kite`, `pkg/mcp`) — Digraph/word-boundary pacing and opt-in `typo_rate` with `Backspace` correction ([#120](https://github.com/bizbox-asia/kite/issues/120))
- [ ] **Idle reading dwell & pointer micro-drift** (`pkg/kite`, `pkg/mcp`) — `human_pause` / `read_dwell` with optional bounded viewport pointer drift ([#121](https://github.com/bizbox-asia/kite/issues/121))

### Wave 2 — Stealth & Core Agent Flow
- [ ] **Deterministic per-session fingerprint & locale/timezone coherence** (`pkg/kite`) — Session-seeded Canvas/WebGL/Audio/ClientRects noise aligned with `locale`, `timezone`, `Intl`, and `Accept-Language` ([#122](https://github.com/bizbox-asia/kite/issues/122))
- [ ] **Behavioral telemetry & trust probe** (`pkg/kite`, `pkg/mcp`) — `behavior_probe` inspecting `isTrusted`, `movementX/Y` variance, and input timing entropy ([#123](https://github.com/bizbox-asia/kite/issues/123))
- [ ] **Per-step retry policy & `on_error` fallback in `run_flow`** (`pkg/mcp`) — Step-level `retry: {max, backoff_ms, on_codes}` and fallback steps ([#124](https://github.com/bizbox-asia/kite/issues/124))
- [ ] **Conditional `if`/`else` branching in `run_flow`** (`pkg/mcp`) — Declarative predicates over `diagnose`, `extract`, or URL state, validated in `dry_run` ([#125](https://github.com/bizbox-asia/kite/issues/125))
- [ ] **Smart form filler (`fill_form`)** (`pkg/mcp`) — Match controls by `label`, `placeholder`, `aria-label`, and `name`, with validation error readback ([#126](https://github.com/bizbox-asia/kite/issues/126))
- [ ] **Consent & cookie banner auto-dismiss** (`pkg/kite`, `pkg/mcp`) — `dismiss_consent` and optional auto-dismiss preferring reject/necessary-only controls ([#127](https://github.com/bizbox-asia/kite/issues/127))

### Wave 3 — Reliability, Scale & Extraction Pipelines
- [ ] **DOM & network settle wait (`wait_idle`)** (`pkg/kite`, `pkg/mcp`) — Combined inflight network quiet and `__kite_mut` DOM quiet window ([#128](https://github.com/bizbox-asia/kite/issues/128))
- [ ] **Session budget & token guardrails** (`pkg/mcp`) — Per-session `max_calls`, `max_bytes_out`, and `max_wall_ms` enforced before dispatch ([#129](https://github.com/bizbox-asia/kite/issues/129))
- [ ] **Multi-tab parallel worker pool** (`pkg/mcp`) — Bounded `parallel_tabs` execution with per-task error isolation and SSRF enforcement ([#130](https://github.com/bizbox-asia/kite/issues/130))
- [ ] **Infinite scroll & virtualized list collector (`scroll_collect`)** (`pkg/kite`, `pkg/mcp`) — Incremental scroll, extract, and deduplication until end-of-feed ([#131](https://github.com/bizbox-asia/kite/issues/131))
- [ ] **Detail-page enrichment via `follow`** (`pkg/kite`, `pkg/mcp`) — Concurrent detail-URL fetching and field merging per item ([#132](https://github.com/bizbox-asia/kite/issues/132))

### Wave 4 — Diffing, Assets & Computed Transforms
- [ ] **Baseline diff & `watch_extract`** (`pkg/kite`, `pkg/mcp`) — Compare extracted items against a `PathPolicy`-confined baseline (`added`, `removed`, `changed`) ([#133](https://github.com/bizbox-asia/kite/issues/133))
- [ ] **Bulk media & asset downloader (`download_assets`)** (`pkg/kite`, `pkg/mcp`) — SSRF-checked, `PathPolicy`-confined downloads with SHA-256 deduplication ([#134](https://github.com/bizbox-asia/kite/issues/134))
- [ ] **Safe `expr` mini-DSL for computed field transforms** (`pkg/kite`) — Declarative `concat`, `split`, `math`, `fallback`, and `regex_replace` without arbitrary JS `eval` ([#135](https://github.com/bizbox-asia/kite/issues/135))

---

## Architecture Decisions

- [`.decisions/D-001-kite-next-20-features.md`](../.decisions/D-001-kite-next-20-features.md)
- [`.decisions/D-002-crash-recovery-already-shipped.md`](../.decisions/D-002-crash-recovery-already-shipped.md)
- [`.decisions/D-003-defer-frame-parity-http-transport-protocol-upgrade.md`](../.decisions/D-003-defer-frame-parity-http-transport-protocol-upgrade.md)
