# e2e cleanup 04: triage of phone to spend-history (37 flows)

Map ticket `gx:e2e-cleanup/04`. Files under `webui/e2e`: `phone`, `promote`, `ready-epic`, `reload`, `rest`,
`restart-run`, `restart`, `schedules`, `settings-page`, `settings`, `setup`, `sidebar-rows`, `source-wait`,
`spend-history`. Every verdict is a proposal that a later ticket proves.

- Vitest paths are relative to `webui/src`. Go paths are relative to the repo root. `file:N` is the line of the
  `test(` or `it(` that holds the assertion.
- Rules used: `.claude/skills/gx-only-e2es/SKILL.md` (a flow needs a real server round trip, real browser layout
  or a journey across pages). Table format follows `docs/plans/slim-e2e-suite/triage-1.md`, with one row per flow.
- The ticket says 37 flows. `rg '^\s*test\('` finds 37 `test(` lines in these 14 files, so the count matches.
- Duration: none of the `~/.local/share/gx/brief/*-playwright.log` files has a per-flow time. They hold only the
  `[n/229]` progress lines and one suite total (`221 passed (17.4m)` in `20261213T160330`, about 4.7 s a flow on
  average). The column says `n/a`.
- Observation from the logs: flows 237 and 238 fail at `ready-epic.e2e.ts:280` ("a queued epic has no buttons")
  in the three newest runs (`20261213T180403`, `T183309`, `T192222`). Vitest `epic/EpicPage.test.tsx:2249` asserts
  the same fact and is a better place for it. Flows 206 and 250 also failed in the older `T160330` run (8 failures).

## Verdict table

