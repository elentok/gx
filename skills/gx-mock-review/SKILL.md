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
2. The open differences, in `mock-review.json` in the epic's folder of the ticket store.
3. The notes of the epic's ticket Agents (`## Iteration summaries`, `## Spec deviations`).
4. Look only at the screens whose result changed.

## Correct a click list

When a screen did not open because its build click list is wrong (for example, a button was
renamed), run `gx tickets mock clicks <addr> --mock <file> --state <s> --clicks '<json list>'`, then
check that state again.

## Repair a mock state

`gx tickets mock repair <addr> --mock <file> --state <s> --proof '<state> | <part> | <property>=<proof>'`
replaces a stored state with the built page. Run it only when every difference on the state has a
proof. A citation on an approval (a done ticket, a spec heading, an answered question) serves as
proof. Never repair a state whose parts belong to a later open ticket.

## Write the groups

Run `gx tickets mock groups <addr> --groups -` with the JSON on stdin (the shape is in `--help`).
Write one group per shared cause: a title, a short reason and a recommended answer, `fix` (fix the
build) or `keep` (keep the build).

- Run it also when your repairs left no open difference, so the review still shows the repairs.
- You do not have to cover every difference: gx adds the left-out ones per screen.

## Finish

Report `gx tickets set <addr> --iteration-status finished --commitless true`.
