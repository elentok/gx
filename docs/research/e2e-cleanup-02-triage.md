# e2e cleanup 02: triage of context-window, design-page, design, dev-build, dev-mode, diff-page, dirty-trunk, disk, draft-history, epics, health

Ticket: `gx:e2e-cleanup/02` (Triage context to health). Repo state: branch `e2e-cleanup-design` at `d8a82a716`.
Scope: the 42 flows (`^\s*test\(`) in 11 files under `webui/e2e`. Every verdict is a proposal that a later ticket proves.
Vitest paths are relative to `webui/src`. Go paths are repo-relative. A line number after a test file is the
`test(`/`it(` line of the existing test. Verdict rules: `.claude/skills/gx-only-e2es/SKILL.md`. Table format:
`docs/plans/slim-e2e-suite/triage-1.md`.

## Method and sources

- Read all 11 flow files in full, their helpers' call sites, and the `webui/src` components they drive.
- Searched the vitest tree and the Go server packages for tests that already assert the same thing. Each "covered by"
  below names a test I opened or listed with `rg`. I ran no Playwright flow, no `gx check` and no test.
- Durations: the `~/.local/share/gx/brief/*-playwright.log` files hold no per-flow time. Only a single-flow run prints
  `1 passed (N s)`, and that is the wall time of the whole run (fixture start, Chromium, flow), so it moves with load.
  The table gives the min to max over the single-flow runs found. A dash means no single-flow run in the logs.
- A flow is judged by what it needs: a real server round trip (SSE, restart, real processes, the fixture's fake agents,
  real git), real browser layout, or a journey across pages. Render checks, single-control behavior and server rules go
  to vitest or Go.

## Totals

| verdict | flows |
|---|---|
| KEEP-E2E | 25 |
| TO-VITEST | 8 |
| TO-GO | 3 |
| MERGE-INTO | 5 |
| DELETE-DUPLICATE | 1 |
| total | 42 |

Effect if all proposals hold: 42 flows become 25 (17 fewer flows, so 17 fewer Chromium and fixture starts). Eight of
the 25 keep flows also shed steps (see "Steps to peel").

## Triage table

Columns: row, flow (number and title), file:line, verdict, replacement status, duration (wall, single-flow run), reason.

| # | flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|---|
| 1 | 202. Context badge (stories 1 to 28) | context-window.e2e.ts:35 | KEEP-E2E | Tones, popover text, ring fill, no-ceiling: covered (design/FooterLine.test.tsx:62,74,85,189,200,211). `context_tokens` per harness: covered (server/sessions/infoflows/sessioninfo_test.go, testutil/gxfixture/webflows/contextwindow_test.go). Must stay in e2e: badge grows with no reload after a transcript line (SSE), Queue agent fresh visit, Design page after stop, Note placement and dark-scheme contrast. | 11.9 to 27.4 s | Server round trip (transcript growth over SSE with the fake agents) plus real layout (Note box). Slim: drop the tone loop and the popover text asserts. |
| 2 | 72. Design actions menu: two live sessions | design-page.e2e.ts:14 | TO-VITEST | Covered: menu lists Live sessions only with 2 or more, switches and stops (design/SessionControls.test.tsx:322,395,430,284,299); no Model row, Tier and Effort (design/DesignPage.test.tsx:36,67); ring then ⋯ order (DesignPage.test.tsx:177); no Triage label (DesignPage.test.tsx:36 and SessionControls.test.tsx:334). Must write: footer buttons in DOM order Add image, Note, Auto, Send (design/Composer.test.tsx, new case; check first). | - | Control behavior and menu content. The px asserts (36px trigger, 12px padding, 9999px radius, hover fill, box-shadow ring) are style snapshots of a token, not behavior: drop them. |
| 3 | 72b. Design menu before Start (and retro step of a done Design) | design-page.e2e.ts:165 | TO-VITEST | Covered: menu items and order (design/DesignPage.test.tsx:86, actions/registry.test.ts, SessionControls.test.tsx:334); Retro step rows, links and 100% ring (DesignPage.test.tsx:548,590,659,736); phone sheet follows a Retro change with no reload (DesignPage.test.tsx:695,754). Nothing to write. | 9.7 to 32.4 s | Render of props. The second `start("retro-links")` costs a whole extra fixture for a component render. |
| 4 | 128. Copy ID (Design) | design-page.e2e.ts:225 | DELETE-DUPLICATE | design/DesignPage.test.tsx:95 ("Copy ID copies the address, with no session"). | - | Same assertion; the clipboard write is the browser API the vitest test stubs. |
| 5 | 74. Question sheet layout | design-page.e2e.ts:246 | KEEP-E2E | Not coverable: body scroll, header and Prev/Next fixed while the body scrolls, title at body top after a move, popover above Send, tablet footer label wraps. jsdom has no layout. | - | Real browser layout (scroll, sticky, viewport). The Design page here needs a live fake-agent round. |
| 6 | 75. Text size | design-page.e2e.ts:397 | MERGE-INTO 74. Question sheet layout | Must stay in e2e (the file's own comment: font-size tokens are CSS variables jsdom does not resolve). | - | Same `design` scenario and the same Start then question sheet. Add the `fontSize` reads as steps at the start of 74 (font size does not depend on the 1280x600 viewport) and the "send with a Note" step at its end. |
| 7 | 5. Start a design session and answer a round | design.e2e.ts:39 | KEEP-E2E | UI half covered: option letter, label, id, consequence, Huh?, Note (design/QuestionSheet.test.tsx; ticket/AnswerForm.test.tsx). Stay in e2e: Start, answer endpoint with a held route, the agent got the answers, Continue gives round Q9, session `flow: design` on the Agents page. | - | Server round trip (the fixture's fake design agent, SSE) and a journey Design page to Agents page. Slim: drop the two-width `expectOption` loop. |
| 8 | 9. Design progress to the end | design.e2e.ts:152 | TO-VITEST | Covered: step marks and server labels (design/DesignPage.test.tsx:388), impl link only at Branch and Done (DesignPage.test.tsx:476), ring tones and arc (DesignPage.test.tsx:161,177; epic/EpicPage.test.tsx:1261 ring helper), page follows a live ticket change (DesignPage.test.tsx:754,765,778). The CLI-to-page SSE seam is already asserted by flow 14 (`agent step spec` moves the Working row). Must write: ring `data-tone` is `waiting` while a round is open (DesignPage.test.tsx, check first). | 4.3 to 7.2 s | A loop of `tickets set --design-step` plus render asserts. The link "y < 80" bbox read is not worth keeping. |
| 9 | 11. Auto-advance, cancel: Cancel stops the send | design.e2e.ts:230 | TO-VITEST | Covered: countdown shows seconds and Cancel posts to the cancel route (design/Composer.test.tsx:520,542,633); "nothing is sent after Cancel" is a Go test (server/sessions, TestAutoAdvance_StopsTheCountdown, cited in the flow's own comment). Must write: after the cancel event the strip is gone and Continue shows (Composer.test.tsx, one assertion on :520). | - | Single control behavior; the server rule is already in Go. |
| 10 | 13. Defaulted questions | design.e2e.ts:241 | TO-VITEST | Covered: one Accept these defaults card (design/ChatLog.test.tsx:1290,1309). Grilling Actionable: server/sessions/prompt/actionable_internal_test.go:160 and design_detector_contract_internal_test.go (check that an all-defaulted round is a case; if not, add one there). | 4.6 s | Render of one card plus a server derivation rule. |
| 11 | 14. Working row | design.e2e.ts:261 | KEEP-E2E | Partly covered: design/WorkingRow.test.tsx, escOpensInterrupt.test.tsx, InterruptControl.test.tsx. Stay: a real busy turn, `gx agent step` moves the row, Esc then Interrupt really ends the session, and the Agents page of the same session. | 9.7 to 10.6 s | Server round trip (fake agent busy turn, interrupt) and a journey Design to Agents to Design. |
| 12 | 12. The auto-advance switch | design.e2e.ts:321 | KEEP-E2E | UI covered (design/Composer.test.tsx:520,633). Stay: the server countdown ends on its own and a fresh round follows; Auto-queue at the Branch step puts `design-epic-impl` in the real queue. | - | Server timers and queue (real round trip), not a render. |
| 13 | 43. New session on a Design | design.e2e.ts:393 | KEEP-E2E | UI covered: confirm, Cancel, no state token (design/SessionControls.test.tsx:211,258,275; FailureBanner.test.tsx:259,266). Stay: the second real session starts and the first exits, the stopped card moves to Ready to design on the Epics page, the failure banner starts a new one. | - | Server round trip (real sessions listed by `gx agents list`) and a journey Design to Epics. Absorbs flow 45. |
| 14 | 45. Delete design | design.e2e.ts:457 | MERGE-INTO 43. New session on a Design | UI covered: Delete shows only when deletable, Cancel, confirm, refusal (design/DesignPage.test.tsx:808,852,864,884; SessionControls.test.tsx:364). Server rule: server/designs/designs_delete_test.go. | - | Same `ready` scenario and the same `startDesign` plus `stopSession`. After 43's last step stops the session, add: Delete appears, delete removes the epic from the CLI. Drop the Cancel focus and the held-route disabled asserts (vitest). |
| 15 | 50. Design epic page | design.e2e.ts:502 | TO-VITEST | Covered: Retro button per state (epic/EpicPage.test.tsx, the `Retro: ` tests), ring and stats line (EpicPage.test.tsx:1261 and its stats tests). Running ring with a comet while a session works: flow 14. Must write or check: ticket meta reads `running · <time>` after a claim (EpicPage.test.tsx); Retro cancel then Archive frees the epic: check server/ticketwrite/retrostamp_test.go and server/ticketops/retrohook_test.go, add a Go case if neither asserts it. | 8.8 to 11.9 s | Mostly render. Two fixture starts (`design-hold`, `retro-links`) for one page's text. |
| 16 | Header shape: Design and Epic share the left edge and row at 1440px, no sideways scroll at 375px | design.e2e.ts:638 | KEEP-E2E | Not coverable: pixel compare of two pages' title boxes and `scrollWidth` at 375px. | - | Real browser layout across two pages. Absorbs the popover flow. |
| 17 | Epic description popover: click, Enter, Space and Escape, inside the viewport at 375px | design.e2e.ts:669 | MERGE-INTO Header shape (flow 16) | Keys: covered (epic/EpicPage.test.tsx, the "Show full description" tests). Stay: popover box inside 375x812. | - | Same `design` scenario and same `openEpicWithSummary`. Keep only the 375px containment as a last step of 16. The three open keys and Escape are single-control behavior. |
| 18 | 46. gx designs open and delete | design.e2e.ts:701 | TO-GO | server/designs/designs_new_draft_test.go:181 and designs_new_test.go:392 (epic-exists); server/designs/designs_delete_test.go:101 (not-uncharted for charted, ticketed and live). Delete of an uncharted design: same file. | - | No browser is used; it is CLI to server rules. |
| 19 | 223. Dev build card | dev-build.e2e.ts:53 | KEEP-E2E | Card rules covered (restart/RestartDialog.test.tsx:75 to 186). Stay: card between the check text and the buttons, phone no sideways scroll, Build while the check is slow (held checks), refusal `no-checkout` from the CLI. | - | Real routes and fake `make`, plus real layout at 390px. |
| 20 | 227. Dev build cancel | dev-build.e2e.ts:162 | MERGE-INTO 226. Dev build fails | Status lines covered (restart/RestartDuringBuild.test.tsx:71,95,115). Stay: the real process group is killed (`liveBuildPids`), including a child that ignores SIGTERM. | - | Same `dev-build` scenario, same start-a-build then terminal-state shape. Append to 226 after "a missing make is named": clear the missing flag, start, cancel with `make.stubborn`, check the pids. Saves one fixture start. |
| 21 | 226. Dev build fails | dev-build.e2e.ts:203 | KEEP-E2E | Texts covered (RestartDuringBuild.test.tsx:115,160,197). Stay: real failed process, the log path the CLI reports, phone fit, `make not found`. | - | Real server and process, real layout. Absorbs 227. |
| 22 | 225. Dev build succeeds | dev-build.e2e.ts:255 | KEEP-E2E | Check ordering covered (restart/RestartSecondCheck.test.tsx:56 to 148; RestartDialog.test.tsx:212). Stay: the real check route runs the binary again, an older answer arriving last is dropped over real HTTP, the click really restarts. | - | Real routes and restart (round trip with held checks). |
| 23 | 228. Dev build off | dev-build.e2e.ts:343 | KEEP-E2E | Texts covered (restart/DevBuildOff.test.tsx:57,65,73,98,121). Stay: the server's real `go list` call (fixture's fake `go`) decides the target, and the CLI refuses with `target-mismatch`. | - | Server round trip. If a Go test on the target check already exists, this could move to Go (check `server/` build-target tests). |
| 24 | 229. Dev build changed checkout | dev-build.e2e.ts:386 | KEEP-E2E | Reads covered one at a time (RestartDialog.test.tsx:193,205,212,251,262). Stay: a real settings reload and its SSE events move an open dialog during a real build. | - | Server round trip (settings reload to SSE to dialog). |
| 25 | 224. Dev build runs | dev-build.e2e.ts:455 | KEEP-E2E | Labels covered (RestartDuringBuild.test.tsx:35,48,182,232,265,305). Stay: two pages follow one build over SSE, survive close and reload, real wheel scroll in the output box. | 9.7 to 32.5 s | SSE across two pages, reload, real scroll. |
| 26 | Dev mode (menu flip, status journey, settings row, PWA) | dev-mode.e2e.ts:63 | KEEP-E2E | Each state alone is covered (dev/DevPill.test.tsx:16, DevPopover.test.tsx:56 to 114, useDevToast.test.tsx:49 to 77, pwa/devWorker.test.ts). Stay: the server's reload event over SSE reloads every open page onto the fake Vite, the Vite life cycle, the service-worker registry and caches. | - | Server round trip plus real service worker; the file's own comment says so. The settings-row step (switch, no confirm) is a single control: move it to the settings vitest. |
| 27 | Diff page | diff-page.e2e.ts:35 | KEEP-E2E | About 40 steps; nearly all covered (diff/DiffPage.test.tsx:73 to 678, CommitList.test.tsx:41 to 179, FileTree.test.tsx:34 to 99, DiffBody.test.tsx:27 to 92, diff/ViewDiffLink.test.tsx:11, ticket/ViewDiffLink.test.tsx:58,65; Go: server/diff/diff_test.go:86 to 360). See "Steps to peel". Stay: real git (focus refetch after commits on `main`), expand-context blob round trip, 5000-line file in a 70vh box, short-window independent scroll and sticky path line, phone no sideways scroll, Pierre shadow-DOM computed colors. | 27.1 to 43.9 s | Server round trip with a real repo and real layout. One flow is right, but it is a 480-line monolith that starts 7 fixtures (shapes merged, squashed, stacked, running, unstamped, empty, missing-sha). |
| 28 | Worktree diff targets | diff-page.e2e.ts:510 | KEEP-E2E | Rules covered in Go (server/diff/worktree_test.go:86,107,114,135,149,173,226; worktree_ticket_test.go:91,140,155,182) and chip text in vitest (DiffPage.test.tsx:702,723,734,745,757,772; FileTree.test.tsx:45). Stay as the one smoke that wires the page to a real worktree route, with the `commits=uncommitted` reload and the 390px chip. | - | UI to real git worktree journey and real layout. The read-only check (index mtime and sha) is already Go (worktree_test.go:90 to 103): drop it here. Absorbs 30. |
| 29 | Worktree diff edge states | diff-page.e2e.ts:597 | TO-GO | server/diff/worktree_ticket_test.go:91 (tracked run base), :140 (stacked hides the blocker), :155 (paused derives base), :182 (empty states); worktree_test.go:149,159 (untracked left out and oversize), :173,226 (no worktree, target label). UI text: DiffPage.test.tsx:734,745,757,772. | - | Every step asserts a server base or an empty-state rule that a Go test already pins, plus a notice text vitest pins. The `no_worktree` JSON body is Go-only. |
| 30 | Worktree diff from the Show diff action | diff-page.e2e.ts:669 | MERGE-INTO Worktree diff targets (flow 28) | URL equality covered (diff/ViewDiffLink.test.tsx:11); Go: server/epics/showdiff_test.go, server/diff/showdiffdir_test.go:41. | 13.5 s | Same `worktree-diff` scenario. Add the Agents-page ⋯ then Show diff entry as one more step in 28 (it is the only flow that clicks the menu item through a real session). |
| 31 | 58. Dirty trunk on the Epic page (and 60. Merge again) | dirty-trunk.e2e.ts:5 | TO-VITEST | Covered: notice with short reason, file list, both verbs in order and titles (epic/EpicPage.test.tsx:1220); toast with the Open the paused epic link (epics/EpicCard.test.tsx:413); stash post (EpicPage.test.tsx:1235). Server: Merge again re-pauses with a fresh list (server/merge/mergeerror_test.go:173) and the `clash with` text (mergeerror_test.go:27,63). Must write: after Merge again the page shows the fresh paused state, not Awaiting merge (EpicPage.test.tsx, new case). | - | Render and a rule already in Go. The bbox order asserts equal DOM order. |
| 32 | 59. Stash, merge and restore | dirty-trunk.e2e.ts:46 | KEEP-E2E | Server rule covered (server/merge/stashmerge_test.go:67 to 254); post covered (EpicPage.test.tsx:1235). Stay: the click on a real dirty trunk starts the conflict ticket and the page flips to Running with the Resolve text. | - | Only flow with the whole path: web click, real git stash and merge, worker ticket, SSE to the page. Short (one scenario, `hold`). |
| 33 | 76. Disk banner and Clean now (and 78. Clean now fails) | disk.e2e.ts:10 | KEEP-E2E | Strip render covered (ui/disk-strip/DiskStrip.test.tsx:16,24,30,37,42; routes.test.tsx:1106 to 1222). Go: server/disk/diskcleannow_test.go:64,263,277. Stay: free space written to the fixture disk changes the strip live over SSE, a real failing `clean.sh`, strip persists across three routes, clears when space is back. | 4.5 to 54.2 s | Server round trip (disk polling, SSE, real script). |
| 34 | 77. Disk hold | disk.e2e.ts:42 | TO-GO | server/disk/diskhold_test.go:119 (low disk stops claim and explains), :247 (resume starts the ticket and notifies once), :162 (a running agent finishes). UI: verdict.test.tsx and ticket/TicketScreen.test.tsx (`disk low` verdict), epic/EpicPage.test.tsx. | - | Hold and resume is a server rule with Go coverage. If the Person wants one cross-layer smoke, add the `disk low` row steps to 33 instead (same `disk-low` scenario). |
| 35 | Draft history popup | draft-history.e2e.ts:72 | KEEP-E2E | Rows, filter, restore, pick covered (history/HistoryPopup.test.tsx, history/usePickHistory.test.tsx, design/drafts tests). Stay: Leader then h with the real keyboard, filter focus, popup size, the pick held by the server (`designs drafts show`), one reload, phone sheet at y 90, buttons level with the save icon. | 19.5 to 26.3 s | Real keyboard and layout plus a server round trip across six pages. Slim: the row text asserts. |
| 36 | 2. Epic looks right | epics.e2e.ts:22 | KEEP-E2E | See "Steps to peel": menu, Copy ID, option render, summary, holder and map-evolve steps are covered or Go. Stay: fake worker runs 02, 03 (merge), 06 (asks), 07 (fails); Answer note-only; answer to a gone agent reads Queued; answer from a stale form reads already finished. | 43.9 to 45.8 s | Server round trip (real worker, SSE, offline race). It starts 6 fixtures and has a 240 s limit. |
| 37 | 2. Epic PWA: Force refresh and cold open | epics.e2e.ts:291 | KEEP-E2E | Texts covered (settings and push vitest; push/deviceState.test.ts; forceRefresh.test.ts per its comment). Stay: manifest and icons, worker activates, Force refresh reloads once, the real push service gets the test push, app badge follows the snapshot, server stop then cold open offline. | 21.5 to 45.0 s | Real service worker, cookies and push service. The settings Notifications steps (switches, login row) are the same push flow and could split into a settings-file flow in a later ticket. |
| 38 | 7. Epic completion | epics.e2e.ts:545 | KEEP-E2E | Covered: card sections (epics/EpicsPage.test.tsx), Merged stats line and More stats (EpicPage.test.tsx). Stay: the real worker merges the last ticket and the card moves Implementing to Finished. | - | Server round trip (fake worker finish). Weakest keep: See "Least sure". |
| 39 | 6. Queue an epic, and outside changes show up | epics.e2e.ts:583 | KEEP-E2E | Pending button text: check epics/EpicCard.test.tsx for `Queueing…` (not found by search; add if needed). Stay: card moves over SSE when the CLI removes and adds the queue item. | 10.4 to 47.5 s | SSE with an outside actor (CLI). |
| 40 | 213. Waiting epic | epics.e2e.ts:608 | KEEP-E2E | Covered: waiting words, chip, picker (epic/EpicPage.test.tsx blocker tests, epic/waiting.test.ts); cycle rule in Go (server/epics/epicflows/epicblocker_test.go:111). Stay: picker add and remove write `blocked_by` in the ticket file, the CLI change reaches the page, a hand-edited stale ref shows an error chip. | - | Server round trip (file write, SSE). Steps 1 to 4 and 8 peel off. |
| 41 | 232. Epic order folds | epics.e2e.ts:713 | TO-VITEST | Covered: fold row reads N more tickets and Hide N tickets and toggles (epic/EpicPage.test.tsx:898), live update keeps a fold open (:955), fresh mount closed (:977), nested folds (epic/folds.test.ts:95 to 172). Must write: Tab from a ticket link reaches the fold button, Enter toggles (EpicPage.test.tsx, user-event `tab`; DOM order only); phone `min-height` 44px as a style check if wanted. | 15.5 to 25.3 s | Render and state logic. The real-layout part (touch size, no sideways scroll at 390px) is one `expectPhoneFit`: it can ride as a step of flow 36 if the Person wants it kept. |
| 42 | 81. Tray popover (and 82. Tray offline) | health.e2e.ts:11 | KEEP-E2E | Rows, causes, links, ages, offline fade covered (health/HealthPopover.test.tsx:113,178,236,331,431,450 to 488; ui/tray/Tray.test.tsx:37 to 117). Stay: real health sampler and the fixture's fake process table, 5 s update, the popover at 390px spans x 42 to 388, stop server then Tray fades and keeps values. | - | Server round trip (stop server, real polling) plus real layout. See "Least sure". |

## Steps to peel

Some KEEP-E2E flows hold steps that vitest or Go already covers. The ticket that proves the verdict should cut them.

- 202 Context badge: the tones loop (yellow, orange, red), the three popover text asserts, the NoChat model-only asserts.
  All are FooterLine render rules (FooterLine.test.tsx:62,74,189).
- 5 First step: the two-width `expectOption` loop (QuestionSheet.test.tsx, AnswerForm.test.tsx).
- 2. Epic looks right: menu items and colors, Copy ID of the epic and the ticket (EpicPage.test.tsx, EpicCard.test.tsx);
  the 50/51/52 options loop (ticket/AnswerForm.test.tsx); Latest summary (ticket/TicketSections.test.tsx);
  holder unreachable then retrying (EpicPage.test.tsx); map-evolve one-off (Go, server/epics). That removes 3 of the 6
  fixture starts.
- Diff page: all steps through "Entry 21" except the reload and the expand-context blob read, and the final seven
  `start()` shapes. Shapes squashed, stacked, running, unstamped, empty, missing-sha assert server derivations that
  server/diff/diff_test.go (:321 squashed tickets, :86 refs, :144 missing commits) and server/epics/showdiff_test.go
  already own, and chip text that DiffPage.test.tsx:190,204 pins.
- 213 Waiting epic: steps 1 to 4 (card words, sidebar, header, chip link) and step 8 (the cycle text is
  epicblocker_test.go:111 plus the alert in vitest).
- Draft history: the row text, filter and "images not kept" asserts (HistoryPopup.test.tsx).
- 81/82 Tray: the rows, causes and footer age asserts (HealthPopover.test.tsx:113,178,431).
- Dev mode: the Settings-row step.

## Least sure KEEP-E2E verdicts

1. 81/82 Tray popover (row 42): HealthPopover.test.tsx covers almost every assert. What only e2e holds is the 5 s
   live update from the fake process table, the 390px x-range, and the server stop. If the Person accepts that a
   Go test owns the health sampler, this is a TO-VITEST plus one phone-layout step elsewhere.
2. 7. Epic completion (row 38): flows 2, 6 and 232 already move cards by SSE. Its only new fact is the real
   worker merging the last ticket. It could merge into 6 (same Implementing section) if the `finishing` hold scenario
   can be driven from the `ready` one.
3. 59. Stash, merge and restore (row 32): the stash rule is in Go (stashmerge_test.go) and the post is in vitest.
   Kept for the whole path only. A Go web-route test that checks the response after a real dirty trunk would make
   it TO-GO.
4. 228. Dev build off (row 23): the texts are in DevBuildOff.test.tsx and the check is the server's `go list`.
   If a Go test already pins the install-target check, this flow is TO-GO.
5. 213. Waiting epic (row 40): half the steps are render. The server part (blocked_by writes, stale ref, SSE) is
   real, but a Go route test plus EpicPage vitest could cover it if the SSE step moves to flow 6.

Next in doubt: 202 Context badge (row 1), 223 Dev build card (row 19).

## Findings to file

No gx tool misbehaved and no two gx data sources disagreed, so nothing is filed. One note: the playwright brief logs
carry no per-flow time, so a later triage cannot give per-flow durations from them. A per-flow time in the log
(Playwright `--reporter=list` prints it) would help; that is a wish, not a fault.

## Probe commands

Everything here is read-only.

```sh
WT=<path of a checkout of branch e2e-cleanup-design>
BRIEF="$HOME/.local/share/gx/brief"
gx tickets show gx:e2e-cleanup/02
```

Flows per file (42 expected):

```sh
rg -n "^\s*test\(" $WT/webui/e2e/{context-window,design-page,design,dev-build,dev-mode,diff-page,dirty-trunk,disk,draft-history,epics,health}.e2e.ts
```

Durations: single-flow runs in the brief logs, the file and flow line followed by `1 passed (N s)`:

```sh
rg -U -n -o -N --no-filename --glob '*-playwright.log' \
  "› e2e/(context-window|design-page|design|dev-build|dev-mode|diff-page|dirty-trunk|disk|draft-history|epics|health)\.e2e\.ts:\d+:\d+ › [^\n]*\n(?:[^\n]*\n){0,6}?\s+1 passed \(([\d.]+)s\)" \
  $BRIEF
```

Existing test coverage:

```sh
cd $WT/webui/src
rg -n "^\s*(it|test)(\.each\([^)]*\))?\(" design/DesignPage.test.tsx design/SessionControls.test.tsx design/FailureBanner.test.tsx
rg -n "^\s*(it|test)\(" diff/DiffPage.test.tsx diff/CommitList.test.tsx diff/FileTree.test.tsx health/HealthPopover.test.tsx restart/*.test.tsx ui/tray/Tray.test.tsx ui/disk-strip/DiskStrip.test.tsx dev/*.test.tsx design/FooterLine.test.tsx
rg -n "^func Test" $WT/server/diff/worktree_test.go $WT/server/diff/worktree_ticket_test.go $WT/server/merge/mergeerror_test.go $WT/server/merge/stashmerge_test.go $WT/server/disk/*_test.go
```
