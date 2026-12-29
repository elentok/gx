---
name: gx-investigate
description:
  Investigate a reported gx/ralph-loop bug — tickets stuck in the queue, wrong scheduling
  decisions, ticket status or Queue-tab state that looks wrong, a stalled or misbehaving agent
  session, or gx itself (server or TUI) using too much CPU. Gives the ralph-loop background and the log/state-file inventory needed to diagnose
  from evidence instead of guessing. Never edits product code; may repair ralph-loop state (merge,
  start over, resume a stuck ticket) with the human's explicit go-ahead. Publishes findings as a research
  ticket or a report.
---

# gx Investigate

Follow the [Shell rules](../gx-shell-rules.md).

Diagnose a gx/ralph-loop bug report by reading the state it actually left behind, rather than
re-deriving behavior from source alone.

## Background: the ralph-loop process

`ralphloop.Run` drives every unblocked ticket in one epic to completion, up to `MaxParallel`
concurrently (default 2). Each ticket's status comes from its own `Status:`/`Blocked by:`
frontmatter; `Frontier` filters to open, unblocked, unclaimed tickets, lowest number first, and
`RunScope` narrows that further when the caller requested specific ticket IDs — walking each
ticket's `Parent` chain so mid-run forks and code-review-spawned tickets stay in scope
dynamically. Each scheduling pass claims a frontier ticket, launches an iteration (new git
worktree, agent started on the PTY runner, the `gx-implement` skill prompt sent), waits for completion
or a pause condition (smart-zone context ceiling, rate limit), cherry-picks the resulting commits
onto the epic's feature branch, and marks the ticket done. A freed slot is immediately backfilled
from the frontier. `Run` exits once every ticket in scope reaches a done-family status.

For the exact rules (statuses, blocking, frontier, mid-flight forks), treat
[gx-local-tracker.md](../gx-local-tracker.md) as authoritative — this section is background, not a
substitute for it.

## Where state lives

Ticket state lives under the canonical root from `gx tickets root` — always resolve it first
(`root=$(gx tickets root)`), even when you're already inside a worktree or a subdirectory; a
bare-repo checkout with linked worktrees keeps one shared root at the bare repo's own path, not
`.scratch/` at cwd. See gx-local-tracker.md.

- **`<root>/<epic-slug>/issues/*.md`** — the tickets themselves. Source of truth for status,
  `blocked_by`, and `parent` (the only edge — fork subtrees are derived from it, never stored). See
  gx-tracker-frontmatter.md for the field reference.
- **`<root>/<epic-slug>/run-log.jsonl`** — the append-only scheduler/iteration event log
  (`ralphloop/runlog/eventlog.go`). One JSON line per event: `iteration-started`/`-finished`,
  `cherry-picked`, `conflict-hit`/`-resolved`, `paused-smart-zone`, `verify-cap-stopped`, `paused-rate-limit`,
  `needs-answer`, `needs-repair`, `commitless`, `deps-installed`, and **`scheduler-scan`** — one
  entry per `claimNext` pass, listing every ticket's disposition that pass (`claimed`, `frontier`,
  `out-of-scope`, `blocked` + reason, `settled`, `unclaimed`). Query it with
  `gx tickets filter-run-log <epic> [--ticket <id>] [--event <type>] [--exclude-event <type>]
  [--tail <n>]` (both event flags repeatable; scheduler scans are hidden unless you pass `--scans`
  or `--event scheduler-scan`) rather than piping through `grep`/`tail` or hand-rolling a
  `python3`/`jq` filter. This is usually the
  fastest way to see *why* the scheduler picked or skipped a ticket, especially for "it's in the
  tree but never starts" reports.
- **`~/.config/gx/config.json`** — effective gx config (`gx config show` prints it resolved with secrets redacted; `gx config get <key>` prints one value).
- **Agent session transcript** — `~/.claude/projects/<slugified-cwd>/<session-id>.jsonl`, keyed by
  the `Cwd`/`AgentSession` recorded on that ticket's `iteration-started` event. Locate it with
  `gx claude session-path <session-id> [--grep <pattern>]` instead of a manual `fd` search — it
  scans every project directory for you, so you don't need to slugify the cwd by hand; `--grep`
  prints only the transcript's matching lines instead of the path. Use it to see what the agent
  actually did inside one iteration. A Codex session has no such verb yet: its rollout is
  `$CODEX_HOME/sessions/YYYY/MM/DD/rollout-*.jsonl` (default `~/.codex/sessions`); find it by the
  session id. If you suspect a Codex format mismatch, run `gx codex doctor`: its rollout-format
  check names the missing field.
