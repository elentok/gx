Source: map `gx:sidebar-project-name`, tickets 01 (two-line sidebar row), 02 (other sidebar rows and the By project sort), 03 (project name in the jump list) and 04 (spec round 1). Approved mocks: `mocks/01-two-line-sidebar-row.html`, `mocks/02-other-sidebar-rows.html`, `mocks/03-jump-list-project-name.html` in the map's ticket store folder.

> **Update 2026-12-16 (sidebar failed rows).** A failed follow-up no longer has a sidebar row of its own. Its project's waiting row leads line 2 with a red "N failed" and its icon turns red. A project with failures and nothing waiting gets one row, "N follow-ups failed" (status "Failed"). Judging rows are unchanged. Stories 19 and 20, the Judge rows section and the checks below are changed to match. Plan: `docs/plans/sidebar-failed-in-waiting-row.md`.

## Problem Statement

The web sidebar and the web jump list show rows by name only. Every project has its own Ready epic, and each one is named `ready-follow-ups` (or `ready-follow-ups-2`). In the sidebar and in the jump list, several rows then read the same. The person cannot tell which project a row belongs to without opening it.

The sidebar row is also narrow. Long names are already cut off with an ellipsis. Writing `project:name` in the title would cut off more of the name.

In the jump list, epic and Design rows of the active workspace show no project at all. Typing a project name finds chats and drafts of that project, but not its epics or Designs.

## Solution

Every top-level sidebar row gets two lines. Line 1 is the name. Line 2 is the status, a dot and the project, in small text. The name now has the full text width, because the status moved from the right edge to line 2. The project uses the faint text color, so it never competes with the name.

Under a By project header, line 2 shows the status only, because the header already names the project. Under a By status header, line 2 shows the project only, because the header already names the status.

Every jump list row gets two lines as well. Line 1 is the name. Line 2 is the project, plus the workspace for a row of another workspace. The status words and the row menu stay in the right column.

Typing a project name in the jump list finds that project's epics, Designs and chats.

## User Stories

Sidebar rows

1. As a person with several projects, I want each epic row in the sidebar to show its project, so that I can tell the `ready-follow-ups` rows apart.
2. As a person, I want each Design row in the sidebar to show its project, so that two Designs with the same name in different projects do not look alike.
3. As a person, I want line 1 of a row to be the name alone with the full text width, so that I see more of a long name than today.
4. As a person, I want the status on line 2 to read before the project, so that the thing that changes most comes first.
5. As a person, I want the project in the faint text color, so that the name stays the main thing in the row.
6. As a person, I want a status with a tone ("Needs you", "Working") to keep its tone color on line 2, so that I still spot rows that need me.
7. As a person, I want a muted status such as "Not started" to look like the project beside it, so that line 2 does not shout.
8. As a person, I want a line 2 that shows only the parts that exist, with no stray dot, so that a row with no status words or no project looks clean. Only the SidebarRows unit test covers the no-status-words case (a row with an empty status shows the project alone, with no dot), because the server always sets status words.
9. As a person, I want a very long project name cut off with an ellipsis and a tooltip with its full name, so that I can still read it when I need to.
10. As a person, I want the status never cut off by a long project name, so that I do not miss that a row needs me.
11. As a person, I want the `•••` menu in its own column on the right, centred on both lines, so that it stays where I know it.
12. As a desktop person, I want the menu to show on hover and on the selected row, so that rows stay quiet.
13. As a phone person, I want the menu always visible on every row, so that I can reach it without hover.
14. As a person holding Alt, I want the row number to replace the menu, so that Alt+n still works the way it does today.
15. As a person, I want every two-line row to be 46px high on desktop and on phone, so that rows line up and are easy to tap.
16. As a person, I want chats to show their project on line 2, so that I know which repo a chat is about.
17. As a person, I want a chat with no project to show the status only on line 2, so that nothing reads as a missing project.
18. As a person, I want Design drafts and chat drafts to show "Draft" and their project, so that I can tell drafts of different projects apart.
19. As a person, I want follow-up judge rows (question, judging) to show a title on line 1 and the status and project on line 2, so that I see which project's judge needs me.
20. As a person, I want a project's waiting row to read "Queued" and the project on line 2, led by a red "N failed" when the project has failed follow-ups, so that the project name is no longer the status word and failures stay visible without a row each.
21. As a person who sorts by project, I want rows under a project header to show the status only, so that I do not read the project twice.
22. As a person who sorts by project, I want rows to stay 46px high, so that a change of sort does not change the row height.
23. As a person who sorts by status, I want line 2 to show the project only, so that I do not read the status twice.
24. As a person, I want judge rows, which sit above the groups with no header, to keep status and project on line 2 in every sort other than By project, so that they are never missing their status.
25. As a person, I want rows in the On hold section to show their project, so that I know what I put on hold.
26. As a person, I want nested agent rows to stay one line with no project, so that the tree stays compact and the parent row names the project.
27. As a person, I want agent rows in the Other section to stay one line, so that they look the same as nested agent rows.
28. As a person, I want unread rows to keep a bold name, so that unread marks work as today.
29. As a person in select mode, I want the checkbox cell to keep the columns aligned on two-line rows, so that bulk actions work as today.
30. As a person using the keyboard, I want focus rings and keyboard moves to work on two-line rows as before, so that nothing regresses.
31. As a person, I want no `project:name` title anywhere in the sidebar, so that names are not cut off sooner.

