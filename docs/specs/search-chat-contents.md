# Find text: search inside every open item

## Problem Statement

The Person remembers what was written or said, but not the name of the item that holds it. The jump
menu matches names only. Closed chats searches messages, but only of stopped and removed chats. So
the Person opens chats, Designs and tickets one by one to find the right one.

## Solution

A new web window, **Find text**. Leader then `f`, or the "Find text" row in the command palette,
opens it. On a phone or a touch screen, a button in the jump menu opens it. While the Person types, the window lists
the open items whose text holds the query, each with its matching line. A click or Enter opens the
item.

## User Stories

1. As a Person at a keyboard, I want Leader then `f` to open Find text from any page, so that I can
   search without leaving what I am doing.
2. As a Person, I want a "Find text" row in the command palette, so that I can open the search
   without knowing its chord.
3. As a Person on a phone or a touch tablet, I want a "Find text inside items" button in the jump menu, so that I can
   search without a keyboard shortcut.
4. As a Person, I want the list to follow what I type, so that I find the item as soon as I have
   typed enough of it.
5. As a Person, I want open chats found by their name and by what I and the agent wrote in them,
   stopped chats included, so that I can get back to a conversation.
6. As a Person, I want Designs found by their name, their map text and what was said in their
   conversations, so that I can find the Design where something was discussed.
7. As a Person, I want chat drafts and Design drafts found by what I wrote in them, so that I can
   get back to an idea I have not started.
8. As a Person, I want epics, tickets, Initiatives and open follow-ups found by their title and
   text, in every workspace, so that written work is found too.
9. As a Person, I want each row to show the item's name, kind, project and matching line with the
   word marked, so that I can pick the right one without opening it.
10. As a Person, I want a click or Enter to open the item, and the arrows to move between rows, so
    that I get there fast.
11. As a Person, I want title matches first and then the most recently changed, so that the likely
    item is near the top.
12. As a Person, I want to be told when there are more matches than the list shows, so that I know
    to type more.
13. As a Person, I want to be told when nothing matches, so that I do not wait for a result.
14. As a Person, I want to be told when a search fails and to retry it, so that a failure does not
    look like no match.
15. As a Person, I want Escape, a click outside or Close to close the window, so that I can go back
    to what I was doing.

## Implementation Decisions

### Server route

- One new read-only route, served to the web only: behind the login, with no socket handler and so
  no CLI verb. It takes the query and returns up to 50 rows and the total count of matching items.
- A row holds the item's kind, its name, its project, what the web needs to build its address, and
  the matching line. The line is empty for a name match. It is the whole line with outer spaces
  removed; the web cuts it.
- The web builds each address with its existing address helpers. The server sends no URL.
- A new server package owns the search. The implementer picks the package, route and field names.
- A failure that stops the whole search, such as sessions that cannot be listed, is an error
  status. One project, draft store or file that cannot be read is logged and skipped.

### What is read

- **Chat:** every chat the sidebar shows as a chat, running or stopped, in every workspace. One row
  for each chat identity. Its name is the one the jump menu shows (the session name, else its
  ticket, else its id). It opens the chat's live session, else the one that changed last. Its text
  is the Person's and the agent's text in all its conversations, as Closed chats searches it. Tool
  calls, command output and subagent conversations are not read.
- **Design:** every map epic. Its name is its folder name. Its text is its map text and its
  conversations: every conversation record whose ticket is the map or one of its map tickets,
  matched by address as cost totals do.
- **Chat draft:** the label the sidebar shows, plus the draft's name and brief.
- **Design draft:** the label the sidebar shows, plus the draft's slug and idea.
- **Epic and Initiative:** folder name, and title and body from the loaded ticket index. Backlog
  epics are epics. An Initiative is its own kind.
- **Heading:** the heading of an epic, Initiative or Design is part of its text, not its name.
- **Ticket:** every ticket of an epic, a backlog epic, an Initiative or a map, done and cancelled
  ones included. Title and body, from the loaded index.
- **Follow-up:** title and body of the follow-ups the Follow-ups page lists as open, taken from the
  same code that builds that page. Claimed and judge-decided ones are left out.
- **Not read:** one-offs and archived one-offs, archived follow-ups, archived epics, removed chats,
  frontmatter, separate log files, other files in an epic folder, and the conversations of Queue,
  Fix and Triage agents. What counts as a one-off follows `oneoff.IsOneOffEpic`, so an old one-off
  with its own single-ticket epic is left out too.
