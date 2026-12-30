# Agent scan of a project's checks

## Problem Statement

A Person adds a project from the web UI and then has to fill in its check config in the Set up checks dialog. gx presets that dialog from script names only. It misses commands with other names, files the gx default ignores, and languages with no default test. The dialog also saves only a full-run command, so a changed-files run keeps the gx default. A Person who does not know the repo well cannot tell what is missing.

## Solution

The Set up checks dialog gets a button, "Scan with an Agent". It starts a chat that runs a new `gx-project` skill. The Agent reads the repo, tries the commands it proposes (never a format command) and shows one proposal with a reason and a result for each command. The Person approves it on a question card, or types an edit. The Agent saves the approved config through gx.

The dialog can still be filled in by hand. Adding a project never starts a scan by itself.

## User Stories

1. As a Person who sets up checks, I want a "Scan with an Agent" button in the Set up checks dialog, so that an Agent can find the commands for me in a chat.
2. As a Person who pressed the button, I want to see that the chat is starting, and to see gx's reason when it cannot start, so that I know what to do next.
3. As a Person whose Claude is logged out, I want the button to say so and offer the login, so that I do not start a chat that cannot run.
4. As a Person with a scan chat already open for a project, I want the button to open that chat, so that I do not start a second scan.
5. As a Person in the scan chat, I want one proposal with the full and changed command of each kind and a reason for it, so that I can judge what I am approving.
6. As a Person in the scan chat, I want each proposed command tried and marked with its result, so that I do not save a command that was never shown to work without knowing it.
7. As a Person whose main checkout the scan runs in, I want the scan to skip unsafe scripts, install nothing, fix nothing and tell me which files changed, so that my checkout and accounts stay safe.
8. As a Person, I want to approve the proposal on one card and choose where it is saved, or not save it, so that nothing is written without my answer.
9. As a Person, I want to type a change to the proposal and see the new result before saving, so that I can correct the Agent.
10. As a Person whose save gx refuses, I want to read why and choose what to do, so that the scan's work is not lost.
11. As a Person who runs the skill by hand on a project that already has a check config, I want only the changes I approve, with old and new side by side, so that my other settings stay.
12. As a Person who uses Claude or Codex, I want the scan to work with either, so that my harness choice does not limit it.

## Implementation Decisions

### The scan button

A panel sits above the check rows in the Set up checks dialog, on both pages that open the dialog (Projects and Epics). The look is the approved mock. Its parts are `scan-panel`, `scan-button`, `scan-login` and `scan-problem`.

| State | Panel text | Button |
| --- | --- | --- |
| Ready | "An Agent reads the repo, tries the commands and proposes a config in a chat." | "Scan with an Agent" |
| Starting | same | off, with a spinner |
| Start refused or failed | same, and gx's message in red | "Scan with an Agent", usable again |
| Claude logged out | same, and the usual "Claude is logged out" note with its login button | off |
| Scan chat already open | "A scan chat for this project is already open." | "Open scan chat" |

- On success the dialog closes and the chat opens. Unsaved edits in the dialog are dropped with no warning.
- A failed start keeps the dialog and its edits. It is shown the same way a failed Save is (inline and as a toast).
- Keyboard focus stays on the scan button while the scan starts and after a failed start. The button is off in a way that lets it keep focus.
- "Save" and "Keep gx defaults" stay usable while the scan starts.
- Escape and the close button close the dialog as they do today, also while the scan starts. The start is not cancelled, and the chat opens when it succeeds.
- The Claude login gate follows the project's default harness, as Start Design's button does. A project on Codex is never gated.
- "Open scan chat" shows when the connection snapshot holds a live session with the project's scan chat name. It opens that session and does not call the start route. It works while Claude is logged out. An exited chat does not count.

### The start route

A new web write route takes a project name and returns the usual session result. It starts a plain chat in the project's trunk checkout, on the worker tier, with the project's launch harness. The first prompt is the `gx-project` skill command in that harness's form, followed by the project name.

- The chat has a fixed name per project and is created with a unique name. A second start returns the live chat.
- The server and the web page take the chat name from one shared definition. The implementer picks the name and the route path.
- It refuses an unknown project (`unknown-project`) and a project with no trunk checkout (`bad-request`). It passes on every refusal of session create (for example a logged-out Claude, or an Agent program that is not installed).
- It does not refuse a project that already has a check config.
- The route is web-only: it has no socket route and no CLI verb. The ADR on the server API lists it with the other web-only browser writes.

