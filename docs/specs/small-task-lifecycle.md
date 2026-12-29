# Progress and links on a chat

## Problem Statement

The Person runs a skill such as `gx-small-task` in a Chat session and cannot see where it is. To
learn the current step, they have to read the chat. The addresses that matter, such as the PR, get
buried in the messages.

## Solution

- A skill that runs in a Chat session declares its list of steps and reports the one it starts. The
  web chat page shows this Progress in a panel beside the chat, or as one line above the message box
  when the panel is closed. It is show-only.
- The chat page lists the web addresses from the Person's and the Agent's messages in a searchable
  list. The Person can star a link. Starred links come first and also show in the panel under the
  step list.
- `gx-small-task` is the first user. A small bundled skill, `gx-progress`, teaches any other skill
  how to do the same.

## User Stories

1. As the Person, I want a panel beside my chat that shows the running skill's steps and their
   states, so that I see where it is without reading the chat.
2. As the Agent, I want to declare a skill's list of steps in one command, so that the Person sees
   the whole list from the start.
3. As the Agent, I want to report the step I start, with one short line of detail, so that the panel
   shows where I am even when I missed an earlier report.
4. As the Agent, I want to mark a step skipped, stop the list with a reason, or finish it, so that
   the list tells the truth about how the skill ended.
5. As the Agent, I want the progress commands to succeed where there is no chat, so that one skill
   text runs everywhere.
6. As the Person, I want to close the panel to one line above the message box, so that the chat keeps
   its width and I still see the step.
7. As the Person on a phone or tablet, I want the same line to open a bottom sheet, so that I can
   read the steps and starred links there.
8. As the Person, I want to remove a list from the panel, so that a skill I left halfway does not
   stay on screen.
9. As the Person, I want `/clear` and `/new` to remove the list, and compaction, resume, fork and
   restarts to keep it, so that the panel matches the work in front of me.
10. As the Person, I want a searchable list of the chat's web addresses, opened by a button or
    Leader `u`, so that I find a PR or a doc without scrolling.
11. As the Person, I want to star and unstar a link, so that the important ones come first and stay
    after `/clear`.
12. As the Person, I want starred links in the panel under the step list, so that they are one click
    away.
13. As the Person, I want `gx-small-task` to show Grilling, Worktree, Plan, Build, Check and then
    Merge or Open PR, so that I can follow a small task.
14. As the Person, I want `gx-small-task` to print its PR link as a labelled link, so that it shows
    in the chat's link list.
15. As a skill author, I want a bundled `gx-progress` skill that explains the commands and how to
    show a link, so that my own skill can report Progress.

## Implementation Decisions

### Which sessions

A Chat session is the only kind that takes a list, shows links or holds stars. The server's plain
chat rule decides it: no flow, no Session ticket and no Fix target. A Queue agent is not a chat. A
chat that later gets a Session ticket stops showing the panel and the Links button.

### Progress commands

The new agent commands find their chat through the gx session environment variable, as the other
self-write commands do.

| Command | Effect on the list |
| --- | --- |
| `gx agent progress start <step>... [--replace]` | A new list, every step to do |
| `gx agent progress step <step> [--detail <text>]` | `<step>` is current |
| `gx agent progress skip <step>` | `<step>` is skipped |
| `gx agent progress stop <reason>` | One step is stopped, with the reason |
| `gx agent progress finish` | The list is finished |

All take `--json` and have `--help` text. A success prints and exits like the other self-write
commands.

- **Limits**: 1 to 12 steps; a name has 1 to 40 characters; no two names are the same; a detail or a
  reason is one line of at most 120 characters; a reason is not empty. A refusal names the limit.
  These are checked before gx looks for a session or a server, so a mistake shows everywhere.
- **Names** match exactly. An unknown name is refused and the refusal prints the valid names.
- **`start` over an unfinished list** is refused and the refusal names the running steps. `--replace`
  replaces it. A list is unfinished when it is not finished and has no stopped step, so `start` over a
  finished or stopped list needs no flag.
- **No chat to write to**: with no session id, with no server, or in a session that is not a Chat
  session, the command prints a one-line note and exits 0.
