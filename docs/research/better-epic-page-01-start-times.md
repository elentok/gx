# What start times gx keeps per ticket

Ticket: gx:better-epic-page/01. Counts come from the real ticket store (read-only), taken on 2026-11-30. Code references are on `main` at `eeba8386e`.

Scope of the counts: 9,423 done tickets. 8,225 are loop tickets (implement, verify, code-review and so on) and 1,198 are Design (map) tickets. Archived epics are included (9,230 of the done tickets are in `.archive`).

## Short answer

- Nothing stores a ticket's first start in one field. `claimed_at` holds only the last claim.
- Best source for first start: the first `iteration-started` event of the ticket in its epic's `run-log.jsonl`. It exists for 6,922 of 8,225 done loop tickets (84%).
- Best fallback: `done_at` minus `elapsed_time`. It adds 896 more tickets (11%).
- Then `claimed_at` (168 more, 2%). 239 done loop tickets (3%) have no start time at all.
- The ticket log (`queue.ReadLogLenient`) has no claim or launch event. It cannot give a start time.
- Design tickets have only `claimed_at` and `done_at`. There is no other source. Take `claimed_at` as is.

## 1. Sources, what they hold and since when

### 1.1 `claimed_at` in the ticket file

- Written by `ClaimWithBase` at `ralphloop/ticketops/claim.go:38` on every claim. It also clears `done_at` (line 39).
- Also written by `StampStatusChange` (`tickets/schema/write.go:76-90`) when status moves into `claimed`. This is the path of `gx tickets set --status claimed` in a map epic. An unchanged status stamps nothing.
- Start-over (`tickets/ticketlog/startover.go:21-40`) sets status `open` and resets `elapsed_time`, session ids and cost. It leaves `claimed_at` alone. The next claim overwrites it.
- The migrator backfills missing `claimed_at` from `iteration_finished_at` or file mtime (`tickets/ticketmigrate/migrate.go:387-405`), and only for non-archived tickets (`migrate.go:56`, `:81`). Archived tickets did not get this.
- Field in the code since 2026-08-09 (`36bc12d82`). In the store, every loop ticket with `done_at` from 2026-10-06 on has it.
- Coverage, done loop tickets: 7,462 have it, 763 lack it. The 763 are old tickets with no `done_at` either (for example epics `tickets-tree` 50, `ralph-loop-recovery-e2e` 37, `no-silent-stalls` 36, `lifecycle-refactor` 28).
- Open and draft tickets: 264 open and 235 draft loop tickets, and only 1 draft holds `claimed_at`. So no live ticket that went back to open still shows a start.

### 1.2 Run log `run-log.jsonl` (one per epic, beside `ticket.md`)

- Path: `ralphloop/runlog/eventlog.go:204` (`RunLogPath`). Append-only, never rotated (no trim code in `ralphloop/runlog`). Each line has `time`, `type`, `ticket`, `address` (`eventlog.go:60-75`).
- `iteration-started` is sent when the agent is launched and the prompt goes out (`ralphloop/supervise/startprompt/startandprompt.go:254-258`, `reportStarted`). It fires on each launch, so a re-run gives a second event. Take the minimum `time` for the first start.
- `launch-timed` (`events/events.go:110-112`) carries `claimed_at`. It exists only since 2026-11-06 (`69f304bc7`). 3,672 done loop tickets have one.
- The event type exists since 2026-08-01 (`e1d2802b5`), but the store shows a gap. Done loop tickets by `done_at` day:
  - 2026-10-06: 207 of 236 have `iteration-started`.
  - 2026-10-07: 26 of 39.
  - 2026-10-08 to 2026-10-20: 0 of 875. Those run logs hold `cherry-picked` and `commitless` events but no `iteration-started`.
  - 2026-10-21 on: 99% or more (for example 10-29: 244 of 246).
