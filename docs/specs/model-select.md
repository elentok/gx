# Model select

## Problem Statement

The web UI has two model pickers that look very different, and neither looks good. The draft forms (New design, New chat, New session) use a pill that opens a popover with three native selects (Harness, Model, Effort); its model select lists only the tier models. A running chat opens a large, cluttered picker over its footer model button, with family groups, a token cost warning, key hints and a long footer. The Settings Models page uses a plain text field per cell.

The two buttons that open them also differ: the draft pill reads "Claude Opus 5.5 · Medium", the chat footer reads a short family name plus the effort when the screen is wide. The person cannot filter by fuzzy typing in a draft, and the keyboard hints take space on phones, where there is no keyboard shortcut to use. Model names also read in more than one form across the app.

## Solution

One shared model picker and one shared button that opens it, used everywhere a model is chosen: the three draft forms, the model switch in a running chat, the Codex pick dialog and the Settings Models page.

- The button is the chat footer's model text button. It shows only the short model name ("Opus 5.5", "GPT-5.5-Codex"), never the effort or a family prefix.
- The picker is one compact popover: a filter on top, a flat list of the newest models, "More models (N)" for the rest, the effort as a "‹ Medium ›" stepper, and (drafts only) Claude and Codex tabs. New session also shows a small group of tier rows at the top.
- Every surface shows a model by one short name ("Opus 5.5") from one formatter.
- The filter is a fuzzy filter that ranks matches best first.
- The picker shows no key hints anywhere. Arrow keys, Enter and Escape still work.
- A draft applies a pick at once. A running chat stages the pick behind Cancel and Switch, and Switch opens the shared confirm with the token cost warning (only when the chat has history). The Settings Models page saves a pick at once.

## User Stories

1. As a person writing a new design, I want one small button that shows only the model name, so that the draft header is calm and I see what will run.
2. As a person writing a new chat, I want the same button and picker as in the design draft, so that I learn the control once.
3. As a person starting a new session from the Agents page, I want the same button and picker, with the tier rows on top, so that no form feels different and I can still start on a tier.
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
26. As a person in a draft where no effort is known, I want a dim "Agent default" label instead of a step, so that I know the agent decides and "Auto" does not suggest a guess. When the Default row also names no model, I want the label alone with no arrows and nothing pinned until I pick a model.
27. As a person in a draft who changes the model inside one harness, I want my effort pick kept, so that I do not step again.
28. As a person in a draft who steps the effort while the Default row is selected and the tier's model is known, I want the tier's model pinned, so that the effort has a model to belong to (the server refuses an effort with no model).
29. As a person in a draft, I want an effort step to apply at once and keep the picker open, so that I can step more than once.
30. As a person choosing a model with no effort levels, I want no stepper, so that I do not see a control that does nothing.
31. As a person at the first or last effort level, I want the arrow on that side disabled, so that the stepper never wraps.
32. As a person starting a new session, I want the tier, or the model and effort, I picked to reach the new session, so that it runs on what I chose.
33. As a person in a running chat, I want to pick a model and have nothing change yet, so that I can look before I commit.
34. As a person in a running chat, I want Switch to stay disabled until my pick differs from the current model or effort, with a dim line under the buttons ("Pick another model or effort"), so that I cannot switch to what I already have and I see why.
35. As a person in a running chat, I want Cancel to drop my pick and close the picker, so that I can back out.
36. As a person in a running chat with history, I want Switch to open the shared confirm with the token cost warning, so that I know the switch costs tokens before I accept.
37. As a person in a running chat with no messages, I want Switch to switch with no confirm, so that there is no warning about a cost that does not exist.
38. As a person in a running chat whose model has a newer one, I want a banner "<model> is out. Keeps effort <level>." with a "Use it" button, with the model in its short name ("Opus 5.5"), so that I can stage the newest model in one tap.
39. As a person who pressed "Use it", I want the pick staged, not switched, so that Switch and the confirm still guard the cost.
40. As a person whose settings still use an outdated model for a tier, I want the "Settings use <model> for the <tier> tier" line under the banner, with its Open Models settings link, so that I know the switch does not change Settings.
41. As a person whose chat is working, stopped or exited, I want the picker to show why I cannot switch and disable the rows, the filter, the stepper and Switch, so that I am not tricked into a switch the server refuses.
42. As a person who cannot switch, I want "Close" in place of "Cancel", so that the only action matches what the picker can do.
43. As a person whose Claude login is missing, I want the picker to show the login note and disable the same controls, so that I know why.
44. As a person on a phone, I want the picker to fit the visible area above the on-screen keyboard, so that the list, the stepper and the buttons stay reachable.
45. As a person on a phone, I want the filter not to take focus when the picker opens, so that the keyboard does not cover the list before I want to type.
46. As a person on desktop, I want the filter to take focus when the picker opens, so that I can type at once.
47. As a person using the keyboard, I want up and down to move through the rows, and left and right to step the effort while the filter is empty and focus is in the filter or on a list row, so that I can pick without the mouse. On the Claude and Codex tabs, left and right move between the tabs.
48. As a person using the keyboard, I want Enter on a row to apply it in a draft or stage it in a chat, and Enter on Switch to open the confirm, so that every step is reachable by key.
49. As a person who presses Escape with the picker open, I want it to close and drop a staged pick, with focus back on the model button, so that I know where I am.
50. As a person who presses Escape in the confirm over the picker, I want only the confirm to close, with focus on Switch and my staged pick still there, so that I can change my mind about the cost without losing the pick.
51. As a person whose Codex Design start or resume is refused for a v1 model, I want a dialog with the shared picker body (Codex models only, no tabs), Cancel and "Use model", so that I can pick another model and retry.
66. As a person starting a new session, I want a small group of tier rows at the top of the picker (for example "Strongest (Opus 5.5)"), so that I can start on a tier, while any model row I pick is sent as a model, even when a tier row holds the same model.
67. As a person who types in the filter, I want left and right to move the text cursor once the filter has text, so that I can edit what I typed.
68. As a person who confirmed a Switch, or switched a chat that has no history, I want focus on the composer, so that I can write the next message at once.
69. As a person who closes the Codex pick dialog with a pick, Cancel or Escape, I want focus back on the element that had it before the dialog opened, when that element is still on the page, so that I do not lose my place. When it is gone, the page the retry opened or moved to applies its own focus rule.
70. As a person in the Codex pick dialog, I want "Use model" disabled, with a dim reason line, until I pick a model other than the refused one, so that I cannot retry with the model that failed.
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
65. As a person on any surface, I want model names shown in one short format ("Opus 5.5") everywhere (button, list rows, banner, confirm, tier-settings line, Default row and Settings cell), so that the same model never reads two ways.

