# e2e cleanup 01: triage of the agents, chat, composer, codex and login flows

Map ticket `gx:e2e-cleanup/01` (Triage agents to composer). Base commit `d8a82a716`. Flow count is
56, counted with `^\s*test\(` in the 26 files named by the ticket. Each verdict is a proposal that a
later ticket proves. No flow was run.

Paths: vitest files are relative to `webui/src`, Go files to the repo root. `file:line` is the
`test(` line in `webui/e2e`. A vitest or Go name without a line means the test exists (found with `rg`) but
this triage did not pin its line. "write" means no test exists yet that holds the assertion.

## Method

- Read every flow, its helpers in `agentsKit`, `fixture` and `draftKit`, and the rules in
  `.claude/skills/gx-only-e2es/SKILL.md`.
- Searched `webui/src/**/*.test.ts(x)` and the Go `_test.go` files for each assertion family.
- Duration: only from single-flow `gx brief playwright` logs in `~/.local/share/gx/brief/*-playwright.log`
  (`Running 1 test` and `1 passed (Ns)`), matched by flow title because line numbers drift between runs. Runs
  were made at different machine load, so a range is shown. `-` means no single-flow log was found.
  Full-suite logs carry no per-flow time.
- One verdict per flow, as the ticket asks. A long flow that has render steps inside it says so in the
  replacement column: those steps leave the flow even when the verdict is KEEP-E2E.
- Server rules need a fixture server only when the fake agent is the point. Where a rule lives in
  the server and a Go test already holds it, the verdict is DELETE-DUPLICATE or TO-VITEST, not a new flow.

## Triage table

Verdicts: KEEP-E2E (K), TO-VITEST (V), TO-GO (G), MERGE-INTO (M), DELETE-DUPLICATE (D).

### agents-commands-send.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 153 Send a command, typed once or nudged, and /clear | agents-commands-send:49 | KEEP-E2E: fake agent input log, real layout | `/clear` draft-keep and Codex refusal card: AgentsPage.composer.test.tsx ("a /clear echo leaves...", "a refusal keeps the draft") and DeliveryCard.test.tsx cover the render. Typed-once and swallow-enter need the fake's input file: no replacement. Toast-under-header boxes are layout: keep | 25.6-40.5s | `/cost` once, `/compact` nudge, Codex `$skill` reach the fake agent's input; toast sits below header actions at 390 and 1280 |
| 154 Commands in a design session, /clear and /compact; keys and Type; Close dialog, Allow once and Deny | agents-commands-send:184 | KEEP-E2E: server round trip with the fake agent (countdown deadline moves, Blocked dialog answers) | Countdown render: design/Composer.test.tsx:520-568. The "command stops only the countdown" rule is server state: candidate Go test next to `server/sessions/prompt/answerflows/keys_test.go` (write). Host flow for the merges below | - | Deadline moves after `/clear` and `/compact`, key route stops the countdown, three Blocked dialogs keep the same deadline |
| 154 Commands in a design session, Continue with the countdown off | agents-commands-send:260 | MERGE-INTO 154 L184 as final steps | none needed: same scenario `agents-commands`, same design session `demo:design-auto`; the auto switch is a step, not a new server | - | Saves one server start. Do it after the countdown steps, before 155 design page |

### agents-tiers.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 95 New Agents tab session tiers | agents-tiers:22 | KEEP-E2E: real launch args of the fake claude (`fixture.launches()`), resume | Tier option labels: agents/NewSessionForm.test.tsx (exists, has the three labels). Launch flags `--model` and `--effort` per tier have no test: write a Go test in the sessions create package, or keep this flow for them | - | Only flow that proves the tier reaches the spawned process and survives resume |
| 97 Session model label follows the handoff | agents-tiers:70 | TO-VITEST | agents/SessionActions.test.tsx and agents/AgentsPage.sessionView.test.tsx hold "Claude Sonnet 5.5 · medium". Handoff picks the model in the server: write a Go test in `server/sched` if none holds it | 8.5s | One text assertion on a loaded page; pays a `charting-handoff` start for it |

