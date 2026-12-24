# Fewer questions in design sessions

## Problem Statement

A design session asks the Person far too much. Over 34 designs it printed 1,087 question cards,
about 32 per design. Most of them were about technical choices, edge cases, how work is split, or
fixes with only one sensible answer. The Person changed few of those answers, but had to read and
answer every one.

Three related problems make a session longer:

- Questions that do not depend on each other are asked one round at a time, and a question about a
  failure case comes with no example.
- A map ticket closes with a claim about code or a command that nobody ran. The claim is found wrong
  later and costs another round.
- Entry points and failure cases are found at the spec step, so the spec needs extra rounds.

## Solution

A design session asks the Person only about five things: scope and new things, changes to how
something works today, looks and wording, money or data loss, and facts only the Person has. The
Agent decides everything else and writes each choice to one list. Before any ticket is created, the
Person gets one **Final review** card with up to 10 choices they are most likely to change. The
Person accepts them all or writes a note.

Looks take fewer rounds: each mock gets one approval card, and the Person picks from one mock file
with a switcher.

The same spec adds rules for the three related problems. Claude and Codex design sessions both follow
them. Other sessions that grill stay as they are.

## User Stories

### What gets asked

1. As the Person, I want a design session to ask me when a choice adds or drops a feature, screen,
   command or setting, so that scope stays mine.
2. As the Person, I want to be asked when a choice changes or removes how something works today
   beyond what I asked for, so that nothing I use changes behind my back.
3. As the Person, I want to be asked about how something looks and the words people will read, so that
   taste stays mine.
4. As the Person, I want to be asked before a choice spends money or usage limit, or can delete or
   rewrite data or published work, so that I never pay for a surprise.
5. As the Person, I want to be asked for a fact or file only I have, so that the Agent does not guess
   it.
6. As the Person, I want the Agent to decide every other choice alone, including how an agreed feature
   behaves in detail, so that I answer fewer cards.
7. As the Person, I want scope and new concepts asked before any detail, so that I do not answer
   details of something I will drop.
8. As the Person, I want design sessions to print no "Accept these defaults?" card and no "Shared
   understanding" card, so that I am not asked to confirm what changes nothing.
9. As the Person, I want a short summary when a grilling closes, so that I can see what was recorded
   without answering anything.
10. As the Person, I want the Agent to resolve a map ticket that holds nothing for me without any
    card, so that the design moves on while I am away.
11. As the Person, I want review findings and wrong claims fixed with no card unless the fix is one of
    the five things, so that fact fixes do not wait for me.
12. As the Person, I want the Agent to run the manual tests it can and then give me one checklist for
    the rest, so that I do only what it cannot.
13. As the Person, I want the Agent to open each mock link and check it before asking about it, so
    that I never get a dead or broken mock.
14. As the Person, I want small tasks, Initiatives and plain "grill me" chats to keep asking as today,
    so that the change stays where the problem is.
15. As a Person who uses Codex, I want Codex design sessions to follow the same rules, so that the
    harness does not decide how much I am asked.

### Final review

16. As the Person, I want every choice the Agent made written to one list, so that nothing is decided
    without a trace.
17. As the Person, I want one Final review card after the tickets are drafted and before their bodies
    are written, so that a change is still cheap.
18. As the Person, I want the card to show up to 10 choices I am most likely to change, one line each,
    so that I can read it quickly.
19. As the Person, I want choices that are normally asked but that the spec writer decided to come
    first, and then the others ranked by the first sign they match (stored data; a new stop, manual
    step or requirement; something I see or press; a close call; an unchecked fact or a clash with an
    earlier answer), so that the important ones come first.
20. As the Person, I want a link to the full list, so that I can read any other choice.
21. As the Person, I want the full list to hold the claims that are not verified, so that I still know
    what nobody checked.
22. As the Person, I want a split into Slices to be one line on the card instead of its own card, so
    that I am not stopped twice.
