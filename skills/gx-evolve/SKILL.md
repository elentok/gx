---
name: gx-evolve
description: >-
  Retro of one finished epic: read the cheap flag table, deep-read only flagged tickets, triage the
  findings with a higher-tier consultant, and file what survives as follow-ups. Launched by the gx
  server for `type: evolve` one-offs. Never edits code.
disable-model-invocation: true
---

# gx Evolve

A retro of **one epic**. Look at how the tooling and process behaved (gx, ralph-loop, skills,
prompts, agent docs), and file the findings worth fixing as follow-ups. It is not a code review:
project code quality stays with the epic's `code-review` ticket.

This skill never edits code and never commits. Its outputs are follow-up tickets and its own
ticket's body. Read [gx-local-tracker.md](../gx-local-tracker.md) for the ticket commands and
[gx-tracker-follow-ups.md](../gx-tracker-follow-ups.md) for the Follow-ups format (the one place it
lives); don't restate it here.

## 1. Validate and resolve the target

- `gx tickets validate <addr>` on your own ticket. If it fails, stop and fix the frontmatter first.
- `gx tickets show <addr>` — never open the file by path. The body reads `Retro of epic
  <project>:<epic>`; that is the **target epic**. One retro looks at one epic only.

## 2. Run the inputs verb yourself

Run `gx evolve inputs <epic>` directly in this session, and save its output fenced in a new report
directory `<dir>` in your scratchpad:

```sh
{ echo '```text'; gx evolve inputs <epic>; echo '```'; } | tee <dir>/inputs.md
```

It prints the per-ticket flag table, a `### Launch rows` block, an `### LSP calls` block and the
directory holding one text digest per session. The pipeline hides a failed exit code, so check that the table is there. Never
read transcripts or raw JSONL in the main session; only subagents read digests, and only for tickets
you pick in step 3.

A session reported `missing` is a gap, not a clean run — say so in the finding or the table.

## 3. Deep-read the flagged tickets

Pick tickets from the flag table. A ticket with no flags is **never** read, with one exception: the
epic's `code-review` ticket.

- **Always**: the `code-review` ticket. It counts toward the cap.
- **Then by severity** (paused-repair/paused-answer > conflict > overrun > the rest) until you reach the cap:
  `gx config get evolve.deep-read-cap` prints the effective cap. A code-review fix ticket is read only
  when flagged, ranked like any other flagged ticket.
- For a conflict-hit ticket you pick, read its conflict-resolution session too.
- Tickets flagged past the cap are not read; they appear as rows in step 4.
- **A map**: its rows carry only the flags `spec-round-cap`, `many-rounds` and `huh-cluster`,
  never queue flags. Besides its tickets it has one `design-session`
  row per Design session on the map itself. Session and ticket rows share the deep-read cap: take
  flagged rows by rounds, most first (the table's order), instead of by severity. For each
  `huh-cluster` the output lists the Huh? question text. That row's digest names the skills the
  session used and does not hold their full text. Put the question text in the reader's prompt, with:
  "Report this Huh? question with the names of the skills the session used." The follow-up carries the
  question, the skill names and the session id. Store no gx version.
  A ticket row lists the sessions its rounds and Huh? answers were counted from.
  `spec-round-cap` fires on the `spec-round-` row that reached gx-design's 2-round cap (the
  2nd in ticket order) and on later ones. The 1st round is not flagged. A `spec-round-` ticket records no session, so its
  row's session is inferred from the round's time: the conversation record that asked the latest
  round at or before the ticket's `created_at`, or none when that is unclear. That session is
  usually also a `design-session` row or a ticket's session, so the deep read reads it once. The
  round's count and words stay on the row they were counted on.

