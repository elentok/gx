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
    needs: [Export to CSV]
    tickets: [query-layer]
    reason: one mechanical move that cannot stay green in two halves
```

- `title` is different for each Slice.
- `needs` lists the titles of earlier Slices that this Slice depends on. Leave it out when there are
  none. A later reorder trusts it, so list every real dependency, not only the ticket blockers.
  `draft` refuses a list that misses a Slice holding a blocker of one of this Slice's tickets.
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

## Confirm the split

A Design has no split card and no create-tickets quiz. The split is one line on the
[Final review](../gx-design/final-review.md) card, and a note there changes it.

`draft` and `draft resume` print `split card: needed` or `split card: not needed`. Follow that line,
and leave the comparing of splits to gx. On `split card: not needed`, carry on.

On `split card: needed`, do both before any writer starts and before any body is written, the bodies
you would write yourself included:

1. Run `gx tickets draft confirm-split <project:epic>`.
2. Record the split under `## Split details` of the choice list, from the `slice N:` lines and the
   plan. Add the `reason` of a Slice over the limit, or the `no_split_reason` of one kept whole.

A later `draft` run can print `split card: needed` again. Confirm and record it again.

To change the plan, edit the file on the `plan: <path>` line of `draft` or `draft resume`. With no
such line and no plan file, write the plan again from the manifest and the body titles.

## Publish a split

The steps of [publishing.md](publishing.md) hold, with these changes.

**Verify plan.** Run `gx tickets verify-plan` once per Slice, with that Slice's epic name and a plan
that holds only its story numbers, all on the one manifest. The two skip rules of "Verify tickets"
apply per Slice. A pure refactor Slice gets a code review and no verify ticket. The spec of every
Slice is the Design's spec.

**Publish.** The one `publish` call publishes every Slice. Leave no Slice for a call of its own.

**After publish:**

1. Add a `## Slices` section to the spec, keyed by epic name, with each Slice's title, user story
   numbers (or the pure refactor mark) and one line. It is for reading only: gx's `slices:` list is
   the source. Commit it before the Branch step.
2. For each Slice: write its Summary (what that Slice delivers), run `ensure-code-review`, and run
   `ensure-verify` unless a skip rule holds for that Slice.
3. Only when every Slice has those, open them: the later ones first, the first Slice last. An
   interrupted publish then still shows as unfinished.

A one-Slice Design gets no `## Slices` section.
