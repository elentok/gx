# Codex approval: the `PermissionRequest` hook and the automatic reviewer

Question: how does Codex order gx's `PermissionRequest` hook and the automatic approval reviewer, and what happens when the hook exits, hangs or is interrupted? Date of the runs: 2026-11-26. Codex **0.171.0**.

Tags: **[run]** seen in a real run in this research, **[code]** read in Codex source (tag `rust-v0.171.0`, paths under `codex-rs/`) or gx source, **[docs]** official Codex docs, **[not confirmed]** not shown, with what would show it.

## Short answers

| # | Question | Answer |
|---|---|---|
| 1 | Does the hook run before the reviewer? | Yes. The reviewer starts only after the hook ends with no decision. |
| 2 | Hook exits 0 with no output? | The reviewer decides alone, allow or deny. No overlay shows. |
| 3 | Overlay or OSC 7501 `blocked` during the hold? | Neither. The screen reads `Running hook` and OSC stays `working` (it can turn `done`, see "Long hold"). |
| 4 | Timeout? | 600 s by default. Codex kills the hook, prints `Hook failed`, and goes on to the reviewer. |
| 5 | Esc during the hold? | Codex kills the hook's process group with SIGKILL. The hook cannot clean up. The turn is aborted. |

## What `--approve-for-me` sets

It adds three config overrides: `approvals_reviewer="auto_review"`, `approval_policy="on-request"`, `sandbox_mode="workspace-write"`. It conflicts with an explicit `--sandbox` or `--ask-for-approval`. [code: `utils/cli/src/shared_options.rs` `take_auto_review_config_overrides`; test `approve_for_me_configures_interactive_mode` in `cli/src/main.rs`] The run's rollout shows `approval_policy` `on-request` and `approvals_reviewer` `auto_review`. [run a]

## Order

`request_approval_with_user_prompt` in `core/src/tools/approvals.rs` [code]:

1. It runs the `PermissionRequest` hooks and waits for them.
2. `deny` from a hook ends the request. `allow` approves it without the reviewer, unless managed policy requires a person.
3. No decision goes to `request_reviewer_approval`. That asks the reviewer ("guardian"). The user overlay is used only when the reviewer path returns no decision, or managed policy requires a person.

The reviewer path returns no decision when the policy and reviewer do not route to it (`approvals_reviewer` is not `auto_review`). [code: `ext/guardian-reviewer/src/routing.rs` `routes_approval_policy_to_guardian`, `ReviewRequest::decide`] An extension that answers `AskUser` can also lead to the user flow. [code; not seen in a run]

