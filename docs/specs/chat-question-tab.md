# Questions and chat tabs on the Agents page, and a chat that keeps following

Implementation epic: `chat-question-tab-impl`.

## Problem Statement

On the Agents page, an open question card is docked under the messages and capped at half the screen. A long question or an Option preview card is hard to read, and the messages above it get little room. The Design page already solves this with a Questions and Chat switch, but the Agents page does not have it.

A chat also stops following the newest line from time to time. The Person suspects the Working card under the chat, because its height changes all the time. The card is the trigger. The cause is that the scroll code reads a scroll the browser makes on its own as the reader scrolling up, and then never follows again. It happens mostly in Safari and in every iPhone browser.

## Solution

While a chat on the Agents page has an open Question card, a "Questions (answered of total) | Chat" switch shows under the session header. The Questions view gives the whole column to the Question sheet. The Chat view shows the messages and the composer. A card opens in Questions, and an answer goes back to Chat. Escape no longer leaves the Questions view, on the Agents page or on the Design page.

A chat stops following only when the reader's own input scrolls it up. A change of layout never stops it. This holds for the Agents page, the Design page, the subagent page and the build output in the Restart dialog.

## User Stories

1. As a Person, I want a Questions and Chat switch on the Agents page while a card is open, so that I can give the question the whole screen and still reach the chat.
2. As a Person, I want every kind of card to bring the switch (a printed Grilling round, a Claude dialog from the hook or read from the screen, a Codex question, a permission or plan prompt, a Queue agent's permission prompt, an open ticket ask), so that cards behave the same way.
3. As a Person, I want the switch to read "Questions (answered of total)", counting each question that has a pick or a typed answer, as the sheet's own line does, so that I see how much is left.
4. As a Person who is not typing, I want the page to open in Questions when a card arrives, so that I see what the agent waits for.
5. As a Person, I want the Question sheet to fill the Questions view with no height cap, so that I can read long questions and Option previews.
6. As a Person, I want the Working card above the sheet in the Questions view, so that I know what the agent still runs.
7. As a Person, I want the session notices, the Blocked card, the Delivery card and the failure banner under the sheet, so that I do not miss a problem while I answer.
8. As a Person, I want no composer in the Questions view, so that the question gets the room.
9. As a Person, I want the Chat view to show the messages, the Working card, the "Starting the agent" line, notices, cards and the composer, and no sheet, so that I can read and type as usual.
10. As a Person, I want to pick Chat to interrupt the agent or send a free message, with my composer draft kept, so that an open card does not trap me.
11. As a Person, I want my pick of Chat to hold for that session and card, so that the page does not jump back while I read.
12. As a Person, I want a switch between views to keep my picks, notes, current question, a refusal message and a send in progress, so that looking at the chat costs nothing.
13. As a Person, I want Submit, Dismiss, "Answer on screen" and "Chat about this" to take me to Chat once the server accepts them, so that I watch the agent carry on.
14. As a Person, I want a refused or failed answer to leave me in Questions with its message, so that I can retry or open the screen. When a ticket ask is refused because the agent is not ready, the message ends with "Approve the agent's prompt first, then send again.", as on the ticket page, so that I know what to do.
15. As a Person, I want a later card to open in Questions again, so that an earlier pick does not hide a new question.
16. As a Person, I want the page to go to Chat, with no switch, when the card goes away on its own, so that I am not left on an empty view.
17. As a Person, I want to stay in Chat after I send a prompt while a card is open, so that I see the reply to what I sent.
18. As a Person, I want Submit on a printed round to be off while a turn runs, with my picks kept, so that I do not send an answer the server will refuse.
19. As a Person, I want Submit on a dialog, Codex, permission or ticket ask card to stay on whatever the session state, as today, so that the new rule for printed rounds does not block them.
20. As a Person on a phone with the keyboard open, I want the Working card and the session header hidden and the switch kept in the Questions view, so that the question has room. The Working card stays while a running turn keeps Submit off, so that I see why.
21. As a Person on a tablet with the keyboard open, I want the Working card to stay and the header hidden, so that I still see the running work.
22. As a Person, I want Escape to do nothing to the Questions view on the Agents page, and to open no Interrupt confirm there, so that one key press does not move me.
23. As a Person on the Design page, I want Escape to leave me in Questions, so that I stop leaving it by accident.
24. As a Person starting a chat that stops at the folder trust dialog, I want the card in Questions and the "Starting the agent" line in Chat, so that I can answer the dialog first.
25. As a Person on the Agents page, I want the chat to keep following the newest line while the Working card grows, shrinks, appears or goes, so that I do not have to scroll down by hand.
26. As a Person on the Design page, I want the chat to keep following the same way, so that both chats behave alike.
27. As a Person on a subagent page, I want the log to keep following when its box changes height (the keyboard opens or closes, or a header row wraps while the subagent's numbers change), so that I see the newest line.
28. As a Person watching the build output in the Restart dialog, I want it to keep following as the line window moves, so that I see the newest line.
29. As a reader, I want a scroll up with the wheel or trackpad to stop following, so that I can read older lines.
30. As a reader, I want ArrowUp, PageUp, Home and Shift+Space to stop following after I click in the chat, so that I can read with the keyboard.
31. As a reader, I want a drag of the scroll bar up to stop following, so that the chat does not pull me back.
32. As a reader on a phone, I want a finger drag that scrolls up to stop following, by the text or by the iOS scroll bar, so that the chat does not pull me back.
33. As a reader, I want a small scroll up to stay where I put it, also while a smooth scroll is still moving, so that the chat does not snap to the bottom.
34. As a reader, I want following to start again when I scroll down to within 80px of the bottom, so that I do not have to hit the exact end.
35. As a reader, I want following to start again when a size change leaves me at the very bottom, so that new lines show when I can already see the end.
36. As a reader, I want input that scrolls nothing (a press, a tap, a wheel or key at the top of a short chat), a find-in-page jump, a link to an anchor and typing in the composer to leave following on, so that only a real scroll up stops it.
37. As a Person using the build output, I want its Tab stop kept, and the shown lines held while I am scrolled up and updated again once I follow, so that the new scroll rules do not break it.
38. As a Person in the Chat view while a card is open, I want Escape to open the Interrupt confirm as today, so that I can stop the agent with the keyboard.
39. As a Person typing in the composer when a card arrives, I want to stay in Chat with the switch shown, so that my keys do not land somewhere else.
40. As a Person who presses Enter on a chat in the sidebar that then shows Questions, I want the first answer focused, so that I can answer with the keyboard. A chat that shows Chat, with a card open or not, focuses the composer's prompt box. A locked composer has no prompt box, so nothing takes focus there.
41. As a Person in Chat on the Agents page when a card arrives that I have not seen, I want an amber light to circle the border of the Questions tab until I open it once, so that I know a question waits.
42. As a Person whose cursor is in the empty composer when a card moves the page to Questions, I want the first answer focused, so that my keys do not go into a box I cannot see.
43. As a Person with the Interrupt confirm open when a card arrives, I want to stay in Chat with the switch shown, so that I can confirm or cancel the interrupt first.

## Implementation Decisions

### Which cards bring the switch

Every open card on the Agents page brings the switch, whatever its source. There are five sources: a printed round, a Claude dialog, a Codex question, a permission or plan prompt, and a ticket ask (the open `gx tickets ask` question of a paused ticket, listed in the chat of its Queue agent, of its Fix agent or of a plain session that belongs to the ticket). No card stays docked under the messages. The sheet's height caps (half the screen, 70% with a preview) and the rule that squeezes the card when a banner or the first-prompt line sits beside it are removed.

"Open card" means the card the sheet shows: the first card the chat lists, or a Claude dialog card that gx still holds after a refused answer while the session stays Blocked. A held card keeps the switch.

A ticket ask card keeps what it has today: one question, and Submit as its only button (no Dismiss, no "Answer on screen", no Huh?). Its answer goes through the ticket answer code, and Submit does not depend on the session state, as today. The server can still refuse the answer with `agent-not-ready`, when the live agent that asked is blocked on a dialog or stays busy. The card, the picks and the view then stay. The sheet words this refusal with the ticket page's `refusalText` (`webui/src/ticket/answer.ts`): the server's message (it starts with "agentrunner: session not ready") followed by "Approve the agent's prompt first, then send again." Both pages share that one function, with no copy of the sentence in the chat. Every other refusal, and every other card source, keeps today's wording. While a permission card is open it is the only card listed. Once it is answered, the ticket ask comes back as the shown card and opens in Questions. Where gx cannot read or approve a Queue agent's prompt there is no permission card: the ticket ask stays in the sheet, with the Blocked failure banner under it.

### The switch and its count

Reuse the existing `ViewSwitch` component of the Design page, with no Status segment, under the session header. The label is "Questions (answered of total)" for every card. Total is the number of questions in the card. Answered uses the same rule as the sheet's "N of M answered" line and its question dots: a pick, a typed answer or Huh? counts, a note alone does not, and a picked text row needs its text. A one-question card reads "Questions (0 of 1)". There is no rule per source. The Submit rules do not change, so a printed round can still be sent with only a note.

The switch's count and the sheet read one copy of the card's draft, owned above both, keyed by session and card. The Design page does this today. Two copies of the draft would let the count go stale.

The Design page's own count does not change.

### View rules

The view is derived on each render, not stored and then patched, as on the Design page:

- With no open card there is no switch and the page shows Chat.
- With an open card the page shows Questions, unless there is a pick for this session and this card.
- A card that arrives while the composer has focus and holds text stores a pick of Chat for that card. With an empty composer, or focus elsewhere, it opens in Questions.
- A card that arrives while the Interrupt confirm is open also stores a pick of Chat for that card, whatever the composer holds. The confirm stays open. Closing it, either way, does not move the view.
- Picking a segment stores the pick. So does an accepted answer (Submit, Dismiss, "Answer on screen", "Chat about this") and a prompt sent from the composer, both as a pick of Chat.
- One pick is remembered, in page memory, keyed by session id and card id. A reload forgets it.
- A pick that an answer stored ends when its card leaves the list. A card with the same id that comes back opens in Questions.
- A refused or failed answer stores no pick.
- An answer that the server accepts after the Person has moved to another session does not move that other session.

"Show screen" opens the screen view and does not change the view. "Answer on screen" goes to Chat and opens the screen view.

### The waiting animation

The Questions segment animates while the open card is unseen: the Questions view has not shown for this session and card yet. In practice this is a card that arrived while the Person was typing or had the Interrupt confirm open. It stops when the Questions view shows once, and does not start again for that card. A card the Person already saw never animates. An answered card that left the list and comes back is a new card here.

The Design page's switch does not animate: its page moves to Questions when a card arrives.

The look: the Questions segment gets a 1px border with an amber light circling it, a conic gradient from the border colour to the waiting tone (`tone.waiting.fg`), turned by the theme's `orbit` keyframes, 3s linear, forever. The label and the segment background do not change. A device that asks for reduced motion sees the same border, still. The segment's own styles beat a plain attribute selector, so the animation must be part of the component's styles.

### Focus

Enter on a chat in the sidebar asks the page to focus the composer's prompt box. When that chat shows Questions, the request focuses the first answer of the current question instead (its answer box for a text question). This also holds for a Queue agent's locked composer, so the Questions target must not depend on the composer having a prompt box. The request waits for the chat to be read, so it is not lost. In the Chat view it focuses the composer's prompt box as today. A locked composer has none, so nothing takes focus.

Focus never stays in the hidden composer. When an arriving card moves the page to Questions while the composer has focus (it is then empty, see "View rules"), focus moves to the first answer, the same target as above. Otherwise an arriving card does not move focus.

### What each view holds

Questions view, top to bottom: the switch, the Working card, the Question sheet filling the rest of the column with its buttons, then the session notices, the Blocked card, the Delivery card and the failure banner. There is no composer, for every card source, including a Queue agent's locked composer.

Chat view, top to bottom: the switch (while a card is open), the messages (or "No messages yet"), the Working card, the "Starting the agent" line, the session notices and cards, and the composer. There is no question sheet.

The "No messages yet" line and the "Starting the agent" line belong to the Chat view only. A folder trust dialog is a card that is open while the first prompt is still held, so it shows the switch, and the "Starting the agent" line shows in Chat.

Which banner and cards show does not change. In particular, the Blocked failure banner stays hidden while a Claude dialog or permission card is open, in both views.

The composer is hidden in the Questions view, not unmounted, so its draft, its attached images and an unlocked Queue composer stay. Switching views loses nothing of the sheet's state either: picks, notes, the current question, a refusal message and a send in progress.

The Chat view opens at the newest line each time it shows, as on the Design page.

The sheet in the Questions view keeps the same minimum readable height as on the Design page, and the column scrolls when the screen is too short for it.

### Submit on a printed round while a turn runs

A printed round's Submit is off while the session is working and the work is not only background tasks. The picks are kept, and Submit turns on when the agent stops. The server already refuses such an answer. Dialog, Codex, permission and ticket ask cards are not affected, and their own Submit rules stay.

### Keyboard open

With the on-screen keyboard open, in the Questions view:

- On a phone the Working card hides. The session header hides, as today. The switch stays. While a printed round's Submit is off because a turn runs, the Working card stays, because it is the only sign of why.
- On a tablet the Working card stays. The header hides, as today.

The Chat view does not change.

### Escape

Escape never leaves the Questions view. Remove the Design page's Escape handler and its tests. Add no replacement key.

In the Questions view of both pages, Escape also opens no Interrupt confirm, which is today's behaviour on the Design page. This matters on the Agents page, where the hidden composer still holds the Interrupt control. The Interrupt rule that treats the Questions view as something on top of the page stays and covers the Agents page too. Escape inside a note or answer box, and Escape on an open dialog, popover or menu, behave as today.

In the Chat view, Escape opens the Interrupt confirm as today, also with a card open. The marker that tells the Interrupt rule "the Questions view is on top" (`data-questions-view`) exists only while the Questions view shows. A sheet that stays mounted but hidden must not leave it in the page.

### Follow-scroll: what stops following

The fix is in the shared follow-scroll hook, so all its users get it. Do not special-case the Working card.

Only the reader's own input stops following:

- a wheel event that scrolls up;
- ArrowUp, PageUp, Home or Shift+Space on the scroll box;
- a scroll that moves up while the scroll bar is held (a `pointerdown` whose target is the scroll box, until `pointerup` or `pointercancel`);
- a scroll that moves up while a finger is down on the box and has moved. The finger's direction does not matter, because a drag of the iOS scroll bar moves the finger opposite to a drag of the text. Use touch events, not pointer events: iOS cancels the pointer events early in a drag.

Wheel and keys do not stop following when the box cannot scroll up. A press or touch that scrolls nothing keeps following. A scroll event with none of these inputs never stops following. There is no fallback that guesses from the layout.

### Follow-scroll: what starts it again

- A scroll that does not move up and ends within 80px of the bottom.
- A size change that leaves the view at the very bottom (a gap of 1px or less).

A scroll up never starts following again.

A size change that arrives between an upward wheel or key and the scroll it causes does not start following again, although the gap is still 0 at that moment. An input that scrolls nothing must not block the size-change rule for good.

### Follow-scroll: taking the bottom back

While following, a scroll event that finds a gap of 80px or more pins the box to the bottom at once. The hook also looks once more on the next animation frame and pins then if the gap is 80px or more. This covers a box that grew and shrank back within one frame, which the size observer does not report. The hook stops using the content height of the last scroll event.

### Follow-scroll: interface and focus

Callers keep the same three things from the hook (box ref, inner ref, scroll handler). The optional "is it following" callback hears every change, including one caused by a size change, so that the build output starts taking new lines again.

The scroll box can take focus without becoming a Tab stop (`tabIndex = -1`), so that key events reach it. A mouse click shows no focus ring. A box that already is a Tab stop, such as the build output, stays one.

### Prior code

Branch `research/chat-question-tab-follow-scroll` holds a candidate hook with its tests. It predates the final rules above for touch and for starting to follow again: it stops on a finger moving down, and it follows again on any scroll within 80px, which undoes a smooth PageUp. Use it as a start, and follow the rules above where they differ.

### Sample texts

- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, state `permission-phone`, part `sheet`: "Q1 - Allow this command?", "git push origin delivery-retries", "Approve", "Deny". This is a sample and not final.

The question rounds and their options, the dialog preview, the chat messages, the task name and the session name in the other states are samples too and not final. No product code matches or parses a sample. A fake or a test may print one only as arbitrary text, never asserted as a program's real wording.

### Left to the implementer

Component, state and prop names. Where the view and the draft owner live. How the sheet's state survives a view switch. Where `tabIndex` is set (the hook or the chat scroller). Mock part markers. The seed data of the new fixture scenario.

## Testing Decisions

A good test drives what the Person does (a segment press, an answer, a key, a wheel) and reads what the page shows or where the box is scrolled. It does not read component state or the hook's refs.

Seams:

- **The follow-scroll hook, in vitest.** The bug is an order of events, which jsdom can replay with mocked scroll position and sizes and a fake size observer and animation frame. Chromium does not reproduce the WebKit order, so a Playwright flow cannot prove the fix. Add no Playwright flow for it.
- **The Agents page session column, in vitest**, rendered with a fake chat read and a fake answer call. This is the highest seam that holds the switch, the sheet and the composer together. It covers card sources, the count, the view rules, focus, the disabled Submit, the keyboard rules and Escape.
- **The Design page, in vitest**, for Escape.
- **Existing Playwright flows**, only for real layout and real server round trips: the sheet filling the column on a phone and a wide screen, and an answer reaching the agent.

Prior art: the hook's existing tests, the Agents chat and session view tests (including the phone keyboard tests), the Design chat log tests, flow 223 (Option preview card), flows 157, 158 and 160 (permission and Blocked sessions), flow 215 (a Queue agent's permission card) and the phone flows that fake the keyboard by lowering the visual viewport.

Existing tests that change with the behaviour, in the same ticket as the change:

- The Design chat log test and the build output test that scroll up with a bare scroll event send a wheel event first.
- The Design page tests that expect Escape to leave Questions.
- Flow 223 (Option preview card) asserts the 70% and 50% height limits, which are gone.
- Flow 75 (read a session) and flow 224 (dev build runs) move a followed box up by setting its scroll position from a script and expect it to stay. A scroll with no input no longer stops following, so they scroll up with a real wheel.
- Any flow that reads messages or types in the composer on the Agents page while a card is open picks Chat first.

Extend existing flows before adding one, within the flow budget.

## Verification

Run against a temporary gx server. For the scroll stories, "tests" means the hook's vitest file and the named page tests.

Opening a card (stories 1 to 4)

- Surfaces: the web Agents page at 390px and 1280px.
- Flows: 158 on scenario `agents-blocked`, which holds a hook dialog, a screen-read dialog, a Codex question, a permission prompt, a plan dialog, a printed round and a Queue agent's ticket ask; 215 on scenario `permission` for the Queue agent's permission card and the ticket ask behind it.
- Check: each of those chats opens in Questions with a "Questions (0 of N) | Chat" switch under the header, where N is the card's question count, and no card is docked under messages. A pick raises the count by one. A note alone on another question does not raise it, and the switch and the sheet's "N of M answered" line show the same number. The ticket ask reads "Questions (0 of 1)" and has Submit as its only button.
- New: extend flow 158 with the switch steps.

What the two views hold (stories 5 to 9)

- Surfaces: the web Agents page at 390px and 1280px.
- Flows: 223 on `option-preview`.
- New scenario: `chat-questions`, a plain Claude chat. Shape `round`: a printed round of two questions (one with options and a recommended one, one yes or no) with a background task running. Shape `notice`: shape `round` plus the resize notice.
- New: replace flow 223's 70% and 50% height limit assertions.
- Check: on `chat-questions` shape `round`, Questions shows the Working card, then the sheet filling the column, and no composer. Chat shows the messages, the Working card and the composer, and no sheet. On shape `notice` the notice is under the sheet in Questions and above the composer in Chat. On `option-preview` the sheet fills the column with no 70% limit and the page has no sideways scroll.
- Looks: the implementation tickets compare the Mock states `round-desktop`, `round-phone`, `preview-desktop`, `preview-phone`, `permission-phone`, `notice-phone`, `chat-desktop` and `chat-phone`. The verify step does not repeat this, as the Person chose.

Moving between views (stories 10 to 12)

- Surfaces: the web Agents page, `agents-blocked` and `chat-questions` shape `round` (a plain Claude chat with a printed round of two questions, one with options and one yes or no, and a background task running).
- Check: type a draft in the Chat composer, pick Questions, pick Chat: the draft is there. Make a pick and a note, go to Chat and back: both are there, on the same question. While in Chat, a new message arrives and the page stays in Chat.
- Tests: the session column's vitest case that shows a refusal message, goes to Chat and back, and finds the message, and the case where a send is still in progress across the switch.

Answering and cards that change (stories 13 to 17)

- Surfaces: the web Agents page, scenarios `agents-blocked`, `permission`, `option-preview` and `chat-questions` shape `round` (a plain Claude chat with a printed round of two questions, one with options and one yes or no, and a background task running).
- Flows: 158, 215 and 223.
- Check: Submit, Dismiss, "Answer on screen" and "Chat about this" each end in Chat, and `gx agents chat <id>` shows the answer where one was sent. A next card opens in Questions: on `permission`, after Approve, the ticket ask that was behind the permission card opens in Questions. On `agents-blocked`, an answer to the ticket ask ends in Chat. A dialog closed from the screen view leaves Chat with no switch. In Chat on `chat-questions` shape `round`, send a prompt: the page stays in Chat.
- Tests: the session column's vitest cases for a refused and a failed answer, which stay in Questions with the message. A ticket ask refused with `agent-not-ready` shows the server's message followed by "Approve the agent's prompt first, then send again."
- New: extend flows 158 and 223 with the "ends in Chat" assertions.

Submit while a turn runs (stories 18 to 19)

- Surfaces: the web Agents page at 390px, `agents-blocked` and `chat-questions` shape `busy` (a plain Claude chat with a printed round of two questions, one with options and one yes or no, and a turn running).
- Check: on `busy`, answer both questions: Submit stays off. End the turn: Submit turns on with the picks kept. On `agents-blocked`, a permission card's Submit turns on after a pick, and so does the Queue agent's ticket ask's.
- Tests: the session column's vitest case where a ticket ask's Submit stays on while the session is working, and the case where its answer is refused with `agent-not-ready`: the page stays in Questions with the same card and picks, and shows the server's message followed by "Approve the agent's prompt first, then send again."
- Looks: the implementation tickets compare the Mock state `busy-phone`. The verify step does not repeat this, as the Person chose.

Keyboard open (stories 20 to 21)

- Surfaces: the web Agents page at 390px and 768px, with the keyboard faked by lowering the visual viewport and focus in a note box. `chat-questions` shape `round` is a plain Claude chat with a printed round of two questions and a background task running. Shape `busy` is the same round with a turn running.
- Check: on `round` at 390px the header and the Working card are hidden and the switch shows. At 768px the header is hidden and the Working card and the switch show. On `busy` at 390px Submit is off and the Working card shows above the sheet. End the turn: Submit turns on and the Working card hides.
- Looks: the implementation tickets compare the Mock states `keyboard-phone`, `keyboard-tablet` and `busy-keyboard-phone`. The verify step does not repeat this, as the Person chose.

Escape (stories 22, 23, 38)

- Surfaces: the web Agents page and the Design page at 1280px. The Agents page uses `chat-questions` shape `busy` (a plain Claude chat with a printed round of two questions and a turn running). The Design page uses scenario `design` (press "Start design session", and the first round opens in Questions).
- Check: on the Agents page pick Chat and press Escape with focus on the page: the Interrupt confirm opens.
- Tests: the session column's vitest case where Escape in Chat with an open card opens the Interrupt confirm.
- Check: with focus on the page, press Escape in Questions: the view stays and no Interrupt confirm opens. Press Escape in a note box: focus leaves the box and the view stays. On the Design page, answer nothing, press Escape: still Questions.

Focus (stories 39, 40, 42, 43)

- Surfaces: the web Agents page at 1280px, `chat-questions` shape `round` (a plain Claude chat with a printed round of two questions and a background task running) and `option-preview` shape `all` (a chat that holds a dialog question from the start).
- Check: on `round`, focus the chat's row in the sidebar and press Enter: the page shows Questions and the first answer has focus. Pick Chat, open another chat, then press Enter on this chat's row again: it shows Chat and the composer's prompt box has focus.
- Check: on `option-preview`, answer the held question, click in the empty composer, then open a new card with `fixture.controlClaude` for the chat's conversation, action `askquestion`: the page shows Questions and the first answer has focus.
- Tests: the session column's vitest cases where a card arrives while the composer has focus and text (the page stays in Chat with the switch), arrives while the empty composer has focus (Questions, first answer focused), where a focus request lands on a chat with a pick of Chat (the composer's prompt box is focused), where it lands on a Queue agent with a locked composer (the first answer in Questions, nothing in Chat), and where a focus request lands before the chat is read. Also the case where a card arrives while the Interrupt confirm is open: the page stays in Chat with the switch and the confirm, and closing the confirm does not move the view.

