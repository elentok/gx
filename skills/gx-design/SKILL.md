---
name: gx-design
description: >-
  Walk one epic from idea to handoff: chart and resolve a wayfinder map, draft and
  review a spec, then publish the Design's Slices. Detects the next step from tracker state; run
  `/gx-design <epic>`, or `/gx-design <epic/NN>` to resolve one map ticket. Manual.
disable-model-invocation: true
---

# gx Design

Follow the [Shell rules](../gx-shell-rules.md).

`/gx-design <epic>` drives one epic from idea to a handed-off implementation epic. The tracker is
always gx's local tracker, and the destination is always a spec: this skill never implements or
touches code. `<epic>` is `<project:epic>`, or a bare epic slug in the current project. A ticket
address (`<project:epic/NN>`, or `<epic/NN>`) names the epic plus one map ticket to work: see step 3.
Read [gx-tracker-maps.md](../gx-tracker-maps.md) (the Map epics section) before your first write to
the map or a map ticket. [gx-local-tracker.md](../gx-local-tracker.md) is the lookup for a ticket
command this skill does not name; skip it otherwise. Don't restate either here.

Each run inspects tracker and disk state and runs the next step: the detection list below is the
state machine. The map's `design_step` field is what Progress shows. This skill moves it with
`gx tickets set <project:epic> --design-step <step>`:

- `chart` when it charts a map (step 1).
- `resolve-tickets`, `spec`, `review`, `grill-findings` and `create-tickets` in steps 3 to 7.
- `branch` when it creates the first Slice's branch (step 8).
- `done` only when this run itself closes the map. Reporting the Design's Slices (step 9) does not.
- A move to an earlier step needs `--allow-backward`. Pass `--allow-backward` only for a review finding that becomes a map ticket
  (steps 5, 6 and 6b), for a map ticket opened after the spec exists (step 3),
  for the run-end `--design-step resolve-tickets` call when the next step is a map ticket and the spec file exists,
  and for the move back to `review` for the second review (step 6a), never for any other move.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.
Give this rule to every subagent you dispatch. The claim checker's prompt is fixed: it gets the pasted shell block ([claims.md](claims.md)), not this rule's text.

## Prefer the correct fix

