# e2e-cleanup 03: triage of host-files to pause

Ticket: `gx:e2e-cleanup/03` (research). Scope: the 54 Playwright flows in `webui/e2e/{host-files,initiatives,judge-board,judge-question,judge,jump,limits-failures,limits-timed,login,map,menu,migration,model-switch,modes,nav,newdesign,oneoffs,pause}.e2e.ts`. Every verdict is a proposal that a later ticket proves. No flow was run.

## Summary

- 54 flows. Proposed: 25 KEEP-E2E, 6 TO-VITEST, 12 TO-GO, 7 MERGE-INTO, 4 DELETE-DUPLICATE.
- 29 flows would leave the suite (6 + 12 + 7 + 4). 25 flows stay, and most of those can lose their render steps (marked "Slim it").
- The biggest wins by time: `234. Judge journey: ready, Backlog and restart` (90 s, mostly covered by `server/judges` and `server/sched/judgetest` Go tests), the six pause "recover" flows (each pays a fixture start, most have a Go twin) and the limits and migration flows that never look at the page.
- Two flows never use `page` (`171. Writes wait for the migration`, and most of `161`): they are Go tests in disguise.
- Rules used: `.claude/skills/gx-only-e2es/SKILL.md`. Table layout follows `docs/plans/slim-e2e-suite/triage-1.md`, with the extra columns the ticket asks for.

## Method and sources

