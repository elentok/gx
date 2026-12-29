---
name: gx-code-review
description: >-
  Run a configurable, unattended review pass over an epic once every other ticket in it is done —
  code quality plus spec conformance — triage the joined findings with a higher-tier consultant, and
  turn what survives into new tickets. Invoked by gx-implement when the claimed ticket has `type:
  code-review`.
disable-model-invocation: true
---

# gx Code Review

Run an unattended review pass over an epic's branch along two axes — **Quality** (the configured
review skills) and **Spec** (does the diff implement what the epic asked for?) — and turn what's
worth fixing into new tickets. The two axes run in parallel and their findings are joined into a
single triage. See [gx-local-tracker.md](../gx-local-tracker.md) for the `code-review` ticket type and its
frontier rule — that rule is what gets this skill invoked at the right time (once every other ticket
in the epic is `done`), via the normal queue. No bespoke triggering mechanism is needed here.

This skill never edits code. Its only output is new tickets — each one carrying `parent: <this
ticket's id>`, the sole edge between them — plus its own ticket's body and closing status. Nothing
about the tickets it opens is recorded on this ticket.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >` or a heredoc. Write the file first
(a scratch body, say), then use it. The guard hook rejects shell file writes.

Before starting, run `gx tickets validate <addr>` on the ticket you're about to claim. If it fails,
stop and fix the ticket's frontmatter before doing anything else.

## 1. Resolve the epic diff and its spec

- The epic slug is the middle part of the ticket address (`project:<epic-slug>/NN`). Read the ticket
  with `gx tickets show <addr>` and the epic's other tickets by address too
  (`gx tickets epics` lists epics) — never open ticket files by path.
- The epic's branch is the current branch (every ralph-loop worktree runs on a `ralph-loop/`-prefixed
  branch, one per epic — see gx-implement).
- Capture the diff scope once with `gx tickets review-bundle <project:epic>` (add `--out <dir>` to
  pick the directory; the default is a new temp directory). It writes `index.md` (merge-base, commit
  list, spec path, review skill paths, per-file index), the per-area diff files
  (`diff-<area>-<n>.diff`, each at most 32 KB and under 2000 lines; docs, fixtures and lockfiles
  stay out of the code diffs), the ticket digests (`tickets-<n>.md`, each a range of at most 12
  code-changing tickets with their title, status, scope and `## Spec deviations`), the range diff
  files (`range-<n>-<area>-<m>.diff`, the part of the diff that belongs to the tickets of digest
  `<n>`, listed per range under `## Range diff files` in `index.md`), `deviations.md` and
  `late-tickets.md` (the tickets filed after this code-review ticket, without deviations) and `rules.md` (the fixed reviewer rules, see step 3). It prints `bundle:`, `index:`, `rules:`, `spec:` and `merge-base:`, the commit count and
  the review skill paths; the commit list is only in `index.md`. It fails here — not inside a
  subagent — if the merge-base can't be resolved or the diff is empty. Do not run `git diff` or
  `git log` yourself.
- The epic's spec is the first of these that exists: `docs/specs/<epic-slug>.md` from the repo root,
  then `docs/specs/<design-slug>.md`, where `<design-slug>` is the bare slug (no `project:` part) of
  `gx tickets epic design <epic address>` (a Slice epic prints its Design; any other epic prints
  itself, so the second path repeats the first), then `<epic-dir>/spec.md` (legacy location). Look with one `ls` over all
  three paths, not one failed `ls` per guess. When none exists, the epic's ticket bodies are the
  spec: the digests hold them. Read one ticket in full with `gx tickets show <addr>` only when its
  digest says it was shortened or lacks what you need; never loop over the epic's tickets. Either
  way the spec resolves — the Spec axis always runs. A spec the epic adds is listed in `index.md` as
  `excluded (spec)` and is in no diff file: reviewers read it by its `spec:` path. To find line ranges
  in a spec file, run one `rg -n '^#' <spec path>`; with no spec file there is no range.
- <a id="slice-rule"></a>**Slice rule.** An `index.md` with a `## Slice stories` section marks the
  epic as one Slice of its Design, so the spec holds more than this epic builds. The Spec subagents
  and the triage consultant each get this: "Read `## Slice stories` in `index.md`. Only the Slice's
  own stories must be complete. A later Slice's stories are never "missing". Early parts built for
  later stories are allowed, and are not scope creep, when nothing leads to them (no button, menu
  entry or command). Judge a pure refactor Slice against its tickets and its one line." Without the
  section, they judge against the whole spec.
