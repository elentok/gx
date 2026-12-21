## Problem Statement

The Person reads long agent replies and many questions in the web UI. Plain text at a steady weight is slow for some readers, who follow text more easily when the start of each word stands out. Today there is no way to change how text looks while reading.

## Solution

The sidebar's 3-dot menu gets a "Bionic reading" switch, placed right after "Vi mode" (the phone menu shows it too). It is off by default and saved per browser, like Vi mode. When it is on, the web UI bolds the first part of each word in chat text (agent replies and the Person's prompts) and in question cards (the chat question sheet, the questions on queue tickets, and the follow-ups page). Everything else looks as it does today.

## User Stories

1. As a Person, I want a "Bionic reading" switch in the sidebar's 3-dot menu, so that I can turn the reading style on and off without leaving the page.
2. As a Person on a phone, I want the same switch in the phone menu, so that I can use it on any device.
3. As a Person, I want the switch right after "Vi mode", so that the two reading and editing preferences sit together.
4. As a Person, I want the switch off by default, so that nothing changes until I choose it.
5. As a Person, I want my choice saved in this browser, so that it is still on after I reload or reopen the page.
6. As a Person with gx open in two tabs, I want a change in one tab to show in the other, so that the tabs agree.
7. As a Person, I want the choice to stay per browser and not be sent to the server, so that my phone and my laptop can differ.
8. As a Person whose browser blocks site storage, I want the switch to read as off and the page to keep working, so that a blocked browser causes no error.
9. As a Person, I want the text to change at once when I flip the switch, so that I see the effect right away.
10. As a Person, I want the menu to stay open and focus to stay on the switch after I flip it, so that I can flip it again or move to another item with the keyboard.
11. As a Person, I want Escape to close the menu as it does today, so that the switch adds no new key behaviour.
12. As a Person, I want agent replies in the chat to show the start of each word in bold, so that I can read them faster.
13. As a Person, I want my own prompts in the chat to show the start of each word in bold, so that the chat reads the same all the way down.
14. As a Person, I want slash-command prompts to change like other prompts, so that the prompt bubble is consistent.
15. As a Person, I want agent replies on subagent pages and in stepped views to change too, so that every chat view reads the same.
16. As a Person, I want tool-call lines and command output to stay plain, so that code-like text stays easy to scan.
17. As a Person, I want code blocks and inline code to stay unchanged, so that code is never split into half-bold pieces.
18. As a Person, I want headings and already-bold text to stay as they are, so that they keep their own emphasis.
19. As a Person, I want italic, struck-through text, table cells and ordinary link text in agent replies to get the effect, so that nothing in a reply is skipped by accident.
20. As a Person, I want a file path that gx found and turned into a file link, in my prompt, an agent reply, a question body or an option label, to stay plain, so that a real path is never split. A word that looks like a path but is not a found file (such as "and/or" or a missing file) gets the effect on each part.
21. As a Person, I want the body of each question to show the start of each word in bold, so that long questions are easier to read.
22. As a Person, I want each option label to show the start of each word in bold, so that I can compare options faster.
23. As a Person, I want each option's description (its consequence text) to change, so that the text under an option reads like the rest.
24. As a Person, I want the note line on a question to change, so that all the card's reading text is the same style.
25. As a Person, I want question titles to stay plain, so that the title keeps its existing bold weight and is not changed for no visible gain.
26. As a Person, I want the context line, link buttons, the option preview pane, the Yes, No and Huh? buttons, the question dots and the counts to stay plain, so that controls and drawings are not altered.
27. As a Person, I want the questions in the chat question sheet to change, so that grilling rounds read like the chat.
28. As a Person, I want the questions on queue tickets to change, so that I read them in the same style.
29. As a Person, I want the questions on the follow-ups page to change, so that I read them in the same style.
30. As a Person, I want tickets, epics, the map and the file viewer to stay unchanged, so that documents I read as written stay as written.
31. As a Person, I want a word of one to three letters to have its first letter bold, so that short words still get an anchor.
32. As a Person, I want a longer word to have about 40% of its letters bold (rounded to the nearest letter), so that the bold part grows with the word.
33. As a Person, I want a word with an apostrophe inside it ("don't") to count as one word, so that contractions are not cut into pieces.
34. As a Person, I want a hyphen, slash or dot to end a word, so that each part of "well-known" or "a/b" gets its own bold start.
35. As a Person, I want words that contain a digit (versions, ids, hashes, years) to stay plain, so that identifiers are not half bold.
36. As a Person who reads Latin, Greek, Cyrillic or Hebrew text, I want the effect to apply to it, so that mixed-language replies work.
37. As a Person, I want Hebrew combining marks (such as niqqud) to stay attached to their letter, so that a Hebrew word is never split from its marks.
38. As a Person, I want Arabic, Chinese, Japanese and Thai text to stay plain, so that scripts that join letters or have no word spaces are not broken.
39. As a Person, I want the text on the page with the switch on to be the same characters as with the switch off, so that the effect adds no characters to the text. What the clipboard holds after a copy is not measured.
40. As a Person who uses a screen reader, I want the text to be exposed as the same words, with no added emphasis announcement, so that the mode does not change how it is read. How a screen reader reads it is not measured.
41. As a Person, I want the effect to use the weight that bold text already has in the chat, so that it looks like the rest of the app.
42. As a Person, I want turning the switch off to restore every text exactly, so that nothing stays half-changed.

