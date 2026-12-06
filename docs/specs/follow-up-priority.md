# Urgent follow-ups

## Problem Statement

Judges start in the order of their follow-ups' age. When a burst of follow-ups waits for a free Judge
slot, a bug that stops ticket work, merges or the web UI waits behind ideas and small bugs filed
earlier. The Person has no way to say "judge this one first", and an agent that files a serious bug
has no way to say so either.

## Solution

A follow-up can be marked urgent. When Judges wait for a free slot, the Judge of an urgent follow-up
starts before the Judge of every non-urgent one, across every project. Among urgent follow-ups the
oldest goes first. The mark changes only the order: the Judge cap and the Judge pace still apply, and
a running Judge is never stopped.

The agent that files a bug decides alone whether it is urgent, by one written rule, and gives a
one-line reason. Agents never mark ideas on their own. The Person can turn the mark on or off on the
web Follow-ups page, on any follow-up whose Judge can still start. The page shows an "Urgent" tag on
rows and in the detail, lists urgent follow-ups first in the Waiting group, and says who set the mark
and why. The mark changes nothing once the follow-up's Judge has started.

## User Stories

Filing (agents)

1. As a filing agent, I want to mark a bug follow-up urgent when I file it, so that its Judge starts
   before the Judges of non-urgent follow-ups.
2. As a filing agent, I want one written rule for what is urgent (a bug happening now that stops
   tickets, merges or Judges, stops the Person from acting in the web UI, loses work or data or
   exposes a secret; any broken feature with no workaround the agent can use; a test that always fails
   on main), so that I do not guess.
3. As a filing agent, I want the rule to say a flaky test that passes on rerun is not urgent, so that
   flakes do not crowd out real breakage.
4. As a filing agent, I want the rule to say I never mark an idea, so that wishes do not jump the line.
5. As a filing agent, I want to stay with normal when it is not clear that the rule applies, so that
   the mark stays rare.
6. As a filing agent running unattended, I want to decide the mark myself with no question to the
   Person, so that ralph-loop and server-launched runs never stall on it.
7. As a filing agent, I want to give a one-line reason with my mark, so that the Person sees why I
   called it urgent.
8. As the Person, I want gx to refuse an agent's urgent mark that has no reason, so that every agent
   mark can be checked.
9. As a skill author, I want the calling skill to pass facts only and no urgent flag, so that one agent
   with one rule decides every mark.
10. As the Person, I want an agent to follow my direct request to mark a follow-up urgent or not
    urgent, even for an idea, so that my word beats the default rule.
11. As the Person, I want follow-ups that the gx server files itself to start as normal, so that
    automatic filings do not push ahead of real findings.
12. As a filing agent, I want gx to give no numeric limit on urgent marks, so that a real emergency is
    never refused. The written rule and the Person turning marks off keep the mark rare.

Duplicates

13. As a filing agent, I want to mark the open duplicate urgent when my new finding is urgent and it
    is not, so that a repeat of a real problem moves it up.
14. As the Person, I want an agent to never turn on a mark I turned off, so that my choice sticks even
    when the same bug is seen again.
15. As a filing agent, I want an already urgent duplicate (marked by an agent or by the Person) left as
    it is, so that its reason and its source of the mark stay.
16. As a filing agent, I want a duplicate that is archived, or a ticket in `test-health`, to get no
    mark, so that the mark stays on follow-ups that wait for a Judge.

Person on the web

17. As the Person, I want a "Mark urgent" button in the detail of a Needs you, Failed or Waiting
    follow-up, so that I can push one to the front of the line.
18. As the Person, I want a "Remove urgent" button on an urgent follow-up in those groups, so that I
    can take an agent's mark away.
19. As the Person, I want to turn the mark on or off with one click and no reason, so that it costs
    nothing.
20. As the Person, I want no button on Judging and Results follow-ups, so that I am not offered a
    change that does nothing.
21. As the Person, I want a reopened result to get the button once it is open again, so that I can mark
    the follow-up before its new Judge waits.
22. As the Person, I want gx to refuse a mark change on a follow-up whose Judge is running or that is
    closed, so that a stale page cannot change a follow-up the mark no longer affects.
