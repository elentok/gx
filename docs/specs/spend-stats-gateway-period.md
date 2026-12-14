# Gateway period

## Problem Statement

On a gateway machine, the Person sees the gateway's Spend limit only as numbers on the Cost and effort cards ("Claude spend" and "Claude spend limit") and in the tray. The Spend section shows nothing about it: its Claude row says "No limit readings yet", because a gateway machine has no 5-hour or weekly limit reading. So the Person cannot see which kind of work spent the gateway amount, cannot look at an earlier gateway period, and cannot tell whether what gx counted in `spend.db` explains the amount the gateway reports (Assumption A7).

## Solution

On a machine with a stored gateway Spend limit, the Claude row of the Spend section gets a third card, the gateway period card, next to the 5-hour and weekly cards. It shows the spend bars of the shown period, stacked by Agent group (Claude records only), against the gateway limit line. Previous, Next and Current buttons walk through earlier periods (monthly, or daily or weekly when the gateway sets that). The card head shows the gateway amount ("$215.13 of $250.00") and what gx counted in `spend.db` for the same period, with their share, so the Person can judge A7 from one card. Machines with no stored gateway limit see no change.

## User Stories

1. As a Person on a gateway machine, I want a gateway period card in the Spend section's Claude row, so that I see the gateway spend period like the 5-hour and weekly windows.
2. As a Person on a machine with no stored gateway limit, I want the Spend section to stay exactly as it is, so that nothing new shows where it does not apply.
3. As a Person, I want the gateway period card titled with its period (monthly, weekly or daily), so that I know which period I am looking at.
4. As a Person, I want the card head to show the gateway amount as "used of limit" in the gateway's currency, so that I see the number the gateway reports.
5. As a Person, I want the card head to show the `spend.db` total of the same period, so that I see what gx counted.
6. As a Person, I want the share of the gx total against the gateway amount as a whole percent, so that I can see at a glance whether the bars explain the amount (A7).
7. As a Person, I want the share to use every Agent group even when the group picker filters the bars, so that a filter never makes the share look worse than it is.
8. As a Person, I want the spend bars stacked by Agent group with the same colours, legend and tooltip as the other Claude cards, so that a group looks the same everywhere.
9. As a Person, I want only Claude records in the bars and the total, because the gateway reading comes from `claude -p /usage`, so that Codex spend never pads the share.
10. As a Person, I want a daily gateway period drawn in 15-minute bars, a weekly one in hourly bars and a monthly one in daily bars, so that the detail fits the period length.
11. As a Person, I want the card to name its bar size and the period's start and end, so that I do not guess them.
12. As a Person, I want a line of the gateway used amount as a percent of the limit on the right axis, built from the stored samples, so that I see how the gateway amount grew against the bars.
13. As a Person, I want the line to break and show "No limit reading" where the samples have a long gap, and "Reset early" where the used amount dropped inside a period, as on the other cards, so that gaps and resets read the same on every card.
14. As a Person, I want a "Now" marker and a shaded future on the current period, so that I know it is still filling.
15. As a Person, I want the line to stay on the period's own limit even when the gateway limit changed later, so that a raised limit never looks like a drop.
16. As a Person, I want a "Previous" button that steps to the next earlier period, so that I can look at last month (or day, or week).
17. As a Person, I want a "Next" button and a "Current" jump, so that I can walk forward and return to now.
18. As a Person, I want the step kept in the URL like the other cards' steps, so that a previous period can be shared and reloaded.
19. As a Person, I want a previous period to end at its reset time and to start one period earlier by calendar math (1 day, 7 days or 1 calendar month), so that a month is a real month and not 30 days.
20. As a Person, I want a past period to show the gateway amount it ended with (its last sample), its bars, its line and no "Now" marker, so that I can compare periods.
21. As a Person, I want previous periods to come first from the samples (real periods), then as "No limit reading" periods back to the first day with Claude spend in `spend.db`, so that I still see spend from before gx read the gateway.
22. As a Person, I want a period with no gateway reading to show its spend bars, the `spend.db` total, "No limit reading" over the chart and no share, so that I am not shown a made-up gateway amount.
23. As a Person, I want stepping back to stop at the first day with Claude spend data, so that I do not walk into empty history.
24. As a Person, I want a total with a data gap (an unavailable or partial day) to read "at least $X" and the share to read "at least N%", with the same bands and notes as the other cards, so that I do not trust an incomplete number.
25. As a Person, I want the Agent group picker to work on the gateway card as on the other cards, so that I can look at one group.
26. As a Person with a gateway limit that has no period or no reset time, I want no gateway card and a short line saying why, so that I know why the card is missing.
27. As a Person whose gateway currency is not `$`, I want the gateway amount and the `spend.db` total each in their own currency and no share, so that gx never mixes two currencies.
28. As a Person on a gateway machine with no 5-hour or weekly limit, I want the Claude row not to say "No limit readings yet" while the gateway card shows, so that the row does not contradict itself.
29. As a Person whose gateway period has ended with no new reading yet, I want the card to say there is no open period yet and still offer Previous, as the 5-hour and weekly cards do, so that a stale reading is not drawn as the current period.
30. As a Person, I want the gateway card to fit a 390 px phone with no sideways scroll, so that I can read it on the phone.
31. As a Person, I want the Cost and effort cards "Claude spend" and "Claude spend limit" to stay as they are, so that the forecast and the per-day history stay where they were.
32. As a Person, I want `gx server stats spend --json` to return the gateway period card with the same step param as the other cards, so that the CLI and the web read the same data (ADR 0028).
33. As a Person, I want a month-end reset (such as the 31st) to step back to a real calendar month, so that a short month never becomes a wrong date.

