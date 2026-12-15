# Can gx continue an agent's session after a rebase

Ticket: gx:rebase-mid-implement/01. gx code read at `1b8eb258b` (branch `rebase-mid-implement-design`).
Claude Code docs read on 2026-12-15. No live probe was run: every gx fact below is from source.

## Short answers

1. **Yes, it is possible, but gx has no path that does it today.** After a stop, a WIP commit and a
   rebase, gx can start the same Claude conversation again (`--resume <id>`) on both runners, and the
   same Codex conversation on the pty runner. The worktree path and the branch name do not change in a
   rebase, so the agent's cwd is the same. Only git content under the cwd moves.
2. **Today only two paths resume a conversation after the agent is gone**: the answer path (a ticket
   whose latest question has an answer) and gx's own in-run relaunches (dead holder, hung pane, Login
   hold). **Retry, Relaunch, reclaim of a dead agent and every `stop-and-pause` kind start cold.** Reclaim
   after a server restart keeps the conversation only because the agent process never stopped.
3. **herdr is not an agent runner.** The only runners are `headless` (Claude only) and `pty` (Claude and
   Codex). ADR 0048 removed the herdr runner.
4. **Nothing tells a resumed agent that its branch moved.** A cold launch can carry a launch note, and
   there is a place for one more note. A resumed Claude does **not** read a changed launch note (its system
   prompt is recorded on the first request). A resumed Codex keeps its first sentence too. A rebase notice
   for a resumed agent must be a user turn: `OneIteration.ResumePrompt`.
5. **A gap the action must close**: the ticket's `session_ids` list is written only by the finish and
   pause paths, never at launch and never by the stop path. The id of the stopped agent is in the
   registry's `TrackedRun` and in the `IterationStarted` run-log event. The action must record it before
   it stops the agent.
6. **Plain recommendation.** The correct design is "stop, WIP commit, rebase, then resume the same
   session with a rebase prompt, and cold start with a rebase note when resume is not possible". A cold
   start for every ticket (reuse Relaunch with a note) is the quick workaround. It works with no new
   resume code, but it throws away the agent's conversation and its context.

## Resume paths today

| Path | Keeps the conversation | Source |
|---|---|---|
| `ResumeIteration` (`ralphloop/lifecycle.go:224-236`) | Not about the agent. It rebuilds the worktree handle (`Path`, `Branch`, `Label`, `base`) and touches no git and no agent. | `ralphloop/lifecycle.go:224-236` |
| Reclaim after a server restart | **Yes, when the agent process is still alive.** `reclaimNative` reattaches the live holder or process (`Reattach`, `VerdictLive`) and the session carries on. | `server/sched/reclaim.go:171-270`, `nativerunner/reattach.go:42-85` |
| Reclaim of an agent that died while the server was down | **No.** `VerdictDied` pauses the ticket `agent-died-while-server-down`. The code comment says "gx never resumes it on its own, so no work is repeated by surprise". | `nativerunner/reattach.go:27-30`, `server/sched/reclaim.go:221-232` |
| Reclaim of an agent that finished | N/A: it goes to the finish path. | `server/sched/reclaim.go:217-219,253-256` |
| `ResolveRun` (`reclaim.go:461-499`) | Builds the run's `OneIteration` and calls `mode.Resume(..., t.Base)`, which is `ResumeIteration`. The base is the SHA saved at launch (`TrackedRun.Base`). | `server/sched/reclaim.go:461-499` |
| Retry and Relaunch (`ticketwrite.Writer.Relaunch`) | **No. Cold start.** It stops any live agent (`SettleLive`, line 113-118), closes the pause round, then `ClaimAndLaunch`. The claim sets `ResumeSessionID` only from `AnsweredSession`, which is "" unless the latest question has an answer. The earlier `session_ids` stay in the frontmatter but are not used. | `server/ticketwrite/verbs.go:73-148`, `server/sched/run.go:75,187-191`, `server/sched/launch.go:379-392` |
| Retry on a pause whose agent is still live (zero-commit, blocked-pane, background-task-gate, classifier-outage) | Not a restart at all: the live agent gets a `Prompt` (text in `schema.RetryPrompts`). | `server/ticketops/retry.go:56-105`, `server/ticketops/repair.go:374-390,553-594`, `tickets/schema/pause.go:54-66` |
| Answer-pause resume, agent still live | The answer is delivered to the live agent with `runner.Prompt`. No new process. | `server/ticketops/answer.go:174` |
| Answer-pause resume, agent gone | **Yes.** The claim reads the last `session_ids` entry (`AnsweredSession`) and sets `ResumeSessionID`, unless the earlier run was under another harness (`EarlierRunHarness`) or `canResume` is false. The launch sends the normal skill prompt again, because `ResumePrompt` is empty. | `server/sched/run.go:75,167,184-191`, `server/sched/launch.go:224-226,379-392` |
| gx's own relaunch of a dead holder, a hung pane, a Login hold | **Yes**, in the same run, with `ResumeSessionID` set. The Login-hold resume sends the prompt "continue". | `server/sched/run.go:419-432,456-465,544-557,574-605` |
| `Stopper` (budget kill, process storm, overdue) | **No.** It stops the session, closes the round and pauses (`budget-killed` etc.). These pauses offer Retry and Start over, and Retry is a cold start. This is the closest precedent for a "stop on purpose", and the right place to hook a new stop kind. | `server/runs/stop.go:41-101`, `tickets/schema/pause_verbs.go:171,191-192` |
| Start over | **No.** It clears `session_ids` and moves the branch to an attic ref. | `tickets/ticketlog/startover.go:31` |

