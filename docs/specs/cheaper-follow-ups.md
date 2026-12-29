# Cheaper follow-ups

Terms (Follow-up, Judge, Fix batch, Ready epic) are in `GLOSSARY.md`. A **waiting** Ready epic is one
that was never queued.

## Problem Statement

Building ready follow-ups costs too much, and one bill can grow very large. A Ready epic takes every
ready follow-up until the Person queues it, with no limit. The sixth Ready epic of gx held 302
follow-ups in 189 implement tickets and cost $145.41 (batch size research, run on 2026-12-29).

The implement tickets also pay the 1-hour prompt cache write price, although most of them never
pause long enough to need it. And many follow-ups that touch neighbouring code still get a ticket of
their own.

## Solution

- Every Claude implement ticket uses the 5-minute prompt cache.
- One Ready epic holds at most 40 tickets made from follow-ups. The next follow-up opens a second
  Ready epic. The limit is a setting that a project can override.
- More related follow-ups share one ticket: files in neighbouring folders also count as related.

The code review does not change.

## User Stories

1. As the Person, I want every Claude implement ticket and its subagents to use the 5-minute prompt
   cache, so that building costs less at list price.
2. As the Person, I want a Ready epic to stop taking new tickets when it is full, and the next
   follow-up to open another one, so that no single epic bill grows very large.
3. As the Person, I want the tickets of a split follow-up to stay in one Ready epic, so that their
   order holds.
4. As the Person, I want to set the limit in Settings, for all projects or for one, so that I choose
   how large one bill gets.
5. As the Person, I want a follow-up to join a related ticket in any waiting Ready epic, a full one
   too, so that the limit does not create more tickets than needed.
6. As the Person, I want follow-ups in neighbouring folders to share a ticket, so that fewer tickets
   are built.
7. As the Person, I want the "Ready epic" menu to tell me which epic is which and which are full, so
   that I pick the one to queue.
8. As the Person, I want each Ready epic's Summary to say what it still takes, so that I am not told
   something false when several epics wait.
9. As the Person, I want an epic blocker that I removed to stay removed until there is a new reason
   to wait, so that an unrelated follow-up does not undo my choice.
10. As the Person, I want a Close or a Move to remove the notes about the removed ticket from every
    waiting Ready epic, so that no agent reads about a fix that will not happen.

## Implementation Decisions

### Cache lifetime

- A Claude launch of a ticket of type `implement` sets the 5-minute cache lifetime for the session
  and for its subagents. This covers follow-up tickets, review fix tickets, their child tickets and
  one-off implement tickets. A ticket with no type counts as `implement`.
- It uses the same pair of settings that verify parts and Judges use.
- Every other ticket keeps the cache lifetime it has. Codex launches are unchanged.

### The limit setting

- A new setting in the "Fix batches" group, named "Tickets per Ready epic", with the help text "The
  most tickets made from follow-ups that one Ready epic holds."
- A whole number, at least 1, default 40. It has no "0 means none" value. A project can override it.
- It follows the other Fix batch settings: the same validation, the same clamp of a value below 1,
  and a change applies to the next follow-up with no restart.
- The implementer picks the config key.

### What counts toward the limit

- A Ready epic is full when its implement tickets made from follow-ups reach the limit. Cancelled
  tickets do not count. The code review ticket, the review's fix tickets and tickets a person added
  do not count.
- A join adds no ticket, so it never counts.

### Which epic takes a new ticket

- Several Ready epics can wait at once in one project.
- A new ticket goes only into the newest Ready epic of the project, by creation time and not by
  name. Queued epics count in this pick. If the newest is queued or full, gx creates the next one,
  with a code review ticket and the project's merge settings.
- All parts of a split follow-up go into one epic. If they do not all fit in the newest epic, they
  all go into a new one. An epic with no ticket made from a follow-up takes them even when they are
  more than the limit.
- After a Close or a Move, an older epic takes no new ticket while a newer one exists. The newest
  one takes tickets again once it is below the limit. When the newest epic is removed, the next
  newest is the newest.
