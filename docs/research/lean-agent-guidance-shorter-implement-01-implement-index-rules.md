# Rule inventory: `skills/gx-implement/SKILL.md` and `.ai/index.md`

Ticket `gx:lean-agent-guidance-shorter-implement/01`. Read at `d7ff80f13`.

## How to read the tables

- One row is one rule: a paragraph, a bullet, or a section that states one thing. S rows are the skill, I rows are the index.
- **words**: words in the row's lines (source: the script in [Probe commands](#probe-commands)). The S rows add up to 3,570 of 3,627 words and the I rows to 2,987 of 2,995. The rest is headings.
- **from**: the first commit that held the rule's key phrase, found over all implement-skill and index paths with whitespace collapsed. It dates the topic. Later sentences may come from later commits.
- **why**: the failure the commit or its ticket names. "none named" means the commit I read names none. "bundle" means a squash commit whose message names no failure for this rule.
- **code**: what gx enforces. "no" means I found no check in the guard hook, the finish gate or the tests I searched.
- **also / vs**: the same rule elsewhere. **vs** marks two statements that disagree.
- **pins**: `C` = `skills/skilltext/check_rules_test.go`, `T` = `skills/skilltext/test_rules_test.go`, `F` = `skills/skilltext/confirmation_rule_test.go`, `W` = `skills/skilltext/cwd_rule_test.go`, `M` = `skills/skilltext/mock_rules_test.go`, `D` = `skills/skilltext/designtext/helpers_test.go`. The number is the line.
- **action (saves)**: a suggestion and the estimated words saved. The "after" length is my estimate, not a draft.

Code files used in the tables:

| short | file |
| --- | --- |
| guard | `cmd/agent/agent_guard.go:64-94` |
| finish | `cmd/tickets/tickets_finish_guard.go` |
| set | `cmd/tickets/tickets_set.go` |
| sysprompt | `harness/systemprompt.go:16-31` (appended to every loop agent's Claude prompt) |

## Skill rules: start and reading

| id | heading: first words | words | from | why | code | also / vs | pins | action (saves) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| S01 | frontmatter | 33 | e1764f1c5 08-04 | none named | `skills/bundle_test.go` (invocation policy) | | | keep (0) |
| S02 | intro: "Implement a ticket from gx's local" | 13 | e1764f1c5 | none named | no | | | keep (0) |
| S03 | intro: "Write and repair code by" | 9 | cd074607d 08-13, now e9fa8e237 12-24 | simple-design work | no | `gx-simple-code.md`; `gx-subagent-build.md` pastes it | C45, C677 | keep (0) |
| S04 | "If given a directory of tickets" | 54 | e1764f1c5 | none named | no | `gx-local-tracker.md#frontier` | | shorten (25): the loop passes one address |
| S05 | "A `type: code-review` ticket belongs" | 25 | 0e2862bd3 12-24 (moved text) | none named | `server/recovery/launch.go` picks the skill | | | delete (25): ralph-loop launches the review skill itself |
| S06 | "Before starting work ... validate" | 59 | e1764f1c5; flag 6481a15e4 11-27 | unchained tickets naming one file | partly: `ralphloop/ticketops/claim.go:257` checks the schema only | tracker "Reading, writing, and validating" | C501 | shorten (24): drop the flag explanation |
| S07 | "When validation fails on a missing mock" | 34 | a6a599452 12-26 | bundle | no | `mock-check.md` last bullet; **vs**: it asks for the missing file, S07 asks for a `unit:` key | M249 | merge into S06 (12) |
| S08 | Tickets made from follow-ups: "A ticket with" | 17 | 6dc8c7902 12-01 | already-fixed parts built again | no | `follow-up-tickets.md` | | keep (0) |
| S09 | Tickets made from follow-ups: "`--status done` is refused" | 34 | a97db1dfc 11-22 | agent tried to close by status | yes: set:475; hint set:418 | S73; `gx-verify-epic/SKILL.md` | T435-450, T470-471 | delete (34): the refusal names the right verb |
| S10 | Plan the reading: "A ticket should fit" | 28 | e1764f1c5 | none named | no | S38 | | shorten (16) |
| S11 | step 1: "Read the ticket with" | 102 | e1764f1c5; Blockers bf2b8fbc9 11-28 | blockers' findings derived again | no | I06, I07; tracker | C95 | shorten (27) |
| S12 | step 2: "Write the seams down" | 15 | e1764f1c5 | none named | no | `gx-tdd` "Seams" | | keep (0) |
| S13 | step 3: "Every new test needs a red run" | 47 | d1ec5c3b2 12-21 | rule was only at the end of the file | yes: `tickets_summary.go:64`, finish:282 | S54, S55, `gx-tdd` | C444-446, C477 | shorten (17): keep it before the first edit, detail stays in S55 |
| S14 | step 4: "Read exactly those files" | 7 | e1764f1c5 | none named | no | S16 | | merge into S16 (7) |
| S15 | "If the ticket has an `expected_context_window`" | 45 | e1764f1c5 | budgets undercount | no | S36, S38 | | delete (45): no one reads a mid-run note; fork triggers cover size |
| S16 | "Read a file once" | 42 | e1764f1c5 | none named | no | **vs** S18, S22: "one exception" to re-reading, but they add two more | | shorten as merge target (12) |
| S17 | "Read the range, not the file" | 67 | efd133504 11-02 | reads were 53% of tool output | no | **vs** I03: over ~200 lines here, 150 there | | shorten (22), one number for both files |
| S18 | "Never edit code you have not read" | 48 | 05dbfc976 10-18 | blind edits, guessed tabs, failed Edits | no | I03 | C543 pins S19, S20 only | merge into S16 (28) |
| S19 | "Make one Edit per contiguous region" | 39 | 5a04a8262 11-01 | cost follows turns x context | no | | C544 | shorten, one edit rule for S19-S21 (14) |
| S20 | "Send file edits to one file" | 24 | 132c1242f 10-23 | parallel Edits failed together | no | | C545 | merge into S19 (10) |
| S21 | "Never run a test in the same batch" | 31 | 132c1242f | green result covered only the first edit | no | | | merge into S19 (10) |
| S22 | "Read files with a file read" | 36 | 772131161 10-19 | `rtk` cut reads; exporter marker | no | tracker "Skill conventions"; I42 | | merge into S16 (16) |
| S23 | "Prefer the project's LSP tooling" | 21 | e1764f1c5 | none named | no | I56; `gx-gopls` | | keep (0) |
| S24 | "Delegate any survey" | 28 | e1764f1c5 | none named | no | tracker "Skill conventions" | D31 | keep (0) |

## Skill rules: working and failing tests

| id | heading: first words | words | from | why | code | also / vs | pins | action (saves) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| S25 | "Follow the Shell rules" | 54 | e8ff1cb84 10-28; link d1ec5c3b2 | half-edited files after refused calls | yes: guard; sysprompt | `gx-shell-rules.md`, I27; **vs**: "may be half-applied" against the shell rules' "a refused call runs nothing" | C121, C415 | shorten (29): prompt and hook carry pipe and `sed`; keep link and `rg` path |
| S26 | "A WIP commit before a long background run" | 19 | ef71b4e52 11-08 | ticket text only | no | S62 | C548, C550 | keep (0) |
| S27 | "Classifier no verdict error" | 21 | ef71b4e52 | ticket text only | no | `gx-research` Denied probe | C551 | keep (0) |
| S28 | "Finish with zero background shells" | 40 | 9e2a8db1c 10-06 | two iterations stalled behind the gate | yes: `ralphloop/supervise/backgroundhold.go:20`, `ralphloop/finish.go:294-310` | `forking.md`, I22 | | shorten (18): keep stop-before-finish |
| S29 | "One check per shell call" | 30 | 772131161 | `rtk` returned one segment; `rtk` removed 2f05b5a5 (10-23) | no | `gx-shell-rules.md` Notes | | delete (30): its cause is gone |
| S30 | "Never leave the worktree root" | 55 | ae2a26b26 10-27 | wrong cwd, checks run twice | no | `gx-tdd`, merge-conflict skill; **vs** I33 "never `cd webui`" next to `(cd webui && ...)` here | W5-15 | shorten (25) |
| S31 | "When a test fails, decide why" | 65 | 125dc9cf8 10-23 | tests weakened to get green (safety) | no | `gx-failing-tests.md`, `gx-merge` | | shorten (20), keep "never weaken" |
| S32 | "Never report a result you did not see" | 32 | 772131161 | claimed checks it never saw (safety) | no | | | keep (0) |
| S33 | "If the ticket adds or changes tests" | 46 | b6a1a31f1 11-02 | slow tests | no | S66, `gx-tdd` | T454-459 | shorten (6) |
| S45 | Spec deviations: "If you deliberately narrow" | 76 | 390596e49 10-18 | review reported known narrowing | no | S70, S47 | | shorten, one rule for S45-S48 (21) |
| S46 | "Record an entry whenever you" | 79 | f5b848581 11-09 | weakened assertions not recorded | no | S70 | C554 | merge into S45 (24) |
| S47 | "An unresolved product bug" | 55 | f5b848581 | a later ticket found the bug by chance | partly: finish:270 ("known red" needs an address) | `red-checks.md` | C554 | merge into S45 (30) |
| S48 | "A script your ticket ships" | 39 | 470a713e8 11-27 | pause on a blocked precondition | no | | C380 | merge into S45 (19) |
| S49 | Comments: "A number goes in a test" | 71 | e1764f1c5 | stale figures | no | `gx-comment-analyzer` (review) | | shorten (41) |
| S50 | Other notes: "Use gx-tdd where possible" | 39 | e1764f1c5 | none named | no | `gx-tdd` "Every declared seam" | | shorten (9) |
| S51 | "Changing a visible label" | 52 | 6595c3acc 11-22 | stale locators found tickets later | no (`playwrightguard` does not check it) | `gx-to-tickets` | T465-466 | shorten, one rename rule for S51-S53 (17) |
| S52 | "Renaming or removing a `data-mock-part`" | 44 | ef3f6eac5 12-21 | one rename cost 116K against 60K, 8 flows | no | `gx-to-tickets` | | merge into S51 (24) |
| S53 | "Changing or removing a route" | 59 | ef3f6eac5 | a second verify round | no | `writer-checks.md` | C68 | merge into S51 (34) |
| S54 | "Bug fixes: confirm red" | 99 | d9a137488 10-27 | regression test passed on old code | partly: finish:282 | S13, S55, `gx-tdd`; **vs** S55: "record under Spec deviations and continue" against "`no:` must start with 3 cases" (gx refuses it, `tickets_summary.go:59-79`) | T496 | merge into S55 (74), keep the rule, fix the conflict |
| S55 | "Every new test needs a red run" | 239 | 32e1b435b 11-22; `--against` 3b6b3926e 11-28 | new tests never shown red | yes: `tickets_summary.go:26-79`, finish:282 | `gx-tdd`, tracker "Iteration summaries", `forking.md`, `e2e.md` | C120, C386, C408, C446, C477, C612, T467 | shorten (89), never delete |
| S56 | "Run the neighbours before finished" | 46 | 32e1b435b | breakage found in verify | no | I16, S58; **vs** S62 "the only package-wide run" | T468-469 | keep (0), fix the conflict with S62 |
| S57 | "Tests on skill text collapse whitespace" | 49 | 4f3289683 10-27 | brittle phrase tests, two fix tickets | partly: `checkAnchors` collapses whitespace | same text in `gx-tdd` | | delete (49): only matters in gx's skill files; `gx-tdd` keeps it |
| S58 | "Run typechecking regularly" | 50 | e1764f1c5 | none named | yes: `gx check` typecheck kind | I32, I50; **vs** I32: raw `go build` against `gx brief go-build` | T472 | shorten (20) |
| S59 | "Run Go tests with `gx brief go-test`" | 30 | 8d4125312 10-24 | none named | no | **vs** I57: `go test ./<pkg>/...` | | keep (0) |
| S60 | "Run `gx check --kind guards`" | 36 | 465bec442 11-16 | size and sleep guards failed late | yes: guards run in `gx check` | I44 | C96 | shorten (14) |

## Skill rules: forking, stopping and finishing

The fork trigger, the smart zone and the verify cap belong to `gx:fixed-context-monitor`, so S34-S41 are "keep". A wording-only trim of S34, S35, S38 and S39 could save about 110 words if that Design agrees.

| id | heading: first words | words | from | why | code | also / vs | pins | action (saves) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| S34 | Forking: "Check the live budget" | 82 | e1764f1c5 | stay under the smart zone | `gx agent context-window` | | C537 | keep (0) |
| S35 | "Trigger a fork at 105K" | 60 | 278a00930 08-08; value 67f54e4c5 12-24 | none named | yes: `cmd/agent/agent_context_note.go:24` | `forking.md`, `gx-tracker-forking.md` | C537 | keep (0) |
| S36 | "The ticket's budget counts work only" | 28 | 3dea3ff5c 11-30 | none named | no | `gx-tracker-frontmatter.md` | C537 | keep (0) |
| S37 | "If the check itself fails" | 21 | e1764f1c5 | fail closed | no | `forking.md` | | keep (0) |
| S38 | "Cost grows with turns" | 63 | 5a04a8262 | costliest tickets ran ~180 turns | no | `forking.md` | | keep (0) |
| S39 | "Also fork ... kind-mismatch" | 56 | e1764f1c5 | none named | no | `forking.md` | | keep (0) |
| S40 | "gx interrupts an implement session once" | 28 | 1e5222504 11-28 | agents read the stop as a refusal | yes: `ralphloop/supervise/contextcap.go:25`; stop note :40 | `forking.md` "When gx stops you" | C511 | keep (0) |
| S41 | "When a trigger fires ... read forking.md" | 27 | 0e2862bd3 (pointer) | split | no | | C511 | keep (0) |
| S42 | When only a person can answer: "Never call" | 23 | b939e579b 08-11 | silent stalls | yes: `agentrunner/agentrunner.go:158`; sysprompt | tracker "Announce-and-stop" | | shorten (9): keep the `stuck.md` pointer |
| S43 | Premise rejected: "A bug fix ticket" | 14 | 021fca392 12-01 | tickets for unreachable bugs | `set --premise-rejected` | `stuck.md` | link to `stuck.md#premise-rejected` | keep (0) |
| S44 | Mock check: "If the ticket has" | 35 | 1d9091407 10-27 | mock drift | yes: finish:88 | `mock-check.md` | | keep (0) |
| S61 | Required check: "Before every commit" | 47 | 6326ae3a9 12-10 | first-check cost | yes: finish:92-219 | S72 | C85 | keep (0): the `gx check` gate |
| S62 | "The required changed-file check is the only" | 78 | 535f76b24 10-27 | background checks, extra runs | partly: guard refuses pipes | I27, tracker "A check that outlasts" | C352 | shorten (28) |
| S63 | "A ticket finishes only after a green" | 53 | 9cbe13bbc 11-09 | a skipped run cleared a failed one | yes: finish:127-219 | `red-checks.md` | C85 | keep (0): gate |
| S64 | "Never run `gx check --full`" | 37 | b6a1a31f1 11-02 | slow runs in implement tickets | no | I21, I22 | T463-464 | shorten (17) |
| S65 | "A new or changed test that waits on time" | 39 | c12a0a00c 11-30 | repeat forms differed | no | `gx-tdd`, `gx-test-guidelines#repeat-runs` | C77, T526 (`e2e.md` link) | shorten (14) |
| S66 | "Before finished, check each new or changed test" | 87 | b6a1a31f1 | slow tests | partly: `check/run.go:506` fails slow tests | `gx-test-guidelines` "Size tiers" | T460-462 | shorten (37) |
| S67 | "When a test fails, run `gx brief failures`" | 46 | 8519bc720 12-01 | agents re-ran to get raw output | `cmd/brief` verb | `gx-failing-tests.md`, I32 | C105 | shorten (16) |
| S68 | "Claiming already writes" | 12 | 54da1c3c8 08-12 | agents could not pass two status guards | yes: set:393, set:475 | tracker "Claiming" | | delete (12): refused in code |
| S69 | Playwright flows: "read e2e.md" | 14 | 0e2862bd3 (pointer) | split | no | `e2e.md` | T526 | keep (0) |
| S70 | Check the diff: "Before the final `gx check`" | 87 | 4023596a0 11-16 | "Went wrong: Nothing" with unmet criteria | partly: finish:297 (overrun) | S45-S47, tracker | C388, F37-43 | shorten (22) |
| S71 | "Before you report finished, append" | 85 | d1d6fb695 11-08 | no record of the iteration | yes: finish:282 (value only; a missing entry passes) | tracker "Iteration summaries" | C385, C386 | shorten (25) |
| S72 | "Commit first" | 45 | dfab01933 10-20 | finished with nothing committed | partly: `ralphloop/finish.go:137` pauses on zero commits | | | shorten (15) |
| S73 | "Once done, run ... finished" | 82 | 54da1c3c8 | guard conflict on status | yes: set:669, set:757 | tracker "Resolution" | | shorten (37) |
| S74 | "If this ticket needs no commit" | 75 | e1764f1c5 | stalled-agent false alarm | yes: `ralphloop/finish.go:137` | tracker "Resolution", `forking.md` step 4 | | shorten (35) |
| S75 | "Commit your work to the current branch" | 63 | e1764f1c5; 3cf243bcf 08-06 | wrong commit title | no | **vs** I05: says `.scratch/<epic>/`, which no longer holds tickets | `follow-up-tickets.md` links it | shorten (33), remove `.scratch` |

## Index rules: top of the file to measuring agents

| id | heading: first words | words | from | why | code | also / vs | pins | action (saves) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| I01 | top: "Web UI: format with" | 19 | ff138dfb0 10-27 | quiet web runs | `gx check` format kind | I50 (same file) | | keep (0), cut the copy in I50 |
| I02 | top: "name test-only helpers" | 14 | f4452a4a7 11-16 | a stub file named like production code | no | | | keep (0) |
| I03 | Reading files | 59 | ebb4fa6f3 10-25 | edits to elided code | no | S17, S18; **vs** S17 (150 against ~200) | | shorten (24) |
| I04 | Shell is zsh | 43 | 561f0eed1 11-16 | `for` and `$P` commands failed | no | | C573 | keep (0) |
| I05 | Issue tracker: "Issues live as local" | 61 | 6bf3f2d1f 07-18; text b84279f72 10-25 | agent looked in `.scratch`, guessed `tickets list` | no | tracker "Layout"; **vs** S75 | C523 | shorten (16) |
| I06 | "Never clip ticket output" | 16 | 6b37ab485 11-28 | clipped tickets lost sections | no | S11 | | shorten (6) |
| I07 | ticket reading forms | 62 | 6b37ab485 | same | no | tracker "Address a ticket" | C574-576 | shorten (12) |
| I08 | "See ~/.dotfiles/... issue-tracker-local.md" | 2 | 37c42b0ef 08-03 | none named | no | **vs** tracker intro: "not any personal skill-setup" | | delete (2) |
| I09 | Hand-running changed gx code | 95 | 19dee3e29 11-16 | the installed binary showed old behaviour | `selfbuild` for check and brief | `writer.md` | C112 | shorten (25) |
| I10 | fixture server recipe | 92 | dea6b34ca 12-01 | a run line restarted the live server | no | `gx-ui-check/FIXTURE.md` | C60, C119 | keep (0) |
| I11 | "Never run a server command that acts on the live" | 50 | dea6b34ca | same (safety) | no | `writer.md`, `fix-tickets.md` | C119 | shorten (15), never delete |
| I12 | Measuring real agents | 90 | 4ccc3e746 12-01 | each ticket rebuilt the setup | no | script headers (not checked) | | shorten (70): two script names |
| I13 | Domain docs | 13 | 6bf3f2d1f | none named | no | | | keep (0) |

## Index rules: schema, config and testing

| id | heading: first words | words | from | why | code | also / vs | pins | action (saves) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| I14 | Adding a Migration step | 53 | 057941cc3 11-01 | schema changes without a step | yes: `migrations/schema_guard_test.go:68`, message :64 | | | shorten (28) |
| I15 | Adding a config key | 78 | ebac7a99e 11-09 | keys missing from settings | yes: `config/settingsguard_test.go:310` | | `config/settingsguard_test.go:375-383` needs the heading | shorten (48), keep heading |
| I16 | Testing: "Test the packages you touched" | 25 | 032df7887 10-17 | full suite for two-file changes | no | S56, S58 | | keep (0) |
| I17 | "ralph-loop's land step runs no tests" | 117 | 032df7887 | same | no | `scripts/test.sh`, `ci.yml` | | shorten (72): CI detail |
| I18 | "Slow packages need a longer -timeout" | 43 | 2de411570 11-22 | a panic only after a short timeout | no | S59 "-timeout 60s" | | keep (0) |
| I19 | "Test-writing rules shared with" | 36 | b6a1a31f1 | split of portable rules | yes: T621-636 keeps gx text out of them | S33 | T497, T608 | shorten (11) |
| I20 | "Default to no new Playwright flow" | 54 | 9bff61ef6 11-03 | flow growth | yes: `playwrightguard/budget_test.go:17` | `gx-only-e2es`, `e2e.md` | T391 | keep (0) |
| I21 | "Ticket agents run changed-file" | 38 | b6a1a31f1 | slow runs | no | S64, I22 (near the same words) | T497 (also met by I22) | merge into I22 (25) |
| I22 | "`gx check --full` outlasts the 600 s" | 71 | 30ed65a34 11-09 | verify tickets paused with open shells | no | S62, tracker "A check that outlasts" | T498 | shorten (31): verify tickets only |
| I23 | "Never run `go clean -cache`" | 11 | 4b69cd500 11-01 | none named | no | | `cmd/brief/brief_cleancache_test.go:156` | keep (0) |
| I24 | "Once a targeted run passes, stop" | 14 | 032df7887 | full suite reruns | no | S62, I16 | | merge into I16 (8) |
| I25 | "`gx brief go-test` and `gx check` cap" | 88 | a44d13166 11-04 | forking test binaries crashed the laptop (safety) | yes: cap in brief and check; `testmainguard` | | T608 | shorten (33), keep the pinned tokens |
| I26 | "A cmd test package that reaches" | 26 | 9152e6d19 11-27 | socket path too long | no | I34, `gx-go-tests` | T608 | keep (0) |
| I27 | "Verify with `gx check` in the foreground" | 49 | 535f76b24 | piped checks | yes: guard; sysprompt | S62, S25 | C573 | merge into S62 (49): the gate stays in the skill |
| I28 | "`server/` is the slowest package" | 48 | 032df7887 | suite near the timeout | no | I18 | C114 | shorten (18) |
| I29 | "To time a package against a base" | 39 | 50a95d0b3 11-28 | hand-built timing runs | no | | | keep (0) |
| I30 | "Tests must never read the developer's" | 80 | 4bac99abb 10-19 | vim mode broke tests, fixed per package | yes: `envguard/envguard_test.go:276` | `gx-go-tests` "Real machine state" | T497, T603 | shorten (45) |
| I31 | "Run web tests through `make web-test`" | 36 | 2a2abcea4 10-20 | no `node_modules` in a fresh worktree; gx now installs them | no | **vs** I33: `gx brief -C webui vitest`; S30 uses `pnpm exec vitest` | | delete (36): cause is fixed |
| I32 | "`gx brief` tools:" | 57 | d4bbd061e 10-28 | unknown tool names, piped builds | yes: `cmd/brief/brief.go:306` | S58, S67 | | shorten (22) |
| I33 | "Quiet web runs" | 197 | ff138dfb0 | noisy runs, stuck cwd, dropped filter | yes: guard (`pnpm` e2e) | I10, I53, S30, `gx-verify` | C269-275 | shorten (77) |
| I34 | "Holder-socket tests" | 19 | 10cadcacc 10-25 | bind error at the path cap | no | I26, `gx-go-tests` "Socket paths" | | merge into I26 (12) |
| I35 | "Tests build repos with" | 12 | 7dc488229 10-24 | real machine state | no | `gx-go-tests` | | keep (0) |

## Index rules: server, pauses, packages, UI

| id | heading: first words | words | from | why | code | also / vs | pins | action (saves) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| I36 | Adding a server route | 86 | ede379f60 10-23 | missed wiring | yes: `cmd/server_parity_test.go:266`, `server/web/web_test.go:251` | `writer-checks.md:35` links the heading | | shorten (41), keep heading |
| I37 | "Server tests: build fixtures with" | 30 | ede379f60 | hand-made helpers | no | `.ai/server-test-rigs.md` | | keep (0) |
| I38 | "A failed `servertest` test prints" | 33 | 2e93351c8 11-28 | whole log printed | the test prints the path | | | shorten (13) |
| I39 | "New idle-path or finish-path behaviour" | 24 | da28f25b1 10-23 | fake agents idle without a report | no | `gx-go-tests` | | keep (0) |
| I40 | Pauses | 39 | 8aaa553cd 10-26 | pauses with no way out | no | ADR 0042 | | keep (0) |
| I41 | Web UI is primary | 47 | f1f787780 12-01 | rule lived in one person's memory | no | | | keep (0) |
| I42 | Package map | 39 | 032df7887 | guessed paths | `.ai/packages*.md` size: `skills/skilltext/doc_size_test.go` | S22 | | keep (0) |
| I43 | File size: "Keep a Go source file under" | 46 | 68601d810 10-25 | large files | yes: `sizeguard/sizeguard_test.go:31` | I45; the guard message names this heading (:52-53) | | keep (0) |
| I44 | "`sizeguard` fails when a limit is passed" | 151 | bd5ce0a1b 11-05 | size limits | yes: `sizeguard_test.go:342` | S60 | C113 | shorten (71) |
| I45 | "Defaults per package" | 59 | bd5ce0a1b | same | yes: `sizeguard_test.go:28-32` | the guard prints measure and limit | | shorten (29) |
| I46 | Core principle: visually beautiful | 96 | dba08d07f 10-17 | none named | no | `.ai/design-system.md` | | shorten (36) |
| I47 | Web UI: "read webui/README.md" | 50 | 2862577bc 10-21 | skeleton placeholders | no | `webui/README.md` | | keep (0) |
| I48 | "Testing a click on a Chakra menu item" | 17 | 3b90e84c7 10-27 | menu test flake | no | `webui/README.md` (I47 already says read it) | | delete (17) |
| I49 | "Before adding or changing a text box" | 17 | 1033f62b3 11-26 | text box standard | no | `docs/text-boxes.md` | | keep (0) |
| I50 | Web checks: type-check and Biome | 86 | 0da7a5268 10-26 | hand-built `tsc`, prettier | yes: `gx check` runs Biome and typecheck | I01, I33 | C115 | shorten (36) |
| I51 | Web checks: "`make web-types` writes" | 112 | 3151c905f 10-26 | unclean web-types | yes: `scripts/webtypes-check.sh` | | | shorten (52) |
| I52 | Web checks: "tygo makes a TypeScript union" | 131 | 4cb99d89d 12-01 | renamed constants to find the union rule | yes: `server/wire/tygo_test.go:106,246,274` | | | shorten (81) |
| I53 | "Run the whole e2e suite with" | 34 | 0da7a5268 | dropped filter | yes: guard | I33 | C271 | delete (34) |
| I54 | UI: "See ./design-system.md" | 8 | d664e4bf6 04-16 | none named | no | | | keep (0) |
| I55 | UI: "Don't show any keymaps" | 11 | 815c39bcf 05-04 | none named | no | | | keep (0) |
| I56 | UI: "prefer the LSP tool" | 11 | 8c0d6a5ff 11-02 | none named | no | S23 | | delete (11) |
| I57 | UI: "Run Go tests per package" | 28 | 2f05b5a52 10-23 | context blowups | no | I16; **vs** S59 (`gx brief go-test`, not raw `go test`) | | delete (28) |
| I58 | UI: "Transient feedback uses ui/notify" | 11 | d3c4bdd3c 05-16 | none named | no | | | keep (0) |
| I59 | UI: "Avoid creating New()" | 14 | d6dd31a2e 05-18 | none named | no | | | keep (0) |

## Word savings

Computed from the "action (saves)" column (source: `totals.py` below). "merge" counts the words that go away when a rule joins another. All "after" lengths are estimates.

| file | now | delete | merge | shorten | saved | after |
| --- | --- | --- | --- | --- | --- | --- |
| `skills/gx-implement/SKILL.md` | 3,627 | 195 (6 rows) | 288 (12 rows) | 754 (32 rows) | 1,237 | about 2,390 |
| `.ai/index.md` | 2,995 | 128 (6 rows) | 94 (4 rows) | 912 (25 rows) | 1,134 | about 1,861 |

25 skill rows and 24 index rows are "keep". No row deletes the red-run rule, the `gx check` gate or a safety guard. The optional fork-section trim (about 110 words) is not in these totals.

## Disagreements to settle

1. **Red run that cannot be shown** (S54 against S55, `gx-tdd`, `tickets_summary.go:59-79`). S54 says to record it under Spec deviations and continue. On a ticket with Test seams gx refuses a `no:` reason that does not start with `premise rejected`, `interrupted` or `test-only`. `n/a:` passes the check (`checkRedFirstCase` reads only `no: `). Settle which value the agent writes.
2. **Read limit**: ~200 lines (S17) against 150 (I03).
3. **Re-reading**: "the one exception" (S16) against the re-reads S18 and S22 ask for.
4. **Package-wide runs**: S56 and I16 ask for importer packages, S62 calls `gx check` "the only package-wide run".
5. **Go test command**: `gx brief go-test` (S59) against `go test ./<pkg>/...` (I57).
6. **Web tests**: `make web-test` (I31), `gx brief -C webui vitest` (I33), `(cd webui && pnpm exec vitest ...)` (S30).
7. **Refused batch**: "may be half-applied" (S25) against "runs nothing" (`gx-shell-rules.md`). An interrupted command can be half-applied (`forking.md`); a hook refusal runs nothing.
8. **Ticket path**: `.scratch/<epic>/` (S75) against "there is no `.scratch/`" (I05).
9. **Tracker source**: a personal dotfiles file (I08) against "not any personal skill-setup" (`gx-local-tracker.md`).
10. **Missing mock file**: what the question carries (S07 against `mock-check.md`).

## Headings and links to keep

Renaming any of these breaks a gx message, a link or a test.

- "Forking when the ticket outgrows budget": `cmd/agent/agent_context_note.go:29`, `ralphloop/supervise/contextcap.go:111`, `skills/gx-failing-tests.md:54`, `skills/gx-tracker-forking.md:32`, `forking.md`, `cmd/agent/agent_context_note_test.go:62`, `ralphloop/supervise/forkguard_test.go:66`, C511.
- "When only a person can answer": `forking.md`, `mock-check.md`, `skills/gx-ui-check/SKILL.md:24`.
- "Mock check": `stuck.md`, C329.
- "Premise rejected": `stuck.md`; the skill links its own section.
- "Check the diff against the ticket": `e2e.md`, `follow-up-tickets.md` (also for the commit subject and commitless finish), F37-43, T438.
- "Required changed-file check": `e2e.md`.
- "Other notes": S13 links it.
- Index "Testing": S33, S58, `gx-tdd`, `gx-code-review`, `e2e.md`, `writer.md`, `gx-only-e2es`.
- Index "Adding a config key": `config/settingsguard_test.go:18,375-383`. "File size": `sizeguard/sizeguard_test.go:52-53`. "Adding a server route": `gx-to-tickets/writer-checks.md:35`.
- `T` also pins absences: C667-720 lists phrases that must not come back into the skill, the index and other files.

## Findings for the next ticket

- **A safety rule only the index holds.** I11 (no server write on the live server) has no code guard that I found, and the map says about 1 in 5 implement agents open `.ai/index.md` (not checked here). This is a candidate for the "Not yet specified" question: a hook refusal fixes the cause and needs no text.
- **Text already in every prompt.** gx appends the ask procedure, the pipe rule and the shell-edit rule to each loop agent's system prompt (sysprompt), and the guard hook enforces the last two. S25, S42 and I27 repeat them.
- **Rules tied to removed tools.** S29 guards against `rtk`, removed on 10-23. I31 guards against a missing `node_modules`, which gx now installs.
- **Index cuts are cheaper to risk than skill cuts.** Many index rows are task reference (I14, I15, I36, I44, I51, I52) whose guard test fails with its own message.

## Not checked

- Which test would fail after each suggested edit. The pins column was built by reading the tests, not by editing and running them.
- Whether agents act differently without a rule. No run compared that.
- Commit messages that are squash bundles: I did not open each squashed ticket.
- "why" for rows from `e1764f1c5` (the first import, adapted from an upstream skill): the upstream history.
- The other three files of the Milestone. A sibling ticket covers `gx-local-tracker.md` and `gx-test-guidelines`.

## Probe commands

Set `REPO` to a checkout at `d7ff80f13` and `WORK` to a scratch folder. `rules.py` gives words and first commit per row. `totals.py` sums the "saves" column.

```sh
python3 -I "$WORK/rules.py" "$REPO"
python3 -I "$WORK/totals.py" "$REPO/docs/research/lean-agent-guidance-shorter-implement-01-implement-index-rules.md"
git -C "$REPO" log -S'<phrase>' --reverse --format='%h %ad %s' --date=short -- skills
git -C "$REPO" log --no-walk --format='%h %s%n%b' <commit>
gx tickets section gx:<follow-up-epic>/<id> Problem
```

`rules.py`:

```python
"""Words per rule and the first commit that held each rule's phrase.

Usage: python3 -I rules.py <repo>
History is compared with whitespace collapsed, so a reflow does not hide an older origin.
"""

import subprocess
import sys

REPO = sys.argv[1]


def git(*args):
    return subprocess.run(["git", "-C", REPO, *args], capture_output=True, text=True, errors="replace").stdout


SKILL = "skills/gx-implement/SKILL.md"
INDEX = ".ai/index.md"

# id, file, first line, last line, phrases (any one of them; oldest match wins)
RULES = [
    ("S01", SKILL, 1, 7, ["unattended under ralph-loop"]),
    ("S02", SKILL, 9, 11, ["local markdown tracker (see"]),
    ("S03", SKILL, 13, 13, ["gx-simple-code.md", "DRY, KISS & YAGNI"]),
    ("S04", SKILL, 15, 18, ["work the **frontier**"]),
    ("S05", SKILL, 20, 21, ["ticket belongs to `/gx-code-review`"]),
    ("S06", SKILL, 23, 27, ["gx tickets validate <addr>", "gx tickets validate"]),
    ("S07", SKILL, 29, 31, ["a state that is not in the mock"]),
    ("S08", SKILL, 33, 35, ["## Tickets made from follow-ups"]),
    ("S09", SKILL, 37, 38, ["--status done` is refused"]),
    ("S10", SKILL, 40, 43, ["it is reading, not writing"]),
    ("S11", SKILL, 47, 52, ["Read the ticket with `gx tickets show", "naive read of a spec"]),
    ("S12", SKILL, 53, 54, ["list the files you will touch", "Write the seams down"]),
    ("S13", SKILL, 55, 57, ["Every new test needs a red run on the old code before"]),
    ("S14", SKILL, 58, 58, ["Read exactly those files, once each"]),
    ("S15", SKILL, 60, 62, ["routinely undercount", "expected_context_window` field"]),
    ("S16", SKILL, 66, 68, ["Read a file once"]),
    ("S17", SKILL, 69, 72, ["Read the range, not the file"]),
    ("S18", SKILL, 73, 75, ["Never edit code you have not read", "copy indentation exactly"]),
    ("S19", SKILL, 76, 78, ["one Edit per contiguous region", "per contiguous region"]),
    ("S20", SKILL, 79, 80, ["never in parallel"]),
    ("S21", SKILL, 81, 82, ["Never run a test in the same batch"]),
    ("S22", SKILL, 83, 84, ["exporter truncated", "Read files with"]),
    ("S23", SKILL, 85, 86, ["LSP tooling"]),
    ("S24", SKILL, 87, 89, ["survey wider than"]),
    ("S25", SKILL, 90, 93, ["Follow the [Shell rules]", "change files with Edit or Write"]),
    ("S25b", SKILL, 90, 93, ["sed -i"]),
    ("S26", SKILL, 94, 95, ["A WIP commit before a long background run"]),
    ("S27", SKILL, 96, 97, ["no verdict\" error"]),
    ("S28", SKILL, 98, 100, ["zero background shells"]),
    ("S29", SKILL, 101, 102, ["One check per shell call", "One check per Bash call"]),
    ("S30", SKILL, 103, 105, ["Never leave the worktree root", "bare `cd`"]),
    ("S31", SKILL, 106, 109, ["decide why before you fix", "Never weaken, skip or delete"]),
    ("S32", SKILL, 110, 111, ["Never report a result you did not see"]),
    ("S33", SKILL, 113, 117, ["before you write the first one", "gx-test-guidelines"]),
    ("S34", SKILL, 121, 125, ["gx agent context-window"]),
    ("S35", SKILL, 127, 130, ["Trigger a fork at", "gx also sends one note"]),
    ("S36", SKILL, 131, 133, ["budget counts work only", "compare **work**"]),
    ("S37", SKILL, 135, 136, ["treat that as over-budget", "can't identify the session"]),
    ("S38", SKILL, 138, 141, ["100 tool calls"]),
    ("S39", SKILL, 143, 146, ["kind-mismatch"]),
    ("S40", SKILL, 148, 149, ["gx interrupts an implement session once", "reads as if a person refused"]),
    ("S41", SKILL, 151, 152, ["read [forking.md]"]),
    ("S42", SKILL, 156, 157, ["Never call an interactive prompt", "AskUserQuestion"]),
    ("S43", SKILL, 161, 162, ["a bug cannot happen is finished", "bug cannot happen"]),
    ("S44", SKILL, 166, 168, ["## Mock check"]),
    ("S45", SKILL, 172, 177, ["## Spec deviations` section"]),
    ("S46", SKILL, 179, 186, ["weaken or loosen an assertion"]),
    ("S47", SKILL, 188, 191, ["unresolved product bug"]),
    ("S48", SKILL, 193, 195, ["script your ticket ships"]),
    ("S49", SKILL, 199, 205, ["A number goes in a test"]),
    ("S50", SKILL, 209, 211, ["pre-agreed seams"]),
    ("S51", SKILL, 213, 216, ["Changing a visible label"]),
    ("S52", SKILL, 218, 220, ["Renaming or removing a `data-mock-part`"]),
    ("S53", SKILL, 222, 225, ["Changing or removing a route or URL pattern"]),
    ("S54", SKILL, 227, 232, ["mutation check", "confirm red on the old code"]),
    ("S55", SKILL, 234, 246, ["Every new test needs a red run, not only bug fixes"]),
    ("S55b", SKILL, 240, 244, ["gx brief go-test --against"]),
    ("S56", SKILL, 248, 250, ["Run the neighbours before"]),
    ("S57", SKILL, 252, 255, ["Tests on skill text"]),
    ("S58", SKILL, 257, 259, ["Run typechecking regularly"]),
    ("S59", SKILL, 261, 262, ["Run Go tests with `gx brief go-test`", "`gx brief go-test`"]),
    ("S60", SKILL, 264, 266, ["gx check --kind guards"]),
    ("S61", SKILL, 270, 274, ["unfiltered changed-file", "### Required changed-file check"]),
    ("S62", SKILL, 276, 281, ["only package-wide run", "600000 ms"]),
    ("S63", SKILL, 283, 287, ["finishes only after a green", "--check-failures"]),
    ("S64", SKILL, 289, 291, ["Never run `gx check --full`"]),
    ("S65", SKILL, 293, 296, ["waits on time or concurrency gets", "repeat runs"]),
    ("S66", SKILL, 298, 305, ["There is no exemption list"]),
    ("S67", SKILL, 307, 309, ["gx brief failures"]),
    ("S68", SKILL, 311, 311, ["Claiming already writes"]),
    ("S69", SKILL, 315, 315, ["read [e2e.md]", "## Playwright flows"]),
    ("S70", SKILL, 319, 324, ["compare the diff and tests with the ticket", "Check the diff against the ticket"]),
    ("S71", SKILL, 326, 332, ["## Iteration summaries"]),
    ("S72", SKILL, 334, 336, ["only after the commit has succeeded", "Commit first."]),
    ("S73", SKILL, 338, 343, ["--iteration-status finished"]),
    ("S74", SKILL, 345, 349, ["commitless"]),
    ("S75", SKILL, 351, 356, ["commit subject", "{epic}/{ticket id}"]),
    ("I01", INDEX, 3, 4, ["run prettier", "Web UI: format with"]),
    ("I02", INDEX, 6, 7, ["*.testutil.ts"]),
    ("I03", INDEX, 9, 14, ["elides the middle"]),
    ("I04", INDEX, 16, 20, ["## Shell is zsh"]),
    ("I05", INDEX, 24, 31, ["There is no `.scratch/` directory", "### Issue tracker"]),
    ("I06", INDEX, 33, 33, ["Never clip ticket output"]),
    ("I07", INDEX, 35, 39, ["gx tickets show <epic> --section <heading>"]),
    ("I08", INDEX, 41, 41, ["issue-tracker-local.md"]),
    ("I09", INDEX, 43, 50, ["binary is older than the worktree", "Hand-running changed gx code"]),
    ("I10", INDEX, 52, 60, ["use a fixture server"]),
    ("I11", INDEX, 62, 65, ["acts on the live server"]),
    ("I12", INDEX, 67, 77, ["### Measuring real agents"]),
    ("I13", INDEX, 79, 81, ["### Domain docs"]),
    ("I14", INDEX, 83, 89, ["## Adding a Migration step"]),
    ("I15", INDEX, 91, 101, ["## Adding a config key"]),
    ("I16", INDEX, 105, 106, ["plus their direct importers"]),
    ("I17", INDEX, 107, 115, ["land step runs no tests"]),
    ("I18", INDEX, 116, 118, ["Slow packages need a longer"]),
    ("I19", INDEX, 119, 121, ["Test-writing rules shared with other projects"]),
    ("I20", INDEX, 122, 125, ["Default to no new Playwright flow"]),
    ("I21", INDEX, 126, 128, ["never `gx check --full`"]),
    ("I22", INDEX, 129, 133, ["outlasts the 600 s shell cap", "gx check --full` outlasts"]),
    ("I23", INDEX, 134, 134, ["go clean -cache"]),
    ("I24", INDEX, 135, 135, ["Once a targeted run passes, stop"]),
    ("I25", INDEX, 136, 142, ["scripts/proc-cap"]),
    ("I26", INDEX, 143, 144, ["cmdtest.ShortTempDir"]),
    ("I27", INDEX, 145, 147, ["Verify with `gx check` in the foreground", "in the foreground, unpiped"]),
    ("I28", INDEX, 148, 151, ["is the slowest package"]),
    ("I29", INDEX, 152, 154, ["scripts/timing.sh"]),
    ("I30", INDEX, 155, 161, ["developer's real Claude config"]),
    ("I31", INDEX, 162, 164, ["make web-test"]),
    ("I32", INDEX, 165, 169, ["`gx brief` tools:"]),
    ("I33", INDEX, 170, 184, ["Quiet web runs"]),
    ("I34", INDEX, 185, 186, ["Holder-socket tests", "holder.sock"]),
    ("I35", INDEX, 187, 187, ["testutil.TempRepo"]),
    ("I36", INDEX, 189, 199, ["## Adding a server route"]),
    ("I37", INDEX, 201, 204, ["servertest.WriteTicketWith"]),
    ("I38", INDEX, 206, 207, ["SERVERTEST_DUMP"]),
    ("I39", INDEX, 209, 210, ["off switch that is off by default"]),
    ("I40", INDEX, 212, 216, ["Pause only when gx cannot recover"]),
    ("I41", INDEX, 218, 222, ["## Web UI is primary"]),
    ("I42", INDEX, 224, 228, ["## Package map"]),
    ("I43", INDEX, 230, 234, ["under about 1000 lines", "## File size"]),
    ("I44", INDEX, 236, 245, ["sizeguard"]),
    ("I45", INDEX, 247, 250, ["Defaults per package"]),
    ("I46", INDEX, 252, 260, ["visually beautiful"]),
    ("I47", INDEX, 262, 269, ["webui/README.md"]),
    ("I48", INDEX, 271, 272, ["Chakra menu item needs"]),
    ("I49", INDEX, 274, 275, ["docs/text-boxes.md"]),
    ("I50", INDEX, 277, 285, ["Web checks:", "gx brief -C webui biome"]),
    ("I51", INDEX, 286, 294, ["make web-types"]),
    ("I52", INDEX, 295, 305, ["tygo makes a TypeScript union"]),
    ("I53", INDEX, 306, 307, ["Run the whole e2e suite", "make web-e2e"]),
    ("I54", INDEX, 309, 311, ["design-system.md"]),
    ("I55", INDEX, 312, 312, ["keymaps on the statusbar"]),
    ("I56", INDEX, 313, 313, ["prefer the LSP tool over grepping"]),
    ("I57", INDEX, 314, 315, ["Run Go tests per package", "never `go test ./...`"]),
    ("I58", INDEX, 316, 317, ["ui/notify"]),
    ("I59", INDEX, 318, 319, ["Avoid creating `New()`", "New()` functions"]),
]


