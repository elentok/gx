# Better epic page: one ticket list in run order

## Problem Statement

The epic page splits tickets into two lists. Live tickets come first, in ticket number order. Done
tickets sit under an "N DONE" divider, newest close first, and the page shows three of them until
you press "Show N more".

You cannot read the page as a plan. The running tickets are not ordered by their blockers. The
finished tickets read backwards. A fork whose parent is done loses its place and only says
"fork of 44a".

## Solution

The epic page shows one list in run order. Tickets that started come first, in the order of their
last start. Tickets that did not start follow in the order the scheduler would take them. Every fork
sits under its parent.

While the epic still has work, long stretches of closed tickets fold into the first one, an
"N more tickets" row and the last one, so the running tickets are near the top. A "Not started" line
shows where the upcoming tickets begin. Once every ticket is closed, the page shows every row.

The order is a good guess for tickets that did not start. Parallel tickets can finish in another
order.

## User Stories

1. As a person reading an epic, I want one ticket list, so that I do not have to join two lists in my head.
2. As a person reading an epic, I want the "N DONE" divider and the "Show N more" button gone, so that done tickets keep their place in the list.
3. As a person reading an epic, I want started tickets listed first, sorted by their last start, so that the list reads as the history of the run.
4. As a person watching a run, I want a row to move only when its ticket is claimed again, so that rows stay still while tickets finish.
5. As a person watching a run, I want a resumed ticket to move down to its new start, so that the list shows what gx is doing now.
6. As a person with a paused ticket, I want it to stay at its last start, so that I find it where I saw it.
7. As a person reading an old epic, I want a closed ticket with no start time placed by its close time, so that it still sits near the work done around it.
8. As a person reading an old epic, I want a started ticket with neither a start nor a close time at the top in ticket number order, so that it never lands among the upcoming tickets.
9. As a person who started a ticket over, I want it back among the upcoming tickets until gx claims it again, so that the list does not claim it is under way.
10. As a person planning ahead, I want each upcoming ticket listed after its blockers, so that the list never shows a ticket before what it waits for.
11. As a person planning ahead, I want upcoming tickets that are free to be ordered by lowest number, so that the list matches what the scheduler takes next.
12. As a person planning ahead, I want the code review after the other upcoming tickets, so that the list shows it reviews them.
13. As a person planning ahead, I want verify tickets after the code review, so that the list shows they run last.
14. As a person with draft tickets, I want drafts and every ticket they block at the bottom, so that work that cannot start does not sit between work that can.
15. As a person reading an epic, I want every fork under its parent, whatever its status, so that I always see where it came from.
16. As a person reading a deep fork family, I want sibling forks in run order, so that one rule explains the whole list.
17. As a person reading an epic, I want the indent to stop at two levels as it does today, so that deep forks stay readable.
18. As a person reading an epic, I want the "fork of" text gone, so that rows do not repeat what the nesting shows.
19. As a person reading a finished ticket row, I want its time and cost, or "cancelled", on the right, so that I lose no information.
20. As a person reading a running or paused row, I want the text and buttons it has today, so that nothing I act on changes.
21. As a person reading an upcoming row, I want "ready" or "after 12" on the right, so that I know why it waits.
22. As a person reading a fork that waits only for its running parent, I want it to read "after" and the parent's number, so that the wait is named.
23. As a person watching a run, I want more than three closed sibling tickets in a row to fold into the first, an "N more tickets" row and the last, so that the running tickets are near the top.
24. As a person watching a run, I want a run of three or fewer closed tickets left open, so that folding never hides a trivial amount.
25. As a person watching a run, I want a ticket to count as closed only when it and all its forks are done or cancelled, so that unfinished work is never hidden.
26. As a person watching a run, I want a visible ticket to always have its parent visible, so that no fork appears on its own.
27. As a person watching a run, I want a ticket with many closed forks to fold them under itself, by the same rule, so that one verify family does not fill the screen.
28. As a person watching a run, I want "N" to count every hidden ticket, forks included, so that I know how much is behind the row.
29. As a person watching a run, I want to click the fold row and see the tickets it hides, with long runs of their closed forks still folded under their own rows, so that I can inspect any of them without flooding the list.
30. As a person who opened a fold, I want the row to stay in place and read "Hide N tickets", so that I can close it again.
31. As a person who opened a fold, I want live updates to leave it open, so that the page does not close what I am reading.
32. As a person who reloads the page, I want folds closed again, so that the page starts compact.
33. As a keyboard user, I want the fold row to be a button that reports whether it is open, so that I can use it without a mouse.
34. As a person reading an epic, I want a "Not started" line before the first top-level ticket that did not start, so that I see where upcoming work begins.
35. As a person reading an epic, I want an unstarted fork of a started ticket to stay above that line under its parent, so that nesting is never broken.
36. As a person opening an epic where nothing started, I want the "Not started" line at the top of the list, so that the page says plainly that all of it is upcoming.
37. As a person reading a finished epic, I want every row shown with no folds and no "Not started" line, so that I can read the whole history.
38. As a phone user, I want the same list and folds with a fold row 44px tall, so that I can tap it.
39. As a person on a design epic, I want the same list, nesting, order, folds and line, so that both kinds of epic read alike.
40. As a person reading an archived epic, I want the same list and rules, so that the archive does not read differently.
41. As a person on the Design page, I want its ticket list in run order with forks after their parent, so that it agrees with the epic page.
42. As a person on the Design page, I want "Resolve tickets · 2 of 7" to count in run order, so that the number matches the list.
43. As a CLI user, I want `gx server epics detail` to list tickets in run order, so that the terminal and the web agree.

