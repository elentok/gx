# conversation-timestamp/01: how chat products show message times

Ticket: `gx:conversation-timestamp/01`. Branch `research/chat-timestamp-patterns`. No product code was changed.
Research date: 2026-12-16. Product behaviour changes fast; versions are named where a source gives one.

How to read the evidence. Each fact has one of three source grades:

- **First-party doc or source**: a vendor doc page, or the vendor's own source code. Strongest.
- **User report**: a GitHub issue or forum post that describes what a product shows. It is accurate for
  that user's version, but the vendor did not write it. Marked "(user report)".
- **Not confirmed**: no primary source found. Marked plainly. Where I looked is named.

## Answer

- Nobody has settled on one pattern. Products that show times at all use a mix: a small clock time
  on or near each message, a day divider when the date changes, and a duration on the agent's work.
- The coding agents (Claude Code, Codex, OpenCode) show the **end time and duration of a turn**, not
  the send time of each message. Per-message send time is the most requested missing feature in all
  three trackers.
- Chat products with a human-style transcript (Teams, Codex desktop, OpenCode desktop) use **day
  dividers plus a time per message**.
- Published guidance (Material, GitHub's `relative-time` element, Slack's date tokens) agrees on:
  relative words only for the recent past, an absolute date after that, local time zone, and the
  full time on hover. No guidance was found that is written for chat transcripts specifically.
- For gx, recommend: **day dividers + gap markers + an absolute time on every message (visible on
  hover and keyboard focus) + a time range on each folded "N tool calls" entry**, all from one
  shared formatter. Details in "Patterns that fit gx".

## 1. Per product

### Claude Code (CLI, VS Code, desktop Code tab)

Time shown on messages:

