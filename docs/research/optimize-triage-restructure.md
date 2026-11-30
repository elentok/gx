# Triage restructure: should the steps change?

Question from the person: look at the whole triage flow. Would a different set of steps give
something better than a cheaper version of Verify, Route, Questions and Write?

Method: saved data only. No model session ran. Sources are the seven Triage records under
`~/.local/share/gx/tickets/gx/.triage/`, the open and archived follow-ups, the ready epics in
`.archive/follow-ups-2026-*`, the step token profile (branch
`research/optimize-triage-step-token-profile`), `triage-verification-cost.md` (worktree
`triage-cost-research-worktree`) and the reports of tickets 04, 05 and 10. Prices are Claude list
prices as in those reports: $2 per million uncached input, $2.50 five-minute cache write, $4 one-hour
cache write, $0.10 cache read, $10 output. Every number is marked **measured** or **estimate**.

## Correction (2026-11-30, from the Batch build benchmark)

The build costs below come from stored `actual_cost` stamps. gx summed every transcript line until
commit `9bbeaab42` (November 28), so those stamps are too high. The 134 implement tickets of
`follow-ups-2026-11-27` cost $76 at this report's prices, not $442. Triage ($64) is about 46% of
triage plus build for that batch, not 13%. The other build costs and the commitless run price
($0.27 to $0.49) are too high too and were not recomputed. Scripts:
[optimize-triage-12](optimize-triage-12/).

## Short answer

- Triage is about 13% of what a follow-up costs until it is built. Implementation is the rest. A
  triage change that adds tickets or makes tickets harder to build can cost more than it saves.
- The planned design (decisions 02 to 10) cuts Verify by 30 to 50%, but its Write workers cost 2 to
  2.5 times today's writers and wrote 1.7 times as many tickets. Per follow-up it is about break-even
  with today, not cheaper.
- Verify pays for itself only where closes are common. Half of the follow-ups come from code review
  and retros, and Verify closes only 7 to 8% of those.
- The written ticket has no visible effect on how much a ticket costs to build. Ready epics built
  from raw follow-up bodies cost the same to implement as those written by `gx-to-tickets`.
- Recommendation: two lanes by producer, and no model writing step. Details at the end.

## Today's flow

```
filing agent ──> follow-ups epic (about 48 a day)
                    │  every 3 to 5 days, 157 to 202 rows
                    v
Verify:   coordinator session + one subagent per row (about 8 at a time)
Route:    chat session reads verdicts, dedupes, routes, groups
Questions: up to 3 rounds of 6 questions, then one approval
Write:    row loop (moves, closes) + gx-to-tickets publish with 3 to 6 long writer subagents
                    v
ready epic ──> ralph-loop builds about 130 tickets in 2 to 30 hours
```

### Where the cost is (measured, November 26 to 27 run, 185 rows, 125 ready)

Token counts are from the step token profile. Dollars are my arithmetic at list price, with the
coordinator writing one-hour cache and subagents five-minute cache (all Sonnet).

| Step | Who | Cache writes | Cache reads | Output | List price | Per row |
| --- | --- | --- | --- | --- | --- | --- |
| Verify | coordinator | 0.46M | 42.3M | 100K | $7.07 | |
| Verify | 185 workers | 7.86M | 59.2M | 509K | $30.66 | |
| Route | main | 0.12M | 1.8M | 18K | $0.84 | |
| Questions | main | 0.30M | 4.1M | 34K | $1.95 | |
| Write | main | 0.17M | 6.7M | 31K | $1.66 | |
| Write | 6 writers | 2.69M | 104.5M | 454K | $21.71 | $0.174 per ready row |
| **Total** | | 11.6M | 218.6M | 1.15M | **$63.89** | **$0.345** |

- Verify is 59% of the price, Write 37%, Route and Questions 4%.
- The November 29 Verify cost more: workers $39.6 and coordinator $7.5 for 167 workers, so $0.24 to
  $0.28 per row. Today's fair total is therefore $0.35 to $0.41 per follow-up.
- November 21 to 22, same arithmetic: about $33 for 157 rows, $0.21 per row.

### What happens after triage (measured)

| Ready epic | Implement tickets | Median list cost per ticket | Sum | Cancelled |
| --- | --- | --- | --- | --- |
| follow-ups-2026-11-16 | 129 | $0.81 | $135 | 0 |
| follow-ups-20261121 | 135 | $1.06 | $213 | 0 |
| follow-ups-2026-11-27 | 134 | $2.31 | $442 | 3 |

