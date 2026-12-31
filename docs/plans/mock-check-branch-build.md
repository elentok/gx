# Mock checks use the checkout's build (follow-up 3088)

- [x] `gx tickets mock check` and `mock repair` run the checkout's build inside a gx checkout (`cmd/delegate.go`, `selfbuild`)
- [x] The server's mock review builds gx from the epic worktree and runs the check in that build, falling back to the in-process check (`server/mockreview/mockreviewrun`)
- [x] Update the docs that describe the old behaviour (`gx-investigate/gotchas.md`, command help, selfbuild help)