## Implementation Decisions

### Run order

- The server computes the order. It is a new pure function in the `tickets` package, next to the
  blocker rules. Loop epics, design epics and their archived pages all use it.
- The order is built level by level. The top level holds the tickets with no parent in the epic.
  Each ticket's direct forks form their own level. The result is the tree walked parent first.
  Nesting wins over every rule below.
- Siblings fall into three groups, listed in this order. The ticket's rendered status picks the
  group.
  1. **Started.** Every rendered status except open, blocked and draft. This includes
     waiting-for-children, both paused states, error, done and cancelled.
  2. **Not started.** Open or blocked, and not held by a draft.
  3. **Held by a draft.** Draft tickets, and open or blocked tickets blocked by a draft.
- Started tickets sort by their last start, the ticket's `claimed_at`. A ticket with no start sorts
  by its close time, which is the done time or the cancel time. A ticket with neither comes before
  all other started tickets. Ticket id order breaks ties and orders the tickets with neither.
- A ticket that went back to open is not started, even though its file still holds `claimed_at`. The
  same holds for a claimed ticket that renders as blocked.
- Inside the second group, and again inside the third, the function repeatedly takes one sibling
  whose blockers in that group are all listed already. Among the free ones, ordinary tickets win over
  code-review tickets, and code-review tickets win over verify tickets. Inside one of these classes
  the lowest ticket id wins.
- The verify class exists only while the epic has an unfinished code-review ticket, meaning one that
  is not done or cancelled. Otherwise verify tickets count as ordinary tickets, which matches the
  order the scheduler claims them in.
- Blockers are the scheduler's effective blockers, including the ones it derives for code-review and
  verify tickets. A blocker that is a fork of a sibling counts as that sibling, because the fork is
  listed inside the sibling's block. Only the ticket's own blockers place it. The blockers of its
  forks do not. A blocker inside the ticket's own forks does not place it either.
- A ticket is held by a draft when something it still waits for is a draft, or is itself held by a
  draft. What it waits for is its unresolved blockers with their fork families, since a blocker is
  unfinished while anything in its family is, and its unfinished fork parent. The check never follows
  the blockers of a started ticket. A done code-review ticket therefore passes no draft on to its
  verify tickets.
- When nesting leaves no free sibling but some remain, the function takes the first remaining one by
  class and id, and goes on. The function always returns every ticket exactly once.

