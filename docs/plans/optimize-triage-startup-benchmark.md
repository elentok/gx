# Run plan: Startup cost benchmark

Ticket: `gx:optimize-triage/03`. Nothing below runs before the person approves it.

## Question

What does one Verify worker cost to start and run as a gx-driven agent, against a subagent in the
triage session?

## Fixed for every arm

- The six frozen follow-ups of the November 29 benchmark (939, 940, 983, 1057, 1058, 1059), source
  revision `899fc2fca`.
- The compact rubric prompt, with the same frozen ticket and git history files.
- The reply is JSON in the final message.
- Both gx arms use the PTY runner, gx's default. The headless runner is not tested, because gx
  uses it only when the config sets it.
- Claude uses `claude-sonnet-5-5` at effort `medium`. Codex uses `gpt-6.2-sol` at effort `low`.
  These are the configured worker settings.
- Six workers start together in each arm, as a real triage does. Codex subagents run in waves if
  its subagent cap requires it. Arms run one after another.
- Disposable gx homes and runner state under `/private/tmp/gx-triage-startup-bench/`. The live
  Triage record and ticket store are never touched.

## Worker arms (36 runs)

| Arm | How it is launched | Workers |
| --- | --- | --- |
| Claude, gx default | gx PTY runner with a queue agent's launch arguments | 6 |
| Claude, gx lean | gx PTY runner, no user settings, MCP or skills, tools `Read,Grep,Glob` | 6 |
| Claude, subagent | one fresh triage-like session starts six `general-purpose` subagents | 6 |
| Codex, gx default | gx PTY runner with a queue agent's launch arguments | 6 |
| Codex, gx lean | gx PTY runner, MCP servers, plugins, apps and skills off where config allows | 6 |
| Codex, subagent | one fresh triage-like session starts six subagents | 6 |

## Probes (7 runs, one short turn each)

Each probe asks for the reply `ok` and shows what one part of the startup context costs.

- Claude: gx default, gx lean, lean plus `Bash`, lean with a short own system prompt.
- Codex: without `AGENTS.md`, without MCP servers and plugins, without skills.

## Expected allowance use

These are estimates. The Claude numbers come from the November 29 workers. Codex has no earlier
triage data.

| | Claude | Codex |
| --- | --- | --- |
| Runs | 18 workers, 1 parent, 4 probes | 18 workers, 1 parent, 3 probes |
| Cache writes | about 0.9M | not reported |
| Input, mostly cached | about 4M | 3M to 7M |
| Output | about 130K | about 100K |
| List price | $5 to $7 | not estimated |
| Time | about 25 minutes | about 25 minutes |

## Stop rules

- Claude stops when the summed list price passes $10. The script computes it from the session
  files after each arm. A PTY session has no per-worker cost cap, so each worker has a 5-minute time
  limit instead.
- Codex stops when its five-hour window rises by more than 15 points. The script reads this from the
  session files after each arm.
- A failed run is retried once, then reported as failed.

## Report

- Per worker: first response cache writes, total cache writes, cache reads, output, uncached input
  and elapsed time.
- The parent session's own use in the subagent arms.
- Per kind of session: system prompt size, `CLAUDE.md` or `AGENTS.md`, skill list and tools, and
  which of them a worker can skip.
- Whether each reply parsed, and its verdict and route, so a lean arm that gets worse is visible.

## Limits

- Six rows give an estimate, not a firm number. Account quota per token stays unknown.
- Lean Claude workers have no `Bash`. A real worker needs `git log`, or gx must supply the history
  as these frozen files do.
- The snapshot folder has no auto-memory. A real worker in the repo would also load it.

## Tasks

- [x] Write the driver script on branch `prototype/optimize-triage-startup-cost`
- [x] Run the Claude probes and arms
- [x] Run the Codex probes and arms
- [x] Write the findings to `docs/research/` on that branch
- [x] Record the ticket Resolution and the map's decision line
