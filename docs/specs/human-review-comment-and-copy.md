## Problem Statement

The Person reviews a branch on the Diff page, but the page is read-only. To tell an agent what to change, they must remember or copy line numbers, quote code by hand and write the prompt elsewhere. Mouse selection is the only way to pick lines, and the page keeps nothing the Person writes. A review in progress is lost when the page reloads.

## Solution

On every Diff page (refs, Epic range, Worktree diff) the Person moves a line cursor with the keyboard, extends it to a range on one side of one file, and writes a plain-text Comment in a box under the lines. The server saves the Comment under the page's Diff target, with the quoted lines. A Comments tab lists every Comment of the target and jumps to its lines. A "Copy prompt" button copies a Fix prompt built from each Comment's file, side, lines, quoted lines and text. The web UI does all of this, also on a phone, where Comments is a third tab.

This Milestone ships with no way to edit or remove a Comment, no Vi mode in the box, no outdated marking and no Start agent. Those are later Milestones.

## User Stories

Line cursor and range

1. As a reviewer, I want `j` and `k` (or the arrow keys) to move a line cursor through the rows of the open file, so that I can read a diff without the mouse.
2. As a reviewer, I want `j` and `k` to walk the same line order in Unified and Split view (in each change block, deleted lines first, then added lines, even where Split draws them side by side), so that the keys do not depend on the view.
3. As a reviewer, I want the cursor row to end up visible after every move, including a jump to a row of a large file that is not drawn yet, so that I never lose the cursor.
4. As a reviewer, I want `n`, `p` and `/` to keep their present behaviour and every review key to ignore text boxes and keys held with Ctrl, Meta or Alt, and `Enter` and Space to be left alone while focus is on a button, link or tab, so that typing in a box, using a browser shortcut or pressing a focused control never moves the cursor or opens the box.
5. As a reviewer, I want `v` to start a range (then `j` and `k` extend it, `v` or `Esc` ends it) and `Shift+j` and `Shift+k` to extend one without `v`, so that I can select several lines fast.
6. As a reviewer, I want a range to stay on one side (old or new) of one file, and to stop at a row of the other side so that `j` does nothing there, so that every Comment names one side.
7. As a reviewer in Split view, I want no extra keys: the cursor draws in the column of its row, an unchanged line counts as the new side when it starts a range, and a range on the old side may pass through unchanged lines using their old line numbers, so that I never switch columns.
8. As a reviewer, I want `j` and `k` to skip collapsed gaps and `o` to expand the gap next to the cursor, or to load a collapsed large or generated file, so that I control what I open.
9. As a reviewer, I want the same cursor on a refs diff, an Epic range and a Worktree diff, so that review works wherever Show diff leads.
10. As a reviewer on a Worktree diff, I want my cursor, selection and any draft to survive the page's refetch when the window regains focus, and the cursor to move to the nearest row on the same side when its row is gone, so that an agent's new edits do not wipe my work.
11. As a reviewer, I want a mouse selection of lines to set the same cursor and range as the keys, so that mouse and keyboard never disagree.
12. As a reviewer, I want no cursor on a binary or image file and no cursor row on a file card that is not loaded, so that I never comment on something I cannot read.

Writing and saving a Comment

13. As a reviewer, I want `c` or `Enter` to open a comment box directly under the last selected line, headed with the file, side and line numbers, so that I write next to the code.
14. As a reviewer, I want the box to be a plain textarea, with 16px text on a phone, so that typing works everywhere and iOS does not zoom.
15. As a reviewer, I want `Ctrl+Enter` to save the Comment and a blank text to be refused, so that I never save an empty Comment.
16. As a reviewer, I want `Esc` in the box to drop the draft, so that I can back out.
17. As a reviewer, I want a draft to belong to its file and lines, to stay while I look at another file or the page refetches, to save against the file, lines and quoted lines recorded when the box opened (even if a refetch removes or shifts those lines, so typed text never moves to other code), and to end on save, `Esc` or leaving the page, so that a quick look elsewhere costs nothing.
18. As a reviewer, I want a saved Comment to show as a card under its last line (side, lines, text) and a purple bar in the gutter on every line it covers, drawn only in the view and part whose narrowing matches the Comment (the rule of the jump), so that I see what I already said and never see it on other code that has the same line numbers.
19. As a reviewer, I want the server to save the Comment under the page's Diff target with its file, side, lines, quoted lines and text, and to refuse one over the size caps (200 quoted lines, 100,000 code points of quoted text, 10,000 code points of comment text; the page stops a range at 200 rows, and the box shows the reason and keeps the draft if the server still refuses), so that it survives a reload, another browser tab and a server restart, and one Comment never makes the store huge.
20. As a reviewer with two browser tabs on the same target, I want a Comment saved in one to appear in the other without a reload, so that the list is always current.
21. As a reviewer, I want Comments of one project never to show on another project's page, even with the same epic name, so that reused names do not leak Comments.
22. As a reviewer, I want a Comment's text shown as plain text with its line breaks kept, so that nothing I type is read as markup.

Narrowed views

23. As a reviewer, I want a Comment written while the page is narrowed to some commits, one ticket or the uncommitted edits to belong to the whole Diff target and to record the commit it was written on, so that every narrowing shares one list.
24. As a reviewer, I want a Comment written on uncommitted edits to store no commit, so that the Fix prompt never names a commit that does not exist.
25. As a reviewer, I want a range never to span two commit parts of a narrowed view, so that line numbers always belong to one patch.

Comments list and jumping

26. As a reviewer, I want a "Comments N" tab beside "Files N" in the left column, each item showing side and lines, file name and the first two lines of text, so that I can scan my review.
27. As a reviewer, I want `C` to open the Comments tab and focus the list, `j` and `k` to move in it, `Enter` to jump to the Comment's lines and return focus to the diff, and `Esc` to return without a jump, so that the list is as keyboard-driven as the diff.
28. As a reviewer, I want `[` and `]` to jump to the previous and next Comment in prompt order across files, wrapping like `n` and `p`, and to skip every Comment that reads "Not in this diff", so that I can walk my Comments without the list.
29. As a reviewer, I want a jump to reopen the narrowing the Comment was written in (its commit when it is in the list, else its ticket; only a Comment with no narrowing uses the whole range) and select the first part that holds that side and those lines, so that I land on the code.
30. As a reviewer, I want a Comment that no part matches to read "Not in this diff", do nothing on jump and stay in the Fix prompt, so that nothing is lost.
31. As a reviewer on an Epic range, I want the list and the Fix prompt to include Comments written on the worktrees of the epic's tickets once each ticket is done, labelled by ticket, and a jump to open the Epic range narrowed to that ticket, so that review before and after a land is one list. A ticket that is `open` again (started over) or `cancelled` keeps its Comments: they stay in the list, read "Not in this diff" and stay in the Fix prompt.
32. As a reviewer on the worktree of a claimed or paused ticket, I want the list to hold only the Comments under that worktree's own key, so that the page matches what the Queue agent worked on.
33. As a reviewer who opens a Queue agent chat's diff, I want it to use the same Comments as the ticket's worktree, so that one worktree never has two lists.

