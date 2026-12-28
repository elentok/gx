# The chat beside the slides

Research for `gx:presentations-change-by-chat/01`. Read at commit `f56bce39b`.

Claims come from reading the source, except two Codex and Claude facts that cite their docs.
Nothing was run. "Inferred" marks a conclusion that no code line or doc states.

## Summary

- Three verbs ping the server after a write, and the ping carries nothing.
- A gx chat id lasts through Restore, model switch, `/clear` and a server restart. Restart, New
  session and promote make a new chat.
- `AgentChat` is not the whole chat. The composer, the echoes and the send state are wired in
  `SessionView`, and focus reports in `AgentsPage`.
- The chat's layout follows the window width, not its column, so a sidebar gets the desktop layout.
- `ViewSwitch` has a fixed set of tabs and no "slides" tab.
- A message carries only text and images. Text that gx adds to it shows in the log and can break
  the echo.
- A new event needs a constant, one publish call and one listener in the page.
- Only `h`, `l`, left, right and Escape can clash.

## Writers and their chat

Every write goes through package `presentations` from `cmd/presentations`:

| Writer | Pings at |
| --- | --- |
| `gx presentations add-image` | `cmd/presentations/presentations.go:53` |
| `gx presentations save` | `cmd/presentations/presentations.go:85` |
| `gx presentations create` | `cmd/presentations/presentations.go:166` |

Callers of `POST /v1/presentations/changed` (`server/presentationlist/routes.go:29`):

- `Deps.ping` (`cmd/presentations/ping.go:14-22`), for the three verbs above. Best effort, 1 s
  timeout (`cmd/ticketref/ping.go:12`).
- `gx server presentations changed` (`cmd/serverapi/presentations/presentations.go:38`). It takes no
  arguments, so it names no presentation.
- Both use `apiclient/presentations.go:31`, which sends a nil body.

