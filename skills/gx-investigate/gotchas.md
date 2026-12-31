# gx-investigate gotchas

Running list of previously-diagnosed gx/ralph-loop bugs, newest first. Append one line + the
fixing commit whenever a bug diagnosed via [gx-investigate](SKILL.md) gets fixed — don't
re-explain what the linked commit already documents. Never cite a ticket or epic: they get
archived and renumbered, and the tracker isn't on every machine.

- **Mock review loops: "the mock cannot show `<part>`" comes back every round, "Keep the build" is disabled and the fix tickets are commitless.** `mockmisses.Units` read `States:` / `Parts this ticket builds:` lines under `### Styling facts` as the old two-line form, so every state got every part. Fixed: those lines are ignored under a `###` heading and next to per-state lines. Recovery on an older server: in the ticket that has that sub-section, reword those two line starts, then Retry the mock review.
- **A new chat on a startup dialog (e.g. trust) shows "gx is typing", refuses keys and ignores Take over.** The launch hold ended only with gx's first batch, and gx never types while Blocked. Fixed: a Blocked status with the first prompt still pending ends the hold (`releaseBlockedHold`, `server/sessions/prompt/firstprompt.go`). For the trust dialog the chat now shows a trust card, so answer it there. Recovery on an older server: `gx agents keys <id> --key Down`, then `--key Enter`.
- **A blocking task-output retrieval or a stop-background-shell call (`TaskOutput`/`TaskStop`) never resolves the background-task gate, stalling
  a ticket `claimed` ("implementing...") until the 2h aged-out cap.**
  `transcript.ReadBackgroundTasks` (`transcript/background_task.go`) only recognized resolution
  via a `task-notification`-origin transcript line carrying `<task-id>`. An agent that instead
  calls `TaskOutput` to block on the same task id gets its result inline as `toolUseResult:
  {retrieval_status, task: {task_id, ...}}` (nested); one that stops it outright (a stop-background-shell call)
  gets `toolUseResult: {task_id, message, ...}` (flat) — two more shapes, neither producing a
  `task-notification` line, so the marker reads `outstanding-fresh` forever even though the agent
  plainly saw the result (or killed the task itself) and finished for real. Found live twice: the
  `TaskOutput` shape (commit made, worktree clean, pane idle, `run-log.jsonl` shows only
  `background-task-gate-held`, no release) and the stop shape (same symptom, found right
  after the `TaskOutput` fix shipped — proof there wasn't just one gap).
  Distinct failure mode from the entry below (that one resolves too eagerly; this one never
  resolves at all) in the same new gate. Fixed same session, in two passes:
  `ReadBackgroundTasks` now matches all three shapes. If a fourth
  stuck ticket turns up, check for yet another `toolUseResult` shape before assuming this is fully
  closed — nothing so far has enumerated every way an agent can learn a background task ended.
- **`background-task-gate-released` is treated as full-turn completion, pausing the ticket
  with reason `zero-commit` even though the agent kept working afterward.**
  `WaitForBackgroundTasks` (`ralphloop/supervise/waitforfinish.go`) only tracks whether one specific
  backgrounded shell command's own completion notification appeared in the transcript — not pane
  status. Its callers (`supervise/waitforfinish.go`, `lifecycle.go`) log the finish event and
  fall straight into `finishIteration`'s commit count with no re-check that the pane is still idle;
  if the agent resumes real work once it sees the background task's result (the normal case), the
  pause fires anyway. Found live on two tickets, both paused right after a gate release; one
  (manually resumed from the Queue menu) then produced a genuine commit 7 minutes later in the
  same session/pane. Recovery: resume from the Queue menu, don't clear to `open` — the
  session is intact, not stalled. `background_task.go`/the gate wiring merged 2026-08-13
  (`d583e908`, `05489e3e`). Fixed same session: `waitForBackgroundTasks` now re-runs
  `confirmFinished` once a gate it actually held releases, and both call sites loop again instead
  of finishing if that recheck finds the pane busy.
- **A paused (no commits) outcome also fires a spurious "done"
  notification with `0s · 0 tok · $0.00`.** The former `ralphloop/loop.go` main scheduling loop (since removed) only early-exits on the built and paused-on-child flags; a plain pause falls through to
  `completed++`/`sink.IterationFinished` anyway, alongside the correct `TicketNeedsHuman` message
  fired earlier in `lifecycle.go`/`supervise/waitforfinish.go`. Reads as "ticket X needed an answer, then
  completed anyway" in the same notification batch. Not fixed as of this entry.
- **Finishing and pausing a paused epic run hangs silently — indistinguishable from a finish-and-pause
  still waiting on a long in-flight ticket.** The gate's finish-and-pause call doesn't wake a run
  waiting in `waitForResume`, so the request against a paused epic never completes: the run still
  shows `running`, no completion notification ever fires, and a replace after it never launches — no
  error or log line marks the difference from an in-flight ticket it is legitimately still waiting
  on. Recovery: resume the epic and it exits immediately. Not fixed as of this entry; drop it once
  the fix is merged.
- **Telegram ticket-completion notifications silently drop almost every time (unescaped `.` in
  cost).** `formatCost` (`ralphloop/notify/notification_text.go`) renders `"$1.23"` and
  `iterationFinishedText` splices it unescaped into the counts line `message()` sends — `.` is a
  reserved MarkdownV2 char, so any non-integer cost 400s the whole send; since almost every real
  iteration has a fractional cost, `✅` ticket-done messages drop nearly always. Explains a report
  of "got epic-start and every iteration-started, never a single completion" (those carry no
  cost, so they go through fine). Fixed by escaping the assembled counts/detail strings in
  `iterationFinishedText`/`epicCompleteText`; regression covered by
  the notify package tests (`ralphloop/notify/`).
- **Telegram batch notifications silently drop whenever ≥2 messages coalesce into one flush.**
  `renderBatch` (`ralphloop/notify/chat_eventsink.go`) joins each already-escaped queued
  message with a raw `"\n---\n"` separator — `-` is a reserved MarkdownV2 char
  (`telegramMarkdownV2SpecialChars`), so any batch with 2+ distinct messages 400s on send;
  single-message batches (no separator) go through fine, so the drop is intermittent, not total.
  Same failure shape as the `epicCompleteText` `(s)` gotcha below, in the newer batch-join path.
  Found live: in one run 19/26 telegram `notify_kind: batch` sends 400'd; the 7 that succeeded
  matched exactly the 7 notifications the user reported receiving. Not fixed as of this entry.
- **A launch prompt that never takes effect leaves a ticket Paused (repair) as `agent_prompt_stalled`
  (card "Could not start the agent"), with no `iteration-started` logged.** The runner retries the
  prompt first (`PromptNudged` run-log events, `events.PromptNudged`, written in
  `server/sched/launch.go`); `startprompt.StartAndPrompt`
  (`ralphloop/supervise/startprompt/startandprompt.go`) relaunches once on a prompt the agent never
  picked up, then maps the failure to `agent_prompt_stalled` or `agent_name_taken`. Recovery: Retry
  or Start over on the ticket. The fixture `hung-pane-twice` (`testutil/gxfixture/spec/recovery.go`)
  reproduces it.
- **Reclaiming an already-live session via `reattachIteration` logs no `iteration-started`.**
  `reattachIteration` deliberately sets `StartEvent=""` (`ralphloop/lifecycle.go`), which gates off
  both the run-log event and `sink().IterationStarted`
  (`ralphloop/supervise/startprompt/startandprompt.go`), so a reclaimed ticket sits `claimed` with
  gx still waiting on it and no `iteration-started` in `run-log.jsonl`. The Queue spinner no longer
  depends on that event: the web UI draws it from the row's status bucket (`isRunning` in
  `webui/src/epic/rows.ts`), so a claimed ticket shows it.
