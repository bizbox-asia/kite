<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite: Go Browser Automation & 87-Tool MCP Server" width="760" />

# Kite — Fast Go Browser Automation & 87-Tool MCP Server (CDP)

**Zero-Node.js Chrome DevTools Protocol (CDP) browser automation library and 87-Tool Model Context Protocol (MCP) server in pure Go.** Built for AI coding agents (**Claude Code, Cursor, Codex CLI, OpenCode, Antigravity**), stealth web scraping, Schema.org structured data extraction, and high-throughput end-to-end testing — **3.99× faster** end-to-end and **37.30× faster** page extraction than Rust/Node.js alternatives.

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-87_tools-8A2BE2?style=flat)](#mcp-tools-overview) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#requirements) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#requirements) [![Schema.org](https://img.shields.io/badge/Extraction-Schema.org_%2B_JSON--LD-10B981?style=flat)](#examples)

[Why Kite](#why-kite) · [Benchmarks](#benchmarks) · [Examples](#examples) · [Capabilities](#core-capabilities) · [Quick Start](#quick-start) · [Doctor](#doctor) · [MCP Setup](#mcp-client-setup) · [Go SDK](#go-sdk) · [87 MCP Tools](#mcp-tools-overview)

**English** · [Tiếng Việt](docs/vi/README.md) · [简体中文](docs/zh-CN/README.md) · [日本語](docs/ja/README.md) · [한국어](docs/ko/README.md) · [Bahasa Indonesia](docs/id/README.md) · [Español](docs/es/README.md) · [Français](docs/fr/README.md) · [Deutsch](docs/de/README.md) · [Português](docs/pt-BR/README.md) · [Русский](docs/ru/README.md)

</div>

---

## Why Kite?

Kite is a single static Go binary that speaks WebSocket or Pipe CDP directly to Chromium:

- **Stealth defaults**: CDP `Runtime` domain is disabled by default (avoiding `Runtime.enable` leaks), with coherent UA-CH/`navigator.platform` metadata, WebRTC proxy leak policy, `kite-profile.json` identity binding, deterministic per-session/profile-seed Canvas/WebGL/Audio/ClientRects noise, locale/timezone/Accept-Language alignment, `behavior_probe` input-trust/cadence telemetry, and optional `--human-input` pointer/typing curves.
- **Performance**: 3.99× faster end-to-end (37.30× faster page `read`) than BrowserOS neo (Rust) on live pages, using Go-side snapshot caching and batched CDP evaluation (`EvalBatch`).
- **DOM-signal settle**: Tracks in-page mutation counters instead of fixed sleeps, paired with single-call `act` (action, settle, verify, diff).
- **Token-budget output**: Paginated `read` and `snapshot`, visibility pruning, and 87 annotated MCP tools sharing one Go core.
- **Minimal dependencies**: Single external dependency (`gorilla/websocket`), `os.Root` path confinement, and non-destructive attach mode.

---

## Benchmarks

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Kite Architecture & Performance Benchmarks" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust): Real-World MCP Benchmark

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Benchmark" width="760" />

</div>

Across **15 live GitHub repositories** (30 steps: `navigate`/`goto` + full-page `read`, 1 pass, 0 errors on both engines) on a single reused tab, Kite (Go) outperforms BrowserOS neo (Rust) on every stage: 2.88× faster navigation, 37.30× faster extraction (45 ms median vs 1,642 ms), and 3.99× faster end-to-end:

| Metric | Kite (Go) | BrowserOS neo (Rust) | Delta |
| :--- | ---: | ---: | :--- |
| **Full-Page Read (15 pages total)** | **797 ms** | 29,728 ms | **37.30× faster** |
| **Avg Read / page** | **53.1 ms** (median 45 ms) | 1,981.9 ms (median 1,642 ms) | **37.30× faster** |
| **Nav / Goto (15 pages total)** | **23,911 ms** | 68,897 ms | **2.88× faster** |
| **End-to-End Total (30 steps)** | **24.72 s** | 98.63 s | **3.99× faster** |
| **Avg Total / page** | **1.65 s** (median 1.48 s) | 6.58 s (median 6.51 s) | **3.99× faster** |

*Methodology note: Both engines reused 1 single tab (`navigate`/`goto` + `read`) across the exact same 15 URLs; single-pass snapshot on live internet.*

<div align="center">

<img src="docs/assets/kite-vs-browseros-full.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Full Benchmark Table" width="760" />

</div>

### Microbenchmarks & Obstacle Course

Measured on Windows 10 (2× Intel Xeon E5-2697 v2, 24 cores / 48 logical), Go 1.27.5, headless Chrome 159.0.8154.113, local `httptest` fixtures. Lower is better. Full methodology, hardware details, and reproduction commands are in [`docs/BENCHMARK.md`](docs/BENCHMARK.md).

| Operation | Kite | Baseline / Comparison | Speedup |
| :--- | ---: | ---: | ---: |
| `GetAttribute` (cache hit) | **64.58 ns** | Live CDP: 609.23 µs | **9,434×** |
| `EvalBatch` (n=1000, 1 roundtrip) | **7.41 ms** | 1,000 sequential `Eval`: 520.92 ms | **70.31×** |
| `Find` (snapshot cache) | **9.0 µs** | - | - |
| `Grep` (snapshot cache) | **9.5 µs** | Content grep: 0.95 ms | - |
| `Snapshot` (500 links) | **14.09 ms** | `AXTree` (500 links): 199.70 ms | **14.17×** |
| `Read` (longread / 500 links) | **1.39 ms** / **8.08 ms** | - | - |
| `Navigate` (default settle vs no-settle) | **190.89 ms** | No-settle: 102.43 ms | - |
| MCP `ping` (JSON-RPC stdio) | **29.6 µs** | - | - |
| 33-stage obstacle course (median) | **136.1 ms** (32.3 ms no-settle) | Playwright settle: 153.9 ms | **1.13×** |

---

## Core Capabilities

> See **[FEATURES.md](FEATURES.md)** for the full feature breakdown and active roadmap (`#72–#87`).

- **Page Understanding & Extraction**: compact accessibility snapshots, LLM-ready Markdown `read` (`offset`, `max_chars`, `max_inline`, `save_to`), visibility pruning, keyword `grep`, and HTML table/selector `extract`.
- **Actionability & composable waits**: occlusion hit-testing (`pointer-events`/`inert`) before clicks; AND-composed `wait` (`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, custom JS).
- **Iframes, Shadow DOM & route mocking**: stable refs across Shadow DOM and frame trees (`snapshot {frame}`); non-blocking glob `route` (`fulfill`/`abort`/`continue`, `delay_ms`).
- **Telemetry, audits & media**: O(1) network/console ring buffer (`postData`, timing, redirects), CDP tracing, heap snapshots, Lighthouse, PDF, and `ffmpeg` MP4 screencasts.
- **Hardened by default**: `os.Root` path confinement (`0600`/`0700`), `[redacted]` password masking, upload guardrails, and non-destructive attach mode.

---

## Requirements

- **Go 1.27.5+** (see [`go.mod`](go.mod))
- A Chromium-based browser: **Chrome**, **Brave**, **Edge**, or **Chromium** (auto-detected, or set `KITE_BROWSER`)
- Optional: `lighthouse` (for `lighthouse_audit`), `ffmpeg` (for `screencast_stop` with `video: true`; configurable via `KITE_FFMPEG` and `KITE_FFMPEG_ENCODER`)

---

## Quick Start

### One-Line Install (Recommended)

**Via npm / npx (no Go required):**

```bash
npx -y @bizbox/kite-mcp doctor
# or install globally:
npm install -g @bizbox/kite-mcp
```

**Linux / macOS (standalone binary):**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell standalone binary):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

### Quick Setup for AI Agents

Register `kite` directly via CLI (uses `npx -y @bizbox/kite-mcp`, no Go required):

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

Or paste this prompt into **Claude Code, Cursor, OpenCode, Codex, or Antigravity** to let the agent install and verify Kite automatically:

```text
Run `npx -y @bizbox/kite-mcp doctor --json` to verify browser/profile health, and add `kite` (`npx -y @bizbox/kite-mcp --headless`) to my MCP client configuration.
```

### Install with Go / Build from Source

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

Or build from source:

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

Or build with the cross-platform `Makefile` (Linux, macOS, Windows: GNU make):

```bash
make build                # host binary -> bin/kite-mcp(.exe)
make build-gendocs       # host docs generator -> bin/gendocs(.exe)
make cross                # all platforms -> dist/<os>-<arch>/kite-mcp(.exe)
make cross-linux-amd64   # one platform, e.g. linux/amd64
make help                 # all targets
```

`make cross` builds `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`, `windows/arm64` with `CGO_ENABLED=0` and `-trimpath`. Override the matrix with `PLATFORMS`, e.g. `make cross PLATFORMS="linux/amd64 windows/amd64"`.

Smoke-test the JSON-RPC stdio server:

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Examples

<div align="center">

<img src="docs/assets/kite-examples.jpg" alt="Kite Examples: Schema.org & Metadata-First Extraction for Social Listing (10 platforms), E-Commerce (6 platforms), and GitHub Trending" width="760" />

</div>

Runnable Go SDK examples demonstrating **Schema.org + JSON-LD + OpenGraph metadata-first extraction**, dynamic `BindMap` struct mapping, and resilient CSS/DOM fallback across real-world sites:

- **[Social Listing](examples/social-listing)** (`10 platforms`): TikTok, YouTube, X (Twitter), Instagram, Douyin, REDnote (Xiaohongshu), Douyu, Baidu Tieba, Threads, Facebook.
- **[E-Commerce Listing](examples/ecommerce-listing)** (`6 platforms`): Amazon, Shopee, Lazada, Taobao, 1688, Rakuten (`Offer` / `Product` / `AggregateRating` normalization).
- **[GitHub Trending](examples/github-trending)**: Trending repositories, stars, languages, and developers.
- **[Book Info](examples/book-info)**, **[Movie Info](examples/movie-info)**, and **[News Extraction](examples/news)**: Minimal Go SDK extraction starters.

Browse all guides, JSON schema templates, and verified outputs in **[`examples/README.md`](examples/README.md)** ([Tiếng Việt](examples/README.vi.md)).

---

## Doctor

`kite-mcp doctor` checks the local environment against the same browser/profile configuration used by the server and auto-fixes safe problems before you start it:

```bash
kite-mcp doctor                       # check + auto-fix (default)
kite-mcp doctor --json               # machine-readable report
kite-mcp doctor --fix=false          # report only, no changes
kite-mcp doctor --strict             # exit non-zero when warnings remain
kite-mcp doctor --user-data-dir ./profiles/shop --timezone Asia/Ho_Chi_Minh --locale vi-VN
kite-mcp doctor --cdp ws://127.0.0.1:9222/devtools/browser/<id>
kite-mcp doctor --bin /path/to/chrome --proxy socks5://127.0.0.1:1080 --pipe
kite-mcp doctor --output-dir ./tmp --upload-root ./uploads
```

Checks:
- Chromium-family browser discovery (`--bin`, `KITE_BROWSER`, then auto-detect). In attach mode (`--cdp`) the local browser binary check is skipped and `--bin` is reported as ignored.
- Optional CDP endpoint reachability (`--cdp ws://...`).
- Browser configuration flags: `--proxy` (`http`/`https`/`socks4`/`socks5` URL), `--timezone` (IANA name), `--locale`, `--accept-language`, `--user-agent`, `--extra-args`, `--pipe`.
- Output root (`--output-dir`, default `<cwd>/tmp/`) and upload roots (`--upload-root`, default `<cwd>/uploads`).
- Persistent profile (`--user-data-dir`): validates `kite-profile.json`, repairs missing metadata, backs up corrupt/invalid files to `kite-profile.json.corrupt-<timestamp>` and writes a fresh identity, removes leftover `.kite-profile-*.tmp` files, and applies the same fail-closed conflict check as `Launch` against `--proxy`, `--timezone`, `--locale`, `--user-agent` (conflicts are reported as errors and never overwritten). When a profile is missing and identity flags are provided, the new `kite-profile.json` is created from those flags.
- Stale `kite-profile-*` temporary browser profiles under the OS temp directory (older than `--stale-profile-age`, default `24h`, and not answering on their DevTools port).
- Optional tools: `lighthouse` (`KITE_LIGHTHOUSE`) and `ffmpeg` (`KITE_FFMPEG`).
- Headless smoke test: launches a browser with the configured browser/profile flags (`--proxy`, `--timezone`, `--locale`, `--user-agent`, `--extra-args`, `--pipe`), opens a tab, evaluates `1 + 1`; if that fails without sandbox flags it retries once with `--no-sandbox` as a diagnostic hint (`--smoke=false` to skip).

Safe auto-fixes (`--fix`, default `true`): create missing output/upload/profile directories with mode `0700`, tighten output/upload directories wider than `0700` and profile files wider than `0600` on Unix, repair or replace profile JSON, and remove stale `kite-profile-*` temp profiles. Exit code: `0` when no errors remain, `1` when errors remain (or warnings with `--strict`), `2` on invalid usage.

| Doctor flag | Default | Purpose |
| :--- | :--- | :--- |
| `--fix` | `true` | Apply safe automatic fixes |
| `--json` | `false` | Print the report as JSON |
| `--strict` | `false` | Exit non-zero when warnings remain |
| `--output-dir` | `<cwd>/tmp/` | Output root to check |
| `--upload-root` | `<cwd>/uploads/` | Upload root to check (repeatable or comma-separated) |
| `--user-data-dir` | `""` | Persistent browser profile directory to validate/repair |
| `--bin` | `""` | Browser executable to check (default: auto-detect) |
| `--cdp` | `""` | DevTools endpoint to check (attach mode): `ws://` URL or `http://`/`https://` for `/json/version` discovery |
| `--no-sandbox` | `false` | Pass `--no-sandbox` to the smoke-test browser |
| `--pipe` | `false` | Use CDP pipe transport for the smoke-test browser |
| `--proxy` | `""` | Browser proxy URL to validate and conflict-check |
| `--timezone` | `""` | IANA time zone to validate and conflict-check |
| `--locale` | `""` | Browser locale to validate and conflict-check |
| `--accept-language` | `""` | Accept-Language value to validate and conflict-check |
| `--user-agent` | `""` | User-Agent override to validate and conflict-check |
| `--extra-args` | `""` | Comma-separated extra browser flags for the smoke test |
| `--smoke` | `true` | Launch a headless browser and evaluate `1 + 1` |
| `--timeout` | `30s` | Timeout for browser/CDP checks |
| `--stale-profile-age` | `24h` | Minimum age before an unused `kite-profile-*` temp dir is removed |

---

## MCP Client Setup

`kite-mcp` speaks JSON-RPC 2.0 over `stdin`/`stdout` (all diagnostics go to `stderr`).

<details open>
<summary><strong>Claude Desktop</strong></summary>

```json
{
  "mcpServers": {
    "kite": {
      "command": "npx",
      "args": ["-y", "@bizbox/kite-mcp", "--headless"]
    }
  }
}
```

</details>

<details>
<summary><strong>Cursor</strong></summary>

```json
{
  "mcpServers": {
    "kite": {
      "command": "npx",
      "args": ["-y", "@bizbox/kite-mcp", "--headless", "--runtime-events"]
    }
  }
}
```

</details>

<details>
<summary><strong>Codex CLI</strong></summary>

```toml
[mcp_servers.kite]
command = "npx"
args = ["-y", "@bizbox/kite-mcp", "--headless"]
```

</details>

<details>
<summary><strong>OpenCode</strong></summary>

```json
{
  "mcp": {
    "kite": {
      "type": "local",
      "command": ["npx", "-y", "@bizbox/kite-mcp", "--headless"]
    }
  }
}
```

</details>

---

## Go SDK

Use `github.com/bizbox-asia/kite/pkg/kite` directly in Go applications:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func main() {
	ctx := context.Background()
	b, err := kite.Launch(ctx, kite.WithHeadless(true), kite.WithNoSandbox(true))
	if err != nil {
		log.Fatal(err)
	}
	defer b.Close()

	p, err := b.Page(ctx, "https://example.com")
	if err != nil {
		log.Fatal(err)
	}

	title, err := p.Eval(ctx, "document.title")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Title:", title.String())

	snap, err := p.Snapshot(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(snap.String())
}
```

Attach to an already-running browser without disturbing existing user tabs:

```go
b, err := kite.Connect(ctx, "ws://127.0.0.1:9222/devtools/browser/<id>")
```

In attach mode, Kite never adopts or closes pre-existing user tabs; `close_browser` detaches cleanly and leaves the browser running.

Challenge handling is detect-and-handoff by default. Opting in to auto-bypass requires `WithAutoBypass(true)` and a `BypassStrategy` (the built-in `ClickCheckboxBypass` is used when no strategy is registered):

```go
b, err := kite.Launch(ctx,
	kite.WithHeadless(true),
	kite.WithAutoBypass(true),                           // explicit opt-in; default false
	kite.WithBypassStrategy(kite.ClickCheckboxBypass{}), // optional: built-in default when omitted
	kite.WithBypassTimeout(5*time.Second),              // strict per-attempt timeout
	kite.WithBypassMaxAttempts(1),                      // bounded retries (max 3)
)

p, err := b.Page(ctx, "https://example.com")
rep, err := p.HandleChallenge(ctx)
fmt.Printf("detected=%v provider=%s bypass=%s handoff=%v\n",
	rep.Detected, rep.Provider, rep.BypassStatus, rep.HumanHandoffRequired)
```

`DetectChallenge` always remains pure detection (never bypasses). `HandleChallenge` without opt-in returns `bypass_attempted=false`, `bypass_status="not_attempted"`, `human_handoff_required=true` and performs zero clicks, navigations, or solver calls. Detection treats a CAPTCHA widget whose response token (`cf-turnstile-response`, `g-recaptcha-response`, `h-captcha-response`) is already populated as solved, not as an active challenge. A strategy that returns `nil` is still verified by re-detecting the page (challenge markers gone or response token populated); if the challenge remains, the attempt is reported as failed with `human_handoff_required=true`.

---

## MCP Tools Overview

Kite exposes **87 tools** with full JSON schemas and MCP annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`). See [`docs/TOOLS.md`](docs/TOOLS.md) for the complete reference.

| Category | Tools |
| :--- | :--- |
| **Navigation & Tabs** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize`, `parallel_tabs` |
| **Observation & Extraction** | `snapshot`, `read`, `extract`, `scroll_collect`, `watch_extract`, `download_assets`, `find`, `grep`, `evaluate`, `evaluate_batch`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages`, `observe` |
| **Interaction, Flow & Forms** | `click`, `fill`, `fill_form`, `type`, `act`, `batch`, `run_flow`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `human_pause`, `dismiss_consent`, `handle_dialog`, `upload_file`, `drop`, `clipboard` |
| **Waiting, Diagnosis & Handoff** | `wait`, `wait_idle`, `expect`, `diagnose`, `check_challenge`, `handoff`, `kite_capabilities` |
| **Storage & State** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **Network, Downloads & Performance** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `export_har`, `downloads`, `performance_metrics`, `web_vitals`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **Media & Capture** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **Emulation, Sessions & Profiles** | `emulate`, `permissions`, `session`, `profile_create`, `profile_show`, `profile_export`, `profile_list`, `fingerprint_report`, `behavior_probe` |

`check_challenge` reports whether the current page is a CAPTCHA/anti-bot challenge (Cloudflare Turnstile, reCAPTCHA, hCaptcha, DataDome, PerimeterX, Cloudflare block, HTTP 403) and whether `human_handoff_required` is true. `navigate` and `act` also return `structuredContent.human_handoff_required` + `structuredContent.challenge` (and append `[human_handoff_required: provider (reason)]` to the text). `navigate`, `act`, and `check_challenge` expose the bypass outcome (`bypass_attempted`, `bypass_status`, `bypass_provider`, `bypass_attempts`, `bypass_latency_ms`, `bypass_error`) both at the top level of their `structuredContent` and inside the `challenge` object.

By default Kite **never auto-bypasses** challenges: `bypass_attempted=false`, `bypass_status="not_attempted"`, `human_handoff_required=true`, with zero clicks, navigation, or solver calls. Passing `--auto-bypass` (issue [#24](https://github.com/bizbox-asia/kite/issues/24)) opts in: Kite runs a registered `BypassStrategy`, defaulting to the built-in `click-checkbox` strategy for Turnstile/hCaptcha/reCAPTCHA when no strategy is registered, bounded by `--bypass-timeout` (default `5s`) and `--bypass-max-attempts` (default `1`, capped at `3`). The built-in strategy waits for the widget to become visible within the attempt timeout before clicking. A successful bypass is verified by re-detection (challenge markers gone or response token populated) and sets `human_handoff_required=false` + `bypass_status="succeeded"`; failed, timed-out, or unsupported providers keep `human_handoff_required=true` with the redacted reason in `bypass_error`. Note that interactive CAPTCHAs can escalate from a checkbox click to an image challenge, in which case the built-in strategy fails safely and leaves the human handoff in place. WAF block/access-denied pages (`cloudflare`, `http-403`, `datadome`, `perimeterx`) are never handled by the built-in strategy and stay human-handoff unless a custom strategy supports them. Every attempt is audit-logged to stderr (`challenge_bypass: ...`) with credentials redacted via `RedactCredentials`.

---

## Security & Confinement

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="Built for Stealth & Zero-Trust Automation" width="760" />

</div>

- **Filesystem confinement (`os.Root`)**: All MCP file reads/writes are confined to `--output-dir` (default `<cwd>/tmp/`). Absolute paths (unless `--allow-absolute-paths`), `..` traversal, UNC/device paths, reserved Windows names, control characters, trailing dots/spaces, and symlink escapes are rejected.
- **Least-privilege permissions**: Created files use mode `0600`; created directories use mode `0700`.
- **Upload guardrails**: `upload_file` and `drop` only accept regular files inside `--upload-root` (max 20 files, max 10 MiB per file) and block sensitive filenames (`id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem`, etc.).
- **Secret redaction**: Password inputs are masked as `[redacted]` in `snapshot` and `get_attribute` unless `--include-secrets` is explicitly passed. Observe, network, console, and HAR outputs redact URL credentials/query secrets, auth/cookie headers, POST bodies, and response bodies by default; `--include-secrets` preserves raw values. Auto-bypass audit log lines and `bypass_error` values are scrubbed with `kite.RedactCredentials` (URL userinfo, secret query/form parameters, bearer tokens).
- **SSRF navigation guard**: MCP navigation, document redirects, subresources (`fetch`/XHR/`EventSource`), and `WebSocket` handshakes are checked against `--allow-private-net` and any operator policy host rules; loopback, private, link-local, and CGNAT targets are blocked before the target is loaded (routes do not bypass the guard).
- **Anti-detect & runtime hygiene**: `Runtime` and `Log` CDP domains are disabled by default (`--runtime-events` opts in) to avoid detection tells; WebRTC leak policies are applied automatically with `--proxy`.

---

## CLI Flags & Environment Variables

<details>
<summary><strong>All <code>kite-mcp</code> CLI flags</strong></summary>

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--headless` | `false` | Run browser in headless mode. |
| `--bin` | `""` | Path to browser executable (auto-detected if empty). |
| `--cdp` | `""` | Attach to a running browser at this DevTools endpoint (`ws://` URL, or `http://`/`https://` for `/json/version` discovery). |
| `--pipe` | `false` | Use CDP pipe transport instead of WebSocket (note: pipe may expose `navigator.webdriver`). |
| `--no-sandbox` | `false` | Disable browser sandbox. |
| `--runtime-events` | `false` | Enable CDP `Runtime` + `Log` domains for console/exception capture (off by default to reduce anti-bot footprint). |
| `--human-input` | `false` | Simulate human-like mouse trajectories and typing cadence (Bezier glides and curved drags, inertial wheel bursts, per-key typing cadence with opt-in `typo_rate` self-correction, `human_pause`/`read_dwell` reading pauses with optional drift, Fitts's-law timing, click/drag dwells and press-hold cadence). |
| `--human-profile` | `natural` | Human-input speed preset: `natural` (~250-650ms), `slow` (~600-1400ms), or `careful` (~1000-2200ms with overshoot and longer dwell/hold). |
| `--user-data-dir` | `""` | Reuse browser profile directory (enforces `kite-profile.json` identity check unless overridden). |
| `--profile-dir` | `""` | Chromium profile subdirectory inside `--user-data-dir` or `--installed-browser` (e.g. `Default`, `Profile 1`). |
| `--installed-browser` | `""` | Discover and use an existing installed browser profile (`chrome`, `edge`, `brave`, `chromium`; see [docs/EXISTING_PROFILES.md](docs/EXISTING_PROFILES.md)). |
| `--clone-profile` | `false` | Clone the selected profile into an isolated temporary directory before launch (avoids `SingletonLock` and keeps source untouched). |
| `--keep-profile` | `false` | Keep profile directory after browser closes. |
| `--timezone` | `""` | Override browser timezone (e.g. `Asia/Ho_Chi_Minh`). |
| `--locale` | `""` | Override browser locale (e.g. `vi-VN`). |
| `--accept-language` | `""` | Accept-Language header sent to pages (e.g. `vi-VN,vi;q=0.9`). |
| `--proxy` | `""` | Proxy URL (`http://host:port` or `socks5://host:port`), automatically adds WebRTC leak policy. |
| `--proxy-bypass` | `""` | Comma-separated hostnames or wildcards that bypass `--proxy` (e.g. `localhost,.internal`). |
| `--user-agent` | `""` | Override User-Agent with coherent Client Hints metadata and `navigator.platform`. |
| `--extra-args` | `""` | Comma-separated extra Chromium flags. |
| `--output-dir` | `<cwd>/tmp/` | Root directory confining all MCP file reads and writes. |
| `--profile-root` | `<output-dir>/profiles` | Root directory confining `profile_*` and `session.profile_dir`. |
| `--max-sessions` | `0` | Maximum concurrent browser sessions (`0` = default `8`, capped at `32`). |
| `--allow-absolute-paths` | `false` | Allow absolute paths that still resolve inside `--output-dir`. |
| `--overwrite` | `false` | Allow overwriting existing output files. |
| `--upload-root` | `<cwd>/uploads` | Allowed root(s) for `upload_file` and `drop` (repeatable or comma-separated). |
| `--include-secrets` | `false` | Expose plaintext password values in `snapshot`/`get_attribute`, and preserve raw values in telemetry/HAR outputs (unsafe; off by default). |
| `--allow-private-net` | `false` | Allow navigation to loopback, private, and link-local addresses (off by default to prevent SSRF). |
| `--capture-bodies` | `false` | Eagerly capture response bodies for text-like responses (off by default). |
| `--max-body-bytes` | `0` | Per-response eager body capture cap in bytes (`0` = 64 KiB default when `--capture-bodies` is set). |
| `--allow-unsafe-args` | `false` | Allow Chromium flags in `--extra-args` that bypass Kite security/confinement controls. |
| `--download-dir` | `""` | Opt in to browser downloads inside `--output-dir` (disabled by default). |
| `--call-timeout` | `0` | Default per-call timeout for MCP `tools/call` (`0` = 30s default; negative disables). |
| `--navigate-settle` | `true` | Wait for DOM quiet (`100 ms` idle / `300 ms` mutating) after `readyState=complete`. |
| `--auto-bypass` | `false` | Opt in to automatic handling of detected CAPTCHA/anti-bot challenges via a registered `BypassStrategy` (off by default = detect + human handoff only; never bypasses when false). |
| `--bypass-timeout` | `0` | Strict per-attempt timeout for `--auto-bypass` (`0` = `5s` default). |
| `--bypass-max-attempts` | `0` | Maximum `--auto-bypass` attempts per challenge (`0` = `1` default, capped at `3`). |
| `--toolset` | `full` | Select exposed MCP toolset profile (`full`, `core`, `scrape`, `interact`, or `audit`). |
| `--audit-log` | `""` | Append structured JSONL audit records of every tool call and security denial to this file (mode `0600`). |
| `--audit-max-mb` | `10` | Rotate the audit log after this many MiB, keeping 3 rotated files (`<path>.1`..`<path>.3`). |
| `--policy` | `""` | Fail-closed operator policy JSON file (`version:1`) that can only narrow tools, hosts, paths, secrets, and limits; reloaded when its mtime changes. |
| `--max-calls` | `0` | Maximum MCP tool calls per session (`0` = unlimited). |
| `--max-bytes-out` | `0` | Maximum output bytes per session (`0` = unlimited). |
| `--max-wall-ms` | `0` | Maximum wall-clock milliseconds per session (`0` = unlimited). |
| `--warm` | `false` | Pre-launch and warm the browser on startup so the first tool call is instant. |
| `--version` | `false` | Print `kite-mcp` version and exit. |

</details>

| Environment Variable | Purpose |
| :--- | :--- |
| `KITE_BROWSER` | Preferred Chromium-family binary path during auto-detection. |
| `KITE_LIGHTHOUSE` | Override Lighthouse CLI binary path. |
| `KITE_FFMPEG` | Override `ffmpeg` binary path. |
| `KITE_FFMPEG_ENCODER` | Pin video encoder for `ffmpeg` (used by `screencast_stop`). |

---

## Project Architecture

```text
kite/
├── cmd/
│   ├── kite-mcp/          # MCP stdio server binary + `kite-mcp doctor` subcommand
│   └── gendocs/           # Auto-generates docs/TOOLS.md from tool definitions
├── pkg/
│   ├── kite/              # Public Go browser automation core (Browser, Page, Snapshot, Read, Wait, Act...)
│   └── mcp/               # Public 87-Tool MCP server, path confinement, annotations, doc generator
├── internal/
│   ├── cdp/               # Low-level CDP client (WebSocket/pipe, multiplexing, session routing)
│   └── launcher/          # Cross-platform Chromium discovery, launch, and profile lifecycle
├── examples/              # Runnable Go SDK demos: social-listing, ecommerce-listing, github-trending, book-info, movie-info, news
├── Makefile               # Cross-platform build/test/docs targets (make build, make cross)
├── scripts/               # Benchmark & footprint probes (//go:build ignore)
└── docs/                  # BENCHMARK.md, TOOLS.md, DYNAMIC_MAPPING.md, CHANGELOG.md, CONTRIBUTING.md
```

---

## Documentation

- [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)): full benchmark suite, methodology, and reproduction commands
- [`docs/TOOLS.md`](docs/TOOLS.md): auto-generated reference for all 87 MCP Tools (`go run ./cmd/gendocs`)
- [`docs/DYNAMIC_MAPPING.md`](docs/DYNAMIC_MAPPING.md): Schema.org, JSON-LD, OpenGraph, and dynamic `BindMap` extraction guide
- [`docs/CHANGELOG.md`](docs/CHANGELOG.md): release history
- [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) ([Tiếng Việt](docs/CONTRIBUTING.vi.md)): how to report bugs, contribute, build, and run checks before opening a PR
- [`examples/README.md`](examples/README.md) ([Tiếng Việt](examples/README.vi.md)): runnable Go SDK demos: book info, movie info, and news extraction

---

## Related Projects

Part of the [Bizbox.asia](https://github.com/bizbox-asia) open-source toolkit:

- **[a2a](https://a2a.bizbox.asia)**: *"Your agents, on every machine."* A ~4 MB single Rust binary that meshes OpenCode, Antigravity, Claude Code, Codex, and Gemini across your machines: route tasks by project, keep sessions, and stream results. Speaks the A2A standard with an MCP bridge: no open ports, no VPN, no Python, zero runtime dependencies. Pair it with Kite to delegate browser automation across machines.
- **[box-adb](https://github.com/bizbox-asia/box-adb)**: ADB rewritten in Rust, up to **823× faster**: warm sessions, structured UI tree, direct UTF-8 input, fast screenshots, two-way file transfer, logcat, Wi-Fi pairing, and ~30 MCP tools for AI agents. Works with your existing ADB server.
- **[boxscan](https://github.com/bizbox-asia/boxscan)**: born from *"Your startup disk is almost full."* Fast cross-platform disk usage analyzer and interactive TUI written in Go: scans millions of files in seconds, finds the biggest directories and files, and cleans them up in place (an `ncdu` alternative).

---

## License

Licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE) (free for non-commercial, personal, educational, and research use). For commercial licensing, contact [Bizbox.asia](https://bizbox.asia). Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
