## Problem Statement

I run agents through gx and answer them from the web. Sometimes the question card shows late, and sometimes it never shows. The agent then waits and I do not know why.

The causes are separate. A Claude permission or question dialog beside Claude's diff side panel cannot be read. A Claude question that the hook did not hold gets no card. A Codex approval held by gx's own hook never turns the session Blocked. A Queue agent's permission card appears only after a 15 second wait. A question with Option previews cannot be answered once it is in the terminal. A new chat stuck on a startup dialog refuses my keys. When gx cannot read a prompt, some web pages tell me to use the TUI, and nothing records the miss.

## Solution

gx shows the Blocked state and the Question card quickly for Claude's question dialog, Codex's question tool, and permission and plan prompts, and clears them quickly when the prompt is gone. It covers plain chats, Design, Triage, Fix and Queue agents on the PTY runner.

gx keeps its detection sources and fixes each cause. It reads dialogs beside the diff side panel, learns from the holder that the dialog on screen changed, and stops holding Codex approvals. Questions with Option previews get their own card. A Queue agent's permission prompt shows in its chat at once. When gx cannot offer a card, the web shows Blocked with Show screen and gx files a follow-up. A chat stuck on a startup dialog gives me the input back.

## User Stories

Speed and clearing

1. As a person using gx, I want a Claude question held by gx's hook to show and clear within 300 ms, so that I answer without waiting.
2. As a person using gx, I want a Claude question that the hook did not hold (hook failed, timed out or not run) to get a card read from the screen within 500 ms of Claude reporting that it waits, so that a failed hook never hides a question.
3. As a person using gx, I want a Claude plan prompt and a Claude permission prompt to show and clear within 300 ms, with or without the diff side panel, so that agents do not stall.
4. As a person using gx, I want a Codex question to show within 300 ms of its rollout line and clear within 300 ms, so that I answer it at once.
5. As a person using gx, I want a Codex approval dialog to turn the session Blocked and clear it within 300 ms of Codex's own report, so that I see that Codex waits.
6. As a person using gx, I want a card to appear for a dialog that is drawn after the session turned Blocked, without any unrelated event, so that a late dialog is never lost.
7. As a person using gx, I want the card of a question held by the hook to be in the chat as soon as the chat says Blocked, so that I never open a Blocked chat with an empty sheet.
8. As a person using gx, I want the card to clear when I answer in the web, in the terminal or on the web screen, or when the dialog is cancelled, so that I never see a question that is gone.
9. As a person using gx, I want a Blocked Codex session to send no update for each blink of its title, so that the web stays quiet and fast.
10. As the maintainer of gx, I want one real run with real Claude and Codex that measures the speed targets, so that I know the numbers hold outside the fakes.

Claude diff side panel

11. As a person using gx, I want a Claude permission prompt beside the diff side panel to get a card with every option, including wrapped ones, so that a changed file does not hide it.
12. As a person using gx, I want a Claude question dialog beside the diff side panel to get a card, including single-select, multi-select and several-question dialogs, so that I can answer it from the web.
13. As a person using gx, I want gx to read nothing when it cannot cut the panel with certainty, so that a card never shows panel text as a question.
14. As a person using gx, I want a question I released to the screen to get no new card even when its text holds `│`, so that I do not see it twice.
15. As a person using gx, I want to answer the review screen of a multi-question dialog from the web, so that the dialog actually finishes.
16. As a person using gx, I want an answer to stop with an error when the review screen cannot be read, so that gx never reports success while the dialog stays open.

Option preview cards

