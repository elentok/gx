# Turning off Claude Code's diff panel for one session

Question: can a command line argument, a `--settings` value or an environment variable turn off the diff side panel for one session, without changing the person's Claude config?

Answer: **yes**. Pass `--settings '{"fileCheckpointingEnabled":false}'`, or set `CLAUDE_CODE_DISABLE_FILE_CHECKPOINTING=1`. The panel no longer opens by itself. The cost is that `/rewind` can no longer restore code.

Tags: **[code]** read in the Claude binary or gx source, **[run]** seen in a real run, **[not confirmed]** not shown, with what would show it.

## How the runs were made

- Claude Code **2.1.332**, Haiku 5.5, `--permission-mode acceptEdits`, tmux 200x50, a scratch git repo. The person's `settings.json` sets `tui: "fullscreen"`, and `diffSidebarOpen` is unset. [run]
- Each session had to write one file. Capture came about 35 to 40 s later. Parallel sessions shared the repo, so later panels list other sessions' files too. [run]
- The `/diff` runs used a scratch `CLAUDE_CONFIG_DIR` with a fake API key helper and no reachable model, so they could not change the real preference. Feature flags there may differ from the real account.
- Files are in `/private/tmp/claude-501/-Users-david-dev-gx-question-detection-design/82b3c46d-4318-47c0-a096-17873b06f636/scratchpad/dp/` (`start.sh`, `run.sh`, `iso.sh`, `cap_*.txt`).

## There are two panels

| Panel | Looks like | When it draws |
|---|---|---|
| Plugin `cc-plugin-diff@builtin` | left border `│`, `/diff to close`, `source: Current` | by default [run] |
| Older panel inside Claude | no border, no hint | when the plugin is disabled [run] |

Both skip auto-open when file checkpointing is off. The plugin checks `fileCheckpointingEnabled !== false` and the environment variable before it opens. The older panel waits for a file history sequence above 0, which only checkpointing produces. [code]

## Candidates

| Candidate | Panel after a write | Evidence |
|---|---|---|
| none (baseline) | plugin panel opens | [run] |
| `--settings '{"fileCheckpointingEnabled":false}'` | **none** | [run] |
| `CLAUDE_CODE_DISABLE_FILE_CHECKPOINTING=1` | **none** | [run] |
| `enabledPlugins` `cc-plugin-diff@builtin: false` | older panel opens | [run] |
| `enabledPlugins` `diff@builtin: false` | older panel opens | [run] |
| `enabledPlugins` `cc-plugin-diff: false` (no suffix) | plugin panel opens | [run] |
| `--settings '{"diffSidebarOpen":false}'` | plugin panel opens. Claude reads this key from `~/.claude.json` only | [run], [code] |
| `--settings '{"tui":"default"}'` | none, but classic renderer (no alternate screen, no mouse) | [run] |
| `CLAUDE_CODE_NO_FLICKER=0` | none, classic renderer | [run] |
| `CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN=1` | none, classic renderer | [run] |

## The permission dialog

A `permissions.ask` rule for `Bash(touch:*)` forced a dialog after a write. [run]

- Baseline: dialog rows such as `Do you want to proceed?` end with the panel's `│`.
- With the setting or the variable: the capture has no `│` at all.

## Side effects of the switch

- `/rewind` offers "Restore the conversation" only. The baseline offers "Restore the code and/or conversation" and lists `f_dbase.txt +1`. [run]
- The renderer stays fullscreen. [run]
- A `statusLine` command and a `PreToolUse` hook in the same `--settings` value both ran. [run]
- `/diff` still opens the plugin panel by hand, with the `│` border, and `/diff` closes it. [run]
- A hand-opened panel saves `{"open": true}` or `false` in `~/.claude/plugins/store/`. That is the person's real config in a normal session. [run in the scratch config]
- With a saved `true`, a new session with the switch started with the panel closed. [run] The code also blocks auto-open after an edit in that state. [code] [not confirmed: a run with a saved `true` and a model edit]
- `/clear` reopens a panel that is open at that moment. [code]
- A `false` from any settings source wins, so a person's own settings cannot turn checkpointing back on. [code]
- Nothing was saved by the auto-open runs: `diffSidebarOpen` stayed unset, no diff store file appeared, and the `settings.json` hash was the same before and after all runs. Claude did add its normal trust entry for the scratch repo to `~/.claude.json`. [run]

## If checkpointing must stay on

No tested switch does that and keeps the fullscreen renderer.

- The classic renderer (`tui: "default"`) removes the panel and keeps checkpointing. It changes the screen gx reads. [not confirmed: `/rewind` in that mode was not run]
- Disabling the plugin leaves the older panel, which has no `│` border. It can still draw beside the chat, and a hand-opened one writes `diffSidebarOpen` to `~/.claude.json`. [run] [not confirmed: how a permission dialog looks beside the older panel]

## Passing it through gx

- Two `--settings` flags are a problem. The last one replaces the first. With the switch first, the panel opened. With the switch last, the status line and hook were lost. [run, both orders]
- The value merges into gx's single flag. `harness.MergeClaudeSettings` combines every `--settings` into one and keeps unknown keys. `claudeCommand` calls it for chat launches. [code: `harness/claudesettings.go`, `harness/claude.go`] One merged value with the switch, a hook and a status line worked. [run, hand-made JSON, not gx's own]
- The simplest change is to set the key inside `MergeClaudeSettings`, next to `editorMode`. [not confirmed: no gx code was changed or run]
- `nativerunner/pty.go` already sets `tui: "default"`, so those launches use the classic renderer. [code]
