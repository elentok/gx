# Shorter instructions for implement agents, and a way to compare tickets

## Problem Statement

An implement agent reads a lot of instruction text before its first edit. Much of it repeats
itself, some of it disagrees with itself, and some of it is out of date. The Person cannot say
whether a change to that text made tickets cheaper, made them fork less or made builds worse,
because nothing compares tickets before and after a change.

## Solution

Four instruction files get shorter: the implement skill, the project index, the tracker guide and
the shared test rules. No gate, safety guard or test rule is dropped. Each disagreement gets one
winner. A test keeps every heading link working.

A script in the repo's scripts folder compares implement tickets before and after the change. It
shows that the implement skill got smaller and warns about large harm in cost, forks and review
results. It saves the baseline to a local file before the data it needs is deleted.

## User Stories

1. As the Person, I want the implement skill to be shorter, so that every implement agent reads less before its first edit.
2. As the Person, I want the project index to be shorter and free of repeated rules, so that an agent that opens it reads less.
3. As an agent that reads the tracker, I want a shorter guide with today's status names and working pointers, so that I act on correct text.
4. As a project that uses the shared test rules, I want them shorter with every rule kept, so that I lose no protection.
5. As an agent, I want one answer where two rules disagreed, so that I do not pick the wrong one.
6. As a maintainer, I want a broken heading link to fail a test, so that a renamed heading cannot silently break a skill.
7. As the Person, I want one script that reports before and after on the trim, cost, forks and review results, so that I can judge the Milestone's Gate.
8. As the Person, I want each ticket's numbers saved while their data still exists, without having to remember it, so that the comparison is still possible at the Gate.

## Implementation Decisions

### Limits on the text change

- The four files are the implement skill, the project index, the tracker guide and the shared test
  rules. The files that the implement skill reads on demand do not change, except links into them.
- The instructions for code review, Design sessions and `gx-evolve` stay as they are. A rule that
  another skill needs keeps its meaning.
- The red-run rule, the `gx check` gate, the final code review and every safety guard stay.
- Rules are named below by their row in the two rule inventories. The inventories are on the pushed
  branches `research/lean-agent-guidance-shorter-implement-01-implement-index-rules` (rows `S01` to
  `S75` for the implement skill, `I01` to `I59` for the index) and
  `research/lean-agent-guidance-shorter-implement-02-tracker-test-rules` (tracker guide and test
  rules). Each row gives the rule's text, history, pins and suggested new length. Where this spec and
  a row differ, this spec wins.
- The inventories' word counts are estimates, not limits.
- "Shorten" means the same meaning in fewer words. "Merge" means the rule's content joins the named
  rule.
- These headings keep their names: those under "Headings and links to keep" in the first
  inventory, and those under "Who uses each tracker heading" in the second.
- Wording follows the `writing-for-agents` skill.

### Implement skill rules

Delete:

- `S05` (a `code-review` ticket belongs to the review skill).
- `S09` (`set --status done` is refused outside a map epic). The refusal names the right verb,
  including `gx tickets close` for a follow-up.
- `S15` (note a long reading list).
- `S29` (one check per shell call). Its cause, the `rtk` tool, is gone.
- `S57` (tests on skill text). `gx-tdd` holds the same rule.
- `S68` (claiming writes `status: claimed`).

Merge:

- `S07` into `S06` (validation and mock problems).
- `S14`, `S18`, `S22` into `S16` (one reading rule).
- `S20`, `S21` into `S19` (one edit rule).
- `S46`, `S47`, `S48` into `S45` (one spec-deviations rule).
- `S52`, `S53` into `S51` (one rename rule: labels, mock parts, test ids, routes).
- `S54` into `S55` (one red-run rule that covers bug fixes).

Shorten: `S04`, `S06`, `S10`, `S11`, `S13`, `S16`, `S17`, `S19`, `S25`, `S28`, `S30`, `S31`, `S33`,
`S42`, `S45`, `S49`, `S50`, `S51`, `S55`, `S58`, `S60`, `S62`, `S64`, `S65`, `S66`, `S67`, `S70`,
`S71`, `S72`, `S73`, `S74`, `S75`.