### Server and wire

- The epic detail sends its rows already in display order. It adds no depth, order index or fold
  field.
- The code that adds live state to the rows must match each row to its ticket by address. It cannot
  rely on the rows and the epic's tickets sharing an index.
- Design epic rows now carry `parent`, which they leave empty today.
- A row that renders as blocked only because its fork parent is unfinished lists the parent's number
  in its blockers. A row with its own unresolved blockers lists those, as today. Rows held for
  another reason, such as an epic waiting on another epic, keep today's text.
- The rows stop sending `closed_at`. Only the old done group read it.
- No ticket or epic field changes, so there is no migration.
- `gx server epics detail` prints the rows in the order received, in text and in JSON. Its line format
  does not change. It has no folds and no "Not started" line.

### Epic page

- The page draws one list in the order received. It reads each row's indent from the chain of
  `parent` values, capped at two levels as today.
- The done group, its divider, its "Show N more" and "Show fewer" buttons, the page's own sorting and
  the "fork of" note are removed.
- Row text on the right:
  - Done rows show time and cost. Design epic rows show the time only from one minute up, with no
    cost, as today.
  - Cancelled rows show "cancelled".
  - Running and paused rows keep today's text, chips, question box and buttons.
  - Upcoming rows show "ready" or "after N". Draft rows keep today's text.
- The page computes the folds with a pure function over the rows.
  - Folds apply while at least one ticket of the epic is not done or cancelled.
  - A ticket is closed when it and all its forks are done or cancelled.
  - Among siblings, more than three closed tickets in a row become the first one, the fold row and the
    last one. The first and last keep their forks, which follow the same rule.
  - The fold row sits at the indent of the tickets it hides. "N" counts every hidden ticket, forks
    included.
- The fold row is a button with an expanded state. Closed it reads "N more tickets". Open it stays in
  place, reads "Hide N tickets", and the hidden siblings follow it. Their forks follow the same fold
  rule, so an inner fold stays closed until the person opens it. A click reveals only the rows it puts
  on screen. "N" in "Hide N tickets" still counts every ticket the fold hides.
- Open folds are state of the mounted page only. A reload closes them. A live update never closes an
  open fold. The page keeps the set of ticket addresses the person revealed. A fold is open when any
  ticket it hides is in that set, so a fold that grows or joins another one stays open. "Hide"
  removes the fold's hidden tickets from the set.
- The "Not started" line is a badge followed by a rule. It goes before the first top-level row whose
  status is open, blocked or draft. A page with no such row has no line. An unstarted fork of a
  started ticket stays above the line.
- The fold row is a slim dashed row with centred text. On a phone it is at least 44px tall. The
  approved mock gives the look.
- The page marks the list, its first ticket row, top-level fold rows, fold rows under a parent and
  the "Not started" line with the mock part names `list`, `first-row`, `fold-row`, `fork-fold-row`
  and `not-started-line`.

### Design page

- The Design page's ticket list keeps its look: one "N closed" line, then the open tickets in a flat
  list. Their order is the server's. It gets no folds, no indent and no "Not started" line.
- The "Resolve tickets" counter is the current ticket's position in that same order. How gx picks the
  current ticket does not change.

## Testing Decisions

A good test gives ticket files or rows as input and asserts what a person sees: the order, the
indent, the text and which rows are hidden. It does not assert helper calls or internal sort keys.

- **Order function, Go table tests.** Cover each started key and its fallbacks, a re-opened ticket,
  blockers first, lowest id, the code-review and verify classes, a verify ticket with no unfinished
  code-review ticket, drafts and the tickets they block,
  forks under parents, a blocker inside another ticket's forks, and the no-free-sibling case. Prior
  art: the rendered status and blocker tests in the `tickets` package.
- **Agreement with the scheduler, one Go test.** For ready top-level tickets of one class, the order
  function and the scheduler's frontier list them the same way. It includes a ready verify ticket in
  an epic with no code-review ticket. It lives where it can import both.
