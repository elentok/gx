# Marketing scenario and README feature list

## Problem Statement

The gx marketing website (gx.elentok.com) regenerates its web UI screenshots with a script that starts a gxfixture server, signs in and takes shots. No gxfixture scenario has realistic names or enough data, so the shots look like test data. A person looking at the site sees "demo" projects, fixed months-old dates and empty charts, not a product in daily use.

The gx README also lists ten feature bullets that no longer match the product or the new site copy.

## Solution

Add a new gxfixture catalog scenario named `marketing`. It tells one believable story: a small team building a fictional SaaS web app across three projects, `acme-web`, `acme-api` and `acme-mobile`. Every time in it is an offset from the moment the fixture seeds its data, so each regeneration looks the same and the weekly spend chart stays full.

With the scenario started, 8 web screens look like a real product at 1440 x 900 with the sidebar docked (and one question card at 390 x 844):

1. The "Add OAuth login" Design page at its Grilling round, with a busy sidebar.
2. The new-Design page.
3. The "Add OAuth login" Design page with 2 question cards, both showing a Recommended answer. On a phone, one question card.
4. The "Team workspaces" Initiative page with 3 Milestones (gated, designing, sketch).
5. The "Export audit log" Design on its Slices page, with 4 ordered Slices of 2 tickets each.
6. The page of the epic "oauth-groundwork" with running tickets and agents.
7. Stats, Spend section: weekly spend bars by Agent group against a limit line, reading "$20.00 of $50.00".
8. Stats, Throughput section with data on every card.

The existing scenarios keep their look.

The README's top bullets are replaced with the 17-bullet feature list from the site copy. The rest of the README stays as it is.

## User Stories

1. As a person running the screenshots script, I want `go run ./testutil/gxfixture marketing` to start a server and print the usual JSON line with `web_url`, so that the script can sign in and take shots.
2. As a person running the screenshots script, I want `marketing` to work with `--hold`, so that running tickets stay running while I take shots.
3. As a person running the screenshots script, I want the scenario to keep running tickets running for an hour without `--hold`, so that the shots never catch a ticket that finished.
4. As a person looking at a shot, I want project names `acme-web`, `acme-api` and `acme-mobile`, so that the app reads as one believable SaaS product.
5. As a person looking at a shot, I want every time to be an offset from the moment the fixture seeds its data, so that two regenerations minutes or days apart show the same relative times.
6. As a person looking at a shot, I want no fixed date anywhere in the marketing scenario, so that it never shows months-old times.
7. As a person looking at the sidebar, I want a busy sidebar with working rows, a Needs you row, Waiting rows, Queued rows and a Judging row, so that the product looks in daily use.
8. As a person looking at the sidebar, I want `add-oauth-login` to read "Needs you", so that the waiting question cards stand out.
9. As a person looking at the sidebar, I want `oauth-groundwork` and `push-token-refresh` to read as running ("Implementing"), so that the sidebar shows agents at work.
10. As a person looking at the sidebar, I want `billing-page-polish` and `offline-cache` to read "Queued #N", so that the queue is visible.
11. As a person looking at the sidebar, I want `rate-limit-middleware` to read "Waiting" with the title "Waiting on rate-limit-policy", so that a blocked epic is visible.
12. As a person looking at the sidebar, I want a Judging row for the follow-up "Retry storms on webhook timeouts" in `acme-api`, so that the learning loop is visible.
13. As a person looking at the sidebar, I want `webhook-retries` and `dark-mode-for-settings` to read "Designing" with their real step shown in the step bar, so that Designs at other steps are visible.
14. As a person opening "Add OAuth login", I want the Design page at its Grilling round, with an agent note and 2 question cards, so that I see the Design flow working.
15. As a person reading the Design chat, I want the agent note "I mapped 6 decisions. Two need you before I can write the spec.", so that the chat reads like a real session.
16. As a person reading the question cards, I want question 1 "Which providers should sign-in support first?" with options "Google only", "Google and GitHub" and "Google, GitHub and Microsoft", so that the card shows a real choice.
17. As a person reading the question cards, I want question 2 "What happens to existing password accounts?" with options "Keep both login methods", "Link by email on the first OAuth sign-in" and "Move everyone to OAuth", so that the card shows a real choice.
18. As a person reading the question cards, I want the first option of each card to carry the UI's "Recommended" badge, with no "(recommended)" in the label, so that cards look as the product draws them.
19. As a person reading the question cards, I want a note box on each card, so that I see I can add context to an answer.
20. As a person on a phone (390 x 844), I want one question card to look right, so that the mobile shot works.
21. As a person opening the Design, I want the map's six decisions to exist as decision tickets (four resolved, two still open as the two cards), so that the agent note "I mapped 6 decisions" is true wherever the page lists them.
22. As a person opening the new-Design page, I want it to render with a project to pick and no seed data, so that the screenshots script can type the idea text "Let people sign in with Google instead of a password. Keep existing accounts working." itself.
23. As a person opening the Initiative "Team workspaces", I want 3 Milestones: "Accounts and login" (gated), "Invites and roles" (designing) and "Billing" (sketch), so that the Initiative flow is visible.
24. As a person reading Milestone 1, I want the green `gated` chip with a full gate note (placements, Assumptions, Deferred items), so that the Gate looks real.
25. As a person following the links of Milestone 1, I want its Design and impl epic links to reach readable archive pages, so that no link ends in an error.
26. As a person looking at the sidebar, I want no rows for Milestone 1's Design and impl epic, so that the sidebar shows only the story's rows.
27. As a person opening "Export audit log", I want its Slices page with 4 ordered Slices: "Audit event storage", "Audit log API", "CSV export" and "Scheduled export and retention", each with 2 tickets with the titles of the seed table, so that Slices look like reviewable PRs.
28. As a person opening "oauth-groundwork", I want tickets 01 to 04: 01 "Create the OAuth client config" done, 02 "Add Google sign-in button" running, 03 "Store refresh tokens" running and 04 "Add the session expiry check" waiting on 03 (the epic page reads "after 03"), so that the epic page shows agents at work.
29. As a person opening the Stats Spend section, I want one weekly card "Claude · weekly gateway period" with "$20.00" of "$50.00", hourly bars by Agent group (Design, Judge, Other) and a limit line, so that spend against a limit is clear.
30. As a person opening the Stats Spend section, I want no "No limit reading" band and no amber warning strip, so that the card looks healthy. No day of the chart is hatched: every Claude day in the window reads observed (research ticket gx:marketing-scenario/06).
31. As a person opening the Stats Throughput section, I want data on every card (Tickets merged, Epics merged, Designs completed, Lines of code, Follow-ups, Forked tickets, Waiting for design), so that no card is empty.
32. As a person comparing old and new fixtures, I want every affected existing scenario to seed byte-identical ticket and epic files after the refactor, proven by a golden test captured before it, so that existing tests and flows stay valid.
33. As a gx developer, I want the scenario registered and documented where gx's rules say, so that the next developer finds it.
34. As a gx developer, I want one Go fixture test that starts `marketing` and checks the server API, so that a change that breaks the story fails a test.
35. As a gx developer, I want a lint that no marketing scenario file holds a fixed date (a date call, a date literal or a literal Unix time), proven by one failing and one passing sample, so that offsets stay offsets.
36. As a gx reader, I want the README to open with the 17 feature bullets, so that the README matches the product and the site.
37. As a gx reader, I want the rest of the README to stay unchanged, so that install and setup steps are not touched.
38. As the Person reading the epic notes, I want a list of which sidebar rows really show, which times the UI does not show and how each seed-table state maps to a real field, so that I know where the seed table and the product differ.
39. As a gx developer, I want the fixture's JSON output to carry `seeded_at`, the seed-time `now` every offset was taken from, so that a test checks every seeded stamp against the real seed moment and not against a guess.

