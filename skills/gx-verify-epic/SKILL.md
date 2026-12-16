---
name: gx-verify-epic
description: >-
  Check a finished epic in a running gx. Starts a temporary gx server on the fixture, works through
  the spec's Verification section, and records one pass or fail line per user story. Launched for
  tickets with `type: verify`. Not for changed-file checks; that is gx-verify.
disable-model-invocation: true
---

# gx Verify Epic

Check that an epic works in a running gx, after code review has merged. You drive the web UI and
the CLI and server verbs against a temporary server. You do not verify the TUI.

See [gx-local-tracker.md](../gx-local-tracker.md) for the `verify` ticket type.

Run `gx tickets validate <addr>` on the ticket first. If it fails, stop and fix its frontmatter.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

`gx tickets set --status done` is refused, and `--status done` is never yours to set: gx decides it
after you report `finished`. To close a follow-up use `gx tickets close`; the server closes every
other ticket, so do not ask a person.

## Roles

Every verify ticket keeps `type: verify` and has one of three roles. The body names it with a
`Role: part` or `Role: collect` line next to the `Round: N` line at the top. **No `Role:` line means
lone**, so the `ensure-verify` stub and older verify tickets are lone tickets.

- **Part**: checks its own stories and records every result. It never fixes, never commits, never
  judges scope and never opens tickets. The one exception is a gx-to-spec follow-up for an unclear
  story (step 1).
- **Collect**: checks nothing itself. It merges the parts' results, decides and opens work.
- **Lone**: checks like a part and decides like a collect ticket. One-part epics and the stub are
  lone.

Follow the steps below for your role. A part follows steps 1 to 4. A collect ticket follows step 1
and steps 5 to 7. A lone ticket follows steps 1 to 4, then steps 5 to 7.