Keep: `S01`, `S02`, `S03`, `S08`, `S12`, `S23`, `S24`, `S26`, `S27`, `S32`, `S34` to `S41`, `S43`,
`S44`, `S56` (with the change under "Which statement wins", item 4), `S59`, `S61`, `S63`, `S69`.
The fork trigger rules (`S34` to `S41`) do not change.

Special cases:

- `S25` becomes one line: the link to the Shell rules, the `rg` path rule, and the stdin rule it
  already holds (never a bare `cat`; in a shell loop that reads files, redirect with `</dev/null`).
  The pipe, edit-tool and half-applied sentences go.
- `S42` keeps "never call an interactive prompt" and the `stuck.md` pointer.
- `S13` stays before the first edit.
- `S70`, `S73`, `S74` and `S75` keep the commit subject and the commitless finish reachable from the
  links that other files make to them.

### Project index rules

Delete:

- `I08` (dotfiles tracker link).
- `I31` (run web tests through `make web-test`).
- `I48` (Chakra menu click).
- `I53` (run the whole e2e suite). `I33` still says that the `pnpm` e2e forms are refused.
- `I56` (prefer the LSP tool).
- `I57` (run Go tests per package). Its "never add `-v`" moves into `I16`.

Merge:

- `I21` into `I22` (`gx check --full`).
- `I24` into `I16` (stop after a passing targeted run).
- `I27` (the index's own pipe rule) leaves the index. The gate and the pipe rule stay in the
  implement skill (`S62`).
- `I34` into `I26` (socket directories).

Shorten: `I03`, `I05`, `I06`, `I07`, `I09`, `I11`, `I12`, `I14`, `I15`, `I17`, `I19`, `I22`, `I25`,
`I28`, `I30`, `I32`, `I33`, `I36`, `I38`, `I44`, `I45`, `I46`, `I50`, `I51`, `I52`.

Keep: `I01`, `I02`, `I04`, `I10`, `I13`, `I16` (with item 4 below), `I18`, `I20`, `I23`, `I26`,
`I29`, `I35`, `I37`, `I39`, `I40`, `I41`, `I42`, `I43`, `I47`, `I49`, `I54`, `I55`, `I58`, `I59`.

Special cases:

- `I01` stays at the top, and its copy inside `I50` goes.
- `I11` (no server write on the live server) stays in the index, shortened. It does not move, and no
  hook is added.
- `I23` keeps its text word for word, because a test reads that line.
- The snapshot and schema commands in `I14` and `I15` keep their exact command lines.

### Tracker guide rules

Delete:

- "A ticket closed by a mid-flight fork ..." (the forking role file holds it).
- "Interactive tools block the pane ...".
- "A claim after a resume with no answer ...".
- The last sentence of "`status: done` means only ..." (closing a forked ticket with
  `--status done`).

Merge:

- "One feature/epic per directory" and "One file per ticket" into one line.
- "Create a ticket" and "Allocate an ID atomically" into one `gx tickets add` rule.
- "Effort" and "On empty output" into one rule.
- "A ticket finished with zero commits" into the finished-report rule.

Shorten: the intro (it keeps "local tracker, not hosted", "not any personal skill-setup" and
"authoritative"); "Always resolve the root"; the read-only search rule (it keeps its pinned
phrases); "List the epics"; the wayfinder map rule; "canonical address"; "Address a ticket" (drop the
line format of `--brief`, the notes on empty content and `--clear`, and the line format of an
epic's ticket list; keep that an all-numeric epic name needs its `project:epic` form and that
`--brief` works only with an epic address and not with `--json` or `--section`); "Write a body once";
the file, close and move follow-up entries (two role-file links); "From `draft` to `open`" (two
sentences); "The frontier is"; "Who writes which status" (one `paused` row replaces two); "An agent
never claims a ticket" (the first two sentences); "never writes a terminal status"; the two
`paused` class entries; "released, back to open"; "`status: done` means only"; "Start every
subagent in one turn" (it keeps its pinned phrases); "Load a deferred tool"; "The block above is
also the GX system prompt"; "`ask` validates the body" (it keeps "do not write `asking`
yourself"); "If your agent is gone"; the **Blockers** block entry; "The five bullets are".

Keep: the role files list; the spec location; the ticket identifier; validate, full field
reference and update fields; the `code-review` exemption; the remaining Skill conventions rules,
including "Never use worktree isolation" and "Never read the config file"; the Tool names table; "A
check that outlasts the shell limit"; the marked system-prompt block, word for word; the
`ListAgents` line; "Server down"; "This is not a fork"; answering; the pause rounds block;
`gx tickets log`; the iteration summaries intro and command.

Status names: `paused` replaces `needs-answer` and `needs-repair` in the frontier list, the refused
statuses and the status table.

Two pointers in other skills are fixed: the verify-epic skill sends the reader to the frontmatter
role file for the `verify` ticket type, and the UI-check skill links "When only a person can answer"
in the implement skill, where the heading is.

### Test rules

No rule is deleted.

Merge:

- "States shorter than a scheduling delay" into "Timer-count assertions".
- "Counters that do not count the event" and "Baseline taken at the wrong time" into one rule.
- "Quiet window as completion" into "Waiting on the wrong signal".
- "Exact-count ratchets", "Generated-file drift" and "Fail-fast hiding a platform" into one short
  section, "CI setup that hides failures", with one line per case.

Shorten: "Waiting on the wrong signal", "Races proved by luck", "Size tiers", "Host binary
assumed", "Presentation text as a comparison key".

Keep: every other section, including "Repeat runs" and "Tests never retry themselves".

Every `##` section, merged ones included, keeps one **Why:** and one **Fix:**. The text holds no gx
command and no gx-only name, because other projects use it.

### Which statement wins

1. **A red run that cannot be shown.** The agent does not pause. After a reasonable attempt it
   records the seam, what it tried and why it stayed green under `## Spec deviations`, and writes
   `Red-first: n/a: red cannot be shown, see Spec deviations`. This is only for a race or a bug that
   the seam cannot reproduce. Tests written after the code are not such a case: the agent does the
   red run. gx's check does not change.
2. **Whole-file reading limit.** 150 lines, in the implement skill and the index.
3. **Re-reading.** Read a file once. Re-read only a range that an edit failed on, that the read left
   out, or that came back cut.
4. **Package-wide runs.** `gx check` is the only whole-package run. Neighbour packages run before it
   with a scoped `-run`.
5. **Go tests.** `gx brief go-test`, never raw `go test`.
6. **Web tests.** `gx brief -C <web dir> vitest <path>` (`webui` in the index). The `cd` example in
   the implement skill uses no test command; the implementer picks it.
7. **A refused command.** A refused call runs nothing. Only an interrupted call may be half applied.
   The Shell rules file holds the first part. The second is in the implement skill's forking guide,
   under "Commands a gx stop interrupted".
8. **Commit subject.** `<epic>/<ticket id>: `, taken from the ticket address. The `.scratch` text
   goes.
9. **Tracker source.** The tracker guide, not a dotfiles file.
10. **Mock problems at validation.** A state that is not in the mock: ask with a `unit:` key. A
    missing or empty mock file: ask and name the file.
11. **Waiting for a background `gx check`, `--full` included.** End the turn and wait for the
    completion notice. No Monitor and no polling. The index keeps "start it with
    `run_in_background` from the first call" and stopping the shell before `finished`.
12. **Status names.** `paused`, in the tracker guide and the implement skill.
13. **Closing a ticket that forked with no commit of its own.**
    `--iteration-status finished --commitless true`.
14. **Repeat runs as proof.** Force the race first. When it cannot be forced, repeats under load are
    the proof, as the Playwright skill says.
15. **Slow-test limit.** The project's own check limit decides, with 20 s as the default when it
    sets none.

### Tests that pin the text

- A phrase test changes in the same commit as the text it pins. Gates and safety guards keep their
  pins.
- A pin of a deleted or merged rule is removed or moved to the text that now holds the rule.
- The working-directory rule test covers three skills with one example. The implement skill gets its
  own expected example, and the other two skills keep theirs.

### Heading link test

One new test checks that every `#heading` link in the shipped skills, the project's own skills and
the project's agent docs resolves, explicit `<a id>` anchors included. It replaces the heading-link
part of the verify-epic split test and keeps that test's check for the link to the verify part body.
All links resolve today, so it starts green. Its test data is markdown files in a temporary folder:
a tracker guide with `## Frontier` and a maps file that links `gx-local-tracker.md#frontier` give no
report; the same two files without that heading give one failure that names the linking file, the
target file and `#frontier`. The red run uses the second pair.

### Comparison script

- A Python script, run with `python3 -I`, that reads local data: the gx project's tickets (archived
  ones included), Claude Code transcripts with their subagent files, and `gx check` run records.
