# gx does not hook Codex approvals

> Amends ADR [0044](0044-codex-runs-on-the-pty-runner.md): approval cards are no longer a reason
> Codex runs on the PTY runner.

New Codex launches install no `PermissionRequest` hook. The automatic approval reviewer decides.

- `gx agent permission-request` stays, because a running session may still name it. It prints
  nothing and exits 0.
- gx adds no Codex permission card. On a Codex permission block the web offers Show screen only,
  with no Allow once or Deny.
- The command line answer verbs still answer from the screen, but they read one dialog only: the
  shell command approval ("Would you like to run the following command?"). `y` allows it and Esc
  declines it. Any other dialog, or an incomplete one, is unreadable.

Why: a hook would hold the reviewer with no visible state. Codex runs the hook first, and starts the
reviewer only after the hook ends with no decision. While the hook holds, Codex shows no dialog and
reports no blocked state. Codex also kills the hook with a signal it cannot catch, on Esc or at its
timeout, so the hook cannot clear what it left behind.

We rejected keeping the hook as the person's gate and marking the session Blocked from the hook's
request file. That file would be the only sign of the wait, and it would need a cleanup that does not
depend on the hook process.

What it costs: a person cannot approve a Codex request from a card.

Reasons and probe results: `docs/research/question-detection-codex-approval.md`.
