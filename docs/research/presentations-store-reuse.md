# How the ticket store works, and what a docs repo can reuse

Ticket: `gx:presentations-create-and-view/02`. Read at commit `6f4458def`. File and line references
point at that commit.

## Short answer

- `storecommit` already takes a plain folder. A second loop on a docs folder gives `git init`,
  debounced commits, down-time commits and a best-effort push.
- gx never pulls, never fetches, never clones and never adds a remote. There is no conflict handling.
- "See it after a reload" needs no watch, no poll and no event. The server can read the docs folder
  on each request.
- Two things do not work for a docs folder today: the host-files route refuses it, and a Codex agent
  has no write access to it.
- There is no size limit and no cleanup on what the store's git history keeps.

## Store path and repo creation

- Default path: `<data dir>/tickets` (`config/ticket_store.go:29-39`). The data dir is
  `$XDG_DATA_HOME/gx`, else `~/.local/share/gx` (`config/dirs.go:90-96`).
- Keys: `ticket-store.path` (needs a restart), `commit-debounce` (default 60 s), `push-remote`
  (default empty) (`config/ticket_store.go:16-27`, `config/registry/entries_agents.go:109-116`).
- On a fresh machine, `server.New` creates the folders first: `EnsureScratchProject` writes
  `<store>/scratch/project.json` and `<data dir>/scratch` (`server/server.go:293-302`,
  `server/projects/scratch.go:62-78`).
- The git repo is made later, when the server starts serving: `server/server.go:794-799` →
  `Holder.StartStoreCommits` (`server/settings/holder.go:132-153`) → `storecommit.StartWith` →
  `EnsureRepo` (`storecommit/storecommit.go:21-30`). `EnsureRepo` runs `mkdir`, then `git init -q`
  if there is no `.git`. It writes no `.gitignore`, no first commit and no remote.
- A fresh machine gets an empty repo. There is no clone of an existing store.

## Commits, pushes and conflicts

- Only the server commits (`storecommit` is started only from `holder.go:138`). The ADR rule is "Only
  gx commits the store" (`docs/adr/0026-ticket-store-markdown-is-truth.md`, Consequences).
- Git identity is forced to `gx <gx@localhost>`, signing is off (`storecommit/storecommit.go:32-42`).
- Debounced commit: every change restarts a quiet period (`storecommit.go:248-289`). The message is
  `sync: <N> files` (`storecommit.go:292-314`). It stages with `git add -A`.
- What restarts the quiet period: the Store watch (`Touch`), the Store poll (`Check`, only if the
  dirty files changed) and a 60 s fallback ticker inside the loop (`server/server.go:806-813`,
  `storecommit.go:127-129`, `199-215`).
- Immediate commit: `storecommit.Immediate(path, msg)` commits now if a loop owns `path`
  (`storecommit.go:316-336`). The only caller is a ticket that reaches done, cancelled or paused:
  `<epic>/<NN>: <status>` (`ralphloop/ticketops/claim.go:273-284`). In a CLI process no loop runs, so
  the call does nothing there.
- On start, `Flush` commits edits made while the server was down (`holder.go:149-151`). On stop, a
  last sync commit runs (`storecommit.go:159-175`).
- A loop is kept per absolute folder, and `Immediate` picks it by path prefix (`storecommit.go:143-154`,
  `316-336`). So a second loop on another folder is safe.
- Push: after each commit, `git push <push-remote> HEAD` on its own goroutine, only when
  `push-remote` is set (`storecommit.go:220-246`, `292-314`). The value goes to git as it is, so it
  can be a remote name or a URL. SSH runs in batch mode, so it never prompts
  (`git/internal/run/run.go:146-153`).
- A failed push only logs `store push failed` (`holder.go:141`,
  `storecommit_test.go:265-286`). It is tried again after the next commit.
- No pull, fetch or merge exists in `storecommit`. If the remote has other commits, each push is
  rejected and only logged. Without a remote, commits stay local.
- `ticket-store.commit-debounce` and `push-remote` apply on reload with no restart
  (`holder.go:171-177`, `server/settings/reload.go:206-207`).

## Noticing outside edits and refreshing the web page

- ADR 0025: the Store watch is an optimization, the Store poll is the guarantee.
- One loop does both: `Index.KeepFresh` (`server/index/watch.go:47-132`). Poll every 2 s without a
  watch, 15 s with one (`watch.go:18-25`). Events are debounced by 50 ms.
