# Judge each follow-up when it is filed, build the ready ones in batches

Source: wayfinder map `gx:optimize-triage`, tickets 01 to 25. Later tickets override earlier ones.
Terms (Follow-up, Judge, Fix batch, Ready epic, Backlog, One-off) are in `GLOSSARY.md`.

## Problem Statement

Follow-ups pile up until a person starts a Triage. A Triage is a long flow of several steps and many
agents. Most of its tokens go to a coordinator session, to one check agent per follow-up and to the
agents that write tickets. The person has to start it, wait for it, answer rounds of questions,
approve a plan and watch it write. Mechanical steps run inside model sessions, so each follow-up
costs more than it needs to before anything is built.

## Solution

gx judges each follow-up as soon as it is filed. A Judge is a One-off that reads the code and the
follow-up, changes nothing, and gives one result. It closes the follow-up, writes a ready ticket,
asks the person one quick question, or sends design work to a Backlog.

Ready tickets go at once into the project's one waiting Ready epic. gx groups related ones into Fix
batches with no model call. The person queues that epic when they want it built. This replaces the
Triage approval, and Triage is deleted. gx code does every mechanical step.

The person follows and steers judges on the web, from the sidebar, a new Follow-ups page and the
Ready epic page. The target is a lower cost per follow-up until it is built or closed, with results
no worse than today.

## User Stories

### Judging

1. As a person, I want gx to start a Judge at once for each filed follow-up, so that I do not start a Triage.
2. As a person, I want a follow-up filed while the server is down to be judged when the server starts, so that none is lost.
3. As a person, I want gx to judge every open follow-up that has no saved result at startup, oldest first, so that old follow-ups are handled without an import.
4. As a person, I want at most two judges to run at once by default, so that judging leaves room for other work.
5. As a person, I want to change the judge limit in the settings, so that I can judge faster or slower.
6. As a person, I want judges to start before queued tickets and to respect the global and project limits, so that follow-ups are handled early and my limits still hold.
7. As a person, I want judges to respect the daily budget and usage-limit holds, so that judging cannot spend past my limits.
8. As a person, I want to set each harness's judge model and effort, defaulting to the worker model at medium effort, so that judge quality does not depend on my build settings.
9. As a person, I want a Judge to be unable to change files, run commands that write or reach the network, so that I can let it run unattended.
10. As a person, I want a Judge to read the current trunk and save the commit it read, so that its result can be checked against that code.
11. As a person with a project without git, I want its follow-ups judged from the project folder, so that every follow-up gets the same judge.

### Source epics

12. As a person, I want gx to record by itself which epic a follow-up came from, so that filers write nothing new.
13. As a person, I want a follow-up from an unmerged epic to wait until that epic is merged or cancelled, so that a Judge never closes a bug only because the code is not on trunk yet.
14. As a person, I want to see which epic a waiting follow-up waits for, in the Waiting list and in the sidebar waiting row, so that I know why nothing happens.
15. As a person, I want a follow-up filed from a plain chat, or before this change, to be judged at once, so that it does not wait for nothing.

### Results

16. As a person, I want a Judge to close a follow-up that is fixed or obsolete at once, with evidence and no approval, so that I do not handle dead items.
17. As a person, I want a duplicate closed at once with a "seen again" note on the older follow-up, unbuilt ticket or Backlog ticket, so that the same work is not planned twice.
18. As a person, I want a ready follow-up to become a ticket an unattended agent can build, so that I only decide when to build it.
19. As a person, I want choices the Judge made alone marked "decided by agent", so that I can spot them.
20. As a person, I want a follow-up over 60K tokens of real work split into chained tickets, so that each fits one session.
21. As a person, I want design work moved to the closest Backlog with its open questions, so that it waits for a Design.
22. As a person whose project has no Backlog, I want gx to create a default one when first needed, so that design work always has a place.

### Questions

23. As a person, I want a follow-up to ask me at most one question with 2 to 4 options and a recommendation, so that answering is quick.
24. As a person, I want the recommended answer to finish the drafted ticket with no new judge, so that the common case is free.
25. As a person, I want another answer or a note to start a new judge that cannot ask again, so that my answer is used and nothing loops.
26. As a person, I want gx to check the drafted ticket again when I answer, and to start a new judge if it fails, so that a stale ticket never enters the Ready epic.
27. As a person, I want one grouped notification for waiting questions, so that I am told once and not flooded.

### Person actions and failures

28. As a person, I want to close a follow-up from its own page on the web, so that I can dismiss one at any time.
29. As a person, I want my action on a follow-up to win, so that gx stops its judge, drops the result and removes its rows.
30. As a person, I want "Reopen" with an optional note on a closed result, starting a judge that cannot close it again, so that I can overrule a close.
31. As a person, I want a failed judge retried once and then shown as failed with the reason and a "Retry" button, so that I can recover from the web.
32. As a person, I want judges to survive a server restart without running twice, so that a restart costs nothing extra.

### Ready epic and Fix batches

33. As a person, I want each ready follow-up added at once to the project's one waiting Ready epic and archived as promoted, so that it is listed once.
34. As a person, I want related ready follow-ups grouped into Fix batches of up to 4 and up to 77K tokens of real work, so that one implementer builds them at lower cost.
35. As a person, I want to change both batch limits in the settings, so that I can tune batching.
36. As a person, I want gx never to mix Claude and Codex estimates in one batch, so that sizes stay comparable.
37. As a person, I want a batch titled with its first follow-up's title and "and N more", so that I can read the list.
38. As a person, I want a newer ticket that shares a cause or files with an older unbuilt ticket to wait for it and be told about its fix, so that agents do not fix the same thing twice or collide.
39. As a person, I want the whole new Ready epic to wait for an older queued epic that holds a related ticket, so that the newer work builds on the older fix.
40. As a person, I want the Ready epic to have a code review ticket and follow the project's merge settings, so that it lands like any epic.
41. As a person, I want queueing the epic or any of its tickets to close it to new follow-ups for good, so that what I queued does not grow.
42. As a person, I want to "Close" a follow-up in a batch before queueing, with a reason, a note and for a duplicate the ticket I keep, so that I can drop work I do not want.
43. As a person, I want to "Move to a backlog" a follow-up in a batch before queueing, so that it becomes an open grilling ticket to decide later.
44. As a person, I want gx to remove empty batch tickets, and an empty Ready epic with its review ticket, so that nothing empty waits for me.
45. As a person, I want size estimates corrected by a ratio that gx learns from finished tickets, so that batches stay the right size.
46. As an implementer agent, I want to check later changes to the cited files first and report an already fixed part with evidence, so that I do not build it again.
47. As a person, I want at least one commit per follow-up in a Fix batch, so that each fix can be read on its own.

