# state-changes-idle
Page PNGs: /private/tmp/claude-501/s/976074840478/scratchpad/audit/audC/page/<state>.png. Mock PNGs: .../audC/mock/<state>-mock.png (and -composer-/-session-header- parts). look.tsv: .../audC/look/<state>/look.tsv.
Common look.tsv diffs on the composer part (repeat in every composer state below, listed once here as [C]):
- [C1] composer border: mock 1px solid #3d4654 (rgb 61,70,84) -> page 0px border plus `box-shadow: inset 0 0 0 1px rgb(37,44,54)` (darker, #252c36). Page box is 346 wide at x=12, mock 344 at x=13 (the mock's 1px border).
- [C2] composer `overflow`: mock `hidden` (clips children to the 16px radius) -> page `visible`. Radius is 16px on both. The page's inner prompt-box (bg rgb 20,25,32, radius 0) and the bottom row are therefore square and not clipped; only the header band has a hand-set `16 16 0 0` radius. (source: eyes + computed style)
- [C3] composer layout: mock flex column, `gap normal`, 3 children (header, body, bar) -> page `gap 8px`, 1 child (wrapper div > prompt-box > 4 divs; extra wrapper divs css-16p2oxl and prompt-box). (look.tsv)
- [C4] session-header: mock font-size 14px (sm), `gap 0`, 8 children (model, dot, ctx, cost, expand, menu...), radius 0, border colour #3d4654 -> page font-size 16px, gap normal, 1 child (plus 4-5 nested divs), radius 16/16/0/0, border-bottom rgb(37,44,54). Header x=12 vs 14. (look.tsv)
- [C5] model name: mock dim (--chakra-colors-text-dim) -> page rgb(255,255,255) bright white, 13-15px. (eyes + computed style)
- [C6] header buttons: mock min 32x32, `.hb` padding 0 6px -> page expand/menu buttons 28x28.
- [C7] bottom row, any non-single-row state with a textarea: mock `.bar` has no divider, padding 16/12/12 (--bt/--bs), plain Attach button 32px wide, Send 44x44 radius 12, filled muted blue when disabled (opacity .4 on blue) -> page has a `1px solid rgb(37,44,54)` top border divider on the row (row 69px tall), attach button 44x44 (not 32), disabled Send is 44x44 with bg rgb(20,25,32), 1px solid rgb(61,70,84) outline, opacity 0.5, white arrow (dark outlined, not muted blue). A 10px empty helper row (pad 4px 12px 6px) sits between textarea and the row. (computed style + eyes)
- [C8] textarea: mock body padding `6px 12px 0`, textarea 44px high (112 when focused / fill), padding `10px 0` -> page textarea 68px high, padding `10px 12px` (so text has 10px top pad, but extra 12px left pad, and total 68px not 44/112). Placeholder is "Message" in both. (computed style)
- [C9] header strip chips: mock shows `Sonnet · ◔128K · ≈$1.84` and the menu "⋯" in every state; page shows only the model name (+ expand, menu) when the session has no usage reading (fix chat, delivery, failed sessions: fixture data, not a UI bug) and "120K" instead of "128K" (fixture data).

## fix-chat-idle (370px, composer-states)
Status: compared (fix chat = session "fix chat"; scenario has no tokens/cost for it, so usage chips are absent; mock expects them)
Screenshots: audC/page/fix-chat-idle.png, audC/mock/fix-chat-idle-mock.png
- [composer] mock 344x233 at y523 -> page 346x192 at y590 (page card is shorter: textarea 68px + row 69px vs mock fill) (look.tsv)
- [composer] [C1] [C2] [C3] apply (look.tsv, eyes)
- [session-header] mock text `Sonnet · 128K · ≈$1.84` + expand + menu -> page `Sonnet` + expand only; no "More actions"/composer menu "⋯" is shown here (mock shows ⋯ even for Fix chat) (look.tsv child-count/text, eyes)
- [session-header] [C4] [C5] [C6] apply
- [bottom row] [C7] [C8] apply: divider line above the row, attach 44px, disabled Send dark-outlined (eyes)
- [page header] mock "Upload retry / Chat · gx · Idle" inside the phone frame (n/a); page header is the app header "fix chat / Chat · demo · Idle" with a green status dot and "…". Not part of composer.

