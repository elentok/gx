# Conversation timestamps in the web chat

## Problem Statement

A Person reading a conversation in the web UI cannot tell when a message was sent. A chat can run for hours or span days, and an agent often works while the Person is away. The Person cannot tell "this reply came 5 minutes ago" from "this came yesterday", cannot match a message to a commit or a CI run, and cannot see where a new day began. Every chat message already carries its send time on the wire, but no web component shows it.

## Solution

Look A, approved in the prototype (`02-chat-timestamp-look.html`):

- Each message has a small round time pill. It is hidden at rest. It shows on hover, on keyboard focus and on tap. The pill reads `HH:mm` (24 hour, local zone). The full time (`Tue 15 Dec 2026, 17:42:08`) is the message's tooltip and its accessible name.
- A centred day divider (`Today`, `Yesterday`, then `Mon 14 Dec`) sits before the first message of each day.
- A folded tool-call group shows the first call's time in its pill.
- A message with no valid time shows nothing, and does not disturb the dividers.
- The messages add exactly one Tab stop in total. Links and buttons in the log keep their own Tab stops. Up, Down, Home and End move focus between timed messages.
- The Agents page chat, the Subagent page and the Design page chat all get this from the one shared renderer, with one rule for every page: an entry takes part in dividers and gets a pill when it renders something. The Design page hides tool calls but still shows the finished-subagent lines of a tool run, so such a run gets a divider and a pill there. A tool run that renders nothing gets none.
- The gap between rows of the chat log grows from 12 px to 24 px, so the pill fits above its message. The gap applies to every row, so the rhythm stays even.
- Times are static. Nothing ticks. There is no server change and no TUI change.

## User Stories

1. As a Person reading an Agents page chat, I want to see when a message was sent, so that I can tell fresh messages from old ones.
2. As a Person, I want the time hidden until I hover a message, so that the chat stays calm and uncluttered.
3. As a keyboard user, I want the messages to add one Tab stop, not one per message, with the arrow keys moving between messages and the focused message showing its time, so that I do not need a mouse and do not have to Tab through every message.
4. As a Person on a phone, I want to tap a message to see its time and tap elsewhere to hide it, so that touch has no hover gap.
5. As a Person on a phone, I want the time pill to cover none of the message text, so that I can read every line while I see the time.
6. As a Person, I want the time as a clock time like `17:42`, so that I can match it to commits and CI runs, not "5m ago".
7. As a Person, I want the clock in 24-hour form in my own time zone, so that it matches my watch.
8. As a Person, I want the full date and time with seconds in a tooltip, so that I can get the exact moment when I need it.
9. As a screen reader user, I want each message to announce its full send time, so that I get the same information as a sighted Person.
10. As a Person reading a chat that spans days, I want a divider at each day change, so that I see where a new day began.
11. As a Person, I want dividers to read `Today`, `Yesterday`, then `Mon 14 Dec`, so that recent days are plain and old days are exact.
12. As a Person, I want the year on a divider only when it is not the current year, so that dividers stay short.
13. As a Person, I want a divider label fixed to the message's own day, so that it does not drift with the clock while the agent works.
14. As a Person, I want a folded tool-call group to show the time of its first call, so that I can see when that run started.
15. As a Person, I want a message with no valid time to show no pill and no tooltip, so that I never see a bogus date such as year 1.
16. As a Person, I want a message with no valid time to leave the other dividers and pills unchanged, so that one bad line does not break the chat.
17. As a Person using the Design page, I want the same look as the Agents page, so that I learn it once.
18. As a Person using the Design page, I want a tool run to get a day divider and a pill only when it shows something there (its finished-subagent lines), and tool calls to stay hidden, because that page hides tool calls.
19. As a Person opening a subagent's page, I want the same timestamps as the parent chat, so that I can follow the subagent's timeline.
20. As a Person who opens "Show earlier messages", I want dividers and pills on the older messages too, so that the history reads like the rest.
21. As a Person, I want the `Context compacted` and `Turn interrupted` rows to keep their look and carry no time, so that the existing signals stay clear.
22. As a Person, I want a divider look distinct from those two rows, so that I do not mix a day change with a compaction.
23. As a Person, I want the chat to look the same as before when I do not hover or tap, apart from the day dividers and a wider gap between rows of the chat log (24 px, not 12 px), so that the feature adds little noise.
24. As a developer, I want one pure formatter for the clock, the full time and the day label, so that all chat views agree and the rules are unit tested.
25. As a Person, I want a message whose time is in the future (clock skew) to read sensibly, so that I never see `Today` on a day that is not today.

