# Changelog

## v0.64.8 - 2027-01-02

### Features

- Web chats now ask you questions as cards in the chat, including Small task and follow-up questions that showed as a huge title.
- Chat cards now have a multi-select type, so you can pick several answers to one question.

### Changes

- gx skills now build subagents on the worker tier, even when your setup defaults subagents to a light model.
- `gx-initiative` now requires each Milestone to be a vertical slice.

### Fixes

- Codex chats no longer show whole skill files as if you had typed them.

## v0.64.7 - 2026-12-31

### Features

- Spend charts now include much of the missing Claude spend from 6 October to 12 November, filled in once when the server starts.
- Those days are marked as possibly incomplete, October amounts are estimates, and Design sessions from 6 to 22 October are still missing.

## v0.64.6 - 2026-12-31

### Features

- Image files that an agent names in a reply now show as pictures in web chats, and a click opens them full screen with zoom and pan.
- The Stats page now has Claude and Codex cards that show your daily model spend in dollars by tier.

### Changes

- gx now rebases a conflicting pull request branch itself, and starts an agent only when it conflicts with trunk.
- Closed chats and subagent final reports now show named pictures too, and the file names in them are links.
- Markdown images from other websites now show in chats as links, not pictures.
- A blocked pull request epic's **Merge again** button is now **Retry rebase**, and it rebases and pushes the branch.

## v0.64.5 - 2026-12-31

### Breaking

- `/gx-cleanup` now only advises on unclear items and no longer removes, merges or archives; use the Cleanup page to clean up, and `gx-merge` to merge.

### Features

- The Cleanup page now lists old work from every project, ticks the safe items for you and removes them with one button and one confirm.
- You can now press Leader then `f` to find text inside your open epics, tickets, Initiatives, Designs, chats and drafts.
- The Stats page now charts your Small tasks: how many were delivered or stopped, how long they took, their cost and your questions.
- You can now start an Agent scan from Set up checks, which reads your repo, tries its commands and proposes a config for you to approve.

### Changes

- You can now ask an agent to judge a project's unclear cleanup items, and the menu shows how many items are safe to remove.
- Heavy `gx brief go-test` runs now wait their turn, so at most two heavy test runs happen on your machine at once.
- After an Initiative's Gate, `gx-initiative` now goes on to start the next Design.
- In-app links in chat messages are now clickable, and chats started from an Initiative page show which Initiative they belong to.

### Fixes

- The new-version strip no longer stays after you reload.
- A test run killed for hanging now names the step it was stuck in.
- The epic card now shows a Trunk sync result at once.
- Mock reviews in a gx checkout now use that branch's build, and captures wait for stored parts to load.
- Plus smaller fixes to hanging or flaky tests and server startup.

## v0.64.4 - 2026-12-30

### Breaking

- Web logins now end after 30 days without use instead of 90, so sign in again on devices left idle that long.
- A replaced login cookie value now signs that web login out; sign in again, or set `server.web.cookie-rotation` to `false` to stop new swaps.
- Web Restart and `gx server restart-now` are now refused during merges, mock checks or agent starts; wait for that work to finish.
- Cleanup now refuses to remove a worktree linked to a live chat; run `gx agents link-worktree --clear` in that chat first.
- Cleanup no longer treats a branch as merged when one of its merge commits holds changes of its own, so it may refuse to delete it.

### Features

- You can now attach any file, such as a log, PDF or zip, to a chat, new-agent draft or New Design draft.
- You can now change a presentation by chatting beside its slides, or in a tab on a phone, and watch the slides update without reloading.
- The Stats → Spend page now charts average cost per session for each Agent group, and a "Cost jump" notification warns you when it jumps.

### Changes

- The web login cookie now gets a new value every day, so a cookie taken from recorded traffic stops working.
- The Restart dialog now lists the work blocking a restart and turns the button on once it is done.
- Cleanup scans now take seconds instead of minutes.
- `gx server cleanup` without `--project` now lists old work from every project.

### Fixes

- One broken worktree record no longer stops the Cleanup page from loading.
- Mock reviews no longer loop on live cards or background images whose address changes on every run.

## v0.64.3 - 2026-12-29

### Breaking

- A changed-file or `--since` `gx check` now skips tests when lint fails, and tickets cannot finish on that run; `--tests-on-red-guards` runs them anyway.
- `gx tickets ask` now accepts `difference:` or `unit:` only on `yes-no` questions, or `options` questions with an `approve` option (`fork: chain` is exempt).
- `gx tickets verify-plan` now refuses plans that leave a spec's Mock states line without a story.
- `gx tickets mock check` now fails when two shown parts share a `data-mock-part` name; give each part its own name.
- `gx tickets verify-parts` now refuses duplicate draft slugs and corrupt Design draft manifests.
- Ticket hand-in now refuses Go test runs over a `/...` tree with more than 20 test folders.
- `gx agents link-worktree` now refuses a worktree subfolder; use the worktree root.
- Epic detail JSON no longer includes `rebase` or `old_base_tickets`; update scripts that read them.

### Features

- A new Stats → Checks page shows run times, run counts and failed tests for your checks, and you can pin its cards.
- A new "Tickets per Ready epic" setting (default 40) caps each batch of follow-ups, and gx opens another epic when one is full.

### Changes

- Claude implement tickets and their subagents now use the 5-minute prompt cache, which lowers cost.
- Related follow-ups, including those in neighbouring folders, can now share a ticket, even across waiting Ready epics.
- gx now uses less CPU and memory and logs fewer repeated warnings.
- The spec writer now checks layout, spacing and focus choices against the mock, and asks you when the mock cannot show them.
- Check records are now kept for 90 days instead of 30.

### Fixes

- Only required pull request checks now decide CI state, so an optional failure no longer shows "CI failed" or starts a fix.
- A pull request description with `##` headings is no longer read as empty, which cancelled the PR text.
- A dirty feature worktree now delays the merge instead of starting a pointless conflict agent.
- A stuck branch push no longer blocks stopping or restarting the server.
- Claude Code's folder trust dialog is recognised again.
- `gx tickets section --help` now shows that flags go before the address.
- Plus smaller fixes to the web UI, mocks, the queue, pull requests, test reports and `gx` commands.

## v0.64.2 - 2026-12-29

### Features

- You can now jot things down in a Scratchpad, one auto-saved note shared across pages and devices, opened with Cmd+O or Ctrl+O.
- You can now find stopped or removed chats on a new Closed chats page, search and read them, and restore them.
- You can now attach a pull request you opened by hand to its epic, so gx watches it like its own.

### Changes

- The epic page now shows one "PR activity" card with a single "PR #N" button, plus Try again and the CI notice.
- Implement agents now get shorter instructions, so they read less before their first edit; run `gx skills install` to get them.

### Fixes

- Chats continued from another folder no longer lose token counts, context usage or turn errors.
- Opening a PR no longer fails with a push error when two attempts for the same epic run at once.

## v0.64.1 - 2026-12-28

### Breaking

- Create PR is no longer offered, and is refused, for projects that merge locally, so use Merge there instead.

### Features

- You can now ask any chat for a presentation and get a link to it, using the new `gx-presentation` skill.
- You can now browse and search presentations on a new Presentations page, and present them in full screen with keys or swipes.
- You can now stop a PR open that keeps failing, from the epic page or with `gx server epics stop-opening-pr`.

### Changes

- Create PR now puts the epic first in the queue and opens the draft by itself once the PR text is written.
- The epic page now shows the PR's three stages (waiting, writing, opening) and says why an open failed.
- Epics in Awaiting PR that already hold a finished PR text open their draft on the first poll after the update, even with Auto-PR off.

### Fixes

- Cancelling a ticket while its agent is still launching no longer leaves the agent running and marks the ticket done.

## v0.64.0 - 2026-12-28

### Breaking

- The `skills.pr-text` setting is retired and can no longer be set, so move your instructions to PR text notes on the Settings page.

### Features

- Chats now show a running skill's steps beside them, `gx-small-task` reports its own, and the new `gx-progress` skill teaches yours to.
- You can now search and star the links from a chat, using the header button or Leader `u`.
- You can now write notes that guide PR titles and bodies, for all projects or just one.
- Claude and Codex agents can now save presentations with `gx presentations`, which checks them and keeps their history in git.

### Changes

- A ticket now waits up to 120 minutes, instead of 60, for a background task before it pauses.
- Mock checks now ignore text that differs only in a time or date, so live ages are no longer asked about in mock reviews.
- The Questions per epic card on the stats page now shows the maximum instead of p95.

### Fixes

- The question card's Send button no longer stays off when Claude ends a turn with background shells running.
- Mock repair now compares the whole screen state, so explained differences on unlisted parts no longer reach you as questions.

## v0.63.1 - 2026-12-27

### Breaking

- A Design can no longer be named or renamed to a name used by another epic, even an archived one, or an existing branch.
- `gx tickets ask` now refuses `fork: chain`, so use `gx tickets mock hand-over` and re-answer tickets already paused on that question.
- Choosing "Fix the build" for a part the mock cannot show now needs a note before the review can finish.
- `gx tickets mock groups` now takes difference ids instead of four fields, so update any scripts that call it.
- `gx tickets add --parent` now refuses a child ticket listing a screen its parent already handed to mock review.
- The mock check now fails for a verify ticket that has `## Stories` but no `Mock states:` line.

### Features

- You can now mark follow-ups urgent so their Judges get free slots first, and agents flag serious bugs with a reason.
- The stats page has a new Questions per epic card, showing the average and p95 over a rolling 7 days.

### Changes

- The mock flow asks fewer repeat questions, and one "Keep the build" answer covers the same difference on every screen.
- Epics ready to be queued now show a blue "Ready to queue" label with a play icon.
- Merged sidebar rows now show a green check.

### Fixes

- A part the mock cannot show no longer blocks the check or the finish.
- Wording-only mock fixes no longer start a verify round, and editing web test files no longer makes mock results stale.
- Starting a design session from a draft now shows a spinner instead of leaving the Start button in place.
- Plus smaller fixes to mock checks and ticket claiming.

## v0.63.0 - 2026-12-25

### Breaking

- gx rejects child implementation tickets estimated above 60,000 tokens, so split larger tasks into smaller tickets.
- If your branch lacks `webui/src` commits from main in a project with `testutil/gxfixture`, update and rebuild before running `gx mock save`.
- Use `gx tickets mock check` to record web mock results, as `gx tickets mock add` now accepts only `unchecked` for web mocks.

### Features

- Choose "Rebase on main" from an epic's menu to save work in progress, rebase active ticket branches and follow each step.
- Mock review groups differences before merge and highlights changed areas on screenshots so you can zoom in and request fixes.
- Search for a model and adjust effort in the same picker across drafts, running chats and Settings.
- Filter Follow-ups by title or ticket number.
- Choose "Already merged" to close a ticket whose changes are already on the feature branch.

### Changes

- Design asks fewer questions in rounds and shows the agent's choices and omitted extras in Final review before creating tickets.
- You can now switch between mock versions on one approval card.
- HTML, image and SVG previews now open even when the file exceeds 2 MB.

### Fixes

- Claude Code now runs slash commands at the start of long prompts.
- Question cards with previews now show a text box when you pick "Other".
- Mock review now checks the epic's branch and keeps your answers if a screen fails to open.
- A pending Claude question no longer holds up a server restart.
- A conflicted merge in the web or terminal UI now rolls back automatically.
- Stopping a server right after a restart no longer hangs while waiting for the server process to exit.
- Plus smaller fixes to terminal rendering and subagent status.

## v0.62.0 - 2026-12-22

### Features

- Turn on "Bionic reading" in the sidebar menu to bold the start of each word in chat text and question cards. It is saved per browser.
- Run `/gx-small-task <idea>` in any chat to handle a small change without a Design. It makes a worktree, builds, checks, then merges or opens a PR.
- New `gx worktrees add` command makes a worktree and branch from the CLI. `gx agents link-worktree` links a chat to a worktree, so its Worktree diff shows that folder.

### Changes

- The composer's Auto switches now appear as menu switch items.
- The retry prompt now has clearer wording when the paused session cannot simply continue.
- Removing a merged chat worktree now checks for a live chat first.

### Fixes

- The Working card no longer stays red after a failure has recovered.
- Cancelling during the post-login check now answers correctly.
- A Codex folder-access dialog is now re-answered.
- Plus smaller fixes to slice arrows, sibling merges, and CLI and test tooling.

## v0.61.5 - 2026-12-21

### Changes

- Starred "Needs you" rows now sort above unstarred ones in the sidebar.

### Fixes

- Design Continue prompts now type the project-qualified map address.

## v0.61.4 - 2026-12-21

### Changes

- The sidebar gear menu is now a "Sort & group" menu with an On top switch, Group by and Sort options.
- Follow-up rows now sit at the bottom of the sidebar.
- Working cards now use the standard font for all their text.

### Fixes

- The workspace selector title no longer shows "Needs you".
- Fixed the phone menu layout and the switch knob in the new menu.

## v0.61.3 - 2026-12-21

### Changes

- The chat Questions view is flatter. The raised card is gone, and the model line now sits next to Submit.
- The chat header subtitle now shows the project, session directory (as `~`) and ticket. It wraps on small screens.
- Chat and Design drafts now share the same editor look and vi mode tag.
- Chat and Design page headers now have a separator line, and the working card header uses the standard font.

## v0.61.2 - 2026-12-21

### Changes

- The composer button row now shows the current vi mode as a tag.

### Fixes

- Menus no longer show a white arrow.

## v0.61.1 - 2026-12-21

### Changes

- The web composer now uses the full width of the conversation on wide screens and lines up with the conversation padding.

## v0.61.0 - 2026-12-21

### Breaking

- An agent can no longer finish a ticket while its mock states are unsettled, and a fork link must settle inherited mock states. Record each state with `gx tickets mock add` or hand it over.

### Features

- Chat and Design now share one composer card with a model, context and cost header, a menu for rare actions, and a large Send button that is easy to tap on a phone.
- Every image opens in one full-screen viewer with Fit and 100% zoom, pinch and pan, a filmstrip and Undo for removing. The composer shows one thumbnail with a count badge.
- Chat and Design share one working card with a labelled Stop pill. Banners, countdown and queued messages sit in one fixed stack above the composer.
- One model switcher now works on Chat and Design, so a Design session can change its model. Drafts get a launch picker and a full-page card.
- The server can move a running epic onto the latest main. It saves each agent's edits, rebases, and lets agents continue in their old sessions. A failed rebase restores every branch.

### Changes

- Toasts that have actions now show a Dismiss button instead of an x. A push is skipped while a visible web tab already shows the same toast.
- The draft composer menu no longer has a redundant Remove draft item.

### Fixes

- The phone composer keeps Send pinned to the right, and the chat log stays in view with the keyboard open.
- The design draft form no longer clips the sides of the card.
- Plus smaller fixes to the Questions view, the image viewer and long catalog lines.

## v0.60.1 - 2026-12-19

### Features

- A new Projects page lists your projects. You can add one from a dialog with folder completion, and gx then helps you set up its checks.
- You can turn on strict HTTPS for the web UI with `server.web.strict-tls`. Web logins now show the TLS version, and a new Blocked connections section lists refused handshakes.
- Spend bars are now buttons. Click one to see the sessions behind it, with search, sorts and a step breakdown, and spikes get a marker.
- The Diff page has a Comments tab. It lists all Comments, including ticket Comments, with previous and next keys and a jump to the line.
- Chat on a phone has one composer with send inside it. Design pages show Slices in a tab beside Questions and Chat.

### Changes

- The README now leads with the web UI. CLI, TUI and configuration docs moved to `docs/`, and a new `SETUP.md` helps a coding agent set gx up for you.
- Spike-marked records no longer count in Spend totals, stats or Design counts.
- CLI commands start faster and use less memory, because they no longer link in the whole server.

### Fixes

- A Codex session that was live now recovers after a restart.
- Inline Codex image previews show in chat again.
- gx now answers Codex's startup dialogs on its own.
- Plus smaller fixes to the Diff page and the spend dialog.

## v0.60.0 - 2026-12-17

### Features

- You can now send a message while a chat or Design session is still working. gx shows it above the prompt box, lets you edit or cancel it, and sends it when the session turns idle.
- On the Diff page you can move a line cursor with the keyboard, pick a line range, and write a Comment under those lines. Comments survive a reload or restart.
- Copy prompt turns all Diff page Comments into one fix prompt that an agent can use with no other context.
- The web chat now shows when each message was sent: a time pill on hover, focus or tap, and day dividers for Today, Yesterday or the date.
- The Spend section can now split bars by Design step or Slice step, and filter by step, using the same names as the Epic costs page.
- You can reorder Slices that have not started, with a command or with arrows on the Design page. gx refuses a move that would break a dependency or the queue.

### Changes

- The Epics menu now ends with a Follow-ups section, one line per project. The old inbox footer button is gone.
- New ready follow-ups now go into a new ready epic.
- The server uses less CPU, because it no longer reparses follow-ups or scans PATH again for every judge.

### Fixes

- Page headers wrap their inline content, so the title stays on one line on phones.

## v0.59.11 - 2026-12-16

### Changes

- `gx brief --repeat` now prints a "slowest tests:" block with each test's max elapsed time over all runs.
- `gx brief sort-failure` prints `slow: <test> (...)` when no run failed but the test took longer than the go-test slow limit, instead of calling it a flake.
- A failed follow-up no longer gets its own sidebar row. Its project's waiting row now shows a red "N failed" count, or "N follow-ups failed" when nothing is waiting.

## v0.59.10 - 2026-12-16

### Features

- `gx check --auto` runs what the project's affected-verify setting asks for, either `--affected` or `--full`. Verify agents no longer run a full check on an affected project.

### Changes

- `gx check --auto` in a later collect round now tests only what changed since the last passing `--auto` run of the epic, not since trunk.
- The Working card in the web UI now has three fold levels, so you can choose how much detail it shows.
- Switching mock variants in a prototype now replaces the history entry, so leaving a mock no longer takes many Backs.

### Fixes

- The affected-verify setting now shows under the project Checks editor. Before, it was hidden.
- Link text in the stats sidebar is now readable.

## v0.59.9 - 2026-12-15

### Features

- A project can now run its full test suite once a day on a clean copy of trunk. The run waits for a quiet machine.
- The Schedule page shows daily runs, their waiting state and the last green commit. The checks setup dialog and the Schedule form let you turn it on.

### Changes

- gx uses much less CPU when idle. The token poll and the claim pass now skip work when nothing has changed.

## v0.59.8 - 2026-12-15

### Features

- Click the "≈$" figure in a session's composer to open a cost popover. It shows cost by token kind and by model, the prices used, and what the estimate leaves out.
- The diff page header now has a word wrap toggle.

### Changes

- The context popover now shows only the context window. The total-tokens block moved into the cost popover.

### Fixes

- On a phone, the star next to a long page title no longer wraps onto its own line.

## v0.59.7 - 2026-12-15

### Breaking

- Two chords moved: Focus sidebar is now Leader then `b`, and Big prompt box is now Leader then Shift+`B`. Update your muscle memory.

### Features

- You can now star a sidebar row, card or draft with Leader then `s`. The star is kept by the server, so every machine shows it.

### Fixes

- You can now prompt a Queue agent from the composer when it is idle. Before, it answered "no session". The unknown-session text now says why.

## v0.59.6 - 2026-12-14

### Features

- The Spend section now has a gateway period card. It follows your stored spend limit and shows head numbers, your share and the period windows, on desktop and phone.
- `gx check --affected` runs only the tests that your changes touch. Go uses the import graph, web uses `vitest related`, and it falls back to a full run when it cannot tell. Turn it on in the check config or `project.json`.

### Changes

- `gx check` now warns about config keys it does not know instead of failing. An older gx no longer blocks on a repo config that a newer gx wrote.
- A paused ticket now shows an "Agent working" badge after Retry prompts its live agent. A busy agent gets a try-again message, not a raw error.
- `gx evolve` now reports why a writer was refused, so a retro can see the reason.

## v0.59.5 - 2026-12-14

### Features

- You can now set environment variables (`NAME=value`) on the web Settings page, globally and per project, and gx passes them to every agent it starts. This replaces `server.tab-env`.
- The Stats page now has a section switcher (sidebar on wide screens, dropdown on narrow ones), with its own URL for each section, including Spend.
- The Spend section lets you step back through previous 5-hour and weekly windows, and pick a custom range of up to 90 days.

### Changes

- The Tokens and Spend (est.) cards on the Stats page now read `spend.db`, so they count all Codex spend and the undercount note is gone.

### Fixes

- The "Open design" button on the epic page is now the same size as its neighbours.

## v0.59.4 - 2026-12-13

### Features

- A new Spend page charts hourly Claude and Codex spend as stacked bars against your usage limit, with reset markers, coverage bands and an agent-group filter.
- The Stats page now charts estimated Judge and one-off spend, and has a Spend button in its header.
- The initiative page now has milestone actions, and shows assumptions and deferred items as responsive cards.

### Changes

- Spend data now lives in a SQLite store. Claude usage is imported on upgrade, and the import is faster. Plain agent sessions are now called Chat, not Interactive.
- Codex usage that gx did not launch now shows as "Outside gx", and past Codex sessions are grouped from their history.
- Codex chat drafts now show the launch effort.
- CPU spike diagnoses are cheaper and no longer repeat for the same hot frame.
- The sidebar no longer lists individual follow-up questions.

### Fixes

- Rate-limited Codex Design turns now retry instead of failing.
- Plus smaller fixes to Spend page layout and phone view, and to Claude limit reads.

## v0.59.3 - 2026-12-10

### Breaking

- Invoke `gx-unslop` explicitly with `$gx-unslop` in Codex or `/gx-unslop` in Claude Code.
- Queued Claude tickets no longer have `ListAgents`, `ReportFindings`, or the `Plan`, `claude-code-guide`, and `statusline-setup` agent types.

### Features

- Web chat shows the running estimated cost beside context usage.
- Enable the Codex App Server pilot in Settings to make web Interrupt target the active turn in new Codex chats.
- Run `gx mock look` to compare a live page with a saved mock and report differences between matching parts.
- Use `gx-implement-subagent` to delegate a small implementation request from chat and review the result before handing it back.

### Changes

- Verify parts use a shorter Claude prompt cache, queued Claude tickets start with less context, and gx generates next-round verification tickets from the saved plan.

### Fixes

- Multi-step Codex actions keep the current worktree when starting a new conversation and surface the rate-limit model chooser when it blocks the session.
- Codex launch retries and resumed sessions now recognize when the first prompt reaches the conversation.

## v0.59.2 - 2026-12-10

### Breaking

- Replace `--no-gopls` with `--no-lsp` in scripts that run `gx tickets draft`.
- Run `gx skills install` after upgrading so the Design and ticket-writing skills match the new workflow.

### Features

- The epic Costs page shows time, spend, token counts and model shares for Design, implementation Slices and Retros.
- Run `gx server epics costs <project:epic> --json` to get the full cost breakdown from the CLI.
- `gx tickets resolve` records a map ticket's Resolution, updates its map and closes the ticket in one command.
- `gx tickets draft context` gives ticket writers Go, TypeScript and Python signatures, usages and nearby tests from a list of code pointers.

### Changes

- Each Design run picks and claims one map ticket, and research tickets no longer count toward the automatic Continue limit.
- `gx evolve inputs` reports language-server timings, failures and search fallbacks for the epic it is reviewing.

### Fixes

- Designs can reclaim map tickets left claimed by sessions that closed or crashed.
- A repeat click on Start cleanup agent no longer fails while gx creates the first agent's worktree.
- Active Claude background subagents stay visible in the sidebar and Working card beyond two hours.
- Long notices in Agent chat scroll so the Dismiss button stays reachable.

## v0.59.1 - 2026-12-08

### Breaking

- `gx tickets draft` now requires unique Slice titles and explicit `needs` entries for ticket dependencies on earlier Slices.
- Requests to `/v1/designs/open` that set `effort` now require `model`.

### Features

- Design drafts save your choice of Claude or Codex, model, and effort. A model you choose stays pinned when you click Continue.
- The Agents page gives questions and permission prompts their own Questions tab and returns you to Chat after you submit an answer.
- Split Designs list every Slice with its dependencies and progress, and you can open each Slice from the Map and Milestone pages.

### Changes

- Pressing Escape on the Design page keeps you in Questions, and the Chat tab takes you back to the conversation.

### Fixes

- Chats keep following the newest line when the layout changes, until you scroll up.
- Subagent pages show a single scrollbar for long transcripts.

## v0.59.0 - 2026-12-08

### Breaking

- A local epic merge now puts one commit on trunk, so `git blame`, `git bisect` and reverts work on whole epics, not single tickets.
- Squashed merge commits no longer carry the `Ralph-Loop-Tokens`, `Ralph-Loop-Elapsed` or `Ralph-Loop-Cost` lines. Update any script that reads them from trunk.
- `gx merge` can now rewrite a branch even when it then asks for a rebase. A copy you pushed earlier will no longer match.
- gx now refuses to merge an epic that has a pull request locally, including "Stash, merge and restore". Merge it on GitHub.
- `gx tickets review-bundle` now fails when it cannot find the project's trunk. Correct the `trunk` setting.
- Run `gx skills install` after you upgrade, so the skills match the new commands.

### Features

- The new `gx mock save` command saves approved UI states from a running web app as an HTML mock with screenshots.
- The new `gx mock shot` command takes screenshots of a stored mock, including one written by hand.

### Changes

- Code reviews and merges now use less of your usage limit, with smaller diffs for Spec reviewers and subagents doing merge fixes.
- Planning a Design should now cost less, because ticket drafts hold more facts and ticket writers hand in only their own text.
- "View diff" on a ticket in a squashed epic now shows the whole epic's diff.
- Stacked epics now rebase without replaying their squashed parent's commits, and "View diff" shows only their own work.

### Fixes

- Renamed epics and listed branches are now recognised as merged.
- Cleanup now shows an epic with a pull request as waiting on it, and no longer offers to merge it.
- An epic paused on a dirty trunk now shows its pull request state once it has one.
- Plus a smaller fix for projects with no `project.json`.

## v0.58.0 - 2026-12-08

### Breaking

- `gx tickets draft` now refuses a Design plan over 50 estimated code files. Split it into Slices or write a reason.
- A ticket with Test seams can no longer use Red-first `no:` unless the reason names an allowed case.
- gx now refuses missing mock files, and `## Mock check` part or state names that the mock does not have. Correct the names.
- Agents run by gx can no longer use `killall`, `pkill` without `-P`, `rg -h` or `rg` without a path.
- Run `gx skills install` after you upgrade, so the skills match these rules.

### Features

- A big Design can now be split into ordered Slices. You confirm the split, and each Slice is built, reviewed and merged before the next starts.
- Sidebar rows and the ⌘K jump list now show each item's project on a second line, and you can search the list by project.

### Changes

- `gx evolve` now reads shorter digests, always files real bugs, files at most one idea per run and drops nits.
- `gx tickets follow-up search` now ranks hits by relevance.
- gx now stops an agent that is over the context limit even while it has a background task running.
- The 90K context note now counts recent tool output, so it no longer arrives late.
- Follow-up decisions in Ready epics are now collapsed by default.
- `gx-research` now files a follow-up when it finds a gx tool fault or gx data that does not match.

### Fixes

- A Login hold now survives an unreachable session, and ends when the held agent reports back.
- Stopping or cancelling now also ends a merge-conflict agent that is waiting for you to sign in.
- `gx tickets add` now creates a missing epic in the project's tracker, not under the current folder.
- A running Judge is no longer stopped after its own result closes or moves the follow-up.
- A held agent no longer stays marked as rate-limited once it is working again.
- Plus smaller fixes to spend charts, file watching and Claude sign-in.

## v0.57.1 - 2026-12-06

### Features

- gx now reads the spend limit of a Claude gateway account and shows how much is used. The usage popup and C bar show a spend chip and a forecast of when the money runs out, and `gx usage summary` prints the same.
- At 100% of the spend limit, gx holds new Claude starts until you raise the limit or press Override. Sessions the limit refused continue when there is room again or when you override.
- An amber strip warns when little spend is left, and a red strip shows at the limit and while overridden. The "warn below" level is a web setting, and you can dismiss the amber strip in your browser.
- Stats has new spend cards and a Spend limit card with a daily history. You can pin the Spend limit card like the other cards.

### Changes

- Judges now also stop starting at a percent of the spend limit, like they do for the 5-hour and weekly usage windows.
- gx reads usage more often when spend is near or at the limit.

## v0.57.0 - 2026-12-06

### Breaking

- A repo's checks now go under the `checks` key of a committed `.gx/config.json`. The old `.gx/checks.json` is still read, but keeping checks in both is refused. Rebuild or upgrade gx, including the running `gx server`, before you move your checks.
- A Claude Design session now refuses the same shell commands a loop agent does, such as `sed -i` and heredoc file writes. Run `gx skills install` to update the Design, spec and research skills.
- `gx check` now exits with code 2 when it cannot resolve the project. Update any script that expects another code.

### Features

- You can sign in to Claude from the web UI. gx now detects a logout or a locked keychain, shows a warning before the login expires, and holds agents and queue starts until you sign in again.
- A Design that is too big for one PR now has a Promote to Initiative button. gx makes the Initiative from your original prompt, deletes the Design, and starts an Initiative session.
- The Stats page has a new look. It shows two calendar weeks (Sunday to Saturday), narrower charts, green-to-red colors, compact numbers such as 137.5K, and a short gray mark for days with no data.
- You can pin Stats charts into a Pinned section at the top. Pins are saved on the server and follow you across devices.
- Judges now start at a limited pace, 6 per hour by default, and stop at 70% of the 5-hour usage window and 80% of the weekly one. All three are web settings, and the Follow-ups page shows why a Judge waits.

### Changes

- A Retry, answer or Reopen on a follow-up skips the Judge pace. Only the 98% usage stop applies.
- The claim lint now warns when an implement ticket names a file or directory close to a line limit declared under `size-limits` in `.gx/config.json`. Run `gx skills install` to update `gx-to-tickets`.
- A Claude or Codex implement agent now gets one note from gx when its total context reaches 90K, telling it to fork. An agent with only a small remainder left now finishes instead of forking.
- A research probe that is denied now goes to you to run, and the decisions that rest on it wait for the output.
- After gx interrupts an agent at a context limit, the agent checks what the interrupted command and any rejected edit did before it continues.
- `gx tickets show` now prints a short Blockers block for `verify` and `code-review` tickets and for tickets with more than 5 blockers.
- An agent now forks a ticket with one `gx tickets add ... --body -` command, and `gx tickets set --body` points to `gx tickets section` or `gx tickets add`.
- A drafted ticket with a Mock check now has a Styling facts part that its writer fills in. Hand-in and publish refuse it while it is empty.
- The first question card of a claim round now lists the claims that are not verified. A card that asks to spend money or usage limit states five facts.
- gx now removes idle checkout builds on every clean, which frees disk space.
- Run `gx skills install` to update the skills behind the agent changes above.

### Fixes

- A Judge attempt that runs for 30 minutes now fails, and a Judge that stays blocked counts as a failed attempt.
- gx config secrets no longer appear in agent transcripts, and `gx evolve` no longer panics on Design session rows.
- The Design page now opens the Chat view when its session needs you, and it forgets a failed start once a session is live.
- Escape now closes a dialog as soon as it is on screen, and a toast no longer covers the History page.
- A rate-limit hold now signals when it stops waiting to send continue.
- Plus smaller fixes to Judges, web chat, Stats, `gx brief` and the Design flow.

## v0.56.0 - 2026-12-03

### Breaking

- gx removed Triage, including `gx tickets triage`, `gx server triage`, its API routes, web pages and skill. Finish Triage work before upgrading, because old data isn't imported.
- gx now judges open follow-ups at first start, using model allowance, and may close or move them without asking. Set `GX_NO_JUDGING=1` on the server to prevent this.
- The web UI is now on by default at `127.0.0.1:7422`. To keep it off, set `server.web.listen` to `""` and restart.
- Ticket writing needs the new skills and the `gx-writer` agent. Run `gx skills install` after upgrading.
- `gx tickets add --body`, `lint-claims` and `publish` can now refuse missing files or spec headings. Fix the body, or pass `--allow-claim-misses` where accepted.
- gx now refuses ticket bodies with commands such as `npx` or `pnpm dlx`. Use package scripts instead.
- Design publishing is stricter about unfinished drafts, empty sections, manifests and writer plans. Fix what the refusal lists, then publish again.
- Designs now refuse Codex models limited to multi-agent v1. Choose a v2 model for the Design or in Settings.
- Judges need Claude Code 2.1.328 or newer, and Codex judges need a file login in `auth.json`.
- Budgets and limits now count Codex runs and can stop them. Check your budget before long Codex runs.
- Queue agent IDs are now `queue-<project>~<epic>~<NN>`. Update bookmarks and scripts that use the old IDs.
- The chat draft API no longer returns `worktree_path`. Update API clients that read it.
- v0.55.0 can't read new notification settings or ticket-writing plans. Before rolling back, change each channel's `kinds` back to a list.

### Features

- gx now judges each new follow-up and can close it, merge duplicates, move it to a backlog or create ready tickets.
- A new Follow-ups page lets you answer a judge's question, retry or reopen, including on your phone.
- The Design page now shows each ticket writer's progress, and you can resume, retry or take over failed drafts.
- The Stats page now shows time, cost, tokens and faults for each Design step and writer.
- gx now reads Claude and Codex usage limits itself, and you can refresh them from the web or with `gx usage refresh`.

### Changes

