# Pages show every Slice

Source: map `gx:multi-impl-slice-pages`, map tickets 01 to 06. Milestone `slice-pages` of the
Initiative `gx:multi-impl`. The rules of `docs/specs/multi-impl-slices.md` on names, the split card,
publish, the release rule and the Branch step hold unless this spec changes them.

## Problem Statement

A split Design has two or more Slices, but the web mostly shows the first one. The Person cannot open
the later Slices from the Design page, the map page, the archived Design page or the Initiative page.
"Open design" on a later Slice can open another Slice.

A later Slice can be queued early, and then nothing on the Design card or its own page says so. Hold
is offered and the server refuses it. The web has no way to take any epic off the queue. The command
line removes an epic while its ticket runs, and gx then still merges it, investigates its failures or
queues it again.

The order of Slices cannot be changed after publish.

## Solution

The Design page lists every Slice with its state and progress, and the other pages link to each one.
Each Slice page says "Slice N of M" and links to its neighbours.

The Person changes the order of Slices that have not started, with a command or with arrows on the
Design page. gx refuses a move that would break a dependency or the queue order.

Slices are queued first to last and removed last to first. Every queued epic gets a "Remove from
queue" button. A removed epic lets its running tickets finish and then does nothing by itself until
the Person queues it again.

## User Stories

1. As a Person, I want the Design page of a split Design to list every Slice in order with its number, link, title, state and done count, so that I see the whole delivery in one place.
2. As a Person with a one-Slice Design, I want its pages to look as they do today, so that nothing new appears where there is no split.
3. As a Person, I want each row of the Slice list to say whether the Slice is waiting, queued, running, merged, needs me or has an open PR, so that I know where to act.
4. As a Person, I want the Slice list to show which Slices each Slice needs, so that I know which moves can work.
5. As a Person on a Slice page, I want a "Slice N of M" line with links to the Design, the previous Slice and the next Slice, so that I can walk the chain.
6. As a Person on a live or archived Slice page, I want "Open design" to open the Design, so that it never opens another Slice.
7. As a Person on the page of a queued later Slice, I want to see that it is queued, so that a waiting Slice and a queued one look different.
8. As a Person on the map page of a split Design, I want one open link per Slice, so that I can open any Slice.
9. As a Person on an archived split Design, I want an open link and a Retro button per Slice, so that finished work stays reachable.
10. As a Person, I want the Design page's Retro step to have one row per Slice and to be Done only when every Slice's Retro is, so that a first Retro does not hide the others.
11. As a Person on the Initiative page, I want each Milestone row to link every Slice in order and mark the merged ones, so that I see how far the Milestone is.
12. As a Person on the Initiative page with no gate yet, I want the text to say that the gate runs when every Slice is merged, so that I do not run it too early.
13. As a Person or Agent, I want `gx tickets slices order` to set a new order of Slices, so that I can change the delivery order from the command line.
14. As a Person, I want move up and move down buttons on the Slice rows, so that I can reorder without the command line.
15. As a Person, I want the first Slice and every started Slice to keep their places, so that a reorder never touches work in progress.
16. As a Person, I want a move that puts a Slice before one it needs to be refused and to name it, so that no Slice is built before its base.
17. As a Person, I want a move that breaks the queue order to be refused and to name the Slice, so that a queued Slice never waits on an unqueued one.
18. As a Person, I want a move to be refused when a ticket's `base:` names a ticket of a Slice that would come after it, naming both tickets, so that no ticket starts from a branch that does not exist.
19. As a Person, I want a reorder of a one-Slice or not fully published Design to be refused, so that the command never half-changes a Design.
20. As a Person, I want a reorder to rewrite only the order and the blockers between the Slices, so that names, branches, outside blockers and the spec stay as they are.
21. As a Person, I want a queued Slice that has not started to stay queued when it moves, so that a reorder does not cost me my queue.
22. As the Design Agent, I want a repeat publish after a reorder to keep the new order, so that publish stays safe to run again.
23. As a Person, I want the Agent to record what each Slice needs and to show it on the split card, so that I can correct it before publish.
24. As a Person, I want `gx tickets draft` to refuse a wrong needs list, so that a reorder can trust it.
25. As a Person, I want the split card again when only a needs list changes, so that I confirm what a later reorder will allow.
26. As a Person with a split Design published before this change, I want each Slice recorded as needing all earlier ones, so that no old Design can be reordered unsafely.
27. As a Person, I want a Slice to be queued only after the one before it is queued, merged or finished, so that the queue matches the order of work.
28. As a Person, I want the Queue button of a Slice that cannot be queued yet to be greyed and to name the Slice to queue first, so that I know what to press.
29. As a Person, I want a Slice to be removed from the queue only when no later Slice is queued, so that the queue never has a gap.
30. As a Person, I want the Design card to say when a later Slice is queued, so that its queue slot is not hidden.
31. As a Person, I want Hold greyed on a Design with a queued Slice and to name that Slice, so that the web agrees with the server.
32. As a Person, I want a "Remove from queue" button on the page of every queued epic, so that I do not need the command line.
33. As a Person, I want to remove an epic while its tickets run, let them finish, and have no new ticket start, so that I can stop an epic without losing work.
34. As a Person, I want removing an epic, or its last queued ticket, to take the whole epic off the queue, so that single queued tickets do not keep it alive.
35. As a Person, I want a removed epic with running tickets to say it is stopping and which tickets still run, so that I know when it is quiet.
36. As a Person, I want Queue on a stopping epic to cancel the stop, so that I can change my mind.
37. As a Person, I want gx to start nothing by itself on a removed epic, so that "removed" means stopped.
38. As a Person, I want a removed epic whose tickets are all done to wait in "Needs you" with Merge or Create PR, so that finished work is not merged without me and not forgotten.
39. As a Person, I want every other removed, unmerged epic to offer Queue even with no open ticket, so that no epic is stuck.
40. As a Person, I want gx to investigate, when I queue the epic again, the failures that happened while it was removed, so that nothing is skipped.
41. As a Person, I want Retry, or an answer that needs a new Agent, to queue a removed epic again, so that its other tickets also run.
42. As a Person who merged a removed epic or its PR myself, I want gx to record the merge, so that the next Slice is released.

