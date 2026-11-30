## Problem Statement

I can't see my one-offs. gx moves each one to an archive epic as soon as it finishes, gives it a new
number, and no web page lists it. From an epic or a Design I can't open its Retro. A Design's map is
not visible anywhere in the web UI. I only see its Destination in a popover and its images in a row
above the design chat.

## Solution

- A One-offs page in the sidebar's Epics menu, right after Backlog, lists every one-off of every
  project, newest first, with a status on each row, search and filters.
- Each epic page links to its own Retro. The Design page links to both Retros, and so does the
  archived Design view.
- A Map page renders the whole map with its images. "View map" opens it from every menu of a Design
  and of its implementation epic.
- A one-off keeps one number and one epic for life. A finished one-off stays in `one-offs` for 30
  days, then ages out into a folder for the month it was created (ADR 0053). Its address keeps
  working.

## User Stories

### One-offs page

1. As a person using the web UI, I want a "One-offs" item in the sidebar's Epics menu right after "Backlog", so that I can reach my one-offs from any page.
2. As a person, I want the page to list every one-off of every project, including child tickets, the tickets in `one-offs-archived` and aged-out ones, so that nothing I ran is hidden. The old one-offs under `.archive` are left out.
3. As a person, I want each row to show a status icon, the title, the project, the type, the creation time and a duration, so that I can scan what ran.
4. As a person, I want a row that is not from today to show a day label before its time, so that I can tell when it ran.
5. As a person, I want six statuses (Running, Queued, Needs you, Done, Cancelled, Draft), so that I know the state of each one-off.
6. As a person, I want a second line with the first line of the Result, or for Needs you the open question or else the pause reason, so that I can read the outcome without opening the ticket.
7. As a person, I want a finished row to show the agent's run time and a running row to show a ticking duration, so that I can see how long work takes.
8. As a person, I want every Scheduled run, "Run now" included, to show the type "scheduled", so that I can tell it from prompts I sent.
9. As a person, I want a click on a row's title to open the ticket page, so that I can read the whole ticket.
10. As a person, I want families ordered by the parent's creation time, newest first, with children indented under their parent, oldest first, so that related work stays together.
11. As a person, I want a child whose parent the search or a filter hides to show as a normal row, so that a match is never hidden.
12. As a person, I want the header to show the number of matching one-offs, loaded or not, so that I know how many there are.
13. As a person, I want 50 rows at first and a "Show 50 more" button, with no family split between two loads, so that the page stays fast.
14. As a person, I want a search that ignores case and matches the typed text in the title or the full Result, aged-out ones included, so that I can find old answers.
15. As a person, I want project, type and status filters that each allow several picks, so that I can narrow the list.
16. As a person, I want the search and filters kept in the page's URL, so that a reload or a shared link shows the same list.
17. As a person, I want the list to update by itself and keep the rows I loaded, so that I can watch work without reloading.
18. As a person with no one-offs, I want to read "No one-offs yet.", so that an empty page is clear.
19. As a person whose search or filters match nothing, I want "No one-offs match." with a "Clear filters" button, so that I can get the list back.
20. As a person on a phone, I want the search on its own line, the filters wrapped under it, and project, type and times under each title, so that the page fits my screen.
21. As a person or agent in a terminal, I want `gx server one-offs` to print the same list with the same search, filters and limit, so that the new server route has a CLI verb like every other route.

### One number, one epic, age-out