- The watch: FSEvents on macOS with an fsnotify fallback (`server/index/storewatch_darwin.go:37-60`),
  fsnotify elsewhere (`storewatch_other.go`).
- A rescan reads and hashes all tickets and publishes `ticket-changed` per changed address
  (`server/index/index.go:80-112`, `206-228`).
- A CLI content write also pings the server for an immediate rescan (`watch.go:157-172`,
  `docs/adr/0030-direct-and-server-writes.md`).
- Events are `{type, address}` with a sequence number (`server/broker/broker.go:46-68`), streamed on
  `GET /v1/events` (`server/rootroutes.go:38`).
- The web page treats every event as "stale": it refetches the snapshot
  (`webui/src/connection.ts:240-250`). Pages with their own data use `useRefetchOnEvents`
  (`webui/src/refetch.ts`, 500 ms debounce).

## What takes a plain folder, and what is tied to tickets

Takes any folder, usable as it is:

| Function | Where | Note |
| --- | --- | --- |
| `storecommit.EnsureRepo`, `Start`, `StartWith`, `Immediate` | `storecommit/storecommit.go` | Messages are `sync: N files` or the caller's text. |
| `Loop.Touch`, `Check`, `Flush`, `Stop`, `SetSettings` | same | |
| `index.NewStoreWatch`, `NewDirWatch`, `WatchTree` | `server/index/` | Skips `.git`. The package name says "index", the code does not need it. |
| `imagestore.Check`, `Save`, `Find`, `List`, `Serve` | `server/imagestore/imagestore.go` | See the image section. |

Tied to the ticket store:

- `Index.KeepFresh`, `storeEventKind` (only `.md` files and folders matter,
  `server/index/watch.go:137-153`), `Refresh`, `Rescan`.
- `Holder.StartStoreCommits` and its friends: one `commits` pointer, `Startup.TicketStore`,
  `ticket-store.*` settings, the "store push failed" log (`server/settings/holder.go:66`, `130-177`).
- `commitStatusChange` (`ralphloop/ticketops/claim.go:273-284`).

So the docs repo needs its own start code (a second `StartWith`), not a change to `storecommit`.
Without a watch, the loop's 60 s fallback still commits within about 60 s plus the debounce
(`storecommit.go:127-129`, `248-289`). A save through the server can also call `Immediate` for a
named commit.

## Projects, names, rename and removal

- A project is a direct subfolder of the store that holds `project.json` (`tickets/store.go:58-104`).
  A missing store means no projects.
- Its name is `name` from `project.json`, else the folder name (`tickets/store.go:173-180`).
- Add writes `<store>/<name>/project.json`, so gx-made projects have folder = name. Names match
  `^[A-Za-z0-9_][A-Za-z0-9._-]*$` (`server/projects/projectadd.go:22-24`, `89-103`).
- Web list: `GET /v1/projects` → `Index.ListProjects`, sorted by name (`server/index/reads.go:29`,
  `45-81`).
- `scratch` is built in and reserved. The server creates it on each start, with `vcs: none` and its
  workspace beside the store (`server/projects/scratch.go:14-16`, `61-78`, `projectadd.go:55-57`).
  It cannot be removed (`projectedit.go:38-40`).
- A built-in `gx` outbox project is made only in contributor mode (`server/projects/outbox.go`).
- Rename: there is no rename verb, and `name` is read-only in settings
  (`config/registry/entries_project.go:14-15`, `cmd/project/project.go`). `set-path` changes the repo,
  not the folder or name (`server/projects/projectedit.go:55-92`).
- Removal deletes only `project.json`. The folder and tickets stay. Adding the same name again picks
  them up (`projectedit.go:31-53`).

For docs this means: `docs/<project>/` never moves by itself. A removed project leaves its
presentations on disk, so the page must decide whether to list a folder with no project. A hand edit
of `name` in `project.json` would leave the old docs folder behind.

## Serving an image from disk

Host-files route:

- `GET /v1/files/<absolute path>`, plus a token form for HTML files and their assets
  (`server/hostedfiles/hostedfiles.go:59-60`, `hostedfiles_raw.go:23-90`). Both are web-read routes.
  Every refusal is the same 404.