## Implementation Decisions

### Words used here

- A **started** Slice has its branch, or a ticket that has left `open`. A merged Slice is started.
- A **finished** Slice has every ticket done or cancelled.
- A **removed** epic is one the Person took off the queue, so that it has no queue entry left. gx's own removal of a finished or merged epic never counts. An epic that was never queued is not removed.
- A **stopping** epic is a removed epic with a ticket still running.

The GLOSSARY records "removed" and "stopping".

### Slice list on the Design page

- A Design with 2 or more Slices shows a "Slices" list where, and when, the single "Open implementation epic" link shows today. It replaces that link. A one-Slice Design keeps the link.
- One boxed row per Slice in list order holds its position, a link to the epic, its title, the Slices it needs (by their current position), its state, its done and total tickets, and the move buttons.
- The state is one of six words. When two fit, the first in this list wins:
  1. merged;
  2. needs you, by the same rule that puts an epic card in "Needs you" (a paused or asking ticket, a blocked merge, ready to merge or to open a PR);
  3. running, which also covers merging, writing the PR text, fixing CI and stopping;
  4. PR open;
  5. queued;
  6. waiting.
- A listed Slice's address, title, needs, state, counts and queued flag all come from the server. So do three facts about its arrows: whether the row has them, whether up is live and whether down is live. The page computes none of the rules.
- The list updates without a reload when a Slice changes.

### Slice page

- Every Slice page of a split Design, live or archived, has a line "Slice N of M of <Design>". The Design name links to the Design page. Links to the previous and next Slice show when they exist. A link to an archived Slice opens its archive page.
- "Open design" opens the Design that lists the Slice, whatever the current Slice is. Archived Slice pages get the button too.
- The status of a queued Slice that waits on the one before it says that it is queued.
- A one-Slice Design's Slice page has no Slice line.

### Other pages

- The map page header of a split Design has one "Open <Slice epic>" button per existing Slice, in order, instead of "Open implementation epic".
- The archived page of a split Design has one "Open <Slice epic>" button and one Retro button per Slice, instead of the single ones.
- The Retro step of a split Design shows when any Retro exists. It then has a row for the Design's Retro, if any, and one row per Slice, named so that the Person can tell the Slices apart. A Slice with no Retro yet has a row with no link. The step is Done only when the Design's Retro, if any, and every Slice's Retro are done or skipped.
- An Initiative Milestone row of a split Design has a "Slices:" line with one link per existing Slice in order, and a mark on each merged one. A one-Slice Milestone row keeps today's single link. The server sends whether each Slice is merged.
- The empty gate text on the Initiative page says that the gate runs when every Slice is merged.
- A one-Slice Design looks as it does today on all of these.
- The "Design ready" chat message keeps linking the first Slice.

### Needs between Slices

