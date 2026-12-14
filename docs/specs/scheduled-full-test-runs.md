## Problem Statement

Epic verify runs the whole test suite (`gx check --full --require-quiet`) for every epic. The suite keeps growing and is slow. A full run holds one machine-wide Check lock, so epics queue behind each other. A full run also loads the machine while agents work. Separately, the disk cleaner can run `go clean -cache` under a running full check and break it (follow-up `gx:follow-ups/1691`: "Go build cache was lost twice").

A person wants epic verify to be fast and the full suite to run once a day, when the machine is quiet, with a clear report when it goes red.

## Solution

Split the work in two.

- Epic verify runs only the affected tests: the changed packages, the packages that import them, and the e2e flows the epic's spec names. It falls back to the full suite when a shared file changes. It takes no Check lock unless it falls back.
- A daily full run, a Schedule of a new Shell kind, runs the whole suite on a clean copy of trunk. It starts at a set time, then waits until the machine load is low. It is the only routine job that takes the Check lock.
- A red daily run reruns the failing tests once, then files a `test-health` ticket (or adds a note to the open one). The ticket names the epics merged since the last green run, and marks the ones whose epic verify skipped a failing test's package.
- The disk cleaner waits for the Check lock before `go clean -cache`.
- A Schedule gets a third action, Cleanup, for a daily disk clean.
- A later Slice ("dependency diet") moves a few heavy symbols out of hub packages so the affected set shrinks.

Everything applies to every gx project with a full test check, not only the gx repo. A project opts in to affected verify with a toggle. A project opts in to the daily run by having its Schedule.

## User Stories

Affected verify
1. As a person who merges epics, I want epic verify to run only the tests affected by the epic, so that verify is fast.
2. As a person who merges epics, I want epic verify to skip the Check lock when it runs only affected tests, so that epics no longer queue behind each other.
3. As a person who merges epics, I want the affected Go packages to include the packages that import a changed package, so that a break in a dependent is caught before merge.
4. As a person who merges epics, I want a package whose test code imports a changed package to run (one hop only), so that tests that compile the changed code run.
5. As a person who merges epics, I want a changed embedded file (a skill text, a web build file) to pick the package that embeds it, so that tests of embedded content run.
6. As a project owner, I want `go.mod`, `go.sum`, the check config file and the script the `full` command runs to make epic verify run the full suite, so that a change to shared build input is never tested by a subset.
7. As a project owner, I want to add my own fallback globs in the check config, so that my project's shared files also trigger a full run.
8. As a project owner, I want a check config map from globs to extra packages, so that a file the import graph cannot see (a doc a test reads) picks the tests that read it.
9. As a project owner, I want `testutil/` treated as ordinary packages, so that most epics do not fall back to the full suite just for touching a test helper.
10. As a project owner, I want tests that build the `gx` binary to run whenever any Go file changes, so that binary-level breaks are caught.
11. As a project owner, I want the picked packages to use the project's build tags, so that tag-hidden files are in the graph.
12. As a person running checks, I want `gx check --affected --since <ref>` to add dependents to a `--since` run, so that I can run the same selection by hand.
13. As a person running checks, I want `--affected` without `--since` to be a usage error, so that no guess of the base ref happens.
14. As a person running checks, I want `--affected`, `--staged` and `--full` to exclude each other, so that the mode is never ambiguous.
15. As a ticket agent, I want a plain `gx check` and `gx check --since` to stay files-only, so that ticket checks stay as fast as today.
16. As a project owner, I want an `affected` command in the check config next to `changed` and `full`, so that my project can define its own affected run.
17. As a project owner, I want a project with no `affected` command and no default for its language to fall back to `full`, so that nothing is silently skipped.
18. As a project owner, I want a project with a custom `changed` command and no `affected` command to fall back to `full` under `--affected`, so that a command that cannot see dependents is never trusted to.
19. As a person running checks, I want a run that falls back to `full` to take the Check lock like `--full`, so that two full runs never overlap.
20. As a person running checks, I want `--require-quiet` accepted with `--affected` and acting only when the run falls back to `full`, so that the skill passes one command line either way.
21. As a person running checks, I want the run to print the picked packages and the fallback reason, so that I can see why it ran what it ran.
22. As a project owner, I want the web test kind to use `vitest related` under `--affected`, so that web tests are scoped too.
23. As a project owner, I want format, lint and typecheck to keep their `--since` behaviour under `--affected`, so that only the test kind changes.
24. As a project owner, I want existing `always` entries to keep running in epic verify, so that guard tests are not dropped.
25. As a person who merges epics, I want epic verify to run the e2e flows the epic's spec names, so that UI flows an epic changed are exercised.
26. As a person who merges epics, I want an epic whose spec lists no flows to run no e2e in verify, so that verify stays fast; the daily run and CI run every flow.
27. As a project owner, I want an affected verify toggle (a check config field and a `project.json` field, `project.json` winning, default `full`), so that I decide when a project moves to affected verify.
28. As a project owner, I want the toggle to show a note recommending a daily run while no daily run exists, so that I do not turn it on without the safety net.
29. As a project owner, I want onboarding to ask about the affected toggle and the daily run as two separate questions, so that I can choose each.
30. As a person who merges epics, I want the verify skill to run the old full command when the toggle is `full`, so that existing projects change nothing.
31. As a person reviewing a red daily run, I want epic verify to record its affected set (picked packages, fallback reason and file) in the run record, so that a skipped package can be traced.

