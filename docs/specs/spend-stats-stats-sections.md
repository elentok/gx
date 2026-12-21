# Stats sections and ranges

## Problem Statement

The Stats page is one long scroll of nine sections, and the Spend page is a separate route that the Person reaches through a header button. On the Spend page the Person sees only the current 5-hour and weekly windows, so a spike from last week or last month cannot be looked at, and there is no way to look at an arbitrary stretch of days. The Tokens and Spend (est.) cards under Cost and effort still read the old token ledger. It misses about 82% of Codex dollars, so the cards carry an undercount note instead of the right number.

## Solution

The Stats page gets a section switcher: a left sidebar on wide screens and a dropdown picker on narrow screens. It has one entry per section: Spend, Throughput, Cost and effort, Grilling, Friction, Launch, Design, Web performance and Mental health, plus Pinned while a card is pinned. Each section has its own URL. The old Spend page becomes the Spend section, and `#/stats/spend` still opens it.

In the Spend section the Person can step back and forward through previous 5-hour and weekly windows, and can pick a custom range of up to 90 days. A custom range is a sum of records at read time, with no stored totals, and picks its bar size from its length. The Tokens and Spend (est.) cards read `spend.db`, so they count all Codex spend, and the undercount note goes away.

## User Stories

1. As a Person, I want a section switcher on the Stats page with one entry per section, so that I open one section at a time and not a long scroll.
2. As a Person on a wide screen, I want the switcher as a left sidebar, so that every section is one click away and the current one is clear.
3. As a Person on a narrow screen, I want the switcher as a dropdown picker, so that it fits the phone layout.
4. As a Person, I want every section to have its own URL, so that I can bookmark and share it.
5. As a Person, I want `#/stats/spend`, `#/stats/throughput`, `#/stats/cost`, `#/stats/grilling`, `#/stats/friction`, `#/stats/launch`, `#/stats/design`, `#/stats/web-performance` and `#/stats/mental-health` to open their sections, so that URLs are predictable.
6. As a Person, I want `#/stats` to open Throughput, so that the bare Stats link still lands on a section.
7. As a Person, I want the old `#/stats/spend` link and the old "Spend" header button replaced by the Spend section, so that there is one way to reach Spend.
8. As a Person, I want a Pinned section in the switcher only while a card is pinned, so that the list stays short.
9. As a Person, I want a pinned card to leave its own section and show in Pinned, as it does today, so that pinning keeps its meaning.
10. As a Person, I want the eight old sections to keep the Project and Range selects, and the query params to stay on the section they apply to, so that I filter as before.
11. As a Person, I want the Spend section to show its own window and range controls and the Agent group picker, with no Project select, so that I see only filters that work there.
12. As a Person, I want the "← Stats" link gone from Spend, because the switcher replaces it, so that navigation is one pattern.
13. As a Person, I want the old sections to load with one fetch, so that switching between them is quick.
14. As a Person, I want a "Previous" button on each Claude and Codex window card, so that I can look at the window before the one shown.
15. As a Person, I want a "Next" button and a "Current" jump, so that I can walk forward and return to now.
16. As a Person, I want the step kept in the URL, so that a previous window can be shared and reloaded.
17. As a Person, I want "Previous" to step to the next earlier real window in the limit history, with the same bars, bands, coverage and "Reset early" rules and no "Now" marker, so that I see a window the provider really had and not a guessed slice of time.
18. As a Person, I want the time before a limit's first reading to show back-to-back windows with their spend bars and "No limit reading" over the chart, so that I still see the spend.
19. As a Person, I want stepping back to stop at the first day with a spend record or stored coverage, so that I do not walk into empty history.
20. As a Person, I want previous 5-hour windows to keep 15-minute bars and previous weekly windows to keep hourly bars, so that sizes match the current cards.
21. As a Person, I want From and To date inputs for a custom range, so that I choose whole local days, both inclusive.
22. As a Person, I want a range of more than 90 days to show an inline error and no chart, so that I know the limit.
23. As a Person, I want the custom range in the URL (`?from=YYYY-MM-DD&to=YYYY-MM-DD`), so that I can share it.
24. As a Person, I want a one-day range drawn in 15-minute bars, a range of 2 to 14 days in hourly bars and a longer range in daily bars, so that the detail fits the length.
25. As a Person, I want the card to name its bar size, so that I do not guess it.
26. As a Person, I want a custom range to show one Claude card and one Codex card stacked by Agent group, so that I see which kind of work spent the money.
27. As a Person, I want no limit line and no per-limit-point figure on a custom range card, because no single window applies, so that I am not shown a wrong number.
28. As a Person, I want a custom range that ends today to show a partial last bar and the "Now" marker, so that I know it is still filling.
29. As a Person, I want the Agent group picker and the coverage bands to work on a custom range as on window cards, so that I read gaps and filter the same way.
30. As a Person, I want a total with a data gap to read "at least $X" on a custom range, so that I do not trust an incomplete number.
31. As a Person, I want a custom range read from `spend.db` with no stored totals, so that it is always current.
32. As a Person, I want a 90-day range to load fast, so that the page stays usable.
33. As a Person, I want the Tokens card under Cost and effort to read `spend.db`, so that it counts all Codex spend.
34. As a Person, I want the Spend (est.) card to read `spend.db`, so that it counts all Codex spend.
35. As a Person, I want the undercount note gone from both cards, so that the page does not warn about a problem that is fixed.
36. As a Person, I want Tokens to be input, output, cache read and cache write together, so that the number means one thing.
37. As a Person, I want the two cards stacked by the Agent groups `spend.db` stores, with the Chat name and the Spend page colours, so that a group looks the same everywhere.
38. As a Person, I want the Claude and Codex split in the card's tooltip, so that I keep that detail.
39. As a Person, I want a day to show no bar only when both Claude and Codex are unavailable that day, and the "older days from ticket stamps" and "older days count Codex as $0" notes gone, so that a gap is not read as a low day.
40. As a Person, I want a day where either harness is partial or unavailable (and the other has data) to keep its bars in the lighter style with a "may be incomplete" note that names the harness with the gap, so that I know which side may be low.
41. As a Person, I want the cards to follow the 14, 30 and 90 day selector and the Project select, so that they match the other cards.
42. As a Person with a project picked, I want the cards to show that project's total, so that I see its spend.
43. As a Person with a project picked, I want a separate "Unassigned" line in the headline and tooltip for records with no gx project (Codex sessions whose working folder is in no gx checkout), so that I see what the filter left out.
44. As a Person with All projects picked, I want the full total and no Unassigned line, so that the headline stays plain.
45. As a Person, I want the One-off spend, Judge spend and Claude Agent groups cards to stay as they are, so that this change stays one reviewable change.
46. As a Person, I want Pinned to stay open, with a hint "Nothing pinned. Pin a card to see it here.", when I unpin the last card while I am on it, so that the page does not jump away under me.
47. As a Person, I want a To date after today to show an inline error, so that the bar size and the 90-day count never include future dates.
48. As a Person, I want days before a harness's first coverage day on a custom range to draw as unavailable, as on window cards, so that missing history is not read as $0.
49. As a Person, I want a Codex session's spend counted under the gx project that gx knows the session belongs to, or, for a session outside gx, the gx project whose checkout or worktree holds its working folder, so that the project filter finds Codex spend even after a worktree is deleted.
50. As a Person, I want a Codex session that gx does not know and whose working folder is in no gx checkout to count as Unassigned, so that it is never hidden in a project's total.
51. As a Person, I want each record to keep its full original working-folder path, so that later stats can split spend by worktree.
52. As a Person with Codex spend stored before this change, I want a one-time migration to fill the working-folder path and fix the project of those records, so that old and new Codex spend filter the same way.

