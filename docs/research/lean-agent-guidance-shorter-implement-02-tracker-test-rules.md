# Rule inventory: the tracker guide and the shared test rules

Ticket `gx:lean-agent-guidance-shorter-implement/02`. Base commit `d7ff80f13`.
Sizes are `wc -w` words: `skills/gx-local-tracker.md` 3,877 (24,302 bytes),
`skills/gx-test-guidelines/SKILL.md` 2,022 (11,063 bytes).

## Summary

| File | Now | Delete | Merge | Shorten | After (estimate) |
| --- | --- | --- | --- | --- | --- |
| `gx-local-tracker.md` | 3,877 | 73 | 100 | 887 | about 2,800 |
| `gx-test-guidelines/SKILL.md` | 2,022 | 149 | 100 | 118 | about 1,650 |

The savings are my estimates of the new length of each rule. No new text was drafted or tested.

- Most of the tracker is current and pinned. The gain is from shorter wording, not from dropping rules.
- Parts of the tracker are stale (see [Disagreements and stale text](#disagreements-and-stale-text)). Fix these even if nothing is cut.
- Per the map's own measurement (not rechecked), about 1 implement ticket in 100 opens the tracker and
  1 in 20 opens the test guidelines. A trim here will mostly help Design, review, merge and verify sessions.
- I saw no test that checks that a `#heading` link resolves. In the probe, removing the heading
  `## Frontier` or `## Who writes which status` failed no test, though other files link to both.
  A trim that renames a heading must update the links by hand (list below).

## How to read the tables

- **Added**: first commit that holds the rule's wording (`git log -S`), old file name included. Later rewrites are not listed.
- **Failure**: what the commit or ticket names. "none named" means the commit subject and, where I read it, the ticket name no failure. I did not read every ticket.
- **Code**: `file:line` that enforces the rule. "no" means I found no enforcement, not that I proved there is none.
- **Pin**: the test that fails when the rule's paragraph is deleted (mutation probe). `-` means no test failed.
- Test files: `CR` = `skills/skilltext/check_rules_test.go`, `DR` = `skills/skilltext/designtext/gx_design_rules_test.go`,
  `DH` = `skills/skilltext/designtext/helpers_test.go`, `BT` = `skills/bundle_test.go`,
  `TC` = `skills/tracker_clause_test.go`, `TR` = `skills/skilltext/test_rules_test.go`.
- Each row is used by the skills listed for its heading in [Who uses each tracker heading](#who-uses-each-tracker-heading).

## Who uses each tracker heading

Links with an anchor (`rg 'gx-local-tracker\.md#' skills`):

| Heading | Linked from |
| --- | --- |
| `#skill-conventions` | gx-ci-fix, gx-code-review, gx-design (`SKILL.md`, `review.md`, `spec.md`, `final-review.md`), gx-evolve, gx-implement, gx-merge, gx-research, gx-to-tickets (`publishing.md`), gx-ui-check (`MOCK-TERMINAL.md`), gx-verify-epic (`collect-and-lone.md`), gx-wayfinder (`SKILL.md`, `CHART.md`) |
| `#iteration-summaries` | gx-code-review, gx-implement, gx-merge, gx-verify-epic (`collect-and-lone.md`) |
| `#a-check-that-outlasts-the-shell-limit` | gx-implement, gx-verify, gx-verify-epic (`collect-and-lone.md`) |
| `#tool-names` | gx-ui-check (`MOCK-TERMINAL.md`) |
| `#frontier` | gx-tracker-forking, gx-tracker-maps |
| `#reading-writing-and-validating` | gx-tracker-forking |
| `#who-writes-which-status` | gx-tracker-frontmatter |

Links to the whole file, with what the caller wants from it:

- Announce-and-stop: gx-code-review, gx-one-off, gx-evolve, gx-tdd, gx-verify-epic, gx-merge, gx-implement (`stuck.md`), gx-ui-check.
- Tool names table: gx-implement, gx-resolving-merge-conflicts, gx-ui-check (`FIXTURE.md`).
- "Write a body once": gx-follow-up, gx-to-tickets (`publishing.md`).
- Layout, verbs and frontier in general: gx-design, gx-implement, gx-investigate (says the tracker is authoritative), gx-to-tickets, gx-pr-text, gx-resolving-merge-conflicts, `gx.md`, the seven role files.

Whole-file pins: the size cap of 30,000 bytes (`skills/skilltext/doc_size_test.go:14`), the `go:embed` list
(`skills/bundle.go:19`), neutral tool wording outside `## Tool names` (`BT:885`), and
`cmd/skills/skills_test.go:108`. `harness/systemprompt.go:31` holds a byte-equal copy of the marked block.

## Tracker rules: intro, layout, reading and writing

| Rule (first words), words | Added, failure | Code | Also stated / disagrees | Pin | Action (saves) |
| --- | --- | --- | --- | --- | --- |
| Intro "The issue tracker for this repo…", 81 | `05c951370`; none named (stops use of a hosted tracker) | no | `gx.md:57` | - | shorten: keep "local tracker, not hosted" and "authoritative" (31) |
| Role files list, 90 | `429c8e379` (fu-96a): the 48KB file was over the 30K shell limit | size cap test | each role file links back | - (links checked for the file only) | keep (0) |
| "**Always resolve the root** with `gx tickets root`", 89 | `f54f1e23a`, `739041661`; agents guessed a ticket dir in a worktree | no | `.ai/index.md:29` | - | shorten: drop the repeated "never" clauses (49) |
| "For a read-only count or search across all projects", 60 | `739041661`; archived sentence `44029fe4c` | every write verb refuses an archived epic (`tickets/archivewrite`) | `gx-to-tickets/writer.md` (`CR` archived case) | `CR:93`, `CR:524` | shorten, keep the 4 pinned phrases (15) |
| "One feature/epic per directory" 6 + "One file per ticket" 16 | `05c951370`, `739041661` | `gx tickets add` names the file | frontmatter role file | - | merge into one line (6) |
| "**List the epics**", 48 | `3cda6d68a`; none named | n/a | `gx-code-review/SKILL.md:34` | - | shorten: the command and "do not list the folder" (28) |
| "A spec or plan… `docs/specs/`", 28 | `05c951370`, `d2de77e69` | no | gx-to-spec | - | keep |
| "A `gx-wayfinder` map lives in…", 94 | `8bf0e54dc`; map epics became hand-driven | map epics have no frontier (`ralphloop/schedule/schedule.go:86`) | `gx-tracker-maps.md` Map epics; gx-wayfinder | - | shorten to the path, `kind: map`, never scheduled, link (59) |
| "A ticket **identifier**", 33 | `05c951370` | filename loader | forking and frontmatter role files | - | keep |
| "canonical **address**", 75 | `b2f75797e`; bare slug outside a project made a stray tracker (`ce9d141d5`) | unknown project refused (`cmd/ticketsflow/tickets_epic_add.go:22`) | - | `CR:506` "not file paths" | shorten the project-prefix sentences (20) |
| "**Validate a ticket**", 63 | `05c951370`; overlap clause `6481a15e4` (4 tickets conflicted, over 110K tokens) | `cmd/ticketsvalidate/ticketsvalidate.go:45` | gx-to-tickets, gx-implement (`CR` claim case) | - | keep |
| "**Read the full field/enum reference**", 26 | `05c951370` | `gx tickets schema` | frontmatter role file | - | keep |
| "**Update fields**… Never hand-edit", 45 | `05c951370` | `set` validates; hand edits are not blocked | frontmatter role file | - | keep |
| "**Create a ticket**", 90 | `05c951370`, flags `1e61ed627` | `cmd/tickets/tickets_add.go:226` refuses a field set twice | forking role file, to-tickets | - | merge with "Allocate an ID" into one `add` rule (71 for both) |
| "**Allocate an ID atomically**", 81 | `6801026a3`; concurrent forks; bare epic name `ce9d141d5` | filesystem lock in `add`; `tickets_add.go:301` | forking role file | - | merge, see above |
| "**Address a ticket**… Never read or write a ticket file by path", 168 | `c7cf25bc9`; `--brief` `b1bfed1a7` (large output) | no hook for path reads | `gx-implement/SKILL.md:47`, `gx-one-off:15`, `gx-evolve:24`, `gx-code-review:34` | - | shorten the `show` output details; `--help` has them (not checked) (58) |
| "**Write a body once**", 82 | `50aa6f992`: agents used `cat >` heredocs and wrote bodies twice | heredoc refusal `cmd/agent/agent_guard.go` (`guardBashReason`) | `gx-shell-rules.md`, `GXShellSentence`, gx-follow-up, to-tickets | - | shorten: the guard explains itself on refusal (32) |
| "**File a follow-up**" 38, "**Close a follow-up**" 15, "**Move…**" 15 | `6245e50bf`, `429c8e379` | category required (`cmd/ticketsflow/tickets_follow_up.go:68`); `BT:961` allows `follow-up add` only here and 3 files | `gx-tracker-follow-ups.md:27,46`; `gx-tracker-epics.md:23` | - | shorten to two role-file links (38) |
| "### From `draft` to `open`", 123 | `6801026a3`: an empty new ticket could be claimed | `checkBodyBeforeOpen` (`cmd/tickets/tickets_set.go:844`) | frontmatter role file `status` | - | shorten to 2 sentences (73) |

## Tracker rules: frontier, status, claiming, resolution

| Rule (first words), words | Added, failure | Code | Also stated / disagrees | Pin | Action (saves) |
| --- | --- | --- | --- | --- | --- |
| "The **frontier** is…", 78 | `05c951370` | `schedule.go:86` | maps role file, frontmatter `blocked_by`, to-tickets `publishing.md:182`. **Stale**: skips `needs-answer`/`needs-repair`, omits `paused` | - | shorten, fix the status list (18) |
| "A `type: code-review` ticket is exempt", 29 | `08e9dc999` | derived status in `tickets/status.go` (not checked line by line) | frontmatter role file | - | keep |
| "Who writes which status" intro, table and map exception, about 181 | `b2f75797e`, `6245e50bf` | `tickets_set.go:393,474` refuses and names the verb | frontmatter role file; `gx tickets schema`. **Stale**: rows `needs-answer` and `needs-repair` | - | shorten; one `paused` row replaces two (51) |
| "An agent never claims a ticket", 68 | `b2f75797e` | server claims (`server/sched/run.go:88`). "Refuses if it changed since the scheduler decided": no such check found there or in `ralphloop/ticketops/claim.go` | - | - | shorten to the first 2 sentences (38) |
| "An iteration agent never writes a terminal status", 64 | `b2f75797e`, `54da1c3c8` | `tickets_set.go:683` | `gx-implement/SKILL.md:338-345` | - | shorten (19) |
| "A ticket closed by a mid-flight fork", 23 | `429c8e379` | n/a | forking role file | - | delete here (23) |
| "**paused, class answer**" 53, "**class repair**" 30 | `a8d58867b` | `ralphloop/ticketops/claim.go:72,105` | repair role file; `gx tickets schema` | - | shorten to 2 short lines (48) |
| "**released, back to open**", 69 | `3331c953a` (fu-88): a blocked agent had no way to free its claim | `server/ticketops/block.go:63`; refused with commits | `gx-implement/stuck.md` (`CR` blocked sibling) | `CR:381` "`gx tickets block`" | shorten (19) |
| "A ticket finished with zero commits", 29 | `05c951370` | finish guard (`cmd/tickets/tickets_finish_guard.go:30`) | `gx-implement/SKILL.md:347` | - | merge into the "finished" rule (15) |
| "`status: done` means only…", 73 | `6801026a3` | `tickets/status.go:195` (waiting-for-children) | frontmatter role file. **Disagrees**: ends "always a plain `--status done`", which an agent may not write | - | shorten, delete the last sentence (28) |

## Tracker rules: skill conventions and tool names

| Rule (first words), words | Added, failure | Code | Also stated / disagrees | Pin | Action (saves) |
| --- | --- | --- | --- | --- | --- |
| "Ask for a tier, never a model", 40 | `b2c5ecc75`; model names went stale in skills (inferred from the subject) | `gx agent model` | many skills | `DR:87` | keep |
| "Effort" 23 + "On empty output" 13 | `6b46f2901` | no | `gx-research/SKILL.md` caller section | `DR:87` (4 phrases) | merge (8) |
| "On Codex, if the spawn call has no model", 27 | `6245e50bf` | no | - | `DR:87` | keep |
| "Shell rules", 17 | `d1ec5c3b2`: agents lost turns to guard refusals | guard in `cmd/agent/agent_guard*.go` | `gx-shell-rules.md`, `GXShellSentence` | `CR:442` | keep |
| "Start every subagent in one turn, then wait", 100 | `5e0134113`, wording `1550edb4f` (fu-30/48); ready-fu-3/60: 1200s and 3600s `ScheduleWakeup` stopped tickets | no | `gx-implement/SKILL.md:86-90`; `GXWaitSentence` | `DR:111`, `DH:24` (also the bold first words) | shorten, keep pinned phrases (30) |
| "On a tier override, use `fork_turns: none`", 16 | `5e0134113` | no | `gx-to-tickets/publishing.md:39` | `DH:24` uses it as a section end | keep |
| "Parallel cap", 17 | `5e0134113` | no | gx-code-review, to-tickets link here | - | keep |
| "Never use worktree isolation", 14 | `5e0134113`; none named | no | - | - | keep: a safety rule with one home |
| "Read a callee skill's `SKILL.md` by path", 14 | `5e0134113`; `disable-model-invocation` skills are not listed by the Skill tool (`BT`, code-review test) | no | `gx-code-review/SKILL.md:91` | - | keep |
| "Read large docs with the file read tool", 24 | `fe95fe4cc` (fu-96b): shell output is cut at 30K | size cap test | - | `DR:715` | keep |
| "Never read `~/.config/gx/config.json`", 23 | `54a0f934e` (ready-fu/35): config secrets reached transcripts | `cmd/agent/agent_guard_config.go:24` | `gx-shell-rules.md` last line; gx-investigate | `DR:729` | keep: a safety guard |
| Tool names intro and table, about 182 | `5e0134113`: neutral wording for Codex | `BT:885` enforces the wording | - | `BT:885` (all rows but the Monitor row) | keep |
| "Load a deferred tool before its first call", 65 | `371fdac41` (fu-07/38): `Monitor` without its schema failed, then agents polled | no | `.ai/index.md:131` | - | shorten (30) |
| "### A check that outlasts the shell limit", 86 | `d9d5f5aea` (fu-30/126): an agent wrote an `until` loop | no | **Disagrees** with `.ai/index.md:129-132` | `CR:348`, `DH:24` | keep |

## Tracker rules: announce-and-stop, answers, summaries

| Rule (first words), words | Added, failure | Code | Also stated / disagrees | Pin | Action (saves) |
| --- | --- | --- | --- | --- | --- |
| Marked block "Never use the AskUserQuestion tool…", 375 + 2 markers | `b939e579b`, `fd170c2f1` (webui-unpark/37); interactive tools block the pane | `AskUserQuestion` disallowed (`agentrunner/agentrunner.go:158,167`); Codex hook `guard-question` | injected into loop agents (`harness/systemprompt.go:14-31`) | `BT:707`, `BT:736`, `TC:9` | keep verbatim: Design and chat sessions do not get the injected copy (Design: not checked) |
| "Do not call `ListAgents` in a loop", 7 | `14e368dba`; moved after the block in `d85da5c90` | tool removed from queued launches | not in the loop prompt on purpose | `TC:9` | keep |
| "The block above is also the GX system prompt", 30 | `bb85efb9c` | `BT:736` | - | - | shorten (15) |
| "Interactive tools block the pane", 11 | `ba40c8467` | see the block row | the block's first sentence | - | delete (11) |
| "`ask` validates the body…", 87 | `ba40c8467`, `49f94a1e4` | `gx tickets ask` refuses bad input; `set` refuses `asking` with no question | questions role file | - | shorten: keep "do not write `asking` yourself" (42) |
| "Server down? … Retry `ask`", 17 | `985ae920c` moved it here | `server/wire/queue.go:102` (refusal) | - | `BT:707` | keep |
| "This is **not a fork**", 23 | `b939e579b` | no | - | - | keep |
| "A person replies with `gx tickets answer`", 47 | `ba40c8467` | `gx tickets answer` | - | `BT:707` | keep |
| "If your agent is gone… **answered**", 66 | `ba40c8467` | derived state | repair role file | - | shorten (31) |
| "**Pause rounds** block", 28 | `a8d58867b` | `tickets/ticketlog/rounds.go` | - | `BT:707` | keep |
| "**Blockers** block", 70 | `bf2b8fbc9` (fu-27/70: agents redid blocker work), short form ready-fu/62 | `cmd/tickets/tickets_show_blockers.go:17` | `gx-implement/SKILL.md:51`; `CR` blockers case | - | shorten: the output explains itself (45) |
| "`gx tickets log`", 15 | `ba40c8467` | verb | - | `BT:707` | keep |
| "A claim after a resume with no answer", 39 | `9e20c3da4` last edit; `ba40c8467` added | the launch note says it (the rule's own words; not checked in code) | - | - | delete (39) |
| "## Iteration summaries" intro and command, 50 | `d1d6fb695`, `b26aeed4b` (fu-27/28: broken hand-built headings) | `gx tickets summary add` | format inlined in gx-implement, gx-code-review, gx-merge, verify (`CR` `inlinedSummaryFormat`) | `CR:381` | keep |
| "The five bullets are…" (Red-first, Went wrong, overrun, gx entry), 220 | `32e1b435b`, `4023596a0` (two agents hid deviations), `8a246e3dd`, `8bf7e3d7d` (agents gave weak `no:` reasons), `def0d9818` (3.4x overrun passed) | `cmd/tickets/tickets_summary.go:35-93`, `tickets_finish_guard.go:283-319`; "Went wrong: Nothing" rule is not in code | `gx-implement/SKILL.md:56,326-331`, gx-tdd | `CR:381`, `CR:387`, `CR:479` | shorten: the refusals state the form (70) |

## Test guidelines: who uses it and what pins it

Readers of the whole file: gx-implement (before the first test and again before finishing,
`SKILL.md:113,299`), gx-tdd (`:100`), gx-test-review (`:21`, the code-review test axis), gx-go-tests,
gx-vitest-tests and gx-playwright-tests ("Read those first"), `.ai/index.md:119`.
Only `#repeat-runs` is linked by anchor: gx-implement, `e2e.md`, gx-tdd, `gx-failing-tests.md`,
`gx-flake-tickets.md` (pinned at `CR:77-80`). gx-test-review names the six cost rules by heading (`TR:293`).

Pins on the file:

- Every `##` heading needs `**Why:**` and `**Fix:**` (`TR:197`, `checkRuleHeadings`). This pins all 31 rules' two bullets.
- Heading and number anchors for the cost rules, size tiers and "Tests never retry themselves" (`TR:197-216`).
- Repeat-run phrases (`CR:74`). No gx command, `scripts/` path or `.ai/index.md` (`TR:621`).
- Frontmatter (`BT`), embed list (`skills/bundle.go:19`).

Merging or deleting a whole rule fails a test only for the anchored headings.

## Test guidelines rules

Sources: `c4bc3a610` (slow-tests-impl/15) added 11 rules from
`research/slow-tests-root-causes:docs/research/slow-tests-02-root-causes.md` section 5 (its counts are
quoted below, not remeasured). `23bf94bf0` (test-suite-stability-impl/40) added rules from the
"Lessons" sections of the `docs/research/test-*.md` reports. `1dd69fb3e` (faster-go-tests-impl-1/05)
added the cost rules and size tiers as a design choice, with no failure named.

"Go" means `skills/gx-go-tests/SKILL.md`, which says the general point stays in the guidelines.

| Rule, words | Added, failure | Code (gx repo only) | Also stated / disagrees | Action (saves) |
| --- | --- | --- | --- | --- |
| Timer-count assertions, 66 | `c4bc3a610`: 50 ms and 9 ms tests | no | test-review "Timing assumptions" | keep, take in "States shorter" |
| Product waits with no test override, 72 | `c4bc3a610`: 30 s ready wait, 7 runs | no | `gx-implement/SKILL.md:300` | keep |
| State reads without a wait, 55 | `c4bc3a610`: flow 57 | `sleepguard` bans new sleeps | Vitest "Wait on what you read"; Playwright "A state read follows an expect"; `gx-implement:107` | keep |
| Waiting on the wrong signal, 112 | `23bf94bf0`: listening socket, tty echo | no | Go "Readiness signal" (same text) | shorten (32) |
| Counters that do not count the event, 62 | `23bf94bf0`: server-packages lessons | no | Go "Counters" | merge with "Baseline" (40 for both) |
| Baseline taken at the wrong time, 72 | `23bf94bf0` | no | Go "Baselines" | merge, see above |
| Quiet window as completion, 54 | `23bf94bf0` | no | Go "Quiet windows" | merge into "Waiting on the wrong signal" (35) |
| Nested waits that outgrow the limit, 56 | `23bf94bf0` | hang limit in `gx check` | Go "Nested waits"; test-review | keep |
| Cleanups that fail on "already gone", 53 | `23bf94bf0`: one panic ended the binary | no | Go "Cleanups"; test-review | keep |
| States shorter than a scheduling delay, 43 | `23bf94bf0`: 1 s countdown | no | Go "Short timers" | merge into "Timer-count" (25) |
| Races proved by luck, 89 | `23bf94bf0`: 0 of 80 against 0 of 80 | no | Go "Fault injection"; Vitest "Prove a race"; **disagrees** with Playwright "Prove a rare flake under load" | shorten and settle the Playwright case (24) |
| What not to test, 71 | `1dd69fb3e` | no | test-review cost and delete rules | keep |
| One test per behavior, 45 | `1dd69fb3e` | no | test-review | keep |
| State over interactions, 39 | `1dd69fb3e` | no | test-review; `gx-tdd/SKILL.md:81` | keep |
| Real fast objects over mocks, 41 | `1dd69fb3e` | no | test-review; `gx-tdd/mocking.md` | keep |
| Test through the public API, 32 | `1dd69fb3e` | no | test-review; `gx-tdd/tests.md:5` | keep |
| The smallest test that can fail for the bug, 48 | `1dd69fb3e` | `playwrightguard` flow cap | test-review "Test level"; Playwright "Write an e2e only when…"; `.ai/index.md` | keep |
| Size tiers, 106 | `1dd69fb3e` | slow limit (`check/run.go:505`), budgets (`budgetguard`), spawns (`spawnguard`) | Go "Package budgets"; **disagrees** with `.gx/config.json:74` (Playwright 45 s) | shorten, fix the limit wording (21) |
| Tests never retry themselves, 70 | `1dd69fb3e` | `check/retry.go:16` reruns once and warns | Go "Process limits", Vitest, Playwright | keep: a gate guard |
| Repeat runs, 98 | `c12a0a00c` (fu-30/24): agents built shell `for` loops on Vitest | `gx brief … --repeat` | `gx-flake-tickets.md:16`; `e2e.md`; Playwright rare flake (18 to 20 under load) | keep: pinned and linked |
| A long timeout for a missed event, 65 | `23bf94bf0`: 30 s Once test | no | Go "Timeouts for missed events"; Vitest "Never fix a timeout…" | keep |
| Classifying failures by signature, 60 | `23bf94bf0`: 17 of 18 logs `started no turn` | no | Go "Failure signatures" | keep |
| Host binary assumed, 73 | `c4bc3a610`: `claude` missing, 12 CI runs | `envguard` covers env reads only | Go "Real machine state"; test-review "Isolation" | shorten (18) |
| Shared ids and state, 51 | `c4bc3a610`: one conversation id | no | Go "Test state" (Go form) | keep |
| Exact-count ratchets, 59 | `c4bc3a610`: 10 red CI runs | `.gx/config.json:12-15` runs the guards | none | delete, see below (59) |
| Generated-file drift, 43 | `c4bc3a610`: 4 CI runs | `scripts/webtypes-check.sh` in the `full` command | none | delete (43) |
| Hidden failure causes, 68 | `c4bc3a610`: `no output line: EOF`, 20 runs | no | Go "Child stderr"; test-review "Diagnostics" | keep |
| Presentation text as a comparison key, 83 | `23bf94bf0`: a card title change broke another package | no | Go "Wire fields" (same text) | shorten (23) |
| Wall clock, 45 | `c4bc3a610`: 4 runs, not reproduced | no | Go "Clocks" | keep |
| Stale assertions, 57 | `c4bc3a610`: flow 22, 28 CI runs | no | `gx-implement:105-108`; Playwright "Update the flow" | keep |
| Fail-fast hiding a platform, 47 | `c4bc3a610`: macOS cancelled in 40 of 46 runs | `.github/workflows/ci.yml:12` | none | delete (47) |

The three deletes are a judgement call. Those rules guard real past failures, but they are about CI and
repo setup, not about writing a test, and gx now enforces all three for itself. Other projects that use
this portable skill get no such enforcement. To keep that, keep them and save 149 words less.

## Disagreements and stale text

1. `gx-local-tracker.md` Frontier and status table name `needs-answer` and `needs-repair`. The server
   writes `paused` (`ralphloop/ticketops/claim.go:72,105`); the old values are read through a shim
   (`tickets/schema/pause.go`, `ShimLegacyPause`). `gx-tracker-frontmatter.md:24` already says `paused`.
2. The tracker's Resolution section ends "closing a ticket that forked is always a plain `--status done`".
   The same section and `cmd/tickets/tickets_set.go:474` say an agent may not write `done`.
3. The tracker says a background `gx check` is waited on by notice only, "Do not start a Monitor".
   `.ai/index.md:129-132` says to "wait with Monitor" for `gx check --full`. The index is in scope for this Design.
4. Test guidelines: "Use repeats under load to find the shape of a failure, not to prove a fix."
   `gx-playwright-tests` "Prove a rare flake under load" proves with `--repeat-each` under load.
5. Size tiers says a test over 20 s is a gate failure. `.gx/config.json:74` allows Playwright 45 s. The
   portable file also calls the tiers "this project's own choice" and names a "per-package budget gate".
6. Stale pointers into the tracker: `gx-verify-epic/SKILL.md:15` sends the reader to it "for the `verify`
   ticket type", which it does not describe (the frontmatter role file does).
   `gx-ui-check/SKILL.md:24` says to follow "When only a person can answer" in the tracker; that heading
   is in `gx-implement/SKILL.md:154`.

No follow-up was filed: these are text faults in the files this Design edits or links, not a gx command
that misbehaves.

## Not checked

- The savings are estimates. No shortened text was written or run against the tests.
- The mutation probe deletes one paragraph at a time. A phrase stated twice, or a pin that only a
  rewrite breaks (an added banned word, a moved section), does not show.
- It ran the `skills`, `skilltext` and `designtext` test packages from binaries built once. Embedded-file
  tests saw the unchanged bundle. `cmd/skills` and `harness` were not part of the probe.
- Whether a Design or chat session gets the ask rules from anywhere but the tracker.

## Probe commands

`$REPO` is a checkout at `d7ff80f13`, `$P` an empty scratch directory. Save the two scripts below as
`$P/pins.py` and `$P/added.sh`.

```bash
mkdir -p "$P/copy" "$P/bin"
rsync -a --exclude .git --exclude node_modules "$REPO/" "$P/copy/"
cd "$REPO"
go test -c -o "$P/bin/skills.test" ./skills
go test -c -o "$P/bin/skilltext.test" ./skills/skilltext
go test -c -o "$P/bin/designtext.test" ./skills/skilltext/designtext
python3 -I "$P/pins.py" "$P/copy" "$P/bin" skills/gx-local-tracker.md skills/gx-test-guidelines/SKILL.md > "$P/pins.txt"
bash "$P/added.sh" "$REPO"
rg -n -o 'gx-local-tracker\.md(#[a-z0-9-]+)?' skills
git blame -s skills/gx-local-tracker.md
```

`pins.py`:

```python
#!/usr/bin/env python3
"""Delete one unit of a skill file at a time in a throwaway copy and record which tests fail.

usage: pins.py COPY_DIR BIN_DIR FILE...   (FILE is relative to COPY_DIR)
Also prints each unit's line range and word count.
"""
import re
import subprocess
import sys

copy, bins, files = sys.argv[1], sys.argv[2], sys.argv[3:]
PKGS = {"skills": "skills", "skilltext": "skills/skilltext", "designtext": "skills/skilltext/designtext"}


def units(lines):
    """Return (start, end) index pairs: headings, list items, table rows, code blocks, paragraphs."""
    out, i, n = [], 0, len(lines)
    item = re.compile(r"^(- |\d+\. |\|)")
    while i < n:
        line = lines[i]
        if not line.strip():
            i += 1
            continue
        j = i + 1
        if line.startswith("```"):
            while j < n and not lines[j].startswith("```"):
                j += 1
            j += 1
        elif not line.startswith("#") and not line.startswith("<!--") and not line.startswith("|"):
            while j < n and lines[j].strip() and not item.match(lines[j]) and not lines[j].startswith(("#", "<!--", "```")):
                j += 1
        out.append((i, j))
        i = j
    return out


def failures():
    found = []
    for name, pkg in PKGS.items():
        r = subprocess.run([f"{bins}/{name}.test", "-test.timeout=60s"], cwd=f"{copy}/{pkg}", capture_output=True, text=True)
        if r.returncode == 0:
            continue
        test = None
        for line in (r.stdout + r.stderr).splitlines():
            m = re.match(r"\s*--- FAIL: (\S+)", line)
            if m:
                test = m.group(1)
                continue
            m = re.match(r"\s+(\w+_test\.go:\d+|\w+\.go:\d+): (.*)", line)
            if m:
                found.append(f"{name}/{m.group(1)} {m.group(2)[:110]}")
        if test is None:
            found.append(f"{name}: non-zero exit with no FAIL line")
    return sorted(set(found))


base = failures()
print("BASELINE", base)
for f in files:
    path = f"{copy}/{f}"
    original = open(path).read()
    lines = original.split("\n")
    try:
        for start, end in units(lines):
            chunk = lines[start:end]
            words = len(" ".join(chunk).split())
            open(path, "w").write("\n".join(lines[:start] + lines[end:]))
            print(f"\n{f} L{start + 1}-{end} {words}w | {chunk[0][:70]}")
            for x in [x for x in failures() if x not in base]:
                print("    " + x)
            sys.stdout.flush()
    finally:
        open(path, "w").write(original)
```

`added.sh`:

```bash
#!/usr/bin/env bash
# First commit that added each phrase to the tracker (old names included).
# usage: added.sh REPO
cd "${1:?}" || exit 1
while IFS= read -r p; do
	printf '%s | %s\n' "$(git log --reverse --date=short --format='%h %ad %s' -S"$p" -- skills/gx-local-tracker.md skills/local-tracker.md | head -1 | cut -c1-80)" "$p"
done <<'EOF'
not a hosted issue tracker
## Role files
Always resolve the root
read-only count or search
Archived epics are read-only
One feature/epic per directory
gx tickets epics
A spec or plan, if one exists
map epic
One file per ticket
ticket **identifier**
canonical **address**
Verbs take addresses
**Validate a ticket**
tickets validate
gx tickets schema
**Update fields**
Never hand-edit frontmatter
**Create a ticket**
**Address a ticket**
--brief
Never read or write a ticket file
Write a body once
Allocate an ID atomically
File a follow-up
Close a follow-up
Move a ticket, or create
stub `status: draft`
lowest-numbered
exempt from the `blocked_by`
only scheduler
The one other writer
Exception: in a **map epic**
Ask for a tier
**Effort.**
Shell rules.** Every
leave out the `model` field
On Codex
Start every subagent
fork_turns: none
Parallel cap
Never use worktree isolation
Read a callee skill
Read large docs
config/gx/config.json
## Tool names
Load a deferred tool
A check that outlasts
An agent never claims
never writes a terminal status
--commitless true
class `answer`
class `repair`
released, back to
reads as a stalled agent
waiting-for-children
gx-system-prompt:begin
ListAgents
Interactive tools block the pane
`ask` validates the body
server-not-running
not a fork
tickets answer
**answered**
Pause rounds
**Blockers** block
tickets log
cold-starts from the handoff
## Iteration summaries
tickets summary add
Red-first
Went wrong: Nothing
--overrun
EOF
```

History of the test guidelines:

```bash
cd "$REPO"
git blame -s skills/gx-test-guidelines/SKILL.md
git log --reverse --format='%h %ad %s' --date=short -- skills/gx-test-guidelines.md
git show research/slow-tests-root-causes:docs/research/slow-tests-02-root-causes.md > "$P/slow-rc.md"
```
