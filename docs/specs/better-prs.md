# Better PRs

Terms used here follow `GLOSSARY.md`: **Delivery**, **Auto-PR**, **Awaiting PR**, **Writing PR text**, **pr-text ticket**, **PR activity list**, **"CI failing" pause**, **"PR text failed" pause**, **Slice**, **Design**.

## Problem Statement

The PR flow has four rough edges for the Person.

- The Person cannot tell the agent that writes the PR title and body how to write them. The one setting that exists, `skills.pr-text`, names a skill the agent cannot reach from its read-only worktree, so it does nothing in practice.
- Clicking Create PR does not always end in a draft PR. An epic that is not in the queue never runs its pr-text ticket. With Auto-PR off, or in a project that merges locally, nothing opens the draft after the text is written.
- A PR the Person opened by hand on GitHub cannot be linked to its epic, so gx never watches it, never fixes its CI and never notices its merge.
- The PR number chip and "Open on GitHub" sit in the epic page's action row, apart from the PR activity card they belong to. The card itself shows only once it has entries.

## Solution

- **PR notes.** The Person writes notes for the PR-text step on the web Settings page. Global notes apply to every project; a project's own notes replace them for that project. The agent follows the notes over its default rules where they conflict. The setting has a general "notes for an AI step" shape (`prompt-notes.<step>`), with PR text as its only step. `skills.pr-text` is retired: a project file that still sets it loads, and the project's Settings page offers to remove it.
- **Create PR always gets to a draft.** Create PR puts an epic that is not in the queue at the front of the queue. Once the PR text is written and valid, the PR watcher pushes the branch and opens the draft, with Auto-PR on or off. The epic page shows three stages ("Waiting to write PR text", "Writing PR text", "Opening PR") and says gx opens the draft by itself; a failing open can be stopped with "Stop opening PR". Create PR is offered only in `pr`-delivery projects.
- **Attach PR.** A button on the web epic page of a `pr`-delivery project links the PR the Person opened by hand (found by the epic's branch) to the epic. gx then watches it like a PR it opened. A `merge`-delivery project has no PRs, so it never offers Attach PR.
- **PR card.** Once an epic has a PR, the epic page shows the "PR activity" card, even with no entries. A single "PR #N" button in the card header opens GitHub. Try again and the paused notice of a failing CI sit in the card.

## User Stories

PR notes

1. As a Person, I want to write global notes for the agent that writes PR titles and bodies, on the web Settings page, so that every PR follows my style without me editing it afterwards.
2. As a Person, I want a per-project override of the notes that replaces the global notes for that project, so that one project can have its own PR conventions.
3. As a Person, I want an override with empty notes to mean "no notes for this project", so that a project can opt out of my global notes.
4. As a Person, I want "Use global value" on a project's notes row to return the project to the global notes, so that I can undo an override in one click.
5. As a Person, I want to edit notes in a multi-line box with the expand-to-large-editor button, so that long notes are comfortable to write.
6. As a Person who uses vi mode, I want the notes box to follow the web UI's vi-mode switch, so that I edit notes the way I edit every other prompt.
7. As a Person, I want Enter to add a line and Cmd/Ctrl+Enter to save, so that I never save half-written notes by accident.
8. As a Person, I want Escape to cancel my edit of the row (and, in vi mode, only to leave insert or visual mode first), so that the keyboard does what it does everywhere else.
9. As a Person, I want a closed notes row to show the first 3 lines of the saved notes with an ellipsis, so that I see what is set without opening it.
10. As a Person, I want a project's notes row to show the first line of the global notes when it uses the global value, so that I know what applies.
11. As a Person, I want a change to the notes to apply from the next PR-text run, and every retry of one run to use the same notes, so that a run is consistent.
12. As a Person, I want the agent to follow my notes over its default rules where they conflict and keep the default rules my notes do not touch, so that short notes are enough.
13. As a Person, I want the `Title:` and `Body:` shape of the agent's answer to stay fixed whatever my notes say, so that gx can always read the text.
8a. As a Person, I want focus to go to that row's edit control (the control that opens the editor) when the row closes on Save or Cancel, so that I keep my place with the keyboard.
14. As a Person, I want the text of my notes (blank lines, headings, lines such as `Epic: x` or `## Resolution`) to reach the agent intact, so that my notes cannot break the PR-text run.
15. As a Person, I want empty notes to add nothing to the PR-text ticket, so that a project with no notes behaves as the default.
16. As a Person, I want the setting under Settings, Ralph loop, "Pull requests", in a "Notes" group labelled "PR text notes", so that I find it beside the other PR settings.
17. As a Person, I want later AI steps to be able to add their own notes entry without renaming this one, so that the setting grows without migration.

Retiring `skills.pr-text`

18. As a Person, I want a `project.json` that still sets `skills.pr-text` to keep loading, so that the project does not break when gx updates.
19. As a Person, I want gx to ignore a retired key everywhere it is read, so that the old value changes nothing.
20. As a Person, I want a notice on the project's Settings page for each retired key it holds, saying "`skills.pr-text` was removed. Use PR text notes instead.", so that I know what happened.
21. As a Person, I want the notice at the top of every page of that project's settings, with a link to the Pull requests section, so that I find the replacement.
22. As a Person, I want a "Remove the old setting" button on the notice that deletes the key from the project's file and makes the notice go away, so that I clean up on the web.
23. As a Person, I want the button disabled while it saves and a refusal toast if it fails, so that I see what happened.
23a. As a Person, I want focus to go to the first settings row of the page when the notice disappears after "Remove the old setting", so that the keyboard does not fall back to the page start.
24. As a Person, I want no notice on the global Settings page, since the global file ignores unknown keys, so that nothing nags me there.
25. As a Person, I want the changelog to say an old `skills.pr-text` key is ignored, so that I can find it later.

Create PR gets to a draft

26. As a Person, I want Create PR on a complete epic that is not in the queue to put the epic at the front of the queue, so that its PR text runs next.
27. As a Person, I want Create PR on an epic I removed from the queue to put it at the front too, so that the click means "now".
28. As a Person, I want Create PR to keep refusing when Slice order forbids queueing the epic, with the Slice order message, so that a later Slice never jumps its predecessor.
29. As a Person, I want gx to push the branch and open the draft PR by itself once the PR text is written and valid, also for an epic I removed from the queue and also after a server restart, so that I click once.
30. As a Person, I want a draft to open after the PR text is written whether Auto-PR is on or off, so that Auto-PR is only about starting the PR text of a complete epic without a click.
31. As a Person, I want the follow-through to apply only in `pr`-delivery projects, so that a project that merges locally never opens a PR by itself.
32. As a Person, I want it stated that a draft opens with no click for any `pr`-project epic that holds a finished valid PR text and no PR: after a switch from `pr` to `merge` delivery and back to `pr`, after Auto-PR is turned off once it has started a text, after a server restart, and after an update of gx for an epic in Awaiting PR that already holds a finished text, so that I know why a draft appeared.
33. As a Person, I want the request to end when the PR opens, when the PR closes without merging (the old text is then invalid and the next Create PR writes new text), when I press "Stop opening PR", or when I cancel the pr-text ticket before it finishes, so that gx never opens a PR I abandoned, and after a server restart an epic with a finished text still opens its draft.
34. As a Person, I want Create PR to stay refused for an epic with unfinished tickets, so that an incomplete epic never opens a PR.
35. As a Person, I want a failed push or open to keep its reason and retry on each poll, so that a short GitHub outage heals itself.
36. As a Person, I want Try again after "PR text failed" to queue an epic that is not queued at the front too, with the same Slice-order refusal, so that the new PR-text run actually starts.
37. As a Person, I want Create PR hidden in a project whose delivery is `merge`, on the epic page and on the list card, so that I am not offered a button whose flow is unsupported there (a click starts a pr-text ticket that the next poll cancels, unless an earlier valid text exists).
38. As a Person, I want the Create PR route to refuse an epic of a `merge`-delivery project with a clear message, so that no other caller starts the unsupported flow.

Stages between the click and the draft

39. As a Person, I want the epic to read "Waiting to write PR text" (no spinner) while its pr-text ticket is open and waiting for the queue, so that I know the click was taken.
40. As a Person, I want "Writing PR text" (spinner) while the ticket is claimed, so that I see the agent work.
41. As a Person, I want "Opening PR" (spinner) once a valid PR text exists and no PR does, so that I see gx pushing and opening the draft.
42. As a Person, I want all three stages in the Implementing section with no Needs you pill and no Create PR button, so that nothing asks me to click again.
43. As a Person, I want a dim line under the action row saying "gx opens the draft PR when the text is ready." while waiting or writing, and "gx is pushing the branch and opening the draft PR." while opening, so that I know gx carries on alone.
44. As a Person, I want a failed push or open to keep the epic in "Opening PR" with a red notice that shows the reason and "gx tries again on its own.", and "Could not open PR" on the list card with no Needs you pill, so that I see the problem while gx keeps trying.
44a. As a Person, I want a "Stop opening PR" button in that red notice that drops the finished PR text, so that the epic returns to "Awaiting PR" with Create PR offered and focus on Create PR, and I can end an open that keeps failing.
45. As a Person, I want a PR that closes without merging to send the epic back to Awaiting PR, so that the next Create PR writes new text.
46. As a Person, I want "PR text failed" to show its red notice with Try again under the action row (no PR exists yet), so that I can restart the text.

Attach PR

47. As a Person, I want an "Attach PR" button next to Create PR on the web epic page of an unmerged epic with no PR, so that I can link a PR I opened by hand.
48. As a Person, I want Attach PR to find the PR by the epic's branch with nothing to type, so that attaching takes one click.
49. As a Person, I want a message "no PR found for branch X" that tells me to push it and open the PR on GitHub, then try again, when none exists, so that I know the next step.
50. As a Person, I want Attach PR to accept a PR whose base is the project's trunk or the branch of the previous Slice in the Design, and to refuse any other base with a message that names the allowed branches, so that stacked PRs work and strays do not.
51. As a Person, I want an open PR to attach: the epic gets the PR's number and link, the activity list gets "Existing PR adopted", and the watcher polls at once, so that gx watches it like its own.
52. As a Person, I want a closed PR to be refused with a message, so that a dead PR is never linked.
53. As a Person, I want a merged PR to ask "This PR is already merged. Mark the epic merged?" in a confirm popover, and to mark the epic merged only after I confirm, so that nothing merges by accident.
54. As a Person, I want Cancel focused in that popover, Escape or Cancel to close it and focus to return to Attach PR, so that the keyboard works.
54a. As a Person, I want focus to go to the new "PR #N" button after Attach PR succeeds, and to the page heading after "Mark as merged" succeeds (from the popover or the action row), so that focus lands on something that exists.
55. As a Person, I want attaching to cancel an open or claimed pr-text ticket of the epic together with its agent, so that no second PR text is written for a PR that exists.
56. As a Person, I want CI fixes to reach an attached PR, because it is on the epic's branch, so that a hand-made PR is repaired like gx's own.
57. As a Person, I want Attach PR offered in `pr`-delivery projects in any state of the epic, so that I can attach early or late.
57a. As a Person, I want Attach PR hidden in a `merge`-delivery project and refused there with "This project merges locally. Switch its delivery to open PRs to attach a PR.", so that a local-merge project never holds a PR next to a local merge.
58. As a Person, I want Attach PR hidden for one-off, map, backlog, Initiative and draft epics and for an epic that already has a PR or is merged, so that it appears only where it can work.
59. As a Person, I want Attach PR to refuse with "Wait for the merge to finish" while a Merge ticket is open or claimed, so that attaching never races a local merge.
60. As a Person, I want the button to read "Attaching…" with a spinner while it runs and refusals to show as toasts, so that I see progress and outcome.
61. As a Person, I want a stale page to be refused when the epic has changed since the page showed it, so that I never act on old information.

PR card

62. As a Person, I want the PR card on the epic page whenever the epic has a PR, titled "PR activity", even with no entries, so that the PR always has a home.
63. As a Person, I want an empty card to read "Nothing yet. gx is watching the PR.", so that I know it is not broken.
64. As a Person, I want one "PR #N" button in the card header that opens the PR on GitHub in a new tab, so that the link and number are in one place.
65. As a Person, I want the PR number chip, "Open on GitHub" and the entry-count chip gone from the epic page, so that the page is quieter.
66. As a Person, I want the action row to keep Open design, View diff, Costs and Mark as merged, plus Create PR and Attach PR when there is no PR, so that epic actions stay together.
67. As a Person, I want Try again and the paused notice of a failing CI inside the card (Try again left of the PR button, the notice under the header above the entries), so that the CI problem and its fix sit with the PR.
68. As a Person, I want the card to show whatever the delivery mode, and a merged PR to keep its card and button, so that history stays visible.
69. As a Person, I want the card header buttons to wrap under the title on a phone at 44px height, and Attach PR to wrap with the action row, so that the page works on a phone.
70. As a Person, I want the Epics list card to stay as it is (its PR line and "Open on GitHub" link, Try again and Create PR where offered) and to show no Attach PR, so that the list does not change.

## Implementation Decisions

### PR notes setting

- Key `prompt-notes.pr-text`, label "PR text notes", Settings, Ralph loop, "Pull requests" section, new "Notes" group. The value is a string the Person writes. A project may override it with the value override (the project's value replaces the global one). The label and key contain no "name" (text-box name rule).
- The project overlay treats a present key as set, even when empty. An empty project value means "no notes for this project", unlike the non-empty rule other string overrides use. The settings page and the loader must agree on "present".
- The registry gets a new multi-line value type (implementer picks its name). It is edited in a new row editor built on the shared `PromptBox`. The adding-a-config-key steps apply: registry entry and label, regenerate the schemas, run the settings guard.
- The setting replaces `skills.pr-text`, whose field, registry entry, label, schema entries, host method, ticket `Skill:` line and tests are removed (see "Readers of the old name" in Code areas).

### Notes editor

- The row editor uses `PromptBox`: Enter adds a newline, Cmd/Ctrl+Enter saves, the expand button opens the large editor, and the box follows the per-device vi-mode switch of the web UI (Gear menu "Vi mode"). With vi mode on, Escape in INSERT or VISUAL only leaves that mode; Escape in NORMAL, or with vi mode off, cancels the row. With the large editor open, Escape closes only the editor.
- Save and Cancel buttons sit directly under the box. Save is disabled until the text changes or while saving (no hint, like every text row). Cancel drops the draft.
- When the row closes on Save or Cancel, focus goes to the row's edit control (the control that opens the editor).
- A closed row shows the first 3 lines of the saved notes with an ellipsis. There is no length limit.
- A project row offers "Override for <project>" and "Use global value". "Uses the global value" shows only the first line of the global notes.
- On a phone the buttons are 44px tall and the focused box scrolls into view. The box has a real linked label and fixed `name`, as the web UI's text-box rules require.

### Notes delivery

- gx copies the resolved notes (project override, else global) into the pr-text ticket body when it writes the ticket, under a `## Notes from the Person` heading. Empty notes write no heading.
- Encoding: every non-empty notes line is indented by 4 spaces (blank lines stay empty). No notes line then starts with `## `, `Epic:`, `Worktree:`, `Title:` or `Body:`, so the ticket body reader (which starts a section at each `## ` line, returns the first section of a name, and finds labels by line prefix) reads the notes as notes and never as the Resolution or as a label. A fenced block would not protect them, because the section reader ignores fences. The section reader trims the section's leading and trailing whitespace, so the reader must rebuild the notes without relying on the first line's indent surviving.
- A retry (a new ticket forked from the old ticket's body after an invalid text) carries the same notes: the body reader strips the 4-space prefix to rebuild the notes and the new ticket indents them again, so every try of one run sees the same notes. A change to the setting applies from the next run.
- The notes text round-trips exactly through write, read and retry, whatever it holds: blank lines, `## ` headings, and lines that start with `## Resolution`, `Title:`, `Body:`, `Epic:` or `Worktree:`. A test covers each of these lines.
- The bundled `gx-pr-text` skill tells the agent: when the ticket has a `## Notes from the Person` section, read its lines without the 4-space prefix and follow them; where a note conflicts with a default rule, the note wins; default rules the notes do not touch still apply. The Resolution shape (`Title:` line, `Body:` section) is fixed and notes cannot change it. The skill names no other skill to read; the skill-text test anchors on the notes heading.

### Retired keys

- A general retired-keys list. `skills.pr-text` is its first entry. A `project.json` that sets a retired key loads, and gx ignores the key. The global `config.json` already ignores unknown keys. The key is not on the Settings page.
- The list reuses the project-file exclusion mechanism ("accepted in project.json, ignored"). The settings guard must accept a retired key that has no struct field; the implementer picks how.
- The project settings read tells the web which retired keys the project's file holds. The web shows one notice line per key at the top of every page of that project's settings, in one shared component. The text for `skills.pr-text` is "`skills.pr-text` was removed. Use PR text notes instead." with a link to the project's Pull requests section. It names no CLI command.
- "Remove the old setting" deletes the key through the Settings apply path as a removal change. The apply path checks a removal against the retired-keys list when the key has no registry entry, and takes the key's project path from that list entry; a removal of any other key with no registry entry is still refused ("Unknown setting."). It is disabled while saving; a refusal shows as a toast; on success the notice goes away and focus goes to the first settings row of the page. gx stores no dismissed state. The global Settings page shows no notice.
- `CHANGELOG.md` gets two lines: an old `skills.pr-text` key is ignored; and epics in Awaiting PR that already hold a finished PR text open their draft on the first poll after the update.

### Create PR placement

- Create PR on a complete epic with no PR adds an epic that is not queued, or that the Person removed, at the front of the queue (as the recovery investigate ticket does). It queues only when the call started a pr-text ticket, because the queue refuses an epic with no open ticket; when a finished valid text already exists the PR opens in the same call and nothing is queued.
- The Slice order refusal stays: a refusal writes nothing and shows its message.
- Try again on a "PR text failed" epic follows the same rule. Try again for "CI failing" keeps its end-of-queue requeue of a removed epic.
- The other callers of the queue's requeue-after-removal helper (ticket operations that bring a removed epic back, the ticket write verbs, answering a question) keep their end-of-queue placement.
- Create PR refuses an incomplete epic ("not complete"), and also refuses an epic of a `merge`-delivery project with its own refusal reason and a message that says the project merges locally. The refusal is checked before `Open` runs, so a merge project with an earlier valid PR text is refused too.
- Create PR is hidden (not offered) in a `merge`-delivery project. One decision point builds the epic's PR actions for the page and for the list card, so the rule lives there. Callers of the refusal: the web Create PR button (never shown for such a project, and a stale click is refused by the state check), the `gx server epics create-pr` verb, and tests.

### PR follow-through

- gx stores no request. A finished, valid PR text (`LatestText`) with no `pr_number` and no `merged_at`, on an epic of a `pr`-delivery project, means a PR was asked for and is not open yet. A queue removal does not end it: the removed check applies to no part of the follow-through or of the `opening-pr` state, so one rule holds for both.
- Every PR watcher tick opens the draft for such epics, whether Auto-PR is on or off, through the same `Open` step Create PR uses. The Auto-PR tick keeps its job of starting the first PR text for an Awaiting PR epic that is not removed, when Auto-PR is on.
- The request ends when `pr_number` is set, when an entry newer than the text invalidates the text (a "PR closed" entry, or the "stopped opening PR" entry that "Stop opening PR" writes), or when the pr-text ticket is cancelled before it finishes (nothing finished is left). A project on `merge` delivery is skipped and its pr-text ticket is cancelled by the stale-text cancel.
- A draft therefore opens with no click for any `pr`-project epic that holds a finished valid text and no PR: after a switch from `pr` to `merge` delivery and back (the text is kept), after Auto-PR is turned off once it has started a text, after a server restart, and for a text finished before this behaviour existed. The Auto-PR switch and the delivery switch are not requests; the finished text is.
- A failed push or open keeps its in-memory reason and retries each tick. The reason is lost on a server restart and returns on the next failed attempt.

### Stop opening PR

- A "Stop opening PR" button sits in the red notice of the Opening PR state, so it shows only while a failed open holds a reason. It writes no stored request flag and sets no pause. It appends a "stopped opening PR" entry to the epic's PR activity log. The entry reads "You stopped opening the PR" (set in `entryWords`, `server/prflow/activitylist.go`) and shows in the PR activity card once a later PR opens. `LatestText` treats that entry like a "PR closed" entry: a text older than the newest of the two is dropped. The epic then reads Awaiting PR with Create PR offered, and the next Create PR writes new text. The Auto-PR start check treats the entry like a closed PR too, so Auto-PR does not start a new text for the epic until the Person presses Create PR. It also clears the in-memory reason.
- A new epic write route with a web variant, a CLI verb (the route parity test requires one) and a web mux allowlist entry. The request carries the epic address and the page's shown state (the stale check Create PR does). It refuses an epic that is not in Opening PR and one whose PR has opened since the page showed it. The implementer picks route, verb and entry names.
- The button is an epic action button: while the request runs it reads "Stopping…" with a spinner and is disabled; it has no other disabled state and so no why-disabled hint. It needs no confirm, because the Person can write the text again with Create PR, so no popover and no Escape rule apply. After success the notice goes away and focus goes to Create PR.
- On a phone it is 44px tall, below the notice text, as Try again is in a notice.

### Epic states and words

- New epic state `opening-pr` (also a list state). It is derived from a finished valid PR text, no `pr_number`, no `merged_at`, in a `pr`-delivery project. It ends when the PR opens (PR open), the PR closes or the Person stops it (back to Awaiting PR). The queue does not matter: a removed epic holding a finished valid text is in Opening PR too. A `merge` project never enters it. The state derivation must read the text check, which the ticket-only derivation does not have today.

| Stage | Words | Section | Spinner |
|---|---|---|---|
| pr-text ticket open, not claimed | "Waiting to write PR text" | Implementing | no |
| pr-text ticket claimed | "Writing PR text" | Implementing | yes |
| finished valid text, no PR | "Opening PR" | Implementing | yes |

- The epic page shows a stage line under the action row for all three stages, with the stage's words and its spinner rule (Waiting has none; Writing and Opening PR have one). It reads the epic's derived state, as the list card does. Waiting and Writing use the Opening PR layout of the stored mock with only the words and the spinner changed, so no new mock state is needed.
- "Waiting" and "Writing" are the same state (`writing-pr-text`). The words and the spinner depend on whether the ticket is open or claimed. No queue position is shown.
- None of the three stages has a Needs you pill or a Create PR button. Create PR is offered only in Awaiting PR of a `pr` project.
- The dim line sits where the epic page shows a PR failure reason without a notice. Waiting and Writing: "gx opens the draft PR when the text is ready." Opening: "gx is pushing the branch and opening the draft PR."
- A failed open: the epic stays in Opening PR. The page shows the reason in the red notice box under the action row with "gx tries again on its own." and a "Stop opening PR" button (see "Stop opening PR"). The list card reads "Could not open PR" with no Needs you pill.
- "PR text failed" and "CI failing" stay pauses in Needs you. Their Try again button is offered whether or not a PR exists.
- Every exhaustive list of epic states (list sections, status words, working words, summaries, the TUI header words, web labels and tones) gets the new state. The web state constants are regenerated.

### Attach PR

- A new epic write route with a web variant, a CLI verb (the route parity test requires one) and an entry in the web mux allowlist test. The request carries the epic address, the page's shown state (stale check, as Create PR does) and a confirm flag. The implementer picks route, verb and flag names.
- The PR is found with the forge lookup by head branch, where the branch is the epic's stored branch (`branch_name`, else the epic name). Nothing is typed. The lookup must also return each PR's base branch.
- Refusals, each with a message shown as a toast: no PR found for branch X (push it and open the PR on GitHub, then try again); a base that is neither the project's trunk nor the previous Slice's branch (the message names the allowed branches; the previous Slice comes from the Design's ordered Slice list); a closed PR; a project with `merge` delivery ("This project merges locally. Switch its delivery to open PRs to attach a PR."); an epic that is a one-off, map, backlog, Initiative or draft, already has a PR or is merged; a stale page; an open or claimed Merge ticket ("Wait for the merge to finish"); a GitHub failure (its text).
- An OPEN PR: stamp `pr_number` and `pr_url`, log the "Existing PR adopted" activity entry, kick the watcher, and cancel an open or claimed pr-text ticket of the epic together with its agent, as the stale-text cancel does.
- A MERGED PR: the first request writes nothing and answers that confirmation is needed. The web opens the shared confirm popover ("This PR is already merged. Mark the epic merged?", confirm label "Mark as merged") anchored on the Attach PR button; Cancel is focused; Escape or Cancel closes it and focus returns to the button; the confirm repeats the request with the confirm flag. The epic is marked merged through the path `Open` uses for a merged PR, and focus goes to the page heading.
- Focus after an OPEN PR attaches goes to the new "PR #N" button in the card header. After the page's own "Mark as merged" succeeds, focus also goes to the page heading.
- Attach PR is built only for `pr`-delivery projects. The same decision point that builds the epic's PR actions leaves it out for a `merge` project, and the route refuses a stale click. An epic with a PR in a `pr` project reads "PR open"; the PR watcher marks it merged when GitHub merges the PR, and a conflicting PR gets the PR rebase ticket as for any PR the project opened. An epic that already has a PR when its project is switched to `merge` delivery stays delivered by that PR: the watcher polls by `pr_number` and ignores delivery, and Merge stays hidden for it. An epic with an open or claimed Merge ticket cannot attach (the refusal above).
- The button is built beside Create PR in the epic page's action row from the epic detail's PR actions (a new action kind). It is not added to list rows. While the request runs it reads "Attaching…" with a spinner and is disabled; it has no other disabled state and so no why-disabled hint.
- A known gap stays: `Open` finds PRs by the epic name, not by `branch_name`, so a renamed epic may miss its PR. This Design does not change it.

### PR card

- The action row keeps Open design, View diff, Costs and Mark as merged (an epic action the registry offers). With no PR it also holds Create PR and Attach PR (a secondary button next to Create PR).
- The card shows whenever `pr_number` is set, titled "PR activity", whatever the delivery and also after merge. With no entries it reads "Nothing yet. gx is watching the PR." The entry-count chip is dropped; nothing else shows a PR activity count.
- The header holds one secondary button "PR #<number>" (number only, no state text) that opens `detail.pr.url` in a new tab. For CI failing, Try again sits left of it and the paused notice under the header above the entries.
- The PR number chip, the "Open on GitHub" button and the epic detail's `open-pr` PR action are removed. The ⋯ menu's Open PR keeps working from the PR URL. The Epics list card keeps its `open-pr` action and "Open on GitHub" link, Try again and Create PR, and shows no Attach PR.
- The approved layout is the stored mock. Look: tokens and buttons as in the mock. Phone: the header buttons wrap under the title at 44px height; Attach PR wraps with the action row.
- A new or changed component gets its gallery case as the web UI's component rules require.

### Sample texts

- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, all states, the note above the first state: "Built from source only (the app was not run). ... Entry texts, the CI notice and the push-failure reason are samples, not final." It is a sample and not final. No product code matches or parses it, and a fake or test may print it only as arbitrary text.
- The line "Nothing yet. gx is watching the PR." in the `open-empty` state is final web copy decided by this spec, not a sample; a test may assert it word for word.

### Readers and refusals

- Create PR's new refusal for a `merge`-delivery project has these callers: the web button (never shown for such a project), the `gx server epics create-pr` verb (prints the refusal), tests.
- Attach PR is new, so no existing caller sees a new refusal. The queue-front placement changes nothing for callers other than Create PR and Try again.

## Testing Decisions

- A good test checks external behaviour: the queue contents, epic states and words, the ticket body, route answers and what the page shows. It does not check internal helpers.
- Seams, highest first:
  - The Go server rigs (`servertest` PR-flow rigs with the fake `gh`) for the server rules: Create PR placement and refusals, follow-through on the watcher tick (Auto-PR on and off, merge delivery skipped, PR closed, ticket cancelled), the stage states and words, Try again placement, Attach PR rules, notes in the ticket body (round trip, retry, empty), retired-key loading. Reason: the rules live in the server and the rig runs the real watcher and queue.
  - The real-binary Go flows (the gxfixture web flows) for the end-to-end click paths that need the real server and fake `gh`: the Create PR stages, Attach PR (a PR added to the scenario's `gh_state` file), the retired-key project.
  - Vitest for web rendering: the epic page action row and PR card, the notes row editor (keys, vi mode, 3-line closed row, override rows), the retired-key notice, the Attach PR button and confirm.
  - Config and registry tests for the new key, the schemas, the settings guard and the retired-key list.
- Prior art: the PR-flow rig tests (delivery switch, pr-text, create), the gxfixture PR-flow web flows, the epic page vitest file and the settings row vitest file.
- Test support to add: the fake `gh` emits each PR's base branch, and the new fixture scenarios listed at the head of Verification (all of them new work, none conditional).
- The flow-count guard stays satisfied: no new Playwright flow.

## New e2e flows

New e2e flows: 0

The server round trips are covered by the Go flows against the real binary and the fake `gh`, and the render and keyboard logic by vitest. No browser-layout or multi-page journey needs Playwright beyond the existing flow for the CI-failing card, which the verify ticket re-runs.

## Verification

The verify ticket runs these against a temporary gx server. Fixture scenarios that exist: `pr-flow-awaiting`, `pr-flow-ready`, `pr-flow-ci-failing`, `pr-flow-merge-project`, `settings`. New scenarios, all written by the implementation tickets (the names here are working names the implementer may change): `pr-flow-open-activity` (an open PR with 3 activity entries), `pr-flow-retired-key` (a project whose `project.json` sets `skills.pr-text`), a refused-push option on `pr-flow-awaiting` (origin rejects pushes to the epic branch), `pr-flow-later-slice` (a Design with two Slices, the second one complete and unmerged, the first not queued), `pr-flow-text-failed` (a complete, unqueued epic of a `pr` project with "PR text failed" stored and no PR), `pr-flow-attach-kinds` (one epic each of kind one-off, map, backlog, Initiative, draft, merged and has-PR, plus a running epic, an epic with an open Merge ticket and an epic with a claimed Merge ticket), `pr-flow-merged-pr` (an epic whose PR is merged on GitHub and still shows its card), `pr-flow-waiting` (pr-text ticket open, not claimed), `pr-flow-writing` (pr-text ticket claimed), `pr-flow-opening` (finished valid text, no PR, the push succeeds on the next poll), `pr-flow-opening-failed` (finished valid text, origin rejects the push) and `pr-flow-opening-removed` (as `pr-flow-opening`, with the epic removed from the queue). Flow-catalog flows: flow 16 in `united.e2e.ts` (Needs you, CI failing, Try again) and the `settings-page.e2e.ts` flow (scenario `settings`).

PR notes (stories 1 to 17, including 8a)
- Surface: the web Settings page (global and a project), the `pr-text` ticket body, the `gx-pr-text` skill.
- Flow-catalog flows: the `settings-page.e2e.ts` flow still passes (scenario `settings`).
- Checks: on scenario `settings`, open Settings, Ralph loop, Pull requests: the "PR text notes" row is in the "Notes" group. Type two lines and save with Cmd/Ctrl+Enter; the closed row shows them. Type 5 lines; the closed row shows 3 lines and an ellipsis. In a project page, "Override for <project>" with empty notes saves "no notes"; "Use global value" shows the first global line. `gx server settings-set --project demo --set prompt-notes.pr-text=...` is accepted and the project page shows it. With vi mode on in the Gear menu, Escape in INSERT leaves INSERT and Escape in NORMAL cancels the row. After Save or Cancel focus is on the row's edit control.
- Go and vitest checks: a pr-text ticket written with notes holds `## Notes from the Person` with every notes line indented by 4 spaces, from the project notes (else global); empty notes write no heading; a notes text holding `## Resolution`, `Title: t`, `Body: b`, `Epic: y`, `Worktree: w` and `## x` lines and blank lines reads back exactly through the ticket body reader and through a retry, and the ticket's Resolution section is not the notes; the `gx-pr-text` skill text test anchors on the notes heading and on reading notes without the prefix.
- New flows or scenarios: none beyond the settings scenario.

Retiring `skills.pr-text` (stories 18 to 25, including 23a)
- Surface: a project's web Settings pages and the project file.
- Flow-catalog flows: none. Scenario: the new `pr-flow-retired-key`.
- Checks: the server starts and `gx server epics` lists the project's epics (the file loads). The project's Settings home and a section page each show "`skills.pr-text` was removed. Use PR text notes instead." at the top, with a link to the Pull requests section. The global Settings page shows no notice. "Remove the old setting" is disabled while saving; afterwards the notice is gone, the key is absent from `project.json` and focus is on the page's first settings row. `CHANGELOG.md` holds the line.
- Go checks: loading a global `config.json` with the key still works; the settings guard passes; applying a removal change for `skills.pr-text` to a project file that sets it succeeds and keeps every other key, while a removal of an unknown key that is not on the retired-keys list is refused with "Unknown setting."

Create PR gets to a draft (stories 26 to 38, including 29 to 33)
- Surface: the web epic page and Epics list card, the `gx server epics create-pr <project:epic>` and `try-again` verbs, the queue, the fake `gh`.
- Flow-catalog flows: none; the new gxfixture web flow tests listed under this entry's new flows.
- Checks: on `pr-flow-awaiting` (pr delivery, complete epic, no PR, not queued), `gx server epics create-pr <address>` (the scenario's epic address, listed by `gx server epics`) puts the epic first in the queue, writes a pr-text ticket, and after the fake agent finishes the text a draft PR exists on the fake `gh` with Auto-PR off and the epic has `pr_number`. Repeat with the epic removed from the queue first. On `pr-flow-later-slice`, Create PR on the second Slice refuses with the Slice order message and the queue is unchanged. An incomplete epic is refused ("not complete"). Closing the PR on the fake `gh` returns the epic to Awaiting PR. Cancelling the pr-text ticket before it finishes opens no PR. On `pr-flow-awaiting` with its refused-push option the epic stays in Opening PR and the push is retried each poll.
- With Auto-PR on, let it finish a text on `pr-flow-awaiting`, turn Auto-PR off (`gx server settings-set --project <project> --set auto-pr=false`), and the next poll opens the draft. A scenario epic that holds a finished valid text before the server starts (`pr-flow-opening`) opens its draft on the first poll after the start.
- On `pr-flow-opening-removed` (the epic is removed from the queue and holds a finished valid text) the next poll opens the draft. On `pr-flow-opening`, restarting the server leaves the epic opening its draft on the next poll.
- A `pr` project whose epic holds a finished valid text and no PR opens its draft with Auto-PR off, also after the project's delivery is set to `merge` and back to `pr` (`gx server settings-set --project <project> --set delivery=...`).
- Try again: on `pr-flow-text-failed` (PR text failed, not queued), `gx server epics try-again <address>` queues the epic first and starts a new pr-text ticket; on `pr-flow-later-slice` the same verb on a PR-text-failed second Slice refuses with the Slice order message.
- On `pr-flow-merge-project` (merge delivery), the epic page and list card show Merge and no Create PR, and `gx server epics create-pr` exits with the merge-delivery refusal.
- New flows or scenarios: the Go flows for the Create PR stage sequence (new gxfixture web flow tests).

Stages (stories 39 to 46, including 44a)
- Surface: the web epic page, the list card, the Epics list state, the `gx server epics detail <address> --json` output, the Stop opening PR CLI verb (named by the implementer).
- Mock states, all in `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`:
  - State `opening-pr`, width 1100, scenario `pr-flow-opening`, parts: actions, open-design, view-diff, costs, stage, dim-line.
  - State `opening-pr-failed`, width 1100, scenario `pr-flow-opening-failed`, parts: actions, open-design, view-diff, costs, stage, notice, stop-opening-pr.
  - State `opening-pr-stopping`, width 1100, scenario `pr-flow-opening-failed` with the button pressed, parts: actions, open-design, view-diff, costs, stage, notice, stop-opening-pr.
  - State `opening-pr-phone`, width 390, scenario `pr-flow-opening`, parts: actions, open-design, view-diff, costs, stage, dim-line.
  - State `opening-pr-failed-phone`, width 390, scenario `pr-flow-opening-failed`, parts: actions, open-design, view-diff, costs, stage, notice, stop-opening-pr.
  - The notice sits under the action row and the stage line, with the reason and "gx tries again on its own." first and the button below the text. The button is 32px tall on the page, and full width at 44px on a phone. The reason line in the mock is a sample; the other texts are final.
- Scenarios, all new: `pr-flow-waiting`, `pr-flow-writing`, `pr-flow-opening`, `pr-flow-opening-failed`, `pr-flow-text-failed`; the closing-PR check uses `pr-flow-opening` with its fake `gh` PR set to CLOSED.
- Checks: on `pr-flow-waiting` the page and list card read "Waiting to write PR text" with no spinner and the dim line "gx opens the draft PR when the text is ready."; on `pr-flow-writing`, "Writing PR text" with spinner; on `pr-flow-opening`, "Opening PR" with spinner and the dim line "gx is pushing the branch and opening the draft PR."; none shows a Needs you pill or Create PR. On `pr-flow-opening-failed` the page shows the red notice with the reason, "gx tries again on its own." and a "Stop opening PR" button; the list card reads "Could not open PR" with no Needs you pill. Pressing the button shows "Stopping…" with a spinner and disabled while it runs; afterwards the epic reads Awaiting PR, Create PR is offered, focus is on Create PR, the epic's PR activity log holds the "stopped opening PR" entry (after Create PR and an opened draft, the PR activity card lists it as "You stopped opening the PR"), and the next polls open no PR and, with Auto-PR on, start no new text. Create PR then writes new text. On a phone width the button is 44px tall below the notice text. On `pr-flow-text-failed` the page shows the red notice with Try again under the action row; pressing it starts a new pr-text ticket.

Attach PR (stories 47 to 61, including 54a, 57a)
- Surface: the web epic page action row, the confirm popover, the Attach PR CLI verb (named by the implementer), the fake `gh`, `gx server epics detail <address> --json`.
- Flow-catalog flows: none new. Scenarios: `pr-flow-awaiting` with a PR added to its `gh_state` file (head = the epic branch, base `main`, state OPEN, CLOSED or MERGED as each check says), the new `pr-flow-later-slice`, `pr-flow-attach-kinds` and `pr-flow-merged-pr`, and the existing `pr-flow-merge-project` (for the merge-delivery refusal only).
- Checks: on `pr-flow-awaiting`, Create PR and Attach PR show side by side in the row of a no-PR epic. On `pr-flow-attach-kinds`, Attach PR shows on the running epic and is absent on the one-off, map, backlog, Initiative, draft, merged and has-PR epics; on the epics with an open and with a claimed Merge ticket the click shows "Wait for the merge to finish". With no PR on the branch the click gives the "no PR found for branch X" toast. On `pr-flow-later-slice`, a PR on the second Slice with base `other` is refused and the toast names trunk and the first Slice's branch, while a PR with the first Slice's branch as base attaches. A CLOSED PR on `pr-flow-awaiting` is refused. An OPEN PR attaches: the card appears with "PR #N", focus is on the "PR #N" button, `gx server epics detail <address> --json` shows `pr_number`, `pr_url` and an "Existing PR adopted" entry, and an open pr-text ticket is cancelled. A MERGED PR opens the popover with "This PR is already merged. Mark the epic merged?": Cancel is focused, Escape or Cancel closes it and focus returns to Attach PR, the epic stays unmerged until the confirm, and after the confirm the epic is merged and focus is on the page heading. The button reads "Attaching…" while it runs. On `pr-flow-merge-project` (merge delivery) the page shows no Attach PR, `gx server epics detail <address> --json` offers no attach action, and the Attach PR verb refuses with "This project merges locally. Switch its delivery to open PRs to attach a PR." On `pr-flow-awaiting`, after an OPEN PR attaches and the fake `gh` marks it CONFLICTING, the PR rebase ticket is forked as for a PR gx opened; setting the PR MERGED in `gh_state` marks the epic merged on the next poll. After `gx server settings-set --project <project> --set delivery=merge` on an epic with an attached PR, the epic still reads "PR open" and Merge stays hidden. On `pr-flow-merged-pr` the epic keeps its "PR activity" card and "PR #N" button.
- New scenarios: the ones named above.

PR card (stories 62 to 70)
- Surface: the web epic page at 1100px wide and on a phone width, the Epics list card.
- Flow-catalog flows: flow 16 in `united.e2e.ts` (CI failing card, Try again).
- Checks: the Mock states lines `no-pr`, `open-activity`, `open-empty` and `ci-failing` hold the look checks. The page has no PR number chip, no "Open on GitHub" button and no entry-count chip. "PR #N" opens the PR URL in a new tab. On `pr-flow-merged-pr` (merged PR) the card and "PR #N" button stay. The list card still shows its PR line, "Open on GitHub", and no Attach PR. On a phone the card header buttons wrap under the title at 44px.

**Mock states**
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `no-pr`, width 1100, scenario `pr-flow-awaiting`, parts: actions, open-design, view-diff, costs, create-pr, attach-pr.
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `open-activity`, width 1100, scenario: the new `pr-flow-open-activity`, parts: actions, open-design, view-diff, costs, mark-merged, pr-card, pr-button, activity-list.
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `open-empty`, width 1100, scenario `pr-flow-ready`, parts: actions, open-design, view-diff, costs, mark-merged, pr-card, pr-button, empty.
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `ci-failing`, width 1100, scenario `pr-flow-ci-failing`, parts: actions, open-design, view-diff, costs, mark-merged, pr-card, try-again, pr-button, notice, activity-list.
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `opening-pr`, width 1100, scenario `pr-flow-opening`, parts: actions, open-design, view-diff, costs, stage, dim-line.
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `opening-pr-failed`, width 1100, scenario `pr-flow-opening-failed`, parts: actions, open-design, view-diff, costs, stage, notice, stop-opening-pr.
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `opening-pr-stopping`, width 1100, scenario `pr-flow-opening-failed`, parts: actions, open-design, view-diff, costs, stage, notice, stop-opening-pr.
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `opening-pr-phone`, width 390, scenario `pr-flow-opening`, parts: actions, open-design, view-diff, costs, stage, dim-line.
- `$(gx tickets root)/better-prs/mocks/09-stop-opening-pr.html`, `opening-pr-failed-phone`, width 390, scenario `pr-flow-opening-failed`, parts: actions, open-design, view-diff, costs, stage, notice, stop-opening-pr.

## Out of Scope

- Notes for AI steps other than PR text (implement, design, review, ci-fix): the setting's shape allows them, but wiring each step is a later Design.
- Retargeting a stacked PR when the lower PR merges (`gx:multi-impl-pr-chain`).
- Finding a renamed epic's PR in `Open` by `branch_name`.

## Further Notes

- Attach PR takes no PR number or URL. A PR on another head is never attached, so CI fixes always reach it.
- Merge-delivery projects keep Merge as their only action for a finished epic, and offer neither Create PR nor Attach PR. A Person who wants a PR there switches the project's delivery to `pr`.

## Slices

For reading only: gx's `slices:` list is the source.

- `better-prs-impl-1`: PR text notes and retired keys. Stories 1 to 25 (including 8a, 23a). The Person writes PR text notes on the Settings page, and the old `skills.pr-text` key is retired with a notice.
- `better-prs-impl-2`: Create PR always gets to a draft. Stories 26 to 46 (including 44a). Create PR queues the epic first, gx opens the draft by itself, three stages show, and "Stop opening PR" ends a failing open.
- `better-prs-impl-3`: Attach PR and the PR card. Stories 47 to 70 (including 54a, 57a). The Person attaches a PR opened by hand, and the epic page shows one PR activity card.
