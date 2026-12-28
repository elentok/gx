# Does a slash command with attached files still run

Research for ticket `gx:upload-files/04` (map `gx:upload-files`). Run on 2026-12-28, macOS.

- Claude Code **2.1.358**, model Haiku 5.5 (`--tier light`). codex-cli **0.177.4**, model `gpt-6-luna`, medium effort.
- gx built from commit `ec3f55eb7` (`v0.64.2-0.20261228190223-ec3f55eb7958`). All source claims were read at this commit.
- **Observed** = real run. **Source** = read in gx code. **Unknown** = not settled.
- Proof that a skill ran: Claude writes a `<command-name>` record and a skill body record. Codex writes a `<skill>` record. The probe skill cannot be picked by the model on its own (`disable-model-invocation`, `allow_implicit_invocation: false`).
- Earlier related work: `research/upload-files-03`, file `docs/research/upload-files-03-agent-file-access.md`.

## Answer in short

| | Claude `/skill` | Codex `$skill` |
|---|---|---|
| 1. With the block, under 512 bytes | runs | runs |
| 2. With the block, 10 files with 200-byte names (about 2.6 KB) | runs | runs |
| 3. Delivery to use | what gx does today | what gx does today |

- **No new delivery is needed for files.** The spec's "text, empty line, block" works as written through gx's current delivery, at the maximum of 10 files.
- The holder already handles the long Claude case: it types `/name ` as keys and pastes the rest (`nativerunner/holder/holdersock.go` `typeText`, commit `6f4458def`, 2026-12-24).
- **Codex has no `/skill`.** gx writes `$skill` for Codex (`harness/skillprefix.go` `SkillCommand`). `/probe-mark` gives `Unrecognized command '/probe-mark'` and nothing reaches the rollout.
- **One separate problem: a Claude slash command with an image.** It is not caused by files, but files make it more likely to hit the long case. See "Images and a slash command".
- **The chat parser needs one rule more than the spec says.** A Claude command with files and no arguments reads back as `/name Attached files:`, with the header on the command's own line.

## Claude results

All through a real gx session in `auto` mode. "gx prompt" is `gx agents prompt`, gx's real delivery. "Holder" is the same holder calls made by a small driver.

| Case | How sent | Bytes | Skill ran |
|---|---|---|---|
| args + 2 files | gx prompt | 195 | yes |
| args + 10 files, 200-byte names | gx prompt | 2651 | yes |
| no args + 10 files, 200-byte names | gx prompt | 2648 | yes |
| args + 6 files, short names | gx prompt | 523 | yes |
| no args + 2 files | gx prompt | under 512 | yes |
| args + 10 files, as a new session's first prompt | `gx agents create --prompt` | about 2.6 KB | yes |
| whole text as one bracketed paste, args, 10 files (run twice) | holder | about 2.6 KB | yes, both |
| whole text as one paste, no args, 10 files | holder | about 2.6 KB | yes |
| whole text as one paste, one line of about 680 bytes | holder | about 680 | yes |
| keys in 400-byte chunks, 300 ms apart | holder | about 2.6 KB | yes |
| keys in one write | holder | about 2.6 KB | **no** |

- **Keys in one write fails.** The record is `<pasted_content>` with `queueSkipSlashCommands: true`, and the closing tag falls in the middle of the eighth path (**Observed**). The model still answered with the marker, from the earlier skill body in its context. So the reply alone proves nothing.
- **A whole paste ran the skill in every try.** The holder's comment and commit `6f4458def` say a pasted command runs no skill. That did not reproduce on 2.1.358. **Unknown:** why. Keep the typed head: it works, and it is the guard for the case the commit saw.
- A plain prompt (not a command) pasted the same way **is** wrapped in `<pasted_content>` (**Observed**).

## Codex results

