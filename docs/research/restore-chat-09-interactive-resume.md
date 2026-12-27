# Restore chat 09: interactive resume and unarchive

Ticket: `gx:restore-chat/09`. Researched 2026-12-27 with Claude Code 2.1.358 and Codex CLI 0.177.4.
gx code read at commit `601947ae2`.

Folder A is where the conversation started. Folder B is another folder. In Part 1 both were empty,
outside any git repository.

Usage: 5 short prompts (2 Claude Haiku, 3 Codex `gpt-6-luna`): one to start per harness, one after
the Claude resume, and one after each of two Codex resumes (with and without the shared daemon).
Part 2 sent no prompt.

## Short answer

- **Claude, interactive, from B:** the new lines went to the **original** file under A's project
  folder. Same id. No second file. It asked **"Trust this folder?"** first.
- **Codex, interactive, from B with `--cd B --no-daemon`** (as gx runs it): the new lines went to
  the **original** rollout. Same id. No second rollout. No daemon started. It asked **no question**
  (B is outside git; a new git repository does ask). A first run without `--no-daemon` wrote the
  same file.
- **`codex unarchive <id>`:** yes. It moves the file back to `sessions/YYYY/MM/DD/`, plain or
  compressed, exit 0. `codex resume <id> --cd <dir>` then opens it with no question.
- **Unknown id, or not archived:** both print `Error: failed to unarchive session` and exit 1.

## Part 1: Claude

Start: `claude -p --model haiku` in A. Resume: `claude --resume <id> --model haiku
--permission-mode auto` in B, in a private tmux terminal. One prompt, then `/exit`.

The first screen (default choice is "No, exit"):

```text
 Trust this folder?
 <S>/b
 Files here can run code without asking. Learn more
 ❯ No, exit
   Yes, I trust this folder
```

After "Yes" the old messages showed, with no other question.

Message lines of the one file, `~/.claude/projects/<slug of A>/<id>.jsonl`
(line, type, folder, entrypoint):

```text
5   user       <S>/a  sdk-cli
34  assistant  <S>/a  sdk-cli
43  user       <S>/b  cli
68  assistant  <S>/b  cli
69  assistant  <S>/b  cli
```

- `fd -H <id> ~/.claude` found one file, before and after.
- Line 45 is an `environment` attachment with
  `"changes":[{"field":"workingDirectory","from":"<S>/a"...`.
- Trust was saved as `projects["<S>/b"].hasTrustDialogAccepted = true` in the real
  `~/.claude.json`. The probe removed it afterwards with `claude purge`.
- The result matches the one-shot result in `gx:restore-chat/07`, so the run with A removed was not
  repeated, as the ticket says.

gx answers this dialog itself only for a worktree it made or a scratch workspace
(`trustFlag`, `server/sessions/sessions.go:409`). Otherwise the person sees it.

## Part 1: Codex

