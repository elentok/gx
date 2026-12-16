# Working card fold levels

The Working card (`webui/src/design/WorkingCard.tsx`) gets three fold levels and one chevron that cycles through them. The card also folds when the chat is idle.

Mock (approved look and control): `/private/tmp/claude-501/s/777796832692/scratchpad/mock/working-card-fold-levels.html`. It is a throwaway file. Move it to a throwaway branch before the scratchpad is cleaned.

## Decisions

- Levels: **one line**, **running + summary**, **expanded**.
- Default level: running + summary.
- Control: one chevron. One tap goes one line → running + summary → expanded → one line. The chevron turns 0° / 45° / 90°.
- The chevron has a tooltip and `aria-label` with the level name and the next one, for example "Running + summary, click for Expanded".
- The chevron shows with or without the Working row. Today it only shows while the agent works (`working &&` guard), so an idle chat cannot fold.
- Summary line: counts only, `✓ 4 done · ✕ 1 failed · ✕ 1 killed`. It skips a zero count. Task names show only in the expanded level.
- One line, agent working: the Working row, with `2 running · 6 ended` next to it.
- One line, chat idle: `2 running · 6 ended` and the chevron. There is no "Tasks" title.
- Running + summary with nothing running: the summary line only.
- The level is saved per session under `gx.working-card.v1.<sessionId>`.

## Tasks

- [x] 1. Pure helper in `taskRows.ts`: `taskCounts(tasks)` returns running, done, failed, killed and ended counts. A task with the "finished" mark (no outcome) counts as ended, not as done, failed or killed. Unit test it.
- [x] 2. Level state in `SessionWorkingCard`: replace the `collapsed` boolean with `level` (`line | summary | full`). Read and write it with the existing storage key.
- [x] 3. Saved-value migration: the old value `collapsed` reads as `line`. A missing or unknown value reads as `summary`. Write the level name. Drop the old `removeItem` branch.
- [x] 4. Chevron: show it whenever the card has tasks, in the Working header or in the idle header. It cycles the level, rotates by level and has the tooltip and `aria-label`.
- [x] 5. Idle header: one row with the chevron. It reads `2 running · 6 ended` at one line, and "Tasks" at the other two levels. Skip the row at running + summary when nothing is running.
- [x] 6. Render by level:
  - one line: no list;
  - running + summary: running rows, then the summary line;
  - expanded: `orderRows` as today.
  Keep `maxHeight="40dvh"` and the scroll box.
- [x] 7. Keep the clock effect right: tick only while a running row is shown. At one line there is no row, so no tick. `anyRunning` must follow the level.
- [x] 8. Update `data-mock-part` names if a stored mock needs them: the header, the summary line and the chevron.
- [x] 9. Tests in `WorkingCard.test.tsx`:
  - the default level is running + summary;
  - the chevron cycles through the three levels in order;
  - the chevron shows when idle;
  - the level is saved and restored;
  - the old `collapsed` value maps to one line;
  - the summary skips zero counts;
  - nothing running shows only the summary line.
- [x] 10. Check at phone width (390px): the one-line counts next to "Working…" are cut with an ellipsis and do not widen the page. Use `gx-ui-check`.
- [x] 11. Run `gx-verify` on the changed files.

## Out of scope

- A three-way switch and tapping the summary line. The mock showed the switch, and the Person chose the chevron.
- Opening a task row from the summary line.
- A "waiting on background tasks" label for an idle chat.
