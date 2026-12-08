# Epic merges squash into one commit

gx squashes an epic branch into one commit before it rebases it onto trunk, in every project and
with no setting. This covers gx's own local merges. A pull request epic keeps its commits, because
gx does not merge it, from the web or from `gx merge`, and other people may have pushed to it. A
`dirty-trunk` block stored before the pull request stops counting, so "Stash, merge and restore"
cannot merge it either. Rebasing commit by commit stopped on the same files again and again (91 stops
against 10 over the replayed merges), and each stop costs agent usage. We accept that `git blame`
and `git bisect` on trunk point to a whole epic, and that one ticket cannot be reverted alone.

The squash commit keeps every `Ralph-Loop-Ticket` line, because gx finds merged tickets by them. gx
saves the old branch tip in `refs/gx/squashed/<epic>`, never deletes or pushes it, and rebases a
stacked epic from it. When the epic's folder name and branch differ (a rename, or a Design's listed
branch), gx saves the tip under each name, because ticket lines name the folder. The ticket lines of a squashed epic also mark its commits in a stacked branch,
because a later rebase can leave no saved tip that holds them. A branch with no such lines keeps its
commits.

## Considered Options

- Keep all commits: resolve one merge, rebase with `-X theirs` and add a resolution commit. Commits
  in the middle may then not build.
- `git rerere`: already on, and it reused none of 125 saved resolutions.
