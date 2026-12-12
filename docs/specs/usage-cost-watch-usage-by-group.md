# Correct usage by Agent group

## Problem Statement

The Stats page shows combined token and spend totals in broad Agent groups. A Person cannot compare the estimated cost of Design, Code review, Merge, Evolve and other work over time or see how much each group contributes to Claude usage. Historical labels can also mislead. For example, treating `/clear` as an Interactive opening assigns Design sessions to Interactive. Main and child transcripts can contain copies of the same assistant response, and the history available on disk can have gaps.

Observed Claude weekly usage percentages are useful on their own. The estimated transcript cost per percentage point differed across resets in the retained sample, so a single conversion would give misleading comparisons.

## Solution

Add a Claude Agent group section alongside the existing Stats cost cards. Build its data from retained Claude transcripts and record input, cache-write, cache-read and output tokens separately. Credit each unique response to its root conversation's Agent group and use the same filtered estimated USD totals for a daily or weekly trend and a usage share pie. Show gaps in recoverable history and let the Person open Other details to see its cost by attribution reason.

## User Stories

1. As a Person reviewing Claude costs, I want input, cache-write, cache-read and output tokens recorded separately by Agent group, so that I can reconcile the usage behind the estimates.
2. As a Person reviewing work that used subagents, I want their usage credited to the root conversation once, so that I can see the full cost of that work.
3. As a Person comparing estimates across days, I want repeated copies of a response to contribute one set of token counts on its recorded usage day, so that streaming and file overlap do not inflate or shift usage.
4. As a Person reviewing usage after an upgrade or restart, I want retained and newly recorded usage to reconcile, so that overlapping rebuild and live collection do not leave gaps or add usage twice.
5. As a Person reviewing older dates, I want already collected totals to survive transcript pruning, so that I can still compare them with recent dates.
6. As a Person comparing Claude Agent groups, I want gx to use the launch recorded for the exact conversation when available, so that a prompt or worktree shared across runs does not mislabel the session.
7. As a Person reviewing older sessions, I want their first meaningful opening to classify them, so that a reset before Design does not make it Interactive.
8. As a Person working in a conversation, I want its group to stay stable through later commands and a new conversation to get its own group, so that I can compare the cost of distinct starts.
9. As a Person comparing work, I want the finer groups to distinguish implementation, verification, review, merge, evolution and design, so that a broad Queue total does not hide where usage goes.
10. As a Person inspecting Other, I want the trend and pie to count identifiable usage with uncertain attribution, so that group totals still add up to recovered usage.
11. As a Person inspecting Other, I want to open a breakdown by attribution reason in Stats, so that I can see how much usage came from each kind of uncertainty.
12. As a Person looking at a date range, I want an indication when the section has incomplete or unrecoverable data, so that I can distinguish a gap from zero usage.
13. As a Person reviewing Claude costs, I want to switch between Day and Week, so that I can see individual spikes and compare longer periods.
14. As a Person comparing groups, I want the usage share pie and trend to respond to the Stats project and date filters, so that their estimates describe the same set of Claude responses.
15. As a Person reviewing sparse history, I want a clear empty state when the filtered data has no estimated spend, so that the pie does not suggest a share without a denominator.
16. As a Person using Stats, I want the existing Tokens and Spend (est.) cards alongside the Claude Agent group section, so that I can still find Codex and older mixed-harness history.
17. As a Person tracking a Claude usage limit, I want the observed limit readings and the transcript estimates presented in their own units, so that I can interpret each across resets.
18. As a Person comparing Interactive and Design costs, I want the baselines recomputed for the original start-date cohorts with the corrected groups, so that later comparisons use a consistent definition.

## Implementation Decisions

### Claude response identity and cost

