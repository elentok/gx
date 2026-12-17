---
status: open
kind: initiative
---
# ship-sync

## Initial prompt

Make sync reliable on flaky networks.

## Destination

Sync finishes or says why it could not, on any network.

## Milestones

- core | Core sync | goal: Pushes and pulls finish on a clean network | design: sync-core
- retry | Retry | goal: A dropped connection resumes where it stopped
- report | Report | goal: A failed sync tells the user why

## Assumptions

- A1 | The remote accepts a resumed push | tested by: core | state: unknown | evidence: -
- A2 | Users retry by hand today | tested by: retry | state: unknown | evidence: -

## Deferred

- Proxy support | to: retry | why: Needs the retry loop first | from: core | state: open
- Bandwidth limit | to: unplaced | why: No Milestone owns it yet | from: core | state: open
