# Where the server stores diff comments

Ticket: `gx:human-review-comment-and-copy/01` (tests Assumption A2). Checked on 2026-12-15 against the
`human-review-comment-and-copy-design` worktree (`f2e692fc7`). Source only: no live server was touched and
no command changed gx state. Tags: **[gx]** gx source or ADR in the worktree. Paths are repo-relative.

## Answer in short

- **Store the comments in one JSON file per project in the state dir**, behind a new leaf package
  (for example `server/diffcomments`). Pattern: `workspaces.json` and `stats-pins.json` (one mutex, load at
  open, atomic rewrite, publish an event on every change). This is the pattern gx already uses for a small,
  person-written, server-owned list.
- The store key is `(project, target key)`. The decided target key is **not unique across projects**
  for worktree ids (a Design id is only the epic name), so the project must be part of the key.
- Do **not** use `spend.db`/SQLite for this. ADR 0056 calls spend.db "a rebuildable cache"; comments are
  not rebuildable. SQLite is the right move only if comments later need cross-target queries.
- **Keys are stable enough only if the server re-keys them.** An epic address changes at archive/unarchive
  when the name is taken (`name-2`), and a name can be reused by a new epic. gx already re-keys Sessions in
  `Archive.write` and `restore`; comments need the same call. Worktree ids die with the worktree and
  leave harmless orphans.
- **A recorded commit SHA is not stable.** Ticket commits are cherry-picked (new SHAs) and an epic merge
  squashes (ADR 0055). Store the commit's ticket address (from the `Ralph-Loop-Ticket` trailer) beside the
  SHA, because the squash keeps every trailer line.
- **Live updates: SSE.** Publish a `diff-comments-changed` event with the target key as its address. The
  Diff page needs a new `conn.onEvent` hook; it has none today. No polling.

## How the server persists data today

All of this is **[gx]**. Everything server-owned lives in one state dir (`cfg.StateDir`, `server/server.go:279`),
guarded by a state-dir lock (`server/server.go:287`), so there is one writer process.

| Pattern | Examples | Fit for comments |
| --- | --- | --- |
| One JSON file, mutex, atomic rewrite, event on change | `workspaces.json` (`server/workspaces/store.go:421-452`), `stats-pins.json` (`server/stats/pins.go:19-70`), `epic-seen.json` (`server/epics/seen.go:14-49`) | Best fit. Same shape as a comment list. |
| One JSON file per key | `judges/<QueryEscape(key)>.json` (`server/judges/records.go:297-299`), design drafts `<id>/draft.json` (`server/designs/drafts/store.go:67-74`) | Works. Typed refs are unbounded text, so file names need a hash. |
| Append-only JSONL beside the data | `pr-activity.jsonl` (`server/prflow/activity.go:58-120`), per-ticket `<NN-slug>.jsonl` (ADR 0026 amendment) | Cheap writes. Edit, delete and resolve need tombstones and a fold on read. |
| SQLite | `spend.db` (`spendstore/store.go:99-123`, ADR 0056) | Built for 2.4 million records. ADR 0056 says the data is a rebuildable cache, so it uses `synchronous=NORMAL`. |
| Git-backed ticket store, markdown is truth | ADR 0026, ADR 0030 | Only epic-keyed data has a folder there. Worktree ids and typed refs have none. |

Details that matter for the choice:

- `workspaces.Store.save` writes `workspaces.json.tmp` then renames (`server/workspaces/store.go:442-452`).
  `fsutil.WriteFilePrivateAtomic` (`fsutil/fsutil.go:72-90`) does the same with a unique temp file and 0600 mode.
- `Store.write` restores the previous state when a save fails and publishes only when the state changed
  (`server/workspaces/store.go:421-439`). That is the contract a comment store needs.
