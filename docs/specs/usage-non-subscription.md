# Claude spend limit on a gateway machine

## Problem Statement

On one of my machines Claude signs in through a Cloud gateway, with no subscription. That account has
a Spend limit: an amount of money for a day, a week or a month. Claude's `/usage` command shows it,
but gx does not. On that machine gx's Claude reading fails, and the web footer only shows gx's own
estimated spend.

So I cannot see how much of the limit is left. I get no warning in time to ask for a higher limit.
When the limit is reached, the queue holds with `rate-limited`, a verdict with no button. The refused
session retries on its own timer: every 5 minutes when the refusal names no usable time, otherwise
after that time. I also have no history of what Claude cost me per day.

## Solution

gx reads the Spend limit from the same `/usage` run it already does.

- The footer's usage tray shows the amount used, the limit, the percent and the reset time.
- A strip at the top of every page warns me when less than a threshold is left. The threshold is a
  setting, 50 by default. I can close the warning with its X.
- At 100% the queue holds new Claude starts. The strip turns red. gx reads usage more often and lifts
  the hold on its own once a reading shows room. A held ticket has an Override button.
- New Judges stop earlier, at a spend stop mark (80% by default), so usage is left for ticket work.
- gx keeps a history of the Spend limit. The popup shows today against yesterday and a forecast. The
  Stats page has a daily "Claude spend" card and a "Claude spend limit" card for the current period.

## User Stories

1. As a Person on a gateway machine, I want the usage popup to show the amount used, the limit, the
   percent and the reset time, so that I know where I stand.
2. As a Person, I want a daily, weekly or monthly limit, or one with no period, shown with matching
   words, so that the numbers read correctly.
3. As a Person whose gateway uses another currency, I want the amounts shown with the symbol Claude
   prints, so that I see the real money.
4. As a Person on a subscription machine, I want my 5-hour and weekly limits to work as before, so
   that this change does not affect me.
5. As a Person whose gateway account has no limit, I want no bar, strip or hold, so that gx does not
   invent a limit.
6. As a Person, I want a failed reading to keep the last numbers and mark them failed, so that I do
   not lose them or trust them too much.
7. As a Person, I want the refresh button to read the Spend limit at once, so that I can check after
   my limit is raised.
8. As a Person, I want the C bar in the footer to show the spend percent, so that I see it without
   opening the popup.
9. As a Person, I want the popup to keep the "GX spend (est.)" line, so that I still see what gx's
   own runs cost.
10. As a Person, I want a Spend limit past its reset time to show as waiting, with no strip, so that
    I do not act on an old period.
11. As a Person using the CLI, I want `gx usage summary` and `gx usage refresh` to print the Spend
    limit, so that the CLI shows what the web shows.
12. As a Person, I want a warning strip on every page, on desktop and phone, when less than my
    threshold is left, so that I can ask for a higher limit in time.
13. As a Person, I want to close the warning with its X in this browser, so that it stops taking
    space.
14. As a Person, I want a dismissed warning to return when the limit amount changes or a new period
    starts, so that an old dismissal does not hide a new problem.
15. As a Person, I want a red strip at 100% that I cannot dismiss, so that I know why new work waits.
16. As a Person who pressed Override, I want the red strip to say the hold is overridden, so that the
    page does not claim a hold that is off.
17. As a Person, I want to set the warning threshold in web Settings for this machine, with 0 turning
    the warning off, so that it fits my limit.
18. As a Person, I want gx's own dollar budget grouped as "Daily budget", so that I do not mix it up
    with the Claude spend limit.
19. As a Person, I want the queue to hold new Claude starts once the amount used reaches the limit,
    so that gx does not launch agents that will be refused.
20. As a Person, I want a held ticket to show the spend limit reason and an Override button, also
    when a session has already been refused, so that I always know why and can act.
21. As a Person, I want my own relaunch, my chats, design sessions and running sessions left alone,
    so that only gx's automatic starts wait.
22. As a Person, I want the hold to lift on its own soon after my limit is raised, so that the queue
    continues without me.
23. As a Person, I want a refused session to continue as soon as a reading shows room, so that it does
    not wait for a later time named in the refusal.
24. As a Person, I want Override to lift the hold and tell refused sessions to continue at once, so
    that one press restarts the work.
25. As a Person, I want tickets to show `rate-limited` again if Claude still refuses after Override,
    so that I see the real state.
