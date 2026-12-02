# fresh-limit/07: failure modes and extra limits of the two timed readings

Ticket: `gx:fresh-limit/07`. Real runs on 2026-12-02 with `claude` 2.1.334 and `codex-cli` 0.172.0 on macOS.
Every probe used fresh empty `CLAUDE_CONFIG_DIR` / `CODEX_HOME` folders. The Person's real
`~/.claude` and `~/.codex` were not used.

## Limits of this research (read first)

- **The Person's real Claude login was not probed.** The run was blocked by the permission
  classifier, so there is no live `usage_report` text and no timing under load with a real login. What
  we know about the logged-in shape comes from the Claude binary's own schema (section 2) and from ticket 01's real
  API read. Run probe 2 once by hand if the live text is needed.
- "Logged in but failing" was simulated with a fake OAuth credentials file (Claude) and a fake
  `auth.json` (Codex). The server really answered 401 for the Codex fake; for Claude the fake
  only proves the "fetch failing" shape.
- Timings under load use fake credentials, so they are not the 4.5 s of a real run (ticket 03).

## 1. Claude `claude -p /usage ...` when it fails

Command (ticket 03): `claude -p /usage --output-format stream-json --verbose --safe-mode
--no-session-persistence --strict-mcp-config --tools ""`, stdin from `/dev/null`, `timeout 60`.

| Case | Exit | Time | stderr | `usage_report` | `result` text |
|---|---|---|---|---|---|
| Logged out (empty config dir) | 0 | 0.51 s | empty | **absent** | cost text: `Estimated cost: $0.0000 ... Usage: 0 input, 0 output ...` |
| Logged out + unreachable proxy (`127.0.0.1:9`) | 0 | 0.29 s | empty | **absent** | same cost text |
| Fake login, network up (token rejected) | 0 | 1.27 s | empty | present, `rate_limits: null` | `You are currently using your subscription to power your Claude Code usage` |
| Fake login + unreachable proxy | 0 | 0.67 s | empty | present, `rate_limits: null` | same subscription text |
| Fake login + proxy that accepts and never answers | **124** (killed by `timeout 60`) | 62 s | empty | none (only the first `ui_invalidate` line, 202 bytes) | none |

Findings:

- **Exit code is 0 in every failure that returns.** `is_error` is `false`, `subtype` is `success`. gx cannot use the
  exit code or `is_error` to find a failed reading.
- **stderr stays empty.**
- **The only signal is the data.** Failed reading = no `usage_report` field, or `usage_report.rate_limits == null`.
  The `/usage` text differs by case, but is not a stable signal.
- **A hang is real.** With a black-hole network the process never answers; only an outside timeout
  ends it (exit 124 here). gx needs its own timeout and must kill the whole process group. No stray `claude`
  process was left after the kill.
- Output stream shape (4 lines, JSON each): `system/ui_invalidate`, `system/init` (`apiKeySource: "none"` even with a fake subscription login),
  `assistant` (carries `usage_report` when present, `local_command_source`), `result` (`local_command: "usage"`).
  `usage_report` sits on the **assistant** line, not on `result`.
- The fake credentials file was removed by `claude` after the first rejected run in one folder (the second run in the same
  folder behaved like logged out, 0.4 s). A failing login can therefore flip from the "null rate_limits" shape to the
  "no usage_report" shape after one run.

## 2. `usage_report` content and extra limits (from the binary's schema)

Source: the `usage_report` Zod schema (`NWa`) and its descriptions inside the `claude` 2.1.334 binary
(`~/.local/share/claude/versions/2.1.334`, found with `rg -a`). The field is described as "Present only on /usage
results from CLIs new enough to attach it and from claude.ai-subscriber sessions", and the markdown text stays "the
canonical fallback".

```
usage_report: {
  session: { total_cost_usd, total_api_duration_ms, total_duration_ms,
             total_lines_added, total_lines_removed, model_usage },
  rate_limits: null | {
    limits: null | [ {
      kind:      string  // "session" | "weekly_all" | "weekly_scoped" | ... "Classify a row on this, never on a label"
      group:     string  // "session" | "weekly" ...
      percent:   number  // 0-100, share used
      resets_at: string | null   // ISO 8601
      scope?:    { model?: {display_name} | null, surface?: {display_name} | null } | null
      severity:  string  // "normal" | "warning" | "critical"
      is_active: boolean // the row a single-value indicator shows
    } ],
    extra_usage?: { is_enabled, monthly_limit, used_credits, utilization, currency } | null
  }
}
```

- **Extra limits come as fields, not text.** Scoped weekly limits (Opus, Sonnet, and surfaces) are rows with
  `kind: "weekly_scoped"` and `scope.model.display_name` (or `scope.surface.display_name`). gx can parse them
  without reading text. The schema says new meters need no client release, so the row list can grow: gx must
  ignore unknown `kind` values and not crash on them.
- `percent` is documented as a number (ticket 01 saw integers in the API's `limits[]`; the API's top-level `utilization`
  floats are not in this object).
- `rate_limits.limits` is `null` when "the body carried no rows at all", `[]` when the server reported no meters, and
  `rate_limits` itself is `null` "when the CLI could not fetch them (no plan on this lane, or a token without the
  profile scope)" and while "the usage fetch is failing". The schema says explicitly that a stale snapshot is never
  sent here: no old numbers come back in a failure.