- **`type: code-review` tickets always stall as Paused (`pause_reason: zero-commit`)
  under ralph-loop.** `gx-implement/SKILL.md` told the agent to "follow the gx-code-review
  skill instead," which the agent read as invoking a skill by name (Skill tool) — but `gx-code-review` sets
  `disable-model-invocation: true`, so the call is refused and the iteration ends with zero
  commits every time. Fixed at the scheduler, not in-session: `runIteration`
  (`ralphloop/lifecycle.go`) now launches a `type: code-review` frontier ticket with
  `/gx-code-review` directly (`codeReviewSkill` const, `ralphloop/agent/agent.go`) instead of handing
  off from inside a `gx-implement` session, since the harness starting a session with the
  command already resolved isn't blocked by `disable-model-invocation` the way an in-session
  Skill-tool call is. `gx-implement/SKILL.md` keeps a short note for the manual-invocation edge
  case only.
- **A ticket forked 4 times (`02a`→`02a1`→`02a2`→`02a3`) despite `gx-to-tickets`
  already having the rules to catch it.** The ticket named 3 independent variants (SKILL.md's
  "variant fan-out" rule, N>couple should split) whose tests fell across 4 different files each
  needing its own precedent read (SKILL.md's "explore/implement split," currently gated on
  "touches test/e2e coverage" as a whole-ticket judgment rather than a file-count trigger) —
  neither rule fired. Not fixed as of this entry; the fix direction is a file-count trigger for
  the explore/implement split.

- **A smart-zone `/compact` gets cancelled by gx's own finish-up prompt when the runner reports the
  agent idle/done during compaction.** `waitForCompactionSignal` (`ralphloop/supervise/waitforfinish.go`)
  returned success on *any* non-error wait, so a prematurely-idle agent bypassed the compaction-boundary
  signal and the finish-up prompt arrived as queued input that aborted the compaction. Found live: the
  whole compact+finish-up contract completed in 4.5s, the second breach reported identical occupancy,
  and the session's only `compact_boundary` belonged to the *second* `/compact`. Fixed: the premature-idle
  gate (`compactGateConfirmed`, `WaitForFinish`) confirms against the transcript's compaction boundaries first.

Older entries below describe a `children` frontmatter field that no longer exists: fork descendants
are now derived from `parent` alone (see [gx-local-tracker.md](../gx-local-tracker.md)). They are
kept as history of what the code did at the time, not as a description of today's schema.

- **The lifecycle refactor and schema contraction made five of the bugs below
  unrepresentable rather than fixed — read them as history, and don't port their defenses forward.**
  The old model recorded a fork twice (`children` on the original, `parent` on the descendant) and
  gave each fork child a `blocked_by` naming its own parent. Both writes are gone: `parent` on the
  descendant is now the only structural edge, a fork child carries no `blocked_by` at all, and
  blocking is one predicate — a ticket blocks while its own status isn't `done` or while any ticket
  in its `parent`-derived fork subtree blocks. A ticket's `blocked_by` naming its own ancestor was
  the only thing that made resolution self-referential, and every carve-out that existed to undo
  that self-reference (the self/descendant exclusion, the fork-sibling exclusion, the ancestor walk,
  the `exclude` hook, the `visiting` cycle guard, the `children`-based descendant walk) was deleted
  with it; the parent graph is validated acyclic at `Epic` construction, so the recursion needs no
  guard. Newest-first, the five that can no longer occur: (1) *a `blocked_by` on a specific fork
  sibling isn't enforced* and (2) *`fullyDone`'s children walk / fork-sibling exclusion / permanent
  `visiting` memo each start a chain early* — all three mechanisms deleted, and there is no stored
  child list left to go stale against `parent`. (3) *A commitless fork placeholder's own
  `blocked_by` was never enforced* and (4) *a ticket `blocked_by` its own fork-parent deadlocks
  forever* — both need an inherited parent-naming token, which the protocol no longer writes and
  `gx tickets migrate` strips. (5) *Code-review-spawned tickets appear in the queue tree but never
  start* — that was `children` written without `parent`; with `children` gone there is no second
  edge to write instead of the one the scheduler reads. Mis-parented data is now just a
  differently-shaped acyclic graph, not a case the resolver defends against, so a `parent` that
  points at the wrong ticket shows up as wrong nesting rather than as a silent deadlock.
