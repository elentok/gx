# Promote to Initiative

## Problem Statement

A gx-design session can find, at the Chart step, that my original prompt is too big for one
reviewable PR. Today the Agent only says so, stops, and tells me to run `/gx-initiative` "with this
idea". That is wrong twice. `/gx-initiative` takes the address of an Initiative that already exists,
not a text, so I must first delete the Design and create the Initiative by hand. And "idea" does not
say which text is meant.

## Solution

The Agent asks me with one card. The card says why my original prompt is too big and suggests
Milestones. When I pick **Promote to Initiative**, gx does the whole change: it creates an
Initiative with the Design's name and my original prompt, deletes the Design, and starts a new
session that runs `/gx-initiative`. The web takes me from the Design page to that session.

Nothing is lost when something fails. gx saves a copy before it deletes anything, shows every
failure on the web, and finishes a promote that a server stop cut off.

## User Stories

1. As a person, I want a card when the Agent finds my original prompt too big, with the answers Promote to Initiative (recommended), Narrow this Design and Keep it whole, so that I decide with one answer.
2. As a person, I want the card to show why the prompt is too big, suggested Milestones that each deliver a result of their own, and that the Design gets deleted, so that I know what I am picking.
3. As a person, I want cards and skill text to say "your original prompt", never "idea", so that I know which text is meant.
4. As a person, I want nothing to be promoted until I answer, so that I stay in charge. The card has no "stop" answer and waits.
5. As a person, I want Narrow this Design to make the Agent ask for a smaller goal and list the rest as out of scope, so that I can keep one small Design.
6. As a person, I want Keep it whole to make the Agent continue charting, so that I can overrule the size warning.
7. As a person, I want a Design that belongs to a Milestone never to offer Promote to Initiative, so that an Initiative is reshaped only at its Gate.
8. As a person, I want a Design with a Destination or tickets never to be promoted, so that no decision is lost.
9. As a person, I want the Initiative to have the Design's name, so that I find it under the name I chose.
10. As a person, I want the whole Design text kept word for word inside the Initiative's original prompt, with its headings one level down, so that no part of it is cut off or read as an Initiative section.
11. As a person, I want the Agent's reason, suggested Milestones and checked code facts below the original prompt, marked as suggestions and not decisions, so that the work is not done twice.
12. As a person, I want the Design's images to move with the original prompt, so that nothing I showed is lost.
13. As a person, I want the Design, its worktree and its branch removed and every live session of that Design stopped for good, so that nothing old keeps running.
14. As a person, I want a refused promote to change nothing, show me the reason and offer Narrow this Design or Keep it whole, so that I can go on in the same session.
15. As a person, I want the new session to run `/gx-initiative` in the trunk checkout, with the project's usual agent, the strongest tier and the Design's workspace, so that it is ready to shape the Initiative.
16. As a person on the Design page, I want the web to take me to the new session, so that I do not have to look for it. A later visit to the old Design address leads to the Initiative.
17. As a person running gx-design in a session that the server did not start, I want the promote to work the same, with the Agent telling me the result and ending its run, so that I am not left with a dead Design.
18. As a person, I want a new session that does not start to leave the Initiative in place and take me to its page with the error and a Start session button, so that I can retry from the web.
19. As a person, I want a failure that leaves the Design in place to show "Promote to Initiative failed:" and the error on the Design page, so that I know why my session stopped.
20. As a person, I want a failure after the Design is deleted to show a lasting notice on every web page with the error, the copy's location and a Try again button, so that I cannot miss it.
21. As a person, I want Try again to create the Initiative from the saved copy, start the session and open it, so that I recover without leaving the web.
22. As a person, I want the server to finish, at its next start, a promote that it did not finish, so that a restart or crash loses nothing.
23. As a person, I want no other new epic or Design to take the name while a promote is unfinished, so that the promote can still finish.
24. As a person, I want every unshaped Initiative with no running session to show "Not shaped yet." and a Start session button that opens the new session, so that I can shape it from the web.
25. As a person, I want an Open session link instead of the button while a session that gx started for the Initiative runs, so that I do not start a second one.
26. As a person, I want both gone once a Milestone has a Design, so that the page shows only what I need.
27. As a person, I want a start error above the button, so that I know why nothing started.
28. As a person, I want `/gx-initiative` to read the original prompt and its images before the first question, and to treat the Agent's findings as suggestions, so that it starts from what I already said.
29. As a person, I want every Milestone Design to get its own copy of the Initiative's images, so that its page shows them and its Agent reads them.
30. As a person, I want `gx initiatives new` to keep a text with its own headings whole too, so that every Initiative is stored right.
31. As a maintainer, I want the gx-design skill and the Initiatives and Milestones spec to say that an Initiative replaces a Design only when the person picks it, so that the docs match the behaviour.
32. As a person who uses Codex, I want all of this to work as it does with Claude, so that my agent choice changes nothing.