26. As a Person, I want failed readings to keep an existing hold until the reset time, and gx to hold
    nothing before its first good reading, so that a broken reading neither frees nor blocks work by
    mistake.
27. As a Person, I want my Override to last until the limit amount changes or the period resets, so
    that I am not asked again for the same limit.
28. As a Person, I want a chip in the popup that compares today's spend with yesterday's, so that I
    notice an expensive day.
29. As a Person, I want a forecast of when the money runs out, so that I can ask for more before it
    does.
30. As a Person, I want a "Claude spend" card on Stats with one bar per day, so that I see the cost of
    each day.
31. As a Person, I want a "Claude spend limit" card on Stats with the current period's total against
    the limit, so that I see the trend.
32. As a Person, I want the spend history kept across restarts and periods and never deleted, so that
    I can look back.
33. As a Person on a machine that never had a Spend limit, I want no spend cards, and the Claude burn cards to
    stay as they are, so that Stats does not change for me.
34. As a Person who filters Stats by project, I want the spend cards marked "All projects", so that I
    know the limit counts all use.
35. As a Person, I want new Judges to stop once the spend limit reaches a mark I can set (80% by
    default), so that follow-up work leaves money for ticket work.

## Implementation Decisions

### Where the numbers come from

- gx reads the Spend limit from the `result` text of the `claude -p /usage` run it already does. It
  does not call the gateway, never handles the sign-in token and does not use the statusline.
- The statusline's spend data has proven not to be fully reliable: it is not on every gateway
  sign-in, and in some places a custom statusline is disabled.
- The parser takes the `result` string and does not depend on other keys of that line.
- gx reads `usage_report` first, as today. It looks for the text lines only when that report is
  missing.

### Line forms

The forms come from the Claude Code 2.1.334 code. One of them was also seen in a real run.

- Limit set: `Spend limit: <sym><used> / <sym><limit> spent[ today| this week| this month] (N%)[ · resets <time>]`.
  A real example is
  `Spend limit: $248.73 / $300.00 spent this month (83%) · resets Jan 1, 2027 at 2am (Asia/Jerusalem)`.
- No limit set: `Spend (UTC): <amount> today · <amount> this week · <amount> this month`.
- Percent only: `Spend limit: N% used · resets <time>`.

Parsing rules:

- Amounts have 2 decimals or none, with thousands commas.
- The symbol is `$`, `€`, `£`, `¥`, `R$`, `CA$`, `A$`, `NZ$`, `S$`, or a 3-letter code and a space.
  Any currency is accepted. gx converts nothing.
- A used amount above the limit and a percent above 100 are accepted.
- The shown percent is the printed one.
- The period is daily, weekly, monthly or absent.
- The reset time is a month and day, a 12-hour clock and an IANA time zone. The year and the minutes
  may be absent. An absent or unreadable reset time keeps the amounts and shows no reset.

### Reading results

- A limit line is a good reading. gx stores the Spend limit.
- A `Spend (UTC):` line is a good reading with no Spend limit. gx clears the stored one. There is no
  bar, strip or hold, and no history sample.
- No spend line, or a percent-only line, is a failed reading. The last numbers are kept.
- A good reading from `usage_report`, or a skipped reading because there is no `claude` program,
  clears the stored Spend limit. A partial `usage_report` reading (one bad row skipped, another row
  valid) is good.

### Stored spend limit

- The Spend limit is its own block, not a third time window: used, limit, currency symbol, percent,
  period and an optional reset time.
- It is saved in the server's state and survives a restart, like the other limit windows.
- Its read time and failed mark are those of the Claude limits block, shown in the "Claude limits"
  title row, as for the 5-hour and weekly windows. The spend limit row has no mark of its own. The
  block has this read state also when a Spend limit is all it holds.
- The server owns one rule for "a new period": the reset time changes by more than 1 minute, or the
  used amount goes down. The printed reset time has only minutes, so a 1-second wobble in Claude's
  time can show as a 1-minute move. A closed warning, Override and History all use this rule, so no
  browser works it out for itself.
- The server keeps the last readable reset time and compares every new reset time with it, never
  with an empty value. A reading with no readable reset time is not a change of reset time. That kept
  time is used only for this comparison: such a reading has no reset time in the popup, strips,
  verdict or CLI, and its hold has no end time until a readable reading arrives.
- The spend limit block in the usage summary carries a period key. The server changes it on each new
  period.