## Implementation Decisions

### The story: projects, names and states

- Three projects: `acme-web`, `acme-api`, `acme-mobile`. They share the fixture's one repo, as `project-names` does for its projects.
- Names are kebab-case epic slugs, because the sidebar shows the slug. The seed-table titles are the meaning; the mapping is in Further Notes and goes into the epic notes.
- The seed table, with the real field each state maps to:

| Project | Epic slug | Kind | Real state | Seed-table offset |
| --- | --- | --- | --- | --- |
| `acme-web` | `add-oauth-login` | Design | live session at its Grilling round (resolve-tickets step), reads "Needs you" | created 2 days ago |
| `acme-web` | `export-audit-log` | Design | Branch step with 4 Slice epics, no session | created 5 days ago |
| `acme-web` | `team-workspaces` | Initiative | 3 Milestones | created 9 days ago |
| `acme-web` | `invites-and-roles` | Design of Milestone 2 | idle at the chart step, reads "Designing" | Design started 1 hour ago |
| `acme-web` | `oauth-groundwork` | epic | running, tickets 02 and 03 running | started 40 minutes ago |
| `acme-web` | `billing-page-polish` | epic | queued | queued 25 minutes ago (real clock, see Times) |
| `acme-api` | `rate-limit-middleware` | epic | Waiting, `blocked_by` the epic `rate-limit-policy` | created 2 hours ago |
| `acme-api` | `rate-limit-policy` | epic | not queued, one open ticket, reads "Not started" | implementer picks |
| `acme-api` | `webhook-retries` | Design | idle at resolve-tickets, reads "Designing" | created 1 day ago |
| `acme-api` | follow-up "Retry storms on webhook timeouts" | follow-up | judge running (Judging row) | filed 6 minutes ago |
| `acme-mobile` | `push-token-refresh` | epic | running | started 15 minutes ago |
| `acme-mobile` | `offline-cache` | epic | queued | queued 10 minutes ago (real clock, see Times) |
| `acme-mobile` | `dark-mode-for-settings` | Design | idle at the spec step, reads "Designing" | created 3 days ago |

- Ticket titles, slugs and map bodies for epics the seed table does not detail (`billing-page-polish`, `rate-limit-middleware`, `rate-limit-policy`, `push-token-refresh`, `offline-cache`, the idle Designs) are the implementer's choice: believable and in the story's voice. Decision tickets and map bodies of the idle Designs are also the implementer's choice. Each Design's map body holds an `Initial prompt` section with a believable idea.
- Seed-table states that are not UI words ("Grilling", "Mapping decisions", "Writing spec", "4 Slices written") map to the fields above. A Design with no live session reads "Designing"; one with a live session at a question reads "Needs you". The step bar shows the real step. There is no per-Design hold switch.
- Three rows are extra to the seed table, and the epic notes list them: `rate-limit-policy` (needed so `rate-limit-middleware` can read Waiting), `invites-and-roles` (the live Design of Milestone 2) and the Initiative's own row.

### Design "Add OAuth login": scripted chat

- The scenario hands the fake design agent the full text of its messages. The text lives in the scenario, not in the fake agent: no marketing-only text is added to the fake. The implementer picks the shape of the knob, a generic scripted-text design turn in the worker config next to the existing turn kinds, and its name.
- The first (opening) design turn plays one assistant message: the note "I mapped 6 decisions. Two need you before I can write the spec." followed by two question blocks in the gx-grilling format (a `---` line between them). Question 1 is "Which providers should sign-in support first?" with options "Google only", "Google and GitHub", "Google, GitHub and Microsoft", recommended: the first. Question 2 is "What happens to existing password accounts?" with options "Keep both login methods", "Link by email on the first OAuth sign-in", "Move everyone to OAuth", recommended: the first. Labels carry no "(recommended)"; the UI draws the Recommended badge from the question block's `recommended` field. Option consequences are the implementer's choice. The note box is part of every card in the UI, so no seed is needed.
- The Design is opened with `OpenDesigns`. The map has decision tickets: 6 in total, 4 resolved and 2 open, titled as the implementer picks, so "I mapped 6 decisions" is true.
- The idea text "Let people sign in with Google instead of a password. Keep existing accounts working." is the map's `Initial prompt`. The Design page does not show it; the new-Design shot types it. This goes in the epic notes.

