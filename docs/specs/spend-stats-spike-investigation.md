# Spend stats: spike investigation

## Problem Statement

The Spend section shows when money was spent, but not on what. A Person who sees a tall bar cannot tell which sessions made it. They also have to spot tall bars by eye. Many old Claude records have no session id, and sessions with no ticket (Chat, Initiative and the like) have no durable name, so even a list of sessions could not name them.

## Solution

A click or tap on a bar of any Spend card (5-hour, weekly, gateway period, custom range) opens a dialog with the sessions behind that bar. Each row shows the session name, its Agent group and its dollars in the bar, and opens to a step breakdown. The list follows the Agent group and Step filters, so it adds up to the visible bar. Bars far above the usual bar of their window get a small triangle mark, and the tooltip and dialog say why. To make the names and ids available, gx fills in the missing session ids of old Claude records once, and writes a conversation record (with a name) for every new session.

## User Stories

1. As a Person reading the 5-hour card, I want to click or tap a bar and see the sessions behind it, so that I know what made the spend.
2. As a Person reading the weekly card, I want the same click on an hour bar, so that I can investigate a busy hour.
3. As a Person reading the gateway period card, I want the same click on a day bar, so that I can see what made a costly day.
4. As a Person reading a custom range card, I want the same click on any bar of the range (15-minute, hour or day bars), so that I can investigate any range I chose.
5. As a keyboard Person, I want every bar with spend to be a focusable button that opens the list with Enter or Space, so that I do not need a pointer.
6. As a screen reader Person, I want each bar button named by its time range and its dollars, so that I can pick the right bar.
7. As a Person, I want bars with no spend, and bars after now, to stay hover-only, so that no click opens an empty list.
8. As a Person, I want the dialog header to show the bar's time range, its dollars and its session count, so that I know what I am looking at.
9. As a Person, I want one row per session with its name, its Agent group (colour and label) and its dollars in the bar, so that I can find the costly session fast.
10. As a Person, I want to open a row's step breakdown with a ▸ toggle, so that I see in which steps the session spent, with the same step labels as the Spend step split.
11. As a Person, I want a stepless part of a session to show the existing "no step" labels, so that old and new spend read the same as in the step picker.
12. As a Person, I want the rows sorted by dollars by default, with Latest and Name sorts, so that I can choose my view.
13. As a Person, I want a search box that matches the session name, so that I can find one of 60 or more sessions.
14. As a Person, I want one scrolling list with no paging, so that a busy hour (61 sessions) is easy to scan.
15. As a Person, I want every row closed each time a bar opens, so that the dialog starts the same every time.
16. As a Person, I want the dialog to close with the close button, a click on the scrim or Esc, and focus to return to the bar, so that I keep my place.
17. As a phone Person, I want the dialog full screen at 390 px with no sideways scroll, so that the list is usable on a phone.
18. As a Person with an Agent group or Step filter on, I want the filter shown as a chip in the dialog header, and the list, dollars and count to follow it, so that the list always adds up to the bar I see.
19. As a Person, I want a Claude subagent's spend to count in its parent session's row, so that one session is one row.
20. As a Person, I want one "Unknown sessions" row (italic, no link) for records that still have no session id, so that the rows add up to the bar.
21. As a Person with old Claude records that have no session id, I want gx to fill the ids in once from the transcripts that still exist, so that old bars show real sessions.
22. As a Person, I want the fill to run once, be safe to repeat, and change nothing but the missing session id, so that old numbers stay the same.
23. As a Person, I want a row named by its gx name first (ticket title for ticket groups, the map address for a Design, the record name for Chat and Initiative), then the harness title, then a fallback label, so that every row has a name I can recognise.
24. As a Person, I want a fallback label with group, harness, the first 8 characters of the id and the day (for example "Claude Chat 10415ff8 (Dec 12)"), so that I can tell two unnamed rows apart.
25. As a Person, I want a ticket row to link to its ticket page, a Design row to its map page, and an Initiative row to its Initiative page, so that I can open the work behind the spend.
26. As a Person, I want Chat, Other, aged-out and unmatched rows to be plain text, so that no link goes nowhere.
27. As a Person, I want every new session, with or without a ticket, to get a conversation record with its name, flow, Initiative and Initiative step, so that its name survives removing the session.
28. As a Person, I want old sessions not to be rewritten, so that history stays as it was.
29. As a Person, I want the new ticketless conversation records to change no result of the pages and tools that already read conversation records, so that nothing else shifts.
30. As a Person, I want a bar far above the usual bar of its window to show a small triangle above it, so that I spot spikes without hunting.
31. As a Person, I want the rule to be the same on every card: above the mean plus 2 standard deviations of the window's non-empty, non-partial bars, so that marks mean the same everywhere.
32. As a Person, I want no marks in a window with fewer than 6 non-empty bars, so that thin windows do not show noise.
33. As a Person, I want the bar still filling and the cut edge bars of a range never marked and left out of the baseline, so that a half bar is never a spike.
34. As a Person, I want the open window judged by its bars so far, so that a live window can show a mark that later goes away.
35. As a Person with filters on, I want the rule to run on the filtered bars and the 6-bar minimum to count filtered bars, so that marks match what I see.
36. As a Person, I want the split by group or step to change no mark, so that recolouring never moves a spike.
37. As a Person, I want a spike bar's tooltip to add "Spike: $X, about N times the usual $Y bar in this window" (usual = median of the filtered, non-empty, non-partial bars), so that I know why it is marked.
38. As a Person, I want the dialog of a spike bar to show a chip "Spike · about N× the usual $X bar", so that the reason stays with the list.
39. As a CLI user, I want `gx server stats spend` to return the same spike marks as the web, and the same sessions-behind-a-bar read, so that both agree (ADR 0028).
40. As a Person, I want the dialog to be a snapshot read once when it opens, so that rows do not jump; I close it and click the bar again to see new spend.
41. As a Person, I want the dialog to be page state only (no address parameter, a reload or Back closes it), so that there is nothing to keep in the URL.
42. As a Person, I want names ready about 200 ms after the click on warm data, so that the click feels instant.
43. As a Person, I want the Codex card to open the same list for Codex sessions, so that both harnesses work.
44. As a Person, I want no page other than the Spend section to change, so that the rest of gx stays as it is.

