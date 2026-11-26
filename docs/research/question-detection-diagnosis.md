# Diagnosis: slow and missed question detection

Ticket: `gx:question-detection/01`. Date of the runs: 2026-11-26. Claude Code 2.1.332, Codex 0.171.0, gx `v0.52.2-29-gdb1469be4` (worktree `question-detection-design`).

## How this was measured

- I ran a second, isolated `gx server` with its own `XDG_STATE_HOME`, `XDG_DATA_HOME` and `XDG_CONFIG_HOME` under `/tmp/qd`, a scratch git repo `/tmp/qd/proj`, and the real `HOME` (so Claude and Codex kept their sign-in). The person's live server was not used for any run. Do not repeat this setup: gx ignores `XDG_CONFIG_HOME` and reads `$HOME/.config/gx/config.json`, so the real `HOME` loads the person's real config, including Telegram. Give a scratch server a temporary `HOME`.
- Sessions were real Claude and Codex on the PTY runner, started with `gx agents create` and driven with `gx agents prompt|keys|answer`. `gx agents keys` is the API the web Screen page uses, so a "terminal answer" below is the same path as a Screen answer.
- A Python monitor (`mon.py`) polled each source at 20 to 100 ms and wrote one line per change with an epoch-millisecond stamp. Sources: Claude pid status file, the `ask-holds/` marker dir, holder `status` op (pid status and OSC 7501 program state), holder `screen` op (dialog text), session `meta.json`, the SSE event stream `/v1/events`, `GET /v1/sessions/chat` (cards and failure), and the Codex rollout tail.
- Resolution: pid file, markers, meta and screen about 20 to 40 ms. `GET /v1/sessions/chat` about 100 ms (a card is first seen at the next poll). `meta.json` lags the in-memory status by about 100 ms, so I use the `session-changed` event as the "status changed" time.
- The browser was not run. The web page refetches chat on each event addressed to the session (`webui/src/design/chat.ts:36`, doc comment of `useSessionChat`), so my 100 ms chat poll is a stand-in that is at least as fast as the page.
- Raw logs: `/private/tmp/claude-501/-Users-david-dev-gx-question-detection-design/7259529c-6850-404e-b0f8-caa0df405a57/scratchpad/qd-diag/` (`c1.log` Claude chat runs, `c3.log` plan run with panel, `x1.log` Codex, `q1.log` and `queue-run-log.jsonl` Queue agent, `write-dialog.txt` the screen that does not parse, `codex-overlay.txt`).
- Not run: Design, Triage and Fix sessions, MCP dialogs and slash pickers. Evidence for these classes is from code and from launch flags only (see "Not confirmed").

## Summary

Appearing is fast when it works. Every miss I found has a different cause. Numbers:

| Prompt type | Signal to card, measured | Verdict |
|---|---|---|
| Claude `AskUserQuestion`, hook holds | tool call to card 60 to 160 ms | fast and reliable |
| Claude `AskUserQuestion`, hook did not hold (released, failed) | never, 11 s and more | miss |
| Claude plan dialog | blocked to card 7 to 140 ms | fast |
| Claude permission dialog, no side panel | blocked to card 260 ms (once, needed a 2nd event) | late |
| Claude permission dialog, side panel on screen | never (37 s until I answered) | miss |
| Codex `request_user_input` | rollout line to card 120 to 190 ms | fast on 0.171.0 |
| Codex approval caught by the `PermissionRequest` hook | never Blocked, never a card, 3.5 min and more | miss |
| Queue agent Claude permission | Blocked at 0 s, no card, pause at 15.16 s | late by a fixed wait |

Clearing is fast everywhere I tested: 25 to 120 ms to leave Blocked, card gone within the next 100 ms chat poll.

## Causes, ranked by impact