23. As the Person, I want the card to link each mock I approved with a fix, so that I can look at the
    fixed version.
24. As the Person, I want to answer Yes and have the tickets created, so that one click ends the
    design.
25. As the Person, I want to write a note that changes any choice, so that I can correct the Agent in
    one reply.
26. As the Person, I want the Agent to rework the spec and draft tickets after my note and go straight
    on, so that I do not approve the same thing twice.
27. As the Person, I want one more card with a link to the new mock when my note changed an approved
    mock, so that no look reaches tickets unseen.
28. As the Person, I want to be asked again only when my note is unclear or raises a new question of
    the five kinds, so that a clear note ends the matter.
29. As the Person, I want the closing summary to list what my note changed, so that I can catch a
    misread note.
30. As the Person, I want a later run of the same design not to show an answered Final review again,
    and to finish my note's changes, so that a restart costs me nothing and loses nothing.
31. As the Person, I want a design with nothing to review to create its tickets with no card, so that
    an empty card never stops it.

### After a note

49. As the Person, I want auto-queue switched off for a design when my note changed something, so that
    a misread note is not built before I look.
50. As the Person, I want a short, focused re-review when my note adds, removes or changes a story or
    scope, so that the rewritten plan is checked without the cost of a full review.

### Looks

32. As the Person, I want one approval card per mock that lists the small choices the Agent made, so
    that I judge the mock once.
33. As the Person, I want that card to pick the layout too when there are several, so that picking and
    approving are one answer.
34. As the Person, I want an approval with a requested fix to count as approval, so that a small tweak
    needs no new card.
35. As the Person, I want a new card when my answer does not approve the mock, so that nothing I
    rejected moves on.
36. As the Person, I want the card to say what changed and why when the Agent changed something I did
    not ask for, so that I am not surprised.
37. As the Person, I want to pick from one mock file with a switcher, at a link that still works after
    a computer restart, so that I can compare versions whenever I like.
38. As an Agent, I want `gx mock save` to keep a switcher on request, so that I can build that file
    from the running prototype.
39. As an Agent, I want `gx mock save` to refuse a state list that does not match the switcher option,
    or that gives the switcher fewer than two versions or two labels for one version, so that a stored
    mock never holds rejected versions by mistake.
40. As the Person, I want the final stored mock to hold only the version I chose, with no switcher, so
    that builders cannot copy a rejected one.

### Related follow-ups

41. As the Person, I want all questions that do not depend on each other in one round, so that I answer
    once.
42. As the Person, I want one concrete example on a card about a failure case, so that I understand how
    it happens.
43. As the Person, I want a way to try again or recover among the options when the others only refuse,
    so that I am not forced to pick between refusals.
44. As the Person, I want every command a map ticket names run before the ticket closes, so that wrong
    command claims do not cost me a round later.
45. As the Person, I want the Agent to copy the refusals and limits of the nearest existing command or
    control when it decides one, so that the review does not find them missing.
46. As the Person, I want a map that gates or holds a feature to list every place that starts it, so
    that the spec does not find new entry points late.
47. As the Person, I want the failure cases of outside tools and services, and of the operating system
    and file locks, checked before the spec is written, so that no decision rests on a guess.
48. As the Person, I want every state, rename, output shape and failure case settled before the spec
    writer starts, so that the spec needs fewer rounds.

## Implementation Decisions

### Where the rules live

- `gx-design` gets its own asking rules, in a file next to its other step files, linked from its
  "Asking questions" section. The file names each `gx-grilling` rule it replaces.
- `gx-grilling` gets a one-line exception at "When in doubt, ask" and at its closing section, saying a
  design session follows the `gx-design` rules instead. Its other text stays.
- Skills that also run alone (`gx-wayfinder`, `gx-prototype`, `gx-to-spec`, `gx-to-tickets`,
  `gx-domain-modeling`) write each change as "in a Design". A design session is a `gx-design` run.
