# Checks section of the Stats page

## Problem Statement

`gx check` runs many times a day, in three ways: on changed files, with `--auto` and with `--full`. A Person cannot see how long these runs take, how many there are, how often they fail or how many tests fail. For `--auto` runs, they also cannot see how many tests ran, or what share of all tests that is.

## Solution

The Stats page gets a "Checks" section. It has one block for each group of runs: "Changed files", "Auto" and "Full". Each block shows run time, runs (passed and failed) and failed tests, per day. The "Auto" block also shows tests per run and the share of all tests. The section follows the Project and Range selects, and its cards can be pinned.

## User Stories

1. As a Person, I want a "Checks" section on the Stats page with the blocks "Changed files", "Auto" and "Full", so that I can see each way of running `gx check` on its own.
2. As a Person, I want to see the run time of each group per day, so that I can tell when checks get slower.
3. As a Person, I want to see how many runs of each group there were and how many failed, so that I know how often checks are red.
4. As a Person, I want to see how many tests failed in each group per day, so that I can tell a single broken test from a broken tree.
5. As a Person, I want to see how many tests an auto run runs and about what share of all tests that is, so that I know how much `--auto` covers.
6. As a Person, I want the Project select to narrow the section and "All projects" to count only real projects, so that scratch and worktree folders do not distort the numbers.
7. As a Person, I want check records kept for 90 days, so that the 90-day range has data.
8. As a Person, I want the page to say when there are no check runs in the range, so that I do not read empty charts as good results.
9. As a Person, I want the page to say from which day run times and test counts exist, so that I do not read a gap in old data as a fault.
10. As a Person, I want to pin Checks cards and still tell them apart under "Pinned", so that I can keep the numbers I follow in one place.
11. As a Person, I want skipped tests left out of `gx brief health` and `gx evolve`, so that a skipped test is not read as a pass.

## Implementation Decisions

### Page and layout

- The section is a "Checks" entry right after "Launch" in the Stats menu (and in the "Section" dropdown on a phone), at `/stats/checks`.
- It has the Project and Range selects. A switch between Checks and any other section except Spend keeps both. A switch to or from Spend drops both, as for every section.
- Three blocks, in this order, each with a section heading: "Changed files" (running tone), "Auto" (waiting tone), "Full" (done tone).
- Each block has the cards "Run time", "Runs" and "Failed tests". "Auto" also has "Tests per run".
- Cards are the Stats page's day cards, in its grid of one, two or three per row.
- Keyboard, pins, focus and loading behaviour are those of the other Stats sections.
- The whole section, also with no runs, is a region with the accessible name "Checks". It adds no visible heading.
- A copy of the Stats payload that the browser saved without the Checks numbers is not used, and the page loads as with no copy. The Stats payload has a new cache key.

### Cards

| Card | Chart | Headline | Small line | Series (colour, tooltip label) |
| --- | --- | --- | --- | --- |
| Run time | bars, median per day | median of the runs in the range | "median run" | blue, "Median" |
| Runs | stacked bars | number of runs | "N failed · P%" | green "Passed", red "Failed" |
| Failed tests | bars | total | "N/day" | red, "Failed tests" |
| Tests per run | bars, median per day | median of the counted runs in the range | "median run · about P% of all tests" | purple, "Tests" |

- A range headline is taken over the runs themselves, not over the daily values.
- A median is the middle value, or the mean of the two middle values, as the Launch section does it.
- "Run time" reads in seconds under one minute ("59s"), else in minutes and seconds ("11m 10s"). Round to whole seconds before splitting. There is no hour unit.
- With no run time in the range, the "Run time" headline is "—" and the small line stays "median run".
- The "Tests per run" tooltip adds "Share of all tests" with the day's share.
- With counted runs but no share, the "Tests per run" small line is "median run". With no counted run, the headline is "—" and there is no small line.
- Percentages are whole numbers. "P%" of failed runs is "0%" when there are no runs.
- "Run time" and "Tests per run" treat a day with no value as other day charts do, with the "partial" badge.
- "Runs" and "Failed tests" count a day with no runs as 0 and show no "partial" badge. The "N/day" of "Failed tests" is the average over every day of the range.

