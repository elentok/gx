# Change a presentation by chat

## Problem Statement

I can ask an Agent for a presentation and view it in gx web. To change it, I go to the chat on
another page, say which slide I mean, then go back and reload the presentation to see the result. On a
phone this is slow and I lose my place.

## Solution

The presentation page shows the Presentation chat beside the slides. A message I send from that page
tells the Agent which slide I am looking at. When the Agent saves, the slides update on screen with no
reload, and I stay on my slide. On a phone, tabs switch between the slides and the chat. When no chat
is left, a "Chat" button opens a draft, and my first message starts a new chat about the presentation.

This also tests the Initiative's assumption A2: a person can ask for a change in a chat and see the
right slide update without reloading the page.

## User Stories

1. As a person reading a presentation, I want the chat that last changed it shown beside the slides, so
   that I can ask for a change without leaving the page.
2. As a person on a desktop, I want to hide the chat and bring it back, so that the slides can take the
   whole page.
3. As a person with a presentation that has no chat, I want a "Chat" button that opens a draft, so that
   no Agent starts until I send a message.
4. As a person with a draft open, I want my first message to start a chat about this presentation on the
   same page, so that I do not fill in a form.
5. As a person asking for a change, I want the Agent to know which slide I am looking at, so that I can
   say "this slide".
6. As a person reading the chat, I want each message I sent from the presentation page to show its slide,
   so that I know what "this slide" meant.
7. As a person watching, I want the slides to update when the Agent saves, with no reload and without
   moving me to another slide, so that I see the change where I am.
8. As a person watching, I want a button that takes me to another slide that changed, so that I do not
   miss a change elsewhere.
9. As a person presenting in full screen, I want only the slide on screen, so that the audience sees no
   chat or notice.
10. As a person on a phone or an upright tablet, I want "Slides", "Chat" and "Questions" tabs, so that
    each part gets the whole screen.
11. As a person whose presentation chat has ended or crashed, I want to restore it or start a new one
    from the page, so that I can keep changing the presentation.
12. As a person who removes the presentation chat, I want to stay on the presentation page, so that I do
    not lose my place.
13. As a person working in the chat beside the slides, I want its questions, working state, menu and
    links to work as on the Agents page, so that I never have to go elsewhere to answer the Agent.
14. As a person using the keyboard, I want my keys to act only on the part I am in, so that typing in
    the chat never moves the slides.
15. As a person whose Agent saved a broken presentation, I want to see why and keep the chat, so that I
    can ask the Agent to fix it.

## Implementation Decisions

### Which chat is the Presentation chat

- gx saves on each chat which presentations it changed, and when: a map from the presentation's address
  to the time of the last change, in the chat's own saved record. There is no new file and nothing in
  the docs repo. Removing the chat removes the record.
- `gx presentations create`, `save` and `add-image` send the address and the chat id (from
  `GX_AGENT_SESSION`) with the call that reports a change. A call with no body still works, for an older
  `gx` and for `gx server presentations changed`.
- Only a plain chat counts: a chat tied to no flow, ticket or fix target. A write by a Design session, a
  Fix agent, a Queue agent or an agent gx did not start changes nothing. An unknown or refused id is
  ignored and the call still succeeds. A subagent of a chat counts as the chat. The rule applies when
  the record is written and when it is read, so a chat promoted to a Design stops counting.
- A failed commit of the docs repo does not stop the record. A write while no server runs is not
  remembered.
- Every agent launch drops an inherited `GX_AGENT_SESSION`, next to the other session ids it already
  drops. The holder adds the chat's own id after that.
- The presentation's show response returns the id of the plain chat with the newest time for its
  address, or none. It returns it also when the presentation cannot be shown.

### Which chat the page shows

- The page keeps the chat from the first answer of the server (not from the page cache) until the page
  is opened again. A save by another chat does not replace it.
- When the kept chat is removed, on this page or anywhere else, the page asks again and shows the chat
  that changed the presentation before it, else the open draft.
- A page with no chat shows a new one when a save brings it, unless the draft holds typed text.
- A presentation made before this feature has no record, so it shows the "Chat" button.

### Layout

The stored mock of this Design holds the look (see **Mock states**).

- **Desktop (992px and wider).** With a chat, running or ended, a chat column of 420px with a hairline on
  its left is open when the page opens. The title and slides take the rest. A "Hide chat" button in the
  chat's header closes it, and a "Chat" button in the page header brings it back. Hiding lasts until the
  person leaves the page.