23. As the Person, I want my removal to stick: gx remembers it, though the page shows nothing about it,
    so that an agent does not turn the mark back on.
24. As the Person, I want to turn the mark on again after I removed it, so that I can change my mind.

Page look

25. As the Person, I want an "Urgent" tag in the red tone of the Failed chip in the second line of a
    list row, before the project, so that I see urgent follow-ups at a glance.
26. As the Person, I want the same tag in the detail head after the state chip, so that the open
    follow-up shows it too.
27. As the Person, I want the tag on every open group (Needs you, Failed, Judging, Waiting) and never
    on a Results row, so that the tag only marks follow-ups that wait for or hold a Judge.
28. As the Person, I want the Waiting group to list urgent follow-ups first, oldest first among
    themselves, then the rest as today, so that the list shows the order Judges will start.
29. As the Person, I want an urgent follow-up that a source epic holds back to stay at the top with
    its "waits for" line, so that I see it is urgent and why it waits.
30. As the Person, I want the other groups to keep their order, so that the page does not jump.
31. As the Person, I want a line under the problem text, "Marked urgent by the filing agent" with the
    agent's reason under it, or "Marked urgent by you" with no reason line, so that I know who decided.
32. As the Person on a phone, I want the same tag, line and button in the one-column layout, with the
    button in the action row under the mark line, so that the phone has the same control.
33. As the Person, I want the sidebar rows, header counts and Results rows to show no urgent mark, so
    that the mark appears only where it can change something.

Scheduling

34. As the Person, I want an urgent follow-up's Judge to start before every non-urgent Judge that
    waits for a slot, so that serious bugs are judged first.
35. As the Person, I want urgent to go first across every project, so that one project's backlog does
    not hold up another project's emergency.
36. As the Person, I want the oldest urgent follow-up to go first among urgent ones, so that urgent
    follow-ups do not starve each other.
37. As the Person, I want a running Judge never stopped for an urgent one, so that work in progress is
    not lost.
38. As the Person, I want the Judge cap and the Judge pace to hold urgent Judges too, so that an
    urgent mark never burns the usage the pace protects.
39. As the Person, I want a mark I set or remove while a follow-up waits to apply at the next claim, so
    that the order matches the page.
40. As the Person, I want a Judge that waits only for a free slot, with its judge ticket already
    created, to count the mark at the moment gx claims, so that the mark works for the common case
    where a burst already has a ticket for each follow-up.
41. As the Person, I want the mark to count for the new Judge a Retry, a note or a non-recommended
    answer starts, so that an urgent follow-up is not sent to the back after a failure.
42. As the Person, I want the mark to change nothing once the follow-up's Judge has started, so that a
    started Judge is never reordered.

Existing data and records

43. As the Person, I want follow-ups filed before this change to read as normal with no one having
    decided, so that nothing jumps the line after the upgrade.
44. As the Person, I want a follow-up to keep its mark through a close and a reopen, so that a reopened
    urgent follow-up is still urgent.
45. As a gx maintainer, I want gx to tell "turned off by the Person" apart from "never marked" on the
    ticket, so that the sticky choice survives restarts.
46. As the Person, I want the glossary term "Urgent follow-up" to match the behaviour, so that people
    and agents use one name for it.

## Implementation Decisions

### The mark on a follow-up

- A follow-up ticket carries its urgency: urgent or normal, nothing in between. The ticket also
  records who set the current state (an agent or the Person) and, for an agent's mark, the one-line
  reason.
- The stored state tells three cases apart: never marked, urgent, and turned off by the Person. Never
  marked and turned off by the Person both read as normal for the order, and differ only in whether an
  agent may turn the mark on.
- The field names, the encoding and the way "who" is stored are the implementer's choice.
- The ticket schema change needs a new named migration step in the migrations steps file, and a
  refreshed schema snapshot (see `.ai/index.md`, "Adding a Migration step"). Old follow-ups read as
  never marked. The step never renames or reuses a released step name.
- The mark lives on the follow-up file. A close and a reopen move the file, so the mark moves with it.
  The page shows the mark on open groups only; Results rows show nothing.