### agents-sidebar.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 73 Agents sidebar | agents-sidebar:6 | KEEP-E2E: SSE | Marks, order and tooltip are in AgentsPage.sidebar.test.tsx and TopBar.test.tsx (per the file comment). Live status word, row removal and row arrival through real SSE: no replacement | - | The only flow where `agents stop/remove/create` from the CLI reaches the shared sidebar |

### agents-create.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 85 Create session | agents-create:24 | KEEP-E2E: real create, new worktree, server stop (offline) | Title focus, refusal in the form: agents/NewSessionForm.test.tsx, AgentsPage.newSession.test.tsx. "Offline, reconnecting" bar: shell/AppShell.test.tsx. Worktree creation, `!` first prompt refusal, once-only `/cost` and the offline disable need the server | 41.0s | Creation journey across form, URL, sidebar row, worktree on disk and a stopped server. Host for any create-form steps |
| 88 Phone, Agents page | agents-create:132 | KEEP-E2E: real layout (viewport, popover flip, sheet edge) | AgentsPage.phone.test.tsx covers routing and header but not boxes. Popover above the button and sheet at `[0, height, width]` need real geometry | - | jsdom has no layout |

### agents-session.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 75 Read a session | agents-session:26 | KEEP-E2E: scroll follow with a real wheel, trust dialog with the fake claude, unread cleared server side | Move out: header fields, Promote menu item, Rename popup (agents/SessionActions.test.tsx), "Turn interrupted" separators (design/ChatLog.test.tsx), notices (agents/SessionNotices.test.tsx:44,63), failed chat read keeps the chat (AgentsPage.composer.test.tsx:118). Keep: pinned-bottom scroll, trust dialog | - | Starts three servers (`agents`, `agents-interrupted`, `agents-notices`). After the move it needs one |
| 75 Tools in flight and Interrupt | agents-session:190 | KEEP-E2E: real Esc and Interrupt round trip with a Working fake | Move out: tooltip names Esc, "(+1 more)" popover hover and focus (agents/AgentChat.test.tsx, design/DesignPage.test.tsx), Esc opens the confirm (agents/AgentComposer.test.tsx:131, design/Composer.test.tsx:672), Interrupt absent on Queue agents. Keep: Interrupt really ends the turn, `/rename` reaches a Working session | - | About 50 steps; most are component logic. See the least-sure list |
| 103 Rate-limit hold | agents-session:352 | KEEP-E2E: 60 s connection tick (fake clock), hold released by the server | Verdict text: verdict.test.tsx:60. Server hold rules: `server/limits` Go tests. The page learning a verdict change through the tick: no replacement | 14.5s | Page clock plus `releaseRateLimit` |
| 104 Usage gate and override | agents-session:390 | DELETE-DUPLICATE of 120 Codex rate-limit wait | Verdict text: verdict.test.tsx. Override rules: `server/limits/usage_override_test.go` (3 tests), `usage_gate_test.go`. The Override click through the page: flow 120 does it too | 11.5s | Same scenario family and same click as 120 |

### agents-composer.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 76 Send and draft | agents-composer:26 | KEEP-E2E: draft in a second tab (real storage events), send round trip, Add-image CSS size, Promote typed into a fake | Move out: Move-to-workspace menu item, Add-image width and height at 3 widths is real CSS (keep or `toHaveCSS` in vitest with a stylesheet is not reliable: keep). Promote button states: AgentsPage.promote.test.tsx. History row text: shell tests. Keep draft-in-new-tab and U+1BCA0 once-only | - | Needs the fake agent's chat and input |
| 78 Send refused | agents-composer:106 | DELETE-DUPLICATE | AgentsPage.composer.test.tsx:105 ("a refusal keeps the draft"), :118 ("stale refetches the chat and keeps the draft"); AgentComposer.test.tsx:138; `!x` refusal: `server/wire/prompttext/prompttext_test.go:12`. The `the conversation moved` text is in `server/sessions/prompt/sessionprompt.go` with a transcript test; add a Go test there if none asserts the text | - | Every assertion is a client reaction to a refused reply, which vitest mocks |
| 91 Removed session draft | agents-composer:138 | TO-VITEST | drafts.test.ts:67,83 (`pruneDrafts` removes gone sessions and their image drafts). Wiring from the session list to `pruneDrafts`: write one test in shell/AppShell.test.tsx | - | Local storage logic; the CLI `remove` only supplies a shorter session list |
| 93 Shared draft | agents-composer:175 | KEEP-E2E: two real pages share one draft, design round sent through the fake | design/Composer.test.tsx:260 ("a draft from another tab") covers the listener. The journey Design page to Agents page of the same session and Send answers: no replacement. Host for 194 and 189 design round | 5.9-7.4s | Cross-page, cross-tab on one live session |

