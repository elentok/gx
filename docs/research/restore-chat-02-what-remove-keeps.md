# What Remove keeps (gx:restore-chat/02)

Read from the code at `a6a599452`. Line numbers are from that commit.

## Summary

- Remove deletes the session's state dir only (`server/sessions/sessions.go:750-771`). The chat's folder, the harness's conversation file and gx's conversation records stay.
- A record can find and show a transcript (conversation id, dir, harness). It cannot say which gx chat it was, its project, when it closed, or what model it ran.
- The record's name is stale: it is the name at the time of recording, usually the auto name `<project>-<n>`. A later rename or harness title is not written to it.
- Conversations of one chat (after `/clear`) cannot be joined reliably from the records.
- A Fix agent's record looks like a plain chat's, except for the `fix-` name.
- Restore today needs the state dir. No code restores a chat from a conversation id as a gx chat.

So the list needs new data written from now on (session id, project, close time, current name, model, effort). Old records can only be shown on a best-effort basis.

## What Remove deletes and what survives

`RemoveSession` (`server/sessions/sessions.go:750-771`):

1. Refuses a live session (`:757-759`).
2. `os.RemoveAll(dir)` on the state dir (`:760`). This is the only deletion of a session dir in product code.
3. Publishes the change, forgets the diff dir (`:763-764`).
4. `sessionGone`: drops the workspace member, typing lock, held rename and web attach (`server/server.go:626-630`, `server/sessions/prompt/typinglock.go:13-16`).
5. `OnSessionRemoved`: clears the chat's star (`server/server.go:631`, `server/harnessaccess.go:82-90`).

`sessionGone` also runs when a session only exits (`server/sessions/sessions.go:810-814`). So a stopped chat has already lost its workspace (`server/harnessaccess.go:74-80`). It keeps its star until Remove. A failed start and a crash found at server start write the meta directly and skip this hook (`sessions.go:546-553`, `sessionresume.go:230-246`).

Lost with `meta.json` (`server/sessions/sessiontypes.go:60-175`): id, project, name and `AutoName`, `Stopped`, exit kind and `StatusChangedAt` (the only close time), `CreatedAt`, `RestoredAt`, tier, model, effort, `SwitchedByHand`, `MadeWorktree`, `LinkedWorktree`, `AddDirs`, `RemoteControl`, `NextPrompt`, `Initiative` (also on the record).

Also lost in the state dir: pasted images (`images/`, `server/sessions/chat/cache.go:94-95`), `codex-session.json` (`harness/codex.go:48-71`) and the holder's files (exit code, last screen).

Survives:

- The chat's folder. Remove never deletes `meta.Dir` (`sessions.go:748-749`). A gx-made or linked worktree stays unless worktree cleanup removes it later (`server/cleanup/write.go:58-69`, `:98-128`). Cleanup refuses only worktrees with a live session (`:130-143`).
- The harness's transcript (Claude projects dir, Codex home).
- The conversation records in `<data>/conversations/<conversation id>.json` (`conversations/conversations.go:118-125`).

## Every place that stops, removes or restores a chat

### Server routes (`server/sessions/routes.go`)

| Route | Line | Handler |
| --- | --- | --- |
| `POST /v1/sessions/stop` (web too) | 52 | `StopSession` via `SessionTargetsWrite` (`targets.go:27-62`) |
| `POST /v1/sessions/remove` (web too) | 53 | `RemoveTarget`: with `yes`, stop then remove (`targets.go:12-21`) |
| `POST /v1/sessions/remove-exited` (socket only) | 54-66 | `RemoveExitedSessions` (`sessions.go:776-798`) |
| `POST /v1/sessions/resume` (web too) | 75-77 | `ResumeSession` (`sessionresume.go:32-68`); the web also checks a state token and refuses a Queue agent (`:72-92`) |

Core stop: `Stopper.StopSession` and `StopSessionNoResume` (`sessions.go:679-736`). It sets `Stopped`, stops the holder and records a clean exit.

### Web UI

- Action registry: `stop` (`webui/src/actions/registry.ts:233-253`), `remove` with chord `x` (`:306-317`).
- Dispatch: `runRemove` (`webui/src/actions/useActions.ts:292-343`), `runStop` (`:345-356`). The remove confirm says the chat "is deleted"; this text must change once a chat can be restored.
- Writers: `postRemoveSession` / `removeSession` (`webui/src/agents/sessionWrites.ts:6`, `:26-31`), `postStopSession` (`webui/src/design/open.ts:105`), `postResumeSession` (`:111-112`).
- Bulk: `bulkStop` (`webui/src/select/bulkWrites.ts:80-81`), `bulkRemove` (`:120-121`), used by `webui/src/page/shell/SidebarBulkActions.tsx:213-266`.
- Restore button: `FailureBanner.tsx:54-57` (`ended` and `crashed`), call at `:133-142`. Placed by `AgentChat.tsx:303-311` and `SessionView.tsx:95-103`. `DeliveryCard.tsx:156` also resumes.
- Restart is not Restore: it creates a new session with the same dir, harness and name (`webui/src/agents/useRestartSession.ts:7-13`).

