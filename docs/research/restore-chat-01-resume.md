# Restore chat 01: what resume needs on disk

Ticket: `gx:restore-chat/01`. Researched 2026-12-26 with Claude Code 2.1.358 and Codex CLI 0.177.4.

Sources:

- "probe" is a run listed under [Probe commands](#probe-commands). All probes used throwaway homes,
  hand-made conversations and a dead model address. No prompt was sent to a model.
- `codex-rs/...` is openai/codex at tag `rust-v0.177.4` (commit `50c90d2e`).
- Claude docs are under `https://code.claude.com/docs/en/`: `sessions`, `worktrees`,
  `claude-directory` and `settings-reference`.

## Short answer

| Case | Claude Code 2.1.358 | Codex 0.177.4 |
| --- | --- | --- |
| Run from another folder, original exists | By id: **fails**. By transcript path: works | Works (asks which folder; `--cd` skips the question) |
| Original folder gone | By id: **fails**. By path: works. Empty folder made again: works | Works from any folder, with no error |
| Conversation already open elsewhere | Opens, with a warning; both write one file | Refused: "open in another app" |
| Compressed rollout `.jsonl.zst` | does not apply | Works; Codex writes the `.jsonl` back |
| Archived rollout | does not apply | Asks "Unarchive and resume" |

gx today is stricter than Codex: see [What this means for gx](#what-this-means-for-gx).

## Claude Code: what must exist

**The conversation file.** `<config>/projects/<slug>/<session-id>.jsonl`, where `<config>` is
`~/.claude` or `CLAUDE_CONFIG_DIR`, and `<slug>` is the folder path with every non-alphanumeric
character turned into `-` (cut and hashed past 200 characters). Docs: `sessions` ("Where transcripts
are stored"). Same rule in `transcript/transcript.go:47`.

**The folder.** `claude --resume <id>` finds the file by the folder it runs in.

- Same folder: works (probe).
- The repository root, while the conversation's worktree still exists: works (probe).
- The repository root, after `git worktree remove`: `No conversation found with session ID: <id>`
  (probe).
- An unrelated folder: the same message, whether the original folder exists or not (probe).
- The original path made again as an empty folder: works (probe). So the folder's content does not
  matter, only its path.
- The file copied into the other folder's `<slug>` directory, then `--resume <id>` there: works
  (probe).
- `claude --resume <absolute path to the .jsonl>` from another folder, with the original folder
  gone: works (probe). This form is documented in `sessions`. The `/exit` lines were appended to the
  original file; no file appeared under the new folder's slug (probe). Where the next **message** is
  written is **unknown** (needs usage, see [Open questions](#open-questions)).

**The docs disagree with the probe.** `sessions` ("Resume by session ID or name") says
`claude --resume <id>` works from any directory: first the current project and its worktrees, then
every other project, if exactly one holds the id. 2.1.358 did not do the second step in five
different set-ups (flags fetch off and on). The fixtures were hand-made, so this is **not confirmed**
for a real transcript. Do not build on the cross-project search without testing it.

**Worktrees.** `worktrees` ("Resume a worktree session") says that when a Claude-made worktree is
gone, a resume continues in the launch directory. That is about finding it through the picker or
from the same repository. Its transcript follows the session into and out of the worktree
("Transcript location").

**Already in use.** The second process opens the conversation and prints "This conversation is also
open in another terminal ..., and the two can't see each other's work" (probe; added in 2.1.354 per
the changelog). `sessions` ("Branch a session"): both write to one transcript and messages of one can
be missing on a later resume; `--fork-session` avoids it. A **background** session that still runs is
attached to instead (`sessions`, "Resume a running background session").

## Codex: what must exist

**The rollout.** `$CODEX_HOME/sessions/YYYY/MM/DD/rollout-<time>-<id>.jsonl` (or `.jsonl.zst`), or
the same name in `$CODEX_HOME/archived_sessions/`. Lookup is by id, not by folder: first a live
writer, then SQLite, then a scan of `sessions/`, then `archived_sessions/`
(`codex-rs/thread-store/src/local/thread_rollout_resolver.rs:101`). A hand-made rollout with no
SQLite row was found (probe). No match prints `No saved session found with ID <id>`
(`codex-rs/tui/src/lib.rs:1627`).

**The folder** is not needed.

- From another folder with no `--cd`: Codex asks "Use session directory" or "Use current directory"
  (probe; `codex-rs/tui/src/session_resume.rs:84`; setting `tui.resume_cwd` skips it).
- Original folder gone, "Use session directory": Codex opens with the missing path as its folder and
  shows no error (probe). Whether tool calls work there is **unknown** (needs usage).
- Original folder gone, "Use current directory" or `--cd <existing folder>`: works (probe).
- `--cd <missing folder>`: `Error: No such file or directory (os error 2)`, exit 1 (probe).
- A resume with `--cd` changes the folder Codex records for the conversation: the next resume from
  that folder asked nothing (probe).

**Compressed (`.jsonl.zst`).** `codex resume <id>` opens it and turns it back into `.jsonl` at once,
before any message (probe; `codex-rs/rollout/src/compression.rs:114`).

**Archived.** The TUI shows "This conversation is archived" with "Unarchive and resume" or "Cancel";
choosing unarchive moved the file back to `sessions/YYYY/MM/DD/` (probe;
`codex-rs/tui/src/unarchive_prompt.rs:172`). The app-server API refuses instead: "session <id> is
archived. Run `codex unarchive <id>` to unarchive it first."
(`codex-rs/app-server/src/request_processors/thread_processor.rs:5335`). `codex unarchive <id>` is
the non-interactive way.

**Already in use.** One writer per conversation, held with a file lock in
`$CODEX_HOME/thread-writer-locks/<id>.lock` (`codex-rs/rollout/src/writer_lock.rs:45-90`). The second
TUI shows "This conversation is open in another app. Close it there and press R to continue here",
and offers `f` to fork (probe).

## Claude cleanupPeriodDays

- Default 30, minimum 1; `0` is a validation error (`settings-reference`, `claude-directory`).
- It is a background sweep that runs after a session starts. It is skipped by `claude -p --bare`, and
  paused when the retention period cannot be read safely (`claude-directory`, "Cleaned up
  automatically").
- It deletes `projects/<project>/<session>.jsonl`, with its `subagents/`, `tool-results/`, other
  per-session data, and orphaned worktrees of subagents and background sessions.
- Transcripts last started or continued in Claude Desktop or Cowork are kept at any age (2.1.248 and
  later), unless `desktopSessionCleanupPeriodDays`, managed settings or HIPAA set a limit.
- **Which age counts** (file time or the times inside the file): the docs only say "older than".
  A probe could not settle it: with `cleanupPeriodDays: 1`, an idle 2.1.358 session left open for
  more than 12 minutes, with no prompt sent, deleted none of three old fixtures and logged no
  transcript sweep. So this is **unknown**.

## Codex old rollouts

- **Deletion:** none found. Rollouts are removed only by the delete action (`codex delete`,
  `codex-rs/thread-store/src/local/delete_thread.rs`). A search of the Rust source for automatic
  archive, prune or retention of rollouts found nothing.
- **Archive:** only on request (`codex archive`).
- **Compression:** a background worker turns rollouts whose file time is at least 7 days old into
  `.jsonl.zst`, in `sessions/` and `archived_sessions/`
  (`codex-rs/rollout/src/compression.rs:373`). It skips a conversation that has a writer. It starts
  at launch only with the feature `local_thread_store_compression`, which is "under development" and
  off by default (`codex-rs/features/src/lib.rs:1652`,
  `codex-rs/core/src/thread_store_builder.rs:62-103`). An app-server client can also start it with
  `rollout/compress` (`codex-rs/app-server/src/request_processors/rollout.rs:11`).
- It does happen in real use: the research machine holds 421 `.zst` rollouts. What started it there
  is **unknown**.

## What this means for gx

- `resumeRefusal` (`server/sessions/sessionresume.go:95`) refuses when the folder is gone. Both
  harnesses can still bring the conversation back, each in its own way.
- gx starts the harness with `cmd.Dir = meta.Dir` (`server/sessions/sessions.go:417`) and passes
  `codex resume <id> --cd <meta.Dir>` (`:376`, `harness/codex.go`). Both need the folder to exist.
- The simplest restore that needs no harness change is to make the folder again at the same path,
  even empty. It worked for Claude (probe), and it satisfies Codex's `--cd`. The chat then has no
  project files, so for a removed worktree, `git worktree add` at the same path is better.
- Restoring into **another** folder needs: for Claude, the transcript path (or a copy under the new
  slug); for Codex, only `--cd <new folder>`.
- **gx refuses Codex chats that Codex can resume.** The check is `VerifyIdentityIn`
  (`codexsession/session.go:94`). It walks only `sessions/` and only `.jsonl`
  (`codexsession/session.go:187-193`), so a compressed or archived rollout gives "no Codex rollout".
  It also needs the folder of the first `session_meta` line to match (`session.go:235`), so a
  restore into another folder is refused too. A closed chat older than 7 days can easily be
  compressed, so the restore work should widen this check.
- gx should keep its own "session is live" refusal: Claude only warns about a second writer.

## Open questions

These need usage or a choice to run on a real account. None was run.

1. Where does Claude write new messages after a resume by transcript path from another folder?
   In a scratch folder, with a real login: `claude --resume <abs path to a throwaway .jsonl>`, send
   one short prompt, `/exit`, then `fd -e jsonl . ~/.claude/projects --changed-within 5m`.
2. Does `claude --resume <id>` from an unrelated folder work for a real transcript? Make a throwaway
   chat with one prompt in folder A, `/exit`, then run `claude --resume <id>` in folder B. Resuming
   alone sends no prompt.
3. Do Codex tool calls work when its folder is missing? Resume a throwaway chat that way and ask it
   to run `pwd`.
4. Is Codex compression on for this account? `codex features list | rg compress` (not run here).
5. Does the Claude sweep go by file time or by the times inside the file? Run `sweep.py` below,
   start `claude` in that set-up with a real login, send one short prompt, wait 15 minutes and list
   `projects/-sweep-fixture`. Which of the three files are gone answers it.

## Probe commands

Set these first. `S` is any empty scratch folder, given as a real path (no symlinks).

```sh
S=/path/to/scratch
P=$S/p01            # one folder per fresh set-up
ID=11111111-1111-4111-8111-111111111111
XID=22222222-2222-7222-8222-222222222222
```

`$S/scripts/setup.py`:

```python
#!/usr/bin/env python3
"""Make throwaway Claude and Codex homes with hand-made conversations.

usage: setup.py P   (P is an empty scratch folder, given as a real path)
"""
import json, os, re, sys

P = sys.argv[1]
KEY = "sk-ant-dummy-000000000000000000000000000000"
CID = "11111111-1111-4111-8111-111111111111"
XID = "22222222-2222-7222-8222-222222222222"
orig, other = f"{P}/orig", f"{P}/other"
for d in (orig, other, f"{P}/home", f"{P}/claude", f"{P}/codex"):
    os.makedirs(d, exist_ok=True)

def dump(path, lines):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write("".join(json.dumps(l) + "\n" for l in lines))

# Claude
with open(f"{P}/claude/.claude.json", "w") as f:
    trust = {"hasTrustDialogAccepted": True, "hasCompletedProjectOnboarding": True}
    json.dump({"hasCompletedOnboarding": True, "theme": "dark",
               "customApiKeyResponses": {"approved": [KEY[-20:]], "rejected": []},
               "projects": {d: trust for d in (orig, other, f"{P}/repo", f"{P}/wt")}}, f)
base = {"isSidechain": False, "userType": "external", "entrypoint": "cli",
        "cwd": orig, "sessionId": CID, "version": "2.1.358"}
slug = re.sub(r"[^a-zA-Z0-9]", "-", orig)
dump(f"{P}/claude/projects/{slug}/{CID}.jsonl", [
    {**base, "type": "user", "uuid": "aaaaaaaa-0000-4000-8000-000000000001",
     "parentUuid": None, "timestamp": "2026-12-20T10:00:00.000Z",
     "message": {"role": "user", "content": "FIXTURE-QUESTION"}},
    {**base, "type": "assistant", "uuid": "aaaaaaaa-0000-4000-8000-000000000002",
     "parentUuid": "aaaaaaaa-0000-4000-8000-000000000001",
     "timestamp": "2026-12-20T10:00:01.000Z",
     "message": {"id": "msg_1", "type": "message", "role": "assistant",
                 "model": "claude-sonnet-5-6",
                 "content": [{"type": "text", "text": "FIXTURE-ANSWER"}],
                 "stop_reason": "end_turn",
                 "usage": {"input_tokens": 1, "output_tokens": 1}}},
])

# Codex
with open(f"{P}/codex/auth.json", "w") as f:
    json.dump({"OPENAI_API_KEY": "sk-dummy"}, f)
with open(f"{P}/codex/config.toml", "w") as f:
    f.write('model_provider = "fake"\ncheck_for_update_on_startup = false\n'
            '[analytics]\nenabled = false\n'
            '[model_providers.fake]\nname = "fake"\nbase_url = "http://127.0.0.1:9/v1"\n'
            'wire_api = "responses"\n'
            f'[projects."{orig}"]\ntrust_level = "trusted"\n'
            f'[projects."{other}"]\ntrust_level = "trusted"\n')
ts = "2026-12-20T10:00:00.000Z"
dump(f"{P}/codex/sessions/2026/12/20/rollout-2026-12-20T10-00-00-{XID}.jsonl", [
    {"timestamp": ts, "type": "session_meta", "payload": {
        "id": XID, "session_id": XID, "timestamp": ts, "cwd": orig,
        "originator": "codex-tui", "cli_version": "0.177.4", "source": "cli",
        "model_provider": "fake"}},
    {"timestamp": ts, "type": "response_item", "payload": {
        "type": "message", "role": "user",
        "content": [{"type": "input_text", "text": "FIXTURE-QUESTION"}]}},
    {"timestamp": ts, "type": "event_msg", "payload": {
        "type": "user_message", "message": "FIXTURE-QUESTION"}},
    {"timestamp": ts, "type": "response_item", "payload": {
        "type": "message", "role": "assistant",
        "content": [{"type": "output_text", "text": "FIXTURE-ANSWER"}]}},
    {"timestamp": ts, "type": "event_msg", "payload": {
        "type": "agent_message", "message": "FIXTURE-ANSWER"}},
])
```

`$S/scripts/run.sh` (starts one harness in a private tmux server with a clean environment):

```bash
#!/usr/bin/env bash
# usage: run.sh P NAME CWD claude|codex ARGS...
set -euo pipefail
P=$1 name=$2 cwd=$3 tool=$4
shift 4
bin=$(command -v "$tool")
node=$(dirname "$(command -v node)")
tmux -L r01 -f /dev/null new-session -d -s "$name" -x 160 -y 45 -c "$cwd" \
  env -i HOME="$P/home" PATH="$node:/usr/bin:/bin" TERM=xterm-256color \
  CLAUDE_CONFIG_DIR="$P/claude" CODEX_HOME="$P/codex" \
  ANTHROPIC_API_KEY=sk-ant-dummy-000000000000000000000000000000 \
  ANTHROPIC_BASE_URL=http://127.0.0.1:9 \
  CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_AUTOUPDATER=1 \
  sh -c '"$0" "$@"; echo "EXIT=$?"; sleep 600' "$bin" "$@"
```

`$S/scripts/wt.sh`:

```bash
#!/usr/bin/env bash
# usage: wt.sh P : a throwaway repo with a worktree, and a Claude conversation started in the worktree.
set -euo pipefail
P=$1
ID=33333333-3333-4333-8333-333333333333
git -c init.defaultBranch=main init -q "$P/repo"
git -C "$P/repo" -c user.name=x -c user.email=x@example.invalid -c commit.gpgsign=false \
  -c core.hooksPath=/dev/null commit -q --allow-empty -m init
git -C "$P/repo" -c core.hooksPath=/dev/null worktree add -q "$P/wt" -b wt
slug() { printf '%s' "$1" | tr -c 'a-zA-Z0-9' '-'; }
dir="$P/claude/projects/$(slug "$P/wt")"
mkdir -p "$dir"
sed -e "s/11111111-1111-4111-8111-111111111111/$ID/g" -e "s#$P/orig#$P/wt#g" \
  "$P/claude/projects/$(slug "$P/orig")/11111111-1111-4111-8111-111111111111.jsonl" >"$dir/$ID.jsonl"
```

`$S/scripts/sweep.py`:

```python
#!/usr/bin/env python3
"""usage: sweep.py P : cleanupPeriodDays=1 plus transcripts that differ in mtime and line timestamps."""
import datetime, json, os, sys, time

P = sys.argv[1]
with open(f"{P}/claude/settings.json", "w") as f:
    json.dump({"cleanupPeriodDays": 1}, f)
now = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z")
old = "2026-01-01T00:00:00.000Z"
cases = {  # name: (old mtime, line timestamp)
    "aaaaaaaa-1111-4111-8111-111111111111": (True, now),   # old file, new lines
    "bbbbbbbb-1111-4111-8111-111111111111": (False, old),  # new file, old lines
    "cccccccc-1111-4111-8111-111111111111": (True, old),   # both old
}
d = f"{P}/claude/projects/-sweep-fixture"
os.makedirs(d, exist_ok=True)
for sid, (old_mtime, ts) in cases.items():
    path = f"{d}/{sid}.jsonl"
    with open(path, "w") as f:
        f.write(json.dumps({"type": "user", "uuid": sid, "parentUuid": None, "sessionId": sid,
                            "cwd": "/sweep/fixture", "timestamp": ts, "isSidechain": False,
                            "message": {"role": "user", "content": "FIXTURE"}}) + "\n")
    if old_mtime:
        t = time.time() - 10 * 86400
        os.utime(path, (t, t))
```

The runs. Wait about 10 seconds after each start, read the screen with
`tmux -L r01 capture-pane -p -t <name>`, and end the private server with `tmux -L r01 kill-server`
before the next group.

```sh
RUN="bash $S/scripts/run.sh $P"
python3 -I $S/scripts/setup.py $P
F=$(echo $P/claude/projects/*orig/$ID.jsonl)

# same folder, then a second process on the same conversation
$RUN c1 $P/orig claude --resume $ID
$RUN x1 $P/orig codex resume $XID --no-daemon
$RUN c2 $P/orig claude --resume $ID
$RUN x2 $P/orig codex resume $XID --no-daemon

# another folder
$RUN c3 $P/other claude --resume $ID
$RUN x3 $P/other codex resume $XID --no-daemon

# folder gone
rmdir $P/orig
$RUN a $P/other claude --resume $F
$RUN b $P/other claude --resume $ID
$RUN e $P/other codex resume $XID --no-daemon     # then send-keys Enter, or Down and Enter
$RUN y $P/other codex resume $XID --no-daemon --cd $P/nothere
$RUN g $P/other codex resume $XID --no-daemon --cd $P/other

# Claude workarounds (after `a`, send-keys -l /exit, then Enter)
mkdir $P/orig && $RUN r $P/orig claude --resume $ID && sleep 10 && rmdir $P/orig
o=$P/claude/projects/$(printf '%s' $P/other | tr -c 'a-zA-Z0-9' '-')
mkdir -p $o && cp $F $o/ && $RUN m $P/other claude --resume $ID

# worktree (use a fresh P)
bash $S/scripts/wt.sh $P
$RUN w1 $P/repo claude --resume 33333333-3333-4333-8333-333333333333
git -C $P/repo worktree remove $P/wt
$RUN w2 $P/repo claude --resume 33333333-3333-4333-8333-333333333333

# compressed and archived (a fresh P each)
R=codex/sessions/2026/12/20/rollout-2026-12-20T10-00-00-$XID.jsonl
zstd -q --rm $P/$R                                    # then resume from $P/orig
mkdir -p $P/codex/archived_sessions && mv $P/$R $P/codex/archived_sessions/   # resume, then Enter

# cleanup sweep (a fresh P): leave the session open for 12 minutes
python3 -I $S/scripts/sweep.py $P
$RUN s $P/orig claude --debug-file $P/debug.log
sleep 720; ls $P/claude/projects/-sweep-fixture

# counts on the real machine, names only
fd -t f -e zst . ~/.codex/sessions ~/.codex/archived_sessions | wc -l
```

The "flags fetch on" run is `run.sh` without `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC`. One run of
`b`, started together with `a`, `e` and `y`, printed `Error: No such file or directory (os error 2)`
instead of "No conversation found". Later tries did not repeat it.