Jump list

32. As a person, I want every jump list row to show its project on a second line, so that I can tell same-named rows apart.
33. As a person, I want epic and Design rows of the active workspace to show their project, so that the empty second line goes away.
34. As a person, I want a row of another workspace to read `project · workspace` on line 2, so that I see where it lives.
35. As a person, I want chats and drafts to follow the same rule, so that every row type looks alike.
36. As a person, I want agent rows (found by search) to read `project · epic name` on line 2, so that I see the project and the epic the agent works on.
37. As a person, I want a row with no project to stay 60px high with an empty line 2 and a centred name, so that all rows have the same height.
38. As a person, I want On hold rows to show their project on line 2, so that the project does not vanish because the row is held. The words "On hold" appear only in the section header.
39. As a person, I want the status words and the row menu to stay in the right column, so that I read them where I did before.
40. As a person, I want every row to be 60px high on the 460px desktop popover and on the 390px phone sheet, so that the two layouts match.
41. As a person, I want a long line 2 cut off with an ellipsis, so that it never wraps and changes the row height.
42. As a person, I want typing a project name to find that project's epics and Designs, so that I can jump to a Ready epic by its project.
43. As a person, I want typing a project name to keep finding that project's chats, drafts and agents, so that the search stays the same for them.
44. As a person, I want the best match first as today, so that the order of results does not change.
45. As a person, I want the command palette to stay as it is, so that this change touches the jump list only.
46. As a person using the keyboard, I want arrows, Enter and Escape to work on two-line rows as before, so that nothing regresses.

## Implementation Decisions

### Sidebar row layout

- Applies to every top-level row: epics, Designs, chats, Design drafts, chat drafts and follow-up judge rows.
- Line 1 is the name at 14px in the row's own name color, cut off with an ellipsis as today. An unread row keeps its bold name.
- Line 2 is 12px: status, a dot, then the project. The project uses the faint text color. A status with a tone keeps its tone color. A muted status uses the same faint color as the project. A held row dims its status as it does today.
- Line heights are 18px (line 1) and 16px (line 2). The row's minimum height and vertical padding give a total of 46px at every width. A one-line row is 36px on desktop and 40px on phone today (a follow-up judge row is 34px, because it has no menu button).
- The status moved off the right edge. The row link has no right-aligned status any more.
- The `•••` menu stays in its own column on the right, centred on both lines. On desktop it shows on hover and on the selected row. On phone it is always visible.
- Holding Alt shows the row number in place of the menu, as today. Select mode keeps its checkbox cell.
- The stored mock wins on look. Fonts, colors, the icon slot, the menu button and the frame are the real components, so spacing and sizes follow the mock.

### Line 2 content rules

- Line 2 shows only the parts that exist: status alone, project alone, or both with a dot between. A row with neither has an empty line 2 and keeps its height.
- A status is missing when its words are empty (an epic with no status words). A project is missing for a chat that has no project.
- A long project is cut off with an ellipsis and a tooltip with its full name. The status is never cut off. The project takes the shrink.
- The project label is the project's name as gx stores it, the part before `:` in an address. No `project:name` title is used anywhere.

