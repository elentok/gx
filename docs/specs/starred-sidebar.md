# Starred sidebar rows

## Problem Statement

The sidebar lists many rows: Designs, epics, chats, Design drafts and chat drafts. I cannot mark the few I care about, so I scan the whole list every time. I use gx on more than one machine, so a mark must follow me. Space in a row is tight, so the mark cannot add noise to a row that already shows a ring, a status and a menu button.

## Solution

I can **Star** a row. A **Starred** row shows a filled amber star in the place where the "..." menu button normally sits. Pressing the star opens the row's menu. Pointing at the row (or focusing inside it) swaps the star for "...". Nothing else about the row changes, and the row stays where it is.

Star and Unstar are two registry actions, so they appear in every menu that reads the registry. They share one chord, `s`. The server stores the mark next to the On hold marks, so every machine shows it. The Jump palette, the epics list cards and the page headers show the star too, and the palette gets a "Starred" section at the top.

## User Stories

1. As a person with a long sidebar, I want to Star a row from its "..." menu, so that it stands out from the others.
2. As a person, I want to Unstar a Starred row from its menu, so that I can drop a mark I no longer need.
3. As a person, I want a Starred row to show a filled amber star in the menu-button slot, so that I can spot it without any extra width in the row.
4. As a person, I want pressing the star to open the row's menu, so that I never lose access to the row's actions.
5. As a mouse user, I want the star to turn into "..." when I point at the row or focus inside it, so that the menu button looks as it does on every other row.
6. As a phone user, I want the star always visible on a Starred row, since a phone has no hover, and I want it to be a real button named like the menu button, so that I can still reach the menu and assistive tools read it correctly.
7. As a keyboard user, I want the Alt+n row number to replace the star while I hold Alt, as it replaces "...", so that numbered jumping still works on Starred rows.
8. As a person, I want the mark to stack with current, selected, On hold and unread rows without a new tint, ring or border, so that every existing look stays readable.
9. As a person, I want a Starred row to stay in its place in the sidebar order, so that the list does not jump when I star something.
10. As a person with several machines, I want a star I set on one machine to show on the others, so that I star once.
11. As a person, I want Star on Design drafts, chat drafts, chats, Designs and epics, so that every kind of top-level row can be marked.
12. As a person, I want nested agent rows, judge rows, "waiting follow-ups" rows, Queue agents, Fix agents and ticket cards to have no Star, so that the mark stays on the things I choose to track.
13. As a person, I want starring an epic that belongs to a Design to star the Design, so that its card, its row and its page all agree (as On hold does).
14. As a person, I want Star and Unstar on the Leader chord `s`, so that I can star the open page's item from the keyboard.
15. As a person, I want the Chord box to list "Star" or "Unstar" (never both) right after "Move to workspace", so that the row says what the chord will do.
16. As a person, I want Focus sidebar on Leader then `b` and the big prompt box on Leader then Shift+`B`, so that `s` is free for Star. I accept relearning the two keys.
17. As a person, I want the labels and availability rules of Focus sidebar and Big prompt box to stay the same, so that only the keys move.
18. As a person, I want the star in the "..." slot of Jump palette rows, so that I can tell Starred items while I search.
19. As a person, I want a "Starred" section at the top of the Jump palette that lists Starred rows from every workspace, even with an empty filter, so that I can jump to them at once.
20. As a person, I want a Starred row from another workspace in that section to keep its workspace name, so that I know where it lives.
21. As a person, I want a Starred row to show once in the palette, so that I do not see it twice.
22. As a person, I want the section to list the active workspace's rows first and then the other workspaces in workspace order, and inside each group to keep the old section order (Designs, Design drafts, Chat drafts, Epics, Chats, then the rest), so that the order is predictable.
23. As a person, I want On hold, Ready to design and Finished rows that I starred to move into the Starred section too, so that the section is complete.
24. As a person, I want the same star on the epics list cards, with the same hover swap, so that the Epics page agrees with the sidebar.
25. As a person, I want a small filled amber star next to the title on the Design page, the live Map page, the epic page, chat pages and draft pages, so that I know the open item is Starred.
26. As a person, I want Star and Unstar in the menu of each of those pages and in the command palette's list for the open page, so that I can change the mark where I am.
27. As a person, I want no Star in the multi-select bar, so that the bar stays as it is.
28. As a person, I want a Design draft's star to move to the Design when I start it, so that starting does not lose my mark.
29. As a person, I want a chat's star to be copied to the Design when the chat becomes a Design, so that the mark follows the work and the chat keeps its own mark.
30. As a person, I want a chat draft's star to move to the chat when I start it, so that starting does not lose my mark.
31. As a person, I want a Design that is replaced by Promote to keep its star, so that the mark survives.
32. As a person, I want Archive to clear the star, and an unarchived epic to come back unstarred, as with On hold, so that old work does not keep a mark.
33. As a person, I want the star to go when its chat is gone, its draft is deleted or its epic or Design no longer exists, so that no dead mark stays on disk.
34. As a person, I want a held Design or epic to be Starrable, so that the two marks are independent.
35. As a person using two machines at once, I want starring an already Starred item (or unstarring one that is not) to succeed without an error, so that a stale menu does no harm.
36. As a person, I want the star to survive a server restart, so that the mark is lasting.
37. As a maintainer, I want the glossary to define "Starred" and "Star" and to say they are unrelated to Pinned charts, so that the words stay clear.
38. As a maintainer, I want the changelog to record the two chord moves, so that people who learned `b` and `s` can find out why they changed.