- The `follow-ups` epic gives follow-up rows only, never an epic or ticket row.
- Claude and Codex conversations are read alike.

### Matching and order

- One phrase, ignoring case and outer spaces, matched inside one line of text or inside the name.
- The shortest query is 2 characters after outer spaces are removed, counted as Unicode characters.
  The web sends no request for a shorter one, and the server returns no rows for it.
- One row per item, with the first matching line. A match in the name returns no line.
- A match in a ticket is a row for that ticket. The epic or Design gets its own row only when its
  own name, text or conversations match.
- Name matches come first, then text matches. In each group the item changed last comes first, by
  the newest modification time of the files its text comes from: session details and conversation
  files for a chat, the map file and conversation files for a Design, the draft or ticket file for
  the rest. The item's address breaks a tie.

### Speed

- The server keeps the extracted text of each conversation file in memory, keyed by path, size and
  modification time. Each search checks size and time and reads a changed file again whole.
- The lookup from item to conversation files (conversation records and the list of conversation
  files) is kept for 10 seconds. The first search after that rebuilds it, and drops the kept text
  of files that no open item uses. So a new conversation can take 10 seconds to be found by its
  text. Its name is found at once.
- Session details, tickets, drafts and follow-ups are read fresh for each search.
- Nothing is built at server start. The first search after a restart builds the text and lookup.
- No database and no index on disk.
- A cancelled request stops between two files. Text already read stays. Searches that arrive
  together share one build, and cancelling one does not fail the others.
- A missing conversation file is skipped. An unreadable one is skipped with one log warning until
  the file changes. The item is still found by its other text. The window shows no error.

### Shared conversation reader

- The code that groups sessions and records into chats, finds the conversation files, picks the
  written text and finds the matching line moves out of the Closed chats package into a package that
  Closed chats and Find text both use. Neither copies it.
- Closed chats behaves as before and still reads its files on each request.

### The window

- Layout, words and part names are those of the approved mock. From 640px up, tablets included, it
  is 720px wide and at most the screen width minus 32px, with no Close button. Below 640px (a
  phone) it is full screen with a Close button. It has the box, the list and, when needed, the line
  about more matches.
- The window's name is "Find text". The box's placeholder is "Find text in open items…".
- It has no address of its own. It is part of the app shell, like the jump menu.
- The query is empty each time the window opens.
- A request is sent on every change of the query, with no delay, as on the Closed chats page. The
  earlier request is cancelled and a late answer is ignored.
- The window does not search again on server events. Neither the server nor the browser stores any
  state about a search.
- The list shows one of these:
  - Fewer than 2 characters: "Type 2 or more characters".
  - No answer on screen yet and a request running: "Searching…".
  - An answer: its rows, or "No match" when it has none. The answer on screen stays until the next
    one arrives, and its marks use the query that found it.
  - The request for the current query failed: "The search failed" with a Retry button, in place of
    any rows. Retry sends the same query and shows "Searching…". A server restart during a search
    ends here.
- Going below 2 characters drops the answer on screen.

### Rows

- Name on the left, "Kind · project" on the right, the matching line under them. With no project the
  right side shows the kind only. A row shows no workspace and no session state.
- Kinds: Chat, Design, Chat draft, Design draft, Epic, Ticket, Initiative, Follow-up. Map tickets,
  backlog tickets and Initiative tickets are "Ticket".
- The first place the query appears is marked. A name match marks the name and has no second line.
- The matching line takes one line on tablet and desktop, and up to two on a phone. A long one starts with "…"
  32 characters before the word.
- Below the list, only when the total is over 50: "Showing the first 50 of N. Type more to narrow."
  N is the total the server returned: all matching items. It is shown in this one place.

### Keys, clicks, focus and Escape

- Opening puts focus in the box, on phone, tablet and desktop.
- A new answer selects the first row.
- Arrow up and down move the selected row, wrap at the ends and keep it in view. Enter opens the
  selected row that is on screen, also while a newer search is loading. With no rows they do
  nothing. Hover does not move the selection. Modifier-clicks and text composition behave as in the
  jump menu. The jump menu and Find text share the code for these keys.
- A click or Enter closes the window and opens the item. When that page is already shown, the window
  only closes.
- Escape closes the window in every state, also with text in the box. The window has no layer of its
  own inside it. A click outside closes it on desktop and tablet. A phone has the Close button.
