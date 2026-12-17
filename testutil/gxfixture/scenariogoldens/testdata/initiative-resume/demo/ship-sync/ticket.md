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

## Gate notes

### core
outcome: continue
