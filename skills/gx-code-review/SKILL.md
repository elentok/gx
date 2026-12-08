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
  `late-tickets.md` (the tickets filed after this code-review ticket, without deviations). It prints `bundle:`, `index:`, `spec:` and `merge-base:`, the commit count and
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
  way the spec resolves — the Spec axis always runs.
- <a id="slice-rule"></a>**Slice rule.** An `index.md` with a `## Slice stories` section marks the
  epic as one Slice of its Design, so the spec holds more than this epic builds. The Spec subagents
  and the triage consultant each get this: "Read `## Slice stories` in `index.md`. Only the Slice's
  own stories must be complete. A later Slice's stories are never "missing". Early parts built for
  later stories are allowed, and are not scope creep, when nothing leads to them (no button, menu
  entry or command). Judge a pure refactor Slice against its tickets and its one line." Without the
  section, they judge against the whole spec.
- M comes from `index.md`: the number of code-changing tickets, which are the epic's `implement`
  tickets plus their fix children, cancelled ones excluded. Verify, investigate and merge tickets
  never change code, so they stay out of M. Don't reuse a scope written into an older prompt or
  ticket body.
- `index.md` also lists the **split parents with no commit of their own**: each such parent with
  its direct code-changing children, or `none`. The Coverage rule in step 3 uses it.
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
it reads the rest with `offset` and `limit`.

Every subagent prompt also says: "You must verify a suspicion before you report it: read the file,
with one grep or one read. Do not flag something as possible or unverified. Drop it if you cannot
confirm it. Don't run `git diff` or `git log -p`; the review files hold the diff."

It also states the test rules: "Each ticket in the diff finished through its own finish gate: a
green `gx check`, or follow-ups that name the failing tests. Do not run `gx check`, a whole package
or a suite to confirm that tests pass. This covers each ticket's own run only: do not claim the
merged branch is green. Do not rerun a test this prompt lists as already run; read its log. Run a
test only to confirm one suspicion that a read or a grep cannot settle, and run it narrowly through
`gx brief` (Go: `gx brief go-test -run <Test> <pkg>`, one package; web: `gx brief -C <web dir>
vitest <paths>`). Never use a raw `go test`, and never pipe or `tail` the output. For the full text
of a failure, use `gx brief failures <log> <test>`."

When you ran any test yourself before the launch, each subagent prompt names the command, the result
and the log path (the last line of the `gx brief` output). When you ran none, the prompt says
nothing about your own runs.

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

The subagent writes its report there with a file write (Write). The report's first heading is
`### Quality / <skill-name>` or `### Spec / <range>`, so the file carries its label. It uses `###` or
deeper headings only, so it cannot break the ticket's `##` sections. Say all of this in each prompt,
and say that the report file is the one exception to a reviewer skill's "You only read. Do not edit
files" and that a successful write takes the place of the skill's "return the findings" step.

Each prompt also says: "If the write is refused, do not retry under another name and do not write
through the shell. Reply with the whole report as text, with its headings and its trailing `Not read:`
line (and `Covered:` line, if your brief asks for one)." When a reply holds the report, save that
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
  500 words. The severity is one of `critical`, `high` or `medium`; drop anything lower. End with a
  last line `Not read: none` or `Not read: <diff files, or none>`: a comma-separated list of the diff
  file names of each chunk of your scope you did not read in full (a chunk read only in part is
  listed), with nothing else on that line. Put any explanation on a separate `Read note:` line above
  it. Neither line is counted in the cap. Write this to your report file. Reply with the report path
  plus the `Not read:` line, not the report."
- The test-gap rule: "Open verify tickets own test gaps. Report a missing test only when no open verify
  ticket covers that story. Read verify tickets only when you have a test gap to report. Then list
  what each one covers in one call, `gx tickets show <epic> --section Stories`. Read one verify
  ticket by its address only when that list does not settle it, and read it whole, never through
  `head`."

**Spec subagents** (one per ticket digest, whatever the configured skill list holds) each also get:

- The path of the spec resolved in step 1 — `docs/specs/<epic-slug>.md` (or the legacy `spec.md`).
  When there is none, the digest stands in for it.
