# Can Claude and Codex read an uploaded file by its path

Research for ticket `gx:upload-files/03` (map `gx:upload-files`). Run on 2026-12-28, macOS.

- Claude Code **2.1.358**, model `haiku` (Haiku 5.5). codex-cli **0.177.4**, model `gpt-6-luna`, medium effort.
- gx source at commit `7f080ecd2`.
- **Observed** = real run. **Source** = read in gx code. **Docs** = official docs. **Unknown** = not settled.
- Earlier related work: `research/webui-paste-image-agent-paths`, file `docs/research/webui-paste-image-agent-paths.md` (images only).

## Answer in short

- **Claude, default gx mode (`auto`):** reads a file outside the working folder with no question. `manual` and `acceptEdits` ask; `additionalDirectories` removes that question for the Read tool.
- **Codex:** reads it with no question. Its sandbox limits writes, not reads.
- **Pasting a non-image path does nothing special** in either tool. It stays plain text. gx's image paste loop also glues several paths together with no separator.
- **A path written in the prompt text works** in both tools, with spaces too.
- **`@` changes Claude only.** It inlines text files, attaches a PDF by reference, and silently does nothing for a zip or an unquoted path with a space. Codex keeps `@` as plain text.
- **Suggested hand-off:** write each path in the prompt text, on its own line, with no `@`, and keep files out of `Target.Images`.

## How gx launches the agents

- Claude: `--permission-mode auto` is added unless the args already hold the flag (`harness/claude.go` `claudeCommand`). So a person's `agents.claude-args` can launch another mode (**Source**). A person can also switch with Shift+Tab inside a session.
- Loop, headless and PTY-runner agents use `auto` (`ralphloop/agent/agentargs`, `nativerunner`). The Claude Judge uses `dontAsk` (`ralphloop/agent/judgeargs`); it gets no uploads.
- gx adds `permissions.additionalDirectories` only for the configured `agents.writable-directories` (`harness/directories.go`). It was empty here, so the launched argv had none (**Observed** in `ps`).
- Codex: one shape, `--approve-for-me`, network on, `writable_roots`, hooks, `--no-daemon` (`harness/codex.go` `CodexArgs`). The rollout showed `sandbox_policy.type: workspace-write`, `approval_policy: on-request`, `approvals_reviewer: auto_review` (**Observed**). The session folder itself is not a writable root.
- The plain-chat cases below ran in real sessions of an isolated scratch server built from this checkout. The upload folder was `<DataDir>/sessions/<id>/files/`, under `~/.cache`, outside the working folder.

## 1. Permission questions

### Claude

Each row is one interactive session, outside folder, one file. These sessions were launched directly (tmux) with `--permission-mode`, `--model haiku` and a `--settings` JSON like gx's, without gx's hooks and appended system prompt. All **Observed**.

| Mode | Read tool, no grant | Read tool, folder in `additionalDirectories` |
|---|---|---|
| `auto` (gx default; also run in a real gx session) | read, no question | not run (nothing to remove) |
| `manual` | **asks** "Read file ... Yes / Yes, allow reading from `<dir>` during this session / No" | read, no question |
| `acceptEdits` | **asks**, same dialog | read, no question |
| `plan` | read, no question | read, no question |
| `dontAsk` | **denied**: "Permission to use Read has been denied because Claude Code is running in don't ask mode." | read, no question |
| `bypassPermissions` | not run | not run |