- **No chat.** The chat is closed. The "Chat" button in the page header opens the draft.
- **Phone and upright tablet.** With a chat: "Slides" and "Chat" tabs, plus "Questions" while a question
  waits, with the chat's menu beside them. The page starts on "Slides". The slide buttons stay under the
  slide. With no chat: the slide and the "Chat" button; after the button, the two tabs with the draft.
  A tablet held sideways is a desktop.
- On a phone and an upright tablet the slides are in the page only while the "Slides" tab shows, as the
  views of today's tab switch are. Opening the tab draws the current slide and fits it. A new version
  that arrives on another tab is kept, and is fitted when "Slides" opens. A drawn slide is never hidden
  with `display: none`, so the slide fit does not change.
- A change of width never loses typed text.
- With the phone or tablet keyboard open, the "Chat" and "Questions" tabs hide the page header, as the
  Agents and Design pages do.

### The chat beside the slides

- It is the same chat component as on the Agents page, with a condensed mode. There is no second chat
  component. The body of the Agents page's chat view becomes a shared part that both pages use: sending,
  echoes, the message box lock, questions, progress and notices.
- **Condensed header.** Status, name, links, the menu and the hide button. No Design link and no
  Progress button. In tabs there is no header row: the menu sits beside the tabs.
- **One owner of tabs.** In the tab layout the shared part draws the one switch, including "Slides", and
  the message list draws none of its own. In the desktop column, an open question card shows its
  "Questions" and "Chat" switch as on the Agents page.
- **Message box.** The existing one.
- **Progress list.** The narrow-screen line above the message box, which opens a sheet, at every width.
- **Loading.** A spinner in the open column.
- **Read marks.** While the chat is on screen, the page reports it to the server as the chat the person
  is looking at, as the Agents page does. A hidden column or the "Slides" tab does not.
- **Questions.** A card that arrives while the "Slides" tab shows does not switch tabs. The "Questions"
  tab lights and stays unseen until it is opened.
- **Menu.** The same menu as on the Agents page. "Remove" stays on the page. "Show diff" and "Promote to
  Design" go where they go today, and Back returns.
- **Subagent links** open the subagent's Agents page, and its back link returns to the presentation
  address with the same slide.

### The draft

- On desktop the column holds a "New chat" title, the hide button, the text "Say what to change. Your
  first message starts a chat about this presentation." and the message box.
- The message box is the running chat's box with text and command completion only: no images, model
  picker, history or footer.
- Send is off while the box is empty, while the start runs and while gx is offline (with the reason line
  the running chat uses). It is also off while the project's Default harness is Claude and Claude is
  logged out or its keychain is locked, with the same note and fix button that the other new-chat places
  use, above the box (`useProjectClaudeGate`). A project whose Default harness is Codex can send then,
  once gx has read the default harnesses. Until then, and when that read fails, the project counts as
  Claude, as in the other new-chat places.
- Enter sends on desktop. A phone has no key send.
- Typed text stays when the draft is hidden, until the person leaves the page.
- A start that fails shows the server's reason in the box, as a refused send does, and the text stays.
  This covers a project with no repo folder.

### Starting the new chat

- The chat starts in the presentation's project, in its trunk worktree (`main` or `master`) or else the
  project root, with the project's Default harness and the worker tier, and in the current workspace.
  These are the New chat form's defaults.
- The create request gets two optional fields: the presentation's address and the slide. The server
  saves the record with the new chat at its start, before the first save.
- The first prompt is the person's text, plus the slide block unless the text starts with `/`.

### The slide an Agent is told about

- The send request (also "Send next") and the create request take an optional slide: presentation
  address, slide number, slide `id` and slide title.
- The server types the person's text, one blank line, and this block. The form comes from a probe with
  real Claude and Codex chats:

```
<gx-presentation-context>
The Person is looking at this slide.
Presentation: <project>:<name>
Slide number: <n>
Slide id: <id>
Slide title: <title>
</gx-presentation-context>
```

- A queued (Next) prompt stores a slide for each send in it. When gx types it, also with a box send that
  takes it along, each send is followed by its own block, and the sends are one blank line apart. A send
  with no slide gets no block.
- A slide with no title has no "Slide title:" line. A title is put on one line.
- The slide is the one on screen at send. On a phone it is the slide last shown in the "Slides" tab. It
  cannot be removed.
