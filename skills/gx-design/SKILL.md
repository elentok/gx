---
name: gx-design
description: >-
  Walk one epic from idea to handoff: chart and resolve a wayfinder map, draft and
  review a spec, then publish the Design's Slices. Detects the next step from tracker state; run
  `/gx-design <epic>`, or `/gx-design <epic/NN>` to resolve one map ticket. Manual.
disable-model-invocation: true
---

# gx Design

`/gx-design <epic>` drives one epic from idea to a handed-off implementation epic. The tracker is
always gx's local tracker, and the destination is always a spec: this skill never implements or
touches code. `<epic>` is `<project:epic>`, or a bare epic slug in the current project. A ticket
address (`<project:epic/NN>`, or `<epic/NN>`) names the epic plus one map ticket to work: see step 3.
Read
[gx-local-tracker.md](../gx-local-tracker.md) for the ticket commands and
[gx-tracker-maps.md](../gx-tracker-maps.md) for the Map epics section; don't restate them here.

Each run inspects tracker and disk state and runs the next step: the detection list below is the
state machine. The map's `design_step` field is what Progress shows. This skill moves it with
`gx tickets set <project:epic> --design-step <step>`:

- `chart` when it charts a map (step 1).
- `resolve-tickets`, `spec`, `review`, `grill-findings` and `create-tickets` in steps 3 to 7.
- `branch` when it creates the first Slice's branch (step 8).
- `done` only when this run itself closes the map. Reporting the Design's Slices (step 9) does not.
- A move to an earlier step needs `--allow-backward`. Pass `--allow-backward` only for a review finding that becomes a map ticket
  (steps 5, 6 and 6b), for a map ticket opened after the spec exists (step 3)
  and for the move back to `review` for the second review (step 6a), never for any other move.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.
Give this rule to every subagent you dispatch, except the claim checker, whose prompt is fixed.

## Prefer the correct fix

ralph-loop builds the final design without a person watching, so a slower fix costs agent time,
not the person's time. When a choice is between a quick fix (a workaround, a special case, a patch
on the symptom) and a slower fix that is clean and correct (it fixes the cause, or puts the logic
where it belongs), pick the correct fix. This applies to every recommended answer in a grilling
round, every map ticket Resolution, every implementer's choice and self-decided question in the
spec, and every ticket in the breakdown. Pick the quick fix only when the person asks for it, and
then record the reason in the spec.

## Calling other skills

Every call between bundled skills is a relative link to the callee's `SKILL.md`: read it (file read) and
follow it inline, or hand a subagent the same link. Wherever a step says "follow gx-wayfinder's…"
or "follow gx-to-spec's…", that means [gx-wayfinder](../gx-wayfinder/SKILL.md) and
[gx-to-spec](../gx-to-spec/SKILL.md). Never invoke them as skills by name (Skill tool).

## Asking questions

Whenever you grill the person (gx-wayfinder's Destination and frontier grilling, a HITL ticket
(a prototype ticket is one, though it is not a grilling ticket), the
provisional Destination, the review, the create-tickets quiz of step 7, when it runs), read [gx-grilling](../gx-grilling/SKILL.md),
[gx-domain-modeling](../gx-domain-modeling/SKILL.md) and [gx-unslop](../gx-unslop/SKILL.md) first,
and print each round in the format `gx-grilling` defines. gx marks the session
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

The `gx-question` block is YAML with a `type` key (`yes-no` or `options`; the denied probe round below uses `text`), never JSON and never
free fields such as `id`, `question` or `recommendation`. The format is in
[gx-tracker-questions.md](../gx-tracker-questions.md) "The question block". A block with unknown fields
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
  see "Claim check".
- When the worktree is outside the start folder (bare repos), Claude may ask for permission on the
  first edits. Tell the person to allow them.
- The server does not see a plain session, so it can remove the worktree mid-run. Before the run-end
  commit, run `gx designs worktree <project:epic> --json` again if `<worktree>` is gone. There is no lease.

Read the map with `gx tickets show <project:epic>`.

