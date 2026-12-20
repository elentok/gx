# shared-layout
Mock: 08-shared-layout.html. All widths 370px. Page shots are in /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/, mock shots in /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/<state>-mock.png, look.tsv files in /private/tmp/claude-501/s/976074840478/scratchpad/audA/look/<dir>/look.tsv.
Note: in composer-states, bg-progress and the other scenarios the Design-linked sessions open as "Composer off / gx is driving / Turn on". I clicked Turn on then "Turn on composer" to reach the real composer. That choice does not persist after navigating away.

## Shared composer anatomy (page, measured in DOM; applies to every composer state below)
- Outer composer `[composer]`: 346px wide at x=12, radius 16px, border 0, only `box-shadow: inset 0 0 0 1px rgb(37,44,54)`. Its child `prompt-box` has an opaque bg rgb(20,25,32) and no radius, so the inset ring is painted over and is invisible. No `overflow:hidden`. Mock `.comp`: `border:1px solid rgb(61,70,84); border-radius:16px; overflow:hidden`.
- Wrapping: composer > div > prompt-box > [session-header | textarea block | helper-text div | divider+bottom row]. The session-header has its own `border-radius:16px 16px 0 0`, so it is a second rounded layer under the outer 16px (double rounding). prompt-box/bottom row have radius 0 (square bottom, not clipped).
- Divider: the bottom row wrapper has `border-top:1px solid rgb(37,44,54)` (y just above attach/Send). The mock has NO line there (only under the header). Confirmed.
- Bottom row: 69px tall (padding 14px 10px 10px, buttons 44x44). Mock `.bar` padding 12px, buttons 44px = 68px. Height is close to mock; the real problem is the extra 10px helper `p` row (4px 12px 6px padding, 0 high but 10px box) and the 68px textarea above it.
- Text area: page textarea 68px high, padding 10px 12px, placeholder colour rgb(163,172,186). Mock: `.body` padding 6px 12px 0, textarea 44px (112px on focus/tall), padding 10px 0, so the mock text starts 16px below the header; the page starts 10px below it. (Known "no top padding" is only partly true: 10px exists, 6px less than the mock.)
- Model name: "Sonnet"/"Opus" label rgb(255,255,255). Mock uses the dim grey (about rgb(163,172,186)). Confirmed bright white.
- Send: page 44x44, radius 12px (square-ish), disabled = bg rgb(20,25,32) with 1px rgb(61,70,84) border, grey arrow. Mock Send: 44px wide, radius 22px (circle), filled blue rgb(108,180,255) with dark arrow. Confirmed. When text is typed the page Send turns blue but is still radius 12px, not a circle.
- Attach: page shows a paperclip 44x44 (radius 8, no border) bottom-left. Mock shows a 44x44 thumbnail with a blue count badge only when images exist (no paperclip then). Thumbnail not reachable in these scenarios (no images), so "together" not confirmed here.
- Header strip: font-size 16px, 1 child (page) vs 14px, 8 children (mock); expand icon 28x28 colour rgb(201,208,218), mock 32x32 colour rgb(163,172,186) weight 600.

## composer-chat-working (370px, next-prompt)
Status: compared
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/np1.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/composer-chat-working-mock.png
- [working-card] mock: ONE line 44-48px high, 346px x 50px, blue 1px border rgb(108,180,255), bg rgba(108,180,255,.16), radius 14px, padding 0 6px 0 12px, margin-bottom 8px, content "go test ./upload/... 38s [■ Stop] [chevron]" -> page: 346x70px, border 0 with a 1px padding "ring" that is a rotating conic-gradient (grey rgb(61,70,84) with a light arc), inner box (344x68, radius 11px, bg rgb(20,25,32), padding 12px) = nested box, radius 12px, margin 0, child-count 1, text "Working  Interrupt" with a hand icon and blue "Interrupt" text, no timer, no chevron  (source: look.tsv, eyes)
- [working-card] the card sits INSIDE the composer element (composer is the parent of both), mock has them as two siblings, the composer being a separate bordered box below the card with 8px gap  (source: eyes, DOM)
- [composer] mock 344x233 with 1px border -> page 346x270 and contains the card (so the composer box swallows the working card); border 1px solid rgb(61,70,84) -> none, box-shadow inset  (source: look.tsv)
- [composer focus] when the textarea is focused one blue ring (inset 1px rgb(108,180,255) + 3px halo rgba(108,180,255,.22)) wraps working card AND composer together  (source: look.tsv composer-design-note run, eyes)
- [textarea] placeholder "Sends when the agent is idle" -> "Message"  (source: eyes)
- [Send] disabled dark outlined 44x44 radius 12px with grey arrow vs blue filled circle  (source: eyes)
- [session-header] mock "Sonnet · 128K · ≈$1.84" with context ring, expand, "..." -> "Sonnet" only (this fixture has no usage; not a code diff), model name white vs dim grey  (source: look.tsv, eyes)
- [image-badge] not present on page (no images in the scenario)  (source: look.tsv)
- Header: page also shows "Open design page" row etc. only on design-linked sessions; the mock header "Upload retry / Chat · gx · Working" is a plain title. Out of scope.