## Implementation Decisions

### Too big card

The gx-design skill's "Too big" rule changes. The Agent judges size during Chart, before it writes
anything into the map, so no Destination and no ticket exists when it asks. There is still no
threshold.

In a plain Design the Agent prints one `options` card in the gx-grilling round format with three
answers: **Promote to Initiative** (recommended), **Narrow this Design** and **Keep it whole**. The
card shows why the original prompt is too big, the suggested Milestones (a name and one line each)
and that Promote to Initiative deletes this Design and starts a new session. Suggested Milestones
are vertical slices: each brings a deliverable result of its own. They are never split by layer
(server, web, docs), and the skill text holds no layered example.

- Promote to Initiative: the Agent runs `gx designs promote` and passes its findings. It does
  nothing else first.
- Narrow this Design: the Agent asks for a smaller goal and lists the rest as out of scope.
- Keep it whole: the Agent continues charting.

In a Design with `initiative:` the skill keeps today's rule: narrow this Milestone by answering
"later" for the excess. It offers no promote. When a map already has a Destination or tickets, the
skill never offers Promote to Initiative.

When the command is refused, the Agent shows the reason and asks again with Narrow this Design and
Keep it whole. When it succeeds in a session that the server did not start, the Agent reports the
Initiative and the new session (or the start error) and ends its run. It does not touch the deleted
worktree again and does not tell the person to run a command.

Skill text and cards say "your original prompt". The action is named Promote to Initiative; the
glossary lists the words to avoid.

### `gx designs promote`

`gx designs promote <project:epic>` takes the Agent's findings as input. Empty findings are refused.
Like the other `gx designs` verbs it never starts the server (a dead socket is a refusal) and has
`--json`. Its text output names the Initiative and the new session. A created Initiative whose
session did not start is reported the way `gx designs open` reports a map whose session did not
start: an error in text mode, and fields in `--json`.

The command only sends the request and prints the answer. The server does all the work and does not
stop when the caller goes away: stopping the calling session can kill the command process. The new
route has no web variant, because a web button for Promote to Initiative is out of scope.

### Promote checks

The server answers a refusal before anything is stopped, saved or deleted. It refuses when:

- the address is unknown or is not a map epic;
- the map belongs to a Milestone (`initiative:`);
- the map has a Destination or tickets;
- the name is not free for an Initiative: the rule of `gx initiatives new` for `<slug>` and
  `<slug>-design`, leaving out this Design's own folder and own design branch;
- the findings are empty;
- the saved copy cannot be written.

Live design sessions are not a reason to refuse. Design commits and uncommitted edits are not
either: promoting discards them, as deleting does.

### Promote sequence and saved copy

The server holds the Design's open lock for the whole promote, so no open, delete, worktree request
or second promote runs in between.

1. Run the checks.
2. Save a copy: the inputs of the new Initiative (its name, the whole Design body, the findings and
   the images), the target workspace and the fact that a promote is unfinished. It holds no built
   Initiative. It is written atomically, so a half-written copy is never acted on.
3. Stop every live design session of the map with the no-resume stop. Their records stay, as after
   a delete.
4. Check again from disk that the map is still uncharted. Then remove the design worktree, the
   branch and the map folder.
5. Build the Initiative from the copy with the running gx code, create it and place it in the
   workspace. A finish after an upgrade then writes the current format.
6. Remove the copy.
7. Start the new session.

The server writes and removes the copy. It is not a ticket or epic field, so there is no schema
change and **no migration step**. While a copy exists, every command and web flow that creates an
epic or a Design refuses its name. The shared name rule (`epicname.Taken`) counts an unfinished
promote, so the copy is stored where that rule can read it with no server: `gx initiatives new` and
`gx tickets epic add` refuse the name too. The promote's own create, also from Try again or a server
start, leaves its own copy out of the check.

A write that was meant for the Design must not land in the Initiative, which has the same folder
path. The promote holds the design numbers writer's per-map lock while it removes the Design and
creates the Initiative (steps 4 and 5). A write that is already running finishes first. A later one
reads the epic after the create, finds no map and writes nothing.