- No block and no label for: a message that starts with `/`; an answer to a question card; a message sent
  from the Agents page; text typed in the chat's terminal; a presentation with no slides or one that
  cannot be shown.

### What the person sees of the slide

- Both transcript readers (Claude and Codex) take every complete block out of a message, leave the rest
  of the text one blank line apart, and give the chat the list of slides as its own field. The Codex
  reader does this before it checks for a command.
- The chat shows a small "Slide 3" label on the sent message, also on the Agents page. The message box
  shows no label.
- The text that matches a sent message to the transcript has no block, so no message shows twice. The
  echo of a send from the page carries its label from the start.
- A queued message keeps the slide of each send in it, also when it holds only one. A joined message
  shows one label line naming each different slide once: "Slide 2 · Slide 3". "Edit" puts the text back
  in the box, so it takes the slide on screen at the next send. "Send now" keeps the stored slides.
- The delivery card and the first-prompt card never show a block. Where a card's reason quotes the
  sent text, it quotes it without the blocks, and "Copy" copies the text without them. "Retry" and
  "Resend", where a card has them, type the blocks again.
- Sent message history keeps the person's words only.

### Updating the slides

- A new presentation event goes out on the stream each page already has, with the presentation's address.
  The changed route saves the chat's record, then publishes the event, then commits. So a page that
  fetches on the event reads the new chat, and a failed commit stops neither step. A call with no
  address publishes an event with no address, and every open presentation page fetches again.
- The page listens only to that event (its own address, or none), to `resync` and to a reopened stream.
  It fetches at once, with no debounce that a busy chat can push back. There is no polling.
- The Presentations list needs no change.

### What the view does with a new version

- The view follows the current slide by its `id` and rewrites `?n=`. A deleted current slide gives the
  slide now in its place, or the last one.
- A slide counts as changed when its own content differs or it is new. A moved or deleted slide does not
  count.
- "Slide 4 changed →" sits under the slide buttons. It names the first changed slide not seen. Seeing the
  slide, by the button or by paging, removes it, and the button then names the next one. Changes from
  several saves add up. A reload forgets them.
- In full screen the slide updates and the button is hidden. It shows after leaving full screen.
- On a phone the button is in the "Slides" tab.
- A slide is seen only while it is on screen, so a slide on a tab that does not show keeps its "changed"
  mark.
- A new version that cannot be shown: today's "This presentation cannot be shown" message, its reason and
  its "Back to Presentations" link take the slide area. The page header and the chat stay. Full screen
  ends. A later good save shows the slides again. A fetch that fails keeps the last slides.

### Ended, crashed and removed chats

- **Ended.** The log stays. The "Session ended" box above the message box holds "Restore" and "New chat"
  side by side, and nothing shows under the message box. When the chat cannot be restored, "New chat"
  shows alone. The message box stays off with its usual reason.
- **Crashed.** The box is as on the Agents page, with no "New chat". "Restart" opens the draft on the same
  page instead of leaving it.
- **"New chat"** opens the draft.
- **Remove** asks as today, then shows the previous chat or else the open draft.
- "Restart" on the Agents page works as today.

### Keys and focus

- With focus anywhere in the chat column, `h`, `l` and the arrows do not change the slide. They also do
  nothing while a tab other than "Slides" shows.
- Escape, first match: an open menu, popover, sheet, dialog or completion list closes; the Questions view
  keeps it, as today; in full screen it leaves full screen and nothing else; on desktop with the chat on
  screen and a working Agent it asks to stop, as on the Agents page. In the draft it does nothing more.
- A hidden chat takes no keys.
- Opening the page moves no focus.
- "Chat" and "New chat" focus the message box. "Hide chat" focuses the "Chat" button. After "Remove" or
  "Restart", focus goes to the message box that then shows. Focus never goes into a hidden part.
- When a chat replaces a draft whose box has focus (after its own send, or after a save), focus goes to
  that chat's message box.
- When the "changed" button goes away while it has focus, focus moves to "Next slide", or to "Previous
  slide" when "Next slide" is off.
- When the focused control goes away with the slides, because the new version cannot be shown, focus
  goes to the "Back to Presentations" link. This covers a full screen that ends for that reason.

## Testing Decisions

A good test drives a public surface and checks what a person or a caller sees. It does not check inner
state.

- **Server routes (Go).** The changed route, the show route, create and send. Reason: the record, the
  plain chat rule, the event and the block all show there. Prior art: the presentation list and session
  route tests.
