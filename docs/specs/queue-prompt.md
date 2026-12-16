## Problem Statement

When a chat or a Design session is Working, the person cannot write the next message. The Design prompt box is disabled. The chat prompt box lets the person type but offers only Interrupt. The server refuses the text. The person must wait, watch the session, and come back when it is Idle. Claude and Codex CLIs let the person type ahead. gx does not.

Typing into the agent's own input queue is not a fix. It cancelled a compaction, Enter can pick a dialog option, and gx could not show, edit or cancel the text.

## Solution

The person can send a **Next prompt** while a chat or Design session is Working. The gx server keeps it, shows it in an amber strip above the prompt box, and sends it through `Deliver` when the session turns Idle. The person can edit or cancel it before it is sent. A second send joins the first after a blank line, so Idle starts one turn.

This Design lifts an earlier ruling. `docs/specs/rename-chat.md` (Out of Scope) kept a queue of prompts held while the agent works out of that epic, and said the Message box keeps refusing text when the chat is not Idle. That still holds for every state except Working with a turn running.

The look is the stored mock (see Verification, Mock states).

## User Stories

1. As a person, I want to send a message while my chat is Working, so that I do not have to wait and come back.
2. As a person, I want the same in a Design session, so that I can line up my next instruction while the Design works.
3. As a person, I want the prompt box to stay open and enabled while the session is Working, so that I can type at any time.
4. As a person, I want the box to show Interrupt and Send next side by side while Working, so that I can choose between stopping the agent and queuing my text.
5. As a person, I want plain Send when the session is Idle, so that the normal flow does not change.
6. As a person, I want a placeholder that says the text sends when the agent is idle, so that I know what Send next does.
7. As a person, I want my Next prompt shown in an amber strip above the box, so that I can see what will be sent.
8. As a person, I want the strip to say "NEXT PROMPT" and "sends when the agent is idle", so that I know its state.
9. As a person, I want the strip in a Design session to also say "Auto-advance will not start", so that I know why the Design stops after this turn.
10. As a person, I want gx to send the Next prompt when the session turns Idle, so that I do not have to be there.
11. As a person, I want the Next prompt kept by the gx server and not typed into the agent's input, so that a compaction or a dialog is never disturbed.
12. As a person, I want the Next prompt to survive a gx server restart, so that I do not lose text I wrote.
13. As a person, I want a second Send next to join my waiting Next prompt after a blank line, so that Idle starts one turn.
14. As a person, I want the strip to show both parts with a divider and a line "Added to your Next prompt. One turn will run.", so that I see the join.
15. As a person, I want Edit on the strip to move the text into the box and remove the Next prompt, so that I can change it.
16. As a person, I want Edit to put the Next prompt text first, then a blank line, then any draft already in the box, so that nothing I typed is lost.
17. As a person, I want a one-line note after Edit saying the text is no longer waiting, so that I do not expect it to be sent.
18. As a person, I want Cancel to remove the Next prompt at once with no confirm, so that dropping it is quick.
19. As a person, I want a Next prompt to stay waiting after I Interrupt, so that Interrupt never sends something I did not mean to send yet.
20. As a person, I want the strip after Interrupt to say "waiting, not sent" and offer Send now, Edit and Cancel, so that I decide what happens.
21. As a person, I want the box to show plain Send after Interrupt, so that the Idle flow is normal.
22. As a person, I want a send from the box, while Idle with a Next prompt waiting, to send both together as one prompt, so that nothing is left behind.
23. As a person, I want Send now to send the held Next prompt at once, so that I can release it with one click.
24. As a person, I want a second Send next while a Next prompt is held to join it and make it waiting again, so that the new text goes out at the next Idle.
25. As a person, I want a Next prompt to wait through Blocked and Rate-limited, so that a permission dialog or a limit does not drop it.
26. As a person, I want Working with background work only to send my text at once, as today, so that a finished turn with a task running does not make me wait.
27. As a person, I want Send next offered only while a turn is running, so that Blocked, Rate-limited, Starting and Exited keep today's refusal and I never send text into a dialog.
28. As a person, I want Send next to skip the "the conversation moved" check, so that writing ahead works while the agent adds messages. A plain send keeps the check.
29. As a person, I want a Next prompt that starts with `/` to be accepted, so that I can line up a slash command.
30. As a person, I want a Next prompt to keep its images, so that I can attach them ahead of time.
31. As a person, I want the Next prompt kept when the session Exits, so that a crash does not lose my text.
32. As a person, I want the strip to show while the session is Exited, with Edit and Cancel, so that I can still reach the text.
33. As a person, I want a Restored session to hold the Next prompt and not send it by itself, so that an old text never goes out unasked.
34. As a person, I want Send now to show once the session is Restored and Idle, so that I can release the held text.
35. As a person, I want removing a chat to delete its Next prompt, so that no text lingers.
36. As a person, I want a New session never to inherit a Next prompt, so that text stays with its session.
37. As a person, I want gx to refuse a Next prompt while the session's first prompt is still pending, with a clear reason, so that the first prompt always goes first.
38. As a person, I want a waiting Next prompt to go before an Action at one Idle, with the Action card kept, so that my text comes first and the Action can run at the next Idle.
39. As a person, I want a held `/rename` and Screen view "Text to type" to send at once and independently, so that they do not wait behind my Next prompt.
40. As a person, I want gx never to join an Action into my Next prompt, so that I know exactly what the agent receives.
41. As a person, I want a Design session with a Next prompt waiting to send it at Idle and start no Auto-advance, so that my text is not overruled.
42. As a person, I want no Auto-advance while a Next prompt exists, waiting or held, so that a held text is never raced by the Design.
43. As a person, I want the sent Next prompt saved to Sent messages when gx delivers it, as one entry with the joined text, so that history shows what the agent got.
44. As a person, I want Edit, Cancel, Exit and Interrupt to leave nothing in Sent messages, so that history holds only what was sent.
45. As a person, I want a failed delivery to show the existing "Send failed" card and keep the history entry, so that I can retry.
46. As a person, I want the waiting text shown only in the strip, so that it is in one place.
47. As a person, I want the strip to show on every browser and tab that has the session open, so that a second device sees the same Next prompt.
48. As a person, I want Edit or Cancel on a Next prompt that was just sent to be refused with a short notice, so that nothing moves wrongly.
49. As a person on a phone, I want the strip full width and a full-width button row with 44px buttons, so that I can tap them.
50. As a person, I want a Queue agent's box (Fix agent, iteration) to keep Interrupt while Working and plain Send when Idle, so that ralph-loop's run is not disturbed.
51. As a person using the CLI, I want `gx agent prompt` to keep refusing while the session is Working, so that scripts behave as before.