### agents-commands.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 149 Command list freshness and failure, refresh | agents-commands:20 | DELETE-DUPLICATE | commands/useCommandList.test.tsx:98 (60 s stale rule), :128 (cached shown at once), :139 (refresh shows old list until read ends), :171 (failed refresh keeps cache); server cache age: `commandlist/cache_test.go`; escaped text and user-invocable rows: `commandlist/claude_test.go` (check it holds the `<template>` text; write one case if not) | - | Whole flow is cache timing that has fake-timer tests on both sides |
| 152 Phone, command menu | agents-commands:78 | KEEP-E2E: real touch tap, short viewport as keyboard stand-in, menu geometry | commands/linePlacement.test.ts and ui/command-menu/CommandMenu.test.tsx cover placement maths, not real scroll containers | 24.2s | Geometry inside a scrolling sheet needs a layout engine |

### agents-delivery-cards.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 212 Delivery cards | agents-delivery-cards:31 | KEEP-E2E: real clipboard, second tab, fake agent stall, stop and resume | Card render and buttons: design/DeliveryCard.test.tsx (17 tests). Clipboard, `fixture.controlClaude` stalls, "a later good send clears the card": no replacement | - | The file comment already limits it to what vitest cannot do |

### agents-commands-output.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 155 Command output in the chat, cut at 12 lines (and 159 /exit, Agents page) | agents-commands-output:48 | KEEP-E2E: fake `commandoutput` control, `/exit` ends the session, Restore | Move out: cut at 12 lines and "Show all (N lines)" (design/ChatLog.test.tsx has "Show all ("), hidden `/model` and `/compact` output. ANSI stripping is server side: `transcript/chat_test.go` (check, else write). Keep: nothing sent back to the agent, `/exit` then Restore | - | `/exit` and "not sent back" need the fake |
| 155 Command output in the chat, design page; 159 /exit, design page | agents-commands-output:121 | MERGE-INTO 154 L184 as the last steps (`/exit` ends the session) | same scenario `agents-commands` and session `demo:design-auto` | - | One server start less |

### agents-keys.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 156 Key bar and Type field in the screen view | agents-keys:78 | KEEP-E2E: exact bytes the fake reads per key, one screen read per key | Modal render: design/ScreenModal.test.tsx (16 tests). Bytes on the wire: `server/sessions/prompt/answerflows/keys_test.go` (the file comment says the "keys by session state" part already moved there). The page-to-fake byte check and the read count have no replacement | - | Host for 156 L129 |
| 156 Type refuses !x in the screen view | agents-keys:129 | MERGE-INTO 156 L78 as a step before Ctrl+C | Rule lives in `server/wire/prompttext/prompttext_test.go:12`; alert render in ScreenModal.test.tsx (add a case if missing) | - | Same scenario `agents-failures`, same stalled session |
| 156 Error-blocked session, Type and Enter get out | agents-keys:149 | MERGE-INTO 160 L194 | none needed: both use `agents-blocked` and the Screen modal; set the viewport per step | - | Typed text marked on the settled screen needs the fake, so it stays as steps |
| 160 Phone, key input and Blocked notices | agents-keys:194 | KEEP-E2E: real layout (44 px keys wrap, notice fits at 390, rows scroll sideways) | design/FailureBanner.test.tsx has text and buttons, no geometry | 25.8s | Layout only jsdom cannot see |

