# Preview drawings in the session log, and the preview keys

Question: Claude's preview question dialog is `AskUserQuestion` with a `preview` field on its options. While it is open and gx has no hook data, does the session log already hold every drawing? And which keys answer it?

Answer:

- **The log, only sometimes.** If a `PreToolUse` hook ran for the call and has returned (gx released it, or it failed), the log gets the question with every preview shortly after the dialog shows. While a hook holds the call, the log does not have it. With no hook installed, the log gets it only after the answer.
- **The keys.** Up and Down move, and Enter answers. Digits only move the cursor. There is no free-text row. In a dialog with several questions, Tab, Shift+Tab, Left and Right switch questions, and the review screen acts on `1` and `2` at once.
- **gx today cannot answer it.** `ParseAskDialog` reads none of these screens. It also cannot read the review screen, and the key sender then reports success while the dialog stays open.

Tags: **[run]** seen in a real run, **[code]** read in gx source, **[not confirmed]** not shown.

## How the runs were made

- Claude Code 2.1.332, Haiku 5.5, auto mode, gx built from this worktree (`ca0f5a1d3`), PTY runner, 50 rows, 200 columns. [run]
- A scratch `gx server` ran in the foreground with a temporary `HOME`, `XDG_STATE_HOME` and `XDG_DATA_HOME`. A `claude` wrapper gave Claude the real `HOME`, and the temporary `HOME/.claude` linked to the real one. `gx server start`, `stop` and `restart` were never run. The scratch server was ended with `kill` on its own PID. [run]
- Four hook setups. [run]
  - **Held.** The normal plain chat. `gx agent ask-question` holds the call.
  - **Released.** The same, then `gx agents answer` with `"release": true`.
  - **Failed.** A `gx` wrapper on the hook's `PATH` exited 1 for `agent ask-question`.
  - **Not installed.** The `claude` wrapper removed gx's `AskUserQuestion` hook from `--settings`.
- A monitor polled the transcript every 20 ms for new complete lines, and the screen about every 150 ms. "Written" below means the time the monitor saw the line, not the line's `timestamp` field. [run]
- Keys were sent with `gx agents keys`. The key sender test called `dialogkeys.Answer` from a temporary test, added with `go test -overlay`, against a live scratch session. It skips the server's card check. [run]
- Claude added its trust entry for `/private/tmp/qdpk/proj`, and transcripts remain under `~/.claude/projects/-private-tmp-qdpk-proj`. [run]

Captures are `docs/research/question-detection-preview-<case>.txt`: `single`, `chat-row`, `notes`, `multi-q1`, `multi-q2`, `multi-review`, `multi-review-unanswered` and `sender-review`.

## The session log

### When the line is written

| Hook setup | Question in the log while the dialog is open? | Measured |
|---|---|---|
| Held | no (no terminal dialog yet) | absent after 17 s and 98 s of holding [run] |
| Released | yes | 140 ms before to 240 ms after the dialog showed, 135 to 315 ms after the release, 6 runs [run] |
| Failed | yes | 220 to 670 ms after the dialog showed, 5 runs [run] |
| Not installed | **no** | absent in 4 runs of about 11 s and 1 run of 100 s. Written 150 to 300 ms after the answer, together with the result [run] |

- The line's `timestamp` is when Claude produced the message, not when it wrote the line. In the 98 s run the line carried `19:34:25.163` and reached the file at `19:36:03.547`. [run]
- This changes how to read `question-detection-diagnosis.md`. Its "T0" is that field, so it does not show that the line was in the file while the hook held. [run]
- Why the line waits is [not confirmed]. A returning hook seems to make Claude write its queued lines.
- The runs used one machine with the person's Claude settings and plugins. Another setup could write the line at another time. [not confirmed]
- A gx hook that exits because the server is unreachable, or that hits the 600 s timeout, was not run. [not confirmed]

### How to find the entry

