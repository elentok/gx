# Removing an epic from the queue while a ticket runs

Map ticket `gx:multi-impl-slice-pages/04`. Read and probed at `a74c3f455`.

## Answer

The server accepts the removal. The running Agent is not touched. "Removed" only stops the claim
loop from starting more tickets of that epic. Other paths still act on the epic:

- The running ticket finishes and merges into the epic branch.
- If it was the last ticket, the epic merges into trunk (with auto-ff-merge on).
- If the running ticket fails, recovery queues an investigate ticket, and the epic is back on the
  queue.
- If trunk moved, gx forks a merge ticket and does not queue it. The epic stays at "Merging" with no
  Agent.

## Why the live refusal never fires for an epic

- `Queue.Remove` looks for a live run inside `subtree(addr)` (`server/queue/queue.go:455-473`).
- `subtree` starts from the address and adds tickets whose `Parent` is already in the set
  (`server/queue/queue.go:593-607`). No ticket has an epic address as its parent, so the set holds
  only the epic address.
- `liveIn` compares run addresses, which are ticket addresses (`server/queue/queue.go:609-617`).
- `Queue.Replace` uses the same check for the entries it drops (`server/queue/queue.go:546-554`).

Probe: `gx server queue remove demo:ready-epic` exited 0 while `demo:ready-epic/01` was claimed.

## Ticket entries

A root can also be queued by a ticket address.

- `Remove` matches the exact entry. With only `demo:mixed-epic/03` queued, removing
  `demo:mixed-epic` was refused with `not-queued`, and so was removing the running ticket's address.
- The live refusal covers only the entry's own fork subtree. Removing the done entry
  `demo:mixed-epic/03` was accepted while the list showed `07` claimed.

## What happens after an accepted removal

### The Agent and its ticket

- `Remove` only rewrites the queue file (`server/queue/queue.go:171-189`, `471`). It stops no run.
- The finish path calls `CompleteRootIfDone` and does not read the queue (`server/sched/run.go:778`).
- Probe `ready`: `01` finished, and its commit landed on branch `ready-epic`.

### Later tickets

- `ClaimNext` walks queue entries only (`server/sched/claim.go:62-93`).
- Probe `ready`: `02` stayed `frontier` after `01` was done, and the queue stayed empty.

### The last ticket

- `CompleteRootIfDone` merges any all-done epic, queued or not
  (`server/merge/epicmerge_root.go:41-62`, `196-266`).
- Probe `finishing`: the epic was removed while `02` ran. `main` then got the `02` commit, and
  `ticket.md` got `merged_at` and `completed_at`.
- One caller does check the queue: `CompleteMergedRoot`, used by ticket operations
  (`server/ticketopswire.go:55-67`). The normal finish does not go through it.

### Putting the epic back

- Recovery's investigate step adds the child ticket at the front of the queue and does not ask
  whether the root was queued (`server/recovery/investigate.go:82`).
- Probe `mixed`: removal at 08:26:56.630, ticket `07` paused at .940, and
  `demo:mixed-epic/07a` was queued at .944 and claimed. The root is queued again, so the claim loop
  can take its other ready tickets (`server/sched/claim.go:76-92`; inferred from code, the epic had
  none left to start).
- `ensureRootQueued` (`server/merge/epicmerge.go:391-404`) has three callers: the manual merge
  (`epicmerge.go:159`), the stash merge (`stashmerge.go:190`) and `EnsureQueued`, used for PR merge
  tickets and PR watching (`mergefork.go:103`, `server/prwatch.go:207`). The automatic finish of a
  local merge calls none of them.

### Trunk moved

- The finish forks a merge ticket and expects the root to be queued still
  (`server/merge/epicmerge_root.go:219-225`). Nothing queues it.
- Probe `finishing` with one commit added to `main`: ticket `03` was `frontier`, the queue was empty,
  and the epic card read "Merging...".

### Server views

- `gx server snapshot --json` had `epics: []` and `pending: []` while `01` still ran. The epic
  summaries come from queue items only (`server/epics/epicsummary.go:20-33`). The ticket and its
  session stayed listed.

## The web afterwards

Probe `ready`, epic `demo:ready-epic`:

| Moment | Epics card and sidebar | Epic page |
| --- | --- | --- |
| Removed, `01` running | "Implementing" | "Running", row `01` running, a Queue button |
| `01` done | sidebar "Not started" | "Not queued", 1/2, `02` ready, View diff, Queue |

