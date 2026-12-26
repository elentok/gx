# Leftover kinds and what their removal touches

Research for `gx:cleanup-ui/03`, measured on 2026-12-26 at `b15bdf02e`. All probes were read only.
Code paths are relative to the repo root. Counts are for this one machine and move as work goes on.

## Short answers

- Chats are never removed by gx. The same is true for branches of kind research, prototype, attic,
  "other" and feature.
- gx removes by itself: iteration worktree and branch (ticket done), feature worktree (epic merged),
  Design worktree and branch (past the Branch step), temp test folders, old agent logs, old one-offs
  (moved, not deleted).
- Removing a chat deletes only its gx session folder.
- Archive stops an epic's sessions. It does not remove them, and it keeps the feature branch.
- `status_changed_at` is right for Idle chats. For Exited chats it can be newer than the last turn,
  never more than a day older, so it can only make the page keep a chat longer.
- The Cleanup page fails in `gx` on worktree records whose temp folder lost `.git`, and in
  `telegram-downloader` on one whose folder is gone.

## Every kind and its count

### Sessions and records

| Kind | Count on 2026-12-26 |
| --- | --- |
| Chats (not Design, not Queue agent) | 93: 52 Exited, 41 live |
| Chats quiet 7 days or more | 38 Exited, 17 Idle |
| Design sessions | 153: 134 Exited, 18 Idle, 1 Working |
| Design sessions quiet 7 days or more | 120 Exited, 3 Idle |
| Queue agent sessions | 1 (live). The row exists only while the run lives |
| Chat drafts (New chat) | 2 |
| Design drafts (New Design) | 1 |
| Finished epics not archived (Epics page cards) | 10 implementation, 5 one-off |
| Active Designs past the Branch step | 15 at `branch`, 0 at `done` |
| Active epics, archived epics (all projects) | 132, 663 |
| One-offs | 1428: 1105 done, 227 cancelled, 96 needs-you |
| Session state folders | 246, 1.42 GB, 30 with images |

The 93 chats split into 53 plain chats, 14 fix chats and 26 Triage chats. Plain: 40 Idle, 13 Exited.
Exit kinds over all 186 Exited sessions: 140 stopped, 45 crashed, 1 ended by itself.

### Local branches

Counted per repo, without the trunk. "Merged" means an ancestor of the trunk.

| Kind | `gx`: merged / not | Other repos together: merged / not |
| --- | --- | --- |
| Feature branch of an epic | 151 / 7 | 8 / 0 |
| Iteration branch (`ralph-loop/...`) | 0 / 37 | 0 / 0 |
| Design branch (`*-design`) | 7 / 42 | 1 / 1 |
| `research/*` | 4 / 252 | 0 / 11 |
| `prototype/*` | 0 / 50 | 1 / 11 |
| `ralph-loop/attic/*` | 0 / 6 | 0 / 0 |
| Anything else | 61 / 16 | 2 / 2 |

- `gx` has 634 local branches: 223 merged, 410 not merged, 1 trunk. 187 are checked out in a
  worktree (77 merged, 110 not).
- Of the 410 not merged in `gx`, 198 have their tip on an origin branch (last fetched state): 197
  at the same-name branch, 1 only under another name. 196 of the 198 are `research/*`.
- `git cherry main <branch>` adds 16 iteration branches whose every patch is in `main`. It adds no
  branch of any other kind. Squash merges were not re-checked here.
- Of 51 `*-design` branches in `gx` (the table's 49, plus 2 with no known epic that it counts under
  "Anything else"), 10 have every patch in the Slice branch (3) or in `main` (7). The other 41 miss
  patches by `git cherry`. The Slice branch was picked by name (`-impl-1`, `-impl`,
  the epic name), so this is close to, not the same as, the server's rule.

### Worktrees

`gx` has 199 entries in `git worktree list`: 1 bare and 198 worktrees.

| State | Count |
| --- | --- |
| Clean | 138 (3 in a temp folder) |
| Dirty | 23 (11 + 2 tracked changes, 10 untracked only) |
| Record whose temp folder has no `.git` | 37, all flagged `prunable` |
| Detached (included above) | 10: 6 clean, 2 dirty, 2 without `.git` |

- The 37 broken records: 31 research, 4 other, 2 detached. All folders still exist.
- Design branches hold 49 of the worktrees (22 active epics, 27 archived), all clean.
- Archived epics still hold 9 feature worktrees (8 dirty) and 1 iteration worktree.
- Active epics hold 2 dirty iteration worktrees.
- Other repos: 14 entries. One record in `telegram-downloader` has no folder.

### Other things found

