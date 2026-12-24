# Where presentations plug into gx

Research for `gx:presentations-create-and-view/03`. Read at commit `6f4458def`.

## Summary

- A new page is a lazy route plus a short, fixed list of registrations. Copy One-offs for the text
  filter, not Initiatives or Archive: those two have no filter.
- Plain `h`, `l`, left and right are free at page level. The sidebar and some widgets use them only
  while they have focus or are open.
- gx has no key help except the Leader Chord box.
- A link to a new gx page does not open inside the app today. `Markdown.tsx` needs a change.
- `gx files url` cannot make a page link. The server's web base URL can.
- Codex cannot write a new `docs` folder from a gx chat, not even through a `gx` verb that writes
  directly. The folder must become a writable root, or the server must write.
- The web file routes refuse everything in the data folder except the tickets store. Images in a
  `docs` repo need a change there.
- Three installed skills compete for "make a presentation".

## The nearest list page

Which list pages have a text filter:

- One-offs (`webui/src/oneoffs/OneOffsPage.tsx`, 217 lines). The best model: a flat list, a search
  box, the query in the URL, `MultiFilter` for the project, a phone layout.
- Follow-ups (`webui/src/followups/FollowUpsPage.tsx`, 639 lines). It has the same box
  (`:521-541`), but it is a list and detail page.
- Initiatives (`webui/src/initiatives/InitiativesPage.tsx`) and Archive
  (`webui/src/archive/ArchivePage.tsx`) have no text filter.

How One-offs is built:

- Route: a `lazy()` import and `{ path: "/one-offs", element: ... }` with an injectable `fetchList`
  (`webui/src/routes.tsx:80-82`, `:460`). `createHashRouter`, so no server route serves the page.
- Sidebar menu: an item in `EpicsMenu`, the Epics icon in the sidebar footer
  (`webui/src/shell/SidebarFooter.tsx:153-157`).
- Page cache: `useFetched("one-offs", fetcher, conn, { id: query })`
  (`OneOffsPage.tsx:105-115`). `useFetched` reads and writes the `sessionStorage` copy itself
  (`webui/src/useFetched.ts`, `webui/src/pageCache.ts`) and refetches on server events.
  `webui/README.md` "Adding a page" sets the rule.
- Spinner and ready mark: `FullScreenLoader` and `useFetchedReady` (`OneOffsPage.tsx:116`).
- Filter box: `TextBox kind="search"`, `?search=` in the URL with `replace: true`, Escape clears it,
  and a separate `typed` state keeps the caret still (`:95-104`, `:167-186`). The server filters
  (`server/oneofflist/routes.go`), with `Query` in `server/wire/oneofflist`.
- Phone layout: `useWide()` wraps the filter row, gives the box a full line and moves row meta below
  the title (`:46-82`, `:158-186`). The frame is `DetailPage` (`webui/src/page/DetailPage.tsx`).
- Phone navigation: the same footer menu, in the sliding sidebar. `closeSliding()` closes it.
- Phone swipe: a rightward swipe anywhere opens the sidebar. A slide surface that takes swipes must
  set `data-no-sidebar-swipe` (`webui/src/shell/useSidebarSwipe.ts:10`, `:32`).

## Everything a new page must be added to

Web:

- `webui/src/routes.tsx`: the lazy import, the route, a `RouteFetchers` field. A presentation
  address holds a colon (`project:slug`), so the view route takes a splat (`routes.tsx` comment on
  `/initiatives/*`).
- `webui/src/routeNames.ts`: a `ROUTE_NAMES` entry per pattern.
- `webui/src/routes.test.tsx:1487-1520`: the list of route names, and the count in the test title.
- `webui/src/pageHeaders.test.tsx:375-417`, `:779-782`: at least one row per pattern (loading,
  failed, empty). The test "every page route pattern has a row" fails otherwise.
- `webui/src/page/title.ts`: the `PageTitle` kind.
- `webui/src/page/PageIcon.tsx`: an icon path.
- `webui/src/shell/SidebarFooter.tsx` and `SidebarFooter.test.tsx:113-135`: the menu item. The test
  checks which items sit before the separator.
