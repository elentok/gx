## Problem Statement

The limits panel can show a number that is far too high. On 2026-12-01 gx showed 97% for the weekly Claude limit while the real use was 5%. Two things cause it.

- gx only learns a limit when something reports it. Claude numbers arrive when a session's statusline redraws. Codex numbers arrive when a session file gets a new `token_count` line. An idle session sends old numbers again, and a server with no session hears nothing.
- The store keeps the higher of two readings that share a reset time. After one old high report gets in, every real low reading is dropped until the window resets.

The person cannot ask gx for a fresh number and cannot trust the one on screen.

## Solution

gx reads the real 5-hour and weekly limits itself, for Claude and for Codex, on a timer that runs while the server runs. A reading replaces the shown number even when it is lower. Statusline reports and Codex session files no longer change any number.

The limits panel in the web UI shows when each provider was last read ("2m ago") and has a refresh icon next to each provider's title. Either icon starts one reading of both providers right away. While it runs the old number stays and both icons spin. When it fails the read-time text turns red ("failed · 2m ago") and the icon can be pressed again.

The timer reads every 30 minutes, and every 15 minutes while any window of either provider is above 85%.

## User Stories

1. As a person, I want gx to read my real Claude limits by itself on a timer, so that the panel does not depend on a session redrawing its statusline.
2. As a person, I want gx to read my real Codex limits by itself on the same timer, so that an idle Codex session cannot leave an old number.
3. As a person, I want a timed reading to replace the shown number even when it is lower, so that one stale high report cannot lock the panel at 97%.
4. As a person, I want Claude statusline reports to stop changing the number, so that an idle session cannot bring a stale value back.
5. As a person, I want Codex session files to stop changing the number, so that old rollout lines cannot bring a stale value back.
6. As a person, I want the timer to run while the server runs, with no agent and no web page open, so that the number is fresh when I look.
7. As a person, I want gx to read every 30 minutes, so that the number is never much older than that.
8. As a person, I want gx to read every 15 minutes while any window of either provider is above 85%, so that I see a limit close to full more often.
9. As a person, I want the 85% rule to look at the last reading and to mean strictly above 85, so that the rate is predictable.
10. As a person, I want a server start to read right away only when the last attempt is over one interval old, so that restarts do not cause extra readings.
11. As a person, I want "reading…" plus the last saved number only while a reading really runs, and the saved number with its normal age text otherwise, so that the text is never false after a quick restart.
12. As a person, I want to see how old each provider's number is in its title row, so that I know how much to trust it.
13. As a person, I want a refresh icon in each provider's title row, so that I can ask for a fresh number at any time.
14. As a person, I want either icon to read both providers, so that one press updates the whole panel.
15. As a person, I want both icons to spin and be disabled while a reading runs, so that I cannot start a second one by mistake.
16. As a person, I want the old number to stay visible while a reading runs and change only when it succeeds, so that the panel does not flicker or go blank.
17. As a person, I want "just now" in green after a successful reading, so that I see it worked.
18. As a person, I want a failed provider to show "failed · age" in red with an enabled icon, so that I can retry at once.
19. As a person, I want the other provider to keep its own text when one fails, so that one broken source does not hide the other.
20. As a person, I want a failed reading to keep the old number, so that a network error does not wipe the panel.
21. As a person, I want gx to stop a reading after 30 seconds and kill what it started, so that a hung program cannot stay for hours.
22. As a person, I want a failure found from the program's output and not its exit code, so that the silent exit-0 failures of `claude` and `codex` are not missed.
23. As a person, I want a logged-out provider to show the same red failed text, so that I do not need a second state to learn.
24. As a person, I want a missing `codex` program to be skipped without an error, so that a Claude-only machine shows no failure.
25. As a person, I want the 5-hour row missing when the provider has no 5-hour window (a Codex Plus plan), so that the panel shows only real limits.
26. As a person, I want a window that a successful reading does not carry to be cleared, so that the panel shows the real state.
27. As a person, I want a Codex window told apart by its length and not its position, so that a 5-hour window is never shown as the weekly one.
28. As a person, I want scoped weekly limits (Opus, Sonnet), extra-usage credits and unknown limit kinds ignored, so that a new kind from Anthropic cannot break the panel.
29. As a person, I want a window whose reset time has passed to say "reset passed · waiting for the next reading", so that the text names what really happens.
30. As a person, I want the per-row "seen N ago" and the stale styling gone, so that the title-row time is the only age signal.
31. As a person, I want the interval to count from the last attempt, success or failure, and a button press to restart it, so that a broken login does not cause a reading on every tick.
32. As a person, I want a second refresh request from another tab or the command line to join the running reading, so that two requests never start two processes.
33. As a person, I want every open web tab to show "reading…" and spinning icons together, so that the panel agrees across tabs.
34. As a person, I want a command-line verb to start a reading and print one line per provider, so that I can script it and check it from a terminal.
35. As a person, I want only timed readings to feed the limit history and the burn chip, so that a stale report never adds burn.
36. As a person, I want a timed reading lower than the stored number to move the burn baseline down to it, so that the burn chip stays honest.
37. As a person, I want gx never to read, save or renew my login token, so that gx holds no credentials.
38. As a person, I want the panel to say nothing about the TUI and the refresh to work from the web UI alone, so that the web UI is a complete place for this.
39. As a person, I want the empty state to stay when a reading fails and no number was ever saved, so that no red text appears with nothing to refresh.
40. As a person, I want gx to read only the server's own Claude and Codex accounts, so that the behaviour is the same as every other part of gx.

