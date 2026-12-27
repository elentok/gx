# gx tracker: follow-ups

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you file, close or
export follow-ups (gx-follow-up, gx-evolve).

## Follow-ups

A **follow-up** is a diagnosis or an idea filed for a person to plan, not schedulable work. This
section is the one place the format lives; gx-follow-up, and gx-evolve link
here rather than restating it. The filing procedure lives in the
[gx-follow-up](gx-follow-up/SKILL.md) skill.

- **A follow-ups epic** is an epic named `follow-ups`. Its archive is `follow-ups-archived`. There
  is no `type: follow-up`: `type` picks the skill, and "follow-up" is only where a ticket lives.
- **Routing**: a project-specific finding → `<project>:follow-ups`; a gx tooling finding →
  `gx:follow-ups`; a closed follow-up → `<project>:follow-ups-archived`. Ask: would this still exist
  if the epic you were working in had never been authored? If yes, it's tooling.
- **Always `draft` + `research`.** Filers never guess `implement`; the judge sets the
  real type and status.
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
- **Urgent mark**: the rule for when to use it lives in the
  [gx-follow-up](gx-follow-up/SKILL.md) skill.
  - `gx tickets follow-up add <project:epic> --urgent --reason "<one line>"` files it urgent.
  - `gx tickets follow-up urgent <addr> --reason "<one line>"` marks an existing one. An already
    urgent follow-up keeps its first mark.
  - `gx tickets follow-up not-urgent <addr>` removes the mark, only at the Person's request.
  - An urgent mark with no reason is refused (`reason-required`). `urgent` is also refused after the
    Person turned the mark off (`turned-off-by-person`). `urgent` and `not-urgent` are refused for a
    follow-up that is closed (`closed`), has a running Judge (`judging`) or is outside a
    `follow-ups` epic (`not-follow-up`).
- **Seen again**: never file a duplicate; see the dedupe step of
  [gx-follow-up](gx-follow-up/SKILL.md).
- **Server recovery follow-ups** (filed from investigate reports) use the same format:
  `category: bug`, Source / Problem / Evidence / Suggested fix, and the same "seen again" entry for a
  repeat. the judge and `gx evolve export` then see one shape.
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
  listed; writes refuse and name the new address. Follow-up numbers are never reused, and `follow-ups` and
  `follow-ups-archived` share one number space.