### Initiative created by a promote

The Initiative takes the Design's name and so its folder path. Its frontmatter is what
`gx initiatives new` writes; no Design frontmatter is copied.

Its `## Initial prompt` section holds:

1. the whole Design body, word for word;
2. a `### Agent's findings (suggestions, not decisions)` heading, followed by the findings: why the
   prompt is too big, the suggested Milestones, and facts checked in the code, each with its source.

Every line of that text that starts with `## ` moves down one level to `### `, also inside a code
block, because section splitting does not skip code blocks. Other heading levels do not change.

One piece of code builds an Initiative from a prompt text and moves the headings down. Both
`gx initiatives new` and the promote use it. `gx tickets epic add --kind initiative` takes a whole
epic body and stays as it is.

### Images

The Design's images are saved in the copy and written to the Initiative's `images/` folder. The
folder path is the same, so the paths under `Images:` stay valid. The Initiative web page shows no
thumbnails.

`gx tickets epic add` with `--initiative` copies every image of the Initiative into the new map's
own `images/` folder and lists the new paths under `Images:` in the map's `## Initial prompt`. When a
copy fails, the command fails and leaves no map. An Initiative with no images changes nothing. The
logic sits in this command, not in the skill, because it is the one that creates every Milestone
Design.

### New `/gx-initiative` session

The server starts it in the project's trunk checkout, with the project's launch harness and the
`/gx-initiative <project:slug>` skill command in that harness's form. The start request names the
strongest tier, because a launch that is not a Design launch and names no tier gets the worker
tier. It is a plain session: no flow (so it is not a Design or Triage session), no ticket and no
tie to a map. The server records which Initiative it was started for, in the session's own
metadata, so the tie survives a server restart. That record is not a flow.

It goes into the Design's workspace. A plain session is placed by its own id and falls back to
Default, so the server adds the new session to that workspace itself. The Initiative stays in that
workspace too, and a rescan that runs between the delete and the create must not drop that
membership.

Any refusal or failure to start (for example, a missing agent program, an unknown harness or no
trunk checkout) is a start error. The Initiative stays.

### Web after a promote

Every web page that shows the promoted Design's page goes to the new session once the promote ends.
When the session did not start, it goes to the Initiative page, which shows the error. The move
replaces the history entry, so Back does not return to the dead Design page. A Design address that
now names an Initiative leads to the Initiative page, also on later visits. Other pages do not move.

The Design page has no "not found" state today. For an address with no epic it shows the title with
the exited session's chat, or a Start design session button. The epic detail read also answers for
an Initiative. So the page moves because the server says the address names an Initiative, never
because the detail is missing.

### Failures after the old session stopped

**The Design still exists** (its map file is still there): the promote ends. The copy is removed,
so nothing finishes it later. The Design page shows "Promote to Initiative failed:" and the error,
until the server restarts, the Design is deleted or a later promote of it succeeds. The person can
start a new design session as usual.

**The Design is deleted** and the Initiative cannot be created: the copy stays. Every web page shows
a notice that stays, also on pages opened later. It has the error, the Initiative's address, the
copy's location and a **Try again** button. The notice is never dismissed by time. A person can
close it on one page view; it returns after a reload or when the error changes. Each unfinished
promote has its own notice. While the promote is unfinished, the old Design page offers no control
that starts or resumes a session.

**Try again** removes what is left of the Design, creates the Initiative from the copy, starts the
session, and takes the page that pressed it to that session (or to the Initiative page with the
start error). The notice goes away everywhere. When it fails, the notice shows the new error. Two
presses at once run one attempt. Try again has its own server route, web write and CLI verb.

This is **not a new pause kind**: no ticket, queue or agent waits on it, and gx schedules around
nothing.

### Unfinished promote at server start

At start, the server finishes every unfinished promote it finds. It does this after the sessions are
restored and the start-up data migrations end, and before the first rescan drops workspace members
of epics that are gone. It stops any live design session of the map with the no-resume stop,
removes what is left of the Design, creates the Initiative and places it in its workspace. It starts
no session; the Initiative page offers Start session. A cut before the old session stopped is
handled the same way, because the person had already picked the promote.

Finishing is safe to repeat: when the Initiative was already created from this copy, the server only
removes the copy. When finishing fails, the lasting notice with Try again appears, and the next
start tries again.