- **Transcript readers (Go).** Claude and Codex text in, message and slide out. Reason: this is the only
  place the block is hidden. Prior art: the existing chat reader tests.
- **Launch environment (Go).** The launch env function, for the dropped id.
- **Page (vitest).** The presentation page with a fake fetch and a fake connection. Reason: tabs, focus,
  keys, the changed button and chat choice need no real browser. Prior art: the presentation page and
  Agents page tests.
- **One Playwright flow.** Reason: a real CLI save reaching an open page, and the slide fit and widths,
  need a real server and browser.
- **Fixture.** One new scenario, `presentations-chat`: the presentations scenario with a fake chat that
  has a record for "How gx builds an epic", its transcript with two labelled messages, and at least one
  other presentation with no chat.

## New e2e flows

New e2e flows: 1

- **Presentation chat journey** (scenario `presentations-chat`, at 1280 and 390 px). Send from slide 3
  and see the "Slide 3" label; `gx presentations save` from the shell updates the open slide with no
  reload and offers the changed slide; hide and show the chat; keys in the chat leave the slide alone. At
  390 px: the tabs; a save while "Chat" shows is fitted when "Slides" opens; on a presentation with no
  chat, the draft's first message starts a chat on the page.
  Vitest and Go tests cannot cover it, because it needs a real save reaching a real page, and real widths.

## Verification

Chat beside the slides (stories 1)
- Flows: flow 230 (slides of the `presentations` scenario still page as before), and the new
  "Presentation chat journey".
- CLI: in scenario `presentations-chat`, `gx presentations list` prints the addresses; open "How gx builds
  an epic" in the web and see the chat column with the chat's messages. A `gx presentations save` run
  outside any chat (no `GX_AGENT_SESSION`) leaves that chat in place after a reload.
- New scenarios: `presentations-chat`.

Hide and show the chat (stories 2)
- Web, 1280 px, scenario `presentations-chat`: "Hide chat" gives the slides the whole page and focuses the
  "Chat" button; "Chat" brings the column back with the typed text; a reload opens it again.
- Flow: the new "Presentation chat journey".
- New scenarios: `presentations-chat`.

Draft and new chat (stories 3 to 4)
- Web, 1280 and 390 px, scenario `presentations-chat`, a presentation with no chat: the chat is closed;
  "Chat" opens the draft with its text; the Agents list gains no chat until a message is sent; after Send
  the same page shows the new chat, and a reload shows it again.
- CLI: `gx agents list` shows one more chat, in the presentation's project.
- Page (vitest): with Claude logged out and the default harnesses read, Send is off for a project on
  Claude and on for a project on Codex. While that read is unfinished, and after it fails, Send is off
  for the Codex project too. After a send from a focused draft, focus is in the new chat's message box.
- Flow: the new "Presentation chat journey".
- New scenarios: `presentations-chat`.

The current slide (stories 5 to 6)
- Web, scenario `presentations-chat`: on slide 3 send "Make this shorter". The message box shows no label,
  the sent message shows "Slide 3" once and no block text. A message that starts with `/` shows no label.
  Send next twice from two slides while the chat works and see "Slide 2 · Slide 3".
- CLI: `gx agents chat` for that chat shows the person's words without the block.
- Server: the fake chat's transcript holds the text, one blank line and the block. For the joined
  message it holds each send followed by its own block.
- Readers (Go): a message with two blocks gives the two sends one blank line apart and both slides.
- Flow: the new "Presentation chat journey".
- New scenarios: `presentations-chat`, which must be able to keep its chat working.

Live update (stories 7 to 8)
- Web, scenario `presentations-chat`, on slide 3: change slide 3 and slide 4 with
  `gx presentations show <address>` then `gx presentations save <address> <file> --base <revision>`. The
  slide on screen updates with no reload, `?n=3` stays, and "Slide 4 changed →" shows; pressing it goes to
  slide 4 and the button goes away. Add a slide before the current one: the same slide stays and `?n=`
  grows by one.
- CLI: `gx server presentations changed` exits 0.
- Server (Go): the chat's record is saved before the event is published, also when the commit fails.
- Flow: the new "Presentation chat journey".
- New scenarios: `presentations-chat`.

Full screen (stories 9)
- Web, 1280 px, scenario `presentations-chat`: enter full screen, save a change to the shown slide and to
  another one. The slide updates, and no chat or "changed" button shows. Escape leaves full screen with no
  stop question, and the button then shows.