### Groups and counting rules

- **Auto** is every record marked `auto`, whatever it ran: affected, a fallback to everything, a full run from the project's setting, or `--kind`.
- **Full** is scope `full` without `auto`.
- **Changed files** is every other run, including manual `--affected` and `--kind` runs.
- A run that ended with exit 3 (no applicable checks) is left out of every number.
- A **failed run** is exit 1, whatever made it fail, including only lint, format, file size, guards or slow tests.
- Each run is put on the day of its record's time, in the server's local time zone, as other Stats sections do.

### Failed tests

- Only the `test` kind counts. Tests run by guards are in no test number.
- A test counts once per run. A day's number is the sum over its runs.
- A slow test that passed does not count. A test that is also red on the base counts.
- "package failed", "build failed", "file failed", "vitest unhandled errors" and type errors are not tests.
- The number is worked out when the record is read, the same way for every record: take the `test` kind's failed names, remove one entry for each slow name, keep each remaining name once, and drop the names that are not tests.
- The rule that tells a test name from the other names belongs to the brief module, which builds these names.

### Run record

- The record gets a total run time. It is measured by the check run itself, from after the check lock is taken until after the last kind ends, test re-runs included. The wait for the lock is outside it.
- The record gets a count of tests that ran. It comes from the run's own brief index lines of the `test` kind: the Go and Vitest test names, plus the keys of Playwright's test durations (Playwright's test list holds only failures). `tsc` is left out, and so are re-runs. Go counts subtests and their parents. The count is the sum over the lines.
- A test ran when it passed or failed, a time-out included. A skipped test, a to-do test and a test that a name filter left out did not run. The brief module keeps them out when it writes the index line, so the count needs no new value in the line:
  - Go: the test names already leave out skipped tests.
  - Vitest: the test names, and the test durations, hold only tests whose report status is passed or failed. The test total that brief prints does not change.
  - Playwright: the test durations, and the result count of each test, take only results whose status is not "skipped". A test with no such result has no entry.
- Every other reader of the index line gets the same rule. So a skipped Vitest or Playwright test is not read as a later pass of a failed one, and a skipped Playwright test adds no zero duration.
- `gx evolve` takes a later check run as a pass of a failed test only when an index line of that run and kind lists the test as run and not failed. A run that skipped the test, or did not pick it, is no pass. Playwright's ran tests are the keys of its test durations.
  - The rule applies to a test that failed in a Go, Vitest or Playwright line. A failed name that is not a test keeps the rule of the check record: the kind passed and does not list the name.
  - A later run with no index line of that kind, for example one whose lines are deleted after 14 days, keeps that same rule of the check record.
- The count is absent, never 0, when the test step was skipped, was not selected with `--kind`, has no test names, or is incomplete.
- A run is **incomplete** when a `test` line exited non-zero with no failed name or with a name that is not a test, or when the test command exited non-zero and no line did. A failure that comes only from the slow limit, the suite time limit or a test budget does not make a run incomplete.
- An incomplete run stays in run time, runs, failed runs and failed tests.
- If the brief index cannot be read at the end of a run, the record has no count. There is no new message and the check's result does not change.
- A failed write of the record behaves as today: `gx check` ends as "could not run".
- The implementer picks the field names.

### Share of all tests

- Shown for Auto runs only.
- The **total** for a run is the largest count among the same project's records with scope `full` (with or without `auto`) or with a fallback to everything, in the 30 days up to and including that run. A record with no count does not take part.
- A run's share is its count divided by its total, at most 100%. With no total, the run has a count and no share.
- A day shows the median count and the median share of its runs. The range "P%" is the median share of the runs in the range.
- The total may come from a run outside the shown range.

### Projects

- A selected project reads its own record file.
- "All projects" reads only the files of the projects in the ticket store. Files named after other folders are ignored.
- Each run's share uses its own project's total.
- A project name that is not a plain file name reads nothing, so the request cannot reach other files.
- A missing record file is an empty one. A line that cannot be parsed is skipped.

### Server

- The section's numbers are part of the `GET /v1/stats` payload, built by the Stats read model from the check records.
- The amendment to ADR 0041 lets only an account-wide section with no ticket source read its own bounded store. Checks has no ticket source, but its data is per project. The work that builds the server read also amends ADR 0041 to cover this section, with these bounds: it reads only the check record files, which keep 90 days of records; it reads the selected project's file, or under "All projects" the files of the projects in the ticket store; it reads no run log and no brief index.
- `gx server stats --json` therefore carries them too.
- A failed read, a loading page and a server restart in the middle of a request behave as other Stats sections do. There are no new states.

### Retention

- Check records are kept for 90 days. Run folders and logs stay at 30 days.
- The shared read of check records that other features use returns the last 30 days only. So the finish gate (also its note about a passing run under another project name), `gx brief health`, `gx brief failures`, the `gx check --auto` baseline, `gx evolve` and the daily-run red ticket (its failing tests and its "skipped this package" notes) see what they see today. A record whose time cannot be parsed stays in that view.
- Only the Checks section reads all 90 days.
- Reading a 90-day file costs little: a 3 times copy of gx's 30 days of records (17.3 MB) read in 48 ms, against 15 ms for 30 days (research ticket `gx:check-stats/01`, 2026-12-28).

### Words for special cases

- No counted runs in the range for the shown project: the page shows "No check runs in this range." and no cards.
- When some shown run is older than the oldest shown run that has a run time: "Run time and test counts start on <day month>. Older runs have neither." The date is that of the oldest shown run with a run time, as a day number and short month name ("25 Dec"). With no shown run that has a run time, there is no note.

### Pinned cards

- Every Checks card can be pinned, as other Stats cards can.
- Under "Pinned" only, a Checks card is titled "<card> · <block>", for example "Run time · Auto" or "Runs · Changed files". The Checks page keeps the short title.
- The pin button's accessible name holds the block name on both pages: "Pin Run time · Auto" and "Unpin Run time · Auto".
- A pinned Checks card with no runs in the range is drawn with its empty values, as other pinned cards are.

## Testing Decisions

A good test drives a public surface and checks what a Person or a caller can see: the record a run writes, the numbers the server returns and what the page draws. It does not check how the numbers are computed inside.

Seams, all of them existing:

- **The `gx check` command in a temporary repo and data folder.** It is the highest seam for the record: the two new values, when the count is absent, and retention (kept 90 days, run folders 30, the other readers' 30-day view). Prior art: the check record tests of the check command.
- **The Stats HTTP read over seeded record files.** It is the highest seam for every number: groups, failed runs, failed tests, medians, shares, totals and the project filter. Prior art: the Stats read model tests.
- **A brief tool reading a fixed report.** It is the highest seam that needs no Node install for which Vitest and Playwright tests count as run. Prior art: the brief module's test duration and Playwright tests.
- **The `gx brief health` and `gx evolve inputs` commands over a temporary data folder.** They are the highest seam for how a skipped test is read. Their index lines come from brief runs over fixed reports, so the lines are the ones brief writes.
- **The Stats page with an injected fetcher (vitest).** Cards, words, special cases, pinned titles, accessible names and an old saved copy of the payload need no server. Prior art: the Stats page and pin tests.
- Existing readers of the records keep their own tests. Each gets a case with a record older than 30 days only if the shared read does not already cover it.

The `check-stats` fixture scenarios come from the prototype branch `prototype/check-stats`: the record seeder, the scenario catalog entry, the scenario setting for check records and its use at fixture start. The prototype's server read and page are not copied. The seeder's field names are placeholders for the record's real ones, and its scope values must be ones `gx check` writes.

## New e2e flows

New e2e flows: 0

The section needs no browser-only behaviour: vitest covers the page and pins, and Go tests cover the numbers. The existing Stats section switcher flow (268) and its catalog entry get the tenth section, "Checks".

## Verification

### The section and its blocks (story 1)

- Run flow 268 (Stats section switcher, scenario `limit-burn`) with "Checks" listed after "Launch". It finds the region "Checks" although the scenario has no check records.
- A vitest case stores a payload without the Checks numbers under the old cache key. The Stats page loads and draws the section.
- On `check-stats` at 1280px and 390px, open `#/stats/checks`. Expect the Project and Range selects and the blocks "Changed files", "Auto", "Full" in that order, with three, four and three cards. Compare with Mock states `checks-wide` and `checks-phone`.
- New scenario to write: `check-stats` (14 days of check records of project `demo`, all with run times, auto and full runs with test counts).

### Run time, runs and failed tests (stories 2 to 4)

- On the `check-stats` fixture scenario, open `#/stats/checks` and hover days of "Run time", "Runs" and "Failed tests" in the three blocks. Compare the headlines and day values with `gx server stats --json` run against the fixture server: run time as median per day and over the range, runs as passed and failed, failed tests as a sum.
- Change Range to 30d and 90d. Expect the same cards with the longer axis.
- On the `check-stats-gaps` fixture scenario, open `#/stats/checks`. Expect "partial" on "Run time", no "partial" on "Runs" and "Failed tests", as in Mock states `checks-days-without-runs`.
- In a temporary git repo with its own temporary data folder and a configured test command, run `gx check --full` once passing and once with a failing test. Expect both records to hold a total run time, and exit codes 0 and 1.
- New scenarios to write: `check-stats` (14 days of check records of project `demo`) and `check-stats-gaps` (14 days of records of `demo` with two days of each week empty).

### Tests per run and share (story 5)

- On the `check-stats` fixture scenario, open `#/stats/checks`. In "Auto", expect "Tests per run" with "median run · about P% of all tests", and "Share of all tests" in a day tooltip. Compare both with `gx server stats --json` run against the fixture server.
- A Stats HTTP read test seeds only `--auto` runs with scope `full` and no fallback. These runs supply the total, and the runs have a share.
- On the `check-stats-notests` fixture scenario, expect "—", no small line, as in Mock states `checks-no-test-counts`.
- In a temporary git repo with its own temporary data folder, set the test command to a `gx brief go-test` call, and have one test call `t.Skip`. Run `gx check --full`: the record holds a count equal to the tests that passed or failed, without the skipped one. A Vitest report with skipped, to-do and name-filtered tests, and a Playwright report with a skipped test, leave those tests out of the test names and durations that brief records (Go tests). Make a package fail to build and run it again: the record holds no count and the exit code is 1. Set the test command to `true` and run it: the record holds no count.
- New scenarios to write: `check-stats` (14 days of check records of project `demo` with test counts on auto and full runs) and `check-stats-notests` (14 days of records of `demo` with run times and no counts).

### Projects (story 6)

- On the `check-stats` fixture scenario, write a second record file named after no project (for example `tmp.scratch.jsonl`, copied from `demo`'s) into the fixture's check data folder. Open `#/stats/checks`: the numbers under "All projects" do not change. Pick project `demo`: the numbers are those of `demo`.
- `gx server stats --json --project demo` against the fixture server gives the same numbers as the page.
- New scenario to write: `check-stats` (14 days of check records of project `demo`).

### Retention (story 7)

- In a temporary git repo with its own temporary data folder, add record lines 31 and 91 days old to the project's record file, and a run folder 31 days old. Run `gx check`. Expect the 31-day record to stay in the file, the 91-day record to be gone and the run folder to be gone.
- Then `gx brief failures --runs` in that repo does not list the 31-day record. With the 31-day record marked as a full run of trunk, `gx brief health` does not count it.
- A passing record older than 30 days for the current tree does not let a ticket finish, and is no `--auto` baseline (Go tests).

### No runs (story 8)

- On the `check-stats-empty` fixture scenario, open `#/stats/checks`. Expect "No check runs in this range." and no cards, as in Mock states `checks-no-runs`.
- New scenario to write: `check-stats-empty` (no check records).

### The "start on" note (story 9)

- On the `check-stats-new` fixture scenario, open `#/stats/checks`. Expect the note "Run time and test counts start on <day month>. Older runs have neither." with the date of the oldest run that has a run time, as in Mock states `checks-before-change`.
- On the `check-stats` fixture scenario, expect no note.
- New scenarios to write: `check-stats-new` (14 days of records where only the last 3 days have run times and counts) and `check-stats` (all 14 days have run times).

### Pinned cards (story 10)

- On the `check-stats` fixture scenario, open `#/stats/checks`, pin the three "Run time" cards with the buttons "Pin Run time · Changed files", "Pin Run time · Auto" and "Pin Run time · Full", then open "Pinned". Expect the titles "Run time · Changed files", "Run time · Auto" and "Run time · Full", as in Mock states `checks-pinned`.
- Unpin one with "Unpin Run time · Auto". Expect the card back in the "Auto" block on the Checks page, titled "Run time".
- `gx server stats pins` against the fixture server lists the pinned ids.
- New scenario to write: `check-stats` (14 days of check records of project `demo`).

### Skipped tests (story 11)

- Go tests, with index lines written by brief runs over fixed Vitest and Playwright reports: a Vitest test and a Playwright test fail, then are skipped on the same tree. `gx brief health` lists neither under "failed then passed on the same tree" and adds no duration for the skip. `gx evolve inputs` reads neither as a later pass.
- A Go test of `gx evolve inputs`: a failing check record, then a passing check record on the same tree whose index lines do not list the failed test. Expect no flake.
- Control: the same two records, where the later index line lists the test as run and passed. Expect a flake.

**Mock states**

All lines are of `/Users/david/.local/share/gx/tickets/gx/check-stats/mocks/03-checks-section-look-2.html`.

- `checks-wide`, 1280, scenario `check-stats`. Parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `header`, `filters`, `checks-changed-time`, `checks-changed-runs`, `checks-changed-tests-failed`, `checks-auto-time`, `checks-auto-runs`, `checks-auto-tests-failed`, `checks-auto-tests-run`, `checks-full-time`, `checks-full-runs`, `checks-full-tests-failed`. Reach: open `#/stats/checks`.
- `checks-phone`, 390, scenario `check-stats`. Parts: `header`, `filters`, `checks-changed-time`, `checks-changed-runs`, `checks-changed-tests-failed`, `checks-auto-time`, `checks-auto-runs`, `checks-auto-tests-failed`, `checks-auto-tests-run`, `checks-full-time`, `checks-full-runs`, `checks-full-tests-failed`. Reach: open `#/stats/checks`.
- `checks-days-without-runs`, 1280, scenario `check-stats-gaps`. Parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `header`, `filters`, `checks-changed-time`, `checks-changed-runs`, `checks-changed-tests-failed`, `checks-auto-time`, `checks-auto-runs`, `checks-auto-tests-failed`, `checks-auto-tests-run`, `checks-full-time`, `checks-full-runs`, `checks-full-tests-failed`. Reach: open `#/stats/checks`.
- `checks-before-change`, 1280, scenario `check-stats-new`. Parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `header`, `filters`, `old-runs-note`, `checks-changed-time`, `checks-changed-runs`, `checks-changed-tests-failed`, `checks-auto-time`, `checks-auto-runs`, `checks-auto-tests-failed`, `checks-auto-tests-run`, `checks-full-time`, `checks-full-runs`, `checks-full-tests-failed`. Reach: open `#/stats/checks`.
- `checks-no-test-counts`, 1280, scenario `check-stats-notests`. Parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `header`, `filters`, `checks-changed-time`, `checks-changed-runs`, `checks-changed-tests-failed`, `checks-auto-time`, `checks-auto-runs`, `checks-auto-tests-failed`, `checks-auto-tests-run`, `checks-full-time`, `checks-full-runs`, `checks-full-tests-failed`. Reach: open `#/stats/checks`.
- `checks-no-runs`, 1280, scenario `check-stats-empty`. Parts: `sidebar`, `nav-buttons`, `row-demo-ready-epic`, `tray`, `header`, `filters`, `no-runs`. Reach: open `#/stats/checks`.
- `checks-pinned`, 1280, scenario `check-stats`. Parts: `header`, `filters`, `heading-pinned`, `checks-changed-time`, `checks-auto-time`, `checks-full-time`. Reach: open `#/stats/checks`, click "Pin Run time · Changed files", "Pin Run time · Auto" and "Pin Run time · Full", then open "Pinned".

## Out of Scope

- Changes to what `gx check` runs or when it fails.
- New alerts, targets or limits on any number in the section.

### Left out

- Extra: failures split by kind of check (guards, lint, typecheck, test).
- Extra: lists of flaky, slow or most-failing tests. `gx brief health` prints flaky and slow tests.
- Extra: the time runs spend waiting for the check lock, as its own chart.
- Extra: run time for runs from before this feature.
- Extra: a Checks block in the text output of `gx server stats`. `--json` carries the numbers.
- Rare case: runs that were killed or that gx could not run. They write no record.
- Rare case: a test that two test steps of one run both run is counted twice in the tests that ran.
- Rare case: a project with check records and no epic is not in the Project select. "All projects" counts it.
- Rare case: a Go package that times out or panics while it names a test counts as complete, so that run's test count is too low.
- Rare case: a Go test stuck at a timeout is in the failed tests and not in the tests that ran, because Go prints no end event for it.
- Rare case: in the 90-day range, the oldest runs can have a low total or no share, because the records before them are deleted.
- Rare case: a record whose time cannot be parsed has no day, so the section does not show it.
- Rare case: index lines written before this feature still hold skipped tests, for up to 14 days, so `gx brief health` and `gx evolve` can read those as passes.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| The test count cannot be read at the end of a run | The run is recorded without a count, with no new message, and its result does not change | A statistic must not change a check |
| The record cannot be written | As today | The feature adds values to the same write |
| A failed `GET /v1/stats`, a loading page, a server restart mid-request | As other Stats sections; no new states | One behaviour for the whole page |
| A record line cannot be parsed | Skipped, as today | One behaviour for every reader |
| When is the "start on" note shown, and with which date | Only with a shown run older than the oldest shown run that has a run time; that run's date | The note must explain a gap the Person can see |
| Which day is a run on | By its record's time, as other Stats sections | One rule for the whole page |
| Keyboard, pins, focus, Project and Range | As the other Stats sections | No new controls |
| Range headline: median of runs or of daily medians | Median of the runs | As the Launch section; a quiet day does not weigh as much as a busy one |
| "Run time" with no value | "—" with "median run" | The small line of the approved card stays |
| Days without runs on "Runs" and "Failed tests" | 0, no "partial" badge | As the approved mock |
| How skipped tests are left out of the count | The brief module keeps tests that did not run out of the index line; no new stored value | It fixes the cause for every reader of the line, with less code than a second list |
| Where "incomplete" is decided | When the record is written; only the count is stored | The index lines name the tool, and they are gone later |
| How failed tests are counted | When the record is read, one rule for all records | Old records count the same way, with no new field |
| Does `--full --kind test` give a total | Yes | It runs every test |
| Where the 30-day view lives | In the one shared read of records | One place instead of a filter in each reader |
| New e2e flows | 0 | Vitest and Go tests cover the section |
| Where do the numbers come from | The `GET /v1/stats` payload | The pins and every other old section use it |
| A project name that is not a plain file name | Reads nothing | The request must not reach other files |
| A pinned Checks card with no runs in the range | Drawn with its empty values | As other pinned cards |
| How is the note's date written | Day number and short month name | The range is at most 90 days, so no year is needed |
| Which fixtures and seams | The prototype's `check-stats` scenarios; the check command, the Stats HTTP read and the Stats page | All seams exist |

## Further Notes

- Inside a gx checkout, `gx check` builds gx from that checkout. A branch without this feature deletes gx records older than 30 days, and writes records with no run time or count, until it takes main.
- When a test command chains steps and one fails, the later steps do not run. The count then holds the tests that ran. The total is the largest count in its window, so such a run does not lower it.