- **No list**: `step`, `skip`, `stop` and `finish` on a chat with no list (never declared, removed by
  the Person, or cleared) print a one-line note and exit 0. They never create a list.
- **Exited session**: refused, like `gx agent step`.
- **Several reports at once** are applied one after the other to the newest saved list. The last one
  wins.

### Step rules

- A step is to do, current, done, skipped or stopped. At most one step is current or stopped.
- `step`: every earlier step that is not skipped becomes done, reported or not. Every later step
  returns to to do, a skipped one too. The named step becomes current, even if it was done or skipped.
  The detail is the `--detail` value, or empty without the flag. A stop mark and the finished mark go
  away, so the same list goes on.
- `skip`: the named step becomes skipped. Its detail or reason goes with its old mark. Skipping the
  stopped step leaves the list with no stop.
- `stop`: marks the current step stopped. With no current step it marks the first to-do step, or the
  last step when none is to do. On a stopped list it replaces the reason. On a finished list it
  prints a note and changes nothing.
- `finish`: every step that is not skipped becomes done. Detail and reason are cleared. A second
  `finish` changes nothing.

The list is a new field of the saved session record, so exit, Restore, a model switch, a server
restart and compaction keep it, and a chat started through `/gx-fork` has none. It must not reuse the
Design step report, which clears at the end of a turn.

### Removing the list on /clear

gx removes a list because of why a conversation started, never because its id changed. It reads the
`source` of the harness's `SessionStart` hook.

| Harness | Removes the list | Keeps the list |
| --- | --- | --- |
| Claude | `clear` | `compact`, `resume`, `fork`, `startup` |
| Codex | `clear`, `startup` | `compact`, `resume`, `fork` |

The Codex rules cover chats with the App Server pilot on as well as off.

- A new hook command, `gx agent session-start`, reads the hook payload from standard input and reports
  it to the server. It prints nothing and always exits 0, because a harness may add a hook's output to
  the conversation. It does nothing outside a Chat session, except that it still removes the list of a
  chat that got a Session ticket after it declared one.
- It takes the conversation id from the payload. A Codex hook's environment has no
  `CODEX_THREAD_ID`.
- It returns after the server applied the event. The harness waits for the hook, so a removal lands
  before the new conversation can report a step.
- The hook has a 10 second timeout, and the command gives up on the server after 5 seconds, so a
  stuck server cannot hold a prompt for long.
- A late or repeated event is harmless. The list holds the id of the conversation that declared it,
  taken by `gx agent progress start` from the harness's session variable. A removing event keeps the
  list when that id equals the event's `session_id`. No other command changes the id, and a list
  with no id is removed.
- Claude gets this hook on every Chat session launch and resume.
- Codex's existing `SessionStart` hook keeps saving the payload file and also reports each event,
  after the save. The saved file alone is not enough: a later `compact` would hide a `clear`.
- A removal keeps the stars.

### Links

- gx reads links from the Person's and the Agent's messages of the chat's newest conversation: all of
  them, not only the newest messages the page loads. Command output, tool calls, subagent messages and
  the compaction summary do not count. A slash command the Person sent counts, with its arguments.
- Only `http://` and `https://` addresses count, also inside code. A markdown link gives the label.
  Trailing punctuation is not part of a bare address, and balanced brackets inside it are.
- One address (exact text) appears once, with its newest markdown label. A later bare mention does not
  remove the label.
- Order: starred links first, newest star first; then the rest, newest mention first.
- Stars are saved on the session record with their label. A starred link shows even when the newest
  conversation no longer holds it, or when gx cannot read a transcript. Unstarring such a link removes
  it from the list.
- While the page hides a Codex chat's old messages after a `/clear` sent from the web, it also hides
  the links that are not starred.
- There is no command and no control that adds, edits or removes a link. Star works only on an address
  that is in the chat's list now.

### Server, wire and CLI

- A chat's Progress travels on its session info, so an open page repaints at once after a report.
- The merged, ordered link list, each with `url`, `label` and `starred`, travels on the chat read,
  including a read of an archived Codex rollout and a read with no transcript. `gx agents chat --json`
  shows it. The panel takes its starred links from the same read. A star change announces the session
  as changed, so the page reads the chat again.