A failed resume does not fail the launch: `launch` logs "resume failed, cold-starting" and starts again
with no `ResumeSessionID` (`server/sched/launch.go:256-266`). The `IterationStarted` event records
`Path: "resumed"` or `"cold-start"` (`server/sched/launch.go:285-292`).

### Where the session id lives

- `schema.Ticket.SessionIDs` (`session_ids` frontmatter) is appended only by `ticketops.AppendSessionID`
  (`ralphloop/ticketops/claim.go:142`), and its only caller is `supervise.RecordLiveSession`
  (`ralphloop/supervise/recordlivesession.go:25-38`). That runs in the finish and pause paths
  (`ralphloop/lifecycle.go:275,463,506,548`). It needs the agent to be still live.
- `Stopper.pause` (`server/runs/stop.go:77-101`) and the `settleRun` stop branch
  (`server/sched/run.go:646-664`) do not call it. A ticket stopped that way has no new `session_ids`
  entry.
- The id is available elsewhere: `TrackedRun.Session.SessionID` in the registry, and the run-log event
  `IterationStarted` (`AgentSession`, `server/sched/launch.go:289-292`).
- Claude's id is chosen by gx at launch (`--session-id <uuid>`, `nativerunner/pty.go:157-163`,
  `nativerunner/headless.go:113-119`). Codex's id comes from its SessionStart hook
  (`nativerunner/pty_launch.go:201`) and `Status.SessionID`.

## Runners

- **Only two runners exist**: `ChoiceHeadless` and `ChoicePTY` (`agentrunner/select.go:11-16`). The
  `herdr` package is a workspace wrapper (`herdr/herdr.go:1`). ADR 0048
  (`docs/adr/0048-herdr-is-a-multiplexer-not-an-agent-runner.md`) says herdr is not an agent runner, and
  ADR 0044 is superseded in its herdr clause.
- **`StartOptions.ResumeSessionID`** is the one resume switch: "Claude resumes on both runners, Codex only
  on the pty runner" (`agentrunner/agentrunner.go:59-62`). `canResume` encodes it
  (`server/sched/run.go:440-451`).
- **Claude headless**: `--resume <id>` replaces `--session-id` (`nativerunner/headless.go:254-257`).
- **Claude pty**: `harness.Resume` builds `claude --resume <id>` (`harness/claude.go:24-26`,
  `nativerunner/pty_launch.go:603-606`).
- **Codex pty**: `codex resume <id> --cd <cwd>` (`harness/codex.go:161-168`). The launch drops the id when
  no rollout exists for that id in that cwd (`server/sched/launch.go:323-326,365-377`,
  `codexsession/session.go:94`). A resumed Codex keeps its first `developer_instructions`, so gx drops the
  launch note file (`server/sched/launch.go:336-339`, `harness/codex.go:137-138`).
- **Stop keeps what resume needs.** pty `Stop` asks the holder to end claude, and kills it after a grace
  period (`nativerunner/pty.go:421-454`). Headless `Stop` interrupts a working agent first, then SIGTERM,
  then SIGKILL, and then `Cleanup` removes gx's own agent dir (`nativerunner/headless.go:626-669`). The
  conversation is not in that dir: Claude writes it to
  `~/.claude/projects/<cwd with non-alphanumerics as ->/<session-id>.jsonl` (Claude Code docs, "Manage
  sessions", "Where transcripts are stored").
- **A rebase does not change the cwd key.** `git rebase` runs inside the same worktree, so the transcript
  directory and the Codex rollout cwd still match. Claude also resolves `--resume <id>` from any cwd by
  searching the current project and its worktrees first (same page, "Resume by session id or name").
- **What a resumed Claude gets** (docs, "What a resumed session restores"): the messages, tool calls and
  results, or the last compaction's summary plus later messages. It does not restore flags: gx already
  passes its args again on each launch (`loopSpec`, `server/sched/launch.go:313-346`).
- **Codex on resume**: the earlier findings on branch `research/codex-resume-flags`, file
  `docs/research/codex-resume-shell-env.md`, probed gx's `codex resume <id> --cd <cwd>` on codex-cli
  0.174.0 and found it works. It also found that a bare `codex resume` by hand can leave the conversation
  with "already has an active writer" for gx's next resume. I did not re-probe Codex.

## Telling the agent the branch moved

Nothing today. `rg` finds no note, prompt or event about a moved base or a rebase for a running or
resumed agent. The channels that exist:

1. **Cold launch note.** `launchNote` joins `InvestigatePrompt`, `NoAnswerNote` and `SummariesNote`
   (`server/sched/launch.go:117-133`). `applyLaunchNote` writes it to `<epic>/launch/<id>-note.md`. For
   Claude it also writes a per-launch prompt file and swaps `--append-system-prompt-file`
   (`server/sched/launchnote.go:33-56`, `harness/systemprompt.go:92-115`). For Codex the note path goes
   into `developer_instructions` (`harness/codex.go:148-150`). Existing notes show the pattern:
   `server/recovery/summaries.go:21-40`, `noanswer.go:15-34`, `verifyresume.go:20-`. A rebase note is one
   more entry in that list.
2. **Resume prompt.** `OneIteration.ResumePrompt` "replaces the skill prompt of a launch that resumes; a
   cold start keeps the skill prompt" (`ralphloop/lifecycle.go:120-122`, used at
   `server/sched/launch.go:224-226`). Today only the Login-hold resume sets it, to "continue"
   (`server/sched/run.go:425`). An answer resume sends the full skill prompt again.
