## Problem Statement

Epic verify runs the whole test suite (`gx check --full --require-quiet`) for every epic. The suite keeps growing and is slow. A full run holds one machine-wide Check lock, so epics queue behind each other. A full run also loads the machine while agents work. Separately, the disk cleaner can run `go clean -cache` under a running full check and break it (follow-up `gx:follow-ups/1691`: "Go build cache was lost twice").

A person wants epic verify to be fast and the full suite to run once a day, when the machine is quiet, with a clear report when it goes red.

## Solution

Split the work in two.

- Epic verify runs only the affected tests: the changed packages, the packages that import them, and the e2e flows the epic's spec names. It falls back to the full suite when a shared file changes. Every test-kind run takes the Check lock shared, in every mode (plain, `--since`, `--affected`), so affected epic verifies do not queue behind each other. Only a full run takes it exclusive: a run that falls back to the full suite, a verify of a project whose toggle is `full`, the daily run and the disk cleaner. So epics stop queuing only for a project with the toggle at `affected` and no fallback; a project at the default `full` still queues as today. An exclusive waiter blocks new shared holders from joining, so it cannot starve.
- A daily full run, a Schedule with its own action ("Daily full check"), runs the whole suite on a clean copy of trunk. It starts at a set time, then waits until the machine load is low. A project may have several such Schedules.
- A red daily run reruns the failing tests once, then files a `test-health` ticket (or adds a note to the open one). The ticket names the epics merged since the last green run, and marks the ones whose epic verify skipped a failing test's package.
- The disk cleaner waits for the Check lock (exclusive) before a cleanup command that runs `go clean -cache`, so that clean never runs under any test run. Agent dispatch is held for the clean as a whole, not during the wait.
- A Schedule gets four actions: Agent prompt, Shell command, Cleanup (a daily disk clean) and Daily full check.
- A later Slice ("dependency diet") moves a few heavy symbols out of hub packages so the affected set shrinks. Further hub work waits for a later Design.

Everything applies to every gx project with a full test check, not only the gx repo. A project opts in to affected verify with a toggle. A project opts in to the daily run by having its Schedule.

## User Stories

Affected verify
1. As a person who merges epics, I want epic verify to run only the tests affected by the epic, so that verify is fast.
2. As a person who merges epics, I want every test-kind run (plain, `--since` and `--affected`) to take the Check lock shared, so that, with the toggle at `affected` and no fallback, epics no longer queue behind each other, and the disk cleaner cannot clean the Go cache under any of them.
2a. As a person who merges epics, I want an exclusive waiter (a fallback run, the daily run, the cleaner) to block new shared holders while it waits, so that a steady stream of epic verifies cannot starve it.
3. As a person who merges epics, I want the affected Go packages to include the packages that import a changed package, so that a break in a dependent is caught before merge.
4. As a person who merges epics, I want a package whose test code imports a changed package to run (one hop only), so that tests that compile the changed code run.
5. As a person who merges epics, I want a changed embedded file (a skill text, a web build file) to pick the package that embeds it, so that tests of embedded content run.
6. As a project owner, I want `go.mod`, `go.sum`, the check config file and the script the `full` command runs to make epic verify run the full suite, so that a change to shared build input is never tested by a subset.
7. As a project owner, I want to add my own fallback globs in the check config, so that my project's shared files also trigger a full run.
8. As a project owner, I want a check config map from globs to extra packages, so that a file the import graph cannot see (a doc a test reads) picks the tests that read it. The out-of-package reads of the project live in this map, not in gx code.
9. As a project owner, I want `testutil/` treated as ordinary packages, so that its dependents come from the import graph and not from a blanket full run.
10. As a project owner, I want a list in the check config of the tests that build the binary, so that they run whenever any Go file changes, and a wrong list is a config fix, not a gx release.
11. As a project owner, I want the picked packages to use the project's build tags, so that tag-hidden files are in the graph.
12. As a person running checks, I want `gx check --affected --since <ref>` to add dependents to a `--since` run, so that I can run the same selection by hand.
13. As a person running checks, I want `--affected` without `--since` to be a usage error, so that no guess of the base ref happens.
14. As a person running checks, I want `--affected`, `--staged` and `--full` to exclude each other, so that the mode is never ambiguous.
15. As a ticket agent, I want a plain `gx check` and `gx check --since` to stay files-only, so that ticket checks stay as fast as today.
16. As a project owner, I want an `affected` command in the check config next to `changed` and `full`, so that my project can define its own affected run.
17. As a project owner, I want a project with no `affected` command and no default for its language to fall back to `full`, so that nothing is silently skipped.
18. As a project owner, I want a project with a custom `changed` command and no `affected` command to fall back to `full` under `--affected`, so that a command that cannot see dependents is never trusted to.
19. As a person running checks, I want a run that falls back to `full` to take the Check lock exclusive like `--full`, so that two full runs never overlap and it waits for the test-kind runs that hold the lock shared.
20. As a person running checks, I want `--require-quiet` accepted with `--affected` and acting only when the run falls back to `full`, so that the skill passes one command line either way.
21. As a person running checks, I want the run to print the picked packages and the fallback reason, so that I can see why it ran what it ran.
22. As a project owner, I want the web test kind to use `vitest related` under `--affected`, so that web tests are scoped too.
23. As a project owner, I want format, lint and typecheck to keep their `--since` behaviour under `--affected`, so that only the test kind changes.
24. As a project owner, I want existing `always` entries to keep running in epic verify, so that guard tests are not dropped.
25. As a person who merges epics, I want epic verify to run the e2e flows the epic's spec names, so that UI flows an epic changed are exercised.
26. As a person who merges epics, I want an epic whose spec lists no flows to run no e2e in verify, so that verify stays fast; the daily run and CI run every flow.
27. As a project owner, I want an affected verify toggle (a check config field and a `project.json` field, `project.json` winning, default `full`), so that I decide when a project moves to affected verify.
28. As a project owner, I want the toggle to show a note recommending a daily run while the project has no Daily full check Schedule at all, so that I do not turn it on without the safety net.
29. As a project owner, I want onboarding to ask about the affected toggle and the daily run as two separate questions, so that I can choose each.
30. As a person who merges epics, I want the verify skill to run the old full command when the toggle is `full`, so that existing projects change nothing.
31. As a person reviewing a red daily run, I want epic verify to record its affected set (picked packages, fallback reason and file) in the run record, so that a skipped package can be traced.

