# Model select

## Problem Statement

The web UI has two model pickers that look very different, and neither looks good. The draft forms (New design, New chat, New session) use a pill that opens a popover with three native selects (Harness, Model, Effort); its model select lists only the tier models. A running chat opens a large, cluttered picker over its footer model button, with family groups, a token cost warning, key hints and a long footer. The Settings Models page uses a plain text field per cell.

The two buttons that open them also differ: the draft pill reads "Claude Opus 5.5 · Medium", the chat footer reads a short family name plus the effort when the screen is wide. The person cannot filter by fuzzy typing in a draft, and the keyboard hints take space on phones, where there is no keyboard shortcut to use.

## Solution

One shared model picker and one shared button that opens it, used everywhere a model is chosen: the three draft forms, the model switch in a running chat, the Codex pick dialog and the Settings Models page.

- The button is the chat footer's model text button. It shows only the short model name ("Opus 5.5", "GPT-5.5-Codex"), never the effort or a family prefix.
- The picker is one compact popover: a filter on top, a flat list of the newest models, "More models (N)" for the rest, the effort as a "‹ Medium ›" stepper, and (drafts only) Claude and Codex tabs.
- The filter is a fuzzy filter that ranks matches best first.
- The picker shows no key hints anywhere. Arrow keys, Enter and Escape still work.
- A draft applies a pick at once. A running chat stages the pick behind Cancel and Switch, and Switch opens the shared confirm with the token cost warning (only when the chat has history). The Settings Models page saves a pick at once.

## User Stories

