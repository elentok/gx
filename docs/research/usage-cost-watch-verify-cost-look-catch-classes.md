# Look catch classes of verify (Nov 10 to Dec 7, 2026)

Question: what kinds of look defect did verify catch, so the ship gate of `gx:usage-cost-watch-verify-cost` can cover every kind?

Source: the 52 rows with `cat=L` in `docs/research/usage-cost-watch-verify-catches/catch-classes.tsv` on the branch `research/usage-cost-watch-verify-catches`. Each row is a ticket (or an inline commit, with a `#hash` suffix) that fixed a look difference verify found against a mock. I read each ticket body (`gx tickets show`) or commit, and gave it one primary class by what changed. Many tickets fix several kinds at once; the `Also` column lists the other classes in the same ticket. Six follow-ups share an address with an archived ticket (`gx:follow-ups/193, 646, 815, 1063, 1097, 1245`); the row shows the ticket that the archive's `original_address` points to. Classified by me alone, from the ticket text; no second reader.

## Classes

| Class | Code | Primary | Tickets touching it (primary plus also) | Helper can see it |
| --- | --- | --- | --- | --- |
| Gap or spacing (gap, padding, margin) | A | 2 | 3 | yes, spacing rows |
| Size (box height or width, font size) | B | 3 | 6 | yes, box and font size rows |
| Text or icon colour | C | 3 | 9 | yes, colour rows |
| Surface (background, border, radius, shadow, ring colour) | D | 5 | 12 | yes, if the helper reads background, border, radius, box-shadow, fill, stroke, outline and transform (the spec lists them; ring colour is an SVG stroke) |
| Text style (weight, font family, glyph) | E | 3 | 7 | yes, if the helper reads weight and font family (the spec lists them) |
| Text content | F | 2 | 10 | yes, text rows |
| Missing element | G | 8 | 9 | yes, a missing row for a hooked part; a "child count" or "text" row for a part inside a matched one |
| Extra element | H | 6 | 12 | yes, a "child count" row (expected against actual) or a "text" row for the part |
| Layout (wrap, clipping, alignment) | I | 10 | 14 | partly: box rows show a moved or resized box; text clipped by overflow keeps its text, so it is a known gap |
| Position or anchor (popup, toast, scroll anchor, viewport) | J | 7 | 10 | yes, box x and y rows |
| Hover-only or state-dependent (hover, focus ring, disabled) | K | 3 | 6 | only in the state a flow reaches; hover-only and focus-only look are known gaps |
| Missing mock hooks (`data-mock-part` absent) | L | 0 | 1 | no row at all, so the state gets no helper `pass` (story 31) |
| Total | | 52 | | |

Not a DOM look at all: row `blf:follow-ups/06` is a terminal (TUI) mock, which the helper cannot read (known gap: TUI mocks stay a by-eye read).

## Table

