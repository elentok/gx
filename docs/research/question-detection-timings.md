# Question detection: timings on real Claude and Codex

Ticket: `gx:question-detection-impl/33` (spec story 10). Date of the run: 2026-11-28.

## Result

- Every prompt that should show a card showed one. A Codex approval turned the session Blocked, which is all it should do.
- One row missed its target. A denied Queue agent permission cleared in 487 to 517 ms against 300 ms (`gx:follow-ups/988`). Timed again on 2026-12-01 after the fix, it met the target: 184 to 253 ms (see [Queue agent deny, timed again](#queue-agent-deny-timed-again)).
- `gx claude doctor` exited 0. `gx codex doctor` failed three checks, and exits 0 after the fixes in this ticket.

## Versions and setup

- Claude Code 2.1.332, model `claude-haiku-5-5`, low effort.
- Codex 0.171.0, model `gpt-6.2-sol`, low effort.
- gx `v0.53.1-0.20261128170144-c66a2c16f297` (commit `c66a2c16f`), PTY runner, 50 rows, 200 columns for chat sessions.
- A scratch `gx server` ran in the foreground with a temporary `HOME`, `XDG_STATE_HOME`, `XDG_DATA_HOME` and `XDG_CONFIG_HOME` under `/private/tmp/qdt`. Every client command ran through a wrapper with a cleared environment that pointed at it.
- A `claude` wrapper gave Claude the real `HOME`. The temporary `HOME/.claude` linked to the real one.
- `CODEX_HOME` was a temporary folder with a copy of `auth.json` and a config that trusted the scratch repo.
- The server was ended with `kill` on its own PID. The three agent holders it left were ended by their PIDs.
- The temporary `CODEX_HOME` was deleted. The `.claude` link was removed without touching its target.
- No `gx server start`, `stop`, `restart`, `install` or `uninstall` ran. The real `~/.codex/config.toml` (same hash), `~/.codex/auth.json` and `~/.claude/settings.json` (same modification times and sizes) were not written. The list of folders in `~/.claude/skills` did not change.

## How the times were taken

- A Python monitor asked for the chat (`GET /v1/sessions/chat`), the session list, the holder status and screen, Claude's pid status file, the `ask-holds/` folder, the session's raw output log and the Codex rollout. It logged each change with an epoch-millisecond stamp.
- **Poll resolution: about 75 ms** on average between two polls of one source. The monitor asked for a 10 ms sleep and did not get it. The worst gap was usually under 270 ms, with single gaps up to about 450 ms on the chat and session list reads.
- Show runs from the signal to the first chat read that holds the card. For the Claude and Codex question rows and the plan and permission rows, the signal carries its own stamp (hook marker file time, Claude's `statusUpdatedAt`, rollout line `timestamp`), so each show time is an upper bound.
- The Codex approval show time compares two polled sources, so it can be off by one poll gap in either direction.
- Clear runs from just before the `gx agents answer`, `gx agents keys` or `gx server agents answer` command started to the later of "session no longer Blocked" and "card gone". It includes the command's own start time (20 to 140 ms), so it is an upper bound.
- The web page and push timing were not measured.

## Timings

Times are the lowest and highest run, in milliseconds.

| Prompt | Runs | Show, measured | Show target | Clear, measured | Clear target | Verdict |
|---|---|---|---|---|---|---|
| Claude question held by the hook | 4 (2 answers, 2 Esc) | 9 to 84 | 300 | 122 to 224 | 300 | met |
| Claude question read from the screen | 4 (2 answers, 2 Esc) | 95 to 152 | 500 | 107 to 231 | 300 | met |
| Claude plan | 4 (2 accepted, 2 Esc) | 63 to 158 | 300 | 157 to 192 | 300 | met |
| Claude permission, no side panel | 3 (2 answers, 1 Esc) | 69 to 93 | 300 | 106 to 193 | 300 | met |
| Claude permission, with the side panel | 3 (2 answers, 1 Esc) | 87 to 163 | 300 | 104 to 195 | 300 | met |
| Codex question | 5 (3 answers, 2 Esc) | 13 to 80 | 300 | 60 to 164 | 300 | met |
| Codex approval dialog (Blocked state only) | 4 (2 approved, 2 Esc) | 26 to 38 | 300 | 53 to 115 | 300 | met |
| Queue agent permission, allow | 2 (1 for show) | 85 | 1000 | 104 to 125 | 300 | met |
| Queue agent permission, deny | 2 | 59 to 111 | 1000 | **487 to 517** | 300 | clear missed, `gx:follow-ups/988` |
| Queue agent permission, deny, `c53f57005` | 3 | not timed | 1000 | 184 to 253 | 300 | clear met |

## Notes per row

- **Held question.** The signal is the hook's marker file.
- **Question read from the screen.** A `gx` wrapper on the hook's `PATH` exited 1 for `agent ask-question`, so Claude drew its own dialog. Releasing a held question (`"release": true`) gives no card. That is intended: `askScreen` skips a question the person handed back to the terminal.
- **Plan.** One of the four runs had the side panel on screen.
- **Permission.** The scratch repo's `.claude/settings.json` asked for `Bash(touch *)`. The panel runs were in a session that had written files, and the monitor saw the panel on screen.
- **Codex question.** One-question web answers, refused in the diagnosis run, were accepted.
- **Codex approval.** gx launches Codex with `--approve-for-me`, which shows no dialog. For this row a `codex` wrapper removed that flag and set `approvals_reviewer="user"`. Four more runs before these also turned Blocked and cleared, but the monitor did not yet record the OSC 7501 report, so they have no show time.
- **Queue agent.** A third allow was answered before its monitor attached to the show signal, so it counts for clear only.

## Queue agent deny, timed again

Ticket: `gx:follow-ups-2026-11-30/108b`. Date of the run: 2026-12-01.

- gx `v0.54.2-0.20261130221134-c53f57005ec7` (commit `c53f57005`), which reads a session's transcript by its direct path before globbing. Claude Code 2.1.332, model `claude-haiku-5-5`, low effort, PTY runner.
- The scratch server was set up as above, under `/private/tmp/qd108b`, with one difference: the temporary `HOME/.claude` linked only `sessions` and `projects` to the real ones.
- Each run was a new Queue agent on its own ticket, so each one did a session's first transcript lookup. The deny was sent 3 s after the card showed, with `gx server agents answer <ticket> deny`.
- A Python monitor polled the session list and the chat only. The mean gap between two polls was 67 to 79 ms, and the worst was 104 ms.

| Run | Command took | Card gone | No longer Blocked (clear) |
|---|---|---|---|
| 1 | 126 | 94 | 184 |
| 2 | 261 | 170 | 253 |
| 3 | 227 | 155 | 240 |

Times are in milliseconds from just before the command started. Claude's `statusUpdatedAt` for `idle` was 83 to 128 ms.

The old runs and these differ in more than the fix (gx build, monitor load), and the cause of the old miss was never measured.

The server was ended with `kill` on its own PID, after `gx server tickets cancel --stop` ended the agents. The two links were removed without touching their targets. No `gx server start`, `stop`, `restart`, `install` or `uninstall` ran. `~/.claude/settings.json`, `~/.codex/config.toml`, `~/.codex/auth.json` and the list of folders in `~/.claude/skills` did not change. Claude left a trust entry in `~/.claude.json` and transcripts under `~/.claude/projects/-private-tmp-qd108b-proj*`.

## Doctors (V50)

- `gx claude doctor --runner pty` ran once on `c66a2c16f` and exited 0. It warned that 2.1.332 is newer than the test fixtures (2.1.293). `permission-dialog` was skipped for lack of a live driver, and `permission-dialog-panel` passed.
- `gx codex doctor` exited 1 on `c66a2c16f`, in two runs (the second with `--record`). After the fixes it exited 0 with every check passing, including a warning that 0.171.0 is newer than the fixtures (0.166.0). The three failures and their causes:
  - `question-flag`. The doctor named a `CODEX_HOME` folder it never created, and real Codex refuses that.
  - `question-dialog`. The session carried the loop prompt, which tells Codex never to use `request_user_input`.
  - `permission-dialog`. The check looked for a `Blocked by hook` title. Real Codex asks `Would you like to run the following command?`. The check now reads that dialog. gx's own `codexui.ParseDialog` is unchanged (`gx:follow-ups/960`).
- Before the Codex doctor, `gx codex setup --yes` installed the managed rules into the temporary `CODEX_HOME`.

## Left on the machine

- Claude added trust entries for the scratch folders to `~/.claude.json`, transcripts under `~/.claude/projects/-private-tmp-qdt-proj*`, and a plan file under `~/.claude/plans/`.
