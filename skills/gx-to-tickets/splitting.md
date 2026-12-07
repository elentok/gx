# Split a Design into Slices

A **Slice** is one implementation epic of a Design. Each Slice is reviewed and merged on its own, in
order.

`<project:design>-impl` stays the address for `draft`, `draft confirm-split`, `draft resume` and
`publish`, whatever the Slices are named.

## When to split

Only a Design's spec splits. A batch of follow-ups and a run with no Design never do.

- Propose a split when the plan is over the limit of 50 estimated changed code files. Tests, docs and
  generated files do not count. `gx tickets draft` prints the estimates, and 22 `implement` tickets
  are already over.
- A wide mechanical change gets its own Slice, even below the limit.
- Nothing else is split below the limit. A spec that fits one review stays one Slice, with no card.

## Plan keys

`slices:` is a top-level list of the plan file, in merge order, with at least 2 entries:

```yaml
slices:
  - title: Export to CSV
    delivers: A person can download a report as CSV.
    stories: ["1", "2", "3a"]
    tickets: [export-schema, export-api]
  - title: Move reports to the new query layer
    delivers: Reports read through one query layer.
    refactor: true
    tickets: [query-layer]
    reason: one mechanical move that cannot stay green in two halves
```

- `delivers` is one line.
- `tickets` holds ticket slugs.
- A Slice has either `stories` (user story numbers of the spec, as strings) or `refactor: true`.
- `reason` is for a Slice over the limit.
- `no_split_reason` is a top-level key, with no `slices:`, for a plan over the limit kept as one
  Slice.

Pick no epic names: `draft` builds them and prints them.

## Slice rules

- Plan all tickets once, then group them into Slices along user stories, not by code area. Keep the
  order of the ticket blockers and the limit.
- Every state of trunk is safe. Code for a later Slice may be on trunk, but nothing leads to it. A
  button, menu entry or command arrives in the Slice that makes it work. Use no feature flags.
- A Slice may show nothing on screen. It may be backend only, verified with HTTP requests or
  commands, or a pure refactor.
- Each user story belongs to the first Slice where it fully works. Earlier Slices may build parts of
  it.
- A Slice that completes no story and is no pure refactor joins the next one.
- A wide mechanical change goes before the Slices that build on it and counts as a pure refactor. A
  Slice that is only such a change may be over the limit, with that as its `reason`.
- A wide change done in steps (add the new form, move the callers, delete the old form) stays in one
  Slice, so trunk never holds both forms.

## The split card

`draft` and `draft resume` print `split card: needed` or `split card: not needed`. Follow that line,
and leave the comparing of splits to gx. On `split card: not needed`, carry on.

On `split card: needed`, show the card before any writer starts and before any body is written, the
bodies you would write yourself included. The one exception is "Keep one Slice" below.

Print one `gx-question` round in the [gx-grilling](../gx-grilling/SKILL.md) round format, as the last
thing in the turn, then wait. Use no harness question tool. The "unattended" skip of the quiz does
not apply: a split is never used unconfirmed.

**A split.** For each Slice, the card shows:

- its epic name (from the `slice N:` line of `draft`), title and one-line goal
- what the user sees once it merges
- its user stories by name
- its ticket titles
- the estimated code files and changed lines, and the `reason` when it is over the limit

The answers are "Use this split" and "Keep one Slice" (`type: options`).

**One Slice over the limit** (you kept it whole). The card shows the estimates and the
`no_split_reason`. The answers are "Keep one Slice" and "Split it".

Any other change comes in the card's free-text note.

### The answer

- **"Use this split"**, or "Keep one Slice" on the one-Slice card: run
  `gx tickets draft confirm-split <project:epic>`, then carry on.
- **"Keep one Slice"** on a split: remove `slices:`. Over the limit, add `no_split_reason`: the
  Person's choice is the reason. Run `draft`, then `confirm-split`. Show no second card, whatever
  `draft` prints.
- **"Split it"** or any other change: regroup in the same run, run `draft` again and show the card
  again.

To change the plan, edit the file on the `plan: <path>` line of `draft` or `draft resume`. With no
such line and no plan file, write the plan again from the manifest and the body titles.

A later `draft` run can print `split card: needed` again. Show the card again before you go on.

The create-tickets quiz keeps its place and triggers. It asks about tickets, the card about Slices.
