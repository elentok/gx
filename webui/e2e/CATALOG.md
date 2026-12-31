# Web e2e flow catalog

Layout rule: a flow entry is a short title line (number and title) followed by wrapped sub-bullets, one per step or
clause. No line is longer than 120 characters; `playwrightguard` checks it.

Run the suite with `make web-e2e`. Run single flows with `gx brief -C webui playwright <file> <flow numbers>`.
`pnpm run e2e -- <filter>` is unreliable: the filter can be dropped and every flow runs.
Each flow starts its own fixture server (`testutil/gxfixture`), opens the `web_url` once, already
signed in: the fixture finishes the web setup and `fixture.ts` adds the `cookie_name` cookie to the browser. The
`web-setup`, `web-login` and `web-logins` scenarios start signed out or with extra web logins. `nextTotpCode()` returns
a code for a new TOTP step, and `start(scenario, { config: { "server.web.totp": "false" } })` runs without TOTP. It
never reloads the page unless the flow declares it (`reloads: n`). The suite fails if a page reloads more than declared.
Service workers are blocked by default (a worker's answers bypass `page.route`); `epics.e2e.ts` allows them with
`--ignore-certificate-errors` for the PWA steps of flow 2, because a worker does not register against the fixture's
untrusted root. The `mixed` scenario also starts a fake push service (`testutil/gxfixture/pushcapture`, a loopback HTTP
server), sets the contact email, and lets the server accept its `http:` endpoint through the test-only
`GX_PUSH_ALLOW_HTTP_ENDPOINTS` env var. Three Output fields reach the flow: `push_service_url` (a subscription endpoint
is `<url>/push/1`), `push_control` and `push_capture`. The service answers 201 unless the control file holds a status
number; `fixture.failPush(status = 500)` writes it, `fixture.pushOk()` removes it, and `fixture.pushRequests()` reads
one line per request (TTL, Urgency, Topic, Authorization present, body length; never the body).

The `limits-timed` scenario runs the reading fakes of `testutil/readfake` as `claude` and `codex`, with a 2 second
reading timeout. `--shape` takes `fresh` (default), `no-number`, `fail-claude`, `fail-both`, `no-codex`, `plus`,
`hang` or `high` (the Claude weekly reading answers 90). The reading interval is 30 minutes (off in `no-number`) unless
`--limits-read-interval <duration>` sets it.
Rewrite `limits_timed.control_file` by temp file plus rename to change the next reading; `limits_timed.launch_log`
gets one JSON line per reading.

The `closed-chats` scenario is `mixed` plus six closed chats, newest first. The fake Claude and Codex can resume.
The two Stopped chats sit in the `closed chats` Workspace, which is not active, so the sidebar matches `mixed`.
A live, actionable chat `fix-login` sits there too: it opens the Remove dialog and is not listed in Closed chats.
Only chats 1 and 2 hold "cookie" in their messages, and none holds "zebra".

1. "Fix the login redirect loop": Removed, Claude, `demo`, folder gone, two conversations.
2. "Why is the disk strip flickering?": Stopped, Codex, `demo`.
3. "Plan the newsletter archive page": Removed, Claude, `website`, folder exists.
4. "gx-1": Removed, Claude, `dotfiles`, no conversation file.
5. "Rename the theme tokens": Removed, Claude, `old-site`, which is not a registered project.
6. "Try the new fish prompt": Stopped, Codex, `dotfiles`, folder gone.

- **282. Restore a removed chat** (`closed-chats.e2e.ts`; scenario `closed-chats`)
  - Epics menu > Closed chats, search "cookie", open "Fix the login redirect loop", Restore, create a worktree in the
    folder dialog. The running chat shows the old messages and is in the sidebar; Closed chats no longer lists it.

The `spend-limit` scenario is a gateway machine: a scripted `claude` answers `/usage` with a Spend limit text and no
usage report, acts as the normal fake claude otherwise, and no `codex` is on PATH (do not pass `--hide-codex`).
`--shape` takes `low` (default, $215.13 of $250.00, monthly, resets in 12 days), `hold` (100%),
`past-reset`, `no-period` (no period, no reset), `no-limit` (the `Spend (UTC):` text, no stored limit) or
`history`: as `low` plus a daily sample from D-15 to D-1 at 12:00 and today's (today $8.33, yesterday $21.00,
so the chip reads "▼ $8.33 vs $21.00"; 7-day average $10.09; the forecast runs out before the reset; `no-period`
has the same samples with no reset; it can stop and start the server through `migrate_dir/server`) or
`refused`: the limit at 100% and `demo:limited-epic/01` refused and held as rate-limited, with
`demo:waiting-epic/01` waiting on the spend verdict (its reset is 6 hours ahead, so only the server can release
it). `refused` also prints `prompt_log` (a JSON line per prompt a session gets) and `refuse_file` (while it exists,
the session refuses its next prompt again; without it, the prompt finishes the ticket).
Each starts with one reading made at start and gx spend of $4.82 today; the reading timer is off.
The gateway-period shapes seed stored samples (some also Claude and Codex records, imported at start) for the gateway
card on the Spend page:

- `gateway-weekly`: weekly $20 of $50, three samples this week.
- `gateway-daily`: daily $5 of $10, 15-minute bars.
- `gateway-euro`: daily € 5 of 10, no share.
- `gateway-used-zero`: weekly $0 of $50, no share.
- `gateway-past-reset-no-reading`: the weekly reset passed a day ago and no reading came since.
- `gateway-limit-raised`: the limit went from $50 to $100 inside the period, no early reset.
- `gateway-early-reset`: used drops with the reset time unchanged, so one "Reset early" mark.
  - Seeds Claude records, as `gateway-groups` does.
- `gateway-last-sample-before-reset`: the previous weekly period's last sample is days before its reset.
  - Seeds Claude records, as `gateway-groups` does.
- `gateway-moved-reset-late-sample`: the reset moved later, and a sample of the old period came after the new start.
  - Seeds Claude records, as `gateway-groups` does.
- `gateway-reset-31st`: monthly reset on 2026-03-31 UTC (a fixed past date); the period is Feb 28 to Mar 31.
  - Seeds Claude records on fixed UTC dates before, inside and after the period.
- `gateway-dst-month`: monthly reset on 2026-11-01 UTC (a fixed past date); the period is Oct 1 to Nov 1, 744 hours.
  - Seeds Claude records on fixed UTC dates before, inside and after the period.
- `gateway-period-no-reset`: a stored limit with a period and no reset time, so no card.
- `gateway-reset-no-period`: a stored limit with a reset time and no period, so no card.
- `gateway-no-limit`: the `Spend (UTC):` text and no stored limit, so no card.
- `gateway-mixed-symbol`: € samples, then $ samples in the same period.
- `gateway-monthly`: the current monthly period only, with three samples.
- `gateway-monthly-past`: as `gateway-monthly` plus a past monthly period with three samples.
- `gateway-monthly-gap`: the past monthly period has two early samples, then 18 days of silence.
- `gateway-monthly-cut-short`: the past monthly period's reset moved earlier, so it ends at the current start.
- `gateway-monthly-before-first-sample`: one sample, taken yesterday, in the current monthly period.
- `gateway-monthly-to-weekly`: monthly samples, then the gateway switched to a weekly limit (two periods).
- `gateway-monthly-partial-days`: `gateway-monthly` with Claude records that leave partial and unavailable days.
- `gateway-groups`: weekly with Claude records in several Agent groups.
- `gateway-codex`: as `gateway-groups` plus Codex rollouts, which must not count.

`ready-epic` is not queued. It prints `limits_timed` like `limits-timed`: rewrite `control_file` with
`{ claude: { mode: "gateway", text } }` to change the next reading. To change amounts, rewrite the text and
keep its reset part. Use `mode: "logged-out"` for a failed reading.

The `limits` scenario
seeds the limits state: `start("limits", { shape })` takes `fresh` (default), `stale`, `past-reset` or `one-window`. The
`spend` scenario seeds the budget ledger (`start("spend", { shape })` takes `normal` (default), `short` or `empty`) and
holds one fake agent running; append an assistant usage line to `fixture.agentTranscript` (create its directory first)
and the ledger, polled every second, adds its cost. The `limit-burn` scenario seeds `claude-limits.json` and the limit
history (`start("limit-burn", { shape })` takes `menu` (default), `few-days`, `stale` or `past-reset`) and holds one
Codex ticket running. The usage scan saves no limit number from its rollout. `stats-page` has data on every card
of the Stats page. The `marketing` scenario seeds the README screenshot data (Designs, an Initiative, running and
queued tickets, weekly gateway spend, Throughput history); it has no flow (new e2e flows: 0), and a Go test checks
its seed. `fixture.cliInput(input, ...args)`
and `fixture.cliEnvInput(extra, input, ...args)` are `cli`/`cliEnv` with `input` on stdin. The `judge` scenario's `run`
shape (`start("judge", { shape: "run" })`) runs real judges, which the other shapes do not: the server starts without
`GX_NO_JUDGING`, and the fake claude plays each judge from the text of its follow-up. Projects: `demo` and `side` have
a repo, `notes` has no git; `demo` has a Fix epic, an unbuilt ticket and a Backlog, `side` has no Backlog. The first
line of the follow-up's Problem that starts with `judge:` is the directive, none means `ready`: `close fixed`,
`close obsolete`, `close duplicate follow-up|unbuilt|backlog`, `ready [cause=<w>] [files=<a,b>] [estimate=<n>]
[parts=<n>]`, `ready-question` and `backlog grilling|research` (`testutil/agentfake/judgeplay/text.go`). File one with
`gx tickets follow-up add <project>:follow-ups --body ...` (it needs a category, Source, Problem, Suggested fix and
Evidence). A closed or moved follow-up gets a new address, so match its result by title. `judge_hook` in the output is a
file of `<address> <mode>` lines, read when a judge starts: `hold` (waits), `fail` (ends before it is ready, on every
attempt) or `refuse` (the first submit is refused); address is the judge's or its follow-up's, and removing the file
unhooks. `gx server judges retry <follow-up>` retries a failed one. The records dir, `judge-records` under the fixture
root, holds one `.jsonl` per judge with what it was given. The `batch` shape (`start("judge", { shape: "batch" })`)
plays the `run` shape's judges over projects `demo` and `side` (each its own repo, no `notes`; `demo` has a Backlog,
`side` none). `demo` has ten finished judged tickets per harness in epic `history` (plain estimate 1000, ratio 2 for
claude and 3 for codex, not the start ratios 1.49 and 2.05); the output's `judge_ratios` prints each median, so a
Ready ticket's `expected_context_window` is the directive's `estimate=` times it. An unbuilt ticket
`demo:fixes/01` (original `demo:follow-ups/1002`) gets a "Seen again in <follow-up>" line in its Evidence when a
follow-up with `judge: close duplicate unbuilt` is filed. Related follow-ups share `files=` and join one batch of the
`ready-follow-ups` epic; no batch mixes harnesses. To judge with Codex, add `,"agents":{"default-harness":"codex"}` to
`data/gx/tickets/demo/project.json` (read live), write `home/.codex/auth.json` (a Codex judge needs it) and start the
fixture with `--fakecodex`. The `source` shape (`start("judge", { shape: "source" })`) is for the wait on a
follow-up's source epic: project `demo` with unmerged epics `checkout` and `legacy` and merged `shipped`, nothing
queued. The output's `filers` maps `epic` (ticket agent of `checkout/01`), `retro` (its Retro), `chat` (no ticket) and
`merged` (agent of `shipped/01`) to a session id and cwd; file as one with `GX_AGENT_SESSION=<session>` in that cwd
(`gx tickets follow-up add demo:follow-ups`). Filings from `epic` and `retro` record `demo:checkout` and wait; `chat`
and `merged` are judged at once. Writing `demo:legacy` to the `reporter-follow-up` file in `fork_hook_dir` makes the
server file a follow-up from `legacy` and removes the file. `gx server epics merge demo:checkout` ends its wait
(commitless, no branch). No epic cancel verb exists: set `status: cancelled` in `legacy/ticket.md`. The `upgrade`
shape (`start("judge", { shape: "upgrade" })`) is a store as the gx before the Judges left it: project `demo` with
follow-ups 1001, 1002 (claimed), 1003 and 1004 (distinct `created_at`, no source), a version 2 Triage record under
`.triage/`, two stopped Triage sessions (`filers` `triage-old`, `triage-older`) with Triage cost rows, the old ready
epic `triage-ready` (open, no Ready epic mark) and the `follow-up-judge-fields` migration still pending. Judges start
held: remove `hold_file` to let them end. The migration step is covered by a Go test. The
`web-performance` scenario
seeds 28 days of web performance samples in two builds, with dev samples, and `web-performance-low` seeds one build with
under 20 samples of every metric and one route with 6. `fork-source` seeds workspace `fork-ws`
(`spec.WorkspaceFork`) holding a plain Claude chat, a plain Codex chat and a live Design session (map `fork-design`);
`chat-draft` seeds the same workspace holding three chat drafts with distinct briefs: Claude (`opus`/`max`, folder
source), Codex (`gpt-5.5-codex`/`high`, source) and a Claude one with a new-worktree folder. It also serves the
command and skill lists, with a `feature` worktree of demo (`feature_worktree` in the output) that also holds
`feature-only-skill` (`spec.FeatureSkill`). Both set `ForkHooks`: the
server's `GX_FORK_HOOK_DIR` is `fork_hook_dir` in the fixture output; a `save-fail` or `start-fail` file there makes a
draft save or a chat draft Start fail, and removing it disarms the hook. Data: `testutil/gxfixture/spec/fork.go`.
`composer-states` (project `demo`; `testutil/gxfixture/catalog/composerstates.go`, `spec/composerdesigns.go`,
`spec/composerfailures.go`) holds the sessions the unified-composer mock checks open. The server's prompt grace is 2 s.
Every session below reads a header ring (128K, the mock's value) and a cost, except `no usage`, `working no usage`,
`tall image` and the first image chat. Four Designs (maps `composer-idle`, `-continue`, `-countdown`, `-notice`: idle,
Continue offered, a 10 min Auto-advance countdown, a countdown stopped by a model switch) are idle gx-driven sessions;
the countdown and notice ones read a small 20K ring so their run-end line stays. Linked Designs `cost orange`,
`cost red` and `working design` (queued note with an image). Chats: `idle chat`, `no usage`, `long model` (model
`catalog.ComposerLongModel`, an id the page cannot shorten to a family name, so the footer truncates it),
`working no usage` (queued note), `fix chat`, `tall image`, and one with three images (the last a placeholder).
Failure and wait states, added after those, in this order: `delivery uncertain` (idle, `maybe-sent` card, the agent's
input still shows `/model opus`), `failed session` (Exited, crashed failure), `held idle` (idle, Next prompt held: the
strip can offer Send now), `held working` (Working, Next prompt with an image, held: Send now is not offered),
`waiting idle chat` and `waiting busy chat` (an open Grilling round with two questions; the round shows on the
Questions tab), `waiting idle design` (linked to `composer-ask-idle`, idle round plus the claude-shape task list with a
failed and a killed task) and `waiting busy design` (linked to `composer-ask-busy`), `failed task chat` (Working, the
bg-progress `claude` task list: one done, one failed, one killed) and `working long model` (Working, queued note with an
image, the long model). A refused send has no server state: it answers a send. A check makes one by opening a session
page, sending from the CLI (`gx agents prompt`) so the transcript moves, then sending from the page, whose message is
stale. The session's locked line ("gx is driving this session") on the Agents page for a Design is product behaviour
(gx-driven agents are locked until a person turns the composer on), not a fixture default.
`draft-history` (project `demo`, plus project `other`) seeds the Draft history before the server starts, with the real
store, and holds the pages and sessions the Draft history popup flow opens: a Design draft with the idea "Idea of the
history draft page", a chat draft named `history-chat-draft` with the brief "Brief of the history chat draft", an idle
Claude chat, an idle Codex chat, an idle Design session on the map `history-design`, the project-level Fix agent of
`other` (no History button) and a held Queue agent on `history-queue/01` (the `h` chord must not show there). The Fix
agent comes from a failed migration of `other`, so every page shows the red "Migration blocked" strip; the flow needs
it, so it stays (it pushes the draft page down).
Entries per list, newest first (each text is the constant in `testutil/gxfixture/spec/drafthistory.go`):

- **Design drafts (8):** "History design draft whose Design exists" (slug `history-design`, the Design that exists),
  "History design draft with a deleted image" (slug `gone-slug`, one image, file deleted from disk), "History design
  draft of another project" (project `other`), "History design draft with two images", "History design draft plain A",
  "History design draft plain B", "History design draft plain C", and the oldest, "History design draft with images not
  kept" (two images, `imagesDropped`).
- **Chat drafts (6):** "History chat draft of Claude" (`claude`, `opus`, `max`, name `chat-claude`), "History chat draft
  of Codex" (`codex`, `gpt-5.5-codex`, `high`, `chat-codex`), "History chat draft with an image" (`claude`, `opus`,
  `high`, new worktree, one image), then plain A (`codex`, `low`), plain B (`claude`, `sonnet`, `medium`) and plain C
  (`claude`, `opus`, `low`): "History chat draft plain A" and so on.