## Implementation Decisions

### Gateway period card

- The card is one more window of the Claude harness in the Spend read, with its own limit id. It follows the 5-hour and weekly cards in the Claude row. Its card, title, head, bars, legend, tooltip, coverage bands, notes, Agent group picker and Previous, Next and Current buttons are the existing window card, adapted. No second card component is built; the implementer extends the window card and the Spend read.
- It shows only when the machine has a stored gateway limit. The stored limit counts as the newest reading, as the stored latest reading does for the 5-hour card, so a machine whose `spend-history.json` is missing still shows its current period. With no stored limit (the `no-limit` shape, a machine in `limits` mode) there is no card and no past period, even when old samples exist.
- A stored limit with no period or no reset time gives no card. The Claude row shows a short line that says why (for example "The gateway limit has no period or reset time, so no gateway period shows"). The wording is the implementer's choice. "No limit readings yet" is dropped only while the card shows; with no card it keeps its current rules.
- The title names the period: "Claude · monthly gateway period", "weekly" or "daily". The period of a window is the period its samples report.
- The Cost and effort cards "Claude spend" and "Claude spend limit", the tray and every other consumer of the gateway data stay as they are.

### Periods and previous periods

- The current period is `[reset - one period, reset)` from the newest reading (the stored limit). One period is 1 day, 7 days or 1 calendar month, by the reading's period. A reading that has passed its reset time with no newer reading is not an open period: the card says "No open period yet", has no bars, line or total, and still offers the step buttons, as the 5-hour and weekly cards do.
- Past periods are real periods built from the samples of `spend-history.json`: readings with a reset time are grouped by reset time (reset times within 5 minutes are one period, the existing merge rule), oldest first. A period's start is its reset minus its own period, and a period uses the period its own readings report, so a gateway that switched from monthly to weekly keeps each past period as it was. Readings with no reset time or no period add no period. A period an early reset or a moved reset cut short ends at the next period's start, so two periods never overlap and no spend counts twice. A gap between two real periods is skipped. These are the stepping rules of the 5-hour and weekly cards.
- Before the first reading in the history, back-to-back periods (each ending where the one above starts, with the same period as the first real period) go back to the one that holds the first Claude spend day. Each shows its spend bars with "No limit reading" over the chart and no gateway amount and no share. A gap after the first reading is never filled.
- The stepping reuses the existing past-window engine. The engine takes a fixed span today, so it is generalized to take a rule "start of the window that ends at this reset" (a function, not a duration). The 5-hour and weekly cards pass "reset minus 5 hours or 7 days", the gateway passes calendar math. Nothing is copied into a second engine. The pick of the shown window, the `has_previous`, `has_next`, `previous_start` and `next_start` fields and the step param `<limit id>@<window start unix seconds>` are reused unchanged for the new limit id.
- Calendar math runs in UTC, because the gateway prints "Spend (UTC)" and resets at UTC boundaries, and the same reset instant can print in other zones. "One calendar month earlier" keeps the day of month and the time of day and, when the earlier month is shorter, clamps to its last day; it never overflows into the next month (a reset on the 31st steps to the last day of the shorter month, not to the 3rd). A 1-day or 7-day step is calendar math too (UTC has no daylight saving, so this is exact).
- Stepping back stops at the first day with Claude spend data in `spend.db`, as the other cards do (`FirstSpendDay` for Claude). "Next" is off on the current period.