## Implementation Decisions

### Switch and storage

- A new per-browser preference store follows the Vi mode store exactly: a localStorage key, an "on" or "off" value, a `useSyncExternalStore` hook, a setter that notifies listeners in this tab, and the `storage` event for other tabs. A read that throws means off. The implementer picks the key name and the function names.
- The menu entry uses the same `toggle(...)` helper as "Vi mode": label "Bionic reading", a switch indicator, `closeOnSelect: false`. It is placed right after "Vi mode". Both the wide menu and the phone menu draw the one items list, so the phone menu shows it with no extra work.
- No server change, no setting on the settings page, no snapshot field.
- Escape and focus: the switch opens no layer (no card, sheet or dialog). Escape closes the menu and returns focus to the trigger, as today. Flipping the switch keeps the menu open and focus on the switch. The switch has no count and no disabled state, so there are no count or disabled-reason rules.

### Word rules

One shared splitting function takes a plain string and returns the pieces to draw (a bold lead and a rest, or plain text). Rules:

- A word is a maximal run of letters. An apostrophe between two letters stays in the word. A hyphen, slash, dot, digit or any other character ends it.
- A run that touches a digit (for example "v2", "a1b2", "2026", a hash) is left plain as a whole token: a token is a run of letters and digits with no space, so "v2" and "49cd51984" stay plain. A hyphenated or slashed word has one token per part.
- Only words in Latin, Greek, Cyrillic or Hebrew letters change. Arabic, CJK and Thai words stay plain. Combining marks stay with their letter and are not counted as letters in the length.
- Bold length: 1 letter when the word has 1 to 3 letters. For a longer word, round(0.4 x letters), to the nearest whole letter (4 gives 2, 5 gives 2, 6 gives 2, 7 gives 3, 10 gives 4).
- Splitting adds no characters and no whitespace. The pieces joined give back the source string exactly.
- The bold part is a styled `span` at the chat's existing bold weight (600). It is not `strong` or `b`, so no emphasis is announced.

### Where the effect applies

The transform is opt-in per use. The caller tells the shared Markdown renderer (and the plain-text prompt renderer) to apply it. `Markdown` and `LinkedText` take a boolean opt-in prop. The prop is part of the `memo` props and of the `buildComponents` `useMemo` inputs in `Markdown`, and neither renderer reads the preference hook. Only `Entry`, `Question` and `Choice` read the preference hook and pass the prop down. Callers that stay unchanged pass nothing, so a flip of the switch re-renders and re-parses none of them.