| Kind | Count | Removed by gx |
| --- | --- | --- |
| `refs/gx/squashed/*` | 76 | Never (`ralphloop/merge/squash.go:14`) |
| `refs/gx/backups/*` | 4 | After 30 days, when the next backup is made (`server/merge/dirtyland.go:46,119-133`) |
| Stash refs | 4 repos | Never |
| gx temp folders (`go-build*`, `gxf*`, `gxs*`, `gx-brief-base-*`) | 9 | Yes, see below |
| Agent log folders (`state/gx/agents`) | 9 | After 30 days (`nativerunner/reattach.go:38`, `server/sessions/agentlogs/agentlogs.go`) |
| `gx brief` entries, `gx check` entries | 27658, 5038 | No pruning found (`rg -i 'prune\|retention\|sweep'` over `brief`, `check`, `cmd/brief`, `cmd/check`) |
| Conversation records | 1813 | Never. Stats needs them |

## What removes each kind today

| Kind | Removed by itself | Code, and what it refuses |
| --- | --- | --- |
| Chat | No | `RemoveSession` `server/sessions/sessions.go:748-771` refuses a live session. `RemoveTarget` `targets.go:12-21` stops it first with `yes`. The web write also refuses a Queue agent and a stale row (`sessionstate.go:105-118`) |
| Design session | No (only stopped) | Stopped when `design_step` is `done` (`server/designs/designs.go:253-275`) or by Archive. Removed like a chat |
| Queue agent session | The row goes with the run | `finishCleanup` `ralphloop/finish.go:620-647` |
| Chat and Design drafts | Empty Design drafts only | `SweepEmpty` `server/designs/drafts/store.go:566-595` skips drafts with text or a live lease. Chat draft delete: `server/chatdrafts/chatdrafts.go:372-391` |
| Merged epic | No | Archive by hand, `server/archive/archive.go:90`. Refuses unfinished tickets, a queued epic, an unfinished Retro, live sessions without `yes` (`:118-200`, `:319-400`). It does not refuse an epic that is not on trunk |
| Finished Design | No | Same route. A Design needs step `done` or merged work (`archive.go:342-364`) |
| One-off | Moved after 30 days | `server/queue/oneoffsweep.go:18-23` |
| Iteration worktree and branch | Yes, when the ticket finishes | `ralphloop/finish.go:620-647` (forced removal). Cancel removes the worktree and keeps the branch (`server/ticketops/cancel.go:136-145`). Epic merge removes leftover worktrees (`server/merge/epicmerge_root.go:275-283`) |
| Feature worktree | Yes, after the epic merges | `server/merge/worktree_removal.go:25-100`. Refuses a live session or run inside, a queued root, an unfinished ticket, a dirty tree. Keeps the branch |
| Feature branch | No | Cleanup page button only |
| Design worktree and branch | Yes, sometimes | `server/designs/designs.go:175-205`. Refuses: not past Branch, a live Design session, uncommitted edits, patches missing from the first Slice branch. Runs on session exit, Design open, step change and Archive. Delete of an uncharted Design forces it (`:778-785`) |
| Attic branch | No | Made by start over (`repair/startover.go:158-181,248-261`). The scan only lists them (`cleanupscan/scan.go:47-68`) |
| `research/*`, `prototype/*` | No | No gx code. The `gx-research` skill asks the researcher to remove the worktree, and the branch stays |
| New-chat worktree | Only when the Start fails | `server/chatdrafts/draftworktree/draftworktree.go:106-137` keeps it if dirty or ahead |
| Base-check worktree | Yes | `brief/basetree/sweep.go:37-95`, `schedules/dailyrun/dailyrun.go:133-138` |
| Temp test folders | Yes, at disk clean | `server/disk/tempsweep.go:19-60`: only its name pattern, untouched for 1 hour, not named by a running process |
| Detached worktree, broken record | No | The Cleanup page gives a detached row no button (`server/cleanup/cleanup.go:183-192`) |

The Cleanup page buttons and their server checks:

- Merged branch, with or without a worktree: `server/cleanup/write.go:146-187`. Refuses an unproven
  merge, a live session inside, and whatever git refuses (no `--force`).
- Unmerged worktree: `write.go:97-128`. Refuses a dirty tree and a live session. Keeps the branch.
- Archive: the Archive code above (`write.go:25-29`).
- "Proven merged" is ancestry, then per-commit or squash patch-id against the epic branch and the
  trunk (`cleanupscan/merged.go:30-70`).
- One lock serializes the writes, and each one scans its row again (`write.go:79-95`).

## Removing a chat

**Deleted:** the session state folder (`sessions.go:759`): meta, holder files, last screen, images,
saved next prompt. Also its star (`server/harnessaccess.go:82-90`). Its workspace membership is
already dropped when it exits (`server/server.go:626-631`, `harnessaccess.go:74-80`).

**Stays:**

- The harness transcript. gx never touches it.
- Spend data. It lives in `spend.db`, keyed by conversation id. Names in Stats come from
  conversation records, tickets and transcripts (`server/stats/spend_names.go:200-222`). So Stats
  should keep its rows and names. This is from reading code, not from removing a chat.