- The `index.md` path and, when it applies, the [Slice rule](#slice-rule). It limits items (a) and
  (b) of the brief below.
- Its range's diff files, as `index.md` lists them under `## Range diff files`. Give it no whole
  `diff-<area>-<n>.diff` file. Add: "Your scope is these range files. Other ranges' files are not in
  your diff, so check the worktree before you report a requirement as missing."
- Its range's digest path. The digest holds the range's tickets and their deviation lines, so add:
  "Read the digest instead of looping `gx tickets show`." Do not pass it `deviations.md`.
- The `late-tickets.md` path, for the tickets filed after this one. They are follow-ups of the
  review, not scope creep.
- With the digest's deviation lines: "These are claims to check, not exclusions. Verify each
  deviation against the code before skipping it. Report a stale or wrong one as a finding."
- The brief: "Report: (a) requirements the spec asked for that are missing or partial; (b) behaviour
  in the diff that wasn't asked for (scope creep); (c) requirements that look implemented but where
  the implementation looks wrong. Quote the spec line — or the ticket address and line — for each
  finding. Under 400 words of findings, then a line
  `Covered: <addresses reviewed> of <R> code-changing tickets` and a last line
  `Not read: none` or `Not read: <diff files, or none>`: a comma-separated list of the diff file
  names of each chunk of your scope you did not read in full (a chunk read only in part is listed),
  with nothing else on that line. Put any explanation (which part was read, which ticket's hunks,
  why) on a separate `Read note:` line above it. Neither line is counted in the cap. Write this to your report file. Reply with the report path
  plus the `Covered:` and `Not read:` lines, not the report."
- The test-gap rule: "Open verify tickets own test gaps. Report a missing test only when no open verify
  ticket covers that story. Read verify tickets only when you have a test gap to report. Then list
  what each one covers in one call, `gx tickets show <epic> --section Stories`. Read one verify
  ticket by its address only when that list does not settle it, and read it whole, never through
  `head`."

A Spec subagent's range is its digest's range, so ranges never overlap. `<R>` is the ticket count of
that range; `<M>` is only the epic total. With no digest (M is 0), run one Spec subagent with the spec
and the whole diff files. The Spec calls go in the same message as the quality calls.

**Coverage.** After the results return, check each `Covered:` line. When a range is only partly
covered, re-dispatch a Spec subagent for the tickets left out, with a new report path and the diff files of the same range, before triage; it follows the same wave rule. Never let a partial
review read as a full one: step 7 records `Spec reviewed N of M code-changing tickets`, with N counted from the
`Covered:` lines.

A parent on `index.md`'s split-parent list counts as covered, and is not re-dispatched, when every
child listed for it is covered: in some `Covered:` line (any range, since children can fall in
another digest) or by this same rule (nested splits). It counts toward N. A split parent that is not
on the list has its own commit and must be in a `Covered:` line.

After saving any report that came back as a reply, check that each report file exists and is not
empty, in one shell call. Re-dispatch once a subagent that left neither a file nor a report in its
reply. Do not read the reviewer reports yourself (exception: [Report files](#report-files)).

## 4. Triage with a higher-tier consultant

Once every review subagent has returned, start **one** fresh-context, read-only consultant subagent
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
reads as much of the call path as the proof needs. Give it the same test rules as the Quality
and Spec subagents, including the test runs you made yourself, with command, result and log path: no `gx check`
or suite run to confirm tests pass, no rerun of a listed test, and a narrow `gx brief` run (never a
raw `go test`, never a pipe or `tail`) only when a read or a grep cannot settle a claim, such as the
reachability proof. Ask it to:

- Treat a finding that only restates a known spec deviation as **rejected** (reason: deliberate
  deviation, with the ticket address), but only after checking the deviation against the code. Keep
  a finding that says a deviation is stale or wrong.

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
- Prove that each bug finding it approves can happen, and write under the finding: the entry point,
  the call chain to the faulty code (the entry point and every chain step written as `file:func`, a
  symbol name, never a line number or `line N`), the gates on the way (checks, flags, state), and any existing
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
  (the part before the colon). Use `gx` only when the finding passes the
  [routing test](../gx-tracker-follow-ups.md#follow-ups) ("would this still exist if the epic had never been
  authored?": yes means gx tooling). Never write the word `project` as the target. Group deferred findings that name the same fix;
  a group counts as one problem, so it files as one follow-up.

The consultant only advises: it is read-only except for its own file, at a scratchpad path you give
it. It writes its result there with a file write (Write), under `###` or deeper headings, and replies
with that path plus verdict lines (one per finding: id, verdict, short title), not the result. Tell
it: "If the write is refused, do not retry under another name and do not write through the shell.
Reply with the whole result as text." Save such a reply unchanged to the consultant path with a file
write (Write). That file is the input to steps 5 to 7.

## 5. Turn approved findings into tickets

Read the consultant file and work from it alone: do not read the reviewer report files (no Read, no
`cat`). File the findings the consultant approved into the current epic, as children of this ticket. Read and
follow [fix-tickets.md](../gx-to-tickets/fix-tickets.md). Do not run the `gx-to-tickets` skill.
Copy each bug's reachability facts from the consultant file into its fix ticket: the entry point, call
chain, gates and contradicting test. When copying, rewrite any `file:line` or `line N` into
`file:func`; a fix ticket body holds no line numbers. Read the lint warnings that `gx tickets add`
prints and fix the body. Never hide them with `tail`, `head` or a `2>&1` pipe.
For an item of a spec's Verification list, write "Verification item N", not "flow N": `lint-claims` reads
"flow N" as an e2e flow number.

If the consultant approved zero findings, skip this step entirely; there's nothing to publish.

## 6. File deferred findings as follow-ups

For each deferred group in the consultant file, call the `gx-follow-up` skill, `unattended`, passing the consultant's target
and category unchanged, and the group as the finding. For an `unverified` bug, the finding says that the
follow-up's `## Problem` starts with `unverified` and the check command. Never replace them with another project (not
`gx`, not this epic's project). If the target is not a registered project, leave it out so
`gx-follow-up` applies its own routing test. Its Source names this epic and this code-review ticket's
address. Its normal dedupe applies, so a group may be appended to an existing follow-up or dropped
against an archived one. Note the address it reports for each group.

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
  - **Consultant triage**: append the consultant file from step 4.
  - **Final disposition**: write it yourself. For each finding: the fix ticket it became; for a
    deferred finding, the follow-up it became, was appended to, or was dropped against; or why it was
    rejected.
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
