# gx local ticket tracker

The issue tracker for this repo is local markdown files in gx's ticket store (a git-backed directory,
`<store>/<project>/`; a repo not yet moved by `gx tickets migrate` still uses `.scratch/`), read and
written through `gx`'s own `tickets` package — not a hosted issue tracker, and not any personal skill-setup or
triage-label mapping. This document and its role files are the complete contract: layout, statuses,
blocking, frontier, claiming, and resolution. Every gx skill that reads or writes tickets treats them
as authoritative.

## Role files

Read the one your job needs, with the file read tool (Read):

- [gx-tracker-maps.md](gx-tracker-maps.md): whoever charts, claims or closes tickets in a map epic.
- [gx-tracker-follow-ups.md](gx-tracker-follow-ups.md): whoever files, triages or closes follow-ups.
- [gx-tracker-epics.md](gx-tracker-epics.md): whoever creates, edits or blocks an epic, or moves a ticket.
- [gx-tracker-forking.md](gx-tracker-forking.md): whoever forks a ticket mid-flight or opens fix tickets.
- [gx-tracker-questions.md](gx-tracker-questions.md): whoever writes a `gx-question` block.
- [gx-tracker-repair.md](gx-tracker-repair.md): whoever investigates or repairs a paused or stuck ticket.

## Layout

- **Always resolve the root with `gx tickets root` before locating any ticket, epic, or spec file —
  never assume a ticket directory at cwd or repo root, even when you're already inside a worktree or
  a subdirectory.** The root is the project's directory in the ticket store (or the canonical
  `.scratch` for an unmigrated repo), never any worktree's own path. `gx tickets root` prints it with
  no decoration, so `root=$(gx tickets root)` is safe to run from anywhere inside the repo. Every
  `<root>` below refers to this resolved path.
- One feature/epic per directory: `<root>/<epic-slug>/`
- **List the epics with `gx tickets epics`** — prints one bare epic slug per line, alphabetically,
  with `.archive` and other dot-prefixed directories already excluded, so it never needs filtering.
  Use it instead of listing `<root>` yourself. The slugs compose with the resolved root:
  `<root>/$(gx tickets epics | head -1)/issues/`.
- A spec or plan, if one exists, is `docs/specs/<epic-slug>.md` at the repo root — not under
  `<root>`, so it can be committed alongside the code it describes.
