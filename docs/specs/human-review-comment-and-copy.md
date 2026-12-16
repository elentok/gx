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
4. As a reviewer, I want `n`, `p` and `/` to keep their present behaviour and every review key to ignore text boxes and keys held with Ctrl, Meta or Alt, so that typing in a box or using a browser shortcut never moves the cursor.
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
17. As a reviewer, I want a draft to belong to its file and lines, to stay while I look at another file or the page refetches, and to end on save, `Esc` or leaving the page, so that a quick look elsewhere costs nothing.
18. As a reviewer, I want a saved Comment to show as a card under its last line (side, lines, text) and a purple bar in the gutter on every line it covers, so that I see what I already said.
19. As a reviewer, I want the server to save the Comment under the page's Diff target with its file, side, lines, quoted lines and text, so that it survives a reload, another browser tab and a server restart.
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
28. As a reviewer, I want `[` and `]` to jump to the previous and next Comment in prompt order across files, wrapping like `n` and `p`, so that I can walk my Comments without the list.
29. As a reviewer, I want a jump to reopen the narrowing the Comment was written in (its commit when it is in the list, else its ticket, else the whole range) and select the first part that holds that side and those lines, so that I land on the code.
30. As a reviewer, I want a Comment that no part matches to read "Not in this diff", do nothing on jump and stay in the Fix prompt, so that nothing is lost.
31. As a reviewer on an Epic range, I want the list and the Fix prompt to include Comments written on the worktrees of the epic's tickets once each ticket is done, labelled by ticket, and a jump to open the Epic range narrowed to that ticket, so that review before and after a land is one list.
32. As a reviewer on the worktree of a claimed or paused ticket, I want the list to hold only the Comments under that worktree's own key, so that the page matches what the Queue agent worked on.
33. As a reviewer who opens a Queue agent chat's diff, I want it to use the same Comments as the ticket's worktree, so that one worktree never has two lists.

Fix prompt

34. As a reviewer, I want a "Copy prompt" button in the page header, left of Wrap, with the `y` hint, and `y` to copy from the diff or the list, so that I copy at any time.
35. As a reviewer, I want the button disabled when the target has no Comment, so that I never copy an opening with nothing under it.
36. As an agent, I want the Fix prompt to open with a short instruction, a `Target:` line, then one numbered block per Comment with file, side, lines, the quoted lines in a fence and the Person's text, so that I can fix the code with no other context.
37. As an agent, I want the blocks ordered by file in Diff page order, then by start line, with Comments of every narrowing and of the epic's done tickets together, so that I work through the code top to bottom.
38. As an agent, I want a Comment from a narrowed view to carry a `Written on commit <short SHA> (ticket <address>)` line (or `Written on uncommitted edits`), so that I know where the lines come from, while the quoted lines let me find them if the SHA changed.

Narrow screens

39. As a reviewer on a phone, I want the tabs `Files N / Diff / Comments N` with Comments as a top-level tab, so that the list has room.
40. As a reviewer on a phone, I want the same inline box and saved card, `C` to open the Comments tab, `Enter` in the list to switch back to Diff with the lines selected, and `Esc` to return without a jump, so that the flow matches the wide layout.
41. As a reviewer on a phone, I want Copy prompt on its own row under the title row, the hint bar to wrap to two lines and the open box scrolled into view, so that nothing is cut off by the on-screen keyboard.

Deleted worktrees

42. As a reviewer, I want the Comments of a deleted chat or Design worktree to be kept, and its Diff page to show the "No worktree" notice with a read-only list and Copy prompt below it (no jump), so that hand-written Comments are never lost with the worktree.
43. As a reviewer, I want that Fix prompt's `Target:` line to name the deleted worktree by the label saved with it, so that the prompt still reads sensibly.

Server, CLI and keys

