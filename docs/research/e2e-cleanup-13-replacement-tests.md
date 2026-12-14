# e2e-cleanup 13: which replacement tests exist today

Question: for every flow the spec moves or deletes "after a replacement exists or is written", which replacement test exists, and does it assert the same fact?

Read at commit `594e9b89d` (branch `e2e-cleanup-design`). Paths are repo-relative. Nothing was run except reads (see Probe commands).

Verdict key: `exists` = a test today asserts the flow's whole fact (possibly as a chain of tests). `write` = a named test must be written first. `stay` = no test can hold the fact; the flow stays.

## Summary

| Item | Verdict | Test (path and name) | Gap |
|---|---|---|---|
| 228 Dev build off | exists, plus one assertion | `server/devbuild/target_test.go:44` TestTarget_AnotherRestartBinaryIsAMismatch; `:171` TestTarget_AResultStaysWhileBuildIsOff; `webui/src/restart/DevBuildOff.test.tsx:57,73`; `cmd/serverapi/devbuild/devbuild_test.go:88` TestBuild_Refusals | `TestTarget_Unknown` (`:138`) never checks the sentence start "gx cannot find where make install writes"; add one `HasPrefix` line there. The fixture web test `devbuild_test.go:306` asserts less (code and target only) |
| 81/82 Tray popover and offline | stay | data: `testutil/gxfixture/health_test.go:46,87`; client: `webui/src/health/HealthPopover.test.tsx:128,431,441-494` | The spec's "Go test for the 5 s update" is wrong: the 5 s is the browser's `POLL_MS` (`webui/src/health/useHealthReport.ts:6`), not the sampler. The fake process table is already tested in Go. What no test holds: popover geometry at 390px (x 42 to 388, ellipsis) and a real server stop (fade, `opacity 0.45`) |
| 231 Map page | stay (or write 1 test and drop 3 steps) | `webui/src/map/MapPage.test.tsx`; `testutil/gxfixture/webflows/mapscenarios_test.go:16` TestMapPageScenario; View map entries in 5 vitest files | Three steps have no test: images decode in a real browser (`naturalWidth`), the 390px one-column check, the CLI edit reaching the open page through the server event. Design page has no "Images" group: no vitest (write in `design/DesignPage.test.tsx`) |
| 249 tray | exists | `usage/LimitsBlock.test.tsx:329,358,366`; `usage/LimitsTray.test.tsx:115,156`; `testutil/gxfixture/limitsflows/spendlimit_test.go:19,85` | Triage said no test covers "failed read keeps the amount" and the gx line below the row: both are covered (`LimitsBlock.test.tsx:366,336`, `spendlimit_test.go:98-104`). `data-percent="86"` on the C bar is not asserted at tray level (only `barFill` at `LimitsTray.test.tsx:84`) |
| 249 strip | exists | `usage/SpendStrips.test.tsx:66-122`; `server/limits/spendlimit/warn_test.go:14` TestReloadingTheWarnThresholdFlipsTheMarkAndPublishes | Triage said "Warn below save": it is covered server-side (`warn_test.go:14`) and by `SpendStrips.test.tsx:94`. Lost: strip visible at 390px (real layout) |
| 249 hold | exists, glue unasserted | `webui/src/verdict.test.tsx:84,95`; `SpendStrips.test.tsx:128,138,150`; `limitsflows/spendlimit_refused_test.go:41,85`; `server/limits/spendlimit/override_test.go:195` | No test that the page row loses the verdict after Override (relies on the generic event refetch) |
| 239 Source epic wait | write | server: `testutil/gxfixture/webflows/judgesource_test.go:43`; `server/judges/scan_test.go:341,365,382`; `cmd/ticketsflow/tickets_follow_up_test.go:179,299`; page text: `followups/FollowUpsPage.test.tsx:143,231`; `workspaces/sidebarModel.test.ts:66` | No vitest drives an event refetch of the follow-ups page (its fake connection never emits: `FollowUpsPage.test.tsx:79`). Write it there. Also: closing a Waiting follow-up (the "echo" step) has no Go test (write in `server/judges/personclose_test.go`) |
| 126 (a) Escape over the question sheet | write | pieces: `ui/expandable-text/CodeEditor.vim.test.tsx:239`, `LargeEditor.test.tsx:88`, `PromptBox.test.tsx:261` | Nothing opens the large editor inside the sheet and presses Escape. Write in `design/QuestionSheet.test.tsx` (vitest first), page-level "Questions view stays" in `design/DesignPage.test.tsx` |
| 126 (b) start-over popover | write (partly exists) | `shell/ConfirmHost.test.tsx:255,111`; `ticket/ActionCard.test.tsx:272` | Existing run with vi mode off. Missing: vi on, and the backdrop press that closes only the editor. Write in `shell/ConfirmHost.test.tsx` |
| 126 (c) Tab and Shift-Tab (third 126 flow, not in the spec's "both parts") | stay | `PromptBox.test.tsx:216,732` | Real focus order has no test |
| 91 Removed session draft | exists | `webui/src/App.test.tsx:33` + `webui/src/drafts.test.ts:67-91` | `App.test.tsx` uses a round draft, `drafts.test.ts` the composer key; the chain is whole. Triage named `AppShell.test.tsx`: wrong file, the wiring is in `App.tsx:25` |
| 241 Claim cards | write | server: `designflows/claimcards_test.go:13`; send: `design/Composer.test.tsx:868` | No vitest renders the four claim lines or "Not verified (information, no answer needed)". Write in `design/QuestionSheet.test.tsx` |
| 187 Remove image and limits | write (small) | `design/ComposerImages.test.tsx:113,131,167`; `design/imageLimits.test.ts:54,64`; Go delete: `server/sessions/prompt/promptflows/sessionimages_test.go:229` | No test removes a *ready* image and expects `deleteSessionImage`, and none adds 11 files to a draft with 1 and expects 9 ready + 2 failed "Max 10 images" tiles. Write both in `design/ComposerImages.test.tsx` |
| 97 Session model label | write (one Go assertion) | label: `agents/AgentComposer.test.tsx:80`; handoff tier: `testutil/gxfixture/designflows/design_test.go:422` | Handoff test checks tier `worker` only. Add model `claude-sonnet-5-5` and effort `medium` at `:422` (same file) |
| 156 second ("Type refuses !x") | write (small) | `server/sessions/webattach/webattach_test.go:329` ("bang prefix" case); `server/wire/prompttext/prompttext_test.go:9`; `design/ScreenModal.test.tsx:328` | The attach-input case only asserts `Refused`, not the reason `prefix-not-allowed` or the text "text may not start with !", nor that no bytes were pasted. Tighten in `webattach_test.go` |
| 149 Command list freshness | exists | `commandlist/cache_test.go:51,74`; `commandlist/builtins_test.go:103`; `commandlist/claude_test.go:105`; `testutil/gxfixture/designflows/commandsscenarios_test.go:56`; `webui/src/commands/useCommandList.test.tsx:98-184` | Server and page halves are tested apart; no test joins them (the join is the flow) |
| Group two: `waiting` ring tone | exists | `webui/src/design/DesignPage.test.tsx:133-159` (Actionable gives `waiting`, no comet) | none |
| Group two: footer button order | exists | `webui/src/design/Composer.test.tsx:370` (Add image, Note, Auto, Send) | DOM order, not pixel x; same unless CSS reorders |
| Group two: Retro cancel then Archive | exists | `server/ticketwrite/retrostamp_cancel_test.go:18` TestCancel_RetroLetsItsEpicArchiveStampedSkipped | Test uses a paused retro, the flow a draft one; `server/ticketops/cancel.go:23-78` has no status branch but "done" |
| Group four: `fix-batch` keys | write | rules: `tickets/readybatch/group_test.go:20`; config: `config/project_overrides_test.go:237` | No test wires config keys into the judge. Write in `server/judges/batch_test.go` (+ `server/projects` for `FixBatchConfig`) |
| Group four: new password signs in | exists | `server/webauth/web_account_test.go:239`, assertion at `:263` | UI success path (toast "Password changed." and leave) has no vitest: write in `settings/AccountPages.test.tsx` |
| Group four: Alt numbers send no request | write (one assertion) | `shell/useShortcuts.test.tsx:143` | `fetch` is stubbed (`:55`) but never counted |
| Group four: bad-slug Rename refusal | exists | `shell/RenameHost.test.tsx:165`; `design/draftSlug.test.ts:11` | Triage pointed at `SidebarRows.test.tsx`: wrong file |
| Group four: Cancel focus on Remove confirm | exists | `shell/ConfirmHost.test.tsx:100`; `workspaces/itemActions.test.tsx:372` | Draft-specific test checks the Cancel button exists, not focus; focus is the shared host |
| Group four: draft page "starts no design" | write | none | Write in `design/DraftPage.test.tsx` (`open` mock at `:256` style) |

## Items 228 and 81/82

### 228

- The flow has two steps (`webui/e2e/dev-build.e2e.ts:346-381`). Step 1: a differing target gives the text `Build is off. make install writes to <target>, but a restart starts <binary>.`, Build disabled, Restart enabled, and `gx server build --json` refuses with `target-mismatch`. Step 2: an unknown target shows `gx cannot find where make install writes` plus the go error, keeps the failed result and its output below, and disables Build again.
- Step 1 is held by four tests:
  - `server/devbuild/target_test.go:44` asserts the read (`OffCode`, the exact sentence with both paths, `InstallTarget`, `RestartBinary`), a start refused with the same code and message (`assertOff`, `:32-42`), and state `idle` after the refusal.
  - `webui/src/restart/DevBuildOff.test.tsx:57` asserts the alert text, Build disabled, Restart enabled.
  - `cmd/serverapi/devbuild/devbuild_test.go:88-110` asserts `build --json` prints `refused: true` and the reason `target-mismatch` and exits 1.
  - The fixture web test `testutil/gxfixture/webflows/devbuild_test.go:306` only asserts the code and the target path. It is the weakest of the four; the Go server test above does the real work.
- Step 2 is held by `target_test.go:171` (the failed result, its output and log path stay while Build is off), `target_test.go:138` (the go error text is in the reason), `DevBuildOff.test.tsx:73-90` (failed result below the alert, Build again disabled, output region shows `boom`) and `webflows/devbuild_test.go:114-118` (`go.fail` makes `target-unknown`).
- One gap: no Go test pins the first words "gx cannot find where make install writes" (`server/devbuild/target.go:65`). The vitest uses its own sentence (`DevBuildOff.test.tsx:12-13`). Add one `strings.HasPrefix(st.OffReason, "Build is off. gx cannot find where make install writes")` check to `TestTarget_Unknown`. With that line the flow can move.

### 81/82

- The flow (`webui/e2e/health.e2e.ts:11-97`) checks: rows and cause links, "Updated Ns ago" counts up, `setHealth` shows "60% busy" within 5 s, a 390px popover at x 42 to 388 with cause labels cut by an ellipsis, then a stopped server (Tray faded to 0.45, values kept, "Offline. Values from Ns ago.").
- Does a test of the fixture's fake process table exist? Yes, in Go, and it goes through the real server:
  - `testutil/gxfixture/health_test.go:87` TestHealth_TheProcessTableNamesTheAgentByItsTicket: waits for agent, process and other-users rows, ticket address, busiest `go test`, label `build.js`, then edits the process file and sees the order change.
  - `health_test.go:46` TestHealth_TheControlFilesSteerTheMeters: `cpu=90 mem=85 pressure=warn`, unavailable CPU, 8G disk.
  - `server/health/healthprocs_test.go:75-250` and `healthprocfile_test.go:20` hold the sampler and the file reader.
  - So the spec's sentence "no such test exists today" is wrong for the table. The claim checker looked only for the sampler (`healthwatch_test.go`).
- The 5 s update is a client rule: `webui/src/health/useHealthReport.ts:6` (`POLL_MS = 5000`, `:38` the interval). A Go sampler test cannot hold it. Vitest does: `HealthPopover.test.tsx:128` ("polls every 5 seconds while open and stops when closed"), `:431` (footer ages from server times), `:463` (offline keeps values, counts up, stops polling, fetches on reconnect), `:450` (`data-stale`).
- What stays unheld (jsdom has no layout, and the stop is a real server stop): the 390px geometry (`health.e2e.ts:62-73`), the real stop-server fade with `opacity 0.45` (`:85-90`; `HealthPopover.test.tsx:450` only checks `data-stale`). Per the spec rule ("If a replacement cannot hold the fact, the flow stays") 81/82 stays. Its data steps (`:17-37`) duplicate Go and vitest and could be cut from the flow to save time; the layout and stop steps are the reason to keep it.

## Item 231 and the three 249 flows

### 231

- Steps in `webui/e2e/map.e2e.ts:14-148`: View map from a card, a sidebar row, the epic page; the menu items (`:53-60,82`); the 7 sections in file order (`:76`); both ticket link forms; archived plain text; thumbnails load (`naturalWidth`) and the viewer; a CLI section edit shows with no reload; 390px one column; Design page has no image row; archived map from the Archive menu.
- Held: card `epics/EpicCard.test.tsx:1096`, sidebar `shell/SidebarRows.test.tsx:547`, epic page `epic/EpicPage.test.tsx:1479`, Archive `archive/ArchivePage.test.tsx:148`, palette `shell/CommandPalette.test.tsx:290`, menu content `design/SessionControls.test.tsx:349`, `MapPage.test.tsx:156,296,360,366,374,416,427`; sections and links and images list and map refs from real data: `mapscenarios_test.go:16-91`; image bytes route: `server/designs/designs_image_read_test.go`.
- Not held: (1) images that decode in a browser through the cookie (`naturalWidth`), (2) the 390px column and no sideways scroll (`map.e2e.ts:108-121`), (3) the CLI section edit reaching the open page: `MapPage.test.tsx:374` publishes the event by hand and no Go test I found asserts the event for a `tickets section` write, (4) "Design page has no Images group": no vitest in `design/DesignPage.test.tsx` (rg for `Images` returns none there).
- Verdict: stay (9 s, per triage-3 row "231"). If the Person accepts dropping (1) to (3), write item (4) in `design/DesignPage.test.tsx` and the flow can go.

### 249 tray (`spend-limit.e2e.ts:26`)

- Facts: C bar `data-percent 86`, tone `waiting`, title; row text "$215.13 of $250.00 spent this month" and reset date; gx line "$4.82" below the row; refresh with a new limit; failed read keeps the amount (`failed ·`); `past-reset` shape shows 0 and "waiting".
- Held by `usage/LimitsBlock.test.tsx:329` (row, reset, gx line after the row), `:358` (waiting), `:366` (failed read keeps numbers), `usage/LimitsTray.test.tsx:115` (title and tone on the C bar), `:96` (empty while waiting), `:156` (Refresh posts one reading), `limitsflows/spendlimit_test.go:19` (shapes seed the summary incl. `past-reset`), `:85` (control file steers the next reading; a failed reading keeps the old amounts, `:98-104`).
- The triage note that "nothing covers refresh then a failed read keeping the amount, nor the gx line under the row" is out of date: both are asserted. Verdict: exists.

### 249 strip (`:66`)

- Facts: strip text with amounts and reset; X close; stays hidden after reload; returns on a new limit; shown on other routes; Warn below 0 hides it and 50 shows it; 390px.
- Held by `usage/SpendStrips.test.tsx:66,73,86,94,103,112`; `server/limits/spendlimit/warn_test.go:14` (a changed `budget.claude-spend-warn-below` flips the mark and publishes `limits-changed`) and `:47` (marks); the setting row exists in the registry (`config/registry/registry_test.go:282`). The strip mounts once in `shell/AppShell.tsx:120`, so "every route" follows.
- Lost without a test: the 390px visibility check (real layout, one line). Verdict: exists.

### 249 hold (`:114`)

- Facts: red strip "Claude spend limit reached", no Close; ticket verdict "Claude usage: 100% of the spend limit, resets"; Override click removes the verdict; strip shows "The hold is overridden."
- Held by `SpendStrips.test.tsx:128,138,150`, `limitsflows/spendlimit_refused_test.go:41` (verdict text) and `:85` (override ends the spend verdict), `server/limits/spendlimit/override_test.go:195` (summary marks overridden), `webui/src/verdict.test.tsx:84` (button on a spend verdict) and `:95` (click posts `{harness: "claude"}`).
- Not asserted: that the epic page row loses the verdict after the click (event refetch). Verdict: exists; the glue is the generic refetch of `useFetched`. Triage-5 "least sure 4" is answered by these tests, not by a new vitest.

## Item 239

- The flow (`webui/e2e/source-wait.e2e.ts:10-97`): filings from an unmerged epic and its Retro wait, a chat one and a merged-epic one are judged; closing a Waiting row leaves no row, result or judge; the Waiting list and the sidebar line name the epic; the filed body records the source epic; merge starts its judges; cancelling the other epic starts the last.
- Server half is whole in Go: `testutil/gxfixture/webflows/judgesource_test.go:43` TestJudgeSource_AFollowUpWaitsForItsEpicToBeMergedOrCancelled follows the same steps through the real server (filing as epic agent, Retro, chat, merged, reporter hook; no judge before merge, `:74-81`; merge releases alpha and bravo, not the reporter, `:83-88`; cancel releases the reporter, `:90-98`). The rule: `server/judges/scan_test.go:341,365,382`. Source recorded: `cmd/ticketsflow/tickets_follow_up_test.go:179,186,299`. Text: `followups/FollowUpsPage.test.tsx:143,231`, `workspaces/sidebarModel.test.ts:61`. `server.go:662` wires `idx.OnRescan(judges.FollowUps.Scan)`.
- There is no "epic-merged" event. The page refetches on any server event: `webui/src/useFetched.ts:104` calls `useRefetchOnEvents`; `webui/src/refetch.ts:66` (`conn.onEvent`), debounce 500 ms (`:4`). The generic hook is tested (`useFetched.test.ts:434`), the page is not: `FollowUpsPage.test.tsx:74-81` builds a connection whose `onEvent` returns a no-op, and `:404` refetches only after a write.
- Write 1 (vitest): in `webui/src/followups/FollowUpsPage.test.tsx`, make the fake connection capture its `onEvent` listener. Render with a waiting row, change the fetcher to return it as a result, fire the event, advance 500 ms with the existing fake timers (`:104`), expect the row gone from Waiting. The sidebar line has the same hook (`shell/SidebarRows.tsx:796`); `SidebarRows.test.tsx:125` already has the same no-op `onEvent`, so a second case is cheap.
- Write 2 (Go): `server/judges/personclose_test.go:36` closes a running follow-up with a live judge only. The e2e "echo" step closes a Waiting one that has no judge. Add a case there asserting no row, result or judge remains.
- Verdict: write (the two items); then the flow can go.

## Item 126 (both parts)

The spec's "both parts" are the two flows triage-5 flagged "least sure" (`vi-editor.e2e.ts:288` and `:375`). The third 126 flow (`:315`, Tab) is listed as (c).

### (a) Escape in the large editor over the question sheet (`vi-editor.e2e.ts:288-312`)

- Flow: vi mode on, Note large editor open on question 8b, Escape: editor stays, sheet stays, View stays on Questions.
- Held in pieces only: `CodeEditor.vim.test.tsx:239` (Esc in INSERT is stopped before the page), `LargeEditor.test.tsx:88` (Esc does not close the editor), `PromptBox.test.tsx:261`, `QuestionSheet.test.tsx:432,446` (Esc in the *inline* note box leaves the box). The risk the flow guards is that the sheet's own `onKeyDown` (`design/QuestionSheet.tsx:160-176`) receives a bubbled Escape from the portaled editor. No test opens the large editor inside the sheet.
- Write: a case in `webui/src/design/QuestionSheet.test.tsx` next to `:158` (the `NoteHarness` that already opens the note's large editor): open it, Escape on its textbox, expect the dialog and the sheet still present and focus in the editor, with vi mode on and off. The "View stays Questions" part goes in `design/DesignPage.test.tsx` (the page owns `useDismissLayer`/`InterruptControl` Escape handlers: `InterruptControl.tsx:38`). If the DesignPage case cannot open the editor, that part stays e2e.

### (b) Escape over the start-over popover (`:375-397`)

- Flow: Escape closes the popover and focus returns to its button; with the editor over the popover Escape keeps both; a backdrop press closes only the editor.
- Held: `shell/ConfirmHost.test.tsx:255` (Esc in the large editor leaves the confirm open; Done closes the editor; Esc in the field cancels), `:111` (focus returns to the anchor), `ticket/ActionCard.test.tsx:272` (Start over closes on Escape and drops the reason), `LargeEditor.test.tsx:96` (a wide backdrop press closes the editor).
- Missing: those run with vi mode off; the flow runs vi on (first Escape is eaten by INSERT). And no test presses the editor's backdrop while the confirm is open and checks the confirm survives (the popover's outside-press rule).
- Write: in `webui/src/shell/ConfirmHost.test.tsx` add a case with `viConnection()` (as `:239-245`): open the large editor from the Reason field, Escape (editor and confirm stay), `mouseDown` and `click` the editor backdrop as `LargeEditor.test.tsx:98-99` does, expect the editor gone and the alertdialog present. If jsdom's outside-press does not behave like the browser, that last step stays e2e.

### (c) Tab and Shift-Tab (`:315-372`)

- Held: `PromptBox.test.tsx:216` (Tab inserts no tab character), `:732`. The focus cycle on a mouse and a touch context has no test. Stays.

## Write-first items of the spec, group one

- 91 Removed session draft (`agents-composer.e2e.ts:138-173`): exists. Wiring: `webui/src/App.tsx:25-31` (`pruneDrafts` only on a live snapshot) is tested by `webui/src/App.test.tsx:33` (cached snapshot does not delete, live one does) and `:56` (null list deletes nothing). The deletion of the composer key and image drafts is `webui/src/drafts.test.ts:68,83`. The "new session starts empty" step is true by key (ids are random). Triage named `shell/AppShell.test.tsx`; the hook lives in `App.tsx`.
- 241 Claim cards (`claim-cards.e2e.ts:4-33`): write. Go holds the seed and the parsed round (`testutil/gxfixture/designflows/claimcards_test.go:13`: one round, one question, wrong and not-verified claims inside the card JSON; claim list marks). `design/Composer.test.tsx:868` holds Send answers. No vitest renders "Claim:", "Proof it had:", "The checker found:", "Applied fix:" or "Not verified (information, no answer needed)" (rg finds none). Write in `webui/src/design/QuestionSheet.test.tsx` a card whose body is the text of `testutil/agentfake/claimround.go:21-28`; assert the four lines, the not-verified block inside the first card, and one card button. The last e2e step (chat shows "Q14 ...: Yes") is the answer post, held by `Composer.test.tsx:868`.
- 187 Remove image and limits (`composer-images.e2e.ts:116-135`): write (small). Held: remove of an uploading image deletes the file once the upload ends (`design/ComposerImages.test.tsx:167`); `remove` called from a tile (`:113`); line "N of 10" and "Max 10 images" (`:131`); 11 files accepted 10 and refused the 11th (`imageLimits.test.ts:54`); with 9 in the draft only 1 more (`:64`); Go deletes an unsent file and serves 404 after (`sessionimages_test.go:229`). Missing: removing a *ready* image through the hook calls `deleteSessionImage(id, image)`, and a hook-level add of 11 files to a draft that holds one gives 9 ready and 2 failed tiles labelled "Max 10 images" (the flow's `data-state=failed` count). Write both in `design/ComposerImages.test.tsx` beside `:167`.
- 97 Session model label follows the handoff (`agents-tiers.e2e.ts:70-76`): write (one assertion). The label format is held: `agents/AgentComposer.test.tsx:80`. The server side: `TestChartingHandoffScenario_ContinueRestartsOnWorkerOrFailsOnStaleSlug` (`testutil/gxfixture/designflows/design_test.go:406-428`) checks that the handed-off session is on tier `worker` (`:422`) but not its model. The tier test above it (`:395-402`) compares `s.Model` with `spec.WorkerModel` (`spec/design.go:54`, `claude-sonnet-5-5`, effort `medium` at `:64`). Add the same Model/Effort check at `:422`. Triage named `server/sched`: not needed; this file already runs the scenario.
- 156 second, "Type refuses !x" (`agents-keys.e2e.ts:129-144`): write (small). The screen view's Type uses the attach input route: `server/sessions/webattach/routes.go:50-58` (`ValidatePromptText`). Held: `webattach_test.go:329-345` ("bang prefix" refused, `Refused` only), `prompttext_test.go:9` (reason code incl. hidden characters), `ScreenModal.test.tsx:328` (any refusal shows its message and keeps the text), `keys_test.go:56` (the *keys* route, not the one Type uses). Missing: that this route returns reason `prefix-not-allowed` and message "text may not start with !", and that nothing was written to the session. Tighten the "bang prefix" case in `webattach_test.go` (check `res.Reason`, `res.Message`, then read the screen input as `TestWebAttach_...` at `:322` does for the dialog).
- 149 Command list freshness (`agents-commands.e2e.ts:20-60`): exists. Server cache: `commandlist/cache_test.go:51` (fresh inside 59 s, probe after 61 s), `:74` (custom max age, the flow's 1 s), `:152` (keys do not share), `:122` (failure not cached). Escaped text: `builtins_test.go:103` (`&lt;epic-slug&gt;` becomes `<epic-slug>`), `claude_test.go:105,128`. User-only skill row: `designflows/commandsscenarios_test.go:80` (`deploy-notes`). Page: `webui/src/commands/useCommandList.test.tsx:98` (60 s stale rule), `:128` (cached shown at once), `:139` (old list until the read ends), `:171` (failed refresh keeps the cache).

## Write-first items of the spec, group two

- `waiting` ring tone (`design.e2e.ts:188`): exists. `webui/src/design/DesignPage.test.tsx:133-159`, row "a live session with an Actionable" gives `data-tone=waiting` and no `comet`. The server side of "a round is open sets Actionable" is `server/sessions/prompt/actionable_internal_test.go` and `testutil/gxfixture/designflows/design_test.go:430` TestDesignQuestionWaitScenario_... (`:461`, Grilling flag).
- Footer button order (`design-page.e2e.ts:24-36`): exists. `webui/src/design/Composer.test.tsx:370-380` asserts Add image, Note, Auto, Send in that order; `:430` does it with a round open. Pixel x order equals DOM order unless CSS reorders, which a test of computed style cannot see.
- Retro cancel then Archive (`design.e2e.ts:592-618`): exists. `server/ticketwrite/retrostamp_cancel_test.go:18`: archive refused with `retro-unfinished`, cancel the retro, archive done, epic stamped `evolve_skipped`. `server/archive/retro_test.go:40` covers unfinished retros incl. `draft`. Gap: the cancelled retro in the test is paused, in the flow it is a draft (`testutil/gxfixture/spec/retrolinks.go:90`); `Ops.Cancel` (`server/ticketops/cancel.go:23-78`) treats every non-done status alike, so it is the same path. The page half (Cancel run dialog, "Retro: skipped" disabled) is `ticket/ActionCard.test.tsx` and `epic/EpicPage.test.tsx` "Retro:" cases per triage-2.

## Write-first items of the spec, group four

- `fix-batch` keys in a judge-settings case (flow 236, `ready-epic.e2e.ts:104-117`): write. Rules are held with explicit limits: `tickets/readybatch/group_test.go:20-73` (`Limits{MaxFollowUps: 2}`, `MaxWork: 15_000`). Config: `config/project_overrides_test.go:237` (project overlay), `server/settingsapi/read_test.go:183` (defaults). The wiring `server/judges/ready.go:17-23` (`p.d.FixBatch`) and `server/projects/projects.go:289` (`FixBatchConfig`) is read by no test (rg `FixBatch` in `*_test.go` finds only settingsapi). `server/judges/batch_test.go:68` runs with the defaults. Write: in `server/judges/batch_test.go`, a rig with `Deps.FixBatch` returning `MaxFollowUps: 1`; two related ready results end as two tickets, the second `blocked_by` the first; and a `MaxWorkTokens` case. Add a `server/projects` test that `FixBatchConfig` reads the settings snapshot and a project override.
- "New password signs in" (flow 108, `settings.e2e.ts:126-154`): exists. `server/webauth/web_account_test.go:239`: `attemptLogin` with the new password gets a cookie (`:263-265`); the old one does not (`:260-262`); the other login is signed out (`wantOnlyFirstLeft`, `:259`, `:231-236`); the log has no password (`:270`). UI: `settings/AccountPages.test.tsx:54` (count text), `:81`, `:110` (refusal). Gap: no vitest for the success path (`AccountPages.tsx:254` toast "Password changed." and `leave`, rg "Password changed" in tests finds none). Write one case in `settings/AccountPages.test.tsx` `ChangePasswordPage`.
- Alt numbers send no request (sidebar flow, `sidebar-rows.e2e.ts:91-117`): write (one assertion). `shell/useShortcuts.test.tsx:143` asserts status words stay and no page component re-renders, `:125` numbers show and vanish on keyup and blur, `:161` a text field blocks Alt, `:104` Alt+1 opens the first row, `SidebarKeys.test.tsx:475` a draft row. `SidebarRows.test.tsx:694` (the file triage named) is about menus and does not count requests. The `fetch` mock at `useShortcuts.test.tsx:55-60` is never inspected: capture it and assert no call after `pressUntil(Alt)` and keyup (`:152-157`). Triage named the wrong file.
- Bad-slug Rename refusal (`sidebar-rows.e2e.ts:315-331`): exists. `shell/RenameHost.test.tsx:165` (the "Rename draft" dialog: "Bad Slug" shows `slugProblem` text in an alert, writes nothing, stays open), `:155` (empty slug clears), `:174`; the literal text: `design/draftSlug.test.ts:11` (`"Bad Slug" is not a slug (want lowercase words joined by -)`); server: `server/designs/designs_drafts_test.go:436`. The row's menu items: `workspaces/itemActions.test.tsx:300`. Triage said write in `SidebarRows.test.tsx`; not needed.
- Cancel focused on the Remove confirm (`:371-378`): exists. `shell/ConfirmHost.test.tsx:100` (anchor and modal: Cancel has focus, click leaves `onConfirm` uncalled); `workspaces/itemActions.test.tsx:60-66` renders the real `ConfirmHost` and `:372` asserts the draft Remove asks with "Its prompt and images are deleted." and no delete. Focus is the shared host's rule.
- Design draft page "starts no design" (`phone.e2e.ts:285-299`): write. `design/DraftPage.test.tsx:478` covers Add image and upload, `design/ImageViewer.test.tsx:56,63` the viewer buttons (`type=button`, Close). No test opens a thumbnail on the draft page, closes the viewer and asserts the `open` mock (`:256,277` style, `vi.fn<OpenDesign>`) was not called and the page is still the draft. Write that case in `design/DraftPage.test.tsx`.

## Corrections to earlier notes

- Spec line 87 says no test of the fixture's fake process table exists: it does (`testutil/gxfixture/health_test.go:87`).
- Spec line 87 puts the 5 s update in a Go sampler test: it is the browser's poll (`useHealthReport.ts:6`).
- Spec line 87 says "the epic-merged event": there is no such event; any server event refetches (`refetch.ts:66`).
- Triage-4 rows for the sidebar bad slug and the Alt test name `SidebarRows.test.tsx`; the real homes are `RenameHost.test.tsx:165` and `useShortcuts.test.tsx:143`.
- Triage-5 "nothing covers refresh then a failed read keeping the amount" for 249 tray: covered (`LimitsBlock.test.tsx:366`, `spendlimit_test.go:98`).

## Probe commands

No product command, test or Playwright flow ran. Setup:

```sh
SCRATCH=/private/tmp/claude-501/s/711178381775/scratchpad
REPO=/Users/david/dev/gx/e2e-cleanup-design
for n in 1 2 3 4 5; do
  git -C "$REPO" show research/e2e-cleanup-0$n:docs/research/e2e-cleanup-0$n-triage.md > "$SCRATCH/t$n.md"
done
git -C "$REPO" worktree add -b research/e2e-cleanup-13 "$SCRATCH/wt13" HEAD
```

All other facts came from reading files with `rg` and the Read tool (for example `rg -n "FixBatch" server tickets testutil --glob "*_test.go"`, `rg -n "Password changed" webui/src`, `rg -n "epic-changed" server webui/src`).

## Claim list

All read at commit `594e9b89d`.

1. 228 step 1 is held by `server/devbuild/target_test.go:44-59` (read, message, paths, refused start, idle). Proof: file lines read.
2. `cmd/serverapi/devbuild/devbuild_test.go:88-110` asserts `build --json` refused with reason `target-mismatch`, exit 1. Proof: `:95,:103-108`.
3. `DevBuildOff.test.tsx:57-63` asserts the alert, Build disabled, Restart enabled. Proof: lines read.
4. The Go suite never pins "gx cannot find where make install writes". Proof: `rg "cannot find where"` finds `target.go:65`, `DevBuildOff.test.tsx:23` and the flow only.
5. The fixture web test `webflows/devbuild_test.go:306-313` asserts code and target only. Proof: lines read.
6. The 5 s update is the client poll. Proof: `webui/src/health/useHealthReport.ts:6,38`.
7. The fake process table is already tested in Go through the real server. Proof: `testutil/gxfixture/health_test.go:87-122`, `health.go:35-98`.
8. HealthPopover vitest holds the 5 s poll, footer age and offline values. Proof: `HealthPopover.test.tsx:128,431,463`.
9. 81/82 has no test for 390px geometry or a real server stop. Proof: `rg "opacity|data-stale"` in `Tray.test.tsx` and `HealthPopover.test.tsx` finds only `data-stale` (`:453,460`); no layout assert.
10. 231: View map entries are tested in card, sidebar, epic page, Archive, palette. Proof: lines in the table.
11. 231: `tickets section` write to an event on the open map page is asserted by no Go test I found. Proof: `rg "epic-changed|EpicChanged"` in `server`, `testutil` Go tests: none.
12. 231: no vitest says the Design page has no Images group. Proof: `rg -n "Images"` in `design/DesignPage.test.tsx` returns none.
13. 249 tray, strip, hold facts are held as listed. Proof: lines read in `LimitsBlock.test.tsx`, `LimitsTray.test.tsx`, `SpendStrips.test.tsx`, `verdict.test.tsx`, `spendlimit_test.go`, `spendlimit_refused_test.go`, `warn_test.go`, `override_test.go:195`.
14. 239: server half is `webflows/judgesource_test.go:43-99`; no vitest drives an event refetch of the follow-ups page. Proof: `FollowUpsPage.test.tsx:79` (`onEvent: () => () => {}`), `rg "emit|onEvent"` in `followups/*.test.*` finds only no-op stubs.
15. There is no epic-merged event; refetch is on any event, debounced 500 ms. Proof: `useFetched.ts:104`, `refetch.ts:4,66`.
16. Closing a Waiting follow-up has no Go test. Proof: `personclose_test.go:36-79` uses `liveJudge`.
17. 126 (a): no vitest opens the large editor inside the sheet. Proof: `rg -i "large editor"` in `QuestionSheet.test.tsx` finds `:121-124,158-163` (typing only, no Escape).
18. 126 (b): `ConfirmHost.test.tsx:255-266` runs vi off; no test presses the editor backdrop over the confirm. Proof: lines read; `LargeEditor.test.tsx:96-101` is the editor alone.
19. 91: `App.test.tsx:33-54` plus `drafts.test.ts:67-91`. Proof: lines read.
20. 241: no vitest asserts "Not verified" or "Proof it had". Proof: `rg -i` over `webui/src` returned none.
21. 187: only the uploading-removal and the count/limit helpers are tested, not a ready removal or hook-level 11 files. Proof: `ComposerImages.test.tsx` test list; `rg deleteSessionImage` in tests.
22. 97: the handoff Go test checks tier only. Proof: `design_test.go:422`.
23. 156 second: Type's route validates the bang rule (`webattach/routes.go:54`), the Go test checks only `Refused` (`webattach_test.go:341`). Proof: lines read.
24. 149 is held in Go and vitest halves. Proof: lines in the table.
25. Group two items exist as listed. Proof: `DesignPage.test.tsx:133-159`, `Composer.test.tsx:370-380`, `retrostamp_cancel_test.go:18-50`.
26. `fix-batch` wiring is read by no test. Proof: `rg "FixBatch" server tickets testutil --glob "*_test.go"` finds only `settingsapi/read_test.go:183`.
27. New password signs in is asserted. Proof: `web_account_test.go:263-265`.
28. Alt requests are not counted. Proof: `useShortcuts.test.tsx:55-60` stub, no `toHaveBeenCalled` on it in `:104-198`.
29. Bad-slug Rename and Cancel focus are covered. Proof: `RenameHost.test.tsx:165-172`, `ConfirmHost.test.tsx:100-109`.
30. Draft page "starts no design" is untested. Proof: `rg -n "Open image|viewer|Close"` in `DraftPage.test.tsx` finds only `:183`.