17. As a person using gx, I want a question with Option previews to show an option list and one preview pane for the picked option, beside the list on a wide screen and under it on a phone, so that I can compare options.
18. As a person using gx, I want to change my pick until I submit, with no jump to the next question, so that I can look at every preview.
19. As a person using gx, I want preview lines unwrapped, scrollable both ways, with a full-screen view, so that wide and long previews stay readable.
20. As a person using gx, I want the Option preview card to use up to 70% of the screen height before it scrolls, so that the preview has room.
21. As a person using gx, I want a question whose hook failed, timed out or never ran to get an Option preview card, so that I can still answer it from the web.
22. As a person using gx, I want a screen-read card to appear at once with the highlighted option's preview, and to add the other previews and the option descriptions when Claude's session log holds them, so that I do not wait for the log.
23. As a person using gx, I want an option whose preview gx does not have to say "This preview is on the terminal screen.", so that I know where to look.
24. As a person using gx, I want gx never to press keys only to read previews, so that my terminal does not change behind my back.
25. As a person using gx, I want my picks and notes kept when more previews arrive or the terminal cursor moves, so that I lose no work.
26. As a person using gx, I want to answer a screen-read Option preview card from the web, with my note attached to the chosen option, so that the answer reaches Claude as I wrote it.
27. As a person using gx, I want a note per question on every Option preview card, so that I can explain a pick.
28. As a person using gx, I want "Chat about this" on an Option preview card to decline the question, send my notes and no picks, and make Claude ask what I want to clarify and wait, so that I can talk it over.
29. As a person using gx, I want no free-text "Other" on a question that has Option previews, and want it kept on every other question, so that the card offers only what the dialog accepts.
30. As a person using gx, I want Claude to receive the Option previews unchanged with an answer given through the hook, so that Claude knows what I picked.

Codex

31. As a person using gx, I want a web answer to a Codex call with one question to be accepted, so that I can answer it.
32. As a person using gx, I want Codex's automatic reviewer to decide approvals with no gx hook in front of it, so that a command is never held with no sign of it.
33. As a person with a Codex session started before the upgrade, I want its old hook to do nothing, so that the reviewer decides there too.
34. As a person using gx, I want a Codex approval dialog to show Blocked with Show screen and no card or Allow button, so that I answer on the real dialog.

Queue agents

35. As a person using gx, I want a Claude Queue agent's permission prompt to show in its chat as soon as it is Blocked, with Approve and Deny only, so that I can answer before the ticket pauses.
36. As a person using gx, I want an answer given within 15 seconds to avoid the pause, and a later answer to end it, so that one tap keeps the agent going.
37. As a person using gx, I want Approve on the chat card, the ticket page and the answer command to work only on a permission dialog whose highlighted first option is exactly "Yes", so that gx never grants more than "this once".
38. As a person using gx, I want a Queue agent prompt that gx must not approve to show no Approve button and to offer Show screen, so that I can still answer it from the web.
39. As a person using gx, I want to type into a Blocked Queue agent's screen after I confirm, so that I can answer any dialog without the TUI.

Web without the TUI

40. As a person using gx, I want every web note that points to the TUI replaced by Show screen, so that I can finish every task in the web.
41. As a person using gx, I want "Answer on screen" to release the held question and open the web screen, so that I land on the real dialog.

Unreadable prompts

42. As a person using gx, I want a Blocked state with no card to keep the banner and Show screen and never show a guessed card, with no Allow once or Deny when gx cannot read the permission prompt, so that I do not answer the wrong thing.
43. As the maintainer of gx, I want each such state that lasts 5 seconds logged and filed as a follow-up with the last screen rows, so that misses reach me without reading logs.
44. As the maintainer of gx, I want repeats of the same prompt to add to one open draft, counted per day, so that follow-ups do not flood the ticket store.
45. As the maintainer of gx, I want no follow-up for a question I released with "Answer on screen" or for a Codex turn error, so that expected states are not reported.

Startup dialogs

46. As a person starting a chat, I want the input back when the chat is Blocked before gx typed my first prompt, so that I can answer a trust or other startup dialog.
47. As a person starting a chat, I want gx to type my first prompt after I answer the dialog, so that I do not type it again.
48. As a person with a chat that is stuck today, I want it freed when the server restarts with the fix, so that I do not recreate it.

Notifications and upkeep

49. As a person away from my desk, I want the plain-chat push for a card sent when the card appears, once per card, so that a late card still notifies me.
50. As the maintainer of gx, I want `gx claude doctor` and `gx codex doctor` to check the dialog screens on the real binaries, so that an upgrade that breaks detection shows up.
51. As an agent working on gx, I want the decisions recorded in the glossary, the ADRs and the investigate skill's gotchas, so that later work does not undo them.

## Implementation Decisions

### Approach

- gx keeps today's detection sources and fixes each cause. There is no new state machine and no Orca idea is adopted. How a person's answer clears a card does not change, and gx infers nothing from typed input.
- Only the PTY runner changes.

### Speed targets

"Show" runs from the first signal gx can see to the card in the chat data. "Clear" runs from the answer or Esc to the Blocked state and the card clearing. The web page and push timing are not covered.

