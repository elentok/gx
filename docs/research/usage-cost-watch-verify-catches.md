# What verify tickets catch today (Nov 10 to Dec 7, 2026)

Question: gx:usage-cost-watch-verify-cost/02. Repo state read: `47ffce33f346d8ba063139849e1269878cb90080`. Tracker data read: the ticket store (live epics and `.archive`), read-only, on Dec 8, 2026.

## Answer

- **68 epics** had a verify ticket claimed in the window (1051 verify tickets). Five projects had any: gx (64 epics), blf, telegram-downloader, newsletter and coloring (1 each).
- **317 catches** in the 4 weeks: 175 fix tickets, 22 inline fix commits, 120 follow-ups. Per week (Nov 10, Nov 17, Nov 24, Dec 1): **123, 52, 82, 60**.
- **Real catches (207, 65%)**: bugs in the epic (52), look gaps against a mock (52), missing tests the spec asked for (36), branch guard or stale-test faults found by `gx check --full` (67). Of the rest: harness or fixture faults 23 (7%), pre-existing or flaky failures 78 (25%), wrong checks 9 (3%).
- Only 104 catches (33%) are failures a user would see (bug plus look gap). The fix tickets alone are 175, and 60 of them are guard or stale-test faults.
- **Which check**: the story's Verification entry found 120, Mock states lines 63, `gx check --full` 133, other 1. The catalog flow backstop cannot be told apart in the data: 0 catches are provably from it (only 4 epics have a lone ticket, and 2 of those lone tickets opened fix tickets).
- **Role that ran the check** (derived): part 183, collect 134. Lone tickets opened 5 fix tickets; their own checks are counted under "collect".
- **Got through**: 4 confirmed bugs in 4 epics found after verify passed (see the section). This is a floor, not a count.
- **Spread**: epics per week 12 to 24; catches per epic mean 4.66, sd 3.03. With 34 epics in each arm, a change in fix tickets per epic must exceed about 50% to stand out from noise; 25% is one sd.
- **Repeatable count**: `python3 -I docs/research/usage-cost-watch-verify-catches/count-verify-catches.py --from <date> --to <date> --md` (see Repeatable count).

## Method and data

