# Fill the missing Claude spend from the ticket store

## Problem Statement

The cost and spend charts read `spend.db`. It holds almost no Claude spend before 13 November 2026,
because the transcript import could only read the last 30 days or so. The Person cannot see what
they spent on Claude from 6 October to 12 November, although the ticket store and gx's conversation
records still hold much of it.

## Solution

A one-time migration step, `spend-history-fill`, writes the missing Claude spend into `spend.db`.
Queue work comes from the costs of done tickets. Design sessions come from gx's Design conversation
records. The existing charts then show those days, marked as not complete. There is no new screen
and no new words.

The step runs by itself at server start-up after the gx update, or with `gx tickets migrate`, once
per machine. The Person can run it on their other machines too.

## User Stories

1. As the Person, I want queue work from 6 October to 12 November to show in the existing charts, so
   that I can see what I spent then.
2. As the Person, I want Design sessions from those days to show as Design spend, so that the days
   are not queue work only where a Design cost was saved.
3. As the Person, I want October amounts corrected for the old counter's overcount and old prices,
   so that October can be compared with later months.
4. As the Person, I want filled days to read like any other incomplete day, so that I do not take
   them for exact amounts.
5. As the Person, I want no spend counted twice, so that the totals are not too high.
6. As the Person, I want the fill to run by itself once on each of my machines, so that I do not
   have to run a script.

## Implementation Decisions

### The step

- The step is named `spend-history-fill` and is registered last. It therefore runs after the
  transcript import, the root and model fills and the cost repair steps of its own project.
- It lives in its own package under the migrations, like the Small task fill. The correction rule is
  one pure function in that package.
- It runs once per machine over all projects and has its own done file in the state dir. The
  implementer picks the file name.
- It reads the projects of the configured ticket store, not the folders next to the migrated root.
- A dry run writes nothing. Ticket files and conversation records are only read.
- The change note follows the existing import step's pattern. The implementer picks the words.

### When the step fills and when it waits

The step runs for each project that has not applied it, but fills only when all of these hold.
Otherwise it returns no error, writes nothing and writes no done file.

- Its done file does not exist yet.
- The transcript import's done file exists.
- A ticket store is configured.
- Every registered project's applied list holds `recompute-session-totals`,
  `reprice-claude-costs` and `ticket-model-costs`. So the fill never reads another project's
  unrepaired costs. The last project that migrates does the fill. A new project gets a full applied
  list when it is added, so it does not hold the fill back. `gx tickets migrate --to-store` writes
  no applied list of its own and only copies one that the old tree has. A project it creates without
  a list holds the fill back until it has run these steps, at the next server start or with
  `gx tickets migrate`.

A failed transcript import ends that project's migration run before this step. The failure is saved
and retried, as today. A later project, or a later start, imports again and then fills.

### Which work is filled

- Done tickets with a cost above zero, in live, archived and aged-out epics.
- Design conversation records with a cost above zero. A record is a Design record when it is marked
  `design`, or when its ticket is in a map epic, live, archived or aged out.
- Only work done before the local day of the transcript import minus 30 days. A record's day is the
  local day of `done_at` for a ticket and of `recorded_at` for a conversation record.
- Claude only. A ticket is skipped when its `agent` is set and is not `claude`, or when it has
  `had_codex`. A conversation record is skipped when its `harness` is set and is not `claude`.
- A Design record whose ticket is a ticket with its own `actual_cost` is skipped, because gx adds a
  linked conversation's totals to its ticket's cost.
- A ticket or record that cannot be read is skipped and logged. A failed read of the ticket store or
  of `spend.db`, and a failed write, fail the step.

### The October correction

It applies to a ticket or Design record whose day is before 1 November 2026. Every machine uses the
same rule. Later costs are taken as saved. C is the saved cost in dollars, T the saved tokens in
millions, and r = C / T. The formulas come from the research of map ticket 01.

The cost counter changed inside October: subagent cost counts from 10 October, and every session
of a ticket from 23 October. October tickets with tokens still match the later counter, because a
backfill on 23 October stamped the earlier ones. The tickets with no tokens, all from 6 October,
keep the older value: one session and no subagent cost. The formulas do not adjust for that.

```
Sonnet (r < 0.9):  cost = 0.2572 * C^0.3532 * T^0.3706
                   tokens (M) = 0.4454 * T^1.3526 * C^-0.5195
Opus (r >= 1.8):   cost = C / 9.5
                   tokens (M) = T / 1.9
Mixed:             s = (r - 0.9) / 0.9
                   cost = s * C/9.5 + (1 - s) * Sonnet cost
                   tokens = s * T/1.9 + (1 - s) * Sonnet tokens
No saved tokens:   cost = C / 4.04, tokens stay empty
```

The ticket or record is corrected first. Its result is then split over sessions and models.

### Sessions and double counting

- A ticket's session ids are made distinct. A session id that gx's session data maps to a native
  conversation id is replaced by that id, as the collector's attribution does.