- Every new server route needs a CLI verb, and a route the web serves also needs an allowlist entry.
  The web-written ones are remove list, star and unstar: `gx agents remove-progress <id>`,
  `gx agents star-link <id> <url>` and `gx agents unstar-link <id> <url>`. Unstarring a link that has
  no star succeeds and changes nothing. Remove with no list succeeds. All three work on an Exited
  chat. The agent report and session-start routes are CLI-only: they get no allowlist entry and
  answer 404 on the web.
- Refusals are new and only on the new commands. No existing command starts to refuse an input.
- The server wire package and the sessions package are at their size limits. New behaviour goes in new
  packages, and any line added to those two is paid for by moving code out. The implementer picks
  package, route, field and type names.

### Panel

- **Where**: the web chat page only. Desktop is the same rule as the Design page's side column: a
  300px column beside the chat.
- **Content**: "Progress" with a trash button labelled "Remove progress", the step list, then
  "Starred links" when there are any. With no list there is no panel, line, sheet or header ring
  button, and starred links show only in the link list.
- **Reuse**: the Design page's step list, bottom sheet and progress ring. The step list gets two
  marks: skipped is a grey dash, stopped is a red square with its reason. The detail or reason shows
  under its step. A stop reason reads "Stopped: <reason>"; the page adds "Stopped:".
- **Closed line**: ring, step name, detail or reason, and "N of M", above the message box. The shown
  step is the stopped one, else the current one, else the first to-do one, else the last. N is its
  position. Name and ring are red for a stopped step. Long text is cut with an ellipsis. The line sits
  at the top of the composer area, so it stays in the Questions view, which hides the message box. The
  desktop column shows in both views.
- **Ring**: the share of steps that are done or skipped. The line, the header ring and the sheet title
  "Progress · N%" use one rule each for N and the percent.
- **Open and closed**: a chat starts open. On desktop a ring button in the header closes the panel
  ("Hide progress") and the line opens it. The choice is kept in the browser, per chat. A new list
  does not reopen a closed panel.
- **Phone and tablet**: the line opens the bottom sheet, with starred links under the steps. The
  sheet follows updates while open and closes when the list is gone. It has the "Remove progress"
  trash button in its title row, beside "Close". The line hides together with the header while the
  on-screen keyboard is up. The reused sheet takes the chat's own accessible name, not the
  Design page's "Design progress steps".
- **Keyboard and focus**: the desktop column is not a layer, so Escape does not close it. Closing it
  moves focus to the line; opening it moves focus to the header ring button. The sheet closes on
  Escape or "Close" and returns focus to what opened it. "Remove progress" opens the app's shared
  confirm dialog, on desktop and in the sheet: title "Remove progress?", line "The step list goes
  away. Starred links stay.", buttons "Cancel" and a red "Remove". Cancelling it keeps the list and returns focus to the
  trash button. Escape in the dialog closes only the dialog, so a sheet under it stays open: the
  shared confirm popover registers as a layer (`useIsTopLayer`) while it is open. A confirmed removal
  finishes only when the page has read the session again and the list is gone. Until then the dialog
  stays open with its buttons off. The dialog also closes when the list goes away for another reason
  (`/clear` or `gx agents remove-progress`), and when the Person leaves the chat page. After a
  confirmed removal, after a list that went away, or when a sheet closes and the line that opened it
  is gone, focus goes to the message box, or to the question card in the Questions view.

### Link list

- A link button in the chat header, labelled "Links", and Leader `u` on a chat page open it. The
  chord shows in the Chord box only there. No menu item is added.
- It looks and works like the cmd+k palette, with the placeholder "Search links…". Sections are
  "Starred" and "Links". Search matches label and address.
- A row shows the label and, under it, the address without its scheme. A link with no label shows the
  full address alone. Each row has a star button.
- Empty text: "No links yet. Web addresses from the chat show up here." A search with no result shows
  "No match". While the chat is still loading it shows the spinner.
- Enter or a click opens the link in a new tab, with no access back to gx, and closes the list. The
  star button does not open the link or close the list, and focus follows that link's star button to
  its new place.
- Escape closes the list and returns focus to where it was. On a phone it fills the screen and has a
  "Close" button. Selecting another chat closes it.