Waiting animation (story 41)

- Surfaces: the web Agents page at 390px and 1280px.
- Tests: the session column's vitest cases where a card that arrives while the composer has focus and text marks the Questions segment as waiting, the mark goes once Questions shows and stays gone back in Chat, and a card that opens in Questions never has it.
- Check: on scenario `option-preview` shape `all`, which holds a question from the start, answer that question (the page goes to Chat), type text in the composer and leave the cursor there, then open a new card with `fixture.controlClaude` for the chat's conversation, action `askquestion`: the page stays in Chat and an amber light circles the Questions tab's border. Pick Questions, then Chat: the tab has its plain look. With reduced motion emulated, an unseen card's tab shows the amber border and it does not move.
- Looks: the implementation tickets compare the Mock states `waiting-desktop` and `waiting-phone`. The verify step does not repeat this, as the Person chose.

Trust dialog (story 24)

- Surfaces: the web Agents page, a new chat on the Claude folder trust dialog, and `chat-questions` shape `starting` (a chat whose first prompt gx still holds, with no card).
- Flows: 75 (a new chat on the Claude folder trust dialog).
- Check: the trust card shows in Questions with the switch. Chat shows "Starting the agent. Your first prompt is sent as soon as it is ready." After the answer, gx sends the first prompt once.
- Looks: the implementation tickets compare the Mock state `starting-phone`. The verify step does not repeat this, as the Person chose.