### Seed-time `now`: one moment for every offset

- Every offset is taken from one `now`, captured when the fixture seeds its data, not when the process starts. The build before the server start takes about 2 minutes, and a scenario value built at program start would be about 2 minutes stale when seeded.
- The existing re-dispatch hooks run before the build. `marketing` needs one that runs after the binaries are built and before the store is prepared. The implementer adds one general, seed-time scenario builder to the scenario model, called with the seed `now` (a function field on the scenario). The fixture's `run` resolves it right after `installBinaries` and before `applyScenarioEnv`, so env setup, chat capture and the push service (which read the scenario) see the built scenario and not the flag-only stub. `marketing` uses it. The registered entry carries only the flags that binary install and flag checks read before the build (none for `marketing` beyond what its stub states). The implementer picks the field name.
- `now` is passed down to every helper. No code in the marketing scenario or in the helpers it calls reads the clock on its own.
- The fixture's `run` captures the one seed-time `now` and passes the same value to the seed-time builder, to `seed`, to `seedBeforeStart` and to `GatewaySpend`. `seed` and `seedBeforeStart` today call `time.Now()` themselves (for `Conversations`, `Usage`, `CodexUsage`, `Recovered`, `PickedEpics`, `ExtraLogins` and `usageseed.Write`); those calls take the passed `now` instead. Those stamps are relative, so no existing look changes. No second `time.Now()` call remains on that path.
- A general `seeded_at` field is added to the fixture's output (`output.Output`, in the fixture's output package). `run` always writes it from that same seed-time `now`, for every scenario, in the usual JSON line. The Go fixture test checks every seeded stamp against `seeded_at`. It is listed in the fixture knobs guide with the other new knobs.

### Shared helpers that gain a `now` parameter

Existing scenarios must look exactly the same afterwards: each existing caller passes the same fixed time it used before, so every written byte is unchanged. The callers named by the decisions to keep unchanged include the epic-waiting scenario, the one-offs page scenario, the schedules scenario and the broken-links Initiative scenario. A golden test (see Testing Decisions) is the proof. A caller that reads the clock itself today takes `now` as a parameter, so the golden test can fix it; its registered entry passes the current time, as before.