- A waiting epic that holds more tickets than a lowered limit keeps them and takes no new ones.
- A full epic waits until the Person queues it.

### Which ticket a follow-up joins

- The join candidates are the tickets of all waiting Ready epics, full ones included, under one rule
  and oldest first. Only a follow-up with one part joins, a split part takes no join, and the two Fix
  batch limits and the same-harness rule apply.
- A follow-up never joins a ticket that is older than another unbuilt ticket with the same cause or
  file, in any Ready epic, queued or not. "Unbuilt" means the same as in the waiting rule. So a join
  never makes an epic wait for a newer one. It can still make the joined ticket's epic wait for an
  older one, under the waiting rule.
- With no fitting candidate, the follow-up gets a new ticket in the newest epic.

### Related follow-ups

- A join tries, in this order: the same cause, a shared file, the same folder, then neighbouring
  folders. Each step goes oldest first.
- The new last step: a file of one and a file of the other are in folders with the same parent, or
  one is in a folder and the other in its direct parent. Only the direct parent counts. The repo
  root never counts as a folder or a parent.
- The new step decides joins only. A shared parent folder is never a reason to wait.
- The rule that a newer ticket with the same cause or file stops a join covers this step too.
- The limits stay at 4 follow-ups and 77,000 work tokens per ticket. There is no setting for the new
  step.

### Epic blockers

- The waiting rule is unchanged: a newer Ready epic waits as a whole for an older one that holds an
  unbuilt ticket with the same cause or file.
- A publish adds an epic blocker only for a new reason to wait: a ticket it wrote or joined now names
  an older ticket in that epic that it did not name before. So a blocker the Person removed does not
  come back on an unrelated follow-up.
- Removing a gx blocker that no ticket needs any more is unchanged.

### Close and Move

- A Close or a Move removes the "Older fix" lines that name a removed ticket from every waiting Ready
  epic of the project, not only from its own. A queued epic is never changed.
- The cleanup is part of the action: if any write fails, every epic is put back as it was.

### Summary texts

- A new Ready epic's Summary reads: "Waiting to be queued. New tickets go into the newest ready epic
  until it is full. Related follow-ups can still join tickets here."
- Queueing the epic or one of its tickets changes it to: "Queued. It takes no more ready follow-ups."
- An epic that already waits at upgrade time keeps its Summary until it is queued.

### Ready epic button and menu

- The list the button reads holds, per waiting Ready epic with at least one follow-up, whether it is
  full under the project's limit. The implementer picks the field name.
- A menu row shows the project and the epic's name, then the follow-up count, and "Full" on a full
  epic: `gx · ready-follow-ups    152 · Full`, or `gx · ready-follow-ups-2    29`.
- Rows are ordered by project, then oldest epic first.
- The button's total is the sum of the rows. With one waiting epic the button stays a plain link,
  full or not. With none it is hidden.
- A full row can be picked like any other. No row is disabled.
- The menu keeps the shared menu's keyboard behaviour: Escape closes it and focus returns to the
  button.
- The epic card is unchanged.

### Locks, failures and restart

- A publish or a removal that reads or writes several Ready epics locks them in the shared lock
  order, and checks under the lock that each epic it changes is still waiting. So a queue action
  cannot slip between the check and the write.
- How a failed publish, and a server restart in the middle of one, are handled is unchanged.

### Glossary and docs

- The `GLOSSARY.md` entries "Ready epic" and "Fix batch" say that several Ready epics can wait, that
  each has a limit, and that only the newest takes new tickets.
- ADR 0054 no longer speaks of the project's one Ready epic.
- The configuration reference and the generated config schemas list the new setting.

## Testing Decisions

A good test checks what a person or a caller can see: the launch environment, the tickets and epics
on disk, the page data and the rendered menu. It does not check internal helpers.

Seams, all of them existing:

- The launch environment of a ticket. One table test already pins the cache lifetime per ticket type.
  It changes: a Claude implement ticket now gets the short lifetime.
- The batch rule's choose function, for the neighbouring-folder step. It is pure, so it covers the
  folder cases cheaply.