### agents-permission.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 157 Close dialog, Agents page and design page; 158 design permission notices | agents-permission:236 | KEEP-E2E: `Esc` byte reaches the fake, Blocked leaves, notice guard after Blocked ends | FailureBanner.test.tsx and ticket/PermissionCard.test.tsx cover the buttons. Server effect (`\x1b` or `\r` sent once, state leaves Blocked): no replacement | 26.9s | Needs fake agent dialogs |
| 158 Allow once and Deny, readable Claude prompt; refused; Ignored Allow key; Codex screen | agents-permission:287 | KEEP-E2E: digits reach the fake, hook files, held `/rename`, server prompt grace | Move out about half: card render "0 of 3 answered", Note and Huh? presence, Dismiss presence, plan and wrapped option labels, phone width fit (design/QuestionSheet.test.tsx, ui/question-sheet/Question.test.tsx:140-170, AgentsPage.phone.test.tsx:47). Keep: hook file contents, `\x1b[B`, held rename, ignored key alert | 28.6-29.0s | 330 lines on one server. Biggest single saving by trimming, not by deleting |

### agents-preview.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 223 Option preview card | agents-preview:10 | KEEP-E2E: real layout (390 px stack, wide split, wheel scroll in the pane, full screen view), answer reaches the agent | Per-pick preview text and "stays on the question": ui/question-sheet/Question.test.tsx:140,155 and design/QuestionSheet.test.tsx:301. Keep: boxes, `overscroll-behavior-x`, real wheel, screen-read shape | 28.1-29.2s | Starts four servers (`all`, `multi`, `wide-long`, `screen`); the multi-question steps are vitest-able |

### claim-cards.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 241 Claim cards | claim-cards:4 | TO-VITEST: design/QuestionSheet.test.tsx | Card lines ("Claim:", "Proof it had:", "The checker found:", "Applied fix:") and the "Not verified" information block: write (rg finds no vitest for "Not verified"). Send answers posts one answer: design/Composer.test.tsx:868. Fixture seeding: `testutil/gxfixture/designflows/claimcards_test.go` | 17.7s | Render of a round card plus an answer post. If the claim lines are built in the server from the agent's text, add a Go case there instead |

### backlog.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 233 Backlog and Start Design | backlog:11 | KEEP-E2E: journey across Epics menu, Backlog page, a live Design chat, created map ticket, Finish move | Open counts text: backlog/BacklogPage.test.tsx (1 test only: add counts and disabled Start there). Server effect (map ticket fields, dropped ticket kept): no replacement. Phone sheet no-sideways-scroll is layout | 17.1s | Multi-page and server writes. Scenario seed only: `designflows/backlog_test.go` |

### bulk.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| Bulk actions | bulk:6 | KEEP-E2E: Move, Hold, Stop, Archive and CLI archive through the real bar | Select rendering: shell/SidebarSelect.test.tsx, SidebarBulkArchive/Hold/Stop tests (per file comment). The Archive page half (entries 25 to 37: links, list equals CLI order and fields, detail has Unarchive only, `⋯` menu) is render or a server list: move to vitest ArchivePage test and a Go test on `server epics archived` order | 27.5s | 380 lines. See the least-sure list |

### chat-draft.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 209 Chat draft page | chat-draft:56 | KEEP-E2E: Start launches a chat on the draft's model, failed Start removes the worktree, reload, save-fail floppy, command menu geometry while scrolling, vi editor | design/ChatDraftPage.test.tsx, ChatDraftPage.completion(.mac).test.tsx, DraftFooter.test.tsx cover Start button state, completion and footer. Keep: Start round trip, held-snapshot loader, failed Start, reload. Move: remove confirm variants, Rename and Move menu items | 40.3-44.0s | Single 570-line flow. See the least-sure list |