### Reached, below the threshold, past the reset

- The limit is reached when used is at least the limit.
- The warning applies when the limit is not reached and limit minus used is less than the threshold.
- Once the reset time has passed with no new reading, the numbers are stale: the popup row shows
  `waiting` with the same words as the other limit rows, the C bar is empty, both strips hide and the
  hold ends.
- The server decides these states and sends them to the web, so the strips, the tray and the queue
  agree.

### Reading timer

- While the spend hold is on, gx reads every 5 minutes.
- Otherwise it reads every 15 minutes while the warning applies or the spend percent is above 85, and
  every 30 minutes if neither is true. The 5-hour and weekly rules stay as they are.
- A dismissal does not change the timer. An overridden hold is not "on".
- The refresh button reads at once.

### Usage summary and tray

- The usage summary gets a spend limit block with a name distinct from its existing `spend` block,
  which is gx's own estimate.
- A stored Spend limit switches the summary to the limits view. The "GX spend (est.)" line stays,
  directly below the spend limit row.
- The popup row is in the style of the current limit rows, under "Claude limits": "Spend limit", the
  percent, a bar, "$215.13 of $250.00 spent this month" and "resets Jan 1, 2027". The period words are
  "spent today", "spent this week" and "spent this month". With no period the row says "spent" and
  "of $250.00" with no period words. With no reset time there is no "resets" text.
- The C bar shows the spend percent when Claude has no 5-hour or weekly window. It uses the current
  colours (amber from 80%, red from 95%), fills at most 100% and has the tooltip "Claude spend limit".
- The popup, bar and both strips update without a reload when a reading, an Override or a threshold
  change alters them.

### Strips

- The strip is the shared app strip (`webui/src/ui/strip/Strip.tsx`, mounted in `Strips` in
  `webui/src/shell/AppShell.tsx`), on every page, on desktop and phone. It is a separate strip
  directly after the Claude login strip, and both can show. It does not depend on the sidebar or the
  tray being open. It has a wallet icon.
- Warning, amber (tone `waiting`): the title "$34.87 left of the $250.00 Claude spend limit" and the
  detail "Ask for a higher limit now. Resets Jan 1." An X close button replaces the old "Dismiss"
  link.
- Reached, red (tone `paused`), with no X: the title "Claude spend limit reached" and the detail
  "gx holds new Claude starts until a reading shows room. Resets Jan 1."
- Reached and overridden, red, with no X: the title "Claude spend limit reached" and the detail
  "The hold is overridden. Resets Jan 1."
- Amounts use the printed currency symbol. With no reset time the "Resets" sentence is left out.
- A failed reading keeps the strip that the last numbers call for.

### Dismissal

- The X on the amber strip closes it. The browser keeps the choice in local storage, in the way of
  `webui/src/claude/warningHide.ts` but with no 24-hour expiry, so each browser and device has its
  own. The server stores nothing about it. Storage that throws is ignored, as elsewhere in the web
  UI.
- The browser saves the limit amount and the summary's period key with the dismissal, and compares
  both.
- The warning stays hidden until the limit amount changes or a new period starts. Changing the
  threshold does not bring it back.
- A dismissal never hides a red strip.

### Settings

- A new number setting, 50 by default, minimum 0, in web Settings, "Ralph loop", "Budget", in a new
  group "Claude spend limit". The key is `budget.claude-spend-warn-below`.
- It is a plain number compared in whatever currency Claude prints. It is saved in this server's
  config file and has no per-project value.
- 0 turns the warning off. The red strip and the hold stay on.
- A saved change takes effect without a server restart.
- The existing "Spend limits" group is renamed to "Daily budget". Its keys do not change, so no
  config migration is needed.
- The new key follows the rules for a new config key, so the Settings page shows it.
- The group "Spend limits" is unchanged by main, so the rename to "Daily budget" stands.
- A second number setting, `execution-queue.judge-spend-stop-mark`, 80 by default, range 1 to 98, sits
  with the 5-hour and weekly Judge stop marks (see "The Judge spend stop mark"). It is a percent of
  the spend limit.

### The spend hold

- The hold reuses the usage gate. It is not a new pause kind.
- It holds the same starts as the 5-hour and weekly hold: new queue ticket claims and gx's own
  automatic relaunches, for Claude only. A relaunch the Person clicks, a chat, a design session and a
  running session are not stopped. A restart after the Person answers a ticket's question is not
  held.