## Implementation Decisions

### Holder and lifetime

The gx server holds the Next prompt in session metadata, next to the first prompt. It is never typed into the agent's own input queue and never held only in the browser. It survives a server restart that does not Exit the session. A session has at most one Next prompt, with text and images. The implementer picks the metadata field names and the wire shapes.

### Sending and the Idle edge

The Next prompt waits for Idle and sends alone through the normal send path (`Deliver`). Delivery uses the same path as a plain web send, including the history save, the "Send failed" card and the typing lock. At one Idle with a waiting Next prompt and an Action card, the Next prompt goes first and the Action card stays. gx never joins another send, such as an Action, into the Next prompt. The Idle edge sends it only when it is waiting, not held.

### States and gating

Send next is accepted only in Working with a turn running. Idle, or Working with background work only (already promptable), sends at once as today. Blocked, Rate-limited, Starting and Exited keep today's refusal for new text. A Next prompt that already waits keeps waiting through Blocked and Rate-limited. Send next is for the chat and Design prompt boxes only. A Queue agent gets no Next prompt (it has no session metadata, and ralph-loop owns its finish detection). The CLI `gx agent prompt` keeps refusing while Working.

### Waiting and held

A Next prompt is waiting or held. Waiting sends at the next Idle. Held is never sent by itself. A Next prompt becomes held after Interrupt and after Restore. Send now, Edit and Cancel act on a held one. Held shows "waiting, not sent" in the strip. The implementer picks the internal marker.

### Joining