- Verify tickets: every `type: verify` ticket in `<store>/<project>/<epic>/issues/*.md` and `<store>/<project>/.archive/<epic>/issues/*.md`. Role comes from the `Role:` line (no line means lone), as `skills/gx-verify-epic/SKILL.md` says.
- An epic is in scope when one of its verify tickets was `claimed_at` inside the window (Nov 10 00:00 to Dec 7 24:00, +02:00, the machine's zone). All catches of in-scope epics fell inside the window.
- Catch kinds, matching the ticket's three sources:
  - **fix**: a non-verify ticket whose `parent` is a verify ticket. 170 have a collect parent, 5 a lone parent, none a part parent (a part opens nothing, as the skill says).
  - **inline**: a commit whose `Ralph-Loop-Ticket` trailer or `<epic>/<id>:` subject names a verify ticket (inline fixes are committed with that subject, step 6 of the skill). Found with `git log --all` in the project's repo.
  - **follow-up**: a follow-up created in the window whose `## Source` names an in-scope epic and either the word "verify" or one of that epic's verify ticket ids. Sources that name gx-evolve, a retro or a code review are skipped.
- Counted per catch, not per finding: a collect ticket opens one fix ticket per group of findings that share a fix, so findings are under-counted when grouped. A fix that failed and was fixed again in the next round counts twice (for example `mental-health-impl/25a` and `25d1`).
- 6 matches were removed as not a failure caught: `model-switch-impl/35i` (an auto investigate ticket), `push-notifications-impl/26e` and `epic-dependency-ux-impl/19f2` (hand checks for a person), the second commit `deliver-primitive-impl/37g6` (format of the same fix), `follow-ups/911` and `follow-ups/1341` (found by gx-investigate, not verify).
- **Real or not** and **which check** are my reading of each ticket's text and the collect ticket's `## Table` rows, saved per catch in `docs/research/usage-cost-watch-verify-catches/catch-classes.tsv`. Codes: B bug, L look gap, T test gap, G branch guard or stale test, H harness or fixture fault, P pre-existing or flaky, W wrong check; VE Verification entry, MS Mock states line, FC `gx check --full`, OT other. Calls where the ticket text did not settle it: follow-ups 449, 792 and 851 (the epic touches no file, rated P), `model-switch-impl/35h` (36 failing flows, 2 were this epic's, rated G).

## Catches per week

Dated by ticket creation or commit time. Week starts Nov 10, Nov 17, Nov 24, Dec 1.

| | Nov 10 | Nov 17 | Nov 24 | Dec 1 | all |
| --- | --- | --- | --- | --- | --- |
| epics first verified | 24 | 15 | 17 | 12 | 68 |
| fix tickets | 81 | 36 | 32 | 26 | 175 |
| inline fix commits | 6 | 2 | 9 | 5 | 22 |
| follow-ups | 36 | 14 | 41 | 29 | 120 |
| **all catches** | **123** | **52** | **82** | **60** | **317** |
| real (B+L+T+G) | 93 | 39 | 42 | 33 | 207 |
| B bug | 18 | 16 | 7 | 11 | 52 |
| L look gap | 28 | 6 | 12 | 6 | 52 |
| T test gap | 24 | 3 | 4 | 5 | 36 |
| G guard or stale test | 23 | 14 | 19 | 11 | 67 |
| H harness or fixture | 8 | 1 | 8 | 6 | 23 |
| P pre-existing or flaky | 20 | 10 | 28 | 20 | 78 |
| W wrong check | 2 | 2 | 4 | 1 | 9 |

Fix tickets per epic first verified that week: 3.4, 2.4, 1.9, 2.2. The first week is high.

## Catches by kind, category and check

| kind | B | L | T | G | H | P | W | all |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fix ticket | 41 | 37 | 28 | 60 | 9 | 0 | 0 | 175 |
| inline fix | 3 | 6 | 5 | 5 | 3 | 0 | 0 | 22 |
| follow-up | 8 | 9 | 3 | 2 | 11 | 78 | 9 | 120 |

| check | B | L | T | G | H | P | W | all |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Verification entry (VE) | 39 | 0 | 36 | 10 | 18 | 10 | 7 | 120 |
| Mock states line (MS) | 5 | 52 | 0 | 0 | 3 | 1 | 2 | 63 |
| `gx check --full` (FC) | 7 | 0 | 0 | 57 | 2 | 67 | 0 | 133 |
| other (OT) | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 1 |

- Every Mock states catch is a look gap or a mock fault. Every test gap came from a Verification entry (no test covered a story). `gx check --full` finds mostly branch guard faults (size, raw-style, radius, old-words, stale expectations) and pre-existing failures.
- Role: VE and MS lines are run by parts when the epic has parts (183 catches), FC by the collect ticket (134). Rule used: part for VE and MS, collect for FC, the opener's role otherwise. Only epics with no parts would give "lone", and none of their catches needed it.
- Catalog flow backstop: step 3 of the skill maps the diff to flows, but no ticket or table row marks a flow as coming from the backstop. 0 catches can be proven to come from it. Of the 68 epics only 4 have a lone ticket (rename-chat, coloring generator, newsletter, epic-dependency-ux).

## Catches per epic

Stories is the number of distinct `Story N` units in the epic's verify tickets (a lone ticket can list the whole spec, so it is approximate). "verify $" is the sum of `actual_cost` of the epic's verify tickets. Real is B+L+T+G.

| epic | first verify week | stories | verify tickets | verify $ | fix tickets | inline fixes | follow-ups | total | real | harness | pre-existing | wrong check |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| context-window-impl | 1 | 28 | 6 | 2 | 0 | 1 | 3 | 4 | 1 | 0 | 3 | 0 |
| server-lifecycle-safety-impl | 1 | 29 | 8 | 3 | 3 | 0 | 2 | 5 | 3 | 1 | 1 | 0 |
| dev-mode-impl | 1 | 43 | 17 | 9 | 7 | 1 | 0 | 8 | 8 | 0 | 0 | 0 |
| pr-flow-impl | 1 | 64 | 21 | 11 | 4 | 0 | 3 | 7 | 7 | 0 | 0 | 0 |
| regular-questions-impl | 1 | 49 | 18 | 8 | 8 | 0 | 3 | 11 | 8 | 0 | 3 | 0 |
| chat-interrupt-impl | 1 | 16 | 5 | 2 | 0 | 1 | 4 | 5 | 2 | 0 | 3 | 0 |
| skills-manager-impl | 1 | 35 | 4 | 2 | 0 | 0 | 3 | 3 | 1 | 0 | 2 | 0 |
| bulk-actions-impl | 1 | 53 | 25 | 12 | 8 | 0 | 1 | 9 | 8 | 0 | 1 | 0 |
| chords-impl | 1 | 26 | 7 | 3 | 0 | 1 | 0 | 1 | 0 | 1 | 0 | 0 |
| faster-ticket-authoring-impl | 1 | 66 | 9 | 4 | 3 | 0 | 4 | 7 | 5 | 1 | 0 | 1 |
| scheduled-prompts-impl | 1 | 52 | 17 | 8 | 5 | 1 | 3 | 9 | 6 | 1 | 2 | 0 |
| remove-tcp-impl | 1 | 11 | 3 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| rename-chat-impl | 1 | 42 | 1 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| web-performance-telemetry-impl | 1 | 43 | 12 | 6 | 3 | 0 | 1 | 4 | 3 | 0 | 1 | 0 |
| epic-diff-impl | 1 | 93 | 38 | 20 | 7 | 0 | 0 | 7 | 7 | 0 | 0 | 0 |
| design-drafts-sidebar-impl | 1 | 55 | 20 | 10 | 2 | 0 | 4 | 6 | 5 | 0 | 1 | 0 |
| webui-host-files-impl | 1 | 80 | 21 | 12 | 4 | 0 | 2 | 6 | 4 | 0 | 2 | 0 |
| settings-cleanup-impl | 1 | 55 | 21 | 10 | 2 | 0 | 1 | 3 | 2 | 0 | 1 | 0 |
| better-triage-impl | 1 | 55 | 23 | 16 | 6 | 0 | 2 | 8 | 6 | 1 | 0 | 1 |
| model-switch-impl | 1 | 45 | 21 | 13 | 7 | 1 | 0 | 8 | 6 | 2 | 0 | 0 |
| prompt-box-vi-mode-impl | 1 | 53 | 7 | 3 | 1 | 0 | 0 | 1 | 1 | 0 | 0 | 0 |
| agent-launch-and-recovery-2-2-impl | 1 | 34 | 10 | 4 | 5 | 0 | 0 | 5 | 5 | 0 | 0 | 0 |
| mental-health-impl | 1 | 42 | 15 | 8 | 5 | 0 | 0 | 5 | 5 | 0 | 0 | 0 |
| bg-progress-impl | 1 | 36 | 12 | 6 | 1 | 0 | 0 | 1 | 0 | 1 | 0 | 0 |
| fork-impl | 2 | 41 | 3 | 1 | 0 | 0 | 1 | 1 | 0 | 0 | 1 | 0 |
| remove-herdr-runner-impl | 2 | 17 | 6 | 2 | 1 | 0 | 3 | 4 | 1 | 0 | 2 | 1 |
| epic-status-impl | 2 | 25 | 9 | 3 | 2 | 0 | 1 | 3 | 2 | 0 | 1 | 0 |
| better-code-review-impl | 2 | 34 | 3 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| test-suite-stability-impl | 2 | 77 | 10 | 5 | 3 | 0 | 1 | 4 | 3 | 0 | 1 | 0 |
| draft-history-impl | 2 | 53 | 18 | 8 | 2 | 0 | 2 | 4 | 3 | 0 | 0 | 1 |
| telegram-downloader:family-video-library-impl | 2 | 61 | 20 | 7 | 4 | 0 | 0 | 4 | 4 | 0 | 0 | 0 |
| coloring:generator-impl | 2 | 11 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| initiatives-and-milestones-impl | 2 | 68 | 14 | 7 | 3 | 0 | 3 | 6 | 4 | 0 | 2 | 0 |
| newsletter:newsletter-impl | 2 | 36 | 3 | 1 | 1 | 0 | 0 | 1 | 1 | 0 | 0 | 0 |
| go-test-flakes-impl | 2 | 5 | 1 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| single-owner-session-input-impl | 2 | 47 | 10 | 4 | 4 | 1 | 2 | 7 | 4 | 1 | 2 | 0 |
| stable-e2e-flows-impl | 2 | 34 | 13 | 4 | 7 | 0 | 0 | 7 | 7 | 0 | 0 | 0 |
| push-notifications-impl | 2 | 56 | 13 | 8 | 2 | 0 | 1 | 3 | 2 | 0 | 1 | 0 |
| deliver-primitive-impl | 2 | 63 | 19 | 11 | 7 | 1 | 0 | 8 | 8 | 0 | 0 | 0 |
| notification-alignment-impl | 3 | 61 | 14 | 8 | 5 | 0 | 0 | 5 | 4 | 1 | 0 | 0 |
| better-mocks-impl | 3 | 30 | 8 | 4 | 3 | 1 | 2 | 6 | 4 | 0 | 2 | 0 |
| better-actions-impl | 3 | 60 | 22 | 15 | 4 | 0 | 1 | 5 | 4 | 0 | 1 | 0 |
| queue-question-layout-impl | 3 | 43 | 14 | 7 | 2 | 0 | 3 | 5 | 3 | 0 | 2 | 0 |
| epic-dependency-ux-impl | 3 | 44 | 5 | 3 | 5 | 0 | 1 | 6 | 5 | 0 | 1 | 0 |
| draft-flow-fixes-impl | 3 | 45 | 3 | 2 | 0 | 1 | 1 | 2 | 1 | 0 | 1 | 0 |
| better-diff-impl | 3 | 42 | 15 | 8 | 4 | 0 | 0 | 4 | 4 | 0 | 0 | 0 |
| subagents-impl | 3 | 46 | 13 | 7 | 1 | 2 | 2 | 5 | 3 | 1 | 1 | 0 |
| back-fwd-nav-impl | 3 | 53 | 15 | 10 | 0 | 1 | 3 | 4 | 0 | 1 | 3 | 0 |
| text-box-standard-impl | 3 | 39 | 42 | 30 | 1 | 0 | 7 | 8 | 1 | 0 | 6 | 1 |
| subagent-links-working-card-impl | 3 | 36 | 12 | 8 | 0 | 0 | 1 | 1 | 0 | 0 | 0 | 1 |
| build-from-webui-impl | 3 | 44 | 19 | 12 | 2 | 0 | 1 | 3 | 2 | 0 | 1 | 0 |
| question-detection-impl | 3 | 51 | 54 | 35 | 5 | 0 | 4 | 9 | 5 | 1 | 3 | 0 |
| blf:top-impl | 3 | 75 | 16 | 9 | 0 | 1 | 2 | 3 | 2 | 0 | 1 | 0 |
| one-offs-page-impl | 3 | 61 | 18 | 14 | 0 | 1 | 6 | 7 | 2 | 1 | 3 | 1 |
| chat-draft-skills-impl | 3 | 42 | 9 | 7 | 0 | 1 | 3 | 4 | 0 | 3 | 1 | 0 |
| better-epic-page-impl | 3 | 43 | 14 | 10 | 0 | 1 | 4 | 5 | 2 | 0 | 2 | 1 |
| optimize-triage-impl | 4 | 62 | 64 | 38 | 10 | 1 | 2 | 13 | 10 | 2 | 1 | 0 |
| fresh-limit-impl | 4 | 40 | 32 | 16 | 3 | 0 | 3 | 6 | 3 | 1 | 2 | 0 |
| optimize-ticket-writing-impl | 4 | 70 | 27 | 20 | 1 | 0 | 3 | 4 | 2 | 0 | 2 | 0 |
| better-charts-impl | 4 | 59 | 14 | 10 | 0 | 1 | 9 | 10 | 2 | 0 | 7 | 1 |
| logout-impl | 4 | 60 | 36 | 30 | 6 | 2 | 3 | 11 | 7 | 3 | 1 | 0 |
| pace-judges-impl | 4 | 28 | 14 | 9 | 0 | 1 | 4 | 5 | 2 | 0 | 3 | 0 |
| design-to-initiative-impl | 4 | 32 | 13 | 8 | 3 | 0 | 1 | 4 | 3 | 0 | 1 | 0 |
| usage-non-subscription-impl | 4 | 35 | 23 | 7 | 2 | 0 | 3 | 5 | 3 | 0 | 2 | 0 |
| sidebar-project-name-impl | 4 | 46 | 18 | 8 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| multi-impl-slice-list-impl | 4 | 51 | 14 | 5 | 1 | 0 | 1 | 2 | 1 | 0 | 1 | 0 |
| usage-cost-watch-evolve-cost-impl | 4 | 35 | 4 | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| multi-impl-slices-impl | 4 | 40 | 15 | 6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

- Per checked story: 317 catches over 3106 story units is 0.10 a story (0.07 real). The denominator is approximate (see above), and a catch maps to a story only through free text in the table, so no per-story breakdown is given.
- 8 of 68 epics had no catch, 14 had no real catch. The largest: `optimize-triage-impl` 13, `regular-questions-impl` 11, `logout-impl` 11, `better-charts-impl` 10 (7 of them flakes found by one full check).

## Real or not

- **Real, user-visible (B 52, L 52)**: wrong behaviour (a pill with no accessible name, `skills.pr-text` never read, an epic with an open PR stamped merged, unhold skipping rows) and looks that differ from the mock (the largest group, found by Mock states lines).
- **Real, not user-visible (T 36, G 67)**: tests the spec's Verification asked for that nobody wrote (T, found only by Verification entries), and guard or stale-test failures the epic caused (`TestSizeLimits`, raw-style, radius, old-words, stale expected lists in flows and Go tests). These cost fix tickets but nothing was broken for a user.
- **Harness or fixture faults (H 23)**: a fixture scenario cannot show the story (no outdated-and-working state, no restart of a stopped server, `question` shape with no actionable), a fake lacks a knob, a guard false positive, a flaky flow the epic added, `verify-plan` that cannot read grouped entries.
- **Pre-existing or flaky (P 78, 25%)**: nearly all follow-ups, nearly all found by `gx check --full` ("fails at the merge-base", "flakes under load", "epic does not touch this file"). 67 of the 78 came through the full check; 10 through Verification entries. `better-charts-impl` alone filed 7 flake follow-ups from one run.
- **Wrong check (W 9)**: a story or Verification entry that cannot be checked as written (it points at another story, has no seam or no hand check, contradicts a spec decision), and two mocks that draw something the real page does not (`follow-ups/645`, `1305`). Found by a part reading its ticket.
- Only follow-ups can be P or W. A fix ticket is by definition something the epic had to fix.

## Failures that got through

Search: for each in-scope epic, every ticket created after the epic's last verify ticket finished that names the epic (slug), plus a search for "regress", "came in with", "introduced by" in new follow-ups and one-offs that name an in-scope epic.

- Raw candidates: 300 (166 follow-ups, 15 one-offs, 119 tickets in other epics). Almost all are not escapes: code-review findings filed in batches after the epic merged (code review runs before verify in all 66 epics where both exist, so a review finding is not a verify miss), merge-ticket flakes on main, process follow-ups and later epics that cite the earlier one.
- **Confirmed (4)**: bugs in an epic's own code found after its verify passed.
  - `pr-flow-impl`: `gx:follow-ups-archived/285`, spec story 59 (a running Merge ticket should finish and merge after a switch to `pr`) is not met; found by an implement agent testing story 59. Verify had only filed a test-gap follow-up for it (`follow-ups/192`).
  - `optimize-triage-impl`: `gx:follow-ups-archived/1122`, every rescan loads the whole project once per finished judge; a regression from `optimize-triage-impl/95b`, found by the CPU watchdog.
  - `pace-judges-impl`: `gx:follow-ups-archived/1284`, the Judge pace re-reads the run log per waiting judge; came in with `pace-judges-impl/08`, found by the CPU watchdog.
  - `pace-judges-impl`: `gx:follow-ups-archived/1306`, a flaky test the epic added, found by `/gx-bump`.
- Unclear, not counted: `gx:follow-ups-archived/617` (`remove-herdr-runner-impl`, Start over refused on the leftover fixture: a product defect or a fixture gap, the follow-up says it does not know; verify had fixed a similar story 9 finding in `28a`).
- **Reliability**: low, and a floor. There is no link from a later bug to an epic or story. The scan finds only tickets that name the epic's slug. A bug filed without naming the epic, or found by a person and fixed in a commit, is missed. 300 raw hits cost a manual read; I read the titles and sources of all that were bugs by category or by title, not every body. The Table summary of each collect ticket was not used for this.

## Spread

- Weekly catches (all): mean 79.2, sd 27.5 (35% of the mean). Epics first verified per week: 24, 15, 17, 12. Catches per epic first verified: 5.1, 3.5, 4.8, 5.0. So the weekly count follows the number of epics; the per-epic rate is steadier but the first week was high.
- Per epic over the 68: all catches mean 4.66, sd 3.03, median 5; real mean 3.04, sd 2.55. Fix tickets mean 2.57, sd 2.58. Fix plus inline fixes mean 2.90, sd 2.64.
- Size matters: correlation of catches with verify tickets 0.66, with verify cost 0.65, with story units 0.43. So compare per epic, or per verify ticket, not per week.
- Detectable change: with two arms of 34 epics each (about 2 weeks of this load), the sd of the difference in fix tickets per epic is 0.63, 24% of the mean 2.57 (23% for real fix plus inline). One sd, about 25%, is noise. A drop must be about 50% (2 sd) to be called real. This assumes independent epics and the same epic mix; a quiet fortnight with few epics widens it.
- Drift: fix tickets per epic fell from 3.4 (first week) to about 2 (last three weeks). Use a fresh 2-week "before" run from the same script just before the change ships, not this 4-week baseline.

## Repeatable count

Run from the repo root (reads the ticket store and the git repos named in each `project.json`, writes nothing):

```
python3 -I docs/research/usage-cost-watch-verify-catches/count-verify-catches.py --from 2026-11-10 --to 2026-12-07
```

- `--md` adds the per-epic Markdown table above. `--detail` lists every catch with its title and source text. `--escapes` lists raw "after verify" candidates (manual triage needed). `--tz` sets the offset (default +02:00). `--store` overrides `gx tickets root`'s parent. `--classes FILE` uses another classification file.
- The counts of fix tickets, inline fixes and follow-ups per epic and per week need no classification. The category and check tables read `catch-classes.tsv`; a catch without a row there is shown as `?`. For the after-ship run, add rows or accept the `?` and compare totals, fix tickets and inline fixes.
- The "before" run for the watch should use the same command with the 2 weeks before the change ships, then the 2 weeks after. The script is read-only and takes about 2 seconds.
- Sample: the command above printed the totals in this file: 68 epics, 175 fix tickets, 22 inline fixes, 120 follow-ups, 317 catches.

## Caveats

- Follow-up matching is text based (Source names the epic and says verify, or names one of its verify tickets). Recall is not measured. Known misses: a follow-up whose Source names neither.
- `original_address` is not unique across the store (957 values repeat among follow-ups, because numbering restarted per archived follow-up epic). The script keys follow-ups by their original address plus project; inside this window each key was unique.
- A collect table row names an inline fix by the commit hash it had when written. Rebases changed the hash, so rows could not be joined to the final commits. The check for inline fixes was set by reading the collect ticket's table text.
- A part that finds an issue and a collect ticket that decides it are counted once, at the collect's output (the fix ticket or follow-up). A finding with no fix ticket, follow-up or inline commit (for example one left `unchecked` or accepted) is not counted.
- No gx tool misbehaved enough to file a follow-up.

## Claim list

| claim | proof | commit |
| --- | --- | --- |
| A part never fixes, never commits and opens no ticket; a collect or lone ticket opens fix tickets as children and commits inline fixes with subject `<epic>/<ticket id>: <what changed>` | `skills/gx-verify-epic/SKILL.md`, "Roles", steps 4 and 6 ("Findings", "Opening tickets") | 47ffce33f |
| The role is the `Role:` line; no line means lone | `skills/gx-verify-epic/SKILL.md`, "Roles" | 47ffce33f |
| Collect and lone tickets write a `## Table` with a covering check and a finding column | `skills/gx-verify-epic/SKILL.md`, step 5 | 47ffce33f |
| Agent commits carry a `Ralph-Loop-Ticket: gx:<epic>/<id>` trailer | `git -C . log -1 --format=%B 48f759da8` | 47ffce33f |
| Done epics are kept under `<project>/.archive/<epic>/` in the ticket store | `gx tickets show gx:optimize-triage-impl` prints a path under `.archive/` | 47ffce33f |
| In all 66 gx-project epics with both a code-review and a verify ticket (first verify claimed from Nov 10), the review finished before the first verify ticket was claimed | the `order.py` script in Probe commands | 47ffce33f |
| The window holds 68 epics, 175 fix tickets, 22 inline fixes, 120 follow-ups | the count command above | 47ffce33f |

## Probe commands

```
export R=$(git rev-parse --show-toplevel)
cd "$R"
python3 -I docs/research/usage-cost-watch-verify-catches/count-verify-catches.py --md --escapes
```

`order.py` (code review before verify; the claim above). Save it to `$SCRATCH/order.py` and run `python3 -I $SCRATCH/order.py`. Set `SCRATCH` to any scratch folder.

```python
import re, pathlib, collections
root = pathlib.Path.home() / ".local/share/gx/tickets/gx"
res = collections.Counter()
rows = []
for base in (root, root / ".archive"):
    for ed in sorted(base.iterdir()):
        iss = ed / "issues"
        if ed.name.startswith(".") or not iss.is_dir():
            continue
        v, cr = [], []
        for f in iss.glob("*.md"):
            t = f.read_text()
            m = re.match(r"---\n(.*?)\n---", t, re.S)
            if not m:
                continue
            fm = m.group(1)
            ty = re.search(r"^type: (\S+)", fm, re.M)
            cl = re.search(r"^claimed_at: (\S+)", fm, re.M)
            dn = re.search(r"^done_at: (\S+)", fm, re.M)
            if not ty or not cl:
                continue
            if ty.group(1) == "verify":
                v.append((cl.group(1), dn.group(1) if dn else "", f.name))
            if ty.group(1) == "code-review":
                cr.append((cl.group(1), dn.group(1) if dn else "", f.name))
        if v and cr and min(x[0] for x in v) >= "2026-11-10":
            vf, vl = min(x[0] for x in v), max(x[1] or x[0] for x in v)
            cf, cl_ = min(x[0] for x in cr), max(x[1] or x[0] for x in cr)
            order = "review-before-verify" if cl_ <= vf else ("verify-before-review" if vl <= cf else "overlap")
            res[order] += 1
            rows.append((ed.name, order))
print(res)
```

`regress.py` (post-merge regressions that name an in-scope epic). It reads the epic list from the count script's output. Save it to `$SCRATCH/regress.py` and run `python3 -I $SCRATCH/regress.py`.

```python
import re, sys, pathlib, subprocess, os
store = pathlib.Path.home() / ".local/share/gx/tickets"
script = pathlib.Path(os.environ["R"]) / "docs/research/usage-cost-watch-verify-catches/count-verify-catches.py"
out = subprocess.run(["python3", "-I", str(script)], capture_output=True, text=True).stdout
epics = sorted({line.split()[0] for line in out.splitlines() if re.match(r"^[a-z0-9-]+-impl(-\d+)? ", line)}, key=len, reverse=True)
pat = re.compile(r"(?<![\w-])(%s)(/\w+|(?![\w-]))" % "|".join(map(re.escape, epics)))
for p in store.glob("gx/**/issues/*.md"):
    if "follow" not in str(p) and "one-offs" not in str(p):
        continue
    m = re.match(r"---\n(.*?)\n---\n(.*)", p.read_text(), re.S)
    if not m:
        continue
    fm, body = m.groups()
    c = re.search(r"^created_at: (\S+)", fm, re.M)
    if not c or c.group(1)[:10] < "2026-11-10":
        continue
    if not re.search(r"regress|came in with|introduced by|broken by", body, re.I):
        continue
    hits = {m.group(1) for m in pat.finditer(body)}
    if hits:
        title = (re.search(r"^# (.+)$", body, re.M) or [None, p.stem])[1]
        print(c.group(1)[:16], "/".join(p.parts[-4:-2]), p.name[:6], "|", title[:90], "|", ",".join(sorted(hits))[:80])
```

The "got through" triage and the classification in `catch-classes.tsv` were done by reading the `--detail` output (titles, fix-ticket text, follow-up Source and the collect tables); that step is manual and has no command.

## Findings file sections

Answer, Method and data, Catches per week, Catches by kind category and check, Catches per epic, Real or not, Failures that got through, Spread, Repeatable count, Caveats, Claim list, Probe commands.
