# Mock-check approvals: implement-session signal and answer matching

Ticket gx:mock-check-gate/09, from ticket 03's decision (`## Mock approvals` lines enter before the build
through a ticket-writer command, or during the build from a Person's answer to `gx tickets ask`).
All file:line references are at commit 31d4e03ad. No live commands were run; every claim comes from reading source.

## Summary

- Q1: no single env var says "this is the implement session of ticket X". The one signal that is both
  reliable and ticket-specific is the server's run registry (`Registry.Tracked(address)`), which an agent
  cannot edit from inside its session. A caller-side check on the agent's native session id is a useful second layer.
- Q2: a question can NOT carry a difference key today (the `gx-question` block rejects unknown keys), and the
  answer event does not echo the block. It echoes only the question's `seq`. Matching must go through the
  question `seq`, with the difference key stored in the question's own log line.
- Recommended: server-side approve verbs that read the log and the registry. See the two Recommendation sections.

## Q1 facts: how gx identifies sessions

### Env vars at launch

- A ralph-loop implement launch builds its env in `agentEnv` (server/sched/launch.go:151-160): the project launch
  variables plus `GX_AGENT=<claude|codex>` (server/projects/env.go:25). It adds `GX_INVESTIGATE_TICKET=<addr>` only for
  investigate tickets (launch.go:153-155). It sets NO ticket address for an implement ticket and no `GX_AGENT_SESSION`.
- `GX_AGENT_SESSION` is passed to the holder only by `gx-session` (cmd/agent/agent.go:93, nativerunner/holder/holder.go:50-51,189-190).
  The only caller that passes `--gx-session` is the plain/design session launcher (server/sessions/sessions.go:404).
  The ralph-loop PTY launcher builds the holder args without it (nativerunner/pty_launch.go:544-550). So:
  - `GX_AGENT_SESSION` set  => a person's plain session or a gx-design session (a "session" in the Sessions registry).
  - `GX_AGENT` set, `GX_AGENT_SESSION` unset => a ralph-loop run of some ticket (implement, verify, investigate, evolve, judge...).
  - `GX_AGENT` is per run kind, not per ticket type: it cannot tell implement from verify, and carries no ticket address.
- Users cannot set any `GX_*` name through launch variables: names that start with `GX_` are refused (config/agentenv/agentenv.go:70-71).
  `CLAUDE_CODE_SESSION_ID` and `CODEX_THREAD_ID` are refused too (agentenv.go:41-42).
- Inside the agent's own shell, any env var can be unset or exported to another value. gx does not defend against that: for
  example `withoutGXAgentVars` removes `GX_AGENT_SESSION` for its own purposes (commandlist/claude.go:133-139).

### Native session id (set by Claude/Codex, not by gx)

- `agentsession.Detect` reads `CLAUDE_CODE_SESSION_ID` or `CODEX_THREAD_ID` (cmd/agentsession/agentsession.go:20-21, 55-82).
  `gx tickets summary add` already uses it to name the writer (cmd/tickets/tickets_summary.go:119-123, 155-161).
  The detection returns `ErrNone` when neither is set (agentsession.go:26, 64).
- gx writes every implement session's native id into the ticket's frontmatter `session_ids`:
  `AppendSessionID` (ralphloop/ticketops/claim.go:136-146), called for the live session by `RecordLiveSession`
  (ralphloop/supervise/recordlivesession.go:25-38). `start-over` clears it (tickets/ticketlog/startover.go:31).
  So "caller's native session id is in the target ticket's `session_ids`" names the same ticket and the same run,
  but only after gx recorded the id (a short window after launch has none) and only while the agent keeps its env.

### Server-side registries

- The run registry `Registry.Tracked(address)` returns the live (or launching) run of a ticket (server/runs/registry.go:452-457).
  `TrackedRun` carries the ticket path, `Cwd`, `StartedAt` and the runner `Session` (registry.go:80-92). `Ops.Answer` already
  uses it to find the live agent (server/ticketops/answer.go:164). It is server state: no agent env or file edit changes it.
