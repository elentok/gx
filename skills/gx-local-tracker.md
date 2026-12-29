# gx local ticket tracker

This repo's issue tracker is a local tracker, not hosted: markdown files in gx's ticket store (a
git-backed `<store>/<project>/`; `.scratch/` for a repo not yet moved by `gx tickets migrate`), read
and written through `gx`. It is not any personal skill-setup or triage-label mapping. This document
and its role files are the whole contract, and every gx skill that touches tickets treats them as
authoritative.

## Role files

Read the one your job needs, with the file read tool (Read):

- [gx-tracker-maps.md](gx-tracker-maps.md): whoever charts, claims or closes tickets in a map epic.
- [gx-tracker-follow-ups.md](gx-tracker-follow-ups.md): whoever files, triages or closes follow-ups.
- [gx-tracker-epics.md](gx-tracker-epics.md): whoever creates, edits or blocks an epic, or moves a ticket.
- [gx-tracker-forking.md](gx-tracker-forking.md): whoever forks a ticket mid-flight or opens fix tickets.
- [gx-tracker-frontmatter.md](gx-tracker-frontmatter.md): whoever creates a ticket, or reads or sets its
  frontmatter fields.
- [gx-tracker-questions.md](gx-tracker-questions.md): whoever writes a `gx-question` block.
- [gx-tracker-repair.md](gx-tracker-repair.md): whoever investigates or repairs a paused or stuck ticket.

## Layout

- **Resolve the root with `gx tickets root` before locating any ticket, epic or spec file**, even
  inside a worktree. It is the project's directory in the ticket store (or the canonical `.scratch`),
  never a worktree path, and prints bare, so `root=$(gx tickets root)` works. `<root>` below means this.
- To count or search all projects (read-only), use the parent folder of `gx tickets root`: its
  children are the projects (not all need be). Archived epics sit under each project's hidden
  `.archive`, so `rg` needs `--hidden`. Archived epics are read-only: every write verb refuses them.
  Read one ticket, and write, with gx verbs.
- **List the epics with `gx tickets epics`**, not by listing `<root>`: one slug per line, archived
  ones left out.
- One directory per epic, `<root>/<epic-slug>/`, and one file per ticket,
  `<root>/<epic-slug>/issues/<NN>-<slug>.md`, numbered from `01`.
- A spec or plan, if one exists, is `docs/specs/<epic-slug>.md` at the repo root — not under
  `<root>`, so it can be committed alongside the code it describes.