Daily full run
32. As a project owner, I want one daily full run on a clean copy of trunk, so that the full suite still runs often without blocking epics.
33. As a project owner, I want the daily run to test a throwaway worktree at the trunk tip, so that my own checkout and its edits never affect the result.
33a. As a project owner, I want the daily run worktree to run the project's check config `setup` commands before the tests, and to run nothing extra when the project has none, so that the tests have their dependencies without a gx guess.
34. As a project owner, I want the worktree removed after the run, also after a red, timed-out or interrupted one, so that disks do not fill.
35. As a person with a busy machine, I want the daily run to start at a set time and then wait for load below 1.5 per core (checked each minute), so that it never starts on a loaded machine.
36. As a person with a busy machine, I want the day skipped, with the reason logged, when load stays high for the whole Late limit, so that the run never starts anyway.
37. As a project owner, I want the day skipped when trunk has not changed since the last green run of the same Schedule, so that no run repeats a green result.
38. As a person with several projects or several Daily full check Schedules, I want daily runs on one machine to go one at a time through a scheduler slot that each Schedule claims for itself, so that they never overload the machine together.
39. As a person with several projects, I want waiting for the slot never to skip a project, because the Late limit counts from when the slot is free, so that a long run before it costs nothing.
40. As a person with several projects, I want the Schedule longest without a green run to go first (ties by Schedule slug), so that no Schedule starves.
41. As a person with several projects, I want a Schedule whose trunk is unchanged since its own last green run never to hold the slot, so that others start sooner.
42. As a person with several machines, I want the daily run to follow the Schedule switch of each machine, so that I choose which machine runs it.
43. As a project owner, I want a Daily full check Schedule to run only when it exists and this machine's switch is on, so that no new setting is needed.
43a. As a project owner, I want to have several Daily full check Schedules in one project (for example one at night and one at noon), each with its own "Last green" line and last green commit, so that I can run the suite at more than one time. Two Schedules of one project share the project's Check lock, so the second waits for the first.

Schedule kinds and page
44. As a person creating a Schedule in the web UI, I want an action picker with Agent prompt, Shell command, Cleanup and Daily full check, so that one place holds all scheduled work.
45. As a person creating a Schedule, I want the Daily full check action to have a fixed command that I do not type, with the form showing the action name and a fixed text, so that gx always knows which Schedule is a daily run.
46. As a person onboarding a project, I want a yes answer to create a Daily full check Schedule (every day at 02:00, Late limit 2 hours) when the project has none, and to create nothing new when one exists, so that setup is one step and never doubles.
47. As a person using Shell, Cleanup and Daily full check Schedules, I want all three to wait for low load inside the Late limit, so that none starts on a loaded machine.
48. As a person reading the Schedule page, I want a shell run to appear in Last runs with a status (waiting, running, passed, failed, skipped, interrupted), start time, exit code and a link to its output, so that I can see what ran.
48a. As a person who restarts the server, I want a run left at "running" or "waiting" marked "interrupted" when the server starts, a shell run stopped after a per-Schedule time limit (6 hours by default, counting only the run time after the run holds its locks), and a Shell command run in the project root with the server's environment, so that a crash never blocks the daily run slot and a hung command ends.
48b. As a person who owns the test suite, I want a daily run that the limit stops, or that a restart kills, to have its child process killed, its worktree removed and a `test-health` ticket that says "timed out" or "interrupted", so that a daily run that always times out never fails silently.
49. As a person reading the Schedule page, I want shell runs to stay out of the One-off list and the Queue, so that those stay agent-only.
50. As a person reading the Schedule page, I want a "Last green" line for each Daily full check Schedule with the date, short trunk commit and output link, or "No green run yet", so that I see the last good state even after many skipped days.
51. As a person reading the Schedule page, I want a Waiting row with the live load ("Waiting for load below 1.5 per core (now N)"), so that I know why the run has not started.
52. As a person reading the Schedule page, I want a row waiting for the slot to read "waiting for <project>'s daily run", so that I know what it waits for.
53. As a person reading the Schedule page, I want skip texts that name the load limit for the whole Late limit ("Load stayed above 1.5 per core for the whole 2 h Late limit.") or the unchanged trunk commit ("Trunk has not changed since the last green run (abc1234)."), so that I understand each skip.
54. As a person who uses the web UI, I want everything about the daily run on the Schedule page and in the web onboarding, so that no step sends me to the TUI.

