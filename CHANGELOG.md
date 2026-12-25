# Changelog

All notable changes to Kite are documented in this file.
Releases are automated via [`.github/workflows/release.yml`](.github/workflows/release.yml) on `v*` tags (`make cross`, SHA-256 `checksums.txt`, GitHub Release, and npm `@bizbox/kite-mcp` publish).

## [Unreleased]

### Added
- **Typed Error Taxonomy & Retry Hints (`#27`)**: `KiteError`, `ClassifyError`, and `StructuredContent` on MCP `toolError` with credential/path scrubbing.
- **Concurrency & Graceful Lifecycle (`#26`)**: Per-`Page` `opMu`, `PageForSession`/`PagesForSession` isolation, bounded `Fetch.requestPaused` worker pool, and graceful `Browser.Close()` draining.
- **Observe & Read-Act Bridge (`#25`)**: Link fidelity (`alt`/title/`javascript:` neutralization), opt-in `read {with_refs: true}`, `contenteditable` snapshot/fill, and scoped snapshot ref preservation.
- **Network, Filters & Web Vitals (`#28`)**: Opt-in bounded response-body capture + `body_path`, network/console filters & `clear`, and `web_vitals` MCP tool (`TTFB`, `FCP`, `LCP`, `CLS`, `INP`).
- **Proxy Auth Forwarder & WebRTC Self-Test (`#29`, `#30`)**: Loopback Go HTTP/CONNECT + SOCKS5 forwarder stripping proxy credentials from Chromium argv, per-origin/DNS-leak guards, and `CheckWebRTCLeak`.
- **Sessions, Snapshot Cache, Downloads, HAR & QA (`#9`–`#23`, `#31`)**: Multi-profile `session` tool, `check_challenge`, `export_har`, `performance_metrics`, `downloads`, `fingerprint_report`, `evaluate_batch`, atomic `0600`/`0700` `PathPolicy` writes, fuzz/adversarial suite, and `KITE_REQUIRE_*` CI gates (71 MCP tools total).

## [0.1.1] - 2026-12-25
- Switched license to PolyForm Noncommercial 1.0.0.
- Added `@bizbox/kite-mcp` npm packaging with `optionalDependencies` across Windows, macOS, and Linux.
- Updated 11-language READMEs and agent quick-install scripts.

## [0.1.0] - 2026-12-24
- Initial Go browser automation core (`pkg/kite`) and MCP stdio server (`pkg/mcp`, `cmd/kite-mcp`).
- Native CDP WebSocket & pipe transports, compact DOM snapshot refs, markdown `read`/`grep`/`extract`, route mocking, performance traces, screencast/video, Lighthouse, and anti-detect defaults.