- The ticket's cost and tokens are split evenly over its distinct sessions.
- A session whose id is already the `root` of a record, of any harness, is skipped. A ticket with
  some sessions already stored adds only the other shares.
- A session named by two tickets counts once, for the ticket that finished first.
- Old Claude records with an empty `root`, other than the fill's own, are subtracted from the fill
  of the same local day and Agent group. Dollars and tokens are each reduced in proportion over that
  day and group's filled records, never below zero. A record left with no dollars and no tokens is
  not written.

### Record shape

- One record per session, id `history/<session id>`. A ticket with `model_costs` gets one per
  session and model, `history/<session id>/<model>`. Dollars and tokens are split by each model's
  share of `model_costs`, so the records still add up to the ticket's cost.
- A ticket with no session id gets id `history/<project>:<epic>/<ticket>`, with `/<model>` added
  when it has `model_costs`, and an empty `root`.
- `root` is the session id. The harness is Claude. The time is `done_at` or `recorded_at`.
- Project and Agent group are derived as the live collector does: from the ticket's project, type and
  epic, or Design and the ticket address's project for a conversation record.
- A ticket gets the step the collector would give its sessions (the implementation part, or Retro).
  A Design record has no step.
- The model is the saved one, else empty. The subagent mark is unknown.
- All tokens go in the `input` column. No screen shows the split.
- Every day that gets a record is stored as partial for Claude.

### Writing while the server collects

- At server start-up the token collector waits until the migrations end, so it does not write
  during the step.
- With `gx tickets migrate` or a migration retry, the server may be collecting. The step reads the
  stored roots and the old records, and writes all records and day states, in one immediate
  transaction. It reads the ticket store and conversation records before the transaction starts.
- The store uses WAL, so readers are not blocked. A collector write waits for the step up to the
  5 second busy timeout. If it times out, the collector tick fails before it saves its file
  progress, and the next tick reads the same transcripts again.
- If the step cannot get the write lock within 5 seconds, it fails. The existing failure record and
  retry apply.
- The spend store gets one new write for this: insert only ids that are absent, and set the day
  states, in that transaction. An existing id is never overwritten.
- The done file is written after the transaction commits. A run stopped before the commit rolls back
  and repeats. A run stopped between the commit and the done file repeats and adds nothing.

### Failures

A failed step uses the existing migration failure record and retry. There is no new UI.

### Effects on other readers

- Cost per session counts filled sessions on their filled day. A record with an empty `root` counts
  nowhere there.
- No Cost jump warning can fire: the check reads the last 9 days, and filled work is at least 30
  days old when the fill runs.
- Custom ranges of 14 days or less, old limit windows and the sessions dialog show a filled
  session's whole cost at its finish time. A record with an empty `root` is part of the sessions
  dialog's "Unknown sessions" row.
- A filled record with no model shows as "Unknown" on the model cards.
- A filled session that is resumed later keeps its filled Agent group and project.

### Architecture record

The spend store's decision record lists the stable record id forms. The `history/` form is added to
it.

## Testing Decisions

- Tests check what lands in `spend.db` and what its readers return, not how the step works inside.
- **Seam 1: the migration step.** It is the highest point that covers the whole fill without a
  server. A test uses a temporary ticket store with two projects, conversation records, the import
  done file and a seeded `spend.db`. It checks: no session twice, the old-record subtraction, a
  second run adds nothing, filled days read partial, the wait for another project's cost repair, the
  Codex skips, and no Cost jump warning stored after a check. Prior art: the transcript import tests
  and the Small task fill tests.
- **Seam 2: the correction rule.** Table tests cover the Sonnet, Opus and mixed bands and a cost with
  no tokens. It is a pure function with fitted numbers, which the step test cannot check well.
- The charts' handling of a partial day does not change, so it needs no new web test.

## New e2e flows

New e2e flows: 0

## Verification

Filled history (stories 1 to 6)

- Surfaces: the Spend page (custom range), the Stats cost cards, `gx server stats`,
  `gx server stats spend` and `gx tickets migrate`, all against a temporary gx server.
- New scenario to write: a `spend-history` fixture scenario with `spend-history-fill` as its only
  pending step. It seeds two projects; the transcript import's done file dated today; done Claude
  tickets on 10 October 2026 (one with cost $9.50 and 1,900,000 tokens, one with cost $4.04 and no
  tokens, one with cost $1.00 and 2,000,000 tokens), on 5 November 2026 (with `model_costs`) and 40
  days before today (with no `model_costs`); a Design conversation record on 26 October 2026; one done Codex ticket on 10
  October; one ticket on 5 November whose session is already in `spend.db`; and one ticket 5 days
  before today.
