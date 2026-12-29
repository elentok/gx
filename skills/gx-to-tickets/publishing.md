# Draft, write and publish

The steps after the plan is written. [SKILL.md](SKILL.md) says how to plan.

## 1. Draft and hand in the bodies

```sh
gx tickets draft <project:epic> --plan <plan.yaml>
```

For a Design, gx keeps the manifest and the body files in `drafts/` in the map's ticket-store folder.
For an epic with no Design, add `--manifest <manifest.yaml>`; the bodies go next to it. Use the
printed `manifest:` path as `<file>` in the commands below.

`draft` refuses a plan that breaks the writer rules, writes a body skeleton per ticket, checks the
paths and symbols the plan names, stamps the caller lists and prints the environment facts. Nobody
edits a body: its writer parts ("What to build", the acceptance criteria, the `### Details` blocks
and `### Styling facts`) go into `draft-parts-<slug>.md`, and `submit` renders the body from it.

**Split.** On `split card: needed`, confirm it as [splitting.md](splitting.md) says before you write
a body or start a writer.

**Design:** run [Final review](../gx-design/final-review.md) first, too.

**No `writer` in the plan**: follow [writer.md](writer.md) for every ticket, then hand in each one with
`gx tickets draft submit <project:epic> <slug>` (a run with no Design adds `--manifest <file>`).