Following through layout changes (stories 25 to 28)

- Surfaces: the Agents page, the Design page, the subagent page and the Restart dialog's build output.
- Tests: the hook's vitest file with the three cases "the box grows and a message lands before the scroll event", "a scroll event finds the box at its old size with a gap" and "the box returns to its old size after the browser moved the scroll position".
- Manual WebKit probe, once after the change: start scenario `bg-progress`, open a WebKit browser with `playwright-cli open --browser=webkit <chat URL>`, and open the session on the Agents page and then on the Design page. On each page run `playwright-cli eval "$(cat "$(gx tickets root)/chat-question-tab/probe-follow.js")"` (resolve `gx tickets root` before sourcing the fixture env). It runs 220 pairs and 120 random mixes of Working card changes, appends and removals, and counts each time the gap to the bottom is over 2px. Expected: `"failed":0` for both. Before the fix the Agents page gave 4 failed pairs and 1 failed mix.
- Flows: 224 on scenario `dev-build`.
- Check: on scenario `subagents`, append to the running subagent's file: the newest line stays in view on its page. Then narrow the window until a header row wraps, and append again: the newest line is still in view. In the Restart dialog on `dev-build`, start a build, press "Show output" and append build output: the newest line stays in view.

Stopping and starting again (stories 29 to 36)