- Each Slice of a split has a `needs` list of the earlier Slices it depends on. The Agent writes it in the draft plan when it splits the spec. The draft manifest records it, and publish writes it into the Design's `slices:` entry as `needs:`, a list of Slice epic names written like `blocked_by`. A Slice that needs nothing has none.
- A plan has no epic names yet, so a plan entry's `needs:` lists the `title` of each earlier Slice it needs. `draft` turns the titles into Slice epic names in the manifest, and the split card shows the names. Titles still point to the right Slice after the Agent regroups the plan.
- `needs` says which orders are allowed. The epic `blocked_by` chain keeps holding the order.
- `gx tickets draft` refuses, before it writes any file:
  - two Slices of the plan with the same title;
  - a `needs` list that names the Slice itself, a later Slice or no Slice of the plan;
  - a `needs` list that misses an earlier Slice which holds a blocker of one of this Slice's tickets. The refusal names both Slices and both tickets.
- The split card shows what each Slice needs. After the Person confirms, the card comes back when a `needs` list changes, as it does for the cases in the earlier spec.
- A wrong list is fixed with a note on the split card before publish. No command edits it after publish.
- The `gx-to-tickets` skill tells the Agent to write `needs`.
- The new entry field is a schema change with a new named Migration step. The step records, in every split Design published before it, each Slice as needing all earlier ones.
- A draft manifest made before this change records no needs. Publish from it records each Slice as needing all earlier ones.

### Reorder

- The command is `gx tickets slices order <project:design> <epic> <epic> …` with the full new order of Slice epics. It asks the running server, because the rules need the queue. The web arrows call the same server code.
- The server checks everything before it writes anything. A refusal changes nothing, names the Slice or tickets at fault, and the command exits non-zero. It refuses:
  - a Design with fewer than 2 listed Slices, an archived Design, and a Design whose publish is not finished (a listed Slice is missing or `draft`);
  - an order that does not hold each listed Slice exactly once;
  - an order that changes the first Slice, moves a started Slice, or moves any Slice past a started one;
  - an order that puts a Slice before one it needs;
  - an order after which a queued Slice follows a Slice that is not queued, merged or finished;
  - an order after which a ticket's `base:` names a ticket of a Slice that comes after its own. The refusal lists both tickets. Ticket text mentions and the `blocked_by` of tickets are not checked;
  - an order whose new blockers would make an epic blocker cycle.
- The current order changes nothing and succeeds.
- An accepted reorder rewrites the order of the `slices:` list and the epic `blocked_by` of every Slice. Each later Slice is blocked by the one before it. Blockers on epics outside the Design stay. Every other blocker between this Design's Slices goes. Reorder writes only `blocked_by`, as publish does, and leaves `removable_blockers` as it is. That list holds the blockers that gx may remove from a Ready epic when no ticket needs them, so a Slice chain blocker never goes in it.
- It renames no epic or branch, changes no entry content and does not edit the spec's `## Slices` section.
- A queued Slice that moves stays queued, keeps its queue slot and may start at once.
- A reorder runs its whole check and its writes under the same lock as queue add, remove, replace and the claim of a ticket. So a Slice cannot start, and the queue cannot change, between the check and the write.
- Before publish, the split card's note is the way to change the order.

### Repeat publish after a reorder

- For Slices that the Design already lists, publish takes the order and the previous Slice from the `slices:` list, not from the manifest. A repeat publish after a reorder adds no old blocker, moves no entry and does not fail on a cycle.
- A new `draft` after a reorder keeps each listed Slice's epic name. It matches plan Slices to listed entries by title, and refuses a plan that lacks a listed title.

### Arrows

- Each Slice row has an up and a down button, always shown, except the first Slice and started Slices, which have none.
- A button is greyed when the move would leave the list or pass the first Slice or a started one. The server decides this for each button.
- A move that the other rules refuse stays clickable. Pressing it shows the server's reason at the row. Nothing moves.

### Queue order of Slices

The server enforces these for the web and the command line alike. They cover the epic and single tickets of it, the queue replace verb included.

- A Slice of a split is accepted into the queue only when it is the first Slice, or the Slice before it is queued, merged or finished. The refusal names that Slice. A later Slice still starts no work until the one before it is merged.
- A Slice is not removed while a later Slice of the Design is queued. The refusal names the last queued one. The rule does not stop gx's own removal of a finished or merged epic.
- The web greys out Queue on a Slice page that would be refused and says which Slice to queue first. It greys out "Remove from queue" in the same way and says which Slice to remove first.

### Design card

- The card keeps showing the current Slice, with its Queue button. A later Slice gets no card.
- When a Slice after the current one is queued, the card adds a line that names the first such Slice and links to it.
- Hold is refused while any Slice is queued. The card menu, the sidebar menu and bulk Hold read the same server fact, so Hold is greyed whenever the server would refuse it. For a split Design the reason names the last queued Slice.

### Remove from queue

