# D-003 — Defer frame-argument parity (#44), streamable HTTP transport (#30), and dual-era MCP protocol (#27)

**When**: 2026-12-28, final selection round
**Question**: Do frame-aware action arguments, Streamable HTTP transport, or 2026-era MCP protocol support displace any of the 20 picks?
**Decision**: No. All three are deferred; #44 is demoted because its main value is already shipped, #30 is rejected for local-first single-user scope, and #27 is deferred until a client requires it.
**Decided by**: arbiter  ·  **Reversible**: yes
**Asked**: nobody, inside agent authority

**Why**:
1. Refs from a frame-scoped snapshot already carry their owning frame (`p.refFrames`, pkg/kite/oopif.go:25-60) and clicking such a ref reaches the iframe target (`TestIframeClick`, pkg/kite/frames_test.go; `TestIframeSnapshot` covers frame scoping). What remains of #44 is a `frame` convenience argument on action tools, not missing capability.
2. Protocol negotiation is legacy-`initialize` only (pkg/mcp/mcp.go:415-426) and stdio is the transport Kite ships; no HTTP listener or bearer auth exists in cmd/kite-mcp/main.go flags.
3. Streamable HTTP is L and adds remote-auth, shared-session, and loopback-security surface that the single-user local product does not need yet.

**Options considered**:
- Keep #44 as S wiring — rejected: allows `click {frame:"f1", selector:".x"}` without a prior frame snapshot, but the two-call path (snapshot frame, then click ref) works today; not worth a slot over #46/#45 which are zero-logic wiring.
- Ship #30 HTTP transport — rejected: L, outside stated constraints (local-first, single-user, no hosting).
- Ship #27 dual-era protocol now — rejected: M and spec-sensitive; legacy `initialize` still negotiates three revisions (2024-11-05, 2025-03-26, 2025-06-18). Build when a real client sends `server/discover` or stateless `_meta`.

**Cost accepted**: Agents working in cross-origin iframe forms need two calls (snapshot frame, then act on ref); multi-client local setups keep one stdio server each; 2026-protocol-only clients cannot connect until D-003 is reopened.

**Revisit if**: a user shows cross-origin iframe action failures even after frame-scoped snapshot, two clients need to share one browser, or any client refuses legacy `initialize` (then #27 becomes the first pick, then #30).