Red run ticket
55. As a person who owns the test suite, I want a red daily run to rerun only the failing tests once, so that a flake is told apart from a real failure.
56. As a person who owns the test suite, I want a `test-health` ticket labelled "flake" (passed on rerun) or "real failure" (failed again), so that I know how to treat it.
57. As a person who owns the test suite, I want a ticket for a flake too, because a pass on rerun is still a failure, so that flakes are tracked.
58. As a person who owns the test suite, I want a run of the same Schedule with the same failing tests as an open ticket to add a "seen again" note with the epics merged since the previous red run (by its stored time), not a second ticket, so that one cause has one ticket.
59. As a person who owns the test suite, I want a different set of failing tests to file a new ticket, so that causes stay apart.
60. As a person who owns the test suite, I want the ticket to name the epics merged since the last green run, so that I know where to look.
61. As a person who owns the test suite, I want an epic whose verify skipped a failing test's package marked "skipped this package", so that I see where the affected selection missed.
61a. As a person who owns the test suite, I want a failing vitest or Playwright test to count as in the "package" that is its test file's folder, so that the "skipped this package" note works for web tests too.
62. As a person who owns the test suite, I want an epic with no matching run record, or one that picked the package, listed without a "skipped" note, and the ticket to say "no record" when the last green run is over 30 days old, so that the ticket stays honest.
63. As a person who owns the test suite, I want the first red run with no earlier green run to say "no earlier green run" and list no epics, so that nothing is invented.
64. As a person who owns the test suite, I want the ticket to hold the failing tests with their first failure lines, the trunk commit and a link to the saved output, so that I can start without digging.
65. As a person who owns the test suite, I want a red run whose command names no failing tests (or whose tool cannot rerun) to be labelled "not rerun", keyed by the failing kind plus the exit code, and to say the project's command does not name failing tests, so that such projects still get a ticket.

Disk cleaner and cleanup action
66. As a person with a busy machine, I want a cleanup command that runs `go clean -cache` to wait for the Check lock (exclusive) and hold it during the clean, so that the clean never runs under any test run (plain, `--since`, `--affected` or full) and a test run never starts under a clean. Cleanup commands that do not run `go clean -cache` run at once.
66a. As a person with a busy machine, I want the cleaner to take the Check lock first and the Go build gate second, so that a full run that holds the lock can still run its Go builds while the cleaner waits.
67. As a person with a busy machine, I want the wait for the Check lock to have no limit, agent dispatch to be held for the clean as a whole (not during the wait), and a Cleanup Schedule's wait to be outside any run time limit, so that a hung full check never stops every agent and a Cleanup run is never failed for waiting. During a long wait agents keep starting, and a low disk can keep filling: the 30 minute notice is how the person learns of it.
68. As a person with a busy machine, I want one `disk-clean` notice after 30 minutes of waiting, so that a long wait is visible without noise.
69. As a person who wants a tidy disk, I want a Cleanup Schedule action that cleans every watched disk one after the other, even when the disk is not low, so that I can clean daily.
70. As a person who wants a tidy disk, I want the threshold cleaner unchanged and never marked spent or armed by the daily clean, so that a low disk still triggers its own clean.
71. As a person reading the Schedule page, I want a Cleanup row to show passed or failed with one output line per disk (bytes freed, free space now, any failed command), so that I see the result.
72. As a person reading the Schedule page, I want a disk with no cleanup command to show Skipped with "no cleanup command" and a disk with a clean already running "clean already running", so that neither looks like a failure.

Dependency diet
73. As a person who merges epics, I want `ui.Settings` moved to its own package, so that `ui` itself no longer imports `config` or `ralphloop/agent`.
74. As a person who merges epics, I want these symbols moved out of their packages: from `ralphloop/agent` `AgentArgs`, `CodexJudgeArgs`, `JudgeArgs`, `LaunchSkill`, `ResolveJudge`, `ResolveTier`, `SkillPrompt`, `claudeGuardSettings`, `judgeTools` and `loopDisallowedTools` (they import `agentrunner`, `config`, `harness`, `server/wire/judges`, `tickets` and `tickets/schema`); from `tickets/mockcheck` `Misses` and `mockPath` (they import `config` and `tickets/schema`), so that `ralphloop/agent` and `tickets/mockcheck` no longer import those packages.
75. As a person who merges epics, I want each diet step to leave the repo building and its checks green, so that the moves are safe.

## Implementation Decisions

### Scope

- The change covers every gx project with a full test check. The gx repo is the first user.
- The work ships as Slices in this order: affected verify (selection, fallback, command, toggle, record); the Shell and Daily full check Schedule actions with the daily run; the red-run ticket; the cleaner and Cleanup action; and last, dependency diet, which is independent and ships after affected verify.

### Affected package selection

- For Go, the affected set comes from one `go list -json` call over all packages (about 1 to 1.6 s on the gx repo with a warm cache). It lists `Imports`, `TestImports`, `XTestImports` and the embed file lists.
- Walk reverse `Imports` edges from the changed packages to a fixed point. Then add every package that lists a member of that set in `TestImports` or `XTestImports`, one hop only; test edges are not followed further.
- A changed file maps to the package of the nearest directory `go list` knows. A changed embedded non-Go file maps to the package that embeds it. A package with only changed `_test.go` files runs alone.
- `go list` runs with the project's build tags, named in the check config.
- Tests that build the project's binary run whenever any `.go` file changes. The check config holds the list of those tests (a field next to the fallback list). gx ships no list, so a wrong list is a config fix. The gx repo fills in its own list.
- Generated outputs (the wire type outputs, the config schemas) get no extra rule. The web types guard and `vitest related` cover them.
- A few hub packages are imported by most packages, so an affected set is large for many epics and the saving is mainly the lock and the e2e flows, not the Go test count. This is why dependency diet exists.

