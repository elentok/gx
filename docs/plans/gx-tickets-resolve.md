# `gx tickets resolve`: one command for a map ticket's wrap-up

Follows [design-fresh-session-per-ticket.md](design-fresh-session-per-ticket.md). On
`usage-cost-watch-verify-cost`, each map ticket's wrap-up cost about $2.2: 5 to 8 small tool calls,
each a model turn over a 100k to 165k context. One input file and one command cut that.

## Input

```markdown
## Resolution

<the answer, claim list included>

## Decisions

- <one-line gist>
```

- `## Resolution` plus exactly one of `## Decisions` or `## Out of scope`. Both, or neither, is
  refused. So is text before the first section and any other or repeated `## ` heading. `## ` lines
  inside code fences stay in their section.
- `## Decisions`: each `- ` item is one Decisions so far line, appended in order.
- `## Out of scope`: one line (why it is out of scope, or "forked to <kind> <name>"), appended to the
  map's Out of scope. Nothing goes to Decisions so far. A missing Out of scope section is created
  after Not yet specified, else before Forked out, else at the end.
- Lines read `- [<ticket title>](<addr>): <gist>`. Wrapped lines join with a space. A gist that
  already starts with a markdown link is kept as written.

## What it does

Under the epic lock (`ticketmove.LoadLockedEpic`):

- Refuses a ticket outside a `kind: map` epic, and any status but `open` or `claimed`. A `done`
  ticket points to Amend, so a second run appends nothing.
- Writes `## Resolution`, sets `done` and `commitless`, stamps `claimed_at` when missing, and stamps
  tokens and cost the way `set --status done` does (`mapTicketTotals`).
- Appends the lines to the map section (`epicwrite.EditEpicBody`). If that fails, the ticket file is
  put back as it was.
- Prints the result and how many open or claimed map tickets are left. The run always ends after a
  map ticket.

Adding tickets stays on gx-wayfinder's step 5: it needs judgement (type, blockers, slugs), and an
answer adds a ticket only now and then.

## Tasks

- [x] List the wrap-up steps and commands (Close operation in `skills/gx-tracker-maps.md`,
      `skills/gx-design/ticket.md` steps 4 and 6, "After every run")
- [x] `gx tickets resolve <addr> <file|->`: logic in `tickets/mapresolve`, CLI in
      `cmd/tickets/tickets_resolve.go` (`cmd/tickets` has no test-line headroom left, so the tests
      live in `tickets/mapresolve` and one CLI test in `cmd/ticketsflow`)
- [x] Reuse the section, status-stamp, lock and conversation-totals code
- [x] Skill text: Close operation and `gx-design/ticket.md`; `skills/skilltext` tests
- [x] Go tests: happy path, order, bad input, open ticket, draft, twice, not a map, input file
- [x] `## Out of scope` input: every map ticket closes with `resolve`; the old `set --status done`
      close is gone from gx-tracker-maps.md, and gx-wayfinder's out-of-scope and fork steps point to
      `resolve`
- [x] Go tests: out-of-scope append (Decisions untouched), section created when missing, both and
      neither refused
- [ ] Try it in a real Design run and compare the wrap-up cost

## Not done here

- Claim list and spec amendments (`## Claim list`, `docs/specs/<epic>.md`) stay separate steps.