22. As a person, I want a finished one-off to stay in `one-offs` under the same address, so that links I saved keep working.
23. As a person, I want a `done` or `cancelled` one-off to leave `one-offs` 30 days after it finished, into a folder for the month it was created, so that the indexed store stays small.
24. As a person, I want Paused, Draft and every other unfinished one-off to stay in place, so that open work is never put away.
25. As a person, I want a one-off with child tickets to age out together with them, once all have been finished for 30 days, so that a family never splits across indexed and aged-out storage.
26. As a person, I want tickets already in `one-offs-archived` to keep their addresses and age out the same way, with nothing new going into that epic, so that old links work.
27. As a person, I want an aged-out address to work in the web ticket page, `gx tickets show`, `gx server one-off --wait` and the `gx evolve` note, with the same content and run history as before, so that age-out is invisible when I follow a link.
28. As a person, I want every write to an aged-out one-off refused, in the web and the CLI, and no action buttons on its ticket page, so that finished history can't change.
29. As a person, I want a new one-off to get a number above every number in any one-off folder and in every old `original_address`, everything under `.archive` included, so that an address is never given out twice.
30. As a person, I want a Schedule's last runs to include aged-out runs, so that rarely run Schedules keep their history.
31. As a person, I want the Stats page to count aged-out one-offs, so that age-out changes no number.
32. As a person, I want a ticket blocked by a one-off to stay unblocked after that blocker ages out, so that age-out never stops my work.
33. As a person, I want the Epics page's Finished cards and Recently finished to keep listing done one-offs that have not aged out, dated by when they finished, so that finishing work still shows up.
59. As a person, I want pause, relaunch, start over (even with `--force`) and `gx tickets set --status` refused on a done or cancelled one-off, so that finished work does not start again.

### Retro links

34. As a person on a design or implementation epic page, or any other epic page, I want a "Retro: <state>" button in the action row, before "Open implementation epic" or "Open design", so that I can open that epic's Retro.
35. As a person, I want the states queued, running, needs you and done to open the Retro's ticket page, so that I can read it at any stage.
36. As a person, I want a skipped or cancelled Retro to show "skipped" as a disabled button or dimmed text, so that I know none will come.
37. As a person, I want nothing shown for an epic with no Retro, so that pages stay clean.
38. As a person, I want a finished Retro to keep showing "done" after a later run is cancelled, and a second run to show while it is queued, running or needs me, then the newest result, so that the link is always the most useful one.
39. As a person with Retros turned off, I want existing Retro buttons and steps to still show, so that old Retros stay reachable.
40. As a person on the archived Design view, I want "Design retro: <state>" and "Implementation retro: <state>" buttons, and on any other archived epic page its own "Retro: <state>" button, so that archived work keeps its links.
41. As a person, I want an archived epic page to show only its own Retro when a live epic reuses its name, so that I don't open the wrong one.
42. As a person on the Design page, I want a "Retro" step after "Done" with "Design: <state>" and "Implementation: <state>" links, in the steps sheet on a phone, so that I see both Retros where I follow the Design.
43. As a person, I want the Retro step to appear only when a Retro exists, to leave the Design at "Done" and 100%, and to show a running mark until every Retro is done or skipped, so that it does not look like unfinished design work.
44. As a person, I want the Retro buttons and step to update with no reload, so that I can watch a Retro run.
45. As a person, I want a migration to remove stored Retro links that point to the wrong or an unopenable ticket, so that a Retro button never leads nowhere.
58. As a person, I want gx to refuse to archive a Design or epic while one of its Retros is queued, running or needs me, naming the Retro, so that I wait or cancel it and its result is never lost.
61. As a person, I want a Cancel button on the ticket page of a draft one-off and of one shown as error, so that a stuck Retro never leaves me unable to archive from the web.
62. As a person on the Cleanup page, I want an epic whose Retro blocks archive to show the reason and a link to the Retro in place of the Archive button, so that no button always fails.

### Map page

46. As a person, I want a "View map" action in every menu of a Design and of its implementation epic, archived or not (page menus, epic card menus, sidebar row menus, archived views), so that I can read the map from wherever I am.
47. As a person on the Design page, I want "View map" right after "Open design epic", so that it is easy to find.
48. As a person on an implementation epic with no map, I want no "View map" action, so that no menu item is dead.
49. As a person, I want the Map page to render every map section in file order as markdown, hiding empty or missing ones and the ticket list, so that I read the map as written.
50. As a person, I want the Initial prompt images as thumbnails in place of the `Images:` paths, opening the image viewer on click, so that I see the pictures.
51. As a person, I want the header with the map's name, the subtitle "Map" and a menu with the Design page menu's actions except "View map", so that the page behaves like the Design's other pages.
52. As a person, I want "Open design" and "Open implementation epic" on the Map page, the second hidden until that epic exists, so that I can move between the three pages.
53. As a person, I want ticket links in a live map to open that ticket's page, so that I can follow decisions.
54. As a person, I want the Map page to update by itself while a design session writes the map, so that I can read along.
55. As a person viewing an archived Design, I want "View map" to open the same Map page, with ticket links as plain text and both buttons going to the archived pages, so that I can still read it.
56. As a person, I want the image row removed from the top of the design chat, so that the chat has more room.
57. As a person on a phone, I want the Map page in one column with the epic page's action row, so that it fits my screen.

