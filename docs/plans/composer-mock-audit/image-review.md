# image-review
Screenshot dir: /private/tmp/claude-501/s/976074840478/scratchpad/audit/audB/ (page-*.png = app, *-mock.png = mock; look output in look-<state>/look.tsv).
Notes on method: composer states reached with real file upload (3 copies of a 1600x4800 PNG), failed upload by a page.route that returns 500 for one POST /v1/sessions/images. The page at 370px. The composer in the app has the blue focus ring only because the textarea was focused by my fill; the mock composer is unfocused. The mock is shown inside a rounded phone frame (28px radius, 1px border); the viewer "box 368x638" mock numbers are that frame, not an app difference.
Data caveat: `composer-states` sessions have no "Upload retry" title, so header text/model costs differ by data only (ignored). The `next-prompt` queued strip shows a badge "9" because I queued 3 images three times (my reruns), not an app bug.

## composer-images (370px, composer-states)
Status: compared
Screenshots: audB/page-composer-images.png, audB/page-composer-images-composer.png; audB/composer-images-mock.png, audB/composer-images-composer-mock.png
- [composer] outer card: mock one 344x174 card, 1px solid #3d4654 border, 16px radius, no shadow -> page 346x192: an outer wrapper (radius 16, no border, bg #141920) wraps an inner square div (radius 0) holding the head (radius 16/0 square bottom); no 1px border on the card (border 0px). Double wrapped. (source: look.tsv border/radius, eyes, DOM probe)
- [composer] focus: mock none (and its focus state is border-colour change + 3px 22% glow) -> page when focused: `box-shadow: inset 0 0 0 1px #6cb4ff, 0 0 0 3px rgba(108,180,255,.22)` on the OUTER wrapper, which is the "blue ring" the person sees (source: look.tsv box-shadow)
- [composer] gap: normal -> 8px; child-count 3 (head, body, bar) -> 1 (one wrapper) (source: look.tsv)
- [session-header/head] mock head has 1px bottom border (--line) only, same bg as card -> page head 45px tall, bg rgba(255,255,255,.03) (lighter than card), 1px bottom border rgb(37,44,54), top radius 16 (source: eyes + probe)
- [divider] mock: no line between text and bottom row -> page: 1px solid rgb(37,44,54) top border on the bar wrapper (div at y=713, 69px tall) = the divider line (source: probe, eyes)
- [bar] mock bar = padding 14px 10px 10px (--bt 14/--bs 10), ~60px incl. 44px controls -> page bar 69px tall (1px border + 14/10 padding + 44 controls) and an empty 10px status strip (padding 4/12/6) between text and bar even when there is no message. Page composer total 192 vs mock 174 (source: look.tsv box, probe)
- [attach icon] mock: thumbnail REPLACES the attach icon (thumb at x=26) -> page shows the paperclip "Add image" button (44px, x=22) AND the thumbnail (x=70) side by side (source: look.tsv image-badge box-x 26 vs 70, eyes)
- [image-badge] mock thumb bg = gradient placeholder, radius 12 (22 in one rule), count badge b: bg #6cb4ff, 600 weight, 14px -> page: 44x44, radius 12, bg = first image, border 1px #3d4654, badge ok bottom-right but badge text font-size 16px / weight 400 (mock 14px/600), gap normal vs 4px, child-count 1 vs 2 (source: look.tsv)
- [model/usage text] mock "Sonnet" muted (--dim #a3acba) -> page "Sonnet" span is rgb(255,255,255) 13px, bright white (source: probe3). (cost text is correct #a3acba.)
- [head icons] 03 mock head has no expand or menu icons; 07 mock (images-three) has expand + ⋯ -> page shows both icons (28px, 8px radius). Matches 07, differs from 03 mock. Mock itself is inconsistent here.
- [send] enabled: mock 44px, 12px radius, bg #6cb4ff, small bold ↑ -> page 44x44, radius 12, bg #6cb4ff, larger 20px thin arrow icon. Matches closely (source: eyes)
- [placeholder] mock text area shows text (draft) -> page fine; with empty text placeholder is "Message" (ok for idle).
- [bottom] page card bottom: inner square header/footer edges poke at the rounded corners (outer radius 16 with inner square div) (source: eyes + probe)

## composer-images-failed (370px, composer-states)
Status: compared
Screenshots: audB/page-composer-images-failed.png, audB/page-composer-images-failed-composer.png; audB/composer-images-failed-mock.png, audB/composer-images-failed-composer-mock.png
- all differences of composer-images apply (double wrap, divider, attach+thumb, bright model, 192px vs 174px; now 213px because of the error line)
- [image-badge] red border + red "!" badge: mock border red, badge bg tone-paused-fg, "!" -> page border 1px solid rgb(255,112,102) and "!" badge red: matches (source: probe, eyes). Badge text font 16px/400 vs 14px/600 (look.tsv).
- [error line] 03 mock composer-images-failed shows NO message line -> page adds a red line "1 image failed. Remove it or retry before sending." (07 mock has one, see image-upload-failed).
- [send] disabled while a failed image exists: mock (07) send stays enabled-looking filled blue (disabled style is `.send.dis{opacity:.4}` on the filled blue button) -> page: bg rgb(20,25,32), 1px solid rgb(61,70,84), opacity .5, white arrow = dark outlined (source: probe2 + eyes)

## composer-last-removed (370px, composer-states)
Status: compared (removed the only image through viewer trash)
Screenshots: audB/page-composer-last-removed.png, audB/page-last-removed-a.png; audB/composer-last-removed-mock.png
- [toast] mock white pill "Image removed   Undo" (Undo bold, underlined) over the top of the composer -> page matches: white pill, "Image removed", underlined bold "Undo", covers the head (source: eyes). Text ~13px vs mock ~14px (eyes, minor).
- [attach icon] mock shows an emoji-like picture glyph at left -> page shows the paperclip icon (spec says "attach icon back": fine)
- [composer] same structural diffs as composer-images (look.tsv: box 346x192 vs 344x174, child-count 1 vs 3, gap 8px vs normal, box-shadow inset 1px rgb(37,44,54) vs none, i.e. the outer wrapper draws the 1px line as an inset shadow instead of a border)
- [send] page send is enabled blue: matches.

## viewer-fit-long (370px, composer-states)
Status: compared (opened by the composer thumbnail "Review images")
Screenshots: audB/page-viewer-fit-long.png; audB/viewer-fit-long-mock.png, audB/viewer-fit-long-viewer-mock.png
- [viewer] mock sits in a framed phone; page is a full-viewport overlay 370x800 at y=0 (fine). child-count 3 (header, stage, hint/filmstrip?) vs 6 (source: look.tsv)
- [title] mock: "Settings screenshot.png" over "Image 1 of 3" (two lines, centered, white file name) -> page: only "Image 1 of 3"; the file name is missing because the composer viewer is not given a name (ImageViewer `name` prop unused by the composer) (source: look.tsv text, eyes)
- [hint] mock caption under the image "Drag to pan · pinch or double-tap to zoom · ← → switch" -> page: no hint caption at all (source: eyes, rg in ViewerParts/ImageViewer)
- [remove] mock part `remove` (trash, dim grey, top right) -> page has a trash icon but it has no `data-mock-part="remove"`; it is bright white outline (mock dim grey) (source: look.tsv missing, eyes)
- [add-image] mock part `add-image` (dashed 44px tile with "+") -> page has the tile in the filmstrip but no `data-mock-part="add-image"` (source: look.tsv missing)
- [filmstrip] mock border-top 1px rgba(255,255,255,.12), y=589 (inside frame) -> page border-top 1px rgba(255,255,255,.08) (source: look.tsv)
- [next/prev button] mock 44px grey semi-transparent circle with white "›" -> page 44px navy/dark circle with smaller "›" (eyes, minor)
- [Fit pill] matches (border pill, bold "Fit")

## viewer-100 (370px, composer-states)
Status: compared (Fit button toggled to 100%)
Screenshots: audB/page-viewer-100.png; audB/viewer-100-mock.png
- [Fit toggle] label changes to "100%": matches mock.
- same differences as viewer-fit-long: missing file name, missing hint caption, `remove` and `add-image` parts unmarked, filmstrip border 0.08 vs 0.12.
- (The test image is solid blue so pan/readability could not be judged.)

## viewer-failed (370px, composer-states)
Status: compared (second upload forced to fail, viewer on image 2)
Screenshots: audB/page-viewer-failed.png; audB/viewer-failed-mock.png
- [banner] mock text "Upload failed. This image is not sent yet." with Retry and Remove pill buttons, red rounded border, transparent bg -> page "Upload failed" only (shorter text), red border box with a black (#000-ish) fill, Retry/Remove buttons present (source: look.tsv text, eyes)
- [stage] mock shows a dimmed preview of the failed image -> page stage is empty dark (no local preview kept for a failed upload); filmstrip tile 2 is dark with a red 2px outline, mock tile shows the dim image with red outline (eyes)
- [focus ring] page viewer has box-shadow `0 0 0 2px #0a0d11, 0 0 0 4px #6cb4ff` (focus ring on the viewer root) when focused; mock none (source: look.tsv box-shadow)
- [title] file name missing ("Image 2 of 3" only vs "Chart.png / Image 2 of 3") (source: look.tsv text)
- `remove`, `add-image` parts unmarked; hint caption missing (same as above)

## queued-read-only (370px, next-prompt)
Status: compared (queued a Next prompt with images in the working chat)
Screenshots: audB/page-queued-read-only.png, audB/page-working-composer-images.png; audB/queued-read-only-mock.png, audB/queued-read-only-queued-message-mock.png
- [queued-message / image-badge] parts missing: page strip is `data-mock-part="queued-strip"`, not `queued-message`, and the thumbnail has no `image-badge` part (source: look.tsv missing)
- [strip look] mock: neutral dashed 1px border, radius ~16, "Queued" bold title + "Sent when the agent is free. Images open read-only." + Edit button -> page: amber strip (bg rgba(242,184,69,.16), solid 1px amber border, radius 8), label "NEXT PROMPT sends when the agent is idle" in amber caps, the queued text, Edit and an extra ✕ Cancel button (source: probe4, eyes)
- [thumbnail] mock 44px rounded thumb with count badge, opens the read-only viewer -> page ~36px square thumb with badge, it is a `div role=img aria-label="Images"` (not a button); clicking does nothing, so the read-only viewer is NOT reachable from the queued strip (source: elementFromPoint, click test)
- [working card] below the strip, "Working   Interrupt" two-line-high card is wrapped with the composer in one blue ring; mock 03 state shows no working card (eyes, known problem confirmed)
- [composer] same structural problems as composer-images; placeholder "Message" while working (mock 08 says "Sends when the agent is idle"), send "Send next" disabled = dark outlined (source: probe, eyes)

## viewer-read-only (370px, next-prompt)
Status: compared via sent history (clicked a grid image in a sent message of an idle chat), because the queued strip thumbnail opens no viewer
Screenshots: audB/page-viewer-read-only.png; audB/viewer-read-only-mock.png
- [title] mock "Chart.png / Image 2 of 3 · read only" -> page "Image 2 of 10" (no file name, no "· read only") (source: look.tsv text)
- [remove, add-image] correctly absent in read-only: matches.
- [filmstrip] 6 tiles visible of 10, border-top .08 vs .12 (source: look.tsv)
- [focus ring] viewer root focus ring `0 0 0 2px #0a0d11, 0 0 0 4px #6cb4ff` vs none (source: look.tsv)
- [hint] mock has none here either: matches.

## images-three (07, 370px, composer-states, Design composer turned on)
Status: compared (Design "composer-idle", "Turn on" -> "Turn on composer", then 3 images)
Screenshots: audB/page-images-three.png, audB/page-images-three-composer.png; audB/images-three-mock.png, audB/images-three-composer-mock.png
- [composer] box 346x192 vs mock 344x233; the mock textarea is `.tall` 112px high, page textarea 68px (source: look.tsv, probe3)
- [session-header] mock 342x45 at x=14, border-bottom 1px rgb(61,70,84), radius 0, plain row -> page 346x45 at x=12, border-bottom rgb(37,44,54), radius 16/16/0/0, one child container (source: look.tsv)
- [model] "Sonnet" white (255,255,255) vs mock dim (163,172,186) (source: probe3)
- [context] mock "128K" with amber ring, page "120K" amber ring: matches in style (data differs)
- [image-badge] mock gradient placeholder, 44px at x=24 -> page photo thumbnail at x=70 next to a paperclip at x=22 (attach + thumb together), badge font 16/400 vs 14/600
- [divider] same 1px divider above the bar; [double wrap] same; [focus ring] same as composer-images.
- [text padding] textarea padding 10px 12px (mock padding 10px 0 with margin-left -6/padding-left 6 = same 6px? page text at x=24 vs mock x=26): roughly equal, top padding is present here (10px): the "no top padding" problem is NOT visible in this state.

## image-upload-failed (07, 370px, composer-states, Design composer turned on)
Status: compared
Screenshots: audB/page-image-upload-failed.png, audB/page-image-upload-failed-composer.png; audB/image-upload-failed-mock.png, audB/image-upload-failed-composer-mock.png
- [error line] mock: rounded (10px) box inside the card, margin 6px 12px 0, padding 8px 10px, red text on 10% red tint, 14px, wraps to 2 lines, text "1 image failed to upload. Retry or remove it to send." -> page: plain red 13px text, NO background, NO padding or margin (text starts at x=0 of the card, touching the left edge), one line, text "1 image failed. Remove it or retry before sending." (source: look.tsv text, eyes)
- [image-badge] mock border red, "!" badge red: page border 1px rgb(255,112,102) and red "!" badge: matches; thumb is dark/gradient in mock vs real image in page (data).
- [send] mock enabled-looking filled blue -> page dark outlined disabled, opacity .5 (probe2)
- [composer] box 346x213 vs mock; divider, double wrap, attach+thumb, white model: same as images-three.

## Cross-state patterns
- Card is double wrapped: outer wrapper (radius 16, no border, focus ring drawn on it) around an inner square div; mock is one 1px-bordered 16px-radius card (all composer states). Confirms known problems.
- 1px divider between text and bottom row (border-top on the bar wrapper) and a 1px divider under the head; the mock has only the head border. Bar is 69px (+10px empty status strip) vs mock ~60px.
- Attach paperclip and the image thumbnail are shown together (thumb at x=70, attach at x=22); mock thumb replaces attach and sits at x=24-26.
- Model name is pure white (#fff) in the head; mock uses dim #a3acba. Cost is already dim.
- Disabled Send is dark with a 1px border (opacity .5); mock disabled = same filled blue at opacity .4 (and failed/with images the mock Send is blue).
- Focus puts a blue ring (inset 1px + 3px glow) on the OUTER wrapper; the mock puts a blue border and head underline on the one card.
- Image badge count text is 16px/400; mock 14px/600.
- Viewer: the file name is never shown (composer and history do not pass it), no "· read only" suffix, no hint caption, `remove` and `add-image` have no data-mock-part, filmstrip border .08 vs .12, focus ring on viewer root, failed banner text is shortened ("Upload failed").
- Failed-upload error line in the composer is unstyled plain red text with no padding and different wording than the mock.
- Queued strip: amber solid strip with "NEXT PROMPT" and a Cancel button, not the neutral dashed "Queued" strip; its thumbnail is not a button, so the queued read-only viewer cannot be opened (spec says it should).
- Working card ("Working / Interrupt", two lines, sharing the blue ring with the composer) and placeholder "Message" while working confirmed in next-prompt.
