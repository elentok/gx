# Which mock-check skill text becomes redundant or must change once gx enforces the gate

Research for map ticket `gx:mock-check-gate/11`. All line numbers are at commit 31d4e03ad. Sources: the skill files named below, `skills/skilltext/*_test.go` (tests that pin skill wording), the map's Decisions so far and the Resolutions of tickets 02 to 10. Research 01 (`research/mock-check-unchecked-causes`) was read as context only.

## Summary

- The gate covers only `## Mock check` states. Everything else stays: unwritten tests and e2e flows are not gated, so the "not finishing steps" rule, the 10K allowance, the `gx check` rules and the story rules keep their text.
- Most mock lines in `gx-implement/SKILL.md` do not get deleted. They change from "you must not report finished" (an order the Agent ignored) to "gx refuses finished; this is how you settle a state" (the run steps for the new commands).
- Four places lose a rule that the gate now contradicts: the `unchecked` exits (MOCK-CHECK.md lines 22-27, 53-56, 111-116; implement lines 355-357), `## Spec deviations` as the home of a kept mock difference (implement line 353-354; verify SKILL.md line 126), `verified add --mock-label` for Mock rows (verify SKILL.md, part-body.md, MOCK-CHECK.md), and "no `blocked_by`, nothing recorded" in the fork protocol (gx-tracker-forking.md lines 32-34; implement lines 225-229).
- Several skilltext Go test anchors pin phrases that change. They must change in the same commit as the skill text (list in the section "Tests that pin the wording").
- Three gaps need a spec decision before the text can be written (section "Gaps the spec must close").

## gx-implement/SKILL.md, Forking when the ticket outgrows budget (lines 144-246)

| Line | Quote | Verdict |
| ---- | ----- | ------- |
| 152-155 | "Trigger a fork at **90K** of **total** context ... gx also sends one note when total passes **90K**. It does not stop the session. Act on it as the 90K trigger" | **Keep.** Ticket 07 keeps the 90K note and the interrupt. Add one sentence: the note also says how many mock states are unsettled; those are not finishing steps. No "reserve" text. |
| 156-158 | "The ticket's budget counts work only ..." | **Keep.** Not about mocks. |
| 163-167 | "gx interrupts an implement session once, 20000 below the smart zone ... then finish a tiny remainder or fork the rest." | **Keep.** Interrupt unchanged (ticket 07). |
| 179-181 | "A new session costs much start-up context ... finish in this session if what is left is only finishing steps, or named edits of about **10K**" | **Keep.** Unwritten tests still need it. |
| 187 | "An unrun Mock check and unwritten tests are not finishing steps. They count toward the 10K." | **Rewrite, short.** Ticket 07 says the existing 10K text already forces the fork (one state is about 14K). Keep the rule for tests. For the Mock check say it as a fact gx enforces: "Unwritten tests are not finishing steps. They count toward the 10K. An unsettled mock state counts too, and gx refuses `finished` while one is left, so it goes to a fork child." Gate cannot see unwritten tests, so the tests half stays. |
| 192-193 | "Otherwise, and for a kind-mismatch, fork:" | **Keep.** |
| 210-212 | "**Create the follow-up ticket(s)** ... `gx tickets add <epic> --parent <original-id> --slug ... --body -`" | **Rewrite (add).** Add: gx copies the original's unsettled mock states into the child's `## Mock check` (first child without `--no-mock-check`). So the Agent writes no `## Mock check` for the carried states, and never retypes them. Add the flag name. Research 01 found 4 fork children with no section; this removes that. |
| 213-225 | child body rules, `## Unfinished diff`, claim lint | **Keep.** Not about mocks. |
| 225-229 | "`parent` is the only edge a fork produces: give the new ticket no `blocked_by` naming the original, and record nothing about it on the original. Move any not-yet-finished acceptance criteria ..." | **Rewrite (narrow).** Still true for the Agent: it records nothing by hand. Add "gx records the mock hand-over in your `## Mock results` itself." Acceptance criteria move stays (criteria are not gated). |
| 229-231 | "This chain is uncapped - each fork narrows what's left, so it's self-limiting. Do this **autonomously**" | **Rewrite.** Keep "uncapped" and "autonomously". Replace "each fork narrows what's left" for mock states with the gate rule: each link must settle at least one inherited state. A link that settled none needs a non-empty `## Recovery plan` section in the fork body (once); a second no-progress link in a row is refused and gx pauses the ticket with a question (ticket 05). |
| 233-237 | "Size the child from what you measured." | **Keep.** Add nothing: a child carrying `n` states already sizes by 14000 per state in gx-to-tickets. |
| 238-246 | "**Close the original**, with `gx tickets set <addr> --iteration-status finished` ..." | **Rewrite (add one line).** The original's finish passes only when each state is settled or copied to a child. If gx refuses, the cause is a state with no result and no child: fork it or settle it; never retry the finish. |

