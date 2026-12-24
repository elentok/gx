# Choice list and Final review

Part of [gx-design](SKILL.md). A Design ends with one Final review of the choices the Agent made
alone. [asking.md](asking.md) says which choices are the Agent's.

## Choice list

The choice list is one file, `choices.md`, in the map's folder under the ticket store. Only the
main session writes it, with a file edit. Subagents (writers, reviewers, researchers) report their
choices to it.

Each entry holds:

- the choice, in one line;
- the reason;
- where it was made;
- the first sign it matches (the numbered list under [The card](#the-card)), if any;
- the mark "normally asked", for a choice that [asking.md](asking.md) would have asked.

A choice the Person approved on a mock card is on the list and never on the card.

It also has these sections:

- `## Claims not verified`.
- `## Split details`: per Slice the epic name, title, goal, needed epics, visible result, stories,
  ticket titles and estimates.
- `## Final review`: the state of the Final review.

Before the card, always go through these sources and add each choice the list does not hold yet, and
create the file when it is missing. A file that exists never skips this: the split details may have
created it. The sources:

- every "Decided by default" heading;
- `## Self-decided design questions`;
- the not verified claims and the claim `Fix:` lines of `## Claim list`;
- the "(default)" resolutions in both findings sections;
- the prototype ticket Resolutions that record a fix.

Fill `## Split details` from the draft.

## When the Final review runs

At ticket creation: after the mock compare and `gx tickets draft`, before any ticket body is
written or any writer is started.

With no choice, split, fixed mock or left-out item there is no card: create the tickets.

## The card

The card is titled "Final review". It is `yes-no` with "Yes" recommended, and asks whether the
Agent should create the tickets with these choices. It is a [question card](SKILL.md#asking-questions).
In design sessions only, this card is the second exception to the one decision per card rule of
[gx-grilling](../gx-grilling/SKILL.md), beside the
[mock approval card](asking.md#the-mock-approval-card).

Its body holds up to 10 lines, one per choice. "normally asked" choices come first. The rest are
ordered by the first sign they match:

- (1) it writes, deletes or backfills stored data;
- (2) it adds a stop, a manual step or a new requirement for the Person or a project;
- (3) the Person will see or press it;
- (4) it was a close call with a named tradeoff;
- (5) it rests on an unchecked fact or goes against an earlier answer.

A split into two or more Slices, or a plan over the limit kept as one Slice, always takes one of the
10 lines, whatever its sign. [Confirm the split](../gx-to-tickets/splitting.md#confirm-the-split)
needs no card of its own.

Leave off claim fixes with no change in behaviour, test plans, ticket splits and internal names.

A "Left out" block follows the choice lines, in up to 10 more lines, one per item of the spec's
[Left out list](asking.md#the-left-out-list): extras first, then harmless rare cases. When items
remain, a last line gives the count of the rest. An empty list has no block.

The card says how many more choices and how many unverified claims the full list holds. Its `links:`
hold the full list, a link to the spec (when the block shows) and each mock approved with a fix, as
`gx files url` links.

Put no "Decided unless you object" heading and no `---` line above the card's block: gx cuts the
card there.

````
❓ **Q1** - **Final review**: Should the Agent create the tickets with these choices?

1. normally asked: <choice>
2. <choice that writes stored data>
3. <choice that writes stored data>
4. <choice that adds a stop or a manual step>
5. <choice the Person will see or press>
6. <choice the Person will see or press>
7. <close call, with its tradeoff>
8. <the split: the Slices in order, or why the plan stays one Slice>
9. <choice on an unchecked fact>
10. <choice against an earlier answer>

Left out:
- <extra>
- <harmless rare case>
- <n> more left-out items are in the spec.

The full list holds <n> more choices and <m> unverified claims.

➡️ Yes

```gx-question
type: yes-no
recommended: yes
yes: "The Agent creates the tickets."
no: "The Agent asks what to change."
links:
  - label: "Full choice list"
    url: https://example.com/choices.md
  - label: "Spec with the Left out list"
    url: https://example.com/spec.md
  - label: "Mock approved with a fix"
    url: https://example.com/mock.html
```
````

## The reply

- "Yes" with no note: create the tickets.
- A note: change what it names and accept the rest, as [After a note](#after-a-note) says.
- "No" with no note: ask one question, what to change. The answer is a note.

In the step that takes the reply, write it under `## Final review` word for word, with the mark
"answered". Write "done" there when nothing is left to do and any changed mock is approved.

A choice made after the review goes on the list and in the closing summary.

## After a note

When the note changes something, go straight on to the tickets in this one order. The Person does
not approve the same thing twice.

1. Save the reply as "answered".
2. Turn auto-queue off: the [hold](#auto-queue-hold).
3. Apply each change to the spec, the draft tickets and, if needed, the approved mock. Record it in
   the choice list.
4. Run the [focused re-review](#focused-re-review), when it is due, and fix its findings.
5. Show the [mock card](#mock-rework), if a mock changed.
6. Write "done".
7. Create the tickets.

Under the saved reply, list the hold, each change and the re-review as `- [ ]` items. Tick each one
as it is done, so a later run does only the unticked ones. Write "done" only when every item is
ticked and any changed mock is approved.

A note that names a left-out item takes it off the spec's Left out list and adds it as a user story.

A note can regroup the Slices, keep one Slice with a `no_split_reason`, or fix a wrong `needs` list.
Edit the plan, run `draft` again, then
[confirm the split](../gx-to-tickets/splitting.md#confirm-the-split). Fix a `needs` list here: no
command edits it after publish.

Ask only about an unclear note or a new question that [asking.md](asking.md#when-to-ask) lists. Ask
nothing else.

### Auto-queue hold

The hold keeps a misread note from being built before the Person looks.

- Read `gx agents list --json`. For every design session of this map with `auto_queue` on, exited
  ones included, run `gx agents auto-queue <session-id> off`.
- A design session of the map is one marked `design` whose `ticket` is the map's address or one of
  its tickets.
- If a call is refused or fails, do not move the Design to Branch (do not set
  `--design-step branch`), and tell the Person why.
- With no server running there is nothing to hold.
- Never turn it back on: turning it on over a ready map starts the countdown.
- A "Yes" with no note leaves the switch as it is.

### Focused re-review

Run it only when the note adds, removes or changes a user story or scope. A note that changes
neither gets no review. It runs once per note. It is separate from the two reviews and two claim
passes of [review.md](review.md), whose limits stay.

- Before any ticket is created, start one review subagent. Its model is the exact output of
  `gx agent model worker`, passed as
  [Skill conventions](../gx-local-tracker.md#skill-conventions) says.
- Its brief gives the note, the changed spec lines and the changed stories. It reads only those and
  what they affect, and checks new or changed claims against the code.
- The brief carries the [live database rule](review.md#live-database-rule).
- It replies with a checklist and writes no file or map section.
- The main session saves the checklist under `## Final review` in `choices.md`, and ticks each
  finding with a one-line resolution.
- New and changed claims go into `## Claim list` with the status the subagent found. Fix a wrong
  claim and check its box in the same step.
- Fix a finding that is not of the asking kinds with no card. Ask the others.
- `design_step` stays `create-tickets`.

### Mock rework

A changed mock is reworked in this run, with no map ticket. This is an exception to the mock rule of
[review.md](review.md#step-6-grill-the-findings).

- Save the new look to a new file beside the old one. Keep the old file.
- Show one approval card with a link to the new mock.
- After approval, point the spec's Mock states lines and the draft tickets at the new file.
- When the Person rejects the look, fix the mock and show a new card. Create no ticket until one is
  approved: there are no ticket bodies and no writers before then.

## Closing summary

After a note, the closing summary lists:

- what the note changed;
- that the Slices wait for the Person in the web Queue, when the hold ran.

## A resumed draft

Read `## Final review` before any writer starts:

- neither mark: run the Final review first;
- "done": show no second Final review;
- "answered" and no "done": do the unticked items from the saved reply, and show no second Final
  review.