### chat-images.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 189 Send images | chat-images:34 | KEEP-E2E: images pasted before the command in the fake's input file, Codex send | Post body and order of ids: agents/AgentComposer.test.tsx:326,337,357; chip text removal: `transcript/chatimages_test.go`, `codexsession/chatimages_test.go`. Keep the input-file order check | - | Only proof that the agent receives images first, then the text |
| 189 Send images, design composer round | chat-images:122 | MERGE-INTO 93 Shared draft | design/Composer.test.tsx:1325 ("Send answers carries the ready images") covers the post | - | Same scenario `design`, same design epic, same Q8 round |
| 191 Chat images on the agents-images scenario | chat-images:149 | DELETE-DUPLICATE | design/ChatLog.test.tsx:1360,1370,1389 (thumbnails, "+7", placeholder); design/ImageViewer.test.tsx:39,48,63 (Next to the tenth, Prev, Close); transcript source of images: `transcript/chatimages_test.go:45,83,98` and `codexsession/chatimages_test.go`. "Still there after stop and resume" reads the same transcript | - | All assertions are render of a chat that the Go readers already shape |

### check-lock.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 185 Check-lock waiting label | check-lock:4 | DELETE-DUPLICATE | ticket/TicketScreen.test.tsx:94 (label shown, no "Paused", absent without it); `server/sched/launchtest/waitinglabel_test.go:63` ("ShowsOnQueueRowAndDetailAndClears"); `check/lock_test.go` | - | Both halves exist. The live clear on lock release is the generic ticket refresh |

### checks.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 67 Set up checks, save to repo (and 68, 69, 70) | checks:47 | KEEP-E2E: real git commit on main, refusal on an uncommitted draft file, `project.json` save | Banner and dialog rows: epics/EpicsPageChecks.test.tsx, checks/SetupDialog.test.tsx (13 tests), settings/ChecksEditor.test.tsx. Commit and refusal: write Go tests in `check` or the server route if not there; the phone fit is layout | 33.5s | Needs git in the fixture repo |

### chords.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| Chords | chords:8 | KEEP-E2E: real keyboard on the live shell, bottom-right box position, layers (palette, modal, large editor), rename types `/rename`, remove | shell/ChordHost.test.tsx (layers, Leader in a field, confirm and rename chords), ChordBox.test.tsx, chords.test.ts, leaderKey.test.ts cover the logic. Keep: platform chip with the two-property init script, box position, `Esc` on a Working chat opens no Interrupt, clipboard `y`, `/rename` in the fake | 14.9s | Short but wide; see the least-sure list |

### claude-login.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 245 Claude logout and recovery | claude-login:52 | KEEP-E2E: restart-like recovery, queue ticket claimed and merged, fake claude login errors, two servers | Strip text: claude/ClaudeStrip.test.tsx; gate: claude/ClaudeGate.test.tsx. Server recovery: `ralphloop/supervise/loginerror_test.go`, `testutil/agentfake/claude_loginerror_test.go` cover the pieces. The ticket reaching `main` after login: no replacement | 24.7-42.1s | Journey: strip, paused ticket, recovery commit |
| 246 Claude web sign-in | claude-login:212 | KEEP-E2E: fake `claude auth login` process (PID checks, cancel kills it), one reload | Dialog steps and buttons: claude/SignInHost.test.tsx (39 tests). Process lifetime and the code line: no replacement | 33.0s | Real child process and page reload |
| Claude locked keychain and early warning | claude-login:395 | KEEP-E2E: server clock 24 h ahead, hide survives a second browser, reload | Strip text and tone: ClaudeStrip.test.tsx (18 tests), useClaudeCheck.test.tsx. Keep the persisted hide across browsers | 31.5s | Five servers in one flow; the "ok" and "again" starts at the end look repeatable |

### cleanup.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 198 Cleanup | cleanup:33 | KEEP-E2E: real worktree removed on disk, size scan, one-off ticket text, Answer page | cleanup/CleanupPage.test.tsx (9 tests) and `cleanupscan/worktrees_test.go`, `agentrunner/cleanup_test.go` cover rows and rules (per the file comment). Gear menu items: move one line to shell tests | - | Needs real git worktrees and the one-off ticket |