**Writers in the plan**: start one writer subagent per `writer` number of the plan, as a subagent of
the main session. Start all writers together. Where the harness limits parallel subagents, run them
in waves (the limits are in [Skill conventions](../gx-local-tracker.md#skill-conventions)).

- **Contracts**: before the first writer starts, write `contracts.md` next to the manifest: each
  package, type and storage name (table, file, key, shared wire or JSON field) that more than one
  ticket uses, and the ticket that creates it.
- **Model**: run `gx agent model worker`. The first word is `model`, the second word, if any, is
  `reasoning_effort`. On empty output, leave out both (see
  [Skill conventions](../gx-local-tracker.md#skill-conventions)).
- **Name**: gx matches writers to subagents by these names, so use them exactly.
  - Claude: the Agent call's `description` starts with `writer N`, with
    `subagent_type: gx-writer`.
  - Codex: a normal subagent with no custom role or agent type, with `task_name: writer_N`. On a
    tier override, use `fork_turns: none`.
- **Background**: on Claude, run each writer in the background (`run_in_background`), so you can
  read a message from the person while they work.
- **Prompt**, one per writer:
  - the full path of [writer.md](writer.md): read it first, then [writer-checks.md](writer-checks.md)
    in the same folder, and no other gx-to-tickets file
  - the exact submit command, `gx tickets draft submit <project:epic> <slug>`, with the epic address
    filled in, and `--manifest <file>` when `draft` took it
  - its ticket slugs and body file paths
  - the scope of each ticket
  - the `contracts.md` list, pasted
  - each ticket's direct blockers (slug and one-line scope), or that it has none
  - the pointers file (see "Keep pointers" in [SKILL.md](SKILL.md)) and the pack command
    `gx tickets draft context <project:epic> --pointers <file> <its slugs>` (`--manifest <file>` when
    `draft` took it)
  - the user stories of its tickets, quoted in full, and the spec path for `Spec:` lines. The writer
    reads no more of the spec.
  - the plan facts those tickets need
  - the call cap: 3 (writer.md, writer-checks.md, the pack) + 4 per ticket (body read, parts write, two submits) + 6
    spare. The brief states the number.

Print `writers started: writer 1: <tickets>, ...`, then `writer N finished` as each one ends. When a
writer leaves a ticket not handed in, when the person asks to stop one, or when a manifest from an
earlier run exists, follow [retry-and-resume.md](retry-and-resume.md).

**After all writers finish**, fix `contracts.md` and the plan facts from their reports, resubmit
each body that uses a changed name, then run `draft` once more. It keeps
the writers' parts and checks every handed-in body again. A later fix to a handed-in ticket (also for
a claim lint miss) goes into its writer file and is submitted again: a submit overwrites the body.

**Missing edges** (also in bodies you write): add each reported edge to the plan, run `draft`, and
resubmit its bodies without `unverified` or a substitute check. If one cannot be added (cycle, later
Slice, other epic), move the check to a ticket that can run it.

## 2. Quiz the user (only when a trigger fires)

Run `gx tickets publish <project:epic> --manifest <file> --dry-run` first: trigger 3 needs its output.
With no Design, skip the quiz unless one of these triggers fires:

1. A ticket estimate is over 45K tokens.
2. The breakdown has a prefactor or wide-refactor ticket.
3. `publish --dry-run` prints a "consider splitting" line.
4. The spec does not name the tickets, so you guessed the split.

Always skip it for a Design, and when running unattended (e.g. inside ralph-loop): publish the
breakdown as drafted.

After a skip, publish (step 3), print the breakdown table (title, blocked by, estimate, test seam
files) and the epic Summary, then print `quiz skipped: no trigger fired` (or name the trigger that
fired, if you ran the quiz). Open the epic; do not hold it as `draft`. The person corrects it in chat
or in a fresh run before the Queue-tab launch, and you edit the tickets with `gx tickets` commands.

When a trigger fires, follow [quiz-format.md](quiz-format.md) and iterate until the user approves the breakdown.

## 3. Publish the tickets

Publish the whole breakdown, one manifest, with one call. Opening the epic is the very last step of
this file. For a split, follow ["Publish a split"](splitting.md#publish-a-split).

```sh
gx tickets publish <project:epic> --manifest <file>
```

`publish` creates each missing implementation epic as a `draft`, so the scheduler cannot queue it
before its tickets exist. It assigns the IDs in dependency order. `<slice-epic>` in this file is a
Slice epic name that `draft` or `publish` printed. It may be `<design>-impl-1`, even with one Slice.

Before you publish, run `gx tickets lint-claims <project:epic> --manifest <file>` once. It runs the
claim checks over the whole manifest. A raw `go test` or `npx vitest` on a "Scoped run" line is also
a miss. Judge each miss as [writer.md](writer.md) says. `publish` runs the same lint again and
refuses on a miss in an `implement` or `research` ticket; misses in a `verify` ticket are only
warnings. When an earlier unpublished ticket creates the name, block on that ticket and keep the claim
out of `verify` entries. If no rewrite fits, `publish --allow-claim-misses` skips claim misses only.

`publish` also enforces the authoring rules: an `implement` ticket needs a non-empty `## Test seams`,
a `## Where to look`, and a window at or under the cap. Its "consider splitting" line (5 or more
acceptance criteria and 5 or more files) never refuses a publish.

`draft` writes the manifest, a YAML list with one entry per ticket. Change it with a file edit, and
write one by hand (in the scratchpad) only when no `draft` made it. Each entry has these fields:

- `slug`: the ticket's slug.
- `type`: the ticket type, for example `implement`.
- `blocked_by`: the tickets it depends on. List slugs from this manifest, or a bare ID for a ticket
  that already exists. Never put a `/` in it. Leave it out when nothing gates the ticket.
- `expected_context_window`: your estimate for the ticket.
- `from`: optional. The address (or a list of addresses) of the follow-ups this ticket promotes.
  Publish checks every one is a draft or open follow-up of the project, stamps them as the ticket's
  `original_address`, and archives them last as `promoted`.
- `body`: the ticket body file, which follows [writer.md](writer.md).

To refer to another ticket from a body, write `{{slug}}`; `publish` replaces it with that ticket's
ID. Name only tickets your entry is blocked by (describe a later one in words), or `publish` refuses
unless `--allow-unordered-refs`; `verify` and `code-review` bodies are exempt. Quote a literal as
`\{{`. Never edit a ticket file by path (see "Write a body once" in the tracker).

`publish` validates every ticket and prints the failures. For a ticket added with `gx tickets add`,
run `gx tickets validate <addr>` until it passes before you count it published.

If the breakdown appends a trailing `type: code-review` ticket, run
`gx tickets ensure-code-review <slice-epic>` instead of publishing it by hand (a no-op if one exists).
Skip it only if the user asked for a second code-review ticket.

## Summary

Always write a `## Summary` on the epic as part of publishing. Never skip it, never block publishing
on it, and never copy a map Destination into it:

```sh
gx tickets section <project:slice-epic> Summary -
```

- One paragraph, at most 3 sentences and about 60 words, in B2 English and in `GLOSSARY.md` terms.
- Say what the epic delivers and why, from the user's view. No ticket numbers, file paths or code
  names.
- Source: the spec's Problem Statement and Solution (after review amendments), rewritten, not
  copied. With no spec, summarize the plan or the conversation. With no clear summary, still write
  one from whatever is available.
- An unattended run (the quiz is skipped) publishes the summary as drafted.

## Verify tickets

Before step 2, split the spec's user stories into budgeted verify tickets. Skip this and
`ensure-verify` when the epic has no user-visible behavior, meaning no web, CLI or server behavior
changes (a docs-only, skills-only or refactor epic). A backend-only epic with HTTP or command
behavior is verified. The spec of every Slice is the Design's, `docs/specs/<design>.md`.

**Plan the verify tickets** with `gx tickets verify-plan <project:slice-epic> --plan <file> --manifest
<manifest>`; the plan format and entry shapes are in [verify-planning.md](verify-planning.md).
Use the Slice epic names from the `slice 1:` and subsequent Slice lines that `draft` printed.
Publish the manifest once, together with the implement tickets. With `--manifest`, `verify-plan`
saves the normalized plan at
`$(gx tickets root)/<design>/verify-plans/<slice-epic>.yaml` for follow-on parts. The input plan
files can be discarded after publishing. `gx tickets verify-plan --table` prints the estimates.
Do not copy them into the skill or the tickets.

**Verify acceptance criteria must apply.** An autonomous verify ticket gets no acceptance criterion
that cannot apply to the epic's project, such as "checked in a running gx" on a non-gx epic.
After `publish`, run `gx tickets ensure-verify <slice-epic>`. It is a no-op when the epic already has
a verify ticket.

## Open the epic

Last, once every ticket is written and validated, the Summary is written and `ensure-code-review`
(and `ensure-verify`, when it ran) have run, open the epic you created as a draft:
`gx tickets set <project:slice-epic> --status open`. Nothing comes after this call.

## After publishing

Work the **frontier** (see [gx-local-tracker.md](../gx-local-tracker.md)): any ticket whose blockers
are all done. For a purely linear chain that means top to bottom.

Do NOT close or modify any parent/source ticket this epic was generated from.

An epic is either hand-driven or loop-driven, never both. From a wayfinder map, publish the
implementation tickets into a **new** epic, never into the map's own `issues/` (a `kind: map` epic
the server never schedules). The map's author sets its tickets by hand, while ralph-loop owns
`status` in every epic it runs.

`gx-implement` can also fork tickets **mid-flight**, when one outgrows its budget: same template and
publishing mechanics. See [gx-tracker-forking.md](../gx-tracker-forking.md) for the numbering,
blocking-edge, and `parent` mechanics.

## Frontmatter fields

See [gx-tracker-frontmatter.md](../gx-tracker-frontmatter.md) for the full field reference. New tickets are
published as `open` unless instructed otherwise, with no `--blocked-by` when nothing gates them.
`gx tickets add --body` writes body, fields and status at once. Without `--body`, the stub is
`draft`: fill in the body, then `gx tickets set <addr> --status open`.

`parent` is only for descendants (a mid-flight fork or a code-review fix ticket): set it with
`--parent <id>` on `gx tickets add`, never a later `gx tickets set` (the scheduler can claim the
ticket in between). A ticket published from a plan or spec has none.