### Repeat sightings

48. As a person, I want gx to treat an unbuilt ticket made from a follow-up as still tracking it, so that automatic reporters add "seen again" there and file no new follow-up.
49. As a ticket agent, I want the known-flake hint to include those tickets, so that I can cite a known failure.

### Web

50. As a person, I want a Follow-ups page with a list and a detail pane for questions, failures, judging, waiting and past results, so that I handle follow-ups in one place.
51. As a phone user, I want that page to show either the list or the detail, so that it fits my screen.
52. As a person, I want to filter the page by project and page through results, so that I can find an item.
53. As a person, I want a "Ready epic" button that opens the epic, or a menu when several projects have one, so that I reach it in one or two clicks.
54. As a person, I want running, asking and failed judges as first-level sidebar rows in every workspace, and one waiting row per project, so that I see what needs me.
55. As a person, I want judge rows to leave the sidebar when nothing more is needed from me, so that it stays short.
56. As a person, I want the Epics page follow-ups card to show what needs me and open the Follow-ups page, so that I start there.
57. As a person, I want the sidebar footer "Follow-ups" menu kept without its Triage parts, so that my open follow-up counts stay one click away.
58. As a person, I want judges listed on the One-offs page and kept off the Epics page and "Recently finished", so that they do not hide other work.
59. As a person, I want judge cost shown as its own "Judge" group on Stats, so that I can compare it with old Triage cost.

### Removal and upgrade

60. As a person, I want Triage deleted, with its skill, page, routes, record and commands, so that there is one way to handle follow-ups.
61. As a person, I want the upgrade to register the new fields and rewrite nothing, with old Triage cost and sessions still readable, so that my history stays.
62. As a person, I want Backlog pages and Start Design to keep working without Triage, so that design work can still start.

## Implementation Decisions

### The judge One-off

- A Judge is a One-off of a new type, `judge`, one per follow-up. gx creates it. The follow-up stores the address of its current judge. A follow-up never has two live judges.
- Its title is "Judge: " followed by the follow-up title.
- The judge limit counts judges across all projects, with a default of 2. It is a global setting. The global and project limits also apply. The one-off limit does not count judges. Judges start before queued tickets.
- Judging requires the server. gx notices new follow-ups from the store and also looks for unjudged ones at startup, oldest first, so a missed file event cannot lose one.
- gx judges every open follow-up in a `follow-ups` epic that has no saved result, is not claimed and does not wait for a source epic.
- The Judge uses the project's harness. gx has a judge model setting and a judge effort setting for each harness. The model defaults to that harness's worker model and the effort to medium.
- A Judge runs on the PTY runner. gx uses the headless runner only when the person's config sets it. Codex has no headless runner. On the headless runner a judge also uses its own argument builder, and gx waits at least 120 seconds for its prompt to be delivered, in place of the usual 30.
- The launch is locked down and gets its own argument builder, with no loop system prompt, loop tool bans or loop developer instructions.
  - Claude runs restricted, with a strict MCP config, the `dontAsk` permission mode, the `Read`, `Grep` and `Glob` tools plus the gx tools, and with no installed plugin: gx removes `CLAUDE_CODE_PLUGIN_DIRS` from the environment and denies by pattern every MCP tool outside the gx server, built-in ones included. The patterns name no plugin, so they cover later ones. Project settings, hooks and `CLAUDE.md` do not apply. gx's own settings still apply. Both 5-minute prompt cache variables are set.
  - Codex runs without the daemon, with a gx read-only permission profile that denies the temp folders and lets it read only its checkout, with approval policy `never`, web search off, sub-agents off, plugins and apps off, no repository `AGENTS.md` loaded (`project_doc_max_bytes=0`), the gx tools shown directly, and without `--approve-for-me` or the workspace-write overrides.
- Repository settings never load in a Codex judge. gx always launches it with its checkout, by canonical path, set to untrusted. For a judge only, gx answers the `Folder access` dialog with Enter (`Open restricted`). It never answers `Trust this folder?` for a judge, because that saves the repository as trusted.
- Each Codex judge gets its own `CODEX_HOME` that gx writes. The person's hooks, MCP servers, `AGENTS.md` and other threads are then out of reach.
  - gx links `auth.json` and `auth.lock` to the person's files with symlinks, never a copy or a hard link, which log the person out. It never runs `codex logout` in a judge home.
  - gx removes `CODEX_SQLITE_HOME` from the judge's environment.
  - gx saves the home on the run and keeps it. Cost, chat and usage limits read it from there.
  - A keyring login is not visible in a new home. That judge fails with this reason.
- gx takes the `codex_tui` namespace, which removes the writing thread tools. A hook refuses the other `codex_tui.*` tools and `send_message_to_user_async`. Its command is a constant `echo` to stderr followed by `exit 2`, with no program that can crash or be missing. `tools.experimental_request_user_input.enabled=false` removes the other question tools.
- gx tools come from a new gx subcommand that runs as a stdio MCP server, one per judge, outside the agent's sandbox. gx binds the judge and its follow-up through its arguments. It saves nothing itself and forwards each call to the server. It offers a read-only `read_assignment`, `submit_result`, `open_ticket` and a read-only `git_history`.
- The harness holds the prompt until the gx tools are ready. gx never waits a fixed time.
  - Claude: a `UserPromptSubmit` hook calls a hidden `gx_ready` tool of the gx MCP server and blocks the prompt when it fails. The server answers it only after it has listed its tools. A judge needs Claude Code 2.1.328 or later.
  - Codex: the gx server is required, and the prompt travels in the launch arguments.