1. **A side panel makes Claude permission dialogs unreadable (miss).** Details in "Claude permission" below.
2. **The Claude dialog fallback card can never appear on Claude 2.1.332 (miss).** The fallback needs `Status.Message == "input needed"`, but OSC 7501 now sets the message to `answer: <question>`.
3. **A Codex approval held by gx's own `PermissionRequest` hook never turns the session Blocked (miss).** The session reads Working while Codex shows "Running hook".
4. **A Queue agent permission prompt waits a fixed 15 s before anything is raised, and the live chat never gets a card.** `BlockedDwellMs = 15_000`.
5. **Every card is built once per status event, with no retry.** The chat poll runs only while Working or Starting. A card that is not parseable at the event stays absent until an unrelated event arrives.
6. **Codex single-question web answers are refused.** Detection works, but the answer path says "footer does not match".
7. **Stale artifacts and noise.** A stale `permission-request.json` after an interrupt, and one `session-changed` event per second while Codex is blocked.

## Claude `AskUserQuestion`

### Timeline, hook holds (plain chat, run 1 in `c1.log`)

T0 is the `tool_use` line in Claude's transcript (`~/.claude/projects/-private-tmp-qd-proj/624b41da-....jsonl`, 11:53:55.322).

| Source | Time from T0 | Evidence |
|---|---|---|
| Hook process starts and writes `ask-holds/<pid>` marker | +26 ms (also +78 and +124 ms in runs 2 and 3) | `c1.log` `ASKHOLD markers=('14678',)` at 835348, transcript tool_use 835322 |
| `POST /v1/sessions/ask-hold` registered, `session-changed` event | +32 ms | `EVENT` 835354 |
| Card in `GET /v1/sessions/chat` (`claude-dialog`, id = `tool_use_id`) | at most +57 ms (first poll) | `CHAT cards=[('claude-dialog', 'toolu_01GRB2...')]` 835379 |
| Status Blocked kind `question` | same event as above | `META` 835481 is the file write, about 100 ms later |
| Pid status file | stays `busy` the whole time | no `PIDFILE status=waiting` in run 1 |
| OSC 7501 | stays `working` | no `OSC7501 program='blocked'` in run 1 |

So with the hook, the only signal is the marker. The card comes from `HeldAsks`.

### Clear

| Action | Status leaves Blocked | Card gone | Notes |
|---|---|---|---|
| Web answer (`gx agents answer`, option 1) | +50 ms (event) | by +220 ms (100 ms poll) | marker removed +133 ms |
| Esc in terminal while hook holds | +143 ms (event) | by +103 ms (100 ms poll) | `c1.log` scenario 3, marker removed +174 ms |
| Terminal Enter | not possible | n/a | Claude has no dialog while the hook holds |

### Misses and delays

- **Hook not holding, so the screen fallback is needed, and it never fires.** I pressed "Answer in terminal" through `release` (`"release": true`). Claude then showed its own dialog.
  - 60 ms later: pid file `waiting` / `input needed`; OSC 7501 `blocked`; screen shows the dialog (`c1.log` scenario 2).
  - Status became `blocked / question`, message `answer: Which animal do you prefer? (Cat · Dog)` (`META` 895491).
  - Chat stayed `cards=[]` for more than 11 s. The check at `server/sessions/chat/claudefallback.go:62` needs `m.Status.Message == "input needed"`. `Status()` prefers the OSC report over the pid file (`harness/claudepid.go:544`, `programStatus` returns `Message: r.Message`), so the message is the dialog title, never `input needed`.
  - The same path serves any case where the hook does not hold: server unreachable from the hook (`runAskQuestion` returns on dial error, `cmd/agent/agent_ask_question.go:60`), the 600 s hook timeout (`harness/claudeaskhook.go:50`), and a plain chat resumed with another launch shape. I only ran the release case.
  - Even if the message matched, `claudeFallbackCards` waits 2 s (`claudefallback.go:66`) and nothing triggers a refetch at +2 s: the chat poll is on only while Starting or Working (`server/sessions/sessionwatch.go:236`). Code reading only; the first condition stops it before this one.
- **Marker is written before the server knows the question.** `AskHoldMarker` (`agent_ask_question.go:64`) runs before `AskHold` (`:66`), and `HoldAsk` publishes no event (`server/sessions/askhold.go:35`). The Blocked event can therefore reach the web before `HeldAsks` has the question. In my runs the card was ahead of or level with the event (+32 ms vs +57 ms), so I saw no miss. The window exists in code only. Not reproduced.
- **Hook start cost** is 26 to 124 ms (marker minus transcript line, three runs). Small.