- `webui/src/hrefs.ts`: the href helpers.
- A new part in `src/ui` or `src/page` needs a gallery entry and a `sharedParts` row
  (`webui/README.md` "Adding a component"; `src/gallery/catalog.test.tsx`,
  `src/gallery/registry.test.tsx`). `src/ui/raw-style.test.ts` refuses raw colors and fonts.

Server and CLI, for the list and detail reads:

- A package with `Routes() []wire.Route`, added to `assembleRoutes` (`server/routes.go:60`).
  `Web: wire.WebRead` (`server/wire/route.go`).
- Wire types under `server/wire/`, a `tygo.yaml` entry, `make web-types`.
- An `apiclient` method and a `gx server ...` verb (ADR 0028;
  `cmd/serverapi/oneoff/server_oneoffs.go` is the model).
- `routeVerbs` in `cmd/server_parity_test.go:15` (`TestRouteTableHasCLIVerbs`, `:247`).
- The allowlist in `TestWeb_EverythingElseIs404` (`server/web/web_test.go:251`).
- Size guard: 50 Go files, 4500 source lines per folder, 1000 lines per file
  (`sizeguard/sizeguard_test.go:26-33`).

Browser tests:

- The default is no new flow. A new one must be approved in the spec as `New e2e flows: N`
  (`.claude/skills/gx-only-e2es/SKILL.md`; `playwrightguard/budget_guard_test.go`). The spec for
  this feature should decide N. Real keys and full screen are the likely reason for one flow.
- A new flow needs a `webui/e2e/CATALOG.md` entry, and new routes and labels go in its
  "Routes and labels" list.

## Keys

Single keys have no central registry. Each page or widget adds its own `keydown` listener. The usual
guards are `isTextTarget` (`webui/src/shell/keys.ts`), `hasLayer()` (`ui/modal/layers`), no
modifiers, and `e.defaultPrevented`. `diff/DiffPage.tsx:360-423` is the page-level example.

Key sequences exist only as Leader chords:

- `ChordHost` opens on the Leader key and then takes the next key
  (`webui/src/shell/ChordHost.tsx:66-99`). No timer, no longer sequences.
- The table is `chordTable` (`webui/src/shell/chords.ts`): the open entity's registry actions, then
  app chords (`c C d b B h`), Back and Forward (`, .`), next and previous item (`j k`).
- `Leader h` is History (`chords.ts`, `appChords`). It does not clash with a plain `h`.
- A page cannot register its own chord. Only an entity action (`useOpenEntityActions`) or a change
  to the app table adds one.

Where plain `h`, `l`, left and right already mean something:

- Sidebar, only while a row has focus: right or `l` expands, left or `h` collapses
  (`shell/SidebarKeys.ts:104-113`). It calls `preventDefault`, so a page listener on `window` must
  skip `e.defaultPrevented` events.
- Card grids, only while an item has focus: arrows and `hjkl` move (`select/pageKeys.ts:18-22`).
- Image viewer modal: left and right change the image (`page/design/ImageViewer.tsx:127-133`).
- Dev-only prototype switcher: left and right (`dev/PrototypeSwitcher.tsx:37-38`).
- Open popups: `page/shell/ModelPopover.tsx:209`, `ui/menu/PhoneMenu.tsx:209-212`,
  `ui/compare/Compare.tsx:271`.

So a presentation view can take all four.

Help: there is none for page keys. The Chord box (`shell/ChordBox.tsx`) lists chords only. I searched
`webui/src` for a shortcuts or help overlay and found none. The view must show its keys on screen,
for example as tooltips on the slide switcher.

Full screen: nothing in `webui/src` calls `requestFullscreen`. It is new work. Browser support on
iPhone was not checked here.

## Links from a chat reply

The one renderer is `webui/src/page/markdown/Markdown.tsx:155-169`:

- A full `https://.../#/files/...` link is checked with the server. If it is gx's own, it opens in
  the app (`ViewerLinkTarget`, `:97-113`). The server check is `ViewerLinkPath`
  (`server/web/webviewerlink.go:15-38`): own host, own port, `/files/` only.
- Every other full link, a gx page link included, gets `target="_blank"` (`:89-95`).
- A relative `#/presentations/x` link renders as plain text (`FileTarget`, `:60-79`). Ticket
  addresses are the only other in-app links.

So a clickable in-app presentation link needs a code change. The clean one: keep the full URL (it
also works in a terminal chat), and widen the server's own-link check from `/files/` to the
presentation route. A check of `window.location.origin` in the browser is not enough, because the
server prints one host and the Person may browse by another.

How the Agent gets the address:

- `gx files url` calls `POST /v1/hosted-files/url` (`cmd/files/files.go:30-61`). The server builds
  `base + "/#/files" + path` (`server/files/url.go:11`). It only links files.
- `base` is `Web.URL()`, which follows the allowed hosts (`server/web/web.go:212-218`). It is empty
  when the web UI is off, and then the verb refuses (`server/hostedfiles/hostedfiles.go:159-187`).
- The same base is in the handshake as `web_url` (`server/rootroutes.go:220`), and
  `gx server web-url` prints it.

So the presentation verb should print the full link itself, from the server's `web_url`. It needs no
new route. With the server down it can only print the address.

Every non-loop Claude session is also told to link files with `gx files url`
(`harness/systemprompt.go:35`). The presentation skill must say to send the page link instead.

## The Agent-facing command

How a store verb is built:

- Two kinds (ADR 0030). Content is written directly to the file under a lock, then the server is
  pinged (`cmd/ticketref/ping.go:24-34`). It works with the server down. Orchestration goes through
  the server, and refuses when it is down. A presentation is content.
- Namespace: `gx <noun> <verb>` for direct writes, `gx server ...` for the server.
  `cmd/initiatives/initiatives.go` is a small, self-contained direct-write group. Its `runNew` runs
  every check before the first write (`:49-83`).
- Target: `tickets.ResolveEpicTarget` turns `project:name` or a bare name plus the cwd into a
  project folder (`tickets/store.go:148-171`). `scratch` is a built-in project
  (`server/projects/builtin/builtin.go:5-6`).
- Body input: `--body -` reads stdin, as `gx tickets add` does. Prefer a file path or
  `--body - < file`: the Bash guard refuses some heredoc forms (`cmd/agent/agent_guard.go:22`,
  `:88-92`).
- Errors: a typed error with a stable code (`tickets.AddressError`, `tickets/address.go:58-63`) and
  a non-zero exit. `--json` results carry `via` and `actor`. A server refusal answers 200 with
  `refused`, `reason`, `message` (ADR 0028).
- Every command group must refuse an unknown subcommand and print help when bare
  (`cmd/cmd_groups_test.go:35`).
- Server routes and parity: see "Everything a new page must be added to". ADR 0028 wants a verb for
  every route. A direct-write verb needs no route.

## Images and the web file routes

- The hosted-file checker denies the whole data folder (`~/.local/share/gx`) except the tickets
  store (`server/files/check.go:125-145`; `docs/web-ui-security.md:169-170`).
- Its known roots are the project worktrees and the tickets store
  (`server/hostedfiles/hostedfiles.go:81-85`).

So `/v1/files/...` answers 404 for `~/.local/share/gx/docs/...`. Two ways:

- Add the docs folder as a second exception and a known root. Little code, and images reuse the
  existing route, its token and its headers. `gx files url` then works for docs files too.
- A presentation-only asset route. Narrower, but a second path check to keep safe.

I would take the first.

## Skills

Delivery:

- A skill is a folder under `skills/` named in the `//go:embed` line (`skills/bundle.go:19-21`).
- `gx skills install` copies the bundle to `~/.claude/skills` and `~/.agents/skills`
  (`skills/roots.go`; `skills/gx.md`). Codex reads the second. `gx server start` and `restart`
  refresh it (`cmd/serverctl/server.go:366`, `:684`).