## Implementation Decisions

### Mark and storage

- The mark belongs to the item, not to a workspace or a machine. The server keeps the Starred keys in the same file and store as the workspaces and the On hold marks, in a new list named `starred` next to `held`. An older file with no `starred` key loads as nothing Starred.
- The key is the same row key the workspace store uses: the Design or epic address, the chat's session id, and the draft membership keys. A Slice epic's key maps to its Design's key before it is stored or read, exactly as On hold does, so a Design and its Slice epics share one mark.
- Writes go through the store's one write path: a write that changes nothing writes nothing and sends nothing, and a real change sends the workspaces-changed event, after which the web fetches its data again. Star and Unstar are idempotent: starring a Starred key or unstarring one that is not Starred succeeds with no change.
- Only keys the store accepts for membership can be Starred. A One-off card, a Follow-ups card, a Queue or Fix agent, a ticket, a nested or managed agent and an unknown key are refused with a refusal result and a stable reason, in the manner of Move. The reason names are the implementer's choice.
- The store prunes dead keys on every rescan, as it does for holds. Epic and Design keys go when the epic or Design no longer exists (a Design that Promote has deleted and not yet created again keeps its key, as its membership does). A chat's key goes only when the chat is removed, never when its agent session exits: an exited chat stays in the sidebar, so it keeps its star, also across a server restart. The store gets a star clear that is separate from membership removal, and only the session-removed path calls it. A draft's key goes where the draft's membership goes when the draft is deleted or started.

### Server route

- Two new routes, one to Star and one to Unstar, take a list of targets in the same shape Move takes and answer one result per target, in argument order, with refusals as results, not HTTP errors. A refused target does not stop the others.
- They are web-only browser writes behind the web login, with no CLI verb, as the map says web only (ADR 0028 allows it for a browser-only write; the Stats pin write is the precedent). They are listed with the other web-only routes, and the route names and refusal reasons are public contract once shipped. The implementer picks the names.
- There is no command-line, TUI or agent surface for Star.

### What the web reads

- The server decides whether a row is Starred, so the web never repeats the Slice-to-Design mapping. Every row shape the web reads carries a Starred flag: Design and epic cards in the epics list, chat placements, Design draft rows and chat draft rows. The field names are the implementer's choice.
- Design and epic cards outside every workspace (One-off, Follow-ups) and nested agents never carry the flag.

### Registry actions

- Two new actions, "Star" (id `star`) and "Unstar" (id `unstar`), are in the registry. Their availability rules exclude each other, as Hold and Take off hold do, and are the same as Move's: a Design or epic in a workspace, a plain chat, a Design draft or a chat draft. A Design or epic that is archived is not offered either. Labels never change.
- They sit in the "edit" group right after "Move to workspace". The implementer renumbers the group's orders, because the registry rejects two actions with one order. This also sets their place in the Chord box.
- Both carry the chord `s`. The registry's list of entity chord letters gains `s` once, in registry order (so `r w s m a y x`, with Archive's and Unarchive's shared `a` where it already is). They have no multi-select bar rule, so the bar's list is unchanged.
- The entity the registry reads gets a Starred flag, filled by every place that builds an entity: the sidebar row, the Jump palette row, the epics list card, the Design page, the live Map page, the epic page, the chat page, both draft pages and the open-page list in the command palette.
- Running Star or Unstar calls the new route for the one key and shows a refusal the way Move does.

### Chord renames