- From the `actual_cost` field of each ticket.
- Triage of the November 26 batch ($64) is 13% of triage plus build ($64 + $442). November 21 gives
  the same share.
- Almost every written ticket is built. Since November 4, ready epics cancelled fewer than 3% of
  their tickets.
- A commitless implement run (the agent finds nothing to change) costs a median $0.27 and a mean
  $0.49 (42 runs). Other implement runs: median $1.08, mean $1.78 (558 runs).

### What the person does (measured, four records with rounds)

- 60 questions asked in total, about 18 per run. 43 took the recommended answer (72%). 11 were free
  text or another option. 6 are still open in the live record.
- Rows with a person question: 57 of 743 (7.7%).
- Self-decided answers per run: 39, 78, 105 and 421. The person objected to none of them.
- No routing correction in the last four records (the `person` field is empty on every row).
- Free-text answers carry real design input (for example rows 734, 758 and 822 on November 26).
  This is the part of Questions with clear value.

### What Verify finds (measured, 743 rows of the last four records)

| Outcome | Rows | Share |
| --- | --- | --- |
| ready (implement) | 523 | 70% |
| close (fixed or obsolete) | 127 | 17% |
| merge (duplicate) | 15 | 2% |
| backlog | 78 | 10.5% |

Split by who filed the follow-up. Producer is a keyword match on the `## Source` section, so it is
rough.

| Producer | Rows | Close or merge | Backlog | Rows with a person question |
| --- | --- | --- | --- | --- |
| retro | 190 | 7% | 28 | 28 |
| code review | 184 | 8% | 9 | 11 |
| other | 122 | 13% | 12 | 8 |
| check (gx check, CI) | 103 | 46% | 15 | 0 |
| implement | 37 | 35% | 1 | 0 |
| no Source found | 26 | 73% | 1 | 0 |
| verify-epic, design, investigate, triage, ralph-loop, flake | 81 | 11 to 67% | 13 | 9 |

- The archive agrees: since November 12, code-review follow-ups were closed 6% of the time and
  retro follow-ups 12%, against 65% for check follow-ups.
- Closes happen fast. The median follow-up closed as `fixed` was 1.5 days old, a duplicate 0.5 days.
  Other work fixes them while they wait.
- Only 30 of 759 follow-ups filed since November 12 have an `Open questions` section. Questions come
  from Verify workers, not from filers.

### Is the written ticket worth it? (measured, confounded)

Ready epics up to November 12 moved the follow-up body as is, with Verify evidence and answers.
From November 12-2 on, `gx-to-tickets` writers rewrote them.

| Ready epic | Body | Implement tickets | Median list cost | Forks | Commitless | Follow-ups that cite the epic, per ticket |
| --- | --- | --- | --- | --- | --- | --- |
| 11-04 | raw | 21 | $0.72 | 0 | 0 | 0.00 |
| 11-09 | raw | 75 | $0.81 | 5 | 6 | 0.00 |
| 11-12 | raw | 127 | $0.88 | 18 | 12 | 0.24 |
| 11-16 | written | 129 | $0.81 | 6 | 14 | 0.12 |
| 11-21 | written | 135 | $1.06 | 7 | 7 | 0.21 |
| 11-27 | written | 134 | $2.31 | 5 | 3 | 0.25 |

- Build cost shows no gain from written tickets. The November 27 jump has another cause, not found.
- Written tickets fork less (about 5% against 14% on November 12). That is the one visible benefit.
- Many things changed between these dates (skills, models, code size). Read this as "no strong
  effect", not as proof.

### Does the planned design meet its target? (estimate from measured parts)

| Part | Per follow-up | Basis |
| --- | --- | --- |
| Grouping pass | about $0.002 | 45.5K input, 22K output for 232 rows (ticket 02) |
| Verify, groups of 4, facts, five-minute cache | $0.144 | $0.164 measured at one-hour cache, minus 28.6K writes at $1.50, plus 19% for facts (tickets 05, 10) |
| Route and Questions chat | $0.01 to $0.02 | today's $0.015 |
| Write workers | $0.23 to $0.33 | $0.335 (group 4) to $0.470 (group 2) per ready row, times 70% ready (ticket 10) |
| **Total** | **$0.39 to $0.49** | today: $0.35 to $0.41 |

- Verify gets 30 to 50% cheaper. Write gets 2 to 2.5 times dearer, because today's writers share one
  context over about 22 tickets and spend mostly on cheap cache reads.
