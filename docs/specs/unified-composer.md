# Unified composer

## Problem Statement

The composer, the working card and the actions around them look and behave differently on every
screen that talks to an agent. Phone Chat puts Interrupt inside the working card, the Design page
keeps it beside Send next, and both draft pages use their own footer. The model name is small and
hidden under the text, cost and context use are split across places, and an unsent image is a row of
thumbnails with a separate counter. The image viewer cannot zoom or pan, so a screenshot with small
text cannot be read. On an iPhone, buttons sit close to the rounded corners and the bottom area takes
too much room. A person has to relearn where Stop, Send, History and the model are on every screen.

## Solution

One composer, one working card and one image viewer, used by every web conversation entry point: Chat,
Design, both drafts, the New chat sheet, Fix chats and locked sessions.

- The composer is one card with a header band (model, context, cost, expand, menu), a full-width note
  and a bottom row (attach or one thumbnail with a count badge on the left, the Send slot on the right).
- The working card is one line (task, time, a labelled Stop pill, a chevron) that expands into a list
  of running and failed tasks.
- A stack above the composer holds, top to bottom: banner, Auto-advance countdown, queued strip,
  working card, composer.
- Images open in one full-screen viewer with fit, 100%, pinch, pan and a thumbnail strip. The same
  viewer shows read-only images (queued, sent, map).
- The model button opens one switcher popover on Chat and Design. On drafts, the model and effort
  buttons open a launch picker with an editable harness.
- Every capability that exists today stays. Some move into a menu. Only the permitted differences
  below remain between screens.

The approved mocks are the visual reference: `08-shared-layout.html` (composer and working card),
`03-image-review.html` (images) and `07-state-changes.html` (every state change). Their paths are in
the Mock states list at the end of Verification.

## User Stories

Header band

1. As a person using a chat or Design, I want the model name first in the composer header in a short
   form (Sonnet, Opus, Astra), so that I see at once what the conversation costs per token.
2. As a person using a chat, I want the harness name dimmed and secondary, so that the model, which
   decides the price, stands out.
3. As a person using a chat, I want the context size shown as a ring with a token count (for example
   128K) and never as a percentage, so that I can judge how full the conversation is.
4. As a person using a chat, I want the estimated cost in the header, coloured regular, orange or red
   by how much it is, so that an expensive conversation stands out.
5. As a person using a chat, I want cost and context to each open their own popover with their
   details, so that I can look at one without the other.
6. As a person using a chat, I want the header buttons to be 32 px tall with space around them, so
   that hovering one does not light up the whole band.
7. As a person using a chat with no usage reading yet, I want the header to show only the model, so
   that nothing looks broken or empty.
8. As a person with a long model name on a 320 px phone, I want the name cut with an ellipsis while
   cost and context stay whole, so that the numbers that matter are never hidden.
9. As a person using a chat, I want the expand icon and the menu button at the right edge of the
   header, so that they are always in the same place.
10. As a person using a chat, I want the menu to hold History (where the session offers it), and on a
    Design page also Auto-advance and Auto-queue, and Remove draft on a draft, with the two switches
    right-aligned and all rows aligned to the same left edge, so that rarely used actions stay out of
    the way but remain reachable.
11. As a person using a chat, I want every menu and popover to carry a triangle pointing at its
    button, so that I know what opened it.
12. As a person using a screen reader or a test, I want the composer menu to have a name different
    from the page header's "More actions", so that the two buttons can be told apart.

Composer body and bottom row

13. As a person, I want Chat and Design to use the same composer card, so that I learn it once.
14. As a person, I want a focused composer to show a rounded ring on the whole card and never a square
    outline on the text box, so that focus looks tidy.
15. As a person, I want the note to span the full card width with 12 px side padding, so that I have
    room to write.
16. As a person on a phone, I want the attach button on the left of the bottom row as a padded 44 px
    button, so that it is easy to tap.
17. As a person with images attached, I want that button to become one 44 px thumbnail with a count
    badge, so that attachments take one slot instead of a row.
18. As a person, I want the bottom row spaced 14 px above and 10 px on the sides and below in every
    state, drafts and the expanded editor included, so that the card looks the same everywhere.
19. As a person, I want Send as a 44 px rounded square (12 px radius, never a circle) at the right of
    the bottom row, so that I always find it in the same place.
20. As a person, I want actions that are not "send this message" (Start design, Start chat, Continue,
    Send answers) to be labelled pills with the same radius in the same slot, so that I can tell
    sending from starting.
21. As a person while the agent works, I want Send to stay in the card and queue my message as Send
    next, so that I can keep typing without waiting.
22. As a person on a Design page, I want the idle composer to be a condensed "Add a note" row with
    Send, which opens when I tap it and closes again when it is empty, has no image and loses focus,
    so that the page keeps its room for the conversation.
23. As a person on a Design page, I want attach to appear only once the note is open, so that the
    collapsed row stays simple.
24. As a person on a Design page, I want the Continue pill when the next step is available and no note
    or round is waiting, so that I can carry on with one tap.
25. As a person on a desktop, I want Cmd/Ctrl+Enter to still send, queue or send answers, and a short
    shortcut hint beside Send, so that I know the shortcut.
26. As a person, I want the slash and Codex `$` completion, the Codex skill hint and the moved-text
    note to keep working in the shared composer, so that no capability is lost.

Model switcher

27. As a person using a chat or a Design, I want to tap the model in the header and get a switcher
    popover, so that I can change the model without leaving the page.
28. As a person, I want the switcher to list models with full names and a check on the current one,
    show Low, Medium and High effort and show the harness dimmed and read-only, so that I know what
    will change.
29. As a person, I want the switcher to keep today's picker features: a filter, family groups, the
    "newer available" tag, the Claude login note, the token-cost warning, refusal messages and the
    Codex worker-model dialog, so that no safeguard disappears.
30. As a person on an outdated model, I want the one-click switch to the latest model inside the same
    popover instead of a separate red button, so that there is one model control.
31. As a person on a Design page, I want to switch the model too, and the switched model to stay for
    later steps and resumes of this Design session, so that Design is not a special case.
32. As a person while a switch runs, I want the header to show the target model and a "switching"
    hint, and any running Auto-advance or Auto-queue countdown to stop with a short notice, so that I
    see it is in progress and nothing starts under the old choice.
33. As a keyboard user, I want up and down for the model, left and right for effort, Enter to switch and
    Escape to close, so that the switcher is fast without a mouse.

Working card

