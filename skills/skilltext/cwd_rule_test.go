package skilltext

import "testing"

func TestCwdRuleAnchors(t *testing.T) {
	const vitestExample = "(cd webui && pnpm exec vitest ...)"
	for path, example := range map[string]string{
		"gx-implement/SKILL.md":                 "(cd webui && <command>)",
		"gx-tdd/SKILL.md":                       vitestExample,
		"gx-resolving-merge-conflicts/SKILL.md": vitestExample,
	} {
		t.Run(path, func(t *testing.T) {
			checkAnchors(t, path,
				"Never leave the worktree root with a bare `cd`",
				example,
				"Read/Edit paths",
			)
		})
	}
}