### Bars, total and share

- Bars hold Claude records only, stacked by Agent group, summed from `spend.db` at read time with no stored total (ADR 0056).
- Bar size follows the custom range rule by period: a daily period has 15-minute bars, a weekly period hourly bars, a monthly period daily bars. The card names its bar size.
- Bars are clock-aligned on the local clock, and a daily bar is one local calendar day. Daily bars are generated by calendar days (add one day to the date), never by adding 24 hours, so a day with a daylight-saving change is one bar. The first and the last bar may cover only part of a day, because the period starts and ends at its reset time; a record counts only when its time is inside `[start, end)`, so the bars add up to the period's total. A record with no time is in no bar and its day shows as partial, as on the other cards.
- The bar sums share the code of the custom range and the window cards (existing bar filling). The implementer picks how to reuse it, but does not copy it.
- The current period shows the "Now" marker and a shaded future. A past period shows neither.
- Coverage bands (unavailable day, partial day), the "at least" total and notes work as on the window cards, from the first day of the period to its last.
- The card head shows two numbers:
  - the gateway amount: the used amount of the period's newest reading (the last sample of a past period), as "used of limit" in the gateway's symbol, for example "$215.13 of $250.00";
  - the `spend.db` total of the Claude records of the period, with every Agent group counted, whatever the picker says.
- The share is the `spend.db` total divided by the gateway used amount, as a whole percent. With a total that has a coverage gap, the total reads "at least $X" and the share reads "at least N%". The share is not shown when the gateway used amount is 0, when the period has no gateway reading, or when the gateway currency is not `$` (`spend.db` dollars are US dollars). With a non-`$` currency both totals show, each in its own currency, with no share. The gateway amount of a past period is the last used amount it had, so a period that was reset early shows the amount after the reset.
- When the picker filters a group, the bars, legend and a "Showing <group> only" note follow the picker, and the head's `spend.db` total and share keep counting every group, so that the share stays honest for A7. The head says so only through the note.
- The exact head wording is the implementer's choice, but it names both numbers and the share, for example "Gateway $215.13 of $250.00" and "gx counted $201.40 · 94%".

### Limit line

- The line is the gateway used amount as a percent of the limit, drawn from the samples of the shown period, on the right axis (0 to 100%, a value above 100% is drawn at the top), with the step line, "No limit reading" outage bands (reading silence longer than 2 hours), the gap mark and "Reset early" marks of the existing cards. Samples reach the shared line code as limit readings: their percent is the sample's used amount divided by the limit of the period's newest sample, so a limit change never draws as a drop, and a drop in the used amount inside one period is a "Reset early".
- There is no per-limit-point dollar figure on this card: the head carries the gateway amount instead.
- The head's limit line text names the percent ("Limit at 86%") and, on the current period, when it resets ("resets in 12d 4h").

### Spend read and wire

- The Spend read route and `gx server stats spend --json` return the gateway period as one more entry in the Claude windows, with the same step param, same bounds, bars, coverage and line fields as the other windows. The window gains the fields the head needs: the gateway used amount, the gateway limit, the gateway symbol, the period, the `spend.db` total over all groups and a flag that says the card is a gateway period. The names and the Go-to-TS generated types are the implementer's choice.
- The "No limit readings yet for Claude" line is not added when the gateway card shows. The "has no 5-hour limit" line is unchanged.
- No new route, no stored total, no new store table. The gateway samples are read through the existing history, as the Cost and effort cards read them.