One exception: when the map was given a Destination or tickets while the server was down, the
server deletes nothing. It removes the copy and shows "Promote to Initiative failed:" with that
reason on the Design page.

### Start session on the Initiative page

An Initiative is **unshaped** while none of its Milestones has a Design. The page follows that state,
not the history of a promote, so it also covers a closed session and an Initiative made with
`gx initiatives new`.

- Unshaped, with no running session tied to it: "Not shaped yet." and a **Start session** button.
- Unshaped, with such a session not exited: an **Open session** link instead of the button.
- Not unshaped: neither.

Start session starts the session described under "New `/gx-initiative` session", in the
Initiative's workspace (Default when it has none), and the web goes to it. The server refuses it
for an Initiative that is not unshaped, and answers with the running session when there is one, so
a double click starts one session. It has its own server route, web write and CLI verb.

A start error, from the button, a promote or Try again, shows above the button as "The session did
not start:" followed by the server's error. The server keeps it in memory until a start succeeds or
it restarts. The button stays after that. No stored field is added.

A session that the person starts by hand is not tied to the Initiative, so the page does not see it.

The page data gains the unshaped state, the running session and the start error. The page updates
when any of them changes, without a reload.

### `/gx-initiative` skill

Before its first question, the skill reads the Initiative's `## Initial prompt` and every image
listed under `Images:` there. What stands under "Agent's findings (suggestions, not decisions)" is a
candidate, never a decision. The step that creates a Milestone Design says that
`gx tickets epic add --initiative` brings the images along.

### Docs

- The gx-design skill's "Too big" rule, as above.
- The Initiatives and Milestones spec: stories 26 and 27 and the Out of Scope line about splitting a
  Design now say that a Design is promoted only when the person picks it on the card. The sizing
  nudge in New Design stays out of scope there.
- The glossary keeps its "Promote to Initiative" entry and gains **unshaped Initiative**.

### Codex and Claude

Both harnesses get the same card, command, sequence and new session. Only the skill command prefix
differs, through the existing per-harness helper.

## Testing Decisions

Tests check what a person or a caller can see: the ticket store, git branches and worktrees,
session records, server answers, CLI output and the rendered page. They do not check which function
did the work.

Seams, highest first:

- **Server routes against a test server with fake agents** (promote, Start session, Try again,
  server restart). Reason: the sequence crosses sessions, git, the store and workspaces, and the
  existing design delete and open tests already work at this seam. This is the main seam.
- **Test hooks** in the existing test-hook directory: one makes the create step fail, one halts the
  promote after the delete. Reason: a failure and a cut cannot be caused reliably from outside, and
  the draft hooks are prior art. The hooks are off unless the directory is set.
- **CLI command tests** for `gx designs promote`, the new verbs, `gx initiatives new` (headings) and
  `gx tickets epic add --initiative` (images). Reason: the last two write the store with no server.
- **Skill text tests** for the gx-design and gx-initiative rules. Reason: the existing guard asserts
  the old "Too big" phrases and must assert the new ones.
- **Web component tests** for the Initiative page states, the Design page move and the notice.
  Reason: rendering and component logic.
- **One browser journey** for promote, move and page states, extending an existing flow when it
  fits. A new flow raises the flow budget by one with a written reason. Reason: only a real server
  round trip shows the page moving.

Prior art: the design delete and open server tests, the draft test hooks, the Initiative page
component tests, the Initiative and design browser flows, and the scripted fake agent of the Start
Design chat.

## Verification

Card and skill text (stories 1 to 8, 31 to 31)

- Server checks run against a temporary fixture server, never the live one.
- Surfaces: the gx-design skill text, the glossary, the Initiatives and Milestones spec.
- Checks: the skill text tests pass and assert: the three answers with Promote to Initiative
  recommended; the card's reason, vertical Milestones and delete warning; no layered example;
  "your original prompt" and no "idea" in the Too big rule; asked before anything is written into
  the map; Narrow and Keep behaviour; no promote in a Design with `initiative:` or with a
  Destination or tickets.
- Checks: stories 26 and 27 and Out of Scope of the Initiatives and Milestones spec say the person
  must pick the promote; the glossary has "Promote to Initiative" and "unshaped Initiative".
- Server checks: `gx designs promote` on an uncharted map with `initiative:` is refused, and on a
  map with a Destination is refused; both exit non-zero and `gx tickets show` is unchanged.
- New scenarios: an uncharted map with `initiative:` and a live design session.

