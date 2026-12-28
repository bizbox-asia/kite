# Kite Roadmap: Next 20 Features (v2 — Human Action, Agent Flow & Extraction)

Status: **agreed** (2026-12-28). Separate from Wave 3 (`#113`–`#115`).

Portfolio balance:
- **6 Human Action & Slow Mouse** (`#116`–`#121`)
- **2 Stealth & Behavioral Coherence** (`#122`–`#123`)
- **7 Agent Flow & Smart Form** (`#124`–`#130`)
- **5 Extract, Follow & Watch** (`#131`–`#135`)

## Default Behavior for Human Action & Slow Mouse

- **Fast by default**: Standard `click`, `hover`, `drag`, `scroll`, `type`, `fill`, and `act` stay instant when `--human-input` is off and no per-call override is passed.
- **Flexible activation**: Enable globally via `--human-input` / `--human-profile <natural|slow|careful>` or per-call via `human: true`, `human_profile`, and `move_ms`.
- **Default speed presets** (when enabled):
  - `natural` (default): ~250–650 ms (Fitts's law distance + target size)
  - `slow`: ~600–1400 ms
  - `careful`: ~1000–2200 ms (with slight overshoot + pre-click dwell)

---

## Wave 1 — Human Action & Slow Mouse

1. **[#116](https://github.com/bizbox-asia/kite/issues/116) Slow Bezier mouse glide with Fitts's law, overshoot, and dwell** (`pkg/kite`, `pkg/mcp`)
   - Cubic Bezier pointer trajectories, Fitts's law duration, sub-pixel jitter, optional overshoot + settle, and pre-click hover dwell.
2. **[#117](https://github.com/bizbox-asia/kite/issues/117) Human press-hold and click cadence** (`pkg/kite`)
   - Realistic `pre_click_dwell_ms` and `mousePressed` → `hold_ms` → `mouseReleased` duration in human mode.
3. **[#118](https://github.com/bizbox-asia/kite/issues/118) Curved human drag and slider motion** (`pkg/kite`, `pkg/mcp`)
   - Curved eased drag path with `grab_dwell` after `mousePressed` and `release_dwell` before `mouseReleased`.
4. **[#119](https://github.com/bizbox-asia/kite/issues/119) Smooth inertial mouse wheel scrolling** (`pkg/kite`, `pkg/mcp`)
   - Multi-pulse decelerating `mouseWheel` bursts with jittered inter-pulse delays.
5. **[#120](https://github.com/bizbox-asia/kite/issues/120) Human typing cadence, profiles, and optional typo correction** (`pkg/kite`, `pkg/mcp`)
   - Digraph/word-boundary pacing and opt-in `typo_rate` with `Backspace` self-correction.
6. **[#121](https://github.com/bizbox-asia/kite/issues/121) Idle reading dwell and pointer micro-drift** (`pkg/kite`, `pkg/mcp`)
   - `human_pause` / `read_dwell` action with optional subtle viewport micro-drift between `run_flow` steps.

---

## Wave 2 — Stealth & Core Agent Flow

7. **[#122](https://github.com/bizbox-asia/kite/issues/122) Deterministic per-session fingerprint and locale/timezone coherence** (`pkg/kite`)
   - Session-seeded Canvas/WebGL/Audio/ClientRects noise aligned with `locale`, `timezone`, `Intl`, `Accept-Language`, and `navigator.languages`.
8. **[#123](https://github.com/bizbox-asia/kite/issues/123) Behavioral telemetry and trust probe** (`pkg/kite`, `pkg/mcp`)
   - `behavior_probe` / `fingerprint_report` extension checking `isTrusted`, `movementX/Y` variance, and key/mouse timing entropy.
9. **[#124](https://github.com/bizbox-asia/kite/issues/124) Per-step retry policy and `on_error` fallback branches in `run_flow`** (`pkg/mcp`)
   - Step-level `retry: {max, backoff_ms, on_codes}` plus `on_error` fallback steps.
10. **[#125](https://github.com/bizbox-asia/kite/issues/125) Conditional `if`/`else` branching in `run_flow`** (`pkg/mcp`)
    - Declarative predicates (`equals`, `contains`, `exists`, `state_in`) over prior `diagnose`/`extract`/URL state, statically validated in `dry_run`.
11. **[#126](https://github.com/bizbox-asia/kite/issues/126) Smart form filler with label/aria matching and validation readback** (`pkg/mcp`)
    - `fill_form` matching `label`, `placeholder`, `aria-label`, and `name`, with `{filled, unmatched, validation_errors}` output.
12. **[#127](https://github.com/bizbox-asia/kite/issues/127) Consent and cookie banner auto-dismiss** (`pkg/kite`, `pkg/mcp`)
    - `dismiss_consent` tool and optional auto-dismiss mode preferring reject/necessary-only controls.

---

## Wave 3 — Reliability, Scale & Extraction Pipelines

13. **[#128](https://github.com/bizbox-asia/kite/issues/128) DOM and network settle wait (`wait_idle`)** (`pkg/kite`, `pkg/mcp`)
    - Combined inflight network quiet and `__kite_mut` DOM quiet window.
14. **[#129](https://github.com/bizbox-asia/kite/issues/129) Session budget and token guardrails** (`pkg/mcp`)
    - Per-session `max_calls`, `max_bytes_out`, and `max_wall_ms` caps enforced before dispatch (`budget_exceeded`).
15. **[#130](https://github.com/bizbox-asia/kite/issues/130) Multi-tab parallel worker pool** (`pkg/mcp`)
    - Bounded `parallel_tabs` worker pool with per-task error isolation and SSRF policy enforcement.
16. **[#131](https://github.com/bizbox-asia/kite/issues/131) Infinite scroll and virtualized list collector (`scroll_collect`)** (`pkg/kite`, `pkg/mcp`)
    - Incremental scroll + extract + dedupe stopping on end-of-feed, repeat, or `max_items`.
17. **[#132](https://github.com/bizbox-asia/kite/issues/132) Detail-page enrichment via `follow`** (`pkg/kite`, `pkg/mcp`)
    - Concurrent detail-URL fetch and field merge with per-item error isolation and SSRF protection.

---

## Wave 4 — Diffing, Assets & Computed Transforms

18. **[#133](https://github.com/bizbox-asia/kite/issues/133) Baseline diff and `watch_extract`** (`pkg/kite`, `pkg/mcp`)
    - Compare extracted items against a `PathPolicy`-confined baseline and emit `added`, `removed`, and `changed`.
19. **[#134](https://github.com/bizbox-asia/kite/issues/134) Bulk media and asset downloader with SSRF and `PathPolicy`** (`pkg/kite`, `pkg/mcp`)
    - `download_assets` with SSRF validation, `PathPolicy` confinement, size limits, and SHA-256 deduplication.
20. **[#135](https://github.com/bizbox-asia/kite/issues/135) Safe `expr` mini-DSL for computed field transforms** (`pkg/kite`)
    - Safe declarative expressions (`concat`, `split`, `math`, `fallback`, `regex_replace`) with strict validation and no arbitrary `eval`.