- Chat: agent replies (the reply renderer in the chat entry) and the Person's prompt bubble, including the `command` kind. One chat entry renderer serves the chat log, the agent chat, the subagent page and the stepped page, so all four change together. Tool-call lines, subagent call lines, separators and command output stay plain.
- In the prompt bubble, text between file links is split. One rule covers every renderer that draws file links (agent replies, prompts, question bodies, option labels): the text of a file path stays plain only when the server found the file. `Candidate` in `Markdown.tsx` and `Candidate` in `LinkedText.tsx` draw their text plain when `useFoundFile` returns a path, and apply the effect to it when it does not (for example "and/or", or the missing `notes/gone.md`).
- In Markdown output the transform works on text only. It skips code blocks, inline code, headings and already-bold (`strong`) text. Text inside a file candidate (an element with `data-file-candidate`) is left to `Candidate`, which keeps it plain only for a found file, as the rule above says. It applies to paragraphs, lists, tables, italic, struck-through text and ordinary link text. Image alt text and link targets are not touched.
- Question cards: the body, each option label, each option's description (the consequence text, or the preview-mode description) and the note line change. The title, the context line, link button labels, the option preview pane, the Yes, No and Huh? buttons, the question dots, counts and the "Note" and "Chat about this" buttons stay plain. All three callers of the question card (chat question sheet, queue ticket answer page including a stale answer, follow-ups page) change together because they share the question card.
- `Choice` reads no hook. It takes an explicit opt-in flag and applies it to its label and its description. Only `Entry` and `Question` read the preference hook. `Question` passes `bionic={on && lettered}` to each option row (lettered means the card is not `yes-no`) and passes nothing to the Huh? row, so the Yes and No rows of a yes-no card and the Huh? row stay plain. `Choice` is also used by `webui/src/checks/SetupDialog.tsx`, which passes no flag, so its choices stay plain.
- A question card renders the same way wherever it is drawn, so the setting needs no per-caller wiring in the three callers.
- Tickets, epics, the map and the file viewer keep calling the Markdown renderer without opting in.
- An option label that is a button's accessible name keeps its full text: the split spans sit inside the label element, so the name is the plain label.

## Testing Decisions

A good test checks what the Person sees or can read out of the DOM (text, structure, switch state), not how the transform is built.

Seams, each with its reason:

- The word-splitting function: a pure-string seam. It holds every word rule (digits, apostrophes, hyphens, scripts, marks, rounding, round trip), and a pure function is the cheapest place for many cases.
- The preference store and the menu: the store is tested like the Vi mode store (default off, saved value, `storage` event, blocked storage reads as off), and the "Bionic reading" item is tested in the gear menu test (present after "Vi mode", flips the value, keeps the menu open). This is the highest seam for the switch.
- Chat and question rendering: render the chat entry and the question card with the switch on and off, and assert on the DOM. The `textContent` with the switch on equals the `textContent` with it off, the lead is a styled span, and no `strong` or `b` is added. Cases: agent reply, agent reply with a found file path (plain), "and/or" and a missing file path in a reply (split), a question body with a found path (plain), the setup dialog's choices (plain), prompt, command prompt, prompt with a file link, a yes-no card's Yes and No and the Huh? row (plain), tool line and command output (plain), code and headings (plain), table cell, question body, option label, option description, note line, title and context line (plain). The three question callers are covered by rendering each caller with the switch on (the chat question sheet, the queue ticket answer page, the follow-ups page). Tickets, epics, the map and the file viewer are asserted plain with the switch on.
- Screen-reader behaviour and what the clipboard holds after a copy are not measured and no test claims them. Tests check that the `textContent` with the switch on equals the `textContent` with the switch off. For the pure splitting function, the joined pieces equal the input string.
- Blocked storage reading as off (story 8) is covered by the vitest store test.
- Vitest renders cover the stories no fixture scenario shows: the `command` prompt (story 14), the stepped page (story 15) and the note line on a free-text card (story 24).

Prior art: the Vi mode store test, the gear menu test, the question sheet test and the chat tests that render messages, all under the web UI source.

## New e2e flows

New e2e flows: 0

The behaviour is a rendering rule over the DOM. Vitest covers it at a higher seam than a browser flow, because the text and element structure are what matter. A browser run is used only for the verification below.

## Verification