- Discover main and child Claude transcripts across the configured transcript store, including child files whose main transcript has been pruned. Count usage-bearing assistant responses once by the pair of native message ID and request ID across all copies, including across parent and child files. Both components belong to the identity. A match on one component alone cannot identify a response.
- Keep the earliest recorded response timestamp of the copies and one most complete usage observation, following the probes' preference for the copy with the most output tokens. Break remaining ties deterministically. Take the model and entire usage payload from one observation, keeping cache-write duration detail used in pricing. Charge the result on the response's local Stats date.
- Where a historical row lacks a complete identity and its contribution cannot be established safely from the retained copies, omit its unverifiable contribution and flag incomplete coverage. Both historical probes found complete pairs on every eligible row. Identifiable usage with uncertain attribution still counts under Other.
- Apply the existing transcript estimate based on model, prompt length and token type, including cache-write duration. Keep the four separate token totals and estimated USD per local day, project and Agent group, including the Other breakdown. Sum costs at full available precision before display rounding. The corrected estimates stay separate from observed usage-limit percentages and the Budget ledger.

### Root conversation and Agent group

- Use uniquely supported launch identity tied to the native root conversation ID when gx recorded the launch. Use exact ticket and session conversation joins with their launch type or marker. Keep the explicit group associated with that root when gx controls the launch. Exact launch evidence takes precedence over the inferred opening. A project directory or a ticket name mentioned in a prompt is insufficient evidence of how it launched.
- For historical inference, use the root's first meaningful user opening. Skip leading `/clear`, `/new`, other harness housekeeping, meta messages, compaction summaries, tool results and notices. Recognize a known command tag or literal slash command at the start of that opening, or the Judge launch prompt signature. A command quoted in ordinary opening text or invoked later leaves the assignment unchanged. Each new native conversation gets its own assignment.
- An ordinary Claude Continue sends `/clear` followed by the flow's skill command. When a Claude Continue triggers a Chart-to-worker handoff, gx starts a fresh native conversation in the same gx session with `/gx-design` as its first prompt. Both paths supply a new opening for classification.
- Credit child and nested subagent responses to the uniquely established root. For historical child files, use the root directory and recorded session identity to establish the link. Reconcile evidence across copies before assigning the unique response. When the root cannot be established, keep the usage once under Other with the lineage reason.
- Use the measured Interactive scope for ordinary or unrecognized CLI openings under the user's home and outside queue worktrees. Use known exact launch evidence or a recognized opening first. The scope does not equate every CLI session with Interactive.
- Keep Agent group attribution independent of the existing Stats project attribution. Unassigned project usage is visible under All projects. A project filter uses usage attributable to its selected project.

### Recognized openings

| Agent group | Opening |
| --- | --- |
| Code review | `gx-code-review` |
| Design | `gx-design`, `gx-start-design` |
| Evolve | `gx-evolve` |
| Initiative | `gx-initiative` |
| Investigate | `gx-investigate` |
| Judge | Judge launch prompt signature |
| Merge | `gx-merge`, `gx-resolving-merge-conflicts` |
| One-off | `gx-one-off` |
| Queue CI fix | `gx-ci-fix` |
| Queue implement | `gx-implement` |
| Queue PR text | `gx-pr-text` |
| Queue verify | `gx-verify-epic` |
| Scheduled skill | `newsletter` |
| Triage | `gx-triage-follow-ups`, `gx-triage` |

The Scheduled skill group identifies the recognized `newsletter` opening. That opening alone gives no evidence about how the session was scheduled. Exact launch types use their specific groups, including Merge for conflict-resolution launches.

### Other attribution reasons

- Assign one reason to each identifiable contribution in Other. Use missing or conflicting lineage when the root cannot be established. For a known root with no stronger launch evidence, use missing opening if there is no meaningful opening. Otherwise use unmarked automation for an unrecognized SDK launch or ordinary-text CLI opening in the queue workspace, and unknown launch for remaining unresolved cases.
- Roll all Other reasons into the same group in the trend and pie. Show the reasons with their estimated USD in Stats details when the Person opens Other. The reasons follow the project and date filters and add up to the Other estimate, subject to display rounding.

### Persisted history and coverage

