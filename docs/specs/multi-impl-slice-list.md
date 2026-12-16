# Design holds a list of Slices

Milestone `slice-list` of the Initiative `multi-impl`. It is a refactor. With one Slice, nothing changes on screen and today's tests pass unchanged.

## Problem Statement

Every place in gx that touches a Design's implementation assumes one epic named `<design>-impl`. The Go server and CLI, the web UI and the skills all build, cut or test that name. A Design whose spec is too big for one review cannot ship as an ordered chain of Slices until that assumption is gone. The name logic is spread over about 86 places. 26 of them go from an epic name back to its Design by cutting `-impl` (some hold a name or path, others loaded epics, a wire view or skill text), so the Initiative epic `multi-impl` already looks like the impl epic of a Design `multi`.

## Solution

A Design stores an ordered Slice list in its own `ticket.md`. That list is the only source of truth. One `slices` module answers every question about it. Every reader of `<design>-impl` reads the list through that module instead. The server sends Slices to the web as a list, so the web never builds or checks the name. Skills read the list, or call a new read verb that prints the Design of a Slice. create-tickets still writes exactly one Slice, named `<design>-impl`, so the screen is unchanged. Each rule that assumed one impl epic gets a defined behaviour for 2 or more Slices, tested with 2-Slice data.

## User Stories