- The page of every queued epic, split or not, has a "Remove from queue" button. It is available to the web through the same queue remove verb that the command line uses.
- Removing is accepted while tickets of the epic run, and so the "ticket is live" refusal no longer applies to removing an epic. An Agent that waits on a question counts as running.
- Removing an epic address drops every queue entry of that epic, single tickets included, and is accepted when only single tickets are queued.
- Removing a single ticket entry that leaves the epic with no entry removes the epic by these same rules. Removing one that leaves other entries behaves as today.
- A queue replace that drops every entry of an epic removes it by these rules.
- After a removal is accepted, no new ticket of the epic starts. The claim of a ticket and a removal share one lock, so a claim cannot slip in.
- The removed state survives a server restart and ends when the epic is queued again or merged.
- The server keeps the set of removed epics beside the queue in its state folder, and saves it under the same lock and with the same atomic write as the queue entries. An epic joins the set when a Person's removal leaves it with no entry, and leaves it on queue add or merge. The ticket schema does not change, so this needs no Migration step.

### What a running ticket still does

- A running ticket finishes and merges into the epic branch, after a server restart too.
- Its own conflict-resolution Agent still starts, and gx still restarts its dead or hung Agent.
- A running PR fix finishes and is pushed.
- Answering an Agent that is still running does not queue the epic.

### Nothing else starts on a removed epic

- gx starts no failure investigation, no merge ticket and no merge into trunk, whether the finish is on time, late or found after a restart.
- Under `pr` Delivery gx opens no PR and starts no CI fix and no conflict fix by itself.
- A retry that an investigate Agent asks for does not launch.
- gx still records a merge that the Person made, by hand or on the pull request, and Mark as merged still works.
- When the Person queues the epic again, gx investigates the failures that happened while it was removed, and handles the epic as before, PR watching included.

### How a removed epic shows

- A stopping epic's page and card say it is stopping and name the tickets that still run. It stays visible while they run, although it has no queue entry. Its card stays with running work, or in "Needs you" when a ticket asks a question. Its page shows Queue, and pressing it cancels the stop.
- A removed, finished, unmerged epic with no PR behaves like an epic with automatic merge off, whatever the setting. Its card is in "Needs you" with Merge, or Create PR under `pr` Delivery. Its page shows the same action. Merge and Create PR queue the epic again.
- Every other removed, unmerged epic shows Queue, and the server accepts it even with no open ticket. This covers a stopping epic whose last ticket runs, an epic with only paused tickets left and an epic with an open PR.
- Retry, or an answer that needs a new Agent, queues a removed epic again, so its other tickets also run.

### Sample texts

Every line below is a sample and not final. No product code matches or parses a sample. A fake or a
test may print one only as arbitrary text, never asserted as the real wording. The mock is
`$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`.

- State `refused-queue-1280`, part `refusal`: "big-impl-3 is queued and would come after big-impl-4, which is not. Remove big-impl-3 from the queue first." (sample, not final)
- State `refused-needs-1280`, part `refusal`: "big-impl-5 needs big-impl-4, so it cannot move before it." (sample, not final)
- State `refused-ticket-1280`, part `refusal`: "big-impl-6/02 has base big-impl-5/01, which would then come after it." (sample, not final)
- State `slice-queued-1280`, part `status`: "Queued · after big-impl-2" (sample, not final)
- State `slice-remove-blocked-1280`, part `reason`: "big-impl-3 is queued. Remove it first." (sample, not final)
- State `slice-queue-blocked-1280`, part `reason`: "Queue big-impl-4 first." (sample, not final)
- State `stopping-page-1280`, part `status`: "Stopping · 04, 05 still running" (sample, not final)
- State `stopping-page-1280`, part `note`: "Not in the queue. 04 Rename an item and 05 Delete an item will finish. No new ticket starts." (sample, not final)
- State `needs-you-card-1280`, part `card`: "Not queued · ready to merge" (sample, not final)
- State `design-card-1280`, part `queued-line`: "Next Slice queued: big-impl-3" (sample, not final)
- State `design-card-1280`, part `hold`: "big-impl-3 is queued" (sample, not final)

## Testing Decisions

A good test checks what a Person or an Agent can see: command output and exit codes, HTTP replies,
files in the ticket store, git branches, which Agents start, and the page. It does not check internal
types.

- **The server verbs against a temporary server, ticket store and git repo with fake Agents.** This is the main seam, for the queue order rules, removal, what a removed epic starts and reorder. These rules live in the server and the command line and web both go through it. The existing scheduler, merge, recovery and pull request tests work this way. The races of a claim with a removal, and of a queue add with a reorder, are tested with the shared lock held.
- **The `gx tickets draft` and `publish` commands against a temporary store** for `needs` and the repeat publish after a reorder, as the existing split tests do.
- **Playwright flows on fixture scenarios** for the pages, because the gaps are in what the pages show. They reuse the `two-slice` and `initiative-two-slice` scenarios where those are enough.
- **Web component tests** for state words and greyed buttons that a flow would only repeat.
- **The schema snapshot guard** for the Migration step, and **skill text tests** for the `gx-to-tickets` rules.

