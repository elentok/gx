---
name: gx-mock-review
description: >-
  Group the open differences of an epic's mock review. Launched for tickets with
  `type: mock-review`, after gx has checked every screen.
disable-model-invocation: true
---

# gx Mock Review

gx has checked every screen of the epic's mocks and left open differences or screens that did not
open. Prepare them for the Person's review.

**Never edit product code** and make no commit. **Ask no question about a single difference**: the
Person answers each group on the review page.

## Read

1. `gx tickets show <addr>`, with its `## Mock results`.
2. The open differences: `gx tickets mock review <project:epic> --open` prints them per screen, each
   with an id.
3. The notes of the epic's ticket Agents, one call each:
   `gx tickets show <epic> --section "Notes for the mock review"` and
   `gx tickets show <epic> --section "Spec deviations"`. A call prints only a note on stderr when no
   ticket has the section. Do not open the review data file: step 2 gives the open differences.
4. Look only at the screens whose result changed.

## Correct a click list

Read the notes first. A wrong or empty click list can open a page without the panel, which shows as
differences. So this covers screens with differences too, not only screens that did not open.

1. Compare each note in `## Notes for the mock review` with the screen's result.
2. Where the clicks are wrong (for example, a button was renamed), run
   `gx tickets mock clicks <addr> --mock <file> --state <s> --clicks '<json list>'`.
3. Check that state again, and run the check again before you write the groups.

## Repair a mock state

`gx tickets mock repair <addr> --mock <file> --state <s> --proof '<state> | <part> | <property>=<proof>'`
replaces a stored state with the built page. Run it only when every difference on the state has a
proof. A citation on an approval (a closed map ticket, a spec heading, an answered question) serves
as proof; a done ticket outside a map does not. Never repair a state whose parts belong to a later open ticket.

When every difference on a state has a proof, repair the state before you write the groups, also
when it has parts no ticket lists. Write no group for those differences. Run the repair with a
shell time limit of 600000 ms. When the repair is refused, or a difference has no proof, write the
groups as usual.

## Write the groups

Run `gx tickets mock groups <addr> --groups -` with the JSON on stdin (the shape is in `--help`). A
screen names its differences by their ids from `--open`: `"differences": ["<id>"]`.
Write one group per shared cause: a title, a short reason and a recommended answer, `fix` (fix the
build) or `keep` (keep the build).

- Run it also when your repairs left no open difference, so the review still shows the repairs.
- You do not have to cover every difference: gx adds the left-out ones per screen.
- A difference that is only on an unlisted part gets no group.

## Finish

Report `gx tickets set <addr> --iteration-status finished --commitless true`.
