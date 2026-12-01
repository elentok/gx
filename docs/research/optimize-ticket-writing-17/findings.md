# Benchmark run script

Map ticket `optimize-ticket-writing/17`. Built on 2026-12-01. No paid runs.

The script runs one pipeline on one frozen spec and measures it. It lives in this folder, on
branch `research/optimize-ticket-writing-run-script`.

## Files

| File | Job |
| --- | --- |
| `bench.py` | CLI |
| `drive.py` | Drives the headless sessions |
| `cap.py` | Spending cap of a run |
| `login.py` | Copies the login into the run home and deletes it |
| `measure.py` | Time, tokens, cost, writer peak context |
| `fetchcheck.py` | Flags runs that fetched the public project |
| `grade.py` | Blind grader inputs |
| `backup.py` | Archive of the frozen set and its checksum check |
| `agents/gx-writer.md` | Claude lean writer agent |
| `prices-claude-2026-12-01.json` | Price table (input of a run) |
| `tests/` | Tests with a fake agent |

It also changes `../optimize-ticket-writing-04/new_run.py`, and copies `extract.py` (ticket 01) and
`reprice.py` (ticket 13) unchanged.

## How to run

From the repo root, with `B=docs/research/optimize-ticket-writing-17` and `P=` the price file of the
run day:

```sh
python3 -I $B/bench.py run --harness claude|codex \
  --pipeline today|small-writers|spec-slicing \
  --spec better-code-review|back-fwd-nav|deliver-primitive \
  --gx <pipeline gx> --lint-gx <today gx> --prices $P --paid-run-approved --max-cost-usd <dollars>
```

- Other commands: `preflight` and `test` (the paid setup check) take `--harness --gx --prices`;
  `measure <results>`; `grade --spec S --out DIR <results>...` (the key is written beside the grader
  folder); `backup --verify`; `cleanup <run folder>`.
- Results: `~/.local/share/gx-bench/optimize-ticket-writing/runs/<id>/`.
- Exit codes: 0 good, 1 failed, 3 throw the run away, 4 capped.
- Fallback logins: `--claude-oauth-token-file`, `--codex-login`.

## Choices made here

- Sessions are headless: `claude -p` with stream-json, `codex exec --json` plus `resume`. No PTY.
- Claude runs with `--permission-mode auto`. The main model is the worker tier of the gx config
  (`--model` and `--effort` override it).
- A `Next:` line starts a fresh session. Any other turn end before publishing gets the fixed reply.
  Each session's first message states the replay rules.
- Time and cost stop when the `-impl` epic turns `open`. Time is the sum of the turns, with
  background waits. Per-ticket numbers are given for implement tickets and for all tickets.
- The lean writer is installed for Claude `small-writers`, `spec-slicing` and `test`. The variant
  skills must name `subagent_type: gx-writer`.
- Off or denied: account connectors, Codex apps, `npx`, `bunx`, `pnpm dlx`. Token values are blanked
  in run files.

## Verified, without a model

- 33 tests pass: `GX_BENCH_GX=<gx> python3 -I $B/tests/test_bench.py`. They use a fake agent in the
  real sandbox on the frozen set, with real ticket publish, lint and grading. Logins are fake. The
  login copy is gone after success, failure, SIGTERM, SIGKILL and `cleanup`.
- Real binaries, network denied, no login: Claude accepted the flags, expanded `/gx-design`, listed
  `gx-writer` and `gx-unslop`, and had no web tool or MCP. `codex exec` loaded the `gx-design` skill,
  `resume` worked, and there was no web search tool. A run sees only the system keychain.
- Backup: `~/.local/share/gx-bench/optimize-ticket-writing/frozen-v1.tar.gz`
  (sha256 `c6a2eaf3061689b87ded0789986d9179878ef42e0c131c329fef9186e19aa301`). A restore matches 388
  manifest checksums and 13 commits, and passes `git fsck`. It still has to be copied to another disk.
- `gx check` was not run.

## Not verified (for "Benchmark test runs")

- Whether `~/.claude/.credentials.json` exists and Claude accepts the copy. Codex with an empty
  refresh token under this sandbox.
- A full real session: auto-mode denials, background task events, real token rollouts, the lean
  writer's context and preload.
- `codex exec` may exit while writers still run (`metrics.json` notes it).
- Codex lists a `request_user_input` tool in `exec`.
- The fetch check misses fetches inside script files or built URLs.

## Where it differs from earlier tickets

- "Benchmark after reprice" wants the lean writer checked in a gx session. These sessions do not go
  through a gx server.
- "Benchmark replay rules" says the login is copied without the refresh token. Codex keeps the field,
  empty. "Codex writer state probe" showed Codex accepts that.
- The "Frozen spec set" sandbox allowed the live `~/go/bin/gx` and the module cache, which has an
  `elentok` download folder. Both are now blocked.
- `new_run.py` gives Codex the full global rules; live Codex lacks them ("Lean writer agent type").
  Not changed. The live `~/.codex/config.toml` is not copied.
- Codex prices (`gpt-6.2-sol`, `gpt-6-astra`, `gpt-6-luna`) were added to the price file on
  2026-12-01, from OpenAI's pricing page. The 30m write price stands for `cache_write_5m`.

