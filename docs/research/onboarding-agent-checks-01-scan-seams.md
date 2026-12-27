# Where the Agent scan of checks plugs into gx

Ticket: `gx:onboarding-agent-checks/01`. Read at commit `89233c2a7`. Paths are relative to the repo
root. Nothing in product code changed. Installed CLIs for the probe and `--help`: Claude Code
2.1.358, `codex-cli` 0.177.4.

## What changes the design

- A CLI verb that saves a check config already exists: `gx server checks-save`
  (`cmd/serverapi/server_checks.go:16-44`). It takes the JSON as `--checks`, not on stdin.
- The save has no "already configured" refusal. It replaces the whole `checks` value
  (`server/projects/checksave.go:21-48`, `check/repoconfig.go:139-168`).
- gx does not answer the harness's folder trust dialog for a trunk checkout
  (`server/sessions/sessions.go:409`, `:555-562`). A project the person never opened in that harness
  can hold the scan chat at that dialog.
- With default settings, both harnesses can reach the gx server. A Claude sandbox that the person
  turned on blocks Unix sockets on macOS.

## Openers of the dialog and of onboarding

Web UI (the dialog is `SetupDialog`, `webui/src/page/checks/SetupDialog.tsx:157`):

| Opener | Where |
| --- | --- |
| "checks missing" chip on a project row | `webui/src/projects/ProjectsPage.tsx:71-82`, `:190` |
| Automatically after Add project, when checks are missing | `webui/src/projects/ProjectsPage.tsx:133-146` |
| Projects page renders the dialog | `webui/src/projects/ProjectsPage.tsx:203-210` |
| "Set up checks" buttons of the missing-checks banner | `webui/src/checks/MissingBanner.tsx:59-80` |
| Epics page renders the banner and the dialog | `webui/src/epics/EpicsPage.tsx:323`, `:358` |

Both pages offer it only for a project whose status is `missing`
(`server/projects/checkstatus.go:276-278`). `webui/src/gallery/catalog.ts:170` only lists the
component for the gallery.

CLI:

- `gx project add` asks in a terminal, or prints the command to run
  (`cmd/project/project.go:240`, `cmd/project/project_onboard.go:57-70`). With `--json` it returns
  `checks_missing` and `onboard_command` (`cmd/project/project.go:193-220`).
- `gx project onboard [project]` (`cmd/project/project_onboard.go:22-55`).
- `gx server checks` reads the status and `gx server checks-save` saves
  (`cmd/serverapi/server_checks.go:16`, `:67`).

TUI: no opener found. A search of `ui/` for `onboard`, `Set up checks` and `checks missing` found
nothing.

Docs that describe the flow: `README.md:43`, `SETUP.md:114` (Add project only, no word on checks),
`GLOSSARY.md:1681`, `docs/specs/better-tests.md:37-38` and `:217-240`,
`docs/specs/onboarding-projects-page.md:12` and `:61-68`.

## How a web button starts a skill chat

### Start Design

- Request: `POST /v1/backlog/start-design`, `WebWrite`
  (`server/sessions/startdesign/startdesign.go:157-163`; client
  `webui/src/backlog/backlog.ts:22`).
- The server picks the trunk checkout, a fixed name, `UniqueName`, the worker tier, and builds the
  prompt with `harness.SkillCommand` for the project's launch harness (`startdesign.go:49-60`,
  `:87-99`; `harness/skillprefix.go:7-16`). A test refuses a hardcoded `/gx-…` literal in other Go
  code (`harness/skillprefix_test.go:53`).
- Refusals of the route: `unknown-project`, `not-backlog`, `no-open-tickets`, and `bad-request` for no
  trunk checkout (`startdesign.go:63-90`; `server/wire/startdesign.go:5-8`).
- Refusals of the session create (`server/sessions/sessions.go:92-175`): `bad-request`,
  `unknown-harness`, `claude-logged-out`, `claude-keychain-locked`, `harness-missing`, `name-taken`.
- Second click: on `name-taken` the server returns the live session with that name
  (`startdesign.go:100-113`). An exited one does not block the name (`sessions.go:255`).
  The login and missing-harness checks run before the name check (`sessions.go:112-117`, `:172`),
  so a second click in those states is refused even while the chat is live.
