# e2e cleanup 05: triage of spend-limit, spend, stats-sections, stats, subagent-page, task-list, ticket-writers, united, vi-editor, workspaces-manage, workspaces-touch, workspaces

Ticket: `gx:e2e-cleanup/05`. Worktree base: `d8a82a716`. 40 flows (`^\s*test\(` in the 12 files under `webui/e2e`).

Rules used: `.claude/skills/gx-only-e2es/SKILL.md` (a flow needs a real server round trip, real browser layout or a
journey across pages) and the table format of `docs/plans/slim-e2e-suite/triage-1.md`. Each verdict is a proposal that a
later ticket proves. No flow was run.

Paths: vitest files are relative to `webui/src`. Go files are repo-relative. "fixture Go test" means a test under
`testutil/gxfixture` that starts the same fixture scenario and shape the flow starts and reads the real server.

## Totals

| verdict | flows |
|---|---|
| KEEP-E2E | 24 |
| TO-VITEST | 0 |
| TO-GO | 0 |
| MERGE-INTO | 3 (spend-limit strip, 217, 127) |
| DELETE-DUPLICATE | 13 (255, 256, 257, 258, 259, 261, 262, 221, 218, 220, 252, 243, 18) |
| total | 40 |

- The suite goes from 40 to 24 flows (16 removed or merged). `maxFlows` in `playwrightguard` drops by 16.
- No flow is a plain TO-VITEST or TO-GO. In every file, an earlier ticket already wrote the vitest test for the render and
  a fixture Go test for the server half. What is left in those flows is the same check a second time.
- Of the 24 KEEP-E2E, 6 (184, 208, 206, 16, Workspaces, 242) are long journeys with steps that should move out when the
  flow is trimmed. See "Trim notes".

## Triage table

Duration: wall time of the latest one-flow run in `~/.local/share/gx/brief/*-playwright.log` (it includes the fixture
start and any rebuild). "none" means no one-flow run of it is in the logs (the logs hold only whole-run times for the
bigger runs, see Probe commands).

