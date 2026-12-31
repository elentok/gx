# Small task stats

## Problem Statement

The Person runs many Small tasks. gx keeps no record that a Chat session ran one. So the Person
cannot see how many they run each day, how long each takes, what they cost, or how many questions
the Agent asks.

## Solution

The Throughput section of the Stats page gets a **Small tasks** group with six day charts. A Small
task counts on the day it ends. The group shows how many tasks were delivered (merged, or a PR
opened) and how many stopped, the elapsed time and agent time of a typical task, the cost in total,
per step and for subagents, and the number of questions per task.

A Small task is one run of `gx-small-task` in a Chat session, in Claude or Codex. gx records each
new run by itself. Past runs from 2026-12-24 on are filled in once.

## User Stories

1. As the Person, I want to see how many Small tasks ended each day, delivered and stopped apart, so
   that I know how much small work gets done.
2. As the Person, I want the elapsed time of a typical Small task, so that I know how long I wait
   from my request to the result.
3. As the Person, I want the agent time of a typical Small task, so that I know how much of that
   time is work.
4. As the Person, I want the cost of my Small tasks in total and per step, so that I see which step
   costs most.
5. As the Person, I want to see how much of that cost subagents spent, so that I can judge the price
   of building with subagents.
6. As the Person, I want the number of questions per Small task, so that I see how much each task
   asks of me.
7. As the Person, I want the Small task charts to follow the Project and Range filters, so that I
   can look at one project or a longer time.
8. As the Person, I want to pin any Small task chart, so that I keep the ones I watch in one place.
9. As the Person, I want every new `gx-small-task` run recorded by itself, in Claude and in Codex,
   so that the charts stay right with no work from me.
10. As the Person, I want my past runs from 2026-12-24 on in the charts, so that the charts are not
    empty on the first day.

## Implementation Decisions

### Marking a run

- `gx agent progress start` takes a new flag, `--small-task merge` or `--small-task pr`. Any other
  value, an empty one too, is a usage error: the command exits non-zero and declares no list. The
  server refuses another value as a bad request too.
- Without the flag no run is made. The output of `progress start`, `step`, `stop` and `finish` does
  not change.
- The server makes the run and puts the run id on the Progress list, so later reports find it. Step
  names are never used to guess that a list is a Small task.
- The `gx-small-task` skill passes the flag on its start line, with the value that matches its last
  step (`Merge` or `Open PR`). It is the only skill that passes it.

### What is stored

New tables in `spend.db`. Rows are kept for good. ADR 0056 already has the amendment that says so.

- **Run**: run id, project, gx chat id, harness, start, end, outcome (`merged`, `pr` or `stopped`),
  agent time in seconds, question count, and a mark that the run is measured. An open run has no end
  and no outcome. Empty agent time or question count means unknown, never 0.
- **Run conversations**: every conversation id the run's chat used. The id at each report is saved
  with the report. Measuring adds the rest from the conversation records that hold the chat id.
- **Step stretch**: run id, step name, from, to. A step that runs twice has two stretches. A
  repeated report of the current step (a new detail) makes no new stretch. A stop closes the open
  stretch, so the time between a stop and the next step belongs to no step. `skip` never touches
  stretches: a step skipped before it starts has none, and a step skipped after it starts keeps its
  stretch until the next `step`, `stop` or end.

Elapsed time and cost are not stored. They are worked out when the Stats page reads. There is no
stored aggregate (ADR 0056).

### Start, end and outcome

- **Start**: the Person's message that began the turn in which the list was declared, so the
  grilling set-up counts.
- **End after `finish` or `stop`**: the end of the turn that made the report, so the closing message
  counts.
- **End with no report**: the last line of the chat before the list went away.
- **End when a new small task list replaces an open run**: the last line of the chat before the new
  run's start, so no record counts in both runs. It is never earlier than the old run's own start.
- The report time is saved at once. Measuring replaces it with the value from the transcript. With no
  transcript to read, the report time stays.
- A run counts on the local day of its end.
- `finish` means delivered, as `merged` or `pr` from the flag.

### Rules for each case

