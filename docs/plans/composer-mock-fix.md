# Composer mock fix

The full audit of gx:unified-composer: 58 mock states compared with the running app on `main`
(31d4e03ad). 46 compared, 12 not reachable. Raw reports per group are in
[composer-mock-audit/](composer-mock-audit/) (`gx mock look` rows plus a side-by-side screenshot read).

Where the app and a mock differ in a computed style, the mock wins (spec rule).

## Key finding

On `main` the **old** working card (slice 4 is not merged: its branch
`ralph-loop/unified-composer-impl-4-item-37r` is 29 commits ahead) is rendered **inside** the new
composer box. That is why one blue ring wraps both, and why the card looks broken. Slice 4 rebuilds
the card, so the card's own look is fixed on its branch, but its placement inside the composer is a
`main` bug.

## A. Composer card shell (slice 3, on main) — fix now

Every composer state, Chat and Design:

- [x] One card: drop the outer wrapper. Real `1px #3d4654` border (today an inset `#252c36` shadow the
      inner box hides), `overflow: hidden`, mock radius on all 4 corners. No hand-set 16/16/0/0 radius
      on the header band, no square inner box poking past the corners.
- [x] Focus ring on the card itself (blue border + head underline), not a halo on a wrapper.
- [x] Remove the 1px divider above the bottom row. Header divider colour `#3d4654`, not `#252c36`.
- [x] Remove the empty 10px helper row under the bottom row.
- [x] Bottom row spacing 14 top / 10 sides and bottom. Attach button 32px (today 44px).
- [x] Thumbnail replaces attach when images exist, at x≈24 (today both show, thumb at x=70).
- [x] Textarea: 44px tall (112px on focus), padding `10px 0`, body padding `6px 12px 0` (today 68px,
      `10px 12px`).
- [x] Header band: 14px font (today 16px), model name dim `#a3acba` (today `#fff`), buttons 32px
      (today 28px), gap 0.
- [x] Disabled Send: the same filled blue `#6cb4ff`, dark arrow, opacity .4 (today dark outlined, .5).
- [x] Send shape: mock 08 shows a 44px circle, mocks 03/07 and the spec a 44px rounded square.
      **Decided: the 44px rounded square (spec, 03, 07).**
- [x] Placeholder while the agent works: "Sends when the agent is idle" (today "Message").
- [x] Gap below the card for the home indicator (today flush with the viewport bottom).
- [x] Image badge count 14px/600 (today 16px/400).
- [x] Failed-upload error line: tinted, padded, mock wording (today plain red text touching the edge).

## B. Stack placement (main)

- [x] Working card is a sibling above the composer with an 8px gap, not a child of it. Check the
      Design page too: it renders two working cards (a grey "Working: …" line and a blue strip).
- [ ] Expanded editor leaves a duplicate composer part mounted (Design page).
- [ ] With the note open on Design, Send jumps next to the paperclip.

## C. Design composer (slice 3, on main)

- [x] Idle Design shows the one-row "Add a note" composer, not the tall Chat textarea.
- [x] Design sessions open as "Composer off / Turn on": check whether that is intended (mock shows the
      composer on).

## D. Image viewer (slice 2, on main)

- [x] Show the file name, with "· read only" for read-only images. (Name only in the composer viewer; sent history needs ChatCore, a slice 4 file.)
- [x] Hint caption "Drag to pan…".
- [x] `data-mock-part` on `remove` and `add-image`.
- [x] Filmstrip border opacity .12 (today .08). No focus ring on the viewer root.
- [x] Failed banner full text (today only "Upload failed").
- [x] Queued thumbnail is a button that opens the read-only viewer (today a plain `role=img`). After slice 4: NextPromptStrip is a slice 4 file.

## E. Slice 4 branch (unmerged) — check there before it merges

Seen on `main` with the old code, so recheck each on the slice-4 branch first:

- [x] Working card: one line, 50px, blue tint + 1px `#6cb4ff` border, radius 14, "■ Stop" pill,
      elapsed time, chevron; amber/red themes; robot/terminal icons, "Stopped" rows, "N done" fold;
      collapsed by default with background tasks; "Stop the agent?" with Keep working / Stop.
- [ ] Queued strip: radius 14, one line 58px, "Next prompt · Auto-advance may go first", 36px
      bordered thumbnail, part name `queued-message`; order above the working card at 760px.
- [x] Countdown strip: separate amber pill above the composer; "Countdown stopped" notice.
- [ ] Delivery-uncertain card (red tint, mock copy), crashed-session card, one-line "Messages are off…".
- [ ] Approval sheet and Design round inside the card with "Send answers" (today the old Questions
      panel). Blocked banner: one white "Show screen" button.

## F. Slice 5 (not started) — no action now

Model switcher popover and sheet, send-refused line, held queue strip, draft page layout (stacked
selects), composer-based New chat sheet, locked composer layout.

## G. Fixture gaps (block future mock checks)

- [x] `composer-states` lacks refused-send, delivery-uncertain, failed, held-queue, waiting and
      failed-card sessions. (Refused send has no stored state: recipe in CATALOG.md.)
- [x] Usage chips missing on several sessions; long model label shows "Sonnet".
- [x] `draft-history` adds a "Migration blocked" banner that shifts the page.
      (Kept: it seeds the Fix agent that draft-history.e2e.ts needs.)

## Round 2 (after slice 4 merged, 7df9c6094)

Re-audit reports: `composer-mock-audit/` was rerun on the slice 4 code (scratchpad copies). Fixed in this round:

- [x] Card: real 1px `border` colour, 16px radius, focus turns the border blue plus the halo. No
      `overflow: hidden` on purpose: the command menu opens above the card. The bare text box is
      transparent instead and the header band rounds its own top corners (15px).
- [x] Header band 14px, model name and header icons dim, buttons 32px, divider `border`.
- [x] Text box 44px empty and blurred, 112px focused or filled, 6px under the band.
- [x] No empty note row; attach is the 32px plain paperclip; the thumbnail replaces it.
- [x] Plain Send and Send next: filled 44px rounded squares, disabled at .4.
- [x] Failed-image line: the boxed red line above the row, mock copy.
- [x] Locked and crashed composers: dimmed header band, then one line (mock `lockd`).
- [x] Working card: blue tint, blue spinner, mono 12px label and time, chevron down, Stop the
      32px outlined pill.
- [x] Stop confirm: mock copy, no divider, 36px buttons, 14px corners.
- [x] Red failure banner: 10% tint, 14px corners, 14px text.

Left, with why:

- [ ] Crash banner title "Agent crashed" (mock "The session stopped"): the label comes from the
      server (`server/sessions/chat/failure.go`), shared with other pages.
- [ ] Delivery-uncertain copy: the server's reason text, not the mock's sample sentence.
- [ ] Queued strip: mock 03 shows the dashed "Queued" card (built), mock 07 an amber one-line
      "Next prompt" strip. The mocks disagree; slice 4 built 03.
- [ ] Waiting card in the Questions view says "Waiting for you": deliberate (the sheet already
      shows the question); in the Chat view it shows the first line and Answer.
- [ ] Countdown-stopped notice, model switcher, held queue, keyboard-open collapse: slice 5.
- [ ] Radius and raw-style guards fail on main already (slice 4 hand-writes the mock's 10/14/16px
      radii); this round adds 3 more. Needs radius tokens for the mock's sizes.

## Notes for after slice 4

- The long-model-320 mock shows "Claude Sonnet 4.5 (1M context) · extended thinking", but story 1
  and `FooterLine` shorten every `claude-` id to its family ("Sonnet"). Decide which wins.
- "Composer off" on Design sessions is product behaviour (`useComposerUnlock`), not a fixture default.