## Implementation Decisions

### Open on click
- Every bar of every Spend card that has spend (after the Agent group and Step filters) is a focusable button named "time range, dollars" (no session count). Empty bars and bars after now stay hover-only, not focusable, and open nothing.
- A click, tap, Enter or Space opens the dialog. The dialog is page state only: no address parameter, no history entry. A reload or Back closes it. The ✕, the scrim and Esc close it, and focus returns to the bar. Another bar cannot be clicked while it is open.
- The list is read once when the dialog opens and never refreshes. Every open starts with all rows closed, sort Most $, and an empty search.
- The same bar component serves all four cards, so a card has no click code of its own. The custom range card and every previous window work the same.

### Dialog (from the stored mock)
- A dialog over the page; full screen on a phone (390 px). It has a header, a chip row, a search box with sort pills (Most $ default, Latest, Name) and one scrolling row list, no paging. The name search matches the session name only.
- Header: the bar's time range, its dollars and its session count, for example "12:15 PM – 12:30 PM · $25.40 · 61 sessions". The session count lives only here (not on the bar button): a per-bar count would add a distinct count to every chart read.
- A spike bar adds a chip "Spike · about N× the usual $X bar". An active Agent group or Step filter shows as a chip.
- Row: name (a link when one exists, else plain text), Agent group (colour swatch and label) and dollars in the bar, and a ▸ toggle. Closed, it shows no step summary. Open, it lists the session's steps (step label and dollars), using the entry labels and keys of the spend-by-step spec ("Queue, no step", "Design, no step", the group name for a none record, and so on).
- One row per session. A subagent's spend counts in its parent's row (its records carry the parent's session id). The Codex card lists Codex sessions the same way (Codex subagents already fold into their root).
- "Unknown sessions": one italic row, no link, for records that still have no session id, with their dollars and steps. Its group label is the harness name.
- Filters: the list uses the same Agent group and Step filters as the bar, so its dollars add up to the visible bar. For a day bar in a non-exact range, records are matched by the `day` column (records with no time included), as the bar sums them, or the list would not add up.

### Sessions read
- A new read returns the sessions behind one bar: for each session its id, resolved name, link target (if any), Agent group, dollars, latest record time (for the Latest sort), and its steps (key, label, dollars); plus the bar's range, total and count. The CLI `gx server stats spend` gets the same read (ADR 0028), through new parameters whose names the implementer picks (the web and the CLI use the same ones).
- Latest sort: sessions sort by their latest record time, newest first. A session whose records have no time (a day bar of a non-exact range includes records with no time) sorts after every session that has one, and sessions that tie sort by dollars, highest first.
- CLI plain output (without `--json`): the CLI prints spike marks and the sessions read as lines in the same shape as its other plain output (tab-separated fields, one line per item, as the existing window line does). A marked bar prints one line with its start, dollars and usual bar. A session prints one line with its name, Agent group, dollars and link target (empty when none), and its step lines follow. The `--json` output carries the same data.
- The group and step filters are applied in Go through the existing spend view filter, the way the bar filling does. The roll-up is a `GROUP BY` on the session id over the records. Measured on a copy of the live store: about 0.3 to 12 ms in SQL, so no new index and no cache.
- The wire types change with this read; names are the implementer's choice.

### Name resolution
- Name order for a row: the gx name (ticket title for ticket groups, the map address for a Design, the record name for Chat and Initiative), then the harness title (the Claude transcript title, or the Codex thread name), then the fallback label (group, harness, first 8 characters of the id, the day). The fallback never uses the record's project (it is empty for most Claude roots).
- Links: a ticket row opens its ticket page; a Design row opens the map page (the live or the archived map page, as it is today); an Initiative row opens its Initiative page when its record holds the slug. Chat and Other rows have no page once the session is removed. A live chat has a page at the agents address, which needs the live 6-hex session id, and a row holds only the conversation id. By decision (ticket 06) a Chat or Other row has no link, live or removed. A row whose epic is aged out has a name and no link.
- Lookup per click, no index and no persistent cache: a light ticket scan (frontmatter and first heading only), one transcript listing (only when some root has no conversation record and no ticket match) and the Codex index read, all at once; then each root is resolved in the order above, with a conversation record read by file name. The implementer never reuses the existing ticket attribution (about 750 ms) and never looks a transcript up with one search per root (63 ms each). An in-process memo keeps positive hits only. Measured warm on the busiest bar (343 roots): about 153 to 189 ms against a 200 ms target, a thin margin that shrinks as the ticket archive grows. The Person chose the per-click scan over storing the transcript path at collect time: nothing to keep in sync, and nothing to invalidate when a ticket is archived or a record is rewritten.

### Conversation record for every session
- The recorder writes a conversation record for every session, with or without a ticket: the early return on an empty ticket goes away. The record gains `name`, `flow`, `initiative` and `initiative_step`. Old sessions are not rewritten.
- Where it is stored: the recorder writes to the one machine-wide conversations directory (`conversations` under the gx data directory), the same one every ticketed record goes to, never a per-project directory. A record is one file named by the conversation id (the root id spend records carry), so the name lookup reads `<conversations directory>/<root id>.json` by file name, for a ticketless root exactly as for a ticketed one.
- Marker: a new ticketless record carries a marker field (for example `kind: session`; the implementer picks the exact name and value). Only a ticketless record written by the new recorder has it. Old records have no marker, so every old result stays as it is (including the project-own rule in the reprice reader, which treats an old empty-ticket record as the project's own). A record that later gets a ticket is written without the marker.
- Each existing reader of conversation records skips a record with the marker, and reads every other record as before. The readers: the Grilling migration (`migrations/grilling.go`) skips it when it counts Grilling rounds; the ticket attribution (`Attribute` in `migrations/ledgerattr.go`) skips it when it joins records to tickets; the Design discovery (`designstats/discover.go`) skips it when it finds Design conversations; the totals recompute (`tickets/ticketmigrate/recompute_totals.go`) and the totals reprice (`tickets/ticketmigrate/reprice_totals.go`) skip it, so no marked record is repriced or added to a total; the stats server read (`server/stats/stats.go`) skips it when it counts conversations; the Design count sweep (`SweepDesignCounts` in `server/sessions/convrecord/convrecord.go`) skips it; and the Evolve inputs (`cmd/evolve/evolve_inputs.go`) skip it. The name lookup and the sessions read are the only readers that use a marked record.
- One Go test per reader: it adds a marked record to the directory and checks that the reader's result equals the result without it, and (for the reprice reader) that an old unmarked empty-ticket record is still repriced as before.

### Fill of missing session ids
- A one-time step fills `root` on Claude records with an empty `root`: it reads every transcript, maps each stored record id to the session that wrote it first, and updates only `harness = claude` rows with an empty `root`. Group, project, step, time and dollars stay as stored; a filled old row stays "old" (no restep).
- When a record id is in two transcripts, the session that wrote it first gets it (earliest time, then lowest id). The collector leaves a conflicting id empty; the fill is looser, on purpose. The first-writer rule never decided a row on live data, so it is covered with a synthetic pair of transcripts.
- Shape: a named startup migration step, machine-wide, with a done marker written last (or it would scan the transcripts once per project), safe to re-run, chunked updates (about 10,000 rows) and no background run. It follows the Codex cwd fill. It returns early on a dry run or with no state directory. Records with no transcript stay empty and show in the Unknown sessions row.
- Measured on a copy of the live store: about 20 s warm (18.4 s transcript parse, about 2 s join and write); 155,576 of 194,299 records ($4,767 of $5,743) matched. The $876.88 older than 30 days cannot match (Claude keeps transcripts 30 days). The listener starts first; the step holds back the ticket index, claiming and the spend collector, and the web shows the "Migrating tickets" strip.
### Spike rule and marks
- A bar is a spike when its dollars are above the mean plus 2 standard deviations (population) of the window's non-empty, non-partial bars. No dollar floor. It never fires with fewer than 6 non-empty bars. The same rule runs on every card kind; each card judges its own harness's bars.
- The 5-hour and weekly bar filling gains the partial flag for the bar holding now (today only the range filling sets it, for a cut edge and the bar holding now; the gateway card goes through the range filling). The chart draws that bar with the existing partial look (`data-partial`); nothing else about it changes.
- Partial bars (the cut edge bars of a range and the bar holding now, on every card kind) are never marked and do not count in the baseline. The open window is judged by its bars so far, so a mark can appear and later go away.
- The rule runs on the filtered bars (after the Agent group and Step filters). The usual bar is the median of the filtered, non-empty, non-partial bars. The 6-bar minimum counts filtered bars. The split changes nothing.
- The server computes the marks, so the web and the CLI read agree. Each bar carries its spike flag and its usual bar; the field names are the implementer's choice.
- The mark is a small triangle above the bar; the stacked group or step colours stay. A spike bar's tooltip adds a line like "Spike: $37.36, about 4 times the usual $8.65 bar in this window".
- Live data: the rule marked 4.1 to 5.2% of non-empty bars on the card kinds with enough windows. A real gateway period was not available (calendar months stood in).

### Sample texts
The stored mock prints text another program or a Person's data would supply. Each line below is a sample, not final wording. No product code matches or parses a sample, and a fake or test may print it only as arbitrary text, never asserted as the program's real wording. The mock's bar button names carry a session count; the spec keeps the bar button name "time range, dollars" (ticket 10), so the count in these samples is not the product's name.

Mock: `/Users/david/.local/share/gx/tickets/gx/spend-stats-spike-investigation/mocks/04-session-list.html`. The states `desktop-dialog` and `phone-dialog` hold the same texts.

- `desktop-dialog` and `phone-dialog`, part `spend-card` (bar buttons, 20 of them): "9:00 AM – 9:15 AM, $0.86, 2 sessions", "9:15 AM – 9:30 AM, $5.74, 7 sessions", "9:30 AM – 9:45 AM, $2.45, 4 sessions", "9:45 AM – 10:00 AM, $3.80, 6 sessions", "10:00 AM – 10:15 AM, $4.32, 7 sessions", "10:15 AM – 10:30 AM, $4.90, 9 sessions", "10:30 AM – 10:45 AM, $4.69, 7 sessions", "10:45 AM – 11:00 AM, $4.17, 7 sessions", "11:00 AM – 11:15 AM, $5.28, 8 sessions", "11:15 AM – 11:30 AM, $2.45, 3 sessions", "11:30 AM – 11:45 AM, $3.69, 5 sessions", "11:45 AM – 12:00 PM, $1.25, 2 sessions", "12:00 PM – 12:15 PM, $1.07, 2 sessions", "12:15 PM – 12:30 PM, $25.40, 61 sessions", "12:30 PM – 12:45 PM, $4.70, 5 sessions", "12:45 PM – 1:00 PM, $3.49, 6 sessions", "1:00 PM – 1:15 PM, $5.47, 8 sessions", "1:15 PM – 1:30 PM, $5.40, 9 sessions", "1:30 PM – 1:45 PM, $2.15, 3 sessions", "1:45 PM – 2:00 PM, $0.97, 2 sessions".
- Same states, part `session-dialog` (header): "12:15 PM – 12:30 PM · $25.40 · 61 sessions", and the spike chip "Spike · about 6× the usual $4.17 bar" (the chip wording comes from ticket 03; the numbers are sample).
- Same states, part `session-rows` (session names, with sample dollars): "Claude Other 3fa9c21e (Dec 17)" ($1.13, also $0.50, $0.33, $0.31, $0.21), "conversation-timestamp" ($1.12), "One-off: rename helper" ($1.02, $0.62, $0.60, $0.41, $0.27), "Add hover tooltip to the Spend bar #37" ($0.99, and #34 $0.66, #47 $0.11), "Human review comment and copy #18" ($0.94, and #38 $0.53, #42 $0.34, #30 $0.19, #29 $0.06), "Claude Chat 10415ff8 (Dec 12)" ($0.91), "Why is the weekly bar flat?" ($0.85, $0.75, $0.64, $0.27, $0.24, $0.23), "Unknown sessions" ($0.83), "spend-stats-spike-investigation" ($0.82, $0.31, $0.21, $0.14, $0.13, $0.08), "Wrap page header inline content #40" ($0.79, and #46 $0.77, #13 $0.23, #27 $0.20), "gx:spend-stats" ($0.59, $0.10), "Triage: webui follow-ups" ($0.56, $0.55, $0.36, $0.28, $0.09), "Judge: ticket 03 scope check" ($0.52, $0.23, $0.16, $0.07), "Cut server CPU from follow-up reparsing #53" ($0.49, and #8 $0.30, #21 $0.23, #60 $0.16), "Fix flaky stats page test #7" ($0.44, and #31 $0.43, #59 $0.35, #56 $0.32, #20 $0.09, #17 $0.06, #15 $0.06).

## Testing Decisions

- A good test drives the product through a real surface and asserts what the Person sees: rows, names, links, dollars, marks, chips. It does not assert query text, wire field names or layout internals.
- Seam 1, the Spend read and the sessions read through `gx server stats spend --json` (Go tests over the server with seeded store, tickets, conversation records, transcripts and a controlled clock). Reason: the highest seam for the spike rule, the filters, the roll-up, the Unknown row, name order and the sum-to-bar check; the CLI is required by ADR 0028.
- Seam 2, the migration step on a seeded spend store and transcripts (Go). Reason: the fill, the first-writer rule, the done marker, repeat safety and "change only root" live there and the CLI cannot reach them.
- Seam 3, the recorder and the readers of conversation records (Go). Reason: ticketless records must change no reader result.
- Seam 4, the web: vitest for search, sorts, the ▸ breakdown, chips and the dialog on every card; one extended Playwright flow (flow 254) for the click, the dialog, Esc with focus returned, and the 390 px fit. Reason: focus, scrim and the phone layout need a real browser; everything else is cheap in vitest. The e2e budget is full (134 of 134), so no new flow.
- Prior art: Spend read tests in the stats server package, the root-fill precedent (Codex cwd fill), the spend-by-step tests, flows 254, 262 to 265.

## New e2e flows

New e2e flows: 0

Flow 254 is extended (not new): one step after the "limit line, marks and tooltip" step clicks a weekly bar slot, asserts the dialog (filter chip, spike chip, a row with dollars), presses Escape and checks it closes with focus returned; the 390 px step also checks the dialog fits with no sideways scroll. The catalog entry for flow 254 is updated. The `spend-page` scenario gets seeded sessions if it has none. A gateway-bar click step in flow 265 is added only if that click path differs from the shared bar component.

## Verification

Open the list (stories 1 to 7, 40, 41, 43)
- Surface: the Spend section at 1100 px, on the `spend-page` scenario.
- Flows: flow 254 (extended); flows 262 to 265 must still pass.
- Checks: a click on a bar with spend of the Claude 5-hour, Claude weekly, gateway period, custom range and Codex cards opens the dialog; each of those bars is a button named "time range, dollars" and Enter or Space opens it. Empty bars and bars after now are not focusable and open nothing. The address does not change on open; a reload closes the dialog. After spend is added, a reopened dialog shows it and the open one does not change.
- New flows or scenarios to write: seeded sessions in `spend-page`; vitest for each card kind; the click step in flow 254.

Dialog look (stories 8 to 18, 20, 38)
- Surface: the Spend section at 1100 px and 390 px.
- Flows: flow 254 (extended).
- Checks: Mock states `desktop-dialog` and `phone-dialog`. The header shows range, dollars and count; rows show name, Agent group and dollars; ▸ opens the steps with the spend-by-step labels; sorts Most $ (default), Latest (newest first; a session whose records have no time sorts last, then by dollars), Name; the search matches names only; ✕, scrim and Esc close it with focus back on the bar; every open starts closed; a filter chip shows and the dollars and count follow it; the rows add up to the bar (also for a day bar of a non-exact range); the "Unknown sessions" row is italic with no link. At 390 px the dialog is full screen with no sideways scroll.
- New flows or scenarios to write: the dialog steps in flow 254; vitest for search, sorts, breakdown and chips.

Roll-up and sum (stories 19, 39, 43)
- Surface: the command `gx server stats spend`, with and without `--json`, with the new sessions-behind-a-bar parameters (the implementer picks their names; `gx server stats spend --help` shows them).
- Flows: none.
- Checks: a subagent's records appear in its parent's row; a Codex subagent in its root's row; with an Agent group or Step filter the rows add up to the filtered bar; exit code 0 and the same rows as the web; an unknown filter key gives an empty list, not an error. Without `--json` each session is one tab-separated line (name, Agent group, dollars, link target) followed by its step lines.- New flows or scenarios to write: Go tests over the read for roll-up, both filters and the day-bar `day` match.

Names and links (stories 23 to 26, 42)
- Surface: the sessions read through `gx server stats spend --json` and the dialog.
- Flows: flow 254 (extended).
- Checks: a ticket-group row is named by its ticket title and links to the ticket; a Design row shows its map address and links to the map page; an Initiative row links to its Initiative page when the record holds the slug; Chat, Other, aged-out and unmatched rows have a name and no link; a row with no gx name shows the harness title; one with none shows the fallback label with group, harness, 8 characters and day. Name lookup on the busiest bar returns in about 200 ms warm (measured 153 to 189 ms in research; a Go test with seeded data checks the order and shape, not the time).
- New flows or scenarios to write: Go tests over the name order, the links and the memo (positive hits only).

Conversation records for every session (stories 27 to 29)
- Surface: the recorder in `server/sessions/convrecord` (Go) and these eight readers: the Grilling migration, the ticket attribution (`Attribute`), the Design discovery in `designstats`, the totals recompute, the totals reprice, the stats server read, the Design count sweep and the Evolve inputs.
- Flows: the Design page flows in `design.e2e.ts` and `design-page.e2e.ts` (the catalog's Epics and design section), and the Stats flows 260 and 184 in `stats.e2e.ts`, must still pass. Epic costs has no browser flow; its Go tests (`designstats` and the stats server tests) must pass unchanged.
- Checks: a session with no ticket gets a record with the marker, name, flow, Initiative and Initiative step, in the machine-wide conversations directory as `<conversation id>.json`; a session with a ticket still gets its record; an old session's record is not rewritten; each of the eight readers returns the same result with and without a marked record in its directory; the reprice reader still reprices an old unmarked empty-ticket record as the project's own.
- New flows or scenarios to write: one Go test per reader that adds a marked record and compares results (the reprice test also keeps an old unmarked empty-ticket record).

Fill of session ids (stories 21, 22)
- Surface: the startup migration step (Go), and the Unknown sessions row in the sessions read.
- Flows: none.
- Checks: on a seeded store, empty-root Claude records matching a transcript get its session id; group, project, step, time and dollars do not change, and old rows stay "old"; records with no transcript stay empty and show in Unknown sessions; a second run changes nothing; a dry run changes nothing; a synthetic pair of transcripts with one record id gives the id to the session that wrote it first; it runs once per machine, not once per project (the done marker).
- New flows or scenarios to write: Go tests for each check above. The step stays a startup migration step with a done marker.

Spike marks (stories 30 to 39)
- Surface: the command `gx server stats spend` (with and without `--json`) and the Spend section at 1100 px and 390 px.
- Flows: flow 254 (extended: the dialog's spike chip); flows 262 to 265 must still pass.
- Checks: on the 5-hour and weekly cards the bar holding now is partial and drawn with the existing partial look; a bar above mean plus 2 SD of the non-empty, non-partial bars gets a triangle; a window with fewer than 6 non-empty bars has no marks; the bar holding now and the cut edge bars of a range are never marked and not in the baseline; with an Agent group or Step filter the marks and the usual bar come from the filtered bars and the 6-bar minimum counts filtered bars; switching the split changes no mark; the tooltip adds "Spike: $X, about N times the usual $Y bar in this window"; the dialog shows the chip; the CLI returns the same marks and usual bar as the web and exits 0, and without `--json` it prints one tab-separated line per marked bar (start, dollars, usual bar).
- New flows or scenarios to write: a `spend-page` shape with a spike bar in a window of at least 6 non-empty bars; Go tests for the rule, the thin window, partial bars, the filtered case; vitest for the triangle and the tooltip line.

Nothing else changes (story 44)
- Surface: the Cost and effort cards, the tray, the other Stats sections, Epic costs and the Design page.
- Flows: the Stats flows 260 and 184 in `stats.e2e.ts` and flow 57 (Stats, Grilling and Design sections) must still pass.
- Checks: these pages show the same numbers as before.
- New flows or scenarios to write: none.

**Mock states**
- `desktop-dialog`, mock `/Users/david/.local/share/gx/tickets/gx/spend-stats-spike-investigation/mocks/04-session-list.html`, width 1100, fixture scenario `spend-page` (with seeded sessions and a spike bar), parts `spend-card`, `session-dialog`, `session-tools`, `session-rows`.
- `phone-dialog`, mock `/Users/david/.local/share/gx/tickets/gx/spend-stats-spike-investigation/mocks/04-session-list.html`, width 390, fixture scenario `spend-page` (with seeded sessions and a spike bar), parts `spend-card`, `session-dialog`, `session-tools`, `session-rows`.

## Out of Scope

- Finding why some new Design and Queue spend has no step (follow-up gx:follow-ups/1883). Such spend shows with its "no step" labels.
- The project filter (Milestone `project-filter`).
- A persistent name index, a name cache and a new spend index (measured as not needed).
- Filling session ids older than the 30 days Claude keeps transcripts ($876.88 stays under Unknown sessions).
- Rewriting old sessions' conversation records, and a project on the fallback label (the record's project is mostly empty; follow-up gx:follow-ups/1884).
- A new Playwright flow (the budget is full).
- Putting the open dialog in the page address.

## Further Notes

- The gateway period rule is untested on a real gateway (none on this machine); calendar months with day bars stood in.
- Prior specs in this folder: `spend-stats-hourly-spend.md`, `spend-stats-stats-sections.md`, `spend-stats-gateway-period.md`, `spend-stats-spend-by-step.md` (step labels, entry keys, "no step" labels).