| Case | Rule |
| --- | --- |
| `finish` while the list is stopped | The run stays `stopped` |
| `stop` | The run is `stopped`. The next `step` opens the same run again and clears its end, outcome and measured values: one run, counted once, on the day it ends for good |
| `step` after a delivered `finish` | The run does not change. A delivered run is final |
| More work in the chat with no new command | Not counted |
| A new list in the same chat, with or without the flag | An open run ends as `stopped` |
| `/clear`, `/new`, "Remove progress" | An open run ends as `stopped` |
| Chat removed | The server pass ends the open run as `stopped` |
| Chat exited or idle | The run stays open and is not counted yet. Restore can go on with it |
| Refused at the skill's start check | No list, so no run |

### Measuring an ended run

- One server pass runs after the migrations end and then at the token poll's interval.
- It ends as `stopped` every open run whose run id is on no saved Progress list. This is how a
  removed chat is found.
- It measures each ended run that is not measured, once its turn is over. The chat file decides
  this, not the session status. The first rule that matches wins:
  1. The file has the turn's end line after the run's last report (Claude `turn_duration`, Codex
     `task_complete` or `turn_aborted`). The status does not matter.
  2. A later message from the Person, or a later Codex `task_started`, shows the turn ended. The
     `<skill>` record that Codex adds is not a message from the Person.
  3. The session has exited or is gone. The pass measures what is on disk.
  4. The session is Promptable and the file has not changed since the pass before. This covers a turn
     that wrote no end line.
  Until a rule matches, the run stays unmeasured and a later pass tries again. A run that ended with
  no report has no report to look after, so rules 2 to 4 cover it.
- It saves the start and end from the transcripts, the run conversations, the agent time and the
  question count.
- Agent time uses the busy-span measure that Design steps use, cut to the run's start and end.
  Parallel work counts once, subagents included. A wait for the Person does not count.
- Questions are the printed question cards plus the questions of native dialogs (`AskUserQuestion`
  in Claude, `request_user_input` in Codex), inside the run's start and end. A dialog with two
  questions counts as two. The plan approval card counts as a printed card. A message repeated across
  conversations counts once. Design question counts do not change.
- Live runs and filled-in runs use the same measuring code.
- A read error leaves the run unmeasured, and a later pass tries again. A transcript that is gone
  marks the run measured with agent time and questions unknown.

### Failures and restarts

- The Progress routes write the run and its stretches outside the session meta lock. A failed write
  is logged on the server only. The Agent's report still succeeds, and the Person has nothing to
  recover.
- A server restart loses nothing: the run id is on the saved Progress list, the rows are in
  `spend.db`, and the server pass goes on.
- A failed `spend.db` read fails the Stats request, as it does for the Tokens card: the page shows
  "Could not load stats" with Retry.

### Cost split

The records of a run are the spend records of its conversations with a time inside the run. Each
record counts in one step by its time:

| Record time | Step |
| --- | --- |
| Inside a stretch | That step |
| Before the first stretch | The first step the run reported |
| After the last stretch, until the run ends | The last step |
| Between two stretches, or a run with no stretch | No step |

The record's existing `step` field is not read or written, so the Spend section's by-step view does
not change. `Merge` and `Open PR` show as one part, "Merge or PR". Total cost is all the records.
Subagent cost is the records marked `yes`. It is a part of the total.

### The subagent mark

A new `subagent` value on each spend record: yes, no or unknown.

- **Claude**: yes when the response is only in files under a conversation's folder. A copy in a main
  transcript wins, in any read order.
- **Codex**: yes when the thread id of the request is not the root thread id.
- A known value replaces unknown and is never replaced by unknown. A mark that changes is a change
  that the store writes.
- Old Codex records are filled from the record id when the column is added.
- Old Claude records get their mark from the full transcript read that the server already makes on
  its first collection after a start. So no separate fill step reads them. A record whose transcript
  is gone stays unknown.

### Stats payload

- The Throughput block of the Stats payload gets `small_tasks`, so `gx server stats --json` shows it
  too. The server works out the per-day values and the range values. The web app only draws them.