| Key | Class | Also | What changed |
| --- | --- | --- | --- |
| gx:dev-mode-impl/35b | H | | A check glyph drawn inside the on-switch knob; the mock has a plain knob |
| gx:dev-mode-impl/35c | J | | Dev popover at tablet width sticks out of the sidebar (x 200 to 515); mock keeps it inside (x 10 to 300) |
| gx:dev-mode-impl/35d | E | B, I | Down toast title regular and one line in a wide card; mock bold, two lines, 310 to 320 px card |
| gx:dev-mode-impl/35k#d2e952f3d | J | | Dev popover bounded by the sidebar footer instead of the whole sidebar |
| gx:follow-ups/193 | H | D, F | Merge-blocked card has an extra chip row and a "..." menu; button says "Merge again" and is solid blue (mock "Merge", muted) |
| gx:bulk-actions-impl/45e | G | | Mock header shows a "Cancel" button in select mode; build hides it (recorded as a deviation) |
| gx:bulk-actions-impl/45l2 | K | | Page cards get the global outer focus ring instead of the inset ring |
| gx:scheduled-prompts-impl/36d | F | I | "Skipped: the machine was off past the late limit" against the mock's "Past the 2 h Late limit."; Run now and the switch on their own line |
| gx:scheduled-prompts-impl/36i#6fbbd47de | I | | Name rule spans the whole header row, under Run now and the switch |
| gx:web-performance-telemetry-impl/27c | I | | Shading label overlaps the y-axis tick; cells wrap to two lines (rows twice as high); section head is a pill with scope text on a second line |
| gx:epic-diff-impl/52b | G | F | Scope labels ("All commits . 52 files", "All commits" on the disclosure row, commit count) not built |
| gx:epic-diff-impl/52c | G | A, C, D, E, F | Missing "FILES (n)" heading; bordered box where the mock is borderless; heading weight, size, spacing and purple; chip outline; trailing "/" on directories; image caption second sentence |
| gx:epic-diff-impl/52d | I | F, H | Bordered tab buttons instead of underlined tabs with a count; controls wrap to two rows; per-directory counts the mock lacks |
| gx:epic-diff-impl/52i1 | C | E | Disclosure scope label and Design group heading in the wrong colour; "All commits" row 400 weight where the mock is bold |
| gx:epic-diff-impl/52i2 | I | | Phone file-nav meta clipped by overflow hidden and ellipsis; mock wraps it onto a second row |
| gx:follow-ups/411 | K | | Row "..." button is hidden until hover on the phone sidebar; mock draws it on the current row |
| gx:webui-host-files-impl/47a | G | D, E, F, H | Hover card lacks the dashed placeholder box, the centred bold title and the second line; a stale size shows for a missing file |
| gx:webui-host-files-impl/47b | E | B, I | Copy link and Source buttons bold, bright and larger than Raw and Download; long path wraps mid-word |
| gx:settings-cleanup-impl/29b | H | C, E | Trailing chevron on Account entries; Sign out in red; tile labels regular where the mock is bold |
| gx:better-triage-impl/46a3 | G | H, I, J | Missing agent messages, folded answer lines and "GROUP: READY n" rows; extra plan card; progress panel floating, not a full-height column; chat at the bottom, not the top |
| gx:better-triage-impl/46a4 | G | C, D, F, H | Missing Follow-ups card, chat line and areas row; green "Queue epic" where the mock is blue "Queue it"; ring colour; extra per-ticket lists |
| gx:better-triage-impl/46a13 | D | | Follow-ups card ring blue where the mock is teal |
| gx:better-triage-impl/46a14 | G | D, F, I, J | Missing "TRIAGE AGENT" label and message; raw markdown in the chat; chat top clipped under the header; progress column an inset card |
| gx:model-switch-impl/35f1 | D | K | Disabled "Switch to ..." button keeps a blue border and dark fill; mock flat grey with no border |
| gx:model-switch-impl/35f4 | D | C, K | Disabled button fill, border and text colour differ from the mock (rgb values given) |
| gx:model-switch-impl/35f6#98531621f | D | B, K | Disabled Switch button outline removed; height set to the mock's 34 px |
| gx:mental-health-impl/25a | J | | Rest warning toast bottom-right; mock top-right |
| gx:mental-health-impl/25d1 | J | | Same toast still bottom-right: `placement` set on the toast, but the toaster's own placement wins |
| gx:follow-ups/646 | H | | History bottom sheet draws a grab handle the mock lacks |
| telegram-downloader:family-video-library-impl/38b | G | C, D | Tab bar lacks icons above labels and the blue active tab; "Add link" outlined where the mock is a filled blue button with a plus; poster thumbnails broken |
| telegram-downloader:family-video-library-impl/38d2 | I | | Name wraps one letter per line beside three buttons at 390 px |
| gx:deliver-primitive-impl/37d | E | | Command in the "May not have been sent" reason is plain text; mock wraps it in `<code>` (monospace) |
| gx:deliver-primitive-impl/37g2 | B | | Show screen and Dismiss are 15 px text, 40 px tall; mock 14 px, about 28 px |
| gx:deliver-primitive-impl/37g6#c77910c65 | B | | Copy button uses the 28 px / 14 px row-button style |
| gx:better-actions-impl/34a | I | | The "..." wraps to a second row under the title at 360 and 390 px |
| gx:better-actions-impl/34c | I | G | Chat draft title clipped mid-word without an ellipsis; mock meta row and sample card absent (kept as filler) |
| gx:queue-question-layout-impl/24b | H | C, D | Outer bordered frame around the sent state; "Earlier rounds" green where the mock is muted |
| gx:follow-ups/815 | A | | Disclosure arrow of "Agent's notes" and "Earlier rounds" 12 px right of the mock (button padding) |
| gx:better-diff-impl/30a | D | E, F | Open commits list has no card (background, border, radius); caret points the wrong way; "1 commit" against the mock's count |
| gx:better-diff-impl/30b | I | | Files/Diff tabs stretch the full width, mock left-aligned; chip truncates, mock wraps |
| gx:better-diff-impl/30f1 | I | | Range chip centred on the phone, mock left-aligned |
| gx:subagents-impl/30#0e155aa58 | J | | Subagent page log top-anchored under the header |
| gx:subagents-impl/30c#db1469be4 | J | | Working row kept under the log on the top-anchored page |
| blf:follow-ups/06 | B | H | TUI quit box 62 columns wide, mock 58; the faded list shows beside the box, mock blank |
| gx:follow-ups/1063 | K | D | Highlighted menu item shows a blue focus ring on mouse use; menu has no drop shadow |
| gx:follow-ups/1097 | F | | "after 8" against "after 09": blocker numbers lose zero padding |
| gx:optimize-triage-impl/94a3 | H | C, L | Extra "All projects" filter row on the empty page; back link green 14 px where the mock is muted; missing `data-mock-part` hooks |
| gx:optimize-triage-impl/94a24 | A | | Gap between a batch card and its follow-up list 12 px, mock 4 px |
| gx:optimize-triage-impl/94a25 | C | | New-judge hint in `text.dim`, mock `text.muted` |
| gx:optimize-triage-impl/94a27 | C | | Waiting judge row gavel in `tone.muted.fg`, mock `text.faint` |
| gx:follow-ups/1245 | I | J | Usage limits popover starts at x -9 at a 280 px viewport, cut off; title wraps below 312 px |
| gx:follow-ups/1459 | J | H | Usage popup anchored at the CX button (x 215), mock at the sidebar edge (x 8); extra "Forecast needs 3 days of data" row |

## Counts

- Primary class: A 2, B 3, C 3, D 5, E 3, F 2, G 8, H 6, I 10, J 7, K 3, L 0. Sum 52.
- Tickets touching a class (primary or also): A 3, B 6, C 9, D 12, E 7, F 10, G 9, H 12, I 14, J 10, K 6, L 1.
- 52 of 52 rows are look catches fixed after a verify finding. 6 of them are inline commits (`#hash` rows), the rest are tickets.

## Weak points

- One reader, from ticket text only. Where a ticket lists several differences I took the first or the largest as primary.
- Six `follow-ups` rows share their address with an archived ticket. For each I took the candidate that describes a look difference; the archived ticket numbers differ from the row keys.
- `blf:follow-ups/06` is a terminal UI, not a web page.
