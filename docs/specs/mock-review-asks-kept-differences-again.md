# Mock review asks kept differences again

## Problem Statement

The mock review asks me about the same difference again. I answered "Keep the build" for a row age,
and the next review asked for it once more, because the age was different: "filed 36s ago" against
"filed 45s ago". A kept answer matches the exact text, and a live time gives a new text on every
check. So I can be asked for ever.

Also, `gx tickets mock repair` refuses a ticket that lists only some parts of a state. Differences
that the Agent already understands, such as those a commit on main made, then come to me.

## Solution

The **Screen check** treats any time length as equal to any other, and any clock time or date as
equal to any other. A live time makes no difference at all, so it is never asked. Every other change
of a text is still a difference.

The **Mock repair** compares the whole state itself. It works on a ticket that lists only some
parts. Each difference still needs a proof, and I still see the repair in the **Mock review**.

## User Stories

### Live times

1. As a Person, I want a changed time length to be no difference, so that I am never asked about a
   row age.
2. As a Person, I want a changed clock time, date or day word to be no difference, so that I am never
   asked about a next start or a "Today".
3. As a Person, I want the longer or shorter text of a time to cause no other difference (size,
   position, wrapping, added or missing element), so that I am not asked about its side effects.
4. As a Person, I want every other change of a text still reported, so that a real build error is not
   hidden.
5. As a Person, I want the review pictures and their boxes to show the real times, so that the
   picture is the page I know.
6. As a Person, I want a kept answer on a difference that also holds a time to match when the time
   changes, so that I answer it once.

### Mock repair

7. As an Agent, I want to repair a state on a ticket that lists only some of its parts, so that an
   explained difference does not go to the Person as a question.
8. As an Agent, I want a refused repair to list every difference that still needs a proof, so that I
   can give the proofs in the next run.
9. As a Person, I want a repair to compare every part of the state before it writes, so that no
   difference enters the mock without a proof.
10. As a Person, I want a repaired difference gone from the mock review, so that I see the repair and
    am not asked about what it fixed.
11. As an Agent in the mock review, I want to repair a fully proven state, so that the Person gets
    the repair and not a "Keep the build" group.

## Implementation Decisions

### The time rule

- The rule lives in the one page script that reads both the mock and the built page. `gx mock look`,
  `gx tickets mock check`, the mock repair and the mock review get it with no rule of their own.
- On each side, the script swaps every matched time for a fixed text, measures, and puts the real
  text back. This is one synchronous step, so no page script runs between.
- The swap covers all shown text of the page, or of the mock state section, also outside the listed
  parts, because a time outside a part can move it. It never touches the text of a `script`, `style`
  or other element that the script already skips.
- Neighbouring text nodes are read as one text, because a page can split "9s" into two nodes.
- The boxes drawn on the pictures are measured before the swap. The pictures are taken after the
  real text is back.
- After the step, the text and every scroll position are as before, also when the measuring fails.
- Comparison of values, and the match of a kept answer, do not change.

The forms:

- **A time length** equals any other time length. It is a whole number with a unit (weeks to
  seconds), one or more in a row, with or without a space, with an optional `<`: "36s", "1h 05m",
  "2 min", "3 days", "<1m". A change of unit is no difference. "just now" equals any length followed
  by " ago".
- **A clock time, a date, a day word or a run of them** equals any other: "14:05", "Today 21:00",
  "Tomorrow 08:30", "Dec 12, 02:05 PM", a UTC stamp. A countdown such as "04:37" reads as a clock
  time.
- A length never equals a clock time or a date.
- **Not matched:** a number joined to a letter, a dot, a colon or a hyphen before it, or to a letter,
  a colon or a hyphen after it. So "120 ms", "1.2 s", "1.2M", "5-hour burn" and "fix-5m-x" count.

The pattern that passed the probe in the design (JavaScript, flag `g`). A point becomes "00:00", a
bare length "0m", and the rest "0m ago":

```js
const unit = "(?:weeks?|days?|hours?|hrs?|minutes?|mins?|seconds?|secs?|w|d|h|m|s)"
const length = `<?\\d+\\s?${unit}(?:\\s?\\d+\\s?${unit})*`
const clock = "\\d{1,2}:\\d{2}(?::\\d{2})?(?:\\s?[AP]M)?"
const month = "(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]*"
const day = "(?:[Tt]oday|[Yy]esterday|[Tt]omorrow|(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)(?:[a-z]*day)?)"
const date = `(?:\\d{4}-\\d{2}-\\d{2}(?:T\\d{2}:\\d{2}(?::\\d{2}(?:\\.\\d+)?)?Z?)?|${month} \\d{1,2}(?:, \\d{4})?|\\d{1,2} ${month}(?: \\d{4})?|${day})`
const point = `(?:${date}|${clock})(?:,? (?:${date}|${clock}))*`
const rule = new RegExp(`(?<![\\w.:-])(?:(${point})|just now|${length} ago|(${length}))(?![\\w:-])`, "g")
```

Results of the rule:

- A difference that remains shows the fixed text in its values, for example "filed 0m ago" against
  "added 0m ago".