### TUI (`ui/agents/session_actions.go`)

`x` stop, `r` restore, `d` remove (`:53-59`, `:77-115`); the same three in the `m` menu (`sessionMenuItems`). `gx claude history` resumes a Claude conversation in a shell split, not as a gx chat (`ui/history/conversations_actions.go:152-156`).

### CLI (`cmd/agent/agents.go`)

`gx agents stop <id>...` (`:476-494`), `gx agents remove <id>... [--yes] | --exited [--dry-run]` (`:505-538`), `gx agents resume <id>` (`:38`). Client calls: `apiclient/sessions.go`.

### Automatic

No periodic or age-based removal of sessions exists. `RemoveSession` is reached only from `RemoveTarget` and `RemoveExitedSessions`.

Automatic stops and exits:

- The agent ends or crashes by itself: Exited, `Stopped` false (`sessionwatch.go:420-442`).
- Server start: a dead holder ends Exited crashed, or is auto-resumed once when `agents.restore-sessions-on-start` is on (`sessionresume.go:163-288`).
- Design only: finished-design stop (`server/designs/designs.go:275`), continue (`:434`), promote (`server/designs/promotehost.go:39-53`).
- Hold and Archive stop epic sessions (Design, Fix, Queue), not plain chats (`server/workspaces/hold.go:15-63`, `server/workspacesdeps.go:109-119`).

Other relaunches of the same session: model switch (`sessionswitch.go:100-135`, live idle sessions only) and Design handoff / fresh restart (`sessionhandoff.go:136-188`, new conversation).

"Stopped" note: an Exited chat can be stopped by a person, ended by itself, or crashed. Only the first has `Stopped` set. The spec should say whether "stopped" in the list means all Exited chats.

### What Restore needs

`ResumeSession` takes only a session id and reads that state dir (`sessionresume.go:40`). `resumeRefusal` (`:95-113`) checks the folder, the harness, a Codex rollout, the harness binary and the Codex gate. `CreateSession` always makes a new conversation id and launches with `resume=false` (`sessions.go:118`, `:192`). Restoring a removed chat therefore needs a new path: make a session dir with the old conversation id, then use `startResumedHolder` (`sessionresume.go:115-138`). A live session's conversation must be refused.

## Where conversation records are written

All server writes go through `convrecord.Recorder.Record` (`server/sessions/convrecord/convrecord.go:48-63`), called at:

| When | Line |
| --- | --- |
| Session create | `server/sessions/sessions.go:190` |
| The harness reports a new conversation id | `server/sessions/sessionwatch.go:243-250` |
| Handoff or fresh restart | `server/sessions/sessionhandoff.go:142-150` |
| `gx agent link` (ticket link) | `server/sessions/sessionlink.go:56-64` |

Other writers only add fields to a record that exists: totals (`convrecord.go:79-101`, skipped with no ticket), Huh (`:67-74`), Grilling (`grillround/recount.go:34`). Migrations and repricing also save records (`migrations/grilling.go:134-140`, `tickets/ticketmigrate/`).

Nothing writes a record on stop, exit, remove, resume or rename. `Save` keeps the first `RecordedAt` (`conversations/conversations.go:164-185`).

### What the record holds and lacks

Fields (`conversations.go:24-53`): `id`, `dir`, `harness`, `ticket`, `recorded_at`, `totals`, `design`, `grilling`, `huh`, `name`, `flow`, `initiative`, `initiative_step`, `kind`.

| Needed | On the record? | Other source after Remove |
| --- | --- | --- |
| gx session id | No | none |
| Project | No | only derived from `dir` |
| Workspace | No | none; dropped on exit |
| Model and effort | No | the transcript (`transcript.LastAssistantReading`, `codexsession.ReadTurnModel`; effort for Codex only) |
| Tier | No | none |
| Close time | No (`recorded_at` is the start) | transcript's last timestamp or file time |
| Linked worktree, made worktree | No | none |
| Current name | Stale | harness title: `claudehistory.ConversationMeta`, Codex `session_index.jsonl` (`server/stats/spend_names.go:184-275`) |

The name is stale because rename writes only the meta (`server/sessions/prompt/rename.go:31-41`, `:186-225`), and so does the harness display name (`sessionwatch.go:256-259`). Neither calls `Record`.

Records that have no transcript:

- Codex: create records gx's own UUID (`sessions.go:118`, `:190`). The real Codex id arrives from the hook and makes a second record. The first stays forever with no rollout.
- A chat closed before the first prompt has a record and no conversation file (inferred: the record is written before the harness starts).

The list must skip records whose transcript it cannot find.

### Existing data (counts only, 2026-12-26)

- 1823 records. 61 are `kind: session`, dated 2026-12-19 to 2026-12-26 (59 Claude, 2 Codex).
- All 61 have `id`, `dir`, `harness`, `name`; none has totals, flow or initiative. All 61 folders exist.
- 52 names have the shape `<x>-<number>`. 2 start with `fix-`.
- One (dir, harness, name) group holds 51 records over 7 days.
- No record lacks both `kind` and `ticket`. So plain chats from before 2026-12-19 have no record at all, unless they were linked to a ticket.
- Of the 2 Codex records, one has a UUID v4 (gx's) and one a v7 (Codex's).

## One chat with several conversations

- After `/clear` (or any id change) the watch writes a second record for the new id and keeps the old one (`sessionwatch.go:243-250`). Codex reports the id through its SessionStart hook (`harness/codexwatch.go:121-139`); Claude through its pid file (`harness/claudepid.go:639`).
- The records share no session id and no link to the earlier one. The meta holds only the newest id (`sessiontypes.go:120-122`).
- Joining by `dir` + `harness` + `name` is **not safe**. A removed chat's auto name is free again, and `freeSessionName` reuses it (`sessions.go:279-289`). A rename between two conversations also splits them.
- So old records can only be listed one per conversation. To group new ones, the record needs the gx session id.
- A live chat's earlier conversations cannot be told apart from closed chats. Excluding only the ids in live metas is not enough.
- A conversation switch from inside the harness (for example `/resume`) would record the other conversation under this chat's name, by the same code (inferred, not probed).

## Telling a plain chat's record from a managed session's

`Kind = session` means only "no ticket at record time" (`convrecord.go:56-58`). The meta's own rule is `Flow == "" && Ticket == "" && FixOf == ""` (`sessiontypes.go:197-199`). The record has no `FixOf`.

| Session | On the record | Excluded by |
| --- | --- | --- |
| Ticket session (`gx agents create --ticket`, linked chat) | `ticket` set, no `kind` | `kind == session` |
| Design | `design`, `flow: design`; usually a ticket | `flow`, `design` |
| Triage | `flow: triage` (no current code sets this flow at create) | `flow` |
| Fix agent | `kind: session`, no flow | **only the name**, `fix-...` (`fixagent.go:92-96`, `:159-167`, `:218-226`) |
| Initiative chat | `initiative` set; counts as a plain chat (`sessiontypes.go:45`) | not excluded |
| Queue agent | not written by `convrecord` | not applicable |

A rule for old records: `kind == session`, empty `flow`, not `design`, name not starting `fix-`. A person can name a chat `fix-...`, so new records should carry an explicit marker.

A chat that was later linked to a ticket has its current record rewritten without `kind`; earlier conversations keep `kind: session`.

## What the transcript needs from the state dir

| Part | Needs the state dir? | Read-only view without it |
| --- | --- | --- |
| Messages and tool calls | No | complete |
| Pasted images, Claude | Yes: shown only if the path is a file in `images/` (`transcript/chat.go:323-362`) | placeholder. The bytes may still be in the transcript as base64 (comment at `chat.go:293`); no code reads them for Claude |
| Pasted images, Codex | Yes: inline bytes are matched against `images/` (`codexsession/chatimages.go:16-50`) | placeholder; the bytes are in the rollout |
| Image serving | Yes: route resolves the session (`server/sessions/prompt/promptimages/sessionimages.go:147-170`) | 404 |
| Subagents, Claude | No: `<transcript>/subagents/` (`server/sessions/chat/subagentlookup.go:101-104`) | files survive, but the page route needs a session id (`subagentpage.go:21`) |
| Subagents, Codex | No: child rollouts in the Codex home (`subagentcodex.go:79-95`) | same |
| Background tasks | No: built from the transcript, plus output files at the path it names (`shelloutput.go:93-140`) | outcome from the transcript; output size and last line are gone if the temp file is gone. Status also reads `Status` and `RunStartedAt` from the meta (`read.go:127-143`, `sessiontypes.go:241-247`) |
| Question cards, failure banner, next prompt | Partly | not wanted in a read-only view |

## Existing code to reuse

Server:

- `chatreader.ReadFile` / `ReadZstdFile` (`chatreader/chatreader.go:59-101`): file to messages, both harnesses. Pass `imagesDir = ""`.
- `chat.SnapshotOf` (`server/sessions/chat/cache.go:134-165`): messages to the wire shape; keeps the last 300 (`:18`), so a long closed chat shows "Earlier messages hidden".
- `Chat.Transcript(id, meta)` (`transcripts.go:20-27`) needs only `chat.Meta{Harness, Dir, ConversationID}` for Claude and Codex, so a meta built from a record works. Codex archives: `codexArchive` (`:38-59`).
- Do not call `Chat.ReadSnapshot` with an empty session dir: it makes the relative images dir `images` (`chat.go:168-172`).
- The routes are session-keyed (`Readable`, `read.go:19-35`), so a new route keyed by conversation id is needed.
- `transcript.FindByIDIn` (`transcript/transcript.go:115`), `codexsession.RolloutPathIn` / `ArchivedRolloutIn` (`codexsession/chat.go:32-53`).
- `sessionlookup.Lookup` (`sessionlookup/lookup.go:87-139`): id to Markdown for both harnesses; useful for export, not for chat bubbles.
- `claudehistory`: `ConversationMeta`, `ListConversations`, `GrepTranscripts` (`conversations.go:25`, `:89`, `grep.go:71`). Claude only.

Web:

- `ChatMessages` (`webui/src/page/design/ChatCore.tsx:456`): takes a `SessionChatResponse` and a `sessionId`; no `SessionInfo`. It shows 60 entries, then "Show earlier" (`:30`). Used by `AgentChat`, `ChatLog` and `SubagentPage`.
- `sessionId` is used for image URLs (`:83`), subagent links (`:237-260`) and the Codex archive Decode button (`:401-423`). A session-less view must make these optional or give them another key.
- `AgentChat`, `SessionView` and `SubagentPage` need a `SessionInfo`; do not reuse them as they are.
- `ui/history` is TUI code; only its `claudehistory` calls can be shared.

## Unknowns

- Whether Claude's transcript always holds the pasted image bytes: inferred from a code comment, not checked in a file.
- How many records still have a transcript: not checked (only conversation records were read).

## Probe commands

The counts above come from this script. It prints counts only. Save it as `$SCRATCH/count_records.py`.

```bash
SCRATCH=/some/scratch/dir
RECORDS="$HOME/.local/share/gx/conversations"
python3 -I "$SCRATCH/count_records.py" "$RECORDS"
```

```python
"""Print counts and field presence of gx conversation records. Never prints values of names or paths."""

import collections
import json
import os
import pathlib
import re
import sys

root = pathlib.Path(sys.argv[1])
records = []
bad = 0
for path in root.glob("*.json"):
    try:
        records.append(json.loads(path.read_text()))
    except (OSError, ValueError):
        bad += 1

print("records", len(records), "unreadable", bad)
print("kind", dict(collections.Counter(r.get("kind", "(none)") for r in records)))

plain = [r for r in records if r.get("kind") == "session"]
print("no kind and no ticket", sum(1 for r in records if not r.get("kind") and not r.get("ticket")))
print("no kind, ticket set, has name", sum(1 for r in records if not r.get("kind") and r.get("ticket") and r.get("name")))
print("kind=session records", len(plain))
for field in ("id", "dir", "harness", "ticket", "recorded_at", "name", "flow", "initiative", "initiative_step", "totals", "design", "huh"):
    print(" has", field, sum(1 for r in plain if r.get(field)))
print(" harness", dict(collections.Counter(r.get("harness", "") for r in plain)))
print(" flow", dict(collections.Counter(r.get("flow", "(none)") for r in plain)))
print(" name shaped <x>-<number>", sum(1 for r in plain if re.fullmatch(r".+-\d+", r.get("name", ""))))
print(" name starting fix-", sum(1 for r in plain if r.get("name", "").startswith("fix-")))
print(" dir exists now", sum(1 for r in plain if os.path.isdir(r.get("dir", ""))))


def uuid_version(value):
    return value[14] if len(value) == 36 else "other"


for harness in sorted({r.get("harness", "") for r in plain}):
    print(" uuid version of id", harness, dict(collections.Counter(uuid_version(r.get("id", "")) for r in plain if r.get("harness") == harness)))

groups = collections.Counter((r.get("dir"), r.get("harness"), r.get("name")) for r in plain if r.get("name"))
print(" (dir, harness, name) groups", len(groups), "groups with more than one record", sum(1 for n in groups.values() if n > 1), "records in those", sum(n for n in groups.values() if n > 1))
for (directory, harness, name), size in groups.most_common(3):
    days = {r["recorded_at"][:10] for r in plain if (r.get("dir"), r.get("harness"), r.get("name")) == (directory, harness, name)}
    print(" group size", size, "distinct days", len(days), "auto-shaped name", bool(re.fullmatch(r".+-\d+", name)), "fix- name", name.startswith("fix-"))
times = sorted(r["recorded_at"][:10] for r in plain if r.get("recorded_at"))
if times:
    print(" recorded_at from", times[0], "to", times[-1])
```