## Verification

### Slice list (stories 1 to 4)

Surfaces: the web Design page at 1440px and 390px, the epic detail wire.

New scenario to write: `slice-pages`, shape `list`. Design `demo:big` at its Branch step with six
Slices. `big-impl` is merged with 8 of 8 done. `big-impl-2` is queued and running with 3 of 7 done,
tickets 04 and 05 claimed by held workers and 06 blocked. `big-impl-3` is queued with 0 of 6, ticket
01 open and 02 blocked. `big-impl-4`, `big-impl-5` and `big-impl-6` are unqueued with 0 of 4, 3 and 5.
Needs: 2 needs 1, 3 needs 1, 4 needs 2, 5 needs 4, 6 needs 2. Ticket `big-impl-6/02` has
`base: big-impl-5/01`. A queued epic `demo:fix-login` that is no Slice has ticket 02 running.

- Flows: 251 (Slices on the wire and the web), changed so that the Design page lists both Slices.
- New flow: on `slice-pages` shape `list`, open the Design page. Six rows in order with link, title, needs, state (merged, running, queued, waiting, waiting, waiting) and done counts. Each link opens its epic. No sideways scroll. Mock states `list-1280` and `list-390`.
- Story 2: on `design-joined`, run `gx tickets set demo:design-epic --design-step branch` (the scenario starts at Resolve tickets, where the page has no implementation link). The Design page then shows today's single link and no list.
- Story 3, component or Go tests: a Slice with a paused ticket reads "needs you", one ready to merge or to open a PR reads "needs you", one fixing CI reads "running", one with an open PR reads "PR open", and a merged one reads "merged" whatever else holds.
- Story 4, CLI: `gx server epics detail demo:big --json` lists six Slices with their needs.

### Slice page (stories 5 to 7)

Surfaces: the web epic page and the archived epic page.

New scenario to write: `slice-pages`, shape `list`: Design `demo:big` with six Slices `big-impl` to
`big-impl-6`, where `big-impl` is merged, `big-impl-2` runs and `big-impl-3` is queued.

- New flow: on `slice-pages`, open `big-impl-3`. The line reads Slice 3 of 6 of `big`, the Design link opens the Design page, and the previous and next links open `big-impl-2` and `big-impl-4`. "Open design" opens `demo:big`. The status says queued. `big-impl` has no previous link and `big-impl-6` no next link. Mock states `slice-queued-1280` and `slice-queued-390`.
- New scenario to write: `retro-links-two-slice`, a two-Slice variant of `retro-links` with one Slice's Retro done and the other's not.
- New flow: on that scenario, after the Design is archived, each archived Slice page has the Slice line and "Open design" opens the archived Design. On the first Slice's archive page the next-Slice link opens the second Slice's archive page, and the previous-Slice link there leads back.
- Flows: 18 (Joined card), to show that a one-Slice Design's two epic pages still link to each other and have no Slice line.

### Other pages (stories 8 to 12)

Surfaces: the map page, the archived Design page, the Design page's Retro step and the Initiative page.

- Flows: 251 (Slices on the wire and the web), changed so that the Initiative page and the map page link both Slices. 50 (Design epic page), 72b (Retro step), 210 (Initiatives journey), 211 (Initiative on the Epics page).
- Story 8, in flow 251: on `two-slice`, the map page of `demo:two` has one open button per Slice and each opens its epic.
- New scenario to write: `retro-links-two-slice`, a two-Slice variant of `retro-links` with one Slice's Retro done and the other's not.
- New flow, stories 9 and 10: on that scenario, the Retro step has a row per Slice and is not Done. When the second Retro is done or skipped, the step is Done with no reload. After the Design is archived, its page has one open button and one Retro button per Slice.
- New scenario to write: `slice-pages`, shape `initiative`: an Initiative whose Milestone has a Design with six Slices, the first merged, and no gate yet.
- New flow, stories 11 and 12: on that shape, the row links all six in order, only the first is marked merged, and the empty gate text says that the gate runs when every Slice is merged. Mock states `initiative-1280` and `initiative-390`.
- Story 2: on `initiative-epics-cards`, a one-Slice Milestone row keeps its single link.

### Reorder (stories 13 to 21)

Surfaces: `gx tickets slices order`, the web Slice list, the epic `ticket.md` files.