- Rebuild the corrected Claude data from the retained transcripts, including usage on dates covered by legacy live polling. Ongoing collection discovers new roots and children in the configured transcript store, including roots started outside gx. Use the same identity, event-date and aggregation rules for rebuild and ongoing collection. Rescans, overlapping collection and restart reconcile to one contribution per response, including when a more complete copy is retained later. A correction replaces the earlier contribution for that key.
- Persist the corrected aggregates and the state needed for identity reconciliation, recovery and coverage. Keep previously collected contributions if their source files are later pruned. The Stats endpoint reads persisted summaries in keeping with ADR 0046. The implementer chooses the storage layout, keys and checkpoint mechanics.
- Record which intervals the collector covered in the configured Claude transcript store. A local Stats day can show observed zero only when persisted collection evidence covers the full day and establishes that there were no eligible responses for the selection. A historical scan alone cannot establish coverage for an empty day because older transcripts may have been pruned. Show that day as unavailable when there is no recoverable detail or coverage evidence. An interruption leaves an interval incomplete until recovery can establish coverage of the missing interval. Keep any recovered contributions and flag the incomplete day, even when a rescan succeeds without evidence that the missing interval was fully recovered. Legacy aggregate rows or ticket stamps supply no four-way transcript breakdown. They remain available in the existing cards.
- Show that the corrected totals describe recovered local Claude usage. Flag unavailable or incomplete periods within the selected dates, including the affected week where the trend is grouped by week. The share uses the recovered total for the selection and carries the same coverage indication. Historical retention can leave unmeasurable gaps even within a span with recovered responses.

### Stats trend and share

- Place the Claude Agent group section alongside the existing cost cards. Give the trend a Day and Week control and default it to Day. Use the existing Stats project and date filters and local Stats days. Start weeks on Sunday, consistent with the default Stats date window, and sum only dates inside the selected range, including within partial weeks.
- Show estimated USD by Agent group in the trend. Compute the pie from the sum over the same filtered daily data. Each positive-cost group's share is its cost divided by total recovered estimated USD for the selection. Switching the trend granularity leaves the pie's denominator and shares the same. When that denominator is zero, show an empty pie state and the applicable coverage indication.
- Keep the existing Tokens and Spend (est.) cards, their history and pins, and the existing limit readings. Extend the existing Stats read response with corrected Claude daily usage and coverage so the web section and the structured Stats CLI read the same data. The implementation can choose field and component names.

### Corrected baselines

Use the retained Claude session-start cohorts in UTC, pooling root and child spend after deduplication. Use the same classification as the ledger and the original probe's usage cutoff before Dec 8, 2026. The historical probe produced these means in estimated USD per session.

| Session start dates in 2026, UTC | Interactive | Design |
| --- | ---: | ---: |
| Nov 14–21 | $0.94 | $1.88 |
| Nov 22–27 | $0.91 | $2.17 |
| Nov 28–Dec 7 | $0.97 | $2.57 |

The retained input had no eligible responses on Dec 4. Preserve the cohort definition and note the retention gap when using these baselines. The sample estimates are research results. The production view reads the Person's own recovered usage.

## Testing Decisions

- Assert the resulting usage and coverage at the highest existing seam. Feed recorded-format main and child fixtures through the real rebuild and ongoing collection, then read persisted results through the Stats server operation. Use a controlled clock and a temporary transcript store. Follow the existing Token ledger rebuild, poll and restart tests. Drive overlap and replay through the same inputs they receive in use.
- Use the Stats page tests for chart arithmetic, empty and incomplete states, filter interactions and the Other disclosure. Use the existing Stats fixture and live-ledger browser flow for the server round trip and responsive layout. Extend that scenario and flow as needed and use the same fixture data for the structured Stats CLI checks.
- Derive expected values from the fixture's unique responses, event dates, known model rates and expected Agent groups. Assert the four totals and estimated costs separately, including different cache-write durations where the model rates differ. Compare cohort calculations against a small dated fixture with known start and response dates. Keep the aggregate historical results as reference rather than testing against the Person's live transcript store.

## Verification

### Rebuild, overlap and restart (stories 1 to 5, 12)