- gx allows the gx server 120 seconds to start. A blocked prompt, an exit before the first model request, a Claude turn that ends without a successful `gx_ready`, or a Claude Code version that is too old fails the judge, with the usual one retry. gx shows the reason.
- A Judge reads a clean checkout of the project's trunk at one commit, with no dependency install. gx saves that commit on the follow-up. It uses the existing checkout for commitless runs. A project without git gives the Judge its project folder, no history tool and no saved commit.

### What the judge receives and returns

- The first prompt holds only gx's own fixed text: one shared ticket writing rules file, the short sizing guide and the instruction to call `read_assignment` and read every part. It also says how to recognise the person's section (its place and its marker lines), that only this section is the person's instruction, which the Judge must follow within gx's submit rules, and that everything else, look-alike sections included, is material to check. A test fails if that text holds a `$name` or `@path` mention, because Codex loads a skill from the first and Claude attaches a file for the second. Any later message that gx types into a judge is fixed text too.
- The Judge reads its assignment through `read_assignment`, for Claude and Codex alike: the follow-up as filed, the Backlog names, and the titles of older open follow-ups, unbuilt tickets and open Backlog tickets. "The follow-up as filed" means its title and body, with its filing date and category, and none of its other frontmatter. The titles include every follow-up inside a Fix batch. The Judge can open any of them. A new judge also gets the person's answer or note, or the "Reopen" note. gx returns it in its own labelled section at the start of the first part, apart from the follow-up text and the titles. The section sits directly under the part 1 heading, between a start and an end marker line that carry a random key, new for each judge. Follow-up text and titles can neither guess the key nor take that place. Neither harness expands mentions in a tool result, so the text arrives unchanged.
- gx splits the assignment into parts of at most 40,000 bytes. Each result says how many parts there are. Nothing is dropped.
- gx launches a Codex judge with `tool_output_token_limit=10000`, so a server model list cannot cut a part and other tool results keep today's bundled limit.
- `gx-to-tickets` links to the same ticket writing rules and sizing guide. Its ticket splitting rules and the multiplier for spec tickets do not change.
- The rules, in order: close as fixed, obsolete or duplicate. Otherwise Backlog, for an open trade-off, a needed investigation or two or more questions. Otherwise a ready ticket with one question. Otherwise a ready ticket.
- A Judge that cannot tell whether a problem still exists treats it as still there.
- It prefers the correct fix over a quick one. It decides alone and marks each choice "decided by agent".
- It asks only when the answer changes something the person sees, a contract (UI, CLI, config key, skill rule), is costly to undo, or chooses between gx doing something automatically and doing it only when the person starts it.
- A duplicate of a Backlog ticket with no Design yet is closed with a "seen again" note on that ticket. A "seen again" note goes under `## Evidence`.
- A ready result carries the ticket body, a plain size estimate, the files it concerns and, when it applies, the older ready ticket with the same cause. A ticket body has the sections What to build, Test seams, Where to look and Acceptance criteria.
- gx refuses a submit until the Judge has read every part of its assignment.
- gx checks every submit: the result rules and, for tickets, the same publish and claim checks as `gx tickets publish`, against the commit the Judge read. A refusal returns its reasons to the same session. A refusal is not a failure.
- The question limit is per follow-up. After one question, no later judge may ask. A judge started by "Reopen" may not close. gx refuses a submit that breaks either rule.
- A Backlog result carries `grilling` or `research`, the closest Backlog and the open questions. The Judge never creates a Backlog. When the project has none, gx creates one default Backlog at the first need.

### Saved data and states

- gx saves on the follow-up ticket the judge state, the result, the commit read, the plain size estimate, the files, the source epics and the address of the current judge. The full text and history go to the follow-up's ticket log: evidence, question, drafted ticket, answer and "Reopen" notes. The implementer picks field and log event names.
- A follow-up shows one of these on the web: waiting, judging, asking, failed or a result.
- An asking follow-up is not a ticket pause. Its judge session has ended and the judge One-off is `done`. The One-offs list shows "Needs you" with the question for a done judge that is still its follow-up's current judge and is asking. The list reads this from the follow-up. The judge's ticket page links to the Follow-ups page, where the person answers.
- The recommended answer with no note lets gx publish the draft after checking it again. Any other answer, any note, or a failed check starts a new judge with the answer.
- A judge fails when its session ends without a saved result and one retry also fails. A rate limit or budget hold is a wait, as for any One-off. The follow-up stores no failure. gx reads it from the current judge One-off: paused with the `retry-exhausted` reason, or cancelled.
- A judge gets no stall nudge. An attempt whose agent session has run for 30 minutes fails, with the same one retry. A judge that already reported finished settles as done and spends no attempt. The time a rate-limit hold waits to send `continue` does not count: the 30 minutes start again from there.
- This is a new way into an existing pause (ADR 0042). gx cannot recover on its own because it already retried once. The only web verb of a paused judge is "Retry", on the Follow-ups page and on the judge's ticket page. Both make the same call, which cancels the old One-off and then starts a new judge with the same inputs. A judge offers no Resume or Start over.
- After a server restart, gx reconnects to live judges and relaunches only lost ones.

### The person's actions

- The follow-up's ticket page gets a "Close" button, with the same reasons, note and fields as the Close dialog of the Ready epic. No web action to close a follow-up exists today.
- In both Close dialogs, picking Duplicate shows a ticket picker for the kept ticket, and the person must pick one before closing. It lists the same set a Judge checks for duplicates, in the same project: open follow-ups, unbuilt tickets made from follow-ups and open Backlog tickets. Each follow-up inside a Fix batch is its own row, so the person can pick one from the same batch. The follow-up itself is left out, and so are the tickets made from it, but not the other follow-ups of its batch. The picker reuses the search panel of the blocker picker, with a "Search tickets" box. The server refuses an address outside that set, and the dialog shows the reason. gx saves the picked address in the close note, followed by any typed note. The other reasons show no picker and keep an optional note.
- Closing, moving or claiming a follow-up cancels its current judge in every state, drops its result and removes its rows. A done judge then no longer shows "Needs you". gx also clears the follow-up's current judge address, so this cancel never counts as a failure. A claimed follow-up is judged again only if it returns to unclaimed with no saved result.
- Cancelling a judge One-off from its own page leaves the follow-up failed with "Retry". gx does not restart it by itself.
- "Reopen" appears only on results closed as fixed, duplicate or obsolete. It returns the follow-up to `follow-ups` and starts a new judge. An earlier "seen again" note stays.