A second Send next joins the Next prompt after a blank line, whether the first is waiting or held. A join makes the Next prompt waiting again. Images add up. At Idle, a plain Send from the box with a Next prompt present sends the Next prompt and the box text together as one prompt, joined after a blank line, with the Next prompt first.

### Stale-message check

Send next skips the "conversation moved" check, because the agent keeps adding messages while the person writes ahead. A plain send keeps the check.

### Slash text

Send next accepts text that starts with `/`. The implementer handles two cases. First, when a join puts text after a blank line, the joined prompt must still behave as the slash command the person meant. Second, the slash command's own output watch that a plain slash send starts must also run when the Next prompt is delivered. The implementer picks how, and writes tests for both.

### Race between Edit, Cancel and the send

The server decides. When the Next prompt was already taken for delivery, Edit and Cancel are refused with a short notice and nothing moves.

### Edit

Edit moves the Next prompt text into the box and removes the Next prompt in one step. There is no inline edit mode. If the box already holds a draft, the Next prompt text goes first, then a blank line, then the draft. After Edit the strip is gone and a one-line note says "Edit moved your Next prompt back into the box. It is no longer waiting." Sending again makes it a Next prompt (Working) or sends at once (Idle).

### Cancel

Cancel removes the Next prompt at once, with no confirm.

### Interrupt

After Interrupt the session turns Idle and the Next prompt stays and is not sent. The strip gets Send now, Edit and Cancel. The box shows plain Send.

### Exit, Restore, removal

Exit (crash, stop, close) keeps the Next prompt in metadata. The strip stays above the box while the session is Exited, with Edit and Cancel. After Restore it is held. Send now shows once the session is Restored and Idle. Removing the chat deletes the Next prompt with the chat's metadata, with no confirm. A New session never inherits it.

### Other pending sends

- The first prompt: the server refuses a Next prompt while the first prompt is pending, with a clear reason. The two never coexist.
- A held `/rename` is independent. It types at once in Working or Idle and holds only in Blocked. Both typers take the per-chat typing lock, so they never mix.
- Screen view "Text to type" goes to the agent at once, even while a Next prompt waits. When the Next prompt later sends, the existing draft clear runs first, as for any send.

### Auto-advance

At a Design Idle with a Next prompt waiting, gx sends the Next prompt and starts no Auto-advance. While a Next prompt exists, waiting or held, a Design Idle starts no Auto-advance. After the Next prompt's turn ends at Idle with no Next prompt, Auto-advance works as today. The strip in the Design view says "Auto-advance will not start".

### Sent messages

The Next prompt enters Sent messages when gx delivers it, just before typing, the same point as a web send. A joined Next prompt is one entry with the joined text. Images are copied into history at the same moment. Edit, Cancel, Exit and Interrupt leave nothing. A failed delivery keeps the entry, and the "Send failed" card holds the text too. While the Next prompt waits, the list shows nothing for it.

### Prompt box and strip look

- Chat box while Working: the box stays enabled. Placeholder "Message the agent. It sends when the agent is idle." Buttons Interrupt (secondary) and Send next (main) side by side. Idle shows plain Send. The placeholder and label must follow `docs/text-boxes.md` (no "name" in a label, placeholder or box name).
- Design box while Working: the same two buttons, after the Auto menu. The note stays as today.
- Phone: the box, then a full-width row with Interrupt and Send next (44px buttons).
- Strip: an amber strip directly above the box, inside the composer: the label "NEXT PROMPT" and "sends when the agent is idle", the full text, then Edit and Cancel. Joined, it shows both parts with a dashed "blank line" divider and the line "Added to your Next prompt. One turn will run." After Interrupt the label reads "waiting, not sent" and Send now (amber) comes before Edit and Cancel.
- Tablet uses the desktop layout.

### Sample texts

The mock holds sample text. It is a sample and not final. No product code matches or parses a sample, and a fake or test may print it only as arbitrary text, never asserted as the program's real wording.

- `$(gx tickets root)/queue-prompt/mocks/01-next-prompt-ui.html`, every state, the footer part: "claude-opus · 41% context" (sample, not final).
- `$(gx tickets root)/queue-prompt/mocks/01-next-prompt-ui.html`, every state, the chat transcript lines: sample, not final.

