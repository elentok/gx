# Sidebar: failed follow-ups fold into the waiting row

Decided: variant A. A failed follow-up has no sidebar row. Its project's waiting row leads line 2
with a red "N failed" and a red icon. A project with failures and nothing waiting gets a
"N follow-ups failed" row. Judging rows are unchanged. The row links to the project's Follow-ups page.

- [x] `sidebarModel.ts`: one row per project from failed + waiting; `failed` count on `JudgeRow`
- [x] `SidebarRows.tsx` / `JudgeRows.tsx`: red "N failed" before the status
- [x] Unit and component tests (`sidebarModel.test.ts`, `SidebarRows.test.tsx`)
- [x] e2e: `sidebar-rows.e2e.ts`, `judge-board.e2e.ts`
- [ ] Code review and fixes
- [ ] Commit and merge to main
