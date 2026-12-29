package skilltext

import "testing"

func TestResolvingMergeConflictsVerifiesKeptSide(t *testing.T) {
	checkAnchors(t, "gx-resolving-merge-conflicts/SKILL.md",
		"git show CHERRY_PICK_HEAD --stat",
		"--ours",
		"stated goal",
		"every package",
		"`gx-verify` skill on every conflicted file",
		"*.e2e.ts",
		"before `git cherry-pick --continue`",
		"gx brief conflicts --check",
		"Only when it reports none",
		"stage the file again",
	)
}

func TestMergeDelegatesConflictsAndFixesToSubagents(t *testing.T) {
	checkAnchors(t, "gx-merge/SKILL.md",
		"`gx agent model worker`",
		"`git rebase --continue`",
		"](../gx-local-tracker.md#skill-conventions)",
		"a new subagent per conflict stop",
		"Subagents make every fix",
		"`git rebase --onto <target> <point>`",
		"`starting_point`",
		"`Starting point:`",
		"Run `gx brief conflicts --check` before staging",
	)
}
