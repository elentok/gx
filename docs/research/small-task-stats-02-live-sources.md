# What gx can read about a small task while it runs, in Claude and in Codex

Research for map ticket `gx:small-task-stats/02`. Code read at commit `f7f0fd361`. "Read" means
read from code and not run. The only runs are in [Probe commands](#probe-commands).

## Summary

- gx has no record of a small-task run today. The Progress list holds step names, states, one
  detail and one conversation id. No skill name, no times, no history
  (`server/wire/progress/progress.go:31-37`).
- The server handles every report, so it can stamp the time and keep a run table. This is the same
  in Claude and Codex.
- Cost can be summed from `spend.db` by conversation and time. Do not reuse `record.step`.
- Subagent cost needs a new field. It can be filled for old records: by SQL for Codex, by reading
  transcripts again for Claude.
- Delivery has one signal only: `finish` on a list whose last step is `Merge` or `Open PR`.
- Questions and agent time need new exported code paths. Both must be saved while the transcript
  still exists.
- Several packages that may change have no room left under the size limits.

## 1. Start and steps

### Every place that changes a Progress list

All writes to `Meta.Progress` (`server/sessions/sessmeta/sessmeta.go:149`) are in
`server/sessions/progress/routes.go`, plus the removal of a chat.

| Event | Where | Time | Conversation | Skill |
| --- | --- | --- | --- | --- |
| `start` (also `--replace`) | `routes.go:40-57`; CLI `cmd/agent/agent_progress.go`, `newAgentProgressStartCmd` | not saved | yes, in the request and on the list | no |
| `step` | `routes.go:60-71`, `rules.go:15-38` | not saved | not in the request | no |
| `skip` | `routes.go:74-82` | not saved | not in the request | no |
| `stop` | `routes.go:85-95` | not saved | not in the request | no |
| `finish` | `routes.go:98-102` | not saved | not in the request | no |
| `session-start` (`/clear`, Codex `/new`) | `routes.go:107-113`, rule `rules.go:91-104` | not saved | yes, the new one and `source` | no |
| Remove progress (web, `gx agents remove-progress`) | `routes.go:118-123` | not saved | not in the request | no |
| Chat removed | `server/sessions/sessions.go:770-796` deletes the whole state dir | not saved | the deleted record has it | no |

- "Time": none is saved, but all these run inside the server, so `time.Now()` is available.
- "Conversation": where the request has none, the server's session record holds the current
  `ConversationID` at that moment (`routes.go:152-177` hands the record to the change).
- A report needs a live plain chat (`routes.go:142-151`). After a chat gets a ticket link, `step`,
  `stop` and `finish` are refused. `remove` and `session-start` still work.
- With no server or no chat the CLI prints a note and exits 0 (`skills/gx-progress/SKILL.md`). Such
  a report is lost for good.
- **Fork:** no code here copies or clears a list on a fork. A `/gx-fork` chat starts with none
  (`docs/specs/small-task-lifecycle.md:107-109`). A harness `fork` source keeps the list
  (same file, lines 116-119).

### Claude and Codex

| | Claude | Codex |
| --- | --- | --- |
| Conversation id at `start` | `CLAUDE_CODE_SESSION_ID` | `CODEX_THREAD_ID` (`cmd/agentsession/agentsession.go:19-23`) |
| `session-start` that removes the list | `clear` | `clear`, `startup` (`rules.go:95-103`) |
| When it arrives | at `/clear` | at the next prompt after `/clear` or `/new` (spec line 525) |

Known gaps from the spec (read): a `/clear` typed in Claude's `/fork` background copy removes the
list; with Claude hooks off or the server down, the list stays (lines 513-517).

The gx session id stays the same across `/clear`. The conversation id changes
(`server/sessions/sessionwatch.go:245-253`). A restored removed chat gets a new session id and keeps
its `ChatID` (`server/sessions/sessionrestoreremoved.go:165-176`). So a run needs the gx chat id
(`Meta.ChatIdentity`) and every conversation id it used.

### Smallest change for "this list is a small task"

- Add one field (for example `skill`) to `ProgressStartRequest` and `ProgressList`
  (`server/wire/progress/progress.go`), one flag on `gx agent progress start`, copy it at
  `routes.go:50`, and add the flag to `skills/gx-small-task/SKILL.md:32`.
- The server makes a run row there and stamps the time. A run id saved on the list lets later
  reports find the row.
- Guessing from the step names is not safe: any skill may declare the same names.
- Catch: a new skill text with an older `gx` binary would fail on the unknown flag (read, not run).

## 2. End

### What tells gx how a run ended

| Outcome | Signal today | Notes |
| --- | --- | --- |
| Merged | `finish` with last step `Merge` | `SKILL.md:128-135,160-161`. Comes after the clean-up, also when the clean-up is refused |
| PR opened | `finish` with last step `Open PR` | `SKILL.md:139-141`. gx is not told the PR address; it is only a link in the chat text |
| Stopped | `stop "<reason>"` | `SKILL.md:37-40` |

- `finish` marks every step that is not skipped as done (`rules.go:70-81`). So the last step's name
  must be read, not only its state. A wrong `finish` after a stop would count as delivered.
- I found no server event for the merge that names the chat. `gx server cleanup-remove` takes a
  project and a branch (`cmd/serverapi/server_cleanup.go:71`), and `link-worktree --clear` also runs
  on reuse (`SKILL.md:58-59`).
- The same in Claude and Codex: both use the same commands.

### Exit, remove, clear, and going on

| Case | What gx does now | What a run record would need |
| --- | --- | --- |
| Chat exits or crashes | List stays. `markExited` (`sessionwatch.go:448`) is the one place that sees it | Not an end by itself: Restore keeps the list |
| Chat removed | State dir deleted (`sessions.go:782`) | Close the run at `RemoveSession`, or find it later as never ended |
| `/clear`, `/new` | List removed (`routes.go:109-110`) | Close or drop the run there |
| Remove progress | List removed (`routes.go:120`) | Same |
| `start --replace` | List replaced (`routes.go:44-55`); the skill always passes `--replace` | The old run ends here |
| `step` after `stop` | Same list resumes; `Finished` is cleared (`rules.go:36`) | Reopen the same run, and leave the stopped gap out of cost and time |
| `step` after `finish` | Also resumes | A decision is needed: reopen, or ignore |

A run that gets no `stop` and no `finish` (crash, person walks away) has no end event at all. Ticket
03 needs a rule for it.

## 3. Cost per step

### How a record gets its step today

- Claude: `stepOfResponse` (`migrations/claudecollect.go:430-442`). Design group: the last
  `gx agent step` report at or before the record time. Any other group: the Slice map of the ticket
  stores. A plain chat gets no step.
- Codex: `stepOf` (`spendcollect/codex.go:183-188`), with the same two branches.
- `DesignStepAt` (`codex.go:172-179`) reads `step_report` by session or conversation id
  (`spendstore/stepreport.go`). Reports are written by `reportSessionStep`
  (`server/sessions/sessionlink.go:71-94`).

### Records collected before or after a report

- The report is stored at once. A record collected later with an earlier time still gets the
  earlier step, because the lookup is by record time.
- A record keeps the step it got at first sight (`spendstore/store.go:299`). `SetStep`
  (`store.go:504`) and the Design restep passes are the only rewrites. Rows marked `~old` are never
  touched.
- The collectors run on each poll, every 30 s by default (`server/limits/tokenpoll.go:34,227-242`),
  over all transcripts, so a plain chat's records are there too.

### Can the same path serve a chat's steps?

It could, but it should not.

- `record.step` feeds the Spend section's by-step view, which the map puts out of scope. Writing
  small-task steps there would change that view.
- A record has room for one step only, and it is fixed at first sight.
- Not needed: with step start and end times in a run-step table, cost per step is a sum at read time:
  `root IN (run's conversations) AND at >= from AND at < to`. The `record_root` index exists
  (`store.go:210`). This follows ADR 0056 (no stored aggregate).

Limits of a time-window sum:

- A response is billed to the step that was current at its time. The response that calls
  `progress step` is billed to the step before. For Claude, `at` is the earliest copy of the
  response line. For Codex, `at` is the `token_count` event; whether that falls before or after the
  command in the same request was not checked.
- A background subagent that runs across a step change is split by time.
- Unrelated chat between `stop` and the next `step` must be a gap, not part of a step.
- A conversation id that changes mid-run with no later report would be missed, unless
  `sessionwatch.go:245-253` also adds it to the run.
- A response found in two root files gets no root (`ralphloop/metrics/session_days.go:146-154`,
  `claudecollect.go` in `upsertClaudeFiles`) and would drop out. None since 2026-12-24 in the probe.

## 4. Subagent cost

No field marks a subagent record (`spendstore/store.go:44-78`). Both collectors store the parent's
root.

| | Claude | Codex |
| --- | --- | --- |
| How to tell | the file is below the root's folder: `ClaudeFileRoot` returns `child` (`ralphloop/metrics/session_days.go:129-141`) | the rollout has `ParentThreadID` (`codexsession/childmeta.go:21-22`) |
| Lost where | `claudecollect.go`, `upsertClaudeFiles`: only the root is kept. Record id is `<request>/<message>` | kept in the id: `<thread id>#<total>` (`spendcollect/codex.go:321`), and `root` is the top parent |
| Fill old records | read transcripts again; only while they exist | SQL only: thread id in `id` differs from `root` |

- Missing field: a flag such as `subagent` on `record` (`addColumn` in `store.go` does this kind of
  upgrade).
- Claude rule to get right: collection is incremental, and a fork can hold copies of the parent's
  lines. A response seen in a main transcript must stay "main".
- Probe, since 2026-12-24: of 42,449 Claude records, 33,117 are only in main transcripts, 9,311 only
  in subagent files, 0 in both, 21 in no transcript on disk. Of 387 Codex records, 62 are from a
  child thread. So the field can be filled for the past runs the map wants, apart from the 21.
- Subagent dollars in that window: Claude 463.84 of 1,559.02. These are all chats, not only small
  tasks.
- The old-record fill would be a migration step. `migrations/` has no free file slot.

## 5. Agent time

- The measure: `agent.busy()` is every gap between two transcript lines unless the later line came
  after a wait (`designstats/agents.go:127-135`). `unionSeconds` (`designstats/designstats.go:187`)
  merges overlaps, and `span.within` (`:170`) clips to a window.
- So yes, it can measure a part of a chat with subagents and count parallel work once.
- But nothing exported does this. `readAgents`, `agent` and `unionSeconds` are private, and the
  public entry points are about a Design. A new exported function is needed (chat plus time
  windows). `designstats` has room.

What counts as waiting for the Person:

| | Claude (`designstats/states.go:94`) | Codex (`codexsession/timeline.go:108-124`) |
| --- | --- | --- |
| Excluded | a `user` line with no tool result (a typed message), or the result of `AskUserQuestion` / `ExitPlanMode` | `task_started`, a `UserMessage`, the output of `request_user_input` |
| Counted as work | a permission prompt's wait | an approval wait inside a turn |

- A printed grilling card ends the turn, so the answer is a typed message and the wait is excluded.
- **Trap:** a Claude background task notification is a `user` line with string content (seen in the
  probe). The wait before it is excluded too. So a long background `gx check` is not agent time,
  unless a subagent's own lines cover it.
- Claude subagents are read one folder level deep (`agents.go:160`). The probe found no deeper
  files since 2026-12-24.
- Codex child threads are found by following parents (`designstats/codex.go:90-118`).
- Transcripts age out, so agent time must be saved. At the moment of `finish` the last message is
  not yet written, so measure a little later or accept the gap.

## 6. Questions

- `grillround.Count` (`grillround/count.go:23`) is a plain function of chat messages. Nothing in it
  needs a Design. `chatreader.ReadFile` reads both harnesses.
- What stops it on a plain chat is the caller: `SaveTotals` returns when the session has no ticket
  (`server/sessions/convrecord/convrecord.go:91`), counts only when `Design` (`:109`), and the sweep
  skips plain-chat records (`:156`). The Stats page also drops those records
  (`server/stats/stats.go:106`).
- When: at `finish`, `stop` and the other run ends; and once for past runs. All cards are written
  before the run ends.
- One run only: yes. Run `Count` over the whole conversation (it follows turns), then keep the items
  whose `At` is inside the run's windows. Sum `Questions`. Over a run with several conversations,
  drop repeated message ids (`conversations.GrillingDedupe`).
- Store the number on the run row, not on the conversation record: one chat can hold several runs.

What it counts and misses, in both harnesses:

- Counts only text questions that start a line with `❓ **Q`. A "Shared understanding" card and a
  re-asked card each count.
- Misses native dialogs (`AskUserQuestion`, `request_user_input`) and questions in plain prose.
- The plan approval card (`gx-small-task/SKILL.md:73-76`) is counted only if the Agent prints it in
  the card format. The skill says "yes/no card" and does not name the format. Not checked on real
  chats here.

## 7. Reading it

- `GET /v1/stats` is built in `(*Stats).read` (`server/stats/stats.go:77-142`). `buildStats` makes
  Throughput from the ticket store (`statsbuild.go:70`).
- It already opens `spend.db` on each request: `readSpend`
  (`server/stats/statstokenspend.go:31-55`, open at `:36`). `spendstore.Open` creates the schema, so
  new tables appear on first open.
- Wire type: `server/wire/statspage/statspage.go`, `StatsThroughput` at line 31. That package has
  room.

### Room under the size limits

Limits per directory: 50 files, 4,500 source lines, 5,000 test lines, 180 test functions; 1,000
lines per file (`.ai/index.md:232-246`).

| Package | Files | Source | Tests | Effect |
| --- | --- | --- | --- | --- |
| `server/sessions` | 50 | 4,378 | 5,000 | no new file, no new test line; 122 source lines |
| `server/stats` | 39 | 3,527 | 4,998 | **2 test lines left**: new stats code needs a subpackage (like `checkssection`) or a test trim |
| `migrations` | 50 | 3,396 | 3,915 | no new file |
| `server/limits` | 50 | 3,657 | 4,582 | no new file |
| `cmd/agent` | 50 | 3,984 | 4,713 | no new file |
| `codexsession` | 50 | 3,291 | 2,341 | no new file |
| `server` | 48 | 4,386 | 3,360 | `server.go` is 986 of 1,000 lines |
| `server/sessions/progress` | 4 | 296 | 567 | room |
| `spendstore` | 9 | 941 | 639 | room |
| `spendcollect` | 5 | 557 | 632 | room |
| `designstats` | 18 | 1,860 | 1,115 | room |
| `grillround` | 5 | 313 | 225 | room |

## For and against runs in `spend.db`

For:

- Cost records are there with time and conversation; a run's cost is one query.
- `step_report` is already a "kept for good" event table in this file, written by the server.
- The Stats request already opens it, and several processes may write it (WAL, 5 s busy timeout).

Against, or to handle:

- ADR 0056 calls the data a rebuildable cache and picks `synchronous=NORMAL` for that reason. Run
  rows are not rebuildable: step times come from live reports, and agent time and question counts
  from transcripts that age out. `step_report` already breaks this; the ADR should say so.
- A power loss can lose the newest writes under `synchronous=NORMAL`.
- I found no code that deletes `spend.db` or its rows. Anyone who treats it as a cache and deletes
  it by hand would now lose run history.
- A run is keyed by gx chat; a record is keyed by conversation. The run must keep the list of its
  conversations.
- Keep the write outside the session meta lock (`routes.go:165-170`), so a busy database cannot
  block the other session writes.
- The file is already about 248 MB; a few run rows add almost nothing.

## Open points

- Not run: any `progress` command, `/clear`, a fork, a resume or Codex in a live chat.
- Not checked: the order of Codex `token_count` and the command that calls `progress`.
- Not checked: how often a real small-task chat asks through a native dialog.
- Not explained: the 21 Claude records with no transcript on disk (0.06 dollars).
- The size numbers were counted by hand. The `sizeguard` run confirms only the ten tightest rows it
  prints.

No gx tool fault was found, so no follow-up was filed.

## Probe commands

Run from a checkout of the repo. Counts only; no transcript text is printed.

```sh
SCRATCH=<an empty directory>
STATE="$HOME/.local/state/gx"
cp "$STATE"/spend.db* "$SCRATCH"/
python3 -I "$SCRATCH/probe.py" "$SCRATCH/spend.db" "$HOME" 2026-12-24
python3 -I "$SCRATCH/notif.py" "$HOME"
gx brief go-test ./sizeguard/ -run TestSizeLimits -v
```

`probe.py`:

```python
"""Counts only: which spend.db records since SINCE belong to subagents."""
import collections
import glob
import json
import os
import sqlite3
import sys
from datetime import datetime

db_path, home, since = sys.argv[1], sys.argv[2], sys.argv[3]
start = int(datetime.fromisoformat(since).astimezone().timestamp() * 1e9)
db = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)


def one(sql):
    return db.execute(sql, (start,)).fetchall()


print("tables", [r[0] for r in db.execute("select name from sqlite_master where type='table'")])
print("by harness (records, dollars, no-root records, no-root dollars)",
      one("select harness, count(*), round(sum(dollars),2), sum(root=''), round(sum(case when root='' then dollars else 0 end),2) "
          "from record where at >= ? group by harness"))
print("codex records of a child thread (records, dollars, child records, child dollars)",
      one("select count(*), round(sum(dollars),2), sum(substr(id,1,instr(id,'#')-1) <> root), "
          "round(sum(case when substr(id,1,instr(id,'#')-1) <> root then dollars else 0 end),2) "
          "from record where harness='codex' and at >= ?"))

# Claude: where each response id is found on disk.
places = collections.defaultdict(set)  # id -> {"main", "sub"}
base = os.path.join(home, ".claude", "projects")
for path in glob.iglob(os.path.join(base, "**", "*.jsonl"), recursive=True):
    if os.path.getmtime(path) * 1e9 < start:
        continue
    kind = "main" if len(os.path.relpath(path, base).split(os.sep)) == 2 else "sub"
    with open(path, errors="replace") as f:
        for line in f:
            if '"usage"' not in line:
                continue
            try:
                row = json.loads(line)
                if row.get("type") != "assistant":
                    continue
                places[f'{row["requestId"]}/{row["message"]["id"]}'].add(kind)
            except (ValueError, KeyError, TypeError):
                continue

counts = collections.Counter()
dollars = collections.Counter()
for rid, d in db.execute("select id, dollars from record where harness='claude' and at >= ?", (start,)):
    key = "+".join(sorted(places.get(rid, {"gone"})))
    counts[key] += 1
    dollars[key] += d
print("claude records by transcript place", dict(counts))
print("claude dollars by transcript place", {k: round(v, 2) for k, v in dollars.items()})
print("oldest claude transcript mtime", datetime.fromtimestamp(min(
    os.path.getmtime(p) for p in glob.iglob(os.path.join(base, "**", "*.jsonl"), recursive=True))).date())
```

`notif.py`:

```python
"""Shape of Claude lines that carry a background task notification (counts only)."""
import collections
import glob
import json
import os
import sys

shapes = collections.Counter()
paths = sorted(glob.glob(os.path.join(sys.argv[1], ".claude", "projects", "*", "*.jsonl")),
               key=os.path.getmtime)[-300:]
for path in paths:
    with open(path, errors="replace") as f:
        for line in f:
            if "<task-notification>" not in line:
                continue
            try:
                row = json.loads(line)
            except ValueError:
                continue
            content = (row.get("message") or {}).get("content")
            if isinstance(content, str) and content.startswith("<task-notification>"):
                shapes[(row.get("type"), "string content")] += 1
            else:
                shapes[(row.get("type"), "other")] += 1
print(dict(shapes))
```

Results on 2026-12-30: the counts in part 4; no record without a root since 2026-12-24; oldest
Claude transcript 2026-10-22; 102 `user` lines with a notification as string content in the newest
300 main transcripts.