Promote (stories 9 to 15, 30 to 30, 32 to 32)

- Server checks run against a temporary fixture server, never the live one.
- Checks: the skill text tests assert that after a refused `gx designs promote` the gx-design skill
  shows the reason and asks again with only Narrow this Design and Keep it whole.
- Server-route check, with the saving of design numbers on: promote a Design whose live session ends
  during the promote. The Initiative's frontmatter has no `design_` field.
- Surfaces: CLI, ticket store, git, sessions, workspaces.
- New scenarios: a Claude and a Codex uncharted Design, each with a live design session, an original
  prompt that holds `## Goal` and `## Destination` lines, two images, a design worktree with a
  commit and an uncommitted file, and a non-default workspace.
- Run `gx designs promote demo:<slug>` with findings, for the Claude and for the Codex Design. Exit
  0; the output names `demo:<slug>` and the new session.
- `gx tickets show demo:<slug>` shows kind `initiative`, one `## Initial prompt` section holding the
  whole Design text with `###` headings, no `## Destination` section, then
  `### Agent's findings (suggestions, not decisions)` and the findings.
- Both images exist at the paths listed under `Images:`.
- `git branch --list <slug>-design` prints nothing and the design worktree is gone.
- `gx agents list --json` shows the old design session exited and not resumed, and one new live
  session in the trunk checkout, with the project's agent, tier `strongest` and no flow or ticket.
- `gx server snapshot --json` places that session as a chat in the Design's workspace, not under
  Default or Other.
- `gx agents chat <new session>` shows `/gx-initiative demo:<slug>` (`$gx-initiative` for Codex) as
  its first prompt.
- Refusal: create a branch `<slug>`, run the command: non-zero exit with the reason, the Design, its
  worktree and its live session unchanged. Empty findings are refused the same way.
- `gx initiatives new demo:<other>` with a text holding `## Goal`: `gx tickets show` has `### Goal`
  inside `## Initial prompt`.
- Server stopped: `gx designs promote` is refused and starts no server.

Web move and plain session (stories 16 to 17)

- Server checks run against a temporary fixture server, never the live one.
- Surfaces: Design page, Initiative page, CLI.
- Flows: the new or extended promote journey (scenario: an uncharted Design with a live design
  session): open the Design page, run `gx designs promote` from the CLI, the page goes to the new
  session with no reload; Back does not return to the Design page; opening the Design address leads
  to the Initiative page.
- Plain session: run `gx designs promote` for a Design with no server session: exit 0, the Initiative
  exists, the output names the new session; the gx-design skill text tests assert that the Agent
  reports the result and ends its run.
- New flows or scenarios: the promote journey.

Start failure and Initiative page (stories 18 to 18, 24 to 27)

- Server checks run against a temporary fixture server, never the live one.
- "The Start session verb" is the new CLI verb for the Start session web write.
- Surfaces: Initiative page, Design page, CLI.
- Flows: 210. Initiatives journey.
- Scenario `initiative-fresh`: the Initiative page shows "Not shaped yet." and Start session. The
  button opens a new session; the page then shows Open session and no button.
  `gx agents list --json` shows one session in the trunk checkout with tier `strongest`, and
  `gx server snapshot --json` places it in the Initiative's workspace. Running the Start session
  verb again answers with the same session. Stop it: the button returns.
- Add a Milestone with a Design: the page shows neither, and the Start session verb is refused.
- With the project's agent program missing, so that a start is refused: promote an uncharted Design while
  its page is open. The page goes to the Initiative page, which shows "The session did not start:"
  with the error above the button. Restart the server: the error is gone and the button stays.
- New flows or scenarios: Start session on `initiative-fresh` (extend flow 210), and the start
  failure.

Failures, retry and restart (stories 19 to 23)

- Server checks run against a temporary fixture server, never the live one.
- "The Try again verb" is the new CLI verb for the Try again web write.
- Surfaces: Design page, every web page (notice), CLI, ticket store.
- New scenarios: an uncharted Design with a live session and images, with the test-hook directory.
- Design stays: make the delete of the design worktree fail (for example, lock the worktree with
  `git worktree lock`), run `gx designs promote`: the Design still exists, its page shows "Promote
  to Initiative failed:" and the error, and a server restart promotes nothing.