- A chat whose harness gx cannot read has no Links button.

### Failures on the web

- Star, unstar and "Remove progress" change nothing on screen until the server confirms. A failure or
  a refusal shows the server's message. A failed star or unstar shows it in an error toast and reads
  the chat again. A failed "Remove progress" shows it inside its confirm dialog and reads the session
  again. The Person clicks again. This covers a server restart in the middle: after reconnect the page
  shows the true state, and all three are safe to repeat.
- These buttons are off while their own request runs, and while gx is offline. The reason names the
  button, as in "Offline. Star turns on when gx reconnects.", with "Unstar" or "Remove" in the same
  sentence.

### gx-small-task

- It reads the delivery setting and `--pr` or `--merge` right after the start check, then declares
  `Grilling`, `Worktree`, `Plan`, `Build`, `Check` and `Merge` or `Open PR`, with `--replace`. A refused
  start check declares nothing.
- It reports each step when it starts it. A one-step task skips Plan. Plan stays current until the
  Person approves it.
- With a plan, Build's detail reads like "2 of 4: Add the settings page".
- A check fix stays on Check with a detail like "Fix 1 of 2". No applicable checks (exit 3) skips
  Check.
- It stops the list with a one-line reason when the task is too big, a worktree is refused, `gx check`
  cannot run, the merge stops, the push or PR creation fails, or the Person calls the task off. Waiting
  for an answer is not a stop. When work goes on, the next `step` report resumes the list.
- The clean-up is part of Merge. It sends `finish` after the clean-up, or after the PR is reported. A
  refused clean-up or the chat's own worktree is said in the chat and the list still finishes.
- The last message of a PR run gives the PR as a markdown link.
- It points to `gx-progress` for the commands.

### gx-progress skill

A new bundled skill. It covers the five commands, their limits and notes, the step rules that an
author needs, and that a skill shows a link by printing it (a markdown link gives the label). Its
description says it is for writing or editing a skill that should show its steps in gx. An Agent may
open it on its own. A skill outside gx holds the commands in its own text and needs no link to it.

## Testing Decisions

A good test drives a command or a page control and checks what the Person or the Agent sees: the
command's output and exit code, the session info and chat read, and the rendered page. It does not
assert how the record is stored.

- **Server routes with the CLI verbs, against a test server** (main seam). Step rules, limits, notes,
  refusals, stars, the link list and the `/clear` table all show through it. It is the highest point
  that covers both harnesses without a real agent. The hook command is tested there by giving it hook
  payloads on standard input.
- **Harness launch arguments**: a Go test that a Chat session's Claude and Codex launch and resume
  carry the session-start hook. Nothing higher shows it without a real agent.
- **Link reading**: table tests on the parser (labels, punctuation, brackets, duplicates, excluded
  message kinds), because the cases are many.
- **Web**: vitest at the chat view level for the panel, line, sheet, link list, focus and failure
  toasts.
- **Skills**: the existing skill text tests.
- Prior art: the tests of `gx agent link` and `gx agent step`, the chat read tests, the conversation
  flow tests, the Agents page tests and the Design page's Progress tests.

## New e2e flows

New e2e flows: 1

1. **Chat progress and links.** Scenario `chat-progress`. At 1280 px: a report from the CLI changes
   the open panel; close the panel, reload, and it stays closed; open the link list with Leader `u`,
   star a link and see it in the panel; remove the list and confirm. At 390 px: the line opens the sheet. Vitest
   and Go tests cannot cover the live round trip from CLI to open page, the stored choice across a
   reload, or the phone and desktop layouts.

## Self-decided design questions

- **Command names and flags?** `gx agent progress start|step|skip|stop|finish`, with `--replace` and
  `--detail`. Short verbs under one group.
- **Verbs for the web routes?** `gx agents remove-progress`, `star-link`, `unstar-link`. Every server
  route needs a verb (ADR 0028). This does not break "no link command": none adds, edits or removes a
  link.
- **Is a new command needed to list links?** No. They are part of `gx agents chat --json`.
- **What do the commands do outside a chat, with no server or with no list?** A note and exit 0, so a
  skill can call them always, and a list the Person removed stays removed.