Fix prompt

34. As a reviewer, I want a "Copy prompt" button in the page header, left of Wrap, with the `y` hint, and `y` to copy from the diff or the list, so that I copy at any time.
35. As a reviewer, I want the button disabled when the target has no Comment, so that I never copy an opening with nothing under it.
36. As an agent, I want the Fix prompt to open with a short instruction, a `Target:` line, then one numbered block per Comment with file, side, lines, the quoted lines in a fence and the Person's text, so that I can fix the code with no other context.
37. As an agent, I want the blocks ordered by file in Diff page order, then by start line, with Comments of every narrowing and of the epic's done tickets together, so that I work through the code top to bottom.
38. As an agent, I want a Comment from a narrowed view to carry a `Written on commit <short SHA> (ticket <address>)` line (or `Written on uncommitted edits`), and a Comment written on a ticket's worktree to carry `Written on ticket <address>`, so that I know where the lines come from, while the quoted lines let me find them if the SHA changed.

Narrow screens

39. As a reviewer on a phone, I want the tabs `Files N / Diff / Comments N` with Comments as a top-level tab, so that the list has room.
40. As a reviewer on a phone, I want the same inline box and saved card, `C` to open the Comments tab, `Enter` in the list to switch back to Diff with the lines selected, and `Esc` to return without a jump, so that the flow matches the wide layout.
41. As a reviewer on a phone, I want Copy prompt on its own row under the title row, the hint bar to wrap to two lines and the open box scrolled into view, so that nothing is cut off by the on-screen keyboard.

Deleted worktrees

42. As a reviewer, I want the Comments of a deleted chat, Design or ticket worktree to be kept, and its Diff page to show the "No worktree" notice with a read-only list (the Comments tab item, jump off) and Copy prompt below it (a gone Queue agent chat shows the notice with no list, because its Comments sit on the ticket and the Epic range), so that hand-written Comments are never lost with the worktree.
43. As a reviewer, I want that Fix prompt's `Target:` line to name the deleted worktree by the label saved with it, so that the prompt still reads sensibly.

Server, CLI and keys

44. As a maintainer, I want a read-only `gx server diff-comments` verb that prints a target's Comments, so that the server's route parity guard stays satisfied and a Comment can be checked from a terminal.
45. As a maintainer, I want archiving and unarchiving an epic to move every Comment keyed from the epic's address (the epic key, its `ticket:<epic>/*` keys and its `design:<epic>` key) to the epic's new address, so that a renamed epic keeps all its Comments and a reused name inherits none.
46. As a maintainer, I want the Diff target key never to hold resolved SHAs, so that Comments survive new commits and worktree refetches.

Docs and limits

47. As a maintainer, I want the spec to name the known limits (no backup; deleted-worktree Comments that no page reaches other than the notice view), so that nobody is surprised by a loss.
48. As a maintainer, I want `GLOSSARY.md` to define Comment, Diff target and Fix prompt, so that the words mean one thing in code and docs.

## Implementation Decisions

### Terms

Comment, Diff target and Fix prompt are new glossary terms (the glossary has no entry for them yet; the work adds them). Other words follow the glossary: Diff page, Epic range, Worktree diff, Design worktree, Queue agent, Show diff, Trunk.

- A **Comment** is a plain-text note on a line range, on the old or new side of one file, with the quoted lines stored beside it. It is written by the Person.
- A **Diff target** is what a Diff page shows and what Comments belong to. Its key is: the epic address when the page shows an epic, else the worktree id (`chat:<id>`, `design:<slug>`, `ticket:<address>`), else the two refs as typed.
- A **Fix prompt** is the text Copy prompt puts on the clipboard.

### Diff target key

- The key never holds resolved SHAs, so Comments survive new commits and worktree refetches.
- The key includes the project. A Design id is only an epic name, so two projects can share one.
- A Queue agent chat worktree uses the canonical key `ticket:<address>`, the same as the ticket's own worktree.
- Archive and unarchive can rename an epic (`name-2`). In the same `a.rekey` step the store re-keys every key built from the epic address, as sessions are re-keyed today: the epic key, every `ticket:<epic>/*` key and the `design:<epic>` key. So a reused name inherits nothing, not even the old tickets' or the old Design's Comments, and the renamed epic's Epic range keeps its done tickets' Comments.
- A Comment written on a ticket's worktree stays stored under its ticket key for good: nothing deletes it. What the list route shows depends on the ticket's status:
  - `claimed` or `paused`: only the ticket's own worktree page lists it (its own key).
  - `done`: the Epic range page lists it with a ticket label, and the Comment can match a part (the ticket narrowing). The ticket's own page answers "no worktree", so it is the notice view (see Deleted worktrees) and lists the ticket's own key read-only.
  - `open` (started over, its old worktree is gone) or `cancelled`: the Epic range page still lists it with its ticket label, but it always reads "Not in this diff" (no ticket narrowing holds that code), and it stays in the Fix prompt. The ticket's own page is the notice view. Once the ticket is claimed again its own worktree page lists it by the normal matching rule. A never-run `open` ticket has no Comments, so it adds nothing.
  - `draft`: a draft ticket has no worktree and no Comments; the list route treats it like a never-run `open` ticket.
  - These are the real ticket statuses (`tickets/schema/ticket.go:49-62`: `draft`, `open`, `claimed`, `paused`, `done`, `cancelled`). "Started over" is not a status; it is `open`.
- A Comment that has a ticket address (stored, or from its `ticket:` key) never falls back past its ticket to the whole range. Only a Comment with no narrowing matches the whole range. A Comment whose commit and ticket narrowing are both missing reads "Not in this diff". This covers a commit-narrowed Comment whose SHA changed at land or merge and which has no ticket.

### Comment record

- A Comment holds: a stable id (the implementer picks the form), the target key, the file path, the side (old or new), the start and end line, the quoted lines exactly as shown at save time (no line numbers), the text, the time written, and for a Comment written in a narrowed view the short commit SHA and the ticket address.
- The ticket address is the anchor and the SHA is a hint, because land (cherry-pick) and merge (squash) change SHAs.
- A Comment written on uncommitted edits stores the marker `commit: "uncommitted"`, never a SHA. A Comment written with no narrowing stores neither SHA nor ticket.
- A range is on one side only. The Fix prompt therefore has no cross-side heading form.
- The text is plain text. It is shown with line breaks kept and never read as markup. Text that is blank after trimming is refused.
- Size caps: the server refuses a Comment with more than 200 quoted lines, more than 100,000 code points of quoted text in total, or more than 10,000 code points of comment text. Code points are counted after the blank check (Go `utf8.RuneCountInString`, JS `[...s].length`), so the server and the page agree. The write route also has a request body limit (the implementer picks a value above the sum of the caps). The answer carries one exact reason per limit: "Too many quoted lines (200 at most).", "The quoted lines are too long (100,000 characters at most).", "The comment text is too long (10,000 characters at most)." The box shows that reason and keeps the draft. The route-level test covers each limit at the limit (accepted) and one over (refused, nothing stored).
- The page enforces the 200-row limit before save (see Row model and cursor), so the server check is a guard. The two text caps are not known to the page, so the box can still meet them at save; the Person then edits the text, and the lines stay as they are.
- The server does not check that the quoted lines match the repository. It stores what the page sends, within the cap.
- The store keeps, with each target, the label the Fix prompt's `Target:` line uses. The server computes it from its own target resolution on every save (the page sends no label) and rewrites it when archive or unarchive re-keys the target. The live Diff page builds its `Target:` line from live data; only the "No worktree" notice view of a gone worktree reads the stored label.