| Prompt | Show within | Clear within |
|---|---|---|
| Claude question held by the hook | 300 ms | 300 ms |
| Claude question read from the screen | 500 ms from Claude reporting that it waits | 300 ms |
| Claude plan | 300 ms | 300 ms |
| Claude permission, with or without the side panel | 300 ms | 300 ms |
| Codex question | 300 ms from the rollout line | 300 ms |
| Codex approval dialog (Blocked state only) | 300 ms from Codex's OSC 7501 report | 300 ms |
| Queue agent permission | 1 s from Claude reporting that it waits | 300 ms |

- The numbers are a goal. No automated test fails on elapsed time. Tests check that each card shows and clears from its own signal, with no fixed delay and no unrelated event.
- A card that never shows is always a failure.
- One run on real Claude and Codex sessions measures every row before the work closes, and its timings are saved as a research note named `question-detection-timings` beside the other notes. It uses a scratch server with a temporary `HOME`, `XDG_STATE_HOME` and `XDG_DATA_HOME`, runs the server in the foreground and ends it by its process id. A `claude` wrapper gives Claude the real `HOME`, and the temporary `HOME/.claude` links to the real one. The server's `CODEX_HOME` is a temporary folder with a copy of the real `auth.json` and a config that trusts the working folder. The run deletes that folder at the end and never writes to the real Codex settings. It never runs `gx server stop` or `restart`. A card that never shows is fixed before the work closes. A card that shows later than its target, and a slow web page, become follow-ups.

### Dialog change signal

- The holder tells the server when the dialog or overlay on screen appears, changes or goes away, for Claude and Codex. The server rebuilds the cards from that signal and sends a session update. No server timer rebuilds cards. Option preview log data has its own file watch (see Option preview cards).
- The screen-read Claude question card shows whenever the dialog parses and the session is Blocked on a question. The check for the `input needed` message and the 2 second wait are removed.
- The server registers a hook question before a client can see the session as Blocked because of it, and publishes a session update when it registers it.
- A Codex title blink is not a status change. A real change of the display name still arrives.
- A session whose holder started before the upgrade keeps today's behaviour, including today's updates on each blink, until it restarts. Everything the server reads and answers (side panel, preview and review screens) applies to those sessions too.

### Claude dialog reading

- Every Claude dialog reader first cuts the bordered diff side panel. The cut happens only when the panel header is in the top rows and the border sits in the same display cell on every screen row. Otherwise gx cuts nothing, and the screen stays unreadable.
- gx reads wrapped permission options everywhere it reads a permission dialog, including the approval check.
- gx removes `│` from both the screen text and the hook text before it compares a screen question with a released one.
- gx reads both review screen layouts, the old one and the one that ends at the Cancel row, with or without the "Some questions are unanswered" warning. An answer whose next screen should be a review and does not parse is refused, and the card shows the error with Show screen.
- gx reads the preview layout: options beside a preview box, the unnumbered "Chat about this" row, the second cursor marker (the chat row wins), the open note field and a footer wrapped over two rows.

### Option preview cards

- A question with previews is a single-select Claude question whose options have an Option preview. A card with at least one such question is an Option preview card. A multi-select question is always a normal question.
- The card layout follows the stored mock. The pane shows the picked option's preview. Before any pick, a hook card shows the first option's preview and a screen card the highlighted one. A hook option with no preview shows "No preview for this option." A screen option whose preview gx does not have shows "This preview is on the terminal screen." The full-screen button shows only when the pane has a preview. The full-screen view names the option and has Close.
- Picking an option never advances to the next question. Preview lines do not wrap. The card may use up to 70% of the screen height, then it scrolls. Other cards keep today's limit.
- Each question has a note. "Chat about this" sits beside Note, applies to the whole call and needs no pick. Only questions with previews lose "Other". Cards without previews do not change.
- Chat data carries each option's preview, and the held question keeps the previews it receives today and drops. A hook answer returns the questions with their previews unchanged, with notes as today.
- Hook "Chat about this" denies the call with this reason: `The user chose "Chat about this": they want to clarify these questions before answering. This is their reply, not an error, so do not mention a hook, a block or an error. Ask them what they want to discuss, then wait.` Each noted question adds one line: `Their note on "<question>": "<note>"`. Picked answers are not sent.
- A screen card is an Option preview card when the question on screen uses the preview layout. It shows only that question, as screen cards do today.
- A screen card takes previews and option descriptions from Claude's session log. The server keeps no hook data for it. gx uses a log entry only when its `AskUserQuestion` call has no result and its question and option labels equal the screen. When several such entries match and their previews differ, gx uses none. The card appears without the log. While a screen Option preview card lacks log data, the server watches that session's log file for writes, with no timer. On each write it rebuilds the card and sends a session update when a matching entry appears. The watch stops when the entry is found or the block ends.
- A screen card's id does not change when the cursor moves or when log data arrives, so the draft stays. Without a log entry, the card shows the preview of the option highlighted now and does not store earlier ones.
- A screen answer moves with Up or Down to the option. With a note it then opens the note field, types the note with line breaks turned into spaces, and leaves the field with Esc. It checks the cursor and presses Enter. Enter is never pressed inside the note field. As today, gx re-reads the screen before each key and stops on any mismatch.
- Screen "Chat about this" moves to the terminal's chat row and presses Enter, so Claude gets its own text. If the card has notes, gx sends the note lines as the next prompt once Claude is idle. A failed send shows today's delivery card.
- Dismiss stays on Option preview cards and works as today.

