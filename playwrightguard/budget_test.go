package playwrightguard

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// maxFlows caps the number of Playwright flows. Every flow starts its own
// fixture server and Chromium, so the suite's run time grows with this number.
// Lower it whenever flows are removed (docs/plans/slim-e2e-suite.md aims for
// about 100). Raise it only with a reason in the commit, after trying vitest or
// a Go test (gx-only-e2es skill, "Write an e2e only when...").
// Composer image flows (+6): paste, drop and the file picker need real browser
// clipboard/drag events and a server round trip to the session's image dir,
// which jsdom tests cannot see.
// Cleanup flow (+1): the gear menu pages, the size scan, the unmerged-worktree
// removal on disk and the one-off's prompt need the real server and a git
// worktree on disk; component tests and server/cleanup tests cover each piece alone.
// Settings page flows (+2): config.json and project.json round trips through the
// real server (refused save, secrets never echoed, restart-needed, hand-written
// notifications block kept) and the 390px layout; SettingsPage.test.tsx covers each
// control alone but cannot see the files or the layout.
// Context badge flow (+1): the badge's live update, tooltip, Note placement and dark
// scheme on the Agents and Design pages need the server's transcript reads, SSE and
// a real browser; FooterLine.test.tsx and the server snapshot tests cover each part alone.
// Pause recovery tests (+7): the single "every pause reason recovers" flow was split into one
// parallel test per recovery (hung relaunch, live task, dirty worktree, Codex task, classifier
// outage, unreachable holder, process storm) so they run side by side with a short launch grace.
// Each needs a real pane, holder or process tree, which vitest and Go tests cannot stand in for.
// Dev mode flow (+1): the pill journey needs the scripted fake Vite over a real server round trip (SSE reload,
// the dev worker's unregistration in a real browser); the DevPill, DevPopover and settings row vitest tests
// cover each state alone.
// Bulk actions flow (+1): select, Move, Hold, Stop and the Archive confirm need a server round trip and real
// layout (the menu above the bar, the footer's width) that vitest cannot see; the select model, bar and page
// tests cover each rule alone.
// Chords flow (+1): split out of the Workspaces flow, which timed out at 120 s in the full run; both now fit
// their time limits with margin.
// Sidebar rows flow (+1): the Workspaces flow was still 64 s alone after the Chords split, over the
// 45 s slow limit; its self-contained sidebar-row block runs as its own flow.
// Workspaces touch flow (+1): Workspaces was still 58 s alone after the Sidebar rows split, so its narrow-width
// and footer half (swipes, 744px and 390px, New chat and New design, footer sizes) runs as its own flow.
// Schedules flow (+1): the menu entry, the list and page across fixture shapes, Run now against a real queue and
// a real delete need a server round trip and a real browser; vitest and Go tests cover each rule alone.
// Diff page flow (+1): the View diff link round trip over real git ranges, URL reload, real p/n keys, the phone
// layout, the virtualized scroll box and computed styles need a real server and browser; vitest covers each render alone.
// Hosted files wide flow (+1): the sandbox, the token redirect, the cookie, the hover card and the 30-odd link
// checks need a real server, a real iframe and real layout; vitest and Go tests (the route matrix in
// server/web/web_test.go, the detector tests) cover each rule alone but cannot see them together.
// Hosted files phone flow (+1): the bottom sheet needs the real (hover: none) media query, a touch tap and the
// clipboard in a real browser; FileLinkSheet.test.tsx (vitest) covers the sheet for a forced rule but cannot see
// the media query. It is its own flow because it needs a touch, 390px context the wide flow does not have.
// Model switch flow (+1): the picker needs the server's model query and its refresh on open, the relaunch the fake
// agent logs, the switch route's refusal and real keyboard focus; ModelPickerHost.test.tsx (vitest) covers each render alone.
// Verify finish block flow (+1): the pause after two refused finishes and Retry's fresh count need the
// server's finish path, a fake agent that keeps reporting finished and the recovery card in a real browser;
// ralphloop/finish_block_test.go and server/sched/launchtest/finish_block_test.go cover the rule alone.
// Rest screen flows (+2): the Break countdown and unlock are a real server round trip seen by two
// pages at once, and the part order and mascot size need real layout at 900px and 375px;
// RestScreen.test.tsx and the Go rest tests cover each rule alone but cannot see either.
// Task list flow (+1): the chat read from fixture transcripts and rollouts to the page, the same rows on the Design and
// Agents pages, a real clock ticking with no request, and layout at 390px need a real server and browser;
// WorkingCard.test.tsx (vitest) covers order, marks, formats, tick, details and command alone but cannot see them.
//
// Chat draft page flow (+1): the Start round trip to a new chat on the draft's exact model and effort, the redirect and
// the failed Start with its leftover worktree need a real server, the fixture's fake agents and a real page;
// DraftPage.test.tsx (vitest) and the Go Start tests cover each rule alone.
//
// Draft history popup flow (+1): the popup over the seeded lists needs a real server round trip, real layout at 1280 and 390px,
// real key handling (Leader then h) and a reload; the vitest and Go tests cover each rule alone.
//
// Initiative flows (+2): the Epics menu item, the list and its row links, the Initiative page in each state and the
// Milestone link between Epics cards, the Initiative page and the epic header need the server payload and navigation
// across pages; vitest pins every render alone.
// Epic PWA flow (+1): flow 2 ran near the 45 s slow limit with its PWA steps, so Force refresh and the cold open run
// as their own flow.
// Interrupt flow (+1): flow 75 ran over the 45 s slow limit under load, so the tools-in-flight and Interrupt steps run
// as their own flow.
// Delivery cards flow (+1): Copy needs the real clipboard, Dismiss across a second tab needs a real browser, and
// Show screen and the later good send need the fixture's fake agents; DeliveryCard.test.tsx covers each card alone.
// Question card flow (+1): the long title at 390px, the static button row and a One-off's Cancel need real layout and a
// real server, and flow 3 is near the 45 s slow limit; ActionCard.test.tsx covers each render alone.
// Answer page flows (+2): the footer outside the scroll, the history stack, a reload and the keyboard viewport need a
// real browser and a server round trip; AnswerForm.test.tsx and the route tests cover each rule alone.
// Waiting epic flow (+1): the real blocked-by-cycle refusal, the event stream moving the page, a reload-free hash
// navigation between Epic pages and the sidebar and cards reading one server state need a real server and browser;
// EpicPage.test.tsx covers the chips and picker alone.
// Worktree diff flows (+3): the real worktree on disk (status and index left untouched, the committed and uncommitted
// files, the stacked and paused bases), the server's snapshot and the Show diff action over the browser need a real
// fixture server; DiffPage.test.tsx and the server tests cover each piece alone.
//
// Subagent page flow (+1): the chat read from fixture transcripts, meta.json files and rollouts to the page, the journey
// across the Agents, Design and subagent pages with the browser Back button and a reload, a live file growth seen with
// no reload and layout at 390px need a real server and browser; SubagentPage.test.tsx, AgentsPage.sessionView.test.tsx,
// WorkingCard.test.tsx, ChatLog.test.tsx and the Go server tests cover each rule alone but cannot see them together.
//
// Nav buttons flow (+1): history moves, reload, three layouts, hover in WebKit and a touch tap need a real browser;
// component tests cover each rule alone.
//
// Nav keys flow (+1): real chord keys through history, focus, sidebar scroll and new tabs need a real browser;
// ChordHost and nextPrev tests cover each rule alone; split from Nav buttons for the time limit.
//
// Nav current row flow (+1): the last row across a reload, new tabs and a workspace switch need a
// real browser; nextPrev tests cover each rule alone.
//
// Working card states flow (+1): fixture transcripts to server to page, including a result appended to a subagent file;
// webui/src/design/WorkingCard.test.tsx renders given props and cannot see that.
//
// Working card shapes flow (+1): Codex rollouts and Claude fixture files through the server, and real path shortening
// at two widths; webui/src/design/WorkingCard.test.tsx renders given props in jsdom and sees neither.
//
// Working card height cap flow (+1): jsdom cannot see real layout and scroll.
//
// Working card pages flow (+1): a real server feeds one card to the Design and chat pages; SteppedPage.test.tsx and WorkingCard.test.tsx render given props.
//
// Subagent call with no record flow (+1): an old Codex rollout through the server to the chat read and two pages; no
// other flow starts that scenario shape, and the vitest and Go tests each see one half.
//
// Working card live updates flow (+1): a focus report starts the server's file watch and its SSE event reloads the
// card, also after a hide and show; focus.test.tsx, AgentsPage.subagent.test.tsx and the Go watch tests see one half.
//
// Dev build card flow (+1): the spec asks for flow A; card place, 390px layout, a held restart check, Dev mode and a
// checkout-less server need a real server and browser; RestartDialog.test.tsx covers each rule alone.
//
// Dev build run flow (+1): the spec asks for flow B; a real build that outlives the dialog and a reload, and two pages
// following it over SSE, need a real server and browser; the vitest tests cover each label alone.
//
// Dev build cancel flow (+1): the spec asks for flow E; stopping a real process group and the event moving the open
// dialog need a real server and browser; the vitest tests cover each status line alone.
//
// Dev build failure flow (+1): the spec asks for flow D; a real failed process, the log path the CLI reports and the
// 390px layout need a real server and browser; vitest covers the auto-open rules alone.
//
// Dev build success flow (+1): the spec asks for flow C; the check route running the binary after a real build and
// the unchanged server until the click need a real server; the vitest tests cover the ordering alone.
//
// Dev build off flow (+1): the spec asks for flow F; the install target check against a real server and the
// mismatch fixture shape; vitest covers the texts alone.
//
// Dev build changed checkout flow (+1): the spec asks for flow G; settings reloads and their events moving an open
// dialog during a real build need a real server; vitest covers each read alone.
//
// Option preview card flow (+1): a held hook call answered with a note, and the pane beside or under the options with no
// sideways scroll at 390px, need a real server and layout; Question.test.tsx and AgentChat.test.tsx run in jsdom.
//
// One-offs page journey flow (+1): live updates, paging, aged-out rows and the 390px layout need a real server and
// layout; OneOffsPage.test.tsx and the server/oneofflist tests cannot see them together.
//
// Map page flow (+1): live map updates, the archived image routes and the image viewer need a real server and browser,
// which the Map page vitest cases can't see.
//
// Epic order folds flow (+1): an outside change over a real server round trip, a reload, real keyboard focus and layout
// at 390px; EpicPage.test.tsx runs in jsdom and cannot see them.
//
// Workspaces manage flow (+1): Workspaces ran over the 45 s slow limit in full runs, so its Manage dialog, CLI
// changes and Sort half runs as its own flow.
//
// Judge journey flow (+1, "closes"): server round trips, SSE, the fake judge and restarts that vitest and Go tests
// cannot see together. Its "ready, Backlog and restart" half (+1) needs the same: the fake judge's ready
// and Backlog results across three projects, and a server restart with a hooked judge.
//
// Judge question and failure flow (+1, "questions"): the card, the answer paths, the grouped chat notice and a
// trunk change between question and answer need a real server, git and the fake judge together.
//
// Judge question and failure flow (+1, "failures and person actions"): Close from the ticket page, a claim and
// release, a hooked failure with Retry, a cancelled judge and Reopen each cross the browser, the server and the
// fake judge; the Go tests cover each rule alone.
//
// Ready epic flow (+1, "batching and waiting"): batches, size limits, the queue and an epic's wait come from the
// fake judge, the server's settings and queue, and the CLI together; tickets/readybatch tests the rule alone.
//
// Ready epic flow (+2, "Close and Move" at 1280px and on a phone): the buttons, the phone menu, the dialogs,
// the server's rewrite of tickets and blockers, and the repeat sighting cross the browser, the server, the CLI
// and the fake judge; the phone menu is a different layout and needs its own run.
//
// Source epic wait (+1): the wait of a follow-up for its source epic crosses the CLI, the server's
// epic merge and cancel, the fake judge, the Follow-ups page and the sidebar row; a Go test of the
// rule cannot see the page or the row.
//
// Judge board (+3): the board needs layout at two widths, live updates from the CLI (more results, a
// second Ready epic, a closed follow-up) and a journey over the Follow-ups, Epics and One-offs pages and
// the sidebar; vitest pins each component alone. One test per fixture shape and one for the sidebar
// and pages keep each under the time limit.
//
// Limits refresh (+1, "Refresh now"): the press crosses the refresh route, the reading events and the fake
// programs, and the browser renders the disabled, spinning icon; LimitsBlock.test.tsx only sees given props.
//
// Limits two tabs (+1): a press in one page must reach a second page over the events, which a component test
// cannot see.
//
// Limits refresh failures (+1): failed and hanging readings, the reading events and further server starts
// need the server and the fake programs; LimitsBlock.test.tsx only sees given props.
//
// Limits reading windows (+1): a reading that carries fewer windows must clear the stored rows through the
// server, which a component test cannot see.
//
// Codex v1 refusal (+1): the refusal round trip, the settings write and the relaunch together cross the
// browser, the server and the fake Codex; vitest pins the picker alone and cannot see them together.
//
// Claim cards (+1): the flow needs the fixture's fake agent and the server's round parsing to turn the
// findings round into cards and send the answer back; a Go test cannot see the page.
//
// Writer status (+1): real hand-ins and subagent transcripts have to reach the open page through the
// server with no reload, and the 390px form is real layout; vitest and the Go tests cannot see them.
//
// Quiet and failed writers (+1): the age comes from real subagent files and the open page has to read it
// again; the first writer flow has no time left for three more fixtures.
//
// Resume at Create tickets (+1): only a real server and agent show an ended session leading to a new one;
// the Go tests fake the session's end.
//
// Claude logout and recovery (+1): one real logout has to reach the toast, every page, the ticket agent, a
// chat's failure box and Retry, and the notifications after a recovery and a restart; vitest and the Go tests
// each see one of these alone.
//
// Claude web sign-in (+1): one sign-in process has to be shared by a reload and a second browser, die on cancel,
// expiry and a server restart, and leave nothing in browser storage; vitest fakes the server and the Go tests have
// no browser.
//
// Claude locked keychain and early warning (+1): the checks a person presses, the sign-in dialog over a locked
// keychain, and a hide that lives in one browser until its clock passes need real servers and two browsers;
// vitest fakes the server and the Go tests have no browser.
//
// Promote to Initiative (+1): an open Design page has to move on a real server event, with browser history behind
// it. DesignPage.promote.test.tsx, the Initiative page tests and the server tests each see one rule alone.
//
// Failed promote and Try again (+1): the notice follows server state across pages, and Try again crosses the
// web, the server and the saved copy. The notice component test and the server tests each cover one rule alone.
// A second flow, not more steps in the promote journey, keeps each under the slow limit.
//
// Spend limit tray, strips and hold (+3): the flow needs a real server round trip, a reload and a 390px layout,
// which the Vitest and Go tests of the tray, strips and hold cannot see together. Three tests keep each under
// the slow limit.
//
// Spend history (+1): the popup chip and the two Stats cards need the real stats and summary round trip and a
// 390px layout, which the Vitest tests of the chip and cards cannot see.
//
// Slices on the wire and the web (+1): flow 251 needs a real server round trip for the CLI wire, an Initiative page
// and blocker picker in a real browser, and a ticket event that updates an open page. The Go wire tests and the
// vitest tests of the Initiative page, map header and Design page each cover one part alone.
//
// Slice links of a split Design (+1): flow 252 needs a real split publish, a click through to the Slice page and a
// 390px layout, which the component test and the Go tests cannot see together.
//
// Archived pages of a split Design (+1): flow 253 needs a real cancel and archive, then navigation across three
// archive pages, which the component test and the Go test cannot see together.
//
// Spend page flows (+6): flows 254 to 259, one per spend-page shape that needs its own server. The vitest tests
// (SpendPage, SpendChart, SpendCoverage, SpendGroup) cover what the page renders for given props, and the Go tests
// cover the read. They cannot see the real read through the server, the URL write and the reload of the group
// picker, or the layout at 390 px.
//
// Spend previous windows (+1): flow 260 needs the real step read through the server, the URL write, a reload of a
// step URL and the group picker keeping the step, which the vitest and Go tests cannot see together.
//
// Spend custom range (+1): flow 261 needs the typed From and To, the URL and reload, the real range read with a
// seeded gap, and the group picker keeping the range, which the vitest and Go tests cannot see together.
//
// Environment variables, global (+1): the config.json round trip, the server's refusals and a value cut at 390px
// need a real server and browser; SettingsRow.test.tsx covers each state alone.
//
// Environment variables, project (+1): the project file round trip, the duplicate refusal and the removal of an
// empty agents.env key need a real server; the component tests fake the server and cannot see the file.
//
// Environment variables reach agents (+1): the three launch paths (queue agent, chat, merge-conflict agent) need a
// real built server and real launches; the server tests of each launch ticket run one path at a time.
const maxFlows = 232

var flowStart = regexp.MustCompile(`(?m)^\s*test\(`)

func TestFlowBudget(t *testing.T) {
	files, err := filepath.Glob("../webui/e2e/*.e2e.ts")
	if err != nil || len(files) == 0 {
		t.Fatalf("no flow files found: %v", err)
	}
	total := 0
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		total += len(flowStart.FindAll(src, -1))
	}
	if total > maxFlows {
		t.Fatalf("%d e2e flows, budget is %d. Cover the new check with a vitest or Go test, or add it as a step in an existing flow. Load the gx-only-e2es skill (.claude/skills/gx-only-e2es/SKILL.md).", total, maxFlows)
	}
}