- Usage limits now show when gx last read them, and a newer reading can lower the stored number.
- A Design whose agent ends while creating tickets now starts a new session when auto-advance is on.
- Claim checks during Design now ask you one question for each wrong claim.
- Costs now follow the model version and include Codex, and gx reprices stored Claude costs where transcripts still exist.
- A chat stopped at Claude's trust dialog now shows a trust card.
- The Stats page now caches unchanged epics and refetches at most every 5 minutes.

### Fixes

- Usage limit menus and weekly reset dates now put agents on hold instead of leaving them blocked or paused.
- Usage numbers no longer stay high after your real usage falls.
- Allow and Deny no longer fail with `request-changed` while an auto-block countdown is running.
- Restarting from the web UI now works with many projects.
- Cleaning the brief index no longer loses lines over 1 MB.
- Plus smaller fixes to the web UI, chat drafts, Codex agents, prompt delivery and `gx brief`.

## v0.55.0 - 2026-12-01

- **Breaking:** `gx check` now runs `go vet` and `go build` by default on changed Go packages, so a check that passed before can fail. A skipped kind says why it was skipped.
- **Breaking:** gx now refuses to finish a ticket when `gx check` skipped tests because guards failed. Use `gx check --tests-on-red-guards` for guards the ticket doesn't own. A `Red-first` answer of `yes` must now quote the failing assertion, and a build failure or timeout doesn't count.
- **Breaking:** Ticket commands are stricter. gx refuses to open a forked `implement` ticket without `--expected-context-window`. `gx tickets section` refuses `--clear`, `--append` or `--json` after the heading. Unknown subcommands now fail instead of printing help and exiting 0.
- **Breaking:** The Bash guard now refuses full environment dumps and `rm` on a path that starts with a bare `$VAR/`.
- Changed the epic page to show one ticket list in run order, with forks under their parents. Started tickets come first, and a "Not started" line marks the upcoming ones. Long runs of closed tickets fold while the epic has open work. The Design page, archived epics and `gx server epics detail` use the same order.
- Added redirects for old addresses of closed follow-ups and archived dated epics. The CLI, server and web can read them, but gx refuses writes through them. Follow-up numbers are never reused.
- Added a "Forked tickets" chart to the Stats page, with daily counts by parent ticket type.
- Added `gx tickets verified add`, which records a verify story result with one command.
- Added a repeatable `--image` flag to `gx designs open --idea`. Promoted and forked chats now copy their screenshots into the new Design.
- Added `--trim` and `--tail` to `gx server agents screen`.
- Added a "Check again" button to the Restart server dialog when the restart check fails.
- Changed "New session" on the Triage page to open a Triage session.
- Changed ticket merge to close the ticket's idle, done or dead agent.
- Changed Scheduled prompts to retry a run that can't start, then log it as skipped.
- Changed `gx check` and `gx brief` output. Failures are shorter and clearer, repeated tests are grouped, Playwright failures print a re-run line, and a run with no applicable checks shows SKIP.
- Changed `gx agent context-window` to print the total, prefix and work sizes.
- Changed `gx codex doctor` to show the last screen under each FAIL.
- Changed web toasts to all appear at the top end of the screen.
- Changed gx skills and agent prompts. The tracker doc is split into a core file and role files, verify parts are smaller, and agent questions say "the Person" and "the Agent".
- Added two migration steps that lower inflated token and cost totals on tickets, conversations, epics and maps.
- Improved performance by reading session transcripts, Codex rollouts and archived epics less often.
- Fixed the context cap interrupting a session more than once or during a background task, losing its follow-up prompt, and reacting slowly.
- Fixed restarts losing a resolved conflict pick or a dead agent's open question.
- Fixed running agents showing as exited after a server restart on single-digit days of the month.
- Fixed the web chat not showing a local slash command's output, and resumed subagents missing from the Working card.
- Fixed an open Claude slash picker not showing as Blocked, and gx not reading the real Codex command approval dialog. "Take over" is now disabled, with a reason, while gx holds the input.
- Fixed web issues with scrolled attach views, typing a digit in the screen view, tapped tooltips, settings edits, focus after menus and deletes, the phone slash menu, and banners pushing buttons off screen.
- Fixed "Start gx agent", chat drafts and Start over failing in projects with `vcs: none`.
- Fixed a Triage stuck on Write after its epic was archived, and new one-offs reusing the number of an archived one.
- Fixed the launchd job being used by a shell with a different state directory.
- Changed tests and housekeeping. Added Playwright flows, fixed flaky tests and moved code into smaller packages.

## v0.54.1 - 2026-11-30

- **Breaking:** A finished one-off now stays in `one-offs` under the same address, and nothing new goes into `one-offs-archived`. After 30 days, a `done` or `cancelled` one-off and its children age out into a folder for the month each was created. Its address still opens on the web ticket page and in `gx tickets show`, but gx refuses every write to it. gx also refuses to cancel, pause, relaunch, start over or reopen a finished one-off.
- **Breaking:** gx now refuses to archive a Design or epic while one of its Retros is queued, running or needs you. The Cleanup page shows the reason and a link to the Retro instead of the Archive button.
- **Breaking:** Every Claude launch now blocks the Artifact tools, which saves about 13k to 15k tokens per request. The `gx-prototype` skill uses mock files instead of claude.ai artifacts.
- Added a One-offs page to the sidebar's Epics menu. It lists the one-offs of every project, including aged-out ones, with statuses, search, filters, family grouping and "Show 50 more". `gx server one-offs` prints the same list.
- Added a Map page that shows a Design's whole map with image thumbnails, ticket links and live updates, also for archived Designs. "View map" opens it from the menus of a Design and its implementation epic. It replaces the image row above the design chat.
- Added Retro buttons to epic pages and archived views, and a Retro step to the Design page. A migration removes stored Retro links that point to the wrong ticket or one that can't be opened.
- Added a Cancel button for draft and error one-offs.
- Added the command menu to the chat draft brief, in both the textarea and the vi editor. It opens next to the typed line and lists the commands of the draft's project, folder and harness.
- Added `--harness` to `gx agents commands --project`. The New session form now lists the picked harness's commands instead of always showing Claude's.
- Changed gx-managed Codex sessions so they can write to the Go cache and read check and brief logs. Playwright daemon state is isolated for Codex, and sandboxed test runs stay capped and stoppable. `gx codex doctor` now checks the writes that verification needs.
- Changed gx checkout builds to use a separate directory for each run, so overlapping checks can't replace each other's executable.
- Changed the cost charts on the Stats page to show two decimal places in compact token and spend values, and the daily total in each tooltip.
- Fixed the one-offs sweep deleting a new one-off and overwriting an older one's log. New one-offs no longer reuse the number of an archived one.
- Fixed a slow first Codex prompt with pasted images, and a false missing-composer warning.
- Fixed Codex command batches not tracking all their processes. Each batch now shows one row until every process exits.
- Fixed pause details losing characters from identifiers and globs, and repair pauses on the One-offs page showing no reason.
- Changed tests and housekeeping. Added fixture scenarios and Playwright flows, fixed tests and moved code into smaller packages.

## v0.54.0 - 2026-11-29

- **Breaking:** gx no longer hooks Codex approvals, so Codex's automatic reviewer decides and the Codex Allow and Deny card is gone. A Codex approval dialog shows as Blocked with "Show screen" only, and a Codex Queue agent that shows one pauses with no Approve button. Command line answer verbs still answer a dialog they can read. `gx agent permission-request` now does nothing, for sessions started before the upgrade.
- **Breaking:** `gx check` now fails on a staged file over 1,000,000 bytes when run without `--kind`. The `large-files` key in the checks config sets `max-bytes` and `allow` globs. The config also refuses `"setup": null`.
- **Breaking:** Ticket commands are stricter. `gx tickets publish`, `add --body` and `validate` refuse unchained `implement` tickets that name the same file (override with `--allow-file-overlap`). `publish` refuses `{{slug}}` references outside the `blocked_by` chain (override with `--allow-unordered-refs`, and `verify` and `code-review` bodies are exempt) and raw `go test` or `npx vitest` on "Scoped run" lines. `publish` and `validate` fail on a missing "Mock check" file in an unfinished ticket. `add` and `section` refuse a verify table that drops rows. gx also refuses to finish a ticket above twice its expected context window if the newest summary says nothing went wrong.
- **Breaking:** Project lock files moved to `<state>/locks/`. Restart the server after installing, so old and new binaries don't run side by side.
- Added Dev builds to the web UI. When there is a Dev checkout, the "Restart server" dialog has a "Dev build" card that runs `make install` with live output, cancel and rebuild. The server owns the build, so it continues after the dialog closes. Building is off when the install target is unknown or differs from the binary a restart starts. A build and a restart can't run at the same time. Also available as `gx server build`, `build status` and `build cancel`.
- Added a card for Claude questions whose options have previews. It shows the preview of the picked option, scrolls wide previews, opens them full screen, takes a note per question and has "Chat about this". It also works for a question that is only readable from the screen, where gx may not have every preview.
- Added an Approve and Deny card in the chat of a Blocked Claude Queue agent. A Blocked Queue agent's screen also offers "Enable typing", which asks for a confirmation each time.
- Changed Queue agent approval on the chat card, the ticket page and `gx server agents answer` to work only on a permission dialog with a first option "Yes" highlighted. Other prompts offer "Show screen".
- Added follow-ups for blocked prompts that have no card. After 5 seconds gx logs the prompt and files its last screen rows to `recovery.follow-ups`. The banner no longer offers Allow once, Deny or Close dialog on a Claude permission prompt it can't read.
- Changed the web UI so that notes pointing to the TUI or the Agents tab now offer "Show screen". The button that releases a held question is now "Answer on screen" and opens the web screen.
- Added dialog screen checks to `gx claude doctor` and `gx codex doctor`.
- Fixed question and permission cards showing late or never, including Claude dialogs beside the diff side panel, questions the hook did not hold and dialogs drawn after the session turned Blocked. The push notification for a plain chat is now sent when the card appears. Sessions started before the upgrade need a restart to report dialog changes.
- Fixed web answers to a single Codex question being refused, and answers to a multi-question Claude dialog stopping at the review screen.
- Fixed a new chat stuck on a startup dialog refusing input. gx types the first prompt after you answer.
- Fixed a blinking Codex title sending a session update every second.
- Changed the locked composer of Queue, Design and Triage agents into a "Composer off" card with a "Turn on" button.
- Added a collapsible Working card in sessions. The live status stays visible and the choice is remembered per chat. Its descriptions now use the text font.
- Added `gx tickets block <addr> --on <addr>` for an agent that waits on an unmerged sibling ticket. A ticket with no work reopens behind the blocker, and one with work pauses.
- Added an `auto_merge` setting on epics that overrides the project's `auto-ff-merge`. Tickets that depend on such an epic wait until it merges. `pr` projects never auto-merge.
- Added a context limit for implement sessions. gx interrupts once, 20,000 tokens below the smart zone, and tells the agent to commit what passes and fork the rest.
- Added `gx tickets summary add`, a "Blockers" block in `gx tickets show`, `show --next-id` on epics and `--tail` and `--exclude-event` on `filter-run-log`. `follow-up search` now ranks results and shows 10 unless you pass `--all`. `show --tickets` accepts ids like `21a`. `review-bundle` splits output into smaller chunks, reports unread files and handles renames and paths with spaces.
- Added `gx brief sort-failure`, `web-build`, `log --grep`, `--base` for the test commands, `go-test --against <ref>` and `conflicts --check`. Test failure reports show more detail. `go-test` now fails when no tests ran.
- Changed `gx brief failures --runs` to list failing tests from the last `gx check` runs of every kind, not only failing Playwright e2e files. Added `-C`.
- Changed `gx check` and `gx brief` to build and run the checkout's own gx inside a gx checkout. Changed and since runs skip tests when guards fail, and `--require-quiet` now needs `--full`.
- Added `gx agents dismiss-notice`. Dismissing a terminal notice in the web UI now hides it for every viewer.
- Changed web UI styling. Corner radii and button heights are consistent, phone buttons are larger, and a sent command shows as a normal message bubble with file links. On a phone the composer hides while you type an answer to a question.
- Changed builder sessions so they no longer offer "Show diff".
- Changed the TUI to draw at most 15 frames per second, which lowers idle CPU use. A stuck blocker's suffix in the Queue tab is now red.
- Changed `agent-runner headless` to also require the default harness on `PATH` at server start.
- Changed agent prompts and bundled skills. Implement and merge agents fix clear failures without asking, tickets own failures in the files they touch, and the verify, planning and mock check rules are tighter.
- Fixed Claude ticket launches pausing when the first Enter was lost, Codex sends failing with "input would not clear", and another false "Clear the input first" on a first prompt.
- Fixed sandboxed Codex agents being unable to file follow-ups.
- Fixed "Restart" on a delivery failure card not resuming the stopped session.
- Fixed Cost, token and turn counts including one Claude response several times. Long ticket and model turn guards now count from agent launch.
- Fixed the server not coming back after a rebuild on macOS, Dev mode leaving processes behind, and a failed restart blocking the next attempt.
- Fixed stall nudges so they go once per answer and say that the person answered. A resumed agent now learns that its question got no answer.
- Fixed the escalation push notification being replaced by the pause notification. `gx notify` now sends directly only when the server is stopped, the socket path is invalid or the route is unknown.
- Fixed open views not always refreshing after an epic changed, and nested subagent pages with missing files not opening or showing the wrong state.
- Fixed full `gx files url` links to this server in chat opening in a new window.
- Fixed the start-up extra usage check skipping projects that switch to Claude, and TUI problems with the blocked key hint and the Jump list.
- Fixed smaller issues in web dialogs and alignment, failed log detection, migration error reporting and the pnpm "blocked build scripts" message.
- Reduced disk reads by caching project data.
- Moved `golang.org/x/sync` to a direct dependency, with no version change.
- Changed tests and housekeeping. Fixed flaky tests, made test runs faster, added `gxfixture` commands and scenarios, and moved code into smaller packages.

## v0.53.0 - 2026-11-27

- **Breaking:** Vi mode is now stored per device in the browser, so a phone no longer follows the desktop's setting. `gx vimode`, `POST /v1/vimode`, the `vimode-changed` event and the snapshot's `vi_mode` field are removed. The old server-side setting is not carried over. Vi mode starts off, so turn it on again in the web menu on each device that needs it.
- **Breaking:** Changed the vi mappings in the web UI. `gh` and `gl` go to the line start and end, and `gs` is removed. `ge` now jumps to the end of the text, like `G`, instead of the line end.
- Added a read-only chat page for each Claude and Codex subagent, with a header, the prompt, messages, tool calls, the result, nested subagents and live updates. It also covers starting, missing, compressed and archived-parent states. `gx agents chat <session> --subagent <call-id>` prints the same page, and a 404 now prints the server's message.
- Changed the block below the chat into one working card, which replaces the Working row and the task list on the chat, Design and Triage pages. Running subagents show a linked name, the elapsed time and the current call, and finished tasks follow in grey. The card's height is capped and its rows scroll. The chat log links a subagent only after it finishes, and "Back to parent chat" returns to the page the link came from.
- Changed current-call labels for Read, Edit and Write to name the file, cutting a long path from its start. Running Codex subagents now show their current call, and the current call updates while a page of the session is visible.
- Fixed background subagent rows losing their name and link when Claude writes `run_in_background` as a string. One unreadable tool call no longer drops the other calls on the same line.
- Fixed a chat page missing transcript writes made before the first poll.
- Added Back and Forward buttons to the sidebar header, shown in browsers that have the Navigation API. Added Leader chords `,` (back), `.` (forward), `j` (next sidebar item) and `k` (previous sidebar item). All four header buttons have tooltips.
- Changed the web UI so that the root address, unknown addresses and the end of first-run setup replace the history entry, so Back no longer leads to them.
- Changed the sidebar. The version line moved from the header to the footer menu, where a click copies it. The footer no longer shows a health warning, which the health tray already covers. The paused and offline button now takes the Stats icon's place on every device, and its menu links to Stats and health.
- Changed every text box in the web UI to one shared `TextBox` with consistent labels, focus styles and AutoFill settings. Title boxes are labelled "Title", an option's answer box is "Answer to question N", and the Design draft prompt has no border. Lint now fails on a raw text box, and `docs/text-boxes.md` records the rules.
- Added broken rule reports. A production web UI that finds one of its text box rules broken sends `POST /v1/broken-rules`, and gx files it as a follow-up.
- Changed follow-ups so that a repeat from the same source on the same day raises a count on its "Seen again" line instead of adding a line. The check and the write now happen under the epic lock.
- Fixed iOS offering AutoFill Contact over the chat draft and composer keyboards.
- Fixed full-width toasts on tablets and capped the toast height. Setting rows now fit a phone.
- Fixed a failed first prompt saying "Clear the input first" when gx read the screen in the middle of a redraw.
- Fixed Diff page keys that did not respond right after the files appeared.
- Changed gx to log a held rename that it drops.
- Added the `subagents` and `card-pages` fixture scenarios and Playwright flows for the subagent page, working card and navigation. `make web-e2e`, CI and the check setup now install WebKit as well as Chromium.
- Changed tests and housekeeping: fixed flaky tests, and moved code into smaller packages to stay within the size limits.

## v0.52.2 - 2026-11-25

- Added a calmer Diff page and a "Worktree diff" mode. The Diff page can now show a worktree's uncommitted changes, plus an "Uncommitted changes" row, an untracked-file cap notice and empty states. Chat, Design, ticket and Queue agent targets all get a Worktree diff route (`SnapshotWorktree` on the server). Chat and ticket responses carry new availability fields.
- Added a "Show diff" entity action to the menu and command palette, and "Show diff" rows in the jump flow.
- Changed the Diff page layout. It now has one header bar with the range chip, counts and a Unified/Split toggle. The default is Unified, and the choice is remembered. The file tree uses the Saira font with status dots, and its filter only shows when needed. Panes scroll independently and the path line is sticky. A single collapsed commits row highlights the picked commit, and the open commits list sits in a card with a flipped caret and an "Uncommitted" count. The diff uses the gx theme variables, a mono font and 12.5px/19px lines.
- Changed Diff page behaviour. It refetches on window focus and keeps your narrowing and selection. The diff stays on screen while a Worktree diff refetches. The page uses one resolved source and names the Worktree diff target instead of its id. There is a ref edit link, a Try again button and updated notices.
- Fixed phone layout for the Diff page. Tabs are left-aligned, the Worktree chip wraps, and the range chip sits on its own row at the left edge.
- Added the `worktree-diff` fixture scenario with seeded edge states, plus Playwright flows for Worktree diff, focus refetch, ref edit keys and Try again.
- Changed docs and housekeeping: added the better-diff spec and the Worktree diff and Show diff glossary terms, with spec headings in verify-plan format. Fixed guard, chip test and raw-style guard failures after a rebase, and moved the worktree-diff fixture to `spec/wtd` and the ShowDiffDir test to `server/diff` to fit the size budgets.

## v0.52.1 - 2026-11-25

- Added epic-level blockers to the web UI, TUI and CLI. An epic can now show a Waiting state ("Waiting on A") on the Epic page stats line, the sidebar, the jump palette and the TUI Queue header. A "not moving" hint shows when the blocking epic is not progressing, and a Cycle state is now reachable. The Epic page has a "Blocked by" chip row with links and removal, and a blocker picker with a toggle. The picker shows a cycle refusal as a sentence. An error chip's x removes a stale blocker entry. Added `POST /v1/epics/blocker` and `gx server epics blocker`. The schedule Reason now names the blocker epic for a ticket held by its epic. A Merge ticket can run while its epic's blocker is unmerged.
- Changed epic blocker data to one blocker list on the summary, list row and detail. This replaces `blocked_by_epics` on the wire. Tickets now refuse cross-epic blockers, and external and widened blockers are gone from the index wire and ticket rows. The cross-epic resolver is deleted and only the epic-level hold stays.
- Added chat draft and Design draft page fixes. Start on a chat draft applies an optional edit under the draft lock, sends the latest edit and ignores late save answers. The Start footer holds buttons only, with the reason in a tooltip. A blocked Start opens its tooltip on hover and tap, and the Start state is simpler. A floppy-disk save indicator shows on both draft pages. A starting-chat loader shows after Start. There is no save check after a history pick or "load theirs". Remove confirms, Send reasons and the glossary use chat wording, and an unknown agent shows "Agent not found" wording.
- Changed the web UI to truncate the Working row with an ellipsis.
- Added the epic-waiting fixture scenario and a Playwright flow for the Waiting epic. The deadlock fixture is now a real cycle. The e2e flows for the draft flow fixes are updated and extended, with a test for the mixed chats-and-agents bulk remove line.
- Changed docs: documented epic-level `blocked_by` and the Waiting term, and wrote the epic-dependency-ux spec after review grilling.
- Changed tests and housekeeping: moved the epic-waiting scenario out of `gxfixture/spec`, brought `server/epics` under the sizeguard limits, fixed a flow 75 match so it only reads the notice strip, and fixed typecheck, lint, test and size-limit failures after a rebase onto main.

## v0.52.0 - 2026-11-25

- Added a dedicated answer page at `/answer/<address>` for questions from epics, cleanup and pause flows. It sends the answer and returns to the ticket page. It keeps your draft, and it shows clear states when the question is stale, refused, answered elsewhere or not answerable. A needs-answer push tap opens this page and replaces the history entry. On a phone, the header clears the sidebar button and hides while the keyboard is open. A stale pick is kept, and the page resets on an in-place route change. The sent state drops the outer frame and mutes earlier rounds.
- Changed the ticket page question card. It is now one compact card with a main Answer question button. A long title is clamped to three lines, and the buttons stack full-width on a phone. After an answer, the page shows an Answer sent card.
- Changed ticket detail to report how a round was answered. It also labels Resume and loads the permission card for an open question.
- Added fixture scenarios for long questions, One-off questions and permission requests, plus a `questionseed` knob and ask-permission behaviour.
- Added Playwright flows 213 to 215 for the question card, gx-asked questions, One-off Cancel, the answer page, history, the stale state and permission refusal.
- Changed the web composer to hide the working and blocked reason lines.
- Fixed the ticketsflow review-bundle to support repos whose trunk is `master`.
- Changed docs: the queue-question-layout spec was amended after two design reviews, and its verification headings and mock-state lines now parse for verify-plan.

## v0.51.15 - 2026-11-24