| Case | How sent | Skill ran |
|---|---|---|
| `$probe-mark` args + 2 files | gx prompt | yes |
| `$probe-mark` args + 10 files, 200-byte names | gx prompt | yes |
| `$probe-mark`, no args, 10 files | gx prompt | yes |
| one image, then ` $probe-mark` args + 10 files | holder, as `Target` does | yes |
| `/probe-mark` args + 2 files | gx prompt | **no**, `Unrecognized command` |

- Text with a newline goes as one bracketed paste (`harness/typing.go` `codexTyping.PastesText`), so every prompt with a block is pasted, short or long. The composer showed `[Pasted Content 2652 chars]` and Codex expanded it on submit (**Observed**).
- The `/probe-mark` text stayed in the composer. `gx agents prompt` still printed the session id and no error (**Observed**). Not looked into further.

## Images and a slash command

`Target.typeLocked` pastes images first and then types `" " + text` (`agentrunner/deliver/target.go`). The text then starts with a space, so the holder's `commandHead` does not match and Claude does not see a command.

| Claude case (one image) | Record | Skill ran |
|---|---|---|
| image, then ` /probe-mark` + 2 files (under 512, gx order) | plain user text `[Image #10] /probe-mark …` | only because the model chose to call the `Skill` tool |
| image, then ` /probe-mark` + 10 files (gx order) | `<pasted_content>` | **no**, the model said it has no such skill |
| `/probe-mark ` as keys, then the image, then the rest as a paste | `<command-name>` record, args `[Image #13] HEADFIRST …` | yes |

- All **Observed**. The first row's model also ran a shell search for the skill before calling it.
- This exists today without files: any slash command with an image and over 512 bytes takes the same path (**Source**, not run without files).
- The head-first order fixes the cause. It has a cost for the chat reader: the command record holds no image block. The image and its `[Image: source: …]` line are on the `isMeta` skill body record, which `transcript/chat.go` `message()` drops. So the sent thumbnail would be lost and `[Image #13]` would stay in the text (**Source**).
- Codex has no such problem (table above).

## What the transcript records

`<F>` is the session's `files` folder.

### Claude, command with files

The same shape under and over 512 bytes, with no `<pasted_content>` tags:

```text
<command-message>probe-mark</command-message>
<command-name>/probe-mark</command-name>
<command-args>C2

Attached files:
<F>/id01/f01-….log
…</command-args>
```

With no arguments, Claude trims the leading empty line:

```text
<command-args>Attached files:
<F>/id01/f01-….log
…</command-args>
```

- `transcript/chat.go` joins name and args with one space. `gx agents chat` showed `/probe-mark Attached files:` followed by the paths (**Observed**). The shared parser must accept the header right after the command name, not only at the start of a line.
- A second record (`isMeta`) holds the skill body with `ARGUMENTS:` and the whole block. The chat hides it.

### Codex, command with files

```text
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"$probe-mark K1\n\nAttached files:\n<F>/id01/…"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<skill>\n<name>probe-mark</name>\n…</skill>"}]}}
```

- The person's text is unchanged. With no arguments the header stays on its own line.
- `gx agents chat` showed the `<skill>` record as a second message from the person (**Observed**). This happens with no files too (**Source**: `codexsession.IsInjected` does not cover it). The web chat page was not looked at.

## What this means for the spec

- "What the agent gets" can stay. No special delivery for a command with files.
- "Finding files again in the chat": say that the block may start right after the command name.
- Go case for story 4, "a slash command with 10 files", with names of 200 bytes:
  - Claude: the holder writes `/name ` (with arguments) or `/name` (without) as keys and the rest as one paste; the fake's transcript holds a command record, not `<pasted_content>`; the arguments end in the block.
  - Codex: `$name …` and the block go as one paste, unchanged.
  - Chat reader: a command record whose args are only the block gives the command text and 10 chips.
  - `nativerunner/holder/holdersock_test.go` already covers the typed head, and the Claude fake already records a pasted command as `<pasted_content>` (`testutil/agentfake/tuiclaude/tui_prompt.go`).
