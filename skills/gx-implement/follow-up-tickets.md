# Tickets made from follow-ups

A ticket made from judged follow-ups has a `## Follow-ups` section with one `### From <address>`
block per follow-up. Each block lists `Judged commit:` and `Files:` (the files the judge cited).
Before building:

1. Read the commit and the cited files from each block.
2. Check the changes made to those files since that commit (`git log <commit>..HEAD -- <files>`).
   A block with no `Judged commit:` line (a project without git) skips this check.
3. If a part is already fixed, do not build it. Report it as already fixed, with evidence: the
   commit or the test that shows it.

Make at least one commit per follow-up. The [commit subject rule](SKILL.md#check-the-diff-against-the-ticket) still
holds. If every part is already fixed, end with the [commitless finish](SKILL.md#check-the-diff-against-the-ticket).
