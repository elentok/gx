package mockrun

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// specSyntax is also in the refusal of checkSpec, which cannot read proofForms
// without an initialization cycle.
const specSyntax = "spec <path>#<heading>"

// proofForm is one thing the part of a --proof value after its `=` may be.
type proofForm struct {
	name, syntax string
	help         []string
	check        func(o RepairOptions, ref, stored string) error
}

// proofForms are all of them, in the order they are printed.
var proofForms = []proofForm{
	{"commit", "commit <sha>", []string{
		"a commit that is on the main branch, changes webui/src,",
		"is in this build, is newer than the stored state and",
		"is not of this epic",
	}, RepairOptions.checkCommit},
	{"question", "question <seq>", []string{
		"a card on this ticket that the Person answered from the",
		`web or the TUI ("Huh?" does not count)`,
	}, func(o RepairOptions, ref, _ string) error { return o.checkQuestion(ref) }},
	{"ticket", "ticket <project:epic>/<ID>", []string{"a closed map ticket"},
		func(o RepairOptions, ref, _ string) error { return o.checkTicket(ref) }},
	{"spec", specSyntax, []string{
		"a heading of that file, in this worktree or in the",
		"ticket store project",
	}, func(o RepairOptions, ref, _ string) error { return o.checkSpec(ref) }},
}

// ProofForms is what each of proofForms needs, for the help and the refusal.
var ProofForms = proofHelp()

func proofHelp() string {
	// The column the help text starts at, after the indent of 2.
	const width = 28
	var b strings.Builder
	for _, f := range proofForms {
		syntax := f.syntax
		for _, line := range f.help {
			fmt.Fprintf(&b, "  %-*s%s\n", width, syntax, line)
			syntax = ""
		}
	}
	return b.String()
}

func notAProof(value string) error {
	var quoted []string
	for _, f := range proofForms {
		quoted = append(quoted, "`"+f.syntax+"`")
	}
	last := len(quoted) - 1
	return fmt.Errorf("proof %q is not %s or %s", value, strings.Join(quoted[:last], ", "), quoted[last])
}

// findProofForm is the form that word starts.
func findProofForm(word string) (proofForm, bool) {
	i := slices.IndexFunc(proofForms, func(f proofForm) bool { return f.name == word })
	if i < 0 {
		return proofForm{}, false
	}
	return proofForms[i], true
}

// checkDecision says why proof, one of proofForms, proves nothing about the
// state stored at the commit stored. A written decision only has to exist: gx
// does not read what it means.
func (o RepairOptions) checkDecision(proof, stored string) error {
	word, ref, _ := strings.Cut(proof, " ")
	ref = strings.TrimSpace(ref)
	form, ok := findProofForm(word)
	if !ok {
		return notAProof(proof)
	}
	if err := form.check(o, ref, stored); err != nil {
		return fmt.Errorf("%s %s: %w", word, ref, err)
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
		if r.Question.Seq == seq {
			return cardRefusal(r)
		}
	}
	return errors.New("the ticket has no card of that number")
}

// cardRefusal says why a card is no proof.
func cardRefusal(r ticketlog.PauseRound) error {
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

// countingCards are the numbers of the ticket's cards that are a proof.
func (o RepairOptions) countingCards() ([]string, error) {
	events, err := ticketlog.ReadLog(o.TicketPath)
	if err != nil {
		return nil, err
	}
	var seqs []string
	for _, r := range ticketlog.Rounds(events) {
		if cardRefusal(r) == nil {
			seqs = append(seqs, strconv.Itoa(r.Question.Seq))
		}
	}
	return seqs, nil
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
		return errors.New("it is not `" + specSyntax + "`")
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