44. As a maintainer, I want a read-only `gx server diff-comments` verb that prints a target's Comments, so that the server's route parity guard stays satisfied and a Comment can be checked from a terminal.
45. As a maintainer, I want archiving and unarchiving an epic to move its Comments to the epic's new address, so that a renamed epic keeps its Comments and a reused name inherits none.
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
- Archive and unarchive can rename an epic (`name-2`). The store re-keys its Comments there, as sessions are re-keyed today, so a reused name inherits nothing.
- A Comment written on a ticket's worktree stays stored under its ticket key. Once that ticket is done, the Epic range page also lists it, with a ticket label. While the ticket is claimed or paused, only its own worktree page lists it.

### Comment record

- A Comment holds: a stable id (the implementer picks the form), the target key, the file path, the side (old or new), the start and end line, the quoted lines exactly as shown at save time (no line numbers), the text, the time written, and for a Comment written in a narrowed view the short commit SHA and the ticket address.
- The ticket address is the anchor and the SHA is a hint, because land (cherry-pick) and merge (squash) change SHAs.
- A Comment written on uncommitted edits stores no SHA. A Comment written with no narrowing stores neither SHA nor ticket.
- A range is on one side only. The Fix prompt therefore has no cross-side heading form.
- The text is plain text. It is shown with line breaks kept and never read as markup. Text that is blank after trimming is refused.
- The server does not check that the quoted lines match the repository. It stores what the page sends.
- The store keeps, with each target, the label the Fix prompt's `Target:` line uses, written from the page on every save.

### Comment store

- One JSON file per project, in a `diff-comments` folder of the server state dir, written atomically (temp file, then rename), in a new leaf server package. The Diff package stays read-only.
- Writes serialize under one lock per store, so two browser tabs never lose each other's Comment.
- Write routes are web-only (no socket handler). The list route is a web read and so needs the CLI verb. Every route needs its entry in the web mux's allowlist test. The implementer picks the route paths, which sit beside the other Diff routes.
- The list route takes the project and the target. For an epic target it returns the epic's own Comments plus Comments under the `ticket:<address>` keys of that epic's done tickets, each marked with its ticket label. Other targets return only their own key.
- Comment volume was not measured. The list route returns every Comment of the target in one answer. If that proves slow, a later Milestone adds paging.
- Store events: a server event `diff-comments-changed` carrying the project and the target key. The Diff page subscribes on the connection (the Diff page has no event hook today), and refetches the list on any event of its project, on resync and on reconnect. Comments stay out of the snapshot.
- The save write only adds a Comment. The store has no edit, delete or clear code in this Milestone.

### Row model and cursor

- A pure row model is built from each file's patch for Unified and Split view. It lists every row the Person can stand on: its file, part index, side, old line, new line, the row kind (deleted, added, context) and its gap state. The cursor and range are values over this model, not DOM reads. The model is the highest seam for the walking rules and is unit tested.
- Cursor order in a change block: deleted lines first, then added lines, in both views. A context row has both old and new numbers. This is the library's Unified order. In Split view the library draws deletion i and addition i side by side (one screen row per old/new pair), so after the last deleted line the cursor moves back up to the first added line. This is accepted: one order for both views keeps the keys view-independent (ticket 12 probe). The model records each row's Split row number (`getLineIndex(line, side)[1]`) because two cursor positions can share one scroll target.
- The library's range draw in Split view also tints the paired cell of the other side, and it draws a new-side range across deleted rows without error (a mouse drag or an old saved Comment can pass one in). So gx draws its own range tint per cell from the row model, and the model never produces a new-side range that crosses a deleted row.
- The cursor and selection live above the diff body. They hold the file, the part index (for a narrowed view with one patch per commit), the anchor and the head. They survive a worktree refetch, which unmounts the diff body and gives new snapshot SHAs.
- A range has one side. A range that starts on a context row counts as the new side. A range on the old side may pass through context rows, using their old line numbers. A range stops at a row of the other side: `j` and `k` do nothing there. A range never leaves its part.
- As a result a new-side range that starts on a context row above a change block with deleted rows stops at the first deleted row. The Person starts such a range on an added row instead.
- The plain cursor walks across parts in commit order and across files only with `n` and `p`. When a file opens, the cursor starts on its first row.
- The diff library's controlled line selection draws the range. The library has no keyboard cursor, so the gx code draws the cursor row (blue bar) and tints the range blue. The diff library's mouse selection callbacks write the same cursor and range state, and its echo of a controlled change is treated as idempotent.
- After a refetch, if the cursor's row is gone, the cursor moves to the nearest row on the same side. Gap logic waits until the file's blobs have loaded, because the library answers "renderable" before they load.
- Collapsed gaps have no row: `j` and `k` skip them. `o` expands the gap next to the cursor, or loads a collapsed large or generated file ("Load diff"). Commenting on such a file starts after it is loaded. Keyboard expand uses the library's expand call, since the expand rows are not focusable.
- Binary and image files have no rows and take no Comment.
- Annotations (the composer and saved cards) are drawn only on lines that hold one, not on every changed line.