### Sidebar sorts

- Sorts other than By project and By status (needs you, name, last activity): line 2 is status, dot, project.
- By project: line 2 is the status only. The group header names the project. Rows are still 46px.
- By status: line 2 is the project only. The group header names the status. A chat with no project then has an empty line 2.
- Judge rows have no group header in any sort other than By project, so in By status and the other sorts they show status and project. In By project they show the status only, like every row under a project header.
- Held rows (the On hold section) have no group header in any sort, because `buildSidebar` sets a group on the main rows only. In every sort they show status, a dot and the project, like judge rows outside By project.

### Judge rows

- A judge row (question, judging) has two lines: the title, then the status and project. The status words read "Question" and "Judging", with the capital letter shown in the mock, in the tone color the row has today.
- A project's waiting row reads "Queued" and the project on line 2. Today its status word is the project name (and "queued" under By project). The status word no longer carries the project.
- A failed follow-up has no row. When its project has any, the waiting row's line 2 starts with a red "N failed" and a dot, and the row's icon is red. A project with failures and nothing waiting gets one row titled "N follow-ups failed" (singular: "1 follow-up failed"), with status "Failed" in red. Both rows link to the project's Follow-ups page. Judging rows keep their own rows.
- Judge rows keep no menu and no row number. Their right column keeps the width of the menu column so the text column lines up with other rows.

### Nested agent rows and the Other section

- Nested agent rows and agent rows in the Other section stay one line: 13px name, status at the right, menu column. No project is shown, because the row above names it. Heights stay 36px on desktop and 40px on phone.

### On hold section

- Rows in the On hold section get two lines like any other row, with their project. Held rows dim their status as today. In the By project and By status sorts they still show status, a dot and the project, because they sit under no header (see "Sidebar sorts").

### Jump list row layout

- Every row of the jump list gets two lines and is 60px high, on the 460px desktop popover and on the 390px phone sheet. The row is 52px high on desktop and 56px on phone today, set by the menu button; with a subtitle the real row measures 59.5px, which this spec calls 60px.
- Line 1 is the name. Line 2 is the project in the faint text color at 13px, cut off with an ellipsis if it does not fit. The status words and the row menu stay in the right column.
- Line 2 for a row of the active workspace is the project. For a row of another workspace it is `project · workspace`. A row of another workspace with no project shows the workspace alone.
- This holds for every row type that has a project: Designs, epics, chats, Design drafts, chat drafts and agents.
- Agent rows carry no workspace. Their line 2 is `project · epic name`. An agent with no epic shows the project alone.
- A row with no project in the active workspace keeps the 60px height. Line 2 is empty and line 1 is centred.
- On hold rows show their project on line 2. The words "On hold" are only in the section header, not on the row.
- The status words and the row menu do not change.
- Epic rows have no separate status line any more. The status words that the epic row's subtitle once held are in the right column only. `epicRow` in `webui/src/nav/JumpMenu.tsx` returns the project alone as its subtitle (today `project · status words`). The palette's `row` adds ` · workspace` for a row of another workspace. The gallery `JumpRow` entry follows the new look.
- The command palette is another list that shares the menu component. Its rows, heights and subtitles do not change.

### Jump list search

- The text each row is matched against holds the name first, then the project, for every row type, as `agentRow` already builds it. The name comes first so the match scores of names do not change (`fuzzyScore` scores by match position). Epic and Design rows gain the project. Chats, drafts and agents keep the project they already match on.
- Chats, drafts and agents keep matching the workspace and epic name they matched on before.
- Ranking does not change: best match first, ties in the caller's order.

## Testing Decisions

A good test checks what a person sees or can do: the text on each line of a row, the row height, what the filter finds. It does not check class names or component structure.

Seams, each picked at the highest point that has no browser-only cost:

