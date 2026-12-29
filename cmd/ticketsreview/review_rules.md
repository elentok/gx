# Shared review rules

Every Quality, Spec and consultant subagent follows these rules. The lead's prompt adds only what
varies per run: the scope, the diff files, the report path and the lead's own test runs.

## Verify rule

You must verify a suspicion before you report it: read the file, with one grep or one read. Do not
flag something as possible or unverified. Drop it if you cannot confirm it. Don't run `git diff` or
`git log -p`; the review files hold the diff.

## Test rules

Each ticket in the diff finished through its own finish gate: a green `gx check`, or follow-ups that
name the failing tests. Do not run `gx check`, a whole package or a suite to confirm that tests pass.
This covers each ticket's own run only: do not claim the merged branch is green. Do not rerun a test
this prompt lists as already run; read its log. Run a test only to confirm one suspicion that a read
or a grep cannot settle, and run it narrowly through `gx brief` (Go: `gx brief go-test -run <Test>
<pkg>`, one package; web: `gx brief -C <web dir> vitest <paths>`). Never use a raw `go test`, and
never pipe or `tail` the output. For the full text of a failure, use `gx brief failures <log> <test>`.

## Test-gap rule

Open verify tickets own test gaps. Report a missing test only when no open verify ticket covers that
story. Read verify tickets only when you have a test gap to report. Then list what each one covers in
one call, `gx tickets show <epic> --section Stories`. Read one verify ticket by its address only when
that list does not settle it, and read it whole, never through `head`.

Empty output with exit 0 means no ticket in the epic has a Stories section. It is not an error: do not
retry it with another form. Then list the epic's tickets with `gx tickets show <epic>` and read each
open verify ticket whole by its full address to see what it covers. If none covers the story, report
the test gap.

## Reading the bundle

Read every bundle file (the index, the deviations file, the ticket digests and the diff and range
files) with the Read tool only. Use `offset` and `limit` for the rest when a read comes back cut.
Never `cat`, `head`, `tail`, `sed`, `awk` or a script on a bundle file, and never join reads with `&&`
or `;`. A read whose output shows an omitted-lines marker such as "(N lines omitted)", or any bundle
file read through a shell command, leaves that file read only in part. It stays on the `Not read:`
line until the rest is read in full with the Read tool. Never write "no findings" or `Not read: none`
over a part you did not see in full.

A diff with `rename from` / `rename to` lines shows only the changed lines; the whole file is at the
new path.

## Report file rules

Quality and Spec subagents write their report to the report path the prompt gives, with a file write
(Write). The consultant writes its result the same way.

- The report's first heading is `### Quality / <skill-name>` or `### Spec / <range>`, so the file
  carries its label.
- Use `###` or deeper headings only, so the report cannot break the ticket's `##` sections.
- The report file is the one exception to a reviewer skill's "You only read. Do not edit files". A
  successful write takes the place of the skill's "return the findings" step.
- If the write is refused, do not retry under another name and do not write through the shell. Reply
  with the whole report as text, with its headings and its trailing `Not read:` line (and `Covered:`
  line, if your brief asks for one), plus the `Findings:` line. The consultant replies: Reply with the whole result as text.
- Last lines of a Quality or Spec report: a line `Covered: <addresses reviewed> of <R> code-changing
  tickets` (Spec only) and a last line `Not read: none` or `Not read: <diff files, or none>`: a
  comma-separated list of the diff file names of each chunk of your scope you did not read in full (a
  chunk read only in part is listed, including a cut or shell-read one: see "Reading the bundle"), with nothing else on that line. Put any explanation on a
  separate `Read note:` line above it. Neither line is counted in the word cap.
- Reply with the report path plus the `Not read:` line (and the `Covered:` line, for Spec), not the
  report.
- A Quality or Spec reply also holds a `Findings: <n>` line. It counts every finding in the report,
  including entries under the `Spec-mandated` heading. A report with none says "No findings."