## Implementation Decisions

### Reading source, Claude

gx starts `claude -p /usage --output-format stream-json --verbose --safe-mode --no-session-persistence --strict-mcp-config --tools ""` in the background, with stdin from `/dev/null`, and reads the `usage_report` field on the `assistant` line of the JSON stream. There is no PTY runner and no screen parsing. The run makes no session, uses no tokens and writes no `history.jsonl` line. Measured on 2026-12-01: about 4.5 s, 2.8 s user plus 1.1 s system processor time, 344 MB peak memory per run. gx never reads, saves or renews the login token: `claude` does that itself.

Rejected: the `get_usage` control request (no official doc names it); a PTY `/usage` (needs a session and screen parsing, about 300 MB); a direct call to the OAuth usage address (gx would handle the token).

### Reading source, Codex

gx starts `codex app-server` for each reading, sends `initialize`, then `initialized`, then calls `account/rateLimits/read`, reads `usedPercent`, `windowDurationMins` and `resetsAt`, and stops the child after the read. No long-lived process. The client matches replies on `id`: the `initialize` result and notifications arrive first. About 0.8 s for spawn plus first read, no quota used and no session file left (research ticket 02, real run). Codex reads its own login, so gx never touches the token.

Rejected: `/status` in a terminal (screen parsing, shows "left" not "used", leaks the email); the direct HTTP call to `wham/usage` (unofficial, gx would hold the token).

### The `usage_report` shape (experimental)

The shape below comes from the schema inside the claude 2.1.334 binary. A live report was not read (the probe of the real login was blocked), and the field is documented as experimental. A change of shape must count as a failed reading.

```
usage_report: {
  session: { total_cost_usd, total_api_duration_ms, total_duration_ms,
             total_lines_added, total_lines_removed, model_usage },
  rate_limits: null | {
    limits: null | [ {
      kind:      string   // "session" | "weekly_all" | "weekly_scoped" | ...; classify on this, never on a label
      group:     string   // "session" | "weekly" ...
      percent:   number   // 0-100, share used
      resets_at: string | null   // ISO 8601
      scope?:    { model?: {display_name} | null, surface?: {display_name} | null } | null
      severity:  string   // "normal" | "warning" | "critical"
      is_active: boolean
    } ],
    extra_usage?: { is_enabled, monthly_limit, used_credits, utilization, currency } | null
  }
}
```

(This is the schema from the research, not a prototype.) `kind: "session"` is the 5-hour window and `kind: "weekly_all"` is the weekly window. Every other kind, scoped rows and `extra_usage` are ignored. `rate_limits` is `null` when the CLI could not fetch (no plan, no profile scope, a failing fetch) and the schema says no stale snapshot is sent then.

Codex: the response has `rateLimits.primary` and `rateLimits.secondary`, each `{usedPercent, windowDurationMins | null, resetsAt | null}`, both nullable. A window with `windowDurationMins` 300 is the 5-hour window and 10080 is the weekly window. Position does not matter. Other durations and `rateLimitsByLimitId` buckets are ignored. A Plus plan returns only a weekly window. Whether a Pro or Team plan returns a 5-hour window is not confirmed live: the position-free rule handles both.

