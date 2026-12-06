# Every reader of the `<design>-impl` name

Research for the map ticket `gx:multi-impl-slice-list/01` ("Sort every reader of the impl name").
Read at commit `5880acd8b` (branch `multi-impl-slice-list-design`), non-test code only. Facts are
`file:line` at that commit. The data counts come from this machine's ticket store
(`/Users/david/.local/share/gx/tickets`, read 2026-12-06).

## How the search was done

- `rg` on `ImplEpicSuffix`, `ImplBranch(`, `ImplEpicPath`, `"-impl"`, `-impl\b`, `ImplAddress`,
  `impl_address`, `ImplEpic`, `implName`, `isImpl`, `.Branch()`, `BranchName`, `MilestoneMerged`
  over non-test Go (without `testutil/`), `webui/src` (hand-written and `generated/`), `skills/`,
  `migrations/`, `tickets/ticketmigrate/`, `GLOSSARY.md`.
- Test-only and fixture files (`testutil/`, `*_test.go`, `skills/skilltext/*_test.go`, e2e, the
  `webui/src/gallery` demo data) are not in the table. Two groups of them matter and are listed
  under "Test coupling" below.
- Non-hits that look like hits: `gx-implement`, `Implementing`/`CardKindImplementation`,
  `IsImplementTicket`. `skills/bundle.go:19` only lists the `gx-implement` skill name.
- The Initiative's earlier check counted 41 Go files. The union of the terms above matches 48
  non-test Go files outside `testutil/` (one is the test rig `server/servertest/rigs/handoff.go`, so
  47 product files). Files that reach the name through a variable or a Milestone state add
  `ralphloop/notify/chat_message.go`, `ralphloop/notify/server_chat.go`, `cmd/initiatives/gate.go`,
  `cmd/initiatives/items.go`, `cleanupscan/scan.go`, `cleanupscan/worktrees.go` and
  `ralphloop/merge/reflog.go` (all in the table). Seven of the 47 hold only comments or doc strings
  (`ralphloop/feature.go`, `server/harnessaccess.go`, `server/wire/statsdesigns/statsdesigns.go`,
  `server/wire/targets.go`, `server/wire/epiclist.go`, `server/wire/archivedlist.go`,
  `cmd/tickets/tickets_set.go` help text).

Legend.

- Kind: **F** Design to Slice (forward). **R** epic name to its Design (reverse). **N** name
  reservation, clash check or rename. **S** screen text (or help text) that says the name.
  **M** old data or migration. **T** stats.
- Needs from a list: **first**, **last**, **any**, **all**, **one** (a named Slice), **rev**
  (only the reverse: "which Design lists this epic").