- **PTY agent state** — agents run on the PTY runner. Each has a directory under
  `nativerunner.AgentsRoot(stateDir, project)` (`nativerunner/agentdir.go`, i.e.
  `<state dir>/agents/<project>/`) holding a `meta.json` (`nativerunner.Meta`,
  `nativerunner/launch.go`: runner, agent pid, holder pid, session id, label, epic, cwd). The
  holder is the process that owns the agent's terminal. The run registry `runs.json` in the state
  dir (`server/runs/registry.go`, `runs.Run`: `runner`, `session`, `address`) maps a ticket to its
  live session. Read an agent without attaching with the `gx agents` verbs: `list`, `screen`
  (the terminal as plain text), `chat`, `permission` (a blocking dialog). See `gx agents --help`.
  A symptom below the gx layer (a hung terminal, the wrong program running) belongs to the agent
  program, not to gx's state: read `screen` and the transcript before reading scheduler code.
- **`gx.log`** (relative to cwd, e.g. `ralphloop/gx.log` when gx is run from there) is Bubble Tea's
  TUI debug log, written by any `logger.Debug()` call in the UI packages — global per process
  invocation, unrelated to ralph-loop scheduling. Don't confuse it with `run-log.jsonl`.

## Where to start

1. Run `gx tickets root` to get `<root>`, then identify the epic: `<root>/<epic-slug>/`.
2. Run `gx tickets filter-run-log <epic> --ticket <id>`, filtered to the ticket(s) in question.
   Then run it without `--ticket`, with `--event scheduler-scan --tail 1`: that entry's `scan` list
   gives every ticket's decision and reason as of the latest pass.
3. Read the affected ticket with `gx tickets show <addr>` and check it against gx-tracker-frontmatter.md's
   field reference — most "queued but stuck" reports are a frontmatter field (`parent`,
   `blocked_by`, `status`) not doing what the UI implies, not a scheduler logic bug.
4. If the symptom is inside one agent session (hung, wrong edit, crashed), pull that iteration's
   transcript via `gx claude session-path <session-id>`, using the `Cwd`/`AgentSession` on its
   `iteration-started` event to get the session id.
5. Before concluding a symptom is a live bug, rule out a notification mute: check
   `~/.config/gx/notifications-state.json` and the affected ticket's own `Mutes` frontmatter field.
   A muted event can look identical to a stuck ticket or a scheduler that silently skipped it.
6. Once you have a concrete hypothesis, verify it against the source it actually lives in
   (`ralphloop/lifecycle.go`, `ralphloop/schedule/scope.go`, `ralphloop/schedule/schedule.go`, `tickets/status.go`) — this file is a map, not
   a substitute for reading the code the bug is in.

## CPU spikes

A `type: diagnose` ticket whose prompt starts `CPU spike in gx <server|tui>` comes from the
cpu-watchdog: that process stayed above `cpu-watchdog.threshold-percent` of one core for
`cpu-watchdog.sustain`. The prompt names the evidence dir (under `<state dir>/cpu-spikes/`), which
holds:

- `summary.md`: one row per 10s sample, **self** (gx's own Go code) vs **children** (the lifetime
  CPU of subprocesses that exited in that interval: `git`, `rg`, `pnpm`, …; credited all at once, so
  it never counts toward the spike and a big number can be one long-lived child).
- `cpu.pprof`: a 20s CPU profile taken right after the spike fired. Symbols are embedded, so no
  binary is needed: `go tool pprof -top -cum <dir>/cpu.pprof`, then `-list '<func regexp>'` on the
  hot functions. `-top` sorts by own time, `-cum` by time including callees.
- `goroutines.txt`: every goroutine's stack at the same moment.

The prompt usually carries a **profile digest** (also in `<dir>/top.txt`): the gx functions by time
including callees, and all functions by own time. Start from it; only run `pprof -list` on the one
or two functions it names. **Keep the session short**: these tickets run on every spike, so aim for
about 10 tool calls: the digest, the source at the top gx frame, a conclusion. Don't survey the repo
or reread the evidence you already have.

Read the split first; it decides where to look:

1. **Self is high** → the profile shows the code. Typical gx shapes: a loop that rereads or hashes
   every ticket file (`server/index.go` `scanStore`), a TUI render that recomputes derived state
   on each frame instead of on each change, a ticker or poll with a too-short interval, JSON
   (de)serialization of a large snapshot per event.
