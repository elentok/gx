# Resolve one map ticket

Step 3 of [SKILL.md](SKILL.md) sends you here with one map ticket. For that ticket this file stands
in for gx-wayfinder's "Work through the map": read [gx-wayfinder](../gx-wayfinder/SKILL.md) only
when step 5 below says so.

1. **Claim.** gx claims the ticket before it starts a run on its address, so a `claimed` ticket
   named by the address is this run's claim. Claim an `open` ticket with
   `gx tickets set <project:epic/NN> --status claimed` before any other work. Set
   `--design-step resolve-tickets` on the map. When `docs/specs/<epic>.md` exists, the ticket was
   opened after the spec: add `--allow-backward` to that command.
2. **Reads for one ticket.** Read the ticket (`gx tickets show <project:epic/NN>`) and the
   Resolutions of the tickets it names or is blocked by, in one call:
   `gx tickets show <project:epic> --section Resolution --tickets <ids>`. The map's Decisions so far
   line is the gist of every other closed ticket; read one in full only when the answer turns on it.
   Read the skills the map's `## Notes` names. To read a research file on a `research/<name>`
   branch, run `git show <branch>:<path> > <scratchpad file>` in one call and open that file with
   Read. When `<branch>` does not resolve, use `origin/<branch>`. A ticket with a `## Waiting for the Person` section follows gx-wayfinder's
   [Denied probe](../gx-wayfinder/SKILL.md#denied-probe).
3. **Resolve it as its type.** The `wayfinder:<type>` label names the type; the body never does.
   For every type: before you decide how a command or control behaves, find the nearest existing
   command or control, copy its refusals and limits, and name it in the reason for the decision.
   - **Research.** A worker-tier subagent resolves it, never the session model: run
     `gx agent model worker` and pass the first word as `model` and the second, if any, as
     `reasoning_effort`. The subagent follows [gx-research](../gx-research/SKILL.md) as the
     researcher, under its [Map research](../gx-research/SKILL.md#map-research) rules. You may also
     claim the other research tickets on the frontier and run them in parallel, one subagent each.
     When a subagent reports a denied probe, follow gx-wayfinder's Denied probe for that ticket and
     skip step 4 for it.
   - **Grilling.** Load the skills that "Asking questions" in SKILL.md names before the first
     question. Before you send a round, check the facts its questions and defaults rest on, as
     [Sourced facts](../gx-grilling/SKILL.md#sourced-facts) says. With nothing to ask, resolve it
     with no card, as [asking.md](asking.md) says, and list your choices in the Resolution under
     `### Decided by default`. A checklist grilling ticket (its `## Question` names manual work the
     person must do) is never resolved alone. First run what you can, then hand over one checklist
     for the rest, with the "work done?" card. It closes only after the person says the work is
     done.
   - **Prototype.** Follow [gx-prototype](../gx-prototype/SKILL.md) and link the prototype from the
     ticket. For a UI prototype, run the "Store the approved mock" step in
     [UI.md](../gx-prototype/UI.md) before you record the Resolution.
4. **Record.** Before the close, run each command the Resolution names, as `--help` or one call that
   writes nothing, and add the output to the ticket's claim list (below). Never run a call that
   writes for this. Record a refusal or an "unknown command" answer as it is, and correct the
   Resolution when it disagrees with the output. This holds for every ticket type, a research ticket
   that a subagent resolved included.
   Then follow the Close operation in [gx-tracker-maps.md](../gx-tracker-maps.md): write one
   scratchpad file with a `## Resolution` and a `## Decisions` section (`## Out of scope` instead
   when the answer rules the ticket out of scope), then run
   `gx tickets resolve <project:epic/NN> <file>`. That one command writes the Resolution, adds the
   map line and closes the ticket. Close's `Amends:` check comes first. When the Resolution supersedes a Note in
   `## Notes`, rewrite that Note in place. Add the Resolution's choices to the
   [choice list](asking.md#the-choice-list) in this step.
   - Each map ticket Resolution ends with a claim list: each claim, its proof (a file, a command or
     a probe) and the commit it was read at. A claim is a statement about current code or behaviour
     that the decision rests on. With none, write "none".
   - When `docs/specs/<epic>.md` exists, amend the spec with the answer before the run moves on, as
     [amend-spec.md](amend-spec.md) says. When the map has a `## Claim list`, add the ticket's
     claims to it, and settle the claim whose probe this ticket was.
5. **Map changes.** Read gx-wayfinder's SKILL.md and follow its "Work through the map" step 5 when
   the answer adds a ticket, makes a `## Not yet specified` patch specific enough to ticket, puts a
   ticket past the Destination, or changes the decision of a closed ticket.
6. **End the run.** Follow "After every run" in SKILL.md, without the `--fits` check: the run ends
   after this ticket. gx claims the next ticket and starts it in a fresh run. When
   `docs/specs/<epic>.md` does not exist, skip detection and the `--design-step` call (step 1 set
   `resolve-tickets`, which stays right for the next run): only commit, then print the run-end line.
   When it exists, the run-end `--design-step resolve-tickets` call needs `--allow-backward`; report any
   error from it in the run-end output.
