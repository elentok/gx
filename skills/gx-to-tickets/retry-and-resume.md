# Retry and resume

For a failed writer, a request to stop a writer, and a run that picks up an earlier draft. The rules
hold on Claude and Codex. Handle all of it in the same run, without pausing or asking. The one pause
is the [Final review](../gx-design/final-review.md) of a Design.

A run with no Design adds `--manifest <file>` to every command here. All three work with the server
down.

- `gx tickets draft resume <project:epic>` only reads. It prints `manifest: <path>`, then one line
  per ticket not handed in, as `<who>: <slug> <body path>`. `<who>` is `writer N` or `Main agent`.
- `gx tickets draft retry <project:epic> <slug>...` records the one retry.
- `gx tickets draft takeover <project:epic> <slug>...` moves tickets to the main agent. gx refuses
  it before the retry is recorded.

## A writer failed

A writer has failed when it ends with one of its tickets not handed in through `draft submit`,
however it ended. As each writer ends, run `resume`: a line with one of its slugs means that ticket
is not handed in. While other writers or a retry are still running, ignore their lines.

1. **First failure.** Run `retry` with the unsubmitted slugs, then start a fresh writer, in that
   order. It takes only those tickets, takes over each writer file the first one left and keeps the
   writer number, with the launch rules and prompt of [publishing.md](publishing.md). On Codex its name may be `writer_N_2`,
   which counts as writer N.
2. **The retry fails too.** Run `takeover` with the remaining slugs, then write those tickets
   yourself as [writer.md](writer.md) says, and hand each one in. The page shows them as
   "Main agent".

Set no time limit on a writer.

A retried or resumed writer gets the same `contracts.md` list and its tickets' blockers as the first
one. When the file is missing on resume, write it again from the handed-in bodies and the plan before
you start a writer.

## The person asks to stop a writer

Stop only that writer. On Claude, use the task stop tool (TaskStop). On Codex, interrupt that
writer's agent. A stopped writer has failed, so the rules above apply.

## Resume a draft

Before you plan, run `resume`. On `no draft manifest: plan from the start`, do that. Otherwise the
plan and the bodies exist already:

1. If it prints a `record the move first:` line, run that command.
2. On `split card: needed`, follow ["Confirm the split"](splitting.md#confirm-the-split) before any
   writer starts or any body is written.
3. In a Design, follow "A resumed draft" in [final-review.md](../gx-design/final-review.md) before any
   writer starts or any body is written.
4. For each `writer N` line, start writer N with those slugs and body paths, with the launch rules
   and prompt of [publishing.md](publishing.md) step 1. For each `Main agent` line, write the ticket
   yourself.
5. Once every ticket is handed in, go to [publishing.md](publishing.md) step 2.

Keep the manifest and the bodies: do not run `draft` again (unless a note on the Final review asks
for a change), and leave handed-in tickets as they are.
An ended Design agent is not a writer failure, so a resumed writer is on its first try unless
`resume` shows `Main agent`.

## Published but not opened

Run the same `publish` again: it writes only what is missing. Then do the steps that are left for
each Slice: Summary, `ensure-code-review`, `ensure-verify`, then open. Both verify skip rules hold:
no user-visible behaviour, and a batch with no spec. For a split, the `## Slices` section and the
opening order of ["Publish a split"](splitting.md#publish-a-split) are part of those steps.
