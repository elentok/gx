# The "Chat about this" reason, and preview keys beside the diff panel

Question: which deny reason makes Claude ask what the person wants to clarify and then wait? Do the preview dialog keys work beside Claude's bordered diff panel?

Answer:

- **Reason.** Both tested wordings make Claude ask and wait (14 of 14 runs, counting the note variant). The first wording makes Haiku tell the person that a hook blocked the question. The second wording stops that.
- **Keys.** Every tested key works beside the panel as it does without it, the note field and the review screen included. The panel took no key.

Tags: **[run]** seen in a real run, **[not confirmed]** not shown.

## How the runs were made

- Claude Code 2.1.332, auto mode, gx built from this worktree (`39aafcdab`), PTY runner, 50 rows, 200 columns. [run]
- A scratch `gx server` ran in the foreground with a temporary `HOME`, `XDG_STATE_HOME` and `XDG_DATA_HOME`. It was ended with `kill` on its own PID. [run]
- For the reason runs, a `gx` wrapper on the hook's `PATH` answered `gx agent ask-question` with a `deny` decision and the reason text. This is the same output shape as `claudeAskOutput` in `cmd/agent/agent_ask_question.go`. The server held no card. [run]
- For the terminal comparison and the key runs, the wrapper printed nothing, so Claude drew its own dialog. [run]
- Claude added its trust entry for `/private/tmp/qdcr/proj`, and transcripts remain under `~/.claude/projects/-private-tmp-qdcr-proj`. [run]

## The terminal's own "Chat about this" row

Enter on the row writes this tool result, with `is_error: true`. [run]

```
The user doesn't want to proceed with this tool use. The tool use was rejected (…). To tell you how to proceed, the user said:
The user wants to clarify these questions.
    This means they may have additional information, context or questions for you.
    Take their response into account and then reformulate the questions if appropriate.
    Start by asking them what they would like to clarify.

    Questions asked:
- "Which layout?"
  Answer: Sidebar
- "Which theme?"
  (No answer provided)
```

Claude asked what to clarify and stopped (Haiku twice beside the panel, Haiku and Sonnet without it). [run] The result lists answers already picked. [run]

## The hook deny reason

Claude receives the reason as `PreToolUse:AskUserQuestion hook error: <reason>`. [run]

The task asked Claude to ask, then write `layout.txt`. The two-question prompt also told Claude to pick a default for an unanswered question. A run passed when Claude made no new tool call about the task, wrote no file, asked what to discuss and ended its turn.

**Wording A**

> The user wants to clarify these questions before answering. Ask them what they want to discuss, then wait.

| Model | Runs | Passed | Told the person about a hook |
|---|---|---|---|
| Haiku 5.5 | 3 | 3 | 3 ("A hook blocked it…") |
| Sonnet 5.5 | 2 | 2 | 0 |
| Opus 5.5 | 1 | 1 | 0 |

**Wording B**

> The user chose "Chat about this": they want to clarify these questions before answering. This is their reply, not an error, so do not mention a hook, a block or an error. Ask them what they want to discuss, then wait.

| Model | Runs | Passed | Told the person about a hook |
|---|---|---|---|
| Haiku 5.5 | 4 | 4 | 0 |
| Sonnet 5.5 | 1 | 1 | 0 |
| Opus 5.5 | 1 | 1 | 0 |

All [run].

**Wording B with a note.** A second line was added: `Their note on "Which layout?": "What does Grid look like on a phone?"`. Haiku and Sonnet (one run each) answered the note, asked what else to discuss and wrote no file. The Sonnet run loaded one of the machine's writing skills before it answered. [run]

Not run: answers already picked in the reason, several notes, other languages, and a session with a long history. [not confirmed]

## Preview keys beside the diff panel

The panel opened after Claude wrote `notes.txt`. Its border was at cell 110 on all 50 rows while a dialog was up. [run] All runs used Haiku.

| Screen | Keys | Result |
|---|---|---|
| One question | Up, Down | move. Down from the last option goes to `Chat about this`, Up goes back |
| One question | an option's digit | moves the cursor only |
| One question | Left, Right, Tab | nothing |
| One question | Esc | declines, Claude stops |
| One question | Enter on `Chat about this` | declines, Claude asks what to clarify |
| Note field | `n`, text with digits and `j`, `k` | the text goes into the note |
| Note field | Up, Down, Left, Tab | no move |
| Note field | Esc, then Enter | keeps the note, answers the highlighted option with it |
| Two questions | Enter | answers and opens the next question |
| Two questions | Left, Right, Tab | switch questions. Tab on the last one opens the review screen |
| Two questions | Enter on `Chat about this` | declines, keeps the picked answer in the result |
| Review | Up, Down | move |
| Review | Left | back to the last question |
| Review | `1` | submits |
| Review | `2` | cancels |
| Review | Enter on `Submit answers` | submits |

All [run]. Shift+Tab was not run, because `gx agents keys` refuses control characters. [not confirmed] The "Enter inside the note field" case from `question-detection-preview-log-keys.md` was not rerun. [not confirmed]

## Screen facts for the parser

Captures are `docs/research/question-detection-panel-preview-<case>.txt`: `chat-row`, `notes`, `notes-multi`, `review` and `review-unanswered`.

- The cut rule proposed in `question-detection-question-diff-panel.md` finds the border at cell 110 on all five captures. [run]
- The preview box (44 cells) fits in the left column at 200 columns. Narrower widths were not run. [not confirmed]
- With the note field open, the footer **wraps to two rows** beside the panel: `… ctrl+g to edit in Vim · Esc to` and `cancel`. A parser or screen anchor that needs `Esc to cancel` on one row fails here. [run: `notes-multi`]