- Images with a slash command: decide apart from files (fix as above, or leave as today).

## Unknown

- Why the pasted command of commit `6f4458def` did not run.
- A command typed while a turn runs, or from a held Next prompt.
- A plugin skill (`plugin:skill`) and a skill that does not set `disable-model-invocation`.
- A first prompt with an image and a slash command.
- Whether head-first works with several images, or with the large editor.

## Probe commands

Variables: `$W` this checkout at `ec3f55eb7`, `$P` any empty scratch folder, `$D` a short empty folder.

```sh
W=<checkout>
P=<scratch folder>
D=$HOME/.cache/gxu04
claude --version; codex --version
```

Probe skills, both named `probe-mark`, in `$P/work/.claude/skills/probe-mark/SKILL.md` (with `disable-model-invocation: true`) and `$P/work/.agents/skills/probe-mark/SKILL.md` (without it):

```markdown
---
name: probe-mark
description: A throwaway probe skill that replies with a marker line.
disable-model-invocation: true
---

This is a delivery probe. Do not use any tools and do not read any file.
Reply with exactly one line: ZEBRA-RAN paths=<number of lines that start with "/" under "Attached files:" in this request, 0 if none>
```

`$P/work/.agents/skills/probe-mark/agents/openai.yaml`:

```yaml
policy:
  allow_implicit_invocation: false
```

Text generator, `$P/gen.py`:

```python
#!/usr/bin/env python3
"""usage: gen.py <head> <filesDir> <count> <nameBytes>

Prints <head>, an empty line, then the Attached files block. head "" prints the
block alone. Names are exactly nameBytes long.
"""
import sys

head, files_dir, count, name_bytes = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
paths = []
for i in range(1, count + 1):
    stem = f"f{i:02d}-"
    name = stem + "x" * (name_bytes - len(stem) - 4) + ".log"
    paths.append(f"{files_dir}/id{i:02d}/{name}")
block = "\n".join(["Attached files:", *paths])
print(f"{head}\n\n{block}" if head else block, end="")
```

Holder driver, saved as `$W/zzprobe/main.go` (not committed):

```go
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
)

// usage: zzprobe <sessionDir> gx|paste|typed|chunks|keys|screen [text|keys]
//
//	gx      HolderClient.TypeText (what gx does: keys up to 512 bytes, else paste
//	        with a claude "/command " head typed)
//	paste   one bracketed paste of the whole text
//	typed   the whole text as keys in one write
//	chunks  the whole text as keys, 400 bytes per write, 300 ms apart
//	keys    send the argument as keys (\r means Enter)
func main() {
	h, err := holder.DialHolder(os.Args[1])
	if err != nil {
		panic(err)
	}
	text := func() string { return os.Args[3] }
	switch os.Args[2] {
	case "gx":
		t := text()
		fmt.Println("bytes", len(t))
		err = h.TypeText(t)
	case "paste":
		err = h.TypeTextBy(text(), true)
	case "typed":
		err = h.SendKeys(text())
	case "chunks":
		t := text()
		for len(t) > 0 && err == nil {
			n := min(400, len(t))
			err = h.SendKeys(t[:n])
			t = t[n:]
			time.Sleep(300 * time.Millisecond)
		}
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
cd $W && gx brief go-build -o $P/gx-u04 . && go build -o $P/zzprobe ./zzprobe
cd $P/work && git init -q .
SCRATCH_GX=$P/gx-u04 $W/scripts/scratch-server.sh start $D > $P/env.sh
source $P/env.sh
gx agents create --project probe --dir $P/work --tier light --harness claude --cols 160 --rows 45   # <claude id>
gx agents create --project probe --dir $P/work --tier light --harness codex --cols 160 --rows 45    # <codex id>
SD=$XDG_DATA_HOME/gx/sessions/<claude id>; F=$SD/files; CD=$XDG_DATA_HOME/gx/sessions/<codex id>
$P/zzprobe $SD keys $'\e[B'; $P/zzprobe $SD keys '\r'     # accept the Claude folder trust dialog
IMG=$W/webui/public/favicon.png
g() { python3 -I $P/gen.py "$@"; }
```