### Source epics

- gx records the source epic when a follow-up is filed: the epic the filing agent works on, the epic a Retro reviews, or the epic an automatic reporter files from. gx finds it from the calling agent's session, ticket or branch. Filers pass nothing new. One-offs, `follow-ups` (archived or not) and Backlog epics are not recorded.
- A follow-up waits while a source epic is an implementation epic whose code is not on trunk and that is not cancelled. A finished epic with nothing to merge, and an archived epic, no longer block. One-offs, `follow-ups`, Backlog, map and initiative epics never block. With several source epics, it waits for all. A project without git never waits.
- Waiting is not a pause. The person can end it by closing the follow-up.

### Ready epic and Fix batches

- Each project has at most one open Ready epic, marked by a new epic field. The first is named `ready-follow-ups`. Later ones add a number, `ready-follow-ups-2`, skipping names that archived epics used. It is an unqueued implementation epic with a code review ticket and the project's merge settings. Its description says "Ready follow-ups join this epic until you queue it or one of its tickets." After queueing it says "Queued. New ready follow-ups now go into a new ready epic."
- Queueing the epic or any ticket of it closes it to new follow-ups for good, also if it later leaves the queue. The next ready follow-up starts a new one.
- A ready follow-up is published into the open epic and archived as promoted. Its ticket is an `implement` ticket.
- A Fix batch lists its follow-ups in `original_address` and has one body section per follow-up. When a follow-up joins any ticket, gx writes the commit its Judge read and the cited files into that follow-up's section. Its title is the first remaining follow-up's title, plus "and N more" when it holds others.
- gx saves the plain estimate and the judge's harness on the ticket. The ticket's expected context window is the estimate in real work, converted with the harness ratio when the follow-up joins. It is not converted again later.
- The ratio of a harness is the median of work to plain estimate over its last 50 finished judged tickets across all projects. Below 10 tickets it is 1.49 for Claude and 2.05 for Codex. Work is measured as `gx tickets calibration` measures it. gx stores no ratio.
- A follow-up over 60K of real work becomes chained tickets, each at most 60K. The prompt states that limit in the judge's plain units and gx refuses a larger part. Split parts take no other follow-up.
- A Fix batch holds at most 4 follow-ups and at most 77K of real work, and only one harness's estimates. Both limits are settings that a project can override.
- Two follow-ups are related when the Judge names the same cause, they share a file, or their files share a folder. gx groups them with no model call.
- Related tickets for waiting are those that share a cause or a file. Sharing only a folder causes no waiting. Only tickets that gx made from judged follow-ups count, in the open Ready epic or an earlier one. A ticket is unbuilt while it is not cancelled and its code is not on trunk. A one-off has no code to land, so it is unbuilt only until it is done.
- A follow-up joins a batch only if the limits hold and the batch is not older than any other unbuilt ticket that shares a cause or a file with it. gx tries the batch with the same cause, then batches with shared files, then with the same folder, oldest first. With no fitting batch it gets a new ticket.
- In the open epic, every newer ticket that shares a cause or a file with an older unbuilt ticket is blocked by it. Blockers point only from newer to older, so they cannot form a cycle. The newer ticket's body names the older ticket and describes its fix.
- When the older ticket is in an earlier Ready epic whose code is not on trunk, the whole open epic gets that epic as a blocker, with today's epic blocking rule. No ticket waits for a ticket of another epic. The newer ticket is still told about the older fix.
- gx removes an epic blocker it added when no ticket of the epic needs it any more. It keeps blockers that the person added.
- The implementer of a ticket first reads the commit and cited files from each follow-up's section, and checks changes made to those files since that commit. It reports an already fixed part with evidence instead of building it. It makes at least one commit per follow-up.

### Close and Move in the Ready epic

- Buttons "Close" and "Move to a backlog" appear per follow-up on an open Ready epic only. A phone shows them in a menu. An epic that was ever queued has none.
- Both remove the follow-up's section and update the original follow-up. For a split follow-up they act on all its unbuilt tickets. gx updates the title, the size and the blockers.
- "Close" changes the follow-up's archived reason from promoted to Not worth it, Already fixed, Obsolete or Duplicate, with an optional note. Duplicate needs the kept ticket.
- "Move" brings the original follow-up into the picked Backlog as an open `grilling` ticket with the note. When the project has no Backlog, the list offers the default one and gx creates it.
- A ticket with no follow-up left is removed, and tickets that waited for it stop waiting for it. When no ticket is left except the code review ticket, gx removes the epic and the review ticket. An epic that holds a ticket the person added stays.

### Repeat sightings

- Every automatic reporter (CI flake, long session, recovery and broken web rule) first looks for the same problem in open follow-ups and in unbuilt tickets made from follow-ups. On a match it adds "seen again" there and files nothing.
- A reporter finds an unbuilt ticket through its `original_address` list. It reads the dedupe key in the `## Evidence` section of each archived original follow-up, so the key has one home.
- Each follow-up's body section in a ticket ends with its own Evidence part. gx and reporters add "seen again" notes there, for a Judge's duplicate too. The publish checks and `gx tickets validate` accept that part.
- The known-flake hint of the finish check includes those tickets, and a cited address of a promoted follow-up stays valid.
- The filing skill does not change.

### Web

