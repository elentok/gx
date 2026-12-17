# Session list dialog: extend a Spend e2e flow or add one?

Source commit: `ccba3ba11` (worktree `spend-stats-spike-investigation-design`). Read-only on code.

## Answer

- Extend flow **254** (`webui/e2e/spend.e2e.ts:39`). Do not add a flow: the budget has 0 headroom.
- The new checks cover the dialog on one card (a bar click), so they add steps, not a flow.
- Cards 5-hour and weekly sit in 254. The gateway card is in 265's last step. The custom range card has no flow.
- Keep the other three cards and the sorts, search, chips and step rows in vitest (`webui/src`, jsdom).

## Budget

- `playwrightguard/budget_test.go:17`: `maxFlows = 133`. Counter is `^\s*test\(` over `webui/e2e/*.e2e.ts` (line 19).
- Count now: 133 (`rg -c` over `webui/e2e` gives 133 matches in 72 files). Used 133 / 133, headroom 0.
- A new `test(` fails `TestFlowBudget` (line 34). The failure text says to add a step to an existing flow (line 35).
- Raising the cap needs a spec-approved count. The skill (`.claude/skills/gx-only-e2es/SKILL.md:44-49`) says a flow the spec did not approve pauses the ticket with `gx tickets ask`. `checkCapRaise` (budget_test.go:37) also checks a cap raise.
- A new flow would cost +1 (134), about 6 s CPU per run (SKILL.md:16), and a cap edit with a reason.

## Spend flows today

- `spend.e2e.ts:39` **254. Spend page: cards, bars, limit line, group picker and phone** (scenario `spend-page`, shape `desktop`).
  - Covers Claude 5-hour, Claude weekly, Codex weekly: bars, totals, legend, limit line, reset-early, gap mark, hover tooltip on a bar slot (`spend-bar-slot`, line 97-102), group picker, 390 px. 3 cards.
  - It only hovers a slot; no bar is clicked today. No dialog is asserted in any Spend file (`rg dialog` finds nothing).
- `spend.e2e.ts:169` **265. Spend by step: split, filter and URL** (shape `by-step`, then `spend-limit` `gateway-monthly`, lines 250-267).
  - Covers split by Step, step pick, URL, reload, 1100/390 px. Last step reads the gateway card head and share only. 1 gateway card.
- `spend-gateway.e2e.ts:45` **263. Spend gateway: card, head, share and phone** (`spend-limit`, one start per `gateway-*` shape). Gateway monthly, weekly, daily cards, head, share, 390 px.
- `spend-gateway.e2e.ts:143` **264. Spend gateway: previous periods and no card**. Previous/Next/Current, cut-short, no-card shapes. Gateway cards only.
- `spend-limit.e2e.ts:26` and `:115` (249, tray and hold). Limit tray and strips. No Spend card.
- Custom range card: no flow and no `custom` match in the three Spend files. If the range card ships in this epic, it is untested in e2e today.
- Catalog entries: `webui/e2e/CATALOG.md:695-723`.

## Recommendation

- Extend **254** with one `test.step("bar click opens the session list")`, after "limit line, marks and tooltip" (line 90-103) and before the picker step.
  - Why 254: it already has the `spend-page` `desktop` fixture, bars with real layout, and a hover on `spend-bar-slot`. The dialog needs a real click on a 2 px overlapping slot, which jsdom cannot judge (same force-hover note at line 98).
  - Assertions: click a slot on `claudeWeek` (use the slot-20 pattern, `{ force: true }`); `getByRole("dialog")` visible; header shows the filter chip and spike chip; at least one row with a dollar amount; Escape closes it and focus returns (`toBeFocused`); the page URL is unchanged or the dialog survives reload as the design says.
  - One more assertion at 390 px (the existing phone step, line 141-158): the dialog fits with no sideways scroll (`noSideways(page)`).
- Optional second step in **265** (gateway card, line 250): click a gateway bar and assert the dialog opens with the gateway period title. Only if the gateway bar click path differs from the shared bar component.
- The `spend-page` fixture must seed sessions for the clicked bar. If it does not, the seed work is in the scenario (Go), not a new flow.
- Not in e2e (vitest, `webui/src`): name search, the Dollars/Latest/Name sorts, step breakdown row toggle, chip text, empty state. They are render and single-control rules (SKILL.md:26-31).
- Custom range card: if it has no flow when the ticket lands, put its dialog check in vitest. A new flow for it needs a Person-approved cap raise to 134.
- Update `CATALOG.md:698-706` in the same commit (flow 254 bullets),. A catalog check exists in `playwrightguard/catalog_test.go` (not read in detail).
