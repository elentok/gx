# Better mock checks

**This design is built as four Slices.** Slice 1 is the new mock flow. Slice 2 is the shared parts
catalog and the page command. Slice 3 starts only after Slices 1 and 2 are merged and Slice 1 is
installed. It rebuilds the old mocks and checks the screens of the new review page. Slice 4 is a
small proof epic that checks the new flow on a real epic.

Slice 1 has no screen checks: the old rules of the installed gx would ask a question for each
difference. The build Agents use the stored mock for the look, and one ticket of Slice 3 checks all
screens of the review page with the new flow.

Words used here:

- **State**: one screen of a mock, at one width.
- **Part**: a named piece of a state that a ticket builds and a check compares.
- **Screen check**: gx compares one state of the mock with the same screen of the built app.
- **Difference**: one thing that a screen check finds different, on one part.
- **Mock repair**: gx takes a new picture of one state from the built app, because the mock is the
  wrong side.
- **Mock review**: the one review near the end of an epic, where the Person answers the open
  differences.
- **Final-check Agent**: the Agent that reads the last screen check of an epic and writes the review.
- **gx fixture**: the test server with prepared sample data. A **fixture scenario** is one set of it.

## Problem Statement

The `gx:model-select` design and build were painful. The epic was planned below 50 tickets and ended
above 131. It paused again and again, and many of the problems came from mocks.

This is the retro of that design and its build epic `gx:model-select-impl`.

**The mock was stale.** It was saved from a prototype branch that was behind main. A corner radius
change and two composer width changes on main were missing from it. gx's stale-build check did not
see this, because it compares a build with the same worktree only.

**The sample data did not match.** The mock was saved on one fixture scenario, but the prototype had
its model list, session model and effort typed in. No scenario could show that data. Tickets checked
the same screen on up to three different scenarios.

**The causes of the differences** (research of 2026-12-22, sorting by judgement): 194 different
differences and 248 repeats. Other sample data 73, real build errors 50, stale mock 16, mock lacked
known behaviour 16, measurement 9, capture or prototype artefact 8, markup only 7, later written
decision 4, part that another ticket builds 4, wrong page 3, unclear 4. There were 30 shared causes,
and the five largest held 109 of the 194.

**The questions came one by one.** The ticket logs hold 52 questions, 48 about mocks. One ticket
asked 15. Eight of those came from a built page measured at 1280x900 against a mock state of
1280x800. The Person had to answer them without seeing any picture.

**Long chains and repeated rounds.** Some fork tickets needed no code, only approvals or new
records. Any web source edit made every mock result stale, so verify ran round after round. Four
pauses asked "The agent finished with no commits", and three of them came after mock work.

**The build invented the look again.** No build ticket named the prototype branch or its files.

## Solution

Mock checks finish without a stream of questions.

- An approved mock is made from the current app and from fixture data, so it matches what the check
  sees.
- gx opens and measures every screen itself. Only gx records a pass or a fail.
- A ticket fixes what it can, writes the rest down and finishes. It does not ask about single
  differences.
- When the mock is the wrong side and there is proof, gx repairs the mock.
- Near the end of the epic the Person gets one review on the web. It is split into groups by cause,
  with pictures of the mock and the build that zoom and pan.
- Tickets copy layout and styling from the approved prototype code.
- Agents that draw mocks can list the app's shared parts and the parts of one page.

## User Stories

### A mock that stays true

1. As a Person, I want the prototype branch brought up to date with main before every mock save and
   again when tickets are created, so that the mock shows today's app.
2. As a Person, I want `gx mock save` to refuse when main has web commits that the branch lacks, so
   that a stale mock cannot be saved.
3. As a Person, I want a saved mock to show only data that a fixture scenario holds, so that the
   check can show the same data.
4. As a prototype Agent, I want to write a missing fixture scenario on the prototype branch and have
   the first build ticket that needs it copy it into the build, so that no mock rests on typed-in
   data.
5. As a ticket Agent, I want each state to store its fixture scenario, page, size, two click lists,
   branch, commit and time, so that the state can be opened again without guessing.
6. As a Person, I want new mocks to use phone (390x844), iPad mini (744x1133) or desktop (1280x800),
   and any other size only with a written reason, so that both sides are measured at one size.
7. As a Person, I want states 744px wide or less saved and checked with touch, and the saved mock to
   look the same in a mouse browser, so that what I approve is what is checked.
8. As a Person, I want the design to list the states before I approve the look and compare the
   finished spec with the mock, so that missing states reach me as one small mock update before any
   ticket exists.
9. As a Person, I want a question at ticket creation only when the fresh mock differs from the
   approved one without a main commit that explains it, or when an approved part is gone, so that I
   see only real changes.
10. As a build Agent, I want my ticket to name the prototype branch, commit, files and components for
    its own parts, so that I take layout and styling from them and do not invent them again.
11. As a Person, I want mocks to use the app's existing components or define new standard ones, so
    that unchanged parts need no build work and give fewer differences.
12. As a build Agent, I want to check against a mock that lacks the parts a later ticket builds, so
    that those parts are not reported as differences.

### gx checks the screens

13. As a Person, I want gx to open a screen of the built app on a fresh fixture and a new browser
    context and measure it with no Agent, so that a result is the same every time.
14. As a Person, I want gx to wait until the page has really stopped changing before each click and
    before it measures, so that late data does not give false differences.
15. As a build Agent, I want a failed screen check to name its cause (a click, a page that did not
    settle, a page with none of its parts, a missing tool), so that I know what to repair.
16. As a build Agent, I want to correct the build click list of a state when a button was renamed, so
    that the screen can still be opened.
17. As a Person, I want only differences that can be seen to count, with sample text skipped, so that
    I am not asked about markup or wording that gx cannot know.
18. As a Person, I want mouse and keyboard highlights to count only in a state made to show them, so
    that a stray pointer is not a difference.
19. As a Person, I want a hand-written pass or fail refused, so that every result comes from gx's own
    screen check.
20. As a build Agent, I want a change to one mock state to make only that state's results stale, so
    that one repair does not force every screen to be checked again.

### During the build

21. As a Person, I want a ticket to finish with open differences written down, while a screen it has
    not checked still blocks the finish, so that the build does not stop for my answer.
22. As a Person, I want gx to refuse a question about a single difference, so that all of them wait
    for one review.
23. As a Person, I want at most one follow-on ticket per chain for differences an Agent can still
    fix, so that ticket chains stay short.
24. As a Person, I want a follow-on ticket made for open screen differences to close without the
    "finished with no commits" pause, so that a check with nothing to change does not stop the epic.
25. As a Person, I want to be asked before an approved part is removed, with the mock and the build
    side by side that zoom and pan, so that I can see what I would lose.
26. As a Person, I want to still be asked about a broken or missing mock and a rejected ticket
    premise, and to see a screen that no ticket in a chain of forks could check in the mock review,
    so that real dead ends reach me.
27. As a Person, I want verify rounds not to block on screen results, so that screens are judged once
    at the end.

### Mock repair

28. As a ticket Agent, I want to repair a state from the built page when every difference on it has a
    proof, so that a correct build is not bent back to an old mock.
29. As a Person, I want gx to accept a commit as proof only when it is on main, changes the web
    source, is in the checked build and was not yet in the commit the state was saved from, so that
    the epic cannot prove itself right.
30. As a Person, I want a written decision (an answered card, a closed map ticket or a spec heading)
    to count as proof, so that a decided change updates the mock.
31. As a Person, I want a difference with no proof fixed in the build before any repair, so that a
    build error cannot become the approved look.
32. As a Person, I want a repair refused until every part of the state is built, so that a repair
    cannot drop a part that is still to come.