def norm(text):
    return " ".join(text.split())


def history(paths_spec):
    """Commits oldest first that touched any matching path, with the paths each one touched."""
    out = git("log", "--reverse", "--format=@@%h|%ad|%s", "--date=short", "--name-only", "--", *paths_spec)
    commits = []
    for line in out.splitlines():
        if line.startswith("@@"):
            commits.append((line[2:].split("|", 2), []))
        elif line.strip() and commits:
            commits[-1][1].append(line.strip())
    return commits


GROUPS = {
    SKILL: [":(glob)**/*implement*/**/*.md", ":(glob)**/*implement*.md"],
    INDEX: [".ai/index.md", "AGENTS.md", "CLAUDE.md", ".ai/AGENTS.md"],
}

found = {}
for target, spec in GROUPS.items():
    pending = [r for r in RULES if r[1] == target]
    for meta, names in history(spec):
        if not pending:
            break
        blobs = [norm(git("show", f"{meta[0]}:{name}")) for name in names]
        text = "\n".join(blobs)
        still = []
        for rule in pending:
            hit = next((p for p in rule[4] if norm(p).lower() in text.lower()), None)
            if hit:
                found[rule[0]] = (meta, hit)
            else:
                still.append(rule)
        pending = still

totals = {}
for rid, path, a, b, _ in RULES:
    with open(f"{REPO}/{path}") as f:
        lines = f.read().split("\n")
    words = len(" ".join(lines[a - 1 : b]).split())
    meta, hit = found.get(rid, (("?", "?", "?"), ""))
    if not rid.endswith("b"):
        totals[path] = totals.get(path, 0) + words
    print(f"{rid}|{a}-{b}|{words}|{meta[0]}|{meta[1]}|{meta[2][:110]}|{hit}")

for path, total in totals.items():
    with open(f"{REPO}/{path}") as f:
        print(path, "rows", total, "file", len(f.read().split()))
```

`totals.py`:

```python
"""Sum the "action (saves)" column of the findings tables, per file and action."""

import re
import sys

totals = {}
for line in open(sys.argv[1]):
    cells = [c.strip() for c in line.strip().strip("|").split("|")]
    if len(cells) < 9 or not re.fullmatch(r"[SI]\d+", cells[0]):
        continue
    action = cells[-1].split()[0].strip(",:")
    saves = int(re.search(r"\((\d+)\)", cells[-1]).group(1))
    key = ("skill" if cells[0][0] == "S" else "index", action)
    count, words = totals.get(key, (0, 0))
    totals[key] = (count + 1, words + saves)
for key, (count, words) in sorted(totals.items()):
    print(*key, "rows", count, "words", words)
for name in ("skill", "index"):
    print(name, "total saved", sum(w for (f, _), (_, w) in totals.items() if f == name))
```
