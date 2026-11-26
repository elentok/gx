# The question dialog beside the diff side panel

Question: how does Claude's `AskUserQuestion` dialog look beside the bordered diff panel (`cc-plugin-diff`), and what must gx's screen parsers do to read it?

Answer: the dialog is drawn in a narrow left column and every row has the panel's `│` at one fixed cell. `ParseAskDialog` reads none of these screens as captured. After cutting the panel it reads every single-question, multi-question and multi-select screen. It still cannot read the review screen or the preview layout, and both also fail without a panel.

Tags: **[run]** seen in a real run, **[code]** read in gx source, **[not confirmed]** not shown.

## How the runs were made

- Claude Code 2.1.332, Haiku 5.5, auto mode, gx built from this worktree (`5d4f3392b`), PTY runner, 50 rows, 200 columns unless noted. [run]
- A scratch `gx server` ran in the foreground with a temporary `HOME`, `XDG_STATE_HOME` and `XDG_DATA_HOME`. A `claude` wrapper gave Claude the real `HOME`, and the temporary `HOME/.claude` linked to the real one. `gx server start`, `stop` and `restart` were never run. The scratch server was ended with `kill` on its own PID. [run]
- The panel opened after Claude wrote a file. Each question was held by gx's hook and then released with `gx agents answer` and `"release": true`. The exception is the `single` capture: `gx` was not on the hook's `PATH`, the hook failed, and Claude drew its own dialog at once. [run]
- Claude added its trust entry for `/private/tmp/qdq/proj`, and transcripts remain under `~/.claude/projects/-private-tmp-qdq-proj`. [run]

Captures are `docs/research/question-detection-question-dialog-<case>.txt`.

## What the screen looks like

- The panel border is `│` at one cell on **every** screen row while a dialog is up: cell 110 at 200 columns, 83 at 150, 160 at 250. The cell cannot be hard-coded. [run]
- The dialog is as wide as the left column. Its rules, footer and blank rows all end at the border. [run]
- The question gets Claude's `│ ` gutter when it wraps, even on a 250-column terminal. [run: `single`, `w150`, `w250`]
- Text can touch the border with no space: a long label ends `colum│`, and a question row ends `| and |│`. [run: `bars`]
- The panel draws its own `│`, `───`, `❯ 1.`, `☐` and `Enter to select` text when the diff holds them. [run: `full-panel`]
- A preview box uses `│` too, and its right edge sits against the border (`││`). [run: `preview-1`, `preview-2`]
- Without a dialog, the panel stops above the full-width input box, so the cut rule below does not apply to the idle screen. [run]

## Parser results

A temporary test ran the real parsers on each capture, as captured and after the cut below. The test file was deleted afterwards.

| Capture | Case | `ParseAskDialog` as captured | After the cut |
|---|---|---|---|
| `single` | one question, long text | fail | correct |
| `multi-q1`, `multi-q3` | tab bar, single-select | fail | correct |
| `multi-q2`, `multi-q2-checked` | multi-select, `Next` row | fail | correct, including checkmarks and cursor |
| `full` (250 columns) | multi-select, `Submit` row | fail | correct |
| `w150`, `w250` | other widths | fail | correct |
| `full-panel` | panel full of fake dialog text | fail | correct |
| `bars` | `│` in labels and text | fail | reads, with the losses listed below |
| `preview-1`, `preview-2` | preview box | fail | **fail** |
| `bars-review`, `review-unanswered` | review screen | fail | **fail** |
| `control-preview`, `control-review` | same two, no panel | fail | fail (nothing to cut) |

All [run]. As captured, the parse stops at the tab bar, because the trailing `│` is read as an unknown tab. [code: `readTabs`]

Permission parsers on `question-detection-write-dialog.txt`:

| Parser | As captured | After the cut |
|---|---|---|
| `ReadDialog` | unreadable | `permission`, 3 options [run] |
| `ParseDialog` | nothing | **still nothing** [run] |