The strip and button texts listed under "Prompt box and strip look" are product copy and are not samples.

### Names

The term is **Next prompt** everywhere, in the UI, docs and code comments. It is never "queue" or "queued": Queue is the ticket Server queue.

## Testing Decisions

A good test checks external behavior: what the person sees in the strip and box, what the agent is sent and when, and what is saved. It does not check which function ran.

Seams, highest first:

1. **The server prompt seam (Go).** Send a Next prompt through the session prompt verb with a fake agent session, and drive the Idle edge. This covers holding, joining, waiting and held, the Idle send, ordering against an Action, first-prompt refusal, Auto-advance, Exit and Restore, history, the failed-delivery card, the stale-check skip, slash text and the Edit and Cancel race. Reason: the rules live in the server, so a server test sees all of them without a browser. Prior art: the existing session prompt, send-once-idle, first-prompt and Auto-advance tests.
2. **The prompt box components (vitest).** Render the chat and Design composers with a session in each state, and check the buttons, the placeholder, the strip, Edit's text merge and Cancel. Reason: the merge and the gating are pure view logic. Prior art: the existing composer and `usePromptSend` tests.
3. **One Playwright flow** on a fixture server. Reason: only a browser shows the real strip look, the phone layout and the live update across two pages (see New e2e flows).

Use fixed instants and a test-controlled Idle edge, never sleeps (see the gx test guidelines on waits and state reads). Each test for a wait on time or concurrency runs 20 times before commit with the runner's repeat flag.

## New e2e flows

New e2e flows: 1

- **Next prompt.** On a new fixture scenario with a Working chat and a Working Design session (the implementer picks the name), the flow sends a Next prompt, joins a second, edits one, cancels one, interrupts, uses Send now, and turns the session Idle. It checks the strip look at 900px and 390px against the Mock states, and that a second browser page shows the same strip. Why vitest and Go cannot cover it: the look, the phone layout, and the two live pages need a real browser against the server.

## Verification

Run every check against a temporary gx server with `gxfixture`. Desktop checks use 900px width and phone checks 390px. The new fixture scenario is the one the new flow uses (see New e2e flows). A Mock states line holds the look check, so a story entry names the state and does not repeat it.

Stories 1 to 6 (the box while Working and Idle):
- Flows: the new "Next prompt" flow; catalog flows 75 and 76 (Interrupt, and Send and draft) stay green.
- CLI and server checks: none.
- New steps: on the Working chat the box is enabled with Interrupt and Send next; on Idle it shows plain Send; the placeholder reads as in the mock. Mock states `chat-waiting`, `phone-waiting`, `design-waiting`.

Stories 7 to 9, 46 and 49 (the strip):
- Flows: the new "Next prompt" flow.
- CLI and server checks: none.
- New steps: after Send next, the strip shows the label, the text and Edit and Cancel; the Design strip adds "Auto-advance will not start"; the strip is the only place the text shows. Mock states `chat-waiting`, `phone-waiting`, `design-waiting`.

Stories 10 to 12 (sending at Idle, kept by the server):
- Flows: the new flow.
- CLI and server checks: with a Next prompt waiting, restart the server and check the strip still shows; end the turn and check the session chat shows the text as one user message; `go run . agents chat <session> --json` exits 0 and lists it.
- New steps: as above.

Stories 13, 14, 24 and 22 (joins):
- Flows: the new flow.
- CLI and server checks: `go run . agents chat <session> --json` shows one user message with the two texts separated by a blank line.
- New steps: a second Send next joins; the strip shows both parts and the join line; a plain Send from the box on Idle sends both as one. Mock states `chat-joined`, `phone-joined`.

Stories 15 to 18 (Edit, Cancel):
- Flows: the new flow.
- CLI and server checks: none.
- New steps: Edit moves the text into the box (before a draft, with a blank line) and shows the moved note; Cancel removes the strip with no confirm; after either, ending the turn sends nothing. Mock states `chat-edit-moved`, `phone-edit-moved`.

Stories 19 to 21 and 23 (Interrupt, Send now):
- Flows: the new flow.
- CLI and server checks: none.
- New steps: Interrupt leaves the strip with "waiting, not sent", Send now, Edit and Cancel; the box shows plain Send; Send now sends the text. Mock states `chat-interrupted`, `phone-interrupted`.

