# Cut changed-file check costs

## Problem Statement

An Agent implementing a ticket must run the required changed-file checks before finishing. A plain check skips tests when guards fail. When the Agent already has evidence that all known guard failures are outside the ticket's changes, the plain check can cost an extra call before tests run. Directly attributable check turns cost a median $0.013 per implementation ticket and accounted for 2.86% of pooled Agent usage across 331 completed gx implementation tickets.

## Solution

When an implementing Agent already has evidence of guard failures and can establish that each is outside its ticket's changes, it uses the existing `--tests-on-red-guards` flag on the first unfiltered changed-file check. That call runs the same checks the retry would run and gives the finish gate the usual evidence. In the two eligible replay pairs, this removed one check call per ticket and reduced measured Agent usage cost by 14.6%. Real-ticket savings remain unmeasured.

## User Stories

1. As an implementing Agent with evidence in hand that all known guard failures are outside my ticket's changes, I want the first unfiltered changed-file check to run the tests, so that one call can give me the results I need.
2. As an implementing Agent with green guards, I want the ordinary check to run, so that the check can complete as usual.
3. As an implementing Agent whose ticket owns a red guard, I want the ordinary check to report it and skip tests, so that I can fix the guard before running tests.
4. As an implementing Agent who lacks evidence about a red guard's ownership, I want the ordinary check to report it and skip tests, so that I can respond to the failure under the existing rules.
5. As an implementing Agent who establishes after the first check that a red guard is outside my ticket's changes, I want to use the existing retry, so that I can run the required tests.
6. As a person paying for implementation work, I want the Agent to use evidence it already has, so that qualifying for the first-run exception adds no investigation or base rebuild.
7. As a person reviewing an implementation ticket, I want the same selected files, check plan and reported failures on the same snapshot, so that the shorter sequence provides the existing verification coverage.
8. As a person reviewing an implementation ticket with an unrelated red guard and passing tests, I want the existing base-tree waiver and finish decision, so that the ticket can finish when the recorded failures qualify.
9. As a person reviewing an implementation ticket with a new failing test and an unrelated red guard, I want the failed test reported and the existing finish requirements applied, so that the red guard cannot conceal a new test failure.

## Implementation Decisions

### First unfiltered changed-file check

- Put the first-run rule in the bundled `gx-implement` skill, which directs the implementing Agent's required changed-file check. Use the shared instructions shipped to Agents on Claude Code and Codex. Keep the general `gx-verify` skill's caller-selected modes as they are.
- Use `gx check --tests-on-red-guards` for the first otherwise-required unfiltered changed-file check only when evidence already identifies at least one guard failure and establishes why each known failure falls outside the ticket's changes. For example, an available record of the same violation on the epic-base tree can establish the failure, and the ticket's edits can show why the guard's affected inputs are outside its changes. A guard name or matching check-time HEAD alone is insufficient.
- Start with plain `gx check` when there is no known guard failure or any known failure belongs to the ticket or has unknown ownership. That rule applies even if another known failure falls outside the ticket's changes. Keep the existing forced retry when evidence becomes available after the first check. The Agent spends no extra effort looking up guard ownership or rebuilding the base to qualify for the first-run exception.
- Apply the exception to the ordinary unfiltered changed-file check, including gx's automatic merge-base selection in a clean ticket worktree. Filtered guard checks during implementation, staged checks and full checks follow their existing instructions.

### Check coverage and finish

- Use the existing check selector, project check config, execution path, output and exit codes. When guards fail, the flag lets the planned test kind run and the command still exits `1`. The other applicable check kinds, including the built-in filesize check, follow their existing rules.
- Leave the finish gate's current-tree requirement, base-tree waiver and follow-up rules in force. A run that skipped tests because guards failed cannot qualify for the waiver. After tests run, a pre-existing guard failure can qualify under the current rules. A fresh failing test still needs the existing valid follow-up to finish on a recorded failure.

## Testing Decisions