| # | flow | file:line | verdict | replacement status | duration | reason |
|---|---|---|---|---|---|---|
| 1 | 249. Spend limit: tray | spend-limit.e2e.ts:26 | KEEP-E2E | UI rules covered: usage/LimitsTray.test.tsx:77-127 (barFill, C bar), usage/SpendBlock.test.tsx; server: limitsflows/spendlimit_test.go (shapes, control file). Nothing covers refresh click then a failed read keeping the amount, nor the gx line under the row | 37.0s | Real server round trip: the control file steers the next reading, the Refresh button posts, a failed read keeps the amount; a real box-order check |
| 2 | 249. Spend limit: strip | spend-limit.e2e.ts:66 | MERGE-INTO 249 "tray" (spend-limit.e2e.ts:26) | Render and dismissal: usage/SpendStrips.test.tsx:65-171 (amounts, close, stays hidden after remount, new limit returns it). Settings Warn below save: no vitest names it, so keep that step | 32.0s | Same fixture scenario and shape (`spend-limit`, `low`). Add the strip, dismissal-across-reload, Warn below save and 390px steps to the tray flow after its first part |
| 3 | 249. Spend limit: hold | spend-limit.e2e.ts:114 | KEEP-E2E | Verdict text: verdict.test.tsx:87; strip text: SpendStrips.test.tsx:124-143; server: limitsflows/spendlimit_refused_test.go:41,72,85. Gap: the Override click from the ticket page | 29.0s | Real queue verdict from the server and an Override button that changes the server hold, seen on two pages |
| 4 | 254. Spend page: cards, bars, limit line, group picker and phone | spend.e2e.ts:39 | KEEP-E2E | Cards, legend, limit line, marks, tooltip, picker: stats/SpendPage.test.tsx:19-97, SpendGroup.test.tsx:35-82, SpendChart.test.tsx, SpendLimitChart.test.tsx, spendBars.test.ts. Server: server/stats/spend_internal_test.go, limitsflows/spendpage_test.go:35 | 25.2s | Keep one Spend flow for what jsdom cannot see: the journey from the Stats switcher, the 2px bar hover tooltip, and the 390px layout (no sideways scroll, label beside the picker). Cut the text checks of cards and legend |
| 5 | 255. Spend page: Codex 5-hour window | spend.e2e.ts:161 | DELETE-DUPLICATE | stats/SpendPage.test.tsx:68 ("a Codex 5-hour window gives its card and no such line"); server window set: limitsflows/spendpage_test.go:35 (shape `codex-5h`) | 4.7s | Same two assertions, already covered on both sides |
| 6 | 256. Spend page: lost 5-hour limit | spend.e2e.ts:169 | DELETE-DUPLICATE | stats/SpendPage.test.tsx:62 (weekly-only prints the no 5-hour line, no 5-hour card); limitsflows/spendpage_test.go:35 (shape `lost-limit`) | 4.2s | Same |
| 7 | 257. Spend page: fresh machine | spend.e2e.ts:177 | DELETE-DUPLICATE | stats/SpendPage.test.tsx:74-78 ("No limit readings yet for Codex", no card); limitsflows/spendpage_test.go:35 (shape `fresh-machine`, no windows) | 3.1s | Same |
| 8 | 258. Spend page: windows not open yet | spend.e2e.ts:185 | DELETE-DUPLICATE | stats/SpendCoverage.test.tsx:113-140 (the four "next window starts with your next message" texts, no chart); limitsflows/spendpageedge_test.go:34 (`wantNotOpen` for all four windows) | 11.1s | Same |
| 9 | 259. Spend page: coverage gaps | spend.e2e.ts:206 | DELETE-DUPLICATE | stats/SpendCoverage.test.tsx:61-105 (bands, overlay, "Spend may be incomplete", "Includes 1 partial day", at least); limitsflows/spendpageedge_test.go:64 (day states from the real fill); server/stats/spend_internal_test.go:248 | 5.1s | Same |
| 10 | 262. Spend page: previous windows | spend.e2e.ts:238 | DELETE-DUPLICATE | stats/SpendPage.test.tsx:97 (Previous, Next, Current in the URL beside group) and :134 (a URL with a step loads it); Reset early: SpendLimitChart.test.tsx:63; server: spend_internal_test.go:277-373, limitsflows/spendpagehistory_test.go:26,81,99 | none | Every step is covered. The flow also walks the CLI to find the oldest day, which the Go history tests already do |
| 11 | 261. Spend page: custom range | spend.e2e.ts:330 | DELETE-DUPLICATE | stats/SpendPage.test.tsx:144,175 (From and To in the URL, reload, one card per harness), :166-181 (no Codex spend, Daily bars); spendBars.test.ts:71 (the three errors); server/stats/spend_range_internal_test.go:61-151; limitsflows/spendpagerange_test.go:11 | 4.4s | Every step is covered. Gap to check: a real `type=date` input `fill()`; SpendPage.test.tsx:144 uses `fireEvent.change` |
| 12 | 260. Stats section switcher: URLs, Pinned, shared params and phone | stats-sections.e2e.ts:35 | KEEP-E2E | Sidebar and picker entries, unknown slug, param carry, one fetch: stats/StatsPage.test.tsx:1046-1122; pins: stats/StatsPins.test.tsx; pins POST over a second page: stats.e2e.ts 184 | 9.6s | Keep for the real browser Back after a replaced route and the sidebar-to-dropdown switch at 390px (media query). Drop the Pinned and one-request steps (vitest and 184 hold them) |
| 13 | 184. Live token ledger (and 182. Stats limit burn, phone) | stats.e2e.ts:62 | KEEP-E2E | Claude Agent groups tooltips and pie: stats/StatsPage.claude.test.tsx and StatsPage.test.tsx:274-306; Include dev and perf tabs: StatsPage.test.tsx:500-700; launch card: StatsPage.test.tsx:470-492; pins: StatsPins.test.tsx; Go: limitsflows/tokensspend_test.go:16, statspage_claude_test.go | 36.8s | Needs a real server: appended transcripts reach the collector, the browser's own web-vitals beacons, a second page sharing pins, and real grid layout at 4 widths. Trim: the Claude Agent groups block (about 130 lines) and the Launch block move to vitest/Go |
| 14 | 57. Stats, Grilling and Design sections, phone and wide | stats.e2e.ts:576 | KEEP-E2E | Card render: stats/DesignStats.test.tsx, StatsPage.test.tsx:364; layout columns and rows have no jsdom test | 4.7s | Real column and row layout of the Design boxes at 390px and 1440px; no overflow |
| 15 | 216. Subagent page | subagent-page.e2e.ts:51 | KEEP-E2E | Rules alone: agents/SubagentPage.test.tsx, AgentsPage.subagent.test.tsx, design/WorkingCard.test.tsx:129-168, design/ChatLog.test.tsx:636-664; server: testutil/gxfixture/subagents_test.go:47, server/sessions/chat/subagent*_internal_test.go | 20.8s | Journey across Agents, Design and subagent pages with Back and reload, a live file growing, back-link origin in real URLs, 390px layout |
| 16 | 222. Working card live updates | subagent-page.e2e.ts:349 | KEEP-E2E | Go: server watch tests; vitest: AgentsPage.subagent.test.tsx (one half each) | none | Real SSE: the focus report makes the server watch the file; hidden then shown; the card reads the file again |
| 17 | 221. Subagent call with no record | subagent-page.e2e.ts:417 | DELETE-DUPLICATE | design/ChatLog.test.tsx:664 and agents/AgentChat.test.tsx:765 (`Agent · …` line with no link); server/sessions/chat/codexchild_internal_test.go:174,193 (no_record state); testutil/gxfixture/subagents_test.go:464 (`TestSubagents_OldCodexCall`) | none | State comes from the server (Go, fixture test), render from vitest. The flow only joins the two and asserts the same strings |
| 18 | 208. Task list | task-list.e2e.ts:31 | KEEP-E2E | Order, marks, tick, details: design/WorkingCard.test.tsx:98-323; ring colour: epics/ring.test.ts, design/DesignPage.test.tsx; group lifecycle: Go chat tests | none | Real round trip from transcripts to the card on two pages, a live clock with no request meanwhile, SSE flips the Design ring and card without reload, 390px. Trim: the single-task, Codex and old-Codex tails are render plus server reading (WorkingCard.test.tsx, subagents_test.go:357) |
| 19 | 217. Working card states | task-list.e2e.ts:257 | MERGE-INTO 222 "Working card live updates" (subagent-page.e2e.ts:349) | Rows, links, done tone, no-task header: design/WorkingCard.test.tsx:77-190; server: subagents_test.go:47 (`card-two-running`, `card-no-tasks`, `card-one-subagent`) | none | Only the last step needs the browser: a result appended to the subagent file drops the row's call line. Add it as a step in 222 (same `subagents` scenario, same file-append helper). Drop the rest |
| 20 | 218. Working card shapes | task-list.e2e.ts:313 | DELETE-DUPLICATE | Codex child call: subagents_test.go:357-431 and server/sessions/chat/codexchild_internal_test.go:108; string-flag link: WorkingCard.test.tsx:157 and subagents_test.go:189; long file path cut at 390px: flow 216 step 8 (subagent-page.e2e.ts:254) | none | Every case has a Go fixture test and a vitest test; the layout case repeats 216 step 8 |
| 21 | 220. Working card pages | task-list.e2e.ts:364 | DELETE-DUPLICATE | design/ChatLog.test.tsx:298 (header "Working: Resolve tickets · …" on the Design page); WorkingCard.test.tsx:56,98-168; testutil/gxfixture/cardpages_test.go; flow 208 already loads the same card on the Design and Agents pages | 3.5s | Same card on two pages; 208 asserts rows and the Working status on both |
| 22 | 219. Working card height cap | task-list.e2e.ts:436 | KEEP-E2E | none possible: the comment names scroll and cap, which jsdom has no layout for | none | Real layout: the 40% cap, scrolling rows, header stays in view, no sideways scroll |
| 23 | 242. Ticket writers' status | ticket-writers.e2e.ts:148 | KEEP-E2E | Cards, totals, links, phone: design/WriterStatus.test.tsx:148-395; question view: WriterStatus.test.tsx:445-537; Go: testutil/gxfixture/ticketwriters_test.go:32-262 | 24.9s | Real `tickets draft`, `draft submit` and `publish` runs must reach an open page and a second tab with no reload (flow fails on reload) |
| 24 | 244. Resume a Design at Create tickets | ticket-writers.e2e.ts:430 | KEEP-E2E | Go fakes the session end (the flow's own comment) | 32.5s | Restart, a real agent session ending and a new one leading; the old session found still running |
| 25 | 252. Slice links of a split Design | ticket-writers.e2e.ts:481 | DELETE-DUPLICATE | design/WriterStatus.test.tsx:245,247 (Slice link, also on a phone); ticketwriters_test.go:262 (`split` shape); the 390px no-sideways check repeats 242 step 5 | none | The link is a plain hash anchor; the click and Back add nothing the href test misses |
| 26 | 243. Ticket writers that failed, wait or run on Codex | ticket-writers.e2e.ts:501 | DELETE-DUPLICATE | design/WriterStatus.test.tsx:199 (failed), :249 (waiting), :266,303 (quiet minutes by fake timer), :165 (call); ticketwriters_test.go:161,186,210,276 (`failed`, `waiting`, `codex`, `main` shapes) | 23.9s | Each state has a Go test of the server reading and a vitest of the card; the clock step is a fake timer in both |
| 27 | 16. Needs you (+63, 28, 29, 30) | united.e2e.ts:27 | KEEP-E2E | Cards and sections: epics/EpicCard.test.tsx, EpicsPage tests (named in the flow's own comment); Go: testutil/gxfixture/designflows/united_test.go | 9.8s | Real SSE as the CLI queues, holds, pauses and flips AFK; a fake `gh` PR flow; two cards on one row at 1400px. Long: see Trim notes |
| 28 | 18. Joined card | united.e2e.ts:202 | DELETE-DUPLICATE | server/epics/epicflows/joinedcard_test.go:35,110,341 (one card, phase words, link target); epics/EpicCard.test.tsx:42,221,806,1096 (status words, View map); epic/EpicPage.test.tsx:185,278 (Open design / Open implementation epic) | 21.6s | Server joins the pair (Go); the card words and page buttons are render (vitest). The live update by CLI is the generic epic-list SSE, which flow 16 already shows |
| 29 | 124. Cmd-Enter in the agent composer's editor closes it and sends; in a Working session the first Esc leaves insert mode and the second opens the interrupt confirm | vi-editor.e2e.ts:83 | KEEP-E2E | UI half (open key, Cmd-Enter in the field): ui/expandable-text/PromptBox.test.tsx:322 area; Escape engine: CodeEditor.vim.test.tsx:239 | none | Only flow with a real prompt round trip (`gx agents chat` shows the text) and the Working-session Esc through the real page |
| 30 | 123. 1280px mouse: a 860 by 680 modal; mode text left of the footer; Cmd-K over it; 1280px touch is at most 680px high | vi-editor.e2e.ts:123 | KEEP-E2E | Bar and parts: ui/expandable-text/LargeEditor.test.tsx:78-174 | none | Real computed modal size, x-order of mode text and footer, touch context height |
| 31 | 125. 390px: j moves one screen line inside a wrapped paragraph; a click resets the column j keeps | vi-editor.e2e.ts:204 | KEEP-E2E | Other motions: CodeEditor.vim.test.tsx:148-211 | 43.3s | Needs real line wrapping and click coordinates (jsdom has no layout) |
| 32 | 126. Escape in the editor over the question sheet closes neither | vi-editor.e2e.ts:288 | KEEP-E2E | design/QuestionSheet.test.tsx and ui/question-sheet/Question.test.tsx cover the sheet alone; the flow's own comment keeps it for the whole design page | none | Which layer takes Escape with the editor over the Questions view; also one start of the `design` fixture. Least sure, see below |
| 33 | 126. Tab and Shift-Tab never leave the editor; Tab leaves no tab character; touch cycles editor, Esc, Done | vi-editor.e2e.ts:315 | KEEP-E2E | CodeEditor.vim.test.tsx has no focus-order test | none | Real keyboard focus order, on a mouse and a touch context |
| 34 | 126. Escape closes the start-over popover, focus returns to its button, and the editor over it keeps both open | vi-editor.e2e.ts:375 | KEEP-E2E | ticket/ActionCard.test.tsx and shell/ConfirmHost.test.tsx mention Start over (not read line by line); none was found for Escape with the editor layered over it | none | Layered dialogs, real focus return and a real backdrop click. Least sure, see below |
| 35 | 127. flipping the setting with the editor open shows and hides vi at once | vi-editor.e2e.ts:407 | MERGE-INTO 206 "Inline vi box and big prompt box" (vi-editor.e2e.ts:463) | In-editor flip keeps text and selection: CodeEditor.vim.test.tsx:268; vi off: LargeEditor.test.tsx:167 | none | The second-page switch check is a server setting round trip; 206 already turns vi on and off through the same menu. Add the second page and the open-editor flip as steps there; drop the separate `design-working` start |
| 36 | 206. the Message box is a vi editor with a mode pill; Leader b doubles it in every page; Cmd-G hands it to the large editor and back; vi off gives the textarea back | vi-editor.e2e.ts:463 | KEEP-E2E | Modes and motions: CodeEditor.vim.test.tsx:62-259; big prompt store: ui/expandable-text/bigPromptStore.test.tsx; PromptBox.test.tsx | none | Real focus ring, the box height after Leader b, a second page opening already big, a touch context, Cmd-Enter sending. Trim: the pill-mode steps are in CodeEditor.vim.test.tsx |
| 37 | 207. n and p stay text in INSERT; Esc keeps or leaves the box without closing the view; a text answer's Esc lands on its row and Cmd-Enter sends | vi-editor.e2e.ts:702 | KEEP-E2E | ui/expandable-text/PromptBox.test.tsx and design/QuestionSheet.test.tsx (the flow's own comment says they cannot see real focus or the server answer) | none | Real focus after Esc and a real answer round trip to the server |
| 38 | Workspaces | workspaces.e2e.ts:8 | KEEP-E2E | Switcher: shell/WorkspaceSwitcher.test.tsx:101-175; row actions: workspaces/itemActions.test.tsx, sidebarModel.test.ts, nextPrev.test.ts; Go: server/epics/epicflows/workspaces_test.go | 45.3s | Two browser contexts follow server moves with no reload, real Alt+Shift keys, Cmd-K jump dialog, submenu position, CLI creates and moves |
| 39 | Workspaces touch | workspaces-touch.e2e.ts:9 | KEEP-E2E | none for swipes and footer sizes | 36.1s | Real touch swipes, 744px and 390px shells, focus after a menu closes, footer box sizes |
| 40 | Workspaces manage | workspaces-manage.e2e.ts:6 | KEEP-E2E | Manage dialog (order, rename, reorder, delete naming drafts): shell/ManageWorkspaces.test.tsx:29-196 | none | CLI changes reach the open page with no reload; Sort per workspace follows the CLI; focus stays on a row while the order flips; "." opens a row menu. Trim: the dialog steps are in ManageWorkspaces.test.tsx |

## Trim notes

These are the KEEP-E2E flows whose steps a later ticket should cut or move. They do not change the verdict.

- 184 (`stats.e2e.ts:62`): the Claude Agent groups block (tooltips, pie share, Week/Day, project, range) is chart render
  from `claude_usage`; move it to `stats/StatsPage.claude.test.tsx`. The Launch block is `StatsPage.test.tsx:470`. Keep the
  transcript append, web-vitals beacons, second-page pins and the layout loop.
- 208: the single-task, Codex and old-Codex tails (`task-list.e2e.ts:215-258`) are covered by WorkingCard.test.tsx and
  `subagents_test.go:357`.
- 16: the filter, the dirty-trunk action labels, the section header text and the ⋯ menu are EpicsPage and EpicCard tests.
  Keep the SSE steps (queue remove/add, hold, AFK, pause) and the `gh` PR flow.
- 206: keep the layout, focus-ring, second-page and touch steps. Drop the INSERT/NORMAL/VISUAL pill steps.
- Workspaces: the Manage steps and the Hold menu text are vitest (ManageWorkspaces.test.tsx, itemActions.test.tsx).
- 242: after 243 and 252 go, 242 keeps one start per shape only for `planning`, `writing`, `published`, `question`.

## Least sure KEEP-E2E verdicts

1. 126 "Escape in the editor over the question sheet closes neither" (`vi-editor.e2e.ts:288`). triage-1 gave this
   TO-VITEST. A vitest that renders `QuestionSheet` with the large editor open and fires Escape could prove the routing.
   The flow's comment says the whole design page is needed. A ticket should try the vitest first.
2. 126 "Escape closes the start-over popover, focus returns..." (`vi-editor.e2e.ts:375`). Layered dialogs and focus return
   might hold in jsdom. The backdrop click on the right edge needs real layout, so a part may stay.
3. 260 "Stats section switcher" (`stats-sections.e2e.ts:35`). Most steps already have vitest twins. Only the real Back
   after a replaced route and the dropdown at 390px are unique. It could join 184 (same `limit-burn` scenario) as steps.
4. 249 "Spend limit: hold" (`spend-limit.e2e.ts:114`). The verdict text, the strip text and the server hold all have tests.
   Only the Override button click through the real page is left. Could be a vitest on the ticket verdict with a mocked fetch.
5. 57 "Stats, Grilling and Design sections, phone and wide" (`stats.e2e.ts:576`). The column and row ranks come from
   `getBoundingClientRect`; if the grid is a CSS rule that a vitest can read from the style, it could move. Also a
   candidate to join 184's layout loop if the `design-stats` data can be seeded into `limit-burn`.

Also close to the line: 16 (long, mostly vitest steps) and 254 (one Spend flow stays only for hover and 390px layout).

## Probe commands

No live probe ran. The duration column and the coverage claims come from reading files and logs.

Setup and the worktree:

```sh
SCRATCH=/private/tmp/claude-501/s/756003213539/scratchpad
git -C /Users/david/dev/gx/e2e-cleanup-design worktree add -b research/e2e-cleanup-05 $SCRATCH/wt-05 HEAD
```

Flow list (every `test(` in the 12 files):

```sh
cd $SCRATCH/wt-05
rg -n '^\s*test\(' webui/e2e/{spend-limit,spend,stats-sections,stats,subagent-page,task-list,ticket-writers,united,vi-editor,workspaces-manage,workspaces-touch,workspaces}.e2e.ts
```

Durations: the brief logs print only a whole-run time (`N passed (12.1s)`), so the figure is the latest log of a run
of exactly one flow (`Running 1 test`). The titles are the flow titles with the line numbers dropped:

```sh
cd ~/.local/share/gx/brief
for f in $(rg -l '^Running 1 test' *-playwright.log); do
  t=$(rg -N -o '\[1/1\] \[chromium\] › e2e/[a-z-]+\.e2e\.ts:[0-9]+:[0-9]+ › .{0,60}' $f | head -1 | cut -c22- | sed -E 's/:[0-9]+:[0-9]+ ›/ ›/')
  d=$(rg -N -o '1 passed \(([0-9.]+m?s)\)' -r '$1' $f | head -1)
  [ -n "$t" ] && [ -n "$d" ] && echo "$f|$t|$d"
done | rg 'e2e/(spend-limit|spend|stats-sections|stats|subagent-page|task-list|ticket-writers|united|vi-editor|workspaces-manage|workspaces-touch|workspaces)\.e2e' | sort \
  | awk -F'|' '{last[$2]=$3 " (" substr($1,1,8) ")"} END{for(k in last) print k " => " last[k]}' | sort
```

Coverage checks used (each hit was opened and read):

```sh
cd $SCRATCH/wt-05
rg -n '^\s*(it|test|describe)\(' webui/src/stats/Spend*.test.tsx webui/src/usage/*.test.tsx webui/src/design/WriterStatus.test.tsx
rg -n '^func Test' testutil/gxfixture/limitsflows/spendpage*_test.go testutil/gxfixture/ticketwriters_test.go testutil/gxfixture/subagents_test.go
rg -n '^func Test' server/stats/spend_internal_test.go server/stats/spend_range_internal_test.go server/epics/epicflows/joinedcard_test.go
```

After the push, the worktree is removed and the branch is kept:

```sh
git -C /Users/david/dev/gx/e2e-cleanup-design worktree remove $SCRATCH/wt-05
```

No gx tool misbehaved, and no two gx data sources disagreed. One gap: the brief logs have no per-flow durations for a full
run, so most flows show "none". No follow-up filed.