- The Design meta of the design scenario (`DesignBase` in the spec package): its `design_started_at`, the impl epic's `created_at` and `started_at` and ticket 03's claim and done stamps become a builder that takes a time. `DesignBase` calls it with its present fixed time.
- The Slices builder of the slice-pages scenario (the `list` function and its `numbered` ticket helper, with the `doneAt` constant): the part that assembles a Design with ordered Slices (the `slices:` entries with title and `needs`, the `blocked_by` chain, the Slice epics with tickets) becomes a function that takes the Slice descriptions and a done time. `list` calls it with its present data and its fixed `doneAt`.
- The impl meta of the Initiative scenarios (`implMergedMeta`): a function that takes the merged time next to the constant, which keeps its present value for the existing callers. The Initiative package exposes the builder pieces `marketing` needs (milestones, Assumptions, Deferred items, gate lines, Design and impl epics) in an exported form; the implementer picks the exported shape.
- The stats-page day builder (the `builder` type and its `at`, `done`, `typed`, `fork`, `followUp`, `merged` and `designMap` methods, and the `project` and `docs` constants): `marketing` reuses an exported day builder that returns tickets and epic meta, and wraps them in archived epics itself. The project names become a parameter; `Scenario` passes the names it uses today. The live-epic `Scenario` code of the stats-page scenario (its live epics, launches, Claude sessions, friction and conversation records) is not reused.
- The follow-up judge rows (`AddProjectRows` in the judgeseed package): a one-follow-up variant seeds exactly one judging follow-up with a given title and a filed offset, the follow-ups epic that holds it, the one-offs epic with its held judge and the queue entry for the one-offs epic. It takes the extra done follow-up tickets (the history of follow-ups created and finished on other days) as a parameter, so `acme-api` has exactly one follow-ups epic. `AddProjectRows` and the variant share their parts, so the six-row output is unchanged.
- Archived tickets (`seedArchived` in the fixture's seed code): archived epics today write only id, status and type, so done time, type, parent, category, created time and cost are lost. The new archived epic option makes `seedArchived` write each ticket in full, from the same front-matter builder the live tickets use (extracted from `WriteTicketFile` in the servertest package, minus the `project.json` it writes). The option is opt-in because existing archived scenarios (the map-page scenario sets done times and types on archived tickets today that are dropped) would change their look if every archived ticket were written in full. Only `marketing` sets it.

### First commits: make room, then `now`, then goldens

The sizeguard test limits a Go package to 4,500 source lines and 50 files, and no limit may be raised. Today the fixture's `package main` (`testutil/gxfixture`) has 4,497 of 4,500 lines, and the `spec` package has 4,456 of 4,500 lines and 50 of 50 files (counted by the review; the file count was rechecked). This change adds code to both, so the work starts with these commits, in this order:

1. A moves-only commit. It moves the seeding code of `package main` (`seed`, `seedArchived`, `writeEpicMD` and their helpers) into a new fixture seed subpackage, and moves one cohesive group of `spec` files into a subpackage, so each package ends with room for the additions below. No behavior changes and no limit changes. The implementer picks the subpackage names and the `spec` group, and checks the room with the sizeguard test. The golden test of the next commits and the existing fixture tests stay green.
2. A `now`-threading commit. It only gives every helper that reads the clock itself (`judgeseed.AddProjectRows`, the one-offs page, schedules and map-page scenarios) a `now` parameter, and each registered entry passes `time.Now()`. Nothing else moves. The golden test and its goldens are captured in this same commit, with a fixed `now`, before any helper is refactored.
3. The helper refactors and the `marketing` scenario.

### Shared knob: stored gateway spend

- A new seed-only `spec.Scenario` field `GatewaySpend`, a function of `now`, returns the stored gateway data: the limit text, the hourly samples, and the Claude transcripts. It is backed by a new `SeedStored` function in the spendlimitseed package, which `Seed` calls too, so existing spend-limit shapes reuse it. `SeedStored` writes the sample history, the transcripts and the stored limit block (through the spend-limit store's `Apply`).
- It is called from the fixture's pre-start seeding. It swaps no claude binary and re-dispatches no scenario, so the normal fake agents keep playing Design turns and workers. The normal fake's usage read fails and stores nothing, and `GX_LIMITS_READ_INTERVAL` is off in every fixture, so nothing overwrites the stored limit during the hold.
- `marketing` sets `GatewaySpend`, `PendingMigrations: spend-store-import`, `ClaudePoll: true` and the config `budget.claude-spend-warn-below=0` (no amber strip). The implementer need not isolate whether both the migration and the poll are needed; the spend-limit scenario sets both and so does `marketing`.
- The card is "Claude · weekly gateway period" with "$20.00" then "of $50.00 at HH:MM" (the headline is not literally "$20 of $50"), limit at 40%. One limit reading per hour from the period start to the seed `now`, rising to 20 of 50. Own Claude transcripts across the period with large token counts: Design via a `/gx-design` opening, Judge via the judge signature, Other plain, so the legend shows Design, Judge and Other. Observed coverage is seeded for every day, with no limit-reading gap and no "No limit reading" band (`outages` empty). No day hatches (probed in gx:marketing-scenario/06, findings branch `research/marketing-scenario-06`). The seed must: build the Claude usage from the marketing transcripts (not `limitseed.ClaudeSeed` or `SpendPageClaudeSeed`, whose `Gaps`, untimed turn and missing observed day hatch days); give every turn a request ID and a time; set no `Gaps`; write no old-ledger record without a transcript; and set `Observed` as one interval over whole local days, from local midnight of the period's first day to the midnight after today, through a new helper `limitseed.ObservedThrough(now, from)` in `testutil/gxfixture/limitseed/claude.go`. An `Observed` that ends exactly at `now` or starts at the period start (18:00 UTC, mid-day) makes the first day and today read partial. Known limit: `Observed` ends at tomorrow's midnight, computed at seed time, so a view after local midnight shows an unobserved new day (epic notes). The period starts several days before seed time so bars fill most of the week. The implementer picks the exact numbers per group; the totals must add to the "$20.00" headline.

### Throughput history

- History is written as archived epics in the three projects, so it counts in Throughput and stays out of the sidebar. The archived epics are written in full (the archived-ticket option above): done tickets with done times, type and parent for forks, merged epics with `merged_at`, `completed_at`, lines added and removed, and archived Designs (map, step done, `completed_at`) so Designs completed has data.
- The follow-ups epic of each project stays live (an archived one is not checked), with follow-ups created and finished on different days. The one open judging follow-up lives in the follow-ups epic of `acme-api`, which is the only follow-ups epic of that project: the judge variant above takes that project's done follow-up tickets as a parameter.
- Every Throughput card has data: Tickets merged, Epics merged, Designs completed, Lines of code (added and removed), Follow-ups (created and finished), Forked tickets (code review, verify and other) and Waiting for design (a series that changes over the days, from the open maps now and the maps archived earlier). Days are offsets from `now` inside the Stats range's last 7 days. Volume and day spread follow the stats-page scenario's shape; the implementer picks the numbers.
- The live data adds to it: ticket 01 of `oauth-groundwork`, finished 30 minutes ago, counts in today's tickets merged.

### Queue, caps and holds

- The scenario sets `Hold: true` (1 hour). `--hold` also works.
- `acme-web` has `max-agents` 2 and `acme-mobile` has `max-agents` 1, through project settings. `acme-api` has no cap. `oauth-groundwork` runs tickets 02 and 03 at once (the per-epic cap is 2 by default), which fills the `acme-web` cap, so `billing-page-polish` stays queued. `push-token-refresh` runs one ticket at a time, which fills the `acme-mobile` cap, so `offline-cache` stays queued.
- The queue order is `oauth-groundwork`, `billing-page-polish`, `push-token-refresh`, `offline-cache`, then the one-offs epic of `acme-api` for the judge. The running epics are first in the queue; N in "Queued #N" is the slot in the one global queue, so the two queued rows read larger numbers than the running epics before them. No epic is `blocked_by` another except `rate-limit-middleware` on `rate-limit-policy`.
- The scenario sets the global `max-agents` config to 6. The live agents are 2 (`oauth-groundwork`) + 1 (`push-token-refresh`) + 1 (the held judge), which is exactly the default global cap of 4; the extra headroom keeps a design or chat session from ever tipping a running ticket out. It has no effect on the Queued rows, which come from the project caps. Reason: a cap equal to the live count is fragile, and a real run would be needed to see whether other sessions count.
- Ticket 04 of `oauth-groundwork` reads "after 03" with no status word on the epic page. A "blocked" badge on its ticket page was read from code only and has not been seen in a browser, so the spec promises neither that badge nor a "Queued" word.
- An epic that is `blocked_by` an epic is "Waiting" in the sidebar. A map cannot be a blocker, so `rate-limit-policy` is a loop epic with one open ticket.

### Times: seeded offsets and real-clock times

- Seeded as offsets from `now`: epic `started_at` and `created_at` (`oauth-groundwork` now - 40m, `push-token-refresh` now - 15m, `rate-limit-middleware` created now - 2h); the done ticket 01 (`claimed_at` now - 1h30m, `done_at` now - 30m, so it reads "took 1h"; the implementer may pick a shorter duration); Design `created_at` and `design_started_at` (`add-oauth-login` 2 days, `export-audit-log` 5 days, `webhook-retries` 1 day, `dark-mode-for-settings` 3 days, `invites-and-roles` 1 hour); the Initiative's creation (9 days); the follow-up `created_at` (now - 6m); Milestone 1's archived impl epic `merged_at` (now - 6h) and `completed_at`.
- Real clock, because the server writes them: ticket claim time of running tickets (`oauth-groundwork` 02 and 03 and the running `push-token-refresh` ticket), queue time of the queued epics, and the time a Design question has waited. On the epic page a running ticket row counts up from its claim time ("42s", "3m", "1h 5m"), so it starts near zero and grows under the 1h hold; it never reads "<1m" for long. The "<1m" label exists only on Epics page cards (an age from the epic's `started_at`, which the scenario seeds for running epics). The epic notes say so.
- Shown nowhere: a Design's "last activity" (cards show elapsed or waiting time, not last activity), the seed table's "agent working for 12 and 7 minutes", "queued 25 and 10 minutes ago", and "finished 6 hours ago" for Milestone 1 (the Initiative page shows no times). The sidebar shows no time at all; times show only on Epics page cards. The epic notes list each of these as a seed-table time the UI does not show.

### Initiative "Team workspaces"

- Initiative `team-workspaces` in `acme-web`, with Milestones `accounts-and-login` ("Accounts and login", gated), `invites-and-roles` ("Invites and roles", designing) and `billing` ("Billing", sketch). Goals, Assumptions, Deferred items, placements and the Destination are the implementer's choice, in the story's voice, with at least one placement line, one Assumption and one Deferred item in the gate note.
- Milestone 1: its Design and its impl epic are archived (not live). The archived Design holds `kind: map`, `initiative:`, `milestone:`, `design_step: done`, a Slices list and `archived_at`. The archived impl epic holds `merged_at` (now - 6h), `completed_at`, `archived_at` and done tickets with `elapsed_time` and cost (without them the archive page reads "Merged · $0.00 · 0s agent time"). The archived epics go through the archived-epic seeding.
- Milestone 1 reads `gated` because its gate note exists (a `### <milestone>` heading with outcome, Assumption lines, a taught line and placements). The seed table's "Gate waiting for the Person" is not a product state: with no gate note the chip reads `merged` and the text reads "No gate yet. The gate runs when every Slice is merged." The seed table's Milestone 1 state becomes `gated`, and the epic notes say so.
- Milestone 2's Design is live and idle at the chart step. Milestone 3 has no Design.

### Design "Export audit log": the Slices

- `export-audit-log` is a Design at the Branch step, with 4 Slice epics named in the existing Slice naming (`<design>-impl`, `<design>-impl-2`, `<design>-impl-3`, `<design>-impl-4`) and titles "Audit event storage", "Audit log API", "CSV export", "Scheduled export and retention". Each Slice has 2 open tickets with the exact titles of the seed table, in order: "Add the audit_events table", "Write audit events from the API layer"; "Add the GET /audit-log endpoint", "Add cursor pagination to the audit log"; "Stream audit events as CSV", "Add an Export button to settings"; "Add a nightly export job", "Delete audit events older than 400 days".
- None of the 4 Slices is queued or started (the seed table says "4 Slices written"). Each later Slice `needs` the one before it and is `blocked_by` it, as the slice-pages scenario does, so the Slices page shows an ordered chain. The Design's card in the sidebar joins its Slice epics into one row (the current Slice, the first unmerged, supplies the state), so the 4 Slices add no sidebar rows.
- The Slices page shows the list at 2 or more Slices when no question is open, and no session is live on this Design.

### Registration and documentation

- A new package `testutil/gxfixture/spec/marketing/` holds the `marketing` scenario (the spec package is at its size limit), registered in the catalog (an `init()` in a catalog file, as `project-names` does, or the registry map).
- Docs by hand, no guard test: the gx-ui-check fixture guide (its scenario list), the e2e flow catalog (its scenario list) and the fixture knobs guide (its section 6 index, with every new knob: the seed-time builder, `seeded_at`, `GatewaySpend`, the scripted design text and the archived-ticket option).

### README

- The ten bullets between the one-line intro ("_gx_ is an agentic software factory for desktop and mobile.") and the screenshot are replaced with exactly these 17 bullets, in this order, word for word (they drop today's links to `docs/tui.md` and `#credits`; that is intended by the site copy):

```
- **Design flow.** An agent takes your idea through a map of decisions, asks you questions, writes a reviewed spec and turns it into small tickets.
- **Question cards.** An agent's questions show as cards with answer buttons, a recommended answer and room for a note.
- **Initiatives and Milestones.** A feature too big for one Design becomes an Initiative: an ordered list of Milestones. Each Milestone ships value and tests one assumption, and a Gate checks it before the next one starts.
- **Slices for reviewable PRs.** A Design's implementation splits into ordered Slices. Each Slice is one PR that reaches trunk on its own and leaves nothing half-built.
- **Autonomous implementation.** The ralph loop gives each ticket its own worktree and branch. It runs code review, spec review and verification before the work lands.
- **Smart-zone aware agents.** gx pauses and compacts a session before its context reaches the smart-zone ceiling.
- **Agent management.** List, prompt, interrupt and resume Claude and Codex sessions.
- **Web UI on desktop and phone.** The web UI is the main interface. A terminal UI is also available.
- **Workspaces and stars.** Group Designs, epics and chats into named workspaces, and star the ones that matter. Stars show on every device.
- **Security.** HTTPS with post-quantum key exchange, a password and an authenticator code, and one login per device. Agents share files as links behind that login.
- **Budget and notifications.** A daily budget caps spend. A push notification, Telegram or Slack tells you when an agent needs you.
- **Resource monitoring.** gx watches CPU, memory and disk space, and warns when disk space runs low.
- **Scheduled prompts.** Run a project prompt on a schedule, with history, overlap rules and run-now.
- **Stats and spend charts.** The Stats page charts throughput, cost and effort, and the Spend page charts spend against the limit.
- **Learning loop.** gx evolve reviews a finished epic. Follow-ups collect bugs and ideas found along the way, and a judge checks each one when it is filed.
- **Built on popular skills.** gx bundles adapted skills from Matt Pocock, Lauren Tan (pstack) and Cursor.
- **Git TUI.** gx is also a git TUI for worktrees, staging, history and stashes.
```

- The intro line, the logo, the screenshot, and every section after it stay unchanged. The README change is its own ticket.

## Testing Decisions

- A good test checks external behaviour: what the running server's API says and what a person would read, not how the scenario is built.
- One Go fixture test that starts `marketing` and reads the server API. It checks:
  - the sidebar rows' status words: `add-oauth-login` Needs you, `oauth-groundwork` and `push-token-refresh` running, `billing-page-polish` and `offline-cache` each read "Queued #N" (any N, with the `billing-page-polish` N below the `offline-cache` N), `rate-limit-middleware` Waiting on `rate-limit-policy`, the idle Designs "Designing", one Judging row;
  - the 2 question cards, one recommended option each, with the seed-table question and option texts;
  - 4 Slices with 2 tickets each, in order;
  - the spend card numbers ("$20.00" of "$50.00", Design, Judge and Other groups, no outage band);
  - every Throughput series has data (the same rule as the stats-page test: not all zero in the last 8 days, lines added and removed both nonzero, waiting-for-design not flat);
  - that every seeded live time (epic and ticket stamps, Design stamps, follow-up stamp, Milestone 1's merged time) sits at its offset from `seeded_at` (the fixture output's seed-time `now`) within a small tolerance, so a fixed date reaching the marketing scenario through any shared helper fails the test. The history stamps of the reused stats-page day builder are calendar stamps (local noon of N days ago, or midnight when noon is still ahead), not fixed offsets. The test computes their expected values with the builder's exported day rule (`at`) from `seeded_at`;
  - the 4 running tickets (`oauth-groundwork` 02 and 03, one `push-token-refresh` ticket, the held judge) are running.
  The seams are the fixture's server API (the highest seam: it covers the seed, the server's reading of it and the status words) and the Stats API. One seam, no new one; the browser look is a manual verify story.
- A no-fixed-date lint: a test that reads every non-test `.go` file of `testutil/gxfixture/spec/marketing/` and fails, with file and line, on any of these patterns: `time\.Date\(`, `\d{4}-\d{2}-\d{2}` (except the Go layout `2006-01-02`, which is a format string and not a date) and `time\.Unix\(` with a literal argument. The lint test lives outside the marketing folder (in the fixture's own test package), so its samples are never scanned. Its seam is the files themselves. Its own test cases are one real defect pair: a sample with `time.Date(2025, 1, 2, ...)` fails and names the file and line, and the fixed sample with `now.Add(-2*time.Hour)` passes. The lint runs on the sample text, so the samples need no file in the marketing package.
- A golden test for the shared-helper refactor: it seeds every affected scenario (the one-offs page, schedules, epic-waiting, map-page, project-names with the judgeseed rows, the broken-links Initiative, the stats-page, slice-pages and initiative callers, the design-meta callers, and the other callers of `servertest.WriteTicketFile`) into a temp dir with a fixed `now`, and compares every ticket and epic file with goldens. It pins `time.Local` to UTC for the whole run, because the stats-page day builder writes local noon or midnight and the bytes would change by zone. The goldens are captured in the `now`-threading commit (see First commits), which only adds `now` parameters, so the helpers that read the clock themselves can take the fixed `now`. Every later change must leave the comparison green. The `WriteTicketFile` extraction has its own byte golden: the output for a `TicketOpts` with every field set, captured before the move. The scenario goldens cover only the named helper callers, not every scenario. Its seam is the written store files, the highest seam that needs no server. Reason: the existing tests check what a scenario shows, not that its bytes are unchanged.
- New e2e flows: 0. The 8-screen browser check stays a manual verify story, because the look at 1440 x 900 and 390 x 844 is a judgment, and the existing flow catalog has no flow for it.
- Existing scenarios' look unchanged: the golden test above is the proof that each helper's old caller still writes the same bytes. The existing fixture tests of those scenarios also stay green and are not edited.
- Prior art: the stats-page test of the limitsflows package (`TestStatsPageFixture_EveryCardHasData`) and its shared view and prestart harness in the fixturetest package; the gateway spend tests of the limitsflows package; the design scenario tests of the designflows package. The new test starts the fixture the same way and gets its own `TestMain`, as the other packages do, and is run under the process cap script.

## New e2e flows

New e2e flows: 0

The look at 8 screens is a manual verify story: a Playwright flow cannot judge whether a screen looks like a real product, and the catalog's existing flows already cover each page's behaviour.

## Verification

Run the checks against a temporary gx server started with `go run ./testutil/gxfixture marketing` (about 2 minutes to build, then one JSON line with `web_url`). Use the gx-ui-check skill for every browser check, at 1440 x 900 with the sidebar docked unless a line says 390 x 844. Fix anything that looks like test data.

Start-up, offsets and the Go tests (stories 1 to 3, 5, 6, 34, 35, 39)
- Flow-catalog flows: none (the catalog has no flow for `marketing`; New e2e flows: 0).
- Checks: run `go run ./testutil/gxfixture marketing`; it prints one JSON line with `web_url` and `seeded_at` (a timestamp within a minute of the moment seeding ran). Run it again with `--hold`; running tickets stay running until the file named by `hold_file` is removed (the epic page of `oauth-groundwork` shows tickets 02 and 03 running after 5 minutes without `--hold`, because the scenario's hold is 1 hour). Start the scenario twice, at least 3 minutes apart: the Epics page cards show the same relative times each time (each card within a minute of the same text, for example "2 days" for `add-oauth-login`), and the two `seeded_at` values differ by the time between the starts. Run the lint over `testutil/gxfixture/spec/marketing/`: `rg -n 'time\.Date\(|[0-9]{4}-[0-9]{2}-[0-9]{2}|time\.Unix\([0-9]' testutil/gxfixture/spec/marketing/` finds nothing in the scenario files (no layout `2006-01-02` is used there, or if it is, it is the only allowed hit), and the lint's own samples behave as stated (the sample with `time.Date(2025, 1, 2, ...)` fails with its file and line; the sample with `now.Add(-2*time.Hour)` passes). Run the Go fixture test; it checks these 7 things: (1) the sidebar status words (`add-oauth-login` Needs you, `oauth-groundwork` and `push-token-refresh` running, `billing-page-polish` and `offline-cache` "Queued #N" with the first N below the second, `rate-limit-middleware` Waiting, idle Designs "Designing", one Judging row); (2) the 2 question cards with one recommended option each and the seed-table texts; (3) 4 Slices with 2 tickets each, in order; (4) the spend card numbers ("$20.00" of "$50.00", Design, Judge and Other groups, no outage band); (5) every Throughput series has data; (6) every seeded live stamp sits at its offset from `seeded_at`, and the history stamps equal the day rule's values from `seeded_at`; (7) the 4 running tickets (`oauth-groundwork` 02 and 03, one `push-token-refresh` ticket, the held judge) are running.
- New flows or scenarios to write: the `marketing` scenario, the Go fixture test, the no-fixed-date lint with its two samples.

Sidebar rows (stories 4, 7 to 13, 26)
- Flow-catalog flows: none.
- Checks: with the sidebar docked, read every row. `add-oauth-login` reads "Needs you"; `oauth-groundwork` and `push-token-refresh` read "Implementing"; `billing-page-polish` and `offline-cache` read "Queued #N"; `rate-limit-middleware` reads "Waiting" with hover title "Waiting on rate-limit-policy"; a Judging row reads "Retry storms on webhook timeouts"; `webhook-retries` and `dark-mode-for-settings` read "Designing". There are no rows for Milestone 1's Design or impl epic, the Slice epics of `export-audit-log` or the archived history. The three extra rows (`rate-limit-policy`, `invites-and-roles`, the Initiative) show. Project names read `acme-web`, `acme-api`, `acme-mobile`. Screen 1 looks right with this sidebar. Report in the epic notes which words really show.
- New flows or scenarios to write: none beyond the scenario.

Question cards and the Design chat (stories 14 to 22)
- Flow-catalog flows: none.
- Checks: open `add-oauth-login`. The chat shows the note "I mapped 6 decisions. Two need you before I can write the spec." and exactly 2 question cards. Card 1 reads "Which providers should sign-in support first?" with 3 options: "Google only", "Google and GitHub", "Google, GitHub and Microsoft". Card 2 reads "What happens to existing password accounts?" with 3 options: "Keep both login methods", "Link by email on the first OAuth sign-in", "Move everyone to OAuth". The first option of each card carries the "Recommended" badge, no "(recommended)" is in any label, and each card has a note box. At 390 x 844 one question card looks right (screen 3, phone). Open the new-Design page: it renders with a project to pick and an empty idea field (screen 2); type the idea text and check it fits. The map has 6 decision tickets, 4 resolved and 2 open (read with `gx tickets show acme-web:add-oauth-login` using the fixture env).
- New flows or scenarios to write: none beyond the scenario.

Initiative (stories 23 to 26)
- Flow-catalog flows: none.
- Checks: open the Initiative `team-workspaces` page. It shows Milestones "Accounts and login" (chip `gated`), "Invites and roles" (chip `designing`) and "Billing" (chip `sketch`); Milestone 1 shows a gate note with placements, Assumptions and Deferred items; Milestone 1's Design and impl epic links reach archive pages that render (Done and Merged, an Unarchive control), with no error or problems strip. The Initiative page shows no times.
- New flows or scenarios to write: none beyond the scenario.

Slices and epic page (stories 27, 28)
- Flow-catalog flows: none.
- Checks: open `export-audit-log` on its Slices page: 4 Slices in this order, each with 2 tickets in this order: "Audit event storage" ("Add the audit_events table", "Write audit events from the API layer"); "Audit log API" ("Add the GET /audit-log endpoint", "Add cursor pagination to the audit log"); "CSV export" ("Stream audit events as CSV", "Add an Export button to settings"); "Scheduled export and retention" ("Add a nightly export job", "Delete audit events older than 400 days"). Open `oauth-groundwork`: ticket 01 done ("took" a duration), 02 and 03 running with agents and a counting-up time, 04 reading "after 03" with no status word.
- New flows or scenarios to write: none beyond the scenario.

Stats Spend and Throughput (stories 29 to 31)
- Flow-catalog flows: none.
- Checks: open Stats, Spend: one card "Claude · weekly gateway period" with the headline "$20.00" and "of $50.00 at HH:MM", hourly bars in the colours of the Design, Judge and Other legend entries, a limit line at 40%, no "No limit reading" band, no amber strip on any page. No day is hatched. The Go test reads `GET /v1/stats/spend` (`Reads.StatsSpend`) and asserts the `coverage` list is non-empty, its last day is today, every `coverage[].claude` is `"observed"` and `windows[0].at_least` is false or absent (no fixed day count: the list starts at the UTC date of the period start). Open Stats, Throughput: all 7 cards (Tickets merged, Epics merged, Designs completed, Lines of code, Follow-ups, Forked tickets, Waiting for design) show data, none empty.
- New flows or scenarios to write: none beyond the scenario.

Existing scenarios unchanged (story 32)
- Flow-catalog flows: none new; the existing fixture tests of the design, slice-pages, initiative, stats-page, one-offs page, schedules, epic-waiting and map-page scenarios pass unedited.
- Checks: run the golden test. It seeds the one-offs page, schedules, epic-waiting, map-page, project-names (with the judgeseed rows), initiative-broken-links, stats-page, slice-pages, initiative and design-meta scenarios into a temp dir with a fixed `now` and `time.Local` pinned to UTC, and every ticket and epic file equals its golden captured in the `now`-threading commit. A separate byte golden of `servertest.WriteTicketFile` (every `TicketOpts` field set) was captured before the extraction. The sizeguard test passes for `testutil/gxfixture` and the `spec` package after the moves-only commit, with no limit raised. Start `design`, `slice-pages`, `initiative-m1-gated` and `stats-page` and compare their first screen to before.
- New flows or scenarios to write: the golden test and its goldens, captured in the `now`-threading commit before any helper is refactored, and the `WriteTicketFile` byte golden.

Documentation (story 33)
- Flow-catalog flows: none.
- Checks: `go run ./testutil/gxfixture --help` lists `marketing`. `rg -n marketing` over the gx-ui-check fixture guide, the e2e flow catalog and the fixture knobs guide finds the scenario in each, and the new knobs (seed-time builder, `seeded_at`, `GatewaySpend`, scripted design text, archived-ticket option) in the last.
- New flows or scenarios to write: none.

README (stories 36, 37)
- Flow-catalog flows: none.
- Checks: `rg -c '^- \*\*' README.md` prints 17; the bullet titles in order are: Design flow, Question cards, Initiatives and Milestones, Slices for reviewable PRs, Autonomous implementation, Smart-zone aware agents, Agent management, Web UI on desktop and phone, Workspaces and stars, Security, Budget and notifications, Resource monitoring, Scheduled prompts, Stats and spend charts, Learning loop, Built on popular skills, Git TUI. The 17 lines match the README block of this spec word for word: `diff <(rg '^- \*\*' README.md) <(rg '^- \*\*' docs/specs/marketing-scenario.md)` prints nothing (the spec's README block holds the only `- **` lines of that file). `git diff` for `README.md` shows changes only between the intro line and the screenshot line.
- New flows or scenarios to write: none.

Epic notes (story 38)
- Flow-catalog flows: none.
- Checks: the epic notes of the implementation epic hold the five items of Further Notes: (1) the title-to-slug mapping; (2) the extra rows not in the seed table (`rate-limit-policy`, `invites-and-roles`, the Initiative's own row); (3) the sidebar rows that really show ("Needs you", "Working" as the working word "Implementing", "Waiting", "Queued #N", Judging); (4) the seed-table states and their real fields (including `gated` for "Gate waiting for the Person"); (5) the seed-table times the UI does not show (Design last activity, the 12 and 7 minutes of agent time, the queued times, the question waiting time, Milestone 1's "6 hours ago").
- New flows or scenarios to write: none.

## Out of Scope

- Any change to the existing scenarios' look (`initiative-m1-gated`, `slice-pages`, `spend-limit`, `stats-page` and the others). Shared helpers gain a `now` parameter and their callers pass today's fixed time.
- Patching data after the fixture starts. The scenario seeds everything before and during the normal seeding.
- A spec viewer or spec seed data: the web UI has no spec route.
- Marketing-only text in the fake agent: the scripted chat text lives in the scenario.
- A per-Design hold switch: idle Designs read "Designing".
- A Playwright flow for the new scenario.
- A project cap or `blocked_by` between the queued epics beyond what Implementation Decisions list.
- Changing the README outside the bullet block.

## Further Notes

Content for the epic notes (copy it there):

- Title to slug: "Add OAuth login" is `add-oauth-login`; "Export audit log" is `export-audit-log`; "Team workspaces" is `team-workspaces`; "Webhook retries" is `webhook-retries`; "Dark mode for settings" is `dark-mode-for-settings`; Milestones are `accounts-and-login`, `invites-and-roles` and `billing`. The sidebar shows slugs.
- Extra rows not in the seed table: `rate-limit-policy` (the blocker, "Not started"), `invites-and-roles` (Milestone 2's live Design, "Designing") and the Initiative's own row.
- Rows really shown (read from source and a live run of an earlier ticket): "Needs you" (yes), "Working" (a running epic reads its working word "Implementing", not "Working"), "Waiting" (yes), "Queued #N" (yes) and the Judging row (yes). The implementer reports what the final scenario shows.
- Seed-table states and their real fields: "Grilling" is a live session at a question round; "Mapping decisions" is the resolve-tickets step with no session (reads "Designing"); "Writing spec" is the spec step with no session (reads "Designing"); "4 Slices written" is the Branch step with 4 Slice epics; "Gate waiting for the Person" is `gated` (a gate note) because no such state exists in the product.
- Seed-table times the UI does not show: Design "last activity" (all four Designs and the Initiative); "agent working for 12 minutes and 7 minutes" (tickets 02 and 03 count up on the epic page from their real claim time, "42s", "3m", and grow while the hold lasts; the seed cannot set them); "queued 25 and 10 minutes ago" (queue time is the real clock); the Design's waiting time on a question (real clock); "finished 6 hours ago" for Milestone 1 (the Initiative page shows no times; `merged_at` is still seeded at now - 6h); the sidebar shows no time at all.
- The idea text is the map's `Initial prompt`; the Design page does not show it.
- Ticket 04 of `oauth-groundwork` reads "after 03" with no status word on the epic page, not "Queued". The ticket-page "blocked" badge is unseen.
- Running ticket times on the epic page count up from the real claim time and grow under the hold; "<1m" is only the Epics page card age.
- The weekly spend headline reads "$20.00" then "of $50.00 at HH:MM", not "$20 of $50".

## Slices

For reading only. gx's `slices:` list is the source.

- `marketing-scenario-impl-1`, Fixture foundations (stories 32, 39): the seed-time `now`, `seeded_at`, shared helpers with a time parameter, the golden tests and the new scenario knobs.
- `marketing-scenario-impl-2`, The marketing scenario (stories 1 to 31, 33 to 35, 38): the scenario, its Go test, the no-fixed-date lint, the docs and the epic notes.
- `marketing-scenario-impl-3`, README feature list (stories 36, 37): the 17 README bullets.
