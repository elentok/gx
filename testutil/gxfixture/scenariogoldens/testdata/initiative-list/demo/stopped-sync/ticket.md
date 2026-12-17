---
status: open
kind: initiative
---
# stopped-sync

## Initial prompt

Make sync reliable on flaky networks.

## Destination

Sync finishes or says why it could not, on any network.

## Milestones

- core | Core sync | goal: Pushes and pulls finish on a clean network | design: stopped-core
- retry | Retry | goal: A dropped connection resumes where it stopped
- report | Report | goal: A failed sync tells the user why

## Assumptions

- A1 | The remote accepts a resumed push | tested by: core | state: broken | evidence: the remote drops partial data

## Deferred

- Proxy support | to: unplaced | why: Not worth it without resume | from: core | state: dropped

## Gate notes

### core
outcome: stop
A1 | broken | the remote drops partial data
taught: The remote cannot resume a push
placed: Proxy support dropped
