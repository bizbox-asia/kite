# Kite Roadmap: Next 20 Features

Status: **agreed** (2026-12-28). Selection made by a 7-lens agent round
(codebase scout, extraction, agent ergonomics, automation/anti-bot, end-user
workflows, architecture/security, adversarial user persona) and settled by a
decision-arbiter against the code in this repository.

Rubric: real user value 40%, feasibility 25%, reuse of existing core 20%,
security/trust 15%, portfolio balance.

Decision log: `.decisions/D-001-kite-next-20-features.md`,
`D-002-crash-recovery-already-shipped.md`,
`D-003-defer-frame-parity-http-transport-protocol-upgrade.md`.

Guiding rule: the 20 are the loop an agent actually runs - see the page, act,
fail usefully, pause for a human, produce data - not a tool-count expansion.
Seven are S quick wins; nothing duplicates what Kite already ships (crash
recovery, frame-aware refs, `wait` core and route core were verified before
being rejected or narrowed).

---

## Wave 1 - Now (0-2 months)

Agent-loop backbone plus zero-logic wiring quick wins. Rank 1 lands first
because ranks 3, 4 and 11 emit its error shape.

### 1. Structured recovery actions in errors - S
Sources: E1.

- Value: every failed tool call tells the agent what to do next,
  machine-readably.
- API: error envelope adds
  `next_actions:[{tool,args,reason}]` and `docs_url`; mapping table over the
  existing `KiteError.Code` (`stale_ref` -> `snapshot`,
  `challenge_required` -> `handoff`, `element_not_actionable` -> `wait`+retry).
- Acceptance: table test - every `KiteError` code yields at least one
  `next_actions` entry; payload validates against a JSON schema; no secrets in
  the payload.

### 2. `diagnose` page-state classifier - S-M
Sources: W6.

- Value: the agent stops guessing "what page am I on": login, mfa, consent,
  paywall, challenge, rate_limited, 404, 5xx, empty, form_errors, success, with
  evidence.
- API: `diagnose({include_screenshot?})` ->
  `{state, confidence, evidence[], suggested:[{tool,args,reason}]}`.
- Deps: reuses challenge detection and snapshot; `suggested[]` uses the shape
  from rank 1.
- Acceptance: ~8-state fixture set maps to the correct `state` with at least
  one evidence string; an ambiguous page returns `unknown`, not a guess.

### 3. Challenge-aware `wait` + Vietnamese detection - M
Sources: A4, P2.

- Value: fails in under 2s on a challenge wall instead of waiting 30s, and
  recognizes Vietnamese gates.
- API: `wait` adds `fail_on_challenge:bool`; the `challenge_required` error
  carries `provider` and `kind`; `check_challenge` adds cues `"xác minh"`,
  `"xác thực"`, `"người dùng thật"`, generic slider/puzzle.
- Acceptance: fixture "Vui lòng xác minh bạn là người dùng thật" makes `wait`
  return `challenge_required` in under 2s; existing `wait_test.go` cases stay
  green.

### 4. Stale-ref auto-recovery - M
Sources: E2.

- Value: kills the top agent failure - clicking a stale `e12` recovers once and
  reports the new ref.
- API: `click/fill/type/hover/select_option/act/expect` add
  `auto_recover?:bool` (default true, at most one retry): re-snapshot,
  re-resolve by role+name from the snapshot cache, return
  `{recovered:true,new_ref,snapshot_generation}`; a gone target fails closed
  with `stale_ref`.
- Deps: rank 1 (error shape).
- Acceptance: mutation test - after the DOM replaces target refs, an old-ref
  click hits the target with `recovered:true`; a removed target returns
  `stale_ref` after exactly one re-snapshot.

### 5. `wait` `min_count` + `has_jsonld` - S
Sources: S5, P3.

- Value: waits for hydrated lists / JSON-LD before extract; the core already
  has it, only the MCP schema is missing.
- API: `wait` adds `min_count:number` (requires `selector`, per
  `pkg/kite/wait.go`) and `has_jsonld:bool`.
- Acceptance: `wait({selector:".card",min_count:3})` on a delayed render
  returns when 3 visible cards exist and times out on 2; `has_jsonld:true`
  waits for the script tag.

### 6. Vietnamese normalizers - S
Sources: P7.

- Value: "1,5 triệu", "150k", "2 nghìn" parse to numbers; VN-diacritic keys
  normalize consistently.
- API: `extract` field `type:"money"|"number"` handles `k/nghìn/triệu/tỷ`
  multipliers, dot/comma thousands, ranges plus `range:"min"|"max"`; field
  `keyNormalize:"case_ascii"` for `map` keys and `dedupe_by`.
