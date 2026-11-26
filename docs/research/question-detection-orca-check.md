# Orca's ideas checked against gx

Ticket `gx:question-detection/02`. Question: for each of six Orca ideas, does gx have the problem the idea fixes, and does the signal the idea relies on exist in gx's setup?

Tags: **[code]** read in gx or Orca source, **[run]** seen in a real run in this research, **[earlier run]** seen in `docs/research/regular-questions-*.md`, **[not confirmed]** not shown, with what would show it.

## How the runs were made

- Claude Code **2.1.332**, Haiku 5.5, `--permission-mode auto`, tmux 120x40, one `--settings` file per run. Codex **0.171.0**, `--no-daemon --approve-for-me --dangerously-bypass-hook-trust -c features.default_mode_request_user_input=true`, with a scratch `CODEX_HOME` (a copy of `auth.json`, a config that trusts the scratch cwd). The earlier probe notes used Claude 2.1.319 and Codex 0.166.0.
- The hooks were throwaway scripts that log stdin fields with a Unix timestamp. They print nothing and exit 0, so they change nothing. A poller read the tmux screen and Claude's pid status file (`~/.claude/sessions/<pid>.json`, read only) every 50 ms. The person's real settings were not changed. gx's own hooks and server were not used.
- Files (scratchpad `/private/tmp/claude-501/-Users-david-dev-gx-question-detection-design/7259529c-6850-404e-b0f8-caa0df405a57/scratchpad/`): `c1.log` and `c1_poll.log` (Claude, all hooks), `c2.log` and `c2_poll.log` (Claude, a hook that holds), `x1.log` and `x2_poll.log` (Codex), `ch/sessions/...` (Codex rollout), `hook.py`, `holdhook.py`, `poll.py`, `cpoll.py`.
- Limits: each cell is one or two runs. Timings are to about 50 ms (the poll step). Haiku only for Claude.

## Idea 1. One `IsQuestionTool(name)` helper

Orca: `isAskUserQuestionTool` strips every non-alphanumeric character, lowercases, and accepts `askuserquestion` and `requestuserinput`. Its comment says it covers Claude `AskUserQuestion`, grok/Pi `ask_user_question` and Codex `request_user_input`. [code: `~/dev/reference/orca/src/shared/agent-status/lifecycle/agent-question-answered-intent.ts`]

Where gx compares tool names [code]:

