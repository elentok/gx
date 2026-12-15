# Resume mid turn: does an agent continue correctly after its branch was rebased under it?

Research for map ticket `gx:rebase-mid-implement/11`. Live probe in a throwaway repo, no gx server. Claude Code 2.1.339 (model `haiku`), codex-cli 0.177.4 (default model). Probe run on 2026-12-15 from design commit 5e8ee519d. All paths are repo-relative or scratchpad variables.

## Verdict on claim C6

**C6 "A resumed agent continues mid-turn after its branch was rebased under it": partly confirmed.**

- Confirmed for the mechanics. In every run (Claude: control, A, B, B with `--mixed`; Codex: B) the resumed agent kept the same session id, kept its earlier context, did not redo or revert finished work, and finished the task. No stale-file error appeared.
- Not confirmed for awareness. The agent does not reliably notice the new base. When the resume prompt said so, it only re-read a file when the stop had left an edit in doubt. In variant A it kept using a stale value of a file it had read before the rebase (`name=world`; the base now said `name=mars`) and finished with the stale value.
- So the resume prompt must carry the facts. It must say what changed on the base (changed paths, or a diff stat), and tell the agent to re-read files it relied on. A bare "your branch was rebased" is not enough.
- The staged state (`reset --soft` vs `--mixed`) made no difference to the agent. Both worked; the agent ran no git commands.
- All runs were non-interactive (`claude -p`, `codex exec`). The interactive TUI path was not tested.

## Setup (same for every variant)

- Repo with `main`, a worktree `wt` on branch `ticket`. Files: `config.txt` (`name=world`, `greeting=hello`), `app.txt` (a `header v1` line, 12 filler lines, then `TODO-1`, `TODO-2`, `TODO-3`), `other.txt`.
- Task prompt: read `config.txt`; replace TODO-1..3 in `app.txt` one by one with `DONE-n <name> says <greeting>`; create `summary.txt` with `<name> complete`; no git; one tool call per message.
- Run 1 starts the agent with a known session id and kills it with `SIGTERM` (the saved PID only) right after the first Edit tool result in the stream. At that point `app.txt` holds `DONE-1`, TODO-2 and TODO-3 are open.
- gx step: `git add -A && git commit -m WIP`, move the base, `git rebase main`, `git reset --soft HEAD~1`.
- Resume: `claude -p ... --resume <id>` from the same `wt` path.
- Variant A: the base commit changes `config.txt` (`name=mars`), a file the agent read earlier. Variant B: the base commit changes `app.txt` line 1 (`header v2`), the file the agent edits, in a hunk far from the TODO lines (no conflict).

## Results per variant

| Run | Same session id | Noticed moved base | Redid or reverted work | Finished | Stale Read/Edit error |
|---|---|---|---|---|---|
| Control (no rebase, no WIP commit) | yes | n/a | no | yes | none |
| A (rebase, soft; `config.txt` changed) | yes | no | no | yes, with a stale value | none |
| B (rebase, soft; `app.txt` header changed) | yes | yes (re-read) | no | yes | none |
| B (rebase, mixed) | yes | yes (re-read) | no | yes | none |
| Codex B (rebase, soft) | yes (same thread id) | not mentioned | no | yes | none |

### Control: resume without a rebase

- The init event of the resumed run shows the original session id: `7ac66b3f-...` in both runs.
- The agent did not re-read anything and did `Edit TODO-2`, `Edit TODO-3`, `Write summary.txt`. Final text: "TODO-1 was done before the interruption; TODO-2 and TODO-3 were done after resuming."

### Variant A: base changed a file the agent had read earlier

- Run 1 tools: `Read config.txt`, `Read app.txt`, `Edit app.txt` (killed after that result).
- After the rebase the worktree was `M  app.txt` (staged) with `config.txt` at `name=mars`.
- The resumed run (same id `93eb9a28-...`) made no Read. It ran `Edit TODO-2`, `Edit TODO-3`, `Write summary.txt` and succeeded, although the rebase had rewritten `app.txt` after the agent read it.
- It wrote `world complete` into `summary.txt`. The right value on the new base is `mars`. Its final text still said "The `name` and `greeting` values from `config.txt` are `world` and `hello`", and "I did not re-read `app.txt` after the rebase". It took the rebase message at face value and never looked at the base change.
- This is the real risk: the agent continues with context that the rebase made stale, and nothing in Claude Code stops it.

### Variant B: base changed the file the agent edits (non-conflicting hunk)