### Codex

- A call with one question expects the overlay footer that submits an answer. Calls with several questions are unchanged.
- New Codex launches install no `PermissionRequest` hook. `gx agent permission-request` stays as a command that prints nothing and exits 0.
- The request and decision files, the hooked Codex card, the hooked answer path and the doctor check for hook denial are removed. gx adds no Codex permission card. Stale files on disk have no reader and need no cleanup. A hook process already waiting at upgrade time runs the old code until Codex's own timeout, and then the reviewer decides.
- A Codex permission block offers Show screen only, with no Allow once or Deny in the web. The command line answer verbs keep answering a dialog they can read from the screen.
- This replaces the hooked Codex Allow and Deny story of the regular questions spec. Add an ADR: gx does not hook Codex approvals, the automatic reviewer decides, and a hook would hold the reviewer with no visible state. The new ADR also amends ADR 0044, which names approval cards as a reason Codex runs on the PTY runner.

### Queue agents

- A Claude Queue agent, including conflict and doctor agents, lists a permission card in its chat as soon as it is Blocked on an approvable permission dialog. The card shows the dialog's title, body and question with two options, Approve and Deny. It has no note, no Dismiss and no other options. Deny sends Esc. It follows the live-blocker rule, so it hides the ticket-ask card while it is open.
- Approvable means: a permission dialog, not a plan, with the cursor on a first option that is exactly "Yes". The chat card, the ticket page card and `gx server agents answer` all use this one rule, and each re-reads the screen and checks the card's id before it sends a key. Deny keeps today's behaviour on the ticket page, including its note. The permission answer route accepts Approve and Deny from the chat card of a Blocked Queue agent under this rule, without Enable typing. Raw keys and text still need Enable typing.
- The Queue agent's status carries its Blocked kind, and its chat updates on Blocked changes.
- The 15 second pause wait stays. An answer before it avoids the pause. An answer from any web place after it ends the pause through today's unblock path.
- A prompt that is not approvable gets no chat card. The ticket page shows the permission block with the description and a Show screen button in place of Approve and Deny.
- While a Queue agent is Blocked, its screen, opened from its chat or its ticket page, offers "Enable typing". The confirm is asked again each time the screen opens. After the person confirms, the key bar and Type field work, and the server accepts keys and text for that agent. When it leaves Blocked, the server refuses input again as read-only and the controls go away. This replaces the "Queue agent screen is read-only" decision of the web agents spec for Blocked agents only. The input owner rules apply as for other sessions.

### Web copy

- No web text sends a person to the TUI or the Agents tab. This includes the ticket page's "Approve it in the TUI", the blocked banner's "Open it in gx, Agents tab.", the same line in the chat of a session that is not Claude or Codex, the Agents page's empty text, and the blocked pause reason of a PTY agent. The new pause reason names the card, Show screen and Retry. Pause reasons already stored keep their text.
- The blocked banner's screen button is labelled "Show screen". Where a note is replaced, a Show screen button stands in its place.
- "Answer in the terminal" is renamed "Answer on screen". It releases the held question and opens the web screen with its keys.

### Unreadable prompts

