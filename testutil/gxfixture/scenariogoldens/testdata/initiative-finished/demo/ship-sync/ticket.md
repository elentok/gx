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
- retry | Retry | goal: A dropped connection resumes where it stopped | design: sync-retry

## Assumptions

- A1 | The remote accepts a resumed push | tested by: core | state: confirmed | evidence: resumed push passed in sync-core
- A2 | Users retry by hand today | tested by: retry | state: confirmed | evidence: retry loop resumed in sync-retry

## Gate notes

### core
outcome: continue
A1 | confirmed | resumed push passed in sync-core
taught: Resumed pushes work
placed: none

### retry
outcome: done
A2 | confirmed | retry loop resumed in sync-retry
taught: Retries resume after a drop
placed: none