- The start folder and the linked worktree, with any uncommitted files.
- New chat and New Design drafts.
- Diff comments keyed by the chat id (`server/diffcomments/diffcomments.go:64`). Nothing removes
  them, so they are orphaned.

**Still pointing at it:** those comments, and any open page or link with the chat id. Design cards
read "ended" and "asked" times from the session list (`server/epics/mappicker.go:45-90`), so removing
Design sessions drops those times. Removal does not run the Design cleanup: only the move to Exited
does (`sessions.go:805-822`).

**Images:** they are inside the session folder. A transcript that names an image path will point at
nothing.

**Can a chat's linked worktree hold uncommitted work?** Yes. A link may be any checkout of the
project, the start folder included (`server/sessions/linkwt/linkwt.go:62-71`). Nothing checks it at
removal. Today 3 chats have a link, and all 3 linked folders are gone. 93 sessions (chats and Design
sessions) have a start folder that no longer exists.

**Gap:** the live-session checks look only at the start folder, not at `linked_worktree`
(`server/cleanup/write.go:130-143`, `server/merge/worktree_removal.go:102-113`). A live chat linked
to a worktree does not protect it.

## Which field gives "quiet since"

`status_changed_at`, or `created_at` when it is empty (`server/sessions/sessiontypes.go:295-297`).

It moves when:

- The status changes in any part, Background and message included (`sessionwatch.go:195-203`).
- The session ends: stop, crash, or a dead holder found at server start (`sessionwatch.go:445-448`,
  `sessionresume.go:181-233`).
- It is resumed or handed over (`sessionresume.go:129`, `sessionhandoff.go:155`).

A server restart with the agent still alive does not move it while the status stays the same. A dead
agent becomes Exited crashed with the restart time, or is resumed, which also resets it.

Checked against the last user or assistant turn of each Claude transcript:

| Sessions with a transcript | Compared | Field newer by over 1 day | 7-day answer differs |
| --- | --- | --- | --- |
| Idle chats | 40 | 0 | 0 |
| Idle Design sessions | 18 | 0 | 0 |
| Exited chats | 22 | 5 | 2 |
| Exited Design sessions | 68 | 32 | 4 |

- Every difference goes one way: the field says recent, the last turn is old. No case was older than
  the turn by over a day.
- 97 sessions had no transcript found (78 Claude changed over 30 days ago, 3 newer; 16 Codex, which
  this probe cannot find). Why the old ones are gone was not checked.
- The transcript file's mtime is not a good source: on 55 of 58 Idle sessions it is over a day newer
  than the status.

## What Archive already removes

`server/archive/archive.go:440-535`, per epic of the row (a Design and its Slices):

- Stops its own, fix and Design sessions. It removes none of them. It re-keys them to the archive
  address, so they stay as Exited rows in the store.
- Clears the hold and the star.
- Design rows with Slices whose work is on trunk: runs the Design cleanup, so the Design worktree
  and branch go if that rule allows (`:185-189`).
- Moves the folder to `.archive` and stamps it.

It does not remove the feature worktree (the merge does), the feature branch, iteration branches or
iteration worktrees.

So the page does not list things twice if it drops an epic's Design worktree and branch from the
list while an archive of the same epic is offered. The epic's sessions remain as separate items
after the archive.

## Order of removal

1. **Chat or session first.** A live one inside a worktree blocks the worktree removal. An Exited
   one does not block, but it cannot be resumed once its folder is gone (`sessionresume.go:96`).
2. **Then Archive the epic**, before deleting its feature branch. Without a `merged_at` stamp the
   scan needs the branch to see that the epic landed (`cleanupscan/scan.go:227-267`).
3. **Then the worktree, then the branch.** Git refuses to delete a checked-out branch.
4. **Branches:** iteration before the feature branch (it is a merge baseline, `merged.go:39-43`), and
   Design before the first Slice branch (the Design cleanup compares to it, `designs.go:197`).

Each write must check again, because an earlier one can change what a later item looks like.

## Code the page could use again

The bulk bar is in `webui/src/page/shell/`, not `webui/src/shell/` (which holds its tests).

- `webui/src/select/selectModel.ts`: `toggle` `:121`, `selectAll` `:129`, `prune` `:136`,
  `toggleGroup` `:158`, `fitOf` `:178`, `visibleActions` `:199`. `enter` `:117` starts with nothing
  ticked, so "safe items start ticked" needs a new start state.
- `webui/src/page/shell/SidebarSelect.tsx`: `useSelectApi` `:82` (generic over rows), `SelectBox`
  `:280`, `SelectBar` `:394`.
- `webui/src/page/shell/SidebarBulkActions.tsx`: `:57`. Per-row refusal toasts, one confirm per run
  (`:139`), and a dry run before the confirm (`archive`, `:164`). Its actions are a fixed set for
  epics, sessions and drafts.