33. As a Person, I want a repair refused when the state changed after the Agent compared it, so that
    two tickets cannot overwrite each other.

### The end of the epic

34. As a Person, I want an epic with mock checks to hold its merge and its retro until the mock
    review is done, so that nothing lands with open differences I never saw.
35. As a Person, I want gx to check every screen of the epic itself after the code review and the
    verify, so that the review shows the build as it ends up.
36. As a Person, I want the final-check Agent to look only at screens that need it, correct clicks
    and repair mocks with proof, and never edit product code, so that the check stays a check.
37. As a Person, I want the open differences grouped by shared cause, each with a title, a short
    reason and a recommended answer, so that I answer causes and not rows.
38. As a Person, I want every difference the Agent left out to appear in a group for its screen, so
    that none is lost.
39. As a Person, I want no review when there are no open differences and no mock repairs, so that a
    clean epic merges by itself.
40. As a Person, I want the epic's sidebar row to say "Needs you", a "Mock review needed" strip with
    a button on the epic page, and one phone notification, so that I find the review.
41. As a Person, I want each "Fix the build" group to become its own fix ticket, so that my answer is
    built.
42. As a Person, I want "Keep the build" to update the mock, so that I am not asked again.
43. As a Person, I want a fix that changes only the look to start no new verify round, and a fix that
    changes behaviour to get one that also reviews its code, so that rounds happen only when they can
    find something.
44. As a Person, I want gx to check every screen of the epic again after the fixes and show a next,
    smaller review only for rejected screens that still differ, screens with a new difference (a
    changed value counts) and mock repairs I have not seen, so that nothing changes unseen and I never
    review a screen twice for nothing.

### The review page

45. As a Person, I want a list of groups beside the open group on desktop and tablet, and on a phone
    a list that opens a group on tap, so that I can move through the review on all three.
46. As a Person, I want side by side, slider, overlay and blink views, with side by side first on
    desktop and blink first on a phone, so that I can see the change in my own way.
47. As a Person, I want to scroll the page with one finger or the wheel, zoom the pictures with pinch
    or + and -, and drag only a zoomed picture, with all views sharing the zoom, so that the pictures
    do not trap the page.
48. As a Person, I want boxes that mark the changed areas, which I can hide, so that I find the
    change fast.
49. As a Person, I want two answers per group with the recommended one marked and an optional note,
    so that I can answer and say why.
50. As a Person, I want an "Answer each screen" switch, so that screens of one group can get
    different answers.
51. As a Person, I want my answers kept when I stop halfway, so that I can come back later.
52. As a Person, I want a "Could not save" message when an answer is not saved, so that I do not
    think it was.
53. As a Person, I want the mock repairs as one list entry with proof, before and after pictures and
    "Undo update", so that I can reject a repair.
54. As a Person, I want "Finish review" to work only once every group is answered, to say how many
    are left, and to show a summary after, so that nothing is applied by accident.
55. As a Person, I want every count of answered groups to agree, so that the ring, the subtitle, the
    finish row and the epic card never contradict each other.
56. As a keyboard user, I want Escape to close the top layer and then, on a phone, to go back to the
    list, so that leaving a view is predictable.
57. As a keyboard user, I want focus to follow the group I open and return to its row, so that I
    never lose my place.
58. As a Person, I want a screen that gx could not open shown as its own group that can only be
    fixed, and a check that could not run at all to pause once with its cause, so that a broken screen
    is not approved by mistake and a machine problem makes no fix tickets.
59. As a Person, I want the review page of an epic with no waiting review to say so, so that an old
    link is not a blank page.
60. As a Person at the terminal, I want the waiting review shown as waiting, with a note to answer on
    the web, so that I know why the epic holds.

### Knowing the UI

61. As a mock-drawing Agent, I want a short catalog of the shared parts with a line on what each is
    for, so that I reuse parts and do not draw new ones.
62. As a maintainer, I want a test that fails when a shared part is missing from the catalog, so that
    the catalog stays complete.
63. As an Agent, I want a command that prints the parts inside one page, so that I can find them
    without reading many files.
64. As an Agent, I want that command to name the frame around the page and its parts, so that I reuse
    the sidebar and do not draw a new one.
65. As a build Agent, I want my ticket to name the existing parts my screen reuses, so that I do not
    build copies.
66. As an Agent in another React project, I want the command to work with both React Router styles,
    and to say clearly when the project's TypeScript is too old, so that I read the code instead.

### Old mocks (Slice 3) and proof (Slice 4)

67. As a Person, I want the old mocks of unfinished epics rebuilt in the new form on the current app
    with fixture data, and to approve visible changes, so that those epics do not fail like the model
    picker epic did.
68. As a Person, I want the waiting epics' tickets updated to the rebuilt mocks, so that I can queue
    them.
69. As a Person, I want `gx:rebase-mid-implement-impl-2` queued first and its logs checked, once it
    completes, by a check ticket in a proof epic that waits for it, with every problem it finds
    collected in one design draft and a question card when the proof fails, so that the new flow is
    proved on real work and its faults are planned together.
70. As a Person, I want the other waiting epics to stay unqueued until that run passes, so that a
    fault in the flow costs one epic only.

## Implementation Decisions

### Where the new rules apply

- All new mock rules apply to projects with the gx fixture. Other projects keep today's
  `gx mock save`, `shot` and `look`, and stay exempt from the mock gates.
- Two things changed for every project: what `gx mock look` counts as a difference, and the stored
  scroll of boxes inside the page. They fix the compare and the capture, and are not gates.
- Terminal mocks keep today's rules, the hand-written pass and fail included.
- gx gets no code for old mocks. A state with no stored scenario fails its check by name.
- The rules do not depend on the Agent's harness. Claude and Codex tickets follow the same ones.
- The page structure command is the one exception: it works on any React project.

### Saving a mock

- A state list takes, per state: name, width, height, fixture scenario, page, the prototype click
  list, the build click list, a written reason for a non-standard size, and a mark for a state made
  to show a hover or focus highlight. The first save uses the prototype list for both.
- The mock file stores, per state: scenario, page, size, both click lists, branch, commit and time.
- A page is a fixture page name, or a route on the fixture's web address whose ids come from the
  scenario and stay the same on every run. A URL with a port or a session id is not stored.
- A state reached only with a prototype-only setting (such as a URL flag) is not saveable. It must be
  reached with fixture data and clicks.
- The save refuses: a branch that lacks a main commit that changes the web source (the message says
  to update the branch, build and save again), a state with no scenario, and a non-standard size with
  no reason. Other commits on main do not block it.
- The save opens and measures each state with the same script and the same rules as the screen check.
- A capture stores the scroll of each scrolled element inside the page, and the stored mock restores
  it. The ticket that builds this closes `gx:follow-ups/2448` and `gx:follow-ups/2433` (fixed parts
  on a scrolled page).
- A menu's top list has the part name `menu` and a submenu has the part name `submenu`, at every
  size. In the wide menu (tablet and desktop) they are two panels, so a menu with an open submenu can
  be saved. The phone menu has one panel, which is `menu` while it shows the top list and `submenu`
  while it shows a submenu. The ticket that builds this closes `gx:follow-ups/2449`.
- A state 744px wide or less is a touch state. One function holds this rule. Each state is captured
  in its own browser context, with touch when the rule says so, and desktop states too get their own
  context. There is no command that turns touch on or off.
- The capture settles the page's hover and pointer media rules to what the capture browser answered,
  so the saved file looks the same with a mouse. Clicks stay clicks, not taps.

### Keeping the mock current

- The Agent brings the prototype branch up to date with main before every save, and once more when
  the tickets are created.
