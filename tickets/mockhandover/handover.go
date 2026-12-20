// Package mockhandover holds the refusal rules of `gx tickets mock hand-over`,
// which moves an unreachable mock state to a later open implement ticket.
package mockhandover

import (
	"fmt"
	"strings"
)

// MaxStates is how many mock states one ticket may list.
const MaxStates = 4

// Input is what one hand-over is judged on.
type Input struct {
	From, To         string // ticket ids
	FromType, ToType string
	ToStatus         string
	FromEpic, ToEpic string // "project:epic"
	BlockedBy        map[string][]string
	ToStates         int  // states the target lists now
	SettledInFrom    bool // the state is settled in the original
	ListedInTo       bool // the target already lists the state
}

// Check returns nil when the hand-over may go ahead, or an error naming the cause.
func Check(in Input) error {
	switch {
	case in.FromType == "verify":
		return fmt.Errorf("the original %s is a verify ticket: it has no state to hand over", in.From)
	case in.ToType != "implement":
		return fmt.Errorf("%s is a %s ticket, not an implement ticket: the Slice gate reads a verify ticket's states, not an implement finish check", in.To, in.ToType)
	case in.ToStatus != "open":
		return fmt.Errorf("%s is %s, not open", in.To, in.ToStatus)
	case in.FromEpic != in.ToEpic:
		return fmt.Errorf("%s is in epic %s, not %s: the Slice verify could not see the state", in.To, in.ToEpic, in.FromEpic)
	case !BlocksTarget(in.BlockedBy, in.From, in.To):
		return fmt.Errorf("%s is not blocked by %s: add %s to the blocked_by of %s", in.To, in.From, in.From, in.To)
	case in.SettledInFrom:
		return fmt.Errorf("the state is already settled in %s", in.From)
	case in.ListedInTo:
		return fmt.Errorf("%s already lists the state", in.To)
	case in.ToStates >= MaxStates:
		return fmt.Errorf("%s would list %d states, over the limit of %d", in.To, in.ToStates+1, MaxStates)
	}
	return nil
}

// BlocksTarget reports whether from blocks to, directly or through other
// tickets. edges maps a ticket id to its blocked_by tokens. A bare-number token
// names the whole family: "03" covers 03, 03a and 03b.
func BlocksTarget(edges map[string][]string, from, to string) bool {
	seen := map[string]bool{to: true}
	queue := []string{to}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, tok := range edges[id] {
			if covers(tok, from) {
				return true
			}
			for next := range edges {
				if covers(tok, next) && !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
	}
	return false
}

// covers reports whether the blocked_by token names the ticket id.
func covers(tok, id string) bool {
	if tok == id {
		return true
	}
	rest, ok := strings.CutPrefix(id, tok)
	return ok && tok != "" && strings.Trim(tok, "0123456789") == "" && strings.Trim(rest, "abcdefghijklmnopqrstuvwxyz") == ""
}
