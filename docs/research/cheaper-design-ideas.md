# Cheaper Designs: move work from models to code

Handoff for the next session. It holds the cost findings, what was already changed, and ideas to
move a large part of the Design flow into code. Nothing in the ideas section is built or measured.

## Why

The create-tickets step of the `multi-impl-slice-pages` Design cost about $24.5 of $37.3 (66%).
Step costs for that Design, from the map's `design_step_stats`:

| Step | Cost |
|---|---|
| chart | $2.24 |
| tickets | $2.91 |
| spec grilling | $0.26 |
| findings grilling | $1.30 |
| spec | $3.12 |
| claim check | $1.38 |
| review | $1.62 |
| ticket writing | $24.52 |

## Findings

- Writers: 13 `gx-writer` subagents cost $21.30 ($1.64 each). The main session cost $3.64.
- Writer cost split: cache write 38%, cache read 35%, output 27%.
- Writers made 1,036 `Read` calls (about 80 each), about 1.6M tokens of file text. Cost follows read
  count (44 reads cost $0.99, 108 reads cost $2.27).
- One traced writer made 144 tool calls. Its first write of a draft body came at call 126, so about
  87% of its calls were exploration. I traced only this writer.
- 338 of 646 full-file reads re-read a path the same writer had already read. Some are legitimate
  re-reads after an edit.
- Every writer read the full spec (about 43K characters) and `writer.md` (about 15K) twice.
- Writers repeat each other's reads. `server/queue/queue.go` was read 24 times by 7 writers.
- Writer 2 wrote throwaway scripts (`mockpart.py`, `mocktext.py`) to pull parts and text out of the
  stored mock HTML. A model did code work, once per writer.
- Since the lean writer shipped (14 Designs from Dec 3): median $1.34 per writer, median $9.22
  writer cost per Design. Before it (42 Designs): $1.97 per writer, $6.44 per Design.
- Cost per ticket: about $0.25 median now (7 Designs with a ticket count) against about $0.15 before
  (50 epics, from `scripts/authoring-cost.py`). The two counts use different rules (the new one counts
  every file in the `-impl*` epics, including verify and code-review tickets), so the real gap is
  probably larger.
- Method: cost is deduplicated by message id, with prices from `ralphloop/metrics/pricing.go`.
  Sources are `~/.claude/projects/-Users-david-dev-gx-<design>-design/<session>/subagents/*.jsonl`
  and `design_step_stats` in the map's `ticket.md` under `~/.local/share/gx/tickets/gx/`.

## Already done

Commit `40daa36e4` on `main` (not pushed, not installed with `gx skills install`):

- Pointers per ticket in the writer prompt, the writer's own user stories quoted in full, and a call
  cap of 1 + 4 per ticket + 1 per pointer path + 6 spare, with a `Not read:` closing line.
- Read-once rule, `rg -n` and ranged reads, and spec read only through the writer's stories.
- Plan: `docs/plans/cheaper-ticket-writers.md`. Files: `skills/gx-to-tickets/{SKILL,publishing,writer}.md`,
  `skills/claudeagents/gx-writer.md`.
- Untested bets: that writers obey the cap, that pointers replace discovery, and that the allowance of
  6 fits. Size-limit headroom in `skills/skilltext/to_tickets_split_test.go` is almost used up
  (`writer.md` 14,999 of 15,500, `publishing.md` 12,008 of 12,500).

## Ideas, ranked

1. **Context pack built by code.**
   - A command such as `gx tickets draft context <slug>` takes the files and symbols the plan names
     and prints one digest: signatures, callers (via gopls), the package's tests and helpers, file
     sizes.
   - It replaces about 80 reads per writer. Files shared by writers are built once and cached.
   - The model keeps the judgement parts (test seams, what to build).
2. **Generate `## Mock check` from the stored mock.**
   - Mock file, states, widths, parts and styling facts come from the mock HTML. `gx mock` already
     works with stored mocks.
   - The writer only fills in "Parts this ticket builds".
3. **Seed each draft body from the spec.**
   - Stories are numbered and `draft` already parses them. A spec's "Verification" section maps
     almost directly to acceptance criteria.
   - Code prefills the title, "What to build", criteria as `- [ ]` lines, "Where to look" (from the
     pack) and the mock check. The writer edits instead of writes.
   - Targets the 27% output cost. The traced writer made 37 writes and 88 edits for about 6 tickets.
4. **Earlier steps leave facts behind.**
   - Research and prototype tickets write a small structured block when they finish: files touched,
     symbols, decisions, story numbers. Grilling tickets record decisions the same way.
   - The spec writer and ticket writers read one compact ledger instead of raw tickets and the repo.
   - Mainly helps spec, claim check and review ($3.1, $1.4, $1.6) and makes the pack more precise.
5. **Per-story metadata in the spec.**
   - Each story gets `touches:`, a seam and mock states, filled by the spec writer while it has the
     code in context.
   - Code builds the draft plan (slices, estimates, blockers) from the stories. Today the main session
     writes it by hand (46 edits and 12 `verify-plan` runs in the pages run).
6. **Smaller items.**
   - One identical prompt prefix for all writers (spec, `writer.md`, pack) to reuse the prompt cache.
     Unclear whether parallel subagents benefit.
   - Once code seeds the bodies, test a cheaper model (Haiku 5.5) on one writer.

Suggested order: 1 and 2 first (pure code, no spec change, they attack the exploration cost), then 3,
then 4 and 5 (bigger Design change, later payoff).

## Related idea: plan tickets per slice

Slices are already grouped by user story, but all tickets are written before slice 1 starts (pages:
28, 33 and 12 tickets). Writing each slice's tickets after the previous slice merges would let writers
read real code and make a plan change cheap. It moves cost later and does not reduce it by itself.
It needs a trigger for the "write slice N tickets" step and a plan with slice outlines (stories per
slice, no tickets yet), because `draft` today refuses a story that is in no slice. Not sized. See
`docs/specs/multi-impl-slices.md` (sections "Draft plan with Slices", "Publish", "Publish again").
Multiple specs per slice was judged a poor fit, since spec steps cost little and need the person.

## Caveats

- No measurement of any saving. The only data point is the 87% exploration share of one writer.
- Code fetches facts but cannot judge them. Packs can go stale or miss a file, so keep `Not read:`.
- Quality was not compared between old and new writers.

## Suggested skills

- `gx-grilling` or `gx-domain-modeling` to decide the order and shape before building.
- `gx-to-tickets` to break chosen ideas into tickets, `gx-follow-up` to file them as follow-ups.
- `gx-gopls` for the context pack (definitions, callers, references).
- `writing-for-agents` and `gx-unslop` when editing skill text.
- `gx-verify` before handing changes back.