- It is on while the stored limit is reached, its reset time (if any) has not passed and no Override
  covers it.
- The verdict follows the current form: `Claude usage: 100% of the spend limit, resets <time>`, with
  no reset part when there is none. The prefix gives the held ticket its Override button.
- While the spend hold is on, a queued ticket shows this verdict before `rate-limited`. The order in
  `ClaimHold` is: harness missing, Claude login, spend hold, rate-limited, the 5-hour and weekly gate,
  Judge pace. The login stays first because no reset lifts it.
- Before the first good reading with a limit, gx holds nothing. A failed reading keeps the last good
  numbers, so the hold stays until a good reading with room, the reset time or Override.

### Override

- The existing usage override for Claude also lifts the spend hold. No new route or button.
- It lasts until the limit amount changes or a new period starts, and survives a restart.
- When it lifts the spend hold, it tells every refused Claude session to continue at once.
- With nothing gating, it refuses as it does today.
- Its CLI message names the spend limit and prints no end time when there is no reset time.

### Refused sessions

- A refused session is a Claude run that gx holds as rate-limited.
- On a machine with a stored Spend limit, such a session continues at once in two cases: a good
  reading that ends after its hold began shows more room, or an Override lifts the spend hold.
- "More room" is measured against the numbers stored when the hold began. The limit is removed, or
  the limit is not reached and one of these is true: the limit is higher, a new period started, or
  the used amount is lower. A reading with the same numbers keeps the session held, so a gateway
  that refuses just below the limit cannot cause a refuse-and-release loop.
- This happens even when the refusal named a later time.
- "Continue" follows the hold's current early-release rule: an agent that is already working again
  gets no `continue` prompt. It still stops counting as rate-limited.
- Today's other ways out of a rate-limit hold stay: its own timer, and the early release when the
  agent no longer reports a limit.
- A session that was told to continue no longer counts as rate-limited. If Claude refuses again, it
  counts again, and queued tickets show `rate-limited` once the spend hold is not on.
- The server tells the run loop to release the hold through a real interface. It does not reuse the
  fixture-only release file.
- The release goes through the hold's own loop in `ralphloop/supervise`, so `onContinued` fires (also
  when no prompt is sent) and the rate-limited mark clears. Otherwise a held Judge could be stopped
  early by `server/sched/judgelimit.go`.
- gx does not try to tell a spend refusal from another rate limit. On such a machine an early retry
  costs one refused request.
- A machine with no stored Spend limit, and Codex runs, behave as today.

### Why this follows ADR 0042

gx cannot raise a spend limit. Only the limit's owner or the end of the period makes room. gx recovers
on its own when a reading shows room or the reset time passes. The web button that ends the hold is
Override on a held ticket.

### The Judge spend stop mark

- The Judge pace gets a third mark besides the 5-hour and weekly marks. A new Judge is held while the
  stored spend limit's percent is at or above `execution-queue.judge-spend-stop-mark` (80 by
  default, 1 to 98), as the other marks hold. A Judge that a Person's action starts skips it, as
  today.
- The verdict reads "the spend mark of 80% is reached (86% of the spend limit)". The pace cause is
  `spend-mark`, shown as "the spend mark" in the follow-ups list, next to "the weekly mark".
- The mark uses the last good numbers after a failed reading. It ends at the reset time. With no reset
  time it holds until a reading is below the mark, and the verdict has no next start time.
- With no stored spend limit the mark never holds. A saved change takes effect without a restart.
- At 100% the spend hold already stops Judges, as it stops every Claude claim.

### History

- One sample per good reading when the amount, the limit or the reset time changes, and otherwise one
  per hour. Samples are never deleted. A sample keeps its currency and period.
- Daily amounts follow the weekly burn rules. A rise counts for that day. When the reset time moves
  forward, the new period's first amount counts in full. When it moves backward, that sample adds
  nothing. A drop adds nothing. The very first sample adds nothing. A sample with no readable reset
  time is no move in either direction, so only its rise counts. The next readable reset time is
  compared with the last readable one. A reset time that moves by 1 minute or less is no move.
- A changed limit keeps the daily amounts.
- After a currency change, the chip, forecast and charts use only samples in the new currency.

### Chip and forecast

- The popup row gets a chip such as "▼ $8.33 vs $21.00" and "today so far", styled like the weekly
  row's. The chip appears once yesterday is a full day of data.
