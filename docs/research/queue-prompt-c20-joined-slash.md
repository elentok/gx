# Does a slash command still run when text follows it after a blank line?

Ticket: queue-prompt map, question c20. Question: when gx joins a Next prompt as `/cmd`, blank line, more text, do the real Claude CLI (claude 2.1.339) and the real Codex CLI (codex-cli 0.177.4) still run the first line as the slash command, and what happens to the text after the blank line?

## How gx delivers the text

- `harness/typing.go:127`: `claudeHarness.PastesText` returns false, so Claude text of 512 bytes or less goes as raw keys (`nativerunner/holder/holdersock.go:91-95` `typedTextMax = 512`, `typeText` at `:788-797`). The holder writes the string to the pty unchanged (`holdersock.go:301-309`), so a `\n` is a raw LF byte. Longer text goes as a bracketed paste (`Paste`, `pasted` at `:430`).
- `harness/typing.go:157`: `codexTyping.PastesText` is true when the text has `\n`, so a multi-line Codex text always goes as a bracketed paste (Codex runs with `-c disable_paste_burst=true`, `harness/codex.go:372`).
- Submit is `\r` (`SubmitKey`, `typing.go:125`/`:148`), sent after `pasteSettle` (500 ms) when a paste was used.

So the real gx paths are: Claude = typed keys with LF (paste only above 512 bytes); Codex = bracketed paste. Both paths were probed for both CLIs.

## Findings

Claude (2.1.339):

- The command runs. The blank line and the text after it are not sent to the model: no assistant record was written, and no model turn started.
- The text after the command name becomes the command's arguments. Transcript record: `<command-args>Reply with the word PINEAPPLE</command-args>`. The blank line between is dropped for `/context` (leading whitespace trimmed).
- Same result for typed LF keys and for bracketed paste.
- Draft shows as three rows (`/context`, empty row, text) before Enter; after Enter the echo is joined on one row: `❯ /context Reply with the word PINEAPPLE`.
- For a command with a real argument, `/rename alpha`, blank line, `beta`: the record keeps `<command-args>alpha\n\nbeta</command-args>` and the session was renamed to `alpha beta` (blank line collapsed to a space). So the text is not dropped: it is part of the argument.
- Docs: "A command is only recognized at the start of your message. Text that follows the command name becomes its arguments." (commands page). `/context [all]`, `/rename [name]`, `/model [model]`, `/compact [instructions]` take arguments. For skills, the trailing text is `$ARGUMENTS`.
- Consequence for `/compact` (the case that matters): `/compact`, blank line, text means `/compact <text>` and the text is used as focus instructions for the summary. It is not sent to the model as a prompt after the compaction. This was not run (the task said to avoid `/compact`); it follows from the docs row and the `/context` and `/rename` captures.

Codex (0.177.4):

- The command runs. `/status` opened its Session status modal for both the bracketed paste and the typed-LF delivery.
- The text after the blank line is not sent to the model and does not show up anywhere. After Esc the composer was empty, nothing queued, and no user message exists in the Codex rollout file (it holds only `session_meta`). For `/status`, which takes no argument, the text is silently dropped.
- Typed LF (0x0A) kept the multi-line draft in the composer like a paste did, so typed delivery behaves the same; gx would not type it that way anyway.
- `/rename alpha`, blank line, `beta` (paste): the command was consumed, the composer cleared, no error, no model turn. The screen showed no visible confirmation, so what name was stored is not known (inconclusive). The rollout file got no user message.
- Docs: commands take inline arguments, for example "Type `/rename <name>`, or type `/rename` to open the naming prompt.", "`/plan <prompt>` ... provide inline prompt text", "`/mention` followed by a path", and `/model [model] [--reasoning=<level>] [--speed=<tier>]`. The docs fetched do not say anything about multi-line input after a slash command, or about what happens to trailing text for a command with no argument.
- `/compact` on Codex was not run. Whether it ignores or uses the text after the blank line is not confirmed by a probe.

## Conclusion

- Claude: yes, the first line still runs as the slash command. The text after the blank line becomes the command's arguments (blank line collapsed). It never reaches the model as a separate prompt. For `/compact` it would be the summary focus, not the next prompt.
- Codex: yes, the first line still runs. For a command with no argument (`/status`) the trailing text is dropped silently: not a prompt, not queued. For a command with an argument, it is likely the argument (docs), but the `/rename` probe was inconclusive on screen.
- So joining a Next prompt after a slash command with a blank line does not deliver it as a prompt on either CLI. It is lost or misused as arguments. A joined prompt needs a separate send after the command finishes.

## Probe commands

Throwaway dirs only. The trust prompt of Claude for the new dir was accepted (writes a project entry for that dir in `~/.claude.json`); Codex wrote an empty rollout (`session_meta` only).

```sh
P=/path/to/scratchpad/c20            # any empty scratch dir
mkdir -p $P/cl1 $P/cx1
printf '/context\n\nReply with the word PINEAPPLE' > $P/paste-context.txt
printf '/status\n\nReply with the word PINEAPPLE'  > $P/paste-status.txt
printf '/rename alpha\n\nbeta'                     > $P/paste-rename.txt
```

