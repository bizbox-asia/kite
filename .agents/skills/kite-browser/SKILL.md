---
name: kite-browser
description: >-
  Use Kite (`kite-mcp` 87-tool MCP server or `pkg/kite` Go SDK) for fast,
  low-token browser automation, structured data extraction, existing browser
  profile reuse, human-like mouse/typing actions, multi-step `run_flow`
  pipelines, and challenge diagnosis/handoff over direct CDP.
---

# Kite Browser Use Skill

Kite is a local-first Go browser automation and structured web extraction engine over direct Chrome DevTools Protocol (CDP). Prefer `kite-mcp` tools or `pkg/kite` over ad-hoc scraping scripts when interacting with live or JS-rendered pages.

---

## 1. Quick Start & Capabilities

1. **Check runtime posture first** (if limits/toolsets/policy are unknown):
   - Call `kite_capabilities` to inspect active `--toolset`, `--policy`, budget limits, and flags.
2. **Use existing installed browser profiles (Chrome, Edge, Brave, Chromium)** when you need existing logins/cookies:
   - List profiles: `session` with `{"action": "list_installed_profiles"}`
   - Open safely (cloned, works even while the main browser is open):
     `session` with `{"action": "open", "id": "work", "installed_browser": "chrome", "profile_directory": "Default", "clone_profile": true}`
   - Or CLI: `kite-mcp --installed-browser brave --profile-dir "Default" --clone-profile`

---

## 2. Core Agent Loop (Token-Efficient)

Follow this sequence to minimize roundtrips and context bloat:

1. **Navigate + Read/Extract in one call**:
   - `navigate` with `url`, optional `dismiss_consent: true`, and `return: "auto" | "read" | "extract" | "snapshot" | "metadata"`.
   - Use `max_chars` / `offset` / `save_to` when pages are large.
2. **Wait for SPA hydration**:
   - `wait` with `selector` + `min_count` or `has_jsonld: true`, and `fail_on_challenge: true` to fail fast (<2s) on CAPTCHA walls.
   - `wait_idle` when both network requests and DOM mutations must settle.
3. **Inspect & Locate**:
   - `snapshot` (`compact: true`) returns accessibility refs (`e1`, `e2`, ...).
   - `find` / `grep` (`over: "snapshot" | "read" | "content"`) search without re-dumping the whole DOM.
4. **Interact Deterministically**:
   - `act` (combines action + `expect` + compact diff), `click`, `fill`, `fill_form` (auto-matches by label/placeholder/aria-label/name), `select_option`, `act {action: "choose"}` (for ARIA comboboxes).
   - Stale refs auto-recover once by default (`auto_recover: true`).
   - For human-like motion: pass `human: true`, `human_profile: "natural" | "slow" | "careful"`, or `move_ms` (or launch with `--human-input --human-profile slow`), and use `human_pause` for reading dwells.
5. **Extract Structured Data**:
   - `extract`:
     - `mode: "auto"` (tables + metadata + pagination + suggested schemas + mapped fields)
     - `mode: "schema"` (`selector` + typed `fields`: `number`, `money`, `bool`, `date`, `url`, `json`, `when`, `expr`)
     - `mode: "schema_org"` (`schema_type`, `schema_map`)
     - `items_from` (`kind: "jsonld" | "embedded_json" | "network_json"`, `path`) for SPA JSON arrays
     - `pagination` (`rel_next`, `next_selector`, `checkpoint`, `stream_to`) or `urls` for multi-URL extraction
     - `output_schema` + `strict_schema` for validation; `format: "json" | "compact" | "csv" | "jsonl"` + `save_to`
   - `scroll_collect` for infinite-scroll / virtualized feeds.
   - `watch_extract` to diff against a saved baseline (`added`, `removed`, `changed`).
   - `download_assets` for bulk image/PDF downloads through SSRF + `PathPolicy` + SHA-256 dedupe.

---

## 3. Multi-Step Pipelines (`run_flow` & `batch`)

- Use `run_flow` to chain steps in one call with:
  - Piping: `{{steps.0.items.0.title}}`, `{{steps.last.text}}`
  - Per-step `retry: {max, backoff_ms, on_codes}` and `on_error` fallback steps
  - Conditional branching: `if` / `then` / `else` over `diagnose`, `extract`, or URL state
  - **Pre-flight check**: run `run_flow` or `batch` with `dry_run: true` first to catch arg typos, unresolved `{{...}}` refs, or policy denials before launching a browser.

---

## 4. Errors, Diagnosis & Human Handoff

- Every error returns structured `code`, `retryable`, `hint`, and `next_actions`. Follow `next_actions` instead of guessing.
- If a page looks stuck or unexpected, call `diagnose` to classify `login`, `mfa`, `consent`, `paywall`, `challenge`, `rate_limited`, `404`, `5xx`, `form_errors`, or `success`.
- When `check_challenge` or `diagnose` reports `challenge_required` / `human_handoff_required`:
  - Never attempt to solve or bypass CAPTCHAs/anti-bot gates.
  - In headful mode, call `handoff` with `resume_on` (`url_glob`, `selector_gone`, `text`, `js`) so the user can complete verification in the visible browser and resume cleanly.

---

## 5. Security Defaults

- Loopback/private network targets are blocked by default (pass `--allow-private-net` only for local dev/test servers).
- File reads/writes are confined to `--output-dir` (`PathPolicy`); uploads are confined to `--upload-root`.
- Passwords, tokens, and cookies are redacted by default unless `--include-secrets` is set.
- Reference full schemas in `docs/TOOLS.md` and profile setup in `docs/EXISTING_PROFILES.md`.