- At that last save the Agent compares the old and the new mock. A difference that a named main
  commit explains is kept, and the run's summary reports it with links to both mocks (the old file is
  kept). Any other difference, and every lost approved part, is a question to the Person.
- The Agent lists the states from the current app and the decisions so far before the Person approves
  the look. It then compares the finished spec with the mock. Missing states go to the Person as a
  small mock update before any ticket exists.
- Early looks may use typed-in data. The Agent moves it into a fixture scenario before the approved
  look is saved. A new scenario is written on the prototype branch. The first build ticket that needs
  it copies it into the build, and tickets that check those screens are blocked by that ticket.
- When today's app cannot serve a scenario's data, the prototype branch may hold throwaway server code
  that serves it in the planned shape. The build ticket copies the scenario, not that server code.

### Later tickets' parts

- `gx mock save` takes a list of part names to leave out. After the page loads and settles, and
  before the first click, it hides them in the running prototype with its own `display: none` rule.
  The capture removes each named element with its contents, and does not copy that rule into the
  mock. A stored mock is never changed with CSS to hide a part.
- A save fails, and names the part, when a left-out part is still visible at capture time, or when a
  left-out name matches no element in any state.
- A state holds one variant per set of later parts, saved when tickets are created and again when
  parts move between tickets.
- A ticket checks against its own variant. Every reader of a stored mock uses the full state unless
  it asks for a variant.
- The end check uses the full state, except that it leaves out parts that only a later, unfinished
  epic of the same design builds.
- Tickets that share a mock state are chained with `blocked_by`. A part name covers everything that
  ticket adds, wrappers, borders and dividers included. A state that only a later part can reach is
  skipped for that ticket.

### The screen check

- gx starts a fresh fixture and a new browser context for each state, signs in, opens the stored
  page, runs the build click list and measures. No prototype-only setting is used. Nothing from the
  mock-saving session (session storage, request mocks) is needed or used.
- The fixture's repo path shown by the app is the same on every run and in every worktree. Only
  screen checks and `gx mock save` use that stable path, so a saved mock shows the same path as the
  check. Two of these runs at once must not share or break each other's files, so a save and a check
  may wait for each other. Other fixture runs keep their random paths.
- "The page has stopped changing" means: endless animations are held at their first frame; no request
  is open except event streams; fonts are loaded; no finite animation runs; and the painted page has
  then been unchanged for 300ms. After 20 seconds the state fails and names the open request. This
  rule applies before each click and before measuring, to the built page and the mock page.
- The script for one state is one `playwright-cli run-code --filename` call, with the state written
  into the file. It opens the app only in a new browser context, never in the session's own page,
  where an `alert` breaks the session. It sets a time limit on every step and returns a failure as
  its result. Each check uses its own session, and gx stops a check by closing that session, because
  killing the client leaves the code running.
- A state fails to open, by name, when a click fails, the page does not settle, or none of the parts
  it lists is there (the wrong page). When the page opens and settles and only some listed parts are
  missing, each is a difference on that part, and the other parts are still compared.
- A stored scrolled box is matched to a built one by the nearest named part around it plus its order
  among the scrollable boxes inside that part. A stored box with no match is a difference on that
  part.
- The check scrolls the matched boxes and the page to the stored positions, waits until the page has
  stopped changing again, then measures. The built page and the mock page are treated the same. A
  `position: fixed` part is measured from the viewport.
- A saved mock restores its scroll with one fixed script, and mock lint refuses any other script.
- What counts: everything that can be seen, position included, with exact colours. The 1px
  tolerance applies only to the part's own `box-x`, `box-y` and `scroll[n]`.
  The check compares the effective opacity of each element. Tags, wrappers and properties with no
  visible effect are ignored. Text inside a `data-mock-sample` element is skipped, wording and width;
  its font and colour still count. Data from a fixture scenario is not sample text. A relative age
  (`36s ago`) matches any other age, and an element that differs only by age skips its width.
- Hover and focus highlights are removed from both sides, except in a state marked to show them.
- The screen check runs in the project's launch environment, the one its Agents get (the server's
  environment plus the project's `agents.env` rows). Every tool is looked up on that environment's
  `PATH`, `playwright-cli` included, also for `gx mock save` and `gx mock look`.
- Before it runs, gx checks the tools it needs (Go, Node, pnpm, web dependencies, `playwright-cli`
  and a browser that it can open) and names a missing one. It tests the browser by opening it.
  `playwright-cli` picks its browser from the config of the folder it runs in, so gx runs this test
  from the same folder as the check. For a tool missing from `PATH`, the message names both fixes: a
  `PATH` row in `agents.env`, or `gx server install` from a shell that has the tool. gx installs web
  dependencies from the lockfile and builds the web app of the worktree it checks, so a check never
  measures an old build.
- `gx mock look` stays as an aid for a page the Agent drove. It records nothing. In a project with
  the gx fixture it refuses a touch state and names the screen check command.

### Records and results

- A new check command under `gx tickets mock` runs the screen check for a ticket's listed states and
  writes the results, the differences and the pictures. The implementer names it.
- A new command under `gx tickets mock` replaces the build click list of one state, makes only that
  state's results stale and records who changed it. The implementer names it.
- One new named migration step covers the new ticket type, the pause reason, the new fields and the
  section names, and the schema snapshot changes in the same commit. The mock review data (groups,
  answers, repairs, rounds, fix ticket ids and kept approvals) is stored as JSON files in the epic's
  ticket folder, not as sections in ticket texts.
- `gx tickets mock add` keeps `unchecked` (which settles nothing) and terminal mocks. It refuses a
  pass or fail for a web mock, and refuses the terminal flag on a mock that holds web state records.
  Both refusals name the check command.
- A result is bound to the web source tree and to the content of its own mock state, not of the whole
  file.
- Pictures of the mock and the build are kept for each state with a difference, in the epic's folder
  in the ticket store. They stay with the epic, also when it is archived. A later check of the same
  state replaces them.
- A state is **checked** when each listed part has a fresh pass, a fresh fail, or a fresh
  `unchecked` because the mock cannot show it (the stored mock lacks it, hides it or shows it
  twice). The finish check asks for checked states only. A fail no longer blocks a finish. Any other
  unchecked result, and a stale one, still does. Fork copy, hand-over, the premise-rejected question
  and the missing-mock question stay.
- A part the mock cannot show needs nothing while building: the Agent asks nothing, does not edit
  or save the stored mock, and the mock review settles it.
- A state that fails to open measures no part, so it is not checked and blocks the finish. The Agent
  corrects the clicks or the build. When the mock file is missing or has no content, or the whole
  screen is not in the mock, the Agent asks. A screen that a chain of forks could not check is handed
  to the mock review (see "Follow-on tickets and pauses"). Only the end check turns a state that
  does not open into a group.
- The 90K context note counts unchecked states.

### Follow-on tickets and pauses

- A fork that copies unchecked states stays allowed, under the existing progress rule. A link makes
  progress when it checked at least one state it inherited. The first no-progress link needs a
  `## Recovery plan` section in the child body.
- There is no chain question. `gx tickets add --parent` refuses a second no-progress link in a row,
  and the refusal names `gx tickets mock hand-over <from> mock-review --note "<text>"`. That command
  hands every unsettled state to the mock review, and then the same add works (see "Hand-over" in
  [mock-check-gate.md](mock-check-gate.md)). `gx tickets ask` refuses a `fork: chain` block.
- A follow-on for open differences is asked for explicitly on `gx tickets add --parent` (the
  implementer names the flag). It copies the states with open differences. gx allows one per chain
  and refuses a second, telling the Agent to finish and leave the differences for the review.