Collect and lone tickets also read [their steps](collect-and-lone.md#1-read-the-round-and-the-inputs) and follow [their cap-stop instructions](collect-and-lone.md#lone-and-collect-cap-stops) at a finish-up prompt.

## 1. Read the round and the inputs

- The epic slug is the middle part of the ticket address. Read the ticket with
  `gx tickets show <addr>`. Never open ticket files by path.
- The round counter is the `Round: N` line at the top of the ticket body. No line means round 1.

**Part.** Read only:

- its own ticket, and
- the epic's deviations: `gx tickets show <epic> --section "Spec deviations"`. Those bullets are
  deliberate, so do not report them as findings.

Do not read the spec. Open it, at the path in the ticket, only for these cases:

- A story is unclear (its text or Verification entry cannot be checked as written). Read only that
  story's lines, then file a follow-up for gx-to-spec with
  [gx-follow-up](../gx-follow-up/SKILL.md), unattended, each time.
- A story is added from a fix diff (next round, below). That read files no follow-up.
**Next-round part.** Before you check anything, read the diff of the fix tickets in its
`blocked_by`. Add any other passed story whose code the diff changed: copy its text and Verification
entry from the spec into your ticket, in [the verify part body format](part-body.md#the-verify-part-body). When its shared block is already in
`## Verification blocks`, only add the story to that block's `Covers:` line.

## 2. Start the server

**No gx fixture.** When `[ -d testutil/gxfixture ]` fails from the repo root, start no gx server and
skip the rest of this step. Run the Verification entries with the project's own CLI, test or dev
server commands. Stop any dev server before you finish.

From the repo root, start the fixture in a background shell call (`run_in_background`). A part
uses the scenario named in its ticket. A part with several scenarios starts the one its story needs.

```sh
go run ./testutil/gxfixture --web-build <scenario> > fx.json
```

Wait for the JSON line in `fx.json` before using the server. See [FIXTURE.md](../gx-ui-check/FIXTURE.md)
for other flags. Each part starts its own server with temporary state. Never run this build in
parallel with a Go test. Never start it with `nohup` or `&`. Stop the fixture before you finish.

If the fixture does not start, that is a finding. A part records it under its results. A lone ticket
decides it like any finding (steps 5 and 6).

## 3. Map the diff to the flow catalog

A part skips this step: it runs the Verification entries in its ticket.

## 4. Run and record

- Run each selected flow and each CLI or server verb check from the Verification entry.
- Drive the browser by hand only for a gap no flow covers. Use text snapshots, not screenshots. For
  Mock states lines, follow `MOCK-CHECK.md` (below); its screenshots are allowed.
- A harness failure (the fixture crashes, a flow fails for a reason unrelated to the epic, a
  selector is stale) is a finding, like any other.
- Before you write a story's line, quote its text, and name the test or check that covers it. Read
  that test or run that check; do not infer it from a file name. A required check you skipped (such
  as a mutation check) leaves the story without a verdict.
- The line format is `- Story <n>: pass, <covering test or check>`, `- Story <n>: fail, <what
  failed>` or `- Story <n>: unchecked, <why>`. Use `unchecked` when you named no covering test or
  check, or did not run it. Never write `pass` for a story you did not read or verify.
- When one attempt shows that a check cannot pass as written (its runs cannot fit the load window it
  names, for example), write `- Story <n>: unchecked, cannot pass as written: <measured numbers>` and
  do not rerun it. This holds for a part and a lone ticket. The collect or lone ticket decides it
  (step 6). Never ask a person from a part for this.
- **Timing runs on a loaded host.** A story that measures how long something takes does not wait for
  a quiet machine, also when the spec says "on a quiet machine". Measure once, put the 1-minute load
  average of the runs on the story line, and report the result anyway: `pass` or `fail` by the
  measured numbers. Do not rerun it because of the load. For a Go package against a base ref, use the
  repo's timing script when it has one (`scripts/timing.sh <package> <base-ref>`). It runs both
  sides interleaved, adds a run under its own load and prints the medians with the load averages.
  This rule covers timing runs only: [the full check](collect-and-lone.md#3-map-the-diff-to-the-flow-catalog) (step 3) still waits.

**Mock states lines.** These steps apply only when the part (or lone ticket) has Mock states lines.
With none, skip this block: the epic verifies as before.

- Check each line like a story. Start the line's fixture scenario, screenshot the whole state section
  of the mock and the built page at the line's width, and compare them by eye. Follow the steps in
  [gx-ui-check/MOCK-CHECK.md](../gx-ui-check/MOCK-CHECK.md); do not copy them here.
- A missing mock file named by a Mock states line is an `unchecked` line plus a finding, never a
  silent skip.
- Write one result line per Mock states line, with the same verdicts as a story line (`pass`, `fail`,
  `unchecked`), in the format `- Mock <mock path> <state> <width>: pass, <what you compared>`.
  Record it with `--mock-label` ([Verified section](#verified-section)).
- A difference listed in the epic's `## Spec deviations` is not a finding.
- Any other look difference is a finding. Step 6 decides it like any finding, so it gets a fix ticket.

**Part.** Record each story in your own ticket only, right after you check that story, with one call
([Verified section](#verified-section)) and the spec's story numbers. Do not wait to record them all
at the end. When one run covers several stories (a batch of flows), record every covered story before
the next check. Run the block's own record command before you read the next story. Findings go below the result lines, with enough detail for someone else to fix them.
To add one, read the section with `gx tickets show <addr> --section Results`, write all of it plus
the finding to a scratchpad file with Write, then `gx tickets section <addr> "Results" - < <file>`
(never a heredoc, never edit the ticket file by path). A part never fixes, never commits, never
judges scope and never opens tickets.

**Lone.** Record the stories and findings the same way, in your own ticket.

**Human-only stories.** A story that needs hardware or a person (marked `needs_human` in the plan, or
plainly so) is not a reason to ask. Record it with `--verdict unchecked --note 'needs human'`
([Verified section](#verified-section)); an `unchecked` entry with a reason passes the finish check.
Its line stays `- Story <n>: unchecked, needs human` at a cap stop. A part only records its lines.

A lone or collect ticket opens no ticket for these stories. It appends one bullet per story to the
epic's `## Person-only checks` section: the story number, what to check and the expected result.
First read `gx tickets show <epic> --section "Person-only checks"` and skip every story already
listed there. Then run `gx tickets section --append <project:epic> "Person-only checks" -` with the
new bullets. Never run `gx tickets ask` for them.

A `needs human` story does not block a clean round, gets no extra part and no next round, and never
fails as "too large for one session".

### Blocked preconditions

A blocked precondition is something outside the repo that a check needs and that a person can remove
during the run, such as an expired agent login or a missing credential. It is not a human-only story
(above), where a person or hardware must do the check itself. These rules hold for a part, a lone and
a collect ticket.

- **Probe first.** Before a long check (a script or flow with such a precondition), run one scenario
  with a short timeout.
- **Look for an earlier ask.** When it fails on the precondition, run
  `gx tickets show <epic> --section Results`, also as a part. A `blocked:` line for the same blocker
  means the epic has already asked: do not ask. Record your blocked stories and
  carry on.
- **Ask once, at the first failing check.** Do not wait out the other scenarios. First record the
  results you have, and each blocked story with `--verdict unchecked --note 'blocked: <reason>'`
  ([Verified section](#verified-section)). Then run
  `gx tickets ask` following [gx-local-tracker.md](../gx-local-tracker.md)'s announce-and-stop rule,
  naming the blocker and what the person must do. End your turn.
- **After the answer**, probe again. If the blocker is gone, check the blocked stories. If it is
  still there or cannot be removed, each blocked story keeps
  `- Story <n>: unchecked, blocked: <reason>`. Do not ask again. Finish the other stories.

### Verified section

One call records a unit. Run it in your worktree:

```
gx tickets verified add <addr> --unit 'Story <n>' --verdict pass|fail|unchecked --note '<note>'
```

- It writes the `## Results` line `- Story <n>: <verdict>, <note>` and the `## Verified` entry
  `- <story> — <verdict> @ <commit>`, where `<commit>` is `git rev-parse HEAD`. An `unchecked` entry
  carries the note as its reason. Never write either line by hand.
- `<note>` is the covering check, the failure or the reason.
- Copy `--unit` from the unit key in the ticket's `## Stories` section (one key per numbered story
  and per Mock states line), and never edit `## Stories`. The command exits 1 and lists the valid
  keys when the key matches no `## Stories` unit.
- A Mock states unit also needs `--mock-label 'Mock <mock path> <state> <width>'`, which starts its
  result line.
- A second call for a unit or a label replaces its line and entry. Findings and `[history]` entries
  stay.

On a relaunch, start from that section. An entry counts only when its commit equals the current
HEAD and it is not an `unchecked` without a reason: trust it and skip that story. Check every
other story, including entries marked `[history]`. The launch note lists up to three groups:
"Skip these stories", "Re-check these stories" (the earlier verdict does not count at HEAD) and
"Not yet checked" (no entry).

### Part cap stop

When the session shows a finish-up prompt, stop checking.

**Interrupted commands.** Check what a command the stop interrupted did before you record or report
it. For example, check whether an interrupted `gx tickets add` created the part before you open it
again or write that only some tickets are left to open. A check or story run that the stop killed is
not a pass. This holds for every [cap stop](collect-and-lone.md#lone-and-collect-cap-stops).

1. Record every story you have not checked with `--verdict unchecked --note 'cap stop'`
   ([Verified section](#verified-section)).
2. Stop the fixture server and any other background shell.
3. Report `gx tickets set <addr> --iteration-status finished --commitless true`.

### Part close-out

When every story has a line, stop the fixture server and any other background shell, then report
`gx tickets set <addr> --iteration-status finished --commitless true`. A part commits nothing.

The rest of this skill ([steps 5 to 7](collect-and-lone.md#5-merge-the-results-into-one-table)) is for a collect or lone ticket.