## Implementation Decisions

The design builds on commit `2a191643f` on `main` ("one-offs: stop the sweep deleting new
one-offs"). Names not fixed here (route paths, wire fields, the web address of the new pages, folder
names, the migration step name) are the implementer's choice.

### Storage and age-out

- The sweep stops moving a finished one-off on finish. Nothing new goes into `one-offs-archived`.
- The sweep becomes the age-out step. It moves a one-off from `one-offs` or `one-offs-archived` into
  a folder for the month in the ticket's creation time. No ticket loader that builds the index reads
  these folders. The layout keeps the two source epics apart, because both can hold the same ticket
  id.
- The 30 days count from the stored done or cancelled time. When a finished one-off has no such
  time, the sweep stamps it when it first sees the ticket. An old done ticket with only
  `completed_at` gets that time as its done time. When it has no creation time, the sweep
  uses the finish time for it.
- A family is a one-off and all its descendants. It moves when every member is finished for 30 days.
  Each member goes to the folder of its own creation month.
- A one-off whose run is still tracked stays. A ticket becomes due with no store change, so the sweep
  runs at server start and at least daily on an idle server.
- The move keeps the id, the address and all frontmatter, and takes the ticket's own log files with
  it. It rewrites no references.
- A move never deletes or overwrites a different ticket. It removes the source only when the copy in
  the month folder is the same ticket, so an interrupted move resumes. A clash leaves both files,
  logs one warning and retries with the existing back-off.
- Finished one-offs now stay in `one-offs` for 30 days. These are all the places that need a change
  for that, apart from the sweep above and the readers of aged-out one-offs below:
  - Cancel refuses a `done` or `cancelled` one-off, in the web and the CLI.
  - Pause and relaunch refuse a `cancelled` one-off, with the same kind of reason as a `done` one.
  - `gx tickets set --status`, in the address and file-path forms, refuses to move a `done` or
    `cancelled` one-off to `draft` or `open`.
  - Start over refuses a `done` or `cancelled` one-off with the same kind of reason, even with
    `--force`.
  - The live one-off cards skip finished tickets, also while the one-offs root stays queued.
  - Finished cards and Recently finished date a done one-off by its done time, with `completed_at`
    as the fallback for old archived ones, never by file time. A cancelled one never counts. An
    aged-out one is in neither list.
- The TUI queue header counts and the Progress chat message must leave finished one-offs out. The
  Progress chat message counts done and cancelled tickets today, so it needs a fix. Go tests pin both.
- The `one-offs` epic page now lists finished one-offs in its Done group until they age out, and its
  counts, agent time and cost include them.

### Reading aged-out one-offs

- One reader in the tickets layer lists and finds aged-out one-offs. All callers use it: the
  One-offs list, ticket resolution, new-number allocation, Schedule last runs, Stats, the token
  ledger's ticket attribution, blocker resolution and store migrations. Callers do not walk the month
  folders on their own.
- It reuses the loader's file cache, so repeated list requests do not parse unchanged files again.
- Ticket resolution covers the current address and, as today, an old `original_address`. The web
  ticket detail returns the same body, stats, run history and related family tickets, with no actions.
- Every write path refuses an aged-out ticket with one stable reason that says the one-off is
  finished. This covers address and file-path forms of the CLI, server writes, and adding a child
  under it.
- A new number is one above the highest number in `one-offs`, `one-offs-archived`, every month folder
  and every one-off address in `original_address` values and `- original:` Resolution lines.
  Everything under `.archive` counts too: the ids in its `one-offs` and `one-offs-archived` folders,
  numbered name-clash forms such as `one-offs-2` included, and the addresses any archived ticket
  names.

### One-offs list route and page

- A new read route does search, filtering, ordering and paging on the server. Its CLI verb is
  `gx server one-offs`, with `--search`, repeatable `--project`, `--type` and `--status`, `--limit`
  and `--json`.
- The answer carries the total match count, the project and type options present among all one-offs,
  and per row: address, parent, title, project, type, status, second line, creation time, and either
  the recorded run time or the claim time of a running row.