- Flow: flow 230 covers leaving full screen with Escape.
- New scenarios: `presentations-chat`, which must be able to keep its chat working.

Tabs on a phone (stories 10)
- Web, 390 and 744 px, scenario `presentations-chat`: "Slides" and "Chat" tabs with the menu beside them;
  the page starts on "Slides"; a question card adds "Questions" without switching tabs; only one row of
  tabs shows. At 992 px and wider the chat is a column.
- Web, 390 px, scenario `presentations-chat`: with "Chat" showing, `gx presentations save` a much longer
  version of the current slide, then open "Slides". The new text shows and fits inside the slide.
- Flow: the new "Presentation chat journey".
- New scenarios: `presentations-chat`, which must be able to open a question card.

Ended and crashed chat (stories 11)
- Web, scenario `presentations-chat`: end the chat and see "Restore" and "New chat" in the "Session ended"
  box; "Restore" brings the chat back; "New chat" opens the draft with focus in the box. Crash the chat
  and see no "New chat", and "Restart" opens the draft on the same address.
- New scenarios: `presentations-chat`, which must be able to end and crash its chat.

Remove the chat (stories 12)
- Web, scenario `presentations-chat`: "Remove" in the chat's menu, confirm. The page address stays and the
  open draft shows. `gx agents list` no longer has the chat.
- New scenarios: `presentations-chat`.

Chat parts in the column (stories 13)
- Web, 1280 px, scenario `presentations-chat`: answer a question card in the column; Escape with a working
  Agent asks to stop it; the menu and the links open; "Progress" opens from the line above the message box
  when the chat has a step list; a subagent's back link returns to the presentation on the same slide.
- New scenarios: `presentations-chat`, which must be able to keep its chat working, open a question card,
  publish a step list and start a subagent.

Keys (stories 14)
- Web, 1280 px, scenario `presentations-chat`: with focus in the message box and on a button in the chat
  column, `h`, `l` and the arrows leave the counter alone; with focus on the slide buttons they page; with
  the chat hidden and a working Agent, Escape does nothing.
- Flow: flow 230 (page keys), and the new "Presentation chat journey".
- New scenarios: `presentations-chat`, which must be able to keep its chat working.

Broken presentation (stories 15)
- Web, scenario `presentations-chat`: with the page open, write a `slides.json` that cannot be shown into
  the fixture's docs folder and run `gx server presentations changed`. The message and reason take the
  slide area, the chat stays and still takes a message. Write a good version, run the command again, and
  the slides return.
- Page (vitest): with focus on a slide button, also in full screen, a version that cannot be shown moves
  focus to "Back to Presentations".
- New scenarios: `presentations-chat`.

**Mock states**

- `chat`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls chat-column chat-text chat-text-2 composer prompt-box session-header expand-button,
  open "How gx builds an epic" and go to slide 3.
- `chat-hidden`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls,
  from `chat`, click "Hide chat".
- `no-chat`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls,
  open a presentation with no chat; the fixture must have one.
- `no-chat-draft`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls chat-column new-chat,
  from `no-chat`, click "Chat".
- `working`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls chat-column chat-text chat-text-2 working-card header working-line composer prompt-box session-header expand-button send-next,
  send a message; the fixture must keep the chat working.
- `question`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls chat-column switch sheet title answers note actions,
  the fixture must open a question card in the chat; then open the "Questions" switch.
- `slide-changed`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls changed-slide chat-column chat-text chat-text-2 composer prompt-box session-header expand-button,
  on slide 3, save a change to slide 4 with `gx presentations save`.
- `ended`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls chat-column chat-text chat-text-2 notices composer prompt-box session-header expand-button,
  the fixture must end the chat.
- `loading`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header controls chat-column,
  open the page while the chat read is held.
- `cannot-show`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 1280, presentations-chat, sidebar scratch-button nav-buttons row-demo-claude-code tray presentation-header chat-column chat-text chat-text-2 composer prompt-box session-header expand-button,
  make the presentation's `slides.json` one that cannot be shown and run `gx server presentations changed`.
- `phone-slides`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 390, presentations-chat, presentation-header controls changed-slide,
  on the "Slides" tab at slide 3, save a change to slide 4 with `gx presentations save`.