- The banner of a Blocked state with no card has Show screen. For a Claude permission prompt it offers Allow once and Deny only when the screen read finds a readable prompt, by the same parse that builds the permission card. This holds on every page, so the Design page, which shows no permission card, keeps both buttons for a readable prompt. An unreadable Claude permission prompt has Show screen only, with no Close dialog, and the person presses Esc or picks an option on the screen. Codex has no Allow once or Deny in either case (see Codex). Close dialog stays where the banner offers it today. The command line answer verbs do not change.
- gx checks each new block once, 5 seconds after it starts. It reports when the session is still Blocked and has no card that answers the block. A ticket-ask card and a printed round do not count. The timer serves reporting only. After a server restart, a block still open may be checked again.
- The report covers every such state: slash pickers, startup and login dialogs, dialogs gx never turns into cards, Codex permission dialogs and Claude prompts gx must not approve. It skips released questions and Codex turn errors.
- Each report writes a server log line and uses the shared follow-up writer that the text box standard work brings. The target is `recovery.follow-ups`, default `gx:follow-ups`. A bare epic name means project `gx`. When that project is not registered, gx only logs.
- The follow-up is a draft research ticket of category bug. It holds the harness, its version, the blocked kind, the dialog title line, the session, and the last 40 screen rows cut to 16 KB. The rows cannot add a heading, a section or a dedupe line. The screen text can hold private data and stays in the local ticket store.
- The dedupe key is the harness, the blocked kind and the dialog title line. The title line is the first non-blank screen row under the last full-width line, or empty. All repeats pass one fixed source to the writer, so an open draft holds one "Seen again" line per day with a count.

### Startup dialogs

- When a session is Blocked and gx has not typed its pending first prompt, the server ends the launch hold. A lone viewer that attached during the hold gets the input without a click. Any kind of block releases it.
- The first prompt stays pending, and gx types it after the dialog is answered.
- The release runs only while the prompt is pending. It never ends a batch gx opened to type, and it cannot race with typing.
- gx still accepts the trust dialog itself only in folders it made: its worktrees, and its scratch workspace with the subfolders. Elsewhere the chat shows a trust card with "Yes, I trust this folder" and "No, exit". Add a line to the investigate skill's gotchas and close `gx:follow-ups/878`.

### Notifications

- The plain-chat push for a dialog, Codex question or permission card is sent when that card first appears, including a card that appears after the block started, and once per card id. Which sessions get a push does not change.

### Doctor

- `gx claude doctor` gains real-run checks for single, multi-question, multi-select, review and preview question dialogs, and for question and permission dialogs beside the diff side panel.
- `gx codex doctor` gains real-run checks for the question dialog, the permission dialog (launched with a person as the approval reviewer) and the status report that turns a session Blocked.
- These run only when the person starts the command.

### Pauses and schema

- There is no new pause kind. One path into the existing blocked pause changes: a Codex Queue agent that shows a real approval dialog now pauses with no Approve button, because the hook that gave it one is gone. gx cannot recover on its own, because Codex asks for a person and gx does not answer Codex dialogs. The web ends the pause with Retry, or by answering on Show screen, which the unblock watcher turns into a resume.
- A ticket already paused with a hooked Codex card at upgrade time ends the same way.
- There is no ticket or epic schema change, no migration step and no new config key. The new fields live in the server's chat data and in the messages between the holder and the server.

### Implementer's choice

The implementer picks the names of the holder's dialog signal, the new wire fields, internal types and markers, and new doctor check names.

### Documents

- Update the glossary where the Live blocker, Question card or Input owner text no longer matches (Queue agent permission cards, Blocked Queue agent typing).
- Amend ADR 0047 to the new button name.

## Testing Decisions

- A good test drives external behaviour only: what the chat data lists, what an endpoint accepts or refuses, what reaches the fake agent, what the ticket store holds and what the page shows. It asserts no internal marker and no elapsed time.
- The main seam is the Go server test with the fake agents. The fakes learn to draw the diff side panel, draw a dialog after the Blocked report, send the dialog-title status message, draw the preview, note and new review screens, write the `AskUserQuestion` log entry at a chosen moment, hold or release the hook, draw the one-question Codex overlay and a Codex approval dialog with a blinking title, and show a startup dialog.
- Dialog parsers get table tests on the captured screens saved with the research notes.
- Vitest covers the Option preview card and the changed notices.
- Existing Playwright flows host the web checks where they can. The Queue agent card and the startup dialog extend existing flows. The Option preview card needs a new flow and fixture scenario.
- The startup dialog fix starts with a failing test: the fake trust dialog and a web attach that takes over.
- Prior art: the permission, key bar and Codex approval flows, the Codex question and dialog fallback server tests, the follow-up writer tests and the doctor command tests.

