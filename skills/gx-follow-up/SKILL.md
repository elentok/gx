---
name: gx-follow-up
description: >-
  File a follow-up (a bug or an idea for a person to plan) into a project's `follow-ups` epic:
  choose the project, dedupe against existing follow-ups, fill the sections, file it. Use when the
  user says "create a follow-up", "file a follow-up" or "add a follow-up", asks to mark a follow-up
  urgent or to remove the urgent mark, or when another skill hands over a finding to file.
disable-model-invocation: false
---

# gx Follow-up

Follow the [Shell rules](../gx-shell-rules.md).

The one route for filing a follow-up, for a person and for every skill. The format (sections,
`category`, `draft` + `research`, routing) lives in [gx-tracker-follow-ups.md](../gx-tracker-follow-ups.md)
"Follow-ups"; read it there, don't restate it here. This skill owns the procedure.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

## Inputs

A person runs `/gx-follow-up` or asks in passing; the finding comes from the conversation. A calling
skill passes, in prose:

- **the finding** — what is wrong or missing, the evidence, a suggested fix — and its **Source**
  details (epic, ticket addresses, session ids, the calling skill);
- optionally a **target project** — skip project choice;
- optionally **`unattended`** — nobody can answer a question (ralph-loop, a server-launched run);
- optionally a **match** — `match: <addr>` or `match: none`, from a caller that already deduped;
- optionally a **category** — `bug` or `idea`.

**Unattended, it never asks.** Each rule below that would ask names its unattended default instead.

## Urgent

A follow-up is urgent or normal. Urgent is a bug that is happening now and:

- stops tickets, merges or Judges;
- stops the Person from acting in the web UI;
- loses work or data; or
- exposes a secret.

Any broken feature with no workaround the agent can use is urgent. A test that always fails on main
is urgent. A flaky test that passes on rerun is not. Never mark an idea on your own. When it is not
clear that the rule applies, the follow-up stays normal.

- Every urgent mark carries a one-line reason. There is no numeric limit on marks.
- You, the filing agent, decide alone and never ask, also when `unattended`. A calling skill passes
  facts only.
- Follow a direct request from the Person in either direction, for a bug or an idea.
- Remove a mark only on the Person's explicit request, never on your own.

**A refusal is a normal outcome.** `gx tickets follow-up urgent` and `not-urgent` refuse when the
Judge is running (`judging`), the follow-up is closed (`closed`), or the address is outside a
`follow-ups` epic (`not-follow-up`). `urgent` also refuses after the Person turned the mark off
(`turned-off-by-person`): tell the Person that only the "Mark urgent" button on the web Follow-ups
page turns it on again. Report the refusal in your result and go on.

## Request: mark or remove urgent

When the Person asks to mark a follow-up urgent or to remove the urgent mark, skip steps 1 to 3. Run
one of these on the address the Person names, then report (step 4):

- `gx tickets follow-up urgent <addr> --reason "<one line>"`
- `gx tickets follow-up not-urgent <addr>`

## 1. Choose the project

First match wins:

1. The user or caller named the project. A caller target of the form `project:epic` (it contains a
   colon) is an epic address: take the part before the colon as the named project. If that is not a
   registered project, apply the routing test. Unattended, never ask about this.