- **File.** `~/.claude/projects/<cwd with separators as dashes>/<session id>.jsonl`. The session id is `conversation_id` in the gx session's `meta.json`, and `sessionId` in `~/.claude/sessions/<pid>.json`. Both matched the file name. [run] gx already builds this path with `transcript.PathIn`. [code] `/clear` and a model switch were not run. [not confirmed]
- **Entry.** One line per content block. A `thinking` block of the same message gets its own line with the same `message.id`. [run]

```json
{"type":"assistant","isSidechain":false,"timestamp":"…","uuid":"…",
 "message":{"id":"msg_…","content":[{"type":"tool_use","id":"toolu_…","name":"AskUserQuestion",
   "input":{"questions":[{"question":"…","header":"…","multiSelect":false,
     "options":[{"label":"…","description":"…","preview":"line1\nline2"}]}]}}]}}
```

- **Ids.** `tool_use.id` is the same id as the hook's `tool_use_id` and gx's held card id. [run]
- **Full text.** The previews are the model's input, so the screen's wrapping does not affect them. An earlier transcript from the diff panel probe holds a 579-character preview with a 554-character line. [run] Very large previews were not tried. [not confirmed]
- **Answered.** A later `user` line has a `tool_result` with that `tool_use_id`. `toolUseResult.answers` and `.annotations` (`preview`, `notes`) carry the answer. A decline or Esc writes the result with `is_error: true`. [run]

### Telling the open entry from an old one

Take the `AskUserQuestion` calls that have no `tool_result`, then **require the question text and the option labels to equal the screen's**. Neither step is enough alone.

- "Newest call" is wrong. While the current call is not written yet, the newest one in the file is an older, answered one. It can have the same question and labels. [run: repeated questions]
- "Any call without a result" is wrong. After Claude was stopped with the dialog open and then resumed, the file kept the call with no result. The result, `[Tool call interrupted: …]`, reached the file only with the next prompt. [run] By the time the next dialog was open, the old call had its result. [run]
- Position is wrong with parallel calls. Two `AskUserQuestion` calls in one response were both held. After the first release, the file held both with no result, and the screen showed the second call. [run]
- If nothing matches, the line is not there yet, or never will be before the answer. The card has to wait and read again, or show only the highlighted drawing.

## The keys

### One question

| Key | On an option row | On `Chat about this` |
|---|---|---|
| Up, Down | move, no wrap. Down from the last option goes to `Chat about this` | Up goes back to the last option |
| an option's digit | moves the cursor to that option, **no answer**. A number with no option does nothing | `1` did nothing |
| Enter | answers with the highlighted option | declines with "the user wants to clarify", and Claude asks what to clarify |
| `n` | opens the notes field | nothing |
| Tab, Shift+Tab, Left, Right | nothing | not tried |
| Space, `j`, `k`, `0`, `9` | nothing | not tried |
| Esc | declines, and Claude stops and waits | same |

All [run]. Only `2` was tried as an option's digit, and `4` and `9` as digits with no option. Letters other than `j`, `k` and `n` were not tried. [not confirmed]

Screen facts that matter for a parser:

- Only the highlighted option's drawing is on screen. [run]
- Option **descriptions are not shown** in this layout. [run]
- `Chat about this` has no number, and there is no `Type something` row. [run]
- On `Chat about this` there are **two `❯` markers**, one on the last option and one on the chat row. The chat row wins. [run: `chat-row`]

### Notes

- In the notes field, typed characters, digits included, go into the note. Up, Down, Left and Tab do not move to another option or question. The footer adds `ctrl+g to edit in Vim`. [run]
- Esc leaves the field, keeps the note and keeps the dialog open. [run]
- There is one note per question. It stays when the cursor moves and is sent with whichever option is chosen. [run]
- **Enter inside the field can send no option.** On a question where the cursor was never moved, `n`, text, Enter answered `(notes only)` (two runs). After Down, Down then Up, or a digit, the same keys chose the highlighted option with the note. [run]
- Esc then Enter chose the highlighted option with the note, also with an unmoved cursor. This is the safe order. [run]
- The review screen does not show notes. [run]

