# state-changes-working

Mock: 07-state-changes.html. Page screenshots and mock screenshots are in
/private/tmp/claude-501/s/976074840478/scratchpad/audit/audD/ (`<state>-page.png`, `<state>-mock.png`;
look.tsv copies are `look-<state>.tsv`). Fixtures: composer-states, bg-progress, next-prompt,
chat-questions, codex-blocked (all stopped).

Two pages hold the composer. The chat page (`#/agents/<id>`) is the one with the reported iPhone bugs. The
Design page (`#/d/demo:<name>`) is much closer to the mock. Both are noted below. Reference mock values
(working-queued): queued strip 344x58, radius 14, pad 6/6/6/8, margin-bottom 8, bg amber .12, border 1px #f2b845;
working card 344x50, radius 14, border 1px #6cb4ff, bg rgba(108,180,255,.16), pad 0/6/0/12, a SEPARATE
element above the composer; composer card 344x115, border 1px #3d4654, bg #141920, radius 16 on all four corners,
no inner divider between the text and the bottom row, 14px font, model button colour #a3acba, send = 44x44, radius
12, filled blue #6cb4ff, dark arrow #0a0d11, opacity .4 when disabled.

Common chat-page structure (every chat state below): the page nests `div[composer]` (radius 16, inset
box-shadow 1px #252c36, NO real border) containing `div[working-card]` (conic-gradient "ring", padding 1px,
radius 12, with an inner 344x68 box radius 11, padding 12, bg #141920) and then the prompt box (a rectangle,
radius 0) whose model row has radius 16/16/0/0 and whose bottom row has `border-top: 1px #252c36`. So the
working card and the composer are one box, not two cards.