### Full fallback list

- Epic verify runs the full suite when a changed file is on the fallback list. The list adds up from two sources: gx defaults per language and a check config field per project.
- Go defaults: `go.mod`, `go.sum`, the check config file and the script the test kind's `full` command runs. `testutil/` is not on the list.
- The fallback field uses the same glob style as the `always` entries with `files`.
- The check config also holds a map of globs to extra packages. A changed file matching a glob adds those packages to the affected set. gx ships no map. The files that tests read outside their package are listed here, in the project's config, and a missing entry is a config fix. A file missing from the map waits for the daily run.
- Existing projects get the defaults the day the change turns on.

### The `--affected` mode

- `gx check --affected --since <ref>` adds dependents, the fallback list and the glob map to a `--since` run of the test kind. `--since` and the bare `gx check` stay files-only.
- A test kind gets an `affected` command beside `changed` and `full`. `changed` keeps its meaning. gx ships an `affected` default per language (Go: the import graph above; web: `vitest related`).
- No `affected` command and no language default, or a custom `changed` command with no `affected` command: the run uses `full`.
- Every test-kind run takes the Check lock shared, in every mode (plain, `--since`, `--affected`). Shared holders never block each other, so affected epic verifies do not queue. A run that falls back to `full` takes it exclusive, as `--full` does, and waits for the shared holders. The cleaner also takes it exclusive.
- Intent lock: a second small lock keeps an exclusive waiter from starving. An exclusive waiter (a fallback run, a `--full` run, the daily run, the cleaner) takes the intent lock and holds it while it waits for the Check lock. A new shared holder takes the intent lock briefly first, so it queues behind the waiter and joins the shared holders only after the waiter has run. Shared holders already running are not stopped. A project at toggle `full` still has epic verifies that queue, because each takes the lock exclusive.
- `--require-quiet` is accepted and acts only on a `full` run.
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

