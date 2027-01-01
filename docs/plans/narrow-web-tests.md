# Narrow web test selection

Goal: a change to one web page no longer picks most web tests. The app behaves and loads the same.

Only `routes.test.tsx`, `pageHeaders.test.tsx` and `pageReady.test.tsx` may keep the full route
table. Route files are grouped by feature folder.

- [x] Record the baseline: test files picked by `vitest related` for `PresentationPage.tsx`, `SpendPage.tsx`, `ClosedChatPage.tsx` and `Scratchpad.tsx`. Baseline: 90, 88, 88 and 121 files (3116, 2969, 2969, 3874 tests)
- [x] Trial: add the shared shell route builder and the agents route list, move `agentsTestKit.tsx` to them, measure again. Stop and ask if most of its 32 test files are still picked for `PresentationPage.tsx`. Result: 58 files (was 90); none of the 32 is still picked
- [x] Split the other routes by feature folder, compose them in `routes.tsx`, and move the other test helpers and tests to their area lists. Result: 10, 25, 9 and 121 files (412, 672, 282, 3874 tests); `Scratchpad.tsx` stays because `AppShell.tsx` imports it
- [x] Move `SHELL_STRIPS_HEIGHT_VAR` out of `AppShell.tsx` into its own small file
- [x] Add a lint check that refuses a `routes.tsx` value import in any other test or test helper, then record the final numbers. Final: 10, 25, 9 and 103 files (412, 672, 282, 3248 tests)
