# Draft, write and publish

The steps after the plan is written. [SKILL.md](SKILL.md) says how to plan.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >` or a
heredoc. Run one command per call, because a blocked call runs nothing.

## Stored plan

A Design's spec step stores the plan in `docs/specs/<epic>.tickets.yaml`: tickets, writer groups,
verify plan and claim list. With that file, do no planning and no exploring, and write no second plan:

- Run `draft` with it (step 1). Fix only what `draft` reports as missing, in that file, and run it
  again before any writer starts. A claim it leaves out stays out.
- `draft` puts each ticket's verified claims in its body as code facts, so a writer's prompt needs no
  plan facts.
- [Verify tickets](#verify-tickets): pass the same file as `--plan` to `verify-plan`.
- The spec names the slices, so quiz trigger 4 cannot fire. A change the quiz asks for goes into the
  plan file, then run `draft` again.

## 1. Draft the bodies

Run:

```sh
gx tickets draft <project:epic> --plan <plan.yaml>
```

For a Design, gx keeps the manifest and the body files in `drafts/` in the map's ticket-store folder.
For an epic with no Design, add `--manifest <manifest.yaml>`; the bodies go next to it. Use the
printed `manifest:` path in every later command. `draft` refuses a plan that breaks the writer rules,
writes a body skeleton per ticket, checks the paths and symbols the plan names and prints the
environment facts.

**Under 4**: follow writer.md for every body, then hand in each one with
`gx tickets draft submit <project:epic> <slug>` (add `--manifest <file>` when `draft` took it).

**4 or more**: start all writers together, in waves where the harness limits parallel subagents
(see [Skill conventions](../gx-local-tracker.md#skill-conventions)). Use the model from
`gx agent model worker`.

- **Claude**: set `subagent_type: gx-writer` on the Agent call, and give it a description that starts
  with `writer N`.
- **Codex**: a normal subagent with no agent type. Set `task_name: writer_N`; a retry may use
  `writer_N_2`.

A writer's prompt holds:

- The full path of [writer.md](writer.md), with the instruction to read it first and no other
  gx-to-tickets file.
- The exact submit command, with the epic address and `--manifest <file>` when `draft` took it.
- Its ticket slugs and body file paths, the spec path and the plan facts those tickets need.

Print a start line `writers started: writer 1: <tickets>, ...`, then `writer N finished` as each one
ends.

**After all writers finish**, fix the plan facts they reported and run `draft` once more. It keeps the
writers' parts, checks every handed-in body again and exits non-zero with the refused ones. Fix those
bodies and submit them again.

## 2. Quiz the user (only when a trigger fires)

Run `gx tickets publish <project:epic> --manifest <file> --dry-run` first: trigger 3 needs its output.
Skip the quiz unless one of these triggers fires:

1. A ticket estimate is over 45K tokens.
2. The breakdown has a prefactor or wide-refactor ticket.
3. `publish --dry-run` prints a "consider splitting" line.
4. The spec does not name the slices, so you guessed the split.

Always skip it when running unattended (e.g. inside ralph-loop): publish the breakdown as drafted
and let the tickets themselves carry the record of what was decided.

After a skip, publish (step 3), print the breakdown table (title, blocked by, estimate, test seam
files) and the epic Summary, then print `quiz skipped: no trigger fired` (or name the trigger that
fired, if you ran the quiz). Open the epic; do not hold it as `draft`. The person corrects it in chat
or in a fresh run before the Queue-tab launch, and you edit the tickets with `gx tickets` commands.

When a trigger fires, follow [quiz-format.md](quiz-format.md) and iterate until the user approves the breakdown.

## 3. Publish the tickets

Write the whole breakdown as one manifest file and publish it with one call. `publish` creates the
implementation epic as a `draft` when it does not exist, so the scheduler cannot queue it before its
tickets exist. It also assigns the IDs, in dependency order:

```sh
gx tickets publish <project:epic> --manifest <file>
```

`publish` runs the claim lint of `gx tickets lint-claims <project:epic> --manifest <file>` and
refuses on a miss in an `implement` or `research` ticket; misses in a `verify` ticket are warnings.
Fix each miss ([writer.md](writer.md#what-submit-checks) says how to mark a planned name). If no
rewrite fits a false alarm, `--allow-claim-misses` skips claim misses only. Check the premises of a
body you wrote by hand before you publish it.

`publish` also enforces: an `implement` ticket needs a
non-empty `## Test seams`, a `## Where to look`, and a window at or under the cap. It also prints a
"consider splitting" line for a ticket with 5 or more acceptance criteria and 5 or more files; that
line never refuses a publish.

Add `--dry-run` first to print the IDs it would assign, without writing. Opening the epic is the
very last step, after the Summary, `ensure-code-review` and `ensure-verify` (end of this step).

The manifest is a YAML list with one entry per ticket. Each entry has these fields:

- `slug`: the ticket's slug.
- `type`: the ticket type, for example `implement`.
- `blocked_by`: the tickets it depends on. List slugs from this manifest, or a bare ID for a ticket
  that already exists. Never put a `/` in it. Leave it out when nothing gates the ticket.
- `expected_context_window`: the estimate (see [SKILL.md](SKILL.md)).
- `from`: optional. The address (or a list of addresses) of the follow-ups this ticket promotes. Publish checks every one
  is a draft or open follow-up of the project, stamps them as the ticket's `original_address`, and
  archives them last as `promoted`.
- `body`: the ticket body file, which follows [writer.md](writer.md).

`publish` replaces each `{{slug}}` with that ticket's ID, and refuses one that names a ticket the
entry is not blocked by, unless `--allow-unordered-refs`. `draft` writes the manifest: change it with
a file edit, and write one by hand (in the scratchpad) only when no `draft` made it. Never edit a
ticket file by path (see "Write a body once" in the tracker).

Always write a `## Summary` on the epic as part of publishing. Never skip it, never block publishing
on it, and never copy a map Destination into it:

```sh
gx tickets section <project:epic>-impl Summary -
```

- One paragraph, at most 3 sentences and about 60 words, in B2 English and in `GLOSSARY.md` terms.
- Say what the epic delivers and why, from the user's view. No ticket numbers, file paths or code
  names.
- Source: the spec's Problem Statement and Solution (after review amendments), rewritten, not
  copied. With no spec, summarize the plan or the conversation. With no clear summary, still write
  one from whatever is available.
- An unattended run (the quiz is skipped) publishes the summary as drafted.

Work the **frontier** (see [gx-local-tracker.md](../gx-local-tracker.md)): any ticket whose blockers
are all done. For a purely linear chain that means top to bottom.

Do NOT close or modify any parent/source ticket this epic was generated from.

An epic is either hand-driven or loop-driven, never both. When the source you're breaking up is a
wayfinder map, publish the implementation tickets into a **new** epic directory — never into the map
epic's own `issues/` (a `kind: map` epic, which the server never schedules). A map's tickets are
decisions its author resolves by hand, through `gx tickets set`; implementation tickets are claimed and closed by ralph-loop, which takes ownership
of `status` for the whole epic it runs. Putting both kinds in one directory puts two writers on the
same status field.

`publish` validates every ticket and prints the failures. For a ticket added with `gx tickets add`,
run `gx tickets validate <addr>` on it before considering it published. Fix any reported error and
re-validate until it passes. Do not publish a ticket that fails validation.

`gx-implement` can also fork tickets **mid-flight**, when one outgrows its budget: same template and
publishing mechanics. See [gx-local-tracker.md](../gx-local-tracker.md)'s mid-flight forking section
for the numbering, blocking-edge, and `parent` mechanics.

If the breakdown appends a trailing `type: code-review` ticket, run
`gx tickets ensure-code-review <epic-slug>` instead of publishing it by hand (a no-op if one exists).
Skip it only if the user asked for a second code-review ticket.

### Verify tickets

After the implement and code-review tickets, split the spec's user stories into budgeted verify
tickets. Skip this and `ensure-verify` when the epic has no user-visible behavior, meaning the spec
changes no web, CLI or server behavior (a docs-only, skills-only or refactor epic). The spec for epic
`<name>-impl` is `docs/specs/<name>.md`; this is the resolved spec path.

**Plan the verify tickets** with `gx tickets verify-plan <project:epic> --plan <file> --manifest
<manifest>`; the plan format and entry shapes are in [verify-planning.md](verify-planning.md).
Publish the manifest once, together with the implement tickets. `gx tickets
verify-plan --table` prints the estimates. Do not copy them into the skill or the tickets.

**Verify acceptance criteria must apply.** An autonomous verify ticket gets no acceptance criterion
that cannot apply to the epic's project, such as "checked in a running gx" on a non-gx epic.
After `publish`, run `gx tickets ensure-verify <epic-slug>`. It is a no-op when the epic already has
a verify ticket.

Last, once every ticket is written and validated, the Summary is written and `ensure-code-review`
(and `ensure-verify`, when it ran) have run, open the epic you created as a draft: `gx tickets set <project:epic>-impl --status open`.
Nothing comes after this call.

### Frontmatter fields

See [gx-local-tracker.md](../gx-local-tracker.md) for the full field reference. New tickets are
published as `open` unless instructed otherwise, with no `--blocked-by` when nothing gates them —
`gx tickets add --body` writes the body, the fields and the status in one write, so there's no window where an
empty ticket is schedulable. Without `--body`, the stub is
`draft`; fill in the body first, then `gx tickets set <addr> --status open` to publish it.

`parent` is only for descendants — a mid-flight fork or a code-review fix ticket — and is written on
the descendant alone, with `--parent <id>` on `gx tickets add`, never a later `gx tickets set`
(the scheduler can claim the ticket in between); a ticket published from a plan or spec has no `parent` and records nothing
about the tickets that follow it.
