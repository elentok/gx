# Domain Glossary

## Panels and Viewports

**Panel** — a rectangular region of the screen. A view is composed of one or more panels (e.g.
commit view = header panel + filetree panel + diff panel). Persistent layout panels render
frame-free (no border glyphs); a border is reserved for transient overlays (modals, menus,
confirms). See ADR 0013.

**List panel** — a panel that renders a navigable list of items (filetree, file list, commit list).
Items have a fixed height of one display row each.

**Diff panel** — a panel that renders a unified or side-by-side diff. Items are hunks or changed
lines depending on nav mode.

**Image diff** — the rendering of a changed image file as a side-by-side comparison of its old and
new versions, in place of the generic binary-file summary line. Available in any diff panel that
opts in: the status diff panel (working-tree vs index) and the commit detail panel used by the log
and stash tabs (`<ref>^` vs `<ref>`). Falls back to that summary line whenever the comparison can't
be shown faithfully (unsupported terminal, decode failure, oversized file, or user opt-out). See
ADR 0010.

**Detail panel** — an interactive, focusable panel that mirrors the currently selected list item and
supports its own structural keyboard navigation (e.g. hunk/line navigation in the commit detail
shown beside the log and stash lists). The user can move focus into it and back out. Contrast with a
preview panel, whose focus only ever means scroll-and-search — never structural navigation.

**Screen origin** — the absolute (column, row) of a panel's top-left cell on the terminal grid. A
page that owns the whole screen has origin (0, 0); a detail panel composed into a split view does
not — it only learns its width/height, so its origin is injected by the container that knows the
layout (`splitview.DetailOrigin`). Required only by features that paint outside bubbletea's render
loop at absolute coordinates — currently the image-diff kitty overlay (ADR 0010).

**Preview panel** — a panel, paired with a sidebar, that renders a read-only summary of the sidebar's
selected item (e.g. the worktrees preview panel, the tickets/queue preview panel). It never drives
selection or structural navigation — the sidebar owns that — but it can be focused for scroll and
in-panel search, distinguishing it from a plain read-only display. Clicking inside a preview panel's
bounds, or moving focus into it explicitly, must give it focus so its scroll/search keys work; every
sidebar+preview pairing owes its preview panel this same click-to-focus contract. Contrast with a
detail panel, whose focus additionally supports structural navigation.

**Sidebar** — a list panel shown alongside another panel (typically a detail panel), where navigating
the list drives what the other panel shows. Focusable and selection-driving, unlike a preview panel.
The five sidebars in this project: the commit list in the log view, the stash list in the stash
view, the filetree in the status view, the worktree list in the worktrees view (paired with its
preview panel), and the epic/ticket tree in the tickets view (paired with its preview panel).

**Sidebar mode** — the state a panel is in when it is rendered next to a detail or preview panel, as
opposed to standalone (the only content on screen). A panel in sidebar mode is visually distinguished
(e.g. a slightly darker background) so it reads as secondary to the panel beside it. See ADR 0013.

**Viewport** — the visible window into a panel's content. Defined by a scroll offset (first visible
row index) and a height (number of visible rows).

**Scroll offset** — the index of the first visible row in a panel's viewport. Independent of
selection.

## Find: Search and Filter

Two distinct ways to locate things in a view. They are different interaction concepts, owned by
different components, and must not be conflated.

**Search** — _highlight-and-jump_ over a content stream that stays fully visible. The user types a
query; every match is highlighted in place and `n`/`N` walk the viewport from one match to the next.
Nothing is hidden. Suited to long single-column streams (diffs, file trees) where staying oriented
matters. Owned by `ui/search`, which carries match positions (`ViewportRow`/`DataIndex`) and a match
cursor; the host computes what counts as a match.