- A follow-on ticket made for open differences is adopted as done when the Agent reports it
  finished, even without the commitless mark. gx still pauses when there are uncommitted changes. A
  plain fork still pauses as before, also when it copied screen states.
- For a web mock, `gx tickets ask` refuses a question block with a single-difference key, and says
  that differences wait for the mock review.
- While building, an Agent asks a mock question only about: removing an approved part (`unit:` key),
  a mock file that is missing or has no content, a whole screen that is not in the mock, and a
  terminal difference. A finish that rests on a rejected premise also still asks. It asks nothing
  about a part the mock cannot show.
- The "remove an approved part" question card shows the mock and the build side by side, with zoom
  and pan. A repair that removes a part is refused without the Person's approving answer from the web
  or the terminal. The terminal shows the question with a note that the pictures are on the web.
  "Keep the build" on a missing part in the mock review is such an approving answer. The mock review
  check also reports a part that the mock state marks, that no ticket lists and that the build lacks.
  It judges only whether such a part is there.
- Approvals written before the build, with a citation, stay. An approved difference needs no work
  during the ticket. The final-check Agent uses the citation as the proof for a repair, so the change
  still shows in the review.

### Verify

- Screen results no longer block a verify round, and the verify mock gate is removed. Verify Agents
  may still check and repair states. Their results are recorded with the same check command.

### Mock repair

- A new repair command takes a new picture of one state from the built page, on the state's fixture
  scenario. The other states stay as they are. It takes the proof for each difference.
- A commit is a proof only when gx confirms it is on main, changes the web source, is in the history
  of the checked build and is not in the history of the state's stored commit. A commit of the epic
  being built does not count. A written
  decision is a proof when it is a card the Person answered, a closed map ticket or a spec heading; gx
  checks that it exists, not what it means. gx cannot check that a proof causes a difference. The
  Person judges that in the review.
- Every difference on the state needs a proof.
- Any implement or verify ticket that checks the state may repair it once none of its parts belongs
  to a later open ticket. The final-check Agent may too.
- gx refuses the repair when the state changed after that Agent compared it.
- A repair makes only that state's results stale, removes the approvals of the differences it fixed
  and keeps the others. gx keeps the old state and the before and after pictures.

### The mock review ticket

- A new ticket type, the mock review ticket. gx makes sure an epic has one as soon as one of its
  tickets has a `## Mock check`, and again before the epic could count as complete, so no planner can
  forget it. An epic has at most one. gx adds none to an epic that is complete, merged or archived.
- It waits on every other ticket of the epic, the code review, the verify and their children
  included. The code review and the verify never wait on it. Because it is not done, gx does not
  merge the epic (neither by itself nor from the Merge button) and the retro waits.
- When it is free to run, gx claims it and checks every state of every mock the epic's tickets list.
  A server restart runs the check again.
- A check that cannot run (a missing tool, a failed web build, a fixture that does not start) is not
  a failed state. It makes no groups and starts no final-check Agent. The ticket pauses with an
  existing failure reason that names the cause, and Retry runs the check again.
- The final-check Agent then runs as that ticket's Agent when there is any open difference or any
  screen that failed. It reads all open differences and the ticket Agents' notes, looks at the screens
  whose result changed, may correct build click lists and repair states that have proof, and writes
  the groups. It never edits product code.
- One group per shared cause, with a title, a short reason and a recommended answer. gx puts every
  difference the Agent left out into an extra group for its screen, with no recommendation. A screen
  that still fails to open is its own group. A screen handed to the review is opened like any other.
  The Agent reads its note first and, when the note's clicks are wrong, corrects them with
  `gx tickets mock clicks` and checks again.
- With no open differences and no mock repairs the ticket is done, and there is no review.
- Otherwise the ticket pauses with a new pause reason for the mock review, in the answer class, with
  no question in the log. The epic card and ticket card say "Mock review" and offer "Review mocks".
  **Why gx cannot recover alone:** only the Person can decide whether the build or the mock is right.
  **The web button that ends it:** "Review mocks", then "Finish review".
- Retry on this ticket runs the check again. Answers stay for groups whose screens and differences
  are the same.
- The terminal shows the ticket as waiting, with a note to answer on the web. It has no review screen.

### After the answers

- Answers take effect on "Finish review".
- Each "Fix the build" group gets a fix ticket. A group with more than four states gets several,
  chained. Fix tickets that share a state are chained. Fix tickets are ordinary implement tickets
  with no parent link to the review ticket, because a child would wait for its paused parent. The
  review ticket then waits on them. A look-only fix gets no new code review.
- The Agent of a fix ticket reports whether behaviour changed. If it did, gx adds one verify ticket
  for that fix only, which also reviews that fix's commits, and the review ticket waits on it too.
- "Keep the build" is the Person's proof. When every difference of a state is kept or proven, gx
  updates that state. When a state also has a "Fix the build" difference, gx records the kept ones as
  the Person's approvals, and updates the state after the fixes, once only kept or proven differences
  remain. A build error that is still to be fixed never enters the mock.
- When a state still has parts that an unfinished epic of the same design builds, gx records the kept
  differences as the Person's approvals and does not update the state. The last epic that builds a
  part of that state updates it. A mock repair of such a state is refused.
- An undone repair brings the old state back and creates a fix ticket. The same proof cannot repair
  those differences again.
- When the fix tickets are done, gx checks every state of every mock the epic's tickets list again,
  with no Agent for the check itself. A screen in none of those mocks is not checked.
- Every round then runs the same steps. When a difference that the Person has not kept or a failed
  screen is left, the final-check Agent runs with the same rights and writes the groups. A next
  review holds the rejected screens that still differ, any screen with a new difference, and the
  mock repairs made since the last review. Differences the Person kept do not come back. With none of
  these three, the review ticket is done and the epic merges.
- Reviews repeat with the same rules while something of these three remains. The Person can end them
  with "Keep the build", except for a screen that does not open.
- A "Keep the build" answer covers the same part, property (the element path), mock value and built
  value on every screen, mock file and width of the epic. Any other value is a new difference. The
  1px tolerance applies here only to the part's own `box-x`, `box-y` and `scroll[n]`.
- In one review round, identical differences that no written group covers go in one group with all
  their screens, so each is asked once.
- Split answers: when the same difference has "Keep the build" on one screen and "Fix the build" on
  another, over all rounds, each answer holds only for its own screen. A screen with no answer is
  asked.
- One shared reader of the review's approvals holds this rule, so the next review, the mock update
  and the fork that copies only open differences follow it. An approval stores both values.
- A ticket's `## Mock approvals` lines still match on their own mock state. An approval written
  before the build has no values and matches on state, part and property.

### Review page

- The standard page header, with a ring that counts answered groups. A new route under the epic.
- Desktop: a list of groups beside the open group. Phone: the list is one screen, a tap opens a
  group, and "All groups" goes back. Widths of 640px and up, tablet included, follow every desktop
  rule of this page (layout, first view, Escape). Narrower widths follow the phone rules.
- A group shows its title, reason and pictures. The recommendation shows only as "★ recommended" on
  that answer. The two answers are "Fix the build" (creates a fix ticket) and "Keep the build" (gx
  updates the mock). To decide later, the Person leaves the group unanswered. The two answers sit
  side by side, and stack when the column is too narrow for both, as on a phone or a 744px tablet.
- One note box shows under the two answers after one is picked.
- A group with several screens has a button per screen and the "Answer each screen" switch. A group
  with one screen shows neither. With the switch on, the answers cover only the picked screen, and
  each screen starts with the group's answer. A group counts as answered when every screen has an
  answer. The list shows "Mixed" when they differ. Turning the switch off with mixed answers clears
  them.