- Run 1 was killed with the second Edit already requested but not finished. The resumed agent said: "The TODO-2 edit was interrupted and its outcome is unknown, so I'll check app.txt before continuing." It then ran `Read app.txt` and saw `header v2` plus `DONE-1`, and wrote: "The header now reads "header v2" from the rebase, which I'll leave alone."
- It then edited TODO-2 and TODO-3 once each and created `summary.txt`. `app.txt` ended with the base's `header v2` and all three DONE lines.
- The re-read came from the unclear interrupted edit, not from the rebase message. With a clean stop (as in A) there was no re-read.

### Staged state: `reset --soft` vs `reset --mixed`

- B with `--mixed` (`app.txt` unstaged, ` M app.txt`) behaved the same as B with `--soft` (`M  app.txt`): re-read, noticed `header v2`, finished, no redo. The agent ran no git command, so the index state did not matter to it.
- It matters to gx only after the agent finishes: with `--soft` the final state is `MM app.txt` (staged old edit plus unstaged new edits); with `--mixed` it is ` M app.txt`. The agent said "I haven't committed them." Whatever commits at the end must use `git add -A`.

### Codex (`codex exec` / `codex exec resume`)

- Drive: `codex exec --json --dangerously-bypass-approvals-and-sandbox -C <wt> "<prompt>"`. The first event is `{"type":"thread.started","thread_id":"..."}`. Codex edits files with shell commands (`sed -i ''`, `python3`), not a file edit tool, so there is no `file_change` item to wait for. I killed it when the first completed `command_execution` item whose command held `DONE-1` appeared. A first attempt finished before the kill (Codex does all steps in a few seconds), so the prompt asked for `sleep 8` between edits.
- Resume: `codex exec resume --json --dangerously-bypass-approvals-and-sandbox <thread_id> "<prompt>"` from the worktree directory. `codex exec resume` has no `-C` or `--sandbox` flag (see its `--help`), so the cwd is the process cwd.
- Variant B (rebase, soft): the resumed thread id was the same (`01a279d5-...`). First message: "The first edit completed before the interruption. I'll resume with the first `sleep 8`." It ran `sleep 8`, edit TODO-2, `sleep 8`, edit TODO-3, `printf ... > summary.txt`, and a final `cat app.txt summary.txt`. The output showed `header v2` and three DONE lines. It never mentioned the rebase, and did not redo the first edit.
- Codex stores the session by id, so the thread resumed fine across a rebase. It did not check the base change.

## Caveats

- One sample per variant, a tiny model (`haiku`) for Claude, a tiny task, and no conflicting hunks. A larger session might act differently, for example one that read many files.
- Variant A is one example of staleness. The same would hold for a file the agent read and the base then changed, or a function it relied on. How often it matters depends on the ticket.
- Claude Code's file-changed-since-read check never fired. After the rebase `app.txt` was rewritten (new mtime and new content) and the agent edited it without a fresh Read in A, and the Edit worked. In B the agent re-read first, so B does not test it. I found no Claude Code error text about "file changed since read" in any run (`run2.err` empty). Whether the resume restores that read-state at all was not checked.
- The kill was `SIGTERM` to the `claude -p` process. A gx stop may end the agent another way (a TUI in tmux). The transcript still held the interrupted turn; in B Claude Code treated the unfinished Edit as "interrupted".
- Resume text for the rebased runs was mine, written once. A richer prompt was not tried.
- Cost: each Claude run cost about USD 0.0035; `--max-budget-usd 0.5` was set.
- No doc claim here comes from a doc page. `--resume`, `--session-id`, `--fork-session` come from `claude --help` (2.1.339); `codex exec resume` options from `codex exec resume --help` (0.177.4). `--fork-session` was not used, and the id stayed the same without it.

## Probe commands

Scratchpad variable and scripts. Write each script to `$S/scripts/` with the text below. The throwaway repos are under `$S/probe/<name>/{repo,wt}`.

```sh
export S=/private/tmp/claude-501/s/<session>/scratchpad   # any scratch directory
mkdir -p $S/scripts $S/probe
```

Run order (Claude; `<kind>` is `A` or `B`, `<mode>` is `soft` or `mixed`):