## gx-implement/SKILL.md, Mock check (lines 325-360)

| Line | Quote | Verdict |
| ---- | ----- | ------- |
| 325-331 | "If the ticket has a `## Mock check` section, run it before you report finished ... A ticket without that heading does not read `MOCK-CHECK.md`" | **Keep.** It is the "when" for the Agent; the gate also keys off the section. Reword "before you report finished" to "gx refuses `finished` until each listed state has a result". |
| 332-334 | "Read the mock HTML styling for the parts you build before you write any code" | **Keep.** gx cannot see whether the Agent read it. |
| 335-336 | "put `data-mock-part=\"<p>\"` ... on each listed part, in source code ... Never inject it at check time." | **Keep.** `mock add` checks part names but not the source attribute. |
| 337-338 | "Run the mock check before the final `gx check`, not after it." | **Keep and add.** Add: a result binds to the `webui/` tree id (ticket 02), so a later `webui/` edit makes it stale and the finish check treats it as unrecorded. After any `webui/` edit, record again. This is the new "how". |
| 340-341 | "The map's mock directory is `$(gx tickets root)/<map-slug>/mocks/` ..." | **Keep.** Needed to pass `--mock`. |
| 342-343 | "Run the steps in gx-ui-check/MOCK-CHECK.md for each listed state and width, part by part" | **Keep.** Add: record each unit with `gx tickets mock add <addr> --mock <file> --state <s> --width <w> --part <p> --verdict ...` (ticket 02). Skill text must stay as the how for this verb: flags, PNG pair for `pass`, note for `fail` and `unchecked`, one call per mock, state, width and part, a second call replaces the first. |
| 344 | "Check only the parts the ticket built." | **Keep.** `mock add` refuses units not in `## Mock check`; the parts rule stays for what the ticket lists. |
| 345-347 | "Every listed state needs a result line (`pass`, `fail`, `unchecked`) in your report. A state that is `unchecked` ... blocks `finished`: never report `finished`." | **Rewrite.** Delete "in your report" and "never report finished" as the rule. Replace: "Every listed state needs a result recorded with `gx tickets mock add`. A state with no `pass` is unsettled, and gx refuses `finished` for it. Settle it by fixing, by an approved difference, or by a fork child or handed-over state." Free text in a summary is never read as a result (ticket 02). |
| 348-349 | "A `pass` needs a PNG read that returned an image. After the first empty read, record `unchecked` for that state and stop checking it; computed styles are never a substitute." | **Keep.** gx checks the PNGs decode and are not blank, but cannot know the Agent looked at them. After an `unchecked`, add: the state is now unsettled; fork it. |
| 350-352 | "Skipping the check is never a question to ask a person ... Only a tool failure you cannot get past ... justifies 'When only a person can answer'" | **Keep.** gx cannot stop a rubber-stamp question. Note this is the only exit that is not fork or hand-over, and it pauses the ticket. |
| 353-354 | "Fix each look difference. A difference kept on purpose goes under `## Spec deviations` (below), with the reason." | **Rewrite (the main change here).** A kept difference no longer lives under Spec deviations (research 01: 8 kept `fail` rows). New text: fix each difference. A difference stays only with a `## Mock approvals` line (ticket 03): listed in advance by the ticket writer with a citation gx resolves, or approved by the Person's answer to `gx tickets ask --difference "<part> <property>"`, then `gx tickets mock approve <addr> --question <seq>` (name open, ticket 09). The Agent never approves one itself; "cosmetic" is not an approval. Note: skill text must also tell the Agent to list one line per difference in the `fail` note, because gx matches approvals to those lines. |
| 355-357 | "Not the gx repo (no `testutil/gxfixture`)? The fixture-based check cannot run ... report each state `skipped: no gx fixture` plus what you saw, and finish." | **Keep, flagged.** The gate must exempt this case or `mock add` cannot run (needs PNGs from the fixture). The spec must say so. See "Gaps the spec must close". |
| 358-360 | "A named mock file that is missing is a check that cannot run. Follow 'When only a person can answer' ... Never report a check that did not run." | **Keep.** gx cannot create a missing mock file. Drop the last sentence's role as the only guard: the finish gate now refuses too. |