- Publishing and removing a follow-up in a Ready epic. This is the highest seam for the limit, the
  choice of epic, joins across epics, blockers (one that comes from a join included) and "Older fix"
  lines.
- The follow-up list the server builds, for the full flag and the row order.
- A vitest test of the Follow-ups page, for the menu rows.
- The existing Settings page flow, which already checks the other two Fix batch limits.

Prior art: the batch rule tests, the Ready epic publish and remove tests, the follow-up list's Ready
epic count test and the page's Ready epic menu test.

## New e2e flows

New e2e flows: 0

The Settings page flow 200 gains a step for the new setting. Every other behaviour is a server rule
or a render rule, which Go tests and vitest cover.

## Verification

Cache lifetime (story 1)

- Run `gx brief go-test ./server/sched -run TestAgentEnv`: exit 0. The table covers a Claude
  implement ticket (short lifetime), a Codex implement ticket (no cache variables), a Claude lone
  verify ticket (no cache variables) and a Claude verify part (short lifetime).

Limit and next epic (story 2)

- Fixture: the `judge` scenario, shape `batch`. In the web Settings page of project `demo`, set
  "Tickets per Ready epic" to 2.
- File three follow-ups in `demo:follow-ups` one at a time with `gx tickets follow-up add`, waiting
  for each to be promoted. The first line of each Problem is, in turn,
  `judge: ready files=a1/one.go estimate=2000`, `judge: ready files=b1/two.go estimate=2000` and
  `judge: ready files=c1/three.go estimate=2000`.
- `gx tickets show demo:ready-follow-ups --brief`: two implement tickets and the review ticket.
- `gx tickets show demo:ready-follow-ups-2 --brief`: one implement ticket and the review ticket.
- Neither epic is queued.

Split follow-up (story 3)

- Fixture: the `judge` scenario, shape `batch`. In the web Settings page of project `demo`, set
  "Tickets per Ready epic" to 2.
- File two follow-ups in `demo:follow-ups` one at a time, waiting for each to be promoted. The first
  Problem lines are `judge: ready files=a1/one.go estimate=2000` and
  `judge: ready parts=2 files=d1/x.go estimate=2000`.
- `gx tickets show demo:ready-follow-ups --brief`: one implement ticket.
- `gx tickets show demo:ready-follow-ups-2 --brief`: both parts.

Setting (story 4)

- Run `gx brief -C webui playwright settings-page.e2e.ts 200`: exit 0. The flow's new step reads
  "Tickets per Ready epic" with the value 40, saves 30 and finds it in the config file beside the
  other two Fix batch limits.
- On a fixture of the `judge` scenario, shape `batch`: the web Settings page of project `demo` shows
  "Tickets per Ready epic" in "Fix batches" with the help text "The most tickets made from follow-ups
  that one Ready epic holds.", and saves a project value. A value of 0 is not accepted.

Join into a full epic (story 5)

- Fixture: the `judge` scenario, shape `batch`. In the web Settings page of project `demo`, set
  "Tickets per Ready epic" to 1.
- File three follow-ups in `demo:follow-ups` one at a time, waiting for each to be promoted. The
  first Problem lines are `judge: ready files=a1/one.go estimate=2000`,
  `judge: ready files=b1/two.go estimate=2000` and `judge: ready files=a1/one.go estimate=2000`.
- `gx tickets show demo:ready-follow-ups --brief`: one implement ticket, holding the first and third
  follow-ups.
- `gx tickets show demo:ready-follow-ups-2 --brief`: one implement ticket, holding the second.
- No third Ready epic exists.

Neighbouring folders (story 6)

- Fixture: the `judge` scenario, shape `batch`, with the default settings.
- File four follow-ups in `demo:follow-ups` one at a time, waiting for each to be promoted. The first
  Problem lines name, in turn, `files=server/judges/a.go`, `files=server/projects/b.go`,
  `files=webui/c.go` and `files=server/d.go`, each as
  `judge: ready files=<file> estimate=2000`.
