## Problem Statement

A new person installs gx and wants to add their first project. Today that needs a terminal: `gx project add` is the only way, and the web UI has no list of projects at all. A project that has no epics yet shows up nowhere (the Settings project select drops it). After the add, the person must also learn that gx wants check config (format, lint, typecheck, test), and today only the Epics page banner says so, and only for projects it already lists.

This Milestone (`projects-page` of the Initiative `onboarding`) tests two Assumptions:

- A1: a new person can add a project from the web UI with no terminal step after install.
- A2: opening project add to the web is not a security hole, because the web UI sits behind its login.

## Solution

A "Projects" entry in the Epics footer menu opens a Projects page. The page lists every project with its name, its path and a "checks missing" mark. "Add project" opens a dialog with a folder path field. The field completes folders under the home folder as the person types. Add registers the repo. When the new project has no check config, the existing checks setup dialog opens on its own, with today's script-name detection.

The page is the web twin of `gx project list` and `gx project add`. `remove` and `set-path` stay in the terminal.

## User Stories

1. As a new person, I want a "Projects" entry in the Epics footer menu, after "Initiatives", so that I can find project management without a terminal.
2. As a new person, I want that entry to open a Projects page, so that I see every project gx knows.
3. As a person with a project that has no epics yet, I want it listed, so that I can tell it was registered.
4. As a person with many projects, I want each row to show the project name and its path, so that I know which folder it is.
5. As a person, I want a "checks missing" mark on a project that has no check config, so that I see which project still needs setup.
6. As a person, I want "scratch" and the gx outbox project to show a "built-in" mark and never a checks mark, so that I do not try to set up checks for projects with no code.
7. As a person, I want to click the "checks missing" mark to open the checks setup dialog for that project, so that I can fix it from the page.
8. As a person, I want a click on a row to open the Epics page filtered to that one project, so that I jump from a project to its work.
9. As a person on a phone, I want the Projects page and its dialogs to fit the screen, so that I can add a project from my phone.
10. As a person, I want a loading state and a "Could not load the projects" message with a Retry button, so that a slow or failed read does not leave a blank page.
11. As a new person, I want an "Add project" button on the page, so that I can register a repo from the web.
12. As a new person, I want the folder field to start at my home folder, so that I do not type a long path from the root.
13. As a person, I want folders under the typed path to be listed as I type, so that I can reach a repo without typing every letter.
14. As a person, I want the list to show folders only and never file names, so that the list stays short and nothing private shows.
15. As a person, I want to pick a folder from the list to fill the field, so that I can go deeper one folder at a time.
16. As a person who types `~/code`, I want `~` to mean my home folder, so that I can type the way I do in a shell.
17. As a person, I want hidden folders listed only when the name I typed starts with a dot, so that the list is not full of dot folders.
18. As a person, I want a symlink to a folder under my home folder to show as a folder, so that linked work folders can be reached.
19. As a person, I want gx's own state, config and sessions folders, `~/.ssh` and the other secret-holding folders never listed, so that the web cannot be used to browse them.
20. As a person, I want nothing outside my home folder listed, so that completion cannot be used to browse the whole disk.
21. As a person, I want to type and add any absolute path by hand, including one outside my home folder, so that a repo on another disk still works.
22. As a person, I want the Label field to be optional and to default to the folder name, as `gx project add` does, so that most adds need one field.
23. As a person, I want a refusal (not a git repo, name taken, reserved name, bad name, path not absolute) shown inline in the dialog with the dialog staying open, so that I can fix the input without starting again.
24. As a person who adds a repo that is already registered, I want to see an "already added as <name>" toast, have the dialog close, and be taken on to the checks step when its checks are missing, so that a second add is not a dead end.
25. As a person who adds a bare-repo parent folder or a worktree folder, I want it to work as it does in the CLI, so that my layout does not matter.
26. As a person, I want the new project to appear on the page at once after a successful add, so that I see it worked.
27. As a new person whose new project has no check config, I want the checks setup dialog to open on its own for that project, so that I do not have to find it.
28. As a person, I want the checks dialog to find commands from the script names in the project's Makefile, mise.toml, justfile and package.json, as it does today, so that setup is mostly a confirm.
29. As a person, I want the checks dialog to stay as it is today (repo target by default, a switch to gx's project file, save refusals shown in the dialog, every kind on "gx default" when nothing is detected), so that I learn one dialog.
30. As a person, I want the "checks missing" mark to go away after I save the checks, so that the page tells the truth.
31. As a person, I want the Settings project select to list a project that has no epics, so that I can open its settings right after I add it.
32. As a person, I want the new project to show in the Epics project filter and in the New design project list right after the add, so that I can start work on it without a reload.
33. As the owner of the gx web login, I want listing folders, listing projects and adding a project to need that login, so that opening project add to the web is not a security hole (A2).
34. As a person, I want `remove` and `set-path` to stay terminal-only, so that a web click cannot unregister a project.
35. As a person who works in the terminal, I want a CLI verb for folder completion with `--json`, so that the web route has a twin and an agent can use it (ADR 0028).
36. As a person who works in the terminal, I want `gx project list` to show which projects are built-in, so that the CLI and the page agree.

## Implementation Decisions

### Projects page

- The page lives at `/projects`. The Epics footer menu gets a "Projects" item right after "Initiatives", before the separator that precedes "Scheduled prompts".
- The page is a new route with its own route name. Every list that needs a decision per route (route names, ready-time wiring, page header and title tests, the page-title kinds) gets an entry for it.
- The page reads the project list (`GET /v1/projects`) and the checks status (`GET /v1/checks/status`) and joins them by project name. One source feeds both the mark and the dialog, so they cannot disagree.
- Each row shows: the project name, its path (the repo folder; a project with no repo folder shows none), a "built-in" mark for a built-in project, and a "checks missing" mark when the checks status says `missing` for it. A built-in project never gets a checks mark, because the checks status already says `missing: false` for it.
- The "checks missing" mark is its own button inside the row. It opens the existing checks setup dialog for that project and does not trigger the row click.
- A row click sets the Epics page project filter to that one project (the stored choice the Epics page reads at mount) and opens `/epics`.
- The list is sorted by name, as the server returns it.
- Loading, failed (with Retry) and the normal state follow the other list pages. An empty state is not needed: `scratch` is always registered.
- The project-list read sets the page state, and Retry re-reads both reads. When only the checks-status read fails, the rows show with a "Could not load check status" note and the same Retry. A row whose checks status has an `error` shows a "checks error" mark. It is a button, like "checks missing", and a tap shows the error text (a tooltip does not open on a phone).
- After the checks dialog saves, the page re-reads the checks status so the mark goes away.

### Add project dialog

- "Add project" opens a dialog with two fields: Folder (required) and Label (optional, leave empty to use the folder). The field is called "Label" because the TextBox rule bans "name" in a label or placeholder.
- The Folder field starts with the server's home folder path and a trailing slash. The home path comes from the completion route's reply.
- As the person types, the dialog asks the folder completion route and shows the folders it returns. Picking one fills the field with that folder's full path and a trailing slash.
- Submit calls the add route with the typed path and name. The web never sends `vcs`: the web adds git repos only (the "no git" add stays in the CLI, see Out of Scope).
- A refusal shows its message inline and the dialog stays open with the typed values kept.
- A success (new or already registered) closes the dialog and re-reads the project list. For an already registered repo a toast reads "already added as <name>" and the dialog closes.
- After a success the page re-reads the checks status. When the project's `missing` is true, the checks setup dialog opens on its own for that project. When it is false, nothing more opens.

### Folder completion

- One new read route and one matching CLI verb (ADR 0028). The implementer picks the route and verb names. The route takes the typed path and answers a list of folder entries (name and full path each) and the home folder path.
- Rules, in order:
  1. A leading `~` or `~/` expands to the server user's home folder. The home folder is the one the server process runs with.
  2. A path that is still not absolute answers an empty list.
  3. `..` and `.` segments are cleaned before any check.
  4. The text after the last `/` is the prefix. The text before it is the folder to list. A prefix matches by the start of the folder name.
  5. A folder to list that is not the home folder or inside it answers an empty list (not an error). The home rule runs on both the cleaned typed path and its symlink-resolved path, with the home folder resolved too (on macOS `/tmp` is a link to `/private/tmp`, and the e2e HOME is under it).
  6. Only folders are listed. A symlink that points to a folder is listed as a folder only when its resolved target passes rules 5 and 8. No file name is ever listed.
  7. A name that starts with `.` is listed only when the prefix starts with `.`.
  8. The deny rule is one exported `Checker` method (for example `DeniedDir(path)`) that runs `inGxFolder` and `denied` (server/files/check.go) on the typed path and on the resolved path. It comes from one new exported constructor in `server/files` (for example `files.GxDenyChecker(dirs)`). The constructor holds the gx-folder part of the hosted-files rule: the state, sessions, conversations and config folders, `DataDir` and `TicketsStore`. It has no roots and starts no git process (`hostedFiles.checker` builds its roots by running git for every project, server/hostedfiles/hostedfiles.go:66-120, so the route cannot call it per keystroke). `hostedFiles.checker` adds its roots on top of the new constructor, and the completion route calls it with the same dirs, taken from the server config the hosted-files code reads. It is reused as code, not copied as a folder list. It denies gx's state, config, sessions, conversations and data folders (the tickets store excepted) and the secret name list. An entry that is denied is skipped. A folder to list that is denied, or inside a denied folder, answers an empty list.
  9. An unreadable or missing folder answers an empty list.
  10. Entries are sorted by name. The result cap is the implementer's choice.
- Typing an absolute path outside home gives no completions. Add still accepts it (story 21).
- The access rule is an input rule only: the dialog and the route never read file contents.

### Add rules

- The add route's behaviour is `Registry.Add` as it is today, with one input rule added at its front (it applies to every caller): a leading `~` or `~/` expands to the server user's home folder (the same function the completion route uses), and a path that is still not absolute is refused with a new reason, `relative-path`. The reason is public contract (ADR 0028). Without this, a browser path such as `code/app` would be resolved against the server's working folder.
- Refusal reasons the dialog meets: `not-a-repo`, `name-taken`, `reserved-name`, `bad-name`, `relative-path`. `bad-vcs` cannot happen from the web, because the web never sends `vcs`.
- An already registered repo answers `existing: true` with the existing project's name, as today.
- A bare-repo parent or a worktree path resolves to its repo as today.
- The `Add` refusal messages are neutral for every caller: they name no CLI verb or flag. Today `not-a-repo` ends "(use --vcs none for a project without one)" and `name-taken` says "run gx project set-path <name> <clone>" (server/projects/projectadd.go:40,76). Those hints move into the `gx project add` verb. The `not-a-repo` hint is added by reason code. The `name-taken` set-path hint applies only when the taken project is ticket-only (a test pins this, cmd/project/project_edit_test.go:78-94), so `AddProjectResult` gets a `taken_ticket_only` bool, set only for that case, and the verb adds the hint only when it is true. The field joins the generated web types.
- Callers of the add refusal (each one's handling): the socket and web route writes the refusal as a result; the `gx project add` verb always sends an absolute path (it makes the path absolute first), so it never meets `relative-path`, prints any refusal as `refused (<reason>): <message>` and adds its CLI hint for `not-a-repo` and `name-taken`; the Add project dialog shows the neutral message inline.

### Web routes and verbs

- `GET /v1/projects` becomes a web read. `POST /v1/projects/add` becomes a web write. Both stay on the socket. They are not web-only routes (ADR 0028: a route the socket also serves is not web-only), so no web-only list changes.
- The new folder completion route is a web read and a socket read, with its CLI verb in the route-to-verb table the parity test checks.
- `POST /v1/projects/remove` and `POST /v1/projects/set-path` stay socket-only.
- The web mux keeps its existing checks for these routes: login, the Origin check and the JSON content-type rule for the write. The routes add no auth rule of their own.
- The web mux test that lists the routes the web serves is extended with the three routes.

### Project list reply

- Each project in the `GET /v1/projects` reply gains `built_in` (bool). The rule is the one the checks status uses to say a project has no code to check (`scratch`, and the gx outbox project when it has no VCS). That rule moves to one shared predicate that both places call. It is not copied.
- The outbox project is named `gx`. A real git repo that a person registers under the name `gx` is not built-in: the rule needs the no-VCS part.
- `gx project list` (text and `--json`) shows the flag. The other readers of the list ignore the new field. The product readers are seven: the index list read, the budget check, the default harness read, the server start-up, the `gx project list` verb, its text printer and the API client. Three tests also read the type: the chat server fixture flow test, the `gx project add` verb test and the index watch-event test.
- The web uses these types, so the project list and add types move into the generated web types, and the "web-unused" list and the package doc that says so are updated.

### Epic list freshness after add

- The cause: a project add with no ticket publishes no event, so the cached epic card list (keyed by event sequence) stays stale and open pages never refetch. The fix: `Registry.Add`, `remove` and `set-path` publish a `projects-changed` event. A new constant `wire.EventProjectsChanged = "projects-changed"` names it (it reaches the generated web types), and the `Registry` constructor takes a publish func, as other stores that publish do. It publishes only after a real change and after `cache().Invalidate()`, never on a refusal or on `existing: true`. `Broker.PublishEvent` bumps `CurrentSeq`, so the card list rebuilds, and every `useFetched` page refetches through `useRefetchOnEvents`. There is no cross-package hook and no special case. The project list read shows the new project at once (the add already invalidates the project cache).

### Settings project select

- One exported helper next to `useEpicList` in `webui/src/epics/list.ts` joins the epic list's `projects` field with its epics' projects, sorted. The Epics page, New design (two places), the drafts page and the Settings project select all call it, replacing the four copies of the join. This is the same set of registered projects the Projects page lists. A project with no epics now shows, and so do the built-in projects.

### Security (A2)

- The web mux is the only gate and it already requires the web login for every `WebRead` and `WebWrite` route (only `WebPublic` routes, the page and assets skip it, and the new routes are none of these). The spec adds no second gate.
- The risk surface the spec accepts, from the map's decisions: a logged-in browser can register any absolute path that is a git repo (as the CLI can), and can list folder names under home except the denied ones. It cannot remove or re-point a project, and it cannot read file contents through these routes.
- A test proves the new routes answer nothing without the login (story 33).

## Testing Decisions

A good test checks outside behaviour only: a route's answer, what the page shows, what a verb prints. It never checks how the code is split.

Seams, with the reason for each:

- **Server over the web mux** (the existing test harness that starts a server with the web listener and sends web requests). One seam covers the routes, the login gate (A2), the folder rules, the refusals, the list reply and the epic-list freshness. It is the highest seam that reaches all the server behaviour. Folder tests build a temporary home folder with real folders, a symlink, a hidden folder, a `.ssh` folder and the gx state folder, and point the server's environment at it.
- **Vitest page tests with injected fetchers** for the Projects page, the dialog, the menu entry, the route tables and the Settings select. Prior art: the Initiatives page tests and the checks setup dialog tests.
- **One Playwright flow** for what needs a real server, real folders and a real git repo (see New e2e flows).
- **The CLI parity test and a verb test** for the new verb, in the style of the `gx project add` tests. The parity test fails the build when the route has no verb.

Modules tested: the folder completion rules, the add input rule, the shared built-in predicate, the list reply, the web route table, the Projects page, the Add project dialog, the menu, the Settings project list.

Prior art: the test that walks every route and expects 404 for the ones the web does not serve (the new routes join its served list); the project add tests that start a server and call add through the client; the checks e2e flow that makes a real repo and saves checks.

## New e2e flows

New e2e flows: 1

1. **Projects page journey.** Scenario `checks-missing` (two projects with a repo and no check config), plus folders the flow makes under the fixture's HOME: a git repo with a `package.json` that has a `test` script, a plain folder, a hidden folder and a `.ssh` folder. Steps: open the Epics menu and pick "Projects"; the rows show name, path and a "checks missing" mark; open Add project; type the start of the repo folder and see it completed, with no file name, no `.ssh` and no hidden folder in the list; pick it and add; the checks dialog opens on its own with the test command found; save to project.json and the mark goes away; add the same folder again and see a toast that says "already added as"; type a plain folder and see the "not a git repo" refusal inline with the dialog still open; click the new row and land on `/epics` filtered to it; open Settings and find the new project (it has no epics) in the project select. Why not vitest or a Go test: it needs the real server, the real home folder listing, a real `git` repo, the real checks detection and the real route changes between pages in one session.

## Verification

Menu and page (stories 1 to 10, 36)

- Flows: the new "Projects page journey" (menu entry, rows, marks, row click); "210. Initiatives journey" (the Epics menu still opens Initiatives with no reload); "203. Schedules journey" (the Epics menu still holds Backlog, One-offs, a separator and "Scheduled prompts").
- CLI and server checks: `gx project list --json` prints a `built_in` field, true for `scratch` and for the outbox project `gx` when it has no VCS, false for a git repo project. `gx project list` text shows the built-in marker.
- The page is also checked at 390 px wide in the new flow (no sideways scroll, "checks error" mark included), and so are the Add project and checks dialogs (story 9).
- Vitest page tests: a row for `scratch` and the outbox project shows "built-in" and no checks mark (story 6); a click on the "checks missing" mark opens the checks dialog for that project and does not open `/epics` (story 7); loading, "Could not load the projects" with Retry, and a checks-status-only failure showing the rows with "Could not load check status" and a "checks error" mark for a row with an `error` (story 10).

Add project and folder completion (stories 11 to 25)

- Flows: the new "Projects page journey" (completion without files, `.ssh` or hidden folders; add; an "already added as" toast; not-a-repo refusal inline).
- CLI and server checks, against a temporary gx server whose home folder holds a git repo `~/code/app`, a folder `~/code/plain`, a file `~/code/readme.txt`, a hidden `~/.cache`, and `~/.ssh`:
  - the folder verb on `~/code/` prints `app` and `plain` and never `readme.txt`; on `~/code/a` prints only `app`; on `~/` prints no `.cache` and no `.ssh`; on `~/.` prints `.cache` and never `.ssh`; on `/etc/` prints nothing; on `~/../` prints nothing; with `--json` it prints the entries and the home path;
  - quote the path as `'~/code/'` in the folder-verb checks so the server's `~` rule runs, not the shell's;
  - a link `~/w -> ~/code` is listed; a link to `/` and a link to `~/.ssh` are not; `~/.local/share/gx/` answers an empty list, `~/.local/share/` does not list `gx`, and the tickets store path typed in full still lists; a clash with a git project prints no set-path hint and a clash with a ticket-only project prints it; gx's state, config and sessions folders are never listed (stories 18, 19);
  - the folder field starts with the home path and `/` (story 12, a flow step);
  - `gx project add /abs/path/outside/home/repo` registers a repo outside home (story 21);
  - a bare-repo parent folder and a worktree path register the repo as the CLI does (story 25);
  - a web add answers `name-taken`, `reserved-name` and `bad-name` refusals, shown inline in the dialog (story 23); the web refusal text names no CLI verb or flag;
  - `gx project add ~/code/app` registers it (exit 0); the same again prints "already registered as app"; `gx project add ~/code/plain` exits non-zero with `refused (not-a-repo)`;
  - a web `POST /v1/projects/add` with the path `code/app` answers `refused: true, reason: relative-path`, and with `~/code/app` registers it.

Checks step after add (stories 26 to 30)

- Flows: the new "Projects page journey" (the checks dialog opens on its own after the add and the mark goes away after the save); "67. Set up checks, save to repo (and 68, 69, 70)" (the dialog is unchanged).
- CLI and server checks: after the add, `gx server checks --project app --json` has `"missing": true` and a recommended `test` command from the `package.json` script; after the save it has `"missing": false`.

The list shows the new project everywhere (stories 31, 32)

- Flows: the new "Projects page journey" (Settings select lists the new project; the Epics filter by row click).
- CLI and server checks: right after a web add, a web `GET /v1/epics` has the new project in `projects`; the Settings project select and the Epics project filter list it. A second open Epics page lists the new project with no reload (the `projects-changed` event). `remove` and `set-path` also publish it.

The web login gates it, and remove stays in the terminal (stories 33 to 35)

- Flows: none beyond the route test; the login gate is a server test.
- CLI and server checks: without the web login cookie, `GET /v1/projects`, the folder route and `POST /v1/projects/add` answer the same refusal as `GET /v1/checks/status` does; with the cookie they answer 200. `POST /v1/projects/remove` and `POST /v1/projects/set-path` over the web mux answer 404. The CLI parity test passes with the folder verb listed. `gx project add --vcs none <dir>` still works.

This epic has user-visible behaviour in the web UI and the CLI. No stored mock exists, so there is no Mock states list.

## Self-decided design questions

- `~` expansion and the `relative-path` refusal sit at the front of `Registry.Add`. Reason: `Add` is the one place every caller passes through, so the input rule is not copied.
- The Settings select lists the built-in projects. Reason: it uses the full registered list, the same as the Projects page.
- `ProjectInfo.built_in` comes from one shared predicate and `gx project list` shows it. Reason: it removes a copied rule and keeps the CLI and the page in agreement.

## Out of Scope

- Web Add project for a "no git" (ticket-only) project: deferred to unplaced, see the Initiative. The CLI keeps `gx project add --vcs none`.
- An "Add a project" link on the Epics page when only built-in projects exist: deferred to the setup-checklist Milestone, see the Initiative.
- Web `remove` and `set-path`: stay socket-only (map decision).

## Further Notes

- The checks dialog saves to the repo by default, which commits `.gx/config.json` on the project's trunk. That is today's behaviour and the page does not change it.
- Completion lists folder names only, under home, behind the web login. The deny list keeps the secret folders out.
- The Settings select now also lists the built-in projects, because it uses the full registered list.
- A symlink under home that points outside home or to a denied folder is not listed. A repo on another disk is added by typing its absolute path (story 21).
- The glossary term "Onboarding" (gx asking for a project's missing check config) is the checks step after an add.