- Status mapping, from the ticket's stored status: `claimed` is Running; `open`, blocked and waiting
  under a queued root included, is Queued; `paused` (a failed run included) is Needs you; a claimed
  ticket with a permission prompt waiting is Needs you; a ticket file gx can't read as valid is Needs
  you, as on the Epics page; `done`, `cancelled` and `draft` map to Done, Cancelled and Draft.
- A ticket file gx can't read has no creation time, parent or type. Its row sorts and gets its day
  label from the file's modification time, uses the file name as its title and shows "ticket file
  format is invalid" as its second line.
- Second line: for Needs you, the open question, else the pause detail the Epics card shows. A row
  with only a permission prompt has none. Other rows show the first non-empty Result line, or no
  second line.
- Duration: a Done or Cancelled row shows the recorded run time, or nothing when none is recorded. A
  Running row ticks from its claim. Other rows show none.
- Type is "scheduled" when the ticket carries a Schedule's dedupe key, from any machine. Otherwise it
  is the ticket's own type.
- Values within one filter combine with OR. The search and the three filters combine with AND.
- Order and paging work on families. Roots sort by creation time, newest first, and Running or Needs
  you rows are not pinned. A ticket whose parent does not match is a root of its own. Siblings sort
  oldest first. A page ends only between families, so it may hold more than the limit.
- Live updates use the existing event stream. A refresh asks for as many rows as are loaded.
- The page follows the web conventions: it repaints from the `sessionStorage` copy after a reload
  and shows the centered spinner before it has data. The button is hidden when nothing more matches.

### Retro links

- The epic detail and archived epic detail answers carry the epic's Retro: its state and ticket
  address, or nothing. A map's detail also carries the implementation epic's Retro.
- One server function decides it, in this order. An unfinished one-off in `one-offs` whose dedupe key
  is `evolve:<project>/<epic>` gives queued (open or blocked), running (claimed) or needs you
  (paused, draft, or a permission prompt waiting). Else a stored `evolve_ticket` gives
  done, even when `evolve_skipped` is also set. Else `evolve_skipped` gives skipped. Else nothing.
- An archived epic with a live namesake gets only its stored stamps.
- Whether Retros are enabled plays no part.
- With no implementation epic, only the design Retro shows.
- The Design page's Retro step is a sub-row step in the shared stepped frame. It is not a design
  step, it does not count as progress, and no `design_step` value is added.
- A change to a Retro ticket refreshes the epic pages that show it.
- Archive refuses, with one stable reason, while an unfinished one-off in `one-offs` has the Retro
  key of the epic, or of either epic of a Design. This covers the web, the CLI and the dry run. The
  message names the Retro and says to wait for it or cancel it. A finished Retro no longer blocks
  once its stamp is written. A Retro result lost before this ships is not repaired.
- Archive never succeeds between a Retro's finish and its stamp. A Retro counts as unfinished while
  the run registry still tracks it, because the run is dropped only after the stamp. Cancel writes
  the status and the stamp under the lock that archive's check holds.
- Every status that blocks can be cancelled from the Retro's ticket page. For that, the page also
  offers Cancel on a `draft` one-off and on one shown as error. The server's cancel already accepts
  both. A ticket file gx can't parse gets no Cancel: it can't be rewritten, and it has no Retro key,
  so it blocks no archive.
- The cleanup report gives an epic whose Retro blocks archive no Archive action. It gives the same
  reason and the Retro's address, and the Cleanup page shows them with a link to the Retro's ticket
  page.

### Migration

- One new migration step repairs live and archived epics. A link is broken when `evolve_ticket`
  points to a ticket whose dedupe key is not that epic's own Retro key, or one the web cannot open.
  Targets under `.archive`, missing targets and ambiguous old addresses are unopenable. Old addresses
  that resolve through `original_address` are fine. For an archived epic renamed on a name clash,
  the key with its old name also counts as its own.
- The step removes `evolve_ticket`, and `evolve_skipped` if present, and keeps `evolved_at`. The
  epic then shows nothing and `gx evolve all` does not offer it again. It restores no ticket. A
  second run changes nothing.
- No frontmatter field or enum value is added, so no other schema step is needed.

### Map page