## Paid test runs ("Benchmark test runs", 2026-12-01)

Both used `bench.py test`, today's gx `v0.54.1-224-gf4caf0279`, spec `better-code-review`. Every
script check passed on both: sign-in with the copied login, both subagents wrote their file and the
run store, the sandbox blocked the live store. No fetch hits, no redacted files, no killed leftovers.

| | Claude 2.1.333 | Codex 0.172.0 |
| --- | --- | --- |
| Main model, medium | `claude-sonnet-5-5` | `gpt-6.2-sol` |
| Wall time | 24 s | 45 s |
| Cost | $0.17 (equal to the CLI's own count) | $0.20 |
| Writer 1 context, first / peak | 8,260 / 9,278 (`gx-writer`) | 15,186 / 17,139 |
| Writer 2 context, first / peak | 15,256 / 19,276 (general) | 15,186 / 26,874 |

- Lean writer, headless: tools Bash, Read, Edit, Write, SubagentHandback. It reported the `gx-unslop`
  text as preloaded. The general subagent saw only its description. Not checked in a gx session.
- Claude ran with `--min-login-hours 1.5`.
- Codex lists `functions.request_user_input` (Plan mode) in `exec`.

### Script changes after the runs (checked without a model, not by a paid run)

- The sandbox blocked `/tmp/claude-<id>-cwd`, so Claude Bash calls exited 1. The profile now allows
  that file name only.
- `gx agent model worker` in the Codex run returned `sonnet`, because the run set no `GX_AGENT`.
  `run.sh` now sets it to the harness.
- Check: in a fresh run folder per harness, the cwd file writes and another `/tmp` file is blocked.
  `gx agent model` returns `haiku`, `sonnet`, `opus` for Claude and `gpt-6-luna`, `gpt-6.2-sol`,
  `gpt-6-astra` for Codex. The 33 tests pass with both gx builds.

## Spending cap (ticket 21)

- A paid `run` needs `--max-cost-usd <dollars>`. A paid `test` without it gets a $1 cap. The cap
  covers one run, not a series of runs.
- The script uses the prices and counting of `measure.py` on every Claude and Codex transcript in the
  run folder, subagents included. Codex writes `token_count` only after the response's tool call, so
  the cap also counts the earlier `token_usage_record`. For Claude it takes the CLI's own count, known
  at each turn end, when that is higher.
- A separate thread checks every 15 s (`--cost-check-seconds`, at most 30). The script also checks
  before each message it sends.
- Over the cap, the script kills the run's processes, removes the login copy and collects the results.
  The status is `capped`, the exit code is 4 and `run.json` has `cost_cap`. A run that ends over the
  cap is `capped` too.
- The script also stops a run, with status `failed`, when it cannot know the cost:
  - a model has no price;
  - transcripts stay unreadable, or hold a broken complete line, for two intervals;
  - the agent's output shows a response that no transcript holds after `--cost-grace-seconds`
    (default 180, at most 600). A transcript that holds other responses gets three times as long.
- The script ignores a last line without a newline, because the agent is still writing it.
- Overshoot is at most the calls in flight during one interval. These are the calls recorded since the
  last check and the calls still running at the kill. The final cost can miss the running ones.

Limits of the cap:

- A response counts only once the agent writes it to a transcript. If a transcript stays missing, the
  run spends uncounted money for the grace time.
- A Claude call that no transcript records shows only in the CLI's count, so only at a turn end.
- The cap misses an agent started inside the run that writes no transcript, or writes it elsewhere.
- A process that left the run folder, and does not name it, can survive the kill.
- The script ignores Ctrl-Z. `SIGSTOP` on the script stops the checks but not the agent. If the script
  dies, the login watcher kills the run. If both die, nothing stops it.

Verified without a paid run:

- On both saved test runs the live cost equals the saved cost: $0.172974 for Claude and $0.195663 for
  Codex. A replay of their transcripts line by line never went above it. Nobody has checked the cap on
  a running paid session.
- 57 tests pass with both gx builds, `v0.54.2-0.20261201081115-c93a5a21d4a7` and
  `v0.54.2-0.20261201094254-9f8da3fa99d8`.

## Claude login source (2026-12-01)

The default Claude login is now the macOS keychain item `Claude Code-credentials`
(`--claude-login keychain:<service>`, or a file path as before). `~/.claude/.credentials.json` was a
stale leftover that a renewal does not update. The script reads the item with
`security find-generic-password`, outside the sandbox, and never writes or deletes it. The run copy
still has no refresh token, and `check_keychain` still refuses a run that can see the keychain.

## Permission mode and sandbox (2026-12-01)

Auto mode's classifier denied the spec subagent of the first real Claude run, so that run is invalid.
Claude now runs with `--permission-mode dontAsk` and an allow list (`CLAUDE_ALLOWED` in `drive.py`),
chosen by the person. The sandbox now denies every write outside the run folder, `/dev` and Claude
Code's own scratch files. The Go build cache is an APFS clone inside the run folder, and the module
cache is read-only. The two earlier Codex runs used the older, wider sandbox.