## Claude permission and plan dialogs

### Timeline, plan dialog (`ExitPlanMode`, `c1.log` scenario 4, `c3.log`)

| Source | Time from blocked event | Evidence |
|---|---|---|
| `session-changed` (Blocked / permission) | 0 | `EVENT` 978123 |
| Pid file `waiting` / `permission prompt` | at most +35 ms | 978158 |
| OSC 7501 `blocked` | at most +35 ms | 978158 |
| Screen shows plan dialog | +44 ms | `SCREEN PLAN-DIALOG` 978167 |
| Card `permission` | +139 ms (100 ms poll) | `CHAT` 978262; in `c3.log` +7 ms |
| Web answer to card gone | 42 ms event, 92 ms card | `c1.log` 988076 to 988168 |

### Timeline, Write permission dialog before any file was changed (first Write, `c1.log`)

| Source | Time from blocked event | Evidence |
|---|---|---|
| `session-changed` (Blocked / permission) | 0 | 989132 |
| First chat read | `cards=[]` at +9 ms | `CHAT` 989141 |
| Screen shows dialog | +123 ms (monitor poll) | 989255 |
| Second `session-changed`, cause not found | +249 ms | 989381 |
| Card appears | +260 ms | `CHAT` 989392 |
| Terminal Enter to card gone | 29 ms event, 93 ms card | 1010575 to 1010668 |

This is the only permission run where the card showed at all after the first Write. It was 260 ms late and appeared right after a second event. If that second event had not come, the card would have stayed absent (see cause 5).

### Miss: side panel (runs 1 to 5)

- Claude 2.1.332 draws a diff side panel ("4 files changed", then "No changes this session") to the right of the main column once the session has changed a file. gx sessions are 200 columns wide, so the panel shows. Every row of the permission dialog then ends in `│`.
- `isQuestionRow` needs the row to start with `Do you want` and end with `?` (`agentrunner/claudeui/dialog.go:179`). `Do you want to create p4.txt?        │` fails. `ReadDialog` returns the zero value. `PermissionCard` returns no card (`server/sessions/chat/permissioncard.go`, `v.Kind == DialogUnreadable`). `gx agents permission` answers `unreadable`.
- I ran the real parser on the captured screen (`qd-diag/write-dialog.txt`, `qd-diag/rd/main.go`): as captured, `ReadDialog kind="" options=[]`. With the trailing `│` stripped from each row, `kind="permission"` with the three options. So the border is the only cause.
- Runs: 4 Write dialogs (p1 to p4) and 1 more (p5, after a commit). None produced a card. The chat showed `failure=permission` and `cards=[]` the whole time (about 37 s per run until I pressed Enter). `c1.log` lines from `perm-run 1 prompt`.
- The panel is not rare in the person's sessions. Of 116 session `raw.log` files under `~/.local/share/gx/sessions`, 55 contain "No changes this session" or "N files changed". The plan dialog is not affected: it is full width (`c3.log`, plan card appeared with the panel present).
- Auto mode (the gx default) rarely asks, so exposure is limited to plan-mode, `ask` rules and classifier fallbacks. One real log (`3a5dec`) holds a "Do you want to proceed?" dialog with "will block this request in 1:59, to avoid holding up an unattended session". Whether that dialog was bordered is not in the log.

### Clear

Web answer and terminal answer both leave Blocked in 29 to 42 ms and drop the card in the next 100 ms poll. No stale card seen for Claude permission or plan.

## Codex `request_user_input`

### Timeline (run 1 and run 2, `x1.log`)

T0 is the rollout `function_call` line's own timestamp (`line_ts`).

| Source | Run 1 | Run 2 | Evidence |
|---|---|---|---|
| Rollout line written | 0 (10:03:06.258Z) | 0 (10:09:38.104Z) | `ROLLOUT response_item/function_call name=request_user_input` |
| Rollout line seen by my tail | +40 ms | +84 ms | monitor poll |
| `session-changed` / OSC 7501 `blocked` kind `question` | +7 ms | at most +84 ms | `EVENT` 386265; `META` 778188 |
| Screen shows overlay | +151 ms | +95 ms | `SCREEN CODEX-QUESTION-OVERLAY` |
| Card `codex-question` in chat | +123 ms | +185 ms | `CHAT cards=[('codex-question', 'call_...')]` |