Daily full run
32. As a project owner, I want one daily full run on a clean copy of trunk, so that the full suite still runs often without blocking epics.
33. As a project owner, I want the daily run to test a throwaway worktree at the trunk tip, so that my own checkout and its edits never affect the result.
34. As a project owner, I want the worktree removed after the run, so that disks do not fill.
35. As a person with a busy machine, I want the daily run to start at a set time and then wait for load below 1.5 per core (checked each minute), so that it never starts on a loaded machine.
36. As a person with a busy machine, I want the day skipped, with the reason logged, when load stays high for the whole Late limit, so that the run never starts anyway.
37. As a project owner, I want the day skipped when trunk has not changed since the last green daily run, so that no run repeats a green result.
38. As a person with several projects, I want daily runs on one machine to go one at a time through a scheduler slot, so that they never overload the machine together.
39. As a person with several projects, I want waiting for the slot never to skip a project, because the Late limit counts from when the slot is free, so that a long run before it costs nothing.
40. As a person with several projects, I want the project longest without a green run to go first (ties by Schedule slug), so that no project starves.
41. As a person with several projects, I want a project with an unchanged trunk never to hold the slot, so that others start sooner.
42. As a person with several machines, I want the daily run to follow the Schedule switch of each machine, so that I choose which machine runs it.
43. As a project owner, I want a project to have the daily run only when its Schedule exists and this machine's switch is on, so that no new setting is needed.

Schedule kinds and page
44. As a person creating a Schedule in the web UI, I want an action picker with Agent prompt, Shell command and Cleanup, so that one place holds all scheduled work.
45. As a person creating a Schedule, I want a "Full check" preset for the Shell kind that fills in the daily run verb, so that I do not type the command.
46. As a person onboarding a project, I want a yes answer to create the daily Schedule (every day at 02:00, Late limit 2 hours), so that setup is one step.
47. As a person using Shell and Cleanup Schedules, I want both to wait for low load inside the Late limit, so that neither starts on a loaded machine.
48. As a person reading the Schedule page, I want a shell run to appear in Last runs with a status (running, passed, failed, skipped, waiting), start time, exit code and a link to its output, so that I can see what ran.
49. As a person reading the Schedule page, I want shell runs to stay out of the One-off list and the Queue, so that those stay agent-only.
50. As a person reading the Schedule page, I want a "Last green" line with the date, short trunk commit and output link, or "No green run yet", so that I see the last good state even after many skipped days.
51. As a person reading the Schedule page, I want a Waiting row with the live load ("Waiting for load below 1.5 per core (now N)"), so that I know why the run has not started.
52. As a person reading the Schedule page, I want a row waiting for the slot to read "waiting for <project>'s daily run", so that I know what it waits for.
53. As a person reading the Schedule page, I want skip texts that name the load limit for the whole Late limit ("Load stayed above 1.5 per core for the whole 2 h Late limit.") or the unchanged trunk commit ("Trunk has not changed since the last green run (abc1234)."), so that I understand each skip.
54. As a person who uses the web UI, I want everything about the daily run on the Schedule page and in the web onboarding, so that no step sends me to the TUI.