### The `gx-project` skill

A new bundled skill, started only by name (no model invocation, also in Codex). Its one argument is the project name. It is named everywhere gx lists bundled skills, and in the skills overview document.

**Step 1: find the project.** The argument names it. With no argument, the skill matches the current checkout against gx's list of project worktrees. With no match it stops and says to add the project first.

**Step 2: read.**

- The current check config: `.gx/config.json`, else the old `.gx/checks.json`, else the `checks` key of the project's `project.json`.
- gx's check status for the project: detection, the trunk name and the save targets.
- The repo: package scripts in every folder, build files (Makefile, mise, just), tool configs, test files and helpers, script bodies and header comments, CI workflows, `.gitignore`.
- A current config that does not parse stops the scan with gx's error.

**Choosing commands.**

- Start from the gx default. First work out what the default runs here, for each language and folder.
- Add a command only when the skill can name the gain. The usual answer for a kind is to leave it on the default.
- A command replaces the whole default of its kind, so it must cover every language the default covered.
- Use only tools the repo declares.
- A kind gets a `changed` command when the gain must also apply to changed-files runs.
- `{files}` in a changed command stands for all changed files, of every type, so the command must filter them itself.
- When tests start subprocesses or read data files, do not rely on a related-tests runner. Run the whole suite if it is fast.
- Call a test runner on the test folder, not bare.

**Step 3: try.**

- In the main checkout, one command at a time: lint, typecheck, guards, test. Every command in the proposal is tried, both full and changed. A changed command is tried with a few tracked files in place of `{files}`.
- A kind left on the gx default is not tried.
- A format command is never run, not even in check or list mode. The proposal leaves format on the default and keeps an existing format entry.
- The skill reads a script before it runs it. It does not run one that uses an account, sends, deploys or writes outside the repo (tool caches are fine).
- The skill installs nothing and fixes nothing.
- One command has 10 minutes. A command that hits the limit counts as "ran and failed".
- A missing tool or missing packages count as "never ran".
- On a sandbox refusal, the Agent asks for approval in the harness's normal way and runs the same command again. If refused, it counts as "never ran". It uses no other way around the refusal.
- The skill compares `git status` and `git diff` before and after each command and puts nothing back. The proposal lists what changed. In a plain folder with no VCS, the proposal says that changes cannot be listed.
- A command is never weakened to get a pass.

**Step 4: propose and ask.**

- A table with one row per kind: full command, changed command, the result of each, and one line of reason. A kind left on the default says what the default runs.
- A new command that ran and failed stays in the proposal, marked as failing, with its first error.
- A new command that never ran is left out, with the reason. The Person can add it by typing.
- The proposal says when a command needs packages installed first. The skill proposes no `setup` command.
- A proposal with nothing to add can still be saved, as `{}`.
- With a current config, the proposal shows old and new side by side for each change and keeps every setting the skill has no reason to change, including `setup`, `limits` and kinds that are off. A current command that the skill cannot or will not run is kept and marked as not tried.

The card is one printed question round, the last thing in the turn. The skill marks the session Actionable before it, as the other card skills do. Its title is "Save this check config?" and its answers are:

- "Commit on trunk"
- "This machine only"
- "Don't save"

Only two rules hide a save answer. A project with no VCS has no commit answer. When the repo already holds the checks, "This machine only" is not offered, because gx would ignore it and still report success. A checkout on another branch, or with uncommitted check files, hides nothing: gx refuses that commit, and the refused-save card handles it. When both rules apply, the skill says why and prints no card.

**Typed edit.** The Agent applies it, tries each new command (never a format command), and shows the proposal and the card again. A command the Person adds that the skill judges unsafe is kept, marked as not tried. Nothing is saved before a save answer.

**Step 5: save.**

- The Agent writes the whole checks value as JSON to a temporary file outside the repo and calls `gx server checks-save` with the project, the target and `--checks "$(cat <file>)"`. gx's commands need no change.
- A save replaces the whole checks value, so the value sent holds every kept setting.
- After a save, the chat says where it was saved (the commit on trunk, or `project.json`).
- On a refused save, the chat shows gx's message and a card titled "gx refused the save. What now?" with "Try again", "This machine only" (only when that target works) and "Don't save".
- "Don't save" ends the chat with nothing changed by the save.

