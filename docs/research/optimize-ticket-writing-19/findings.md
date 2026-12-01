# Spec slicing prototype

Map ticket `optimize-ticket-writing/19`. Throwaway branch `research/optimize-ticket-writing-spec-slicing`, from `research/optimize-ticket-writing-small-writers` (`9f8da3fa9`). No paid runs.

## What was built

- **Plan file.** `docs/specs/<epic>.tickets.yaml` is the draft plan plus `verify`, `claims`, and per ticket `stories` and `creates`. The spec writer writes it (`gx-to-spec/plan-file.md`).
- **Claims.** `gx tickets claims pending|record|report|accept`. gx stamps each verdict with a fingerprint of the claim and its proof, so only new or changed claims are pending. It records each wrong claim as it read, for the question card.
- **Claim list.** `report`, `record` and `accept` write `<map>/drafts/claim-report.md` and the map section `## Claim list`, with a checkbox per wrong claim.
- **Checker.** A separate worker-model subagent that reads only `gx-design/claim-check.md`. It sees claim and proof, not the writer's status.
- **Plan check.** `gx tickets check-plan <project:epic>` writes `<map>/drafts/plan-check.md` and exits 1 on a miss. It checks names, claim proofs (file, function, commit), story coverage, Verification entries, the verify plan, mock states, blockers, ticket sizes, writer groups and file overlap.
- **Review.** `gx-design` runs the claim check and plan check before the review. The reviewer reads both reports and checks the ticket list. New steps 4a and 6c, a claim check section and claim cards.
- **Create-tickets.** `gx-to-tickets` is split: `SKILL.md` plans, `publishing.md` drafts, writes and publishes. With a stored plan, step 7 reads only `publishing.md` (about 1,700 words; before, about 4,000 in `SKILL.md`). `gx-design/SKILL.md` grew from about 4,100 to 4,800 words.
- **Facts.** `draft` puts each ticket's checker-verified claims into its body. Writers do not check them again. `verify-plan --plan` accepts the stored plan.

## Build and use

```sh
go build -o /tmp/gx-spec-slicing .
```

`bench.py run --pipeline spec-slicing --gx /tmp/gx-spec-slicing` installs the skills and adds the `gx-writer` agent file. For a hand run, copy that file to `~/.claude/agents/` as for small writers.

## Choices the tickets did not make

- The verify plan is the `verify` key of the plan file.
- `creates` lists the names a ticket adds, so the check and `draft` do not report them. It prints as plain text in the body. Writers still mark new names as today.
- A claim proof may be `file`/`func`, `command` or `probe`. `needs_run: true` marks a claim that waits for a probe ticket; it is not sent to the checker.
- At most one checker pass per visit (before the first review, the second review and create-tickets), and at most 4 per Design, enforced by gx.
- Claims fixed before the review are rechecked at the next visit. So a run with no review findings still pays a second, small pass if pass 1 found wrong claims.
- A claim the checker did not verify (wrong, not verified, changed, or over the pass limit) is left out of the writers' facts.
- The spec writer, not the main session, fixes wrong claims. The main session fixes review findings and the check misses they cause.
- Design-changing fixes are recorded as a `claim-round-` map ticket.
- With no cards to ask, claims that are not verified get no round of their own.
- Mock states come from `data-mock-state` in the stored mocks and from the spec's Mock states lines. Without `testutil/gxfixture`, ticket and verify coverage is skipped.
- A false alarm of the plan check has no override. It stays in the report with a reason.
- A map reviewed before this change, with no plan file, follows the old planning rules.
- `draft` and the check no longer search `docs/specs/` for symbols. A plan naming a symbol would otherwise prove that it exists.

## Differences from the tickets

- "Each wrong claim gets its own card": a fix that changes a design decision is asked before the review and marked accepted there, so it gets no second card.
- Functions are checked in the plan (symbols, claim `func`), not as bare names in spec prose. Test names are checked only as backticked `TestX` or `-run` patterns.
- `func` is required only for code files (go, ts, tsx, js, py).
- Claim lists on map ticket Resolutions are not built (design only, not benchmarked).

## Run script compatibility

- `bench.py` needs no change. The checker is named `claim check pass N` (Codex `claim_check_N`), which matches `--checker-pattern`.
- With the unchanged fake agent, the same 2 tests fail as for small writers (`--manifest` on a Design). With the fake using the drafts folder, 33/33 pass.
- A scratch fake ran the new flow in the sandbox on all 3 frozen specs. All 3 published, and `metrics.json` held the checker cost and the pipeline cost without it. The changed fake and test were not committed.
- Auto-accept needs no script change: claim cards recommend "accept", so the fixed reply accepts them. The claim report lists accepted fixes and is saved under `results/store/gx/<spec>/drafts/`.
- `claim_checker` cost covers only the checker subagents. The spec writer's fix turns and the main session's claim commands and cards count in the pipeline cost "without it", so the checker's full cost is higher.
- **Grading leak.** Ticket bodies hold `Verified facts`, `Creates:` and `Spec user stories` lines that name the arm. Use `grade --scrub` for them, or add them to `ARM_WORDS`.

## Verified, without a model

- `go test` under `scripts/proc-cap` on `./cmdrules ./tickets/... ./cmd/... ./skills/... ./scripts/... ./ralphloop/metrics ./triage ./server/epics` and the guard packages: pass (build agent).
- The design session reran `./cmd/ticketsplan ./cmd/ticketsdraft ./tickets/ticketspec ./skills/...`: pass.
- `-race -count=3` on `./cmd/ticketsplan ./cmd/ticketsdraft ./tickets/ticketspec`, the schema snapshot test, `gofmt` and `go vet`: pass.
- `skills install` into a temporary HOME holds the 3 new skill files.
- On the 3 reviewed frozen specs with a dummy plan, the name check reported 10, 0 and 3 distinct names: paths in another repo, `server/...` patterns and unmarked new files. These specs predate the new rules.

## Not verified

- Any real Claude or Codex session: whether the spec writer writes a complete plan with useful facts, `stories` and `creates`; whether the main session follows the new steps and plans nothing in create-tickets.
- Checker accuracy and cost, review cost, and the spec writer's peak context with planning added.
- `gx agent context-window --fits spec` still uses the old growth estimate.
- Claim cards in the web UI. The map progress count includes only review findings, not claim boxes.
- The Codex task names against real rollouts.
- `gx check`, web lint and the full test suite. `golangci-lint` and `staticcheck` are not installed.
