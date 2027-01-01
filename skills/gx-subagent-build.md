# Build with a subagent

The shared steps for handing one small task to one implementer. The parent is the agent that
follows these steps.

1. **Brief.** Start the subagent on the worker tier: pass the output of `gx agent model worker` as
   the call's model, as [Skill conventions](gx-local-tracker.md#skill-conventions) says. Never leave
   it to the harness default. Give one fresh subagent the outcome, acceptance criteria, known entry points,
   workspace, and required checks. Start with an empty conversation when the tool supports it.
   Include a short summary of the chat decisions the subagent needs. Let it trace the code and
   keep tool output focused. Paste the short block of [gx-shell-rules.md](gx-shell-rules.md)
   into the brief. Paste the whole of [gx-simple-code.md](gx-simple-code.md)
   into it too. Use an isolated worktree when concurrent edits could overlap. If
   delegation is unavailable, report the blocker.
2. **Implement.** The subagent owns the edit and verification. It runs the smallest checks that
   cover the acceptance criteria and any checks the repo requires. It reports the changed files,
   commands and results, and anything unverified. If the task grows beyond the brief, it returns
   the finding and the smallest decision needed to continue. The parent waits for the result or a
   blocker.
3. **Review.** The parent inspects the actual diff and check results against the brief. Send
   specific in-scope fixes back to the same subagent. Run an additional check only to cover a
   named gap. Finish when the diff meets the acceptance criteria and each required check has a
   result, or report the blocker and what remains. Leave the result as a working diff unless the
   user requested a commit or merge.
