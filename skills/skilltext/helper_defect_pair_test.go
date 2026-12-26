package skilltext

import "testing"

func TestGxDesignHelperDefectPair(t *testing.T) {
	checkAnchors(t, "gx-to-spec/SKILL.md",
		"verification helper", "name one real defect pair before drafting that helper's gate stories",
		"runnable artifact format", "the defective side is caught, the fixed side is clean")
	checkAnchors(t, "gx-design/review-rubric.md",
		"add a verification helper", "no real defect pair named before its gate stories is a finding",
		"no runnable artifact format", "no expected output for each side")
}
