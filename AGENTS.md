# AGENTS.md — Kite Repository Conventions

Guidelines for AI coding agents and contributors working in `d:\workspace\kite`.

## Architecture & Package Layout

Kite follows **Go Idiomatic + Modular Architecture + KISS** while keeping its public Go SDK and CLI binary backwards compatible:

```text
kite/
├── cmd/
│   ├── kite-mcp/          # MCP server CLI binary and `doctor` subcommand
│   └── gendocs/           # Generates and checks docs/TOOLS.md
├── internal/
│   ├── cdp/               # Low-level CDP transport (WebSocket/pipe, multiplexing)
│   ├── launcher/          # Cross-platform Chromium discovery, launch, profile lifecycle
│   └── proxyfwd/          # Local HTTP/SOCKS5 proxy forwarder and SSRF dialer
├── pkg/
│   ├── kite/              # Public Go browser automation SDK (Browser, Page, Snapshot, Read, Extract, ...)
│   └── mcp/               # MCP stdio server (81 tools, schemas, policy, sessions, audit)
├── examples/              # Runnable Go SDK demos
├── scripts/               # Build, install, npm packing, and benchmark probes
├── docs/                  # Bilingual docs + generated TOOLS.md
├── benchmark/             # Public benchmark logs and evidence
├── go.mod                 # Single Go module; only external dep: gorilla/websocket
└── README.md
```

### Dependency Direction (strictly acyclic)

```text
cmd/kite-mcp  -> pkg/mcp, pkg/kite
cmd/gendocs   -> pkg/mcp
pkg/mcp       -> pkg/kite
pkg/kite      -> internal/cdp, internal/launcher, internal/proxyfwd
examples/*    -> pkg/kite, examples/internal/demo
scripts/*.go  -> pkg/kite, pkg/mcp
```

- Do **not** move `pkg/kite` or `pkg/mcp` under `internal/` or rename `cmd/kite-mcp` without explicit approval — external Go SDK imports, `Makefile`, CI, release workflows, install scripts, and `npm` packaging depend on these paths.
- Avoid introducing circular dependencies or unnecessary abstraction layers/wrappers (YAGNI).

## Naming Conventions

| Kind | Rule | Example |
| :--- | :--- | :--- |
| Package | Short, lowercase, singular domain name | `cdp`, `launcher`, `proxyfwd`, `kite`, `mcp` |
| Source file | By clear responsibility | `session_launch.go`, `ssrf_policy.go`, `input_text.go`, `fill_form.go` |
| Test file | Match domain/feature, **not** issue/wave/version | `route_test.go`, `lifecycle_close_test.go`, `extract_pipeline_test.go` |
| Interface | Behavior-focused name | `BypassStrategy`, `EventHandler` |
| Function | Clear verb + object | `CreateSession`, `ResolveTargetRef`, `ValidateNavigationURL` |
| Config file | Scoped to usage | `options.go`, `policy.go` |

### Names to Avoid

- Do **not** create catch-all files such as `utils.go`, `helpers.go`, `common.go`, `manager.go`, `misc.go`, or `tools_extra.go`.
- Do **not** name test files after ticket/wave numbers (`issue_XX_test.go`, `waveN_test.go`, `*_v2_test.go`, `unit_test.go`, `test_helpers_test.go`). Add new tests to the matching domain `*_test.go` file.
- Keep `pkg/kite/doc.go` in sync when adding, removing, or splitting production files in `pkg/kite/`.

## File Decomposition Guidelines