### Harnesses

Claude and Codex are both supported. The skill text is the same for both, and the start route builds the skill command in the right form for each. In a repo the harness has never opened, its folder trust dialog appears before the skill starts, and the Person answers it with Show screen. The skill does nothing about it.

### Glossary

Add **Scan chat**: the chat in which the `gx-project` skill proposes a project's check config. **Onboarding** keeps its meaning.

## Testing Decisions

A good test here checks what a caller or a Person can observe: the route's answer and the session it creates, what the panel shows and calls, and the skill bundle's contents. It does not check private helpers.

- **Seam 1: the web mux, in a Go server test.** It is the highest seam for the route. It covers the chat's folder, name and prompt for both harnesses, the second start, and each refusal. Prior art: the web-only route test for subagent watch, and the Start Design server tests.
- **Seam 2: the Set up checks dialog, in vitest**, with the start call and the snapshot injected. It covers the five panel states, the dropped edits and "Open scan chat" making no start call. Prior art: the dialog's and the Start Design button's tests.
- **Seam 3: the skill text tests** (`skills/skilltext`), for the safety and save rules: never format, install nothing, read a script before running it, save nothing before a save answer, and the save call. Prior art: the rule tests for other skills there.
- **Seam 4: the skill bundle tests**, which must list the new skill's files and its invocation policy.
- A fake Agent cannot show that a skill's text is followed, so no test covers that.
- **One extended browser flow** for the real round trip from button to chat.

## New e2e flows

New e2e flows: 0

The Projects page journey (flow 266, scenario `checks-missing`) gets more steps: open the dialog for `demo`, press "Scan with an Agent", see the chat open, go back, open the dialog again and use "Open scan chat" to reach the same chat.

## Verification

### Scan button (story 1)

- Flow: 266, with these new steps: open the dialog for `demo`, press "Scan with an Agent" and see the chat open.
- Flows: 67 to 70 (the dialog still saves).
- Server check: the scan route on the web with `{"project":"demo"}` returns a session in demo's trunk checkout whose first prompt is the `gx-project` skill command followed by `demo`. A second call returns the same session id.
- Server check: the same call for a Codex project uses the Codex skill form.
- Web check (scenario `checks-missing`): edit a row in the dialog, press "Scan with an Agent". The chat opens and no dialog shows. Back on Projects, demo still has its "checks missing" mark and the dialog shows the preset rows again.
- Web check: the panel also shows in the dialog opened from the Epics page's missing-checks banner.

### Starting and refusals (story 2)

- Vitest: the starting state turns the button off with a spinner and leaves "Save" and "Keep gx defaults" usable. Keyboard focus is on the scan button while the scan starts and after a failed start.
- Web check (scenario `checks-missing`): answer the scan request with a refusal that carries reason `harness-missing` and a message. The message shows in red in the panel, a row edit made before the click is still there, and the button works again.
- Server check: the scan route refuses `no-such-project` with `unknown-project`, and a project with no trunk checkout with `bad-request`.

### Claude logged out (story 3)

- Vitest: with Claude logged out and a Claude project, the button is off and the "Claude is logged out" note and login button show. With a Codex project the button is usable.
- New scenario to write: `checks-missing-logged-out`, which is `checks-missing` started with Claude logged out. Check the same two things in the browser with it.

### Open scan chat (story 4)

- Flow: 266, with these steps after the chat opens: go back to Projects, open the dialog for `demo`, press "Open scan chat" and land on the same chat.
- Vitest: with a live session of the scan chat's name in the snapshot, the panel shows "A scan chat for this project is already open." and "Open scan chat", clicking it makes no start call, and it works with Claude logged out. With that session exited, the panel is ready again.

### The proposal (story 5)

- Skill text check on the bundled `gx-project` skill: it says what to read, holds each "Choosing commands" rule (start from the default, name the gain, cover every language, declared tools only, `changed` when the gain applies there, `{files}` filtering, whole suite for subprocess or data-file tests, test folder not bare), and asks for one table row per kind with full command, changed command, results and reason.
- Bundle check: `go test ./skills/` passes with the new skill in the required files and the invocation policy (model invocation off, also for Codex).