- Escape, Close, a click outside and a pick of the page already shown return focus to the element
  that had it when Find text opened. Opened from the command palette, that is what had focus before
  the palette. When that element is gone, as after the jump menu's button, focus goes to the page's main
  heading. A pick that opens another page follows that page's focus rules.
- Tab goes from the box to the Close button on a phone, and to the Retry button in the failed state.
- While the window is open, the Leader key, Cmd/Ctrl+K and Cmd/Ctrl+P do nothing, as they do under
  the jump menu.
- No button in the window is ever disabled.

### Opening it

- **Chord:** `f`, labelled "Find text", an app chord after Scratchpad. It follows the chord rules: it
  works from a text box and does not open while a dialog or another layer is open.
- **Command palette:** a "Find text" row after "Next question", with no second line. It follows the
  palette's rules.
- **Jump menu button:** a "Find text inside items" button pinned under the jump menu's box. It shows
  on a phone, and on any width when the primary pointer is touch (`useCoarsePointer`). In both jump
  menu layouts it is the mock's button, full width, between the box row and the list. It closes the
  jump menu and opens Find text with an empty box. It does not carry over words typed in the jump
  menu. Tab reaches it after the box, or after the jump menu's Close button on a phone. The jump menu's own matching,
  rows and keys do not change.

### Mock check tool

- The click list of a mock state takes three more entries, beside a selector and `hold:<text>`:
  `press:<key>` presses a key or key combination, `type:<text>` types into the focused element, and
  `fail:<text>` makes requests with that text in their URL fail, from the opening of the page on.
- `gx mock save` and `gx tickets mock clicks` accept the same entries, and their help texts and the
  gx skills that describe the click list name them.
- It is built before the Find text screens, so their mock checks reach all 11 states.
- The installed `gx` does not know these entries until it is rebuilt. Until then, every ticket that
  sets or checks them runs `go run . tickets mock clicks` and `go run . tickets mock check` from its
  worktree.

## Testing Decisions

A good test checks what the Person sees or what the route returns, not how the cache or the window
is built.

- **Seam 1: the server route**, against a real server fixture with seeded tickets, drafts, sessions
  and conversation files. It is the highest server seam and covers kinds, what is left out,
  matching, minimum length, order, the limit and total, a changed file, a missing and an unreadable
  file, and both harnesses. Prior art: the server tests built with the ticket-writing helpers, and
  the Closed chats search tests.
- **Seam 2: the window in vitest**, with a fake fetch: states, words, marking and cut, keys, focus,
  Escape, focus return on close, cancel and late answers, and when the jump menu shows its button. Prior art: the jump menu, command palette and Closed chats page
  tests.
- The chord table and command palette tests gain the new entry. So do any tests that assert the full
  list of chords or commands.
- The existing Closed chats tests guard the move of the shared reader, with no change in what they
  expect.
- The route is in the web's read routes. The CLI parity rule does not apply, since it has no socket
  handler.
- The fixture scenario `find-text` holds one item for each row of the mock. It is copied from branch
  `prototype/search-chat-contents-03`, with file times set so the rows come in the mock's order.
  `find-text-many`, copied from the same branch, adds 121 matching tickets older than those.
- The new click list entries are tested at the seam the `hold:` entry is tested at.

## New e2e flows

New e2e flows: 1

- **Find text**, scenario `find-text`. Leader then `f`, type "retry", see the rows from the real
  server, move with the arrows and open one with Enter; open again from the command palette and
  close with Escape; at phone width open from the jump menu's button and tap a row. Vitest and Go
  tests cannot cover the real keyboard and focus order, the real round trip from conversation files
  to rows, the move across pages and the phone layout.

## Verification

Opening (stories 1 to 3, 15)

- Mock checks run as `go run . tickets mock check`, since the states press keys and type.
- Catalog flows: Chords (`chords.e2e.ts`), `jump.e2e.ts` 22, and Workspaces touch
  (`workspaces.e2e.ts`), which checks the jump menu as a popover at 744px.
- CLI and server verb checks: none; the feature has no CLI verb.
- New flows: "Find text" on the new scenario `find-text`.
- On the `find-text` scenario at desktop width, press the Leader key then `f` on the Epics page and
  inside a text box: the window opens with focus in an empty box. Open it from the command palette's
  "Find text" row. With a dialog open, the chord does nothing. Escape, with text typed, and a click
  outside each close it. Cmd/Ctrl+K and Cmd/Ctrl+P do nothing while it is open. After a close,
  focus is back in the text box it came from, also when Find text was opened from the palette.