- `webui/src/select/bulkWrites.ts`: `bulkArchive` `:43`, `bulkStop` `:80`, `bulkRemoveDrafts` `:93`,
  `bulkRemove` `:120`.
- `webui/src/select/pageKeys.ts:24` `usePageKeys`, used by the Epics and Archive pages.
- `webui/src/archive/ArchivePage.tsx` and `webui/src/epics/EpicsPage.tsx` show a page (not the
  sidebar) using these.

Batch write routes:

- `POST /v1/sessions/stop` and `/remove`: many targets, one result each
  (`server/sessions/routes.go:52-53`, `targets.go:27-70`).
- `POST /v1/epics/archive`: many targets, `dry_run` and `yes` (`server/archive/routes.go:14`).
- `POST /v1/workspaces/...`: many targets (`server/workspaces/routes.go`).
- `POST /v1/sessions/remove-exited` has no web access (`server/sessions/routes.go:54`), and it
  removes all Exited sessions, Design sessions included.
- Branch, worktree and draft writes take one item (`server/cleanup/cleanup.go:77-81`,
  `server/designs/routes.go:64`, `server/chatdrafts/chatdrafts.go:429`).

## The page that fails to load

`gx server cleanup --project <p>` on 2026-12-26:

- `gx`: 500, `git status` exits 128, "not a git repository" (a record whose folder lost `.git`).
- `telegram-downloader`: 500, `chdir`: no such file or directory (folder gone).
- `scratch`: 500, project has no repo. An all-projects list must handle this.
- `gx cleanup scan` in the `gx` repo fails the same way, so `/gx-cleanup` cannot scan it either.

Where: `worktreeDirty` (`cleanupscan/worktrees.go:260-269`), called by `classifyBranch` and
`classifyDetached`. The porcelain parser ignores git's `prunable` line (`git/worktree.go:35-72`).
`git worktree remove` refuses a folder without `.git`; `brief/basetree/sweep.go:66-83` shows a
targeted way, without `git worktree prune`.

The other projects load. Their rows: 17 for the agent, 9 merged branches to delete, 1 merged
worktree to remove, 3 unmerged worktrees to remove, 0 archives.

The page picks its project from the epic list (`webui/src/cleanup/CleanupPage.tsx:218-219`) and the
read route takes one project (`server/cleanup/cleanup.go:118`). Both need to change for one list.

## Probe commands

`$SCRATCH` is any empty folder. Save the three scripts below into `$SCRATCH/probes`.

```bash
SCRATCH=/path/to/scratch
gx agents list --json > $SCRATCH/agents.json
gx project list --json > $SCRATCH/projects.json
gx server one-offs --json --limit 100000 > $SCRATCH/oneoffs.json
gx server epics --json > $SCRATCH/epics.json
cd $SCRATCH/probes
python3 -I leftovers.py $SCRATCH/agents.json $SCRATCH/projects.json
python3 -I quiet.py $SCRATCH/agents.json
python3 -I extra.py $SCRATCH/projects.json $SCRATCH/epics.json $SCRATCH/oneoffs.json $SCRATCH/agents.json
for p in $(jq -r '.[].name' $SCRATCH/projects.json); do
  echo "== $p"
  if gx server cleanup --project "$p" --json > $SCRATCH/cl.json 2> $SCRATCH/cl.err; then
    jq -r '"epics " + (.epics|length|tostring), ([.epics[].action|if .==null or .=="" then "no-action" else . end]|group_by(.)|map("  epic action " + .[0] + ": " + (length|tostring))[]), "worktree rows " + (.worktrees|length|tostring), ([.worktrees[].action|if .==null or .=="" then "no-action" else . end]|group_by(.)|map("  row action " + .[0] + ": " + (length|tostring))[]), "attic_refs " + (.attic_refs|length|tostring)' $SCRATCH/cl.json
  else
    sed -E 's#/[^ :"'"'"']+#<path>#g' $SCRATCH/cl.err | head -c 300; echo
  fi
done
gx server epics --all-finished --json | jq -r '.epics | map(select(.section=="finished")) | group_by([.card_kind,.state]) | map("finished " + (.[0].card_kind//"-") + " " + (.[0].state//"-") + ": " + (length|tostring))[]'
# from a gx worktree
gx cleanup scan --json > $SCRATCH/scan.json 2> $SCRATCH/scan.err
```

In `leftovers.py`, the bucket named `within 1h..1d` means "not more than 1 day after or before", and
its transcript comparison uses mtime, which the findings above reject in favour of `quiet.py`.

`leftovers.py`:

```python
"""Count gx leftovers on this machine. Read only: counts and kinds, no names or text.

usage: python3 -I leftovers.py <agents.json> <projects.json>
"""
import collections
import datetime as dt
import glob
import json
import os
import re
import subprocess
import sys

HOME = os.path.expanduser("~")
DATA = os.path.join(HOME, ".local/share/gx")
STATE = os.path.join(HOME, ".local/state/gx")
STORE = os.path.join(DATA, "tickets")
NOW = dt.datetime.now(dt.timezone.utc)
ENV = dict(os.environ, GIT_OPTIONAL_LOCKS="0")


def git(repo, *args):
    p = subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True, env=ENV)
    return p.returncode, p.stdout


def when(s):
    return dt.datetime.fromisoformat(re.sub(r"(\.\d{6})\d+", r"\1", s).replace("Z", "+00:00"))


def show(title, counter):
    print(f"## {title}")
    for k, v in sorted(counter.items(), key=lambda kv: str(kv[0])):
        print(f"  {k}: {v}")


# --- chats ---
agents = json.load(open(sys.argv[1]))
c = collections.Counter()
drift = collections.Counter()
dirs = {}
for a in agents:
    state = a["status"]["state"]
    kind = ("queue-agent" if a["id"].startswith("queue-") else
            "design" if a.get("design") else
            "flow:" + a["flow"] if a.get("flow") else
            "fix" if a.get("fix_of") else
            "ticket" if a.get("ticket") else "plain")
    quiet = (NOW - when(a["status_changed_at"])).days >= 7
    c["total"] += 1
    c[f"state {state}"] += 1
    c[f"kind {kind} {state}"] += 1
    if quiet:
        c[f"quiet>=7d {state}"] += 1
        c[f"quiet>=7d kind {kind} {state}"] += 1
    if a.get("unread"):
        c[f"unread set {state}"] += 1
    if a.get("linked_worktree"):
        c[f"has linked_worktree {state}"] += 1
    if a.get("own_worktree"):
        c[f"has own_worktree {state}"] += 1

    metapath = os.path.join(DATA, "sessions", a["id"], "meta.json")
    if not os.path.exists(metapath):
        continue
    m = json.load(open(metapath))
    if m.get("made_worktree"):
        c[f"meta made_worktree kind {kind}"] += 1
    if state == "exited":
        c[f"exit={m.get('exit')} stopped={bool(m.get('stopped'))}"] += 1
    if m.get("linked_worktree"):
        c["meta linked_worktree"] += 1
    dirs[a["id"]] = (m.get("linked_worktree"), m.get("dir"), state, quiet, kind,
                     bool(m.get("made_worktree")))
    conv = m.get("conversation_id")
    if conv and m.get("harness") == "claude":
        hits = glob.glob(os.path.join(HOME, ".claude*/projects/*", conv + ".jsonl"))
        if not hits:
            drift[f"{state}: transcript missing"] += 1
            continue
        last = dt.datetime.fromtimestamp(max(os.path.getmtime(h) for h in hits), dt.timezone.utc)
        gap = (when(a["status_changed_at"]) - last).total_seconds()
        bucket = ("status after transcript >7d" if gap > 7 * 86400 else
                  "status after transcript 1d..7d" if gap > 86400 else
                  "status after transcript 1h..1d" if gap > 3600 else
                  "transcript after status >1d" if gap < -86400 else
                  "within 1h..1d")
        drift[f"{state}: {bucket}"] += 1
        if quiet != ((NOW - last).days >= 7):
            drift[f"{state}: 7-day answer differs (status says quiet={quiet})"] += 1
show("chats", c)
show("status_changed_at against transcript mtime", drift)

# --- session folders ---
s = collections.Counter()
for d in glob.glob(os.path.join(DATA, "sessions", "*")):
    s["folders"] += 1
    s["with meta.json"] += os.path.exists(os.path.join(d, "meta.json"))
    s["with images dir"] += os.path.isdir(os.path.join(d, "images"))
    for root, _, files in os.walk(d):
        for f in files:
            try:
                s["bytes"] += os.lstat(os.path.join(root, f)).st_size
            except OSError:
                pass
show("session folders", s)

# --- chat folders (start folder and linked worktree) ---
w = collections.Counter()
for sid, (linked, start, state, quiet, kind, made) in dirs.items():
    for label, path in (("linked", linked), ("start", start)):
        if not path:
            continue
        if not os.path.isdir(path):
            w[f"{label} folder missing"] += 1
            continue
        code, out = git(path, "status", "--porcelain")
        if code != 0:
            w[f"{label} not a git checkout"] += 1
            continue
        code, top = git(path, "rev-parse", "--git-dir")
        shape = "linked worktree" if "/worktrees/" in top else "main checkout"
        dirty = "dirty" if out.strip() else "clean"
        w[f"{label} {shape} {dirty}"] += 1
        if made and label == "start":
            w[f"chat-made start folder {dirty} kind={kind} state={state} quiet={quiet}"] += 1
show("chat folders", w)

# --- drafts and other state ---
o = collections.Counter()
for name in ("chat-drafts", "design-drafts"):
    for d in glob.glob(os.path.join(STATE, name, "*")):
        if re.fullmatch(r"[0-9a-f]{16}", os.path.basename(d)):
            o[name] += 1
o["conversation records"] = len(glob.glob(os.path.join(DATA, "conversations", "*.json")))
show("drafts and records", o)

# --- ticket store: epics and Designs ---
epics = {}
e = collections.Counter()
for p in sorted(os.listdir(STORE)):
    pdir = os.path.join(STORE, p)
    if not os.path.isdir(pdir):
        continue
    for archived, base in ((False, pdir), (True, os.path.join(pdir, ".archive"))):
        if not os.path.isdir(base):
            continue
        for name in os.listdir(base):
            tm = os.path.join(base, name, "ticket.md")
            if name.startswith(".") or not os.path.isdir(os.path.join(base, name)):
                continue
            front = {}
            if os.path.exists(tm):
                parts = open(tm, errors="replace").read().split("---")
                if len(parts) > 2:
                    for line in parts[1].splitlines():
                        m = re.match(r"^([a-z_]+):\s*(.*)$", line)
                        if m:
                            front[m.group(1)] = m.group(2).strip().strip("\"'")
            epics.setdefault(p, {})[name] = (archived, front)
            e["archived epics" if archived else "active epics"] += 1
            if front.get("design_step"):
                e[f"Design archived={archived} design_step={front['design_step']}"] += 1
show("ticket store", e)


# --- git ---
def trunk_of(repo):
    code, out = git(repo, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
    if code == 0:
        return out.strip().split("/", 1)[1]
    for b in ("main", "master"):
        if git(repo, "rev-parse", "--verify", "-q", "refs/heads/" + b)[0] == 0:
            return b
    return ""


def worktrees(repo):
    out = git(repo, "worktree", "list", "--porcelain")[1]
    for block in out.split("\n\n"):
        wt = {}
        for line in block.splitlines():
            k, _, v = line.partition(" ")
            wt[k] = v or True
        if wt:
            yield wt


def is_temp(path):
    return path.startswith(("/tmp/", "/private/tmp/", "/var/folders/", "/private/var/folders/"))


seen = set()
for proj in json.load(open(sys.argv[2])):
    repo, name = proj["repo"], proj["name"]
    if not repo or not os.path.isdir(repo):
        print(f"## repo {name}: no repo folder")
        continue
    code, common = git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
    if code != 0:
        print(f"## repo {name}: not a git repo")
        continue
    common = os.path.realpath(common.strip())
    if common in seen:
        print(f"## repo {name}: same repo as an earlier project")
        continue
    seen.add(common)
    trunk = trunk_of(repo)
    active = {n: f for n, (a, f) in epics.get(name, {}).items() if not a}
    archived = {n: f for n, (a, f) in epics.get(name, {}).items() if a}

    def epic_state(n):
        if n in active:
            return "active epic"
        if n in archived:
            return "archived epic"
        return None

    def branch_names(table):
        return {f.get("branch_name") or n: n for n, f in table.items()}

    active_b, archived_b = branch_names(active), branch_names(archived)

    def category(b):
        if b == trunk:
            return "trunk"
        if b.startswith("ralph-loop/attic/"):
            return "attic"
        m = re.match(r"^ralph-loop/(.+)-item-(.+)$", b) or re.match(r"^ralph-loop/([^/]+)/iter-(.+)$", b)
        if m:
            return f"iteration of {epic_state(m.group(1)) or 'unknown epic'}"
        if b.startswith("ralph-loop/"):
            return "ralph-loop other"
        if b.startswith("research/"):
            return "research"
        if b.startswith("prototype/"):
            return "prototype"
        for table, label in ((active_b, "active"), (archived_b, "archived")):
            if b.endswith("-design") and b[: -len("-design")] in table:
                return f"design branch of {label} epic"
        for table, label in ((active_b, "active"), (archived_b, "archived")):
            if b in table:
                return f"feature branch of {label} epic"
        if b.endswith("-design"):
            return "design branch of no known epic"
        return "other"

    wts = list(worktrees(repo))
    wc = collections.Counter()
    checked_out = {}
    for wt in wts:
        wc["entries"] += 1
        if "bare" in wt:
            wc["bare entry"] += 1
            continue
        path = wt["worktree"]
        branch = wt.get("branch", "")
        branch = branch[len("refs/heads/"):] if branch else ""
        if branch:
            checked_out[branch] = path
        where = "temp" if is_temp(path) else "repo"
        what = category(branch) if branch else "detached"
        if not os.path.isdir(path):
            health = "folder missing"
        elif not os.path.exists(os.path.join(path, ".git")):
            health = "folder without .git"
        else:
            code, out = git(path, "status", "--porcelain")
            if code != 0:
                health = "status fails"
            else:
                lines = out.splitlines()
                if not lines:
                    health = "clean"
                elif all(x.startswith("??") for x in lines):
                    health = "dirty (untracked only)"
                else:
                    health = "dirty (tracked changes)"
        wc[f"health {health} ({where})"] += 1
        wc[f"kind {what}: {health}"] += 1
        for flag in ("locked", "prunable"):
            if flag in wt:
                wc[f"git flag {flag}"] += 1
        if not branch:
            wc["detached"] += 1
    show(f"worktrees {name}", wc)

    refs = {}
    for ns, key in (("refs/heads", "local"), ("refs/remotes/origin", "origin")):
        out = git(repo, "for-each-ref", "--format=%(refname) %(objectname)", ns)[1]
        for line in out.splitlines():
            ref, sha = line.split()
            refs.setdefault(key, {})[ref[len(ns) + 1:]] = sha
    local, origin = refs.get("local", {}), refs.get("origin", {})
    merged = set(git(repo, "for-each-ref", "--merged", trunk, "--format=%(refname:short)", "refs/heads")[1].split()) if trunk else set()
    on_origin = set(git(repo, "rev-list", "--remotes=origin")[1].split())
    bc = collections.Counter()
    for b, sha in local.items():
        cat = category(b)
        bc["local branches"] += 1
        if cat == "trunk":
            continue
        inm = "merged by ancestry" if b in merged else "not in trunk"
        bc[f"{cat} | {inm}"] += 1
        bc[f"ALL {inm}"] += 1
        if b in checked_out:
            bc[f"ALL {inm}, checked out in a worktree"] += 1
        if b not in merged:
            if sha in on_origin:
                bc[f"{cat} | not in trunk, tip on origin"] += 1
                bc["ALL not in trunk, tip on origin"] += 1
                if origin.get(b) == sha:
                    bc["ALL not in trunk, same-name origin branch at same tip"] += 1
                elif b in origin:
                    bc["ALL not in trunk, tip on origin, same-name origin differs"] += 1
                else:
                    bc["ALL not in trunk, tip on origin only under another name"] += 1
            else:
                bc[f"{cat} | not in trunk, only local"] += 1
    bc["origin remote-tracking branches"] = len(origin)
    other_ns = collections.Counter()
    for ref in git(repo, "for-each-ref", "--format=%(refname)", "refs/gx", "refs/stash")[1].split():
        other_ns["/".join(ref.split("/")[:3])] += 1
    for k, v in other_ns.items():
        bc[f"ref {k}"] = v
    show(f"branches {name} (trunk {trunk})", bc)

# --- temp leftovers on disk ---
t = collections.Counter()
for base in {os.path.realpath(os.environ.get("TMPDIR", "/tmp")), "/private/tmp"}:
    for d in os.listdir(base):
        m = re.match(r"^(gx-epic-|go-build|gxf|gxs)[0-9]+$", d) or re.match(r"^(gx-brief-base-)", d)
        if m:
            t[m.group(1)] += 1
show("temp dirs", t)
```

