# Writer hand-in assumptions (optimize-ticket-writing/11)

Tests the two assumptions behind `optimize-ticket-writing/05` ("Writer progress view").
Code citations are on `main` at `d9797ac1f`. Codex source is
[openai/codex `rust-v0.172.0`](https://github.com/openai/codex/tree/rust-v0.172.0/codex-rs),
the installed version. Claude Code installed: 2.1.333. No agent session was started.

## Verdicts

| Assumption | Claude | Codex |
| --- | --- | --- |
| 1a. A writer can run a command that writes into the Design's ticket-store folder | holds | holds for a gx-launched session |
| 1b. The draft manifest folder is writable | holds | holds with today's launch flags |
| 2a. The transcript gives a stable writer name | holds while the main agent follows the skill; a number is not unique per session | does not hold today |
| 2b. Running and finished state | holds | holds for a first run; a follow-up task stays "finished" |
| 2c. Failed state | holds (data), the subagent page has no "failed" status | does not hold in gx; the data should be there, unproven by transcripts |

## 1. Writing from a writer

### Claude: holds

- gx starts every Claude agent in `--permission-mode auto` unless a configured flag names another
  mode (`harness/claude.go:34-39`). This machine's `~/.claude/settings.json` has no `sandbox` key,
  and gx's `agents` config has no extra Claude args.
- Subagents run in the main conversation's auto mode, and the classifier checks their calls with the
  same rules ([sub-agents docs](https://code.claude.com/docs/en/sub-agents)).
- Local transcripts: Bash calls in subagents naming `gx tickets set` (55), `section` (30, with
  `--append`), `publish` (64) and `follow-up` (141) returned without error; 9 write calls across
  these four returned an error (not examined). Inside `writer N` subagents, calls naming `close` (4),
  `add` (5) and `follow-up` (8) returned without error. The match is on the command
  string, so it proves the call ran, not which folder it wrote.
- Not covered: a person who turns on Claude's OS sandbox, or whose auto mode rules refuse the
  command. Neither is configured here.

### Codex: holds for a gx-launched session

A Codex Design session is a server session. Its writable roots are:

| Root | Source |
| --- | --- |
| session cwd (the Design worktree), `/tmp`, `$TMPDIR` | Codex `workspace-write` default; gx passes `--approve-for-me` and `network_access=true` and sets no `exclude_*` flag (`harness/codex.go:294-325`) |
| git dir and common git dir of the worktree | `harness/codex.go:73` |
| **the project's ticket-store folder** (every map and `-impl` epic) | `server/sessions/sessions.go:472-481` |
| project locks, Go caches, gx `check` and `brief` data, follow-ups epics | `server/projects/codexroots.go:21-52` |
| `config.toml` `writable_roots` and `agents.writable-directories` | `harness/directories.go:25-64`, `server/sessions/sessions.go:354` |
| per-session `checkout-bin` and Playwright daemon folders | `harness/codex.go:155-172` |

Evidence:

- Writer subagents get the same sandbox. Codex docs: "Subagents inherit your current sandbox
  policy" ([subagents](https://learn.chatgpt.com/docs/agent-configuration/subagents)). In 31 of 31
  local child rollouts, the child's last `turn_context.sandbox_policy` equals the parent's last one.
- 44 local rollouts have a ticket-store project folder as a writable root, all `workspace-write`
  with network on. None of the local rollouts is a Codex Design session (no `-design` cwd), so the
  Design case rests on the shared launch code.
- Free probe with `codex sandbox` (no model call), disposable HOME and store, roots shaped like the
  table, `/tmp` and `$TMPDIR` grants switched off: writing and atomic rename in the map folder
  worked, a gx binary built from `main` ran `gx tickets section --append` on a
  disposable ticket, and writes to `/tmp`, `$TMPDIR` and another folder were denied. The roots list
  was written by hand, not produced by a live server.
- The server ping works too: a connect to a disposable unix socket outside every root succeeded
  with `network_access=true`. The
  [security docs](https://learn.chatgpt.com/docs/agent-approvals-security) describe a socket
  allowlist only under the network proxy.

Limit: a Codex session started by hand, outside gx, has only the `config.toml` roots. This
machine's list does not include the ticket store, so `draft submit` would need an approval there.

### Draft manifest folder

- The skill says "a scratchpad file" and names no folder (`skills/gx-to-tickets/SKILL.md:394`).
- Claude: writers already edit the body files next to the manifest with Edit, in the current flow.
- Codex: `/tmp` and `$TMPDIR` are writable with gx's flags (probe run B, default grants: both
  writes worked). A folder anywhere else outside the roots is denied. A person who sets
  `exclude_slash_tmp` or `exclude_tmpdir_env_var` in `config.toml` loses these, because gx does not
  override them.
- Correct fix if the guarantee should not depend on temp grants: `gx tickets draft` keeps the
  manifest and bodies in the Design's ticket-store folder. That folder is a root by construction,
  survives a reboot, and is where the progress file goes.

### Note for the storage design

The store watcher reacts to files with `.md` in the name and to directory changes
(`server/index/watch.go:134-148`). A new progress file of another type would not trigger it. The
ping (`cmd/ticketref/ping.go:14-32`, route handler `server/index/watch.go:154`) forces a rescan but
is silent on failure. The implementation needs a rescan step that publishes the Design change (as
`server/triage` does), and a lock around the progress file because writers submit in parallel.

## 2. Writer name and state from the transcript

### Claude

Name: holds, with conditions.

- The skill requires a description that starts with `writer N`
  (`skills/gx-to-tickets/SKILL.md:337`). gx uses the description as the record label
  (`transcript/background_task.go:71`, `transcript/taskrecords.go:143`).
- Local transcripts: 46 sessions, 169 `writer N` Agent calls. 157 started, each with a sidecar
  `agent-<id>.meta.json` holding `description` and `toolUseId`. 12 calls failed at once with
  `InputValidationError`, so they have no agent. The scan selects calls by this prefix, so it cannot
  show how often a main agent named a writer differently.
- 4 sessions reuse a writer number (a second wave or a retry). gx must take the newest call per
  number, or scope names to the current plan.

State: holds.

- Start: `toolUseResult.status = async_launched` with `agentId` (`transcript/taskrecords.go:195`).
- End: a `<task-notification>` with `completed`, `failed`, `killed` or `stopped`
  (`transcript/taskrecords.go:18-23`, `:270-310`). Seen locally for writers: `completed` and
  `failed`. Seen for other agents: `killed` and `stopped` too.
- A resumed writer goes back to running (`transcript/taskrecords.go:250`). Seen in local
  transcripts, including `failed`, then resumed, then `completed`.
- A background subagent that dies on an API error is marked failed
  ([sub-agents docs](https://code.claude.com/docs/en/sub-agents)).

Two mapping rules the design needs:

- A record can finish with no outcome: session exited, server run restarted, or 2 hours old
  (`server/sessions/chat/tasks.go:69-94`, `transcript/background_task.go:38`). The writer card must
  read that as failed when tickets are still unwritten.
- The subagent page only knows done, running, stopped and not available
  (`server/sessions/chat/subagentpage.go:92-103`). "Failed" must come from the task record's
  outcome.
- "Completed" does not mean every ticket was handed in. Ticket state must come from `draft submit`.

### Codex

Name: does not hold today.

- `task_name` allows only lowercase letters, digits and underscores
  (`protocol/src/agent_path.rs:125-147`). `writer 1` is refused.
- The skill only describes Claude's "Agent call a description"
  (`skills/gx-to-tickets/SKILL.md:337`). No local Codex rollout spawned a writer, so nothing shows
  what name a Codex main agent would pick.
- Fix: the skill requires `task_name: writer_N` on Codex, and gx matches `writer N` and `writer_N`
  by number. gx already reads `task_name` as the label (`codexsession/rolloutscan.go:352-360`,
  `codexsession/chat.go:183-186`).
- A path is reserved while the agent is in the tree
  (`core/src/agent/registry.rs:303-316`, "agent path already exists"). A retry should use
  `followup_task` or a new suffix such as `writer_1_2`.
- Multi-agent v1 models (`gpt-5.6-luna` and `gpt-reserve` in this machine's `models_cache.json`) are
  outside this check: all 32 local spawn calls are v2 shaped with `task_name`. gx's reader expects
  v2 events.
- The cap is 3 subagents on v2 (`skills/gx-local-tracker.md:256`), and one local spawn failed with
  "agent thread limit reached". More than 3 writers need waves.

Running and finished: holds for a first run.

- Running: `item_completed` `SubAgentActivity` `started`, keyed by the spawn call id
  (`codexsession/rolloutscan.go:441-448`). Seen for 31 of 32 local spawns (the other is the thread
  limit failure).
- Finished: `SubAgentActivity` `completed` (`:449-452`). Seen for all 31.
- This relies on paginated rollouts, which all local parents use. In legacy history mode only
  `completed` is stored as an item (`rollout/src/policy.rs:158-160`, `:239-252`), so gx would miss
  `started`.
- A completed agent that gets more work stays "finished": `endSubagent` sets the end once and no
  later event reopens it (`codexsession/rolloutscan.go:374-380`). 3 local agents were `interacted`
  with after completing.

Failed: does not hold in gx.

- gx records no outcome for a Codex subagent (`codexsession/rolloutscan.go:374-380`), ignores
  `interrupted`, and the page shows any parent-reported end as done
  (`server/sessions/chat/subagentcodex.go:44-53`).
- Codex emits `completed` activity only for a successful turn
  (`core/src/agent/control/completion.rs:51`). An errored child produces no activity, so gx shows it
  running until a fallback ends it.
- A spawn that fails has no `started` event, so its record also stays running.
- Where the data is, from source: the child's `TurnComplete` carries `error`
  (`protocol/src/protocol.rs:2497-2507`) and `TurnAborted` carries a reason, and both are persisted
  (`rollout/src/policy.rs:135-140`). Status rules are in `core/src/agent/status.rs:6`. The parent
  also gets a plain-text final message starting "Agent errored:"
  (`core/src/session_prefix.rs:20-41`). `interrupt_agent` emits `interrupted` activity.
- No local child rollout ends in an error or abort, so the on-disk failed shape is unproven. A scan
  of all local rollouts found no `task_complete` with `error` at all.

Change that would make it hold:

1. Take each Codex writer's state from its child rollout's last own turn event: `task_started` is
   running, `task_complete` without `error` is finished, with `error` is failed, `turn_aborted` is
   stopped. This also reopens a writer after `followup_task`.
2. Mark a spawn call whose output is an error as failed.
3. Keep the same no-terminal-event fallback as Claude (a killed process writes nothing).

## What only a paid run can prove

One Codex run, after approval: a gx-launched Codex Design session on a disposable store, current
default model, that spawns three subagents.

- `writer_1` runs a gx write into the map folder and a write beside the manifest, then ends. Proves
  1a and 1b end to end, with the roots a real server builds.
- `writer_2` is stopped with `interrupt_agent`. Proves the `interrupted` activity and the child's
  `turn_aborted`.
- `writer_1` then gets a `followup_task`. Proves the reopen events.
- `writer_3` is made to end in a turn error. Proves `task_complete.error` on disk, and whether the
  parent gets the "Agent errored" message. There is no sure way to force this. An unreachable model
  provider or a context overflow are candidates, and a bad model name may fail at spawn instead.

Claude needs no paid run for these two assumptions.

## Open questions

- Should the draft manifest and bodies move into the Design's ticket-store folder?
- With at most 3 tickets per writer, 14 tickets need 5 writers. Does Codex run them in waves, and
  how does the page show a writer that has not started?
- Which call wins when a writer number repeats?
- Are multi-agent v1 models supported for Design sessions, or refused?

## How the local evidence was read

Scripts printed only tool names, argument keys, `task_name` and description labels, status values,
sandbox policy fields, paths of writable roots and counts. They read `~/.claude/projects` and
`~/.codex/sessions`. Counts are for this machine on 2026-12-01.