Verify runs against a temporary gx server with the fixture (`gx-ui-check`). Flow numbers cite `webui/e2e/CATALOG.md`.

### Switch and storage (stories 1 to 11, 42)

- Surfaces: the sidebar 3-dot menu on a wide window and on a phone-size window.
- Fixture: scenario `chat-questions`, shape `round`.
- Steps: open the 3-dot menu, expect an item "Bionic reading" right after "Vi mode", off. Flip it, expect the switch on and the menu still open with focus on the switch. Press Escape, expect the menu closes. Reload, expect the switch still on. Flip it off, expect all text back to plain. Repeat in a phone-size window. Two tabs (story 6): open a second tab on the same page, flip the switch in tab A, expect tab B to change with no reload.
- Blocked storage (story 8): covered by the vitest store test (blocked storage reads as off), not by a browser step.
- Flows to run: none from the catalog; a short manual run with `gx-ui-check`. No new flow.
- CLI and server checks: none, no server change.

### Chat text (stories 12 to 20, 31 to 41)

- Surface: the chat page of a session.
- Fixture: scenario `host-files` (its chat holds a prompt with a path, a tool line and a question card) with the switch on.
- Steps: an agent reply and a prompt show a bold lead on each word (1 letter for 1 to 3 letters, about 40% for longer). The file path in the prompt is plain. The found file paths in the agent reply (`docs/plans/host-files.md`, `mocks/04-viewer.html`) are plain. The missing `notes/gone.md` in the reply shows a bold lead on each part. The tool line is plain. A code block or inline code in a reply is plain. A word with a digit is plain. The page text of a reply is the same with the switch on as with it off.
- Subagent page (story 15): scenario `subagents` (catalog flow 216) with the switch on: the agent replies on a subagent page show a bold lead.
- Unit tests cover the cases the fixture chat lacks (Hebrew, Arabic, apostrophe, hyphen, headings, table cells), the `command` prompt (story 14) and the stepped page (story 15).
- CLI and server checks: none.

### Question cards (stories 21 to 29)

- Surfaces: the chat question sheet, the queue ticket answer page and the follow-ups page.
- Fixtures: scenario `chat-questions`, shape `round` for the chat question sheet (options with one recommended, then yes or no). Scenario `judge`, shape `run`, with a `ready-question` follow-up (catalog flow 235) for the follow-ups page. Scenario `long-question` for the queue ticket answer page: open "Answer question" on its ticket to reach `/answer/<address>` (catalog flows 214 and 215 drive that page). A vitest render of the answer page also covers it.
- Steps: with the switch on, the body, option labels and option descriptions show a bold lead. The title, the context line, link buttons, the preview pane, Yes, No and Huh? and the dots are plain.
- File path in a question body (story 20): in scenario `host-files`, `docs/plans/host-files.md` in the question body is plain and the other words show a bold lead.
- Preview description (story 23): scenario `option-preview`, shape `all` (catalog flow 223), switch on: each option's description beside the preview pane shows a bold lead, the drawing is plain.
- Note line (story 24): no fixture scenario has a free-text card with a note, so a vitest render covers it.
- CLI and server checks: none.

### Unchanged pages (story 30)

- Surfaces: a ticket page, an epic page, the map page and the file viewer.
- Fixtures: scenario `host-files` (its ticket `files-epic/01`, its epic and its viewer files) for the ticket, the epic and the file viewer. Scenario `map-page` (catalog flow 231) for the map page. The switch is on.
- Steps: the text on each page looks the same as with the switch off.
- CLI and server checks: none.

## Out of Scope

- Any server change, any setting on the settings page and any sync of the preference across browsers.
- Changing the bold weight, the bold amount or the word rules from a setting.
- Tickets, epics, the map, the file viewer and every other page that uses the Markdown renderer.
- Tool-call lines, command output, question titles and the other plain parts named above.
- Arabic, CJK and Thai text.
- A screen-reader check.

## Further Notes

- Question titles are already weight 600, the bionic bold weight, so a split would show nothing there.
- Option labels have weight 500, so the 600 lead is a small but visible step.
