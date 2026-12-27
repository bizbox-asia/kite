# D-001 — Select these 20 features for Kite's next cycle (and sequence them Now / Next / Later)

**When**: 2026-12-28, final selection round
**Question**: Which 20 of the 65 merged candidates ship next, and in what order?
**Decision**: Ship the 20 ranked in the table below, waved Now (10) / Next (7) / Later (3); reject or defer everything else per D-002 and D-003.
**Decided by**: arbiter  ·  **Reversible**: yes
**Asked**: nobody, inside agent authority (internal prioritization, no customer-visible or irreversible call)

**Why**:
1. Errors already carry a machine code + hint + retryable (pkg/kite/errors.go:35-41) but no actionable next step; grep for `next_actions` in pkg/mcp returns zero hits. #4 is the cheapest loop win.
2. `wait` core already supports MinCount/HasJSONLD (pkg/kite/wait.go:42-43) yet the MCP schema omits them (pkg/mcp/tools.go:232-250); #46 is pure wiring.
3. Route core already carries `IsBase64`, `ContinueHeaders`, `ContinuePostData` (pkg/kite/route.go:30-35) yet the MCP `route` schema exposes none of them (pkg/mcp/tools.go:309-322); #45 is pure wiring.
4. Challenge detection covers Cloudflare/reCAPTCHA/hCaptcha/DataDome/PerimeterX (pkg/kite/challenge.go:78-97) but has zero Vietnamese or generic slider cues (grep for `xác minh|slider|verify you are human` returns nothing); #2 closes that.
5. `structuredContent` is emitted for only two result paths (pkg/mcp/output.go:111, pkg/mcp/output.go:160) and `OutputSchema` is set on 12 of 76 tool defs (grep count in pkg/mcp/tools.go); #34 makes the MCP contract machine-readable.
6. Protocol handles only legacy `initialize` for 2024-11-05/2025-03-26/2025-06-18 (pkg/mcp/mcp.go:415-426); dual-era support is deferred until a client asks (D-003).
7. URL policy validates all intercepted requests (pkg/kite/route.go:526-553) but with routes registered the Fetch pattern set adds only `Document` (fetchEnableParamsForRoutesAndPolicy, pkg/kite/route.go) and WebSockets are capture-only (pkg/kite/browser_events.go:337); #38 closes those SSRF holes.
8. Extraction options have no `items_from`, `follow`, `when`, `fallbacks`, or multi-URL `urls` (ExtractOptions, pkg/kite/extract.go; MCP schema pkg/mcp/tools.go:162-213); #13/#23/#25 fill the highest-value gaps first.
9. VN number units are absent from the parser: only ISO currency codes are recognised (pkg/kite/extract_parse.go:32); #64 adds k/nghìn/triệu/tỷ.
10. `save_state` writes plaintext cookie JSON (pkg/mcp/tools.go:294-307) and no policy, audit, or capabilities surfaces exist (grep over cmd/kite-mcp/main.go flags); #26/#28/#40 add them.
11. Crash auto-recovery is already shipped (TestMCPCrashAutoRecovery, pkg/mcp/reliability_test.go); frame-scoped refs are already clickable (pkg/kite/oopif.go:25-60, TestIframeClick in pkg/kite/frames_test.go), so #9 and #44 are not picks (D-002, D-003).

**Options considered**:
- Pick by raw proposer score without reading code — rejected because three candidates (#9, #44, and the "scoped unroute" half of #45) turned out shipped or partially shipped on inspection.
- Pick 20 scraping features — rejected: leaves the agent loop (challenge, stale refs, errors) broken, so scrapes still fail end-to-end.
- Pick 20 security/platform features — rejected: no direct workflow success, and local-first single-user caps the value of transport and quota work.
- Add role/name locators (#55) alongside stale-ref recovery (#3) — rejected: two addressing models; #3 re-resolves by role+name lazily inside the retry.
- Add confirm tokens (#6) — rejected: new cross-call token state machine and per-click friction; #10 + #26 + #28 cover irreversible-action safety with smaller surface.

**Cost accepted**: No streamable HTTP transport, no visual regression, no retry policy, no flow-level checkpoint, no secret vault, no dual-era protocol. Multi-client local setups and visual QA stay on stdio + screenshot; popping-policy users wait until a client demands 2026 protocol.

**Revisit if**: a client sends MCP `server/discover` or stateless `_meta` (reopens #27), two local clients need one browser (reopens HTTP transport), a user reports a flow >5 steps needing resume (#52), or a client reports flaky `batch` steps (#5).