- M comes from `index.md`: the number of code-changing tickets, which are the epic's `implement`
  tickets plus their fix children, cancelled ones excluded. Verify, investigate and merge tickets
  never change code, so they stay out of M, and so does a commitless `implement` ticket with no
  trailer commit in the review range.
  Don't reuse a scope written into an older prompt or ticket body.
- `index.md` also lists the **tickets with no commit, left out of M**: one address per bullet, split
  parents included, or `none`. They have no digest entry. The Coverage rule in step 3 uses it.
- The **known spec deviations** and the tickets filed after this code-review ticket (with their
  statuses) are in the bundle's `deviations.md`; read it once. The post-handoff tickets are follow-ups of the review,
  so the Spec axis must not flag them as scope creep. When the bundle is not at hand, collect the
  deviations in one call:
  `gx tickets show <epic> --section "Spec deviations"`, optionally with `--tickets 31-46`. Pass the
  full list on, not a truncated view: no `| head`, and no loop whose output is cut ("N lines
  omitted"). `--section` replaces hand-built `sed` or `head` loops over `gx tickets show`; `--section X --exists` tests for a section by exit code. Use only this epic's tickets (skip this
  code-review ticket) and gather the bullets under each `## Spec deviations` section (also check `## Comments` and handoff notes for older
  tickets that recorded one there). Join them into one short list, each line prefixed with its
  ticket address. If there are none, the list is empty.

## 2. Read the configured review skills

The `review skills:` lines of the bundle from step 1 list each configured skill with its `SKILL.md`
path. The list comes from the `skills.code-review` setting; if that is empty or absent, the bundle
uses the default list: `["gx-thermo-nuclear-code-quality-review", "gx-test-review", "gx-code-reviewer", "gx-silent-failure-hunter", "gx-type-design-analyzer", "gx-comment-analyzer", "gx-pr-test-analyzer", "gx-security-review"]`.

