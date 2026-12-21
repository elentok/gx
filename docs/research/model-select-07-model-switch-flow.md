# Model switch flow (205) against the new shared picker

Ticket: `gx:model-select/07`. Run on 2026-12-21 from branch `research/model-select-07` (cut from `model-select-design` at d7103e6c8). Sources: `webui/e2e/model-switch.e2e.ts`, the flow's entry in `webui/e2e/CATALOG.md` (line 1717), `webui/src/shell/ModelPickerHost.tsx`, `webui/src/design/modelSwitch.tsx`.

## Answer

- Flow 205 passes today: 1 test, 36.6 s (20.4 s in the test), scenario `model-switch`, run with `gx brief -C webui playwright model-switch.e2e.ts 205`.
- Almost every step opens the picker with the Leader chord (`ControlOrMeta+e`, then `m`) and finds it as `dialog "Switch model"` with a `radiogroup "Model"` of `radio` rows, a `searchbox "Filter models"` and a `button "Switch"`. The new picker changes all of that.
- Parts that do not change: the switch line texts, the footer text after a switch, the launch logs, the rollback steps, the design countdown steps, the route calls and the Settings check. They are about what happens after a switch, not about the picker.
- Hard breaks: radio rows by count and by name, the always-visible `Switch` button on an idle chat, the `Switch to <model>` popover buttons, the footer button found by its ` · effort` suffix, `latest-note`/`tiers-note`/`Choose another model` (popover is gone), and the `Switch model` dialog name (the new confirm also has that title).
- Recommendation: rewrite the picker-facing helpers (`openPicker`, `startSwitch`, the popover steps) once, keep the switch/rollback/countdown steps as they are. Add steps for the stepper, the "More models (N)" row, Cancel/Switch staging and the confirm. Do not edit the flow from this ticket.

## Run

- Preflight: `playwright-cli -s=preflight open about:blank` then `close` worked (browser opened, pid 53228, closed).
- Setup: `pnpm install --frozen-lockfile --offline` in `webui`, `gx brief web-build` (PASS, 6.75 s), then the flow run above. The Playwright suite starts and stops its own fixture (`start("model-switch", { autoAdvanceDelay: "1h", config: { "agents.claude.model": "fable", "agents.codex.model": "gpt-5.4-codex" } })`), so no `gxfixture` was left running.
- I did not drive the fixture by hand with `playwright-cli`. The step list below comes from the source and the catalog; the run proved every assertion in it holds.

| Pass line (catalog) | Result |
| --- | --- |
| Enter on a changed choice logs the relaunch (held launch keeps the chat Working) | seen |
| Busy note, filter, models and Switch disabled, route answers 4xx | seen |
| After `gx agents stop` the note reads "Resume the session to switch." | seen |
| Held switch: "Switching to …" line, footer target + switching hint, Send off; after release "Switched to …" | seen |
| `exit-at-start`: "Switch to … failed. Still on …", old flags relaunched | seen |
| `model-not-found` first message: rollback line, same on Codex, no "Agent hit an error", no "switched by hand" | seen |
| `error` kind (overloaded): switch stays, no rollback line | seen |
| Lagging `fable` chat offers the one-click switch; fresh chat has no token warning | seen |
| Footer name after `mystery-model` is plain and opens the picker | seen |
| History chat: picker and popover show the same token warning | seen |
| Stopped session and working Claude chat: popover note with button disabled | seen |
| Resumed Codex popover: "Keeps effort medium. Only this session changes." and button switches | seen |
| Design session: tiers note, "Open Models settings", alias note, no Codex alias note | seen |
| Stale token refused, countdown stays; footer switch stops the countdown; auto-queue countdown cleared by the route | seen |
| `gx config get agents.claude.model` still `fable`; footer name on newest model opens a picker (see "Catalog drift") | seen |
| Model query failing: picker keeps the last good list, `mystery-model` tagged current | seen |

## Step list (what the flow does)