New scenario to write: `slice-pages`, shape `list`. Design `demo:big` with six Slices. `big-impl` is
merged, `big-impl-2` runs, `big-impl-3` is queued and unstarted, 4 to 6 are unstarted and unqueued.
Needs: 2 needs 1, 3 needs 1, 4 needs 2, 5 needs 4, 6 needs 2. `big-impl-6/02` has
`base: big-impl-5/01`.

- CLI, story 17: `gx tickets slices order demo:big big-impl big-impl-2 big-impl-4 big-impl-3 big-impl-5 big-impl-6` exits non-zero and names `big-impl-3`.
- CLI, stories 13, 20: run `gx server queue remove demo:big-impl-3`, then the same order. Exit 0. The `slices:` list has the new order with unchanged branches and entry content. `big-impl-4` is blocked by `big-impl-2`, `big-impl-3` by `big-impl-4`, `big-impl-5` by `big-impl-3`. A blocker on an outside epic, added to `big-impl-4` before the run, is still there. No Slice's `ticket.md` has a `removable_blockers` key. No epic or branch was renamed.
- CLI, story 15: orders that move `big-impl` or `big-impl-2`, or put an unstarted Slice before `big-impl-2`, exit non-zero and change no file.
- CLI, story 16: an order with `big-impl-5` before `big-impl-4` exits non-zero and names both.
- CLI, story 18: an order with `big-impl-6` before `big-impl-5` exits non-zero and names `big-impl-6/02` and `big-impl-5/01`.
- CLI, story 19: the command on a one-Slice Design, on a split Design with a `draft` Slice, and with a missing or repeated epic exits non-zero and changes no file.
- Go tests, story 21: a queued unstarted Slice that moves to follow a merged Slice stays queued in the same slot and its first ticket can be claimed.
- Go tests, stories 15 and 17: while a reorder holds the shared lock, a queue add and a claim wait. The queue add is then checked against the new order.
- New flow, stories 14 to 18: on `slice-pages`, rows 1 and 2 have no arrows, up on row 3 and down on row 6 are greyed. Pressing up on rows 4, 5 and 6 each shows a reason and moves nothing. After `gx server queue remove demo:big-impl-3`, up on row 4 swaps rows 3 and 4 with no reload. Mock states `refused-queue-1280`, `refused-queue-390`, `refused-needs-1280` and `refused-ticket-1280`.

### Publish after a reorder (story 22)

Surfaces: `gx tickets publish`. Existing scenario: `split-design`.

- CLI: on `split-design`, change the plan file to three Slices (stories 1 and 2, then 3, then 4) whose last two need only the first. Draft, hand in the bodies and run `gx tickets publish demo:big-impl`. Swap the last two with `gx tickets slices order demo:big`, then run the same publish again. It exits 0 and changes no file.
- Go tests: after the same reorder, add an entry to the manifest and publish again. Exit 0, only that ticket is written, and the `slices:` order and every `blocked_by` are as the reorder left them.

### Needs (stories 23 to 26)

Surfaces: `gx tickets draft`, `gx tickets draft confirm-split`, `gx tickets publish`, the Migration step and the `gx-to-tickets` skill text. Existing scenario: `split-design`.

- Skill quote, story 23: quote the rules that the Agent writes `needs` per Slice, as titles of earlier Slices, and that the split card shows it.
- CLI, story 23: draft and publish a split with a `needs` list. The second `slices:` entry of `demo:big` holds it. `gx tickets validate` passes.
- CLI, story 24: a plan with two Slices of the same title, one whose `needs` names no Slice title, and one whose first Slice needs the second are each refused. A plan where a ticket of the second Slice is blocked by a ticket of the first, and the second Slice does not need the first, is refused and names both Slices and tickets. No manifest or body file is written.
- CLI, story 25: draft, run `gx tickets draft confirm-split demo:big-impl`, change only a `needs` list and draft again. The output has `split card: needed`.
- Go tests, story 26: the Migration step on a store with a three-Slice Design records needs of none, first, and first and second. A one-Slice entry does not change. A publish from a manifest with no needs records the same.

### Queue order and Design card (stories 27 to 31)

Surfaces: `gx server queue add`, `remove` and replace, `gx server hold`, the web epic page, Epics page and sidebar.

New scenario to write: `slice-pages`, shape `list`: Design `demo:big` with six Slices, `big-impl`
merged, `big-impl-2` queued and running, `big-impl-3` queued, 4 to 6 unqueued.