- **Sent messages (8):** "/history-command run it" (Claude chat, name `sent-command`), an images-only entry with no text
  (Claude chat `sent-only-images`, one image), "History sent design message" (Design kind, slug `history-sent-slug`),
  "History sent chat message" (Chat kind, name `history-sent-chat`), "History sent message with images" (two images),
  then "History sent plain A" (Design kind), "History sent plain B" and "History sent plain C" (Chat kind). None of the
  names or slugs belongs to a seeded session.
  `backlog` (project `demo`) seeds three backlogs holding 11 (`parser`, plus a claimed ticket that is not
  counted), 5 (`sync`) and 0 (`webui`) open tickets, and the half-filled charting map `retry-work` for
  "Finish move": its
  Notes name `sync` and list tickets 01 to 04, of which 03 and 04 are still in the backlog. Start Design
  (`gx agents start-design demo:<backlog>`) runs a fake chat: it prints the "Start this Design?" card (title, map name,
  numbered tickets with a reason each: every open ticket up to 14, so the 5-ticket backlog shows the small case),
  `drop <n>` removes the n-th ticket and reprints the card once, any other text reprints it unchanged, and `yes` runs
  `gx tickets start-design` and prints the Design link
  (`startdesignplay.PhraseDesignYes`, `PhraseDesignDrop`). The `schedules`
  scenario seeds Schedules in the project `demo` (`start("schedules", { shape })`; default `list`). Set times are local,
  at least two hours ahead, and each switched-on Schedule's baseline is the start time, so no run starts by itself.
  `list` has three Schedules: "Weather check" (every day, two times) and "Morning PR digest" (weekdays) on,
  "Weekly cleanup report" (Sunday) off. `all-off` has
  the same three, all off. `empty` has none. `page` has "Weather check" on with four Last runs, newest first: Finished,
  Finished, Ran late and a Skipped set time (reason `late`); `paused` adds a paused One-off above them.
  `missing-project`
  has one Schedule, on, in a store folder with no `project.json`. `restart` has "Weather check" on with one set time two
  minutes ahead (the only shape whose time can fire) and the bare-server control script: `server kill`,
  `server start` and
  `server pid` in the output's `migrate_dir` (`GXF_MIGRATE_DIR`), so a flow can stop the server across the set time and
  start it again; the fixture and its temp dir stay alive meanwhile. The machine id is fixed (`fixture1`) so the seeded
  One-offs carry the server's Dedupe key. Data: `testutil/gxfixture/spec/schedules.go`; the files and
  state are written by
  `testutil/gxfixture/storeseed/seedschedules.go`. The `rest` scenario starts a server with the Rest feature configured
  and a Rest period or warning in force (`start("rest", { shape })`; default `bedtime`). Every time is relative to the
  server start. The master toggle is on in all shapes. `bedtime`: Bedtime on, range from one hour ago to one hour ahead
  (local `HH:MM`), so a Bedtime period is in force. `break`: Break on (Work time 55, Break time 5), a Break ending 4
  minutes 37 seconds after the start with the mock's message "Fifty-five minutes in a row? The agents
  will survive without
  you." and sub-message "Stand up, drink some water, look at something far away.", and its `break-start` record.
  `break-warning`: Break on, work count 53 (two below Work time), last active minute now, no Rest period.
  `bedtime-warning`: Bedtime on, start 10 minutes ahead, no Rest period. Data: `testutil/gxfixture/spec/rest.go`; the
  state file `rest.json` and the records under `rest-records/` in the state dir are written by
  `testutil/gxfixture/storeseed/seedrest.go` through the server's own runner (only the Break text is
  patched afterwards).
  The `worktree-diff` scenario seeds one target for each way a Worktree diff opens (output `worktree_diff`; seeding in
  `testutil/gxfixture/spec/worktreediff.go` and `worktreediffedges.go`). Chats: `chat` (worktree off
  `main` with a rename,
  a commit and every kind of uncommitted file) and `clone` (a separate clone). Queue agent: `ticket` (claimed, its
  iteration worktree). `design` is a Design chat and `fix_agent` a Fix agent in the trunk checkout (edits only).
  `unclaimed` is a ticket address with no worktree. `comment` is the ID of the one stored Comment, on `chat`
  (`src/added.txt`, new line 1). The `epic-diff` shape `merged` stores two Comments on `widgets-impl`
  (`internal/queue/claim.go`, new line 42 and new lines 44-45). Edge states, each with its own
  worktree and a chat on it: `capped` (501 untracked files git does not ignore, plus a committed tracked change),
  `oversize` (`big/huge.txt` one byte over `MaxBlobBytes` and a small `big/small.txt`,
  both untracked) and `clean` (no changes, HEAD at its merge-base with `main`: "No changes since
  <base>"). Paused tickets
  with an iteration worktree: `paused_run` (its agent stays up and the run entry stays in `runs.json`, with
  `uncommitted-note.txt` in the worktree), `paused_stacked` (no run entry; starts from `paused_blocker_branch`, which
  stays as a branch only) and `paused_feature` (no run entry; starts from the epic's feature branch `feature_branch`).
  A Queue agent chat with no tracked run is not seeded: the session leaves the list
  with its run (see the ticket's Spec deviations). The `epic-diff` scenario seeds real git history and
  stored epics in the
  project `demo` for the Diff page (`start("epic-diff", { shape })`; default `merged`). Shapes: `merged` is the merged
  `widgets-impl` (map `widgets`, merged, no range) with a stamped Epic range of 15 commits over tickets 01 (every commit
  stamped `demo:<epic>/<id>`), 02 (legacy `<epic>/<id>` form) and 03 (only the last commit stamped; 01's commits are not
  adjacent), a design commit, an Other commit, the design merge commit, a rename, a png, `go.sum`, a
  5000-line file and a
  200-line file with few changes, `internal/queue/claim.go` (in the unstamped "Fix a typo in the guide" commit: new
  line 42 is context, new lines 43-46 are added, old lines 43-44 deleted) and a 700-character line with no spaces at
  the end of `docs/guide.md` (a small file, so it scrolls sideways with Wrap off); the range lists 14 files;
  ticket 04 is done and commitless; `widgets-old-impl` is archived with its own range.
  `running` has `alpha-impl` (commits past trunk), `beta-impl` (blocked by `alpha-impl`, so based on its branch; the
  project is on-done), `gamma-impl` (blocked by merged `shipped-impl`, based on trunk), `custom-impl` (`base: release`)
  and `quiet-impl` (no commits past its base). `unstamped` is a merged epic with no range and no branch; `empty` has a
  stamped range with base equal to tip; `missing-sha` has a tip SHA that was never committed. `squashed` is a merged
  `widgets-impl` whose range is the one squash commit of done tickets 01 and 02 (`src/list.go`, `src/store.go`).
  `stacked` has unmerged `beta-impl` (one own file, `src/beta.go`) on top of `alpha-impl`, which gx squashed and merged.
  `pr` (project on PR
  delivery, fake gh, bare origin) has four epics whose PRs are merged on origin only, so the server's trunk sync stamps
  their range after start-up: `pr-merge-impl` (merge commit), `pr-squash-impl` (squash commit whose body holds trailer
  lines for tickets 01 and 02; done ticket 03 has none), `pr-rebase-impl` (commits re-created with the
  same headlines) and
  `pr-reworded-impl` (other headlines, so no range). `stack-kept-impl` and `stack-gone-impl` are merged, stacked on the
  squash epic and stamped in the seed; the first one's objects exist, the second one's SHAs were never committed.
  `backfill` (two projects, `demo` and `second` with its own repo; the migration is pending, so the server's start-up
  backfill stamps ranges) has merged epics with no range and a real trunk reflog: exact matches (`bf-exact-a-impl`,
  `bf-exact-b-impl`, `bf-second-exact-impl`) and the empty range of epics with a run log and no pick
  (`bf-nocommit-impl`,
  `bf-second-nocommit-impl`) get one; `bf-pull-x-impl` and `bf-pull-y-impl` (one entry),
  `bf-spread-impl` (spread over two
  entries), `bf-twice-impl` (merged twice), the map `bf-exact-a`, `bf-nolog-impl` (no run log) and `bf-offtrunk-impl`
  (commits not on trunk) get none. The names are constants in `testutil/gxfixture/spec/epicdiff/epicdiff.go`,
  `epicdiffpr.go` and `epicdiffbackfill.go`; the commits are made by `GitSetup` there. The `epic-waiting` scenario seeds
  Waiting epics and their blockers in the project `demo` (`start("epic-waiting", { shape })`; default
  `two-blockers`; data
  in `testutil/gxfixture/spec/epicwaiting.go`). Every shape has `notification-alignment-impl` (not
  queued: Ready to queue)
  and `notification-alignment-queued-impl` (queued: Implementing), each with tickets 01 and 02 done, 03 open (no
  `blocked_by`) and 04 blocked by 03; `deliver-primitive-impl` and `push-notifications-impl` (the blockers); the picker
  rows `notification-polish` and `notifications-ui`; `notification-shipped-impl` (merged) and `notification-old-impl`
  (archived), which the picker leaves out. Shapes: `two-blockers` (both waiting epics blocked by both blockers, both
  queued and moving), `blocker-not-queued` (only `deliver-primitive-impl`, Ready to queue), `blocker-paused` (the same,
  with its ticket paused: Paused, in Needs you; the waiting epics are not), `picker-open` (one blocker, queued; the flow
  opens the picker), `cycle-refusal` (one blocker, plus the unqueued `waits-on-alignment-impl` blocked by
  `notification-alignment-impl`) and `release` (`deliver-primitive-impl` complete, unmerged and not queued;
  `gx server epics mark-merged demo:deliver-primitive-impl` releases the queued epic, so its ticket 03 is claimed).

The `slice-pages` scenario (`start("slice-pages", { shape })`; default shape `list`; data in
`testutil/gxfixture/spec/slicepages`). Shape `initiative` seeds the Initiative `demo:big-trip` with no gate note, whose
third Milestone "Split the list" has the Design `demo:big` with the six Slices `big-impl` to `big-impl-6`, only
`big-impl` merged. Shape `list` seeds the split Design `demo:big` at its Branch step, with six Slices in list
order: `big-impl` ("Read the list", 8 tickets, all done, merged), `big-impl-2` ("Change the list", 7, 01 to 03 done,
queued: 04 "Rename an item" and 05 "Delete an item" claimed by held workers, 06 blocked by 04), `big-impl-3` ("Share the
list", 6, queued behind `big-impl-2`, 02 blocked by 01), `big-impl-4` ("Export the list", 4), `big-impl-5` ("Print the
list", 3) and `big-impl-6` ("Archive old lists", 5, its 02 has `base: big-impl-5/01`), the last three not queued.
`big-impl-2` and `big-impl-3` need `big-impl`, `big-impl-4` and `big-impl-6` need `big-impl-2`, and `big-impl-5` needs
`big-impl-4`; each Slice's epic `blocked_by` is the Slice before it. The plain epic `demo:fix-login` is queued with 01
done and 02 running.
Workers are held. Every Claude session of `bg-progress` and the working chat and Design of `next-prompt` read a 128K
ring and a Sonnet cost (a reply put before the seeded lines). The `bg-progress` scenario seeds one Working Claude
Design session of the map `design-epic` (so it
opens on the Design page and the Agents page) whose transcript and task files hold background tasks
(`start("bg-progress", { shape })`; default `claude`). All times are offsets before the seed time. Output keys:
`transcripts[<shape>]` is the session's transcript, `taskFiles` has `growing-output`. Shapes: `claude` is 7 tasks, 3
done: the subagent "Survey the sessions code" (6 min ago, runs throughout, with a model, 4720 tokens, 3 tool calls and
an open Grep), `make lint` (success), a 16-line bash script (failed, exit 2, 12 s), `sleep 900` (killed by TaskStop, 12
s), a python heredoc call that moved to the background after its timeout (running, started at its launching line), a
Monitor with six events and the foreground `make test`. `single-task` is one running shell with a 16-line command.
`subagent-with-inner-task` is one running subagent whose own file launches a shell the parent never names; append the
subagent's final notification to `transcripts["subagent-with-inner-task"]` to end it. `many` is 50 tasks: the anchor
subagent, 29 running and 20 finished shells with about 2 KB of output each. `timed-out-shell` is one running call whose
`tool_use` was 9 min ago and whose moved-to-background result was 2 min ago. `growing-output` is one running shell whose
output file has three lines; append lines to `taskFiles["growing-output"]`, then `\n[exited with code 0]\n` to finish
it. `codex` is two Codex sessions (the fixture puts the fake codex on PATH), each 3 tasks, 1 done: a done `make build`,
a yielded `make test-long` an open `wait` polls and a subagent "review" whose child rollout gives its model and 3210
tokens; the first session is Codex 0.166.0 (the done command ends by its `item_completed` line: exit 0, with output),
the second is rewritten to 0.145.0 (the command ends by its `Script completed` output: no exit code). `old-codex` is one
Codex session rewritten to 0.143.0 with an open `exec_command` call: no tasks, and the Working row labels `make old`.
`exited` is a Claude session (a running shell, Monitor and subagent) and a Codex session (a yielded cell that never
ended), both Exited: no open group; `transcripts["exited-claude"]` and `transcripts["exited-codex"]` are their files,
and after `gx agents resume <id>` a launch appended to one runs while the old tasks stay finished. `no-end` is a Codex
session with a yielded cell and a Claude session whose group holds: a 3 h old shell (past the 2 h age-out: finished, no
outcome, no duration), a running shell 90 min old that keeps the group open, a `make verify` call with no result
(finished at its turn end), a shell whose output ends `[exited with code 3]` (finished, exit 3, at the file's mtime) and
a Monitor launched 10 s ago with a 20 s timeout and one event, which turns finished with no outcome once the timeout
passes. The Claude session is created a few hours back (the other sessions an hour) so no seeded task reads as one of an
earlier run. Data: `testutil/gxfixture/spec/bgprogress.go`, `bgcodex.go` and `bglines.go`; the seeder is
`bgprogress.go`. The `subagents` scenario seeds one Working Claude Design session of the map `design-epic` whose
transcript and subagent files hold subagents (`start("subagents", { shape })`; default `claude`). Output keys:
`subagents.sessionId` is the parent session, `subagents.calls` has the parent's Agent call ids by name (`running`,
`finished`, `missing`; only the names a shape holds), `taskFiles` has `subagent-running-file` and
`subagent-running-meta` (grow the file, rewrite the meta) and `subagent-finished-file` and `subagent-finished-meta`.
Every `meta.json` has `toolUseId` equal to its call id; the running one has no `finished`, the finished one has
`finished: true`. The other shapes add call names `stopped`, `background`, `nested`, `grandchild`, `starting` and
`marked` and task-file keys `subagent-<name>-file` and `subagent-<name>-meta` for each of them (`grandchild` under the
nested one). Shapes: `claude` (the mock states `a-parent`, `a-subagent-running`, `a-subagent-finished`,
`a-subagent-missing`) holds all three below; `foreground-running` is an `Agent` call with no result, "Survey the
sessions code", whose file starts with its prompt and has model, usage and tool calls; `finished-handback` is "Check the
wire types", whose file ends with a `SubagentHandback` call and its result, with the report as the parent call's result;
`file-gone` is "Read the old notes", a finished call whose file does not exist. `stopped-no-handback` ("Trace the stop
path"): the call returned, the file has no `SubagentHandback`, the meta has no `finished`. `background-returned` ("Watch
the build in the background"): meta `requestShape: "background"`, the call returned `async_launched` 30 minutes ago, no
end notification, so the task row stays running with model, tokens and tool calls. `nested` ("Map the server packages",
call `nested`): its file holds an open `Agent` call (`grandchild`, "Read the wire package"); the grandchild's file sits
flat in the same `subagents/` folder with meta `parentAgentId` (the nested agent) and `toolUseId` (that call),
`spawnDepth` 2. `starting` ("Warm up the new worker"): the call runs and `subagent-starting-file` and
`subagent-starting-meta` name paths that do not exist yet (their folder does); a flow writes them.
`finished-no-handback` ("Summarise the config files", call `marked`): meta `finished: true`, the file has no
`SubagentHandback` and ends with an assistant text. `string-background` (call `string`, "Audit the string flags"): one
assistant line launches that background subagent and the background shell "Lint in the background", both with
`run_in_background: "true"`, so the chat read has two task rows. `file-call`: two running subagents, `read` ("Read the
task rows") with an open `Read` of a file inside the session's directory and `edit` ("Edit the shared notes") with an
open `Edit` of a long path outside it, which the label cuts from its start. `parent-gone`: the `running` subagent of
`foreground-running`, with the parent transcript deleted after seeding (no `tools` entry; the chat read still answers).
`exited`: the same, with the session crashed (exit 1) so it is Exited. Data: `testutil/gxfixture/spec/subagents.go` and
`bgtx/subagents.go`. The `card-*` shapes hold the working card's mock states. `card-two-running`: calls `tickets`
("Explore tickets package", running, open `Read` of `tickets/frontier.go`), `names` ("Find where task rows lose the
name", finished after 4m51s) and `probe` ("Probe Codex rollout format", running, open `Bash`
`rg -n spawn_agent codexsession`), with task-file keys `subagent-card-<name>-file` and `-meta`; the open call ids are
`toolu_card_read` and `toolu_card_bash` (append a result to close one). `card-one-subagent`: only `tickets`.
`card-no-tasks`: a Working session with no task, `subagents.calls` empty. Data: `bgtx/subagents_card.go`. The `codex-*`
shapes make the parent a Codex session (rollout version 0.166.0) with one `spawn_agent` call "review".
`subagents.calls.spawn` is the call id, `subagents.calls.thread` the child's thread id, `subagents.parentPath` the
parent rollout (append a `SubAgentActivity` "completed" item_completed event to end the child).
`taskFiles["subagent-codex-rollout"]` is the child's rollout path. `codex-starting`: the call and "started" event, no
child rollout (that path is reserved, a flow writes it). `codex-child`: a rollout whose `session_meta` has `agent_role`
"reviewer", `agent_path`, `thread_source: "subagent"` and `subagent_history_start_ordinal`, then the parent's history
ending in the marker developer message, then the child's own lines (encrypted `agent_message`, `turn_context` model,
tool calls, `token_count`, a last assistant message). `codex-null-role`: the same with `agent_role: null`.
`codex-compressed`: only `rollout-...-<thread>.jsonl.zst` under `sessions/`, no `.jsonl`. `codex-nested`: the child's
own lines hold a `spawn_agent` call (no link is expected). `codex-running-call`: the child's inherited history holds an
open call (`git log --oneline`) and its own lines end in another (`go vet ./...`), the row's and the Working row's
current call. `codex-old-call` differs: the parent rollout is 0.143.0, so its `spawn_agent` call (`spawn`, no `thread`,
no child rollout) is marked with no record and there is no task row; the session is linked to `demo:design-epic`. Data:
`bgtx/codex_subagents.go`. The `card-pages` scenario seeds two Working Claude sessions, each with the running "Watch
the build in the background" and the finished "Check the wire types" subagent: a Design of `demo:design-epic`
(`#/d/demo:design-epic`) and a plain chat with no link (`#/agents/<id>`). It has no `subagents` output key:
find a session's id in the session list by its flow. Data: `testutil/gxfixture/spec/cardpages.go` and
`bgtx/cardpages.go`.

The `option-preview` scenario is one plain Claude chat holding a question with Option previews
(`start("option-preview", { shape })`; default shape `all`: `Which layout?` with `Sidebar`, `Stacked` and
`Grid`, each with its own box drawing, and no "Other"; shape `multi`: the same question, then the preview question
`Which header?` (`Compact`, `Tall`) and `Which color?` (`Red`, `Blue`, "Other") without previews; shape `wide-long`:
`How should the handler be split?` with `One function` (a wide, long preview) and `Step table`; shape `screen`:
`Which layout?` drawn on the terminal with no hook, so gx reads it off the screen and only the highlighted option
has a preview; an answer ends the dialog). After an answer
the chat shows `<question>: <answer>` and a `Note:` line. Data: `testutil/gxfixture/catalog/questionscenarios.go`.

The `chat-questions` scenario is one plain Claude chat (`start("chat-questions", { shape })`). Default shape `round`: a
printed Grilling round of two questions (options with one recommended, then yes or no), the turn over and one
background shell running, so the session is Working with background only and has no notice. `notice`: the same plus
the `untrusted-read` (resize) notice. `busy`: the same card and task while the turn still runs; end it with
`fixture.controlClaude(conversation, { action: "shell" })` (`finish` would make the session Idle). `starting`: only
the Person's first message, an Idle session whose first prompt gx still holds, no card. Data:
`testutil/gxfixture/catalog/chatquestions.go` and `bgtx/chatquestions.go`.

The `dev-mode` scenario
runs a Dev checkout (`server.web.dev-dir`, with `webui/package.json`) against the fake `pnpm` (`testutil/vitefake`),
first on the server's PATH, in the state its shape names (`start("dev-mode", { shape })`; default `running`). The
snapshot Dev block (`GET /v1/snapshot`) shows: `off` (key off, valid checkout), `installing` (key on, stale
`node_modules`, install held), `starting` (on, Vite never ready), `running` (on, ready), `down` (starts `running`; the
flow rewrites the control file, then the state moves to `down`, so the toast fires after the page loaded) and
`no-checkout` (key on, no `dev-dir`, no stamp: no checkout). The output field `dev_control_file` is the fake's JSON
control file (`{"install":"hold"|"fail"|"ok","vite":"hold"|"crash"|"ready"}`): write `{"vite":"crash"}` to take Vite
down, or `{}` to release a hold. Data: `testutil/gxfixture/devmode.go`.
The `dev-build` scenario runs a Dev build against a fake `make` and a fake `go`, first on the server's PATH, with no
real `make` or `go` further down it. Its shapes are `ready` (default: `server.web.dev-dir` is `checkout`, and
`go list` prints the restart binary, so Build is allowed), `mismatch` (it prints `<dev_build_dir>/gobin/gx`, so Build
is off with `target-mismatch`) and `no-checkout` (no `dev-dir`). The output field `dev_build_dir`
(`GXF_DEV_BUILD_DIR`) holds `checkout`, `checkout-2` and the control files below; a control stays until the flow
changes it. It also has the `restart` scenarios' control files (`restart_dir`, and a restart that comes back up). Dev
mode stays off, and `dev_control_file` is the fake `pnpm`'s, starting at `{"install":"hold"}`, so turning Dev mode on
never replaces the built gx UI. Data: `testutil/gxfixture/devbuildseed`.
To hold a restart check, write `hold` in `restart_dir` (`fixture.setRestartControl("hold", "")`): a check that starts
while it exists reads `check.json` at once, creates `held/<n>` (n counts up from 1), and answers with what it read once
that marker is removed. `fixture.heldChecks()` lists the numbers and `clearRestartControl("held/<n>")` releases one, in
any order; removing `hold` affects only later checks. `<dev_build_dir>/server` (`pid|kill|start|stop|restart`,
`fixture.serverCtl`) controls the server: it loads the server's environment from `vars` beside it, so a new server still
gets the fakes. The other helpers are `setBuildControl`, `clearBuildControl`, `appendBuildOutput` (adds its text, as
is, to `make.out`) and `setMakeMissing`. The printed CLI env also holds the scenario's `PATH`, `GX_RESTART_BINARY` and
`VITEFAKE_CONTROL`.

The `dev-build` controls:

- `make.exit`
  - absent: `make` holds. Present: `make` exits with the code in it.
- `make.out`
  - `make` prints the whole file, then every appended part while it runs, and all of it before it exits.
- `make.stubborn`
  - present at start: `make` starts a child that ignores SIGTERM and holds output (pid: `make.child`).
- `make.calls`
  - written by `make`: one line per start, `<pid> <cwd> <args>`.
- `bin/make`
  - renamed away by a flow: `make` is not found on the server's PATH.
- `go.target`
  - what `go list` prints (a flow may rewrite it, also empty or relative).
- `go.fail`
  - present: `go list` prints the file to stderr and exits 1.
- `go.hold`
  - present: `go list` waits until it is removed.
- `go.calls`
  - written by `go`: one line per start.

The `host-files` scenario is demo with a
checked-out main worktree, a second worktree (`feature`) holding `only-in-feature.md`, one Claude session whose chat
links the files (the plan, `~/dev/gx/.scratch/flow.mmd`, `mocks/04-viewer.html`, `shot-1.png`, `handler.go:42`, the
missing `notes/gone.md`), a tool line for `handler.go`, a prompt with a path and a question card, and a ticket
(`files-epic/01`) whose body names a relative and an absolute path. The repo also holds `.env`, a 3 MB `big.log`,
`doc.pdf`, `blob.bin`, a `logo.svg` with a script, `outside-link` (a symlink to `/etc/hosts`),
`docs/plans/host-files.md` (relative link, image, `mermaid` fence, fragment link, `other.md#install`) and the mock
`mocks/04-viewer.html` with its four siblings; a second loopback origin serves one script and one JSON path. The output
field `host_files` names `repo`, `second_worktree`, `second_only`, `temp_dir` (holds `shot-1.png`), `other_origin` and
`ticket`. `--shape no-main-worktree` moves the repo off `main`, so no worktree has the trunk (default `main-worktree`).
Data: `testutil/gxfixture/hostfiles.go`. The `deliver-cards` scenario is three idle Claude chats named `not-sent chat`,
`send-failed chat` and `unknown-command chat` (first prompts, in that order). Each takes one control with
`fixture.controlClaude`, then a send ends in its delivery-failure card: `undecided` and a send of `/model opus` give the
"May not have been sent" card (`maybe-sent`); `stall` and a plain send give the red "Send failed" card (`send-failed`);
`unknownskill` and a send of `/my-skill` give the red "Unknown command" card (`unknown-command`). The prompt grace is 2
s. Data: `testutil/gxfixture/catalog/deliverscenarios.go`. The `deliver-launch-undecided`, `deliver-launch-rejected`,
`deliver-launch-never-started`, `deliver-launch-pasted` and `deliver-launch-dropped` scenarios are a project with no
session and one first-prompt knob each; a Go test creates the session with `gx agents create` and reads the card `Kind`
(no flow starts them). The `context-window` scenario seeds Claude sessions at 40K, 90K, 128K and 170K tokens (output
`transcripts` keys `green`, `yellow`, `orange`, `red`, plus `compact`, a session that ran `/compact`), a fresh one, a
finished one, one with no transcript file, a Codex one, a Queue agent, and a Design session at 128K. The
server announces transcript growth only while a session works, so a flow appends a usage line (to a keyed transcript, or
with `controlClaude` `usage`) and then runs a turn (`ask`) or opens a fresh page to see the new count. Use
The `launch-held` scenario queues one ticket
whose worktree has a tracked `package-lock.json`, with a fake `npm` on `PATH`: the ticket stays `claimed` at "installing
dependencies" while `<gate_dir>/npm-hold` exists (`<gate_dir>/npm-started` marks the wait), and removing the hold lets
the launch go on. The `epic-at-cap` scenario queues four independent tickets under
`execution-queue.max-agents-per-epic=2` with held workers, so the third and fourth read `concurrency cap`
(`epic cap 2/2`). To lower the cap below the live count, set the key in the JSON file at `config_file` and run
`gx server reload-config`; explain then reads `epic cap 2/1`. Neither has a flow yet. Retries are off. Locators use
roles and visible text, plus `data-testid` `pill` and `reason` on Epics page cards. The helpers `section` and `card` in
`fixture.ts` find a section (expanding it) and a card.

## Routes and labels

The routes are in `webui/src/routes.tsx` (`pageRoutes`). There is no separate Queue page: an epic is queued with the
Queue button on its card on `/epics`.

Each item gives the route, its page and the page's main labels.

- `/epics`: Epics
  - heading "Epics";
  - "Filter epics", "Workspace" and "Project" controls;
  - Queue button on a card;
  - "More actions" menu button
- `/archive`: Archive
  - heading "Archive";
  - "← Epics" link, "Select" button;
  - "Newest first";
  - one row per archived epic named by the epic, with a "More actions" button;
  - "Nothing is archived" when empty
- `/agents/*`: Agents (the splat is the session label)
  - heading "Agents";
  - bare `/agents` shows "Pick a chat" ("No chats yet" when empty) and a "New chat" button;
  - with a label: heading = session name, "More actions" button, "Composer" form with "Message" textbox, "Add file",
    "History" and "Send" buttons; a Blocked notice's "Show screen" ("Screen" on a Stalled one) opens the "Screen"
    dialog; a hook question card has "Answer on screen"
- `/map/*`, `/archive-map/*`: Map of a live or an archived epic (the splat is the epic address)
  - heading = the epic name, one level-2 heading per map section;
  - "Images" group of "Open image N" buttons under "Initial prompt";
  - "Map not found" for an address with no map
- `/backlog`: Backlog
  - heading "Backlog";
  - one region per project named by the project (`demo`);
  - a row per backlog with its name, "N open" and a "Start Design" button (disabled at 0 open), plus "Finish move" on a
    half-filled one;
  - "No epics yet." when empty
- `/one-offs`: One-offs
  - heading "One-offs";
  - one row per one-off, a parent with its child rows below;
  - "Show 50 more" button when there are more rows;
  - opened from the Epics menu item "One-offs"
- `/presentations`: Presentations (`?search=`)
  - heading "Presentations", "Filter presentations" searchbox;
  - one card link per presentation, "Show 50 more" button when there are more;
  - "No presentations match." with "Clear filter", or "No presentations yet.";
  - opened from the Epics menu item "Presentations", under "One-offs"
- `/presentations/*`: Presentation (the splat is `<project>:<name>`, `?n=` is the slide)
  - heading = the presentation's title, a "Presentations" link;
  - "Previous slide (left or h)", "Next slide (right or l)" and "Full screen" or "Exit full screen" buttons;
  - a "3 / 11" counter; `data-mock-part="slide-<number>"` on the shown slide (not in full screen)
- `/projects`: Projects
  - heading "Projects"; "Add project" button; rows with name, path and a "checks missing" mark (opens the checks
    dialog); the dialog "Add project" has the fields "Folder" and "Label" and a "Folders" list; opened from the
    Epics menu item "Projects"
- `/initiatives`: Initiatives (read-only list, no Start button)
  - heading "Initiatives";
  - one region per project named by the project (`demo`);
  - columns Initiative, State, Milestones, Current;
  - row link named by the slug
- `/initiatives/*`: Initiative
  - heading = slug (level 1), "demo · initiative", state pill;
  - regions Destination, Milestones, Assumptions, Deferred, Gate notes
- Failed promote (every page): a status strip "Promote to Initiative did not finish"
  - lines: the error, "Initiative: <address>", "Saved copy: <path>";
  - "Try again" button (`POST /v1/designs/promote-retry`) and "Close"
- `/schedules`: Schedules
  - heading "Scheduled prompts";
  - "New" button;
  - a row per Schedule named by it, with its cadence ("Weekdays · 12:00") and a "Next ..." or "Off here" line;
  - "No scheduled prompts yet." when empty
- `/stats`: Stats
  - heading "Stats";
  - "Project" and "Range" (2 weeks, 30d, 90d) comboboxes;
  - section headings Throughput, Cost and effort, Grilling, Friction, Launch, Web performance (buttons "Hard loads",
    "Route changes", "LCP", "INP"; "Why slow? Diagnostics"), Mental health
- `/cleanup`: Cleanup
  - heading "Cleanup";
  - "Project" combobox;
  - regions "Safe to remove", "Unclear", "Your call", each with a card per kind (Epics, Chats, Branches,
    Worktrees) and a tick per card and row;
  - "Ask an agent about <project>" per project with Unclear rows, or "Agent running on <project>" with "Open its
    chat" while its agent is live;
  - "Add code review" on a finished unmerged epic row;
  - "Clean up N items" bar, which shows "Cleaning N of M…" while the job runs;
  - dialog "Clean up N items?" with "Lost for good:", "Clean up" and "Cancel";
  - "Nothing to clean up" when empty
- `/settings/s/push`: Settings › Push
  - Push section: switch "Notifications on this device" (`aria-checked`);
  - button "Send test push";
  - "On for “<login>”." under the switch, "Last push failed: ..." after a failed push. The Push
    contact email row sits
    in the same group;
  - saving it refreshes the switch. The web logins rows show a "Push on" chip and the login page a Push row with Remove.
    Desktop, Slack and Telegram each have their own section under Notifications
- `/settings`: Settings
  - "Search settings" searchbox;
  - group buttons Agents, Ralph loop, Notifications, Mental health, Web UI, System, Account and a Models link;
  - heading = the open group (`Agents` by default);
  - switches such as "Restore sessions on start";
  - "Save" button
- `/diff`: Diff
  - heading "Diff";
  - range chip with an "Edit refs" button that opens the "Base ref" and "Tip ref" textboxes (Enter applies, Esc and a
    second click on the button cancel; an unknown ref marks its input `aria-invalid`);
  - a failed load shows a "Try again" button inside the notice;
  - "Split" and "Unified" layout buttons;
  - collapsed "N commits" row (opens the grouped list; the picked row has `aria-current`);
  - "Changed files" tree (status dots, `+n −n` counts, dim directory labels);
  - the "Filter files" search box shows only above 15 files or after `/`

## Fixture-unrenderable states

These states cannot be screenshotted by design, so a ticket's `## Mock check` never lists them
(gx-to-tickets reads this list, and the mock check treats a state named here as `unchecked`, not a tool failure):

- `dev-mode` `running`: Vite's page is the fake's (`vitefake`), which has no gx UI.

Before you write a flow, read "How the fixture behaves" in `skills/gx-ui-check/SKILL.md`: how a fake
worker outcome maps to ticket status, why fixture CLI writes land late, how to set an epic summary,
and "read `test-results/**/error-context.md` first on a locator failure".

The suite is capped by `maxFlows` in `playwrightguard/budget_test.go`, which equals the number of
`test(` calls in `*.e2e.ts`. Before you add a flow, add a step to a flow on the same scenario (see
`gx-only-e2es`) and keep this file and `maxFlows` in step with the code.

A flow's title starts with its plan number. A flow that absorbed others lists their numbers in its
title (for example `"16. Needs you (+63, 28, 29, 30)"`). Flows with no number are named by what
they check. The plan numbers are not unique across files (72 to 78 and 117 to 121 were reused), so
run a single flow with `-g` on its full title.

Each entry below is one `test(` and says what the flow covers. The file holds the steps and
assertions; the shared helpers are in `fixture.ts`, `agentsKit.ts` and `restart-helpers.ts`.

## Epics and design (`epics`, `design`, `design-page`, `newdesign`, `united`, `dirty-trunk`)

- **278. Mock review: answer and finish** (`mockreview.e2e.ts`; scenario `mock-review`)
  - At 1280 and 390 px: the sidebar's "Needs you" row, then the epic page strip's "Review mocks", reach the review.
  - A group answer, "Answer each screen" (one screen each way, so "Mixed") and "Undo update"; a reload keeps them.
  - "Finish review" shows the summary with three fix tickets, and `gx tickets show` reads the first.
  - A part the mock cannot show (epic `mock-unshown`) has both pictures and a recommended keep, which counts.
- **279. Mock review: zoom, pan and scroll** (`mockreview.e2e.ts`; scenario `mock-review`)
  - At 390 and 1280 px with touch: at Fit the wheel and a swipe scroll the page, and a drag leaves the picture.
  - Zoomed: a drag and a swipe pan without scrolling; all four views stay zoomed and keep the pan.
  - The slider's "Split" drags by mouse and touch without moving the picture; "Fit" gives scrolling back.

### `oneoffs.e2e.ts`

- **230. One-offs and Presentations page journeys**
  - first, from `presentationsSteps.ts` (scenario `presentations`, one reload): from the Epics menu, filters the list
    and opens "How gx builds an epic"; `l`, `h` and the arrows move the counter and `?n=`, which a reload keeps;
  - the full slide keeps its text above the footer, with smaller content than other slides and the same title size;
  - full screen hides its buttons when idle, and Escape leaves it;
  - then (scenario `one-offs-page`): after the aging sweep, the Epics menu item "One-offs" opens the page, with its
    heading and a seeded row; "Show 50 more" loads as many rows as the total `gx server one-offs` reports;
  - a `gx server one-off` adds a row while the extra rows stay;
  - a different-case search for a Result word finds one aged-out one-off, whose ticket page shows the Result and its
    Runs, has no action card, no Screen or Goto agent button, and only "Copy ID" in its menu; Back keeps the search;
  - at 390px there is no sideways scroll, the search is on its own line and the row's meta is under the title;
  - last, from `presentationChatSteps.ts` (scenario `presentations-chat`), at 1280px: on slide 3 of "How gx builds
    an epic", a sent message shows "Slide 3" once;
  - `gx presentations show` then `save` changes the open slide with no reload and offers "Slide 5 changed →";
  - "Hide chat" and "Chat" hide and show the column; slide keys on a chat button leave the counter alone;
  - at 390px the page starts on "Slides"; a save made on "Chat" is fitted inside the slide when "Slides" opens;
  - on "Planning a balcony garden", which has no chat, the draft's first message starts a chat on the same page.

### `map.e2e.ts`

- **231. Map page**
  - (scenario `map-page`) View map from an epic card, a sidebar row, both epic pages and an archived Design's Archive
    row opens the Map page; `no-map-impl` offers no View map;
  - the sections in file order without the empty one, no ticket list, both thumbnails and the image viewer;
  - a file chip below the thumbnails opens the file page, and Escape returns focus to the chip;
  - the menu and the "Open design" and "Open implementation epic" buttons, with and without an implementation epic;
  - both ticket link forms open the ticket page and a `gx tickets section` change shows with no reload;
  - at 390px one column with no sideways scroll; the Design page has no image row;
  - the archived map has plain-text ticket links, loading images and buttons to the archived pages.

### `epics.e2e.ts`

- **2. Epic looks right:**
  - `mixed-epic` card, epic page ring, stats line and ticket cards before and after queueing;
  - then the `summary-notes` ticket's "Latest summary" block (and no such text on its Epics card) and the `map-evolve`
    evolve ticket as a top-level one-off card;
  - the epic card's ⋯ menu (Move to workspace, Hold, Archive, Copy ID; Hold and Archive share Copy ID's neutral color)
    and a ticket card's ⋯ that holds Copy ID only and copies the ticket address;
  - the page shows one list with the done and cancelled tickets in place and no done divider;
  - one "Not started" line sits below the done and cancelled tickets and above the first open one.
- **284. Rebase on main: menus, running and outcome screens:**
  - on `rebase-on-main`, "Rebase on main" sits under Hold on `gx:slow-tests`, is greyed with a reason on
    `demo:merging` and `demo:stacked`, and is absent on `demo:no-branch`.
  - its confirm, cancelled with `n`, counts agents and ticket branches on the `demo` shapes, `gx:slow-tests`
    and `gx-idle:slow-tests`, and warns of a force-push only where origin has the branch.
  - confirmed on `demo:running` and `demo:conflict-feature` (held conflict agents), the status line and the steps
    panel stay at step 3 and step 2.
- **283. Epic PWA: Force refresh and cold open:**
  - a fresh `mixed` fixture (declares `reloads: 1`): the manifest link, fields and icons;
  - the worker activates and an outside ticket still reaches the page through the event stream;
  - Force refresh (the planted shell-cache entry gone, one reload; the toast goes with the reload and
    `forceRefresh.test.ts` pins it);
  - then, in a second page at 390 px with a faked permission, push manager and app badge (the fake push service answers
    the stored endpoint): the Settings Account rows read Web logins, Notifications, Password with an Off chip;
  - the Notifications page shows the switch Off, "Send test push" disabled and no permission request;
  - the tap asks once, reads "On for “<login>”" and the login row shows "Push on";
  - the "Server-wide Push" switch off disables the device switch and the test row, and the device is still On when the
    server switch comes back;
  - a test push shows "Sent." with one request at TTL 60, a failing fixture shows "Last push failed:", a healthy one
    clears it;
  - queued ticket 06 (it asks) makes the snapshot badge above 0 and the applied badge equals it;
  - queued ticket 07 (it fails) raises it by one;
  - switching off drops "Push on" and clears the badge;
  - on again, Remove on the login's page keeps the login, drops the Push row and leaves the switch Off;
  - then `stopServer()` and a cold open in a new page of the same context, showing the shell, the Offline strip and
    "Can't reach gx. Retrying…" with no epic data.
- **7. Epic completion:**
  - the epic page when the last ticket finishes: one list with both done tickets in place, no done divider, and
    More stats below the last card.
- **6. Queue an epic, and outside changes show up:**
  - Queue button disabled while `/v1/queue/add` runs, then the card moves to Implementing;
  - changes made outside the page appear.
- **276. Waiting epic:**
  - `epic-waiting` (`cycle-refusal`). Cards read "Waiting on <blocker>" in Implementing and Ready to queue and keep it
    when Queue moves one;
  - no blocker item in the card menu;
  - the sidebar row reads "Waiting" with the words as its title;
  - the header and ticket rows ("after 03");
  - a chip link opens the blocker's page with no reload;
  - the picker lists the project's open epics, greys this epic and leaves out merged and archived ones;
  - add, untick and × match `gx tickets show`;
  - a CLI `epic set --blocked-by` adds a chip;
  - a stale ticket ref is an error chip cleared by ×;
  - the cycle refusal shows inside the open picker and writes nothing.

- **280. Rebase on main: confirm, rebase, fail, try again, resume without rebasing:**
  - "Rebase on main" sits under Hold, and its confirm names the running tickets;
  - the status line and steps panel read "Rebasing on main" while the conflict agent is held;
  - the released rebase ends in the "Last rebase on main" panel with no status left;
  - a feature-branch conflict shows "Rebase on main failed", "Not started" and "Restored every branch";
  - "Try again" runs a second rebase that fails again;
  - "Resume without rebasing" keeps the panel, with "Not rebased: the epic kept the old code";
  - `rebase_state` from `gx tickets show` agrees with the status line at each point.

### `chat-progress.e2e.ts`

- **281. Chat progress and links** (scenario `chat-progress`, one page resized)
  - At 1280px a `gx agent progress` report changes the open panel; Hide progress and a reload keep it closed.
  - At 390px the line above the message box opens the steps sheet.
  - Back at 1280px the line reopens the panel. Leader `u` opens the link list; a starred link shows in the panel.
  - Remove progress, confirmed, takes the panel and the line away.

### `judge.e2e.ts`

- **234. Judge journey: closes**
  - scenario `judge`, shape `run`, judge limit 8, no reload. A filed follow-up gets its result row on the Follow-ups
    page and `gx server one-offs --type judge --json` lists one judge for it besides the seeded one;
  - fixed, obsolete and the three duplicate closes show "Closed as ..."; fixed and obsolete show their evidence note;
  - the "Seen again in" line is on the older follow-up, the unbuilt ticket and the Backlog ticket, and
    `gx tickets show demo:follow-ups-archived/<NN>` holds the close reason;
  - pace pass on a second `judge` `run` fixture with 1 Judge start per hour: the first follow-up gets its result, the
    second's Waiting row and detail card show the hourly limit and the next start time (the row has no "filed ... ago");
    raising "Judge starts per hour" to 2 on the Settings page gets it a result with no restart;
  - urgent start order on a third `run` fixture with judge limit 1. A held filler Judge fills the slot; follow-ups
    A (`demo`), B (`side`) and C (`demo`) are filed and C is marked urgent. None of the three starts until `release`,
    then the Judges start in the order C, A, B (read from the record files' modified time).
- **234. Judge journey: ready, Backlog and restart**
  - scenario `judge`, shape `run`, judge limit 8, one reload at the end. `ready estimate=6000` links "Open ticket
    demo:ready-follow-ups/NN", says "decided by agent", the ticket has the four sections and validates, and the
    follow-up holds "Judged commit";
  - `ready estimate=70000 parts=2` gives two chained tickets, the second blocked by the first;
  - `backlog grilling` shows "In a backlog" and `demo:ideas/NN`; two design results in `side` give one
    `side:backlog` with 2 open; a ready result in plain folder `notes` has no "Judged commit";
  - a follow-up filed while the server is killed gets its judge after the restart; a judge hooked with `hold`
    stays one judge across a restart, and `release` lets it close the follow-up;
  - on a second `run` fixture with judge limit 1, the urgent start order of the "closes" test with C's mark removed
    before the release: the Judges start in the order A, B, C.

### `judge-question.e2e.ts`

- **235. Judge question and failure: questions**
  - scenario `judge`, shape `run`, judge limit 8, no reload; the scenario captures chat posts
    (`fixture.chatPosts()`). The seeded question shows its options; "Leave it" answers it;
  - two `ready-question` follow-ups give one grouped notice (two posts, one per transport), still two after both
    are answered;
  - the recommended answer links "Open ticket" and adds no judge; another answer, and the recommended one with a
    note, each add one judge that ends ready; a cited file removed from trunk before the recommended answer adds one;
  - person actions (claim/release, Cancel run, Retry, Reopen), run in `judge-question.e2e.ts` `personActions`.

### `source-wait.e2e.ts`

- **239. Source epic wait**
  - scenario `judge`, shape `source`, agents held; the epic's agent, its Retro and the reporter hook (`demo:legacy`)
    file follow-ups that wait, the plain chat and the merged epic's agent are judged at once (two judges);
  - "Close" on a waiting follow-up's ticket page leaves no row, result or judge, also after every wait has ended;
  - the Follow-ups page Waiting list shows "Waits for demo:checkout" twice and "demo:legacy" once; the sidebar row
    reads "3 follow-ups waiting for <epic> and 1 more"; `gx tickets show` names `demo:checkout` and the body holds
    only Source, Problem, Suggested fix and Evidence;
  - `gx server epics merge demo:checkout` gives the first two their results while the reporter's keeps waiting
    ("1 follow-up waiting for legacy"); setting `status: cancelled` in `legacy/ticket.md` judges the last one.

### `judge-board.e2e.ts`

- **273. Judge board: sidebar, Epics and One-offs**
  - shape `board` (5 waiting follow-ups in `gx`, two of them with queued judges; urgent marks on rows in
    each open group, and on the `dotfiles` follow-up so its Judge holds a slot). The sidebar judge rows carry no
    urgent mark;
  - Follow-ups page: the header line has no urgent mark, urgent rows show "Urgent" before the project and lead
    Waiting (the `gx:web-perf` one first, still waiting), Results rows have no tag, Judging and Results details
    no button;
  - "Remove urgent" drops the agent's mark, reason and top place; "Mark urgent" on a normal Waiting row shows
    "Marked urgent by you" with no reason and moves it to the top; remove and mark again does the same;
  - the Needs you button sits under the answer box before "Open follow-up", the Failed one after "Retry";
  - at 390 px an urgent row has the tag, its detail the tag, mark line and button, and "‹ All follow-ups" returns;
  - a reopened result waits in Waiting (both Judge slots held) with "Mark urgent";
  - sidebar and Epics: the sidebar judge rows in order (failed, judging, the
    waiting row); the Epics page card says "2 questions · 1 failed" with a "Follow-ups" button and shows no judge,
    and the expanded "Finished" list holds the research one-off and no judge; the sidebar Queued row and the
    Epics card both open the project's Follow-ups page, where the questions appear under "Needs you";
    One-offs lists judge-1056 and judge-2001;
    `gx agents fix gx:one-offs/04` opens the sidebar "Other" section with only that Fix row, the four judge rows stay;
    `gx tickets close gx:follow-ups/1052 --reason fixed` updates the card to "1 question · 1 failed".

### `initiatives.e2e.ts`

- **210. Initiatives journey:**
  - scenario `initiative-list`: Epics menu "Initiatives" (followed by "Projects") opens the list with no reload
    and no Start button; a row opens the gated page (Milestone links, Gate notes), Back returns to the list.
    (The CLI agreeing with the pages is a Go test in `initiativeflows`.)
  - A second `start("initiative-fresh")`: "Not shaped yet." and Start session, which opens the one new session. Back on
    the page, Open session stands in place of the button and leads to it. `gx agents stop` brings the button back with
    no reload.
- **251. Slices on the wire and the web:**
  - scenario `initiative-two-slice`: the Design page's Slices rows show once the Slices segment is picked, and a
    cancelled second-Slice ticket changes that row's count with no reload;
  - a second `start("slice-pages", { shape: "list" })`: six rows, no sideways scroll at 1440px and 390px;
    `gx server queue remove` turns the third row from queued to waiting with no reload; the page of `big-impl-4` then
    has a greyed Queue and a line naming `big-impl-3`, and `gx server queue add demo:big-impl-3` makes Queue live with
    no reload;
  - the page of `big-impl-5` has a greyed Queue naming `big-impl-4`; the page of `big-impl-2` has a greyed "Remove from
    queue" and a line naming `big-impl-3`, and `gx server queue remove demo:big-impl-3` makes the button live with no
    reload;
  - on the Epics page the `big` card shows a queued line linking `big-impl-3`; its card menu and its sidebar menu show
    Hold greyed and naming `big-impl-3`; the link opens that epic;
  - the page of `big-impl-4`, not queued, has no "Remove from queue"; the page of `fix-login` has it, and pressing it
    removes the button with no reload;
  - on the `big` Design page rows 1 and 2 have no arrows; up on row 3 and down on row 6 are greyed; up on row 4 shows
    a reason naming `big-impl-3` at that row and the order stays; up on row 5 shows a reason naming `big-impl-5` and
    `big-impl-4` at row 5; up on row 6 shows one naming `big-impl-6/02` and `big-impl-5/01` at row 6 and the row 5
    reason goes; neither names a `gx` command and the order stays; after `gx server queue remove demo:big-impl-3`, up on
    row 4 swaps rows 3 and 4 with no reload;
  - a third start (shape `stopping`): the `big` card is under Implementing, says stopping, names 04 and 05 and has no
    Queue button; the page of `big-impl-2` has status words starting "Stopping", a note naming 04 and 05 with their
    titles, Queue, and no "Remove from queue"; Queue removes the note and the status and shows "Remove from queue" with
    no reload; after `release()`, 04 and 05 finish and ticket 06 runs (one Running icon);
  - a fourth start (shape `removed-done`): the `big` card is in "Needs you" with no pill; the page of `big-impl-2` has
    status words starting "Not queued" and no Queue button; Merge merges it and the page shows "Merged".

### `spend-limit.e2e.ts`

- **249. Spend limit: tray**
  - (`low`): C bar 86 amber titled "Claude spend limit"; the "Spend limit" row shows 86%, the amounts and a
    resets date, with "GX spend (est.)" $4.82 below it; the strip shows the amounts left and stays on other pages,
    its Close survives a reload; a new limit in the control file shows after Refresh with no reload and updates
    the strip; the Warn below save (0 hides the strip, 50 shows it); a 390px step keeps the strip; then a failed
    reading keeps the numbers and the title row says failed; `past-reset` says "waiting", empty bar, no strip.
- **249. Spend limit: hold**
  - (`hold`): the red strip with no X close; queue `ready-epic`, its ticket 01 shows the spend verdict with
    "Override"; Override clears it and the strip says the hold is overridden.

### `spend.e2e.ts`

- **`spend.e2e.ts` Spend page** (scenario `spend-page`, one server per shape)
  - **254. Spend page: cards, bars, limit line, group picker and phone** (shape `desktop`)
    - Stats section switcher opens Spend (current entry marked), heading, subtitle;
    - the three cards, 15-minute and hourly bars, money total and
      "Limit at N% · resets in … per limit point"; the one-line "Codex has no 5-hour limit" note;
    - legend groups (Design and Judge, no Triage or "Interactive", "Outside gx" on Codex); limit line, gap mark,
      "Reset early", "No limit reading", bar tooltip;
    - bar dialog: open the spike bar with the keyboard (focus + Enter, the no-data overlay can block a click) under
      `?group=Design`, filter chip, spike chip, a row with dollars, Escape closes and focus returns to the bar;
    - picker: "All", one "Judge", `?group=Judge`, Design (URL, "No Design spend in this window"), kept by reload,
      "Judge", "All";
    - 390 px: subtitle, "Reset early", "No reading", picker on one line, no sideways scroll, also with the
      bar dialog open.
  - **263. Spend gateway: card, head, share and phone** (`spend-gateway.e2e.ts`; scenario `spend-limit`, one start per
    `gateway-*` shape): the monthly, weekly and daily cards with title, start and end and bar size, the gateway amount,
    "gx counted" and the share, "since early reset", `€` amounts with no share, used 0 with no share, "No open period
    yet", the group picker keeping the head total and share, Codex records ignored, and 390 px with one column and no
    sideways scroll.
  - **264. Spend gateway: previous periods and no card** (`spend-gateway.e2e.ts`; shapes `gateway-monthly-past`,
    `-cut-short`, `-before-first-sample`, `gateway-no-limit`, `-period-no-reset`, `-reset-no-period`): Previous, the
    step in the URL kept after a reload, Next and Current, a cut-short period ending at the current start, Previous
    off with no earlier spend, and no gateway card in the three no-card shapes (the no-limit shape keeps "No limit
    readings yet for Claude.").
  - **265. Spend by step: split, filter and URL** (shape `by-step`, then `spend-limit` `gateway-monthly`)
    - Split by Step: legend shows step names; step pick gives "Showing <step> only." and `step_key=<fixed key>`;
    - a group pick adds its own note; reload keeps split and picks;
    - "Merge, no step" and the Merge step are two entries, each with its own key and note;
    - 1100 px: the group, step and split controls share one row;
    - 390 px: the split control wraps below, no sideways scroll;
    - gateway head total and share equal before and after a step pick.

  - **285. Spend page: average cost per session** (scenario `cost-per-session`: 30 days of spend records by Agent
    group for both Harnesses, on top of `spend-page`; then its shape `live`, two $1-to-$3 jumps the server finds)
    - both cost cards show the seeded dollar amounts;
    - three small charts in a row on desktop, one per row at 390 px with no sideways scroll;
    - at both widths, a day tooltip of each Claude chart stays inside the card;
    - on `live`: the Codex card is below the fold, and the link from the captured Slack message scrolls it into view;
    - on `live` at 1280 px: the "jumped" mark in the Codex "Queue verify" header stays on one line;
    - on `live` at 1280x844: the warning day's tooltip stays inside the bottom of its one-row card.

### `design.e2e.ts`

- **First step, ids, answer, Continue and a fresh round:**
  - the first design step and an answered round;
  - then the session reports flow `design`.
- **Shows the step and ticket, then follows the step report.**
- **Auto-advance:**
  - the switch sits in the composer's ⋯ menu and shows while working and idle;
  - off, then on starts the countdown and a fresh round follows;
  - then the Auto-queue row is enabled and off, flips on, the Branch step shows "Queuing <epic> in Ns" with Cancel
    auto-queue, and the epic is queued at the end;
  - after the auto-advanced round the Progress step and the Design ring are unchanged.
- **Stopped session card:**
  - live asks first, a stopped card moves to Ready to design, the menu and the banner start a new session;
  - the menu's "New session" item is named just that, asks in an `alertdialog` popover with Cancel focused (Cancel
    leaves the session), and its "New session" button confirms.
- **Header shape:**
  - the Design and Epic pages share the ring's and title's left edge and row at 1440px;
  - neither scrolls sideways at 375px.
- **Epic menu and Copy ID (Epic):**
  - in flow 2, the ⋯ menu holds Move to workspace, Hold, Archive and Copy ID with Hold and Archive in the same neutral
    color, and Copy ID puts `demo:mixed-epic` on the clipboard;
  - a ticket card's ⋯ holds Copy ID only (`demo:mixed-epic/02`).

### `design-page.e2e.ts`

- **74. Question sheet layout (+75):**
  - (75's steps are merged in) a move starts at the title, rows stay put, the popover sits above Send.

### `newdesign.e2e.ts`

- **26. New Design form.**
  - The Design draft page, at 1280px with a second browser context. New design on the Epics page opens `#/drafts/<id>`
    with the Prompt focused and no dialog (`gx designs drafts list`, `gx server epics`);
  - the page parts, the title and Start's first reason;
  - New design from the sidebar on an empty draft reuses it;
  - the second context's New design leaves this leased empty draft alone and its own empty draft goes when it leaves the
    page;
  - a reload keeps an empty draft, a slug alone keeps it until cleared;
  - the Epics project filter and a non-empty draft's project set the new draft's project;
  - a held save shows the "Saving the draft" floppy icon, then `gx designs drafts show` holds the text (no step waits
    for the text "Saved"), the row and title showing the prompt's first words, the Rename pencil, a slug and clearing
    it;
  - reload on the same draft with no second row;
  - conflict (Load theirs, Keep mine, no "gone" banner);
  - the second context's sidebar following a slug and a row-menu Rename showing in the first page without a banner. The
    image journey: a pasted PNG and an Add image file, the "2 images" badge, Start's reasons, a held and a failed
    upload, the viewer, Start refused with the images kept, a good Start that moves the files (`Images:` paths in the
    map ticket, draft folder gone, draft row gone, bare skill command) and the second context following it to the Design
    page;
  - a file added beside the images is listed under `Files:` in the map ticket, and the Map page shows its chip and no
    `Files:` text;
  - the old draft URL landing on the Design page and an unknown id on the Epics page with "This draft was removed.";
  - Remove from the composer menu (an `alertdialog` popover with Cancel and Remove when the draft has a prompt or
    images, no confirmation on an empty draft) with the second context following (the started Design's Dismiss toast
    is closed first);
  - the draft's model picker shows the harness tabs, Claude selected for the project's harness;
  - no image strip in the Design chat. History saves: the Design drafts popup on a new draft page shows the started
    Design (text and slug) as its newest row, and a Remove of a non-empty draft from the composer menu, from the
    sidebar row menu (an `alertdialog` popover) and with Leader then `x` (a modal dialog, since a chord has no button
    to anchor on) each adds a row with that draft's text.
- **27. Design a not-started Design.**

### `workspaces.e2e.ts`

- **Workspaces**
  - (scenario `workspaces`: "gx bugs" holds a live and a held Design, "research" an implementation epic and a held epic;
    the Default workspace holds a chat, a paused epic with two Fix agents (one Idle, so Needs you, one Working) and an
    epic with an Investigate agent; the scenario also seeds Claude limits, so the sidebar footer shows the limits tray;
    a second project "side" (own repo) holds a Design and a chat, and a flow can raise the paused and offline indicators
    together with `setHealth`, `gx server queue pause` and `blockEvents`; Other holds a project-level Fix agent and the
    One-off agents). The sidebar follows the active workspace;
  - Move from a sidebar row, an Epics card and a jump row (opening an item in another workspace switches the sidebar, a
    held one does not), Move is a submenu to the side listing every workspace with the current one marked (no Remove
    anywhere), and at 390px a tap outside closes the menu and Move swaps in place with a Back row;
  - a chat shows in its workspace;
  - Hold from a card, sidebar row, page header and jump row, the "Hold ws-design" confirmation popover (Cancel and a
    primary "Hold" button) for a live Design, and the collapsed "On hold (n)" section;
  - the Other section (same in every workspace, its Fix agents have a menu of Copy ID, Stop (while live) and Remove
    without Move or Hold, and the Queue agent has a ⋯ too whose menu is Copy ID only, opening a row
    keeps the workspace,
    a ticket's Fix agent nests under its epic);
  - the nested menu (a nested Fix agent's menu has the Agent block, Stop and Remove, and Remove from the open agent's
    row confirms in a popover on the row's ⋯, drops the row and the session from `gx agents list` and leaves the page
    for the agents list);
  - Fork drafts: a chat draft and a Design draft made with `GX_AGENT_SESSION` set to a chat and to the Design
    session sit in the source's workspace and in no other (the Design draft not in Default);
  - Move on the chat draft's row follows in a second context with no reload;
  - both are removed again (the chat draft from its row menu's Remove, confirmed in the `alertdialog` popover). Design
    drafts: the scenario's seeded draft ("ws-draft", no membership) shows in the Default workspace and in no other;
  - its row menu's Move takes it to "gx bugs" and a direct link to it switches the active workspace;
  - a second browser context's sidebar follows the move, a sidebar "+ New" then New design (a draft page with the Prompt
    focused, a row in the active workspace only) and Start (the draft row gives way to one Design row in the same
    workspace) with no reload;
  - Alt+Shift+2 picks the second workspace. The Manage dialog, CLI changes and Sort & group are in
    **Workspaces manage**, the sidebar rows' keyboard, focus-ring and tree-row checks in **Sidebar rows** and the Leader
    key's Chord box in **Chords**, all below. The swipes, the 744px and 390px shells, the New chat and New design
    forms and the footer
    sizes are in **Workspaces touch**, below.
- **Workspaces manage**
  - (scenario `workspaces`; split from Workspaces for its time limit; `fx.cli` first moves the seeded draft "ws-draft"
    to "gx bugs" and holds `ready-epic` and `ws-design`): the Manage workspaces dialog (order, rename, reorder, delete
    naming its members, no controls on Default);
  - the delete dialog names the draft by its label and the draft shows in Default afterwards;
  - CLI rename, reorder and delete reach the open page without a reload, and deleting the active workspace drops to
    Default;
  - the gear menu's items, and Sort & group per workspace, following the CLI;
  - the draft sits in group "Draft" By status and in its project's group By project;
  - rows reorder live with keyboard focus on the same row, and under sort by last activity Alt+1 opens the
    first sorted row;
  - a held row's menu opens with "." and Take off hold runs from the keyboard;
  - More settings opens the Settings page.
- **Sidebar rows**
  - a second start on `project-names` checks the sort pass, at 1280px and 390px: `gx server workspaces view "Default
    workspace"` with `--group project`, `--group status` and `--group none`. Grouped by project, a header names each
    project, line 2 holds the status alone (judge rows included, under their project's header) and an On hold row has
    no header and reads status and project. Grouped by status, a header names each status, line 2 holds the project
    alone, a chat with no project reads
    its title alone, and judge rows sit under Follow-ups and read status, a dot and project. No grouping restores
    status, dot
    and project. Every two-line row is 46px in both sorts, and nested agent rows stay 36px (1280px) and 40px
    (390px);
  - the same `project-names` server then checks the jump list (Cmd/Ctrl+K), at 1280px and 390px, moved here from
    `jump.e2e.ts` 22. Back link count, then the phone layout for its time limit:
    - every row is 60px, a row reads its project on line 2 (`gx`, `blog`, `dotfiles` for `ready-follow-ups`) and no row
      reads "On hold" (a held row shows its project, the words are the section header);
    - the long project name is cut off by the one-line clamp on a 60px row, and a chat with no project has one line and
      its name at the row's vertical centre; arrows move the cursor, Escape closes, Enter opens;
    - a search for `dotfiles` finds the Ready epic, its chat and `dotfiles-cleanup` (`dotfiles · home`) and none of the
      other `ready-follow-ups` epics; the nested agent reads `gx · <epic>`; one epic's name puts its row first;
    - Cmd/Ctrl+P keeps the old look: no project, and a row with no subtitle is under 60px;
  - (scenario `workspaces`; split from Workspaces for its time limit): one global keyboard ring (inset on a sidebar
    row's frame and the switcher, gap plus blue ring elsewhere, none after a click); an open menu keeps its drop shadow,
    and its highlighted item has the ring after a keyboard open and none after a mouse open and hover;
  - clicking an epic row only navigates, the chevron alone expands its agents (a page visit leaves rows as left, no
    auto-expand);
  - rows show numbers while Alt is held (no `/v1` request, no DOM change outside the sidebar, nothing in a focused text
    field), Alt+1 opens the first row, Cmd/Ctrl+B hides and restores the sidebar with focus on a row, j/k/arrows move,
    l/h expand and collapse, Enter opens;
  - Enter on a chat row focuses its prompt while a click does not;
  - tree rows (a chat row and an epic row share a title x; an expanded epic's nested agent row shares its parent's title
    x, status column and menu button x and has no icon unless it is a Fix agent's wrench; a Queue agent has the same
    button, its menu Copy ID only; at 1280px the button shows on its own row's hover or focus and not its parent's, and
    in a touch context every row, nested included, shows it). A chat draft row (made with `gx agents drafts create`) has
    the same Rename, Move to workspace and Remove menu;
  - Rename opens the form with the current name and the snapshot agrees on the new one. Design draft rows (the seeded
    "ws-draft"): status "Draft" and never "Needs you" or "Working", an Alt number that Alt+n opens the draft page with,
    a row menu of Rename, Move to workspace and Remove only, Rename opens the "Rename draft" popup with the Slug field
    (a bad slug shows the page field's message, an empty one clears the slug and the label falls back to the prompt),
    Remove on a non-empty draft opens an `alertdialog` popover on the row's ⋯ asking "Remove <label>? Its prompt and
    images are deleted." with Cancel focused and Remove, and on an empty draft acts at once;
  - each deletion is checked with `gx designs drafts list`.
- **Workspaces touch**
  - (scenario `workspaces`; split from Workspaces for its time limit): at 744px and 390px a swipe left closes the open
    sidebar, a swipe right from x=150 opens it, a vertical drag does not, and at 390px a swipe from x=5 (the system
    back-swipe edge) does not;
  - at 1280px nothing swipes the docked sidebar. At 744px picking a row closes the sidebar, the jump menu is a popover,
    and Epic, Ticket and Design pages do not scroll sideways;
  - at 390px an item outside the active workspace opens through the switcher, a tap outside a menu closes it and Move
    swaps in place with a Back row;
  - a chat row's menu (Rename opens the popup, which fits the 390px screen with no sideways scroll, and renames the row
    and `gx agents list`; Stop asks to confirm in an `alertdialog`; renaming the Exited chat works in gx only; Remove
    confirms in an `alertdialog` popover, removing the open chat leaves its page);
  - a CLI rename reaches the sidebar through visibilitychange and pageshow with the stream blocked;
  - focus after a real menu closes ("+ New" then New workspace…, the switcher's New workspace…, New
    chat focuses Title
    at 1280px and New workspace Title; at 390px New chat and New workspace leave the panel focused);
  - New design opens a draft page with the Prompt focused, pressing it again on the empty draft's page reuses that
    draft, and leaving an empty draft by navigating removes it;
  - at 390px a draft of another workspace opens from the jump menu and the active workspace switches;
  - the New chat form and a new draft's project field start on the project of the open Design or chat page, then on the
    Epics filter when it picks one project, then on the last used project (a draft made in "side" makes it the last used
    one; a chat created in "demo" takes that over and the Stats page forms show it). Footer: Epics, Stats
    and the settings button are one size with centered icons (25px at 1280px, 34px at 390px), the
    settings icon is three dots and no path, and with the paused and
    offline indicators shown the status button replaces Stats, no box shrinks, and the footer stays on one row with no
    overflow at 1280px and 390px.
- **Chords**
  - (scenario `workspaces`; split from Workspaces): the Leader key opens the Chord box at the bottom
    right (chip ⌘E and
    Meta+E on a Mac context, Ctrl+E and Ctrl+E elsewhere), keeps a Message box draft, opens nothing over the large
    editor sheet, the command palette or a modal;
  - Esc and an unknown key close it and change nothing, a mouse move leaves it open, Leader then c types no c, Esc on a
    Working chat opens no Stop confirm, Esc in the Questions view closes only the box, and Cmd/Ctrl+K and
    Cmd/Ctrl+P open nothing while it is open;
  - Leader then c opens the New chat form (the c row and the palette's New chat open the same form, on the open Design
    page's project) and d opens a draft page with the Prompt focused and no dialog;
  - on an empty draft Leader then x removes it at once and leaves for the Epics page, and on a non-empty one r focuses
    the slug field and x opens a modal dialog "Remove <name>?" with Cancel and Remove (`gx designs drafts list` agrees);
  - on a live chat the Chord box lists the chat's own chords (r, w, s, m, y, x), a separator, then the app-level group
    (c, C, d, b Focus sidebar, B Big prompt box);
  - y copies the chat's ID and toasts "Copied <id>", w opens the "Move to workspace" picker and m the "Switch model"
    picker (Esc closes each);
  - Leader then x asks "Stop and remove ...?" in a modal (a chord has no button to anchor on) with Cancel focused, n
    cancels and leaves the chat, y confirms and deletes it (`gx agents list`) and shows the agents list;
  - the x row is red and reads "Remove" on a chat and on a Fix agent page (which opens the same confirm);
  - a Design page shows s "Star" and y "Copy ID" but no r, m or x, a Queue agent shows y "Copy ID" and never Star, and x
    does nothing on either;
  - Leader then Shift+`B` is offered on every page: the row reads "Big prompt box" when big mode is off and
    "Normal prompt box" when it is on, it doubles every prompt box's rows (also from
    inside a vi box, keeping text, caret and mode), and it does nothing
    while any layer, the large editor included, is open;
  - on a chat page Leader then r opens the Rename chat popup (the c, r, x rows show; the row reads "Rename"; the Message
    box draft stays) with focus in the Title field and the current name selected, Tab reaches Cancel then Rename, an
    empty name disables Rename, Esc keeps the name, Enter renames: the sidebar row and the page heading show it with no
    reload, `gx agents list` agrees and the Claude fake's input holds `/rename <name>`;
  - the palette's Rename row opens the same popup;
  - the open chat is renamed and another chat keeps its name;
  - a chat removed from the CLI while the popup is open makes the popup show the refusal and keep the typed text;
  - no r row and no "Rename" palette row on a Design page, a Queue agent, a Fix agent page, the Epics page and the
    agents list. Last, on a new tab with its own history: the box has no "Back" or "Forward" row on the first page;
  - Leader then `,` and `.` move through history (the row at an end is absent), also with the sidebar hidden;
  - Leader then Shift+`,` closes the box and keeps the address;
  - Leader then `,` back to a chat opened with Enter from its sidebar row focuses its prompt again.

### `united.e2e.ts`

- **16. Needs you (+63, 28, 29, 30).**
  - Last step, on a second `start("pr-flow-ci-failing")`: the epic's card is in Needs you with "CI failing", its reason
    and an enabled Try again;
  - after the click the card leaves Needs you and reads "Fixing CI" (the fake gh still reports the check failing), and
    `gx server epics` shows PR 412. The One-off card's ⋯ holds Copy ID only. Then the working
    Implementation reads blue,
    not Design purple: the card and the sidebar row run the comet with `data-tone="running"` and no `data-arc`;
  - the sidebar word is "Fixing CI" with no attempt count, the card keeps "(attempt N of M)" and has no "...".

### `dirty-trunk.e2e.ts`

- **59. Stash, merge and restore.**

### `nav.e2e.ts`

- **Nav buttons**
  - (scenario `workspaces`, declares one reload; needs Chromium and WebKit): at 1280px Back and Forward are greyed out
    on the first Epics page and the sidebar header reads Scratchpad, Search, Hide sidebar, Back, Forward;
  - their state follows two sidebar row clicks, a ticket link, Back, the browser's own back and a reload;
  - `Meta+[` and `Meta+]` arrive with `defaultPrevented` false;
  - a hidden sidebar leaves no Back or Forward button;
  - at 744px and at 390px the sliding sidebar shows the five buttons, and it stays open after Back
    and after Forward. A new
    page on `/` and one on an unknown address land on `#/epics` with Back greyed out and `navigation.canGoBack` false;
  - hovering that Back shows "Back (⌘E ,)" or "Back (Ctrl+E ,)" in Chromium and in WebKit;
  - at 390px with touch, a tap on Forward moves, keeps the sidebar open and shows no tooltip.
  - **Nav keys**
    - (scenario `workspaces`): from the first Epics page, repeated Leader then `j` opens the sidebar's rows from top to
      bottom and `k` walks back;
    - at each end that item row is absent and the key keeps the address;
    - the collapsed `paused-epic` and `inv-epic` and the closed "Other" section are skipped and stay closed;
    - Leader then `,` returns to the previous item. A step from the Epics page into a chat does not focus the Message
      box, and a step from a focused Message box to the neighbour chat keeps focus in it. The keys work and the sidebar
      keeps its state when hidden at 1280px (Back too), in select mode, and at 390px closed and open. At 1280x420 on a
      new tab, `k` opens the last row and scrolls it into view. There, with the list scrolled to the top and the sidebar
      hidden, `k` then `j` step away and back; Cmd/Ctrl+B shows the sidebar with the last row in view and focused. In
      "gx bugs" the closed "On hold (1)" section is skipped and stays closed.

## Pause, queue and Codex (`pause`, `codex`)

### `pause.e2e.ts`

- **Every pause reason recovers.**
  - On `#/t/demo:paused-epic/08` the ⋯ holds Copy ID (copies `demo:paused-epic/08`) and Start over, no Cancel run;
  - Start over from the ⋯ anchors under the ⋯ and from the footer on the footer button, and its
    confirm stays off until
    a reason is typed. Ends with a snapshot check (no `herdr_unavailable` or `herdr_text` key, no "herdr unavailable"
    text), then starts the `herdr-leftover-work` scenario: the "Session mismatch" pause names the removed herdr runner,
    offers Retry and Start over, and Retry ends it with the ticket running on PTY.
- **A process storm recovers.**
  - (scenario `process-storm`): the card is labelled "Too many processes", says gx cannot recover alone, names the rule
    that fired and the biggest process names with counts, offers Retry and Start over, and Retry ends the pause.
- **213. Question card, long question and One-off Cancel**
  - (scenarios `long-question`, `one-off-question`): the long title clamps to three lines in a static card with "Answer
    question" main and "Resume without answering" secondary at 1100 px and 390 px (both buttons inside the viewport);
  - Earlier rounds sits below the card;
  - a One-off's "Cancel run" and its confirm cancel the ticket.
- **214. Answer page, history, note and Send**
  - (scenario `long-question`, declares 3 reloads): "Answer question" pushes `/answer/<address>` with
    "← Ticket" and the
    heading;
  - the question shows once with its asker label, no Agent's notes and no bubbles;
  - the Send footer does not move when the body scrolls and the column is narrower than the viewport;
  - "← Ticket" and the back button each go back one entry;
  - the pick and note survive a ticket round trip and a reload clears them;
  - at 390 px with a shortened visual viewport the header hides and "Send answer" stays in view;
  - Send lands on the ticket page with the "Answer sent" card (title, `A: <label>`, note, Agent's notes above, Show
    question) and back does not return to the form;
  - `gx server tickets show` lists the answer;
  - a reload keeps the card;
  - a deep-linked send of ticket 02 replaces the entry.
- **215. Answer page, stale and permission refusal**
  - (scenarios `long-question`, then `permission`): a CLI answer shows the stale banner at once (text kept, only "Back
    to ticket", no Send);
  - `replaceQuestion` swaps ticket 02's question while its ticket page is open, and "Answer question" then opens the new
    question with the note kept, no pick and no banner;
  - the answered address shows the banner and a missing one "Ticket not found";
  - with the live agent blocked at a permission prompt the send is refused with the answer kept, the ticket page shows
    the Permission request card; the Queue agent's chat shows Approve and Deny only (no Note, no Dismiss), its Show
    screen opens the screen with Enable typing, Approve
    replaces the sheet with the hidden ticket ask with no reload and then the ticket page card is gone, and the second
    send lands on the ticket page with the answered question; on a fresh `permission` start the Queue agent blocks on a
    plan dialog gx cannot approve: no card in its chat, and the screen opens from the banner's Show screen and from
    the ticket page's Show screen. Both offer Enable typing with no Keys group before the confirm; a reopened screen
    asks again; from the ticket page, after the confirm a typed digit moves the agent on and the typing controls go
    while the screen stays open.
- **Retry lifts the pause.**

### `codex.e2e.ts`

- **117. Default harness setting.**
- **118. Codex queue rows.**
- **120. Codex rate-limit wait.**
- **119. Codex approval card (+121, +122)** (the ticket page offers only "Show screen";
  `gx server agents answer` allows and denies), then a web answer to a plain chat's one-question card;
  also the error-pause Retry (121) and the Codex
  design run (122).

## Layout and navigation (`jump`, `phone`, `modes`, `menu`)

- **`jump.e2e.ts` 22. Back link count, then the phone layout:**
  - the sidebar footer's Epics button (a menu button, not a link; its Epics item opens the page) shows a badge that
    counts every card that needs you on any page and follows the server;
  - the page title is not a button;
  - Cmd/Ctrl+K opens the jump menu on the Epics and Agents pages;
  - the Command palette step: Cmd/Ctrl+P opens it (filter focused, centered) on the Epics, Epic, Agents, Stats, Settings
    and Design pages (chat box included) and a second press closes it, the eight rows show by name, Next question lands
    on a Needs you card, Toggle AFK flips the gear menu's AFK switch, and on a phone the palette is a full-screen sheet;
  - the Design drafts steps (the flow makes two drafts with New design from the palette, which lists no Start design row
    and, off a draft page, no Rename, Move or Remove row, while on a draft page the entity rows Rename, Move to
    workspace and Remove come first; Cmd/Ctrl+K with an empty filter shows both in a "Design drafts" section, the row
    has the icon, the label and "Draft" and its menu lists Rename, Move to workspace and Remove; moving one to a second
    workspace (`gx server workspaces create`) takes it out of the empty list, and a search shows it under "Other
    workspaces" with the workspace name; a search by label or project name finds a draft; Remove names the draft in an
    `alertdialog` and deletes it, and the jump menu closes before the confirm opens; picking the row opens its page);
  - the registry rows: Cmd/Ctrl+P on the Epic page lists the epic's Hold (not "Take off hold") above New design and the
    eight commands, ending with Toggle AFK, and on the Design page offers Stop and Hold;
  - a Cmd/Ctrl+K row's ⋯ offers Hold for an epic, Stop for a Design with one live session, and Rename,
    Move to workspace
    and Remove for a chat draft (Leader then `c` makes the draft, shown under "Chat drafts" with "Draft");
  - on a phone the sidebar slides in over the page, keeps the badge and lists the draft row, whose menu removes the last
    draft;
  - the Show diff steps (last, at 1200 px, restarting on `worktree-diff` and `epic-diff`): on `worktree-diff` a plain
    chat, a Design, a claimed ticket, a paused ticket with a worktree, the Queue agent chat and the Fix agent chat list
    "Show diff" in the palette's "This page" section and in the page's menu (before Rename on the chat), and the chat in
    a separate clone and the unclaimed ticket do not;
  - running it from the palette opens the `worktree=chat:`, `design:` and `ticket:` Diff URLs;
  - on `epic-diff` shape `merged` an epic and a done ticket show it, it opens the same URL as their "View diff" link,
    and the link still opens the Diff page;
  - on shape `running` the `quiet-impl` epic has neither.
- **`phone.e2e.ts`:**
  - a card's meta sits below its title and the answer and fix buttons are full-width tap targets;
  - on the Epic page (`mixed`) and on the ticket page of `demo:paused-epic/08` (second start, `paused`) at 390px the ⋯
    is the last control of the heading's row, on the heading's line, flush with the row's right edge, 40px square, with
    no sideways scroll;
  - Start over from the ticket ⋯ opens the bottom-placed dialog at 390x500 (visual viewport shortened, reason field
    tapped and focused) and the popover anchored on the ⋯ at 390x844;
  - **41. Phone, Design draft page** (New design opens the draft page with no dialog and the Prompt focused; at 375px
    the stack is the header, the project and slug bar, then the composer card (header band with the ⋯ menu, the
    Prompt, a bottom row), the same order as desktop; the paperclip sits left of Start design at the right edge; with
    the prompt empty Start is `aria-disabled` with no hint text and keeps its width; at 375px Start design is one
    line inside the card, and a blocked Start (a bad slug) shows its reason as a tooltip, opened by a tap; a file
    picked through the paperclip, its thumbnail click opens the viewer and returns without starting a design; at
    744px the image badge is still before Start design; at 390px the ⋯ ends the title row of the design draft page,
    then of a chat draft page (second start, `chat-draft`) and of an archived epic page (third start,
    `bulk-actions`, after `gx server epics archive demo:bulk-merged`));
  - **24. Phone, Design page** (Send is dimmed until an answer exists and named "Send answers"
    on a phone; a swipe right on a question card, with one question too, leaves the sidebar closed and a swipe left
    moves to the next question; at 390px the footer is one row of the Add a note row and Send with a 44px row and
    a 44px-tall Send pill, the composer menu in the band above, no separator and 12px above and below;
    a visual viewport 300px shorter with the question box focused hides the title block
    and leaves the tabs with the ⋯ at the end of the View toggle's row, and restoring it brings the title back with
    the ⋯ ending its row; a chat page (second start, `workspaces`) has the same placement; the ⋯ menu shows Effort
    and Tier but no Model row, the footer reads the model, and "Open design epic" reaches the epic page; Auto menu shows
    Advance and Queue and Queue flips; at Branch the Queuing countdown strip sits above the footer with a Cancel at
    least 36px tall; Cmd/Ctrl+K opens a full-screen jump sheet).
- **`modes.e2e.ts`:**
  - at 760px the Epic page gets the wide layout and Cmd/Ctrl+K opens a popover jump menu (and 62. Card columns).

### `scratchpad.e2e.ts`

- **Scratchpad**
  - (scenario `ready`, declares one reload): at 1280px the sidebar header's Scratchpad button opens it, typed text is
    saved to the server and is there after a reload;
  - a pointer drag on the title bar moves it and a drag on the corner resizes it;
  - at 1000x420 it stays inside the viewport and right of the sidebar;
  - a change saved from a second browser context shows with no reload;
  - at 390px it fills the screen and a page change closes it.

### `limits-timed.e2e.ts`

Shared steps are in `limitsKit.ts`. The scenario's shapes and control file are described at the top of this file.

- **240. Refresh now**
  - scenario `limits-timed`, shape `fresh`. The panel's two title rows show `2m ago` and the enabled icons
    `Refresh Claude usage` and `Refresh Codex usage`;
  - a Claude press with the reading fakes held shows `reading…` and disabled, spinning icons in both rows and keeps
    the old numbers; the release shows the lower numbers and a green `just now`;
  - a Codex press reads both providers too;
  - shape `high`: a Claude press shows a Claude weekly number of 90%.

### `limits-failures.e2e.ts`

- **272. Refresh failures**
  - scenario `limits-timed`, three starts. Shape `fail-claude`: a Claude press leaves its row at a red
    `failed · 2m ago` with the old numbers and an enabled icon, while Codex reads `just now` in green;
  - reopened at 280px, the panel is inside the viewport, "Claude limits" stays one line high beside that read time and
    the refresh icon is inside the panel;
  - a held then released press turns both rows green with new numbers;
  - with both fakes logged out, and then hanging past the fixture's timeout, both rows turn red `failed · …`, the
    icons are enabled and the numbers stay;
  - shape `no-codex`: the first press drops the "Codex limits" section, nothing is red and Claude reads `just now`;
  - shape `no-number`: after a failed `gx usage refresh` the panel has no title row, read time, red text or refresh
    icon.

- **`cleanup.e2e.ts` 198. Cleanup:**
  - scenario `cleanup-list`, with the clean job hold rewritten to stop before every row;
  - the ⋮ menu's "N safe" equals the "Safe to remove" count, and the entry opens Cleanup;
  - rows of `demo` and `second` and the chats of `notes` are listed, and at 390px "Clean up N items" is in the
    viewport; choosing `second` shows only its rows and sets `?project=second`;
  - "Ask an agent about demo" shows "Agent running on demo" with "Open its chat", and the advised `dirty-wt` row
    shows "Keep" with its reason, unticked;
  - "Add code review" on `shipped-epic` of `second` removes its row and adds one open code-review ticket;
  - Cancel in the dialog removes nothing; with `dirty-wt` ticked the dialog says what is "Lost for good:";
  - the held job's "Cleaning N of M" is focused and shows again after leaving the page; after the release the
    folders, branches and `quiet-chat` are gone, `idle-wt` and `prototype/sketch` keep their branches, `merged-02`
    says "Not removed" and `landed-epic` is on the Archive page.

- **`find-text.e2e.ts` 286. Find text:**
  - scenario `find-text`. On the Epics page Leader then `f` opens the window; a word with no match shows no rows and
    "retry" shows the server's seven rows;
  - the arrows move the selection and Enter opens the selected row's page;
  - the Command palette's "Find text" row opens the window again and Escape with text typed closes it;
  - on a phone the sidebar's Search button, then "Find text inside items" in the jump menu, opens it, and a tap on a
    row opens its page.

## Stats, health, disk and checks (`stats`, `health`, `disk`, `checks`)

- **`stats.e2e.ts`:** **268. Stats section switcher: URLs, shared params and phone** (scenario `limit-burn`, one
  declared reload; pins and the one-request rule are in vitest)
  - 1100 px: sidebar with the ten entries and the current one marked, no Spend header button; each entry opens
    `#/stats/<slug>` and its section; `#/stats` lands on throughput; an unknown slug ends on throughput and Back leaves
    to the previous page;
  - Project and Range carry between old sections; the Spend URL has neither; no `group` reaches Cost;
  - 390 px: no sidebar, a "Section" dropdown with the same entries.
- **`stats.e2e.ts`:** **184. Live token ledger (and 182. Stats limit burn, phone)**
  - (declares one reload, on the stats route, so the Web performance counts start from a real hard load; also: web
    performance counts rise after a click and a hidden page, the Include
    dev toggle round trip, and the Hard loads and Route changes tabs with their cards);
  - the Tokens card tooltip totals match the CLI's `tokens_spend` groups after each live append (the lines carry
    request ids, spend.db counts a response once per request id); the groups are spend.db's (Chat, Design, Other,
    Queue, Queue implement), so One-off and Judge do not show;
  - the "Spend (est.)" card shows the seeded Codex spend (Chat $1.25 on the no-project day, Queue $1.25 for a
    checkout plus a worktree session on the next day); a $0.25 Chat record on a day with an unreadable rollout
    and the day with the Claude interval cut say "may be incomplete: <Harness>"; the no-bar day 15 days ago has
    no bar; "Unassigned (whole range)" shows only with a project picked;
  - pin round trip: "Tickets merged" then "Pause endings" are pinned through the real server;
  - a second page of the same login loads both under "Pinned" in pin order, and shows an unpin after it gets focus;
  - layout on the default range: 3, 2 and 1 card columns at 1160px, 800px and 390px, charts 110px high, no bar wider
    than 22px and no sideways scroll;
  - "Claude Agent groups" card on `range=30` (the live seed has no ticket, so all spend is unassigned Other; the CLI is
    the oracle): Day tooltips for the boundary date, the observed zero (no coverage flag), the unavailable date and the
    interrupted date (spend and "Incomplete coverage"), all groups listed at $0.00 on the zero day; the CLI's
    Other share beside the live lines' groups, with its reason disclosure; Week (Sunday start) keeps the interrupted
    and unavailable weeks flagged with their sums and leaves the pie unchanged; one project shows its own share
    without Other and keeps the coverage note; the "2 weeks" range follows the CLI's first date and total;
    on a phone the card and share stay inside 375px in Day and Week with no sideways scroll;
  - **57. Stats, Grilling and Design sections, phone and wide.**
    - (scenario `design-stats`: the Grilling cards stack on a phone; the five Design boxes show in one column on a
      phone and three at 1440px, with no sideways scroll).
- **`health.e2e.ts` 81. Tray popover (and 82. Tray offline).**
- **`disk.e2e.ts`:** **76. Disk banner and Clean now (and 78. Clean now fails).**
- **`checks.e2e.ts` 67. Set up checks, save to repo (and 68. save to project.json, 69. refused commit, 70. phone).**
  - (the dialog's "Verify tests" and "Daily full run" are separate groups and the recommendation note shows; Daily
    full run Yes makes a Daily full check Schedule (every day, 02:00, Late limit 2 hours); for `auto`, which has one
    already, the dialog has no Daily full run group and no note)
- **`checks.e2e.ts` 266. Projects page journey.**
  - scenario `checks-missing`: Epics menu "Projects" opens the page with "checks missing" marks for `auto` and `demo`.
  - "Scan with an Agent" for `demo` opens the `check-scan-demo` chat; back on Projects the dialog says a scan chat
    is already open, and "Open scan chat" lands on the same chat.
  - Add project starts at the home folder; the folder list shows folders only (no file, no `.ssh`, no hidden folder).
  - Adding a real git repo opens the checks dialog with "npm run test" found; saving to project.json clears the mark
    and `gx server checks` reports `missing: false`.
  - The same folder again toasts "already added as"; a plain folder is refused inline ("not a git repo") and the
    dialog stays.
  - A row click lands on `#/epics` filtered to that project; Settings lists it in "Settings scope".
  - At 390 px the page, the Add project dialog and the checks dialog have no sideways scroll.

## Rest screen (`rest`)

- **`rest.e2e.ts`:** **277. Rest screen, Break (R1) (+127)** (127's steps are merged in)
  - (shape `break`: the Rest screen shows an `mm:ss` countdown and a second page of the same server shows the same
    message; at 900px the mascot, message, sub-message, label, time, rule note and "Unlock anyway" are in order and the
    app behind is inert, at 375px the same order with a smaller mascot; "Unlock anyway" opens the input with its hint, a
    matching sentence enables the button, the click clears both pages and `gx rest --json` shows no period;
    `#/stats` shows one Break and one Break unlock in "Mental health").

## Editor (`vi-editor`)

- Cmd-Enter in the agent composer's editor closes it and sends;
  - then in a Working session's large editor, the first Esc leaves insert mode and opens no Stop confirm, the
    second opens it.
- 1280px mouse: an 860 by 680 modal;
  - mode text left of the footer;
  - Cmd-K over it;
  - 1280px touch is at most 680px high.
- 390px: `j` moves one screen line inside a wrapped paragraph;
  - a click resets the column `j` keeps.
- Tab and Shift-Tab never leave the editor;
  - Tab leaves no tab character;
  - touch cycles editor, Esc, Done.
- Inline vi box and big prompt box (flow A, scenario `workspaces`, 1280px mouse): with vi on the Message box is the
  editor named "Message" and its mode pill reads INSERT;
  - Esc gives NORMAL, `v` VISUAL, Esc then `i` INSERT, and `dd` empties the text with the pill staying NORMAL;
  - `/` opens the panel inside the box and `:q` shows "Not an editor command";
  - on a Working chat Esc in INSERT opens no confirm and the next Esc in NORMAL opens the Stop confirm,
    whose "Keep working" closes it;
  - Leader then Shift+`B` doubles the box height with text, caret and mode unchanged, and the Chord box then
    reads "Normal prompt box";
  - a second page in the same context opens already big, with no reload;
  - Leader then Shift+`B` over the large editor changes nothing;
  - Cmd-G opens the large editor in INSERT and Cmd-G closes it with caret and selection back (a NORMAL box stays NORMAL,
    a VISUAL selection comes back as the caret in NORMAL);
  - the focus ring shows on focus and is gone on blur;
  - Cmd-Enter sends, empties the box and the pill returns to INSERT;
  - a touch context shows the textarea with no pill;
  - a mouse at 390px still shows the editor;
  - vi off through the CLI turns the box back into a textarea with the same text.
- Inline vi box in the Questions view (flow B, 1280px): in the note box of the `design` scenario (Q8b), `n` and `p`
  typed in INSERT stay in the text, Esc in INSERT keeps the view and the box, and Esc in NORMAL leaves the box and keeps
  the view open;
  - in the `design-text` scenario's text question Q13 "Name the migration" the answer box shows the pill, Esc in NORMAL
    blurs the box and focuses the question's own row with the view still open, and Cmd-Enter sends the answers.

## Auth and settings (`setup`, `login`, `settings`)

- **`setup.e2e.ts`:** **99. First-run setup (+100)** (the merged 100 steps run in the same flow).
- **`login.e2e.ts` 102. Login (+104 certificate help).** (The rate-limit hold, 103, lives in `LoginPage.test.tsx` and
  `server/webauth`.)
  - Also two PWA steps with a registered worker: a signed-out reload shows the sign-in screen, and a 401 still signs the
    page out (one declared reload).
- **`dev-mode.e2e.ts` Dev mode (menu flip, status journey, settings row, PWA)**
  - (scenario `dev-mode`): the Menu's Dev mode row reloads two open pages onto Vite's page (the fake's, `vitefake`,
    which has no gx UI and no event stream, so the way back is `gx server settings-set` and a hand reload; two loads
    counted);
  - `installing` then `starting` shown as the Menu's "Dev details" hint, then running swapping the page onto Vite's (one
    reload);
  - from `starting` a crash shows "Vite is down" in the hint and the toast with no reload, the submenu offers Restart
    Vite, and the Dev mode row clears the key and the Dev details row;
  - the Settings row for `server.web.dev-frontend` (Web UI, Display and development) turns it on with no confirm dialog;
  - PWA step (declares three reloads): Dev mode on leaves no registration and no `gx-shell-` cache, off lets a fresh
    worker activate.
- **`settings.e2e.ts`:** **106. Sign out another device (+107, +110, +111)** (the merged 107, 110 and 111 steps run
  in the same flow; 110 is the CLI web reset moving a signed-in page to setup).
- **`settings-page.e2e.ts`**
  - (scenario `settings`; the herdr step uses scenario `herdr-config`, whose config says `agent-runner: herdr`, so the
    Agent runner control, started first, shows `auto` pressed with the removal notice under it and its options are
    `auto`, `headless` and `pty`, no `herdr`): **200. Settings page, global journey (+201)** (201's steps are merged in;
    the sidebar lists the seven global categories;
    a number and a duration reach config.json with the other keys intact and a newly set key raises
    its group's chip by one; one declared reload shows them; a refused save keeps the draft with "Not saved:"; Reset
    removes the key; the judge limit and the two Fix batch limits show 2, 4 and 77000 and save to config.json;
    the Desktop section holds OS banners and Sounds; at 900 px the Notifications section shows five
    channel switches and 18 kind rows with "Cost jump" checked after "Budget and usage",
    a chip click writes and restores that channel's list in config.json, turning
    Telegram off keeps its token and chat id and dims its chips, and a bad kind typed in the search results is refused
    with "Not saved:"; the Push section's "Server-wide Push" switch off keeps the contact email, dims the Push group and
    the Push chips (still editable) and shows the strip's Push switch off, and on again restores it; on a phone the kind
    row's chips sit under the name at the row's width and the strip has two columns with no sideways scroll; secrets are
    never in the read response or the DOM and a set Slack webhook is not echoed; Access holds the listen address, the
    allowed hosts and the one-time code switch; Display and development and Watchdogs open; a startup-only key (Agents,
    Runner wait) says "Restart needed to apply"; a Models cell opens `dialog "Choose model"`: an effort step writes
    the effort key and keeps the picker open, a typed name shows the `Use "<text>"` row and writes the model key only
    after Confirm (the cell reads "<short> · <effort>"), the top row "Default" writes `""` and keeps the effort, and
    ↺ clears both keys, each checked in config.json (the fixture lists no models, so no row pick); the unset judge
    cell reads "Worker model", offers it as the top row and keeps following the worker; the 390 px section opens the
    Models picker with no sideways scroll;
    `#/settings/s/web-ui`, `cpu-watchdog` and `process-watchdog` land on Access, Watchdogs and Watchdogs; the
    Keybindings section lists the two Leader keys and vi escape with the "Press it to see the chords" help and no chord
    letters, the defaults `cmd+e`/`ctrl+e` each work on their own platform (pages with `navigator.platform` and
    `userAgentData` faked), a Leader key of `e` is refused with "Not saved:" and the draft stays while `alt+e` saves, an
    empty Leader key opens no box on that platform, changing the Mac key to `alt+j` on the settings page reaches a
    second open page with no reload (`alt+j` opens its box with the header `⌥J`, the old `alt+e` does
    not), at 390 px a
    section, the phone home with the scope picker and the project's section list have no sideways scroll, and picking
    the project lands on `/settings/p/<project>` with no Account);
  - **260. Environment variables, global** (scenario `env-vars`, 390 px): Add writes `agents.env` to config.json;
    a tap opens a row with its name and value; a change saves, Cancel writes nothing; a second tap leaves one editor;
    a long value is cut on its row and whole in its box; Delete removes the row; `GX_AGENT`, `1BAD` and a repeated
    name are refused with "Not saved:" and the file stays the same; `XDG_RUNTIME_DIR=/x` saves; "Reset to default
    (none)" leaves no `agents.env` key.
  - **261. Environment variables, project** (scenario `env-vars`, 390 px, project `web-app`): rows show Global,
    Overrides and Project chips; a changed Global row writes an override and "Use global" drops it; "+ Add variable"
    with a global name overrides it; a name already in the project list is refused with "Not saved:" and the file
    stays the same; an emptied Global row writes `PATH=`; Delete removes a Project row; "Remove project variables"
    removes the list and closes the editor; deleting the only entry leaves no `agents.env` key, no "Added" chip and
    no link.

## Claude login (`claude-login`)

- **245. Claude logout and recovery** (`claude-login.e2e.ts`; shapes `ok` then `logged-out`)
  - a logout under a running Queue agent shows a toast whose "Open" lands on `/settings/claude`, with no dialog and
    no `auth login` call;
  - the logged-out strip shows on Epics, an epic, a ticket, Agents, a design, Stats and Settings;
  - the ticket stays claimed, its commit is not merged and no pause shows;
  - a message to a chat shows the "Claude is logged out" failure box with Retry disabled;
  - after the login works the strip goes, the Queue agent gets `continue` and its commit is merged, and the chat
    gets nothing until Retry, which it answers; no text says `claude /login`;
  - a server that starts logged out recovers with one more test request, releases the held ticket and sends one
    "Claude login works again" notification.
- **246. Claude web sign-in** (`claude-login.e2e.ts`; shapes `logged-out` then `ok`)
  - the dialog shows both steps with "Log in" disabled, as a bottom sheet at 390px and centered at 1280px;
  - a closed dialog, a reload and a second browser join one `auth login` process, Settings shows "Signing in", and
    "Cancel sign-in" closes both and kills it;
  - a bad code keeps the link and the process; a refused code, a failure, 15 minutes and no link each end the
    sign-in with their text and "Start again";
  - a server restart during a sign-in kills the process and the open dialog shows "Login failed", "gx restarted.
    Your login did not change.";
  - a good code shows the account and plan, sends one test request and leaves no link or code in browser storage;
  - on `ok`, "Log in again" in Settings succeeds without the paused-tickets line and shows the new account.
- **Claude locked keychain and early warning** (`claude-login.e2e.ts`; shapes `locked`, `ending` and `ok`)
  - the locked strip and the Settings chip "Keychain locked" show; "Check again" says "Still locked.", then
    "Could not check the login. gx tries again.", then removes the strip;
  - an unlock over a logged-out login switches to the logged-out strip with one logged-out notification;
  - the early warning's close hides it in one browser, over a reload, until 24 hours pass; a second browser shows it;
  - on and after the shown date it says "today", then "may have ended", has no close button and holds no ticket; a
    sign-in from it removes it;
  - a sign-in over a locked keychain shows the locked dialog with no link and no `auth login` call; "Check again"
    shows the link step, or the success state when the login works;
  - a keychain that locks during a sign-in kills the process and shows the locked dialog.

## Restart and migration (`restart-run`, `migration`)

- **`restart-run.e2e.ts`:** **139. Restart with a failed migration**; **141. Restart server, tab reloads (+130, +142)**
  - (also covers the merged 130 and 142 steps: Escape keeps the pid and the confirm changes it;
    the other tab shows "New version" and keeps its unsent text).
- **`migration.e2e.ts`:** **169. Migrating state holds scheduling**;
  - **173. Failed start and Migration block.**
  - 169's banner reads "Migrating tickets: <project> (1 of <m> projects), step 1 of <k>" while held.
- **`dev-build.e2e.ts`** (scenario `dev-build`): **271. Dev build card** (the card's place and checkout path, 390 px,
  Build during a held restart check and after a failed one, a bad config, Dev mode on, no card on `no-checkout`);
  - **224. Dev build runs** (two pages follow one build through close, reload and a failing dry run; a second start
    answers `build-running`; "Show output" opens a 180px box at the newest line, which follows appended lines, keeps its
    place after a scroll to the top and follows again after a scroll to the bottom);
  - **225. Dev build succeeds** (a good build runs the restart check again with Restart and Build off, the server's pid
    holds until the click, a reopened dialog checks only once, an older held check released last is dropped, and
    "Restarting..." has no card);
  - **226. Dev build fails** (a failing `make` opens the output with the exit code and the CLI's log path, also on a
    reopened dialog and at 390 px; a missing `make` is named);
  - **229. Dev build changed checkout** (a running build keeps its path and "Cancel build" while `server.web.dev-dir`
    is removed or set to `checkout-2`; after the cancel `checkout-2` shows no result or output, and `checkout` brings
    both back; a cancel with no checkout removes the card).

## Agents tab (`agents-*`, shared helpers in `agentsKit.ts`)

- **`agents-sidebar.e2e.ts` 73. Agents sidebar.**
  - Scenario: `agents`, 1280 px. The shared sidebar is the only `complementary` and lists the agents;
  - the Agents page has no session list of its own. A stopped session's row reads "Exited" with no reload;
  - a removed one leaves and a newly created one arrives.
- **`agents-create.e2e.ts`:** **85. Create session**
  - (the worktree session's slash first prompt holds U+1BCA0 and lands once; first the Agents page "New session" button,
    which focuses Title; then the sidebar footer "+ New" > "New chat"; the first session picks the Light tier row in the
    model picker and launches `haiku` with no effort, since this fixture lists no effort levels; the model-label step
    reads the composer's "Open model picker: Sonnet" button);
  - **88. Phone, Agents page** (the page alone with the sidebar slid away; "Show sidebar" and a row open a session; the
    footer "+ New" is an anchored popover that flips above, and its "New chat" opens the form as a bottom sheet).
- **`agents-tiers.e2e.ts`:** **95. New Agents tab session tiers.**
  - The model button opens `dialog "Choose model"` with the Default, Light and Strongest tier rows; Worker launches
    `claude-sonnet-5-5`/`medium`, Strongest `opus`/`max` with tier "strongest", and resume keeps the tier and effort.
    The resumed chat's picker shows the Opus row checked (the fixture lists no effort levels, so no stepper).
- **`agents-session.e2e.ts`:** **75. Read a session** and **75. Tools in flight and Interrupt**
  - (a second flow, split for the 45 s slow limit, holds every `agents-tools` step: from "on `agents-tools` a session
    with only a shell call" through the 390px steps, and renaming the Working chat; the first flow holds the rest; the
    first flow also starts a New chat on the claude trust dialog (`requireTrust()`): the chat shows a trust card with
    "Yes, I trust this folder" and "No, exit"; the Chat view shows the "Starting the agent" line; back in Questions,
    Yes and Submit answer it, and gx then types the first prompt once; the
    header has no standalone Promote button; its "..." menu holds "Promote to Design" and "Rename" (which opens the
    popup); renaming the Working `agents-tools` chat types `/rename <name>` into its input while its turn runs and the
    session stays Working; the shared sidebar has no Unread mark, so viewing a session is checked as the server's unread
    flag clearing; on `agents-tools` a session with only a shell call shows the working card with the task
    `make test` (the chevron "Expand tasks" lists it as a task row), and the second session's card reads
    `2 running` and lists `make test` and the subagent `Survey the sessions code`; the Stop pill on the Working
    `agents-tools` sessions: Esc on the page opens the "Stop the agent?" confirm with its Stop button focused and
    Enter confirms, Esc from the Message box opens it, the command palette takes Esc first, Esc closes the confirm
    with the session still Working, the gx-driven Design session and Queue agent have a disabled Stop pill (the
    Design one is enabled after "Turn on composer"), `gx agents interrupt` ending the turn removes an open confirm
    and refuses on an idle session, a click on the Stop pill and then Stop confirms on a Chat session, Esc on the
    idle session does nothing, and the fixture restarts before the 390px steps because those need Working
    sessions; the Stop pill's tooltip names Esc at 1280px, and at 390px it has no key and Esc opens no confirm;
    on scenario
    `agents-interrupted` the four sessions (Claude and Codex, Chat and Design) each show one "Turn interrupted"
    separator and no `[Request interrupted by user]` bubble; on scenario `agents-notices` each of the two sessions shows
    its own fixed notice text (untrusted read, missing composer marker) and Dismiss removes it; flow **14. Working row**
    (`design.e2e.ts`, scenario `design-working`) also checks that the design chat's row has no `running shell` text and
    the shell is a task list row `make test`, and interrupts the Working Design session: Esc on the Design page and on
    the session's Agents page (after "Turn on composer") opens the confirm with Stop focused and Esc closes it with
    the session still Working, then the Stop pill on the Design page confirms and the session leaves Working);
  - **103. Rate-limit hold.**
  - Scenario `agents-chat-times` (serves the verify tickets of the chat times; no flow yet): a Claude Chat session and a
    Claude Design session whose transcripts span the previous year, the day before yesterday, yesterday and today
    (set from the run's clock; pin browser and fixture to UTC). The Agents chat holds 70 entries, so the 60 shown start
    on yesterday and 10 earlier ones are cut, plus a folded tool group, a `Context compacted` row, a `Turn interrupted`
    row and one line with no `timestamp`. The Design session holds a tool run with a finished subagent as the first
    entry of yesterday, and a tool run with nothing to show as the only entry of today; the subagent page has timed
    lines.
- **`agents-composer.e2e.ts`:** **269. Send and draft (and Promote to Design; a `/cost` holding U+1BCA0 runs once)**;
  - **270. Send refused**;
  - **93. Shared draft (+189, +194)** (the merged 189 and 194 steps run in it;
    the second page, the Agents page of the Design session, picks Chat and turns the composer on first).
  - **275. Next prompt**
    - Scenario: `next-prompt` (a Working chat and a Working Design session, each held until the flow cues it). On the
      Working chat at 900 px: the placeholder says the text sends when the agent is idle; Send next shows the amber
      strip and empties the box; a second one joins it (divider, "Added to your Next prompt. One turn will run.");
      a second page shows the same strip. Edit moves the text back into the box with the moved note and the strip
      goes on both pages; images sent with a Next prompt come back as thumbnails. Cancel needs no confirm and removes
      the strip on both pages.
    - The Stop pill (and its confirm's Stop) gives "Held: the agent stopped" with Send now, Edit and Cancel and a
      plain Send in the box; Send now
      delivers the text. At 390 px the strip fits the viewport and the phone send row shows. A `finish` cue sends
      the waiting Next prompt as one user message.
    - The Design session shows "Auto-advance may go first" and the same placeholder. A crash (`exit` cue) leaves the
      strip held with Edit and Cancel and no Send now; after Restore it stays held until Send now.
  - **76.**
    - Scenario: `agents-promote`. The chat header's ⋯ menu offers "Move to workspace". After the send,
      the Sent messages
      popup shows the sent text as its newest row with the pill "Chat · <session name>". After the send steps: on a
      Claude and a Codex session with one message, type a draft and click Promote to Design. Pass: the fake agent
      receives `/gx-promote-to-design` (Codex: `$gx-promote-to-design`), the draft stays, no dialog opens. The button's
      disabled states and its absence on Design and Queue agents are in `AgentsPage.promote.test.tsx`.
- **`chat-images.e2e.ts`:** **189. Send images**
  - (`agents`, 1280 px: one image with no text, then three images and text with Cmd+Enter; the chat shows grids and no
    `[Image #N]` or path, `gx agents chat` lists the messages; the same on a Codex session; a `/compact foo` prompt
    holding U+1BCA0 with two images pastes both images before the command and runs once).
- **`inline-pictures.e2e.ts`:** **287. Inline pictures in a chat**
  - (scenario `inline-images`, shape `cases`: a named picture shows under its text; Tab and Enter open the viewer and
    Escape returns focus to the picture; at the newest line the chat stays at the bottom as held pictures load; at
    320 px a far picture is not requested until a wheel scrolls near it, and a line of text keeps its position when
    the held pictures above it load).
- **`viewer-zoom.e2e.ts`:** **267. Viewer zooms and pans a long screenshot**
  - (scenario `composer-states`, 1000x800 window: the chat with the tall image opens in the viewer; double-click
    toggles Fit and 100%; at 100% the rendered width times the pixel ratio equals `naturalWidth`; Ctrl+wheel grows the
    image; a drag moves it. Real layout and pointer input that jsdom cannot give.)
- **`chat-draft.e2e.ts`:** **209. Chat draft page**
  - (scenario `chat-draft`: `#/chat-drafts/<id>` shows the brief with Start and Remove, and the page's ⋯ is the
    far-right control of the title row, right of the Title field, listing Rename, Move to workspace and Remove; a new
    last sentence typed and Start pressed at once reaches the chat's first message, the draft row gone, and with the
    snapshot held the page shows "Starting chat…" and never "Session not found"; the chat opens on the draft's
    `opus`/`max`; the old draft link, opened by a hash change, lands on the new chat; with the `start-fail` hook armed a
    Start on the new-worktree draft keeps the draft and shows the error without a worktree note (the unchanged
    worktree is removed), and Start again opens a chat in a new worktree named after the draft; Remove on a draft
    created by CLI deletes it after the footer's `alertdialog` popover (its own Remove button) and starts no chat; an
    empty draft's Remove, and Leader then `x`, act at once with no confirm and leave for the Epics page; the Codex
    draft launches `codex` with `--model gpt-5.5-codex` and high effort; a held upload then a
    failed one block Start with its reason in a tooltip opened by focus; a refused edit (worktree `../out`) shows the
    error and keeps the draft and no new chat; with `save-fail` armed the save icon shows "Not saved, retrying" until
    the hook is removed, then the draft saves. The Chat drafts popup on another draft page shows the started draft, then
    the removed draft as its newest row. No Design-draft failure hook exists, so a Design Start failure is not covered.)
  - (command menu, on new Claude, Codex and new-worktree drafts: `$` on the fourth line of the Codex brief lists
    `$review-skill` under the line, and `agents commands --dir <root> --harness codex --kind '$'` is not degraded)
  - (`/co` on the first line of the new-worktree draft opens under it; near the bottom of the brief it opens above;
    at each place it is about 6px from the line, inside the brief card and off the line)
  - (at 1280x440 the full `/` list scrolls inside the menu, and ArrowDown reaches the last row)
  - (while the textarea scrolls the menu moves with the line and changes side; out of view it hides and Enter only
    adds a line; back in view it returns)
  - (390px touch context: the menu sits under the line, a tap on a row fills it and keeps focus; at 390x440 it stays
    in the card with a whole row)
  - (vi mode switched on and off with the draft open: `/` opens the menu each time, and Enter fills in the vi editor)
  - (vi editor: the first Escape hides the menu in INSERT, the second shows NORMAL, and moving back onto the command
    opens none)
  - (vi editor: the menu moves with the scrolled line and changes side; a `$` word near the bottom opens above; vi mode
    off brings the textarea back)
  - (the new-worktree draft lists the project root's commands; picking the `feature` folder lists `feature-only-skill`
    after the save, as `agents commands --dir` does, and "Source folder" drops it)
  - (the Codex draft's header button reads `Open model picker: GPT-5.5-Codex`; the Claude draft's picker Codex tab
    opens the `$` menu at once, with the save held, and saves harness `codex` with model and effort back at
    Default; after a reload the brief is unchanged and `/` lists Codex built-ins)
- **`agents-preview.e2e.ts`:** **223. Option preview card**
  - (scenario `option-preview`, shape `all`, 390px then 1280px: the pane shows the first drawing and then each tapped
    option's; the composer is hidden with no sideways scroll; the pane is under the options on the
    phone and beside them on the wide screen; a note and Submit reach `gx agents chat`; a plain question asked next
    has a sheet taller than half the screen and no "Chat about this"; then shape `multi`: a pick stays on its
    question and can change,
    Submit stays off until all three are answered, and all answers reach `gx agents chat`; then shape `wide-long` at
    390px: the pane scrolls sideways and the page does not; "Show the preview full screen" opens a view named
    `A One function` that scrolls both ways, and Close returns with the pick kept; then shape `screen`: the card shows
    the highlighted preview; a pick without a preview shows "This preview is on the terminal screen." and no
    full-screen button; a note and Submit reach `gx agents chat`). After each Submit that closes the card, the chat
    ends in Chat: no sheet, no View switch, the composer shows.
- **`subagent-page.e2e.ts`:** **216. Subagent page**
  - (scenarios `subagents` and `card-pages`, 1280px then 390px, one `subagents` start per shape: `claude` links the
    running subagent as `<description>` (no arrow) from the working card only, with no log link, on the Agents
    page (folded tools
    entry opened) and on the Design page; a click from the Design page opens
    `#/agents/<id>/subagents/<call id>?from=<that page's path>` with the subagent title as heading, the browser Back
    returns to the Design page, "← Back to parent chat" returns to the Design page too, and a reload
    keeps the page; the
    subagent file grows and the new message shows with no reload; at 390px the running page and the file-gone page
    ("Transcript no longer available") have the header inside the viewport and no sideways scroll. `finished-handback`
    shows the finished call's log link once on the Design page, below the folded group on the Agents page and once with
    it open, and it opens the page. `card-two-running`: the CLI chat read names each call's state; with the group folded
    and open only the finished call is a log link and the running ones are plain text in the open list; the running
    subagent's page has the Working row `Working · Read tickets/frontier.go` and no working card; a `tool_result`
    appended to the parent turns that subagent into a log link on the Design page with no reload, removes its card link,
    and the chat page and CLI agree. `nested` links the nested call, its back links go to the parent subagent page and
    then the session, and a direct open of the nested call id shows the session and the level above in the breadcrumb;
    then from the Design page the nested card row and the grandchild's log link open with that origin, the breadcrumb
    level keeps it, and back goes to the parent subagent and then the Design page. `file-call` at 920px and 390px: on
    both subagent pages the Working row reads `Working · Read server/sessions/chat/tasks.go` and
    `Working · Edit …/decisions/server/sessions/current-call-labels.md`; at 390px the tool and file
    name are inside the
    viewport with no sideways scroll, and the long path is the part cut. `codex-nested` shows the child's nested
    `spawn_agent` call as plain text in the tools entry with no link. `card-pages` (`reloads: 1`): on the Design and
    chat pages the card link and the finished call's log link carry the page as `?from=` and the back link returns
    there; a reload keeps the target; a URL with no origin and one with an outside address go to the chat page.
    `file-gone` (log link) and `parent-gone` (typed URL with an origin, no header): back returns to the Design page.)
    **222. Working card live updates (+217)** (217's steps are merged in;
    scenario `subagents`, shapes `card-two-running` and `codex-running-call`,
    the parent transcript quiet throughout: a call appended to a running subagent's file shows in
    the working card with no reload on the chat page and on the Design page; after the tab reports unfocused (hidden by
    a `visibilityState` override) and is shown again, a call appended while hidden shows and so does the next one; on
    the Codex chat page a call appended to the child's rollout shows).
- **`task-list.e2e.ts`:** **208. Task list**
  - (scenario `bg-progress`, one start per shape:
    `claude`'s first visit opens as one line ("4 running", `data-tone="paused"` for the failed task, no list), the
    chevron "Expand tasks" opens 7 rows and "Collapse tasks" closes them; then, expanded, 7 rows: the 4 running ones
    first, then the failed and the "Stopped" one, then a "1 done" row; the same on the Design
    and Agents pages, the subagent name linking to `#/agents/<id>/subagents/<call id>` with no details button, a shell
    row opening its details and command, no Working status row while a task runs;
    on the Agents page, with the `python3` row open, a call appended to the running
    subagent's file alone shows in its row and the open row stays open; the elapsed text of a running subagent, Monitor
    and call row moving with no `/v1/` request; `single-task` shows one row; `codex` shows 3 rows; `old-codex`, after a
    prompt and an appended open `exec_command` line, shows the card's Working header with `make old` and no rows; no
    sideways scroll at 390px with a command block open on both pages; then, with no reload, the working Design's card,
    sidebar row and Design header at 1440px show the Design purple arc (`data-arc="kind.design.fg"`) and the white
    comet, the word is the map's step "Researching" until `gx agent step spec` makes it "Writing spec" (card "...",
    sidebar none); a second start of `subagent-with-inner-task` ends a turn (the card then has rows, no Working header
    and no `data-live`) plus its subagent (the card goes) and starts a turn again, flipping the card and row to grey and
    back to purple and the header to purple with no arc or comet in between). **219. Working card height cap**
    (scenario `bg-progress`, shape `many`, one line with "30 running" first, then 31 task rows (30 running and a
    "20 done" row)
    after the chevron "Expand tasks", Agents page at 390x844: the working card is at most 40% of the
    viewport height, the task list scrolls, the log stays visible above it and the header stays in view after a scroll
    to the last row; an appended 60-line background shell opens, "Show all" scrolls to its last line inside the capped
    card; no sideways scroll).
- **`agents-keys.e2e.ts`:** **156. Key bar and Type field in the screen view**
  - (the screen settles after Type and each key with no Refresh and no extra read, "Screen unchanged", Refresh is one
    plain read);
  - **160. Phone, key input and Blocked notices** (settled rows with "Screen unchanged" at 390px; a readable permission
    prompt is a question sheet whose Yes, No, Dismiss and Submit fit the width, with no notice).
- **`agents-commands.e2e.ts`:** **152. Phone, command menu.**
  - (The New session form opens from the footer "+ New" > "New chat".)
- **`agents-commands-send.e2e.ts`:** **153. Send a command, typed once or nudged, and /clear**
  - (also renames the Codex chat from its "..." menu: `gx agents list` shows the name and no "Send failed" card; the
    Codex fake records no input, so the Go test covers what its pane receives);
  - **154. Commands in a design session** (two flows: `/clear` and `/compact` with keys, Type and Close dialog; Continue
    with the countdown off, which also swallows the first Enter of `/clear` (the action still ends on the new
    conversation) and then an `undecided` `/clear` that shows "1 later step not sent" with the skill step never typed)).
    Flow 153 also swallows the first Enter of `/compact foo` and sends an unknown `/` command to the Codex chat (red
    card with Resend and Restart agent).
    Before the first Send, flow 153 raises a toast (More actions, Copy ID) at 390 and 1280 px, checks that it sits
    top-right below the page header actions, opens "More actions" again with the toast up, and clicks Send while a
    toast is up.
- **`agents-delivery-cards.e2e.ts`:** **212. Delivery cards**
  - (`deliver-cards`, 1280 px: the "May not have been sent" card has no Resend, Copy puts the text as sent on the
    clipboard, Show screen opens the Screen dialog, Dismiss clears it in a second tab and the CLI `gx agents dismiss`
    then refuses; the "Send failed" card clears on a good send after the agent restarts; the "Unknown command" card
    stays through its own Restart agent and Resend lands the command once).
- **`agents-commands-output.e2e.ts`:** **155. Command output in the chat, cut at 12 lines**;
  - **155. design page, with 159. /exit.**
- **`agents-permission.e2e.ts`:** **157. Close dialog, Agents page and design page (+158 design Allow once on a
  readable prompt; an unreadable one has only Show screen, and Esc from it leaves Blocked)**;
  - **158. Allow once and Deny, readable Claude prompt; held rename of a Blocked chat; refused; ignored Allow key; Codex
    screen.** Each card chat opens on the "Questions (0 of N)" | "Chat" switch with Questions pressed; on the hook card
    an "Other" answer counts and a note does not, and Chat and back keeps both. "Answer on screen" releases the hook
    (exit 0, no output), opens the screen with its key bar and brings
    back no fallback card, also for a question with Option previews. A Codex dialog, readable or not, shows no card and
    a notice with only Show screen; `gx agents keys` leaves Blocked. A readable Claude prompt is answered through the
    question sheet (Yes or No plus Submit sends the option digit; the blocked notice is hidden). The notice stays only
    for prompts with no card: unreadable Claude text gets only Show screen (no Allow once, Deny or Close dialog), whose
    key bar reaches the session.
    The held rename shows the new name in the sidebar
    and `gx agents list` at once, types nothing into the dialog, and sends `/rename <name>` once after the sheet
    answer's digit.
    The ticket ask's Submit, Dismiss on the fallback card, "Answer on screen" and a permission card's Submit each end
    in Chat: no sheet, no View switch, the composer shows.
- **`backlog.e2e.ts`:** **233. Backlog and Start Design**
  - (one test, scenario `backlog`: the Epics menu has a Backlog item and the sidebar has no Backlog
    row, backlogs show 11, 5 and 0 open and Start Design is disabled on the empty one, the 5-ticket backlog's chat
    prints the "Start this Design?" card with all five tickets and a reason each, `drop 1` on the 11-ticket backlog
    reprints the card once and yes prints the Design link, `gx tickets show` of the new map has `kind: map`,
    `destination_unconfirmed: true` and the kept tickets' follow-up addresses while the backlog keeps the dropped and
    the claimed ticket, a second Start Design click opens the same chat, Finish move completes the half-filled map with
    no new chat, and at 390 px the dialog is a sheet with no sideways scroll).
- **`schedules.e2e.ts`:** **203. Schedules journey**
  - (scenario `schedules`, part 1: the Epics menu has the item "Backlog" followed by "One-offs", then "Initiatives"
    and "Projects", a separator after them and the item "Scheduled prompts", which opens `#/schedules`;
    shape `list` shows three rows, the third "Off here"; flipping a
    switch swaps "Off here" and the next run and `gx schedules show --json` reports the switch; "New" opens
    `#/schedules/new`; turning both on-rows off shows the off banner; shape `all-off` shows the banner and "Off here" on
    every row; shape `empty` shows the empty text with its example and "New"; shape `missing-project` shows "project not
    found" in place of the next run; part 2, shape `page`: the row opens the Schedule page with the Title, times,
    project text, "Default (<name>)" harness, Late limit, prompt and four Last runs (Finished, Finished, Ran late,
    Skipped with no link); an added and removed time shows the Save bar and Discard restores; every field edited and
    Saved shows in the list and in `gx schedules show --json`; with the switch off Run now adds a Last runs row with a
    ticket link and the page says "Runs once now"; with the switch on a second Run now says "previous run started";
    "New" opens the page with project `scratch`, Create lands on it and it is in the list; "Delete this schedule" shows
    the inline confirm and returns to the list without the row; shape `paused`: the Paused row links to the One-off
    ticket, whose footer has one button "Cancel run" and whose ⋯ holds Copy ID and Cancel run (no Start over); the
    footer button opens an `alertdialog` "Cancel run of ..." whose buttons carry key hints ("Cancel n", "Cancel run y"),
    and confirming turns the row Cancelled on going back; shape `daily`: two Daily full check Schedules. The fake
    load source is the server hook `GX_SCHEDULES_LOAD_FILE` (file `schedules/load` in the fixture root, seeded high),
    so Release check shows a live Waiting row ("Waiting for load below 1.5 per core (now N)") while Nightly full
    check shows seeded Skipped rows (load, unchanged trunk) and a seeded Last green line; there is no fake clock,
    the set times are seeded relative to now. The Action picker lists the four actions, Daily full check hides
    Command and the stored action is `daily-full-check`).
- **`host-files.e2e.ts`:** **204. Hosted files, wide**
  - (scenario `host-files`, 1280 px; no diagram bundle request (the Pele `lazy` chunk) before a diagram shows.
    `gx files url` on `docs/plans/host-files.md` prints an `https://` viewer link, the viewer shows the Markdown, the
    raw link answers 200 `text/plain` and the stable link opens again; the outside-root symlink, `.env` and a missing
    path all show "File not found", and `gx files url .env` is refused with `path-not-allowed` while the temp
    `shot-1.png` gets a link; `mocks/04-viewer.html` runs in the sandboxed frame: CSS, script, image and
    `fetch('data.json')` work, the `/v1/snapshot` read and the second-origin `fetch` fail, the second origin's
    `<script src>` loads, a `/v1/` write with `Origin: null` answers 403, and the raw link as a top-level page in a
    second page ends on `/v1/files/t/`; the session opens in Questions and links the question card, then Chat links
    the assistant message, the code span, the tool line and the prompt, one `resolve` request per view first shown and
    one more after a new message, with `.env` and a missing path left plain;
    a file deleted after the chat loaded shows "File not found" in its hover card and a dimmed
    link with no underline; `handler.go:42` opens `?line=42` with line 42 marked; the ticket page of `files-epic` links
    its relative and absolute paths, hover cards of a new chat message open per kind (Markdown text, Mermaid svg, HTML
    placeholder with no frame, image, code with line 42 marked, "No preview" for `big.log` and `doc.pdf`), keyboard
    focus opens a card and Escape closes it; the viewer shows `other.md` with the Source toggle, `flow.mmd` as a diagram
    (the bundle is now requested), the HTML mock with its sandbox note, `handler.go` with line numbers, `logo.svg` as an
    `<img>` whose script did not run, and `big.log` and `blob.bin` with Raw and Download but no Source; `doc.pdf` has
    Raw and Download, no Source, and Raw answers 200 `application/pdf` with a `sandbox` CSP; in `host-files.md` the
    relative link is an `<a href>` to the handler's viewer, the relative image loads through the raw route, the
    `mermaid` fence renders, the fragment link scrolls to the heading below the fold and adds `heading=install-steps`
    with no second fetch of the file, and `other.md#install` opens that file at its heading; Copy link in the viewer bar
    puts the same stable link the CLI printed on the clipboard; and a second
    `start("host-files", { shape: "no-main-worktree" })` in the same test still links the absolute path).
  - (last, `mockcapture/capture.js` on the `mockcapture/testdata` pages in a second page, no gx app: the capture of
    `full.html` leaves the live page untouched; the saved document opens at the saved scroll with the root and `body`
    attributes, the portal menu, the form values (no password), the frozen hover and focus styles, `data:` images, an
    empty comment between text nodes, no switcher and no script but the scroll line, and requests only itself; the
    saved copy of `scrolled-boxes.html` opens with each inner box at its scroll, a negative offset and a smooth
    scrolling box included; two rendered parts of one name and a missing style sheet make the capture throw).
- **`context-window.e2e.ts`:** **202. Context badge (stories 1 to 28)**
  - (scenario `context-window`, 1280 px: the badge on Agents and Design composers; "70K" after a usage line with
    no reload, the ring fill grows, a tone per level, the popover (click) reading "N of 130K smart zone"; a fresh
    session, a finished one, a `/compact` one, one with no transcript and a Codex one; a Queue agent's view has the
    badge and its sidebar row does not; the closed Add a note row puts a borderless footer above the button row,
    an open note box puts it in the box; dark scheme; a stopped Design keeps the last count; no model in the Agents
    header. a NoChat Agents and
    Design session (the fixture `nochat` harness; the session list check ignores any other flow) shows the footer
    model, no badge and no `context_tokens`.)
  - Last step of 202, from `costPopoverSteps.ts` (the scenario also seeds the cost-popover sessions; 1280 px and
    360 px): the footer figure is a "Cost details" button (dotted, no
    `data-tone`) on the three priced sessions and absent on a NoChat and a bare Codex one; click and Tab then Enter
    open the dialog; the total equals the figure; four kind rows with `$/M` on the one-model Claude session, "This
    thread only" and the reasoning line on Codex, the one-hour writes line on the multi-model one; By model in wire
    order with role tags and "Priced as", Main and Subagents amounts; the footer line (API list prices, date, "· 1
    fallback", "child threads not counted" on Codex) opens the notes and they are closed on reopen; at 360 px the
    popover stays inside the screen, scrolls inside itself and the line wraps; the context popover has no token
    totals; a usage line appended to `claude-one-model` moves the open popover and the figure.
- **`ticket-writers.e2e.ts`:** **242. Ticket writers' status**
  - (scenario `ticket-writers` shape `writing`: Design `demo:design-epic` at Create tickets, 14 tickets, 5 written,
    2 refused, three running writer subagents). 1440px: `gx server epics --json` names the step;
  - one card per writer with number, title and state per ticket, the totals line and the Progress sidebar count.
  - A real `draft submit` turns a row to `written` and moves the writer's, totals and sidebar counts, no reload;
  - the Epics list card in a second tab goes from "Creating tickets (5 of 14 written)" to 6, also at 390px;
  - "writer 1 ↗" opens the subagent page and its back link returns to the cards;
  - the "Writing view" switch swaps the cards for the chat's composer and back;
  - 390px: no column headers, the state under the title, no sideways scroll, the count in the steps sheet.
  - Real `draft submit` runs and `publish` then turn every row, the totals and the sidebar to
    "14 of 14 published" at 1440px and 390px, no reload; shape `published` loads with the same words.
  - First, shape `planning` (nothing drafted, a working Design session): the switch and "Planning tickets" in
    "Writer status" and the Progress sidebar, "Planning tickets..." in `gx server epics --json`; at 390px too;
    a real `draft` replaces it with the "Main agent" card, no reload.
  - Last, shape `question` (`writing` plus one open round, the main agent's turn ended), 1440px: the switch shows
    "Questions (0 of 1)" selected with the count line; picking an option and "Send answers" returns to Status.
- **`ticket-writers.e2e.ts`:** **244. Resume a Design at Create tickets**
  - (scenario `ticket-writers-resume`: shape `writing` with the fake restart binary and a resume turn, 1440px).
  - "Restart server" while writers run: the dialog says "1 agent is running. Agents keep running through the
    restart", the pid changes, the same session stays live and no "Continue" shows.
  - Auto-advance off, `gx agents stop`: "Continue" shows, the server logs why nothing starts, and the page has
    left Status for Chat with "Session ended". The click brings back Status and its writer cards, and publishes
    all 14; the manifest and the 5 handed-in bodies keep their checksum.
  - A fresh server, writer 1's retry already recorded, auto-advance on: the stop alone publishes all 14 with the
    same checksums, start time and tries; the three retried tickets move to the Main agent, as the reply lists.
- **`model-switch.e2e.ts`:** **205. Model switch**
  - (scenario `model-switch`, 1280 px; the fixture's fake model lists are per harness, and its controls are
    `fixture.modelFakes`: `fake_config` (rewrite it to set a model's `behaviour`, e.g. `hold`, or `modelsFail`) and the
    launch log dirs `claude_dir` and `codex_dir`). The picker's rows, filter, keys and Esc are in
    `ModelPickerHost.test.tsx`. On the Codex chat with the outdated model, one click on the footer model button
    opens the picker while the message box has focus, and one click opens Context, Cost details, the Composer menu
    and the large editor. Then `{leader} m` opens it;
  - Enter on a changed choice logs the relaunch (the held launch keeps the chat Working);
  - the picker then shows the busy note with the filter, models and Switch disabled and the switch route answers a 4xx;
  - after `gx agents stop` the note reads "Resume the session to switch." Switch feedback and
    rollback on the Claude chat, the fake's launch log keyed by its own conversation id (found as the log that grows)
    and a held launch freed by writing `<id>.release`: a held switch logs "Switching to <model>…", the
    footer shows the
    target with a "switching" hint and Send is off;
  - after the release the log reads "Switched to <model>." and the footer keeps the model and effort. A new process
    exiting at start (`exit-at-start`) logs "Switch to <model> failed. Still on <old model>." and the fake logs a
    relaunch with the old flags. A `model-not-found` first message (held old relaunch, "Switching back to…", Send off)
    rolls back the same way, on Codex too, with no "Agent hit an error" and no "switched by hand" in the session menu. A
    fake error of another kind (`error`) leaves the switch in place. Countdown cancel (story 43), on the design session
    with the fixture started at `autoAdvanceDelay: "1h"`: answering the two questions ends a run and starts "Continuing
    in …";
  - a switch with a stale state token is refused and the countdown stays;
  - a switch from the picker on the footer model button stops the countdown;
  - with auto-queue on and the map at `branch` (the scenario's `switch-design-impl` epic), "Queuing
    switch-design in …"
    shows and a switch through the route removes it. The
    page's notice is the "Switched to" line; the "Countdown stopped" text is an OS banner. After the switch the
    session info and the header model name show the switched model. Footer model button (the fixture sets the global
    tiers `agents.claude.model=fable` and `agents.codex.model=gpt-5.4-codex`, which the server matches against): on
    the fresh Claude chat, after a switch to Fable 5.2 and then to the unparseable `mystery-model` (no confirm, no
    history) the name is still the `model-name-button`, and a click opens the picker;
  - on the fixture's Working Claude chat (a slow turn) the note reads "The agent is working. Wait until it is
    idle to switch." with Switch disabled;
  - on the design session the picker names the tiers that Settings use, and "Open Models settings" opens
    `#/settings/s/models`, whose `alias-note` reads "fable resolves to claude-fable-5-1" and which has no note for a
    Codex model;
  - after the design switch `gx config get agents.claude.model` still prints `fable`, and the design session, now on
    the newest model, still has the footer button, which opens the picker. Not covered: the "Uses the model's
    default effort." note (no fixture state), an empty model list (server rule). With the model query failing, the
    server keeps its last good list: the picker still lists all six Claude models and tags `mystery-model` (the fresh
    Claude chat's model) as current. The Agents list and epics page open no picker: that step is in **Chords**
    (`chords.e2e.ts`).
- **`bulk.e2e.ts` Bulk actions:**
  - scenario `bulk-actions`. Every bulk confirm is one `alertdialog` popover on the clicked bar button (above the bar),
    titled with the action and its count, listing the fitting rows, with buttons such as "Cancel", "Stop 2" and "Remove
    1". The sidebar header Select opens the checkbox column and the bar;
  - Move opens the workspace menu above the Move button and moves two Designs and the seeded non-empty draft
    ("bulk-draft", `gx server workspaces list` counts them in the target and `gx designs drafts list` still has the
    draft), and the CLI verb moves two more;
  - Hold on a live Design asks and lists its Sessions, Hold on an epic asks nothing and the empty draft in the selection
    is listed as "can't be held";
  - Stop reads "Stop 2 of 4" with the live Design and the live chat selected (the popover names both, not "Claude Code"
    or "Untitled design" rows that do not fit), confirms once, skips an Exited agent as "not live" and the empty draft
    as "not an agent" (a Design with two live sessions would be skipped as "2 live sessions", covered by
    `selectModel.test.ts`);
  - all four rows stay selected afterwards;
  - the Archive confirm lists the fitting rows (no draft) with one warning for the epic not on trunk;
  - an epic archived through the CLI leaves the selection;
  - bulk Remove of an empty draft alone acts at once with no confirm, while a chat in the selection brings the Remove
    popover listing both rows (Cancel leaves them);
  - a chat alone confirms with "Remove 1" and deletes it (`gx designs drafts list`, `gx agents list`);
  - the footer keeps its width with the Epics menu open and Archive opens the Archive page, as does the Epics page
    header link. The Archive page part: "← Epics" returns;
  - rows match `gx server epics archived` (order, kind, workspace);
  - a click and Enter open the read-only detail (only Unarchive, ticket rows not links; its ⋯ is last in the title row
    and holds Unarchive and Copy ID only, and a ticket card's ⋯ holds Copy ID only; an epic with no
    Retro has no button
    starting with "Retro");
  - the row menu of the archived Design `arch-pair` shows View map and Unarchive (`arch-stamped` has no map);
  - Unarchive from the detail and from a row menu (the epic returns to its named workspace);
  - a CLI archive and unarchive show on the open page without a reload;
  - at 744 and 390 px the page bar, the sidebar bar and the checkboxes work on the Epics and Archive pages with no
    sideways scroll;
  - unarchiving the last row shows the empty state.

### `diff-page.e2e.ts`

- **Diff page:**
  - scenario `epic-diff`, one declared reload, six shapes in turn. `merged` at 1200 px: a first load forced to answer
    500 shows the failed notice with "Try again", and the button (route released) loads the tree;
  - the epic's View diff opens the stamped range in the range chip;
  - a different base ref typed through the edit link and Enter move the tree and the URL;
  - Enter in the tip input applies and closes, Esc and a second click on the edit link close with the chip and URL
    unchanged, and an unknown ref gives an unknown-ref notice and `aria-invalid` on the base input;
  - the commit list opens, a ticket narrows the tree and its row has `aria-current`, the "All commits" row clears it;
  - the file filter is absent at load, `/` shows it focused with no slash typed, and it rebuilds the tree;
  - `p` and `n` move and wrap the selected file and are ignored in the focused filter;
  - the URL holds the file and narrowing and the reload shows the same file;
  - unified is the default and a picked Split survives the reload, the switch changes it, the diff background is the app
    surface and the code is 12.5px/19px in the mono font and the added and deleted accents are the done and deadlocked
    tones;
  - an expand row on the 200-line file shows hidden lines;
  - Load diff on the 5000-line file draws a 70vh box that scrolls to the middle;
  - at 1200 x 320 px the document does not scroll, the diff pane (`diff-pane`) scrolls while the tree column
    (`diff-left`) stays at 0, the sticky path line (`file-path`) stays at the pane's top and the last tree row's file
    opens at scrollTop 0;
  - focus refetch with the tip set to `main`: a commit on `main` plus a window `focus` event adds a tree row and keeps
    the selected file, restoring the selected file to its base content and a second `focus` drops it and selects the
    first row, and with a ticket narrowing a third `focus` keeps the narrowed tree and the highlighted row;
  - a done ticket's View diff opens the Diff page narrowed to it and the commitless ticket has no link;
  - the archived epic's link opens its range;
  - at 390 px the page is unified with Files and Diff tabs and no sideways scroll;
  - at 390 x 300 px the Files tab and the Diff tab each scroll on their own and the document does not. `squashed`: a
    done ticket's View diff lists both files of the epic with no narrow notice. `stacked`: the second
    epic's link opens a full SHA and its branch, and lists only its own file. `running`: each
    epic's link opens its derived base and branch (own branch, blocker's branch, trunk, explicit `base:`);
  - the quiet epic has no link. `unstamped`: empty ref fields, open from the start. `empty`: no link. `missing-sha`: a
    notice without "Reload", no tree, ref fields editable after the edit link.
- **Worktree diff targets:**
  - scenario `worktree-diff`, one declared reload, 1200 px then 390 px. Steps: a chat (chip "Worktree · <id> since
    main@<sha>", no ref inputs or edit link, committed and uncommitted files in the tree, the untracked file's `done`
    dot, the deleted file's `waiting` dot, the ignored file absent, the renamed file's path line "old → new", an image
    body for the untracked PNG, the commit list ending with "Uncommitted changes" and narrowing to the five uncommitted
    files, a reload keeps the worktree, and the worktree's `git status --porcelain`, index mtime and sha are unchanged);
  - a Design and a claimed ticket (chip and tree, the ticket's narrowing to its one uncommitted file);
  - 390 px on the claimed ticket (Files and Diff tabs, chip and commits row inside the viewport, no sideways scroll);
  - the Show diff action opens each agent's worktree;
  - a chat worktree gets a Comment (`c`, `Ctrl+Enter`) and shows its card;
  - the cursor moves, a range is started and a draft holds unsaved text; a window `focus` refetch keeps the cursor row
    (visible), the range and the draft, and the card stays;
  - story 46: a new commit in the worktree and a refetch still list the Comment, and `gx server diff-comments --json`
    on the fixture server prints it under the same target key;
  - the claimed ticket's page (`C`) lists only its own Comment, and the Queue agent chat on that worktree lists the
    same one and not the chat's own;
  - a Design with no worktree shows the "No worktree" notice and a read-only list (side and lines, file name, text, no
    quoted lines, no buttons, links or options); `Enter`, `[` and `]` change nothing; `y` and Copy prompt copy the Fix
    prompt with `Target: wtd-gone` (the saved label) and the quoted line;
  - 390 px on the claimed ticket: tabs Files / Diff / Comments, Copy prompt on its own row under the title, `C` opens
    Comments, `Enter` returns to Diff on the Comment's file and cursor, `C` then `Esc` returns with no jump, the hint
    bar wraps to two lines, no sideways scroll; the no-worktree notice is a plain column with no tabs or hint bar;
  - `gx server diff-comments` lists the gone target's Comment.
- **Keyboard review:**
  - scenario `epic-diff` (one declared reload, shape `merged`), 1400 px, Unified then Split. Steps, each a `test.step`:
  - `j` and `k` move the cursor row, `v` then `j` opens a range (the hint bar shows "end range") and `Shift+j` extends
    it;
  - `o` on the gap above the first change of the 200-line file expands it;
  - `o` loads the collapsed 5000-line file, and after 150 `j` the cursor row is inside the pane and below the sticky
    path line;
  - 205 `Shift+j` stop the range at 200 rows and show "Range limit: 200 lines";
  - narrowing to a ticket keeps the cursor row visible (the file is loaded again with `o`);
  - Split view: `j` walks the deleted lines, then the added lines of `claim.go`;
  - Wrap off on the 700-character line of `docs/guide.md`: after the jump the code boxes and the pane keep
    `scrollLeft` at 0;
  - `c` on the cursor opens the box (focused), `Esc` drops the draft, `Ctrl+Enter` saves a card and the purple gutter
    bar, and the cursor row stays visible next to the box and the cards;
  - a blank text is refused, a text over 10,000 characters keeps the draft and shows the reason;
  - a second page sees a Comment saved in the first without a reload, and a reload keeps the Comments;
  - Copy prompt is disabled on the archived epic (no Comments); on the epic `y` and a click each copy the exact Fix
    prompt (clipboard read);
  - a draft on the big file leaves the view on a far scroll, keeps its text and takes focus again on return; a click
    on the box padding keeps focus;
  - a Comment written in a narrowed view shows only there (gone under All commits);
  - the Comments tab: `C` opens it with the count, each item shows side and lines, file name and text, `j` and `k`
    move the item, `Enter` (a click) focuses the diff on the Comment's lines, and `C` then `Esc` returns with no jump;
  - the cancelled and open ticket Comments show the ticket label and "Not in this diff", `[` and `]` skip them, their
    files draw no card or gutter bar, a jump to one does nothing, and the copied prompt holds
    `Written on ticket <address>`;
  - a done ticket's Comment: the jump narrows the page to that ticket with the cursor on its line;
  - `gx server diff-comments --json` on the fixture server prints the new Comments (file, side, lines, quoted lines,
    text, and the commit of the narrowed one) and the epic target's ticket Comments with their ticket address.

- **`draft-history.e2e.ts` Draft history popup:**
  - scenario `draft-history` (one flow, one reload). Parts, in order, each a `test.step`: Design draft page (the History
    button beside the save icon's slot, Leader then `h`, popup 640 px wide and at most 480 px tall, filter focus and
    typing, rows with pill and details, "images not kept", a paperclip and count, one click restores and closes, a
    taken slug is cleared with a notice, a deleted image gives "1 images missing", the earlier text is the newest row, a
    pick after the server holds the typed text keeps the project and checks `gx designs drafts show` and
    `gx designs drafts list`, the "2 of 10 images" line, the only reload);
  - Chat draft page (button beside the save icon's slot, Leader then `h`, a pick from another harness keeps harness and
    project in `gx server snapshot --json`);
  - idle Claude chat (button right after Add, the shared Sent messages rows, a pick leaves the session alone and focuses
    the Message box, the unsent text becomes the newest row);
  - idle Codex chat (a Claude `/` command keeps its text);
  - Design session (History is a row of the composer's ⋯ menu, no History button,
    the "Design · history-sent-slug" pill);
  - Epics page, Queue agent and Fix agent (no button, no `h` row, `h` opens nothing);
  - phone at 390 px (icon-only buttons, a 32 x 32 px button in the Design composer, the sheet at x 0, top 90 and 390
    wide on a 750 px tall viewport, a tap marks without restoring, Close, Restore).

- **262. Environment variables reach agents** (`env-vars-agents.e2e.ts`; scenario `env-vars`)
  - `GXF_GLOBAL` globally and `GXF_PROJECT` on `web-app`. A Claude queue ticket (`build-claude`), a Claude chat and
    the merge-conflict agent (`clash-claude`) each log both variables in the fixture's env launch log.

- **274. Starred rows** (`starred-rows.e2e.ts`; scenario `workspaces`)
  - Later steps of the same flow: the Jump palette lists Starred first, in order, once; each page (Design, Map, epic,
    chat, drafts) shows the small star and offers Unstar; unstarred pages show no star; the multi-select bar offers no
    Star; an archived epic shows no star; a started Design draft and a started chat draft stay Starred; a chat turned
    into a Design keeps its star and stars the Design; Promote runs on a starred Design.
  - Star from the "..." menu, right after Move to workspace, on a Design, an epic, a chat, a Design draft and a chat
    draft: each row shows the star, keeps its place and has no border or shadow; the menu then offers Unstar, not Star.
  - Pointer over a row swaps the star for "..."; Alt shows the row number. A starred held Design stays On hold; the
    current row and a row in select mode show the star with no ring. A nested agent offers no Star.
  - The Chord box on a chat lists r, w, s, m, y, x, c, C, d, b "Focus sidebar", B "Big prompt box"; Leader then `s`
    unstars (the box then reads Star) and stars again.
  - A second browser context sees the Unstar without a reload; Star sent from two stale menus succeeds twice and the
    row is Starred once; the star survives a server kill and start (`serverCtl`, `ServerControl` on the scenario).
  - A 390px touch context shows the star always, and the button is named "More actions" and offers Unstar.