- Keep production files focused on one cohesive responsibility (target roughly **150–650 lines**; split only when responsibilities separate cleanly, do not over-split tiny files under ~100 lines without a strong reason).
- In `pkg/mcp/`:
  - Tool schemas live in `tools_schema_core.go`, `tools_schema_state_media.go`, and `tools_schema_interact_flow.go`; `tools.go` assembles them in exact order and holds shared schema builder helpers.
  - Tool dispatch uses `Server.toolHandlers` (O(1) map built in `tools_core.go:buildToolHandlers`); update it whenever adding/removing an MCP tool.
  - Session launch/browser wiring lives in `session_launch.go`.
  - SSRF/URL redirect validation lives in `ssrf_policy.go`.
  - Shared argument/output helpers (`pageInfo`, `jsonText`, `stringOr`, `numberArg`, `decodeArg`, `decodeFillFormFields`) live in `tool_args.go`.
  - Error and stale-ref recovery helpers live in `recovery.go`.
  - Human-input and pause argument parsers live in `human_args.go`.
- In `pkg/kite/`:
  - Pointer/click/hover/select/target resolution lives in `input.go`.
  - Text entry (`Fill`, `Type`, `Clear`, `Focus`, `Blur`, human typing) lives in `input_text.go`.
  - Drag, scroll, wheel, raw mouse, and drop live in `input_pointer.go`.
  - Multi-field smart `FillForm` lives in `fill_form.go` + `fill_form_scripts.go`.
  - Large embedded JS scripts live in `*_scripts.go` (`extract_scripts.go`, `fill_form_scripts.go`, `read_scripts.go`, `snapshot_scripts.go`).
  - Shared mutation-counter cache probing (`mutProbe`, `probeMutState`) lives in `eval.go`.
  - Page state classification (`Diagnosis`, `classifyPageSignals`, `Page.Diagnose`) lives in `diagnose.go`.
  - Secret redaction, child env scrubbing, WebSocket guard script, and atomic file writes live in `security.go`.

## Design Principles

- **KISS**: Prefer straightforward Go code over deep hierarchies or generic frameworks.
- **DRY**: Deduplicate genuinely shared logic; do not prematurely abstract one-off code.
- **YAGNI**: Add packages, interfaces, and options only when concrete callers need them.
- **SRP & High Cohesion**: Group closely related types, helpers, and scripts together.
- **Low Coupling**: Keep pure logic helpers free of unnecessary `*Page`/`*Browser`/CDP dependencies.
- **Go Idiomatic**: Run `gofmt`, handle errors explicitly, avoid leaking goroutines, keep comments accurate.

## Safety & Security Invariants

- Never commit scratch files under `tmp/`, `bin/`, `dist/`, or secrets (`opencode.json`).
- Standalone `.go` scratch scripts in `tmp/` should include `//go:build ignore` so `go vet ./...` stays clean.
- Auto-bypass tests must only use mock `BypassStrategy` implementations (never solve real CAPTCHAs or call external anti-bot services) and must preserve the off-by-default contract.
- Keep SSRF guards (`ssrf_policy.go`) fail-closed and path confinement (`paths.go`) rooted via `os.Root`.

## Adding or Changing MCP Tools

1. Add/update the tool definition in the matching `pkg/mcp/tools_schema_*.go` file (schema + output schema + `annotations.go` if needed).
2. Implement the handler in the matching `pkg/mcp/tools_*.go` file and wire it in `tools_core.go` (or its domain dispatcher).
3. Regenerate `docs/TOOLS.md` with `make docs` (never edit `docs/TOOLS.md` by hand).
4. Update tool counts in `README.md`, `docs/CONTRIBUTING.md`, `docs/CONTRIBUTING.vi.md`, and `AGENTS.md` if the count changes.
5. Add/update domain `*_test.go` tests.

## Required Verification Before Committing

```bash
gofmt -l .
go vet ./cmd/... ./internal/... ./pkg/... ./examples/...
go mod tidy -diff
go run ./cmd/gendocs -check
go test -short -count=1 ./cmd/... ./internal/... ./pkg/kite ./pkg/mcp
```

For full verification (CI parity, release, or major refactors):

```bash
go test ./... -count=1 -timeout 10m
go test -race ./... -count=1 -timeout 20m
go test -bench=. -benchmem -run=^$ ./pkg/kite ./pkg/mcp
```

Commit logical groups separately only after their checks pass.