`quiet.py`:

```python
"""Compare status_changed_at with the last user or assistant entry of each Claude
transcript. Read only: prints counts and day numbers, no text.

usage: python3 -I quiet.py <agents.json>
"""
import collections
import datetime as dt
import glob
import json
import os
import re
import sys

HOME = os.path.expanduser("~")
NOW = dt.datetime.now(dt.timezone.utc)


def when(s):
    return dt.datetime.fromisoformat(re.sub(r"(\.\d{6})\d+", r"\1", s).replace("Z", "+00:00"))


c = collections.Counter()
status_days = collections.Counter()
missing_age = collections.Counter()
for a in json.load(open(sys.argv[1])):
    state = a["status"]["state"]
    group = "design" if a.get("design") else "chat"
    metapath = os.path.join(HOME, ".local/share/gx/sessions", a["id"], "meta.json")
    if a["id"].startswith("queue-") or not os.path.exists(metapath):
        continue
    m = json.load(open(metapath))
    changed = when(a["status_changed_at"])
    status_quiet = (NOW - changed).days >= 7
    if state != "exited":
        status_days[f"{group} {state}: status_changed_at date {changed.date()}"] += 1
    conv = m.get("conversation_id")
    hits = glob.glob(os.path.join(HOME, ".claude*/projects/*", f"{conv}.jsonl")) if conv else []
    if not hits:
        age = (NOW - changed).days
        missing_age[f"{m.get('harness')} {'over 30d' if age > 30 else 'up to 30d'}"] += 1
        continue
    last = None
    for h in hits:
        for line in open(h, errors="replace"):
            try:
                r = json.loads(line)
            except ValueError:
                continue
            if r.get("type") in ("user", "assistant") and r.get("timestamp"):
                t = when(r["timestamp"])
                last = t if last is None or t > last else last
    if last is None:
        c[f"{group} {state}: transcript has no turn"] += 1
        continue
    turn_quiet = (NOW - last).days >= 7
    c[f"{group} {state}: compared"] += 1
    c[f"{group} {state}: status quiet={status_quiet} turn quiet={turn_quiet}"] += 1
    gap = (changed - last).total_seconds()
    if gap > 86400:
        c[f"{group} {state}: status newer than last turn by >1d"] += 1
    elif gap < -86400:
        c[f"{group} {state}: last turn newer than status by >1d"] += 1
for title, counter in (("quiet since", c), ("live status dates", status_days), ("no transcript found", missing_age)):
    print(f"## {title}")
    for k, v in sorted(counter.items()):
        print(f"  {k}: {v}")
```