### Trying commands (story 6)

- Skill text check: the try order is lint, typecheck, guards, test; full and changed are both tried; a default kind is not tried; 10 minutes per command; "ran and failed" stays and is marked with its first error; a new "never ran" command is left out with the reason; no command is weakened; no `setup` is proposed and the proposal says when packages are needed.

### Safety (story 7)

- Skill text check: never run a format command in any mode; read a script before running it; skip one that uses an account, sends, deploys or writes outside the repo; install and fix nothing; compare `git status` and `git diff` around each command, list the changes and put nothing back; say that changes cannot be listed in a plain folder.

### The card and the save (story 8)

- Skill text check: the card title "Save this check config?", the answers "Commit on trunk", "This machine only" and "Don't save"; no commit answer with no VCS; no "This machine only" when the repo holds the checks; a wrong branch or uncommitted check files hides no answer; no card when both rules apply; the session is marked Actionable first; nothing is saved before a save answer; the save uses `--checks "$(cat <file>)"` with a file outside the repo.
- CLI check against the temporary server, project `demo` of scenario `checks-missing`: write a checks JSON with a `full` and a `changed` command to a file outside the repo, then `gx server checks-save --project demo --target repo --checks "$(cat <file>)"` exits 0, trunk has one new commit with `.gx/config.json`, and `gx server checks --project demo --json` reports `missing: false`.

### Typed edit (story 9)

- Skill text check: a typed edit is applied, each new command is tried (never a format command), and the proposal and card are shown again; an unsafe added command is kept and marked as not tried.

### Refused save (story 10)

- Skill text check: a refused save shows gx's message and a card titled "gx refused the save. What now?" with "Try again", "This machine only" (only when it works) and "Don't save".
- CLI check against the temporary server: with demo's main checkout on a branch other than trunk, `gx server checks-save --project demo --target repo --checks '{}'` exits 1 and prints `refused (` with a reason and a message, and the same call with `--target project.json` exits 0.

### Existing config (story 11)

- Skill text check: the current config is read from `.gx/config.json`, the old file or `project.json`; a config that does not parse stops the scan; changes show old and new side by side; every other setting is kept; a current command that cannot or will not run is kept and marked as not tried; when the repo holds the checks, "This machine only" is not offered; with no argument the skill finds the project from the checkout, or says to add the project first.

### Claude and Codex (story 12)

- Server check: the scan route's first prompt is in the right skill form for a Claude project and for a Codex project.
- Skill text check: on a sandbox refusal the Agent asks for approval in the harness's normal way and runs the same command again, and counts a refused approval as "never ran".
- Bundle check: the new skill has its Codex invocation policy file.

**Mock states**

Every line uses `$(gx tickets root)/onboarding-agent-checks/mocks/07-ticket-creation-mock.html`. Each starts on the Projects page and clicks the "checks missing for demo" mark. The desktop states also show the page behind the dialog (parts `sidebar`, `scratch-button`, `nav-buttons`, `row-auto-auto-epic`, `row-demo-demo-epic`, `tray`).

- `ready-phone`, 390, `checks-missing`, parts `scan-panel`, `scan-button`: open the dialog
- `ready-desktop`, 1280, `checks-missing`, parts `scan-panel`, `scan-button`: open the dialog
- `starting-phone`, 390, `checks-missing`, parts `scan-panel`, `scan-button`: hold the scan request, then press the button
- `starting-desktop`, 1280, `checks-missing`, parts `scan-panel`, `scan-button`: hold the scan request, then press the button
- `failed-phone`, 390, `checks-missing`, parts `scan-panel`, `scan-button`, `scan-problem`: answer the scan request with the mock's refusal, then press the button
- `failed-desktop`, 1280, `checks-missing`, parts `scan-panel`, `scan-button`, `scan-problem`: answer the scan request with the mock's refusal, then press the button
- `missing-phone`, 390, `checks-missing`, parts `scan-panel`, `scan-button`, `scan-problem`: answer the scan request with a `harness-missing` refusal with the message "claude is not on PATH (from the project default). Install it or change the default harness", then press the button
- `missing-desktop`, 1280, `checks-missing`, parts `scan-panel`, `scan-button`, `scan-problem`: answer the scan request with a `harness-missing` refusal with the message "claude is not on PATH (from the project default). Install it or change the default harness", then press the button
- `loggedout-phone`, 390, `checks-missing-logged-out`, parts `scan-panel`, `scan-button`, `scan-login`: open the dialog
- `loggedout-desktop`, 1280, `checks-missing-logged-out`, parts `scan-panel`, `scan-button`, `scan-login`: open the dialog
- `open-phone`, 390, `checks-missing`, parts `scan-panel`, `scan-button`: press the button once, go back to Projects, open the dialog
- `open-desktop`, 1280, `checks-missing`, parts `scan-panel`, `scan-button`: press the button once, go back to Projects, open the dialog