2. **Children is high but self is low** → not a spike by itself (the watchdog fires on self only).
   If many short children are the cost, the profile shows little. Look in
   `goroutines.txt` for goroutines sitting in `os/exec` (`(*Cmd).Wait`, `forkExec`) and walk up to
   the gx loop that starts them. Typical shape: a wait/poll loop around the runner's status call
   (`agentrunner.Runner`, `WaitForFinish` in `ralphloop/supervise/waitforfinish.go`) whose sleep is
   skipped when the call answers at once, or a `git` call per ticket per tick.
3. **Profile empty or missing** → `summary.md` lists any capture error. The spike may have ended
   before profiling started; say so and use the goroutine dump alone.

Confirm the hypothesis against the source (file:line). Check the queue state at spike time only
when the loop depends on it (how many agents ran, which were waiting): `gx server status` and the
run logs, as in "Where state lives".

A diagnose ticket runs unattended (see below). File the cause and a fix direction with the
`gx-follow-up` skill, target `gx`, `unattended`: Source names the spike's evidence dir, Evidence
gives the profile lines or goroutine stacks and the file:line of the loop. Then add a one-line
entry to gotchas.md only if the fix is merged.

## Known gotchas

[gotchas.md](gotchas.md) is a running list of previously-diagnosed bugs, one line each, pointing at
the commit that fixed them. Check it before starting — the report in front of you may already be
solved. It is long, so never read it whole, even when no catalog entry matched: `rg -i` it for the
symptom (the error text, pause reason or screen message), then read only the entries around the
hits.

After you diagnose (and, elsewhere, fix) a bug through this process, append one line + the fixing
commit to gotchas.md yourself. Don't re-explain what the linked commit already documents. Never
cite a ticket: tickets get archived and renumbered, and the tracker isn't on every machine. For a
bug that isn't fixed yet, the line itself carries the symptom, cause and recovery.

Edit `skills/gx-investigate/gotchas.md` in the gx repo checkout, never the installed copy under
`~/.claude/skills` or `~/.agents/skills`. gx treats an edited installed file as a conflict: it
refuses to refresh skills and shows "gx could not install its skills" on every restart.

## Old words in old logs

<!-- old-words:begin -->

Logs, run-log events and old tickets written before the Paused rename use these words. Read each as
the new name:

- `land`, landing, `manual-land` → merge (ticket level), `manual-merge`
- `reset`, `ticket-reset` → start over, `ticket-started-over`
- `park`, parked, `unpark` → pause, Paused, resume
- `park_kind` → `pause_reason`
- `park.question`, `park.answer`, `park.closed` → the question, answer and closing events of a pause round
- `needs-answer`, `needs-repair` → Paused, class `answer` or `repair`
- `land_locked` → the merge-lock refusal
- `drain` (queue) → Finish and pause

<!-- old-words:end -->

## Recovering a stuck ticket

Charter: **never edits _product_ code — may repair ralph-loop state.** The repair tools are
`gx server tickets merge | verify | start-over | resume`. All four share one `--json` contract: exit 0 with the
result, or exit 1 with `{"refused": true, "reason": "<code>", "message": "..."}`. Branch on `reason`
(the merge-lock refusal, `iteration_branch_missing`, `live_agent_on_tab`, `fork_children`, `status_refused`,
`commitless`, `merge_conflict_pending`, …), never on `message`.

**Verb list.** The verbs you may recommend or run are the paused ticket's `detail.actions`
(`gx server tickets detail <project:epic/NN> --json`). Read it first. Recommend or run only verbs it
lists; a verb it omits is not available now, whatever the reasons table below suggests.

**Done.** A recovery is done once the verb was not refused and the ticket left `paused`. One
exception: Retry on a `zero-commit` pause whose agent is still live only sends a prompt to that agent.
"Prompt sent" counts as done; do not wait for the ticket to leave `paused`.

**Go-ahead.** Every write (`merge`, `start-over`, `resume`, `merge --continue/--abort`) needs the
human's explicit go-ahead in this session. `verify` is read-only and always free. In attended mode
(`m` → Investigate) ask the go-ahead as a `gx-question` round (see the `gx-grilling` skill), not as
free text. Unattended mode is below.

## Unattended mode

**You are unattended if your args name a ticket of `type: investigate` or `type: diagnose`.** Check
with `gx tickets show <addr>`; don't key on the prompt's shape. An investigate prompt usually
begins `Matched catalog entry: …`, but may begin with just the address. No human is in the
session. Everything above (background, state, diagnosis) applies unchanged; only the writes differ.

<unattended-verbs>