Claude, typed keys (the gx path). Trust the folder on the first screen (Down, Enter).

```sh
tmux -L c20 new-session -d -s cl -x 120 -y 40 -c $P/cl1 'claude --model haiku'
tmux -L c20 send-keys -t cl Down Enter
tmux -L c20 send-keys -t cl -l '/context'
tmux -L c20 send-keys -t cl -H 0a 0a
tmux -L c20 send-keys -t cl -l 'Reply with the word PINEAPPLE'
tmux -L c20 capture-pane -p -t cl          # draft: 3 rows
tmux -L c20 send-keys -t cl -H 0d
tmux -L c20 capture-pane -p -t cl -S -60
```

Claude, bracketed paste, then the argument command typed:

```sh
tmux -L c20 load-buffer -b c20 $P/paste-context.txt
tmux -L c20 paste-buffer -p -b c20 -t cl
tmux -L c20 send-keys -t cl -H 0d
tmux -L c20 send-keys -t cl -l '/rename alpha'
tmux -L c20 send-keys -t cl -H 0a 0a
tmux -L c20 send-keys -t cl -l 'beta'
tmux -L c20 send-keys -t cl -H 0d
jq -c 'select(.subtype=="local_command" or .type=="custom-title") | [.type,.content,.customTitle]' ~/.claude/projects/*c20-cl1/*.jsonl
jq -r '.type' ~/.claude/projects/*c20-cl1/*.jsonl | sort | uniq -c   # no "assistant"
```

Codex (same flags gx uses for paste handling):

```sh
tmux -L c20 new-session -d -s cx -x 120 -y 40 -c $P/cx1 'codex -c check_for_update_on_startup=false -c disable_paste_burst=true'
tmux -L c20 load-buffer -b c20 $P/paste-status.txt
tmux -L c20 paste-buffer -p -b c20 -t cx
tmux -L c20 send-keys -t cx -H 0d
tmux -L c20 capture-pane -p -t cx -S -80   # Session status modal
tmux -L c20 send-keys -t cx Escape         # composer empty, no PINEAPPLE
tmux -L c20 send-keys -t cx -l '/status'
tmux -L c20 send-keys -t cx -H 0a 0a
tmux -L c20 send-keys -t cx -l 'Reply with the word PINEAPPLE'
tmux -L c20 send-keys -t cx -H 0d          # same modal
tmux -L c20 send-keys -t cx Escape
tmux -L c20 load-buffer -b c20 $P/paste-rename.txt
tmux -L c20 paste-buffer -p -b c20 -t cx
tmux -L c20 send-keys -t cx -H 0d          # consumed, no visible effect
tmux -L c20 kill-server
```

## Captured output

Claude, after typed `/context`, LF, LF, text (before Enter):

```
❯ /context

  Reply with the word PINEAPPLE
```

Claude, after Enter (top rows; the grid is cut):

```
❯ /context Reply with the word PINEAPPLE
  ⎿  Context usage
     ...
     35.2k/400k tokens (9%)
```

Claude transcript records (typed and paste gave the same):

```
system/local_command: <command-name>/context</command-name> ... <command-args>Reply with the word PINEAPPLE</command-args>
system/local_command: <command-name>/rename</command-name> ... <command-args>alpha\n\nbeta</command-args>
system/local_command: <local-command-stdout>Session renamed to: alpha beta</local-command-stdout>
record types in the file: system 4, user 2 (the /context output), no assistant
```

Claude `/rename` screen: `❯ /rename alpha` / blank / `beta` / `⎿  Session renamed to: alpha beta`.

Codex, after paste of `/status`, blank line, text, before Enter: composer shows `› /status` and `  Reply with the word PINEAPPLE`. After Enter: `>_ Session status` modal (Model, 5h limit, Weekly limit). After Esc: `› Ask Codex to do anything`, empty.

## Sources

- Claude Code commands page: https://code.claude.com/docs/en/commands ("A command is only recognized at the start of your message. Text that follows the command name becomes its arguments."; rows `/context [all]`, `/model [model]`, `/rename [name]`, `/compact [instructions]`).
- Claude Code skills page: https://code.claude.com/docs/en/slash-commands (`$ARGUMENTS`, "put its name at the start of your message").
- Codex commands page: https://developers.openai.com/codex/cli/slash-commands (redirects to https://learn.chatgpt.com/docs/developer-commands?surface=cli): `/rename <name>`, `/plan <prompt>`, `/mention`, `/model [model] ...`.
- gx code: `harness/typing.go:125-157`, `harness/codex.go:372`, `nativerunner/holder/holdersock.go:91-100,301-309,428-434,788-797`.
- Earlier note on local slash commands: `docs/research/deliver-primitive-local-slash-commands.md`.

## Not tested

- `/compact` with trailing text on either CLI (avoided on purpose).
- Codex commands that do take an argument and give visible output (`/plan <prompt>` would start a model turn).
- Text above 512 bytes on Claude (bracketed paste in gx's real path). The paste probe above uses the same bracketed bytes, so the result is expected to match.