## Implementation Decisions

### Section switcher

- The Stats page shows one section at a time. The entries, in order: Spend, Throughput, Cost and effort, Grilling, Friction, Launch, Design, Web performance, Mental health, and Pinned only while at least one card is pinned. Where Pinned sits in the list is the implementer's choice.
- Wide screens show a left sidebar. Narrow screens (the app's existing phone layout) show a dropdown picker with the same entries. The current section is marked in both.
- URLs: `#/stats/<slug>`, with slugs `spend`, `throughput`, `cost`, `grilling`, `friction`, `launch`, `design`, `web-performance`, `mental-health` and `pinned`. `#/stats` opens Throughput. An unknown slug replaces the URL with `#/stats/throughput` (history replace, not a new entry), so the URL names the section shown. `#/stats/pinned` opened with nothing pinned shows an empty Pinned section with the hint "Nothing pinned. Pin a card to see it here." and keeps its URL.
- Query params (`project`, `range`, `dev`, `perf` for the old sections; `group`, window step, `from` and `to` for Spend) stay on the section they apply to. Switching section does not carry another section's params. The Project and Range selects carry over between the eight old sections, as they are shared.
- The eight old sections keep one `GET /v1/stats` fetch for the page, so switching between them does not refetch. The section switcher replaces the header "Spend" button and Spend's "← Stats" link.
- Pinning is unchanged: a pinned card leaves its own section and shows in Pinned, and an unpinned card returns. The Pinned entry shows only while a card is pinned, with one exception: when the last card is unpinned while Pinned is open, the page stays on the empty Pinned section with the hint above, and the Pinned entry stays in the switcher while the Person is on it. When the Person leaves Pinned, the entry goes.

### Spend section: previous windows

- Each Claude and Codex window card gets "Previous" and "Next" buttons and a "Current" jump. The step is per limit and lives in the URL; the encoding is the implementer's choice (a count of steps back, or the window's reset time), and a reload or a shared link shows the same window. A step by count must keep showing the same window after new readings arrive, so the implementer chooses an encoding that does.
- "Previous" steps to the next earlier real window found in the limit history. Every limit sample stores its own reset time, so the history holds each past window's real reset. Reset times within 5 minutes are one reset (as the current-window rule in the hourly-spend spec). A real window is `[reset - span, reset)`, with span 5 hours or 7 days. Only a reading with a reset time that opens a started window adds a real window: a reading with no reset time, and an unstarted reading (as the current-window rules ignore, such as a Codex reading at 0% whose reset is its reading time plus 7 days), add none. Real windows are not end to end: a real window starts at the first use after the last one ended, so there can be a gap between two of them, and a gap between two real windows is skipped. A window that an early reset cut short (the next real window starts before its reset) ends at the next real window's start, so two windows never overlap and no spend counts twice; its bars stop there and its "Reset early" marker shows. Its limit line, outages and "Reset early" markers use the same rules as the current card, drawn from the readings whose reset time is that window's reset, with no "Now" marker and no shaded future.
- Back-to-back windows (the span ending where the window above starts) are used only before the limit's first reading in the history, down to the first day with a spend record or stored coverage. A gap after that first reading is never filled, even when it has no readings. Such a window shows its spend bars and the label "No limit reading" over the chart. The per-limit-point figure is hidden when there is no reading.
- Stepping back stops at the first day with a spend record or stored coverage in `spend.db` for that harness (coverage rows come from the spend import and the collectors, and a day with only an unavailable or partial coverage row counts): "Previous" is disabled there. "Next" is disabled on the current window.
- The stepping is built so the Claude gateway monthly period, which stays in Milestone `spend-filters`, can reuse it: the step walks an ordered list of past periods of one limit, whatever the span, and nothing in it assumes 5 hours or 7 days beyond the span value.
- Bar sizes do not change: 15-minute bars for a 5-hour window, hourly bars for a weekly window. Coverage bands, partial-day notes, "at least $X" and the Agent group picker work as on the current card.
- The spend read route and its CLI verb accept the window step per limit, and return the same wire shape for a previous window as for the current one. The names and encoding are the implementer's choice.