1. As a person using gx, I want a Design with one Slice to look and behave exactly as today, so that this refactor does not disturb my work. (Tests that assert the deleted `impl_*` wire fields switch to `slices` and `slice_of` with the same values; no other test changes.)
2. As a gx developer, I want one `slices` module that owns every Slice lookup, so that no caller does string work on `-impl`.
3. As a gx developer, I want a Design's `ticket.md` to hold an ordered `slices:` list with each Slice's epic name and branch, so that the list is the single source of truth.
4. As a gx developer, I want a Slice to find its Design through an index the loader builds, so that the 26 reverse readers need no suffix cut.
5. As a person with an Initiative epic named like `multi-impl`, I want gx never to read it as the impl epic of a Design `multi`, so that it is not treated as a Slice.
6. As a person, I want only gx to write the Slice list, so that a hand edit cannot corrupt it.
7. As a person, I want `gx tickets validate` to fail when a listed epic is missing, when two Designs list the same epic, or when a `kind: map` Design has an unlisted `<design>-impl` epic, so that a broken list is caught.
8. As a person with old data, I want a migration to fill `slices:` for every Design that has an impl epic, live and archived, so that old Designs work without a manual step.
9. As a person with archived orphan `-impl` epics, I want them left as plain epics, so that nothing guesses a Design for them.
10. As a person, I want publish to append the new Slice to its Design right after it creates the epic, and remove the epic if the append fails, so that a failed publish leaves neither one behind.
11. As a person, I want the map to turn Done only when every Slice has merged, so that a Design is not Done with work left.
12. As a person, I want the map's `merged_at` to be the latest Slice's `merged_at`, so that its finish time is when the last Slice landed.
13. As a person, I want a Milestone to stay Implementing between Slices and a Gate to be refused with today's message until every Slice has merged, so that a Gate means all work is in.
14. As a person, I want a Milestone to turn Implementing once any Slice exists, so that its state follows the work.
15. As a person, I want auto-queue to queue every Slice of a Design when all are ready, so that the whole chain runs without my help.
16. As a person, I want auto-queue to queue none and name the unready Slice when any Slice is draft, held, queued or already run, so that the chain never starts half-way.
17. As a person, I want auto-queue to queue Slices ordered by their stored `blocked_by` (list order for unlinked Slices and ties, and no queueing with a refusal naming the Slices on a cycle), so that a later Slice waits for the one before it (writing `blocked_by` on later Slices belongs to Milestone `slices`; this Milestone tests the order with fixture data).
18. As a person, I want the Design Ready chat message sent once per Design, with the ticket count summed over all Slices and a link to the first Slice, so that I get one message.
19. As a person with old Design Ready marks, I want the mark key to stay the first Slice's epic name, so that old marks stay valid and I get no repeat messages.
20. As a person, I want After Branch to be true when `design_step` is branch or done, or when any Slice's stored branch exists, so that the check does not depend on one name.
21. As a person, I want hold, archive and unarchive of a Design to cover all its Slices, so that a Design moves as one unit.
22. As a person, I want to archive or hold a Design by the address of one of its Slices, so that the address resolves to the Design.
23. As a person, I want an unfinished Design to archive only once every Slice has merged, no Slice is queued and every Slice's tickets are done, so that no work is lost.
24. As a person, I want an archived Design whose name clashes to be renamed together with its `<design>-impl` Slice exactly as today, so that old archives behave the same.
25. As a person, I want every other Slice renamed alone, and only when its own name clashes, taking the next free `-N` on its own name, so that no rule needs `-impl` for later Slices.
26. As a person, I want a Slice's `slices:` entry to follow its renamed epic and to keep its stored branch, so that a renamed archived Slice still knows its real branch.
27. As a person, I want the renamed archived pair `agent-launch-and-recovery-2-2` to migrate with its epic name `agent-launch-and-recovery-2-2-impl` and branch `agent-launch-and-recovery-2-impl`, so that its branch is right.
28. As a person, I want the joined Epic card of a Design to take state, section and queue slot from the first unmerged Slice, or the last Slice when all are merged, so that the card shows where the work is.
29. As a person, I want the card's ticket counts and progress ring to sum over all Slices and a waiting Design question to still win, so that the card is complete.
30. As a person, I want each Slice's own row hidden from the epic list because the Design card joins it, so that one Design is one row.
31. As a person, I want the map's Progress "N tickets published" note and stats totals to count all Slices, so that numbers are complete.
32. As a person, I want the Design page to show the Slice's Retro through the Slice list, so that retros are found.
33. As a web developer, I want the server to send an ordered `slices` list (address, exists, archived, and retro on epic detail only) on epic detail and on each Initiative Milestone, so that the web never builds the name.
34. As a web developer, I want the old `impl_address`, `impl_exists`, `impl_archived` and `impl_retro` fields deleted, so that no single-impl field is left over.
35. As a web developer, I want epic detail to send `slice_of` on a Slice epic, so that the page knows it is a Slice without a suffix check.
36. As a web developer, I want epic list rows to send `slices` next to `addresses`, and blocker entries to send `slice_of`, so that the web does no string work.
37. As a person, I want a sketch, broken or designing Milestone (a designing one has its Design but no Slice yet) to send an empty `slices` and show no implementation link, as today, so that it looks the same.
38. As a person, I want "Open implementation epic" to open the first Slice, and the Initiative page to print that entry's address, so that links work with one Slice as today.
39. As a person, I want single-slot web surfaces (Implementation retro row, map header link, Design page link, archived bar, stepped "creating tickets") to read the first Slice, so that they do not break with 2 or more Slices.
40. As a person, I want the blocker picker to list every Slice address of a Design card, so that I can block on any Slice.
41. As a person, I want the epic page to reload on a ticket event of any of the Design's Slices, matched through the list, so that the page stays live.
42. As a person, I want the new read verb to print the Design of a Slice epic, the epic's own address for any other existing epic, and fail for a missing epic, so that skills need no extra branch.
43. As a skill author, I want gx-code-review, gx-implement and gx-ui-check to call that verb instead of cutting `-impl`, so that skills follow the list.
44. As a skill reader, I want gx-design's After Branch check, step 9, description, `design_step` list and run-end example, the gx-initiative Gate text and `gx-tracker-epics.md` to read "the Design's Slices", so that the text matches the data.
45. As a skill reader, I want gx-design steps 7 and 8 and the gx-to-tickets files to keep `<epic>-impl`, so that they stay true while create-tickets writes one Slice.
46. As a person reading the glossary, I want Design Ready, Epic card, Design branch, Milestone, Gate and Recently finished to describe Slices, so that terms match behaviour.
47. As a person, I want name reservation (`<name>-design`, `<name>-impl`) to stay, so that create-tickets still has its name free.
48. As a person with old session transcripts, I want design stats to keep matching the literal `<map>-impl`, so that old data is still read.
49. As a person, I want the map's `completed_at` stamped only when the first Slice is created, so that later Slices never change it.
50. As a person, I want old data keyed by `<design>-impl` (workspace keys, Design Ready marks, stats, retro links) to keep its key, so that nothing moves.
51. As a gx developer, I want each rule tested with 2-Slice data, so that the 2-Slice behaviour is proven before Milestone `slices` uses it.

