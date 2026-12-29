# Kite Error Codes

Every tool error returned by `kite-mcp` carries a stable `code`, plus optional
`retryable`, `hint`, `retry_after_ms`, `issues`, `next_actions` and `docs_url`
in its `structuredContent`. `next_actions` is a list of
`{kind, tool?, args?, reason}` entries: `kind` classes the remedy
(`fix`, `retry`, `refresh`, `inspect`, `wait`) and `tool` names the MCP tool
that can carry it out.

The sections below are the anchors used by `docs_url`
(`...#<code>`). An agent should read `next_actions` first, then this page for
context.

## invalid_arg

The arguments do not match the tool contract: unknown parameter, wrong type,
missing required field, or an impossible combination.

**Next step:** fix the call. Do not retry unchanged.

## not_found

The requested element, file, session or resource does not exist.

**Next step:** inspect the current page or state (`snapshot`), then retry
against what actually exists.

## timeout

The call exceeded its deadline or a waited-for condition never became true.

**Next step:** retry with a larger `timeout_ms`, or wait for the slow step to
finish first.

## canceled

The call was canceled by the client (`notifications/cancelled`) or the context.

**Next step:** do not retry. Start a new call if the work is still wanted.

## page_closed

The page or tab is gone.

**Next step:** list tabs and switch to or open an active page.

## target_destroyed

The CDP target (tab, frame or worker) was destroyed, often after a crash or
navigation.

**Next step:** list tabs, switch, and take a fresh snapshot.

## navigation_failed

Navigation failed: bad URL, DNS error, connection refused, or a network
failure.

**Next step:** check the URL and retry; transient network failures are common.

## element_not_actionable

The element exists but cannot be acted on: hidden, obscured, outside the
viewport, disabled, inert or read-only.

**Next step:** re-inspect it, wait for it to become visible and stable, or pass
`force: true` only when the risk is understood.

## stale_ref

The `eN` reference points at an element from an older snapshot (the DOM
changed).

**Next step:** take a fresh snapshot and retry with the new ref. Actions with
`auto_recover` do the first re-resolution themselves and report `recovered`.

## policy_denied

An operator or network policy blocked the call: private network address,
denied host, disallowed tool, or unsafe browser argument.

**Next step:** do not retry. Choose an allowed target or ask the operator to
change the policy.

## option_not_found

`act` with `action:"choose"` could not find an ARIA option matching `value`.
The message and structuredContent `candidates` list the visible option labels.

**Next step:** retry with one of the visible labels, or set `exact:true` when a
unique exact match is required.

## path_rejected

A file path escaped the allowed output or upload root, or a sensitive filename
was blocked.

**Next step:** use a relative path inside the configured output directory.

## proxy_failed

The proxy connection or authentication failed.

**Next step:** retry once; if it persists, check the proxy configuration.

## leak_detected

A fingerprint, WebRTC or IP leak check reported a mismatch between the
configured identity and what the page sees.

**Next step:** inspect `fingerprint_report` before continuing.

## challenge_required

A CAPTCHA or anti-bot challenge was detected (Cloudflare, Turnstile,
reCAPTCHA, hCaptcha, DataDome, PerimeterX, or a generic/Vietnamese
verification page). The error also carries `provider` and `kind` fields (for
example `generic-verification` / `captcha`).

**Next step:** use `handoff` so a human can complete the challenge in the
visible browser; `check_challenge` remains available when running headless.
Automatic bypass is opt-in only.

## headful_required

The tool needs a visible browser window for a human to interact with it (for
example `handoff` for CAPTCHA/2FA/OTP), but the server was started with
`--headless`.

**Next step:** restart `kite-mcp` without `--headless` so the browser window is
visible to the human.

## schema_mismatch

The extracted output did not satisfy the requested schema.

**Next step:** read the `issues` list and fix the schema or the field mapping.

## rate_limited

The site or upstream returned 429 / "too many requests".

**Next step:** wait for `retry_after_ms` (when present) and retry with backoff.

## budget_exceeded

A session budget guardrail (`--max-calls`, `--max-bytes-out`, or `--max-wall-ms`,
or the matching `--policy` limit) was reached before dispatching the tool call.

**Next step:** open a new session, raise the configured budget limit, or stop
making further tool calls.

## cdp_error

A Chrome DevTools Protocol error, often a lost execution context or session.

**Next step:** inspect sessions, reconnect, or retry after a refresh.

## internal

An unexpected internal error.

**Next step:** retry once; if it persists, report it with logs and this page.