### Who may change the mark

- **Agent route.** The `gx tickets follow-up` verbs are the agents' route. Filing a follow-up accepts an
  urgent request with a reason. A second verb marks an existing open follow-up urgent with a reason,
  for the dedupe outcome. The verb and flag names are the implementer's choice.
- **Reason required.** Both agent routes refuse an urgent mark with no reason, with their own error
  code, and print the gap.
- **Person turned it off.** The agent's route to an existing follow-up refuses when the stored state is
  "turned off by the Person". It does not change anything. The skill treats that refusal as a normal
  outcome and goes on. Because a new follow-up has no earlier choice, filing is never refused for it.
- **Already urgent.** The agent's route to an existing follow-up that is already urgent changes
  nothing: the first mark and its reason stay, whoever set it. It reports that it left the mark as it is.
- **Person route.** A new web write route turns the mark on or off on one follow-up. It takes no reason.
  Turning it on records "set by the Person" and drops any earlier agent reason. Turning it off records
  "turned off by the Person". Like the other follow-up writes, it is a web write route, with a CSRF
  guard.
- **Where it applies.** The Person's route and the agent's route to an existing follow-up both refuse
  when the follow-up is not open or its Judge is running (the Judging state). They allow Needs you,
  Failed and Waiting.
- **Idea filter.** gx does not refuse an agent's urgent mark on an idea. The skill rule says an agent
  does not mark ideas on its own, and the Person's direct request overrides it (story 10), and gx
  cannot tell a direct request from an own decision.
- **No limit.** There is no numeric cap on urgent marks.
- **Server-filed follow-ups.** Every path where the gx server files a follow-up leaves the mark unset.
  Only the Person marks them. The agent's filing route is not used by the server.

### Agent rule in the gx-follow-up skill

- The skill is the single place that holds the rule. It states what is urgent (story 2), what is not (a
  flaky test that passes on rerun; every idea), and the default: normal unless the rule clearly
  applies.
- Only the agent running the skill decides. Calling skills pass facts, and the skill's Inputs list gains
  no urgent flag. The skill follows a direct request from the Person in either direction, for a bug or
  an idea.
- It decides alone and never asks, also when `unattended`.
- Dedupe: on an open duplicate in `follow-ups`, when the new finding is urgent and the duplicate is
  not urgent, the skill marks the duplicate urgent with the reason, after it appends the "seen again"
  entry. The agent's route refuses when the Person turned the mark off. An archived duplicate and a
  `test-health` ticket get no mark.
- The shared follow-up format doc that the skill points to gets the filing flags, and the glossary
  entry stays in step with this rule.

### Scheduling order

- The mark counts when the scheduler claims a Judge, not when the judge ticket is created. The scan
  creates a judge ticket for every follow-up that needs one at once, so a follow-up that waits for a
  slot already has an open judge ticket.
- When the scheduler picks which open Judge to claim next, it sorts urgent first, and inside each class
  keeps the order it has today (judge ticket creation time, then address). This is the only change to
  the order. Across projects there is one sort. A Judge whose follow-up cannot be found, or whose
  record is missing, counts as normal.
- The mark is read from the follow-up at each claim pass, so a toggle applies at the next pass with no
  extra write. The judges package owns the answer to "is this judge's follow-up urgent". The scheduler
  asks it and does not parse follow-up tickets itself. The read must stay cheap on every poll tick
  (follow `idle-cost-audit` when adding it).
- Nothing else about a claim changes: the Judge cap, the Judge pace, a project's own cap, the usage
  windows and every other hold apply to urgent Judges exactly as to normal ones. A held Judge does not
  hold up the next one, so an urgent Judge that the pace holds lets a Judge of another harness that is
  not held start.
- A running Judge is never stopped. The mark has no effect on a Judge that has started.
- A new Judge for the same follow-up (Retry, a note, an answer other than the recommended one, Reopen)
  reads the mark again when it waits for a slot.
- The Waiting group's order and the scheduler's order use the same classes. Inside a class the page
  sorts as it does today, by the follow-up's age, while the scheduler keeps the judge ticket's age. They
  differ only for a follow-up that gets a second Judge, which already holds today. This spec does not
  change that.