## Implementation Decisions

### The `slices` module

- One package owns every lookup: a Design's ordered list, the Slice to Design index, one named Slice, first, last, all, and the Slice branch.
- No caller cuts or adds `-impl` again. The module also maps a not-yet-listed `<design>-impl` name to its Design, because publish and `epic add` need this before the epic exists. It requires the Design to be a `kind: map` epic, so the Initiative epic `multi-impl` is never read as a Slice.
- The module is the one place that builds the first Slice's name `<design>-impl` and its branch (the Design's branch plus `-impl`). Name reservation and validate's unlisted-impl check call this first-Slice name builder; they hold no `-impl` string of their own. The names of a package function, the file layout and the index shape are the implementer's choice.
- The 26 epic-name-to-Design readers hold different things. Some hold only an address or a path (workspace `canon`, hold, sidebar placement, `queueAtCountdownEnd`, merge completion, spec lookups, publish checks, `CheckParts`). Some hold loaded epics (`pairedMap`, `BackLinkFor`, `validate`, the retro-link repair) or a wire view (the web readers). Two hold skill text. All reach the Design through the module's reverse lookup; the ones that hold loaded epics may pass them in. How the lookup gets the Designs cheaply (loader index, per-project cache) is the implementer's choice, but it must work for archived Slices and for archive names that are not the original.
- `tickets.ImplEpicSuffix`, `ImplBranch` and `ImplEpicPath` leave product code. The names the old migration steps and the literal exceptions below need are private to those packages.

### Storage

