# gx tracker: repair

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it when you investigate or repair a
paused, stuck or faulted ticket (gx-investigate).

## Server verbs

Orchestration changes a person may need go through server verbs, each with a `--json` result or a
`{"refused":true,"reason":…}` refusal: `gx server tickets pause | cancel | retry`,
`gx server queue add | remove | replace | move`, and read verbs such as
`gx server tickets explain <addr>` ("why isn't this running") and `history <addr>`. The repair verbs
are `gx server tickets merge | start-over | resume | verify`. If the server is down, only these four run
directly; every other server verb refuses
`server-not-running`.

## Plain resume

- `resume` on a live, waiting `self-reported` pause refuses and names `gx tickets answer`. It neither
  kills the agent nor sends a prompt.
- `resume` on a `self-reported` pause whose agent is gone is allowed. gx writes a closing event, sets
  the ticket `open`, and the next claim cold-starts from the handoff. No answer event is logged, so
  the ticket is not **answered**.

Scope is **voluntary** asks only: a question the agent itself decides it needs answered. An
involuntary interactive prompt gx catches from outside (the runner reporting the agent as blocked, for example at a permission prompt) is the
orchestrator gate's problem, not the agent's, and follows a different path.

## The `## Needs Repair` section

When gx itself — not an agent — hits a fault it can't resolve (a crashed iteration, an operator
intervention gx observed from outside, commits that vanished before merging), it pauses the ticket
(class `repair`) and appends a `## Needs Repair` section, in this shape:

1. A **summary line**, guaranteed one line by a helper that splits the fault's reason at its first
   newline. Every fault path passes its error through unmodified rather than each deciding for itself
   how to summarise it, so the guarantee holds regardless of which one wrote it.
2. **Optional detail** — the remainder of the reason, when there was more than one line.
3. A **best-effort state block**: iteration label, branch, and worktree, whichever gx could still
   determine. A field it can't determine is **omitted, never filled with a placeholder** — a state
   block that says "unknown" three times would look like information where there is none.

**No `## Handoff` section.** A handoff describes an agent's own work in progress; a fault write has no
live agent to author one. Writing a synthetic one would produce a section that reads as if an agent
wrote it, when nothing did.

The `## Needs Repair` section carries a required one-line reason, and a question carries its summary
line, so the Queue can say *why* a ticket is paused without anyone opening the file. That requirement
is **write-conditional**: it is enforced by the write path that sets the status, never by the loader.
Enforcing it at load time would reject a hand-authored ticket that never wrote the section, making the
loader fail on a file it merely observes rather than one it produced.