| Place | Name | Match |
|---|---|---|
| `harness/claudeaskhook.go` `ClaudeAskHookArgs` | `AskUserQuestion` | hook `matcher` |
| `agentrunner/agentrunner.go` `NotApprovableTools` | `ExitPlanMode`, `AskUserQuestion` | `slices.Contains`, used only by `nativerunner/events.go` (the headless runner's permission requests) |
| `agentrunner/agentrunner.go` `LoopDisallowedTools`, `DesignDisallowedTools` | `AskUserQuestion` | `--disallowedTools` string |
| `harness/codex.go` `CodexQuestionTool` and the guard hook group | `request_user_input` | Codex hook `matcher` |
| `codexsession/question.go` `QuestionToolName` | `request_user_input` | `p.Name ==` on rollout `function_call` lines |
| `harness/systemprompt.go` | `AskUserQuestion` replaced by `request_user_input` | text only |

Can a variant name reach them?

- Claude: the tool name comes from Claude and is `AskUserQuestion` in every hook payload seen [run: `c1.log`, `c2.log`]. gx launches only Claude and Codex as harnesses [code: `harness.Claude`, `harness.Codex`], so grok/Pi's `ask_user_question` cannot appear.
- Codex: `request_user_input` was the name in the hook and the rollout [run: `x1.log`, rollout]. Codex 0.171.0 also contains a second tool, `request_user_input_async` (a non-blocking mid-turn question, tied to the under-development feature `send_message_to_user_async`) [run: `strings` on the Codex binary, and `codex features list` shows `send_message_to_user_async under development false`]. gx does not set that feature, so the tool is off in gx's launches. If it were on, `ReadOpenQuestion` would miss it (exact name), and the guard hook's matcher might or might not match it. [not confirmed: whether Codex's hook matcher is a regex or an exact match; a run with `matcher="request_user_input"` and the async tool enabled would show it.]
- Orca tracks the async tool separately, from hooks only, because its status stays `working` and an answer arrives as a user prompt. [code: `codex-async-questions.ts`]

Verdict: a normalising helper fixes nothing that gx has today. It would only matter if gx adds another harness or turns on the async tool.

- gx has the problem: no
- signal exists: yes (the name is in the hook's `tool_name` and in the rollout)

## Idea 2. Treat an `AskUserQuestion` `PermissionRequest` as a question

Orca: a Claude `PermissionRequest` for `AskUserQuestion` would look like a permission, so Orca maps it back to a question and does not keep it as a sticky permission. [code: `server-claude-status-rules.ts` `shouldKeepClaudePermissionVisible`: "AskUserQuestion can arrive as PermissionRequest; only actual permissions stay sticky"]

Does Claude send it in gx's setup? Yes [run, `c1.log`, `--permission-mode auto`, no ask hook]:

| Time (s after prompt) | Event |
|---|---|
| 0.00 | `UserPromptSubmit` |
| 2.04 | `PreToolUse` `AskUserQuestion`, with `tool_use_id` |
| 2.07 | `PermissionRequest` `AskUserQuestion`, **no `tool_use_id`** (32 ms after PreToolUse) |
| 2.12 | pid file `waiting` / `input needed`, dialog on screen (first poll that saw it) |
| 8.09 | `Notification` with `notification_type: "permission_prompt"`, message "Claude needs your permission" |

So Claude treats the question dialog as a permission request in its hook layer, and the late `Notification` says `permission_prompt` too. The same happened when the dialog was cancelled with Esc in a second run [run].

What does gx show? gx installs no `PermissionRequest` or `Notification` hook for Claude [code, idea 6]. The Blocked kind comes from the pid file: `waitingFor` is `input needed` for this dialog, and `permission prompt` for tool and plan permission [run: `c1_poll.log`; earlier run: `regular-questions-claude-dialog-facts.md` section 4]. `pidFileStatus` maps `permission prompt` to `permission` and any other value to `question` [code: `harness/claudepid.go`]. So gx shows `question` correctly.

One edge: slash pickers report `waitingFor` `dialog open`, which `pidFileStatus` also maps to `question` [code; earlier run: dialog-facts section 4]. That is a separate miss and belongs to ticket 01.

Not confirmed: whether `PermissionRequest` still fires in a gx plain-chat launch, where gx's own `PreToolUse` hook holds the call first. In the held-hook run (`c2.log`) the hook was killed by Esc, so no dialog opened. A run where the hook exits 0 with no output would show it. It does not change the verdict, because gx does not read `PermissionRequest` for Claude.

- gx has the problem: no (gx never reads `PermissionRequest` for Claude, and the pid file gives the right kind)
- signal exists: yes (the `PermissionRequest` fires, but with no `tool_use_id` and only after `PreToolUse`)

## Idea 3. Track open question calls by `tool_use_id`

Orca keeps a list of open Claude tool calls per pane. A `PreToolUse` for a question opens an entry. `PostToolUse`, `PostToolUseFailure`, `PostToolBatch`, a lead `Stop`, a new `UserPromptSubmit` or a `SessionStart` clears it. The list is capped at 32 and never drops an entry that waits on the user. [code: `claude-tool-request-identity.ts`] Orca also admits that Claude can omit the final hook after a question is answered or dismissed, so it adds an inference from terminal input (idea 4). [code: `server-question-answered.ts`]

What gx keeps today [code]:

- Claude plain chats and Fix agents only: a `PreToolUse` hook `gx agent ask-question`, timeout 600 s (`ClaudeAskHookArgs`). The hook registers the call with the server, which keeps `askHolds`, keyed by `(session, tool_use_id)` (`server/sessions/askhold.go`). The hook also writes a marker file named by its own pid in `<holder dir>/ask-holds/`, and removes it when it returns (`harness/claudeaskhook.go`).
- `PidWatcher.pollAsk` reads the markers every 100 ms. A marker whose pid is gone (`kill(pid, 0)` gives ESRCH) is deleted and ignored. While any live marker exists, `Status()` returns Blocked, kind question, ahead of everything else (`harness/claudepid.go`).
- The marker has no `tool_use_id`. The server's `askHolds` map has it.

Why the marker is needed: while the hook holds, Claude's pid file stays `busy`. In the run with a hook that holds for 60 s, the pid file read `busy` from the prompt submit to the Esc and never `waiting` [run: `c2_poll.log`]. So the marker is the only Blocked signal while a hook holds.

Stale cases:

| Case | What happens | Evidence |
|---|---|---|
| Parallel calls | One marker per hook process, so the session is held while any marker lives. Each marker goes when its own hook returns. Fine. Whether Claude can run two `AskUserQuestion` calls at once was not tried. | [code] |
| Interrupt (Esc) while the hook holds | Claude sends SIGTERM to the hook 69 ms after Esc; the pid file goes `idle` 235 ms after Esc. gx's hook ends on SIGTERM (`signal.NotifyContext`), so its deferred `remove` runs. | [run: `c2.log`, `c2_poll.log`; code: `cmd/agent/agent_ask_question.go`] |
| Hook timeout (600 s) | Claude kills the hook, then shows its own dialog and the pid file reads `waiting` / `input needed`. So the state stays Blocked question, from the pid file instead of the marker. | [earlier run: `regular-questions-codex-claude-probes-2.md` section 4 with a 3 s timeout; code] |
| Hook killed with SIGKILL or a crash | The marker stays, but its pid is dead, so the next poll deletes it (up to 100 ms). A reused pid would keep it, which is unlikely and was not tested. | [code] |
| Server down | The hook prints nothing and exits 0; the marker is removed; Claude shows its own dialog. | [earlier run; code] |
| Stop, new turn, `PostToolUse` | gx does not use them. No hook marker survives them: the hook has already returned. | [code] |

Hook timeline when a dialog is answered or cancelled with no gx hook [run: `c1.log`]:

- Enter on option 1: pid `busy` after 19 ms, `PostToolUse` after 43 ms, `Stop` after about 1 s, pid `idle` after about 1.1 s.
- Esc on the dialog: no `PostToolUse`, no `PostToolUseFailure` and no `Stop` fired in the next 11 s. The pid file went `idle`. The same held after Esc during a held hook [run: `c2.log`].

So Orca's concern is real for hooks: a dismissed question leaves no closing hook in Claude 2.1.332. gx does not depend on hooks to clear, so it does not suffer from it.

Gap: the marker design answers "is a hook holding", not "which call". It cannot say that a held call and a dialog on screen are the same call. The server side can, through `tool_use_id`. Ticket 01 should say whether any miss comes from this.

- gx has the problem: no for the cases above; unclear for pid reuse and for parallel `AskUserQuestion` calls (not tried)
- signal exists: yes (`tool_use_id` is in the `PreToolUse` payload; the pid file and the marker give the clear)

## Idea 4. Clear an answered question from terminal Enter or digit input

How Orca decides the shape is certain [code: `agent-question-answered-intent.ts`]:

- Only for Claude, only while the row is `waiting` on a tool that is a question tool, and only if the row has not changed since the renderer's snapshot (same prompt, same `receivedAt`, same `stateStartedAt`, and less than the stale limit old).
- The input must be a single key: Enter (`\r`, `\n`, `\r\n`, `ESC[13u`, `ESC[13;1u`) or a digit `1` to `9`.
- The prompt shape comes from the hook's tool input (JSON `questions`):
  - Not exactly one question, or a multi-select, or malformed JSON: never clear. A digit only advances a multi-question prompt or toggles a multi-select.
  - A single select whose options have a `preview`: digits never clear, because a digit only moves focus there. Enter clears.
  - A plain single select: a digit clears only if it is at most the number of declared options. Claude adds a last "Type something" row, and that digit opens an editor.
  - Enter clears whenever the shape is not known to be partial.
- This matches gx's own findings: a digit acts at once in a single select, toggles in a multi-select, moves into the Other row, and `Chat about this` ends the dialog [earlier run: dialog-facts section 6].

Does gx see the person's input where it could do the same? Yes, in two places [code]:

- The holder reads every attach's `StreamInput` message in its attach loop (`nativerunner/holder/holderattach.go`, `case StreamInput`, line 654) and writes it to the pty with `h.input(payload)`. That is before the child sees it, and the holder knows which attach owns the keys.
- `claudeui.ParseAskDialog` gives gx the shape from the screen without any hook: question tabs and their answered state, `Multi`, `Review`, and the options (`agentrunner/claudeui/askdialog.go`).

Does gx need it? For Claude, no: the pid file flips to `busy` 19 ms after Enter [run: `c1_poll.log`], and the fallback card is built from the screen on every read, so it goes when the dialog goes (`server/sessions/chat/claudefallback.go`). Esc is the case with no closing hook, and the pid file covers it [run]. For Codex, the rollout closes the call: Esc writes `function_call_output` `aborted by user after <n>s` then `turn_aborted`; an answer writes the answers JSON [run: `x2_poll.log` and the rollout; earlier run: `regular-questions-codex-claude-probes.md` section 6]. Orca's Codex skip inference is for the async tool only, which gx does not use.

Where input inference would still help: only if a source other than the pid file or the rollout is slow to clear. That is for ticket 01 to show.

- gx has the problem: no (the pid file and the rollout clear it; ticket 01 may still find slow clears)
- signal exists: yes (holder `StreamInput`, plus `ParseAskDialog` for the shape)

## Idea 5. Codex `PreToolUse` hook for `request_user_input`

Does Codex fire it? Yes [run, Codex 0.171.0, non-blocking hook, `x1.log`]:

- `PreToolUse` `tool_name: "request_user_input"`, with `tool_use_id` `call_...`, fired in both runs. The hook in gx's non-plain launches (the guard) already depends on this event [code: `cmd/agent/agent_guard.go`, `harness/codex.go`].
- No `PermissionRequest` fired for it, with `--approve-for-me`.
- After an answer: `PostToolUse` (same `tool_use_id`) and then `Stop`.
- After Esc in the overlay: no `PostToolUse` and no `Stop`. The rollout got `function_call_output` `aborted by user after 22.1s` and `turn_aborted`.
- The hook's own `permission_mode` field read `default`.
- I did not log whether the payload holds `tool_input`; that is [not confirmed], and one run that dumps the whole stdin would show it. The rollout call has the questions already [code: `codexsession/question.go`].

When, compared with the rollout write and the overlay? Two runs [run]:

| Run | Rollout `function_call` timestamp | `PreToolUse` hook | Overlay first seen on screen |
|---|---|---|---|
| 1 | 775.652 | 775.674 (+22 ms) | 775.682 (+30 ms) |
| 2 | 876.119 | 876.164 (+45 ms) | 876.307 (+188 ms) |

- The rollout timestamp is Codex's own event time in the file, not the time the line reached the disk. My file poll missed the line (a wrong match string), so the on-disk time was not measured. [not confirmed: the disk time. A poller that watches the rollout's size every 20 ms would give it.]
- The hook and the overlay came within 0.2 s of the rollout event. The earlier claim of 2.7 to 3.7 s between the call on disk and the overlay was not reproduced on Codex 0.171.0. It may come from gx's own read delay (the card shows when `codexQuestionCards` reads the rollout, and the answer is refused until OSC 7501 says Blocked), or from an older Codex, or from a busy machine. That belongs to ticket 01.
- The hook fires before or with the overlay, not seconds ahead. So it gives no earlier signal than the rollout in these runs. Its value would be as a push event instead of a poll: gx reads the rollout on a read, and the hook could tell the server at once.

Who would get it? Queue, Design, Triage and other guarded Codex sessions already run a hook on this tool that exits 2, so Codex rejects the call and no overlay opens [code: `harness/codex.go` `codexHookArgs`, `cmd/agent/agent_guard.go`]. A new hook would matter only for plain Codex chats, where the guard group is dropped (`QuestionTool: true`). There it must exit 0 with no output, as my probe hook did. A hook that exits 0 did not stop the overlay.

How Codex Blocked is set today: OSC 7501 `blocked` from the Codex TUI (`harness/codexwatch.go`). The card comes from the rollout. The answer waits for both (`docs/specs/regular-questions.md`, line 92). I did not measure when OSC 7501 `blocked` arrives compared with the hook.

- gx has the problem: unclear (Blocked comes from OSC 7501 and the card from a rollout read; whether either is slow is for ticket 01)
- signal exists: yes (`PreToolUse` fires with a `tool_use_id`; no `PermissionRequest`; clearing on Esc still needs the rollout or OSC)

## Idea 6. Hooks first, screen parsing as a fallback

Hooks gx installs today [code]:

| Harness and class | Hook | What it does |
|---|---|---|
| Claude, plain chat and Fix agent | `PreToolUse` matcher `AskUserQuestion`: `gx agent ask-question` | Holds the dialog for the web; leaves the `ask-holds` marker |
| Claude, Queue/loop agents (`ralphloop/agent`) | `PreToolUse` matcher `Bash`: `gx agent guard-bash` | Rejects shell file edits |
| Claude, PTY launch | `statusLine` command | Records usage limits (not a hook event) |
| Codex, every launch | `PreToolUse` matcher `Bash`: `guard-bash`; `SessionStart` (saves the session id); `PermissionRequest`: `gx agent permission-request` | Guard; id; holds the approval for the web |
| Codex, not plain chats | `PreToolUse` matcher `request_user_input`: `guard-question` | Rejects the tool |

Claude gets no `PermissionRequest`, `PostToolUse`, `Notification`, `Stop` or `UserPromptSubmit` hook. Codex gets no `PostToolUse`, `Stop` or `UserPromptSubmit` hook.

Detection paths [code]:

| Prompt | Blocked signal | Content signal | Clear signal |
|---|---|---|---|
| Claude question, hook held | `ask-holds` marker (the pid file stays `busy`) | the hook payload, held on the server | hook returns, SIGTERM or timeout |
| Claude question, no hook (hook released, timed out, banned or off) | pid file `waiting` / `input needed` (100 ms poll), or OSC 7501 `blocked` | screen: `ParseAskDialog` | pid file leaves `waiting` |
| Claude permission and plan | pid file `waiting` / `permission prompt`, or OSC 7501 | screen: `claudeui.ReadDialog` | pid file leaves `waiting` |
| Codex question | OSC 7501 `blocked` kind question | rollout: `ReadOpenQuestion`; screen: `ParseOverlay` before keys | rollout `function_call_output`, OSC state |
| Codex approval | OSC 7501 `blocked` kind permission | `PermissionRequest` hook file; else screen `ParseDialog` | decision file; OSC state |

So for Claude, status is never taken from hook events except the ask hook's marker. It comes from the pid file, with OSC 7501 over it. Both Claude and Codex answer the OSC probe the holder sends (`nativerunner/holder/holder.go` line 377) [code; Codex's OSC use is also in `docs/adr/0044-codex-runs-on-the-pty-runner.md`]. [not confirmed: that Claude's OSC 7501 `blocked` report carries `kind=question` for `AskUserQuestion`; a run with a raw capture of the pty would show it.]

Hook events that exist and carry the signal, from these runs [run]: Claude `PreToolUse` (with `tool_use_id`), `PermissionRequest` (no `tool_use_id`), `Notification` (late, 6 s), `PostToolUse` on answer, `Stop` at the end of the turn; nothing on Esc. Codex `PreToolUse`, `PostToolUse` on answer, `Stop`; nothing on Esc.

What this means for "hooks first":

- A hook is the earliest event only for `PreToolUse`, about 30 to 60 ms before the dialog or the pid flip in my runs. The pid file poll adds up to 100 ms. The gain over the pid file for Claude is small.
- The hooks give no clear signal on Esc in either harness. A hooks-first design still needs the pid file or the rollout to clear.
- `Notification` is too slow (6 s) to be a detection path.
- A held hook makes the pid file useless for that dialog (it stays `busy`), so the marker is a hook signal already.

- gx has the problem: unclear (gx already reads a mix; the question is whether any path is late, and that is ticket 01)
- signal exists: yes for appearing (`PreToolUse`, and `PermissionRequest` for Claude); no for clearing on Esc

## Things not shown

- The on-disk time of the Codex rollout line, and OSC 7501 `blocked` timing for Codex and Claude. A byte-level pty capture would show them.
- Whether the Codex hook matcher is a regex, and what Codex does with `request_user_input_async` in a gx launch (the feature is off).
- The full hook stdin (`tool_input`) for Codex `PreToolUse`.
- `PermissionRequest` after a gx hook returns with no output.
- Two parallel `AskUserQuestion` calls, and a reused pid for an `ask-holds` marker.
- Sonnet and Opus. Only Haiku 5.5 was used for Claude.