| # | flow | file:line | verdict | replacement status | dur | reason |
|---|---|---|---|---|---|---|
| 1 | 53. Phone, epic page | phone.e2e.ts:48 | KEEP-E2E | none for the geometry (jsdom has no layout); trim in the breakdown below | n/a | real boxes at 375/390px, soft-keyboard `visualViewport` dialog placement, queue agents from the fixture's fake agents |
| 2 | 41. Phone, Design draft page | phone.e2e.ts:204 | KEEP-E2E | layout stays; Start-blocked, footer content and image viewer steps are covered by `design/DraftPage.test.tsx:229,247,264,478`, `design/DraftFooter.test.tsx:30`, `design/DraftImages.test.tsx:8`, `design/ImageViewer.test.tsx:63` | n/a | page stack order, natural button width, one-row footer at 375, paperclip before Remove at 744, ⋯ at row end |
| 3 | 24. Phone, Design page | phone.e2e.ts:330 | KEEP-E2E | swipe, keyboard-up and sheet geometry have no replacement; steps sheet, View toggle and ⋯ menu items are vitest candidates (check `stepped/Progress.test.tsx`, `design/DesignPage.test.tsx`) | n/a | real touch swipe (sidebar vs question cards), `visualViewport` shrink, full-screen jump sheet 390x844, popover fits screen |
| 4 | 247. Promote to Initiative | promote.e2e.ts:24 | TO-VITEST | covered: navigation to the new session, history REPLACE, later visit to the Initiative = `design/DesignPage.promote.test.tsx:42,48,54,65`; failure text = `shell/PromoteFailedStrips.test.tsx:106`; server = `server/designs/promotetest/*_test.go`, `server/epics/initiativesession_test.go:82` (start error on the page) | n/a | page logic over a promote answer; the text-above-button box check is cosmetic |
| 5 | 248. A failed promote and Try again | promote.e2e.ts:67 | TO-VITEST | covered: notice, copy, Try again, same error stays, two presses = `shell/PromoteFailedStrips.test.tsx:67,76,81,90,97,118,125`; no Restore/New session = `design/DesignPage.promoteFailed.test.tsx:44,53`; server = `server/designs/promotetest/unfinished_test.go` | n/a | the notice shows from the snapshot on every page; no layout, no restart |
| 6 | 236. Ready epic: batching and waiting | ready-epic.e2e.ts:68 | TO-GO | rules covered by `tickets/readybatch/group_test.go:20`, `tickets/readyepic/waits_test.go:20`, `tickets/readyepic/remove_test.go`, `server/queue/ready_epic_test.go:17`, `server/judges/ready_test.go:102,126`, `server/judges/batch_test.go:68`. Must be written: a case in `server/judges` that sets `fix-batch.max-follow-ups` and `fix-batch.max-work-tokens` through settings and checks the grouping (no Go test wires those keys) | n/a | the flow never uses `page`: it is CLI only, so the browser adds nothing |
| 7 | 237. Ready epic: Close and Move | ready-epic.e2e.ts:291 | TO-VITEST | page half covered by `epic/EpicPage.test.tsx:2230,2249,2290,2311,2334,2348,2374,2385,2397`, `ticket/CloseFollowUp.test.tsx:109`; server half by `server/judges/readyaction_test.go:74,109,123,153,188,211,244`, `server/judges/personclose_test.go:36,81`, `tickets/readyepic/remove_test.go:100,129,170`. The "seen again" note is `server/judges/close_unbuilt_test.go` (check it names the note) | n/a | the page posts a body and the server applies a rule; both sides have tests. Failing in the newest runs |
| 8 | 238. Ready epic: Close and Move on a phone | ready-epic.e2e.ts:303 | DELETE-DUPLICATE | same steps as 237; the phone menu is `epic/EpicPage.test.tsx:2431,2437,2449` | n/a | only the width differs, and the width switch is one prop |
| 9 | 239. Source epic wait | source-wait.e2e.ts:10 | KEEP-E2E | wait rule covered by `server/judges/scan_test.go:341,365,382` (merge, cancel, archive, every source, no-code source); page text by `followups/FollowUpsPage.test.tsx:143,231`, `workspaces/sidebarModel.test.ts:66`. Must be written: the "Source" section of the filed body (check the filing code's Go test) | n/a | keeps one thing no unit test sees: a merge made by the CLI moves rows out of Waiting on the open page and the sidebar line, over SSE with the fake judge |
| 10 | reload allowance: one allowed reload passes and is counted | reload.e2e.ts:10 | DELETE-DUPLICATE | none needed: the fixture fails any test whose load count exceeds `reloads`, and flow 200 (`reloads: 1`) uses that every run | n/a | tests the Playwright fixture's counter, not gx (its own comment says it is not a catalog flow) |
| 11 | 206. Rest screen, Break (R1) | rest.e2e.ts:41 | KEEP-E2E | Go covers the rules (`server/rest/step_test.go:145,405,438`, `server/rest/routes_test.go:60,89`); parts and order in `RestScreen.test.tsx:123,197,217`; none for mascot width, `inert` on `#root` and two pages clearing together | n/a | second page of one server shows and clears the same screen over SSE, and real layout at 900px and 375px. Mental-health counts: check `stats/` vitest |
| 12 | 207. Rest screen, Bedtime (R2) | rest.e2e.ts:85 | DELETE-DUPLICATE | 206 for second page, 375px and unlock; `server/rest/step_test.go:208,277,405` (message split, End time, sentence variants); `RestScreen.test.tsx:58,81` | n/a | the Bedtime variant only changes text that Go and vitest already assert |
| 13 | 129. Restart server keyboard | restart.e2e.ts:13 | TO-VITEST | `shell/GearMenu.test.tsx:84,145,292`; arrow keys and highlight in `ui/menu/Menu.test.tsx` (check it asserts ArrowDown moves the highlight) | n/a | menu order and one key path inside one control |
| 14 | 130. Restart dialog confirms | restart.e2e.ts:35 | MERGE-INTO 141 | Escape keeps the pid = `restart/RestartDialog.test.tsx:152,398`; pid change is the same check as 141 | n/a | same scenario (`restart-projects`) and the same restart; add "Escape first, pid unchanged, then confirm, pid changes" as steps of 141 |
| 15 | 134. Restart dialog, unreadable version | restart.e2e.ts:57 | TO-VITEST | `restart/RestartDialog.test.tsx:339` (unreadable, too old, bad config, rejected request, Check again) and `:326`; server side `server/lifecycle/restartcheck_test.go:92` (three distinct bad-binary results) | n/a | an alert text per check result; no restart happens. The missing binary start is the same case as "unreadable" |
| 16 | 137. Restart dialog, running agents | restart.e2e.ts:103 | TO-VITEST | `restart/RestartDialog.test.tsx:294,305,313`; count of agents = `server/lifecycle/restartcheck_test.go:58`; fixture count = `testutil/gxfixture/limitsflows/restart_test.go:67` | n/a | dialog lines for agents and migration; the flow never checks that agents survive |
| 17 | 138. Restart dialog, dry run | restart.e2e.ts:138 | DELETE-DUPLICATE | `restart/RestartDialog.test.tsx:326,288,321`; Restart anyway then restart = flow 141 | n/a | failed dry run text and button label are vitest; "ok within 10 s" is not a product rule |
| 18 | 139. Restart with a failed migration | restart-run.e2e.ts:68 | KEEP-E2E | UI half covered by `restart/FailedMigrationStrip.test.tsx:74,87,106,120,163,205,230`; Fix agent server rules by `server/sessions/fixagent/fixagent_test.go:159,210`, `server/projects/migrate_retry_test.go`; slim list below | n/a | the real migration of every project in the store, server back up although one project fails, strip over SSE, retry and CLI clear |
| 19 | 141. Restart server, tab reloads | restart-run.e2e.ts:179 | KEEP-E2E | none: the new build text only appears after a real restart; absorbs 130 and 142 | n/a | real restart into a new binary, page reloads into the new build |
| 20 | 142. Restart server, other tab | restart-run.e2e.ts:196 | MERGE-INTO 141 | strip text = `restart/NewVersionStrip.test.tsx:17`; unsent text kept = add to the same step | n/a | same `restart-projects` plus next binary; restart from tab 2, tab 1 shows "New version" and keeps its text (`reloads: 2`). Saves one 45 s restart |
| 21 | 143. Restart server, server does not return | restart-run.e2e.ts:219 | DELETE-DUPLICATE | `restart/RestartDialog.test.tsx:441,461` (60 s give-up text, log path, reload on new instance); log text in server answers = `server/lifecycle/restartcheck_test.go:58` | n/a | the flow fast-forwards the page clock, so only dialog logic is real; recovery after `restart --continue` is the instance-change case at `:461` |
| 22 | 145. Restart server, two tabs | restart-run.e2e.ts:253 | DELETE-DUPLICATE | `server/lifecycle/restart_test.go:148,163` (second request refused); `restart/RestartDialog.test.tsx:411,433` | n/a | only the dialog text "Restarting..." per tab; the refusal rule is Go |
| 23 | 146. Restart dialog, launchd binary | restart-run.e2e.ts:280 | DELETE-DUPLICATE | `restart/RestartDialog.test.tsx:321` ("Versions match"); `server/lifecycle/restartcheck_test.go:83` (runs the restart binary, not the server's own) | n/a | next-version text for a binary at another path |
| 24 | 203. Schedules journey | schedules.e2e.ts:4 | KEEP-E2E | slim; list shapes, field values, save bar, create form, delete confirm and refusal text are covered (breakdown below) | n/a | Run now on a held worker makes a live One-off and a link, paused One-off page and Cancel run: server round trips and a journey across pages |
| 25 | 200. Settings page, global journey | settings-page.e2e.ts:51 | KEEP-E2E | slim to the Leader key and phone steps; the rest is covered (breakdown below) | n/a | per-platform keys on three real pages, live update by SSE without reload, `scrollWidth` at 390px |
| 26 | 201. Settings page, project journey | settings-page.e2e.ts:452 | MERGE-INTO 200 | `server/settingsapi/write_api_test.go:208,224`, `settings/SettingsRow.test.tsx:561,572,583`, `settings/SettingsShell.test.tsx:494,527`, `settings/ModelsTable.test.tsx:238-317`, `settings/ChecksEditor.test.tsx`, `settings/SettingsPage.test.tsx:147-157` | n/a | keep one step in 200: a project save reaches `project.json` over the real server; everything else is covered |
| 27 | 106. Sign out another device | settings.e2e.ts:53 | KEEP-E2E | UI half = `settings/SettingsPage.test.tsx:690,758`; server half = `server/webauth/web_account_test.go:96` | n/a | two browsers, cookies, and the other page signs out over SSE without a reload |
| 28 | 107. Sign out of this device (+111 CLI revoke) | settings.e2e.ts:93 | MERGE-INTO 106 | `settings/SettingsPage.test.tsx:758`; `server/webauth/web_login_test.go:229`, `web_account_test.go:96,136` | n/a | same `web-logins` scenario; add "sign in a third browser, `gx server web-revoke` it, it signs out" to 106 |
| 29 | 108. Change password | settings.e2e.ts:126 | TO-GO | `server/webauth/web_account_test.go:239`, `webauth_store_test.go:641,653,668`; UI = `settings/AccountPages.test.tsx:54,81,110`. Check that `:239` signs in with the new password; add one assertion if not | n/a | a rule of the auth store (others signed out, new password works) |
| 30 | 109. Reset authenticator | settings.e2e.ts:156 | TO-GO | `server/webauth/web_account_test.go:301` (abandoned reset keeps the old secret, finish swaps it), `webauth_store_test.go:683,695,716`; UI = `settings/AccountPages.test.tsx:133,141,188` | n/a | server rule; waits for 30 s TOTP steps and has a 240 s timeout, the slowest flow in these files by design |
| 31 | 110. Web reset from the CLI | settings.e2e.ts:234 | KEEP-E2E | server = `server/webauth/webauth_store_test.go:727,750`; setup steps = `auth/SetupPage.test.tsx`; the live switch has no test | n/a | an open signed-in page flips to Setup when the CLI runs `web-reset`; stop the flow after "step 1 of 3" and the code check (flow 99 owns the rest) |
| 32 | 112. Add the authenticator after a CLI reset | settings.e2e.ts:257 | TO-GO | `server/webauth/web_totp_test.go:150`, `webauth_store_test.go:117,151,177,225`, `web_account_test.go:347`; UI = `auth/LoginPage.test.tsx:98,123`, `settings/AccountPages.test.tsx:163` | n/a | secret handling and the stale code check are server rules; the field order is a vitest assert |
| 33 | 99. First-run setup | setup.e2e.ts:34 | KEEP-E2E | error steps are covered by `auth/SetupPage.test.tsx:35,70,79,104` and `server/webauth/webauth_store_test.go:348,365`; happy path stays | n/a | real setup code from `gx server status`, cookie, first sign-in, no history entry behind (`navigation.canGoBack`) |
| 34 | 100. Setup from the QR link | setup.e2e.ts:75 | MERGE-INTO 99 | `auth/SetupPage.test.tsx:28` (code from the hash fills the field) | n/a | open the `gx server web-url` link in a new page as the way to pass the code step of 99, instead of typing it |
| 35 | 101. Setup and login with TOTP off | setup.e2e.ts:100 | TO-GO | `server/webauth/web_totp_test.go:105`, `webauth_store_test.go:91`; UI = `auth/SetupPage.test.tsx:45,138`, `auth/LoginPage.test.tsx:39`, `settings/SettingsShell.test.tsx:417` | n/a | TOTP-off is a server rule plus text for two steps |
| 36 | Sidebar rows | sidebar-rows.e2e.ts:14 | KEEP-E2E | slim; most steps are covered (breakdown below) | n/a | focus ring after a real key, real hover and touch reveal, row heights, jump row heights and clamp |
| 37 | 250. Spend history: popup, Stats and edge shapes | spend-history.e2e.ts:21 | TO-VITEST | `usage/LimitsBlock.test.tsx:329,385,416,455,469`, `stats/SpendCards.test.tsx:39,48,110,181,196,229,245,280,285`, `stats/StatsPins.test.tsx:178`; server = `server/limits/spendlimit/stats_test.go:57,105,151`, `server/limits/spendlimit/server_test.go:131,343,395`, `testutil/gxfixture/limitsflows/spendlimit_history_test.go:39,72,84` | n/a | its own header says what each card renders lives in vitest; the 390px `scrollWidth` check moves to flow 184 in `stats.e2e.ts:62`, which already measures it at 375px |

## Breakdown of the big KEEP-E2E flows

What stays in the browser and what moves out. "check" means I did not open that test and a later ticket must.

### 53, 41 and 24 (phone.e2e.ts)

- `expectMoreAtRowEnd` runs on seven pages (epic, ticket, Design draft, chat draft, archived epic, Design, chat) over
  three flows and three extra `start()` calls. Fold the extra pages into one phone flow that starts once, if a
  scenario can hold all seven page kinds. This is the one cleanup that cuts the flow count here.
- 53 keeps: meta below title, 80 px indent, 44 px buttons as wide as the note row, ⋯ at row end, the bottom-placed
  Start over dialog with a 250 px `visualViewport`. It waits up to 30 s for `4/8` (queue agents merge); keep that
  part of the Queue card only if the scenario is cheap.
- 41 moves out: blocked Start (`design/DraftPage.test.tsx:229,255,264`), footer has three buttons and Remove is an
  icon named "Remove draft" (`:247`, `:606`), image picker, viewer and "closing starts no design" (`:478`,
  `design/ImageViewer.test.tsx:63`; write one assert on no `/v1/designs/open` request).
- 24 keeps: sidebar swipe blocked on question cards (`design/QuestionSheet.test.tsx:195` only checks the marker, not
  the gesture), `visualViewport` 300 px shorter hides the title, jump sheet 0,0,390x844, one-row footer at 390px.
  24 moves out (check each): steps sheet open/close/Escape, View toggle, Send disabled until answered, gaps popover
  text, ⋯ menu items, Auto switch text.

### Sidebar rows

| step | verdict | coverage |
|---|---|---|
| focus ring after keyboard, none after click | KEEP-E2E | real `:focus-visible`; shrink to the five checks that use a key |
| chevron expand and collapse, click navigates only | TO-VITEST | `shell/SidebarRows.test.tsx:359,455` |
| Alt shows numbers, no `/v1` request, no DOM change outside | TO-VITEST | `shell/SidebarRows.test.tsx:694`; write: the no-request and no-outside-change asserts |
| Cmd+B, j/k, l/h, Enter, chat Enter focuses the prompt | TO-VITEST | `shell/SidebarKeys.test.tsx:130,139,169,187,194,206` |
| tree row columns, guide line within 0.5 px, status gap | KEEP-E2E | real layout |
| hover reveals the button at 1280px, Tab reveals it, touch shows all | KEEP-E2E | real hover and touch media |
| draft row menu, Rename, Remove asks first, empty draft removes at once | TO-VITEST | `shell/SidebarRows.test.tsx:272,306`, `shell/CommandPalette.test.tsx:317`; write: bad-slug refusal text and Cancel focused |
| two-line rows, sort by project, status and name | TO-VITEST | `shell/SidebarRows.test.tsx:218,238,250,833,851,863,908,929,952` |
| 46/36/40 px frame heights, long project cut off | KEEP-E2E | real layout; keep one pass at 1280px and one at 390px |
| jump rows 60 px, line clamp, bare chat centred | KEEP-E2E | real layout |
| jump search, arrows, Escape, Enter | TO-VITEST | `shell/JumpPalette.test.tsx:176,297,305,320,336,360,377`, `nav/JumpMenu.test.tsx:115,185` |
| command palette rows under 60 px | KEEP-E2E | one height assert, can ride the jump step |

### 200 (settings page, global)

Keeps: Leader key on three pages with real keyboard, live change by SSE, refused key, and the 390 px
no-sideways-scroll checks. Everything else moves:

- number and duration reach `config.json`, other keys intact: `server/settingsapi/write_api_test.go:70`,
  `settings/SettingsRow.test.tsx:43`; group chip: `settings/SettingsPage.test.tsx:797`
- bad duration refused, draft stays: `server/settingsapi/apply_test.go:51`, `settings/SettingsRow.test.tsx:116`
- Reset removes the key: `settings/SettingsRow.test.tsx:93`
- secrets never in the read or the DOM: `server/settingsapi/read_test.go:83`, `settings/SettingsRow.test.tsx:291`
- notification chips, off channel keeps its token, Push switch: `settings/SettingsPage.test.tsx:1036,1081,1146,1192`
- startup-only key says restart: `settings/SettingsRow.test.tsx:208,217`, `server/settingsapi/write_api_test.go:163`
- Models cells and inherited judge model: `settings/ModelsTable.test.tsx:89,144,155,170`, `server/settingsapi/read_test.go:250`
- retired slugs: `settings/SettingsPage.test.tsx:147`; herdr notice: `server/settingsapi/read_test.go:115`
- seven global categories: `settings/SettingsShell.test.tsx:239`
- Leader key without Cmd, Ctrl or Alt refused: check `server/settings/leaderkeys_test.go` and `leaderKey.test.ts`

### 203 (schedules)

Keeps: switch flip and `gx schedules show` agree, Run now on a held worker (new run row with a link), a second Run
now refused, Create lands on the new Schedule, Delete, paused One-off page and Cancel run, Back repaints the list
(regression of React error 185). Moves out:

- menu order and Scheduled prompts entry: `shell/SidebarFooter.test.tsx:113`
- list, Off here, empty, all-off banner, project not found: `schedules/SchedulesPage.test.tsx:73,80,123,131,153`
- page fields, last runs: `schedules/SchedulePage.test.tsx`, `schedules/LastRuns.test.tsx:21,37,45`
- save bar, Discard, Save: `schedules/SchedulePage.test.tsx:159,182`; Delete confirm: `:295`
- Run now refusals: `schedules/SchedulePage.test.tsx:228,239`, `server/schedules/runnow_test.go:84`

### 139 (failed migration)

Keeps: restart with one failing project, server comes back, the other project migrates, strip shows on two pages,
Retry migration clears it, `gx tickets migrate` clears it, a passing restart clears it. Moves out:

- strip rows, retry command, Retry busy and refusal: `restart/FailedMigrationStrip.test.tsx:74,87,106,120,140,230`
- Fix agent dialog, Copy, Start, name-taken refusal: `restart/FailedMigrationStrip.test.tsx:163,205`,
  `server/sessions/fixagent/fixagent_test.go:159,210`
- session tier, project and launch flags (`--model opus --effort high`): check `server/sessions/fixagent/fixagent_test.go`
  for a tier and directory assert; write one if absent

### 99 (setup)

Keeps the happy path from `gx server status` code to first sign-in, with 100 as its code step. Wrong code, short
password, mismatch, TOTP clock message and the three-step text move out to `auth/SetupPage.test.tsx:35,70,79,104`.

## Totals per verdict

| verdict | flows |
|---|---|
| KEEP-E2E | 13 (53, 41, 24, 239, 206, 139, 141, 203, 200, 106, 110, 99, Sidebar rows) |
| TO-VITEST | 7 (247, 248, 237, 129, 134, 137, 250) |
| TO-GO | 5 (236, 108, 109, 112, 101) |
| MERGE-INTO | 5 (130 into 141, 142 into 141, 201 into 200, 107 into 106, 100 into 99) |
| DELETE-DUPLICATE | 7 (238, reload allowance, 207, 138, 143, 145, 146) |
| total | 37 |

After the merges the 37 flows become 13, and several of those shrink. No new flow is needed. `playwrightguard`
`maxFlows` falls by 24 when all of this lands.

## Least-sure KEEP-E2E verdicts

1. 110. Web reset from the CLI: the live flip of an open page to Setup might be a vitest case on the auth gate if
   that gate reads an event. I did not find such a test, so I kept it.
2. 239. Source epic wait: Go and vitest cover each rule and each render. What is left is the SSE link from a merge
   to the open Follow-ups page. It could go if a vitest case drives a refetch on the epic-merged event.
3. 206. Rest screen, Break: layout is real (mascot width, order of tops), but the order of parts is also in
   `RestScreen.test.tsx:123`. Keep only if the narrower mascot at 375px matters; the two-page clear is the strong reason.
4. 106. Sign out another device: `server/webauth/web_account_test.go:96` already proves the 401 and the stream end.
   It stays only for the browser side (the second page shows Sign in without reload).
5. 203. Schedules journey: with the trims it is one Run now and one paused Cancel. If `server/schedules/runnow_test.go`
   plus a recovery flow cover the paused case, the whole flow could become vitest.

## Replacements to write (none exist today)

- Go, `server/judges`: `fix-batch.max-follow-ups` and `fix-batch.max-work-tokens` from settings change the grouping (from 236).
- Go, `server/webauth/web_account_test.go:239`: assert the new password signs in (from 108), if it does not.
- Vitest, `shell/SidebarRows.test.tsx`: Alt shows numbers with no request and no DOM change outside the sidebar;
  Rename draft with a bad slug shows the refusal; Remove confirm has Cancel focused.
- Vitest, `design/DraftPage.test.tsx`: closing the image viewer starts no design.
- Check, not write yet: `server/sessions/fixagent` tier and directory; filed-body "Source" section; mental-health
  stats counts after an unlock (flow 206).

## Probe commands

No live probe was run. I read the flows and `webui/src` and searched tests with `rg`. These searches reproduce the
facts above.

```sh
WT=<path of a worktree of this branch>
rg -n '^\s*test\(' $WT/webui/e2e/{phone,promote,ready-epic,reload,rest,restart-run,restart,schedules,settings-page,settings,setup,sidebar-rows,source-wait,spend-history}.e2e.ts
rg -n '^\s*(it|test)(\.each)?\(' $WT/webui/src/restart/RestartDialog.test.tsx $WT/webui/src/shell/SidebarRows.test.tsx
rg -n '^func Test' $WT/server/webauth/web_account_test.go $WT/server/judges/scan_test.go $WT/server/settingsapi/write_api_test.go
rg -n 'passed|failed' ~/.local/share/gx/brief/20261213T160330.399667000-playwright.log
```
