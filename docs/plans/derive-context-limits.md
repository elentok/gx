# Derive the context limits from the smart zone

No limit changes its value. Badges stay fixed at 75K and 100K. Work budgets stay separate.

- [x] Go: derive the interrupt margins and the fork point from `SmartZoneCeiling` in `ralphloop/agent`, use them in the caps, the fork note and the status line, and fix the `DefaultSmartZone` comment.
- [ ] Verdict and skills: `gx agent context-window` prints `fork=yes|no`; `gx-implement` and `docs/ralph-loop-queue-orchestrator.md` drop the hand-typed numbers.
