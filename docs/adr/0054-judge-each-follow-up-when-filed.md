# Judge each follow-up when it is filed, with one locked-down One-off

When a follow-up is filed, gx starts one **Judge** for it: a One-off with a fixed prompt, a gx MCP
server as its only way to read and write, and no shell or file tools beyond its checkout. The Judge
reads its assignment through `read_assignment` and sends one result. This replaces the **Triage**,
a person-started run that emptied the whole `follow-ups` epic in steps and needed one approval
before anything was written.

## Decisions

- **One Judge per follow-up, started by gx.** No person starts it. A rate limit or budget hold is a
  wait, as for any One-off.
- **Result kinds.** Close as fixed, obsolete or duplicate; a ready ticket (with or without one
  question); or a **Backlog** result for design work (`grilling` or `research`, the closest Backlog
  and the open questions). A Judge never creates a Backlog and never changes code.
- **Submit checks.** gx refuses a submit until the Judge has read every part of its assignment. It
  checks the result rules and, for tickets, the same publish and claim checks as `gx tickets
  publish`, against the commit the Judge read. A refusal returns its reasons to the same session and
  is not a failure. One question per follow-up; a Judge started by "Reopen" may not close.
- **A Ready epic replaces the Triage approval.** Ready tickets, grouped into Fix batches, wait in the
  project's Ready epics. Each has a limit, and only the newest takes new tickets. A person queues
  one. Queueing it closes it to new follow-ups for good.
- **gx code does the mechanical steps.** Publishing, batching, blockers, "seen again" notes and
  moving tickets are gx code, not agent steps. The Judge only decides.
- **Failure is a pause with one web verb.** A Judge whose session ends without a result, after one
  retry, pauses with `retry-exhausted`. It offers only "Retry" (ADR 0042).
- **Triage is deleted.** The skill, the record package, the ticket commands and the server routes are
  gone. Old Triage sessions and their data stay readable under their old label.

## Accepted risks

Chosen by the person, from the spec's "Further Notes":

- The Codex Judge ships at medium effort with no test, after it failed at low effort. The Claude
  Judge was not benchmarked with the sizing guide or with the "automatic or on request" question
  rule. The Codex start ratio comes from weak low-effort data.
- A Judge cannot read logs or files outside its checkout, apart from tickets it opens.
- Claude's tool list still holds the built-in `EndConversation`, which cannot be removed.
- Reading the assignment through a tool costs at least one extra model request per Judge. This is
  not measured.
- Recovery from a refused early submit was not seen on a real model. A refuse hook that times out
  lets the call through.
- The 5-minute cache saves money at list price; the allowance saving is unproven.
- At the first start after the upgrade, gx judges every open follow-up in every project.

## Considered Options

- **Keep Triage and add a Judge step** — keeps the person-started run and the single approval, which
  is what made follow-ups pile up.
- **A Judge with the shell and file tools** — a bigger blast radius for the same decisions.
