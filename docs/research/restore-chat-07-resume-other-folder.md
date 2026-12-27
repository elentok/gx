# Restore chat 07: resume from another folder

Ticket: `gx:restore-chat/07`. Researched 2026-12-27 with Claude Code 2.1.358 and Codex CLI 0.177.4.
gx code read at commit `7ba7f8c22`.

Folder A is where the conversation started. Folder B is another folder. Both were empty, outside
any git repository.

Usage: 6 short prompts (4 Claude Haiku, 2 Codex `gpt-6.2-sol`). One more than the ticket's list:
Claude by id with folder A removed. All conversations were new throwaway ones.

## Short answer

**Yes, both continue from another folder.** Same id, same file, and the new lines carry folder B.

| Run from folder B | Continued | File that got the new lines | Id | Folder on new lines |
| --- | --- | --- | --- | --- |
| `claude -p --resume <id>` | yes | the original, under A's project folder | same | B |
| `claude -p --resume <path.jsonl>` | yes | the same original file | same | B |
| `claude -p --resume <id>`, A removed | yes | the same original file | same | B |
| `codex exec -C B resume <id>` | yes | the original rollout | same | B (`turn_context`); `session_meta` stays A |

- No new conversation file appeared for Claude or for Codex. Under B's Claude project folder there
  is only an empty `memory/` folder.
- Claude also records the move: an `environment` attachment with
  `"changes":[{"field":"workingDirectory","from":"<A>"}]`.
- Codex writes new `thread_settings_applied` lines with `cwd` and workspace roots set to B.

**This corrects `gx:restore-chat/01`.** That run said `claude --resume <id>` fails from an unrelated
folder. It used hand-made transcripts. With a real transcript it works, as the docs say (`sessions`,
"Resume by session ID or name"): first the current project and its worktrees, then every other
project. The second step works only when **exactly one** other project holds a transcript with
messages for that id, so a copied duplicate gives "not found". Why the hand-made file was not found
is unknown.

## Can gx read the new messages

### Claude

- **Chat view: yes.** `ClaudeTranscript` first tries `<projects>/<slug(meta.Dir)>/<id>.jsonl`, then
  searches every project folder by id and accepts exactly one match
  (`server/sessions/chat/transcripts.go:117-132`; `transcript/transcript.go:51`, `:115`).
- The file stays under **A's** slug even when the conversation now runs in B. So code that builds the
  exact path from the new folder, with no fallback, would find nothing if `meta.Dir` became B:
  - token polling (`server/limits/tokenpoll.go:430`; `:161` for iterations),
  - ralph-loop transcript reads (`ralphloop/deps/deps.go:495`),
  - report metrics (`ralphloop/metrics/report_metrics.go:71`),
  - `Registry.TranscriptPath` (`server/projects/env.go:90`), grill recount
    (`grillround/recount.go:41`).
- These do have a fallback: `agentlog/lookup.go:125` (`transcript.Resolve`),
  `transcript/transcript.go:386`, `transcript.Locator` (`:145-175`, used by
  `nativerunner/pty_launch.go:151`), and `server/harness/harnessresolve.go:240-248` (not for an old
  run).
- **History browser:** a conversation is listed under the project folder that holds the file, and the
  project's folder is read from the first line with a `cwd` (`claudehistory/projects.go:72`,
  `:113-144`). So it stays listed under A.

### Codex

- **Chat view: yes.** The rollout is found by id, not by folder (`codexsession/chat.go:32-40`,
  `server/sessions/chat/transcripts.go:90-99`).
- **Folder-checked readers: no, for folder B.** They accept a rollout only when `session_meta.cwd`
  matches the folder asked for (`codexsession/session.go:235-236`, `codexsession/scan.go:46-56`).
  After the resume that line still says A. Asked with B, identity, stats, usage and compaction reads
  return nothing.