- Surfaces: every chat that uses the hook.
- Tests: the hook's vitest file, one case for each input in stories 29 to 32 (wheel, each of the four keys, scroll bar held, finger down with the finger moving either way), for the small scroll up that stays, for each of the two ways to follow again, for a size change that lands between an upward wheel and its scroll (following stays off), and for each input that must not stop following.
- Manual, on scenario `bg-progress` in WebKit: click in the chat, press PageUp: the view stays up. Scroll back to the bottom with the wheel: following resumes. Scroll up 40px with ArrowUp: it stays up.

Build output (story 37)

- Surfaces: the Restart dialog on scenario `dev-build`.
- Flows: 224, which scrolls the output up and down with the wheel.
- Tests: the build output test that holds the shown lines while the reader is scrolled up, plus a case where a size change at the very bottom resumes the updates.
- Check: Tab reaches the build output box.

**Mock states**

- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `round-desktop`, 1000px, `chat-questions` shape `round`: session-header, switch, working-card, sheet, title, note, actions.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `round-phone`, 390px, `chat-questions` shape `round`: session-header, switch, working-card, sheet, title, note, actions.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `preview-desktop`, 1000px, `option-preview` shape `all`: session-header, switch, sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `preview-phone`, 390px, `option-preview` shape `all`: session-header, switch, sheet, title, options, pane, note, chat, actions.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `permission-phone`, 390px, `permission` (the Queue agent's chat): session-header, switch, sheet, title, actions.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `notice-phone`, 390px, `chat-questions` shape `notice`: session-header, switch, working-card, sheet, title, note, actions, notices.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `busy-phone`, 390px, `chat-questions` shape `busy`: session-header, switch, working-card, working-line, sheet, title, note, actions.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `keyboard-phone`, 390px, `chat-questions` shape `round` with the keyboard faked: switch, sheet, title, note, actions.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `keyboard-tablet`, 768px, `chat-questions` shape `round` with the keyboard faked: switch, working-card, sheet, title, note, actions.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `chat-desktop`, 1000px, `chat-questions` shape `round` with Chat picked: session-header, switch, chat-text, working-card, composer.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `chat-phone`, 390px, `chat-questions` shape `round` with Chat picked: session-header, switch, chat-text, working-card, composer.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `starting-phone`, 390px, `chat-questions` shape `starting`: session-header, chat-text, starting, composer.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `waiting-desktop`, 1000px, `option-preview` shape `all` with the held question answered, text in the focused composer, then a new card from `fixture.controlClaude` `askquestion`: session-header, switch, waiting-tab, chat-text, composer.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `waiting-phone`, 390px, `option-preview` shape `all` with the held question answered, text in the focused composer, then a new card from `fixture.controlClaude` `askquestion`: session-header, switch, waiting-tab, chat-text, composer.
- `$(gx tickets root)/chat-question-tab/mocks/10-waiting-tab-and-busy-keyboard-mock.html`, `busy-keyboard-phone`, 390px, `chat-questions` shape `busy` with the keyboard faked: switch, working-card, working-line, sheet, title, note, actions.

## Out of Scope

- A key that switches between Questions and Chat. It may come later.
- A Status view on the Agents page.
- Any change to the Design page other than the Escape handler and the shared scroll fix. Its switch, count and layout stay, with no waiting animation.
- The ticket page and the ticket answer page. The ticket ask card in a chat is in scope.
- Server changes to which cards exist or how answers are sent.
- A Playwright flow for the scroll bug.
- Keeping the chat's scroll position across a view switch.

## Further Notes

- The "Starting the agent" line was placed in Chat on the belief that no card is open then. The folder trust dialog is such a card, and the same placement applies.
- The scroll rules rest on probes the Person ran on a Mac (Safari and Chrome send `pointerdown` to the scroll box on a scroll bar drag) and on an iPhone (touch events arrive for the whole drag).