### codex-v1.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 240 Codex v1 model refusal | codex-v1:19 | DELETE-DUPLICATE | Server refusal: `server/designs/designs_codexv1_test.go`, `server/sessions/modelflows/codexv1_test.go:15` ("CodexV1IsRefusedAndKeepsTheRun"). Picker and failed-start forgetting: design/DesignPage.test.tsx:304 and the "Pick another model" cases there. Scenario seed: `designflows/codexv1_test.go`. Check that the vitest holds the resume and start paths, not only switch; add them if missing | 19.3s | Rule is server side with a Go test; picker is render |

### codex.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 117 Default harness setting | codex:27 | KEEP-E2E: settings write the real config files and keep other keys; waiting-ticket count; form picks the default | settings/ClaudeSettings.test.tsx and SettingsRow tests cover rows. Config file merge: `server/harness/defaultharness_test.go`. Phone header labels (agents/AgentsPage.sessionView.test.tsx, ui/harness-label/HarnessLabel.test.tsx) leave the flow | - | Config persistence plus a spawned Codex session |
| 118 Codex queue rows | codex:125 | KEEP-E2E: raising `max-agents` launches the right harness through the fake codex | Chip text render: verdict.test.tsx and ui/harness-label tests. Pin and "keeps Claude (ran before)" rules: `agentrunner/select_test.go`. Keep the launch order check | - | Fake codex launch |
| 118 Codex queue rows, codex missing from PATH | codex:183 | DELETE-DUPLICATE | `server/harness/harness_missing_test.go:22,81,133`; `agentrunner/select_test.go`; verdict text: verdict.test.tsx. The CLI `explain` equals the page text: add one case to `harness_missing_test.go` if it only checks the hold | - | Server rule with Go tests |
| 120 Codex rate-limit wait | codex:197 | KEEP-E2E: Override click starts a fake codex run, running rows keep running | Server: `server/limits/usage_gate_codex_test.go`, `usage_codex_test.go`. Verdict regex: verdict.test.tsx. The click-to-run round trip is the one Override journey (104 joins here) | - | Real click, SSE refresh, run starts |
| 121 Codex error pause | codex:239 | KEEP-E2E: fake codex error pauses the ticket, Retry resumes | Pause rule: `ralphloop/supervise/waitforfinish_codex_*_test.go`, `sched/launchtest/codex_dropped_prompt_test.go`. Retry button render: ticket/TicketScreen.test.tsx. Journey has no replacement | - | See the least-sure list |
| 122 Codex design run | codex:258 | KEEP-E2E: fake codex design run, `$gx-design` typed, rounds counted in stats | Footer label and menu: design/DesignPage.test.tsx:36,77. Stats count: `designstats/codex_test.go` | - | See the least-sure list |
| 119 Codex approval card | codex:311 | KEEP-E2E: fake codex permission blocks, answered by CLI allow and deny, web answer to a question | Card render: ticket/PermissionCard.test.tsx (8), `server/sessions/prompt/answerflows/codexquestion_test.go`, `keys_permission_codex_test.go` | 24.8s | Server answer reaches the fake codex |

### composer-images.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 193 Paste, drop and add images | composer-images:61 | TO-VITEST: design/ComposerImages.test.tsx | Paste: :60, drop: :70, Add input: :80, "N of 10": :131; type sniff by bytes: design/imageLimits.test.ts:31; busy still adds: agents/AgentComposer.test.tsx:295. Server accepts webp and gif: `server/designs/designs_draft_images_test.go` (check it covers upload of each type; add a Go case if not) | - | Dispatches synthetic events and counts tiles |
| 194 Add image button, design composer | composer-images:95 | MERGE-INTO 93 Shared draft | design/Composer.test.tsx:1303-1360 | 3.4-6.6s | Same `design` start and Q8 round; thumbnails on the Agents page of the same session are the cross-page step |
| 187 Remove image and image limits | composer-images:116 | TO-VITEST: design/ComposerImages.test.tsx, design/imageLimits.test.ts | Remove: ComposerImages.test.tsx:113,167; 10 limit: imageLimits.test.ts:54,64; "Max 10 images" line: ComposerImages.test.tsx:131. The server deletes the saved file (`fixture.sessionImages`): write a Go test in the session image route if none exists | - | Counts and a delete call |