- A `gx-wayfinder` map is `<root>/<epic-slug>/ticket.md` with `kind: map` (unmigrated:
  `map.md`). This [map epic](gx-tracker-maps.md#map-epics) is hand-driven and never scheduled.
  `gx tickets epics --maps` lists them.
- A ticket **identifier** is the filename's numeric prefix, optionally followed by one lowercase
  letter: `04`, `04a`, `04b`. The letter marks a ticket created by a
  [mid-flight fork](gx-tracker-forking.md#mid-flight-forking); a bare number is authored.
- A ticket's canonical **address** is `project:epic/NN`; `epic/NN` and `NN` work when the rest is
  implied. Verbs take addresses, not file paths. `add`, `show`, `section`, `set`, `close` and `move`
  accept any registered project, so you can write into another one's tracker. `move` cannot cross
  projects.

## Reading, writing, and validating

- **Validate a ticket**: `gx tickets validate <addr>` — parses the frontmatter and reports whether
  it's well-formed. Run this on every ticket before considering it published, and again on any ticket
  about to be claimed; fix and re-validate until it passes. It also refuses an open `implement`
  ticket that shares a file with an unchained one; `--allow-file-overlap` skips that (a claim passes
  it).
- **Read the full field/enum reference**: `gx tickets schema` — prints the settable and read-only
  frontmatter fields verbatim, useful when composing a `set` call from memory.
- **Update fields**: `gx tickets set <addr> --status <value> [--blocked-by ...] [...]` — a sparse,
  validated write. Only the flags passed are changed; every other field is left exactly as it was.
  Never hand-edit frontmatter YAML directly when a `set` flag exists for the field.
- **Create a ticket**: `gx tickets add <epic> --slug <slug> --body -` (body on stdin, no
  frontmatter) takes the next free ID under a lock, writes the ticket `open` and prints its address.
  Set fields with flags in the same call: `--parent`, `--blocked-by 01,03` (omit for none), `--type`,
  `--expected-context-window`, `--commitless`, `--category`. Then validate it. The epic may be
  `project:epic`; use that form outside the worktree, where a bare name is refused.
- **Address a ticket** by its address, never its file path. `gx tickets show <addr>` reads it. An
  epic address (`project:epic`, or a bare `epic` in the cwd project; `validate`, `set` and `section`
  take it too) shows the epic's `ticket.md` and its tickets. `--brief` lists only the tickets; it
  needs an epic address and excludes `--json` and `--section`. An all-numeric bare argument is a
  ticket ID, so an epic named `2024` needs `project:epic`. Change a body section with
  `gx tickets section <addr> <heading> <content|->` (no content prints it) and fields with
  `gx tickets set <addr>`.
- **Write a body once**: write it to a scratchpad file (Write), then pipe it in:
  `... --body - < <file>`, or `gx tickets section <addr> <heading> - < <file>`. A heredoc is
  refused. Never read or edit the ticket file by path.
- **File, close, move**: see [Follow-ups](gx-tracker-follow-ups.md#follow-ups) (skills file through
  [gx-follow-up](gx-follow-up/SKILL.md)) and
  [Epic and move commands](gx-tracker-epics.md#epic-and-move-commands).

### From `draft` to `open`

`gx tickets add` without `--body` writes an empty `draft` stub, which is never scheduled. Fill in the
body, then `gx tickets set <addr> --status open`: the scheduler may claim it from then on.

## Frontier

The **frontier** is the lowest-numbered `open` ticket in the epic whose `blocked_by` tokens have all
resolved. A token resolves once its ticket *and* that ticket's whole fork subtree are done (see
[gx-tracker-frontmatter.md](gx-tracker-frontmatter.md)). Every other status is skipped: `draft`,
`claimed`, `paused`, `done`, `cancelled`.

A `type: code-review` ticket is exempt from the `blocked_by` check: it becomes eligible once every
*other* ticket in the epic is `done`, regardless of its own (empty) `blocked_by` list.

## Who writes which status

The gx server is the only scheduler. `gx tickets set --status` refuses `claimed`, `done`, `paused`
and `cancelled`, and names the right verb:

| Status | Written by |
| --- | --- |
| `draft`, `open` | authors and agents, via `gx tickets set --status` |
| `claimed` | the server, before the agent's prompt is sent |
| `done` | the server, after its own commit count and cherry-pick check |
| `paused` | the server, on `gx tickets ask` or a fault it can't resolve |
| `cancelled` | the server, via `gx server tickets cancel` (with non-terminal descendants); `gx tickets close`, only on a `draft`/`open` follow-up |

Exception: in a **map epic** the server schedules nothing, so `claimed` and `done` are written by
hand there — see [Map epics](gx-tracker-maps.md#map-epics).

## Skill conventions

Rules every gx skill follows when it names a model or launches a sub-agent:

- **Ask for a tier, never a model.** Before a subagent call, run `gx agent model <tier>` and pass
  its output as the call's `model` field. Tiers: `light`, `worker`, `strongest`. Never write a
  model alias or ID in a skill.
- **Effort.** The output is `model` or `model effort`: pass the first word as `model` and a second
  word as `reasoning_effort`. On empty output, leave out the `model` field and the
  `reasoning_effort` field.
- **Shell rules.** Every skill and sub-agent follows [gx-shell-rules.md](gx-shell-rules.md). Paste its
  short block into every sub-agent prompt.
- **On Codex**, if the spawn call has no model or effort field, the subagent runs on the session model
  and effort, and the step goes on.
- **Start every subagent in one turn, then wait.** Launch independent subagents together. A start
  call may return before the subagent finishes, so go on only when every report is in. Wait with the
  tool that pauses until an asynchronous tool reports, or else end your turn: the report wakes you.
  Do not run `sleep`, schedule a wake-up or read a subagent's output file. A background `gx check`
  is the same: end the turn until its completion notice. No `until` loop, `ScheduleWakeup` or
  `echo waiting` call.
- **On a tier override, use `fork_turns: none`** so the subagent starts without the parent's turns.
- **Parallel cap:** 3 subagents on Codex v2, 6 on v1. A larger fan-out runs in waves.
- **Never use worktree isolation for a subagent** (the `isolation` field with value `worktree`).
- **Read a callee skill's `SKILL.md` by path** instead of calling a skill-loading tool.
- **Read large docs with the file read tool (Read), one at a time**, not a shell command, whose
  large output is cut short.
- **Never read `~/.config/gx/config.json`** with any tool: it holds secrets. Use `gx config show`,
  `gx config get <key>` or `gx agent model <tier>`.

## Tool names

Skills name tools by plain phrase.

| Phrase | Claude | Codex |
| --- | --- | --- |
| file read | Read | the shell-based file read tool |
| file edit | Edit | the patch-apply tool |
| file write | Write | the patch-apply tool (add file) |
| shell call | Bash (time limit field: `timeout`, in ms) | the shell tool (time limit field: `timeout_ms`) |
| start a subagent | Agent tool | the spawn-agent tool |
| stop a background shell | TaskStop | none: a step that asks for it waits or runs inline |
| load a deferred tool | ToolSearch | none: every tool is already loaded |
| run in the background | `run_in_background` | none: a step that asks for it waits or runs inline |
| wait for a condition in a process that keeps running | Monitor | none: a step that asks for it waits or runs inline |
| ask a person | `gx tickets ask` | `gx tickets ask` |

Load a deferred tool before its first use, or the call fails with `InputValidationError`. A
background command that ends by itself (a test, build or e2e run, `gx check`) is waited on by the
completion notice only: end the turn. Use Monitor only for a condition inside a process that keeps
running, such as a server that prints its address. Never write a `sleep` or `until` loop.

### A check that outlasts the shell limit

Run `gx check` in the foreground first. If it passes the shell call's time limit and the harness
moves it to the background:

1. Do not run it again.
2. Wait for the completion notice: end the turn. Do not start a Monitor, call `ScheduleWakeup`,
   or write a `sleep` or `until` loop.
3. Read the output. If the harness still lists the background shell, stop it.

Until the check ends, start no other test, build or e2e run.

## Claiming

An agent never claims a ticket. gx writes `status: claimed` before the agent's prompt is sent.

## Resolution

An iteration agent never writes a terminal status. It reports
`gx tickets set <addr> --iteration-status finished`, and gx makes it `done` only after its own commit
count and cherry-pick check. `--status done` is refused from a `ralph-loop/*` branch. With no commit
of its own, pass `--commitless true` in the same call, or the ticket reads as a stalled agent.

Other outcomes gx writes:

- **`paused`, class `answer`** — a person must supply information: after `gx tickets ask`, or by
  gx itself, with a `pause_reason`.
- **`paused`, class `repair`** — a person must judge a fault (crash, repeated launch failures, lost
  commits).
- **released, back to `open`** — a sibling's work has not merged and you committed nothing. Revert
  your changes, run `gx tickets block <addr> --on <addr>` and end your turn. gx claims the ticket
  again once the blocker is done. With commits or changes left, it pauses instead.

`status: done` means only that the ticket's own work is finished. While its fork subtree is
unfinished it renders as `waiting-for-children`, still blocks its dependents and keeps its epic
incomplete. gx derives this and never writes it.

## Announce-and-stop

<!-- gx-system-prompt:begin -->
Never use the AskUserQuestion tool. To ask a person, run `gx tickets ask`. Do these steps in order. 1. Commit what is green. Work already done is not discarded while the question waits. 2. Run `gx tickets ask <addr> --body -` with the body on stdin. The body has two sections. `## Question`: a one-line plain-text summary first (no markdown, at most 120 characters), then optional detail. A person should be able to answer in one pass without reading the diff. In every question, write "the Person" and "the Agent", never "I" or "you". When the answer is yes or no, or a pick from 2 to 6 choices, end the detail with a fenced ```gx-question block (YAML: `type: yes-no` with optional `yes:` and `no:` consequences, or `type: options` with `options:` entries of `id` and `label`; optional `recommended:`), so the person gets buttons instead of a text box. `## Handoff`: required and non-empty. Name the files you touched, the decisions you made and why, and what you do with each answer. List your findings (files, call sites and what they show), not only what you read, so a fresh session does not search again. 3. End your turn. The agent keeps its worktree, pane and slot while it waits. After `gx tickets ask`, end your turn. The person's reply reaches you as a new message, in this session or in a fresh one that starts from your handoff. If the reply leaves anything unclear, or you need more, run `gx tickets ask` again. Never end a turn with a question in plain text and no `ask` call. No one is told, and the ticket stalls. After you start a background task, wait for its completion notice. Do not poll the task. Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut` (they already print the result and the log path), never change files with `sed -i` or a heredoc redirected into a file (use the file edit or file write tool), write an `rm` target that starts with a variable as `"${VAR:?}"/...` (a bare `$VAR/` is refused), and never run an interpreter heredoc script, even a read-only one: write the script to a file with the file write tool, then run that file.
<!-- gx-system-prompt:end -->
Do not call `ListAgents` in a loop.

gx also appends the block above to each Claude loop agent's system prompt; a test keeps them equal.
The question can carry a [`gx-question` block](gx-tracker-questions.md#the-question-block).

`ask` validates the body, logs a question event, sets `iteration_status: asking` and returns at once.
It refuses, writing nothing, on an invalid body, an empty handoff, an unknown ticket or a question
still open. It works for every ticket type. Do not write `asking` yourself or put the question in a
body section.

Server down? `ask` refuses with `server-not-running`. Retry `ask` after a minute and do not end your turn.

This is **not a fork**: the same ticket resumes. Do not re-ask what the log already answers.
One answer has to be enough.

### Answers, the log and the pause rounds

- A person replies with `gx tickets answer <addr> [--choice x] --body -` (or in the web UI). The body
  is the note, or the text for a free-text question. gx appends an answer event and delivers it to your
  session. The ticket goes back to `claimed`.
- If your agent is gone, the answer reopens the ticket, shown as **answered** (derived: `open` with
  an answered question). The next claim resumes your session, or cold-starts from the question and
  handoff.
- `gx tickets show <addr>` ends with a generated **Pause rounds** block: earlier rounds on one line
  each, the latest in full with its question, handoff and answer.
- For a ticket with `blocked_by`, plain `show` then ends with a generated **Blockers** block of what
  each blocker left. When it is short, run the `--section` commands it gives (a `Role: collect`
  ticket gets the parts' Results and the epic's deviations).
- `gx tickets log <addr> [--type ...]` prints the raw log events; `show` never does.

## Iteration summaries

Every iteration agent, of any ticket type, appends one entry to its own ticket's `## Iteration
summaries` section before it reports `finished`, with `gx tickets summary add <addr>` and one flag
per bullet:

```
gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'
```

The bullets `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first` take one line each, single-quoted
so the shell expands nothing. gx writes the heading and keeps earlier entries; `--session-id`
overrides the session id it cannot detect.

- `Red-first` is `yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`. A build
  failure or timeout is not red: add a stub so an assertion fails. With `## Test seams`, a `no:`
  reason starts with `premise rejected`, `interrupted` or `test-only`.
- `Went wrong: Nothing` is allowed only when `## Spec deviations` is empty and nothing failed.
- Work above 2x `expected_context_window` needs `--overrun`: what cost the tokens.

gx adds its own entry, labelled `gx`, for what it did (resends, relaunches, nudges). A missing summary
never blocks finishing or pauses the ticket. A relaunched session reads the earlier ones first.