Take the paths from those lines and do not search for a skill yourself. Subagents read the file
by path rather than load the skill through a skill-loading call, because a skill with `disable-model-invocation: true` (the vendored
default one keeps upstream's flag) is not listed there, and the quality axis used to degrade silently
into a manual review.

If any line says `unresolved`, don't review with a partial list. Follow
[gx-local-tracker.md](../gx-local-tracker.md)'s announce-and-stop rule: run `gx tickets ask`, with the question naming which names didn't resolve
and the tried paths its line lists for each, and end your turn.

## 3. Run both axes as independent parallel subagents

### Size gate

Count the changed lines (insertions plus deletions) in the whole diff files
(`diff-<area>-<n>.diff`) only. The range files repeat the same changes, so counting them would count a
line twice or more. At or under about 50 changed lines, skip the Quality subagents: a configured review skill costs far more
than it finds on a diff that small. The Spec subagent still runs. Note the skip in the ticket body at
step 7.

### Shared review file

Reviewers must not each re-run the diff and the same searches. The bundle from step 1 is the shared
review file: pass every subagent the `index.md` path and the diff files for its own scope. A Quality
reviewer and the consultant get the whole area files (go, tests, web, docs). A Spec reviewer gets its
range's diff files instead (see **Spec subagents** below). They read those files instead of running `git diff` themselves. They may Read a changed
file for more context, but not re-run the diff or a search a file already holds. For the output of
any search you ran yourself (say, a `rg` for a symbol the diff changes), write one more file in your
scratchpad directory (with a file write) and pass its path too.

Each diff file is small enough to read in one Read. An area can have several chunks. A reviewer
reads the index first, then each chunk of its own scope in full, once. If a read comes back cut,
it reads the rest with `offset` and `limit`; until then the chunk is read only in part. All reads
come first and the report write comes last. A diff read after the write is listed under `Not read:`,
or the reviewer rewrites the report after reading it. A chunk never opened is listed under
`Not read:`, even when the reviewer looked at the digest or the live file instead. Reviewers read bundle files as "Reading the bundle" in rules.md says.

**Shared rules.** The bundle holds `rules.md`: the verify rule (verify a suspicion with one grep or
one read before reporting it), the test rules (no `gx check` or suite run, no rerun of a listed test,
narrow `gx brief` runs only), the test-gap rule and the report-file rules. Every Quality and Spec
subagent prompt and the consultant prompt gives the `rules.md` path with one line: "Read rules.md
first and follow it." Never type those rules into a prompt yourself.

When you ran any test yourself before the launch, each subagent prompt names the command, the result
and the log path (the last line of the `gx brief` output). When you ran none, the prompt says
nothing about your own runs.

Every subagent prompt also carries the short block of [gx-shell-rules.md](../gx-shell-rules.md), pasted
as is, and the rg rule: "Give `rg` an explicit path, as in `rg PATTERN .` or
`rg PATTERN path/to/dir`. A `-g`/`--glob` or `--type` flag is not a path. Run one search per call, so
a refusal does not drop other commands."

### Launch

Send **one message** carrying every start-a-subagent call (Agent tool) — one per configured skill name (none when the
size gate tripped), plus the Spec calls below, one per ticket digest (`general-purpose` subagents).
Step 4 needs every report, so wait as [Skill
conventions](../gx-local-tracker.md#skill-conventions) says. Running them in the same message is
what makes the passes independent instead of serialized, and it is what puts the Spec axis
alongside the quality passes rather than after them.

Every Quality and Spec subagent runs on the worker tier: pass the output of `gx agent model worker`
as the call's model; a second word is its `reasoning_effort`.

The parallel cap and waves are in [Skill conventions](../gx-local-tracker.md#skill-conventions). The
Spec subagents (every range, and the coverage re-dispatch) count toward the waves. Every configured
reviewer still runs, whatever the wave count. On Claude the single launch message stays.

Every subagent gets the shared review file's path from above.

### Report files

Give each subagent its own report file path in your scratchpad directory: `cr-quality-<skill>.md` for
a Quality reviewer, `cr-spec-<range>.md` for a Spec reviewer. A subagent report file name never
starts with `report`, `summary`, `findings` or `analysis`. A re-dispatch that needs a new path keeps
the prefix and adds a suffix.

The subagent writes its report there with a file write (Write). Its first heading
(`### Quality / <skill-name>` or `### Spec / <range>`), the `###` or deeper headings rule, the
exception to a reviewer skill's read-only rule and the refused-write fallback are in `rules.md`, so
the prompt only gives the path and the `rules.md` pointer. When a reply holds the report, save that
reply to the assigned path with a file write (Write), unchanged: no trimming, rewording, summarizing
or reordering. Do not judge its findings. This is the one exception to "Do not read the reviewer
reports yourself".

**Quality subagents** (one per configured skill) also get:

- The `SKILL.md` path resolved in step 2, with the instruction to Read it and follow it against that
  diff.
- The spec path (when step 1 found none, the digests stand in), the spec's design-constraint lines,
  the `deviations.md` path and the digest paths, with the rule: "Drop a finding the spec or tickets require. If you
  still think it is worth raising, list it under a `Spec-mandated` heading, with no severity."
- The brief: "Report findings as a list — file, line/hunk, summary, severity, suggested fix. Under
  500 words. The severity is one of `critical`, `high` or `medium`; drop anything lower. Finish
  every read before you write the report; a cut Read leaves a chunk partly read until you read the
  rest with `offset` and `limit`, and a chunk read after the write or never opened goes under
  `Not read:`. End with the
  `Not read:` line as `rules.md` describes. Write this to your report file. Reply with the report
  path plus the `Not read:` and `Findings:` lines, not the report."
- The `rules.md` path: "Read rules.md first and follow it, and read bundle files as "Reading the bundle" in rules.md says."

**Spec subagents** (one per ticket digest, whatever the configured skill list holds) each also get:

- The path of the spec resolved in step 1 — `docs/specs/<epic-slug>.md` (or the legacy `spec.md`).
  When there is none, the digest stands in for it and there is no range to pass.
- The spec line range to read, as "about lines A-B": the design-constraint lines, plus the Slice's own
  stories when the [Slice rule](#slice-rule) applies, never the whole spec. Add: "Read the spec with
  the Read tool, using `offset` and `limit` on that range. Never `cat` the spec or print it through a
  shell command. Read more of it only when the range does not settle a finding."
- The `index.md` path and, when it applies, the [Slice rule](#slice-rule). It limits items (a) and
  (b) of the brief below.
- Its range's diff files, as `index.md` lists them under `## Range diff files`. Give it no whole
  `diff-<area>-<n>.diff` file. Add: "Your scope is these range files. Other ranges' files are not in
  your diff, so check the worktree before you report a requirement as missing. A file shared with
  another range shows one section per commit of your range, and a later commit of another range may
  have changed those lines, so read the file before you report." In every reviewer
  brief, pass real file names or copy the `wc -l` line from `## Line counts` in `index.md`. Never
  write a range such as `go-1..3` or `1..7` in place of file names.
- Its range's digest path. The digest holds the range's tickets and their deviation lines, so add:
  "Read the digest instead of looping `gx tickets show`." The last range's digest also lists the
  deviation lines of verify and merge tickets; they are claims to check like the others. Do not pass
  it `deviations.md`.
- The `late-tickets.md` path, for the tickets filed after this one. They are follow-ups of the
  review, not scope creep.
- With the digest's deviation lines: "These are claims to check, not exclusions. Verify each
  deviation against the code before skipping it. Report a stale or wrong one as a finding."
- The brief: "Report: (a) requirements the spec asked for that are missing or partial; (b) behaviour
  in the diff that wasn't asked for (scope creep); (c) requirements that look implemented but where
  the implementation looks wrong. Quote the spec line — or the ticket address and line — for each
  finding. Finish every read before you write the report; a cut Read leaves a chunk partly read until
  you read the rest with `offset` and `limit`, and a chunk read after the write or never opened goes
  under `Not read:`. Under 400 words of findings, then the `Covered: <addresses reviewed> of <R> code-changing
  tickets` line and the `Not read:` line as `rules.md` describes. Write this to your report file.
  Reply with the report path plus the `Covered:` and `Not read:` lines and the `Findings:` line, not the report."
- The `rules.md` path: "Read rules.md first and follow it, and read bundle files as "Reading the bundle" in rules.md says."

A Spec subagent's range is its digest's range, so ranges never overlap. `<R>` is the ticket count of
that range; `<M>` is only the epic total. With no digest (M is 0), run one Spec subagent with the spec
and the whole diff files. The Spec calls go in the same message as the quality calls.

**Coverage.** After the results return, check each `Covered:` line. When a range is only partly
covered, re-dispatch a Spec subagent for the tickets left out, with a new report path and the diff files of the same range, before triage; it follows the same wave rule. Never let a partial
review read as a full one: step 7 records `Spec reviewed N of M code-changing tickets`, with N counted from the
`Covered:` lines. Only tickets with digest entries count.

A ticket on `index.md`'s left-out list is not in M or N and is never re-dispatched. A split
parent that is not on the list counts and must be in a `Covered:` line.

After saving any report that came back as a reply, check that each report file exists and is not
empty, in one shell call. Re-dispatch once a subagent that left neither a file nor a report in its
reply. Do not read the reviewer reports yourself (exception: [Report files](#report-files)).

## 4. Triage with a higher-tier consultant

Skip the consultant only when all of these hold: every reply (re-dispatches too) has
`Findings: 0` and `Not read: none`, and the Coverage check passed. A missing `Findings:` line, a
non-zero count or any unread part means the consultant runs. On a skip, go to step 7.

Otherwise, once every review subagent has returned, start **one** fresh-context, read-only consultant subagent
(same pattern as `~/.dotfiles/core/ai/skills/consult`'s consultant-selection step: request the
strongest tier — pass the output of `gx agent model strongest` as the subagent call's model; a second word is its `reasoning_effort`, see
[Skill conventions](../gx-local-tracker.md#skill-conventions)).

Brief it with the report file paths from step 3 (each file's first heading names its axis and skill
or range). Pass the paths only: do not read the reviewer report files yourself (no Read, no `cat`).
When it applies, add the [Slice rule](#slice-rule) and the `index.md` path. Add the epic's ticket list for context (what
already shipped, what the epic was for), as the digest paths, and the `deviations.md` path. Tell it
to answer "already covered by a fix ticket?" from the late-ticket list in `deviations.md`, not by
searching tickets. Also give
it the paths it would otherwise hunt for: the output of `gx tickets root`, the spec path (when there
is one), the review file paths from step 3 (the whole diff files, not the range files), and, for a finding that touches
`webui/e2e/*.e2e.ts`, the `gx-playwright-tests` skill and the `.ai/index.md` Testing section. Tell it to verify a claim with one grep or one read, not to
re-run searches the reviewers already ran. The reachability proof of a bug below is the exception: it
reads as much of the call path as the proof needs. Give it the `rules.md` path with "Read rules.md
first and follow it", the same as the Quality and Spec subagents, plus the test runs you made
yourself, with command, result and log path. It also gets the rg path rule: give `rg` an explicit path (a glob or type flag
is not a path), one search per call. Ask it to:

- Treat a finding that only restates a known spec deviation as **rejected** (reason: deliberate
  deviation, with the ticket address) only when the deviation is a deliberate decision (a narrowing,
  skip or substitution) that you verified against the code. Do not reject when the deviation line
  describes a defect or gap, says it is not filed or has no tracked address, or when the code shows
  the gap is real: give it **approved** or **deferred** like any finding. Keep a finding that says a
  deviation is stale or wrong.

- List every finding a reviewer put under `Spec-mandated` in the review results under that heading,
  with no verdict: they are not approved, deferred or rejected, and they file nothing.
- Consolidate duplicate findings raised by more than one reviewer, across axes as well as within one.
- Read the two axes against each other: a quality finding on code the Spec axis flags as scope creep
  argues for deleting the code rather than polishing it.
- Prioritize by actual impact, not by how many reviewers happened to flag it.
- Give each finding one verdict and a one-line reason:
  - **approved** — worth a fix ticket in this epic;
  - **deferred** — real, but not worth fixing in this epic; it becomes a follow-up. A tiny finding
    (a comment, whitespace, or about 10 changed lines or fewer) that has no neighbour in its area to
    merge into is **deferred**, never **approved**: a fix ticket costs a full iteration;
  - **rejected** — dropped.
- Give each approved and each deferred finding its location (file and symbol or hunk) and its
  suggested fix, so steps 5 to 7 need nothing from the reviewer reports.
- Write one ready-to-file **body file** in the scratchpad (file write) for each approved finding, or
  group naming the same fix, and for each deferred group. An approved body follows the fix-ticket
  Body template in [fix-tickets.md](../gx-to-tickets/fix-tickets.md), with the reachability facts
  inside; hold to its rules (paths checked against the diff, small fixes merged, no live-server Run
  lines, a split at the 60K cap, "Verification item N" not "flow N") and use no line numbers. A look
  finding takes its state ids, part ids and spec headings by the two lookups in
  [Mock ids and spec headings](../gx-to-tickets/fix-tickets.md#mock-ids-and-spec-headings). Give
  each approved body its slug, an `--expected-context-window` estimate and the other approved
  findings whose files it overlaps, so the lead can set `--blocked-by`. A deferred body has the
  [gx-follow-up](../gx-follow-up/SKILL.md) step 3 shape: frontmatter `category: bug|idea`, `# title`,
  then the level-2 headings `## Source` (this epic and the code-review ticket address the lead
  passes in the brief), `## Problem`, `## Evidence` and `## Suggested fix`. Each is a heading line
  with its text below it, never a `Name:` line, and each must be non-empty. An `unverified` bug's
  Problem starts with `unverified` and the check command.
- Prove that each bug finding it approves can happen, and write under the finding: the entry point,
  the call chain to the faulty code (the entry point and every chain step written as `file:func`, a
  symbol name, never a line number or `line N`; each entry is the repo-root path, a colon, then one
  symbol: no list of several symbols in one entry, never a bare file name or a path cut at a
  subdirectory), the gates on the way (checks, flags, state), and any existing
  contradicting test (a test that shows the claim is wrong), or `none`. A bug whose reachability it
  cannot prove gets no fix ticket: it is **deferred** with category `bug`, labelled `unverified`, with
  the command that would check it. A confirmed security finding stays approved (next rule).
- Never defer a confirmed security finding: approve it, and reject it only when it is not real. The
  tiny-finding rule above does not apply to it. A security finding is one raised by the security
  reviewer, or by any other reviewer when it describes a vulnerability.
- Never reject a finding whose reason is to amend the spec or docs (for example "change the spec
  wording rather than the code"): the edit still has to happen, and a rejection files nothing.
  Verdict it **approved** or **deferred**, and name the spec or docs edit as the fix.
- For each deferred finding, also give a target and a `category` (`bug` for a defect, else `idea`).
  The target is the real project name, taken from the epic address of the ticket under review
  (the part before the colon). The target is only the project name: no colon, no epic part. For a
  ticket in epic `gx:unified-composer-impl-2` the target is `gx`, never
  `gx:unified-composer-impl-2`. An epic address is never a target. Use `gx` only when the finding passes the
  [routing test](../gx-tracker-follow-ups.md#follow-ups) ("would this still exist if the epic had never been
  authored?": yes means gx tooling). Never write the word `project` as the target. Group deferred findings that name the same fix;
  a group counts as one problem, so it files as one follow-up.

The consultant only advises: it is read-only except for its own files, at scratchpad paths you give
it (the result file and the body files). It writes its result there with a file write (Write), under `###` or deeper headings, and replies
with that path plus verdict lines (one per finding: id, verdict, short title, and the body file path
for approved and deferred ones, with the slug, estimate and overlaps for approved ones), not the
result; the result file lists the same. Its
refused-write fallback is in `rules.md` ("Reply with the whole result as text"). Save such a reply unchanged to the consultant path with a file
write (Write); a refused body write likewise means it replies with the bodies as text, and you save
them unchanged with a file write. The result file is the input to steps 5 to 7.

## 5. Turn approved findings into tickets

Read the consultant file and work from it alone: do not read the reviewer report files (no Read, no
`cat`). File the findings the consultant approved into the current epic, as children of this ticket. Read and
follow [fix-tickets.md](../gx-to-tickets/fix-tickets.md). Do not run the `gx-to-tickets` skill.
The consultant wrote each body file, reachability facts included. Pipe it in unchanged
(`gx tickets add ... --body - < <file>`) and never retype or rewrite it. Set `--blocked-by` from the
consultant's overlap hints, then run `gx tickets validate <addr>` after each add. Read the lint
warnings that `gx tickets add` prints; fix a body only where lint or validate names a defect, by
editing the file. Never hide them with `tail`, `head` or a `2>&1` pipe.

If the consultant approved zero findings, skip this step entirely; there's nothing to publish.

## 6. File deferred findings as follow-ups

For each deferred group in the consultant file, call the `gx-follow-up` skill, `unattended`, passing the consultant's target
and category unchanged, and the group as the finding. For an `unverified` bug, the finding says that the
follow-up's `## Problem` starts with `unverified` and the check command. Never replace them with another project (not
`gx`, not this epic's project). If the target holds a colon, the project is the part before the
colon: use that part as the target and file normally. If the target is not a registered project, leave it out so
`gx-follow-up` applies its own routing test. Its Source names this epic and this code-review ticket's
address. Its normal dedupe applies, so a group may be appended to an existing follow-up or dropped
against an archived one. Note the address it reports for each group. Give `gx-follow-up` the
consultant's body file path with the target and category, and do not retype the body. If the
follow-up dedupes into an existing one, the body file is the text of the "seen again" entry.

If the consultant deferred zero findings, skip this step.

## 7. Close out

- Write the ticket body (append under the existing sections, don't replace them) with three parts.
  Put a file on the ticket unchanged with
  `gx tickets section --append <addr> <heading> - < <file>`, one call per file, one after another.
  - **Raw findings**: append each report file from step 3 without opening it (no Read, no `cat`).
    Then write a scratch file (file write)
    and append it too. It holds `### Coverage`, the line `Spec reviewed N of M code-changing tickets`,
    one line per reviewer (a re-dispatched reviewer gets its own line): the reviewer's name, then
    what that reviewer listed under `Not read:`, the line copied character for character from its
    reply (or from the reply that held the whole report). Never reword, merge or summarize it, even
    when it does not follow the form. A partial review then never reads as a full one. Also record a
    size-gate skip. A reply with no `Not read:` line counts as unknown: record that too.
  - **Consultant triage**: append the consultant file from step 4. On a skip, append instead a
    short scratch file that says the consultant was skipped because every reviewer reported
    `Findings: 0` and nothing unread.
  - **Final disposition**: write it yourself. For each finding: the fix ticket it became; for a
    deferred finding, the follow-up it became, was appended to, or was dropped against; or why it was
    rejected. On a skip, write "No findings; consultant skipped". The iteration summary's
    `Decisions` line then names the skip.
- Append your entry to `## Iteration summaries`
  ([format](../gx-local-tracker.md#iteration-summaries), inlined here so you need not look it up):
  `gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'`.
  The five flags are the bullets `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`
  (`yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`), one line each. Single-quote
  the values, so the shell expands nothing in them. gx writes the heading and keeps earlier entries.
- `gx tickets set <addr> --iteration-status finished --commitless true` — this skill never commits
  code of its own, so `commitless: true` is always correct here, not just the no-findings case.
  `--status done` will be refused on a `ralph-loop/*` branch (merge status is gx's alone to set);
  `iteration_status: finished` is the self-report ralph-loop's merge logic actually watches for on
  a claimed ticket, so set it even though `--status done` isn't yours to set directly.