- `gx tickets show demo:ready-follow-ups --brief`: two implement tickets. One holds the first,
  second and fourth follow-ups. The other holds the third.
- That epic has no `blocked_by`.

Menu (story 7)

- Fixture: the `judge` scenario, shape `batch`. In the web Settings page of project `demo`, set
  "Tickets per Ready epic" to 2.
- File three follow-ups in `demo:follow-ups` one at a time, waiting for each to be promoted, with the
  first Problem lines `judge: ready files=a1/one.go estimate=2000`,
  `judge: ready files=b1/two.go estimate=2000` and `judge: ready files=c1/three.go estimate=2000`.
- On the web Follow-ups page at 1280 px and 390 px: the button reads "Ready epic · 3". Its menu lists
  `demo · ready-follow-ups` with "2 · Full", then `demo · ready-follow-ups-2` with "1". Escape closes
  the menu and focus returns to the button. Picking the full row opens that epic's page.
- Queue the second epic with `gx server queue add demo:ready-follow-ups-2`: the button reads
  "Ready epic · 2" and is a plain link to the first epic.
- Run `gx brief -C webui vitest src/followups`: exit 0.

Summary texts (story 8)

- Fixture: the `judge` scenario, shape `batch`. File one follow-up in `demo:follow-ups` with the
  first Problem line `judge: ready files=a1/one.go estimate=2000` and wait for it to be promoted.
- `gx tickets show demo:ready-follow-ups`: the Summary reads "Waiting to be queued. New tickets go
  into the newest ready epic until it is full. Related follow-ups can still join tickets here."
- `gx server queue add demo:ready-follow-ups`: exit 0. The Summary then reads "Queued. It takes no
  more ready follow-ups."

Removed blocker (story 9)

- Fixture: the `judge` scenario, shape `batch`. In the web Settings page of project `demo`, set
  "Tickets per Ready epic" to 1 and "Follow-ups per Fix batch" to 1.
- File two follow-ups in `demo:follow-ups` one at a time, waiting for each to be promoted, both with
  the first Problem line `judge: ready files=a1/one.go estimate=2000`.
  `gx tickets show demo:ready-follow-ups-2` shows `blocked_by` on `demo:ready-follow-ups`.
- Run
  `gx server epics blocker demo:ready-follow-ups-2 --remove demo:ready-follow-ups`: exit 0.
- File a follow-up with `judge: ready files=c1/three.go estimate=2000` and wait for it to be
  promoted: `demo:ready-follow-ups-2` still has no `blocked_by`.
- File a follow-up with `judge: ready files=a1/one.go estimate=2000` and wait for it to be promoted:
  `demo:ready-follow-ups-4` waits for both `demo:ready-follow-ups` and `demo:ready-follow-ups-2`, and
  `demo:ready-follow-ups-2` still has no `blocked_by`.

Blocker from a join (story 9)

- Fixture: the `judge` scenario, shape `batch`. In the web Settings page of project `demo`, set
  "Tickets per Ready epic" to 1 and "Follow-ups per Fix batch" to 2.
- File three follow-ups in `demo:follow-ups` one at a time, waiting for each to be promoted. The
  first Problem lines are `judge: ready files=a/x.go estimate=2000`,
  `judge: ready files=a/x.go estimate=2000` and `judge: ready files=a/y.go estimate=2000`.
  `demo:ready-follow-ups-2` holds the third and has no `blocked_by`.
- File a follow-up with `judge: ready files=a/x.go estimate=2000` and wait for it to be promoted: it
  joins the ticket in `demo:ready-follow-ups-2`, which gets an "Older fix" section, and that epic now
  has `blocked_by` on `demo:ready-follow-ups`.

Close and Move cleanup (story 10)

- Fixture: the `judge` scenario, shape `batch`. In the web Settings page of project `demo`, set
  "Tickets per Ready epic" to 1 and "Follow-ups per Fix batch" to 1.
- File two follow-ups in `demo:follow-ups` one at a time, waiting for each to be promoted, both with
  the first Problem line `judge: ready files=a1/one.go estimate=2000`. The ticket in
  `demo:ready-follow-ups-2` has an "Older fix" section that names the first epic's ticket.