- Acceptance: table test - "1,5 triệu" -> 1500000, "2 nghìn" -> 2000,
  "150k" -> 150000, "1.250.000đ" -> 1250000, "100-200k" per range,
  "Giá bán" -> `gia_ban`; existing USD/ISO tests unchanged.

### 7. Structured audit log (JSONL) - S
Sources: R3.

- Value: an append-only 0600 record of every call, denial and path/SSRF
  reject, redacted and rotated.
- API: `--audit-log <path>.jsonl`, `--audit-max-mb` (default 10, keep 3): one
  line per `tools/call` `{ts,tool,result,error_code,duration_ms,session_id}`
  plus events for `policy_denied`, `path_rejected`, `ssrf_blocked`, using the
  existing `RedactSecrets`.
- Acceptance: one call appends exactly one JSON line; denied path/SSRF/policy
  events are logged with a redacted target; file mode is 0600; rotation test
  passes.

### 8. `when` conditional fields - S
Sources: X11.

- Value: fields appear only when the item calls for them (sale price only on
  sale), no null noise.
- API: `ExtractField.when:{present?,equals?,matches?,gt?,lt?,in?,when_selector?,else?}`;
  false omits the key (or emits `else`); composes with `default`/`nullOnMiss`.
- Acceptance: twin cards (with/without `.sale` badge) - the key is present
  only on the sale card; `when` false + `else:"n/a"` emits "n/a"; a bad
  operator is rejected by validation.

### 9. Route overrides + `unroute` by id - S
Sources: S3.

- Value: mock POST APIs (header/body overrides, binary fulfil) and remove one
  rule without clearing all; the core has the fields, the MCP schema omits
  them.
- API: `route` adds `continue_headers?`, `continue_post_data?`, `body_base64?`
  and returns `id`; `unroute({id?|pattern?})`; `list_routes` shows ids.
- Deps: rank 17 (SSRF policy must stay on while routes exist).
- Acceptance: a test server sees the overridden POST body/header via
  `continue_*`; a base64 PNG fulfil returns exact bytes; unroute by id leaves
  other routes active.

### 10. `kite_capabilities` + dynamic instructions - S
Sources: E3.

- Value: the agent boots knowing the active toolset, flags, limits, paths and
  contract version.
- API: `kite_capabilities()` ->
  `{version, toolsets:{active,tools[]}, flags:{headless,allow_private_net,max_sessions,call_timeout,toolset}, limits:{max_pages,max_steps,max_body_bytes}, policy:{active}, contract_version}`;
  `initialize` instructions are rendered from the same struct.
- Deps: ranks 7 and 13 (fields optional until landed).
- Acceptance: with `--toolset scrape --max-sessions 2` the tool list equals
  the scrape set, flags match and instructions are identical; no secret values
  are present.

---

## Wave 2 - Next (2-4 months)

Turn the loop into end-to-end workflows: human handoff, SPA JSON records,
pipelines and the output contract.

### 11. `handoff` human-in-the-loop - M
Sources: A1, W1, E7.

- Value: CAPTCHA/2FA/OTP/consent pause - the human solves it in the visible
  browser and the flow resumes on a condition.
- API: `handoff({timeout_ms:600000, poll_ms?, resume_on:{url_glob?,selector_gone?,text?,js?}, auto_detect_challenge?:bool})`
  -> `{status:"resumed"|"timeout"|"cancelled", matched, url, elapsed_ms, challenge_before}`;
  `--headless` returns a typed error; `challenge_required` from rank 3 carries
  `next_actions` pointing to it.
- Deps: ranks 1 and 3.
- Acceptance: headful fixture gate - `handoff` returns `resumed` only after a
  human (test hook) flips the condition; it returns `timeout` at `timeout_ms`;
  headless returns a typed error.

### 12. `items_from` JSON array source - M
Sources: X1.

- Value: extract N records from embedded/network JSON arrays (SPA grids,
  JSON-LD `@graph`) with per-item field paths.
- API: `extract` option
  `items_from:{kind:"jsonld"|"embedded_json"|"network_json", path:"@graph"|"props.pageProps.products", jsonSource?, filter?}`;
  the field `source:"json"` `jsonPath` becomes relative to the array element;
  DOM fields stay container-scoped.
- Acceptance: a fixture `@graph` of 3 products yields 3 schema items resolved
  per element; a non-array path returns `invalid_arg`.

### 13. Unified output delivery + `structuredContent` - M
Sources: E11, S10.

- Value: machine-readable `structuredContent` matching `outputSchema` on
  every tool, with consistent `save_to`/paging.