- For a screen that failed to open, "Keep the build" is disabled, and its line says that gx cannot
  picture a screen that does not open. With a hand-over note, the entry shows "The build Agent's
  note: <note>" after gx's error.
- A part the mock cannot show has one entry for all its screens and widths, with the mock and build
  pictures. It has two answers. "Keep the build" is recommended, and its line says "gx stops checking
  this part". "Fix the build" needs a note that says what to change: the note box reads "Note
  (required): what should the build change?", the row shows "Not answered" until the box has text,
  and the server refuses to finish the review with a blank note. The fix ticket asks for that note to
  be done. Either answer removes the part from later checks on the screens where the mock cannot show
  it.
- Mock repairs are one more list entry, "Mock updates (N)": the proof, before and after pictures
  (always visible) and "Undo update". Undo marks the entry "Undone" with "Keep update" to take it
  back. It applies on "Finish review". A review may hold only mock updates; "Finish review" then works
  at once.
- Answers are saved on the server as they are given. When a save fails, the pick stays on screen with
  "Could not save" and "Try again", and the group does not count as answered.
- "Finish review" is disabled until every group is answered, with "N left. Answers are kept." beside
  it in the same row, so the reason shows wherever the button shows, with the phone keyboard open
  too. A second finish of the same review is refused with a message.
- After finishing, a summary shows the fix tickets, the mock updates with their before and after
  pictures, and each group's answer. It says that gx checks every screen again after the fixes.
- The page of an epic with no waiting and no finished review says that no mock review is waiting.

**Counts**

- Answered groups: one server count, read by the progress ring, the subtitle, the finish row and the
  epic card. Mock updates do not count in it.
- The "Needs you" badge keeps the existing `needs_you_total` rule.
- The number of mock updates comes from the review's one list of repairs.

**Escape**

- Escape closes the top layer first (the sidebar drawer, any sheet or dialog), as today.
- In the note box, Escape only leaves the box.
- Then, on a phone, Escape goes from an open group or the mock updates to the list.
- Otherwise it does nothing: the desktop page, the phone list, the summary and the empty page. It
  does not reset the zoom; "Fit" does.

**Focus**

- Opening or switching a group, or opening the mock updates, moves focus to its title.
- Going back to the list moves focus to the row that was open.
- Finishing moves focus to the summary heading.
- Changing view, screen, the switch, the change boxes, zoom, Undo or Keep leaves focus on the control
  used (or the control that replaced it). Focus never lands on a hidden part.

### Pictures

- A new compare component shows two pictures at one scale in four views. Slider and overlay align
  both at the top left. The slider view has a split that starts in the middle and can be dragged,
  also with the arrow keys.
- At normal size one finger or the wheel scrolls the page. Pinch, or + and -, zooms only the
  pictures. Dragging moves a picture only when zoomed, and while zoomed a swipe on a picture pans it,
  until "Fit". All four views share one zoom and pan, and switching views keeps it. The zoom buttons
  are never disabled.
- The existing viewer's zoom and pan code cannot be used unchanged: it always stops the wheel from
  scrolling. The throwaway try-out showed one way (vertical touch panning allowed at normal size and
  off when zoomed; touch and Safari gesture events stopped; the wheel stopped only when zoomed or for
  a trackpad pinch). The build may differ if the behaviour holds.
- Change boxes are placed from the positions the check reads for each difference. A missing element
  is boxed on the side that has it.

### UI catalog and page command

- A short catalog file in the web app has one row per shared part, with a line on what it is for. The
  gallery examples attach to these rows.
- The shared folders (today the `ui` and `page` folders) decide what is in it. The parts in them, and
  any part used by two or more feature folders, move into the shared folders and get a row. The
  number that this moves is not measured. A test fails when a part of a shared folder has no row.
- A new command, `gx ui page <route>`, prints the parts inside one page, the frame around it (such as
  the app shell) and the parts in the frame. It saves nothing. It reads React Router pages written as
  route objects and as route tags, follows tsconfig references, and reads only files that the app
  entry reaches.
- It uses the project's own TypeScript, 7.1 or newer, through Node. For an older project it says so.
  When it cannot read a project, the Agent says so and reads the code.
- gx's web app moves to TypeScript `^7.1.2` first, in its own small ticket.
- It shows which parts exist, not their position or text, and mixes all states and devices.

### Skill text

- The design and prototype skills: mocks use app components, read the catalog and the page command,
  update the prototype branch before saving, use fixture data only, and check the state list twice.
- The ticket-writing skills: name the prototype branch, commit, files and components and the existing
  parts reused; save variants; chain tickets that share a state.
- The implement, verify, mock check and tracker skills: the check, repair and follow-on commands, the
  new finish rule and the removed single-difference questions.
- A new skill for the final-check Agent.
- A project with no catalog skips the catalog text. Shared mock guidance stays free of gx paths.
- The tests that pin the skill wording change in the same commit.

### Sample texts

No product code matches or parses a sample. A fake or a test may print one only as arbitrary text,
never asserted as the program's real wording. All texts below are samples and not final. The mock is
`$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`.

- states `review-list-phone`, `review-open-desktop`, `review-partial-desktop`,
  `review-answered-group-desktop`, `review-mock-update-desktop`, part `group-list`: "The model picker
  lost its Cancel and Switch buttons"
- same states, part `group-list`: "The \"is out\" card has an extra line about Settings"
- same states, part `group-list`: "The session model switcher has a different layout"
- same states, part `group-list`: "Mock updates (1)"
- state `review-finished-desktop`, part `review-summary`: the same three group titles
- states `review-group-phone`, `review-open-desktop`, `review-partial-desktop`,
  `review-answered-group-desktop`, parts `compare-tools` to `answers`: each open group's title and
  reason
- states `review-mock-update-desktop`, `review-finished-desktop`, part `mock-update`: the update title
  and its proof line
- every other state that shows one of these parts: the same texts
- states `review-screen-group-desktop`, `review-failed-screen-desktop`, `review-failed-screen-phone`:
  the group title and reason
- states `review-finished-desktop`, `review-finished-phone`, part `review-summary`: the fix ticket
  numbers
- states `remove-part-question-phone`, `remove-part-question-desktop`: the question, its text and the
  two answers

### Slices 3 and 4

- Slice 3 starts after Slices 1 and 2 are merged and Slice 1 is installed. It adds no product code
  for old mocks.
- One ticket of Slice 3 saves the stored review mock in the new form, with the slider's grip added,
  and checks all its screens against the built review page. Its open differences go to that epic's
  mock review.
- For each unfinished epic with an old mock, an Agent rebuilds the new screens on the current app with
  fixture data and saves them in the new form. The Person approves visible changes. The Agent then
  updates that epic's tickets, which also gives the epic its mock review ticket.
- Today the waiting ones are `gx:better-prs-impl-2`, `gx:better-prs-impl-3`,
  `gx:rebase-mid-implement-impl-2` and `gx:follow-up-priority-impl`, with three mock files.
- Each Person step of Slice 3 is a question card: approving rebuilt mocks (with a link to the mock),
  installing Slice 1, and queuing an epic.
- The Person queues `gx:rebase-mid-implement-impl-2` first. Slice 4 holds one check ticket and has an
  epic-level `blocked_by` on that epic, because a ticket can wait only for tickets of its own epic.
  After that epic completes, the check ticket reads its logs. It passes only if: the Agent asked no mock question while building (except the
  cases listed under "Follow-on tickets and pauses"); the Person got one grouped review (smaller later ones are fine); mock
  work caused no "finished with no commits" pause; and a fix that changed only the look started no new
  verify round. If one point fails, the other epics stay unqueued until the cause is fixed. gx does
  not hold them; the Person keeps them unqueued.
