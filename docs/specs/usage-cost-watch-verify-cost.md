# Cut verify ticket cost

## Problem Statement

Verify tickets (`type: verify`, run by the verify skill: parts, a collect ticket, or one lone ticket) spent $587 in 4 weeks, 10.1% of all Claude spend. The money goes to the startup context that every turn re-reads (about 35K tokens, much of it skill and agent listings the ticket never uses), to 1-hour cache writes that short part sessions do not need, to skill text a part never follows, to a slow two-step fixture start, and to look checks done by eye. Fix rounds add more because next-round parts are written by hand.

The Person wants the average cost per verify ticket down by at least 20%, without verify catching fewer failures.

## Solution

One Slice, one `-impl` epic, one merge. It ships these cuts, none of which removes a check:

- Verify parts (and their subagents) use the 5-minute cache lifetime. Collect and lone tickets keep 1 hour.
- Every queued ticket kind starts with a smaller context: skill listings show names only, three agent types are denied, two tools are removed.
- The verify skill is split by role, so a part loads only the text it follows.
- One fixture flag builds the web UI and starts the fixture in one call.
- gx code writes and packs next-round parts and cap-stop extra parts under the 45K part limit.
- A code-made look helper compares mock and built parts by `data-mock-part` and writes expected-versus-actual rows. The verify skill uses it only if an automated ship-gate test passes.
- An after-ship watch (a weekly gx Schedule) compares the 14 days before and after the merge: fix tickets per epic from verify, and cost per verify ticket.

The cost target is a cut of at least 20% in the average cost per verify ticket, against the 2 weeks just before the merge. Missing it does not fail the epic.

## User Stories