- Flows to run: 254 (Spend page) and 184 (Stats cards), to show the charts still work.
- Story 1: `gx server stats spend --from 2026-10-06 --to 2026-11-12 --json` exits 0 and shows Claude
  spend on 10 October and 5 November. In the browser, the Spend page with that range shows bars on
  both days. `gx server stats --range 90 --json` shows Claude spend on the day 40 days ago.
- Story 2: the same range read shows Design spend on 26 October.
- Story 3: on 10 October the three tickets count about $1.00, $1.00 and $0.33, so the day totals
  about $2.33 and not $14.54. The 5 November ticket counts its saved cost.
- Story 4: the range read lists 10 October, 26 October and 5 November as partial for Claude. The
  Spend page writes "Spend may be incomplete on ..." and "at least" before the total. In
  `gx server stats --range 90 --json`, the day 40 days ago is incomplete for Claude. The model cards
  show the spend of the day 40 days ago as "Unknown". No page says that a day was filled or estimated.
- Story 5: the ticket whose session was already stored adds nothing, the Codex ticket adds nothing,
  and the ticket 5 days before today adds nothing. `gx tickets migrate`, run in each project, reports
  no spend fill and leaves the range totals the same.
- Story 6: after server start, with no command run, the done file of the fill exists and the range
  read shows the filled days. The server reports no migration failure.

## Out of Scope

- Claude spend with no saved cost: Design work from 6 to 22 October, so those days show queue work
  only.
- Codex and other non-Claude spend. Codex data already goes back to March.
- A new screen, a new command or a new setting.
- Lines on filled days that say where the numbers came from, that October is an estimate, or that 6
  to 22 October has no Design sessions: the Person chose the smaller version.

### Left out

- Extra: filling plain chats, One-off chats and other sessions that neither a ticket nor a Design
  conversation record covers.
- Extra: changing the One-off and Judge cards or the token ledger they read.
- Extra: correcting the inflated October costs in the ticket files themselves.
- Extra: Stats ranges longer than 90 days.
- Rare case: a ticket that had both Claude and Codex sessions is skipped whole.
- Rare case: a done ticket with no `done_at` is not filled.
- Rare case: a record that names an epic not in the ticket store, and is not marked `design`, is not
  filled.
- Rare case: a ticket that lists one session twice keeps its saved cost, which may hold that session
  twice.
- Rare case: subtracting old records with an empty `root` may take away a little too much.
- Rare case: a ticket or record that cannot be read is logged and never filled.
- Rare case: if `spend.db` is deleted after the fill, the fill does not run again.
- Rare case: one project whose migration keeps failing before its cost repair holds the fill back
  until the failure is fixed.
- Rare case: if the one project that holds the fill back is removed from the store, a server start
  does not run the fill. `gx tickets migrate` still does.
- Rare case: for a Sonnet ticket below about $0.02, the October formula can give more than the saved
  cost.

## Further Notes

- The numbers below come from map ticket 01, measured on 2026-12-31 on the Person's stores: the rule
  divides October's ticket cost by about 6.3 ($12,126 saved becomes about $1,950). That the month is
  within about 25% is the researcher's judgement, not a measurement.
- The Stats charts go back at most 90 days, so from 4 January 2027 the first filled days leave them.
  A custom range on the Spend page still shows them.
- Most later Claude records have no project (`gx:follow-ups/3253`), so a filled day can look high
  next to later days under a project filter.

## Self-decided design questions

- **Is a Codex ticket filled when its session is not in `spend.db`?** No: skip an `agent` other than
  `claude`, and a non-Claude conversation record. The request is Claude spend, and Codex data already
  goes back to March.
- **What about a ticket with no `agent` but a Codex session?** `had_codex` skips it. Its cost holds
  Codex spend.
- **How does a once-per-machine fill order itself after per-project steps?** It waits for the import
  done file and for every project's cost repair steps. Without this, the first project's run would
  read other projects' unrepaired costs for good.
- **Which ticket store does the step read?** The configured one. The neighbours of a root outside
  the store could fill only one tracker and then mark the machine done.
- **What if the collector writes during the step?** One immediate transaction for the double-count
  read and all writes. No lock or pause is added.
- **Are tokens of old empty-root records subtracted too?** Yes, with their dollars. Otherwise the
  Tokens card counts them twice.
- **How is the subtraction spread?** In proportion over the filled records of the day and group, so
  projects keep their shares. Empty records are dropped.
- **What if a session id in a ticket is a gx session id?** Use its native conversation id, so a
  stored session is found.
- **What if a Design record's ticket has its own cost?** Skip the record. The ticket's cost already
  holds it.
- **What if a session is on two tickets?** It counts once, for the first one finished.
- **What if a ticket or record cannot be read?** Skip and log it. One old broken file would
  otherwise fail every server start.
- **Errors?** The existing migration failure record and retry; a stopped run rolls back and repeats.
  No new UI.
- **Change note words?** The existing import step's pattern; the implementer picks the words.
- **New e2e flows?** None. No chart behaviour changes; a fixture scenario serves verification.
