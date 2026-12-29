# Claims

Part of [gx-design](SKILL.md). Steps 4a, 6 and 6c read this file.

## Claim check

The map's `## Claim list` section, next to `## Review findings`, holds every claim about current code
or behaviour that the design rests on. A map with no such section (an older Design) skips every
claim step. The pass files are `<root>/<map-slug>/claim-check/pass-1.md` and `pass-2.md` in the ticket
store, with `<root>` from `gx tickets root`. Update the list with
`gx tickets section <project:epic> "Claim list" -`. Option-card numbers with their bundle parts,
"earlier decision" citations, "because" clauses and statements about what a gx verb does are claims
too, and belong in the list when the design rests on them.

For any field a decision filters, groups or splits on, the claim states the values stored per source,
with one sample per source (read from the writer code or stored data). A claim that only names the
schema is not enough. A source whose values were not read leaves it `not verified`.

Before asking for review, verify every claim the spec rests on: none stays `not verified` where a
grep or a read of the code can settle it. A claim that truly needs a real run keeps the path below.

Before each pass, run `gx agent context-window --fits claim-check`. On a stop, end the run with the
run-end line. `claim-check` is not a `--design-step` value, so the claim steps leave `design_step` as
they say.

Steps 4a and 6c each run one pass, in this order:

1. **Real runs first.** A claim that needs a real run is not sent to the checker. File an open
   `research` or `prototype` map ticket for it, write its address as the claim's proof, and end the
   run: step 3 resolves it first. When the spec file exists, the run-end
   `--design-step resolve-tickets` call needs `--allow-backward`.
2. **Nothing to check.** In pass 2, when no claim is new or its text differs from `pass-1.md`, start
   no subagent: write that into `pass-2.md`, and the pass is done.
3. **Checker.** Start a separate subagent, never you and never the spec writer, on Claude and Codex.
   Its model is the exact output of `gx agent model worker` (first word `model`, second word
   `reasoning_effort`). The Stats page finds its cost by these exact names:

   | Pass | Claude `description` | Codex `task_name` |
   | ---- | -------------------- | ----------------- |
   | 1    | `claim check pass 1` | `claim_check_1`   |
   | 2    | `claim check pass 2` | `claim_check_2`   |

   Its prompt holds only the absolute path of [claim-check.md](claim-check.md) with the instruction
   to follow it, `<worktree>`, the epic address and the short block of
   [gx-shell-rules.md](../gx-shell-rules.md), pasted as is, so nothing steers its verdicts.
4. **Statuses.** When the checker replied with the pass file text because its write was refused
   (claim-check.md says to), save that text to the pass path with a file write (Write), unchanged,
   and change no verdict. Then set each checked claim's status in the list from the pass file.
5. **Fixes.** Have the spec writer fix each wrong claim in the spec: continue its subagent, or
   dispatch a new one (model as in step 4), with the pass file's path and the pasted short shell
   block. Turn the claim into a box, in
   the format of gx-to-spec's "Save the claim list" step:

   ```markdown
   - [ ] C2 (wrong): <the claim>
     - Proof: <its proof>
     - Found: <what the checker found>
     - Fix: <the fix applied to the spec>
   ```

   A fix off the [asking list](asking.md#when-to-ask) is applied, so check its box in the same step
   (`- [x]`). The box of a fix on the list stays unchecked until the person accepts the fix. The
   server does not count these boxes: detection does. A corrected statement that the design rests on is added as a new claim.

   When the wrong sentence is in a file the Design already changes (the spec's Slices or planned
   tickets list it), fix it inside the Design: the spec writer adds a line to the spec's decisions,
   and no follow-up is filed. The `Fix:` line then reads `Fix: corrected in the ticket that edits
   <file>; recorded in the Design's decisions: <decision>`. A wrong claim in any other file is
   handled as before.

## Claim cards

Only a fix on the asking list gets a card. Each unchecked box of `## Claim list` is its own question card, never a default: the claim, the proof
it had, what the checker found, the applied fix, and a request to accept the fix
(`type: yes-no`, `recommended: yes`). Check the box in the same step that takes the reply, with
`gx tickets section <project:epic> "Claim list" -`: on "Yes", check it. On another answer, change
the spec and the `Fix:` line to match it first, then check the box. Do this before the next card,
before the next claim round starts, before any subagent dispatch and before the run-end line, or
detection asks the same card again. A box the Person has not answered stays unchecked.

In the same round, list the claims marked not verified at the end of the first question card's body:
after that card's own text, and before its recommendation line and its `gx-question` block. Give the
list the label `**Not verified** (information, no answer needed)`. The Person reads the cards, not
the text above them.

- The first card is the first question card of the round, whatever it asks: a claim card or a review
  finding card.
- When a round has no card, print the list as information with the summary, with no card.
- The list appears there and nowhere else, neither above the cards nor in another card.
- It needs no answer and does not change what that card asks.
- Put no `---` line and no "Decided unless you object" heading in the list. Either one cuts the card
  there.
- With no not verified claim, add nothing.