## Implementation Decisions

### Scope and data

- All three web chat views draw messages through one shared renderer: the Agents page chat, the Subagent page and the Design page chat. The work is in that renderer and one new formatter. No page gets its own copy.
- No server, wire or generated-type change. Each chat message already has `at` (an RFC 3339 string). The TUI Watch modal and CLI chat output are out of scope.
- A tool-call group's `at` is the first call's time. The wire carries no other time for a group.

### Time formatter

A pure module with no React and no clock of its own: the caller passes "now". The implementer picks the module and function names. For a message's `at` string it yields:

- the **clock**: `HH:mm`, 24 hour, zero padded, local zone, no seconds;
- the **full time**: `Tue 15 Dec 2026, 17:42:08` (weekday, day, month, year, 24-hour time with seconds), local zone;
- the **day key**: the local calendar day, to compare two messages;
- the **day label** for a divider: `Today` when the message's day is the same local day as "now", `Yesterday` when it is the day before, otherwise `Mon 14 Dec` (weekday, day, month), with the year added (`Mon 14 Dec 2025`) only when the message's year is not the current year.
- **Future times.** A message on a future day gets the dated form (`Thu 17 Dec`, with the year when it is not the current year), never `Today`. A message later today than "now" still gets `Today` and its clock as usual.

Rules:

- Weekday and month names are fixed English words, built by hand and not by `Intl`, so the output does not change with the browser locale or ICU version. The webui already holds such name lists for another time helper; share them, do not copy them (the implementer picks how).
- The day label derives from the message's own day, not from the message's age. It is computed when the chat renders and is never re-computed on a timer. A `Today` label can therefore stay until the chat next renders after midnight. This is accepted.
- **No valid time.** An `at` is not valid when it does not parse, or when it is the Unix epoch or earlier. The Go zero time is serialized as `0001-01-01T00:00:00Z`, and a bad or missing transcript timestamp becomes that value, so it must count as "no time". The formatter returns nothing for such a value.
- The formatter does not use relative words such as "3m ago". There is no live update.

### Time pill

