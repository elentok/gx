# Review steps (steps 5 to 6c)

Part of [gx-design](SKILL.md). SKILL.md's detection list sends you here; its rules (the
worktree rule, "Asking questions", "After every run") still apply. Pass a `gx agent model`
output to a subagent as [Skill conventions](../gx-local-tracker.md#skill-conventions) says.

## Step 5: first review

Dispatch a design-review subagent (model from `gx agent model strongest`) against the
spec. Its brief gives the absolute path of [review-rubric.md](review-rubric.md) and tells it to
review with that rubric; you do not read the rubric yourself. Paste the short block of
[gx-shell-rules.md](../gx-shell-rules.md) into every design-review and claim-check brief. It writes the findings as a
markdown checklist (`- [ ] …`) to `design-review-1.md` (new) in your scratchpad directory, then pipes that file into
`gx tickets section <project:epic> "Review findings" -`. Write `- [x] No findings` if there are none.
You add each extra or harmless rare case that the reply names to the spec's `### Left out`, extras first. Then set `--design-step review`.
Name its commands in the brief: `gx tickets show <project:epic>` for the map,
`gx tickets show <project:epic> --section Resolution` for the ticket resolutions and that section
command. Also name `gx tickets root` for `<root>` and give `<map-slug>` (the map's bare epic slug),
so the rubric can find `choices.md`. Tell it to read large files one at a time with Read, not a shell command. Add the
[review file rule](#review-file-rule) and the [live database rule](#live-database-rule) to the brief.

## Step 6: grill the findings

Set `--design-step grill-findings`. A finding off the [asking list](asking.md#when-to-ask) is not
asked: apply its fix and check its box in the same step, with a "(default)" tag on a defaulted
finding's resolution. Add each such choice to the [choice list](asking.md#the-choice-list) in the
same step. Then run a `gx-grilling` session on the unchecked findings that are on the
list, resident in this same run. Each unchecked
claim box adds its [claim card](claims.md#claim-cards); with no unchecked finding, the round holds only the
claim cards; check each claim box in the step that takes its reply, as the claim cards say. With no card left in a round, go on without waiting. A fix that rests on a new fact adds it to the claim list as a new claim. Amend
`docs/specs/<epic>.md` as each finding resolves, as [amend-spec.md](amend-spec.md) says.
Check each finding off with
`gx tickets section <project:epic> "Review findings" -`. Write a one-line resolution after each
checked finding. The line names the search terms used for
[amend-spec.md](amend-spec.md). Add the marker `(stories/scope changed)` when the fix added or removed user
stories or changed scope. Do not `/clear` between rounds. When every finding is checked, go back
to "Detecting the next step", unless the mock rule below ends the run.

**Mock rule.** Stored mocks are in `<root>/<map-slug>/mocks/`:
the files directly in `mocks`, never `picks`. The rule applies when a
finding changes what a stored mock shows (any visible change to a state or part, wording
included), or adds a screen element to a mocked screen that the mock lacks.

- Do not edit the stored mock in this step. The person approves the new look in a `prototype` map
  ticket, with `--type prototype` and the `wayfinder:prototype` label.
- File one ticket per affected mock file, after all findings of the batch are grilled and
  recorded. Its `## Question` names the findings, the stored mock path, and the states and
  elements that change.
- The `## Question` also says that the replacement mock keeps every approved state of the old
  file, changed or not. [UI.md](../gx-prototype/UI.md) deletes the old file when a new one
  replaces it.
- Still amend the behaviour part of the finding in the spec now. Check the finding off with a
  resolution that names the filed ticket.
- Then set `--design-step resolve-tickets --allow-backward` and end the run with the run-end
  line. The next run matches step 3. Never resolve that ticket in the run that filed it.
- One exception: a note on the Final review reworks the mock in the same run with no map ticket, as
  [final-review.md](final-review.md#mock-rework) says.

## Step 6a: second review

Run `gx agent context-window --fits review`; on
stop, end the run. Otherwise move back with `gx tickets set <project:epic> --design-step review
--allow-backward` and dispatch the second design-review subagent (model from `gx agent model strongest`). Give it the first checklist
with its resolutions and the full spec. It checks only the changed stories and scope and what
they affect, and writes the findings as a checklist to `design-review-2.md` (new) in your
scratchpad directory, then pipes that file into `gx tickets section <project:epic>
"Re-review findings" -`. It may write `- [x] No findings`.
Name its commands in the brief: `gx tickets show <project:epic>` for the map (it holds the first
checklist) and that section command. Name `gx tickets root` for `<root>` and give `<map-slug>` too,
for `choices.md`. Tell it to read large files one at a time with Read, not a
shell command. Add the [review file rule](#review-file-rule) and the
[live database rule](#live-database-rule) to the brief.

## Step 6b: grill the re-review findings

Set `--design-step grill-findings`, then run
one `gx-grilling` round on the unchecked re-review findings, resident in this same run, checking each off as in step 6, its
off-list rule and mock rule included. Every amendment follows [amend-spec.md](amend-spec.md). When this
round filed a `prototype` ticket, end the run as the mock rule says, so the ticket resolves before
step 7. Otherwise go back to detection, even if this round changes stories again.
Never run a third review. The one exception is the
[focused re-review](final-review.md#focused-re-review) of a Final review note.

## Step 6c: claim check, pass 2

Every review fix is in, so check the claims they
added or changed: report the step as `grill-findings`, leave `design_step` as it is, and run
pass 2 as [claims.md](claims.md) says. Its wrong claims with a listed fix are unchecked boxes, so
detection then matches step 6 for one more round before create-tickets. There are never more than two passes.

## Live database rule

Each design-review brief (steps 5 and 6a) also says: "Never open a live `.db` file: the sandbox
refuses it. `cp` it to your scratchpad directory first, with its `-wal` and `-shm` files if they
exist, and open the copy with `sqlite3 -readonly <copy>`. Copy once per run and reuse the copy: a
large DB costs disk and time."

## Review file rule

Each design-review brief (steps 5 and 6a) says: "If the write is refused, do not retry under another
name and do not write through the shell. Reply with the whole checklist as text." When a reply holds
the checklist, save that reply to the step's review file with a file write (Write), unchanged: no
trimming, rewording, summarizing or reordering. Then pipe that file into the section the step names
("Review findings" or "Re-review findings").
