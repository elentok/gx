# Hourly spend

## Problem Statement

The Person cannot see when estimated spend happened. Stats shows spend per local day, split by Agent group, so a spike inside the 5-hour or weekly limit window cannot be lined up with the limit percentage that jumped. The old token ledger drops the time of each response: the live poll adds a session's change to the poll day. Codex is worse. The live poll meters only sessions gx launched ($55.01 counted against $96.26 spent on 2026-12-10), and the past rebuild skips compressed rollouts and `archived_sessions/`, so it sees 18% of Codex dollars. The usage-by-group store keeps one record per Claude response but drops its time, rewrites a 68 MB JSON file on every collection, and re-reads all 9.35 GB of transcripts on almost every 30-second tick while a session runs.

## Solution

A new Spend page under Stats (`/stats/spend`) shows estimated dollars by Agent group for Claude and Codex, in the provider's real current window: the 5-hour window with 15-minute bars and the weekly window with hourly bars. A Codex card shows only the windows its account has. The limit percentage is drawn over the bars as a step line, so the Person sees whether a jump in the limit lines up with a jump in spend. Gaps in spend data and in limit readings are shown, never hidden.

Behind the page, one SQLite database keeps one record per Claude response and per Codex request, each with its time. Bars are a sum at read time. The database is filled once, at startup, from every transcript and rollout on the machine, and then kept current by reading only changed files. Codex sessions started outside gx are counted live. Claude limits are read every 15 minutes while Claude spend is recent, so the limit line has enough points.

## User Stories

1. As a Person, I want a Spend page under Stats, so that I can see when my estimated spend happened and not only on which day.
2. As a Person, I want a link to the Spend page at the top of the Stats page and a "Stats" link back, so that the two pages feel like one area.
3. As a Person, I want the page to say its dollars are estimates for all projects, so that I do not read them as a bill or as one project's spend.
4. As a Person, I want a Claude card for the current 5-hour window with 15-minute bars, so that I can see spend inside the window that limits me.
5. As a Person, I want a Claude card for the current weekly window with hourly bars, so that I can see how the week is going.
6. As a Person, I want a Codex card for the current weekly window, so that I can see Codex spend next to Claude.
7. As a Person on an account with no Codex 5-hour limit, I want no Codex 5-hour card and a line saying so, so that I do not look for a missing chart. A card exists only for a limit the provider's latest limits response includes, so an account that does have that limit gets its card and one that lost it does not.
8. As a Person, I want each window to be the provider's real window taken from its reset time, so that the bars match the limit and not a rolling guess.
9. As a Person, I want the window's start and end, its dollar total, the limit percentage, the time to reset and the dollars per limit point on each card, so that I can read the window at a glance.
10. As a Person, I want bars stacked by Agent group, so that I can see which kind of work spent the money.
11. As a Person, I want Claude bars to use the finer Agent groups of the Stats Agent group section, so that Queue work is not one lump.
12. As a Person, I want the plain-chat group called Chat on every page, so that it is not confused with Design sessions.
13. As a Person, I want a legend with the dollars per group, listing only groups that spent in the window, so that the legend stays short.
14. As a Person, I want Triage to show only when a gx-triage session spent, so that I am not shown empty groups.
15. As a Person, I want Codex spend outside gx shown as "Outside gx", so that a bar named Other does not hide that most Codex spend is my own `codex` use.
16. As a Person, I want a left axis in dollars and a right axis in limit percent, so that both read on one chart.
17. As a Person, I want a "Now" marker and the rest of the window shaded, so that I see what has happened and what is still ahead.
18. As a Person, I want a hover tooltip with the time range, dollars per group, the total and the limit reading, so that I can inspect one bar.
19. As a Person, I want the limit drawn as a step line that starts at the window's first reading and runs to now, so that it never shows a rise that did not happen.
20. As a Person, I want a break in the limit line and a hatched "No limit reading" band when there was no reading for more than two hours, so that a stale value is not carried across an outage.
21. As a Person, I want a provider's early reset that drops the percent while the reset time stays the same to break the line, drop it to its new level and show a "Reset early" marker with its time, so that I understand a sudden fall. (An early reset that moves the reset time opens a new window; the card then shows that window.)
22. As a Person, I want spend before a "Reset early" marker to stay in the dollar total of the same window, so that the total still means what was spent.
23. As a Person, I want the dollars per limit point to count every group's spend since the current line segment began (the latest "Reset early" marker, or the window start) divided by the latest percent, and to stay the same under a group filter, so that the figure matches the limit line and means one thing. It is hidden at 0% or when no window is open.
24. As a Person, I want a window that is not open (its reset time has passed, or Codex is unstarted) to show "No open window yet" and a line saying what starts the next one, so that I know no window is running.
25. As a Person, I want the window to appear when the next limit reading arrives, with the spend since the reset counted, so that nothing is lost.
26. As a Person, I want an Agent group picker, a button showing the current choice ("All" or a group name) that opens a list of "All" and every group that spent in any shown window, with one entry per exact group name, so that I can look at one kind of work.
27. As a Person, I want the picked group to rescale all cards, change totals to that group and say the limit line still counts every group, so that I do not read the line as that group's share.
28. As a Person, I want a group with no spend in a window to show empty bars and "No <group> spend in this window", so that an empty card is explained.
29. As a Person, I want the selected group in the URL (`?group=Design`), so that I can share the link.
30. As a Person, I want the entry "Other" to cover Claude and Codex `Other` together, and the entry "Queue" to cover Codex Queue and Claude plain Queue together, so that one name answers one question. Claude's finer Queue groups are their own entries.
31. As a Person, I want a stretch with no spend data shown as a grey hatched "No spend data" band with no bars, so that a gap is not read as $0.
32. As a Person, I want a real $0 shown as an empty slot, so that quiet hours look quiet.
33. As a Person, I want a partial day to keep its bars, with a light hatched overlay and a note, so that I know the numbers may be low.
34. As a Person, I want the card total to read "at least $X" with a line naming the gap, so that an incomplete total is not trusted.
35. As a Person, I want a window with no spend data at all to say "No spend data for this window", so that an empty chart is explained.
36. As a Person, I want the gap marks to stay when a group filter is set, so that coverage is not hidden by the filter.
37. As a Person on a phone, I want the cards in one column, the group picker on one line and shorter labels, so that the page reads at 390 px.
38. As a Person, I want past days filled from every Claude transcript and Codex rollout on my machine, so that older windows are not empty.
39. As a Person, I want each machine to fill its own database at startup, once, so that a second machine needs no manual step.
40. As a Person, I want Codex sessions I start with plain `codex` outside gx counted live, so that the bars match the account-wide limit line.
41. As a Person, I want Codex spend counted once per request, including compressed and archived rollouts, subagents and forks, so that totals are not low or doubled.
42. As a Person, I want Claude limits read every 15 minutes while Claude spend is recent, so that the 5-hour line follows the 15-minute bars.
43. As a Person, I want the 30-second poll to stay fast as history grows, so that a year of spend does not slow gx.
44. As a Person, I want the Stats page to stay fast, so that the new store costs nothing on the old page.
45. As a Person, I want the old Tokens and Spend cards to say that their Codex totals undercount and that the Spend page has the full figure, so that I do not trust the lower number.
46. As a Person, I want stored responses to survive transcript pruning, so that old windows stay readable.