- **Concurrent reports?** Applied in turn, last one wins. Nothing needs merging.
- **What happens to the detail when the step changes?** Each `step` sets it; without `--detail` it is
  empty. This avoids stale text.
- **Is a step current right after `start`?** No. The Agent reports the step it starts. The line shows
  the first to-do step.
- **`finish` on a stopped list, or `step` on a finished one?** Both work: `finish` ticks the rest, and
  `step` resumes, as after a stop.
- **What does the closed line show for a finished list?** The last step's name, no detail, "M of M".
- **What does a skipped step count in the ring?** As complete, so a finished list reads 100%.
- **Limits for detail and reason?** 120 characters, one line, to keep "one short line".
- **Order among starred links?** Newest star first. It stays stable after `/clear`.
- **Which addresses inside code count?** All, because the decision is "addresses in the messages".
- **May star save any address?** Only one in the list now. Otherwise star would add links.
- **Does `gx-small-task` pass `--replace`?** Yes. The Person starts it, so it is the main task and an
  old unfinished list is left over.
- **Is "Remove progress" confirmed first?** Yes, with the app's shared confirm dialog.
  `gx agents remove-progress` asks nothing.
- **Where do web failures show?** A failed star or unstar shows an error toast and reads the chat
  again. A failed removal shows its message in the confirm dialog and reads the session again. No
  optimistic change.
- **Why are buttons off?** Offline, or their own request is running.
- **Where does the `/clear` signal enter?** One hook command for both harnesses, so one place applies
  the table.
- **What if the hook times out and its event lands late?** The list holds the declaring
  conversation's id, so that conversation's own `clear` cannot remove it. A timeout alone is not
  enough, because the server can apply a request after the command gave up.
- **How long may the hook take?** 10 seconds, and 5 for the request. A harness default of 600 seconds
  is far too long to hold a prompt.
- **Codex lists skills by name and path without descriptions (Codex 0.177.4 on this machine, seen with
  `codex debug prompt-input` on 2026-12-24). Add more?** No. The name `gx-progress` says what it is,
  and the Person or a skill can point to it. Claude does show the description.
- **Which harnesses?** Claude and Codex, the two gx supports.
- **How many new browser flows?** One, above.

## Verification

**Panel** (story 1)
- Flows: the new flow "Chat progress and links"; catalog flow 75 "Read a session" still passes.
- CLI, fixture `chat-progress` (new), with the session id of its Claude chat in the gx session
  variable: `gx agent progress start A B C` then `gx agent progress step B` exit 0, and the open chat
  page shows A done, B current, C to do. A Design chat and a Queue agent show no panel.

**Declare** (story 2)
- Flows: the new flow "Chat progress and links".
- CLI, fixture `chat-progress`: `start` with 13 names, a 41-character name or two equal names exits
  non-zero and names the limit. `start X Y` over an unfinished list exits non-zero and names the
  running steps; with `--replace` it exits 0. After `finish`, `start X Y` exits 0 without the flag.

**Report** (story 3)
- CLI, fixture `chat-progress`: after `start A B C`, `step C --detail "2 of 4: x"` shows A and B done
  and the detail under C. `step A` shows A current, B and C to do and no detail. `step Z` exits
  non-zero and prints `A`, `B`, `C`. The detail survives the end of a turn.

**Skip, stop, finish** (story 4)
- CLI, fixture `chat-progress`, after `start A B C`: `skip B` shows a grey dash on B, which stays after `step C`.
  `stop "no network"` shows a red square on C and "Stopped: no network". `step C` removes the mark.
  `finish` ticks every step except the skipped one, and the closed line reads "3 of 3".

**No chat** (story 5)
- CLI: with the gx session variable unset, `gx agent progress start A` exits 0 and prints a note. With
  no server, the same. Fixture `chat-progress`: in its Design session, the command exits 0 with a note
  and the session gets no list. On a chat with no list, `gx agent progress step A` exits 0 with a
  note.

**Closed line** (story 6)
- Flows: the new flow "Chat progress and links". Mock states `open`, `closed`, `closed-stopped`.
- Vitest: a chat starts open; closing one chat leaves another open; a new list keeps a closed panel
  closed; focus moves between the line and the ring button; the Questions view shows the line and the
  desktop column.