### The follow-ups list

- Each open row carries the urgent state, who set it, and the reason, so the page needs no second
  read. The wire type and the generated TypeScript change together.
- The Waiting group sorts urgent first, then by the order it has today. The other groups keep their
  order.
- A follow-up held back by a source epic sorts by the same rule and keeps its "waits for" line.

### The web page

- The look is the approved mock "tag on the row, button in the detail" (mock states below). Row tag: an
  "Urgent" tag in the red tone of the Failed group chip, in the second line before the project, on
  every open group and never on Results. Detail: the same tag after the state chip, a line under the
  problem text, and one button in the action row before "Open follow-up".
- The button reads "Mark urgent" or "Remove urgent" and shows on Needs you, Failed and Waiting only.
  On Failed it sits after "Retry". On Needs you it sits before "Open follow-up", under the answer box.
  Judging and Results have no button.
- The line reads "Marked urgent by the filing agent" with the agent's reason under it, or "Marked
  urgent by you" with no reason line.
- Removing is one click: no confirm and no reason. After a removal the page shows nothing about it.
- On a phone the tag, line and button are the same in the one-column layout, and the button sits in the
  action row under the mark line.
- Sidebar rows, the header counts and Results rows have no urgent mark.
- The page writes through the same web write pattern as the other follow-up writes: one post helper
  and one handler on the page's writes object, and shows a refusal as an error as the others do.

### Docs and glossary

- The glossary already has "Urgent follow-up". Update it where behaviour differs (the Person's mark
  applies to a follow-up whose Judge can still start, not "any follow-up").
- The gx-follow-up skill gets the rule and the dedupe outcome; the shared follow-up format doc gets the
  filing flags.

## Testing Decisions

A good test checks external behaviour only: which Judge the scheduler starts, what a CLI verb prints
and refuses, what a route returns, what the page shows. It does not look at private helpers or at how
the mark is stored, except in the one migration check.

Seams, highest first, each with its reason:

- **Scheduler claim order: the server harness of the judge scheduling tests.** It starts a server with
  a fake runner and queued judges and asserts which Judges start under a cap. The order is the
  feature's core, and this seam already tests "judges start oldest first", so it needs urgent
  follow-ups seeded through the harness's judge fixtures (a record that names a follow-up that holds
  the mark).
- **The judges package (follow-up store and routes): the web toggle and the agent route rules.**
  This is where who may change the mark, the sticky off, the reason rule, the refusals for Judging and
  closed follow-ups, and the new-Judge-reads-the-mark rule are testable without a browser.
- **CLI verbs of `gx tickets follow-up`.** The filing flags and the existing-follow-up verb are
  tested as the skills use them: refusal without a reason, no change when the Person turned it off, no
  change when already urgent.
- **Follow-ups list (`followuplist`).** The row fields and the Waiting order (urgent first, source-epic
  hold kept). It is a pure read, and its tests already build rows from loaded epics.
- **Web page unit tests (Vitest, `FollowUpsPage`).** The tag, the line, the button per group and the
  post it sends, at both widths.
- **Playwright flows.** One new flow, in the existing Judge board file, drives the whole user path on
  the fixture. A second test in the Judge journey file covers the order on a real fixture server.
  Keep within the flow budget: add to existing numbers, not new ones, when the test budget guard asks.
- **Migration.** The schema snapshot guard test, run with the update flag after adding the step.

Prior art: the judge scheduling tests in the scheduler package (`JudgesStartBeforeQueuedTicketsOldestFirst`,
the judge cap tests), the Judge pace tests, the follow-ups list tests, the existing judge-board flow
(245), the Judge journey flow (234) and the CLI tests for `follow-up add`. Follow the gx test rules
skills (`gx-go-tests`, `gx-vitest-tests`, `gx-playwright-tests`).

## Verification

Run against a temporary gx server after the epic is built. The CLI flag names and the verb names are the
implementer's choice, so the verify ticket uses the names the implementer chose (read them with
`gx tickets follow-up --help` and `gx tickets follow-up add --help`).

