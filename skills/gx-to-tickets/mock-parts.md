# Mock parts and fixtures

Read this when a ticket has a `## Mock check`. It adds to the "Mock check rules" in
[SKILL.md](SKILL.md).

- List a part only in the ticket that builds it. A part another ticket adds (a banner, a later row)
  is left out of this ticket's `parts:` and goes in the ticket that builds it.
- The named scenario must render every listed part. Check what the scenario seeds: a model picker
  with a newer-model row, "More models" and an effort stepper needs a scenario with more than one
  model. If it cannot render a part, add the scenario work first, never name a scenario that does not.
- Tickets that edit one shared component are chained with `blocked_by`, not fanned out.
- The writer fills `### Styling facts` with numbers read from the mock's CSS ([writer.md](writer.md)).
