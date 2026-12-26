# Contributing to Kite

**English** · [Tiếng Việt](CONTRIBUTING.vi.md)

Thank you for testing **Kite** and helping make browser automation over CDP faster and more reliable across Windows, macOS, and Linux. We welcome bug reports, browser compatibility feedback, feature requests, benchmark reports, and pull requests for code, documentation, Makefile/build tooling, and translations.

---

## How You Can Contribute

### 1. Bug Reports & Browser/OS Compatibility

If you hit a crash, hang, or unexpected output, please open an issue with:
- **OS & Architecture:** e.g. Windows 11 (amd64), macOS (Intel / Apple Silicon), or Linux (distro/kernel, amd64/arm64).
- **Versions:** output of `go version`, the Kite commit hash (or `go version -m bin/kite-mcp` for a built binary), and the browser version (Chrome / Brave / Edge / Chromium, e.g. `159.0.8154.113`).
- **Browser setup:** headless or headed, CDP transport (`--pipe`, `--cdp URL`, or the default WebSocket launch), and relevant flags (`--proxy`, `--user-data-dir`, `--runtime-events`, `--navigate-settle`, ...).
- **Steps to Reproduce:** the exact command(s) or MCP tool call(s) (raw JSON-RPC request or tool name + arguments), with observed vs expected output and any `stderr` logs.

### 2. Feature Requests & Benchmarks

- Share workflows where browser automation still feels slow or awkward, or MCP tools your AI agent needs.
- If you run the benchmarks in [`BENCHMARK.md`](BENCHMARK.md) on other hardware, browsers, or pages, share your CPU/RAM/OS, browser version, exact command, and raw timings in an issue. Please state clearly whether numbers are measured on the same machine or are vendor-published claims.
- New MCP tools must come with a schema, annotations, tests, and regenerated docs (`make docs`); see [`pkg/mcp/`](../pkg/mcp/).

### 3. Documentation, Makefile & Translations

Pull requests are welcome for:
- Fixing typos, clarifying examples, or improving [`README.md`](../README.md), [`docs/TOOLS.md`](TOOLS.md), [`docs/BENCHMARK.md`](BENCHMARK.md), and the cross-platform [`Makefile`](../Makefile).
- Updating or adding localized docs (`README.vi.md`, `docs/BENCHMARK.vi.md`, `docs/CONTRIBUTING.vi.md`, ...) while keeping command flags, the tool count (`71 tool`), and benchmark numbers consistent with the English files.

---

## Development & Workspace Conventions

Clone the repository and make sure you have the Go toolchain installed:

- **Toolchain:** Go `1.27.5+` (see [`go.mod`](../go.mod)).
- **Module:** `github.com/bizbox-asia/kite` (single Go module; the only external dependency is `github.com/gorilla/websocket v1.5.3`).
- **Requirements for integration tests:** a Chromium-based browser (Chrome, Brave, Edge, or Chromium; auto-detected or set via `KITE_BROWSER`), plus optional `lighthouse` (for `lighthouse_audit`) and `ffmpeg` (for MP4 screencasts; see `KITE_FFMPEG` / `KITE_FFMPEG_ENCODER`).
- **Packages:**
  - `pkg/kite/` — public Go browser automation core (`Browser`, `Page`, `Snapshot`, `Read`, `Wait`, `Act`, input, events, routing, storage, profile, media, trace, Lighthouse).
  - `pkg/mcp/` — MCP stdio server: 71 tools, annotations, path confinement, tool docs generator.
  - `internal/cdp/` — low-level CDP client (WebSocket/pipe, request multiplexing, session routing).
  - `internal/launcher/` — cross-platform Chromium discovery, launch, and profile lifecycle.
  - `cmd/kite-mcp/` — the MCP server binary; `cmd/gendocs/` — generates and checks `docs/TOOLS.md`.
  - `examples/` — runnable Go SDK demos: `book-info`, `movie-info`, `news` (see [`examples/README.md`](../examples/README.md)).
  - `scripts/` — benchmark and footprint probes (`//go:build ignore`).

Run these checks before opening a PR. Every target works on Linux, macOS, and Windows with GNU make:

```bash
make fmt-check      # gofmt -l . must be empty
make vet            # go vet ./...
make docs-check     # docs/TOOLS.md is up to date
make test           # go test ./... -count=1 -timeout 10m
make test-mcp       # go test ./pkg/mcp/ -v -count=1
make check          # lint (fmt-check + vet + docs-check) + test
```

If you prefer raw Go commands, the equivalent checks are:

```bash
gofmt -l .
go vet ./...
go mod tidy -diff
go run ./cmd/gendocs -check
go test ./... -count=1 -timeout 10m
go test ./pkg/mcp/ -v -count=1
go test -race ./... -count=1 -timeout 20m
```

To diagnose the local runtime environment (browser, output/upload directories, profile, optional tools, headless smoke test):

```bash
make doctor
kite-mcp doctor --help
```

Doctor accepts the same browser/profile identity flags as `kite-mcp` (`--user-data-dir`, `--bin`, `--cdp`, `--proxy`, `--timezone`, `--locale`, `--user-agent`, `--extra-args`, `--pipe`, `--no-sandbox`), so it can validate the exact profile/browser configuration you pass to the server.

To verify the cross-platform build matrix (Linux, macOS, Windows on amd64/arm64):

```bash
make cross        # -> dist/<os>-<arch>/kite-mcp(.exe)
make clean        # remove bin/ and dist/
```

PR notes:
- Keep each PR focused. Update [`docs/CHANGELOG.md`](CHANGELOG.md) when user-facing behavior changes.
- `docs/TOOLS.md` is generated from tool definitions: run `make docs` (do not edit it by hand). `TestToolDocsUpToDate` fails on drift.
- `pkg/mcp/tool_docs_test.go` verifies that [`README.md`](../README.md) documents every `kite-mcp` flag, the install command, the current tool count (`71 tool`), and each MCP client config snippet. Update the README when you add or remove flags/tools.
- Auto-bypass tests (`pkg/kite/challenge_bypass_test.go`, `pkg/mcp/challenge_bypass_test.go`) must use mock `BypassStrategy` implementations only — never real CAPTCHA solving or external network calls in CI — and must keep covering the off-by-default contract (zero strategy calls, zero clicks, `human_handoff_required=true`).
- Benchmark or performance claims must include exact commands and raw output; compare same-machine runs and keep vendor-published numbers separate.
- CI ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml)) runs gofmt/vet/tidy checks, `go test ./...` on Windows/Ubuntu/macOS, `go test -race ./...` on Ubuntu, and builds `kite-mcp` for `linux`, `darwin`, and `windows`.
- Tests launch real browser processes; make sure no stray Chrome/Chromium processes remain after a failure and remove test scratch files under `tmp/` (already gitignored).

---

## Security & Licensing

- **Security:** Please report vulnerabilities privately to `security@bizbox.asia` instead of opening a public issue.
- **Licensing:** Kite is released under the Apache License 2.0 ([`LICENSE`](../LICENSE)); the [`LICENSE-LGPL-2.1`](../LICENSE-LGPL-2.1) text (GNU Lesser General Public License v2.1) is included alongside it.