- Navigation: `navigate(agentPath(res.session.id))` (`webui/src/backlog/BacklogPage.tsx:52-54`).
- Failed start: a refusal or a thrown error shows inside the sheet
  (`BacklogPage.tsx:47`, `:56`, `:73-77`; `webui/src/useWrite.ts:43-70`). A holder that fails to
  start gives HTTP 500, and the session is saved as Exited, crashed (`sessions.go:192-198`,
  `:542-553`).

### Initiative start

- Request: `POST /v1/initiatives/start-session`
  (`server/sessions/startinitiative/startinitiative.go:199-210`).
- The second click is found by the Initiative address in the session metadata, under a mutex, not by
  name (`startinitiative.go:68-83`, `:133-139`). It uses the strongest tier and puts the chat in the
  Initiative's workspace (`:146-159`).
- A failed start is kept in server memory and shown on the page as "The session did not start: …"
  (`startinitiative.go:85-115`; `webui/src/initiatives/InitiativePage.tsx:310-345`). The page
  navigates on success (`:324`).

### No Agent installed, or not logged in

- Not installed: refusal `harness-missing`, "`<program>` is not on PATH (from …). Install it or change
  the default harness" (`server/harness/harnesspath.go:46-52`, `:93-99`). The web has no check before
  the click.
- Claude logged out or keychain locked: the server refuses (`server/sessions/claudegate/claudegate.go:19-31`).
  The web disables the button and shows `ClaudeGateNote` with a fix button
  (`webui/src/claude/useClaudeGate.ts:18-38`, `webui/src/page/claude/ClaudeGateNote.tsx:13-72`,
  `BacklogPage.tsx:44`, `:79-83`).
- Codex logged out: there is no gate. The gate is Claude only (`claudegate.go:20`;
  `docs/adr/0028-server-api-mirrors-the-cli.md:57`). What the chat then shows is unknown.

### What a new start route also needs

`POST /v1/sessions/create` already starts a chat from the web with a name and a prompt, but its body
has no unique-name field (`server/sessions/sessionwebcreate.go:15-40`). A new route needs the route
entry, a CLI verb (`cmd/server_parity_test.go`) and the web allowlist (`server/web/web_test.go:259-264`);
see "Adding a server route" in `.ai/index.md`.

## The save path

### `POST /v1/checks/save`

- Web write route (`server/projects/routes.go:34-36`). Body: `project`, `target` (`repo` or
  `project.json`), `checks` (`server/wire/misc.go:188-194`). Bad JSON gives 400.
- Refusals (`server/projects/checksave.go:21-103`): unknown project, `checks` empty or invalid, bad
  target, `repo` target on a project with no VCS, no trunk checkout, trunk checkout on another branch,
  uncommitted changes in the check files, failed commit, and a main config file the save cannot merge
  into. `{}` is accepted.
- It accepts `changed`, `affected` and `limits`. `full` is required in the object form, `limits` is
  only for `test`, and unknown fields or kinds are refused (`check/config.go:168-174`, `:225-375`).
  A plain string and `false` are also valid. The object form also takes `always`, and for `test`
  `binary-tests`, `go-tags`, `fallback` and `affected-map`. `setup` and the large-file key are
  accepted beside the kinds (`check/config.go:214-221`).
- The dialog sends only `{full}` or `false` (`webui/src/checks/setup.ts:53-61`).
- A `repo` save makes one commit on trunk (`checksave.go:145-206`). A `project.json` save is ignored
  while the repo has its own checks (`server/projects/checkstatus.go:325-345`).

### Clients

- `apiclient`: `cl.Admin.SaveChecks` (`apiclient/admin.go:114-120`), over the server's Unix socket
  (`apiclient/client.go:125-134`, `cmd/cmdbase/server.go:21-27`). It uses no web login.
- CLI: `gx server checks-save --project P --target repo|project.json --checks '<json>' [--json]`.
  A refusal is an error `refused (reason): message`, or a structured result with `--json`
  (`cmd/serverapi/server_checks.go:46-64`).