Filing rule and agent route (stories 1 to 16)

- Flows: none exist for these stories.
- CLI and server checks, in a fixture project (scenario `judge`, shape `run`, project `demo`):
  - Filing a bug with the urgent request and a reason through `gx tickets follow-up add demo:follow-ups`
    exits 0 and prints the address; `gx tickets show <address>` shows an urgent state set by an agent and
    the reason.
  - Filing with the urgent request and no reason exits non-zero with its own error code and files
    nothing.
  - Filing without the request leaves the follow-up normal and never marked.
  - Marking an existing open follow-up urgent with a reason exits 0 and shows the mark. A second call
    with another reason exits 0, says it left the mark as it is, and the first reason stays.
  - After the Person removes the mark on the web (story 17 flow below), the existing-follow-up verb
    exits non-zero with a code that names "turned off by the Person" and changes nothing.
  - The verb on an open `test-health` ticket, an archived follow-up, or a follow-up with a running Judge
    refuses and changes nothing.
  - The gx-follow-up skill text holds the rule, the dedupe outcome and no urgent input (read it with
    Read; this is a content check).
- Server-filed follow-ups: filing one the server files itself (the fixture's reporter hook: write
  `demo:legacy` to the `reporter-follow-up` file, see flow 239) gives a follow-up that is not urgent
  and has no mark; `gx tickets show` shows no urgent state.
- New flows or scenarios to write: a CLI-level test in the follow-up add tests for each check above.

Person's toggle and the page (stories 17 to 33)

- Flows: 245 (Judge board, three tests) and 235 (Judge question and failure: failures and person
  actions) cover the groups, the actions and the detail.
- Checks: in scenario `judge`, shape `board`, with urgent marks seeded (see below):
  - Select a Waiting row: the detail shows "Mark urgent"; click it: the row gets the "Urgent" tag in its
    second line before the project, the detail head shows the tag after the state chip, the line
    "Marked urgent by you" shows with no reason line, the button reads "Remove urgent", and the row moves
    to the top of Waiting.
  - Select an agent-marked row: the line reads "Marked urgent by the filing agent" with the reason
    under it; click "Remove urgent": the tag, the line and the sort position go away, and the page shows
    nothing else about it.
  - Needs you and Failed details show the button in their action row (Failed after "Retry"; Needs you
    before "Open follow-up", under the answer box). Judging and Results rows have no button, and a
    Results row has no tag.
  - A source-epic hold (flow 239): an urgent follow-up that waits for `demo:checkout` is first in
    Waiting and keeps "Waits for demo:checkout".
  - A mark change request for a follow-up whose Judge is running, posted from a stale page, is
    refused and the page shows the refusal.
  - Header counts and sidebar rows show no urgent mark.
- Mock states: `urgent-selected` (below) and `normal-selected` (below) cover the 1280 px look; `phone-list`
  and `phone-detail` cover the phone.
- New flows or scenarios to write: seed urgent marks in the `board` shape (or a new shape of the `judge`
  scenario that the implementer names): at least three urgent rows in Waiting, one agent mark with a
  reason, one Person mark, one urgent row in Needs you and one in Failed; add the marks to flow 245 and
  its 390 px test.

Scheduling (stories 34 to 42)

- Flows: 234 (Judge journey: closes) for a Judge that starts and closes.
- Checks: scenario `judge`, shape `run`, judge limit 1, agents held:
  - File three bug follow-ups in `demo` and `side` in the order A, B, C, then mark C urgent before the
    first Judge gets a slot: C's Judge starts first, then A, then B, and the Judge cap of 1 holds.
  - Two urgent follow-ups, one in `demo` and one in `side`, the older one starts first.
  - A running Judge is not stopped when a newer follow-up is marked urgent.
  - With one Judge start per hour and a Judge already started, an urgent follow-up's Judge still waits
    for the next start and shows the pace cause in Waiting.
  - A Judge whose follow-up is marked urgent after its judge ticket exists starts before an older
    non-urgent Judge at the next claim.
  - "Retry" on a failed urgent follow-up starts a new Judge that counts the mark.
  - A mark removed or added after the Judge started has no effect on that Judge.