- Queue agent rows are built from the registry with `Queue: true` and `Ticket: t.Address` (server/queue/queueagents.go:41-52, 94-108), id from
  `AgentID(address)` (queueagents.go:22-28). They are rows the server shows, not something the agent's CLI can look itself up in
  (it has no `GX_AGENT_SESSION` to ask with).
- Plain and design sessions are in the Sessions registry. `gx agent link <ticket>` sets `Ticket` on the session and sets `Flow=design` when the
  ticket is on a map epic (server/sessions/sessionlink.go:43-69, cmd/agent/agents.go:258-271). `gx agent step` stores the Design step
  (sessionlink.go:77-100, cmd/agent/agents.go:337-351). Both are called by skills (skills/gx-design/SKILL.md, skills/gx-initiative/SKILL.md)
  and both do nothing outside a gx session (cmd/agent/agents.go:273-274, 353-354). They are voluntary reports, so the absence of a link says nothing.
  A gx-to-tickets or plain session may never call them.
- Ticket status is no signal: any agent can run `gx tickets set <addr> --status ...` (cmd/tickets/tickets_set.go:188).
- Precedent for "an agent says which ticket it is": the investigate agent. `GX_INVESTIGATE_TICKET` becomes the header `X-Gx-Investigate`
  (apiclient/client.go:66-72, server/wire/origin.go:12-18); the server reads it only on the non-web mux (server/queue/queue.go:806-809)
  and "verbs that honour it verify the ticket" (server/queue/queue.go:45-47). Spoofable by any caller with the env, so the server re-checks.
- The finish guard also reads the iteration worktree by branch name, not by the caller's cwd
  (cmd/tickets/tickets_finish_guard.go:72-76, ralphloop/worktree/labels.go:109-111). The cwd of the agent is its worktree
  (`TrackedRun.Cwd`, registry.go:89), but the ticket files live outside it, and an agent can `cd`.

### Verdict per signal

| Signal | Says implement session? | Says which ticket? | Agent can spoof/unset? |
|---|---|---|---|
| `GX_AGENT` set, `GX_AGENT_SESSION` unset | ralph-loop run (any ticket type) | no | yes (`unset`) |
| `GX_AGENT_SESSION` set | opposite: plain/design session | no (session id only) | yes |
| `CLAUDE_CODE_SESSION_ID`/`CODEX_THREAD_ID` in target `session_ids` | yes, same run | yes (via the target ticket) | yes (unset gives `ErrNone`, which is "cannot tell") |
| Registry `Tracked(target)` | yes, a live run exists | yes (key is the address) | no (server state) |
| `gx agent link`/`step` | design session only, voluntary | map ticket only | n/a |
| cwd | weak | via worktree path | yes (`cd`) |

## Recommendation Q1

Design: make the before-the-build command a server verb (like `ask` and `answer`, over the socket) and refuse on server facts.

1. Primary check, unspoofable: refuse when `Registry.Tracked(<target ticket>)` has a run (live, launching or waiting). This blocks the
   same-ticket case for every caller, including an agent that unset its env. A ticket-writing session works on tickets with no run;
   a person who wants to add a line to a ticket mid-build uses the during-build path (answer-based).
2. Caller-side second layer, cheap and honest-path: the CLI sends the caller's native id (`agentsession.Detect`). The server refuses when
   that id equals any tracked run's native session id (`TrackedRun.Session`) or appears in any ticket's `session_ids` that is currently
   tracked. This also covers "an implement session of ticket A edits ticket B", which the primary check misses.
   `ErrNone` is not a refusal: it means "cannot tell", not "plain session". Say so in the refusal text so nobody reads it as proof.
3. A refusal reads: `refused: <addr> is being built (run live); add mock approvals before the build, or answer the agent's question`.
   Use a typed reason (like `ReasonNotPaused`) so the web UI and `--json` can show it.