- **Epic detail, one Go test per epic kind.** The response rows arrive in run order, live state lands
  on the right row, design rows carry `parent`, and the waiting fork lists its parent. Prior art: the
  epic detail flow tests. The existing assertions on `closed_at` are removed.
- **Fold function and epic page, Vitest.** Cover runs of three and four, nested folds, the count with
  forks, a finished epic, opening and closing, an open fold across an update, and the "Not started"
  line. These replace the done group tests and the "fork of" assertions in the page, row and route
  tests.
- **Design page, Vitest.** The list and counter follow the order of the rows given.
- **End to end.** Update flows "2. Epic looks right" and "7. Epic completion", which expect the done
  divider. Add one flow, "Epic order folds", that opens and closes a fold. It needs a real server
  round trip and browser layout. The flow budget is full, so this flow raises it by one with the
  reason written beside the limit. Update the flow catalog.
- **Fixture.** A new scenario, `epic-order`, in project `demo`, with two epics that are not queued, so
  their seeded statuses hold still.
  - `order-mid-run-epic`:
    - `01` to `06` are closed. Their last starts or close times put them in the order 01, 02, 04, 03,
      05, 06. `05` is cancelled with no start. `01` has the closed fork `01a`, and `03` has `03a`.
    - `07` is paused with an open question and started after `06`.
    - `08` is a done code-review ticket, started after `07`. Its forks `08a` to `08e` are done and
      `08f` is claimed, started in that order.
    - `09` is claimed, started after `08`. Its open fork `09a` waits for it.
    - `10` is blocked by `11`. `11` is open. `12` is blocked by `09`. `13` is an open verify ticket.
      `14` is open. `15` is a draft. `16` is blocked by `15`.
    - Tickets `03` and `04` have bodies that let `gx tickets set --status open` accept them.
  - `order-finished-epic`: at least five done tickets in a row, one with forks, and one cancelled
    ticket.

## Verification

Each check runs against `go run ./testutil/gxfixture epic-order` unless it names another flow or
scenario. See the gx-ui-check skill. Flows are in `webui/e2e/CATALOG.md`, cited by title.

One list and run order (stories 1 to 16)

- Flows: "2. Epic looks right" and "7. Epic completion", both updated to expect no done divider and
  no "Show N more".
- CLI check: `go run . server epics detail demo:order-mid-run-epic` against the fixture server exits 0.
  Its ticket lines come in this order: 01, 01a, 02, 04, 03, 03a, 05, 06, 07, 08, 08a, 08b, 08c, 08d,
  08e, 08f, 09, 09a, 11, 10, 12, 13, 14, 15, 16.
- Page check: open `#/e/demo:order-mid-run-epic`, open both folds, and read the same order.
  Look check: Mock states fold-open-desktop.
- Stories 5 and 9: the order function's Go table tests for a ticket claimed again and for a ticket
  back to open.
- CLI check for story 9, run after the other checks on this epic: `go run . tickets set
  demo:order-mid-run-epic/03 --status open` against the fixture, then `server epics detail` lists 03
  and 03a right after 09a and before 11. Run the `set` call from a folder outside a `ralph-loop/*`
  branch, which refuses it. The CLI cannot claim a ticket in a loop epic, so story 5 has Go tests
  only.
- New flows and scenarios: scenario `epic-order`.

Nesting and row text (stories 17 to 22)

- Page check on `#/e/demo:order-mid-run-epic`: `08a` to `08f` are indented under `08`. No row reads
  "fork of". `05` reads "cancelled". `11` reads "ready", `10` reads "after 11", `09a` reads
  "after 09".
- Flow: "2. Epic looks right" for the upcoming rows of `mixed-epic`.
- Story 17: a Vitest case with a fork three levels deep.
- Look check: Mock states mid-run-desktop.

Folds (stories 23 to 33)