### Keys

- `j` / `k` (or arrows): move. `v`: start or end a range. `Shift+j` / `Shift+k`: extend. `c` or `Enter`: open the box on the cursor line or range. `Ctrl+Enter`: save. `Esc`: cancel and drop the draft, or end a range. `[` / `]`: previous and next Comment, selecting its lines. `C`: open the Comments tab and focus the list. `y`: copy the Fix prompt. `o`: expand or load. `n`, `p`, `/`: unchanged.
- In the list: `j` / `k` move, `Enter` jumps to the Comment's lines and returns focus to the diff, `Esc` returns to the diff.
- One document-level handler owns these keys. It skips text boxes and any key held with Ctrl, Meta or Alt (except `Ctrl+Enter` inside the box). It does nothing while a modal or the file filter box has focus.
- A hint bar at the foot of the diff card names the keys of the current mode (diff, range, writing, list).

### Scroll into view

- The cursor row ends up visible after every cursor move, including a jump to a row the virtualizer has not drawn.
- Two steps. Step 1: the diff library's line position call and the virtualizer's scroll, to bring the row into the drawn window. Step 2: once the row exists, scroll it into view with "nearest" block alignment. Both are needed: step 1 alone leaves the row outside a pane shorter than the box and misses on downward jumps with Wrap on. Step 2 alone cannot reach an undrawn row. The library's reveal call only expands a gap and is not a scroll.
- The diff pane's scroll padding at the top equals the sticky path header's height, so a row scrolled up to the top does not sit under the header.
- This was run in Chromium on a 6000-line file, in a probe page. Annotation rows, a trailing collapsed gap, the narrowed parts view, a worktree refetch and no-wrap horizontal scroll were not run. This spec makes them required tests (see Testing Decisions).

### Comment box and cards

- The box is a `prose` TextBox (see the text-box docs) with a real label, a fixed name and a hidden label as its look needs. It opens inline under the last selected line, with the file, side and line numbers in its heading. Its text is 16px on narrow screens.
- A saved Comment is a card under its last line with its side, lines and text, and a purple bar in the gutter on every line it covers. The cursor row has a blue bar. The approved mocks (see Mock states) are the look reference.
- The page scrolls the open box into view on open.

### Comments tab

- A "Comments N" tab beside "Files N" in the left column. Each item shows side and lines, file name and the first two lines of the text. A ticket Comment on an Epic range shows its ticket label.
- The same list component is used in the read-only deleted-worktree view, with jumping turned off.

### Jumping

- Jump reopens the narrowing: by the Comment's commit when it is in the commit list, else by its ticket, else the whole range. For uncommitted edits it reopens the uncommitted row. It then selects the first part (commit order) that holds that side and those line numbers.
- When nothing matches, the list item reads "Not in this diff", the jump does nothing, and the Comment stays in the Fix prompt.
- `[` and `]` follow prompt order across files and wrap, like `n` and `p`.