- **CLI, normal view: no time on messages.** (user report) Issue
  [#44763](https://github.com/anthropics/claude-code/issues/44763) (opened 2026-04-07, 45 comments,
  open) asks for "a timestamp next to each user prompt and assistant response".
  Many duplicates exist, for example [#54176](https://github.com/anthropics/claude-code/issues/54176)
  and [#46657](https://github.com/anthropics/claude-code/issues/46657).
- **CLI, transcript viewer (Ctrl+O): a timestamp and the model on each assistant message.**
  (first-party doc) [Interactive mode, `Ctrl+O` row](https://code.claude.com/docs/en/interactive-mode):
  "Shows detailed tool usage and execution, with a timestamp and the model used on each assistant message."
- **CLI, end of every turn: "Cooked for 1m 6s · done 6:05 PM".** (first-party doc)
  [`showTurnDuration`](https://code.claude.com/docs/en/settings-reference#showturnduration), default `true`.
  The clock is the time the turn finished.
- **Format control.** (first-party doc) [`timeFormat`](https://code.claude.com/docs/en/settings-reference#timeformat)
  accepts `auto`, `12-hour`, `24-hour`, `24-hour-utc`, or a strftime pattern, and applies to the turn
  message and the transcript viewer. In the transcript viewer "the pattern is the whole timestamp, so
  add date directives when you want the date there". A `timeZone` setting exists too.
- **VS Code extension: per-message times exist and are on by default.** (first-party doc)
  [`showMessageTimestamps`, default `true`, v2.1.284](https://code.claude.com/docs/en/vs-code-settings#appearance-settings):
  "Show when each message was sent. With the New Look setting on, most timestamps appear on hover".
  So Anthropic's own pattern here is hover-first.
- **Desktop Code tab: hover time plus a relative label under replies.** (user report)
  [#112982](https://github.com/anthropics/claude-code/issues/112982): "the footer of a reply shows a
  relative time label, for example '3 minutes ago', next to the copy, fork, pin and read-aloud buttons."
  It asks for a switch to hide it, and suggests a three-way choice: relative, clock, off.
  [#111320](https://github.com/anthropics/claude-code/issues/111320) (macOS and iOS): hover shows an
  approximation "like '14 hours ago'", but the user needs the clock time "like in 19:42" to match code
  changes; on iOS a swipe left shows a time once per block of answer. The same issue asks for a
  last-read marker.
- **Desktop Code tab: no dates or day dividers.** (user report)
  [#102406](https://github.com/anthropics/claude-code/issues/102406) (Windows): "the conversation
  transcript shows no dates and no times". Asks for a date divider before the first message of each
  calendar day and a clock time on each prompt and reply ("Visible at all times would be best; on hover
  at least"). Context: sessions that "continue over several days".
  [#111413](https://github.com/anthropics/claude-code/issues/111413) asks for day separators and a
  sticky date header "like WhatsApp or Telegram".
  [#117671](https://github.com/anthropics/claude-code/issues/117671) asks for "KakaoTalk-style" date
  dividers (opened 2026-12-16; I did not read its body).

Gap markers (user request): [#67655](https://github.com/anthropics/claude-code/issues/67655) (closed)
asks for markers "like iOS Messages", "periodic markers when there's a meaningful gap", and says a
timestamp on every line "would be noisy". Proposed: a faint divider when more than N minutes pass.
Other options in that issue: always-on inline times and a toggle.

Live update: the relative label ("3 minutes ago") exists in the desktop app. Whether it re-renders on
a timer is **not confirmed**: the issues do not say, and the desktop app is closed source.

Tool-call timing: **not confirmed as a UI feature.** The transcript viewer shows the assistant
message timestamp (above). The hook input has a `duration_ms` for tool execution
([hooks reference](https://code.claude.com/docs/en/hooks), "Tool execution time in milliseconds"), so
the data exists for hooks, but I found no doc that says the UI shows it per tool call. A user asks for
"wall-clock timestamps on each message/tool call row" in
[#69032](https://github.com/anthropics/claude-code/issues/69032) (closed).

Data exists, UI does not: (user report) [#54176](https://github.com/anthropics/claude-code/issues/54176):
"`history.jsonl` already stores timestamps per message, so the data exists — just needs UI rendering".

### claude.ai (web)

- **Not confirmed from a primary source.** I searched Anthropic's help centre (support.claude.com) and
  found no article about message times. The only statement is secondhand: a user in
  [#53930](https://github.com/anthropics/claude-code/issues/53930) writes "ChatGPT and Claude.ai (web)
  show timestamps on hover". Treat that as unverified. It contradicts the ChatGPT forum evidence below.
- The same issue lists Manus as showing "a timestamp label in the right margin of each message" (user
  report, also unverified).

### OpenAI Codex (CLI)

- **End-of-turn footer with duration and completion time.** (first-party source)
  `codex-rs/tui/src/history_cell/separators.rs` at tag
  [`rust-v0.174.0`](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/tui/src/history_cell/separators.rs),
  struct `FinalMessageSeparator`. Its doc comment: "The timestamp records when the turn actually
  finished, including when restored from history. Times use the host's clock preference; other local
  days include the date and other years the year."
  The label code builds `Worked for 1h 2m 3s • <time>`. Time rules: same day: clock only; same year:
  `%b %-d at <clock>`; older: `%b %-d, %Y at <clock>`. Rendered dim. Parts are joined with ` • `.
- Example output (user report) [#47676](https://github.com/openai/codex/issues/47676): `Worked for 1m 11s · 6:47 PM`.
  The same issue asks for config switches to hide the time or force 12/24-hour.
- **The display date is fixed when the cell is made**, "so crossing midnight cannot invalidate cached
  heights" (same source file). So Codex CLI footers are static text, not live.
- **Tool calls are folded and carry only totals, not times.** `runtime_metrics_label` in the same file
  adds `Local tools: N calls (duration)` and `Inference: N calls (duration)`. Issue
  [#66025](https://github.com/openai/codex/issues/66025) (open) says `tui.collapse_turn_details` is now
  on by default, and that folding moved the completion time above the response where copy does not
  include it. It shows that users copy the time out of the transcript to track what they have handled.
- **No per-message time in the CLI.** (user report)
  [#27203](https://github.com/openai/codex/issues/27203): asks for host-side timestamps "before every
  output block" because "the existing final 'Worked for ...' line is useful but not enough to
  reconstruct timing across multiple assistant updates, tool blocks, compaction, or resumed turns".
  It also warns that a time written by the model can be wrong, so show a host-clock time, not model text.
- **Per-item times exist in live events but not in history.** (user report that reads the generated
  protocol) [#46926](https://github.com/openai/codex/issues/46926): `item/started` carries
  `startedAtMs` and `item/completed` carries `completedAtMs`, and `Turn` has `startedAt`/`completedAt`,
  but "Historical `ThreadItem` values lack general per-item timestamp fields".

### OpenAI Codex (desktop app, VS Code extension, web)

- **Desktop app: a centred day-style divider above each request, plus a per-message time.**
  (user report) [#66406](https://github.com/openai/codex/issues/66406): "the centered 'Today' timestamp
  above my request showed the current time while Codex was working. The message's own timestamp showed
  when I sent it. When the run finished a minute later, the divider had advanced by another minute".
  This is a bug report about a **live-updating label showing the wrong time**: a divider that should be
  fixed to the send time moved with the clock. Lesson for gx: bind a time label to the message, never to
  "now".
- **VS Code extension: weekday plus clock per message.** (user report)
  [#35002](https://github.com/openai/codex/issues/35002) shows `Thursday 3:42 PM` on messages. An older
  request, [#5148](https://github.com/openai/codex/issues/5148) (2025-10-13, open), asked for a time on
  each message "to see roughly how long each request took".
- **Thread lists show relative times.** (user report)
  [#49895](https://github.com/openai/codex/issues/49895): "The thread hover card currently shows a
  relative time such as `14h`". The request asks that times update "while the app is open" and that the
  full date stay on hover "and through an accessible label". A commenter asks to make clear whether the
  time means last message or real agent activity "especially for long-running tasks".
  [#57842](https://github.com/openai/codex/issues/57842) shows the same trap: one list showed creation
  age (`14h`) while latest activity was 2h43m ago.
- **Codex web (chatgpt.com/codex): not confirmed.** I found no doc or issue that describes message times
  there.

### OpenCode

- **TUI, release 1.x: a `/timestamps` toggle that shows message creation time.** (user report)
  [#49742](https://github.com/anomalyco/opencode/issues/49742) shows the toggle in the command palette
  (Ctrl+P) in v1.18.31. [#42498](https://github.com/anomalyco/opencode/issues/42498) names it
  (`session.toggle.timestamps`): "shows the message-level creation time under each message".
  [#35348](https://github.com/anomalyco/opencode/issues/35348) also calls it a "`/timestamps` toggle".
- **TUI, v2: the toggle is gone.** (user report) [#49742](https://github.com/anomalyco/opencode/issues/49742):
  "in CLI v2.0.8, it's missing". I read `packages/tui/src` at commit `08d864534b9e` (main, 2026-12-16)
  and found no message-timestamp toggle there, which matches the report. (first-party source)
- **TUI, v2 assistant footer: agent, model, turn duration.** (first-party source)
  `packages/tui/src/routes/session/index.tsx` lines 2425-2441 render
  `Agent · model · <Locale.duration>` plus optional tokens/s and "interrupted". Duration only, no clock.
- **Multi-step run: one footer, under the last message only.** (user report)
  [#53192](https://github.com/anomalyco/opencode/issues/53192): "a prompt that runs several tool-call
  turns shows one footer, under the final message, with one number: the time since the prompt".
  It proposes opt-in `turn_timing` with `time` and `duration`, time shown as time of day if today, else
  date plus time (`10/4/2026 11:26 PM`). A PR (#62530) is said to add `session.timestamps` and
  `session.date_format` (as quoted in #62857; I did not open the PR).
- **Per-part timing exists in the data.** (user report)
  [#42498](https://github.com/anomalyco/opencode/issues/42498): "Parts already carry `time.start`/`time.end`
  in the protocol". It asks for a start time on thinking blocks and tool calls "to detect stalls: see
  that a tool call has been running since 3:41 PM without output". Linked: #22144 (timestamp and
  duration on tool blocks, closed, "no implementation landed").
- **Desktop app: send time is hidden in a menu.** (user report)
  [#62857](https://github.com/anomalyco/opencode/issues/62857) (Desktop 2.2.0 to 2.2.6): "User messages:
  no time is rendered anywhere in any released tag"; on the dev branch the chevron menu shows "Today,
  HH:mm" then date plus time; assistant messages show only the turn duration.
  [#65958](https://github.com/anomalyco/opencode/issues/65958): the meta line is `opacity: 0` on hover-
  capable devices, "so reading a long session afterwards turns into an interaction exercise: one hover
  and one menu per message, and no way to scan the chronology at all".
- **Live update:** not documented. Not confirmed.

### ChatGPT (web)

- **No per-message time.** (user report, OpenAI community) Thread
  [Timestamps for chats in ChatGPT](https://community.openai.com/t/timestamps-for-chats-in-chatgpt/440107)
  started 2023-03-15; a 2024-03-10 reply says timestamps "are just not displayed in the Chat GPT
  interface"; another says chats are grouped "into day, week, months" in the sidebar but wants
  time-of-day on each message. A 2026-04-04 post
  ([thread 1378510](https://community.openai.com/t/feature-request-message-timestamps-in-chat-uiproblem/1378510)):
  "There is currently no way to view when individual messages were sent within a conversation."
- **OpenAI's reply (first-party, a support account on the forum):** 2026-04-10, "pass it along
  internally", no timeline. 2026-09-08 on
  [thread 1389662](https://community.openai.com/t/feature-request-show-date-and-time-on-each-chatgpt-message/1389662):
  "pass along the request" for optional per-message timestamps and day separators, "No timeline to share."
- **What users asked for.** Thread 1389662 (2026-08-09): time on each message "like LINE", example
  `2026/08/09 10:13`, a visible divider such as "— August 10, 2026 —", shown "in a subtle way", or as an
  option. Thread 1378510: reach it via "a three-dot menu, long press, or optional toggle in settings".
- I could not confirm a hover time in ChatGPT web. The forum threads describe none.
  Relative time in the sidebar chat list: not confirmed.

### Slack

- **Time zone and clock (first-party doc).** [Manage your time zone preferences](https://slack.com/help/articles/219889247-Manage-your-time-zone-preferences):
  "Your messages will always be time stamped with your computer's time zone."
  [Change how messages are displayed](https://slack.com/help/articles/213893898-Change-how-messages-are-displayed):
  the "Show times with 24-hour clock" preference (Messages & media, Additional options).
- **Date tokens for apps (first-party doc).** [Formatting message text](https://docs.slack.dev/messaging/formatting-message-text/),
  the `<!date^...>` command: `{date_pretty}` "uses 'yesterday', 'today', or 'tomorrow' where
  appropriate"; `{time}` shows `6:39 AM` or `06:39` per client clock setting; `{ago}` shows "3 minutes
  ago"; the year is omitted "when the date is less than six months from the current date". This shows
  Slack's own rules: words for today and yesterday, an absolute date after that, year only when needed.
- **Hover time on messages, day dividers, grouping of consecutive messages: not confirmed.** I searched
  Slack's Help Centre and docs (articles on sending and reading messages, message display, time zones,
  message activity) and found no page that describes these. The behaviour is widely known from use but
  I have no primary source, so I do not state it as fact.
- Slack engineering/design: I found no published post on timestamp design. The `slack.engineering`
  design tag page lists none.

### Microsoft Teams (extra reference, not in the ticket)

- (first-party, Microsoft 365 Message Center [MC719656](https://mc.merill.net/message/MC719656), mirror;
  published 2024-02-27) "We are introducing date dividers to make it easier to scroll through past
  conversation history." Desktop: weekday if under a week old, else month and day, with year for
  earlier years. Mobile: "Yesterday" plus time.

## 2. Format and live update, side by side

| Product | Shown where | Format | Live? |
| --- | --- | --- | --- |
| Claude Code CLI | end of turn; transcript view (Ctrl+O) per assistant message | clock `6:05 PM`, `timeFormat` controls, can add date | static text (not documented live) |
| Claude Code VS Code | per message, "most on hover" with New Look | not documented | not confirmed |
| Claude desktop Code tab | hover time; relative label under reply | relative ("3 minutes ago") | not confirmed |
| Codex CLI | footer after final response | `Worked for 1m 11s • 6:47 PM`; date added if not today | static (date fixed at build) |
| Codex desktop | divider above request + message time | "Today" style + time | bug: divider advanced with clock |
| Codex VS Code | per message | `Thursday 3:42 PM` | not confirmed |
| OpenCode TUI v1 | toggle, under each message | not documented | not confirmed |
| OpenCode TUI v2 | footer, duration only | `Agent · model · 15.8s` | n/a |
| OpenCode desktop | menu, per message | `Today, 21:12` then date + time | n/a |
| ChatGPT web | not shown (user reports) | n/a | n/a |
| Slack | not confirmed | pretty tokens: yesterday/today, clock, `ago` | token only |

## 3. Tool calls and agent steps

- Codex CLI: totals for the turn only (`Local tools: N calls (duration)`), not per call. Per-item
  start and end are in live protocol events but not in saved history ([#46926](https://github.com/openai/codex/issues/46926), user report).
- OpenCode: parts carry `time.start` and `time.end`; the TUI does not render them (user reports #42498, #22144).
- Claude Code: hook input has `duration_ms` per tool call; no UI per-call timing confirmed.
- Nobody found shows a start-end range on a folded "N tool calls" group. Closest: Codex's folded turn
  shows one label with the time and total duration, and users complained when folding moved or hid it (#66025).
- The recurring user job: "see that a tool call has been running since 3:41 PM without output"
  (OpenCode #42498), i.e. stall detection, and "correlate with git commits / CI logs / deploys"
  (OpenCode #35348, Claude #44763). Both need an absolute clock time, not "5m ago".

## 4. What users ask for (links)

- Claude Code: [#44763](https://github.com/anthropics/claude-code/issues/44763) per-message times (45 comments);
  [#67655](https://github.com/anthropics/claude-code/issues/67655) gap markers, "iOS Messages";
  [#102406](https://github.com/anthropics/claude-code/issues/102406) day dividers + times, multi-day sessions;
  [#111320](https://github.com/anthropics/claude-code/issues/111320) exact `HH:MM`, not "14 hours ago", plus last-read marker;
  [#111413](https://github.com/anthropics/claude-code/issues/111413) sticky date header;
  [#112982](https://github.com/anthropics/claude-code/issues/112982) a way to hide the relative label;
  [#46657](https://github.com/anthropics/claude-code/issues/46657) a 12-hour, two-day session, "or time delta".
- Codex: [#27203](https://github.com/openai/codex/issues/27203), [#47676](https://github.com/openai/codex/issues/47676),
  [#66025](https://github.com/openai/codex/issues/66025), [#46926](https://github.com/openai/codex/issues/46926),
  [#5148](https://github.com/openai/codex/issues/5148); forum:
  [completion timestamps for every Codex run](https://community.openai.com/t/feature-request-show-completion-timestamps-for-every-codex-run/1393414) and
  [timestamps for each activity log entry](https://community.openai.com/t/feature-request-show-timestamps-for-each-codex-activity-log-entry/1398416) (titles only; I did not read these two).
- OpenCode: [#53192](https://github.com/anomalyco/opencode/issues/53192), [#42498](https://github.com/anomalyco/opencode/issues/42498),
  [#62857](https://github.com/anomalyco/opencode/issues/62857), [#65958](https://github.com/anomalyco/opencode/issues/65958),
  [#49742](https://github.com/anomalyco/opencode/issues/49742).
- ChatGPT: forum threads above (1378510, 1389662, 440107).
- Common wishes, in order of how often they appear: (1) a clock time on each message; (2) opt-in, so the
  screen stays calm; (3) absolute, not relative; (4) day dividers for multi-day work; (5) times on tool
  steps for stall and correlation use.

## 5. Published design guidance

- **Material Design (first-party, archived M1 page).** [Data formats, Date and time](https://m1.material.io/patterns/data-formats.html)
  (the M2 page, `m2.material.io/design/communication/data-formats.html`, did not render for me):
  - current day: time with uppercase AM/PM and no periods; on a 24-hour clock, no AM/PM;
  - "Approximate time rounds down to the largest and most recent date or time unit" (`3 days ago`);
  - "When approximate time isn't appropriate, display the specific date and/or time";
  - past: "display both date and time" (`Reminded Jan 5, 7:16 AM`); "Omit the time for events in the
    distant past" (`3 Jan`);
  - "Refer to yesterday or tomorrow in those terms"; use the weekday name within the upcoming week;
  - "Abbreviated numerical units, which remove the ':00,' are appropriate for timestamps" (`8 AM`).
  - Nothing in these pages is specific to chat. The M3 notifications page ([content design](https://m3.material.io/foundations/content-design/notifications))
    did not render, so I cannot confirm the notification timestamp rules I saw only in a search summary.
- **Apple HIG: no chat-timestamp guidance found.** I read [Labels](https://developer.apple.com/design/human-interface-guidelines/labels)
  (via its `.md` form). It covers watchOS date and timer text components only: "the system also updates
  the content without further input from your app." That is about live updating of date components, not
  chat. I also searched for Layout and date-format pages: only "locale-based date, time, and number
  formatting" appears as a requirement. The HIG "Messages for Business" page URL I tried returned 404.
  So: **no HIG rule found for message timestamps.**
- **GitHub's `<relative-time>` element (first-party source, README).**
  [github/relative-time-element](https://github.com/github/relative-time-element#readme):
  - "Formats a timestamp as a localized string or as relative text that auto-updates in the user's browser."
  - default `relative` format switches to an absolute date after a `threshold` of `P30D`;
  - `format=micro` (`1m`, `2w ago`) "can be difficult for users to understand, and can cause issues with
    assistive technologies. For example some screen readers (such as VoiceOver for mac) will read out
    `1m` as `1 meter`";
  - supports `data-prefers-absolute-time` and `time-zone`. It needs an ISO 8601 `datetime` attribute.
- **Slack date tokens** (above): words for today/yesterday, absolute otherwise, year only when needed.
- **Microsoft Teams date dividers** (above): weekday under a week old, else date.
- **assistant-ui `DaySeparator`** (first-party docs, a chat UI library):
  [day-separator](https://www.assistant-ui.com/elements/day-separator): "inserts a day header whenever
  the day changes and reveals each message's time on hover." It notes the list must already be in
  chronological order and that it suits compact history views, "not replacing the live thread".
  MUI X Chat has a similar `date divider` ([docs](https://mui.com/x/react-chat/display/date-divider/); title seen in search, page not read).
- Third-party writing on relative vs absolute time (Close's "ultimate guide to timestamps", PubNub) turned
  up in search. I did not read or rely on it; it is not a primary source.

## 6. Patterns that fit gx

gx facts used here (from the ticket, not re-verified in code): each web chat message has `at` (RFC 3339);
no component shows it; sessions can run hours or days; long tool runs fold into one "N tool calls" entry
(`webui/src/design/ChatCore.tsx`, folded-run summary around line 278; `SubagentPage.tsx` reuses it).
I did not check whether tool-call items inside a fold carry their own `at`.

**A. Time on hover and keyboard focus, on every message.**
`<time datetime="…">` with a short clock time in a muted style, revealed on hover and `:focus-within`,
full date and time in a tooltip or `title`.
- Fits: matches Anthropic's own VS Code default and assistant-ui; keeps the chat calm.
- Tradeoff: poor discoverability and no scanning. Users complain about it in Claude desktop (#111320) and
  OpenCode (#65958). No hover on touch. So do not ship A alone.

**B. Day dividers.**
A centred, muted divider ("Tuesday", "Dec 14", the year only if not this year) when the local date
changes between two messages.
- Fits: multi-day sessions are the case users ask for most (#102406, #111413); Teams and Codex desktop do it.
- Tradeoff: no time of day inside a long day, so an overnight run that never crosses midnight is still
  an unmarked wall. Needs the viewer's time zone, and the date must come from the message, not from "now"
  (the Codex #66406 bug).

**C. Gap markers.**
A faint marker with a clock time when the gap between two messages exceeds a threshold (for example
15 minutes), as in [#67655](https://github.com/anthropics/claude-code/issues/67655).
- Fits: agents run unattended; the interesting facts are "it waited 3 hours here" and "this came
  after lunch". It orients without a time on every line.
- Tradeoff: a threshold to choose and test; a gap marker can hide that a tool call was slow inside a
  fold. Can be combined with B so the two do not show the same text twice (day divider wins at midnight).

**D. A time range and duration on the folded "N tool calls" entry.**
Summary reads like "12 tool calls · 14:02 to 14:19 (17m)", from the first and last item times if the
payload has them, otherwise from the neighbouring messages' `at`.
- Fits: the fold hides the run, so the fold is where a stall or long step becomes visible. Codex
  shows turn totals and users still ask for more (#27203, #66025). OpenCode users ask for per-part start
  times to detect stalls (#42498).
- Tradeoff: needs `at` on each tool-call item. If the payload lacks it, this needs a server change, or
  the range is only approximate. A duration with no clock time cannot be matched to CI or commits.

**E. Always-visible inline clock time on each message turn.**
Small time at the message header, always shown.
- Fits: users want it for correlation (#111320, #44763), and "visible at all times would be best"
  (#102406).
- Tradeoff: noise on dense chats, including streams of short replies; Claude users asked to hide
  the relative label (#112982), and Codex users ask for it to be optional (#47676). Make it a setting,
  default to A + B + C + D.

**F. Format and live-update rules (applies to all of A to E).**
Use one shared formatter for all three views (Agents session chat, Subagent page, Design page chat).
- Same day: `14:02` in the viewer's locale clock. Yesterday or this week: weekday plus clock. Older:
  date plus clock. Older than the year: add the year. This is Codex's rule (source above), Material's and
  Teams' rules.
- Absolute times in chat bodies. Relative words ("3m ago") only for list and sidebar recency, where the
  label is about "last activity" and must say so (#57842, #49895).
- A static label never goes stale, needs no timer, and cannot show the wrong time (#66406). If a relative
  label is used anyway, update it on one shared ticker, keep the full time in a tooltip, and never use
  the `1m` micro form (screen readers read "1 meter").
- Use `<time datetime>` with an ISO value so screen readers and tests have a stable value. Show the time
  zone once (in the tooltip), as Slack stamps in the computer's time zone.

### Recommendation

Build B + C + A + D on one shared formatter and one `Timestamp` component. Order of value for gx:
D and C first (they answer "what happened while I was away" in agent runs), then B, then A. Show
absolute, locale clock time, static, with the full time in a tooltip. Add E later as an opt-in setting.
This is the correct design, not a stopgap: it follows the format rules in Material, Slack, Codex and
Teams, avoids the live-label bug in Codex, and solves the discoverability complaints about hover-only
times. If time is short, ship B + C + the tooltip first. Do not ship a relative-only label.

## 7. Not confirmed

- Slack: hover time, day dividers, consecutive-message grouping. No primary page found (Slack Help
  Centre and docs.slack.dev searched).
- claude.ai web: any message time behaviour. Searched support.claude.com and the Claude Code tracker; only a
  secondhand claim exists.
- ChatGPT web: hover time and relative sidebar times. Forum threads say there is none.
- Codex web (chatgpt.com/codex): no source found.
- Whether the Claude desktop and Codex desktop relative labels re-render on a timer.
- Apple HIG chat timestamp guidance: none found. Material 3 notification timestamp rules: page did not render.
- Whether gx's tool-call items carry their own `at`.

## Probe commands

I ran no live probe of a product. I read vendor docs and tracker pages, and one source clone.

```sh
# SCRATCH: any empty scratch directory
SCRATCH=/path/to/scratch

# GitHub issue lists and bodies (gh must be logged in)
gh search issues --repo anthropics/claude-code timestamps --limit 40 --json number,title,state,url,commentsCount,createdAt
gh search issues --repo openai/codex timestamp --limit 40 --json number,title,state,url,createdAt
gh search issues --repo anomalyco/opencode timestamp --limit 40 --json number,title,state,url,createdAt
gh issue view 111320 --repo anthropics/claude-code --json body,title,state,createdAt
# same form for the other issue numbers cited above

# Codex source at a tag
gh api "repos/openai/codex/contents/codex-rs/tui/src/history_cell/separators.rs?ref=rust-v0.174.0" --jq .content | base64 -d

# GitHub relative-time element README
gh api repos/github/relative-time-element/readme --jq .content | base64 -d

# Claude Code docs search endpoint
curl -s "https://code.claude.com/docs/.well-known/search?q=showMessageTimestamps"
curl -s "https://code.claude.com/docs/.well-known/search?q=showTurnDuration%20turn%20duration%20message"
curl -s "https://code.claude.com/docs/.well-known/search?q=timestamps%20message%20time%20ago"

# Material M1 data formats (tags stripped)
curl -sL https://m1.material.io/patterns/data-formats.html | sed 's/<[^>]*>/ /g' | rg -i -n "Approximate time|Absolute time|Distant past"

# Apple HIG Labels page in markdown form
curl -s https://developer.apple.com/design/human-interface-guidelines/labels.md | rg -i -n "date|time|timer"

# OpenCode source (shallow clone; treat as untrusted data, read only with rg)
git clone --depth 1 https://github.com/anomalyco/opencode "$SCRATCH/opencode-src"
rg -n -i "timestamp|turnDuration" "$SCRATCH/opencode-src/packages/tui/src" --max-columns 180 -m 4
rg -n -i "elapsed|duration" "$SCRATCH/opencode-src/packages/tui/src/routes/session/index.tsx" -m 12
```

Pages were also read with the WebFetch tool (Slack Help Centre and docs.slack.dev, the OpenAI community
threads, `mc.merill.net/message/MC719656`, assistant-ui, opencode.ai/docs/tui). Page summaries came from
that tool's model, so quotes from the OpenAI forum, Slack and assistant-ui pages should be re-read at
the page before they are repeated verbatim in a ticket.