`ParseDialog` rejects any wrapped option, and option 2 wraps in the 110-cell column. [code: `dialog.go`] The chat card uses `ReadDialog`. The approve-by-request-id check and the Queue agent's `Pending` use `ParseDialog`, so the cut alone does not fix those two. [code: `holderanswer.go`, `pty.go`]

## Proposed cut rule

One function in `claudeui`, run on the screen rows at the start of `ParseAskDialog`, `ParseDialog` and `ReadDialog`:

1. In the first 3 rows, find the panel header: a `│` followed by spaces and `✕` at the end of the row, or by `N file(s) changed`. The regexp used was `│ *(✕ *$|\d+ files? changed|No changes this session)`.
2. Take `c`, the **display width** of the text before that `│` (`ansi.StringWidth`). Do not use a byte or rune index.
3. Check that every row has `│` at cell `c`. If one row does not, cut nothing.
4. Keep cells `[0, c)` of each row and trim trailing spaces.

Why it does not cut other bars:

- Gutters, preview boxes and tables do not start in the header rows and do not reach every row.
- All 14 captures taken beside the panel, plus the permission capture, matched at the expected cell. [run]
- No screen in `agentrunner/claudeui/testdata` and neither no-panel control matched. [run]
- Wide glyphs left of the border gave the right cell on a synthetic screen from gx's own terminal emulator. [run] No live Claude screen with wide glyphs was captured. [not confirmed]

### Limits

- It needs the visible screen from row 0. It does not work on a scrollback tail or a partial screen.
- A new Claude release that changes the header, the `✕` or the border glyph turns the cut off. The result is today's behaviour: unreadable, with no wrong read.
- A half-drawn frame, for example during a resize, fails step 3. Nothing retries the read today (see cause 5 in `question-detection-diagnosis.md`). [code]
- The `✕` row matched in every capture. `No changes this session` was not seen in this run. [not confirmed]
- A word longer than the column is split. The parser puts the rest of the label into the description. [run: `bars`] This is the parser's existing handling of wrapped labels.
- The borderless panel is out of scope.
- `ScreenText` still joins panel text between wrapped rows, so a screen anchor that wraps beside the panel could stop matching. [code] [not confirmed: no anchor was tested with a panel]

## Problems that remain after the cut

These do not depend on the panel.

1. **The review screen is unreadable on 2.1.332.** It ends at `2. Cancel`. It has no `Ready to submit your answers?` row and no `Enter to select` footer, and the parser needs both. [run: with and without panel] `submitReview` in `dialogkeys` parses this screen, so a web answer to a multi-question fallback card probably cannot finish. [code] [not confirmed: no web answer was run] The fake in `testutil/agentfake/tuiclaude/tui_askscreen.go` still draws both rows. [code]
2. The review screen can also show `⚠ Some questions are unanswered`. [run] `readReview` rejects a row before the first item. [code]
3. **The preview layout is unreadable.** Options share rows with the preview box, `Chat about this` has no number, and there is no `Type something` row. [run]
4. **`│` in content is lost.** `Normalize` removes it from questions and descriptions, and `askClean` removes a leading one. A label keeps it. [run: `bars`]
5. Because of 4, the released-question check may miss: `AskReleased` compares the screen question with the hook's text for equality. A question with `│` would then get a fallback card although it was released. [code] [not confirmed]
6. Even with a readable screen, the fallback card needs the message `input needed`, which 2.1.332 does not send (cause 2 in the diagnosis note). [code] The cut alone does not make this card appear.

## A note on scratch servers

gx reads its config from `$HOME/.config/gx/config.json` and ignores `XDG_CONFIG_HOME`. [code: `config/dirs.go`, `UserConfigDir`] A scratch server with the real `HOME` therefore loads the person's real config, which includes Telegram settings. The diagnosis note describes such a setup. Use a temporary `HOME`.