### Fix prompt

- Built in the web by a pure function from the list answer and the Diff page's file order, then copied with the existing copy helper. The CLI does not print a Fix prompt.
- Text, in order: the opening instruction: "Fix the review comments below. Each comment gives a file, a line range, the quoted lines and the Person's text. Change only what a comment asks for. When done, run the project's checks and list the comments you did not fix, with a reason."; a `Target:` line; one numbered block per Comment.
- The `Target:` line holds the epic address, the two refs as typed (for example `main...feature`), or the worktree branch name. Never a worktree path. The worktree answer today carries no branch name, only the label for the page, so the worktree answer gains the branch. The store saves the `Target:` text with the target (see Comment record), and the notice view of a deleted worktree uses it.
- Block heading: `## N. <file>, <old|new> side, lines A-B`. Under it the quoted lines in a code fence, exactly as stored, with no line numbers. The fence is longer than any backtick run in the quoted lines. Under the fence, the Person's text.
- A narrowed Comment adds one line under the heading: `Written on commit <short SHA> (ticket <address>)`. A Comment on uncommitted edits adds `Written on uncommitted edits`. Other Comments add none. A Comment from an epic's done ticket also names the ticket.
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
- A chat or Design worktree that is gone makes the Diff page answer "no worktree". The page keeps its notice and adds below it a read-only list (file, side, lines, quoted lines, text) and Copy prompt. There is no jump.
- A Queue agent chat with no live session, and a Design with no worktree, are such cases today.

### CLI verb

- `gx server diff-comments` is read-only and sits next to `gx server diff-files`. It takes the same project and target arguments as the Diff verbs and prints the same answer as the list route. The implementer picks flag names to mirror the other Diff verbs. It exists to satisfy the route-to-verb parity guard and to inspect Comments from a terminal. Writes stay web-only.

### Web-first

No copy or flow sends the Person to the TUI or a CLI.

### Known limits

- No backup. Comments live only in the server's state dir. Deleting that dir or moving to another machine loses every Comment. A backup can come later without changing the file format.
- Comments of a deleted worktree that no page reaches, other than its notice view, stay stored with no way to remove them in this Milestone.
- A new-side range that starts on a context row cannot reach added rows past deleted rows of the next change block (see Row model and cursor).

## Testing Decisions

A good test checks behaviour a person sees, through the highest seam that can show it: a key press and what the page shows, a route answer, a copied text. It does not assert internal state, class names or call counts. Follow the gx test guidelines (no fixed sleeps, wait on a state, fake timers for product timers).

Seams, each with its reason:

- **The pure row model** (new, unit tests). The walking rules are the heart of the feature and are pure data. Tests cover Unified and Split order, context rows on either side, ranges stopping at the other side, a range on the old side through context rows, gaps skipped, narrowed parts with a part index, the nearest-row move after a refetch, and the annotation rows the model reports.
- **The Fix prompt builder** (new pure function, unit tests). Exact text for: the opening, the `Target:` line for each target kind, a fence longer than a backtick run, a narrowed Comment, uncommitted edits, the order across files, narrowings and done tickets, the disabled-when-empty state.
- **The server store routes** (Go tests at the route level, like the stats pins routes). Add and list, the epic list with done tickets, one project never seeing another's, blank text refused, the event `diff-comments-changed`, reload after a restart, atomic write, archive and unarchive re-key, the allowlist test for the web mux. Prior art: the stats pins tests and the workspaces store tests.
- **The Diff page in vitest** (existing seam, using the existing diff render test helper). Keys through the page: `j`, `k`, `v`, `Shift+j`, `c`, `Ctrl+Enter`, `Esc`, `[`, `]`, `C`, `y`; keys ignored in text boxes; `n`, `p`, `/` unchanged; the draft kept across a file switch and a worktree refetch; the three phone tabs; the deleted-worktree notice view; the Comments list; the disabled Copy prompt. Annotation rows (composer and saved card) and narrowed parts (one patch per commit, a range that stops at a part edge) must be covered here at the state level, as must the refetch (cursor, selection and draft survive, the cursor moves to the nearest same-side row).
- **A CLI parity check** (existing test of route to verb). It gains the new route and verb so `gx server diff-comments` stays in step with the list route.
- **Playwright flows** (new, two). Only a real browser shows scrolling, sticky headers, no-wrap horizontal scroll and a refetch of a real worktree. See New e2e flows.