- From inside an Agent session: the read `gx server checks` worked from a Claude Code agent session
  and inside the Codex sandbox with network access on (see Probe commands). The save uses the same
  socket. The save itself was not run, because it changes state.

### CLI verbs that take a JSON body on stdin

No check verb does. The closest shapes to copy:

- `gx agents answer <session>` decodes a wire request from stdin (`cmd/agent/agents_answer.go:14-37`).
- `gx server judges submit` decodes a result from stdin (`cmd/serverapi/judgeverbs/judges.go:228-247`).
- `gx tickets resolve <addr> -` reads stdin (`cmd/tickets/tickets_resolve.go:40-47`).

## Do the pages clear the mark without a reload

Yes in normal use, by reading the code. No run confirmed it.

- Both pages read the status with `useFetched("checks", …)`
  (`webui/src/projects/ProjectsPage.tsx:122-126`, `webui/src/epics/EpicsPage.tsx:140`).
- `useFetched` reads again on mount and on **any** server event, debounced 500 ms
  (`webui/src/useFetched.ts:67-104`, `webui/src/refetch.ts:8-20`, `webui/src/connection.ts:241-249`).
  Returning to the tab also sends one (`connection.ts:284-297`).
- The server builds the status from the files on each read (`server/projects/checkstatus.go:256-278`,
  `:325-348`), so there is no stale server cache for it.
- The save itself publishes no event (`checksave.go:36-48`, `:91-102`). The page depends on some other
  event. A scan chat produces session events while it runs.
- A page that the person returns to can show the old cached mark for a moment before the read lands
  (`useFetched.ts:112-117`, `webui/src/pageCache.ts:1-10`).

Unknown: whether a save with no live session and an open, focused page produces any event at all
(the ticket-store watcher may see a `project.json` write). Settling run: open the Projects page on a
fixture server with no session, run `gx server checks-save` for both targets, and watch the chip.

## Each harness in the trunk checkout

gx supports Claude and Codex (`harness/harness.go:245-257`; other kinds are test fakes).

A chat from a start route like Start Design has no flow or ticket, so it counts as a plain chat
(`server/sessions/sessions.go:487-500`). The session env is the server env plus the agent variables
(`sessions.go:362-363`). Under launchd the server's `PATH` is the installing shell's `PATH`
(`cmd/serverctl/server_launchd.go:47-59`). systemd was not read.

### Claude

- Launch: `--permission-mode auto` unless `agents.claude-args` sets one (`harness/claude.go:34-40`,
  `server/sessions/sessions.go:455-484`). gx adds no sandbox setting. A plain chat gets the question
  hook, so `AskUserQuestion` shows as a web card (`sessions.go:480-483`).