- A Schedule has a stored action: Agent prompt (today's kind), Shell command, Cleanup or Daily full check. The web form gets an action picker with these four. Existing Schedules are Agent prompt. Daily full check has a fixed command, not typed: the form shows the action name and a fixed text, and the verb's name is the implementer's choice. gx tells the daily run apart from every other Schedule by this stored action, never by command text.
- The stored action raises the Schedule file `version`. An older gx that reads a Schedule with an action it does not know skips that Schedule (no run, no agent started with a shell command as its prompt). A project may have several Daily full check Schedules; neither the form nor onboarding limits them.
- The load gate applies to every Shell, Cleanup and Daily full check Schedule: from the set time the scheduler checks each minute and starts the run at the first check where the 1-minute load average is below 1.5 per core (the same rule as the check load limit). The wait window is the Late limit (2 hours by default). If load stays high to its end, the day is skipped with reason "load stayed high".
- A shell run starts no agent and uses no agent usage. gx stores a new shell run record beside the Schedule state (per machine) with status (waiting, running, passed, failed, skipped, interrupted), start time, exit code and a link to the saved output. A shell run has no One-off ticket, so the One-off list and the Queue stay agent-only.
- Shell run lifecycle: when the server starts, every record left at "running" or "waiting" is marked "interrupted", so a crash never blocks the daily run slot or leaves a stale Waiting row. A shell run has a time limit, a field of the Schedule (6 hours by default). It counts only the run time after the run holds its locks: the wait for the load gate, the slot and the Check lock is outside it, so a Cleanup run that waits behind a long full run is not failed for waiting. After the limit the run is stopped (its child process killed) and marked failed. A Shell command runs in the project root with the server's environment.
- When the limit stops a Daily full check run, or a server restart kills it, the verb's child process is killed, the worktree is removed and a `test-health` ticket says "timed out" or "interrupted". The spec does not claim that a full run fits in the default limit: a project sets a larger limit on its Schedule.
- Last runs shows shell run rows beside agent rows, from this machine only for shell rows. It keeps the newest 10 rows. Waiting is a new status, with the text "Waiting for load below 1.5 per core (now N)" updated each minute. It turns Running when load drops and Skipped when the Late limit ends.
- The "Last green" line sits beside the next-run line ("Next ...") of the Schedule's row on the Schedules list page, and is also shown on the Schedule's own page above Last runs. Each Daily full check Schedule has its own. It shows the date and short trunk commit of that Schedule's last green run with a link to that run's output, or "No green run yet". It is separate from the table because Last runs keeps only 10 rows and skipped days can push the green row out.
- The Schedule switch keeps its rule for every kind: a new Schedule is on only on the machine where it was created.
- A dedicated exit code of the Daily full check command means "skipped". Only the Daily full check action reads it: the scheduler shows it as a Skipped row with the command's reason. For a Shell command every exit code is plain: 0 passed, any other failed.

### Daily full check action

- The daily run is a Schedule whose stored action is Daily full check. Its command is fixed: one new gx verb that the scheduler runs. The Person types no command. Onboarding creates this Schedule on a yes when the project has none: every day at 02:00, Late limit 2 hours. When the project already has one, a yes creates nothing.
- A project may have several Daily full check Schedules. Each keeps its own last green commit, last red time and "Last green" line, per machine beside its Schedule state. Two Schedules of one project share the project's Check lock, so the second waits for the first.
- The verb, in order:
  1. Reads the stored last green commit of its own Schedule. If trunk's tip equals it, exits with the skip code and the reason "Trunk has not changed since the last green run (abc1234)."
  2. Makes a throwaway detached worktree at the trunk tip, runs the project's check config `setup` commands there (none when the project has none), and runs the full check there (taking the Check lock exclusive). It removes the worktree at the end, also on failure, on a timeout and on an interrupt.
  3. On red, reruns only the failing tests once, files or updates the `test-health` ticket, and exits non-zero.
  4. On green, stores the tip as the last green commit (per machine, beside the Schedule state, with the run time and output link).
  5. On red, also stores the time of this red run, per machine beside the Schedule state, for the "seen again" note.
- A Daily full check Schedule runs when it exists in the ticket store and this machine's switch is on. Either one off means no run. A project has the daily run, for the toggle note, when it has at least one Daily full check Schedule. Existing projects have none until a Schedule is made.

### Several projects and Schedules on one machine

- The scheduler starts a daily run only when no other Daily full check run (of any project or Schedule) is running. It reads this from the shell run records of that action. The Check lock stays as a second guard, and orders two Schedules of one project.
- A Schedule that waits is not started. Each minute it repeats the load rule. The Late limit counts from the moment the slot is free for that Schedule, not from its set time. The load gate still protects the working day.
- Order when several wait: the Schedule longest without a green run of its own first (a Schedule with no green run goes first), then Schedule slug alphabetically.
- The unchanged-trunk skip uses the commit of the Schedule's own last green run, and is checked when the Schedule's turn comes. A waiting Schedule shows the Waiting row with "waiting for <project>'s daily run" (naming the Schedule when the project has several) and the live load.
- The Cleanup action does not use the slot. The Check lock orders it against a full run.

### Red run ticket

- On red, the verb reruns only the failing tests once. The ticket is labelled "flake" (passed on rerun) or "real failure" (failed again). A flake still gets a ticket.
- Dedupe key: the Schedule plus the sorted list of failing test names, so that each Schedule's "epics since last green" stays its own. An open `test-health` ticket with the same key gets a "seen again" note with the epics merged since the stored time of the previous red run. A different set files a new ticket.
- When the test command names no failing tests, or the tool has no rerun, the run does not rerun. The label is "not rerun". The key is the Schedule plus the failing kind plus the exit code. The ticket says the project's command does not name failing tests.
- A run stopped by the time limit or killed by a restart files or updates a `test-health` ticket that says "timed out" or "interrupted", keyed by the Schedule and that word, with no failing tests listed and the epics merged since the last green run.
- Epics merged since the last green run are the epic records whose `merged_at` is after the commit time of the last green run's trunk commit. Epics with no `merged_at` (follow-ups) never appear.
- For each failing test's package (for a Go test its Go package; for a vitest or Playwright test the folder of its test file), the verb reads the affected set records of those epics. An epic can have several `--affected` records (one per verify attempt, from several machines): the newest one of that epic before its `merged_at` counts. An epic whose picked list left the package out is named "skipped this package". An epic with no record, or one that picked the package, is listed with no note. A last green run older than 30 days has no records, and the ticket says "no record".
- Ticket content: the failing tests with their first failure lines, the trunk commit, the epics (with notes), and a link to the shell run output. The first red run with no stored green commit says "no earlier green run" and lists no epics.
- The ticket goes to the project's `test-health` epic. A new helper beside the follow-up writer reuses its dedupe code and takes the epic as an argument, because the existing helper writes only to `follow-ups`. Its dedupe notes a repeat on an open draft carrying the key, and otherwise on the unbuilt ticket made from a closed follow-up with that key; the new helper keeps both rules for the `test-health` epic.

### Disk cleaner and Check lock

- Lock order: the cleaner takes the intent lock, then the Check lock (exclusive), then the Go build gate (`gx-gocache.lock`), and holds the Check lock and the gate during the cleanup command that runs `go clean -cache`. Every Go run of `gx brief` takes the gate shared and blocks while the cleaner holds it, so a cleaner that held the gate while it waited for the Check lock would deadlock a full run that holds the lock. The order is always Check lock, then gate. A test run of any mode that starts later queues behind the clean.
- Only a cleanup command that runs `go clean -cache` waits for the Check lock. Other cleanup commands run at once. Agent dispatch is held for the clean as a whole (as the existing clean holds it), not during the wait for the lock.
- The wait for the Check lock has no limit. During an unlimited wait agents keep starting, and a low disk can keep filling, because dispatch is not held. This is a known risk; one `disk-clean` server notice goes out when the wait passes 30 minutes (no second one) and is how the person learns of it. The 6 hour run limit does not cover this wait.
- Agent builds outside `gx check` stay covered by the existing gate and process scan.
- Because every test-kind run holds the lock shared for its whole run, the cleaner cannot clean the Go cache between a test run's `go` calls. This closes follow-up `gx:follow-ups/1691`.

### Cleanup action

- Cleanup runs the "Clean now" path for every watched disk, one after the other, even when the disk is not low, with the Check lock wait above. It uses the same start rule as the daily run (set time, then low load inside the Late limit).
- The threshold cleaner is unchanged. The daily clean never marks it spent or armed.
- Last runs row: a shell run record, passed or failed. Its output holds one line per disk: bytes freed, free space now, any failed command. A disk with no cleanup command or with a clean already running gives a Skipped row with those reasons.
- Cleanup follows the per-machine Schedule switch. The daily-run level rule (a Daily full check Schedule exists and switch on) covers the full run only.

### Dependency diet

- A later Slice, after affected verify. It decides only these steps, in this order: move `ui.Settings` to its own package; then quarantine the heavy symbols of `ralphloop/agent` and of `tickets/mockcheck`. The symbols and the packages they import are listed in story 74.
- `ui` itself imports `config` and `ralphloop/agent` only for `Settings` (`ui/settings.go`), so after the move `ui` imports neither. This spec makes no claim about other `ui/*` packages.
- The `nativerunner` and `server/wire` decisions, any `brief.LookPath` clean-up and splits of `brief`, `check`, `sound` or `skills` wait for a later Design that re-runs the research probes. This spec fixes no target share of the affected set.

### Terms to add

- The glossary gets entries for the Shell, Cleanup and Daily full check Schedule actions, the daily run, the shared and exclusive Check lock, the last green commit and affected verify, and the Schedule and Scheduled run entries are widened so they no longer say a Schedule is only a prompt.

## Testing Decisions

- A good test checks external behaviour: the packages picked for a set of changed files, the exit code and output of a command, a stored record, a row on a page. It does not check which function picked them.
- Seams, each with its reason:
  - The `gx check` CLI (`--affected --since` against a fixture repo with a small module graph). It is the one place that holds selection, fallback, lock and output together, and the verify skill calls it.
  - The Schedule scheduler with a fake clock, a fake load reader and a fake command runner. It holds the load gate, Late limit, slot, Skipped, Waiting and interrupted rows, the per-Schedule run time limit (counted from the moment the run holds its locks) and the restart sweep of running and waiting records. It already has fake-clock tests.
  - The daily run verb against a fixture git repo with a fake full check (green, red with names, red with no names). It holds the trunk-unchanged skip, worktree life (also on timeout and interrupt), last green record per Schedule, rerun, label and ticket.
  - The disk cleaner with a held Check lock (shared and exclusive). It holds the wait, the lock order (intent lock, Check lock, gate), the notice and the dispatch hold; the existing cleaner tests hold the prior art. One test starts a second Go build (a fake run through `gx brief`) while the cleaner waits for the Check lock, and checks that the build is not blocked.
  - The web Schedule page and onboarding in one Playwright flow, extending the existing schedules flow, because the action picker, the Last green line and the Waiting row need a real server round trip. Everything else on the page is covered by vitest and Go tests.
- Prior art: the fake-clock scheduler tests and the disk cleaner tests in the server packages, the `check` package tests with a fixture repo, the research probe scripts for the picked-set numbers, and the `schedules` fixture scenario of the e2e catalog.
- The `go list` time (about 1 to 1.6 s) is measured in the research; tests check correctness on small fixture graphs, not research numbers.
- Test rules: follow the repo's test guidelines (no sleeps for readiness, per-test state, fake clocks).

## Verification

Affected command (stories 1 to 24, 31, including 2a)
- Flows: none; the change has no web screen.
- CLI checks, in a fixture repo with a small module graph, with a fake load reader (never the real machine load):
  - Story 1, 3: `gx check --affected --since main` after changing a leaf package prints that package and its importers and exits 0.
  - Story 4: after changing a file that only a test imports it prints the importing package.
  - Story 5: after changing a file embedded by a package it prints that package.
  - Story 6, 19: after changing `go.mod` it prints a fallback reason and takes the Check lock exclusive.
  - Story 7: after changing a file that matches a check config fallback glob it prints that fallback reason.
  - Story 8: after changing a file that matches the glob map it prints the mapped extra packages.
  - Story 9: after changing a file under `testutil/` it prints the packages that import it, with no fallback reason.
  - Story 10: after changing any `.go` file it prints the tests listed in the check config as binary-building.
  - Story 11: a file behind a build tag named in the check config is in the graph; without the tag it is not.
  - Story 12, 13: `gx check --affected` alone exits 2.
  - Story 14: `gx check --affected --full` and `gx check --affected --staged` exit 2.
  - Story 15: `gx check` and `gx check --since main` print only the changed packages and no dependents.
  - Story 16: a test kind with an `affected` command in the check config runs that command.
  - Story 17: a test kind with no `affected` command and no language default runs its `full` command and takes the lock exclusive.
  - Story 18: a test kind with a custom `changed` command and no `affected` command runs `full`.
  - Story 2: a plain `gx check`, a `gx check --since main` and a `gx check --affected --since main` (no fallback) each take the Check lock shared: two of them at once both proceed, and a run that holds the lock exclusive makes each wait. With a project at toggle `full`, two verifies queue.
  - Story 2a: with a fake long shared holder and an exclusive waiter (a fallback run), a new plain, `--since` or `--affected` run started after the waiter waits behind it instead of joining the shared holders; the waiter starts as soon as the first holder ends.
  - Story 20: with the fake load reader high, `gx check --affected --since main --require-quiet` with no fallback runs; with a fallback (after a `go.mod` change) it is refused with exit 2. With the fake load reader low, both run.
  - Story 21: the run prints the picked packages and the fallback reason.
  - Story 22: with a web test kind, the picked files run through `vitest related`.
  - Story 23: format, lint and typecheck of an `--affected` run select the same files as a `--since` run.
  - Story 24: an `always` entry runs in an `--affected` run.
  - Story 31: after a run, the last line of `<data>/check/<project>.jsonl` holds an `affected` block with the picked packages and, after a `go.mod` change, the fallback reason and file.
- New scenarios to write: a fixture module with a small import graph, an embed, a build-tagged file, a glob map entry, a fallback glob, a binary-building test entry and a `testutil/` package, used by the checks above; a fake load reader for `gx check`.

Verify skill and toggle (stories 25 to 30)
- Flows: the settings flows of the catalog for the toggle field and its note.
- Story 27, 30: with the toggle unset, the skill's command is `gx check --full --require-quiet`; with `project.json` set to `affected` it is `gx check --affected --since main --require-quiet`; `project.json` wins over the check config field.
- Story 25: with a spec whose Verification names two flows, the skill runs those two flows before the check command.
- Story 26: with a spec that names no flows, the skill runs no e2e flow.
- Story 28: the settings flow shows the note while no Daily full check Schedule exists, and not after one exists.
- Story 29: the onboarding flow asks the toggle and the daily run as two separate questions, and each can be answered on its own.
- New flows to write: extend the settings flow to cover the note, and the onboarding flow to cover the two questions.

Daily run (stories 32 to 43, including 33a, 43a)
- Flows: the schedules flow of the catalog.
- CLI and server checks, on a fixture server with a fake clock, fake load and fake full check:
  - Story 32, 33: the daily run tests a throwaway worktree at the trunk tip, not the checkout with edits.
  - Story 33a: the worktree runs the check config `setup` commands before the tests; with no `setup` commands nothing extra runs.
  - Story 34: the worktree is gone after a run, also after a red, a timed-out and an interrupted one.
  - Story 35: at the set time with load above 1.5 per core a Waiting row shows; when load drops the row turns Running then Passed.
  - Story 36: with load high for the whole Late limit the row is Skipped with "Load stayed above 1.5 per core for the whole 2 h Late limit."
  - Story 37: a second run of a Schedule on an unchanged trunk exits with the skip code and shows "Trunk has not changed since the last green run (abc1234)", where abc1234 is the commit of that Schedule's own last green run; a second Schedule of the same project with a different last green commit does run.
  - Story 38, 40: with two Schedules due (of two projects, and of one project), only one runs at a time and the one longest without a green run of its own goes first (a tie goes to the slug). A running Shell command or Cleanup run does not hold the slot.
  - Story 39: a Schedule that waited 3 hours for the slot is not skipped: its Late limit counts from the moment the slot is free.
  - Story 41: a Schedule with an unchanged trunk takes the slot for no time, and the next Schedule starts at once.
  - Story 42, 43: with this machine's switch off, or with no Daily full check Schedule, no run starts.
  - Story 43a: two Daily full check Schedules in one project can both be created and each keeps its own last green commit; they run one after the other.
- New scenarios to write: a fixture project with a trunk repo, a `setup` command, a fake full check and a fake load source.

Schedule actions and page (stories 44 to 54, including 48a, 48b)
- Flows: the schedules flow of the catalog (list, create, last runs), and the onboarding flow.
- Checks:
  - Story 44, 45: the form's action picker lists Agent prompt, Shell command, Cleanup and Daily full check; choosing Daily full check shows the action name and a fixed text and no command field; the saved Schedule file holds the stored action (the check asserts the stored action, not the text). The Schedule file `version` is raised, and an older reader (a fake reader of the old version) skips a Schedule with an unknown action and starts no agent.
  - Story 46: answering yes in onboarding creates a Daily full check Schedule every day at 02:00 with a 2 hour Late limit when the project has none, and creates nothing when it has one. The form does not refuse a second Daily full check Schedule in a project (story 43a).
  - Story 47: a Cleanup, a Shell and a Daily full check Schedule each show a Waiting row under high fake load and start when it drops.
  - Story 48: shell rows appear in Last runs with status, exit code and output link.
  - Story 48a: a record left at "running" or at "waiting" is "interrupted" after a server restart, and the daily run slot is free; a fake shell run whose run time (counted from the moment it holds its locks) passes the Schedule's limit is stopped and failed, and a Schedule with a larger limit is not; a Cleanup run that waits 7 fake hours for the Check lock is not failed for waiting; a Shell command prints its working directory (the project root) and an environment variable the server has; a Shell command that exits with the daily skip code shows Failed, not Skipped.
  - Story 48b: a fake daily run stopped at the limit, and one killed by a restart, leave no child process and no worktree, and a `test-health` ticket says "timed out" or "interrupted".
  - Story 49: the One-off list and the Queue show no shell rows.
  - Story 50: each Daily full check Schedule shows its own "Last green" line with the date, short commit and link, or "No green run yet".
  - Story 51, 53: the Waiting row reads "Waiting for load below 1.5 per core (now N)" and the two skip texts match the story.
  - Story 52: a row waiting for the slot reads "waiting for <project>'s daily run".
  - Story 54: every step above is done in the web UI with no link to the TUI.
- New flows to write: extend the schedules flow with the action picker, a Waiting row, a Skipped row and the Last green line; extend the onboarding flow with the daily run question that creates the Schedule.

Red run ticket (stories 55 to 65, including 61a)
- Flows: none.
- CLI checks, with `gx tickets show <test-health epic>` after each run:
  - Story 55, 56, 57: a red run whose failing test passes on rerun files a ticket labelled "flake"; one that fails again is "real failure"; only the failing tests are rerun, once.
  - Story 58: a second red run of the same Schedule with the same failing tests adds a "seen again" note listing the epics merged since the stored time of the previous red run, and files no new ticket.
  - Story 59: a different set of failing tests files a new ticket.
  - Story 60: the ticket lists the epics whose `merged_at` is after the commit time of the last green run's trunk commit, and no epic without `merged_at`.
  - Story 61, 61a: an epic whose newest `--affected` record before its `merged_at` left the failing test's package out (for a vitest or Playwright test, the test file's folder) shows "skipped this package"; an epic with two records uses the newest one.
  - Story 62: an epic with no record, or one that picked the package, is listed with no note; with the last green run over 30 days old the ticket says "no record".
  - Story 63: a first red run says "no earlier green run" and lists no epics.
  - Story 64: the ticket holds the failing tests with their first failure lines, the trunk commit and a link to the saved output.
  - Story 65: a run with no failing names is labelled "not rerun", is keyed by the Schedule plus the failing kind plus the exit code, and says the project's command does not name failing tests; a second such run adds a "seen again" note.