On Codex 0.171.0 the rollout line and the overlay are within about 100 ms. The earlier probe (`docs/research/regular-questions-codex-claude-probes.md:134`) saw the rollout 2.7 to 3.7 s before the overlay on 0.166.0, with a daemon dialog dismissal in the timing. I did not reproduce that gap, because gx now launches with `--no-daemon`. A Codex `PreToolUse` hook for this tool would gain nothing on this version.

### Clear

| Action | Status leaves Blocked | Card gone |
|---|---|---|
| Terminal Enter on option 1 | +23 ms (event) | +54 ms (`CHAT cards=[]` 441949), rollout `function_call_output` in the same window |
| Terminal Esc | +89 ms | by +234 ms; rollout gets `function_call_output` and `turn_aborted` at the abort |
| Web answer | refused (see below) | n/a |

### Misses and delays

- **Web answer to a one-question call is refused.** `gx agents answer` returned `the screen's footer does not match the question's position; nothing was sent` (`x1.log` 411671). The overlay footer for a single question reads `enter to submit answer`. `checkOverlay` demands `o.LastQuestion == (i == total-1)`, and `LastQuestion` is true only for `enter to submit all` (`server/sessions/prompt/codexquestion.go:141`, `agentrunner/codexui/overlay.go:98`). With one question `i == total-1` is true but the footer says "answer". The `docs/research/regular-questions-codex-question.md` probe shows the same single-question footer on 0.166.0. Whether a 2+ question call works was not run.
- **One status event per second while Codex is blocked.** Codex blinks its terminal title between `[ ! ] Action Required` and `[ . ] Action Required`. The holder sends a new `StreamStatus` whenever the struct changes (`nativerunner/holder/holdersock.go:460`), and the display name is part of it. `x1.log` shows `EVENT session-changed` at 1.0 s steps for the whole block. Not a miss, but cost, and it hides the "no retry" problem (cause 5) for Codex because it refetches every second.

## Codex approval

- Setup: `sudo -n true` with "escalated permissions". Codex 0.171.0 with `--approve-for-me`. A plain command in the workspace needed no approval (it ran at once), so only an escalation reaches the hook.
- gx's `PermissionRequest` hook wrote `permission-request.json` in the session dir (`{"id":"5d34b31d-...","tool":"Bash","description":"sudo -n true"}`) and then held. The Codex screen read `Working (3m 30s) · Running hook`.
- Session status stayed `working` for 3 min 30 s and more (`gx agents list`), `gx agents permission` said `session 7b9bdc is working, not blocked`, and chat had no card. A web answer with the request id was refused as `stale`.
- Cause: Codex sends OSC 7501 `blocked` only when its own approval overlay shows. The hook holds before that, and nothing in gx maps `permission-request.json` to Blocked. `codexPermissionCards` needs `Status.Blocked/permission` first (`server/sessions/chat/permissioncard.go:83`). The only readers of the file are `nativerunner/pty_codexapproval.go:14`, `nativerunner/holder/holderanswer.go:298` and the chat. No watcher polls the file. The hook command is `harness/codex.go:127` and installs for every Codex launch.
- Interrupt: `gx agents interrupt` brought the session back to idle in 132 ms. `permission-request.json` stayed on disk (mtime 12:05, still there 3 s after the interrupt). `holdForDecision` clears it only when the hook exits cleanly (`cmd/agent/agent_permission_request.go:94`). A killed hook leaves it. The stale file would feed `codexPermissionCards` the next time a Codex session blocks on a permission with no hook. Not run.
- I could not tell whether Codex ever times the hook out. I stopped at 3.5 min.

## Queue agent (Claude permission prompt)

Setup: a scratch epic `proj:permq` with one ticket, queued with `gx server queue add`. The repo's `.claude/settings.json` had `permissions.ask: ["Bash(touch *)"]`, which forces a prompt in auto mode. The agent ran `touch`.