1. As the Person, I want verify part sessions to use the 5-minute prompt cache lifetime, so that short part sessions stop paying the 1-hour cache write price.
2. As the Person, I want the subagents of a verify part to use the 5-minute cache lifetime too, so that no part of a part's cost stays at the 1-hour price.
3. As the Person, I want planned parts, next-round parts and extra parts after a cap stop all to count as parts for the cache lifetime, so that no kind of part is missed.
4. As the Person, I want collect and lone verify tickets to keep the 1-hour cache lifetime, so that tickets that wait on `gx check --full` do not lose money.
5. As the Person, I want every other ticket kind and the Judges to keep their cache setting, so that the change stays inside verify parts.
6. As the Person, I want every queued ticket kind to start with skill listings that show names only, so that no ticket re-reads about 7K tokens of descriptions on every turn.
7. As an Agent, I want every skill to stay callable by name after the listing cut, so that the cut does not stop a skill from loading.
8. As the Person, I want the agent types `Plan`, `claude-code-guide` and `statusline-setup` denied for queued tickets, so that their listing text leaves the startup context.
9. As an Agent, I want `Explore` and `web-fetch` to stay available, so that tickets that use them keep working.
10. As the Person, I want the tools `ReportFindings` and `ListAgents` removed for queued tickets, so that unused tool definitions leave the startup context.
11. As an Agent in a queued ticket, I want the prompt of my launch not to tell me about `ListAgents`, so that the prompt does not name a tool I no longer have.
12. As the Person, I want Design sessions and my own chats to keep today's startup context, including the `ListAgents` clause that the `gx-local-tracker` skill they load keeps (they still have the tool), so that the cut touches queued tickets only.
13. As a verify part, I want the main verify skill file to hold only what a part follows, so that I do not load collect and lone steps I never run.
14. As a collect or lone ticket, I want my steps in a second file that only I open, so that parts do not pay for them.
15. As an Agent that writes a part body, I want the part body format and part limit in a third file, so that only a session that writes a part loads it.
16. As the Person, I want no rule of the verify skill reworded or dropped by the split, so that the split cannot loosen a check.
17. As a maintainer, I want the skill text tests and the skill bundle list to follow the new files, so that the split cannot go stale unnoticed.
18. As a verify part, I want one fixture flag that builds the web UI quietly and then starts the fixture, so that one background call replaces two calls and a long build log.
19. As a verify part, I want the verify skill's start step to show that command, so that I do not open the fixture guide just to start.
20. As a collect or lone Agent, I want gx code to write the next-round parts from the stories I pick, so that I do not hand-write bodies.
21. As the Person, I want each next-round story to keep its finding and its fix ticket, and each part to name its fix tickets as blockers, so that every re-check is still made.
22. As the Person, I want next-round parts packed under the 45K part limit, so that parts are fewer and no part is oversized.
23. As a collect or lone Agent, I want gx code to write the extra parts for stories a cap stop left unchecked, so that these parts are not hand-written either.
24. As a collect or lone Agent, I want to keep writing corrected-check parts by hand under the part body format, so that the check text I correct stays mine to write.
25. As the Person, I want first-round parts to keep the 45K limit and the plan's estimates unchanged, so that the cap-stop rate does not rise.
26. As a verify part, I want a code-made helper that compares a mock part and the built part by `data-mock-part` and writes rows of expected against actual (box, colour, background, border, outline, box-shadow, fill, stroke, transform, font family, font size and weight, padding, margin, gap, radius, text), so that colour, text and gap differences show as numbers. Inside a matched part it also writes two row kinds: a "child count" row (the expected count against the actual count, an extra or a missing child alike) and a "text" row (the whole text of the part). It does not pair unhooked children one by one with mock elements.
27. As a verify part, I want a state whose every row is inside tolerance, with no missing row and no "child count" or "text" row outside tolerance, to get `pass` from the helper file without reading any image, so that clean states cost no image reads.
28. As a verify part, I want a state with a row outside tolerance (a "child count" or "text" row included) or an element missing on the built page to get a by-eye read of those parts only, with each row ruled "real defect", "fine" or "unsure", so that I read images only where the helper found a difference.
29. As the Person, I want a state with any "real defect" or "unsure" row to get `fail` and be handled as a finding, so that doubt never turns into a `pass`.
30. As the Person, I want `pass` for such a state only when every flagged row is "fine", and each "fine" to name its reason (a listed spec deviation, or a difference no person would notice), so that no difference is waved through silently.
31. As the Person, I want a state with no matching `data-mock-part` to get no `pass` from the helper and to stay a by-eye read, so that an empty row list is never taken as a match.
32. As a verify part, I want the mock-check `pass` to accept a citation of the helper file in place of PNGs for a state with rows, so that a helper pass can be recorded.
33. As the Person, I want the mock-check validator still to refuse a `pass` that cites neither PNGs nor a helper file, so that no `pass` goes unproven.
34. As the Person, I want an automated ship-gate test that gives a row for each of 11 known look defects taken from real cases, a row for each defect class the 11 do not cover, except the named known gaps (each class with at least one real pair), and no helper `pass` for a state with missing hooks, and no row outside tolerance on clean pairs, so that the helper is trusted only after it is proven on the kinds of defect verify really caught.
35. As the Person, I want the verify skill to use the helper only if the ship gate passes, and otherwise to ship the rest unchanged, so that a failed helper cannot hurt verify.
36. As the Person, I want a weekly gx Schedule in project `gx` (Monday 09:00) created on my own gx server by the epic's last implement ticket, with its name recorded, so that the after-ship check runs without me.
37. As the Person, I want the count script that counts verify catches kept in the repo, so that the watch runs an unchanged, repeatable count.
38. As the Person, I want each Schedule run to stop until 14 days have passed since the change merged, so that the "after" window is complete.
39. As the Person, I want the run, once 14 days have passed, to count the 14 days before and after the merge, send the numbers with `gx notify`, and delete its own Schedule, so that the watch ends itself.
40. As the Person, I want a drop of 25% or more in fix tickets per epic from verify to raise a warning and file a bug follow-up with the numbers, so that a possible loss of catches is looked at; nothing is reverted.
41. As the Person, I want the same run to report the average cost per verify ticket in both windows against the 20% target, and to list bugs filed after an epic's verify finished, so that I see the saving and the possible misses.
42. As the Person, I want no check of this epic to wait for the 2-week result, and a missed 20% target not to fail the epic, so that the epic can close at merge.

## Implementation Decisions

### Cache lifetime for verify parts

- A launch of a ticket whose body has the line `Role: part` sets the 5-minute cache lifetime for the session and for its subagents. This is the same pair of settings gx sets for Judges today. Every other ticket keeps 1 hour. The implementer picks how the launch recognises a part (the body line is the marker, as the collect ticket already is).
- It covers planned parts, next-round parts and cap-stop extra parts, because all carry `Role: part`. A lone ticket has no `Role:` line and keeps 1 hour; a collect ticket keeps 1 hour.
- The setting is a Claude Code setting. A Codex launch is unchanged.
- Modelled saving about $73 in 4 weeks (12.5% of verify spend). No test run first: the setting already gives 5-minute storage in Judge sessions, and the after-ship watch reports the real cost. A part's first turn reads about 18K tokens earlier sessions stored; if a part could never reuse them, up to about $35 comes off the saving.

### Leaner startup context for every queued ticket