### Web

- The gateway card sits in the Claude section after the 5-hour and weekly cards, in the existing grid. It uses the existing chart; the chart draws daily bars on a window card (today it draws them only on a custom range): day tick labels on the time axis for a monthly period, and the limit line and the right axis on daily bars.
- Phone (390 px): the same single-column layout and one-line rules as the other cards, no sideways scroll.
- The Previous, Next and Current buttons use the step param `step=<limit id>@<start>`, kept per limit, replacing history, as today.

### Fixtures

- A gateway fixture for the Spend section: a stored gateway limit plus a `spend-history.json` of several periods (a current monthly period, a past period with samples, a gap period, a period cut short by a moved reset time, a period before the first sample), and `spend.db` Claude records in several Agent groups across them, with coverage gaps. Whether this is a new shape of `spend-page` or an extension of `spend-limit --shape history` is the implementer's choice, but the Spend section e2e and the `spend-limit` flows must both stay valid.

## Testing Decisions

- A good test drives the product through its real surfaces and asserts what the Person sees: the card, the head numbers and share, the bars, the line, the buttons and the URL. It does not assert component structure, query text or wire field names.
- Seam 1, the Spend read (`gx server stats spend --json` with the gateway step): a seeded `spend-history.json` and stored limit, fixture records in `spend.db` and a controlled clock, through the real read. Reason: it is the highest seam for the periods, the calendar math, the bar sizes, the totals and the share, and the CLI is required by ADR 0028. The calendar cases (a reset on the 31st, a daylight-saving day in a monthly period, a switch of period) live here as Go tests over the read.
- Seam 2, the Spend section in the browser: the card, head, Previous and Next, the line, "No limit reading", the line that explains no card, the dropped "No limit readings yet" and the phone width, through the fixture scenario and a flow. Reason: the head wording, the buttons and the drawing rules live only in the web code.
- Prior art: the Spend read tests for previous windows and custom ranges (`server/stats` spend tests, `server/limits` spend window tests), the history stepping and range steps of `spend.e2e.ts` (flows 254, 262, 261), and the Cost and effort gateway flow 250.
- Fixtures needed: a stored gateway limit with monthly, weekly and daily periods; a past period with samples; a period cut short by a moved reset time; a gap between two periods; the time before the first sample with spend; a reset on the 31st; a month with a daylight-saving change in the local zone; a switch of period from monthly to weekly; a limit that changed inside a period; a stored limit with no period and one with no reset time; a stored limit with a `€` symbol; a gateway used amount of 0; a period past its reset with no new reading; a day with partial and with unavailable coverage; and records in several Agent groups, plus Codex records that must not count.

## Verification

Gateway card and head (stories 1 to 15, 20, 24, 25, 27, 29, 30)

- Surface: the Spend section at 1100 px and 390 px, and `gx server stats spend --json`, on the gateway fixture.
- Flows: flow 254 (Spend page desktop) must still pass on the non-gateway shapes; flow 250 (Spend history) must still pass.
- Checks: on the gateway fixture the Claude row shows the 5-hour or weekly cards (if any) and a gateway period card titled "Claude · monthly gateway period", with the bar size named. The head shows "$X of $Y" from the newest reading and the `spend.db` Claude total of the period and the share as a whole percent; the share equals the total over the used amount. A Codex record in the period changes none of these numbers. Daily bars show for a monthly period, hourly for a weekly one and 15-minute for a daily one. The right axis and the line show the percent of the limit, the "Now" marker and the shaded future show on the current period only. "No limit reading" bands, "Reset early" and the gap mark show as on the other cards. A limit raised inside a period draws no "Reset early". A gap day shows "No spend data", a partial day the overlay and note, and the total and the share read "at least". Pick an Agent group: bars, legend and "Showing <group> only" follow, and the head total and share do not change. With a `€` symbol both totals show in their own currency with no share. With a gateway used amount of 0 no share shows. A period past its reset with no new reading shows "No open period yet" with the step buttons. At 390 px the card fits with no sideways scroll. `gx server stats spend --json` returns the window with the gateway fields, and the exit code is 0.
- New flows or scenarios to write: the gateway fixture above, and a flow `spend-gateway.e2e.ts` (or a new test group in `spend.e2e.ts`) for the card, head, group picker, `€` and the phone width.