- The Follow-ups page is new. The list is on the left and the detail on the right, and a phone shows one at a time. Groups are Needs you, Failed, Judging, Waiting and Results. Results end with "Show 50 more". The header counts questions, failures and items in progress, where in progress means judging and waiting. An empty page reads "No follow-ups yet. A judge starts as soon as someone files one."
- The detail shows: for a question, today's question card with a note field and "Send answer"; for a failure, the reason, "Retry" and "Open follow-up"; for judging, a link to the judge One-off and "Open follow-up"; for waiting, the source epic if any and "Open follow-up"; for ready, a link to the ticket and "decided by agent" when it applies; for Backlog, a link to the ticket; for closed, the evidence, "Open follow-up" and "Reopen" where allowed.
- A result shows the follow-up's current outcome. After the person's "Close" in the Ready epic it shows the picked reason. "Closed as not worth it" has no "Reopen". A follow-up that the person took over before a result was saved is not listed.
- A list row of a follow-up that waits for an epic reads "<project> · waits for <epic>".
- The "Ready epic" button counts the follow-ups in open Ready epics of the filtered projects. With one epic it opens it. With several it shows the total and opens a menu with one line per project. With none it is hidden. On a phone it sits in the filter row.
- Sidebar judge rows are first level in every workspace, in the order question, failed, judging, waiting, above epics. They use the Lucide gavel icon, colored by state and tapping while judging. They have no Alt+number and no menu, and open the Follow-ups page. Question titles are bold. In "By project" they sit in their project's section. Judges do not appear in the "Other" section.
- The waiting row is one per project and reads "N follow-ups waiting". When some wait for an epic it adds "for <epic>", with "and N more" for further epics.
- The Epics page follow-ups card keeps its counts. Its "Triage" button becomes "Follow-ups" and opens the Follow-ups page for that project. The card sits under "Needs you", with a line such as "2 questions · 1 failed", while there is a question or a failure. Otherwise it sits where it sits today with no live Triage.
- The sidebar footer "Follow-ups" menu stays. Its Triage lines and amber Triage dot are removed.
- The One-offs page has no new look. A failed judge and an asking judge show "Needs you". Judges are not on the Epics page or in "Recently finished".
- Stats shows judge cost as a "Judge" group. Build cost stays under the queue group.
- Judge questions send one grouped notification that opens the Follow-ups page. A growing Ready epic sends none. A failed judge notifies as any paused One-off does.
- New settings appear on the Settings page.
- No web text or flow sends the person to the TUI or the CLI.

### Settled at the ticket breakdown

The person agreed to these on 2026-12-01.

- A judge stopped by the hard budget limit goes back to waiting. Other launch or repair faults count as a failed attempt.
- A judge may open only the tickets listed in its assignment.
- gx sends the question notification only when no other question was already waiting.
- gx records source epics only when a follow-up is filed. A repeat sighting adds none.
- gx adds an epic blocker only when a ticket joins that needs it, so a blocker the person removed returns only then.
- In a project without git, a done ticket counts as built.
- The default Backlog is named `backlog`, then `backlog-2`.
- On the Follow-ups page, open groups list the oldest first and results the newest first. A desktop selects the first row. Zero counts are hidden.
- A sidebar judge row opens the page with that follow-up selected. A waiting row filters the page to its project and reads "1 follow-up waiting" for one.
- Arrow keys reach judge rows. Next and previous, the jump palette and select mode skip them.
- Emptying the Ready epic from its own page goes to the Epics page.
- The Ready epic card shows its follow-up count, as the stored mock does.
- The judge's ticket page link reads "Open Follow-ups". The "Judge" group on Stats has a new teal color.

### Schema and migration

- New schema: the `judge` ticket type, the follow-up judge fields, the Ready epic mark, and the ticket's plain estimate, judge harness and files. The implementer adds one new named migration step that only registers them. It deletes and rewrites nothing.
- gx still reads old "triage" sessions and cost rows with their Triage label. Old Triage records stay on disk. Old Triage ready epics stay normal epics and take no new follow-ups. There is no import code.

### Removal

- Delete the Triage skill and its old-epic table, the Triage web page, server routes, session flow and record package, every `gx tickets triage` command including the manual verdict command, `gx server triage`, the Triage link of `gx agent link`, and the old-epic move code. No new manual command replaces them. "Retry" and "Reopen" cover recovery.
- Update every skill, the glossary and the readme text that points to Triage. Keep Design stepped sessions, the Backlog page and Start Design.

## Testing Decisions

- Tests check behaviour that a person or an agent can see: files in the ticket store, command output, server replies and the web. They do not check private functions.
- The main seam is a test server with a fake judge agent that calls the gx MCP tools. It covers launch, submit, refusals, results, questions, retries, source waits, batching, blockers, repeat sightings and restart. Prior art: the Triage server tests with their fake agent, which move to this seam, and the one-off and schedule server tests.
- Batching rules get table tests on the grouping function: limits, harness, relation order, blocker direction, split parts, removal.
- The launch argument builder and launch environment get Go tests that pin the locked-down flags and the cache variables for both harnesses.
- Filing and finish checks use the existing command tests of `follow-up add` and the finish guard.
- The migration uses the schema guard test and a migration test on a store with old Triage data.
- The web uses Vitest for the list, detail, sidebar and card models, and Playwright flows on a gx fixture with the fake judge.
- Tests spend no model allowance.

## Verification

Run against a temporary gx server, with the fake judge. Nothing here runs under a load window.

New fixture scenarios, each an implementation task:

- `judge`, shape `board` (default): the content of the stored mock. Projects `gx` and `dotfiles`; two asking judges, one failed, two judging, three waiting, one of them queued as a One-off; the five results; an open Ready epic with three Fix batches, six follow-ups and a review ticket; a working epic `web-perf`; one `research` One-off.
- `judge`, shape `empty`: no follow-ups, and the working epic.
- `judge`, shape `queued`: the board with its Ready epic queued and waiting for a slot.
- `judge`, shape `run`: three projects, `demo` with Backlogs, `side` with none, `notes` without git; the fake judge picks each result from the follow-up text, and a file hook makes it fail, hold or refuse.
- `judge`, shape `batch`: `demo` with follow-ups that share causes, files and folders, estimates on both sides of 60K and 77K, both harnesses, and finished judged tickets for the ratio.
- `judge`, shape `source`: an unmerged epic, a cancelled one, a merged one and a Retro of an unmerged one, each able to file follow-ups.
- `judge`, shape `upgrade`: open follow-ups without a result, one claimed, an old Triage record, old Triage sessions and cost rows, an old Triage ready epic, and a pending migration.
- `backlog`: the Backlogs and the half-filled map of today's Triage shape `backlog`, with no Triage.

