# gx tracker: follow-ups and Triage

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you file, triage, close or
export follow-ups (gx-follow-up, gx-triage-follow-ups, gx-evolve).

## Follow-ups

A **follow-up** is a diagnosis or an idea filed for a person to plan, not schedulable work. This
section is the one place the format lives; gx-follow-up, gx-evolve and gx-triage-follow-ups link
here rather than restating it. The filing procedure lives in the
[gx-follow-up](gx-follow-up/SKILL.md) skill.

- **A follow-ups epic** is an epic named `follow-ups`. Its archive is `follow-ups-archived`. There
  is no `type: follow-up`: `type` picks the skill, and "follow-up" is only where a ticket lives.
- **Routing**: a project-specific finding → `<project>:follow-ups`; a gx tooling finding →
  `gx:follow-ups`; a closed follow-up → `<project>:follow-ups-archived`. Ask: would this still exist
  if the epic you were working in had never been authored? If yes, it's tooling.
- **Always `draft` + `research`.** Filers never guess `implement`; gx-triage-follow-ups sets the
  real type and status when it moves the ticket.
- **Body sections**, for bugs and ideas alike:
  - `## Source` — the epic, ticket addresses, session ids, and which skill or person filed it.
  - `## Problem` — bug: what is wrong; idea: what is missing or painful.
  - `## Evidence` — log lines, ticket ids, commits. Required for a bug, optional for an idea.
  - `## Suggested fix`
  - `## Open questions` — optional.
- **Filing**: follow the [gx-follow-up](gx-follow-up/SKILL.md) skill; it is the procedure. It files
  only through `gx tickets follow-up add <project:epic> --body -`, never a plain `add`. The body's
  frontmatter carries `category: bug|idea`. The verb refuses, with nothing written and a code
  naming the gap, when `category` or a required section is missing, when the body asks for a
  status or type other than `draft`/`research`, or when the target is not a follow-ups epic.
- **Seen again**: never file a duplicate; see the dedupe step of
  [gx-follow-up](gx-follow-up/SKILL.md).
- **Server recovery follow-ups** (filed from investigate reports) use the same format:
  `category: bug`, Source / Problem / Evidence / Suggested fix, and the same "seen again" entry for a
  repeat. gx-triage-follow-ups and `gx evolve export` then see one shape.
- **Closing**: `gx tickets close <addr> --reason fixed|obsolete|duplicate|not-worth-it|promoted [--note ...]`
  works only on a `draft`/`open` ticket in a `follow-ups` epic. In one step it writes
  `status: cancelled`, a `## Resolution` with the reason, note and original address, and moves the
  ticket into `<project>:follow-ups-archived` (created `draft` if missing). For `duplicate`, the note
  is the kept ticket's address. `promoted` is what `gx tickets publish` writes for each `from:`
  follow-up, with the new addresses as the note; the work goes on in those tickets. `gx tickets close --sweep [project]` moves every `done` and
  `cancelled` follow-up into the archive, keeping its status; a cancelled one with no `## Resolution`
  gets one recording its original address. Old run-log lines, trailers and branch names keep the
  old address; the Resolution records it.
- **Old addresses**: reads follow an old follow-up address or an old dated-epic address. A live
  ticket that holds the address is shown and the others are noted; otherwise the candidates are
  listed; writes refuse and name the new address. Follow-up numbers are never reused.

## Triage record

A **Triage** is one run of [gx-triage-follow-ups](gx-triage-follow-ups/SKILL.md) over a project's
`follow-ups` epic. Its state is one JSON record under `<project dir>/.triage/` in the ticket store (the
dot prefix keeps the epic loader away; no folder means no Triage). The record, not the conversation,
says where the run is, so a `/clear`ed or a web session continues the same record.

- **Record state**: `live`, `done` or `abandoned`. One live record per project.
- **Version**: 2. **Step**, detected by `gx tickets triage show`: `start` (no live record), `verify` (a
  row has no verdict), `route` (rows and backlogs are chosen), `questions` (rounds of questions, then
  the approval), `write` (approved), `done`.
- **Row write state**, set during write: `pending`, `done`, `failed` or `gone`.
- **Every verb takes `--project <p>`** (default: the cwd's project). Write verbs take `--revision <n>`; a
  stale one is refused, so reprint the record and ask again. Run `gx tickets triage --help` and
  `<verb> --help` for the flags; the verbs are:
  - `create`, `show [--json]`, `pending [--json]`: start, read, and list the rows with no verdict.
  - `verdict --row <addr> [--verdict relevant|fixed|obsolete] [--evidence ..] [--file ..] [--question ..]
    [--destination ..] | --gone`: save one verdict.
  - `plan [--gone <addr>]` (rows as JSON on stdin), `row --row <addr> --revision <n> ...` (the person's
    edits), `backlog --name <backlog> --source table|agent [--confirm]` (a backlog entry, step route or
    questions), `correct --row <addr> --action backlog|ready` (a routing correction).
  - `round [--objection]` (questions as JSON on stdin, saved before they are printed; at most 6 per
    round, a fourth ordinary round is refused), `answer --question <id> --answer <text>`, `decide
    --row <addr> --question <text> --choice <text>` (a question the agent settled itself), `object
    --row <addr> --question <text> --option <text>...` (the person's objection to a decision),
    `open-round [--json]` (the first round with unanswered questions; a fresh session reprints it).
  - `oldepics [--json]`: the old triage-made map epics to move into backlogs (read only), then `moves`
    (step route, JSON on stdin), `move-state`, `move-locate`: the move units.
  - `approve --revision <n>`: step questions only. A step already past questions prints "already
    approved"; a changed revision is refused as stale. It is also refused while a question is open,
    an agent backlog is unconfirmed or a merge target is orphaned.
  - `abandon`: allowed at verify, route and questions.
  - Start Design is `gx tickets start-design <project:backlog>`: it creates a charting map from an
    backlog's tickets and moves them in. Rerun it after a failure.
  - `locate --row <addr> [--seen-from <addr>]`: where the follow-up is now and what is already written.
  - `answers`, `seen-again`, `epics`, `write-state`, `last-pass`: the idempotent write-step verbs.