`extra.py`:

```python
"""Patch-id checks, one-off statuses, Epics page cards and other folders. Read only.

usage: python3 -I extra.py <projects.json> <epics.json> <oneoffs.json> <agents.json>
"""
import collections
import json
import os
import re
import subprocess
import sys

HOME = os.path.expanduser("~")
DATA = os.path.join(HOME, ".local/share/gx")
STATE = os.path.join(HOME, ".local/state/gx")
ENV = dict(os.environ, GIT_OPTIONAL_LOCKS="0")


def git(repo, *args):
    p = subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True, env=ENV)
    return p.returncode, p.stdout


def show(title, counter):
    print(f"## {title}")
    for k, v in sorted(counter.items(), key=lambda kv: str(kv[0])):
        print(f"  {k}: {v}")


repo = next(p["repo"] for p in json.load(open(sys.argv[1])) if p["name"] == "gx")
local = dict(l.split() for l in git(repo, "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/heads")[1].splitlines())
merged = set(git(repo, "for-each-ref", "--merged", "main", "--format=%(refname:short)", "refs/heads")[1].split())


def family(b):
    if b.startswith("ralph-loop/attic/"):
        return "attic"
    if b.startswith("ralph-loop/"):
        return "iteration"
    if b.startswith(("research/", "prototype/")):
        return b.split("/")[0]
    if b.endswith("-design"):
        return "design"
    return "feature or other"


# Every commit's patch already in main (cherry-picked), though not an ancestor.
c = collections.Counter()
for b in local:
    if b in merged:
        continue
    code, out = git(repo, "cherry", "main", b)
    lines = out.split("\n")[:-1]
    if code == 0 and lines and all(x.startswith("-") for x in lines):
        c[f"{family(b)}: every patch in main"] += 1
    else:
        c[f"{family(b)}: some patch not in main"] += 1
show("gx branches not merged by ancestry, git cherry against main", c)

# Design worktrees and branches: are the design patches in the first Slice's branch?
d = collections.Counter()
for b in local:
    if not b.endswith("-design"):
        continue
    base = b[: -len("-design")]
    impl = next((n for n in (base + "-impl-1", base + "-impl", base) if n in local), "main")
    code, out = git(repo, "cherry", impl, b)
    missing = [x for x in out.splitlines() if x.startswith("+")]
    target = "main" if impl == "main" else "a slice or epic branch"
    d[f"against {target}: {'all patches present' if not missing else 'patches missing'}"] += 1
show("gx design branches", d)

# Records with a temp path: what is left in the folder.
r = collections.Counter()
for block in git(repo, "worktree", "list", "--porcelain")[1].split("\n\n"):
    keys = [l.split(" ")[0] for l in block.splitlines()]
    if "prunable" not in keys:
        continue
    path = block.splitlines()[0].split(" ", 1)[1]
    temp = path.startswith(("/private/tmp/", "/tmp/", "/private/var/folders/", "/var/folders/"))
    r[f"prunable: temp={temp} folder_exists={os.path.isdir(path)} locked={'locked' in keys}"] += 1
show("gx prunable records", r)

epics = json.load(open(sys.argv[2]))["epics"]
e = collections.Counter(f"section={x.get('section')} kind={x.get('card_kind') or x.get('kind')} state={x.get('state')}" for x in epics)
show("Epics page cards", e)

ones = json.load(open(sys.argv[3]))["one_offs"]
o = collections.Counter(f"status={x.get('status')}" for x in ones)
o["total"] = len(ones)
show("one-offs", o)

agents = json.load(open(sys.argv[4]))
a = collections.Counter()
chats = [x for x in agents if not x.get("design") and not x["id"].startswith("queue-")]
a["non-design, non-queue sessions"] = len(chats)
a["of them exited"] = sum(x["status"]["state"] == "exited" for x in chats)
show("chats as the ticket counts them", a)

f = collections.Counter()
for base in (os.path.join(STATE, "agents"), os.path.join(DATA, "trash"), os.path.join(DATA, "brief"), os.path.join(DATA, "check"), os.path.join(DATA, "comments"), os.path.join(STATE, "draft-history"), os.path.join(STATE, "logs")):
    if os.path.isdir(base):
        f[os.path.relpath(base, HOME) + " entries"] = len(os.listdir(base))
show("other folders", f)
```