Start every subagent in one turn, one per picked ticket, then wait for all of them (`general-purpose`, model from `gx agent model worker`;
a second word is its `reasoning_effort`, see [Skill conventions](../gx-local-tracker.md#skill-conventions)). Each gets the ticket id, its flag row, the digest paths for its sessions, and its own report
path `evolve-ticket-<id>.md` in `<dir>`. A subagent report file name never starts with `report`,
`summary`, `findings` or `analysis`; a re-dispatch that needs a new path keeps the prefix and adds a
suffix. It writes its report there with a file write (Write). The report starts with
`### <ticket id>` and uses `###` or deeper headings only, so it cannot break the ticket's `##`
sections.

Each prompt also says: "If the write is refused, do not retry under another name and do not write
through the shell. Reply with the whole report as text, with its headings and its trailing `Not read:`
line." When a reply holds the report, save that reply to the assigned path with a file write
(Write), unchanged: no trimming, rewording, summarizing or reordering. Do not judge its findings
while saving. Then check that each report file exists and is not empty, and re-dispatch once a
subagent that left neither a file nor a report in its reply.

Send the brief below as written. You may add flag rows and extra tasks to a prompt, but you may not
widen its reading rule.

Brief:
"Read only the digest files you are handed. Make no other file read and no search. Your only outside
reads are `gx tickets show`, for a ticket id you meet, and a verb's `--help`. Anything else you would
have needed is not read: name it on the closing `Not read:` line. Your cap on tool calls is the reads
needed for every digest part you are handed (a long digest takes several reads), plus 6 other calls,
the report write among them. At the cap, write the report and list the rest on `Not read:`.
Report what in the tooling or process cost time, tokens or correctness —
prompts, skills, agent docs, gx/ralph-loop behaviour — each with a quoted line or ticket id as
evidence. Also list loud or hand-built shell commands: one that printed far more output than the
agent used, or a long pipeline built by hand again and again (`| rg`, `| tail`, `2>&1 | ...`).
Quote the command and say what the agent was looking for. Ignore project-code quality. Under 500
words. Write this to your report file. Reply with the report path plus a line
`Not read: <digests, or none>`, not the report."

A loud or hand-built command seen in more than one session is a finding: its suggested fix is a
`gx brief` helper that prints only what the agent was looking for (category `idea`).

### Verify parts

A verify part is a ticket with `type: verify` (the table's `TYPE` column) whose body checks stories
with per-story estimates. Its body says `Role: part`, or has no `Role:` line (a lone ticket); see
[Roles](../gx-verify-epic/SKILL.md#roles). A `Role: collect` ticket is not a verify part. Neither is a
verify ticket with no story estimates in its body, such as the `ensure-verify` stub. Don't do the
comparison below for these, and don't make a finding because the estimates are missing.

The table's `context-overrun` flag covers every ticket with a budget, verify parts included: work
tokens (the `WORK` column, ACT minus the session prefix, both from the ticket's largest session; `~`
marks the fallback prefix) above 2 times the budget. Read `WORK` against the budget, never `ACT`.
That flag is the only automatic check; don't add another. Compare every verify part yourself,
flagged or not, using only the table and the ticket body (`gx tickets show`), never its session:

- Its work tokens against its budget.
- Its budget against the sum of the per-story estimates in its body, plus the estimate of each entry
  under its `## Mock states` heading, plus the part base from `gx tickets verify-plan --table`. They
  should match; if not, the part was written wrong.

A cap stop is a `verify-cap-stopped` event in the run log. A part that has one had a budget that was
too low, whatever the numbers say: treat it as off even if the actual tokens look fine.

When a part is off, make one finding per symptom, not per part (step 4): the estimate rule in
[gx-to-tickets](../gx-to-tickets/SKILL.md) needs adjusting. Evidence: the part's ticket id, budget,
actual, story estimates and any cap stop. Target `gx:follow-ups`, category `idea`. It goes through
the usual triage (step 5), and its level decides whether step 6 hands it to
[gx-follow-up](../gx-follow-up/SKILL.md). Parts within budget produce no finding.

### Check rows

After the ticket table, `gx evolve inputs` can print `slower:` and `flake:` rows (`slower` and
`flakes` in the JSON). Each row is a finding; don't deep-read a session for it.

- **Slower**: a check kind whose latest full verify run is at least 20% and 30 s above the median of
  the last 5 full runs before the epic's first claim. Name the check kind in the finding. Category
  `idea`. The row shows the load the run was under. A row marked `loaded` ran on a busy machine, so
  it is not evidence of suite growth: do not file it as a follow-up on its own.
- **Flake**: a test that failed and then passed on the same tree. Name the test in the finding, with
  the failing run id, the passing run and the tree id. Category `bug`.

Both go through triage (step 5), and their level decides whether step 6 hands them to
[gx-follow-up](../gx-follow-up/SKILL.md). Its test-name dedupe finds a follow-up that the
failing-tests rule already filed for the flake.

### Launch rows

`gx evolve inputs` also prints a `### Launch rows` block (`launches` in the JSON) from the epic's
`launch-timed` events. Each row is a finding with category `idea`; don't deep-read a session for it.

- **Slow launch**: a launch whose claim-to-prompt time is over 15 s. The row gives the ticket, the
  total and the slowest of the four steps. The ticket's flag is `slow-launch`, severity `rest`, so
  it spends none of the deep-read cap.
- **Slow median**: one row, with no ticket, when the epic's median launch is over 15 s.

Both go through triage (step 5), and their level decides whether step 6 hands them to
[gx-follow-up](../gx-follow-up/SKILL.md).

### LSP calls

The `### LSP calls` block (`lsp` in the JSON) is code's digest of the language-server log
(`lsp-calls.jsonl`: gopls, the TypeScript server and pyrefly) for the epic and, for a Slice, its Design:
calls, outcomes, timings and the slowest calls per tool. Never read the log itself.

- Each `lsp anomaly:` line is a finding with category `bug`: name the tool, the subcommand and the
  numbers, and quote the `error:` samples when there are any. Don't deep-read a session for it.
- A `Not read: lsp log (...)` line is not a finding. Note it in `## Result`.

Anomalies go through triage (step 5) like launch rows.

## 4. Join by symptom

Read the report files and group them by symptom across tickets: one cause seen in five tickets is one
finding listing all five. Write the joined list once, to `joined.md` in `<dir>` (file write): each
finding's id, ticket ids, quoted evidence and fix. It also holds the check rows, the launch rows, the
LSP anomalies, the verify-part findings, the map flags and a plain table row (ticket, flags, "not read: past cap") for
every flagged ticket you did not deep-read, so nothing flagged disappears.

### Map flags

For a map, `gx evolve inputs` can also print a `map flags:` line (`map_flags` in the JSON). It reads
the map's own body: `re-review` means the Design needed a second review, and `scope-changed` means a
review finding changed stories or scope. Report each flag as a finding. Read its evidence with
`gx tickets section <project:epic> "Review findings"` and
`gx tickets section <project:epic> "Re-review findings"`; a section may be absent.

### Writer refusals

For a map, `gx evolve inputs` can also print `writer-refusal <slug>` blocks (`writer_refusals` in the
JSON): the text of the last hand-in refusal of a ticket writer, kept after the ticket was written.
Group them by check (unknown file, command or flag; empty section; unknown `{{slug}}`; leftover
`draft` marker) across tickets. A cause that repeats (for example claims about files the epic itself
creates, worded without a creation word) is a finding about the writer prompt or the lint, with the
slugs and the quoted refusal text as evidence. One-off refusals are not findings.

### Duplicate search

When `joined.md` is complete, write `queries.txt` in `<dir>` (file write) with one query per finding
in it: a line `=== <finding id>` (the id is one word, no spaces), then the finding's full text. Check rows, launch rows, LSP anomalies,
verify-part findings, map flags and repeated writer refusals are findings too. The "not read: past cap" table rows are not.

Then run the search once for each target project (`gx`, and the epic's project when it is not `gx`),
each run with its own candidates file:

```sh
gx tickets follow-up search --project <project> --queries-file <dir>/queries.txt --out <dir>/candidates-<project>.txt
```

The candidates files are for the consultant only: do not read them, and start no helper agent to
search for duplicates.

## 5. Consultant triage

Start **one** fresh-context, read-only subagent on the model from `gx agent model strongest` (as in
gx-code-review). Its prompt is the brief below as written, **the bar**, **the levels**, the path of
`joined.md`, the paths of the candidates files and its result path in `<dir>`. Hand it no report
paths from step 3.

Brief:
"Your inputs are the joined findings file and the candidates files. Dedupe from the candidates only
and make no tracker read. Never read Go source, skill text, run logs or raw transcripts to verify a
finding: judge it on the evidence quoted in the joined file. When the candidates cannot settle a
match, answer `match: none`. Apply the bar, and approve or reject each finding with a one-line
reason. Give each approved finding one level, and order the useful ideas by impact, highest first.
You only advise: you are read-only except for your result file. Write your result there with a file
write (Write), under `###` or deeper headings, with each approved finding's target, `category`,
level and match (`match: <addr>` or `match: none`), and the ordered list of useful ideas. Your cap on tool calls is the reads needed
for your input files (a long file takes several reads), plus 6 other calls, the result write among
them. At the cap, write your result and list what you did not read. Reply with the result path plus
verdict lines (one per finding: id, verdict, short title), not the result. If the write is refused,
do not retry under another name and do not write through the shell. Reply with the whole result as
text."

Save such a reply unchanged to the consultant path with a file write (Write).

**The bar** — a finding is approved only when it has all of:

1. A tooling or process cause (gx, ralph-loop, skills, prompts, agent docs), not project code.
2. Evidence: log lines, ticket ids, commits.
3. A suggested fix.
4. A target (`gx:follow-ups` for tooling; `<project>:follow-ups` for that project's own agent docs)
   and a `category` (`bug` or `idea`).

Zero approved findings is a valid result. Don't pad.

**The levels** — each approved finding gets one, whatever its source (a deep read, a check row, a
launch row, a verify part or a map flag). A level is separate from the `category` and does not change
the bar. It only decides what step 6 files.

- **Real bug or gap:** a concrete fault or gap in gx code, a skill or an agent doc, with quoted
  evidence of a cost (a refusal, a wrong output, a retry, a wait, a wrong number) and a clear fix.
- **Useful idea:** a plausible rule, doc or tool change. The evidence shows friction but no failure,
  or the fix is a judgement call, or it matters mostly at scale.
- **Nit:** a flaky test seen once with no cause, a duplicate of a tracked item, or a fault that costs
  less than one agent turn.

## 6. File the approved findings

Read the consultant file. Hand over the approved findings by level, in this order:

1. Every **real bug or gap**.
2. **Useful ideas**, one at a time in the consultant's order, until one is filed as a new follow-up or
   a regression. After a "seen again" entry or a drop, hand over the next one. The cap is 1 filed idea
   per run.
3. Each **held** finding (a nit, or an idea over the cap) whose consultant match is an address: run
   `gx tickets show <addr>` first, and hand it over only when that ticket is open or draft. It gets
   its "seen again" entry, outside the cap. Any other status stays held, because the filing skill
   could file a regression for it.

A nit is never filed as a new follow-up. Hand each finding to the
[gx-follow-up](../gx-follow-up/SKILL.md) skill, **unattended**, with:

- the finding, its evidence and suggested fix, with the date of each failure it cites; Source names
  this epic, the ticket addresses, the session ids and `gx-evolve`;
- the consultant's target as the target project, and its `category`;
- `match: <addr>`, only when the consultant named an address. For its `match: none`, pass no match,
  so that the skill runs its own search and catches a duplicate the candidates missed.

The skill decides the outcome (file, seen again, regression or drop) and prints the addresses step
7 records.

## 7. Record in your own ticket

Append to the ticket body with
`gx tickets section --append <addr> <heading> - < <file>`, one call per file, one after another;
don't replace its existing sections. No repo file; never a heredoc, never edit the ticket file by
path. Put the files from `<dir>` on the ticket unchanged. Write
**Result** and **Final disposition** yourself, to a scratchpad file with a file write (Write).

- **Result** — never empty. It is the one message a person reads, so it has a fixed, short shape
  (detail belongs in the other sections):
  1. A headline with counts: `3 new · 5 seen again · 6 not filed · 10 flagged unread`.
  2. Headed groups, **New follow-ups**, **Seen again**, **Not filed**, **Coverage**, one item per
     line: the full address, then a short title. Never a bare `/02`; omit empty groups.
  3. **Not filed** is the findings the run did not file (never "Rejected"), grouped by reason
     (out of scope / weak evidence / contradicts design / nit / over the idea cap), one short reason
     per item. Every finding step 6 held and did not hand over is listed as "nit" or "over the idea
     cap". No triage ids (J4…); those belong in **Final disposition**.
  4. **Coverage** is last and holds the run stats (tickets, deep-read cap, tickets read). Make
     flagged-but-unread tickets stand out: it means the review was partial.
  5. End with one **Next** line, always present, e.g. "triage gx:follow-ups/23–25", "raise the
     deep-read cap and re-run", or "nothing to do" when nothing was filed.

  For a clean epic, say so and why (e.g. "no ticket flagged").
- **Flag table** — append `inputs.md` from step 2.
- **Raw findings** — append each report file from step 3.
- **Consultant triage** — append the consultant file from step 5.
- **Final disposition** — per finding: which follow-up it became, which it was appended to, which
  archived ticket it was dropped against, or why it was not filed, "nit" and "over the idea cap"
  included (with its triage id).

## 8. Close out

`gx tickets set <addr> --iteration-status finished --commitless true`. This skill never commits, so
`--commitless true` is always correct, including when nothing was filed. Never write `--status
done`; merge status is gx's alone to set.

If only a person can answer, follow the tracker's announce-and-stop rule
([gx-local-tracker.md](../gx-local-tracker.md)): run `gx tickets ask` and end your turn. Never call
an interactive prompt. Finish with zero background shells.