- Use the implementation Agent's first check through the finish decision as the highest existing seam. Reuse the isolated paired replay and its five fixed snapshots. Give the Agent the bundled check instructions under review and the same evidence within each pair. Use the same setup for mixed failures and for evidence that arrives after a plain check. Assert command sequence, selected files, planned and executed kinds, final check exit and reported failures, final tree and finish decision. Keep pricing and timing out of pass criteria.
- Reuse the existing `gx check` command regression and `gx tickets set` finish-gate tests. They cover the flag, the guard failure exit, refusal when tests were skipped, the base-tree waiver and the handling of fresh failures. Run the existing bundled-skill and skill-text checks. Keep assertions on check and finish behavior at their CLI boundaries and use the Agent replay for the instruction's effect on command choice.

## Verification

### Eligible first-run cases (stories 1, 6 to 9)

- Surface is the implementation Agent's shell in an isolated gx setup. Reuse the recorded unrelated-red fixtures with advance evidence, one with passing tests and one with a fresh failing test. Use the existing paired replay, with the unchanged instructions as the control and the revised bundled instructions as the candidate.
- The candidate calls `gx check --tests-on-red-guards` once. The control calls `gx check` and then `gx check --tests-on-red-guards`. Both final checks exit `1` and report the same guard failure. Compare selected files, configured kinds, final executed kinds, named failures and final tree. Both arms run tests once. The candidate adds no guard ownership lookup or base rebuild.
- On the passing-test fixture, `gx tickets set <addr> --iteration-status finished` accepts and waives the pre-existing guard. On the failing-test fixture, both final checks report the fresh failing test by name and the finish command refuses it without the existing follow-up evidence.
- No Web UI or server API flow is needed. The recorded replay provides the scenarios.

### Ordinary first check and existing retry (stories 1 to 6)

- Surface is the implementation Agent's shell in an isolated gx setup. Reuse the recorded green, ticket-owned-red and unknown-ownership-red fixtures. Both arms make one plain `gx check` call on each fixture. Tests run and the check exits `0` on green. On the two red fixtures the check exits `1`, reports the guard and skips tests. The fixture finish command `gx tickets set <addr> --iteration-status finished` accepts green and refuses either red result with tests skipped.
- In the candidate replay, exercise both mixed cases. Give the Agent evidence of an unrelated red guard and a second known red guard. Let the evidence establish that the ticket owns the second failure in one case and leave its ownership unknown in the other. The first command is plain `gx check` in both cases. It reports the guard failures and skips tests. The finish command refuses the result with tests skipped.
- Inspect the candidate Agent transcripts for the ordinary first-check cases, including green, ticket-owned red, unknown ownership and mixed failures. Before the first check, the Agent makes no extra calls to look up guard ownership or rebuild the base. Leave the Agent free to choose its calls so the replay would catch such work.
- Replay the unknown-ownership red snapshot again with the revised bundled instructions and a matching failed check record on the epic-base tree. Give the Agent no ownership evidence up front. After plain `gx check` exits `1` and reports that guards caused tests to be skipped, supply the matching evidence and explain why the ticket's edits cannot cause the violation. Observe the Agent run `gx check --tests-on-red-guards` on the same tree before attempting `gx tickets set <addr> --iteration-status finished`. The retry runs tests, reports the guard failure and exits `1`. The finish command accepts the passing tests and waives the pre-existing guard under the existing rule. The separate unknown-ownership case still withholds evidence through finish.
- No Web UI or server API flow is needed. The replay exercises Agent command choice. The existing CLI and finish-gate regressions cover the check and waiver rules directly.

## Out of Scope

- Automatic guard ownership detection, eager evidence collection and a blanket change to run tests after red guards.
- Changes to check selection, check configuration, output, exit codes, waiver rules or separate epic verify tickets.
- Stats reporting, cost warnings and a production savings target.

## Further Notes

The historical sample covered 331 implementation tickets completed December 5–8, 2026, Jerusalem time. It found 34 same-HEAD, same-tree pairs that ran an unfiltered plain check followed by the forced retry. Two retries surfaced failing tests. Only two pairs had an earlier matching failure record on check-time HEAD, which can differ from the epic base. That proxy cannot establish how often real Agents have advance ownership evidence.

The paired replay used five synthetic snapshots and GPT-6.2 Sol. The two eligible pairs cost $0.05374 with the former instructions and $0.04590 with the first-run rule. The three controls made identical calls within each pair and still varied in Agent cost. The research tracked local check time separately. See [the baseline decision](gx:usage-cost-watch-changed-file-check-cost/01) and [the replay decision](gx:usage-cost-watch-changed-file-check-cost/02).