Required browser tests (from the scroll research, which did not run them): the cursor stays visible next to annotation rows (an open composer and saved cards), in a narrowed view of several parts, after a worktree refetch, and with Wrap off and a long line that scrolls sideways. The existing `epic-diff` scenario already has a 5000-line file that the existing flow loads with "Load diff", so the large-file jumps need no probe page. The research ticket said no fixture has a large file. That is wrong.

Prior art: the existing Diff page flows (scenario `epic-diff`, and "Worktree diff targets" on `worktree-diff`), the Diff page, diff body and file card vitest files, the stats pins route tests.

## New e2e flows

New e2e flows: 2

1. **Keyboard review** on scenario `epic-diff`. At 1400 px the flow moves the cursor with `j` and `k`, selects a range with `v`, writes and saves a Comment with `Ctrl+Enter`, reloads the page and sees the Comment, opens the Comments tab with `C`, jumps with `Enter`, walks with `[` and `]`, and reads the copied Fix prompt text from the clipboard. It loads the 5000-line `big` file with "Load diff", jumps the cursor far down it and checks the cursor row is visible. It checks the cursor stays visible next to an open composer and a saved card, in a narrowed view, and with Wrap off on a long line that scrolls sideways. A vitest or Go test cannot cover it: scroll position, the virtualizer, the sticky header, the clipboard and a reload need a real browser and the real server. The scenario needs a very long line in a diffed file and (for the Mock states) Comments seeded by the fixture. The fixture author picks how.
2. **Worktree review targets and phone** on scenario `worktree-diff`. At 1200 px a chat worktree gets a Comment, the declared window-focus refetch runs, and the cursor, range and an unsaved draft survive. A claimed ticket's worktree page lists only its own Comments. A target whose worktree is gone shows the notice, the read-only list and Copy prompt. At 390 px the page has the tabs `Files / Diff / Comments`, `C` opens Comments, `Enter` returns to Diff with the lines selected, and nothing scrolls sideways. A vitest test cannot cover it: it needs a real worktree refetch on window focus, a real stored target and a real 390 px layout. The scenario needs a stored Comment under a target with no worktree. The fixture author picks how.

## Verification

Each group below runs against a temporary gx server after the epic is built. "Keyboard review" and "Worktree review targets and phone" are the two new flows above. "Diff page" and "Worktree diff targets" are the existing flows in the flow catalog.

Cursor and range (stories 1 to 12, 46)

- Surfaces: the Diff page on scenario `epic-diff` (refs, Epic range) and `worktree-diff` (Worktree diff), Unified and Split.
- Flows to run: "Diff page" (`epic-diff`) and "Worktree diff targets" (`worktree-diff`) still pass. Run the new "Keyboard review" for `j`, `k`, `v`, `Shift+j`, `o`, scroll into view on `big` and the narrowed view, Split order and the side stops, and the new "Worktree review targets and phone" for the cursor surviving the refetch.
- CLI and server checks: none for these stories.
- Model and component tests: in Split view with a change block of unequal deletions and additions, `j` walks all deleted lines then all added lines, and each row carries its Split row number; a new-side range never crosses a deleted row; the range tint covers only the range's own cells.
- New flows or scenarios to write: both new flows (see New e2e flows). Mouse selection feeding the same state, and no cursor on binary or image files, are covered by the Diff page vitest tests and one step of "Keyboard review".
- Look: Mock states `cursor-on-line` (wide and narrow).

