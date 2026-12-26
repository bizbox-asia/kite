# Changelog

All notable changes to Kite are documented in this file.
Releases are automated via [`.github/workflows/release.yml`](.github/workflows/release.yml) on `v*` tags (`make cross`, SHA-256 `checksums.txt`, GitHub Release, and npm `@bizbox/kite-mcp` publish).

## [Unreleased]

## [0.1.2] - 2026-12-26

### Added
- **Typed Error Taxonomy & Retry Hints (`#27`)**: `KiteError`, `ClassifyError`, and `StructuredContent` on MCP `toolError` with credential/path scrubbing.
- **Concurrency & Graceful Lifecycle (`#26`, `#43`, `#66`)**: Per-`Page` `opMu`, `PageForSession`/`PagesForSession` isolation, bounded `Fetch.requestPaused` worker pool, `Target.attachedToTarget` tracking, and graceful `Browser.Close()` draining.
- **Observe, Read & Actionability (`#25`, `#35`, `#36`, `#37`, `#45`, `#46`, `#63`, `#68`)**: Link fidelity (`alt`/title/`javascript:` neutralization), `read {with_refs: true}`, `grep` line/offset metadata & Shadow DOM support, `snapGen`/`ErrStaleRef`, distinct actionability errors/retry, `select_option` parity, and `ExpectOptions.HasValue` / `NetworkMatchOptions.SinceSeq`.
- **Network, Events & Web Vitals (`#28`, `#44`, `#53`–`#56`, `#59`, `#67`)**: Opt-in bounded response-body capture + `body_path`, network/console/WS filters & `clear`, `PerformanceObserver`-based `web_vitals` (`TTFB`, `FCP`, `LCP`, `CLS`, `INP`), bounded screencast/downloads, and atomic `EventLog` seq snapshots.
- **Proxy Auth Forwarder, Stealth & Profile Identity (`#29`, `#30`, `#38`, `#39`, `#47`, `#58`, `#61`, `#69`)**: Loopback HTTP/CONNECT + SOCKS5 forwarder (`socks5h` doctor support), isolated-world automation globals, auto-attached child session stealth propagation, `ProfileIdentity` wired at launch, `*bool` `DeviceOptions`, origin-scoped geolocation, and `ResetIdentity`.
- **MCP Protocol, Schema & QA (`#9`–`#23`, `#31`–`#32`, `#40`, `#48`, `#50`–`#51`, `#62`, `#70`–`#71`)**: 74 MCP tools, strict `inputSchema` validation (with JSON-string argument decoding), frame-scoped `evaluate`, per-session concurrency mutex, `gendocs -check`, `govulncheck`, and fuzz targets.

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