- The values follow the Project filter (the run's project) and the Range filter.
- A median of an even count is the mean of the two middle values. A range value is worked out over
  all tasks of the range, not over the day values.
- All ended tasks, delivered and stopped, count in every card.
- A day before the oldest stored run of any project is no data. With no stored run, every day is no
  data.

### Cards

A **Small tasks** group, with its own heading, under today's Throughput cards. Six cards in this
order, as in the stored mock `06-chart-cards`. Every card can be pinned, and its pinned title ends
with "· Small tasks".

| Card | Bars per day | Headline | Line below |
| --- | --- | --- | --- |
| Tasks | Delivered (green) and Stopped (red), stacked | number of tasks | "N delivered · N stopped" |
| Elapsed time per task | median of the day's tasks (blue) | median over the range | "typical task (median) · includes waiting for you" |
| Agent time per task | median of the day's tasks (purple) | median over the range | "typical task (median) · working time only" |
| Cost by step | the day's total, stacked by step | total over the range | "$X/task" (average) |
| Subagent cost | Subagents (cyan) and Main agent (gray), stacked | subagent total | "N% of $X" |
| Questions per task | average of the day's tasks (blue) | average over the range | "average task · N in total" |

- Step colours, in stack order: Grilling purple, Worktree blue-green, Plan amber, Build blue, Check
  orange, Merge or PR green, No step gray.
- Tooltips: the two time cards show "Typical task: <value>". Elapsed time and Questions add the
  number of tasks ("1 task", "4 tasks"). Agent time adds the number of tasks too, or, on a day where
  a task has no agent time, "N task(s) without agent time" in its place. Cost by step shows each
  step, "Total" and "Of it subagents". The other cards show their series.
- A day with no tasks shows "0", and the time and Questions tooltips say "No small tasks".
- A task with no agent time or no question count is left out of that card's numbers. A day where no
  task has the value is no data.
- A day of no data has a gray mark, and the card says "partial", as other cards do.
- A range with no small task has no special screen: counts and money show 0, a median or average
  with no value shows "—", and "$X/task" is empty.
- Loading, error, live refresh, phone, keyboard and pin behaviour are those of the existing
  Throughput cards.

### Filling in past runs

- One new migration step at the end of the registry. The server runs it at start-up, and
  `gx tickets migrate <path>` runs it too. No new command.
- It runs once per machine: nothing on a dry run, and a marker in the state folder after it ends.
- It is safe to run twice: the run id comes from the conversation id and the start time, and an
  existing run is never added or changed again.
- A chat file it cannot read is skipped and logged. It does not fail the step.
- A call is a real `gx-small-task` command from the Person in a main chat. Calls from 2026-12-24 on.
  In Claude it is the command line. In Codex it is a message from the Person that starts with
  `$gx-small-task`, then a space or the end, in a rollout with `thread_source` `user`. The `<skill>`
  block and the `skill` part do not make a call, because a mention in the middle of a message writes
  them too.
- A call whose part of the chat holds `gx agent progress start` with `--small-task` was recorded
  live, and is skipped.
- Commands count only from main-chat shell calls, with the command at a command position. In Codex
  they and their output are read from `CommandExecution` items, with the tool call and its output as
  the fallback.
- A delivery is judged by the command's output, not by its exit status: a pipe or `;` hides a
  failure, and `gh` can exit non-zero after it made the PR.

| What the chat shows | Result |
| --- | --- |
| A `gx merge` or `git merge` whose output says `"status": "merged"`, `merged onto …` or `Fast-forward` | `merged` |
| A `gh pr create` whose output has a line that is only a PR URL, not right after a line that ends `already exists:` | `pr` |
| No delivery, and the last progress report is `stop` | `stopped` |
| Anything else: a waiting card, a removed or cleared chat with no `stop` | Left out |
| Refused at the start check | Left out |

- A delivery counts even after an earlier `stop`. A clean-up command alone proves nothing.
- Start is the command line. End is the end of the turn that delivered or stopped. The first
  delivery in the call's part of the chat ends the run, and later work is not counted. A second
  command in the same chat ends the first run's part.
- A filled run gets every value a live run has. The gx chat id comes from the conversation record and
  is empty if there is none. Agent time and questions use the measuring code of live runs.
- Step stretches come from signs in the chat: the command (Grilling), the first worktree command
  (Worktree), the first plan file or plan card (Plan), the first subagent after Worktree (Build), the
  first `gx check` after that (Check), and the first merge or PR command (Merge or Open PR). A step
  with no sign has no stretch, so its time and cost stay in the step before it. A
  `gx agent progress stop` closes the open stretch, so the time up to the next step sign belongs to
  no step, as in a live run.
- Claude deletes the oldest of these chat files from about 2027-01-23 (research ticket
  `gx:small-task-stats/01`, 2026-12-30). The step takes what is on disk and needs no guard.

## Testing Decisions

A good test drives a public surface and checks what the Person or a caller sees: stored runs read
back through the Stats payload, a command's exit code, a card's text. It does not check private
helpers.

Seams:

- **Server over HTTP** (the main seam): progress reports, the server pass with fixture transcripts
  and spend records, then `GET /v1/stats`. It covers marking, the case rules, measuring, the cost
  split and the payload. Prior art: the Progress list route tests and the Stats payload tests. The
  Stats test package is at its size limit, so new tests go in a new subpackage.
- **Migration step**: built Claude and Codex chat files in, stored runs out. The Codex samples follow
  the record shapes in the research of `gx:small-task-stats/08` and `/09`. Prior art: the spend import
  tests.
- **Spend collectors**: the subagent mark for Claude and Codex, including the main-copy-wins case in
  both read orders. Prior art: the existing Claude and Codex collection tests.
- **CLI**: the usage error of a bad `--small-task` value.
- **Web (vitest)**: card headlines, lines, tooltips, no-data days and pinning, from a fake payload.
  Prior art: the Stats page tests.

The `stats-page` fixture scenario gets small task runs, stretches and spend records: history of
today and the 6 days before, no task 5 days ago, one task without agent time 3 days ago, one stopped
task, and one task with cost in No step.

The skill text test that checks the `gx-small-task` start line is updated to the new line.

## New e2e flows

New e2e flows: 0

Server tests and vitest cover the behaviour. The cards reuse the day chart, grid and pin control
that existing flows already drive.

## Verification

### Story 1 (story 1)

- Flows: 184 (Stats card layout and pins), on `limit-burn`, where the Small task cards have no runs.
  The cards with data are checked by the Web lines on `stats-page` and by vitest.
- `gx server stats --json` on a temporary server: `.throughput.small_tasks` holds per-day delivered
  and stopped counts that match the seeded runs, and no data before the oldest seeded run.
- Web: `#/stats/throughput` shows the Tasks card with the number of tasks and "N delivered · N
  stopped".

### Story 2 (story 2)

- Flows: none new; 184 on `limit-burn` for layout.
- `gx server stats --json`: the elapsed values are the median of each seeded day's tasks, the range
  value is the median over all tasks, delivered and stopped.
- Web: the "Elapsed time per task" card on `#/stats/throughput`; a day with no task shows "0" and its
  tooltip says "No small tasks".

### Story 3 (story 3)

- Flows: none new; 184 on `limit-burn` for layout.
- `gx server stats --json`: the agent time values are medians that leave out the task without agent
  time.
- Web: the tooltip of that task's day on the "Agent time per task" card says "1 task without agent
  time".

### Story 4 (story 4)

- Flows: none new; 184 on `limit-burn` for layout.
- `gx server stats --json`: the step parts add up to the total for each day, and the total matches
  the seeded spend records inside the runs. The record outside every stretch is in No step.
- Web: the "Cost by step" card; a day tooltip lists each step, "Total" and "Of it subagents".

### Story 5 (story 5)

- Flows: none new; 184 on `limit-burn` for layout.
- `gx server stats --json`: subagent cost is the sum of the seeded records marked `yes`, and is not
  added to the total.
- Web: the "Subagent cost" card shows the subagent total, "N% of $X", and the Subagents and Main
  agent parts.

### Story 6 (story 6)

- Flows: none new; 184 on `limit-burn` for layout.
- `gx server stats --json`: the question values are the average per task and the total.
- Web: the "Questions per task" card shows the average and "average task · N in total".

### Story 7 (story 7)

- Flows: 268 (Project and Range carry between sections), 184 on `limit-burn`.
- `gx server stats --json --project <seeded project>` and `--range 30` and `--range 90`: only that
  project's runs count; days before the oldest stored run of any project are no data.
- Web: changing Project and Range on `#/stats/throughput` changes the six Small task cards.

### Story 8 (story 8)

- Flows: 184 (pin round trip) on `limit-burn`, 268.
- `gx server stats pins`: lists the ids of the pinned Small task cards (`small-cost` for Cost by
  step), in pin order.
- Web: pin "Cost by step"; it shows under Pinned as "Cost by step · Small tasks", keeps focus on its
  pin button, and returns to the group on unpin. Pin all six: the Small tasks heading is gone.

### Story 9 (story 9)

- Flows: 281 (Chat progress, scenario `chat-progress`).
- In a plain chat of a temporary server: `gx agent progress start Grilling Worktree Plan Build Check
  Merge --replace --small-task merge`, then `step` for each, `skip Plan`, `finish`. The output of
  each command matches the output without the flag, and after the turn is over
  `gx server stats --json` counts one delivered task today.
- `gx agent progress start A --small-task foo`: non-zero exit with a usage error, and no list.
- `stop`, then `step`, then `finish` counts one delivered task. `stop` then `finish` counts one
  stopped task. `/clear`, "Remove progress" and a removed chat each count an open run as stopped.
- A restart of the temporary server between `start` and `finish` still gives one delivered task.
- Server tests cover a `step` then `skip` of the same step, whose cost stays in that step, and a
  second small task list over an open run, where the two runs' costs add up to the records once.
- A list without the flag adds no task.
- Server tests cover the Claude and Codex measuring and the subagent mark.
- Server tests with built Claude and Codex chat files cover when a run is measured: an end line while
  the status is still working, no end line with an idle session and a file that still grows (not
  measured) and then stops growing (measured), and an exited session with no end line.

### Story 10 (story 10)

- Flows: none.
- `gx tickets migrate <path>` with a temporary state folder, home and Codex folder that hold built
  chat files: a merged, a PR, a stopped, an unclear and a refused call, and one recorded live.
  `gx server stats --json` counts the first three only, with their steps, agent time, questions and
  cost. A second run adds nothing.
- The same files add no run for a Codex message that only mentions `$gx-small-task` in its middle,
  or for a `gh pr create` that fails inside a pipe. A `stop` followed by a delivery gives one `pr`
  run, with the time between the stop and the next step in No step. A delivery followed by a second
  build and merge with no new command gives one run that ends at the first delivery.
- `gx tickets migrate <path> --dry-run` adds no run and writes no marker.

**Mock states**

- `desktop`, $(gx tickets root)/small-task-stats/mocks/06-chart-cards-2.html, 1280, stats-page,
  heading-small-tasks small-tasks small-elapsed small-agent small-cost small-subagents
  small-questions,
  open `#/stats/throughput`; the fixture adds the small task data
- `tooltip`, $(gx tickets root)/small-task-stats/mocks/06-chart-cards-2.html, 1280, stats-page,
  small-cost,
  open `#/stats/throughput` and hover the day 2 days ago on Cost by step
- `missing-value`, $(gx tickets root)/small-task-stats/mocks/06-chart-cards-2.html, 1280, stats-page,
  small-agent,
  hover the day 3 days ago on Agent time per task; the fixture holds one task without agent time
  that day
- `empty-day`, $(gx tickets root)/small-task-stats/mocks/06-chart-cards-2.html, 1280, stats-page,
  small-elapsed,
  hover the day 5 days ago on Elapsed time per task; the fixture holds no task that day
- `30-days`, $(gx tickets root)/small-task-stats/mocks/06-chart-cards-2.html, 1280, stats-page,
  heading-small-tasks small-tasks small-elapsed small-agent small-cost small-subagents
  small-questions,
  pick "30 days" in Range
- `90-days`, $(gx tickets root)/small-task-stats/mocks/06-chart-cards-2.html, 1280, stats-page,
  heading-small-tasks small-tasks small-elapsed small-agent small-cost small-subagents
  small-questions,
  pick "90 days" in Range
- `pinned`, $(gx tickets root)/small-task-stats/mocks/06-chart-cards-2.html, 1280, stats-page,
  small-cost,
  pin Cost by step, then open Pinned
- `phone`, $(gx tickets root)/small-task-stats/mocks/06-chart-cards-2.html, 390, stats-page,
  heading-small-tasks small-tasks small-elapsed small-agent small-cost small-subagents
  small-questions,
  open `#/stats/throughput`

## Self-decided design questions

1. **What does a bad `--small-task` value do?** A usage error, and no list. A wrong value would
   record a wrong outcome. The only caller that passes the flag is the `gx-small-task` skill, which
   passes `merge` or `pr`. Other callers of `progress start` pass no flag and are not touched.
2. **What happens when a run or stretch write fails?** Logged on the server only. The Agent's report
   must not fail for a stat.
3. **What happens when measuring cannot read?** A read error is tried again. A gone transcript leaves
   the values unknown, because no later try can find it.
4. **What does a restart lose?** Nothing: the run id, the rows and the pass all survive it.
5. **What do the cards do on loading, error, refresh, phone, keyboard and pin?** What the Throughput
   cards do. A `spend.db` read error fails the whole Stats request today, and stays so.
6. **What shows for a range with no small task?** No special screen. 0 for counts and money, "—" for
   a median or average, as other cards show a missing value.
7. **When is a run's conversation id saved?** At each report as well as when measured, so an ended
   run shows its cost before it is measured.
8. **How is a removed chat found?** An open run whose id is on no saved Progress list is ended as
   stopped. One rule covers removal and a lost write.
9. **When is a turn over?** The chat file says so, with the rules under Measuring an ended run.
   Claude can report idle before it writes the turn's last lines, and a run is measured once.
10. **How do old Claude records get the subagent mark?** From the full read the server already makes
    after a start. It needs no extra fill code, and it marks more records than the filled runs need.
11. **Who works out medians and averages?** The server, so the CLI shows what the page shows.
12. **What does the Agent time tooltip show on a normal day?** The number of tasks, like the other
    time card. On a day with a missing value the mock's line takes its place.
13. **Does the Questions card name a task with no count?** No. No approved text exists for it, and
    the case is a gone transcript.
14. **Which e2e flows are new?** None (see New e2e flows).

## Out of Scope

- Small changes asked for in a chat without the `gx-small-task` command: gx cannot tell them from any
  other chat.

### Left out

- Extra: elapsed and agent time per step. The Person asked for cost per step only.
- Extra: Small task steps in the Spend section's by-step view.
- Extra: a list or page of single Small tasks.
- Extra: following a PR after it opens, to see whether it merged.
- Extra: the reason a Small task stopped. No chart needs it.
- Extra: a tooltip note for a task with no question count.
- Rare case: a `finish` report lost while the gx server was down. The task counts as not delivered
  once its chat is cleared or removed.
- Rare case: a sign for unknown subagent cost. A record whose transcript is gone counts in the total
  and its step, not in subagent cost.
- Rare case: a newer skill text with an older `gx` program that does not know `--small-task`.
- Rare case: a list with `--small-task` and step names other than the skill's. Cost in an unknown
  step shows as No step.
- Rare case: a run still open under the old skill when the fill-in runs is left out for good.
- Rare case: the server pass reads the saved step lists just before a `start` saves its list, and ends
  the new run as stopped.
- Rare case: a session record that cannot be read looks like a removed chat, so its open run can end
  as stopped.
- Rare case: a `step` reopens a stopped run while the server is measuring it, and old measured values
  are written back.
- Rare case: an Agent that declares its step list twice in one turn makes one extra stopped run.
- Rare case: between a run's end and its measuring, the Agent time tooltip briefly counts it as a
  task without agent time.

## Further Notes

- Agent time counts a wait for a permission as work, and can leave out a long background command in
  Claude. This is the measure Design steps already use.
- A step report can land one request late or early. That request counts in the neighbour step.
- The rules for when a turn is over are not checked on a live Claude or Codex run. They rest on the
  code and on recorded chat files.
- A long silent command in a turn that writes no end line can be measured too early, and that run's
  numbers stay low. How often this happens is unknown.
- A power loss can lose the newest few rows of `spend.db` (ADR 0056).
- Before chart work, read the `dataviz` skill and the design system document.
