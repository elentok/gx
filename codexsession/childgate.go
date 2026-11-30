package codexsession

// childGate cuts the copy of the parent's history that starts a Codex child's
// rollout: it skips every line until the first one whose ordinal is at least the
// start ordinal (the child's subagent_history_start_ordinal), ordinal-less lines
// included, and admits every line from there. A nil gate is a root rollout and
// admits every line.
type childGate struct {
	start   int
	reached bool
}

func newChildGate(start int) *childGate {
	return &childGate{start: start}
}

// admit reports whether the next line, in file order, is the child's own.
func (g *childGate) admit(ordinal *int) bool {
	if g == nil {
		return true
	}
	if !g.reached && ordinal != nil && *ordinal >= g.start {
		g.reached = true
	}
	return g.reached
}