- The Design's `ticket.md` frontmatter holds an ordered `slices:` list. Each entry is `{epic: <epic name>, branch: <branch name>}`, both stored. Callers read the branch from the entry and never build it. This includes `cleanupscan` and the reflog reader, which read a Slice's branch today through the epic's own `Branch()`.
- With one Slice, the list is one entry: `epic` is `<design>-impl` and `branch` is today's branch.
- Only gx writes the list. There is no `gx tickets set --slices` flag. Creating a Slice epic (publish, `epic add`) appends its entry to the Design right after it creates the epic (two writes), and removes the epic if the append fails. A crash between the two writes leaves an epic with no entry, which `gx tickets validate` reports.
- Publish and `epic add` create only the first Slice, `<design>-impl`. The module's append accepts any position, and its tests cover that. `blocked_by` on later Slices is written in Milestone `slices`.
- The loader builds the Slice to Design index from all Designs, live and archived.
- `gx tickets validate` fails when a listed epic is missing, when an epic is listed by two Designs, and when a `kind: map` Design has a first-Slice epic (the name the module's builder gives) that its list does not hold, and when an entry lacks `epic` or `branch`. The 14 archived orphans with no `kind: map` Design are exempt and stay plain epics.

### Migration

- A new step in the migration list fills `slices:` for the 150 Designs that have an impl epic (2 live, 148 archived). The entry is `{epic: <the existing impl epic's name>, branch: <today's branch>}`. Designs with no impl epic get no list.
- The renamed archived pair gets `{epic: agent-launch-and-recovery-2-2-impl, branch: agent-launch-and-recovery-2-impl}`.
- The new step runs after every older step. The old steps `MigrateMapDone`, `backfill_epic_times`, `GuessDesignStep` and `backfill_design_stats` run on stores with no list. They keep a frozen literal `<map>-impl` rule, private to `tickets/ticketmigrate`. The runtime path of map Done (merge completion) reads the list.

### Rules for 2 or more Slices

With one Slice every rule behaves as today.

- **Map Done and Gate.** A Design counts as merged only when every Slice has merged. The map's `merged_at` is the latest Slice's. Between Slices the Milestone stays Implementing, and a Gate is refused with today's message.
- **Milestone state.** `implementing` once any Slice exists, `merged` only when every Slice has merged. Only Slices that exist in the store count (a listed epic missing from the store is broken data).
- **Auto-queue.** All or nothing. When any Slice is not ready (draft, held, queued or already run), it queues none and the refusal names that Slice. Otherwise it queues every Slice, ordered by the Slices' stored epic `blocked_by`; Slices with no link between them, and ties, keep list order. On a `blocked_by` cycle it queues nothing and the refusal names the Slices in the cycle. This Milestone does not write `blocked_by` on later Slices (Milestone `slices` does); tests set it in fixture data.
- **Design Ready.** Once per Design. The ticket count is the sum over all Slices, the link opens the first Slice, and the mark key stays the first Slice's epic name.
- **After Branch.** True when `design_step` is branch or done, or any Slice's stored branch exists.
- **Design cleanup at archive** runs when any Slice exists and the work is on trunk. The design patches are checked against the first Slice's branch, because the Design is merged into it at Branch.
- **Hold, archive, unarchive.** They cover all Slices. A Slice address resolves to its Design through the index. Hold is refused while any Slice's root is queued. Archive refuses while any Slice is queued or has an open ticket, or an unfinished Retro. An unfinished Design archives only once every Slice has merged.
- **Archive rename.** The Slice named `<design>-impl` renames together with its Design, as today (the pair needs `name` and `name-impl` free). Every other Slice renames alone, only when its own name clashes, taking the next free `-N` on its own name (for example `parser-2`), and its entry's `epic` follows. Unarchive runs the same rule in the live directory. The entry's branch field stays.
- **Joined Epic card.** The "current" Slice supplies state pill, section and queue slot: the first Slice in list order that is not merged, or the last Slice in list order when all are merged (the card follows list order, while auto-queue follows `blocked_by`). Ticket counts and the progress ring sum over all Slices. A waiting Design question still wins. `addresses` keeps today's order (the active part first: the current Slice, or the Design when a Design question wins), then the Design, then the other Slices in list order (the Person chose this at create-tickets, so one Slice looks as today), and `slices` lists the Slice addresses. Each Slice's own list row is hidden.
- **Progress, stats.** The "N tickets published" note counts all draft Slices. Stats totals and per-ticket values sum over all Slices. A Design counts as finished-or-past when any Slice exists (today: when an impl exists).
- **`completed_at`.** Only the first Slice stamps the map's `completed_at`, when it is created. Later Slices never change it.
- **Name reservation.** `epic add --initiative --milestone` and a new Milestone slug keep refusing `<name>-design` and the first-Slice name. The refusal calls the `slices` module's first-Slice name builder, not a literal `-impl`.
- **Old keys.** Design Ready marks, workspace keys, retro keys, session and queue addresses keep their `<design>-impl` key. The first Slice keeps today's name, so no key moves.

### Read verb

- A new `gx tickets` read verb, built on the `slices` module, prints the address of a Slice epic's Design. Any other existing epic prints its own address and exits 0. A missing epic exits non-zero. Its name and flags are the implementer's choice.

### Wire and web

- Epic detail and each Initiative Milestone send an ordered `slices` list in Design order. Each entry holds `address`, `exists`, `archived` (links to the Archive page) and, on epic detail only, `retro` (the Slice's own Retro). A Milestone entry has no `retro`: the `initiative` wire package cannot import the Retro type, and the Initiative page has no Retro row (the Person chose this at create-tickets). `exists` is false only for a listed epic missing from the store (broken data). A Design with no Slice yet sends no entry, not an entry with `exists` false. The Initiative page and the single-slot pages show no link for an entry with `exists` false, as they show none for today's `impl_exists: false`.
- `impl_address`, `impl_exists`, `impl_archived` and `impl_retro` are deleted. No single-impl field stays. The TS types are regenerated from the Go structs, with no hand edit. The `ReasonArchiveImplNotArchivable` reason code stays as it is.
- Epic detail sends `slice_of`, the Design's address, on a Slice epic only. The server fills it from the index. It replaces the suffix checks in the epic page, the draft "Publishing tickets" row and the ticket-event match.
- The epic list row sends `slices: [address, ...]` next to `addresses`. A blocker entry sends the Slice's `slice_of`. The blocker picker lists every Slice address of a Design card. The diff commit groups read the server's `slice_of`, not a cut address.
- A sketch, broken or designing Milestone (the Design exists, no Slice yet) sends an empty `slices`, and the Initiative page shows no implementation link, as today.
- Single-slot surfaces (the Implementation retro row, map header link, Design page link, archived bar, Initiative page link, stepped "creating tickets") read the first entry. "creating tickets" checks that any entry exists. With one Slice the screen is as today.

### Skills and glossary

- gx-code-review (spec path), gx-implement (mock check) and gx-ui-check `MOCK-CHECK.md` (mock path) call the read verb. gx-prototype `UI.md` does not cut `-impl` and stays. The phrase tests that pin "minus a trailing -impl" and "minus `-impl`" change to match.
- gx-design steps 7 and 8, the gx-to-tickets files and the step 7 phrase test keep `<epic>-impl`. gx-initiative "Create the Design" keeps the `-impl` name.
- Changes to "the Design's Slices": gx-design After Branch, step 9 (reports each Slice in list order; the person queues them from the web Queue, since the web UI is primary and no step sends the person to the TUI), `description`, the `design_step` list and the run-end example; the gx-initiative Gate text ("every Slice is merged") and its phrase tests; `gx-tracker-epics.md`.
- Glossary: Design Ready (once per Design, count summed, mark on the first Slice), Epic card (joins all Slices from Branch on), Design branch (merged into the first Slice's branch at Branch), Milestone ("one Design, its Slices and one PR per Slice"), Gate (closes once every Slice is merged), Recently finished (a Design whose first Slice was queued in the last 7 days).
- Only the phrase tests tied to rewritten text change. The rest pass unchanged.

### Literal exceptions

- `designstats/marks.go` keeps matching the literal `<map>-impl`: old transcripts always hold that name, so no list can replace it. This is the only literal `-impl` string left in product runtime code. Name reservation and validate use the module's first-Slice name builder. The frozen old migration steps keep their private literal rule, as decided.

## Testing Decisions

- A good test checks external behaviour (CLI output, server views, wire JSON, rendered pages), not the shape of the module.
- Seam 1, the loaded epics of a project with Designs holding `slices:` (fixture stores, with 1 and with 2 Slices): the existing Go tests of server, archive, merge, workspaces, auto-queue, Design Ready, Initiative read, stats and epic views run through it. Reason: it is the highest point where every rule sits and the data is the same as production. With one Slice, today's tests pass unchanged, except those that assert the deleted `impl_*` wire fields, which switch to `slices` and `slice_of`. That is the evidence for Assumption A6. Each rule in "Rules for 2 or more Slices" gets a test on 2-Slice data.
- Seam 2, the `slices` module's own interface (list, reverse lookup, append at any position, not-yet-listed name, `kind: map` guard). Reason: the reverse lookup serves callers that hold only a string or path as well as those with loaded epics, and this is the one new module.
- Seam 3, the CLI: `gx tickets validate`, the new read verb, publish and `epic add` against a temporary store. Reason: they are the only writers and the verb is new.
- Seam 4, the migration step against stored fixtures of old Designs (live, archived, renamed pair, orphan, no impl). Reason: old data is the risk.
- Seam 5, the wire and web: Go wire tests for `slices`, `slice_of` and the removed fields; web unit tests for the single-slot surfaces and blocker picker with 2-Slice data (no crash, first-entry link); today's Playwright flows with one Slice pass unchanged. Reason: the web must not build the name.
- Seam 6, skill text phrase tests. Reason: skill text is pinned by them.
- Prior art: the fixtures that build `-impl` epics (the Initiative, map page, retro links and epic-waiting fixture builders) gain a Slice list and a 2-Slice variant. Archive and unarchive tests in the archive package cover the rename. Gate and Milestone tests live next to the Initiative reader.

## Verification

No story needs a check under load. Checks run once against a temporary gx server. Each group stands alone, so each one that needs the 2-Slice scenario describes it. The scenario's name is the implementer's choice.

Slice list storage, validate and read verb (stories 2 to 10, 42 to 42)

- Flows: none.
- CLI checks, on a fixture store whose Design `alpha` (`kind: map`) has one Slice `alpha-impl`:
  - Story 3: `alpha`'s `ticket.md` holds `slices:` with one `{epic: alpha-impl, branch: <today's branch>}` entry.
  - Story 4: after the loader reads the store, the reverse lookup of `alpha-impl` gives `alpha`, for a live Design and for an archived one whose directory name is not the original.
  - Story 5 and 42: the read verb prints `alpha` for `alpha-impl`, the epic's own address for a plain epic and for `multi-impl` (an Initiative epic, so never a Slice), and exits non-zero for a missing epic.
  - Stories 6 and 10: `gx tickets set` has no `--slices` flag (the command refuses it). `gx tickets publish` into a new Design's impl epic creates `alpha-impl`, then appends its `slices:` entry to `alpha`. After the publish, both `alpha-impl` and its `slices:` entry exist. `gx tickets validate` fails on an `alpha-impl` epic that `alpha` does not list, which is what a crash between the two writes leaves.
  - Stories 2 and 7: `gx tickets validate` exits 0 on the store, and exits non-zero naming the epic for each of three edits: a listed epic removed, one epic listed by two Designs, and an `alpha-impl` epic made while `alpha`'s list is empty. It also fails on an entry with no `branch`.
  - Story 8: running migrations on a copy of an old store gives every Design with an impl epic a `slices:` entry (150 on this machine) and leaves Designs with none without a list. The renamed pair has `{epic: agent-launch-and-recovery-2-2-impl, branch: agent-launch-and-recovery-2-impl}`. The 14 orphans stay plain epics (story 9).
- New flows or scenarios to write: a fixture store for the validate failures (a missing listed epic, a doubly listed epic, an unlisted first-Slice epic) and an old-store copy with a renamed pair and an orphan.

Name rules and old data (stories 47 to 50)

- Flows: none.
- CLI and server checks:
  - Story 47: `gx tickets epic add --initiative --milestone` and a new Milestone slug are refused when `<name>-design` or the first-Slice name is taken, with today's messages.
  - Story 48: a fixture transcript with the command `tickets publish <map>-impl` is counted by design stats as a publish.
  - Story 49: creating the first Slice stamps the map's `completed_at`. A second Slice appended through the module (fixture) leaves it unchanged.
  - Story 50: after the migration, a Design Ready mark `design-ready:<project>/<design>-impl`, a workspace key and a retro key of an old Design still resolve, and no second Design Ready message is sent.
- New flows or scenarios to write: a transcript fixture for story 48.

Rules for 2 or more Slices (stories 11 to 23, 51 to 51)

- Scenario, described here: Design `two` (`kind: map`, `design_step: branch`) with `slices:` listing `two-impl` (open, 3 tickets, 2 done) and `two-part-2` (open, epic `blocked_by: two-impl`, 2 tickets, none done).
- Flows: "210. Initiatives journey", "6. Queue an epic, and outside changes show up" and "7. Epic completion" run unchanged with one Slice.
- CLI and server checks, on the scenario:
  - Stories 11 and 12: merging `two-impl` leaves the map not Done. Merging `two-part-2` sets the map `status: done` and `merged_at` to `two-part-2`'s.
  - Stories 13 and 14: the Milestone stays Implementing after the first merge, `gx server initiative` shows `merged` only after both, and a Gate is refused with today's message until then. A Milestone with no Slice shows `designing`, and one with any Slice shows `implementing`.
  - Stories 15, 16 and 17: auto-queue queues `two-impl`, then `two-part-2`, ordered by their stored `blocked_by`. A 3-Slice Go check (Slices `a`, `b`, `c` in list order, with `blocked_by` making `c` first, then `a`, then `b`) queues `c`, `a`, `b`, not list order. With no link between two Slices, or a tie, list order holds. A cycle (`a` blocked by `b`, `b` by `a`) queues nothing and the refusal names `a` and `b`. Make `two-part-2` a draft: it queues neither and the refusal names `two-part-2`. The same holds for held, queued or already-run. No command writes `blocked_by` on `two-part-2` (the fixture sets it).
  - Stories 18 and 19: Design Ready sends one message with the summed ticket count and a link to `two-impl`. The mark key is `design-ready:<project>/two-impl`, and a repeat scan sends nothing.
  - Story 20: After Branch is true with `design_step: branch`, true with `design_step` unset and a stored branch on any entry, false with neither.
  - Stories 21 and 22: hold, archive and unarchive of `two`, by `two` and by `two-part-2`, cover both Slices. Hold is refused while either Slice is queued.
  - Story 23: archive of `two` is refused while `two-part-2` is unmerged, queued or has an open ticket, and is allowed once both have merged and all tickets are done.
  - Story 51: each rule above has a Go test on this scenario's data.
- New flows or scenarios to write: this 2-Slice scenario, and a Go-level Design Ready check.

Archive rename (stories 24 to 27)

- Scenario, described here: Design `two` as above, archived into a store that already holds an archived `two` and an archived `two-part-2`.
- Flows: "50. Design epic page" (archived Design shows "Design retro: done" and "Implementation retro: done") runs unchanged with one Slice.
- Checks: archive `two`. `two-impl` renames with its Design to `two-2` and `two-2-impl`, while `two-part-2` renames alone to `two-part-2-2`. Each `slices:` entry's `epic` follows and its `branch` stays (stories 24 to 26). Unarchive into a live store with clashing names applies the same rule. The migrated renamed pair keeps branch `agent-launch-and-recovery-2-impl` (story 27).
- New flows or scenarios to write: the clash store above.

Cards and progress (stories 28 to 32)

- Scenario, described here: Design `two` as above in Implementing, with `two-impl` merged and `two-part-2` open, 2 of 2 tickets and 0 of 2 done.
- Flows: "2. Epic looks right", "232. Epic order folds" and "213. Waiting epic" run unchanged with one Slice.
- Checks:
  - Stories 28 and 30: the epic list has one row for `two`, with state, section and queue slot from `two-part-2` (the first unmerged), `addresses` `two-part-2` (the current Slice), then `two`, then `two-impl`, `slices` both Slice addresses, and no row for either Slice. With both merged, the state comes from `two-part-2` (the last).
  - Story 29: the ticket counts read 5 and the ring sums over both Slices. With a waiting Design question, the question's section and pill win.
  - Story 31: at Create tickets with two draft Slices the note "N tickets published" counts both. The stats Designs totals sum both Slices' tickets.
  - Story 32: the Design page's retro rows come from `slices[].retro`.
- New flows or scenarios to write: this scenario with a waiting Design question variant.

Wire and web (stories 33 to 41)

- Scenario, described here: Design `two` as above with both Slices live, and an Initiative whose Milestones are a sketch, a broken link, a designing Design with no Slice, and `two`.
- Flows: "50. Design epic page", "231. Map page", "210. Initiatives journey", "211. Initiative on the Epics page" and "213. Waiting epic" (its blocker picker) run unchanged with one Slice.
- Checks:
  - Stories 33, 34 and 35: epic detail JSON of `two` has `slices` in list order, each with `address`, `exists`, `archived`, `retro`, none of `impl_address`, `impl_exists`, `impl_archived`, `impl_retro`, and no `slice_of`. Detail of `two-impl` has `slice_of: two`.
  - Stories 36 and 40: epic list rows have `slices`, and a blocker entry for a Slice has `slice_of`. The blocker picker lists both Slice addresses.
  - Story 37: `gx server initiative` shows an empty `slices` for the sketch, broken and designing Milestones, and their Initiative page rows show no implementation link.
  - Story 38: the Initiative page for `two` prints the first entry's address as the link, and "Open implementation epic" opens `two-impl`.
  - Story 39: with 2 Slices the Implementation retro row, map header link, Design page link, archived bar and "creating tickets" step render without error and read the first entry.
  - Story 41: a ticket event of `two-part-2` reloads `two`'s epic page.
  - Story 33 (`exists` false): in a fixture where `two` lists a Slice whose epic is missing from the store, that entry has `exists: false`, the Initiative page and the single-slot pages show no link for it, and the Milestone state counts only the Slices that exist.
- New flows or scenarios to write: one Playwright flow on this scenario for the stories above; it must follow the `playwrightguard` flow budget.

Skills and glossary (stories 43 to 46)

- Flows: none.
- Checks:
  - Story 43: `rg -n -- 'minus.*-impl' skills` finds nothing in `skills/gx-code-review`, `skills/gx-implement` and `skills/gx-ui-check`, and each calls the read verb.
  - Story 44: the `skills/skilltext` tests pass with the rewritten phrase tests, and `skills/gx-design/SKILL.md` After Branch, step 9 (web Queue, no TUI Queue tab), `description`, `design_step` list and run-end example, `skills/gx-initiative/SKILL.md` Gate text and `skills/gx-tracker-epics.md` name the Design's Slices.
  - Story 45: `skills/gx-design/SKILL.md` steps 7 and 8 and the gx-to-tickets files still say `<epic>-impl`, and the step 7 phrase test passes unchanged.
  - Story 46: `GLOSSARY.md` entries Design Ready, Epic card, Design branch, Milestone, Gate and Recently finished describe Slices as in the decisions above.
- New flows or scenarios to write: none.

Nothing changes with one Slice (stories 1 to 1)

- Flows: the full Playwright flow set passes unchanged.
- Checks: the Go test suite passes. The only edited tests are those tied to rewritten skill text and those that assert the deleted `impl_*` wire fields (for example `server/epics/initiatives_test.go`, `mapdetail_test.go`, `archived_test.go`, `design_test.go`, `server/archive/unarchive_test.go`, `mapscenarios_test.go` and the web `InitiativePage.test.tsx`), which switch to `slices` and `slice_of` with the same values (an empty `slices` for sketch, broken and designing Milestones). No other test changes.

## Out of Scope

- create-tickets proposing 2 or more Slices and the Person confirming the split: Milestone `slices`.
- How pages show 2 or more Slices, beyond the first-entry reads above: Milestone `slices`.
- Names of a second and later Slice, and the writing of `blocked_by` on them: Milestone `slices`.
- A reorder verb for the list: Milestone `slices`.
- Squash before merge and the PR chain: Milestones `squash` and `pr-chain`.
- A hand-edit flag for `slices:`.

## Further Notes

- Data on this machine (2026-12-06): 22 live Designs (2 with an impl epic), 292 archived (148 with one), 14 archived orphans. One renamed pair.
- Rows by need: the research file `docs/research/multi-impl-slice-list-impl-name-readers.md` on branch `research/multi-impl-slice-list-impl-name-readers` lists all 86 places.

## Self-decided design questions

- Does archive of an unfinished Design need every Slice merged? Choice: yes, and every Slice not queued with tickets done. Reason: it follows from "Done needs every Slice merged" and the archive checks read all Slices.
- Which Slice does Design cleanup at archive check? Choice: the first Slice's branch. Reason: the Design is merged into it at Branch.
- Does `exists` ever turn false? Choice: only for a listed epic missing from the store (broken data), since the list is written when the epic is created; a designing Milestone sends an empty list (Person's rule). Reason: keeps ticket 04's field without a second meaning.
- What does the reason code `ReasonArchiveImplNotArchivable` become? Choice: unchanged. Reason: it is a wire code, and renaming it changes nothing on screen.
- What do cleanupscan and the reflog reader read for a Slice branch? Choice: the list entry. Reason: the stored branch fixes the renamed-pair gap and callers must not build branches.
- What does the Design count as "past" in stats when no gx version is saved? Choice: any Slice exists. Reason: the "any" need of that rule.
- Does the auto-queue banner wording change? Choice: it lists the Slice addresses in order, and is unchanged with one Slice. Reason: text follows the list.