## Implementation Decisions

### Store

- One SQLite database in the state dir (`modernc.org/sqlite`, pure Go, BSD-3-Clause) keeps one record per Claude response and one per Codex request, each with its time (`at`), project, Agent group, the four token types, prompt size, model for Codex and estimated dollars. It is gx's first database dependency. The implementer picks the file name, table and column names and the exact schema.
- Bars are a read-time sum over `at`. There is no stored 15-minute or hourly aggregate. Measured on the Person's data after a year at today's rate: poll update 0.1 ms, 5-hour query 0.3 ms, weekly query 36 ms, file 495 MB. A per-response JSON file fails the poll and page budgets within a year (7.0 s per update pass).
- Settings that were measured: WAL, normal synchronous mode, a busy timeout, a table keyed by the record id, and upsert by id. Several processes may open the file, and readers must not block the writer.
- A record id is stable, so a re-read replaces its record and never adds a second one. Claude: the pair of request id and message id, as usage-by-group defines it. Codex: `<thread id>#<cumulative total_tokens>`. On replace a Claude record keeps the earlier `at` and the copy with more output.
- Group and project are set at first sight of a session and persist with its records, so a restart keeps them. A stored group is rewritten only when better evidence for its root appears later: a session record or an agent dir that names the root thread id (Codex), or exact launch evidence for the root conversation (Claude). The rewrite covers every stored record of that root and is idempotent. A rollout seen by the generic live scan before gx's own record links it is stored as Other and moves to its real group once the record appears.
- The store also holds what usage-by-group keeps beside its responses: the per-file progress map and the day coverage (observed, partial, unavailable). The Stats Agent group section reads the Claude data from this store after the move.
- Per-file progress: the collector keeps a checkpoint per transcript or rollout (size and mtime, or byte offset) and reads only changed files. A full recovery scan runs at start. This replaces the usage-by-group collector's full rescan, which re-reads about 9.35 GB (about 22 s) whenever any transcript changed. Reading only the files changed in the last 10 minutes took 54 ms.
- An ADR records the store choice, with the numbers above and the licenses of the added modules. It notes that the token ledger of ADR 0046 stays for the old Stats cards. The implementer picks its number and title.