## Implementation Decisions

### Shared button

- The chat footer button is today's chat footer model text button. The draft button is its own 12 px dim button in the card header band of each draft (test id `draft-model-button`; gx:model-select-impl/06, 06a1, 07a). It replaces the draft's own pill. The accessible-name rule below holds for both.
- It shows only the short model name: the harness word and family prefix leave ("Opus 5.5", "GPT-5.5-Codex"). It never shows the effort, on any width.
- The short name comes from the one model-name formatter, `webui/src/modelName.ts` (the only code that formats a model). A new short form is added there; no component builds a name by itself. A raw id the formatter cannot prettify stays raw. The existing "(1M)" suffix stays.
- Every surface uses that short form: the button, the list rows, the banner ("Opus 5.5 is out."), the confirm title ("Switch to Opus 5.5?"), the tier-settings line, the Default row's dim name, the tier rows and the Settings cell ("Opus 5.5 · High").
- In a draft with the Default model the button shows the model the Default row stands for. When none is known it shows "Model".
- While a switch runs, the button is plain text showing the target model's short name, followed by the "switching" hint.
- The button carries an accessible name that says it opens the model picker, and the model name is its text.

### Shared picker

- One popover component serves every surface. It opens above or below its button on desktop and on phone alike. There is no bottom sheet. Its accessible name is "Choose model" on every surface (drafts, sessions, Settings and the Codex dialog). The Switch confirm's accessible name is its title "Switch to <model>?" (`ConfirmHost` sets the title as the name); "Switch model" is the name of its confirm button only (gx:model-select-impl/10).
- "On a phone" is the existing rule `useDevice() === "phone"` (used by `webui/src/settings/ModelsTable.tsx:141`). Focus, sizing and the tests use that one rule.
- The popover's maximum height is the visual viewport height minus 16 px, read from `window.visualViewport` and updated on its `resize` event (the pattern of `useMenuRoom` in `webui/src/ui/command-menu/useMenuRoom.ts`), never from `dvh`. The list and form scroll inside the popover; the stepper and the Cancel and Switch buttons stay reachable by scrolling.
- Known risk: the fit above the on-screen keyboard is not verified on a real iPhone (headless Chromium opens no keyboard). The Person checks it on a real iPhone after the build; it is not an implementer step.
- From top to bottom it holds:
  - the filter field "Filter models…";
  - sessions only: the "newer model" banner with "Use it", and under it the dim tier-settings line when it applies;
  - New session only: the tier rows (see Model list and rows);
  - the flat list of rows;
  - the effort stepper;
  - drafts only: the Harness row with "Claude" and "Codex" tabs;
  - sessions and the Codex dialog only: a footer with Cancel (or Close) and Switch (or "Use model"), and under the buttons a dim line that says why Switch or "Use model" is disabled when it is.
- It shows no key hints, on any device.
- The picker's inputs are small and surface-neutral: the model rows, the current or picked model and effort, a "top row" (label and what picking it means), an effort rule (the levels, and what an empty effort shows), and a way to apply. Each surface supplies them; the picker holds no knowledge of drafts, sessions or Settings.

