# Slices with merge Delivery

Source: map `gx:multi-impl-slices`, map tickets 01 to 12. Milestone `slices` of the Initiative
`gx:multi-impl`.

## Problem Statement

A big spec becomes one big implementation epic. The Person gets one very large code review, the
branch lives for a long time, and it needs more rebases and conflict fixes. The median past
implementation epic changed 92 files, and conflict-fix tickets grow with epic size.

gx can already hold a Design with 2 or more Slices, but nothing creates the second one. Create-tickets
and publish write only `<design>-impl`.

## Solution

At create-tickets, the Agent splits a spec that is too big for one review into an ordered list of
Slices. The Person confirms or changes the split on one card in the design session. One publish call
writes every Slice epic with its own tickets, and blocks each later Slice by the one before it.

Each Slice starts from trunk and merges into trunk before the next one starts, whatever the project's
landing policy. Each Slice gets its own code review, verify of its own user stories, and Retro (when
Retros are on). A spec that fits one review stays one Slice, as today.

## User Stories

1. As a Person, I want a spec that is too big for one review to get a proposed split into Slices, so that each review stays small.
2. As a Person, I want a spec that fits one review to stay one Slice with no new question, so that a small Design works as it does today.
3. As the Design Agent, I want `gx tickets draft` to print the estimated code files and changed lines for the plan and for each Slice, so that I know when to split.
4. As a Person, I want `gx tickets draft` to refuse a Design plan over the limit that has neither a split nor a reason, so that a big epic never passes unnoticed.
5. As a Person, I want a Slice over the limit to carry a written reason, so that I can judge whether that review is acceptable.
6. As a Person, I want a wide mechanical change (a rename or a move of code) to get its own Slice even below the limit, so that it does not bury the other changes in a review.
7. As a Person, I want nothing else split below the limit, so that small work is not cut into many reviews.
8. As a Person promoting follow-ups with no spec, I want the batch to stay one epic with no size refusal, so that only a Design's spec splits.
9. As a Person using trunk between two Slices, I want nothing half-built to be visible, so that every state of trunk is safe.
10. As a Person, I want each Slice to depend only on earlier Slices, so that each one builds, passes checks and merges on its own.
11. As a Person, I want each user story to belong to exactly one Slice, the first where it fully works, so that no story is lost or counted twice.
12. As a Person, I want every Slice to complete at least one user story or be a pure refactor, so that each merge has a clear result.
13. As the Design Agent, I want to plan all tickets once and then group them into Slices along user stories, so that the split does not follow code layers.
14. As a Person, I want the Slices of a split named `<design>-impl-1`, `<design>-impl-2` and so on, skipping a taken number, so that the names are real when I read the split and a name never stops a split.
15. As a Person with a one-Slice Design, I want `<design>-impl` held by a live epic or a branch refused by `gx tickets draft` before any ticket body is written, saying what holds it, and a name used up by merged commits or an archived epic replaced by `<design>-impl-1`, so that no work is lost on a name.
16. As a Person, I want one card that shows every proposed Slice before any ticket body is written, so that I can judge the split before the costly writing.
17. As a Person, I want to answer "Use this split" or "Keep one Slice", with a note for other changes, so that confirming is one click.
18. As a Person, I want to be asked when the Agent keeps one Slice for a spec over the limit, with its reason, so that I accept the big review or ask for a split.
19. As a Person, I want the card again only when the number or order of Slices changes, a story moves, or a Slice newly goes over the limit, so that ticket edits ask nothing.
20. As a Person whose design session ended before I answered, I want the next run to show the card before any writer starts, so that a split is never used unconfirmed.
21. As gx, I want each entry of the Design's `slices:` list to hold a title, its user story numbers and one line on what it delivers, so that later steps know each Slice's part.
22. As a Person reading the spec, I want a `## Slices` section with the same facts, so that I can see the split next to the stories.
23. As a Person with a one-Slice Design, I want its `slices:` entry and spec unchanged from today, so that nothing new appears where there is no split.
24. As the Design Agent, I want one publish call to create every Slice epic, its tickets, its list entry and its blocker, so that I publish a split in one step.
25. As a Person, I want publish to check every Slice name before it creates anything, so that a name clash leaves no half-made split.
26. As the Design Agent, I want every `gx tickets publish` safe to run again, writing only what is missing, so that I recover from a crash without comparing epics by hand.
27. As an implement Agent, I want a ticket body that names a ticket of an earlier Slice to hold that ticket's full address, so that I never read the wrong ticket.
28. As a Person, I want the Slices opened only when each has its Summary and closing tickets, with the first Slice last, so that an interrupted publish still shows as unfinished.
29. As a Person, I want the design run to create only the first Slice's branch and to end by naming every Slice, so that I know what to queue.
30. As a Person, I want a later Slice to wait until the Slice before it is on trunk, even under `on-done`, and then to start from trunk, so that Slices never stack on unmerged work.
31. As a Person in a project with `pr` Delivery, I want each Slice to get its own pull request against trunk, the next one starting after I merge, so that a big spec splits there too.
32. As a Person, I want to queue the whole Design once and have the Slices run in order, so that I do not queue each one after the other merges.
33. As a Person, I want each Slice's code review to judge only that Slice's stories, so that later work is not reported as missing.
34. As a Person, I want each Slice's verify tickets to check only its own stories, so that verify never fails on work that is not built yet.
35. As a Person, I want a pure refactor Slice to get a code review and no verify ticket, so that gx does not verify behaviour that did not change.
36. As a verify Agent on a verify ticket with no story list (added by hand, or the `ensure-verify` stub) in a Slice, I want to find the Design's spec and that Slice's stories, so that I check the right part.
37. As a Person, I want each Slice closed like any epic, its Retro included when Retros are on, with no whole-spec check after the last Slice, so that closing a Slice costs what closing any epic costs.
38. As a Person watching the Design page, I want the ticket-writing list to mark published tickets of every Slice and link each one to its Slice, so that I can open the right epic.
39. As an Agent reading the bundled skills and prompts, I want "slice" to mean only the domain Slice, so that I do not confuse a ticket with a Slice.
40. As the Person at the Gate of this Milestone, I want a written rule for what counts against Assumption A1 and when to judge it, so that the Gate decides on evidence.