## composer-design-idle (370px, composer-states)
Status: compared (after Turn on composer, session "composer-idle")
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/cs6on.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/composer-design-idle-mock.png
- [composer] mock is a compact 344x115 box: header row + ONE row "✎ Add a note" (pencil icon, dim text) with Send circle at right, no attach icon -> page 346x192: header + 68px textarea with placeholder "Message" + helper line + divider + bottom row with paperclip and Send  (source: look.tsv, eyes)
- [composer default state] a finished Design session opens as the card "Composer off / gx is driving / [Turn on]" with a confirm dialog "gx is driving this agent. Turn on the composer ... anyway?". The mock shows the "Add a note" composer straight away. Not in the mock at all  (source: eyes)
- [composer border/shadow/gap/child-count] as in shared anatomy: border 1px rgb(61,70,84) -> 0, inset shadow, gap 8px, 1 child vs 2  (source: look.tsv)
- [session-header] 342x45 at x=14 -> 346x45 at x=12 (mock has 1px border inset so header is 1px narrower per side); font 14px -> 16px; radius 0 -> 16px 16px 0 0; bottom border colour rgb(61,70,84) -> rgb(37,44,54) (dimmer divider)  (source: look.tsv)
- [session-header text] "Sonnet · 128K · ≈$1.84" -> "Sonnet · 120K · ≈$1.84" (fixture data)  (source: look.tsv)

## composer-design-cost-orange (370px, composer-states)
Status: compared (session "cost orange", composer turned on)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/composer-design-cost-orange.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/composer-design-cost-orange-mock.png
- [cost-level] colour rgb(224,123,57) matches. Box 57x32 -> 41x32 (mock has padding 0 6px, 4px gap, radius 8px; page padding 6px 0, radius 0, no gap; the text is the same style, just unpadded)  (source: look.tsv)
- [cost-level] text "≈$6.20" -> "≈$6.02" (fixture), position x 152 -> 142  (source: look.tsv)
- All composer and header diffs as in composer-design-idle (one-line "Add a note" vs full textarea composer, border, divider)  (source: look.tsv, eyes)

## composer-design-cost-red (370px, composer-states)
Status: compared (session "cost red", composer turned on)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/composer-design-cost-red.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/composer-design-cost-red-mock.png
- [cost-level] colour rgb(255,112,102) matches; box 63x32 -> 49x32; padding 0 6px -> 6px 0; radius 8px -> 0; gap 4px -> normal  (source: look.tsv)
- Everything else as in composer-design-idle.

## composer-chat-no-menu (370px, composer-states)
Status: compared (session "idle chat")
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/composer-chat-no-menu.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/composer-chat-no-menu-mock.png
- [expand-button] 32x32 at x=316, colour rgb(163,172,186), weight 600, padding 0 6px, gap 4px -> 28x28 at x=290, colour rgb(201,208,218), weight 400, padding 0  (source: look.tsv)
- [menu "..."] the mock hides the "..." menu in this state (title "no menu items"); the page still shows "..." at the right of the header strip  (source: eyes)
- [composer] mock 344x165 (header + 44px textarea with placeholder "Message" + bottom row with attach icon, Send circle) -> page 346x192; page has a 68px textarea plus the helper row (+10px) and the divider line above the attach/Send row. Mock has no such line  (source: look.tsv, eyes)
- [Send] filled blue circle -> dark outlined radius-12 square  (source: eyes)
- [model] "Sonnet" dim -> "Opus" white  (source: eyes)