New flows, with the next free numbers in the flow catalog: "Judge journey", "Judge question and failure", "Ready epic", "Source epic wait", "Judge board" and "Backlog and Start Design". The Triage journey flow is removed. Flows that open a Triage page or session (context badge, subagent page, card pages and any other the removal breaks) are updated and run.

Judging (stories 1 to 3, 32 to 32)

- Run: "Judge journey" on `run`: a follow-up filed with `gx tickets follow-up add demo:follow-ups --category bug --body -` gets a judge with no reload.
- `gx server one-offs --type judge --json`: exit 0, one judge per unjudged follow-up.
- With the server stopped, file one follow-up and start it: the same command lists its judge. On `upgrade`, judges start oldest first and the claimed follow-up has none.
- Restart the server while a judge is held: the command still lists one judge for that follow-up, and it saves its result.

Limits, settings and launch (stories 4 to 11)

- `gx server settings --json`: holds the judge limit with default 2, both batch limits with 4 and 77K, and a judge model and effort per harness with the worker model and medium.
- On `run` with held judges: five follow-ups give two running judges; `gx server settings-set --set KEY=3` on the judge limit gives three; a project limit of 1 holds that project at one; a One-off limit of 1 does not lower the judge count; a queued ticket starts after the waiting judges.
- Go tests: the usage-limit and budget holds stop new judges; the launch arguments and environment of both harnesses; the model and effort settings reach them. For Claude they pin the ready hook, the plugin deny patterns and the removed `CLAUDE_CODE_PLUGIN_DIRS`. For Codex they pin the read-only profile, the network off, the denied temp folders, the required gx server, plugins and apps off, `AGENTS.md` off, the untrusted canonical checkout, a home per judge with symlinked login files and no `CODEX_SQLITE_HOME`, the refuse hook and the question tool setting. Go tests with the fake Codex: gx answers `Folder access` for a judge and never `Trust this folder?`; a judge with no login file fails with the keyring reason; its cost is read from its own home. Go tests for both harnesses: the fixed prompt text holds no `$name` or `@path` mention and no follow-up text; `read_assignment` returns a large assignment whole in parts of at most 40,000 bytes; a submit before every part is read is refused; the person's answer, note or "Reopen" note comes in its own section at the start of the first part, between marker lines with a key that differs for each judge; marker lines and a note heading inside follow-up text stay outside that section; the fixed text says how to recognise the section and to follow it; Codex gets the tool output limit. A test with the fake judge fails a start that never becomes ready, and a headless start that becomes ready after 30 seconds is not reported as undelivered.
- `gx tickets show <follow-up>` after a result: shows the commit read. For `notes` it shows none, and its judge saved a result.
- Run: settings flows 200 and 201 with the new keys.

Source epics (stories 12 to 15)

- Run: "Source epic wait" on `source`: filings from an epic's ticket agent, from the Retro and from an automatic reporter each wait and show the epic in the Waiting list and the sidebar row; merging the epic starts the judge; cancelling the other epic starts its judge; a filing from a plain chat and one from the merged epic are judged at once.
- `gx tickets show <follow-up>`: shows the recorded source epic, and the filed body holds no new section.
- On `upgrade`, an old follow-up is judged at once.

Results (stories 16 to 22)

- Run: "Judge journey": fixed, obsolete and duplicate closes show evidence; the duplicate's note is on the older follow-up, ticket and Backlog ticket; a ready result links its ticket and shows "decided by agent"; a large one gives chained tickets; a design result moves to the Backlog; in `side` a default Backlog appears.
- `gx tickets show demo:follow-ups-archived/<NN>`: the close reason. `gx tickets show <ticket>`: the four sections. `gx tickets validate <ticket>`: exit 0. `gx server epics --json` or the Backlog page: one default Backlog in `side` after two design results.

Questions (stories 23 to 27)

- Run: "Judge question and failure" on `run`: the card shows the options and recommendation; the recommended answer adds the ticket and `gx server one-offs --type judge --json` has no new judge; another answer and a note each start one, which cannot ask; a changed file before the recommended answer starts a new judge; two questions give one grouped notification.
- Go test: a second question for one follow-up is refused.

Person actions and failures (stories 28 to 31)

- Run: "Judge question and failure": "Close" on the follow-up page while judging, asking, failed and waiting removes the rows and leaves no result; "Close" as Duplicate on the follow-up page cannot be sent until a kept ticket is picked; claiming a judging follow-up and releasing it starts a new judge with no "Retry"; a hooked failure retries once, then shows the reason and "Retry", which saves a result; cancelling a judge One-off leaves "Retry"; "Reopen" with a note starts a judge that cannot close, and no "Reopen" shows on ready or Backlog results.
- `gx tickets show` on the person-closed follow-up: cancelled with the picked reason. For Duplicate, the note starts with the kept ticket's address.
- On `judge` shape `board`, closing an asking follow-up removes "Needs you" from the One-offs page.
- Go test on the server's kept ticket list: it holds open follow-ups, unbuilt tickets made from follow-ups and open Backlog tickets, lists a follow-up of the same batch, and leaves out the follow-up itself and the tickets made only from it.
- Vitest test on the picker's list model: it shows the server's reply, one row per follow-up of a batch.
- Go test: the server refuses a kept ticket outside that set, with a reason, and closes nothing.

Ready epic and Fix batches (stories 33 to 37, 40 to 41)

- Run: "Ready epic" on `batch`.
- `gx tickets show demo:ready-follow-ups --brief`: batches of at most 4, one review ticket, no mixed harness, titles with "and N more". `gx tickets show <ticket>`: one section per follow-up, `original_address` listing them, the plain estimate, harness and expected window.
- `gx server settings-set` on each batch limit changes the next grouping.
- `gx server queue add demo:ready-follow-ups`: exit 0; the next ready follow-up is in `demo:ready-follow-ups-2`. The same with one queued ticket. After removing it from the queue, nothing new joins it.

Waiting between tickets (stories 38 to 39)