- Arm the create-fail hook and promote: Epics, Agents and a page opened afterwards show the notice
  with the error, the address, the copy's location (the folder exists and holds the prompt and
  images) and Try again. The old Design page shows the notice and no control that starts or resumes
  a session. `gx tickets epic add demo:<slug> --kind map` and `gx initiatives new demo:<slug>` are
  refused. Try again with the hook armed updates the notice. Disarm it and press Try again: the Initiative exists, the page goes
  to the new session and the notice is gone on the other pages. The Try again verb does the same on
  a second run of this setup.
- Arm the halt hook and promote, then restart the server and disarm: the Initiative exists with
  prompt and images, in the Design's workspace (still after a later rescan), no new session runs,
  and its page offers Start session. Restart again: nothing changes.
- New flows or scenarios: the notice and Try again (web), the halt and restart (server check).

Images and shaping (stories 28 to 29)

- Surfaces: gx-initiative skill text, CLI, Design page.
- Checks: the skill text tests assert that `/gx-initiative` reads the original prompt and images
  before the first question and treats the Agent's findings as suggestions.
- On an Initiative with two images in `images/`, run
  `gx tickets epic add demo:<initiative>-<milestone> --kind map --initiative <initiative> --milestone <milestone>`
  with a body: the new map has both files in its own `images/`, its `## Initial prompt` lists them
  under `Images:`, `gx designs images list` shows both, and its Design page shows two thumbnails.
- New scenarios: an Initiative with images and one Milestone without a Design.

## Out of Scope

- A web button for Promote to Initiative.
- A size warning in the New Design form (Milestone 2 "Start paths" of the Initiatives work).
- Promoting a Design that belongs to a Milestone.
- Promoting a Design that has a Destination or tickets.
- A web button for the Gate.
- Thumbnails or the original prompt on the Initiative page.
- Any TUI change.
- An Initiative session type with progress steps. The new session stays a plain session, and the
  type is planned as a follow-up.
- A push notification or Needs-you card for a failed promote.
- Seeing, on the Initiative page, a `/gx-initiative` session that the person started by hand.

## Self-decided design questions

The two grilling rounds were used up, so these were decided here.

- **Can another epic take the name while a promote is unfinished?** No: creating commands refuse it.
  Reason: otherwise Try again could never succeed, with no way to fix it from the web.
- **Can the lasting notice be closed?** Only on one page view; it returns after a reload or a new
  error. Reason: it stays until fixed, but must not cover a phone screen for good. The skills install
  warning behaves much like this.
- **Does a restart finish a promote that failed while the Design still exists?** No: that promote
  ended and its copy is removed. Reason: the person may go on charting, and a later restart must not
  delete that work.
- **What if the map was charted while the server was down?** Delete nothing and report the failure
  on the Design page. Reason: a promote never discards decisions.
- **When is size judged?** Before anything is written into the map; no promote after that. Reason:
  only an uncharted Design can be promoted.
- **Are findings required?** Yes. Reason: the card always has them, and the Initiative should say why
  it exists.
- **Where does the old Design address lead?** To the Initiative page. Reason: today the Design page
  has no "not found" state and would not say that the Design became an Initiative.
- **What does the Design page offer while a promote is unfinished?** No start or resume control.
  Reason: the Design is gone, so these controls cannot work, and the notice has Try again.
- **Is a failed promote announced elsewhere (push, Needs you)?** No. Reason: the notice is on every
  page, and nothing is waiting on an agent.
- **What does Start session do for a shaped Initiative or a running one?** Refused, or answered with
  the running session. Reason: the button shows only when neither is true.

## Further Notes

- Implementer's choices: how the web learns where to move; how a session records its Initiative; how
  the Agent passes its findings to the command; route, verb, flag, wire
  type, refusal reason, metadata field and test hook names; which package holds the new code; and
  the wording not quoted here.
- No new pause kind, no ticket or epic schema change and no migration step.
- Promoting discards design commits and edits, such as glossary changes made while grilling the
  Destination. This follows from deleting the Design.

### Decided at the ticket breakdown

- While a promote is unfinished, resuming a design session of the map is refused, and so is switching
  its model.
- An unfinished promote also holds the name `<slug>-design`.
- A Milestone with a broken Design link counts as having a Design, so its Initiative is not unshaped.
- When the map was charted while the server was down, the server also stops none of its sessions.
- When `gx designs promote` fails after the Design is deleted, the Agent reports it and ends its run.
- An original prompt with text under its own `## Destination` heading already counts as charted, so
  that Design cannot be promoted.
- The browser checks add two flows, to keep each flow under its time limit.