Setup: fixture `model-switch` (idle Codex chat on an outdated model, two idle Claude chats, one slow working Claude chat, a design session `demo:switch-design`), viewport 1280x800. `openPicker(page, session, rows)` goes to `#/agents/<id>`, waits for `form "Composer"`, presses Leader then `m` until `dialog "Switch model"` shows, then waits for N `radio` rows in `radiogroup "Model"`.

1. Codex chat, picker with 5 rows. Fakes: Codex `gpt-5.4-codex` set to `hold`. Press `ArrowRight` then `Enter`. Dialog closes. Launch log has 2 lines, the second holds `gpt-5.4-codex` and `high`.
2. Same chat again, picker with 5 rows, now busy: `status` text "The agent is working. Wait until it is idle to switch."; `searchbox "Filter models"` disabled; first `radio` disabled; `button "Switch"` disabled. `POST /v1/sessions/switch` with a built state token answers 4xx. `Escape` closes.
3. Release the held launch, wait for idle, `gx agents stop`. Picker (5 rows): status "Resume the session to switch."; `Switch` disabled. `Escape`.
4. Claude chat, 6 rows. `startSwitch` = open picker, click the `radio` named /Fable 5\.2/, click `button "Switch"`, dialog gone. Held launch: `switch-line` "Switching to Claude Fable 5.2…", `footer-line` has "Fable", `switching-hint` visible, Send disabled with text typed. Release: "Switched to Claude Fable 5.2.", hint gone, footer matches `Fable · (low|medium|high|xhigh)`, Send enabled.
5. `startSwitch` to /Opus 5\.5/ with `exit-at-start`: line "Switch to Claude Opus 5.5 failed. Still on Claude Fable 5.2.", footer keeps Fable, session model unchanged, launch log +2 (opus, then the old model).
6. `startSwitch` to Opus with `model-not-found`: "Switched to Claude Opus 5.5.". Send a message ("are you there?"): "Switching back to Claude fable…", box off, release, failure line "Still on Claude fable.", footer keeps `fable`.
7. `startSwitch` to Opus with `error`/`overloaded`: stays "Switched to Claude Opus 5.5."; message sent; footer "Opus".
8. Codex: resume, `model-not-found` for `gpt-5.5-codex`, `startSwitch` (5 rows, /GPT-5\.5-Codex/), message, rollback line "Still on Codex GPT-5.4-Codex.", no "Agent hit an error", `menu "More actions"` has no "switched by hand".
9. Fresh Claude chat (lagging `fable`): click `testid model-name-button`; popover `dialog "Switch model"` has a `button` named /^Switch to /. `Escape`. Picker (6 rows): `testid token-cost-warning` count 0. `startSwitch` to /Fable 5\.2/ (footer "Fable") and to /mystery-model/ (footer "mystery-model", `model-name-button` visible).
10. `model-name-button` click opens the dialog, `Escape` closes. Codex chat: click the button, a `radio` named /GPT/ is visible. `Escape`.
11. Codex chat with history: picker and popover both show `token-cost-warning` with "Changing the model costs tokens. The whole chat is sent again at the new model's price."
12. Stopped Codex: popover shows "Resume the session to switch."; `Switch` disabled.
13. Working Claude chat: popover shows the wait note; `button "Switch to Claude Fable 5.2"` disabled. Resume Codex, wait for idle.
14. Codex popover: `testid latest-note` "Keeps effort medium. Only this session changes."; click `button "Switch to Codex GPT-5.5-Codex"`; footer "GPT-5.5-Codex"; launch log has `gpt-5.5-codex`.
15. Design session, view Chat: click `model-name-button`; `tiers-note` matches "Settings use .* for the .* tiers?." and "This switch does not change Settings."; click link "Open Models settings" (dispatched click) -> `#/settings/s/models`; `alias-note` "fable resolves to claude-fable-5-1"; no "gpt-5.4-codex resolves".
16. Design countdown (`#/d/demo:switch-design`): answer the two questions, "Continuing in …" shows. Stale-token POST returns `refused`, countdown stays. `switchDesign`: open `#/agents/<design id>`, click the composer's button matched by name ending ` · (low|medium|high|xhigh)`, click `button "Switch to Claude Fable 5.2"`. Line "Switched to Claude Fable 5.2."; countdown gone; session model `fable-5-2`; header `model-name-button` contains "Fable"; Settings still `fable`.
17. Design session on the newest model: footer has "Fable"; `model-name-button` click opens `dialog "Switch model"`; `Escape`.
18. Auto-queue: Composer menu switch "Auto-queue off", set design step `branch`, "Queuing switch-design in Ns" shows; POST switch (opus) through the route, accepted; countdown gone.
19. `modelsFail`: picker on the fresh Claude chat (6 rows); `radio` /mystery-model/ has text `Claude mystery-model current`.