- New flows or scenarios to write: a second test in flow 234 for the order check; the seeded
  follow-ups need a `judge_hook` `hold` on each Judge so the order stays visible.

Existing data (stories 43 to 46)

- Flows: none.
- Checks: start the fixture with the pre-change seed that the restart and migration scenario uses
  (`migration`, with the follow-up migration step pending), run the new step, and see that
  `gx tickets show demo:follow-ups/1003` has no urgent state and the Follow-ups page shows no tag.
  Close and Reopen an urgent follow-up through the page: the reopened follow-up is urgent. The schema
  snapshot test passes (`go test ./migrations -run TestSchemaSnapshot`).
- `GLOSSARY.md` "Urgent follow-up" matches the behaviour (read it with Read).
- New flows or scenarios to write: add an urgent seed to the `migration` scenario's follow-ups.

Mock states

- `$(gx tickets root)/follow-up-priority/mocks/02-urgent-look-on-follow-ups-page.html`, state
  `urgent-selected`, width 1280, fixture scenario `judge` shape `board` with urgent marks seeded (new:
  see "New flows or scenarios to write" above), parts `sidebar`, `nav-buttons`, `page`, `header`,
  `ready-epic`, `filters`, `list`, `row-<title>` per list row, `row-urgent-tag-1`, `row-urgent-tag-2`,
  `row-urgent-tag-3`, `detail`, `detail-scroll`, `detail-urgent-tag`, `mark-line`, `urgent-button`.
- `$(gx tickets root)/follow-up-priority/mocks/02-urgent-look-on-follow-ups-page.html`, state
  `normal-selected`, width 1280, fixture scenario `judge` shape `board` with urgent marks seeded (new),
  parts `sidebar`, `nav-buttons`, `page`, `header`, `ready-epic`, `filters`, `list`, `row-<title>` per
  list row, `row-urgent-tag-1`, `row-urgent-tag-2`, `row-urgent-tag-3`, `detail`, `detail-scroll`,
  `urgent-button` (no `detail-urgent-tag` and no `mark-line`: the selected follow-up is normal).
- `$(gx tickets root)/follow-up-priority/mocks/02-urgent-look-on-follow-ups-page.html`, state
  `phone-list`, width 390, fixture scenario `judge` shape `board` with urgent marks seeded (new), parts
  `sidebar`, `nav-buttons`, `page`, `header`, `filters`, `ready-epic`, `list`, `row-<title>` per list
  row, `row-urgent-tag-1`, `row-urgent-tag-2`, `row-urgent-tag-3`.
- `$(gx tickets root)/follow-up-priority/mocks/02-urgent-look-on-follow-ups-page.html`, state
  `phone-detail`, width 390, fixture scenario `judge` shape `board` with urgent marks seeded (new),
  parts `sidebar`, `nav-buttons`, `page`, `header`, `filters`, `ready-epic`, `detail`, `detail-scroll`,
  `detail-urgent-tag`, `mark-line`, `urgent-button`.

## Out of Scope

- Urgency in the Ready epic: the order or a tag of ready tickets. Urgent only orders Judge starts.
- Urgent skipping the Judge pace or the Judge cap. Urgent only changes the order.
- More than two levels (urgent or normal).
- A web form for filing a follow-up.
- A numeric limit on urgent marks.
- Any urgent mark on the sidebar rows, the header counts, or Results rows.
- A change to how the scheduler orders non-urgent Judges.
- Urgent marks that the gx server sets itself.

## Further Notes

- The look was approved with a prototype on the throwaway branch `prototype/follow-up-priority-urgent`,
  which never goes into main. Build the page from the real page and the stored mock, not from that code.
- The Person's removal is invisible on the page by decision. It is stored so the agents' route can refuse.
- The page's order within a class (follow-up age) and the scheduler's order within a class (judge ticket
  age) can differ for a follow-up that got a second Judge. That gap exists today for the whole Waiting
  group. If it matters, it is a separate follow-up.
- A held Judge does not hold up the next one in the claim loop today. An urgent Judge that the pace
  holds for one harness still lets a Judge of another harness start.
