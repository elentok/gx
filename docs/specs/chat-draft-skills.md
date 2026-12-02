# Command completion in chat drafts

## Problem Statement

I write a chat draft's brief before the chat exists. In a chat composer, typing `/` or `$` opens the completion menu. In the brief it does nothing. I have to remember each command and skill name and type it by hand. A typo only shows up after Start, in the new chat.

The New session form (the New chat dialog) has the menu, but it shows Claude's list even when I pick Codex.

## Solution

The brief on the chat draft page gets the same completion menu as the chat composer. It lists the commands of the draft's project, folder and harness. It opens next to the line I am typing, in the textarea and in the vi editor, on wide screens and on a phone. Choosing a command fills it into the brief and never starts the chat.

The New session form shows the commands of the harness I picked.

## User Stories

1. As a person writing a chat draft, I want `/` at the start of the brief to open the completion menu, so that I can pick a command without remembering its name.
2. As a person writing a Codex chat draft, I want `$` on any word of the brief to open the menu with Codex skills, so that I can name a skill in the middle of my text.
3. As a person writing a Claude chat draft, I want `$` to stay plain text, so that a dollar amount or a shell variable opens no menu.
4. As a person writing a brief, I want `/` in the middle of the text to stay plain text, so that a path opens no menu.
5. As a person writing a brief, I want the menu to narrow as I type, so that I can reach a command with a few letters.
6. As a person writing a brief, I want Up and Down to move the selection, so that I can pick without the mouse.
7. As a person writing a brief, I want Enter and Tab to fill the selected command and leave the caret after it, so that I can go on typing its arguments.
8. As a person writing a brief, I want Escape to hide the menu until the text changes, so that I can keep what I typed.
9. As a person writing a brief, I want to click or tap a row to fill it, so that I can pick with a pointer or a finger.
10. As a person writing a brief, I want filling a command to never start the chat, so that I cannot start a chat by accident.
11. As a person writing a brief, I want Cmd+Enter (Ctrl+Enter) to still start the chat while the menu is open, so that my start key always works.
12. As a person writing a brief, I want the menu's hint to say it only fills, so that I know what Enter will do.
13. As a person writing a brief, I want a line that says no command matches, so that I can see my typo before Start.
14. As a person writing a brief with a no-match line open, I want Enter to add a new line, so that the menu does not block my writing.
15. As a person writing a brief, I want to see that the list is loading, so that I do not mistake a slow read for an empty list.
16. As a person writing a brief, I want a warning when the skills cannot load, so that I know the list is incomplete.
17. As a person with vi mode on, I want the same menu in the vi editor, so that vi mode costs me no feature.
18. As a person with vi mode on, I want the menu shut outside INSERT, so that normal and visual keys keep their meaning.
19. As a person with vi mode on, I want the first Escape to hide the menu and the next to leave INSERT, so that I can close the menu without changing mode.
20. As a person who switches vi mode on or off with a draft open, I want the menu to keep working, so that I do not have to reload.
21. As a person writing a brief, I want the menu just under the line I am typing, so that my eyes stay in one place.
22. As a person typing near the bottom of the brief, I want the menu above the line when there is more room there, so that I can still read the rows.
23. As a person writing a brief, I want the menu to stay inside the brief's card and off the typed line, so that it never hides what I type or the title and folder row.
24. As a person with a long command list, I want the list to scroll inside the menu and follow my selection, so that I can reach every command.
25. As a person writing a long brief, I want the menu to follow the typed line while I scroll, so that it stays next to its word.
26. As a person who scrolls the typed line out of view, I want the menu to hide and take no keys, so that Enter, Tab and Escape never act on a menu I cannot see.
27. As a person who scrolls back, I want the menu to return, so that I can finish picking.
28. As a person on a phone, I want the compact menu with no hint footer at the typed line, so that it fits the screen.
29. As a person on a phone with the keyboard open, I want the menu to fit the room that is left, even if only about one command shows, so that I can still pick one.
30. As a person writing a chat draft, I want the list read for the folder the chat will start in, so that I see that folder's skills.
31. As a person whose draft makes a new worktree, I want the project root's list until the worktree exists, so that the menu still works before Start.
32. As a person whose Start of a new-worktree draft failed, I want the list to follow the folder I have picked, so that the menu matches the folder the next Start uses.
33. As a person who made a draft from another chat, I want the source folder to list that chat's folder, so that the menu matches where my chat will run.
34. As a person who changes the project or folder, I want the list to switch after the draft saves, so that the menu follows my choice.
35. As a person whose save fails or is refused, I want the last saved folder's list to stay, so that the menu never guesses a folder.
36. As a person who switches the harness, I want the menu to follow the new harness at once, so that I see the commands that will run.
37. As a person who switches the harness, I want my brief left as it is, so that gx never rewrites my text.
38. As a person using the New session form, I want the First prompt menu to show the picked harness's commands, so that Codex does not show me Claude's list.
39. As a person or script using the CLI, I want `gx agents commands --project --dir` to take `--harness`, so that I can read the same list the web shows.
40. As a person or script using the CLI without `--harness`, I want Claude's list as before, so that my existing calls keep working.
41. As a person or script using the CLI, I want a harness with no command list refused with the same reason the web gets, so that I can tell it from an empty list.
42. As a person or script using the CLI, I want `--harness` with a session refused as a bad request, so that I do not think it changed the session's harness.

