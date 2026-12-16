# gx tracker: ticket frontmatter

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you create a ticket, or read
or set its frontmatter fields.

## Frontmatter

Every ticket file opens with a `---`-delimited YAML frontmatter block:

```yaml
---
id: "04"
status: open
blocked_by: ["01", "02"]
type: implement
expected_context_window: 20000
---
```

Fields:

- **`id`** (string, required) — the ticket identifier, matching the filename prefix, e.g. `"04"` or
  `"04b"`. Fixed at creation.
- **`status`** (enum, required) — exactly one of `draft`, `open`, `claimed`, `paused`,
  `done`, `cancelled`. There is no default: a ticket with no `status:` is rejected by
  the loader rather than read as `open`, so a half-written file can never be handed to an agent. Only
  `open` is schedulable — `draft` is work its author set aside deliberately, neither offered to an agent
  nor counted as finished. `cancelled` is terminal like `done` but means the ticket was withdrawn,
  not performed (the exception is a follow-up closed as `promoted`: the work goes on in the new
  tickets `gx tickets publish` wrote from it); it stops counting as outstanding. **Only `draft` and `open` can be written with
  `gx tickets set --status`** (plus `claimed` and `done` in a map epic). Every other status is an
  orchestration status, written by the gx server alone, except `cancelled` on a follow-up, which
  `gx tickets close` also writes (see [Who writes which status](gx-local-tracker.md#who-writes-which-status)). The UI also shows `blocked` and
  `waiting-for-children`, but those are derived from the graph on every render and are never
  written to a file.
- **`blocked_by`** (list of ticket IDs) — tickets that must be finished before this one can start;
  omit or `[]` when there are none. Each token names exactly one ticket in the epic: a bare number
  (`"04"`) names the ticket whose identifier has no letter suffix, a lettered token (`"04a"`) names
  that one fork sibling. A token resolves once the ticket it names has stopped blocking — that
  ticket's own status is `done` **and** every ticket in its fork subtree (its `parent` descendants,
  recursively) is done too. A token naming no ticket in the epic never resolves, since nothing can
  verify it. A ticket names only tickets of its own epic: a ref to another epic fails `gx tickets
  validate` and every write. To wait on another epic, block the whole epic with
  `gx tickets epic set <epic> --blocked-by <other>` (see
  [Epic-level blocked_by](gx-tracker-epics.md#epic-level-blocked_by)). Cycles fail `validate`, which reports every
  edge of the chain. A `type: code-review`
  ticket carries no `blocked_by` at all; see its own frontier rule below.
- **`parent`** (ticket ID) — the ticket this one was produced from: a mid-flight fork names the
  ticket it forked off, and a fix ticket opened by a `type: code-review` ticket names that review
  ticket. This is the only fork edge — it lives on the descendant, and nothing is recorded on the
  original. Omit entirely on a normally-authored ticket.
- **`type`** (enum) — one of `implement` (the retired `task` fails validation; `gx tickets migrate` rewrites it), `research`, `prototype`, `grilling`, `code-review`, `verify`, `conflict-resolution`. See
  `code-review` and `verify` below.
- **`category`** (enum) — `bug` or `idea`. Optional on any ticket; required on a follow-up (see
  [Follow-ups](gx-tracker-follow-ups.md#follow-ups)). Not named `kind`, which already means `kind: map` on an epic.
- **`expected_context_window`** (non-negative int) — the estimated **work** tokens of the
  implementation: its context minus the session's start-up prefix (the context of its first model
  call). Write full tokens (`20000`, not `20`). Non-zero values under 1000 are rejected.
- **`commitless`** (bool) — set `true` when a ticket intentionally finishes an iteration with no
  commit (e.g. it turned out to need only a fork, or the behavior already existed). Pass it in the
  same `set` call as `--iteration-status finished` — otherwise the ticket still reads as
  claimed-but-stalled.
- **`base`** (string) — optional override of the branch this ticket's work starts from: a branch
  name or a ticket reference. Normally omit it: gx derives the base at claim time (a commitful ticket
  blocked by one unmerged commitful ticket bases on that blocker's branch; otherwise leaf → parent's
  branch, root → trunk). With two or more unmerged commitful blockers and no `base`, gx pauses the
  ticket (reason `ambiguous-base`) naming them. Not allowed on a `commitless` ticket (`validate` rejects it).
  The target is always derived, never stored.
- **`pause_reason`** (enum) — why the ticket is paused (e.g. `blocked-pane`, `self-reported`,
  `zero-commit`). Machine-written alongside `status: paused`, cleared on claim; never set it by
  hand. The full closed enum is printed by `gx server events kinds`.
- **`original_address`** (string or list) — gx-stamped at creation: the address the ticket was
  created under or, for a promoted ticket, the follow-up address(es) it came from. A single entry is
  a string, several are a YAML list. Kept when the ticket moves; never set it by hand.
- **`actual_context_window`**, **`elapsed_time`**, **`resolved_base`**, **`mutes`** — read-only,
  gx-managed. The first two are stamped at merge time, `resolved_base` (ref + SHA) at every claim,
  `mutes` when a notification throttle trips; never set these by hand.

### The `code-review` type

A ticket with `type: code-review` reviews the whole epic once every other ticket in it has merged,
rather than one specific piece of work — so it carries no `blocked_by` list of its own. Its
frontier-eligibility rule is different from every other type: it becomes eligible once every *other*
ticket in the epic is `done`, independent of any `blocked_by`. `verify` tickets (and tickets they
opened) don't count. Fix tickets it opens (if any) name it as their `parent`.

### The `verify` type

A ticket with `type: verify` checks the finished epic in a running gx. It may carry `blocked_by`: it
becomes eligible once the epic's `code-review` ticket is `done` and every same-epic ticket in its
`blocked_by` is done. Verify tickets without `blocked_by` never wait on other `verify` tickets, and no
verify ticket waits on children it opened (those name it as their `parent`). It is commitless by design. `gx tickets ensure-verify <epic>` stamps out the epic's verify ticket, and is a
no-op when one exists.

The body of the file (everything after the closing `---`) is free-form markdown: title, "What to
build", acceptance criteria, test seams, and (appended over time) a `## Comments` section for
conversation history.