- The forecast needs 3 full days and uses the average of the last 7 days. It has the three forms of
  the weekly row, with a date: "Runs out ~Mon, Dec 28, before the reset", "~N% at reset", or
  "Forecast needs 3 days of data".
- There is no forecast for a daily limit, with no reset time, past the reset time or at 100%. These
  cases come before the "needs 3 days" text, so a reached limit with little data shows nothing. The
  weekly forecast checks the days first, so its order is not reused as it is.

### Stats cards

- Both cards are in "Cost and effort", before the Claude burn cards, which come before the quota
  cards (the order is spend cards, burn cards, quota cards). Each can be pinned like any Stats card,
  with the ids `claude-spend` and `claude-spend-limit`.
- Spend money uses the shared formatter `webui/src/ui/stat-card/format.ts`, which gets a currency
  symbol. There is no second formatter.
- "Claude spend": one bar per day over the selected range (2 weeks by default, 30d or 90d), leaving
  coming days out of the averages, the range total, the daily average, the 7-day average and the
  forecast. The 7-day average shows once there are 3 full days, also for a
  daily limit. It follows the burn cards for partial data. It shows once any spend sample exists.
- "Claude spend limit": the amount used of the limit with the period words, the forecast, and a line
  of the total spent in the current period, with the limit as a line and a dashed forecast. It shows
  only while a Spend limit is stored. It keeps its own period axis, ignores the range picker and uses
  the current chart style of the Stats page.
- With a period and a reset time, the chart axis starts one period before the reset. Otherwise it
  runs from the first sample of the current period to now, with no "resets" label and no dashed
  forecast line.
- The line draws only what gx saw. A changed limit draws the new limit line.
- Past the reset time the cards keep the stored history and show no forecast.
- A machine with no Spend limit and no sample shows neither card.
- "Claude weekly burn" and "Claude 5-hour burn" stay as they are, also with no readings. So do the
  quota cards.
- Under a project filter both spend cards are marked "All projects", like the burn cards.
- The data comes with the existing stats response.

### CLI

- `gx usage summary` adds the line `spend_limit: $215.13 of $250.00 (86%), resets at <time>`, with
  `<time>` in the same form as on the `five_hour:` line. The mode line and the `today`,
  `since sunday` and `since the 1st` lines stay.
- `gx usage refresh` prints one line per provider. For a reading with a Spend limit, the `claude`
  line is `claude: spend limit $215.13 of $250.00 (86%), resets at <time>`, where it would otherwise
  say `no windows`.
- With no reset time both lines end after the percent. Amounts use the printed currency symbol.
- The JSON forms of both commands carry the same block.

## Testing Decisions

A good test drives the feature from outside and checks what a Person sees: the summary, the verdict,
the printed CLI line, the page. It does not check state file shapes or private functions.

Seams:

- **The server's HTTP API with a scripted `claude` program.** This is the main seam. A test sets what
  the next reading prints, then checks the summary, the stats, the explain verdict, the override and
  the relaunch refusal. It is the highest point that covers parsing, storage, history and the gate
  together. The scripted reading programs and the server test rigs already exist. The timer cadence is
  tested here with the server's injected reading clock.
- **The reading parser.** A table test over line forms, currencies and bad input, because the number
  of forms is too large for server tests. Prior art: the parser tests for the current reading.
- **The run loop's rate-limit hold.** A test with fake dependencies checks the release and re-mark of
  a refused session, because timing inside a hold cannot be driven well from the server. Prior art:
  the existing rate-limit hold tests.
- **Web components with Vitest.** Row, chip, forecast, C bar, strips, dismissal and cards. Prior art:
  the tests of the tray, the limit block, the burn cards and the disk strip.
- **A fixture scenario with a real browser.** Only for what needs a real server round trip, a reload
  or real layout.

Existing tests that name the old "Spend limits" group change with the rename. New shared UI
pieces and tray states get gallery cases.

## Verification

All scenarios and flows here use a temporary `gxfixture` server. The Mock states list at the end
covers the look.

### Reading, tray and CLI (stories 1 to 11)