- Flow: new flow "Epic order folds". On `order-mid-run-epic` the top level shows `01`, `01a`,
  "5 more tickets", `06`. Under `08` it shows `08a`, "3 more tickets", `08e`, `08f`. A click shows
  the hidden rows and the row reads "Hide 5 tickets". A second click closes it. Tab to the fold row
  and Enter open it, and its expanded state follows. With the fold open,
  `gx tickets set demo:order-mid-run-epic/04 --status open` leaves it open, and the row reads
  "Hide 4 tickets". The flow declares one reload and finds both folds closed after it. This change
  comes after the phone steps below.
- Story 24: a Vitest case with a run of three.
- Look check: Mock states mid-run-desktop and fold-open-desktop.
- New flows and scenarios: flow "Epic order folds" and scenario `epic-order`.

Not started line and finished epic (stories 34 to 37)

- Page check: on `order-mid-run-epic` the "Not started" line sits between `09a` and `11`. On
  `order-finished-epic` every ticket shows, with no fold row and no line.
- Flow: "2. Epic looks right". Its unqueued `mixed-epic` shows the line before `02`, the first
  unstarted ticket. Story 36: a Vitest case where no ticket started shows the line first.
- Look check: Mock states mid-run-desktop and finished-desktop.

Phone (stories 38 to 38)

- Flow: "Epic order folds" repeats its open and close steps at 390px and asserts a fold row at least
  44px tall and no sideways scroll.
- Look check: Mock states mid-run-phone, fold-open-phone and finished-phone.

Design and archived epics (stories 39 to 42)

- Flows: "50. Design epic page", "9. Design progress to the end" and "24. Phone, Design page".
- Stories 39 and 40: the Go epic detail test for a design epic, and a Go test that an archived epic's
  detail comes in run order.
- Stories 41 and 42: Vitest cases for the Design page list and counter.

CLI (stories 43 to 43)

- The `gx server epics detail` check under "One list and run order". Add `--json` and expect the same
  order in `rows`.

**Mock states**

- `$(gx tickets root)/better-epic-page/mocks/03-mock-ordered-list.html`, `mid-run-desktop`, width 1128, fixture scenario `epic-order` (`order-mid-run-epic`), parts list, first-row, fold-row, fork-fold-row, not-started-line.
- `$(gx tickets root)/better-epic-page/mocks/03-mock-ordered-list.html`, `mid-run-phone`, width 358, fixture scenario `epic-order` (`order-mid-run-epic`), parts list, first-row, fold-row, fork-fold-row, not-started-line.
- `$(gx tickets root)/better-epic-page/mocks/03-mock-ordered-list.html`, `fold-open-desktop`, width 1128, fixture scenario `epic-order` (`order-mid-run-epic`, both folds open), parts list, first-row, fold-row, fork-fold-row, not-started-line.
- `$(gx tickets root)/better-epic-page/mocks/03-mock-ordered-list.html`, `fold-open-phone`, width 358, fixture scenario `epic-order` (`order-mid-run-epic`, both folds open), parts list, first-row, fold-row, fork-fold-row, not-started-line.
- `$(gx tickets root)/better-epic-page/mocks/03-mock-ordered-list.html`, `finished-desktop`, width 1128, fixture scenario `epic-order` (`order-finished-epic`), parts list, first-row.
- `$(gx tickets root)/better-epic-page/mocks/03-mock-ordered-list.html`, `finished-phone`, width 358, fixture scenario `epic-order` (`order-finished-epic`), parts list, first-row.

## Out of Scope

- The TUI's ticket lists. The web UI is the main UI.
- The Queue tab and the epic cards on the Epics page.
- Simulating agent slots or ticket sizes to predict timing. The scheduler's rule is the guess.
- A change to which ticket the scheduler claims next.
- A new ticket field for the first start, and any backfill of old start times.
- Remembering open folds across reloads.

## Further Notes

- "Run order" is defined in the glossary.
- The research on start times found no single field for a first start. The design uses the last
  start, so that research drives no code here.
- The mock shows the look, not the order rule. Its sample lists ticket 22 before 21, while the rule
  above lists 21 first. The rule wins.
- The mock's wording for the line, "before the first ticket not started yet", is replaced by the
  top-level rule above.