- Added an entity action registry for the web UI. Every entity action is declared once and turned into ready actions with one hook. These surfaces now read it: sidebar row menus, ItemMenu, entity chords and the Chord box, page-header menus (ticket, epic, archived epic, Design, chat, Design draft and chat draft pages), the footer Start over / Cancel run / Remove buttons, the command palette (which lists the open entity's actions) and the Jump palette. Workspace-less availability and Hold's server-decided confirm also come from the registry. Old per-surface code was removed (`useSessionManage`, `useCardActions`, `planBulk`).
- Added a menu in the top-right corner of every epic card and ticket card. Every sidebar row reserves a slot for its menu, queue agent rows included. Design draft and chat draft pages get the registry menu and a footer Remove popover. The chat page menu adds Move to workspace. The `w` chord opens a workspace picker, and Stop shows on a Design sidebar row and card when exactly one session is live.
- Added one shared confirm host (popover or modal) with parts, focus handling and `y` / `n` keys. Confirms take an explicit anchor, accept a reason PromptBox, stay open on refusal, and fit a phone (8px inset, flip, bottom-dialog fallback). The bulk bar reads the registry bulk rules and confirms in one popover on the clicked button. Chat drafts join bulk Remove.
- Changed Rename on a chat draft row to save the name through the chat draft client.
- Fixed phone layout details: the Design page Start button moves to the meta bar below the wide breakpoint so the ⋯ stays on the title line, and the chat draft title ends in an ellipsis at 360px.
- Added a mock workflow (MOCK.md and a gx folder guide) with a standard variant switcher snippet, a dev-only PrototypeSwitcher, a generated gx token file and Chakra base layer, generated inlined `fonts.css` with a drift test, and a `mocklint` helper for stored mocks. The gx save script ships for in-app routes. It keeps `var()` shorthands and inlines img sources as data URIs. The switcher label shows the variant key. UI.md, SKILL.md and the gx-design rubric now point to MOCK.md.
- Changed docs: wrote and reviewed the better-actions and better-mocks specs, and added Entity to the glossary.
- Fixed flaky Go tests: notification and push tests no longer fail during the bedtime window (they use a fixed noon Rest clock), and the epic card launch-step test touches the ticket where the index watches it.
- Changed tests and housekeeping: e2e flows (3, 76, 126, 203, 209 and the phone and modes flows) follow the new popovers and confirms, the ArchiveDetail page-menu query is scoped to the page header, `cleanscript.sh` is formatted, gx-design rule tests are merged into subtests to fit the size guard, and the switcher CSS moves to an exempt file so the raw-style guard passes.

## v0.51.14 - 2026-11-24

- Added delivery-failure cards for prompts gx could not send: a yellow "May not have been sent" card, a red "Send failed" card and a red Unknown command card with Resend and Restart agent. All three have Dismiss (`gx agents dismiss <id>`), which clears the card for every tab and the TUI.
- Fixed a `/` command whose first Enter Claude swallowed. gx now presses Enter again only when the input row still starts with its own text, so the command needs no second Enter on the screen and never runs twice. Every prompt goes through one `Deliver` function, which is the only code that retries.
- Added Web Push notifications for the installed web app. Devices subscribe from the Notifications page (with a Push on chip, Remove on web logins and a test button), and the server sends encrypted pushes for session events, paused tickets and escalations. Tapping a push opens the right page and survives login, and the app badge count follows the server.
- Changed notifications to one router with five channels (Desktop, Slack, Telegram, Web toast and Push). Each channel has its own switch and kind list, old kind lists are migrated once on upgrade, and sends are rate-capped with a breaker. The Notifications settings page is split into a section per channel with dimming for disabled channels. `gx notify --status` lists all five channels, and `gx notify` and `gx config test-notifications` go through the server router.
- Added a setup list to the checks config. Iteration, feature and conflict worktrees run it after the dependency install, the Launch view shows a running-setup step with its time, and Settings shows setup read-only. gx's own config installs Chromium this way.
- Added a loading spinner in the chat area while a conversation loads, and Cmd+Enter in a chat draft now starts the chat.
- Fixed the web UI backlog and initiatives lists, which no longer filter by workspace. Epics now load on demand when a new draft opens before the epic list is loaded.
- Fixed Codex reading a received-at second that was dropped after a restart.
- Changed draft commands to print the server's refusal reason and message.
- Changed e2e flows and test fakes to cut flakiness: compact flows wait for the turn end, the fake agent starts a turn for `/compact` with arguments and redraws its input box, long flows are split, and the fixture drops `GX_AGENT_SESSION` from the CLI env.
- Changed internal housekeeping: merged small server files and shrank `server/sessions`, `server/wire` and `tui` to stay under the size guards, and added an AST guard that fails when code outside an allowlist types, pastes or submits to a session.

## v0.51.13 - 2026-11-23

- Added a single input owner per session. Only one client types into a session at a time, and the holder sends each prompt as one batch. The TUI and the web screen view show the owner, a take-over key and a hint when a key is blocked. Blocking Actionable cards get Retry and Take over.
- Added a web attach channel: one holder attach per web client, with a safe per-tab client id. It reports the input owner and blocked keys on its events and has a take-over route. Web screen view keys now go through `attach/input`, and an open events stream keeps the attach alive. An attach paste refuses a bang prefix.
- Added dismissible session notices for untrusted reads and a missing composer marker. Reads after a PTY resize and reads where the header or logo is on the input row count as untrusted, and every undecided read gets the notice. The composer marker is checked after delivery, and `gx claude doctor` checks it too.
- Changed first prompts to start on the stream signals instead of clearing the draft first. The server prompt paths and the ralph-loop PTY nudge steps now send one batch each, and ralph-loop keeps Resized. Attach sizes are logged next to the draft line.
- Fixed flaky Go tests: seeding and chained prompts now wait for the fake's turn end, and turn-end timeout errors name the pid-file status and reply count.
- Changed test flows and fixtures: first-prompt flows for pid and OSC idle (attached client and prefill), an `agents-notices` fixture scenario with a notice step in flow 75, fixed `agents-keys` flows, and flow 158 now ignores the session notice Dismiss.
- Changed internal size-guard housekeeping: shrank `server/sessions/prompt` and `testutil/gxfixture`.

## v0.51.12 - 2026-11-22

- Fixed Claude launches showing a writable-directory dialog for each directory on every start. Writable dirs now go through settings `additionalDirectories` instead of `--add-dir`. gx now merges the `writable_roots` of `$CODEX_HOME/config.toml` into Codex config instead of replacing them.
- Added `gx failures --by-file` and `--runs` (findings per file, failing e2e files per Playwright run). `gx failures` and `gx health` are now cobra subcommands with real flags.
- Added `gx brief --repeat N` to run a brief N times under load. `gx brief` failures now read the check logs, cut notices name the log path, rerun commands cap at the first N failures, go test timeouts name the stuck test, and piped input is refused.
- Added `gx check --full` machine preflight and `--require-quiet` to stop on a loaded machine. `gx check` sweeps dead-owner `gxfb-*` fixture processes, and fixture children now die with their owner.
- Added `gx tickets review-bundle` and `gx tickets show --exists`. `gx tickets show --section` and `section read` check the epic's own section first and exit 1 when a section is missing. `tickets set --status done` refusals name the close verb for the ticket kind, and the `epic add` archived-name refusal suggests `gx server epics unarchive` or another name.
- Changed follow-up search: repeated `--query`, `--all`, a no-matches line and capped archived hits.
- Changed verify: `tickets verify` lists human-only stories, `verify-plan` accepts the `needs_human` marker, Verified lines accept `unchecked <reason>`, and section Verified rejects unknown keys. The mock check refuses a pass with a tiny PNG or differing selectors.
- Changed code review and ticket agents: one severity scale (critical, high, medium), deferred findings filed into their own project, and Quality reviewers get the spec's design constraints. A red-first bullet is required to finish, and finishing with a known red deviation that cites no follow-up is refused.
- Changed skills: `gx-to-tickets` plans no mock units without a fixture and flags TS/JS planned files that clash by stem case. `gx-design` waits for a reply when a card note asks a question. `gx-question` yes/no docs use the flat form, and the parse error names the yes/no key. `gx-ui-check` gets page lookup: a pages map and `GXF_PAGE_*` exports in the fixture output, wait-for-page and `--raw` eval.
- Changed Rest mode: triage Questions print as gx-question cards, late finishes are adopted for every pause kind, the classifier re-send budget resets per outage, enqueue checks the quiet state, and body children stay inert while Rest is up.
- Fixed Codex sessions: array-shaped exec outputs are read, pending cells end when a turn aborts, and the make build row shows elapsed time. Fixed task rows: identical twins open and close on their own, and task-notifications are classified by one shared matcher.
- Fixed the CPU watchdog to measure self CPU only and label children as exited-children lifetime CPU. Fixed label holders to close as stale when the status call fails, the lock parser to accept an unpadded pid, and `limitsState` to print the Codex rollout file's real last line.
- Added `[Image #N]` chips in the Program input box for pasted image paths. Leader then Shift+C opens the New chat dialog.
- Fixed the web UI: failed Stats keeps the old numbers dimmed with an error banner and Retry, DayChart day buttons toggle with Enter and Space, the History popup has no drag handle, Loop epic detail uses the server's working flag, Sortable working state follows status tone so drafts never show working, and the Start button sits flush with the draft footer on phones.
- Changed guards: `always` entries take `{command, files}` globs, and guards skip docs-only changes. The `gx test` known-failures flags name the failing tests, and waived-failure counts print first. `make web-e2e` takes `ARGS`.
- Changed the Go test timeout hold and split `launch-timed` into agent and prompt steps. `evolve inputs` prints the median launch.
- Changed performance: project dirs and names are cached per store generation, `project.json` is cached by mtime, and card lists build once per event sequence. The PR watcher now announces a changed PR view so cached cards refresh.
- Changed test and size-guard housekeeping: Soak finds the run summary after the preflight line, gxfixture page lookup moved to `output`, and the skills phrase tests are merged.

## Unreleased

- Added `--exclude-event` (repeatable) and `--tail N` to `gx tickets filter-run-log`.
- Changed `gx tickets epic add` and `gx initiatives new` to say how to unarchive an archived epic name (`gx server epics unarchive project:name`) or to pick another name. `epic add` already refused archived names.

## v0.51.11 - 2026-11-21

- Added Initiatives and Milestones (Milestone 1). An Initiative is a new epic kind that groups Designs and implementation epics into Milestones. It has body formats that parse, render and keep unparsed lines verbatim, and a migration step maps the new initiative and milestone fields.
- Added the `gx initiatives` CLI: `new` (with slug clash checks), read verbs for the list and the Initiative page, `gate` (with its refusals) plus the stop and done drops, and `deferred` and `assumption` add/set verbs. `gx tickets epics --initiatives` lists them. `milestone set --design` and `deferred add --from` accept `project:epic`.
- Added a read-only Initiatives page and nav entry. The list shows each Initiative's current Milestone number and state. The Initiative page covers the implementing, gated, stopped and finished states, and shows broken links, taught lines and placements.
- Added "Milestone N of the Initiative" on Design and implementation cards and headers, plus a Milestone back-link on the Epics list and epic detail data.
- Changed Initiatives to stay out of the queue, merge, PR, pause and stats, and to be skipped on the Epics page and the TUI sidebar.
- Added the `/gx-initiative` skill for Claude and Codex. `gx-design` and `gx-wayfinder` now read the Initiative, ask a three-value scope question and track deferred items.
- Added Draft history. A new store keeps three capped lists (chat drafts, Design drafts, sent messages). Starting or deleting a draft, web composer sends, Round notes and the Design Start request save an entry. The History button and popup (leader then `h`) restore entries on the Chat draft, Design draft, chat composer and Design composer. `gx agents drafts delete` and a Playwright flow are included.
- Fixed draft history edge cases: a repeat of an over-cap draft is detected by hashing the dropped images, Restore is blocked while a restore is pending or an upload runs, stale pick notices are cleared, and the History sheet sits 90 px from the top of the viewport.
- Fixed the settings model fields to show complete model names. New chat drafts now default to the worker tier's model.
- Fixed Initiative edge cases: Destination replace, reserved unplaced slugs, Design sibling name guards, stray gate lines now shown, project read errors now logged, and impl epics of archived Designs now back-linked.
- Added the `gx-pwa` skill for Home Screen icons, the manifest and iOS certificate trust.
- Changed test and size-guard housekeeping: Triage wire types moved to `wire/ops`, fixture seed data moved out of `gxfixture/spec`, small files merged in `server/epics`, and the e2e catalog flow limit raised to 157 for the Initiative flows.

## v0.51.10 - 2026-11-19

- Added a fix for Codex's new "Trust this folder" startup dialog. gx now answers it like the other trust dialogs.
- Added the pnpm home directory to the writable directories of queue agents in pnpm projects. The default pnpm writable directory in config is removed.
- Fixed swallowed Enter keys on nudges. gx now retries them, and strips invisible characters (U+2028/2029, edge ZWJ/ZWNJ) before it types the prompt.
- Fixed the first starting-to-idle move being counted as a turn in the pid watcher.
- Fixed a new session's control file lookup. gx now finds it by session id.
- Fixed the lock file pid write. It is now one fixed-width write and never truncates to empty.
- Fixed the store commit loop. It now polls every tick and re-arms when settings change.
- Fixed Codex question matching. gx compares the raw question text, not the display title.
- Fixed the service worker install being slow. Each precache body is now read as it arrives.
- Fixed the Stats page. It keeps the previous numbers on screen while a filter change loads.
- Fixed the schedule form refusal showing both inline and as a toast. It now shows inline only.
- Changed every pinned-page state and every other page state to have a header (with the burger menu).
- Changed the menu focus-settle timer to return a disposer and clear it on unmount.
- Changed `gx check` and CI to run Biome lint and fail on any diagnostic. All 288 existing errors, 105 warnings and 25 infos are fixed at their cause. Mermaid SVG is now attached through DOMParser.
- Added `gx brief health`, with the first-attempt pass rate, the flip list and p50/p95 per test. The brief index now records attempt, signature, load, process count and origin, uses stable test names, and shows a slow list and silent Vitest failures.
- Added test-suite stability work: CI keeps the `go test` JSON and the Playwright report as failure artifacts, the fixture captures each child's stderr, failing tests print the state they read, and the 240-process burst test runs as its own last step. The proc-cap default headroom is now 800.
- Added test guards: a rules test fails on Playwright fixed sleeps, a `setstateguard` check fails on SetState inside a cleanup or defer, and the test setup tracks timer disposers and pending timers.
- Changed slow and flaky tests: fixed and sped up many e2e flows, plus the budget, EpicPage, InterruptControl, live Screen and design tests.
- Added a non-panicking Finish to the runner fake, used in every cleanup.
- Added test skills (`gx-test-guidelines`, `gx-go-tests`, `gx-vitest-tests`, `gx-playwright-tests`, repo-local `gx-only-e2es`) and updated `gx-test-review`, `gx-implement`, `gx-tdd` and `gx-follow-up` to use them.
- Added test-suite stability research notes and specs.


## v0.51.9 - 2026-11-18

- Changed a new chat's first prompt to go in with `claude --prefill` when it is plain text (no image, no slash command, up to 32 KiB) and the installed claude knows the flag. gx then only presses Enter. Other chats, and a claude without the flag, type the prompt as before.
- Added a log line with the pane at every first-prompt nudge.
- Fixed a first prompt with an image that went out about 45 seconds late. Claude takes 8 to 19 seconds to draw a pasted image's `[Image #N]` chip and loses keys sent meanwhile. gx now waits up to 30 seconds for the chip before it types the text, and re-reads the pane every 3 seconds, so a late-drawing prompt gets its Enter at once.
- Fixed iOS showing a contact AutoFill bar over the chat prompt box, with a neutral placeholder.

## v0.51.8 - 2026-11-17

- Added a two-finger swipe down on touch devices (phone and tablet) in the web UI to start a new chat draft. The swipe must start in the center 75% of the window.
- Changed the chat draft page. It has a brief-first composer card with an editable title (the chat's Name), a project/folder breadcrumb, and one settings pill that opens a popover for harness, model and effort. The pill shows the real default model and effort the server reports, never "Default". The folder can be an existing worktree. Leader `c` opens a chat draft and Leader `C` opens the old New chat dialog.
- Added chat draft image support. Start saves the images in the new session's image folder and pastes them before the first prompt, like a chat-page send, so the chat page shows an image strip and not file paths.
- Added chat drafts as a full feature (the fork work): a draft record and store with routes, a sidebar row with Move, a brief editor with autosave and Remove, and a "New chat draft" item in the + New menu. `gx agents drafts create` and `gx designs drafts create` save drafts. Start uses the draft's exact model and effort and shows errors. A new gx-fork skill and a shared gx-handoff.md brief doc were added. Drafts only offer tiers that have a model, and New chat sends no harness.
- Added a clickable status menu in the footer. It replaces the separate warning, paused and offline icons and explains why each problem appeared. The extra footer row is gone, and the health popover shows a spinner until the first report arrives.
- Added a "starting" notice on the chat page while gx still holds the first prompt (`first_prompt_pending` on SessionInfo).
- Added epic status that follows a working flag. The server decides when a Design is working and which phase word shows. Sidebar rows, cards, jump menu rows and the Design/Epic header rings use it, and Design work draws a purple arc.
- Added better code review skills: code-reviewer, silent-failure-hunter, type-design-analyzer, comment-analyzer, pr-test-analyzer and security-review. gx-code-review now defaults to eight reviewers, runs in waves, and never defers security findings.
- Changed the first prompt's swallowed-Enter retry to the same 3 second settle as chat sends (it waited the 45 second nudge grace before).
- Changed agents to run on the PTY runner only. The herdr runner, its health watch and banner, wire fields, `agent_pane_busy`, "Go to pane" and the herdr e2e suite are removed. A legacy `agent-runner` value of `herdr` reads as `auto`, and `agent_pane_busy` is migrated away. Docs, skills and ADR 0048 are updated (ADRs 0031, 0043 and 0044 are marked superseded).
- Fixed Start over resolving the caller's directory. It now resolves the project repo.
- Fixed Cancel so it drops a waiting run whose agent died and removes its worktree.
- Fixed a failure when a run's recorded runner cannot be built. gx now treats the agent as gone.
- Fixed long questions in the web chat answer form. They now scroll inside the form.
- Fixed chat draft Start so it tolerates a remove failure and keeps the source folder.

## v0.51.7 - 2026-11-17

- Fixed agents staying stuck on Claude's "Adding a new directory" dialog. The dialog refuses keys sent too soon, and gx sent one every 500 ms. gx now waits 5 seconds before the first key and between keys.
- Added a Yes/No question card in the web chat for that dialog, as a fallback if gx cannot answer it.

## v0.51.6 - 2026-11-17

- Fixed agents stuck on Claude's "Adding a new directory" dialog. gx now answers it like the trust-folder dialog, so the web UI no longer needs the TUI to release the agent.
- Changed Claude launches to also list each added writable directory in the settings' `additionalDirectories`.

## v0.51.5 - 2026-11-17

- Changed the web chat so the Working row and task list sit below the scroller.
- Fixed a swallowed Enter on chat send. gx now presses it again after 3 seconds, not after the 45 second grace.

## v0.51.4 - 2026-11-17

- Fixed the web chat losing auto-scroll when content shrinks.

## v0.51.3 - 2026-11-17

- Added a Rest feature for mental health. A Rest screen locks the UI for a Break (with countdown) or Bedtime. "Unlock anyway" is an input on the screen. Warning toasts show top-right before a Break or Bedtime. Queued tickets and running agents keep working under Rest. New settings keys, `gx rest` verbs, and a Mental health card in Stats. The Rest screen works with the keyboard.
- Added a task list in the chat. It shows a summary line and rows for Claude shells, Monitors and subagents, and for Codex commands and subagents. Expanded rows show details per kind (output size, last line, exit code, model, tokens, tool calls, current call) and a highlighted command. This replaces the old background-task text.
- Added a less eager process storm guard. It kills a storm only after 10 samples or over a hard ceiling, and the report names the top processes and the limit that fired.
- Added launch recovery for agents. gx refreshes the skill install and retries once when a launch ends with an unknown skill (Claude and Codex). gx no longer resends a prompt into a working agent. The launch note now goes through a store file (Claude) or `developer_instructions` (Codex), and the typed prompt stays bare.
- Added a verify finish block. A verify ticket cannot finish with unchecked stories. gx resends, then pauses after a cap. Verify tickets now have a strict Stories section.
- Added `gx tickets show --brief`, `gx tickets section --append`, and `gx brief playwright --all`. A bare `gx brief playwright` run is now refused. Failing-test output is shorter.
- Added a duplicate check for follow-ups. `follow-up add` refuses a title that an open follow-up already has (`--force` overrides). Ask summaries over 120 chars are refused locally.
- Changed diagrams to render with Pele instead of Mermaid.
- Changed sidebar bulk Archive to fit every epic and Design, like the row menu.
- Changed Ask cards to number questions by position, with the header folded into the title.
- Changed Triage to use the design flow's tabs and question sheet. Past Triages are collapsed by default and hidden on phones.
- Changed "New session / Create session" to "New chat / Create chat" in the Agents form.
- Changed quota percentage labels in burn stats to be clearer.
- Changed conflict-resolution child tickets to show tokens and elapsed time.
- Fixed a rate-limited idle agent being nudged. gx now holds it. Merge tickets launch under gx-merge.
- Fixed a released ask disappearing in the busy gap before Claude's dialog shows.
- Fixed the epic all-done check not running after Cancel marks tickets cancelled.
- Fixed clearing a paused ticket not cancelling the epic-level investigate ticket.
- Fixed a hosted image being marked missing on non-404 errors. It now happens only after a 404.
- Fixed clicking the same fragment link twice not scrolling again.
- Fixed the hosted-file token route. It now answers 405 with `Allow` for non-GET/HEAD requests.
- Fixed a missing full SHA with no epic stamped. It now returns 400 "Unknown ref".
- Fixed the typing lock and rename slot staying behind for a session that is gone.
- Fixed a false mention warning for a ticket's own fork child.
- Fixed web performance stats. Side fetches no longer count as blocking API latency, and the daily bucket uses local time.
- Fixed idle transcript polls. They now cost one stat, and old runs skip the all-directories transcript glob.
- Fixed `gx check --full` so the format step is check-only.

## v0.51.2 - 2026-11-15

- Changed long chats to mount fewer DOM nodes. The chat shows the newest 60 messages, and "Show earlier" adds 60 more. Tool-call lines mount only when you open the run. Markdown no longer re-parses on every file verdict batch.
- Changed diff syntax highlighting to cover a short list of languages (TS/JS, Go, Python, Markdown, HTML, CSS, JSON, YAML, bash). This cuts the build from about 330 language chunks to a few.

## v0.51.1 - 2026-11-15

- Added an inline vi mode to the prompt box. It has a mode pill and mode rules, Cmd-G hands the text to the large editor and back, and Esc rules cover every host (chat, Questions view, modal). A big prompt box chord is documented. Two bugs found by the new e2e flows are fixed: a hook-order crash when vi turned off, and the returning textarea taking focus from the large editor.
- Added Restore on the Agents page for crashed and ended chats. The composer hint now reads "Exited. Restore it to send." The web Restore route works on any non-Queue session, not only design sessions, and no longer fails with "is not a stepped session".
- Changed the "area" epic kind to "backlog". A migration rewrites existing `kind: area` epics, archive included.
- Changed a Designing card to show as Working with a spinning ring while a subagent runs.
- Fixed a pinned chat falling behind as its content grows. Streamed text, images and window resizes now keep it at the bottom, and only an upward scroll counts as leaving.
- Fixed the lagging-alias note so it shows under a Models table.

## v0.51.0 - 2026-11-15

- Added a model switch for idle chats. You can switch the model and effort from a picker (leader `m`) or from a footer popover that turns red when the model is outdated and offers a one-click switch. The picker warns about token cost and shows the matching tiers. gx shows switch progress and a failed switch in the chat, cancels a countdown on a switch, and rolls back a switch when the agent exits or the first message gets `model_not_found` (Claude and Codex). A restart in the middle of a switch keeps the old record. A hand switch is recorded and used in launch args, the session menu and the handoff.
- Added cached model lists for Claude and Codex. They refresh in the background and when the picker opens. A Models settings note says when a Claude alias lags.
- Added a regrouped Settings page. A category sidebar replaces the flat list, each section is split into titled groups, and search results are grouped by section and group. Models are one table per agent with cell editing, also in a project view. Phones get a Settings home, drill-down and scoped search. The settings read response and CLI carry the category tree.
- Reshaped Triage into a chat with five Follow-ups steps (Verify, Route, Questions, Write, Done). Question rounds show as cards, the saved Route plan shows as a read-only card, and the Write view is a round card with a progress bar, a fold line, and failed rows listed first. The Done page shows a Result card with a Queue epic button. Failed Follow-ups rows offer Retry and Keep for later. CLI verbs cover rounds, answers, corrections, objections and approval. The old Triage row, send-back and approve routes were removed.
- Added the area epic kind with a 12-area cap and an `--areas` filter. Areas stay out of the queue, scheduler, Epics page, sidebar, Archive and Stats. The Write step files area rows as grilling or research tickets.
- Added a Backlog page with a footer link, open counts, and a Start Design dialog. `gx` has a start-design verb that creates a charting map and moves an area's tickets into it, and you can run it again. Old triage-made area epics move into the Backlog with Retry and Keep.
- Added Claude dialog cards for Fix sessions.
- Changed the sidebar to sort chats by project under By project.
- Fixed a launch-prompt stall, an investigate deadlock and a reused slug in design sessions.
- Fixed a new Design losing its workspace when the index rescanned while it opened.
- Fixed identity settings keys counting as changed.
- Fixed the disabled Switch button style and the composer attach button, which is now icon-only.

## v0.50.0 - 2026-11-15

- Added hosted files. File paths in chat text, tool lines, prompts, question cards, ticket pages and epic summaries are now links. A link opens a file viewer in the web UI. The viewer shows highlighted code with line numbers and the cited line, rendered Markdown and Mermaid with a Source toggle, images, SVG, PDF, a sandboxed HTML frame, and states for missing, binary and too-large files. A hover card previews Markdown, code, Mermaid and images. Phones get a bottom sheet instead.
- Added `gx files resolve` and `gx files url`, `gx server files-roots` verbs and an extra roots config key to control which directories can be hosted. The raw file route supports Range requests, downloads and PDFs, and the web server now sends security headers on every route. Sessions that are not loop sessions are now told how to link files.
- Added a Diff page that shows a whole epic's changes. It has a file tree with filter and file keys, split and unified views, large and generated file handling, expandable context, image diffs, a commit list grouped by ticket, and narrowing to one ticket. View diff links appear on epic pages, archived epic pages and done tickets.
- Added an Epic range that gx records when it merges an epic, with a backfill of merged epics at server start-up. Every commit of a ticket's pick now carries a `Ralph-Loop-Ticket` trailer.
- Added design drafts to the sidebar. A draft is a row with its own icon and page, with Rename, Move and Remove in its menu. New design is one action from every entry point. Empty drafts are removed automatically, and bulk Move and Remove work on drafts. Drafts also appear in the jump palette.
- Added a Web performance section to Stats. It reports web vitals (with poor-sample attribution), TTFB, blocking API latency and transfer bytes, a daily p75 trend, slowest routes, a build strip and a Why slow table. `gx server stats` prints the same data.
- Added a Rename chat chord, a Command palette action and a rename popup in the chat menu. Renaming a Working or Idle agent sends `/rename`. A rename on a Blocked chat is held until the chat unblocks.
- Added a context usage popover with token usage details, and model names for both chat tier pickers.
- Added settings for global and project agent writable directories, and a list of active repo checks in project settings.
- Changed the web UI to load each route as a lazy chunk.
- Changed `gx tickets draft` to say when it falls back to `rg` because gopls failed.
- Changed the ticket header row to wrap so the paused badge fits on mobile.
- Removed the opt-in loopback TCP listener and the `server.tcp-listen` setting. The unix socket is now the only API entry. An old `tcp-listen` key in a config file is ignored.
- Fixed reused epic names pausing every merge.
- Fixed Codex chat history not clearing right away, and showed Codex's "Unrecognized command" as a Send failed card.
- Fixed yes-no question cards recommending the wrong label, and the Other text order in answers.
- Fixed verify-plan group headings that list several story ranges, and the read of a missing optional section, which is now empty instead of an error.
- Fixed the triage ungroup action to use its own request and route.
- Fixed the store check not firing when fsnotify is off. It now runs from the poll ticker.

## v0.49.6 - 2026-11-13

- Added a Tier picker to scheduled prompts, plus a sticky save bar and row hover on the Schedules pages.
- Changed New chat to let you pick a harness, search projects and use arrow-key menus. It now defaults to main.
- Changed the sidebar to show only the current triage session and hide exited ones.
- Changed round cards in Agents to allow Submit with gaps when any question has an answer or note.
- Fixed sideways page scroll in chat. Wide tables and code blocks now scroll on their own.

## v0.49.5 - 2026-11-13

- Added Scheduled prompts. A Schedule is stored as a file under `.schedules` and starts a run at each set time, with catch-up after a sleep or restart. It follows daylight saving rules and keeps per-machine state.
- Added `gx schedules` commands to list, show, create, edit, switch on or off, delete and run a Schedule now.
- Added a Scheduled prompts page in the web UI, listed in the Epics menu. You can create and edit a Schedule, use Run now and the on/off switch, see Last runs, and delete it. It also has an empty state, an all-off banner and a project-not-found row.
- Added rules for overlapping runs. A queued previous run is replaced. A run is skipped if the previous one started or needs attention, or if the Schedule's project is gone. Deleting a Schedule cancels its queued runs.
- Added a Cancel button for a one-off on its ticket page.
- Added faster ticket authoring. `gx tickets draft` checks paths and symbols and refuses TODO markers. Triage groups small overlapping follow-ups, and Write publishes ready rows through `gx-to-tickets`. Publishing links tickets to their follow-ups and archives them as promoted. Stats count a promoted follow-up once.
- Added the ticket's agent to `gx tickets show` output (text and `--json`), and a `--tickets` option on `tickets show --section`.
- Added `gx server epics mark-seen`.
- Changed Roving rows and cards to drop the More actions Tab stop. `.` and Shift+F10 now open the focused item's menu.
- Changed the store commit loop to wake on store-watch events with a 60s fallback, instead of running `git status` every second.
- Fixed a list Back crash in the web UI, a stale-run message in the finish gate error, a wrong Design workspace fallback (Default is now used only when the workspace is gone), and the Answered card's Show more after a rotation.

## v0.49.4 - 2026-11-12

- Added keyboard shortcuts to the question sheet: n, p, j, k and N move between questions, Esc leaves a text box, and Cmd+Enter sends the answers.
- Added the Leader chord `s` to focus the sidebar.
- Changed Select to sit in the sidebar's workspace row. While selecting, the header shows the count, Select all and Done in place of the workspace picker.
- Changed each usage tray bar to show the tighter of the 5h and weekly windows.
- Fixed the first send after `/clear` being refused as stale.
- Fixed `--json` commands that print a refusal exiting 0. They still print the result body, then exit 1, as `gx server settings-set --json` does.
- Fixed the sidebar row focus ring so it covers the whole row.
- Fixed the blocked banner showing in chat when the question sheet has its own Dismiss and terminal buttons.

## v0.49.3 - 2026-11-12

- Added Leader key chords to the web UI. A Keybindings section in settings has two Leader key settings. Pressing the Leader key opens the Chord box, where keys such as c, d and x run actions, and modifier keys keep the box open. Saving settings in the web UI now updates other open pages live.
- Added a Triage session under "Other" in the sidebar, with an inbox icon that opens its page. The icon animates while the Triage works, and the Other section remembers whether it is open. Past Triages show under the Progress column.
- Added a "Working" status in the sidebar for a Design while its agent session works.
- Changed the Design composer to use the chat page's text box, spacing and hint line.
- Changed every prompt box (chat, Design, question sheet, dialogs) to share one look: `ExpandableTextField` is now `PromptBox`, with a 1px inner hairline and a 2px inner focus ring. Nothing spills outside the box, so sheets no longer clip or tint their corners.
- Changed Bedrock-style Claude model IDs to show as Claude Opus/Sonnet 5.5.
- Fixed a dialog finished at the terminal leaving no card in the chat. The AskUserQuestion "Review your answers" screen now shows a card with Submit answers and Cancel.
- Fixed modals being covered by the sidebar. Modal now renders in a portal on the body.
- Fixed a Triage session showing only in the Default workspace. It now sits under Other.

## v0.49.2 - 2026-11-12

- Added a configurable Vi escape sequence, and split the settings page into separate sections.
- Added Biome for webui formatting. gx's format default now prefers it.
- Added By project and By status sidebar sorts.
- Added Cmd-G to open the large editor without Vi mode, with its cursor drawn. The large editor's selection and message line are themed, its padding is tighter, and echoes match across whitespace runs.
- Added the Vi editor to the New Design idea box, and an icon-only attach button on desktop.
- Added bouncing typing dots on the sidebar icon of a working chat.
- Changed the Command palette shortcut to Cmd/Ctrl+P (was Cmd/Ctrl+E).
- Changed the chat textbox to align with its content, with tighter composer spacing. The text field's border and focus ring now sit on a wrapper, with the note and footer in the flow.
- Changed the top spacing to live in PageHeader, so the chat header matches other pages.
- Changed the sort menu indicator and the footer hover to be consistent.
- Fixed Safari tabbing: every button is now a tab stop, and dialogs trap Tab with focus sentinels so focus cannot leave them.
- Fixed a sent prompt's echo not being dropped when `/clear` starts a new conversation.

## v0.49.1 - 2026-11-11

- Added Archive to the item menu, and a persistent "Archiving" toast for bulk archive. The archive logs how long each phase takes to the server log.
- Changed Dev mode to a "Dev details" submenu under the Dev mode toggle, with the status as its hint. The footer Dev pill and its popover are gone, the menu trigger is a three-dot icon, and the "Vite is down" toast no longer has a Details button.
- Changed the chat header to drop the gap under it when the meta row is empty.
- Changed the bulk Archive dialog to show one trunk warning, scroll its list, and keep its buttons in view.
- Fixed a send after a pasted image being swallowed, which left the message waiting for a nudge. Image sends now wait 300ms after the paste.
- Fixed the composer footer drawing over scrolled text. The note and footer now sit in one opaque strip, and the composer scrolls so the last line stays in view while typing.
- Fixed fill pages on phone and tablet. They now sit fixed below the shell strips, so iOS 26 no longer draws a blur over the header in web app mode.
- Fixed a new chat flashing "Session not found" on creation. The page shows "Creating chat…" until the session appears.
- Fixed Archive for a Design with no `-impl` epic. A merged one with no tickets archives, and one stuck before done archives once its work is merged. The archive dry run reports the Design's own trunk state.
- Fixed a done ticket with a cross-epic `blocked_by` failing closed, which kept such epics from archiving.

## v0.49.0 - 2026-11-11

- Added question cards for agent questions in the web UI. Chats show a card when an agent waits on you, with the same card for each source: a printed round, a Queue agent's `gx tickets ask` question, a Claude AskUserQuestion dialog, a Claude permission prompt, a Claude plan approval (with the full plan), a Codex question tool overlay, and a hooked Codex approval (Allow and Deny). The card handles multi-select, notes and a required text row. The Agents-page chat shows a question sheet with per-source actions (dismiss, terminal, retry, plan text). A plain chat sends a push once when it waits on a dialog, and a Fix session sends a Question push.
- Added a PreToolUse hook that holds Claude's AskUserQuestion dialog for the web. You can answer, dismiss or release the held question. A dialog the hook missed shows as a keystroke-fallback card, and gx answers it by keys and stops on any mismatch.
- Added Codex question support. A plain Codex chat launches with the question tool on, gx answers the tool by keys with screen checks, and gx answers Codex's incompatible-feature-settings dialog at startup. `gx codex doctor` fails when Codex stops honouring the question flag.
- Added `POST /v1/sessions/answer`, which answers a printed round with the composer's prompt. The Design composer uses it.
- Added bulk actions and Archive for epics. The sidebar and the Epics page have a select mode with bulk Move, Hold, Take off hold, Stop, Remove and Archive. A new Archive page lists archived epics and Designs, with a read-only view and Unarchive. A Design archives together with its `-impl` epic as one row. Archiving stops sessions first. An epic can have a branch-name field.
- Added Esc to interrupt a Chat session. Esc opens the Interrupt confirm on wide screens. In the Vi editor, Esc leaves INSERT or VISUAL first and interrupts from NORMAL. The chat log shows a Turn interrupted separator.
- Added Skill sources. You can install, re-sync, uninstall and switch the mode of a third-party skill source. `gx skills list` shows sources, and Codex gets a duplicate warning.
- Changed page cards to use an inset focus ring, with the sidebar and the page as one Tab stop each.
- Fixed Select mode so it ends after a run that empties the selection.
- Fixed Unhold so it refuses a target that is not on hold, with `not-on-hold`.
- Fixed a page refetch from a previous address dropping the current page's fetch, which blanked a hook card.
- Fixed a Claude Fix session with a question dialog on screen showing no card and sending no Question push.
- Fixed fixture CLI calls so they time out after 30s.

## v0.48.0 - 2026-11-10

- Added a PR flow for epics. A project can set `delivery` to `pr` and turn on Auto-PR. gx then opens a draft PR through `gh`, writes the PR title and body with a `pr-text` ticket (bundled `gx-pr-text` skill), and watches the PR from the server. It marks the PR ready when CI is green, with a grace window for PRs that have no checks. A failed CI run is rerun once. If it still fails, gx starts one short `ci-fix` ticket per failed run (bundled `gx-ci-fix` skill), up to a cap. If a rerun passes, gx files a follow-up in the project's `follow-ups` epic. Config keys `skills.pr-text` and `skills.ci-fix` choose the skills. A conflicting PR branch is rebased with a PR-mode Merge ticket, and foreign commits block it. When the PR is merged or closed, gx updates the local Trunk, stamps `merged_at` and releases dependent epics. Dirty-trunk and trunk-update blocks have Merge again and Stash, merge and restore buttons. A Delivery change mid-flow is applied: `pr` never auto-merges, and a switch to `merge` cancels `pr-text`.
- Added PR states to the web UI. The epic card shows the PR number chip, check summary and link, a Create PR button and a Mark as merged button. The epic page shows the PR chip, Open on GitHub, Try again, the CI failing notice and the PR activity list. Needs you cards cover Ready for review, CI failing with Try again, Merge blocked, and PR text failed. Epic pills include Awaiting PR, Writing PR text, Fixing CI, CI failing and PR text failed.
- Added a Create PR route and CLI verb, and `mark-merged` to record a merge done outside gx. `gx-cleanup` calls `mark-merged`.
- Added Dev mode to the web UI. Dev mode is a live switch that runs Vite from a Dev checkout (`server.web.dev-dir` replaces `server.web.dev-url`, and `dev-frontend` is live). The sidebar footer shows a Dev pill with a popover, the gear menu has a Dev mode row, and a one-time toast appears when Vite goes down. When Vite is down, gx serves the built files and offers a Restart Vite route. Open pages learn about Dev state changes and reload after a gx restart. While Vite runs, `/sw.js` answers with a self-removing worker. The `dev-frontend` setting shows as a disabled switch when there is no Dev checkout.
- Changed a PR epic so it is never stamped merged by the nothing-to-merge or hand-merge path. A hand Mark as merged sends no merged notice, and a closed PR clears the merge block.
- Fixed a `holder.sock` path that could pass the unix socket length cap, by using a short alias.
- Fixed the claudedoctor holder check so it can no longer cause a fork storm.
- Changed gx to read git refs, the current branch and plain-worktree `.git` files directly instead of forking `git rev-parse`.
- Updated dependencies: `golang.org/x/net`, `klauspost/compress` and `goldmark`, for Snyk findings.

## v0.47.0 - 2026-11-10

- Added a Settings page to the web UI. It has a sidebar of sections, a scope picker for the global config and each project, search over the current scope, and controls for each setting type with reset and saved states. Risky settings ask for confirmation before they are written, settings that need a restart are marked, and list and secret rows are supported. `gx server settings` reads the settings and `gx server settings-set` writes them from the CLI.
- Added a footer line and context badge to the Agents composer, the Design and Triage composers, and the Queue. Codex sessions and Queue agents show a context count. The model now shows in the footer instead of the page headers.
- Added an installable web app. The app has a web manifest and icons, the gear menu has Install app and Force refresh rows, and the shell is cached so the app opens offline with an offline empty state.
- Added a Command palette on Cmd/Ctrl+E. It fuzzy-filters the sidebar rows and has New design, New chat, Toggle AFK, Next question and Go to commands.
- Added a process watchdog. The server watches the process tree of every ticket run and of interactive sessions, freezes and kills a process storm that gx launched, and only sends a notification for a storm gx did not launch. Headless agents, PTY agents and herdr panes launch under a process cap.
- Added `gx server uninstall`.
- Added links on question cards. A question can list links, and they show on its card.
- Added `gx brief failures`, which lists every failing test in a brief log with its first lines.
- Added a `...` menu on nested agent rows in the sidebar.
- Changed `agents.restore-sessions-on-start` to default to off. A server start no longer launches an agent for a session whose holder died: the session ends Exited (crashed) and you press Restore to bring it back. Set the key to `true` to keep the old behaviour.
- Changed server start to leave a dead session's Unread marks and banners alone.
- Changed Triage questions to be answered one by one, with options, a recommended default and choice cards. Each question links to its ticket, and answers can be sent back for a new round of questions.
- Changed the sidebar so a swipe right from anywhere but the left edge opens it. A swipe on a Design question card no longer opens the sidebar.
- Changed New chat and New design to start on the project of the page you are on and to share one default-project rule. The last project is remembered.
- Changed the Design page to move the model and epic link into the ⋯ menu, show map images as the first chat entry, and use a compact answered-question card.
- Changed the New Design sheet to have a Close text button and a paperclip in its footer, with the same attach rule on phone, tablet and desktop.
- Changed `gx tickets add` to refuse a bare epic slug outside a registered project and to refuse a retried child with the same title and parent.
- Changed the first-launch rebase abort to name the conflicting files, and `gx brief conflicts` to print the hunks.
- Fixed a Design round with only notes that could not be sent on a phone.
- Fixed a Design message ending on a prose question raising a run-end Continue.
- Fixed a skipped `gx check` clearing an earlier failed run at the finish gate.
- Fixed `gx check format` to report "no prettier" for JS packages that have no prettier.
- Fixed `gx brief playwright --help` running the whole suite instead of printing usage.
- Fixed a chat failing to load when a Claude transcript has a line longer than 10MB.
- Fixed cleanup sizes showing a size measured before a change.
- Fixed the phone header staying visible with the keyboard open on chats, and keyboard detection being unreliable.
- Fixed a menu taking focus back from a dialog that its item opened, and New dialogs focusing their first field.
- Fixed credit-card AutoFill appearing in free-text boxes.
- Fixed Triage: a typed note is kept while its save and reload cross, a web answer that is not an option of its question is refused, and rows with the same question no longer share answers.

## v0.46.0 - 2026-11-09

- Added a Triage for follow-ups. `gx tickets triage` creates a Triage record per project, saves verdicts and a plan, edits rows, approves, writes and abandons. The web gets a Triage page at `/triage/<project>` with Verify, Questions, Review, Approve, Write and Done views. The Follow-ups card starts or opens the Triage. A follow-up badge in the sidebar footer has a popover per project. The `gx-triage-follow-ups` skill drives it, and Triage sessions show as a Triage group on the Agents page.
- Added workspaces and a new web app shell. A sidebar now holds rows with status rings, nesting, On hold and Other sections, a workspace switcher, a Manage workspaces dialog, a per-workspace Sort, a limits tray and a gear menu. The top bar and the Agents page sidebar are gone. Hold, Move and Remove are available from row menus, page headers and the jump menu, and `gx server workspaces` manages them from the CLI. Cmd/Ctrl+K opens the jump menu, Cmd/Ctrl+B toggles the sidebar, and Alt+1..9 and Alt+Shift+1..9 jump to rows and workspaces. Swipe gestures work on phones.
- Added a shared page header, menu and model-name labels across the Epic, Design and Agents pages. The harness dot shows on running ticket cards.
- Added a reworked New Design form. Drafts autosave on the server with a switcher, names and Discard. Images can be pasted or added to the idea. The form remembers the last project, and `gx designs drafts` backs it from the CLI. The gx-design skill reads the listed images.
- Added Prompt images in chat. You can paste or add images in the Agents and design composers, see thumbnails and a grid in chat messages, and open a full-size view. This works for Claude and Codex, and `gx claude doctor` and `gx codex doctor` check image paste.
- Added Auto-queue for a Design. A per-session switch starts a countdown when the Design reaches Branch, with Cancel on the Design page and items in the Agents actions menu.
- Added a Cleanup page, a Tips page and a gear-menu entry for each. Cleanup scans archived epics, merged worktrees and branches, shows sizes, removes them and can start an agent on the unresolved rows.
- Added a Promote to Design button in the agent page header, backed by the `gx-promote-to-design` skill and `gx agent transcript`.
- Added a Working row that names the tool in flight, with a count popover. A Screen modal shows the settled screen and marks changed rows.
- Added a Latest summary block on the ticket page. Every iteration agent now leaves a summary, and verify agents record per-story verdicts.
- Added `gx agents remove --exited` to sweep every Exited session, `gx evolve inputs` map rows, and a Huh? option on every question in the question UI. An agent question can be answered with a note alone.
- Added `gx config get <key>` to print one config value by dotted path. A secret key is refused without `--reveal`.
- Added faster, better-tracked queue launches. Every claimed ticket now launches in its own goroutine, dependency installs are shared per lockfile and capped at 2 server-wide, and a launch can cancel its install. The four launch steps are timed and stamped on finished tickets. The web, TUI, ticket and epic pages show Launching and Waiting for a slot. Stats has a Launch section, `gx server stats` reports launch time, and `gx evolve` flags slow launches.
- Added a new chat layout for Slack and Telegram notifications. A batch starts with an "N updates" headline, messages are ordered by urgency, and pauses read as plain sentences. A Progress message goes out every interval per epic. The Design Question and Design Ready messages are sent once each, and AFK session alerts show the status word, session name and reason.
- Changed `gx config show` to redact the Telegram bot token and chat id and the Slack webhook, so they stay out of agent transcripts. `--reveal` prints them.
- Changed the Agents composer to swap Send for Interrupt while the session is working.
- Changed a Design to one sidebar row and an epic link on the Design page. Web creates (New design, New chat, Epics, Agents) use the active workspace.
- Changed limits bars to green below 80%, and the Stats page to show a needs-data forecast when Claude weekly has no sample.
- Fixed agents that hang or lose their launch prompt. A hung pane is stopped, confirmed gone and relaunched once, and the screen lines are logged. A dead holder relaunches once through the shared path. Codex launch prompts are proven from the rollout and resent. Herdr and PTY Claude agents check for vim before the prompt and relaunch once.
- Fixed the stall nudge parking an agent that waits on its own background task. A live Claude task now holds the finish wait, checked every 10 minutes under a 60-minute cap. The gate card names the task, with Keep waiting and Stop task buttons. A classifier outage re-sends "continue" at 1, 2 and 4 minutes before pausing.
- Fixed Retry refusing a dead pane as live, and start-over now clears a dead agent.
- Fixed the epic branch rebase. It now runs only before the epic's first run, even when its worktree exists, and pauses on a conflict. The conflict-resolution agent gets its dependencies installed first.
- Fixed the web UI missing launch steps after the event stream dropped. It now restarts the stream and refetches page data when the app returns or the stream reopens.
- Fixed iOS keyboards panning the header away on fill pages, and the Design header on phones while the keyboard is open.
- Fixed a CPU and disk cost in the queue. The worktree directory lookup is cached, the ticket index skips re-reading unchanged tickets, done and cancelled tickets are pruned from the queue, and idle state-file writes are skipped.
- Fixed transcripts of any line length being unreadable in `gx evolve inputs`, and `[Image #N]` chips leaking into prompts.
- Updated the web UI to use react-icons 5.7.

## v0.45.1 - 2026-11-04

- Fixed `gx server` using about 500% CPU on machines with many Claude project directories. Each web snapshot searched every project directory for every ticket session. The server now caches that lookup: found sessions for good, missing ones for 15 seconds.

## v0.45.0 - 2026-11-04

- Added Codex support. Codex runs as a second agent harness beside Claude, on the PTY runner, and needs Codex 0.166.0 or newer. A Default harness setting (Settings > Agents, or `agents.default-harness`) picks claude or codex for new agents; `H` in the Queue tab also picks it. `gx codex doctor` checks the Codex features gx relies on, and `gx codex setup` installs the hooks and approvals. Codex approvals show as a card in the web UI.
- Added a completion menu to the web Agents composer, design composer, vi editor and New session form. Type `/` (Claude) or `$` (Codex) to open it. Command output appears in the chat. New `gx agents commands` and `gx agents keys` commands back it.
- Added a vi-mode setting in the top-right web menu, also set with `gx vimode`. The large editor now runs on CodeMirror 6.
- Added Claude and Codex limits, a Spending block and a weekly burn chip with a forecast to the web menu. They are fed by `gx claude report-limits` and `gx usage summary`.
- Added four limit-burn cards to Stats, and split Tokens and Spend by agent group. Token usage is tracked in a new ledger. The Stats range now defaults to 7 days.
- Added a restart dialog, a "new version" strip and a failed-migration strip with a Fix agent button on every page of the web UI.
- Added background ticket migrations at server start. A project whose migration failed is not scheduled until it is fixed, and a Retry migration button reruns it.
- Added a Long-running badge on tickets that pass the turn threshold, set with `budget.long-ticket-turns`. An implement session on the wrong model now pauses, with a Resume on worker button.
- Added `gx tickets publish` to write a batch of tickets with rollback, plus `gx tickets calibration` and claim lint.
- Added a Clean now button to the health popover, multi-project selection in the epics project picker, the bundled `gx-gopls` and `gx-playwright-cli` skills, and `gx brief go-clean-cache` to clear the Go build cache.
- Changed restart to only stop and start the server. The `--migrate` flag was removed.
- Changed dollar totals, budget limits and the extra-usage check to count only Claude. Codex shows a dash for dollars.
- Changed every Claude agent to launch in normal editor mode. Loop agents and PTY Claude agents now launch without synced claude.ai skills, connectors or unused tools.
- Changed the web UI: the top bar is sticky with banners above it, inline code in chat is blue with looser line height, permission notices offer Allow once and Deny, and Escape closes only the topmost modal. Epic ticket cards show harness info as one dim line instead of pills.
- Changed the project lock file to live in the state directory, and let the `gx check` gate waive one known failure.
- Updated TypeScript to 7.0.2 in the web UI and set Go 1.27.3 in `go.mod`.
- Fixed Claude agents typing a stray `i` or losing their launch prompt. A vim-mode probe and a ready signal now guard the launch.
- Fixed the editor-mode override being lost on server restart, and fixed detection of `/config` toggles.
- Fixed `/rename` and `/name` in the web prompt to rename the session, and `/clear` to reset the open chat.
- Fixed the completion menu collapsing on phones after an app switch.
- Fixed a lost Go build cache by retrying once, and made the disk cleaner wait on the Go cache gate.
- Fixed a stuck ralph loop flooding its run log.
- Fixed holder start failures to show the holder's own error.
- Fixed launchd refusing to spawn the server: the job is now reloaded, and a failed start saves a report.
- Fixed the limit-burn chip, the pace line and a format typo.

## v0.44.0 - 2026-10-30

- Changed `agent-runner: auto` to pick the PTY runner after a server restart. No config migration is needed. `auto` without claude on PATH now refuses to start `gx server`. Set `agent-runner: herdr` to bring herdr back. Iterations already running on herdr keep herdr until they end.
- Added discovery and adoption of live PTY holders, so agents can resume after a server restart without launching a duplicate. Codex agents still use herdr when a native runner is configured.
- Added Claude usage tracking through the PTY statusline. New Claude claims wait when the 5-hour or weekly usage window reaches 98%, until that window resets. `gx usage override` and a web button lift the gate through the current window. Usage samples and overrides survive server restarts.
- Changed rate-limited runs to wait in place and show their reset time. A rate-limit hold stops new claims for the same harness and survives a server restart. `gx claude doctor` now checks PTY rate-limit detection live.
- Added Queue and Design agent switches to the TUI and web Agents views. These agents stay out of the normal session list and needs-you count. Open them read-only, then confirm to unlock input. "Go to pane" on a PTY Queue agent now opens its live Agents panel.
- Changed agent input handling so a person's typing stops gx's nudges and restarts the idle and stall timers. gx waits for an unfinished draft before sending its own prompt.
- Changed blocked-agent recovery to work across runners. Retry can clear a blocked question menu, and leaving the blocked state lifts the pause. Herdr outages hold only tickets that need herdr. Merge, verification and repair use the runner hosting the ticket. Investigate now starts a Fix agent and opens it.
- Changed `gx skills install --dev` to link whole skill directories from the recorded checkout. Claude uses `~/.claude/skills`; Codex uses `~/.agents/skills`. Server start and restart preserve the dev checkout. Switching mode or checkout requires force, and changes keep recovery backups under gx's data directory.
- Updated gx branding with a robotic goblin mascot, wordmark, favicons and web menu artwork.
- Fixed auto-advance after an agent finishes a turn while background tasks remain alive.
- Fixed macOS store watchers to fall back to fsnotify when FSEvents cannot start.
- Fixed fixture shutdown leaking detached holders and fake agents. Added a regression test for holder and child exit, and fixed portable editor-environment assertions, rate-limit fixture ordering and Bash 3.2 test reporting.

## v0.43.0 - 2026-10-30

- Changed web UI sign-in to a password plus a TOTP code from an authenticator app. This is a hard cut: every device signs in again. A one-time Setup code from `gx server status` starts the first-run setup in the browser, in three steps: Setup code, password, authenticator. The minimum password length is 6 characters. Setup progress survives a page reload. Each device gets its own web login, which ends after 90 days without use. The new Settings page lists web logins (this device first, then newest to oldest), renames and signs them out, changes the password and resets the authenticator. The login page shows the rate-limit state and certificate help. The TUI About dialog shows "setup needed" until setup is done.
- Added HTTPS for the web UI. gx makes its own root certificate on the first start and redirects plain HTTP on the same port. Trust the root on each device (iOS profile or Mac `.cer`). Add every name you use to `server.web.allowed-hosts` before the first start, so the certificate covers it. `gx server web-new-root` swaps the root and leaf live.
- Added `server.web.totp`. Set it to `false` for password-only login.
- Added `gx server web-logins`, `web-revoke`, `web-password`, `web-reset-authenticator` and `web-reset`, and `gx server web-url` now prints the Setup code.
- Added a source-IP rule: the web listener closes connections from public IPs before TLS. The loopback TCP listener refuses browser requests. The web server serves `index.html` only at the root, with cache headers, and answers HEAD on public routes.
- Added a root error boundary in the web UI that reports client errors to the server.
- Removed `gx server web-token`, `make web-dev-proxy` and `GX_WEBUI_PROXY`. `?gx_token=` links and the `gx_web` cookie no longer work.
- Added design model tiers. Skills now ask for a tier instead of a model, and `config.json` maps tiers to models. Sessions carry a tier, model and effort; `gx agents create --tier` and a new `gx agent model` verb set them. The New session dialog has a tier picker, and the session header shows the model the agent reports. Design sessions hand off to charting on Continue and auto-advance, and a resume after a failed handoff restart reads the fixed config. Sessions created before this change show the reported model.
- Added a count of Actionable sessions to the browser tab title.
- Changed the Agents page: it has its own composer, split from the Design chat core. The phone Agents list shows the empty-state text when there are no sessions, and a design session's phone header links to its design page.
- Changed `gx tickets reclaim` to settle finished claims, and added a watchdog that pauses stuck ones. A finished agent's background tasks are ignored, and pane leftovers are killed on Stop. A finished commitless ticket now closes as done on merge. The finished probe waits for a background task, and the watchdog spares a run that is settling.
- Changed the health monitor so a read error clears the CPU and memory one-minute windows.
- Changed ticket addressing: `ParseAddress` pads an unpadded sub-id such as `6a`. In e2e flow selection, a number after a boolean flag is a flow, and bare numbers mixed with `-g` are an error.
- Changed `gx-code-review` to share one diff file, verify suspicions and gate the quality pass by size. The `gx-to-tickets` skill now states seam environments, filters, generate commands and mock paths. Agents are told to pass a 600000 Bash timeout to `gx check`. The Mock check can no longer be skipped by asking a person.
- Changed `gxfixture` to print `log_file`, export the real Playwright cache and serve the mock with `--mock-dir`. `gx-ui-check` starts it via `go run` and names a per-worktree browser session.
- Fixed `PlanWaves` simulating on a cached epic copy, and cached the ticket index per loaded epic.
- Changed server tests to run on a real PTY runner by default, with fake runners and herdr chosen per test. Many sleeps became event waits, and flaky negative-check tests were fixed. Internal only.

## v0.42.0 - 2026-10-29

- Added the Agents page to the web UI. It has a new Agents tab and a session sidebar with a toggle for design sessions. You can read a session's chat, switch between sessions, and send messages with Cmd/Ctrl+Enter. Drafts are saved per session in the browser and shared with the Design composer. Plain Claude sessions accept typed prompts. Sessions without chat, design sessions and non-Claude sessions show a notice, and failures show a banner with Retry. The page also works on a phone, with a full-screen switcher and a New session sheet.
- Added a New session form, reachable from every entry point. The web server validates the first prompt before it creates the session.
- Added `GET /v1/projects/worktrees` and a `worktrees` verb for projects.
- Added browser tab titles for each web page. The Ticket page title comes from the loaded ticket.
- Changed the Epics page to split "In progress" into "Implementing" and "Designing".
- Added a warning when `node` is not on the server's PATH.
- Changed the web session cookie name to use the listener port, so servers on different ports no longer clash.
- Fixed a down dev frontend showing an empty 502. The server now explains what is wrong.

## v0.41.0 - 2026-10-29

- Added disk space protection. The gx server checks free space on each project's repo disk and Go build cache disk. Two settings in `config.json` set the limits: warn (default `"20G"`) and clean (default `"10G"`). Zero turns a limit off. Under the warn limit, every web page shows a banner with a "Clean now" button, and gx sends a chat notice. Under the clean limit, gx holds dispatch for the projects on that disk and runs their cleanup command, `go clean -cache` by default. A project can replace that command in `project.json`, or set it empty to turn cleanup off. Held tickets show a "disk low" verdict on the web, and dispatch resumes once free space is back. Also added `gx server disk status`, `gx server disk clean` and their routes.
- Added removal of a merged epic's feature worktree. gx removes it only when it has no changes, no live session or pane works in it, the epic is not queued and it has no open tickets. The epic branch stays.
- Added `gx check`, one entry point for format, lint, typecheck and test. A project can name its own command for each kind in a committed `.gx/checks.json`, or under `checks` in `project.json`. A kind it leaves out runs the gx default. `gx check` runs on working changes by default and takes `--staged`, `--since <ref>`, `--full` and `--kind`. gx records each run. Finishing a ticket is refused unless `gx check` passed or `--check-failures` names follow-ups. Agent skills now verify through `gx check`, and `gx evolve` reports slower checks and flaky tests.
- Added check onboarding. gx detects commands from the project's Makefile, mise, just and `package.json`. `gx project add` and `gx project onboard` ask for the check config. The Epics page shows a banner for projects with no check config, with a "Set up checks" dialog that saves it.
- Added the Tray to the web top bar. It holds three small meters for the gx server's machine: CPU, memory and disk. Each meter is grey, amber or red by state, and hollow when there is no reading. Clicking it opens a popover with the host name, CPU and memory values, the top 3 processes or agents by CPU and by memory, and the disk rows. A disk row lists its projects only when projects sit on more than one disk. An agent row adds up its whole process tree and links to its ticket. The Tray fades and keeps its last values while the server is offline. Also added `GET /v1/health` and `gx server health`.
- Added `gx tickets follow-up search`, to check new follow-ups for duplicates among open and archived ones.
- Added `gx brief go-build` and `gx brief go-vet`. `gx brief` now shows the error first, collapses repeated go-test failures into one line with a count, and skips the e2e web build when `dist` is current. `gx brief playwright` takes bare flow numbers. `gx brief go-test` sets `GOMAXPROCS` to two fifths of the CPU budget (half the cores, or `GX_TEST_CPUS`) unless it is already set, so parallel agent runs no longer saturate the machine.
- Changed `gx tickets section` to refuse blank content. It gains `--clear`, and the 2-argument form now reads a section without changing it.
- Changed `gx tickets` addresses to accept single-digit ticket ids without the leading zero, such as `epic/3`.
- Changed the gx test suite to run its steps side by side through `scripts/test.sh`, with server tests in parallel and sleeps replaced by condition waits. `make test-server`, `test-race` and `test-short` and `scripts/test-shards.sh` are gone.
- Fixed moving a ticket blocked by an archived epic being refused. A `blocked_by` on an archived epic now counts as satisfied.
- Fixed `gx cleanup` archiving the follow-ups and follow-ups-archived epics.
- Fixed a queue where every remaining pause waits for an answer being logged as deadlocked, which started an investigate ticket.
- Fixed "Clean now" with no cleanup work to report "no cleanup command set".
- Fixed a failed agent launch deleting other launches' registry entries.
- Fixed `expected_context_window` values under 1000 being accepted.
- Fixed Playwright e2e runs leaving a new temp dir of binaries behind each time, and test temp homes leaking Go module caches.

## v0.40.2 - 2026-10-28

- Fixed long Design page answers being typed into the agent but never submitted. The native runner now waits after a paste before sending Enter, so claude no longer reads the Enter as part of the bracketed paste.

## v0.40.1 - 2026-10-28

- Changed Epic page ticket cards to grow with their content. A long "after ..." blocker list no longer squeezes the title: the list is capped and anything past three blockers folds into "+ N more". Titles and ticket numbers are now 16px, and status marks are bigger.
- Changed web UI badges to 16px by default.
- Fixed the large note editor on the Design page hiding behind the iOS keyboard.

## v0.40.0 - 2026-10-27

- Added time labels to Epics page cards, on the line under the title: `gx · 2h 5m · Implementing...`. Needs you reads `waiting 7m`, In progress counts from the first claim, enqueue or first design session, Ready to queue and Ready to design read `created 3d ago`, and Finished reads `5h ago`. Labels tick while the page is open. Queue items now record their enqueue time, shown in `gx server queue items --json`, and a map stamps `design_started_at` on its first design session.
- Added an Auto menu to the Design page footer, with Auto-advance and Auto-queue switches. Auto-queue stays disabled until the server supports it.
- Added skill bundle install to `gx server start` and restart. It keeps the mode used last: a dev install re-links from its checkout, else gx installs managed copies. It never fails the start. A problem prints a warning and shows a toast in the web UI that stays until closed.
- Added a confirm popover before Interrupt on the Design page, so a stray click can't end the agent's turn.
- Changed the Design page layout. A question round opens in a Questions view that fills the column, with a "Questions (n of m) | Chat" toggle. This replaces focus mode. A progress ring sits left of the Design name. On a phone the current step shows under the name and opens a steps sheet. New session, the live-session list and Delete design moved into a "⋯" menu, which is a bottom sheet on a phone. Note boxes are 5 lines, scroll into view and open in a large editor. Moving to another question starts at its title. Chat and question text grew from 14px to 16px.
- Changed the web UI to use one shared Modal for every dialog. It closes only on a backdrop press, not when a drag ends on the backdrop.
- Changed the back links on the Design and Epic pages. The Needs-you count moved onto the Epics tab, and the Ticket page has an "Epic: <name>" button.
- Changed the Epic page: ticket IDs get a wider column, siblings sort by number, the done count is a badge and Show more is a quiet button. Ticket card titles wrap instead of being cut off.
- Changed the Epics page to hide empty sections.
- Changed the top bar to show the connection dot only while offline. The AFK menu item is easier to read and shows a switch.
- Changed the Stats page to split "Epics merged" into Epics merged and Designs completed. A map epic used to count each feature twice.
- Changed design sessions to launch and resume with AskUserQuestion banned, as loop agents do. A `--disallowedTools` in `agents.claude-args` now merges into gx's own ban instead of replacing it.
- Changed `gx-design` and `gx-triage-follow-ups` to prefer the correct fix over a quick one.
- Changed markdown in the web UI to style fenced code blocks.
- Fixed a Design Send whose Enter Claude swallowed, which left answers unsent in the input. Send now nudges until the turn starts, and raises an Actionable with the text if it gives up.
- Fixed the closed phone "⋯" menu backdrop blocking every click.

## v0.39.0 - 2026-10-27

- Added Design worktrees. Every Design now runs in its own `<map>-design` branch and worktree, and the server rebases that branch onto trunk at each session open. `gx agent link` prints the rebase note. Step 8 merges the design branch into `<map>-impl`. gx then removes the design worktree and branch, and deleting a map removes them too. `gx-design` refuses to work in the trunk checkout. Also added `gx designs worktree <project:epic>` and `POST /v1/designs/worktree`.
- Added recovery for every pause from the web UI. One server table maps each pause kind to the verbs that recover it. The TUI, the web UI and `gx-investigate` offer only those verbs, and every refusal names the status and the verb to use. The web gains Retry, Merge again and Start over. Every write button shows a spinner while it runs and a toast for errors and refusals.
- Added dirty-trunk merging. When uncommitted trunk files clash with a merge, gx backs them up to `refs/gx/backups`, sets them aside, fast-forwards and restores them, with no pause when the restore is clean. When it is not clean, the epic pauses and shows the file list with "Stash, merge and restore" and "Merge again". Stash, merge and restore leaves conflict markers and opens a trunk-conflict ticket in the target checkout. That ticket finishes once no markers are left, and Start over restores the backup. Backups older than 30 days are pruned. Also added `gx server epics stash-merge` and `POST /v1/epics/stash-merge`.
- Added recommendations from `gx-investigate`. It may retry a repair or zero-commit pause by itself, within a guard rail. When it cannot, it leaves a diagnosis and marks one web button "Recommended". A person's recovery verb cancels the open investigate child.
- Added "Fix it with an agent" to cards paused for repair on the Epic page. It opens a dialog with a `/gx-investigate` prompt, a Copy button and "Start gx agent". Also added `gx agents fix <project:epic/NN>`, `POST /v1/tickets/fix-agent` and the `agents.fix-agent-remote-control` setting.
- Added a Grilling section to the Stats page, with Words read and Questions asked cards. gx saves the counts when a Design conversation ends and sweeps uncounted ones at server start. `gx tickets migrate` backfills older Design sessions.
- Added verify budgets. `gx-to-tickets` splits a large verify into parts of at most 70K expected tokens, plus one collect ticket per round. ralphloop stops a verify session 20K below the smart zone with one finish-up prompt. A cap stop does not use up one of the 3 rounds. Also added `--section` to `gx tickets show`, and a hidden `gx tickets list` alias.
- Added mock checks. `gx-prototype` stores the approved mock in the ticket store. `gx-to-spec` lists its Mock states, and `gx-to-tickets` adds a Mock check section to UI tickets. `gx-implement` and `gx-verify-epic` compare screenshots of the built page with the mock.
- Added a Send popover in the Design page grilling sheet. It lists unanswered questions, with "Send anyway". Also added Focus mode, which fills the chat column with the sheet. It replaces the full-screen overlay.
- Added a "N more need you" count on the back link of the Design and Epic pages.
- Added `gx brief conflicts` and `gx brief playwright`, and `gxfixture --env`, which prints a sourceable env.
- Changed the Epic page layout. The header has a ProgressRing and the kind badge. One bar holds a stats line and the buttons, and Can't merge notices show in a tinted box. Tickets are one-line cards with status words like "running · 4m · $0.62". Done and cancelled tickets sit under a divider with "Show N more", and a collapsed More stats card sits at the bottom. The Epic and Ticket pages switch to the wide layout at 640px. A Design's header now shows time and cost.
- Changed the ticket verb `relaunch` to Retry. `relaunch` stays as a hidden alias for one release. Retry on an answer-class pause prompts the live agent.
- Changed a merge ticket that rebased onto the claim-time trunk to count as done, even if trunk moved since. The merge-ticket retry cap rose from 2 to 3.
- Changed `gx-grilling` to skip the "Shared understanding" question after a straightforward grilling. It prints a short summary of what it recorded instead. The Destination grilling never skips.
- Changed a finished epic's label to "Merged" in the TUI and on the web.
- Changed skill guidance. Bug-fix tickets need a check that the test fails on the old code. `gx-to-tickets` checks behaviour claims against the code. Code-review subagents get the spec. Implement, TDD and conflict skills never `cd` out of the worktree root.
- Fixed clash detection missing files in new directories and the old path of renamed files.
- Fixed Start over counting done and investigate fork children.
- Fixed a verify session getting the stop prompt again after a corrective retry.
- Fixed TUI answer, choose-base and reopen-and-retry falling through to resume.
- Fixed the TUI Start session dropping the rebase note and trust flag, and hiding real errors.
- Fixed backfilled Design records being added to token sums.
- Fixed the New Design sheet: it now stays above the iOS keyboard, stops iOS AutoFill on the slug field, and stays open when a drag ends on the backdrop.

## v0.38.1 - 2026-10-26

- Added a Delete design button to the Design page, for an uncharted design: a map with no Destination, no tickets and no live session. The button shows up without a reload once a session stops. Also added `gx designs delete <project:epic>` and `POST /v1/designs/delete`.
- Added a project filter to the Epics page. It shows when there are two or more projects and applies to every card, follow-ups included. It works together with the text filter and is remembered across reloads. Finished is filtered by project before the cap.
- Added a top-bar menu. The AFK toggle and the build info moved into it.
- Changed New Design to open as a writing sheet over the page, with a bottom sheet on phones. The Design page no longer has an inline New Design form. The sheet picks its starting project from the draft or from the Epics project filter. The draft stays until Start or Discard, and closing the sheet keeps it.
- Changed New Design to write the map epic before it starts the session. Map-pending design rows are gone. If the start fails after the map is written, the sheet clears the draft and opens the Design page, which shows the reason next to Start design session or New session. The response is a single result with `start_error`.
- Changed `gx-design` and `gx-wayfinder` to chart into an existing map epic.
- Changed every claude agent gx launches (Design, chat and History resume) to start in auto permission mode, unless the caller already passed a mode.
- Changed the Epics page to list Ready to queue before In progress.
- Fixed the `gx-to-tickets` create-tickets quiz not showing as a grilling round, so the Design session never became Actionable.
- Fixed the pull and push modals redrawing 10 times a second while they wait for a keypress.

## v0.38.0 - 2026-10-26

- Added auto-advance for Design sessions. When a step ends, the server sends Continue by itself after a countdown. Cancel, typing input, Continue, Run Action or turning the switch off stops one auto-send. A runaway guard stops it after 5 sends in a row. The switch and countdown are in the web Composer, the full-screen composer and the TUI Agents tab menu and info row. Also added `gx agents auto-advance <id> on|off` and `POST /v1/sessions/auto-advance`.
- Added `gx agent context-window --fits <step>`. It reports whether the next Design step fits under the context ceiling, and reports stop when auto-advance is off. `gx-design` uses it to decide when to chain steps, map runs included.
- Added `gx agent step`, which reports the Design step a session is running. Going idle clears it.
- Added the united Epics page. It replaces the Queue and Designs pages. Cards sit in five server-decided sections with collapse and counts. Needs you shows a reason and an action (Answer, Open ticket, Open epic, Merge), oldest wait first. A Design and its implementation epic share one card. One-off epics and the follow-ups epic get their own cards, and Finished is capped. A filter reaches past the cap, and a New Design dialog is included. In progress is sorted by queue slot, and one-off epics show "Queued #N". `/`, `/q` and `/designs` now redirect to `/epics`. The nav shows only Epics and Stats. `gx server epics` prints the section column.
- Added Jump menus to the Design and Epic pages, with links between a Design and its implementation epic.
- Changed the Design page: it fills the window, with a title row, the chat and a Progress column. The chat scrolls on its own and opens at the newest message. The composer is one line, tool lines are hidden, and a "Working: <step>" row shows on every busy turn. It also has a phone layout. The Designs picker is gone.
- Changed buttons in the web UI to use roles, tones and sizes (`emphasis`) in place of variants. Added kind colors and a progress ring to cards.
- Changed stopped Designs to sit in In progress with Continue, not in Needs you.
- Changed the New Design form to keep its draft across a reload.
- Changed Continue to be hidden after the Branch and Done steps, in every UI.
- Changed `gx-grilling` to mark low-risk questions as decided unless you object. `gx-design` step 4 now grills its design questions in the same session, and runs a second review at most once after a story or scope change.
- Changed skills to tell agents to Write a ticket body to a file and pipe it in, not use a heredoc. `gx-verify-epic` quotes each story from a full read and adds an unchecked story state.
- Changed the `gx-resolve-follow-ups` skill's name to `gx-triage-follow-ups`. It now adds a code-review ticket to the ready epic.
- Changed auto-Continue to read Codex rollouts and to reset Codex sessions with `/new`.
- Fixed the Design check missing a final grilling question because Claude reports idle before it flushes the transcript. The server now waits up to 2s for the turn to finish writing and re-reads the chat.
- Fixed an Action hanging when a background task was still running. `/gx-design` was never typed after `/clear`.
- Fixed transcript lookup across project folders. A transcript missed before its file existed no longer hides the agent's first message. Misses now back off 3s, 30s, then 5min.
- Fixed long `gx-question` rounds not parsing, because the last assistant text was capped.
- Fixed a new design session leaving the Design page when it was linked.
- Fixed Resume that prompts a live agent leaving the pause round open.
- Fixed a turn first seen mid-flight after a watch reconnect showing as Live.
- Fixed a blocked ticket before a paused one being reported as a blocked cycle.
- Fixed finished epics without `completed_at` staying "Implemented" after merge. `gx tickets migrate` now backfills `merged_at`, and skips that backfill for a tracker root outside git.
- Fixed the Triage Copy button doing nothing on plain HTTP. It now falls back to `execCommand` and shows "Copy failed" when that fails too.
- Fixed `guard-bash` quote handling. It now fails closed on unbalanced quotes.
- Fixed the holder bind error to name the unix socket path length limit.
- Fixed the New Design button wrapping on mobile.

## v0.37.2 - 2026-10-25

- Changed the `gx-investigate` skill to note that Retry only prompts a live agent.
- Fixed sessions staying in "starting" forever when `claude` on `PATH` is a wrapper script. gx now also accepts a new pid file owned by a child process of the spawned one.
- Fixed the Design page showing Continue next to Send while a grilling round is open. The round now wins.
- Fixed the Design page's rows not staying at the top on a phone when the chat is short.
- Fixed iOS zooming into focused text fields on touch screens.
- Fixed background task notifications showing up in the chat as the person's reply and closing an open grilling round.

## v0.37.1 - 2026-10-25

- Added a Screen button to the web ticket page. It shows the loop agent's live screen, or the saved screen once the agent has ended. If the live session goes away, the page falls back to the saved screen. The button is hidden for agents without a terminal.
- Added an AFK toggle to the web UI header.
- Added an Interrupt button on the Design page. It replaces Send while a design session is Working and sends Ctrl+C to it. Also added `gx agents interrupt` and `POST /v1/sessions/interrupt`.
- Added a `notify-send` notifier for Linux. gx picks it when it is on `PATH`.
- Changed the grilling round on the Design page: its notes, open question and scroll position now survive a reload, and the draft is cleared on Send.
- Changed queueing: the server and the TUI now refuse to queue a follow-ups epic or an epic that is not open.
- Changed `gx brief` to copy the tool's output into the log while the tool runs. `tsc` errors without a file are now reported as one `(global)` unit.
- Changed `gx tickets migrate`: the totals backfill skips only tickets with unreadable transcripts and adds a note for each one. Any other error stops the backfill. The dry run now prints the same changes as the real run, pause steps included.
- Changed the context-overrun flag to subtract a 50k-token session baseline first, so small estimates no longer trip it.
- Changed the Design page to show Chart for an unknown design step.
- Changed the server to cache transcript paths, auth failures and filed rounds, so snapshots no longer glob the disk.
- Changed agent skills and prompts: agents use `rg -n` and then a ranged Read for files over 150 lines, quote `gx-question` labels in double quotes, and merge small code-review fixes in one area into one fix ticket. `gx-follow-up` now says that category is required and where it goes.
- Changed `web/` from npm to pnpm.
- Fixed resume, claim and start-over to retire the `## Paused` section as well as the old pause headings.
- Fixed `guard-bash` treating `>` inside quoted text as a file redirect.
- Fixed `gx tickets validate` on a single ticket printing the warning count for other tickets.
- Fixed an epic's `completed_at` being written apart from its other fields. It is now written in the same update.
- Fixed a race in the map-epic kind check. It now runs inside the epic edit lock.
- Fixed a `RevParse` error being ignored when a merged epic is stamped.
- Removed the deprecated `--provisional-destination` flag. Use `--destination-unconfirmed`. `gx tickets migrate` still renames the old `provisional_destination` field.

## v0.37.0 - 2026-10-25

- Added `gx brief`, a wrapper that runs tests and type checks and prints a short report instead of raw output.
  - It supports `go test`, `vitest` and `tsc`. A passing run prints a one-line result. A failing run lists the failures with shared size limits and a line to re-run them. `tsc` errors are grouped by file.
  - Package-level Go failures are labelled, and `TestMain` panics show as text.
  - It runs `vitest` and `tsc` from the local `node_modules`, and lets `vitest --watch=false` through.
  - It exits with code 2 for an unknown tool or a bare `-C`.
  - It removes old reports after a retention period and handles signals.
  - The `gx-verify`, `gx-implement` and `gx-merge` skills now run tests through `gx brief`.
- Added a `design_step` field to design (map) epics. The Design page reads Progress from it, `gx-design` sets it at every step, and the page refreshes when it changes.
- Added a `verify` ticket type, a `gx-verify-epic` skill and a Verification section in the spec. The skill writes a summary of each round to the ticket. Added a `gx-ui-check` skill, and `gx-design` points to it.
- Added pause reasons to the epic page.
- Added a Playwright web test suite with fixture scenarios (paused, design) and a fake Claude, `fakeclaude`, for end-to-end flows.
- Fixed long prompts: the native runner now pastes them, so Claude gets the whole text.
- Fixed the answer area on the ticket page.
- Fixed the mobile design picker: it now closes when you pick a design.

## v0.36.1 - 2026-10-24

- Added a stall check for headless tickets that wait on a permission request. gx now pauses such a ticket at once, and returns it to claimed when the block clears. A restart re-pauses blocked tickets and leaves answered requests alone. `gx doctor` reports tickets blocked on permission requests.
- Added a dependency install step to ticket worktrees. gx finds the lockfile, picks the package manager, and installs in the agent's worktree with a shared 5-minute budget. It logs the output tail on failure. A failed install pauses the ticket and discards the worktree. A `packageManager` whose version does not parse is rejected.
- Added a full-screen view for a grilling round, opened from the composer on the Design page.
- Changed grilling and investigate skills: every question is self-contained, the closing confirmation is asked as a round, and `gx-investigate` notes the missing Continue after a design run.
- Changed the server to log the first prompt and action steps at info level.
- Fixed the server lock: it is retried when the lock file names the current process.
- Fixed a slash first prompt that sat unsent. The server now presses Enter again.
- Fixed the Design page: round markers are read at line starts, answers survive a reload, and design questions are labelled by id (`Q8b` shows as `8b`).
- Fixed typing in a round re-parsing every card. Markdown is now memoized.
- Fixed the worktree scan: it skips vanished branches.

## v0.36.0 - 2026-10-23

- Added a Design page to the web UI, so you can run design sessions from the browser.
  - A Designs picker lists each map by progress. You can filter it, collapse "Not started", and use it on a phone. A Progress tree shows each map's step and phase.
  - You can start a New Design (from a rough idea or a project), open or switch sessions, and restore or stop them. You can send messages and press Continue.
  - The session chat shows tool calls folded, compaction marked, and the last 300 messages. It renders markdown in question cards.
  - A Grilling round shows as a docked question sheet, and one Send answers the whole round.
  - Session failures show as banners, and notifications link to the Design page. The page reports its focus to the server, which silences notifications for that session.
  - Unreadable `gx-question` blocks are filed into one follow-up. A Done Design shows no banner after a clean exit.
  - New `gx designs open --idea` and `--project` flags.
  - A map is marked done when its implementation epic merges.
- Added a Stats page to the web UI, and a Stats section on each epic page. They show activity, cost and effort, and friction (pauses, run events and how pauses ended).
  - Run `gx tickets migrate` (or `gx server restart --migrate`) soon after you upgrade. It backfills tokens, cost, lines and friction summaries on past tickets and merged epics from transcripts and run logs. Old transcripts age out, so the longer you wait, the more history is lost.
  - Pause endings in old data show as `unknown`.
  - Tickets older than the ticket store get the store's first day (2026-10-06) as their creation day. This shows as a spike on that day.
- Changed the web UI pages to 1366px wide, and tidied the Design page sidebars and note composer.
- Changed design skills to take a rough idea, write `gx-question` blocks, group spec-draft questions into one map ticket, and open the implementation epic last. Grilling questions now pick `yes-no` or `options` by shape, and `recommended` matches the proposed answer.
- Fixed the Design page crashing when the chat has no round, white-on-white prompt bubbles, layout overflow, and question-sheet bounce.
- Fixed design pages not answering while a background task runs.
- Fixed typing into a session when a person has a draft. gx now clears the draft instead of refusing.
- Fixed a Claude marker followed by a no-break space not counting as blank.
- Fixed the web build and plain-http load, and added type-checking to `web-test`.
- Fixed a failed Continue or Action step: the server now raises an Actionable.

## v0.35.10 - 2026-10-23

- Changed the ticket word "parked" to "paused". Read this before you upgrade.
  - The migration is a one-way door. An older gx rejects `status: paused`, so update all gx binaries first, then run `gx tickets migrate`.
  - The same `gx tickets migrate <path>` run also moves each live `## Needs Answer` and `## Handoff` section into the ticket log. Until it runs, the web UI shows no open question on an old ticket without a log, and cannot answer it. If you skipped it, run it now. See `docs/web-ui-security.md`.
  - The `park`, `unpark`, `drain` and resume-on-start aliases still work. The next release removes them.
- Added a host check to the web UI listener. If you open the UI by a MagicDNS name or any other hostname, add it to `server.web.allowed-hosts`, or the UI answers HTTP 403. IP addresses and `localhost` are unaffected. See `docs/web-ui-security.md`.
- Added the new pause words across gx, on top of the `paused` status.
  - New `pause` and `resume` verbs. Epics show as `Paused` with a reason, and the TUI and web UI label every pause reason and offer actions by reason.
  - The queue's pause and drain are replaced by `Finish and pause`. The web `Unpark` form is replaced by action forms by reason.
  - "Land" is now "merge", "reset" is now "start over", and session relaunch is now `Restore`.
  - The agent-facing iteration status `needs-answer` is now `asking`.
  - The skills, glossary and docs use the new words.
- Added a ticket page to the web UI.
  - It has a header, a stat line, a link to the epic, and refreshes when anything in the epic changes.
  - An action card groups everything you act on. `Resolution`, `Related` and `Description` sections show the ticket body, and `Runs` shows one line per run, including runs with no normal end and work after a pause.
  - A broken (`Error`) ticket shows a working page, and a malformed address returns 404.
  - Ticket titles on ticket lines, the epic page, the Queue and one-off finished rows link to the page.
  - The shared Markdown component now renders GFM and ticket links.
- Added `gx server restart --migrate`.
- Added a warning when a ticket body names a sibling ticket that is missing from `blocked_by`.
- Changed epic-scoped verbs to accept `project:epic` addresses, and `queue remove` and `queue move` to accept an epic address.
- Changed the TUI to queue whole epics only.
- Changed the web UI to swap the running and done colors, and to drop cards from epic tickets.
- Changed the wire field `provisional_destination` to `destination_unconfirmed`.
- Changed the Agents tab to skip the render when a frame has not changed.
- Fixed gx queueing a draft epic. It now refuses, and `gx-to-tickets` creates new epics as draft.
- Fixed the Pause rounds block showing `answer: (empty)` for a free-text answer.
- Fixed a leftover `Paused` section being lost from the Description of a ticket that is not paused.
- Fixed a long ticket title not wrapping beside the id in the web UI.
- Fixed `guard-bash` flagging file redirects that sit inside a heredoc body.
- Fixed the Claude UI agent runner checking for an empty prompt before the screen redraws.
- Fixed the vendored skill sync not reporting a license change in `--check`.

## v0.35.9 - 2026-10-22

- Added land visibility for epics, so a stuck or running merge no longer looks like `Awaiting merge`.
  - A new `merge-blocked` epic state shows when a land is refused. The reason is stored, and the clash message lists only the clashing files and uses per-kind "merge again" wording.
  - A new `merging` epic state shows while a merge runs.
  - The epic list row and the epic detail payload carry the land-block kind and reason.
  - The web UI shows `Merge blocked` and `Merging` states with the reason, on the epic page, the Epics page and the Queue card. The Queue tab in the TUI labels both states too.
  - A `Merge` button on the epic page and on the `Merge blocked` Queue card starts the merge. It uses a new merge route, which refuses one-off epics and checks the epic state first.
- Added vendored skills: gx now bundles its own copies of upstream skills (`gx-grilling`, `gx-domain-modeling`, `gx-unslop`, `gx-research`, `gx-prototype`, `gx-wayfinder`, `gx-to-spec`, `gx-verify` and the `gx-thermo-nuclear-code-quality-review` review default), with credit to upstream for `gx-tdd`, `gx-to-tickets`, `gx-implement` and `gx-resolving-merge-conflicts`.
  - A manifest records each skill's origin, and a test checks that every vendored skill has a manifest row.
  - The sync script has a `--check` report, a `--merge` strategy, a port diff, a license gate and a missing-path report.
  - Guards reject bundled skills that call other skills that are not in the bundle (this includes fenced code) and reject leftover conflict markers.
  - Bundled skills are linked by relative path. `gx.md` documents their origins.
  - A new `sync-vendored-skills` agent skill runs the sync.
  - `gx-verify` has a TS/JS row and skips checks when a tool is missing.
- Added a home screen icon and favicon to the web UI.
- Changed the web UI to animate running epics and tickets.
- Changed the Queue tab to show an epic queued by its epic address, and the epic page to show `Not queued` for an unqueued epic.
- Changed the `gx-to-tickets` template to drop the ticket number from the H1.
- Fixed the server not publishing `ticket-changed` when a live agent blocks or unblocks, so the web UI now updates right away.
- Fixed the ralph loop not counting commits an agent made on a detached HEAD.
- Fixed a white band behind the answer and unpark forms in the web UI.

## v0.35.8 - 2026-10-21

- Added an Epics page to the web UI, at `#/epics`.
  - It lists epics by lifecycle: ready to queue, designing, waiting to design and recently finished. A search box finds any epic by name, and a header line shows the follow-up counts.
  - A `Queue` button on each ready epic, and on the epic page, queues the epic. The list refreshes live and refetches after the connection comes back.
  - A shared top bar links the Queue and Epics pages. The Queue moved to `#/q`, and `#/` redirects there.
  - New route `GET /v1/epics` and a `gx server epics --json` command return the same data, including blockers, last activity and follow-up counts. The epic detail payload gets a `queueable` flag.
  - `gx server queue add` accepts an epic address and refuses an epic with no open ticket with `no-open-tickets`.
- Added `claimed_at` and `done_at` to tickets, and `created_at` and `completed_at` to epics. `gx tickets migrate` backfills them. The ticket field `finished_at` is now `iteration_finished_at`.
- Changed the web UI to render the epic summary as markdown, and to show a centered spinner while a page loads instead of skeleton rows.
- Fixed the web UI showing a blank page after a reload. Pages now repaint from a copy in `sessionStorage` while fresh data loads, and the page background is dark before the bundle loads.
- Fixed the epic page back link. It now goes back in history after in-app navigation.
- Changed `make install` to build the web UI first.

## v0.35.7 - 2026-10-21

- Added an epic details page to the web UI, at `#/e/<project:epic>`.
  - It shows the epic summary, a progress bar split by ticket status, and one line with the state, done count, wall-clock time, cost and agent time. Cost and agent time count landed tickets only.
  - Done tickets sit in a closed `✓ N done` list, nested under their parent. Live tickets are tinted blocks that nest forks, show what blocks them, and show the question and an `Answer →` link when a ticket needs an answer.
  - The page refetches when the epic or one of its tickets changes, and running tickets count up their elapsed time.
  - The epic name on an active Queue card and on a Recently finished row links to the page.
  - New route `GET /v1/epics/detail` and a `gx server epics detail` command return the same data.
- Added a `finished` epic state for epics that are merged. Completed but unmerged epics stay `awaiting-merge`.
- Changed `gx-to-tickets` to write a short `## Summary` on every new `-impl` epic. The epic page shows it.
- Fixed loop launches that failed with `invalid_agent_argument`. herdr rejects launch arguments with a newline, so the GX system prompt is now one line, and Claude loop launches read it from a file in the user cache dir.
- Fixed `TestAgentLog_HerdrClaude` hanging on macOS. It now keeps its fake transcript path under a temp dir, not the filesystem root.

## v0.35.6 - 2026-10-21

- Added the server version to the Queue header in the web UI.
- Changed the web sign-in link parameter from `t` to `gx_token`. Existing sign-in links that use `?t=` need to be regenerated.

## v0.35.5 - 2026-10-21

- Added web UI support for unparking tickets.
  - New web Unpark forms and answer results let you answer a parked ticket and reopen it from the browser.
  - New web permission card for permission requests.
  - The web unpark answer-and-reopen is atomic. The answer and the reopen run under one ticket lock, so a failed unpark leaves no answered log on a parked ticket. The state token is checked again under the lock, and a log read error is now an error, not a stale refusal.
- Added a nudge for idle agents. An agent that has neither asked a question nor reported finished gets one fixed nudge after `execution-queue.stalled-nudge-delay` (default 2m), logged as `stall-nudged`.
- Removed the TUI `m` answer flow. Answering now happens in the web UI.

## v0.35.4 - 2026-10-20

- Added one-offs, a lightweight inbox for tickets that do not belong to a project epic.
  - Submitting a one-off puts it in a shared `one-offs` epic. gx detects one-offs by that epic name and tracks their age per ticket.
  - A one-off runs in a scratch directory when the project has no VCS. A one-off that makes no commits is allowed.
  - Ended one-offs are archived and stamped with `completed_at`. References to an archived one-off, such as `blocked_by`, follow its original address, so dependents still unblock.
  - The one-offs root leaves the queue while it is idle, and its card shows no done/total count.
  - Recently finished one-offs appear in the snapshot. The TUI and web UI show a one-off marker on them.
  - New config key `execution-queue.max-one-off-agents` caps how many one-off agents run at once.
  - Removed the `--commits` and `--base` flags and the no-VCS check from one-off submission.
- Fixed a code-review ticket waiting on its own fix tickets.
- Fixed the runner claiming an investigation that a late finish had already completed.
- Fixed the native runner showing the deny-reason lock before attach input is held.
- Changed the web UI dev server (Vite) to bind to `127.0.0.1`.
- Internal:
  - Moved the ticket-move engine into its own package, `tickets`.
  - Sharded the server tests across processes, and CI now runs through `make test`.
  - Fixed flaky tests: the grace-test fixture now waits for a launched run, the fake claude agent exits when its parent dies, and the ambiguous-land test sets a git identity.
  - Changed the view model to track a received snapshot with `Loaded` instead of `Seq`.
  - Added the one-offs spec, ADRs and glossary terms.

## v0.35.3 - 2026-10-20

- Fixed the release build: the web UI's canned snapshot fixture now carries `has_repair`, so `make web-build` type-checks. v0.35.1 and v0.35.2 were tagged but their release builds failed, so this is the first release with the changes since v0.35.0.

## v0.35.2 - 2026-10-20

- Fixed the v0.35.1 release build. macOS binaries are now built on a macOS runner with cgo, so they get the FSEvents store watch. Without cgo, the server falls back to fsnotify.
- Fixed CI: regenerated the web types, which were stale after `EpicSummary` gained `HasRepair`.
- Updated the CI actions (`setup-node`, `pnpm/action-setup`, `upload-artifact`) to versions that run on Node.js 24.

## v0.35.1 - 2026-10-20

- Fixed the server running out of file descriptors on macOS. The ticket store watch now uses FSEvents (one stream for the whole tree) instead of kqueue, which opened one fd per file in every watched directory (~2000 entries). Other platforms keep fsnotify, and its directory walk now skips `.git`.
- Added a web UI dev frontend proxy.
  - New config keys `server.web.dev-frontend` (default off) and `server.web.dev-url` (default `http://127.0.0.1:5173`).
  - With `dev-frontend` on, the web listener forwards non-`/v1` GET requests to the Vite dev server, including websocket upgrades for hot reload. `/v1` stays local.
  - Only loopback targets are accepted; anything else fails the web bind. A reload that changes either key warns that a restart is needed.
  - Added the Makefile target `web-dev-proxy`.
- Improved the web UI readability. Font sizes go up one step, text/muted/dim contrast is higher (dim text passes AA), the surface is darker, tone colors are brighter and card borders are a subdued slate. The Queue content is capped at 1000px and centered on wide screens.
- Fixed the Queue tab matching the focused epic: it now matches by Path only.
- Fixed leader `1`-`8` so they switch tabs outside the Agents tab.
- Fixed `OlderServer` so it is true before any snapshot has arrived.
- Changed the server to send `HasRepair` on `EpicSummary`, so the TUI no longer string-matches for it.
- Changed the agent skills:
  - gx-implement: commits before reporting finished, never in the same block.
  - Skills list merge conflicts and the format check now go through `rtk proxy`.
- Internal:
  - Web types are generated from the server with tygo. `EpicState` and `QueueMode` are typed, and the web view tables are folded into one `STATES` table.
  - Web assets are served with `http.FileServerFS` and an SPA fallback.
  - Typed scan `Decision` constants, a shared `Epic.DoneCount` in server summaries, and `slices.SortFunc`.
  - Design detection I/O is split from the meta write, and the design ref is grouped.
  - The `newWebToken` generator is shared, and the plain-HTTP cookie risk is documented.
  - Documented that web tests run only through `make web-test`.

## v0.35.0 - 2026-10-20

- Added a web UI, served by the server's web listener with the UI embedded in the release build.
  - Token auth protects the listener. `gx web-token` and `gx web-url` print the token and the URL. gx warns when the listener binds an empty host.
  - The Queue screen shows epic cards, a Recently finished list and live status. It stays live over `/v1/events` (with an SSE heartbeat) and reconnects with backoff, a watchdog and an offline delay.
  - The snapshot now carries epic summaries, recently finished epics and the rendered ticket status. `recently-finished = 0` lists none; unset still defaults to 5.
  - The UI has a design system of tokens and primitives (Badge, ProgressBar, TicketLine, Card, Chip, LiveDot, Strip, EmptyState).
- Changed the TUI to read the Queue tab, Recently finished list, queue rows, preview and ticket menu from the server's epic summaries and status.
  - The header shows state labels and the deadlocked reason. The Parked tone and park reason are red.
  - Added states for older servers and no server, and a Web UI line in the help.
- Added a Queue epic header with a counter, a progress bar and a Status line (elapsed, agent time, cost, compacts). Epic states now have icons and colours. Added `ui.ProgressBar`, also used for the Claude status line context bar and the title row queue bar.
- Added Actionable detection for gx-design sessions. An Actionable is raised when a Design session idles on a grilling question or ends its run. It can queue the epic and open the Queue tab on it. Actions ask for confirmation first, and gx switches to the Queue tab after adding tickets to the queue.
- Improved first prompts to agent sessions. They are sent when the agent reports ready or goes idle, with vim-mode ready-to-type detection for Claude, typing rules for Claude and Codex, and a draft check. The input is fully cleared before retyping. First-prompt failures raise an Actionable. "Start session" prefills the trunk checkout.
- Added "Go to design session..." to map ticket menus (map tickets only). Open maps is split into "Maps in progress" and "Open maps".
- Hardened the agent runners:
  - Added a `runner-wait` config knob for every runner.
  - Interrupt picks its key by state and clears the restored prompt with one Ctrl+C.
  - Runners have a busy guard and a single-send rule for slash commands.
  - A Herdr deny with a reason holds the session blocked, and a failed deny reports that the reason was not delivered.
  - nudge and interrupt are refused with `agent-not-ready` when the runner is not ready, and ralph-loop retries Interrupt.
  - The budget stop runs Interrupts in parallel inside the grace period.
- Added `GX_SERVER_LOG_LEVEL` to set the server log level.
- Added a `y` key that copies the visible notifications to the clipboard.
- Added `--category` to `gx tickets follow-up add`. It refuses when the body frontmatter sets a category too.
- Added a PreToolUse hook that rejects `sed -i` and heredoc file writes in ralph-loop Claude sessions.
- Improved the Agents tab. Mouse clicks, drags and releases are forwarded to agents that report the mouse. When the selected session goes away, the session above it is selected.
- Improved the digest export. Long tool results keep their head and tail.
- Improved the Queue tab by caching the rendered preview and glamour renderers. Clicking a tree node's expand/collapse icon now toggles it.
- Changed the agent skills:
  - gx-design: open design questions go back to the map before the spec is written. Grilling questions and the Next line print last. Grilling tickets load the grilling skills.
  - gx-implement: one check per call, failures are re-run with `rtk proxy`, unseen results are never reported, and `-timeout 60s` is required with `-run`.
  - gx-code-review: passes `--parent` on `gx tickets add`.
- Fixed the transcript lookup. It falls back to a session-id search when the derived transcript path is missing.
- Fixed the hard-limit grace expiry reporting "0 agents stopped" when a budget poll stopped the run first.
- Fixed slash commands such as `/clear` counting as delivered on "queued" instead of "started" in the native runner.
- Internal: one shared parked rule across server, ralph-loop and the Queue tab. Tests no longer read the real Claude config or `~/.config`, several test flakes are fixed, and the server test suite is about 40% faster. Refactors of the session-prompting and herdr runner code. Added specs, ADRs and glossary terms.

## v0.34.6 - 2026-10-19

- Changed the Agents tab key for removing a session from `X` to `d`. This matches the delete key in the Worktrees and Stash tabs. `X` was next to `x` (stop), which made mistakes easy. `X` no longer does anything.
- Changed the suggested-action icon to a light bulb.

## v0.34.5 - 2026-10-19

- Added Ghostty support on macOS (1.3.0+) for `gx term` and the worktree terminal menu. Ghostty is detected from `TERM_PROGRAM=ghostty`, and splits and tabs are opened through AppleScript.
  - Ghostty needs `macos-applescript = true`, and macOS asks for Automation permission the first time.
  - Older or unknown Ghostty versions, denied permission, or AppleScript turned off make `gx term` run in place instead. When a split fails, gx prints a short hint.
  - `gx doctor` now shows Ghostty lines. `gx doctor --check-ghostty` runs a live, read-only probe.
  - On Linux, Ghostty is treated as a plain terminal.
- Improved server performance while watching the ticket tracker:
  - Run-log writes and other events that are not about tickets no longer trigger a rescan. The tracker is walked again only when a new directory appears.
  - Ticket files that have not changed (same mtime and size) are not read again.
  - The epic merge target is cached per epic. The cache is cleared when the epic is rescanned, when `project.json` changes, or when a ref moves.
- Fixed a late-finish adoption that closes an epic's last ticket not completing the epic. A manual merge can now also stamp a commitless epic that has no branch.
- Fixed epic landing: every epic-completion outcome now goes through one path, under a per-epic lock, including epics with missing refs.
- Fixed the model and effort resolution: it now always takes the run into account. Park events now record the model the run was launched with.
- Fixed "Start session" being dimmed on the epic menu when no server is running.
- Fixed the ticket Context menu fetching iterations more than once each time it opens.
- Fixed `gx tickets section` rejecting content that starts with `-` (for example a markdown list). Flags must now come before the positional arguments.
- Changed the built-in done sound to a softer D5 to G5 chime (peak -10 dB), generated by `sound/gen_done.py`.
- Changed the agent skills:
  - gx-implement: scoped gofmt and `/verify` are required before commit and finish. Each declared seam needs an assertion, or the ticket parks `needs-answer`. The agent must read a file before editing it. The test guidance now matches the ticket's Testing section.
  - gx-investigate: unattended mode is decided by the ticket type. Findings are written to the investigate ticket itself, which finishes `--commitless`. The final report has a fixed six-part shape. Tooling bugs are filed through gx-follow-up, and only commits are cited.
  - gx-code-review: recorded spec deviations are passed to the spec reviewers and the consultant. The `--status claimed` step was dropped.
  - gx-evolve: the Result section has a fixed shape that is easy to scan.
  - gx-to-tickets: implement tickets must have a "Where to look" section.
  - Skill docs and gotchas no longer cite tickets, because their links went dead when tickets were archived or renumbered.

## v0.34.4 - 2026-10-18

- Added a CPU watchdog. The server and each TUI watch their own CPU use (self and children). When usage stays above the threshold, they save a CPU profile, a goroutine dump and a summary under the state dir's `cpu-spikes/`. In evolve maintainer mode, the server files a commitless one-off ticket at the front of the queue to find the cause, at most once per cooldown. TUIs report spikes through `POST /v1/cpu-spike` (`gx server cpu-spike`).
  - Added a commitless, top-level-only `diagnose` ticket type that launches gx-investigate. CPU-spike tickets use it.
- Changed the title row to show the queue status: a mode icon (running, paused, draining), a progress bar and the done/total epic count. The bar is hidden first on narrow screens. With nerd fonts, the agents count shows a robot icon.
- Added `<leader> o` to switch back to the last active tab, from any tab.
- Added `gx agent link <ticket-address>`, so an agent can set its own session's ticket. gx-design sessions are now marked with a magnify icon on the Agents tab.
- Changed the Context menu to open next to its row (below it, or above it when there's no room). A click outside the menu now closes it.
- Improved server recovery (the server-recovery spec):
  - A restarted server now reopens an empty dead claim (no agent, no commits, clean worktree) instead of parking it. It also sees runs that were still launching. Herdr reclaim reopens a claim only when the runner says the agent is gone.
  - Launches never adopt a pane that already holds the agent's label. A stale idle or done holder is closed and the launch retried once. Otherwise the ticket parks `needs-repair` / `agent_name_taken`.
  - Late-finish adoption: when an agent reports finished after its ticket was parked with zero commits, the server lands the ticket or closes it. Unpark and relaunch adopt a late finish first.
  - The background-task gate is released on an idle agent through the runner. With a dirty worktree and commits ahead, the ticket parks and names the dirty files.
  - A trailer-only landing (neither the recorded SHA nor matching patches) now parks `needs-repair` / `ambiguous-land` instead of counting as landed. Finish outcomes always have a kind and a reason.
  - Park writes never overwrite a done ticket.
  - Park events now record the run's runner, label and session.
  - Recovery actions (relaunch, cancel, close-pane, nudge, reset) go through the run's own runner. A human relaunch resets the recovery budget. `repair.Reset` closes an idle or done pane.
  - Land decides under the trunk lock and sends notices and the retro after unlocking. Every epic caller takes the epic's refs from its root ticket.
  - The conflict agent inherits the run's model and effort. Codex `--add-dir` now gets the project dir.
  - Prompt nudges clear the input before each retype, and each nudge decision is logged.
  - Native runner stops re-check the pid and session before signaling, and wait at most one more grace period.
  - `explain` names a fork child's undone parent. `land` accepts a zero-commit park that has commits.
  - Unstarted investigate tickets are cancelled.
- Fixed investigate tickets launching under gx-implement instead of gx-investigate.
- Fixed the TUI using about 50% CPU while a queue ran. The queue status was being computed on every render.
- Fixed the herdr runner polling every 20ms while a background task kept the agent from going idle. It now backs off to 2s.
- Fixed ctrl+z in the Agents tab stopping claude for good. The holder now resumes a child that suspends itself.
- Fixed sessions being marked Exited at server startup. The server now restores sessions before it starts serving.

## v0.34.3 - 2026-10-18

- Fixed the server snapshot spawning hundreds of git processes. Each snapshot used to run about 210 git commands (3 per epic) to find merge targets, so one server event could start about 1000 processes and make the UI lag. Snapshots now take about 0.03s instead of about 1s.
  - The epic merge target is now only filled for epics that can be merged (all done, not merged, not a map).
  - The git reads behind the trunk lookup are cached. A repo change still applies at once.
  - The TUI now debounces event-triggered re-snapshots (100ms) and re-runs once after an in-flight snapshot instead of dropping the request.
- Changed the Context menu look. Dim rows use the overlay color, and the cursor can land on them, with the reason shown in a footer line. The menu also has rule headers, the title in the border, a cursor bar, a filter line and a one-line hint.
- Fixed `?` not opening help on the Agents sidebar. The shared help dialog is now titled "Help" on every tab (it was "Keybindings").

## v0.34.2 - 2026-10-18

- Added one shared Context menu (`m`) on the Tickets, Queue and Agents tabs. It replaces the separate per-tab menus.
  - It lists every action for the focused ticket, epic or session. Suggested actions come first, then named groups (Agent, Edit/copy, Queue). Actions that can't run stay listed but dim, with the reason shown. Each item shows its direct key.
  - A right click on a list row selects it and opens the menu.
  - The ticket menu now opens on archived rows. Status changes moved into it, and the Tickets tab's `s` status menu is gone.
  - Added an epic Context menu on the Tickets and Queue tabs, with "Add epic to queue", Set draft/Set open and Check all. Queue epic headers can now be selected.
  - The Queue tab's ticket menu adds "Approve recovery proposal" (`A`).
  - The Agents tab session menu now uses the shared menu.
- Changed orchestration actions (Resume, Unmute & Reopen, epic Merge) to always go through the server by address. With no server they show "server not running" instead of editing ticket files. "Resume (I answered)" and the unpark action are merged into one "Resume". Added `gx server tickets unmute`.
- Changed Watch to a live modal that follows a headless, PTY or herdr agent's conversation as it happens. Watch works without a server, and an ended agent opens as "not live". The herdr pane jump moved to its own "Go to pane" item.
- Added a hover highlight on the list row under the mouse on the Tickets, Queue and Agents tabs. Hovering never moves the selection.
- Changed the Tickets tab so every epic starts collapsed, and the preview shows each epic's `ticket.md` body.
- Renamed the `D` key title to "drain queue". Removed the `m r` refresh chord from the Worktrees, Status, Commit and PRs tabs. Use `R` instead.
- Added `--blocked-by`, `--type`, `--expected-context-window`, `--commitless` and `--category` flags to `gx tickets add`.
- Changed `gx tickets validate` to show only the addressed ticket's warnings, plus a count of the others (use `--all` to see everything).
- Fixed the Queue tab menu, which treated a server-mode row's address as a file path for Transcript, Answer, status writes and Watch.
- Fixed tickets parked with zero commits when the agent read a background task's output before the task finished.
- Fixed code-review quality agents falling back to a manual review when the review skill can't be model-invoked.
- Fixed a drained claude exit being reported as "holder failed".
- Fixed epic-level `blocked_by` errors on finished tickets.
- Fixed copy-mode positions in the agent terminal shifting when the scrollback trims.
- Fixed session banners and sounds that kept running after close.
- Fixed mark read, mark actionable and stop reporting success when the session meta couldn't be read or saved.
- Fixed help so it ends a focused search on every page before it opens.
- Fixed a click in the agent terminal so it now focuses the terminal.
- Fixed `edit-config` deleting its temp file after an invalid save without a TTY.
- Fixed `gx-cleanup` deleting a branch before removing its worktree.

## v0.34.1 - 2026-10-17

- Replaced the bottom tab bar with a top title row.
  - The title row shows attention items and drops them in a fixed order at narrow widths.
  - Added the `ctrl+o` view switcher overlay, a grouped fuzzy picker. It is wired to the Agents page, which recovers its last row.
  - Dropped the footer row from the remaining pages. Status diff options now live in the focused panel header. Worktrees busy and paste state now show in the panel header, and the PASTE chip is shared.
  - Clicking `?` in the title row now opens help on the Worktrees, Log, Stash, Status, PRs, Tickets, Queue and Agents pages.
  - The help dialog has a new About section. The Worktrees help lists app keys, and cancel shows `esc`/`q`.
  - Added the `ctrl+q` focus-sidebar key to the agents terminal.
- Fixed kitty image diffs, which are now offset by the chrome height.
- Fixed the stash list so it uses its full page height.
- Fixed Status mouse-scroll and panel geometry so they use the main content height.

## v0.34.0 - 2026-10-16

- Added the Agents tab (tab 8, `g a`) for running interactive agent sessions (claude) under the gx server, across every project.
  - The server creates, lists, stops, removes and resumes sessions. Each session runs in a detached holder process under `<data dir>/sessions/<id>/`. Sessions are kept out of `runs.json` and slots. The server reattaches them on start and can resume them automatically (`agents.resume-on-start`). A session can start in a project root, an existing worktree or a new worktree, with an optional first prompt that is typed once the agent is idle. A session with no name gets `<project>-<n>`, which is replaced by the agent's own title.
  - Added live session status (Starting, Working, Idle, Blocked, Rate-limited, Exited). It comes from the agent's OSC 7501 reports, claude's pid file and transcript (rate limits), and the trust dialog. Watch streams push on change and run no tickers, so an idle session does no periodic work.
  - Added Unread and Actionable marks. Unread rises on a finished turn, Blocked, Rate-limited or an unexpected exit, unless a focused TUI has the session on screen. Added `gx agent actionable <reason> [--send <prompt>]...`, so an agent can raise Actionable with a suggested Action. Run Action sends those prompts one turn at a time. `gx-design` now raises Actionable when it needs you.
  - Added the live terminal panel. Frames are paced and dirty rows only, with colors and cursor. It sends keys and pastes (pastes over 1 MB are refused), and the pty size follows the active viewer. It has 10,000 lines of scrollback with wheel scrolling (the wheel is forwarded to agents that use mouse reporting) and a vi-style copy mode (`<leader> [`). Shift, Shift+Enter and modified arrows reach the agent the way xterm sends them.
  - Added a sidebar grouped by project, with status icons, Unread/Actionable marks, mouse click and a `b` toggle. Also added a jump-to-agent popup, a leader key (`agents.leader-key`), a create form (`c`) with a fuzzy, ranked "Where" picker that defaults to the current repo's project, an `m` menu (Run Action, Mark read, Stop, Remove, Resume) and an Exited view. The tab opens on the session you viewed last.
  - Added banners and built-in sounds for sessions (`agents.banners.*`, `agents.sounds.*`). Clicking a banner focuses that session in the TUI. Added AFK mode (`gx afk [on|off]`, `<leader> z`), which also sends session alerts to the project's chat destinations.
  - Added CLI verbs: `gx agents` (opens the TUI on the Agents tab, also from a bare repo's root), `gx agents create [--worktree] [--prompt]`, `gx agents list --json`, `gx agents run-action` and `gx agents focus`. Added the matching `/v1/sessions` API endpoints.
  - The Tickets tab can start a session for a ticket or map epic, and marks tickets that have a linked live session.
  - Added `agents.claude-args` to pass extra arguments to claude.
- Changed every modal menu to filter as you type, using fuzzy matching. Every printable key is now filter text. Arrows or `ctrl+n`/`ctrl+p` move, `enter` picks, `esc` cancels. The `1`-`9` quick-select keys and the worktrees terminal menu's `s`/`h`/`v`/`t` shortcuts are gone.
- Changed OS notifications to carry a group and click actions (terminal-notifier `-group`/`-execute`/`-activate`).
- Fixed leaked session holders and test fakes after a stop right after create, or after a killed test.

## v0.33.0 - 2026-10-13

- Added auto-merge for epics. The server owns landing a finished epic on its target, records the result, and hands off to a merge ticket when a fast-forward isn't possible.
  - Added the server-owned `merged_at` epic stamp. `gx merge` sets it, the server sets it at land time (plus `completed_at` at land, park or nothing-to-land), and a poll-time ancestry check sets it for an epic landed by hand. `gx tickets migrate` backfills it for epics that have already landed. Root refs and gx-cleanup treat `merged_at` as landed, and a merged epic whose branch was deleted is archived instead of being offered for merge.
  - Landing is serialized per trunk, and a second land of the same root does nothing. A land error now parks the root instead of leaving it all-done in the queue: `dirty-trunk` when the trunk checkout has local changes, `land-error` otherwise. A parked root whose epic has since merged is dequeued with "epic merged".
  - Added the `merge` ticket type. A merge ticket has no commits, runs in the epic's feature worktree with no iteration branch, and runs `/gx-merge --ticket`. It is done only when the target contains the branch and no rebase is in progress. When a land can't fast-forward, the server forks a merge ticket instead of parking the root. After two merge tickets in one run, the root parks as `needs-rebase`.
  - `gx-merge` ticket mode adds a fixer and flaky-test triage. It never moves trunk: it reads the target from the ticket and checks ancestry, so only the server moves trunk. `gx-merge` now runs fully automatically, with no pause to review the rebased diff.
  - Added manual merge: `gx server epics merge`, `POST /v1/epics/merge`, and a `merge` item in the `m` menu for parked roots (Queue tab) and complete unmerged epics (Tickets tab). It refuses map epics and epics that are already merged, have a merge pending, are not complete, or have no branch. It recreates a missing feature worktree and lands directly when it can fast-forward. Otherwise it re-queues the root and forks a merge ticket that doesn't count against the cap. The CLI and TUI report the outcome: merged, parked (kind and message), or a merge ticket forked after a race.
  - Added whole-epic `blocked_by`. A token that isn't a ticket id names an epic. It blocks until every ticket in that epic is terminal and the epic has the stamp its landing policy requires. A ticket in another epic blocks on that whole epic unless the ticket is commitless. `gx tickets show` displays this as "epic (via epic/NN)". Added `gx tickets epic set --blocked-by`. `add` and `set` check `blocked_by` when they write. Project validation rejects bad or cyclic epic refs, and refs to another project, to the ticket's own epic or to a map epic, each with its own code. Epic blockers also feed base-branch derivation.
  - Tickets tab sections are now Open epics, Open maps, Complete epics (unmerged), Merged epics, Complete maps and Archived epics. Complete sections start collapsed, and empty sections are hidden. Merged epics show up while the server is running.
  - The Queue tab shows a "(merging...)" phase and shows more of the blockers. The epic chat notice is now split into merged and not-merged, and the retro runs only once the epic reaches its final outcome.
- Changed landing to depend only on the project's `auto-ff-merge` setting. The global auto-merge-epic flag is gone. With `auto-ff-merge` off or missing, a finished root is marked complete and its branch is left for `gx-merge`, instead of parking.

## v0.32.10 - 2026-10-13

- Added a configurable trunk. gx reads `trunk` from `project.json` on every use, never caches it, and falls back to the repo's detected default branch. It never guesses `main`/`master`. When trunk can't be used, every command reports the same error with a hint to fix it, for example `git branch <trunk> origin/<trunk>` when only the remote branch exists.
  - Added `gx project edit-config`. It opens `project.json` in `$EDITOR` and checks the result: the `vcs`/`landing` values and that trunk is a valid branch name (trunk may be left empty). It asks you to edit again after an invalid save on a TTY, refuses to overwrite a change made in the meantime, and warns about roots still in flight when trunk changes.
  - The server starts tickets from the root's base and lands them on the root's target, with trunk read again at landing. An explicit `base:` moves only the start point.
  - Added the Missing trunk state. When a project with queued roots has a missing trunk or an unreadable `project.json`, the server stops claiming its tickets. It logs one event and one chat notice when the project enters and leaves the state, and shows the reason in the Queue tab. The state clears by itself once the branch exists.
  - A root landing onto a missing trunk parks `needs-repair` with park kind `trunk-missing`, and the agent stops. The land verb refuses until trunk exists. A stacked root that lands on its blocker's branch no longer needs trunk.
  - `gx merge` merges onto the trunk and reports it as the target in text and JSON. `gx cleanup` checks "landed?" against the trunk and fails with the shared error when trunk can't be found.
  - `gx doctor` reports a missing trunk (no automatic fix) and no longer guesses a trunk when the repo has no project.
  - The worktrees, log, status and commit views follow the trunk. With a missing trunk, the worktrees view shows the error instead of the Base section and blocks rebase and new-worktree. The status view rebases onto `origin/<trunk>` and warns instead of falling back to `origin/main`.
- Changed the `project.json` loader to stop failing on an unknown `landing`/`vcs` value. It falls back to the default, so one typo no longer breaks the ticket store scan.
- Changed the `gx-design` skill to commit the spec, ADRs and glossary terms into the `<epic>-impl` feature branch after publishing tickets. Its late steps (spec, review, tickets) now chain in one session while under 50K tokens of context.
- Fixed a merge into a target branch that isn't checked out anywhere. It moved the root's checked-out branch instead. gx now fast-forwards the target ref directly, and refuses when the target branch is missing.

## v0.32.9 - 2026-10-12

- Changed `gx tickets close --done` to `--sweep` (`--done` stays as a hidden alias). The sweep now also moves cancelled follow-ups into the archive, keeps their status, and adds a Resolution with the original address when one is missing.
- Changed ticket titles to come from the body's first `#` heading, minus any id prefix (with or without a separator or leading zeros), so acronyms keep their case. The title falls back to the slug when the heading is missing or id-only. Long titles are capped in list rows.
- Added `docs/project-schema.json`. gx now writes `$schema` into every `project.json` it saves, and leaves out unset keys instead of writing `null`.
- Changed `gx-bump` to draft the changelog in the background while the tests run, and to commit and bump without a review pause.
- Fixed launch skipping claude's trust dialog when a crashed claude's old pid status file was read under a reused pid. Status files older than the spawn are ignored.
- Fixed a pty agent reattach holding the runner lock.
- Fixed the holder status reporting claude as exited only after the output drain. It now reports the exit first.
- Fixed the TUI blocking while it checks a native agent's liveness for the `m` menu and Watch. The check now runs off the UI loop.
- Fixed an actions menu opening for a row the user has already left.

## v0.32.8 - 2026-10-12

- Changed `agent-runner: pty` from rejected to accepted: the server runs interactive claude in a pty per project. `auto` still never picks pty.
  - A hidden `gx agent-holder` process holds each pty agent. It keeps a raw log and a screen, and serves status, prompts, interrupts and answers over `holder.sock`.
  - Start answers claude's trust dialog from the screen. It moves the cursor to "Yes, I trust this folder" if needed and repeats while the dialog stays up. A start with no claude pid file before the deadline fails.
  - Permission prompts are answered with Enter (allow) or Esc (deny). A deny sends a reason once claude is idle. Allowing a non-permission dialog is refused as `invalid-decision`.
  - After a server restart a live pty agent is reattached. A dead one is reported as died and its ticket parks needs-repair.
  - A pty prompt is nudged once and retyped once, then reported as not delivered.
- Added PTY rows to `gx doctor`: claude pid status, trust dialog, rate limit, and a check that the holder survives a kickstart. Doctor now defaults its runner from the config's `agent-runner`, carries frames and status snapshots in its input and `--record`, and is named as the next step when a start fails for a missing capability.
- Added Transcript to the `m` menu: it shows the ticket's latest session, opened at the bottom. `[` and `]` step between sessions. A ticket with no sessions shows a toast.
- Changed the `m` menu to open on every ticket row, whatever its status. Esc/q close it even when it is empty.
- Changed Watch, which replaces "Answer in pane" and "Watch agent":
  - It is listed only while the agent is live. On herdr it jumps to the pane.
  - It shows a pty agent's holder screen and raw log.
  - `r` refreshes the headless snapshot.
- Changed agent verbs, the budget kill, reclaim, wait and finish to go through each run's own runner, not the configured one. A run whose runner is unavailable at reclaim parks needs-repair and names the runner. Runs still draining on other runners are logged at start.
- Changed agent-dir prune, inspect and cleanup to follow the runner in each dir's `meta.json`. Every agent dir is pruned whatever runner is configured. A dir with an unknown runner is left alone.
- Fixed a herdr run reclaimed under a headless server being finished through headless and left unwatched.
- Fixed claude skipping its pid status file when gx runs inside a claude session: `CLAUDE_CODE_CHILD_SESSION` is dropped from the launch environment.
- Added `github.com/charmbracelet/x/vt` (pinned by pseudo-version) as the pty screen emulator. Replay fixtures of recorded claude output gate future pin bumps.

## v0.32.7 - 2026-10-12

- Added the `gx-follow-up` skill: the one route for filing a follow-up. It picks the project, checks existing follow-ups (and their archive) for duplicates, fills the sections and files it. `gx-investigate`, `gx-to-tickets`, `gx-evolve` and `gx-code-review` now file their follow-ups through it.
- Added epic addresses to `gx tickets show`: `gx tickets show <epic>` or `<project>:<epic>` prints the epic's `ticket.md` and one line per ticket. `--json` is not supported for an epic.
- Added config reload without a server restart:
  - `gx server reload-config` reloads `config.json` into the running server. A broken file is refused and the live settings stay as they were.
  - The server also reloads `config.json` on its own whenever it is saved. Turn this off with `server.watch-config: false`.
  - Each reload shows an OS banner (through `terminal-notifier` on macOS when it is installed) and a TUI toast at its level: success, warning or error.
  - Startup-only keys (`ticket-store.path`, `server.tcp-listen`, `agent-runner`) still need a restart; a reload warns about them.
  - A reload that sets the hard budget limit at or below today's spend waits 60 seconds before stopping agents. Raising the limit, `gx budget increase` or `gx budget override` cancels the stop.
- Added `gx server config-status` (`GET /v1/config/status`): the last reload's result, startup-only changes waiting for a restart and any hard-limit countdown. `gx server status` shows the same as a Config block.
- Added yanking from epic rows in the Tickets tab: `yy` copies the epic name and `yf` copies its `ticket.md` path. `ee` now also opens a server-mode epic's `ticket.md`.
- Added ticket-id matching to Tickets and Queue search.
- Changed `gx server status` to work with a broken `config.json`: it prints the config error at the top instead of failing.
- Fixed `yf` on a server-mode ticket copying its address instead of its file path.

## v0.32.6 - 2026-10-11

- Fixed the budget hard limit:
  - A stopped run now always parks budget-killed, exactly once. Before, the run's own finish raced the kill and re-parked it as zero-commit or iteration-error. Auto-recovery then relaunched it, and two park notifications were sent.
  - Agents that go quiet on ctrl+c are now closed and parked budget-killed too. Their partial work no longer lands.
  - A parked ticket's pane that a nudge sets working again (e.g. recovery R7) is now metered against the budget and stopped by the hard limit.
- Fixed relaunch and nudge spending past the daily budget. Once the soft limit is reached they are refused with `budget-limit`. This covers recovery remedies and agent/CLI verbs. `gx budget override` gets past it.
- Fixed launch discarding the agent lookup error. It is now logged before start.
- Changed `make test` to skip the real-herdr e2e tests unless `GX_E2E=1` is set; `make e2e` sets it.

## v0.32.5 - 2026-10-11

- Fixed the finish gate releasing too early:
  - It now holds on async subagents through interim notices, and until a notification-woken turn ends.
  - A completed compaction is no longer hidden from the unavailable-snapshot recovery gate when its boundary is undated or has the same instant as the cutoff.
  - Codex context exhaustion is now recovered when it shows up on a blocked pane.
- Fixed commitless tickets losing their commits: the commits are now kept.
- Fixed budget notices counting spend from before a budget override. Only post-override spend is counted.
- Fixed `actual_context_window` being overwritten when a ticket is marked done. The peak value is kept.
- Fixed the run preflight to cover every skill the run scope can launch.
- Added a preview toggle for the Tickets and Queue tabs.
- Added epic titles to Tickets and Queue search.
- Changed the Tickets preview to show `category`, `exported_at` and epic timestamps.
- Changed Queue ticket rows to drop the project prefix.
- Changed the `gx-to-tickets` skill to chain same-file and cross-cutting sibling tickets.
- Docs: updated the GLOSSARY and the `gx-investigate` gotchas for async-subagent finish-gate behavior.

## v0.32.4 - 2026-10-11

- Added `gx evolve`, a retrospective workflow that turns finished work into follow-up tickets:
  - `gx evolve inputs` writes per-session transcript digests and a flag table. `gx evolve run` and `skip` share a maintainer lock. `gx evolve all` catches up on every completed epic that has not been evolved.
  - A retro is submitted automatically when a loop epic completes and when a ticket is land-parked or land-errored. Server recovery follow-ups are filed in the follow-up queue. The retro'd epic is stamped when its evolve one-off finishes.
  - `gx evolve export` writes follow-ups to a ticket-only `gx outbox` project in contrib, with the source project name in the metadata block. A reminder lists follow-ups that were not exported yet.
  - Codex evolve launches get follow-ups and gx project context.
  - New settings for evolve. Subagent transcripts now count in session cost.
- Added tracker commands for follow-ups and epics:
  - `gx tickets follow-up add` enforces the follow-up rules, and `gx tickets epic add` adds an epic.
  - `gx tickets move` renumbers a ticket, rewrites its own refs and inbound refs, and validates the target project. It refuses queued or live tickets.
  - `gx tickets close` cancels a follow-up with a resolution. It refuses queued or live tickets too.
  - `add`, `show`, `set` and `section` work across projects. `add` takes a category, and `set` and `section` accept an epic address.
  - The ticket model gained `category`, the `evolve` type, `exported_at` and epic evolve fields. The server stamps an epic's `completed_at` when its root completes.
- Added skills to the bundle: `gx-evolve`, `gx-resolve-follow-ups` and `gx-design`. The tracker contract now documents Follow-ups and the epic verbs.
- Changed `gx project add` to print a `set-path` hint. `set-path` now clears `vcs none`.
- Changed the default Claude model to the `sonnet` alias.
- Renamed `CONTEXT.md` to `GLOSSARY.md` and updated live references.
- Fixed a flaky global-cap runner test in the server.
- CI: raised the `go test` timeout to 10 minutes.
- Docs: added the gx-evolve spec and the follow-up terms.

## v0.32.3 - 2026-10-10

- Fixed a ticket that blocks on a ticket in another epic: an epic can now complete, because cross-epic blockers are resolved when gx checks whether the epic is done.
- Fixed a fork that made a ticket commitless: setting it now clears the ticket's base.
- Fixed a conflict-resolution child with an invalid status: gx now repairs it instead of parking the parent. A repaired child is validated before it is written as done.
- Fixed the `gx-implement` skill: it loads `TaskStop` via `ToolSearch` before it stops a task.
- Queue tab: a done or cancelled ticket keeps its address in the view-model queue, so its row stays visible. A queued epic now shows every one of its tickets.
- Internal: there is now one canonical resolved-epic loader (`tickets.LoadResolved`). The index scan, project epics, runs, ticket writes, iterations queue and the runner all use it, so they see the same resolved epics. Added seam tests for the commitless fork and the conflict-resolution handoff.

## v0.32.2 - 2026-10-10

- TUI: the help modal now shows the gx version in its bottom-right border. Long modal titles are truncated so they fit next to it.

## v0.32.1 - 2026-10-10

- TUI: the app shell now owns the server stream. The Tickets and Queue tabs read one shared state instead of fetching on their own.
  - The shell owns the link lifecycle, toasts, `R` (refresh) and down mode.
  - Link state arrives together with the data, so the two no longer disagree.
  - A failed snapshot is retried while streaming.
  - A snapshot no longer always resubscribes or refetches the queue, and a status change in up mode no longer triggers a snapshot.
  - The snapshot carries the queue mode, and the freshness rule and project scope moved out of the viewmodel.
- Docs: added the missing keys to `config-schema.json`, plus new specs and gotchas.

## v0.32.0 - 2026-10-10

- Added a headless Claude runner, so gx can run agents without herdr:
  - Added the `agent-runner` config key (`auto`, `herdr` or `headless`, default `auto`). `auto` uses herdr when it answers within 2s, else headless. `pty` and unknown values are rejected.
  - `gx server` checks the runner before it starts. It refuses to start (stderr, a server log line and a non-zero exit) on a bad value, on an explicit `herdr` while herdr is down, or on a headless runner with no `claude` on `PATH`.
  - The headless runner runs `claude -p` with stream-json under its own session. It writes `out.jsonl` and `meta.json` to the agent dir. It supports prompt, interrupt, `/compact`, rate-limit detection and permission answers, and it waits for background tasks before it reports idle.
  - If `claude` lacks a needed capability, the ticket parks with a hint to run `gx claude doctor`.
  - On start, the server reattaches saved headless runs. Live runs keep running, finished runs land, and dead runs park as needs-repair. Landing cleans up the agent's I/O files.
  - Agent logs are pruned at start and daily. Set the retention with `server.log-retention`. Parked tickets keep their logs.
- Added `gx claude doctor`. It runs named checks (fixture or live, including headless checks) and prints PASS, FAIL or SKIP with a version header. It supports `--runner`, `--json` and `--record`, exits 1 on FAIL, and warns when `claude` is newer than the recorded fixtures.
- Added `gx server agents watch`, which renders a ticket's agent log, and `gx server agents prompt|interrupt|answer`. A blocked park reason now names the tool and its input.
- TUI: on native runners, a Watch agent modal replaces "Answer in pane". Features that need herdr are hidden when herdr is missing or unreachable.
- The ralph-loop and the server now drive every agent through one runner interface: launch, adopt, finish wait, smart-zone `/compact`, rate-limit waits, conflict resolution, reattach, land, repair and the budget kill. Each server run records the runner it launched with and waits on that runner. Old `runs.json` files load as herdr sessions.
- Herdr runner fixes:
  - A stuck prompt is now nudged and retyped, and gets one fresh session before it parks as `agent_prompt_stalled`.
  - `/compact` now waits through Codex's confirmation.
  - Sessions with running Claude background tasks no longer read as idle.
  - The turn counter survives a gx restart.
  - The runner now closes its own tab on stop.

## v0.31.0 - 2026-10-09

- The `gx server` daemon is now the only scheduler. The in-process ralph-loop is removed:
  - Removed the `orchestrator` config key. `gx ui` always connects to the server. Without a server, the TUI starts in "down" mode: the Tickets tab falls back to a file watch plus a slow poll, and server keys are disabled.
  - Removed the TUI's own queue store and `queue-state.json`. Without a server, `r` tells you to start one, and `c`/`C` do nothing.
  - Removed the run-start modal, drain-and-replace and the quit guard. `D` now only opens the server drain confirm. Quitting is never blocked.
  - Removed the attach lock and the reattach flows. Server reclaim replaces them.
  - Removed scratch folding, the TUI cost aggregator and the old `budget-log.jsonl`. Spend now comes from the server's budget ledger.
  - The Queue header now follows server state. The running title counts the tickets of the epics the server reports as running.
  - Removed the Tickets tab's live rows and the epic "running" marker. Live progress stays on the Queue tab.
  - The Tickets tab's checked selection is now kept in memory. It is no longer saved across restarts.
- Epics now always use `ticket.md`:
  - The loader no longer reads `epic.yaml` or `map.md`. A map epic is detected from `kind: map` in `ticket.md`, and the edit key on an epic opens its `ticket.md`.
  - `gx tickets add` and one-off creation write the epic's `ticket.md`. They also add a missing one to an existing epic directory, and never overwrite one.
  - Project validation reports an epic directory that has no `ticket.md`. `gx tickets migrate --to-store` gives every epic a `ticket.md`.
  - The migration now fails on an unreadable `epic.yaml` or `map.md`, instead of silently writing an empty `ticket.md`.
  - The run-log no longer creates a missing epic directory. It drops the event instead.
- `type: task` is now rejected, with a pointer to `implement` and `gx tickets migrate`.
- Removed the hidden `gx tickets land|reset|unpark|verify` aliases. Use `gx server tickets <verb>`.
- Updated docs and skills to remove the in-process mode. Added gx-investigate gotchas for land-conflict parks, multi-level fork queues, session-limit parks and ticket-done notifications.

## v0.30.0 - 2026-10-08

- Added the `gx server` orchestrator daemon. It owns the queue, the ticket store and the chat sink:
  - Added `gx server start`, `stop`, `restart`, `status` (with `--json`), `logs` (rotating `server.log`) and `install`. `install` sets up a launchd agent, and the agent gets the shell's `PATH`.
  - The server listens on a unix socket, with an opt-in loopback TCP listener. Clients and server check versions when they connect.
  - Added an SSE event stream with a contiguous `seq`. Clients take a fresh snapshot after a gap or a reconnect. Added `gx server tickets follow`.
  - Added `gx server queue add`, `remove`, `move`, `replace`, `pause`, `resume` and `drain`, and `gx server tickets cancel` (with `--stop`, and it also cancels forks).
  - Queue writes are refused with a start hint when the server is not running. Added the global `orchestrator` config key (`in-process` or `server`). With `server`, the in-process loop will not claim tickets.
  - The server claims and launches each queued root's frontier ticket. It fills free slots under `max-concurrent-epics` and takes back live iterations on start.
  - A finished root lands through the merge core and parks on `needs_rebase` when it can't land. A land cut off by a crash is recovered on start. `server.auto-merge-epic` (default off) controls the epic merge.
  - Bases are worked out at claim time and stamped as `resolved_base`. An unclear base parks the ticket as `needs-answer`. The server resolves cross-epic and epic-level `blocked_by`.
  - The server commits the ticket store and pushes to the remote when it can. A graceful stop waits for any land to finish and flushes the store commit first.
  - A launch failure now parks the ticket as `needs-repair` with the launch error, instead of rolling it back to open. Every park goes through one path that publishes a park event and sends a notification.
  - Park messages show the project name and the epic counts. A landed epic sends "epic complete", and a landed ticket sends a chat message. Server notices go to the global destination: start, herdr outages, budget limits and a daily summary.
  - The four repair verbs (`land`, `verify`, `reset`, `unpark`) run as server writes, and still run directly when the server is down. The old repair verbs remain as hidden aliases.
  - Starting while herdr is down works: the server reports the outage and retries every 30s. Outage parks are folded into one digest.
- Added budgets: soft and hard limits, a saved ledger that splits at midnight, and saved latches. Added `gx budget status` (broken down by project) and `gx budget override`. `explain` shows where the override applies, and you can raise the limit while the server runs. The Queue header shows today's spend.
- Added TUI support for server mode:
  - Every tab shows a server indicator. The Queue tab shows a banner when the server is down, reconnects in the background and offers to start the server.
  - `a` adds to the queue (with an agent picker). `D`, `p`, `c`/`C` and `x` drain, pause/resume, override and dequeue. `r` replaces a project's pending entries.
  - The `s` menu runs server actions. The `m` menu can answer and resume a parked ticket. `A` approves a pending recovery proposal.
  - While connected, the Tickets tab updates from the event stream. While the server is down, it falls back to a file watch plus a 30s poll.
- Added projects:
  - Added `gx project add`, `remove` and `set-path`. The hint for an unregistered repo now points at `gx project add .`.
  - `project.json` can override an allowed set of config keys. Projects whose path is missing are shown as unavailable.
  - Added a global `max-agents` slot cap (default 4) shared across projects, plus a per-project `max-agents` cap.
  - Added a built-in `scratch` project and `type: prompt`.
  - The Tickets and Queue tabs show the current directory's project, with an all-projects toggle and a project filter.
  - Notifications are batched and muted per destination. A project's notify block replaces the global one. Added `gx notify --project` and a per-destination `--status`.
- Added one-off tickets with `gx server one-off`:
  - Flags: `--file`, `--commits`, `--base`, `--blocked-by`, `--front`, `--notify`, `--timeout`, `--wait` and `--json`. Front matter in `--file` fills any field not set, and flags win over it.
  - Exit codes: `--wait` exits with 0, 3, 4 or 5. A `--timeout` exits with 6. A duplicate of a live ticket is refused with 7. A down server exits with 8. An escalated recovery exits with 9.
  - A one-off without commits runs in a detached worktree or in its own scratch subdir. A new `gx-one-off` skill is picked by ticket type.
- Added landing policies `on-done` and `on-landed`. With `on-done`, dependents start from a finished blocker's branch until it lands. Added an opt-in auto fast-forward merge of a finished epic.
- Added the recovery engine:
  - Added `gx recovery catalog`, with entries R1 to R14. Most are off by default. R1, R3 (proposal only), R5, R7 and R8 are active.
  - Added the `nudge` verb (logged, streamed, rate-limited), the `set-parent` verb, and the release-gate and finish verbs.
  - Guard rails limit automatic recoveries and escalate failed ones. A high-authority remedy proposes a fix, and `tickets approve` runs it.
  - When a failure needs judgment, recovery queues an investigate ticket. `gx-investigate` gains an unattended mode that is limited to the matched entry's verbs.
  - Added `deadlocked`, `recovery-matched` and `recovery-applied` events. `--wait` waits through a pending recovery.
- Changed `tickets --body` to merge the body's front matter. Map epics are now driven by hand.
- Fixed the Tickets tab getting slower the longer gx ran. Each re-snapshot left the old server event stream open, so every event was handled many times.
- Fixed ralph-loop pausing on messages that were not real rate limits. It now also reads the reset time correctly.
- Fixed ralph-loop landing an interrupted landing again on restart. It now finishes it.
- Fixed a background Monitor task not holding the finish gate. It now holds the gate like a backgrounded command and expires at its own timeout. An agent naming its background task no longer counts as resolving it.
- Fixed the server parking a ticket too early. `finish` now waits for a real finish, and a held land lock is retried instead of parked.
- Fixed TUI display bugs: multi-level fork IDs in server mode, conflict-resolution children (now shown as resolving), and a slow server handshake shown as "server down".
- Breaking: removed the old agent-cap config key aliases.
- Added `github.com/fsnotify/fsnotify` v1.9.0 for the ticket store watch.
- Added ADR 0031 (two native agent runners) and CONTEXT.md slices for the server, projects, one-offs and recovery.

## v0.29.0 - 2026-10-06

- Added a global, git-backed ticket store. Tickets now live in `<store>/<project>/<epic>/…` instead of each repo's `.bare/.scratch`:
  - New config for XDG-aware data/state dirs, `ticket-store.path`, and a per-project `project.json`.
  - `gx tickets root`/`epics` resolve through the store. On an old-shape repo they refuse with a migrate hint.
  - gx is the only one that commits the store. A shared commit loop runs in-process, and edits made while gx was down are committed on the next start.
  - The debug log and other server-owned state moved to the per-OS state dir.
- Added `gx tickets migrate --to-store` (with `--dry-run`). It copies an old ticket tree into the store, converts `epic.yaml` epics to a top-level `ticket.md`, converts ticket types, and validates the migrated project.
- Added canonical ticket addresses (`project:epic/06`), and `06` / `epic/06` still work as input:
  - Added `gx tickets show`, `gx tickets section` and `gx tickets add --body`, all by address.
  - `gx tickets set`, `validate`, `land`, `reset`, `unpark` and `add` accept addresses and print the canonical form.
  - Event logs, commit trailers (`Ralph-Loop-Ticket`) and iteration prompts use the canonical address. The old trailer form still parses.
  - Bundled skills now use `gx tickets` verbs instead of file paths.
- Changed `gx tickets validate`:
  - It checks the whole project, and `--all` checks every project.
  - It detects `blocked_by` cycles across ancestry.
  - It skips graph checks for terminal tickets.
  - It shares one `blocked_by` resolver with the loader, which now reports dangling refs as errors.
- Added a terminal `cancelled` ticket status.
- Added `type: implement`. `type: task` is still accepted as an alias.
- Changed every needs-repair park to go through a single park path that stamps a `park_kind`:
  - zero-commit, needs-answer, blocked-pane, budget kill, CLI land, reconciliation and storm quarantine
- Added `retry-exhausted` parking after N consecutive launch failures (`execution-queue.retry-storm-launches`, default 3). A `launch-failed` event is logged for each failed attempt.
- Added `spinning` quarantine for tickets that cycle between park and re-claim too often (`execution-queue.spin-cycles`, default 3, within `execution-queue.spin-window`, default 5m).
- Added `gx server events kinds`. It is backed by a new events contract package. Events with no ticket address go to a server event log in the store.
- Added a per-ticket file lock taken by every ticket writer, including the epic `ticket.md` timing stamp.
- Changed `gx cleanup scan`, ensure-code-review and notify status to read through the ticket store.
- Changed loop iteration prompts and skills so agents don't edit shell scripts, read from stdin, or leave background shells running. Two iterations had stalled for these reasons.
- Breaking: renamed the `gx merge` JSON field `base` to `target`.
- Added CONTEXT.md and ADRs 0026 (ticket store: markdown is truth) and 0027 (canonical ticket addresses).

## v0.28.17 - 2026-10-05

- Added `gx tickets land`, `verify`, `reset` and `unpark` for recovering stuck ralph-loop tickets:
  - `land` re-lands a ticket's commits and stamps metrics and trailers. It is idempotent and has `--continue` and `--abort`.
  - `verify` is a write-free "did it land?" check.
  - `reset` attics the iteration branch, clears machine-written frontmatter and removes the worktree.
  - `unpark` resumes a ticket from the CLI.
  - They share one `--json` contract with machine-readable refusal reasons.
- Changed the land queue to take an on-disk land lock shared with `gx tickets land`. It defers a contended ticket and retries instead of blocking.
- Added an "Answer…" item to the ticket `m` menu. It opens `$EDITOR` at `## Needs Answer` and offers to resume the ticket.
- Added attic refs to the `gx cleanup scan` report.
- Added `manual-land` and `ticket-reset` run-log events.
- Changed the `gx-investigate` skill so it may repair ralph-loop state, with your explicit go-ahead.
- Changed the `gx-changelog` skill so it can be invoked by `gx-bump`.
- Fixed the e2e idle-while-working test for herdr 0.9.3, which now reports `done` instead of `idle`.

## v0.28.16 - 2026-08-20

- Fixed loop iterations being parked as failures when an agent ended its turn by *printing* a tool call as text instead of running it: gx now detects that case and sends one corrective re-prompt before falling back to needs-answer, and honors a self-report (needs-answer or commitless finish) coming from that retry turn as well
- Added support for herdr 0.8.2's blocked-pane contract: gx classifies the `agent_blocked` envelope as a typed error, auto-dismisses an answerable `trust_directory` dialog during agent launch, and routes every other blocked dialog to needs-repair naming the matched rule id
- Changed Codex quota-reset recovery to park the ticket for a human when the pane is still blocked on its own dialog, instead of sending a "continue" re-prompt that herdr now rejects outright
- Classified herdr's new `agent_name_lost` and `agent_not_ready` launch failures as typed errors, with the lost pane named in the launch-failure reason
- Fixed docs referring to the removed `gx ralph-loop` CLI

## v0.28.15 - 2026-08-18

- Fixed herdr split/tab launches hanging ~2s due to a bad `process-info` arg format (now uses `--pane` flag)
- Fixed herdr splits/tabs losing focus on close by explicitly refocusing the originating pane/tab instead of relying on herdr's unreliable neighbor-focus fallback

## v0.28.14 - 2026-08-17

- Fixed herdr pane-run commands (e.g. status-tab commit) sometimes running in the wrong directory by waiting for the pane's shell to start and apply --cwd before typing commands into a freshly split/created pane
- Landed epics in the tickets view now show their summed cost alongside "took Xm" (previously only live-running epics showed a cost); the elapsed/tokens/cost metrics line now omits each field independently when zero instead of hiding the whole line

## v0.28.13 - 2026-08-17

- Added vim mode indicator to claude statusline: shows NORMAL/VISUAL/INSERT/REPLACE with a Nerd Font icon, fixed-width padding, and per-mode coloring; demo mode cycles through all four
- Moved 5h/weekly rate limit usage segments to their own second statusline row, decluttering the first line

## v0.28.12 - 2026-08-17

- Raised default budget notification thresholds from $5/$10/$15 to $50/$100/$150/$200/$250, matching the higher $300/$350 soft/hard limits introduced in v0.28.11.

## v0.28.11 - 2026-08-17

- Added a `budget` config section (soft limit, hard limit, notification thresholds, all in dollars) — ships on by default at $300/$350 with thresholds at $5/$10/$15. Soft limit pauses running agents, hard limit kills them; includes a run-start banner with cost estimates, a live cost aggregator shown in the Queue tab header, and budget notifications. To disable, set `budget.soft-limit` and `budget.hard-limit` to `0` in `~/.config/gx/config.json`.
- Fixed background-task resolution matching a task ID as a substring of another (e.g. `task-1` inside `task-10`), which could stall the background-task gate; now uses a token-boundary scan instead of parsing specific JSON shapes.

## v0.28.10 - 2026-08-15

- Mouse wheel now scrolls whatever pane is under the cursor, hover-based, no click/focus needed first — wired across Tickets, Queue, Log, Stash, Worktrees, PRs tabs, the help modal, commit-info/PR-comments popups, and output viewports.
- Fixed spurious "done" notification firing alongside the correct park notification when a ralph-loop ticket parks (needs-answer/needs-repair) instead of completing.

## v0.28.9 - 2026-08-15

- Fixed a flaky ralphloop test (`TestResolveCherryPickConflict_TabStillPresentAfterClose_LogsWarningNotError`) by removing `t.Parallel()`, since it mutates the shared global `log` package output via `log.SetOutput` and was racing other concurrently-running parallel tests
- Added `gx tickets filter-run-log` and `gx claude session-path` CLI commands to support investigation workflows
- Added an Archived epics section to the tickets sidebar, with lazy-loading and guarded mutating keybindings
- Fixed idle Status/Queue tabs burning CPU indefinitely
- Fixed background-task tracking: transcript now recognizes `TaskStop` kills and blocking `TaskOutput` retrievals as resolving background tasks; ralphloop rechecks pane idle state after background-task gate release

## v0.28.8 - 2026-08-15

- Added terminal drain for ralphloop runs: stops accepting new work and ends after the in-flight iteration completes, with a drain-then-replace combo keybinding ("D") and interactive drain-choice menu, a distinct end-of-drain notification separate from EpicComplete, and suppression of trailing EpicComplete chat/toast notifications after a drain
- Fixed drain edge cases: runs parked in waitForResume now wake on drain(), and DrainComplete no longer clobbers run.done state
- Fixed spinner/Queue display staleness on mid-run ticket reclaim: fires TicketReattached to resync reattached agents, exposes herdr's state_change_seq for accurate state tracking, guards attachToLiveAgent with seq-versioning, resends prompts on never-started panes, and hardens noActivitySinceLaunch against zero-seq baselines

## v0.28.7 - 2026-08-14

- Restyled sidebar section headers (e.g. Closed epics) to match the tree row shape, and removed the done-icon from the Closed epics header

## v0.28.6 - 2026-08-14

- Made chat notification sending resilient: sealed markdown AST validation, per-send status reporting, automatic requeueing of failed sends, plain-text fallback on markdown parse errors, Slack 429 retry handling, and Telegram retry_after support. Send failures now surface in the TUI.
- Improved ticket preview: show ticket ID and expected context window, suppress "(commitless)" for research/code-review tickets, show metrics for non-done tickets, self-clearing/persistent reattach notifications, wrap long frontmatter lines to pane width.
- Polished Queue tab: collapse long blocked-by lists to a count, show non-candidate ancestors as dimmed rows, dedup empty-state messaging, simplify row dim-style precedence.
- Auto-queue tickets added to an already-queued epic.
- Switched ticket filtering to an allowlist of commitless-by-design types.
- Fixed ralph-stats scratch root resolution to use the gx tickets root.
- Logged notification bodies to run-log.jsonl; fixed cost-decimal escaping in Telegram notifications.

## v0.28.5 - 2026-08-14

- Fixed a flaky e2e test (`TestIdleWhileWorking_AgentStatusNeverReportsWorking`) that could fail under load when herdr transiently returned `agent_pane_busy`; `Workspace.AgentStart` in `testutil/herdrctl/herdrctl.go` now retries up to 5 times with a 200ms backoff on that error, matching the tolerance already used by `PrependPath` for the same class of race.

## v0.28.4 - 2026-08-13

- Fixed Investigate badge appearing on irrelevant ticket statuses
- Fixed EpicFailureReporter leaking queue-state.json into dev machine during tests, isolated test state
- Fixed default sonnet model config
- Fixed stuck prompt submissions not retyping/retrying and live pane leaks on launch failure

## v0.28.3 - 2026-08-13

- Added a `gx-bump` skill that orchestrates a full release: resolves the bump type, runs tests, drafts and reviews the changelog entry, commits, and tags/pushes via `gx bump --yes`.
- Added `--yes` flag to `gx bump` for non-interactive, scriptable pushes.
- Added a `gx-changelog` skill for drafting `CHANGELOG.md` entries via a cheap sub-agent commit summary followed by review.
- Added a chat notification throttle: per-source mute after 5 identical events within 60s, a global mute around 20 sends/min per transport, and batched delivery for chat-member events (flushes every ~6s, collapses repeats into `×N`), with new `UnmuteTicket`/`Unmute-Reopen` suggested actions to recover.
- Added `gx notify --enable/--disable/--status` to control the notification throttle from the CLI.
- Added `yy`/`yf` yank chords (copy epic id+title / file path) and an Investigate suggested action for any problem-status ticket.
- Fixed the Tickets/Queue tabs' chord overlay not appearing while a multi-key chord (e.g. `gg`/`ee`/`tc`) is in progress.
- Fixed `herdr` agent names for long epic names exceeding its 32-character limit, avoiding `invalid_agent_name` errors by hashing the overflow into the label.
- Fixed `type: code-review` ticket launches to invoke `/gx-code-review` directly instead of going through the blocked Skill-tool path.
- Fixed several park/reopen races: reattach now gates on debounce and background-task completion, parked-ticket evaluation is shared and consistent across call sites, and `herdr`'s `agent_prompt_stalled` is retried like a poll timeout.

## v0.28.2 - 2026-08-13

- **Behavior change on upgrade:** added an `agents` config block (`agents.claude`/`agents.codex`, each with `model` and `effort`). Iterations now run under gx's own built-in defaults (claude sonnet/medium, codex gpt-5.6-sol/medium) instead of inheriting whatever `~/.claude/settings.json` or `~/.codex/config.toml` already say. Set a field to `""` to opt back into the agent CLI's own setting; omit it to keep gx's default.
- Added a suggested-actions menu for `needs-answer` tickets in the Tickets tab.
- Added `--maps` flag to `gx tickets epics`; `gx-local-tracker` now writes wayfinder maps to `map.md`.
- The claude statusline now shows a remote-control indicator.
- Reworked git conflict handling around a tracked conflict lifecycle: reconcile and cherry-pick now recognize live conflicts, sequencer state is corroborated before trusting cached branch status, and parked-on-child land outcomes are distinguished from other errors.
- Landing now goes through a dedicated land-queue worker instead of a `featureMu` lock; `gx-implement` no longer routes landing status through agents.
- Tightened `gx-to-tickets` variant/test-file fan-out split triggers.
- Parallelized and hardened the test suite (goleak, per-test timeouts, env-injection seams, `t.Parallel()` across `ralphloop`, `cmd`, and `ui`) to cut CI time and flakiness.

## v0.28.1 - 2026-08-12

- Fixed the smart-zone finish-up prompt naming the wrong skill (`` `implement` `` instead of `` `gx-implement` ``).
- The `gx-code-review` skill was missing from `//go:embed` in `skills/bundle.go`, so it was never installed by `gx skills install` despite being present in the repo's `skills/` directory. Also fixed its `SKILL.md` frontmatter, whose `description` used an unquoted multi-line plain scalar containing a colon (`` `type: `` `), making the YAML invalid. Added a test that checks every directory under `skills/` is embedded, so a skill going un-embedded fails the build instead of shipping silently.

## v0.28.0 - 2026-08-12

- **Breaking:** the `needs-info` and `needs-attention` statuses are gone, replaced by `needs-answer` (person must supply input) and `needs-repair` (gx hit a fault). Agents report `iteration_status: needs-answer` and exit instead of calling interactive prompts; `status: done` is written by gx only after work lands or is validated commitless by construction.
- Iteration agents can now announce-and-stop: commit what is green, write `## Needs Answer` and `## Handoff` sections explaining the question and state, set `--iteration-status needs-answer`, and exit. gx preserves the branch for resume and releases the worktree and permit; the next agent retires the sections and resumes on the same branch.
- The orchestrator now detects blocked panes (involuntary permission prompts, etc.) within ~15 seconds, parks the ticket as `needs-answer` with the question in the pane, ends the iteration (releasing the permit), and auto-unparks when the pane resumes working — without gx sending any keystrokes at a pane holding a blocking prompt.
- Queue tab parked rows now show the park reason as ellipsised subtext; selecting a parked row auto-scrolls the preview to the park section (highlighted orange for `needs-answer`, red for `needs-repair`). Per-epic header counts parked tickets. The Tickets tab status menu allows changing a ticket's status directly, unparking with a single gesture instead of a text edit.
- Chat notifications now carry epic-truth counts (identical across resumed runs) in a fixed-order counts line (`done · in progress · parked · blocked · ready · total`) instead of run-local fractions, and one message fires per parking write. `EpicStarted` and `EpicFailed` events are new; `NoTicketsFound`/`AlreadyComplete` fold into `EpicStarted` so every epic leaving the queue emits exactly one start message.
- Fork children now implicitly block on their parent's own `status: done`, non-recursive — work lands before descendants start. A parent in a park state holds its child until the parent is unparked; a committed-but-unlanded parent also holds children until the cherry-pick lands.
- `gx tickets set --status` now refuses `--status done`/`needs-answer`/`needs-repair` from iteration agents (detected by the `ralph-loop/*` branch), preventing agents from writing status that only gx can verify. The CLI's settable statuses are `draft`, `open`, `claimed`, `done`; park states are machine-written only.
- Removed the `gx ralph-loop` CLI (was never user-facing) along with the dead `textEventSink`/`ralphloop.Report` types and doc comments claiming an invoke path that doesn't exist. Ralph-loop is now driven by the TUI's loop registry only.

## v0.27.8 - 2026-08-11

- Fixed `.scratch` landing under `.git/.scratch` instead of the repo root when run from a linked worktree of a regular (non-bare) repo. Repo-root resolution used `git rev-parse --git-dir`, which for a linked worktree points at `.git/worktrees/<name>` rather than `.git`, so the worktree was misclassified as belonging to a bare repo and its root resolved to the `.git` directory itself. It now uses `git rev-parse --git-common-dir`, which resolves to the shared `.git` dir regardless of which worktree it's run from.

## v0.27.7 - 2026-08-10

- Fixed smart-zone recovery cancelling the very compaction it asked for. gx interrupted the agent, sent `/compact`, and then sent the finish-up prompt as soon as the pane reported idle — but Claude Code reports idle while it is still compacting, and the queued prompt text cancelled the compaction. The context never shrank, so the next poll saw the same over-budget number and did the whole thing again. The finish-up prompt is now withheld until a compaction boundary in the agent's transcript proves the compaction actually completed. Codex, which has no such signal, is unaffected and behaves exactly as before.
- A compaction that is never confirmed no longer retries forever: after two consecutive unconfirmed recoveries in one iteration gx stops touching the pane and routes the ticket to `needs-attention` with the reason recorded, rather than falling back to sending the finish-up prompt anyway.
- Fixed a spurious second smart-zone breach immediately after a successful compaction. Occupancy stays at its pre-compaction value until the agent next speaks, and gx was breaching on that stale number and interrupting the finish-up work it had just asked for. The breach check now declines to fire on an occupancy reading known to predate the newest compaction, while `gx agent` and the TUI keep showing the last known number and landed tickets keep recording their actual context window.
- The run log now distinguishes the three ways a compaction wait can end — the pane confirmed it, the transcript gate released it, or the wait expired — instead of labelling the gated route as a timeout.

## v0.27.6 - 2026-08-10

- **Breaking:** the `children` frontmatter field is gone. A fork's only structural edge is `parent`, written on the descendant at creation; children are derived from it. A ticket file still carrying `children` is now rejected by the loader rather than silently ignored.
- **Breaking:** the `needs-triage`, `ready-for-agent`, and `ready-for-human` statuses are gone, and `status` is now required — a ticket without one is an error instead of defaulting to open. `ready-for-human` was schedulable, so the orchestrator could re-claim a ticket that had been handed back to a human; `needs-info` covers that case.
- Added `gx tickets migrate` to move an existing tracker to the new shape in one pass: it drops `children`, strips the inherited `blocked_by` tokens fork children used to carry, maps the retired statuses, and validates the whole epic (parent graph included) before writing anything.
- Added a `draft` ticket status: accepted by the schema, `gx tickets set`, and `gx tickets validate`, rendered as its own state, and never offered to an agent (a draft ticket never enters an epic's frontier). `gx tickets add` stamps it on a freshly allocated stub, and `gx tickets set --status open` refuses to promote a ticket whose body is still empty.
- Added a `waiting-for-children` state for a ticket whose own work is done but whose fork subtree isn't. It is computed on every render, never written to a file, and keeps its epic from counting as complete — previously such a ticket rendered as done, so an epic could report complete with unfinished fork work in it.
- A run with no runnable work left now parks and waits for a human instead of exiting, and releases its slot in the epic-level concurrency cap while parked. It resumes automatically when the blocking ticket's status clears, or on Enter on the epic's Queue-tab row; the Queue tab shows the stall reason and whether the stalled iteration can be reattached. An epic with no runnable work and nothing a human could clear is still reported as an error.
- `blocked_by` resolution is now a single predicate: a blocker keeps blocking until its own work is done and every ticket in its fork subtree is likewise finished. Fork children no longer declare a `blocked_by` naming their parent, and code-review tickets get their blockers synthesized at load instead of hand-written.
- `parent` is now a validated graph edge: an epic never hands out a parent naming a ticket absent from the epic, or one closing a cycle — the loader drops such an edge and flags the ticket, `gx tickets validate` reports it, and `gx tickets set --parent` validates and writes under the epic's allocation lock so two concurrent re-parents can't jointly close a cycle.
- Fixed fork-parent lookups disagreeing about number padding and case, so a `parent: "4"` naming a `04-…` ticket no longer resolves in some views and not others.

## v0.27.4 - 2026-08-09

- Removed the deprecated `--split`/`--split-from` flags and legacy split terminology in favor of fork/children across tickets, tests, and skill docs.
- Fixed `blocked_by` resolution to derive descendants from a parent-pointer reverse index (not just `Children`, which `gx tickets add` never backfilled) and to scope the fork-sibling exclusion to inherited blockers only, so a direct blocker's own open child can no longer be silently discounted.
- `gx tickets add --parent` now best-effort backfills the parent's children at fork-creation time, and `gx tickets set --status done` now refuses when the ticket has unresolved `blocked_by` unless `--force`.
- Fixed the tickets-tree triangle-left-of-checkbox indent column colliding with nested children's indent, restoring visible nesting at all depths.

## v0.27.3 - 2026-08-09

- Fixed `gx tickets add --parent <id>` not writing the `parent` frontmatter field into newly created tickets, so split tickets created the documented way silently lost their parent link.
- Fixed Telegram epic-complete notifications always failing with an HTTP 400 error due to unescaped parentheses in the MarkdownV2 message text.
- Fixed the Queue tab silently dropping a checked-but-not-yet-started epic from `MaxConcurrentEpics` auto-promotion whenever gx restarted before its turn came up; it now offers a "Resume?" confirmation on the next load instead.

## v0.27.2 - 2026-08-08

- Added an atomic `gx tickets add <epic>` command (filesystem-locked ID allocation, supports siblings, lettered children, and nested numbering past a lettered parent) and required a `--slug` flag so split-ticket stubs land with their real filename instead of a placeholder.
- Added Slack/Telegram notifications when a ticket lands on `needs-info`, with a retry on failed sends and secrets redacted from the run log.
- Added `gx ensure-code-review` support for a bare epic name, with live shell completion.
- Queue tab: preview panel now focuses on click (enabling scroll/search there), execution tickets stay synced to a live RunScope, replace-queue (`r`) is scoped per-epic with a confirmation modal and now clears done entries too, and ticket rows reserve a fixed-width fold-glyph column.
- Search now matches tickets inside collapsed epics; log-view search input no longer loses focus to the `t` key chord.
- Fixed a deadlock in `fullyDone` when a ticket's split descendants (not just direct siblings) were still pending.
- Fixed split-sibling blocking exclusion to scope correctly to inherited blockers.
- Fixed commitless tickets (research/grilling/code-review, which now default to commitless) not stamping elapsed/context metrics.
- Excluded dot-prefixed directories from ticket loading.
- Made the `gx-to-tickets` skill model-invocable.

## v0.27.1 - 2026-08-08

- Added a `gx merge <branch>` command (deterministic ff-only merge core) and a `gx-merge` skill that wraps it with rebase, conflict resolution, a review pause, and checks before retrying the merge; `gx cleanup`'s merge step now delegates to it instead of duplicating the logic.
- Fixed fast-forward detection to decide ancestry via `git merge-base --is-ancestor` instead of matching git's (locale-dependent) stderr text.
- Fixed stale e2e test fixtures broken by recent refactors (ticket frontmatter, renamed queue key, epic-scoped tab labels).

## v0.27.0 - 2026-08-08

- Added a `gx cleanup` skill/command that scans worktrees and epics for housekeeping issues (stray branches, stale worktrees, missing code-review tickets) and can execute safe fast-forward-only merges and other fixes.
- Added `gx notify`/`gx config test-notifications` commands to send/test notifications directly, and `gx tickets ensure-code-review` to guarantee an epic has a code-review ticket.
- Added Slack notification support alongside the existing Telegram integration, including in-app toasts for epic-complete and iteration-paused events, both durably logged to the run log.
- Added a `?` help modal to the Queue and Tickets tabs.
- Added Queue tab preview-focus toggle and vim-style navigation (`G`/`gg` to jump to list start/end, `b` for preview bottom).
- Added reattach detection for recoverable sessions, gated behind a Detached+Live confirmation instead of auto-navigating.
- Renamed the "implement" queue actions to "Replace queue"/"Add to queue" to better match their behavior.
- Statusline now shows Claude's 5h and weekly rate-limit reset times, and uses a dot separator instead of a vertical bar.
- Commit-info popup now shows the full commit body, wrapped to fill the screen width.
- Manual and self-triggered reloads now preserve scroll position and expand/collapse state instead of resetting them.
- Queue tab now shows attachment status with an "(attached)" label and banner, and full-eligible Queue starts use a dynamic (rescan-on-disk) scope instead of a frozen ticket list.
- Fixed the scratch-merge conflict check being top-level-only, which falsely flagged colliding epic directories even when their ticket files didn't actually collide; it's now recursive and all-or-nothing.
- Fixed a duplicate-launch race (`agent_name_taken`) when a mid-flight ticket split's parent ticket was written to after its children were already claimed.
- Fixed notify partial-send failures being reported twice.
- Fixed the reattach-scan notification not closing when its session resumes.
- Fixed Telegram test-notification bodies not escaping periods for MarkdownV2 compatibility.

## v0.26.0 - 2026-08-07

- Added ticket parent/child hierarchy: a collapsible tree in both the Tickets and Queue tabs, replacing the old `split`/`split_from` fields with `parent`/`children` (legacy keys still parsed) and walking `Parent` instead of `SplitFrom` for run-scope traversal.
- Added a `gx-code-review` skill that runs parallel review subagents against an epic's diff and triages findings into tickets, plus a settings UI for configuring which implement/code-review skill each epic uses.
- Added Claude history browsing tools: `gx claude history browse` (projects/conversations pages), `ctrl+f` grep search over transcripts with copy-to-clipboard, and per-conversation export/resume/yank actions.
- Made the `gx-to-tickets` and `gx-investigate` skills model-invocable so they can be triggered from within code-review agents.
- Added a generic collapsible outline tree component (`ui/tree`), reused from the file tree's list/search/key wiring.
- Ported `gx claude statusline render`/`--install` commands.
- Added scheduler-scan logging to ralph-loop's run-log.jsonl, recording each `claimNext` pass and its ticket dispositions.
- Added `gx skills install --force-all` to force-reinstall every skill.
- Folded ticket-row elapsed/token metrics onto the title line instead of a separate second line.
- Changed `WorktreeDir` to default to `<Root>/.worktrees` for standard (non-bare) clones instead of `Root` itself.
- Fixed the Queue tab's agent picker to render as a centered overlay instead of replacing the whole screen.
- Fixed the commit-info popup to have a border matching other panels, with an `i` binding to open it from the Log tab's commit list.
- Fixed `/compact` verification to cross-check the confirmation count before trusting an immediate success.
- Fixed Queue replace to exclude already-done tickets from the selection.
- Fixed expanded done epics re-collapsing after auto-refresh.
- Fixed `recoverSmartZoneBreach`'s double-fallthrough logic and deduped worktree exclude-file handling between `worktree.go` and `doctor.go`.
- Fixed ralph-loop's done-ticket verification to scope to the current run instead of the entire epic, and added e2e tests covering mid-run ticket splits for regular and code-review tickets.
- Fixed grilling/prototype tickets to be treated as commitless by type, skipping the needs-attention flag.
- Smoothed the ticket-progress spinner by draining before repeating, removing a visible jump.

## v0.25.2 - 2026-08-06

- Added a `g n` notification history modal: browse captured shell-notification events, filter with `/`-search, and export the visible entries to `~/.cache/gx/{timestamp}-{repo}-{worktree}.md`.
- Redesigned the Queue panel header: the title now always encodes run state (not-started/running/paused/completed) with a matching spinner glyph, replacing the old fixed "Queue" label and always-present banner row.
- Added click-to-focus for the Tickets preview and Log detail panes, so clicking inside either pane focuses it and routes wheel scroll there instead of the sidebar/list.
- Added edit-file chords (`e e`/`e s`/`e v`/`e t`) to the Queue tab, matching the Tickets tab.
- Refreshed the ticket status icon set to the FA outline family and replaced the ticket-progress spinner with a shared circle-slice pie-fill glyph.
- Config, cache, and skill-manifest paths now resolve directly to `~/.config/gx`/`~/.cache/gx` instead of going through `os.UserConfigDir()` (which differs on macOS/XDG), with a one-time migration of existing state and a startup warning if migration fails.
- Fixed the Queue header staying stuck on "idle" when the queue was globally paused, and extracted a shared run-state classifier.
- Fixed self-rearming ticks and window-resize updates being dropped while the `g n` notification-history modal was open, which had stalled Queue tab polling and left the modal stale after a resize.

## v0.25.1 - 2026-08-06

- Fixed `RunScope.Contains` to walk the `SplitFrom` chain, so a mid-run split's descendant tickets are recognized in scope without a fresh ralph-loop invocation.
- Added a once-per-process restart-recovery scan that surfaces recoverable epics as progress notifications on the Tickets tab's first activation.
- Fixed a `/compact` prompt-submission race where the finish-up prompt could land concatenated with a not-yet-submitted `/compact`.
- Fixed `confirmCompactSubmittedWithRetry` burning its retry budget by pacing on sleep instead of agent-status polling.
- Mirrored the checkbox prefix into live ticket rows and removed the unused epic-gutter marker code.

## v0.25.0 - 2026-08-05

- Decoupled the Tickets tab's checked state from the Queue tab's queue state, so checking tickets and queuing them are independent actions that stay in sync end-to-end.
- Added a `tc` chord to hide completed/done tickets on both the Tickets and Queue tabs.
- Added `ctrl+d`/`ctrl+u` half-page paging to the Tickets tab sidebar.
- Queue tab rows now follow dependency-wave order, and epic completion duration renders consistently on both tabs.
- Added epic `started_at`/`completed_at` timing and per-ticket `StartedAt` for live elapsed-time display.
- Moved the commit header into a toggleable popup instead of always showing inline.
- Fixed the Queue tab's `tc` chord swallowing the following key when it didn't match, and fixed a data-loss bug where an empty `CheckOrder` field was silently discarded as a corrupt/legacy file.
- Fixed a doubled indent prefix on live ticket rows.
- Preserved manual epic-collapse state across ticket reloads.
- ralph-loop now serializes git worktree add/remove across iterations to avoid races.
- Lowered the `gx-to-tickets` split threshold to 70K and added an estimated context window to the quiz step.

## v0.24.4 - 2026-08-05

- Added Telegram notifications for ralph-loop iteration and epic-completion events, wired to real ticket counts and elapsed-time metrics.
- Redesigned the Queue tab: scrollbars, search, mouse-wheel scroll, row-click selection, direct-replace on `i`, and single-ticket cascade delete.
- Added mouse click support and width capping to confirmation dialogs across tabs.
- Improved compact-recovery polling and added a shared ticket preview pane plus explore/implement split policy.
- Ticket lists now auto-refresh on status change and split; tickets track multiple agent sessions via a new `session_ids` frontmatter field.
- Fixed the Queue tab scrollbar rendering past the panel width and a nil-map panic in the queue view before load.
- Fixed a blocker-family bug where bare-number blockers wrongly matched split siblings.

## v0.24.3 - 2026-08-04

- Added `gx skills install`/`uninstall`, embedding gx's canonical skill bundle (including new `gx-to-tickets`, `gx-tdd`, `gx-implement`, and `gx-resolving-merge-conflicts` skills) and installing managed copies into Claude's and Codex's skill roots.
- Added `gx skills install --dev`, symlinking a checkout's skill files into both agents' discovery roots so source edits show up immediately.
- Added `gx agent context-window`, a provider-neutral command that reports the active Claude or Codex session's current context occupancy.
- Ralph loop now defaults to the `gx-implement`/`gx-resolving-merge-conflicts` skills instead of `/implement`, with a raised default smart-zone ceiling.
- Fixed iteration worktrees being nested inside their epic's own worktree, which could make git operations see live iterations as foreign content.
- Improved ralph-loop durability: context exhaustion, quota polling/backfill, launch preflight, reattach guardrails, and post-claim launch-failure recovery, with new Claude/Codex recovery end-to-end tests.

## v0.24.1 - 2026-08-04

- Added a durable execution queue for selecting tickets or epics, automatically including blockers and split children, and running scoped work across multiple epics concurrently while preserving progress across restarts.
- Added queue pause/resume controls, dependency-aware execution waves, live progress and context metrics, completion summaries, and recovery when returning to the Tickets or Queue tabs.
- Execution queue concurrency is now configurable with `execution-queue.max-concurrent-tickets-per-epic` and `execution-queue.max-concurrent-epics`.
- Tickets now use typed YAML frontmatter with validation and atomic sparse updates through the new `gx tickets validate`, `gx tickets set`, and `gx tickets schema` commands; legacy bold-line parsing has been retired.
- Ticket rows and previews now show live or landed elapsed time, context-window usage, compaction counts, and cherry-pick landing status.
- Added a Claude/Codex agent picker when launching ticket execution, and improved Codex session attribution so live and landed metrics are recorded correctly.
- Ralph loop now records elapsed and context metrics in ticket frontmatter and commit trailers, scopes worktrees and live state per epic, and supports running selected ticket subsets.
- Fixed slow `/compact` operations being interrupted or repeatedly submitted while retaining safe nudging for genuinely stalled prompts.
- Fixed isolated iteration failures aborting the entire run, transient commits-ahead errors stranding completed work, externally landed tickets being misclassified, and failure reasons disappearing from ticket files.
- Fixed concurrent epic state collisions, stale queue state leaking across worktrees, running-epic state being lost after tab switches, and broken live-row metrics after a rebase.
- Added `gopkg.in/yaml.v3` v3.0.1.

## v0.24.0 - 2026-08-02

- Added ralph-loop integration into the Tickets tab: live progress and phase highlighting for running tickets, pause/resume controls with confirm modals, an epic-completion banner, and a quit warning while a loop is running — replacing the standalone `gx ralph-loop` command.
- Ralph loop now scopes iteration branches and ticket trailers per epic, auto-recovers smart-zone breaches and unlanded commits on orphaned claims instead of blocking, and surfaces run errors in the TUI.
- Tickets now sort by plan order instead of rendered-status group, preserve zero-padding and letter suffixes in display numbers, detect superseded status, and support a lettered `Blocked-by` token naming one split sibling.
- Fixed a resume/wait race in ralph-loop, debounced finish detection to avoid orphaning late commits, and improved reconciliation of done tickets across rebased commits.

## v0.23.3 - 2026-08-01

- Ralph loop startup recovery now finishes interrupted cleanup for completed tickets, including removing leftover iteration tabs, worktrees, and branches.
- Ralph loop now marks completed tickets as `needs-attention` when their commits are missing from the feature branch and cannot be recovered, records the reason, and exits cleanly.
- Tickets now recognize annotated statuses such as `resolved (dup of #12)` and use an even 50:50 sidebar/preview split in vertical layouts.

## v0.23.2 - 2026-08-01

- Added `gx ralph-loop` to execute `.scratch` epic tickets with Claude or Codex, including dependency-aware scheduling, isolated iteration worktrees, configurable parallelism, automatic cherry-picking, and agent-assisted conflict resolution.
- Ralph loop now guards agent context usage, pauses and resumes safely, recovers from Claude rate limits and Codex quota exhaustion, and marks stalled or zero-commit Codex work as needing attention.
- Added crash and startup recovery that reattaches live iterations, reopens abandoned tickets, verifies completed work remains on the feature branch, and restores recoverable missing commits.
- Added `gx ralph-loop report` and append-only lifecycle logs with task order, concurrency, duration, context usage, and Claude cost; Codex runs provide equivalent usage reporting without cost.
- Fresh iteration worktrees now install npm, pnpm, Yarn, Poetry, or uv dependencies before launching agents.
- Tickets now support suffixed numbers such as `10a` and a vertical split layout.
- Fixed Ralph loop worktree and tab topology, `.scratch` path resolution, and smart-zone Ctrl-C interruption.

## v0.23.1 - 2026-07-30

- Status: fixed the filetree panel title overflowing horizontally when the branch name was long, and dropped the "vs {base-ref}" suffix from the title.

## v0.23.0 - 2026-07-23

- Added a Tickets tab (`gx tickets` / `tk`) for browsing `.scratch/` epics and tickets, with status grouping, counts, ticket numbers, blocker indicators, and resilient metadata parsing.
- Tickets: added Markdown previews rendered with Glamour, preview focus/scrolling, in-preview search highlighting, collapse/expand navigation, manual refresh, and edit shortcuts.
- Tickets: added `--all` cross-worktree aggregation with worktree labels.
- Updated dependencies, including Glamour, Go 1.25.8, Lipgloss 2.0.4, and `x/sys` 0.45.0.

## v0.22.3 - 2026-07-21

- Terminal: herdr splits/tabs now use the documented `pane split`/`pane run` flow instead of `agent start`, fixing launches that relied on undocumented behavior.

## v0.22.2 - 2026-07-21

- PRs tab: Open PRs are now split into Actionable and Non-actionable sections, each with a count and empty state, so PRs needing your attention stand out.
- PRs tab: Open and Closed PR sections now scroll together as a single unified viewport with a scrollbar, instead of the Closed section always rendering in full below.

## v0.22.1 - 2026-07-21

- Added a PR comments popup: press `c` on any open PR to view issue comments and reviews with timestamps.
- Closed PRs are now selectable and navigable in the same list as open PRs.
- Added facet status text labels (CI, approval, mergeable states now show "passing"/"failing"/"checking", etc.).
- In `--all` mode, repo name is now shown before the PR number for clarity.
- Improved performance: open and closed PRs now fetch concurrently, and `--all` mode uses a single GraphQL query instead of per-repo calls.
- Fixed scroll behavior when navigating from the open to the closed PRs section.

## v0.22.0 - 2026-07-21

- Added a PRs tab: shows your outgoing open PRs with CI/approval/mergeable/comment-count facets, an actionable-first sort, and a recently-closed section (last 2 weeks). Supports manual refresh (R / m-r), auto-refresh on tab switch, and an `--all` flag / `a` key to scope across every repo instead of just the current one.
- Fixed a flaky `TestStageE2E_PushActionWithConfirm` test.

## v0.21.2 - 2026-07-20

- Fixed a herdr split/commit bug where a leftover pane from a prior launch (e.g. a failed `git commit` kept open by `gx run`) collided with the next launch's fixed agent name, causing `agent name gx is already used` errors. Each herdr agent launch now gets a unique name.

## v0.21.1 - 2026-07-20

- Diff view: added a scrollbar indicator (status, stage, and commit views) when the diff exceeds the visible area.
- Fixed a filetree scrollbar rendering bug.

## v0.21.0 - 2026-07-19

- Terminal: added support for herdr — split/tab launching (hsplit, vsplit, tab) and worktree session workspace focus/create.

## v0.20.2 - 2026-07-18

- Filetree: added a scrollbar indicator when content exceeds the visible area.
- Panel: removed the spacing between the header and contents for a tighter layout.
- Status: moved the branch summary into the panel title and the worktree line to the top of the filetree.
- Fixed filetree scroll-clamp/render height mismatches that caused the selected row to scroll out of the visible area without a highlight.

## v0.20.1 - 2026-07-17

- Fixed key handling so a page's pending chord takes priority over the shell chord.

## v0.20.0 - 2026-07-18

- Persistent layout panels (status, log, commit, stashlist, worktrees) now render without borders —
  background/header shading replaces frame glyphs, with borders kept only for modals/popups.

## v0.19.12 - 2026-07-15

- Align log and commit views commit rendering

## v0.19.11 - 2026-07-15

- Log: commit rows now render across two lines — subject (with graph and push/pull state) on top, hash/date/author/decoration badges indented below. Decoration badges are back as condensed boxed pills. Selection and flash highlighting span both lines.

## v0.19.10 - 2026-07-11

- Commit view and log: decoration badges (branch/tag) now render as plain colored text instead of a dark-background pill, joined to the subject by a delicate " · " separator. This avoids the subject shifting column depending on whether a row has decorations.
- Log: the working-tree pseudo-row now always reads "working tree: <detail>" instead of relying on fixed-width padding that only lined up in wide panels.

## v0.19.9 - 2026-07-11

- Commit view: the header now shows branch/tag decorations next to the subject/author line, styled like the log view's badges (dark background, colored text). Decorations wrap onto extra header lines when they don't fit.
- Log: rows in narrow panels now render in a condensed style — relative dates drop the " ago" suffix (e.g. "2h" instead of "2h ago"), the gap before decoration badges narrows to one space, and multiple decorations merge into a single badge group with one shared background and per-decoration text colors.

## v0.19.8 - 2026-07-11

- Status: directories in the file tree can now be discarded directly — discarding a directory undoes tracked changes and deletes untracked files for everything inside it.

## v0.19.7 - 2026-06-29

- Bump: fixed version bump failing when a non-semver tag exists between HEAD and the last version tag.
- AI keys: renamed yank-for-AI binding `ya` → `ay`, and ask-AI binding `cm` → `ai`.
- Takeover apps (editor, comment editor, lazygit log): success no longer shows a stale "opening…/closed" toast — the screen refresh on return is feedback enough. Git commit still reports via a "committed" success notification.

## v0.19.6 - 2026-06-17

- Log and status tabs now show the current worktree name in the top-right of the panel frame (next to the ref), prefixed with a worktree icon when nerd fonts are enabled. The log tab's left title is now simply "Log".

## v0.19.5 - 2027-06-16

- Running `gx` with no args from a bare repo root (the `.bare`-trick layout, before `cd`-ing into a worktree) now opens the worktree UI instead of erroring with "must be run from a regular repo or linked worktree".

## v0.19.4 - 2026-06-10

- Pull/push: don't show notification if aborted
- Push: allow aborting

## v0.19.3 - 2026-06-09

- Help: the help page (`?`) got a substantial overhaul — bindings now render across multiple columns to fit more on screen, with a scrollbar when the content overflows. Added filtering: start typing to filter the visible bindings by key or description. Chord bindings are displayed more cleanly, and duplicate/merged key bindings are consolidated.

## v0.19.2 - 2026-06-08

- Log: fixed amend (`A`) stalling when triggered with the commit detail panel focused — the modal got stuck after creating the fixup commit and never ran the autosquash rebase. The log now keeps forwarding the detail panel's async modal messages, so the amend completes.
- Splits: split terminology now matches vim. "Horizontal split" / `es` opens a **stacked** (top/bottom) pane like vim `:split`; "vertical split" / `ev` opens a **side-by-side** pane like vim `:vsplit`. This swaps the behavior of the `es`/`ev` edit-in-split chords and the worktree terminal menu's `h`/`v` actions; `gx term --right`/`--below` are unchanged (they were already named by visual outcome).

## v0.19.1 - 2026-06-08

- Commit/Log/Stash: inline image diffs now render in the commit detail view too, so image changes are shown directly (via the kitty graphics protocol) when viewing a commit in the log and stash tabs, not just in the status diff panel.

## v0.19.0 - 2026-06-08

- Status: added inline image diffs — image files in the diff panel are now rendered directly via the kitty graphics protocol on supported terminals, instead of a binary-file summary. Toggle with the new `image-diffs` config option (enabled by default).

## v0.18.2 - 2026-06-06

- Prevent tab switching when a modal is open

## v0.18.1 - 2026-06-06

- Internal: normalized log and stash tabs onto a shared internal shape — each tab now has an unexported `listPanel` sub-model (row rendering, list navigation, `splitview.ListPanel`) separate from the page orchestrator. Both tabs expose `NewModel` as the sole public constructor.

## v0.18.0 - 2026-06-04

- Stash: added a **Stash tab** (the fourth tab, reachable with `4`, `g S`, or `,` / `.`) that lists the repo's stashes in a split view — the stash list on one side and the selected stash's diff on the other. Apply (`a`), pop (`p`), drop (`d`), or create a new stash (`s`) directly from the list; `enter` / `l` focuses the diff panel, and `t o` toggles the split orientation (which also auto-stacks on narrow terminals).
- CLI: added `gx stash` to open the stash UI directly.
- Log: the log tab now renders in the same shared split view (commit list + commit detail), with a pseudo worktree-status row pinned at the top so uncommitted changes are visible alongside history.
- UI: switching tabs no longer clears the screen or flickers. Cached tabs reload only when the repo actually changed since they were last loaded (epoch-based invalidation), instead of re-shelling git on every activation; mutating ops (commit, stash, push, …) signal the change so other tabs refresh on their next visit. Manual refresh (`R`) is unchanged.
- Log: fixed commit-detail focus routing for `h` / `l`, split-panel focus handling, and collapsed-commit frame dimming; realigned the pseudo status line and log columns.

## v0.17.7 - 2026-06-03

- CLI: `gx init` and `gx edit-config` are replaced by a `gx config` subcommand group — `gx config edit` opens the config in `$EDITOR` (creating it if missing), `gx config show` prints the effective merged config as JSON, and `gx config defaults` prints the built-in defaults as JSON.
- Config: fixed log config merging — `log.important-refs` and `log.hide-refs` from the user config now merge correctly with defaults instead of replacing the entire log section.
- Fix: relative timestamps now include the year for dates older than one year.

## v0.17.6 - 2026-06-02

- Status: added `Sa` / `Ss` stash shortcuts. `Sa` stashes all tracked changes (staged + unstaged); `Ss` stashes only staged changes, leaving unstaged modifications in place. Both prompt for an optional stash name before running.

## v0.17.5 - 2026-06-02

- CLI: added `gx term` to launch a command (or `$SHELL`) into a tmux/kitty split, tab, or in place. Directions are named by visual outcome (`--right`/`--below` default/`--tab`/`--here`) so the same flag lays out identically on tmux and kitty; `--cwd` sets the working directory. On a plain terminal (or kitty without remote control) it runs in place, so the same invocation works everywhere — handy for opening things from neovim into a split.
- Splits/tabs: fixed the kitty split direction — side-by-side and stacked splits were swapped relative to tmux, so they now produce matching layouts on both terminals (affects the worktree terminal menu and `gx term`).

## v0.17.4 - 2026-06-02

- Log: added `gx log -f/--file <path>` to open the log pre-filtered to a file (path is taken relative to your current directory). Follows renames, so pre-rename history is included.
- Log: file-filtered logs now follow renames everywhere — both `gx log -f` and the status `gh` mapping show a file's history from before it was renamed.
- CLI: shell completion is now available via `gx completion <bash|zsh|fish|powershell>`.
- Splits/tabs: commands run in a split or tab (commit, rebase, editing a file) now keep their pane open when they fail, showing the exit code, the command that ran, and a `press Enter to close…` prompt — so you can read the error instead of the pane vanishing. Successful commands close immediately as before.

## v0.17.3 - 2026-05-31

- Log: improve columns

## v0.17.2 - 2026-05-31

- Worktrees: kitty session names now use full repo and worktree names, with optional exact aliases for long names.

## v0.17.1 - 2026-05-31

- Status: fix indentation issue

## v0.17.0 - 2026-05-30

- Search box now renders inline inside the diff view and filetree (no longer a floating overlay)
- Search: pressing `/` in results mode reopens the search box with the current query pre-filled
- Status: confirming a search syncs the query and highlights to the inactive pane, so both staged and unstaged sections show counters after confirm
- Filetree: fix search jump bug

## v0.16.2 - 2026-05-27

- Commit: fix diff scrolling — `j`/`k` now scroll through long hunks before jumping to the next/previous one
- Commit + Status: scroll one extra line past the hunk boundary before jumping, so the end of a hunk is visible before moving on
- Commit: show scroll percentage in the diff panel title
- Commit + Status: search counter (`⌕ N/M`) now appears in the commit diff title when searching

## v0.16.1 - 2026-05-26

- All views: add `g p` binding to open the GitHub PR for the current context in the browser
- Commit + Status: add `e`-prefix chords for editor split variants (`ee`, `es`, `ev`, `et`)
- Commit: add `[`/`]` bindings to decrease/increase diff context lines
- Commit: show diff context count on the frame instead of as a notification
- Worktrees: fix delete progress mode — wait for exit before quitting
- Tabs: remove extra padding

## v0.16.0 - 2026-05-25

- Log + Commit: add `yh`, `ys`, `ym` to yank commit hash, subject, and message
- Log: show worktree root in panel title
- Log: `q`/`esc` from a worktree's log view returns to the worktrees list
- Log: update ref badge colors
- Massive navigation refactor

## v0.15.7 - 2026-05-19

- Worktrees: add bulk-delete with multi-select and progress modal
- Push: fix PR URL detection
- Push: clean state on startup

## v0.15.6 - 2026-05-19

- Log: add `important-refs` config to highlight specific refs with custom colors and control their sort order
- Log: add `hide-refs` config to hide specific refs by regex pattern

## v0.15.5 - 2026-05-19

- Log: move the status icon next to the commit subject

## v0.15.4 - 2026-05-19

- Log: color commits based on their status
- Log: add filtering by file path and line range
- Log: interactive rebase window no longer closes automatically after rebase completes
- Pull: confirm before stashing when there are uncommitted changes
- Worktrees: use the shared pull UI for the pull command
- Status: change fullscreen key mapping back to `f`
- Change reword key mapping from `cr` to `rw`
- Consolidate keybinding and help management across all UI modules
- Fix chord hints display issue

## v0.15.3 - 2026-05-17

- Log: add `ri` keybinding to launch `git rebase -i` from the selected commit; if there are unstaged changes, a modal confirms stashing first; after the rebase completes, a second modal confirms popping the stash
- Fix log view not reloading on focus (missing `ReportFocus = true`); as a side-effect, `FocusMsg` now works in log, enabling the stash-pop prompt after an interactive rebase in a terminal split
- Extract `ui.NewMainView` shared helper that sets `AltScreen`, `MouseMode`, and `ReportFocus` — used by all top-level page views (log, status, commit, worktrees) to prevent flags from being missed
- Consolidate all view-specific Settings structs into a single `ui.Settings` struct
- Fix double force-push confirmation in `gx push`
- `make install` now embeds the version string in the binary via `-ldflags`
- Parallelize git and UI tests with `t.Parallel()`

- Fix commit view header scrolling broken when expanded body fills the viewport

## v0.15.2 - 2026-05-16

- Commit view: top panel now sizes to fit its content, capped at 50% of screen height; `(b to expand)` hint only appears when a commit body actually exists
- Bump flow: remove the redundant "Push to origin?" confirmation inside the bump modal — the push modal's own confirmation is used instead; push confirm prompt now highlights the branch name in orange and remote in teal, and shows a different message when a tag will also be pushed
- Status view: remove stage/unstage notifications

## v0.15.1 - 2026-05-16

- Fix bump push flow not pushing the tag — the push modal now runs `git push <remote> <tag>` as an additional step after a successful branch push

## v0.15.0 - 2026-05-16

- Add `B` keybinding in `gx status` and `gx log` to bump the version — shows a picker (patch/minor/major), creates an annotated tag, then optionally triggers the push flow
- Add `R` keybinding in `gx log` for refresh (previously only available via `m r` chord); remove the `m r` alias
- Add refresh notifications: synchronous views (status, commit) show "refreshed"; background views (worktrees, log) show a spinner while loading then "refreshed" on completion
- Change `ya` keybinding title and output format to "yank for AI agent" — wraps the diff in a `\`\`\`diff`code block matching the`cm` comment format
- Notification system: migrate all views to a shared `ui/notify` overlay model with Info/Success/Warning/Error/Progress kinds

## v0.14.6

- Add `p`/`P` keybindings in `gx log` to pull and push the current branch (same flow as `gx status`, including credential prompting, stash/pop for dirty worktrees, and divergence handling)
- Add `ctrl+d`/`ctrl+u` vim-style co-scroll in `gx commit`, `gx status`, and `gx log`
- Wire mouse scroll in `gx commit`, `gx status`, and `gx log`
- Add `cr` chord in reword view to open `$EDITOR` for editing the commit message
- Flash and re-focus the log entry after returning from amend or reword
- Fix wide-character rendering causing a CPU spike or skipped characters (bubbletea v2.0.6 upstream fix)

## v0.14.5

- Add `cm` keybinding in `gx status` and `gx commit` to open `$EDITOR` and write a comment on the currently selected diff hunk
- Fix help modal scroll — scrolling past the last visible line no longer gets stuck
- Add `A` keybinding in log and commit views to amend a specific commit with currently staged changes

## v0.14.4

- Make the panel frame color darker

## v0.14.3

- Introduce a `keybindings.Manager` to centralize key binding definitions, chord dispatch, and help-text generation across `gx status`, filetree, and diff area — replacing scattered per-component key structs and manual chord tracking
- Extract keybinding definitions for filetree and diffarea into dedicated `model_keys.go` files; generate help content from binding metadata instead of hand-maintained lists
- Fix `q` in `gx status` not quitting — `bindingQuit` was registered in the keybindings manager but had no dispatch case

## v0.14.2

- Align filetree left/right behavior across `gx status` and `gx commit`: `h/left` now collapses expanded folders first (then moves to parent), `h/left` on files moves to parent folder, and `l/right` on expanded folders moves to first child
- Remove status-specific filetree key interception so status delegates folder/file navigation to `ui/filetree` consistently
- Refresh `gx log` when the log page is activated via app navigation and when terminal focus returns, so new on-disk commits appear without manual reload

## v0.14.1

- Refactor diff interaction ownership so `gx status` and `gx commit` route navigation/search/yank/viewport behavior through `ui/diffview.Model` methods instead of package-level helper wiring
- Extract a dedicated `ui/status/diffarea` model to clarify staged/unstaged orchestration boundaries and reduce status-page coupling
- Rename diff state internals from buffer-oriented naming to `DiffData` and prune legacy status alias/host glue files
- Reduce `ui/diffview` exported helper surface by making internal navigation/search/runtime helpers private once call sites were migrated

## v0.14.0

- Redesign `gx status` with a focused-section layout: one expanded diff section plus always-visible collapsed strips for `Unstaged` and `Staged`
- Simplify status navigation and focus behavior: `h/l` now moves between filetree and diff, `Tab` switches diff sections, and section choice stays stable across reloads and file changes
- Improve status visual identity and focus clarity: filetree uses blue focus styling, diff sections keep stable unstaged/staged colors, active pane titles are bold, and filetree row focus is more explicit
- Keep stage/unstage context in place by removing auto-jumps when a section becomes empty, while keeping destination flash feedback
- Show selected file paths directly in the expanded diff section title (`Unstaged: …` / `Staged: …`), including renamed-file format (`old -> new`)
- Fix footer composition with app tabs so right-side hints remain readable: preserve the hint tail (context/mode/help), handle padded footer lines correctly, and use Unicode ellipsis (`…`) for truncation
- Update `gx log` commit highlighting so diverged local-only commits are styled distinctly instead of sharing normal local-only green

## v0.13.6

- Complete the status nested-model cleanup: focused-child key routing, per-pane search ownership, and removal of legacy status search-scope adapters
- Replace filetree sync bridge code with explicit status/filetree reconciliation helpers and cleaner state ownership
- Simplify status/filetree integration by caching filetree rows alongside status entries and removing the status-to-filetree conversion helper
- Prune dead status/diffview/filetree API surface used only during migration

## v0.13.5

- Fix status diff `Tab` cycle order to `sidebar -> unstaged -> staged -> sidebar`
- Preserve status unified diff colorization state while navigating hunks, preventing temporary raw gutter padding from reappearing

## v0.13.4

- Log view now reloads commits on open and supports `R` to reload manually
- Fix commit sidebar min width (25 instead of 45) so short file lists don't waste space

## v0.13.3

- Add left padding to unified diff while async delta colorization is pending, reducing flicker when switching files
- Fix syntax highlighting disappearing after staging a hunk
- Fix unified diff not reflowing to the new width when toggling fullscreen in the status view

## v0.13.2

- Normalize keymappings (partially, there's still work to do)
- Show chort keys overlay (like neovim's whichkey)
- Code cleanup

## v0.13.1

- Normalize commit message newlines

## v0.13.0

- Changed `gx` startup to open the status view by default (`gx worktrees` / `gx wt` still opens the worktree UI)
- Added a focused commit-view header with scrollable metadata, commit-body yanking, and cleaner subject/author rendering
- Added log/commit navigation refinements, including tag-jump chords in `gx log`, commit selection restoration when backing out of commit view, and tab-aware log history
- Kept the shared diff-explorer extraction moving forward so commit and status views continue to reuse the same rendering/navigation core

## v0.12.11

- Added a real `gx show [hash-or-ref]` entrypoint that opens a new commit view with commit metadata, ref badges, and body collapse/expand
- Added commit-ref plumbing in the app shell so commit routes resolve directly instead of using a placeholder page
- Continued extracting the shared diff-explorer core out of `gx status`, with host-style helpers and selection adapters to prepare for the future commit diff explorer

## v0.12.10

- Added app-level tab navigation across `gx wt`, `gx log`, and `gx status`, including persistent tab state, `gw` / `gl` / `gs` routing, and proper push/replace back-stack behavior for drill-down screens
- Added a new `gx log` view with commit history, ref badges, pseudo-row navigation into working-tree status, inline search with persistent highlights plus `n` / `N` result jumping, and support for `gx log <ref>` rooted at an explicit commitish
- Unified selected-row highlighting across log and worktrees with a neutral surface background that preserves existing foreground colors and search/status styling

## v0.12.9

- Refined `gx status` unified diff rendering so changed rows no longer show literal `+` / `-` markers, making the interactive unified view read closer to the side-by-side mode while keeping hunk/line staging behavior intact
- Extended added and removed row backgrounds to the full diff pane width for a cleaner, easier-to-scan unified diff

## v0.12.8

- `gx wt` text-input overlays now accept pasted text again for flows like new worktree, rename, clone, search, and credential prompts
- Added `name-aliases` config for kitty session naming so exact repo and worktree names can be replaced before the usual dash-segment compression runs

## v0.12.7

- Fixed release and local linker version stamping after the Go module path change so `gx version` now reports the injected tag/build version instead of falling back to Go's VCS build info and showing unexpected `+dirty` suffixes

## v0.12.6

- `gx status` now sizes the `Commits` pane from its rendered content instead of using a fixed split, while keeping both the status list and branch-commit history visible within min/max height bounds
- Fixed kitty session naming for `.bare`-style repos so new sessions use the outer repo directory name instead of generating `bre-...` prefixes from `.bare`

## v0.12.5

- `gx wt` now has a unified "open in terminal" menu: `o` opens the selected worktree and `N` creates a new worktree and opens it immediately; the menu offers session, hsplit, vsplit, and tab actions for tmux and kitty remote control, and shows a clear message when kitty remote control is unavailable
- `gx wt` and `gx status` output/lazygit chords now use a `g` prefix: `gg` jumps to top, `go` shows command output, and `gl` opens the lazygit log; this frees `o` for the new worktree open flow
- Kitty session names now use a vowel-stripped `repo-worktree` form for brevity, and session files are auto-created as `~/.local/share/kitty/sessions/<name>.kitty-session`
- `gx status` now shows a read-only `Commits` frame under the status tree with the branch history since the remote mainline (`origin/<default>`, `origin/main`, or `origin/master`); commits show wrapped subjects plus relative time and short hash, and are color-coded for shared, local-only, and remote-only/diverged commits

## v0.12.4

- `gx wt` and `gx status` search now appears as a framed bottom-center overlay instead of replacing the footer line; match count (`2/5`) and `no matches` appear on the right side of the modal border
- `gx wt` text-input overlays (rename, clone, new, search) are now wider (50 columns, capped at 80% of window width)
- Added `input-modal-bottom` config option to control the vertical position of text-input overlays: accepts an integer (fixed lines from bottom), a percentage string like `"20%"`, or `"center"`; `gx init` now writes `$schema` pointing to the published JSON schema
- Added `docs/config-schema.json` — reference it with `"$schema": "https://raw.githubusercontent.com/elentok/gx/main/docs/config-schema.json"` for editor autocompletion

## v0.12.3

- `gx wt` now opens keyboard help in a centered overlay like `gx status`, and both `gx wt` and `gx status` footers now show a compact `? help` prompt instead of inline keymaps
- Restyled `gx wt` help to match the brighter `gx status` help colors

## v0.12.2

- `gx status` now compresses single-child directory chains in the sidebar, so paths like `keyboards/iris/keymaps/` render as a single directory row instead of three nested rows

## v0.12.1

- Added an optional path argument to `gx status` / `gx s`; relative and absolute file paths now preselect the matching file in the status sidebar without jumping into diff focus
- Changed the Go module path to `github.com/elentok/gx` so `go install github.com/elentok/gx@latest` works correctly

## v0.12.0

- Added a shared UI design-system foundation across `gx status`, `gx wt`, and CLI flows: common theme colors, semantic icons, shared frame/overlay primitives, and reusable feedback/key-hint helpers
- Standardized menus, confirms, keybinding hints, and status messaging so CLI and TUI interactions now feel much more consistent across screens
- Migrated `gx status` onto structured `bubbles/help` and `key.Binding` driven help rendering
- Tightened final polish across remaining surfaces, including shared modal hint language, cleaner search/footer hints, and a more consistent interactive `gx bump` picker
- Added design-system research/spec docs under `docs/design-system/` and an AI-facing usage guide in `.ai/design-system.md` to keep future UI work aligned with the shared system

## v0.11.7

- `gx status` diff view now identifies symlinks: shows the target in a summary line (`symlink -> target`, `symlink: old -> new`, `symlink (target) -> regular file`, etc.) and labels the section header with `[symlink]`, `[regular -> symlink]`, or `[symlink -> regular]`; sidebar uses a dedicated symlink icon
- `gx stashify` now prints styled blue badge labels with nerd font icons before each step; icons are gated on the `use-nerdfont-icons` config option

Debugging related:

- `gx status` now shows the detected terminal (tmux/kitty) in the status bar
  (for debugging).
- `gx doctor` now shows the values of terminal-detection related env variables
  (`TMUX`, `KITTY_WINDOW_ID`, and `KITTY_LISTEN_ON`).
- `gx doctor` supports the `--pause` flag to wait for Enter before exiting

## v0.11.6

- `gx status` now shows branch sync relative to the current branch's upstream ref instead of always comparing against the repo's default main remote branch
- Restored `g` as jump-to-top in `gx status` and `gx wt`, and moved output/log actions to chords: `oo` for command output and `ol` for lazygit log
- Added `ot` in `gx wt` to open a tmux session in the selected worktree directory

## v0.11.5

- Fixed Ubuntu CI failures in the PTY-backed Git runner by treating Linux `/dev/ptmx` `EIO` shutdown reads as benign EOF-style conditions

## v0.11.4

- `gx status` and `gx wt` now keep SSH/HTTPS credential prompts inside the TUI by detecting Git/SSH input requests and opening an in-app input modal instead of suspending to the terminal
- User-initiated TUI network actions now run through a PTY-backed Git runner so passphrases, usernames, and passwords can be submitted directly from the app
- Fixed the PTY credential flow so handled passphrase prompts are not rediscovered and resubmitted incorrectly, which could cause repeated SSH key prompts and failed authentication
- Fixed GitHub PR URL detection after PTY-backed pushes by stripping terminal escape sequences before scanning push output

## v0.11.3

- User-initiated Git network actions now run interactively so SSH key passphrase prompts can be answered in `gx push`, `gx status`, and `gx wt`
- Background Git commands still fail fast on credential prompts to avoid hanging the UI
- Added `o` to view the latest command output in `gx status` and `gx wt`; composite actions now include labeled output for every step, such as stash, pull/rebase/push, and stash pop
- Changed lazygit shortcuts to `g` in `gx status` and `gx wt`

## v0.11.2

- Added session-scoped diff context controls in `gx status` with `[` / `]`, clamped to a minimum of `-U1`
- Show the current diff context in the status footer and added help/docs for the new context controls

## v0.11.1

- `gx push` now asks for confirmation before checking remote divergence
- Push actions in `gx status` and `gx wt` now consistently confirm first, then run divergence checks
- Fixed side-by-side `delta` rendering so line-number colors match the configured theme instead of falling back to delta's default side-by-side colors
- Added `make test-docker-ubuntu` plus a helper script to run the test suite in a CI-like Ubuntu container with `git-delta` installed

## v0.11.0

- Added side-by-side diff render mode in `gx status` (`s`) with full interactive staging support across hunk, line, and visual selection flows
- Added side-by-side hunk gutter indicators and improved side-by-side rendering fidelity (adaptive width, fullscreen width recalculation, dimmed section separators)
- On very wide screens (`>140` cols), status pane now uses 17% width to prioritize diff space
- Hardened status E2E reliability on CI by disabling repo auto-gc in remote/clone test setups
- Side-by-side mode now explicitly requires `delta`; CI installs `delta` so side-by-side coverage runs there too
- Made `delta` rendering more consistent across environments by generating a temp config with the expected side-by-side hunk-header settings
- Reuse the generated temp `delta` config for the process lifetime instead of recreating it on every render

## v0.10.3

- Updated `gx status` docs and UX highlights, including clearer yank shortcuts (`yy` / `yl` / `ya` / `yf`)
- Added branch sync summary to the status pane header (synced/ahead/behind/diverged)
- Added mouse-wheel scrolling in status diff panes (unstaged/staged and fullscreen)
- Updated `e` in diff view to open `$EDITOR` at the selected hunk/line when supported by the editor

## v0.10.2

- Fixed intermittent CI/status lock contention by running read-only status probes with `git --no-optional-locks`
- Applied the lock-avoidance path to stage file listing and uncommitted-change collection

## v0.10.1

- Updated status yank mappings to a clearer set: `yy` (content), `yl` (location), `ya` (all context), and `yf` (filename)
- In `gx status` diff view, yank actions now respect focus granularity (hunk, line, or visual selection)

## v0.10.0

- Renamed the `gx stage` command to `gx status`
- Updated command routing, usage/help text, and tests to use `gx status`
- Updated docs and prompts to reflect the new command name

## v0.9.1

- Fixed diverged push force-push target in `gx stage`: force push now correctly uses the remote name (`origin`) instead of the upstream ref (`origin/<branch>`)

## v0.9.0

- Divergence detection: before pushing gx will detect if he branch has diverged and will offer the user to rebase, force push or abort
  (across `gx push`, `gx wt`, and `gx stage`)
- `gx stage` UX updates:
  - `.` / `,` jump to next/previous file from diff view
  - fullscreen diff now hides the status pane
  - `ol` opens `lazygit log`
  - `e` opens the currently selected file in `$EDITOR` from both status and diff views
- Improved stage patch robustness by falling back to line-range patch application when hunk apply reports a corrupt patch

## v0.8.0

- `gx stage`:
  - Added visual line-range mode (`v`) so you can select multi-line blocks and stage/unstage them with `space`
  - Added discard flows via `d` with mandatory confirmation prompts (status-file discard semantics, unstaged line/hunk/range discard, staged `d` as unstage)
  - Added stage yank mappings: `yc` for AI-friendly diff context and `yf` for filename-only yank
  - Improved test coverage with additional unit and E2E tests for visual mode, discard, and yank flows
  - Refactored internals by splitting the large monolithic model/view files into focused modules for update, key handling, navigation, runtime state, and rendering

## v0.7.2

- Expanded `gx stage` with action keys: pull (`p`), push (`P`), rebase (`b`), and amend (`A`) with confirmations
- Push in stage now matches worktrees behavior: detects GitHub PR URLs and asks whether to open them
- Added live, cancellable action output overlays in stage (`ctrl+c` cancels running git command)
- Improved stage navigation and UX: debounced status diff loading while scrolling, parent-folder focus on `h`, and additional regression/E2E coverage for push/pull/rebase flows
- Refactored shared UI/runtime pieces used by both stage and worktrees (URL opener, confirm/output modal primitives, cancellable command runner)

## v0.7.0

- Added a dedicated `gx stage` TUI for file, hunk, and line staging/unstaging with split unstaged/staged diff panes

## v0.6.1

- Fixed the yank files dialog so pressing `space` can toggle selected files off again
- Added regression coverage for the checklist space-toggle behavior

## v0.6.0

- Migrated the TUI stack to Bubble Tea v2, Bubbles v2, and Lip Gloss v2
- Replaced the old Bubble Tea v1 `teatest` dependency with a small repo-local v2 test harness

## v0.5.5

- Worktree Base column now refreshes after pulling the main branch via stash-pull

## v0.5.4

- Dirty column now uses colored styles: yellow for modified, cyan for untracked, magenta for both
- In portrait (stacked) layout, the table now sizes to fit its content rather than taking a fixed percentage of the screen height

## v0.5.3

- Confirm/error/logs/yank modals are now rendered as overlays, keeping the worktrees table and sidebar visible in the background
- Removed the Branch column from the worktrees table; when a worktree's branch name differs from its directory name, the branch is shown inline in the Worktree column as `(branch-name)`
- Fixed confirm dialog title being hardcoded as "gx push"

## v0.5.2

- Added `gx bump` command: creates an annotated version tag and optionally pushes; accepts `major`, `minor`, or `patch` as an optional argument, or shows an interactive picker with the resulting version for each option

## v0.5.1

- Main branch worktree always appears first in the list
- Main branch name and branch are rendered in orange to distinguish them at a glance
- With nerd font icons, the main worktree uses a home icon (`󰋜`) instead of the folder icon

## v0.5.0

- Added `gx stashify <cmd...>`: stashes uncommitted changes, runs the command, auto-pops on success, prompts to pop on failure
- Added `b` keybinding to rebase the selected worktree on main; confirms before rebasing; if dirty, offers to stash first
- Pull (`p`) on a dirty worktree now asks to stash first; cancelling shows "Pull aborted (dirty worktree)"
- Pulling the main branch now refreshes the Base column for all worktrees
- Sidebar now shows the latest commit (hash, subject, date, and relative date)

## v0.4.3

- Added `N` keybinding: create a new worktree and open a new tmux session (same name, cwd set to the worktree path), switching to it immediately
- Added `T` keybinding: create a new worktree and open a new tmux window
- Push (`P`) now shows a confirmation modal before executing
- Added `o` keybinding to view the output log of the last pull/push job
- Fixed `gx wt clone` to run `git fetch origin` and set up local branch upstreams after cloning

## v0.4.2

- Added `Base` column to the worktree table: `✓` if the branch is rebased on main, `✗` if it needs a rebase
- Added "Base" section to the sidebar showing the same rebase status for the selected worktree
- Fixed table scroll window rendering more rows than the table height, which could push the status bar off-screen

## v0.4.1

- Added vim-like search: press `/` to enter search mode, type to filter and highlight matching worktree names and branches, `ctrl+n` / `ctrl+p` to jump between matches, `enter` or `esc` to exit
- The Worktree column now takes the remaining space; Status column is fixed at ~20% width
- Fixed ANSI-styled cell content corrupting column alignment in the table — replaced `bubbles/table`'s internal renderer (which used `runewidth.Truncate`, not ANSI-aware) with a custom one using `charmbracelet/x/ansi.Truncate`

## v0.4.0

- Added `l` keybinding to open the selected worktree in lazygit (suspends the UI, restores it when lazygit exits)
- Consolidated worktree-related CLI commands under `gx wt`:
  - `gx wt list` — list worktree names
  - `gx wt abs-path <name>` — print absolute path of a worktree
  - `gx wt clone <url> [dir]` — clone using the `.bare` trick

## v0.3.2

- Added `gx list-worktrees` command that prints all worktree names, one per line
- Added `gx worktree-abs-path <name>` command that prints the absolute path of the named worktree
- When pushing a branch for the first time, the GitHub PR creation URL is detected and a modal asks whether to open it in the browser (defaults to Yes)
- Fixed `run` to capture stderr even on success (needed for parsing remote push output)

## v0.3.1

- Rebinded pull to `p` and push to `P`, freeing up the old `l` / `s` keys
- After yanking files (pressing `y` and confirming), the app enters a dedicated paste mode where only navigation (`j`/`k`) and `p` to paste (or `esc` to cancel) are active — this is what freed `p` for pull in normal mode
- Refreshes the worktree list after a paste completes

## v0.3.0

- `gx clone-wt` now uses the `.bare` directory trick: clones into `my-repo/.bare/` and writes a `my-repo/.git` file pointing to it, so worktrees live cleanly alongside `.bare/` rather than inside it
- Delete worktree now shows a spinner while the deletion runs and a "Worktree {name} deleted successfully" toast on completion
- Added `gx doctor` command to check a repo for common configuration issues:
  - Verifies the origin fetch refspec is set correctly
  - For `.bare`-style repos: verifies the outer `.git` file points to `.bare`
  - For `.bare`-style repos: verifies each worktree's `.git` file points to the correct location
- Added `gx doctor --fix` to interactively apply fixes with confirmation prompts

## v0.2.1

- Added `U` keybinding to run `git remote update` and refresh all worktree statuses

## v0.2.0

- Added `gx version` command (also `--version`, `-v`) to print the current binary version
- Added `scripts/bump.sh` for bumping the version, creating an annotated git tag

## v0.1.5

- `gx clone-wt` now immediately fixes the fetch refspec after cloning, so remote tracking refs populate correctly on the first fetch
- On startup, the worktrees view checks whether the fetch refspec is misconfigured or remote tracking refs are missing, and offers to fix it automatically
- Delete and track confirmations are now shown as a centred modal with Yes/No buttons instead of a status-bar prompt
- Pull and push now also refresh the sidebar after completing
- Fixed a bug where the `origin/<branch>` fallback could match a bad local branch instead of the remote tracking ref

## v0.1.4

- Added `R` keybinding to refresh the worktree list and all statuses

## v0.1.3

- Added `t` keybinding to set a remote tracking branch for the selected worktree

## v0.1.2

- The sidebar now shows a "no remote tracking branch" note with a hint to press `t` when no upstream is configured

## v0.1.1

- Status column now shows ahead/behind relative to the remote tracking branch instead of the main branch
- Sidebar ahead/behind commit lists now compare against the remote tracking branch instead of main
- Sidebar section headings updated to "Commits ahead of remote" and "Commits behind remote"