## What the new picker changes

New picker (decided): one shared compact menu from the `ModelName` text button, short model name only; filter on top; flat list of the newest models plus a "More models (N)" row; effort as a "‹ Medium ›" stepper; no keyboard hint row; on a running chat a pick is staged behind Cancel and Switch, and Switch opens the shared confirm (title "Switch model") with the token cost warning only when the chat has history; "Switch to latest" stays (staging, label "Use it").

| Steps | Today | Change |
| --- | --- | --- |
| `openPicker` (all steps) | Leader+`m` then `dialog "Switch model"` and N `radio` rows in `radiogroup "Model"` | The picker opens from the `ModelName` button. Whether Leader+`m` still opens it is not in the decision: decide it. The dialog name, the row roles and the row counts (5 Codex, 6 Claude, now cut to "newest" plus a "More models (N)" row) all change. The `rows` argument must become a count of the flat list, and rows hidden behind "More models" need a click first. Step 19's `mystery-model` row (the chat's own model) must be checked as shown in the flat list or under "More models". |
| 1 | `ArrowRight` then `Enter` changes effort and starts the switch from the keyboard | Effort is a "‹ Medium ›" stepper. Keep a stepper step (click or key). On an idle chat the decision says pick applies at once or via staged buttons depending on running state: the flow must pin which. The relaunch assertion (`high` in the argv) still holds. |
| 2, 3, 12, 13 | Picker opens and shows a status note with filter, rows and `Switch` disabled | In the new design a running chat stages the pick behind Cancel and Switch. Whether the busy and resume notes stay, and whether the filter and rows are still disabled, is not in the decision. The 4xx route check (step 2) does not change. `button "Switch"` in the dialog (always present today, `switchButton`) becomes a staged button that exists only for a running chat: the idle chat steps stop using it. |
| 4 to 8, 9 (`startSwitch`) | click `radio` by name, click `button "Switch"`, dialog gone | Row names become the short name (no "Claude" prefix, e.g. "Fable 5.2" not "Claude Fable 5.2"), so `/Fable 5\.2/` still matches but `radio` roles may become `menuitem`/`option`. Idle chat: the click may apply the switch at once with no `Switch` button. Running chat: pick, then `Switch`, then the shared confirm (`Switch model`), then its confirm button. `startSwitch` needs both paths. |
| 4, 5, 6, 7, 8, 16 (switch line, footer, hint, Send off, launch logs, rollback, countdown) | The result of the switch | No change. Footer text `Fable · medium` is the footer's, not the picker's. |
| 9 | Popover `button` /^Switch to / on the lagging chat | "Switch to latest" stays but is staging with the label "Use it". Assert a "Use it" button (name to be fixed by the spec) and that a click only stages; it switches after Switch and confirm on a running chat. |
| 9, 11 (token warning) | Picker and popover both show `testid token-cost-warning`; fresh chat shows none | One warning, in the confirm, only for a chat with history. Step 9 (fresh chat, no turns) must check the confirm has no warning; step 11 must check the warning text in the confirm and not in the menu. The popover half of step 11 goes. The text may stay. |
| 9, 10, 15, 17 (`model-name-button`) | A click opens the popover or the picker, depending on state; step 15 and the catalog say a plain name opens nothing on a design session already on the newest model | The `ModelName` button opens the one menu everywhere. Step 17 and the catalog note "a click on it opens no picker" must be settled: the flow asserts both the opposite today (step 17) and the catalog says no picker. The new menu on a newest-model chat must be defined. |
| 10 | Popover shows `radio` /GPT/ | Rows in the flat list, no popover. |
| 12 | Stopped session: popover `getByText("Resume the session to switch.")` | Depends on the same open question as steps 2 and 3. |
| 14 | `latest-note` "Keeps effort medium. Only this session changes."; button `Switch to Codex GPT-5.5-Codex` | `latest-note` is a popover element. The stepper now shows effort ("‹ Medium ›"), so assert the stepper value; whether the "Only this session changes" note survives is not in the decision. The final footer and launch-log asserts do not change. |
| 15 | Design popover: `tiers-note` and link "Open Models settings"; no "Choose another model" | Compact menu has no popover. Decide where the tier note and the Settings link live (menu footer, or the confirm). The Settings route and `alias-note` asserts (Models section) do not change. |
| 16 `switchDesign` | Footer button found by name `/ · (low\|medium\|high\|xhigh)$/`, then `button "Switch to Claude Fable 5.2"` | The name suffix is gone (short name only), so the locator breaks. Use `testid model-name-button`, then "Use it" (staged) and, on a running design session, Switch and the confirm. The design chat is idle at that point, so check whether the pick applies at once. |
| 17 | `model-name-button` opens `dialog "Switch model"` | Dialog role and name change (confirm shares the title). The dialog name now exists twice (menu and confirm): locators must not rely on it alone. |
| 19 | 6 rows listed with the failing model query; `mystery-model` tagged `current` | Flat list shows only the newest models. The current-model tag must stay visible when the current model is old or unparseable. Keep the step, update the count. |
| Other flows | `webui/e2e/context-window.e2e.ts` line 61 asserts `model-name-button` count 0 in the page header on one page; `chords.e2e.ts` has no model step | Keep the `testid model-name-button` on the new `ModelName` button, or update this check. The catalog's remark that the Agents list opens no picker is in Chords and stays. |