- On the web page of `demo:ready-follow-ups`, press "Close" on its follow-up and pick the obsolete
  reason. That epic is gone. The ticket in `demo:ready-follow-ups-2` has no "Older fix" section, and
  the epic has no `blocked_by`.

## Out of Scope

- Cheaper code review: quality reviewers that skip test files, and Spec ranges grouped by shared
  files. Skipping test files could lose real bug finds.
- Fewer "idea" follow-ups filed by reviews. The saving is unknown.
- A full Ready epic that queues itself. The Person starts each epic.
- Higher Fix batch limits. The Person can raise both in Settings.

### Left out

- Extra: a notification when a Ready epic is full.
- Rare case: tickets that a person moves by hand between Ready epics can make two epics need each
  other. gx refuses that blocker, as it refuses any cycle.
- Rare case: the server stops after a publish writes an "Older fix" line and before it writes the
  epic blocker. The blocker can stay missing. The ticket still shows the line.
- Rare case: after a Close or a Move, an older epic below the limit shows no "Full" mark, although it
  takes no new tickets.
- Rare case: a ticket made from a follow-up that a person moves into a Ready epic by hand may count
  toward the limit.

## Further Notes

- Both savings are calculations, not test runs. All prices are list prices.
- Cache: over 1,488 Claude implement tickets finished since 2026-12-10 ($957.58), the 5-minute
  lifetime saves $157.33 on writes and loses $31.66 to pauses over 5 minutes, about $122.60 net
  before about $3 of cold starts. 122 tickets would have cost more, by $1.02 at most (batch size
  research, run on 2026-12-29). ADR 0054 says the allowance saving is unproven, between zero and
  about 10%.
- Neighbouring folders: $4.50 to $7.20 of $145.41 on the sixth Ready epic, about 15% less with the
  5-minute cache (same research). It is probably too high, as these follow-ups are less closely
  related.
- The limit makes each bill smaller. It does not make a follow-up cheaper.
- With several waiting epics, an older one that is never queued holds back every newer epic that
  shares a cause or a file with it. This is the waiting rule as it stands, and it can now apply to
  more epics at once.

## Self-decided design questions

1. **Which tickets get the 5-minute cache?** Claude tickets of type `implement`, follow-up and
   review fix tickets and their subagents included. Every other ticket keeps what it has, and Codex
   is unchanged. The Person asked for all Claude implement tickets.
2. **Does a ticket with no type count as `implement`?** Yes. gx already treats it so elsewhere.
3. **What are the new limit's bounds?** Whole number, minimum 1, no "0 means none", default 40,
   project override. It follows the other Fix batch settings.
4. **Do cancelled tickets count toward the limit?** No. They are never built, so they add no cost.
5. **What is the newest Ready epic when a newer one was removed or archived?** The newest one that
   is still among the project's epics, queued ones included. It needs no stored history.
6. **Does a newer related ticket in a queued epic stop a join?** Yes, while it is unbuilt. A batch
   is never older than another unbuilt related ticket, and this keeps that rule with several epics.
7. **What is a new reason to wait?** A newly named older ticket. It is what the "Older fix" lines
   already record, so no new stored state is needed.
8. **What if the cleanup in another epic fails?** The whole Close or Move is put back, as a failure
   in its own epic does.
9. **Where does the "Full" mark show?** Only in the menu rows. A single-epic button and the epic card
   stay as they are.
10. **What happens on a publish failure or a restart in the middle?** It is unchanged.
11. **Do the CLI help texts and refusals that say "the open Ready epic" change?** No. Each still
    points at the one waiting epic that holds the follow-up.
12. **Which docs change?** The glossary, ADR 0054 and the configuration reference. Older specs stay
    as the record of their time.
13. **Does the verification need a new fixture?** No. The `batch` shape of the `judge` scenario makes
    two waiting epics once the limit is set low.
14. **New e2e flows?** None. The Settings page flow gains a step.