## Out of Scope

- `gx project add` offering the scan. The terminal command stays as it is, and the skill can be run by hand in a chat.
- Writing new scripts and fixing failing checks in the scanned repo.

### Left out

- Extra: a scan button for a project that already has a check config, even an empty one. The skill can be run by hand there.
- Extra: new fields for `changed` commands in the Set up checks dialog.
- Extra: "Verify tests" and "Daily full run" choices in the scan chat. Both can be set elsewhere in the web UI.
- Extra: proposing a `setup` command. An existing one is kept.
- Extra: a CLI verb to start a scan chat.
- Extra: a Spend group of its own for scan chats. They count as other chats do.
- Extra: a mention of the scan in the install and setup documents.
- Rare case: gx does not recognise the current Claude trust dialog text. Show screen answers it (filed as `gx:follow-ups/2712`).
- Rare case: a save publishes no event, so a page can keep "checks missing" for a while when no chat is running (filed as `gx:follow-ups/2713`).
- Rare case: a logged-out Codex (or a Claude logout gx has not noticed yet) ends in "agent still starting after 30s", as every chat does today (filed as `gx:follow-ups/2714`).
- Rare case: "Open scan chat" does not find a scan the Person started by hand, or a scan chat the Person renamed.
- Rare case: a check config saved after the skill read the current one (for example with "Save" in the dialog while the scan starts) is overwritten by the scan's save, with no warning.
- Rare case: after "Don't save" or a finished save the chat stays live. While the checks are still missing, the button says "Open scan chat" until that chat is stopped, and a new scan means typing in the old chat.

## Further Notes

- A trial on five small repos (2026-12-27, research branch `research/onboarding-agent-checks-02`) found the scan better than script detection plus the gx default in 6 of 25 repo-and-kind cells, the same in 19 and worse in none. Most of the gain needs a `changed` command.
- A real run (2026-12-27, research branch `research/onboarding-agent-checks-05`) took a stand-in skill from first prompt to a saved config on Claude and Codex, under one Person's harness settings.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| Does the start route get a CLI verb? | No, it is web-only | Nobody asked for a new command; the server API ADR allows a web-only browser write, and the skill can be run by hand |
| Does the route refuse a project that already has a config? | No | The button is only offered for a missing config, and the skill handles an existing one |
| Which model tier and harness? | Worker tier, the project's launch harness, no picker | Same as Start Design |
| Is the skill model-invocable? | No | It runs commands and saves config, so only an explicit start |
| What does a closed dialog do to a pending start? | The start goes on and the chat opens | The existing write behaviour; no cancel to build |
| How does a failed start show? | Inline in the panel and as a toast | Same as a failed Save |
| Is a kind left on the default tried? | No | The scan tries the commands it proposes |
| What happens to a current command that cannot or will not run? | Kept, marked as not tried | Dropping it would lose a working setting |
| Which save answers are hidden? | The commit with no VCS, and "This machine only" when the repo holds the checks. Nothing else | A wrong branch or uncommitted check files can be fixed, so the refused-save card handles them |
| What if both save answers are hidden? | Say why, print no card | A card with only "Don't save" asks nothing |
| Where is keyboard focus during and after a start? | On the scan button | A failed start must leave the Person where they can try again |
| What if the checkout is a plain folder with no VCS? | Say that changed files cannot be listed | There is no `git status` to compare |
| Spend group for scan chats | None added | It adds nothing the Person asked for |
| New glossary term | "Scan chat" | The approved button copy already uses the words |
| New e2e flows | 0; flow 266 is extended | Same scenario and journey; the other states are covered by vitest |