- CLI, story 27: `gx server queue add demo:big-impl-5` is refused and names `big-impl-4`. A ticket of `big-impl-5` is refused the same way. `queue add demo:big-impl-4` and then `demo:big-impl-5` are accepted.
- Go tests, story 27: a finished, unmerged, unqueued Slice (waiting for Merge, or with an open PR) lets the next Slice be queued.
- CLI, story 29: `gx server queue remove demo:big-impl-2` is refused and names `big-impl-3`. Removing 3 and then 2 is accepted.
- New flow, stories 28 and 29: the page of `big-impl-5` has a greyed Queue naming `big-impl-4`. The page of `big-impl-2` has a greyed "Remove from queue" naming `big-impl-3`. Mock states `slice-queue-blocked-1280`, `slice-queue-blocked-390`, `slice-remove-blocked-1280` and `slice-remove-blocked-390`.
- New flow, stories 30 and 31: the `big` card shows the current Slice and a line linking `big-impl-3`. Its menu and the sidebar menu show Hold greyed, naming `big-impl-3`. Mock states `design-card-1280` and `design-card-390`.
- CLI, story 31: `gx server hold demo:big` is refused with `hold-queued`.

### Removing an epic (stories 32 to 36)

Surfaces: the web epic page and Epics page, `gx server queue remove`.

New scenario to write: `slice-pages`, shape `list` with held workers (Design `demo:big`, `big-impl-2`
running tickets 04 and 05, `big-impl-3` queued, and a queued plain epic `demo:fix-login`), and shape
`stopping`, where `big-impl-3` and then `big-impl-2` were removed while 04 and 05 are held.

- Flows: 6 (Queue an epic, and outside changes show up).
- New flow, story 32: `demo:fix-login` has "Remove from queue". Pressing it takes the epic off the queue. An unqueued epic has no such button. Mock state `plain-queued-1280`.
- New flow, stories 35 and 36: on shape `stopping`, the page and card of `big-impl-2` say stopping and name 04 and 05. Pressing Queue ends the stop and later tickets run once the workers are released. Mock states `stopping-page-1280`, `stopping-page-390`, `stopping-card-1280` and `stopping-card-390`.
- CLI, story 33: on shape `list`, remove 3, then `big-impl-2`. Both exit 0. Release the workers. 04 and 05 are done and merged into the epic branch, and no other ticket of `big-impl-2` is claimed.
- CLI, story 34: on the `ready` scenario, queue `demo:ready-epic/01` and `demo:ready-epic/02`, then run `gx server queue remove demo:ready-epic`. Exit 0 and `gx server queue items` holds neither. Queue both again and remove the two ticket entries one by one. After the second, the epic is removed.
- Go tests, story 33: a removal while a claim is held at the shared lock lets no ticket start after the removal returns. After a server restart the running tickets are adopted, finish, and no other ticket starts. A running ticket's merge conflict still starts its conflict-resolution Agent, and a dead Agent is still restarted.

### What a removed epic does (stories 37 to 42)

Surfaces: the server's finish, recovery, answer, retry and pull request paths, the web cards.

New scenario to write: `slice-pages`, shape `removed-done`: Design `demo:big` with `big-impl` merged
and `big-impl-2` removed with all 7 tickets done, unmerged, in a project with automatic merge on.

- Existing scenarios: `finishing`, `mixed`, `ready`, `pr-flow-fixing`, `pr-flow-ci-failing`.
- CLI, stories 37, 38: on `finishing`, remove the epic while its last ticket runs, commit once to trunk, and release the worker. Trunk gets no ticket commit, no merge ticket exists and the queue stays empty.
- CLI, story 37: on `mixed`, remove the epic while ticket 07 runs. After it fails, no investigate ticket exists and the queue stays empty. Then `gx server queue add` the epic. An investigate ticket for 07 is queued (story 40).
- Go tests, story 37: for `pr` Delivery, a removed epic gets no automatic PR, CI fix or conflict fix, an investigate Agent's retry does not launch, and a late finish or a restart merges nothing. A CI fix that was running at the removal finishes and is pushed.
- New flow, story 38: on `removed-done`, the card is in "Needs you" with Merge and the page shows Merge and no Queue. Pressing Merge merges `big-impl-2`. Mock states `needs-you-card-1280`, `needs-you-card-390` and `needs-merge-page-1280`.
- Go tests, story 38: under `pr` Delivery the card of such an epic offers Create PR, and pressing it queues the epic.
- Go tests, story 39: a removed epic with only paused tickets, and one with an open PR, are queueable and `queue add` accepts them with no open ticket. A finished one with no PR is not.
- CLI, story 41: on `ready`, queue `demo:ready-epic`, remove it, run `gx server tickets pause demo:ready-epic/02 --reason test` and then `gx server tickets retry demo:ready-epic/02`. `gx server queue items` holds the epic again. Go tests: an answer to a gone Agent queues the epic, and an answer to a live Agent does not.
- Go tests, story 42: a removed finished epic merged with plain git is stamped merged and releases the next Slice. A merged pull request of a removed epic is recorded, and Mark as merged works.