1. As a person writing a new design, I want one small button that shows only the model name, so that the draft header is calm and I see what will run.
2. As a person writing a new chat, I want the same button and picker as in the design draft, so that I learn the control once.
3. As a person starting a new session from the Agents page, I want the same button and picker, so that no form feels different.
4. As a person in a running chat, I want the footer model button to show only the model name, so that the footer is not cluttered with effort text.
5. As a person on a phone, I want no keyboard shortcut hints in the picker, so that the picker is smaller and has no text that cannot apply to me.
6. As a person on desktop, I want the picker to show no key hints, so that it stays clean, while arrow keys, Enter and Escape still work.
7. As a person choosing a model, I want a filter field at the top of the picker, so that I can type a few letters to find a model.
8. As a person who types "o55", I want the filter to match letters in order, so that "Opus 5.5" is found even though the letters are not next to each other.
9. As a person typing in the filter, I want the best match at the top, so that Enter or one tap picks what I meant.
10. As a person who sees the picker, I want a flat list of the newest model of each family, so that I do not scan family groups or old versions.
11. As a person who needs an older model, I want a "More models (N)" row that opens the full list in place, so that I can reach any model without leaving the picker.
12. As a person who opened the full list, I want a "Fewer models" row that folds it back, so that I can return to the short list.
13. As a person reading the full list, I want older models that have a newer one shown dimmed, so that I see which models are outdated.
14. As a person who sees "More models (N)", I want N to be the number of models that are hidden, so that the count matches what opens.
15. As a person who picked an older model, I want that model to stay in the short list while it is the current or picked one, so that I always see my pick.
16. As a person who types in the filter, I want the filter to search every model, with the "More models" row hidden, so that I never have to open the full list first.
17. As a person with a model that has no family (an "other" model), I want it under "More models", so that the short list only holds the newest models of known families.
18. As a person in a draft, I want a "Default" row on top that names the model it stands for, dimmed, so that I know what runs when I pick nothing.
19. As a person in a draft, I want a check on the current pick, so that I see what is selected.
20. As a person in a draft, I want a model pick to apply at once and close the picker, so that nothing waits for a Save button and nothing costs tokens yet.
21. As a person in a draft, I want the full model list of the harness, not only the tier models, so that I can start on any model.
22. As a person in a draft, I want Claude and Codex tabs in the picker, so that I can change the harness without a separate select.
23. As a person who changes the harness tab in a draft, I want the model and effort to reset to Default, so that the draft never holds a model of the other harness.
24. As a person in the Design draft, I want the tabs to show the harness that applies now (the project's) and a click to set the harness for this draft, so that I do not need a "Project default" choice.
25. As a person in a draft on the Default model, I want the effort stepper to show the effort the tier launches with, so that I know what effort runs.
26. As a person in a draft where no effort is known, I want a dim "Agent default" label instead of a step, so that I know the agent decides and "Auto" does not suggest a guess.
27. As a person in a draft who changes the model inside one harness, I want my effort pick kept, so that I do not step again.
28. As a person in a draft who steps the effort while the Default row is selected, I want the tier's model pinned, so that the effort has a model to belong to (the server refuses an effort with no model).
29. As a person in a draft, I want an effort step to apply at once and keep the picker open, so that I can step more than once.
30. As a person choosing a model with no effort levels, I want no stepper, so that I do not see a control that does nothing.
31. As a person at the first or last effort level, I want the arrow on that side disabled, so that the stepper never wraps.
32. As a person starting a new session, I want the model and effort I picked to reach the new session, so that it runs on what I chose.
33. As a person in a running chat, I want to pick a model and have nothing change yet, so that I can look before I commit.
34. As a person in a running chat, I want Switch to stay disabled until my pick differs from the current model or effort, so that I cannot switch to what I already have.
35. As a person in a running chat, I want Cancel to drop my pick and close the picker, so that I can back out.
36. As a person in a running chat with history, I want Switch to open the shared confirm with the token cost warning, so that I know the switch costs tokens before I accept.
37. As a person in a running chat with no messages, I want Switch to switch with no confirm, so that there is no warning about a cost that does not exist.
38. As a person in a running chat whose model has a newer one, I want a banner "<model> is out. Keeps effort <level>." with a "Use it" button, so that I can stage the newest model in one tap.
39. As a person who pressed "Use it", I want the pick staged, not switched, so that Switch and the confirm still guard the cost.
40. As a person whose settings still use an outdated model for a tier, I want the "Settings use <model> for the <tier> tier" line under the banner, with its Open Models settings link, so that I know the switch does not change Settings.
41. As a person whose chat is working, stopped or exited, I want the picker to show why I cannot switch and disable the rows, the filter, the stepper and Switch, so that I am not tricked into a switch the server refuses.
42. As a person who cannot switch, I want "Close" in place of "Cancel", so that the only action matches what the picker can do.
43. As a person whose Claude login is missing, I want the picker to show the login note and disable the same controls, so that I know why.
44. As a person on a phone, I want the picker to fit the visible area above the on-screen keyboard, so that the list, the stepper and the buttons stay reachable.
45. As a person on a phone, I want the filter not to take focus when the picker opens, so that the keyboard does not cover the list before I want to type.
46. As a person on desktop, I want the filter to take focus when the picker opens, so that I can type at once.
47. As a person using the keyboard, I want up and down to move through the rows, and left and right to step the effort, so that I can pick without the mouse.
48. As a person using the keyboard, I want Enter on a row to apply it in a draft or stage it in a chat, and Enter on Switch to open the confirm, so that every step is reachable by key.
49. As a person who presses Escape with the picker open, I want it to close and drop a staged pick, with focus back on the model button, so that I know where I am.
50. As a person who presses Escape in the confirm over the picker, I want only the confirm to close, with focus on Switch and my staged pick still there, so that I can change my mind about the cost without losing the pick.
51. As a person whose Codex Design start or resume is refused for a v1 model, I want a dialog with the shared picker body (Codex models only, no tabs), Cancel and "Use model", so that I can pick another model and retry.
52. As a person whose Codex worker model is a v1 model, I want the plain dialog "Change the worker model" with Open Settings and Close, so that I fix the Setting where it lives.
53. As a person on the Settings Models page, I want one cell per tier that shows the model and effort (for example "Opus 5.5 · High"), so that I read a tier at a glance.
54. As a person on the Settings Models page, I want a click on the cell to open the shared picker for that agent (no tabs), so that I choose from the same list.
55. As a person on the Settings Models page, I want a pick to save at once and close the picker, so that there is no Save button.
56. As a person on the Settings Models page, I want the top row ("Default" globally, "Use global (<value>)" in a project, "Worker model" for the Judge) to clear only the model setting and keep the effort, so that the two settings stay independent.
57. As a person on the Settings Models page, I want the effort stepper to hold levels only, with a dim "Agent default" label (in a project "Global: <level>") while the effort is empty, so that I see what applies without a step that clears.
58. As a person on the Settings Models page with no model set, I want the stepper to offer the harness's levels (Claude low to max, Codex low to xhigh), so that I can set an effort alone.
59. As a person on the Settings Models page, I want one reset (↺) on the cell when the model or the effort is set, and it clears both settings, so that I can return the tier to its default in one tap.
60. As a person who saved a model name that is not in the list (an alias or a hand-edited id), I want it to show as its own checked row, so that the picker never hides what is saved.
61. As a person on the Settings Models page who types a name that matches no row exactly, I want a `Use "<text>"` row, so that I can still save a model the list does not know.
62. As a person who chooses the `Use "<text>"` row, I want a confirm that warns the name is not in the known model list, and the save only after I confirm, so that a typo does not become a setting.
63. As a person whose model list cannot be read, I want the picker to show the Default row and the current model only, so that the picker still opens and shows what is set.
64. As a person whose chat is switching models, I want the footer to show the target model name as plain text with the "switching" hint, so that I see what is coming and cannot open a second switch.
65. As a person on any surface, I want model names shown in one format everywhere, so that the same model never reads two ways.

## Implementation Decisions

### Shared button

- The button is today's chat footer model text button, used in the footer of a running chat and in the card header band of each draft. It replaces the draft's own pill.
- It shows only the short model name: the harness word and family prefix leave ("Opus 5.5", "GPT-5.5-Codex"). It never shows the effort, on any width.
- The short name comes from the one model-name formatter (the only code that formats a model). A new short form is added there; no component builds a name by itself. A raw id the formatter cannot prettify stays raw. The existing "(1M)" suffix stays.
- In a draft with the Default model the button shows the model the Default row stands for. When none is known it shows "Model".
- While a switch runs, the button is plain text showing the target model's short name, followed by the "switching" hint.
- The button carries an accessible name that says it opens the model picker, and the model name is its text.

### Shared picker

- One popover component serves every surface. It opens above or below its button on desktop and on phone alike. There is no bottom sheet.
- The popover's maximum height is the visual viewport height minus 16 px, read from `window.visualViewport` and updated on its `resize` event (the pattern of `useMenuRoom` in `webui/src/ui/command-menu/useMenuRoom.ts`), never from `dvh`. The list and form scroll inside the popover; the stepper and the Cancel and Switch buttons stay reachable by scrolling. Whether this holds with a real on-screen keyboard is not verified; it needs one check on a real iPhone.
- From top to bottom it holds:
  - the filter field "Filter models…";
  - sessions only: the "newer model" banner with "Use it", and under it the dim tier-settings line when it applies;
  - the flat list of rows;
  - the effort stepper;
  - drafts only: the Harness row with "Claude" and "Codex" tabs;
  - sessions and the Codex dialog only: a footer with Cancel (or Close) and Switch (or "Use model").
- It shows no key hints, on any device.
- The picker's inputs are small and surface-neutral: the model rows, the current or picked model and effort, a "top row" (label and what picking it means), an effort rule (the levels, and what an empty effort shows), and a way to apply. Each surface supplies them; the picker holds no knowledge of drafts, sessions or Settings.

### Model list and rows

- The list comes from the harness's model list route, which already answers for a harness with no session. Drafts and Settings read it with the harness; a session reads it with the session.
- The short list holds the newest model of each family (a row with no newer model) plus the current or picked model. "More models (N)" holds every other model; a model with no family goes there. N is the number of hidden rows. Families are ordered by their newest version (highest first, ties alphabetical) and models inside a family newest first, as today.
- "More models (N)" opens the full list in place. The row then reads "Fewer models" and closes it. Older models that have a newer one show dimmed in the full list.
- In a draft the first row is "Default" with the model it stands for dimmed beside it. A check marks the current pick. In a running chat the current model shows "current" on its row. In Settings the first row is the top row of that cell (see the Settings block).
- A failed or loading list shows the top row and the current model only. While the server still reads the list, the picker asks again until the list arrives, as today.

### Fuzzy filter

- The filter keeps its in-order, case-insensitive letter match and sorts the matches best first by the fuzzy score (lower is better), with the list order as the tie-break.
- With text in the filter, it searches every model, shows every match in one flat list best first, and hides the "More models" and "Fewer models" row. An empty filter returns the short list.
- When nothing matches, the list says "No model matches." (Settings adds its `Use "<text>"` row, see below.)
- The matched row for Enter is the first row of the filtered list.

### Effort stepper

- The stepper shows "‹ Medium ›": the current level between a left and a right arrow. The levels are the levels of the selected model. A model with no effort levels shows no stepper.
- The arrows stop at the ends: the arrow on the first or last level is disabled. The stepper never wraps.
- The effort rules of today stay: a wanted effort the model does not take falls back to the model's switch effort, else (Claude) the nearest lower level, else the lowest listed (the existing effort resolver).
- Drafts: with the Default row, the stepper shows the effort the tier launches with; when none is known it shows a dim "Agent default" label (not a step, never "Auto"). Stepping while the Default row is selected pins the tier's model in the draft, so the Default row becomes unchecked. A model change inside one harness keeps the effort pick; going back to Default clears it.
- An effort step in a draft applies at once and keeps the picker open. A model pick in a draft applies at once and closes the picker.
- Sessions: an effort step stages the pick. The staged effort starts as the chat's current effort.

### Drafts: New design, New chat, New session

- All three drafts use the shared button in their card header band (or the New session form's header row) and the shared picker with Claude and Codex tabs.
- A harness change resets the model and effort to Default in every draft. The Default row then names the new harness's tier model. No draft can hold a model of the other harness.
- The Design draft drops the "Project default (<harness>)" choice. The tabs show the harness that applies now (the project's when the draft has none). A click on a tab sets the harness explicitly for this draft; the draft no longer follows a later change of the project's harness. A draft that already has an explicit harness keeps it.
- Defaults come from the draft's tier: the Design draft uses the "strongest" tier, a chat the default tier. The Default row names that tier's model for the harness, or the probe's default when the project configures none.
- New session: the create route is called with the picked model and effort (empty for Default, so the default tier's model applies on the server). The form no longer picks a tier. The existing rule stays: an effort needs a model, so the client pins the tier model when the effort is stepped on Default.
- The model-select rule that a model change keeps the effort applies to all three drafts.

### Session switch

- Picking a model, stepping the effort or pressing "Use it" stages the pick and changes nothing else. Switch is enabled only when the staged model or effort differs from the current one.
- "Use it" stages the chat's newest model with the effort the server says it keeps (empty means the model's default effort). The banner text reads "<model> is out. Keeps effort <level>." (or says the model's default effort is used when no level is kept).
- Cancel drops the staged pick and closes the picker.
- Switch with a chat that has history opens the shared confirm, anchored to the Switch button. Title "Switch to <model>?", text the token cost warning ("Changing the model costs tokens. The whole chat is sent again at the new model's price."), buttons "Cancel" and "Switch model". Confirming sends the switch (with the chat's state token) and closes the picker. A chat with no history switches at once with no confirm. The warning no longer sits inside the picker.
- The confirm shows "n" and "y" key hints on phones too, as the shared confirm does everywhere. Hiding them is a separate follow-up and not part of this spec.
- A refusal from the switch route shows inside the picker as today. A Codex v1 refusal for the model in a chat opens the plain worker dialog when the refused role is the worker.
- The command that opens the switcher by chord or palette opens this same picker, anchored to the chat's footer button.

### Blocked states

- The picker reads why a switch cannot run from the shared rule (the chat is working, switching, stopped or exited) and from the Claude login gate.
- When blocked: the filter, rows, stepper and Switch are disabled, the note says why ("The agent is working. Wait until it is idle to switch.", "Resume the session to switch.", or the login note), and the footer shows "Close" instead of "Cancel". The disabled Switch has that note as its reason, also on a phone with the keyboard open (the note stays above the list inside the visible area).

### Codex pick dialog and worker dialog

- The Codex pick dialog opens when the server refuses a Design start or resume on a Codex v1 model. It has no button to anchor to, so it is a centered dialog holding the shared picker body: Codex models only, no tabs, no "current" row, the effort starting on the model's default, Cancel and "Use model". "Use model" retries the refused action with the pick.
- Cancel, Escape and a click on the backdrop close it and answer the refused action with its refusal, as today.
- The worker model dialog stays a plain message with an "Open Settings" link and Close.

### Settings Models page

- Each tier row has one joined cell instead of a Model and an Effort cell. The Effort column goes away. The cell shows the model and effort (for example "Opus 5.5 · High"). The model key and the effort key stay independent settings, so the cell can show no model beside a set effort.
- The cell is the shared button for that table's agent. It opens the shared picker with that agent's list and no tabs. Only Claude and Codex have model lists.
- The picker's top row is "Default" in global scope, "Use global (<value>)" in a project, and "Worker model" for the Judge row. Choosing it clears the model setting only and keeps the effort.
- A pick writes the model setting at once and closes the picker, with no Cancel or Save. A stepper step writes the effort setting at once and keeps the picker open.
- The stepper holds levels only (no clear step). An empty effort shows a dim "Agent default" label ("Global: <level>" in a project) until the person steps to a level. With no model set, the stepper uses the harness-wide levels.
- One ↺ on the cell shows when the model or the effort is set. It clears both settings (in a project it removes both keys).
- A saved value that is not in the list (an alias, a hand-edited id or an older model) shows as its own checked row.
- The Use-text row: when the filter has text that matches no row exactly, a `Use "<text>"` row appears (Settings only). Choosing it opens the shared confirm, which warns that the name is not in the known model list. The setting is written only after the person confirms; cancelling the confirm returns to the picker with the filter text kept.
- The alias note under the table (an alias that resolves to a model that is not the family's newest) stays.
- Saving and its refusal follow today's cell rules: the server's refusal for a key shows under the cell.

### Layers, focus and Escape

- Every open picker registers as a layer, so Escape closes only the top layer.
- Escape with only the picker open closes it, drops a staged pick and returns focus to the button that opened it.
- A confirm over the picker (the Switch confirm, the Settings Use-text confirm) is the top layer: Escape closes only it. Focus returns to the control that opened it (Switch, or the filter field in Settings), and the staged pick or filter text stays.
- With the filter focused, Escape still closes the picker (it does not clear the text first).
- Opening the picker moves focus to the filter on desktop and to the picker body (not the filter) on a phone. Closing returns focus to the button, including when a pick closes a draft picker.
- A focus move that the app causes (the composer takes focus when a switch settles) does not close the picker. A click outside closes it, as today.

### Counts and where they show

- "More models (N)" is the only count. N is the number of rows outside the short list for the current harness and list. It is not shown when the filter has text, and it is not shown when N is 0.
- The count is not repeated elsewhere; the button, the banner and the confirm carry no count.

### Server

- The web create route already takes a model and an effort and refuses an effort with no model. No route or wire change is needed. The web client's create body type gains the two fields.
- The server gains tests for the route with a model and effort and with an effort and no model. The fixture's fake model lists already cover the harness lists.

## Testing Decisions

A good test checks what the person sees and what is sent, not component internals.

Seams:

- **The shared picker component, in vitest with a fake model list and a fake write** (the existing picker test file's style). It covers rows, the short list and "More models (N)", the filter and its ranking, the stepper, staging, Cancel, Escape layers, blocked states, the top row and the Use-text row. Reason: it is the highest seam that owns all the new rules, so each surface needs only a thin test.
- **Each surface's host in vitest.** The draft pages and the New session form (what they hand to start and create), the footer button, the Settings cell (what it writes and clears) and the Codex dialog (what it retries). Reason: these own the surface rules (harness reset, Default row, top row, ↺).
- **The model name formatter in vitest** (a table of ids to short names). Reason: it is the one formatter.
- **A Go test of the web create route.** Reason: the route is the contract New session now uses.
- **Playwright flows** only for what vitest cannot show: the real popover placement, phone width with the keyboard open and the confirm over the picker. The existing flows that open the old picker, draft settings and the Settings Models cell are updated, not added.

Prior art: the existing picker unit tests, the footer tests, the Models table tests, the Settings page tests, the create route tests, and the Playwright flows 205 (model switch), 209 (chat draft), 26 (new design form), 85 (create session) and 95 (new session tiers).

## New e2e flows

New e2e flows: 1

1. **Settings model picker.** Scenario `settings` at 1280 px and 390 px. The flow opens a tier cell, picks a model (saved at once, the cell reads "<model> · <effort>"), steps the effort, picks the top row (the model key is cleared and the effort kept), types a name that is not in the list and confirms the `Use "<text>"` row, and presses ↺ (both keys are removed from the config). Vitest cannot cover it because it needs the real server writes and the config file, and the phone layout of the popover. The draft and chat flows above are updated rather than added.

## Verification

Flow numbers refer to the web e2e flow catalog. Scenario names are gxfixture scenarios that exist today: `model-switch`, `chat-draft`, `settings`, `fork-source`. The flow named under "new flows" below does not exist yet and becomes an implementation ticket.

**Shared button and names (stories 1 to 4, 64, 65).**
- Flows: 205 (Model switch) on the `model-switch` scenario at 1280 px: the footer button reads the short model name with no effort and, during a switch, the target name and "switching"; 209 (Chat draft page) on `chat-draft`: the draft header button reads the short model name.
- Checks: the model-name and footer vitest tests pass (`gx brief -C webui vitest run` on those files), with the short-name table covering a Claude id, a Codex id, a "(1M)" id and a raw id.
- New flows or scenarios: none.

**Picker list, filter and counts (stories 7 to 19, 63).**
- Flows: 205 opens the picker on the Codex chat with an outdated model and filters it; 209 opens the draft picker and picks a model.
- Checks: the picker vitest file (`gx brief -C webui vitest run`) covers the short list, "More models (N)", "Fewer models", the dimmed older rows, a filter that hides the More row and ranks best first, "No model matches." and a failed list (Default row and current model only).
- New flows or scenarios: none.

**Drafts (stories 20 to 32).**
- Flows: 209 on `chat-draft` (a Codex draft launches `codex` with the picked model and effort; a harness tab click resets the model and effort to Default); 26 (New design form) opens the Design draft and shows the tabs for the project's harness; 85 (Create session) and 95 (New session) start a session with a picked model and effort and check the launch.
- Checks: the draft pages' and New session form's vitest tests pass (`gx brief -C webui vitest run`); `go test ./server/sessions -run WebCreate` (the new route test) passes: a create with a model and effort starts on them, an effort with no model is refused.
- New flows or scenarios: none.

**Session switch, confirm and blocked states (stories 33 to 43, 64).**
- Flows: 205 on `model-switch`: `{leader} m` opens the picker, a pick stages (the footer still shows the old model), Switch is disabled until the pick differs, Cancel drops the pick, Switch on a chat with history opens the confirm with the token cost warning and "Switch model" switches, a chat with no history switches with no confirm, the busy note disables the controls and shows "Close", and "Resume the session to switch." shows after `gx agents stop`.
- Checks: the picker vitest file above covers "Use it" staging and the tier-settings line.
- New flows or scenarios: none.

**Phone and keyboard (stories 5, 6, 44 to 50).**
- Flows: 205 at 390 px on `model-switch` is added to the same flow's phone steps; the Mock states below hold the look.
- Checks: vitest covers that no key hint renders, that the filter is focused on desktop and not on a phone, that the popover's maximum height follows a mocked `visualViewport.height` minus 16 px, and the arrow, Enter and Escape rules including Escape with the confirm over the picker.
- New flows or scenarios: the phone steps are part of the updated flow 205; no new flow.

**Codex pick dialog and worker dialog (stories 51, 52).**
- Flows: none. No catalog flow covers the Codex v1 refusal today; the dialog is covered by vitest only.
- Checks: vitest covers the dialog (Codex models only, no tabs, "Use model" retries, Cancel answers the refusal) and the worker dialog (message, Open Settings, Close).
- New flows or scenarios: none.

**Settings Models page (stories 53 to 62).**
- Flows: the settings page flow's Models cell steps (updated for the joined cell); the new flow "Settings model picker" below.
- Checks: the Models table and Settings page vitest tests pass (`gx brief -C webui vitest run`), covering the joined cell text, the top row per scope, a pick that saves at once, the stepper's "Agent default" label, one ↺ clearing both keys, the not-in-list checked row and the `Use "<text>"` confirm.
- New flows or scenarios: "Settings model picker" (scenario `settings`, 1280 px and 390 px), described under New e2e flows.

**Mock states** (the look; entries above refer to a state by name):
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/01-picker-look.html`, state `draft-desktop`, 1280, fixture `fork-source`, parts model-picker, picker-filter, more-models, effort, harness-row, harness, composer, session-header.
- the same file, state `draft-more-models-desktop`, 1280, fixture `fork-source`, parts model-picker, picker-filter, more-models, effort, harness-row, harness, composer, session-header.
- the same file, state `draft-phone`, 390, fixture `fork-source`, parts model-picker, picker-filter, more-models, effort, harness-row, harness, composer, session-header.
- the same file, state `session-desktop`, 1280, fixture `fork-source`, parts model-picker, picker-filter, latest-model, more-models, effort, switch-bar, composer, session-header.
- the same file, state `session-staged-desktop`, 1280, fixture `fork-source`, parts model-picker, picker-filter, latest-model, more-models, effort, switch-bar, composer, session-header.
- the same file, state `session-confirm-desktop`, 1280, fixture `fork-source`, parts model-picker, picker-filter, latest-model, more-models, effort, switch-bar, composer, session-header.
- the same file, state `session-phone`, 390, fixture `fork-source`, parts model-picker, picker-filter, latest-model, more-models, effort, switch-bar, composer, session-header.
- the same file, state `session-confirm-phone`, 390, fixture `fork-source`, parts model-picker, picker-filter, latest-model, more-models, effort, switch-bar, composer, session-header.

## Out of Scope

- The shared confirm's "n" and "y" key hints on phones: a separate follow-up.
- The worker model dialog stays a plain message (no picker): the worker model is a Setting.
- Model lists for harnesses other than Claude and Codex.
- Any change to the server's model list, switch or tier rules.
- The TUI. This spec covers the web UI only.

## Further Notes

- The look is the Person's pick "look D, the compact menu", stored as the mock above. Only the picker body was prototype code in the mock; the button, composer, footer and confirm are the app's own components.
- The charting defaults hold: the fuzzy filter ranks best first, and "Switch to latest", the blocked note and the login note stay in the shared picker for a running chat only. The token cost warning moves to the Switch confirm.