### Startup migration

- The build starts after the usage-by-group epic (`usage-cost-watch-usage-by-group-impl`) merges with `claude-usage.json`. A startup migration, run by the server like the other migration steps (ADR 0045) and once per machine, does four things in order: it creates the database, imports `claude-usage.json` and removes that file, renames the Agent group Interactive to Chat in the imported records, and fills the database from transcripts and rollouts.
- The import adds each response's time by re-reading its transcript (the earlier `at` on replace). A record whose transcript is gone stays without a time and is left out of bars but kept in day totals. Every local day that holds such a record is partial on the Spend page, so the bars are never silently low and the card total reads "at least $X".
- The fill reads everything on the machine: every Claude transcript, and every Codex rollout including `.jsonl.zst` files and `archived_sessions/`, with no fixed start date and no day limit. A machine with no `claude-usage.json` still gets the fill. On the Person's machine this is about 22 s for Claude (back to 2026-10-22) and about 6 s for Codex (back to 2026-03-06), once. Later starts and the 30-second poll read only new or changed files. A manual refill command is not part of this Milestone.
- The fill stays a startup migration, so the server waits for it once: about 28 s on the Person's machine (about 22 s Claude and 6 s Codex, from the Claude store and Codex collection research), and longer on a machine with more history. The step is idempotent. It resumes from the per-file progress after a crash or a stop halfway, adds no duplicate, and is marked done only after the fill ends. A failed fill is not marked, so the next start continues.
- Polling starts after migrations end, as the token poll does today.
- The Interactive-to-Chat rename also applies to the Stats Agent group section and the glossary.

### Claude collection

- The usage-by-group reader already sees each response's time (the earliest copy). The store keeps it and no extra parsing is needed.
- Claude bars use the Agent groups the usage-by-group branch writes: Queue implement, Queue verify, Queue CI fix, Queue PR text, Design, Judge, One-off, Chat (Interactive until the rename), Triage, Code review, Evolve, Initiative, Investigate, Merge, Scheduled skill and Other, and also plain Queue. The branch's attribution still starts a Queue launch as plain Queue and moves only an implement ticket to Queue implement, so plain Queue cannot be ruled out in Claude records. It is shown as its own entry named "Queue". A group shows only when it has spend in the window. The five groups that already have colors in Stats keep them. The implementer picks colors for the others and the stacking order.

### Codex collection

- A request is the difference of the cumulative token totals between consecutive token count lines of one rollout, clipped at zero, skipped when nothing grew. Its model is the model of the last turn-context line before it. Dollars come from the existing Codex request pricing, including its fallback row for models with no price (`codex-auto-review` is priced as the newest `sol` model, with no page note). This one method serves every Codex version, including those without per-response usage lines.
- Replay rule for forked and subagent rollouts: a child row that equals a parent row (same totals and same last usage) and is stamped under 1 second after the child's first line is a replay. It is kept as the baseline and not counted. The ordinal gate used by the Design stats is not used, because it drops real rows of two Codex versions.
- Subagent and guardian-review rollouts count in this Milestone. A child is a rollout whose session meta names a parent thread id (the `parent_thread_id` field, or the same id under the subagent spawn source); its root is found by following parent ids until a rollout has none. A child takes its root's stored group at first sight, live and in the fill: a subagent of a gx Queue session is Queue in the poll that first reads it, not Other. The replay test applies to every child, whatever its kind.
- Agent group: live, the group is decided as the poll does today (Queue, Judge and One-off from the ticket, Design when the Session ticket is on a map, Triage for the triage flow) and stored at first sight. The poll's interactive branch returns Other today for an interactive session with no Session ticket, for both harnesses; the build changes it to return Chat for both, as part of the Interactive-to-Chat rename, so a gx-started plain Codex chat is Chat live as it is in the past. A stored group moves later only by the rewrite rule in Store. For the past, a rollout whose root thread id is in an interactive session record or in an agent dir with a recorded session id takes that record's group. Everything else is Other. The group is never guessed from the working directory. On the Person's machine 91.4% of Codex dollars ($936.37 of $1,024.77) are Other.
- Codex keeps its coarse groups: Queue, Design, Judge, One-off, Chat, Triage and Other.
- Live collection extends the 30-second poll so it also reads rollouts modified since the last poll, not only sessions gx launched, from a stored offset per rollout. A root rollout gx did not start gets group Other (a child follows its root, see above). A rollout that moves from `.jsonl` to `.jsonl.zst` keeps its ids and adds nothing. A thread id that exists in both `sessions/` and `archived_sessions/` counts once.
- The old rebuild reader skips compressed rollouts and archived sessions. The new collection reads both and does not reuse that reader's file listing.

