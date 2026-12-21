---
name: gx-implement-subagent
description: Delegate one small implementation request from chat.
disable-model-invocation: true
---

# Implement in a subagent

Use the current chat request as the brief. A small task has one outcome with checkable acceptance
criteria and fits one implementer. For tracker tickets, point the user to `gx-implement`.

1. **Brief.** Give one fresh subagent the outcome, acceptance criteria, known entry points,
   workspace, and required checks. Start with an empty conversation when the tool supports it.
   Include a short summary of the chat decisions the subagent needs. Let it trace the code and
   keep tool output focused. Paste the short block of [gx-shell-rules.md](../gx-shell-rules.md)
   into the brief. Use an isolated worktree when concurrent edits could overlap. If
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