### Spend section: custom range

- Controls: From and To date inputs for whole local days, both inclusive, next to the window controls. A custom range is in the URL as `?from=YYYY-MM-DD&to=YYYY-MM-DD`; with it present the cards show the range, and "Current" returns to the windows.
- A range over 90 days (To minus From plus one day) shows an inline error and no chart. A To before From is also an inline error, and so is a To after today, so the bar size and the 90-day count never include future dates.
- Bar size counts calendar dates: one date is 15-minute bars, 2 to 14 dates are hourly bars, more than 14 are daily bars. The card names its bar size.
- The range shows one Claude card and one Codex card, each stacked by Agent group, with a dollar axis, a legend with dollars per group and the same hover tooltip fields as window cards except the limit reading. There is no limit line, no limit axis and no per-limit-point figure. Both cards always show on a custom range, whatever the account's limits are. When a harness has no spend in the range the card shows empty bars and "No <harness> spend in this range".
- A range that ends today draws its last bar partial (spend up to now) and shows the "Now" marker with nothing shaded beyond it.
- Daily bars sum by the record's local day, which includes records with no time. 15-minute and hourly bars sum by the record time, so a record with no time is in no bar, and its day is partial.
- Coverage: unavailable days and partial days draw the same bands and notes as on window cards, in every bar size. Days before a harness's first coverage day draw as unavailable, as on window cards. A total with a gap reads "at least $X" with a line naming the gap.
- The Agent group picker filters a custom range as it does the windows, and the `group` param works with the range params.
- A custom range reads from `spend.db` at read time. No stored hourly or daily total is added, no aggregate table. Assumption A6: a custom range of up to 90 days reads from `spend.db` in under 250 ms. A6 was measured by the research ticket `gx:spend-stats-stats-sections/03` (findings: branch `research/spend-stats-a6-read-timing`, file `docs/research/spend-stats-a6-read-timing.md`), on a seeded `spend.db` of 2,378,680 records (821 MB), with about 530,000 Claude records in the 90-day range (12.9 times the last 7 days). With the OS file cache warm, every case is under 250 ms, with and without a group: 1 date 1.4 to 1.8 ms, 14 dates about 18 ms, 15 dates about 17 ms, 90 dates about 102 ms (Codex about 12 ms; both harnesses about 114 ms). After `sudo purge` the 90-date Claude read took about 706 ms (one run). So A6 holds with the index pages in the OS file cache, and the first 90-day read after a reboot or a long idle can be slower than 250 ms at that scale. The live database held 224,871 records, about 10 times fewer, and was not measured OS-cold. The cost follows the records in the index range (about 0.19 µs each warm), not the index choice, the bucketing or the rows returned. No stored total is needed by the warm numbers. The build does not measure A6 as an open question. The ADR on spend records (ADR 0056 notes the 250 ms revisit rule) records these numbers.
- The route and CLI verb take the range (`from`, `to`) and keep the optional group. The wire shape is the implementer's choice, and `gx server stats spend --json` returns it, as ADR 0028 requires.