- Claude and Codex read the same skill text, so one set of rules covers both.

### The asking rule

Ask the Person only when a choice:

- adds or drops a feature, screen, command or setting;
- changes or removes how something works today, beyond what the Person already asked for;
- sets how something looks, or the words users will read;
- spends money or usage limit, or can delete or rewrite data or published work;
- needs a fact or file only the Person has.

Decide every other choice and record it. Checks, gates and ticket flow that a project ships are
product behaviour. Test fixtures, proof scripts, test plans and ticket splits are not: the Agent
decides them.

The rule covers map tickets, charting, spec questions, review findings and claim fixes. In each round,
scope and new-concept questions come first, and a question that depends on one waits.

### Replaced rules

In a Design:

- No "decided unless you object" list, no "Accept these defaults?" card and no "Shared understanding"
  card. A grilling that closes prints the short summary that `gx-grilling` prints on a skip.
- The Destination is still grilled for scope, both in charting and for an unconfirmed Destination.
  Only the closing card goes. The breadth-first grilling in charting asks what the rule lists and
  files tickets for the rest.
- A grilling ticket with nothing to ask is resolved by the Agent with no card. This overrides
  `gx-wayfinder`'s rule that a grilling agent never answers its own questions. Its Resolution lists
  the choices under their own heading.
- A ticket with manual work still waits for the Person. The Agent first does what it can, then hands
  over one checklist for the rest, with the "work done?" card.
- A logic prototype ends with a card only for a behaviour on the list. The Agent picks which prototype
  branch fits.
- Term and contradiction challenges from `gx-domain-modeling` are asked only for a new concept.
- The spec writer returns only questions on the list. From its first draft it decides the rest and
  lists them under `## Self-decided design questions`. A scope exclusion is still a question. A new
  command or setting is a question; test tooling is not. The new e2e flow list is the Agent's to
  decide and goes on the choice list.
- The 2-round cap stays. From the third draft the writer also decides open questions on the list,
  except these, which are always asked: scope and new things, spending money or usage limit, and
  deleting or rewriting data or published work. A question on the list that the writer decides goes on
  the choice list with a "normally asked" mark.
- A review finding or claim fix off the list is applied, and its box is checked in the same step. A
  defaulted finding keeps its "(default)" tag. A fix on the list is asked, and recorded as today.
- The design review reads the choice list. A choice that falls under the asking rule and was never
  asked is a finding.
- A probe for a fact that needs a real run, a denied probe, the "too big" card, the money card, an
  unexplained mock difference, the request to merge a needed epic, the branch question of a one-Slice
  Design and every existing stop stay as they are.

### Choice list

- One file, `choices.md`, in the map's ticket-store folder.
- Only the main session writes it, with a file edit. Subagents report their choices to it.
- Each entry holds the choice in one line, the reason, where it was made and the first sign it
  matches, if any, and the "normally asked" mark where it applies.
- It has a section for claims that are not verified, a section with the split details (what the split
  card shows: per Slice its epic name, title, goal, needed epics, visible result, stories, ticket
  titles and estimates), and the state of the Final review.
- In the step that takes the reply to the Final review, the Agent writes the reply there word for
  word, with the mark "answered". Under it, the auto-queue hold, each change and the focused
  re-review are items the Agent ticks as it does them. It writes "done" when all are ticked and any
  changed mock is approved.
- A choice the Person approved on a mock card is on the list but never on the Final review card.
- A design with no such file when it reaches ticket creation builds it first, from its "Decided by
  default" headings, `## Self-decided design questions`, the not verified claims and claim `Fix:`
  lines of `## Claim list`, the "(default)" resolutions in both findings sections, and prototype
  ticket Resolutions that record a fix. It fills the split section from the draft.

### Final review