**Initiative check** (a lead-in, not a numbered step). For a map with `initiative:`, at the start of
every run read the Initiative with `gx tickets show <project:initiative>`: its Destination, this
map's own Milestone entry (the map's `milestone:` slug), the Assumptions and the deferred items. If
the link does not resolve (the Initiative is missing, the Milestone slug is unknown, or the
Milestone's linked Design is not this map's own slug), stop, name the broken link and do nothing
else. Check only this map's own link, not the other Milestones. gx-design never edits the
Destination, the Milestone list or any Assumption, never edits the Initiative's other sections, and
never formats an Initiative line or edits the Initiative with `gx tickets section`: it uses the
`gx initiatives` verbs only. A map with no `initiative:` behaves as it always did.

Evaluate in order; run the first match.

At each detection, including after a chain, report the step it starts with
`gx agent step <step> [--title "<ticket title>"]`. Use the step name from the list above; pass
the ticket title during `resolve-tickets`.

1. **The map has no `## Destination`** → report the step as `chart`. Read `## Initial prompt` as the
   loose idea. Read every image listed under `Images:` in `## Initial prompt` before charting, then
   follow gx-wayfinder's "Chart the map" into the existing map, including its
   Destination grilling. After charting, end the run with the run-end line: never chain into a later
   step in this run.
   - **Seeded prompt.** In a map with `initiative:`, the Milestone goal, tested Assumptions and open
     deferred items seeded into `## Initial prompt` are candidates, not decisions.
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
       scope.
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
3. **Open tickets, or a non-empty `## Not yet specified`** → follow gx-wayfinder's "Work through the
   map", resolving one frontier ticket at a time. Skip claimed tickets.
   For a `grilling` ticket, load the skills named under "Asking questions" before the first
   question. Each ticket keeps its own grilling round, Resolution and Decisions so far line.
   When you record a Resolution, rewrite any Note it supersedes, as that section says.
   - When no map ticket is open and `## Not yet specified` is non-empty, turn its questions into map
     tickets before you ask the person anything. File one ticket per decision with `gx tickets add`,
     as the Child ticket operation in [gx-tracker-maps.md](../gx-tracker-maps.md) says. Take
     `--type` and the `wayfinder:<type>` label from gx-wayfinder
     [Ticket Types](../gx-wayfinder/SKILL.md#ticket-types). Give each a short slug that names the
     question and does not start with `spec-round-`. Remove each graduated patch from the section.
     Remove a patch that Decisions so far already answers, with no ticket. Then resolve the tickets
     as normal frontier tickets, so each keeps its own grilling round, Resolution and Decisions so
     far line.
   Each map ticket Resolution ends with a claim list: each claim, its proof (a file, a command or a
   probe) and the commit it was read at. A claim is a statement about current code or behaviour that
   the decision rests on. With none, write "none".
   Given a ticket address, resolve that ticket instead of the first frontier ticket. If it is not
   open, or its `blocked_by` are not all closed, say so and stop. A ticket address picks only the first ticket;
   after it closes, the run chains to the frontier. When step 1 or 2 matches first, run that step instead and
   name the ticket in the "Next:" line. Set `--design-step resolve-tickets` before resolving the ticket.
   - When `docs/specs/<epic>.md` exists, the ticket was opened after the spec: add `--allow-backward`
     to that command. After you record the Resolution, amend the spec with the answer before the run
     moves on, as [Amending the spec](#amending-the-spec) says. When the map has a `## Claim list`,
     add the ticket's claims to it, and settle the claim whose probe this ticket was. Detection then
     picks the next step.
   - After a map ticket closes, chain to the next frontier ticket while the `--fits` check passes
     with the map-ticket growth (see "After every run").
   - Grilling and research tickets chain. A checklist grilling ticket is one whose `## Question`
     names manual work the person must do. A chain never enters a prototype or checklist grilling ticket:
     end with the run-end line just before it. A run that starts on one ends after it.
   - The last map ticket closing chains into the spec step (step 4) when the budget allows.
4. **No `docs/specs/<epic>.md`** → first list the unrun behaviours: each behaviour a decision rests
   on that has no source, as [Sourced facts](../gx-grilling/SKILL.md#sourced-facts) says. Print the
   list, or "none". When it has entries, file their probe tickets and end the run with the run-end
   line, so the next run matches step 3. Otherwise dispatch a subagent (model from `gx agent model worker`) to read [gx-to-spec](../gx-to-spec/SKILL.md) and follow it. Seed it with
   the map body (Destination, Decisions so far), the map epic and the address of every closed map
   ticket. List the addresses with `gx tickets show <project:epic> --brief`; do not paste ticket
   bodies into the brief.
   Also seed it with the list of stored mocks under `<root>/<map-slug>/mocks/`. `<map-slug>` is the
   map's bare epic slug, with no `project:` part: `<root>` already ends in the project folder.
   Name its commands in the brief: `gx tickets show <project:epic>` for the map,
   `gx tickets show <project:epic/NN>` for a ticket and `gx tickets root` for `<root>`. Tell it to
   read every closed map ticket in full, because a decision lives only in its ticket. When a
   Resolution points to a linked research file, it reads that file too. For a file on a
   `research/<name>` branch it runs `git show <branch>:<path> > <scratchpad file>` in one call,
   without a checkout, then opens that file with Read (to read one section, find the heading's
   line in the saved file and Read from there). Never print the file to the shell. This redirect
   only copies a committed file, so the edit-only rule allows it. Tell it to
   read large files one at a time with Read, not a shell command.
   Also tell it about the map's `## Writer notes` section: when the map has one, it reads that
   first and follows [gx-to-spec](../gx-to-spec/SKILL.md) for what it may skip. Closed map tickets
   are still read in full.
   The spec is where the map's gaps first show, so tell the subagent to sort
   every fact the map never decided:
   - **Implementer's choice** (a name, a config key, an internal marker only): the spec says the
     implementer picks it, and moves on.
   - **Design question** (behaviour, scope, parity, which runners or harnesses it covers): the
     subagent writes no spec and returns the questions instead.
   - **Fact that needs a real run, a probe, a prototype or a proof of concept** (how a tool or
     process behaves): a design question, never an implementer's choice. The spec never says the
     implementer confirms, checks or verifies it; the impl epic starts with no open question.
   - **Sample text** (the wording of a `data-mock-sample` element in a stored mock): not a design
     question. The wording is a sample and not final. A behaviour that depends on the exact wording
     is still a fact that needs a real run, as the bullet above says.

   After it writes the spec, the subagent also saves the map's "Code areas" section and claim list,
   as gx-to-spec's "Save the code areas" and "Save the claim list" steps say. A redraft replaces
   both. A subagent that returns design questions writes neither the spec nor those sections; the one
   thing it does write is the `Writer notes` section, as gx-to-spec says. It
   plans no ticket list and no sizes, and writes no ticket plan file and no `blocked_by`.

   You, not the spec subagent, hand the spec to the person: give its path as a `gx files url <path>` link, and never start an HTTP server.

   If it returns design questions with suggested answers, grill the person in this same session
   (`gx-grilling`), then dispatch the subagent again with the answers. Continuing the same subagent
   is fine where the harness allows it. The returned questions are raw input: rewrite each under the
   [self-contained card rule](../gx-grilling/SKILL.md) before you print it.
   - **One round = one closed ticket.** Record each grilling round as one closed `grilling` map
     ticket with the slug prefix `spec-round-` (Question is the questions, Resolution is the
     answers) plus a Decisions so far line, appended as the Close operation in
     [gx-tracker-maps.md](../gx-tracker-maps.md) says. The next dispatch names these tickets
     with the other closed ones, so the writer reads the answers there. The `spec-round-` prefix is
     only for a round on design questions the spec writer returned. A grilling round on anything
     else, `## Not yet specified` questions included, never uses it.
   - **2-round cap.** Count the `spec-round-` tickets, so the count survives `/clear`,
     auto-advance and detours. A detour never resets it. A question too big for one round becomes
     the next round.
   - **A question in a note waits for the reply.** If a card's note asks a question instead of
     picking an option, answer it in this same session. The answer ends the turn with a new round
     or a confirm card, never with a `Next:` line: auto-advance would start the next session before
     the person reads the reply. This holds in the last round too. Only a reply that settles every
     open question may end the run.
   - **Before each redraft**, run `gx agent context-window --fits spec-redraft`. On a stop, end the run
     with the run-end line.
   - **From the third draft on**, the subagent decides new design questions itself and lists each
     in a `## Self-decided design questions` section of the spec: the question, the choice and
     the reason.
   - **Research or prototype.** Only a question that needs research or a prototype becomes an open
     probe map ticket, never a `grilling` one. Choose `research` or `prototype` by gx-wayfinder
     [Ticket Types](../gx-wayfinder/SKILL.md#ticket-types), for both `--type` and the
     `wayfinder:<type>` label. File it after the rest of its batch is grilled and recorded, then stop
     without a redraft: the next run matches step 3 and resumes the map. The held question follows
     [Sourced facts](../gx-grilling/SKILL.md#sourced-facts).
   - A spec never carries open design questions to the review.
   - Set `--design-step spec` only after the draft is written.
   - In a map with `initiative:`, after the spec is written follow "Item states" below. The
     spec-round questions use "Scope answers" below.
4a. **The map has a `## Claim list`, no `pass-1.md` and no `## Review findings`** → this is still the
   spec step: report it as `spec` and leave `design_step` at `spec`. Run pass 1 as "Claim check"
   says. A fix that changes a design decision is asked of the person now, before the review: a
   grilling round with the [claim cards](#claim-cards) of those fixes, recorded as one closed
   `grilling` map ticket with the slug prefix `claim-round-` plus a Decisions so far line, as the
   Close operation says. Check off the accepted boxes. Other fixes wait for the review round.
5. **No `## Review findings` section on the map** → dispatch a design-review subagent (model from `gx agent model strongest`) against the
   spec (rubric below). It writes the findings as a markdown checklist (`- [ ] …`) to
   `design-review-1.md` (new) in your scratchpad directory, then pipes that file into
   `gx tickets section <project:epic> "Review findings" -`. Write `- [x] No findings` if there are none. Then set `--design-step review`.
   Name its commands in the brief: `gx tickets show <project:epic>` for the map,
   `gx tickets show <project:epic> --section Resolution` for the ticket resolutions and that section
   command. Tell it to read large files one at a time with Read, not a shell command. Add the
   [review file rule](#review-file-rule) to the brief.
6. **Unchecked findings** or an unchecked box in the map's `## Claim list` → set `--design-step grill-findings`, then run a `gx-grilling` session on them, resident in this same run. Each unchecked
claim box adds its [claim card](#claim-cards); with no unchecked finding, the round holds only the
claim cards. A fix that rests on a new fact adds it to the claim list as a new claim. Amend
   `docs/specs/<epic>.md` as each finding resolves, as [Amending the spec](#amending-the-spec) says.
   A finding with no objection to its "(default)"
   resolution is checked off after the person's next reply. Check each finding off with
   `gx tickets section <project:epic> "Review findings" -`. Write a one-line resolution after each
   checked finding. Add the marker `(stories/scope changed)` when the fix added or removed user
   stories or changed scope. Do not `/clear` between rounds. When every finding is checked, go back
   to "Detecting the next step", unless the mock rule below ends the run.

   **Mock rule.** Stored mocks are the files under `<root>/<map-slug>/mocks/`. The rule applies when a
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
6a. **Every review finding is checked, at least one has the `(stories/scope changed)` marker, and the
   map has no `## Re-review findings` section** → run `gx agent context-window --fits review`; on
   stop, end the run. Otherwise move back with `gx tickets set <project:epic> --design-step review
   --allow-backward` and dispatch the second design-review subagent (model from `gx agent model strongest`). Give it the first checklist
   with its resolutions and the full spec. It checks only the changed stories and scope and what
   they affect, and writes the findings as a checklist to `design-review-2.md` (new) in your
   scratchpad directory, then pipes that file into `gx tickets section <project:epic>
   "Re-review findings" -`. It may write `- [x] No findings`.
   Name its commands in the brief: `gx tickets show <project:epic>` for the map (it holds the first
   checklist) and that section command. Tell it to read large files one at a time with Read, not a
   shell command. Add the [review file rule](#review-file-rule) to the brief.
6b. **Unchecked findings in `## Re-review findings`** → set `--design-step grill-findings`, then run
   one `gx-grilling` round on them, resident in this same run, checking each off as in step 6, its
   mock rule included. Every amendment follows [Amending the spec](#amending-the-spec). When this
   round filed a `prototype` ticket, end the run as the mock rule says, so the ticket resolves before
   step 7. Otherwise go back to detection, even if this round changes stories again.
   Never run a third review.
6c. **`pass-1.md` exists and no `pass-2.md`** → every review fix is in, so check the claims they
   added or changed: report the step as `grill-findings`, leave `design_step` as it is, and run
   pass 2 as "Claim check" says. Its wrong claims are unchecked boxes, so detection then matches
   step 6 for one more round before create-tickets. There are never more than two passes.
7. **No first Slice epic, and neither findings section has an unchecked finding**, or
   `design_step` is `create-tickets` and the first Slice epic is still `draft` → first set
   `--design-step create-tickets`, before any planning, so the page shows that tickets are being
   planned. For a `draft` first Slice epic, finish only the publishing steps that are left, as
   "Published but not opened" in [retry-and-resume.md](../gx-to-tickets/retry-and-resume.md) says,
   then continue to step 8. Otherwise follow [gx-to-tickets](../gx-to-tickets/SKILL.md) inline on the amended
   spec (no separate explore or draft subagent: the main agent writes the plan and the writers
   explore; `gx-to-tickets` names the draft command). The publish address is `<epic>-impl`,
   whatever the Slices are named. Never publish into the map epic: its tickets are
   hand-resolved decisions, and implementation tickets belong to ralph-loop. Then read the Slices
   again (item 1) and continue to step 8 in the same run.
8. **No first Slice branch** (`git -C <worktree> branch --list <first-branch>`, where
   `<first-branch>` is the first Slice's branch: empty output means the
   branch is missing; any line, even with `*` or `+`, means it exists) →
   put the design branch into a new `<first-branch>`, so that implementation agents see the design
   docs in their worktrees. The server adopts a branch that already exists, so creating it here is safe.
   Create only this branch: gx creates a later Slice's branch from trunk when its first ticket starts.
   - Commit pending edits in `<worktree>` on `<epic>-design` first.
   - **Split Design:** the base is trunk (the repo's default branch), and never ask which branch to
     start from. When the first Slice needs another epic that is not merged yet (it sets `base:` or
     is blocked by that epic), ask the Person to merge that epic first, as a
     [question card](#asking-questions). Create the branch from trunk after the merge.
   - **One-Slice Design:** start from trunk, or from the base the person names. If the first Slice
     epic sets `base:` or is blocked by another epic, stop and ask which branch to start from.
   - Create it in a temporary worktree: `git -C <worktree> worktree add -b <first-branch> <tmp-dir> <base>`.
   - With trunk as base, merge `<epic>-design` there: `git -C <tmp-dir> merge <epic>-design`.
   - With another base, rebase a detached copy of the design tip and merge that copy. Never rewrite
     `<epic>-design`, and never detach the design worktree. Run the rebase in the temporary worktree:
     `git -C <tmp-dir> rebase --onto <base> <trunk> <design-tip-sha>` (this detaches `<tmp-dir>` only),
     then `git -C <tmp-dir> merge <the rebased sha>`.
   - On a conflict, follow [gx-resolving-merge-conflicts](../gx-resolving-merge-conflicts/SKILL.md).
   - Then `git -C <worktree> worktree remove <tmp-dir>` and set `--design-step branch`.
   - Step 8 removes neither the design worktree nor the `<epic>-design` branch: the server does,
     once it sees the Design is past Branch.
9. **Otherwise** → report each Slice in list order (item 1) and stop. The person queues them from the web Queue. Give the spec or mock path as a `gx files url <path>` link, and never start an HTTP server.

## Amending the spec

Every spec amendment follows this section before the finding is checked off. For a map ticket opened
after the spec exists, follow it before the run moves on.

Amend the spec with a file edit (Edit), never by regenerating it through a script. Tell every
subagent that amends it the same.

- Update the `## Verification` entry for each changed or added rule or story. A new story gets a new
  entry. Entries follow the format of the spec template in [gx-to-spec](../gx-to-spec/SKILL.md), its
  Mock states list included.
- Search the whole spec for other lines that state the old rule, and fix each one.
- When the spec has a `Source:` line, update it so it covers every map ticket the spec now rests on.

When the ticket you resolved is a `prototype` ticket filed by step 6's mock rule, also update the
look's `## Verification` entries. Replace its Mock states lines with the new mock path, state names
and part names.

## Review file rule

Each design-review brief (steps 5 and 6a) says: "If the write is refused, do not retry under another
name and do not write through the shell. Reply with the whole checklist as text." When a reply holds
the checklist, save that reply to the step's review file with a file write (Write), unchanged: no
trimming, rewording, summarizing or reordering. Then pipe that file into the section the step names
("Review findings" or "Re-review findings").

## Claim check

The map's `## Claim list` section, next to `## Review findings`, holds every claim about current code
or behaviour that the design rests on. A map with no such section (an older Design) skips every
claim step. The pass files are `<root>/<map-slug>/claim-check/pass-1.md` and `pass-2.md` in the ticket
store, with `<root>` from `gx tickets root`. Update the list with
`gx tickets section <project:epic> "Claim list" -`.

Steps 4a and 6c each run one pass, in this order:

1. **Real runs first.** A claim that needs a real run is not sent to the checker. File an open
   `research` or `prototype` map ticket for it, write its address as the claim's proof, and end the
   run: step 3 resolves it first.
2. **Nothing to check.** In pass 2, when no claim is new or its text differs from `pass-1.md`, start
   no subagent: write that into `pass-2.md`, and the pass is done.
3. **Checker.** Start a separate subagent, never you and never the spec writer, on Claude and Codex.
   Its model is the exact output of `gx agent model worker` (first word `model`, second word
   `reasoning_effort`). The Stats page finds its cost by these exact names:

   | Pass | Claude `description` | Codex `task_name` |
   | ---- | -------------------- | ----------------- |
   | 1    | `claim check pass 1` | `claim_check_1`   |
   | 2    | `claim check pass 2` | `claim_check_2`   |

   Its prompt holds only the absolute path of [claim-check.md](claim-check.md) with the instruction
   to follow it, `<worktree>` and the epic address, so nothing steers its verdicts.
4. **Statuses.** When the checker replied with the pass file text because its write was refused
   (claim-check.md says to), save that text to the pass path with a file write (Write), unchanged,
   and change no verdict. Then set each checked claim's status in the list from the pass file.
5. **Fixes.** Have the spec writer fix each wrong claim in the spec: continue its subagent, or
   dispatch a new one (model as in step 4), with the pass file's path. Turn the claim into a box, in
   the format of gx-to-spec's "Save the claim list" step:

   ```markdown
   - [ ] C2 (wrong): <the claim>
     - Proof: <its proof>
     - Found: <what the checker found>
     - Fix: <the fix applied to the spec>
   ```

   The box stays unchecked until the person accepts the fix. The server does not count these boxes:
   detection does. A corrected statement that the design rests on is added as a new claim.

## Claim cards

Each unchecked box of `## Claim list` is its own question card, never a default: the claim, the proof
it had, what the checker found, the applied fix, and a request to accept the fix
(`type: yes-no`, `recommended: yes`). On "Yes", check the box. On another answer, change the spec and
the `Fix:` line to match it, then check the box.

In the same round, list the claims marked not verified at the end of the first question card's body:
after that card's own text, and before its recommendation line and its `gx-question` block. Give the
list the label `**Not verified** (information, no answer needed)`. The Person reads the cards, not
the text above them.

- The first card is the first question card of the round, whatever it asks: a claim card, a review
  finding card or the "Accept these defaults?" card.
- The list appears there and nowhere else, neither above the cards nor in another card.
- It needs no answer and does not change what that card asks.
- Put no `---` line and no "Decided unless you object" heading in the list. Either one cuts the card
  there.
- With no not verified claim, add nothing.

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
  Never write the section without `--append`: that replaces it and erases earlier lines.
- **Out**, with a reason. It stays on the map's `## Out of scope` only and is never copied to the
  Initiative.

Bugs and ideas found after something ships keep going to `follow-ups`, not to the Initiative. A
plain Design keeps today's wording.

## Item states

In a map with `initiative:`, after the spec is written (step 4), and again after any review finding
(steps 6 and 6b) or later map ticket (step 3) that changes an item's answer, set each open
deferred item for this Milestone with `gx initiatives deferred set <project:initiative> <item>
--state taken` (the spec put it in), or re-defer it with `--to <milestone|unplaced> --why <new
reason>`. The item states then match the spec's last version.

## Researching existing UI behavior

When a map ticket or the spec depends on how the web UI behaves today, read
[gx-ui-check](../gx-ui-check/SKILL.md) and follow it inline to see it in a running fixture. Don't
guess from the source, and don't invoke it as a skill by name (Skill tool).

## Design-review rubric (step 5)

Review the spec against the map it came from and its own template, not in the abstract:

- Read the map's `## Claim list` when it has one. Does the design rest on a claim that is missing
  from it or weak (not verified, or wrong with a fix the spec does not follow)? Each one is a
  finding. Do not check a verified claim again.
- Does every user story trace back to the map's Destination and Decisions so far?
- Is each user story testable?
- Does every user story have an entry in the spec's `## Verification` section? A story with no
  entry is a finding. An epic with no user-visible behavior may say so in one line instead.
- Does each state of each stored mock have a Mock states line in `## Verification`? A missing line
  is a finding, like a story with no entry.
- Does a `## Verification` entry run something under load? One that does not state the measured
  durations of a run and of the load window, or whose runs cannot fit the window, is a finding.
- Does a `## Verification` entry point elsewhere for its surfaces or lists (another story, "the pages
  above", another spec section)? Each one is a finding. A group block's own lines and a Mock states
  line named by its state are allowed.
- Does each stored mock follow `MOCK.md` (real tokens and fonts, no invented values), and does the
  ticket's Resolution hold the comparison pairs (or the source-only note) and a clean helper result?
  A mock that does not is a finding. Check the Resolution and the helper result, not the design session.
- Does a stored mock show text that another program prints? Each of these is a finding: text with
  neither a source in the Resolution nor the sample mark; a sourced text that differs from its
  source; a sample with no line in `### Sample texts`; a spec that treats a sample as final or has
  code depend on it.
- Does anything creep past the map's `## Out of scope` or the Destination's boundary?
- The map's `## Forked out` lists topics now owned by other sessions. Each forked topic still in the
  spec (a user story, a decision or a Verification entry) is a finding.
- What did the spec silently assume that the map never decided?
- What holes remain, or what question does the spec raise but not answer?
- Does Further Notes hold an open design question? Each one is a finding: step 4 should have sent
  it back to the map.
- Does `## Self-decided design questions` hold a choice you disagree with, or one that changes user
  stories or scope? Each one is a finding. File none otherwise.
- Does the spec say the implementer confirms, checks or verifies something? Each one is a finding:
  a fact that needs a real run or a proof of concept belongs to a map ticket that runs before the spec.
- Does the spec pick a quick fix where a clean, correct fix exists, without a reason from the
  person? Each one is a finding (see "Prefer the correct fix").
- Does the spec add a pause kind, or a new way into an existing one? Each one is a finding unless
  the spec says why gx cannot recover on its own and which web button ends the pause (see
  [ADR 0042](../../docs/adr/0042-few-pauses-all-recoverable-from-the-web.md)).
- Does the spec change the ticket or epic schema (a field, an enum value, a section name) without
  a new migration step? Each one is a finding.
- Only for a map with `initiative:`: does every open deferred item for this Milestone appear in the
  spec as in, later or out? A missing one is a finding.

## After every run

Start a fresh session between runs (`/clear` in Claude, `/new` in Codex). The run that just ended
is not the place for the next one, except where a step says to continue.

Every step except charting and Destination confirmation (steps 1 and 2 end the run) chains by the same check. After a step finishes, run detection to find the next step,
then run `gx agent context-window --fits <next step>`. On exit 0, chain: go back to "Detecting the
next step" in the same session. On exit 1 or an error, end the run with the run-end line below;
the server's auto-advance starts the next step in a fresh session. For a map ticket, use
`resolve-tickets` as the next step. The last output line of the check is the verdict word, `fits`
or `stop`, so no `echo` of the exit code is needed.

Set `--design-step` to the step the next run starts, with
`gx tickets set <project:epic> --design-step <step>`, before printing the run-end line. When
the next run starts at step 4 and no draft exists, leave `design_step` where it is: step 4 sets
`spec` after it writes the draft.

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