- Month view (done loop tickets, by `done_at`; "run" = has `iteration-started`):

  | Period | Done | run | `claimed_at` | `launch[]` | `elapsed_time` |
  |---|---|---|---|---|---|
  | Oct 1-15 | 700 | 233 | 700 | 0 | 613 |
  | Oct 16-31 | 2,059 | 1,543 | 2,059 | 0 | 2,033 |
  | Nov 1-15 | 2,983 | 2,923 | 2,983 | 1,945 | 2,924 |
  | Nov 16-30 | 1,720 | 1,699 | 1,720 | 1,664 | 1,717 |
  | no `done_at` | 763 | 524 | 0 | 0 | 441 |

- Total: 6,922 of 8,225 done loop tickets have `iteration-started` (1,303 lack it). Of the 1,303: 1,053 sit in epics that have a run log (the Oct 8-20 gap and similar), 250 sit in epics with no run log at all.
- 144 done tickets have two or more `iteration-started` events (re-runs).
- Other events: `human-relaunch` on 53 tickets, `claim-reopened` on 3, `paused` on 315. No `claim-released` event exists in any run log.

### 1.3 `launch[]` stamps in the ticket file

- `LaunchStamp` (`tickets/schema/launch.go:8-17`) holds `claimed_at` and step timings. One entry is appended per finished launch (`server/ticketwrite/retrostamp.go:41-62`, `stampLaunch`), so a reclaimed ticket keeps all its claims. `launch[0].claimed_at` is the first claim.
- Only for runs with finished timings, and only since 2026-11-06 (`8491b1935`). 3,609 done loop tickets have it, 4,616 do not. Not a good source for older epics.

### 1.4 Ticket log `<NN>-<slug>.jsonl` (`queue.ReadLogLenient`)

- `queue.ReadLogLenient` (`server/queue/ticketviews.go:58-61`) wraps `ticketlog.ReadLog`. The log lives beside the ticket (`tickets/ticketlog/log.go:126-129`).
- Event types are only `pause.*` and `iteration.blocked` (`log.go:20-40`). There is no claim or launch event. Across the store: 312 logs, event types `pause.question` 246, `pause.answer` 200, `pause.closed` 152, `pause.repair` 130, `pause.recommend` 17, and a few more.
- Since 2026-10-22 in code (the `pause.question` event, `503a2d264`; the file `log.go` was first committed 2026-11-13). Only 277 done tickets have one (276 loop, 1 map). No open ticket has one.
- Verdict: cannot give a start time. The first pause event is later than the start.

### 1.5 Run registry `StartedAtOf`

- `server/runs/registry.go:282-292`. It returns `TrackedRun.StartedAt`, which is set at claim time (`server/sched/run.go:82`) and saved in the registry file across restarts (`registry.go:78-83`).
- It holds only runs that are tracked now. The entry is removed when the run finishes (`DeleteStarted`, `server/sched/run.go:140`, `:191`; `registry.go:605`). It has no history.
- Each claim makes a new entry, so it holds only the last claim. A relaunch inside one claim keeps `StartedAt` (`registry.go:35-38`: `LaunchedAt` resets, `StartedAt` is the earlier claim).
- Since 2026-11-04 (`09dca5760`). Good for live tickets only. Today's epic page already uses it for the Working card (`server/epics/epicdetail.go:325`, `epicsummary.go:143`).

### 1.6 `elapsed_time` and `done_at`

- `elapsed_time` is stamped at merge: seconds from the first to the last transcript time of the ticket's sessions (`ralphloop/metrics/report_metrics.go:363`, `stats.end - stats.start`). Start-over zeroes it (`startover.go:34`). It is in the code since 2026-08-02. Done loop tickets: 7,728 have it, 497 do not.
- `done_at` is stamped on the move to `done` (`write.go:88-89`) and cleared on a new claim (`claim.go:39`). Code since 2026-10-21 (`bab1e0bea`). Done loop tickets: 7,462 have it.
- Test of `done_at - elapsed_time` against the first `iteration-started`, on 6,391 tickets that have all three: the median gap is 4 seconds, 95% are within 115 seconds, 6,072 are within 2 minutes, 181 are off by more than 1 hour (long pauses, or a start-over that zeroed `elapsed_time`).
- Weakness: it needs both fields. 441 of the 763 tickets with no `done_at` do have `elapsed_time`, but no end anchor.

### 1.7 Git trailers

