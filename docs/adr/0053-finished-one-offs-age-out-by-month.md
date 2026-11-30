# Finished one-offs age out by month, with no archive epic

A finished one-off stays in the project's `one-offs` epic for 30 days, then moves to a folder for
the month it was created, which gx does not index. It keeps its address (`project:one-offs/NN`) for
life. This replaces the move to `one-offs-archived` on finish: that move existed to keep `one-offs`
small, it changed the address, and the archive epic itself grew without limit, so every old one-off
stayed in the snapshot.

## Considered Options

- **Keep both epics and age out of `one-offs-archived`** — two moves and one address change for the
  same indexed size.
- **Yearly folders** — about 600 tickets per folder at the rate of November 2026, against about 55
  per month.

## Consequences

- Search, the ticket page, Retro links, a Schedule's last runs and new-number allocation must also
  read the monthly folders.
- Tickets already in `one-offs-archived` keep their addresses and age out the same way. Nothing new
  goes into that epic.
