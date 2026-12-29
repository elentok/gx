# Stopping: ask a person, wait for a sibling, or reject the premise

Follow [gx-local-tracker.md](../gx-local-tracker.md)'s announce-and-stop rule: never call an
interactive prompt. Commit whatever is green first, then run `gx tickets ask` (wording and syntax
are in the tracker) and end your turn. This is not a fork — the same ticket resumes once a person
answers.

**A sibling's work has not merged yet, and you have committed nothing?** If the ticket cannot be built
without it, do not ask. Revert uncommitted changes first, run
`gx tickets block <addr> --on <addr>` (your ticket, then the blocker) and end your turn. gx adds the
blocker to `blocked_by`, reopens your ticket and claims it again once the blocker is done. Never
report a commitless finish for it: that marks the ticket done unbuilt. With commits already made,
ask or fork instead. A bug that cannot happen is not unbuilt work: see
[Premise rejected](#premise-rejected).

**Do not ask to confirm your own in-scope recommendation.** When the action you would recommend is
to file a follow-up for work you could not reach (and it is in scope), file it and finish, and say so
in the final message. To file it, load [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`. A
rubber-stamp question stalls the ticket while the wait counts into its elapsed time.

The same applies when:

- **the ticket itself allows a fallback**: take it, record it under `## Spec deviations`, and
  finish (a fallback never covers a mock state);
- **the question could be answered with "agree"**: act on your recommendation;
- **a guard or test failure your own diff causes** needs a fix: fix it.

Ask only for a real fork, where the right answer is not obvious or the cost is irreversible, and
before raising a limit. gx refuses `finished` while a [Mock check](SKILL.md#mock-check) state is unsettled,
whatever fallback the ticket allows.

## Premise rejected

A bug fix ticket whose bug cannot happen does not pause you: do not ask, finish it. This needs
evidence, such as the gate that blocks the call path or a test that shows the claimed behaviour does
not occur. A red run you could not produce is not proof by itself.

1. Revert uncommitted changes.
2. Record a `Premise rejected` bullet, with the evidence, under `## Spec deviations`.
3. For any side defect you saw, load [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`.
4. Add the iteration summary (`Red-first`: `n/a: premise rejected`).
5. Run `gx tickets set <addr> --iteration-status finished --commitless true --premise-rejected "<reason>"`.
   With unsettled mock states, gx then asks the Person in one question.
   In that question's `gx-question` block, `unit: "<state> | <part>"` removes that unit. Each
   question carries one top-level key, not each option. gx applies the
   answer with `gx tickets mock-approve <addr> --question N [--remove-unit]`.

If the ticket bundles other work whose premise holds, build that, keep the bullet, and finish with a
normal commit instead.