- It runs at ticket creation: after the mock compare and `gx tickets draft`, before any ticket body is
  written or writer started. A resumed draft with neither mark runs it before its writers. A resumed
  run with "answered" and no "done" does the unticked items from the saved reply and shows no
  second Final review.
- The card is titled "Final review", is `yes-no` with "Yes" recommended, and asks whether the Agent
  should create the tickets with these choices.
- Its body holds up to 10 lines, one per choice. Choices marked "normally asked" come first, then
  the rest ordered by sign:
  1. it writes, deletes or backfills stored data;
  2. it adds a stop, a manual step or a new requirement for the Person or a project;
  3. the Person will see or press it;
  4. it was a close call with a named tradeoff;
  5. it rests on an unchecked fact or goes against an earlier answer.
- Claim fixes with no change in behaviour, test plans, ticket splits and internal names are left off
  the card. A split into two or more Slices, or a plan over the limit kept as one Slice, always takes
  one of the lines.
- The card says how many more choices and how many unverified claims the full list holds. Its
  `links:` hold the full list and each mock approved with a fix, as `gx files url` links.
- The card uses no "Decided unless you object" heading and no `---` line above its block, because the
  server's round reader cuts a card there.
- With no choice, split or fixed mock, there is no card.
- "Yes" with no note creates the tickets. A note changes what it names and accepts the rest. "No" with
  no note gets one question asking what to change.
- After a note, the Agent reworks the spec, the draft tickets and, if needed, the approved mock,
  records the change in the choice list, and goes on. A changed mock gets one approval card before any
  ticket is created. An unclear note, or a new question on the list, is asked. The closing summary
  lists what changed.
- The steps after a note that changes something have one order: save the reply as "answered", turn
  auto-queue off, apply and tick each change, run the focused re-review and fix its findings, show
  the mock card if a mock changed, write "done", create the tickets.
- **Focused re-review.** When the note adds, removes or changes a user story or scope, the Agent runs
  one review subagent before it creates tickets. Its model is the output of `gx agent model worker`.
  It reads only the note, the changed spec lines, the changed stories and what they affect, and checks
  new or changed claims against the code. The Agent fixes findings off the list with no card and asks
  only those under the asking rule. It runs once per note and is separate from the two reviews and two
  claim passes, whose limits stay. A note that changes no story or scope gets no review.
- The re-review subagent replies with a checklist and writes no file or map section. The main session
  saves it under the Final review state in `choices.md` and ticks each finding with a one-line
  resolution. New and changed claims go into `## Claim list` with the status the subagent found. The
  Agent fixes a wrong claim and checks its box in the same step. `design_step` stays at
  `create-tickets`. The review step rules name this re-review as the one exception to "Never run a
  third review".
- **Auto-queue hold.** When the note changes something, the Agent reads `gx agents list --json` and
  runs `gx agents auto-queue <session-id> off` for every design session of this map that has
  `auto_queue` on, exited ones included. A design session of the map is one marked `design` whose
  `ticket` is the map's address or one of its tickets. If a call is refused or fails, the Agent does
  not move the Design to Branch and tells the Person why. With no server running there is nothing to
  hold. The closing summary says that the Slices wait for the Person in the web Queue. The countdown
  starts when a design step moves to Branch, and also when the switch is turned on over a map that is
  already ready there. So the Agent never turns the switch back on; a Person who does starts the
  countdown. A "Yes" with no note leaves the switch as it is.
- The mock rework happens in the same run with no map ticket, as a named exception to the mock rule.
  The Agent saves the new look to a new file beside the old one and keeps the old file. After approval
  it points the Mock states lines and the draft tickets at the new file. When the Person rejects the
  look, the Agent fixes the mock and shows a new card, and creates no ticket until one is approved.
- A choice made after the review goes on the list and in the closing summary.

### Split and quiz

- In a Design there is no create-tickets quiz and no split card. On `split card: needed` the Agent
  runs `gx tickets draft confirm-split` and records the split. A note on the Final review regroups the
  Slices, redrafts and confirms again, or keeps one Slice with a `no_split_reason`.