- A map is read from the live store or from `.archive`, with its images. The existing map image routes
  must serve archived maps too.
- A live view pairs with the live map and an archived view with the archived map. Each falls back to
  the other when only one exists. The server tells the web whether an implementation epic has a map.
- "View map" is one entry in the web's action registry, in the open group, so page, card, sidebar
  row, archived and palette menus get it from one place.
- The map's sections, in file order, are part of the epic detail and archived epic detail answers.
  There is no new route for them.
- The Map page's menu holds the Design page menu's registry actions for that Design, or the archived
  view's actions for an archived one. It has no agent block or session list, because it has no chat.
- The body is a column at most 860px wide. Ticket links in both forms, `project:epic/NN` and a
  sibling `issues/NN-name.md`, open the ticket page on a live map and are plain text on an archived
  one. Other links render as on the epic page.
- The map image row component and its use on the Design page are removed.

### Pauses

No new pause kind and no new way into an existing one.

## Testing Decisions

A good test checks what a person or a caller sees: a route's answer, a command's output, the files in
the store, the rendered page. It does not check which function ran.

- The main seam is the server's HTTP routes through the server test fixtures: the list (statuses,
  second line, ordering, paging, search, filters, aged-out rows), epic detail Retro states, ticket
  detail and write refusals for aged-out tickets, and map reads.
- Age-out is tested through the existing sweep entry that takes a clock: the 30-day edge, families,
  tracked runs, missing times, an interrupted move and a clash. Prior art is the one-off sweep tests.
- Number allocation, blocker resolution and the shared aged-out reader get Go tests beside the
  existing allocation and original-address tests.
- The migration step is tested on a store fixture like the other migration steps.
- CLI behaviour uses the cmd test fixtures, including the route to verb parity test.
- Page rendering is vitest: the One-offs page, the Retro button and step, the Map page, the menus.
- Playwright coverage extends existing flows where it can. Two journeys need a new flow each: the
  One-offs page and the Map page. The flow budget in `playwrightguard` goes up by 2, each with its
  "(+1)" reason. The One-offs page flow needs a real server for live updates, paging and aged-out
  rows. The Map page flow needs one for live map updates, archived image routes and the image viewer.

## Verification

New fixture scenarios, each an implementation task:

- `one-offs-page`: two projects plus `scratch`; one-offs in all six statuses; a Scheduled run; a
  parent with a child; more than 50 families; a title-only and a Result-only search word; finished
  one-offs older than 30 days in `one-offs` and `one-offs-archived`, which the server ages out at
  start; a recent finished one in `one-offs-archived`; one under `.archive`; a Schedule whose only
  runs are old; an epic whose Retro aged out; a ticket blocked by an old one-off; a Paused and a
  Draft one-off older than 30 days; a family whose members all finished more than 30 days ago, with a
  child created in the month after its parent. Shape `empty` has no one-offs.
- `retro-links`: one Design with implementation epic per state (queued, running, needs you, done,
  skipped, none), done plus a second run, done then cancelled, Retros turned off, an archived Design
  with both Retros, an archived epic with a live namesake, a finished and merged epic whose Retro is
  queued, one whose Retro is a draft, and broken links seeded before the first server start.
- `map-page`: a live and an archived Design whose maps have every section, images, and both ticket
  link forms; one Design with no implementation epic; an implementation epic with no map.

New flows: "One-offs page" and "Map page". The implementer takes the next free numbers in
`webui/e2e/CATALOG.md`. Commands below run against the temporary server of the named scenario.

Menu and rows (stories 1 to 9)

- Run: 203 (its Epics menu step now expects "One-offs" right after "Backlog"); new "One-offs page" flow on `one-offs-page` for rows, day labels, statuses, second lines, a ticking duration, "scheduled" and opening a ticket. Mock states `list-desktop`.
- `gx server one-offs --limit 500 --json`: exit 0; holds every seeded one-off including aged-out and `one-offs-archived` ones, not the `.archive` one; each row's status, type, second line and times match the seed.

Order, count and paging (stories 10 to 13)

- Run: the new flow: indented child, a filtered-out parent leaving a normal child row, header count, "Show 50 more". Mock states `list-desktop`.
- `gx server one-offs --json`: the total equals the seeded count; at least 50 rows; parents precede their children; no child of a listed parent is missing at the page end.