- Surfaces: web footer tray and popup, `gx usage summary`, `gx usage refresh`.
- New scenario to write, working name `spend-limit`. Its scripted `claude` prints the gateway
  `/usage` text with no `usage_report`. A control file steers the next reading: new amounts, no
  limit, or a failure. It seeds the stored Spend limit, a read time of "just now" and gx spend of
  $4.82 today. Shapes used here:
  - `low`: $215.13 of $250.00, 86%, monthly, a future reset, and an unqueued `ready-epic`.
  - `past-reset`: `low` with a reset time already past.
  - `no-period`: a line with no period and no reset time.
  - `no-limit`: the `Spend (UTC):` line, with no stored limit and no samples.
- Existing flows: `menu.e2e.ts` 117, 120 and 180, `limits-timed.e2e.ts` 240 and 241, and
  `limits-failures.e2e.ts` 242 and 243 must still pass.
- CLI checks on shape `low`: `gx usage summary` prints `mode: limits`, one spend limit line with
  $215.13, $250.00, 86% and the reset, and still its `today`, `since sunday` and `since the 1st`
  lines. `gx usage summary --json` carries the spend limit block. `gx usage refresh` exits 0 and its
  `claude:` line shows the same four values.
- CLI check on shape `no-period`: the spend limit line of the summary and the `claude:` line of the
  refresh have no reset.
- CLI check on shape `no-limit`: `gx usage summary` prints `mode: spending`, its three gx spend lines
  and no spend limit line. `gx usage refresh` prints `claude: no windows`.
- CLI check on shape `low`: set the control file to fail, run `gx usage refresh`, then `gx usage
  summary`. The refresh reports `claude: failed` and the summary still prints the old spend limit
  line.
- New flow to write, the spend limit tray and strip flow, tray steps: on shape `low` the C bar shows
  86 in amber with the tooltip "Claude spend limit". The popup shows the row with percent, amounts,
  "spent this month", the reset date and "GX spend (est.)" below it. Change the control file to a
  higher limit and press "Refresh Claude usage": the row updates with no reload. Change it to fail
  and press again: the old numbers stay and the title row says failed. On shape `past-reset` the row
  says `waiting`, the C bar is empty and no strip shows. The flow takes the next free catalog number,
  and `playwrightguard`'s flow budget rises to match.
- Go tests: the parser table (daily, weekly, monthly and no period, each currency form, no year, no
  minutes, unreadable date, used above the limit, percent above 100, percent only, no spend line,
  `Spend (UTC):`), and a server test that a `usage_report` reading behaves as before and clears the
  stored spend limit.
- Go server test for no limit: a limit at 100%, then a `Spend (UTC):` reading, gives no spend block,
  no warning or reached mark and no `Claude usage:` verdict.
- Vitest: period words, a line with no period or reset, other currency symbols, C bar rules, and no
  spend block giving no spend row, an empty C bar and no strip.

### Strips and setting (stories 12 to 18)

- Surfaces: the strip area on every web page at 1280 px and 390 px, web Settings, the usage summary.
- New scenario to write, working name `spend-limit`. Its scripted `claude` prints the gateway
  `/usage` text with no `usage_report`, and a control file steers the next reading. It seeds the
  stored Spend limit. Shapes used here:
  - `low`: $215.13 of $250.00, 86%, monthly, a future reset, and an unqueued `ready-epic`.
  - `hold`: the same with $250.00 of $250.00, 100%.
- Existing flows: `settings-page.e2e.ts` 200 and `disk.e2e.ts` 76 must still pass.
- New flow to write, the spend limit tray and strip flow, strip steps on shape `low`: the amber strip
  has the title "$34.87 left of the $250.00 Claude spend limit" and the detail "Ask for a higher
  limit now. Resets Jan 1." and an X button. It shows on the Epics page and on Settings, below the
  Claude login strip when that shows. Press the X and reload: it stays hidden. Change the control file to $260.00 as the limit and refresh from the tray: it returns. In
  Settings, "Ralph loop", "Budget", the groups "Claude spend limit" and "Daily budget" show. Save the
  threshold as 0: the amber strip goes with no reload. Save 50 again, set the viewport to 390 px with
  the sidebar closed: the strip shows. The flow takes the next free catalog number, and
  `playwrightguard`'s flow budget rises to match.
- Further steps of that flow on shape `hold`: the red strip has the title "Claude spend limit
  reached" and the detail "gx holds new Claude starts until a reading shows room. Resets Jan 1." with
  no X. Queue `ready-epic` and press Override on its held ticket: the detail reads "The hold is
  overridden. Resets Jan 1."