- The pill shows the clock. It is a `time` element with the ISO value as its `datetime`, hidden from assistive technology (the message carries the accessible name).
- It sits right-aligned above its message, in the gap between rows, with its bottom edge on the message's top edge. It does not overlap any message text. This replaces the prototype's placement, which straddled the top edge and covered the last words of the first line of a full-width reply at 390 px.
- The gap between rows of the chat log grows from 12 px to 24 px, on every width. It applies to every row of the log column: messages, day dividers, the "Earlier messages hidden" note, the "Show earlier messages" button, Codex notices, the Subagent page prompt, result and Working rows, the Design page card and the switch line. The pill is about 20 px tall (an 18 px line plus a 1 px border on each side, as in the mock). It sits in the gap above its message, so it touches the text of neither neighbour.
- A day divider always precedes the first timed message, so the first pill never sits above the top edge of the scroll area.
- A prompt, a command, an agent text reply, a command output and a tool run each get a pill when they are shown and have a valid time. `Context compacted` and `Turn interrupted` never get one. An entry that renders nothing (an agent text with no text, or a tool run with nothing to show) gets none.
- A tool run on a page that hides tool calls (the Design page) is shown only when it has finished-subagent lines, which that page renders. Then it gets a pill with the run's first call time, like a tool run on the other pages. The tool calls stay hidden.
- It uses theme tokens only (the web UI's raw-style test fails otherwise). Beauty is a requirement: the pill is small, muted and quiet.

### Show and hide

- Hover (on a device that can hover), keyboard focus and tap show the pill. At rest it is hidden. Nothing is always visible.
- The messages add exactly one Tab stop in total, with a roving tabindex: the roving message is the last-focused timed message, else the newest timed message. That stop sits at the message's own place in DOM order. Links and buttons in the log (reply links, the tool group summary, subagent links, "Show earlier messages", the Design page card, the switch line) keep their own Tab stops in DOM order, as today. Up and Down move focus to the previous and next timed message, Home and End to the first and last. These keys act only when focus is on a message itself, not on a link or summary inside it. Messages with no valid time are skipped. The focused message has a visible focus ring and shows its pill.
- When the roving message is no longer shown (the 60-entry window drops it, `/clear`, an archive swap), the newest shown timed message becomes the Tab stop. When the focused message unmounts, focus moves to the nearest timed message still shown.
- A tap toggles the tapped message's pill. A tap elsewhere hides it. At most one pill is shown by tap at a time. A tap that ends a text selection, or lands on a link or a button inside the message, does not toggle the pill. The implementer picks the mechanism (state in the renderer, or a CSS rule plus a state flag). A touch screen must not keep a pill stuck on from emulated hover.
- Tapping the summary line of a tool group still opens and closes the group.
- The pill element is always in the DOM and hidden by style (not mounted on demand), so tests and the 390 px check can read it.

### Accessible name and tooltip

- A timed message has the full time as its `title` (the tooltip) and as its accessible name, in the form `Sent <full time>`. Because a plain block has no reliable accessible name, the message takes the `group` role. The implementer picks any equivalent that gives a focusable message a valid name.
- A message with no valid time gets no `title`, no accessible name from this feature, no place in the messages' Tab stop or arrow-key order, and no pill.

### Day dividers

- A divider is a centred label flanked by two lines, placed before a timed entry whose day differs from the previous timed entry's day, and before the very first timed entry that is shown. With "Show earlier messages" closed, the first shown timed entry gets one, even if it is not the first of its day.
- Only entries that are shown take part: an entry that renders nothing neither gets a divider nor moves one. This is one rule for every page. A tool run that shows finished-subagent lines on the Design page is a shown entry: it takes part in the day comparison and can get a divider. A tool run that renders nothing there is skipped.
- Entries with no valid time are skipped: they get no divider and do not change which day is "current".
- `Context compacted` and `Turn interrupted` carry a time on the wire. A valid time on one of them takes part in the day comparison (so a divider can come before it), but it shows no pill.
- A divider is not the `separator` row. It keeps a look distinct from `Context compacted` and `Turn interrupted`, which stay as they are today. Give the divider a role that does not confuse a screen reader with the existing `separator` rows (the implementer picks).

### Sample texts

The stored mock holds no `data-mock-sample` element, so there is no sample-text block. Its conversation text (the retry on a client) is only a demonstration.

## Testing Decisions

A good test checks what a Person sees and what a screen reader reads: the pill text, the tooltip, the dividers, the order of rows. It does not check class names or the formatter's internals through the DOM.

Seams:

- **Formatter, pure.** Unit tests of the clock, full time, day label and the "no valid time" rule. Reason: it has all the rules and is a pure function, so tests are fast and need no DOM. Use local-zone date constructors, so the tests pass in any time zone. Cover: same day, yesterday, an older day this year, an older year, midnight edges (23:59 and 00:00), the Go zero time, an unparsable string, the epoch, a message on a future day (`Thu 17 Dec`), a message later today than "now" (`Today` and its clock).
- **The shared renderer (`ChatMessages`), rendered with a chat of messages.** One seam covers the three pages, because they share it. Reason: it is the highest existing seam that holds all the behaviour: pills, tooltips, accessible names, dividers, the tool-group time, `showTools` off (a tool run with finished-subagent lines gets a divider and a pill; one that renders nothing does not), a message with no time, the "Show earlier" window, the tap toggle, the roving tabindex and arrow keys (the arrow keys do nothing when focus is on a link or summary inside a message; the log's links and buttons keep their own Tab stops; when the roving message is no longer shown, the newest shown timed message becomes the Tab stop; when the focused message unmounts, focus moves to the nearest timed message still shown). The Design page cases are firm: a tool run with a finished-subagent line that is the first entry of a day gets that day's divider, and a tool run with nothing to show that is the only entry of a later day gets no divider for that day. Pass a fixed "now" through the renderer's inputs so tests do not depend on the real clock (the implementer picks how). One test renders the same chat with "now" two days later: a message keeps its own day's label (`Yesterday` becomes `Mon 14 Dec`, never a shifted day).
- **Real browser, 390 px and hover.** Hover, focus ring and geometry cannot run in jsdom. They are checked in the Verification section against a temporary gx server with `gx-ui-check`. This is on demand and not part of CI.

Prior art: the chat links test (`ChatCoreLinks.test.tsx`) renders `ChatMessages` with a message builder, and the time-helper test of the epic card (`cardTime.test.ts`) is the example for a pure time formatter test. Existing chat tests build messages with `at` set to the current time, so every message is today: after the change each such chat gets a `Today` divider. Update the tests that count rows or separators.

No Go test is needed: the server does not change.

## New e2e flows

New e2e flows: 0

The behaviour is covered by vitest at the shared renderer and the pure formatter. The one thing jsdom cannot see (real hover, focus and 390 px geometry) is a check for a verify run, and does not need a permanent Playwright flow.

## Verification

A verify ticket needs a chat whose transcript spans several days and holds a tool run, a `Context compacted` row, a `Turn interrupted` row, and one line with no `timestamp`. No fixture scenario is known to hold this. Write one (the implementer picks its name): a Claude chat on the Agents page with a Design session on a map and a subagent page, all with transcript lines that carry `timestamp` values, plus a line with no `timestamp`. The scenario must hold:

- Lines from yesterday and today, stamped from the local start of today and of yesterday (relative to the run's clock). Today's lines are at or after 00:00 and not after now.
- A line from a day before yesterday in the current year, and a line from a previous year.
- More than 60 entries in the Agents chat, where the entries cut by the window start on an earlier day than the first shown entry, so "Show earlier messages" is exercised.
- On the Design session, a tool run with a finished-subagent line that is the first entry of a day, and a tool run with nothing to show that is the only entry of a later day.

The Verification run pins the browser and the fixture to one named time zone, UTC, so the clock and day checks are the same on every machine.

Reading a message's time (stories 1 to 4, 6 to 9)
- Flow-catalog flows: none cover chat times. Run the `agents-session` flows to confirm the chat still renders.
- Checks: on the new scenario's Agents page chat, hover a reply: the pill shows `HH:mm` in the browser's time zone (UTC in this run), and the tooltip reads like `Wed 16 Dec 2026, 09:12:31`. Press Tab from the control before the log and count the stops until the control after it: Tab visits the log's links and buttons (reply links, the tool group summary, subagent links, "Show earlier messages") plus exactly one message, the newest timed message when none was focused yet. When focus is on that message, its pill shows and a focus ring is visible. With focus on a message, Up and Down move to the previous and next timed message, Home to the first and End to the last, skipping the message with no time; the focused message shows its pill, and a later Tab back into the log lands on the message that was last focused. With focus on a link or summary inside a message, the arrow keys do not move focus. The renderer tests cover the roving message leaving the DOM (the newest shown timed message becomes the Tab stop) and the focused message unmounting (focus moves to the nearest timed message still shown). The message's accessible name is `Sent <full time>`. Move the pointer away: the pill hides. On a touch emulation, tap a message: its pill shows; tap a second message: the first hides and the second shows; tap the page background: all hide.
- New flows or scenarios to write: the scenario above.
- Mock states: see the Mock states line `agents-page`.

No text covered on a phone (story 5)
- Flow-catalog flows: none.
- Checks: at a 390 px width, on the new scenario's Agents page chat, read the gap between two neighbouring rows of the chat log: it is 24 px. Show the pill of every row type in turn (first prompt, a full-width reply, a tool group, a reply right after a divider). In each case the pill's box (about 20 px tall) lies inside the gap above its message and overlaps no text box of its own message or of its neighbours. Read the text boxes from the page, not by eye.
- New flows or scenarios to write: the scenario above.
- Mock states: see the Mock states line `phone`.

Day dividers (stories 10 to 13, 20)
- Flow-catalog flows: none.
- Checks: on the new scenario's Agents page chat, a divider reads `Yesterday` before the first message of yesterday and `Today` before the first message of today, and there is no other divider between messages of the same day. The divider for the day before yesterday this year reads like `Mon 14 Dec` (no year), and the divider for the previous-year line reads like `Sun 15 Jun 2025` (with the year; the weekday and year follow the run's clock: 15 June of the previous year); the check names both labels. With the chat window cut (more than 60 entries, the cut entries starting on an earlier day than the first shown entry), "Show earlier messages" adds dividers for the older messages. A renderer test with a fixed "now" two days later shows that a message keeps its own day's label: `Yesterday` becomes `Mon 14 Dec`, never a shifted day.
- New flows or scenarios to write: the scenario above.
- Mock states: see the Mock states line `agents-page`.

Tool-group time (story 14)
- Flow-catalog flows: none.
- Checks: on the new scenario's Agents page chat, a tool group's pill shows the time of its first call, and the group still opens and closes when its summary is tapped.
- New flows or scenarios to write: the scenario above.
- Mock states: see the Mock states line `agents-page`.

No valid time (stories 15, 16)
- Flow-catalog flows: none.
- Checks: on the new scenario's Agents page chat, the message whose line has no `timestamp` has no pill, no tooltip and no divider. The rows before and after it still show their pills and the same dividers. No row anywhere reads `0001` or `1 Jan`.
- New flows or scenarios to write: the scenario above.
- Mock states: see the Mock states line `agents-page`.

Design page and Subagent page (stories 17 to 19)
- Flow-catalog flows: the `design-page` flows, to confirm the Design page chat still renders.
- Checks: on the Design session of the new scenario, a reply shows its pill on hover and dividers appear as on the Agents page. No tool calls and no folded tool group appear. The tool run with a finished-subagent line is the first entry of a day: it shows that line, gets that day's divider and shows a pill with the run's first call time. The tool run with nothing to show is the only entry of a later day: it has no pill, and no divider appears for that day. The renderer test covers both. Open the subagent page: messages show pills and dividers the same way.
- New flows or scenarios to write: the scenario above.
- Mock states: see the Mock states line `design-page`.

Existing rows unchanged (stories 21 to 23)
- Flow-catalog flows: the `agents-session` flows, including the one on the `agents-interrupted` scenario that checks `Turn interrupted` rows.
- Checks: `Context compacted` and `Turn interrupted` rows look and read as before and show no pill. With no hover or tap, the only new elements on screen are the day dividers, and the only change in spacing is the gap between rows of the chat log, now 24 px.
- New flows or scenarios to write: the scenario above.
- Mock states: see the Mock states line `agents-page`.

Formatter (story 24)
- Flow-catalog flows: none.
- Checks: `make web-test` runs the formatter's unit tests and the renderer tests and they pass.
- New flows or scenarios to write: none.

Future times (story 25)
- Flow-catalog flows: none.
- Checks: the formatter unit tests cover a message on a future day (`Thu 17 Dec`, not `Today`) and a message later today than "now" (`Today` and its clock). No browser check.
- New flows or scenarios to write: none.

**Mock states**

- `$(gx tickets root)/conversation-timestamp/mocks/02-chat-timestamp-look.html`, `agents-page`, 720 px, fixture scenario: the new scenario above, Agents page chat; parts: `chat`, `day-divider-1`, `day-divider-2`, `prompt`, `reply`, `tool-group`, `time-pill`, `compacted`, `interrupted`.
- `$(gx tickets root)/conversation-timestamp/mocks/02-chat-timestamp-look.html`, `design-page`, 720 px, fixture scenario: the new scenario above, Design session chat; parts: `chat`, `day-divider-1`, `day-divider-2`, `prompt`, `reply`, `subagent-line`, `time-pill`, `compacted`, `interrupted` (no `tool-group`: the Design page hides tool calls; `subagent-line` is a finished-subagent tool-run row with its pill). The state shows the 24 px gap, the pill above its message and one `tabindex` message.
- `$(gx tickets root)/conversation-timestamp/mocks/02-chat-timestamp-look.html`, `phone`, 390 px, fixture scenario: the new scenario above, Agents page chat; parts: `chat`, `day-divider-1`, `day-divider-2`, `prompt`, `reply`, `tool-group`, `time-pill`, `compacted`, `interrupted`.
## Self-decided design questions

- **Where does the pill sit?** Choice: above the message, right-aligned, in the gap. Reason: the mock's pill straddles the message's top edge and covers the last words of the first line of a full-width reply at 390 px. This is a mock defect.
- **What counts as "no valid time"?** Choice: an `at` that does not parse, or that is the Unix epoch or earlier. Reason: the Go zero time (`0001-01-01T00:00:00Z`) is what a bad or missing transcript timestamp becomes, and the epoch cutoff also catches other near-zero junk values. No real chat line is that old.
- **What gives a message its accessible name?** Choice: the `group` role with the name `Sent <full time>`. Reason: a plain block has no reliable accessible name, and a focusable message needs one. The implementer may pick an equivalent.
- **What happens to a `Today` label after midnight?** Choice: it stays until the chat next renders. Reason: times are static and nothing ticks, so no timer is added. A stale label costs little and the next render fixes it.

## Out of Scope

- The TUI Watch modal and CLI chat output (`gx agent`, `claude session tail`).
- A time range or a duration on a tool group (the wire carries only the first call's time).
- Gap markers after a pause, and an always-visible clock on every message (research patterns C and E). They may come later as a setting.
- Relative labels ("3m ago") and live ticking.
- Any server, wire or generated-type change.
- A setting for 12-hour time or for another zone. The clock is 24-hour and local.

## Further Notes

- The research of map ticket 01 (branch `research/chat-timestamp-patterns`) found that a hover-only time is hard to find. The Person chose Look A anyway, with dividers and a tap toggle to ease that. A later setting for an always-visible time stays open.
- A Codex desktop bug moved a day label with the clock. This spec binds each label to the message's own day for that reason.
- The stored mock was replaced by map ticket 04 (the Person approved it). It shows the 24 px gap, the pill above its message, one `tabindex` message, and a `subagent-line` part in `design-page`. The Mock states lines describe it.
- The prototype's two rejected looks (a clock under each message, and gap markers only) were never stored.