- API: every tool gets a non-nil `outputSchema` + `structuredContent` (shared
  envelope `{ok,data,saved_to,truncated,next_offset}` for the rest);
  `save_to`/`max_inline`/`offset`/`max_chars` on snapshot, find,
  navigate-return, batch, run_flow and list_* tools.
- Acceptance: contract test over `ToolDefs()` - all 76 have
  `type:"object"` outputSchema; representative calls validate
  structuredContent against the schema; `save_to` works on
  read/navigate-return/extract/snapshot/find.

### 14. Policy engine + permission profiles - M
Sources: R1.

- Value: a fail-closed operator policy file that can only narrow flags, for
  tools, hosts, paths, secrets and limits.
- API: `--policy <kite.policy.json>`:
  `{version:1, tools:{allow|deny}, hosts:{allow|deny,allow_private_net}, paths:{output_dir,upload_roots}, limits:{max_sessions,max_pages,max_body_bytes}}`;
  enforced before dispatch; deny -> `policy_denied` + `next_actions`; reload on
  mtime change; unknown keys fail at startup.
- Deps: ranks 7 and 10.
- Acceptance: a denied `extract` returns `policy_denied` and the handler never
  runs; `hosts.allow` blocks other hosts; the policy cannot turn on
  `allow_private_net` when the CLI left it off; a bad key exits non-zero.

### 15. Step output piping - M
Sources: E8.

- Value: `run_flow` steps consume earlier results (`{{steps.0.items.0.title}}`),
  so flows become pipelines, not macros.
- API: `run_flow.steps[].args` strings interpolate
  `{{steps.N.<jsonpath>}}` and `{{steps.last.text}}`; optional
  `outputs:{name:"{{...}}"}`; an unresolved reference fails as `invalid_arg`
  before side effects. No expressions, no eval.
- Deps: ranks 13 and 16.
- Acceptance: flow `[extract -> fill(value:"{{steps.0.items.0.title}}")]` fills
  the extracted title; an unknown path fails before any navigation.

### 16. Dry-run / preview for `batch` + `run_flow` - S-M
Sources: E4.

- Value: catches a typo'd tool/args, unresolved `{{}}` or policy denial before
  any page mutation.
- API: `batch({dry_run:true,steps})` / `run_flow({dry_run:true,steps})` ->
  `{valid, steps:[{index,tool,args_validated,warnings[],resolved_args?}], errors:[{index,path,message}], policy:{allowed,denials[]}}`;
  no browser session is created; reuses `validate.go` and `--policy`.
- Deps: ranks 14 and 15.
- Acceptance: `batch({dry_run:true})` with arg `click.selectr` returns the
  step index and path and no browser/navigation happens; a valid plan returns
  `valid:true` with no browser launched.

### 17. Subresource + WebSocket SSRF hardening - M
Sources: S12.

- Value: a malicious page opened by an agent cannot probe loopback/private
  services via fetch/XHR/EventSource/WS, including while routes are
  registered.
- API: behavior behind the existing `--allow-private-net` (default off):
  validate every paused request even when routes exist (today
  `fetchEnableParamsForRoutesAndPolicy` only adds `Document`) and guard
  `new WebSocket` / `EventSource` hosts.
- Acceptance: fixture JS doing `fetch`, `EventSource` and `new WebSocket` to
  loopback is all blocked under default flags and all allowed with
  `--allow-private-net`; existing route tests pass with policy on.

---

## Wave 3 - Later (4-6 months)

Crawl scale and the last common widget gap. Both crawl items are L and can
slip without blocking the earlier 17.

### 18. Checkpointed streaming crawl - M-L
Sources: X5.

- Value: long paginated crawls survive interruption - resume, append JSONL,
  continue on page error, stop on repeated items rather than repeated URL.
- API: `extract.pagination` adds `resume_from?:path|true`,
  `append_to?:"file.jsonl"`, `continue_on_page_error?:bool=false`,
  `stop_on_repeat_items?:bool`, checkpoint file
  `{cursor,page,seen_hashes,written_path,lines}`; precedence fixed so
  click/cookie pagination (same URL) is not stopped by `stop_on_same_url` /
  `stop_on_no_new_items`.
- Acceptance: a 5-page fixture interrupted after page 2 resumes and writes the
  remaining items exactly once into JSONL; a click-paginated fixture whose URL
  never changes crawls all pages.

### 19. `extract` over multiple URLs - L
Sources: P4.

- Value: one call for N known URLs with per-URL errors and `_url` provenance
  instead of N navigate+extract roundtrips.
- API: `extract({urls:[...], url_concurrency?:1, per_url_timeout_ms?, fail_fast?:false, ...existing schema/pagination})`
  -> `{items:[{...,"_url"}], errors:[{url,code,message}], pages_fetched}`;
  the single-URL path is untouched.