- CLI check: start shape `low` with `--config budget.claude-spend-warn-below=20`. `gx usage summary --json` does not
  mark the warning. Start it with the default threshold: it does. Start shape `hold` with the
  threshold at 0: the JSON still marks the limit as reached.
- Go tests: the below-threshold rule under, at and over the line, threshold 0, the new-period rule
  (reset time changed, used amount lower, reset missing, the same reset before and after a missing
  one, and a reset moved by 1 minute or less), the period key changing only on a new period, and the
  registry entry and groups.
- Vitest: three strip texts, the X only on the amber strip, no "Resets" sentence without a reset, a
  closed warning kept and then ended by a new limit or period but not by a new threshold, storage
  that throws, no strip past the reset.

### The Judge spend stop mark (story 35)

- Surfaces: web Settings, the follow-ups list, the Judge pace verdict.
- Go tests: a Judge is held at and above the mark and not below it; the verdict text and the
  `spend-mark` cause; the last good numbers after a failed reading; the reset time ends it; with no
  reset time it holds until a reading is below the mark, with no next start time; with no stored
  spend limit it never holds; a Judge a Person's action starts skips it; the key's default 80, range
  1 to 98 and its reload without a restart; the registry entry next to the other two marks.
- Vitest: the follow-ups list says "the spend mark" for the cause.

### The hold (stories 19 to 27)

- Surfaces: the held ticket's verdict line and Override button, `gx server tickets explain`,
  `gx usage override`, `gx usage refresh`.
- New scenario to write, working name `spend-limit`. Its scripted `claude` prints the gateway
  `/usage` text with no `usage_report`, and a control file steers the next reading. Shapes used here:
  - `hold`: $250.00 of $250.00, monthly, a future reset, and an unqueued `ready-epic`.
  - `refused`: 100%, one queued Claude ticket whose session is refused and held as rate-limited, and
    a second queued Claude ticket that waits. The scripted session records each prompt it receives,
    and a flow or check can choose whether it refuses the next one.
- Existing flows: `agents-session.e2e.ts` 103 and 104 must still pass.
- CLI checks on shape `refused`: `gx server tickets explain` on the waiting ticket prints `Claude
  usage: 100% of the spend limit, resets ` and a time, not `rate-limited`. Set the control file to a
  higher limit and run `gx usage refresh`: the refused session records `continue` at once and the
  waiting ticket no longer shows a usage or rate-limit verdict.
- CLI checks on a fresh start of shape `refused`, with the session set to refuse again: `gx usage
  override claude` exits 0 and names the spend limit, the refused session records `continue`, and
  `explain` then prints `rate-limited`, not the spend verdict. A second `gx usage override claude` is
  refused with reason `not-gated`.
- New flow to write, the spend limit tray and strip flow, hold steps on shape `hold`: queue
  `ready-epic`. Its ticket shows the spend verdict with Override. Press Override: the verdict goes
  away. The flow takes the next free catalog number, and `playwrightguard`'s flow budget rises to
  match.
- Go tests: the hold covers queue claims and gx relaunches only; a Person's relaunch, an answered
  ticket and a Codex ticket are not held; nothing is held before a good reading; failed readings keep
  the hold; the reset time ends it; Override survives a restart and ends on a new limit amount or
  period; the 5-minute, 15-minute and 30-minute timer rates; a refused session is released by room,
  by a removed limit and by Override, gets no prompt when its agent is already working, is marked
  again when refused again, and is left alone on a machine with no spend limit; a session refused
  below 100% stays held when the next reading is unchanged.
- Vitest: the Override button shows for the spend verdict.

### History and Stats (stories 28 to 34)

- Surfaces: the popup row, the Stats page's "Cost and effort" section, `gx server stats --json`.
- New scenario to write, working name `spend-limit`. Its scripted `claude` prints the gateway
  `/usage` text with no `usage_report`. It seeds the stored Spend limit and its history. Shapes used
  here:
  - `history`: $215.13 of $250.00, 86%, monthly, with daily samples inside the current period that
    give the chip "▼ $8.33 vs $21.00" and a forecast that runs out before the reset.
  - `no-period`: a line with no period and no reset time, with samples.
  - `no-limit`: the `Spend (UTC):` line, with no stored limit and no samples.
- Existing flows: `stats.e2e.ts` 184 and `menu.e2e.ts` 180 must still pass.
- CLI checks on shape `history`: `gx server stats --json` carries the daily spend amounts, the
  current period's samples, the limit and the forecast. After a server restart on the same state it
  carries the same days.