- Pressing Queue after `01` was done started `02`, which finished.
- The server offers Queue while the epic has an open ticket
  (`server/queue/queue.go:115-122`). With only the last ticket running there is no open ticket, so
  there is no way to queue it again until one exists (from code).
- With the forked merge ticket stuck, the epic page showed "Merging" and a Queue button.
- The web has no remove action. `/v1/queue/remove` has no `Web` flag (`server/queue/routes.go:24`).

## Not probed

- A server restart with a removed epic's Agent still running.
- A claim that races the removal. `ClaimNext` reads a copy of the queue and then claims
  (`server/sched/claim.go:68-92`), and the claim does not take the queue lock. A removal between the
  two should still let one claim through (inferred from code).

## For the decision (ticket 05)

The cause is that "is this root queued" is decided by the exact entry in `Remove`, while a root is
the unit the scheduler runs. A clean fix has these parts, whatever the answer on running work:

- Removing an epic address drops every entry of the root (`RemoveRoot` already does this,
  `server/queue/rootref.go:37-40`), and the live check looks at all runs of the root. `Replace`
  shares the check.
- If the answer is "refuse": that root-wide check is enough for working Agents. An Agent that asked a
  question keeps its run (`server/sched/run.go`, `keepRun`), so it would also block removal unless
  the rule says otherwise. The claim and the removal should also share one lock, so that a claim cannot slip
  in between the check and the write.
- If the answer is "let it finish": the queue state must be honoured where gx acts on its own, which
  is the merge to trunk, recovery's investigate enqueue and the merge ticket fork.

## Probe commands

Set `WT` to the repo worktree and `S` to an empty scratch folder. Build once with
`gx brief web-build`. Start each fixture as a background shell call from `$WT`, wait for the env
file to hold `GXF_PID`, then `source` it before each `gx` call. Stop with
`go run ./testutil/gxfixture stop <scenario>`.

Remove while running, then queue again:

```
go run ./testutil/gxfixture --hold --env ready > $S/ready.env
source $S/ready.env
$GXF_GX server queue add demo:ready-epic
go run ./testutil/gxfixture open ready
$GXF_GX server queue remove demo:ready-epic
$GXF_GX server queue items
$GXF_GX server queue list
$GXF_GX server snapshot --json
playwright-cli -s=$GXF_BROWSER_SESSION goto "$GXF_WEB_URL#/e/demo:ready-epic"
playwright-cli -s=$GXF_BROWSER_SESSION snapshot
rm "$GXF_HOLD_FILE"
git -C "$GXF_REPO" log --oneline --all --graph
# then click the Queue button on the epic page
```

Last ticket (the scenario queues the epic itself):

```
go run ./testutil/gxfixture --hold --env finishing > $S/fin.env
source $S/fin.env
$GXF_GX server queue remove demo:finishing-epic    # once 02 is claimed
rm "$GXF_HOLD_FILE"
git -C "$GXF_REPO" log --oneline --graph main
rg "merged_at|completed_at" "$XDG_DATA_HOME/gx/tickets/demo/finishing-epic/ticket.md"
```

Trunk moved: the same, with this before the `rm`:

```
git -C "$GXF_REPO" commit --allow-empty -m "trunk moves"
```

Ticket entry (`--hold` did not keep these workers running, so check the list right before each
removal):

```
go run ./testutil/gxfixture --hold --env mixed > $S/mix.env
source $S/mix.env
$GXF_GX server queue add demo:mixed-epic/03
$GXF_GX server queue list                          # wait for 07 claimed
$GXF_GX server queue remove demo:mixed-epic/02
$GXF_GX server queue remove demo:mixed-epic
$GXF_GX server queue remove demo:mixed-epic/03
$GXF_GX server queue items
```

Recovery puts the epic back:

```
go run ./testutil/gxfixture --env mixed > $S/mix2.env
source $S/mix2.env
LOG="$XDG_DATA_HOME/gx/tickets/demo/mixed-epic/run-log.jsonl"
$GXF_GX server queue add demo:mixed-epic && until rg -q '"type":"deps-installed","ticket":"07"' "$LOG"; do sleep 0.05; done; $GXF_GX server queue remove demo:mixed-epic; date +%H:%M:%S.%N; $GXF_GX server queue items
$GXF_GX server queue items                         # after 07a appears in queue list
rg "paused|recovery-applied" "$LOG"
rg enqueued_at "$GXF_STATE_DIR/queue.json"
```