3. **Prompt to a live agent** (`promptLiveAgent`, `server/ticketops/repair.go:579-594`). It does not help
   here, because the rebase stops the agent first.

**A resumed Claude does not read a new launch note.** Claude Code records the system prompt on the first
request and reuses it on `--resume` until a compaction, whatever prompt flags the later launch passes
(Claude Code CLI reference, "System prompt flags in resumed conversations"). So for a resumed agent, a
rebase note in the launch-note file would be ignored. The notice has to be a user turn
(`ResumePrompt`). A resumed Codex has the same limit by gx's own design (note dropped on resume).

**The base is already recomputed on relaunch.** `PrepareIteration` on an existing worktree does not
touch git (`ralphloop/deps/deps.go:569-575` returns at once when the path exists) and re-reads the
feature tip with `RevParse(featurePath, baseRef)` (`ralphloop/lifecycle.go:201-217`). The launch stores it
in `TrackedRun.Base` (`server/sched/run.go:216-219`). So a cold or resumed launch after the rebase counts
`base..branch` from the new tip with no extra code. This holds for a `LeafBase` ticket too, as long as
its base branch was rebased first.

What a rebase notice has to say, whichever channel carries it:

- the branch was rebased onto the new feature tip, and the new base SHA;
- the agent's uncommitted edits were saved as a WIP commit (a resumed conversation still believes the
  tree is dirty);
- main's fix is now in the tree, so files the agent read earlier may differ and must be read again;
- any conflict was resolved by the conflict agent.

## What the rebase action must add

1. **Record the session id before the stop** (call `RecordLiveSession` while the agent is live, or copy
   `TrackedRun.Session.SessionID`). Without it `AnsweredSession`-style selection returns an older id or "".
2. **A stop kind for it**, through the `Stopper` marks (`server/runs/stop.go`), so `settleRun` skips its own
   finish and pause (`server/sched/run.go:646-664`).
3. **A way to select the resume id that is not "answered"**: `AnsweredSession` refuses a ticket without an
   answered question (`server/sched/launch.go:382-390`). Reuse its checks for harness switch and
   `canResume` (`server/sched/run.go:187-191`).
4. **A rebase `ResumePrompt`** for a resumed agent, and a rebase entry in `launchNote` for the cold
   fallback.
5. **Keep the existing cold-start fallback** (`server/sched/launch.go:256-266`). It is still needed for a
   Codex rollout that is gone, a harness switch, a headless Codex ticket and an unreadable transcript.

Recommendation, not a fact from the code: on the resume path, undo the WIP commit with
`git reset --soft HEAD~1` right before the launch, so the tree matches what the resumed conversation
believes (uncommitted edits) and no `WIP` commit reaches the finish path's `base..branch` count. On the
cold path, keep the WIP commit and say so in the note. This is for ticket 02 to decide.

## Limits and not probed

- No live probe was run, so I have not seen a resumed Claude or Codex agent continue after a stop in the
  middle of a turn, with its branch rebased under it. Claude's docs describe `--resume` as restoring the
  recorded conversation; they say nothing about files changed on disk meanwhile. The "re-read files"
  advice above is my inference. A probe would answer it: stop an agent mid-turn, rebase its worktree,
  start `claude --resume <id> -p "continue"` in the same cwd and read the transcript.
- A turn cut off by `Stop` ends the transcript mid-turn. Claude headless interrupts first
  (`nativerunner/headless.go:637-643`), pty kills the process after a grace. I did not check how Claude
  reads the half-written turn on resume.
- Codex facts come from gx source and the earlier research branch above. I could not get an OpenAI doc
  page for `codex resume`: `developers.openai.com/codex/cli/features` redirected to another host, which I
  did not follow, and `github.com/openai/codex/blob/main/docs/exec.md` has no resume text.
- Provider terms: the question is about resuming the agents gx already runs, not about getting data from
  a tool, so no terms check applies.
- No gx tool misbehaved and no two gx data sources disagreed, so no follow-up was filed.
