# Re-adding an already added repo that still has missing checks (web Projects page)

Ticket: gx:onboarding-web-first-docs/02. Worktree at commit 6da3d0eec.

## Short answer

- The Person sees two things at once: a success toast "already added as demo", and the "Set up checks · demo" dialog opening on its own. The Add project dialog closes. There is no error and no no-op.
- This is the same dialog a first-time add shows. The only extra is the toast, which says the repo was already there.
- It would not confuse a new person. The toast explains why nothing new appeared in the list, and the checks dialog is the next step they need anyway.
- One small risk: the toast and the dialog arrive together, so the toast can be missed or sit behind the dialog's backdrop. The dialog itself never says "this project already existed".
- The code that decides it is the server's path match (`server/projects/projectadd.go:73-78`) plus the page's `added` handler (`webui/src/projects/ProjectsPage.tsx:139-146`) and the effect that opens setup (`ProjectsPage.tsx:133-137`).

## What the Person sees (live run)

Scenario `checks-missing`: projects `auto` and `demo`, both with a repo and no check config. The fixture's Epics page showed the "Missing check config" banner for both.

Steps run: open `#/projects`, click "Add project", type the demo repo's absolute path into "Folder", click "Add".

Result, read from the page 1.5 seconds after the click:

- Open dialogs: only "Set up checks · demo". The Add project dialog was gone.
- Toast text: "already added as demo" (it appeared in the page's toast nodes; the same text showed 3 times in the DOM snapshot, probably the toast library's live-region copies, not 3 toasts. I did not check this).
- No `role=alert` text, so no inline refusal.
- The checks dialog had the normal fields (Format, Lint, Typecheck, Guards, Test, Verify tests, Daily full run, Save to). Test showed "Recommended: Found in Makefile · test".

Not done: a screenshot, and the second add after saving checks (the existing flow covers that, see below).

## Code that decides it

- The server finds the repo by comparing the canonical repo path with each project's `repo`. On a match it returns `Existing: true` with the existing project's name and does not write anything (`server/projects/projectadd.go:73-78`). It does not look at check state.
- The result type documents this: `Existing` is true when the path was already registered, and `Name` is the existing project's (`server/wire/ops/projectadd.go:11-16`).
- The dialog treats "new" and "already registered" the same: `onAdded` runs after the server accepted the add (`webui/src/projects/AddProjectDialog.tsx:19-20`, `:63-66`). Only a refusal stays inline (`:27-28`, `:140-144`).
- The page's `added` handler (`ProjectsPage.tsx:139-146`):
  - closes the Add dialog (`:140`);
  - when `res.existing`, shows the toast "already added as <name>" (`:141-143`);
  - re-reads the projects and the checks (`:144`);
  - sets `justAdded` to `res.name` whenever there is a name, new or existing (`:145`).
- The effect at `ProjectsPage.tsx:133-137` opens `settingUp` when the fresh checks status says `missing` for `justAdded`, then clears `justAdded`. So an existing project with missing checks opens the checks dialog, and an existing project with checks set up does not.
- The "checks missing" mark and the dialog read the same status (`ProjectsPage.tsx:39`, `:71-82`).

## Intended or accident?

Intended. The spec has it as story 24: "As a person who adds a repo that is already registered, I want to see 'already added as <name>' and be taken on to the checks step when its checks are missing, so that a second add is not a dead end" (`docs/specs/onboarding-projects-page.md:41`; also `:77`, `:101`).

The gap is test coverage only. Flow 266 re-adds the same folder after the checks were saved, so it only proves the toast (`webui/e2e/checks.e2e.ts:214-220`, catalog at `webui/e2e/CATALOG.md:1189-1190`). Nothing asserts the dialog reopens when the checks are still missing. The live run above shows it does.

## Effect on SETUP.md and the README

- In this worktree there is no `SETUP.md`, and `README.md` has no text about adding a project (searched with `rg` for "gx project", "Projects page", "add.*project", "project add"). The CLI wording lives in specs only (for example `docs/specs/better-tests.md:37`).
- The Initiative's plan says the Person adds the first project from the Projects page, and SETUP.md never runs `gx project add` (`/Users/david/.local/share/gx/tickets/gx/onboarding-web-first-docs/ticket.md:62`).
- A new person who clicks Add twice, or whose agent already ran `gx project add`, lands in a sensible place. SETUP.md does not need a warning about re-adding. If it mentions the case at all, one line is enough: "Adding a folder again just opens its checks step."
- The terminal twin acts the same way: `gx project add` prints "already registered as <name>" and then runs the same checks step for new and existing projects (`cmd/project/project.go:234-240`). I read the code and did not run the CLI.
- Open point for ticket 04 (SETUP.md steps): a coding agent that follows SETUP.md and an earlier `gx project add` leaves the project with checks missing. The Person then sees the "checks missing" mark on the Projects page, not the dialog, until they click it (`ProjectsPage.tsx:71-82`).

## Probe commands

Run from the repo root. Set `SCRATCH` to any empty scratch folder first.

```
SCRATCH=/path/to/scratch
playwright-cli -s=preflight open about:blank
playwright-cli -s=preflight close
```

Start the fixture as a background shell call (it builds the web UI first, about 2 minutes), then wait for the env file:

```
go run ./testutil/gxfixture --env --web-build checks-missing > "$SCRATCH/fx.env" 2> "$SCRATCH/fx.err"
until [ -s "$SCRATCH/fx.env" ]; do sleep 3; done
rg -o "GXF_(WEB_URL|PID|BROWSER_SESSION|REPO)=.*" "$SCRATCH/fx.env"
```

Open the browser signed in, then go to the Projects page (use the printed `GXF_WEB_URL`, `GXF_PID` and `GXF_BROWSER_SESSION`):

```
go run ./testutil/gxfixture open <GXF_PID>
playwright-cli -s=<GXF_BROWSER_SESSION> goto "<GXF_WEB_URL>#/projects"
```

Add the demo repo again and read what is on the page (`<GXF_REPO>` is the fixture's repo, which is project `demo`):

```
playwright-cli -s=<GXF_BROWSER_SESSION> run-code "async page => { await page.getByRole('heading',{name:'Projects',level:1}).waitFor(); await page.getByRole('button',{name:'Add project'}).click(); const d=page.getByRole('dialog',{name:'Add project'}); await d.getByRole('textbox',{name:'Folder'}).fill('<GXF_REPO>'); await d.getByRole('button',{name:'Add',exact:true}).click(); await page.waitForTimeout(1500); return await page.evaluate(()=>({dialogs:[...document.querySelectorAll('[role=dialog]')].map(d=>d.getAttribute('aria-label')||d.textContent.slice(0,80)), toasts:[...document.querySelectorAll('[role=status],[data-scope=toast]')].map(t=>t.textContent), alerts:[...document.querySelectorAll('[role=alert]')].map(t=>t.textContent)})) }"
playwright-cli --raw -s=<GXF_BROWSER_SESSION> eval "() => document.querySelector('[role=dialog]').innerText"
```

Expected: `dialogs` is `["Set up checks · demo"]`, a toast says `already added as demo`, `alerts` is empty.

Stop everything:

```
go run ./testutil/gxfixture stop <GXF_PID>
playwright-cli -s=<GXF_BROWSER_SESSION> close
```

Notes: a failed `git worktree add ... -b` can still create the branch before it fails on the path, so check `git branch --list` before a retry. The fixture was started from the design worktree and the live gx server was never touched.
