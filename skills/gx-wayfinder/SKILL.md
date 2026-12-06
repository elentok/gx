---
name: gx-wayfinder
description: Plan a huge chunk of work (more than one agent session can hold) as a shared map of decision tickets on your issue tracker, and resolve them one at a time until the way to the destination is clear.
disable-model-invocation: true
---

A loose idea has arrived, too big for one agent session, and wrapped in fog: the way from here to the **destination** isn't visible yet. Wayfinding is about finding that way, not charging at the destination. This skill charts the way as a **shared map** on the repo's issue tracker, then works its **decision tickets** (questions whose resolution is a decision, not slices of a build to execute) one at a time until the route is clear.

The destination varies per effort, and naming it is the first act of charting: it shapes every ticket. It might be a spec to hand off and iterate on, a decision to lock before planning starts, or a change made in place like a data-structure migration. The map is domain-agnostic: engineering work, course content, whatever fits the shape.

## Plan, don't do

Wayfinder is **planning** by default: each ticket resolves a decision, and the map is done when the way is clear, with nothing left to decide before someone goes and does the thing. The pull to just do the work is usually the signal you've reached the edge of the map and it's time to hand off. An effort can override this in its **Notes**, carrying execution into the map itself, but absent that, produce decisions, not deliverables.

## Refer by name

