# gx tracker: mid-flight forking

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you fork a ticket while
working on it (gx-implement), or open fix tickets under a parent.

## Mid-flight forking

A ticket can be forked while work is in progress, when it turns out to be larger than its budget or
to mix a plumbing/infra concern with a feature-on-top concern. `parent` is the whole protocol:

1. New ticket(s) get a flat sibling number off the root ticket: `04` forks into `04b`, `04c`, ...
   (skip `a` if the original ticket's own number, unlettered, is still in use as its identifier).
   Allocate each ID with `gx tickets add <epic> --parent <original-id> --slug <descriptive-slug>`
   rather than picking the number by hand — it's atomic against concurrent forks running at the
   same time, `--slug` (required) writes the stub straight to its final `<id>-<slug>.md` filename,
   and `--parent` writes the child's `parent` frontmatter at creation.
2. Fill in the new ticket's body, moving any not-yet-finished acceptance criteria off the original
   onto it — don't leave a criterion sitting on a ticket that's about to close. Then promote it with
   `gx tickets set <addr> --status open --expected-context-window <tokens>`. (Or write the body and
   open it in step 1's `add` call, with `--expected-context-window <tokens> --body -`.) gx refuses to
   open an implement ticket that has a parent and no estimate. It warns when the estimate is below
   an implement parent's: size it by step 3 of gx-implement's
   [fork rule](gx-implement/SKILL.md#forking-when-the-ticket-outgrows-budget).
3. The original is finished by reporting `--iteration-status finished`, with `--commitless true` if
   it makes zero commits of its own. gx then writes it `done`.

Nothing else is written. In particular a fork child gets **no** `blocked_by` naming the original, and
the original records nothing about what it forked. `parent` on the child is the only structural edge
there is, and both the blocking predicate and the Queue tab's tree derive everything from it.

Nothing downstream needs editing either. A `blocked_by` token naming the original resolves only once
the original *and its whole fork subtree* are done (see [Frontier](gx-local-tracker.md#frontier)), so a ticket already blocked
on the pre-fork original stays correctly blocked without its `blocked_by` list ever being touched —
and a fork child, having no token of its own, is free to start immediately.

**Once step 3 hands off (original marked `done`), the original's agent must not
write to a child ticket's file again for any reason.** Ticket files are shared, unlocked plain
files, not per-worktree or git-tracked — a later raw write can arrive after the child's own
independent iteration has already been claimed and launched, clobbering its `status` back to
`open` and racing the scheduler into reclaiming/relaunching it under the same deterministic agent
name (`agent_name_taken`). Once handoff happens, the original's job is done; any further changes
belong on the child ticket, made by the child's own agent.