Writing and saving (stories 13 to 22)

- Surfaces: the Diff page on scenario `epic-diff` at 1400 px; the server routes.
- Flows to run: "Diff page"; new "Keyboard review" for the box, `Ctrl+Enter`, `Esc`, the card and gutter bar, a reload and a second browser tab.
- CLI and server checks: `gx server diff-comments` for the saved target prints the new Comment with its file, side, lines, quoted lines and text, and exit code 0. The same command for another project prints none of it.
- New flows or scenarios to write: "Keyboard review". A second page in the flow checks the event: a Comment saved in the first page shows in the second without reload.
- Look: Mock states `writing-comment` (wide and narrow) and `cursor-on-line` (wide and narrow).

Narrowed views, jumping and ticket Comments (stories 23 to 25, 28 to 33)

- Surfaces: the Diff page on `epic-diff` narrowed to commits, one ticket and the uncommitted edits; the Epic range page with a done ticket; a ticket's worktree on `worktree-diff`.
- Flows to run: "Diff page" and "Worktree diff targets"; new "Keyboard review" for a Comment written in a narrowed view, `[` and `]`, a jump that reopens the narrowing, and "Not in this diff"; new "Worktree review targets and phone" for the claimed ticket page listing only its own Comments.
- CLI and server checks: `gx server diff-comments` for the epic target lists the epic's own Comments and those of its done tickets with their ticket label, and for a claimed ticket's worktree lists only its own.
- New flows or scenarios to write: both new flows.
- Look: Mock states `comments-tab` (wide).

Comments list (stories 26 to 27)

- Surfaces: the Comments tab on the Diff page at 1400 px, scenario `epic-diff`.
- Flows to run: new "Keyboard review" (`C`, `j`, `k`, `Enter`, `Esc`, the list count and first two lines of text).
- CLI and server checks: none.
- New flows or scenarios to write: "Keyboard review".
- Look: Mock states `comments-tab` (wide).

Fix prompt (stories 34 to 38)

- Surfaces: the page header Copy prompt button and the `y` key, scenario `epic-diff`.
- Flows to run: new "Keyboard review": with no Comment the button is disabled; with Comments it copies the Fix prompt, and the flow reads the exact text from the clipboard.
- CLI and server checks: `gx server diff-comments` output matches the Comments in the copied prompt (file, side, lines, quoted lines, text).
- New flows or scenarios to write: "Keyboard review".
- Look: Mock states `cursor-on-line` (wide and narrow), for the button in the header.

Phone (stories 39 to 41)

- Surfaces: the Diff page at 390 px, scenario `worktree-diff` (and `epic-diff` for the Look).
- Flows to run: new "Worktree review targets and phone"; the existing "Diff page" 390 px steps still pass.
- CLI and server checks: none.
- New flows or scenarios to write: "Worktree review targets and phone".
- Look: Mock states `cursor-on-line`, `writing-comment` and `comments-tab` at 390 px.

Deleted worktree (stories 42 to 43)

- Surfaces: the Diff page of a chat or Design target whose worktree is gone.
- Flows to run: new "Worktree review targets and phone" (notice, read-only list, Copy prompt, no jump); the existing "Worktree diff targets" notice step still passes.
- CLI and server checks: `gx server diff-comments` for that target still prints its Comments.
- New flows or scenarios to write: a stored Comment under a target with no worktree, in "Worktree review targets and phone".

Store, CLI and re-key (stories 44 to 45)