| Source | Time | Evidence |
|---|---|---|
| `tool_use` Bash touch in transcript | 12:07:21.066 | transcript `06e913a4-...jsonl` |
| Pid file `waiting` / `permission prompt` | 12:07:21.092 (+26 ms) | `statusUpdatedAt` of `~/.claude/sessions/42686.json` |
| `gx agents list` row | `blocked`, message `permission prompt`, no `kind` | `q1.log`, list JSON |
| `GET /v1/sessions/chat?session=queue-permq-iter-01` | `cards=[]` for the whole block | `q1.log` `CHAT cards=[] failure=None` |
| Ticket Paused `blocked-pane` | 12:07:36.254 (+15.16 s) | `queue-run-log.jsonl` |
| Ticket detail `permission` object (the card for Approve or Deny) | only after the pause | `gx server tickets detail proj:permq/01 --json` |
| `gx server agents answer proj:permq/01 allow` to pid `busy` | +89 ms | `q1.log` 697724 to 697813 |

Causes:

- Fixed wait. `DwellThenPauseBlocked` sleeps `BlockedDwellMs = 15_000` once before it rechecks and pauses (`ralphloop/supervise/waitforfinish_recovery.go:68,96`). The pause is the first point where a card exists. 15.16 s is 15 s plus about 160 ms.
- No kind on the Queue agent row. `queueagents.go:79` sets only `Message = st.BlockedReason`. The chat's live-blocker slot requires `Status.Kind == "permission"` (`permissioncard.go:83`), so the Queue agent's own chat never lists a card.
- Queue detection uses the pid file only. `Pty.Status` maps `claude.Status == waiting` and reads the screen to build `Pending` (`nativerunner/pty.go:322`). It does not use OSC 7501. Pid latency was +26 ms here, so this was not the delay.
- The panel problem (above) applies here too: `Pending` is built from `ParseDialog`, which needs the `Esc to cancel` row. In this run there was no panel (fresh worktree, no file change yet), so the dialog parsed. After a file change, the same prompt would have no card and the pause text says "press Retry when it has no card".

Queue agents never get `AskUserQuestion`: `LoopDisallowedTools = "AskUserQuestion,EnterPlanMode,ExitPlanMode"` (`agentrunner/agentrunner.go:133`).

## Which sessions get which hook

