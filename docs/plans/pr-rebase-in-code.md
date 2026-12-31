# gx rebases a conflicting PR epic itself

- [x] 1. Rebase in code: fetch, rebase onto `origin/<epic>` then `origin/<trunk>` (stacked: `--onto`), push with a lease. A conflict with others' commits pauses the epic.
- [ ] 2. PR watcher and the manual retry use it. Only a trunk conflict creates a merge ticket, targeting `origin/<trunk>`; skip while the epic's branch is in use.
- [ ] 3. When the agent finishes, gx verifies the rebase and pushes. Not rebased: pause "needs rebase". Push rejected: restore the branch and try at the next PR check.
- [ ] 4. Rename the button to "Retry rebase" on PR epics (web, TUI) and fix the "merge again" messages.
- [ ] 5. Update `docs/specs/pr-flow.md` and `GLOSSARY.md`.