## chat-draft (370px, chat-draft)
Status: compared (page #/chat-drafts/<id>; draft data is "worktree-draft", Opus max)
Screenshots: audC/page/chat-draft.png, audC/mock/chat-draft-mock.png
- [composer] mock 344x536.6 at x13,y219 margin 0 -> page 338x670 at x16,y112, margin 12px 0 (look.tsv). Page card is inset 16px (mock 13px), and spans the whole page height.
- [composer] [C1] [C3] apply. Page border looks visible and corners rounded in this layout (card is its own bordered box here).
- [session-header] mock `Sonnet · High` + menu (no expand) -> page `Claude Opus · max ▾` (clickable model chip with a caret) + menu "…" (look.tsv text). [C4] [C5] apply.
- [layout] mock stacked: title block "Chat draft / Chat · gx · Draft", then `gx / Project` select (full-width rounded row), then `Worktree: new` select (full-width rounded row), then composer. Page: header "worktree-dr…" truncated title with draft icon, pencil and a clock (History) button, then ONE row holding `demo ▾ / worktree-draft-e ▾` side by side (two small selects), then composer. (eyes)
- [textarea] mock "Keep the screenshots…" text with 6px top gap -> page "Brief of the worktree draft" (fixture text). Page row: attach icon + blue "Start chat" 101x44 pill, no divider visible in the filled state but the row has top border from [C7]? (not seen here: row sits flush bottom). Send is enabled blue like the mock. (eyes)
- [text] mock page title "Chat draft" -> page shows the draft's name instead.

## new-chat-sheet (370px, chat-draft)
Status: compared / different feature. The mock shows the new chat as a full-page draft: title "New chat", `gx / Project` select, `Worktree: current` select, `Title (optional)` field, then a composer card (model chip `Sonnet · High`, expand + ⋯, big textarea, attach, `Start chat`).
Screenshots: audC/page/new-chat-sheet.png, audC/mock/new-chat-sheet-mock.png
- [composer] part present in mock -> absent on page (look.tsv: composer missing, session-header missing)
- [sheet] the app's "New chat" button (#/agents) opens a bottom sheet "NEW CHAT": Project select, Worktree select (`Project root`), Title with helper "Left blank, gx names the chat.", Harness select (Claude), Tier select (`Worker (Claude Sonnet)`), `First prompt · optional` plain textarea, `Cancel` and green `Create chat` buttons. No composer card, no model chip with effort, no attach icon, no Start chat button (green Create chat instead of blue). (eyes)
- The title field is a "Title" input with label, mock is a placeholder-only field. Slice 5 (launch picker, full-page drafts) is unmerged, so this is expected missing.

## draft-design (370px, draft-history)
Status: compared (page #/drafts/<id>; the scenario also raises a "Migration blocked" red banner at the top of the page, a fixture artifact that pushes the card down)
Screenshots: audC/page/draft-design.png, audC/mock/draft-design-mock.png
- [composer] mock 344x536.6 at x13,y219 -> page 338x491 at x16,y291 (look.tsv); margin 12px 0. [C1] [C3] apply.
- [session-header] text `Sonnet · High` -> `Claude Opus · high ▾` (look.tsv); [C4] [C5] apply. Mock band has ⋯ only (no expand); page the same.
- [layout] mock stacked: title "Design draft / Design · gx · Draft", `gx / Project` select row, then slug input `upload-retry` as a second full-width row, then composer. Page: draft icon, truncated title "history-dr…" with pencil and a History clock button, then one row `demo ▾ (blue text, blue-filled select) / history-draft`. (eyes)
- [bottom row] mock `Start design` blue pill with muted padding; page `Start design` blue pill 44px tall; attach icon at left in both. (eyes)

## idle-design-condensed (370px, composer-states, #/d/demo:composer-idle)
Status: compared
Screenshots: audC/page/idle-design-condensed.png, audC/mock/idle-design-condensed-mock.png
- [composer] mock 344x115 -> page 346x113 (close). [C1] [C2] [C3] apply (look.tsv).
- [composer] row content matches: `Add a note` plain button (274x44) + Send 44x44 radius 12 blue (look: ok). Page row has no divider here (single-row layout), padding 14/10/10 (68px tall) vs mock 66px. (computed + eyes)
- [session-header] chips match visually (Sonnet · ◔120K · ≈$1.84 amber ring) but see [C4] [C5] [C6] (120K vs 128K is fixture data).
- [page chrome] extra: page header shows a 0% ring with a pencil badge and "Chart · confirm destination ▾" under the title; mock shows "Design · gx · Idle". Not composer.

## idle-design-continue (370px, composer-states, #/d/demo:composer-continue)
Status: compared
Screenshots: audC/page/idle-design-continue.png, audC/mock/idle-design-continue-mock.png
- [composer] same as idle-design-condensed. Row: `Add a note` plus `Continue →` blue pill (mock 99px, page ~108px wide, text bold). Look text matches apart from 120K/128K. [C1] [C2] [C3] [C4] [C5] (look.tsv, eyes).
- [Continue pill] mock radius ~12px light-blue `#6cb4ff`-ish with dark text -> page the same colour, 108x44; looks equivalent. (eyes)

## idle-design-countdown (370px, composer-states, #/d/demo:composer-countdown)
Status: compared (design has no usage reading: header shows `Opus` only; countdown shows 388s because the scenario delay is 10m, the mock shows 9s)
Screenshots: audC/page/idle-design-countdown.png, audC/mock/idle-design-countdown-mock.png
- [countdown-strip] mock: a separate amber-bordered pill (rounded, 1px amber outline) ABOVE the composer card, text `Continuing in 9s` amber + `Cancel` bordered button inside it -> page: part `countdown-strip` is absent (look.tsv missing). The countdown is a row INSIDE the composer card (between header band and Add-a-note row): amber `Continuing in 388s` text without its own border, `Cancel` button 77x38 with rounded border. So the card is taller (346x169 vs 344x115) and the strip is not a separate card. (look.tsv + eyes)
- [composer] [C1] [C2] [C3] apply. Text in composer includes the strip text (`Opus Continuing in 388s Cancel Add a note Continue`) while mock composer text is `Sonnet · 128K · ≈$1.84 Add a note Continue`. (look.tsv)
- [session-header] only model `Opus` (no ctx or cost chips) - fixture data. [C4] [C5].

## countdown-stopped-by-switch (370px, composer-states, #/d/demo:composer-notice)
Status: compared
Screenshots: audC/page/countdown-stopped-by-switch.png, audC/mock/countdown-stopped-by-switch-mock.png
- [countdown-notice] mock: amber line `Countdown stopped: you switched the model` above the card -> page: absent (look.tsv missing; the Design is idle with a Continue pill and no notice text anywhere). The fixture did switch the model (header shows `Fable`), so the notice is not rendered. (look.tsv + eyes)
- [composer] mock 344x115 at y662 -> page 346x113 at y669. [C1] [C2] [C3]. Text `Opus · 128K · ≈$1.84` -> `Fable` (no usage chips on this Design). [C4] [C5] (computed: model span rgb(255,255,255) 13px).

## model-switcher (370px, composer-states)
Status: not reachable. The header model is a plain `<span>` (not a button) in every composer header, so tapping it opens nothing; the composer menu (⋯) holds only History, Auto-advance and Auto-queue. Mock shows a popover above the card (Switch model list with check mark, Effort Low/Medium/High segmented, Harness row). Slice 5 is not merged. (A ModelPickerHost exists in webui/src/shell but is a separate chord-driven dialog; not checked.)
Screenshots: audC/mock/model-switcher-mock.png (mock only)

## model-switcher-sheet (370px, composer-states)
Status: not reachable. The mock needs a Starting Design with Codex v1 ("Codex v1 can't run this Design. Choose another model." red box) and no header model button. composer-states has no such session.
Screenshots: audC/mock/model-switcher-sheet-mock.png (mock only)

## send-refused (370px, composer-states)
Status: not reachable. No "Not sent: the agent refused the message. Your draft is kept." red line with Retry exists in webui/src (no match for "Not sent" / "agent refused"), and composer-states seeds no refused send. Mock shows a red-tinted line inside the card above the row, with Retry outlined red.
Screenshots: audC/mock/send-refused-mock.png (mock only)

## delivery-uncertain (370px, deliver-cards, chat "not-sent chat")
Status: compared (driven with `undecided` control + `gx agents prompt b08cc6 "/model opus"`; composer-states has no such session, so I used the deliver-cards scenario)
Screenshots: audC/page/delivery-uncertain.png, audC/mock/delivery-uncertain-mock.png
- [card] mock: compact card above the composer, coral/red 1px border and dark red-tinted bg (#2a1a1a-ish), title "May not have been sent" white bold 14px, one-line grey sentence "The agent may have missed your last message.", three small outlined buttons `Show screen`, `Copy`, `Dismiss` -> page: card with AMBER border and amber bold 18px title, 3-line body ("gx could not tell if /model opus ran. The agent's input still shows it. See the screen. gx does not resend: the command could run twice."), a boxed monospace command row `/model opus` with its own `Copy` button, then `Show screen` and `Dismiss` (no Copy in the button row). Card is ~180px tall vs mock ~105px. No tinted bg. (eyes)
- [composer] mock 344x233 -> page 346x192. [C1] [C2] [C3] [C4] [C5] [C7] [C8] apply (look.tsv). Header shows `Sonnet` only (no chips). Send disabled: dark, outlined, 50% opacity (mock muted blue). (look.tsv + eyes)

## session-failed (370px, deliver-cards, killed the fake claude of "unknown-command chat")
Status: compared (crashed session; page title "Exited")
Screenshots: audC/page/session-failed.png, audC/mock/session-failed-mock.png
- [card] mock: "The session stopped" white bold title, grey line "The process exited. Your history is kept.", buttons `Restore` (white filled) and `Restart` (outlined); coral border + dark red-tinted bg -> page: title "Agent crashed" in coral-red bold, only a `Restore` button (dark outlined, white text), red 1px border, no tinted bg, no description line, no `Restart`. (eyes)
- [composer] mock: one-line card: header band + a single row "Messages are off until the session is restored." (card 344x96) -> page: the full composer (textarea 68px with `Message` placeholder, attach, disabled Send) plus a small line "Exited. Restore it to send." inside; card 346x211.5 at y570 vs mock y660. (look.tsv: box 344x96 vs 346x211.5; text diff)
- [composer] [C1] [C2] [C3] [C4] [C5] [C7] [C8] apply.

## held-queue (370px, composer-states)
Status: not reachable. No "Held: the agent stopped" queued strip with Cancel / Edit / Send now exists in webui/src (no match for "Held" / "Send now"); queued-strip belongs to slice 4 (unmerged). The mock also shows a green "Stopped. The session stays open." line above the card.
Screenshots: audC/mock/held-queue-mock.png (mock only)

## held-queue-not-ready (370px, composer-states)
Status: not reachable (same reason: no Held strip, no green "Resuming. Send now returns when the session is ready." line).
Screenshots: audC/mock/held-queue-not-ready-mock.png (mock only)

## locked (370px, composer-states; Agents page of the gx-driven Design session "composer-idle", #/agents/<id>)
Status: compared (this is the closest page; the Design page (#/d/...) shows the normal composer, locked only on Agents)
Screenshots: audC/page/locked.png, audC/mock/locked-mock.png
- [session-header] mock: header band at the TOP of the card (`Sonnet · ◔128K · ≈$1.84` and menu ⋯, no expand, dimmed to 75%) -> page: part absent (look.tsv missing). The band is at the BOTTOM of the card, under a 1px divider, text `Sonnet · ◔120K · ≈$1.84` at small size, with no ⋯ menu. (look.tsv + eyes)
- [composer] mock 344x117: header, then one row: lock icon + "gx is driving this session. Turn on to type here." + outlined `Turn on` button -> page 346x120: top block has lock icon, bold "Composer off" + grey "gx is driving" (different copy, two lines) and an outlined `Turn on` (76x32), then the divider and the chips row. Card has a visible lighter border. (look.tsv text diff + eyes)
- [composer] [C1] [C2] [C3] apply.

## Cross-state patterns
- Card border: 1px #3d4654 border in the mock; page uses a 0-width border with an inset 1px shadow in the darker #252c36 (every state).
- Card `overflow: hidden` missing: inner prompt-box/bottom row are square and are not clipped by the 16px radius; the header band has a hand-set 16/16/0/0 radius instead (every composer state). Extra wrapper divs under [composer] (child-count 1 vs 3).
- Session-header: 16px font (mock 14px), gap normal (mock 0), model name bright white (mock dim), buttons 28px (mock 32px), border colour darker (every state).
- Bottom row (states with a textarea): 1px divider above the row (mock none), extra 10px helper row, attach button 44px (mock 32), disabled Send dark/outlined/0.5 opacity (mock muted blue), textarea 68px with padding 10px 12px (mock 44px, padding 10px 0, body padding 6px 12px 0).
- Strips/cards that the mock draws as separate cards above the composer are drawn inside it or restyled: countdown strip (inside), delivery card (amber, no tint, different copy and layout), crashed card (title/copy/buttons differ, composer not collapsed to one line).
- Missing features (slices 4/5): model switcher popover and sheet, send-refused line, held queue strip and its status lines, countdown-stopped notice, composer-based New chat sheet (app uses a form bottom sheet), draft pages put project/slug selects side by side and add title/pencil/History controls instead of the stacked title and selects.
- Fixture gaps: composer-states has no seeded refused-send, delivery, failed, held-queue or locked-on-Design-page sessions; usage chips are missing on the fix chat and the countdown/notice Designs; 120K vs 128K.
