package initiative

import "strings"

// findingsHeading separates the Agent's findings from the person's prompt
// inside ## Initial prompt.
const findingsHeading = "### Agent's findings (suggestions, not decisions)"

// PromptBody is the body of a new Initiative: one ## Initial prompt section
// holding prompt, then findings under their own heading when there are any.
func PromptBody(prompt, findings string) string {
	body := "## " + InitialPrompt + "\n\n" + demoteSections(prompt) + "\n"
	if strings.TrimSpace(findings) != "" {
		body += "\n" + findingsHeading + "\n\n" + demoteSections(findings) + "\n"
	}
	return body
}

// demoteSections turns every "## " line into "### ", so text with its own
// headings stays inside one section. It includes lines in code blocks because
// section splitting does not skip them either.
func demoteSections(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			lines[i] = "#" + line
		}
	}
	return strings.Join(lines, "\n")
}