- The sidebar as a whole: render the real shell with a fake connection, as the existing sidebar row component tests do, and read rows through their visible text and sizes. Reason: it covers the model, the row component and the sorts in one place, so no second seam on the model is needed.
- The jump palette as a whole: render the real palette with a fake connection and type into the filter, as the existing jump palette tests do. Reason: it covers row content and the search in one place.
- The browser, over the fixture server, for what component tests cannot see: the 46px and 60px heights at the stored mock widths and the look against the mocks. These extend the existing catalog flows rather than adding a new flow, so the flow budget does not change.

Prior art: the existing sidebar row component tests, the existing jump palette tests, the `Sidebar rows` and `jump` flows in the flow catalog, the `Judge board` flow for judge rows, and `Workspaces manage` for setting the sort.

Modules tested: the sidebar model and row components, the judge rows, the jump palette and its row component.

## Verification

Each group below stands alone. Shared sort check: `gx server workspaces sort <workspace> project` and `... status` set the sort; `... name` returns to a plain sort.

Sidebar rows: epics, Designs, status, project and sizes (stories 1 to 15, 28 to 31)
- Flows: catalog flow **Sidebar rows** (scenario `workspaces`); catalog flow **245. Judge board** (shape `board`, sidebar part) for the sidebar with several projects' Ready epics.
- Checks: at 1280px and at 390px, start the scenario `project-names`. The three `ready-follow-ups` epic rows and `ready-follow-ups-2` each read the status, a dot and their own project on line 2 (`gx`, `blog`, `dotfiles`). A Design row reads its project. Each two-line row is 46px high at both widths. The long project row is cut off with an ellipsis, its tooltip holds the full name and its status words are fully visible. The nested agent row and the Other agent row are checked by their height in the flow (36px at 1280px, 40px at 390px), not by a mock part. Holding Alt shows the row number in place of the menu. Select mode keeps the checkbox cell and the columns aligned. An unread row has a bold name. No row title contains `:`. Nothing else in the sidebar moves: focus ring, keyboard moves and the footer behave as in the flow.
- New: the scenario `project-names` (below). Extend **Sidebar rows** with these checks. Look check: Mock states `two-line-rows-desktop` and `two-line-rows-phone`.

Sidebar rows: chats, drafts, judge rows, On hold, nested agents (stories 16 to 20, 25 to 27)
- Flows: catalog flows **Sidebar rows** (scenario `workspaces`) and **245. Judge board** (shape `board`).
- Checks: start the scenario `project-names`. A chat with a project reads status, dot, project. A chat with no project reads the status alone. A Design draft and a chat draft read "Draft", dot, project. The judge rows (question, judging) read the title, then status and project. The waiting row reads a red "1 failed", a dot, "Queued", a dot and its project (`blog`), and its status is not the project name. No row exists for the failed follow-up itself. Judge rows have no menu. An On hold epic row shows its project and a dimmed status. A nested agent row under an epic and an agent row in Other stay one line (36px at 1280px, 40px at 390px) and show no project.
- New: extend **Sidebar rows** and **245. Judge board** with these checks. Look check: Mock states `other-two-line-desktop` and `other-two-line-phone`.

Sidebar sorts (stories 21 to 24)
- Flows: catalog flow **Workspaces manage** (sets the sort per workspace); catalog flow **Sidebar rows** (rows reorder under each sort).
- Checks: start the scenario `project-names`. Run `gx server workspaces sort "Default workspace" project`. Each row under a project header reads the status alone and is 46px high. The judge rows sit under their project header and read the status alone. An On hold row sits under no header and reads status, a dot and its project. Run `gx server workspaces sort "Default workspace" status`. Each row under a status header reads its project alone, a chat with no project has an empty line 2 and the row stays 46px high. The judge rows above the groups still read status and project, and an On hold row still reads status, a dot and its project. Run `gx server workspaces sort "Default workspace" name` and the rows read status and project again. Each command exits 0.
- New: extend **Sidebar rows** with a pass over the three sorts. Look check: Mock states `by-project-status-only-desktop`, `by-project-status-only-phone`, `by-status-desktop` and `by-status-phone`.