### What is a failed reading

Failure is found from the output and never from the exit code (both programs exit 0 on every failure that returns). A failed reading is any of:

- Claude: no `usage_report` (logged out, 0.3 to 0.5 s); `usage_report.rate_limits` is `null` (rejected token or no network, 0.7 to 1.3 s); `rate_limits.limits` is `null` (the body carried no rows; `[]` is not a failure); an unparseable shape; a timeout.
- Codex: a JSON-RPC error on the read (-32600 logged out, about 0.25 s; -32603 fetch failed, 0.08 to 0.6 s); an unparseable shape; a timeout.

A reading that returns no usable window is a success only when the response is well formed (see "A missing window").

### Timeout

gx stops each reading after 30 s. For Claude it kills the whole process group. For Codex it kills the child. A network that accepts and never answers hangs `claude` for 60 s or more and `codex` for 45 s or more. A timeout counts as a failed reading.

### Timer and interval

One shared timer covers both providers. The interval is 30 minutes, or 15 minutes while any window of either provider, as last read, is above 85% (strictly above). The 85% rule is checked after each reading. At the fast rate the cost is at most about 96 Claude runs and about 380 s of processor time a day. At the slow rate it is about 48 runs and about 190 s.

The interval counts from the last attempt, success or failure. A button press restarts it at whichever rate applies. So a provider that fails for good (logged out) is retried once per interval and never on every tick. The timer runs whenever the gx server runs, with no agent and no web page needed.

gx saves the time of the last attempt. After a server restart it reads right away only if that time is over one interval old. Each provider's displayed age comes from its own last accurate reading, saved too. An accurate reading is one gx took itself.

A provider with no binary (no `codex`, or no `claude`) is skipped, with no error. It never counts as a failure and never restarts or shortens the timer by itself.

The timer is an idle cost: it starts a subprocess every interval. The `idle-cost-audit` skill applies. The server checks the due time with one timer wake-up per interval and no polling loop.

### The merge rule

Only timed readings change the shown Claude and Codex numbers. The Claude statusline report route and verb (`gx claude report-limits`) stay, but become a no-op that still exits 0, so old statuslines do not break. The Codex session files change no stored limit window, no limit history sample and no burn. Neither is ever a fallback. The server removes `LimitsStaleAfterSeconds` (`server/wire/limitsstore.go`), the web `isStale` and `seenAgo` helpers, and the "stale window confirmed" event branch (`server/limits/limitsevents.go`): they served only the "seen N ago" marker.

A timed reading replaces the stored window even when lower, and whatever its reset time (earlier or later), because it is the real state (research saw a mid-window reset). Samples already saved stay as they are. The burn baseline moves down to a lower reading.

### A missing window

A successful reading is the full state. A window the reading does not carry is cleared, and the panel shows only the rows it has. A Codex Plus plan therefore shows no 5-hour Codex row. A skip (no binary) clears that provider's stored windows, so its section hides as it does today with no windows (`hasWindow` in `webui/src/usage/LimitsBlock.tsx`); a number from a binary that later disappeared does not stay forever.

### After a start and with no saved number