- Surface: Stats server operation through `gx server stats --json --range 30` on a temporary server. Expect exit 0 and corrected daily token counts by type and estimated USD matching the unique fixture responses on their local response dates.
- Extend the `stats-page` fixture or its server-side setup with duplicate copies in multiple files, copies on either side of midnight, child and nested subagent usage, a partial-identity record, a missing historical day and overlap with existing legacy live rows. Include two responses that share just one component of the identity. Rebuild, feed the same responses through ongoing collection, restart, then remove recovered source transcripts and rebuild again. Verify equal totals throughout after reconciliation, one charge to the root, a coverage gap for unverifiable contributions and survival of previously collected usage. Include a later more complete copy and check that it replaces the earlier contribution. No separate catalog flow is needed for these server checks.
- After the initial rebuild, create a standalone Claude root outside gx-managed sessions and a new child response. Through Stats, verify that ongoing collection adds each response's four token counts and estimated cost to the expected root group before any further rebuild. Restart and rescan, then verify that each contribution still appears once.

### Classification (stories 6 to 10)

- Surface: Stats server operation through `gx server stats --json --range 30` on a temporary server. Expect exit 0 and fixture usage in the expected groups after rebuild and replay.
- Extend the attribution fixture with exact launch evidence and a conflicting inferred opening, an Interactive opening followed by a skill, an ordinary Claude Design Continue with `/clear` followed by `/gx-design`, and a Claude Chart-to-worker handoff whose fresh native conversation opens directly with `/gx-design`. Include a Judge signature, recognized command fixtures for the finer groups, a conflict-resolution launch and both supported and unresolved child links. Verify both Claude Continue paths assign Design to the new root and preserve the prior root's group. Reconcile all four sums, including Other, to the deduplicated total. No separate catalog flow is needed.

### Corrected baseline cohorts (story 18)

- Surface: the research cohort calculation or an equivalent fixture calculation over deduplicated responses, root start times and the same Agent group assignments as the ledger. Assert both the session count and the mean estimated USD per session for Interactive and pooled Design in each fixture cohort.
- Put fixture roots on both sides of a UTC cohort boundary. Include a duplicate child response that incurs spend after the boundary and a response at or after the observation cutoff. Check that the child spend counts once toward its root's start cohort and that the cutoff excludes the later response.

### Stats filters, coverage and cost cards (stories 10 to 17)

- Surfaces: web Stats and the structured Stats CLI. Extend catalog flow 184 (Live token ledger, paired with 182 for phone layout) using the Stats fixture with at least two projects, unassigned Claude usage, Codex usage, older mixed-harness history, a historical gap and more than one Other reason. Continue to check the existing cost cards and their pins in the established Stats flow.
- Run `gx server stats --json --range 30` and `gx server stats --json --range 30 --project demo` against the temporary server. Expect exit 0 for both, with the corrected daily totals and Other reasons scoped to the selected project. All projects includes the unassigned Claude usage. The response still carries the mixed-harness costs and limit burn based on observed readings.
- In the web section, verify the day and Sunday-start week buckets, including a week sliced by the date range, and confirm that switching granularity leaves the pie shares unchanged. Change the project and date filters and compare both charts to the same filtered estimate. Verify one Other segment and a matching reason breakdown when opened. Check a fully observed zero day, an unavailable historical day and an interrupted day with recovered spend in both Day and Week. The zero adds no gap, the unavailable day flags its week and the interrupted day keeps its spend in the weekly sum with a coverage flag. Verify a selection with no estimated spend, visible USD units and no sideways scrolling on a phone. Check the existing limit display in its observed units using the paired Stats flow.

## Out of Scope

- Average cost per session in Stats and warnings when an Agent group's average rises. Those belong to the next milestone.
- Corrected Codex ingestion and attribution, account-wide Claude usage reconstruction, converting estimated transcript USD into a usage-limit percentage, and changes to budget enforcement.

## Further Notes

- The weekly-limit comparison measured $12.44, $12.52, $11.66 and $9.86 per percentage point over four matched 0% to 88% intervals. A manual reset on Dec 1 and later conflicting readings also limit comparisons of full windows. [Weekly-limit comparison](gx:usage-cost-watch-usage-by-group/01)
- The retained Claude probe assigned 5,647 of 6,025 usage-bearing sessions and 98.64% of estimated spend. The 2,987 usage-bearing child files linked to their roots, and 12 response keys appeared in both main and child files. [Agent group attribution](gx:usage-cost-watch-usage-by-group/02)
- The Stats section placement, coverage flag and Other details were accepted in the design round. [Stats coverage and Other details](gx:usage-cost-watch-usage-by-group/03)
