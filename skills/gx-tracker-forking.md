# gx tracker: mid-flight forking

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you fork a ticket while
working on it (gx-implement), or open fix tickets under a parent.

## Mid-flight forking

A ticket can be forked while work is in progress, when it turns out to be larger than its budget or
to mix a plumbing/infra concern with a feature-on-top concern.

**Before you create a child of a mock ticket.** If it would be the second follow-on in a row that
checked none of the states it inherited, first run
`gx tickets mock hand-over <original-addr> mock-review --note "<text>"` (see the progress rule
below).

`parent` is the whole protocol:

1. Write each child's whole body to a scratchpad file with a file write (see
   [Write a body once](gx-local-tracker.md#reading-writing-and-validating)). The body starts with a
   `# <title>` line, has no frontmatter block and holds every section. Move any not-yet-finished
   acceptance criteria off the original onto it — don't leave a criterion sitting on a ticket that's
   about to close.
2. Create each child with one command:
   `gx tickets add <epic> --parent <original-id> --slug <descriptive-slug> --expected-context-window <tokens> --body - < <file>`
   - It picks the next free flat sibling number off the root ticket (`04` forks into `04b`, `04c`,
     ...), safe against concurrent forks, so never pick the number by hand.
   - It writes the ticket `open` and prints its address, so nothing is left to hand over. The
     scheduler may claim it at once.
   - Pass `--type` only when the child is not an `implement` ticket.
   - gx refuses to open an implement ticket that has a parent and no estimate, or an estimate
     over 60K: size it by step 3 of gx-implement's
     [fork rule](gx-implement/SKILL.md#forking-when-the-ticket-outgrows-budget).
   - A refused add creates nothing: fix the body file and run the same command again. Fix a claim
     lint miss in the body; pass `--allow-claim-misses` only for a false alarm. Fix a file overlap
     refusal between two children of one fork with `--blocked-by <other child>`.
3. The original is finished by reporting `--iteration-status finished`, with `--commitless true` if
   it makes zero commits of its own. gx then writes it `done`.

You write nothing else. gx records the hand-over in the original's `## Mock results` and copies the
original's unsettled mock states into the child's `## Mock check` (the first child is added without
`--no-mock-check`; `--no-mock-check` with `--parent` skips the copy, and the next child added takes
the states). A fork child still gets **no** `blocked_by` naming the original. `parent` on the child
is the only structural edge there is, and both the blocking predicate and the Queue tab's tree derive
everything from it.

**Progress rule.** A link makes progress when it checked at least one inherited mock state. gx refuses the add of a
first no-progress link unless the fork body has a `## Recovery plan` section (what blocks the states
and what the child does differently). When the add is refused for a second no-progress link, run
`gx tickets mock hand-over <parent> mock-review --note "<text>"`, then the same add. The child gets
no mock states, and its body must not list a handed one.

Nothing downstream needs editing either. A `blocked_by` token naming the original resolves only once
the original *and its whole fork subtree* are done (see [Frontier](gx-local-tracker.md#frontier)), so a ticket already blocked
on the pre-fork original stays correctly blocked without its `blocked_by` list ever being touched —
and a fork child, having no token of its own, is free to start immediately.

**A child is handed off as soon as its `add` prints the address: the original's agent must not
write to that child ticket's file again for any reason.** Ticket files are shared, unlocked plain
files, not per-worktree or git-tracked — a later raw write can arrive after the child's own
independent iteration has already been claimed and launched, clobbering its `status` back to
`open` and racing the scheduler into reclaiming/relaunching it under the same deterministic agent
name (`agent_name_taken`). Any further changes belong on the child ticket, made by the child's own
agent.