## Implementation Decisions

### Command lookup

- The project-and-folder form of the command lookup takes a harness. An absent or empty harness reads Claude's list.
- The server maps that harness to a command list with the same rule it uses for a session. A harness with no command list gets the same `harness-not-supported` refusal.
- A request that names both a session and a harness is refused as `bad-request`.
- The folder check on the project form stays: the folder must be the project's root or one of its worktrees.
- `gx agents commands` gets a `--harness` flag, and the API client passes it on. The CLI sends it even with a session argument, so the server alone decides the refusal. The server API mirrors the CLI (ADR 0028).
- No wire response type and no stored data change.

### Web command target

- The project form of the web's command target carries the harness. The request and the browser's list cache key both include it, so two harnesses never share a cached list.
- The harness that decides whether `$` opens and the harness sent with the lookup come from one value.
- The New session form passes its picked harness in that target. Its folder rule, menu placement and keys stay as they are.

### The brief

- The brief uses the shared completion hook, so matching, ordering, keys, filling, loading, failure and no-match behave as in the chat composer. The hook is told the field has no send key.
- The menu's key handling runs before the brief's own. A key the menu does not use goes on as before. Cmd+Enter and Ctrl+Enter always start the chat.
- The textarea reports its cursor on change and on selection. The vi editor reports its cursor, passes keys to the menu first and takes the caret position after a fill, through the inputs it already has.
- With vi mode on, the menu is off in every mode but INSERT.
- Design drafts get no menu.

### Folder and harness of the brief's list

- The project and folder come from the last saved draft. For a new-worktree folder it is the project root; otherwise it is the folder the server resolved and saved.
- The browser never resolves a source or trunk folder itself.
- A save that succeeds moves the menu to the new folder's list. A failed save, a refused save and an open conflict banner leave the last saved folder.
- The harness is the one picked on the page, from the moment it is picked. The page sends the draft's harness value as it is, and the server decides what list it has.
- The project root comes from the page's project list. While that list loads, a new-worktree draft shows the menu's loading state and sends no request. If the project list fails to load, the menu shows its failed state.

### Menu placement in the brief

- The menu component gets a placement that anchors to the typed line inside a bounding card. The existing placements above and below a whole field stay for the composers and the New session form.
- The shared completion hook gets the typed line's position, the card and the brief's scroll events. It runs the placement rule, so the menu and the key handling read the same hidden result. The menu component only draws the side and height it is given.
- The typed line is the visual line that holds the cursor, so a wrapped paragraph anchors to the right row. The textarea and the vi editor each report that line's position. The page does not read editor internals.
- The menu spans the brief card's width with a small inset and sits 6px off the line, as in the stored mock.
- The side and the list height come from one pure rule. The prototype's values are:

  ```ts
  // free space, measured from the typed line to the card's edges
  const below = card.height - line.bottom
  const above = line.top
  const side = below < 220 && above > below ? "above" : "below"
  // the list is at most 280px high, and less when that side has less room
  ```

- The whole menu, with its notes and hint footer, stays inside the card and never covers the typed line. The list shrinks and scrolls to make that true. This placement has no minimum height. The prototype's 80px floor and the 120px floor of the field-edge placement do not apply.
- The menu recomputes its place when the text or cursor changes, when the brief scrolls and when the card changes size. A card resize covers the phone keyboard, because the page is already sized to the visible viewport.
- The line is out of view when none of it shows in the brief's text area. The menu then draws nothing and takes no keys, so Enter, Tab, Escape and the arrows act as if it were closed. It is not dismissed, so it returns when the line shows again. A menu with no room to draw anything, which means zero height or less on the chosen side, counts as hidden too.
- A phone keeps the compact rows and no hint footer.

### Glossary

- The **Completion menu** entry in the glossary adds the chat draft's brief to its list of fields and says it can open at the typed line.

## Testing Decisions