- New scenarios to write: fixture epic records with `merged_at` and run records with `affected` blocks (including an epic with two records), and a fake full check that names or does not name failing tests.

Disk cleaner and Cleanup action (stories 66 to 72, including 66a)
- Flows: the disk flow of the catalog and the schedules flow.
- Checks:
  - Story 66: with the Check lock held by a fake full run, or shared by a fake plain, `--since` or `--affected` run, a cleanup command that runs `go clean -cache` does not start; a cleanup command that does not run it runs at once; when the lock frees, the clean runs, holds the lock, and a test run that starts then queues behind it.
  - Story 66a: while the cleaner waits for the Check lock, a second Go build through `gx brief` started by the fake full run is not blocked and finishes; the cleaner holds the Go build gate only after it has the lock.
  - Story 67: while the cleaner waits for the Check lock, agent dispatch stays running and a ticket can start; once the cleaner has the lock, dispatch is held for the clean as a whole and is released when it ends. With the disk low during a long wait, the 30 minute notice is the only report (story 68).
  - Story 68: after 30 minutes of fake time one `disk-clean` notice is sent and no second.
  - Story 69: a Cleanup run cleans every watched disk even when the disk is not low, one after the other.
  - Story 70: a threshold clean after a Cleanup run still triggers when the disk is low.
  - Story 71: a Cleanup row shows one output line per disk (bytes freed, free space now, any failed command).
  - Story 72: a disk with no cleanup command shows Skipped "no cleanup command" and one with a clean already running shows Skipped "clean already running".