## working-no-tasks (370px, composer-states; chat page `working no usage`, queue cancelled)
Status: compared (chat page). The scenario has no Design page without a queue; the Design page `composer-working` is covered under working-queued.
Screenshots: audD/working-no-tasks-page.png, audD/working-no-tasks-mock.png
- [working-card] one-line separate blue card 344x50, "Working: Resolve tickets · Choose a shared layout" + "■ Stop" pill -> 346x70 ring-gradient card (bg transparent, border 0, padding 1px, radius 12) holding an inner box, text "Working" + "Interrupt" (blue hand icon, no pill border), nested inside the composer  (source: look.tsv, eyes)
- [working-card] bg rgba(108,180,255,.16) + border 1px #6cb4ff -> conic-gradient grey ring from rgb(61,70,84) to rgb(180,188,200), rotating (source: look.tsv)
- [working-card] margin-bottom 8px, radius 14 -> margin 0, radius 12 (source: look.tsv)
- [composer] 344x115 card, 1px border #3d4654, 16px radius all corners -> 346x270, inset 1px shadow #252c36, bottom flush to the viewport bottom (y 782 of 800) with square bottom corners; no gap/home-indicator room, bottom looks cropped (source: look.tsv, eyes)
- [composer] "Add a note" single row, textarea ~44px -> placeholder "Message" in a 68px+ tall textarea (the mock chat placeholder is "Sends when the agent is idle") (source: eyes)
- [composer] no divider above the bottom row -> 1px divider (border-top #252c36) between the text and the bottom row; the bottom row is ~69px tall (14px top pad, 44px buttons) (source: eyes, dump)
- [composer] bottom row: Send alone (thumbnail replaces attach) -> Add image (paperclip) + Send, and an outlined, un-filled disabled Send (bg #141920, border 1px #3d4654, white arrow, opacity .5) instead of muted filled blue with dark arrow; radius 12 OK (source: eyes, dump)
- [session-header] 342x45 row "Sonnet · 128K · ≈$1.84" 14px, model colour #a3acba -> 346x45, 13/16px, only "Sonnet" (this fixture has no usage, so no ring/cost), model colour rgb(255,255,255) (bright white); row has bg rgba(255,255,255,.03) and radius 16/16/0/0; bottom border colour #252c36 instead of #3d4654 (source: look.tsv, dump)
- [session-header] expand/more buttons 32x32 at x=356/388, 18/20px icons -> 28x28 buttons, 16/18px icons, colour #c9d0da (source: dump)
- [composer] text has no top padding: textarea padding 10px 12px but the sample text sits 10px under a divider; mock adds 14px top (source: eyes, approximate)

## working-commands (370px, bg-progress; chat page, composer first needed "Turn on" > "Turn on composer", this is a gx-driven Design agent)
Status: compared (chat page). The scenario page is a gx-driven agent; the composer starts OFF ("Composer off / gx is driving / Turn on"). Needed two clicks to reach the composer.
Screenshots: audD/working-commands-page.png, audD/working-commands-mock.png
- [working-card] collapsed one-line "3 running 1m 12s ■ Stop ⌄" (monospace "3 running") -> expanded by default, 346x243 tall: "Working" + small corner collapse icon + "Interrupt", then 4 task rows (name + elapsed, "InFlightTool" sub-label, monospace commands) and "✓ 1 done · ✕ 1 failed · ✕ 1 killed". No "N running" count, no overall timer, no chevron-down, no Stop pill (source: look.tsv, eyes)
- [working-card] same ring/nesting/radius/margin issues as above (source: look.tsv)
- [composer] 344x115 -> the composer part wraps the entire working card, 346x443 tall (it contains the task list), so the composer and working card are not separate (source: look.tsv)
- [composer], [session-header] same divider, tall bottom row, bright-white model, outlined Send, attach + Send as above (source: look.tsv, eyes)
- [working-card] amber 'Composer off' lock card shown first in this scenario instead of a composer; mock shows a normal composer (source: eyes, scenario difference)

## working-queued (370px, next-prompt / composer-states; chat page `working no usage` and next-prompt session 1)
Status: compared (chat page, plus Design page `composer-working` from composer-states)
Screenshots: audD/working-queued-page.png (chat, with image thumbnail), audD/working-queued-chat-nothumb.png, audD/working-queued-design-page.png, audD/working-queued-mock.png
Chat page:
- [queued-strip] 344x58 one row: 36px thumbnail (radius 10, border 1px #3d4654) + "Next prompt · Auto-advance may go first" (bold white title, grey "·" hint) + one-line ellipsis preview + Edit/X 36px buttons, radius 14, pad 6/6/6/8, margin-bottom 8 -> 346x101 (3 lines): "NEXT PROMPT" in amber caps + "sends when the agent is idle" small, preview text wraps over 2 lines at 16px, radius 8, pad 8/12, gap 12, bg rgba(242,184,69,.16) vs .12, buttons 32px tall with radius 8 (source: look.tsv, eyes)
- [queued-strip] thumbnail dark image placeholder 36px radius 10 with blue "1" badge -> in this fixture a solid RED 36px square radius 8 (fixture image) with the blue "1" badge; no 1px border (source: eyes, dump)
- [queued-strip] strip order: queued strip above working card above composer (matches in 370 composer-states). At 760px in next-prompt (see desktop-working) the order is working card above queued strip (source: eyes)
- [working-card] see working-no-tasks (nested ring card, "Working" + "Interrupt", 346x70) (source: look.tsv)
- [composer]/[session-header] same as working-no-tasks (source: look.tsv)
Design page (`#/d/demo:composer-working`):
- [working-card] part is DUPLICATED: a grey outlined line card "Working: Chart · confirm destination" (338x47, radius 12, padding 1px, spinner) AND a separate blue strip "The agent is working | ■ Stop" (346x44, border 1px #6cb4ff, bg rgba(108,180,255,.16), radius 14). The mock has exactly one blue card "Working: <task>" + Stop (source: look.tsv "duplicated", eyes)
- [working-card] blue strip text "The agent is working" bold -> mock shows "Working: <current task>" regular weight; Stop pill matches (■ Stop, outlined) (source: eyes)
- [queued-strip] 346x119 (4 lines: "NEXT PROMPT sends when the agent is idle · Auto-advance will not start" wraps 3 lines, 16px text), red 36px square thumbnail; same radius 8/pad 8/12 difference; strip not inset like the rest (x=12, w=346) (source: look.tsv, eyes)
- [composer] 346x113: close to mock (card radius 16 all round, inset shadow, no divider, send filled blue with dark arrow, op .5 vs mock .4); differences: no 1px border (inset shadow #252c36 instead of border #3d4654), 12px side margins so card is flush with bottom (y 782 of 800), no room for home indicator, model name "Opus" white instead of #a3acba (source: look.tsv, eyes)
- [session-header] colours: model white, cost in orange rgb(224,123,57) because $6.26 (fixture cost level, OK); row bottom border #252c36 vs #3d4654 (source: look.tsv)

## approval-sheet (370px, chat-questions)
Status: compared (chat page); the mock's approval sheet is not built, the page shows the older full-page question panel.
Screenshots: audD/approval-sheet-page.png, audD/approval-sheet-chat-page.png, audD/approval-sheet-mock.png
- [queued-strip] present -> missing (no queued message in this fixture; not a UI defect)
- [working-card] amber banner 344x50 "● Allow go test ./upload/...? 1m 12s [Answer] ⌄" -> not shown. Page shows a "Tasks / make watch 3m 17s" card (338x79, radius 12, grey) in the Questions tab and, in the Chat tab, the same Tasks card nested above the composer with no Interrupt/Stop control (source: look.tsv, eyes)
- [composer] question sheet INSIDE the composer card (pill tabs "Questions 1 | Chat", radio list, "Other / note" + Submit) -> composer part absent on the Questions tab: the page replaces the chat with a full-height panel under a segmented "Questions (0 of 2) | Chat" control, numbered circles "1 2", big "Q1 - ..." heading, option tiles with letters and a star "recommended", "Huh?" and "Note" buttons, and a Prev/Next footer, with a green "Submit" button below. On the Chat tab the composer is the plain "Message" composer (source: eyes)
- [composer] Questions panel border is amber 1px with a radius ~12 (mock sheet has no own border) (source: eyes)

## design-round (370px, composer-states; Design page `#/d/demo:design-epic` found in codex-blocked scenario, since composer-states has no waiting round)
Status: compared (Design page from the codex-blocked fixture; composer-states has none)
Screenshots: audD/design-round-page.png, audD/design-round-mock.png
- [queued-strip] present -> missing (no queued message in the fixture)
- [working-card] amber "Allow go test ./upload/... [Answer]" strip -> absent (source: look.tsv)
- [composer] 344x233: question sheet inside the composer, "Send answers" filled blue pill replacing the send arrow, placeholder "Sends when the agent is idle" -> 346x113 plain composer showing "Add a note" and an arrow send; the questions are shown above as a separate full panel (Questions (0 of 2) / Chat segmented control, "8" "8b" pills, amber-bordered card with Prev / Next) (source: look.tsv, eyes)
- [composer] no "Send answers" button anywhere; no Chat/Questions pill tabs inside the card (source: eyes)
- [session-header] "Codex GPT-6.1-Sol · 1K · ≈$0.00" (fixture) vs "Sonnet · 128K · ≈$1.84"; model text white; radius/border-colour diffs as elsewhere (source: look.tsv)

## blocked-notice (370px, codex-blocked)
Status: compared (chat page). Blocked state in the fixture is on the Questions tab; the composer only shows on the Chat tab.
Screenshots: audD/blocked-notice-chat-page.png, audD/blocked-notice-page.png (Questions tab: blocked-s1.png), audD/blocked-notice-mock.png
- [notice] mock: amber banner (radius 14, bg amber .12) with bold WHITE "Blocked", grey text "Codex is asking for permission on its own screen." and ONE white-filled "Show screen" button -> page: amber banner with "Blocked." in AMBER bold + white bold second sentence "The session asks a question and waits for a key.", grey helper text "Close dialog sends Esc. Use Show screen to pick an option instead.", and TWO buttons, "Show screen" (dark outlined) and green-filled "Close dialog" (source: eyes)
- [queued-strip] missing (fixture has no queue; also the mock puts the blocked banner above the queued strip) (source: look.tsv)
- [working-card] missing: page has no working card or Stop in the blocked state (state is "Blocked", not working) (source: look.tsv)
- [composer] 344x233 with "Sends when the agent is idle" -> 346x192 "Message" placeholder; model "Codex GPT-6.1-Sol" (fixture); divider and tall bottom row as elsewhere (source: look.tsv, eyes)
- On the Questions tab the Submit button is a dark-green dim filled button floating right under the panel, and the blocked banner uses amber outline radius ~12 (source: eyes)

## stop-confirm (370px, bg-progress)
Status: compared (chat page after clicking Interrupt)
Screenshots: audD/stop-confirm-page.png, audD/stop-confirm-mock.png
- [popover] mock: full-width (344px) popover, radius ~14, title "Stop the agent?" bold 14px, body "It stops the current work. Your queued messages stay.", buttons [Keep working] (outlined) and [Stop] (coral filled), no divider, a caret pointing down at the Stop pill -> page: 320px wide popover (x=25..345), radius 12, title "Interrupt the agent?", body "This ends its current turn. The session stays open.", a 1px divider line between the body and the buttons, buttons [Cancel] and [Interrupt] (coral filled), caret present (source: eyes, dump)
- [working-card] the trigger is a text "Interrupt" button (blue hand icon) highlighted with a grey rounded fill while the popover is open, not the outlined "■ Stop" pill (source: eyes)
- [working-card]/[composer]/[session-header]: same structural diffs as working-commands (source: look.tsv)
- [composer] mock composer is 233px tall with placeholder "Sends when the agent is idle" (3-row textarea); page shows "Message" (source: eyes)

## long-model-320 (320px, composer-states; chat page `long model` made Working with a [slow] message and a queued message)
Status: compared with a limitation: the fixture's model shows as "Sonnet" (short label), so the long name truncation is not exercised.
Screenshots: audD/long-model-320-page.png, audD/long-model-320-mock.png
- [session-header] "Claude S…" truncated with ellipsis, colour #a3acba, then ring 128K and ≈$6.40 (orange) on one 292px row, expand + more buttons -> "Sonnet · 101K · ≈$6.15" fits; no ellipsis (fixture label is short); model colour white; row 296px; the mock's long name `Claude Sonnet 4.5 (1M context) · extended thinking` is never shown (source: look.tsv, eyes)
- [queued-strip] 294x58 ellipsized "Next prompt · Auto-..." / "Also confirm the scre..." one-line preview with fixed 36px buttons -> 296x123 tall, text wraps 4 lines, label "NEXT PROMPT sends when the agent is idle" wraps to 2 lines at 320px (source: look.tsv, eyes)
- [working-card] "Working: Resolve ticket…" + Stop pill, one line, 50px -> 70px card, "Working" + Interrupt (source: look.tsv)
- [composer] 115px -> 270px (source: look.tsv). Other diffs as working-no-tasks.

## usage-missing-320 (320px, composer-states; chat page `working no usage` with a queued message)
Status: compared
Screenshots: audD/usage-missing-320-page.png, audD/usage-missing-320-mock.png
- [session-header] "Sonnet" only, row still 45px, expand/more at right -> same (model-only row is right); model colour white vs #a3acba; 296px vs 292px; radius 16/16/0/0 (source: look.tsv)
- [queued-strip] 123px 4-line wrap at 320 vs 58px one-line (source: look.tsv)
- [working-card] "Working" + Interrupt 70px vs "3 running 1m 12s ■ Stop ⌄" 50px (source: look.tsv)
- [composer] 270 vs 115 px; divider, paperclip, outlined Send (source: look.tsv, eyes)

## keyboard-open (370px, composer-states; chat page `working no usage` resized to 370x515 with textarea focused)
Status: compared (viewport 515px tall approximates the keyboard; a real iOS keyboard is not available)
Screenshots: audD/keyboard-open-page.png, audD/keyboard-open-mock.png
- [composer] with the keyboard open the mock collapses to a 115px "Add a note" row -> page stays 270px (3-row textarea + divider + 69px bottom row), so with 515px of viewport the ring+card fill ~60% of the screen (source: look.tsv, eyes)
- [composer] focus: mock has no ring (box-shadow none) -> page draws a blue 1px inset ring plus a 3px translucent blue outer ring (rgba(108,180,255,.22)) around the working card AND the composer together, one blue ring for both (known problem confirmed) (source: look.tsv, eyes)
- [queued-strip] mock at the top under the header, 344x58 -> 346x101 (wrapped), same diffs as working-queued (source: look.tsv)
- [working-card] 70px ring card with "Interrupt" vs 50px "3 running ... Stop" (source: look.tsv)

## expanded-editor (370px, composer-states; Design page `composer-idle`, "Add a note" > expand)
Status: compared (Design page; the chat page also has an expand button but the Design page was used)
Screenshots: audD/expanded-editor-page.png, audD/expanded-editor-mock.png
- Layout largely matches: "Message" title, "Saved as you type", "Done" pill, card with model row + "...", large textarea, paperclip and send at the bottom (source: eyes)
- [composer] part is DUPLICATED while the editor is open: the idle composer behind the overlay still mounts a second `data-mock-part=composer` (346x215 at y=567, x=12) in addition to the editor card (342x716) (source: look.tsv)
- [composer] editor card has no 1px #3d4654 border visible at the bottom radius; page card is 342px wide from x=14 with 16px side gap; matches mock x=14 closely (source: eyes)
- [composer] enabled Send is a bright #6cb4ff filled square (radius 12, 44px) with a dark arrow, no opacity; mock shows it dimmed (opacity .4) even with text; minor (source: eyes)
- [session-header] model name white (mock #a3acba); the mock row has the expand button hidden (only "..."), page matches (source: eyes)
- [session-header] row text "Sonnet · 120K · ≈$1.84" differs only by fixture data (source: look.tsv)

## safe-area (370px, composer-states; Design page `composer-idle`)
Status: compared (no iOS safe-area inset exists in desktop Chromium, so only the idle-bottom gap is measurable)
Screenshots: audD/safe-area-page.png, audD/safe-area-mock.png
- [composer] card bottom at y=782 of an 800px viewport (18px gap: `padding-bottom calc(12px + env(safe-area-inset-bottom))` in ComposerCard.tsx) -> the mock reserves ~32px incl. the home-indicator bar; on a real iPhone the inset would add to the 12px, but the card currently has no bottom radius clip / box look correct only if the inset is applied (source: eyes, source code)
- [composer] mock dashed orange outline (guide, mock-only) not applicable (source: look.tsv)
- [composer] card is flush to the left/right with 12px (x=12, w=346) vs mock 344 at x=14: 2px wider (source: look.tsv)
- [composer] when the note is open ("Add a note" clicked) the send button jumps next to the paperclip (x=74..118) instead of staying right-aligned (x=304) (source: eyes, note-open.png / expanded-editor flow)
- [composer] note placeholder on the Design page "Message the agent. It sends when the agent is idle." vs mock "Add a note" (source: eyes)

## desktop-working (760px, next-prompt)
Status: compared (chat page `Claude Code`, a message queued by typing and pressing Send)
Screenshots: audD/desktop-working-page.png, audD/desktop-working-mock.png
- [queued-strip] 718x58 at x=21, radius 14 -> 704x60 at x=28, radius 8, uppercase "NEXT PROMPT sends when the agent is idle" label, no thumbnail (no image queued in this run), bg .16 vs .12 (source: look.tsv)
- [working-card] ORDER: mock stacks queued strip, working card, composer. Page stacks working card (x=16, w=728, y=428) ABOVE the queued strip (x=28, w=704) above the composer (x=28, w=704). The working card is 24px wider than the other two and misaligned (source: eyes, look.tsv)
- [working-card] 718x50 blue "Working: Resolve tickets..." + Stop pill -> 728x47 grey-ring card "Working" without the task name and with no Stop pill; Interrupt moved into the composer bottom row (outlined "Interrupt" pill next to Send) (source: look.tsv, eyes)
- [composer] 718x115 -> 704x215; model row reads "Sonnet · medium" (no ring/cost), 13px; divider above bottom row; paperclip + Interrupt + Send in the bottom row (mock: Send only) (source: look.tsv, eyes)
- [session-header] page header on desktop shows avatar + "Claude Code / Chat · demo" and a "Working" tag + path row ("/private/tmp/.../repo") under it; the mock header is just "Upload retry / Design · gx · Working" (source: eyes)

## Cross-state patterns
- The chat page nests the working card INSIDE the composer: one outer box (radius 16, inset 1px shadow #252c36, not a real border) holding a conic-gradient ring card (padding 1px, radius 12) with an inner box (radius 11) plus the prompt box. Mock has two sibling cards. The focused composer draws one blue ring (1px inset + 3px halo) around both.
- Working card: "Working" + hand icon "Interrupt", 70px tall, no "N running", no elapsed time, no "Working: <task>" text, no "■ Stop" pill, no chevron; mock is one line, 50px, blue fill rgba(108,180,255,.16) + 1px #6cb4ff border, radius 14. With background tasks it is expanded by default (243px) instead of collapsed.
- Composer card: radius 16 on the outer but the prompt box is square and its model row has radius 16/16/0/0, so square corners poke out; card sits flush at the bottom of the viewport (no gap, no home-indicator room); border is an inset shadow (#252c36) instead of a 1px #3d4654 border.
- Divider: the prompt box bottom row has border-top 1px #252c36 on the chat page (mock has none); the model row also has a divider but in #252c36 not #3d4654.
- Bottom row: ~69px (14px top padding) vs mock ~44px content; paperclip is always shown next to Send (mock: thumbnail replaces attach).
- Send disabled: outlined dark button (bg #141920, border #3d4654, white arrow, opacity .5), mock is muted filled blue (#6cb4ff, dark #0a0d11 arrow, opacity .4). The Design page has the filled blue version (opacity .5).
- Model name white (rgb 255,255,255) in the header row, mock #a3acba; header row font 13/16px vs 14px; buttons 28px vs 32px.
- Queued strip: radius 8 vs 14, pad 8/12 vs 6/6/6/8, no 8px bottom margin on the element, label "NEXT PROMPT sends when the agent is idle" (amber caps) vs "Next prompt · Auto-advance may go first" (white bold), preview wraps and strip grows to 101-124px vs one-line 58px, red solid thumbnail (fixture) with no border vs dark 36px thumbnail with 1px border radius 10.
- Placeholder: "Message" in working state vs mock "Sends when the agent is idle" (chat) / "Add a note" (Design); Design page open-note placeholder "Message the agent. It sends when the agent is idle.".
- Design page is far closer to the mock (separate blue strip + Stop pill, no divider, filled Send) but renders TWO working cards (grey "Working: ..." line plus blue "The agent is working" strip) and the question rounds still use the old full-page panel rather than the in-card sheet.
- Fixture caveats: the working fixtures lack usage (no ring/cost), the long model label shows as "Sonnet", and Design-chat sessions in bg-progress / codex-blocked start with "Composer off" (gx is driving), which needs "Turn on" then "Turn on composer".