## composer-design-note (370px, composer-states)
Status: compared (working Design "working design" with the composer turned on and typed text; the idle design cannot hold the turned-on state after navigation)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/composer-design-note.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/composer-design-note-mock.png
- [composer] mock: idle, typed text "Also check the 320 px layout." with 112px tall text area, expand and "..." icons, attach left, Send blue circle right, no divider line -> page has the typed text but the focus ring is blue inset ring plus 3px halo around the whole composer including the working card; divider line above attach row; Send blue but radius 12px 44x44 (not circle)  (source: look.tsv, eyes)
- [queued note] page also shows an amber "NEXT PROMPT sends when the agent is idle" strip (with a red 44px box thumbnail + badge "1", Edit and X buttons) above the card; not in this mock state (it is the working-Design variant)  (source: eyes)
- [session-header] same as shared anatomy; mock text "Sonnet · 128K · ≈$1.84" -> "Opus · 101K · ≈$6.26" (fixture)  (source: look.tsv)

## composer-design-draft (370px, draft-history)
Status: compared (page #/drafts/<id>, the "history-draft" Design draft)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/dh-draft.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/composer-design-draft-mock.png
- [composer] box 344x390.6 at x=13 -> 338x491 at x=16 and margin 12px 0 (mock 0); border 1px rgb(61,70,84) -> 0 with inset shadow  (source: look.tsv)
- [header strip] mock "Sonnet · High effort" + "..." -> "Claude Opus · high ▾" settings dropdown button + "..."  (source: look.tsv)
- [Send] mock blue circle arrow -> blue pill "Start design" 118x44 radius 12px with dark text  (source: eyes)
- [attach/thumbnail] mock shows thumbnail 44px with badge "1" -> page shows paperclip (draft has no image so image-badge absent; look.tsv "missing")  (source: look.tsv)
- [project/name fields] mock stacks a select "gx / Project" (radius 12px, border) and an input "upload-retry" inside the panel above the composer -> page has a "demo ▾ / history-draft" row inside the page header area with a separate title row; no equivalent separate bordered inputs  (source: eyes)
- [fixture] a red "Migration blocked" banner shows above the page; a fixture artefact, ignore.

## card-step (370px, bg-progress)
Status: compared (next-prompt session 1 "[slow]" with no tasks, same card kind)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/np1.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-step-mock.png
- [working-card] mock one line "◌ Working: Resolve tickets · Choo… [■ Stop] " (step text) 50px high, blue 1px border + blue tint -> page 70px, "Working" + "Interrupt" with the nested 11px-radius box and rotating grey-gradient ring; no step label, no Stop, no chevron  (source: eyes, look.tsv of chat-working)
- The step label could not be produced (no scenario provides a step).

## card-one (370px, bg-progress --shape single-task)
Status: compared
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/bs1.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-one-mock.png
- [working-card] mock one line: spinner + "go test ./upload/..." (mono, truncated) + "38s" + "■ Stop" pill + chevron-down, 50px -> page 346x108: header row "◌ Working  ⌟(tiny corner-arrow icon)  [✋ Interrupt]" then a divider line, then a task row "● #!/usr/bin/env bash set -euo… 1m 16s" (blue dot, mono). The header shows "Working", not the command  (source: look.tsv, eyes)
- [chevron] mock chevron-down at right edge after the Stop pill -> page: a small "┘"-like icon right after the word "Working", aria-label "Running + summary, click for Expanded". It is a 3-state cycle button (One line / Running + summary / Expanded) not in the mock  (source: eyes, DOM)
- [working-card styles] bg rgba(108,180,255,.16), 1px blue border, radius 14px, padding 0 6px 0 12px, margin-bottom 8px -> conic gradient ring, 0 border, radius 12px, padding 1px, margin 0  (source: look.tsv)
- [composer] 344x165 -> 346x308 (swallows the card)  (source: look.tsv)

## card-subagents (370px, bg-progress claude shape, card in "One line" mode)
Status: compared
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/csa1line.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-subagents-mock.png
- [working-card] mock "◌ 3 running (mono)   1m 12s [■ Stop] ⌄" 50px -> page "◌ Wor…  4 running · 3 e…  ›  [✋ Interrupt]": 70px, "Working" truncated to "Wor…", summary truncated to "4 running · 3 e…" (the "ended" part cut), chevron "›" mid-row, no elapsed time, button "Interrupt" not "Stop"  (source: look.tsv, eyes)
- [working-card styles] same ring/radius/border/padding/margin diffs as card-one  (source: look.tsv)

## card-subagents-open (370px, composer-states scenario per spec; run on bg-progress claude shape, "Expanded" mode)
Status: compared (composer-states has no sub-agent session; used bg-progress)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/bgc1.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-subagents-open-mock.png
- [working-card] mock 229px: header (3 running, 1m 12s, Stop, chevron-up), divider, rows with icons (robot icon for sub-agents "Explore the upload code 1m 12s", "Check the retry tests 45s"; terminal ">_" icon for commands in blue, red for failed "pnpm run dev  Stopped"), then fold row "✓ 3 done ›" -> page 301px: header, 1px divider, rows with plain blue dots (no robot/terminal icons), sub-agent row is a link "Survey the sessions code ↗" with sub-line "InFlightTool", command rows in mono bold, finished rows listed inline (✓ make lint 42s, ✕ #!/usr/bin/… "exit 2 · 12s", ✕ sleep 900 "killed · 12s") instead of a "3 done" fold row; no "Stopped" label, killed is shown as "killed"  (source: eyes)
- [working-card styles] same ring/border/radius diffs  (source: look.tsv)

## card-subagents-done-popover (370px, bg-progress)
Status: not reachable (page has no "N done" fold row; finished tasks are listed inline in Expanded mode, so there is no popover with git status / Read upload.go rows to open)
Screenshots: -, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-subagents-done-popover-mock.png

## card-subagents-stop-confirm (370px, bg-progress)
Status: compared (Interrupt popover is the nearest equivalent)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/csa-confirm.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-subagents-stop-confirm-mock.png
- [popover title/text] mock "Stop the agent?" / "It stops the current work. Your queued messages stay." with buttons "Keep working" (text) and "Stop" (red) -> page "Interrupt the agent?" / "This ends its current turn. The session stays open." with "Cancel" (outlined) and "Interrupt" (red); it has a 1px divider between text and buttons; the mock has none  (source: eyes)
- [trigger] mock "■ Stop" pill (32px high, 1px border) -> "✋ Interrupt" blue text button (44px tall, becomes a filled dark-blue chip while the popover is open)  (source: eyes)
- [card] one-line, same card diffs as card-subagents  (source: look.tsv)

## card-waiting (370px, chat-questions)
Status: compared with a different card (the amber "Allow go test ./upload/...? 2m Stop" permission card is not reachable)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/cq1chat.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-waiting-mock.png
- [working-card] mock amber: border 1px rgb(242,184,69), bg rgba(242,184,69,.12), radius 14px, one line "● Allow go test ./upload/…? 2m [■ Stop] ⌄" 50px -> page: a "Tasks / make watch 7m 01s" card (a task list, 79px high), bg rgb(20,25,32), border 1px rgb(61,70,84) (grey), radius 12px, padding 12px; header "Tasks" with a tiny corner icon  (source: look.tsv, eyes)
- [question UI] the scenario shows the questions in a separate "Questions (0 of 2) / Chat" tab bar with an amber-bordered full-height question panel, and Q1/Q2 as inline rows in the chat. The mock has neither  (source: eyes)

## card-waiting-idle (370px, chat-questions)
Status: not reachable (the idle "Waiting for you / Answer" card with a gold sub-row and no Stop; in chat-questions the session is always Working and shows the Questions tab; no idle-with-open-question session exists)
Screenshots: -, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-waiting-idle-mock.png

## card-waiting-idle-design (370px, composer-states)
Status: not reachable (composer-states has no session with an open question or a failed task; the Design sessions there only show "Composer off")
Screenshots: -, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-waiting-idle-design-mock.png

## card-failed (370px, composer-states)
Status: not reachable (composer-states has no session with a failed task and a working card)
Screenshots: -, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-failed-mock.png
- Partial finding from bg-progress (claude shape, which has a failed task): the card is not recoloured at all. Mock failed card: border rgb(255,112,102), bg rgba(255,112,102,.10), header "● go test ./upload/... failed 14s [■ Stop]". Page: same grey conic-gradient ring and no failed header.  (source: look.tsv card-failed-open run)

## card-failed-open (370px, composer-states)
Status: compared on bg-progress claude shape, Expanded mode (composer-states has no failed session)
Screenshots: /private/tmp/claude-501/s/976074840478/scratchpad/audA/pg/bg-expanded.png, /private/tmp/claude-501/s/976074840478/scratchpad/audA/mock/card-failed-open-mock.png
- [working-card] mock red theme: border 1px rgb(255,112,102), bg rgba(255,112,102,.10), radius 14px; failed command row with ">_" red icon, indented output "--- FAIL: TestRetryAfterTimeout / exit status 1" box, "pnpm run dev   Stopped" row, sub-agent robot-icon row, "✓ 2 done ›" fold -> page grey ring, blue/grey dot rows, failed command shown as "✕ #!/usr/bin/env bash… exit 2 · 12s" with no output text, no "Stopped" row, no fold  (source: look.tsv, eyes)

## Cross-state patterns
- Double wrapping: composer outer 16px radius + inner session-header with its own 16px top radius + square prompt-box; the outer border is only an inset box-shadow that the opaque prompt-box background hides, so the composer has no visible border and no clipping (mock: real 1px rgb(61,70,84) border, overflow hidden). All 18 states.
- Divider line above the attach/Send row (1px rgb(37,44,54)) that the mock does not have; plus an extra 10px empty helper-text row. All composer states.
- Working card: grey rotating conic-gradient ring, nested inner box (radius 11px, padding 12px) instead of a one-line card with 1px blue/amber/red border, tinted bg, radius 14px, padding 0 6px 0 12px, 8px margin. Card is a child of the composer box, not a sibling; one focus ring wraps both.
- Card is two or more lines ("Working" + task list, 70 to 300px) with an "✋ Interrupt" button, a tiny 3-state chevron after the label, and a truncated label ("Wor…"); mock one line with "■ Stop" pill and chevron at the right edge; no elapsed time on the page.
- Page lacks the mock's sub-agent robot / terminal icons, "Stopped" rows, "N done" fold and its popover, and the amber/red card themes.
- Placeholder "Message" in every state instead of "Sends when the agent is idle" (working) and "Add a note" (design idle).
- Send is a 44px radius-12 dark outlined box when disabled and a radius-12 blue square when enabled; mock is a blue circle (radius 22px).
- Model name white rgb(255,255,255) instead of dim grey; session-header 16px vs 14px, header radius 16px 16px 0 0 vs 0, divider colour rgb(37,44,54) vs rgb(61,70,84), shows as 1 child vs 7-8 child spans; usage text split differently.
- Design sessions default to "Composer off / gx is driving / Turn on" instead of the mock's "Add a note" composer; once on, the Design composer is the same tall textarea composer as Chat, not the compact one-row "Add a note" variant.
- Text area: 68px high, 10px top padding vs mock 44px (112px on focus) with 6px + 10px top offset.
- Not reachable: card-subagents-done-popover, card-waiting-idle, card-waiting-idle-design, card-failed (composer-states lacks failed/waiting sessions; chat-questions shows a Questions tab instead of the amber card).
- Known-problem check: confirmed divider line, double wrapping/missing clipping, disabled Send dark outlined, white model name, one blue ring around card+composer, two-line card with nested box and "Interrupt", "Message" placeholder while working. Partly: "text has no top padding" (10px exists, mock has 16px). Top radius 20px not confirmed: measured 16px outer, 16px header, 12px card (mock composer 16px, card 14px). Attach and thumbnail together: not reachable (no images in these scenarios). Bottom row "far too tall": 69px vs mock 68px, so the extra height is the helper row (10px) plus 68px textarea, not the bottom row itself.
