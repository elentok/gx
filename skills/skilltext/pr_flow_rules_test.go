package skilltext

import (
	"strings"
	"testing"
)

func TestPRFlowSkillRules(t *testing.T) {
	checkAnchors(t, "gx-ci-fix/SKILL.md",
		"never skip hooks",
		"never overwrite foreign commits",
		"never edit CI config to turn a check off",
		"Run the failing check locally",
		"`gx agent model strongest`",
		"read-only reviewer",
		"`--force-with-lease`",
		"`Check`", "`Cause`", "`Change`", "`Commit`", "`Outcome`",
		"`fixed`", "`unfixable`", "`foreign-conflict`",
	)
	checkAnchors(t, "gx-cleanup/SKILL.md",
		"`gx server cleanup-advise",
		"gx server cleanup --project <p> --json",
		"Cleanup page",
	)
	// The cleanup skill only advises, so it must not even name a command that
	// removes or lands work.
	cleanup := ReadFile(t, "gx-cleanup/SKILL.md")
	for _, banned := range []string{
		"git branch -d", "git branch -D", "git worktree remove", "git merge ", "git merge`",
		"cleanup-archive", "ensure-code-review",
	} {
		if strings.Contains(NormalizeSpace(cleanup), banned) {
			t.Errorf("gx-cleanup/SKILL.md names %q", banned)
		}
	}
	checkAnchors(t, "gx-pr-text/SKILL.md", "`Title:`", "`Body:`", "## Notes from the Person", "4-space")
}
