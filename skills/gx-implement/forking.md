# Forking a ticket, and recovering from a gx stop

Read this when a fork trigger in [SKILL.md](SKILL.md#forking-when-the-ticket-outgrows-budget) fires, or when gx stops you.
The triggers are listed there.

## When gx stops you

As a backstop, gx interrupts an implement session once, 10000 below the smart zone, and tells it not
to compact: restore any temporary break you made in product code for a red run (with a file edit),
commit what passes, then finish a tiny remainder or fork the rest. If that stop cut off
`gx check`, see [When the fork guard rejects `gx check`](#when-the-fork-guard-rejects-gx-check). For
any other command it cut off, see [Commands a gx stop interrupted](#commands-a-gx-stop-interrupted).

## Finish a tiny remainder, or fork

**Finish a tiny remainder.** A new session costs much start-up context. So when a fork trigger
fires (`fork=yes`, the gx fork note, about 100 tool calls, a failed budget check or the fork guard),
finish in this session if what is left is only finishing steps, or named edits of about **10K** of work or less.

- Finishing steps are: the final `gx check` and fixes for failures your own diff causes, repeat
  runs, the diff review, the commit, the iteration summary, spec deviations and the finished report.
- A named edit is one whose file and change you can state now, with no more exploration. The 10K
  covers all of them together, with their tests.
- An unrun Mock check and unwritten tests are not finishing steps. They count toward the 10K.
- The 10K is counted once, from the first time a trigger fires. A later checkpoint does not reset
  it. If the remainder grows past it, fork.
- A kind-mismatch is still forked, whatever its size.

Otherwise, and for a kind-mismatch, fork:

1. **Finish the current thread to green.** Get to the nearest point where tests pass and the code
   compiles/typechecks — don't fork off a broken half-edit. If nothing's been coded yet (the
   trigger fired during exploration/design), there's nothing to make green; skip to step 2 and carry
   the design reasoning forward as notes instead of a diff.

   **A red part too big to finish.** If getting the thread to green does not fit the tiny-remainder
   allowance (named edits of about 10K or less), stop working on it. Do not carry on to look for a
   green point. Save the unfinished part as a diff, then revert it:
   - Stage the files you changed or created, and run `git stash create`. It prints a snapshot commit
     and changes nothing, so the shared stash stack stays untouched.
   - Take the unfinished code out of the worktree with file edits and `git restore`. A temporary
     red-run break is restored, never carried into the patch.
   - Run `gx check` and commit what passes (step 2). Then `git diff --binary HEAD <snapshot>` is
     exactly the unfinished diff, with new files and binary changes. When nothing passes, the diff is
     the whole change and the tree is back at HEAD.
2. **Commit.** Then, on a mock ticket, record the results, because gx reads only the `## Mock results`
   lines, for its progress rule and for what it copies into the child. Compare the result lines the
   check returned with that section, and record each missing one (`pass`, `fail` and `unchecked`)
   with `gx tickets mock add`, one call per mock, state, width and part
   ([flags](mock-check.md)). If web sources changed after the shot, check that part again or leave it
   unrecorded: never record an old shot as a fresh `pass`.
   Next, if the child would be the second follow-on in a row that
   checked none of the states it inherited, first hand those states to the mock review:
   `gx tickets mock hand-over <original-id-addr> mock-review --note "<text>"`
   ([progress rule](../gx-tracker-forking.md#mid-flight-forking)).
3. **Create the follow-up ticket(s)**, each with one command, from a body file you wrote once with a
   file write:
   `gx tickets add <epic> --parent <original-id> --slug <descriptive-slug> --expected-context-window <tokens> --body - < <file>`.
   The body starts with a `# <title>` line. For an unfinished diff, the child body says in its own
   words what the patch does, what is still red (the failing assertion or compile error line) and how
   to apply it: `gx tickets show <child> --section "Unfinished diff"` piped into `git apply --3way`
   (git skips the fence lines; if it does not apply, use the diff as a reference and write the change
   again). Its last section is `## Unfinished diff`, holding the whole diff in a four-backtick `diff`
   fence. Never retype or shorten the diff: write the body file with the fence opening line last,
   then pipe the body file, the closing fence and the git output into `gx tickets add ... --body -`
   (for example `{ cat <body-file>; git diff --binary HEAD <snapshot>; printf '%s\n' '````'; } | gx tickets add ... --body -`).
   The diff goes in at add time, because the original never writes to a child after the add. Fence
   lines inside a diff can make the claim lint report a false miss; pass `--allow-claim-misses` only
   when every reported miss comes from the diff. Follow
   [gx-tracker-forking.md](../gx-tracker-forking.md#mid-flight-forking) for the rest of the body
   rules and for a refused add. Estimate by gx-to-tickets' method. `parent` is the
   only edge a fork produces: give the new ticket no `blocked_by` naming the original. You write
   nothing else on the original; gx copies its unsettled mock states into the child
   ([gx-tracker-forking.md](../gx-tracker-forking.md#mid-flight-forking) has the progress rule).
   Move any not-yet-finished acceptance criteria off the original
   ticket onto the new one(s) word for word: never reword, merge or write new criteria on your own
   ticket. This chain is uncapped; for non-mock work each fork narrows what's left, so it's
   self-limiting. Do this **autonomously** — no pause for user approval; this exists to keep the
   outer loop unattended.

   **Size the child by the work that is left.** Count the exploration the child must redo in its
   fresh context, then its edits, tests and checks. When that is over 60K, open two or more
   children, each at or under it. gx refuses a larger one.
4. **Close the original**, with `gx tickets set <addr> --iteration-status finished`. gx stamps
   `actual_context_window` and `prefix_tokens` itself, so write no token count into the ticket. gx
   also does the merge that sets `status: done`: the report can only start a merge, never conclude
   one, gx's own commit count decides that. Nothing about the
   new tickets is recorded on the original; their own `parent` is the whole edge. If step 1 had
   nothing to commit (design/exploration only, or the whole change was red and went into the child as
   an `## Unfinished diff`), also pass `--commitless true`:
   `gx tickets set <addr> --iteration-status finished --commitless true`. Without it, ralph-loop's
   stalled-agent detection flags the forked original `needs-repair` instead of adopting it as done.

## When the fork guard rejects `gx check`

The fork guard's interrupt can reject a `gx check` that is running, and the tool result then reads
as if a person refused it. gx interrupted it, and `gx check` is still required:

1. Say so: gx interrupted `gx check` automatically, and it is still required.
2. Rerun the interrupted changed-file check, then finish.
3. If the rerun is denied, run `gx tickets ask`
   (see [When only a person can answer](SKILL.md#when-only-a-person-can-answer)).

Skip `gx check` only when the ticket has no commit of its own and `git status` is clean. A clean
tree alone is not enough: after "commit what passes" the tree is often clean while the ticket has
commits, and those still need `gx check`.

## Commands a gx stop interrupted

A gx stop at a context limit can cut off any running command, and its result then reads as if a
person refused it.

- A rejected edit or write may already be applied. Run `git status` and `git diff` before you
  decide what is built.
- An interrupted command is neither done nor refused until you check. Check its effect before you
  report it. For example, after an interrupted `gx tickets add`, run
  `gx tickets show <epic> --brief` and do not open the same ticket twice.
- Redo an interrupted red run. If it cannot be redone, record `Red-first: no: <reason>`, and say in
  the reason that the run was not done. On a ticket with Test seams, a `no:` reason must start with
  `premise rejected`, `interrupted` or `test-only` (see [gx-tdd](../gx-tdd/SKILL.md)); gx refuses any
  other, so do the red run first.
- `gx check` has its own steps: [When the fork guard rejects `gx check`](#when-the-fork-guard-rejects-gx-check).