The server writes no presentation. It only lists, shows, serves images and commits. A hand edit of
`slides.json` (an Agent's file tool, or the Person) sends no ping.

`GX_AGENT_SESSION` is set by the chat holder (`nativerunner/holder/holder.go:190`), from
`--gx-session` (`server/sessions/sessions.go:404`). No presentation command reads it today.

| Who writes | Has the id? |
| --- | --- |
| Claude chat (web, TUI, CLI create, chat draft Start) | Yes. All go through `CreateSession` |
| Codex chat | Yes by default, see below |
| Design, initiative, start-design and Fix agent chats | Yes, same `CreateSession` |
| Queue agents, and other launches by `nativerunner` | No. `nativerunner/pty_launch.go:545` passes no `--gx-session` |
| Subagents of a chat | Yes, the parent's (inferred for the env: same process tree) |
| `claude -p` or `codex exec` started by a chat's shell | Yes, the parent's (inferred: env inheritance) |
| A CLI outside gx | No |

Codex filters the env of its shell commands by `shell_environment_policy`:

- `ignore_default_excludes` defaults to `true`, so no name is filtered by default
  (https://learn.chatgpt.com/docs/config-file/config-advanced). The page states no default for
  `inherit`.
- A policy in the Person's `config.toml` with `inherit = "none"` or `"core"`, or an `include_only`,
  would drop the variable (inferred from the same page).
- The setting `agents.codex-pass-env` overrides that policy (`harness/codex.go:420-425`). It is off
  by default.
- gx launches Codex with `--no-daemon`, so shell commands get the launch env (`harness/codex.go`,
  comment above the flag). The App Server pilot gets the same env (`nativerunner/holder/codexapp.go`,
  `server.Env = tui.Env`).

A stale id can leak into Queue agents:

- A detached server gets the caller's whole env (`cmd/serverctl/serverenv.go:19-23`). Nothing strips
  `GX_AGENT_SESSION` from it.
- Queue launches start from the server's env. `harness.LaunchEnv` strips only Claude and Codex ids
  (`harness/claude.go:92-103`).
- So after a chat's Agent runs `gx server restart`, Queue agents can carry that chat's id
  (inferred). Chat holders append their own id last, so they are not affected.
- The correct fix is to drop the variable where the server or the Queue launch builds its env.

Options to make gx know the chat, for ticket 02:

- **The ping carries the address and the chat id.** Needs: a request body, the `apiclient` method,
  the `gx server presentations changed` verb (flags or args), and the id read in `cmd/presentations`.
  A write with the server down is not remembered.
- **The CLI records the chat on disk with the write**, and the server reads it. Needs: a field or
  side file in the docs folder. It works with the server down. The docs repo would hold a
  machine-local id.
- **The server watches the docs folder.** Catches hand edits for the refresh, but cannot know the
  chat. It can only add to one of the above.

## Chat id and states

The id is six hex characters, the name of the state dir (`server/sessions/sessions.go:294-311`).

| Event | Same gx id? | Where |
| --- | --- | --- |
| Restore (resume) | Yes | `server/sessions/sessionresume.go:32-69` |
| Model switch, and its rollback | Yes, `Run` goes up | `server/sessions/sessionswitch.go:101-140`, `:212` |
| `/clear` | Yes. Only `ConversationID` changes | `server/sessions/sessionwatch.go:243-251` |
| Server restart, holder alive | Yes | `server/sessions/sessionresume.go:169-200` |
| Server restart, holder dead | Yes. Exited crashed, or auto-resumed once | `sessionresume.go:201-216`, `:265` |
| Charting handoff and vim relaunch | Yes, new conversation | `server/sessions/sessionhandoff.go:140-192` |
| Restart or "New session" on a failed chat | **No**, a new chat | `webui/src/agents/useRestartSession.ts` |
| Design promote | **No**, the old one is stopped | `server/designs/promotehost.go:48` |

Remove deletes the state dir (`server/sessions/sessions.go:750-771`). It also clears the chat's star.
Only an Exited chat can be removed, and `yes` stops a live one first (`server/sessions/targets.go`).
`remove-exited` removes all of them at once.

There is no "archive chat". Archive and Hold act on epics and Designs. They stop their chats with
`NoResume` (`server/workspacesdeps.go`, `StopSession`), so those chats become Exited and stay listed.
Archive also re-keys a chat's `Ticket`, never its id (`server/archive/archive.go:515`).

States a remembered chat can be in when the page opens:

- Gone: the id is not in the snapshot's sessions. Only a live snapshot may say so, as the cached one
  can be old (`webui/src/agents/AgentsPage.tsx`, `gone`).
- `starting`, `working` (also with background tasks only), `idle`, `blocked`, `rate-limited`
  (`server/wire/sessions.go:86-91`).
- `exited` clean (ended or stopped): Restore is offered. `exited` crashed: Restore, or only Restart
  after a quick re-crash (`server/sessions/chat/failure.go:28-37`).
- Exited and not restorable: its folder is gone, or a Codex rollout is missing
  (`server/sessions/sessionresume.go:95-112`).
- `first_prompt_pending`, a model switch in progress, `login_hold`, a Claude login error, stalled.
- Driven by gx (Design, Triage): the composer starts locked until the Person confirms
  (`webui/src/agents/SessionView.tsx`, `useComposerUnlock`).
- A harness other than Claude or Codex has no chat (`webui/src/design/chat.ts:30`).

## The chat outside the Agents page

### What holds what

| Part | Holds |
| --- | --- |
| `AgentChat.tsx` | message list, question sheet, Questions and Chat switch, notices, failure banner, `FileLinkProvider` |
| `AgentComposer.tsx` | prompt box, send, Send next, working card, Stop, history, images |
| `SessionView.tsx` | header, chat fetch, echoes, `useAgentChatView`, send reasons, composer lock, Progress column, links, focus requests |
| `AgentsPage.tsx` | route, session lookup, gone and creating states, focus report, subagent origin |

So a second place for the chat needs `SessionView` minus its header, not `AgentChat` alone. Options:

- **Extract the body of `SessionView` into one component** that the Agents page and the presentation
  page both use. It keeps one chat. This is the correct option.
- Copy the wiring into the presentation page. It is a second chat component in practice, which the
  Notes rule out.
- Render `SessionView` whole and hide the header by a prop. Needs less change, but the header's
  actions (Stop, Remove, Promote, links, Progress ring) need another home or are lost.

### Ties to the route, page or width

- **Focus and read marks.** `useFocusReport` is called in `AgentsPage.tsx:107`, not in `SessionView`.
  Without it the chat's Unread is not cleared, pushes are not held back, and subagent activity in the
  working card is not watched (`server/sessions/sessionfocus.go`, `watchedSession`). The Design page
  calls it too (`webui/src/stepped/SteppedPage.tsx`).
- **Header.** `SessionHeader` draws a `PageHeader`, which claims the shell header
  (`webui/src/page/PageHeader.tsx:45`). The presentation page already has one.
- **Height.** The Agents page uses `DetailPage fill`, which pins the page on phone and tablet
  (`webui/src/page/DetailPage.tsx`). The message list scrolls by itself
  (`webui/src/page/design/ChatCore.tsx:367-385`), so it needs a bounded parent. The presentation page
  uses no `fill`.
- **Navigation away.** Remove goes to `/agents` (`SessionView.tsx:59`). Restart goes to the new chat's
  page (`useRestartSession.ts`); `AgentChat` takes it as the `onRestart` prop. "Open design page" and
  ticket or file links in messages leave the page too.
- **Subagent pages.** Links go to `/agents/<id>/subagents/<call>?from=<origin>`. The back link accepts
  only `/agents/...` and `/d/...` origins (`webui/src/hrefs.ts:100`), so it cannot return to a
  presentation today.
- **Focus requests** come from router state (`webui/src/agents/promptFocus.ts`). The page would not
  get them, and needs none.
- **Drafts** are in `localStorage` per session id (`webui/src/drafts.ts`). Both pages would share one
  draft. No change needed.
- **Echoes and view picks** are component state or `useRemembered`. Echoes are lost if the chat
  unmounts.
- **Progress column.** 300 px plus margin beside the chat, when the device is desktop
  (`webui/src/agents/ChatProgress.tsx:104`, `:204-206`). It does not fit in a narrow sidebar.
- **Phone keyboard.** `useKeyboardOpen` drives the header (`SessionView.tsx`), the sheet padding
  (`AgentChat.tsx`), the composer's bottom gap (`ComposerCard.tsx`) and the Progress line. On a phone
  `ComposerCard` also stretches to the screen edges, measured from its parent
  (`webui/src/page/design/ComposerCard.tsx:42-75`).

### What reads the window width

`useWide` and `useDevice` read the viewport (`webui/src/useWide.ts`). In a narrow column on a desktop
these all act as on desktop:

| File | Desktop behaviour in the sidebar |
| --- | --- |
| `AgentComposer.tsx` | Cmd+Enter sends, 3 rows |
| `sendSlot.tsx` | the "Cmd+Enter to send" hint takes width |
| `InterruptControl.tsx` | Escape opens the Stop confirm |
| `ComposerCard.tsx` | no edge stretching (right for a sidebar) |
| `history/useSessionHistory.tsx`, `HistoryPopup.tsx` | desktop popup |
| `ui/expandable-text/LargeEditor.tsx` | desktop editor |
| `ChatProgress.tsx` | the 300 px column |
| `ChatLinks.tsx`, `SessionActions.tsx` | desktop popover and menu |
| `SessionView.tsx` | shorter subtitle, no inset phone toolbar |

`ScreenModal.tsx` uses `md:` breakpoints, but it is a modal over the page, so that is fine.

Options for the condensed mode:

- **An explicit condensed prop or context** that the width-bound parts read (Progress, hint, header).
  It keeps desktop keys. This is the cleaner option.
- Force `WideContext` and `DeviceContext` to phone for the sidebar. The contexts exist
  (`useWide.ts:4`, `:10`), but this drops Cmd+Enter and Escape on desktop, and makes `ComposerCard`
  stretch past the sidebar to the screen edges. It is a workaround.
- CSS container queries in the chat parts. Covers looks only, not the branches on `useWide`.

## Tabs

`ViewSwitch` (`webui/src/page/stepped/ViewSwitch.tsx:55`):

- Views: `ChatView = "status" | "questions" | "slices" | "chat"`.
- Props: `withStatus`, `round` (adds "Questions (n of m)"), `slices` (adds "Slices (n)"), `waiting`
  (lights Questions), `menu`. "Chat" is always there. It has no free list of tabs.
- The Design page passes `withStatus` and `slices` from `SteppedPage.tsx:252`, and keeps the pick in
  `useChatView` (`webui/src/stepped/useChatView.ts`), keyed by session and round. A new round opens
  Questions.
- The Agents chat renders it only while a card is open (`webui/src/agents/AgentChat.tsx:210-250`),
  with the pick in `useAgentChatView`.

For a phone on the presentation page:

- There is no "slides" segment. It needs a new prop or a list of tabs, plus a gallery entry
  (`webui/src/gallery/catalog.ts:261`).
- `AgentChat` draws its own switch. A page switch for Slides and Chat plus the inner one gives two
  rows. Options: **the page owns one switch and passes the view down** (one row, needs `AgentChat` to
  take the switch from outside), or two rows (little change, poor look).
- Keep both views mounted to keep echoes. But `useSlideFit` measures layout sizes and runs only when
  the slide changes (`webui/src/presentations/useSlideFit.ts`). A save that arrives while the slides
  are `display: none` would be fitted with zero sizes and not measured again on show (inferred). Hide
  them another way, or remeasure on show.

## Sending a message

Path:

1. `AgentComposer` calls `usePromptSend` (`webui/src/design/usePromptSend.ts`).
2. `postPrompt` posts `SessionPromptRequest` to `POST /v1/sessions/prompt`
   (`webui/src/design/prompt.ts`).
3. `promptSession` validates, joins any held Next prompt, checks `last_message`, saves the text to
   Sent history and calls `typeNow` (`server/sessions/prompt/sessionprompt.go:54-180`).
4. `sendPrompt` types it into the harness's terminal (`server/sessions/prompt/send.go`).

Extra context today: none. The request has `text`, `images` and flags
(`server/wire/sessions.go`, `SessionPromptRequest`). Other send paths are answers
(`/v1/sessions/answer`), the queued Next prompt (stored as text and images, typed at the next idle)
and a new chat's first prompt.

Text that gx already adds or hides:

- Adds: `/clear` and `/gx-design` for Continue, the promote command, the round answer text built from
  the sheet, and a held Next prompt joined before the new text
  (`server/sessions/prompt/nextprompt.go:28-65`).
- Adds outside the message: a system prompt sentence for chats (`harness/systemprompt.go:35`;
  `developer_instructions` for Codex), and a `PostToolUse` `additionalContext` note for implement
  agents (`cmd/agent/agent_context_note.go`).
- Hides: Claude meta lines, attachments, `<local-command` and `<task-notification>` lines, and image
  chips (`transcript/chat.go:419-475`); Codex developer messages and injected `# AGENTS.md` and
  `<environment_context>` messages (`codexsession/chat.go:97`, `:285`). Nothing hides a part of a
  person's message.

Echoes: `echoMatches` compares the echo and the transcript prompt after removing image chips, edges
and whitespace runs (`webui/src/agents/SessionView.tsx:378-396`). It needs an equal text. If gx adds
words to the typed text and the echo does not hold them, the message shows twice and the echo stays.

Options to tell the Agent the slide, for ticket 03:

- **Visible text** added by the page before it posts. Needs: the echo built from the same text. The
  words show in the log and in Sent history, and a queued message keeps the slide of the time it was
  written.
- **A request field, and the server types a marked block.** Needs: a new field, a place in
  `NextPrompt` for queued messages, a strip rule in both transcript readers (Claude and Codex) and in
  the stale and echo checks. Typed text still shows in the terminal.
- **Hidden context from a `UserPromptSubmit` hook.** Claude Code wraps `additionalContext` in a system
  reminder that is not shown as a chat message, and saves it in the transcript
  (https://code.claude.com/docs/en/hooks). Codex adds it as developer context
  (https://learn.chatgpt.com/docs/hooks), and gx's Codex reader hides developer messages. Needs: the
  hook in both launches (chats started before the upgrade lack it until relaunched), and the server
  holding the slide until the hook asks by `GX_AGENT_SESSION`. It also fires for text typed in the
  terminal. Neither harness was probed: how the saved text looks in a transcript or rollout is not
  checked.

## Starting a chat with a first prompt

| Control | Call |
| --- | --- |
| New chat form (`openNewAgent`: palette, footer, Leader `C`, Agents empty state) | `POST /v1/sessions/create` (`webui/src/agents/NewSessionForm.tsx:214`) |
| Restart on a failed chat | the same, no prompt (`useRestartSession.ts`) |
| Chat draft page, then Start | `POST /v1/agents/drafts/create`, `/save`, `/start` (`webui/src/design/chatDrafts.ts`) |
| Fix agent dialog, backlog Start design, initiative Start | their own routes, which build the prompt on the server |

- The web create body takes `project`, `dir` or `worktree`, `name`, `prompt`, `tier`, `harness`,
  `model`, `effort`, `workspace` (`server/sessions/sessionwebcreate.go:18-45`). It answers the new
  session id.
- `openNewAgent` takes no prefill (`webui/src/shell/newItemOpen.ts`). The draft create route takes
  `project` and `brief` (`server/wire/ops/chatdrafts.go:48`), but the web client sends an empty brief.
- The web create needs a project root or worktree from `/v1/projects/worktrees`. A project with no
  repo in its project file is not listed (`server/projects/projectworktrees.go:41-43`), so no web chat
  can start for its presentations. `scratch` is listed when its workspace folder exists.

Options for "a new chat about this presentation":

- Post to create directly with a fixed prompt. One click, but the page must pick the folder, harness
  and model.
- Open the New chat form prefilled. Needs: a prefill argument for `openNewAgent`.
- Create a chat draft with a brief and open it. Needs: a brief argument in the web client only.

None of these makes gx remember the new chat: it has not changed the presentation yet.

## Events

Server:

- A constant in a `server/wire` package, and one publish: `events.Publish(type, address)`
  (`server/broker/broker.go`). Events reach every client. Nothing is stored beyond a 256-event replay.
- `presentationlist.Routes` gets a publish function from `server/routes.go:126`.
- The ping must carry the address. It has no body today.
- Today the handler answers 500 when the commit fails (`server/presentationlist/routes.go:30-36`). The
  file is already written then, so the publish should not depend on the commit.

Web:

- `make web-types`, and a `tygo.yaml` entry: the `presentationlist` block includes only
  `presentationlist.go`.
- A listener with `conn.onEvent((address, type))`, filtered by type **and** address, that also
  refetches on `RESYNC_EVENT` and on a reopened stream.
- The connection already refetches the snapshot on every event (`webui/src/connection.ts`, `consume`).

Closest example: `useDiffComments` (`webui/src/diff/useDiffComments.ts:24-52`) with
`diffwire.EventCommentsChanged`, published at `server/diff/comments.go:122`.

Hooks that look close but need care:

- `useFetched` with a `conn` refetches on **every** event, with a debounce that restarts
  (`webui/src/refetch.ts:10-30`). The presentation page passes no `conn`
  (`webui/src/presentations/PresentationPage.tsx:46`), so it refetches nothing today. Its `retry` is
  stable and can be called from a filtered listener.
- `useDetail` (`webui/src/ticket/detail.ts:89`) refetches on any event whose address matches, of any
  type. An epic address (`project:name`) has the same shape as a presentation address.

After a refetch the view keeps `?n=`, so the same slide number stays. An inserted or removed slide
moves what the number shows. That is ticket 04's ground.

## Keys

The page listens on `window` for `h`, `l`, left, right and Escape
(`webui/src/presentations/PresentationPage.tsx:122-139`). It stands down for text fields, layers, open
menus and dialogs, modifiers and `defaultPrevented`.

| Chat keys | Where | Clash |
| --- | --- | --- |
| Cmd/Ctrl+Enter, Cmd/Ctrl+G, completion keys | prompt box | none, text target |
| `j`, `k`, up, down, `n`, `p`, `N`, Escape in a field | question sheet (`QuestionSheet.tsx:160-205`) | none on these keys |
| up, down, Home, End | a focused message (`webui/src/design/chatTimed.tsx:133-146`) | none |
| Escape, capture phase on `window` | Stop confirm (`InterruptControl.tsx:34-50`) | see below |
| Leader key | `shell/ChordHost.tsx` | none, it stops the event |

- **`h`, `l`, left, right** change the slide while focus is on any non-text part of the chat: an answer
  button of the question sheet, a focused message, a tab, a scrollable code block or table. The page
  also takes left and right away from such a block's own scrolling. Fix options: **the page takes these
  keys only when focus is in the slide area or on the body** (correct), or the chat column stops them.
- **Escape**: with a desktop width and a working Agent, Escape anywhere on the page opens the Stop
  confirm, also when the Person looks at the slides. In full screen the overlay is a layer, so only
  leaving full screen happens (`webui/src/design/escOpensInterrupt.ts`).
- **Swipe**: the slide surface owns its swipes (`data-no-sidebar-swipe`). A right swipe on the chat
  opens the sidebar, as on the Agents page.

## Map notes to correct

- "Every chat that gx starts has its own id in `GX_AGENT_SESSION`": true for chats. Queue agents get
  none, and can inherit a stale one.
- "The chat on the Agents page is a component of its own (`AgentChat.tsx`)": `AgentChat` has no
  composer and no send state. The whole chat is `SessionView` with `AgentChat` and `AgentComposer`.
- "The presentation page loads its data with `useFetched`, which can fetch again on server events":
  only with a `conn`, which the page does not pass. With one, it refetches on every event.
- "The same tabs that switch between Questions and Chat today": they show only while a card is open,
  and they have no slides tab.

The other notes match the code.

## Risks

- Remembering a Queue agent's write under a stale, inherited chat id.
- A refetch while the slides are hidden leaves a badly fitted slide on a phone.
- Slide context added to the message shows the message twice.
- Arrow keys in the chat change slides.
- Escape on the page offers to stop the Agent.
- Chat actions (Restart, Remove, subagent links) leave the presentation page.
