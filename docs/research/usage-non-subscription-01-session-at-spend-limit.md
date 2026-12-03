# usage-non-subscription/01: what a Claude session does at the spend limit

Ticket: `gx:usage-non-subscription/01`. gx code read on `main` at 130f7995c. Nothing was changed.
Binary: Claude Code 2.1.334, `/Users/david/.local/share/claude/versions/2.1.334` (Bun bundle, 401383040 bytes).
Byte offsets below are decimal offsets into that file. They point at readable minified JS (or at an embedded
doc string), found with a Python byte search. The binary was never run against an account.
Claims marked (unverified) are read from code, not seen on a screen or in a stream.

## 1. What Claude prints when the gateway refuses at the spend limit

### 1.1 The gateway's own refusal is documented inside the binary

The 2.1.334 binary embeds a gateway reference (the server side, plus a doc string). Both name the exact refusal a
gateway sends when a cap is reached.

- Doc string at offset 357009039 ("Usage-limit headers", "When the cap is reached, reject `POST /v1/messages`"):

  ```
  HTTP/1.1 429
  retry-after: 37800
  x-should-retry: false
  anthropic-ratelimit-unified-status: rejected
  anthropic-ratelimit-unified-reset: 1786147200
  anthropic-ratelimit-unified-overage-reset: 1786147200
  anthropic-ratelimit-unified-overage-utilization: 1
  anthropic-ratelimit-unified-overage-surpassed-threshold: 1
  anthropic-ratelimit-unified-overage-period: daily
  anthropic-ratelimit-unified-overage-disabled-reason: org_spend_cap_reached

  {"type":"error","error":{"type":"billing_error","message":"spend limit reached · resets Aug 8 · request an increase at <url>","details":{"error_code":"spend_limit_reached"}}}
  ```

- Same doc, same offset: "Leave `representative-claim` and `overage-status` off the 429. With them the client composes
  its own 'You've hit your limit' line and drops your message; without them it prints `error.message` as-is (older
  clients too, behind a generic 'API Error' prefix)". `details.error_code` is sent "only when the user's own cap is
  reached"; Claude Code 2.1.274+ passes it to Claude Desktop.
- The embedded gateway's block function at offset 356978628 builds the message: `spend limit reached` when
  `cap_cents` is 0, else `spend limit reached · resets <Mon> <day>` (UTC month and day), plus
  ` · <blocked_message>` when the admin set one. A group-pool budget sends no `details`. If the gateway cannot read
  its counter it sends `spend limit unavailable`. Status 429, header `x-should-retry: false`. The `overage-period`
  is `daily`, `weekly` or `monthly`.
- I cannot tell from the binary whether the Person's Cloud gateway is this gateway. The Person's gateway may word
  `error.message` its own way. The Claude-side handling below holds for any 429 of this shape.

### 1.2 How the client turns that 429 into text

All offsets in 329.5M-329.6M (the error mapper, function `tfs`, called through `n_e` at 329571275-329571800).

- `tfs`, branch `e instanceof Ft && e.status===429` (offset ~329574100-329578000). On a gateway sign-in `F=JBo(Ot())` is
  true (`JBo` is `e||yie()||!1`; `yie()` is `ke()==="gateway"||...`, offset 326518570).
- `z=hKl(e)` (offset 326539511) builds a rate-limit record only if a response header
  `representative-claim`, `overage-status` or the daily-cap flag is present. A gateway that follows the doc sends none,
  so `z` is null. The branch that composes "You've hit your ..." is skipped.
- The body is parsed. `error.message` becomes the text. If it starts `spend limit reached · resets <Mon D>` and the
  `anthropic-ratelimit-unified-reset` header names the same UTC date, the date is replaced by a local time,
  `resets ${ER(resetEpoch, true)}` (offset 329576347). The exact shape of `ER`'s output is (unverified); gx's tests
  show Claude clock forms such as `3pm`, `10:10am (UTC)` and `Dec 5 at 2pm`.
