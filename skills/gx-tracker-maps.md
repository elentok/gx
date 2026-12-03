# gx tracker: map epics

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you chart, claim or close
tickets in a map epic (gx-wayfinder, gx-design).

## Map epics

A map epic (`kind: map` in its `ticket.md`) holds gx-wayfinder decision tickets, which a person resolves
in a live session rather than an agent iteration. The server never schedules one: its frontier is
always empty, and `gx server queue add` refuses its tickets with `map-epic`. So the person driving it
writes the statuses directly:

- **Claim** before any work: `gx tickets set <addr> --status claimed`.
- **Close** once resolved: write the answer with `gx tickets section <addr> Resolution -`, then
  `gx tickets set <addr> --status done --commitless true` (a decision makes no commits).

`paused` and `cancelled` stay server-only, even here.

A map epic seeded by `gx tickets start-design` carries **`destination_unconfirmed: true`** in its
`ticket.md`: the Destination is a guess from the follow-ups, not yet confirmed. gx-design confirms
it with the person, then clears the flag with `gx tickets set <project:epic> --destination-unconfirmed
false`. Treat a map with the flag set as not ready to chart further. (The old field name,
`provisional_destination`, is renamed by `gx tickets migrate`. The `--provisional-destination` flag
is gone.)

### Wayfinding operations

How the `gx-wayfinder` skill's map and tickets map onto this tracker. This is the whole set of
operations a map needs — chart, claim, close and frontier; a gap belongs here, not in the skill
that drives it.

- **Chart**: two cases.
  - The map exists already (New Design wrote it): one `gx tickets section <project:epic> <heading> -`
    call per section (Destination, Notes, Decisions so far, Not yet specified). `epic add` refuses an
    existing epic. Keep `## Initial prompt`.
  - Direct route, no map yet: `gx tickets epic add <project:epic> --kind map --status open --body -`
    with a body holding only `## Initial prompt`, then
    `gx tickets set <project:epic> --design-step chart`. Fill in the sections as in the first case.
    (A frontmatter block at the top of the body may set `destination_unconfirmed: true`.)

  Then run `gx tickets validate <project:epic>`. Later rewrites of Not yet specified or Out of scope
  go through `gx tickets section <project:epic> <heading> -`, which replaces the whole section. A new
  Decisions so far line is appended, as **Close** says.
- **Child ticket**: `gx tickets add <epic> --slug <slug> --type <type> [--blocked-by <ids>] --body
  -`, with the question under `## Question`. `--type` is `research`, `prototype` or `grilling`,
  the same word as the ticket's `wayfinder:<type>` label.
- **Blocking**: `blocked_by`, as for any ticket.
- **Frontier**: the [frontier rule](gx-local-tracker.md#frontier), applied by hand: the lowest-numbered `open` ticket
  whose `blocked_by` tokens have all resolved. The server never computes one for a map epic.
- **Claim**: `gx tickets set <addr> --status claimed`.
- **Close**: `gx tickets section <addr> Resolution -`, then
  `gx tickets set <addr> --status done --commitless true`, then append a gist + link to the map's
  Decisions so far with `gx tickets section --append <project:epic> "Decisions so far" -`.