- Commands: in auto mode a classifier reviews shell commands, and the person's allow, ask and deny
  rules apply first ([permission modes](https://code.claude.com/docs/en/permission-modes)). After 3
  blocks in a row or 20 in total, it goes back to prompting. A permission dialog shows as a web card
  (`server/sessions/chat/permissioncard.go:80-101`).
- Sandbox: off until turned on ([sandboxing](https://code.claude.com/docs/en/sandboxing)). When on,
  writes are limited to the working folders, and on macOS every Unix socket is blocked unless listed
  in `sandbox.network.allowUnixSockets` or `allowAllUnixSockets`
  ([settings](https://code.claude.com/docs/en/settings-reference)). That blocks `gx` commands inside
  the sandbox. Claude can ask to run a command outside it; in auto mode the classifier decides
  ([reference](https://code.claude.com/docs/en/sandbox-reference)).
- Trust dialog: gx leaves it for the person in a checkout gx did not make
  (`server/sessions/sessions_test.go:545-571`). The chat shows it as a card
  (`server/sessions/chat/claudefallback.go:116-140`).

### Codex

- Launch: `--approve-for-me`, `sandbox_workspace_write.network_access=true`, gx's hooks, the question
  tool for a plain chat, and writable roots (`harness/codex.go:396-426`,
  `server/sessions/sessions.go:441-450`, `:502-516`).
- `--approve-for-me` routes approval requests to automatic review in the workspace-write sandbox
  (`codex --help`).
- Writable: the checkout (workspace), its git dirs, the project's ticket folder, gx's lock and docs
  folders and the Go caches (`harness/codex.go:81-87`, `server/projects/codexroots.go:23-66`), plus
  `agents.writable-directories`. A lint or test tool that writes its cache elsewhere (other than the
  Go caches) needs an approval to leave the sandbox
  ([approvals and security](https://learn.chatgpt.com/docs/agent-approvals-security)).
- gx server: reachable with `network_access=true`, and `connect: operation not permitted` with it
  off (probed below).
- Trust dialog: gx does not answer it for a checkout it did not make. The dialog card reader is
  Claude's screen parser (`claudefallback.go:125`), so expect the Screen view for Codex. Not confirmed
  by a run.
- Codex shell approval dialogs get no web card (`permissioncard.go:80-85`).

### Unknown until a real run

| Unknown | Run that settles it |
| --- | --- |
| Whether a newly added trunk checkout shows the trust dialog, and whether the first prompt still arrives after a late answer (both harnesses) | Start a skill chat from a route in a repo never opened in that harness; wait a few minutes; accept |
| Whether the Codex trust dialog gets any web card | The same run with Codex |
| Whether Claude's auto mode lets the scan run lint, typecheck, guards and test commands | Run the skill on a few repo types and read `/permissions` "Recently blocked" |
| Whether Claude's auto mode lets `gx server checks-save --target repo` through, since it commits on trunk | Run the save from a scan chat in a fixture repo |
| Whether Codex's automatic review approves tools that write outside the writable roots (package stores, build caches) | Run the commands of a non-Go repo in a gx Codex chat |
| Whether tests that open local ports or Unix sockets pass in the Codex sandbox | Run such a test suite in a gx Codex chat |
| Whether, with the Claude sandbox on, the save gets through the unsandboxed retry | Turn the sandbox on and repeat the save run |
| What a logged-out Codex chat shows | Start a skill chat with an empty `CODEX_HOME` on a scratch server |

## Where a new bundled skill must be named

| Place | What happens when missing |
| --- | --- |
| `skills/bundle.go:19-20` `//go:embed` list | `TestEmbeddedBundleIncludesEverySkillDir` fails (`skills/bundle_test.go:251`) |
| `skills/bundle_test.go:25` `requiredFiles`, one entry per file | `TestEmbeddedBundleContainsRequiredFiles` fails: the lists must be equal (`:226`) |
| `skills/bundle_test.go:314` `wantInvocationPolicy` | No failure: the tests walk the map, so the skill goes unchecked |
| `skills/<name>/agents/openai.yaml`, for a manual skill | `TestManualSkillsHaveCodexInvocationPolicy` fails once the skill is in the map (`:386`) |
| `skills/gx.md:76` "Invocation policy" and `:195` "Layout" | No failure found; the layout list is already incomplete |
| `rootgroup/rootgroup.go:76` `openings` (with `migrations/ledgerattr_test.go:365-376`) | Optional: it decides the Spend group of a session by its opening command |
| `CHANGELOG.md` | Normal release note |

`gx skills` commands list the bundle from `skills.BundleSkillNames` (`skills/bundle.go:50`), and
`skills.ExtractBundle` installs from the embed, so neither needs a new entry. The vendored-skill
manifest applies only to a directory with a `LICENSE`.

## Probe commands

Run from a checkout of this repo on macOS, with a gx server running and `gx` registered as a
project. All three only read.

```sh
PROJECT=gx

gx server checks --project "$PROJECT"

codex sandbox -c 'sandbox_mode="workspace-write"' \
  -c sandbox_workspace_write.network_access=true \
  -- gx server checks --project "$PROJECT"

codex sandbox -c 'sandbox_mode="workspace-write"' \
  -c sandbox_workspace_write.network_access=false \
  -- gx server checks --project "$PROJECT"
```

Results: the first two printed the status. The third failed with
`dial unix $HOME/.local/state/gx/server.sock: connect: operation not permitted`.
`codex sandbox` also loads the person's own Codex config.

Other commands used: `codex --help`, `codex sandbox --help`, `claude --help`,
`gx server checks-save --help`, and `go test ./skills/` (passed, unchanged tree).