### Several questions

| Key | Effect on a preview question |
|---|---|
| Enter | answers it and opens the next question. After the last question, opens the review screen |
| Tab, Right | next question, then the review screen. Stops there |
| Shift+Tab, Left | previous question. Stops at the first |
| digits | move the cursor only |
| `Chat about this` + Enter | declines the whole call. The result keeps the answers already given |
| Esc | declines the whole call |

All [run]. The footer adds `Tab to switch questions`. A revisited, answered question shows `✔` beside its choice. A multi-select question in the same call has the normal layout, with `Type something`, a `Submit` row and a numbered `Chat about this`. [run: preview and multi-select mixed]

### The review screen

| Key | Effect |
|---|---|
| `1` | **submits at once**, wherever the cursor is |
| `2` | **cancels at once** (declined) |
| Enter | on `Submit answers`, submits. That row is highlighted when the screen opens. Enter on `Cancel` was not run |
| Up, Down, `j`, `k` | move, with wrap |
| Left | back to the last question |
| `n`, Tab, Space, `3`, Right | nothing |

All [run]. With nothing answered, the screen says `⚠ Some questions are unanswered`, and Submit returns "The user did not answer the questions." Esc on this screen declined the call. [run]

## What gx's key sender does with this

The sender is `server/sessions/prompt/dialogkeys`.

| Point | Result | Evidence |
|---|---|---|
| Any preview screen or review screen | `ParseAskDialog` fails on all 12 saved screens | [run] |
| Answer to an open preview dialog | refused, `the dialog on screen is not the one the card shows`, no key sent | [run] |
| Last answer of a two-question call without previews | **reports success and leaves the review screen open**. `submitReview` returns nil when the screen does not parse | [run: `sender-review`] |
| Moving with Up and Down, then Enter | these keys answer a preview question | [run] |

If only the parser learned the preview layout, these would still fail. All [code], none run:

- **The last option would be refused.** The parser marks the last numbered option as `Other`, and `dialogPicks` accepts picks only below it. Picking the last drawing gives `choice N is not an option`.
- **Free text has no row.** A text answer would be typed at the dialog. Keys are ignored except digits, which move the cursor, and `n`, which opens the notes field and takes the rest of the text. `typeOther` would then stop on its check, with the dialog changed.
- **Notes are dropped.** The keystroke path never reads `SessionAnswer.Note`. Only the held-hook path sends it.
- **`Chat about this` has no choice id.** The card cannot pick it.
- **`rowOf` fits.** With no `Next` row, the chat row is `len(options)`, which matches the screen. The parser must give the chat marker priority over the second `❯`.
- **`submitReview` needs a new reader.** The 2.1.332 screen has no `Ready to submit your answers?` row and no footer. Its two keys are known: Enter on `Submit answers`, which is where the cursor starts. A review screen that does not parse should be a refusal, not success.

A key order that matches the runs: move with Up or Down to the option, then, only if there is a note, `n`, the note, Esc. Check the cursor, then press Enter.

## Not confirmed

- Why Claude delays the log line, and whether other versions or settings delay it the same way.
- The log timing when the server is unreachable or the hook times out, and with subagents, `/clear` or a model switch.
- A web answer through the server's API to a screen-read card. On 2.1.332 that card does not appear (cause 2 in the diagnosis note).
- Notes with line breaks, very long notes, and previews taller than the screen.
- `ctrl+g`, Ctrl+N, Ctrl+P and paging keys.
- Narrow terminals, and the preview keys beside the diff panel.

## Open design questions

- A released call has already passed through gx's hook. Should gx keep the hook's previews, so the log is needed only when the hook never reached the server?
- With no hook installed, the log cannot supply the drawings. Is the highlighted drawing enough, or may gx press Up and Down in the person's terminal to read the others?
- Should the screen-read card offer a note and `Chat about this`, and drop free text for preview questions?