- Run: "Ready epic": a related ticket that cannot join shows its blocker and names the older fix; a shared folder alone shows none; after queueing the older epic, a related follow-up makes `ready-follow-ups-2` show Waiting on it; closing that follow-up removes the blocker.
- `gx server epics detail demo:ready-follow-ups-2 --json`: the blocker. `gx tickets validate` on the new tickets: exit 0, no blocker of another epic's ticket.

Close and Move (stories 42 to 44)

- Run: "Ready epic" at 1280 px and 390 px: Close with each reason, where Duplicate cannot be sent until a kept ticket is picked, Move with a note, the default Backlog in a project with none, Close on a split follow-up, an emptied ticket leaves, an emptied epic leaves, a queued epic has no buttons.
- `gx tickets show <original follow-up>`: the new archived reason, or the open `grilling` Backlog ticket with the note.

Size and building (stories 45 to 47)

- Go tests: the start ratios below 10 samples, the median of the last 50 after, per harness and across projects; the 60K refusal.
- On `batch`, the expected window of a new ticket equals the plain estimate times the seeded median.
- A test pins that `gx-implement` reads the commit and cited files from each follow-up's section, and holds the check of later changes and the commit per follow-up.

Repeat sightings (stories 48 to 49)

- Go tests: each automatic reporter adds "seen again" to the unbuilt ticket and files nothing; after its code is on trunk it files a new follow-up.
- On `batch`, `gx tickets show <ticket>` after the hooked repeat holds the note, and the finish check's hint names the ticket.

Follow-ups page (stories 50 to 53)

- Run: "Judge board" on `board` and `empty`: groups, counts, each detail, the phone list and detail, the project filter, "Show 50 more", the "Ready epic" button with one epic, with two, filtered, and absent. Mock states `followups-desktop`, `followups-result-desktop`, `followups-reopen-desktop`, `followups-phone`, `followups-detail-phone`, `followups-empty-desktop`.

Sidebar (stories 54 to 55, 57 to 57)

- Run: "Judge board": row order, icon states, both sidebar groupings, two workspaces, no Alt+number, rows leaving after an answer, the waiting row, the footer menu with no Triage line or dot. Mock states `sidebar-desktop`, `sidebar-by-project-desktop`, `sidebar-phone`, `sidebar-by-project-phone`.
- Run: "Source epic wait" for the epic name in the waiting row, and flow 22.

Epics, One-offs and Stats (stories 56 to 56, 58 to 59)

- Run: "Judge board": the card's line and button, its place with and without a need, judges on the One-offs page only. Mock states `epics-desktop`, `epics-phone`, `oneoffs-desktop`, `oneoffs-phone`, `epic-desktop`, `epic-close-desktop`, `epic-close-duplicate-desktop`, `epic-queued-desktop`, `epic-phone`, `epic-move-phone`.
- Run: flows 230 and 16.
- `gx server stats --json` on `upgrade` after one judge: a "Judge" group and the old "Triage" group. `gx server epics --all-finished`: no judge. Run: the Stats flows, 184 and 57.

Removal and upgrade (stories 60 to 62)

- `gx tickets triage show` and `gx server triage open`: non-zero, unknown command. `gx agent link --help`: no Triage flag. `gx skills list`: no Triage skill. `#/triage/demo` shows the not-found page.
- On `upgrade`: the server starts, flow 161 passes, `git -C <ticket store> diff` of the migration commit changes only the applied list, old sessions open, and the old ready epic takes no new follow-up.
- Run: "Backlog and Start Design" on `backlog`.

**Mock states**

Sample text in the mock differs from live text in two places. Batch titles follow the "and N more" rule. The failed reason "the usage limit was reached" is sample text, because a usage limit is a wait. The picker rows in `epic-close-duplicate-desktop` are sample data, so the live rows come from the fixture's own tickets.

- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `followups-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page, header, filters, list, show-more, detail, title, note
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `followups-result-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page, header, filters, list, show-more, detail
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `followups-reopen-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page, header, filters, list, detail, dialog
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `followups-phone`, 390, `judge` shape `board`: page, header, filters, list, show-more
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `followups-detail-phone`, 390, `judge` shape `board`: page, header, filters, detail, title, note
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `followups-empty-desktop`, 1280, `judge` shape `empty`: sidebar, nav-buttons, page, header, empty
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `sidebar-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `sidebar-by-project-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-3-follow-ups-waiti, judge-backup-script-skip, page
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `sidebar-phone`, 390, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `sidebar-by-project-phone`, 390, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-3-follow-ups-waiti, judge-backup-script-skip, page
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `epic-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page, members-01, members-02, members-03
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `epic-close-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page, members-01, members-02, dialog
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `epic-close-duplicate-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page, members-01, members-02, members-03, dialog, ticket-picker
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `epic-queued-desktop`, 1280, `judge` shape `queued`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page, members-01, members-02, members-03
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `epic-phone`, 390, `judge` shape `board`: page, members-01, members-02, members-03
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `epic-move-phone`, 390, `judge` shape `board`: page, members-01, members-02, dialog
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `epics-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `epics-phone`, 390, `judge` shape `board`: page
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `oneoffs-desktop`, 1280, `judge` shape `board`: sidebar, nav-buttons, judge-stats-page-counts-, judge-a-waiting-epic-hid, judge-archive-page-loses, judge-question-card-lose, judge-backup-script-skip, judge-3-follow-ups-waiti, page, header, filters, list, row-needs-you, row-running, row-queued, row-done
- `$(gx tickets root)/optimize-triage/mocks/16-judge-web-mock.html`, `oneoffs-phone`, 390, `judge` shape `board`: page, header, filters, list, row-needs-you, row-running, row-queued, row-done

## Out of Scope

- The November 28 to 29 allowance spike.
- Plain-terminal (chat mode) triage.
- A usage limit per Triage or per group of judges. The daily budget and usage-limit holds cover it.
- New fields, checks or skill rules that filers must follow. The source epic is recorded by gx alone.
- A cheaper check for code review or retro follow-ups.
- A Judge that fixes code.
- Starting the Ready epic automatically, an approval page and batch timers.
- A ticket that waits for a ticket of another epic.
- Importing old Triage records.
- Changes to how `gx-evolve` learns.
- A cost per follow-up report that joins judge and build cost.

## Further Notes

- Evidence: batches of 4 cost 34% less per follow-up to build than single tickets, and pairs 24% less, with all 12 accepted. The Claude judge cost $0.38 per follow-up, about $0.40 to $0.42 with follow-up judges (estimate), against $0.35 to $0.41 for today's Triage before any build saving. The $0.35 line was not met. This spec promises no saving.
- The expected Fix batch size is about 2 on today's median ticket, so the build saving is nearer 24% than 34% (estimate). The batch benchmark used small tickets and one run per case. Codex batches were not measured.
- The old batch limit of 40K was set on today's estimates. Times the measured median ratio of 1.92 it is about 77K of real work.
- Accepted risks, chosen by the person: the Codex judge ships at medium effort with no test, after it failed at low effort; the Claude judge was not benchmarked with the sizing guide or with the "automatic or on request" question rule; the Codex start ratio comes from weak low-effort data.
- A Judge cannot read logs or files outside its checkout, apart from tickets it opens.
- The 5-minute cache saves money at list price. The allowance saving is unproven, between zero and about 10%.
- Claude's tool list also holds the built-in `EndConversation`, which cannot be removed.
- Reading the assignment through a tool costs each judge at least one more model request, and one more per extra part. The cost is not measured.
- One real run per harness (Claude at medium effort, Codex at low effort) called `read_assignment` first and read both parts whole, with a prompt that said to read every part. Recovery from a refused early submit was not seen on a real model. In the Codex run, an instruction in the person's note was not followed, with a prompt that never said to follow the note. With the marked section and a prompt that explains it, one real run per harness at medium effort followed the note and ignored a fake note inside the follow-up text. It is not proven which part of this design stopped the fake, or that it holds in every run.
- A person who types `$name` into a judge session loads that skill. A Codex upgrade could scan tool results too, so rerun the `channel` probe group of ticket 23 after one.
- Not proven for a Codex judge: a real token refresh through the linked login (proven only against a fake token server), and the keyring case (read in Codex's code). A refuse hook that times out lets the call through.
- At the first start after the upgrade, gx judges every open follow-up in every project. The `gx` project alone held 34 on November 30, about $13 (estimate).
- Starting points for the implementer: the draft judge rules in `docs/research/optimize-triage-13/judge-rules.md`, the compact sizing guide in the prompt of `docs/research/optimize-triage-04/bench.py`, the launch flags in `docs/research/optimize-triage-09-worker-command.md` on branch `research/optimize-triage-worker-command`, the ready signal and plugin flags in `docs/research/optimize-triage-21-judge-launch.md` on branch `research/optimize-triage-judge-launch`, the untrusted-checkout, headless runner and real-account findings in `docs/research/optimize-triage-22-judge-launch-gaps.md` on branch `research/optimize-triage-judge-launch-gaps`, the skill loading and tool result limits in `docs/research/optimize-triage-23-judge-skill-loading.md` on branch `research/optimize-triage-judge-skill-loading`, the note section and prompt wording in `docs/research/optimize-triage-25/` on branch `research/optimize-triage-judge-note-check`, the cache variables on branch `research/optimize-triage-worker-cache`, the lean launch on branch `prototype/optimize-triage-startup-cost`, and the web prototype on branch `prototype/optimize-triage-judge-web`.
- Record the judge design in an ADR.

## Self-decided design questions

1. **How does the person close a follow-up from its own page, when the web offers no such action?** Add a "Close" button there. The web is primary, and the person's choice relies on that page.
2. **What does cancelling a judge One-off mean?** The follow-up shows failed with "Retry". The person's action wins, so gx must not start it again.
3. **When does a source epic stop blocking?** When its code is on trunk or it is cancelled. Finished epics with nothing to merge and archived epics do not block, non-implementation epics never do, and several sources all block. This protects the reason for waiting without endless waits.
4. **When is a ticket "unbuilt"?** Until its code is on trunk, unless cancelled. A finished but unmerged fix is invisible to a Judge and would be written again.
5. **Which older tickets count as related?** Only tickets gx made from judged follow-ups. They are the ones with known files.
6. **Which batch may a follow-up join, and who waits?** Never one older than a related ticket; cause, then files, then folder, oldest first; blockers from newer to older. The newer work always waits and no cycle can form.
7. **When does an epic blocker added by gx go away?** When no ticket needs it. Blockers the person added stay.
8. **Do "Close" and "Move" return after an epic leaves the queue?** No. They show only before the first queueing, which matches "closed for good".
9. **Is an epic with a ticket the person added empty?** No, it stays. gx must not delete the person's work.
10. **What exactly does a Judge read?** A clean trunk checkout at the saved commit, so uncommitted files cannot affect a result.
11. **What does a result show after the person closes it, and what is listed after a takeover?** The current outcome, with "Closed as not worth it" and no "Reopen"; a dropped judgement is not listed.
12. **Does "Reopen" remove the "seen again" note?** No. It is history.
13. **What do the details the mock does not draw show?** The state, the matching links and "Retry" for a failure, as listed under Web.
14. **Where does the person answer when they open an asking judge from the One-offs page?** On the Follow-ups page, through a link, so there is one answer place.
15. **How does the sidebar waiting row name epics?** "for <epic>", with "and N more", so the row stays one line.
16. **Where does the follow-ups card sit?** Under "Needs you" while there is a question or failure, otherwise its plain place.
17. **Which epics does the "Ready epic" button count?** Open ones in the filtered projects, and it hides with none. A queued epic takes nothing new.
18. **What is the scope of the new settings?** The judge limit is global because it counts all projects. Batch limits can differ per project. Judge model and effort follow the scope of other agent settings.
19. **Is a ticket's size converted again when the ratio changes?** No. A stable number keeps a batch from becoming too big after the fact.
20. **How are commits split in a Fix batch?** At least one per follow-up, as in the benchmark that proved the quality.
21. **What happens to judges' duplicate check for follow-ups inside a batch?** Each of their titles is listed, because the batch title names only the first.