- It reuses the price table of the existing authoring-cost script, not a copy, and counts each
  response once.
- The findings file on branch `research/lean-agent-guidance-shorter-implement-03-comparison-measures`
  holds a working probe script under `Probe commands`. It is the reference for how each value is
  read.
- Every run first updates the saved rows. With the git revision that holds the old text and the one
  that holds the new text, it also prints the report.
- The script is `scripts/compare-implement-tickets.py`. The implementer picks flag names, the row
  format, the saved file's name and how a test points the script at seeded data.

### Saved rows

- One local file under gx's docs folder, in the gx project's subfolder (`<data>/docs/gx/`, where
  `<data>` is gx's data folder, honoring `XDG_DATA_HOME` as gx does), outside the code repo. The gx
  server commits it there, and pushes it when `docs-store.push-remote` is set.
- One row per done implement ticket with `done_at` on or after 2026-12-21. A row holds every value
  the report needs from transcripts and check records. The file also holds each distinct launched
  skill text once.
- A row saves token counts per model and price class (input, 5-minute cache write, 1-hour cache
  write, cache read and output, with long-prompt calls apart), not dollars. The report prices both
  sides with one price table.
- A row is never dropped by a later run.
- A later run computes a ticket's transcript values again only while every session transcript of the
  ticket exists. Otherwise it keeps the saved values. A saved check failure stays, and a saved check
  result stays when its records are gone.
- Writes are atomic. A damaged file stops the script with a message that names the file.
- Claude Code deletes transcripts after `cleanupPeriodDays`, 30 days by default, and `gx check`
  records last 30 days. So the script must run within 30 days of a ticket finishing.

### Weekly run

- A Shell command Schedule of the gx project runs the script every Monday with no revisions, so it
  only saves rows. It runs no agent. The command runs the script from the trunk checkout:
  `gx schedules create --action shell --project gx --name "Save ticket comparison data" --day mon --time 09:00 --late-limit 24 --prompt "python3 -I <trunk checkout>/scripts/compare-implement-tickets.py"`.
- The Late limit is 24 hours, so a machine that is off or busy on Monday morning still runs it.
- The Person creates the Schedule once, after the merge, and deletes it when the Gate is decided.
  An agent does not create it, because that is a write to the live server.
- The ticket that builds the script puts the full command, with the real trunk path, in its
  iteration summary.

### Which tickets are compared

- A planned ticket is an implement ticket with no `parent`. Its forks are its implement
  descendants, and they count with it.
- A planned ticket counts only when its own sessions ran on Sonnet 5.6 alone, because both sides
  must run on one model. Codex does not run that model, and every ticket in the research sample has
  Claude transcripts, so no Codex ticket is compared. The report prints how many planned tickets it
  leaves out because of their model or harness.
- A planned ticket with an unfinished descendant is not counted yet. Cancelled descendants are
  ignored.
- Tickets are grouped by a hash of the skill text in the launch message. A ticket's side is set by
  the text of its first session.
- The new text is the launched text that holds the skill body at the new revision. **After:** that
  text and every text first launched later. **Before:** texts first launched earlier that state the
  105K fork point. When no saved text holds that body, the report says it cannot compare.

### Report

Plain text on stdout.

- **The trim:** the size of the launched skill text on each side, with the difference. This is the
  only deciding measure for the trim itself. First-call tokens before and after are printed beside
  it as the effect seen in real tickets. They also hold `CLAUDE.md`, memory and tool lists, which
  change on their own.
- **Five warning signs**, each with before, after and a 95% interval of the difference from
  resampling whole epics:
  - cost of a planned ticket with its forks;
  - share of planned tickets that forked;
  - share with a failed `gx check`;
  - review fix tickets per planned ticket (implement tickets whose `parent` chain starts at a
    `code-review` ticket);
  - review follow-ups per planned ticket (follow-up tickets whose body names the review ticket).
- The last two are counted per epic. They leave out an epic with no finished review and an epic with
  planned tickets on both sides, and the report prints how many.
- The report prints the number of epics per side for each sign.
- A sign is **clearly worse** only when the whole interval is on the worse side. When either side has
  fewer than 10 epics for a sign, the report gives no worse or better verdict for it and says "too
  few epics to judge".
- **The other three files:** for each, its size at the old and the new revision, times the share of
  the side's planned tickets that open it. Guidance tokens read before the first edit are shown
  beside them.
- The distinct texts and the tickets on each side. It says when a side has fewer than 200 planned
  tickets.
- With no Sonnet 5.6 tickets on one side, it says that it cannot compare.
- A ticket with a missing transcript or a missing `gx check` record is left out of the measure that
  needs it, and the report prints the count.
- What the Gate can say:
  - same build quality: with no clearly worse sign, "no large harm seen", never "quality is the
    same";
  - lower cost or fewer forks: "cannot tell", unless an interval is wholly on the better side;
  - a clear enough comparison: no verdict; the Person judges from the intervals and counts.
- A warning starts a look, not an undo. The Agent reads the worse tickets and restores only the
  removed or shortened rule that a ticket shows caused the problem.

### Baseline save

The ticket that builds the script also runs it once against the real store after its commit, before
2027-01-22. It records the number of saved rows, the number with a missing value and the file's path
in its iteration summary. The run only creates and adds to the saved file. If the harness refuses
the run, the ticket asks the Person to run it before 2027-01-22.

## Testing Decisions

- Tests check what an agent or the Person sees: pinned phrases and links for text, and printed
  report lines and the saved file for the script.
- **Skill text seam:** the existing skill text tests. They already pin these files, so the trim needs
  no new seam. The heading link test lives beside them.
- **Script seam:** a Go test in the scripts folder that runs the script against a seeded ticket
  store, seeded transcripts, seeded check records and a temporary git repo, with `HOME` and
  `XDG_DATA_HOME` set on the child command. One seam covers saving and reporting. Prior art: the
  tests of the verify-catches count script and of the other repo scripts.
- The script test covers: first save; a second run after a transcript and a check record are gone; a
  damaged file; a fork family; both sides present; one side empty; fewer than 200; a clearly worse
  sign and a sign that is not; a side with too few epics; an epic on both sides.
- The changed-file check config maps the new script to its tests, so that a change to the script
  runs them.

## New e2e flows

New e2e flows: 0

## Verification

The epic has no web, CLI or server change in gx itself. The script is a repo script.

### Story 1

- `gx brief go-test ./skills ./skills/skilltext ./skills/skilltext/designtext` exits 0.
- `wc -w` on the implement skill prints less than 3627.
- Read the implement skill and check that it still states: the red-run rule before the first edit
  and in full, the `gx check` gate before commit and finish, "never weaken" for failing tests,
  "never report a result you did not see", zero background shells, the worktree-root rule and the
  stdin rule.
- The deleted rules are gone: no "One check per shell call", no "Claiming already writes", no
  "Tests on skill text", no `expected_context_window` reading-list note, no `code-review` ticket
  paragraph.
- No flow-catalog flow applies.

### Story 2

- `gx brief go-test ./skills/skilltext ./config ./sizeguard ./cmd/brief` exits 0.
- `wc -w` on the project index prints less than 2995.
- The index still holds: the rule that forbids a server write on the live server, the fixture server
  recipe, the `go clean -cache` line and the headings "Testing", "Adding a config key", "File size",
  "Adding a server route", "Pauses" and "Package map".
- The index no longer mentions `make web-test`, the dotfiles tracker file or its own "Verify with
  `gx check` in the foreground" bullet.
- No flow-catalog flow applies.

### Story 3

- `gx brief go-test ./skills ./skills/skilltext ./skills/skilltext/designtext ./harness ./cmd/skills`
  exits 0.
- `wc -w` on the tracker guide prints less than 3877.
- A search of the tracker guide for `needs-answer`, `needs-repair` and "plain `--status done`" finds
  nothing, and the same search for the two statuses finds nothing in the implement skill.
- The marked system-prompt block is unchanged against the trunk version.
- The verify-epic skill's pointer for the `verify` ticket type leads to the frontmatter role file,
  and the UI-check skill's "When only a person can answer" pointer leads to the implement skill's
  heading.
- No flow-catalog flow applies.

### Story 4

- `gx brief go-test ./skills/skilltext` exits 0.
- `wc -w` on the shared test rules prints less than 2022.
- The section "CI setup that hides failures" has one line each for exact-count ratchets,
  generated-file drift and fail-fast.
- Every rule named in the old file's headings is still stated, under its own heading or the one it
  merged into (compare with the trunk version).
- No flow-catalog flow applies.

### Story 5

Read the four files and check each answer:

- a red run that cannot be shown: no pause, a `## Spec deviations` entry and
  `Red-first: n/a: red cannot be shown, see Spec deviations`, only for a race or bug the seam cannot
  reproduce;
- whole-file reading limit 150 in both the implement skill and the index;
- one re-read rule; `gx check` as the only whole-package run, neighbours with a scoped `-run`;
- `gx brief go-test` and `gx brief ... vitest` for tests; no `.scratch` in the implement skill;
- commit subject `<epic>/<ticket id>: `;
- background `gx check`, `--full` included: wait for the notice, no Monitor, no polling;
- mock problems: `unit:` key for a state not in the mock, the file named for a missing or empty
  mock;
- race proof by repeats under load only when the race cannot be forced; slow limit from the
  project's config, 20 s by default.

No flow-catalog flow applies.

### Story 6

- The heading link test passes in `gx brief go-test ./skills/skilltext`.
- The same test runs on two sets of markdown files in a temporary folder: with `## Frontier` present
  it reports nothing; with that heading removed it reports one failure that names the maps file, the
  tracker guide and `#frontier`.
- No flow-catalog flow applies.

### Story 7

- The script's Go tests pass with `gx brief go-test ./scripts`.
- Run the script on the real data with the old revision `d7ff80f13` and the new revision set to the
  epic's head. It exits 0. Unless the new skill text is already installed and used, it says that it
  cannot compare.
- In the seeded-data test output, the report shows the launched skill size and first-call tokens;
  family cost, share that forked, share with a failed `gx check`, review fix tickets and review
  follow-ups, each with an interval and epics per side; the project index, tracker guide and shared
  test rules with their sizes and open shares; the tickets per side, the tickets left out by model or
  harness and the "fewer than 200" note. A side with under 10 epics shows "too few epics to judge".
- No flow-catalog flow applies.

### Story 8

- The saved file exists in `${XDG_DATA_HOME:-$HOME/.local/share}/gx/docs/gx/`, outside the code
  repo, with rows for done implement tickets since 2026-12-21.
- Run the script twice with no revisions, as the weekly Schedule does. Both runs exit 0 and the
  saved row count does not go down.
- The ticket's iteration summary holds the `gx schedules create` command with the trunk path.
- The seeded-data test shows that a row keeps its values after its transcript and check record are
  removed, and that a damaged file stops the script with a message naming it.
- No flow-catalog flow applies.

## Self-decided design questions

- **What about a ticket with a missing transcript or check record?** Left out of that measure, with
  the count printed. A side with no Sonnet 5.6 tickets gives "cannot compare". A silent zero would
  mislead.
- **How is data kept after it is deleted?** The saved row holds every value the report needs from
  transcripts and check records, because both are deleted after 30 days
  (`cleanupPeriodDays` in the Claude Code settings reference, read 2026-12-28; no override on this
  machine).
- **What happens to a damaged saved file, and to old rows?** The script stops and names the file;
  writes are atomic; rows are never dropped. Losing the baseline cannot be undone.
- **Is a saved value ever computed again?** Yes, while all its sources exist. A fix to the script
  then reaches the baseline, and no value is lost when a source is gone.
- **Are Codex tickets compared?** No. Both sides must run on Sonnet 5.6, which Codex does not run.
  The report prints the number left out.
- **Who saves the baseline?** The ticket that builds the script, by running it once. It asks the
  Person to run it only if the harness refuses the run. Later tickets are saved by the weekly
  Schedule.
- **Where does the saved file live?** In `<data>/docs/gx/`. A Codex implement ticket's sandbox
  cannot write to the root of gx's data folder, but it can write under the docs folder, which the
  server keeps in git. So no new writable root is needed.
- **How does the script know the new text?** From a git revision given to it. A commit time does not
  say which installed copy an agent got, and a fixed hash would go stale with the next edit.
- **Where do the old and new file sizes come from?** From two git revisions given to the script. No
  stored sizes are needed.
- **How is an epic with tickets on both sides counted?** It is left out of the two epic-level signs,
  because one review covers both sides.
- **Which tickets does "share that open a file" cover?** The whole ticket with its forks, since a
  read costs tokens at any point.
- **Does the implement skill keep the stdin rule?** Yes, in the Shell rules line. No other text holds
  it, it guards against a hang, and it was added for a real ticket
  (`gx:agent-launch-and-recovery-impl/28`).
- **Do "polls" and "poll in the background" stay?** No. They disagree with the rule to wait for the
  notice.
- **Do the `go test` commands that update snapshots and schemas change?** No. They are exact
  one-off commands.
- **Which language is the script?** Python, so it can reuse the price table and the probe script's
  reading code.
- **What is the script test seam?** One Go test that runs the script on seeded data, like the other
  repo script tests.

## Out of Scope

- The files under the implement skill that are read on demand, and the framework test skills
  (`gx-tdd`, `gx-go-tests`, `gx-vitest-tests`, `gx-playwright-tests`): the Person picked four files.
  Links into them may change.
- The fork trigger, the smart zone and the verify cap: `gx:fixed-context-monitor` owns them.
- How ticket estimates count fixed reading, and budget warnings (parts of
  `gx:agent-guidance-and-skills/55`, `/64` and `/65`): they change ticket sizing, not the text
  agents read.
- Code review reading costs (`gx:agent-guidance-and-skills/60`): code review stays as it is.
- How the project's hard rules reach every agent (`gx:agent-guidance-and-skills/42`).
- A recorded count of code review findings: the Person chose the smaller version, a count of review
  fix and follow-up tickets.
- Running Claude Code's `/doctor prompt-audit`: deferred to the Milestone `rule-removal`, see the
  Initiative `gx:lean-agent-guidance`.

### Left out

- Left out (extra): a before-and-after view on the Stats page. The script gives the comparison.
- Left out (extra): the old status names in files outside the four (for example the implement
  skill's forking guide).
- Left out (extra): the `pnpm exec vitest` example in the `gx-tdd` and merge-conflict skills.
- Left out (extra): a verify fix ticket warning sign. Only a change of more than 100% could be seen.
- Left out (rare case): a finding added to an old follow-up without the review ticket's address, or
  filed in another project's tracker, is not counted.
- Left out (rare case): two runs of the script at the same time. The last write wins.
- Left out (rare case): Claude Code deleting a subagent transcript before its session transcript, so
  that a later run saves a lower cost.
- Left out (rare case): a ticket's forks running on another model. Their cost still counts in the
  family.

## Further Notes

- The new implement skill text reaches agents only after `gx skills install`. Until then the after
  side is empty.
- After the merge the Person has two steps: run `gx skills install`, and create the weekly
  Schedule.
- The Gate waits for 200 planned tickets with the new text, each counted with its forks, about 16
  epics. With 200 per side only a change in family cost of about 52 to 63% or more shows (ticket
  `gx:lean-agent-guidance-shorter-implement/03`, 2026-12-28). The same ticket counted 177 planned
  Sonnet 5.6 tickets on the current text, so the before side may stay under 200.
- With five signs, about 1 comparison in 8 can raise a false warning if the signs are independent.
- The launched skill is about 7.5% of a typical ticket's cost (same ticket and date), so this trim
  is not expected to show in cost.
- A later skill change, such as a new fork point, lands in the after side. The printed list of texts
  shows it.