- Deps: rank 18 (optional pagination per URL).
- Acceptance: a 3-URL fixture (200/404/timeout) returns items from the good
  URL plus 2 typed `errors`; the whole call never fails because of one URL.

### 20. `act {action:"choose"}` ARIA combobox - S-M
Sources: W9.

- Value: fill ARIA combobox/listbox widgets that native `select_option`
  cannot touch.
- API: `act.action` adds `"choose"`; args `ref|selector|text` (combobox),
  `value` (option accessible name), `exact?:bool`, `timeout_ms`; expand ->
  wait option -> select -> verify value; same act diff shape.
- Acceptance: fixture `role=combobox` + `role=listbox`/`option` (no
  `<select>`) selects "Hà Nội"; the virtualized list works via keyboard; a
  closed combobox returns `element_not_actionable`.

---

## Honorable mentions (not picked)

| Candidate | Effort | Why not now |
|---|---|---|
| Retry policy per step | M | Real pain, but adds config surface; wait for evidence after piping (15) and dry-run (16). |
| `expr` source + transform gaps | M | Regex/transforms cover most cases; a mini-parser is a maintenance sink until field reports justify it. |
| `checkpoint` save/restore for long flows | M | Overlaps the crawl checkpoint (18) and `save_state`; worth it only with a shared resume format. |
| Screenshot targeting/delivery | S | Good QA polish, but should ride the output contract (13) rather than be its own pick. |
| Dual-era MCP protocol upgrade | M | Cheap insurance when a client actually sends stateless `_meta` / `server/discover`; legacy `initialize` still negotiates three revisions. |

## Rejected

| Candidate | Reason |
|---|---|
| Crash recovery / session self-heal | Already shipped (`TestMCPCrashAutoRecovery`, liveness API). |
| `confirm` guarded actions | New cross-call token state machine + per-click friction; dry-run (16) + policy (14) + audit (7) cover irreversible-action safety with smaller surface. |
| `follow` detail-page enrichment | L, overlaps multi-URL extract (19) + crawl checkpoint (18); revisit when list->detail demand is measured. |
| Role/name locators everywhere | A second addressing model parallel to refs; stale-ref recovery (4) re-resolves by role+name inside the retry, so one model stays. |
| Streamable HTTP transport | Local-first, single-user, no hosting; L plus a new bearer/session/shared-profile security surface; stdio per client is the product. |
| Secret refs + passphrase-encrypted state | Real but deferred: state files are path-confined; keychain is OS-specific new surface; revisit after policy (14) + audit (7). |
| Persistent task queue | Over-engineering for one local agent; the client owns orchestration; crawl checkpoint (18) covers long crawls. |
| Resource quotas + backpressure | Hosted multi-tenant concern; `rate_limited`/`retry_after` already exist; no local queue to protect. |
| `watch` baselines + change detection | Needs a scheduler/hosting; local cron + `read --diff` + crawl (18) cover monitoring. |
| WebAuthn virtual authenticator | Niche passkey QA audience; sizable CDP surface for a small slice of users. |
| Release integrity, fuzz corpus, benchmark gate, version drift guard | CI/release hygiene, not agent-workflow value. |
| Frame-arg parity | Demoted: frame-scoped snapshot refs are already actionable (`TestIframeClick`). |

## Conflicts resolved

- Duplicates merged: handoff (A1/W1/E7), challenge wait (A4/P2), retry
  (A3/E9/W12), secrets (A6/A8/R9/P5), crash (A10/R4), checkpoint (W4/E6),
  output contract (E11/S10), frame parity (A11/S1), HTTP (R7/P8), wait wiring
  (S5/P3), tabs wait (A2/W11).
- `handoff` beats `confirm` and flow checkpoint: it is the unique capability
  (a human solves in the live browser); safety net = dry-run + policy + audit.
- Policy and audit are both kept, sequenced audit Now / policy Next: policy
  alone is unobservable without audit.
- Neither HTTP transport nor the MCP protocol upgrade is picked; if the spec
  break arrives, the protocol upgrade ships before HTTP.
- `items_from` beats `follow`; multi-URL extract (19) beats `follow`:
  flat fan-out with per-URL error isolation is simpler and reuses
  navigate+extract.
- Stale-ref recovery beats role/name locators: one bounded retry over the
  existing ref model beats a parallel locator API.
- `diagnose`, `handoff` and challenge `wait` are all kept with distinct
  roles: wait fails fast, diagnose classifies, handoff pauses/resumes;
  `next_actions` chains wait -> diagnose -> handoff.