- At 390px, open the jump menu from the sidebar's Search button, type a word, press "Find text
  inside items": the window is full screen with an empty box, and Close closes it, with focus on
  the page's main heading. At desktop width
  with a mouse, the jump menu has no such button.
- At tablet (744px) and desktop width with a touch primary pointer, the jump menu shows the button,
  full width under the box. Tap it: the window opens with focus in the box, at most the screen width
  minus 32px and with no Close button, and a result row's matching line takes one line. Tap outside
  the window: it closes.

Searching states (stories 4, 13, 14)

- Mock checks run as `go run . tickets mock check`, since the states press keys, type and fail a
  request.
- Catalog flows: none covers this.
- CLI and server verb checks: none; the route is web only.
- New flows: "Find text" on the new scenario `find-text`.
- On the `find-text` scenario, open Find text. With one character the list says "Type 2 or more
  characters" and no request is sent. Type "retry": rows appear and follow each change. Type "zebra
  crossing": "No match". Make the search request fail in the browser and change the query: "The
  search failed" with Retry. Let requests through and press Retry: the rows for the same query show.

What is found (stories 5 to 8)

- Catalog flows: 282 (Restore a removed chat), to see that the Closed chats search still works.
- CLI and server verb checks: none; the route is web only.
- New flows: "Find text" on the new scenario `find-text`.
- On the `find-text` scenario, type "retry": the list holds a Design and a Ticket found by name, and
  a Chat (Codex, stopped, found by what the agent wrote), a Design, a Chat draft, an Initiative and
  a Follow-up found by text.
- Add to the fixture, then search for a word unique to each: a running Claude chat, text said in a
  Design's conversation, a Design draft, an epic body and a backlog ticket, in a workspace that is
  not active. Each is listed. A Design found by its conversation opens the Design page.
- Remove a found chat and archive a found epic: the next change of the query no longer lists them.
  A word that only a one-off holds lists nothing.
- On the Epics page, Cmd/Ctrl+K still matches names only.

Rows and opening (stories 9 to 11)

- Mock checks run as `go run . tickets mock check`, since the states press keys and type.
- Catalog flows: none covers this.
- CLI and server verb checks: none; the route is web only.
- New flows: "Find text" on the new scenario `find-text`.
- On the `find-text` scenario, type "retry": each row shows name, "Kind · project" and, for a text
  match, the line with "retry" marked; name matches mark the name, have no second line and come
  first; the first row is selected. Arrows move and wrap. Enter opens the selected item's page, and a
  click opens its row's page, for a chat, a chat draft, a Design, a ticket, an Initiative and a
  follow-up. Picking the item of the page already shown only closes the window. Change one item's
  file and search again: it moves to the top of its group.

More than fit (stories 12)

- Catalog flows: none covers this.
- CLI and server verb checks: none; the route is web only.
- New flows: none; the server test covers the limit and total, and vitest the line.
- On the `find-text-many` scenario, type "retry": 50 rows and "Showing the first 50 of 128. Type
  more to narrow."
- Mock checks run as `go run . tickets mock check`, since the states press keys and type.

**Mock states**

The mock does not draw the tablet or touch layouts of the jump menu and the window. The touch step
under "Opening" checks them.

- `results`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 1280,
  `find-text`, parts find-text, search, list, row-1 to row-7. Press Leader then `f` and type
  "retry".
- `phone-results`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 390,
  `find-text`, parts find-text, search, list, row-1 to row-7. Open the jump menu from the sidebar,
  press "Find text inside items" and type "retry".
- `nothing-typed`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 1280,
  `find-text`, parts find-text, search, list, note. Press Leader then `f`.
- `searching`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 1280,
  `find-text`, parts find-text, search, list, note. Hold the search request in the browser, open
  Find text and type "retry".
- `more-than-fit`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 1280,
  `find-text-many`, parts find-text, search, list, row-1 to row-7, more. Press Leader then `f` and
  type "retry".
- `no-match`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 1280,
  `find-text`, parts find-text, search, list, note. Open Find text and type "zebra crossing".
- `failed`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 1280,
  `find-text`, parts find-text, search, list, note. Make the search request fail in the browser,
  open Find text and type "retry".