- allowed: exactly the verbs the matched entry lists in its `verbs` (as named in the prompt),
  whatever they are — e.g. R3's entry grants its `merge`. A matched entry keeps its granted verbs.
  Plus, with no catalog entry needed: Retry alone, on any repair pause and on `zero-commit`, within
  1 per kind and 3 per ticket (the server refuses a retry past the cap), and only if Retry is in
  `detail.actions`. Filing a tooling bug via the `gx-follow-up` skill (target `gx`, `unattended`)
  is always allowed. The prompt's entry is the authority, not your own judgment of what would help.
- recommend only: Merge again and Start over (without a grant from a matched entry); Retry when it
  is used up or would fail the same way; every verb on a `blocked-pane` pause (no Retry there).
- never: a pane nudge or any other verb the matched entry does not list and the allowed bullet does
  not grant (an ungranted `merge`, `start-over`, `resume` or `merge --continue/--abort` included),
  or editing product code. The one exception is filing via the `gx-follow-up` skill, above.

</unattended-verbs>

- **Entry matched** → diagnose, then apply only the entry's verbs against the failed ticket (the
  investigate ticket's `parent`). Report at the action, as above.
- **No entry, Retry allowed** → diagnose, then Retry once. Done by the rule above.
- **Recommend only** (the cases above, and `No catalog entry matched` with nothing allowed) → leave
  the diagnosis and exactly one recommended verb on the failed ticket:
  `gx server tickets recommend <project:epic/NN> --verb <verb> --diagnosis -` (diagnosis on stdin;
  the verb must be in `detail.actions`). Also write the diagnosis to `## Findings` on your own
  ticket. Do nothing else: no agent waits on this, a person picks the verb from the ticket's detail.
  Propose any other command in the report for a human to run.
- Never wait for a go-ahead, and never ask: an unattended session has no one to answer. Never end
  with an offer ("say go and I'll…", "want me to file this?"), and never end on an "Open
  question": decide, or run `gx tickets ask` if a person must answer. Do the allowed action, or
  name the command for a human in the report.
- **Write the diagnosis into your own ticket** before the finish report, so it outlives the session:
  `gx tickets section <your-addr> Findings -` with the final report (see Final report) on stdin.
  Do this in every unattended ending, including `No catalog entry matched`.
- **Write files with Write, in their own call.** Put the findings (and any `recommend` diagnosis)
  in a scratchpad file with Write first, then feed it to `gx tickets section ... -` or
  `recommend ... --diagnosis -` as a separate call. Never `cat > file <<'EOF'` inside a compound
  Bash call: the guard-bash hook rejects the whole command, so every step in it is lost and redone.
- **Last step, always:** run `gx check` first only if you committed (unpiped; on a commitless
  ticket it only prints "no applicable checks", so skip it). Then report on _your own_ ticket (not the failed one):
  `gx tickets set <your-addr> --iteration-status finished --commitless true`. Do it after the
  action, including when you only paused the failed ticket or filed a follow-up. Without it the
  server finds no report and pauses your ticket `zero-commit` ("no result reported"), which spawns
  another investigate ticket.

A diagnose ticket (`type: diagnose`) is unattended too, with no catalog entry: it grants no
repair verbs at all, only filing via the `gx-follow-up` skill. It is about gx itself, not a
paused ticket, so there is no ticket to pause. It ends the same way: after filing, report
`gx tickets set <your-addr> --iteration-status finished --commitless true`.

Attended mode (`m` → Investigate opens an interactive tab, not a ticket) keeps the human go-ahead,
asked as a `gx-question` round.

An epic-level investigation (a deadlock: every ticket paused or blocked) ends with findings only:
write `## Findings`, report, and run no recovery verb.

**Completeness is your job, not `merge`'s.** `merge` always leaves the ticket `done`, so judge first:

- Check each acceptance criterion against the diff of the iteration branch.
- Run the repo's checks in the iteration worktree.
- The transcript is advisory only — an agent's account never outweighs the diff.
- Thin evidence (no worktree, unreadable diff, checks can't run) blocks _your_ autonomy to propose
  `merge`. It never blocks the human's explicit "merge it anyway".

**Choose the ending by status first, then completeness.**

- `paused`, class `answer` → never merge or start over. Route to answer-then-resume: the human
  answers the open question (`m` menu → "Answer…", `gx tickets answer`, or "Watch" to jump to the live
  session), then `gx server tickets resume <project:epic/NN>` (or `m` → "Resume (I answered)").
- `claimed` / `paused`, class `repair` (`merge` also accepts `done`; `start-over` needs `--force` for
  `done`):
  - Complete → `gx server tickets merge <project:epic/NN> --json`. Commits already merged with a
    stale status is the common case; `merge` just writes `status: done`.
  - Incomplete → `gx server tickets start-over <project:epic/NN> --reason "<why>" --json`. The branch is kept under
    `ralph-loop/attic/`; the reason is written to Comments as unverified partial work.
  - Already merged → `gx server tickets merge <project:epic/NN> --already-merged --json` (web:
    "Already merged"). Use it when the diff of the ticket's change is already on the feature branch
    inside another commit, so a pick only conflicts. Check the diff first: it marks the ticket done
    without picking anything.
  - Inside commit C → when `merge` conflicts, or is refused with `empty_range`, because the
    change is already on the feature branch inside another commit C: confirm that C holds the whole
    change, then run `gx server tickets merge <project:epic/NN> --json` with `--from C^ --to C`. It
    picks nothing and marks the ticket done. If a conflicted merge is pending, run `merge --abort`
    first, or the new merge is refused with `merge_conflict_pending`.
- `draft` / `open` → nothing ran; neither ending applies.

**Every failure stops and reports.** Name the reason code and the human's next gesture as the web
button on the ticket's page (Merge again, Already merged, Start over, Resume, Answer), never a TUI or
CLI path. A pause that only a CLI command can clear is a gx bug: file it. Examples:
`fork_children` → start a child over instead; `iteration_branch_missing` → `merge --from/--to` with
an explicit range; `merge_conflict_pending` → resolve in the feature worktree, then
`merge --continue` or `--abort`; `merge_conflicted` (a web merge hit a conflict and was rolled
back) → Already merged if the change is there, else Start over; the merge-lock refusal → retry later. Don't retry around a refusal.

**A refused live agent starts an investigation, not a stop.** `merge` closes an idle or done agent
once the commits are in, and you may run such a merge under the go-ahead rules above. If the result has a
`warning`, the agent was left running: report it. `merge` refuses a working, blocked or unknown
agent, or one with an open question, as `live_agent_on_tab`. That refusal stands — never pass
`--ignore-live-tab` to get past it. Read iteration status, the run log, the transcript and
`gx server tickets verify <project:epic/NN>` to answer _why it is not finishing_.

**Report at the action, not in the write-up.** `merge` and `start-over` write their own run-log event
(`manual-merge`, `ticket-started-over`). After a merge, add a `## Comments` note on the ticket: what you
verified, and that recovered elapsed time is the least trustworthy of the three metrics. Do not
repeat this in the diagnosis ticket.

## Output

Diagnosis never edits product code. Recoveries are covered above.

Where the diagnosis is published depends on what the bug is *about*, not which epic you were
looking at when you found it:

- **Bug is in the ticket/epic's own deliverable** (something one of its tickets built or should
  have built) — publish as a `type: research` ticket in that epic (`<root>/<epic-slug>/`),
  following gx-local-tracker.md's template: what's wrong, the evidence (log lines, ticket IDs),
  and a suggested fix direction. A follow-up fix ticket can then `blocked_by` it.
- **Bug is in gx/ralph-loop tooling itself** (scheduler, a skill's own instructions, runner
  plumbing) surfaced *while* running some epic, but not part of what that epic's tickets asked
  for — file it with the `gx-follow-up` skill instead, even though you found it investigating a
  specific epic. Don't clutter that epic's own issue list with a finding about gx itself.
  - Target `gx` (and `unattended` when running unattended); the skill decides where it goes.
    Name the epic/investigation in Source and put log lines and ticket IDs in Evidence.
  - This is scoped to diagnosis tickets filed by this skill only — other "file into whatever epic
    is active" call sites (code-review fix tickets, spec-review follow-ups) are untouched.
- **No epic in scope at all** (a one-off question, nothing under the tracker root) — report the
  diagnosis directly instead of publishing anything.

When unsure which of the first two applies, ask: would this bug still exist if the epic you were
investigating had never been authored? If yes, it's a tooling bug — `gx-follow-up`, not the epic.

### Final report

Whatever you published (or didn't), end with a report in this fixed shape. Keep long detail in the
published ticket; the report stays scannable but complete. Unattended, the report is also the
`## Findings` section of your own ticket, and it ends at item 6: no offers or questions. Use full addresses
(`<project:epic/NN>`), never a bare `/02`. Link any file the person should open with `gx files url <path>`; never start an HTTP server.

1. **Verdict and root cause** — one or two lines.
2. **Evidence** — the log lines, commits and `file:line` references the diagnosis rests on.
3. **Examined** — the tickets (full addresses) and sessions you looked at.
4. **Actions taken** — each repair verb run (merge, start over, resume), with its result. Say "none" if none.
5. **Filed** — every address written: research ticket, follow-ups, seen-again entries. Say "none" if none.
6. **Next** — one line: what the person should do now.