Red run ticket
55. As a person who owns the test suite, I want a red daily run to rerun only the failing tests once, so that a flake is told apart from a real failure.
56. As a person who owns the test suite, I want a `test-health` ticket labelled "flake" (passed on rerun) or "real failure" (failed again), so that I know how to treat it.
57. As a person who owns the test suite, I want a ticket for a flake too, because a pass on rerun is still a failure, so that flakes are tracked.
58. As a person who owns the test suite, I want a run with the same failing tests as an open ticket to add a "seen again" note with the new epics, not a second ticket, so that one cause has one ticket.
59. As a person who owns the test suite, I want a different set of failing tests to file a new ticket, so that causes stay apart.
60. As a person who owns the test suite, I want the ticket to name the epics merged since the last green run, so that I know where to look.
61. As a person who owns the test suite, I want an epic whose verify skipped a failing test's package marked "skipped this package", so that I see where the affected selection missed.
62. As a person who owns the test suite, I want an epic with no matching run record, or one that picked the package, listed without a "skipped" note, and the ticket to say "no record" when the last green run is over 30 days old, so that the ticket stays honest.
63. As a person who owns the test suite, I want the first red run with no earlier green run to say "no earlier green run" and list no epics, so that nothing is invented.
64. As a person who owns the test suite, I want the ticket to hold the failing tests with their first failure lines, the trunk commit and a link to the saved output, so that I can start without digging.
65. As a person who owns the test suite, I want a red run whose command names no failing tests (or whose tool cannot rerun) to be labelled "not rerun", keyed by the failing kind plus the exit code, and to say the project's command does not name failing tests, so that such projects still get a ticket.

Disk cleaner and cleanup action
66. As a person with a busy machine, I want the disk cleaner to wait for the Check lock and hold it during `go clean -cache`, so that a clean never runs under a full check and a full run never starts under a clean.
67. As a person with a busy machine, I want the wait to have no limit, so that the cleaner never cleans under a full run.
68. As a person with a busy machine, I want one `disk-clean` notice after 30 minutes of waiting, so that a long wait is visible without noise.
69. As a person who wants a tidy disk, I want a Cleanup Schedule action that cleans every watched disk one after the other, even when the disk is not low, so that I can clean daily.
70. As a person who wants a tidy disk, I want the threshold cleaner unchanged and never marked spent or armed by the daily clean, so that a low disk still triggers its own clean.
71. As a person reading the Schedule page, I want a Cleanup row to show passed or failed with one output line per disk (bytes freed, free space now, any failed command), so that I see the result.
72. As a person reading the Schedule page, I want a disk with no cleanup command to show Skipped with "no cleanup command" and a disk with a clean already running "clean already running", so that neither looks like a failure.

Dependency diet
73. As a person who merges epics, I want `ui.Settings` moved to its own package, so that the affected set drops about 7 points of the median.
74. As a person who merges epics, I want the heavy symbols of `ralphloop/agent` and `tickets/mockcheck` moved out of their packages, so that the mean affected set and single epics shrink.
75. As a person who merges epics, I want the greedy search re-run after those steps, so that `nativerunner` and `server/wire` are decided from fresh numbers.

## Implementation Decisions

### Scope

- The change covers every gx project with a full test check. The gx repo is the first user.
- The work ships as Slices in this order: affected verify (selection, fallback, command, toggle, record); the Shell Schedule kind with the daily run; the red-run ticket; the cleaner and Cleanup action; and last, dependency diet, which is independent and ships after affected verify.

### Affected package selection