- New writers made 21 to 23 tickets from 12 rows where today's made 13. That is 0.67 to 0.83 extra
  implement runs per ready row. At the commitless floor of $0.27 a run, that adds at least $0.18 to
  $0.22 per ready row in build cost (estimate). At the median build cost it adds $0.70 to $1.90.

## Structures

Each structure below changes which steps exist, not only how one step runs. The baseline for savings is
today's $0.35 to $0.41 per follow-up.

### 1. Sort and ship: the implementer verifies

```
filing (unchanged)
  v
Sort: one light-tier call over all new rows (title, Source, Problem, Suggested fix)
      returns duplicate pairs, backlog picks, rows that need the person
  v
web card: duplicates, backlog picks, filed questions, approve
  v
gx code moves ready rows as is (body + answers), adds a default size
  v
gx-implement with a "check first" rule: still a problem? if not, close commitless with evidence
```

Cost per follow-up (estimate):
- Sort: about 400 input and 100 output tokens per row, $0.002 to $0.005 even at Sonnet prices.
- Questions chat: $0.01 to $0.02.
- Closes found by the implementer: 19% of rows (measured) times $0.27 to $0.49 (measured commitless
  run) = $0.05 to $0.09.
- Build cost change from raw bodies: assumed 0. History shows no gap, but the data is confounded.
- **Total $0.07 to $0.12, about 70 to 80% below today.**

Risks:
- Most person questions disappear. Verify raised 158 questions per run, 18 reached the person, and
  filers rarely write questions. The implementer can use `gx tickets ask`, but no ready-epic ticket
  has used it, so that path is untested at this scale. Questions would arrive one by one while the
  queue runs.
- Backlog routing (10.5% of rows) is decided from text only. A row that needs a design decision may
  get built without one.
- Two duplicates can be built in parallel and conflict. Merges are only 2% of rows, and filing already
  dedupes.
- Closes no longer pass the person before they happen. The person never objected to a close so far,
  and archived rows can be restored.
- Ready tickets lose sizes. Publish checks and the 45K grouping use them. Grouping is rare: only 4
  finished follow-up tickets came from groups (ticket 04).

Decisions it reverses:
- 06 (Verify loop in gx).
- 05 (Verify group size).
- 04 (rubric and ratios).
- 07 (Write workers and writer rules).
- 10 (Write group size).
- 09 (the MCP submit tools become unneeded).
- Charting: "the compact sizing rubric is part of the design".
- GLOSSARY "Triage": "each follow-up is checked against the code".

Cheapest test:
- Take 16 rows of the November 26 Triage: 8 it closed (spread over producers) and 8 relevant ones.
- Run `gx-implement` with the check-first rule in disposable worktrees at that Triage's source commit.
- Pass: 7 of 8 closes made with evidence, closed rows cost at most $0.50 each, and relevant rows cost
  within 20% of their historical runs.
- About $15 to $25 Claude list. Needs the person's approval.

### 2. Verdict at filing time, continuous inbox, no batch Triage

```
filing agent (has the code in context) also returns: files, area, destination,
  estimate, tagged questions with a default
  v
gx code: dedupe (exists), producer and freshness rules
  ├─ needs the person ──> standing web inbox, one card per follow-up as it arrives
  └─ ready ──> rolling ready epic that gx opens once a day
                before a row runs: if cited files changed since filing, or the producer
                closes often, one grouped Verify worker re-checks it
```

Cost per follow-up (estimate):
- Filer: 1K to 2K extra output plus a few cache reads, $0.02 to $0.05.
- Re-check Verify on 50 to 60% of rows (measured: 21 to 39% of rows had no change in their cited or
  fix files) at $0.144 = $0.07 to $0.09.
- No Write step. The filed body is the ticket.
- **Total $0.10 to $0.14, about 65 to 75% below today.**

Risks:
- Filers are agents in the middle of other work. Extra fields grow their context and can distract
  them. Codex filers at low effort give rough sizes: only 45% fall within range after the ratio
  (ticket 04).