- **gx itself would refuse this resume today.** `resumeRefusal` calls
  `CodexRolloutExists(meta.Dir, id)` (`server/sessions/sessionresume.go:106`,
  `server/sched/launch.go:360-368`). With `meta.Dir` = B it answers "no Codex rollout for
  conversation". `sessionresume.go:96` also refuses when `meta.Dir` does not exist.

## What one-shot mode cannot prove

`-p` and `exec` show no screen. gx runs the interactive TUI: `claude --resume <id>`
(`harness/claude.go:26`) and `codex resume <id> --cd <dir>` (`harness/codex.go:163-165`), with
`cmd.Dir = meta.Dir` (`server/sessions/sessions.go:417`).

### Claude interactive screen

- **Checked with no prompt:** the real transcript, copied into a throwaway config folder, then
  `claude --resume <id>` in folder B. It opened the conversation at once, with no question, both with
  folder A present and with A removed. No message was sent, so where the TUI writes the next message
  was not observed.
- **Trust dialog:** `-p` skips it (`claude --help`, `--print`). The probe had marked folder B as
  trusted, so a TUI in a new folder can ask first.
- **Picker:** `claude --resume` with no id shows the current worktree by default (`Ctrl+A` for all
  projects), and leaves out `-p` sessions (`sessions`, "Where the session picker looks"). Choosing a
  conversation of an unrelated project copies a `cd` command to the clipboard instead of resuming;
  if that project folder is gone, it resumes in the current folder ("Sessions in other worktrees and
  projects"). gx passes an id, so it does not see the picker.
- **Other dialogs:** a long conversation resumed after a long break can show "Resume this
  conversation?" (`sessions`). It is about usage, not the folder.
- These doc pages also describe versions newer than 2.1.358.

### Codex interactive screen

- With no `--cd`, and a current folder that differs from the recorded one, the TUI asks which folder
  to use (`codex-rs/tui/src/session_resume.rs`, `resolve_cwd_for_resume_or_fork`, tag
  `rust-v0.177.4`; seen on screen in `gx:restore-chat/01`).
- With `--cd` it does not ask (same file, `effective_resume_cwd_mode`). gx always passes `--cd`.
- The picker (`codex resume` with no id) filters by folder unless `--all`, and hides `exec` sessions
  unless `--include-non-interactive` (`codex resume --help`).
- `codex exec` in a folder outside git needs `--skip-git-repo-check`. The TUI trust prompt for a new
  folder was not checked here.

## Documented interfaces for resuming elsewhere

- Claude: `claude --resume <id>` from any directory, and `claude --resume <absolute transcript path>`
  (`https://code.claude.com/docs/en/sessions`). `/cd` inside a session moves it to the new folder's
  project storage (same page). That was not tested.
- Codex: `codex exec resume <id>` reuses the saved folder; pass `-C` **before** `resume` to change it
  (`https://learn.chatgpt.com/docs/non-interactive-mode`, "Resume a non-interactive session").
  `codex resume <id> --cd <dir>` for the TUI (`codex resume --help`).
- Provider terms were not reviewed: these are the tools' own documented resume commands, run on own
  conversations.

## What this means for the restore design

- Restoring a chat into another folder works in both harnesses. No file copy is needed.
- **Claude:** pass the id. The transcript path also works and does not depend on the "exactly one
  project" rule. gx's exact-path readers need the by-id fallback if `meta.Dir` changes.
- **Codex:** gx's folder check must accept the original `session_meta.cwd` (or check by id only),
  both for the resume and for stats.
- The memory folder follows the launch folder (B got its own `memory/`). That the chat then reads
  B's memory and project instructions is an inference, not tested.

## Open questions

- Codex `exec` or TUI resume **without** `-C` when folder A is gone, with a real prompt: not tested.
- Claude resume by id when the other folder is a git worktree of the same repository: not tested
  here.
- Where the Claude TUI writes the next message after a resume from B: not observed (`-p` wrote to the
  original file).

## Probe commands

Set these first. `S` is an empty scratch folder outside any git repository, given as a real path.
`P` is `$S` turned into a Claude slug (every non-alphanumeric character becomes `-`).

```sh
S=/path/to/scratch
P=$(printf '%s' "$S" | tr -c 'a-zA-Z0-9' '-')
C=~/.claude/projects
mkdir -p $S/a $S/b
CL='env -u CLAUDECODE -u CLAUDE_CODE_ENTRYPOINT -u CLAUDE_CODE_CHILD_SESSION -u CLAUDE_CODE_SESSION_ID claude -p --model haiku --output-format json'
```

The `env -u` part drops the markers of the Claude session that ran the probe.

Claude (`ID` is `session_id` from the first reply):

```sh
cd $S/a && $CL "Reply with OK" </dev/null
cd $S/b && $CL --resume $ID "Reply with OK" </dev/null
cd $S/b && $CL --resume $C/$P-a/$ID.jsonl "Reply with OK" </dev/null
rmdir $S/a
cd $S/b && $CL --resume $ID "Reply with OK" </dev/null
```

After each run:

```sh
fd -H -t f . $C/$P-a $C/$P-b
jq -rc 'select(.type=="user" or .type=="assistant") | [input_line_number, .type, .sessionId, .cwd, .timestamp] | @tsv' $C/$P-a/$ID.jsonl
jq -rc 'select(.attachment.type=="environment") | .attachment | tostring' $C/$P-a/$ID.jsonl
```

Codex (`XID` is `thread_id` from the first reply):

```sh
mkdir -p $S/a
cd $S/a && codex exec --skip-git-repo-check --json "Reply with OK" </dev/null
cd $S/a && codex exec --skip-git-repo-check --json -C $S/b resume $XID "Reply with OK" </dev/null
fd $XID ~/.codex
jq -rc '[input_line_number, .type, .payload.type, .payload.id, .payload.cwd, .timestamp] | @tsv' <the rollout file>
jq -rc 'select(.type=="turn_context") | [.payload.model, .payload.cwd] | @tsv' <the rollout file>
```

Claude interactive screen (no prompt, throwaway config, dead model address):

```sh
mkdir -p $S/tui/home $S/tui/claude/projects/$P-a
cp $C/$P-a/$ID.jsonl $S/tui/claude/projects/$P-a/
```

`$S/tui/claude/.claude.json` (replace `<S>`):

```json
{"hasCompletedOnboarding": true, "theme": "dark",
 "customApiKeyResponses": {"approved": ["00000000000000000000"], "rejected": []},
 "projects": {"<S>/b": {"hasTrustDialogAccepted": true, "hasCompletedProjectOnboarding": true}}}
```

`$S/scripts/tui.sh`:

```bash
#!/usr/bin/env bash
# usage: tui.sh S NAME RESUME_ARG : interactive Claude in folder b, isolated home, dead model address.
set -euo pipefail
S=$1 name=$2 arg=$3
P=$S/tui
tmux -L r07 -f /dev/null new-session -d -s "$name" -x 160 -y 45 -c "$S/b" \
  env -i HOME="$P/home" PATH=/usr/bin:/bin TERM=xterm-256color \
  CLAUDE_CONFIG_DIR="$P/claude" \
  ANTHROPIC_API_KEY=sk-ant-dummy-000000000000000000000000000000 \
  ANTHROPIC_BASE_URL=http://127.0.0.1:9 \
  CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_AUTOUPDATER=1 \
  sh -c '"$0" "$@"; echo "EXIT=$?"; sleep 120' "$(command -v claude)" --resume "$arg"
```

Run it with folder `a` present, then removed:

```sh
mkdir -p $S/a
bash $S/scripts/tui.sh $S t1 $ID
sleep 10; tmux -L r07 capture-pane -p -t t1
tmux -L r07 kill-server          # the probe's own private server
rmdir $S/a
bash $S/scripts/tui.sh $S t2 $ID
sleep 10; tmux -L r07 capture-pane -p -t t2
tmux -L r07 kill-server
```