## Not covered by the flow today

- The "Uses the model's default effort." note (no fixture state) and the "Changes effort to …" text have no step (catalog). The stepper needs a fixture state where a switch changes the effort: Claude chat with an effort the new model does not support, or the stepper's clamp.
- No assertion on the keyboard hint row. The row is gone, so nothing to remove. Add one assert that it is absent only if the spec wants it.
- New assertions needed: the filter narrows the list and "More models (N)" reveals the rest, the N count, the stepper's left and right limits, Cancel clears a staged pick, Switch opens the confirm with title "Switch model", the confirm's token warning only on a chat with history (step 11 chat yes, step 9 fresh chat no).
- `ModelPickerHost.test.tsx` pins the rows, filter, keys and Esc at unit level (catalog); it changes with the component.

## Catalog drift

- The catalog says (line 1759 to 1760) a design session on the newest model has a plain footer name: "a click on it opens no picker". Step 17 of the flow clicks it and expects `dialog "Switch model"`, and the run passes. The catalog text is out of date or the flow note is wrong. I did not edit the catalog.
- The catalog says "On the Codex chat the red name opens the popover, whose 'Choose another model' opens the picker". The flow has no step that clicks "Choose another model".

## Probe commands

```sh
REPO=/path/to/a/checkout-of-model-select-design   # worktree at d7103e6c8 or later
cd "$REPO/webui" && pnpm install --frozen-lockfile --offline
cd "$REPO" && playwright-cli -s=preflight open about:blank
playwright-cli -s=preflight close
cd "$REPO" && gx brief web-build
cd "$REPO" && gx brief -C webui playwright model-switch.e2e.ts 205
```

Result: `PASS playwright: 1 tests in 36.59s`. Logs: `~/.local/share/gx/brief/<timestamp>-playwright.log`. No scripts of my own were run.