## gx-implement/SKILL.md, other places

| Line | Quote | Verdict |
| ---- | ----- | ------- |
| 305-308 | "The [Mock check](#mock-check) rules still hold: an `unchecked` state still blocks `finished` where that section says so, and a ticket-allowed fallback does not override it unless the ticket's text says it does." | **Rewrite.** gx enforces it; "unless the ticket's text says it does" is wrong under the gate (no grandfathering, no ticket text override). New: "gx refuses `finished` while a mock state is unsettled, whatever fallback the ticket allows." Pinned by `check_rules_test.go:253` ("still blocks `finished`"). |
| 300-301 | "**the ticket itself allows a fallback**: take it, record it under `## Spec deviations`, and finish" | **Keep, add exception.** A fallback never covers a mock state. |
| 362-366 | "Record deliberate spec deviations ... not bugs or unfinished work" | **Keep.** Still for non-mock deviations. Add nothing; line 353 carries the mock exception. |
| 309-323, Premise rejected | (commitless finish) | **Keep.** Not mock related. A premise-rejected ticket with a `## Mock check` still needs the states settled or approved: spec question, not a text change today. |

## gx-tracker-forking.md

| Line | Quote | Verdict |
| ---- | ----- | ------- |
| 9-10 | "`parent` is the whole protocol" | **Rewrite.** `parent` is still the only structural edge, but gx now copies unsettled mock states on `add --parent`. Say "the whole protocol for the Agent". |
| 17-28 | the `gx tickets add --parent` command and its bullets | **Rewrite (add bullets).** (a) gx copies the original's unsettled mock states into the child's `## Mock check` (first child added without `--no-mock-check`); (b) when the original is itself a no-progress mock-check child, the body needs a non-empty `## Recovery plan` and a second no-progress link is refused; (c) refusal reasons for these. Keep the existing "A refused add creates nothing" line, now covering the new refusals. |
| 29-30 | "The original is finished by reporting `--iteration-status finished`" | **Keep.** |
| 32-34 | "Nothing else is written. In particular a fork child gets **no** `blocked_by` naming the original, and the original records nothing about what it forked." | **Rewrite.** True for `blocked_by`. Wrong now for mock states: gx writes a hand-over line in the original's `## Mock results` and the states in the child's `## Mock check`. Say "the Agent writes nothing else". |
| 36-39 | "Nothing downstream needs editing either ..." | **Keep.** |
| 41-47 | "A child is handed off as soon as its `add` prints the address ..." | **Keep.** Still true; gx's copy happens inside `add`. |

## gx-verify-epic/ (SKILL.md, collect-and-lone.md, part-body.md)

