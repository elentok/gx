package config

const defaultImplementSkill = "gx-implement"

var defaultCodeReviewSkills = []string{
	"gx-thermo-nuclear-code-quality-review",
	"gx-test-review",
	"gx-code-reviewer",
	"gx-silent-failure-hunter",
	"gx-type-design-analyzer",
	"gx-comment-analyzer",
	"gx-pr-test-analyzer",
	"gx-security-review",
}

// SkillsConfig controls which skills gx-implement-equivalent work and code
// review run under.
type SkillsConfig struct {
	Implement  string   `json:"implement"`
	CodeReview []string `json:"code-review"`
	// CIFix lists the skills a ci-fix ticket runs. Empty means the bundled default.
	CIFix []string `json:"ci-fix"`
}

// PromptNotesConfig is the user's free-form notes for the agents of AI steps.
type PromptNotesConfig struct {
	// PRText is for the agent that writes PR titles and bodies.
	PRText string `json:"pr-text"`
}

// DefaultSkillsConfig returns the skills defaults.
func DefaultSkillsConfig() SkillsConfig {
	return SkillsConfig{
		Implement:  defaultImplementSkill,
		CodeReview: append([]string(nil), defaultCodeReviewSkills...),
		CIFix:      []string{},
	}
}