"reading…" shows only while a reading really runs (this supersedes ticket 08's wording). After a start that reads at once, each provider shows "reading…" plus the last saved number until the reading ends. After a start that does not read (the last attempt is under one interval old), the panel shows the saved number with its normal age text. The saved number from before this feature (stored from statusline reports) is shown once in this way: a one-time carry-over, not a fallback. Until the first timed reading succeeds, the carry-over window's stored `received_at` is its age, also in the failed text ("failed · age"). If a reading fails and no number exists at all, the existing empty state stays, with no failed text and no icon (there is no row to hold them). The panel never shows a number from a statusline report or a Codex session file once a timed reading exists.

### Refresh route and verb

A new write route, web-allowed, starts one reading of both providers and returns when it ends, with one result per provider. A second request while a reading runs (another tab or the command line) joins the running reading and returns when it ends: no second process starts. The route is a button press for the interval (see Timer).

The route has a CLI verb, as the route table requires (the route-to-verb table test). The implementer picks the verb name. It waits for the reading, prints one line per provider (the percent, or "failed"), and exits 0 when at least one provider succeeded and 1 when none did. A provider that was skipped (no binary) prints a "skipped" line and does not count as a success.

### Read state in the usage summary and events

The usage summary gains, per provider, the time of its last accurate reading, a failed flag and the server-wide "reading" flag. The server emits an event when a reading starts and when it ends, so every web tab shows "reading…" and spinning icons together. The implementer picks the field and event names.

### The limits panel

The refresh control and read time live in the web limits panel (the Block in the popover), in each provider's title row, on the right. The tray's bars need no control.

- **Layout.** Each title row ("Claude limits", "Codex limits") gets a read-time text and a refresh icon button (Lucide `refresh-cw`, the app's icon library). No text label and no panel footer. The button's accessible name and tooltip are "Refresh Claude usage" and "Refresh Codex usage".
- **One action, two sources.** Either icon starts the one reading of both. While it runs both icons are disabled and spin, and both read-time texts say "reading…".
- **Read-time text.** `2m ago` (faint) when idle, `reading…` while running, `just now` (green) after success and then back to the age. It shows the time of the last accurate reading of that provider, not of the last click.
- **Numbers.** The old number stays while a reading runs and is replaced only on success.
- **Failed.** The failing provider's text turns red: `failed · 2m ago` (the age of the number still shown). Its icon is enabled and a click retries. The other provider keeps its own text. A logged-out provider shows the same red text, with no special wording.
- **Per-row age.** The per-row "seen N ago" text and the stale styling go away. A window with a past reset time shows "waiting" with the line "reset passed · waiting for the next reading".
- **Tokens.** New parts use `text.faint`, `tone.done.fg`, `tone.deadlocked.fg`, `radii.control` and the xs font size. The approved mock is the look reference (see Verification, Mock states).
- A "today so far" burn text on a row is unchanged.

### Terms risk

No primary source forbids scripted `claude -p` with a subscription login, but the risk is real and is recorded here (research 2026-12-02, ticket 03):

- Consumer Terms section 3 bans access "through a bot, script, or otherwise" except where Anthropic "explicitly permit[s] it".
- The headless docs call `-p` "available as a CLI for scripts and CI/CD", and a support article (Oct 7, 2026) says `claude -p` draws from subscription limits.
- The legal page bans collecting, storing or routing login tokens, not running the unmodified binary. gx never touches the token.
- No official block of scheduled `claude -p` was found. Unverified user reports involve high volume. gx runs at most about 96 times a day.
- Anthropic planned a separate programmatic-use budget for Jun 15, 2026 and paused it.
- The `usage_report` shape is documented as experimental, so an update can break it. A broken shape shows as a failed reading and nothing else.

### Not changed

The usage gate and its override, the budget limits, the tray's bars, the Stats limit burn chart and the history file format keep their behaviour. The gate keeps reading agent session samples.

## Testing Decisions

A good test checks what the person or a client sees: the panel's text and icons, the route's response and the printed verb lines, the saved number after a restart, and how many programs ran. It does not check internal timers or fields.

Seams, with the reason for each:

1. **Server, through servertest, with fake `claude` and `codex` programs on the server's path.** The fakes print a canned `usage_report` stream or JSON-RPC reply, or fail in each way (no field, null rate limits, error, hang). One seam covers both providers, the merge rule, the timer, restart persistence, the join of a second request and the process kill. A test knob sets the interval and the due check, so no test waits 15 minutes. The implementer picks the knob. Prior art: `server/limits` servertest tests and `usage_codex_test.go`.
2. **Reading parsers, as table tests.** The Claude `usage_report` and the Codex reply are pure functions of bytes: every failure shape, unknown kinds, null windows, a missing 5-hour window, both Codex window orders, and a changed shape. Reason: parsing has many shapes and servertest would repeat them slowly. Prior art: `server/limits/usagesample_test.go`.
3. **CLI.** `cmd` test of the refresh verb against a fake server: both succeed, one fails, both fail (exit 1), one skipped. Plus the route-table tests (`TestRouteTableHasCLIVerbs`, `TestWeb_EverythingElseIs404`).
4. **Web, Vitest for the Block.** Props in each mock state, the read-time texts, the spinning and disabled icons, the failed text, the "reset passed" line, no "seen" text, and the empty state with no icon. Gallery entries for each state. Prior art: `webui/src/usage/LimitsBlock.test.tsx`.
5. **Fixture.** A `limits-timed` scenario starts the server with fake `claude` and `codex` programs and seeded limits, with a control file that makes the next reading succeed, fail or hang, and a short interval. It is the one new scenario. The `limits` scenario (the stored mock's look source) stays. Prior art: `limits`, `limit-burn`, `disk-low` control files.

A test that reads the real login, the real network or the real 15-minute timer is not written.

## Verification

A verify ticket runs these against a temporary gx server from `gxfixture`. No entry runs under load: each check runs alone on a fixture server, with fake programs that answer in well under a second, so no run-count window applies. The real run times (about 4.5 s Claude, about 0.8 s Codex) are only measured facts for the timeout and cost notes, and no check runs the real programs. Fake-program names and control files are the implementer's choice.

New scenario to write: `limits-timed` (Testing seam 5), with shapes `fresh` (both providers read, Claude above 85% in one shape), `no-number` (no saved number), `fail-claude`, `fail-both`, `no-codex` (no codex program), `plus` (the Codex fake returns only a weekly window, and the Claude fake returns `weekly_all` with no `session` row, after a seeded Claude 5-hour window) and `hang`. New flows to write, assigned the next free numbers in `webui/e2e/CATALOG.md` by the implementer:

- **Flow A, "Refresh now":** scenario `limits-timed`, `fresh`. Open the limits panel. Check the title rows, the read times, the two icons and their names. Press the Claude icon: both texts say "reading…" and both icons are disabled, the old numbers stay, then the new numbers show with "just now" in green and the numbers may be lower than before.
- **Flow B, "Refresh failures":** scenario `limits-timed`, `fail-claude`, then `fail-both`, `hang`, `no-codex`, `no-number`. Check the red "failed · age" text, the enabled icon, the other provider's own text, the kept number, a retry that succeeds, the 30 s stop (the scenario's short test timeout), the skipped Codex, and the empty state with no icon.
- **Flow C, "Reading windows":** scenario `limits-timed`, `plus`. Check a weekly Codex row only, a Claude reading with no 5-hour row clearing the old row, and the "reset passed" line.
- **Flow D, "Two tabs":** scenario `limits-timed`, `fresh`. Open two pages, press the icon on one: both show "reading…".

Story entries (each lists its own surfaces):

1. Surfaces: server (Go test, seam 1), parser (seam 2), web. Flow A; the Go test shows a fake `claude` run per tick and the number from `usage_report` in the summary. Mock state `done`.
2. Surfaces: server (seam 1), parser (seam 2), web. Flow A; a Codex fake reply replaces the Codex number in the summary. Mock state `done`.
3. Surfaces: server (seam 1), web. Flow A: the numbers go down after a refresh. CLI: the summary verb `gx usage summary` shows the lower number after a reading.
4. Surfaces: server (seam 1), CLI. Go test: with a timed reading stored, `gx claude report-limits` with a higher payload leaves the summary unchanged and exits 0. CLI check: `gx usage summary` before and after prints the same percent.
5. Surfaces: server (seam 1). Go test: a Codex rollout `token_count` line with a higher percent leaves the Codex number unchanged; the `limits`-style rollout append in the catalog is the seeding mechanism.
6. Surfaces: server (seam 1). Go test: a server with no session and no web client makes a reading at the due time (test knob).
7. Surfaces: server (seam 1). Go test: no reading before 30 minutes, one at the due time, using the interval knob.
8. Surfaces: server (seam 1), fixture. Go test with `fresh` Claude above 85%: the next due time is the fast one. Flow A in the high shape shows the number above 85.
9. Surfaces: server (seam 1). Go test: 85% exactly keeps the 30-minute rate and 86% takes the 15-minute rate; the rate is chosen after each reading.
10. Surfaces: server (seam 1). Go test: restart with a last attempt under one interval old makes no reading; restart with an older one reads at once.
11. Surfaces: web, server (seam 1). Own check: start `limits-timed` `fresh` with a last attempt older than the interval and the fake held mid-run; check "reading…" plus the saved numbers, then the new numbers after the fake is released. Second check: restart with a last attempt under one interval old; check the saved numbers with the normal age text and no "reading…". Mock state `reading`.
12. Surfaces: web. Flow A: read-time text in each title row. Mock states `idle` and `done`.
13. Surfaces: web. Flow A: the icons and their accessible names "Refresh Claude usage" and "Refresh Codex usage". Mock state `idle`.
14. Surfaces: web, CLI. Flow A: pressing the Codex icon updates both providers. CLI check: the refresh verb prints one line per provider.
15. Surfaces: web. Flow A: while reading, both icons are disabled and spin. Mock state `reading`.
16. Surfaces: web. Flow A: during the reading the old numbers stay, then change only on success. Mock state `reading`.
17. Surfaces: web. Flow A: "just now" in green after success, then the age. Mock state `done`.
18. Surfaces: web. Flow B, `fail-claude`: red "failed · 2m ago", icon enabled, a press retries. Mock state `failed`.
19. Surfaces: web. Flow B, `fail-claude`: Codex keeps "just now". Mock state `failed`.
20. Surfaces: web, server (seam 1). Flow B: the number is unchanged after a failed reading.
21. Surfaces: server (seam 1), web. Go test with the `hang` fake: the reading ends at the knob-set timeout, the process group is gone, the reading counts as failed. Flow B, shape `hang`: red failed text.
22. Surfaces: server (seam 1), parser (seam 2). Go tests: a fake that exits 0 with no `usage_report`, with `rate_limits: null`, with `rate_limits.limits: null` (and `limits: []` is a success that clears), with a JSON-RPC error, each is a failure. The seam-2 table test lists the same cases.
23. Surfaces: web. Flow B, `fail-claude` with the logged-out fake: the same red text, with no sign-in wording. Mock state `failed`.
24. Surfaces: server (seam 1), CLI, web. Go test and Flow B, `no-codex`: no error, no red text for Codex. After the skip the Codex section is hidden even when a Codex number was stored before. CLI check: the refresh verb prints "skipped" for Codex and exits 0.
25. Surfaces: web, parser (seam 2). Flow C, `plus`: no 5-hour Codex row.
26. Surfaces: server (seam 1), web. Flow C: after a reading with no session row, the 5-hour Claude row is gone.
27. Surfaces: parser (seam 2). Table test: windows 300 and 10080 in both positions, a null duration, and other durations ignored.
28. Surfaces: parser (seam 2). Table test: scoped rows, `extra_usage` and an unknown kind change nothing and do not crash.
29. Surfaces: web (Vitest seam 4), Flow C: a past reset shows "reset passed · waiting for the next reading".
30. Surfaces: web (Vitest seam 4), Flow A. No "seen N ago" text and no stale styling, with a number 3 hours old.
31. Surfaces: server (seam 1). Go test: a failing provider is retried once per interval; a button press restarts the interval; a failure counts as an attempt.
32. Surfaces: server (seam 1), CLI. Go test: two refresh requests during one run start one fake process and both return. CLI check: two refresh verbs in parallel print the same lines.
33. Surfaces: web, server events. Flow D: both tabs show "reading…" and spinning icons together.
34. Surfaces: CLI. Check: the refresh verb prints one line per provider and exits 0 with one success, 1 with none (`fail-both`).
35. Surfaces: server (seam 1). Go test: a statusline report adds no history sample and no burn; a timed reading does.
36. Surfaces: server (seam 1), web. Go test: a lower timed reading moves the burn baseline down; the burn chip on the panel does not show negative burn.
37. Surfaces: server (seam 1). Go test: the fake programs' arguments and environment show gx passes no token; the server code never reads the credential files. Source check: no Keychain or credentials path in the reading code.
38. Surfaces: web. Flow A and B: every control and state is in the web UI. Check the panel and refresh copy for the word "TUI": none.
39. Surfaces: web. Flow B, `no-number` with a failing fake: the existing empty state, no red text and no icon.
40. Surfaces: server (seam 1). Go test: the fake programs see the server's own `HOME`, `CLAUDE_CONFIG_DIR` and `CODEX_HOME`, and no other folder is read.

**Mock states**

The stored mock's accessible names are lowercase ("Refresh claude usage"). The spec's capitalised names "Refresh Claude usage" and "Refresh Codex usage" win; the mock stays unchanged.

Stored mock: `$(gx tickets root)/fresh-limit/mocks/06-refresh-now-button-mock.html` (one file). Look source: the real panel in the running `limits` fixture. Fixture scenario `limits-timed` (new, listed above) with the fake programs held in the state each line names.

- `idle`, state of the stored mock `$(gx tickets root)/fresh-limit/mocks/06-refresh-now-button-mock.html`, 280 px, scenario `limits-timed` shape `fresh`: parts `panel`, `claude-read-time` ("2m ago"), `claude-refresh-button`, `codex-read-time`, `codex-refresh-button`.
- `reading`, state of the stored mock `$(gx tickets root)/fresh-limit/mocks/06-refresh-now-button-mock.html`, 280 px, scenario `limits-timed` shape `fresh` with the fake held mid-run: parts `panel`, `claude-read-time` ("reading…"), `claude-refresh-button` (disabled, spinning), `codex-read-time` ("reading…"), `codex-refresh-button` (disabled, spinning).
- `done`, state of the stored mock `$(gx tickets root)/fresh-limit/mocks/06-refresh-now-button-mock.html`, 280 px, scenario `limits-timed` shape `fresh` after a successful reading: parts `panel`, `claude-read-time` ("just now", green), `claude-refresh-button`, `codex-read-time` ("just now", green), `codex-refresh-button`.
- `failed`, state of the stored mock `$(gx tickets root)/fresh-limit/mocks/06-refresh-now-button-mock.html`, 280 px, scenario `limits-timed` shape `fail-claude`: parts `panel`, `claude-read-time` ("failed · 2m ago", red), `claude-refresh-button` (enabled), `codex-read-time` ("just now"), `codex-refresh-button`.

## Self-decided design questions

- **Which timestamp the restart check uses.** The last attempt, as the interval counts from it. Reason: ticket 09 counts the interval from the last attempt, and a restart must not retry a failing login at once.
- **A skipped provider and the exit code.** "Skipped" does not count as a success. Reason: exit 0 means a real reading happened.
- **Where the 85% check looks.** At the last stored windows of both providers, including a window cleared by a reading (a cleared window counts as 0). Reason: the rule says "as last read".
- **Is a successful reading with no windows at all a success?** Yes, when well formed (`rate_limits.limits` is `[]` or Codex has both windows null). It clears every window and shows the empty state. Reason: ticket 09 makes a successful reading the full state, and the schema separates `[]` from `null`.
- **Does the refresh route need a login on the web listener?** It uses the existing web write rule (`WebWrite`), as the usage override does. Reason: no new auth path.
- **Does the Stats limit burn chart change?** No, it reads the history as before. Reason: only the source of samples changes.

## Out of Scope

- Other Claude or Codex config folders and accounts: the timed reading covers the server's own account per provider (ticket 08).
- Scoped weekly limits (Opus, Sonnet), extra-usage credits and unknown limit kinds: the panel keeps 5-hour and weekly only (ticket 08).
- Feeding the usage gate from the timed reading: the gate stays unchanged, and a later follow-up may change it (ticket 09).
- The TUI: it gets no refresh control and no new copy.
- A direct call to the Anthropic OAuth endpoint or to `wham/usage`, a PTY `/usage` or `/status` runner, and any token handling by gx.
- A setting to turn the timer off or change the interval or the 85% threshold.
- A longer failed wording or a tooltip with the cause.

## Further Notes

- Anthropic can reset a meter mid-window (the 5-hour series on 2026-12-01 went from 90% to 0% with a new reset time at 17:23). A timed reading replaces the window whatever its reset time, so this needs no special case.
- The 2026-12-01 weekly Claude history (100%, 1%, 2%, 90%, 97%, all with the same `resets_at`) came from an empty store after the server restart and the higher-wins rule locking in stale reports. Removing the report paths as number sources fixes the cause.
- Not confirmed live and left as written above: the exact rows of the Person's plan in `usage_report`, whether a Codex Pro or Team plan returns a 5-hour window, and the 4.5 s Claude run under load.
- Research files: `research/fresh-limit-claude-usage`, `research/fresh-limit-codex-usage` and `research/fresh-limit-failure-modes` (docs/research on those branches).