Jump list rows (stories 32 to 41, 45 to 46)
- Flows: catalog flow **Sidebar rows** (scenario `project-names`; opens the jump list at 1280px and at 390px).
- Checks: start the scenario `project-names`. Press Cmd/Ctrl+K at 1280px and at 390px. Every row is 60px high. A Design and an epic row of the active workspace read their project on line 2 and their status words in the right column. A chat reads its project. A row of the workspace `home` reads `notes · home`. A chat with no project is 60px high with an empty line 2. After typing the name of the nested agent, its row reads `project · epic name`. An On hold row reads its project, not "On hold". A project name longer than the row is cut off with an ellipsis, and the row stays 60px. Arrow keys move the cursor, Enter opens the row, Escape closes the palette. Open the command palette: its rows have their old look and heights.
- New: extend **Sidebar rows** with these checks. Look check: Mock states `jump-desktop` and `jump-phone`.

Jump list search (stories 42 to 44)
- Flows: catalog flow **Sidebar rows** (scenario `project-names`).
- Checks: start the scenario `project-names`. Press Cmd/Ctrl+K and type `dotfiles`. The results hold the `dotfiles` Ready epic, its chat "zsh startup is slow" and the `dotfiles-cleanup` row of the workspace `home` under Other workspaces. A row of another project is absent. Clear the field and type the name of one epic: the order is best match first.
- New: extend **Sidebar rows** with this search. Look check: Mock states `jump-desktop-search`.