Start: `codex exec -m gpt-6-luna` in A. Resume: `codex resume <id> --cd <S>/b --no-daemon
-m gpt-6-luna` in B. One prompt, then `/quit`. This run came second, on the same conversation, after
the run without `--no-daemon` (see [The Codex daemon](#the-codex-daemon)).

No question before the chat opened. A warning about one MCP server of this machine failing to start
was in the footer; it is not about the folder. `pgrep` found no daemon while the screen was open or
after it closed.

Lines this run added to the one rollout (it had 35 lines before):

```text
36  event_msg thread_settings_applied
41  turn_context   <S>/b   gpt-6-luna
48  event_msg task_complete
```

`fd -H <id> ~/.codex` found only that rollout afterwards, and `config.toml` had the same checksum.

The first run, without `--no-daemon`, asked no question either.

Lines of the one rollout, `~/.codex/sessions/2026/12/27/rollout-<time>-<id>.jsonl`, after that
first run (line, type, folder):

```text
1   session_meta   <S>/a
10  turn_context   <S>/a
19  event_msg thread_settings_applied      (first line added by the resume)
28  turn_context   <S>/b
35  event_msg task_complete
```

- `fd -H <id> ~/.codex` found one rollout. It also found a shell snapshot and a writer lock named
  after the id. Neither is a conversation file.
- `session_meta.cwd` stays A, as in `gx:restore-chat/07`.
- `~/.codex/config.toml` had the same checksum before and after: nothing about trust was saved.

### Why there was no trust question, and when there is one

- In 0.177.4 the check returns "no question" for a folder with no saved trust level that is outside
  any project: `trust_level.is_none() && projectless`
  (`codex-rs/tui/src/config_update.rs:372-382`, tag `rust-v0.177.4`, function
  `read_remote_project_trust`). The resume path calls it through `check_directory_trust`
  (`codex-rs/tui/src/lib.rs:2000-2030`).
- Probe (throwaway home, no prompt): `resume <id> --cd <new git repository>` **does ask**:
  "Folder access ... Trust this folder?" with `1. Trust and continue` and
  `2. Back to Agent Command Center`. Quitting saved nothing.
- Probe (same home): with the repository marked trusted, resume into a **new git worktree** of it
  asked nothing.

## Part 2: codex unarchive

Throwaway `CODEX_HOME`, hand-made rollouts, dead model address. The rollouts were archived with
`codex archive <id>`. For the compressed case the archived file was then compressed with `zstd`, so
it stands in for Codex's own compression worker.

| Case | Exit | Output | File afterwards |
| --- | --- | --- | --- |
| Archived `.jsonl` | 0 | `Unarchived session <id>.` | `sessions/2026/12/20/rollout-...<id>.jsonl` |
| Archived `.jsonl.zst` | 0 | `Unarchived session <id>.` | `sessions/2026/12/20/rollout-...<id>.jsonl.zst` (stays compressed) |
| Id that does not exist | 1 | `Error: failed to unarchive session` (stderr) | no change |
| Id that is not archived | 1 | `Error: failed to unarchive session` | stays in `sessions/` |

- `codex resume <id> --cd <dir> --no-daemon` then opened both unarchived chats with no question,
  showing the old messages. Opening the compressed one turned it back into `.jsonl`.
- `archived_sessions/` is flat; unarchive put each file back in the date folder it started in.
- The exit code and message do not tell "no such id" from "not archived". gx must look at the files
  to know which it is.

## The Codex daemon

- gx's real Codex resume is `codex resume <id> --cd <dir>` **plus** gx's launch flags, which include
  `--no-daemon` (`harness/codex.go:162-167`, `:412`; `server/sessions/sessions.go:374`, `:385`,
  `:444`). The ticket names the command without them.
- The first Part 1 run left out `--no-daemon`. It started the shared daemon, version 0.180.0, while
  the CLI is 0.177.4 (`codex app-server daemon version`). So the daemon wrote those lines. The probe
  stopped it afterwards.
- The second run passed `--no-daemon`, started no daemon, and wrote to the same original rollout.
- So anyone running the bare command by hand can start a background daemon of another version. gx
  does not.

## What this means for the restore design

- A Claude chat restored into another folder keeps one transcript, under the old folder's slug. The
  by-id fallback listed in `gx:restore-chat/07` is needed wherever gx builds the path from the
  folder.
- A Claude restore into a folder that is not yet trusted shows a dialog whose default is
  "No, exit".
- A Codex restore can run `codex unarchive <id>` first; the resume then needs no answer about the
  archive. Treat exit 1 as "look at the files", not as "gone".
- A Codex restore into a new worktree of a trusted repository asks nothing.

## Open questions

- Claude trust for a new git worktree of a trusted repository: not tested.
- `codex unarchive` of a rollout that Codex's own worker compressed, with a SQLite history from real
  use: not tested (the probe compressed by hand).

## Probe commands

`S` is an empty scratch folder outside any git repository, given as a real path. `T` is a private
tmux socket name.

```sh
S=/path/to/scratch
T=gx-probe-09
mkdir -p $S/a $S/b $S/scripts
```

`$S/scripts/in.sh` (drops the markers of the agent session that runs the probe):

```bash
#!/usr/bin/env bash
# usage: in.sh DIR CMD ARGS... : run CMD in DIR without the markers of the calling agent session.
set -euo pipefail
dir=$1
shift
for v in $(compgen -e); do
  case $v in
    CLAUDE* | CODEX_THREAD* | CODEX_SESSION* | GX_* | AI_AGENT) unset "$v" ;;
  esac
done
cd "$dir"
exec "$@"
```

Part 1, Claude (real login; `ID` is `session_id` from the first reply):

```sh
bash $S/scripts/in.sh $S/a claude -p --model haiku --output-format json "Reply with OK" </dev/null
bash $S/scripts/in.sh $S/b tmux -L $T -f /dev/null new-session -d -s c -x 160 -y 45 -c $S/b \
  sh -c "claude --resume $ID --model haiku --permission-mode auto; echo EXIT=\$?; sleep 900"
tmux -L $T capture-pane -p -t c                 # the trust question
tmux -L $T send-keys -t c Down; tmux -L $T send-keys -t c Enter
tmux -L $T send-keys -t c -l "Reply with OK again"; tmux -L $T send-keys -t c Enter
tmux -L $T send-keys -t c -l "/exit"; tmux -L $T send-keys -t c Enter
fd -H $ID ~/.claude
jq -rc 'select(.type=="user" or .type=="assistant") | [input_line_number, .type, .sessionId, .cwd, .entrypoint, .timestamp] | @tsv' <the file>
jq -rc 'select(.attachment.type=="environment") | [input_line_number, (.attachment|tostring)] | @tsv' <the file>
claude purge --dry-run $S/b
claude purge -y $S/b
claude purge -y $S/a
```

Wait several seconds between the `send-keys` calls and capture the screen after each.

Part 1, Codex (real login; `XID` is `thread_id` from the first reply):

```sh
bash $S/scripts/in.sh $S/a codex exec --skip-git-repo-check --json -m gpt-6-luna "Reply with OK" </dev/null
shasum -a 256 ~/.codex/config.toml
bash $S/scripts/in.sh $S/b tmux -L $T -f /dev/null new-session -d -s x -x 160 -y 45 -c $S/b \
  sh -c "codex resume $XID --cd $S/b -m gpt-6-luna; echo EXIT=\$?; sleep 900"
tmux -L $T capture-pane -p -t x
tmux -L $T send-keys -t x -l "Reply with OK again"; tmux -L $T send-keys -t x Enter
tmux -L $T send-keys -t x -l "/quit"; tmux -L $T send-keys -t x Enter
fd -H $XID ~/.codex
jq -rc '[input_line_number, .type, .payload.type, .payload.cwd, .payload.model, .timestamp] | @tsv' <the rollout>
shasum -a 256 ~/.codex/config.toml
codex app-server daemon version
codex app-server daemon stop     # only when the probe started it; then kill the leftover update-loop by its PID

# second run, as gx does it
bash $S/scripts/in.sh $S/b tmux -L $T -f /dev/null new-session -d -s n -x 160 -y 45 -c $S/b \
  sh -c "codex resume $XID --cd $S/b --no-daemon -m gpt-6-luna; echo EXIT=\$?; sleep 900"
tmux -L $T capture-pane -p -t n
pgrep -fl 'app-server-daemon|codex app-server'
tmux -L $T send-keys -t n -l "Reply with OK a third time"; tmux -L $T send-keys -t n Enter
tmux -L $T send-keys -t n -l "/quit"; tmux -L $T send-keys -t n Enter
jq -rc 'select(input_line_number > 35) | [input_line_number, .type, .payload.type, .payload.cwd, .payload.model, .timestamp] | @tsv' <the rollout>
fd -H $XID ~/.codex

# cleanup: only the id the probe's own `codex exec` printed
jq -rc 'select(.type=="session_meta") | [.payload.id, .payload.cwd, .payload.originator] | @tsv' <the rollout>
codex delete --force $XID
```

Part 2. `$S/scripts/setup.py`:

```python
#!/usr/bin/env python3
"""Make a throwaway Codex home with hand-made rollouts.

usage: setup.py P   (P is an empty scratch folder, given as a real path)
"""
import json, os, sys

P = sys.argv[1]
orig = f"{P}/orig"
for d in (orig, f"{P}/home", f"{P}/codex", f"{P}/repo"):
    os.makedirs(d, exist_ok=True)

with open(f"{P}/codex/auth.json", "w") as f:
    json.dump({"OPENAI_API_KEY": "sk-dummy"}, f)
with open(f"{P}/codex/config.toml", "w") as f:
    f.write('model_provider = "fake"\ncheck_for_update_on_startup = false\n'
            '[analytics]\nenabled = false\n'
            '[model_providers.fake]\nname = "fake"\nbase_url = "http://127.0.0.1:9/v1"\n'
            'wire_api = "responses"\n')

ts = "2026-12-20T10:00:00.000Z"
# 1 = plain, 2 = compressed, 3 = never archived
for n in (1, 2, 3):
    xid = f"{n}{n}{n}{n}{n}{n}{n}{n}-2222-7222-8222-222222222222"
    lines = [
        {"timestamp": ts, "type": "session_meta", "payload": {
            "id": xid, "session_id": xid, "timestamp": ts, "cwd": orig,
            "originator": "codex-tui", "cli_version": "0.177.4", "source": "cli",
            "model_provider": "fake"}},
        {"timestamp": ts, "type": "response_item", "payload": {
            "type": "message", "role": "user",
            "content": [{"type": "input_text", "text": f"FIXTURE-QUESTION-{n}"}]}},
        {"timestamp": ts, "type": "event_msg", "payload": {
            "type": "user_message", "message": f"FIXTURE-QUESTION-{n}"}},
        {"timestamp": ts, "type": "response_item", "payload": {
            "type": "message", "role": "assistant",
            "content": [{"type": "output_text", "text": f"FIXTURE-ANSWER-{n}"}]}},
        {"timestamp": ts, "type": "event_msg", "payload": {
            "type": "agent_message", "message": f"FIXTURE-ANSWER-{n}"}},
    ]
    path = f"{P}/codex/sessions/2026/12/20/rollout-2026-12-20T10-00-00-{xid}.jsonl"
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write("".join(json.dumps(l) + "\n" for l in lines))
```

`$S/scripts/cx.sh`:

```bash
#!/usr/bin/env bash
# usage: cx.sh P CWD ARGS... : run codex in CWD with the throwaway home and a clean environment.
set -euo pipefail
P=$1 cwd=$2
shift 2
bin=$(command -v codex)
node=$(dirname "$(command -v node)")
cd "$cwd"
exec env -i HOME="$P/home" PATH="$node:/usr/bin:/bin" TERM=xterm-256color CODEX_HOME="$P/codex" "$bin" "$@"
```

The runs:

```sh
P=$S/p2
I1=11111111-2222-7222-8222-222222222222
I2=22222222-2222-7222-8222-222222222222
I3=33333333-2222-7222-8222-222222222222
CX="bash $S/scripts/cx.sh $P"
A=$P/codex/archived_sessions/rollout-2026-12-20T10-00-00
python3 -I $S/scripts/setup.py $P
$CX $P/orig archive $I1
$CX $P/orig archive $I2
zstd -q --rm $A-$I2.jsonl
$CX $P/orig unarchive $I1; echo EXIT=$?
$CX $P/orig unarchive $I2; echo EXIT=$?
$CX $P/orig unarchive 99999999-2222-7222-8222-222222222222; echo EXIT=$?
$CX $P/orig unarchive $I3; echo EXIT=$?
$CX $P/orig unarchive $I3 2>/dev/null; echo EXIT=$?
fd -t f rollout $P/codex

# screens: one tmux session per line, then capture-pane
RUN() { tmux -L $T -f /dev/null new-session -d -s $1 -x 160 -y 45 \
  sh -c "bash $S/scripts/cx.sh $P $2 resume $3 --cd $2 --no-daemon; echo EXIT=\$?; sleep 600"; }
RUN u1 $P/orig $I1
RUN u2 $P/orig $I2

# trust: a new git repository, then a worktree of it once trusted
git -c init.defaultBranch=main -c core.hooksPath=/dev/null init -q $P/repo
git -C $P/repo -c user.name=x -c user.email=x@example.invalid -c commit.gpgsign=false \
  -c core.hooksPath=/dev/null commit -q --allow-empty -m init
RUN t1 $P/repo $I3              # asks; quit with: tmux -L $T send-keys -t t1 C-c
git -C $P/repo -c core.hooksPath=/dev/null worktree add -q $P/wt -b wt
# add to $P/codex/config.toml:   [projects."<P>/repo"]  trust_level = "trusted"
RUN w1 $P/wt $I3                # asks nothing
tmux -L $T kill-server
```
