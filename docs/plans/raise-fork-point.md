# Fork later, and keep child tickets within the split limit

Tickets stay at 60K of planned work. Forking starts at 105K total context and is forced at 120K. The
verify cap stays at 110K, and the smart zone stays at 130K.

- [x] Fork later: send the context note at 105K (`cmd/agent/agent_context_note.go`), give the implement
  fork guard its own margin so it fires at 120K while the verify cap keeps 110K
  (`ralphloop/supervise/contextcap.go`), and update the thresholds in `gx-implement`
  (`SKILL.md`, `forking.md`), the comment in `ralphloop/agent/agent.go` and the tests.
- [ ] Limit child tickets: refuse an open `implement` ticket with a parent that is estimated over
  `SplitLimitTokens` (`gx tickets add`, and `set` when it opens a ticket or changes its estimate),
  drop the "below its parent" warning, and change the child sizing rule in `forking.md` to "estimate
  the work that is left, and open two children when it is over 60K".