Previous periods and stepping (stories 16 to 23, 33)

- Surface: the Spend section on the gateway fixture and `gx server stats spend --json` with the existing step param naming the gateway limit id and a window start (the flag spelling is the existing one).
- Flows: flow 262 (previous windows) must still pass.
- Checks: Previous from the current period lands on the next earlier real period: its end is that period's reset time, its start is one calendar month earlier (the 31st clamp case ends on the last day of the shorter month), it has its own bars, line, gateway amount (its last sample) and no "Now" marker or shaded future. A period cut short by a moved reset time ends at the next period's start, so no bar and no spend counts twice. A gap between two real periods is skipped. A past period built from a daily or weekly reading steps back by 1 day or 7 days. A history that switched from monthly to weekly keeps each period as it was. The time before the first reading shows periods with spend bars, "No limit reading", the `spend.db` total and no share, down to the period holding the first Claude spend day; "Previous" is disabled there. "Next" is disabled on the current period, and "Current" returns to it. The step is in the URL, a reload shows the same period, and it stays after a new reading arrives. A daylight-saving day in a monthly period is one daily bar. The CLI with a step returns that period's bounds, bars, coverage and gateway fields, with exit code 0, and an unknown start returns the existing step error with a non-zero exit.
- New flows or scenarios to write: the same gateway fixture, with a step test in the new flow, and Go tests over the read for the calendar and switch cases.

No card, the Claude row line and unchanged cards (stories 2, 26, 28, 31, 32)

- Surface: the Spend section on a non-gateway machine (`spend-page`, scenario `fresh-machine`), on the `spend-limit` shapes `no-period` and `no-limit`, and the Cost and effort cards.
- Flows: flows 254, 257 (fresh machine) and 250 must still pass unchanged.
- Checks: with no stored gateway limit (a `limits`-mode machine, the `no-limit` shape, `fresh-machine`) the Spend section shows no gateway card and the same lines as before. With a stored limit with no period or no reset time (the `no-period` shape) no gateway card shows and a short line says why. With the card showing on a machine with no 5-hour or weekly limit, "No limit readings yet for Claude" is not shown. The "has no 5-hour limit" line is unchanged where it applies. The Cost and effort cards "Claude spend" and "Claude spend limit" show the same numbers as before. `gx server stats spend --json` on a non-gateway machine has no gateway window.
- New flows or scenarios to write: steps in the new flow for the `no-period` and `no-limit` shapes (a stored limit with no reset time, one with no period).

## Out of Scope

- The Cost and effort cards "Claude spend" and "Claude spend limit": they keep the forecast and the per-day gateway history.
- The Spend project filter: Milestone `project-filter`.
- Splitting spend by Design or Slice step and the spike drill-down: Milestones `spend-by-step` and `spike-investigation`.
- A custom range for the gateway period, and a gateway period on a custom range card.
- Pruning `spend-history.json`, or changing how it keeps samples.
- A per-limit-point dollar figure for the gateway card.
- Converting between currencies.
- Codex spend in the gateway card.
- Deciding whether A7 holds: that is the Person's call at the Gate, from this card.

## Further Notes

- The gateway amount covers the whole account. `spend.db` counts only sessions on the machine that runs gx, so the share can be well under 100% when other machines or people share the account. This is what A7 tests, and the card shows it as it is.
- The Person's main Mac runs in `mode: limits` and has no `spend-history.json`, so A7 needs a machine in gateway mode, or the fixture.
- The gateway reset text prints the zone of the machine or of the account (parse tests show both `(UTC)` and `(Asia/Jerusalem)` for the same instant). Only the instant is stored, so calendar math in UTC is the one rule that does not depend on the printed zone.
- Prior specs in this folder: `spend-stats-hourly-spend.md` (windows, limit line, coverage, Agent group picker) and `spend-stats-stats-sections.md` (previous windows, custom range and bar sizes).
