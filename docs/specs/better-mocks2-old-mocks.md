# Old mocks rebuilt in the new form

One section per design whose mock was rebuilt for better-mocks2.

## rebase-mid-implement

- Old file: `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again.html` (kept, unchanged).
- New file: `$(gx tickets root)/rebase-mid-implement/mocks/14-mock-push-again-v2.html`.
- Prototype branch: `prototype/rebase-mid-implement-rebuild` (local). Code commit `094b58a1f`, notes commit `6ba766fb0`. `prototype/rebase-mid-implement/` there holds `states.json` and `NOTES.md`.
- All states and part names are kept. No `--leave-out` variants were saved.
- The rebase data in the new mock is faked on the prototype branch. The open tickets have to add real fixture support.

### Visible changes

The Person approved all of them as the new app draws them (2026-12-24).

- `confirm`, `confirm-idle`, `push-again-confirm`: the app's standard popover under the button in place of a centred modal with a dark backdrop. It is narrower, with smaller buttons and a focus ring on Cancel. The force-push warning sits above the ticket or commit list.
- All page states: the full app frame and sidebar, a "Blocked by" line, rows 01–03 and a "Not started" divider now show. The steps panel sits above "Blocked by".
- Running rows have a spinner and a blue border. Row 06 reads "needs answer" with a red dot where it read "paused". Row 07 reads "after 06" where it read "blocked".
- `menu`: no "Open design", shows "Move to workspace" and "Star", no highlighted item, slightly narrower.
- `menu-greyed`: also shows "Show diff", with more space above the reason.
- `b-page-failed`: rows 04 and 05 have red dots.
- `b-page-old-base`: row 06 has a yellow dot.
- `b-page-resumed`: rows 04 and 05 spin, row 06 reads "running".
- `b-card-rebasing`, `b-card-failed`: a full-width card on the Epics page under "Needs you" with a project filter, a "waiting" time and a red ring arc. Ticket 05 re-checks the arc and the time on real data.

### Updated tickets

All in `gx:rebase-mid-implement-impl-2`. The mock review ticket (28) already exists.

- 01, 09, 11, 13, 15, 17, 19, 20, 21, 23, 25: new mock path, and the screen epic where the state is seeded differently.
- 02–07: also the prototype branch, commit and files, reused parts, and the real fixture support each one needs. Dialog styling facts in 03 and 07 are rewritten. Ticket 02 copies the screen fixture from the prototype branch.

## better-prs

- Old file: `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html` (kept, unchanged).
- New file: `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr-v2.html`.
- Prototype branch: `prototype/better-prs-rebuild` (local), commit `e50e2aece`. `prototype/better-prs/` there holds `states.json` and `NOTES.md`.
- All states and part names are kept.
- `--leave-out` variants: `no-pr` without `attach-pr`; `open-activity`, `open-empty` and `ci-failing` without `pr-card`.
- The "Opening PR" state is faked on the prototype branch, and Stop only switches to "Stopping…".

### Visible changes

The Person accepted every recommendation (2026-12-24).

- The full app shows around each state: sidebar and tray, app icon on phone.
- The header has a ⋯ menu and a ring with count and kind badge, coloured by state.
- "3 of 3 tickets done" is now "<state> · $0.00 · 0s agent time".
- "Slice 1 of 2" is now "Slice 1 of 2 of search", with a next-slice link.
- A "Blocked by" row sits under the actions, and a divider sits above them. The dashed frame and state labels are gone.
- Ticket rows are cards with a check and ⋯, without "done" text. Sample names changed.
- View diff and Costs are 32px high, other buttons 40px.
- On phone, the build makes View diff and Costs 44px, and stops Open design from stretching with a left-aligned label.
- Activity is newest first, with the app's real wording and dots. `ci-failing` shows 7 entries with fix-ticket links and two ci-fix ticket rows.
- The CI notice is the server's longer text. Spinners use the app's style. The "Stopping" button has opacity .5.
- In the opening states, "Needs you" in the sidebar and the amber ring are prototype limits. The build removes them.
- The PR card notice has a 14px top margin. "Mark as merged" is outlined.

### Updated tickets

- `gx:better-prs-impl-2`: 02, 04, 05, 07–18. The mock review ticket (21) already exists.
- `gx:better-prs-impl-3`: 04–07, 09, 20, 21, 24. The mock review ticket (29) already exists.
- Not verified, and noted in the tickets: how to hold the opening push (impl-2/04), and whether "Stopping…" lasts long enough for the mock shot (impl-2/07).

## follow-up-priority

- Old file: `$(gx tickets root)/follow-up-priority/mocks/02-urgent-look-on-follow-ups-page.html` (kept, unchanged).
- New file: `$(gx tickets root)/follow-up-priority/mocks/02-urgent-look-on-follow-ups-page-v2.html`.
- Prototype branch: `prototype/follow-up-priority-rebuild` (local), commit `5f98e7a79`. `prototype/follow-up-priority/` there holds `states.json` and `NOTES.md`.
- All states are kept: `urgent-selected`, `normal-selected`, `phone-list`, `phone-detail`. No `--leave-out` variants were saved.
- The urgent data is faked by throwaway server code. The seeds are in `testutil/gxfixture/spec/judgeseed/urgent.go`; they do not write marks to ticket files or seed the `upgrade` shape.

### Visible changes

The Person approved the new mock with every recommendation (2026-12-24). The urgent tag, mark line and button look as before (compared by eye, CSS not measured).

- The header says "7 in progress" (was 5), and times differ.
- Waiting has 5 rows (was 3), three of them urgent. There are 6 urgent tags (was 3): the Needs you and Judging rows gained one, "Sidebar swipe" and "Disk strip" lost theirs.
- The two Judging rows swapped places. They are claimed in the same second, so their order can change between saves.
- `urgent-selected` and `phone-detail` select "Retry on a Schedule run does nothing", with a new reason and a "Waits for gx:web-perf" line between the mark line and the buttons.
- `normal-selected` selects "Disk strip…".
- Wide states: today's sidebar, no inbox icon with "8" in the footer, a dimmed Back arrow, Results starts to show, and the height is 1000 px.
- `phone-list`: "Backup script…" fits on one line. `phone-detail`: the title fits on one line, and the screen is 844 px high (was 560).

Parts:

- Gone, because the app shows no such sidebar row: `judge-stats-page-counts-`, `judge-a-waiting-epic-hid`, `judge-archive-page-loses`.
- The other sidebar `judge-*` parts now use `row-…` names. New: ready-epic, web-perf, tray and two follow-up sidebar rows.
- `row-urgent-tag-1` moved from the Failed row to the Needs you row. Tags 4 to 6 are new.
- The build must add `row-<title>` and `row-urgent-tag-<n>` to the follow-up rows (08).

### Updated tickets

All in `gx:follow-up-priority-impl`. The mock review ticket (29) already exists.

- 08, 09, 10, 16, 17, 20, 23: new mock path. 16, 17, 20 and 23 also the new part lists.
- 06–10: the prototype branch and what to copy or not copy. 08 also adds the row part names.