- A `gx-wayfinder` map lives in its epic's entry file, `<root>/<epic-slug>/ticket.md`: the frontmatter
  says `kind: map` and the body is the map (Destination/Notes/Decisions-so-far/Not-yet-specified/
  Out-of-scope/Forked-out (optional) — see the `gx-wayfinder` skill). `kind: map` makes it a **map epic**: hand-driven, never
  scheduled by the server, and its decision tickets are claimed and closed by hand (see
  [Map epics](gx-tracker-maps.md#map-epics)). An epic is a map epic or a loop epic, never both. List map epics with
  `gx tickets epics --maps`. An unmigrated `.scratch` tree still uses `<root>/<epic-slug>/map.md`;
  `gx tickets migrate --to-store` folds it into `ticket.md` with `kind: map`.
- Tickets are one file per ticket at `<root>/<epic-slug>/issues/<NN>-<slug>.md`, numbered from
  `01` — never a single combined tickets file
- A ticket **identifier** is the filename's numeric prefix, optionally followed by one lowercase
  letter: `04`, `04a`, `04b`. The letter marks a ticket created by a
  [mid-flight fork](gx-tracker-forking.md#mid-flight-forking); a
  bare number is an originally-authored ticket.
- A ticket's canonical **address** is `project:epic/NN` (e.g. `gx:orchestrator-daemon/06`); `epic/NN`
  and `NN` are accepted as input when the project or epic is implied. Verbs take addresses, not file
  paths. Any registered project's prefix is accepted on `add`, `show`, `section`, `set`, `close`
  and `move` (an unknown project refuses with nothing written), so an agent can write into another
  project's tracker — e.g. `gx:follow-ups` from a different repo. `move` still refuses a target in a
  different project from its source.

## Frontmatter

Every ticket file opens with a `---`-delimited YAML frontmatter block:

```yaml
---
id: "04"
status: open
blocked_by: ["01", "02"]
type: implement
expected_context_window: 20000
---
```

Fields:

- **`id`** (string, required) — the ticket identifier, matching the filename prefix, e.g. `"04"` or
  `"04b"`. Fixed at creation.
- **`status`** (enum, required) — exactly one of `draft`, `open`, `claimed`, `paused`,
  `done`, `cancelled`. There is no default: a ticket with no `status:` is rejected by
  the loader rather than read as `open`, so a half-written file can never be handed to an agent. Only
  `open` is schedulable — `draft` is work its author set aside deliberately, neither offered to an agent
  nor counted as finished. `cancelled` is terminal like `done` but means the ticket was withdrawn,
  not performed (the exception is a follow-up closed as `promoted`: the work goes on in the new
  tickets `gx tickets publish` wrote from it); it stops counting as outstanding. **Only `draft` and `open` can be written with
  `gx tickets set --status`** (plus `claimed` and `done` in a map epic). Every other status is an
  orchestration status, written by the gx server alone, except `cancelled` on a follow-up, which
  `gx tickets close` also writes (see "Who writes which status"). The UI also shows `blocked` and
  `waiting-for-children`, but those are derived from the graph on every render and are never
  written to a file.
- **`blocked_by`** (list of ticket IDs) — tickets that must be finished before this one can start;
  omit or `[]` when there are none. Each token names exactly one ticket in the epic: a bare number
  (`"04"`) names the ticket whose identifier has no letter suffix, a lettered token (`"04a"`) names
  that one fork sibling. A token resolves once the ticket it names has stopped blocking — that
  ticket's own status is `done` **and** every ticket in its fork subtree (its `parent` descendants,
  recursively) is done too. A token naming no ticket in the epic never resolves, since nothing can
  verify it. A ticket names only tickets of its own epic: a ref to another epic fails `gx tickets
  validate` and every write. To wait on another epic, block the whole epic with
  `gx tickets epic set <epic> --blocked-by <other>` (see
  [Epic-level blocked_by](gx-tracker-epics.md#epic-level-blocked_by)). Cycles fail `validate`, which reports every
  edge of the chain. A `type: code-review`
  ticket carries no `blocked_by` at all; see its own frontier rule below.
- **`parent`** (ticket ID) — the ticket this one was produced from: a mid-flight fork names the
  ticket it forked off, and a fix ticket opened by a `type: code-review` ticket names that review
  ticket. This is the only fork edge — it lives on the descendant, and nothing is recorded on the
  original. Omit entirely on a normally-authored ticket.
- **`type`** (enum) — one of `implement` (the retired `task` fails validation; `gx tickets migrate` rewrites it), `research`, `prototype`, `grilling`, `code-review`, `verify`, `conflict-resolution`. See
  `code-review` and `verify` below.
- **`category`** (enum) — `bug` or `idea`. Optional on any ticket; required on a follow-up (see
  [Follow-ups](gx-tracker-follow-ups.md#follow-ups)). Not named `kind`, which already means `kind: map` on an epic.
- **`expected_context_window`** (non-negative int) — the estimated **work** tokens of the
  implementation: its context minus the session's start-up prefix (the context of its first model
  call). Write full tokens (`20000`, not `20`). Non-zero values under 1000 are rejected.
- **`commitless`** (bool) — set `true` when a ticket intentionally finishes an iteration with no
  commit (e.g. it turned out to need only a fork, or the behavior already existed). Pass it in the
  same `set` call as `--iteration-status finished` — otherwise the ticket still reads as
  claimed-but-stalled.
- **`base`** (string) — optional override of the branch this ticket's work starts from: a branch
  name or a ticket reference. Normally omit it: gx derives the base at claim time (a commitful ticket
  blocked by one unmerged commitful ticket bases on that blocker's branch; otherwise leaf → parent's
  branch, root → trunk). With two or more unmerged commitful blockers and no `base`, gx pauses the
  ticket (reason `ambiguous-base`) naming them. Not allowed on a `commitless` ticket (`validate` rejects it).
  The target is always derived, never stored.
- **`pause_reason`** (enum) — why the ticket is paused (e.g. `blocked-pane`, `self-reported`,
  `zero-commit`). Machine-written alongside `status: paused`, cleared on claim; never set it by
  hand. The full closed enum is printed by `gx server events kinds`.
- **`original_address`** (string or list) — gx-stamped at creation: the address the ticket was
  created under or, for a promoted ticket, the follow-up address(es) it came from. A single entry is
  a string, several are a YAML list. Kept when the ticket moves; never set it by hand.
- **`actual_context_window`**, **`elapsed_time`**, **`resolved_base`**, **`mutes`** — read-only,
  gx-managed. The first two are stamped at merge time, `resolved_base` (ref + SHA) at every claim,
  `mutes` when a notification throttle trips; never set these by hand.

### The `code-review` type

A ticket with `type: code-review` reviews the whole epic once every other ticket in it has merged,
rather than one specific piece of work — so it carries no `blocked_by` list of its own. Its
frontier-eligibility rule is different from every other type: it becomes eligible once every *other*
ticket in the epic is `done`, independent of any `blocked_by`. `verify` tickets (and tickets they
opened) don't count. Fix tickets it opens (if any) name it as their `parent`.

### The `verify` type

A ticket with `type: verify` checks the finished epic in a running gx. It may carry `blocked_by`: it
becomes eligible once the epic's `code-review` ticket is `done` and every same-epic ticket in its
`blocked_by` is done. Verify tickets without `blocked_by` never wait on other `verify` tickets, and no
verify ticket waits on children it opened (those name it as their `parent`). It is commitless by design. `gx tickets ensure-verify <epic>` stamps out the epic's verify ticket, and is a
no-op when one exists.

The body of the file (everything after the closing `---`) is free-form markdown: title, "What to
build", acceptance criteria, test seams, and (appended over time) a `## Comments` section for
conversation history.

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
- **Create a ticket**: `gx tickets add <epic> --slug <slug> --body -` (body on stdin) writes the
  ticket `open` and prints its address. Set fields with flags, in the same write: `--blocked-by
  01,03`, `--type`, `--expected-context-window`, `--commitless`, `--category` and `--parent` (parsed
  as `gx tickets set` parses them). Omit `--blocked-by` when nothing gates the ticket: no flag means
  no blockers. Write the body without a frontmatter block. (A leading block is still accepted for
  older callers, but a field set both there and by a flag refuses the add.) Then validate it.
- **Address a ticket**: agents name a ticket by its address, `project:epic/NN` (`epic/NN` or `NN`
  work as input when the epic is implied). Read it with `gx tickets show <addr>`; given an epic
  address (`project:epic`, or a bare `epic` in the cwd project, which `validate`, `set` and
  `section` take too) `show` prints the epic's `ticket.md`, then its tickets, one `id  status  title` line each (no `--json`).
  `--brief` prints only the ticket lines, `address  status  type  title`, with no epic body (epic
  address only; not with `--json` or `--section`). Use it, not a pipe to `head`.
  An all-numeric bare argument resolves as a ticket ID, so an epic named like `2024` needs its
  `project:epic` form. Change a body section with `gx tickets section <addr> <heading> <content|->`
  (empty content is refused; `--clear` blanks a section; without content it prints the section),
  change fields with `gx tickets set <addr>`. Never read or write a ticket file by path —
  `gx tickets root` / `gx tickets epics` are for humans and scripts.
- **Write a body once**: write the text to a scratchpad file with a file write (Write), then pipe it in:
  `gx tickets add ... --body - < <file>`, `gx tickets section <addr> <heading> - < <file>` or
  `gx tickets follow-up add ... --body - < <file>`. Never build a body with `cat > file <<'EOF'`:
  the guard-bash hook rejects it and you would write the text twice. Never file-read or file-edit the ticket
  file by path, even to append a section.
- **Allocate an ID atomically**: `gx tickets add <epic> [--parent <id>] --slug <descriptive-slug>` —
  picks the next free identifier under a filesystem lock (safe against a concurrent fork) and writes
  the stub straight to `<id>-<slug>.md`. The epic argument may be `project:epic`; pass the full form whenever you
  have `cd`'d out of the worktree (e.g. into your scratchpad), because a bare epic name refuses there. Filing into a
  `follow-ups` epic with a plain `add` and no `category` refuses; use `follow-up add` instead.
- **File a follow-up**: `gx tickets follow-up add <project:epic> --category bug|idea --body -`
  (or `category:` in the body frontmatter, never both). Skills never call it
  directly: they file through the [gx-follow-up](gx-follow-up/SKILL.md) skill, which calls this
  verb. See [Follow-ups](gx-tracker-follow-ups.md#follow-ups).
- **Close a follow-up**: `gx tickets close <addr> --reason fixed|obsolete|duplicate|not-worth-it|promoted
  [--note ...]` — see [Follow-ups](gx-tracker-follow-ups.md#follow-ups).
- **Move a ticket, or create or edit an epic**: see
  [Epic and move commands](gx-tracker-epics.md#epic-and-move-commands).

### From `draft` to `open`

`gx tickets add` writes its stub `status: draft` on purpose: a freshly allocated ticket has an empty
body, and `draft` never enters the frontier, so the window between allocating the ID and writing the
real content can't hand an empty ticket to an agent. Promoting it is a deliberate, separate step —
fill in the body first, then `gx tickets set <addr> --status open`. That `set` call is the handoff:
before it, the ticket belongs to its author; after it, the scheduler may claim it at any moment, so
nothing about it should still be in flux. A ticket created with `gx tickets add --body` is
written `open` in one write, since its body is written in the same write as its status.

## Frontier

The **frontier** is the ticket to work next: the lowest-numbered ticket, across the epic's
`issues/*.md` files, whose status is `open` and every one of whose `blocked_by` tokens has resolved
(see the field reference above — a token resolves only once the ticket it names *and* that ticket's
whole fork subtree are done). `open` is the only schedulable status: `draft`, `claimed`,
`needs-answer`, `needs-repair`, `done`, and `cancelled` are all skipped. Scan in filename numeric order; the
first match wins.

A `type: code-review` ticket is exempt from the `blocked_by` check: it becomes eligible once every
*other* ticket in the epic is `done`, regardless of its own (empty) `blocked_by` list.

## Who writes which status

The gx server is the only scheduler. Orchestration statuses are written by it alone, and
`gx tickets set --status` refuses them (`claimed`, `done`, `needs-answer`, `needs-repair`,
`cancelled`); the refusal names the right verb for the ticket's kind. The one other writer is `gx tickets close`, which writes `cancelled` — only on a
`draft`/`open` ticket in a `follow-ups` epic:

| Status | Written by |
| --- | --- |
| `draft`, `open` | authors and agents, via `gx tickets set --status` |
| `claimed` | the server, at claim time, before the agent's prompt is sent |
| `done` | the server, after its own commit count and cherry-pick check |
| `needs-answer` | the server, when an agent runs `gx tickets ask` |
| `needs-repair` | the server, when it hits a fault it can't resolve |
| `cancelled` | the server, via `gx server tickets cancel` (also cancels non-terminal descendants); `gx tickets close`, for a follow-up only |

Exception: in a **map epic** the server schedules nothing, so `claimed` and `done` are written by
hand there — see [Map epics](gx-tracker-maps.md#map-epics).

## Skill conventions

Rules every gx skill follows when it names a model or launches a sub-agent:

- **Ask for a tier, never a model.** Before a subagent call, run `gx agent model <tier>` and pass
  its output as the call's `model` field. Tiers: `light`, `worker`, `strongest`. Never write a
  model alias or ID in a skill.
- **Effort.** The output is `model` or `model effort`. Pass the first word as `model` and the
  second word, if present, as `reasoning_effort`.
- **On empty output, leave out the `model` field** and the `reasoning_effort` field.
- **On Codex**, if the spawn call has no model or effort field, the subagent runs on the session model
  and effort, and the step goes on.
- **Start every subagent in one turn, then wait.** Launch all independent subagents together. A
  start call may return before the subagent finishes, and you may have no way to change that. Go on
  only when every report is in. To wait, use the tool that pauses until an asynchronous tool
  reports, if the session has one. Otherwise end your turn, and the report wakes you. Do not run
  `sleep`, schedule a wake-up or read a subagent's output file.
- **On a tier override, use `fork_turns: none`** so the subagent starts without the parent's turns.
- **Parallel cap:** 3 subagents on Codex v2, 6 on v1. A larger fan-out runs in waves.
- **Never use worktree isolation for a subagent** (the `isolation` field with value `worktree`).
- **Read a callee skill's `SKILL.md` by path** instead of calling a skill-loading tool.
- **Read large docs with the file read tool (Read), one at a time**, not a shell command. A large
  shell output comes back as a short preview.

## Tool names

Skills name tools by plain phrase, with the Claude tool in parentheses. Codex maps each phrase to
its own tool.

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
| wait for a background task | Monitor | none: a step that asks for it waits or runs inline |
| ask a person | `gx tickets ask` | `gx tickets ask` |

Load a deferred tool before its first call: a deferred tool called without its schema fails with
`InputValidationError`, and that turn is wasted. Before the first use of the tool behind any phrase
above, load it first. To wait on a background shell task, use the wait-for-a-background-task tool,
not a hand-written `sleep` or `until` loop in a shell call.

### A check that outlasts the shell limit

Run `gx check` in the foreground first. If it passes the shell call's time limit and the harness
moves it to the background:

1. Do not run it again.
2. Wait for the completion notice. Do not start a Monitor, and do not write a `sleep` or `until`
   loop.
3. Read the output. If the harness still lists the background shell, stop it.

Until the check ends, start no other test, build or e2e run.

## Claiming

An agent never claims a ticket. gx writes `status: claimed` before the agent's prompt is sent, so a
crashed iteration leaves the ticket visibly claimed rather than silently open, and a restart doesn't
double-pick it. gx re-reads the ticket file at claim time and refuses if it changed since the
scheduler decided. If a launch fails, gx retries, then pauses the ticket (reason `iteration-error`) with the
launch error.

## Resolution

An iteration agent never writes a terminal status. When the work is finished it reports
`gx tickets set <addr> --iteration-status finished [--commitless true]`, and gx adopts that into
`status: done` only after checking its own commit count and cherry-pick outcome; the report can start
a merge, never conclude one. The CLI refuses `--status done` from a `ralph-loop/*` branch outright,
even paired with `--iteration-status finished`.

A ticket closed by a [mid-flight fork](gx-tracker-forking.md#mid-flight-forking) rather than by
merging its own work is reported the same way: `--iteration-status finished --commitless true`.

Other outcomes gx writes:

- **`paused`, class `answer`** — work is stalled on information only a human can supply. The agent
  reports `gx tickets ask`, described under Announce-and-stop, and gx pauses the ticket. gx also
  pauses a ticket this way itself in a few cases (`blocked-pane`, `zero-commit`, two or more
  unmerged blockers with no `base`), recording `pause_reason`.
- **`paused`, class `repair`** — something needs human judgment before work can continue (e.g. a
  crashed iteration, a handle mismatch, repeated launch failures `retry-exhausted`, a
  pause/re-claim loop `spinning`, lost commits).
- **released, back to `open`** — a sibling's work has not merged yet and the agent committed nothing. The
  agent reverts uncommitted changes, runs `gx tickets block <addr> --on <addr>` and ends its turn.
  gx adds the blocker to `blocked_by`, removes the iteration worktree and branch, and claims the
  ticket again once the blocker is done. An iteration that still holds commits or changes pauses
  instead, with nothing removed.

A ticket finished with zero commits must also pass `--commitless true` in the same `set` call, or it
reads as a stalled agent rather than an intentional no-op finish.

`status: done` means only "this ticket's own work is finished" — it says nothing about the tickets it
forked off. A `done` ticket whose fork subtree still has unfinished work renders as
`waiting-for-children`, keeps blocking anything that names it, and keeps its epic from counting as
complete. That state is derived from the graph, never written, so closing a ticket that forked is
always a plain `--status done`; the children carry the rest.

## Announce-and-stop

<!-- gx-system-prompt:begin -->
Never use the AskUserQuestion tool. To ask a person, run `gx tickets ask`. Do these steps in order. 1. Commit what is green. Work already done is not discarded while the question waits. 2. Run `gx tickets ask <addr> --body -` with the body on stdin. The body has two sections. `## Question`: a one-line plain-text summary first (no markdown, at most 120 characters), then optional detail. A person should be able to answer in one pass without reading the diff. When the answer is yes or no, or a pick from 2 to 6 choices, end the detail with a fenced ```gx-question block (YAML: `type: yes-no` with optional `yes:` and `no:` consequences, or `type: options` with `options:` entries of `id` and `label`; optional `recommended:`), so the person gets buttons instead of a text box. `## Handoff`: required and non-empty. Name the files you touched, the decisions you made and why, and what you do with each answer. List your findings (files, call sites and what they show), not only what you read, so a fresh session does not search again. 3. End your turn. The agent keeps its worktree, pane and slot while it waits. After `gx tickets ask`, end your turn. The person's reply reaches you as a new message, in this session or in a fresh one that starts from your handoff. If the reply leaves anything unclear, or you need more, run `gx tickets ask` again. Never end a turn with a question in plain text and no `ask` call. No one is told, and the ticket stalls. After you start a background task, wait for its completion notice. Do not poll the task and do not call `ListAgents` in a loop. Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut` (they already print the result and the log path), never change files with `sed -i` or a heredoc redirected into a file (use the file edit or file write tool), write an `rm` target that starts with a variable as `"${VAR:?}"/...` (a bare `$VAR/` is refused), and never run an interpreter heredoc script, even a read-only one: write the script to a file with the file write tool, then run that file.
<!-- gx-system-prompt:end -->

The block above is also the GX system prompt gx appends to every loop agent's Claude launch; a test
keeps the two copies equal. The question can also carry an optional
[`gx-question` block](gx-tracker-questions.md#the-question-block).

Interactive tools block the pane and write nothing gx can read. A question asked that way is
invisible by construction. `gx tickets ask` records the question in the ticket's log, where gx, the
web UI, the TUI and the CLI all read it.

`ask` validates the body, appends one question event to the ticket log, sets
`iteration_status: asking` and returns at once. It writes nothing and refuses with a reason
when the body is invalid, the handoff is empty, the ticket is unknown, or an earlier question is
still open. It works for every ticket type. Do not write `--iteration-status asking` yourself
and do not put the question in a body section. `gx tickets set --status open` and
`--iteration-status asking` refuse when no matching open question exists, and name the verb to
use.

When the server is down, `ask` refuses with `server-not-running`. Retry `ask` after a minute and do not end your turn.

This is **not a fork**. No child ticket is created; the same ticket resumes. Do not re-ask a question
the log already answers. One answer has to be enough.

### Answers, the log and the pause rounds

- A person replies with `gx tickets answer <addr> [--choice x] --body -` (or in the web UI). The body
  is the note, or the text for a free-text question. gx appends an answer event and delivers it to your
  session. The ticket goes back to `claimed`.
- If your agent is gone (crash, kill, budget stop), the answer reopens the ticket and shows it as
  **answered**. That state is derived, never stored: `status` is `open` and the latest question has an
  answer. It clears when gx claims the ticket. The next claim tries to resume your last session, and
  falls back to a cold start from the latest question and its handoff.
- `gx tickets show <addr>` ends with a generated **Pause rounds** block: earlier rounds on one line
  each, the latest in full with its question, handoff and answer.
- For a single ticket with `blocked_by`, plain `show` then ends with a generated **Blockers** block.
  Per blocker, in `blocked_by` order: address, title and status, then its `## Spec deviations` and
  `## Iteration summaries`, when it has them. A ref that does not resolve gets one line saying so.
  The block is never written to the ticket; `--section` and `--json` leave it out.
- `gx tickets log <addr> [--type ...]` prints the raw log events. `show` never prints raw events.
- A claim after a plain resume (no answer) cold-starts from the handoff. The launch note says the
  question got no answer: take its `recommended` option as the default, or run `gx tickets ask`
  again when it has none. gx logs no decision event for this.

## Iteration summaries

Every iteration agent, of any ticket type, appends one entry to its own ticket's `## Iteration
summaries` section before it reports `finished`, with `gx tickets summary add <addr>` and one flag
per bullet:

```
gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'
```

The five bullets are `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`, one line each.
Single-quote the values, so the shell expands nothing in them. gx writes the entry's heading (session
id, time, `agent`), creates the section when it is missing and keeps earlier entries. It takes the
session id from the agent's env; when it finds none or two, it refuses and `--session-id` overrides.
`Red-first` is `yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`. A quote that
shows a build failure or a timeout is refused: a compile error is never red, so add a stub that makes
an assertion fail, else record `no: <reason>`. When only some new tests were shown red, record
`no: <reason>`, naming the untested ones and why. Both `summary add` and
`gx tickets set --iteration-status finished` check the value; the finish is also refused when the
newest agent entry lacks it.
`Went wrong: Nothing` is allowed only when the ticket's `## Spec deviations` is empty and nothing failed.
It is also refused at finish when the work is above 2x `expected_context_window`: name what cost the tokens.
gx appends its own entry, labelled `gx`, listing what it did (resends, relaunches, a re-adopted
holder, a nudge). A missing summary never blocks finishing or pauses the ticket. A relaunched
session's prompt lists the earlier summaries; read them before you start.
