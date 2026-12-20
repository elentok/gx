# Why unified-composer tickets finished with unchecked or failed mock states

Research for map ticket `gx:mock-check-gate/01`. Scope: implement tickets of `gx:unified-composer-impl-1` to `-5` that have a `## Mock check` section, plus their fork children (including four children that have no such section). Source of every claim: the ticket files under `$(gx tickets root)/unified-composer-impl-N/issues/` (frontmatter, `## Mock check`, `## Spec deviations`, `## Iteration summaries`) and the Slice collect tickets. Data read 2026-12-20.

## Summary

- 43 implement tickets read: 29 owner tickets with a `## Mock check` section (impl-1 has none; impl-5 has one, 03, still open and not run), 10 fork children with a section and 4 fork children without one (`3/07a`, `3/07a1`, `4/02a`, `4/02a1`).
- 45 state rows on the owner tickets: 20 moved to a fork child, 12 `unchecked`, 8 `fail` with differences left, 3 `fail` fixed but never re-shot, 2 `pass`, 0 not mentioned (2 prose-only states in `3/24m14` are not mentioned, see below).
- 11 fork chains (14 children). Every chain ended on a link that ran the check. None ended with all parts `pass`: 8 ended with a `fail` kept, 3 ended with a fix that was not re-shot.
- The Slice collect tickets accepted unchecked and failed mock lines and the Slices went on (impl-2 merged with 4 of 6 mock lines `unchecked`; impl-3 merged with 9 `fail` and 1 `unchecked` of 12 in the last collect table).
- 39 of 43 tickets ended above `expected_context_window`; 16 of 43 ended above 90K. A dedicated mock-check child costs about 20K to 34K net tokens on top of a fixed 30.8K prefix.

## Method and definitions

- A state row is one (ticket, state) pair from the ticket's `## Mock check` text (a `States:` line or one `- <mock file>, <state>, <width>, parts: ...` line per state). A state's result is the worst of its parts; part results are in the cause column.
- Owner ticket: the ticket that first lists the state. Fork child: a ticket with `parent:` set to a ticket of the same Slice that was created by a mid-flight fork. Fix tickets that a verify collect created (`3/24m*`, `4/37b`, `4/37c`, `4/37d`, `2/18a`) count as owners, but `3/24m14` (parent `24m3`) and `3/24m27` (parent `24m18`) are fork children of those.
- `actual_context_window` includes a fixed `prefix_tokens` of about 30.8K (30770 to 30901 on every ticket here). "Net" below is actual minus prefix.
- Result words: `pass`; `fail` fixed (fixed after a failing run, not re-shot, so unconfirmed); `fail` left (differences kept in `## Spec deviations`); `unchecked`; moved to child.

## Counts per cause (owner rows, 45)