- A stored kept answer or approval whose text holds a time and another changed word no longer
  matches. That difference is asked once more.
- The stored mocks do not change.

### What the repair compares

- The repair needs a state that the ticket checks: one that `gx tickets mock check` would run on that
  ticket. It needs no result on the ticket and reads no difference from the ticket.
- After the build, it compares the full stored state with the built page on a fresh fixture, on every
  part the mock state holds, with the compare of the Screen check.
- It writes nothing to the ticket's mock results, so unlisted parts never become work.
- It saves no review measurement or picture from this compare.
- A difference on a part the Person removed needs no proof.
- A state with no other difference is refused.

### Order of a repair

1. Refuse a state with a part that a later open ticket or unfinished epic builds.
2. Take the hash of the stored state.
3. Refuse a state that the ticket does not check, and a state that cannot be run (no fixture
   scenario, another width).
4. Build the web app.
5. Compare the whole state.
6. Refuse a state that does not open, and a part that the mock hides or doubles, unless the Person
   removed the part. No proof can name such a difference.
7. Check every proof and every difference.
8. Take the state again from the built page, with the existing checks: no part dropped without the
   Person's removal, and the stored state still has the hash of step 2.

Steps 1 and 3 refuse before the build. Every refusal and every failure leaves the mock untouched and
records no repair.

### The refusal that lists differences

- A repair with a missing proof lists each difference that has no proof, on listed and unlisted
  parts, one line each: `<state> | <part> | <property>`, its mock value and its built value.
- Errors in the given proofs are reported in the same refusal, as today.
- One proof covers one difference. The same commit can be named on many `--proof` flags.

### Failures

All show as the command's error to the Agent that ran it, and stay nowhere else. The Agent recovers
by running the command again after the cause is fixed. A server restart or a killed run before the
write leaves nothing to clean up.

- A failed web build, a fixture that does not start or does not stop cleanly, or a browser that dies:
  the repair fails.
- A state that does not open: the Agent fixes the build or the click list.
- The stored state changed during the run: the Agent runs the repair again.

### A repair and the review's open differences

A repair and a mock update drop the review's measurements of that state, at every width. So
`gx tickets mock review --open` and the groups no longer hold a repaired difference, with no extra
mock check. An undone repair gets its fix ticket, and the next check measures the state again.

### Skill and help texts

- The mock check skill: the repair compares the whole state; a refused run lists the differences that
  still need a proof; which states it refuses; run it with a shell time limit of 600000 ms. It no
  longer says that every part needs a pass or a fail on the ticket. It says that a time length, a
  clock time and a date are not compared.
- The mock review skill: when every difference on a state has a proof, repair the state before you
  write the groups, also when it has parts that no ticket lists, and write no group for those
  differences. When the repair is refused or a difference has no proof, write the groups as usual. A
  difference only on an unlisted part gets no group.
- The repair's `--help`: every difference the repair finds on the whole state needs a proof, and it
  refuses a state changed during the run.
- The glossary: **Screen check** says what it treats as equal; **Mock repair** says that gx compares
  the whole state.

### Earlier spec rules this replaces

- The better-mocks spec, "gx refuses the repair when the state changed after that Agent compared
  it": the compare is the repair's own.
- The better-mocks spec and the mock flow proof spec, kept answers, "any other value is a new
  difference": two values that differ only in a time are one value.

## Testing Decisions

A good test asserts what a user sees: the rows the compare reports, the command's refusal, the bytes
of the mock and the review's open differences. It does not assert how the script swaps text.

Seams:

- **The browser ship gate of the compare**, for the time rule. It is the only seam that runs the real
  page script in a real browser. Prior art: the visible-difference and compare-state ship gates.
- **`gx tickets mock repair` through its command**, with a fake browser and fixture, for the repair.
  Prior art: the existing repair tests. They move from recorded results to a faked compare, and the
  package tests that stop at the build step stop at a later step.
- **The skill text tests**, for the two skills.

The time rule changes a checker, so it has a real defect pair: the three mock reviews of
follow-up-priority-impl ticket 29. The defect is the check that reported the rows below, and the fix
is the time rule. The artifact is a pair of self-contained HTML pages loaded in the same headless
browser.

| Mock | Built | Expected |
| --- | --- | --- |
| `gx · filed 36s ago` | `gx · filed 45s ago` | clean |
| `dotfiles · 1s` | `dotfiles · 3s` | clean |
| `gx · filed 36s ago` | `gx · added 36s ago` | one `text` difference |

The clean side also covers: "9s" to "10s", "59s" to "1m", "just now" to "2 min ago", a new time equal
to a neighbour's old time, a longer time that wraps in a narrow part, "9s" split into two text nodes,
and "Today 21:00" to "Tomorrow 08:30". The reported side also covers: a missing time, "120 ms",
"1.2M", "5-hour burn", "fix-5m-x", and a length against a date.

## New e2e flows

New e2e flows: 0

No web screen changes.

## Verification

Stories (stories 1 to 4, 6)