- Star and Unstar: Leader then `s`.
- Focus sidebar moves from `s` to `b`. Big prompt box moves from `b` to `B` (Shift+B). `B` and `b` are two chord keys, as `C` and `c` already are. Labels, availability rules and the "shows on every page" rule of Big prompt box do not change. App chords must still never reuse an entity chord letter, so neither may use `s`.
- Every place that names the old keys is updated. This covers: the chord table and its comments; the sidebar key and next/previous comments that name the `s` chord; the unit tests for the chord table, Chord box order and Leader chords; the registry's chord letter test; the glossary entries for the Leader key, the Chord box and the big prompt box; the Big prompt box spec; the e2e catalog entries for the Chords and vi box flows and the flows behind them (the vi box flow presses the Big prompt box chord and reads its Chord box row); and the changelog entry. The TUI's own leader keys are unrelated and stay.
- The e2e catalog line that lists a chat's own chords gains `s`, and the line that says a Design page and a Queue agent show only Copy ID gains `s` for the Design page. Star shows on a Queue agent page never.

### Look: the star in the menu slot

- A Starred row shows a filled star in the amber of the "waiting" status tone, in the slot where "..." sits (36px, 40px on a phone). It is a real button with the same accessible name as the menu button, and it opens the same menu. The implementer may name a dedicated token for the amber.
- Pointer over the row (or focus inside it) swaps the star for "...". The star of a row that is not hovered is always visible, so it does not follow the hover-reveal rule of "...". On a touch screen both are always visible, and the star replaces "...".
- An unmarked row keeps today's "..." behaviour. While Alt is held the row number replaces the star.
- No tint, ring, border or other change is made to a Starred row. The look is dark only, as the sidebar tokens have one value set. The mock was built from the source, not from the running app, so row heights and icons are approximations.
- The same star, with the same swap rule, shows in the Jump palette row slot and on epics list cards. On a card or palette row the swap follows the pointer over that row or card.
- Pages show a small filled amber star right after the title, in the header's inline area, on the Design page, the live Map page, the epic page, chat pages and draft pages. It is a mark, not a button. An archived epic or map never shows it, because Archive clears the star.

### Sidebar rows

- A row's order, group and section never depend on the star. A held Starred row stays in On hold. Nested agents, judge rows and waiting follow-ups rows are not Starrable and show no star.
- The select mode checkbox, the number and the chevron are unchanged. The star only replaces "...".

### Jump palette

- A new section "Starred" is first. It lists every Starred row the palette can build, including Designs, epics, chats, Design drafts, chat drafts and rows that were in On hold, Ready to design, Finished, Agents or "Needs you elsewhere" (the one other-workspace section that shows with an empty filter), even when the filter is empty. A row from a workspace other than the active one keeps its workspace name. Starred rows leave their old section, so each shows once.
- Order: rows of the active workspace first, then the other workspaces in workspace order. Inside each group, rows keep the old section order: Designs, Design drafts, Chat drafts, Epics, Chats, then the rest (Needs you elsewhere, other workspaces, On hold, Ready to design, Finished, Agents).
- Palette rows keep their own menus. Pressing the star opens the row's menu as a modal, as "..." does today.

### Carry-over

The mark moves with the item, in the same way membership does:

- A Design draft starts a Design: the star is read before the draft is dropped and put on the new Design.
- A chat becomes a Design: the star is copied to the new Design. The chat session is not ended by the conversion, so the chat keeps its own star, as it keeps its workspace membership. The server reads the star by the chat's session id straight from the store (not through `WorkspaceOfSession`, which reads Default once the session has exited), and only when the source is a chat, not a Design, Queue or Fix session. It sets the star after the new Design is in the index, next to where the Design's workspace is set, because a rescan before that would prune the key. A Design draft that starts reads its star before the draft's membership is removed.
- A chat draft starts a chat: the star moves to the new session. It is read before the draft's membership is removed, then set on the new session.
- Promote replaces a Design with the same address: the mark stays, because the key stays and the prune keeps a key whose promote copy is pending.

If the target no longer exists when the star is set, nothing is set and nothing breaks.

### Archive

- Archive clears the star of each half it moves, in the same step that takes the hold off. Unarchive does not restore it.

### Glossary

- `GLOSSARY.md` gets a "Starred" entry: the mark the person puts on a sidebar row, a card or a draft so it stands out; the server keeps it for every machine; it does not move the row; "Star" and "Unstar" are the two actions. It avoids favorite, bookmark, pin and highlight. It says it is unrelated to Pinned charts. The Pinned chart entry stays as it is. The Leader key, Chord box and big prompt box entries change to the new keys. No ADR: the choice is easy to reverse and has no real trade-off.

## Testing Decisions

A good test checks what a person or a client can see (rows, menus, chords, the stored state, results), not how the code is built.