34. As a person while the agent works, I want one line with a spinner, the running task (or "N
    running"), the elapsed time, a labelled Stop pill and a chevron, so that I see the state at a
    glance.
35. As a person, I want Stop to ask first in a popover ("Stop the agent?", Keep working, Stop), so
    that I do not stop work by accident.
36. As a person, I want the confirmed state to say the session stays open, and a queued message to
    stay queued as a held entry (Stop and a restore hold it), so that stopping is safe.
37. As a person, I want the chevron to expand the card into rows for running and failed tasks, each
    with a type icon (robot for a subagent, terminal for a shell command, file for other tools), the
    label and the time on one line, so that I can scan them. A killed task shows in this failed list,
    labelled "Stopped".
38. As a person, I want a subagent's name to open its conversation and a command row to show the
    command and its output when tapped, so that I can inspect what runs.
39. As a person, I want all finished tasks folded into one "N done" row that opens a popover with the
    finished tasks, so that old tasks do not push the card down.
40. As a person, I want the card border blue while working, amber while a question round or a
    permission request is open and red when a task failed, with a turning arc as the spinner and a plain
    dot for waiting and failed, so that I can read the state from the colour.
41. As a person whose agent waits for an answer, I want the card to show the first line of the open
    question or permission request in an amber block with an Answer button, so that I can respond from
    the card. On a Design page the button scrolls to the round's questions and focuses the first one.
42. As a person on a Design page, I want the Design session's own "Working: step · ticket" line shown as
    the same one-line card with no chevron, so that nothing looks different without a reason.
43. As a person on a phone, I want card buttons 36 px tall inside the border, so that they are easy to
    tap.
44. As a desktop person, I want Escape to open the Stop confirmation as it opens the interrupt
    confirmation today, so that the keyboard path survives.

The stack above the composer

45. As a person, I want the stack above the composer in one fixed order (banner, countdown strip,
    queued strip, working card, composer), so that I always know where to look.
46. As a person with a queued message, I want one row with a thumbnail, the text, Edit and a cancel
    button, so that the queue takes one line.
47. As a person, I want Edit on a queued message to put its text and editable copies of its images back
    in the composer, so that I can change what I queued.
48. As a person after Stop, I want a held queued message to show Held with Cancel, Edit and, once the
    session can take a prompt, Send now, right-aligned in that order, so that I can recover it.
49. As a person on a Design page with Auto-advance on, I want the countdown as a strip above the
    composer with its own Cancel on every width, so that it behaves the same on a phone and a desktop.
50. As a person, I want a Blocked banner with Show screen when a Codex dialog cannot be read, and the
    composer to stay usable, so that I am not locked out.
51. As a person, I want a "May not have been sent" banner with Show screen, Copy and Dismiss and no
    Resend, and the other delivery cards to keep their current actions, so that I do not send twice.
52. As a person, I want a "Session failed" banner with Restore (where supported) and Restart and the
    composer disabled with a reason, so that I know how to recover.

Approvals and questions

53. As a person, I want the question sheet to replace the editor inside the card, with the header band
    kept and a Chat tab back to the editor, so that I can answer and return.
54. As a person on a Design round, I want the editor kept with a Send answers pill (and the review or
    send-anyway popover for unanswered questions), so that I can add a note to my answers.
55. As a person approving a Queue agent's permission, I want the choices to stay Approve and Deny, so
    that this restriction survives.
56. As a person, I want option previews, "Chat about this", "Answer on screen" and Dismiss to keep
    working, so that no question feature is lost.

Failures

57. As a person whose send was refused, I want a red line with Retry inside the card above the bottom
    row, and my draft and images kept, so that I can try again.
58. As a person whose upload failed, I want a red "!" on the thumbnail badge and a message that says
    what blocks sending, so that I know why Send is off.
59. As a person whose draft failed to start, I want the draft kept and the reason shown, so that I lose
    nothing.

Images

60. As a person, I want a plain attach icon when there are no images, so that the row stays quiet.
61. As a person with images, I want one thumbnail with a count badge in place of the thumbnail row and
    the counter, so that attachments take one slot.
62. As a person, I want a spinner on the thumbnail while an upload runs, so that I see progress.
63. As a person, I want the badge to open a full-screen viewer at the first image, so that one tap shows
    my images.
64. As a person in the viewer, I want a top bar with Close, the file name with "Image N of M", a Fit or
    100% button and (for editable images) a trash button, so that the controls are in reach.
65. As a person, I want to pinch, drag to pan and double-tap (double-click) to switch between Fit and
    100%, so that I can read small text.
66. As a person, I want Ctrl+wheel to zoom and plain wheel to pan, with zoom from Fit up to 400%, so
    that a desktop works as well.
67. As a person with a tall screenshot (height over twice its width), I want it to fit the width and
    start at the top, so that its text stays readable.
68. As a person, I want 100% to show one image pixel per physical screen pixel (a 2x screenshot shows
    at half its pixel size), so that text is sharp.
69. As a person, I want a sideways swipe over 60 px at Fit, and side arrows hidden at the ends, to move
    between images, so that I can browse.
70. As a keyboard user, I want Left and Right to switch, plus and minus to zoom, 0 for Fit, 1 for 100%,
    Delete to remove (editable images), Escape to close and Tab kept inside the viewer, so that the
    viewer is fully usable without a mouse.
71. As a person, I want a thumbnail strip at the bottom with the current image ringed and a "+" Add tile
    at the end (editable only, disabled at the limit of 10), so that I can add and jump.
72. As a person with a failed upload, I want a banner on the image with Retry and Remove, and an
    uploading image to show a progress bar, so that I can fix it.
73. As a person, I want Remove without a confirm and an "Image removed" toast with Undo for 5 seconds,
    so that a slip is cheap to undo.
74. As a person who removes the last image, I want the viewer to close and focus to move to the attach
    icon, so that I am not lost.
75. As a person, I want closing the viewer to return focus to the badge, so that keyboard use stays
    smooth.
76. As a person with a queued message, I want its image badge to open the same viewer read-only (no
    trash, no Add, no Remove, "read only" in the top bar), so that I can look without changing.
77. As a person, I want the same viewer for drafts, the live composer, sent messages in the
    conversation history and Design map images, with only editable images removable, so that images
    behave the same everywhere.
78. As a person, I want file picking, paste and drop to keep working, and the image limit (10 per
    message) to keep applying, so that nothing about attaching changes.

Drafts, launch and entry points

79. As a person on a draft page, I want the card to fill the page height with project, slug, worktree or
    title fields above it and Remove draft in the menu, so that a draft feels like the same composer
    with room to write.
80. As a person on a draft, I want the bottom row to hold attach (or the thumbnail) and a Start design or
    Start chat pill, so that starting follows the same slot rule.
81. As a person on a draft, I want the header band to show the model and effort as buttons that open a
    launch picker, so that I choose how the session will start.
82. As a person on a draft, I want that picker to let me choose harness, model and effort in the same
    popover shape as the switcher, with the harness editable only there, so that launch settings stay
    reachable.
83. As a person, I want Design launch to keep resolving the project default or override and to use the
    strongest tier by default, and a settings change on a Chat draft to keep changing command
    completion, so that launch behaviour is unchanged.
84. As a person starting a chat from New chat, a Fix chat, the sidebar or the command palette, I want
    the same composer in the New chat sheet and in an idle Fix chat, so that every entry point matches.
85. As a person on a draft, I want History, the title and Rename, the saved status and keyboard submit
    to keep working, and removing a non-empty draft to keep asking first, so that nothing is lost.
86. As a person with a session that gx drives (Queue, Design, Triage), I want the locked composer to be
    one line with a lock icon, the text and a "Turn on" button under the same header band, so that I
    know why I cannot type and how to unlock.
87. As a person, I want Turn on to keep asking for confirmation and switching sessions to reset the
    unlock, so that I do not take over a session by accident.

Phones, desktop and the editor

88. As a person on an iPhone, I want a 12 px side inset and the card kept out of the rounded corner arc,
    so that no button is cut off.
89. As a person with the on-screen keyboard open, I want the log kept in view (it shrinks, pinned to
    the newest message), the working card and queued strip kept to one row each, and the home indicator gap removed, so that the composer fits.
90. As a person on a 320 px phone, I want every control reachable and not overlapping, so that the
    smallest phones work.
91. As a desktop person, I want the same card at most 760 px wide with a shortcut hint beside Send, so
    that desktop matches the phone.
92. As a person, I want the expanded editor to show one card under a "Message / Saved as you type / Done"
    row, with the header band (no expand icon), the text and the same bottom row including attach and
    Send, so that large edits keep the same controls.
93. As a person who owns an iPhone, I want physical checks of the keyboard, safe areas and tap areas, so
    that the parts a desktop browser cannot show are confirmed.

Cost limits

94. As an owner of gx, I want two config keys for the cost colour limits, with defaults $5 (orange above)
    and $15 (red above), so that I can tune them.
95. As a person, I want the cost colour to follow those limits, so that the header agrees with my
    config. A limit that is not a positive number falls back to its default, and if the orange limit is
    at or above the red limit both fall back to $5 and $15.

Added in the review round

96. As a person on a Chat with no History and no Auto switches, I want the composer's menu button hidden
    when its menu would be empty, so that I never open an empty menu.
97. As a person who opens the switcher from the command palette or from a Codex v1 refusal, I want it
    anchored to the header model button of that same session when one is on the page and a centred
    sheet otherwise, so that it always opens somewhere sensible and never points at another session.

## Implementation Decisions

### Shared visual rules

- Send slot: one slot at the bottom right, 44 px high, a 12 px rounded square, never a circle. An icon
  button means "send this message" (Send, Send next). A labelled pill with the same radius means
  another action: Start design, Start chat, Continue, Send answers.
- Card: 16 px radius. Focus shows a rounded blue ring on the card, never a square outline on the text
  box.
- Bottom row: padded 44 px attach button on the left or the 44 px thumbnail with its badge. Spacing is 14
  px above and 10 px on the sides and below, one value pair for every state, drafts and the expanded
  editor included. The thumbnail and Send share the 12 px radius.
- Header band, left to right: model short name (regular weight, dim), a dot, context ring with token
  count, a dot, estimated cost. Right-aligned: expand icon, then menu. Header buttons are 32 px high
  with 6 px vertical padding. Long model names truncate with an ellipsis. Cost and context never
  truncate. With no usage the band shows only the model. A draft has no usage reading, so its band
  shows the model and effort buttons and the menu, with no expand icon on a draft page that fills the
  page.
- Menus and popovers carry a triangle that points at the trigger. Menus, chevrons and the expand icon
  align to the right edge.
- The model popover shows the full name and effort.
- The cost popover keeps today's sections: the estimated total with the scope line ("This thread only"
  or "Conversation, including subagents", plus the model count), a stacked bar and rows for uncached
  input, cache reads, cache writes and output (tokens and price per million), notes for one-hour
  writes, long-prompt requests and reasoning tokens, a "By model" list when there is more than one
  model, "Main agent and subagents" when subagents ran, and the estimate disclosure ("Estimate at API
  list prices", prices read, fallbacks, and "child threads not counted" for Codex).
- The context popover keeps today's sections: "Latest request input" with the percentage, the token
  count of the smart-zone ceiling, a split bar and, when the split is known, the three counts (reused
  cache, new input, newly cached), then the context details. The header shows the token count only;
  the percentage lives in the popover.

### Permitted differences (the complete list)

- Locked session: one-line body (lock icon and text on one line, with "Turn on"); the header band stays.
- Drafts and the New chat sheet: the card fills the page, project, slug, worktree and title fields sit
  above it, Remove draft is in the menu.
- Design page: the condensed "Add a note" row (note and Send only; attach appears once the note is
  open), the Continue pill, Send answers, the Auto-advance switch and the countdown strip.
- Desktop: the shortcut hint beside Send.

### Composer menu and names

- The menu holds History (only where the session offers it), Auto-advance and Auto-queue (Design
  pages only, where they exist today) and Remove draft (drafts). The Auto state is no longer visible on a
  button; the switches live in the menu. When the menu would hold no row (for example a Chat whose
  session offers no History), the menu button is hidden.
- Accessible names that change with the design, and so touch their readers: the Interrupt button
  becomes Stop; the Note button becomes the "Add a note" row; the image strip's Open image and Remove
  image controls become the badge and the viewer; the viewer's Prev, Next and Close buttons become
  Previous image, Next image and Close viewer. The expand button keeps its current name, because the same
  text editor serves forms outside this change. The
  viewer keeps the "Image N of M" text, which flows and tests search for. The composer menu gets its own
  name, distinct from "More actions".
- The server call that interrupts a session is unchanged. Only the label, the confirm wording and the
  Escape shortcut's target change.

### Model switcher and launch picker

- One popover replaces the model picker modal. It opens from the header model button on every Chat and
  Design session, including a Design, which cannot switch today.
- It keeps every current picker feature: filter, family groups, "newer available" and "current" tags,
  effort levels per model, the Claude login note, the token-cost warning (with history), refusal text,
  the Codex worker-model dialog, key hints and a Switch action. Choosing and switching work as today
  ("this chat only").
- Other places open the picker without a header button to anchor to: the command palette's switch
  action, and the Codex v1 refusal that asks for another model when a Design starts or resumes. They
  keep working with the same content and the same results (a pick settles the refused call). The
  switcher shows as a popover anchored to the header model button of the same session (the session
  the action targets) when that button is on the page, and as a centred sheet otherwise. The Codex v1
  refusal on a Design start comes from a draft page, whose model button opens the launch picker, so it
  uses the centred sheet.
- On a Design session a switch is "this session": the switched model stays for later steps and for
  resumes of that Design session, including a resume after a crash. An accepted switch therefore clears
  `HandoffTier` on the session (`RecordSwitch` in `server/sessions/sessionswitch.go`), as a resume with a
  chosen model already does (`server/sessions/sessionresume.go`), so a crashed resume does not
  re-resolve the tier model. An accepted switch stops any running Auto-advance and Auto-queue
  countdown and shows a short notice (today's server text is "Countdown stopped: you switched the
  model"); a refused switch leaves them running.
- The harness is shown dimmed and read-only on a session.
- The red outdated-model button is gone. Its one-click switch to the latest model (keeping effort when
  possible, or saying that effort changes), the tier note and the link to Models settings move into
  the same popover. A refusal that today opens the picker (Codex v1) still shows it.
- While a switch runs, the header shows the target model and effort and the "switching" hint.
- On a draft, the model and effort buttons open a launch picker in the same popover shape, with harness,
  model and effort. The harness is editable only there. It writes the same launch settings as today's
  Chat and Design draft settings, and the defaults that show when model and effort are empty.

### Working card

- One line by default: spinner (turning arc), the running task name or "N running", elapsed time,
  labelled Stop pill, chevron. Buttons 36 px high, 6 px inside the border. No counts and no section
  headings.
- Border: blue while working, amber while waiting for the person, red when a task failed. Waiting and
  failed cards show a plain amber or red dot instead of the spinner. A "Stopped" row alone does not turn
  the card red, because the person stopped that task. Amber wins over red while a question or request
  is open.
- With no tasks (the Design session's own "Working: step · ticket" line) the card shows the same line
  with no chevron and nothing to expand.
- Expanded: running and failed tasks first, as rows with a type icon, label and time on one line (robot
  for a subagent, whose name opens its conversation; terminal for a shell command, which shows its
  command and output on tap; file for other tools). No link arrows. Finished tasks always fold into one
  "N done" row that opens a popover (triangle toward the row) with the finished tasks.
- The card is amber (a waiting card) while a question round or a permission request is open. It shows
  the first line of the first open question or request in an amber block with an Answer button. On Chat
  the button opens the question sheet. A Design round has no sheet, because it keeps the editor with
  Send answers, so there the button scrolls to the round's questions and focuses the first one. A round
  can be open while the session is idle: the card then shows the amber dot and that first line with no
  Stop pill, because nothing runs. No task has a waiting state today, so the signal is the open
  question or request, not a task.
- Stop asks first in a popover ("Stop the agent?", Keep working, red Stop). The confirmed state tells the
  person the session stays open. Queued messages stay; an interrupted queued message may be held.
- Task marks map as follows: running and failed tasks are rows in the expanded list; a killed task is
  a row in the failed list labelled "Stopped"; done and finished tasks fold into the "N done" popover.
  Today's three disclosure levels (one line, running plus summary, expanded) are replaced by the one
  line and the expanded list.
- Phone Chat and the Design page use this one card in the same position (above the composer).

### Stack above the composer

- Order, top to bottom: banner (blocked, delivery uncertain, session failed), Auto-advance countdown
  strip, queued strip, working card, composer.
- Queued strip: one row (thumbnail, text, Edit, cancel). The held strip adds a second row, right-aligned:
  Cancel, Edit, Send now. Send now shows only when the session is promptable (it can take a prompt
  now); Stop and a restore hold a queued message, and nothing sends at the idle that follows. The queued thumbnail opens the viewer read-only. Edit restores the text and
  editable copies of the images into the composer. On a Design page the strip notes that Auto-advance
  may go first.
- Countdown strip: one strip above the composer on every width, with its own Cancel. Today it is inline
  on wide screens; that difference is removed.
- Approval: the working card turns amber with Answer. The question sheet replaces the editor inside the
  card; the header band stays and a Chat tab returns to the editor. A Design round keeps the editor and
  shows the Send answers pill. A Codex dialog the app cannot read shows a Blocked banner with Show
  screen, and the composer stays usable.
- Failures: a send refusal is a red line with Retry inside the card, above the bottom row, and keeps the
  draft and images. Retry sends the kept draft again. Delivery uncertain and Session failed are banners
  above the stack. "May not have been sent" has no Resend. Other delivery cases keep their current
  actions (Retry, Take over, Copy, Show screen, Dismiss, Resend, Restart) as the delivery card has
  them today. Draft start failures keep the draft and show the reason.

### Images and the viewer

- One shared viewer component replaces today's viewer everywhere: live composer, drafts, queued
  messages, sent history images and Design map images. Today the live composer's ready thumbnails and
  queued images open no viewer; they open it after this change.
- Composer: no images, a plain attach icon. With images, one 44 px thumbnail (12 px radius) and a count
  badge. Uploading shows a spinner on the thumbnail. A failed upload turns the thumbnail border and
  badge red and the badge shows "!" instead of the count. The badge opens the viewer at the first image.
- Viewer, full screen, black. Top bar: Close, file name with "Image N of M", Fit/100% button, trash
  (editable only). Stage: the image with side arrows hidden at the ends. Pinch, drag pan, and double-tap
  or double-click toggle Fit and 100%. Ctrl+wheel zooms, plain wheel pans, zoom range Fit to 400%.
- Fit means contain. An image taller than twice its width fits the width and starts at the top. 100% is
  one image pixel per physical screen pixel.
- A sideways swipe over 60 px at Fit goes to the next or previous image.
- Keyboard: Left and Right switch, `+` and `-` zoom, `0` Fit, `1` 100%, Delete removes (editable),
  Escape closes, Tab stays inside the viewer. Close returns focus to the badge.
- Filmstrip: 52 px thumbnails with the current one ringed, and a "+" Add tile at the end (editable only,
  disabled at the limit).
- Failed upload: a banner on the image with Retry and Remove. Uploading: a banner with an indeterminate progress bar.
- Remove: no confirm. A toast "Image removed" with Undo shows for 5 seconds. Removing the last image
  closes the viewer and focus goes to the attach icon. How Undo restores an image is the implementer's
  choice.
- Read-only (queued message, sent history, map): the same viewer with no trash, no Add and no Remove on
  the banner. The top bar says "read only" where the image belongs to a queued message. Only editable
  images can be removed.
- The limit stays at today's 10 images per message. The limit refusal text is unchanged.
- The question option preview's own full-screen control is not part of this change.

### Cost limits

- Two new keys in the existing gx config set where cost turns orange and red. Defaults: orange above $5,
  red above $15; regular colour up to the first. The server reads the config and sends the two values to
  the web UI. The implementer picks the key names and the section.
- A limit that is not a positive number falls back to its default. If the orange limit is at or above
  the red limit, both fall back to $5 and $15.
- No Settings page entry. Because the repo's settings guard demands that every new config key reaches
  the settings page or is excluded, the keys get an exclusion entry with a reason, and the config
  schemas and configuration docs are updated.

### Responsive and platform rules

- Phone: 12 px side inset; the card stays out of the corner arc; buttons stay fully visible and easy to
  tap. Only a physical iPhone can confirm this.
- Keyboard open: the log stays, shrunk to the room left, the working card and queued strip stay one row each, and the home
  indicator and its gap go away.
- Desktop: the same card, at most 760 px wide, with a shortcut hint beside Send. The implementer picks
  the hint wording.
- Expanded editor: one card under a "Message / Saved as you type / Done" row, with the header band (no
  expand icon), the text and the bottom row (attach and Send).
- Keyboard shortcuts keep working: Cmd/Ctrl+Enter sends, queues or sends answers on a desktop; plain
  Enter inserts a newline; Escape handling in the Vi editor and completion menu is unchanged.

### Sample texts

These texts in the stored mocks are samples, not final wording. No product code matches or parses a
sample. A fake or test may print one only as arbitrary text, never asserted as real wording.

- `$(gx tickets root)/unified-composer/mocks/08-shared-layout.html`, states card-one, card-subagents,
  card-failed, card-failed-open, card-subagents-open (command output part): "TestRetryAfterTimeout",
  "--- FAIL: TestRetryAfterTimeout", "exit status 1", "✓ upload.test.ts (4)". A sample, not final.
- The same mock, all states: task names, times, the questions "Allow go test ./upload/...?" and "Keep the failed upload's screenshots for how long?" and the Stop
  confirmation sentence "It stops the current work. Your queued messages stay." A sample, not final.
- `$(gx tickets root)/unified-composer/mocks/03-image-review.html`, all viewer states: the upload failure
  wording, "Image removed", "Undo", the hint line, the limit of 5, and all screenshot content (drawn, not
  captured). A sample, not final.
- `$(gx tickets root)/unified-composer/mocks/07-state-changes.html`, all states: task names, times,
  commands, queued and chat messages, banner and error wording ("Not sent: the agent refused the
  message. Your draft is kept.", "May not have been sent", "The session stopped", "Blocked", "Continuing
  in 9s"), model names beyond Sonnet (Opus, Astra, the long name) and the Stop wording. A sample, not
  final.
- `…/07-state-changes.html`, state model-switcher-sheet: "Codex v1 can't run this Design. Choose another
  model." A sample, not final. The text "Countdown stopped: you switched the model" in countdown-stopped-by-switch
  is not a sample: it is the server's text (`server/sessions/sessionswitch.go`).
- `…/08-shared-layout.html`, the "Stopped" row of card-subagents-open and card-failed-open: the command
  "pnpm run dev". A sample, not final.

## Testing Decisions

- A good test drives the component or page as a person would (roles, names, visible text, clicks, keys)
  and asserts what is shown or sent, never component internals, class names or style values.
- Seam 1, the page-level vitest tests (the Design page, the Agents session view, both draft pages, the
  New chat sheet). They render the real composer with a fake connection and cover the state matrix:
  idle, working, queued, held, waiting, round, locked, failure banners, model switcher, images. Reason:
  these are the highest seams that exist today, and they already hold most composer coverage, so
  renamed controls are updated in place.
- The keyboard-open layout (story 89) is tested in these page-level tests with a stubbed
  `visualViewport`, because a real browser viewport cannot open it.
- Seam 2, the image viewer's own vitest tests, for the parts with no page around them: keyboard
  controls, Fit and 100% maths, read-only mode, Undo and focus return. Reason: the viewer is shared by
  five entry points and has real logic.
- Seam 3, the Go server session-info tests, for the two cost limits reaching the web UI and for config
  parsing and clamping. Reason: this is the only server change.
- Seam 4, one Playwright flow, for what jsdom cannot do: real pinch-free pointer zoom, pan, wheel and
  double-click on a long image in a real browser. See New e2e flows.
- Existing Playwright flows that name the changed controls are updated, not duplicated (see Further
  Notes). Flow count stays within the playwrightguard budget.
- Prior art: today's vitest tests for the Design composer, the Agents composer, the composer images, the
  Design page and both draft pages; the `next-prompt`, `bg-progress`, `option-preview`, `draft-history`
  and `chat-draft` fixture scenarios; and the catalog flows for them.
- Fixtures print sample texts as arbitrary text and never assert them as real wording.

## New e2e flows

New e2e flows: 1

- Title: "Viewer zooms and pans a long screenshot". Scenario: open a composer with a tall attached image,
  open the badge, toggle Fit and 100% by double-click, Ctrl+wheel zoom, drag to pan, and check the image
  position changes and text stays at 1:1 at 100%. Why vitest cannot cover it: jsdom has no layout, no
  real pointer geometry and no image decoding, so the scale and scroll position cannot be measured.
  The Person approves this flow in the spec rounds and the review round.

## Verification

Header band (stories 1 to 12, 96)

- Flows: run the catalog flows for idle and working Chat and Design composers (the `next-prompt` and
  `bg-progress` scenarios), at 390 and 1280 px.
- Checks: in each, the header shows model, context ring with token count and cost, and the expand icon
  and menu at the right edge; each popover opens with its triangle. Open the composer menu and the page
  menu: their accessible names differ.
- Menu check (story 10): on a Design page the menu lists History (where offered), Auto-advance and
  Auto-queue, the two switches right-aligned and every row starting at the same left edge; on a draft it
  lists Remove draft; on a Chat it lists History only where the session offers it.
- Hidden menu check (story 96): in the `composer-states` Fix chat with no History, the composer's menu
  button is absent, and it is present once the session offers History. Look: Mock state
  composer-chat-no-menu.
- Popover sections (story 5): the cost popover shows the total, scope line, token rows and the
  estimate disclosure; the context popover shows "Latest request input" with the percentage and the
  split bar.
- With the `composer-states` scenario (new): a session with no usage shows only the model; a session
  with a long model name at 320 px shows an ellipsis on the name and whole cost and context.
- Cost colour check: set the two cost keys in the config file (`gx config edit`), restart, and see a
  conversation under, over and far over each limit change colour; with no keys set, the limits are $5
  and $15. Look: Mock states composer-design-idle (normal), composer-design-cost-orange and
  composer-design-cost-red.
- Look checks: Mock states composer-chat-working, composer-design-idle, long-model-320,
  usage-missing-320, safe-area.

Composer body and bottom row (stories 13 to 26)

- Flows: catalog flows for Chat on Agents, the Design page and Continue (the `next-prompt` scenario and
  a Design session), at 390 and 1280 px.
- Checks: the card shows a rounded focus ring; the note spans the card; the attach button and Send are
  44 px high with 14 px spacing above the row and 10 px on the sides and below; Send is a rounded
  square with a 12 px radius; Continue, Send answers, Start design and Start chat are labelled pills in
  the Send slot; the Design idle composer is the "Add a note" row that opens on tap and closes when
  empty; Send next works while the agent works.
- Keyboard (story 25), on a desktop at 1280 px: Cmd/Ctrl+Enter sends an idle Chat message, queues a
  message as Send next while the agent works (the `next-prompt` scenario), sends an eligible Design
  message, and sends the round's answers in a Design round (`composer-states` Design round); plain
  Enter inserts a newline; the shortcut hint shows beside Send. `/` completion and the Codex `$`
  hint still work.
- Look checks: Mock states composer-design-idle, composer-design-note, idle-design-condensed,
  idle-design-continue, desktop-working, fix-chat-idle.

Model switcher (stories 27 to 33, 97)

- Flows: the catalog model-switch flows; run them on a Chat and on the Design session `switch-design` of
  the existing `model-switch` scenario (it can switch models).
- Checks: tapping the model opens one popover with the model list, effort levels and the dimmed harness
  on both; filter, the Claude login note, the token-cost warning, a refusal and the Codex worker-model
  dialog all still show (the `model-mismatch` and `codex-blocked` scenarios); the outdated-model switch
  is inside the popover; the header shows the target and "switching" while a switch runs; the keyboard
  moves model and effort, Enter switches, Escape closes.
- Design check (stories 31 and 32): extend the "Story 43" flow in `webui/e2e/model-switch.e2e.ts` (the
  `switch-design` Design session of the `model-switch` scenario, which already shows "Continuing in"):
  with an Auto-advance countdown running, switch the model: the countdown stops with a short notice. Then continue to the
  next step and restart or resume the session: it runs on the switched model. A refused switch leaves
  a running countdown running.
- Handoff check (story 31), a Go test in `server/sessions`: switch the model by hand after a charting
  handoff (`HandoffTier` set), crash the session, resume it: it still runs on the switched model.
- No-anchor check (story 97): trigger the switcher from the command palette for the session whose header
  is on the page (an anchored popover opens), for another session's entry (a centred sheet opens) and
  on a page without a header model button, for example the Agents list (a centred sheet opens). The
  Codex v1 refusal on a Design start opens the centred sheet.
- Look checks: Mock states model-switcher, model-switcher-sheet, countdown-stopped-by-switch.

Working card (stories 34 to 44)

- Flows: catalog flows 208 and 219 (working and command details), and the `bg-progress` scenario.
- Checks: one line shows spinner, task, time, Stop pill and chevron; Stop opens the confirm, "Keep
  working" closes it and Stop interrupts the session while the session stays open; Escape opens the
  confirm on a desktop; expanded rows show running and failed tasks first with robot, terminal and file
  icons; a subagent name opens its conversation; a command row shows command and output; finished tasks
  fold into "N done" with a popover; a card is amber with the first line of the question and an Answer
  button while a question round or a permission request is open (the `chat-questions` scenario), and
  returns to blue once it is answered; a failed card is red; a killed task shows in the failed list
  labelled "Stopped" (use the killed task of the `composer-states` scenario), and a card whose only
  failed row is "Stopped" stays blue; when a question is open and a task has failed, the card is amber;
  on the `composer-states` Design round, Answer scrolls to the round's questions and focuses the first
  one; with the session idle and a round open, the card is amber with the first line and no Stop pill;
  the "Working: step · ticket" line has no chevron.
- Look checks: Mock states card-step, card-one, card-subagents, card-waiting, card-failed,
  card-subagents-open, card-failed-open, card-subagents-done-popover, card-subagents-stop-confirm,
  working-no-tasks, working-commands, stop-confirm.

The stack above the composer (stories 45 to 52)

- Flows: the flow "265. Next prompt" in `agents-composer.e2e.ts` and the `next-prompt` scenario; the
  delivery and failure flows 26 and 212.
- Checks: the order is banner, countdown, queued strip, working card, composer; Edit restores text and
  editable image copies; Cancel removes the entry; after Stop a queued message shows as held with
  Cancel and Edit, and Send now appears only once the session is promptable (check both sides: absent
  while the session is not promptable, present when it is); the countdown strip shows on a phone and a
  desktop with Cancel; the Blocked banner keeps the composer usable (type and send still work); the
  delivery uncertain banner shows Show screen, Copy and Dismiss and no Resend; the Session failed
  banner shows Restore (where supported) and Restart and disables the composer with a reason line.
- Look checks: Mock states working-queued, held-queue, held-queue-not-ready, idle-design-countdown, blocked-notice,
  delivery-uncertain, session-failed, long-model-320, usage-missing-320, keyboard-open.

Approvals and questions (stories 53 to 56)

- Flows: catalog flows 157 and 158, and the flow "223. Option preview card" in `agents-preview.e2e.ts`
  (not the dev-build flow that shares the number); the `chat-questions` and `option-preview`
  scenarios.
- Checks: the question sheet replaces the editor and a Chat tab returns to it; a Design round keeps the
  editor with Send answers and the unanswered popover (the Design round in `composer-states`); a Queue permission offers Approve and Deny only;
  option previews, Chat about this, Answer on screen and Dismiss still work.
- Look checks: Mock states approval-sheet, design-round, card-waiting.

Failures (stories 57 to 59)

- Flows: catalog flows 26, 209 and 212.
- Checks: a refused send shows a red line with Retry inside the card, keeps text and images, and Retry
  sends again; a failed upload shows a red "!" badge and a message and Send stays off; a failed draft
  start keeps the draft and shows the reason.
- Look checks: Mock states send-refused, image-upload-failed, composer-images-failed.

Images and the viewer (stories 60 to 78)

- Flows: the new viewer zoom and pan flow, and the catalog flows for drafts with images (the
  `draft-history` scenario), sent images in history, and Design map images.
- Checks: with no images the attach icon shows; with images one thumbnail and a count badge show; the
  badge opens the viewer at the first image; the top bar shows Close, file name with "Image N of M",
  a Fit/100% button and the trash; double-click toggles Fit and 100%; Ctrl+wheel zooms between Fit
  and 400% and plain wheel pans; the Left and Right keys switch images, `+` and `-` zoom, `0` returns
  to Fit, `1` goes to 100%, Delete removes the current image (editable only), Escape closes the viewer
  and Tab stays inside it; a swipe over 60 px at Fit moves to the next image (check by the pointer
  steps in vitest); a tall image (height over twice its width) fits the width and starts at the top; 100% shows one image pixel per physical pixel (check `naturalWidth` against
  the rendered width and the device pixel ratio); a failed upload shows Retry and Remove; Remove shows
  Undo for 5 seconds and Undo restores; removing the last image moves focus to the attach icon; Close
  returns focus to the badge; a queued image, a history image and a map image open read-only with no
  trash, Add or Remove; Add is disabled at 10 images; paste, drop and file pick still add images.
- Look checks: Mock states composer-images, composer-images-failed, viewer-fit-long, viewer-100,
  viewer-failed, viewer-read-only, queued-read-only, composer-last-removed, images-three,
  image-upload-failed.

Drafts, launch and entry points (stories 79 to 87)

- Flows: catalog flow 209 and the chat-draft, Design draft, New chat sheet and fork flows; the
  `chat-draft` and `draft-history` scenarios; the Fix chat and a locked Design session in Agents.
- Checks: the draft card fills the page with fields above it and Remove draft in the menu; the band's
  model and effort buttons open the launch picker with an editable harness; changing the setting on a
  Chat draft changes command completion; Start design and Start chat are pills; History, Rename and
  keyboard submit work; removing a non-empty draft asks first; the locked composer is one line with
  Turn on, which asks for confirmation and resets when the session changes.
- Launch check (story 83): start a Design draft with no override: it launches on the project default
  tier's strongest model; with a project override set, it launches on the override; both are visible in
  the started session's header model. A settings change on a Chat draft changes command completion
  (flow 209).
- Entry points (story 84): start a chat from the sidebar's New chat, from the command palette's New
  chat and from the Agents empty state: each opens the New chat sheet with the shared composer; open a
  Fix chat from a ticket's Fix action: it shows the idle composer with attach, Send and the header band.
- Draft saving (story 85): type in a draft, wait for the saved status to read saved, reload, and see the
  text restored; History opens and restores an entry (the `draft-history` scenario).
- Look checks: Mock states composer-design-draft, draft-design, new-chat-sheet, chat-draft, locked,
  fix-chat-idle.

Phones, desktop and the editor (stories 88 to 93)

- Flows: the phone and viewport flows at 390 and 320 px and at 1280 px, and the expanded editor flows
  (including the Vi editor).
- Checks: no horizontal overflow at 320, 390 and 1280 px; the desktop card is at most 760 px wide; the expanded editor shows the header band without
  the expand icon, attach and Send, and Done closes it.
- Keyboard-open check (story 89): a short Playwright viewport shrinks the layout and visual viewports
  together and never opens the keyboard layout, so it does not count. In the page-level vitest tests,
  stub `visualViewport` so that its height is at least 150 px below `innerHeight`, focus the note
  field, and assert that the log is hidden, the working card and queued strip are one row each and the
  home-indicator gap is gone.
- Manual check, on a physical iPhone, done by the Person: the on-screen keyboard, the home indicator and
  safe areas, the rounded corners, and tap areas for Send, attach, Stop and the badge. A simulated
  phone does not stand in for this.
- Look checks: Mock states keyboard-open, expanded-editor, safe-area, desktop-working, long-model-320,
  usage-missing-320.

Cost limits (stories 94 to 95)

- Checks: the config file accepts the two keys and the server sends their values in the session
  information the web UI reads; with the keys missing, the defaults are $5 and $15; a limit of 0, a
  negative number or a non-number falls back to that key's default (one check per case); an orange
  limit at or above the red limit (equal, and above) makes both fall back to $5 and $15 (one check
  each); a valid pair such as 8 and 20 is used as set; the settings guard
  test (`go test ./config -run TestSettingsGuard`) passes with the exclusion entry; the generated config
  schemas test passes.
- One run of each Go check is a few seconds; run them one at a time.

**Mock states**

Mock path root: `$(gx tickets root)/unified-composer/mocks/`. The fixture scenario `composer-states` is a
new scenario to write (see below). Existing scenarios are named where they fit.

- `…/08-shared-layout.html`, composer-chat-working, 370, `next-prompt`, working-card, composer, session-header, image-badge
- `…/08-shared-layout.html`, composer-design-idle, 370, `composer-states`, composer, session-header
- `…/08-shared-layout.html`, composer-design-cost-orange, 370, `composer-states`, composer, session-header, cost-level
- `…/08-shared-layout.html`, composer-design-cost-red, 370, `composer-states`, composer, session-header, cost-level
- `…/08-shared-layout.html`, composer-chat-no-menu, 370, `composer-states`, composer, session-header, expand-button
- `…/08-shared-layout.html`, composer-design-note, 370, `composer-states`, composer, session-header
- `…/08-shared-layout.html`, composer-design-draft, 370, `draft-history`, composer, session-header, image-badge
- `…/08-shared-layout.html`, card-step, 370, `bg-progress`, working-card, composer
- `…/08-shared-layout.html`, card-one, 370, `bg-progress`, working-card, composer
- `…/08-shared-layout.html`, card-subagents, 370, `bg-progress`, working-card, composer
- `…/08-shared-layout.html`, card-waiting, 370, `chat-questions`, working-card, composer
- `…/08-shared-layout.html`, card-waiting-idle, 370, `chat-questions`, working-card, waiting-question, composer (idle, no Stop pill)
- `…/08-shared-layout.html`, card-waiting-idle-design, 370, `composer-states`, working-card, waiting-question, design-round, composer, session-header (idle Design round, a failed task in the list: amber wins)
- `…/08-shared-layout.html`, card-failed, 370, `composer-states`, working-card, composer
- `…/08-shared-layout.html`, card-subagents-open, 370, `composer-states`, working-card, composer (a "Stopped" row sits in the failed list)
- `…/08-shared-layout.html`, card-failed-open, 370, `composer-states`, working-card, composer (a "Stopped" row sits in the failed list)
- `…/08-shared-layout.html`, card-subagents-done-popover, 370, `bg-progress`, working-card, composer
- `…/08-shared-layout.html`, card-subagents-stop-confirm, 370, `bg-progress`, working-card, composer
- `…/03-image-review.html`, composer-images, 370, `composer-states`, composer, image-badge
- `…/03-image-review.html`, composer-images-failed, 370, `composer-states`, composer, image-badge
- `…/03-image-review.html`, viewer-fit-long, 370, `composer-states`, viewer, remove, filmstrip, add-image
- `…/03-image-review.html`, viewer-100, 370, `composer-states`, viewer, remove, filmstrip, add-image
- `…/03-image-review.html`, viewer-failed, 370, `composer-states`, viewer, remove, filmstrip, add-image
- `…/03-image-review.html`, viewer-read-only, 370, `next-prompt`, viewer, filmstrip
- `…/03-image-review.html`, queued-read-only, 370, `next-prompt`, queued-message, image-badge
- `…/03-image-review.html`, composer-last-removed, 370, `composer-states`, composer
- `…/07-state-changes.html`, draft-design, 370, `draft-history`, composer, session-header
- `…/07-state-changes.html`, idle-design-condensed, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, idle-design-continue, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, idle-design-countdown, 370, `composer-states`, countdown-strip, composer, session-header
- `…/07-state-changes.html`, countdown-stopped-by-switch, 370, `composer-states`, countdown-notice, composer, session-header
- `…/07-state-changes.html`, model-switcher-sheet, 370, `composer-states`, composer, model-switcher-sheet
- `…/07-state-changes.html`, working-no-tasks, 370, `composer-states`, working-card, composer, session-header
- `…/07-state-changes.html`, working-commands, 370, `bg-progress`, working-card, composer, session-header
- `…/07-state-changes.html`, working-queued, 370, `next-prompt`, queued-strip, working-card, composer, session-header
- `…/07-state-changes.html`, approval-sheet, 370, `chat-questions`, queued-strip, working-card, composer, session-header
- `…/07-state-changes.html`, design-round, 370, `composer-states`, queued-strip, working-card, composer, session-header
- `…/07-state-changes.html`, blocked-notice, 370, `codex-blocked`, queued-strip, working-card, composer, session-header
- `…/07-state-changes.html`, send-refused, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, delivery-uncertain, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, session-failed, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, held-queue, 370, `composer-states`, queued-strip, composer, session-header
- `…/07-state-changes.html`, held-queue-not-ready, 370, `composer-states`, queued-strip, composer, session-header
- `…/07-state-changes.html`, locked, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, stop-confirm, 370, `bg-progress`, working-card, composer, session-header
- `…/07-state-changes.html`, model-switcher, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, long-model-320, 320, `composer-states`, queued-strip, working-card, composer, session-header
- `…/07-state-changes.html`, usage-missing-320, 320, `composer-states`, queued-strip, working-card, composer, session-header
- `…/07-state-changes.html`, images-three, 370, `composer-states`, composer, session-header, image-badge
- `…/07-state-changes.html`, image-upload-failed, 370, `composer-states`, composer, session-header, image-badge
- `…/07-state-changes.html`, keyboard-open, 370, `composer-states`, queued-strip, working-card, composer, session-header
- `…/07-state-changes.html`, expanded-editor, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, safe-area, 370, `composer-states`, composer, session-header
- `…/07-state-changes.html`, desktop-working, 760, `next-prompt`, queued-strip, working-card, composer, session-header
- `…/07-state-changes.html`, new-chat-sheet, 370, `chat-draft`, composer, session-header
- `…/07-state-changes.html`, chat-draft, 370, `chat-draft`, composer, session-header
- `…/07-state-changes.html`, fix-chat-idle, 370, `composer-states`, composer, session-header

New flows or scenarios to write (these become implementation tickets):

- Scenario `composer-states`: sessions in every state the lines above name that no existing scenario
  has (idle Chat and Design, Design with Continue and with a countdown, locked, held queue, refused
  send, delivery uncertain, failed session, a failed task, a killed task, three images with one failed,
  a tall image, a long model name, no usage reading, a Fix chat with no History, a Design round with
  open questions, and a Design session that can switch models with an Auto-advance countdown running).
- The viewer zoom and pan Playwright flow (see New e2e flows).

## Slices

For reading only. gx's `slices:` list is the source.

- `unified-composer-impl-1`, Cost colour limits: stories 94, 95. The header cost turns orange and red at two config limits.
- `unified-composer-impl-2`, One image viewer and thumbnail badge: stories 60 to 75, 77, 78. One viewer with zoom and pan, and one thumbnail with a count badge.
- `unified-composer-impl-3`, Shared composer card and header band: stories 1 to 9, 11 to 26, 88, 90 to 92, 96. One composer card, header band, menu, Send slot and expanded editor.
- `unified-composer-impl-4`, Working card and stack with approvals: stories 34 to 59, 76, 89. One working card, one stack above the composer, approvals inside the card, keyboard-open layout.
- `unified-composer-impl-5`, Model switcher, drafts and locked sessions: stories 10, 27 to 33, 79 to 87, 93, 97. One model switcher, launch picker, full-page drafts and the one-line locked composer.

## Out of Scope

- Standalone forms such as schedule prompts and unrelated dialogs. Sharing a text editor alone does not
  bring a form into scope.
- The question option preview's own full-screen control (it stays as it is).
- A Settings page for the cost limits.
- Behaviour of a physical iPhone that no browser can show: the Person checks it by hand.

## Further Notes

- The coverage of an old name is wide: many unit tests and Playwright flows search for Interrupt, Note,
  Open image, Remove image and the viewer's buttons. They change together with the code, and the flow
  catalog is updated in the same change.
- The three earlier Codex mocks and all earlier sketches were deleted and are not references.
- The mocks were hand-written from the source and the gx theme files, not compared with the running
  app. Where a mock and the app differ in a computed style, the mock's rules in this spec win.