## Implementation Decisions

### Size estimate and limit

- The limit is 50 estimated changed code files. Tests, docs and generated files do not count.
- The estimate is 2.3 times the planned `implement` tickets. Above 50 is over the limit, so 22 `implement` tickets are already over. Other ticket types are not counted.
- gx also shows an estimate of changed lines, 260 per planned `implement` ticket. Lines never decide anything.
- The limit is one fixed value for all projects. There is no project setting and no config key.
- The limit applies to the whole plan and to each Slice of a split. It applies only to a Design's plan. A draft with no Design is not checked.

### Draft plan with Slices

- The draft plan can group its tickets into an ordered list of Slices, in a top-level `slices:` list. Each Slice has `title`, `delivers` (one line), `tickets` (their slugs), and either `stories` (user story numbers, as strings) or `refactor: true` for a pure refactor. A Slice over the limit also has `reason`. A plan over the limit with one Slice has a top-level `no_split_reason`.
- The draft manifest records the same facts and each Slice's epic name, so publish reads one manifest.
- `gx tickets draft` reads the user stories from the Design's spec in the checkout it runs in. A story with a letter suffix (such as `36a`) is a story of its own.
- `gx tickets draft` refuses, before it writes any file:
  - a Design plan over the limit with neither a split nor a reason;
  - a Slice over the limit with no reason;
  - a split where a ticket is blocked by a ticket of a later Slice;
  - a split where a user story is in no Slice or in two;
  - a Slice with no story that is not marked as a pure refactor, and a marked one that lists a story.
- It prints each Slice's name, ticket count, estimated code files and estimated lines.
- `gx tickets draft` keeps a copy of the plan file next to the manifest, so that a later run can regroup the Slices after the session's own files are gone. `draft` and `draft resume` print its path as `plan: <path>`.
- A plan with no split behaves as today.

### Slice rules

These are rules for the Agent, in the `gx-to-tickets` skill. gx checks only the ones listed under "Draft plan with Slices".

- The Agent plans all tickets once, as today, then groups them into Slices along user stories. It keeps the order of ticket blockers and the limit. It does not split by code area.
- Every state of trunk is safe. Code for a later Slice may be on trunk, but nothing leads to it. A button, menu entry or command arrives in the Slice that makes it work. There are no feature flags.
- A Slice may show nothing on screen. It may be backend only, and is then verified with HTTP requests or commands. It may be a pure refactor.
- Each user story belongs to the first Slice where it fully works. Earlier Slices may build parts of it. The Agent joins a Slice that completes no story and is no pure refactor into the next one.
- A wide mechanical change gets its own Slice, even when the spec is below the limit, and goes before the Slices that build on it. It counts as a pure refactor. A Slice that is only such a change may be over the limit, with that as its reason.
- A wide change done in steps (add the new form, move the callers, delete the old form) stays in one Slice, so trunk never holds both forms.
- Nothing else is split below the limit.

### Slice names