- With the header `anthropic-ratelimit-unified-overage-disabled-reason` present (the doc's refusal has it) and a JSON body, the
  message content is the message string as-is: `spend limit reached · resets <local time> · <gateway text>`. With
  the header absent, the content is `API Error: Server is temporarily limiting requests (not your usage limit) ·
  spend limit reached · ...` (`Dcs` at offset 329555455, `Ju="API Error"` at 319737683). That is the wording older
  clients and a gateway without the header give.
- The message is wrapped with `Hi({content, error:"rate_limit"})` (offset 333833585). That is an assistant message with
  `isApiErrorMessage:true` and `error:"rate_limit"`.
- `n_e` (offset 329571275-329571800) then adds `apiErrorStatus` (429), `apiErrorCode` (= `error.error.details.error_code`,
  here `spend_limit_reached`, via `Ole` at 319741816), `apiErrorType` (= `error.error.type`, here `billing_error`) and
  `requestId`. For `error==="rate_limit"` with a non-retry refusal it tags the message `account_limit`
  (`Zcs`, offset 329572177).
- No retry. `Zcs` (offset 329572177) is true for any `x-should-retry: false`, a `-overage-disabled-reason` header (except
  `fetch_error`/`unknown`), or an error code `enforced_spend_limit_reached` or `contract_spend_limit_reached`. The retry
  function (offset ~330489169) returns "do not retry" for a 429 with `x-should-retry: false`. The two `*_spend_limit_reached`
  strings (offsets 158544478, 158544515, 329572177) appear only in `Zcs`: they get no special wording, only the
  no-retry and `account_limit` treatment.

### 1.3 Stream-json (`-p`) and the TUI

- Both go through the same `tfs`. The text is the same in both.
- `-p --output-format stream-json`: the engine yields an `assistant` event carrying the error text, then a final
  `result` event. For a turn that ends on an API error, `result` has `subtype:"success"`, `is_error:true`, and the
  fields `api_error_status`, `api_error_code`, `api_error_type`, `api_error` and `result: <the error text>`
  (offset 339864281: `is_error:Ge`, `variant:{subtype:"success",api_error_status:Ie,...,result:be}`). So the expected
  values are `api_error_status: 429`, `api_error_code: "spend_limit_reached"`, `api_error_type: "billing_error"`
  (unverified: read from the builder, not captured from a stream). `error_during_execution` is used only for
  failures before the turn (offset 339852622, 325200712).
- Interactive TUI: the same assistant error message is drawn in the conversation and written to the transcript
  `.jsonl` as an assistant line with `isApiErrorMessage`, `error`, `apiErrorStatus`, `apiErrorCode`, `apiErrorType`
  (field list at offset 152388765). The TUI session stays alive and idle; the turn ends. How the TUI styles the line
  (colour, prefix) is (unverified).

### 1.4 Does it differ from a subscription limit message?

Yes, in text, and in the gateway-doc case not in the error kind.

- Subscription (unified-limit headers incl. `representative-claim`): `q()`/`Xt()` at offset 326538790 build
  `You've hit your ${limit}${suffix}`, with limits `5-hour limit`, `weekly limit`, `Opus limit`, `Sonnet limit`,
  `usage credit limit` (`HGe`, offset 326518570 region), and the spend-cap names `org's monthly spend limit`,
  `individual spend limit`, `channel's monthly spend limit`, `team's pooled group budget`, `monthly spend limit`
  (offsets 326515982, 326530513). Example: `You've hit your session limit · resets 3pm`.
- The same builder is used on a gateway only if the gateway sends `representative-claim` or `overage-status`; then the
  text is `You've hit your <name> ...` and the gateway's own message is dropped (doc at offset 357009039).
- Gateway default (no claim header): no `You've hit your` prefix at all. The text starts `spend limit reached`.
- Error kind is the same in both: `error:"rate_limit"`, `apiErrorStatus:429`.

## 2. What gx does with it today

### 2.1 Does gx's detection match the text?

- `claudeui.DetectRateLimit` and `rateLimitMessagePattern` (`agentrunner/claudeui/ratelimit.go:19`, `:46`) match only
  `hit your (session|usage|weekly|N-hour) limit` and `(session|usage|weekly|N-hour) limit reached`. The gateway default
  `spend limit reached · resets ...` does not match (`spend limit reached` has no `session|usage|weekly|N-hour` word
  before `limit`). `hit your monthly spend limit` and `individual spend limit` do not match either.
- `DetectRateLimit` has no caller outside its own tests (`rg DetectRateLimit` finds only `ratelimit.go` and
  `ratelimit_test.go`). It is not the live detector.
- The live detector reads the transcript, not text. `transcript.LastLimit` (`transcript/api_error.go:85`) returns the
  newest limit that nothing later ended. `APIError.RateLimited()` (`api_error.go:26`) is `Error=="rate_limit" ||
  Status==429`. The spend-limit refusal has both, so it counts. `harness.PidWatcher` (`harness/claudepid.go:517`)
  stores it as `rateLimit`, and `PidWatcher.Status` (`claudepid.go:~572-584`) reports `State: RateLimited` with
  `Message` set to the error text, whenever the agent is not Blocked.
- Reset time: `nativerunner.Pty.RateLimit` (`nativerunner/pty_usage.go:15-45`) runs `claudeui.ResetToken` and
  `SecondsUntilReset` on the message. `resetTimeTokenPattern` needs `resets [at] [Mon D at] <clock>am/pm`. A message
  with a clock after "resets" parses. A message with only a date (`resets Aug 8`) does not, and the fallback
  `usageRecordReset` (`pty_usage.go:67-90`) reads only `five_hour` and `seven_day` windows at 98% or more from the
  statusline record, so on a gateway it returns zero. Zero reset means "unknown".

### 2.2 What happens to the ticket's session

Held, not paused, not failed, not retried by a new run. Path (ralph loop, PTY runner):

- `ralphloop/lifecycle.go:~369`: after each wait, `supervise.RunnerRateLimit` asks the runner; if limited it calls
  `supervise.HoldRateLimit` before any blocked-pause or finish check.
- `HoldRateLimit` (`ralphloop/supervise/ratelimit_hold.go:85`): emits `IterationPaused` with kind `PauseRateLimit` and
  reason `rate limit detected` (plus `, resets <RFC3339>` if the reset parsed), logs the `paused-rate-limit` event, and
  marks the run via `onRateLimit(true, resetAt)` -> `Registry.MarkRateLimit` (`server/runs/registry.go:~536`).
  It sends no nudge and files no question ticket.
- Wait: reset known -> until reset + 60 s (`RateLimitResetBuffer`); reset unknown -> `RateLimitPollInterval` = 5 min.
  `sleepRateLimit` (`ratelimit_hold.go:35`) rechecks every 15 s whether the runner still reports a limit and ends
  early if not.
- After the wait it sends the prompt `continue` to the live session, waits for the turn, and asks again. If the turn
  fails with the same refusal, the loop holds again. It repeats with no cap on attempts (no limit visible in
  `HoldRateLimit`). When a turn ends without a limit, it calls `onRateLimit(false, ...)`, emits `IterationResumed`
  and goes on.
- Restart: `Reclaimer.holdIfRateLimited` (`server/sched/reclaim.go:~248`) re-marks a reclaimed run the runner reports
  limited. The mark is not stored.
- Queue session card: `server/queue/queueagents.go:~72` shows state rate-limited (`wire.SessionRateLimited`,
  `server/wire/sessions.go:75`) for a held run, with no failure.
- The Claude spend limit does not lift on its own after "continue" as a rule gx can know: gx has no spend reading, so
  each cycle costs one refused request every 5 min while the limit stands. The gateway's refusal carries `retry-after`
  and a reset in the headers, but gx reads only the transcript text (`APIError` has `Error`, `Status`, `Message`,
  `Timestamp`; no headers, no `apiErrorCode`).

## 3. How the usage gate holds a claim and how it shows in the web UI

### 3.1 Two holds, both in `Explainer.ClaimHold`

`ClaimHold` (`server/sched/explainer.go:~110`) decides whether a ticket of a harness may be claimed:

1. `Registry.RateLimitHeld(agent)` (`server/runs/registry.go:581`): any run of that harness held by section 2. Verdict
   `RateLimitVerdict(reset)` = `rate-limited` or `rate-limited: resets <RFC3339>` (`server/sched/verdicts.go:57-62`).
   So a spend-limit hold on one running ticket already holds every new Claude claim, because the gate keys on the
   harness, not the reason.
2. If the ticket has no answered session: `Limits.UsageGate(agent, now)` (`server/limits/usagesample.go:213`).
   It returns the verdict `Claude usage: <pct>% of the <name> limit, resets <RFC3339>` when `limitWindow` finds an
   unlifted window with `UsedPercentage >= nativerunner.UsageLimitPercent` (98, `nativerunner/usage.go:11`) whose
   reset is still ahead. The windows are only `5-hour` and `weekly` (`atLimitLocked`, `usagesample.go:~148-160`).
   `UsageRecord` has only `FiveHour` and `SevenDay` (`nativerunner/usage.go:26-30`), read from the statusline payload.
- The same gate also refuses a person-started relaunch: `server/ticketwrite/verbs.go:~105` returns
  `queue.Refusal(wire.ReasonUsageLimit, verdict)` when an actor starts it.
- The binary does emit a spend limit to the statusline: for `ke()==="gateway"` with `rn.overage` set, the statusline
  JSON gets `rate_limits.spend_limit: {used_percentage, resets_at, used_usd?, limit_usd?, period?}` (offset
  329108619-329110131; `used_usd` and `limit_usd` only when the currency is USD and the gateway answered
  `/api/oauth/usage`). gx's `UsageRecord` does not read `spend_limit`, so `UsageGate` never sees it: on a gateway
  machine the usage gate holds nothing for the spend limit today. (If a gateway sets no `five_hour`/`seven_day`, those
  windows are absent too.)
- "Extra usage does not lift it" (`UsageGate` doc comment). A Person's override lifts the harness until its gating
  windows reset (`usageOverride`, `usagesample.go:~232`, `POST /v1/usage/override`). It lifts `UsageGate` only, not the
  rate-limit hold of section 2.

### 3.2 Web UI

- The verdict string reaches the web as `PendingRow.verdict`/`reason` and is drawn by `VerdictLine`
  (`webui/src/verdict.tsx`), which prints it as grey 13px text (`data-verdict`). Used by `epic/EpicPage.tsx`,
  `epic/TicketCard.tsx` and `ticket/TicketPage.tsx`.
- `verdictText`/`launchOrVerdictText` print `<verdict>` or `<verdict>: <reason>`. The rate-limit hold reads
  `rate-limited` or `rate-limited: resets <RFC3339>` as the verdict, with no reason.
- Usage-gate holds start with `VerdictUsagePrefixClaude` (`"Claude usage: "`, `server/wire/verdicts.go:19`; the generated
  constant in `webui/src/generated/server`). `usageHarness` (`verdict.tsx`) matches that prefix and `VerdictLine` adds an
  `Override` button that posts `{harness}` to `/v1/usage/override`. A refusal shows as dim text next to it
  (`data-usage-refusal`). The `rate-limited` verdict has no prefix match and no Override button.
- The queue session card for a held run is `SessionRateLimited` ("rate-limited", `server/wire/sessions.go:75`).
- ADR 0042 (few pauses, all recoverable from the web) is not met by the rate-limit hold as it stands for a spend
  limit: the hold names no web button that ends it (the usage Override does not lift it). Not checked against the
  ADR text; recorded as a fact for the design.

## 4. Open facts the binary cannot give

- The Person's Cloud gateway's exact 429 body and headers (does it send the `*-overage-disabled-reason` header, a
  `representative-claim`, `details.error_code`, a clock-time reset?). The gateway doc in the binary is a reference,
  not proof.
- The exact local-time wording `ER(..., true)` yields.
- A captured stream-json `result` line and a TUI frame at the limit. Needs a real run at the limit (do not provoke).