- `phone-chat`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 390, presentations-chat, presentation-header chat-text chat-text-2 composer prompt-box session-header expand-button,
  tap the "Chat" tab.
- `phone-question`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 390, presentations-chat, presentation-header sheet title answers note actions,
  the fixture must open a question card; then tap the "Questions" tab.
- `phone-no-chat`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 390, presentations-chat, presentation-header controls,
  open a presentation with no chat.
- `phone-no-chat-draft`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 390, presentations-chat, presentation-header new-chat,
  from `phone-no-chat`, tap "Chat".
- `tablet-upright`, /Users/david/.local/share/gx/tickets/gx/presentations-change-by-chat/mocks/06-the-look-of-the-chat-beside-the-slides-3.html, 744, presentations-chat, presentation-header controls,
  open the presentation with a chat; the "Slides" tab shows.

## Out of Scope

- Editing text, reordering and deleting slides by hand: the Initiative's Change by hand Milestone.
- A button that starts a chat for a new presentation: the Initiative's New presentation button
  Milestone. The new chat here is only about a presentation that exists.
- Adapting content to its readers: the Initiative's Audience targeting Milestone.
- Export as one HTML file: the Initiative's Share Milestone.
- Animations: the Initiative's Animations Milestone.

### Left out

- Extra: undo of a change in the web. The person asks the Agent to change it back.
- Extra: a `gx-presentation` skill rule to reply without the page link beside the slides.
- Extra: picking another chat to show beside the slides.
- Extra: the slide on an answer to a question card. The person can name the slide in the answer's note.
- Extra: removing the slide label from a message.
- Extra: images, a model, a folder or an agent choice in the draft.
- Extra: a waiting mark on the "Chat" button of a hidden column, and a changed mark on the "Slides" tab.
- Extra: the Agents page's chat shortcuts and command palette actions on the presentation page.
- Rare: a person's own Codex shell environment policy drops the chat id, so a Codex save is not recorded.
- Rare: conversation titles, exports and the chat's terminal can show the slide block.
- Rare: a first message that starts with `/` is not told about the presentation.
- Rare: after "New chat", the way back to the ended chat is to open the page again.
- Rare: a presentation deleted while its page is open shows "This presentation does not exist.", with no
  chat.
- Rare: a slide title that holds the block's closing tag can confuse the readers.
- Rare: text typed in the draft is lost when the person leaves the page.
- Rare: the mock's reason for a broken slide is sample text; the page shows gx's real reason.
- Rare: a headless agent started from a chat does not inherit the chat id, so `gx agent model` there
  falls back to `GX_AGENT`, then Claude.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| Does a chat promoted to a Design still count? | No: the plain chat rule also applies on read. | gx drives a Design session and locks its box. |
| Which chat does an open page keep? | The one from the server's first answer; it asks again only when that chat is gone. | The message box never changes under typing, and a cached page may be old. |
| Does a card switch the phone to "Questions"? | No. The tab lights and stays unseen. | The person may be reading a slide. |
| Which tab opens first? | "Slides". | The person opened a presentation. |
| Does the chat beside the slides count as read? | Yes, while it is on screen. | Same as the Agents page; no notice for what the person sees. |
| Menu entries that leave the page | "Show diff" and "Promote to Design" work as today. | One chat menu; Back returns. |
| Where does a subagent's back link go? | To the presentation address with the slide. | The person came from there. |
| Does a hidden chat take keys? | No. | A stop question for a chat you cannot see is a surprise. |
| Escape in full screen with a working Agent | Leaves full screen only. | The chat is not on screen. |
| Focus moves | As in "Keys and focus". | Focus never sits in a hidden or removed part. |
| What does the draft box hold? | Text and command completion; offline and Claude-login reasons from today's parts. | The same box as a running chat, with no chat behind it. |
| Where is the Claude login note in the draft? | Above the box, in the box card's existing slot. | No new layout. |
| Does a Codex `$` command get the block? | Yes; only `/` messages do not. | The block is extra context there, and the readers still see the command. |
| A slide with no title, or a title with line breaks | No title line; one line. | The block stays readable and the readers can find it. |
| Delivery and first-prompt cards | Their reason and "Copy" leave out the block; "Retry" and "Resend" type it. | The person sees only their words. |
| New e2e flows | 1, at two widths, on the new scenario. | No existing flow runs on a scenario with a chat and presentations. |
| Test seams | Server routes, transcript readers, launch env, page tests, one flow. | They are the highest existing seams. |