ralph-loop builds the final design without a person watching, so a slower fix costs agent time,
not the person's time. When a choice is between a quick fix (a workaround, a special case, a patch
on the symptom) and a slower fix that is clean and correct (it fixes the cause, or puts the logic
where it belongs), pick the correct fix. This applies to every recommended answer in a grilling
round, every map ticket Resolution, every implementer's choice and self-decided question in the
spec, and every ticket in the breakdown. Pick the quick fix only when the person asks for it, and
then record the reason in the spec. [The value test](asking.md#the-value-test) and simplicity decide
what is built, this rule decides how a needed part is built, and between two clean solutions the one
with less code wins.

## Calling other skills

Every call between bundled skills is a relative link to the callee's `SKILL.md`: read it (file read) and
follow it inline, or hand a subagent the same link. Wherever a step says "follow gx-wayfinder's…"
or "follow gx-to-spec's…", that means [gx-wayfinder](../gx-wayfinder/SKILL.md) and
[gx-to-spec](../gx-to-spec/SKILL.md). Never invoke them as skills by name (Skill tool).

## Asking questions

[asking.md](asking.md) says which choices go to the person and which you decide alone. Read it
before the first question or decision of the run.

Whenever you grill the person (gx-wayfinder's Destination and frontier grilling, a HITL ticket
(a prototype ticket is one, though it is not a grilling ticket), the
provisional Destination, the review), read [gx-grilling](../gx-grilling/SKILL.md)
and [gx-unslop](../gx-unslop/SKILL.md) first, and print each round in the format `gx-grilling`
defines. Read [gx-domain-modeling](../gx-domain-modeling/SKILL.md) first too for the Destination
grilling (steps 1 and 2). In any other round, read it when a question turns on what a domain term
means, or before you edit `GLOSSARY.md` or record an ADR. gx marks the session
Actionable itself when it sees a round, so call nothing to raise it.

Never run `gx tickets ask` in this session, even on a HITL map ticket, and ignore the
announce-and-stop wording that names it. The Design page shows a question only from a printed round.
`ask` writes to the ticket's log, and a map ticket you claimed by hand is never paused, so no UI
would show it.

Every question to the person is a round, not only the occasions listed above. That includes the
question that ends a prototype or mock ("Is B the right pick?", "Which look should the Agent build?"): print
it as a `❓ **Q1**` card with a `gx-question` block, after the link to the mock. Give a mock or spec file the person must open as a `gx files url <path>` link, and never start an HTTP server. Every UI mock follows [MOCK.md](../gx-prototype/MOCK.md). A question in plain
prose gets no card, so the person sees only the chat and gx never marks the session Actionable.
The turn that hands over a grilling ticket's checklist also ends with a card, asking whether the work is done.

### Keeping the mock current

Check the mock's state list twice:

- **Before approval.** List the states and controls from the current app and the decisions so far, before the person approves the look. Ask about a mock only after it covers that list and passes [named states and controls](../gx-prototype/UI.md#named-states-and-controls).
- **After the spec.** Compare the finished spec with the mock, as [gx-to-spec](../gx-to-spec/SKILL.md) says at its Mock states list.

At ticket creation (step 7), before any ticket exists, bring the prototype branch up to date with main and save the mock again ([UI.md](../gx-prototype/UI.md#from-a-route)) to a new file beside the old one. The old file is kept. Compare the two:

- A difference that a named main commit explains is kept. The run's summary reports it, with links to both mocks.
- Every other difference, and every lost approved part, is a question to the person.

Then point the spec's Mock states lines at the mock that now stands. The
[Final review](final-review.md) card follows, after the draft.

The `gx-question` block is YAML with a `type` key (`yes-no` or `options`; the denied probe round below uses `text`), never JSON and never
free fields such as `id`, `question` or `recommendation`. The format is in
[gx-tracker-questions.md](../gx-tracker-questions.md) "The question block"; the block holds no question text key. A block with unknown fields
does not parse and the question loses its buttons. In an `options` block, `recommended` must be the
option's `id` exactly as written (for example `a`, not the label's letter `A`).

The questions must be the last thing in the turn: no tool call, and no text, after them. The UI can
hide earlier text of a turn once later tool calls or text follow it, so questions printed before a
trailing call go unseen. Never pad the end with a tool call or a closing line.

**Denied research probe.** When research reports a denied probe, follow gx-research's
[Denied probe](../gx-research/SKILL.md#denied-probe), and for a map ticket gx-wayfinder's
[Denied probe](../gx-wayfinder/SKILL.md#denied-probe). The request is a round with a `gx-question`
block of `type: text`, never `gx tickets ask`. First finish the other work of the run, including the
`--design-step` and commit steps of [After every run](#after-every-run). Then print the round as the
last thing in the turn. It ends the run in place of the run-end line, so auto-advance does not start
the next session before the Person reads it. This applies in the charting run too, and a research
ticket waiting this way stops the chain.

## Detecting the next step

First run `gx agent link <project:epic>` (the ticket address, when given one). The Agents tab then
marks the session as a design run. Outside a gx session it prints a note and does nothing; report
that note to the person.

Then settle where the run works, in this order. Edit nothing until it is settled.

1. **After Branch.** The map is after Branch when its `design_step` is `branch` or `done`, or any of the
   Design's Slices has its stored branch (the server's rule).
   - **Slices.** The `slices:` field in the frontmatter of `$(gx tickets root)/<epic>/ticket.md`
     (`gx tickets show --json` refuses an epic address) lists each Slice's epic and branch, in
     order. The **first Slice** is its first entry. A **split** Design has 2 or more Slices.
   - **Empty list.** It stands for the Slices the draft manifest plans: the `slices[].epic` names in
     `$(gx tickets root)/<epic>/drafts/manifest.yaml`. Each branch is the Design's branch (the map's
     `branch_name`, else `<epic>`) plus what follows `<epic>` in the epic name (`-impl-2`). With no
     manifest, or one that plans no Slice name, it stands for one Slice, the epic `<epic>-impl`.

   On `<epic>-design`, read `design_step` and the Slices, then run `git branch --list <branch>` for
   each Slice's branch (empty output means the branch is missing; any line, even with
   `*` or `+`, means it exists). Elsewhere, read `after_branch` from the
   `gx designs worktree <project:epic> --json` output (step 3 below). If after Branch: go to step 9 when
   a Slice epic exists, else stop with a message that the design is past Branch and
   no Slice epic exists. Edit nothing either way.
2. **No map yet.** For `/gx-design <epic> <idea>`, first check that no `<epic>-design` epic exists
   (`gx tickets epics`). If one does, stop with a message that it clashes with the design branch
   name, and create nothing. Otherwise create the map (step 1's "No map epic" writes it to the
   tracker, not the repo), then continue here.
3. **Branch check.** Check the run is on `<epic>-design` (`git branch --show-current`). If not (for
   example a plain Claude session in the trunk checkout), run `gx designs worktree <project:epic> --json`.
   It makes the design worktree if needed and rebases it onto trunk. Use its `path` as the
   worktree. Report its `note` (why a rebase was skipped), if any.

From here on, **never `cd` and never edit the trunk checkout**:

- Every git command is `git -C <worktree> …`. Every file path is absolute under `<worktree>`.
- Detection checks `docs/specs/<epic>.md` and the ADRs under `<worktree>`, not the trunk checkout.
- Every subagent (gx-to-spec, the design reviews, gx-to-tickets) gets `<worktree>`'s absolute path,
  this rule, and the "Prefer the correct fix" section. The claim checker's prompt is the exception:
  see "Claim check" in [claims.md](claims.md).
- When the worktree is outside the start folder (bare repos), Claude may ask for permission on the
  first edits. Tell the person to allow them.
- The server does not see a plain session, so it can remove the worktree mid-run. Before the run-end
  commit, run `gx designs worktree <project:epic> --json` again if `<worktree>` is gone. There is no lease.

Read the map with `gx tickets show <project:epic>`. Its output ends with the ticket list (number,
status, title), so detection needs no `--brief` call. Run `gx tickets epics --maps` only when this
print finds no epic (step 1's "No map epic").

**Initiative check** (a lead-in, not a numbered step). For a map with `initiative:`, at the start of
every run read the Initiative's Destination, this map's own Milestone entry (the map's `milestone:`
slug), the Assumptions and the deferred items. Read each with its own
`gx tickets section <project:initiative> <heading>` call (`Destination`, `Milestones`,
`Assumptions`, `Deferred`), never the whole Initiative: its `## Initial prompt` is long and no step
here uses it. If
the link does not resolve (the Initiative is missing, the Milestone slug is unknown, or the
Milestone's linked Design is not this map's own slug), stop, name the broken link and do nothing
else. Check only this map's own link, not the other Milestones. gx-design never edits the
Destination, the Milestone list or any Assumption, never edits the Initiative's other sections, and
never formats an Initiative line or edits the Initiative with `gx tickets section`: it uses the
`gx initiatives` verbs only. A map with no `initiative:` behaves as it always did.

Evaluate in order; run the first match. Steps 4 to 8 keep their instructions in files next to
this one (`spec.md`, `review.md`, `slices.md`). Read a step's file only when detection picks that
step, then follow it.

At each detection, including after a chain, report the step it starts with
`gx agent step <step> [--title "<ticket title>"]`. Use the step name from the list above; pass
the ticket title during `resolve-tickets`.

1. **The map has no `## Destination`** → report the step as `chart`. The same holds for a map
   seeded and never charted: it has `initiative:`, `design_step` is `chart` (or unset), no tickets
   and no Decisions so far section, even though it has a Destination. Read `## Initial prompt` as the
   loose idea. Read every image listed under `Images:` in `## Initial prompt` before charting, then
   follow gx-wayfinder's "Chart the map" ([CHART.md](../gx-wayfinder/CHART.md), after gx-wayfinder's
   SKILL.md) into the existing map, including its Destination grilling. After charting, end the run
   with the run-end line: never chain into a later step in this run.
   - **Seeded prompt.** In a map with `initiative:`, the Milestone goal, tested Assumptions and open
     deferred items seeded into `## Initial prompt` are candidates, not decisions. In a seeded map
     the Destination is the Milestone goal, a candidate too: chart as usual and grill it (confirm or
     sharpen it). Before the first scope or naming question, read the in-flight sibling Designs of
     the same Initiative (from the Milestones list), so a decided question is not asked again.
   - **Too big.** Judge the size during Chart, before anything is written into the map, so no
     Destination and no ticket exists when you ask. There is no threshold: ask when your original
     prompt is too big for one reviewable PR. Say "your original prompt" to the person.
     - **No promote.** A map that already has a Destination or tickets never offers Promote to
       Initiative. In a Design with `initiative:`, offer none either: tell the person to narrow this
       Milestone by answering "later" for the excess, and never point to `/gx-initiative`, because
       reshaping is allowed only at a Gate.
     - **The card.** In a plain Design, print one `options` card, as
       [Asking questions](#asking-questions) says, with the ids `promote`, `narrow` and `whole`,
       and `recommended: promote`. The answers are **Promote to Initiative** (recommended),
       **Narrow this Design** and **Keep it whole**. There is no answer that only stops. The card
       waits: nothing is promoted until the person answers.
     - **Card content.** Say why your original prompt is too big. List the suggested Milestones, a
       name and one line each. Say that Promote to Initiative deletes this Design and starts a new
       session. Each Milestone cuts through every layer and brings a deliverable result of its own,
       never one layer of the system.
     - **Promote to Initiative.** Do nothing else first, not even a commit. Write your findings with
       a file write to a temporary file outside `<worktree>`: why your original prompt is too big,
       the suggested Milestones, and the facts you checked in the code, each with its source. Then
       run `gx designs promote <project:epic> --findings - --json < <findings-file>` and read the
       JSON fields.
     - **Narrow this Design.** On this answer, ask for a smaller goal and list the rest as out of
       scope. The answer on the card names any costly, low-value part as the first thing to cut
       ([A smaller version](asking.md#a-smaller-version)).
     - **Keep it whole.** On this answer, continue charting.
     - **Refused** (`refused: true`). Show the reason and the message, then ask again with only
       those two answers, Narrow and Keep.
     - **Promoted** (`epic_created: true`). This is a success even with a `start_error`. If your
       session is still running, the server did not start it: report the Initiative and the new
       session, or the start error, and end the run. Do not tell the person to run a command.
     - **Already deleted** (`reason: promote-design-deleted`, or any error that says the Design is
       already deleted). This is never a refusal: report the message, do not ask again, and end the
       run the same way.
     - **After the delete.** In both of the last two outcomes the worktree is deleted, so do not
       touch the deleted worktree. Neither the commit before the run-end line
       ([After every run](#after-every-run)) nor the `gx designs worktree` call for a missing
       `<worktree>` ([Detecting the next step](#detecting-the-next-step)) applies, and no
       `--design-step` is set. End with the usual run-end line. Its `Next:` text names no command, for
       example "the shaping goes on in the new session".
   - **Scope questions.** See "Scope answers" below.
   - **Tiers.** The charting session runs on the strongest tier. Its subagents follow the tier list,
     not the session: `gx agent model strongest` for the design reviews, `gx agent model worker`
     for gx-to-spec, gx-to-tickets and gx-research (gx-to-tickets runs inline, so there the tier is
     for its ticket writers). Research tickets spawned while charting also use
     `gx agent model worker`. Pass the output's first word as `model` and its second word, if any, as
     `reasoning_effort` (see [Skill conventions](../gx-local-tracker.md#skill-conventions)).
   - **No map epic** (`gx tickets epics --maps` doesn't list it): a direct invocation. Text after the
     epic address in `/gx-design <epic> <idea>` is the idea; without it, ask for the idea first.
     Write the map as the "Chart" operation in [gx-tracker-maps.md](../gx-tracker-maps.md) says
     (`kind: map`, `design_step: chart`, body holding only `## Initial prompt` with the idea text). That map has no Destination, so go on
     with the chart step above.
2. **`destination_unconfirmed: true`** → follow `gx-grilling` on the Destination alone, then clear the
   flag with `gx tickets set <project:epic> --destination-unconfirmed false`. Then end the run with
   the run-end line: never chain into step 3 in this run. If the grilling changed the Destination
   enough that seeded tickets must change, rework them first.
3. **Open tickets, or a non-empty `## Not yet specified`** → resolve one map ticket: read
   [ticket.md](ticket.md) and follow it. Pick the ticket first:
   - Given a ticket address, resolve that ticket. gx starts each Continue run on the address of a
     ticket it just claimed. If the ticket is done, or its `blocked_by` are not all closed, say so
     and stop. When step 1 or 2 matches first, run that step instead and name the ticket in the
     "Next:" line.
   - Otherwise take the first frontier ticket. Skip claimed tickets.
   - When no map ticket is open and `## Not yet specified` is non-empty, turn its questions into map
     tickets before you ask the person anything. File one ticket per decision with `gx tickets add`,
     as the Child ticket operation in [gx-tracker-maps.md](../gx-tracker-maps.md) says. Take
     `--type` and the `wayfinder:<type>` label from gx-wayfinder
     [Ticket Types](../gx-wayfinder/SKILL.md#ticket-types). Give each a short slug that names the
     question and does not start with `spec-round-`. Remove each graduated patch from the section.
     Remove a patch that Decisions so far already answers, with no ticket. Then end the run: later
     runs resolve the tickets as normal frontier tickets, so each keeps its own grilling round,
     Resolution and Decisions so far line.
   - Each map ticket resolves in its own run: a run never chains into a second map ticket, except
     the research tickets [ticket.md](ticket.md) lets it take together. After the last map ticket
     closes, the next run starts the spec step (step 4).
4. **No `docs/specs/<epic>.md`** → read [spec.md](spec.md) and follow "Step 4".
4a. **The map has a `## Claim list`, no `pass-1.md` and no `## Review findings`** → read
   [spec.md](spec.md) and follow "Step 4a".
5. **No `## Review findings` section on the map** → read [review.md](review.md) and follow
   "Step 5".
6. **Unchecked findings** or an unchecked box in the map's `## Claim list` → read
   [review.md](review.md) and follow "Step 6".
6a. **Every review finding is checked, at least one has the `(stories/scope changed)` marker, and the
   map has no `## Re-review findings` section** → read [review.md](review.md) and follow "Step 6a".
6b. **Unchecked findings in `## Re-review findings`** → read [review.md](review.md) and follow
   "Step 6b".
6c. **`pass-1.md` exists and no `pass-2.md`** → read [review.md](review.md) and follow "Step 6c".
7. **No first Slice epic, and neither findings section has an unchecked finding**, or
   `design_step` is `create-tickets` and the first Slice epic is still `draft` → read
   [slices.md](slices.md) and follow "Step 7".
8. **No first Slice branch** (`git -C <worktree> branch --list <first-branch>`, where
   `<first-branch>` is the first Slice's branch: empty output means the
   branch is missing; any line, even with `*` or `+`, means it exists) → read
   [slices.md](slices.md) and follow "Step 8".
9. **Otherwise** → report each Slice in list order (item 1) and stop. The person queues them from the web Queue. Give the spec or mock path as a `gx files url <path>` link, and never start an HTTP server.

## Scope answers

In a map with `initiative:`, every scope question gx-design grills (a Destination or frontier
round that decides whether an item is in this Milestone, and the spec-round questions) has three
answers:

- **In** this Milestone.
- **Later** in a named Milestone, with a reason. Name one of the Initiative's Milestones, or
  `unplaced` when no Milestone fits (never edit the Milestone list). Run
  `gx initiatives deferred add <project:initiative> <item> --to <milestone|unplaced> --why <reason>
  --from <this Design>`. Then add one pointer line under the map's `## Out of scope`, "deferred to
  <milestone>, see the Initiative", with `gx tickets section --append <project:epic> "Out of scope" -`.
  Never write the section without `--append`: that replaces it and erases earlier lines. The one
  exception is [the spec step](spec.md#step-4-draft-the-spec)'s move of the "Left out" lines.
- **Out**, with a reason. It stays on the map's `## Out of scope` only and is never copied to the
  Initiative.

An open deferred item seeded into the first prompt keeps its In, Later or Out answer: never put it
under "Left out" ([the value test](asking.md#the-value-test)).

Bugs and ideas found after something ships keep going to `follow-ups`, not to the Initiative. A
plain Design keeps today's wording.

## Item states

In a map with `initiative:`, after the spec is written (step 4), and again after any review finding
(steps 6 and 6b) or later map ticket (step 3) that changes an item's answer, set each open
deferred item for this Milestone with `gx initiatives deferred set <project:initiative> <item>
--state taken` (the spec put it in), or re-defer it with `--to <milestone|unplaced> --why <new
reason>`. A seeded deferred item answered **Out**, by a scope answer or by picking
[the smaller version](asking.md#a-smaller-version), is set with `--state dropped --why <reason>`.
A part that was never a deferred item is not copied to the Initiative. The item states then match
the spec's last version.

## Researching existing UI behavior

When a map ticket or the spec depends on how the web UI behaves today, read
[gx-ui-check](../gx-ui-check/SKILL.md) and follow it inline to see it in a running fixture. Don't
guess from the source, and don't invoke it as a skill by name (Skill tool).

## After every run

Start a fresh session between runs (`/clear` in Claude, `/new` in Codex). The run that just ended
is not the place for the next one, except where a step says to continue.

Steps 1, 2 and 3 (charting, Destination confirmation and a map ticket) end the run. Every other
step chains by the same check. After a step finishes, run detection to find the next step. When it
is a map ticket, end the run: gx claims the ticket and starts it in a fresh session. Otherwise run
`gx agent context-window --fits <next step>`. On exit 0, chain: go back to "Detecting the
next step" in the same session. On exit 1 or an error, end the run with the run-end line below;
the server's auto-advance starts the next step in a fresh session. The last output line of the
check is the verdict word, `fits` or `stop`, so no `echo` of the exit code is needed.

Set `--design-step` to the step the next run starts, with
`gx tickets set <project:epic> --design-step <step>`, before printing the run-end line. When
the next run starts at step 4 and no draft exists, leave `design_step` where it is: step 4 sets
`spec` after it writes the draft. When the next run is a map ticket: for a next map ticket with a spec on disk, add `--allow-backward`
(`design_step` is `spec` or later); with no spec, skip the call. In both cases, report any error from this call in the run-end output.

Before the run-end line, commit every edit in `<worktree>` on `<epic>-design`
(`git -C <worktree> add -A`, then commit). The message starts with `<epic>:`. Skip it when the
worktree has no changes, or when the run stopped before the branch check.

End with one line:

```
✅ <what ran>: <what happened this run>. Next: <what to do next>
```

Examples:

```
✅ Resolve tickets: resolved ticket 04-foo. Next: start a fresh session (/clear in Claude, /new in Codex), run /gx-design <epic> in Claude or $gx-design <epic> in Codex
✅ Create tickets: epics <epic>-impl-1, <epic>-impl-2 created as the Design's Slices. Next: queue the Design's Slices from the web Queue
```

A line for created tickets names every Slice epic in list order.

A run with a [denied research probe](#asking-questions) ends with its round, not with this line.

`Next:` only marks that the run ended: gx reads no phase from the text after it. This line must be
the last output of the turn. gx reads it and raises the session as Actionable itself, so call
nothing to raise it.