Every map and ticket is an issue, so it has a **name**: its title. In everything the human reads (narration, the map's Decisions-so-far), refer to it by that name, never by a bare id, number, or slug. A wall of `#42, #43, #44` is illegible; names read at a glance. The id and URL don't vanish; a name wraps its link, but they ride _inside_ the name, never stand in for it.

## The Map

The map is a single issue on this repo's issue tracker, labelled `wayfinder:map`, the canonical artifact. Its tickets are child issues of the map.

The map is an **index**, not a store. It lists the decisions made and points at the tickets that hold their detail; a decision lives in exactly one place, its ticket, so the map never restates it, only gists it and links.

**Where the map, its child tickets, blocking, and frontier queries physically live is tracker-specific.** Use the tracker's "Map epics" section in [gx-tracker-maps.md](../gx-tracker-maps.md) for every ticket operation (chart, claim, close, frontier); its "Wayfinding operations" subsection says how this repo expresses each one.

### The map body

The whole map at low resolution, loaded once per session. Open tickets are **not** listed: they are open child issues, found by query.

```markdown
## Destination

<what reaching the end of this map looks like: the spec, decision, or change this effort is finding its way to. One or two lines; every session orients to it before choosing a ticket.>

## Notes

<domain; skills every session should consult; standing preferences for this effort>

## Decisions so far

<!-- the index: one line per closed ticket, enough to judge relevance, then zoom the link for the detail the ticket holds -->

- [<closed ticket title>](link): <one-line gist of the answer>

## Not yet specified

<!-- see "Fog of war": in-scope fog you can't ticket yet; graduates as the frontier advances -->

## Out of scope

<!-- see "Out of scope": work ruled beyond the destination; closed, never graduates -->

## Forked out

<!-- optional, see "Forked out": one line per fork (topic, kind, new session name, no link) -->
```

### Tickets

Each ticket is a **child issue** of the map; the tracker's issue id is its identity. Its body is the question, sized to one 100K token agent session:

```markdown
## Question

<the decision or investigation this ticket resolves>
```

Each ticket carries a `wayfinder:<type>` label, one of `research`, `prototype`, `grilling` (see [Ticket Types](#ticket-types)). `wayfinder:` labels are the only labels a map and its tickets carry, never a triage label: they are decisions, not implementation work.

A session **claims** a ticket by assigning it to the dev driving the map, **first**, before any work, so concurrent sessions skip it. That assignee _is_ the claim: an open, unassigned ticket is unclaimed.

Blocking uses the tracker's **native** dependency relationship: essential because it renders the frontier _visually_ in the tracker's own UI, so the human sees what's takeable without opening the map. Only a tracker that lacks native blocking falls back to a body convention. A ticket is **unblocked** when every ticket blocking it is closed; the **frontier** is the open, unblocked, unclaimed children, the edge of the known.

The answer isn't part of the body; it's recorded on resolution (see [Work through the map](#work-through-the-map)). Assets created while resolving a ticket are linked from the issue, not pasted in.

## Ticket Types

Every ticket is either **HITL** (human in the loop, worked _with_ a human who speaks for themselves) or **AFK**, driven by the agent alone. A HITL ticket only resolves through that live exchange; the agent never stands in for the human's side of it (a grilling agent that answers its own questions has broken this).

- **Research** (AFK): Reading documentation, third-party APIs, or local resources like knowledge bases, or running unattended probes and measurements, to surface a fact a decision waits on. Resolved by a subagent (model from `gx agent model worker`) that follows [gx-research](../gx-research/SKILL.md). Use when knowledge outside the current working directory is required, or a fact needs a real run. A real-run probe is `research` when the agent can answer it alone, and `prototype` when the person must react to an artifact. Also covers manual work the agent can do alone that must happen before a decision (provisioning access it can already reach, moving data so its shape can be seen): the Resolution records what was done and the facts later tickets depend on. When the ticket picks how to get data from a tool, its Question also asks for the tool's non-interactive interfaces, its documented interfaces and its terms. Naming candidates does not limit the comparison to them.
- **Prototype** (HITL): Raise the fidelity of the discussion by making a cheap, rough, concrete artifact to react to (an outline, a rough take, a stub, or UI/logic code) by following [gx-prototype](../gx-prototype/SKILL.md). Links the prototype as an asset. For a UI prototype, run the "Store the approved mock" step in [UI.md](../gx-prototype/UI.md) before recording the Resolution. Use when "how should it look" or "how should it behave" is the key question.
- **Grilling** (HITL): Conversation. The default case. Always follow both [gx-grilling](../gx-grilling/SKILL.md) and [gx-domain-modeling](../gx-domain-modeling/SKILL.md). Also covers manual work the person must do before a decision (signing up for a service): the ticket's `## Question` names that work. Hand the person a precise checklist, and close the ticket only after the person says the work is done. The Resolution records what was done and the facts later tickets depend on (where credentials are kept, never their values; new URLs; row counts).

## Fog of war

The map is _deliberately_ incomplete: don't chart what you can't yet see. Beyond the live tickets lies the **fog of war**: the dim view of decisions and investigations you can tell are coming but can't yet pin down, because they hang on questions still open. Resolving a ticket clears the fog ahead of it, graduating whatever's now specifiable into fresh tickets, one at a time, until the way to the destination is clear and no tickets remain.

The map's **Not yet specified** section is where that dim view is written down: the suspected question, the area to revisit later. It's the undiscovered frontier _toward_ the destination: everything here is in scope, just not sharp enough to ticket. Write as loosely or as fully as the view allows; it doubles as a signpost for collaborators reading where the effort is headed.

**Fog or ticket?** The test is whether you can state the question precisely now, _not_ whether you can answer it now.

- **Ticket when** the question is already sharp, even if it's blocked and you can't act on it yet.
- **Not yet specified when** you can't yet phrase it that sharply. Don't pre-slice the fog into ticket-sized pieces: it's coarser than a ticket, and one patch may graduate into several tickets, or none, once the frontier reaches it.

**Not yet specified** excludes what's already decided (Decisions so far), what's already a live ticket, and what's out of scope (the next section).

## Out of scope

Fog only ever gathers _toward_ the destination. The destination fixes the scope, so work beyond it is **out of scope**: it isn't fog, and it doesn't belong in **Not yet specified**. It gets its own **Out of scope** section on the map: work you've consciously ruled out of _this_ effort. Scope, not sharpness, puts it here.

Out-of-scope work never graduates (the frontier stops at the destination), so it returns only if the destination is redrawn, and then as a fresh effort, not a resumption.

Ruling something out of scope is a scoping act, not a step on the route. When a ticket that already exists turns out to sit past the destination (mis-scoped in while charting, or exposed by a resolution), **close it** (a closed ticket is unambiguously off the frontier) and leave one line in the **Out of scope** section: the gist plus why it's out of scope, linking the closed ticket. It stays out of **Decisions so far**, which records the route actually walked; a scope boundary isn't a step on it.

In a map with `initiative:`, ask the three-value scope question first: in this Milestone, later in a
named Milestone with a reason, or out with a reason. Record "later" with
`gx initiatives deferred add <project:initiative> <item> --to <milestone|unplaced> --why <reason>
--from <this Design>`, use `unplaced` when no Milestone fits, and write the pointer line "deferred
to <milestone>, see the Initiative" under **Out of scope**. An "out" answer stays on the map only.
Never format an Initiative line by hand.

## Forked out

A Design source map can carry an optional `## Forked out` section, after **Out of scope**: one free-text line per fork (topic, kind, new session name, no link). Each forked topic is out of scope for Chart and the spec. A forked topic is not a decision: it never goes to **Decisions so far**.

- Right after a fork, the forking Design session updates its own map for each forked topic: add one **Out of scope** line (gist, "forked to <kind> <name>"), close the topic's open ticket if it has one (the Close operation in [gx-tracker-maps.md](../gx-tracker-maps.md)), remove the topic from **Not yet specified** and trim the Destination. Write the sections with `gx tickets section <project:epic> <heading> -`.
- Later runs (Chart and "Work through the map") read `## Forked out` and repeat those steps for any forked topic that still lacks an **Out of scope** line.
- Chart leaves forked topics out of the Destination and the frontier.

## Invocation

Two modes. Either way, **resolve one ticket per session unless the calling skill allows more**, and always allow more for research tickets.

### Chart the map

User invokes with a loose idea.

1. **Name the destination.** Follow [gx-grilling](../gx-grilling/SKILL.md) and [gx-domain-modeling](../gx-domain-modeling/SKILL.md) to pin down what this map is finding its way to: the spec, decision, or change. The destination fixes the scope, so it's settled first.
2. **Map the frontier.** Grill again, **breadth-first** this time: fan out across the whole space rather than deep on any one thread, surfacing the open decisions and the first steps takeable now. **If this surfaces no fog** (the way to the destination is already clear, the whole journey small enough for one session), you don't need a map. Stop and ask the user how they'd like to proceed.
   **Promoted or forked brief.** When the map's `## Initial prompt` starts with either line `Promoted from a plain chat: the decisions below are settled.` (written by [gx-promote-to-design](../gx-promote-to-design/SKILL.md)) or `Forked from a chat or Design session: the decisions below are settled.` (written by the gx-fork skill; [gx-handoff](../gx-handoff.md) defines both lines and the brief sections), its decisions are settled: put them in **Decisions so far**, not in the frontier. Still confirm the Destination, and raise a decision again only when it conflicts with the code or with another decision.
3. **Fill in the map** (label `wayfinder:map`). When the map already exists (New Design wrote it), fill in its sections instead of creating one: Destination and Notes filled in, Decisions-so-far empty unless step 2 settled a decision (how to write it: the Chart operation in [gx-tracker-maps.md](../gx-tracker-maps.md)), the fog sketched into **Not yet specified**. Keep `## Initial prompt` as it is. Check each factual Note against the code. When the code does not confirm it, file a `research` ticket for it in step 4.
4. **Create the tickets you can specify now** as child issues of the map, then wire blocking edges in a **second pass** (issues need ids before they can reference each other). Write cross-references in that pass too, with real ids: a placeholder `#<n>` auto-links to an unrelated issue. Wiring sorts them into the frontier and the blocked; everything you can't yet specify stays in the fog: the **Not yet specified** section.
5. **Fire the research subagents.** For each `research` ticket you just created, spin up a subagent (model from `gx agent model worker`; a second word is its `reasoning_effort`, see [Skill conventions](../gx-local-tracker.md#skill-conventions)) that follows [gx-research](../gx-research/SKILL.md) as the researcher to resolve it in parallel, with a context pointer from the ticket. Say in the brief that the research is for a map ticket, so its [Map research](../gx-research/SKILL.md#map-research) branch and push rules apply. When a subagent reports a denied probe, follow [Denied probe](#denied-probe).
6. **Wait, then record.** As [Skill conventions](../gx-local-tracker.md#skill-conventions), wait for every research subagent. Record the results on the map:
   - For each research ticket that got an answer and is still open, close it with the Close operation in [gx-tracker-maps.md](../gx-tracker-maps.md).
   - Rewrite any Note the research supersedes, in place.
   - Add, update or delete the tickets, blocking edges and fog that the answers change.
   - A subagent that fails or returns no answer leaves its ticket open, and the closing summary says so.
7. **Close the charting grilling.** Ask the closing round once, from the updated map, as [gx-grilling](../gx-grilling/SKILL.md) says. Never ask it earlier in the chart, not even right after the grilling steps. Apply any correction from the reply.
8. Stop: charting is one session's work. It records what the subagents found and decides no ticket itself. When gx-design runs this, it ends with the run-end line and does not chain into a later step.

### Work through the map

User invokes with a map (URL or number). A ticket is **optional**: without one, you pick the next decision, not the user.

1. Load the **map**: the low-res view, not every ticket body.
2. Choose the ticket. If the user named one, use it. Otherwise take the first frontier ticket in order. **Claim it**: assign it to yourself before any work. A ticket with a `Waiting for the Person` section follows [Denied probe](#denied-probe) instead.
3. Resolve it as the type its `wayfinder:<type>` label names (see [Ticket Types](#ticket-types)). Read the label, not just the body: the body never states the type. **Zoom as needed**: fetch the full body of any related or closed ticket on demand; to read a research file on a `research/<name>` branch, run `git show <branch>:<path> > <scratchpad file>` in one call and open that file with Read, never print it to the shell or check out the branch (this redirect is allowed: it only copies a committed file into the scratchpad); to gather the ticket resolutions in one call, use `gx tickets show <project:epic> --section Resolution`; read whichever skills the `## Notes` block names. A research ticket goes to a worker-tier subagent, never the session model, that follows gx-research as the researcher, under its [Map research](../gx-research/SKILL.md#map-research) rules. When it reports a denied probe, follow [Denied probe](#denied-probe) and skip step 4. If in doubt, follow [gx-grilling](../gx-grilling/SKILL.md) and [gx-domain-modeling](../gx-domain-modeling/SKILL.md).
3a. Before you send a grilling round, check the facts its questions and defaults rest on, as [Sourced facts](../gx-grilling/SKILL.md#sourced-facts) says.
4. Record the resolution: post the answer as a **resolution comment**, **close** the issue, and **append a context pointer** to the map's Decisions-so-far, with the commands in the Close operation in [gx-tracker-maps.md](../gx-tracker-maps.md). When the resolution supersedes a Note in `## Notes`, rewrite that Note in place in this same step; never append a correction under it.
5. Add newly-surfaced tickets (create-then-wire); graduate any fog the answer has made specifiable, clearing each graduated patch from **Not yet specified** so it lives only as its new ticket. If the answer reveals that a ticket (this one or another) sits beyond the destination, **rule it out of scope** rather than resolving it on the route. If the decision invalidates other parts of the map, update or delete those tickets. When it changes the decision of a closed ticket, follow the Amend operation in [gx-tracker-maps.md](../gx-tracker-maps.md).

The user may run unblocked tickets in parallel, so expect other sessions to be editing the tracker concurrently.

### Denied probe

These rules apply, while charting and in "Work through the map", when a research subagent reports a probe that was denied, as gx-research's [Denied probe](../gx-research/SKILL.md#denied-probe) says.

- The ticket is not resolved: it gets no Resolution and no Decisions so far line. Make no separate ticket for the Person's work.
- Record the request (the exact command, the output needed and the question it answers) with `gx tickets section <addr> "Waiting for the Person" -`.
- Set a claimed ticket back to open with `gx tickets set <addr> --status open`, then ask the Person.
- Questions that rest on the fact stay held, or blocked by this ticket.
- A later run that picks a ticket with that section, and has no output, asks again. It does not rerun the denied probe.
- When the output arrives, claim the ticket, record the output (secrets removed) in the findings file and close it as usual.
- If the Person will not run the command, ask the Person how to settle the held decision. Do not mark the fact confirmed.