Seams:

1. **The server's workspace store and its HTTP routes, through the server test harness.** One seam covers the stored mark, refusals, idempotence, Slice mapping, prune, Archive's clear, carry-over from a draft and a chat, and restart persistence. Reason: the rules live in the server, and the harness already starts a real store with a real directory. Prior art: the On hold tests, the Move route tests, the workspace store tests and the Stats pin write tests in the server's workspace and stats packages.
2. **The registry and the chord table, in Vitest.** Covers availability rules, the exclusion of Star and Unstar, the chord letter list, the order in the Chord box, the new `b` and `B` keys, and the no-clash test. Reason: these are pure rules the registry already tests. Prior art: the registry and chord table tests, the Chord box order test.
3. **One Playwright flow on the fixture server**, which covers the look (all Mock states), the swap, the phone, Alt, the palette section, cards, page stars, the Chord box, and a second browser context as "another machine". Reason: only a browser shows the look and the cross-surface agreement. The flow budget is small, so it is one flow. Prior art: the Chords flow, the Sidebar rows flow and the Jump flow, and `gx-ui-check` for scenarios.
4. The sidebar model and the palette builder are covered at seam 2 as plain functions (the starred row keeps its order; the palette order), because they are pure.

New seams: none beyond these.

New e2e flows: 1

## Verification

Each entry runs against a temporary gx server after the epic is built. The route is web-only, so there is no CLI verb; server checks go through the browser flows and a second browser context, or through the web route in the server's own tests.

Sidebar look and menu (stories 1 to 9, 11, 12, 34)
- Flows to run: the catalog's Sidebar rows flow and the Workspaces flow, scenario `workspaces`, 1280px mouse.
- Checks: open the "..." menu of a Design, an epic, a chat, a Design draft and a chat draft; each lists "Star" in the "edit" group right after "Move to workspace"; pick it; the row now shows the filled amber star in the menu slot and no other change, and sits at the same place in the list. Pressing the star opens the same menu, which now lists "Unstar" and not "Star". Pointer over the row shows "..." in place of the star; moving away brings it back. Alt held shows the row number over the star. A current row, a selected row (select mode), an On hold row and an unread row, each Starred, show the star plus their own look. Star a held Design: it stays in On hold with the star. A nested agent, a judge row, a waiting follow-ups row and a Queue or Fix agent menu offer no Star.
- Mock states: `desktop`, and `phone` at 390px with touch, where the star shows with no hover and the button's accessible name is "More actions".
- New flow to write: the "Starred rows" flow (scenario `workspaces`, 1280px and 390px), which stars rows through the menu and covers all of the above. It becomes an implementation ticket.

Another machine, persistence and refusals (stories 10, 35, 36)
- Flows to run: the new "Starred rows" flow with a second browser context on the same server.
- Checks: star a chat in context A; context B shows the star without a reload. Unstar in B; A drops it. Send Star twice for one key (two stale menus); both succeed and the row stays Starred once. Restart the server; the star is still there. The server's own test posts Star for a One-off ticket key, a Queue agent session id and an unknown key and gets a refusal result for each, in argument order, with the other targets of the same request done.
- New scenario step to write: a second browser context in the "Starred rows" flow and a server restart step.

Chords (stories 14 to 17)
- Flows to run: the catalog's Chords flow and the vi box flow, scenario `workspaces`.
- Checks: on a chat page the Chord box lists `r`, `w`, `s` "Star", `m`, `y`, `x` in that order, then a separator, then `c`, `C`, `d`, `b` "Focus sidebar", `B` "Big prompt box". Leader then `s` stars the chat and the box then reads "Unstar"; Leader then `s` again unstars it. Leader then `b` moves keyboard focus into the sidebar (opening it first when closed). Leader then Shift+`B` doubles the prompt box and the Chord box then reads "Normal prompt box". Leader then plain `b` no longer toggles the prompt box. A Design page shows `s`; a Queue agent page shows no `s`. A search of the web app, docs, specs, e2e and glossary for the Big prompt box and Focus sidebar chords finds no old key.
- Flows to update: the Chords flow, the vi box flow and their catalog entries, for the new keys and the added `s` row.