| File and line | Quote | Verdict |
| ------------- | ----- | ------- |
| SKILL.md 94 | "For Mock states lines, follow `MOCK-CHECK.md` (below); its screenshots are allowed." | **Keep.** |
| SKILL.md 115-116 | "**Mock states lines.** These steps apply only when the part (or lone ticket) has Mock states lines." | **Keep.** |
| SKILL.md 118-120 | "Check each line like a story. Start the line's fixture scenario ... Follow the steps in MOCK-CHECK.md; do not copy them here." | **Keep, rewrite "like a story".** The Mock row now settles by a different rule from a story (no `unchecked` with a reason). Say "Check each line, but a Mock row is not recorded like a story." |
| SKILL.md 121-122 | "A missing mock file named by a Mock states line is an `unchecked` line plus a finding, never a silent skip." | **Rewrite.** Ticket 06: `unchecked` no longer settles a Mock row. The missing file is a finding with a fix ticket; the row stays unsettled and blocks a clean finish. Pinned by `mock_rules_test.go:180`. |
| SKILL.md 123-125 | "Write one result line per Mock states line, with the same verdicts as a story line (`pass`, `fail`, `unchecked`) ... Record it with `--mock-label`" | **Rewrite.** Record each Mock unit with `gx tickets mock add` (ticket 06), not `verified add --mock-label`. Keep the `## Results` line format only if gx still writes a Results line for Mock rows (spec question; see gaps). Pinned by `mock_rules_test.go:179` ("`pass`, `fail`, `unchecked`"). |
| SKILL.md 126 | "A difference listed in the epic's `## Spec deviations` is not a finding." | **Rewrite for mock differences.** A mock difference with a `## Mock approvals` line is settled, not a finding. A Spec deviations bullet no longer settles a Mock row. Keep the line for non-mock deviations. Ticket 06 leaves open how a Slice's row is matched to a result recorded in an implement ticket. |
| SKILL.md 127 | "Any other look difference is a finding. Step 6 decides it like any finding, so it gets a fix ticket." | **Keep.** Matches ticket 06 ("A verify part may record a `fail` as a finding, with its fix ticket"). |
| SKILL.md 140-143 and 151-152 | "needs human ... an `unchecked` entry with a reason passes the finish check ... does not block a clean round" | **Keep.** Stories only. Add a clause: this never applies to a Mock row. |
| SKILL.md 154-174 | "Blocked preconditions" (`unchecked, blocked:`) | **Keep.** Stories only. A Mock row is not covered by a blocked precondition under ticket 06; say so in one line. |
| SKILL.md 176-194, Verified section | "`gx tickets verified add ... --unit 'Story <n>'` ... A Mock states unit also needs `--mock-label ...`" (lines 188-192) | **Rewrite (delete the Mock bullet, add a pointer).** Lines 188-190 keep the story key rule. Delete line 191-192's `--mock-label` bullet; point Mock rows to `gx tickets mock add`. The "valid keys" error text names `Mock states:<name>` keys today; the spec should drop those keys from `verified add`. |
| collect-and-lone.md 25-26 | "The Mock states list is part of the Verification section. Read it with the stories, and check its lines like a part does" | **Keep.** |
| collect-and-lone.md 41 | "Check a Mock states line only when a ticket of this Slice builds that state (its `## Mock check`)." | **Keep.** This is how a Slice row is scoped; ticket 06 lists matching a row to a result as open, so this line is the how until the spec closes it. |
| collect-and-lone.md 130-131 | "Each Mock states line gets a row too, labelled `Mock <state> <width>`." | **Keep.** Add: the verdict column of a Mock row is `pass`, or `fail` plus approval, only when gx accepts the clean round. |
| collect-and-lone.md 138-141 | "Keep `unchecked` for every story a cap stop left unchecked ... Do not recheck a part's `pass`." | **Keep.** Stories. Mock rows follow `mock add` records. |
| collect-and-lone.md 167-175 | "Checks that cannot pass as written ... Accept it as `unchecked`" | **Keep for stories, rewrite to exclude Mock rows.** Ticket 06: accepting `unchecked` no longer settles a Mock row. |
| collect-and-lone.md 203-206 | "A fix ticket for a finding about look or layout must carry a `## Mock check` section ... Without it the implementing agent never opens the mock" | **Keep.** Add: for an unreachable state, the fix ticket's `## Mock check` makes it reachable (ticket 06). The `## Mock check` text on the fix ticket is the only way the gate sees the state. |
| collect-and-lone.md 267-270 | "Include the mock states still due ... Keep each story's and mock state's record command." | **Rewrite.** "Record command" for a mock state becomes the `mock add` form. |
| collect-and-lone.md 286-290 | "**Clean round**: every story passes and every finding was fixed inline ... Blocked and `needs human` stories do not stop a clean round." | **Rewrite.** Add "and every Mock row is `pass` or an approved `fail`". Also say gx refuses a clean `finished` otherwise (block cap and pause, ticket 06). The collect ticket today decides a clean round by its own judgement (ticket 06 claim, step 7). Keep the rule as the Agent's how; gx now backs it. |
| part-body.md 15-16 | "Per Mock states line of the spec's Verification section: the line word for word ... and its estimate" | **Keep.** |
| part-body.md 17-20 | "Each story block and each Mock states line ends with its own record command ... A Mock states line adds `--mock-label 'Mock <mock path> <state> <width>'`." | **Rewrite.** A Mock states line ends with a `gx tickets mock add ...` command template (`<addr>` literal), not `verified add --mock-label`. The `verify-parts` renderer in Go emits this text; its template changes with it (code, outside this ticket). |
| part-body.md 22-23 | "A next-round part also adds ... the same record command." | **Keep.** |

