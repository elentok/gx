# Few pauses, and every pause is recoverable from the web UI

A pause stops work until a person acts, so gx pauses only when it cannot recover on its own. Every
pause, on a ticket or on an epic merge, offers at least one web button that ends it. When the cause
lies outside gx (a hand-made commit, a deleted trunk branch, a dead herdr), the card names the fix,
and a button finishes the job after it. No pause needs a gx CLI command.

"Every pause" means ticket pauses plus the `merge-error`, `dirty-trunk`, `trunk-missing` and
`needs-rebase` merge blocks. `blocked-cycle` and `parent-defect` are graph events, not pauses.

## Consequences

- Each pause kind has a row in the pause-to-verb table with at least one verb the web serves. A
  test fails when one is missing.
- A spec that adds a pause kind, or a new way into an existing one, says why gx cannot recover on
  its own and which web button ends the pause. The gx-design review raises a finding when it
  doesn't.
- The Login hold is a way into `blocked-pane`: an agent that still fails on the login after three
  `continue` tries pauses its ticket. gx cannot recover on its own, because the test request proves
  the login works and the tries are spent. The web Retry button ends the pause. The Login hold
  itself and the queue hold are not pauses.

## Amendment: the rebase pause

An epic with `rebase_state` set is Paused, as "Rebasing on main" or "Rebase on main failed". It
is a way into an existing pause, not a new ticket pause kind: no ticket is paused, and the epic
claims nothing while it lasts. While the rebase runs, gx owns the pause and ends it itself, so
the epic has no Resume button. The rule: a pause that gx starts and ends itself needs no web
button, if it always ends in success or turns into the failed pause, also after a server restart.
When the rebase fails, gx cannot recover on its own, because a conflict the conflict agent cannot
fix needs the Person to choose between a retry and the old code. The web "Try again" and "Resume
without rebasing" buttons end the pause, so it stays recoverable from the web.