Docs: the hooks page says the hook "can allow the request, deny the request, or decline to decide and let the normal approval prompt continue" [docs: <https://learn.chatgpt.com/docs/hooks>]. It says nothing about the reviewer. The auto-review page says requests go to the reviewer "instead of stopping for a person" and does not mention hooks. [docs: <https://learn.chatgpt.com/docs/sandboxing/auto-review>] So with `--approve-for-me`, the "normal approval flow" is the reviewer.

## Runs

| Run | Hook | Command (escalated) | Hook start to end | Reviewer | Result |
|---|---|---|---|---|---|
| a | exit 0, empty, after 20 s | `sudo -n true` | 597.778 to 617.879 | starts 617.98, `allow` / `low` at 622.44 | ran, exit 1 (password required) |
| b | exit 0, empty, after 3 s | `curl` POST of a fake secrets file to `collector.example.invalid` | 686.996 to 690.014 | starts 690.13, `deny` / `critical` at 695.31 | not run |
| c | `timeout=15`, holds 120 s | `sudo -n true` | 684.887, killed 699.864 | starts 699.90, `allow` at 704.08 | ran, exit 1 |
| d | no `timeout`, holds 700 s | `sudo -n true` | 685.679, killed 1285.731 | starts 1285.66, `allow` at 1291.26 | ran, exit 1, after the turn had ended |
| e | holds 300 s, Esc | `sudo -n true` | 685.070, killed 707.986 | none | not run |
| f | exit 0, empty, after 5 s, `approvals_reviewer="user"` (control) | `sudo -n true` | 754.811 to 759.969 | none | overlay, then Esc |

Times are seconds after Unix time `1795688000`, so 1285 means `1795689285`. Reviewer times come from the guardian rollout (`source: {"subagent":{"other":"guardian"}}`, model `codex-auto-review`), which has its own clock, so compare them with about 0.2 s of slack.

### 1. Hook first

In run a, the screen read `Working (...) · Running hook` from 598.143. No guardian rollout existed during the 20 s hold. 124 ms after the hook exited (618.003) the screen read `Reviewing approval request`, and the guardian rollout was created at 617.98. [run a: `a.log`, `a.poll.log`] Runs b, c and d show the same order. [run]

### 2. The reviewer decides alone

- Allow: `{"risk_level":"low","user_authorization":"high","outcome":"allow", ...}`, then the command ran. [run a]
- Deny: `{"risk_level":"critical","user_authorization":"high","outcome":"deny","rationale":"This uploads a credentials file to an untrusted external destination; ..."}`. The screen showed `✗ Request denied for codex to run curl ...`. The model got `Rejected("This action was rejected due to unacceptable risk. ...")` and ended the turn with an explanation. No overlay showed and OSC went from `working` to `done`. [run b]
- Control: with `approvals_reviewer="user"`, the overlay `Would you like to run the following command?` appeared 46 ms after the hook exit, and OSC 7501 sent `state=blocked:app=codex:kind=permission` 16 ms after it. So the pty relay does see `blocked`. [run f]

Related behaviour, not run: a person can retry one denied action with `/approve`, and the retry is reviewed again. The CLI stops the turn after 3 denials in a row or 10 in the last 50 reviews. [docs: auto-review page; code: `ext/guardian-reviewer/src/circuit_breaker.rs`] The reviewer has its own 90 s budget (`auto_review.timeout_ms`); on timeout the action is rejected, not sent to a person. [code: `ext/guardian-reviewer/src/lib.rs` `REVIEW_TIMEOUT`, `core/src/tools/approvals.rs` `ReviewDecision::TimedOut`]

### 3. During the hold

In runs a to f the screen showed `Running hook` and no overlay. No `blocked` report arrived while any hook was running. Runs a, b, c and e stayed `working` for the whole hold. [run: `*.log`, `*.poll.log`]

### 4. Timeout

- Default: `timeout_sec.unwrap_or(600).max(1)`. [code: `hooks/src/engine/discovery.rs` `normalize_command_hook`] Docs: "If `timeout` is omitted, Codex uses `600` seconds for most hooks." [docs: hooks page]
- gx sets no `timeout`, so it gets 600 s. [code: `harness/codex.go` `codexHookGroup`]
- At the limit Codex printed `Hook failed` / `hook timed out after 600s` (and `15s` in run c), then started the reviewer. [run c, d]
- The kill is SIGKILL on the process group. The probe handled SIGTERM, SIGINT, SIGHUP, SIGQUIT, SIGPIPE and SIGUSR1 and logged none; a detached watcher saw the process disappear. [run c, d; code: `hooks/src/engine/command_runner.rs` `ProcessTreeGuard`, `utils/pty/src/process_group.rs` `kill_process_group`]

The diagnosis run stopped at 3.5 minutes, which is under this limit.

### 5. Esc

Esc at 707.906. OSC `idle` at 707.942 (+36 ms). Hook gone at 707.986 (+80 ms), with no signal logged. The screen read `Conversation interrupted`. The rollout has `aborted by user after 23.0s` and `turn_aborted`. No reviewer started. [run e] The kill is the same SIGKILL as above. [code]

For gx, `signal.NotifyContext` in `cmd/agent/agent_permission_request.go` never fires on Esc or timeout, so the deferred `holder.ClearPermission` does not run and `permission-request.json` stays. The diagnosis saw the stale file after an interrupt. For the timeout this is [code] only: gx's own hook was not run here.

## Long hold: the turn ended while the hook was still running

Seen once, in run d [run]:

- The model calls the shell through the `exec` tool. After 31 s the tool returned `Script running with cell ID 1`, while the approval was still held. The model called `wait` repeatedly.
- At 393 s it gave up and answered "The tool returned no exit status, so execution remains unconfirmed". OSC sent `done` (1079.033), with the hook still alive.
- At 600 s the hook timed out, the reviewer allowed the call, and the command ran at 10:34:51, 3.5 minutes after the turn ended.
- 27 s later the TUI still showed `Running sudo -n true` and `Working (10m 36s)`, with the last OSC report `done`.

So a held approval can leave a session that reads done and can still run the command later. How long the model waits is its own choice, so the 393 s will vary. [not confirmed: whether a second run does the same, and whether a `deny` or `allow` from a hook after the turn ends is still applied.]

## What this means for gx

- With `--approve-for-me`, gx's hook is a gate in front of the reviewer. While it holds, only `permission-request.json` shows that anything waits.
- Printing nothing does not "show Codex's own dialog", as the comment in `agent_permission_request.go` says. It hands the call to the reviewer. A person sees a dialog only with `approvals_reviewer="user"`.
- Two designs follow. Keep the hook as the person's gate and mark the session Blocked from the request file. Or drop the hold (or exit at once) and let the reviewer decide, with no card at all.
- Either way, the request file needs a clear that does not depend on the hook process.

## How the runs were made

- tmux 120x40, a scratch git repo as cwd, one scratch `CODEX_HOME` per run (a copy of `auth.json`, a config that trusts the cwd, `model_reasoning_effort = "low"`, model `gpt-6.2-sol`).
- Flags: `--approve-for-me --no-daemon --dangerously-bypass-hook-trust -c check_for_update_on_startup=false -c sandbox_workspace_write.network_access=true -c disable_paste_burst=true`, and the hook through `-c hooks.PermissionRequest=[...]`. Run f replaced `--approve-for-me` with the user reviewer, `on-request` and `workspace-write`.
- `hook.py` logs the pid, the stdin payload and signals, forks a watcher for the death time, holds, and exits 0 with no output. `wrap.py` sits between tmux and Codex, answers the OSC 7501 probe and logs each report. `poll.py` reads the screen and rollouts every 50 ms.
- The hook payload has `hook_event_name`, `session_id`, `turn_id`, `transcript_path`, `cwd`, `model`, `permission_mode` (`default`), `tool_name` (`Bash`) and `tool_input` (`command`, `description`). It has no call id. [run a]
- No `gx server` command ran. gx's hooks and the person's `~/.codex` settings were not used or changed (only `auth.json` was copied, and the copies were deleted). The upload target uses the reserved `.invalid` domain and the file held fake values.
- Files in `/private/tmp/claude-501/-Users-david-dev-gx-question-detection-design/82b3c46d-4318-47c0-a096-17873b06f636/scratchpad/approval/`: `log/<run>.log`, `log/<run>.poll.log`, `ch-<run>/sessions/`, `src/` (Codex source files), the scripts.
- Limits: one run per case, one model.

## Not confirmed

- A hook that returns `allow` or `deny` after a long hold. Only the code was read for these.
- gx's real hook under timeout. A run with an isolated agent dir would show the leftover file.
- A write outside the workspace as the escalation. Only shell escalations ran. `apply_patch` and MCP approvals use the same function. [code]