- Every problem the check ticket finds in the logs, one of the four points or not, goes with its
  evidence into one design draft (`gx designs drafts create`). The check files no follow-ups. With a
  failed point, the ticket then pauses with a question card. With all four points passed it finishes,
  and it creates no draft when it found no problem.

## Testing Decisions

A good test checks what a command prints or refuses, what a ticket or mock file holds afterwards, what
a page shows and does, and whether a finish or merge is accepted. It does not check helper functions.

Seams, highest first, with the reason:

1. The ticket commands against a temporary ticket store and git repo (check, add, repair, ask,
   `add --parent`, finish guard). This is the existing seam of the mock gate tests and covers most
   rules.
2. The server loop with the existing fake runner and agent: the mock review ticket from free to done,
   the merge hold, fix tickets, the second round. No lower seam sees the whole flow.
3. One screen check against a real headless browser and small self-contained HTML pages, as the
   capture tests do today. Only a browser can show that the settle rule, touch and opacity work. The
   fixture start is faked here.
4. Web unit tests of the review page and compare component, for rendering, counts, answers, Escape
   and focus.
5. Two Playwright flows, for what needs a real server and real layout.
6. The page command and the catalog test against small real TypeScript sources.
7. The skill text tests.

Prior art: the finish guard tests, the finish block tests of the iteration loop, the mock package
tests, the question and answer tests, the gallery registry test, the page header tests and the skill
text rule tests. Each test follows the repo's Go and web test rules and runs under the process cap.

**Defect pairs for the screen check** (real past defects). Each artifact is a self-contained HTML mock
and page, loaded in the same headless browser.

- Hover rules: a mock of the epic card saved with touch that keeps the app's hover media rules loses
  the "More actions" button in a mouse browser, and the old check reported no difference. Defective
  side: an opacity difference is reported. Fixed side (rules settled at capture): clean.
- Late data: the model picker read at y=8 or y=430 because its list arrived after it opened. The page
  delays one request. Defective side (measured on element count and height only): the two runs differ.
  Fixed side: both runs give the same result.
- Wrong page: three Codex dialog states that used a prototype-only URL flag passed with no dialog on
  screen. Defective side: the state fails and names the missing parts. Fixed side (the dialog is
  opened): the parts are compared.

**Stale branch defect pair** (save refusal). The artifact is a temporary git repo with a main branch
and a prototype branch, built from the model picker prototype that lacked the radius and width commits
of main. Defective side: the save exits 1 and says to update. Fixed side (branch updated): it exits 0.

## New e2e flows

New e2e flows: 2

1. **Mock review: answer and finish.** Fixture scenario `mock-review`. From the sidebar row and the
   epic page strip to the review page, on desktop and phone width: answer a group, switch to answer
   each screen, undo a mock update, reload and see the answers kept, finish, and see the summary and
   the new fix ticket. Web unit tests cannot cover the server round trip, the reload and the
   navigation.
2. **Mock review: zoom, pan and scroll.** Fixture scenario `mock-review`. At 390px with touch and at
   1280px: the wheel and a swipe scroll the page at normal size, + zooms all views, drag pans only
   when zoomed, the zoom survives a view switch, "Fit" returns scrolling. Web unit tests have no
   layout, scroll or touch.

## Verification

Keeping and saving mocks (stories 1 to 7)

- Flows: none.
- CLI: in a temporary project with the gx fixture, `gx mock save` on a branch that lacks a main commit
  touching the web source exits 1 and says to update, build and save again. With a main commit that
  touches only other files it exits 0. A state with no scenario, or with a size other than 390x844,
  744x1133 or 1280x800 and no reason, exits 1; with a reason it exits 0. The saved file holds, per
  state, scenario, page, size, both click lists, branch, commit and time, and no port or session id. A
  390px and a 744px state are captured with touch: the saved file holds no hover or pointer media
  feature, and `gx mock shot` in a mouse browser shows the touch look. A project without the gx
  fixture saves as before, with no scenario. A box scrolled inside the page keeps its scroll in the
  saved file, and a check of it against the same page reports no position difference, also with the
  whole page scrolled and a fixed part on it. A stored scrolled box with no match on the built page
  is reported as a difference. A row that loads because of the scroll is there when the page is
  measured. Mock lint accepts the restore script and refuses another script. At 744px or
  1280px a menu with an open submenu saves, with parts `menu` and `submenu`. At 390px an open menu
  saves with the part `menu`, and with a submenu open it saves with the part `submenu` and no `menu`.
  The stale branch defect pair passes. A scenario served by throwaway prototype code can be saved
  from.
- Skill text: the prototype skills say to update the branch before saving, to use fixture data only,
  to write a missing scenario on the prototype branch and to name the first ticket that copies it.
- New flows or scenarios to write: Go tests for each refusal, with a temporary git repo.

State list and ticket text (stories 8 to 11)

- Flows: none.
- CLI: the skill text tests pass and pin that the design skills list states before approval and
  compare the finished spec with the mock; that ticket creation asks only about unexplained
  differences and lost parts, and reports explained ones with links to both mocks; that each ticket
  names prototype branch, commit, files, components and reused parts; and that mocks use app
  components or define new standard ones.
- New flows or scenarios to write: skill text rule tests.

Later tickets' parts (story 12)

- Flows: none.
- CLI: `gx mock save` with a left-out part name writes a variant in which that part is absent, not
  hidden, with its part name and gx's hiding rule both absent. A save with a name that matches
  nothing, or a part that stays visible, fails and names it. A check for a ticket that does not build
  the part reports no difference for it. A check of the full state reports it when the build lacks
  it. The end check leaves out a part that only a later unfinished epic of the same design builds. A
  state that only a later part can reach is skipped for the earlier ticket.
- New flows or scenarios to write: Go tests with a two-ticket mock in a temporary store.

The screen check (stories 13 to 20)

- Flows: none.
- CLI: the check command on a ticket in a temporary store runs each listed state on a fresh fixture
  and writes a pass or a fail with its differences and two pictures. Running it twice gives the same
  results, with no difference from the fixture's repo path. A wrong click, a page that never settles,
  a page with none of its listed parts and a missing `playwright-cli` each fail with a message that
  names it, and the missing-tool message names the `agents.env` and `gx server install` fixes. A
  state that fails, an `alert` on the page included, leaves the other states' results in place, and
  stopping a check leaves no browser running it. One missing part on an opened page is a difference
  on that part, and the other parts are compared. The click list command replaces one state's build
  list, makes only its results stale and records who changed it. A `playwright-cli` that is only on
  an `agents.env` `PATH` row is found. After the
  build click list is corrected the state passes, and the other states' results stay fresh. A
  different wording inside `data-mock-sample` is no difference; a different colour there is one; a
  changed wrapper tag is none; an element at opacity 0 against one at opacity 1 is one. A hover
  highlight is a difference only in a state marked to show it. `gx tickets mock add --verdict pass` or
  `fail` on a web mock exits 1 and names the check command; with the terminal flag on a web mock it
  exits 1; on a terminal mock it works as before. `gx mock look` on a 390px state exits 1 and names the
  check command.
- New flows or scenarios to write: browser tests with self-contained HTML for the settle rule, touch,
  opacity and the three screen check defect pairs (hover rules, late data, wrong page); Go tests for
  the refusals.

Finishing, forks and questions (stories 21 to 27)