- **The mid-flight-fork placeholder fix above only closed one of three ways a `blocked_by` chain
  could still start early.** Follow-up consult (Opus, read-only) on the same incident found: (1) `fullyDone`'s descendant walk trusted the then-existing children list, a field
  `gx tickets add --parent` never wrote to the parent — a missed or partial write of it silently
  dropped a real subtree from the check. (2) The fork-sibling exclusion (then `isSelfOrForkSiblingOrDescendant`,
  keyed on shared `Parent`) discounted a blocker's own open child as "family" whenever mis-parented
  data (a child's `Parent` written as the fork root instead of its direct parent — the exact shape
  the fork-parent deadlock entry below documents) made it share the blocked ticket's
  `Parent`, even for a token naming a *direct*, non-inherited blocker. (3) The `visiting` cycle
  guard was a permanent memo, never unwound, so re-checking the same ticket a second time within
  one resolution (e.g. two `blocked_by` tokens sharing a descendant) could wrongly reuse a stale
  `true`. Fixed together (splitting them risked shipping (1)'s wider descendant walk while (2)'s
  exclusion still discarded exactly the descendants it exposed): `fullyDone` now derives
  descendants from a `parent`-pointer reverse index (`Epic.childrenIndex`) in addition to the
  children list; `gx tickets add --parent` backfilled the parent's children list as a best-effort,
  non-authoritative bonus write (the list itself has since been retired, leaving `parent` the only
  edge); the sibling exclusion (now `isForkSibling`) only fires for an
  *inherited* (ancestor) token, while an unconditional `isSelfOrDescendant` check (self and t's own
  descendants) still applies regardless — narrowing only the sibling half, never the
  self/descendant half, is what stops a ticket from being required to wait on its own not-yet-run
  follow-on work; `visiting` now unwinds via `defer delete` so it guards only the active recursion
  path. Also added: `gx tickets set --status done` now refuses a ticket with unresolved
  `blocked_by` unless `--force` is passed (with a stderr warning when forced) — closing the actual
  write-time gap, since claim-time enforcement in the former `ralphloop/loop.go`'s `claimNext` was confirmed
  already sound. Regression tests: `TestEpic_UnresolvedBlockers_MisparentedGrandchildStillEnforced`,
  `TestEpic_UnresolvedBlockers_MisparentedSelfDoesNotDeadlockOnOwnBlocker`,
  `TestEpic_UnresolvedBlockers_SharedOpenDescendantCheckedIndependently` (`tickets/status_test.go`);
  `TestRunTicketsAdd_BackfillsParentChildren` (`cmd/tickets/tickets_add_test.go`);
  `TestExecute_TicketsSet_StatusDoneRefusedWithUnresolvedBlocker`,
  `TestExecute_TicketsSet_StatusDoneForcedWithUnresolvedBlockerWarns` (`cmd/tickets/tickets_set_test.go`).