### Tokens and Spend (est.) cards

- These two cards, under Cost and effort, read their numbers from `spend.db` at read time. Their daily sums come from the store's per-day sum, so no new aggregate is added. Claude and Codex are both counted, including Codex subagents and sessions outside gx.
- Tokens = input + output + cache read + cache write. Spend (est.) = the stored estimated dollars.
- They are stacked by the Agent groups `spend.db` stores (so Chat, not Interactive, and the finer Claude groups), with the Spend page colours for groups. A group that did not spend in the range does not show. The tooltip keeps the Total row and the Claude and Codex rows.
- Coverage: coverage is stored per harness and day, and these cards add Claude and Codex together. A day before a harness's first coverage day counts as unavailable for that harness (as story 48), so with range 90 the days before Claude's first coverage day are not read as Claude $0. A day shows no bar only when both harnesses are unavailable that day. A day where either harness is partial or unavailable, and the other has data, keeps its bars in the lighter style, and its tooltip says "may be incomplete" and names the harness with the gap. The "older days from ticket stamps" and "older days count Codex as $0" notes, the stamp and rebuilt day styles and the ticket-stamp fallback are removed from these two cards.
- The cards follow the 14, 30 and 90 day selector and the Project select. With a project picked, the card shows that project's total (records whose project equals the pick) and a separate "Unassigned" line, in the headline and in the tooltip, for the spend of records with no project. Unassigned is not a stacked bar. Spend of other projects is in neither number. With All projects, the full total shows and there is no Unassigned line. (Decided in the "Cards project filter" ticket.) The filter and Unassigned rest on one meaning of `project`, set out in the next block.

### Project of a record