### Day coverage

- Coverage is per local day. A band covers every bucket of the affected day, in the 15-minute and the hourly chart.
- Claude: the three states and their rules come from usage-by-group unchanged, with one addition: a day that holds any record with no time (see Startup migration) is partial on the Spend page. Days before about 2026-11-12 on the Person's machine are sparse and show as partial.
- Codex: a day before the first rollout on the machine is unavailable. A day is partial only when a rollout touching it could not be read (the error is logged). Every other day from the first rollout is observed, so a day with rollouts and no spend is a real $0. A stopped server causes no gap, because the poll catches up from its offsets.

### Limit reading rate

- Claude limits are read every 15 minutes while Claude spend was recorded in the last 15 minutes. Idle hours keep the 30-minute rate and the near-limit and spend-hold rates stay. The rule is added where the reading timer picks its next time. A reading costs about 4.5 s and 344 MB with no tokens and no session.
- Why: since 2026-12-05 gx reads Claude about every 30 minutes, and the 15-minute match with spend falls to about 0.5 (0.9 per hour). Before 2026-12-02 statusline reports gave readings every 2 minutes; they are no-ops now because a stale report could lock the shown number. Whether 15-minute reading lifts the match is measured after the build and changes no requirement here.

### Spend read

- A new read route returns the page's data: for each shown window its bounds, bars, coverage per day and limit samples. It has the CLI verb `gx server stats spend --json`, as ADR 0028 requires. The route and verb take an optional group. The wire shape is the implementer's.
- The page route is `/stats/spend`. "Hour" means the local clock hour, and all times are on the local clock.
- Which cards exist: a provider window (limit ids claude-5h, claude-weekly, codex-5h, codex-weekly) has a card only when the provider's latest limits response included that limit, which is the limit history's latest reading for the id (a reading round that lacks a window drops its latest reading and keeps its samples). A harness whose latest response holds none of its limits shows no cards and the line "No limit readings yet for <harness>." (a fresh machine shows this for both). A limit the account lost (a plan change) loses its card the same way. A harness that has some limits but not its 5-hour one shows the line "<harness> has no 5-hour limit on this account, so only the weekly window shows." (on the Person's account: Codex).
- Window bounds: the window is the provider's real window from the latest reading: its reset time minus 5 hours or 7 days, up to the reset time. Merge reset times within 5 minutes (they jitter by up to 85 s). When the reset time moves by more than 5 minutes while the old one was still ahead (an early reset), a new window opens: the card shows the new window and the old window is no longer shown. When the latest reset time has passed, or Codex is unstarted (0% with a reset time equal to the reading time plus 7 days, which is ignored as a window), the window is not open and its card shows "No open window yet" (see Spend page). A window shown always has bounds from a reading.
- Bars are clock-aligned. A window's dollar total and bars count only spend with a time inside the window, so the first bar may be partial.
- Dollars per limit point is every group's spend since the start of the current line segment (the latest "Reset early" marker, a percent drop with the reset time unchanged, or the window start when there has been none) divided by the latest percent. A group filter does not change it. It is hidden when the latest percent is 0% or the window has no current reading.

### Spend page

- Header "Spend" with the Stats bar-chart icon, a "← Stats" link and the subtitle "Estimated dollars · all projects · times on your local clock". No project filter: it is deferred to Milestone stats-sections, and records keep their project field. A link to the page sits at the top of the Stats page.
- Layout A, approved, with the group picker in place of the mock's button row: the picker, a Claude section with its cards (5-hour, weekly) and a Codex section with its cards. Which cards exist, and the line that explains a missing 5-hour card, follow "Which cards exist" in Spend read. On the Person's account the Codex section has the weekly card and the line "Codex has no 5-hour limit on this account, so only the weekly window shows."
- Each card: title, window start and end, bar size, the dollar total ("estimated spend in this window"), "Limit at N% · resets in … · $X per limit point", the chart, a legend with dollars per group, and notes.
- Chart: stacked bars by group, left axis in dollars, right axis in limit percent, a "Now" marker with the rest of the window shaded, and a hover tooltip.
- Limit line, from the limit-line research: a white step line that rises at each reading's receive time and extends to now with the latest reading. Nothing is drawn before a window's first reading. A first reading above 5% starts the line there with a gap mark and the bars before it still show; a first reading of 5% or less starts the line without a gap mark. A reading outage of more than 2 hours breaks the line and shows a hatched "No limit reading" band. An early reset that moves the reset time opens a new window (see Spend read), so it needs no marker. A reset found by a percent drop inside one reset time (the Claude weekly reset of 2026-12-01 went 100 to 1 with the reset time unchanged) breaks the line, starts a new one at the first reading after it and shows a dashed "Reset early · <day, time>" marker inside the window; bars before the marker still count in the total. A limit pinned at 100% shows a flat line and empty bars. Known bad Claude weekly readings (2026-12-01) are not filtered.
- Window not open (no mock exists for this state; the implementer builds it from this text, and the stored mock's `fresh-window` state, "No limit reading yet", is superseded): when the provider's window is not open (see Spend read) the card keeps its title and shows "No open window yet" with one line of text. The line is, per limit: Claude 5-hour "The next 5-hour window starts with your next message"; Claude weekly "The next weekly window starts with your next message"; Codex 5-hour "The next 5-hour window starts with your next Codex message"; Codex weekly "The next weekly window starts with your next Codex message". There are no bars, no total, no limit line and never a per-point figure. The window appears when the next limit reading arrives, and spend between the reset and that reading shows once it does.
- Agent group picker, replacing the mock's button row (the mock is superseded for this part): a button showing the current choice, "All" or a group name, that opens a list of "All" and every group that spent in any shown window, with one entry per exact group name, plus the group named in the URL. One group at a time, kept in the URL as `?group=<name>`. It filters all cards. Bars rescale, the total becomes that group's total, and each card says the limit line still counts every group. The entry "Other" covers Claude and Codex `Other` together and "Queue" covers Codex Queue and Claude plain Queue together. Claude's finer Queue groups (Queue implement, Queue verify, Queue CI fix, Queue PR text) are their own entries, and a Codex card shows empty bars and "No Queue implement spend in this window" for them. A group with no spend in a window shows empty bars and "No <group> spend in this window".
- Labels: the Codex legend and notes call `Other` "Outside gx" and the stored group stays `Other`. Claude keeps `Other`. The glossary gains "Outside gx" as the display label for Codex `Other`, next to Agent group, and its Agent group entry names Chat in place of Interactive.
- Coverage display: an unavailable stretch is a grey hatched band labelled "No spend data" with no bars, in a pattern different from the "No limit reading" band. A real $0 is an empty slot. A partial day keeps its bars with a light hatched overlay and a note under the card ("Spend may be incomplete on Tue 8 Dec."). When a window holds an unavailable or partial stretch, the total reads "at least $X" with a line naming the gap ("Includes 1 partial day and 6 hours with no data"), and the dollars per limit point follows the same rule. A window with no spend data at all shows the band across the chart and "No spend data for this window". There is no page-level banner. Both windows and every group filter use the same bands.
- Phone (390 px): cards in one column, the group picker on one line, thinned axis labels, "Reset early" and "No reading" as short labels. The subtitle is the same on every width.
- The page loads when opened and follows the refresh behaviour of the Stats page.

### Where the stored mock differs

The stored mock (`05-spend-page-mock.html`) is older than some decisions. Where it differs, this spec's text wins: it shows Claude bars in coarse groups (a single Queue) where the spec uses the finer groups; it labels Codex Other "Other (outside gx)" where the spec says "Outside gx"; it has a button row where the spec has a picker; its `fresh-window` state is superseded by "No open window yet"; its phone subtitle lacks "· times on your local clock"; and it has no "No spend data", partial-day or "No open window yet" marks. The Mock states lines in Verification compare only the parts the spec does not override (layout, cards, chart look, limit line, bands, the "Now" marker).

### Old Stats cards

- The old Tokens and Spend cards and the old token ledger writes stay as they are. The cards get a note saying their Codex totals undercount (the old ledger meters only sessions gx launched and misses compressed rollouts) and that the Spend page has the full figure. The wording is the implementer's.

## Testing Decisions

- A good test drives the server through its real surfaces with fixture transcripts and rollouts and asserts what the Person sees: bars, totals, coverage and the limit line. It does not assert the schema, column names or query text.
- Seam 1, the Spend read (`gx server stats spend --json` and the page): fixture Claude transcripts, Codex rollouts, a seeded limit history and a controlled clock go through the real migration, the real poll and the real read. Reason: it is the highest seam. The one route serves the CLI, the page and the checks on fill, collection, coverage and limit-line data, so a single seam covers most of the Milestone.
- Seam 2, the Spend page in the browser: chart marks, bands, the filter, the URL, the empty and window-not-open states and the phone layout, driven through a new fixture scenario and flow. Reason: the drawing rules (step line, breaks, hatching) live only in the web code.
- Seam 3, the limit reading timer: a unit test with a fake clock for the 15-minute rule beside the existing rates. Reason: it is a rule on a clock, and the highest seam to reach it (a timed fixture) is too slow for it.
- Fixtures needed: replayed rows in a forked rollout, a `.jsonl.zst` rollout, a rollout in both `sessions/` and `archived_sessions/`, responses in several files, an early reset that moves the reset time, an early reset that drops the percent with the reset time unchanged, an outage, an unstarted Codex reading, an expired window for each of the four limits, a lost limit (`codex-5h` readings stop and the latest Codex response holds only `codex-weekly`), Claude plain Queue and Codex Queue records, a subagent of a gx Queue session, a partial day and an unavailable day, an imported record whose transcript is gone, a rollout seen by the live scan before its gx session record exists, limit history with `codex-5h` readings, an empty limit history, a first reading of 12%, and a window at 0%.
- Prior art: the Stats fixture and live-ledger flow (catalog flows 184 and 182), the `stats-page`, `limit-burn` and `limits-timed` scenarios, the Token ledger rebuild, poll and restart tests, and the usage-by-group fixture tests. Follow the repo's Go and Playwright test rules for waits and state files.
- The store's speed is a requirement with measured numbers (see Verification), checked once on a scaled database.

## Verification

Fill and store (stories 38, 39, 41, 43, 44, 46)

- Surface: `gx server stats spend --json` on a temporary server, `gx server stats --json --range 30` and the startup log.
- Flow-catalog flows: none exist for the Spend read. Flow 184 (Live token ledger) must still pass.
- Checks: start a server on a state dir with fixture transcripts, rollouts (plain, `.jsonl.zst`, archived, forked with replayed rows) and a `claude-usage.json`. Expect exit 0 and bars whose totals equal the fixture's unique responses and requests priced at the fixture's model rates. Expect `claude-usage.json` removed and Interactive records renamed Chat. Restart: totals are equal, no record is added twice. Delete a source transcript and restart: its records stay. Touch one transcript: the next poll reads only that file (assert through a read counter in the fake, not through time). Import a record whose transcript is gone: it has no time, its local day is partial in `gx server stats spend --json`, the card total reads "at least $X" and that record is in no bar. Stop the fill halfway (kill the server) and start again: the fill resumes from per-file progress, adds no duplicate, and the step is recorded as done only after it ends (a second restart runs no fill). The first start after the upgrade waits for the fill once.
- Speed: build the database with a seeded generator at about 2.4 million records (Claude and Codex, one year at today's rate) and a matching file tree of about 9,700 transcripts and 960 rollouts, so the check needs no real transcripts. Time `gx server stats spend --json`, `gx server stats --json --range 90` (it reads the Agent group section from the store) and one full poll pass (stat of every file, then reading the changed ones), 5 runs each, and expect each median under 250 ms for the two reads and under 500 ms for the poll pass. Durations known from research: the weekly query 36 ms, the file signature walk of 9,741 files 236 ms, reading the changed files 54 ms and one upsert pass 0.1 ms; the duration of each whole command is first measured by this check. One run of any of the three is bounded by its budget, so the 15 runs take under 8 s, plus about 8 s to bulk-insert 2.4 million records. The check does not run inside a test phase or a full check window.
- New flows or scenarios to write: scenario `spend-page` (shape `fill`) with the fixtures above, a seeded generator for the scaled database, and a Go test of the migration over it.

Codex collection (stories 40, 41, 15)

- Surface: `gx server stats spend --json` and the rollout fixtures.
- Checks: a rollout started outside gx (no gx record) appears in the next poll with group Other and the bars match the rollouts. A rollout with a forked child has the child's replayed rows uncounted and its own rows counted once. A subagent and a guardian-review rollout count and take their root's group at first sight: a subagent of a gx Queue session appears under Queue in the next poll, not Other. A rollout moved to `.jsonl.zst` adds nothing. The JSON names the Codex Other group `Other` (the label "Outside gx" is a web label). A gx-started plain Codex chat (an interactive session with no Session ticket) appears under Chat live, not Other. A rollout seen by the live scan before its gx session record exists is stored as Other, and after the record appears all its records read as the record's group (a second pass changes nothing).
- New flows or scenarios to write: Codex rollouts in scenario `spend-page`, including a gx-started chat and a rollout that precedes its record.

Limit rate (story 42)

- Surface: the reading timer.
- Checks: unit test with a fake clock. With Claude spend recorded 5 minutes ago and no near-limit state the next reading is due in 15 minutes. With no spend for 20 minutes it is due in 30. The near-limit and spend-hold rates are unchanged.
- New tests to write: the timer test above.

Spend page read (stories 1 to 3, 8, 9, 23, 38)

- Flows: new flow `spend.e2e.ts` on scenario `spend-page` (shape `desktop`).
- Checks: `gx server stats spend --json` exits 0 and returns the Claude 5-hour, Claude weekly and Codex weekly windows with start and end equal to reset time minus 5 hours or 7 days, and no Codex 5-hour window. The page at `/stats/spend` has heading "Spend", the "← Stats" link and the subtitle. The Stats page has a link to it. Each card's line reads "Limit at N% · resets in … · $X per limit point" with N the latest percent, the countdown equal to the reset time minus the controlled clock, and X equal to every group's spend since the current line segment began divided by N. After a percent-drop reset (reset time unchanged) X counts only spend since the "Reset early" marker. Under `?group=Design` X is unchanged. A window at 0% shows "Limit at 0%" and no per-point figure.
- Mock states: `desktop`.

Cards, bars and groups (stories 4 to 7, 10 to 14, 16 to 18)

- Flows: `spend.e2e.ts`, scenario `spend-page`, shapes `desktop`, `codex-5h` and `fresh-machine`; flow 184 for the Stats page.
- Checks: three cards titled "Claude · 5-hour window", "Claude · weekly window" and "Codex · weekly window"; the bar size text "15-minute bars" or "Hourly bars"; the card total equals the sum of the fixture's spend in the window; the legend lists only groups with spend; Triage is absent when no triage session spent; Claude shows finer groups; the Chat group is named "Chat" and nowhere "Interactive"; the Codex legend shows "Outside gx". The Codex section shows the exact line "Codex has no 5-hour limit on this account, so only the weekly window shows." and no Codex 5-hour card. With shape `codex-5h` (the latest Codex response holds `codex-5h`) a "Codex · 5-hour window" card with 15-minute bars shows and that line does not. With shape `lost-limit` (older `codex-5h` readings exist, but the latest Codex response holds only `codex-weekly`) there is no Codex 5-hour card and the line shows. With shape `fresh-machine` (empty limit history) each harness shows "No limit readings yet for Claude" or "... for Codex" and no card. In shape `desktop` the picker holds the entry "Queue" once, covering a Codex Queue record and a Claude plain Queue record. In flow 184 the Stats Agent group section shows the group "Chat" and the text "Interactive" appears nowhere on the Stats page. Hover a bar: the tooltip shows the time range, dollars per group, the total and the limit reading.
- Mock states: `desktop`.

Limit line (stories 19 to 22, 24, 25)

- Flows: `spend.e2e.ts`, scenario `spend-page`, shapes `desktop` and `not-open`.
- Checks: the line starts at the first reading; a first reading of 12% starts the line there with a gap mark and the bars before it show, while a first reading of 5% or less has no gap mark; an outage over 2 hours shows "No limit reading" and breaks the line; a percent drop with the reset time unchanged shows "Reset early" with its time inside the window and the total still holds the spend before it; a reset that moves the reset time shows the new window, with no old window and no marker. In shape `not-open` each of the four windows (Claude 5-hour, Claude weekly, Codex 5-hour, Codex weekly), expired, shows "No open window yet" and its own line from the Spend page section, with no bars, no total, no limit line and no per-point figure; an unstarted Codex weekly reading shows the same for Codex weekly; after a new reading the window appears with the spend since the reset. Unit tests cover the reset rules: a reset time moving by more than 5 minutes, a drop inside one reset time, a 1 to 85 second jitter that is not a reset, and an unstarted Codex reading.
- New flows or scenarios to write: shape `not-open` of `spend-page`. No mock exists for the not-open state; the check reads the texts above.
- Mock states: `desktop`.

Agent group picker (stories 26 to 30)

- Flows: `spend.e2e.ts`, scenario `spend-page`, shape `desktop`.
- Checks: the picker button shows "All"; opening it lists "All" and one entry per exact group name that spent in any shown window (a Claude finer Queue group and the Codex "Queue" are separate entries; Codex Queue and Claude plain Queue share the entry "Queue"). Open `/stats/spend?group=Merge` where Merge spent nothing in any window: the button reads "Merge", the list holds "Merge", and every card shows "No Merge spend in this window". Pick "Design": the button shows "Design", the URL has `?group=Design`, bars rescale, totals become Design's, each card says the limit line counts every group, Codex shows "No Design spend in this window". Pick "Queue implement": Codex shows "No Queue implement spend in this window". Reload on the URL: the choice holds. "Other" filters Claude and Codex Other together. "All" clears the group.
- Mock states: `filtered-design`.

Coverage (stories 31 to 36)

- Flows: `spend.e2e.ts`, scenario `spend-page`, shape `gaps`.
- Checks: an unavailable day shows a grey hatched "No spend data" band and no bars in both bar sizes; a real $0 slot is empty; a partial day keeps its bars with a hatched overlay and the note "Spend may be incomplete on <day>"; a total with a gap reads "at least $X" with the gap line; a window with no data shows "No spend data for this window"; the marks stay under a group filter; a day that holds an imported record with no time is shown as a partial day and makes the total read "at least $X". `gx server stats spend --json` reports the per-day state for Claude and Codex, and a Codex day with an unreadable rollout is partial.
- New flows or scenarios to write: shape `gaps` of `spend-page`.

Phone layout (story 37)

- Flows: `spend.e2e.ts`, scenario `spend-page`, shape `desktop`, viewport 390 px.
- Checks: cards stack in one column, the group picker is one line, no sideways scrolling, the subtitle reads "Estimated dollars · all projects · times on your local clock", the early-reset label reads "Reset early" and the outage label "No reading".
- Mock states: `phone`.

Old cards note (story 45)

- Flows: flow 184 (Live token ledger) and flow 182 (phone).
- Checks: the old Tokens and Spend cards show the note about Codex totals and point to the Spend page; their numbers are unchanged.
- New flows or scenarios to write: a step in the existing flow 184 for the note.

**Mock states**

- `$(gx tickets root)/spend-stats-hourly-spend/mocks/05-spend-page-mock.html` · `desktop` · 1100px · scenario `spend-page` shape `desktop` · parts: header, group-filter, heading-claude, claude-5h-card, claude-weekly-card, heading-codex, codex-weekly-card.
- `$(gx tickets root)/spend-stats-hourly-spend/mocks/05-spend-page-mock.html` · `filtered-design` · 1100px · scenario `spend-page` shape `desktop` with `?group=Design` · parts: header, group-filter, heading-claude, claude-5h-card, claude-weekly-card, heading-codex, codex-weekly-card.
- `$(gx tickets root)/spend-stats-hourly-spend/mocks/05-spend-page-mock.html` · `phone` · 390px · scenario `spend-page` shape `desktop` · parts: header, group-filter, heading-claude, claude-5h-card, claude-weekly-card, heading-codex, codex-weekly-card.
- The stored mock's `fresh-window` state is superseded and has no Mock states line. The group-filter part is compared only as "a control above the cards": the picker's form comes from the spec text (see "Where the stored mock differs").
- The scenario `spend-page` and its shapes `desktop`, `not-open`, `codex-5h`, `lost-limit`, `fresh-machine`, `fill` and `gaps` do not exist yet; they are new scenarios to write.

## Slices

For reading only. gx's `slices:` list is the source.

- `spend-stats-hourly-spend-impl-1`: Spend data and read. Stories 12, 38, 39, 40, 41, 42, 43, 44, 46. The store, the fills, the live Codex poll, the 15-minute limit reads and `gx server stats spend --json`.
- `spend-stats-hourly-spend-impl-2`: Spend page (needs impl-1). Stories 1 to 11, 13 to 37 and 45. The page, its chart, limit line, bands, group picker, phone layout and the old cards note.

## Out of Scope

- A project filter on the Spend page: deferred to Milestone stats-sections. Records keep the project field.
- Previous windows (stepping back to an earlier 5-hour or weekly window): deferred to stats-sections.
- Splitting the current Stats page, a custom range and the monthly gateway period: Milestone stats-sections.
- Fixing the old Tokens and Spend cards and the old token ledger's Codex undercount. Only the note in story 45 is in scope.
- Codex subagent and guardian-review rollouts and sessions started outside gx are counted in this Milestone. No known gap is left for Milestone complete-coverage: the live collection reads every changed rollout and transcript from a stored offset, so a session that stops between polls is read in full on the next poll.
- A manual refill command.
- Filtering known bad limit readings (Claude weekly, 2026-12-01), and any guard that compares a rise with spend.
- Fixing the ordinal gate in the Design stats for Codex 0.145.0 and 0.146.0.
- A stored 15-minute or hourly aggregate or rollup table. Revisit if the weekly query slows past 250 ms.
- Splitting by Design or Slice step, and the spike drill-down: Milestones spend-by-step and spike-investigation.

## Further Notes

- Estimates use API list prices. They are not what a plan charges. On the Person's data one Claude 5-hour limit point is about $1.33 (a full window about $130), one Claude weekly point about $10 and one Codex weekly point about $0.50.
- The limit line follows spend: hourly correlation is 0.9 to 0.97. At 15-minute bars the match is lower because limits are whole percents and gx reads Claude only at set times (about 0.5 at the 30-minute rate). Deduplicated spend is required: summing every transcript line is 2.1 to 3.5 times too high.
- `codex-auto-review` (1.3% of Codex spend) has no price row and uses the `sol` fallback.
- Claude transcripts on the Person's machine start 2026-10-22 and are sparse before about 2026-11-12. Codex rollouts start 2026-03-06.
- Dependencies: this Milestone's build starts after `usage-cost-watch-usage-by-group-impl` merges. Its spec is `docs/specs/usage-cost-watch-usage-by-group.md` on that branch.
- Research: Claude store `research/claude-response-time-store`, Codex collection `research/codex-15-minute-collection`, limit line `research/spend-vs-limit-line`.