**Phone sheet** (story 7)
- Flows: the new flow "Chat progress and links". Mock states `phone-closed`, `phone-sheet`.
- Vitest: the sheet closes on Escape and "Close" and returns focus; a sheet whose opener is gone puts
  focus on the message box or question card.

**Remove** (story 8)
- Flows: the new flow "Chat progress and links". Mock states `remove-confirm`,
  `phone-remove-confirm`.
- CLI, fixture `chat-progress`: `gx agents remove-progress <id>` exits 0, the list leaves the open
  page, starred links stay, and `gx agent progress step A` then exits 0 with a note.
- Vitest: on desktop and in the phone sheet the button opens the confirm dialog, and cancelling keeps
  the list with focus on the button; the button is off offline with its reason; a failed remove shows
  its message in the dialog, keeps the list and reads the session again; after a confirmed remove,
  focus is on the message box, or on the question card in the Questions view. When the server answers
  before the session update, the dialog stays open with its buttons off until the list is gone. A list
  that goes away under an open dialog closes it, with the same focus. Escape in the dialog leaves the
  sheet open with focus on the trash button.

**Clear** (story 9)
- CLI, fixture `chat-progress`, Claude chat with a list: give `gx agent session-start` a payload with
  `source` `compact`, `resume`, `fork` or `startup`; the list stays. With `clear` it goes and stars
  stay. The command prints nothing and exits 0, also outside a gx session.
- Same fixture, Codex chat with a list: `compact`, `resume` and `fork` keep it; `startup` and `clear`
  with an id other than the one that declared the list remove it, and `startup` with that id keeps it.
- Go tests: Claude and Codex Chat session launches and resumes carry the hook; a `clear` followed by
  `compact` still removes; exit, Restore, model switch and server restart keep the list; a
  `/gx-fork` chat starts with none; the launch hook carries the 10 second timeout.
- Same fixture, a list declared with a conversation id in the harness's session variable: a `clear`
  with that `session_id` keeps it, and a `clear` with another id removes it. A later `step` from
  another conversation id does not change this.
- CLI: against a server that never answers, `gx agent session-start` exits 0 before the 10 second
  hook timeout and prints nothing.

**Link list** (story 10)
- Flows: the new flow "Chat progress and links". Mock state `link-list`.
- CLI, fixture `chat-progress`: `gx agents chat <id> --json` lists each address once with its newest
  label, includes the address given to a slash command, leaves out addresses from command output, and
  includes one older than the newest 300 messages.
- Vitest: search, both empty texts, keyboard open and pick, Escape and focus, new tab, Leader `u` only
  on a chat page, no Links button on a Design chat.

**Stars** (story 11)
- Flows: the new flow "Chat progress and links".
- CLI, fixture `chat-progress`: `gx agents star-link <id> <url>` puts the link first in
  `gx agents chat <id> --json`; an address not in the list exits non-zero. After a new conversation,
  the starred link stays and the others go. `unstar-link` removes it from the list; repeating it
  exits 0.
- Vitest: the star button is off offline with its reason; a refused star shows a toast.

**Starred in panel** (story 12)
- Flows: the new flow "Chat progress and links". Mock states `open`, `phone-sheet`.
- Vitest: with a list, the panel and the sheet show "Starred links" under the steps. A chat with
  starred links and no list has no panel, line, sheet or header ring button, and the link list shows
  them under "Starred".

**Small task steps** (story 13)
- Skill text tests pass.
- Read the `gx-small-task` text: it declares the six steps with `--replace` after the start check,
  names the last step from the delivery setting and `--pr` or `--merge`, and reports skip, Check fix,
  every early stop and finish.
- CLI, fixture `chat-progress`: the commands the skill text shows, run in order for a merge run and a
  PR run, exit 0 and end with a finished list.

**PR link** (story 14)
- Skill text tests pass; the text asks for the PR as a markdown link.
- CLI, fixture `chat-progress`: an agent message holding `[PR #1 x](https://github.com/a/b/pull/1)`
  appears in `gx agents chat <id> --json` with that label.

**Skill** (story 15)
- Skill text tests pass. `gx skills install` installs `gx-progress`.
- Each command in the skill matches `gx agent progress --help`.