4. Fallback when the registry has no record (a run lost across a server restart, or the server is down so the verb cannot check):
   the ticket's `claimed` status is no help, because an agent can change it (`gx tickets set --status`). Use the env as a last resort:
   refuse when `GX_AGENT` is set and `GX_AGENT_SESSION` is not (a ralph-loop run), allow otherwise. An agent can unset it, so say in the
   docs that this layer stops honest mistakes only. The residual hole is a hand-written ticket-file edit, which no command-level check
   can close: write a log event as provenance (see Q2) and let the finish check require both the line and the event.
5. Do not add a new env var such as `GX_IMPLEMENT_TICKET`. It would be spoofable like the existing ones and add a second place that must
   stay in sync with the registry. The investigate precedent already re-verifies server-side; follow it with the registry as the truth.

## Q2 facts: how `gx tickets ask` stores questions and answers

- CLI: `gx tickets ask <project:epic/NN> --body -` takes a body with `## Question` and `## Handoff` (cmd/serverapi/tickets_ask.go:19-53).
  It has no structured flags. `gx tickets answer <addr> [--choice] [--note] [--body]` is the Person's reply (tickets_ask.go:107-142).
- Server: `Ops.Ask` parses strictly, then appends one `pause.question` event with `By: "agent"`, `Summary`, `Text` (detail), `Block` (the raw
  `gx-question` YAML) and `Handoff` (server/ticketops/ask.go:19-41). It sets no `Session` field on the event.
  The ticket gets `iteration_status: asking` (ask.go:48-53). An open question blocks a second ask (ask.go:36-44).
- Log: `<NN-slug>.jsonl` beside the ticket, one `LogEvent` per line, `seq` assigned as last seq + 1 under the ticket lock
  (tickets/ticketlog/log.go:146-238). Fields: `seq`, `ts`, `type`, `by`, `session`, `summary`, `text`, `block`, `handoff`; for answers
  `question` (the seq of the round), `source`, `choice`, `note`, `huh`, `how` (log.go:87-125).
- The question's structured part is the `gx-question` YAML block with exactly these keys: `type`, `yes`, `no`, `options` (id, label, consequence),
  `recommended`, `links` (tickets/ticketlog/question.go:25-71). It is decoded with `KnownFields(true)` (question.go:183), so a block with an
  extra key such as `difference:` is refused today (`invalid gx-question YAML`). A question has no free metadata field.
- The question's id is its log `seq` (a round is a pause.question/pause.repair event and the event that names its seq in `question`)
  (log.go:439-459; `PauseRound`, `Rounds`, `OpenQuestion`, log.go:420-482).
- Answer: `Ops.Answer` validates against the open question (server/ticketops/answer.go:63-109, 135-153) and writes
  `pause.answer{source, how: answer, question: <seq>, choice, note, huh}` (answer.go:195-201). Details that matter:
  - yes-no questions take `yes` or `no`; options questions take one of the option ids; a free-text question puts the text in `text`, not `choice` (answer.go:85-98, 196-198).
  - A choice question may be answered by a note alone: `choice` is then empty (answer.go:99-103).
  - "Huh?" writes `huh: true` and an empty choice (answer.go:66-77, 199-201).
  - The answer event does not copy the question's block or summary. It names the round only by `question: <seq>`. A reader has to join it to the question event.
  - A round can also end with `pause.closed` (resume, cancel, auto, start-over) and no answer (log.go:47-64, 336-355; AllRounds, log.go:450).
- Who answered: `source` is `web` on the web mux (a client cannot claim it), `tui` when the header says so, else `cli`
  (server/wire/reqorigin/reqorigin.go:12-21, server/queue/queue.go:805). The CLI answer needs no state token (queue.go:785, 801). Nothing checks that
  the caller is a Person: a ticket agent can run `gx tickets answer` on its own question with `source: cli` (answer.go has no caller check).
- A restart or crash leaves the answer in the log; the agent gets it on the next claim (skills/gx-local-tracker.md:279-298).