- For Go, the affected set comes from one `go list -json` call over all packages (about 1 to 1.6 s on the gx repo with a warm cache). It lists `Imports`, `TestImports`, `XTestImports` and the embed file lists.
- Walk reverse `Imports` edges from the changed packages to a fixed point. Then add every package that lists a member of that set in `TestImports` or `XTestImports`, one hop only; test edges are not followed further.
- A changed file maps to the package of the nearest directory `go list` knows. A changed embedded non-Go file maps to the package that embeds it. A package with only changed `_test.go` files runs alone.
- `go list` runs with the project's build tags, named in the check config.
- Tests that build the `gx` binary run whenever any `.go` file changes. They are known by name in a data list.
- Generated outputs (the wire type outputs, the config schemas) get no extra rule. The web types guard and `vitest related` cover them.
- Hub packages (`brief`, `server/wire`, `check`, `sound`, `skills`) make the median affected share 72 percent of packages in the gx repo, so the saving is mainly the lock and the e2e flows, not the Go test count. This is why dependency diet exists.

### Full fallback list

- Epic verify runs the full suite when a changed file is on the fallback list. The list adds up from two sources: gx defaults per language and a check config field per project.
- Go defaults: `go.mod`, `go.sum`, the check config file and the script the test kind's `full` command runs. `testutil/` is not on the list.
- The fallback field uses the same glob style as the `always` entries with `files`.
- The check config also holds a map of globs to extra packages. A changed file matching a glob adds those packages to the affected set. gx ships no map. A file missing from the map waits for the daily run.
- Existing projects get the defaults the day the change turns on.

### The `--affected` mode

- `gx check --affected --since <ref>` adds dependents, the fallback list and the glob map to a `--since` run of the test kind. `--since` and the bare `gx check` stay files-only.
- A test kind gets an `affected` command beside `changed` and `full`. `changed` keeps its meaning. gx ships an `affected` default per language (Go: the import graph above; web: `vitest related`).
- No `affected` command and no language default, or a custom `changed` command with no `affected` command: the run uses `full`.
- A plain affected run takes no Check lock. A run that falls back to `full` takes it, as `--full` does. `--require-quiet` is accepted and acts only on a `full` run.
- Other kinds (format, lint, typecheck) keep their `--since` behaviour. `always` entries run in every non-full run.
- The run prints the picked packages and the fallback reason, if any.
- Mode flags `--affected`, `--staged` and `--full` exclude each other (usage error, exit 2). `--affected` without `--since` is a usage error.

### Verify toggle and the verify skill