- `chord-box`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 1280,
  `find-text`, the Chord box's "f Find text" row after Scratchpad. Press the Leader key. The real box
  also lists Back, Forward, Next item and Previous item when they are available; the mock does not
  draw them, and the check covers the new row and its place.
- `command-palette`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`,
  1280, `find-text`, parts palette, search, list, row-1 to row-10. Press Cmd/Ctrl+P.
- `phone-jump-menu`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`, 390,
  `find-text`, parts palette, search, find-text-entry, list, row-1 to row-6. Open the jump menu from
  the sidebar's Search button.
- `phone-nothing-typed`, `$(gx tickets root)/search-chat-contents/mocks/03-search-window-look-3.html`,
  390, `find-text`, parts find-text, search, list, note. Press "Find text inside items" in the jump
  menu.

## Out of Scope

- Removed chats and archived epics: open items only. Removed chats stay searchable on the Closed
  chats page.
- Text matches inside the jump menu: it keeps matching names only.
- One-offs, finished or not. The One-offs page keeps its own search.

### Left out

- Extra: opening a result does not scroll to the matching message or line.
- Extra: no search window in the TUI.
- Extra: a query of several words is matched as one phrase, not word by word.
- Extra: Closed chats keeps its own speed and results; it does not get the text kept in memory.
- Extra: no CLI verb for Find text.
- Extra: screen readers are not told when the list or its message changes, as in the jump menu.
- Rare case: a result list on screen does not update when an item is removed or changed. The next
  change of the query does. Opening a removed item shows what its page shows for a missing item.
- Rare case: a very long name is cut at its end, so the marked word in it can be out of sight.
- Rare case: a chat tied to a Design's map, but not run as a Design session, can give two rows, one
  as a Chat and one for the Design.

## Further Notes

- "Find text" is the term in the glossary. "Search" and "Filter" have other meanings there.
- The research of 2026-12-30 (ticket 01) measured a search of conversation text kept in memory at 2
  to 3 ms, and of the written ticket text at 19 to 31 ms. The first build is a sum of measured parts,
  about 0.4 s. No whole request was timed.

## Self-decided design questions

Set by the main session for this spec:

| Question | Choice | Reason |
| --- | --- | --- |
| Query when the window opens | Empty | As in the jump menu |
| Do results update on their own? | No, only when the query changes | Already left out |
| A failed search | The mock's failed state; Retry sends the same query; no stored state; the first search after a restart rebuilds | Given |
| Selection and Enter | New results select the first row; Enter opens the row on screen, also while loading | Given |
| Delay before a request | None, as on the Closed chats page, which sends on every change | Given; read from the code |
| Arrows, Enter, Esc, click outside, modifier-clicks, composition | As in the jump menu | Given |
| Focus after a close | Back to what had it before, else the page's main heading | The Person keeps their place |
| Chord and palette row | From any page, under the existing chord rules; the page already shown just closes | Given |
| Session states | No difference to a row | Given |

Decided by the spec writer:

| Question | Choice | Reason |
| --- | --- | --- |
| How is the route served? | Web only, no socket handler | The request is for the web; a socket handler would force a new CLI verb |
| Which sessions are chats? | Those the sidebar shows as chats | One rule for "chat" in the product |
| Two sessions of one chat identity | One row; live session, else the last changed | One row per item; the rule Restore uses |
| Name of a chat or draft | The name the jump menu or sidebar shows | "Items go by the names gx already shows" |
| Is a draft's shown label matched? | Yes, as its name | The marked word must be what the row shows |
| Which follow-ups are open? | Taken from the code that builds the Follow-ups page | One rule, no second copy |
| Done and cancelled tickets | Found | Open means not removed and not archived |
| Row with no project | Kind only | As the jump menu drops an empty part |
| How are 2 characters counted? | Unicode characters, after outer spaces | Matches what the Person typed |
| "Searching…" over an earlier answer | The earlier answer stays, "No match" included | As Closed chats keeps its rows |
| A failure over earlier rows | The failed state replaces them | The mock's failed state; old rows would look like the answer |
| Below 2 characters again | The answer is dropped | Nothing typed is its own state |
| Keys while the window is open | Leader, Cmd+K and Cmd+P do nothing | Existing layer rules |
| Cancel with shared builds | One cancel does not fail the others | A replaced request must not break the new one |
| Test tooling | Scenario `find-text` with file times set for the mock's order; extra items added for more-than-fit | Fixtures are the agent's choice |
| New e2e flows | 1 | The smallest set for the real seams |
