package mockrun

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// proofForms are what the part of a --proof value after its `=` may be.
const proofForms = "`commit <sha>`, `question <seq>`, `ticket <project:epic>/<ID>` or `spec <path>#<heading>`"

// checkDecision says why proof, one of proofForms, proves nothing about the
// state stored at the commit stored. A written decision only has to exist: gx
// does not read what it means.
func (o RepairOptions) checkDecision(proof, stored string) error {
	form, ref, _ := strings.Cut(proof, " ")
	ref = strings.TrimSpace(ref)
	var check func() error
	switch form {
	case "commit":
		check = func() error { return o.checkCommit(ref, stored) }
	case "question":
		check = func() error { return o.checkQuestion(ref) }
	case "ticket":
		check = func() error { return o.checkTicket(ref) }
	case "spec":
		check = func() error { return o.checkSpec(ref) }
	default:
		return fmt.Errorf("proof %q is not %s", proof, proofForms)
	}
	if err := check(); err != nil {
		return fmt.Errorf("%s %s: %w", form, ref, err)
	}
	return nil
}

// checkQuestion wants a card of this ticket that the Person answered. Unlike an
// approval it takes any answer, as often as it is cited.
func (o RepairOptions) checkQuestion(ref string) error {
	seq, err := strconv.Atoi(ref)
	if err != nil {
		return errors.New("it is not the number of a card")
	}
	events, err := ticketlog.ReadLog(o.TicketPath)
	if err != nil {
		return err
	}
	for _, r := range ticketlog.Rounds(events) {
		if r.Question.Seq != seq {
			continue
		}
		switch {
		case r.End == nil || r.End.Type != ticketlog.EventPauseAnswer:
			return errors.New("the card is not answered")
		case r.End.Source != ticketlog.SourceWeb && r.End.Source != ticketlog.SourceTUI:
			return errors.New("the card was not answered from the web or the TUI")
		case r.End.Huh:
			return errors.New(`the answer is "Huh?", which decides nothing`)
		}
		return nil
	}
	return errors.New("the ticket has no card of that number")
}

func (o RepairOptions) checkTicket(addr string) error {
	t, inMap, err := o.FindTicket(addr)
	switch {
	case err != nil:
		return err
	case !inMap:
		return errors.New("it is not a map ticket")
	// A cancelled ticket holds no decision.
	case !t.IsDone():
		return errors.New("it is not closed")
	}
	return nil
}

// checkSpec wants the heading in the worktree's file, or in the project's: an
// approval cites a spec by its path there.
func (o RepairOptions) checkSpec(ref string) error {
	path, heading, _ := strings.Cut(ref, "#")
	heading = strings.TrimSpace(heading)
	if path == "" || heading == "" {
		return errors.New("it is not `spec <path>#<heading>`")
	}
	if !filepath.IsLocal(path) {
		return fmt.Errorf("%s is not a path inside the worktree or the project", path)
	}
	found := false
	for _, root := range []string{o.Browser.Dir, o.ProjectDir} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if schema.HasHeading(string(raw), heading) {
			return nil
		}
		found = true
	}
	if !found {
		return fmt.Errorf("%s: no such file in the worktree or the project", path)
	}
	return fmt.Errorf("%s has no heading %q", path, heading)
}