- Flows: run catalog flows 213, 214 and 215 (question cards and the answer page).
- CLI and server: `gx tickets set <addr> --iteration-status finished` with every listed state failed
  and unapproved exits 0; with one unchecked or stale state exits 1 and names it. A question block with
  a single-difference key exits 1 and says it waits for the mock review. A missing-mock and a
  premise-rejected question are accepted, and a `fork: chain` block exits 1. The first follow-on for open differences copies those
  states; a second in the same chain exits 1. A screen-check follow-on reported finished with no
  commits is done with no pause; with uncommitted changes it pauses. A repair that removes a part is
  refused until the Person answers "yes" from the web or the terminal. A verify ticket with a failed
  mock row finishes a clean round. A ticket with a state that fails to open cannot finish.
- Web: the "remove a part" card shows both pictures side by side and they zoom and pan; the other
  question cards look as before.
- New flows or scenarios to write: the question card pictures as web unit tests; the fixture scenario
  `mock-review` holds one open "remove a part" question.

Mock repair (stories 28 to 33)

- Flows: none.
- CLI: the repair command with a proof for every difference replaces one state, keeps the others and
  their results, removes the fixed differences' approvals and keeps the old state and both pictures. It
  exits 1 when: one difference has no proof; the commit is not on main, does not touch the web source,
  is not in the checked build's history, is already in the history of the state's stored commit or
  belongs to the epic being built; the cited card, map ticket
  or heading does not exist; a part of the state belongs to a later open ticket; the state changed
  after the compare; a part would be removed with no answer from the Person.
- New flows or scenarios to write: Go tests with a temporary git repo and ticket store.

The end of the epic (stories 34 to 44)

- Flows: new flow "Mock review: answer and finish".
- Server: an epic with a `## Mock check` ticket gets one mock review ticket, and a manual merge is
  refused while it is not done; auto merge and the retro do not happen. Code review and verify run
  without waiting for it. When all other tickets are done, gx checks every state. With no differences
  and no repairs the ticket is done and the epic merges. With differences the final-check Agent runs,
  and a difference it leaves out appears in a per-screen group with no recommendation. The ticket then
  pauses; the epic's sidebar row says "Needs you", the epic page shows the strip with "Review mocks",
  and one notification is sent when notifications are on. "Finish review" creates one fix ticket per
  "Fix the build" group (several for more than four states). A state with only kept differences is
  updated at once; a state that also has a fix difference is updated only after the fix. A fix reported
  as changing behaviour adds one verify ticket that also reviews its commits; a look-only fix adds
  none. After the fixes every state is checked again. Rejected screens that still differ, screens
  with a new difference (such as one a fix to a shared part broke) and new mock repairs give a next
  review with only those, grouped by the final-check Agent, again after each round of fixes. A kept
  difference does not return, and a kept difference whose built value changed does. Otherwise the
  epic merges. Retry re-runs the check and keeps matching answers. A finished,
  merged or archived epic with a `## Mock check` gets no review ticket. With the browser tool missing,
  a failed web build or a fixture that does not start, the ticket pauses once with the cause, with no
  groups. In a two-epic design, "Keep the build" in the first epic records approvals and leaves the
  state with later parts unchanged; the second epic's review updates it. A store written before this
  change migrates and reads.
- New flows or scenarios to write: fixture scenario `mock-review`; server tests with the fake agent for
  each step.

The review page (stories 45 to 60)

- Flows: new flows "Mock review: answer and finish" and "Mock review: zoom, pan and scroll".
- Web, on the fixture scenario `mock-review` at 390px and 1280px, and at 744px for the desktop layout,
  side by side first and the desktop Escape rule: list and open group; "All groups" on
  the phone; side by side, slider, overlay and blink, with side by side first on desktop and blink
  first on the phone; change boxes on and off; "★ recommended" on one answer and none on a per-screen
  group; the note box after a pick; "Answer each screen" with "Mixed", and switching it off clears
  mixed answers; no screen buttons or switch for a one-screen group; "Keep the build" disabled with its
  reason for a failed screen; "Undo update" and "Keep update"; a review with only mock updates; "Could
  not save" with "Try again" for the epic whose saves fail; "N left. Answers are kept." beside the
  disabled button, also with the phone keyboard open; the two answers stacked at 390px and 744px and
  side by side at 1280px; the summary and its line about the next check; the empty page; the ring, subtitle,
  finish row and epic card show the same count.
- Keyboard: Escape in the note box leaves the box; then on the phone returns to the list; on desktop,
  the list, the summary and the empty page it does nothing; with the sidebar drawer open it closes the
  drawer only. Focus goes to the group title on open and switch, to the row on return, and to the
  summary heading on finish.
- Terminal: the mock review ticket shows as waiting with a note to answer on the web.
- New flows or scenarios to write: fixture scenario `mock-review`; web unit tests for the above.

UI catalog and page command (stories 61 to 66)

- Flows: none.
- CLI: `gx ui page <route>` in the gx repo prints the parts of the page and names the app shell and its
  parts, saves no file, and runs on a React project that writes routes as tags. On a project with
  TypeScript older than 7.1 it exits 1 and says so. The catalog test fails when a part of a shared
  folder has no row and passes with it. The web type check, build and tests pass on TypeScript
  `^7.1.2`. The skill text tests pin that mock-drawing and ticket-writing Agents read the catalog and
  the command, and that tickets name the reused parts.
- New flows or scenarios to write: Go tests with small TypeScript projects; the catalog test.

Old mocks and proof (stories 67 to 70)

- Flows: none.
- CLI: for each unfinished epic with a mock, the check command opens every state (none fails for a
  missing scenario), and each ticket's mock check names the rebuilt states. The Person's approval of
  each visible change, the install and the queuing are answered cards.
  `gx:rebase-mid-implement-impl-2` is queued from the web Queue button. The proof epic does not start
  while that epic is unfinished, and after it completes its check ticket reads the logs: no mock question while building except a part removal, one grouped review
  (smaller later ones are fine), no "no commits" pause from mock work, no verify round for a look-only
  fix. `gx:better-prs-impl-2`, `gx:better-prs-impl-3` and `gx:follow-up-priority-impl` stay unqueued
  until this passes. Every problem found is in one design draft and no follow-up is filed; a failed
  point pauses the check ticket with a question card, and a check with no problem creates no draft.
- New flows or scenarios to write: none.

**Mock states**

All lines name the fixture scenario `mock-review` (see Further Notes). The file was saved from the
local branch `prototype/better-mocks2-review-look` at `b96657d35`.

- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `sidebar-phone`, 390, `mock-review`, parts: row-demo-bundle-epic
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `epic-page-phone`, 390, `mock-review`, parts: epic-review-card
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `epic-page-desktop`, 1280, `mock-review`, parts: row-demo-bundle-epic, epic-review-card
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-list-phone`, 390, `mock-review`, parts: progress, group-list, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-group-phone`, 390, `mock-review`, parts: progress, compare-tools, compare-panes, screens, switch, answers, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-open-desktop`, 1280, `mock-review`, parts: progress, group-list, compare-tools, compare-panes, screens, switch, answers, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-partial-desktop`, 1280, `mock-review`, parts: progress, group-list, compare-tools, compare-panes, screens, switch, answers, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-answered-group-desktop`, 1280, `mock-review`, parts: progress, group-list, compare-tools, compare-panes, screens, switch, answers, note, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-mock-update-desktop`, 1280, `mock-review`, parts: progress, group-list, mock-update, compare-tools, compare-panes, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-finished-desktop`, 1280, `mock-review`, parts: progress, review-summary, mock-update, compare-tools, compare-panes
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-switch-desktop`, 1280, `mock-review`, parts: group-list, screens, switch, answers
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-screen-group-desktop`, 1280, `mock-review`, parts: group-list, answers
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-failed-screen-desktop`, 1280, `mock-review`, parts: group-list, answers
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-slider-desktop`, 1280, `mock-review`, parts: compare-tools, compare-panes
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-overlay-desktop`, 1280, `mock-review`, parts: compare-tools, compare-panes
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-update-undone-desktop`, 1280, `mock-review`, parts: mock-update
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-second-desktop`, 1280, `mock-review`, parts: progress, group-list, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-updates-only-desktop`, 1280, `mock-review`, parts: progress, group-list, mock-update, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-save-failed-desktop`, 1280, `mock-review`, parts: answers, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-empty-desktop`, 1280, `mock-review`, parts: review-empty
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `remove-part-question-phone`, 390, `mock-review`, parts: question-pictures, answers
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `remove-part-question-desktop`, 1280, `mock-review`, parts: question-pictures, answers
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-open-ipad`, 744, `mock-review`, parts: progress, group-list, compare-tools, compare-panes, screens, switch, answers, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-mock-update-phone`, 390, `mock-review`, parts: progress, mock-update, compare-tools, compare-panes, finish-row
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-finished-phone`, 390, `mock-review`, parts: progress, review-summary, mock-update, compare-tools, compare-panes
- `$(gx tickets root)/better-mocks2/mocks/07-mock-review-look-v2.html`, `review-failed-screen-phone`, 390, `mock-review`, parts: answers, finish-row