## gx-ui-check/MOCK-CHECK.md

| Line | Quote | Verdict |
| ---- | ----- | ------- |
| 3 | "gx-implement and gx-verify-epic follow these steps." | **Keep.** |
| 6-8 | shell rules | **Keep.** |
| 10-28 | "Projects without the gx fixture ... An implement ticket reports each state `skipped: no gx fixture` ... does not block `finished`" and "`unchecked` with a reason counts as checked for the finish gate" | **Keep, flagged.** The skilltext test pins line 27's sentence (`mock_rules_test.go:222`). It is the one place a verify `unchecked` with a reason still counts. The spec must say the gate exempts projects with no `testutil/gxfixture`, or else this line contradicts ticket 06. Needs the gap decision below. |
| 30-44 | "Run the check in a subagent ... Record its result lines as returned: never turn an `unchecked` or `fail` into a `pass` you did not see." | **Keep.** Rewrite one clause: the subagent returns lines; the parent records each with `gx tickets mock add` (or the subagent runs it; spec choice). gx cannot see whether a `pass` came from a PNG the Agent read. |
| 48-56, step 1 | "A part or state missing from the mock: record that line as `<state>: unchecked part <name> is not in the mock ...`, ask no question ... It does not block `finished`, like a fixture-unrenderable state." | **Rewrite.** Under the gate the state stays unsettled, so "does not block finished" is false. This is the plan-time defect of ticket 12 (`queued-strip`). Until gx rejects it at plan time, the text must say: record it `unchecked` and open a fork child or ask the Person; never finish. Pinned by `mock_rules_test.go:66` ("is not in the mock"). Needs spec decision (gaps). |
| 57-68 | step 2, fixture start and `gx brief web-build` | **Keep.** `mock add` checks the build is newer than the sources, but the Agent still runs the build. |
| 69-103, steps 3-6 | playwright and `gx mock shot` commands | **Keep.** The "how". |
| 104-110, step 7 empty read | "A read that returns an empty result means the state is unchecked ... Never write `pass` for a state whose PNGs you did not see." | **Keep.** gx catches blank PNGs only; it cannot catch a PNG the Agent never read. |
| 111-116 | "Broken mock ... The state's line is `<state>: unchecked mock is broken ... never mark it `fail` or `pass`. File one follow-up" | **Keep and add.** Add: the state stays unsettled; the ticket then forks, or asks per "When only a person can answer". A follow-up alone no longer lets it finish. Pinned by `mock_rules_test.go:65`. |
| 118-130 | hover, clipping, pictures, TUI checks | **Keep.** Not enforceable. |
| 131-133, step 8 | "Give every listed state a result line: `pass`, `fail` (with the differences) or `unchecked` (with the reason). A part check has one line per part ..." | **Rewrite.** One `gx tickets mock add` call per mock, state, width and part (ticket 02 unit, same grain as the sentence). The `fail` note has one line per named difference (ticket 03); `unchecked` is a reason, not a settled result. |
| 134-143, step 9 | "Write the result lines to a file ... Run `go run ./testutil/mockcheck/cmd <file>` ... It refuses a `pass` whose PNGs are missing, tiny or do not decode ..." | **Delete as a manual step, replace.** Ticket 02: `mock add` runs these checks inside the command, so the hand-run file and the `mockcheck/cmd` run are redundant for recording. Keep the PNG-validation facts as a description of what `mock add` refuses. Rewrite the result-line format to the `mock add` flags. Pinned by `mock_rules_test.go:58-61`. If the subagent still returns lines to the parent, keep one short line format as the hand-off. |
| 145-149 | "Fixture-unrenderable states ... record it `unchecked` under `## Spec deviations` and finish without asking. It does not block `finished`." | **Keep.** Ticket 04 default: a state on that CATALOG list is never in `## Mock check`, so the gate never sees it. Still needed: gx cannot know the Agent met such a state mid-build. Pinned by `mock_rules_test.go:73-74`. |
| 151-157 | "What wins" | **Keep.** Judgement; not enforceable. |
| 159-165 | "Phone states", "Stop the fixture" | **Keep.** |