### Model list and rows

- The list comes from the harness's model list route, which already answers for a harness with no session. Drafts and Settings read it with the harness; a session reads it with the session.
- The short list holds the newest model of each family (a row with no newer model) plus the current or picked model. "More models (N)" holds every other model; a model with no family goes there. N is the number of hidden rows. Families are ordered by their newest version (highest first, ties alphabetical) and models inside a family newest first.
- "More models (N)" opens the full list in place. The row then reads "Fewer models" and closes it. Older models that have a newer one show dimmed in the full list.
- New session shows its tier rows at the top, below the "Default" row: today's tiers as `tierOptions` (`webui/src/agents/tierOptions.ts`) builds them, "<Tier> (<short model name>)" (for example "Strongest (Opus 5.5)"), or the bare tier label when the project's tier model for the harness is not known. The "Default" row stands for the default tier ("Worker"), so the Worker tier has no row of its own. A tier row is checked while the form holds that tier and no model row is picked; a model row sends a model and is the only row checked (see New session).
- In a draft the first row is "Default" with the model it stands for dimmed beside it. A check marks the current pick. In a running chat the current model shows "current" on its row. In Settings the first row is the top row of that cell (see the Settings block).
- A failed or loading list shows the top row and the current model only. While the server still reads the list, the picker asks again every 1.5 seconds until the list arrives.

### Fuzzy filter

- The filter keeps its in-order, case-insensitive letter match and sorts the matches best first by the fuzzy score (lower is better), with the list order as the tie-break.
- With text in the filter, it searches every model, shows every match in one flat list best first, and hides the "More models" and "Fewer models" row (and the New session tier rows). An empty filter returns the short list.
- When nothing matches, the list says "No model matches." (Settings adds its `Use "<text>"` row, see below.)
- The matched row for Enter is the first row of the filtered list.

### Effort stepper

- The stepper shows "‹ Medium ›": the current level between a left and a right arrow. The levels are the levels of the selected model. A model with no effort levels shows no stepper.
- The arrows stop at the ends: the arrow on the first or last level is disabled. The stepper never wraps.
- The effort rules: a wanted effort the model does not take falls back to the model's switch effort, else (Claude) the nearest lower level, else the lowest listed (the existing effort resolver).
- Drafts: with the Default row, the stepper shows the effort the tier launches with; when none is known it shows a dim "Agent default" label (never "Auto"). Stepping while the Default row is selected pins the tier's model in the draft, so the Default row becomes unchecked (New session keeps its tier row checked, see New session). When the Default row names no model (no known effort and no known tier model), the draft shows the dim "Agent default" label alone: no arrows, and nothing is pinned until a model is picked. A model change inside one harness keeps the effort pick; going back to Default clears it.
- The keys: left and right step the effort only while the filter is empty and focus is in the filter or on a list row. Once the filter has text, they move the text cursor and do not step. On the Claude and Codex tabs they move between the tabs (a harness change resets the model and effort), and on the stepper's own arrow buttons they do nothing extra.
- An effort step in a draft applies at once and keeps the picker open. A model pick in a draft applies at once and closes the picker.
- Sessions: an effort step stages the pick. The staged effort starts as the chat's current effort.

### Drafts: New design, New chat, New session