## Slices

For reading only. gx's `slices:` list is the source.

- `better-mocks2-impl-1`, New mock check flow. Stories 1 to 10 and 12 to 60. Mock checks run without
  single questions and end in one web review.
- `better-mocks2-impl-2`, Shared parts catalog and page command. Stories 11 and 61 to 66. Agents can
  list the shared parts of a web app and the parts of one page.
- `better-mocks2-impl-3`, Rebuild old mocks. Stories 67 and 68. The waiting epics get mocks in the
  new form, and the new review page's screens are checked.
- `better-mocks2-impl-4`, Prove the new flow. Stories 69 and 70. The logs of one real epic show that
  the new flow works.

## Out of Scope

- Merge problems, such as a dirty feature worktree taken for a merge conflict. They are not caused by
  mocks and `gx:ready-follow-ups-6/18` plans the fix.
- Mock checks for projects without the gx fixture. They stay in the design `gx:mock-check-non-gx`.
- The four model picker screens that still fail: `gx:follow-ups/2322` holds that work.
- Moving the web gallery to Storybook: `gx:follow-ups/2426`.
- Terminal mock rules.
- A review screen in the terminal.
- Code in gx that reads old mocks.
- Upgrading TypeScript in other projects.

## Further Notes

### The stored review mock and its prototype

The stored mock is built from the app's own components at the standard sizes. Its source is the local
branch `prototype/better-mocks2-review-look` at `b96657d35`:

- `webui/src/prototype/mock-review/`: the review page, the compare viewer and the question pictures.
  `states.py` there builds `states.json`, the state list with each state's page and clicks.
- `testutil/gxfixture/catalog/mockreview.go` and `mockreviewpics/`: the `mock-review` scenario.
- `testutil/gxfixture/catalog/prototype_mockreview.go`: throwaway data for the prototype.
- `server/prototype_mockreview.go`: throwaway server code that serves the review data. No ticket
  copies it or the data file above.
- Small edits to `Choice` (a disabled state), `Question` (pictures and the `answers` part), `Switch`
  (a label), the epic page and the sidebar.

In the prototype, zoom is drawn and does nothing. The build does not take that.

The screens are checked in Slice 3, with the new flow. On the epic page only the review card and the
sidebar row are compared: the mock's epic page shows "Awaiting merge", and in the product an epic
with a waiting review cannot merge.

### Other notes

- Slice 1 owns the scroll fix (`gx:follow-ups/2448` and `2433`) and the submenu part name
  (`gx:follow-ups/2449`), which `gx:ready-follow-ups-6` also plans in its tickets 110 and 94. Before
  Slice 1's tickets are created, the Agent takes those fixes out of the two tickets and moves their
  written decisions and test seams into Slice 1's tickets. If `gx:ready-follow-ups-6` has started by
  then, Slice 1 builds on its result.
- When the epics are created, check how gx releases the proof epic of Slice 4, which makes no
  commits.
- `gx designs drafts create` has not been run from a ticket's Agent. The check ticket of Slice 4
  needs that to be allowed.

- This spec replaces these rules of the mock check gate spec: a fail blocks the finish until each
  difference is approved; hand-written pass and fail results; approval questions for one difference;
  the verify mock gate; results bound to the whole mock file.
- The glossary gains: mock state, part, screen check, mock repair, mock review and mock review ticket.
- A research estimate (2026-12-23) puts a 13-state mock at about two minutes of checking. No story
  rests on it.
- Not tried in research: the hover-rule change on other pages; a screen check run by the gx server
  process itself, with the comparison against the stored mock; a check on a cold Go cache; and, for
  left-out parts, the refusals for a visible part and an unmatched name, a whole popover,
  phone-width popovers, wrapped text and the review mock.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| How does the review ticket wait? | A new pause reason with "Review mocks" | "Needs you", pause cards, the terminal and ADR 0042 already work for pauses. |
| Who creates the review ticket? | gx, when a ticket gets a mock check and again before completion | A planner step can be forgotten, and then the epic would merge. |
| What does Retry do on it? | Runs the check again and keeps matching answers | Retry keeps its usual meaning. |
| Are review fix tickets children, and code-reviewed? | No parent link. Code review only when behaviour changed | A child of a paused ticket never runs. Look fixes are checked by gx again, and a behaviour change is reviewed by its verify ticket. |
| What if one state has both "Fix" and "Keep" differences? | Update the state only after the fix | Otherwise a build error becomes the approved look. |
| What about a screen that does not open? | Only "Fix the build" | gx has no picture to keep. |
| A group with more than four states? | Several chained fix tickets | Implement tickets keep the four-state cap. |
| Does gx build the web app before a check? | Yes, and installs dependencies from the lockfile | A stale build gives false results. |
| How is the repo path made stable safely? | Only for screen checks, which may wait for each other | A shared stable folder cannot serve two fixtures at once. |
| What may a stored page be? | A fixture page name or a stable route, never a port or session id | Ports and session ids change on every start. |
| What happens to `gx tickets mock add`? | Keeps `unchecked` and terminal; refuses web pass and fail | "Only gx records" without breaking terminal mocks. |
| Can a web mock be recorded as terminal? | No | It would skip gx's check. |
| Are results bound to the file or the state? | The state | One click fix or repair must not make every result stale. |
| `gx mock look` on a touch state? | Refused | The driven page has no touch, so its result would be wrong. |
| Do before-the-build approvals stay? | Yes, and they serve as repair proof | No decision removed them, and every change still shows in the review. |
| How is the one-follow-on rule enforced? | An explicit flag on `gx tickets add --parent`, refused the second time | A rule in skill text alone failed before. |
| Do verify agents still record mock rows? | Yes, with the check command; nothing gates on them | They may still look and repair. |
| Where do the new save rules apply? | Only projects with the gx fixture | The mock check work is gx only. |
| Where are pictures and answers kept? | The epic's folder in the ticket store | They survive worktrees and travel with the epic. |
| A group with one screen? | No screen buttons and no switch | There is nothing to choose. |
| A failed save? | Keep the pick, say "Could not save", count it unanswered | The count must show what is really saved. |
| Escape in the note box, and focus after finishing? | Leave the box only; focus the summary heading | Typed text is not lost, and focus is never on a hidden part. |
| A review link with nothing waiting? | An empty page that says so | An old link must not be blank. |
| Which extra mock states are needed? | Also slider, overlay, per-screen and failed-screen groups, empty page and the removal card | The spec asks for them and the mock lacks them. |
| How many new e2e flows? | Two | Only the server round trip and real layout need a browser. |