**Mock states**

- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `list-1280`, 1000px, `slice-pages` shape `list`, parts `slices`. The move buttons arrive with story 14.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `list-390`, 390px, `slice-pages` shape `list`, parts `slices`. The move buttons arrive with story 14.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `refused-queue-1280`, 1000px, `slice-pages` shape `list`, parts `slices`, `refusal`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `refused-queue-390`, 390px, `slice-pages` shape `list`, parts `slices`, `refusal`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `refused-needs-1280`, 1000px, `slice-pages` shape `list`, parts `slices`, `refusal`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `refused-ticket-1280`, 1000px, `slice-pages` shape `list`, parts `slices`, `refusal`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `slice-queued-1280`, 1000px, `slice-pages` shape `list`, parts `status`, `slice-line`, `actions`. The "Remove from queue" button arrives with story 32.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `slice-queued-390`, 390px, `slice-pages` shape `list`, parts `status`, `slice-line`, `actions`. The "Remove from queue" button arrives with story 32.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `slice-remove-blocked-1280`, 1000px, `slice-pages` shape `list`, parts `status`, `slice-line`, `actions`, `reason`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `slice-remove-blocked-390`, 390px, `slice-pages` shape `list`, parts `status`, `slice-line`, `actions`, `reason`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `slice-queue-blocked-1280`, 1000px, `slice-pages` shape `list`, parts `status`, `slice-line`, `actions`, `reason`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `slice-queue-blocked-390`, 390px, `slice-pages` shape `list`, parts `status`, `slice-line`, `actions`, `reason`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `plain-queued-1280`, 1000px, `slice-pages` shape `list`, parts `status`, `actions`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `stopping-page-1280`, 1000px, `slice-pages` shape `stopping`, parts `status`, `slice-line`, `actions`, `note`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `stopping-page-390`, 390px, `slice-pages` shape `stopping`, parts `status`, `slice-line`, `actions`, `note`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `stopping-card-1280`, 1000px, `slice-pages` shape `stopping`, parts `card`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `stopping-card-390`, 390px, `slice-pages` shape `stopping`, parts `card`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `needs-you-card-1280`, 1000px, `slice-pages` shape `removed-done`, parts `card`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `needs-you-card-390`, 390px, `slice-pages` shape `removed-done`, parts `card`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `needs-merge-page-1280`, 1000px, `slice-pages` shape `removed-done`, parts `status`, `slice-line`, `actions`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `design-card-1280`, 1000px, `slice-pages` shape `list`, parts `card`, `queued-line`, `menu`, `hold`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `design-card-390`, 390px, `slice-pages` shape `list`, parts `card`, `queued-line`, `menu`, `hold`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `initiative-1280`, 1000px, `slice-pages` shape `initiative`, parts `milestone`, `slice-links`, `gate-empty`.
- `$(gx tickets root)/multi-impl-slice-pages/mocks/02-slice-list-look.html`, `initiative-390`, 390px, `slice-pages` shape `initiative`, parts `milestone`, `slice-links`, `gate-empty`.

## Out of Scope

- One diff for the whole Design across all Slices. Each Slice keeps its own diff against trunk.
- Moving the first Slice or a started Slice, and moving tickets between Slices. Adding, joining or splitting Slices after publish.
- Renaming Slices or branches after a reorder, and editing the spec's `## Slices` section.
- A command that edits `needs` after publish.
- Reordering before publish by command. The split card's note does that.
- "Remove from queue" on epic cards and card menus. It is on the epic page.
- New terminal UI screens or actions. The terminal UI follows the server's queue rules.
- A change to the "Design ready" chat message.
- Squash before merge and the pull request chain, which are the Milestones `squash` and `pr-chain`.

## Slices

For reading only. The Design's `slices:` list is the source.

- `multi-impl-slice-pages-impl-1`: Pages link every Slice. Stories 1 to 12 and 23 to 26. Every page shows every Slice, and gx records what each Slice needs.
- `multi-impl-slice-pages-impl-2`: Queue Slices in order and remove from the queue. Stories 27 to 42. Slices are queued first to last, and a removed epic starts nothing by itself.
- `multi-impl-slice-pages-impl-3`: Reorder Slices. Stories 13 to 22. Slices that have not started can be reordered with a command or with arrows.

## Further Notes

- This Milestone tests no Assumption of the Initiative. The Person chose to design it before the Gate of the `slices` Milestone.
- The removal rules apply to every epic, split or not.