- Surfaces: `gx mock look`, `gx tickets mock check`, the mock review.
- No flow-catalog flow: no web screen changes.
- New tests to write, as browser ship gates of the compare. Clean pairs: `gx · filed 36s ago` to
  `gx · filed 45s ago`; `dotfiles · 1s` to `dotfiles · 3s`; "9s" to "10s"; "59s" to "1m"; "just now"
  to "2 min ago"; "5h limit" to "7d limit"; "14:05" to "09:30"; "Today 21:00" to "Tomorrow 08:30";
  "Dec 12, 02:05 PM" to "Jan 3, 11:00 AM"; a new time equal to a neighbour's old time; a longer time
  that wraps in a narrow part; a time split into two text nodes; a time outside a part that moves it.
  Reported pairs: a changed word beside a time; a missing time; a length against a date; "120 ms",
  "1.2 s", "1.2M", "5-hour burn" and "fix-5m-x" with another number.
- New test to write: two differences whose texts hold a changed word and different times are the same
  kept difference.
- Command: `gx brief go-test ./mockcapture -run ShipGate -count=1` exits 0.
- Command: `gx brief go-test ./mockcapture -count=1` exits 0.

Story (story 5)

- Surface: the pictures and boxes of a mock check.
- No flow-catalog flow: no web screen changes.
- New test to write, as a browser ship gate of the compare state: on a page whose time is wider than
  the fixed text, the reported boxes fit the real text, and after the compare the built page has its
  real text and its scroll positions.
- Command: `gx brief go-test ./mockcapture -run ShipGate -count=1` exits 0.

Stories (stories 7 to 9)

- Surface: `gx tickets mock repair`.
- No flow-catalog flow: no web screen changes.
- New tests to write, through the command: a ticket that lists one of two parts, with no mock result,
  repairs the state once every difference has a proof; a run with no proof exits non-zero and prints
  `<state> | <part> | <property>` with both values for the listed and the unlisted part, and the
  ticket file does not change; a removed part needs no proof. Each of these refusals exits non-zero
  and leaves the mock bytes as they were: a state with no difference, a state that does not open, a
  state the ticket does not check, a part the mock hides or doubles, a part that a later open ticket
  or unfinished epic builds, a stored state that changed during the run, a new picture that drops a
  part the Person did not remove, a fixture that does not start or stop, and a failed capture.
- Command: `gx brief go-test ./cmd/tickets/repairtest -count=1` exits 0.
- Command: `gx brief go-test ./tickets/mockrun -count=1` exits 0.
- Command: `gx tickets mock repair --help` exits 0 and says that the repair compares the whole state.

Story (story 10)

- Surface: `gx tickets mock review <project:epic> --open` and `gx tickets mock groups`.
- No flow-catalog flow: no web screen changes.
- New test to write: after a repair, the review's data holds the repair and no measurement of that
  state, and keeps the measurements of other states. After a mock update, the same holds.
- Command: `gx brief go-test ./cmd/tickets/repairtest -count=1` exits 0.
- Command: `gx brief go-test ./server/mockreview -count=1` exits 0.

Story (story 11)

- Surface: the mock review skill and the mock check skill.
- No flow-catalog flow: no web screen changes.
- New test to write in the skill text tests: the mock review skill says to repair before writing the
  groups and to write no group for the repaired differences; the mock check skill says that the
  repair compares the whole state and no longer asks for a pass or a fail on every part.
- Command: `gx brief go-test ./skills/skilltext -count=1` exits 0.

## Out of Scope

- The context overrun of one earlier mock check ticket.
- Freezing the clock or the fixture times in the mock check.
- A rule that marks only running times in the web code. A fixed length such as "7d limit" built for
  "5h limit" is not reported.

### Left out

- Extra: one proof for a whole state. It could also cover a build error.
- Extra: a separate command or flag that only lists the differences of a state.
- Rare case: a shape that moves with the time and holds no text, such as the "now" line of the spend
  chart. The mock check still reports it.
- Rare case: a position that a page script computed from the real text does not move during the swap.
- Rare case: "Now" alone does not equal "just now".
- Rare case: a time written by CSS, or split over several elements in another way on each side, is
  compared as text.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| What happens to the review's measured differences after a repair? | gx drops them for that state. | Else gx groups a repaired difference and asks it, unless an Agent remembers to check again. |
| Does the repair still refuse when the state changed since an earlier run? | Only a change during its own run. | It reads no earlier result. An added or gone difference shows as a missing or unknown proof. |
| Which differences does a refusal list? | Those with no proof, with both values. | That is what the Agent still has to do. |
| When are the proofs checked? | All after the compare. | One place; a proof is matched to a difference the compare finds. |
| What does a fixture that does not stop do? | The repair fails before it writes. | The capture does the same today. |
| What does the swap cover? | All shown text, not only the listed parts. | A time outside a part can move it. |
| What if the swap moves a scroll position? | gx puts it back. | The page and its picture must be as before. |
| Does the mock check skill name the time rule? | Yes, one line. | An Agent then does not try to fix or prove a time. |
| Are the earlier spec files edited? | No, this spec lists what it replaces. | One current rule, with no history in old files. |
| Which new e2e flows? | None. | No web screen changes. |
