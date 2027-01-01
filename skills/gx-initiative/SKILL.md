---
name: gx-initiative
description: >-
  Advance an Initiative: shape its Milestones and first Design, run the Gate of a merged Milestone and go on
  to the next Design, or create a missing next one. Run `/gx-initiative <project:initiative>` in a plain session
  in the trunk checkout. Manual.
disable-model-invocation: true
---

# gx Initiative

`/gx-initiative <project:initiative>` takes an Initiative one step forward and stops; only a Gate goes on,
to the next Design. It runs in a plain agent session in the trunk checkout: no worktree, no `gx agent link`,
no Flow, no Progress, no Continue or auto-advance.

Read [gx-grilling](../gx-grilling/SKILL.md), [gx-domain-modeling](../gx-domain-modeling/SKILL.md) and
[gx-unslop](../gx-unslop/SKILL.md) before the first round. Print every round in the `gx-grilling` format,
with a recommended answer for each question. Ask the person nothing in prose outside a round.

## Rules for writing

- Edit the Initiative only through the `gx initiatives` verbs. Read their names and flags with
  `gx initiatives --help` and the help of each verb.
- Never format a Milestone, Assumption or deferred line yourself. Never edit the Initiative with
  `gx tickets section`. The person edits the prose sections by hand.
- Read state with `gx tickets show <project:initiative>` and `gx tickets show` on each Design and impl
  epic. Nothing is written before the person's answers.
- Use the `GLOSSARY.md` words: Initiative, Milestone, Destination, Assumption, Gate, Design.

## Read the original prompt

Start from what the person already said. After the read-state commands, and before the first question,
read the Initiative's `## Initial prompt` and every image listed under `Images:` there. What stands under
"Agent's findings (suggestions, not decisions)" is a candidate, never a decision.

## Steps

Run the steps in this order. The first one that matches runs and the rest are skipped, except that step 3
can go on to step 4.

1. **Broken link or unparseable Milestones section.** Check the full Milestone list, not one link. If a
   link is broken or the Milestones section does not parse, stop and name it. Each of these kinds stops
   the run:
   - Missing Initiative: the Initiative does not exist.
   - Unknown Milestone slug on a Design: the Design names a Milestone slug the Initiative does not have.
   - Unparseable Milestones section: the section does not parse.
   - A Milestone whose Design epic is not in the store.
   - A Design whose Milestone links a different Design.

   Name the Milestone and print the fix, then stop and write nothing. For a Milestone whose Design epic is
   missing or whose link points at a different Design, the fix is:

   ```
   gx initiatives milestone set <project:initiative> <slug> --clear-design
   ```

2. **No Milestone has a Design: shape.** Grill, in rounds, the Destination, the Milestone list (a name and
   a one-line goal each), the Assumptions, and which Milestone is first. Each Milestone is a vertical slice
   that a person can try on its own, not one layer. Check only that Milestone 1 fits one reviewable PR as a
   tracer bullet through the riskiest Assumptions. Later Milestones stay sketches.
   A spike is an ordinary first Milestone the person names, with the same size check and no special kind.
   After the answers, write each Milestone with `gx initiatives milestone add` and each Assumption with
   `gx initiatives assumption add`. When the person confirms the first Milestone, run
   [Create the Design](#create-the-design). Nothing is created from a guess, and no Design exists before that
   confirmation.

3. **Gate: the latest Milestone with a Design is merged and has no gate note.** Run the Gate once for that
   Milestone. The verbs refuse until every Slice is merged. Do not try to get around a refusal.
   1. Draft the gate note from the spec, the Slices' tickets, the merged PR and the verify results. Read
      the Retro's follow-ups as evidence. Never copy them into the note.
   2. Grill in rounds, with your draft as the recommendation: each Assumption this Milestone tests and any
      other Assumption the evidence touches. This settles the outcome.
   3. If the outcome is `reshape`, run the list and Destination edits the person confirms
      (`gx initiatives milestone add|move|remove|set`, `gx initiatives destination`) before the placement
      round, so the round sees the items they unplaced.
   4. Placement round: grill the placement of every open deferred item whose `to:` is the gated Milestone or
      the next Milestone, and every `unplaced` one.
   5. Write nothing before the answers. Then run `gx initiatives gate <project:initiative> <milestone>` with
      one `--outcome`: `continue`, `reshape`, `stop`, or `done` for the last Milestone. Pass the Assumption
      states and evidence with `--assumption`, the placements with `--placed`, and what the Milestone taught
      with `--taught`. A `reshape` note says what changed and why.
   6. `stop` records why with `--reason` and sets every open deferred item to `dropped` with that reason.
      `done` does the same with the reason "Initiative done". The Initiative stays open either way.
   7. One gate per Milestone, never re-run. A wrong note is fixed by a later gate entry or by hand.
   8. After `continue` or `reshape`, go on to step 4 in the same run. After `stop` or `done`, create nothing
      and stop.

4. **Resume: the latest gated Milestone has outcome `continue` or `reshape`, and the next Milestone has no
   Design.** Do not repeat the Gate. Check that the next Milestone fits one reviewable PR, and ask in a round
   whether to create its Design. On yes, run [Create the Design](#create-the-design). On no, create nothing
   and say that `/gx-initiative <project:initiative>` comes back to this question.

5. **Otherwise** (a Design exists and not every Slice is merged, the Initiative is stopped, or it is
   done): print a pointer to the next step and stop. On a re-run where the latest Milestone already has a
   Design, the pointer names that Design, and the skill shapes nothing twice. A pointer to a Design is its
   [Design link](#design-link).

## Create the Design

Used by steps 2 and 4. It runs only for the one Milestone the person just confirmed. Never create a Design
for any other Milestone. The confirm question says that the Design will be created and also started.

1. **Check the names before any write.** `<initiative>-<milestone-slug>`, its `-design` name and its `-impl`
   name must all be free, as `gx initiatives new` checks. If one is taken, stop and write nothing. The
   exception is an orphan: a map epic with matching `initiative:` and `milestone:` that no Milestone links,
   left by a failed link write. Then skip to the link in step 3 and do not refuse.
2. **Create the map epic** `<initiative>-<milestone-slug>` with `initiative:` and `milestone:` set, using
   `gx tickets epic add <project:epic> --kind map --initiative <initiative> --milestone <slug>`. Its
   Destination is the Milestone goal, with the Initiative's Destination as context. Seed its
   `## Initial prompt` with the Milestone goal, the Assumptions it tests, and the open deferred items whose
   `to:` is that Milestone, shown as candidates and not decisions. `gx tickets epic add --initiative`
   brings the images along, so do not copy or list them yourself.
3. **Link it** with `gx initiatives milestone set <project:initiative> <slug> --design <project:epic>`.
4. **Start it** with `gx designs open <project:epic>`. If the session does not start, say why. Do not retry,
   and delete nothing.

Then print the [Design link](#design-link), whether or not the session started, and stop.

### Design link

`[<name>](#/d/<project:epic>)`, written exactly so: the web chat makes `#/` links clickable.