- Checks (`server/files/check.go:52-94`): symlinks resolved; a regular file; inside a project
  worktree, the ticket store, a configured root or a temp folder; not in a gx folder; no secret name
  in the path (`server/files/denylist.go`). Path form rejects `..`, `//` and encoded slashes
  (`server/files/pathform.go`).
- **The whole gx data dir is denied except the ticket store** (`check.go:126-143`,
  `server/files/gxdirs.go`). So `~/.local/share/gx/docs` is refused today.
- No size limit. `http.ServeContent` handles ranges (`hostedfiles_raw.go:93-106`).

Mock files:

- Mock HTML lives in the store, in `<project>/<map>/mocks/` (`tickets/mockmisses/mockmisses.go:118`).
  It is a normal hosted file, so the store being a root is what lets the file viewer show it.
- Mock review pictures have their own route. It takes an epic address, never a path, and serves PNG
  from `<epic>/mock-pictures/` (`server/mockreview/routes.go:39-57`, `72-108`). No size limit.

Pasted images:

- `server/imagestore` is the shared rule: PNG, JPEG, GIF or WebP by content, at most 20 MB
  (`imagestore.go:23-71`). No SVG. gx picks the file name (`imagestore.go:73-108`).
- Reads match an id against names gx wrote, so no request text becomes a path
  (`imagestore.go:110-127`). Served with `nosniff` and an immutable cache (`imagestore.go:160-178`).
- A map epic's images are stored in the ticket store (`<epic>/images/`) and served by address
  (`server/designs/draftroutes.go:231-269`).

For presentations, the map-images route is the closest model: a route that takes
project, presentation and image, finds the folder itself and reuses `imagestore`. That is cleaner
than opening the data dir in the file checker. Note that `Find` and `Serve` only know files named by
`Save`. A free file name from the Agent would need its own name check, so it is simpler if gx saves
the images.

## Size and cleanup

- The commit loop stages everything with `git add -A`. There is no file size limit, no filter and no
  `.gitignore` (`storecommit.go:21-30`, `292-314`).
- There is no cleanup of the store. Archiving moves epics to `.archive` inside the store, so they stay
  tracked. Deleted files stay in git history.
- gx runs no `git gc` of its own. Git's own auto maintenance runs after commits; the test env turns it
  off for this reason (`testutil/serverenv/serverenv.go:35-38`).
- The only image limits are at upload: 20 MB per image (`imagestore.go:23-24`), and a total cap on the
  draft history images (`server/drafthistory/store.go:43-45`). Neither covers the store.
- Measured on one in-use store: about 99 MiB packed and 119 MiB loose objects.
- So: check each image at save (type and size, with `imagestore.Check`). A smaller limit than 20 MB
  may be worth it for slides. History grows with every replaced image.

## What this means for the design

Recommended:

- Path: its own key (for example `docs-store.path`), default `<data dir>/docs`, built like
  `ticketStoreConfigWith`. Deriving it as a sibling of `ticket-store.path`, as `ScratchWorkspace`
  does, is less code, but a moved store would put `docs` in an unrelated folder.
- Commits: a second `storecommit.StartWith`. A save route calls `Immediate` with a clear message.
- Push: its own `push-remote` setting. The Person can set a URL in Settings, with no terminal. Keep
  the no-pull rule, or decide conflicts before a document editor adds a second writer.
- Reads: read from disk per request. No watch, index or event for the first version.
- Folder key: the project's store folder name.

Open points for later tickets:

- **Codex write access.** A Codex chat may write its cwd, git dirs, the project's ticket folder, lock,
  cache and follow-up dirs (`server/sessions/sessions.go:505-517`,
  `server/projects/codexroots.go:16-58`, `harness/codex.go:396-425`). The docs folder is not in the
  list. Either a gx command saves through the server, or the launch adds the docs folder. This is for
  ticket 06.
- Tests: `testutil/serverenv` isolates the ticket store and says it is the one repo product code
  creates in a server test (`serverenv.go:35-38`). A docs repo needs the same isolation: a new path
  field that `Isolate` and `envguard` cover, so no test writes the real docs folder.

## Probe commands

The findings come from reading code. One number was measured, read-only:

```sh
STORE="$HOME/.local/share/gx/tickets"   # the ticket store
git -C "$STORE" count-objects -vH
```