- Surfaces: `gx server diff-comments`, the archive and unarchive actions.
- Flows to run: none beyond the Go route tests.
- CLI and server checks: `gx server diff-comments` with the project and an epic target prints that epic's Comments (exit 0). After the epic is archived and unarchived under another name, the command with the new address prints the same Comments and the old address prints none.
- New flows or scenarios to write: none beyond a fixture that archives and unarchives, which the Go tests cover.

Docs and limits (stories 47 to 48)

- Surfaces: `GLOSSARY.md` and the spec's Known limits.
- Flows to run: none.
- CLI and server checks: `GLOSSARY.md` holds an entry for each of Comment, Diff target and Fix prompt, and the Diff page entry's "Avoid" lines still hold.
- New flows or scenarios to write: none.

Mock states

- `$(gx tickets root)/human-review-comment-and-copy/mocks/04-keyboard-review-ui.html`, `cursor-on-line`, width 1400, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, left-panel, tabs, diff-card, saved-comment-1, saved-comment-2, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/04-keyboard-review-ui.html`, `writing-comment`, width 1400, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, left-panel, tabs, diff-card, composer, saved-comment-1, saved-comment-2, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/04-keyboard-review-ui.html`, `comments-tab`, width 1400, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, left-panel, tabs, comment-list, diff-card, saved-comment-1, saved-comment-2, saved-comment-3, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/08-narrow-screen-comments.html`, `cursor-on-line`, width 390, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, tabs, diff-card, saved-comment-1, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/08-narrow-screen-comments.html`, `writing-comment`, width 390, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, tabs, diff-card, composer, saved-comment-1, hint-bar.
- `$(gx tickets root)/human-review-comment-and-copy/mocks/08-narrow-screen-comments.html`, `comments-tab`, width 390, fixture scenario `epic-diff` (with Comments already stored), parts header, copy-prompt, tabs, comment-list.

The scenario `epic-diff` has no stored Comments today. Seeding Comments for these states is a scenario piece to write (the fixture author picks how).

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

## Self-decided design questions

1. Question: The worktree answer carries no branch name, so where does the Fix prompt's `Target:` line get it, and where does a deleted worktree get its name? Choice: the worktree answer gains the branch, and the store saves the `Target:` text with the target on every save, which the notice view reads. Reason: ticket 02 wants the branch, ticket 07 wants a stored label, and a stored text needs no live worktree.
2. Question: Which `diff-comments-changed` events make the page refetch? Choice: any event of its project. Reason: the epic page also lists ticket targets, so key matching would miss them. The cost is one cheap extra fetch.
3. Question: Where is the Epic range's ticket-Comment merge done? Choice: in the server list route, which expands an epic target to its done tickets. Reason: the web and the CLI verb then show the same list.
4. Question: Does the Fix prompt keep the cross-side heading form from ticket 02? Choice: no. Reason: ticket 04 and the Split view decision keep every range on one side, so the form is never needed.
5. Question: Is a blank Comment allowed? Choice: no, refused on save. Reason: an empty block tells the agent nothing.
6. Question: Where does the cursor start when a file opens? Choice: its first row. Reason: simplest and predictable.
7. Question: Does mouse selection write the same state as the keys? Choice: yes. Reason: one state avoids a mouse selection and a cursor that disagree.
8. Question: Where is the Fix prompt built? Choice: in the web, by a pure function. Reason: the web already has the file order and the copy helper, and the function is easy to unit test.
9. Question: Can a range cross commit parts? Choice: no. Reason: each part has its own patch and line numbers.
10. Question: How is a Comment's text shown? Choice: as plain text with line breaks kept. Reason: the Milestone says plain text, and markup would change the Person's words.
11. Question: Do the e2e flows need seeded Comments and a long-line file? Choice: yes, scenario content to write, the fixture author picks how. Reason: the Mock states need Comments already stored, and the no-wrap scroll test needs a long line.
12. Question: Does the large-file test need the probe page from the scroll research? Choice: no. Reason: the `epic-diff` scenario already has a 5000-line `big` file that is large, and the existing flow loads it.