## Recommendation Q2

Matching rule: the approve verb takes the difference and the question seq, and joins the log itself. It never trusts text typed by the agent.

1. Ask side. Add an optional `difference` string to the `gx-question` block (struct `questionBlock`, question.go:63-71, and `Question`, question.go:45-55),
   or a `--difference "<part> <property>"` flag on `gx tickets ask` that writes it. The ask verb stores it in the event's existing `block`, so it
   needs no log-schema change (ask.go:33). Require `type: yes-no` or an `options` question with an `approve` option. Refuse the ask when the difference is not
   a named difference of the ticket's mock `fail` (the check output the gate reads), so the question text and the key cannot drift.
2. Answer side. `gx tickets approve-mock <addr> --question <seq>` (name open) does, under the ticket lock (`AppendLogFrom`-style, log.go:168-172):
   1. Find the `pause.question` with that `seq`; read its block with `QuestionOfEvent` (question.go:108-118). Refuse if it has no `difference` key.
   2. Find its round end (`AllRounds`, log.go:442-459). Refuse unless the end is a `pause.answer` with `huh` false.
   3. Accept only an approving choice: `yes` on a yes-no question, or the option id the ask named as approving (a fixed id such as `approve`).
      Do not accept a note-only answer (empty `choice`, answer.go:99-103).
   4. Refuse a `source` that is not a Person's: accept `web` and `tui`; for `cli` decide (see risk below).
   5. Refuse when the same `seq` already backs a line in `## Mock approvals`, so one answer approves one difference.
   6. Write the line (difference key, "approved by the Person in question <seq>", the answer's `ts`) and append a log event (for example
      `mock.approved{question: <seq>}`) as provenance in the same step.
3. Refusals (typed, same shape as the others in server/wire): `no-matching-answer` ("question <seq> has no answer yet"), `answer-not-approval`
   ("the Person answered no" or "answered with a note only"), `question-has-no-difference`, `already-used`. Each names the question and says what to do next.
4. A Person's "no": the approve verb refuses and writes nothing. The agent's next step is to fix the difference or leave the mock `fail` unfixed
   with no line, so the finish check keeps failing. The agent may ask a new question about a different difference, never repeat the same one for the
   same difference: refuse a second `ask` with the same `difference` when the earlier round was answered `no` (the ask verb sees the log, ask.go:36-44).
   A "no" never produces a log event of its own beyond the answer already there.
5. Risk to decide: the CLI answer path is open to an agent in the same session (`source: cli`). Recommended: for approvals count only `web` and `tui`
   answers, because the web UI is the primary place to answer; a Person who prefers the CLI loses nothing the web UI cannot do. The tradeoff is that
   `gx tickets answer` from the CLI no longer approves a mock difference. `tui` is a client-set header (reqorigin.go:16), but forging it takes a
   hand-built socket request, not an env var. A stricter option, refusing the `answer` verb itself when the caller has `GX_AGENT` set,
   would cover the same hole and is the same unspoofable-or-not as Q1's second layer.
6. Alternative if no change to the `gx-question` schema is wanted: keep the difference in the question's `## Question` detail text and map the
   key by an option id (`approve-<n>`, where `<n>` is the difference's index in the fail list). It works with today's strict parser, but the key is
   then free text the ask verb cannot check, so prefer step 1.

## Open points for the ticket

- Which of the two Q1 layers ships first. The registry check alone covers the stated rule ("refuse inside the implement session of that same ticket").
  The caller-id layer adds the cross-ticket case and is cheap because `agentsession.Detect` already exists.
- Whether the during-build approve verb should also write the provenance event, so the finish check reads the event and the line, not the line alone.
- A file edit by the agent can still forge a `## Mock approvals` line. Neither verb stops that. Only a finish check that cross-checks the log
  event (and the log file is also writable) raises the cost. The ticket should say the guard stops honest mistakes, not a hostile agent.