### composer-images-upload.e2e.ts

| flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|
| 195 Upload states | composer-images-upload:20 | DELETE-DUPLICATE | design/ComposerImages.test.tsx:113 (uploading, failed with retry), :131 ("1 failed, 1 uploading" line), :147; agents/AgentComposer.test.tsx:295,309 (Send off while uploading or failed) | - | The flow steers uploads with route mocks; vitest mocks the same calls |
| 186 Upload failures | composer-images-upload:49 | DELETE-DUPLICATE | design/imageLimits.test.ts:31,47 (type by bytes, 20 MB), design/ComposerImages.test.tsx:181 (own reason per tile), design/ImageStrip.test.tsx:14,31; retry then send: AgentComposer.test.tsx:326. Reason texts "Too large, max 20 MB" and "Not a supported image type" live in `design/imageLimits.ts` | - | Refusals are client side |
| 192 Image draft | composer-images-upload:113 | DELETE-DUPLICATE | drafts.test.ts ("Upload cut off" case and cross-tab listener), design/ComposerImages.test.tsx ("Upload cut off"), design/DraftImages.test.tsx:8; the storage event listener is `webui/src/drafts.ts:36,82` | - | A `storage` event can be dispatched in jsdom |

## Totals per verdict

| verdict | flows |
|---|---|
| KEEP-E2E | 35 |
| TO-VITEST | 5 (97, 91, 241, 193, 187) |
| TO-GO | 0 |
| MERGE-INTO | 6 (154 L260, 155 L121, 156 L129, 156 L149, 189 L122, 194) |
| DELETE-DUPLICATE | 10 (104, 78, 149, 191, 185, 240, 118 missing PATH, 195, 186, 192) |
| total | 56 |

Why no TO-GO row: every server rule found already has a Go test (listed above). Where one
may be missing the replacement column says "write" or "check", so a later ticket decides.

Flow count effect if every verdict holds: 56 to 35 flows. Merges that also drop whole
server starts: design page group (154, 154, 155 design) saves 2 starts; design composer group
(93, 189 round, 194) saves 2; `agents-blocked` (156 L149 into 160) saves 1.

Trims that matter more than deletes (steps move to vitest, flow stays): 158 L287, 75 L26, 75 L190,
209, Bulk actions, 223. Together these are about 1900 lines of flow.

## Least-sure KEEP-E2E verdicts

1. 75 Tools in flight and Interrupt (agents-session:190). Almost every step has a vitest peer
   (AgentComposer.test.tsx:131, Composer.test.tsx:672, AgentChat.test.tsx popover, WorkingRow.test.tsx).
   Only "Interrupt really ends the fake's turn" and `/rename` on a Working session need the server. It
   may shrink to a 10-step flow, or move the rest.
2. Chords (chords:8). ChordHost.test.tsx has the layer rules, Leader in a field, confirm and rename
   chords. What jsdom cannot see is the box position, the platform chip with a real
   `userAgentData`, and `Esc` on a Working chat. The flow may reduce to those three.
3. Bulk actions (bulk:6). Server effects of Move, Hold, Stop and CLI-archive leaving the selection stay.
   The Archive page half (list order and fields equal to the CLI, detail page, `⋯` menu) looks like
   vitest plus one Go test on the archived list. The flow is 380 lines.
4. 209 Chat draft page (chat-draft:56). One 570-line journey. The real-layout parts
   (command menu follows a scrolling line, flips side, hides out of view, vi editor) are real
   geometry, but the Start, Remove and Rename steps look like vitest in ChatDraftPage.test.tsx.