| What happened | Cause | Rows | Tickets |
| --- | --- | --- | --- |
| moved to a fork child | out of budget (the parent says "context budget", "budget" or "Context passed 90K") | 15 | 3/07, 3/08 (2), 3/09, 3/24b (2), 3/24m3 (3), 4/02, 4/03, 4/04, 4/37b (3) |
| moved to a fork child | split by decision, not budget (59.9K, below 90K, "the Person agreed") | 4 | 3/24m18 (4) |
| moved to a fork child | fork exists, parent gives no reason ("Mock check not run") | 1 | 4/15 |
| unchecked | state not reachable (no caller or fixture can show it) | 6 | 2/05, 2/18a viewer-read-only, 3/03 composer-design-idle, 3/04, 4/37c (2) |
| unchecked | skipped for time or budget, no fork | 3 | 2/06 (2), 4/11 |
| unchecked | skipped, no reason given | 2 | 3/05, 4/12 |
| unchecked | tool or mock mismatch (selector absent in the mock) | 1 | 4/37d queued-strip |
| `fail` left | Agent judged the difference acceptable (fixture data, "spec wins", other ticket's scope, shared component, "cosmetic") | 7 | 3/24m2, 3/24m4, 3/24m17, 4/10, 4/14, 4/37c (2) |
| `fail` left | parts built by a later ticket | 1 | 2/02 |
| `fail` fixed, not re-shot | Agent did not re-run after the fix | 3 | 2/18a composer-last-removed, 3/03 safe-area, 4/37d held-queue-not-ready |
| `pass` | none | 2 | 3/24m15, 4/09 |
| not mentioned | none | 0 | see "Not mentioned" |

Counts per cause for what ended without a result at all (unchecked, 12): not reachable 6, skipped 5 (time or budget 3, no reason 2), tool or mock mismatch 1. "Tool failure" as a cause is rare: only 4/37d (selector absent), and 4/15a's first attempt ("First attempt was unchecked because the keyboard could not be triggered; fixed by reusing the phone e2e override").

The "Agent judged cosmetic" cause appears with that exact word once (4/02a1: "Not fixed (the pill comes from the shared secondary Button); cosmetic."). The other judgements use other words: "fixture data", "the ticket text wins", "subtle", "kept the shared Button style", "kept on purpose".

## Owner tickets, state by state

Quotes are verbatim from the ticket named in the first column. `Dev` is `## Spec deviations`; `Sum` is the agent's iteration summary.

### impl-2

| Ticket, state | Result | Cause | Source line |
| --- | --- | --- | --- |
| 2/02 viewer-fit-long | `fail` left | parts built by later tickets | Dev: "Mock check viewer-fit-long 370px (viewer): fail on purpose for the parts this ticket does not build: top bar (title, Fit pill, delete), hint line, filmstrip with add tile and the side next arrow belong to later tickets". Sum (first run): "Mock check not run; lint wanted useCallback" and "Left: Mock check viewer-fit-long unchecked". The ticket ran twice; the Dev line was written in the second run. |
| 2/05 viewer-failed | `unchecked` | not reachable | Dev: "Mock check `viewer-failed` is unchecked: DraftImages still passes ready images only (failed/uploading ones have no id or URL to show), so no caller reaches the banners." Sum: "Mock check not run: no caller can show a failed or uploading image yet" |
| 2/06 composer-images | `unchecked` | skipped for time | Dev: "Mock check not run (composer-states fixture/mock check skipped for time): composer-images and composer-images-failed states are unchecked" |
| 2/06 composer-images-failed | `unchecked` | skipped for time | same line |
| 2/18a composer-last-removed | `fail` fixed, not re-shot | no re-run | Dev: "first run found the toast text invisible (`color="bg"` is no token) and the toast too low. Fixed (...); not re-shot after the fix." |
| 2/18a viewer-read-only | `unchecked` | not reachable | Dev: "Mock check `viewer-read-only` 370: unchecked. The composer-states fixture has no queued message, so no read-only viewer can open." |

No fork child exists for any impl-2 state. impl-2/04 ("no mock check run (the ticket has none)") and 2/01 have no section.

### impl-3

| Ticket, state | Result | Cause | Source line |
| --- | --- | --- | --- |
| 3/03 composer-design-idle | `unchecked` | not reachable | Dev: "Mock check composer-design-idle (370px): unchecked. The composer-states fixture has no Design in the idle "Add a note" state with the Sonnet/128K header, so there is nothing to shoot on the built side." |
| 3/03 safe-area | `fail` fixed, not re-shot | no re-run | Dev: "the first run measured a 28px side inset ... Fixed afterwards: ... not re-shot after the fix." |
| 3/04 composer-design-note | `unchecked` | not reachable | Dev: "Mock check composer-design-note (370px): unchecked. The composer-states fixture has no Design page in the note state with Send enabled, so the built side showed the idle state." It also lists differences it saw and "not changed here". |
| 3/05 long-model-320 | `unchecked` | skipped, no reason | Dev: "Mock check long-model-320: unchecked. The composer-states fixture was not driven in this session; jsdom asserts the styles only." (60.8K, below 90K) |
| 3/07 composer-chat-no-menu | moved to 07a | budget | Dev: "Flows and the mock check moved to child gx:unified-composer-impl-3/07a (context budget)." |
| 3/08 idle-design-condensed, idle-design-continue | moved to 08a | budget | Dev: "Flows (Playwright) and the mock check moved to child gx:unified-composer-impl-3/08a (context budget)." |
| 3/09 expanded-editor | moved to 09a | budget | Dev: "Flows ... and the mock check (expanded-editor at 370px) were not run in this iteration (context budget); forked to a follow-up child." (64.4K, expected 50K) |
| 3/24b composer-design-idle, composer-chat-no-menu | moved to 24b1 | budget | Dev: "Seam 4 (Playwright flows) and the mock check were not run here: forked to gx:unified-composer-impl-3/24b1 (context budget)." |
| 3/24m2 long-model-320 | `fail` left | spec wins over mock | Dev: "Mock state long-model-320: `fail` kept on purpose. The mock shows "Claude S…" because it keeps the harness word; the spec wants the family only" |
| 3/24m3 idle-design-condensed, idle-design-continue, desktop-working | moved to 24m14 | budget | Dev: "Mock check (...): unchecked, not run in this session." and "Not built: bare paperclip, blue Continue ... Reason: budget; they need a follow-up." Sum: "forked to 24m14" |
| 3/24m4 expanded-editor | `fail` left | Agent judged subtle, ticket text wins | Dev: "Mock check expanded-editor 370px, composer: fail, kept. ... Reason: the ticket asks for a full-height dialog, so the caption and frame are not built; the rest is subtle." and "session-header: fail, kept. ... The ticket text wins." |
| 3/24m15 composer-design-cost-orange | `pass` | none | Dev: "Mock check composer-design-cost-orange (370px, cost-level): pass. The fixture session was not confirmed to be the one named "cost orange"" |
| 3/24m17 expanded-editor | `fail` fixed in part, not re-run | no re-run, shared component | Dev: "Mock check (expanded-editor at 370px) was run once before the final band/inset edits: composer fail, session-header fail. Not rerun after the edits. ... FooterLine is shared with the idle composer, so these are left for a follow-up." |
| 3/24m18 idle-design-continue, desktop-working, usage-missing-320, long-model-320 | moved to 24m27 | split by decision | Dev: "Scope split (the Person agreed): only the Design expand icon and the Continue width were built here. ... No mock state was checked here." (59.9K, expected 45K) |

3/24m14 (a fork child) also lists "Also compare by eye `composer-design-note` and `composer-design-idle`" in its `## Mock check` section; its Spec deviations and summary never mention those two states. They are the only listed states with no result line anywhere.

### impl-4

| Ticket, state | Result | Cause | Source line |
| --- | --- | --- | --- |
| 4/02 card-failed | moved to 02a, then 02a1 | budget | Dev: "Mock check (card-failed) and the e2e flows (task-list.e2e.ts) were not run or updated here: moved to 02a." Sum: "Mock check and e2e flow updates did not fit the budget; forked to 02a." Also "Overrun: Reading WorkingCard and fixing 13 neighbour tests ... cost the tokens." (117K, expected 49K) |
| 4/03 card-failed-open | moved to 03a | budget | Dev: "Mock check (card-failed-open, card-subagents-done-popover) not run here: moved to 03a (context budget)." |
| 4/04 card-waiting-idle-design | moved to 04a | budget | Dev: "Mock check (card-waiting, card-waiting-idle, card-waiting-idle-design) not run here: moved to 04a (context budget)." (85.8K) |
| 4/09 held-queue | `pass` | none | Dev: "Mock check: held-queue pass, held-queue-not-ready pass. The 36px thumbnail was not seen" |
| 4/10 idle-design-countdown | `fail` left | shared Button style kept | Dev: "Mock check, idle-design-countdown 370px, countdown-strip: fail (kept). ... Remaining: the Cancel label, outline and fill use the shared secondary Button look ... Kept the shared Button style." Parts composer and session-header: "not built by this ticket ... Not rechecked: unchecked." Sum says only "Mock check not run" (the summary and Dev disagree). |
| 4/11 delivery-uncertain | `unchecked` | skipped, "to save budget" | Dev: "Mock check (delivery-uncertain 370px, parts composer, session-header): unchecked. Not run, to save budget; the ticket changed no styling of these parts." (79.6K, below 90K) |
| 4/12 send-refused | `unchecked` | skipped, no reason | Dev: "Mock check (send-refused 370px, parts composer, session-header): unchecked, not run." (66.7K) |
| 4/14 design-round | `fail` left | other ticket's scope, fixture data | Dev: "Mock check `design-round` 370px: `composer` and `session-header` differ from the mock and were kept. ... `queued-strip` and `working-card`: unchecked, no `data-mock-part` hook on the built page (not built by this ticket)." |
| 4/15 keyboard-open | moved to 15a | fork exists, no reason in parent | Dev: "Mock check (`keyboard-open`, 370px) not run: unchecked in this session; the look was built from the ticket's styling facts only." 15a was created 14:34:42Z, 12 s before 15 finished (14:34:54Z). |
| 4/37b blocked-notice, delivery-uncertain, session-failed | moved to 37b1, then 37b2 | budget | Sum: "Context passed 90K before the banner work; forked it." Dev: "forked to gx:unified-composer-impl-4/37b1, which also takes the Mock check" |
| 4/37c working-queued, idle-design-countdown | `fail` left | Agent judged fixture data | Dev: "working-queued fail, idle-design-countdown fail (both differ only in fixture data: model, context ring, cost; plus minor note-text size/hairline ...)" |
| 4/37c send-refused, image-upload-failed | `unchecked` | not reachable | Dev: "send-refused and image-upload-failed unchecked: the fixture cannot render those client-side states." |
| 4/37d queued-read-only | part `image-badge` `pass`, `queued-strip` `unchecked` | tool or mock mismatch | Dev: "`queued-strip` is not a part name in 03-image-review.html (the mock calls it `queued-message`): unchecked by selector, matched by eye." |
| 4/37d held-queue-not-ready | `fail` fixed, not re-shot | no re-run | Dev: "`held-queue-not-ready` failed on notice font size; fixed to 16px afterwards and not re-shot." |

### impl-5

`5/03` (model-switcher popover, state `model-switcher` 370px) is the only impl-5 ticket with a `## Mock check`. It is `open`; nothing was run. impl-5 has no `actual_context_window` yet. This is where a gate would first apply to new work.

## Fork chains (11 chains, 14 children)

Each row is one chain. Links count the owner as link 1. Budget is `actual / expected` of that link.

| Chain | Links | Link budgets | Progress per link | Ended |
| --- | --- | --- | --- | --- |
| 3/07 -> 07a -> 07a1 | 3 | 106K/54K, 108K/70K, 71K/70K | 07a ran the flows and the check: "composer `fail`, session-header `fail`, expand-button `unchecked` ... Moved to child 07a1 (context budget)". 07a1 added the missing hook, re-ran: "all `fail`, differences kept and filed as gx:follow-ups/1991" | `fail` kept (follow-up 1991). Later fixed by 24b and 24b1; r2 collect `pass`. |
| 3/08 -> 08a | 2 | 99K/56K, 90K/70K | 08a ran: "`idle-design-condensed` and `idle-design-continue` ... part `composer`: fail, kept" and "part `session-header`, both states: fail, kept ... it needs its own ticket." | `fail` kept |
| 3/09 -> 09a | 2 | 64K/50K, 84K/60K | 09a ran twice, fixed some: "last run `fail`, kept on purpose or out of scope" | `fail` kept |
| 3/24b -> 24b1 | 2 | 113K/80K, 89K/90K | 24b1 ran in a subagent: "Kept differences:" menu icon, Send colour, card height, header data; `composer-design-idle expand-button: unchecked` | `fail` kept (r2 collect: chat-no-menu `pass`, design-idle `fail`) |
| 3/24m3 -> 24m14 | 2 | 80K/50K, 109K/70K | 24m14: "the first run recorded every state `fail`. I then fixed ... These fixes were not re-shot; the states stay unconfirmed." | fixed, not re-shot (no further fork; later verify rounds re-found `fail`) |
| 3/24m18 -> 24m27 | 2 | 60K/45K, 65K/70K | 24m27: "all five states reported `fail` ... fixed and not re-shot. States stay unverified after the fix." Two states kept as fixture-session mismatch. | fixed, not re-shot |
| 4/02 -> 02a -> 02a1 | 3 | 117K/49K, 101K/70K, 51K/70K | 02a: flows only; "The mock check ... was not run here. The session reached its context budget, so it moved to the child ticket 02a1". 02a1 ran: "Both parts fail the mock check; several differences left" | `fail` kept (details below) |
| 4/03 -> 03a | 2 | 109K/52K, 55K/45K | 03a ran; fixed popover radius, padding, shadow, arrow. "card-failed-open and the popover state still fail on row height, row styling and arrow position" | `fail` kept; Slice collect: "accepted: kept on purpose in 03a, fixture limit" |
| 4/04 -> 04a | 2 | 86K/50K, 77K/50K | 04a: `waiting-question` pass after fixing the Answer button; "`working-card`, `composer`, `session-header` ... left as fail"; `design-round` and `card-waiting` unchecked | `fail` kept, 2 unchecked |
| 4/15 -> 15a | 2 | 102K/52K, 51K/45K | 15a: "queued-strip: pass", "working-card: pass", "session-header: pass", "composer: fail, kept on purpose" | 3 parts `pass`, 1 `fail` kept: the only chain that closed most parts |
| 4/37b -> 37b1 -> 37b2 | 3 | 106K/60K, 111K/90K, 56K/90K | 37b1 built the Restore/Restart and locked composer, then "Mock check not run here (budget); forked to 37b2". 37b2: "all `fail` before fixes. Fixed: banner title ... buttons ... No post-fix re-shot." | fixed, not re-shot; "Not fixed: composer 12px inset ..., session header row without context and cost" |

Results:

- Chains that ran the check in the last link: 11 of 11.
- Chains with all parts `pass`: 0. Chains ended with a `fail` kept: 8. Chains ended with a fix not re-shot: 3.
- 3-link chains: 3 (07, 02, 37b). In each, the middle link spent 100K+ (107.9K, 101.5K, 110.5K) and handed the check on again. The middle links did real other work (flows on 07a and 02a, the build on 37b1), so "made progress" cannot be judged on mock results alone: 02a and 37b1 recorded no mock result at all.
- The last links finished with room to spare: 02a1 50.5K, 37b2 56.3K, 15a 51.4K, 03a 55.5K, all well under the 90K fork trigger, and `02a1` still left differences ("Not fixed").
- 4 of the 14 children have no `## Mock check` section: 3/07a, 3/07a1, 4/02a, 4/02a1. A gate that reads the section would not see the states that those links carry. Their states live only in the parent's text and their own `## Spec deviations`.

### 4/02a1 in detail (the brief's example)

Frontmatter: `expected_context_window: 70000`, actual 50518 (net 19.7K). `## Spec deviations`, mock check `card-failed` at 370px:

- Part `working-card`: "fail (fixed: radius 12px -> 14px)". Kept differences:
  1. Stop pill height: "mock `.sbtn` is 32px, built is 36px. Ticket 02's decision says 36px wins; kept 36px."
  2. Stop pill fill: "built is filled ..., mock is transparent with a 1px line border. Not fixed (the pill comes from the shared secondary Button); cosmetic."
  3. Chevron: "built is a 17px right-pointing icon ...; mock is a 20px down-pointing icon with no border and 12px radius. Not fixed (tests and e2e flows rely on the current chevron)."
  4. Label type: "built is the Saira 14px label; mock is monospace 13px weight 500. Time text is 13px vs mock 14px. Not fixed."
  5. Card width: "346px vs mock 344px: frame layout, not the card."
- Part `composer`: "fail ... the built box (346x250) is not comparable with the mock's composer (344x165). ... Not fixed."
- So the "4 differences Not fixed" are: pill fill, chevron, label type, and the composer part boundary (the summary: "Left: Pill fill, chevron icon, label type, composer hook boundary"). Two more were kept on purpose (pill height, width).
- Cause: Agent judgement (one "cosmetic"), not budget: 02a1 used 72% of its estimate and 56% of the 90K trigger.

## Slice verify behaviour

The collect tickets carry "Mock <state> <width>" rows. They accepted unchecked and failed rows:

| Slice | Last collect | Mock rows | `pass` | `fail` | `unchecked` | What the collect wrote |
| --- | --- | --- | --- | --- | --- | --- |
| impl-2 | `18d` (r2) | 6 | 2 | 0 | 4 | "accepted as unchecked, known deviation from 05 (see follow-up gx:follow-ups/1978)"; "accepted as unchecked: the fixture cannot open a composer draft viewer on a tall image; not rerun". `composer-images-failed` (2/06) has no row at all. |
| impl-3 | `24m26` (r4) | 12 | 2 | 9 | 1 | `safe-area` "unchecked ... not rechecked"; `idle-design-condensed` "not rechecked since round 1"; the Slice then went to code review and merge (`26`, done). |
| impl-4 | `37` / `37r` | 21 | 1 | 17 | 3 | "fixture limit, accepted as unchecked" (card-step, card-waiting); "not reproducible; left to the Person" (approval-sheet). `37r` is still `claimed`. |

So the verify layer also lets an unchecked or failed state through, with an explicit "accepted" note. The 18d rows show a fail turned into "unchecked": `viewer-100` was a `fail` in round 1 and became `unchecked` in round 2 ("accepted as unchecked ... not rerun after 18a"). impl-3 `safe-area` is "unchecked ... screenshot comparison not run" in all four collect rounds, while owner ticket 3/03 recorded a measured 28px failure that it fixed (the two sources disagree about whether it was ever shot).

## Budget numbers

All 43 tickets: `expected_context_window` against `actual_context_window`, state count, net (actual minus the 30.8K prefix).

| Ticket | Expected | Actual | Net | Mock states | Note |
| --- | --- | --- | --- | --- | --- |
| 2/02 | 58000 | 66120 | 35325 | 1 | |
| 2/05 | 50000 | 58688 | 27847 | 1 | unchecked |
| 2/06 | 58000 | 95191 | 64341 | 2 | unchecked, over 90K |
| 2/18a | 35000 | 75093 | 44242 | 2 | |
| 3/03 | 56000 | 90330 | 59527 | 2 | |
| 3/04 | 55000 | 103961 | 73130 | 1 | |
| 3/05 | 54000 | 60792 | 29937 | 1 | unchecked |
| 3/07 | 54000 | 106451 | 75582 | 1 | forked |
| 3/07a | 70000 | 107887 | 77117 | 1 | forked again |
| 3/07a1 | 70000 | 71072 | 40194 | 1 | |
| 3/08 | 56000 | 98775 | 67915 | 2 | forked |
| 3/08a | 70000 | 89907 | 59044 | 2 | |
| 3/09 | 50000 | 64418 | 33548 | 1 | forked at 1.29x |
| 3/09a | 60000 | 84316 | 53445 | 1 | |
| 3/24b | 80000 | 112806 | 81931 | 2 | forked |
| 3/24b1 | 90000 | 89330 | 58459 | 2 | |
| 3/24m2 | 45000 | 89033 | 58166 | 1 | |
| 3/24m3 | 50000 | 80164 | 49289 | 3 | forked |
| 3/24m4 | 40000 | 72242 | 41341 | 1 | |
| 3/24m14 | 70000 | 108997 | 78109 | 3 | not re-shot, over 90K |
| 3/24m15 | 30000 | 48433 | 17548 | 1 | pass |
| 3/24m17 | 40000 | 66504 | 35619 | 1 | not re-run |
| 3/24m18 | 45000 | 59869 | 28987 | 4 | split, 1.33x |
| 3/24m27 | 70000 | 65059 | 34173 | 5 | not re-shot |
| 4/02 | 49000 | 117183 | 86374 | 1 | forked, 2.39x |
| 4/02a | 70000 | 101499 | 70678 | 1 | forked again |
| 4/02a1 | 70000 | 50518 | 19680 | 1 | |
| 4/03 | 52000 | 109369 | 78540 | 1 | forked |
| 4/03a | 45000 | 55461 | 24612 | 2 | |
| 4/04 | 50000 | 85788 | 54923 | 1 | forked below 90K |
| 4/04a | 50000 | 77300 | 46427 | 3 | |
| 4/09 | 50000 | 101871 | 70993 | 1 | pass |
| 4/10 | 52000 | 93930 | 63073 | 1 | |
| 4/11 | 52000 | 79626 | 48792 | 1 | unchecked "to save budget" |
| 4/12 | 52000 | 66736 | 35890 | 1 | unchecked |
| 4/14 | 52000 | 58288 | 27437 | 1 | |
| 4/15 | 52000 | 101629 | 70785 | 1 | forked, no reason |
| 4/15a | 45000 | 51393 | 20536 | 1 | |
| 4/37b | 60000 | 106123 | 75247 | 3 | forked |
| 4/37b1 | 90000 | 110528 | 79646 | 3 | forked again |
| 4/37b2 | 90000 | 56296 | 25400 | 3 | |
| 4/37c | 55000 | 76884 | 45997 | 4 | |
| 4/37d | 55000 | 80435 | 49539 | 2 | |

- Over expected: 39 of 43 (the four under: 3/24b1 0.99x, 3/24m27 0.93x, 4/02a1 0.72x, 4/37b2 0.63x; all are fork children whose estimate was set after the parent ran). Median overshoot is about 1.5x.
- Over 90K: 16 of 43.
- The "budget" the agents cite is not one number. Forks and skips happened at 64.4K (3/09), 60.8K (3/05 skipped), 79.6K ("to save budget", 4/11), 85.8K (4/04), 80.2K (3/24m3) and above 100K (3/04, 3/07, 3/24b, 4/02, 4/03, 4/37b, 4/37b1). Tickets that did not fork and left a mock state `unchecked` or unconfirmed: 2/06 (95K), 3/04 (104K), 3/24m14 (109K), 4/10 (94K).
- Net cost of a dedicated mock-check link (the child spends its prefix again): 02a1 19.7K for 1 state (4 parts), 15a 20.5K for 1 state (4 parts), 03a 24.6K for 2 states, 37b2 25.4K for 3 states (with fixes), 24m27 34.2K for 5 states (with fixes). So a floor of about 20K net per run plus about 3K to 7K per extra state; the planner's `MockStateTokens = 14_000` per state is close for a 2-state ticket and high per state beyond that.
- Mock-check cost in the owner tickets that did run it inline: 3/24m15 17.5K net (1 state, pass), 4/09 71K net (1 state, pass, but the ticket also built the strip).

## Findings that the design questions rest on

1. Unreachable states are the biggest silent cause: 6 owner rows `unchecked` because "no caller or fixture can show it" (2/05, 2/18a, 3/03, 3/04, 4/37c x2), plus 4/04a `card-waiting` ("`composer-states` has no permission-asking session"), 3/24m27 usage-missing-320 and long-model-320 ("the fixture sessions are Chat sessions"), 4/14 queued-strip and working-card (no hook). All stayed unchecked into the Slice collect ("accepted as unchecked"). `2/05` viewer-failed was never closed by `2/06` either, even though 05 said "Wiring local previews for them belongs to the composer-image-badge ticket"; 06 wrote "The viewer shows no local preview for uploading or failed images".
2. Fork chains do not converge on a pass: 0 of 11 ended all `pass`. 3 of 11 ended on a fix that was not re-shot, so the last recorded result for those states is a `fail` or nothing. A rule that only asks "the child ran the check" would have passed all 11.
3. Budget: the fork trigger works (20 rows moved) but children also overran: 3 intermediate links ran 101K to 111K. The final links had 40K or more of unused headroom and still left differences (02a1: 50.5K), so budget explains the forks but not the kept `fail` rows. No ticket reserved tokens for the check: every parent that forked had already spent its estimate (median 1.5x) before reaching the check, and the check came last in the ticket order.
4. Judgement calls dominate the `fail` left rows (8 of 8): "fixture data", "spec wins", "kept the shared Button style", "subtle", "cosmetic", "other ticket's scope". None of them cites an Agent-independent approval. The ticket text sometimes does decide it ("Ticket 02's decision says 36px wins"), which is a real spec-versus-mock conflict that needs a recorded decision, not a "cosmetic" label.
5. The slice verify accepted unchecked and failed rows with an "accepted" note in all three Slices, and one `fail` was downgraded to `unchecked` between rounds (impl-2 `viewer-100`).
6. Contradictions inside one ticket: 2/02 and 4/10 say "Mock check not run" in the iteration summary but record a `fail` result in Spec deviations; a free-text reader sees two answers. Agents also wrote a result for a state the section does not list (4/03 `card-subagents-done-popover`, 4/04 `card-waiting`, `card-waiting-idle`, 4/09 `held-queue-not-ready`). A gate keyed on the `## Mock check` text would miss these and four children with no section (07a, 07a1, 02a, 02a1).

## Not mentioned

- Listed states with no result line in any ticket text: `composer-design-note` and `composer-design-idle` in 3/24m14 ("Also compare by eye ..."). Counted as 2 prose-only states, not rows.
- `composer-images-failed` (2/06) has an `unchecked` line in 2/06 but no row in the impl-2 Slice collect.
- No owner ticket listed a `States:` entry that it never mentioned at all.

## Gaps and limits

- Per-part results (composer, session-header, ...) are folded into one state result. Part-level counts are higher: for example 3/24m27's five states all `fail`.
- The ticket text is the only evidence for what the agent ran. I did not read the agent session transcripts, the scratchpad PNGs or the commits, so "not re-shot" and "not run" are as the agent wrote them.
- 4/37r (Slice collect, r2) is still `claimed`; its table matches `37` in the rows read.
- No gx tool misbehaved, so no follow-up was filed. The summary and Spec deviations disagreeing in 2/02 and 4/10 is agent text, not a gx fault.

## Probe commands

No live probe. The numbers come from reading ticket files with these scripts. `$SCRATCH` is any scratch directory.

```
SCRATCH=<scratch dir>
gx tickets root
gx tickets show gx:unified-composer-impl-1 --brief   # repeat for -2 to -5
rg -c "^## Mock check" $(gx tickets root)/unified-composer-impl-1 $(gx tickets root)/unified-composer-impl-2 $(gx tickets root)/unified-composer-impl-3 $(gx tickets root)/unified-composer-impl-4 $(gx tickets root)/unified-composer-impl-5
python3 -I $SCRATCH/digest.py $SCRATCH/d2
python3 -I $SCRATCH/prefix.py
rg -n --no-heading "Mock [a-z0-9-]+ [0-9]+ \|" $(gx tickets root)/unified-composer-impl-3/issues --glob "*collect*"
```

`digest.py` (writes one digest per implement ticket that has a Mock check section or mentions one):

```python
import re, sys, glob, os

root = "/Users/david/.local/share/gx/tickets/gx"   # use $(gx tickets root)
out = sys.argv[1]
os.makedirs(out, exist_ok=True)

def sections(text):
    parts = re.split(r"(?m)^## ", text)
    d = {}
    for p in parts[1:]:
        head, _, body = p.partition("\n")
        d[head.strip()] = body
    return d

for n in range(1, 6):
    for f in sorted(glob.glob(f"{root}/unified-composer-impl-{n}/issues/*.md")):
        t = open(f).read()
        m = re.match(r"---\n(.*?)\n---\n(.*)", t, re.S)
        if not m:
            continue
        fm, body = m.groups()
        g = lambda k: (re.search(rf"(?m)^{k}: (.*)$", fm) or [None, ""])[1]
        if g("type") != "implement":
            continue
        s = sections(body)
        has_mock = "Mock check" in s
        blob = s.get("Spec deviations", "") + s.get("Iteration summaries", "")
        if not has_mock and not re.search(r"(?i)mock check|mock state", blob):
            continue
        tid = f"impl-{n}/{g('id')}".replace('"', "")
        fn = tid.replace("/", "_")
        mc = s.get("Mock check", "(none)").split("### ")[0].strip()
        its = [x for x in re.split(r"(?m)^### ", s.get("Iteration summaries", "")) if x.strip()]
        its = [x.strip() for x in its if not x.split("\n")[0].endswith("— gx")]
        with open(f"{out}/{fn}.txt", "w") as o:
            o.write(f"TICKET {tid} status={g('status')} parent={g('parent')} exp={g('expected_context_window')} act={g('actual_context_window')}\n")
            o.write("TITLE: " + re.search(r"(?m)^# (.*)$", body).group(1) + "\n")
            o.write("\n== MOCK CHECK ==\n" + mc + "\n")
            o.write("\n== SPEC DEVIATIONS ==\n" + s.get("Spec deviations", "(none)").strip() + "\n")
            o.write("\n== AGENT ITERATIONS ==\n" + "\n---\n".join(its) + "\n")
        print(tid, g("status"), "parent=" + g("parent"), "exp=" + g("expected_context_window"), "act=" + g("actual_context_window"), "mock" if has_mock else "nomock")
```

`prefix.py` (prints actual, prefix and net per ticket; the `want` list is the 43 ids of the tables above):

```python
import re, glob

root = "/Users/david/.local/share/gx/tickets/gx"   # use $(gx tickets root)
want = """2/02 2/05 2/06 2/18a 3/03 3/04 3/05 3/07 3/07a 3/07a1 3/08 3/08a 3/09 3/09a 3/24b 3/24b1 3/24m2 3/24m3 3/24m4
3/24m14 3/24m15 3/24m17 3/24m18 3/24m27 4/02 4/02a 4/02a1 4/03 4/03a 4/04 4/04a 4/09 4/10 4/11 4/12 4/14 4/15 4/15a
4/37b 4/37b1 4/37b2 4/37c 4/37d""".split()
for w in want:
    n, i = w.split("/")
    for f in glob.glob(f"{root}/unified-composer-impl-{n}/issues/*.md"):
        t = open(f).read().split("\n---\n")[0]
        m = re.search(r'(?m)^id: "?([^"\n]+)"?$', t)
        if m and m.group(1) == i:
            g = lambda k: (re.search(rf"(?m)^{k}: (\S+)", t) or [0, "0"])[1]
            a, p = int(g("actual_context_window")), int(g("prefix_tokens"))
            print(w, "act", a, "prefix", p, "net", a - p, "cost", round(float(g("actual_cost")), 2))
```

The 43-ticket ratio, over-expected and over-90K counts are computed by hand from the `act`/`expected` columns of the budget table (16 above 90K, 39 above expected).