- `extra_usage` amounts are in minor units of `currency` (cents for USD).
- **Not confirmed live:** the exact rows for the Person's plan and whether the markdown text is stable enough to parse. It does not
  need to be: the structured twin removes any reason to parse text. Ticket 03's terms note says the shape is
  "experimental", so a format change must also count as a failed reading (section 5).

## 3. Codex `codex app-server` + `account/rateLimits/read`

Driven over stdio with a small JSON-RPC client: `initialize` (id 1), `initialized`, `account/rateLimits/read` (id 2), then close stdin.

| Case | Exit | Time to answer | Response |
|---|---|---|---|
| Empty `CODEX_HOME` (logged out) | 0 | 0.25 s total, read itself under 10 ms | `{"error":{"code":-32600,"message":"codex account authentication required to read rate limits"},"id":2}` |
| Logged out + unreachable proxy | 0 | 0.06 s | same error (checked before any network call) |
| Fake ChatGPT login, network up | 0 | 0.62 s (read 0.38 s) | `{"error":{"code":-32603,"message":"failed to fetch codex rate limits: GET https://chatgpt.com/backend-api/wham/usage failed: 401 Unauthorized; content-type=text/plain; body={... \"code\": \"invalid_issuer\" ...}"},"id":2}` |
| Fake login + unreachable proxy | 0 | 0.08 s | `{"error":{"code":-32603,"message":"failed to fetch codex rate limits: error sending request for url (https://chatgpt.com/backend-api/wham/usage)"},"id":2}` |
| Fake login + proxy that accepts and never answers | no exit (killed by the probe) | **no answer in 45 s** | none; stderr: `failed to refresh available models: request timed out` |

Findings:

- **Errors are JSON-RPC errors on the request, with exit code 0** (the server exits 0 when stdin closes).
  Two codes: `-32600` for logged out ("authentication required"), `-32603` for a failed fetch (network or HTTP status in the message text).
- The `initialize` response and a `remoteControl/status/changed` notification arrive before the answer; the client
  must match on `id`, not take the first line.
- stderr is empty for logged out and for offline; with a rejected token it holds an unrelated models refresh error.
- **A hang is real here too.** A read has no deadline we could observe within 45 s; gx needs its own timeout (and must
  kill the child).
- gx can tell "logged out" from "failed" by the error code, but should not depend on the message wording.

### 5-hour window on Pro or Team: not confirmed

Not read live (no such account here). The schema (`codex app-server generate-json-schema`, 0.172.0, `v2/GetAccountRateLimitsResponse.json`) says:

- `rateLimits` is a snapshot with `primary` and `secondary`, each `{usedPercent: int32 (required), windowDurationMins: int64|null, resetsAt: int64|null}`, both nullable.
- `rateLimitsByLimitId` is a map of snapshots keyed by metered `limit_id` (for example `codex`), so more buckets can appear.
- Snapshot also has `limitId`, `limitName`, `planType`, `credits`, `individualLimit` (spend control), `rateLimitReachedType`.
- `planType` enum: free, go, plus, pro, prolite, promax, team, business, enterprise, edu, ... unknown.

So the protocol has room for two windows, told apart by `windowDurationMins` (300 = 5 h, 10080 = weekly, from ticket 02), but whether a Pro or Team
plan fills `secondary` with a 5-hour window is **not confirmed**. A Plus plan returns only a weekly `primary` (ticket 02). gx must
classify by `windowDurationMins`, not by `primary`/`secondary` position, and must accept `windowDurationMins: null`.

## 4. Time and hangs under load

- Two `claude -p /usage` runs at once (fake login): 1.19 s and 1.22 s, both exit 0.
- Six at once: 0.40 to 1.35 s, all exit 0. Two at once while 12 busy loops saturated all 12 cores: 0.43 s and 0.49 s, exit 0.
  These are the fast failure paths, not the 4.5 s real run of ticket 03, so they show no slowdown from load but do not measure it for a real login.
- Hang: only with a network that accepts and never answers (sections 1 and 3). The `timeout 60` case ran to the limit (exit 124).
  Not seen without that condition in any run.
- Recommendation for the spec (not a decision): a hard timeout per reading (a real Claude run takes 4.5 s, a Codex run about 0.8 s, so for example 30 s),
  kill the process group, and count a timeout as a failed reading.

## 5. What this means for the held questions

- **A failed reading, how to detect:** never by exit code or stderr. Claude: no `usage_report`, `rate_limits == null`, a timeout, or a `usage_report` that does not parse.
  Codex: a JSON-RPC error object, a timeout, or a result with no usable window.
- **Cause (for the failed tooltip):** Claude gives no cause (logged out and offline look alike, and so do "no profile scope" and "fetch failing").
  Codex gives `-32600` (logged out) and `-32603` (fetch failed, with detail in the message).
- **Fallback to old report paths:** a failure returns no number and no stale snapshot, so there is nothing newer to prefer; the old paths
  (statusline, session files) are the only other source and are the known-stale ones (ticket 01).
- **Extra limits:** available as structured rows on Claude (scoped weekly Opus/Sonnet/surface, `extra_usage` spend) and as extra buckets on Codex; showing them is a product choice.