- The affected toggle is a check config field in the repo and a field in `project.json`. `project.json` wins. Unset in both means `full`. A project with no gx file in its repo uses `project.json`.
- Only the `gx-verify-epic` skill reads the toggle. With `full` it runs `gx check --full --require-quiet`. With `affected` it runs `gx check --affected --since main --require-quiet` in place of the full command. The skill keeps its current step order: it runs the flows and feature checks first (including the e2e flows named in the spec's Verification section), then the check command. The `--affected` flag never reads the toggle.
- An epic whose spec names no flows runs no e2e in verify. The daily run and CI run every flow, so a forgotten flow is found a day later.
- The toggle shows a one-line note recommending a daily run, only while the project has none. The note never blocks the toggle.
- Onboarding asks two separate questions: the toggle, and the daily run.
- The new config keys reach the settings page through the config registry, or are excluded with a reason, as the repo's rule for config keys requires.

### Affected set record

- An `--affected` run adds an `affected` block to its existing run record: the picked packages and the fallback reason with the file that caused it, or none. The record already holds scope, head, epic and ticket, and is kept 30 days.
- The block stores only the picked list. A package missing from it was skipped. E2E flows are not recorded: the verify skill runs them and writes them into the verify ticket's story lines.

### Shell and Cleanup Schedule kinds

- A Schedule has an action: Agent prompt (today's kind), Shell command or Cleanup. The web form gets an action picker. Existing Schedules are Agent prompt.
- The load gate applies to every Shell and Cleanup Schedule: from the set time the scheduler checks each minute and starts the run at the first check where the 1-minute load average is below 1.5 per core (the same rule as the check load limit). The wait window is the Late limit (2 hours by default). If load stays high to its end, the day is skipped with reason "load stayed high".
- A shell run starts no agent and uses no agent usage. gx stores a new shell run record beside the Schedule state (per machine) with status (waiting, running, passed, failed, skipped), start time, exit code and a link to the saved output. A shell run has no One-off ticket, so the One-off list and the Queue stay agent-only.
- Last runs shows shell run rows beside agent rows, from this machine only for shell rows. It keeps the newest 10 rows. Waiting is a new status, with the text "Waiting for load below 1.5 per core (now N)" updated each minute. It turns Running when load drops and Skipped when the Late limit ends.
- The "Last green" line sits beside the next-run line ("Next ...") of the Schedule's row on the Schedules list page, and is also shown on the Schedule's own page above Last runs. It shows the date and short trunk commit of the last green daily run with a link to that run's output, or "No green run yet". It is separate from the table because Last runs keeps only 10 rows and skipped days can push the green row out.
- The Schedule switch keeps its rule for every kind: a new Schedule is on only on the machine where it was created.
- A dedicated exit code of the daily run verb means "skipped". The scheduler shows it as a Skipped row with the verb's reason.

### Daily run verb

- The daily run is a Shell Schedule whose command is one new gx verb. The form has a "Full check" preset that fills it in. Onboarding creates this Schedule on a yes: every day at 02:00, Late limit 2 hours.
- The verb, in order:
  1. Reads the stored last green commit. If trunk's tip equals it, exits with the skip code and the reason "Trunk has not changed since the last green run (abc1234)."
  2. Makes a throwaway detached worktree at the trunk tip, installs the dependencies the test kind needs, and runs the full check there (taking the Check lock). It removes the worktree at the end, also on failure.
  3. On red, reruns only the failing tests once, files or updates the `test-health` ticket, and exits non-zero.
  4. On green, stores the tip as the last green commit (per machine, beside the Schedule state, with the run time and output link).
- A project has the daily run when its Schedule exists in the ticket store and this machine's switch is on. Either one off means no run. Existing projects have none until a Schedule is made.

### Several projects on one machine

- The scheduler starts a daily run only when no other daily run is running. It reads this from the shell run records. The Check lock stays as a second guard.
- A project that waits is not started. Each minute it repeats the load rule. The Late limit counts from the moment the slot is free for that project, not from its set time. The load gate still protects the working day.
- Order when several wait: longest without a green daily run first (a project with no green run goes first), then Schedule slug alphabetically.
- The unchanged-trunk skip is checked when the project's turn comes. A waiting project shows the Waiting row with "waiting for <project>'s daily run" and the live load.
- The Cleanup action does not use the slot. The Check lock orders it against a full run.

### Red run ticket

- On red, the verb reruns only the failing tests once. The ticket is labelled "flake" (passed on rerun) or "real failure" (failed again). A flake still gets a ticket.
- Dedupe key: the sorted list of failing test names. An open `test-health` ticket with the same key gets a "seen again" note with the new epics merged since the previous red run. A different set files a new ticket.
- When the test command names no failing tests, or the tool has no rerun, the run does not rerun. The label is "not rerun". The key is the failing kind plus the exit code. The ticket says the project's command does not name failing tests.
- Epics merged since the last green run are the epic records whose `merged_at` is after the commit time of the last green run's trunk commit. Epics with no `merged_at` (follow-ups) never appear.
- For each failing test's package, the verb reads the affected set records of those epics. An epic whose picked list left the package out is named "skipped this package". An epic with no record, or one that picked the package, is listed with no note. A last green run older than 30 days has no records, and the ticket says "no record".
- Ticket content: the failing tests with their first failure lines, the trunk commit, the epics (with notes), and a link to the shell run output. The first red run with no stored green commit says "no earlier green run" and lists no epics.
- The ticket goes to the project's `test-health` epic. A new helper beside the follow-up writer reuses its dedupe code and takes the epic as an argument, because the existing helper writes only to `follow-ups`. Its dedupe notes a repeat on an open draft carrying the key, and otherwise on the unbuilt ticket made from a closed follow-up with that key; the new helper keeps both rules for the `test-health` epic.

### Disk cleaner and Check lock

- The cleaner takes the Check lock exclusively after it holds the Go build gate, and holds it during `go clean -cache`. A full run that starts later queues behind the clean.
- The wait has no limit. Dispatch stays held while it waits. One `disk-clean` server notice goes out when the wait passes 30 minutes; no second one.
- Agent builds outside `gx check --full` stay covered by the existing gate and process scan.
- This closes follow-up `gx:follow-ups/1691`.

### Cleanup action

- Cleanup runs the "Clean now" path for every watched disk, one after the other, even when the disk is not low, with the Check lock wait above. It uses the same start rule as the daily run (set time, then low load inside the Late limit).
- The threshold cleaner is unchanged. The daily clean never marks it spent or armed.
- Last runs row: a shell run record, passed or failed. Its output holds one line per disk: bytes freed, free space now, any failed command. A disk with no cleanup command or with a clean already running gives a Skipped row with those reasons.
- Cleanup follows the per-machine Schedule switch. The daily-run level rule (Schedule exists and switch on) covers the full run only.

### Dependency diet

- A later Slice, after affected verify. Order: move `ui.Settings` to its own package; then quarantine the heavy symbols of `ralphloop/agent` (10 of 43) and `tickets/mockcheck` (2 of 19); then re-run the greedy search to decide `nativerunner` and `server/wire`.
- Do not split `brief`, `check`, `sound` or `skills` for this goal. Seven packages that use only `brief.LookPath` may get a cheap clean-up, which is not a split and is not required.
- Expected median affected share: 72 percent now, about 65 percent after the first step, about 60 percent with `nativerunner`. These come from a 20-epic sample and an uncompiled analysis.

### Terms to add

- The glossary gets entries for the Shell and Cleanup Schedule actions, the daily run, the last green commit and affected verify, and the Schedule and Scheduled run entries are widened so they no longer say a Schedule is only a prompt.

## Testing Decisions

- A good test checks external behaviour: the packages picked for a set of changed files, the exit code and output of a command, a stored record, a row on a page. It does not check which function picked them.
- Seams, each with its reason:
  - The `gx check` CLI (`--affected --since` against a fixture repo with a small module graph). It is the one place that holds selection, fallback, lock and output together, and the verify skill calls it.
  - The Schedule scheduler with a fake clock, a fake load reader and a fake command runner. It holds the load gate, Late limit, slot, Skipped and Waiting rows. It already has fake-clock tests.
  - The daily run verb against a fixture git repo with a fake full check (green, red with names, red with no names). It holds the trunk-unchanged skip, worktree life, last green record, rerun, label and ticket.
  - The disk cleaner with a held Check lock. It holds the wait, the notice and the dispatch hold; the existing cleaner tests hold the prior art.
  - The web Schedule page and onboarding in one Playwright flow, extending the existing schedules flow, because the action picker, the Last green line and the Waiting row need a real server round trip. Everything else on the page is covered by vitest and Go tests.
- Prior art: the fake-clock scheduler tests and the disk cleaner tests in the server packages, the `check` package tests with a fixture repo, the research probe scripts for the picked-set numbers, and the `schedules` fixture scenario of the e2e catalog.
- The affected-set numbers (about 1 to 1.6 s, a median of 72 percent) are measured in the research; tests check correctness on small fixture graphs, not those numbers.
- Test rules: follow the repo's test guidelines (no sleeps for readiness, per-test state, fake clocks).

## Verification

Affected command (stories 1 to 24, 31)
- Flows: none; the change has no web screen.
- CLI checks, in a fixture repo with a small module graph: `gx check --affected --since main` after changing a leaf package prints that package and its importers and exits 0; after changing a file that only a test imports it prints the importing package; after changing `go.mod` it prints a fallback reason and takes the Check lock; `gx check --affected` alone exits 2; `gx check --affected --full` exits 2; `gx check --affected --since main --require-quiet` exits 0 on a quiet machine and runs without a lock when no fallback applies.
- After a run, the last line of `<data>/check/<project>.jsonl` holds an `affected` block with the picked packages and, after a `go.mod` change, the fallback reason and file.
- New scenarios to write: a fixture module with a small import graph and a glob map entry, used by the checks above.

Verify skill and toggle (stories 25 to 30)
- Flows: the settings flows of the catalog for the toggle field and its note.
- CLI checks: with the toggle unset, the skill's command is `gx check --full --require-quiet`; with `project.json` set to `affected` it is `gx check --affected --since main --require-quiet`; `project.json` wins over the check config field.
- New flows to write: none beyond extending the settings flow to cover the note shown while no daily run exists.

Daily run (stories 32 to 43)
- Flows: the schedules flow of the catalog.
- CLI and server checks, on a fixture server with a fake clock, fake load and fake full check: at the set time with load above 1.5 per core a Waiting row shows; when load drops the row turns Running then Passed; with load high for the whole Late limit the row is Skipped with "Load stayed above 1.5 per core for the whole 2 h Late limit."; a second run on an unchanged trunk exits with the skip code and shows "Trunk has not changed since the last green run (abc1234)."; with two projects due, only one runs at a time and the one longest without a green run goes first; the worktree is gone after a run, also after a red one.
- New scenarios to write: a fixture project with a trunk repo, a fake full check and a fake load source.

Schedule kinds and page (stories 44 to 54)
- Flows: the schedules flow of the catalog (list, create, last runs).
- Checks: the form creates a Shell Schedule with the "Full check" preset and a Cleanup Schedule; shell rows appear in Last runs with status, exit code and output link; the One-off list and the Queue show no shell rows; the "Last green" line shows the date, short commit and link, or "No green run yet".
- New flows to write: extend the schedules flow with the action picker, a Waiting row, a Skipped row and the Last green line.

Red run ticket (stories 55 to 65)
- Flows: none.
- CLI checks, with `gx tickets show <test-health epic>` after each run: a red run whose failing test passes on rerun files a ticket labelled "flake"; one that fails again is "real failure"; a second red run with the same failing tests adds a "seen again" note and files no new ticket; a different set files a new ticket; an epic whose record left the failing package out shows "skipped this package"; a run with no failing names is labelled "not rerun"; a first red run says "no earlier green run".
- New scenarios to write: fixture epic records with `merged_at` and run records with `affected` blocks.

Disk cleaner and Cleanup action (stories 66 to 72)
- Flows: the disk flow of the catalog and the schedules flow.
- Checks: with the Check lock held by a fake full run, a clean does not start; after 30 minutes of fake time one `disk-clean` notice is sent and no second; when the lock frees, the clean runs and holds the lock; a Cleanup run shows one output line per disk, Skipped "no cleanup command" and Skipped "clean already running" where they apply; a threshold clean after a Cleanup run still triggers when the disk is low.
- New scenarios to write: a fixture with two disks, one without a cleanup command.

Dependency diet (stories 73 to 75)
- No user-visible behaviour change. Checks: `go list` reverse closure of the packages that no longer need the moved symbols shrinks (the median share drops as in the research), `gx check` passes on the moved code, and the greedy search re-run result is recorded for the `nativerunner` and `server/wire` decision.

## Out of Scope

- Machine overload from parallel agents (`gx:test-health/69`): scheduler work such as a load-aware claim gate or a test semaphore. Check what is left after this ships.
- Slow server shutdown during a disk clean (`gx:follow-ups/1600`): it stays its own follow-up.
- Runtime tracing of which files each test reads, to fill the glob map automatically. It is a possible later change; the daily run is where a recording could be made.
- A vector or similarity store for test selection. It is approximate and could skip a test that must run.
- A file-to-flow map for e2e. The spec names the flows.
- Splitting `brief`, `check`, `sound` or `skills`.
- Notices outside the Schedule page for daily run state (Queue, Stats).

## Further Notes

- The daily run, not epic verify, is the safety net for a test the affected choice skipped. It also catches a flow the spec forgot. The cost is that such a bug can sit on main for up to a day.
- Public practice backs this split: affected tests per change and a scheduled full run (Nx, Turborepo, Bazel). Changes to shared config or the lockfile fall back to the full suite. Large companies report that testing every impacted change does not scale, but do not say how they schedule full runs.
- The research behind the numbers is on two branches: `research/scheduled-full-test-runs-affected-go-packages` and `research/scheduled-full-test-runs-hub-package-split`. The numbers use 20 recent epics and the import graph at one commit.
- Several machines sharing one ticket store may each have the switch on. Each then runs the daily run and keeps its own last green commit; a machine that never switches it on never runs the full suite.