- New scenarios to write: a fixture with two disks, one without a cleanup command; a fake full run that holds the Check lock and starts a second `gx brief` Go build.

Dependency diet (stories 73 to 75)
- No user-visible behaviour change. Checks: after moving `ui.Settings`, `go list` shows that `ui` imports neither `config` nor `ralphloop/agent` (story 73); after the quarantines, the ten named `ralphloop/agent` symbols and `Misses` and `mockPath` of `tickets/mockcheck` sit in new packages, and `go list` shows that `ralphloop/agent` no longer imports `agentrunner`, `config`, `harness`, `server/wire/judges`, `tickets` or `tickets/schema`, and `tickets/mockcheck` no longer imports `config` or `tickets/schema` (story 74); after each step `gx check` passes on the moved code (story 75). No share of the affected set is checked.

## Out of Scope

- Machine overload from parallel agents (`gx:test-health/69`): scheduler work such as a load-aware claim gate or a test semaphore. Check what is left after this ships.
- Slow server shutdown during a disk clean (`gx:follow-ups/1600`): it stays its own follow-up.
- Runtime tracing of which files each test reads, to fill the glob map automatically. It is a possible later change; the daily run is where a recording could be made.
- A vector or similarity store for test selection. It is approximate and could skip a test that must run.
- A file-to-flow map for e2e. The spec names the flows.
- Splitting `brief`, `check`, `sound` or `skills`, any `brief.LookPath` clean-up, and the `nativerunner` and `server/wire` decisions: a later Design decides them from re-run research probes.
- Notices outside the Schedule page for daily run state (Queue, Stats).

## Further Notes

- The daily run, not epic verify, is the safety net for a test the affected choice skipped. It also catches a flow the spec forgot. The cost is that such a bug can sit on main for up to a day.
- Public practice backs this split: affected tests per change and a scheduled full run (Nx, Turborepo, Bazel). Changes to shared config or the lockfile fall back to the full suite. Large companies report that testing every impacted change does not scale, but do not say how they schedule full runs.
- The research behind the numbers is on two branches: `research/scheduled-full-test-runs-affected-go-packages` and `research/scheduled-full-test-runs-hub-package-split`. The numbers use 20 recent epics and the import graph at one commit.
- Several machines sharing one ticket store may each have the switch on. Each then runs the daily run and keeps its own last green commit; a machine that never switches it on never runs the full suite.