- **A commitless mid-flight-fork placeholder's own `Blocked by:` was never enforced, letting its
  whole fork chain start before the real blocker finished.** `tickets.Epic.fullyDone` (used by
  `UnresolvedBlockers` to resolve whether a named blocker is really done) only checked
  `t.IsDone()` + recursion into `t.Children` — it never checked whether `t` itself had unresolved
  `Blocked by:`. A ticket created already `status: done` (a commitless split/fork bookkeeping
  placeholder, e.g. `06c` forked off `06` with `Blocked by: [06b]`) never passes through
  `claimNext`'s claim-time blocker check, so nothing ever verified its own declared blocker.
  Anything blocked on that placeholder (e.g. `06c1`, `Blocked by: [06c]`) trusted `06c.status ==
  done` at face value and started immediately. Found live: `06c1` started within
  200ms of `06b1` (`06b`'s own fork chain, which `06c` was supposed to wait on) — before `06b`'s
  chain had done any real work. Fixed: `fullyDone` now also calls into the same
  `unresolvedBlockers` walk for `t` itself (shared `visiting` cycle-guard across both), so a
  blocker is only "fully done" once its own `Blocked by:` chain is genuinely resolved too, not
  just its status field. Regression test:
  `TestEpic_UnresolvedBlockers_TransitiveThroughPrematurelyDoneForkPlaceholder` in
  `tickets/status_test.go`.
- **`gx tickets add --parent <id>` allocates the correct lettered ID but never writes `parent` into
  the new ticket's own frontmatter.** `cmd/tickets/tickets_add.go`'s `runTicketsAdd` only used `parent` to
  compute the new ID via `tickets.NextTicketID`; the stub `schema.Ticket{}` literal never set
  `stub.Parent`, despite `gx-tracker-forking.md`'s "Mid-flight forking" section documenting this
  command as the one that sets `parent` "at creation." Every forked ticket created the documented
  way silently lost its `parent` link — the same shape the code-review-scoping gotcha below already
  flagged as scheduler/Queue-tab-invisible. Found live: a forked ticket had no `parent` field
  despite the agent running `gx tickets add <epic> --parent <id> --slug ...` exactly as
  documented. Fixed by setting `stub.Parent` when `parent != ""` before marshaling
  (`cmd/tickets/tickets_add.go`), regression test `TestRunTicketsAdd_WritesParentFrontmatter`; backfill an
  affected ticket via `gx tickets set --parent <id>`.

- **Telegram epic-complete notifications always fail with HTTP 400; ticket-finished ones work
  fine.** `ralphloop/notify/notification_text.go`'s `epicCompleteText` hardcodes a literal `(s)` (from "N
  ticket(s) merged in...") straight into the MarkdownV2 text without routing it through
  `s.escape`, unlike every other template in that file. `(`/`)` are reserved MarkdownV2 chars
  (`telegramMarkdownV2SpecialChars`), so Telegram's `sendMessage` rejects the whole message with
  400 every single time — this isn't the transient-network issue the send-retry fix addressed;
  retries don't help a deterministically-malformed message. Confirmed via the epic's
  `run-log.jsonl`: the run's `iteration-finished` sends all logged
  `notification-sent`, the one `epic-complete` send logged `notification-failed reason: "send
  failed with status 400"`. Slack is unaffected (`escapeSlackMrkdwn` doesn't touch parens). Fixed
  by dropping the literal parenthetical ("N tickets merged in..."), same commit as this entry.
- **A ticket blocked_by its own fork-parent can deadlock forever, even though the parent is
  `done`.** When a ticket forks sequentially (X, then Y where Y is `blocked_by: [X]` and
  `parent: X`), `tickets.Epic.fullyDone`'s recursion into the children list requires every entry in
  the *root* ticket's children list to be done too. If the root's children list was written to list
  **both** X and Y directly (instead of just X, with Y nested under X's own children list), then
  resolving "is root fully done" pulls in Y — and `isSelfOrForkSibling`'s exclusion (keyed on
  `Parent` equality to the ticket being resolved) doesn't catch this, because Y's `parent` is X,
  not root, so Y doesn't read as X's sibling. Net effect: X can never be considered to unblock
  anything until Y (which can't start until X finishes) is also done — a self-deadlock hiding
  behind a `blocked_by` token that looks resolved (the named ticket really is `done`). Found live
  in four separate fork chains across two epics, same shape — this looks systemic to whatever
  produced these tickets, not a one-off typo. Inert copies of the same malformed shape
  (already-`done` chains, so harmless) also existed. Two-part fix: (1) data — corrected the four live tickets'
  children/`parent:` links to match (each root listed only its direct fork; the intermediate ticket
  listed the grandchild); (2) source —
  `tickets/status.go`'s `isSelfOrForkSibling` (renamed `isSelfOrForkSiblingOrDescendant`) now
  also excludes any ticket reached by walking `Parent` hops upward from the candidate to the
  ticket being resolved, not just same-`Parent` siblings, so this shape can't deadlock even if a
  future fork's children/`parent:` links end up mismatched the same way again. Regression test:
  `TestEpic_UnresolvedBlockers_InheritedTokenNotBlockedByOwnDescendant` in
  `tickets/status_test.go`. Uncommitted as of this diagnosis — see `tickets/status.go` diff.
- **Code-review-spawned tickets show up in the queue tree but never start.** `gx-code-review` set
  the review ticket's children list but never `parent` on the tickets it spawned; both
  `RunScope.Contains`/`containsChain` (scheduler scope) and the Queue tab's tree nesting walk the
  *child's own* `parent` field, so the new tickets stayed silently out-of-scope until directly
  requested. Fixed in `35c0d2e` (`ralphloop: log scheduler scans; fix review-ticket scoping`),
  `skills/gx-code-review/SKILL.md` "Close out" step.
- **Telegram notifications silently drop on any transient network blip, including epic-complete.**
  `ralphloop/notify/telegram_transport.go`'s `send` is one-shot, 10s timeout, zero retries
  (`ralphloop/notify/eventlog_notify.go`) — a ~3min DNS/network stall reaching `api.telegram.org`
  dropped 4 consecutive notifications (3 `iteration-finished` + the final `epic-complete`) in one
  `gx-merge` run, confirmed via `notification-failed` "context deadline exceeded" entries in
  `run-log.jsonl` with the send goroutine running to completion (ruling out the process-exit race
  theory for that run). Also found: the failed-send `reason` string leaks the Telegram bot token
  into `run-log.jsonl` verbatim (Go's `*url.Error` includes the request URL). The send retry was
  fixed later (see the epic-complete entry above); the token leak was not fixed as of this entry.
- **Spurious "iterN paused" / `agent_name_taken` notification for a ticket that then finishes
  fine.** A parent ticket doing a mid-flight fork (e.g. `06` → `06b`) can still be actively
  authoring the child ticket's file (full-content file write (`Write`), not `gx tickets set`) *after* the
  scheduler has already claimed and launched an independent iteration for that child — the
  child's own agent was already running under a live session. The parent's plain-file
  overwrite of `06b.md` clobbers the `status: claimed` the scheduler had just set, reverting it to
  `open`; the next `scheduler-scan` sees it unclaimed and re-launches a second iteration under the
  *same* agent label, which collides with the still-alive original
  (`agent_name_taken`). the former `ralphloop/loop.go`'s `r.err != nil` path treats the failed
  launch as non-fatal: pauses that ticket (repair) and fires `IterationPaused`
  (`"{label} paused"` notification quoting the runner's error) but keeps scheduling. Harmless when
  the original iteration finishes normally afterward (its `done` write overwrites the spurious
  pause), but the underlying race — two unsynchronized writers (ralph-loop's
  `Claim()`/`SetStatus()` vs. an agent's raw file write (`Write`)) sharing one ticket file with no locking
  — is real and not yet fixed.
- **A ticket `blocked_by` on a specific mid-flight-fork sibling isn't actually enforced.**
  `tickets/status.go`'s `UnresolvedBlockers`/`isSelfOrForkSibling` excludes any candidate blocker
  sharing the checked ticket's `Parent` — meant to stop a ticket deadlocking on its own *inherited*
  parent-blocker token (e.g. `05b`/`05c` both carrying `Blocked by: 05`) — but the exclusion is
  keyed only on `Parent` equality, not on which token is being resolved, so it also swallows a
  direct sibling dependency (`02c` declaring `blocked_by: [02b]`): `02b`'s real status is never
  checked, `02c` reads as immediately unblocked. No scheduler-side race — `ralphloop.claimNext`
  reloads fresh per claim. Not fixed as of this entry.
- **A stuck `claimed` ticket had no recovery path but hand-run git.** Commits were often already merged with a stale status, and the resume gesture existed but was hidden in the `m` menu. Now `gx tickets merge|verify|start-over|resume` plus this skill's recovery section.
- **Ticket sits `claimed` with `background-task-gate-held`, agent idle, code uncommitted.** The `/gx-implement` prompt arrived as `"\n/gx-implement …"`, so Claude Code (seen on 2.1.290) did not expand the slash command; the agent worked without the skill and never committed. A stray backgrounded Bash call then held the finish gate. Not fixed as of this entry.
- **Ticket paused `zero-commit` but the agent commits minutes later.** The background-task gate treats any transcript line containing the task id as "resolved", including the agent's own `tail .../<id>.output`, file read (`Read`) or `Monitor`. Monitor waits are not gated either. Assistant-line mentions were fixed later (see the `WaitIterationFinished` entries below); Monitor waits were not gated as of this entry.
- **Server stopped while starting tickets → they came back Paused (repair, reason `handle-mismatch`), some with no leftovers at all.** Now a claim with no work reopens (`claim-reopened`) and only a claim that holds work pauses `handle-mismatch` (`server/sched/reclaim.go`); Retry or Start over (`gx server tickets start-over gx:<epic>/<id> --reason ...`) ends it.
- **Notification `🛑 needs repair: iteration ended without merging the ticket` (blank reason), ticket still `claimed` with `iteration_status: finished`.** The merge conflicted (`gx server tickets merge` → `outcome: conflicted`, `UU` files in the feature worktree) and the conflict outcome is swallowed instead of reported. Resolve in the feature worktree, then `merge --continue`/`--abort`. Not fixed as of this entry.
- **Large epic (~50+ tickets) fails on its first claim: `logging scheduler scan: event line is N bytes, over the 4096 cap`.** `events.Fit` can't shorten `Scan`, and `claimNext` treats the log error as fatal, stranding the ticket `claimed`. Fixed: `logSchedulerScan` splits a pass across lines sharing one `time`; a failed scan log is debug-only.
- **`paused-rate-limit` right as an agent finishes, "resets" = the pane's `done H:MM PM`, pause lasts ~3h.** A near-limit warning matches the detector, the token is the first clock time in the pane, and it's read as UTC. Restarting gx to escape it can then re-merge a conflict-resolved ticket and fail the epic. Not fixed as of this entry.
- **Server names the agent (its label) after the queue item id, not the ticket id (`server/runner.go` `launch`, `addr.ID`).** Every ticket from queue item `01` gets `…-iter-01`; a second ticket collides (`agent_name_taken`) and restart reclaim finds a handle mismatch. Fixed in `5c4a4c59`: `launch` now takes the ticket address.
- **Server pauses tickets that are not stuck: `zero-commit` while the agent waits on a background test run, and a repair pause "merge deferred: merge lock held" while another merge holds the lock.** `server/runner.go` `finishRun` took the first idle as a finish and failed on a deferred merge; the in-process loop debounces, gates on background tasks and retries. Fixed in `ab11215b` (`ralphloop.WaitIterationFinished`, the built-merge retry). To recover an old false pause: `gx server tickets pause <addr> --reason …` (gets it to a repair pause; `tickets set` refuses that status), then `gx server tickets merge`; a conflict leaves a cherry-pick in the feature worktree, so resolve, `git cherry-pick --continue`, then `merge --continue`.
- **Server pauses zero-commit although `WaitIterationFinished` is in place: the background-task gate saw the task as resolved.** `transcript.ReadBackgroundTasks` resolved a task when its id appeared on *any* later line, including the agent's own `Monitor` or file read (`Read`) of `…/tasks/<id>.output`. Assistant lines no longer resolve (fix in the `transcript:` commit after `2c6d0ea9`). Recover with a repair pause + `gx server tickets merge`.
- **Server pauses with `zero-commit` while an async subagent is still working.** The agent launched an async Agent and idled; the subagent's own background run produced an interim `task-notification` ("the result below may be interim"). The gate had no Agent marker, and an interim notice would have resolved one anyway. Fixed: `agentId` from an `async_launched` result is a marker, and interim notices don't resolve it.
- **Server-mode Queue tab: a parent shows `waiting-for-children` but no children, and every fork in the epic is gone (Tickets tab is fine).** `ticketFromInfo` parses `27a1` as `Number: 0`, so parent/blocker lookups miss, `PlanWaves` returns `StuckPlanError`, and the Queue falls back to queue items only. Only while a multi-level fork (`NNaN`) is open. Fixed in `f5b8780d`.
- **Server pauses a ticket with `zero-commit` right when the agent hits "You've hit your session limit".** The server finish path has no rate-limit detection; the agent's later commitless/finished self-report is never adopted, and `merge`/`resume` don't fit a commitless ticket. Not fixed as of this entry.
- **Ticket pauses `blocked-pane` ("dialog open") although Claude hit a usage limit and shows the `rate-limit-options` dialog.** The server asks for the limit once, as the pane turns blocked, likely before the holder has read it from the transcript, and does not ask again after the 15s dwell. Recover once the limit is over: Show screen, press Esc, type `continue`, then `gx server restart`, because Esc starts a hold that sleeps until the old reset time even if the limit was reset early. Not fixed as of this entry.
- **"No notification when a ticket completes" in server mode.** `ServerChat` has no per-ticket done message; `finishRun` only calls `notifyResult`, which is one-off `notify: true` only. Pauses, epic-complete and server notices still send. Fixed in `ea107c0e`.
- **Queue tab stops auto-updating; `R` updates it.** Fixed by the TUI server-stream rework: the Queue tab has no loop of its own, the app shell owns the server stream and, while the server is down, the store watch and probe loop. Before the fix its 2s poll tick was delivered only to the active tab, so the loop died on the first tick while another tab was open. If you see this on a build with that rework, the shell's stream or probe loop is the suspect, not the tab.
- **Forked `implement` ticket with `base:` is Paused: can't close commitless.** `set --commitless true` trips the "base: not allowed on a commitless ticket" validation, and `set` can't clear `base`. Not fixed as of this entry.
- **Queue tab `m` → Resume/Answer fails in server mode with "acquiring ticket lock at gx:epic/NN.lock".** Server-mode rows carry the address as `Path`, and the Queue menu still calls the local file writers; the Tickets tab routes through `serverAnswerActionCmd`. Workaround: use the Tickets tab, or `gx server tickets resume <addr>`. Not fixed as of this entry.
- **Ticket pauses `zero-commit` while an async subagent is still working.** The background-task gate has no marker for async Agent launches (`isAsync`/`agentId`), and a subagent that waits on its own background run sends an *interim* "completed" task-notification; the parent idles and gx pauses it. Recovery: let the agent finish and commit, then `gx server tickets pause <addr> --reason …` (gets it to a repair pause; `tickets set` can't) + `gx server tickets merge`. Fixed later (see the async-subagent entry above).
- **A fork child marked "do this LAST" in its body runs in parallel with its siblings and is Paused.** Fork instructions never say to put sibling ordering in `blocked_by`, and `gx tickets add` has no `--blocked-by`. Not fixed as of this entry.
- **A ticket renders `error` with "a ticket may only be blocked by tickets in its own epic".** Its `blocked_by` names another epic's ticket or a whole epic. Terminal tickets keep an old ref and load clean. Fix: drop the ref and run `gx tickets epic set <epic> --blocked-by <other>`.
- **Merge (or any) ticket pauses while the agent waits on a background test run, though the task-output-and-stop-only fix is in.** Claude Code now writes `api-request-blob` lines that echo the agent's own assistant message; the gate only skips `type: assistant`, and `reportsOnTasks` defaults to true without a tool_result, so a `cat …/tasks/<id>.output` echo resolves the task. Not fixed as of this entry.
- **Diagnose/investigate ticket pauses with `zero-commit` "no result reported" though the agent did its work (filed a follow-up, paused the failed ticket).** The skill had no finish-report step, so the server adopted nothing. Fixed in 55db4356. Recovery for pauses from before the fix: `gx tickets set <addr> --iteration-status finished --commitless true`; the server's late-finish scan then closes the ticket `done`.
- **Merge ticket pauses (repair) "main is not an ancestor … rebase it onto main" after a clean rebase.** Another epic merged into trunk during the merge agent's test run. `ralphloop/feature.go` `MergeFinishFault` pauses before done, so the spec'd retry merge ticket (auto-merge.md stories 10–12) never runs. Recovery: rebase the epic onto trunk in the feature worktree, then `gx server tickets resume <addr>` (or `start-over --force` for a fresh merge agent). Not fixed as of this entry.
- **Last ticket of an epic pauses → two investigate tickets (`NNa` and an epic-level one) start together.** `checkDeadlock` sees an all-paused epic before the ticket's async recovery creates `NNa`, and spends the epic's one all-paused recovery on a duplicate. Not fixed as of this entry.
- **Investigate ticket pauses `zero-commit` "no result reported" after writing a full report that ends "say go".** The agent took itself for attended (prompt starts with its address, not `Matched catalog entry`) and skipped the finish step; the report is only in the transcript. Recovery: read the transcript, then `gx tickets set <addr> --iteration-status finished --commitless true`. Not fixed as of this entry.
- **All tickets `done` but the epic stays in `gx server queue items`, root still `open`, last ticket closed by `late-finish-adopted`.** `server/latefinish.go` `adoptLateFinish` never calls `completeRootIfDone`. Recovery: merge again, with `gx server epics merge <project:epic>` or the web Merge button. Not fixed as of this entry.
- **Epic shows "Awaiting merge" with its merge ticket done.** A failed merge left the epic looking merely awaiting, with no reason and no way to retry but the CLI. Fixed in 88e00b7e (adds the merge route): a failed merge now shows "Merge blocked" with its reason, an open merge ticket shows "Merging", and the web Merge button or `gx server epics merge <project:epic>` merges again.
- **Web composer message arrives cropped (only the last ~170 bytes of a ~1.2 KB message).** Unbracketed text split across macOS 1 KB tty reads; Claude Code keeps only the last read. Fixed in `8744a1b5`.
- **Design page shows no Continue after a run ends.** Two causes: the agent's run-end line drifts from `✅ <what ran>: … Next: …` (e.g. no `Next:`), so `runEndLine` doesn't match, or the Progress step is Branch or Done, where Continue stays hidden; or a stale "Grilling" actionable in the session's `meta.json` blocks the new one (`server/sessionactionable.go` skips when an actionable is already set). Recovery: in the pane, `/clear` then `/gx-design <epic>`. Not fixed as of this entry.
- **Retry on a `zero-commit` pause seems to do nothing; the ticket stays paused.** With the agent's tab still open, Retry only types a "continue" prompt into the old session (`server/repair.go` `promptLiveAgent`); "prompt sent" counts as done. If that session is stuck (e.g. every Bash call failed with "auto mode classifier gave no verdict"), Retry can't help. Recovery: recommend Start over (check `detail.actions` first; `start-over` refuses with `fork_children` once an investigate child exists, and a person's recovery verb cancels the open investigate child) or Merge again if the commits are complete.
- **A new Design vanishes from the Designs picker right after it starts.** The gx-design skill links the session to its not-yet-charted epic, and `linkSession` overwrote `design: true` with `onMapEpic` (false: no map yet), so `meta.json` lost the flag. The session keeps running under Agents. Fixed in `09e30869`; a server built before it needs `gx server restart`. Recovery for an affected session: set `"design": true` back in `<sessions>/<id>/meta.json`.
- **Design page shows the last grilling question only after a reload.** Claude reports idle before it flushes the turn's last lines, so the idle edge's chat read and Design check saw the previous message, and the chat poll had already stopped. Fixed in `99533568`; a server built before it needs `gx server restart`.
- **Continue on a Design types only `/clear`, never `/gx-design`.** The turn ended with a background task running (Working + `background: true`), which allows Continue, but the Action waited for a real Idle and hung after `/clear`. Fixed in `6b1ed1f2`. Auto-advance still skips such a turn: it fires only on an Idle edge.
- **Design page shows no round for the create-tickets quiz (step 7); session stays Idle with no Actionable.** gx-to-tickets step 5 asks free-form questions, and gx-design's "Asking questions" list leaves out step 7, so the agent prints no `❓ **Q` marker for `grillingMarkerRE` to match. Recovery: answer in the pane (or reply "agree"). Fixed: both skills now ask the quiz as a gx-grilling round.
- **Evolve/one-off ticket stays `claimed` with `iteration_status: finished` + `commitless: true`, pane `done`, no gate event in the run log.** A backgrounded Bash task the agent left hung (e.g. `awk "$p"` with an empty `$p`, reading stdin) reads `outstanding-fresh`, so the server's `waitForBackgroundTasks` holds until the 2h `BackgroundTaskAgedOutCap`; the finished report is ignored and the hold is not logged. Recovery: wait out the cap, or kill the hung shell (find it with `ps` under the worktree path) so the gate releases. Seen again with an orphaned `python -m http.server` (parent pid 1): killing it did not release the ticket within 90s; closing the agent tab, then `gx server tickets merge <addr>` did. Not fixed as of this entry.
- **PTY ticket pauses "agent reported finished ... but the ticket was never processed", no gate event in the run log, Retry refused `iteration-running`, screen says `N shells still running`.** The PTY `Status` reads an idle agent with a background shell as Working (`nativerunner/pty.go`), so the settle wait never reaches the logged gate, and the stuck-finish sweep pauses the ticket while the run stays tracked. Common trigger: the agent's `until rg -q '^real' file` loop, which never ends because zsh's `time` prints no `real` line. Recovery: kill the shells (the `/bin/zsh -c` children of the claude pid) so the run settles, or wait for the 2h cap. Not fixed as of this entry.
- **Several tickets of one epic pause `session-died: … holder.sock: connect: connection refused` within the same second; dead holder dirs keep `holder.sock` with no `exit-code`.** A sibling ticket agent had just stopped a `design`-scenario gxfixture it started itself (`pkill -f "gxfixture…design"` or a stop-background-shell call). Every other live ticket holder is signalled; the killer's own holder and session holders survive. Find the killer by grepping transcripts for `pkill` or a stop-background-shell call of a design fixture about 2s before the deaths. Recovery: Retry each victim, preferably one at a time while a verify agent may start design fixtures. Not fixed as of this entry.
- **Epic tickets pause `iteration-error` "launch failed: creating feature worktree … rebasing <epic> onto main before its first run: the rebase conflicted and was aborted", even mid-epic.** Every launch rebased the epic branch whenever trunk had moved ahead of it, and paused on a conflict, so every queued ticket (merge tickets too) paused and Retry failed the same way. Recovery on an older gx: back up the branch, `git rebase main` in the epic worktree, resolve, build, then Retry each paused ticket. Fixed: the launch rebases only before the epic's first run (`ralphloop/feature.go` `epicHasRun`), and a conflict there is logged as `epic-rebase-skipped` and the launch goes on. The event's reason now ends "(conflicting files: a, b)".
  - **Conflict-hunk recipe (no checkout needed):** `T=$(git merge-tree --write-tree --name-only main <epic>)` prints the tree on its first line, then the conflicted paths. Read a file's hunks with `git show "${T%%$'\n'*}:path" | grep -n -A12 '^<<<<<<<'`; quote the whole `"<tree>:path"` argument, an unquoted `$T:path` fails with "ambiguous argument". Mid-rebase or merge, `gx brief conflicts` prints each hunk's lines (ours, diff3 base, theirs) with line numbers, so no extra `sed` or Read is needed.
- **Fresh ticket pauses `ambiguous-merge` "has a merged trailer on <epic>, but neither its recorded SHA none nor the patches … are there", often every ticket of the epic.** The epic slug was reused, so old commits on main carry the same `Ralph-Loop-Ticket: <project:epic/NN>` trailers, and the merge check read trailers from the whole feature-branch history. Retry, Start over and `merge --from/--to` all paused again. Fixed: the merge check reads only trailers after the iteration base (`ralphloop/merge/merged.go` `MergedTicketsSince`), and `gx tickets epic add` and `publish` refuse a used name (`gx tickets epic next-name` gives the next free one). Recovery on an older gx: cherry-pick the iteration commits onto the epic branch, then `gx server tickets merge <addr>`.
- **Many tickets pause `agent_prompt_stalled` "Could not start the agent" in a burst; the pause screen shows `/gx-implement <addr>` in the input once, and host load is far above the core count (e.g. another worktree's full test suite).** The PTY launch pressed Enter once with no settle and no extra Enter, so an Enter a starved claude dropped left the command in the input until the 30s proof grace, which reports it as a hung pane ("screen unchanged across clear rounds", though that path runs no clear rounds). Fixed in `14a37fa92`: a Claude launch uses the slash caps (up to 3 extra Enters on a trusted read). Recovery on an older server: Retry once the load drops.
- **Relaunched ticket pauses `agent_prompt_stalled` "Could not start the agent"; the pause screen shows the `/gx-… --ticket …` prompt in the input 3–4 times.** On the pty runner, a slash prompt with a note after it (Iteration summaries, `Matched catalog entry:`) is multi-line. Claude reads the Enter after the typed keys as a newline. `CheckLaunchDelivered` only retypes the whole text (no clear, no bare Enter), so copies pile up. When it does go through, the agent gets the args 2–3 times. Recovery: Retry (it may need luck), or remove the ticket's `## Iteration summaries` section so the relaunch prompt is one line, then Retry. Not fixed as of this entry.
- **macOS: the server does not come back after a rebuild; `launchctl print` shows `job state = spawn failed`, `last exit reason = OS_REASON_CODESIGNING`, `needs LWCR update`.** launchd pins a launch constraint (LWCR) with the binary's cdhash on the loaded job. The binary is ad hoc signed, so each `go install` changes the hash, and `kickstart` spawns against the old one. Only bootout plus bootstrap clears it. Fixed: `Start` (`cmd/serverctl/server_launchd.go`) reloads a job that has no pid, keeping the plist. A running job still shows an old exit reason, so check `state` first. Recovery on an older gx: `launchctl bootout gui/$(id -u)/com.elentok.gx.server`, then `launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.elentok.gx.server.plist`.
- **Epic stays deadlocked on its own epic-level investigate ticket after a person fixed the real pause; cancelling that ticket then leaves the epic unmerged.** A recovery verb (e.g. Start over) cancels only the paused ticket's own investigate children, not the epic-level one; if that one's launch had failed, it is the last paused ticket and gx won't recover twice (`recovery-escalated: already recovered all-paused 1 time(s)`). `gx server tickets cancel` (`server/ticketops/cancel.go` `Cancel`) never calls `CompleteRootIfDone`. Recovery: `gx server tickets cancel <project:epic/NN>`, then `gx server epics merge <project:epic>`. Not fixed as of this entry.
- **A new Design with a reused slug says "Designing" but its page shows an old "published `<slug>-impl` …" message.** An old design session (`ticket: <project:slug>`, `design: true`, worktree gone, still `idle`) from an epic archived before 156e795dd, which re-keys sessions on archive, still matches the address (`server/designs/designs.go` `liveDesignSessionExcept`, `webui/src/design/view.ts`). Opening the Design attaches to it. Recovery: find it in `~/.local/share/gx/sessions/*/meta.json`, then `gx agents remove <id> --yes`.
- **Ticket pauses `classifier-outage` "after 3 re-sends" though the last outage got no re-send.** `outageResends` (`ralphloop/lifecycle.go`) resets only at a non-outage finish check, never while the agent works, so 3 short recovered outages in one iteration use up the budget and the 4th pauses at once. Recovery: Retry (prompts the live agent with "continue"). Not fixed as of this entry.
- **After Retry on a `classifier-outage` pause the agent commits and reports finished, but the ticket stays paused and `detail.actions` offers only Retry.** `AdoptablePause` (`server/merge/latefinish.go`) adopts only zero-commit and merge-unreported late finishes. Recovery: `gx server tickets merge <addr> --json`; it closes an idle or done agent once the commits are in. It refuses `live_agent_on_tab` only for a working, blocked or unknown agent, or one with an open question. Not fixed as of this entry.
- **Every send or question Submit to an idle Codex chat fails "input would not clear"; server.log has `draft would not clear` and the logged screen shows only the dim placeholder.** `inputState` (`harness/typing.go`) walked Codex's space-padded row and undimmed footer as draft rows. Fixed in `23e878528`: a dim placeholder on the input row reads as empty. Recovery on an older server: take over the chat's terminal and type the answer.
- **A chat send or launch shows "prompt not delivered … no user record after 30s" but the agent got the prompt.** The typed slash command had a line break before its args; `LaunchedBy` did not match the transcript's space-joined form. Fixed in `e8439d5dd`.
- **Verify ticket pauses `iteration-error` "reported finished 3 times with unchecked units: <unit>" though the agent recorded that unit.** The body has an unclosed code fence (the last record-command block), so fence-aware `SetSection` appends a new `## Verified` on each `verified add`, while non-fence-aware `splitBodySections` reads only the first. Recovery: close the fence, merge the `## Verified`/`## Results` sections into one each (count of ``` lines must be even), then Retry. Not fixed as of this entry.
- **Next ticket of an epic pauses `iteration-error` "launch failed: .gx/config.json: checks: …: json: unknown field \"<x>\"; this gx may be older than the repo".** An earlier ticket of the same epic added a check config field and set it in gx's own `.gx/config.json`; the server, built from `main`, refused it when loading setup. Fixed in `7e53f883b`: loading warns about unknown keys instead. Recovery on an older server: reinstall gx from `main`, restart the server, Retry.
- **A Codex ticket pauses `session-died: agent-died-while-server-down` right after a gx restart, but its rollout keeps going and it later reports `iteration_status: finished`.** PTY recovery required the gx session UUID in the Codex command line, which a fresh Codex launch omits, so a live child was judged dead before its holder was dialed. Fixed in `3f8450c0a`. Recovery: check the original agent has exited and its commit is on the iteration branch, then Retry. Retry keeps the harness of the earlier run: to switch harness, pin `agent:` in the ticket frontmatter first.
- **Mock review pauses `mock check cannot run: … two rendered parts are named "row-<project>-<title>"`.** Two sidebar rows had the same project and title, often after a fixture seeded more same-titled chats. The measure step reads only listed parts, so it passes; updating a mock state captures the whole page, and `mockcapture/capture.js` refuses a repeated name. Fixed: a later same-named row gets `--2`, `--3` (`webui/src/page/shell/SidebarRows.tsx` `rowMockParts`). Recovery: Retry the mock review once the fix is on the epic branch.
- **Mock review pauses `mock check cannot run: … two rendered parts are named "chat-text"` (or `"chat-thumbs"`).** Every sent message in a chat used the same part name, so a chat page with two of them could not be captured. Fixed in `b47929cec`: later ones get `-2`, `-3` (`webui/src/page/design/ChatCore.tsx` `partNumbering`). Recovery: Retry the mock review once the fix is on the epic branch.
- **A mock state picked by `>> nth=N` opens a different same-titled chat from run to run (stopped shows the finished list).** A fixture chat with a `BgSeed` was backdated from the time it settled, chats settle in parallel, and `CreatedAt` is the sidebar's tie order. Fixed: `seedBgProgress` (`testutil/gxfixture/bgprogress.go`) backdates from the creation time. Recovery: Retry the check once the fix is on the epic branch.
- **A ticket pauses `session-died: … claude exited (code 0)` right after a cap stop, with `ctrl+c again to exit` on the saved screen.** The turn had ended while a background sub-agent ran: the interrupting Ctrl+C stopped it, and the clearing one quit claude because the warning used new wording or was not painted yet. Fixed in `claudeui.ExitWarning`, `Pty.clearInterrupted` (waits out the double-press window) and `ContextCap`'s `turnRunning` (an ended turn defers the stop). Recovery: Retry; the sub-agent's work is lost.
- **Mock review loops: every round says `<state> did not open` with `Unsupported token "{" while parsing css selector "answer:…"` (or `hold:`), "Keep the build" is disabled and the fix tickets are commitless.** The epic added a mock click type, and the installed gx that ran the check predated it, so it read the entry as a CSS selector. Fixed: in a gx checkout, the server's mock review and `gx tickets mock check|repair` run the gx built from that checkout. The review still uses the installed gx when that build fails or the branch lacks `gx mock review-check` (not rebased); server.log then says `the branch's gx cannot check`. Recovery: fix the branch's build or rebase it, then answer the review again. On an older server: install and restart gx from a build that has the click type first.
- **Mock review pauses `mock check cannot run: … no measured results to write`.** A listed state has an empty `parts:` list, and the checker that ran (`tickets/mockrun/run.go` `record`) has no guard for it. Fixed in `c1049c01f`, not on main yet. In a gx checkout the server's mock review runs the branch's checker, so put the guard on the epic branch, then Retry. If server.log says `the branch's gx cannot check` (build failed, or the branch is not rebased), the installed gx ran the check: fix the build or rebase. On an older server: get the guard, and any new click type the epic uses, into the installed gx, restart the server, then Retry.
