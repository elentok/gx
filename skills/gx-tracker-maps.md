# gx tracker: map epics

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you chart, claim, close or
amend tickets in a map epic (gx-wayfinder, gx-design).

## Map epics

A map epic (`kind: map` in its `ticket.md`) holds gx-wayfinder decision tickets, which a person resolves
in a live session rather than an agent iteration. The server never schedules one: its frontier is
always empty, and `gx server queue add` refuses its tickets with `map-epic`. So the person driving it
writes the statuses directly:

- **Claim** before any work: `gx tickets set <addr> --status claimed`.
- **Close** once resolved: `gx tickets resolve <addr> <file>`, as **Close** below says (a decision
  makes no commits).

`paused` and `cancelled` stay server-only, even here.

A map epic seeded by `gx tickets start-design` carries **`destination_unconfirmed: true`** in its
`ticket.md`: the Destination is a guess from the follow-ups, not yet confirmed. gx-design confirms
it with the person, then clears the flag with `gx tickets set <project:epic> --destination-unconfirmed
false`. Treat a map with the flag set as not ready to chart further. (The old field name,
`provisional_destination`, is renamed by `gx tickets migrate`. The `--provisional-destination` flag
is gone.)

### Wayfinding operations

How the `gx-wayfinder` skill's map and tickets map onto this tracker. This is the whole set of
operations a map needs — chart, claim, close, amend and frontier; a gap belongs here, not in the skill
that drives it.

- **Chart**: two cases.
  - The map exists already (New Design wrote it): one `gx tickets section <project:epic> <heading> -`
    call per section (Destination, Notes, Decisions so far, Not yet specified). `epic add` refuses an
    existing epic. Keep `## Initial prompt`.
    `gx tickets section` refuses blank content, so an empty "Decisions so far" needs the clear form.
    When no decision is settled and the map has no such section, create it empty with
    `gx tickets section --clear <project:epic> "Decisions so far"`. The flag goes before the address,
    and the call takes no content. Never run the clear form on an existing section: it wipes the
    recorded decisions. A promoted or forked brief with settled decisions records them by appending, as
    **Close** says. Write this section after Notes and before Not yet specified, because a new section
    goes at the end of the body.
  - Direct route, no map yet: `gx tickets epic add <project:epic> --kind map --status open --body -`
    with a body holding only `## Initial prompt`, then
    `gx tickets set <project:epic> --design-step chart`. Fill in the sections as in the first case.
    (A frontmatter block at the top of the body may set `destination_unconfirmed: true`.)

  Then run `gx tickets validate <project:epic>`. Later rewrites of Not yet specified or Out of scope
  go through `gx tickets section <project:epic> <heading> -`, which replaces the whole section. A new
  Decisions so far line is appended, as **Close** says. Only **Amend** replaces a line.
- **Child ticket**: `gx tickets add <epic> --slug <slug> --type <type> [--blocked-by <ids>] --body
  -`, with the question under `## Question`. `--type` is `research`, `prototype` or `grilling`,
  the same word as the ticket's `wayfinder:<type>` label.
- **Blocking**: `blocked_by`, as for any ticket.
- **Frontier**: the [frontier rule](gx-local-tracker.md#frontier), applied by hand: the lowest-numbered `open` ticket
  whose `blocked_by` tokens have all resolved. The server never computes one for a map epic.
- **Claim**: `gx tickets set <addr> --status claimed`.
- **Close**: every map ticket closes with `gx tickets resolve <addr> <file>`. The file has
  `## Resolution` (the answer) and exactly one of:
  - `## Decisions`: one `- <gist>` line, appended to the map's Decisions so far.
  - `## Out of scope`: one `- <gist>` line (why it is out of scope, or "forked to <kind> <name>"),
    appended to the map's Out of scope. Nothing goes to Decisions so far.

  Before you resolve, find the closed decisions the answer changes. Search the closed Resolutions
  (`gx tickets show <project:epic> --section Resolution`) and the map's Decisions so far for the
  answer's topic. The file ends with one line, `Amends: <addr>[, <addr>]` naming each closed ticket
  whose decision the answer changes, or `Amends: none`. This covers a new grilling that overturns an
  older ticket, not only a later reply. Run **Amend** for each named ticket before you close. This
  search also feeds the list in **Amend**'s step 1.

  Under the epic lock it writes the Resolution, appends the line as `- [<title>](<addr>): <gist>`,
  and sets the ticket done and commitless. It removes `## Waiting for the Person`. It refuses a done ticket: change a decision with
  **Amend**. To append a Decisions so far line with no ticket to close (a promoted or forked
  brief), use `gx tickets section --append <project:epic> "Decisions so far" -`.
- **Amend**: when a later answer changes a closed map ticket's decision, before or after the spec
  exists.
  1. Before any rewrite or brief, list what is affected: run step 4's search for the old value across
     the map's sections (Destination, Notes, Decisions so far, Not yet specified, Out of scope),
     every closed ticket's Resolution and the open tickets' Questions. Write one list of ticket
     addresses plus the map sections to edit. A brief or message that hands the amendment to a subagent or another session names every
     ticket on the list and says the list is complete, so the recipient does not rediscover it.
  2. Rewrite the ticket's Resolution so it states the new decision, not a correction under the old
     one. End it with a line `Changed <YYYY-MM-DD>: was <old value>`. Keep earlier Changed lines and
     add one per change. The ticket stays done: do not reopen or reclaim it.
  3. Replace that ticket's line in the map's Decisions so far in place, never add a second line. Other
     sessions append to the section, so read it right before writing, with
     `gx tickets section <project:epic> "Decisions so far"`. Change only that line and write the whole
     section back with `gx tickets section <project:epic> "Decisions so far" - < <file>`.
  4. Search for the old value in the map's sections (Destination, Notes, Decisions so far, Not yet
     specified, Out of scope), in the other closed tickets' Resolutions and in the open tickets'
     Questions. `gx tickets show <project:epic>` prints the map and
     `gx tickets show <project:epic> --section Resolution` gathers the Resolutions. Rewrite each
     statement of the old value as current. A Resolution rewritten this way gets its own Changed
     line. A closed ticket's Question and the Changed lines themselves stay. When this finds a ticket
     that is not on the list, report it and why the search missed it.
  5. When the spec already exists, edit the spec too.

  A section read of one ticket (`gx tickets show <addr> --section <heading>`) prints only the
  section, so it can be written back as it is. In the epic-wide read
  (`gx tickets show <project:epic> --section Resolution`), each ticket's block starts with an
  `<addr>  <title>` header line. That line is not part of the section, so never write it back. The
  map epic's own section, when it has one, is printed first with no header line.
