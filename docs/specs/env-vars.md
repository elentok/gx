## Problem Statement

I want my agents to run with certain environment variables, such as a proxy, a Node option, a
database address or an extra folder on `PATH`. gx has no good place to set them. The
`server.tab-env` key is a global list that only queue agents get. My chats, Designs, Fix sessions
and the merge-conflict agent never see it. I cannot add a variable for one project, and the web
Settings page shows the list as tags, which is hard to read and edit on a phone.

## Solution

The web Settings page gets one "Environment variables" setting. I add `NAME=value` rows to it,
globally and per project. gx sets them on every agent session it starts. A project's row wins over
a global row of the same name. `${NAME}` in a value expands to a variable set earlier. The new
setting replaces `server.tab-env`, and gx moves my old entries into it.

A second setting, off by default, makes Codex pass the variables to its shell commands even when my
own Codex config restricts them.

These are the "Agent environment variables" of the project glossary.

## User Stories

1. As a person, I want to add a global variable on the web Settings page, so that every agent gx starts gets it.
2. As a person, I want each variable shown as two lines, the name over the value, so that I can read the list on a phone.
3. As a person, I want to tap a row and edit it in place with Save, Cancel and Delete, so that I can change one variable without retyping the list.
4. As a person, I want only one row open at a time, so that I know what Save applies to.
5. As a person, I want to see a long value cut short on its row and shown in full in the editor, so that the list stays compact.
6. As a person, I want to remove all global variables with one reset link, so that I can start over.
7. As a person, I want the setting in the Agents "Launch" group, so that I find it next to the other launch settings.
8. As a person, I want a name that starts with `GX_` refused with a reason, so that I cannot break gx's own variables.
9. As a person, I want `HOME`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`, `XDG_CONFIG_HOME`, `TERM`, `COLORTERM`, `DISABLE_AUTOUPDATER`, `CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT`, `CLAUDE_CODE_CHILD_SESSION`, `CLAUDE_CODE_SESSION_ID` and `CODEX_THREAD_ID` refused, so that gx can still find its own and the agents' files, drive the terminal, keep each conversation and know which session a command runs in.
10. As a person, I want a name that is not a valid variable name refused, so that I learn about a typo before an agent starts.
11. As a person, I want a name used twice in one list refused, so that I know which value applies.
12. As a person, I want a refused row kept open with my text and one error line, so that I can fix it.
13. As a person, I want to see that changes reach new agents only, so that I do not expect a running agent to change.
14. As a person, I want the setting to say that shell startup files and agent config files can override the values, so that I know where to look when an agent sees another value.
15. As a person, I want the setting to say that Codex moves my `PATH` folders behind the system folders, so that I am not surprised by which program a Codex command runs.
16. As a person, I want to add a variable for one project, so that only that project's agents get it.
17. As a person, I want the project page to list the global and project variables together with the value that applies to this project, so that I see the whole picture in one place.
18. As a person, I want each project-page row to say whether it is global, overrides a global one or belongs to the project, so that I know where a value comes from.
19. As a person, I want to change a global variable's value for one project, so that the project wins over the global value.
20. As a person, I want to see the global value of an overridden row and go back to it with "Use global", so that I can undo an override.
21. As a person, I want "+ Add variable" with a global name on a project page to save an override, so that I do not have to find the global row first.
22. As a person, I want to delete a project variable, so that the project stops adding it.
23. As a person, I want to remove all of a project's variables with one link, so that the project goes back to the global list.
24. As a person, I want a project to be able to set a global variable to an empty value, so that I can blank it for that project.
25. As a person, I want queue agents (ticket iterations, One-offs, Scheduled runs, investigate, evolve and Judges) to get the variables, so that unattended work runs like my own.
26. As a person, I want interactive sessions (Chat, Design, Fix, Initiative) to get the variables, so that a chat sees what a queue agent sees.
27. As a person, I want the merge-conflict agent to get the variables, so that it can build and test like the agent whose work it merges.
28. As a person, I want a resume, a Restore and a model switch to use the current values, so that I can apply a change by starting the agent again.
29. As a person, I want a value to win over the server's own env, so that the setting does what it says.
30. As a person, I want `${NAME}` in a value to expand, so that I can add a folder in front of the existing `PATH`.
31. As a person, I want a `${NAME}` that nothing has set to expand to an empty string, so that expansion behaves as in a shell.
32. As a person, I want a bare `$NAME` and other `$` text left as typed, so that passwords and patterns are not changed.
33. As a person, I want gx to find `claude` and `codex` through the `PATH` I set, so that gx and the agent agree on which program runs.
34. As a person, I want my old `server.tab-env` entries moved into the new setting, so that I lose nothing on upgrade.
35. As a person, I want each old entry that cannot be moved named in the server log, so that I know what was left out.
36. As a person, I want a bad entry I typed by hand into a config file to be skipped and logged, so that one mistake does not stop gx.
37. As a person, I want to see that bad entry on the page, with a line that says why gx skips it, and still save other rows, so that I do not mistake it for a working row and can fix it when I like.
38. As a person, I want to turn on a setting that makes Codex pass every variable to its shell commands, so that a restrictive policy in my Codex config does not drop them for gx launches.
39. As a person, I want that setting off by default, so that gx does not override my Codex config without being asked.
40. As a person, I want to turn that setting on or off per project, so that one project can differ.
41. As a person, I want to read and change the variables with `gx server settings` and `gx server settings-set`, so that a script can do what the page does.

## Implementation Decisions

### The setting and its place

- The config key is `agents.env`. It is a list of `NAME=value` strings, global in `config.json` and
  per project in `project.json`.
- It sits in Agents, Agents, in the "Launch" group, next to `agents.writable-directories`. Its label
  is "Environment variables".
- The project list adds to the global list. On a clash the project value wins for that project's
  agents.
- A change applies without a server restart and reaches new launches only. A running agent keeps its
  env.
- Values are not secrets. The page and the CLI show them.
- Follow the repo's checklist for adding a config key.
- `server.tab-env` is removed from the config schema, the registry, the labels and the live settings.
  Existing tests that use it as a sample string list take another key.

### Name rules

- A name matches `[A-Za-z_][A-Za-z0-9_]*`.
- Refused names are any name that starts with `GX_`, plus:
  - `HOME`, `CLAUDE_CONFIG_DIR` and `CODEX_HOME`, which gx reads to find agent files.
  - `XDG_DATA_HOME` and `XDG_STATE_HOME`, which gx reads to find its ticket store and state folder.
  - `XDG_CACHE_HOME` and `XDG_CONFIG_HOME`, which gx reads on Linux for its prompt files and to find
    its old config folder. They are refused on every system. Other `XDG_` names are allowed.
  - `TERM`, `COLORTERM` and `DISABLE_AUTOUPDATER`, which gx sets on agents.
  - `CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT` and `CLAUDE_CODE_CHILD_SESSION`, which gx removes from an
    agent's env. With them Claude stops saving its transcript and status file.
  - `CLAUDE_CODE_SESSION_ID` and `CODEX_THREAD_ID`, which gx reads to find the agent's session. The
    reason says so.
- A list may not hold the same name twice.
- An entry splits at its first `=`. An entry with no `=` is bad. A value may be empty and may hold
  `=`. gx stores both parts as typed.
- One config-level module owns these rules. The settings write, the migration, the launch and the
  page's error reasons all use it. The web page does not repeat the rules.

### Writing the list

- The server refuses a write that adds a bad, refused or repeated entry. The refusal carries a reason
  for one entry, and nothing is saved. The page and `gx server settings-set` get the same refusal.
- An entry that is already stored does not block a write. So a hand-typed bad entry stays while other
  rows are saved. An entry counts as already stored only when the same text is already in that list.
  A changed bad entry is refused, even when its name stays the same.
- A write that leaves a list empty removes the key, globally and for a project.
- The settings answer carries a skip reason for each stored entry that a launch would skip, taken
  from the same rules module. `gx server settings` prints that reason with each skipped entry.
- The reason for a `GX_` name reads as in the approved mock. The implementer picks the other reasons'
  wording.

### Building the agent env

- One function turns the server's env, the global list and the project list into the variables of a
  launch, plus the list of skipped entries. Every agent launch calls it. No launch path builds this
  on its own.
- Only the `${NAME}` form expands. A bare `$NAME`, `$$` and an unfinished `${` stay as typed. There is
  no way to write a literal `${NAME}`.
- A row sees the server's env, then the rows above it, global rows first and then project rows. A
  project row that overrides `PATH` therefore sees the global `PATH` value. A global row that refers
  to a name the project overrides sees the global value.
- A name that nothing has set expands to an empty string.
- The variables go after the env gx passes on from the server, so they win over it. They go before
  what gx itself sets for one launch, such as its own `GX_` variables and a Judge's tool timeout, so
  gx's values stay. A name that gx removes from a Judge's env stays removed.
- No agent inherits `CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT`, `CLAUDE_CODE_CHILD_SESSION`,
  `CLAUDE_CODE_SESSION_ID` or `CODEX_THREAD_ID`, whether it runs Claude or Codex. Today gx removes
  the first three from every launch and `CLAUDE_CODE_SESSION_ID` from Codex launches, but only from
  the base env. Interactive sessions and the pty runner then add the whole server env again, so a
  server started inside an agent's shell hands the names back. gx never removes `CODEX_THREAD_ID`.
  This work changes how the launch env is built, so the removal must apply to the final merged env,
  on every launch path. It removes only these names, so everything gx sets for a launch still reaches
  the agent.
- Interactive sessions do not start with the server's env as it is. As on other launches, gx adds
  `DISABLE_AUTOUPDATER`, and the process that hosts the agent's terminal sets `TERM`, `COLORTERM` and
  its own `GX_` names last. All of these names are refused, so a row cannot clash with them. The
  values gx sets this way are not visible to `${NAME}`, which sees the server's env and the rows.
- A bad or refused entry is skipped at launch with one line in the server log. For a repeated name in
  one list, the first entry applies and each later one is skipped the same way. A bad entry never
  stops a config file from loading.

### Which agents get the variables

- Queue agents: ticket iterations, One-offs, Scheduled runs, investigate, evolve and Judges.
- Interactive sessions: Chat, Design, Fix, Initiative, Restore, resume and model switch.
- The merge-conflict agent.
- The project list is the one of the project the ticket or session belongs to, the same project whose
  writable directories it gets. A session with no project gets the global list.
- gx's helper jobs keep the server's env. These are Claude login, the doctor checks, usage reading and
  the other jobs that ask `claude` or `codex` a question for gx itself.

### Reading the launch env

- Everything gx reads from an agent's env to decide something about that agent reads the env with the
  variables in it. This covers the `PATH` search for `claude` and `codex` (including the missing
  program check before a queue claim and before an interactive launch, and the headless runner), the
  version checks, Codex's writable roots, pnpm's home and the other launch predictions of this kind.
- The headless runner finds the program through the launch `PATH`, with and without a process cap.
  Today it does so only under a cap, because the shell that applies the cap does the search. With no
  cap it searches the server's `PATH`. The headless runner must search the launch `PATH` itself,
  before it applies any cap.
- Codex's writable roots follow the launch env for queue agents, interactive sessions and the
  merge-conflict agent. Today only queue agents pass their variables into that computation, so the
  other two need it added. The variables can move the Go cache folders and gx's check and brief
  output folders. The project lock folder still comes from the server's env, and the follow-ups
  folders from the ticket store and the settings. Judges get none of these roots.
- gx adds pnpm's home for queue ticket agents only, and reads `PNPM_HOME` from their launch env. No
  other launch starts to get it.

### Migration of `server.tab-env`

- When the global config holds `server.tab-env`, gx moves its entries into `agents.env` and removes
  the old key.
- An entry with no `=`, a bad name or a refused name is skipped, with one line in the server log.
- For a name repeated in the old list, the last entry wins, as it does for a process today.
- When `agents.env` already holds a name, the old entry of that name is dropped.
- An old value that holds `${...}` starts to expand.
- Only the server process writes the migrated file, and it logs each skipped entry. Every other gx
  process applies the migration in memory and writes nothing, so a skipped entry still reaches the
  server log when another command reads the config first. This differs from the notification kinds
  migration, which any process writes and which logs nothing.
- A checkout build does not rewrite the file, as with that migration.

### Editor on the global page

- The approved mock is the look. The setting has a new value type, so the page picks this editor
  instead of the tag list.
- Each row shows the name in bold mono and the value in dimmer mono, with a mark that it can be
  tapped. A long value is cut with an ellipsis.
- Tapping a row opens it in place with a name box, a value box, Save, Cancel and Delete. One row is
  open at a time. "+ Add variable" opens the same editor with empty boxes and the placeholders
  VARIABLE and value.
- The name box has the label "Variable" and the value box the label "Value". The mock shows "Name"
  and "NAME", but a text box may not use "name" in a label or placeholder (`docs/text-boxes.md`, "The
  name rule"). These two texts win over the mock.
- Save writes the whole list. On a refusal the row stays open, one line reads "Not saved: <reason>"
  and the name box gets a red border. The mock's "Other refusals" line is a mock note and is not
  product text.
- "Reset to default (none)" removes the list.
- A row that a launch would skip has a red "Skipped" chip, its name and value struck through, and a
  bold red line "Skipped at launch: <reason>", on both pages. On the project page the chip sits next
  to the row's "Global" or "Project" chip. An entry with no `=` shows its whole text as the name,
  with no value line. The reason comes from the settings answer.
- Opening a skipped row shows the normal editor with no skip line. For an entry with no `=`, the name
  box holds the text and the value box is empty, so Save stores `NAME=`.
- The setting's description is a bullet list:
  - Set on every agent gx starts.
  - They win over the server's own env.
  - `${NAME}` expands to a variable set earlier.
  - Your shell startup files and agent config files can override these values.
  - In Codex, folders you add to `PATH` move behind the system folders.
  - Tap a row to edit it.
- A yellow note reads "Changes reach new agents only. Running agents keep their env."
- The settings row prints a description as one text today. It must be able to print a bullet list.
  The implementer picks how a description declares one.

### Editor on the project page

- The rows are the merged list, shown with no extra step even when the project adds nothing. Global
  names come first in global order, with an override in its global place. Project-only names follow.
- Only entries that a launch applies are merged by name. Each skipped entry is its own row, with a
  "Global" or "Project" chip and never "Overrides". A skipped global entry keeps its place in the
  global order. Skipped project entries come last, after the project-only rows. A valid project entry
  over a skipped global entry shows as a "Project" row.
- Each row shows the stored text, not the expanded value, and a chip: "Global" (the row is dimmed),
  "Overrides" or "Project".
- Opening a Global row shows its name, which cannot be changed, and a value box that starts as the
  global value. Saving a changed value makes an Overrides row. Saving it unchanged writes nothing.
- An open Overrides row shows "Global value: <value>" and a "Use global" button, which removes the
  project entry.
- A Project row has Delete.
- "+ Add variable" with the name of a global row saves an override. A name already in the project's
  own list is refused.
- When the project holds its own list, the title row has the "Added" chip and the "Remove project
  variables" link.
- The description is a bullet list:
  - Added to the global variables for agents of <project>.
  - A project value wins on a clash.
  - Your shell startup files and agent config files can override these values.
  - In Codex, folders you add to `PATH` move behind the system folders.
  - Each row shows the value that applies to this project.
- The same yellow note as on the global page.

### Codex shell env policy setting

- A second setting is a toggle in the same "Launch" group, next to the editor. It is off by default,
  global, with a project override. The implementer picks the key name and the label.
- Its description says that it overrides the shell environment policy in the person's `config.toml`,
  for gx launches only.
- When it is on, every Codex launch and resume gets these four overrides, each as its own argument,
  except Judges:
  - `-c shell_environment_policy.inherit=all`
  - `-c shell_environment_policy.ignore_default_excludes=true`
  - `-c shell_environment_policy.exclude=[]`
  - `-c shell_environment_policy.include_only=[]`
- The overrides belong in the one builder of Codex arguments, so launches and resumes cannot differ.
- Judges run under their own read-only profile and get none of them.
- gx's Codex launches already stay off Codex's shared background server. No new mechanism is added,
  and a test pins it.

## Testing Decisions

A good test checks what a person or an agent sees: the env and arguments an agent process starts
with, the answer to a settings write, the content of a config file and what the page shows. It does
not check which internal function built them.

- Seam 1, the main one: a server test that starts agents with the fake `claude` and `codex` programs
  and reads the env and arguments each one got. It is the highest point that covers all three launch
  paths, so one table can walk queue agents, a Judge, an interactive session, a resume and the
  merge-conflict agent. The fake programs record argv today. They need to record the env too, and the
  verify scenario uses the same record. The same table starts the server with the names gx removes in
  its env and checks that they are missing from each agent's record.
- Seam 2: unit tests of the env function for name rules, expansion order, skipped entries and
  duplicates. These cases are too many to run through a server.
- Seam 3: the existing config load tests for the migration and for hand-typed bad entries.
- Seam 4: the existing settings write tests for refusals, including a write that keeps a stored bad
  entry.
- Seam 5: component tests of the settings row for the editor's states, and Playwright flows for the
  global and project journeys.
- Seam 6: the existing headless runner tests, for a launch with no process cap whose program is only
  on the launch `PATH`. No setting turns the cap off, so a server test cannot reach this case.
- A test pins that a Codex launch and a resume carry a flag that forces Codex's embedded mode, and
  that the four overrides are present only with the toggle on and never for a Judge.
- Prior art: the launch env and session launch argument tests, the Judge launch tests, the Codex
  argument tests, the notification kinds migration tests, the settings reload tests and the settings
  page Playwright journeys.

## Verification

Global editor (stories 1 to 7, 13 to 15)

- Surfaces: web Settings, Agents, "Launch" group, scenario `env-vars`, at 390px and at desktop width.
- Flows: the new flow "Environment variables, global" and catalog flow 200 (Settings page, global
  journey).
- Add a variable, open it, change it, cancel a change, delete it and reset the list. Check
  `config.json` after each save. With one row open, tapping another leaves one open row.
- A long value is cut on the row and shown in full when open.
- The open editor's boxes read "Variable" and "Value", with the placeholders VARIABLE and value. This
  differs from the mock on purpose.
- The description bullets and the yellow note are as in Mock states `b-global-phone`.
- New to write: scenario `env-vars` and the flow "Environment variables, global".

Refusals (stories 8 to 12)

- Surfaces: web Settings, global editor, scenario `env-vars`, and the server CLI.
- Flow: the new flow "Environment variables, global".
- Save `GX_AGENT`, `HOME`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`,
  `XDG_CACHE_HOME`, `XDG_CONFIG_HOME`, `TERM`, `COLORTERM`, `DISABLE_AUTOUPDATER`, `CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT`,
  `CLAUDE_CODE_CHILD_SESSION`, `CLAUDE_CODE_SESSION_ID`, `CODEX_THREAD_ID`, `1BAD` and a name already
  in the list. Each keeps the row open with one
  "Not saved:" line and leaves `config.json` unchanged. See Mock states `b-edit-error-phone`.
- Save `XDG_RUNTIME_DIR=/x`. It saves.
- `gx server settings-set --set 'agents.env=["GX_AGENT=x"]'` exits 1 and prints
  `not saved: agents.env:` and a reason.

Project editor (stories 16 to 24)

- Surfaces: web Settings of the scenario's main project, scenario `env-vars`, at 390px.
- Flows: the new flow "Environment variables, project" and catalog flow 201 (Settings page, project
  journey).
- The merged list shows Global, Overrides and Project chips. Override a global row, check
  `project.json`, then "Use global" and check it again.
- "+ Add variable" with a global name makes an Overrides row. A name already in the project's list is
  refused with "Not saved:".
- Delete a Project row. "Remove project variables" removes the project's list.
- Delete the project's only entry. `project.json` holds no `agents.env` key, and the "Added" chip and
  "Remove project variables" are gone. The same on the global page removes the key from
  `config.json`.
- Override a global row with an empty value. The row saves and `project.json` holds `NAME=`.
- See Mock states `b-project-phone`.
- New to write: the flow "Environment variables, project".

Agents get the variables (stories 25 to 28)

- Surfaces: queue agents, interactive sessions and the merge-conflict agent on a temporary server,
  scenario `env-vars`, whose fake agents record their env.
- Set a global variable and a project variable, then run a queue ticket, a Judge and a One-off, start
  a Chat and a Design, and cause a merge conflict. Each recorded env holds both variables.
- Change the global value with `gx server settings-set`. A running agent keeps the old value. A
  resume and a model switch of a session record the new one.
- End a session, change the global value again and Restore the session. It records the newest value.
- A project value wins over the global one in that project only.
- Set a global `GOCACHE` to an empty folder of the scenario. A Codex queue agent, a Codex Chat and a
  Codex merge-conflict agent each name that folder, with symlinks resolved, among the writable roots
  in their recorded argv.
- New to write: scenario `env-vars` with fake agents that record their env, and the flow
  "Environment variables reach agents". The flow is one test: a Claude queue ticket, a Claude Chat
  and a merge-conflict agent each record a global and a project variable. The server tests of the
  launch tickets cover the other agents and rules, and these verify steps run them once on a test
  server.

Names gx removes (story 9)

- Surfaces: the recorded env of a fake agent on a temporary server, scenario `env-vars`.
- Restart the server with `CLAUDECODE=1`, `CLAUDE_CODE_ENTRYPOINT=cli`,
  `CLAUDE_CODE_CHILD_SESSION=1`, `CLAUDE_CODE_SESSION_ID=stale` and `CODEX_THREAD_ID=stale` in its
  env.
- With Claude and again with Codex, run a queue ticket, start a Chat, resume it and cause a merge
  conflict. No record holds any of the five names.
- The Chat records still hold `DISABLE_AUTOUPDATER=1`, `TERM`, `COLORTERM` and `GX_AGENT_SESSION`.
- Set `agent-runner` to `headless`, restart the server with the same env and run a queue ticket. Its
  record holds none of the five names.
- New to write: nothing. Server tests of the launch tickets pin these names.

Values and programs (stories 29 to 33)

- Surfaces: the recorded env of a fake agent on a temporary server, scenario `env-vars`.
- Set `PATH=${HOME}/extra:${PATH}`, `A=${NOT_SET}x`, `B=$HOME` and a name the server's env already
  has. The record holds the expanded `PATH`, `A=x`, `B=$HOME` and the setting's value for the server
  name.
- Put a fake `claude` in a folder that only the setting's `PATH` names, first in order. The launched
  agent is that program, on a queue launch and on a Chat.
- Do the same with a fake `codex`, on a Codex queue launch and on a Codex Chat.
- Restart the server with a `PATH` that holds no `claude`. With the setting's `PATH` naming the fake
  `claude`, the queue claims a ticket, a Chat starts, and both run that program.
- Set `agent-runner` to `headless`, restart the server and run a queue ticket. The launched agent is
  again the program from the setting's `PATH`.
- New to write: nothing. Server tests of the launch tickets pin these checks.

Migration and hand edits (stories 34 to 37)

- Surfaces: `config.json` and `project.json` of a temporary server, the server log, and web Settings,
  global and project, at 390px.
- Two seeded scenarios show the skipped rows. `env-vars-skipped` has the global list
  `HTTPS_PROXY=http://proxy.corp:3128`, `HOME=/tmp`, `DEBUG`. `env-vars-skipped-project` has the
  global list `HOME=/tmp` and the main project's list `GX_AGENT=mine`.
- Start a server on a config whose `server.tab-env` is `["A=1","NOEQ","GX_X=1","A=2"]`. The file then
  holds `agents.env` with `A=2` only and no `server.tab-env`. The log has one line for `NOEQ` and one
  for `GX_X`.
- With the server stopped, write the same old config again and run `gx tickets root`. The file still
  holds `server.tab-env` and no `agents.env`. Start the server. The file is migrated and the log has
  the lines for `NOEQ` and `GX_X`.
- `gx server settings` lists `agents.env` and no `server.tab-env`.
- Type `HOME=/tmp` and `OK=1` into `agents.env` by hand. The server still loads, the page shows both
  rows, saving another row works, and an agent gets `OK` but keeps its own `HOME`, with one log line.
- The `HOME` row has the "Skipped" chip, a struck name and value, and a "Skipped at launch:" line
  with a reason, on the global page. The `OK` row has none of these. Type a refused entry into a
  project's `agents.env`: its project page shows the row the same way, with the "Project" chip next to
  "Skipped".
- Type `DEBUG` into `agents.env`. Its row shows `DEBUG` as the name, no value line and the skip line.
  Open it: the name box holds `DEBUG`, the value box is empty and no skip line shows. Save, and
  `config.json` holds `DEBUG=`.
- Open the skipped `HOME=/tmp` row, change the value to `/x` and Save. The row stays open with a
  "Not saved:" line, and `config.json` is unchanged.
- Set the global list to `NODE_OPTIONS=x`, `DEBUG` and the project list to `NODE_OPTIONS=a`,
  `NODE_OPTIONS=b`, `DEBUG=1`. The project page shows, in order, `NODE_OPTIONS` `a` with "Overrides",
  the global `DEBUG` with "Global" and "Skipped", `DEBUG` `1` with "Project", and `NODE_OPTIONS` `b`
  with "Project" and "Skipped".
- `gx server settings` prints a skip reason with `HOME=/tmp`, and none with `OK=1`.
- See Mock states `b-global-skipped-phone` and `b-project-skipped-phone`.
- New to write: scenarios `env-vars-skipped` and `env-vars-skipped-project`, and component tests of
  the settings row for the skipped rows and their order. No new flow.

Codex policy toggle (stories 38 to 40)

- Surfaces: web Settings (global and project), and the recorded argv of a fake `codex`, scenario
  `env-vars`.
- The toggle is off by default and its description names `config.toml`. A Codex launch then has no
  `shell_environment_policy` argument.
- Turn it on. A Codex queue agent, a Chat and its resume carry the four overrides. A Codex Judge does
  not.
- Turn it off for one project. That project's launches have none, and another project's still do.
- New to write: nothing. Server tests of the Codex ticket pin these checks.

CLI (story 41)

- Surfaces: `gx server settings` and `gx server settings-set` on a temporary server.
- `gx server settings-set --set 'agents.env=["A=1"]'` exits 0, and `gx server settings` shows the
  value. With `--project <name>` the same works on `project.json`. `--remove agents.env` removes it.

**Mock states**

- `$(gx tickets root)/env-vars/mocks/10-skipped-row.html`, `b-global-phone`, 390px, scenario `env-vars`, parts `settings-card`, `description`, `override-note`, `codex-path-note`, `restart-note`, `env-editor`.
- `$(gx tickets root)/env-vars/mocks/10-skipped-row.html`, `b-edit-error-phone`, 390px, scenario `env-vars`, parts `settings-card`, `env-editor`, `error-text`.
- `$(gx tickets root)/env-vars/mocks/10-skipped-row.html`, `b-project-phone`, 390px, scenario `env-vars`, parts `settings-card`, `description`, `override-note`, `codex-path-note`, `restart-note`, `env-editor`, `inherited`, `edit-overrides`.
- `$(gx tickets root)/env-vars/mocks/10-skipped-row.html`, `b-global-skipped-phone`, 390px, scenario `env-vars-skipped`, parts `settings-card`, `env-editor`, `skipped-refused`, `skipped-no-equals`. The reason texts are samples.
- `$(gx tickets root)/env-vars/mocks/10-skipped-row.html`, `b-project-skipped-phone`, 390px, scenario `env-vars-skipped-project`, parts `settings-card`, `env-editor`, `skipped-global`, `skipped-project`. The reason texts are samples.

## Out of Scope

- Marking a variable as secret or hiding values.
- Setting the variables on gx's helper jobs.
- Unsetting a global variable for one project.
- A resume from the TUI History tab. It keeps the terminal's env.
- A TUI editor for the variables.
- Reordering rows.
- Writing a literal `${NAME}`.
- Any flag, shell wrapper or `ZDOTDIR` against shell startup files or agent config files.

## Further Notes

- "The setting wins" means it wins over the env gx passes on from the server, on the agent process.
  gx makes no promise about what an agent's shell commands see after shell startup files and agent
  config files. Research showed that `.zshenv` wins in both agents, that Codex's login shell lets the
  other zsh files win too, and that Claude's `settings.json` `env` and a Codex
  `shell_environment_policy.set` also win.
- Codex always removes a short fixed list of its own launch names from shell commands. No setting
  brings them back.
- The four overrides were run against a restrictive policy on a launch and on a resume.
- `server.tab-env` allows names that the new setting refuses, such as `XDG_STATE_HOME`. The
  migration skips and logs them.
- gx's login state and usage readings describe the server's env. A variable that moves an agent to
  another account or API does not change them.
