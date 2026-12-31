# Mock parts and fixtures

Read this before you plan a ticket that has a `## Mock check`. It adds to the "Mock check rules" in
[SKILL.md](SKILL.md).

- List a part only in the ticket that builds it. A part another ticket adds (a banner, a later row)
  is left out of this ticket's `parts:` and goes in the ticket that builds it.
- The named scenario must render every listed part. Check what the scenario seeds: a model picker
  with a newer-model row, "More models" and an effort stepper needs a scenario with more than one
  model. If it cannot render a part, add the scenario work first, never name a scenario that does not.
- A Mock states line says how to reach its state. Put that fixture work in a ticket that blocks
  every ticket that checks the state, and name the clicks there. That ticket sets the click list with
  `gx tickets mock clicks <addr> --mock <file> --state <s> --clicks '<json list>'` before the check.
  The list takes selectors, `press:<key>`, `type:<text>`, `hold:<text>` and `fail:<text>`.
- Tickets that edit one shared component are chained with `blocked_by`, not fanned out.
- Copy part ids, state ids and spec headings from the sources:
  [Mock ids and spec headings](fix-tickets.md#mock-ids-and-spec-headings).
- The writer fills `### Styling facts` with numbers read from the mock's CSS ([writer.md](writer.md)).

## The prototype and the stored mock

Only in a project with `testutil/gxfixture`. Other projects skip this section.

- A UI ticket copies layout and styling from the prototype branch. Give its writer the branch,
  commit, files and components ([writer.md](writer.md#where-to-look)).
- The first build ticket that needs a new scenario copies the fixture scenario from the prototype
  branch, never its throwaway server code. Every ticket that checks those screens is blocked by that
  ticket.
- At ticket creation, bring the prototype branch up to date with main, save the mock again and
  compare the old and the new one, as [gx-design](../gx-design/SKILL.md#keeping-the-mock-current)
  says. Do this once per run. The old file is kept. A difference that a named main commit explains is
  kept, and the run's summary reports it with links to both mocks. Only an unexplained difference, or
  a lost approved part, is a question to the Person.
- For a state that holds parts of later tickets, save one variant per set of later parts with
  `gx mock save <states.json> --out <mock.html> --leave-out <part>,...`. Save the variants again when
  parts move between tickets, and after any save without the flag. A ticket checks its own variant.
  Never edit a stored mock with CSS to hide a part.
- Chain tickets that share a mock state with `blocked_by`. A part name covers everything its ticket
  adds, wrappers, borders and dividers included.
- A state that only a later part can reach is not listed in an earlier ticket's `## Mock check`.