Search, filters and live updates (stories 14 to 19)

- Run: the new flow: a different-case search for the Result-only word of an aged-out one-off, two picks in each filter, reload keeps the URL's filters, `gx server one-off "ping" --project demo` adds a row with the extra rows still loaded, "Clear filters", then shape `empty`.
- `gx server one-offs --search <WORD> --project demo --project scratch --status done --json`: only matching rows, and the total matches.

Phone (stories 20 to 20)

- Run: the new flow at 390px, no sideways scroll. Mock states `list-phone`.

CLI verb (stories 21 to 21)

- `gx server one-offs`: exit 0, one line per row. `--help` lists `--search`, `--project`, `--type`, `--status`, `--limit` and `--json`.

Age-out (stories 22 to 26)

- After start, `gx server snapshot --json` holds the recent finished one-offs under their original addresses and none of the old finished ones. The old Paused and Draft one-offs and a family with a recent or open
  member are still there. The old family is gone.
- `gx server one-off "ping" --project demo --wait`: exit 0, and `gx tickets show <address>` then reads it under `demo:one-offs/<NN>`; `gx tickets show demo:one-offs-archived --brief` lists no new ticket.
- The month folders hold each aged-out ticket and its log under its creation month, the old family's
  parent and child in two different folders.

Aged-out links, writes and numbers (stories 27 to 29)

- `gx tickets show demo:one-offs/<OLD>` and the same for an old `one-offs-archived` address: exit 0, prints the Result.
- `gx evolve run demo:<epic with aged-out Retro>`: non-zero, the note names that address.
- `gx tickets set demo:one-offs/<OLD> --status open`, the file-path form of the same, `gx server tickets cancel demo:one-offs/<OLD>` and adding a child under it: each non-zero with the finished reason, and the file is unchanged.
- `gx server one-off "ping" --project demo --json`: its number is above every seeded number, month folders, `.archive` and `original_address` included.
- Run: the new flow opens an aged-out row; the ticket page shows body and run history and no action button.
- Go tests cover the `--wait` lookup of an aged-out address, which a fixture can't reach in real time.

History readers (stories 30 to 33)

- `gx schedules show demo:<old schedule> --json`: lists the aged-out runs with addresses and results.
- `gx server stats --json`: every one-off figure counts the seeded aged-out one-offs. A Go test pins
  equal Stats output before and after one sweep.
- `gx server tickets detail <dependent> --json`: not blocked.
- `gx server epics --all-finished`: lists recent done one-offs, no cancelled and no aged-out one.
- Run: 2 and 16, whose one-off card steps still pass.

Retro buttons (stories 34 to 39, 41 to 41)

- Run: 50 extended on `retro-links`: each state's label, which ones open the ticket page, the disabled skipped button, nothing for none, the second-run and cancelled cases, the Retros-off case and the namesake.
- `gx server epics detail demo:<epic> --json` and `gx server epics archived-detail demo:<epic> --json`: Retro state and address as seeded.

Archived and Design page links (stories 40 to 40, 42 to 44)

- Run: "Bulk actions" Archive part, updated for the new buttons, plus a step on `retro-links` for the archived Design; the design-page flows extended for the Retro step, its mark, 100% progress, the phone steps sheet at 390px, and a label change after `gx server tickets cancel <queued retro>` with no reload.

Retro link repair (stories 45 to 45)

- On `retro-links`, after start, `gx server epics detail` shows no Retro for each broken seed; each epic file keeps `evolved_at` and has no `evolve_ticket`; a good link through an old address remains. `gx tickets migrate "$(gx tickets root)" --dry-run` reports no further change to a Retro field.

View map menus (stories 46 to 48)

- Run: the design-page "menu before Start" test (now includes "View map" after "Open design epic"), 128, 18 and the "Bulk actions" Archive part, updated for the new menu item; the new "Map page" flow opens it from an epic card, a sidebar row, both epic pages and an archived view, and finds none on the implementation epic with no map. Mock states `menu-design-page`, `menu-impl-epic`.

Map page content (stories 49 to 54)

- `gx server epics detail demo:<map> --json` and `gx server epics archived-detail demo:<archived map> --json`: both hold the map's sections in file order.