- Plain Claude chats and Fix agents get the `AskUserQuestion` hook (`server/sessions/sessions.go:441`). Design and Triage sessions run `--disallowedTools AskUserQuestion` (seen in `ps` for the person's live Design sessions; `agentrunner.DesignDisallowedTools`, `agentrunner.go:142`). Queue agents ban it (above).
- Every Codex launch carries the `PermissionRequest` hook. Only plain Codex chats turn the question tool on (`isPlainCodex`, the `QuestionTool` flag), so Codex Design, Queue and Fix agents get the guard hook and no question card.

## Person's own records

- `~/.local/state/gx/server.log` (and `.1`, `.2`) holds no line for a blocked session, a card build, an unreadable dialog or a parse failure. `PermissionCard` returns nil without a log line, and `claudeFallbackCards` logs only on a screen read error. I found no late or missed case from those logs alone. This is itself a gap: the misses above would not show in the log.
- The run logs under `~/.local/share/gx/tickets/*/*/run-log.jsonl` hold no `blocked-pane` pause (`rg blocked-pane` found none).
- 55 of 116 recorded session logs contain the side panel text (see above).
- `docs/research/regular-questions-claude-dialog-facts.md:44` records the older timing (pid `busy` at 1.8 to 2.0 s, `waiting` at 4.3 to 4.7 s); that gap is model time, and the hook path signals earlier than the pid file.

## Proposed speed targets

Chosen from the fastest paths measured above, with margin for the 100 ms polls. Numbers are "from the first signal gx can see to the card in `GET /v1/sessions/chat`" and "from the answer to the Blocked state and card clearing".

| Prompt type | Appear target | Reachable because | Clear target |
|---|---|---|---|
| Claude `AskUserQuestion` (hook) | 300 ms from the hook marker | measured 32 to 57 ms | 300 ms from the answer or Esc (measured 50 to 220 ms) |
| Claude `AskUserQuestion` (no hook, from screen) | 500 ms from pid `waiting` | pid waiting and screen text both present by +90 ms (scenario 2) | 300 ms (measured 27 ms to leave Blocked) |
| Claude plan dialog | 300 ms | measured 7 to 140 ms | 300 ms (measured 42 to 93 ms) |
| Claude permission dialog | 300 ms, including with the side panel | the dialog is on screen by +123 ms; only the parse fails | 300 ms (measured 29 to 93 ms) |
| Codex question | 300 ms from the rollout line | measured 120 to 190 ms | 300 ms (measured 54 to 234 ms) |
| Codex approval | 500 ms from the hook writing `permission-request.json` | needs a file watch or poll; hook poll is already 100 ms | 500 ms |
| Queue agent permission | card within 1 s of pid `waiting` (pause may keep its own wait) | pid latency +26 ms and the screen parse is ready | 300 ms (measured 89 ms) |

The target for a miss is zero: a card that shows 1 s late is better than one that never shows.

## Not confirmed

- **Side panel exposure for the person.** Confirmed in my scratch session (200 columns, after a file change). The person's sessions have the panel text in 55 of 116 logs, but none shows a permission dialog with a `│` edge. To confirm: after a permission prompt in a live session that has changed files, read `gx agents screen <id>` and check for a trailing `│`, or capture its `gx agents permission` answer.
- **Why the panel appears.** I saw it after the first file write and not before. The exact trigger (file change, width, a setting) is not confirmed. It is not in `~/.claude/settings.json` (no panel key found).
- **The "second event" in the first Write run.** I saw a second `session-changed` 249 ms after Blocked and did not find its cause. It rescued the card. Repeating it with a panel-free dialog would show how often the first read is empty. The panel hid all later runs.
- **The Blocked-before-registered window** of the `AskUserQuestion` hook is code reading only. To confirm: slow the hook's dial (for example a busy server) and read chat at the Blocked event.
- **Fallback card with the 2 s delay.** Not reachable on this Claude version (message mismatch). To confirm the "no refetch at +2 s" half, run with an older Claude that reports `input needed`, or a fake.
- **Hook timeout 600 s** and the Claude fallback after it: not run (Claude and Codex both held for minutes only).
- **Codex hook timeout.** Held 3.5 min, no end seen.
- **Stale `permission-request.json` effect.** I saw the stale file. I did not trigger a later Codex block to see a stale card.
- **Codex multi-question calls**, Codex permission with the card showing (screen-only approvals), and Claude permission dialogs that are not Write or Bash (MCP, pickers): not run.
- **Design, Triage and Fix sessions**: from flags and code only.
- **Browser behavior.** I used a 100 ms poll of the same endpoint. I did not run the web UI, so the web's own fetch timing and push notification timing are not measured.
- **Server-to-web push**: I did not check `NoteQuestionCards` timing (it runs once at the Blocked edge, `sessionwatch.go:234`, with the same race as the chat read).

## Side effects of this research

- The scratch server and every session I started are stopped and removed.
- **I stopped the person's `gx server` by mistake for about 110 s** (12:11:08 to 12:12:58). I ran `gx server stop` to end my scratch server. With a launchd agent installed, `runServerStop` calls `launchctl kill SIGTERM` on the real job `com.elentok.gx.server` whatever the state dir (`cmd/serverctl/server.go:718`). The real server logged `server stopped` at 12:11:08. I restarted it with `launchctl kickstart gui/<uid>/com.elentok.gx.server`. It is running again (pid 53339). Sessions started by the old server need a check; live holders were not touched.
- Claude trust entries for `/private/tmp/qd/proj` were added to `~/.claude.json`, and a Codex trust entry for the same path to `~/.codex/config.toml`. My Codex rollout and Claude transcripts for those paths remain under `~/.codex/sessions` and `~/.claude/projects/-private-tmp-qd-proj*`.
- I overwrote files named `c1.log`, `x1.log` and `c3.log` in the shared scratchpad dir. They may have belonged to another agent. My copies now live in `qd-diag/`.