- `project` on a record is the gx project name (the value the Stats Project picker holds), or "" when the record has no gx project. Claude records and the Claude rows imported from the old ledger already store it this way, and they are not changed.
- Codex records stored today hold the root rollout's working-folder path in `project`, so a project filter would miss them. From this change the Codex collector sets `project` at write time in this order: (1) the gx project from the gx session evidence, when that evidence names the root rollout (the same attribution Claude records use, `attr.Of(session).Project`, and the one `migrations.CodexEvidence` walks per project); (2) otherwise the gx project whose checkout or worktree holds the working folder; (3) otherwise "". The folder match needs its own resolver that returns "" when no checkout holds the folder: the existing `check.ResolveProject` falls back to the folder's base name and is not used for this. A subagent or fork takes its root's value, as it takes its root's group. When gx evidence for a root arrives after its records were written (for example the server was down), a rewrite pass sets the project, as `RewriteCodexGroups` does for groups. The cards do not match the folder at read time.
- Records get a new `cwd` field that stores the full original working-folder path of the Codex root rollout, unchanged. It is only stored: this change builds no per-worktree feature, and the field is kept for later per-worktree stats. Claude and imported records have an empty `cwd`. The implementer picks the column name and type.
- A new migration step, run by the server like the other migration steps (ADR 0045) and once per machine, fills `cwd` for every existing Codex record from its old `project` path, then rewrites `project` with the rule above, so a gx-started session whose worktree is gone keeps its gx project from the evidence. A session with no gx evidence and a path from a checkout that no longer exists cannot match and becomes "" (Unassigned). A later read of a grown rollout keeps `cwd` and `project` (the store's upsert writes every column). It is idempotent, so a run after a crash or a restart changes nothing more, and it does not touch Claude or imported rows. It is recorded as done only after it ends.
- The undercount note and the link to it are removed from both cards.
- The One-off spend, Judge spend and Claude Agent groups cards and the limit-burn and quota cards keep their current sources. The old token ledger and its writes stay.

### ADR

- The spend-records ADR gets the A6 measurement (90-day read, record count, duration) and a note that the Tokens and Spend (est.) cards now read `spend.db` while the token ledger stays for the other cards. The implementer picks whether this is an edit to that ADR or a new one.

## Testing Decisions

- A good test drives the product through its real surfaces and asserts what the Person sees: which section shows, the URL, the bars, totals, bands and notes. It does not assert component structure, query text or wire field names.
- Seam 1, the Spend read (`gx server stats spend --json` with window step and range params): fixture Claude transcripts and Codex rollouts, a seeded limit history and a controlled clock through the real read. Reason: it is the highest seam for previous windows, ranges, bar sizes, coverage and totals, and the CLI is required by ADR 0028.
- Seam 2, the Stats read (`gx server stats --json`) for the two cards: records in `spend.db` with and without a project, and with and without coverage, through the real server. Reason: the cards' numbers, the Unassigned share and the coverage days are server facts.
- Seam 3, the Stats page in the browser: the switcher on wide and phone widths, the section URLs, Pinned, previous-window buttons, the range inputs and the cards' look, driven through the fixture scenarios and flows. Reason: the switcher, URL and drawing rules live only in the web code.
- Prior art: the Spend and Stats scenarios and flows from the hourly-spend milestone (scenario `spend-page`, flow 184 for the Stats cards, flow 182 for the phone), the Spend read tests, and the Stats cost tests. Follow the repo's Go and Playwright test rules for waits and state files.
- Seam 4, the migration and the Codex collector: a state dir with Codex records in the old form (a path in `project`), a fixture checkout and worktree, and new rollouts, through the real startup migration and poll. Reason: the project rule is set at write time and rewritten once, and both live behind the server start.
- Fixtures needed: an older real window with limit readings, with a gap before it, with an unavailable day, a partial day and an early reset inside it, a window cut short by a moved-reset early reset, an unstarted reading, an idle gap between real windows, the time before the first reading, a first day of spend data, a custom range of 1 date, 2 dates, 14, 15 and 90 dates and 91 dates, a range ending today, a To after today, a range that starts before a harness's first coverage day, an unavailable and a partial day inside a range, a record with no time in a range, records with a project, with another project and with none, a mixed day (Claude unavailable and Codex observed, and the reverse, and one partial), a day with both harnesses unavailable, a Codex rollout with gx evidence whose worktree is deleted, one in a checkout, in a worktree and in no gx folder, a grown rollout read again after the migration, old-form Codex records (one with a path of a deleted checkout), and a pinned card.

## Verification

Section switcher and URLs (stories 1 to 13, 46)

- Surface: the Stats page at 1100 px and 390 px.
- Flows: flow 184 (Live token ledger) and flow 182 (phone) must still pass after their paths are updated to the sections.
- Checks: at 1100 px a left sidebar lists Spend, Throughput, Cost and effort, Grilling, Friction, Launch, Design, Web performance and Mental health, with the current one marked. At 390 px the sidebar is gone and a dropdown picker lists the same entries. Opening `#/stats` shows Throughput. Each of `#/stats/spend`, `throughput`, `cost`, `grilling`, `friction`, `launch`, `design`, `web-performance` and `mental-health` shows only its section. `#/stats/pinned` opened with nothing pinned shows an empty Pinned section with "Nothing pinned. Pin a card to see it here." and keeps its URL. An unknown slug replaces the URL with `#/stats/throughput` and the browser Back button does not return to the unknown slug. Pin a card: a Pinned entry appears, the card shows in Pinned and not in its own section. Unpin it from its own section: Pinned disappears. Unpin the last card while Pinned is open: the page stays on the empty Pinned section with the hint, the URL stays `#/stats/pinned` and the Pinned entry stays in the switcher; switch to another section and the entry is gone. In an old section the Project and Range selects show and drive the cards. Pick a project and range 30 in Throughput, switch to Grilling: the selects still show them and the URL keeps both. Switch to Spend: its URL has no `project` or `range`. Set `group` in Spend, then switch to Cost and effort: the URL has no `group`. Spend has no Project select and no "← Stats" link, and the Stats page has no "Spend" header button. Switching between old sections makes no second `/v1/stats` request.
- New flows or scenarios to write: a flow `stats-sections.e2e.ts` for the switcher on the Stats scenario, with a phone viewport step.

Previous windows (stories 14 to 20)

- Surface: `gx server stats spend --json` with the window step, and the Spend section on scenario `spend-page`.
- Flows: a new step in `spend.e2e.ts`.
- Checks: stepping one window back on the Claude 5-hour card shows the next earlier real window in the seeded limit history: its end is that window's reset time (reset times within 5 minutes merged), its start is the reset minus 5 hours, there are 15-minute bars and no "Now" marker. When a gap lies between that window and the current one, the gap is not part of either card. The weekly card steps back the same way with 7 days and hourly bars. The step is in the URL and a reload shows the same window, also after a new reading arrives. A previous window with readings draws only readings of its own reset time as its limit line. In the older-window fixture (an unavailable day, a partial day and an early reset inside it), the stepped-back card shows the "No spend data" band, the partial-day overlay and note, the total as "at least $X" with the gap line, and the dashed "Reset early" marker with its time. An early reset that moved the reset time by more than 5 minutes: the cut-short window ends at the next real window's start, its bars stop there, the two windows share no bar and no spend counts in both. Stepping back across unstarted readings (Codex at 0% with reset = reading time + 7 days) and readings with no reset time adds no window. An idle gap between two real windows, with or without readings in it, is skipped and gets no back-to-back window. The time before the limit's first reading shows back-to-back windows with spend bars, "No limit reading" and no per-limit-point figure. "Previous" is disabled at the first day with a spend record or stored coverage. "Next" is disabled on the current window, and "Current" returns to it. `gx server stats spend --json` with a step returns the previous window's bounds, bars and coverage, and the CLI exit code is 0.
- New flows or scenarios to write: a fixture shape of `spend-page` with an older real window with readings (with a gap before it, an unavailable day, a partial day and an early reset inside it), a window cut short by an early reset that moved the reset time, an unstarted Codex reading and a reading with no reset time, an idle gap between two real windows, the time before the first reading, and the first spend day.

Custom range (stories 21 to 32, 47, 48)

- Surface: `gx server stats spend --json --from <day> --to <day>` (the flag names are the implementer's) and the Spend section.
- Flows: a new step in `spend.e2e.ts`.
- Checks: a one-date range shows "15-minute bars"; 2 and 14 dates show "Hourly bars"; 15 and 90 dates show "Daily bars". 91 dates shows an inline error and no chart. A To before From shows an inline error, and so does a To after today (no chart, and no future date in the count). A range that starts before a harness's first coverage day draws those days as unavailable ("No spend data", no bars) for that harness. The range is in the URL and a reload keeps it. There is one Claude card and one Codex card, stacked by Agent group, with no limit line and no per-limit-point figure. A range that ends today shows a partial last bar and the "Now" marker. An unavailable day shows "No spend data" and no bars, a partial day keeps its bars with the overlay and note, and a total with a gap reads "at least $X". A record with no time is in no 15-minute or hourly bar and is in its day's daily bar. The group picker rescales the range cards. With no spend of a harness in the range, its card says "No <harness> spend in this range". The CLI exits 0 and returns bars whose total equals the fixture's unique records priced at their stored dollars. Timing (A6): this entry runs no timing check. A6 was measured by research ticket `gx:spend-stats-stats-sections/03` before the build (warm about 102 ms for 90 dates, OS-cold about 706 ms, one run), and the ADR records its result.
- New flows or scenarios to write: a range fixture shape of `spend-page` (a To after today, a range before a harness's first coverage day), and a Go test for the range sums and bar-size rule.

Tokens and Spend (est.) cards and the project of a record (stories 33 to 45, 49 to 52)

- Surface: `gx server stats --json --range 14` and the Cost and effort section on the Stats scenario.
- Flows: flow 184 (Live token ledger), updated to the new card source.
- Checks: with Codex records from a session outside gx in `spend.db`, the Tokens and Spend (est.) cards count them, so their totals equal the fixture's `spend.db` sums (tokens as input + output + cache read + cache write) over the range. Neither card shows the undercount note or its link. Groups are the stored Agent groups and Chat shows as "Chat", never "Interactive". Hover a day: the tooltip shows Total, Claude and Codex. A day with both harnesses unavailable shows no bar and none of the stamp notes appears. A mixed day (Claude unavailable and Codex observed, the reverse, and one where a harness is partial) keeps its bars, is drawn lighter, and its tooltip says "may be incomplete" and names the harness with the gap. A partial day is drawn lighter and its tooltip says "may be incomplete". With range 90, a day before Claude's first coverage day (Codex has data) is drawn lighter with "may be incomplete" naming Claude, not as Claude $0. Pick a project: the headline shows that project's total and a separate "Unassigned" line for no-project records, and the tooltip shows it too, with no Unassigned bar. A Codex rollout that gx evidence ties to the picked project counts in that project's total even after its worktree is deleted. A rollout with no gx evidence whose working folder is in the checkout or a worktree of the picked project counts there too, and one whose folder is in no gx checkout counts in Unassigned and in no project's total. Migration: start a server on a state dir with old-form Codex records (a working-folder path in `project`). Expect each record's `cwd` to equal the old path, its `project` to be the matching gx project or "" (a gx-started session whose worktree is deleted keeps its gx project from the evidence; a path of a deleted checkout with no evidence gives ""), Claude and imported records unchanged, and a second start to change nothing. A new Codex rollout stores `project` by the rule and the full path in `cwd`, and a subagent takes its root's project. After the migration, a rollout that grows is read again and the stored row keeps its `cwd` and `project`. Evidence that arrives after the records were written sets the project through the rewrite pass. All projects shows the full total and no Unassigned line. Range 14, 30 and 90 each change the cards. The One-off spend, Judge spend and Claude Agent groups cards show their old values.
- New flows or scenarios to write: records in the Stats scenario for a no-project Codex session, a Codex session in a checkout and one in a worktree, a project, a mixed-coverage day, a day with both harnesses unavailable and a partial day, and a Go test of the migration over old-form Codex records.

## Out of Scope

- The monthly gateway period and the Spend project filter: Milestone `spend-filters`. The previous-window stepping is built so the monthly period can reuse it.
- A per-worktree stat or filter. The `cwd` field only stores the path for later.
- Splitting spend by Design or Slice step and the spike drill-down: Milestones `spend-by-step` and `spike-investigation`.
- Moving the One-off spend, Judge spend and Claude Agent groups cards, and the limit-burn and quota cards, to `spend.db`.
- Changing the old token ledger or its writes.
- A stored hourly, daily or range aggregate table.
- A limit line, or per-limit-point dollars, for a custom range.
- Changing `project` on Claude records or on rows imported from the old ledger.
- A range over 90 days.
- Reworking the cards of the eight old sections other than the two named.

## Further Notes

- Spend windows are summed from raw records at read time (ADR 0056, with its 250 ms revisit rule). On 2026-12-13 a 91-day count held about 5.2 times the records of the last 8 local days (209,337 against 40,645). A strict 7-day against 90-day count gives about 7.0 (209,530 against 29,812). The ratio grows as Claude history grows, so the design does not rely on it. On 2026-12-13 the live `spend.db` held 224,871 records (147 MB) and `gx server stats spend` took 23 ms.
- The limit history is never pruned, so older windows have their readings for as long as gx has recorded them. Claude transcripts on the Person's machine start 2026-10-22 and are sparse before about 2026-11-12. Codex rollouts start 2026-03-06.
- The old Tokens and Spend cards missed about 82% of Codex dollars. After this change they read the same store as the Spend section.
- Prior spec: the hourly-spend spec in this folder (windows, limit line, coverage and the Agent group picker).