- In hand: **loaded** (the project's loaded epics from the loader, tickets included), **meta**
  (archived epics without tickets), **addr** (only an address or name string), **path** (a file
  path or epic directory), **view** (an already built wire view).

## Table of every place

### Go: builders

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 1 | `tickets/epic.go:30` `ImplEpicSuffix` | def | n/a | n/a | the one definition of the name `<map>-impl` |
| 2 | `tickets/epic.go:33` `ImplEpicPath` | F | first | path (root + map name) | where the impl epic directory lives; one caller (row 29) |
| 3 | `tickets/epic.go:260` `ImplBranch` | F | first | loaded Design epic | impl branch = `Design.Branch()` + `-impl`; one caller (row 4) |

### Go: server, Design

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 4 | `server/designs/designs.go:78-90` `ctxOf` (field `implBranch`) | F | first | path (project dir) + Design name; loads the Design's ticket.md | holds the impl branch name for the checks below |
| 5 | `server/designs/designs.go:98-104` `afterBranch` | F | any | same ctx | the Design is past Branch when `design_step` is `branch`/`done` or the impl branch exists |
| 6 | `server/designs/designs.go:166-196` `tryCleanupDesign` (impl branch at :188-193) | F | first | same ctx | the design worktree and branch go only when every design patch is in the impl branch |
| 7 | `server/designs/designready.go:14,29-43` `readyMark`, `sendReady` | F | first (link, mark) + all (count) | addr (Design name) + `counts` map (epic dir name to ticket count) built from loaded epics | send "Design Ready" once per impl name; mark key `design-ready:<project>/<impl>` |
| 8 | `server/designs/designready.go:67-82` `seedReady` | F | first | path (`filepath.Base(e.Path)`) + loaded epics | first scan ever marks every Design already at Branch or Done as sent |
| 9 | `server/sessions/prompt/autoqueue.go:55-79` `AutoQueueNotReady` | F | first | loaded epics (`p.projects.Epics`), project dir | auto-queue only when the Design is at Branch, not held, impl not draft/follow-ups/not open/queued/already run |
| 10 | `server/sessions/prompt/autoqueue_countdown.go:72-96` `queueAtCountdownEnd` | F | first | addr (`mapName` only; it calls row 9 to load) | queue `<map>-impl` when the countdown ends; banner text names it (also S) |
| 11 | `server/epics/epicdetail.go:89` | F | any (the draft Slice) | loaded | ticket-writing progress counts the impl epic's published tickets |
| 12 | `server/epics/epicdetail.go:98-109` `fillRetros` | F | all | loaded (shown) | the Design page shows the impl epic's Retro (`ImplRetro`) |
| 13 | `server/epics/epicdetail.go:162` and `designcard.go:74,187-194` `hasPlan` | F | any | loaded | a Design has a plan when drafts exist or an impl epic exists |
| 14 | `server/epics/epicdetail.go:183-217` `buildMapDetail` (:197-199) | F | first | loaded | wire `impl_address` is set when the impl epic exists |
| 15 | `server/epics/mapprogress.go:65-87` `currentStepNote` | F + S | any (the draft Slice) | loaded | at Create tickets the note reads "N tickets published" from the draft impl epic |
| 16 | `server/epics/designcard.go:36-129` `reachedBranch`, `decorateDesignCard`, `joinImplementation` | F + S | one "current" Slice | loaded | from Branch on, the joined card shows the impl epic's state, section and progress; a waiting Design question wins |
| 17 | `server/epics/epiclist.go:215-266` `projectCards` (`joined`, `isJoinedImpl`) | F + R | all | loaded | a listed map's card shows its impl epic, so the impl epic gets no row of its own |
| 18 | `server/epics/archived.go:57-93` `archivedRows` (:69,83-84) | R + F | all | meta (archived epics, no tickets) | an archived Design and its impl epic are one row; the row's second address is built as `addr + "-impl"` from the Design's address, not read from the impl epic |
| 19 | `server/epics/epicdetail.go:235-259` `pairedMap` | R | rev | loaded live + meta archived | the page of an impl epic links to its Design (prefers the side the page is on) |
| 20 | `server/epics/initiatives.go:137-146` | F | first | view (`MilestoneView`) | wire Milestone gets `impl_address`, `impl_exists`, `impl_archived` |
| 21 | `tickets/initiative/read.go:43-53,111-131` `Read` | F | any (exists), last or all (merged) | loaded live + archived, no IO | Milestone is `designing`, then `implementing` when the impl epic exists, `merged` when its `merged_at` is set |
| 22 | `tickets/initiative/read.go:250-303` `BackLinkFor` | R | rev | loaded live + archived | an impl epic shows its Design's Milestone back-link; cut by suffix, then `findEpic` |
| 23 | `cmd/initiatives/gate.go:87-107` `checkGateable` | F via row 21 + S | last or all merged | view | a Gate needs the Milestone `merged`; text says "its impl epic merged" |
| 24 | `cmd/initiatives/items.go:236-254` `checkAtGate` | F via row 21 + S | same | view | `tested by` changes only at a Gate (latest Milestone `merged`, no gate note) |

### Go: merge, completion and rename

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 25 | `server/merge/epicmerge_root.go:392-403` `StampEpicRange` | R via row 26 | rev + last or all | path (`epicPath`) + root ref | every `merged_at` stamp may complete a map; then the map's Retro is submitted once |
| 26 | `tickets/ticketmigrate/map_done.go:13-44` `MarkMapDone` | R | rev + last or all | path (impl dir only; it then loads the map ticket.md by sibling path) | a map is Done once its `<map>-impl` merged: copy `merged_at`, set `status: done` |
| 27 | `tickets/ticketmigrate/map_done.go:46-67` `MigrateMapDone` | M | rev | path (root dir listing) | rerun of row 26 over every epic directory |
| 28 | `tickets/epicwrite/epic_add.go:154,217-227` `mapCompletedBy` | R | rev + first (or last) | path (root) + name + kind | creating the loop epic `<map>-impl` stamps the map's `completed_at` (wayfinding is complete) |
| 29 | `tickets/ticketmigrate/backfill_epic_times.go:13-18,67-93` | M + F | first | path (via `ImplEpicPath`) | backfill map `completed_at` from the impl epic's `created_at` |
| 30 | `tickets/ticketmigrate/migrate_design_step.go:23-37` `GuessDesignStep` | M + F | any (exists/not draft), first (branch) | loaded (`byName`) + git probe | no `design_step` stored: guess Done when the impl branch exists (:35 uses the name, not `Branch()`), Branch when a non-draft impl epic exists |
| 31 | `tickets/ticketmigrate/backfill_design_stats.go:23-62` | M + T + F | all | loaded live + archived + aged-out (`loops`) | backfill `design_build_cost` from the impl epic's done tickets |
| 32 | `server/stats/statsdesigns.go:17-39,173-214` | T + F | all | loaded, all projects (`[]StoreEpic`) | Designs section: per-ticket values and build quality from the impl epic's tickets; `finishedDesign` counts a Design without a gx version as past when an impl exists |
| 33 | `server/wire/statsdesigns/statsdesigns.go:39,83` | S | n/a | n/a | doc strings "published to its -impl epic", "-impl tickets" |

### Go: archive and unarchive

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 34 | `server/archive/archive.go:218-231` `resolveHalves` | R + F | rev + all | addr + two lookups (`isDesign`, `hasImpl`) | a target given as the impl address maps to its Design; the row's halves are the base plus `<base>-impl` when the base is a Design that has one |
| 35 | `server/archive/archive.go:233-243` `newAddress` | N + R | all | addr | the result address after a rename keeps the `-impl` form when the target was the impl address |
| 36 | `server/archive/archive.go:259-328` `checkArchivable` | F | all (queued, done, merged on each) | path (dir) + scans of each half | unfinished Design archives once its impl merged; impl half must not be queued and all its tickets done; `ReasonArchiveImplNotArchivable` |
| 37 | `server/archive/archive.go:158,347-370` `freeNameIn`, `half` | N | all | path (`.archive` dir) | a pair needs both `name` and `name-impl` free; first free `-N` suffix |
| 38 | `server/archive/archive.go:375-443` `write` | N | all | path | rename each half; the impl half takes the Design's new name + `-impl`; stamps; re-keys sessions |
| 39 | `server/archive/archive.go:176-181` | F | any (a pair exists) | halves | Design cleanup (`CleanupDesign`) runs at archive only when a pair exists and the work is on trunk |
| 40 | `server/archive/archive.go:195-216` `RetroBlock` | F | all | loaded one-offs + halves | no archive while a half's Retro is unfinished |
| 41 | `server/archive/unarchive.go:51-125` `Unarchive`, `restore` | N + R | rev + all | path + archived name set | restore both halves; same free-name rule as row 37 in the live dir; branch_name rebuilt |

### Go: workspaces and hold (reverse, name string only)

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 42 | `server/workspaces/store.go:369-375` `canon` | R | rev | addr (`key`) + `dir.DesignExists(design)` (cached epic lookup) | an impl key reads and writes its Design's workspace and hold |
| 43 | `server/workspaces/hold.go:73-102` `holdTargetOf` | R + F | rev + all (roots) | addr | hold resolves a Design by either address; its roots are the Design and `<design>-impl`; hold refused while either root is queued (:127) |
| 44 | `server/workspaces/membership.go:141-165` session placement | R | rev | addr (session ticket) + `dir.DesignExists` | an impl epic's session shows under its Design in the sidebar |
| 45 | `server/harnessaccess.go:52`, `ralphloop/feature.go:152` | S | n/a | n/a | comment-only mentions (`ClearHold` relies on row 42; the first rebase of the impl branch) |

### Go: CLI, authoring and publish

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 46 | `cmd/ticketsflow/tickets_publish.go:228-234` | R | rev | path (`epicPath`) | publish check treats `epicName` minus `-impl` as the map for the mock check |
| 47 | `cmd/ticketsflow/tickets_publish.go:395-406` `designManifest` | R + F + S | rev + first (error text names the Slice to publish into) | addr + project dir | publish takes the manifest from the Design's `drafts/`; a map target is refused with "publish into `<base>-impl`" |
| 48 | `cmd/ticketsflow/tickets_publish.go:589` | S | n/a | n/a | flag help: "a Design's `<map>-impl` defaults to the one in `<map>/drafts`" |
| 49 | `tickets/ticketspec/drafts.go:22-31` `DesignDrafts` | R | rev | addr + project dir (loads the base epic to test `IsMap`) | the Design of an epic is the map named like it without `-impl` |
| 50 | `cmd/ticketsdraft/submit.go:113-133` `bodyChecker` | F + R | one (the Slice being published into) | addr + project dir | existing tickets for the body check come from `<map>-impl` when the name is a Design |
| 51 | `tickets/ticketspec/parts_checks.go:35-58` `CheckParts` | R | rev | path (`EpicPath`) | map name for the mock check of each part |
| 52 | `tickets/validate.go:117` | R | rev | loaded epic + project dir | every non-terminal ticket's body is mock-checked against `TrimSuffix(epic.Name, "-impl")`, for any epic |
| 53 | `cmd/ticketsflow/tickets_verify_plan.go:51-59` `specPathFor` | R | rev | addr only (`epicArg`) | spec of an impl epic is `docs/specs/<name>.md`; a name without `-impl` is refused |
| 54 | `tickets/ticketgit/trunk.go:207-231` `EpicSpecPath` | R | rev | path (`epicPath`) | repo spec is `docs/specs/<epic>.md`, else `<map>.md` for an `-impl` epic, else the epic's own `spec.md` |
| 55 | `cmd/ticketsreview/tickets_review_bundle.go:413-430` `reviewSpec` | R | rev | addr (`epic`) + path | same spec lookup order as row 54 |
| 56 | `cmd/ticketsflow/tickets_epic_add.go:36-45` | N | all | path (project dir) | `epic add --initiative --milestone` refuses when `<name>-design` or `<name>-impl` is taken |
| 57 | `cmd/initiatives/milestone.go:123-139` `checkSlugFree` | N | all | `epicSet` (live or archived lookup) | a new Milestone slug is refused when `<init>-<slug>`, `-design` or `-impl` exists |
| 58 | `cmd/tickets/tickets_set.go:127-128,228` | S | n/a | n/a | help text: "a map's `completed_at` is when its `<map>-impl` epic was created"; comment: a person may complete a map unless an impl epic appears |
| 59 | `ralphloop/notify/chat_message.go:334-342`, `server_chat.go:338-350` `DesignReady` | S | first (link) + all (count) | addr (`implEpic` name) | the Ready message's subject, link and ticket count are the impl epic's |

### Go: old data, stats and pair-without-the-string

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 60 | `migrations/retrolinks.go:54-70` `retroNames` | M + R | rev | loaded live + archived | a broken-Retro-link repair accepts an epic's own name, its `branch_name`, and for an impl half `<Design.branch_name>-impl` |
| 61 | `designstats/marks.go:101-160` `isImpl`, `isMapOrImpl` | M + T + R | rev | addr (words of a past transcript command) | the Design's stats read old session transcripts: `tickets publish <map>-impl` is a publish, `tickets draft <map|map-impl>` is writing |
| 62 | `tickets/oneoff/oneoff.go:51-67` `RetroKey` (callers `epicdetail.go:113-123`, `archive.go:208`) | M | one | addr (epic name) | a Retro is deduped by `evolve:<project>/<epic>`, so the impl epic has its own key |
| 63 | `cleanupscan/scan.go:225-262`, `cleanupscan/worktrees.go:116-135`, `ralphloop/merge/reflog.go:93-94` | R (no string) | one | loaded | read `epic.Branch()`; the impl half of an archived pair has no `branch_name`, so its `Branch()` is its renamed directory name, not the branch the work lives on (see "Archive rename") |

### Go: wire shapes

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 86 | `server/wire/epicdetail.go:185-198` (`ImplAddress`, `ImplRetro`, `BackLink`), `server/wire/initiative/initiative.go:111-128` (`ImplAddress`, `ImplExists`, `ImplArchived`), `server/wire/archivedlist.go:6,18` (`Addresses`: Design address then its `-impl` address), `server/wire/epiclist.go:59,100` (`BackLink`, joined card carries the impl epic's queue slot), `server/wire/targets.go:48-49` (`ReasonArchiveImplNotArchivable`) | F | first (address), all (flags, Retro, `Addresses`) | view | the wire has one impl address, one impl Retro, three impl flags, a two-entry `Addresses` for a pair, and one reason code |

### Web UI (hand-written)

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 64 | `webui/src/epic/detail.ts:25-36` | F | all | addr only | the epic page reloads on a `ticket-changed` event for `<address>-impl` or `<address>-impl/NN` |
| 65 | `webui/src/epic/rows.ts:77,90` | R + S | rev (is this a Slice?) | view (`d.address`, `d.draft`) | a draft epic whose address ends `-impl` shows "Publishing tickets" in its stats |
| 66 | `webui/src/epic/blockers.ts:13-25` `implOf` | R | first | view (card `addresses`, `card_kind`) | the blocker picker lists the impl address of a Design card (the `-impl` ending of `addresses`) or the impl card's own address |
| 67 | `webui/src/epic/EpicPage.tsx:236-257` | R + S | rev | addr (`address.endsWith("-impl")`) | impl page: "Open design" button and a disabled Queue button while it is a draft |
| 68 | `webui/src/epic/EpicPage.tsx:283-311` `ArchivedBar` | F + S | all | view (`impl_address`, `impl_retro`) | archived Design: "Implementation retro" and "Open implementation epic" |
| 69 | `webui/src/epic/EpicPage.tsx:603-607` | R (no string) | all | view (card `addresses`) | the partner address is the other entry of a joined card's `addresses` |
| 70 | `webui/src/diff/commitGroups.ts:12-15` `mapName` | R + S | rev | addr (epic address) | design commits are those whose subject starts `<map>:`; the map is the epic minus `-impl` |
| 71 | `webui/src/initiatives/InitiativePage.tsx:174-193` | F + S | all | view (`impl_exists`, `impl_archived`, `impl_address`) | link text `Impl epic: ${m.design}-impl` is built in the browser (the only place the web builds the full name); :379 text "when the impl epic is merged" |
| 72 | `webui/src/map/MapHeader.tsx:109` | F + S | all | view (`impl_address`) | "Open implementation epic" link |
| 73 | `webui/src/stepped/model.ts:42` | F | any | view (`impl_address`) | "creating tickets" until the impl epic exists |
| 74 | `webui/src/design/Progress.tsx:82-125`, `DesignPage.tsx:184-185` | F + S | all | view (`impl_address`, `impl_retro`) | Retro rows "Design" and "Implementation"; "Open implementation epic" link at Branch and Done |
| 75 | `webui/src/design/AutoAdvanceBar.tsx:166` | S | n/a | n/a | switch text "Queue the implementation epic when it's ready." |
| 76 | `webui/src/workspaces/itemActions.tsx:47`, `sidebarModel.ts:94` | S | n/a | n/a | comments: "The epic (or the Design's -impl) holds a queue item" |
| 77 | `webui/src/generated/server.ts:1130-1147` (`impl_address`, `impl_retro`), `generated/initiative.ts:139-147` (`impl_address`, `impl_exists`, `impl_archived`), plus doc comments at `server.ts:26,46,1158,1294,1354,4173` | F | n/a (wire) | generated from Go | the wire carries one impl address, one impl Retro and three impl flags; `ReasonArchiveImplNotArchivable` = `"impl-not-archivable"` |

### Skills text and glossary

| # | Place | Kind | Needs | In hand | Rule it carries |
|---|---|---|---|---|---|
| 78 | `skills/gx-design/SKILL.md:5,12,26-27,99-105,261,363-390,576` | F + S | first (branch), all (publish) | text | step 1 "after Branch" tests the `<epic>-impl` branch and epic; step 7 publishes into `<epic>-impl` (and resumes a draft one); step 8 cuts the `<epic>-impl` branch (`worktree add -b`, merge `-design`); step 9 reports the slug; the finish line names it |
| 79 | `skills/gx-to-tickets/publishing.md:81,127,143,158`, `retry-and-resume.md:54`, `SKILL.md:100` | F + S | one | text | publish creates the impl epic as `draft`; `gx tickets section <project:epic>-impl Summary`; the spec is `docs/specs/<name>.md` for `<name>-impl`; open the epic with `gx tickets set <project:epic>-impl --status open`; the retry check shows `<project:epic>-impl --brief`. `SKILL.md:100` ("the epic without `-impl`") |
| 80 | `skills/gx-initiative/SKILL.md:65-66,87,96` | F + N + S | last or all merged (Gate), all (names) | text | the Gate waits for the impl epic merge; the check-names step lists `-impl` |
| 81 | `skills/gx-tracker-epics.md:50` | S | first | text | `design_step` `branch` is set after the `<epic>-impl` branch (step 8) |
| 82 | `skills/gx-prototype/UI.md:112`, `skills/gx-ui-check/MOCK-CHECK.md:47`, `skills/gx-implement/SKILL.md:310` | R + S | rev | text | mocks live at `<root>/<map-slug>/mocks/`; the map slug is the ticket's epic slug minus `-impl`; never in the `-impl` branch |
| 83 | `skills/gx-code-review/SKILL.md:48-49` | R + S | rev | text | the review reads `docs/specs/<epic minus a trailing -impl>.md` |
| 84 | `skills/gx-investigate/gotchas.md:309` | M + S | n/a | text | gotcha about a reused slug showing an old "published `<slug>-impl`" message |
| 85 | `GLOSSARY.md:257,331,444,474,736,752` | S | n/a | text | Recently finished, Design Ready, Epic card, Design branch ("merged into `<map>-impl` at Branch"), Milestone ("one Design, one `-impl` epic and one PR"), Gate ("once its `-impl` epic is merged") |

## Counts

Rows 1 to 85. Row 1 is the definition. Where a row has two kinds, the first letter is its main kind.

- **86 rows:** 64 in Go (rows 1-63 and 86), 14 in the web UI (64-77), 8 in skills text and the
  glossary (78-85). One row is the definition (row 1).
- **By main kind (first letter):** F (Design to Slice) 35, R (epic name to Design) 26, S (screen or
  help text only) 9, M (old data or migration) 8, N (name reservation, clash or rename) 6, T (stats) 1,
  definition 1.
- **Rows that touch each kind (counting the second letter too):** F 43, R 32, S 27, M 8, N 7, T 3.
- **Needs from a list** (a row can need more than one; counted by the tally script over the
  table): first 19 rows, any 8, all 30 (5 of them are "last or all merged"), last 7, one named Slice 5,
  rev (only the reverse, epic to Design) 26, none 10 (the definition, the wire doc row and text-only rows).
- **What they have in hand** (a row can list more than one): loaded epics 21, address or name string
  only 18, a file path or directory 17, a wire view 12, archived epics without tickets 2, text 8, none 7.

## Callers that hold only an address string

These cannot read the list from what they hold. They have a name or address and nothing else, so the
list (or the Design that owns it) must come from a lookup, or the caller must be handed it.

- `server/workspaces/store.go:371`, `hold.go:95`, `membership.go:161` (rows 42 to 44): a key string plus
  `dir.DesignExists`, which is a cached one-epic lookup (`server/workspacesdeps.go:44-47`). A reverse
  lookup (which Design lists this epic) is a scan or an index, not one load.
- `server/sessions/prompt/autoqueue_countdown.go:75` (row 10): only `mapName`; it loads the project's
  epics one call later (`autoqueue.go:56`).
- `cmd/ticketsflow/tickets_verify_plan.go:51-59` (row 53), `cmd/ticketsflow/tickets_publish.go:403`
  (row 47), `cmd/ticketsdraft/submit.go:113-118` (row 50), `tickets/ticketspec/drafts.go:25-31` (row 49):
  an epic argument as a string. Rows 49 and 50 load one epic from disk by name.
- `designstats/marks.go:153-160` (row 61): words from past session transcripts. No store is available;
  the name form `<map>-impl` in old transcripts never changes.
- `migrations/retrolinks.go:57-70` (row 60) has loaded epics; the others in "old data" have a root
  directory or a path only (rows 26, 27, 29).
- All of `webui/src` (rows 64 to 70): an address string, or the wire's `addresses`/`impl_address`.
  `webui/src/epic/detail.ts:29` and `diff/commitGroups.ts:14` build or strip the name from a bare
  address, `epic/rows.ts:90`, `blockers.ts:23` and `EpicPage.tsx:237` test the `-impl` ending.
- `tickets/ticketmigrate/map_done.go:19` (row 26), `tickets/epicwrite/epic_add.go:221` (row 28),
  `tickets/ticketgit/trunk.go:217` (row 54), `cmd/ticketsreview/tickets_review_bundle.go:417` (row 55),
  `tickets/ticketspec/parts_checks.go:37` (row 51): a file path or an epic directory. They can load one
  `ticket.md` cheaply by path (the sibling Design at `Join(Dir(implPath), mapName)`), but they cannot
  tell which Design lists an epic without reading every Design in the project directory.

Lookups that could not load the map cheaply, in short: rows 25 to 28 (merge and completion), rows
42 to 44 (workspaces), row 53 (verify plan), and rows 64 to 70 (web). Every row with **rev** in
"Needs" has this problem: an index from a Slice epic to its Design, or a back-pointer stored on the
Slice epic, is the clean shape (this ticket only names the need).

## Rows that rely on the pair without the string

- `server/archive/archive.go:429-431`: `branch_name` is stamped on the Design only; the impl branch
  is whatever the Design's branch plus `-impl` gives (`tickets/epic.go:260`).
- `migrations/retrolinks.go:56,62-65`: the same rule read back for Retro names.
- `server/epics/archived.go:83-84`: the archived row's impl address is `Design address + "-impl"`.
- `server/epics/epiclist.go:223`: a Design and its impl epic join into one card by name, and the impl
  epic loses its own row.
- `webui/src/epic/EpicPage.tsx:603-607`: the "Open design"/"Open implementation epic" partner is the
  other entry in a joined card's `addresses` (the wire order Design, impl), with no suffix.
- `webui/src/epic/blockers.ts:23`: the impl address is the `addresses` entry ending `-impl`.
- Epic merge to Design Done (`server/merge/epicmerge_root.go:392`, `map_done.go:19`) has no stored link
  from the impl epic to its Design: the name is the link. The Design page's "Implementation retro" and
  the Design card's one `impl_retro` rest on the same sibling-name link.
- `cleanupscan/scan.go:251,257` and `ralphloop/merge/reflog.go:94` read `epic.Branch()` on any epic. For
  an archived impl half that was renamed, `Branch()` is its renamed directory name, not the branch
  that holds its work (see below). This is a gap today, not a Slice-list issue, but the list must not
  copy it: each Slice needs its own stored branch.

## Archive rename facts

When an archived Design's name clashes in `.archive/`:

1. **Which name wins.** `freeNameIn(.archive, base, pair=true)` (`server/archive/archive.go:158,350-370`)
   returns `base` when neither `.archive/base` nor `.archive/base-impl` exists, else the first of
   `base-2`, `base-3`, ... where both the name and the name plus `-impl` are free.
2. **Directories.** The Design directory moves to `.archive/<name>`; the impl directory moves to
   `.archive/<name>-impl` (`m.name += ImplEpicSuffix` at `archive.go:404`). The rename is atomic across
   both halves: a failure on the second renames the first back (`archive.go:411-418`).
3. **Stored names that change.**
   - The Design's `ticket.md` gets `branch_name` = the branch it had (`cmp.Or(e.BranchName, h.epic)`,
     `archive.go:407`), written only when `name != epic` and only on the Design (`archive.go:429-431`).
     An existing `branch_name` is kept, so the first branch name survives repeated renames.
   - The impl `ticket.md` gets **no** `branch_name`. Its branch stays `<Design branch>-impl`.
   - Both halves get `archived_at` and, when the workspace is not Default, `archived_workspace`
     (`archive.go:420-428`).
   - Session keys are rewritten to archive keys `project:.archive/<name>[-impl]/NN`
     (`tickets/archivekey/archivekey.go:17-25`, `archive.go:436,445-471`).
   - Workspace membership and hold are not renamed: the sessions stop and unhold before the move
     (`archive.go:377-385`), and the workspace is remembered in `archived_workspace`.
4. **Unarchive.** `freeNameIn(liveDir, base, pair)` runs the same rule over the live directory
   (`server/archive/unarchive.go:67`). The Design returns as `<name>`, the impl as `<name>-impl`
   (`unarchive.go:83-88`). `archived_at` and `archived_workspace` are cleared on both halves
   (:100). `branch_name` on the Design becomes `cmp.Or(head.BranchName, archivedName)`; it is cleared
   when it equals the final name, else overwritten (:103-114). Sessions are re-keyed back (:116-117)
   and only the Design key is placed in its workspace (:119).
5. **Impl address as target.** Both operations accept the impl address and map it onto its Design by
   suffix (`archive.go:221-231`).
6. **Retro names** carry the same coupling: `retroNames` accepts the epic's name, its `branch_name`,
   and `<Design.branch_name>-impl` for an impl half (`migrations/retrolinks.go:57-70`).
7. **On this machine:** one archived pair has a renamed name: `gx/.archive/agent-launch-and-recovery-2-2`
   (`branch_name: agent-launch-and-recovery-2`) and `gx/.archive/agent-launch-and-recovery-2-2-impl`
   (no `branch_name`; its work branch is `agent-launch-and-recovery-2-impl`, but `Branch()` returns the
   directory name). Three other renamed Designs (`agent-launch-and-recovery-2`,
   `server-performance-and-structure-2`, `ticket-authoring-skills-2`) have no impl epic.

## Stores outside `ticket.md` that key data by the `-impl` name

| Store | Key by `-impl` name? | Facts |
|---|---|---|
| Workspace members and holds (`workspaces.json`) | no (canonical) | `canon` rewrites an impl key to the Design key when the Design is live (`server/workspaces/store.go:369-375`); reads, `SetMember`, `Remove`, `Hold`, `Unhold` all call it (:193,203,303,322,330,344). A hold's queue check still looks at both roots (`hold.go:99,127`). An impl key whose Design is not live (archived) is not rewritten. |
| Design Ready chat marks (`~/.local/state/gx/notifications-state.json`, `Marks`) | yes | `design-ready:<project>/<impl>` (`server/designs/designready.go:14,35,76`), stored once-only (`ralphloop/notify/notification_state.go:73-115`, cap 10000). There are more than 100 such marks on this machine (all `design-ready:gx/<design>-impl`), plus the seed mark `design-ready:seeded` (`designready.go:12`). The key holds the full name, so a rename gives a new key. |
| Stats | no store | the Designs section is computed per request from the Design's saved fields and the impl epic's tickets (`server/stats/statsdesigns.go:19-39`). `design_build_cost` is saved on the Design by a backfill (`backfill_design_stats.go:51-62`). |
| Design stats marks | no store | `designstats/marks.go:154` parses command words of past transcripts; the name in old transcripts is always `<map>-impl` |
| Retro links | yes | the Retro one-off ticket's dedupe key is `evolve:<project>/<epic>` (`tickets/oneoff/oneoff.go:52-57`), so the impl epic has `evolve:<project>/<design>-impl`; the impl epic's `ticket.md` also holds `evolve_ticket`. `repairRetroLinks` compares against both names (`migrations/retrolinks.go:38-40`). |
| Sessions | yes | a session's `ticket` and `fix_of` are `project:<impl>/NN`; archive re-keys them (`archive.go:445-471`); `membership.go:141-165` maps them to the Design for the sidebar |
| Queue items | yes | items are `project:<impl>/NN`; `RootQueued` matches the root (`server/queue/rootref.go:43-49`); auto-queue queues `project:<impl>` (`autoqueue_countdown.go:89`) |
| Run log (scratch dir) | yes | `runlog.ReadEvents(scratchDir, epic)` by epic name; `EpicHasRun` (`ralphloop/feature.go:198-204`, used at `autoqueue.go:77`) |
| Feature worktree and branch | yes | the loop epic's worktree and branch are named by the epic name (`ralphloop/feature.go:163`), and the design commit set is checked against `Branch()+"-impl"` (`designs.go:188-193`) |

## Data in this machine's ticket store

Counted with a script over `/Users/david/.local/share/gx/tickets` (every project; a Design is an epic
whose `ticket.md` says `kind: map`; archived means directly under `<project>/.archive/`; `.aged-out`
holds one-offs and was not counted).

- **Live Designs:** 22 (all in project `gx`). **2** have a `-impl` epic: `follow-up-priority` and
  `sidebar-project-name` (both live). 20 have none yet (this map `multi-impl-slice-list` among them).
- **Archived Designs:** 292 (gx 286, calendar 2, blf 1, coloring 1, newsletter 1, telegram-downloader 1).
  **148** have an archived `-impl` epic (gx 142; calendar 2; blf, coloring, newsletter, telegram-downloader 1 each).
  144 have none (older Designs that never had one).
- **Designs with a `-impl` epic in total:** 150 (2 live, 148 archived). No live Design has an archived
  impl epic, and no archived Design has a live impl epic.
- **Orphans (an `-impl` epic with no Design under the `ticket.md` shape):** 14 archived, all in `gx`.
  - 7 have no base directory at all: `tui-server-stream-impl`, `ralph-loop-recovery-impl`,
    `pause-terminology-impl`, `help-modal-gx-version-impl`, `agent-runner-phase1-impl`, `run-guards-impl`,
    `notification-throttle-impl` (its map was `notification-throttle-map`).
  - 7 have a base directory that still holds the old `map.md` and no `ticket.md` (a pre-`ticket.md`
    layout), so they are not `kind: map`: `gx-prs-impl`, `ralph-tickets-visibility-impl`,
    `ralph-loop-impl`, `tickets-queue-polish-impl`, `gx-tickets-impl`, `ralphloop-tui-impl`,
    `tickets-queue-fixes-impl`. (`.archive/ralph-tickets-visibility-impl/` also holds a `map.md`.)
- **False positive:** the live epic `gx/multi-impl` (the Initiative, `multi-impl`) ends in `-impl`, so
  every name-suffix reader would see it as the impl epic of a Design called `multi`. It is harmless
  today only because no Design `multi` exists (rows 17, 19, 22, 42 to 44 test the Design first). A
  Slice list that is read from the Design removes the class.
- **Renamed pairs:** one (see "Archive rename facts", item 7).

## Test coupling (kept in view for "today's tests pass unchanged")

- Skill text is pinned by phrase tests: `skills/skilltext/to_tickets_split_test.go:87-89`,
  `gx_design_rules_test.go:814-830`, `split_limit_test.go:78-112`, `gx_initiative_rules_test.go:126`,
  `mock_rules_test.go:97`, `check_rules_test.go` (33 hits). A one-Slice text change must keep these.
- Fixture builders use the literal suffix (`testutil/gxfixture/epicwaiting/epicwaiting.go:23-35`,
  `testutil/gxfixture/spec/united.go:50,81`, `testutil/agentfake/startdesignplay/resumetickets.go:24`,
  `server/servertest/rigs/handoff.go:53`), and the Playwright flows read addresses ending `-impl`.

## What each group needs from the list (input for tickets 02, 03, 04)

This is the sort. It does not decide the storage, rules or wire.

- **Needs the first Slice:** impl branch (rows 3-6), auto-queue (9, 10), Design Ready link and mark
  (7, 8, 59), `impl_address` on the wire (14, 20, 77), `ImplEpicPath` (2, 29), the skill's step 8 branch.
- **Needs the last or all:** map Done on merge (25-27), Milestone `merged` and the Gate (21, 23, 24),
  archive checks (36), Retro of the Slices (12, 40), stats totals (31, 32), Design card progress (16),
  the web's Implementation retro and link (68, 71-74), hold roots (43).
- **Needs any:** `afterBranch` (5), `hasPlan` (13), ticket-writing and "N tickets published" (11, 15),
  Milestone `implementing` (21), `GuessDesignStep` (30), "creating tickets" on the web (73).
- **Needs all (hide, join or list):** joined card and archived row (17, 18), the pair of halves in
  archive and unarchive (34, 37-41), name reservation (56, 57), the web links (68, 71, 72).
- **Needs the reverse (Slice to Design):** 19, 22, 25-28 (with last or all), 34, 41, 43, 47 (also with
  all or first), 42, 44, 46, 49, 51-55, 60, 61, 65, 67, 70, 82, 83. These are the callers with only a
  string or path. One reverse lookup replaces them all; it must also work for an archived epic and for an
  archive name that is not the original (rows 34, 41, 60).
- **Needs one named Slice:** 16 (the current one), 50 (the one being published into), 62 (Retro key),
  63 (branch), 79 (skill text).
- **No list needed (text only):** 33, 45, 48, 58, 75, 76, 81, 84, 85; they change when the
  vocabulary changes.

## Not found / limits

- A live check that the web renders nothing else from the name was not run (static read only).
- `.aged-out` epics were not walked; they hold one-offs only (`tickets/agedout.go:13-19`).
- The server's other stores that hold an epic name (queue file, runlog dirs) were located by code, not
  opened on disk.