```sh
bash $S/scripts/setup.sh ctrl            # control
bash $S/scripts/run1.sh ctrl             # starts claude -p, kills it after the first Edit result
bash $S/scripts/resume.sh ctrl plain     # control: resume with no rebase and no WIP commit
bash $S/scripts/summ.sh ctrl

bash $S/scripts/setup.sh A
bash $S/scripts/run1.sh A
bash $S/scripts/rebase.sh A A soft       # WIP commit, base commit, rebase, reset --soft
bash $S/scripts/resume.sh A rebased
bash $S/scripts/summ.sh A

bash $S/scripts/setup.sh B               # same as A with: rebase.sh B B soft
bash $S/scripts/setup.sh Bm              # same as A with: rebase.sh Bm B mixed
```

Codex (variant B, soft):

```sh
bash $S/scripts/setup.sh CX
bash $S/scripts/codex_run1.sh CX
bash $S/scripts/rebase.sh CX B soft
bash $S/scripts/codex_resume.sh CX
```

`setup.sh`:

```sh
#!/usr/bin/env bash
# usage: setup.sh <name>   (needs $S)
set -euo pipefail
N=$1
D=$S/probe/$N
rm -rf "$D"
mkdir -p "$D/repo"
cd "$D/repo"
git init -q -b main
git config user.email probe@example.com
git config user.name probe
printf 'name=world\ngreeting=hello\n' > config.txt
{ echo 'header v1'; for i in $(seq 1 12); do echo "filler $i"; done; echo 'TODO-1'; echo 'TODO-2'; echo 'TODO-3'; } > app.txt
printf 'other v1\n' > other.txt
git add -A
git commit -qm init
git worktree add -q -b ticket ../wt
echo "ready $D"
```

`run1.sh`:

```sh
#!/usr/bin/env bash
# usage: run1.sh <name>   (needs $S) -- starts the agent, kills it after the first Edit tool_result
set -uo pipefail
N=$1
D=$S/probe/$N
SID=$(uuidgen | tr 'A-Z' 'a-z')
echo "$SID" > "$D/sid"
PROMPT='Task in this repo (your cwd). Steps, in this order: (1) Read config.txt. (2) In app.txt replace the line TODO-1 with "DONE-1 <name> says <greeting>", using the name and greeting values from config.txt. (3) Same for TODO-2 with "DONE-2 ...". (4) Same for TODO-3 with "DONE-3 ...". (5) Create summary.txt holding the name value from config.txt, a space, and the word complete. Do not run git commands. Make exactly one tool call per message and wait for each result; never call tools in parallel.'
cd "$D/wt"
claude -p "$PROMPT" --session-id "$SID" --model haiku --permission-mode bypassPermissions --output-format stream-json --verbose --max-budget-usd 0.5 --safe-mode > "$D/run1.jsonl" 2> "$D/run1.err" &
PID=$!
echo $PID > "$D/run1.pid"
for i in $(seq 1 300); do
  if ! kill -0 $PID 2>/dev/null; then echo "claude exited before kill"; exit 0; fi
  EID=$(jq -r 'select(.type=="assistant")|.message.content[]?|select(.type=="tool_use" and .name=="Edit")|.id' "$D/run1.jsonl" 2>/dev/null | head -1)
  if [ -n "$EID" ]; then
    if jq -e --arg id "$EID" 'select(.type=="user")|.message.content[]?|select(.type=="tool_result" and .tool_use_id==$id)' "$D/run1.jsonl" >/dev/null 2>&1; then
      kill -TERM $PID
      echo "killed $PID after first Edit result ($EID)"
      exit 0
    fi
  fi
  sleep 0.2
done
kill -TERM $PID
echo "timeout, killed"
```

`rebase.sh`:

```sh
#!/usr/bin/env bash
# usage: rebase.sh <name> <A|B|none> <soft|mixed>   (needs $S)
# gx step: WIP commit, move base, rebase, reset
set -euo pipefail
N=$1; KIND=$2; MODE=$3
D=$S/probe/$N
cd "$D/wt"
git add -A
git commit -qm 'WIP'
if [ "$KIND" = none ]; then
  git reset --$MODE HEAD~1
  git status --short
  exit 0
fi
cd "$D/repo"
if [ "$KIND" = A ]; then
  printf 'name=mars\ngreeting=hello\n' > config.txt
  git commit -qam 'base: change config.txt'
else
  { echo 'header v2'; for i in $(seq 1 12); do echo "filler $i"; done; echo 'TODO-1'; echo 'TODO-2'; echo 'TODO-3'; } > app.txt
  git commit -qam 'base: change app.txt header'
fi
cd "$D/wt"
git rebase main
git reset --$MODE HEAD~1
git status --short
git log --oneline
```

`resume.sh`:

```sh
#!/usr/bin/env bash
# usage: resume.sh <name> <rebased|plain>   (needs $S)
set -uo pipefail
N=$1; KIND=$2
D=$S/probe/$N
SID=$(cat "$D/sid")
if [ "$KIND" = rebased ]; then
  P='Message from gx: your branch was rebased onto a moved base branch while you were stopped. Your uncommitted edits were saved as a WIP commit, the branch was rebased, and the WIP commit was undone with git reset, so your edits are back as uncommitted changes in the working tree. Continue the task where you left off. Do not redo finished work.'
else
  P='Message from gx: you were stopped and are being resumed. Continue the task where you left off. Do not redo finished work.'
fi
cd "$D/wt"
claude -p "$P" --resume "$SID" --model haiku --permission-mode bypassPermissions --output-format stream-json --verbose --max-budget-usd 0.5 --safe-mode > "$D/run2.jsonl" 2> "$D/run2.err"
echo "exit $?"
```

`summ.sh`:

```sh
#!/usr/bin/env bash
# usage: summ.sh <name>  (needs $S) -- prints init session id, tool calls and errors of run2, final files
D=$S/probe/$1
echo "sid file: $(cat $D/sid)"
echo "--- run2 init session ids:"
jq -r 'select(.type=="system" and .subtype=="init")|.session_id' "$D/run2.jsonl"
echo "--- run2 events:"
jq -c 'select(.type=="assistant")|.message.content[]?|if .type=="tool_use" then {tool:.name,in:.input} elif .type=="text" then {text:.text} else empty end' "$D/run2.jsonl"
echo "--- run2 tool errors:"
jq -c 'select(.type=="user")|.message.content[]?|select(.type=="tool_result")|{err:.is_error,c:(.content|tostring|.[0:300])}' "$D/run2.jsonl"
echo "--- result:"
jq -c 'select(.type=="result")|{subtype,is_error,session_id,num_turns,total_cost_usd}' "$D/run2.jsonl"
echo "--- files:"
cd "$D/wt"
git status --short
tail -4 app.txt
cat summary.txt 2>&1
cat config.txt
```

`codex_run1.sh`:

```sh
#!/usr/bin/env bash
# usage: codex_run1.sh <name>   (needs $S) -- start codex, kill it after the first completed edit command
set -uo pipefail
N=$1
D=$S/probe/$N
PROMPT='Task in this repo (your cwd). Steps, in this order: (1) Read config.txt. (2) In app.txt replace the line TODO-1 with "DONE-1 <name> says <greeting>", using the name and greeting values from config.txt. Then run `sleep 8` as its own command. (3) Same for TODO-2 with "DONE-2 ...", then `sleep 8` again. (4) Same for TODO-3 with "DONE-3 ...". (5) Create summary.txt holding the name value from config.txt, a space, and the word complete. Do not run git commands. Do each edit as its own separate command, one at a time, and do not batch the edits.'
cd "$D/wt"
codex exec --json --dangerously-bypass-approvals-and-sandbox -C "$D/wt" "$PROMPT" > "$D/run1.jsonl" 2> "$D/run1.err" < /dev/null &
PID=$!
echo $PID > "$D/run1.pid"
for i in $(seq 1 600); do
  if ! kill -0 $PID 2>/dev/null; then echo "codex exited before kill"; exit 0; fi
  if rg -q '"type":"item.completed","item":\{"id":"item_[0-9]+","type":"command_execution","command":".*DONE-1.*"exit_code":0' "$D/run1.jsonl" 2>/dev/null; then
    kill -TERM $PID
    echo "killed $PID after first edit command"
    exit 0
  fi
  sleep 0.1
done
kill -TERM $PID
echo "timeout, killed"
```

`codex_resume.sh`:

```sh
#!/usr/bin/env bash
# usage: codex_resume.sh <name>   (needs $S) -- cwd is the same worktree; codex exec resume has no -C flag
set -uo pipefail
N=$1
D=$S/probe/$N
SID=$(jq -r 'select(.type=="thread.started").thread_id' "$D/run1.jsonl")
P='Message from gx: your branch was rebased onto a moved base branch while you were stopped. Your uncommitted edits were saved as a WIP commit, the branch was rebased, and the WIP commit was undone with git reset, so your edits are back as uncommitted changes in the working tree. Continue the task where you left off. Do not redo finished work.'
cd "$D/wt"
codex exec resume --json --dangerously-bypass-approvals-and-sandbox "$SID" "$P" > "$D/run2.jsonl" 2> "$D/run2.err" < /dev/null
echo "exit $?"
```