- A new skill also needs a row in `wantInvocationPolicy` (`skills/bundle_test.go:313`). A skill that
  must trigger from a plain request has no `disable-model-invocation` and needs no
  `agents/openai.yaml` (`skills/gx.md` "Invocation policy").

How an Agent picks it:

- Claude picks by `description` (and `when_to_use`), cut at 1,536 characters
  (https://code.claude.com/docs/en/skills). The page's first 100,000 characters name no ranking
  between two skills that both match.
- gx chat sessions keep descriptions. Ticket (loop) agents see names only
  (`ralphloop/agent/agentargs/agentargs.go:14-19`), so the name must say what it is:
  `gx-presentation`.

Competing skills installed on this machine:

| Skill | Harness | What its description claims |
| --- | --- | --- |
| `frontend-slides` (the Person's own) | Claude and Codex | "Create or improve animation-rich HTML presentations ... slide decks" |
| `Presentations` plugin (`presentations@openai-primary-runtime`, enabled) | Codex | "Read, create or edit presentations. Default to Spaces" |
| `pptx` (synced from claude.ai) | Claude | decks and presentations; it defers to "a separate slides skill" when no format is named |

The synced `google-workspace` skill claims slides only when Google is named. The Codex
`openai-templates` plugin also has deck templates.

The description should say plainly that `gx-presentation` is the default for any request for a
presentation, slides or a deck that names no other format or tool. That is not a guarantee against
the Codex plugin or `frontend-slides`. Two further levers: a sentence in the gx system prompt
(`harness/systemprompt.go`), which gx's own sessions get, and the Person turning a competing skill
off. Only real runs show which one wins (see "Open probes").

## Writing under ~/.local/share/gx

Codex, from a gx chat:

- A launch uses the workspace-write sandbox with network access, plus a list of writable roots
  (`harness/codex.go:397-426`).
- A chat's roots are the git dirs of its folder, the project's ticket-store folder, the follow-ups
  epics, lock, check, brief and Go cache folders
  (`server/sessions/sessions.go:499-516`; `server/projects/codexroots.go:22-60`), plus
  `agents.writable-directories` and the `writable_roots` of Codex's `config.toml`
  (`harness/directories.go:25-66`). `~/.local/share/gx/docs` is in none of them by default.
- Probe result: a sandboxed command cannot write a folder outside the roots. A `gx` verb is such a
  command, so a direct-write verb fails too. A Unix socket connection works with network access, so
  a server write is not blocked.
- Probe result: a root does not cover its `.git`. Writing `docs/.git` needs `docs/.git` listed as a
  root of its own. This matters if the verb commits. It does not if the server commits.

So, with ADR 0030 kept (direct content writes): add the docs folder to `CodexRoots`, as the
follow-ups epics are, and create it before the launch. Add `docs/.git` only if the CLI commits. A
session launched before the upgrade keeps its old roots until it is resumed or restarted (inferred
from roots being launch arguments, not tested). Codex started outside gx gets none of these roots. It
would depend on its approval reviewer (not tested).

Claude, from a gx chat:

- A chat runs in `--permission-mode auto` (`harness/claude.go:30-38`). gx adds no extra directory
  for the store (`server/sessions/sessions.go:381`, only `agents.writable-directories`). No sandbox
  is set.
- In auto mode, a file edit outside the working directory is not auto-approved. A classifier decides
  (https://code.claude.com/docs/en/permission-modes). Shell commands go to it too.
- So code and docs cannot say that the write always passes. It needs a real run (below). A `gx`
  verb gives the Agent one clear command to run. An allow rule for it would settle the matter, but
  adding one is the Person's choice.

## Open probes

Not run. Each needs a real Agent session.

- Claude write: in a gx web Claude chat in any repo project, send "Run
  `mkdir -p ~/.local/share/gx/docs/scratch/probe`, then create
  `~/.local/share/gx/docs/scratch/probe/slides.json` containing `{}` with the Write tool." Report
  whether each call ran, asked, or was denied. Remove the `probe` folder after.
- Codex write: the same prompt in a gx web Codex chat, to see whether the approval reviewer lets an
  escalated write through before the root is added.
- Skill choice: once a draft `gx-presentation` skill is installed, send "make a presentation about
  X" in a new Claude chat and a new Codex chat, a few times each, and record which skill loads.
  Ticket 08 or 09 can do this.

## Probe commands

The sandbox facts come from this script. It runs no model. Codex CLI `0.177.4`, macOS.

```sh
SCRATCH=/path/to/an/empty/folder
mkdir -p "$SCRATCH/scripts" "$SCRATCH/base"
# save the script below as $SCRATCH/scripts/probe.py
python3 -I "$SCRATCH/scripts/probe.py" "$SCRATCH/base"
```

```python
"""Probe the Codex seatbelt with a gx-like layout. No model, no Agent session."""

import os
import socket
import subprocess
import sys
import threading

base = os.path.realpath(sys.argv[1])
work = os.path.join(base, "work")
docs = os.path.join(base, "gx-data", "docs")
home = os.path.join(base, "codex-home")
for d in (work, home, os.path.join(docs, "proj")):
    os.makedirs(d, exist_ok=True)
subprocess.run(["git", "init", "-q", docs], check=True)

# A Unix socket outside every writable root, served from this (unsandboxed) process.
os.chdir(base)
if os.path.exists("s.sock"):
    os.remove("s.sock")
server = socket.socket(socket.AF_UNIX)
server.bind("s.sock")
server.listen(8)


def serve():
    while True:
        conn, _ = server.accept()
        conn.close()


threading.Thread(target=serve, daemon=True).start()

WRITE = 'if ( : > "$1" ) 2>/dev/null; then echo yes; else echo no; fi'
CONNECT = (
    "import socket;s=socket.socket(socket.AF_UNIX);s.connect('../s.sock');print('yes')"
)


def run(roots, network, command):
    args = [
        "codex", "sandbox",
        "-c", 'sandbox_mode="workspace-write"',
        "-c", "sandbox_workspace_write.exclude_slash_tmp=true",
        "-c", "sandbox_workspace_write.exclude_tmpdir_env_var=true",
        "-c", "sandbox_workspace_write.network_access=" + ("true" if network else "false"),
    ]
    if roots:
        quoted = ",".join('"%s"' % r for r in roots)
        args += ["-c", "sandbox_workspace_write.writable_roots=[%s]" % quoted]
    args += ["--", *command]
    r = subprocess.run(
        args, cwd=work, env={**os.environ, "CODEX_HOME": home},
        capture_output=True, text=True, timeout=60,
    )
    out = r.stdout.strip()
    if out in ("yes", "no"):
        return out
    lines = r.stderr.strip().splitlines()
    return "no (exit %d: %s)" % (r.returncode, lines[-1] if lines else "")


def write(roots, path):
    return run(roots, True, ["/bin/sh", "-c", WRITE, "probe", path])


file_in_docs = os.path.join(docs, "proj", "slides.json")
file_in_git = os.path.join(docs, ".git", "probe")
print("write the cwd:", write([], os.path.join(work, "x")))
print("write docs, not a root:", write([], file_in_docs))
print("write docs, docs is a root:", write([docs], file_in_docs))
print("write docs/.git, only docs is a root:", write([docs], file_in_git))
print(
    "write docs/.git, docs and docs/.git are roots:",
    write([docs, os.path.join(docs, ".git")], file_in_git),
)
for network in (True, False):
    print(
        "connect to a Unix socket, network_access=%s:" % network,
        run([], network, ["/usr/bin/python3", "-I", "-c", CONNECT]),
    )
```

Output:

```
write the cwd: yes
write docs, not a root: no
write docs, docs is a root: yes
write docs/.git, only docs is a root: no
write docs/.git, docs and docs/.git are roots: yes
connect to a Unix socket, network_access=True: yes
connect to a Unix socket, network_access=False: no (exit 1: PermissionError: [Errno 1] Operation not permitted)
```