Jump palette (stories 18 to 23)
- Flows to run: the catalog's Jump flow, scenario `workspaces`, 1280px mouse.
- Checks: with a Design, an epic, a chat, a Design draft and a chat draft Starred across two workspaces, one of them held and one finished, open the palette with an empty filter; the first section is "Starred" and lists the active workspace's rows first and then the other workspaces' rows in workspace order, in the order Designs, Design drafts, Chat drafts, Epics, Chats, then the rest; a row of another workspace names its workspace; each Starred row shows the amber star in its slot; none of them shows again in another section. Pressing the star opens the row's menu as a modal. Typing a filter that matches a Starred row keeps it in "Starred" only. The filter applies to the Starred section like any other section: a Starred row that does not match hides, and the section hides when no row matches.
- New flow to write: a step in the "Starred rows" flow for the palette.

Epics list, pages and menus (stories 13, 24 to 27)
- Flows to run: the catalog's Epics flow, Design page flow and epic page flow, scenario `workspaces`.
- Checks: an epics list card of a Starred Design shows the amber star in its menu slot, swaps to "..." under the pointer, and opens the same menu. A Starred Design's Design page, live Map page, epic page, chat page and both draft pages show a small filled amber star right after the title and not a button; each page's "..." menu lists Unstar, and the command palette's list for the open page lists Unstar. An unstarred item's pages show no star. The multi-select bar's buttons are Move, Hold, Take off hold, Stop, Archive and Remove, with no Star. An archived epic's page shows no star. Star a Design that has a Slice epic: the Slice epic's card, row and page show the star too, and Unstar on the Design clears it for both. The server's own test covers this Slice-to-Design mapping.
- New flow to write: a step in the "Starred rows" flow for the pages.

Carry-over, Archive, prune (stories 28 to 33)
- Flows to run: the catalog's Design drafts flow, chat draft flow and Archive flow.
- Checks: star a Design draft, start it; the new Design's row is Starred and the draft row is gone. Star a chat draft, start it; the new chat is Starred. Star a chat, turn it into a Design; the Design is Starred and the chat stays Starred. Star a Design, run Promote on it; it stays Starred. Star an epic, Archive it, Unarchive it; it is not Starred. Delete a Starred draft, remove a Starred chat and remove a Starred epic's directory; after the next rescan the server's own state holds no key for any of them. A Starred chat whose agent session exits keeps its star and its row, also after a server restart; the server's own test covers the exit and the removal separately.
- New flow to write: carry-over and Archive steps in the "Starred rows" flow; the prune cases live in the server's own tests.

Docs and glossary (stories 37, 38)
- Checks: `GLOSSARY.md` has a "Starred" entry that defines Starred and Star, says the server keeps the mark for every machine and that it does not move the row, names the two actions Star and Unstar, avoids favorite, bookmark, pin and highlight, and says it is unrelated to Pinned charts; the Pinned chart entry is unchanged, the Leader key, Chord box and big prompt box entries name `b` for Focus sidebar and `B` for Big prompt box; the changelog records both chord moves.

**Mock states**
- `$(gx tickets root)/starred-sidebar/mocks/01-marked-row-look.html`, `desktop`, width 300, fixture scenario `workspaces` (rows Starred through the menu by the new flow), parts `row-plain`, `row-marked`, `row-marked-current`, `row-marked-selected`, `row-marked-held`, `row-marked-unread`, `row-plain-current`, `row-marked-hover`, `row-marked-all`.
- `$(gx tickets root)/starred-sidebar/mocks/01-marked-row-look.html`, `phone`, width 390, fixture scenario `workspaces` (touch, rows Starred through the menu by the new flow), parts `row-plain`, `row-marked`, `row-marked-current`, `row-marked-selected`, `row-marked-held`, `row-marked-unread`, `row-plain-current`, `row-marked-all`.
- The fixture scenario step that puts a row in every one of these combinations is a new scenario step to write in the "Starred rows" flow: it stars a plain, a current, a selected (select mode), an On hold and an unread row, plus one row that is all of these.

## Out of Scope

- Any change to row order: a Starred row never moves in the sidebar (only the Jump palette reorders).
- A CLI, TUI or agent way to Star.
- Star in the multi-select bar.
- Starring nested agent rows, judge rows, "waiting follow-ups" rows, Queue or Fix agents, tickets, One-off cards and Follow-ups cards.
- A light-theme look (the sidebar tokens have one value set).
- Per-workspace or per-machine stars, and more than one kind of mark.
- Restoring the star on Unarchive.
- Stats Pinned charts: unrelated.

## Further Notes

- Users who learned `b` for the big prompt box and `s` for the sidebar must relearn them. This breaks muscle memory on purpose, and the changelog says so.
- The registry holds the order of group "edit", so a renumber of Switch model and Promote follows from placing Star and Unstar after Move.
- The look and the flows are checked at both the `desktop` and `phone` Mock states. A phone has no hover, so the hover part exists on `desktop` only.