**Filter** — _narrow-the-list_. The user types a query and non-matching items disappear; only matches
remain and the layout re-flows around them. There is no match cursor and no jump — the result _is_
the narrowing. Suited to short reference lists (keybindings help, and later the file tree / log)
where the goal is "show me only X." Owned by `ui/filter`, which carries only the query, mode, and
input box and emits `FilterChangedMsg`; the host owns the matching predicate (e.g. help matches a
binding's key _and_ title). Deliberately a separate component from **Search**, not an extension of
it.

**Chord dispatch priority** — the rule that a focused search or filter input must absorb every
keypress before the chord-key manager ever sees it. Chords are multi-key bindings (e.g. `tg`
toggle-graph, `to` toggle-orientation) recognized by a per-view chord manager; without this rule, a
character typed into a search box that also happens to start a chord (e.g. typing `t` to search)
gets swallowed by the chord manager instead of reaching the input. This is a priority ordering, not
a mode switch — the input doesn't disable chords globally, it just always goes first while focused.

## Selection and Active Item

**Selection** (list panels) — the index of the currently highlighted item in a list panel. Used for
navigation, opening, and future multi-select operations.

**Active item** (diff panel) — the currently focused hunk (NavModeHunk) or changed line
(NavModeLine). Governs keyboard navigation and yank/comment targets.

**Context menu** — the one menu, opened with `m`, that lists everything a person can do to the
focused item: suggested actions first, then the rest in groups. It looks and behaves the same in
every tab. An action that can't run on its Target stays listed, dim, with the reason it can't.
_Avoid_: actions menu, suggested-actions menu, session menu (retired names), Action (an Agents-tab
term).

**Target** — the focused item a Context menu acts on: a ticket row, an epic row, a session.
Not the branch a ticket merges into (see **Base** / **Target**); where both could be meant, name the
branch itself (e.g. "Merge into main"). _Avoid_: context (taken by the context window and `ViewContext`),
subject.

**Watch** — read an agent's conversation, live, without acting on it: its prompts, replies, tool
calls and results, the same on every agent runner. Distinct from attaching to its terminal, which
shows the screen. _Avoid_: tail, view log, attach.

**Snap** — when a scroll operation moves the viewport such that the selection or active item is no
longer visible, snap clamps it to the nearest visible item at the new viewport edge.

## Commit States (Log View)

**In-master** — the commit is reachable from `main`/`master` (it has been merged). Rendered in the
default color with no icon.

**Pushed** — the commit exists on both the local branch and its remote tracking branch (synced, not
yet in main). Rendered green with `✔`.

**Unpushed** — the commit exists locally only, and the branch has not diverged from its remote.
Rendered orange with `󰜷`.

**Diverged** — the commit exists locally only, and the branch has diverged from its remote tracking
branch. Rendered red with `󰃻`.

**Remote-only** — the commit exists on the remote tracking branch but not on the local branch (fetch
without pull). Rendered purple with `󰜮`.

## Ticket States (Tickets View)

**RenderedStatus** — the tickets tab's collapse of a ticket's raw `Status:` value into a small,
fixed set of user-facing states, each with its own icon:

- **Draft** — raw `Status: draft`; work its author set aside deliberately. Never shown as Paused. Neither open (it never
  enters the frontier, so no agent claims it) nor done (it still counts as outstanding). This is the
  status `gx tickets add` stamps on a freshly allocated stub, until `set --status open` promotes it.
- **Open** — raw `Status: open`: unclaimed, nothing blocks picking it up. `status` is required,
  so a ticket without one renders as **Error** rather than defaulting to open.
- **Claimed** — raw `Status: claimed`.
- **Blocked** — an overlay, not a raw status: applied whenever an open or claimed ticket has a
  blocker that is still **blocking** (see Ticket Dependencies). Paused and done tickets keep their
  own state regardless of `blocked_by`.
- **Paused** — raw `Status: paused`; the ticket stopped and waits for a person or for a fix. It
  always carries a **Pause reason**, and the reason's **Pause class** says whether a person is asked
  for an answer or something must be repaired. Written by gx when an agent asks through
  `gx tickets ask` (the agent keeps waiting live), when gx hits a fault it can't resolve on its own,
  or when a person pauses a ticket by hand. Agents never write it. Says nothing about whether an
  iteration survives; that's **Reclaim**'s question. Replaces the statuses `needs-answer` and
  `needs-repair`. _Avoid_: Needs-answer, Needs-repair, Needs-info, Needs-attention (retired names,
  see ADR 0018), treating it as "a pane is alive" — see Reclaim.
- **Done** — the ticket's own work is complete. Says nothing about its fork subtree.
- **Waiting-for-children** — an overlay on Done, not a raw status: the ticket's own `Status:` is
  done, but its fork subtree isn't. Derived from the graph on every render, never written to a file.
  An epic containing one is not complete.
- **Error** — either the ticket file couldn't be read, or its raw `Status:` value doesn't match any
  of the above; still selectable, and its raw markdown body still renders in the preview panel if
  the file itself is readable.

Within an epic, tickets are listed in **plan order** — ticket number ascending, with lettered fork
siblings tie-breaking on display number so an original sorts before its replacements. Status does
**not** group or reorder them: a ticket never jumps out of its place once it finishes, so the list
reads as the epic's intended order of execution.

**Paused** — one state for the queue, an epic and a ticket that stop and wait. Every Paused thing
carries a **Pause reason** that says why. Three levels:
- A **ticket** is Paused when its status is `paused`. Tickets of a map epic are never Paused. A
  `draft` ticket shows as Draft and a broken ticket (`error`) shows as Error, never as Paused.
- An **epic** is Paused when it has no runnable work left but at least one Paused ticket. It keeps
  scheduling everything else, then waits and notifies, releasing its slot in the epic-level
  concurrency cap, rather than exiting. It shows the reason of its first Paused ticket (by ID) and
  "+N more". A merge-blocked epic shows "Paused: merge blocked". A **Deadlocked** epic shows
  "Deadlocked" and means a dependency cycle only. A rebase is a pause kind too: while the epic's
  `rebase_state` is set it is Paused, even with runnable work left, as "Rebasing on main" or
  "Rebase on main failed", and nothing is claimed. A **Waiting** epic is never Paused. A person resumes the ticket, never the epic, and there is no manual
  epic pause.
- The **queue** is Paused when no new ticket starts. See **Finish and pause**.

Per ADR 0020, **stall** names the opposite thing, the invisible failure this design exists to
eliminate, and must not be used for the deliberate, visible state described here. _Avoid_: Parked
(retired name, replaced by Paused), Stalled, Human-clearable (retired names, see ADR 0020), Settled
(removed from the vocabulary entirely, see ADR 0017).

**Pause reason** (`pause_reason` frontmatter field) — the enum that says why a ticket is Paused, for
example `self-reported`, `zero-commit`, `ambiguous-base`, `manual` or `iteration-error`. gx writes it
with `status: paused`. Cleared on claim; the event keeps the history. The UI shows a plain label for
each reason ("Waiting for your answer", "Merge conflict", "Paused by you") and an action named after
what the person does. Replaces `park_kind`. A ticket stored before this field existed carries no
reason and is read as `zero-commit`, or `iteration-error` for a repair, until `gx tickets migrate`
rewrites it. _Avoid_: Park kind, "gate park", "announce-and-stop park" (retired names).

**Pause class** — `answer` or `repair`, derived from the **Pause reason**, split by who acts next.
`answer`: a person acts next, by replying to the waiting agent or by picking a choice that gx carries
out. `repair`: gx or an investigation must fix something first. It decides `--wait` exit codes
3 (answer) and 4 (repair), notification wording and counts, and only a repair pause gets an
investigation.
Replaces the split between the statuses `needs-answer` and `needs-repair`. It is not stored.

**Resume** — lift a pause, and nothing else. A person resumes a Paused ticket with `gx server tickets
resume`: it goes back to the frontier, or, for a ticket waiting on an answer, the answer itself
resumes the waiting agent (see **Answered**). `resume` dispatches by reason. A `zero-commit` ticket
never resumes on liveness alone, since a person has to look at the ticket first. The UI shows the
word "Resume" only for a pause a person chose (`manual`, and a queue pause a person lifts). Other
reasons show an action named after what the person does ("Answer", "Retry", "Choose base"). Pauses
that end by themselves, such as the rate-limit and smart-zone queue pauses, show no Resume. Replaces
**Unpark**. _Avoid_: Unpark, `clear` (the Queue tab's clear-checked/-complete keymaps already own
that verb, and mean deleting tickets from the queue), using "resume" for a session restore (see
**Restore**) or for Claude's `--resume` flag.

**Finish and pause** — the queue control that starts no new ticket, lets running tickets finish,
then leaves the queue Paused until Resume. The Paused queue is saved, so it survives a server
restart. The header says what is happening: "Paused. N tickets still running." or "Paused. No
tickets running." Replaces the old pause and drain, which differed only in whether they survived a
restart. `D` and `gx server queue drain` remain as hidden aliases for one release. The budget limits
and a person's pause are queue pauses with their own reasons, lifted by Resume. The rate-limit and
smart-zone pauses lift themselves and show no Resume. _Avoid_: Drain, Draining.

**Starred** — the mark the person puts on a sidebar row, card or draft so it stands out. The server
keeps it, so every machine shows it. It does not move the row. **Star** and **Unstar** are the two
actions (Leader then `s` on a page). Unrelated to a **Pinned chart**.
_Avoid_: favorite, bookmark, pin, highlight

**Start over** — throw away a ticket's work and run it again from its base, keeping a backup branch.
`gx server tickets start-over`; the UI says "Start over". Replaces the ticket verb `reset`, not
`git reset`.

**Retry** — launch a fresh agent for a Paused ticket now, on the same branch, keeping its commits.
It closes an idle leftover agent; a working one is stopped only on request (`--stop`, "Stop agent
and retry"). `gx server tickets retry`; the UI says "Retry". The verb most repair-class pauses
offer. Not **Resume**, which only lifts a pause, and not **Start over**, which throws the work
away. Replaces the ticket verb `relaunch`. _Avoid_: relaunch.

**Merge (ticket level)** — put a ticket's commits onto its **Target** branch. `gx server tickets
merge` does what `land` did, and the UI shows the target ("Merge into the feature branch"). A
**Merge ticket** is a ticket whose job is to merge. Epic-level merge states keep their names.
_Avoid_: land, landing.

**Deadlocked** — an epic state (the server reports it per epic), shown as "Deadlocked": an epic
with no runnable work and no Paused ticket, where a dependency cycle among its own tickets keeps
the rest blocked. An `error` ticket counts as Paused here, but a ticket whose only fault is a
`blocked_by` cycle does not. Map epics are never Deadlocked. It is a genuine dependency error,
reported as a failure and not waited on. Its record names the blocked tickets and what they wait
on. An epic that waits on an unmerged blocker epic is **Waiting**, not Deadlocked. _Avoid_: Deadlocked
for a wait on another epic.

**Waiting** — an epic state: the epic's own `blocked_by` names a blocker epic that is not yet
merged, and nothing runs, no ticket is Paused and no cycle exists among its tickets. The epic
starts by itself when the blocker is released. Not **Waiting for a slot**, the queue word for an
epic that has a place in the queue and no free agent slot (web label `STATE_LABELS["waiting"]`,
wire value `waiting`). _Avoid_: Blocked epic, Deadlocked (for this case).

**Retired terms** — old words and their replacements, for reading old specs, ADRs, logs and retros.
They survive only in one read shim and a few hidden aliases, until `gx:follow-ups/70` removes them.
- Parked, Park, Unpark → **Paused**, pause, **Resume**.
- Park kind (`park_kind`), Park reason → **Pause reason**.
- Needs-answer, Needs-repair → **Paused** with a reason of class `answer` or `repair`. The
  `iteration_status` value `needs-answer` is now `asking`.
- Park round → **Pause round**.
- Pause and drain (queue) → **Finish and pause**.
- Land, landing (ticket) → **Merge (ticket level)**.
- Reset (ticket) → **Start over**.
- Relaunch, `resume-on-start` (session) → **Restore**.
- Relaunch (ticket) → **Retry**.

**Recently finished** — the last few completed loop epics (by `completed_at`), listed apart from and
dimmer than the live epics so a finished epic does not just vanish from the Queue. Map epics never
appear. Not the Designs picker's "Recently finished" section, which lists Designs whose first Slice
was queued in the last 7 days.

**Background task** — a shell command, Monitor or async subagent a Claude agent moved off its own
foreground turn (recorded as a `backgroundTaskId`, Monitor `taskId` or async `agentId` in the session
transcript), resolved later by a `task-notification` matched on task id — except an interim one for
a subagent still waiting on its own background work. "Outstanding" while unresolved, "resolved" once a matching notification is seen (its
reported status — success, failure, killed — doesn't matter, only that one exists), "aged out" once
it's stayed outstanding past a generous cap without resolving. Turn-level, inside one still-live
iteration — distinct from the pane-level **Reclaim** (see The Server), which describes the iteration as
a whole. A subagent's (sidechain) background task is never a signal about its parent iteration.
Claude-only; Codex iterations have no equivalent signal.

**Task group** — the run of tasks an agent waits on together, as the session chat shows them: background
tasks and foreground tool calls in flight. A group starts when a task starts while no other task runs,
and ends when its last task finishes. Finished tasks stay listed in their group until it ends. A running subagent holds the group open even though its own tasks are not listed. A Monitor is a normal task: it holds the group open until it ends or times out. A foreground shell or Agent call in flight is a task of the group.

**`status` / `iteration_status`** — a ticket's status splits across two fields with different
owners. **`status`** is gx-owned and is the sole scheduling authority (the six `RenderedStatus`
values above). **`iteration_status`** is agent-owned and reports on the current claim alone
(`working` / `asking` / `finished`, or absent — gx clears it on every claim and reclaim, so
a report is never readable outside the claim that produced it). `iteration_status` was picked
instead of the more obvious `agent_status` because it names what the field describes (the current
iteration's state) rather than who wrote it. See ADR 0019.

**Adopt** — the verb for gx accepting an `iteration_status` report and acting on it: seeing
`asking` and writing `status: paused` with reason `self-reported`, or seeing `finished` and
entering the merge path (only writing `status: done` if the merge succeeds). Not "promote", which
already names two unrelated things in this repo (`draft` → `open`, and an epic entering
`MaxConcurrentEpics`'s auto-promotion queue). An agent's report can start a merge; it can never
conclude one — the commit count and the cherry-pick are what conclude it. See ADR 0019. A **late
finish** is a `finished` report that arrives after gx already paused the ticket because its agent
stopped without reporting (`zero-commit`, or a merge ticket's `merge-unreported`); gx adopts it
while the ticket is still Paused and either has commits (it merges), reported commitless (it closes
`done` with nothing to merge), or is a merge ticket whose merge checks pass (it closes `done`), the
same as an on-time one.

**Pause reason text** — the explanation shown beside a **Pause reason**. For a ticket waiting on an
answer, the summary line of its open question. For any other Paused ticket, the first non-empty line
after its `## Paused` heading. Markdown markers are stripped and the line is ellipsised for display.
It is what the Queue row shows as subtext for a Paused ticket, read fresh from disk on every render
rather than cached, so the row can't go stale between a pause and a restart. Never written to
frontmatter.

**Question block** — the optional fenced `gx-question` YAML block in a question's text. It gives the
question's type (`yes-no`, `options` or `text`), its options, and which option is recommended. A
question without one is a free-text question. A question in a **Grilling round** carries one too.
Not the **Pause reason text**, which is the question's summary line.

**Question sheet** — the panel in a web chat that shows the chat's **Question cards**.

**Question card** — one item in a **Question sheet**. The server builds it from one source and gives it
a source, an id and a type. A Claude permission or plan prompt gets one when gx can read it. A **Queue
agent**'s permission card offers only Approve and Deny, and exists only for a permission prompt gx may
approve. A Codex approval gets none. Not a **Pause round**'s question, which is one question a Paused
ticket asks.

**Option preview** — the fixed-width text block a Claude question can attach to an answer option, such
as a layout sketch or a code snippet. Claude calls the field `preview`. Not the **Preview panel**.

**Option preview card** — the **Question card** of a Claude question whose options have **Option
previews**.

**Live blocker** — the permission, plan or dialog prompt that currently blocks a session. While its
**Question card** is open, only that card shows in the **Question sheet**. A Live blocker can have no
card, such as a Codex approval or a prompt gx cannot read. The person then answers it on the session's
screen, through Show screen.

**Design Question** — the chat message a Design sends once per **Grilling round** when it starts waiting
for the person: epic, step, round number, the round's first question and the Design link. It is decided
once, when the wait starts, by the **open-on-screen rule** (a visible web tab always counts, a focused TUI
only when AFK mode is off), and in AFK mode it replaces the session alert for that wait.

**Design Ready** — the chat message sent once per Design (not once per Slice) when its `design_step`
reaches Branch and a Slice epic exists: the ticket count summed over all its Slices and a link to the
first Slice. Once-ness is a mark keyed on the first Slice's epic name, so old marks stay valid. A Design already at Branch or Done on the server's first scan ever is marked
without a message.

**Grilling round** — the numbered `❓ **Qn**` questions an agent asks a person in one turn. The person
answers them together, in one prompt. Each question may carry a **Question block**. Not a **Pause
round**, which is one question a Paused ticket asks.

**Questions asked** — the number of question cards in a **Grilling round**. "Accept these defaults?"
and "Shared understanding" count. Lines under "Decided unless you object" do not: they are not cards.
A closing summary asks none.

**Words read** — the words a person reads in a **Grilling round** or a closing summary: card text, the
"Decided unless you object" list, and the option labels, consequences and yes/no labels of a **Question
block**. YAML keys, ids and markdown markers do not count. Text before the first card counts only in a
Shared understanding round, where it is the closing summary.

**Answered** — a ticket that is `open` again after a person answered its pause (reason `self-reported`) and that
gx has not yet claimed. It is derived, never written: the ticket's latest question has an answer. It
ends when gx claims the ticket. Not a status value.

**Ticket log** — a ticket's append-only conversation record, kept beside its markdown file. It holds
the pause rounds and the person's permission decisions. Not the run log, which records what happened
to a ticket.

**Pause round** — one pause of a ticket, from the moment it becomes Paused to what ends it. An
answer pause opens with a question; a repair pause has none. Every round records how it ended
(answer, resume, start over, manual merge, relaunch, cancel, or gx on its own) and where (web, TUI,
CLI, or gx). The ticket's open question is the latest question whose round has not ended. Not an
iteration, and not a `pause` event in the run log.

**Friction summary** — the counts gx stamps on a ticket when it becomes done or cancelled: pauses by
reason, run events by type, pause endings by where they ended, and total paused time. A merged loop
epic carries the sum of its tickets' summaries. The Stats page reads these stamps, never the logs
(ADR 0041).

**Action card** — the part of a ticket's page that asks a person to act: the open question and its
answer form, a pending permission prompt, the text that says why the ticket stopped, the action that
sends it back to work, and the result of an action just taken. It can show on a running ticket.

## Agent Runners

**Agent runner** — the thing that hosts one agent session for an iteration: it starts the agent,
takes its prompts, and reports whether it is working, idle or blocked. There are two: the headless
runner and the PTY runner, both hosted by `gx server` itself. A person can watch an agent read-only
and act on it with one-shot prompt, interrupt and answer verbs. A PTY Queue agent can also be
opened: read-only first, and typing only after a confirm. The web offers that confirm, "Enable
typing", only while the agent is Blocked.
An iteration keeps the agent runner that started it; changing the setting affects only new launches.
_Avoid_: "runner" alone, "backend", "run", "native agent runner".

**Harness** — the agent program a session runs: claude or codex. Separate
from the agent runner that hosts it: the runner decides how a session is hosted, the harness decides
what runs inside it. claude and codex both run on the PTY runner. Say "agent harness" in full where "test harness" could be meant. _Avoid_:
"kind", "agent kind", "provider".

**Default harness** — the harness every new agent runs unless one launch names another. It has a
global value (`agents.default-harness`) and an optional value per project. gx resolves a launch's
harness in this order: the ticket's frontmatter `agent:`, then the agent the queue item names, then
the harness of an earlier run of the same ticket, then the Default harness. The UI labels the result
"follows default" (nothing set it), "pinned" (frontmatter or queue item set it) or "keeps <harness>
(ran before)". A running session keeps the harness it started with.

**Session** — one agent hosted by an agent runner, identified by its label.

**Stale holder** — a leftover agent that holds a ticket's label when gx launches for that ticket:
no live run tracks it, and it is idle or done. gx closes it and launches fresh; it never adopts it.
A leftover agent that is still working is not a stale holder: the ticket is Paused and a person or the
investigate agent decides. _Avoid_: zombie.

**Interactive session** — a session a person starts and types into from the Agents tab, rather than
one the loop launches for an iteration. `gx server` keeps it alive while no TUI is open. _Avoid_:
"agent" alone (an agent is the program in the session, not the session). A plain interactive
session is a **Chat session**.

**Restore (interactive session)** — relaunch an Exited interactive session on its latest
conversation, in the same dir, keeping the same session (name, Unread, Actionable). A person does it
by hand with the Restore button. The key `agents.restore-sessions-on-start` (off by default; the old
`resume-on-start` key is a hidden alias) makes gx restore the sessions that were live, once, on server start. Not
**Resume**, which only lifts a pause, and not Claude's `--resume` flag, which a claim uses to reuse
an agent's last session. A removed chat can be restored too: that makes a new session of the same
chat, with the settings saved when it was removed. A person's Restore of a plain chat continues the
last conversation that still has a file, and opens a session the chat or that conversation already
has.
_Avoid_: relaunch, resume, restart (sounds like a fresh conversation).

**Session ticket** — the map epic or map ticket an interactive session was started from. Set once,
when the session is created, and shown with the session. It never changes the ticket's status: the
person in the session works the ticket. _Avoid_: assignee, claim (a claim is a ticket status).

**Design** — the web UI's name for a map epic. A Design is **Live** while one of its design sessions
has not Exited. A Design is **Not started** while its Destination is unconfirmed and none of its
tickets is resolved. _Avoid_: "design session" for the map epic itself (a design session is the agent
session working on it); draft for a Not started Design (a draft is work set aside deliberately).

**Design draft** — the server-side record of an idea being written before a Design exists: project,
slug, idea and images. It has no name; its label comes from the slug or the idea. Each press of New design creates one, as a row in the
active workspace's sidebar. It is not an epic and not a **Not started** Design; it becomes a map
epic only at Start, and Remove deletes it. _Avoid_: New Design draft (the old name, from the New
Design dialog); confusing it with the ticket status **Draft** (`RenderedStatus`, work its author
set aside deliberately); calling it a Not started Design; "Discard" (the action is Remove).

**Design draft page** — the web page of one Design draft, where the person writes the prompt and
presses Start design or Remove. It replaces the New Design dialog. _Avoid_: New Design form, dialog.

**Draft history** — the server's three lists of past text, each holding the latest 50 entries:
Chat drafts and Design drafts as they were at Start or Remove, and messages sent from the chat or
design composer. An entry keeps the text, its settings and its images. _Avoid_: undo, backup,
recent drafts.

**History popup** — the filterable list of one Draft history list, opened from a History button or
Leader then `h`. Picking an entry fills the open draft page or composer. _Avoid_: history menu,
picker.

**Epic card** — one card of the Epics page, rendered from one `/v1/epics` row: a progress ring, the
title (the only link), a "project · time · status" line, a state pill and reason when the card needs
attention, and a footer of at most two buttons. It has one of four **card kinds**: **Design** (a map
epic), **Implementation** (a loop epic, or a Design joined with all its Slices from Branch on), **One-off** (one ticket of the `one-offs` epic) and **Follow-ups** (one
per project with open follow-ups). An Initiative has no card. _Avoid_: tile, row (a row is the data behind a card).

**Command palette** — the web UI's centered, filterable list of actions a person runs from any page
with the keyboard, such as starting a Design or going to the next Needs-you card. It runs actions
and never searches epics or sessions, which is what the jump menu does.
_Avoid_: switcher, jump menu.

**Find text** — the web UI's window that searches the text inside every open item and lists the
items that match, each with its matching line. Leader then `f` or a **Command palette** row opens it,
and on a phone or a touch screen a button in the jump menu does. The jump menu itself matches names only.
_Avoid_: global search, search window (**Search** is highlight-and-jump).

**Design session** — an interactive session with a **Session ticket**: where gx-design runs on a
map. It runs in the map's **Design worktree**, and in the trunk checkout only after Branch. A map
epic or map ticket can have more than one at a time. The Agents tab and page label them
**Design agents**. _Avoid_: planning session.

**Promote to Design** — turning the topic of a plain agent chat into a new Design. The chat's agent
drafts a brief, the person approves it, and a new Design session starts from that brief. The chat
stays a plain session. _Avoid_: convert, upgrade (the chat session does not become a Design session).

**Promote to Initiative** — replacing a **Design** that is not charted yet with an **Initiative** of
the same name, when its original prompt is too big for one reviewable PR. The person picks it on a
card. The original prompt moves to the Initiative, the Design is deleted and a new session starts.
_Avoid_: convert, upgrade, switch (an on/off setting), split (nothing is divided yet).

**Queue agent** — an agent session the server runs for a Server queue ticket: an implementation
ticket, a one-off or an investigate ticket. The Agents tab and page list Queue agents in their own
group, hidden by default, and open them read-only. While one is Blocked, a person can approve or deny
its permission **Question card** in its chat. In the web, they can also type into its screen after
"Enable typing". _Avoid_: loop agent, implementation agent.

**Design branch** — the branch `<map>-design` that holds a map's design work. It is rebased onto
trunk at each Design session open, merged into the first Slice's branch at Branch (the first Slice's
branch is `<map>-impl`, or a numbered one such as `<map>-impl-1` when the Design is split or that
name is used up), and removed by the server after Branch. _Avoid_: map branch.

**Design worktree** — the server-made worktree on the Design branch, where every Design session of
that map runs. _Avoid_: design checkout.

**Progress** — a list of steps that shows which one is current. It shows current state only and has
no round counter. A "step" is one entry of the list. There are two kinds. A Design's Progress is the
list of gx-design steps (Chart, Resolve tickets, Spec, Review, Grill findings, Create tickets,
Branch, Done), read from the stored `design_step` only; a run is one gx-design invocation, and many
runs can stay in one step. A **Chat session**'s Progress is the list of steps a skill declares and
reports while it runs there. Each of its steps is to do, current, done, skipped (not needed) or
stopped (the skill ended there early). It is show-only and does not make the chat a **Stepped session**.
_Avoid_: lifecycle (for a skill's steps), "next step" for the run-end Continue action.

**Session failure** — the `failure` the server derives on an interactive session: `crashed`, `ended`,
`auth`, `rate-limit`, `stalled` or `blocked`, with a plain label and a button named after what the
person does (Restore, New session, Retry, Screen, or none). It clears when its condition clears. An
unreadable Question block is not a session failure. _Avoid_: error, broken.

**Session status** — what an interactive session is doing now: Starting, Working, Idle, Blocked,
Rate-limited or Exited. Finer than an agent runner's working/idle/blocked, which the loop keeps
using. _Avoid_: "state" for this (state is the runner's coarse view).

**Unread** — an interactive session did something worth seeing (finished a turn, became blocked or
rate-limited, or exited) while no person was looking at it. Viewing the session marks it read.
Says nothing about whether the person must act. An Implementation card is also Unread while it
sits in Needs you or Merged and the person has not opened it since it got there. The web sidebar
draws Unread as a bold title; Queue agents carry none. _Avoid_: needs attention
(retired name, see ADR 0018), unseen.

**Actionable** — the agent needs something specific from the person: an answer to a permission
prompt, question or dialog (while Blocked), a next step the agent itself raised, or prompts gx could
not send (the input held a draft, or a delivery failed: see **Not-sent card**). Viewing does not
clear it; resolving the block or typing into the session does, except for one gx raised itself, which
only running it, a newer Actionable or session exit replaces. The three delivery-failure kinds also
clear with the Dismiss verb. Always carries a reason.
_Avoid_: unread (a read session can still be actionable).

**Auto-advance** — the server sends a Design session's Continue by itself after a countdown.

**Auto-queue** — a per-session switch on a Design session, off by default and kept in the session meta. It
is the sibling of Auto-advance; on its own it starts nothing.

**Choice list** — the file `choices.md` in a map's ticket-store folder: every choice the Agent made
alone in that Design, the claims nobody verified, the split details and the state of the Final review.

**Final review** — the one yes-no card at the end of a Design, after the tickets are drafted and
before their bodies are written. It shows the choices the Person is most likely to change.

**Chain** — a design run moving on to the next step or map ticket in the same session.

**Action** — the prompts an agent attaches to an Actionable it raised, which gx can send into the
session on the person's request (e.g. clear, then run the next design step).

**Deliver** — the one function (`agentrunner/deliver`) that types a prompt into a session and gets
it sent: it strips hidden characters, takes the input, clears a draft, types, presses submit and
checks the result. It is the only code that retries. A slash text is typed once; gx presses Enter
again only when the input-box row starts with its own text, at most 3 times. When the input box of a
PTY session still holds the prompt gx last typed and no person input reached the session since, gx
presses submit to send it before it types the new one.
_Avoid_: typing path, nudge (the nudge is `Deliver`'s turn-starting retry).

**Next prompt** — a prompt the person sends from a chat or Design prompt box while the session is
Working. The gx server keeps it and sends it when the session turns Idle. A session has at most one
Next prompt: a second send joins the first, after a blank line. The person can edit or cancel it
before it is sent.
_Avoid_: queued prompt, queued message (Queue is the ticket Server queue), pending prompt.

**Not-sent card** — the card a session shows when `Deliver` could not tell whether a `/` command
landed: yellow "May not have been sent", with the reason, the text to copy, Show screen and Dismiss,
and no resend, because the command could run twice. Its siblings are the red "Send failed" card and
the red Unknown command card (with Resend and Restart agent). All three are **Actionable** kinds that
Dismiss clears.

**Headless runner** — the agent runner that drives claude through its non-interactive,
structured-event mode. It hosts Claude only: a Codex launch under `agent-runner: headless` runs on
the PTY runner. Never picked automatically; a person sets `agent-runner: headless` by hand.

**PTY runner** — the agent runner that drives interactive claude or codex on a terminal gx
owns. The default: `agent-runner: auto` picks it whenever the Default harness is on PATH. Queue
agents, Design agents and the Fix agent run on it (ADR 0044).

**GX system prompt** — the fixed text gx appends to the system prompt of every Claude agent it
launches or resumes. It tells the agent how to ask a person (`gx tickets ask`) instead of using an
interactive tool. A web chat, on Claude or Codex, gets the **chat prompt** instead: how to send a
file, and to ask with chat cards. Not a skill, and not the agent's first prompt.

## Tickets, the Store, and Addresses

**Ticket** — the one unit of scheduled work. An epic, a fork child and an investigate ticket are all
tickets. Only top-level tickets are directories (entry file `ticket.md`); everything below one is a
flat file in its `issues/`, linked by `parent`. _Avoid_: node (Go identifiers only), job.

**Epic** — a top-level ticket with children: a hand-authored set of dependent tickets. Its
`ticket.md` carries `status`, `blocked_by` and timing in frontmatter; the body is optional
(a plan, or a link to a spec). A forked ticket that has children is still just a ticket. An
**Initiative** is stored like an epic but is not one.

**Map epic** — an epic whose body is a wayfinder map and whose tickets are decisions a person
resolves by hand. Nothing schedules it; the person driving it claims and closes its tickets. Its
implementation work goes into a separate epic. It may belong to one **Milestone** of an Initiative.
_Avoid_: "map" alone for the epic (the map is its
body).

**Map page** — the web page that shows one **Map epic**'s map, with the images of its initial
prompt. "View map" opens it from the Design and from its implementation epic, archived or not.
_Avoid_: map panel.

**Ticket type** (`type` frontmatter) — what kind of work a ticket is. `implement` is the default
code-writing type. _Avoid_: `task` (retired name; validation rejects it, `gx tickets migrate` rewrites it to
`implement`).

**Ticket store** — the one global git-backed directory holding every project's tickets and event
logs, laid out as `<store>/<project>/<epic>/…`. Markdown is the truth and any server state is an
index rebuilt from it (ADR 0026). Agents, the CLI and humans never run git in it. _Avoid_: bare
"store" — it collides with the Go `*Store` types.

**Address** — a ticket's canonical name, `project:epic/06` (ADR 0027). Short forms (`06`,
`epic/06`) are input only and are resolved before anything is stored. _Avoid_: path (agents name
tickets by address, never by file path).

**Original address** — the address a ticket was created at, stamped once at creation. A move or a
close never changes it. A ticket is a **Follow-up** when its original address is in a `follow-ups`
epic.

**Project** / **project name** / **project file** — a registered repo (or `scratch`, which has no
repo), named by the first address segment and defined by `<ticket store>/<project>/project.json`.

**Event log** — the typed record of a ticket's events, committed to the ticket store beside its
top-level ticket (one per top-level ticket; `run-log.jsonl` until the file is renamed), plus the
server event log for events that belong to no ticket. Distinct from `server.log` (process
diagnostics). _Avoid_: run log.

## The Server

**Server** — the long-lived gx process that is the sole scheduler (`gx server …`). The TUI and CLI
are its clients; they reach it over its API (ADR 0028). _Avoid_: daemon, orchestrator.

**Author write** — a change a person may make to a ticket: its body, or its status to `draft` or
`open`. It names the ticket by address and edits the ticket's file in the store.

**Orchestration write** — a change only the server may make: pause, resume, unmute, cancel,
restore, merge, start over and the other server verbs. A client asks for one by address and never writes the
file itself. With no server running, it can't happen.

**Server lock** — the one flock in the state dir that makes the server a singleton. A second
`gx server start` fails on it instead of racing the first. Replaces the per-repo attach lock that
let one TUI process own the Queue. _Avoid_: Attach / Attached / Detach / SelfAttached, Attach lock,
Foreign attachment.

**Snapshot** — the full state a server event stream sends first (`GET /v1/snapshot`), tagged with
the `seq` it was taken at. A client subscribes to the stream from that `seq`; a gap or reconnect
means taking a new snapshot.

**Explain** — the scheduler's own verdict on why a ticket is or isn't running
(`gx server tickets explain`). _Avoid_: diagnose.

**Server queue** — the one server-wide collection of queued top-level tickets, across every
project, in FIFO order (`gx server queue`). Replaces the per-repo **Queue** and the per-epic
ralph-loop run: a second gx process can no longer be "foreign" to it, because only the server
schedules. Queue membership and order live in the server's state dir, not in the tickets.
_Avoid_: Epic run.

**Removed** — an epic a Person took off the **Server queue** whole, by removing its epic address or
by a remove or replace that left it with no entry. The server remembers it, across restarts, so
gx starts nothing on the epic by itself. An epic loses the mark when it has a queue entry again, whoever
adds it, and when it merges. gx's own removal of a finished or merged epic never sets it, and an epic
that was never queued is not removed.

**Stopping** — a **removed** epic with a ticket still running. A ticket still runs when the server
tracks a run for it (an Agent that waits on a question included) or a restart owes it a relaunch, and
it is not done or cancelled. A stopping epic has no queue entry, yet stays visible in the epic
summaries, on its card and on its detail, which name the running tickets in `stopping`. It is never
Ready to queue and shows no cap line. It stops being stopping when its last running ticket ends or
when it is queued again.

**Direct write** — a write the CLI makes straight to a ticket's markdown under the per-ticket lock,
then pings the server. Used for content (`gx tickets show|add|section|set`). The JSON result
carries `"via": "direct"`. Works with the server down.

**Server write** — a write only the server performs, because it changes scheduling (enqueue,
dequeue, finish and pause, resume, override). The server writes the file first, so markdown stays the
truth. The JSON result carries `"via": "server"` and an `actor` (who asked). Refused with
`server-not-running` when the server is down (ADR 0030). _Avoid_: daemon write.

**View model** — what the TUI keeps of server state: a snapshot plus the events applied on top.
It holds no scheduler state of its own and never starts agents. _Avoid_: loop registry (the
in-process ralph-loop it replaced).

**Server indicator** — the colored icon on the right of the title row that shows the server's
state on every view: green when up, red with `server down`, yellow with `read-only — restart`; nothing before the first probe. On narrow rows the words shorten, then drop;
the icon never drops. When down, the Queue tab is cleared and offers to start the server; the
Tickets tab still reads markdown.

**Launch** — the server starting an iteration: claim the ticket, create the worktree, start the agent. _Avoid_: spawn (retired), start (ambiguous with `gx server start`).

**Launch time** — how long a **Launch** took: from the claim to the launch prompt being delivered.
Only a launch that reaches prompt delivered has one; it is written as a `launch-timed` run-log event.

**Launch step** — one of the five parts of a **Launch**, timed separately: creating the worktree,
installing dependencies (waiting on a shared install counts), running setup (only for a project
that declares a setup list), starting the agent, and sending the prompt. The steps add up to the
**Launch time**.

**Reclaim** — the server, after a restart, taking back an iteration whose agent is still live and
owned (found by its recorded handle). A handle that no longer matches pauses the ticket
with reason `handle-mismatch`. A run recorded under a runner that no longer exists is a gone agent:
an empty claim reopens, and a claim with work pauses `handle-mismatch`. Replaces **Reattach** and
Re-adopt; there is no prompt. _Avoid_: Reattach / Reattach signal, Live (queue sense),
re-adopt, "has a pane".

**Base** / **Target** — a ticket's **base** is the branch its work starts from; its **target** is
the branch it merges into. Only `base:` is declared (a branch or a ticket address); the target is
derived (a child's is its parent's branch, a top-level ticket's is trunk) and is none for a
commitless ticket. An epic has one base and one target, taken from its **Root ticket**: it merges
into trunk, or on its blocker's branch until that branch reaches trunk. The resolved base is
recorded at claim as read-only `resolved_base`. `gx merge` takes `target`, not `base`.
Not the Context menu's **Target** (the focused item); where both could be meant, name the
branch itself (e.g. "merges into main").

**Root ticket** — an epic's lowest-numbered ticket, whatever its status. The epic's **Base** and
**Target** come from it and from the epic's own `base:` and `blocked_by`; another ticket's `base:`
moves only where that ticket starts. _Avoid_: first ticket.

**Trunk** — the branch a project's top-level tickets merge into: `main`, `develop`, a release branch.
Set per project; detected from the repo when unset. A top-level ticket's **Target** is trunk.
_Avoid_: target branch, main branch, master.

**Dirty trunk** — a **Trunk** checked out in a worktree whose local changes make git refuse a merge.
Changes the merge doesn't touch don't count. gx never discards them. It sets the clashing files
aside and restores them when the merge is clean; when that isn't clean, the epic is **Merge
blocked** and asks the person to commit or discard them, then merge again.
_Avoid_: unclean trunk, trunk conflict (a conflict is between branches, not with a checkout).

**Missing trunk** — a project whose **Trunk** names no local branch, whether set or detected. gx
never falls back to another branch: the server claims nothing for the project until the branch
exists, then carries on by itself. A ticket whose merge finds trunk missing is **Paused** with reason `trunk-missing`.
_Avoid_: held or paused project (a project is never Paused; a ticket is Blocked by its `blocked_by`
edges; a project with a failed migration is in **Migration block**).

**Fix ticket** — a ticket a code-review ticket opens to repair what the review found. Its `parent`
is the code-review ticket, so it sits in that ticket's fork subtree.

**Follow-up** — a ticket filed for later in a project's `follow-ups` epic, outside any planned epic.
Unlike a fix ticket it has no parent, and it is not scheduled until a Judge moves it into a real epic.
Each follow-up has a **category**: a **bug** (something that works wrongly) or an **idea** (something
missing or painful). The category is not the ticket's type: the type still picks which skill works
it. A follow-up leaves the epic in one of two ways: it is **resolved** into a real epic, or it is
**closed** with a reason (fixed already, obsolete, duplicate, not worth it) and kept in the project's
**follow-ups archive** so the same finding is not filed again. A ticket stays a follow-up after it
moves. What makes it one is the epic it was filed in. _Avoid_: process (for one follow-up leaving
the epic).

**Judge** — a One-off gx starts for one filed follow-up. It closes it, writes a ready ticket, asks
the person at most one quick question, or sends design work to a **Backlog**. It never changes code.
_Avoid_: Verify worker, triage agent.

**Judge pace** — the rule that spreads Judges out so a burst of follow-ups leaves usage for ticket
work: at most a set number of Judge starts in the last hour, and no new Judge while a usage window is
at or above its **stop mark** (one for the 5-hour window, a higher one for the weekly window). A Judge a
person's action starts (Retry, an answer, Reopen) skips it. _Avoid_: judge throttle, rate limit
(that is the provider's own limit).

**Urgent follow-up** — a follow-up whose Judge starts before the Judge of every non-urgent one that
waits for a slot. The agent that files a bug decides and gives a reason. The person can turn the
mark on or off on a follow-up whose Judge can still start, and an agent never turns on a mark the
person turned off. An agent removes a mark only on the person's request, and that counts as the
person's choice. A follow-up the gx server files starts as normal. The mark changes only the order:
the Judge pace and the Judge cap still apply. A follow-up is urgent or normal, nothing in between. _Avoid_: priority,
high-priority follow-up.

**Fix batch** — one ready ticket that holds related follow-ups, built by one implementer. Follow-ups
that cite the same or neighbouring folders count as related. It has a limit on their number and on
their total size estimate. It waits in a **Ready epic**. _Avoid_: group.

**Ready epic** — a waiting epic of ready follow-up tickets. A project can have several. Each has a
limit on its follow-up tickets, and only the newest takes new ones; when it is full or queued, the
next ready follow-up starts another. It is built only when the person queues it. Queueing it or one
of its tickets closes it to new follow-ups for good, even if it leaves the queue. _Avoid_: approval
list, batch epic.

**Backlog** — a project's standing epic of follow-ups that need deciding, grouped by subject (for
example test health; epic `kind: backlog`). A backlog never runs a Design itself. A Judge adds to it,
and a Design starts from a theme of tickets picked out of it. A project has about a dozen. _Avoid_:
area, backlog map epic (the old per-Triage map epics a backlog replaces).

**Backlog page** — the web page that lists a project's backlogs, each with its open ticket count and a
Start Design button.

**Initiative** — a feature too big for one Design: one Destination and an ordered list of
**Milestones**. It is stored as an epic of kind `initiative` but is not an epic: nothing schedules it
and the Epics page skips it. Jira mapping: an Initiative is a Jira epic, or a Jira story when the work
is small; a gx epic under it is then a Jira story or a Jira sub-task. _Avoid_: project (a project is a
registered repo), program, big epic.

**unshaped Initiative** — an **Initiative** where none of its Milestones has a Design. _Avoid_: empty
Initiative, draft Initiative.

**Milestone** — one deliverable of an Initiative that ships value and tests an assumption. Each Milestone
has one Design, its Slices and one PR per Slice. Only the next Milestone is designed in full; later ones
stay a name, a one-line goal and the assumptions they test. A Milestone has no Jira counterpart.
_Avoid_: phase, release, sprint.

**Slice** — one ordered part of a Design's implementation that reaches trunk on its own (merge or
PR). Each Slice is its own epic. A Design holds an ordered list of Slices. A Slice needs only the
Slices before it, and leaves nothing half-built that a user can reach. Not a **Milestone**, which
is a part of an Initiative and has its own Design. _Avoid_: part, step (a gx-design step), phase,
impl epic (for the general idea), vertical slice (for a ticket).

**Assumption** — something an Initiative expects to be true, tested by one Milestone. It is
**unknown**, **confirmed** or **broken**. Only a **Gate** changes that state. _Avoid_: risk, hypothesis.

**Deferred item** — a scope item a Design answered "later" for, kept on the Initiative with the
Milestone it moves to and the reason. It is **placed** in a Milestone, or **unplaced** until a Gate
places it. _Avoid_: follow-up (a follow-up is found after something ships), backlog item.

**Gate** — the check that closes a Milestone once every Slice is merged. The person confirms each
Assumption and each Deferred item placement, then the Gate note records one outcome: continue,
reshape or stop. _Avoid_: retro (a Retro judges the tooling, a Gate judges the product), review.

**Flow** — the kind of stepped work a session runs: a Design. Each flow has its own step
list, final step and skill. Old Triage sessions keep their label. _Avoid_: wizard (it implies a person clicking through screens), workflow.

**Stepped session** — an interactive session that runs a **Flow**: a design session. It
shows Progress, offers Continue between steps and can auto-advance. Old Triage sessions keep their
label.

**Retro** — a look back at one finished loop epic's run, judging the tooling and process (not the
project's code) and filing follow-ups for what went wrong. An epic gets at most one retro; once it
has run, or was skipped, the epic counts as retro'd. _Avoid_: evolve run, scan.

**Budget day** — one local calendar day, from midnight to midnight. The run budget is global to the
server and resets at the start of each budget day.

**Budget ledger** — the persisted per-day record of live cost deltas that the soft and hard budget
limits are checked against. It replaces the Attach baselines. One-offs and investigate tickets
count. A hard kill pauses the ticket with reason `budget-killed`.

**Limit burn** — the points of one usage limit used in one local day. A 5-hour limit's burn adds up
every window of that day, so it can pass 100. _Avoid_: burn rate (the value is a daily amount).

**Spend limit** — the amount of money Claude may use in one period (a day, a week or a month) on a
machine that signs in through a Cloud gateway, as the gateway reports it. It is not a usage limit of a subscription, and not the
budget limits of gx's own Budget ledger. _Avoid_: budget, quota.

**Token ledger** — the persisted per-day record of the tokens and dollars each session used, split
by Agent group. It feeds the Stats Tokens and Spend charts on live and rebuilt days. Unlike the
Budget ledger it holds tokens as well as dollars, and its totals still differ from it. _Avoid_:
usage table, token log.

**Agent group** — the label that says what a session's work was for in the Token ledger: Queue,
Design, Judge, One-off, Chat or Other (Triage is old data). Chat is plain agent sessions; it was
called Interactive before. _Avoid_: kind, agent kind (**Harness** keeps those words), category, Interactive.

**Cost jump** — a rise in an **Agent group**'s average cost per session that meets the jump rule, and
the warning gx stores and sends for it.

**Outside gx** — the display label for the Codex Other group: Codex usage that gx did not launch.
_Avoid_: Codex Other (in the UI).

## Ticket Forking

**Fork** — dividing a unit of work that has grown too big into new siblings. It has two kinds:
a **ticket fork** and a **session fork**. _Avoid_: Split, Spin off.

**Ticket fork** — dividing a ticket into new sibling tickets mid-flight, when it turns out to be
larger than its budget or mixes concerns that should merge separately.

**Session fork** — moving some topics of a chat or Design session into new chats or new Designs in
the same Workspace, each starting from a brief, while the source session keeps the rest. It writes
no `parent` edge: the brief names the source session.

**Parent** — the ticket a forked ticket came from, or the code-review ticket that opened a fix
ticket. Frontmatter field `parent`, written on the descendant at creation. This is the only
structural edge between tickets: nothing is recorded on the ticket being pointed at. _Avoid_: Split
from, the `children` frontmatter field (removed). `parent` means containment, so **children** is the
accurate word for the tickets that point at it.

**Fork subtree** — a ticket plus every ticket reached by following `parent` reverse-edges down from
it, at any depth. Derived from `parent` alone; there is no stored child list. What `blocked_by`
resolution actually asks about.

**Fork suffix** — the letter appended to the parent's number to name each forked child (`04` forks
into `04a`, `04b`; one level deeper, `04b1`). _Avoid_: Split suffix.

## Ticket Dependencies

**Blocker** — a ticket named in another ticket's `blocked_by` list, or a whole epic named in an
epic's own `blocked_by`. A ticket's `blocked_by` names tickets of its own epic only.

**Blocking** — a ticket blocker is *blocking* until its own work is `done` **and** every ticket in
its fork subtree is likewise no longer blocking. This is the only question `blocked_by` resolution
asks, and it is the reason a ticket's own `done` is not enough to release its dependents. A
whole-epic blocker is blocking until every ticket in it is done and the epic is a **Merged epic**
(`on-landed` policy) or a complete epic (`on-done` policy). With auto-merge on, an epic is complete
only once it has merged, so both policies wait for the merge. An epic's own `auto_merge`
(`ticket.md`, `true` or `false`) overrides the project's auto-merge setting; absent, it inherits it.
Such an epic is complete for its dependents only once merged, so with `false` they wait for a
person's merge. A `pr` project never auto-merges. When the blocked epic is a Slice of a split (its
Design lists two or more Slices), only a merge releases it, under every policy and setting, and it
starts from trunk. _Avoid_: Resolved, satisfied, fully-done.

**Frontier** — the tickets an epic could hand to an agent right now: status `open`, with no blocker
still blocking.

**Run order** — the order an epic page lists its tickets in: started tickets by last start, then the
others as the scheduler would take them (blockers first, then lowest number; code review, then verify
while a code review is unfinished; drafts last). Forks stay under their parent. It is a guess for
tickets that have not started.

**Fork inheritance** — a forked ticket inherits its parent's *position in the dependency graph* by
carrying `parent`, and inherits none of its parent's `blocked_by` entries. A fork child's own
`blocked_by` is empty unless it declares a genuine new dependency.

## Decorations and Badges (Log View)

**Decoration** — a git ref (local branch, remote branch, tag, or `HEAD`) that points directly at a
commit. A commit may carry zero, one, or several. Decorations are shown wherever a commit is
presented in detail: each log row, and the commit detail header.

**Badge** — the rendering of a single decoration as its own colored pill.

**Badge group** — multiple decorations on one commit rendered as a single merged pill: one shared
background with each decoration's name keeping its own text color, instead of one pill per
decoration. Used only by condensed rows; normal-width rows render each decoration as its own
separate badge.

**Condensed row** — the narrow-width rendering of a log row: relative dates drop their "ago" suffix,
decorations render as a badge group instead of separate badges, and the gap between subject and
decorations narrows from two spaces to one. Triggered below the same width threshold used elsewhere
for narrow layouts (see Split view). Normal-width rows are unaffected by any of this.

## Navigation Modes

**NavModeHunk** — diff navigation moves between hunks. Active item is a hunk index.

**NavModeLine** — diff navigation moves between individual changed lines. Active item is a changed-
line index.

## App Navigation

**TabID** — canonical identifier of a top-level app destination (`worktrees`, `log`, `status`,
`stash`). This is the only term used for tab identity. `commit` no longer exists as a standalone
tab — commit detail is rendered as the right/bottom panel of the log split view.

**ViewState** — the full navigation payload for a screen. Composed of a `ViewContext` and
`ViewOptions`. This is the canonical navigation term.

**ViewContext** — the durable subset of `ViewState` that determines tab page identity: `Tab`,
`WorktreeRoot`, `Ref`, `InitialPath`. Tab reuse/reset decisions are keyed to `ViewContext`
equality only.

**ViewOptions** — the transient subset of `ViewState` that tunes behavior inside an active view:
`FocusSubject`, `FilterPath`, `FilterStartLine`, `FilterEndLine`. Changes to `ViewOptions` do not
trigger page reconstruction.

**Tab memory** — the app-shell record of the most recent `ViewState` seen for each `TabID`. Used
when switching tabs so users return to their last context in that tab.

**Selected worktree** — the currently highlighted worktree row in the worktrees tab. This is a
focus identity and is distinct from `worktreeRoot` (repository/worktree context used by other
tabs).

**Split view** — the layout used by the log and stash tabs. A list panel (left or top) paired with
a commit detail panel (right or bottom). Orientation is auto-detected from terminal width (same
threshold as status `useStackedLayout`) and toggled manually via the `to` chord
(`toggle-layout-orientation`).

**Panel visibility state** — the three states a split view can be in:

- _Collapsed_ — only the list panel is visible. Default for the log tab.
- _Split_ — both panels are visible. Default for the stash tab. Detail auto-updates as list
  selection changes (j/k navigation).
- _Fullscreen_ — one panel fills the entire screen, the other is hidden. Toggled with `f` on
  the currently focused panel.

Focus and collapse rules: Enter on a list item in collapsed state → expands to split, focuses
detail. Esc from detail → returns focus to list (stays in split). Esc from list while split →
collapses back to collapsed state.

**Pseudo-log-line** — a always-present synthetic row at the top of the log list representing the
working tree. Background-loaded; shows three states: loading, clean ("no local changes"), or dirty
(staged · unstaged · untracked counts). Pressing Enter on it switches to the status tab carrying
the current worktree context.

**Shared worktree context** — log and status tabs share the same `WorktreeRoot`. Switching between
them (via number keys or `g+l`/`g+s`) carries the active worktree to the target tab. The worktrees
tab remains the explicit way to change which worktree the other tabs point at.

**Navigation messages** — the four app-shell message types that child models emit to drive
navigation. All are defined in `ui/nav`:

- `Open(ViewState)` — deep navigation: pushes a new entry onto the global history stack. Reversible
  with `Back`. Used for drill-down flows (e.g., log → commit, status → filtered log).
- `Switch(ViewState)` — tab switching: changes the active tab without adding history depth. Restores
  tab memory for the target tab when no explicit context is supplied. Does not pollute `Back` depth.
- `Back()` — reverse deep navigation: pops the top of the global history stack. When the stack is
  empty (at root), `Back` quits the app.
- `ViewStateChanged(ViewState)` — live view state update: emitted when the active page's internal
  state changes (selection moves, filter changes, ref advances). Updates tab memory but does not
  alter the history stack or trigger page reconstruction.

The app-shell `Update` wrapper calls `AppendViewStateChanged` after every child `Update`, comparing
pre/post `ViewState` and emitting `ViewStateChanged` automatically when navigation is enabled.
Explicit `ViewStateChanged` emissions remain supported for specialized timing needs.

**Leader key** — the one key that says the next key is a gx action. In the TUI it works while an
embedded terminal has focus, and pressing it twice sends it to the session. In the web UI it opens
the **Chord box**, even while the person is typing in a text field. After it, `b` focuses the sidebar, Shift+`B` toggles the
**big prompt box** and `s` stars or unstars the open page.
_Avoid_: prefix key, escape key.

**Chord box** — the small box at the bottom right that lists the keys that may follow the **Leader
key**, each with what it does. A key is a letter or a punctuation mark, such as `,` for back. It
lists only the chords that work on the open page, except the big prompt box chord (Leader then Shift+`B`),
which shows on every page; its label names what it will do ("Big prompt box" or "Normal prompt
box").
_Avoid_: which-key, hint popup.

**Copy mode** — a mode of an embedded terminal where keys move a cursor through the session's
scrollback and select text to copy, instead of going to the session. Scrolling back with the mouse
wheel alone is not copy mode.
_Avoid_: scroll mode, select mode.

## Pull and Push Lifecycle

A pull or push runs as a sequence of **phases**, some of which are interactive prompts and some of
which execute a git command (fetch, pull, push, rebase, stash). The user can leave the flow early in
two distinct ways, which must not be conflated:

**Decline** — the user says No / Esc at a _prompt_ phase (confirm push, stash-before-pull, diverged
menu, force-push confirm). Nothing was executing, so the repository is untouched. Surfaced as
`Result{Aborted: true}`; suppresses the success notification.

**Interrupt** — the user kills a git command that is _mid-execution_. Implemented on top of
`CommandRunner.Cancel()`, which kills the running process. Reuses `Result{Aborted: true}` (so the
success notification is suppressed, same as a decline) but additionally emits a
`notify.Warning("push aborted")`, so the two cases are distinguished only by that warning, not by a
separate `Result` field. Unlike a decline, the working tree _can_ be left in a partial state, so
interrupt is only offered on phases where killing is clean — currently the push flow's network
phases (fetch, push, force-push, tag-push). The local `rebase` phase is deliberately
non-interruptible because killing it mid-rebase leaves the repo in a `rebase-in-progress` state.
Triggered by Esc, gated behind an "Abort push?" confirm modal (default No) to guard against an
accidental keypress; if the command completes while that confirm is showing, completion wins and the
abort becomes a no-op.

## Merge onto Trunk

**`gx merge <branch>`** — the deterministic core of merging a branch/worktree onto the project's
**Trunk**; it never merges onto another branch. Resolves `<branch>` (a literal branch name, or a
worktree-dir name looked up via `git.Worktree`) and trunk, then attempts `git merge --ff-only`. Never
rebases and never leaves the repo mid-operation — on non-fast-forward it reports `needs_rebase` plus
the resolved `branch`/`target`/`worktree_path` and stops. See ADR 0015.

**`gx-merge`** (the skill) — owns the judgment half: on `needs_rebase`, runs `git rebase <base>`
against the target's worktree (or the bare branch if `worktree_path` is empty), invoking
[gx-resolving-merge-conflicts](skills/gx-resolving-merge-conflicts/SKILL.md) on conflicts, running
this repo's checks, then re-calling `gx merge` for the final ff-only merge. It runs with no prompts
and stops on a command error, a missing worktree or failed checks. `gx-cleanup` does not call it: it
only advises on the Cleanup page's Unclear rows.

**Merge ticket** (`type: merge`) — a system-generated ticket in a finished epic whose only job is to
get the epic onto its target with `gx-merge`, when the server's fast-forward merge isn't possible.
For an epic with a pull request, gx rebases and pushes the branch itself and creates one only on a
conflict with trunk; the agent only rebases, and gx pushes.
_Avoid_: land ticket, rebase ticket.

**Complete epic** — an epic whose tickets are all done or cancelled. Its branch may not have merged
yet; once it has, the epic is also a **Merged epic**. A map epic can be complete but never merged,
since it has no branch.
_Avoid_: closed epic, finished epic.

**Merge blocked** — an epic state: a **Complete epic** whose merge failed and waits for a person. It
is shown as "Paused: merge blocked" with its existing merge action. It carries the reason (a **Dirty
trunk**, a git error, a branch that still needs a rebase after the merge-ticket cap) and the fix. For
a **Dirty trunk** the person chooses: set the clashing files aside and restore them, or commit or
discard them first (`dirty-trunk`). A person fixes the cause and merges again. On an epic with a
pull request, blocked on its branch (`needs-rebase`, `pr-foreign-conflict`), that button is **Retry
rebase**: it rebases the branch and pushes it.
_Avoid_: merge failed, root paused (the server's internal name for the same event).

**Rebase on main** — an impl-epic action that moves the feature branch and its ticket branches onto
the current trunk tip while the epic runs. The epic is Paused ("Rebasing on main") for its
duration. If it fails the epic stays Paused as "Rebase on main failed" until the person chooses
"Try again" or "Resume without rebasing".
_Avoid_: Merging (that is the end-of-epic **Merge ticket** flow).

**Merging** — an epic state: every ticket is done or cancelled except an open or claimed **Merge
ticket**, so an agent is rebasing the branch before the server merges it.
_Avoid_: landing (the merge itself is instant), rebasing.

**Merged epic** — an epic whose branch has merged into its target. Distinct from a complete epic,
whose tickets are all done but whose branch may not have merged yet.
_Avoid_: landed epic, closed epic.

**Epic range** — the two commits that bound an epic's work: its base and its tip. Before the merge
they are the epic's current base and its branch. At the merge gx stamps both SHAs on the epic, so a
**Merged epic** keeps its range after its branch is gone.
_Avoid_: epic diff base, merge range.

**Diff page** — the read-only web page that compares two refs of one project: the changes on the
second ref since it forked from the first (a three-dot diff), with the range's commits grouped by
ticket. The epic page opens it on the **Epic range**. It can also show a **Worktree diff**.
_Avoid_: compare page, review page (kept for the later human code review).

**Worktree diff** — what the **Diff page** shows for a directory where an agent works: the commits
since the worktree's base plus its uncommitted edits, with untracked files that git does not ignore
shown as added. The base is the merge-base with **Trunk** for a chat or a **Design worktree**, and
the base gx gave the ticket at claim time for a queue agent.
_Avoid_: working-tree diff, live diff.

**Comment** — a plain-text note the Person writes on a line range, on the old or new side of one file
of a **Diff page**, with the quoted lines stored beside it.

**Diff target** — what a **Diff page** shows and what **Comment**s belong to. Its key is the epic
address when the page shows an epic, else the worktree id (`chat:<id>`, `design:<slug>`,
`ticket:<address>`), else the two refs as typed.

**Fix prompt** — the text Copy prompt puts on the clipboard.

**Show diff** — the entity action that opens the **Diff page** for a chat, a Design, a ticket or an
epic. A chat or a Design opens its **Worktree diff**. A claimed ticket opens its queue agent's
**Worktree diff**, and a done ticket opens its commits. An epic opens its **Epic range**.
_Avoid_: view diff (the older link label).

**Delivery** — a project setting: how a complete epic's branch reaches **Trunk**. `merge` (the
default): gx merges the branch into local trunk itself. `pr`: gx pushes the branch and opens a pull
request on GitHub; a person merges the PR there, and the epic becomes a **Merged epic** only once
GitHub reports the PR merged. _Avoid_: land, landing (retired), merge mode.

**Auto-PR** — in a project whose **Delivery** is `pr`, opening the PR as soon as the epic is
complete, without the person pressing Create PR. The `pr` counterpart of auto-ff-merge.

**Awaiting PR** — an epic pill: a **Complete epic** in a `pr` **Delivery** project that has no PR yet.
It waits for Create PR (or **Auto-PR**) the way an Awaiting merge epic waits for Merge. It is in
Needs you. If the PR closes without merging, the epic returns here.

**Required check** — a GitHub check the PR cannot merge without. gx reads only these to decide CI,
to fix failures and to mark a draft ready; an optional check is ignored. When the head has no
required check, every check counts.

**ci-fix ticket** — a system-generated ticket (`type: ci-fix`) the server forks into a complete epic
that has an open PR, one per failed CI run. It runs like a **Merge ticket**, in the epic's worktree
on the epic branch: it fixes the failure, pushes and exits. Its Resolution lists Check, Cause,
Change, Commit and Outcome (`fixed` or `unfixable`). gx counts attempts from its "CI failed" activity entries, not from Resolutions. A person never
authors one. At most one is open per epic.
_Avoid_: fix agent ticket, babysit ticket.

**Fixing CI** — an epic state: every ticket is done or cancelled except an open or claimed **ci-fix
ticket**. Not in Needs you. Derived like **Merging**.

**Writing PR text** — an epic state: the epic has an open or claimed **pr-text ticket**. Shown in
Running, not in Needs you. Derived like **Merging**.

**pr-text ticket** — a system-generated ticket (`type: pr-text`) that writes the PR title and body
(`Title:` and `Body:` in its Resolution) on the light tier, before the PR opens. gx never edits the
text afterwards. It is commitless and only reads the epic's worktree.

**PR activity list** — the timeline on an epic page of what gx did on its PR (opened as draft, CI
failed, fix pushed, marked ready, rebased, merged ...) and the CI results it reacted to. Ticketless
entries live in `pr-activity.jsonl` beside the epic's `ticket.md`; entries from tickets are read
from their Resolutions. It holds no GitHub reviews or comments.

**"CI failing" pause** — an epic-level pause (derived from the store, like **Merge blocked**) shown
as Paused in Needs you: a check hit its attempt cap (3 per check, 10 per PR), or a **ci-fix ticket**
reported `Outcome: unfixable`. Ends with Try again on the web, or by itself when CI turns green.

**"PR text failed" pause** — an epic-level pause: the **pr-text ticket** gave up after its retries,
so no PR opens. Ends with Try again on the web.

## Launching External Programs

gx runs external programs (`$EDITOR`, the comment editor, `lazygit`, `git commit`) in one of two
modes, which have opposite feedback needs and must not be conflated:

**Takeover launch** — gx suspends and hands the _entire_ terminal to the program; the TUI is not
visible while it runs and resumes when the program exits. Because the takeover itself is the
feedback, no "opening…"/"closed" toast is shown. On return the screen simply refreshes (the diff /
filetree updates under the user). The exception is a **mutation** run this way — `git commit` —
which reports its outcome like every other mutation: `notify.Success("committed")` plus the
repo-mutated signal. Errors always surface loudly.

**Split launch** — the program opens in a split (tmux, kitty with remote control, herdr (a terminal multiplexer), or Ghostty on macOS 1.3.0+) and the TUI keeps running beside it. Here
a toast (`"opened <app> split: …"`) _is_ shown, because it is the only signal that the program
launched and where it went.

## Tab Caching and Reload

**Live page cache** — the app shell keeps one live `tea.Model` per `TabID` (`livePageByTab`).
Switching tabs reuses the same instance, so in-tab view state (selection, scroll offset, split
state, filetree expansion) is preserved across switches. A page is only reconstructed when its
`ViewContext` changes (different worktree/ref). Switching tabs does **not** reconstruct or, by
itself, reload a cached page.

**Repo epoch** — a single monotonic counter on the app shell, bumped once per completed mutating
git operation. It is the canonical "the repository changed" signal. Global (not keyed per worktree)
for now: a mutation in any worktree advances the one epoch. The shell records, per cached page, the
epoch the page's data was last loaded at (`loadedEpoch`, stored shell-side on `livePage`, not inside
the page model).

**`RepoMutated`** — a fifth navigation message (`ui/nav`) emitted as a `tea.Cmd` by any operation
that mutates the repository (commit, amend, reword, bump, rebase, push, pull, stage/unstage, stash
apply/pop/drop/create, worktree create/delete). The emitter only declares "the repo changed"; it
does not name which tabs are affected. The shell intercepts it, bumps the **repo epoch**, and stamps
the currently active page as fresh at the new epoch (the active page is the mutator and self-reloads
to show its own result).

**Auto-reload** — a system-initiated, state-preserving reload the shell triggers on tab activation
_only when the page is stale_ (`loadedEpoch < repo epoch`). Exposed by each cacheable page as
`AutoReload() tea.Cmd` (satisfying the `pageAutoReloadable` interface). Because the user did not ask
for it, it preserves maximum view state (e.g. status uses `refreshPreserveScroll`). This replaces
the previous unconditional reload-on-every-activation.

**Manual reload** — a user-initiated reload via the `R` key. Louder than
auto-reload only in that it flashes a "refreshed" notification; like auto-reload it preserves scroll
position and expand/collapse state. It is also the escape hatch for changes made _outside_ gx
(external terminal git commands), which do not bump the repo epoch.

**Store watch** — the server's event-driven notice that the ticket store changed. It exists because
the store is written by processes the server cannot observe directly: agents running `gx tickets`
verbs, the CLI, and hand edits. It is explicitly **best-effort**: it may miss changes, and it may
fail to start at all.

**Store poll** — the periodic rescan of the ticket store that runs alongside the store watch. Unlike
the watch it is a guarantee, not an optimization: it is what makes "the server eventually shows
what is on disk" true even when no event ever arrives (see ADR 0025).

## Queue Lifecycle (Queue Tab)

**Queue** — the Queue tab's view of the **Server queue**: one server-wide collection of queued
tickets across every project and epic. With no server the Queue tab is empty.

**Hand-driven epic** / **Loop-driven epic** — the two kinds of epic `.scratch/` holds, distinguished
by who writes `status`, not by file format or by anything on disk. In a hand-driven epic (a
wayfinder map, or any epic a person works directly) the person is the sole writer and
`gx tickets set` is their channel. In a loop-driven epic gx owns `status` in-process. The two share
one format, one validator, and one CLI; nothing marks which is which, because ownership is a
property of the writer, not of the epic.

**Replace queue** (`r`) / **Add to queue** (`a`) — the two queueing actions from the Tickets tab,
both server writes behind a confirmation. Replace swaps one project's queue for the checked tickets
(they must all belong to that project); Add enqueues the checked tickets. Neither needs a live run
first, and neither opens a run-start modal. _Avoid_: drain-and-replace, run-start modal (both
removed with the in-process loop, no replacement).

## Slots and Caps

**Slot** — one live agent: a node that is claimed and has a running pane. Paused and waiting-for-children
nodes hold no slot, and merging is daemon work, so it takes none. A slot is a plain count, never weighted by model or context window.

**Cap** — a limit on slots in use. A node starts only when every applicable cap has room; there is
no "which binds first" order. Three caps exist: the **global cap** (`execution-queue.max-agents`,
`config.json` only), the **per-root cap** (`execution-queue.max-agents-per-root`, counted per root
node — an epic or a one-off — and project-overridable) and the optional **project cap**
(`max-agents` in `project.json`; unset means none). Lowering a cap stops new starts only: live
agents are never stopped, and the daemon applies the new value at its next scheduling decision.
`explain` names every full cap with its count (`waiting: global cap 4/4`).

**No bypass** — one-offs, `scratch` jobs and `type: investigate` nodes all count against the same
caps. `--front` sets queue position only. See ADR 0032. A Design session takes no slot: it counts
toward no cap and shows in the Agents tab, not the Queue views.

## One-offs

**One-off** — a commitless ticket in the project's `one-offs` epic, usually submitted from outside gx
with `gx server one-off "<prompt>"` (or `--file <path>`). It is `type: prompt` unless `--type` says
`evolve` or `diagnose`, and it merges no commits. The project is `--project`, else the one owning the
current directory, else `scratch`. One-offs share one **one-off cap** (`max-one-off-agents`) instead
of the per-root cap, and still count against the global and project caps. It keeps one number for
life. A `done` or `cancelled` one-off becomes an Aged-out one-off after 30 days; one that failed or
is Paused stays until a person closes it. _Avoid_: standalone ticket, job. There is one verb and no
spool: when the server is down the submit is refused, never queued for later. See ADR 0033.

**Aged-out one-off** — a One-off finished for more than 30 days. It leaves the indexed `one-offs`
epic for the folder of the month it was created, keeps its address, and can still be found and
opened. See ADR 0053. _Avoid_: archived one-off.

**Dedupe key** — the key (`--unique <key>`; with `--file`, by default the file's absolute,
symlink-resolved path; `--no-unique` opts out; a plain prompt has none) that refuses a live
duplicate. Another ticket of the same project with the same key that is not `done` or `cancelled`
counts as live, Paused copies included. The refusal is `duplicate-live`: it returns the existing
ticket's address and writes a `submit-refused` event.

**Result** — the `## Result` section a one-off's agent writes its answer into (with `gx tickets
section`, under the `gx-one-off` skill). `--wait` prints it and `--notify` sends it to chat.

**Wait** — `--wait` blocks until the ticket ends and survives a server restart. `--timeout` stops
only the waiter: the ticket keeps running. On a duplicate-live refusal `--wait` follows the
existing ticket.

## Schedules

**Schedule** — an action a person set up, plus the days of the week and times of day it runs, in the
machine's local time. The action is a prompt for an agent, a Shell command, a Cleanup or a Daily
full check. It belongs to one project (`scratch` by default) and lives in the ticket store, so every
machine that shares the store sees it. _Avoid_: cron job, timer, recurring task.

**Scheduled run** — one run that a Schedule started, at a set time or from "Run now". For a prompt
action it is a One-off, and its agent may notify the person; nothing is sent unless it does. For the
other actions it runs without an agent. _Avoid_: job, execution.

**Shell command** — a Schedule action that runs one command line on the machine and records its
output and exit status.

**Cleanup** — a Schedule action that cleans every watched disk, one line of output per disk. It
takes the Check lock before a `go clean -cache` command.

**Daily full check** — a Schedule action that runs the full check on the newest commit. It skips
the run when the Last green commit is already that commit.

**Daily run** — the Scheduled run of the Daily full check action.

**Last green commit** — the newest commit whose full check passed.

**Affected verify** — a verify that checks only what changed since the Last green commit.

**Late limit** — how late a missed run of a Schedule may still start. Only the latest missed time
runs, and only within this limit; past it, the run is skipped.

**Schedule switch** — a Schedule's on/off state on one machine. Each machine keeps its own, so a
Schedule runs only on the machines where it is on. A new Schedule is on only where it was created.
_Avoid_: enabled flag (it is not a property of the Schedule file).

## Recovery

When a ticket is Paused, the server tries to get it moving again without a person. Recovery repairs the
orchestration, never the work: it may nudge a pane or call the server's own verbs, but it never
writes code or commits. See ADR 0034.

**Recovery catalog** — the known failure signatures, as Go data in the `recovery` package and
printed by `gx recovery catalog`. Each entry names a `(type, kind)` signature, an executor (`rule`,
`agent` or `person`), an authority (`low`, `medium`, `high`), the remedy verbs it may use, and
whether it is enabled. `recovery.enabled` is the global kill switch.

**Recovery rule** — a catalog entry the server applies itself, in Go (`executor: rule`). It calls the
same verbs as a person, with the same refusals and merge lock, stamped `actor: recovery`. _Avoid_:
bare "rule".

**Investigate ticket** — a `type: investigate` child the server opens when a failure needs judgment
(`executor: agent`) or matches no entry. It runs `gx-investigate` in unattended mode, is queued
`--front`, and is commitless by type, so nothing it commits can merge. Its report is its `## Result`.
It is never itself recovered; any other ticket opts out with `recover: false`.

**Migration step** — a named, ordered entry in the one registry of ticket-store migrations. Each
project records the steps it has applied, and the server runs the ones a project lacks at start.
_Avoid_: migration version, schema version.

**Migration block** — the state of a project whose ticket migration failed: the server claims none
of its tickets until the saved failure clears, then carries on by itself. A person can still
answer, edit and land its tickets. Not **Paused**, and not **Missing trunk**. _Avoid_: held project,
paused project.

**Fix agent** — an interactive session a person starts to fix one thing gx could not: a ticket that
is paused or in error (it runs `gx-investigate`, from the web "Fix agent" button, the TUI's
Investigate item, or `gx agents fix`), or a project whose ticket migration failed at server start
(from the web "Fix agent" button). One per ticket or project. Not an **Investigate ticket**, which
the server queues by itself and runs unattended. _Avoid_: investigate session, investigate tab.

**Authority** — how far recovery may act on a matched entry. `low` and `medium` apply on their own.
`high` never does: recovery writes the remedy it would run as a `## Proposed Remedy` section and a
`recovery-proposed` event, then escalates. A person runs it with `gx server tickets approve <addr>` (key
`A` on the Queue tab), which refuses `proposal-stale` if the ticket changed since.

**Escalation** — recovery giving the ticket back to a person: no match, a `person` entry, a high
proposal, a cap reached, or a **failed recovery** (the recovered ticket fails again in its next
iteration). Recovery runs at most once per `(ticket, kind)` and three times per ticket.

## Notification Surfaces

The places a run or session event can surface. The TUI and the Toast are surfaces. Desktop (the
**Banner**), Web toast, Telegram, Slack and **Push** are the five **Channels**, each with a switch
and a kind list. They are distinct surfaces, not levels of the same thing: an event may reach any
combination of them. (A **destination** is something else — see below.)

**TUI** — Queue tab state, driven by `reduceLiveEvent`. Everything gx knows shows up here.

**Toast** — transient in-TUI feedback (`ui/notify`). Only meaningful while someone is looking at the
screen. The web UI has its own toaster for web toasts, such as the Rest period warning. That is not this Toast.

**Chat** — the outbound Slack/Telegram surface (the wrapper sinks). Deliberately a small, fixed
subset of run events, for a person away from the terminal. The word **push** is retired for this
sense: it collided with `git push`, and `notify` was already taken by the toast package. **Push**
now names the web push surface below. Telegram and Slack are two Channels, each with its own switch
and kind list. Chat can send every kind.

**Banner** — an OS-level notification, sent once by the server (never by a TUI), with an optional
sound. For a person at the machine who isn't looking at the session it concerns. Distinct from a
**toast**, which lives inside the TUI. It is the Desktop Channel, with a switch and a kind list. It
can send every kind; only Session alert and Design question play a sound.

**Push** — a Web Push notification the server sends to a subscribed device, even with the web app
closed, with the Banner's text. It is a Channel with a kind list and can send every kind. It has a
server-wide switch beside the contact email, plus the per-device switch. Not gated by AFK mode; only
the open-on-screen rule skips it, and so does a visible web tab while the Web toast channel would show the same kind (the push would repeat the toast). Distinct from **Chat** and **Banner**.

**AFK mode** — a person-set, machine-wide state in which interactive session events also go to
**Chat**, for a person away from the machine. It adds a surface; it never silences banners.

**Rest period** — a time when gx tells the person to stop using it: a **Bedtime** or a **Break**.
The server owns it, so every open browser and phone shows the **Rest screen** at once. Banner, Push,
Chat and sound stay quiet during it, and gx never sends the held-back events later. There are two
exceptions. For Claude login notifications gx sends the current one when the rest ends if its cause
still holds. Every Cost jump notification that came during the rest is sent when it ends. Agents
keep working. The person can end it early with "Unlock anyway", which takes effort.
_Avoid_: lock, lockdown (gx already has the Server lock, the Check lock and the merge lock).

**Bedtime** — a **Rest period** that covers a daily time range the person sets, such as 22:00 to
08:00, in the server machine's time zone.

**Break** — a short **Rest period** that starts after a stretch of active work, such as 5 minutes
after 55 minutes.

**Rest screen** — the full-screen view the web UI shows during a **Rest period**: a mascot image, a
message and the time it ends. The TUI never shows it.

**Destination** — a chat transport plus its target (a Telegram chat id or a Slack webhook URL). The
unit of chat batching, gating and muting: two projects with the same target share one destination.
A `project.json` `notifications` block replaces the global one whole; with no override a project
uses the **global destination**, which also receives every server-level event. `gx notify
--enable/--disable <transport>` acts on every destination of that transport, `--project <name>`
narrows it to that project's destination.

**Channel** — one of the five places the person can turn notifications on or off and choose what
they get: Desktop (the **Banner** and its sound), Web toast (the web app's toaster, shown only
while the web app is open), Telegram, Slack and **Push**. Each channel has its own switch. Each
**notification kind** reaches any mix of channels. A channel is not a **destination**: Telegram
is one channel however many destinations it has. _Avoid_: surface (that also covers the TUI and
the Toast), transport (the code's word for Telegram or Slack only).

**Notification kind** — one row of the shared catalog of things gx can notify about, such as a
Paused ticket or an epic complete. A channel sends a kind only when the kind is checked for that channel.
System messages about a channel itself (mute notices, test messages) are not kinds.
_Avoid_: event type, notify kind.

**Counts line** — the line of state tallies a chat message may carry, in place of a fraction:
`8 done · 2 in progress · 1 paused: 07 · 10 total`. A **ticket counts line** tallies the ticket
states within one epic (`done · in progress · paused · blocked · ready · total`); a **queue counts
line** tallies the epic states across the Queue (`done · in progress · paused · failed · total`).
Zero clauses are suppressed except `done` and `total`, which always render. Counts are always
**epic-truth** — recomputed from disk over the whole epic — never scoped to one run's own progress.

**Headline** — the first line of a chat message: status icon, status word, then what it is about
(the ticket's `epic/NN` and title, or the epic or session name when there is no ticket). A phone
toast shows little more than this line. _Avoid_: header (the old project-name line above a message),
title (the ticket's own title, which the headline carries).

**Status word** — the one word in a headline that says what happened, e.g. Done, Merged, Answer.

## Web app shell

**App shell** — the part of the web UI that stays on screen across pages: the sidebar, the shared
PageHeader and the jump menu. There is no top bar. Pages render inside it. (The TUI's app shell, in
**Tab Caching and Reload**, is a different thing.)
_Avoid_: layout, chrome

**Scratchpad** — the one plain-text note the gx server keeps for the person, shown over any page of
the web UI. It is the same text in every **Workspace** and on every device.
_Avoid_: note, floating note, memo

**Tray** — the group of system health icons in the sidebar footer: CPU load, memory use and free
disk space of the gx server's machine. Each icon shows a state; its popover shows the values. The
name comes from the macOS menu bar.
_Avoid_: status area, indicators bar

**Text box** — any native input or textarea in the web UI that the person types text into. A
**Prompt box** is a text box with extras. The vi editor is not a text box.
_Avoid_: input, field, text field

**Text box kind** — what a **Text box** is for, which sets its AutoFill behaviour: prose
(multi-line free text), line (a title, slug, name or setting), search, or credential (login and
setup).
_Avoid_: variant, type

**Broken rule report** — what the web UI sends when, in production, it finds one of its own rules
broken. It is filed as a **Follow-up**, one per rule and broken value.
_Avoid_: client error (a crash in the browser, which is only logged)

**Prompt box** — the text field where the person writes to an agent or answers a question: the chat
composer, the design composer and note, the answer boxes, the deny note, the start-over reason and
the schedule prompt. It is a textarea, or, with vi mode on and a pointer that is not coarse, an
inline vi box with a **mode pill**. The **big prompt box** setting (Leader then Shift+`B`) doubles every
prompt box's rows.
_Avoid_: input, composer (that is one kind of prompt box), text area

**Prompt file** — a file of any type but PNG, JPEG, GIF or WebP that the person adds to a prompt. The
agent gets its path, not its content. Those four types are prompt images, which the agent sees as
pictures.
_Avoid_: attachment, document, upload (as a noun)

**Large editor** — the full-size vi editor a **Prompt box** opens with its expand button or
Cmd/Ctrl-G. It ignores the **big prompt box** setting.
_Avoid_: big editor, editor sheet, modal editor

**Device type** — which of three layouts the web UI uses, chosen by viewport width alone: phone
(below 640px), tablet (640 to 992px) or desktop (from 992px). A resized desktop window gets the
type its width gives.
_Avoid_: breakpoint, form factor

**Dev mode** — the server-wide switch that makes the web UI load from a Vite dev server the gx
server runs itself, from the **Dev checkout**, instead of from the built files. Flipping it takes
effect at once and reloads every open page. When Vite is down, pages get the built files and an
error. For people working on gx itself.
_Avoid_: dev frontend (the old config name), dev server (that is Vite, not the mode)

**Dev checkout** — the gx source checkout whose `webui/` the **Dev mode** Vite serves: the
checkout the binary was built from, unless the config names another one. A release build has none,
and then Dev mode is not offered.
_Avoid_: dev directory, source dir

**Dev build** — a `make install` run in the **Dev checkout**, started from the Restart server
dialog. The server runs it, so it goes on when the dialog closes, and only one runs at a time. It
is offered only when the binary it installs is the one a restart would start. A good Dev build
does not restart the server; the person still clicks Restart.
_Avoid_: rebuild, server build (sounds like the gx server's own state), compile

## Web workspaces

**Workspace** — a named theme the person creates to group what they work on now: Designs, epics and
chats (agents follow their epic), for example "gx bugs" or "research". An item is in exactly one workspace, and each workspace keeps its own Sort.
_Avoid_: group, board, project (a project is a registered repo)

**Manage workspaces** — the dialog, opened from the switcher, that lists workspaces in order. The
person renames one in place, reorders with up and down buttons, and deletes behind a confirmation
that says how many members go back to the **Default workspace**. The Default row can be neither
renamed nor deleted.

**Default workspace** — the workspace every new Design, epic and chat starts in, and where "Remove from
workspace" sends an item back. It cannot be deleted. Not the repo's default branch.
_Avoid_: Main, inbox

**Active workspace** — the workspace the person is working in now. Opening an item in a workspace
makes it active; opening a held item or an Other row leaves it unchanged. The sidebar lists only its items and offers the others in a switcher.

**On hold** — a mark on a Design or epic the person does not want to deal with now. A held item
leaves the main lists. It is not the same as being in no workspace.
_Avoid_: snoozed, paused (a pause is a queue or ticket state), archived

**Archived epic** — a finished epic or Design the person has put away. It leaves every list except the
Archive page, its agents are hidden with it, and Unarchive brings it back with its agents and its workspace.
Not the same as On hold, which is for unfinished work set aside for now.
_Avoid_: deleted, closed, hidden

**Other section** — the fixed section at the bottom of the web sidebar, below On hold. Its contents are the
same in every workspace, but its order follows the active workspace's Sort. It lists the agents that belong to no workspace: One-off agents (agents of tickets
in a project's one-offs epic) and project-level Fix agents (a Fix agent for a failed project ticket
migration, which has no epic). Any agent whose epic is a one-offs epic is here too, such as a Fix agent
on a One-off ticket or an Investigate agent for a failed one-off, because that epic has no sidebar row.
It has no Move or Hold actions, and opening a row leaves the active workspace unchanged. A Fix agent
on a ticket and an Investigate agent of any other epic nest under its row. A Follow-up is a ticket, not a session, so it has no sidebar row.
_Avoid_: Misc, Unfiled

**Entity** — one of the six things a web action runs on: epic, Design, ticket, chat, design draft or
chat draft. The **action registry** declares each action once per entity type. Not a menu item or a
queue item.
_Avoid_: item (clashes with menu item and queue item)

**Chat session** — a plain agent session, the **Interactive session** that has no Session ticket.
The web UI calls it "Chat" and "Chats". The Slack/Telegram **Chat** (see Notification Surfaces) is
the other meaning. In the web UI the plain-agent-session meaning wins; the notification surface is
never called Chat there. A chat is a member of a workspace, keyed by its session label.
_Avoid_: using "chat" for a Design session or a Queue agent

**Closed chat** — a **Chat session** that no longer runs because it was removed or stopped. A removed
one has left the sidebar; a stopped one is still there as Exited. _Avoid_: archived chat (only an
epic is archived), deleted chat, old chat.

**Small task** — a change the Person asks for in a **Chat session**, which the Agent delivers to
trunk (merge or PR) from that one chat, in its own worktree, with no **Design**. It has no spec,
**Slice** or tracker record. _Avoid_: quick task, mini Design, ad-hoc epic.

## Web access

**Web login** — one device's signed-in state in the web UI, made by one successful login with the
password and, when TOTP is on, a TOTP code. The person can rename it, and revoke it from the
Settings page. A phone's browser and its home-screen app hold separate web logins.
_Avoid_: session, device session (a session is an agent session), sign-in

**Claude login** — the Claude subscription sign-in that the Claude CLI keeps on the gx computer and
that every Claude agent uses. It is separate from a **Web login**, which signs a device in to gx.
_Avoid_: session, web login

**Login hold** — a queue-launched Claude agent stopped by a logged-out **Claude login** or a locked
keychain waits in place. Its ticket is not **Paused**, gx neither finishes nor merges it, and gx
carries it on by itself once the login works again.
_Avoid_: logout pause, **On hold** (a mark on a Design or epic)

**Setup code** — a short one-time code that the CLI prints while the web UI has no password yet,
or after the CLI resets the authenticator. The person enters it on the setup page to choose the
password and TOTP, or on the login card to add a new authenticator. It works once and expires after
an hour.
_Avoid_: token, setup token, invite code

**Hosted file** — a file on the gx machine that the web UI shows to a logged-in person, through a
gx link instead of a server the agent starts itself. Only files under a known root qualify, and a
file matching the deny list (`.env*`, `.git`, `.ssh`, private keys and so on) never does.
_Avoid_: shared file, published file, served file

**Known root** — a folder whose files gx may host: a registered project repo or one of its
worktrees, the tickets store, a system temp folder, or a folder listed in the config list
`server.web.files.roots`. In a temp folder, only files the gx user owns count. The deny list and
gx's own folders stay refused inside any root.
_Avoid_: allowed dir, whitelist, scope

## Settings page

**Settings category** — a labelled group of Settings sections in the settings sidebar and on the
phone's Settings home, such as Agents or System. It holds no rows of its own.
_Avoid_: page group, tab

**Settings section** — one page of the settings page, listed under its Settings category, such as
Models. It holds Settings groups.
_Avoid_: page, panel

**Settings group** — a titled block of rows inside a Settings section, such as Claude inside
Models.
_Avoid_: subsection, card

**Agent environment variables** — `NAME=value` pairs the person sets globally and per project,
which gx sets on every agent session it starts. A project's pair wins over a global pair of the
same name. Changes reach new launches only.
_Avoid_: tab env, extra env

## Stats page

**Pinned chart** — a chart the person keeps at the top of the Stats page, in the "Pinned" section
instead of its own section. Every device shows the same Pinned charts. Unrelated to a "pinned"
Harness.
_Avoid_: favorite, starred chart

## Commands and completion

**Command** — text at the start of a session's prompt that the harness runs itself instead of sending
it to the model: `/name` for Claude and Codex, `$name` for a Codex skill. A skill, a custom command
file, a plugin command and an MCP prompt are commands too. _Avoid_: slash command alone (it misses
the Codex `$` form).

**Built-in command** — a command the harness ships. gx keeps its own list of them per harness,
because neither harness can list them all. Not a **Bundled skill**, which gx ships.

**Command list** — what the **Completion menu** shows for one harness in one worktree: the harness's
own list merged with gx's built-in commands (Claude `/`), gx's built-in commands (Codex `/`) or
Codex's skills (Codex `$`).

**Completion menu** — the menu that opens over or under a text field while a person types a
**Command**: the Agents composer, the design composer, the New session form's First prompt and the
chat draft's brief. In the brief it can open at the typed line, over or under it. It fills the text
and never sends.

**Key input** — the key bar and text field of the web screen view. They send keys or literal text to
a live **Session** through the keys route.

## Skills

**Bundled skill** — a skill that ships inside gx and is installed with it. Every bundled skill is
named `gx-*`. A bundled skill calls only other bundled skills, so gx works without any skill the
person installed separately.

**Vendored skill** — a bundled skill copied from a third-party repo, its **upstream**, and kept in
step with it. gx may change its copy; a sync pulls the upstream's later changes and keeps gx's.
Contrast with a bundled skill gx wrote itself (e.g. `gx-verify`), which has no upstream.
_Avoid_: external skill (for a vendored one).

**Skill source** — a folder of skills outside gx that the person installs with `gx skills install
<dir>`. gx remembers it and re-syncs it on every bare install and server start. Each direct
subfolder with a `SKILL.md` is one skill. _Avoid_: skill repo, skill pack.

**Third-party skill** — a skill installed from a **Skill source**, not shipped with gx. Not a
**Vendored skill**, which gx copies into its bundle. _Avoid_: external skill, user skill.

**Sync strategy** — how a sync brings a vendored skill's upstream changes into gx's copy. **Merge**:
a 3-way merge of the upstream change into gx's copy, then a review of the result. **Port**: no
merge; each upstream change is read and carried over by hand only if it matters to gx's copy. Port
suits a copy gx has largely rewritten.

## Mocks

**Mock state** — one screen of a stored mock, named and drawn at one width.

**Part** — a named piece of a **Mock state** that a ticket builds and the check compares.

**Screen check** — gx's compare of a built **Mock state** with the stored one. It records a pass or
a fail for each **Part**. It does not compare a time length, a clock time, a date or a day word.
_Avoid_: mock gate.

**Mock repair** — replacing a stored **Mock state** with the built page, with a proof for each
difference. gx compares the whole state, also the parts a ticket does not list.

**Mock review** — the Person's review of an epic's open differences and repairs.

**Mock review ticket** — the ticket that prepares an epic's **Mock review** and holds it.

## Presentations

**Presentation** — an ordered list of **Slides** that belongs to one **Project** and that a person views
in the web UI. An Agent makes it when a person asks for one. _Avoid_: deck, slideshow, slides (for the whole).

**Slide** — one screen of a **Presentation**, built only from **Slide components**. _Avoid_: page.

**Slide component** — one of the fixed kinds of content a **Slide** can hold, for example a list or a
table. gx decides how each looks, so all presentations share one style. _Avoid_: block, widget, element.

**Presentation chat** — the **Chat session** that last changed a **Presentation**, or that a person
started from its page since. The web UI shows it beside the **Slides**. A Design session or a Queue
agent is never one. _Avoid_: presentation session, slide chat.

## Checks

**Check** — one kind of verification (format, lint, typecheck or test) gx runs on a project, either
on the changed files or as a full run. It comes from the gx defaults or from the project's check
config. _Avoid_: suite, task, test target.

**Check lock** — the machine-wide lock a check run takes when it runs the test kind. It has two holds. A shared hold lets at most two **Heavy test runs** go on together. An exclusive hold runs alone: a `gx check --full` run and the disk cleaner (before `go clean -cache`) take it. A run that needs a hold waits for the lock, and a ticket whose agent waits shows a waiting label.

**Heavy test run** — a test run that takes a shared hold of the **Check lock**: a normal `gx check`
that runs the test kind, or a direct `gx brief go-test` run of the slow packages with no `-run`. The
slow packages are any `...` pattern, and `./server` and `./testutil/gxfixture` with every folder
under them. A run that names tests with `-run` is not heavy.

**Flake** — a test that fails and then passes on a rerun with no code change. A flake counts as a
failure: a pass on retry is not a pass. This holds for gx's own test runs. A PR check that passes on
the server's one rerun counts as green for the PR, and the follow-up is the record. A known flake is an open follow-up, not an entry on a list.
_Avoid_: intermittent failure, known failure.

**Pre-existing failure** — a test or flow that fails on the branch and fails the same way on its
base, so the branch did not cause it. Like a flake, it is tracked as an open follow-up.
_Avoid_: known failure, baseline failure.

**Branch fault** — a test that fails on every rerun on the branch and passes on its base: the
branch broke it. Only a branch fault is fixed or reported as the branch's problem.
_Avoid_: regression (when the base was not checked).

**gx defaults** — the checks gx picks by itself for a project, from the tools it finds. A project
with no check config uses only these.

**Check config** — the project's own command per kind of check, committed in its repo. A kind it
leaves out uses the gx default. An empty check config means the project keeps the gx defaults.
_Avoid_: test config.

**Onboarding** — gx asking the person for a project's missing check config, with a recommended
answer for each kind. A project with any check config, even an empty one, has nothing missing.
_Avoid_: setup, init.

**Scan chat** — the chat in which the `gx-project` skill proposes a project's check config.

**Input owner** — the client (TUI or web UI) or gx that holds a session's keys. Only the owner's keys
reach the agent; a non-owner's keys are blocked with a take-over hint. The PTY size follows the last
client owner, and gx never resizes it. gx takes the role for one `Deliver` batch (the typed text and
its first Enter, the draft clear, or one later Enter) and gives it back after. A session that starts
with a first prompt also gives gx the role from launch until gx types that prompt, or until the
session is Blocked before gx typed it. In the web, a client can own a **Queue agent**'s input only
while the agent is Blocked and after the person confirmed "Enable typing".
_Avoid_: controller, focus.