- Server-owned state stays out of the ticket store (ADR 0026, "Queue state, locks and `gx.log` are
  server-owned and live in the per-OS state dir, never in the store"). Person-written ticket content is in
  the git-backed store. Comments are person-written but keyed by things the store has no folder for.
- Durability caveat: the state dir is not git-backed. The ticket store is (ADR 0026: "History is
  protected"). Nothing in the source I read backs up the state dir. Not confirmed (see the last section).

## The Diff routes and where comment routes sit

- `server/diff/diff.go:1-4` declares the package read-only: "Nothing here writes". Comment writes belong
  in a new package, not here.
- The five routes are `GET /v1/diff/{files,patch,commits,blob,worktree}` (`server/diff/diff.go:53-59`), all
  `Web: wire.WebRead`. Every one needs `?project=`; `repoDir` answers 400 without it (`diff.go:62-76`).
- `files`, `patch` and `commits` take typed refs `first`/`second` (`diff.go:185-283`). `worktree` takes
  `target=<kind>:<id>` and splits on the first colon only (`server/diff/worktree.go:33-62`).
- `assembleRoutes` gathers each package's `Routes()` (`server/routes.go:62-124`; `diff.Routes` is at
  line 94). A new package is added there, and its store is opened in `server/server.go` next to
  `stats.OpenPins(cfg.StateDir)` (line 340).
- Checklist from `.ai/index.md` "Adding a server route", checked against the code:
  - Routes with `Handler != nil` are listed by `RoutePatterns` and need a CLI verb in `routeVerbs`
    (`server/server.go:719-729`, `cmd/server_parity_test.go:235-259`).
  - A write with only `WebHandler` and `Web: wire.WebWrite` has no socket handler and needs no verb.
    Precedent: `POST /v1/stats/pins` (`server/stats/routes.go:16`). `GET /v1/stats/pins` does have a verb
    (`cmd/server_parity_test.go:215`).
  - Every route pattern must be added to the allowlist in `TestWeb_EverythingElseIs404`
    (`server/web/web_test.go:258`).
  - `WebWrite` is the right mode for POST/PUT/DELETE (`server/wire/route.go:8-35`). Web is the primary
    surface (AGENTS "Web UI is primary"), so web-only writes fit. A `GET` list route would need the verb.
- Wire types go in `server/wire/diffwire` (generated to TypeScript by tygo; see `.ai/index.md`).

## Storage options

| Option | For | Against |
| --- | --- | --- |
| **A. One JSON file per project** (`diff-comments/<project>.json`, map from target key to list) | Same pattern as `workspaces.json`. One lock. Re-keying is a map rename in one atomic write. Listing "targets that have comments" is a map read. Hand-readable. | Whole file rewritten on each save. Comments are never pruned, so the file only grows (hundreds of comments per project is tens of KB; fine). |
| **B. One file per target** (`diff-comments/<project>/<hash>.json`) | Small rewrites. Isolated failures. | Typed refs need a hash for the file name, the key must also live inside the file. Re-key is write-new plus delete-old, not atomic. Listing needs a directory scan. |
| **C. Append-only JSONL per project** | Cheap, torn-write tolerant, proven by `pr-activity.jsonl`. | Edit, delete and resolve become events; every read folds the log; compaction is extra work. Only worth it if saves become frequent. |
| **D. SQLite (`comments.db` or a table in `spend.db`)** | Transactions, indexed lookups, cross-target queries. | `spend.db` is declared a rebuildable cache (ADR 0056), so it is the wrong home for person-written data. A second db adds a schema-upgrade path (the existing one is a hand-written `addCwdColumn`, `spendstore/store.go:125-141`) for a list that is read by one key. |
| **E. Ticket store beside the epic** (like `pr-activity.jsonl`) | Git-backed. Travels with the epic folder through archive for free. | Only epic keys have a folder. Worktree ids and typed refs need a second home, so there would be two stores and two code paths. Not "one store". |

## What the facts point to

**Option A**, with these rules:

- File: `<stateDir>/diff-comments/<project>.json` (or one `diff-comments.json`; per project bounds a rewrite).
  Struct: mutex, `path`, state, `events *broker.Broker`. Copy `workspaces.Store.write` (clone, apply, no-op
  check, save, publish, roll back on failure). Save with `fsutil.WriteFilePrivateAtomic`.
- Key inside the file: the decided target key as one string. Epic: `<project>:<epic>`. Worktree:
  `<kind>:<id>`. Typed refs: the two refs as typed, joined by a separator that cannot occur in a ref
  (for example a newline). Keep `project` as the outer key.
- Each comment keeps its own id, text, author-time, file path and line, and the **optional anchor**
  `{commit SHA, ticket address}`. The page must show a comment whose SHA is no longer in the commit list
  (see below), so the SHA is a hint, not a join key.
- Server-owned writes only (`WebHandler`), as `stats/pins` does. Never store in the browser.
- Re-key on `Archive.write`, `Archive.restore` and (if ticket moves can touch a live target) on move.
  `server/archive/archive.go:499` and `unarchive.go:112` already call `a.rekey(...)` for Sessions with
  `archivekey.New`; the comment store gets the same call. With option A this is one map rename.
- Why A over C: nothing in the question needs an event log, and A is the pattern a maintainer reads fastest.
  Revisit C if one person's saves become frequent enough to notice the rewrite. Revisit D only if a feature
  needs "all my open comments across projects".
- This is the correct approach, not the shortcut. The shortcut is to key on `project:epic` as the page
  shows it and ignore archive and name reuse. That leaks comments to the wrong epic (below).

## Target-key stability

Rule decided before this ticket: epic address when the page shows an epic, else the worktree id, else the
typed refs. Findings per kind:

### Epic address (`project:epic`)

- **Merge keeps it.** A merged epic stays in the store; merge stamps `merged_at`, `range_base`,
  `range_tip` (`tickets/epic.go:172-176`, `tickets/loader.go:328-329`). The diff link of a merged epic uses
  those stamped SHAs (`server/epics/epiccard.go:313-316`). The merge squashes the branch and keeps the old
  tip in `refs/gx/squashed/<epic>`, "never deleted" (ADR 0055).
- **Archive keeps the web address unless the name is taken.** Archive renames the folder into `.archive/`
  and re-keys Sessions to `project:.archive/<name>` (`server/archive/archive.go:474-499`,
  `tickets/archivekey/archivekey.go:10-25`). The web still addresses an archived epic as `project:<name>`
  (`server/epics/archived.go:77`, `ArchivedDetail` matches on the name at `:125`). `freeNameIn` picks the
  first free `-N` when `.archive/<name>` exists (`archive.go:412-431`), and the result returns it as
  `NewAddress` (`archive.go:288-299`). So **the address changes at archive on a clash**, and the same
  happens at unarchive, which never refuses for a clash (`unarchive.go:19-21,72,112`).
- **Names can be reused.** There is no epic id in the frontmatter (`tickets/loader.go:308-347`). After
  archive, a new epic may take the same name. `archived.go:139-143` already handles "an unfinished Retro of
  a reused name belongs to the live epic", and `useTicketTitles` reads the live epic first, then the
  archived one (`webui/src/diff/useDiffData.ts:18-33`). A key of `project:name` would show the old epic's
  comments on the new one. The page cannot address the archived twin while the live one exists; that gap is
  already in the product and a storage choice does not fix it.
- **Fix:** re-key at archive and unarchive (as above) so the live name is free after archive. Do not
  invent an epic id for this.

### Worktree id `chat:<id>`

- A session id is 3 random bytes in hex (6 characters), claimed by creating its directory
  (`server/sessions/sessions.go:294-311`). `RemoveSession` deletes the state dir (`sessions.go:748-768`), so
  an id can be drawn again (1 in about 16.7 million per new session; negligible, not zero).
- After removal, `Session(id)` fails and `GET /v1/diff/worktree` answers `no-worktree`
  (`server/diff/worktree.go:90-94`). Comments stay stored and unreachable: harmless orphans.
- A Queue agent chat has the id `queue-<project>~<epic>~<id>` (`server/queue/queueagents.go:22-28`) and
  resolves to the **ticket's** worktree (`worktree.go:95-96`). The same worktree then has two keys,
  `chat:queue-...` and `ticket:<address>`. **Canonicalise a Queue agent chat to `ticket:<address>`** in the
  store, as `targetLabel` already does for the label (`worktree.go:66-79`).
- Chat ids are global, not per project, and the `project` query param is required, so use `(project, id)`.

### Worktree id `design:<slug>`

- The id is the map epic's name (`webui/src/actions/entity.ts:63-67`), so it is **only unique within a
  project**: two projects can each have a Design `blog`. The decided `<kind>:<id>` key must carry the
  project. This is the one real gap in the decided key rule.
- The worktree path is derived from the epic and its branch (`server/designs/designs.go:78-95`). After the
  Design's cleanup there is no worktree, so the target answers `no-worktree`. Archive can rename the
  Design (`-N`, and its `-impl` pair together: `archive.go:259-272`), so it needs the same re-key.

### Worktree id `ticket:<address>`

- The address is the canonical `project:epic/NN` (ADR 0027) and stable. The diff target exists only
  while the ticket is `claimed` or `paused` (`ralphloop/worktree/labels.go:83-95`).
- When the ticket is done, the page offers the **epic** range with a `ticket=` narrowing instead
  (`webui/src/actions/entity.ts:68-72`). So a comment written while the ticket ran sits under
  `ticket:<addr>` and the same ticket's later view sits under the epic key. Not the same key. Mitigation:
  the anchor stores the ticket address, and the epic view can list comments whose anchor ticket matches.
- Ticket commits are cherry-picked onto the feature branch (`ralphloop/merge/merge.go:283`), so their
  SHAs change at land.

### Typed refs (`first`, `second`)

- Keyed as typed, so `main...feature` and the same two SHAs are different keys, and `main` moves.
  A comment keeps its text but may describe a different range later. SHAs are stable while the objects
  exist. The routes only treat a **stamped** epic SHA as "commits unavailable" (`server/diff/diff.go:93-120`);
  any other missing ref is a 400. The comment list must not depend on the diff resolving.

### The recorded commit (narrowed view)

- Per-commit SHAs go stale in three ways: cherry-pick at land (new SHAs), squash at epic merge
  (ADR 0055; one new commit), and a rebase of a stacked epic (ADR 0055). `refs/gx/squashed/<epic>` keeps
  the pre-squash tip, so the objects usually stay, but the **merged epic's commit list will not contain
  them**.
- The squash commit "keeps every `Ralph-Loop-Ticket` line" (ADR 0055) and `DiffCommit.Ticket` and
  `SquashedTickets` expose them (`server/diff/diff.go:275-278`). So the ticket address is a survivable
  anchor and the SHA is not.

## Live updates

- **SSE, not polling.** The web opens one `GET /v1/events` stream (`server/rootroutes.go:36,142-185`;
  `webui/src/connection.ts:220-256`). The broker keeps 256 recent events, in memory, "events are
  ephemeral and a restart starts over" (`server/broker/broker.go:10-16`), and an old `since` forces a
  re-snapshot (`ErrSeqGone`).
- `wire.Event` has an `address` field, and events carry no state (`server/wire/events.go:4-16`;
  `connection.ts:240-243`). So publish `diff-comments-changed` with `address = <target key>` and have the
  page refetch that one list.
- **Each event also refreshes the full snapshot for every open page** (`connection.ts:243`). Comment writes
  happen at human speed, so the cost is fine. Do not put comments in the snapshot.
- The Diff page does not listen to events today. `useDiffData` refetches only on window focus and an
  explicit refetch (`webui/src/diff/useDiffData.ts:97-126`). A comment hook follows
  `webui/src/ticket/detail.ts:116-134`: refetch on `RESYNC_EVENT`, on an event with the matching address,
  and when `conn.getState().streams` grows (a reconnect misses events). `useRefetchOnEvents`
  (`webui/src/refetch.ts:52-84`) refetches on every event, so use `conn.onEvent` directly and filter.
- Precedent for a named event with a state-file store: `EventWorkspacesChanged` (`server/wire/workspaces.go:8-9`)
  and `EventDesignDraftsChanged`, consumed by `webui/src/design/useDraftLifecycle.ts:62-65`.

## Not confirmed

- Whether the state dir is backed up. I found no code for it. The comments would be the first
  person-written data outside the git-backed ticket store, so this is a decision for the person.
- Whether a ticket `move` is refused for a claimed ticket (it matters only for `ticket:<addr>` keys). I
  did not read `ticketsmove.RefuseIfActive`.
- Whether a rebase or garbage collection can remove the original commits of an unmerged epic's pre-merge
  SHAs. ADR 0055 says gx keeps `refs/gx/squashed/<epic>`; I did not test a rebase of a stacked epic.
- Real comment volume. The sizes above are estimates; none was measured.