- Run: the new "Map page" flow on `map-page`: section order, hidden empty sections, no ticket list, thumbnails and viewer, menu items, buttons with and without an implementation epic, both link forms, and a change to the map file appearing with no reload. Mock states `map-page-desktop`.
- `gx designs images list demo:<map>`: exit 0, lists the seeded images.

Archived map, image row and phone (stories 55 to 57)

- Run: the new "Map page" flow on the archived Design: plain-text links and archived targets; the Design page has no image row; 390px has one column and no sideways scroll. Mock states `map-page-phone`.
- `gx designs images list demo:<archived map>`: exit 0, lists the images.

Archive during a Retro (stories 58 to 58)

- On `retro-links`, `gx server epics archive demo:<epic with queued Retro> --yes`: non-zero, the reason names the Retro, and the epic is still live. After `gx server tickets cancel <that Retro>`, the same command succeeds and `archived-detail` shows "skipped". Go tests cover running and needs you, both halves of a Design, and an archive tried between the finish and the stamp, for a run that ends and for a cancel.

Cancel button and Cleanup page (stories 61 to 62)

- Run: 198 stays green. 50, extended on `retro-links`, opens the draft Retro's ticket page, cancels it with the button, and then archives its epic. A vitest covers the button on a draft and on an error one-off.
- `gx server cleanup --project demo --json` on `retro-links`: the epic with the queued Retro has no archive action and gives the reason and the Retro's address. A vitest covers the page's reason and link.

Finished one-offs that stay (stories 59 to 59)

- `gx server tickets pause demo:one-offs/<CANCELLED> --reason x` and `gx server tickets retry demo:one-offs/<CANCELLED>`: each non-zero, and the file is unchanged. A Go test covers the relaunch route.
- `gx tickets set demo:one-offs/<DONE> --status open`, the same with `draft` on `<CANCELLED>`, and the file-path form: each non-zero, and the file is unchanged.
- `gx server tickets start-over demo:one-offs/<DONE> --force --reason x` and the same for `<CANCELLED>`: each non-zero with the finished reason, and the file is unchanged.
- Go tests pin that the TUI queue header counts and the Progress chat message leave finished one-offs out.

**Mock states**

- `$(gx tickets root)/one-offs-page/mocks/01-one-offs-page-mock.html` · list-desktop · 1000 px ·
  `one-offs-page` · header, filters, list, row-running, row-queued, row-needs-you, row-done,
  row-child, row-cancelled, show-more
- `$(gx tickets root)/one-offs-page/mocks/01-one-offs-page-mock.html` · list-phone · 390 px ·
  `one-offs-page` · header, filters, list, row-running, row-queued, row-needs-you, row-done,
  row-child, row-cancelled, show-more
- `$(gx tickets root)/one-offs-page/mocks/02-map-panel-mock.html` · map-page-desktop · 1440 px ·
  `map-page` · header, open-buttons, map-body, thumbnails
- `$(gx tickets root)/one-offs-page/mocks/02-map-panel-mock.html` · map-page-phone · 390 px ·
  `map-page` · header, open-buttons, map-body, thumbnails
- `$(gx tickets root)/one-offs-page/mocks/02-map-panel-mock.html` · menu-design-page · 1440 px ·
  `design-images` · menu, view-map
- `$(gx tickets root)/one-offs-page/mocks/02-map-panel-mock.html` · menu-impl-epic · 1440 px ·
  `design-images` · menu, view-map

## Out of Scope

- TUI changes. The web UI is primary.
- The old one-offs under `.archive`. They do not show on the One-offs page.
- Renumbering or moving back tickets in `one-offs-archived`. A one-off submitted before this ships
  may share an old number, and that old address stays ambiguous.
- Restoring tickets that the deletion bug removed, from git history or elsewhere.
- The deletion bug itself, already fixed on `main`.
- Adding a log or transcript view to the ticket page.
- The map shown inline on the Design page or the archived view.

## Further Notes

- The One-offs page mock shows a start time. The decision is the creation time.
- The Map page mock holds sample map text and images. On a phone its stacked buttons are
  approximate. Use the epic page's action row.
- Retro links have no stored mock.
- The glossary terms are One-off, Aged-out one-off, Retro, Map epic, Map page and Archived epic.