## Verification

A verify ticket runs these against a temporary gx server with the fake agents. Real binaries are used only by the one measurement run (story 10). Go checks run with `gx brief go-test` on the named packages and expect exit 0. Flow numbers are the catalog's. "New" items become implementation tickets.

1. Flow 158 plus a new hook-question step: the card shows and clears with no reload. New server test: registering a held question publishes an update and the chat lists the card; an answer and an Esc both clear it.
2. New server test: for a failed hook, a released-by-timeout hook and no hook, the chat lists a screen card once the fake dialog is drawn, with the dialog-title status message and no `input needed`.
3. Flow 158, Claude permission step. New server test: plan and permission cards show and clear, once with the panel drawn.
4. New server test: a rollout line with an open question lists the card, and its output line clears it. Flow: the Codex question step of the codex flows.
5. New server test: a Codex blocked report turns the session Blocked and the working report clears it.
6. New server test: the fake reports Blocked first and draws the dialog later, with no other event; the card appears and a session update is sent.
7. New server test: on the first update that shows Blocked for a held question, the chat already lists the card.
8. Flows 157 and 158. New server test per source: answer by web, by terminal keys, by screen keys and by cancel, each clears the card.
9. New server test: a blinking blocked Codex title sends no further session update; a changed display name does.
10. Check: the timings note exists, has one row per table line with a measured value, and each miss or slow row names its follow-up.
11. New server test and parser test on the captured permission screen: the card lists three options with the wrapped label whole. New flow step in flow 158 on a panel fixture.
12. Parser tests on every captured panel question screen; new server test for one single and one multi-select card beside the panel.
13. Parser test: a screen with the border missing on one row, and an idle screen with the panel, yield no dialog.
14. New server test: release a question containing `│`; the chat lists no screen card.
15. New server test: answering a two-question screen dialog ends on the new review screen, the card lists Submit and Cancel, and Submit closes it. Parser tests for both layouts and the warning.
16. New server test: an unreadable review screen returns a refusal, sends no more keys, and the card shows the error.
17. Mock states `all-phone` and `all-desktop`. New flow: scenario `option-preview`, tap each option and see its preview.
18. Mock states `multi-phone` and `multi-desktop`. New flow step: a pick stays on the question, can change, and Submit stays off until all are answered.
19. Mock states `wide-long-phone`, `wide-long-desktop` and `full-screen-phone`. New flow step: the pane scrolls sideways, the page does not; the full-screen button opens the view and Close returns.
20. Vitest and the new flow: the preview card's height limit is 70% and another card keeps 50%.
21. New server test: a failed hook, a hook that timed out and a missing hook each list an Option preview card. New flow step on shape `screen`.
22. Mock states `screen-phone` and `screen-desktop`. New server test: the card lists with one preview; after the fake writes the log entry the chat holds all previews and descriptions after an update. Include an answered older entry, an unanswered non-matching entry and two differing matches, none of which are used.
23. Mock states `screen-missing-phone` and `screen-missing-desktop`. New flow step: pick an option without a preview.
24. New server test: from listing the card until an answer, the fake receives no key.
25. New server test: cursor move and log arrival keep the card id. Vitest: the draft stays.
26. New server test: the fake receives moves, `n`, the one-line note, Esc, Enter, and records option and note; also with the panel and wrapped footer; a changed screen stops the keys.
27. Mock state `all-phone` (Note part). New flow step: add a note on a hook card and a screen card; `gx agents chat` shows the answer.
28. New server test: hook card gets the exact deny reason with one note line per note and no picks; screen card sends the chat row keys, then the note lines as a prompt when idle; the card clears.
29. Vitest and new server test: a mixed card has no "Other" on preview questions and keeps it on the others.
30. New server test: the fake hook result holds the questions with previews unchanged.
31. New server test: a one-question web answer is accepted and sends the digit. Extend the Codex question flow.
32. Launch argument tests for every Codex session kind, launch and resume: no `PermissionRequest` hook. Doctor test: no hook denial check.
33. Command test: `gx agent permission-request` with a request on standard input exits 0, prints nothing and writes no file.
34. Flows 119 and 158, rewritten: a blocked Codex dialog shows Blocked and Show screen, no Allow once, Deny or card, on the banner and the ticket page.
35. New flow step beside flow 119 or 215: the Queue agent chat shows Approve and Deny only. New server test: card present before the pause; Approve and Deny are accepted without Enable typing while raw keys are refused as read-only; Deny sends Esc; ticket ask hidden meanwhile.
36. Server tests with a controlled dwell: an answer inside it leaves the ticket claimed; an answer after it, from the chat card and from the ticket page, returns the ticket to claimed.
37. New server test: cursor on option 2, a first option other than "Yes" and a plan each give no card, no ticket Approve, and a refusal from `gx server agents answer <ticket> allow`; a stale id sends nothing.
38. New flow step in the story 35 flow: no card in chat, Show screen on the banner and ticket page.
39. New flow step: Show screen on a Blocked Queue agent, confirm Enable typing, close and reopen the screen and see the confirm again, confirm, send a digit; the agent continues and the controls go. Server test: keys refused as read-only when not Blocked. Update the flows that assert a Queue screen has no keys.
40. Vitest per changed notice, plus a check that `rg -i 'in the TUI|Agents tab'` finds no user-facing web or pause text. Flow 158 and the ticket flow click Show screen.
41. Flow 157 or a new step: "Answer on screen" releases the hook and opens the screen with keys; no card returns, also for a question with Option previews.
42. Server test: an unreadable permission, a slash picker and a startup dialog list no card; flow 157 shows the banner and Show screen. Both unreadable Claude steps are rewritten, on the design page (in the flow 157 test) and on the Agents page (flow 158): Show screen, no Allow once, Deny or Close dialog. The readable design page steps of flows 154 and 157 keep their buttons. The catalog lines of flows 157 and 158 are updated.
43. Server test with `recovery.follow-ups` set to `demo:follow-ups` and a controlled delay: a block lasting past it files one draft with the listed fields; a shorter block and a block with a card file nothing; rows with a heading stay plain text; an unregistered target only logs. `gx tickets show demo:follow-ups` lists the draft.
44. Server test: two sessions with the same key leave one draft with one "Seen again" line with a count; another title files a second draft; a bare epic name resolves to project `gx`.
45. Server test: a released question and a Codex turn error file nothing.
46. Failing-first server test and a new step in an existing session flow: a new chat on the fake trust dialog gets the input after a web attach, with no Take over click.
47. Same test and flow: after the answer the fake receives the first prompt once. Server test: a block during a gx typing batch does not end the batch.
48. Server test: restart the server over a held, Blocked session; the viewer gets the input.
49. Server test: a card that appears after the Blocked edge sends one push; the same card id sends no second one.
50. Command tests with recordings: each new check passes on good input and fails on a broken one, and a plain test run starts no real binary. The measurement run runs both doctors once with exit 0.
51. Check: the new ADR exists, ADR 0044, ADR 0047 and the glossary match, the gotchas line exists, and `gx tickets show gx:follow-ups/878` is closed.

