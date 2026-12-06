# gx tracker: epics and moving tickets

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you create or edit an epic,
block an epic on another one, or move a ticket between epics.

## Epic-level blocked_by

- An epic's `ticket.md` frontmatter may carry `blocked_by`: a list of whole epics of the same project
  (a bare `other` or `project:other`). A ticket address (`other/06`) and an epic of another project
  are refused, with a message that points to this field. A ticket's own `blocked_by` names only
  tickets of its own epic.
- Set it with `gx tickets epic set <project:epic> --blocked-by <project:other>`. Use commas for
  several epics and `--blocked-by ""` to clear it. `RunEpicSet` in `cmd/tickets/tickets_set.go` first
  runs `tickets.CheckEpicBlockedByWrite`, so a cycle or a bad token writes nothing. The Epic page's
  "Blocked by" row writes the same field with the same checks.
- The epic starts only after the blocker is released: the blocker merged to trunk, or it is done
  under the project's on-done policy. Until then the epic shows as Waiting on the blocker's name. It
  is Implementing when it is queued and Ready to queue when it is not. It uses no agent slot and is
  never reported as Deadlocked, Paused or Needs you.
- A Paused ticket in the waiting epic wins over Waiting. A real cycle among the epic's own tickets
  reads Deadlocked, even while a blocker is unreleased.

## Epic and move commands

- **Move a ticket**: `gx tickets move <addr> <epic> [--slug s] [--dry-run] [--json]` — moves one
  flat, never-run `draft`/`open` ticket to another epic of the same project and rewrites every
  `blocked_by`/`base` reference to it. It refuses a ticket with run history, a `parent` or fork
  children, one queued or live on the server, and a map-epic source whose Design has started
  (`design_step` past `chart`; a charting map is a valid source). A backlog is a valid source and
  target, and a map target is allowed.
  Prose mentions of the old address are not rewritten; the files that hold one are listed as
  warnings. Use `--dry-run` first.
- **Create or edit an epic**: `gx tickets epic add <project:epic> --kind map|loop|backlog|initiative --status
  draft|open [--body -]` creates the epic's `ticket.md`. An `initiative` epic is not scheduled, cannot
  be queued and keeps its kind. A `map` epic may carry `initiative:` and `milestone:` (flags
  `--initiative` and `--milestone`, or body frontmatter); other kinds refuse them. An `backlog` epic is a project's standing
  backlog: its status is `open`, a project has at most 12, `gx tickets epics --backlogs` lists them (`gx tickets epics --initiatives` lists the initiative epics), the
  queue refuses one, and `gx tickets set --kind` cannot change a kind to or from `backlog`. It refuses a taken name: an existing epic,
  a branch of that name, or a name an earlier, merged epic used (its `Ralph-Loop-Ticket` trailers
  are on trunk). `publish` refuses a taken name the same way when it creates the epic.
  `gx tickets epic next-name <project:base>` prints the first free name of `base`, `base-2`,
  `base-3`, …. A frontmatter
  block at the top of the body may carry the settable epic fields (e.g.
  `destination_unconfirmed: true`); any other field refuses the add. `gx tickets section` and
  `gx tickets set` accept an epic address (`project:epic`, no ticket id) and validate it against the
  epic schema: `set` writes `kind`, `status`, `destination_unconfirmed` and `blocked_by` (see
  "Epic-level blocked_by"), and on a map epic
  `design_step` (`--design-step <step>`: chart, resolve-tickets, spec, review, grill-findings,
  create-tickets, branch, done; `branch` means the map's design branch was merged into the first
  Slice's branch (`<epic>-impl`), step 8 of gx-design; a move to an earlier step needs `--allow-backward`); `completed_at`,
  `evolved_at`, `evolve_skipped`, `evolve_ticket`, `range_base` and `range_tip` are server-stamped and read-only. Never
  hand-edit an epic's `ticket.md`. Only a person sets `auto_merge: true|false` there, which overrides
  the project's `auto-ff-merge` for that epic.