- `@path` in `manual` and `dontAsk`, no grant: the file was attached with no question (**Observed**).
- In the plan-mode sessions the status line showed Sonnet, not Haiku.
- **A zip needs a shell command.** In `auto`, Claude ran `unzip -l` and `unzip -p` on the outside path with no question (**Observed**, real gx session). In `manual`, `unzip -p` **asked with and without** the grant (**Observed**). So `additionalDirectories` does not cover every way of reading a file.
- Docs agree on `auto`: "Claude reads files outside your working directories without a prompt by default, apart from files on network paths." `permissions.blockReadsOutsideWorkingDirectories: true` makes file tools refuse such reads ([permission modes](https://code.claude.com/docs/en/permission-modes.md)). Not run here. The earlier research cited a first-read prompt on this page; the part of the page read today did not describe one.
- Docs also say `acceptEdits` auto-approves edits inside `additionalDirectories`. So a grant also lets the agent write there in that mode.

### Codex

- Reading four outside files, and a zip, ran with no approval request. No rollout held an escalation request (**Observed**).
- The developer message Codex adds says: "The sandbox permits reading files, and editing files in `cwd` and `writable_roots`. Editing files in other directories requires approval." (**Observed** in the rollout).
- `additionalDirectories` is a Claude setting. Nothing is needed for Codex.

## 2. Bracketed paste of the path (as `agentrunner/deliver/target.go` does)

Method: one bracketed paste per path through the session's holder (`TypeTextBy(path, true)`, the call `Target.typeLocked` makes), then the text `" Read these four files and reply with their words only."`, then Enter. Files: a PDF, a `.txt`, a file with no extension, and `my note.txt`.

Both tools, all four files: **plain text**. No chip, no placeholder, no attachment (**Observed**).

The composer after the four pastes, in both tools:

```text
/…/files/tiny.pdf/…/files/note.txt/…/files/noext/…/files/my note.txt
```

- **The paths are glued together.** `typeLocked` sends no separator between pastes; only a chip separates them for images.
- Both models still read all four files correctly. Do not rely on that.
- Claude would also **wait up to 30 s** for chips that never come: `waitImageChips` counts `[Image #` on screen and `harness.WaitsForImageChips` is true for Claude (**Source**; the missing chip is **Observed**).

## 3. Path as part of the typed prompt text

Sent with `gx agents prompt` (gx's real delivery), after `/clear`.

| Case | Claude | Codex |
|---|---|---|
| Bare path, PDF / text / no extension / name with space | model calls `Read` on each | model runs a shell command (`cat`, `python3`, `pdftotext`) |
| `@/path` text file, no extension | **attached** with full content, no tool call | plain text; model runs a shell command |
| `@/path` PDF | attached **as a reference only**; model then calls `Read` | plain text |
| `@"/path with space"` | attached | plain text |
| `@/path with space` unquoted | **nothing attached**, no notice | plain text |
| `@/path/pack.zip` | **nothing attached**, no notice | plain text |
| `@path` as the last word of the prompt | sent on the first Enter | sent on the first Enter |

All **Observed**. For Codex, bare paths were seen in the long prompt (text, name with space), the zip turn and the paste case of part 2 (PDF, no extension), not in one short `gx agents prompt` turn. The zip and unquoted-space turn said "do not use tools", so it shows what attaches, not what the model can recover.

### Long prompts

The holder pastes any text over 512 bytes (`nativerunner/holder/holdersock.go`, **Source**), and Codex text with a newline (`harness/typing.go`).

- **Claude** (a multi-line prompt of about 850 bytes): the transcript wraps the whole prompt in `<pasted_content id="…">` … `</pasted_content id="…">`. A bare path and an `@path` inside it still worked, and the `@` still attached. **`gx agents chat` shows the two tags raw** today (**Observed**); `transcript/chat.go` has no rule for them (**Source**). The web chat page was not looked at.
- **Codex** (about 1,300 bytes, multi-line): the transcript holds the text unchanged. Both files were read.

## 4. Transcript lines

Shortened. `<F>` is `<DataDir>/sessions/<id>/files`.

### Claude (`~/.claude/projects/<cwd>/<conversation>.jsonl`)

Pasted paths (plain user string, `promptSource: "typed"`):

```text
{"type":"user","promptSource":"typed","message":{"content":"<F>/tiny.pdf<F>/note.txt<F>/noext<F>/my note.txt Read these four files and reply with their words only."}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"<F>/tiny.pdf"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":[{"type":"text","text":"PDF file read: <F>/tiny.pdf (387 bytes)"},{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"…"}}]}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"1\tword: KIWI\n2\t"}]},"toolUseResult":{"type":"text","file":{"filePath":"<F>/note.txt",…}}}
```

Bare path in typed text: the same shape, a plain user string holding the paths, then `Read` calls.

`@path`: the user string keeps the `@` token, and one `attachment` line follows for each file that attached:

```text
{"type":"user","message":{"content":"Reply only with the words in @<F>/tiny.pdf and @<F>/noext and @\"<F>/my note.txt\" and also the file @<F>/note.txt"}}
{"type":"attachment","attachment":{"type":"file","filename":"<F>/my note.txt","content":{"type":"text","file":{"content":"word: LIME\n",…}},"displayPath":"../../…/files/my note.txt"}}
{"type":"attachment","attachment":{"type":"file","filename":"<F>/tiny.pdf","content":{"type":"pdf","file":{"base64":"","originalSize":387}},"saysContentIsNotShown":true}}
```

The zip and the unquoted space path wrote no `attachment` line at all.

Long prompt:

```text
{"type":"user","message":{"content":"\n\n<pasted_content id=\"cd58\">\n…\nAttached files:\n<F>/note.txt\n@<F>/noext\nReply only with the two words in them.\n</pasted_content id=\"cd58\">"}}
```

### Codex (`$CODEX_HOME/sessions/YYYY/MM/DD/rollout-*.jsonl`)

Every case (pasted, bare, `@`, long) is one `input_text` with the text as sent. No wrapper, no attachment item:

```text
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Reply only with the words in @<F>/tiny.pdf and @<F>/noext and also @<F>/note.txt"}]}}
{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"const r = await tools.exec_command({cmd:\"pdftotext <F>/tiny.pdf -; cat <F>/noext; cat <F>/note.txt\",…});\n"}}
{"type":"response_item","payload":{"type":"custom_tool_call_output","output":[…,{"type":"input_text","text":"… word: PLUM … word: FIG\nword: KIWI\n"}]}}
```

An `event_msg` `item_completed` with `item.type: "UserMessage"` repeats the same text.

## What this means for finding files again in the chat

- Neither tool records anything about a non-image file except the path text (plus Claude's `attachment` line for `@`, which `transcript/chat.go` skips today). `transcript/chat.go` and `codexsession/chat.go` would have to find the paths in the prompt text. A fixed block that gx writes (for example a header line and one path per line) is easier to parse than a path inside a sentence. Match only paths inside the session's own files folder, as `transcript.SavedImage` does for images.
- Claude's `<pasted_content>` wrapper must be handled by that parser.

## Suggestions

These are suggestions; the decision belongs to the ticket's caller.

- Write paths in the prompt text, one per line, with no `@`. It behaves the same in both tools and for every file type tried. `@` puts whole text files into Claude's context and fails silently for others.
- Do not send file paths through `Target.Images`.
- Give `additionalDirectories` for the session's files folder to cover `manual`, `acceptEdits` and `dontAsk` launches. It does not cover shell commands such as `unzip`, and in `acceptEdits` it also allows writes there.
- Spaces in names worked for bare paths here. A one-path-per-line block keeps them unambiguous.

## Unknown

- `bypassPermissions` mode; `blockReadsOutsideWorkingDirectories: true`; a user's own `deny` or `ask` rules.
- `additionalDirectories` naming a folder that does not exist yet at launch.
- The real `~/.local/share/gx/sessions` location (the runs used `~/.cache`).
- A Codex user config with a restricted-read permission profile.
- Large files, large PDFs, CSV, other binary types, and whether `@` truncates a large text file.
- Manual-mode shell commands other than `unzip`; `acceptEdits` and `plan` with shell commands.
- A real image and a file in the same prompt.

## Probe commands

Variables. `$S` is any empty scratch folder, `$W` this checkout, `$D` a short empty folder for the scratch server.

```sh
S=<scratch folder>
W=<checkout at 7f080ecd2>
D=$HOME/.cache/gxu03
claude --version; codex --version
```

Fixtures in `$S/u03-files`: `note.txt` = `word: KIWI`, `noext` = `word: FIG`, `my note.txt` = `word: LIME`, and `tiny.pdf`:

```text
%PDF-1.4
1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj
2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj
3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]/Resources<</Font<</F1 4 0 R>>>>/Contents 5 0 R>>endobj
4 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>endobj
5 0 obj<</Length 44>>stream
BT /F1 12 Tf 20 50 Td (word: PLUM) Tj ET
endstream endobj
trailer<</Root 1 0 R>>
%%EOF
```

The holder driver, saved as `$W/zzprobe/main.go` (not committed):

```go
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
)

// usage: zzprobe <sessionDir> paste|type|keys|screen <arg>...
func main() {
	h, err := holder.DialHolder(os.Args[1])
	if err != nil {
		panic(err)
	}
	switch os.Args[2] {
	case "paste": // one bracketed paste per arg, as Target does for each image
		for _, a := range os.Args[3:] {
			err = h.TypeTextBy(a, true)
			time.Sleep(1500 * time.Millisecond)
		}
	case "type":
		err = h.TypeTextBy(os.Args[3], false)
	case "keys":
		err = h.SendKeys(strings.ReplaceAll(os.Args[3], `\r`, "\r"))
	case "screen":
		rows, _, e := h.Screen(0)
		err = e
		for _, r := range rows {
			if strings.TrimSpace(r) != "" {
				fmt.Println(r)
			}
		}
	}
	if err != nil {
		panic(err)
	}
}
```

Server and sessions:

```sh
cd $W && gx brief go-build -o $S/gx-u03 . && go build -o $S/zzprobe ./zzprobe
mkdir -p $S/u03-work && cd $S/u03-work && git init -q .
SCRATCH_GX=$S/gx-u03 $W/scripts/scratch-server.sh start $D > $S/u03.env
source $S/u03.env
gx agents create --project probe --dir $S/u03-work --tier light --harness claude --cols 160 --rows 45   # prints <id>
SD=$XDG_DATA_HOME/gx/sessions/<id>; F=$SD/files
$S/zzprobe $SD keys $'\e[B'; $S/zzprobe $SD keys '\r'      # accept the folder trust dialog (Claude)
mkdir $F && cp $S/u03-files/* $F/ && (cd $S/u03-files && zip -q $F/pack.zip note.txt)
```

Paste case (repeat for a `--harness codex` session):

```sh
$S/zzprobe $SD paste $F/tiny.pdf $F/note.txt $F/noext "$F/my note.txt"
$S/zzprobe $SD screen
$S/zzprobe $SD type " Read these four files and reply with their words only."
$S/zzprobe $SD keys '\r'
```

Typed cases, each after `gx agents prompt <id> /clear`:

```sh
gx agents prompt <id> "Reply only with the words in @$F/tiny.pdf and @$F/noext and @\"$F/my note.txt\" and also the file @$F/note.txt"   # Codex run: without the "my note.txt" part
gx agents prompt <id> "Reply only with the words in $F/tiny.pdf , $F/noext , $F/my note.txt and $F/note.txt"                            # Claude
gx agents prompt <id> "Reply only OK, do not use tools: @$F/pack.zip and @$F/my note.txt"                                               # Codex run also had @"$F/my note.txt"
gx agents prompt <id> "Reply with the word in the file inside $F/pack.zip"
pad=$(printf 'This sentence is filler so the text is long. %.0s' {1..14})   # Codex: {1..26}
gx agents prompt <id> "$pad
Attached files:
$F/note.txt
@$F/noext
Reply only with the two words in them."                                                                                                 # Codex run: $F/my note.txt, no @
$S/zzprobe $SD screen
gx agents chat <id>
```

Transcripts were read with `jq` from `~/.claude/projects/<work folder slug>/*.jsonl` and `$D/codex/sessions/*/*/*/rollout-*.jsonl`.

Permission-mode matrix, `$S/u03-modes.sh`:

```bash
#!/usr/bin/env bash
# usage: u03-modes.sh <workdir> <outside-dir> <name>:<mode>:<grant|nogrant>:<read|at|bash> ...
set -euo pipefail
work=$1 out=$2
shift 2
for name in $(compgen -e); do
	case $name in GX_* | HERDR_* | CLAUDE* | TMUX*) unset "$name" ;; esac
done
t() { tmux -L u03 -f /dev/null "$@"; }
for spec in "$@"; do
	IFS=: read -r name mode grant how <<<"$spec"
	settings='{"editorMode":"normal"}'
	if [[ $grant == grant ]]; then
		settings='{"editorMode":"normal","permissions":{"additionalDirectories":["'$out'"]}}'
	fi
	t new-session -d -s "$name" -x 160 -y 45 -c "$work" claude --permission-mode "$mode" --model haiku \
		--settings "$settings" --disallowedTools Artifact,ArtifactComments,ArtifactData
done
sleep 7
for spec in "$@"; do
	IFS=: read -r name mode grant how <<<"$spec"
	if [[ $how == at ]]; then
		text="Reply with the word in @$out/note.txt only."
	elif [[ $how == bash ]]; then
		text="Run the shell command 'unzip -p $out/pack.zip' and reply with its word only."
	else
		text="Use the Read tool on $out/noext and reply with its word only."
	fi
	t send-keys -t "$name" -l "$text"
	sleep 0.5
	t send-keys -t "$name" Enter
done
sleep 20
for spec in "$@"; do
	name=${spec%%:*}
	echo "===== $spec"
	t capture-pane -p -t "$name" | grep -v '^[[:space:]]*$' | tail -n 16
done
```

```sh
bash $S/u03-modes.sh $S/u03-work $F manual-no:manual:nogrant:read manual-yes:manual:grant:read \
  edits-no:acceptEdits:nogrant:read edits-yes:acceptEdits:grant:read plan-no:plan:nogrant:read plan-yes:plan:grant:read \
  auto-no:auto:nogrant:read dontask-no:dontAsk:nogrant:read dontask-yes:dontAsk:grant:read \
  manual-at:manual:nogrant:at dontask-at:dontAsk:nogrant:at
tmux -L u03 kill-server
bash $S/u03-modes.sh $S/u03-work $F manual-bash-no:manual:nogrant:bash manual-bash-yes:manual:grant:bash
tmux -L u03 kill-server
```

Cleanup:

```sh
gx agents stop <claude id>; gx agents stop <codex id>
$W/scripts/scratch-server.sh stop $D
rm -rf $D
```