- The freshness rule leaks. Rows whose files did not change still held 7, 10 and 6 of the closes in
  three runs (15 to 45% of each run's closes).
- Fast promotion races with other work. The median `fixed` close came 1.5 days after filing, so
  some rows get built twice.
- The person loses the single approval before anything is written.

UX gain:
- No 200-row batch and no three-round session.
- A fix runs within about a day, instead of waiting 2.7 days (median) plus a long Questions wait.
  The November 26 Triage took about 22 hours from start to Write.

Decisions it reverses:
- Triage as one batch run (GLOSSARY).
- 06 (wait at Verify, Route starts by itself).
- The Questions round limits.
- The final approval.
- 02 (the filer gives the area).
- 07 and 10.

Cheapest test:
- Add the fields to `gx-follow-up` for one week (prompt change only, about $0.03 per filing).
- Let the next normal Triage verify those rows as today.
- Compare the filer's verdict, destination, files and size with Verify's on the same rows.
- No extra sessions.

### 3. One Prepare worker: verify and write in the same context

```
grouping pass ──> Prepare worker per group of up to 4:
                    verifies each row, and for each ready-bound row writes the ticket
                    with its own recommended answers
  v
gx saves verdicts and drafts; chat session routes and asks (from the record)
  v
person answers ──> gx writes each answer into the ticket's Decisions (code)
                   a row whose answer differs from the recommendation gets one small redraft worker
  v
gx publishes
```

Cost per follow-up (estimate):
- Verify with facts: $0.144.
- Writing while the code is still in context: $0.06 to $0.13 per ready row. Output at 3.6K to 7.4K
  per ticket costs $0.04 to $0.07. The worker needs few new cache writes, because it already read the
  code.
- Times 70% ready: $0.04 to $0.09.
- Chat: $0.015.
- Redrafts: about 18% of asked questions differ (measured). That is 2 to 5 rows per run at about
  $0.30, under $0.01 per follow-up.
- **Total $0.21 to $0.26, about 35 to 45% below the planned design and 25 to 40% below today.**

Risks:
- Drafts for rows that Route later merges or the person moves are wasted. That is about 2% plus rare
  overrides.
- Longer workers. A failed worker loses up to 4 verdicts and their drafts.
- Codex wrote worse tickets at group 4 (7 of 12 accepted).
- The split rule must be fixed first, or ticket count still grows.

Decisions it reverses:
- 07 (separate Write workers that start from saved Verify facts).
- 10 (Write group size, and the separate facts field).

It keeps 02 to 06, 08 and 09, the person's approval, and the step names.

Cheapest test:
- Reuse ticket 10's 12 frozen rows and driver at `a14715b07`.
- Run 3 Claude Prepare workers (groups of 4) with the writer rules and a split cap.
- Compare with Verify plus Write group 4 ($0.138 plus $0.335 per row), using the same blind judge.
- About $4 workers plus $6 judges.

### 4. Keep the steps, change the session shape

```
same steps as the planned design, but:
Verify: gx-driven grouped workers (02 to 06, as decided)
Write:  one long gx-driven writer session per 15 to 25 ready rows, fed by gx,
        short writer rules, like today's writers
```

Cost per follow-up (estimate):
- Verify $0.144, chat $0.015.
- Write at today's measured $0.174 to $0.185 per ready row, times 70% = $0.12 to $0.13.
- **Total about $0.28, about 20 to 30% below today and 30 to 40% below the planned design.**

Why the shape matters (measured):
- Today's writers spent 823K cache reads and 21K cache writes per ticket.
- New Write workers spent 364K to 459K reads, but 32K to 56K writes and 7K to 11K output per ticket.
  Cache writes and output cost 25 to 100 times as much as reads.
- Long sessions do not help Verify the same way. Each turn re-reads the growing context, as the
  coordinator did (132 turns at about 315K tokens each, 41.6M reads).

Risks:
- Long contexts degrade quality late in a session.
- A failed writer loses many tickets.
- Resume after a restart is harder than with small workers.

Decisions it reverses:
- 07 (up to 4 tickets per Write worker).
- 10 (Write group size).

Cheapest test (no spend):
- Ticket 10 already holds the numbers for both shapes.
- What is missing is quality: today's tickets scored 9 of 12 and the new writers 11 to 12 of 12 with
  one judge.
- Re-judge only with the split rule fixed, using the ticket 10 driver on one long session over the
  same 12 rows. About $3 plus judges.

## Summary table

| Structure | Per follow-up (estimate) | Against today ($0.35 to $0.41) | Main risk | Decisions reversed |
| --- | --- | --- | --- | --- |
| Planned design (02 to 10) | $0.39 to $0.49 | about equal or dearer, plus more tickets | Write cost and splits | none |
| 1. Sort and ship | $0.07 to $0.12 | 70 to 80% lower | person questions and backlog routing lost | 04, 05, 06, 07, 09, 10 |
| 2. Filing-time verdict, inbox | $0.10 to $0.14 | 65 to 75% lower | filer load, leaky freshness rule, races | batch Triage, 02, 06, 07, 10, approval |
| 3. Prepare worker | $0.21 to $0.26 | 25 to 40% lower | longer workers, Codex quality | 07, 10 |
| 4. Long writer sessions | about $0.28 | 20 to 30% lower | long-context quality | 07, 10 |

## Is the goal framed right?

Not quite. "Fewer tokens per triaged follow-up" leaves out the build, which is about 87% of the cost.
A better target is the cost per follow-up until it is built or closed, with verdicts, routes and
build quality no worse. Two things follow:

- Ticket count is part of the cost. Each extra ticket is one more implement run at $0.27 or more.
- Work that the implementer redoes anyway is waste. The implementer always reads the code again
  (median build run 1.4M to 3.7M tokens), so an up-front written ticket must earn its cost in fewer
  forks or better code. The history shows little of either.

## Recommendation

Two lanes, and no model writing step. It is structure 1 for the low-close producers, today's planned
Verify for the rest, and the November 4 to 12 way of publishing.

```
gx code assigns a lane by producer (Source) and age
  Lane A: code review, retro, design, investigate, triage, other  (about 72% of rows, 9.5% closes)
          one light-tier Sort call: duplicates, backlog picks, rows that need the person
  Lane B: check, implement, flake, ralph-loop, verify-epic, no Source, or older than N days
          (about 28% of rows, 46% closes)
          grouped Verify workers as in 02 to 06
  v
Questions on the web as decided in 07 (one chat session, rounds, one approval)
  v
Write in gx code only: move each ready row as its body + Verify facts + answers in Decisions,
  size from Verify (Lane B) or a producer default (Lane A); no Write workers
  v
gx-implement gets a short "check first" rule and closes a fixed row commitless with evidence
```

Why:
- **Break-even rule (estimate).** A Verify verdict ($0.144) pays only if it avoids a wasted build run
  ($0.27 to $0.49) often enough. Break-even is a close rate of about 30 to 50%. Lane B is above it and
  Lane A far below.
- **Write.** Dropping Write workers removes the one part of the planned design that costs more than
  today. It also avoids the extra splits. History shows no build cost gain from written tickets.

Estimate per follow-up:
- Lane A: 0.72 × $0.005 = $0.004.
- Lane B: 0.28 × $0.144 = $0.040.
- Chat: $0.015.
- Lane A closes caught by the implementer: 0.72 × 0.095 × $0.38 = $0.026.
- **Total about $0.09, about 75% below today.** Compared with the planned design, the build should
  also need fewer implement runs.

What stays from earlier decisions:
- Verify in gx code with grouped gx-driven workers (02, 03, 05, 06, 08, 09), for Lane B only.
- The compact rubric and ratios (04), for Lane B only.
- The web Questions and the single approval (07).
- The server requirement and the single-row verdict CLI.

What it reverses:
- 07's Write workers and writer rules, and 10 entirely.
- "Verify checks every follow-up" (06 and the GLOSSARY Triage definition).

Order of tests:
1. **Free, done here.** The producer split and the raw against written comparison above.
2. **Shadow lane rule, no spend.** At the next normal Triage, tag each row with its lane before
   Verify. Then count the Lane A rows that Verify closes or sends to backlog. If Lane A closes stay
   under about 15% and backlog picks match the Sort call, the lane rule holds.
3. **Check-first implement test** (structure 1's test, about $15 to $25). This is the one paid
   test. It shows whether the implementer closes fixed rows cheaply and correctly.
4. If the person wants written tickets back after that, use structure 4's long writer session, not
   small Write workers.

## Biggest uncertainty

Whether building from a raw follow-up body costs more, or gives worse code, than building from a
written ticket. The only evidence is a before-and-after comparison across dates where much else
changed. The November 27 build cost jump ($2.31 median against $0.81 to $1.06) is unexplained. The
recommendation depends on this. If written tickets save even 10% of the build, they pay for a writer
at today's $0.18 per row.

## Other limits

- Producer is a keyword match on `## Source`. 26 rows had no Source copy.
- Dollar figures use list prices, not the subscription allowance.
- The coordinator's cache-write duration is assumed to be one hour.
- The light-tier price is unknown. Sonnet prices were used as an upper bound.
- The freshness test used `git log` on `main` between filing time and Triage start, on files cited in
  the body plus Verify's fix files.
- Scripts: the session scratchpad (`fu.py`, `arch.py`, `stale.py`). They are not committed.