- A one-Slice Design's Slice is `<design>-impl`, as today. When a live epic, a branch or an unfinished promote holds that name, `gx tickets draft` refuses before it writes any file, even when another cause holds the name too. It says what holds the name and suggests no other name. The Person or the Agent frees the name.
- When only merged commits on trunk or an archived epic hold `<design>-impl`, nobody can free it. The one Slice then takes `<design>-impl-1`, skipping taken numbers as a split does. Publish adds its `slices:` entry, which holds only epic and branch, as for any one-Slice Design. The check when a Design is created does not change.
- The Slices of a split are `<design>-impl-1`, `-impl-2` and so on. gx builds the names at draft time and skips a taken number, the first Slice's too. The Agent picks nothing. A split creates no `<design>-impl` epic.
- A numbered name is taken by the same rule as for every new epic, and also when the branch it would get already exists. The two branch names differ when the Design's branch differs from its name.
- A Slice's branch is the Design's branch plus the same suffix. The `slices:` list stores epic and branch, and holds the order. A name never changes because the order changes.
- A Slice that this Design's own earlier publish run created keeps its name: it is not "taken" for a repeat publish or for a new `draft`. When the name of a Slice not yet created was taken between draft and publish, publish refuses, suggests no other name, and the Agent drafts again. Only Slices not yet created can get a new number.
- `<project:design>-impl` stays the address that `draft`, `draft confirm-split`, `draft resume` and `publish` take, before and after publish, whatever the Slices are named.
- Nothing finds the first Slice by the name `<design>-impl`. After publish, gx and the skills read it from the `slices:` list. Before publish, gx reads the planned names from the draft manifest, the ticket hand-in included.
- So an empty list stands for the Slices the draft manifest plans, with their branches (the Design's branch plus the same suffix). It stands for `<design>-impl` only when there is no manifest or the manifest plans no Slice name. One shared lookup answers this for every reader of an empty list, such as the after-Branch check (and with it the design worktree and its cleanup), hold, auto-queue and the Initiative view.
- An epic named `<design>-impl` that no list holds belongs to the Design only when the Design's list is empty and its draft manifest plans no other name for the first Slice. This holds for every reader of that link, such as hold, the Initiative back-link, `gx tickets epic add` and `gx tickets validate`. `validate` reports a first Slice missing from the list only in that case. Existing Migration steps keep their frozen name rule.
- Archive and unarchive keep their rename of a name pair. When the Design must take a free name, they rename a listed epic named `<design>-impl` with it, to `<new design>-impl`. This is a naming rule and does not find the first Slice. A numbered Slice has no pair. It keeps its name, is renamed alone only when its own name is taken, and its entry keeps its branch.

### Split card

- After `gx tickets draft` and before any writer starts or any body is written, the design session prints one `gx-question` round. It works the same on Claude and Codex. There is no new page.
- For each Slice the card shows its epic name, title, one-line goal, what the user sees once it merges, its user stories by name, its ticket titles, the estimated code files and lines, and the reason when it is over the limit.
- The answers are "Use this split" and "Keep one Slice". Any other change goes in the card's free-text note. On a change, the Agent regroups in the same run, runs `draft` again and shows the card again.
- When the spec is over the limit and the Agent keeps one Slice, a card shows the reason, and the session waits until the Person accepts it or asks for a split.
- "Keep one Slice" on a spec over the limit counts as the reason `draft` needs. No second card follows.
- A spec that fits one review, with no wide mechanical change, gets no card.
- After the Person confirms, the card comes back only when the number or order of Slices changes, a story moves to another Slice, or a Slice newly goes over the limit.
- After the Person confirms, the Agent runs `gx tickets draft confirm-split <project:epic>`, which records the confirmed split with the draft files. `draft` and `draft resume` print `split card: needed` or `split card: not needed`, so the Agent does not compare splits itself.
- The existing create-tickets quiz keeps its place and triggers. It asks about tickets, and the split card asks about Slices.

### Split record

- Publish writes each Slice's title, user story numbers (or the pure refactor mark) and one line into its entry of the Design's `slices:` list. gx uses only this record.
- The Agent adds a `## Slices` section to the spec with the same facts, keyed by epic name, and commits it before the Branch step. It is for reading only. No gx code and no agent rule treats it as the source.
- All Slices share the Design's one spec file.
- A one-Slice Design gets no title, stories or line on its entry and no `## Slices` section. An entry without them covers the whole spec.
- The new entry fields are a schema change, so they need a new named Migration step. Existing entries need no data change.

### Publish

- One `gx tickets publish <project:design-impl>` call with the one manifest publishes every Slice.
- All checks, every Slice name included, run for every Slice before anything is created.
- In list order, publish creates each Slice epic as `draft`, writes its tickets, appends its entry to the `slices:` list and sets the epic-level `blocked_by` of each later Slice to the one before it. Ticket numbers start at 01 in each Slice.
- A ticket blocker that points at a ticket of an earlier Slice is dropped. The epic blocker covers the order.
- A `{{slug}}` reference to a ticket of an earlier Slice becomes that ticket's full address.
- The planning checks (claim lint and unordered references) treat every ticket of an earlier Slice as coming first. The file overlap check looks inside one Slice, because tickets of different Slices never run together.
- `--dry-run` and the output table show every Slice's tickets with their full addresses.
- Creating the first Slice of the list, whatever its name, stamps the Design's completion (time, tokens and cost), as creating `<design>-impl` does today.
- A run that fails still removes what that run wrote, the `slices:` entries it added included, whatever the epic names.

### Publish again

- Every publish is safe to run again: split Designs, one-Slice Designs and follow-up batches with no Design. Today a repeat is refused by the file overlap check when tickets name files, and duplicates tickets otherwise.
- A repeat run writes only what is missing: an epic, a list entry, an epic blocker, a ticket, the opening of tickets a killed run left as `draft`, and the closing of promoted follow-ups. A follow-up that this publish already promoted is accepted, not refused.
- gx records which ticket came from which manifest entry, and whether publish opened it, in a file next to the manifest. It adds no ticket field, so it needs no Migration step. The record holds after a killed run, and tells a ticket that publish never opened from one a Person set to `draft` later.
- Before any check, gx works out from that record which entries are already written. Such an entry is skipped, even when its ticket's body, status or place changed since. An entry added to the manifest later is missing.
- An entry whose recorded ticket was deleted counts as written. Publish does not write it again and prints it as `deleted, skipped`. A failed run that removes its own tickets removes their records too, so the next run writes them.
- Every pre-write check (file overlap, body checks, hand-ins, unordered references, claim lint, follow-up sources, epic names) judges only the missing tickets. Written tickets count as existing tickets of their epic, never as new ones.
- A missing ticket's blocker or `{{slug}}` that names a written entry resolves to that ticket's real number or address. The file overlap check then sees the two as chained.
- When a missing ticket's blocker or `{{slug}}` names an entry whose ticket was deleted, publish refuses and names both.
- A repeat run needs no `--allow-` flag that the first run did not need. With nothing missing it exits 0, writes nothing and prints the table with the existing addresses. `--dry-run` shows the existing addresses too.
- A different manifest published into an existing epic adds its tickets, as today.

### Opening, Branch and run end

- For each Slice the Agent writes the Summary and runs `ensure-code-review`, and `ensure-verify` unless the Slice has no user-visible behaviour. Then it opens the Slices, the later ones first and the first Slice last.
- The "Published but not opened" resume in `gx-to-tickets` becomes: run publish again, then do the steps that are left for each Slice, the `## Slices` section included. It no longer says that a second publish duplicates tickets, and no longer asks the Agent to check the epic first. The existing skip rules for `verify-plan` and `ensure-verify` stay: no user-visible behaviour, and a batch with no spec.
- The Branch step creates only the first Slice's branch, with the design branch merged. A split Design starts it from trunk, and publish sets no `base:` on any Slice.
- No step of `gx-design` finds a Slice by the name `<epic>-impl`. Steps 7 to 9 take the first Slice's epic and branch from the `slices:` list. Step 1's After Branch check looks for the stored branch of each entry, and with an empty list for the branches the empty-list rule under "Slice names" gives. The `design_step` text at the top of `gx-design` and in `gx-tracker-epics.md` names "the first Slice's branch", not `<epic>-impl`.
- A split Design never asks which branch to start from. When its first Slice needs another unmerged epic (it sets `base:` or is blocked by that epic), the Branch step asks the Person to merge that epic first, then creates the branch from trunk. A one-Slice Design keeps today's question.
- gx creates a later Slice's branch from the current trunk when its first ticket starts.
- The run-end line names every Slice epic in list order.
- Auto-queue, Design Ready, hold, archive and the Epic card already handle several listed Slices. The only change for them is the empty-list rule under "Slice names".

### Release and base rule

- When the blocked epic is a Slice of a split (a Design that lists 2 or more Slices), every epic that blocks it releases it only once merged into trunk, an earlier Slice and an epic outside the Design alike. This holds under `on-done` and for any `auto_merge` setting. The stored `blocked_by` alone is not enough. So a Slice never stacks on unmerged work. An explicit `base:` still wins.
- The rule lives in the one blocker release check that every reader uses (queue hold, ticket launch, the blocked state shown), not in each caller.
- The later Slice's base is then trunk.
- Under `pr` Delivery each Slice gets its own pull request against trunk, and the next Slice starts after gx sees that pull request merged, or the Person uses Mark as merged.
- With no pull request, the held Slice shows today's "Waiting on <earlier Slice>", and the Merge button on the earlier Slice's web page releases it. There is no new screen.
- A finished Slice that the Person merges with plain git also releases the next one. gx notices such a merge because another epic with open tickets waits on that Slice. This uses today's hand-merge check.
- When the blocked epic is not a Slice of a split, its blockers behave as today.

### Closing tickets per Slice

- Each Slice has its own code-review ticket. Its diff against trunk shows only that Slice.
- `gx tickets review-bundle` puts the Slice's story list, from the `slices:` list, into the files it prepares for the reviewers.
- The `gx-code-review` skill says: only the Slice's own stories must be complete. A later Slice's stories are never "missing". Early parts built for them are allowed when nothing leads to them. A pure refactor Slice is judged against its tickets and its one line.
- `gx tickets verify-plan` runs once per Slice with that Slice's story numbers and refuses a story of another Slice. It finds the spec of a planned later Slice before publish, from the draft manifest. It accepts lettered story numbers. A run for one Slice replaces only that Slice's verify entries, and verify entry names are unique across the manifest.
- A pure refactor Slice gets no verify ticket.
- Verify part and lone tickets from `verify-plan` list their stories. A verify ticket with no story list (added by hand, or the `ensure-verify` stub) does not. The `gx-verify-epic` skill says that such a ticket on a Slice reads the Design's spec and judges only the Slice's own stories, taken from the `slices:` list. The new command `gx tickets slices show <project:epic>` prints a Slice's title and story numbers. A collect ticket checks nothing and needs no list.
- gx files a Retro for each Slice on its own by the same rule as for every epic: when Retros (evolve) are on for the project. They are off by default. A Person can still file one by hand with `gx evolve run`, as for any epic. No step checks the whole spec after the last Slice.

### Design page ticket-writing list

- The list marks a ticket as published when any Slice of the Design holds it.
- The Design page takes those Slices from the shared lookup under "Slice names", not from the name `<design>-impl`. This holds for a one-Slice Design whose Slice is `<design>-impl-1` too.
- In a Design with 2 or more Slices, each published row has a link, named after its Slice epic, that opens that Slice. The list is not grouped by Slice. A one-Slice Design looks as it does today.

### Slice wording in skills

- The judge prompt that gx ships with its skills ("Each part is a complete slice") says "tracer-bullet ticket" too.
- In `gx-to-tickets`, "vertical slice", and "slice" where it means a ticket, become "tracer-bullet ticket".
- The same cleanup applies to `gx-tdd` ("work in vertical slices") and to the `gx-design` line that calls a Milestone "a vertical slice".
- `gx-wayfinder` also drops its two loose uses ("slices of a build", "pre-slice").
- The `GLOSSARY.md` entries that name the first Slice (Design branch, Design Ready, Recently finished) stay. Design branch gives both forms, `<map>-impl` and a numbered one such as `<map>-impl-1`.

## Testing Decisions

A good test checks what a Person or an Agent can see: command output and exit codes, files in the
ticket store, git branches, the HTTP wire and the page. It does not check internal types.

- **The `gx tickets` commands against a temporary ticket store and git repo.** This is the main seam, for `draft`, `verify-plan`, `publish` and `review-bundle`. It is the highest point that covers planning and publishing, and these commands already have tests of this kind. A killed publish is simulated with the existing injected file writer.
- **The blocker release and base rules, through the tickets package.** The existing tests of blockers and base derivation build epics by hand and can cover every landing policy without a server. The launch of a later Slice from trunk uses the existing scheduler base tests.
- **The epic detail wire and one Playwright flow** for the ticket-writing list, using the existing ticket-writers scenario with a new split shape.
- **Skill text tests** for the new skill rules and the wording cleanup, as the existing skill text tests do. The `gx-to-tickets` files have size limits that these tests hold.
- **The schema snapshot guard** for the Migration step.

## Verification

### Size and split proposal (stories 1 to 8)

Surfaces: the `gx tickets draft` command and the `gx-to-tickets` skill text. New scenario to write:
`split-design`.

Setup (`split-design`): a temporary gx server and repo holding the Design `demo:big` at Create
tickets, its spec with user stories 1 to 4 on the design branch, and a draft plan file of 30
`implement` tickets in two Slices of 15 (stories 1 and 2, then 3 and 4). The whole plan is over the
limit and neither Slice is.

- CLI, story 1, 3: in the split-design setup, run `gx tickets draft demo:big-impl --plan <plan>`. Exit 0. The output names `big-impl-1` and `big-impl-2`, each with its ticket count, estimated code files (2.3 per implement ticket) and estimated lines (260 per implement ticket).
- CLI, story 4: change the plan to one Slice of 22 implement tickets with no reason. `draft` exits non-zero, names the limit, and writes no manifest or body file. With 21 tickets it exits 0. With 22 tickets and a reason it exits 0.
- CLI, story 5: a two-Slice plan whose first Slice has 22 implement tickets and no reason is refused. With a reason it passes.
- CLI, story 2: a plan of 3 implement tickets with no Slices drafts as today.
- CLI, story 8: a 22-ticket plan for an epic with no Design, run with `--manifest`, exits 0.
- Skill quote, stories 1, 2, 6, 7: quote the `gx-to-tickets` rules for proposing a split over the limit, giving a wide mechanical change its own Slice, and splitting nothing else below the limit.

### Slice rules (stories 9 to 13)

Surfaces: the `gx tickets draft` command and the `gx-to-tickets` skill text. New scenario to write:
`split-design`.

Setup (`split-design`): a temporary gx server and repo holding the Design `demo:big` at Create
tickets, its spec with user stories 1 to 4 on the design branch, and a draft plan file of 30
`implement` tickets in two Slices of 15 (stories 1 and 2, then 3 and 4). The whole plan is over the
limit and neither Slice is.

- CLI, story 10: in the split-design setup, make a ticket of the first Slice blocked by a ticket of the second. `gx tickets draft demo:big-impl --plan <plan>` exits non-zero and names both tickets.
- CLI, story 11: leave story 3 out of every Slice, then put story 1 in both. Each run exits non-zero and names the story.
- CLI, story 12: give the second Slice no story. `draft` exits non-zero. Mark it as a pure refactor and move stories 3 and 4 to the first Slice, and it exits 0.
- Skill quote, stories 9, 13: quote the rules that nothing half-built is visible on trunk, that tickets are planned once and grouped along stories, and that the split does not follow code areas.

### Slice names (stories 14, 15)

Surfaces: the `gx tickets draft` and `gx tickets publish` commands. New scenario to write:
`split-design`.

Setup (`split-design`): a temporary gx server and repo holding the Design `demo:big` at Create
tickets, its spec with user stories 1 to 4 on the design branch, and a draft plan file of 30
`implement` tickets in two Slices of 15 (stories 1 and 2, then 3 and 4). The whole plan is over the
limit and neither Slice is.

- CLI, story 14: in the split-design setup, create a git branch `big-impl-1` in the repo, then run `gx tickets draft demo:big-impl --plan <plan>`. The Slices are named `big-impl-2` and `big-impl-3`.
- CLI, story 14: in a fresh split-design setup, set `branch_name: big-two` in the `ticket.md` of `demo:big` and create a git branch `big-two-impl-1`, then draft the split plan. The Slices are named `big-impl-2` and `big-impl-3`.
- CLI, story 15: in a fresh split-design setup, create a branch `big-impl`, then draft a plan of 3 implement tickets with no Slices. `draft` exits non-zero, names the branch, suggests no other name and writes no manifest or body file. The split-design plan still drafts with exit 0.
- CLI, story 15: in a fresh split-design setup, commit to trunk with the trailer `Ralph-Loop-Ticket: demo:big-impl/01-old`, then draft a plan of 3 implement tickets with no Slices. It exits 0 and names the Slice `big-impl-1`. Hand in the bodies and run `gx tickets publish demo:big-impl`. The epic `big-impl-1` exists, there is no `big-impl` epic, the `slices:` list of `demo:big` holds only epic and branch for `big-impl-1`, and `demo:big` has `completed_at`.
- CLI, story 15: in a fresh split-design setup, draft a plan of 3 implement tickets with no Slices, hand in the bodies, then create a branch `big-impl` and publish. It exits non-zero, names the branch, and the output suggests no other name.
- Go tests, story 15: an archived epic `big-impl` with no branch gives the name `big-impl-1`. With a branch of that name too, `draft` refuses.
- Go tests, story 14: with a split listed or planned, an epic `big-impl` is not linked to the Design `big` (Slice lookup, hold, Initiative back-link, `gx tickets epic add`). A failed split publish leaves the `slices:` list as it was before the run.
- CLI, story 14: in a fresh split-design setup, create a git branch `big-impl`, draft the split plan, then run `gx designs worktree demo:big --json`. `after_branch` is false and `path` is the design worktree.
- Go tests, story 14: `gx tickets validate` reports no problem for a Design that lists only `big-impl-1` while an epic `big-impl` is in the same store, live or archived.
- Go tests, story 14: archive a finished split Design whose name is already taken in the archive. The Design gets a new name, `big-impl-1` and `big-impl-2` keep their names and stored branches, and unarchive restores the Design with both Slices. The existing test of the `<design>` and `<design>-impl` pair rename still passes.

### Split card (stories 16 to 20)

Surfaces: the `gx-to-tickets` and `gx-design` skill text, the `gx tickets draft` command and the
design session's question card. New scenario to write: `split-design`.

Setup (`split-design`): a temporary gx server and repo holding the Design `demo:big` at Create
tickets, its spec with user stories 1 to 4 on the design branch, and a draft plan file of 30
`implement` tickets in two Slices of 15 (stories 1 and 2, then 3 and 4). The whole plan is over the
limit and neither Slice is.

- Skill quote, stories 16, 17, 18: quote the rules for when the card is printed (after `draft`, before writers), what it shows per Slice, the answers "Use this split" and "Keep one Slice", the free-text note, and the card for one Slice over the limit.
- CLI, story 19: in the split-design setup, draft, run `gx tickets draft confirm-split demo:big-impl`, change a ticket title and draft again. The output has `split card: not needed`. Move story 2 to the second Slice and draft again. The output has `split card: needed`.
- CLI, story 20: draft without running `confirm-split`, then run `gx tickets draft resume demo:big-impl`. The output has `split card: needed`, and a `plan:` line whose file exists and holds the drafted plan.
- The card itself is an ordinary `gx-question` round, which existing question card flows cover. No new web flow.

### Split record (stories 21 to 23)

Surfaces: the `gx tickets publish` command, the Design's `ticket.md` and the `gx-to-tickets` skill
text. New scenario to write: `split-design`.

Setup (`split-design`): a temporary gx server and repo holding the Design `demo:big` at Create
tickets, its spec with user stories 1 to 4 on the design branch, and a draft plan file of 30
`implement` tickets in two Slices of 15 (stories 1 and 2, then 3 and 4). The whole plan is over the
limit and neither Slice is.

- CLI, story 21: in the split-design setup, draft, hand in the bodies and publish. The `slices:` list of `demo:big` holds two entries in order, each with epic, branch, title, story numbers and the one line. `gx tickets validate` on the project passes.
- Skill quote, story 22: quote the rule to write the `## Slices` section keyed by epic name and commit it before the Branch step.
- CLI, story 23: publish a one-Slice plan for a Design. Its entry holds only epic and branch.

### Publish (stories 24 to 28)

Surfaces: the `gx tickets publish` command, the ticket store and the `gx-to-tickets` skill text. New
scenario to write: `split-design`.

Setup (`split-design`): a temporary gx server and repo holding the Design `demo:big` at Create
tickets, its spec with user stories 1 to 4 on the design branch, and a draft plan file of 30
`implement` tickets in two Slices of 15 (stories 1 and 2, then 3 and 4). The whole plan is over the
limit and neither Slice is.

- CLI, story 24: in the split-design setup, draft, hand in the bodies and run `gx tickets publish demo:big-impl`. Exit 0. `big-impl-1` and `big-impl-2` exist as `draft`, each with its own tickets numbered from 01, `big-impl-2` is blocked by `big-impl-1`, and there is no `big-impl` epic. The `ticket.md` of `demo:big` has `completed_at`, and `gx server epics --json` lists it as finished.
- CLI, story 25: before publishing, create the epic name `big-impl-2`. Publish exits non-zero and neither Slice epic of this Design is created.
- CLI, story 26: give two chained implement tickets of one Slice the same file under "Where to look". Publish, then run the same command again with no flag. It exits 0, prints the same addresses and the ticket files do not change in number. Delete the later of those two ticket files and run again. It exits 0, writes nothing and prints that entry as `deleted, skipped`. Add a new entry to the manifest, blocked by the earlier ticket, and run again. Only that ticket is written, blocked by the earlier ticket's real number. Add another entry blocked by the deleted one and run again. It exits non-zero and names both. Remove that entry. Then publish a manifest of two implement tickets that each name a file into an epic with no Design, and run the same publish again. The epic holds two tickets and the second run exits 0.
- Go tests, story 26: run the publish tests that stop a run between Slices and between the draft write and the open write (with file-naming ticket bodies), one with a promoted follow-up, and one where a Person set a published ticket to `draft`. Each repeat run finishes with no duplicate and no overlap refusal, and leaves the Person's `draft` ticket as it is.
- Go tests, story 26: stop a split publish after `big-impl-1` is created, create a branch `big-impl-2`, draft again and publish. The first Slice stays `big-impl-1` with no duplicate ticket, and the second is `big-impl-3`.
- CLI, story 27: let a body of the second Slice name a ticket of the first with `{{slug}}`, and block it on that ticket. After publish the body holds the full address and the ticket has no blocker in another Slice.
- Skill quote, story 28: quote the opening order (Summary and closing tickets for every Slice, then open, the first Slice last) and the resume rule that runs publish again and keeps the verify skip rules. Show that the skill no longer says a second publish duplicates tickets.

### Branch and run end (story 29)

Surfaces: the `gx-design` skill text.

- Skill quote: quote the Branch step (only the first Slice's branch, from trunk, with the design branch merged), its rule that a split Design waits for a needed epic to merge and a one-Slice Design keeps today's question, that steps 7 to 9 take the first Slice from the `slices:` list, step 1's After Branch check with its empty-list rule, step 9 and the run-end example that names every Slice. Show that no step of `gx-design` finds a Slice by the name `<epic>-impl`.

### Order and landing (stories 30 to 32)

Surfaces: the blocker release rule, the scheduler, the Queue and the Epics page. Existing scenario:
`two-slice`.

- Go tests, story 30: run the tickets package tests of the release and base rules. Under `on-done`, `on-landed` and each `auto_merge` setting, a completed but unmerged earlier Slice holds the later one, and once merged the later Slice's base is trunk. A blocker outside the Design also holds a Slice of a split until merged, under every policy. The blockers of an epic that is no Slice of a split behave as before.
- Go tests, story 30: run the server's hand-merge tests. With auto-ff-merge off, a finished earlier Slice merged with plain git is stamped merged and releases the later Slice.
- Go tests, story 30: with auto-ff-merge off, `POST /v1/epics/merge` (the web Merge button) on a finished earlier Slice releases the later one.
- Go tests, story 31: run the scheduler base tests and the pull request flow tests. Under `pr` Delivery the later Slice is held until the earlier pull request is merged, and its branch starts from the fetched trunk.
- Server verb check, story 30: on the `two-slice` scenario, `gx server epics detail demo:two-part-2 --json` shows the second Slice blocked while the first is unmerged.
- Go tests, story 32: run the auto-queue tests. A Design with two Slices queues both in blocker order.

### Closing tickets (stories 33 to 37)

Surfaces: the `gx tickets verify-plan` and `gx tickets review-bundle` commands, and the
`gx-code-review`, `gx-verify-epic` and `gx-to-tickets` skill text. New scenario to write:
`split-design`.

Setup (`split-design`): a temporary gx server and repo holding the Design `demo:big` at Create
tickets, its spec with user stories 1 to 4 on the design branch, and a draft plan file of 30
`implement` tickets in two Slices of 15 (stories 1 and 2, then 3 and 4). The whole plan is over the
limit and neither Slice is.

- CLI, story 34: in the split-design setup, run `gx tickets verify-plan` for `demo:big-impl-1` with stories 1 and 2, then for `demo:big-impl-2` with stories 3 and 4, both on the draft manifest and before publish. Both exit 0, and the manifest holds verify entries for both Slices with unique names. A plan for `big-impl-2` that lists story 1 is refused.
- CLI, story 33: publish, then run `gx tickets review-bundle` for the second Slice. The prepared files list stories 3 and 4 as the Slice's own stories.
- Skill quote, story 33: quote the rule that only the Slice's own stories must be complete.
- Skill quote, story 35: quote the rule that a pure refactor Slice gets no verify ticket.
- Skill quote, story 36: quote how a verify ticket with no story list (hand-added or the `ensure-verify` stub) finds the spec and the Slice's stories.
- CLI, story 36: after publish, run `gx tickets slices show demo:big-impl-2`. It prints stories 3 and 4.
- Skill quote, story 37: quote that no step checks the whole spec after the last Slice. Go tests: the existing Retro tests pass, with Retros on and off.

### Design page ticket list (story 38)

Surfaces: the web Design page. Flows to run: 242 (Ticket writers' status), 243
(Ticket writers that failed, wait or run on Codex) and 244 (Resume a Design at Create tickets). New
scenario to write: a `split` shape of `ticket-writers`, a Design published as two Slices. New flow to
write: on that shape, at 1440px and 390px, every row reads published, the totals count both Slices,
each row's Slice link opens its own Slice, the list has no group headings, and there is no sideways
scroll. On the `published` shape, no row has a Slice link.

Go tests, story 38: the epic detail of a Design whose one listed Slice is `big-impl-1` marks every
drafted ticket of that Slice as published.

### Skill wording (story 39)

Surfaces: the bundled skill text and the judge prompt.

- CLI: `rg -i "vertical.slice|complete slice" skills -g '!skilltext'` finds nothing.
- Skill quote: quote every remaining use of "slice" in `gx-to-tickets`, `gx-tdd`, `gx-wayfinder` and `gx-design` and show that each means the domain Slice.

### Gate rule (story 40)

Surfaces: this spec only. Skill quote: quote the "Gate for Assumption A1" and "Gate for Assumption
A2" notes under Further Notes. There is no product behaviour to run.

## Out of Scope

- Pages that link to every Slice, and a command that changes the order of Slices: deferred to Milestone `slice-pages`.
- Squash before merge and the pull request chain with stacked branches: deferred to Milestones `squash` and `pr-chain`.
- Moving tickets between Slices, or adding or joining Slices, after publish. The Person edits tickets by hand.
- Splitting a Design that is already published as one Slice. Only create-tickets splits.
- Splitting a batch of follow-ups.
- A rebase or conflict counter in gx.
- A chart of rebase and conflict-fix tickets for split Designs: deferred, not placed in a Milestone yet.
- Refreshing a later Slice's tickets after earlier Slices change trunk, and passing notes from one Slice to the next. The implement Agent finds moved code itself, as it does inside one epic.
- A project setting for the size limit, and feature flags.
- Changes to the chart step's "too big for one PR" question.

## Further Notes

### Gate for Assumption A1

- Run the Gate for this Milestone only after one split Design has merged all its Slices. This Design is published by today's gx, so it is not that Design. `slice-pages` waits too. gx does not block an early Gate. The Gate Agent reads this note and tells the Person.
- Only split faults count against A1: a Slice needed work from a later Slice to build, pass checks or finish its own story; it left something half-built visible on trunk; or the Person had to move tickets or join Slices by hand.
- Ordinary bugs (failed checks, failed verify stories, code-review fixes inside the Slice) do not count.
- The Gate Agent reads each Slice's records (the verify result table, the code review's "Final disposition" list, merge tickets and follow-ups) and asks the Person about hand changes. There is no new label or counter. On one split fault it recommends "broken", and the Person decides.

### Gate for Assumption A2

- Add up the rebase merge tickets and the conflict-fix tickets of all Slices of the split Design.
- Compare the totals with past epics of the same size as the whole Design (its ticket-count quartile).
- The Gate note says that one Design is weak evidence. The Person decides the verdict.

Baseline for the comparison:

Past implementation epics: 62% rebased at least once (mean 0.69 merge tickets per epic, a floor).
Mean conflict-fix tickets by ticket-count quartile were 0.09, 0.32, 0.53 and 2.09. The findings and
the scripts to rerun them are on the branch `research/multi-impl-slices-impl-epic-sizes`.