- The help text of `confirm-split` no longer says that the Person confirmed the split.
- The resume rules name the Final review as their one pause. A question that would come up while
  writing tickets, such as a prefactor export limit, is decided by the Agent.
- A batch with no Design keeps the quiz.
- The added text goes mostly in `gx-design`, with a short pointer in `gx-to-tickets`, whose file size
  limits stay.

### Mock approval

- Each mock gets one approval card, with the Agent's small open points shown in the mock and listed on
  the card. With several layouts it is an `options` card that picks the layout and approves it. This
  is an exception to "one decision per card", for design sessions only. The Final review card is the
  other one.
- An answer that approves and asks for a fix: the Agent applies the fix and goes on with no new card.
  An answer that does not approve gets a new card.
- The pick file lives in a `picks` folder inside the map's `mocks` folder. Everything that lists
  stored mocks reads only the files directly in `mocks`, so a pick file is never taken for a stored
  mock. Each reader says "the files directly in `mocks`, never `picks`".
- A pick file is named after its prototype ticket and a round number (`<NN>-<slug>-<round>.html`). A
  new round writes a new file. While the map exists, no pick file is overwritten or deleted.
- Before the card, the Agent opens the pick file under the hosted page limits with a mobile device
  profile (touch, device scale, mobile viewport), and checks that it loads and the switcher works. For any other mock link it opens the page and checks
  that it loads.
- The stored approved mock holds only the chosen version and no switcher, as today.

### gx mock save with a switcher

- A new flag makes the saved file keep a switcher. The implementer picks its name.
- Each entry of the state list then takes a variant key and an optional variant label, in both list
  forms. The implementer picks the field names. State names stay unique across variants.
- The saved file groups each variant's states, in list order of first appearance, and adds the
  standard switcher. The switcher has one source, the snippet the prototype skill ships.
- A file saved with the flag also holds these three lines, so that it works on a phone:

  ```html
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <style>[data-v][hidden]{display:block!important;visibility:hidden;height:0;overflow:hidden}</style>
  <style>body{margin:0}[data-mock-state]{overflow-x:auto}</style>
  ```

- A state wider than the screen shows at full size and scrolls sideways inside its own section.
- Each captured page still drops its own switcher and scripts. Only the outer file holds the switcher.
- The render check runs on the file before the switcher is added, so every variant is screenshotted.
- A variant that is hidden when the file loads stays laid out, so its saved scroll positions hold in
  Chromium and WebKit. Hiding it with `display: none` loses them in Chromium.
- A new fixture scenario, `long-chat`, gives a list that scrolls by itself: one chat session in the
  `demo` project, the first prompt `hello`, then 40 agent messages `Reply 01` to `Reply 40`. The
  numbers show where the message box is scrolled, and no existing scenario seeds numbered replies.
  The one prompt gives the saved page one `chat-text` part; `gx mock save` refuses a page that
  renders two.
- It refuses, writing nothing: the flag with an entry that has no variant; a variant with no flag; the
  flag together with `--leave-out`; two labels for one variant key; and the flag with fewer than two
  variants.

### Related follow-ups

- **Rounds.** Before a round is sent, the Agent lists the open questions and sends every one that
  depends on no other open one.
- **Failure cards.** A card about a failure case holds one concrete example of how it happens. When
  every other option is a refusal, one option lets the thing try again or recover, or the card says
  why none can exist.
- **Claims at close.** Before a map ticket closes, the Agent runs each command its Resolution names,
  as `--help` or one call that writes nothing, and adds the output to the ticket's claim list.
- **Prior art.** Before the Agent decides how a command or control behaves, it finds the nearest
  existing one, copies its refusals and limits, and names it in the reason.
- **Entry points.** In a Design whose map gates or holds a feature, charting files a research ticket
  that lists every place that starts it, with file and line. It closes before the spec step.
