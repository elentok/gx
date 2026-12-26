package designtext

import (
	"regexp"
	"testing"
)

// Lives here, not in gx_design_rules_test.go, which is at its size limit.
func TestGxDesignSpecListsReadersOfChangedNames(t *testing.T) {
	spec := collapseSpace(readFile(t, "gx-design/spec.md"))
	requirePhrases(t, "spec.md", spec,
		"search the whole repo for every reader of the old name",
		"list each as a file and function",
		"list its callers",
		"say what each does with the refusal",
		"grep the launch code for every strip or read of that name class",
		"\"Readers of the old name\"",
		"each reader the spec relies on is a claim",
		"update the earlier ticket Resolutions and the mock scenario names")
	requirePhrases(t, "gx-to-spec", collapseSpace(readFile(t, "gx-to-spec/SKILL.md")), "Readers of the old name")
	requirePhrases(t, "claims.md", collapseSpace(readFile(t, "gx-design/claims.md")),
		"none stays `not verified` where a grep or a read of the code can settle it")
}

func TestGxDesignInitiativeRules(t *testing.T) {
	t.Run("InitiativeCheck", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
		check := sectionAfter(t, text, "**Initiative check**", "Evaluate in order")
		requirePhrases(t, "Initiative check", check,
			"not a numbered step", "start of every run", "Destination", "Milestone entry", "Assumptions",
			"deferred items", "stop, name the broken link", "is not this map's own slug",
			"not the other Milestones", "never edits the Destination, the Milestone list or any Assumption",
			"never formats an Initiative line",
			"`gx tickets section <project:initiative> <heading>`", "never the whole Initiative")
		requirePhrases(t, "gx-design", text,
			"1. **The map has no `## Destination`**", "2. **`destination_unconfirmed: true`**")
	})

	t.Run("ChartStepInitiativeHint", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
		step := sectionAfter(t, text, "The map has no `## Destination`", "2. **")
		requirePhrases(t, "chart step", step, "candidates, not decisions")

		big := sectionAfter(t, text, "**Too big.**", "**Scope questions.**")
		requirePhrases(t, "Too big", big,
			"too big for one reviewable PR",
			"no threshold",
			"before anything is written into the map",
			"your original prompt",
			"**Promote to Initiative** (recommended)",
			"**Narrow this Design**",
			"**Keep it whole**",
			"why your original prompt is too big",
			"a name and one line each",
			"deletes this Design and starts a new session",
			"deliverable result of its own",
			"nothing is promoted until the person answers",
			"gx designs promote <project:epic> --findings - --json",
			"ask for a smaller goal",
			"continue charting",
			"never offers Promote to Initiative",
			"offer none either",
			"Show the reason and the message, then ask again with only those two answers, Narrow and Keep.",
			"report the Initiative and the new session",
			// A bare "and end the run" also matches the already deleted case.
			"or the start error, and end the run",
			"end the run the same way",
			"do not touch the deleted worktree",
			"promote-design-deleted",
			`answering "later"`,
			"never point to `/gx-initiative`",
			"a Destination or tickets",
		)
		for _, bad := range []string{`(?i)\bidea\b`, `(?i)server, web`} {
			if m := regexp.MustCompile(bad).FindString(big); m != "" {
				t.Errorf("Too big holds %q", m)
			}
		}
	})

	t.Run("SeededMapStillCharts", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
		step := sectionAfter(t, text, "The map has no `## Destination`", "2. **")
		requirePhrases(t, "chart step", step,
			"seeded", "never charted", "`design_step` is `chart`", "Decisions so far",
			"read the in-flight sibling Designs of the same Initiative")
	})

	t.Run("ScopeAnswersAndItemStates", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
		scope := sectionAfter(t, text, "## Scope answers", "## Item states")
		requirePhrases(t, "Scope answers", scope,
			"three answers", "**In** this Milestone", "**Later**", "with a reason", "`unplaced`",
			"never edit the Milestone list", "gx initiatives deferred add", "--from",
			`"deferred to <milestone>, see the Initiative"`, `"Out of scope"`,
			"never copied to the Initiative", "`follow-ups`")
		states := sectionAfter(t, text, "## Item states", "## Researching")
		requirePhrases(t, "Item states", states,
			"after the spec is written (step 4)", "steps 6 and 6b", "gx initiatives deferred set",
			"--state taken", "re-defer", "--state dropped --why <reason>",
			"never a deferred item is not copied")
		rubric := collapseSpace(readFile(t, "gx-design/review-rubric.md"))
		requirePhrases(t, "rubric", rubric,
			"every open deferred item for this Milestone appear in the spec as in, later or out",
			"A missing one is a finding", "Does the spec change the ticket or epic schema")
	})
}