5. 121 Codex error pause and 122 Codex design run (codex:239, codex:258). 121 may be
   server-pause rule (Go, `waitforfinish_codex_*`) plus a Retry button render. 122 is mostly footer label
   (DesignPage.test.tsx) plus a stats count (`designstats/codex_test.go`); the fake codex
   `$gx-design` round is the only thing left. Both could merge into 119 if one `codex-*` scenario
   gained their seeds.

Also flagged but not in the five: 154 L184 (the countdown deadline rule is server state and may belong
in a Go test), 158 L287 (half of it is card render), 223 (four servers).

## Findings and proposals across flows

- Three design-page flows on `agents-commands` can become one: 154 L184 hosts 154 L260 and 155 L121.
  Order: countdown steps first, auto-off Continue steps next, design-page command output, `/exit` last
  (it ends the session).
- Three flows start a `design` round and answer Q8: 93, 189 round, 194. 93 hosts the other two (note,
  two images, same session on the Agents page).
- 104 and 120 both click Override on a waiting verdict. Keep 120 (Codex run starts); the Claude gate
  rule is in `server/limits/usage_override_test.go`.
- The composer image upload flows (193, 187, 195, 186, 192) are all client logic with route mocks.
  `design/ComposerImages.test.tsx`, `imageLimits.test.ts` and `drafts.test.ts` already hold nearly every
  assertion. 189 L34 is the only image flow that needs the server (input file order).
- Several flows start more than one server (75 L26: three, 223: four, claude-login locked: five, 245:
  two). This is the part with the biggest CPU cost after the flow count.
- Gaps where a later ticket must write a test before the flow goes: 91 (shell wiring of `pruneDrafts`),
  241 (claim lines and "Not verified" in QuestionSheet.test.tsx), 187 (server delete of a removed
  session image), 97 (handoff model in the server), 156 L129 (alert for `!x` in ScreenModal.test.tsx),
  149 (escaped `<template>` description in `commandlist/claude_test.go`).
- No gx tool misbehaved and no two gx data sources disagreed. No follow-up was filed.

## Probe commands

No live probe, no Playwright flow and no test run was made. Facts came from reading files and from
`rg` and `fd` searches. The commands that built the counts and durations:

```sh
WT=<your worktree of this branch>
BRIEF="$HOME/.local/share/gx/brief"

# the ticket text
gx tickets show gx:e2e-cleanup/01

# flow count per file (56 in the 26 files)
rg -c "^\s*test\(" "$WT/webui/e2e" --glob "{agents-*,backlog,bulk,chat-draft,chat-images,check-lock,checks,chords,claim-cards,claude-login,cleanup,codex-v1,codex,composer-images-upload,composer-images}.e2e.ts"

# flow titles and lines
cd "$WT/webui/e2e" && rg -n "^\s*test\(" agents-*.e2e.ts backlog.e2e.ts bulk.e2e.ts chat-draft.e2e.ts chat-images.e2e.ts check-lock.e2e.ts checks.e2e.ts chords.e2e.ts claim-cards.e2e.ts claude-login.e2e.ts cleanup.e2e.ts codex-v1.e2e.ts codex.e2e.ts composer-images-upload.e2e.ts composer-images.e2e.ts

# durations: single-flow runs only, one line "<time> | <file:line:col > title>"
cd "$BRIEF" && for f in $(rg -l "^Running 1 test" *playwright.log); do
  t=$(rg -N -o -m1 "e2e/[a-z0-9-]+\.e2e\.ts:\d+:\d+ › .*" "$f")
  d=$(rg -N -o -m1 "1 passed \(([0-9.]+m?s)\)" -r '$1' "$f")
  [ -n "$d" ] && echo "$d | $t"
done | rg "agents-|backlog|bulk|chat-|check|chords|claim|claude-login|cleanup|codex|composer-images" | sort -u -t'|' -k2,2

# vitest and Go replacement search (examples)
rg -n "^\s*(it|test)\(" "$WT/webui/src/design/ComposerImages.test.tsx"
rg -l "Not verified" "$WT/webui/src" --glob "*.test.ts*"
rg -l "may not start with" --glob "*.go" "$WT/server"
rg -n "^func Test" "$WT/server/limits/usage_override_test.go"
```