- A good test drives what a person or a script sees: the request and response, the rows, the keys, the text after a fill and where the menu sits. It does not assert internal state.
- Go, at the command lookup route: each harness on the project form, the default, the unsupported harness, the session-with-harness refusal and the folder check. Prior art is the existing session command tests.
- Go, at the CLI command: the flag reaches the route, with and without a session. Prior art is the existing `agents commands` tests.
- Vitest, on the placement rule as a pure function: the side at both sides of 220px, the 280px cap, a short side, an out-of-view line and no room.
- Vitest, on the chat draft page: the target for each folder case, the harness switch, a failed save, the loading project list, keys with the menu open, hidden and closed, and vi modes. Prior art is the existing page, composer and command list tests.
- Vitest, on the New session form: the lookup carries the picked harness.
- Playwright: real layout is needed for the caret line, scrolling, the short viewport, touch and the vi editor. The steps extend flow 209 in `chat-draft.e2e.ts`, so the flow budget does not change. Vitest cannot see where the browser draws a line.
- The new steps run after the flow's existing steps, on their own drafts made with `gx agents drafts create`: a Claude draft, a Codex draft and a new-worktree draft. The harness switch uses that Claude draft, so the existing Start checks stay as they are. The flow's time limit goes up if the new steps need it.
- The `chat-draft` fixture scenario gains the command-list fakes the command scenarios use, including the extra skill in the `feature` worktree. A Go fixture test checks the lists it serves.

## Verification

No check here runs under load.

New work that becomes implementation tickets: the command-list fakes in the `chat-draft` scenario, the new steps in flow 209 with their `CATALOG.md` entry, and the Go tests and vitest named above. "209 steps" means those new steps in `chat-draft.e2e.ts`. "The Claude draft", "the Codex draft" and "the new-worktree draft" in them are the drafts those steps create. CLI checks run on the `chat-draft` scenario, where `<root>` is the project root and `<feature>` is its `feature` worktree.

Entries:

1. Vitest on the chat draft page: `/` at the start of a Claude draft's brief opens the menu with the Claude list.
2. 209 steps: on the Codex draft, type `$` in the middle of a later line. The menu opens with the skills. CLI: `gx agents commands --project demo --dir <root> --harness codex --kind '$' --json` exits 0, is not degraded and lists `review-skill`. Mock state `wide-dollar`.
3. Vitest on the chat draft page: `$` in a Claude draft opens no menu.
4. Vitest on the chat draft page: `/` after other text opens no menu.
5. Vitest on the chat draft page: more letters leave only the matching rows. Mock state `wide-slash`.
6. Vitest on the chat draft page: Down then Enter fills the second row.
7. Vitest on the chat draft page, in the textarea and the vi editor: Enter and Tab fill, and the caret lands after the filled command.
8. Vitest on the chat draft page: Escape hides the menu, and the next edit opens it again.
9. 209 steps at 390px: a tap on a row fills it and the brief keeps focus.
10. Vitest on the chat draft page: a fill by Enter, Tab or click never calls Start.
11. Vitest on the chat draft page: Cmd+Enter and Ctrl+Enter with the menu open call Start once. The existing Start steps of flow 209 still pass.
12. Mock states `wide-slash` and `wide-dollar` (hint footer text).
13. Vitest on the chat draft page: an unknown name shows the no-match line with no send hint.
14. Vitest on the chat draft page: Enter on the no-match line is not taken by the menu.
15. Vitest on the chat draft page: a read that has not answered shows the loading line.
16. Vitest on the chat draft page: a degraded reply and a failed read show the warning.
17. 209 steps with vi mode on: `/` opens the menu in the vi editor and Enter fills. Mock states `wide-vi-slash` and `wide-vi-bottom`.
18. 209 steps with vi mode on: Escape twice leaves INSERT, and moving the cursor back onto the command opens no menu.
19. 209 steps with vi mode on: the first Escape hides the menu with the mode still INSERT, and the second shows NORMAL.
20. 209 steps: flip vi mode with the draft open, both ways. `/` opens the menu each time.
21. 209 steps: the menu's top is below the typed line and next to it. Mock states `wide-slash`, `wide-dollar` and `phone-dollar`.
22. 209 steps: with the typed line near the bottom of the brief, the menu's bottom is above the line. Mock states `wide-bottom` and `wide-vi-bottom`.
23. 209 steps: in the positions of entries 21, 22 and 29, the menu's box is inside the brief card's box and does not overlap the typed line.
24. 209 steps: with the full list in a short window, arrow down to the last row. It shows inside the menu.
25. 209 steps: with a brief long enough to scroll, scroll by a few lines. The menu moves with the line. Scroll until the other side qualifies, and the menu changes side. Run in the textarea and the vi editor.
26. 209 steps: scroll the typed line out of view. No menu shows. Press Enter, and a new line appears with no command filled. Vitest covers Tab, Escape and the arrows.
27. 209 steps: scroll the line back. The menu shows again.
28. Mock state `phone-dollar`.
29. 209 steps at 390x440: the menu is inside the card, off the typed line, and at least one row shows. Mock state `phone-keyboard`.
30. 209 steps: pick the `feature` folder, wait for the save, and `feature-only-skill` is listed. CLI: `gx agents commands --project demo --dir <feature> --json` lists `feature-only-skill`, and the same call with `<root>` does not. Both exit 0.
31. 209 steps: the new-worktree draft opens the menu with the project root's list.
32. Vitest on the chat draft page: after a failed Start of a new-worktree draft the menu still reads the project root, and a pick of the source folder moves it after the save.
33. Vitest on the chat draft page: a source-folder draft reads its saved folder, which differs from the project root.
34. 209 steps: after the folder change of entry 30, switch back to the source folder. Once saved, `feature-only-skill` is gone. Vitest covers a project change.
35. Vitest on the chat draft page: after a failed save, a refused save and a conflict, the lookup still names the old folder.
36. 209 steps: switch the Claude draft to Codex. `$` opens at once and `/` lists Codex built-ins.
37. 209 steps: after the switch, wait for the save and reload the page. The brief's text is unchanged.
38. Flows 149 and 152 in `agents-commands.e2e.ts` still pass. Vitest on the New session form: picking Codex sends `codex` with the lookup and shows that list.
39. `gx agents commands --project demo --dir <root> --harness codex --json` exits 0 and lists `status`, and does not list `html-skill`.
40. `gx agents commands --project demo --dir <root> --json` exits 0 and lists `html-skill`.
41. `gx agents commands --project demo --dir <root> --harness nope --json` exits non-zero and its error holds `harness-not-supported`.
42. On the `agents-commands` scenario, `gx agents commands <session id> --harness codex` exits non-zero and its error holds `bad-request`.

