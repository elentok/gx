# A fresh Design run for each map ticket

Each map ticket (grilling, research, prototype) gets its own short run. gx picks and claims the
ticket, then starts the run on that ticket's address. The run loads only what the ticket needs and
ends after it.

## How it works today

- A Design is one gx session. At a run-end line the server raises Continue, and auto-advance types
  `/clear` then `/gx-design <epic>` (`chat.ContinueAction`, sent by `Resumer.StartContinue`). The
  charting handoff restarts the session with the same `/gx-design <epic>` as its first prompt.
- So each run already starts in a new conversation. But the run itself picks and claims the ticket,
  re-reads gx-wayfinder to do it, and chains into more tickets while `--fits` passes. The context
  grows across tickets, and an idle wait on a grilling answer then misses the cache on a big context.
- The agent claims with `gx tickets set <addr> --status claimed`, which stamps `claimed_at`. Tickets
  17 and 18 went straight from open to done, so they have no `claimed_at`.
- ralph-loop claims with `ticketops.Claim` and launches its own sessions. Map tickets are not in its
  frontier (`schedule.Frontier` skips maps), so the Design Continue path is the one to extend.

## Design

- On a Design Continue (auto-advance, the Continue button, the charting handoff), the server picks
  the map ticket and claims it under the epic lock, then types `/gx-design <epic>/<id>` in place of
  `/gx-design <epic>`.
- Pick order: the ticket this session claimed last time, if it is still claimed; else the first open,
  unblocked ticket without a `## Waiting for the Person` section.
- Pick only when the map has a `## Destination`, `destination_unconfirmed` is false and
  `design_step` is not `branch` or `done`. Otherwise type `/gx-design <epic>` as today, and the skill
  runs detection.
- The session meta keeps the claimed ticket (`design_ticket`), so a run that ended without closing it
  gets it again rather than leaving an orphan claim.
- Skill: a new `gx-design/ticket.md` holds the one-ticket procedure (claim check, reads, type rules,
  record, end). SKILL.md step 3 points to it. A run resolves one map ticket and ends; it never
  chains into another map ticket. A research run may still take the other research frontier tickets
  in parallel. gx-wayfinder is read only when the answer adds, graduates or rules out tickets.

## Tasks

- [x] Find who starts per-ticket runs and how claiming works
- [x] Server: `MapEpics.ClaimDesignTicket` picks and claims the next map ticket
- [x] Server: Design Continue and the charting handoff type the ticket address; meta keeps
      `design_ticket`
- [x] Go tests for the pick rules and the typed address
- [x] Skill: `gx-design/ticket.md`; SKILL.md step 3 and "After every run" stop chaining map tickets
- [x] Update `skills/skilltext` tests
- [x] Run gx-verify in working-changes mode (all pass except the known untracked `Trace-*.json.gz`
      filesize failure)

## Stale claims

A ticket stayed `claimed` after its session exited (a crash, a stop, or a fresh Open). The pick
skipped claimed tickets, so that ticket never ran again and the Design could stall. Saving a new
session after the pick could also fail and leave a claim with no session.

- `Manager.claimHolders` reads every session meta. A session is live until its meta records
  `exited` (the session watch writes this when the holder's stream ends). It skips the picking
  session itself.
- A live session holds the ticket its `ticket` or `fix_of` names on the map. A live Design session
  on the map holds every claim, because its run may claim more than `design_ticket`.
- `nextDesignTicket` order: `prev` if it is claimed and no live session holds it, then the lowest
  claim no live session holds (skipping `## Waiting for the Person`), then the lowest open ticket.
- A failed save needs no release. Its claim has no live holder, so the next pick takes it.
- If the session list cannot be read, every claim counts as held.

- [x] Pick stale claims before open tickets; never take a live session's claim
- [x] Tests: `TestNextDesignTicket`, `TestClaimHolders`,
      `TestDesignsOpen_ReclaimsTheTicketOfAnExitedSession`, `TestDesignsOpen_ReclaimsAClaimWithNoSession`

## Not done here

- The first run that the web "Open" starts still types `/gx-design <epic>` (or the address the
  person chose). Only Continue picks.
- Not run in a real Design yet.
- A claim taken by hand (`gx tickets set --status claimed`) with no live session counts as stale.
- The charting handoff path (`restartOnWorker`) uses the same pick, but no test covers it.
- Auto-advance stops after 5 sends in a row (`MaxAutoSends`). With one ticket per run, a long
  stretch of research tickets reaches that cap sooner.