- **Unrun behaviours.** The spec step counts each failure case of an outside tool or service (offline,
  expired, revoked), and of the operating system and file locks, as unrun until a source shows it.
- **Spec-ready pass.** Before the spec writer starts, the Agent lists each state, rename and output
  shape the stories need; for each failure, where the error shows, how long it stays, how the Person
  recovers and what a server restart in the middle does; and the session states against the screens,
  with images, concurrency, click, empty, live and keyboard states. It decides or asks each open item
  under the asking rule.
- **One reply.** The spec writer returns all its questions in one reply.

### Glossary

Add "Final review" and "Choice list".

## Testing Decisions

- A good test checks what a skill tells the Agent to do, or what `gx mock save` writes and refuses.
  It does not check how the code is laid out.
- **Seam 1: the skill text tests.** They already pin design rules by phrase, and they are the only
  automated check on skill behaviour. Pin the asking rule, the replaced rules, the Final review, the
  mock approval rules and the follow-up rules. Update the pins that a replaced rule breaks (claim
  cards, split card, quiz in a Design, closing round after charting). Pins on `gx-grilling`'s own
  rules stay and must still pass. A new skill file joins the bundled file list.
- **Seam 2: the `gx mock save` command** with its existing fake browser and fake fixtures. It is the
  highest seam that shows the written file and the refusals. Prior art: the existing save, render
  check and leave-out tests.
- **Seam 3: gx's round reader.** A test reads the Final review template from the `gx-design` skill
  file and checks that gx sees one question card that keeps its title, all 10 lines, its links and its
  Yes and No buttons. Prior art: `TestGxGrillingAllDefaultedTemplate_IsGrilling`.
- The round count per design is not tested. The Stats page's questions-asked chart shows it after
  real use.

## New e2e flows

New e2e flows: 0

## Verification

This work changes skill text and one CLI command. It changes no web screen. Skill entries are checked
by reading this checkout's skill files and running the skill tests with
`gx brief go-test ./skills/...` (expected: pass). No flow-catalog flow covers these.

Asking rule (stories 1 to 7)

- Read the `gx-design` asking rules. They list: adds or drops a feature, screen, command or setting;
  changes or removes how something works today beyond what was asked; looks and wording; money or
  usage limit, data or published work; a fact or file only the Person has. They say every other choice
  is decided and recorded, and that scope and new concepts are asked first.
- Run `gx brief go-test ./skills/...`. Expected: pass, with pins on these rules.

Cards removed (stories 8 to 11)

- Read the `gx-design` asking rules and step files. They say a Design prints no "Accept these
  defaults?", no "Shared understanding" and no claim card for a fix off the list; a closing grilling
  prints a summary; a ticket with nothing to ask is resolved with no card; findings and claim boxes are
  checked in the same step.
- Run `gx brief go-test ./skills/...`. Expected: pass.

Manual tests and mock links (stories 12 to 13)

- Read the `gx-design` asking rules. They say the Agent does the manual work it can and hands over one
  checklist, and opens each mock link before the card.
- Run `gx brief go-test ./skills/...`. Expected: pass.

Reach (stories 14 to 15)

- Read `gx-grilling`. "When in doubt, ask", the defaults card and the closing round are still there,
  each replaced only for a design session by a one-line exception. `gx-small-task` and `gx-initiative`
  hold no new asking rule.
- The rules sit in skill files that Claude and Codex both read; no rule is written for one harness
  only.
- Run `gx brief go-test ./skills/...`. Expected: pass.

Choice list and card (stories 16 to 23)

- Read the `gx-design` Final review rules. They name `choices.md` in the map's ticket-store folder and
  its sections (choices, unverified claims, split details, review state); place the card after the
  mock compare and the draft and before any writer; give the up-to-10 lines, "normally asked" lines
  first and then the five signs in order, what is left off, the split line, the counts and the links.
  They say what a design with no `choices.md` builds it from: "Decided by default" headings,
  self-decided questions, not verified claims, claim fixes, "(default)" resolutions, prototype fixes
  and the draft's split.