**Mock states**

Command rows in the mock are sample data. The fixture's rows differ.

- `$(gx tickets root)/chat-draft-skills/mocks/01-menu-placement-in-brief.html` · wide-slash · 1280 px · `chat-draft`, new-worktree draft, `/co` on the first line · brief-text, command-menu, nav-buttons
- `$(gx tickets root)/chat-draft-skills/mocks/01-menu-placement-in-brief.html` · wide-dollar · 1280 px · `chat-draft`, Codex draft, a `$` word on the fourth line · brief-text, command-menu, nav-buttons
- `$(gx tickets root)/chat-draft-skills/mocks/01-menu-placement-in-brief.html` · wide-bottom · 1280 px · `chat-draft`, Codex draft, a `$` word near the bottom of the brief · brief-text, command-menu, nav-buttons
- `$(gx tickets root)/chat-draft-skills/mocks/01-menu-placement-in-brief.html` · wide-vi-slash · 1280 px · `chat-draft`, vi mode in INSERT, new-worktree draft, `/co` on the first line · brief-text, command-menu, nav-buttons
- `$(gx tickets root)/chat-draft-skills/mocks/01-menu-placement-in-brief.html` · wide-vi-bottom · 1280 px · `chat-draft`, vi mode in INSERT, Codex draft, a `$` word near the bottom of the brief · brief-text, command-menu, nav-buttons
- `$(gx tickets root)/chat-draft-skills/mocks/01-menu-placement-in-brief.html` · phone-dollar · 390 px · `chat-draft`, Codex draft, a `$` word on the fourth line · brief-text, command-menu, nav-buttons
- `$(gx tickets root)/chat-draft-skills/mocks/01-menu-placement-in-brief.html` · phone-keyboard · 390 px (440 px high) · `chat-draft`, Codex draft, a `$` word on the fourth line · brief-text, command-menu, nav-buttons

New scenario work for every Mock states line: the command-list fakes in `chat-draft`, as described above.

## Out of Scope

- Design drafts. Their prompt becomes a map's initial prompt, not a message to an agent.
- Rewriting commands in the brief when the harness changes.
- Changing where the menu sits in the chat composers and the New session form.
- Showing more than about one command on a phone with the keyboard open. This limit is accepted.
- Checking the brief's commands at Start.

## Further Notes

- The placement was chosen with a throwaway prototype on the branch `prototype/chat-draft-skills-menu`. It is for reference only and is never merged.
- The prototype did not cover a brief long enough to scroll. The scroll behaviour above was decided afterwards.