### Comment store

- One JSON file per project, in a `diff-comments` folder of the server state dir, written atomically (temp file, then rename), in a new leaf server package. The Diff package stays read-only.
- Writes serialize under one lock per store, so two browser tabs never lose each other's Comment.
- Write routes are web-only (no socket handler). The list route is a web read and so needs the CLI verb. Every route needs its entry in the web mux's allowlist test. The implementer picks the route paths, which sit beside the other Diff routes.
- The list route takes the project and the target. For an epic target it returns the epic's own Comments plus Comments under the `ticket:<address>` keys of that epic's tickets that are `done`, `open` or `cancelled`, each marked with its ticket label (`claimed` and `paused` tickets are left out; see Diff target key). Other targets return only their own key.
- Comment volume was not measured. The list route returns every Comment of the target in one answer. If that proves slow, a later Milestone adds paging.
- Store events: a server event `diff-comments-changed` carrying the project and the target key. The Diff page subscribes on the connection (the Diff page has no event hook today), and refetches the list on any event of its project, on resync and on reconnect. Comments stay out of the snapshot.
- The save write only adds a Comment. The store has no edit, delete or clear code in this Milestone.

### Row model and cursor

- A pure row model is built from each file's patch for Unified and Split view. It lists every row the Person can stand on: its file, part index, side, old line, new line, the row kind (deleted, added, context) and its gap state. The cursor and range are values over this model, not DOM reads. The model is the highest seam for the walking rules and is unit tested.
- Cursor order in a change block: deleted lines first, then added lines, in both views. A context row has both old and new numbers. This is the library's Unified order. In Split view the library draws deletion i and addition i side by side (one screen row per old/new pair), so after the last deleted line the cursor moves back up to the first added line. This is accepted: one order for both views keeps the keys view-independent (ticket 12 probe). The model records each row's Split row number (`getLineIndex(line, side)[1]`) because two cursor positions can share one scroll target.
- The library's range draw in Split view also tints the paired cell of the other side, and it draws a new-side range across deleted rows without error (a mouse drag or an old saved Comment can pass one in). So gx draws its own range tint per cell from the row model, and the model never produces a new-side range that crosses a deleted row.
- The cursor and selection live above the diff body. They hold the file, the part index (for a narrowed view with one patch per commit), the anchor and the head. They survive a worktree refetch, which unmounts the diff body and gives new snapshot SHAs.
- A range has one side. A range that starts on a context row counts as the new side. A range on the old side may pass through context rows, using their old line numbers. A range stops at a row of the other side: `j` and `k` do nothing there. A range never leaves its part.
- A range also stops growing at 200 rows (the server's quoted-lines cap), by keys and by mouse: `j`, `k`, `Shift+j` and `Shift+k` do nothing past 200 rows, and a mouse drag is clamped to 200 rows. The hint bar says why ("Range limit: 200 lines"). The model unit test covers the stop at 200.
- As a result a new-side range that starts on a context row above a change block with deleted rows stops at the first deleted row. The Person starts such a range on an added row instead.
- The plain cursor walks across parts in commit order and across files only with `n` and `p`. When a file opens, the cursor starts on its first row.
- gx passes no `selectedLines` to the diff library and draws all range tint itself, per cell, from the row model (blue tint on the range's own cells only). The library has no keyboard cursor either, so gx also draws the cursor row (blue bar). The library's mouse selection callbacks still write the same cursor and range state. While a mouse drag is in progress, the callbacks update that state on every move, so gx's own tint shows the in-progress range. Because gx never hands a selection back to the library, there is no echo to handle.
- After a refetch, if the cursor's row is gone, the cursor moves to the nearest row on the same side.
- An open draft does not follow the cursor. It keeps the file, side, lines and quoted lines recorded when the box opened and saves against them, even if a refetch removes or shifts those lines. The box stays under its recorded last line when that line still exists; if it is gone, the box stays at the end of its file's drawn rows. Typed text is never lost or moved to other code. Gap logic waits until the file's blobs have loaded, because the library answers "renderable" before they load.
- Collapsed gaps have no row: `j` and `k` skip them. `o` expands the gap next to the cursor, or loads a collapsed large or generated file ("Load diff"). Commenting on such a file starts after it is loaded. Keyboard expand uses the library's expand call, since the expand rows are not focusable.
- Binary and image files have no rows and take no Comment.
- Annotations (the composer and saved cards) are drawn only on lines that hold one, not on every changed line.

### Keys

- `j` / `k` (or arrows): move. `v`: start or end a range. `Shift+j` / `Shift+k`: extend. `c` or `Enter`: open the box on the cursor line or range. `Ctrl+Enter`: save. `Esc`: cancel and drop the draft, or end a range. `[` / `]`: previous and next Comment, selecting its lines. `C`: open the Comments tab and focus the list. `y`: copy the Fix prompt. `o`: expand or load. `n`, `p`, `/`: unchanged.
- In the list: `j` / `k` move, `Enter` jumps to the Comment's lines and returns focus to the diff, `Esc` returns to the diff.
- One document-level handler owns these keys. It skips text boxes and any key held with Ctrl, Meta or Alt (except `Ctrl+Enter` inside the box). It also skips `Enter` and Space while focus is on a button, link or tab, so a focused Copy prompt, Wrap or tab keeps its own action and does not open the box. It does nothing while a modal or the file filter box has focus. The vitest key tests cover the focused button, link and tab cases.
- A hint bar at the foot of the diff card names the keys of the current mode. The exact keys per mode (the approved mock's diff, writing and list bars, plus `o` and the range bar the mock lacks):
  - diff: `j` `k` move, `v` range, `Shift+j` `Shift+k` extend, `c` comment, `[` `]` previous or next comment, `C` list, `y` copy prompt, `o` expand or load, `n` `p` files, `/` filter.
  - range: `j` `k` extend, `Shift+j` `Shift+k` extend, `c` comment, `v` or `Esc` end range, `y` copy prompt.
  - writing: `Ctrl+Enter` save, `Esc` cancel.
  - list: `j` `k` move, `Enter` jump to lines, `y` copy prompt, `Esc` back to diff.

### Scroll into view

- The cursor row ends up visible after every cursor move, including a jump to a row the virtualizer has not drawn.
- Two steps. Step 1: the diff library's line position call and the virtualizer's scroll, to bring the row into the drawn window. Step 2: once the row exists, scroll it into view with "nearest" block alignment. Both are needed: step 1 alone leaves the row outside a pane shorter than the box and misses on downward jumps with Wrap on. Step 2 alone cannot reach an undrawn row. The library's reveal call only expands a gap and is not a scroll.
- Step 2 always runs, even when step 1 seems to have placed the row: an annotation's height is an estimate until it is measured.
- The diff pane's scroll padding at the top is mandatory and equals the sticky path header's height, so a row scrolled up to the top does not sit under the header. Without it upward jumps hide rows under the header (the probe saw 4 of 10 misses on a 5000-line file).
- With Wrap off, the diff scroll container also has a left scroll padding equal to the gutter's width (set through the library's `unsafeCSS`), so step 2 never scrolls sideways to a row that already fits: without it the first jump hid about 6 characters of every line start under the sticky gutter. A Person's own sideways scroll is kept by later jumps.
- The row model, not the library's `isLineRenderable` or `getNearestRenderableLine`, decides which lines are cursor stops. A line inside a collapsed gap has no row, and the end of a file inside a collapsed trailing gap is not a stop until the gap is expanded.
- A worktree refetch unmounts the diff body (the new snapshot's SHAs make the fetch return nothing, so the card draws its spinner). When the new patch has drawn, the page re-runs both steps for the cursor row, which then ends up visible on the same row (possibly with new line numbers). The page never relies on the new body keeping the old scroll position.
- The design is proven by the probe in `docs/research/human-review-comment-and-copy-13-scroll-and-focus-browser-probe.md` (branch `research/human-review-scroll-focus`) and `docs/research/human-review-comment-and-copy-10-cursor-scroll-into-view.md`: both steps, padding top, padding left and a refetch re-run pass on annotation rows, a trailing gap, narrowed parts, a refetch and a no-wrap file. Split view, the 390 px phone layout, Wrap on with annotations and a real worktree were not run: the browser regression tests under Testing Decisions cover them and guard the build.

### Comment box and cards

- The box is a `prose` TextBox (see the text-box docs) with a real label, a fixed name and a hidden label as its look needs. It opens inline under the last selected line, with the file, side and line numbers in its heading. Its text is 16px on narrow screens.
- A saved Comment is a card under its last line with its side, lines and text, and a purple bar in the gutter on every line it covers. The cursor row has a blue bar. The approved mocks (see Mock states) are the look reference.
- Where a card and bar draw: only in the view and part whose narrowing matches the Comment, by the same rule as the jump (see Jumping). A Comment written on commit A draws on commit A's part, not on the whole-range view or another part, where the same line numbers hold other code. A done ticket's Comment draws on the Epic range only while the page is narrowed to that ticket. A Comment with no narrowing draws on the whole-range view. Every other Comment appears only in the Comments tab.
- The box keeps its typed text and focus while the Person types, clicks inside the box or moves the pointer; only `Esc` and `Ctrl+Enter` end it. Two probe findings make this a rule. First, a click on the box's padding blurs the textarea, so a mouse-down inside the box that is not on a control is cancelled (prevent default) and focus stays. Second, on a large (virtualized) file the library removes the annotation's row once it is about 300 lines or a long wheel scroll away, and the textarea loses focus; the text stays. The page keeps the draft text in its own state and, when the row is drawn again (the Person jumps or scrolls back, or presses `c` or `Enter` on the draft's lines), focuses the textarea again. While the row is away, review keys act on the diff, not the draft. `Esc` and `Ctrl+Enter` stay on the textarea's own key handler, and the page handler ignores keys whose target is a textarea. The library's `onLineSelected` is not user input (it echoes a prop change), and it is never used as one. If the server refuses a save (blank text, over the size cap), the box shows the reason under the text and keeps the draft.
- The box shows Save (`Ctrl+Enter`) and Cancel (`Esc`) buttons that do the same as the keys.
- The page scrolls the open box into view on open.

### Comments tab

- A "Comments N" tab beside "Files N" in the left column. Each item shows side and lines, file name and the first two lines of the text. A ticket Comment on an Epic range shows its ticket label. The item shows no quoted lines.
- The same item and list (the `comment-list` part) are used in the read-only deleted-worktree view, with jumping turned off. That view shows no quoted lines either (the Fix prompt still holds them), so it needs no new mock.

### Jumping

- Jump reopens the narrowing: by the Comment's commit when it is in the commit list, else by its ticket. Only a Comment with no commit and no ticket address uses the whole range. A Comment with a ticket address never falls back to the whole range. For uncommitted edits it reopens the uncommitted row. It then selects the first part (commit order) that holds that side and those line numbers.
- When nothing matches, the list item reads "Not in this diff", the jump does nothing, and the Comment stays in the Fix prompt.
- A Comment matches when its narrowing exists on the page (its commit is in the list, else its ticket; no narrowing means the whole range; or the uncommitted row) and a part of it holds the side and line numbers. Cards and gutter bars draw in exactly that view and part (see Comment box and cards). A Comment with a ticket address and no matching commit or ticket narrowing reads "Not in this diff", never a match on the whole range.
- **Where the answer comes from.** The matching needs the file patch of the Comment's own narrowing, which is usually not the one on screen. The page fetches, in the background, the file patch of each commented narrowing and file through the existing diff patch route, cached per narrowing and file (the narrowing key plus the file path). A part "holds" a line when the patch's file has that line on that side. A line in a collapsed gap, or in a large file that is not loaded, counts as held, so a jump expands the gap or loads the file.
- **Until the answer arrives** the list item shows no label, and `[` / `]` treat the Comment as reachable: they jump to it on arrival or skip it if the answer says "Not in this diff". A failed fetch is retried on the next refetch and leaves the item with no label (it is never marked "Not in this diff" on a failure). A worktree refetch drops the cached patches of the worktree's narrowings.
- `[` and `]` follow prompt order across files and wrap, like `n` and `p`. They skip every Comment that reads "Not in this diff", since a jump to it does nothing. For any other Comment they act as a jump: they reopen its narrowing, select its lines and move the cursor there. With no Comment to visit they do nothing.

### Fix prompt

- Built in the web by a pure function from the list answer and the Diff page's file order, then copied with the existing copy helper. The CLI does not print a Fix prompt.
- Text, in order: the opening instruction: "Fix the review comments below. Each comment gives a file, a line range, the quoted lines and the Person's text. Change only what a comment asks for. When done, run the project's checks and list the comments you did not fix, with a reason."; a `Target:` line; one numbered block per Comment.
- The `Target:` line holds the epic address, the two refs as typed (for example `main...feature`), or the worktree branch name. Never a worktree path. The worktree answer today carries no branch name, only the label for the page, so the worktree answer gains the branch. The server computes the `Target:` text from its own resolution and saves it with the target on every save (see Comment record). The live page builds its `Target:` line from live data; only the notice view of a deleted worktree reads the stored text.
- Block heading: `## N. <file>, <old|new> side, lines A-B`. Under it the quoted lines in a code fence, exactly as stored, with no line numbers. The fence is longer than any backtick run in the quoted lines. Under the fence, the Person's text.
- Under the heading a Comment adds up to two origin lines, in this order, each at most once. The ticket address comes from the stored ticket or from the `ticket:<address>` key the Comment sits under.
  1. A Comment with a stored commit: `Written on commit <short SHA> (ticket <address>)`. Without a ticket address the text is `Written on commit <short SHA>`. This line already names the ticket, so no ticket line follows.
  2. A Comment with a ticket address and no stored commit (written on the ticket's worktree with no narrowing, on its uncommitted edits, or in a Queue agent chat of that worktree): the exact line `Written on ticket <address>`.
  3. A Comment on uncommitted edits: `Written on uncommitted edits`. On a ticket's worktree the ticket line comes first, then this one.
  A Comment with none of these (no narrowing, no ticket) adds no line. Every Comment from a ticket of the epic (`done`, `open` or `cancelled`) carries its ticket address, so it gets line 1 or line 2.
- Order: by file in Diff page order, then by start line, across every narrowing and the epic's done tickets together.
- With no Comment, Copy prompt is disabled and `y` does nothing.

### Narrow screens

- The tab pair becomes `Files N / Diff / Comments N`. Comments is a top-level tab.
- The box is inline under the last selected line, as on wide screens. The saved card and gutter bar are the same.
- `C` switches to the Comments tab and focuses the list. `Enter` switches back to the Diff tab, selects the Comment's lines and focuses the diff. `Esc` returns to the Diff tab without a jump.
- Copy prompt sits in the page header on its own row under the title row, with the `y` hint. Wrap stays in the title row. The hint bar wraps to two lines.
- The wide layout is unchanged: Comments beside Files in the 300 px left column.

### Deleted worktrees

- gx never deletes Comments with a worktree.
- Every target that answers `no-worktree` shows the notice view: a gone chat or Design worktree, and a `ticket:<address>` target whose ticket is `done`, `open` or `cancelled` (`server/diff/worktree.go:132-134`). The page keeps its notice and adds below it a read-only list and Copy prompt. The list is the Comments tab item (side and lines, file name, first two lines of text; no quoted lines on screen) with jumping off, so there is no jump. A ticket target lists its own key. The quoted lines still go into the Fix prompt. The `Target:` line of that prompt is the label the server saved with the target.
- A Queue agent chat with no live session cannot be mapped to its ticket (`server/diff/worktree.go:91-96`), so its page key is `chat:<id>` and its Comments sit under `ticket:<address>`. Its notice view shows the notice and no list: those Comments live on the ticket's own page and the Epic range. A Design with no worktree is a notice view with its own list.
- **Keys and look of the notice view.** There is no diff card, so no hint bar and no tabs at any width. Only `y` and a click on Copy prompt act. The items are plain non-interactive rows (not buttons or links, no hover, no focus) and carry no "Not in this diff" label. `Enter`, `[`, `]`, `j`, `k` and `C` do nothing. At 390 px the list is a plain column under the notice.

### CLI verb

- `gx server diff-comments` is read-only and sits next to `gx server diff-files`. It takes the same project and target arguments as the Diff verbs and prints the same answer as the list route. The implementer picks flag names to mirror the other Diff verbs. It exists to satisfy the route-to-verb parity guard and to inspect Comments from a terminal. Writes stay web-only.

### Web-first

No copy or flow sends the Person to the TUI or a CLI.

### Known limits

- No backup. Comments live only in the server's state dir. Deleting that dir or moving to another machine loses every Comment. A backup can come later without changing the file format.
- Comments of a deleted worktree that no page reaches, other than its notice view, stay stored with no way to remove them in this Milestone. A gone Queue agent chat's notice view shows no list: its Comments are on the ticket's page and the Epic range.
- A new-side range that starts on a context row cannot reach added rows past deleted rows of the next change block (see Row model and cursor).

## Testing Decisions

A good test checks behaviour a person sees, through the highest seam that can show it: a key press and what the page shows, a route answer, a copied text. It does not assert internal state, class names or call counts. Follow the gx test guidelines (no fixed sleeps, wait on a state, fake timers for product timers).

Seams, each with its reason:

- **The pure row model** (new, unit tests). The walking rules are the heart of the feature and are pure data. Tests cover Unified and Split order, context rows on either side, ranges stopping at the other side, a range on the old side through context rows, gaps skipped, narrowed parts with a part index, the nearest-row move after a refetch, and the annotation rows the model reports.
- **The Fix prompt builder** (new pure function, unit tests). Exact text for: the opening, the `Target:` line for each target kind, a fence longer than a backtick run, a narrowed Comment (`Written on commit <short SHA> (ticket <address>)` with and without a ticket, and no second ticket line), uncommitted edits (`Written on uncommitted edits`), a ticket Comment with no commit (exactly `Written on ticket <address>`), a ticket Comment on uncommitted edits (the ticket line, then the uncommitted line), a Comment with no narrowing (no origin line), the order across files, narrowings and done tickets, the disabled-when-empty state.
- **The server store routes** (Go tests at the route level, like the stats pins routes). Add and list, the epic list with done tickets and the per-status rule (`claimed` and `paused` left out; `done`, `open` and `cancelled` listed with a ticket label; `draft` adds nothing), one project never seeing another's, blank text refused, each size cap (200 quoted lines, 100,000 code points of quoted text, 10,000 code points of text, counted in code points with an emoji-heavy text at the limit; accepted at the limit, one over refused with its exact reason, nothing stored) and the request body limit, the `Target:` label computed by the server on each save (a label sent by the client is ignored) and rewritten on re-key, the event `diff-comments-changed`, reload after a restart, atomic write, archive and unarchive re-key of all three key kinds (the epic key, a `ticket:<epic>/NN` key and the `design:<epic>` key, and a new epic reusing the old name inherits none of them), the allowlist test for the web mux. Prior art: the stats pins tests and the workspaces store tests.
- **The Diff page in vitest** (existing seam, using the existing diff render test helper). Keys through the page: `j`, `k`, `v`, `Shift+j`, `c`, `Ctrl+Enter`, `Esc`, `[`, `]`, `C`, `y`; keys ignored in text boxes; `Enter` and Space left to a focused button, link or tab (no box opens, the control's own action runs); `[` and `]` skipping a "Not in this diff" Comment; the match rule per Comment kind (a commit Comment whose SHA is gone with no ticket, a `cancelled` and an `open` ticket Comment, a done ticket Comment on the Epic range, a no-narrowing Comment: a Comment with a ticket address never matches the whole range, even when the same side and line numbers exist there); the background patch fetch (a gap line counts as held, an unloaded `big` line counts as held, a pending answer shows no label and `[` / `]` treat it as reachable, a failed fetch shows no label); the range stopping at 200 rows by keys and by mouse drag with the hint text; for the `cancelled` and `open` ticket Comments: the list label with the ticket address and "Not in this diff", the `[` / `]` skip, no card, and the Fix prompt block with `Written on ticket <address>`; a card drawn only in the view and part whose narrowing matches; a draft saved against its recorded lines after a refetch removed them; a save refused by the size cap showing the reason and keeping the draft; the read-only list of a gone worktree with no jump; `n`, `p`, `/` unchanged; the draft kept across a file switch and a worktree refetch; the three phone tabs; the deleted-worktree notice view (a `no-worktree` Design, a `ticket:` target whose ticket is `done`, `open` or `cancelled` with its own list, and a gone Queue agent chat with the notice and no list; items are not buttons or links and `Enter`, `[`, `]` do nothing; only `y` acts); the Comments list; the disabled Copy prompt. Annotation rows (composer and saved card) and narrowed parts (one patch per commit, a range that stops at a part edge) must be covered here at the state level, as must the refetch (cursor, selection and draft survive, the cursor moves to the nearest same-side row).
- **A CLI parity check** (existing test of route to verb). It gains the new route and verb so `gx server diff-comments` stays in step with the list route.
- **Playwright flows** (new, one; the worktree review steps extend the existing flow "Worktree diff targets"). Only a real browser shows scrolling, sticky headers, no-wrap horizontal scroll and a refetch of a real worktree. See New e2e flows.

Required browser regression tests (they guard the scroll and focus behaviour; the probe in research ticket 13 is the proof): after a refetch the cursor row is visible again; with Wrap off, `scrollLeft` stays 0 after a jump; a click on the box's padding keeps focus; on `big`, a draft's textarea refocuses when its row is drawn again; the cursor stays visible next to annotation rows (an open composer and saved cards), in a narrowed view of several parts, after a worktree refetch, and with Wrap off and a long line that scrolls sideways; typing, focus and a click inside the box work next to the library's line selection and key handling. The existing `epic-diff` scenario already has a 5000-line file that the existing flow loads with "Load diff", so the large-file jumps need no probe page. The research ticket said no fixture has a large file. That is wrong.

Prior art: the existing Diff page flows (scenario `epic-diff`, and "Worktree diff targets" on `worktree-diff`), the Diff page, diff body and file card vitest files, the stats pins route tests.

## New e2e flows

New e2e flows: 1

1. **Keyboard review** on scenario `epic-diff`. At 1400 px the flow moves the cursor with `j` and `k`, selects a range with `v`, writes and saves a Comment with `Ctrl+Enter`, reloads the page and sees the Comment, opens the Comments tab with `C`, jumps with `Enter`, walks with `[` and `]`, and reads the copied Fix prompt text from the clipboard. It loads the 5000-line `big` file with "Load diff", jumps the cursor far down it and checks the cursor row is visible. It checks the cursor stays visible next to an open composer and a saved card, in a narrowed view, and with Wrap off on a long line that scrolls sideways (`scrollLeft` stays 0 after a jump). It opens a draft on `big`, scrolls far away, comes back and sees the textarea focused again with its text, and clicks the box's padding and sees focus stay. A vitest or Go test cannot cover it: scroll position, the virtualizer, the sticky header, the clipboard and a reload need a real browser and the real server. On a seeded done ticket's Comment it also runs the Epic range steps (story 31): open the Comments tab, see the item with its ticket label, press `Enter`, and see the page narrowed to that ticket with the cursor on the Comment's lines. It then types over the size cap and sees the box keep its draft with the reason. The scenario needs a very long line in a diffed file, the seeded Comments (see Mock states) and a done ticket with a stored `ticket:<address>` Comment on `epic-diff`. The fixture author picks how.
The worktree review steps are added to the existing flow "Worktree diff targets" on scenario `worktree-diff`. At 1200 px a chat worktree gets a Comment, the declared window-focus refetch runs, and the cursor, range and an unsaved draft survive and the cursor row is visible again. A claimed ticket's worktree page lists only its own Comments. It opens a Queue agent chat's diff and sees the same Comments as the ticket's own worktree page (story 33). A target whose worktree is gone shows the notice, the read-only list and Copy prompt. It reads the copied prompt and checks its `Target:` line holds the saved label. At 390 px the page has the tabs `Files / Diff / Comments`, `C` opens Comments, `Enter` returns to Diff with the lines selected, and nothing scrolls sideways. A vitest test cannot cover it: it needs a real worktree refetch on window focus, a real stored target and a real 390 px layout. The scenario needs a stored Comment under a target with no worktree, and a Queue agent chat whose worktree is the claimed ticket's, with a stored `ticket:<address>` Comment. The fixture author picks how.

## Verification

Each group below runs against a temporary gx server after the epic is built. "Keyboard review" is the one new flow above. "Diff page" and "Worktree diff targets" are the existing flows in the flow catalog.

Cursor and range (stories 1 to 12, 46)

- Surfaces: the Diff page on scenario `epic-diff` (refs, Epic range) and `worktree-diff` (Worktree diff), Unified and Split.
- Flows to run: "Diff page" (`epic-diff`) and "Worktree diff targets" (`worktree-diff`) still pass. Run the new "Keyboard review" for `j`, `k`, `v`, `Shift+j`, `o`, scroll into view on `big` and the narrowed view, Split order and the side stops, and the steps in the existing flow "Worktree diff targets" for the cursor surviving the refetch.
- CLI and server checks (story 46, on `worktree-diff`): save a Comment on a worktree target, make a new commit in that worktree, refetch the page (window focus), then check the list still shows the Comment and `gx server diff-comments` for the same target prints it under the same key. Stories 1 to 12: none.
- Model and component tests: in Split view with a change block of unequal deletions and additions, `j` walks all deleted lines then all added lines, and each row carries its Split row number; a new-side range never crosses a deleted row; gx passes no `selectedLines` to the library and the range tint covers only the range's own cells (not the paired cell of the other column); a mouse drag in progress shows its range through gx's tint.
- New flows or scenarios to write:
  - "Keyboard review" on `epic-diff` (steps for this group): at 1400 px press `j` and `k` and see the cursor row move; press `v`, `j` and see a range; `Shift+j`; `o` on a gap and on the collapsed `big` file ("Load diff"); jump the cursor far down `big` and check the cursor row is visible; repeat in Split view and check the order (deleted lines, then added lines) and that `j` stops at a row of the other side; narrow to a commit and check the cursor stays visible.
  - Steps in the existing flow "Worktree diff targets" on `worktree-diff` (steps for this group): at 1200 px move the cursor, start a range, open a draft, run the window-focus refetch and check the cursor, range and draft survive.
  - Scenario pieces: a very long line in a diffed file (for Wrap off). Mouse selection feeding the same state, and no cursor on binary or image files, are covered by the Diff page vitest tests and one step of "Keyboard review".
- Look: Mock states `cursor-on-line` (wide and narrow).

Writing and saving (stories 13 to 22)

- Surfaces: the Diff page on scenario `epic-diff` at 1400 px; the server routes.
- Flows to run: "Diff page"; new "Keyboard review" for the box, `Ctrl+Enter`, `Esc`, the card and gutter bar, a reload and a second browser tab.
- CLI and server checks: `gx server diff-comments` for the saved target prints the new Comment with its file, side, lines, quoted lines and text, and exit code 0. The same command for another project prints none of it. Restart the temporary server (story 19), then run `gx server diff-comments` again for the same target: it prints the same Comment. A Comment over the size cap (201 quoted lines, or 10,001 characters) is refused: the box shows the reason, keeps the draft, and the command prints no new Comment.
- New flows or scenarios to write: "Keyboard review" on `epic-diff`. Steps for this group: at 1400 px put the cursor on a line, press `c`, type text, press `Ctrl+Enter` and see the card and the gutter bar; open a box and press `Esc` to drop the draft; reload and see the Comment; open the same target in a second page and check a Comment saved in the first shows in the second without reload; try a blank text and see it refused. Scenario pieces: none beyond the seeded Comments of Mock states.
- Look: Mock states `writing-comment` (wide and narrow) and `cursor-on-line` (wide and narrow).

Narrowed views, jumping and ticket Comments (stories 23 to 25, 28 to 33)

- Surfaces: the Diff page on `epic-diff` narrowed to commits, one ticket and the uncommitted edits; the Epic range page with a done ticket; a ticket's worktree on `worktree-diff`.
- Flows to run: "Diff page" and "Worktree diff targets"; new "Keyboard review" for a Comment written in a narrowed view, `[` and `]`, a jump that reopens the narrowing, and "Not in this diff"; steps in the existing flow "Worktree diff targets" for the claimed ticket page listing only its own Comments.
- CLI and server checks: `gx server diff-comments` for the epic target lists the epic's own Comments and those of its done tickets with their ticket label, and for a claimed ticket's worktree lists only its own. For a ticket that is `open` again (started over) or `cancelled`, the epic target still lists its Comments with the ticket label. A size check: a save with 201 quoted lines, with more than 100,000 code points of quoted text and with more than 10,000 code points of text is each refused with its exact reason and stores nothing.
- New flows or scenarios to write:
  - "Keyboard review" on `epic-diff`, steps for this group: narrow to one commit, write a Comment, and see it carry that commit; narrow to the uncommitted edits and write one; check a card draws only in the view and part it was written in; press `]` and `[` and see each jump reopen the Comment's narrowing, skipping a Comment that reads "Not in this diff"; jump from the list to a Comment no part matches and see nothing happen; extend a range with `Shift+j` on a long file and see it stop at 200 rows with the hint; on the Epic range see the `cancelled` and the `open` ticket's Comments in the list with the ticket label and "Not in this diff", see no card or gutter bar for them, see `[` and `]` skip them, and see their blocks with `Written on ticket <address>` in the copied prompt. Story 31: on the Epic range open the Comments tab, see the done ticket's Comment with its ticket label, press `Enter`, and see the page narrowed to that ticket with the cursor on its lines.
  - Steps in the existing flow "Worktree diff targets" on `worktree-diff`, steps for this group: open the claimed ticket's worktree page and see only its own Comments (story 32); open the Queue agent chat's diff and see the same list (story 33).
  - Scenario pieces: on `epic-diff`, a done ticket with a stored `ticket:<address>` Comment on a file the ticket changed, plus a `cancelled` ticket and an `open` (started over) ticket, each with a stored `ticket:<address>` Comment on a file and lines that also exist in the whole range; on `worktree-diff`, a claimed ticket with a stored Comment and a Queue agent chat on that ticket's worktree.
- Look: Mock states `comments-tab` (wide).

Comments list (stories 26 to 27)

- Surfaces: the Comments tab on the Diff page at 1400 px, scenario `epic-diff`.
- Flows to run: new "Keyboard review" (`C`, `j`, `k`, `Enter`, `Esc`, the list count and first two lines of text).
- CLI and server checks: none.
- New flows or scenarios to write: "Keyboard review" on `epic-diff`. Steps for this group: press `C` and see the Comments tab with its count; press `j` and `k` in the list; press `Enter` and see the diff focused on the Comment's lines; press `C` then `Esc` and see the diff again with no jump; read each item's side and lines, file name and first two lines of text. Scenario pieces: the seeded Comments of Mock states.
- Look: Mock states `comments-tab` (wide).

Fix prompt (stories 34 to 38)

- Surfaces: the page header Copy prompt button and the `y` key, scenario `epic-diff`.
- Flows to run: new "Keyboard review": with no Comment the button is disabled; with Comments it copies the Fix prompt, and the flow reads the exact text from the clipboard.
- CLI and server checks: `gx server diff-comments` output matches the Comments in the copied prompt (file, side, lines, quoted lines, text). The prompt of the done ticket's Comment holds the exact line `Written on ticket <address>` (or `Written on commit <short SHA> (ticket <address>)` when it has a commit).
- New flows or scenarios to write: "Keyboard review" on `epic-diff`. Steps for this group: with no Comment the Copy prompt button is disabled and `y` does nothing; with Comments press `y` (and click the button) and read the exact text from the clipboard. Scenario pieces: the seeded Comments of Mock states and the done ticket's Comment.
- Look: Mock states `cursor-on-line` (wide and narrow), for the button in the header.

Phone (stories 39 to 41)

- Surfaces: the Diff page at 390 px, scenario `worktree-diff` (and `epic-diff` for the Look).
- Flows to run: steps in the existing flow "Worktree diff targets"; the existing "Diff page" 390 px steps still pass.
- CLI and server checks: none.
- New flows or scenarios to write: steps in the existing flow "Worktree diff targets" on `worktree-diff`. Steps for this group: at 390 px see the tabs `Files / Diff / Comments`; press `C` and see the Comments tab; press `Enter` and see the Diff tab with the lines selected; press `C` then `Esc` and see the Diff tab with no jump; check Copy prompt sits on its own row, the hint bar wraps to two lines and nothing scrolls sideways. Scenario pieces: a stored Comment on the worktree target.
- Look: Mock states `cursor-on-line`, `writing-comment` and `comments-tab` at 390 px.

Deleted worktree (stories 42 to 43)

- Surfaces: the Diff page of a chat or Design target whose worktree is gone.
- Flows to run: steps in the existing flow "Worktree diff targets" (notice, read-only list, Copy prompt, no jump); its existing notice step still passes.
- CLI and server checks: `gx server diff-comments` for that target still prints its Comments. Story 43: read the copied prompt and check its `Target:` line holds the saved label (the label the server stored with the target).
- New flows or scenarios to write: steps in the existing flow "Worktree diff targets" on `worktree-diff`. Steps for this group: open the target with no worktree and see the notice, then the read-only list (side and lines, file name, first two lines of text, no quoted lines); check the items are not buttons or links and that `Enter`, `[` and `]` do nothing; at 390 px see the notice with the list as a plain column and no tabs or hint bar; press `y` or click Copy prompt, read the clipboard, check the quoted lines are in it and the `Target:` line holds the saved label. Scenario pieces: a stored Comment under a target with no worktree.
- Look: the Comments tab item without a jump (Mock states `comments-tab`, part `comment-list`).

Store, CLI and re-key (stories 44 to 45)

- Surfaces: `gx server diff-comments`, the archive and unarchive actions.
- Flows to run: none beyond the Go route tests.
- CLI and server checks: `gx server diff-comments` with the project and an epic target prints that epic's Comments (exit 0). Seed a Comment under each of the three key kinds: the epic key, a `ticket:<epic>/NN` key and the `design:<epic>` key. After the epic is archived and unarchived under another name, the command with the new address prints the same Comments (epic and done-ticket Comments on the epic target, and the Design target's Comment) and the old address prints none for any of the three keys. A new epic that reuses the old name prints none.
- New flows or scenarios to write: none beyond a fixture that archives and unarchives, which the Go tests cover.

Docs and limits (stories 47 to 48)

- Surfaces: `GLOSSARY.md` and the spec's Known limits.
- Flows to run: none.
- CLI and server checks: `GLOSSARY.md` holds an entry for each of Comment, Diff target and Fix prompt, and the Diff page entry's "Avoid" lines still hold.
- New flows or scenarios to write: none.

**Mock states**

- `$(gx tickets root)/human-review-comment-and-copy/mocks/04-keyboard-review-ui.html`, `cursor-on-line`, width 1400, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, left-panel, tabs, diff-card, saved-comment-1, saved-comment-2, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/04-keyboard-review-ui.html`, `writing-comment`, width 1400, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, left-panel, tabs, diff-card, composer, saved-comment-1, saved-comment-2, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/04-keyboard-review-ui.html`, `comments-tab`, width 1400, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, left-panel, tabs, comment-list, diff-card, saved-comment-1, saved-comment-2, saved-comment-3, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/08-narrow-screen-comments.html`, `cursor-on-line`, width 390, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, tabs, diff-card, saved-comment-1, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/08-narrow-screen-comments.html`, `writing-comment`, width 390, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, tabs, diff-card, composer, saved-comment-1, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/08-narrow-screen-comments.html`, `comments-tab`, width 390, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, tabs, comment-list.

The scenario `epic-diff` has no stored Comments today. Seeding them is a scenario piece to write (the fixture author picks how). The seeded Comments, both on file `internal/queue/claim.go` of the epic target, new side:

- saved-comment-1: new line 42 (a single context line), text "Every early return below leaves the mutex locked. Add defer q.mu.Unlock()."
- saved-comment-2: new lines 44-45 (added lines), text "Wrap ErrUnknown with the id so the log says which ticket was missing."

The fixture must give `claim.go` a diff whose new lines 42 to 46 are that context line and added lines (with deleted lines 43 and 44 above them, as in the mock). The key steps that reach each state, at the mock's width, after opening `claim.go` (`n` from the file list or a click):

- `cursor-on-line`: press `j` until the cursor is on new line 45 (an added row). Nothing else.
- `writing-comment`: press `j` until the cursor is on new line 44, press `v`, then `j` twice to extend the range to new 44-46, then press `c`, and type "Name the error after the missing ticket so the log shows which one." into the open box (do not save).
- `comments-tab`: from `writing-comment` press `Ctrl+Enter` to save, which makes saved-comment-3 (new 44-46, that text), then press `C`. The tab then lists three Comments.

At 390 px the same steps apply, with the Diff tab active, and `comments-tab` is the Comments tab itself.

## Out of Scope

- Edit, delete and Clear all for Comments (Milestone Manage comments). This Milestone ships with no way to remove a Comment.
- Vi mode in the comment box (Milestone Manage comments). The box is a plain textarea.
- Outdated marking. This Milestone only stores the quoted lines.
- Start agent (Milestone Start fix agent). Only Copy prompt is built here.
- Comments on binary or image files.
- Any backup of Comments or a git-backed home for them.
- A worktree picker for chat diffs, and chats linking themselves to a worktree (later Milestones of the Initiative).
- Paging the list when a target has very many Comments.

## Further Notes

- The Milestone tests three assumptions: the diff library's selection can be driven by keyboard on every diff kind (A1, answered yes, with a gx-owned cursor), one store keyed by Diff target serves refs, epics and worktrees (A2), and the Fix prompt is enough for an agent with no other context (A3).
- A worktree diff takes a new snapshot with new SHAs on every refetch, and a land and a merge change commit SHAs. That is why the key holds no SHA and why a Comment's SHA is only a hint.
- The Diff page's existing Files / Diff phone tabs and the wide two-column layout are the base the new tab extends.

## Slices

For reading only: gx's `slices:` list is the source. The Slices are reviewed and merged in order.

- `human-review-comment-and-copy-impl-1`: Keyboard cursor and range. Stories 1-9, 11, 12 and 25. A person walks the Diff page with a line cursor and picks a line range by keyboard.
- `human-review-comment-and-copy-impl-2`: Write and copy Comments. Stories 10, 13-24, 34-37 and 44-48. A person writes a Comment under lines, the server saves it, and Copy prompt builds one Fix prompt.
- `human-review-comment-and-copy-impl-3`: Comments list and ticket Comments on phone. Stories 26-33 and 38-43. A person lists and walks Comments, also on an Epic range and on a phone, and a gone worktree stays readable.

## Self-decided design questions

1. Question: The worktree answer carries no branch name, so where does the Fix prompt's `Target:` line get it, and where does a deleted worktree get its name? Choice: the worktree answer gains the branch. The server computes the `Target:` label from its own resolution on every save, stores it with the target, and rewrites it when archive or unarchive re-keys the target. The live page builds its `Target:` line from live data, and only the notice view of a gone worktree reads the stored label. Reason: ticket 02 wants the branch, ticket 07 wants a stored label, a stored text needs no live worktree, and a label sent by the page would be a second source that can disagree with the server and keep an old epic address after a re-key.
2. Question: Which `diff-comments-changed` events make the page refetch? Choice: any event of its project. Reason: the epic page also lists ticket targets, so key matching would miss them. The cost is one cheap extra fetch.
3. Question: Where is the Epic range's ticket-Comment merge done? Choice: in the server list route, which expands an epic target to its `done`, `open` and `cancelled` tickets. Reason: the web and the CLI verb then show the same list.
4. Question: Does the Fix prompt keep the cross-side heading form from ticket 02? Choice: no. Reason: ticket 04 and the Split view decision keep every range on one side, so the form is never needed.
5. Question: Is a blank Comment allowed? Choice: no, refused on save. Reason: an empty block tells the agent nothing.
6. Question: Where does the cursor start when a file opens? Choice: its first row. Reason: simplest and predictable.
7. Question: Does mouse selection write the same state as the keys? Choice: yes. Reason: one state avoids a mouse selection and a cursor that disagree.
8. Question: Where is the Fix prompt built? Choice: in the web, by a pure function. Reason: the web already has the file order and the copy helper, and the function is easy to unit test.
9. Question: Can a range cross commit parts? Choice: no. Reason: each part has its own patch and line numbers.
10. Question: How is a Comment's text shown? Choice: as plain text with line breaks kept. Reason: the Milestone says plain text, and markup would change the Person's words.
11. Question: Do the e2e flows need seeded Comments and a long-line file? Choice: yes, scenario content to write, the fixture author picks how. Reason: the Mock states need Comments already stored, and the no-wrap scroll test needs a long line.
12. Question: Does the large-file test need the probe page from the scroll research? Choice: no. Reason: the `epic-diff` scenario already has a 5000-line `big` file that is large, and the existing flow loads it.