2. The finding is about gx tooling (skills, ralph-loop, the server, tickets, the TUI) → `gx`. Decide
   with the [routing test](../gx-tracker-follow-ups.md#follow-ups): would this still exist if the epic you were working in had never
   been authored? If yes, it's tooling.
3. The cwd is the gx repo → `gx`.
4. Otherwise → the cwd's project.

Ask only when the routing test is unsure, or when the cwd is not a registered project (`gx tickets
root` fails) and no project was named. Ask with a chat card in the
[gx-grilling](../gx-grilling/SKILL.md) round format, never with the built-in question tool.
Unattended: the routing test decides; an unregistered cwd with no target → `gx`.

## 2. Dedupe

A passed match skips the search, not the outcomes below: run `gx tickets show <addr>` on it to learn
its state (open, archived `fixed`, or other archived) before picking an outcome. `match: none` goes
straight to step 3.

Otherwise the candidates are the tickets of `<project>:follow-ups`, `<project>:follow-ups-archived`
and, when the project has an epic named `test-health`, the tickets of `<project>:test-health`. Find
them all with
`gx tickets follow-up search --project <project> <words...>`: a ticket is a hit when its title or
body shares a whole word with the query (`disk` does not find `disks`). Hits rank by relevance (a
rare word counts more than a common one), equal scores newest first. It prints address, status and
title per hit, plus the close reason for an archived hit (`promoted to <address> (<status>)` names
the tickets that carry the work). The open and archived groups each hold at most 10 per query. A line
counts the hits left out (`--all` prints them). No hit prints `no matches`. Repeat `--query "<words>"`
to search several phrases in one call; each query with no hit prints `no matches: <query>`. Never
print the whole listings. When the finding names a failing test, search the candidates for that test
name first. Judge each hit yourself, by title and `## Problem`: the same problem, not the same area.

`test-health` hits (every status) are their own group after the open hits, at most 10 per query. A
hit on a test name (`TestFoo_Bar`, `x.test.ts`, `x.e2e.ts`) comes first there, also when the name is
only part of a longer word.

A caller that judges many findings from the output alone uses
`gx tickets follow-up search --project <project> --queries-file <file> --out <file>`. In the query
file, a `=== <id>` line (the id is one word, no spaces) starts a query and the lines under it are its text. The out file holds, per
query, the 10 best hits across all groups, each with the first line of its `## Problem`.

Then `gx tickets show <addr>` on each hit and judge it like a follow-ups hit. Check the exact test
name first, then the file, then the error text. A `test-health` match needs no question, attended or
not.

- **No match** → file it (step 3).
- **An open or draft ticket** (in `follow-ups` or `test-health`) → file nothing. Append a dated "seen again" entry naming the new source to its
  `## Evidence` with `gx tickets section --append <addr> Evidence -` (entry on stdin; flags come
  first). It keeps the existing text. Empty content is refused.
  - Then, when the new finding is [urgent](#urgent) and the duplicate in `follow-ups` is not
    (`gx tickets show` prints `urgent: yes` for an urgent one), run
    `gx tickets follow-up urgent <addr> --reason "seen again: <why it is urgent>"`. A `test-health`
    ticket gets no mark, and an already urgent one stays as it is. An archived duplicate gets no mark
    either.
- **An archived `fixed` ticket, or a `done` ticket in `test-health`** → file a regression: a new
  follow-up whose `## Source` and `## Evidence` cite that address.
- **An archived `duplicate` or `obsolete` ticket** → compare the archive date with the dates the
  caller cites for the new failure. A failure dated after the archive date is a repeat of something
  the archive did not stop: file a regression, citing that address in `## Source` and `## Evidence`.
  A failure dated on or before the archive date, or a caller that cites no date → drop it as below.
- **An archived `promoted` ticket** → run `gx tickets show` on each target ticket (the close reason
  names them: `promoted to <address>, ...`). The first case that fits wins:
  - The note names no target address → drop it.
  - A target that was found and is not `done` or `cancelled` → drop it, as it still carries the work.
  - No target has a `done_at` (all cancelled or not found) and the caller cites a date → file a
    regression.
  - A finding dated after the latest `done_at` of the targets → file a regression.
  - A failure dated on or before that time, or a caller that cites no date → drop it.

  A regression cites the archived follow-up and the targets in `## Source` and `## Evidence`.
- **Any other archived ticket** (`not-worth-it`), **or a closed or cancelled one in
  `test-health`**, or a `duplicate` or `obsolete` one that fails the date test above → drop it.
- **Every drop** files nothing: report the address and its reason, and for a `promoted` one the
  targets and their status.

## 3. Fill and file

- **Category**: required by the verb. Use the caller's, else infer `bug` (something behaves wrongly)
  or `idea` (something is missing or painful). Ask only when truly unclear, and never when a target
  project was passed or unattended: then pick `bug` when there is concrete evidence of wrong
  behaviour, else `idea`. Put it in the body's frontmatter as `category: bug|idea`, or pass
  `--category bug|idea`.
- **Sections**: fill Source, Problem, Evidence, Suggested fix and (only when there are any) Open
  questions from the conversation or the caller's input. No preview.
- **A flake, hang or timeout** → also follow [gx-flake-tickets](../gx-flake-tickets.md) for the
  Evidence and the Suggested fix. A new flake goes to `<project>:follow-ups` first, after the dedupe
  above. A judge then moves it on, and the survivors end up in `test-health`. Never
  file a new flake straight into `test-health` and never invent a different epic.
- **Several problems** → one follow-up each, each through step 2. A caller's group of findings that
  name the same fix counts as one problem.
- File each with `gx tickets follow-up add <project>:follow-ups --body -`. When the
  [urgent rule](#urgent) applies, add `--urgent --reason "<one line>"`. Write the body to a
  scratchpad file with Write and pipe it in, never a heredoc (see "Write a body once" in
  [gx-local-tracker.md](../gx-local-tracker.md)). The body is shaped as:

  ```
  ---
  category: bug
  ---
  # <title>

  ## Source
  ...
  ```

  Put the exact failing test or check name in the title. The verb refuses
  (`duplicate-follow-up`) a title an open follow-up already has and prints that address: treat it as
  the "open ticket" outcome above and append "seen again" there. `--force` files it anyway; use it
  only when the problem is genuinely different. If the verb refuses otherwise, fix
  the gap its code names and retry. Never fall back to a plain `gx tickets add`.

## 4. Report

Print every address: each new follow-up the verb printed, each ticket that got a "seen again" entry,
and each archived address a finding was dropped against. Also print each address marked urgent or
unmarked, and each refusal with its code.