Stories 25 to 29 (states, stale check, slash text):
- Flows: the new flow for Working; catalog flow on a Blocked chat for the refusal.
- CLI and server checks: a Next prompt sent through the verb on an Idle, Blocked, Rate-limited or Starting session is refused as today; on a Working session with a turn running it is accepted even with an old last message; a text starting with `/` is accepted and runs as that command at Idle. These are Go tests on seam 1.
- New steps: none beyond the flow.

Stories 30 to 36 (images, Exit, Restore, removal):
- Flows: the new flow covers one Exit and Restore step.
- CLI and server checks: after Exit the strip shows with Edit and Cancel and no Send now; after Restore it is held and nothing sends at Idle; removing the chat deletes the text (Go test); a New session shows none.
- New steps: one Exit and Restore step in the new flow.

Stories 37 to 42 (other sends and Auto-advance):
- Flows: none new (Go tests on seam 1).
- CLI and server checks: with a pending first prompt a Next prompt is refused with a reason; with an Action card and a Next prompt at Idle the text goes first and the card stays; `/rename` and Screen view "Text to type" send at once; a Design Idle with a waiting or held Next prompt starts no Auto-advance.
- New steps: none.

Stories 43 to 45 (history, failure):
- Flows: none new.
- CLI and server checks: Sent messages holds one entry with the joined text after delivery and none after Edit, Cancel, Exit or Interrupt; a failed delivery shows the "Send failed" card and keeps the entry (Go tests).
- New steps: none.

Story 47 and 48 (other pages, races):
- Flows: the new flow, with a second browser page.
- CLI and server checks: Edit on a Next prompt already taken for delivery is refused with a notice (Go test).
- New steps: a second page shows the same strip and loses it on Cancel.

Stories 50 and 51 (Queue agent, CLI):
- Flows: the catalog flow that shows a Queue agent's box.
- CLI and server checks: `go run . agents prompt <working session> "x"` exits non-zero with the session-not-idle reason; a Queue agent's box shows Interrupt while Working and Send when Idle.
- New steps: none.

Mock states (mock `$(gx tickets root)/queue-prompt/mocks/01-next-prompt-ui.html`; fixture scenario: the new Next prompt scenario in `gxfixture`, which must be written):
- `chat-waiting`, 900px: parts `chat`, `composer`, `next-prompt`, `prompt-box`.
- `chat-joined`, 900px: parts `chat`, `composer`, `next-prompt`, `prompt-box`.
- `chat-edit-moved`, 900px: parts `chat`, `composer`, `moved-note`, `prompt-box`.
- `chat-interrupted`, 900px: parts `chat`, `composer`, `next-prompt`, `prompt-box`.
- `phone-waiting`, 390px: parts `chat`, `composer`, `next-prompt`, `prompt-box`.
- `phone-joined`, 390px: parts `chat`, `composer`, `next-prompt`, `prompt-box`.
- `phone-edit-moved`, 390px: parts `chat`, `composer`, `moved-note`, `prompt-box`.
- `phone-interrupted`, 390px: parts `chat`, `composer`, `next-prompt`, `prompt-box`.
- `design-waiting`, 900px: parts `chat`, `composer`, `next-prompt`, `prompt-box`.

New flows or scenarios to write: the `gxfixture` scenario for a Working chat and Working Design session whose turn ends on cue, and the "Next prompt" flow.

## Out of Scope

- A Next prompt for a Queue agent (Fix agent, iteration).
- A Next prompt from the CLI `gx agent prompt`, which keeps refusing while Working.
- More than one Next prompt per session.
- An inline edit mode for the strip.
- Typing into the agent's own input queue.
- Showing the waiting text in Sent messages.
- A Next prompt for Blocked, Rate-limited, Starting or Exited sessions.
- Keeping a Next prompt for a New session.

## Further Notes

- The earlier ruling in `docs/specs/rename-chat.md` (a queue of prompts held while the agent works is out of scope) is lifted for Working with a turn running.
- The map's closed tickets (the look, exit, held sends, history, Queue agent and the first spec round) are the source of these decisions.