- The one place that builds the launch for queued tickets (every project's implement, code review, merge, evolve, investigate, conflict resolution and verify tickets) changes. Design sessions, the Person's chats and Judges keep their launch.
- Skill listing: names only for every skill, using a 1-character description cap with a very small listing budget fraction, and no per-skill overrides. Bundled skills show only an ellipsis after the name. Both settings were run together in `-p` and in a pty launch (Claude Code 2.1.334): no skill had description text and skills loaded by name. The Bash guard hook was checked in `-p` only. The merged launch settings keep the `hooks.PreToolUse` Bash entry next to the two listing keys, for both runner kinds (a launch test pins it).
- Keep the listing budget setting next to the cap, because the cap alone was not run in a pty.
- Deny the agent types `Plan`, `claude-code-guide` and `statusline-setup`; keep `Explore` and `web-fetch`. A denied type leaves the agent listing.
- Add `ReportFindings` and `ListAgents` to the disallowed tools.
- Drop the "do not call `ListAgents` in a loop" clause from `GXWaitSentence` itself (`harness/systemprompt.go`). That sentence is part of `GXSystemPrompt`, which only loop (queued ticket) launches receive; every other session gets only `WithGXFilesPrompt`. Keep the rest of the wait-for-the-completion-notice sentence. Update the prompt test that pins `ListAgents` in `GXLoopPrompt` (`harness/systemprompt_test.go`). No second sentence variant is added.
- In the `gx-local-tracker` skill, move the clause out of the `gx-system-prompt` block into its own sentence right after the end marker. Design sessions and chats that load the skill keep the clause (they still have `ListAgents`), and `TestTrackerEqualsGXSystemPrompt` (`skills/bundle_test.go`) still holds, because the marked block equals the shortened `GXSystemPrompt`.
- Accepted risk: implement tickets may load `writing-for-agents`, `writing-go` and `react` less often, because they chose them from the description (44 calls in 3,351 sessions).
- The loose doc `gx-failing-tests` is not a skill; a `Skill` call for it fails today and will keep failing. The verify skill links it as a doc. Nothing changes there.
- The 20% target counts verify only. The other kinds get no target; the Agent's rough estimate for them is $150 to $230 per 4 weeks. Verify's estimated saving is $43 to $57 in 4 weeks, about $38 once parts use the 5-minute cache.
- Memory and instruction files stay as they are.

### Verify skill text per role

- The skill splits into a main file, a second file and a third file. The implementer picks the names.
- Main file: what a part follows: the roles, steps 1 (part and next-round part), 2 and 4, the part cap stop and close-out. Rules every role uses are written once, here.
- Second file: the collect and lone steps (their step 1 reads, step 3 with the full check, their cap stops, steps 5 to 7). Only collect and lone tickets open it. A collect ticket still loads the part steps it does not follow.
- Third file: the verify part body format and the part limit. Only a session that writes a part body opens it, including a next-round part that adds a story.
- About 18K of 30.7K characters (58%) leave a part's launch text. Estimated saving about $22 in 4 weeks. No rule is reworded or dropped, and gx's launch code does not change (it still launches one skill name).
- The skill text tests and the skill bundle's file list move to the new file names. The verify planning guide links to the part body format file.

### Fixture flag

- A new flag on the fixture command runs the quiet web build before the fixture starts, so one background call replaces `gx brief web-build` plus the start. The implementer picks the flag name.
- The verify skill's start step shows that command, so a part does not need to open the fixture guide just to start. The fixture guide documents the flag. Estimated saving about $10 in 4 weeks.
- Deviations and helper docs: no change. Each part still reads the epic's whole `## Spec deviations` list at runtime, so a note added late still reaches it. No copies of helper docs go into part bodies.

### Next-round and cap-stop parts written by code

- gx code writes and packs next-round parts and the extra parts opened for stories a cap stop left unchecked, under the same 45K limit and with the same per-story estimates as the round-1 plan. The implementer picks the command shape, and whether the same call also opens the tickets or prints them for the Agent to open.
- The collect or lone Agent still picks the stories to re-check, and for each one names its finding and its fix ticket. Code adds each story's text and Verification entry from the spec, the record command per story and per Mock states line, the estimate, the `blocked_by` on the fix tickets and the `Round: N+1` and `Role: part` lines. Next-round parts keep every re-check: nothing is dropped to save a part.
- The Agent still opens the collect ticket of the next round as today.
- Corrected-check parts (an extra part that carries a corrected check text in place of the Verification entry) stay hand-written by the collect or lone Agent, under the part body format file, within the 45K limit.
- First-round parts keep the 45K limit. `gx tickets verify-plan` is unchanged, and so are the 25K part base and the per-check estimates. No new rule on when to set `group`.
- Saving is at most about $10 of $587 in 4 weeks.

### Code-made look helper

- The helper runs one script on a mock part and the built part, matched by `data-mock-part`, the name both already share (hand-written and saved iframe mocks). For each matched element it reads the box, the computed style (colour, background, border, outline, box-shadow, fill, stroke, transform, font family, font size and weight, padding, margin, gap, radius) and the text, and writes expected-versus-actual rows with a tolerance per property. Inside a matched part it also writes two row kinds: "child count" (the expected count of children against the actual count, outside tolerance in either direction, so an extra and a missing child both count) and "text" (the whole text of the part, expected against actual). Unhooked children are paired by structure (change made when the ship gate first failed on 6 of the 11 cases): inside a matched part the helper looks through wrapper elements with no look of their own, then pairs the visible children by tag and order, anchoring on equal tag and text, and writes a row per difference as `<path> <property>` (for example `p[5] color`), with `missing` or `extra` for a child on one page only. Rows that match are not written for children. A "child count" or "text" row outside tolerance counts like a missing element. Any property still unread is a known gap (see the Ship gate). The likely home is the existing mock screenshot command. The implementer picks the command shape.
- Tolerance: exact for text and colour, a small pixel margin for sizes and gaps. The implementer picks the numbers, tuned by the gate test.
- No pixel diff in this epic. A part a mock shows only as an image stays a by-eye read. Haiku does not drive the browser.
- A Sonnet part still drives the browser and rules. In `MOCK-CHECK`, a state with every row inside tolerance, no missing element and no "child count" or "text" row outside tolerance gets `pass` from the helper file with no image read. This changes the no-look rule for clean states only.
- A state with a row outside tolerance (a "child count" or "text" row included) or an element missing on the built page still gets the by-eye read of those parts only. The read rules each row "real defect", "fine" or "unsure". Any "real defect" or "unsure" row makes the state `fail`, handled as a finding. The state gets `pass` only when every flagged row is "fine", and each "fine" names its reason: a listed spec deviation, or a difference no person would notice.
- A state with no matching `data-mock-part` gets no `pass` from the helper (zero rows is not a match). It stays a by-eye read, and a part with no hook on the built page stays `fail` or `unchecked`, as today.
- The mock-check `pass` line accepts a citation of the helper file in place of PNGs for a state with rows. The validator still refuses a `pass` that cites neither, and refuses a helper citation whose file is missing or holds a row outside tolerance (a "child count" or "text" row included) or a missing-element row.
- No dollar saving is claimed. Look checks cost about $55 of $587 in 4 weeks, so a perfect cut saves under 10%.

### Ship gate

- An automated Go test, whose name contains `ShipGate`, must pass before the verify skill uses the helper. It skips itself unless the `-run` flag names `ShipGate` (a build tag would make `-run` match nothing, an environment guard would skip silently), so `gx check` skips it; only `gx brief go-test -run ShipGate <package>` runs it. Its measured duration is stated in the implement ticket once the test is built. It runs the helper on mock and built page pairs and checks three things: a row for each of the 11 known defects, a row for each defect class below that the 11 do not cover, and no row outside tolerance on clean pairs.
- Where the defect pairs come from: the 11 defect pairs come from the real research cases, not from pages the implementer writes. Each case's mock HTML (the mock file the research names) and a snapshot of its built state go into test data, taken at the commit and state in the table below. A snapshot is a self-contained HTML file (the serialized DOM with the stylesheets inlined). The test loads mock and snapshot in the same headless browser, so the helper's own in-browser extraction runs on both, not only the comparison. Hand-built pairs are allowed only for the clean pairs: the 17 look states of the research live only on a research branch and 5 of their 6 controls held real differences, so the epic builds its own clean pairs; the implementer picks how. The research file is `docs/research/usage-cost-watch-verify-cost-23-layout-evidence-mix-test.md` on the branch `research/usage-cost-watch-verify-cost-23-layout-evidence-mix-test` (its "Cases and how they were captured" section names the flows).
- The 11 cases (case, state, commit): d1 `hold`, `b522db0cb`; d2 `followups-empty-desktop`, `f14b3f6a5`; d3 `epic-close-duplicate-desktop`, `f14b3f6a5`; d4 `epic-close-duplicate-desktop`, `d6e07018f`; p12b `list-390`, `551785ec8`; p74 `epic-queued-desktop`, `f14b3f6a5`; p84 `followups-detail-phone`, `f14b3f6a5`; p94a17 `followups-detail-phone`, `22784fbe8`; p94a20 `sidebar-by-project-phone`, `22784fbe8`; p94a28 `epic-close-duplicate-desktop`, `fc11e5e8e`; p29 `low`, `b522db0cb`.
- Defect classes. The 52 look-gap catches of Nov 10 to Dec 7 (verify's look checks, rows with `cat=L`) fall into 12 classes, with counts by primary class: gap or spacing 2, size 3, text or icon colour 3, surface (background, border, radius, shadow, ring colour) 5, text style (weight, font family, glyph) 3, text content 2, missing element 8, extra element 6, layout (wrap, clipping, alignment) 10, position or anchor (popup, toast, scroll anchor) 7, hover-only or state-dependent 3, missing mock hooks 0 (it shows as a second problem in 1 catch). The full table is `docs/research/usage-cost-watch-verify-cost-look-catch-classes.md`. Each class needs at least one real pair in the ship gate.
- Which of the 11 cases cover which class: gap or spacing, d4; size, p12b; text or icon colour, p84, p94a17 and p94a20; text style, d3 (weight only; font family needs the real pair `gx:deliver-primitive-impl/37d`, below); text content, p74 and p94a28; missing element, p84 (the missing paragraph); extra element, d2, p74 and p29; position or anchor, d1 and p29. No case covers surface, layout (wrap, clipping, alignment), a reachable state such as a disabled control, or missing mock hooks. The implementer takes each missing pair from a fix commit: the built page before the fix (the fix commit's parent) against the mock the fix ticket names, saved as a self-contained HTML snapshot like the 11. Required pairs, by property the helper must read: SVG colour, `gx:better-triage-impl/46a13` (the ring colour is an SVG `stroke`); surface, `gx:better-diff-impl/30a` (card background and radius, and the caret rotation, read as `transform`; this card has no border); font family, `gx:deliver-primitive-impl/37d` (a monospace `<code>`); border, pinned by the required disabled pair `gx:model-switch-impl/35f4`. Other fix tickets that fit: layout, `gx:better-diff-impl/30f1` (chip alignment) or `gx:epic-diff-impl/52d` (tabs and controls wrap); disabled state, `gx:model-switch-impl/35f4` (required; disabled button fill, border and text colour); missing hooks, `gx:optimize-triage-impl/94a3` (the page lacks `show-more` and six `judge-*` hooks, so the state must get no helper `pass`, with no row counted as a match).
- Known gaps, which the by-eye check keeps covering and the gate does not claim: look that shows only on hover or keyboard focus (a row "..." button hidden until hover, a focus ring and drop shadow on an open menu, an inset focus ring), because the helper reads the state a flow reaches; text clipped by overflow with an ellipsis, because the text is unchanged; a broken or wrong picture, because the helper reads no image content; a terminal (TUI) mock, because the helper reads web pages only. The verify skill's text keeps the by-eye read for these. Box-shadow is read but not gated: the only shadow catch, `gx:follow-ups/1063`, shows on focus and is a known gap above, and an extra read can only add rows, never turn a `fail` into a `pass`. Any property the helper does not read stays a known gap too.
- The 11 known defects (from the layout evidence mix test): a popup at x 215 where the mock has 8 (twice, two states); an extra filter row on the empty page; bold reason labels (weight 600, mock 500); a card-to-list gap of 12 px where the mock has 4 px; a row 94 px high where the mock has 90; an extra heading plus the text "after 1, 2 and 3" for "after 01, 02 and 03"; a back link in green where the mock is muted plus a missing paragraph; hint text dimmer than the mock; an icon colour (180,188,200) where the mock has (107,117,132); a picker label "follow-ups-archived/1048" where the mock says "follow-up 1048". Three of these (dim hint text, icon colour, picker label) were missed by every setup in the research, because the old evidence had no colour or text line.
- If the gate fails, the helper does not enter the verify skill and the look-check cut is not shipped. The rest ships unchanged, and the 20% target may be missed. The implement ticket records it as a spec deviation.

### After-ship watch

- A weekly gx Schedule in project `gx` (Monday 09:00). The epic's last implement ticket runs the same `gx schedules create` that the fixture test runs, but against the Person's gx server, and records the Schedule's name in the ticket. The implementer picks the Schedule's tier and name.
- The count script `count-verify-catches` (stdlib Python, read-only, flags for a date range, per-epic Markdown and an after-verify bug list) and the data file it reads beside it move from the research branch into the repo. Fix, inline and follow-up counts need no hand classification.
- Each run finds the merge date of this epic (the implementer picks how) and stops if the epic is not merged or 14 days have not passed. Otherwise it counts the 14 days before and the 14 days after the merge, sends the numbers with `gx notify`, and deletes its own Schedule (a Schedule has no one-time form).
- A drop of 25% or more in fix tickets per epic opened by verify raises a warning, and a warning files a bug follow-up with the numbers (the gx follow-up skill). Nothing is reverted. The 2-week count only shows a real change of about 50%; a drop under about 25% is noise.
- The same run reports the average cost per verify ticket (from `actual_cost`) in both windows against the 20% target, and lists bugs filed after an epic's verify finished; the Agent reads that list because it holds false matches.
- The "before" side is counted fresh from the 14 days before the merge, because the startup context shrank on Nov 29 and fix tickets per epic drifted from 3.4 to about 2.

### Cuts not made

- No cut aimed only at fix rounds: rounds 2 and later ($139.50, 23.7%) follow from failures found, the shared cuts already shrink them, and skipping a re-check would let a bad fix through.
- Verify parts stay on Sonnet. Haiku alone found 3 of 11 failures; the Haiku flags and Sonnet judges mix is deferred.

## Testing Decisions

- A good test checks external behaviour: the launch the scheduler builds for a ticket, the text a skill loads, the output of a command, the verdict a validator accepts. It does not check internals.
- Seam 1, the launch spec the scheduler builds for a ticket (arguments and environment): covers cache lifetime by ticket body, the listing settings, the denied agent types and tools, the `hooks.PreToolUse` Bash entry next to the listing keys for both runner kinds, the loop prompt (`GXLoopPrompt`) without the `ListAgents` clause, and unchanged launches for Design, Judges and the Person's chats. Reason: one place builds the launch for every kind, and an existing launch test rig reads it.
- Seam 2, the skill text tests: cover the split (a part's file holds the part steps and no collect step; every pinned rule survives in some file), the bundle list, the links and the fixture flag line. Reason: the skill tests already pin sentences.
- Seam 3, the new next-round command, run against a temporary tracker store: covers packing under 45K, blockers, per-story finding and fix ticket, and record commands. Reason: its output is the part body, so output is the seam. A property test over random story sets checks that no story is dropped and no part is over the limit.
- Seam 4, the look helper's ship-gate test: the one seam for the helper, plus the validator's own tests for the citation rule. Its inputs are the 11 real research cases (mock HTML and self-contained HTML snapshot of the built state, loaded in the same headless browser as the mock), one real pair per defect class the 11 do not cover (from fix commits, including the required `46a13`, `30a`, `37d` and `35f4` pairs), and hand-built clean pairs. The test sits behind a build tag or an environment guard, so `gx check` skips it. Reason: the gate decides whether the helper ships.
- Seam 5, a fixture flag test: the fixture started with the new flag serves a built UI and prints its JSON line.
- Seam 6, the schedule prompt and the count script: the script's output on a seeded tracker store, and a Schedule created on a fixture server. The 2-week result itself has no test. The Schedule on the Person's server is made by the epic's last implement ticket and read back in Verification.
- Prior art: the launch tests beside the scheduler, the skill text tests, the verify-plan tests, the mock-check validator tests, the fixture argument tests, and the research probes that measured each launch setting.

## Verification

Cache lifetime (stories 1 to 5)
- Flow-catalog flows: none; no web change.
- Run the Go launch tests: find the test files with `rg -l 'AgentArgs|loopSpec' --glob '*_test.go' .`, then run their packages with `gx brief go-test <package>`. Expect exit 0. They must show that a ticket whose body has the line `Role: part` gets the 5-minute cache setting for the session and for its subagents, and that a verify ticket with no `Role:` line, a `Role: collect` ticket, an implement ticket and a Judge keep their previous setting.
- New tests to write (implementation tickets): the launch tests above, if no test covers a part, a collect, a lone and a next-round part. After ship, read the real cost with the after-ship watch; no check here waits for it.

Startup context (stories 6 to 12)
- Flow-catalog flows: none.
- Run the Go launch tests found with `rg -l 'AgentArgs' --glob '*_test.go' .` (conflict resolution builds its launch through a second `AgentArgs` caller in `ralphloop/conflict.go`; include its tests) with `gx brief go-test <package>`. Expect exit 0. They must show, for implement, code review, merge, evolve, verify, investigate and conflict resolution tickets, the names-only listing settings (1-character cap and small budget fraction), the three denied agent types, the two disallowed tools, and no such setting for a Design or Judge launch.
- The same launch tests must show that `Explore` and `web-fetch` are absent from the denied agent types and from the disallowed tools of every queued kind above, so tickets that use them keep working (story 9).
- The same launch tests must show, for a chat session of the Person, no listing settings, no denied agent type and no new disallowed tool, so the launch is as before (story 12).
- The same launch tests must show that the merged launch settings of a queued ticket hold the `hooks.PreToolUse` Bash entry next to the two listing keys, for the Claude `-p` runner kind and for the pty runner kind.
- Story 7 (every skill stays callable by name) rests on the research probe of ticket `gx:usage-cost-watch-verify-cost/13`, which loaded skills by name with both listing settings in `-p` and in a pty launch; no test of this epic repeats it.
- Run the loop prompt test: `rg -l 'GXWaitSentence' --glob '*_test.go' .` then `gx brief go-test <package>`. Expect exit 0, no mention of `ListAgents` in `GXLoopPrompt` (the prompt a queued launch builds), and the `ListAgents` clause still present in the `gx-local-tracker` skill file, in its own sentence after the `gx-system-prompt:end` marker (Design sessions and chats that load the skill keep it). `TestTrackerEqualsGXSystemPrompt` stays green.
- New tests to write: launch tests per kind, if missing, and the chat-launch and hook-entry tests above.

Skill split (stories 13 to 17)
- Flow-catalog flows: none.
- Run the skill tests: `gx brief go-test` on the packages found with `rg -l 'gx-verify-epic' --glob '*_test.go' .`. Expect exit 0.
- CLI check: the main verify skill file holds the roles, steps 1, 2 and 4 and the part cap stop and close-out, and does not hold step 5 to 7; the second file holds the collect and lone steps; the third holds the part body format and the part limit. Check with `rg -n '^## ' <each file>`.
- CLI check: the verify planning guide links to the third file (open the guide of the gx-to-tickets skill that plans verify tickets and look for the link).
- New tests to write: a test that a part's main file holds no collect step, and that every sentence the old text tests pinned still exists in one of the three files.

Fixture start (stories 18, 19)
- Flow-catalog flows: `epics.e2e.ts` flow 6, "Queue an epic, and outside changes show up" (`webui/e2e/CATALOG.md`; it runs on the `ready` scenario and opens the signed-in Epics page with a "Ready to queue" section holding `ready-epic`). Run it with `gx brief -C webui playwright epics.e2e.ts 6`; it starts its own fixture, so it shows the page the flag must also give.
- CLI check: `go run ./testutil/gxfixture --help` lists the new flag. Start `ready` with the flag as a background call (`run_in_background`), wait for its one JSON line, open `web_url` and expect the same signed-in Epics page as flow 6 (a "Ready to queue" section with `ready-epic`), not "This build has no web UI". Stop it with `go run ./testutil/gxfixture stop <pid>`. The call must print one JSON line and a short build output, not a full build log.
- CLI check: the verify skill's start step names the flag (`rg -n 'gxfixture' <main verify skill file>`).
- New tests to write: a fixture argument test for the flag.

Next-round and cap-stop parts by code (stories 20 to 25)
- Flow-catalog flows: none; no web change.
- CLI check: on a temporary tracker store with an epic holding a spec, fix tickets and a collect ticket, run the new command with 3 stories (a finding and fix ticket each). Expect part tickets with `Round: N+1`, `Role: part`, each story's text and Verification entry, a record command per story and per Mock states line, `blocked_by` set to the fix tickets, an estimate at or under 45000, exit 0. Run it again with enough stories to need two parts: expect two parts, each at or under 45000, and every story in exactly one part.
- CLI check: run it for stories a cap stop left unchecked: same output shape, no finding or fix ticket lines.
- CLI check: `gx tickets verify-plan <epic> --table` output is unchanged for round 1.
- Skill text check: the second verify file tells a collect or lone Agent to use the command for next-round and cap-stop parts, and to hand-write corrected-check parts under the part body format file (`rg -n 'corrected' <second verify file>`).
- New tests to write: the command's tests described under Testing Decisions, including the property test.

Look helper (stories 26 to 35)
- Flow-catalog flows: none in the catalog; the helper is checked by the tests below.
- Run the ship-gate test: find it with `rg -l 'ShipGate' --glob '*_test.go' .`, then `gx brief go-test -run ShipGate <package>`. Expect exit 0. The test sits behind a build tag or an environment guard, so `gx check` skips it and only this command runs it (the tag or variable is named in the test file; it needs a headless browser). Its measured duration is stated in the implement ticket once built.
- Ship-gate inputs (the test's own assertions, listed so the entry stands alone): each of the 11 defect pairs is the real research case (the case's mock HTML and a self-contained HTML snapshot of its built state, with stylesheets inlined, in test data; both load in the same headless browser, so the helper's own extraction runs), not a hand-built page; the required real pairs are `gx:better-triage-impl/46a13` (SVG stroke colour), `gx:better-diff-impl/30a` (background, radius, caret rotation), `gx:deliver-primitive-impl/37d` (font family) and `gx:model-switch-impl/35f4` (disabled button border, fill and text colour); box-shadow is read but not gated; each of the defect classes that the 11 do not cover (surface, layout, a reachable state such as a disabled control, missing mock hooks) has at least one real pair taken from a fix commit (the page before the fix against the mock) and gets a row (for missing hooks, no helper `pass` for the state); the extra-element cases (an extra heading, an extra "Forecast needs 3 days of data" row) each give a "child count" row outside tolerance, and the missing paragraph of p84 gives one too (fewer children than expected); the extra filter row of d2 gives a missing-element row for `page` (the built page at that commit has no `page` hook); a class pair whose built page lacks the one hook the helper needs gets only that hook injected into the snapshot, recorded in the case file, and no other edit; hand-built pairs appear only among the clean pairs, which give no row outside tolerance.
- Run the validator tests: `gx brief go-test` on the package found with `rg -l 'mockcheck' --glob '*_test.go' .`. Expect exit 0, including: a `pass` that cites the helper file with every row inside tolerance is accepted; a `pass` citing neither PNGs nor a helper file is refused; a helper citation whose file is missing or holds an out-of-tolerance row (a "child count" or "text" row included) or a missing-element row is refused; a state with no matched part gets no helper `pass`.
- CLI check: run the helper on a mock and a built page that differ in one text, one colour, one gap and one child (the built part has one child more than the mock part). Expect one row outside tolerance for each of the text, colour and gap, with expected and actual values, one "child count" row outside tolerance showing the expected and actual counts, and exit 0 for the helper itself. Run it again with a built part that has one child fewer: expect a "child count" row outside tolerance.
- CLI check, known gaps: `rg -n 'hover|focus|clipped|picture|TUI' skills/gx-ui-check/MOCK-CHECK.md` matches a by-eye rule for each of the four gaps. The text keeps the by-eye read for look that shows only on hover or keyboard focus, text clipped by overflow, a broken or wrong picture, and a terminal (TUI) mock. The helper's ship-gate claims none of these.
- Skill text check: if the gate passed, the verify skill's mock-check text tells a part to use the helper, to read images only for parts with rows outside tolerance (a "child count" or "text" row included) or missing elements, to rule each row "real defect", "fine" or "unsure", to record `fail` for any "real defect" or "unsure" row, and to name the reason of each "fine". If the gate failed, the verify skill does not mention the helper and the implement ticket records a spec deviation.
- New tests to write: the ship-gate test (the 11 real cases, a real pair for each class they do not cover, clean pairs) and the validator tests.

After-ship watch (stories 36 to 40)
- Flow-catalog flows: none; no web change.
- CLI check: run the count script from the repo, read-only, with a date range and `--md`: `python3 -I <the script> --from 2026-11-10 --to 2026-12-07 --md`. Expect exit 0 and a per-epic table. Run it with `--escapes`: expect exit 0 and a list.
- Go test check (the `ready` fixture's project is `demo`, so the `gx` project is seeded by the test): run the schedule test the epic adds in `cmd/schedules` with `gx brief go-test`. It starts a fixture server seeded with project `gx`, runs the same `gx schedules create` the build runs, then `gx schedules list` and `gx schedules show <name>`: expect project `gx`, `mon`, 09:00, and a prompt that names the epic, the 14-day rule, `gx notify`, the 25% warning with a bug follow-up, the cost comparison with the 20% target, and a self-delete. Then `gx schedules delete <name>` exits 0. Stop the fixture.
- CLI check, real Schedule: after the epic's last implement ticket, run `gx schedules show <name>` against the Person's gx server (not a fixture), with `<name>` the name that ticket recorded. Expect exit 0, project `gx`, Monday, 09:00, and the same prompt as on the fixture. A missing Schedule or a missing recorded name fails this check.
- Spec check: no ticket of the epic waits for the 2-week result (`gx tickets show <epic> --brief` lists no ticket that waits on a date).
- New tests to write: a test of the count script on a seeded store; none for the 2-week result.

Cost target (stories 41, 42)
- Flow-catalog flows: none.
- Go test check: the same schedule test (fixture server seeded with project `gx`) runs the same `gx schedules create` the build runs, then `gx schedules show <name>`. Expect exit 0 and a prompt that reports the average cost per verify ticket from `actual_cost` in both windows against the 20% target, and says a miss does not fail anything. Then `gx schedules delete <name>` exits 0 and the fixture stops. The 20% result is read after ship; this entry has no pass-or-fail on it, and a miss does not fail the epic.

## Out of Scope

- Cutting the cost of `gx-verify`, the changed-file checks an implement ticket runs (deferred to unplaced, see the Initiative).
- Counting a web flow shared by two stories once in the verify plan (deferred to unplaced).
- Moving verify parts to Haiku flags and Sonnet judges (deferred to unplaced).
- A cut aimed only at fix rounds, bigger first-round parts, deviations or helper docs copied into part bodies, a cheaper model tier, pixel diff, Haiku driving the browser.
- Cutting the memory and instruction files from the startup context.
- A 2-week check inside the epic's own verification.

## Further Notes

- Measure in dollars from the Claude transcripts, deduplicated by message id and request id and priced with the repo's pricing table, keeping the four token types. Dec 4 has no transcripts.
- Verify spend Nov 10 to Dec 7: $587.49 (planned parts 63%, next-round parts 18%, collects 16%, lone 0.5%). Cost per verify ticket by week: $0.51, $0.45, $0.65, $0.58. The number is noisy.
- The six cuts that remove no check add up to about 27% before overlap; 20% to 25% is realistic and rests on the 5-minute cache for parts.
- The research files are on branches named `research/usage-cost-watch-verify-cost-*` and `research/usage-cost-watch-verify-catches`. The look catch classes are in `docs/research/usage-cost-watch-verify-cost-look-catch-classes.md` (this branch).