- New flow to write, the spend history flow, on shape `history`: the popup shows the chip, "today so
  far" and the forecast. Stats shows "Claude spend" and "Claude spend limit" with the total,
  averages, forecast, limit line and dashed forecast. Pick 30d: the daily card has 30 days. Pick a
  project: both cards say "All projects" and keep their numbers. At 390 px there is no sideways
  scroll. Pin each spend card: it moves to "Pinned" and back. The flow takes the next free catalog number, and `playwrightguard`'s flow budget rises to
  match.
- Further steps of that flow: shape `no-period` shows "of $250.00" with no period words, no
  forecast, no "resets" label and no dashed line. Shape `no-limit` shows neither spend card, and
  "Claude weekly burn" and "Claude 5-hour burn" still show.
- Go tests: sample rate (on a change, hourly), no pruning, daily amounts (rise, new period, drop,
  reset moved backward, missing reset, the same reset
  before and after a missing one, first sample, changed limit, new currency), the chip rule, each forecast form and each case with no
  forecast (including 100% with under 3 days of data), and the card data after the limit is removed.
- Vitest: chip and forecast texts, card visibility, axis rules.

**Mock states**

- `$(gx tickets root)/usage-non-subscription/mocks/10-tray-and-banner-mock.html`, state `low`, 1280,
  scenario `spend-limit` shape `low`, Epics page with the popup open: `sidebar`, `nav-buttons`,
  `tray`, `strip-spend`, `close-spend`, `panel`, `spend-row`, `page`, `list-card`.
- `$(gx tickets root)/usage-non-subscription/mocks/10-tray-and-banner-mock.html`, state `hold`, 1280,
  scenario `spend-limit` shape `hold`, Epics page with the popup open: `sidebar`, `nav-buttons`,
  `tray`, `strip-spend`, `panel`, `spend-row`, `page`, `list-card`.
- `$(gx tickets root)/usage-non-subscription/mocks/10-tray-and-banner-mock.html`, state `low-phone`,
  390, scenario `spend-limit` shape `low`, Epics page, sidebar closed: `strip-spend`, `close-spend`,
  `page`, `list-card`.
- `$(gx tickets root)/usage-non-subscription/mocks/10-tray-and-banner-mock.html`, state `hold-phone`,
  390, scenario `spend-limit` shape `hold`, Epics page, sidebar closed: `strip-spend`, `page`,
  `list-card`.
- `$(gx tickets root)/usage-non-subscription/mocks/10-spend-limit-history.html`, state `history`,
  1280, scenario `spend-limit` shape `history`, Stats page with the popup open: `sidebar`,
  `nav-buttons`, `panel`, `spend-row`, `chip`, `forecast`, `header`, `filters`, `heading-cost`,
  `spend-daily-card`, `spend-period-card`, `claude-weekly-burn`, `codex-weekly-burn`,
  `claude-5-hour-burn`, `codex-5-hour-burn`, `claude-weekly-quota`, `codex-weekly-quota`,
  `claude-5h-quota`, `codex-5h-quota`, `tokens`, `spend-est`.

Notes for the look check. The popup in both mocks is a hand-placed copy, so the real popover's place
wins. Dates and sample values differ from the fixture's. The mocks follow main's shared strip and the
rewritten Stats page (ticket 10 replaced the earlier `02` and `07` files). Only the "Cost and effort"
section is in the history mock.

## Out of Scope

- Extra usage on a subscription machine. A follow-up may reuse the new tray row.
- Codex spend limits.
- Reading from the gateway directly, or from the statusline.
- Currency conversion.
- Pruning the spend history.
- A per-project threshold.
- TUI changes.

## Further Notes

- The text `/usage` prints at 100% has never been seen in a real run. The spec builds on the line
  form read from the Claude Code 2.1.334 code. This is an accepted risk. If no amount line appears at
  the limit, the reading fails and keeps the last numbers, and the existing rate-limit hold still
  stops new claims after the first refusal.
- "Spend limit" is a glossary term. It is not a subscription usage limit and not gx's Budget ledger.
- There is no ticket or epic schema change, so no migration step.
- The approved mocks are kept in the ticket store. Their prototype code is on the branches
  `prototype/usage-spend-limit` and `prototype/usage-spend-history`.