- Read the card template in them: titled "Final review", `yes-no`, "Yes" recommended, no "Decided
  unless you object" heading and no `---` line above its block.
- Run `gx brief go-test ./skills/... ./grillround ./server/sessions/prompt`. Expected: pass, with a
  test that reads the Final review template and sees one card with its title, lines, links and buttons.

Replies (stories 24 to 31)

- Read the `gx-design` Final review rules. They say: "Yes" creates the tickets; a note changes what it
  names; "No" with no note asks what to change; the Agent reworks the spec, draft tickets and mock and
  goes on with no new review unless the note changed a story or scope (see After a note); a changed
  mock gets one approval card; an unclear note or a new question on the list is asked; the summary
  lists the changes; the reply is saved with "answered" and ticked to "done"; a resumed run does the
  open items, the hold and the re-review included, and shows no second card; a changed mock is saved
  as a new file and no ticket is created before it is approved; nothing to review means no card.
- Read the `gx-to-tickets` split and resume rules. A Design shows no split card and no quiz; a batch
  with no Design keeps the quiz.
- Run `go run . tickets draft confirm-split --help`. Expected: no claim that the Person confirmed.
- Run `gx brief go-test ./skills/... ./cmd/ticketsdraft`. Expected: pass.

After a note (stories 49 to 50)

- Read the `gx-design` Final review rules. They give the order after a note: save "answered", hold
  auto-queue, apply the changes, re-review, mock card, "done", create tickets. They say the Agent
  reads `gx agents list --json`, turns auto-queue off for every design session of the map that has it
  on, exited ones included, does not move to Branch when a call fails, and says in the closing summary
  that the Slices wait in the web Queue; a "Yes" with no note leaves the switch.
- Read the same rules. A note that adds, removes or changes a story or scope gets one review subagent
  on the `gx agent model worker` model, limited to the changed stories, what they affect and new or
  changed claims; other notes get none. The subagent writes no file or section; its checklist is saved
  and ticked in `choices.md`. The `gx-design` review steps name this as the one exception to "Never
  run a third review".
- Run `go run . agents auto-queue --help`. Expected: it takes a session id and `on` or `off`.
- Run `go run . agents list --help`. Expected: it has `--json`.
- Run `gx brief go-test ./skills/...`. Expected: pass, with pins on both rules.

Mock approval (stories 32 to 36)

- Read the `gx-design` asking rules and the `gx-prototype` UI rules. They give one approval card per
  mock with the small choices listed, layout pick on the same card, apply a fix that comes with an
  approval, a new card for a non-approval, and "what changed and why".
- Run `gx brief go-test ./skills/...`. Expected: pass.

Pick file (stories 37 to 40)

- Read the `gx-prototype` UI rules. The pick file goes in the `picks` folder of the map's `mocks`
  folder, is named by ticket and round and never overwritten, is opened under the hosted page limits
  with a mobile device profile before the card, and the stored mock has no switcher.
- Read each stored-mock reader (`gx-to-spec`, `gx-design` spec and review steps, `gx-implement` mock
  check, `gx-to-tickets` writer). Each says "the files directly in `mocks`, never `picks`".
- Run a list that gives one variant key two labels, and a list with one variant only, both with the
  flag. Expected: non-zero exit, no file.
- Open the saved file with a mobile device profile 390 pixels wide. Expected: the page lays out at
  the device width and is not shrunk.
- Run `go run . mock save --help`. Expected: the switcher flag and the variant fields are described.
- With the web bundle built (`gx brief web-build`), the branch holding every trunk `webui/src` commit
  and a `playwright-cli` session open from the checkout, run `go run . mock save <list> --out
  <tmp>/pick.html` with the switcher flag and a list of two states, one per variant, both with
  scenario `ready` and width 1280. Expected: exit 0, an image printed for each state, then the path.