- All three drafts use the shared button in their card header band (or the New session form's header row) and the shared picker with Claude and Codex tabs.
- A harness change resets the model and effort to Default in every draft. The Default row then names the new harness's tier model. No draft can hold a model of the other harness.
- The Design draft has no "Project default (<harness>)" choice. The tabs show the harness that applies (the project's when the draft has none). A click on a tab sets the harness explicitly for this draft, and the draft then keeps it when the project's harness changes. A draft that has an explicit harness keeps it.
- Defaults come from the draft's tier: the Design draft uses the "strongest" tier, a chat the default tier. The Default row names that tier's model for the harness, or the probe's default when the project configures none.
- New session keeps its tier pick (Decision: the tier is stored on the session and resume keeps it, `webui/e2e/agents-tiers.e2e.ts:58,71`). The picker lists the tier rows (see Model list and rows). The create route is called with `tier` and `harness`, plus `model` and `effort` when they are set (the route takes all of them together):
  - the Default row sends the default tier ("worker") with no model, so the tier's model applies on the server;
  - a tier row sends that tier with no model;
  - any model row sends that model (and the effort), with the default tier, also when a tier row holds the same model. Only that model row is checked. A tier row is the only way to start on a tier, so the form does not map a picked model to the tier that holds it;
  - an effort needs a model, so a step on the Default row or on a tier row sends the held tier plus that tier's model and the effort; the row for that tier stays checked;
  - a harness change resets the form to the Default row.
  When the tier's model is not known, the effort shows the dim "Agent default" label alone, as in the other drafts.
- The model-select rule that a model change keeps the effort applies to all three drafts.
- The Chat draft card has a Composer menu (⋯) with Cancel, from the draft-phone mock (gx:model-select-impl/06a4). Cancel removes the draft, with the same confirm as Remove when the draft has content.

### Session switch

- Picking a model, stepping the effort or pressing "Use it" stages the pick and changes nothing else. Switch is enabled only when the staged model or effort differs from the current one. While it is disabled for that reason, a dim line under the buttons reads "Pick another model or effort".
- "Use it" stages the chat's newest model with the effort the server says it keeps (empty means the model's default effort). The banner text reads "<model> is out. Keeps effort <level>." (or says the model's default effort is used when no level is kept).
- Cancel drops the staged pick and closes the picker.
- Switch with a chat that has history opens the shared confirm, anchored to the Switch button. Title "Switch to <model>?", text the token cost warning ("Changing the model costs tokens. The whole chat is sent again at the new model's price."), buttons "Cancel" and "Switch model". Confirming sends the switch (with the chat's state token), closes the picker and moves focus to the composer. A chat with no history switches at once with no confirm, closes the picker and moves focus to the composer. The warning sits in the confirm only, not in the picker.
- The confirm shows "n" and "y" key hints on phones too, as the shared confirm does everywhere. Hiding them is a separate follow-up and not part of this spec.
- A refusal from the switch route shows inside the picker. A Codex v1 refusal for the model in a chat opens the plain worker dialog when the refused role is the worker.
- The command that opens the switcher by chord or palette opens this same picker, anchored to the chat's footer button.

### Blocked states

- The picker reads why a switch cannot run from the shared rule (the chat is working, switching, stopped or exited) and from the Claude login gate.
- When blocked: the filter, rows, stepper and Switch are disabled, the note says why ("The agent is working. Wait until it is idle to switch.", "Resume the session to switch.", or the login note), and the footer shows "Close" instead of "Cancel". The disabled Switch has that note as its reason (the blocked case keeps its own reason and shows no "Pick another model or effort" line), also on a phone with the keyboard open (the note stays above the list inside the visible area).

### Codex pick dialog and worker dialog

- The Codex pick dialog opens when the server refuses a Design start or resume on a Codex v1 model. It has no button to anchor to, so it is a centered dialog holding the shared picker body: Codex models only, no tabs, no "current" row, the effort starting on the model's default (it shows "Medium", `DEFAULT_EFFORT`, before any pick), Cancel and "Use model". The dialog has no × button (gx:model-select-impl/12a1). "Use model" retries the refused action with the pick.
- "Use model" starts disabled, with no row picked. It stays disabled while no model is picked and while the picked model is the refused one. A dim line under the buttons says why: "Pick a model" with no pick, "Pick a model other than <short name of the refused model>" with the refused model picked. When the refusal names no model (the refused model is empty), "Use model" enables on any pick and only the "Pick a model" line applies.
- Cancel, Escape and a click on the backdrop close it and answer the refused action with its refusal.
- On open, focus moves into the dialog body, on desktop and on a phone alike (`focusFilter={false}`, gx:model-select-impl/12a1). On any close (a pick that retries, Cancel, Escape, the backdrop), focus returns to the element that had it before the dialog opened, only when that element is still in the document. After a successful retry that opens or moves to a session, the opened page's own focus rule applies.
- The worker model dialog stays a plain message with an "Open Settings" link and Close.

### Settings Models page

- Each tier row has one joined cell instead of a Model and an Effort cell. The Effort column goes away. The cell shows the model and effort (for example "Opus 5.5 · High"). The model key and the effort key stay independent settings, so the cell can show no model beside a set effort.
- The cell is the shared button for that table's agent. It opens the shared picker with that agent's list and no tabs. Only Claude and Codex have model lists.
- The picker's top row is "Default" in global scope, "Use global (<value>)" in a project, and "Worker model" for the Judge row. Choosing it clears the model setting only and keeps the effort.
- A pick writes the model setting at once and closes the picker, with no Cancel or Save. A stepper step writes the effort setting at once and keeps the picker open.
- The stepper holds levels only (no clear step). An empty effort shows a dim "Agent default" label ("Global: <level>" in a project) until the person steps to a level. With no model set, the stepper uses the harness-wide levels.
- One ↺ on the cell shows when the model or the effort is set. It clears both settings (a global reset writes `""` to both keys, in a project it removes both keys).
- A saved value that is not in the list (an alias, a hand-edited id or an older model) shows as its own checked row.
- The Use-text row: when the filter has text that matches no row exactly, a `Use "<text>"` row appears (Settings only). Choosing it opens the shared confirm, which warns that the name is not in the known model list. The setting is written only after the person confirms; cancelling the confirm returns to the picker with the filter text kept.
- The alias note under the table (an alias that resolves to a model that is not the family's newest, `aliasNote` in `webui/src/settings/aliasNote.ts`) shows as it does for any Claude model key.
- Saving and its refusal follow the cell rules (`writeErrorText` in `webui/src/settings/ModelsTable.tsx`): the server's refusal for a key shows under the cell.

### Layers, focus and Escape

- Every open picker registers as a layer, so Escape closes only the top layer.
- Escape with only the picker open closes it, drops a staged pick and returns focus to the button that opened it. Cancel does the same.
- A confirm over the picker (the Switch confirm, the Settings Use-text confirm) is the top layer: Escape closes only it. Focus returns to the control that opened it (Switch, or the filter field in Settings), and the staged pick or filter text stays.
- With the filter focused, Escape still closes the picker (it does not clear the text first).
- Opening the picker moves focus to the filter on desktop and to the picker body (not the filter) on a phone. The exception is the draft pickers, which pass `focusFilter` and focus the filter on a phone too (gx:model-select-impl/06a3, draft-phone mock); story 45 holds for sessions and Settings. Closing returns focus to the button that opened it, including when a pick closes a draft picker or the Settings picker. The exceptions: after a confirmed Switch, or a Switch on a chat with no history, focus goes to the composer; and the Codex pick dialog (see its block) returns focus to the element focused before it opened, when that element is still in the document. The picker stays surface-neutral: it takes one input, "where focus goes after an apply that closes", whose default is the opening button. The session host passes the composer through the existing prompt focus path (`webui/src/agents/promptFocus.ts`, with a new switch trigger), not a page search.
- A focus move that the app causes while the picker is open does not close it (the anchored popover ignores focus-outside). A click outside closes it.

### Counts and where they show

- "More models (N)" is the only count. N is the number of rows outside the short list for the current harness and list. It is not shown when the filter has text, and it is not shown when N is 0.
- The count is not repeated elsewhere; the button, the banner and the confirm carry no count.

### Server

- The web create route already takes a model and an effort and refuses an effort with no model. No route or wire change is needed. The web client's create body type gains the two fields.
- The server gains two tests of the route, `TestWebSessionCreate_ModelAndEffort` (a create with a tier, a model and an effort starts on them and keeps the tier) and `TestWebSessionCreate_EffortWithoutModelRefused` (an effort with no model is refused as a bad request). The fixture's fake model lists already cover the harness lists.

## Testing Decisions

A good test checks what the person sees and what is sent, not component internals.

Seams:

- **The shared picker component, in vitest with a fake model list and a fake write** (the existing picker test file's style). It covers rows, the short list and "More models (N)", the filter and its ranking, the stepper, staging, Cancel, Escape layers, blocked states, the top row and the Use-text row. Reason: it is the highest seam that owns all the new rules, so each surface needs only a thin test.
- **Each surface's host in vitest.** The draft pages and the New session form (what they hand to start and create), the footer button, the Settings cell (what it writes and clears) and the Codex dialog (what it retries). Reason: these own the surface rules (harness reset, Default row, top row, ↺).
- **The model name formatter in vitest** (a table of ids to short names). Reason: it is the one formatter.
- **A Go test of the web create route.** Reason: the route is the contract New session uses.
- **Playwright flows** only for what vitest cannot show: the real popover placement, the phone popover under a shrunk visible height (the flow emulates a shrunk `visualViewport`, height 508 at 390x844 as probe 06 did; it opens no real keyboard) and the confirm over the picker. The existing flows that open the old picker, draft settings and the Settings Models cell are updated, not added.

Prior art: the existing picker unit tests, the footer tests, the Models table tests, the Settings page tests, the create route tests, and the Playwright flows 205 (model switch), 209 (chat draft), 26 (new design form), 85 (create session), 95 (new session tiers) and 200 (Settings page, global journey).

## New e2e flows

New e2e flows: 0

## Verification

Flow numbers refer to the web e2e flow catalog. Scenario names are gxfixture scenarios that exist today: `model-switch`, `chat-draft`, `settings`, `fork-source`, `design-model-tiers`. No new flow is added; every flow named here is an existing flow that is updated.

Shared button and names (stories 1 to 4, 64, 65)
- Flows: 205 (Model switch) on the `model-switch` scenario at 1280 px: the footer button reads the short model name with no effort and, during a switch, the target name and "switching" (stories 4, 64); 209 (Chat draft page) on `chat-draft`: the draft header button reads the short model name (stories 1, 2); 95 (New session tiers) on `design-model-tiers`: the New session button reads the short model name (story 3).
- Checks: the model-name and footer vitest tests pass (`gx brief -C webui vitest run` on those files), with the short-name table in `webui/src/modelName.ts`'s test covering a Claude id, a Codex id, a "(1M)" id and a raw id (story 65); the picker vitest file covers the banner, the confirm title, the tier-settings line, the list rows and the Default row in the short form, and the Models table test covers the Settings cell in the short form (story 65).
- New flows or scenarios: none.

Picker list, filter and counts (stories 7 to 19, 63)
- Flows: 205 opens the picker on the Codex chat with an outdated model and filters it; 209 opens the draft picker and picks a model.
- Checks: the picker vitest file (`gx brief -C webui vitest run`) covers each story:
  - 7: the filter field "Filter models…" is the top control;
  - 8: typing "o55" finds "Opus 5.5" by in-order letters;
  - 9: the best match is the first row and Enter picks it;
  - 10: the short list holds the newest model of each family;
  - 11, 12: "More models (N)" opens the full list in place and "Fewer models" folds it back;
  - 13: older models that have a newer one are dimmed in the full list;
  - 14: N equals the number of hidden rows, and the row is hidden when N is 0;
  - 15: an older current or picked model stays in the short list;
  - 16: a filter with text searches every model and hides the More row;
  - 17: a model with no family is under "More models";
  - 18: the Default row names its model dimmed;
  - 19: a check marks the current pick;
  - 63: a failed list shows the Default row and the current model only;
  - plus "No model matches." for a filter with no match.
- New flows or scenarios: none.

Drafts (stories 20 to 32, 66)
- Flows: 209 on `chat-draft` (a Codex draft launches `codex` with the picked model and effort; a harness tab click resets the model and effort to Default; stories 20 to 23, 27, 29); 26 (New design form) opens the Design draft and shows the tabs for the project's harness (story 24); 85 (Create session) starts a session with a picked model and effort and checks the launch (stories 21, 32); 95 (New session tiers) on `design-model-tiers` starts sessions from the Default row and the "Strongest (Opus)" tier row and checks the launch flags and the session's `tier`.
- Flow 95 steps to rewrite: `modelSelect` (it opens "Chat settings" and reads the `combobox "Model"` options) becomes a click on the model button that opens the `dialog "Choose model"`; the option list check becomes the rows (the "Default" row, then the Light and Strongest tier rows, "<Tier> (<short model name>)"); `selectOption({ label: "Claude Opus" })` becomes a click on the Strongest tier row; the Worker launch asserts `model` `claude-sonnet-5-5` and `effort` `medium`; the Strongest launch asserts `model` `opus` and `effort` `max` and the session's `tier` "strongest" (`agents-tiers.e2e.ts:58`); resume asserts the resumed session's `tier` is "strongest" (`agents-tiers.e2e.ts:71`); the last step (the footer text "Opus · max", which the model-name-only button does not show) opens the picker on the resumed chat and reads the stepper "‹ Max ›" with the model button reading the short Opus name.
- Checks: the draft pages' and New session form's vitest tests pass (`gx brief -C webui vitest run`), each named by story:
  - 20: a draft pick applies at once and closes the picker;
  - 21: the draft list holds the whole harness list, not only tier models;
  - 22, 23: the tabs switch the harness and the model and effort reset to Default (the harness reset is the same in all three drafts);
  - 25: the stepper on Default shows the tier's effort;
  - 26: a draft with no effort shows the dim "Agent default" label, and a draft whose Default row names no model shows the label with no arrows and pins nothing;
  - 27: a model change inside one harness keeps the effort pick;
  - 28: a step on the Default row pins the tier's model and unchecks Default;
  - 29: an effort step applies at once and the picker stays open;
  - 30: a model with no effort levels shows no stepper;
  - 31: the first and last levels disable their arrow and the stepper never wraps;
  - 32, 66: the New session form sends `tier`, `harness`, `model` and `effort` as the Default row, a tier row, another model row and an effort step on a tier row choose (the tier rows sit below the Default row and hide while the filter has text); a model row whose model equals a tier's model sends that model with the default tier and is the only row checked.
- Server check: `gx brief go-test ./server/sessions -run 'TestWebSessionCreate_(ModelAndEffort|EffortWithoutModelRefused)'` passes: a create with a model and effort starts on them (and keeps the tier), an effort with no model is refused.
- New flows or scenarios: none.

Session switch, confirm and blocked states (stories 33 to 43)
- Flows: 205 on `model-switch` (stories 33 to 37, 41, 42): `{leader} m` opens the picker, a pick stages (the footer still shows the old model), Switch is disabled until the pick differs and the dim line "Pick another model or effort" shows under the buttons, Cancel drops the pick, Switch on a chat with history opens the confirm with the token cost warning and "Switch model" switches and focus lands on the composer, a chat with no history switches with no confirm and focus lands on the composer, the busy note disables the controls and shows "Close", and "Resume the session to switch." shows after `gx agents stop`.
- Checks: the picker vitest file (`gx brief -C webui vitest run`), named by story:
  - 33: a pick stages and the current model stays unchanged;
  - 34: Switch is disabled while the pick equals the current model and effort, with the dim "Pick another model or effort" line, and enabled after a different pick;
  - 35: Cancel drops the staged pick and closes;
  - 36: Switch on a chat with history opens the confirm with the token cost warning;
  - 37: Switch on a chat with no history sends the switch with no confirm;
  - 38, 39: the banner "<short model> is out. Keeps effort <level>." has a "Use it" button that stages the newest model and effort and sends nothing;
  - 40: the tier-settings line and its "Open Models settings" link show when `latest_tiers` is not empty;
  - 41: a working, stopped or exited chat shows its note and disables the rows, the filter, the stepper and Switch, with no "Pick another model or effort" line;
  - 42: the blocked footer shows "Close" in place of "Cancel";
  - 43: a logged-out Claude shows the login note and the same disabled controls;
  - 64: the footer button is plain text with "switching" while a switch runs.
- Flow 205 helpers to rewrite (ran green against today's picker, 36.6 s, commit d7103e6c8): `openPicker` and `startSwitch` (they expect `dialog "Switch model"`, a `radiogroup "Model"` and a `Switch` button after a radio click; the picker's name is `dialog "Choose model"` and the confirm's is `dialog "Switch to <model>?"`, and "Switch model" is its confirm button), `switchDesign` (it finds the footer button by the ` · <effort>` suffix, which the short-name button lacks), the popover `Switch to <model>`, latest-note, tiers-note and "Choose another model" steps, and the effort `ArrowRight` step. The footer button keeps its `model-name-button` test id (`context-window.e2e.ts` counts it). Findings: branch `research/model-select-07`, `docs/research/model-select-07-model-switch-flow.md`.
- New flows or scenarios: none.

Phone and keyboard (stories 5, 6, 44 to 50, 67, 68)
- Flows: 205 at 390 px on `model-switch` is added to the same flow's phone steps. The flow shrinks the visible height as probe 06 did (a `visualViewport` height of 508 at 390x844), not with a real keyboard, and checks the popover fits inside it with the stepper and the buttons reachable (story 44). The look is the Mock states `draft-phone` (390, a draft with the picker open), `session-phone` (390, a chat picker) and `session-confirm-phone` (390, the Switch confirm over the picker), listed under Mock states.
- Known risk, checked by the Person after the build: the fit above a real on-screen keyboard (story 44) is not verified (claim C28 stays not verified). The Person opens the draft and chat pickers on a real iPhone with the keyboard open and checks that the list, the stepper and the buttons are reachable. This is not an implementer step.
- Checks: the picker vitest file covers, by story:
  - 5, 6: no key hint renders, on a phone (`useDevice() === "phone"`) or on desktop;
  - 44: the popover's maximum height follows a mocked `visualViewport.height` minus 16 px;
  - 45, 46: the filter is focused on desktop and not on a phone;
  - 47: up and down move the rows, left and right step the effort while the filter is empty and focus is in the filter or on a list row, and on a focused tab they move between the tabs and the effort stays;
  - 67: with text in the filter, left and right move the cursor and the effort stays;
  - 48: Enter on a row applies it in a draft or stages it in a chat, and Enter on Switch opens the confirm;
  - 49: Escape closes the picker, drops a staged pick and returns focus to the model button;
  - 50: Escape in the confirm over the picker closes only the confirm, focus returns to Switch and the staged pick stays;
  - 68: the picker closes and focus goes to the "where focus goes after an apply that closes" input, the opening button by default. The check that a confirmed Switch, and a Switch on a chat with no history, move focus to the composer lives in the session host's vitest test (through `promptFocus.ts`); flow 205 keeps its composer-focus step.
- New flows or scenarios: the phone steps are part of the updated flow 205; no new flow.

Codex pick dialog and worker dialog (stories 51, 52, 69, 70)
- Flows: none. No catalog flow covers the Codex v1 refusal today; the dialog is covered by vitest only.
- Checks: vitest on the picker host (`gx brief -C webui vitest run`), by story:
  - 51: the dialog lists Codex models only with no tabs and no "current" row, "Use model" retries the refused action with the pick, and Cancel, Escape and the backdrop answer the refusal;
  - 52: the worker dialog shows its message, "Open Settings" and "Close";
  - 69: after a pick, Cancel and Escape, focus returns to the element focused before the dialog opened while it is still in the document, and with that element removed focus is left to the opened page;
  - 70: "Use model" starts disabled with the dim line "Pick a model", stays disabled with "Pick a model other than <name>" while the refused model is picked, and enables on another model; with an empty refused model it enables on any pick and shows only "Pick a model".
- New flows or scenarios: none.

Settings Models page (stories 53 to 62)
- Flows: 200 (Settings page, global journey, `settings-page.e2e.ts`, scenario `settings`), whose Models steps (a cell saves on Enter, discards on Escape, writes `""` when saved empty, Reset removes the key, the judge model follows the worker; `CATALOG.md` lines 1315 to 1317) are rewritten for the joined cell and the picker. The rewritten steps: a click on a tier cell opens the `dialog "Choose model"`; a model pick saves at once and the cell reads "<short model> · <effort>" (stories 53 to 55); the effort stepper writes the effort key and keeps the picker open (story 57); the top row clears the model key and keeps the effort (story 56); a typed name not in the list shows the `Use "<text>"` row and the confirm, and the key is written only after the confirm (stories 61, 62); ↺ clears both keys (story 59): a global ↺ writes `""` to both, in a project it removes both keys (gx:model-select-impl/13, 19); the judge cell shows the "Worker model" top row and follows the worker; each check reads config.json. The flow's 390 px section checks the Models picker fits the phone width with no sideways scroll.
- Checks: the Models table and Settings page vitest tests pass (`gx brief -C webui vitest run`), by story:
  - 53: the joined cell text "Opus 5.5 · High";
  - 54: a click on the cell opens the picker for that agent with no tabs;
  - 55: a pick writes the model key at once and closes the picker;
  - 56: the top row per scope ("Default", "Use global (<value>)", "Worker model") clears the model key and keeps the effort;
  - 57: the stepper holds levels only, with "Agent default" ("Global: <level>" in a project) while the effort is empty;
  - 58: with no model set, the stepper holds the harness-wide levels (Claude low to max, Codex low to xhigh);
  - 59: one ↺ shows when the model or the effort is set and clears both keys (a global ↺ writes `""` to both, in a project it removes both);
  - 60: a saved name not in the list shows as its own checked row;
  - 61, 62: the `Use "<text>"` row opens the confirm and the write happens only after Confirm, and Cancel returns to the picker with the filter text kept;
  - the alias note and the per-key refusal under the cell still show.
- New flows or scenarios: none.

**Mock states**

The look; the entries above refer to a state by name.

- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `draft-desktop`, width 1280, fixture scenario `fork-source`, parts: model-picker, picker-filter, more-models, effort, harness-row, harness, composer, session-header.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `draft-more-models-desktop`, width 1280, fixture scenario `fork-source`, parts: model-picker, picker-filter, more-models, effort, harness-row, harness, composer, session-header.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `draft-phone`, width 390, fixture scenario `fork-source`, parts: model-picker, picker-filter, more-models, effort, harness-row, harness, composer, session-header.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `session-desktop`, width 1280, fixture scenario `fork-source`, parts: model-picker, picker-filter, latest-model, more-models, effort, switch-bar, disabled-reason, composer, session-header.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `session-staged-desktop`, width 1280, fixture scenario `fork-source`, parts: model-picker, picker-filter, latest-model, more-models, effort, switch-bar, composer, session-header.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `session-confirm-desktop`, width 1280, fixture scenario `fork-source`, parts: model-picker, picker-filter, latest-model, more-models, effort, switch-bar, composer, session-header.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `session-phone`, width 390, fixture scenario `fork-source`, parts: model-picker, picker-filter, latest-model, more-models, effort, switch-bar, disabled-reason, composer, session-header.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `session-confirm-phone`, width 390, fixture scenario `fork-source`, parts: model-picker, picker-filter, latest-model, more-models, effort, switch-bar, composer, session-header.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `new-session-desktop`, width 1280, fixture scenario `fork-source`, parts: model-picker, picker-filter, tier-row-light, tier-row-strongest, more-models, effort, harness-row, harness.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `new-session-phone`, width 390, fixture scenario `fork-source`, parts: model-picker, picker-filter, tier-row-light, tier-row-strongest, more-models, effort, harness-row, harness.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `codex-dialog-desktop`, width 1280, (no pick, reason "Pick a model"), fixture scenario `fork-source`, parts: codex-dialog, model-picker, picker-filter, more-models, effort, switch-bar, disabled-reason.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `codex-dialog-refused-desktop`, width 1280, (the refused model picked, reason "Pick a model other than <name>"), fixture scenario `fork-source`, parts: codex-dialog, model-picker, picker-filter, more-models, effort, switch-bar, disabled-reason.
- `/Users/david/.local/share/gx/tickets/gx/model-select/mocks/08-picker-mock-review-update.html`, `codex-dialog-phone`, width 390, fixture scenario `fork-source`, parts: codex-dialog, model-picker, picker-filter, more-models, effort, switch-bar, disabled-reason.

## Out of Scope

- The shared confirm's "n" and "y" key hints on phones: a separate follow-up.
- The worker model dialog stays a plain message (no picker): the worker model is a Setting.
- Model lists for harnesses other than Claude and Codex.
- Any change to the server's model list, switch or tier rules.
- The TUI. This spec covers the web UI only.

## Further Notes

- The look is the Person's pick "look D, the compact menu", stored as the mock above. Only the picker body was prototype code in the mock; the button, composer, footer and confirm are the app's own components.
- The charting defaults hold: the fuzzy filter ranks best first, and "Use it", the blocked note and the login note live in the shared picker for a running chat only. The token cost warning lives in the Switch confirm.
- The stored mock's New session tier rows read "Light (Haiku)" and "Strongest (Opus)" because the fixture's tier models are bare aliases. The build shows "<Tier> (<short model name>)", for example "Strongest (Opus 5.5)", when the tier model is a full id.