New scenario to write: `chat-progress`. It is the `agents` scenario plus, on its `demo` Claude chat,
the steps Grilling, Worktree, Plan, Build, Check, Open PR with the line "2 of 4: Add the settings
page", the starred links "PR #481 Add the settings page" and "WEB-212", and the other links "Chakra
drawer docs" and one unlabelled GitHub Actions address (newer than the Chakra one, and present only
as the argument of a slash command). Shapes: building
(default), stopped ("checks cannot run, node_modules is missing", stopped on Check with Plan skipped)
and finished. It also holds a plain Codex chat, a Design session, a Queue agent, one address in
command output and one message older than the newest 300.

**Mock states**

Each line's mock is
`$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`. All values in it are
sample text.

- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, `open`, width
  1280, scenario `chat-progress`, parts: page-header, progress-button, chat-text, composer,
  prompt-box, session-header, expand-button, panel, remove-progress, progress-count
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, `open-stopped`,
  width 1280, scenario `chat-progress` (stopped), parts: page-header, progress-button, chat-text,
  composer, prompt-box, session-header, expand-button, panel, remove-progress, progress-count
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, `open-finished`,
  width 1280, scenario `chat-progress` (finished), parts: page-header, progress-button, chat-text,
  composer, prompt-box, session-header, expand-button, panel, remove-progress
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, `closed`, width
  1280, scenario `chat-progress`, parts: page-header, chat-text, step-strip, composer, prompt-box,
  session-header, expand-button
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, 
  `closed-stopped`, width 1280, scenario `chat-progress` (stopped), parts: page-header, chat-text,
  step-strip, composer, prompt-box, session-header, expand-button
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, `phone-closed`,
  width 390, scenario `chat-progress`, parts: page-header, chat-text, step-strip, composer,
  prompt-box, session-header, expand-button
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, `phone-sheet`,
  width 390, scenario `chat-progress`, parts: page-header, chat-text, step-strip, composer,
  prompt-box, session-header, expand-button, steps-sheet, remove-progress, progress-count
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, `link-list`,
  width 1280, scenario `chat-progress`, parts: page-header, progress-button, chat-text, composer,
  prompt-box, session-header, expand-button, panel, remove-progress, progress-count, palette,
  search, list, row-1, row-2, row-3, row-4
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, 
  `remove-confirm`, width 1280, scenario `chat-progress`, parts: page-header, progress-button,
  chat-text, composer, prompt-box, session-header, expand-button, panel, remove-progress,
  progress-count
- `$(gx tickets root)/small-task-lifecycle/mocks/12-remove-progress-mock.html`, 
  `phone-remove-confirm`, width 390, scenario `chat-progress`, parts: page-header, chat-text,
  step-strip, composer, prompt-box, session-header, expand-button, steps-sheet, remove-progress,
  progress-count

## Out of Scope

- Moving Design sessions to the generic Progress.
- Buttons that act on a step, such as skip or run again.
- Progress on the web sidebar row and in the TUI Agents tab.
- Progress in gx skills other than `gx-small-task`.
- Live PR or Jira status next to a link.
- A command to add or remove links, and adding, editing or removing them in the web page.

### Left out

- Extra: removing a Codex chat's step list at once when `/clear` or `/new` is sent from the web page.
- Extra: listing links from the Agent's question cards and from the Person's answers to them.
- Rare: a `/clear` typed inside Claude's `/fork` background copy removes the chat's list. The next
  `progress start` makes a new one.
- Rare: with Claude hooks turned off, the list stays after `/clear`. The remove button covers it.
- Rare: a `/clear` or `/new` while the gx server is down or too slow to answer can keep the list. The
  remove button covers it.
- Rare: a chat that was already running before the update keeps its list after `/clear` until it is
  resumed. The remove button covers it.

## Further Notes

- `/resume` to another conversation keeps the list. The plan option "Yes, clear context" removes it,
  because the harness reports it as `/clear`.
- In Codex the list is removed only at the next prompt after `/clear` or `/new`.
- A Codex chat can keep a side chat's conversation id after the side chat closes
  (gx:follow-ups/2554). Its link list then shows that conversation's links.