- Open the saved file under the hosted page limits (answer a made-up URL with the file and the header
  `sandbox allow-scripts; connect-src 'none'`), at 390 pixels wide. Expected: one variant shows, the
  switcher arrow shows the other, and each state's page renders.
- Run the same list without the flag. Expected: non-zero exit, no file written.
- Run a list with one entry without a variant, with the flag. Expected: non-zero exit, no file.
- Run the flag with `--leave-out`. Expected: non-zero exit, the file unchanged.
- Run the two states with no variant fields and no flag. Expected: a file with no switcher.
- Run `gx brief go-test ./cmd/mock ./mockcapture`. Expected: pass, with a test that a file saved with
  the flag keeps a hidden variant laid out.
- Run `go run . mock save` with the flag and two states, one per variant: first scenario `ready`,
  width 1280, then scenario `long-chat`, the page of session `session_1`, no clicks, 390x844. Open the
  file under the same limits with a mobile device profile 390 pixels wide, in Chromium and in WebKit,
  and press the arrow. Expected: the message box shows `Reply 30` to `Reply 40`, `Reply 40` last, and
  not `Reply 01`. Press the arrow back. Expected: the 1280 state scrolls sideways inside its section,
  the page stays 390 wide and the switcher stays on screen.

Rounds and failure cards (stories 41 to 43)

- Read the `gx-design` asking rules. They say to send every independent question in one round, to put
  one example on a failure card, and to offer a retry or recovery option when the others only refuse,
  or say why none exists.
- Run `gx brief go-test ./skills/...`. Expected: pass.

Claims and prior art (stories 44 to 45)

- Read the `gx-design` map-ticket rules. Before a close, each command the Resolution names is run
  without writing, and its output joins the claims; a decided command or control copies the nearest
  existing one and names it.
- Run `gx brief go-test ./skills/...`. Expected: pass.

Late gaps (stories 46 to 48)

- Read the `gx-design` charting and spec step rules and `gx-wayfinder` charting. A gating map gets an
  entry-point research ticket; outside, operating system and lock failures are unrun behaviours; the
  spec-ready pass lists states, renames, output shapes, failure handling and the state checklist; the
  writer returns all questions at once.
- Run `gx brief go-test ./skills/...`. Expected: pass.

## Out of Scope

- Small tasks, Initiatives and plain "grill me" chats: only design sessions were measured, and in a
  plain grilling the questions are the point.

## Further Notes

- Estimate from the research on 34 past designs (2026-12-24): about 14 cards per design, range 11 to
  18, against 32. It is a judgement by one reader, not a measurement, and no story rests on it.
- Accepted tradeoff: the Person may notice a misread Final review note only in the closing summary,
  after the tickets are created. The auto-queue hold keeps that work from starting until the Person
  queues it or turns auto-queue back on.
- The work answers `gx:follow-ups/2062`, `gx:follow-ups/2236` and `gx:follow-ups/1380`. Each goes in
  the `from:` field of the ticket that builds its main fix, so `gx tickets publish` archives it as
  `promoted`.

## Self-decided design questions

- **Where do pick files go?** A `picks` folder inside `mocks`, so no reader of stored mocks picks them
  up.
- **What do `gx mock save` state lists need for a switcher?** A variant key per entry, plus a flag.
  The two are refused unless both are there.
- **How does a desktop-width state show on a phone?** At full size, scrolling sideways. Scaled to
  fit a phone, its text is too small to read.
- **Does a changed choice start a new design review?** Only a focused one, when the note changes a
  story or scope.
- **What happens to a design that is already running?** It builds the choice list from what it
  recorded, then shows the Final review.
- **Which follow-up suggestions are included?** Each suggested fix, and the later fixes noted under
  their evidence, limited to design sessions.