- `Ralph-Loop-Ticket`, `Ralph-Loop-Elapsed` on merged commits (`ralphloop/merge/trailer.go:5-14`, `ralphloop/merge/merge.go:287`). On `main`: 5,148 distinct tickets have the ticket trailer (5,651 elapsed trailers). Since 2026-08-01.
- Only commitful, merged tickets. 5,125 of 8,225 done loop tickets match; 3,100 do not (commitless, verify and similar). Of the 1,303 tickets with no `iteration-started`, 747 have a trailer.
- A trailer holds elapsed seconds, not a start time. Commit time minus elapsed would give a start, but it is a copy of `elapsed_time` and `done_at` and adds nothing. Skip it.
- The store's own git history is no help. Claims are not committed on their own: the store commits are `sync: N files` batches and `<ticket>: done`.

## 2. Design (map) tickets

- 1,198 done map tickets (grilling 853, research 241, prototype 94, implement 10).
- All 1,198 have `done_at`. 1,043 have `claimed_at`. 155 lack it (60 done in October, 95 in November): they went from `open` straight to `done`.
- None has `elapsed_time`, `launch[]`, `session_ids` or a run log. One has a ticket log event.
- They are claimed by hand with `gx tickets set --status claimed`, so `StampStatusChange` stamps `claimed_at` (`write.go:76-90`). 427 of the 1,043 have `done_at` within 1 second of `claimed_at`. The median `done_at - claimed_at` is 178 seconds.
- Hand-reclaim after `set --status open` overwrites `claimed_at` the same way. Nothing else records the first claim, so for a map ticket `claimed_at` is the only answer. No live map ticket (34 open, 8 claimed) is a counter-example to check.

## 3. Tickets that started and went back to `open`

Paths: answered, start-over, release, claim-reopened, human relaunch.

- Every path ends in a new `Claim`, which resets `claimed_at` (`claim.go:38`). `run-log.jsonl` keeps every earlier `iteration-started`. `elapsed_time` is zeroed only by start-over.
- On the 6,398 done loop tickets that have both `claimed_at` and `iteration-started`: median `claimed_at` is 4 seconds before the first `iteration-started` (claim comes just before launch). `claimed_at` is more than 60 seconds later than the first start on 504 tickets (7.9%), and more than 1 hour later on 210 (3.3%). Those are the re-claimed tickets.
- Per source after a back-to-open:
  - `claimed_at`: last claim only.
  - First `iteration-started`: first start, including a start-over life that was thrown away. Whether that counts as "first start" is a product choice.
  - Last `iteration-started` (or `claimed_at`): start of the final life.
  - `elapsed_time` and `done_at - elapsed_time`: start of the final life only after a start-over (zeroed and recounted). With an answer or release the sessions continue, so it still reaches back to the first session.
  - `launch[]`: one entry per claim; `launch[0]` is the first claim (since 2026-11-06).
  - Registry: the current claim only, and gone once the run ends.
- Right now no open or draft ticket in the store keeps a start source (only 1 draft has `claimed_at`, none has a ticket log or run-log start). The epic page will only ever sort `claimed`, `paused` and `done` tickets, so this only matters after a ticket is re-claimed.

## 4. Recommendation

Use a fallback chain for "first start", per ticket:

1. Minimum `time` of `iteration-started` events for the ticket in the epic's `run-log.jsonl` (6,922 done loop tickets).
2. Else `done_at - elapsed_time` (896 more).
3. Else `claimed_at` (168 more).
4. Else none: show no start time (239 done loop tickets, all old).

For Design tickets use `claimed_at` (1,043 of 1,198), else `done_at`. An epic page that wants to sort by the start of the final life instead should use `claimed_at`, which is correct for 92% of done loop tickets.

Caveats for whoever builds it:

- The run log is read per epic, one file read. It is cheap but is a new read on the epic page (the page reads ticket logs already).
- `iteration-started` is missing for tickets done 2026-10-07 to 2026-10-20 (the gap above), so step 2 carries that period.
- The new `launch[]` stamps will cover all tickets claimed from now on, so a later change could use `launch[0].claimed_at` and drop the run-log read. Today it covers only 44% of done loop tickets.
