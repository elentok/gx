## The verify part body

Every verify agent and sub-agent follows the [Shell rules](../gx-shell-rules.md).

This is the one definition of a part's body format. gx-to-tickets and the collect step link here.

- `Round: N` and `Role: part`, one per line, at the top.
- The resolved spec path.
- The fixture scenarios to start: the line lists the scenarios of the part's own stories.
- Per story: its spec number, its text word for word, and its token estimate.
- Each story's Verification entry, word for word. A numbered item of the spec's Verification section
  goes under its story. Otherwise the entry is the shared block of the `(stories A to B, C)` heading
  (ranges or single numbers, or `(story C)`) that holds the story. A block ends before the next such heading or the `**Mock states**` list.
- Each shared block appears once, in `## Verification blocks`, under `### Block <k>: <heading>` with
  a `Covers:` line listing the stories of this part that it covers. A covered story says
  `Verification: Block <k>` instead of repeating it.
- Per Mock states line of the spec's Verification section: the line word for word (mock path, state,
  width, scenario, parts), and its estimate from `gx tickets verify-plan --table`.
- Each story block and each Mock states line ends with its own record command, with the unit key
  filled in and `<addr>` left literal: `gx tickets verified add <addr> --unit 'Story 3' --verdict
  <pass|fail|unchecked> --note '<note>'`. A Mock states line ends with `gx tickets mock check <addr>` instead (a terminal mock: a
  `gx tickets mock add <addr> --terminal ...` template). A story that points at a shared block still ends with its own command. Parts
  written by hand carry it too.
- The part also tells the agent: run every fixture CLI check with `gxfixture gx <scenario|pid> ...`,
  never the `gx` on PATH; record same-verdict stories with `--units 1-10,13` in one call; Mock states
  units stay single: they never go in `--units`, and each is recorded with `gx tickets mock add`
  (`gx tickets verified add` refuses a Mock states unit); never cite a test you did not run
  in this session (a story with only that evidence is `unchecked`, and that holds only when the
  story cannot be driven in the part; a drivable story is run, not left `unchecked`).
- A next-round part also adds, per story, the finding and the fix ticket it rechecks, and the same
  record command.

Section names are free. The part writes its results under `## Results` (step 4).

**Part limit.** A verify part holds at most 45K tokens: the part base plus its items. This includes
every part you open by hand (cap-stop leftovers, corrected checks, next round). Split the stories
into more parts to stay under it. One story that is over the limit alone gets its own part.
