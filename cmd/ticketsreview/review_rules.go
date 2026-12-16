package ticketsreview

import _ "embed"

// reviewRules is the fixed text of rules.md in a review bundle: the rules every
// reviewer subagent and the consultant share. It is a file, not a string
// constant, because the rules hold many backticks.
//
//go:embed review_rules.md
var reviewRules string