## gx-to-tickets/SKILL.md and its ticket text

| Line | Quote | Verdict |
| ---- | ----- | ------- |
| 195-200 | "For an implement ticket, add 14000 to `expected_context_window` per mock state ... allow at most 4 mock states per implement ticket ... split the ticket." | **Keep.** The 4-cap is also the `hand-over` cap (ticket 10), and `MockStateTokens` stays 14000. One word change: say the cap also bounds a ticket that receives a hand-over. |
| 202-206 | "Else name the gxfixture scenario for every mock state; if none exists, add an implement ticket that creates it and block every ticket that checks it ... never list a fixture-unrenderable state in `## Mock check`." | **Rewrite (add the ticket 04 rule).** Add: a state is listed only in the ticket that makes it reachable; its fixture, seed or wiring work goes in that ticket or in a ticket that blocks it. Keep the rest. Pinned by `mock_rules_test.go:156-162`. |
| 222-225 | "`mock_states` ... A `mock_states` line reads `<mock file>, <state>, <width>, parts: <parts>`." | **Keep.** |
| writer.md 99-112 | the `## Mock check` template and `### Styling facts` | **Keep.** This is the section gx reads (mockmisses parser, ticket 02). Writer must also add `## Mock approvals` lines only through the new command (ticket 03/09); add one sentence if the writer is to prepare approvals before the build. |
| fix-tickets.md 54 | `## Mock check` in the fix-ticket template | **Keep.** |

## Tests that pin the wording

The skilltext tests assert these strings, so the skill commit must change them in the same change:

- `mock_rules_test.go:58-61` (`go run ./testutil/mockcheck/cmd <file>`, the `<state>: pass <mock.png> <built.png> | ...` line, "prints one line per image it validated"): step 9 of MOCK-CHECK.md.
- `mock_rules_test.go:66` ("is not in the mock") and `:65` ("unchecked mock is broken"): MOCK-CHECK.md step 1 and step 7.
- `mock_rules_test.go:99` ("blocks `finished`") and `check_rules_test.go:253` ("still blocks `finished`"): implement lines 345-347 and 305-308.
- `mock_rules_test.go:179-180` (`pass`, `fail`, `unchecked` and "is an `unchecked` line plus a finding"): verify SKILL.md lines 121-125.
- `mock_rules_test.go:222` ("`unchecked` with a reason counts as checked for the finish gate"): MOCK-CHECK.md line 27.
- `mock_rules_test.go:156-162` (to-tickets sizing and "No `testutil/gxfixture`: plan no mock units"): to-tickets lines 195-206, stays unless that text is reworded.

## Gaps the spec must close

- **Projects without `testutil/gxfixture`.** Implement text (355-357) and MOCK-CHECK.md (22-27) say `skipped: no gx fixture` finishes, and a verify `unchecked` with a reason counts. Decisions 02 and 06 define "settled" as `pass`, an approved `fail`, or a hand-over, and `mock add` needs fixture PNGs. The spec must name the exemption (a project without the fixture is not gated) or those lines contradict the gate.
- **A part missing from the mock, a broken mock, a missing mock file.** All three text rules say "unchecked, does not block finished" or "ask" (MOCK-CHECK.md 53-56, 111-116, implement 358-360). Under the gate none of them settles. Ticket 12 covers the missing-part case at plan time; the spec must say what the Agent does when it meets one at build time (fork, or a question to the Person), or the text cannot be written.
- **Where the verify Mock row finds its result.** Ticket 06 leaves open how a Slice's Mock row is matched to a result recorded in an implement ticket, and whether gx still writes a `## Results` line for a Mock row. The verify text at SKILL.md 123-125 and collect-and-lone.md 130-131 depends on it.

## Claims

1. Skill text claims (lines, quotes, verdicts above) read from the files at 31d4e03ad: `skills/gx-implement/SKILL.md`, `skills/gx-tracker-forking.md`, `skills/gx-verify-epic/SKILL.md`, `skills/gx-verify-epic/collect-and-lone.md`, `skills/gx-verify-epic/part-body.md`, `skills/gx-ui-check/MOCK-CHECK.md`, `skills/gx-to-tickets/SKILL.md`, `skills/gx-to-tickets/writer.md`. Proof: Read of each file, and `rg -n -i "mock"` over `skills/`.
2. Several skilltext test anchors pin wording that changes: `skills/skilltext/mock_rules_test.go` lines 58-61, 65-66, 73-74, 99, 156-162, 179-180, 222; `skills/skilltext/check_rules_test.go` line 253. Proof: `rg -n` of those phrases over `skills/**/*_test.go`, and Read of `mock_rules_test.go` lines 60-100 and `check_rules_test.go` lines 240-265. Commit 31d4e03ad.
3. The decisions used (`mock add`, `## Mock results`, `## Mock approvals`, `mock approve`, `mock hand-over`, verify gate, fork progress rule, 90K note line, no grandfathering) come from the map's Decisions so far and the Resolutions of tickets 02 to 10, read this run with `gx tickets show mock-check-gate` and `gx tickets show mock-check-gate --section Resolution --tickets 02,03,04,05,06,07,09,10`.
4. No other skill outside the listed files carries a mock-check rule that the gate changes: `skills/gx-tracker-questions.md`, `skills/gx.md` and `skills/gx-wayfinder/SKILL.md` mention "mock" only for a mock URL button, a file listing and the prototype's "Store the approved mock" step. Proof: `rg -n -i "mock"` on those three files. Commit 31d4e03ad.
5. Research 01 (`research/mock-check-unchecked-causes`) was used only for context: 8 kept `fail` rows, 4 fork children without `## Mock check`. Proof: its Summary, shown in the first lines of `git show research/mock-check-unchecked-causes:docs/research/mock-check-unchecked-causes.md`.
6. I did not run `gx check`: the commit holds only this docs file.