**Mock states**

All lines use `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`. The mock was approved before the button rename, so where it says "Answer in the terminal" the build says "Answer on screen". Screen-read states have no such button. The fixture scenario `option-preview` and its shapes are new.

- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `all-phone`, 390px, scenario `option-preview` shape `all`. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `all-desktop`, 760px, scenario `option-preview` shape `all`. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `screen-phone`, 390px, scenario `option-preview` shape `screen`. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `screen-desktop`, 760px, scenario `option-preview` shape `screen`. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `screen-missing-phone`, 390px, scenario `option-preview` shape `screen` with an option other than the highlighted one picked. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `screen-missing-desktop`, 760px, scenario `option-preview` shape `screen` with an option other than the highlighted one picked. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `wide-long-phone`, 390px, scenario `option-preview` shape `wide-long`. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `wide-long-desktop`, 760px, scenario `option-preview` shape `wide-long`. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `multi-phone`, 390px, scenario `option-preview` shape `multi`. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `multi-desktop`, 760px, scenario `option-preview` shape `multi`. Parts: sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/question-detection/mocks/11-mock-preview-question-card.html`, `full-screen-phone`, 390px, scenario `option-preview` shape `wide-long` after the full-screen button. Parts: header, body.

## Out of Scope

- Printed question rounds. gx reads them from the transcript after the fact. Misses found there become follow-ups.
- A Queue agent's `gx tickets ask` question, which comes from the ticket log. Misses found there become follow-ups.
- The headless agent runner, which shows no terminal dialogs.
- Slash pickers shown as questions. That is a follow-up. A slash picker with no card is still reported as an unreadable prompt.
- `gx server stop` on a scratch server stopping the real server. That is a follow-up.
- Take over being ignored while gx types normally (`gx:follow-ups/888`).
- The diff side panel without a border, which shows when the diff plugin is disabled.
- Turning off Claude's file checkpointing to hide the panel.
- Codex permission cards.

## Self-decided design questions

| Question | Choice | Reason |
|---|---|---|
| Can a person answer a Blocked Queue agent's dialog on the web screen? | Yes, after an "Enable typing" confirm on each open, only while Blocked. Confirmed in the review. | The web is primary and has no other way to answer it. The confirm matches the existing rule for typing into a Queue agent. |
| What does the ticket page show for a prompt gx must not approve? | The description and Show screen, no Approve or Deny. | It replaces the TUI note with the web way to answer. |
| Which rule does `gx server agents answer` use to allow? | The same strict rule as the web. | One rule cannot grant a standing permission from any path. |
| What else is on the Queue chat card, and what does a late answer do? | No note or Dismiss, Deny sends Esc, a late answer ends the pause. | "Approve and Deny only", and today's unblock path already ends the pause. |
| Does a Codex permission block keep the banner's Allow once and Deny? | No, Show screen only. Command line verbs are unchanged. | The person answers on the real dialog, and the decision was no Codex cards. |
| What happens to old holders' title blink updates? | They stay until the session restarts. | Without the new signal, those updates are what rebuilds their cards. |
| Which review screen layouts are read? | Both. | Older Claude versions must not lose a working answer. |
| When is a screen card an Option preview card? | When the question on screen uses the preview layout. | Only the screen proves what keys the dialog takes. |
| Does a screen card remember previews seen as the cursor moves? | No. It shows the current one until the log supplies all. | The server keeps no state and never guesses. |
| Several unanswered log entries match the screen and differ? | Use none. | A wrong preview is worse than a missing one. |
| How do notes travel with "Chat about this" on a screen card? | As the next prompt after Claude is idle. | The terminal row is proven to make Claude ask and wait. No unproven key path is needed. |
| What about line breaks in a screen card note? | They become spaces. | Line breaks in the note field were never tried, and the hook path is unaffected. |
| Do multi-select questions get a preview pane? | No. | Claude draws them in the normal layout with a free-text row. |
| What does the pane show before a pick, or for a hook option with no preview? | The first (hook) or highlighted (screen) preview, and "No preview for this option." | A hook card has no terminal screen to point to. |
| When is the push sent? | When the card first appears. | The Blocked edge can come before the card. |
| Which cards count for the unreadable check, and how often does it run? | Only cards that answer the block. Once per block, possibly again after a restart. | A printed round does not unblock a dialog, and dedupe absorbs a repeat. |
| How big is the follow-up's screen text, and how are days counted? | 16 KB, with one fixed source for all repeats. | It gives one line per day on the shared writer. |
| Which web texts count as pointing to the TUI? | All that name the TUI or Agents tab, including the empty text and the pause reason. Stored reasons stay. | The rule is about what the web says, and old text needs no migration. |
| What are the screen buttons called? | "Show screen" on the banner and where a note was. Other screen buttons stay. | One name for the replaced notes, with no wider rename. |
| What if the real run misses a target? | A missing card blocks the close. A late one becomes a follow-up. | The numbers are a goal, and a missing card is a failure. |
| What happens to Codex hooks and hooked pauses alive at upgrade? | Hooks time out into the reviewer, and Retry ends a pause. | No extra code path is needed for a one-time state. |
| Is the Codex hook removal recorded? | A new ADR, and ADR 0047 gets the new button name. | It is hard to reverse and surprising without its reason. |

## Further Notes

- The implementation epic is blocked by `gx:text-box-standard-impl`, which brings the shared follow-up writer with a source description and the counted "Seen again" line.
- The facts behind this spec are in the research notes named `question-detection-*`, with screen captures, taken on Claude Code 2.1.332 and Codex 0.171.0. A later release that changes the panel header or a dialog layout turns the reading off, which shows up as an unreadable prompt follow-up and in the doctors.
- Glossary terms used here are Blocked, Question sheet, Question card, Option preview, Option preview card, Live blocker, Input owner, Queue agent and Follow-up.