New scenario to write: `project-names`. It seeds three projects (`gx`, `blog`, `dotfiles`), each with an epic named `ready-follow-ups`, plus `ready-follow-ups-2` in one of them. It holds a Design with a long name, an epic with a long name, an epic whose project name is very long, an On hold epic and an unread epic. It holds a chat with a project and a chat with no project, a Design draft, a chat draft, an epic with a nested agent and an agent in Other. It seeds the Judge board rows (a question, a failure, a judging row and a project's waiting row). It adds a second workspace `home` with the project `notes`, holding an epic named `ready-follow-ups`, a Design and a chat, and a `dotfiles` epic. The implementer picks how the data is seeded, but these rows must exist, because the Mock states parts look for them (name, project, workspace, status):
- Default workspace, sidebar: Design `sidebar-project-name` (`gx`, Needs you); epic `web-performance-regression-alerts` (`gx`, Working) with nested agents for the tickets `01-sidebar-rows` and `02-jump-list`; epic `rebase-mid-implement` (`dotfiles`); epics `ready-follow-ups` in `gx`, `blog` and `dotfiles`; epic `ready-follow-ups-2` (`gx`).
- Chats and drafts: chat "why does the rebase stall" (`dotfiles`); chat "quick question about tmux" (no project); Design draft "Untitled Design" (`gx`); chat draft "Untitled chat" (`blog`).
- Judge rows (`blog`): a question "add a retry limit to the pol…", and the waiting row "3 follow-ups waiting for ready-follow-ups". A failure and a judging row also exist; the failure shows only as the red "1 failed" on the waiting row.
- Workspace `home` (project `notes`): epic `ready-follow-ups` (`notes`), epic `dotfiles-cleanup` (`dotfiles`), a Design and a chat. The jump mock also needs a `gx` chat "why is the jump list slow" and a `dotfiles` chat "zsh startup is slow".
- The rows for the other checks: a long project name, an On hold epic, an unread epic, a Design with a long name and an epic with a long name.

**Mock states**
- `$(gx tickets root)/sidebar-project-name/mocks/01-two-line-sidebar-row.html`, `two-line-rows-desktop`, width 280, scenario `project-names`, parts `sidebar`, `row-gx-sidebar-project-name`, `row-gx-web-performance-regression-alerts`, `row-blog-ready-follow-ups`, `row-dotfiles-ready-follow-ups`, `row-gx-ready-follow-ups`, `row-gx-ready-follow-ups-2`, `row-dotfiles-rebase-mid-implement`
- `$(gx tickets root)/sidebar-project-name/mocks/01-two-line-sidebar-row.html`, `two-line-rows-phone`, width 344, scenario `project-names`, same parts as `two-line-rows-desktop`
- `$(gx tickets root)/sidebar-project-name/mocks/02-other-sidebar-rows.html`, `other-two-line-desktop`, width 280, scenario `project-names`, parts `sidebar`, `row-blog-add-a-retry-limit-to-the-pol`, `row-blog-3-follow-ups-waiting-for-rea`, `row-gx-sidebar-project-name`, `row-gx-web-performance-regression-a`, `row-gx-ready-follow-ups`, `row-blog-ready-follow-ups`, `row-dotfiles-ready-follow-ups`, `row-dotfiles-why-does-the-rebase-stall`, `row-none-quick-question-about-tmux`, `row-gx-untitled-design`, `row-blog-untitled-chat`
- `$(gx tickets root)/sidebar-project-name/mocks/02-other-sidebar-rows.html`, `other-two-line-phone`, width 344, scenario `project-names`, same parts as `other-two-line-desktop`
- `$(gx tickets root)/sidebar-project-name/mocks/02-other-sidebar-rows.html`, `by-project-status-only-desktop`, width 280, scenario `project-names` with the sort By project, parts `sidebar`, `row-blog-add-a-retry-limit-to-the-pol`, `row-blog-3-follow-ups-waiting-for-rea`, `row-blog-ready-follow-ups`, `row-blog-untitled-chat`, `row-dotfiles-ready-follow-ups`, `row-dotfiles-why-does-the-rebase-stall`, `row-gx-sidebar-project-name`, `row-gx-web-performance-regression-a`, `row-gx-ready-follow-ups`, `row-gx-untitled-design`
- `$(gx tickets root)/sidebar-project-name/mocks/02-other-sidebar-rows.html`, `by-project-status-only-phone`, width 344, scenario `project-names` with the sort By project, same parts as `by-project-status-only-desktop`
- `$(gx tickets root)/sidebar-project-name/mocks/02-other-sidebar-rows.html`, `by-status-desktop`, width 280, scenario `project-names` with the sort By status, parts `sidebar`, `row-gx-web-performance-regression-a`, `row-dotfiles-why-does-the-rebase-stall`, `row-gx-ready-follow-ups`, `row-blog-ready-follow-ups`, `row-dotfiles-ready-follow-ups`
- `$(gx tickets root)/sidebar-project-name/mocks/02-other-sidebar-rows.html`, `by-status-phone`, width 344, scenario `project-names` with the sort By status, same parts as `by-status-desktop`
- `$(gx tickets root)/sidebar-project-name/mocks/03-jump-list-project-name.html`, `jump-desktop`, width 460, scenario `project-names`, parts `palette`, `search`, `list`, `row-1`, `row-2`, `row-3`, `row-4`, `row-5`, `row-6`. On purpose, row-3 (`ready-follow-ups-2`) reads `gx` in the real page, not the mock's `ralphloop`, because the scenario seeds no `ralphloop`
- `$(gx tickets root)/sidebar-project-name/mocks/03-jump-list-project-name.html`, `jump-desktop-search`, width 460, scenario `project-names` with `dotfiles` typed in the filter, parts `palette`, `search`, `list`, `row-1`, `row-2`, `row-3`
- `$(gx tickets root)/sidebar-project-name/mocks/03-jump-list-project-name.html`, `jump-phone`, width 390, scenario `project-names`, parts `palette`, `search`, `list`, `row-1`, `row-2`, `row-3`, `row-4`, `row-5`, `row-6`. On purpose, row-3 reads `gx` in the real page, not the mock's `ralphloop` (see `jump-desktop`)

## Out of Scope

- The TUI. This spec covers the web sidebar and the web jump list only. A TUI change can be a follow-up if the same problem shows up there.
- The command palette's rows and heights.
- Showing the project on nested agent rows or on agent rows in the Other section.
- Page headers, Epics page cards and other web surfaces that already show the project.
- A new project filter or any change to the By project sort order or its group headers.
- Finding rows of other workspaces by their workspace name in epic rows (epic search gains the project only).

## Further Notes

- The two-line height is 46px in the sidebar and 60px in the jump list. The mocks set the line heights, so the real row must reach those heights by its own minimum height and padding, not by the text's default line heights.
- A project that has several Ready epics (a number suffix such as `ready-follow-ups-2`) is told apart by its name as today. The project label does not change that.
- The row's link name already holds the status words. It now also holds the project. Tests that match a row by its full name need the new text.
- The prototype code of the mocks is on throwaway branches and never merges. Only the stored mocks are the approved look.