- Read all 18 files in full, with their helpers named in the flows (`judgeHelpers`, `limitsKit`, `sidebarKit`, `chordKit`, `agentsKit`, `draftKit`).
- Searched `webui/src/**/*.test.ts(x)` for the same assertion (text, role or test id), and `*_test.go` for the server rule. A coverage claim names the test file and line of its `test(` or `it(` title. Lines come from `rg -n "^\s*(it|test)(\.each)?\("` on the worktree at the base commit.
- Durations: single-flow `gx brief playwright` logs in `~/.local/share/gx/brief/*-playwright.log` (a run with `Running 1 test` and `1 passed (Ns)`). The time is the median of those runs and includes the fixture start. "n/a" means no single-flow run exists in the logs. Some logs still carry old flow titles (for example `238. Judge board`, today `245. Judge board`): they are matched by file and title text, so treat those times as rough. See [Probe commands](#probe-commands).
- Vitest paths below are relative to `webui/src`. Go paths are relative to the repo root.
- "Covered" means the named test asserts the same thing. "Write" means no test found, and a later ticket must write one. "Check" means a test of the right area exists and the later ticket must read it to confirm each assertion.
- No gx tool misbehaved and no two data sources disagreed, so no follow-up was filed.

## Triage table

### host-files.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 204. Hosted files, wide (host-files:19) | KEEP-E2E | Slim it. Covered: hover cards `files/FileHoverCard.test.tsx:68,80,95,103,114`, `FileHoverCardText.test.tsx:50,64`, `FileHoverCardMedia.test.tsx:67,92`; viewer kinds `files/FileViewerPage.test.tsx:54,123,161,178,198`; Markdown links and fragments `files/MarkdownView.test.tsx:47,60,68,75,96`; Mermaid and no-bundle-for-plain-Markdown `files/MermaidView.test.tsx:56,62`; HTML note `files/HtmlView.test.tsx:23`; headers `server/web/webfiles_headers_test.go:12,50,81`; resolve rules `server/web/webfiles_resolve_test.go:106,135,263`; token links `server/webauth/web_files_token_test.go:75,114,226`. Write: `cmd/files/url_test.go` check that `.env` gives `path-not-allowed` (exists in that file area, Check). | 27 s | Needs a real server round trip and a real browser: stable link served with the login cookie, sandboxed frame (opaque origin, 403 on `Origin: null`, other-origin fetch blocked), hosted-link resolve counts per view (one POST per view), the "bare" shape, and `mockcapture/capture.js` on real layout. Cut steps 8 (hover cards), 9 (viewer kinds), 11 (Markdown links) down to one assertion each. |
| 205. Hosted files, phone (host-files:397) | TO-VITEST | Covered: tap opens the sheet, no navigation, Open and Copy link `files/FileLinkSheet.test.tsx:56`; Copy link text `:84`; Escape and tap outside `:101`; missing file `:119`; coarse pointer `files/FileHoverCard.test.tsx:123,137`; Mermaid sheet preview `files/FileHoverCardMedia.test.tsx:67`. Write: nothing, except an `Open` link `href` assertion in `FileLinkSheet.test.tsx:56` if it is not there (Check). | n/a | The only browser fact is the `(hover: none)` media query, which the vitest files already fake. The toast-cover workarounds in the flow show it fights the browser. |

### initiatives.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 210. Initiatives journey (initiatives:52) | KEEP-E2E | Slim it. Covered: list rows `initiatives/InitiativesPage.test.tsx:86`; page sections, Stopped, Finished `initiatives/InitiativePage.test.tsx:134,148,348,367`; Start session and swap to Open session `:401,409,435,495`; the Epics menu item `shell/SidebarFooter.test.tsx:141`. Write: the "page agrees with `gx server initiative --json`" check has no lower test (Go: add to `testutil/gxfixture/webflows/initiative_test.go`, Write). | 32 s | A journey across pages (Epics menu, list, page, back) with a real Start session round trip, a real stop that brings the button back, and the CLI and page reading one payload. Drop the Finished and Stopped pages (vitest covers them) and keep one page check. |
| 251. Slices on the wire and the web (initiatives:145) | KEEP-E2E | Slim it. Covered: Slice links `initiatives/InitiativePage.test.tsx:547,573,592`; Slice line `epic/EpicPage.test.tsx:348` (and `:373` for none); archived Slices `archive/ArchiveDetail.test.tsx:137`; picker `epic/blockers.test.ts:55`; map buttons `map/MapPage.test.tsx:290,296`. Write (TO-GO half): the wire assertions on `server epics detail`, `server epics --json` and `slice_of` have no Go test: new `server/epics/slices_wire_test.go` (Write). | 26 s | Keeps the live part: a ticket of the second Slice changes the open Design page with no reload (SSE), a queue removal flips a row, and `scrollWidth` at 1440 and 390 px (real layout) over the six-Slice Design. The CLI JSON and the render checks move out. |
| 211. Initiative on the Epics page (initiatives:343) | TO-VITEST | Covered: the Milestone line on cards `epics/EpicCard.test.tsx` (Milestone text), `epic/EpicPage.test.tsx` and `design/DesignPage.test.tsx` headers; the Initiative page `initiatives/InitiativePage.test.tsx:134,148`. The back-link `href`s are asserted by `EpicCard.test.tsx` (Check). Write: nothing. | n/a | Render of one line and links. The 780-880 px column check repeats 210. The page-vs-CLI check repeats 210. |
| 253. Retro step and archived pages of a split Design (initiatives:394) | TO-VITEST | Covered: Progress Retro row per Slice `design/DesignPage.test.tsx:548`; archived split Design Retro and Open buttons `archive/ArchiveDetail.test.tsx:137`; Slice line `epic/EpicPage.test.tsx:348`. Write: a case in `DesignPage.test.tsx:548` where a Retro ticket moves from "needs you" to "skipped" and the step turns done (the flow's live part, a re-render from new detail). | 22 s | Render states of existing components; the one server fact (cancel then archive) is a detail refetch. |

### judge-board.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 245. Judge board: page and Ready epic button (judge-board:19) | MERGE-INTO 245. Judge board: sidebar, Epics and One-offs | Covered: groups, counts, header `followups/FollowUpsPage.test.tsx:115,150,172,225,231`; Show 50 more `:258`; project filter `:276`; Ready epic `followups/FollowUpsReady.test.tsx:114,122,135,145,151`; phone list/detail `:84,92,105`; server grouping `server/followuplist/followuplist_test.go` (Check). Keep as steps: `fixture.addReadyEpic` raising the total live, and the `addResults(60)` cap. | 22 s | Same `judge` / `board` shape as the next flow. Two real server facts remain (live total, the 50-row page cap); everything else is a prop render. |
| 245. Judge board: sidebar, Epics and One-offs (judge-board:116) | KEEP-E2E | Slim it. Covered: sidebar footer badge `shell/SidebarFooter.test.tsx:260,293`; judge rows `shell/SidebarRows.test.tsx` (Check for 46 px frame and no row menu); One-offs list `oneoffs/OneOffsPage.test.tsx:117`. Write: nothing new. | 18 s | A journey across four pages from one store (sidebar row, Follow-ups, Epics card, One-offs), a real 46 px frame, and live updates from the CLI (`agents fix`, `tickets close`) that change the sidebar and the Epics card count. |
| 245. Judge board: empty page (judge-board:196) | DELETE-DUPLICATE | `followups/FollowUpsPage.test.tsx:291` (empty page text), `followups/FollowUpsReady.test.tsx:145` (no Ready button). | n/a | A static empty state, plus a server start for it. |

### judge-question.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 235. Judge question and failure: questions (judge-question:54) | KEEP-E2E | Slim it. Covered: answer, note, refusal `followups/FollowUpsPage.test.tsx:172,349,370,387,404`; answer rules `server/judges/answer_test.go`; stale-cite check `server/judges/checks_test.go` (Check). Write: nothing. | 32 s | Only flow with the fake judge asking, the grouped "A Judge asks" notice (two chat posts), the answer starting a new judge and the follow-up published through SSE. Go tests cannot see the chat posts and the page together. |
| 235. Judge question and failure: failures and person actions (judge-question:166) | MERGE-INTO 235. Judge question and failure: questions | Covered: close dialog and Duplicate needs a kept ticket `ticket/CloseFollowUp.test.tsx`, `ticket/keptTickets.test.ts`; Retry `followups/FollowUpsPage.test.tsx:422`; Reopen `:448,460,484`; server: `server/judges/personclose_test.go`, `failure_test.go`, `takeover_test.go:235` (claim then release starts a judge), `server/sched/judgetest/judge_cancel_test.go`, `judge_retry_test.go`. Write: nothing. | 36 s | Same `judge` / `run` scenario and the same config as the questions flow, so it joins as extra steps and saves one start. Keep only the steps that cross CLI, server and page (close from the page, claim and release by file edit, Cancel run from the judge page, Retry with the hook removed, Reopen with a note). |

### judge.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 234. Judge journey: ready, Backlog and restart (judge:25) | KEEP-E2E | Slim it. Covered in Go: Ready ticket and parts `server/judges/ready_test.go`, `readyaction_test.go`, `batch_test.go`; Backlog `backlog_test.go`; restart `server/sched/judgetest/judge_restart_test.go:86,127,177`. Write: nothing. | 90 s | Keeps the one real journey: a filed follow-up gets a fake judge, the result shows with no reload, a server kill and start does not duplicate a held judge, and a reload shows the closed result. Drop the `side`, `notes` and two-part checks (Go covers them). The slowest flow of the 18 files. |
| 234. Judge journey: closes (judge:132) | TO-GO | Covered: close reasons and "Seen again" notes `server/judges/close_test.go`, `close_unbuilt_test.go`; archived reasons `server/judges/personclose_test.go`; pace hold `server/judgepace/judgepace_test.go`, `server/sched/judge_pacelist_test.go`, `server/sched/judgetest/judge_pace_test.go`, `judge_skippace_test.go`. Write: a Go case for "raising the hourly limit in Settings starts the held judge" in `server/sched/judgetest/judge_pace_test.go` (Check, may exist). UI text "waits for the hourly limit": `followups/FollowUpsPage.test.tsx:143` pattern (Write one case). | 14 s | Every assertion is a server rule or a row text. |

### jump.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 22. Back link count, then the phone layout (jump:5) | KEEP-E2E | Slim it. Covered: palette keys, rows, order `shell/CommandPalette.test.tsx:157,171,353,460,473`; Jump menu and drafts `shell/JumpPalette.test.tsx:176,219,242,253,265,287,416`; draft row menus `shell/JumpPalette.test.tsx:253`; footer badge `shell/SidebarFooter.test.tsx:97,293`; chat-draft menu `shell/JumpPalette.test.tsx:491`. Write: nothing. | 41 s | Keeps what needs a browser or the server: the "Epics · 9 need you" count on four pages and its live drop to 8 with no reload, the phone layout (palette full screen at 375 px, one-column grid, the time label on one line, sidebar at left edge, 44 px buttons), and Show diff in the palette equal to the page menu over the `worktree-diff` and `epic-diff` scenarios. Takes the Design phone flow (modes) as a step. |

### limits-failures.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 242. Refresh failures (limits-failures:62) | KEEP-E2E | Slim it. Covered: failed row tone and button `usage/LimitsBlock.test.tsx:90`; no title row without a window `:103`; no Codex data `:285`; refresh posts one reading `usage/LimitsTray.test.tsx:156`; server `server/limits/limitsrefresh_internal_test.go`. Write: a Go test that `usage refresh` exits 1 when both fail (`cmd/usage`, Write). | 29 s | A reading that hangs into its timeout and a logged-out reading need the real fake readers and the real read events. Keep the `fail-claude` part plus the 280 px fit check (takes `180. narrow menu fits` as a step). Move the `no-codex` and `no-number` starts to LimitsBlock vitest and a CLI Go test. |
| 243. Reading windows (limits-failures:126) | TO-GO | Covered: render of past-reset, one window, waiting `usage/LimitsBlock.test.tsx:152,168`; store applies a timed reading `server/limits/limitsstore_internal_test.go:19` (Check it covers "a weekly-only reading drops the 5h row"). | 32 s | The server rule is that a new reading replaces the windows. The round trip adds nothing a store test lacks. |

### limits-timed.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 240. Refresh now (limits-timed:28) | KEEP-E2E | Covered: refresh button posts one reading `usage/LimitsTray.test.tsx:156`; read-started and read-ended events `:137`; states `usage/LimitsBlock.test.tsx:51,65,82`; server `server/limits/limitsrefresh_internal_test.go`. Slim: drop the `high` shape start. | 28 s | The only flow that clicks Refresh and watches the real fake reader answer through the read events. |
| 241. Two tabs (limits-timed:58) | MERGE-INTO 240. Refresh now | Same shape (`fresh`). | 21 s | A second page in the same context as one more step: saves one fixture start. |

### login.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 102. Login (+103 rate limit, +104 certificate help) (login:17) | KEEP-E2E | Slim it. Covered: login form, wrong code, rate-limit text and disabled button `auth/LoginPage.test.tsx:50,59,83,156,178`; 401 back to login keeping the hash `auth/AuthGate.test.tsx:67,129,149`; limiter `server/webauth/webauth_store_test.go:551`; login refusals `server/webauth/web_login_test.go:185`. Write: nothing. | 38 s | Real cookies, a real service worker (signed-out reload shows the sign-in, a 401 signs out), the profile and certificate downloads with content types, and the printed fingerprint. Drop the rate-limit steps and the second browser context (Go and LoginPage vitest cover them). |

### map.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 231. Map page (map:14) | KEEP-E2E | Covered by vitest: menus `map/MapPage.test.tsx:146,156,185`; buttons `:290,296,302`; thumbnails and viewer `:339,351`; ticket links `:360,366`; live event `:374`; archived `:408,416`. Write: nothing. | 9 s | Least sure. Kept as a cheap journey across seven routes (card menu, sidebar menu, epic page, map, ticket, archive) with real image loading (`naturalWidth`) and the 390 px column check. If the person wants the suite smaller, this is the next candidate for TO-VITEST. |

### menu.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 117. a statusline report is ignored by the open menu (menu:42) | TO-GO | Covered: a report publishes no event `server/limits/limitsevents_test.go:43`; tray bar tone and percent `usage/LimitsTray.test.tsx:64,115`; statusline output `cmd/claude/claude_statusline_report_test.go`, `claude_statusline_usage_test.go` (Check that "output with a server equals output without one" is asserted; if not, add it). | 20 s | A server rule (no event) and a CLI output check. |
| 120. amount rises while the popover is open (menu:82) | TO-VITEST | Write: a fake-timer case in `usage/LimitsTray.test.tsx` (popover open, 60 s tick refetches, amount changes). Write (Go): a ledger test that an appended transcript line raises `Today` (`server/stats`, `server/budget`, Check). | n/a | The e2e glues a Go ledger rule to a 60 s React interval. Each half has a cheap home. |
| 180. narrow menu fits (menu:114) | MERGE-INTO 242. Refresh failures | The 242 flow already shows Claude and Codex rows and checks the panel inside a 280 px viewport. | 21 s | Same fact (the widest menu stays inside the viewport). Add the 320 px `scrollWidth` check as a step there. |

### migration.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 169. Migrating state holds scheduling (migration:64) | KEEP-E2E | Covered: handshake and snapshot say migrating `server/projects/migrate_test.go:178,300`; scheduler waits `server/lifecycle/migrate_gate_test.go:66`; start-up steps wait `server/projects/migrate_test.go:233`; queue adds show `migrate_gate_test.go:22`. Check: the plain "Migrating tickets: ..." line has a vitest (not found; Write one). | 16 s | The only flow that runs the real server with the fake agents while a migration is held: a manual agent runs, nothing is claimed, and the release lets the claim, recovery and merge start. The page line is one assertion. |
| 171. Writes wait for the migration (migration:148) | TO-GO | Covered: agent-output and land writes wait `server/projects/migrate_write_test.go:51,89`; the CLI notice `waiting for the migration of` `cmd/tickets/tickets_add_test.go`, `cmd/cmdtest/cmdtest_test.go`. Write: a test for `answer`, `ask`, `epic set`, `move`, `epic add` during a hold (one table test over the five verbs, in `server/projects` or `cmd/tickets` with the real `gx` binary). | n/a | The flow never touches `page`. It is a CLI-vs-server test and belongs under Go. |
| 173. Failed start and Migration block (migration:230) | KEEP-E2E | Slim it. Covered: Retry record `server/projects/migrate_retry_test.go:31,81`; the strip text and buttons `restart/FailedMigrationStrip.test.tsx`; CLI migrate `cmd/ticketsmigrate/tickets_migrate_failure_test.go`. | 27 s | Real restart with an injected failing step: the strip shows and disappears, Retry migration clears the block with the same server pid, and the Fix agent dialog opens a session. Drop the `175 by hand` and `177 stale record` steps (Go has them). |
| 161. Server migrates on start (migration:302) | TO-GO | Covered: pending steps run and are recorded `server/projects/migrate_test.go:129`; backfill `:70`; unknown names warn once `:391`. Write: a second start runs no step, an added step runs on every project, a new project with no list runs alone, a failing step is left out of the list, skip notes reach the log (one Go test each in `server/projects/migrate_test.go`, using the existing restart helper). | 17 s | Store files and server log only; the page is asserted once (a strip), and 173 already shows the strip. |

### model-switch.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 205. Model switch (model-switch:61) | KEEP-E2E | Slim it. Covered: picker order, families, current and outdated tags `shell/ModelPickerHost.test.tsx:143,154,170,184`; effort `:196,203,237,257,265`; keys `:277,290`; busy and exited `:437,450`; token cost note `:313,320`; footer lines `design/FooterLine.test.tsx`; fake agents `testutil/agentfake/tuiclaude/modelfake_test.go`, `testutil/agentfake/codex/modelfake_test.go`. Write: a Go test for stale-state-token refusal of `/v1/sessions/switch` (Check `server/web/web_test.go`, `cmd/server_parity_test.go`). | 23 s | Keeps what needs the relaunch of a fake agent: the new launch carries the model and effort, a failed launch and `model_not_found` roll back and say so, a design session's switch stops the auto-advance countdown, and a refused switch leaves it. Drop the first 100 lines of picker render checks (480 lines, one test). |

### modes.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| Epic page gets the wide layout and a popover jump menu (and 62. Card columns) (modes:13) | KEEP-E2E | Covered: nothing for the geometry (jsdom has no layout). Jump menu is a popover not a sheet `shell/JumpPalette.test.tsx:386,403` (class only). | n/a | Real layout at 760 and 1280 px: ring size 56, stats above the button, meta right of the title, 40 px menu clearance, every title in one column, long title wraps. Needs a real engine. |
| Design page gets the phone layout (modes:112) | MERGE-INTO 22. Back link count, then the phone layout | `shell/JumpPalette.test.tsx:403` covers the class; the 390 px box is real layout. | n/a | Same phone layout steps and the same Cmd+K sheet check, already a step in flow 22 (at 375 px, with a Design page `design-live`). |

### nav.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| Nav keys (nav:95) | KEEP-E2E | Covered: chord box and keys `shell/ChordHost.test.tsx:78,113,135`; sidebar keys `shell/SidebarKeys.test.tsx:139,169,187,363`. Write: nothing; the step order over a live sidebar is not covered below. | 13 s | Real keyboard through the sidebar order, focus, hidden sidebar, scroll into view at 420 px height, and the held section skip. |
| Nav current row (nav:261) | MERGE-INTO Nav keys | Same `workspaces` scenario. | n/a | A second flow with the same server and the same helpers (`step`, `noStep`, `rowOrder`). Extra steps save one fixture start. |
| Nav buttons (nav:344) | KEEP-E2E | Covered: history flags `shell/useHistoryState.test.tsx:11,19,27`; the Back and Forward chords `shell/chords.test.ts:275,283,293`. Write: nothing. | n/a | Real session history (`navigation.canGoBack`), `Meta+[` left alone, real WebKit and a touch context. No lower layer has these. |

### newdesign.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 26. New Design form (newdesign:23) | KEEP-E2E | Slim it a lot. Covered: page, fields, blocked Start `design/DraftPage.test.tsx:174,229,247,264`; typing saves `:285`; slug, project `:299,319,332`; conflict banner and Load theirs and Keep mine `:524,536,559`; images `:478,489,499`; Remove `:570,639`; lease and remove-if-empty `:695,716-745`; gone draft `:763,789`; history `:845-896`; `design/DraftImages.test.tsx`, `design/DraftFooter.test.tsx`. | n/a | Keeps the server and two-context facts: the lease sweep leaves an open empty draft alone, `Start` moves image files into the store, writes `kind: map` and `design_step: chart`, launches `/gx-design <epic>` with no image paths in the prompt, and a removed draft deletes its folder. About 400 lines of form checks leave. |
| 94. New Design launches at the strongest tier (newdesign:420) | TO-GO | Write: a launch test for a new Design (flags `--model opus --effort max`) in `server/sched/launchtest` or beside `server/startdesignwire.go`. `design/newDesign.test.ts` (Check) covers only the client. | n/a | A server rule about launch flags. |
| 27. Design a not-started Design (newdesign:431) | MERGE-INTO 26. New Design form | Check: `epics/EpicsPage.test.tsx` (Design button on a Ready card). | n/a | One click and two asserts (URL, `agents list`), the same Start-then-session check as 26. Add it as a final step on the same server if the `ready` scenario has a not-started Design card; if not, add the seed to it. |

### oneoffs.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 230. One-offs page journey (oneoffs:8) | KEEP-E2E | Slim it a lot. Covered: rows, statuses, durations `oneoffs/OneOffsPage.test.tsx:117,131,143,153,174`; header total `:185`; Show 50 more `:197`; live event `:211`; reload `:226`; URL filters `:260,282,310,344`; Clear filters `:355`; empty `:253`; server query `server/oneofflist/query_test.go`, `oneofflist_test.go:63`. | 17 s | Least sure. Kept for the aging sweep, a new one-off arriving through SSE with the loaded rows staying, search reaching an aged-out one-off's Result and opening its read-only ticket page, `back` keeping the search, and the 390 px no-sideways-scroll. The status and filter checks move out. |

### pause.e2e.ts

| flow | verdict | replacement status | time | reason |
|---|---|---|---|---|
| 3. every pause reason recovers (pause:29) | KEEP-E2E | Slim it. Covered: card, buttons and tooltips `ticket/ActionCard.test.tsx:92,143,162,233,251,321`; answer page redirect for a gx question `ticket/AnswerPage.test.tsx:406`; permission card `ticket/PermissionCard.test.tsx`. Write: nothing. | 23 s | One server runs seven paused tickets and the Approve worker. Real facts: `position: sticky` card, popover anchored on the footer button or the menu, clipboard, a real Allow once through a fake agent, and the herdr-leftover Retry (runner `pty`). |
| a hung relaunch recovers (pause:280) | TO-GO | Covered: `server/sched/launchtest/hung_pane_test.go`, `hung_nudge_test.go` (pause text "pane stopped taking keys"). UI half: `ticket/ActionCard.test.tsx:143,162`. Write: nothing, if the hung-pane test asserts Retry lifts the pause (Check). | n/a | Fake-agent behaviour and a pause rule. |
| a verify finish with an unchecked story pauses (pause:298) | TO-GO | Covered: `server/sched/launchtest/finish_block_test.go`, `ralphloop/finish_block_test.go`. Write: the "Retry restarts the count and pauses again" case (Check). | n/a | A scheduler rule. |
| a live task recovers (pause:317) | KEEP-E2E | Write: no Go test names "Background task still running". UI: `ticket/ActionCard.test.tsx:573,596`. | n/a | A real live Claude background task with the gate: Keep waiting lifts the pause, the short hold cap pauses it again, Retry ends it. Needs the fixture's fake agent and a real process. |
| a live task with a dirty worktree recovers (pause:337) | TO-GO | Check `recovery/catalog_test.go`, `recovery/trigger_test.go` and `tickets/schema/pause_verbs_test.go` for the button set per case. Write: a catalog case "dirty worktree, task exits, buttons drop to Retry and Start over". | n/a | The buttons come from a server rule over three inputs (task alive, dirty, harness). |
| a Codex task recovers (pause:355) | TO-GO | Same files as above. UI: `ticket/ActionCard.test.tsx:251,272` (Start over asks for a reason). Write: a catalog case "Codex task: no Stop task". | n/a | Same rule table. The discard text is a render. |
| a classifier outage recovers (pause:375) | TO-GO | Covered: pause text `tickets/schema/pause_verbs_test.go`. Write: "Retry prompts the live agent, and a late finish ends the ticket" in `server/sched/launchtest` (Write). | n/a | A server rule. |
| an unreachable holder recovers (pause:390) | DELETE-DUPLICATE | `3. every pause reason recovers` step `paused-epic/07` asserts "Run failed" with Retry and Start over; `ticket/ActionCard.test.tsx:143`. Caveat: nothing asserts that an unreachable holder fails the run: add a case in `server/sched/launchtest` (Write) or drop the scenario. | n/a | The flow asserts only the button list. |
| a process storm recovers (pause:399) | KEEP-E2E | Write: no Go test names "Too many processes". | n/a | The real watchdog reads the process table (needs the cgo build on macOS) and kills the tree. Slow and not coverable below the fixture. |
| Unknown skill (pause:419) | TO-GO | Write: no test names "does not know the skill". Add `server/sched/launchtest/unknown_skill_test.go` using the fake-pane harness of `hung_pane_test.go`. | n/a | A launch rule: refresh once, then pause with the text; Retry refreshes again. |
| 147 a model-mismatch pause resumes on the worker tier (pause:436) | DELETE-DUPLICATE | `ticket/ActionCard.test.tsx:204,227` (both models and Resume on worker posts `tier=worker`); `ticket/AnswerPage.test.tsx:406` (answer page says answered on the ticket page); `tickets/schema/pause_verbs_test.go` ("Wrong model"). | n/a | Same assertions. |
| 213 a long title clamps in a static card and a One-off's Cancel ends the run (pause:462) | TO-VITEST | Covered: compact card and emphasis `ticket/ActionCard.test.tsx:456,470,502`; One-off Cancel run `:644,670,704`; earlier rounds `:418`. Drop the 390 px bounding-box check, or keep it as a step in `214`. | n/a | Render and button wiring. The Cancel round trip is a ticket status write (`server/ticketwrite`). |
| 214 a long question is answered on its own page (pause:546) | KEEP-E2E | Slim it. Covered: history entries `ticket/AnswerPage.test.tsx:109,121,128,148`; note kept `:214,237`; replaced question `:252`; keyboard on phone `:466,485`; Answer sent card `ticket/ActionCard.test.tsx:403,418`. Write: nothing. | n/a | Least sure. Real browser facts left: the footer stays put while the scroller scrolls, `page.goBack` and `goForward` over the real history, a reload clears the note, a deep link send replaces the entry. Cannot join 215 (both use tickets 01 and 02 in `long-question`). |
| 215 a stale or refused send keeps the answer (pause:727) | KEEP-E2E | Slim it. Covered: banners `ticket/AnswerPage.test.tsx:282,297,324,362,374,385,437`; refusal text `ticket/AnswerForm.test.tsx`; permission card `ticket/PermissionCard.test.tsx`, `server/sessions/askflows/permission_card_test.go`. | 29 s | Keeps the three server round trips: a CLI answer reaches the open answer page over SSE, a blocked fake agent refuses the send until Approve is pressed from the agent chat, and a prompt gx cannot approve offers only the screen. Cut the phone-back-link and "answered and missing" steps. |
| 55 Fix it with an agent: copy, start, and refuse a second agent (pause:952) | TO-VITEST | Covered: second agent refused `server/sessions/fixagent/fixagent_test.go` ("already fixing"); login blocks `epic/FixAgentDialog.test.tsx:69,80,91`. Write: cases in `epic/FixAgentDialog.test.tsx` for the prompt text, Copy then Copied, Start navigates to the new agent, a refusal shows in the alert. The session dir equals the trunk checkout: add to `fixagent_test.go` (Check). | n/a | Dialog behaviour plus a server rule that already has a Go test. |
| 116 Retry on a question menu (pause:988) | KEEP-E2E | Check: no test found for "agent left on a menu pauses as stuck after the dwell". | n/a | Least sure. Needs the fake agent blocked on a menu and the real 15 s dwell watcher. A Go test in `server/sched` is the better home if the fake pane can hold a menu. |
| 56 Fix it with an agent, remote control (pause:1005) | DELETE-DUPLICATE | Same Start step as 55. | n/a | It only asserts that the new agent's page opens. The setting itself is never read back. Add a Go case to `fixagent_test.go` for `agents.fix-agent-remote-control` (Write). |

## Totals

| verdict | flows |
|---|---|
| KEEP-E2E | 25 |
| TO-VITEST | 6 |
| TO-GO | 12 |
| MERGE-INTO | 7 |
| DELETE-DUPLICATE | 4 |
| all | 54 |

- KEEP-E2E (25): `204` hosted wide, `210`, `251`, `245` sidebar, `235` questions, `234` ready/Backlog/restart, `22`, `242`, `240`, `102`, `231`, `169`, `173`, `205` model switch, modes epic page, Nav keys, Nav buttons, `26`, `230`, pause `3`, pause live task, pause process storm, `214`, `215`, `116`.
- TO-VITEST (6): `205` hosted phone, `211`, `253`, `120`, `213`, `55`.
- TO-GO (12): `234` closes, `243`, `117`, `171`, `161`, `94`, pause hung relaunch, verify unchecked, live task dirty, Codex task, classifier outage, Unknown skill.
- MERGE-INTO (7): `245` page into `245` sidebar, `235` failures into `235` questions, `241` into `240`, `180` into `242`, modes Design phone into `22`, Nav current row into Nav keys, `27` into `26`.
- DELETE-DUPLICATE (4): `245` empty, pause unreachable holder, `147` model mismatch, `56`.
- Kept flows: 25. Those marked "Slim it" lose their render steps, so the suite also gets shorter inside the flows that stay.
- New or extended tests a later ticket must write: vitest `usage/LimitsTray.test.tsx` (60 s refetch), `epic/FixAgentDialog.test.tsx` (Copy, Start, refusal), a Migrating line test, `design/DesignPage.test.tsx` (Retro live change); Go: Slice wire (`server/epics`), `usage refresh` exit code, migration table tests (`server/projects`), design launch flags, unknown-skill launch, classifier late finish, recovery catalog cases (dirty, Codex), fix-agent remote-control flag, judge pace raise.

## Least-sure KEEP-E2E verdicts

1. `231. Map page` (map:14, 9 s). Vitest in `map/MapPage.test.tsx` covers nearly every assertion. It stays only for the cross-route journey, real image loading and the 390 px column. It is cheap, so a later ticket may reasonably turn it into TO-VITEST.
2. `214 a long question is answered on its own page` (pause:546). Almost every step has an `AnswerPage.test.tsx` twin. The kept value is real history and the sticky footer geometry, which jsdom cannot show. Check whether that is worth a server start.
3. `230. One-offs page journey` (oneoffs:8, 17 s). Covered by `OneOffsPage.test.tsx` and the Go list tests. The aging sweep, SSE arrival and 390 px layout are the only unique facts.
4. `116 Retry on a question menu` (pause:988). Kept because no lower test names the case. It may belong in `server/sched` with the fake pane, which would make it TO-GO.
5. `245. Judge board: sidebar, Epics and One-offs` (judge-board:116, 18 s). Most rows have vitest twins (`SidebarRows`, `SidebarFooter`, `OneOffsPage`). Kept for the 46 px frame, the colour compare against the amber badge and the two live CLI changes.

## Proposed Go and vitest work

- A later ticket per group is simplest: (a) judge, (b) migration, (c) pause recovery table, (d) limits and menu, (e) files, (f) merges and deletes.
- Order by saving: `234` ready/Backlog/restart slimming (90 s), the pause TO-GO group (six flows, six fixture starts), migration `171` and `161` (no browser), then the merges (seven fixture starts).
- Update `webui/e2e/CATALOG.md` and lower `maxFlows` in `playwrightguard` in the same ticket that removes a flow, as `gx-only-e2es` says.

## Probe commands

No live probe was run. Only reading, `rg`, `fd`, and one analysis script over local logs ran. Setup and commands, in order.

```sh
# Variables
WT=/private/tmp/claude-501/s/756003213539/scratchpad/wt-03   # worktree of this branch
BRIEF=$HOME/.local/share/gx/brief                           # gx brief logs
SCRATCH=/private/tmp/claude-501/s/756003213539/scratchpad    # holds dur.py

# Worktree used for the research
git -C /Users/david/dev/gx/e2e-cleanup-design worktree add -b research/e2e-cleanup-03 "$WT" HEAD

# The flows in scope (54 lines)
rg -n "^\s*test\(" "$WT/webui/e2e" --glob '{host-files,initiatives,judge-board,judge-question,judge,jump,limits-failures,limits-timed,login,map,menu,migration,model-switch,modes,nav,newdesign,oneoffs,pause}.e2e.ts'

# Existing vitest titles with their line numbers (example for one folder)
rg -n --no-heading "^\s*(it|test)(\.each)?\(" "$WT/webui/src/files"

# Existing Go tests (examples)
rg -n "^func Test" "$WT/server/sched/judgetest" "$WT/server/projects/migrate_test.go" "$WT/server/web/webfiles_resolve_test.go"
rg -l -F "waiting for the migration of" --glob '*_test.go' "$WT"

# Durations from single-flow brief runs
BRIEF="$BRIEF" python3 -I "$SCRATCH/dur.py"
```

`dur.py` in full:

```python
import glob, os, re, sys, statistics
d = os.environ["BRIEF"]
res = {}
for f in glob.glob(d + "/*-playwright.log"):
    t = open(f, errors="replace").read()
    m = re.search(r"Running (\d+) tests? using", t)
    if not m or m.group(1) != "1":
        continue
    p = re.search(r"\[1/1\] \[chromium\] › e2e/(\S+?):\d+:\d+ › (.*)", t)
    s = re.search(r"\n\s+1 passed \(([0-9.]+)(m|s)\)", t)
    if not p or not s:
        continue
    sec = float(s.group(1)) * (60 if s.group(2) == "m" else 1)
    res.setdefault((p.group(1), p.group(2).strip()), []).append(sec)
for (f, n), v in sorted(res.items()):
    print(f"{f}\t{n}\t{statistics.median(v):.0f}s\tn={len(v)}")
```
