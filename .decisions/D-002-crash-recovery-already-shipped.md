# D-002 — Reject "crash recovery / session self-heal" (#9) as already shipped

**When**: 2026-12-28, final selection round
**Question**: Does Kite still need browser-death detection and bounded relaunch?
**Decision**: No. #9 is rejected; dead-browser detection and automatic relaunch already exist and are covered by a test. Do not spend a pick on it.
**Decided by**: arbiter  ·  **Reversible**: yes
**Asked**: nobody, inside agent authority

**Why**:
1. `TestMCPCrashAutoRecovery` in pkg/mcp/reliability_test.go closes the managed browser mid-session, then asserts the next `evaluate` call returns `2` after automatic relaunch.
2. `Browser.Alive()`, `Browser.Done()`, and `Browser.DisconnectErr()` expose liveness state (pkg/kite/browser.go:447-460), and `TestBrowserLivenessAndDisconnect` covers the API surface.

**Options considered**:
- Keep #9 as S-M for "typed error when relaunch fails" — rejected: residual polish, not a 20-slot item; fold into #4 next_actions if it ever comes up.

**Cost accepted**: Relaunch-failure paths may still surface a raw CDP error instead of a typed one until #4 normalizes error envelopes.

**Revisit if**: a crash loses session state (cookies, tabs) silently, or relaunch loops without a bound (no test covers consecutive crashes).