Claude, gx delivery:

```sh
gx agents prompt <claude id> "$(g '/probe-mark C1' $F 2 20)"
gx agents prompt <claude id> "$(g '/probe-mark C2' $F 10 200)"
gx agents prompt <claude id> "$(g '/probe-mark' $F 10 200)"
gx agents prompt <claude id> "$(g '/probe-mark C4' $F 6 20)"
gx agents prompt <claude id> /clear
gx agents prompt <claude id> "$(g '/probe-mark' $F 2 20)"
gx agents create --project probe --dir $P/work --tier light --harness claude --cols 160 --rows 45 --prompt "$(g '/probe-mark FIRST' $F 10 200)"
gx agents chat <id>
```

Claude, other deliveries. Each is followed by `$P/zzprobe $SD keys '\r'`, and each group starts after `gx agents prompt <claude id> /clear`:

```sh
$P/zzprobe $SD paste "$(g '/probe-mark PASTEALL' $F 10 200)"
$P/zzprobe $SD typed "$(g '/probe-mark TYPEDALL' $F 10 200)"
$P/zzprobe $SD chunks "$(g '/probe-mark CHUNKS' $F 10 200)"
$P/zzprobe $SD paste "$(g 'Reply only OK. PLAINPASTE' $F 10 200)"
$P/zzprobe $SD paste "$(g '/probe-mark PASTEAGAIN' $F 10 200)"
$P/zzprobe $SD paste "$(g '/probe-mark' $F 10 200)"
$P/zzprobe $SD paste "/probe-mark ONELINE $(python3 -I -c 'print("filler word "*55,end="")')"
```

Claude with an image (wait a few seconds after the image paste, for the chip):

```sh
$P/zzprobe $SD paste $IMG; $P/zzprobe $SD gx " $(g '/probe-mark IMGSHORT' $F 2 20)"
$P/zzprobe $SD paste $IMG; $P/zzprobe $SD gx " $(g '/probe-mark IMGLONG' $F 10 200)"
$P/zzprobe $SD typed '/probe-mark '; $P/zzprobe $SD paste $IMG; $P/zzprobe $SD paste "$(g 'HEADFIRST' $F 10 200)"
```

Codex:

```sh
F=$CD/files
gx agents prompt <codex id> "$(g '$probe-mark K1' $F 2 20)"
gx agents prompt <codex id> "$(g '$probe-mark K2' $F 10 200)"
gx agents prompt <codex id> "$(g '$probe-mark' $F 10 200)"
$P/zzprobe $CD paste $IMG; $P/zzprobe $CD paste " $(g '$probe-mark K5' $F 10 200)"; $P/zzprobe $CD keys '\r'
gx agents prompt <codex id> "$(g '/probe-mark K4' $F 2 20)"
gx agents chat <codex id>
```

Records, read with `jq` from `~/.claude/projects/<work folder slug>/*.jsonl` and `$D/codex/sessions/*/*/*/rollout-*.jsonl`:

```sh
jq -c 'select(.type=="user") | {meta:.isMeta, q:.queueSkipSlashCommands, c:(.message.content|tostring|.[0:400])}' <claude file>
jq -c 'select(.type=="response_item" and .payload.type=="message") | {role:.payload.role, c:[.payload.content[].text]}' <rollout file>
```

Cleanup:

```sh
gx agents stop <each id>
$W/scripts/scratch-server.sh stop $D
rm -rf $D $W/zzprobe ~/.claude/projects/<work folder slug>
```

The Claude trust dialog also adds an entry for `$P/work` to `~/.claude.json`.
