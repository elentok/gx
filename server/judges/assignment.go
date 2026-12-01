package judges

import (
	"cmp"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/config"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
)

// headingRoom is what each part keeps free of PartLimit for its heading.
const headingRoom = 100

// build fills rec's parts and listed tickets from the store.
func (j *Judges) build(rec *record) error {
	followUp, err := tickets.ParseAddress(rec.FollowUp, tickets.AddressContext{})
	if err != nil {
		return err
	}
	project := followUp.Project
	dir, err := j.d.Projects.Dir(project)
	if err != nil {
		return err
	}
	pf, err := j.d.Projects.ProjectFile(dir)
	if err != nil {
		return err
	}
	live, err := tickets.LoadResolved(project, dir)
	if err != nil {
		return err
	}
	archived, err := tickets.LoadArchived(dir)
	if err != nil {
		return err
	}
	judged, err := tickets.Locate(project, dir, live, followUp)
	if err != nil {
		return err
	}
	text, err := os.ReadFile(judged.Ticket.FilePath())
	if err != nil {
		return err
	}

	var b strings.Builder
	// The note opens the body, so no ticket text can come before it.
	if rec.Note != "" {
		fmt.Fprintf(&b, skills.PersonNoteStartFormat+"\n%s\n"+skills.PersonNoteEndFormat+"\n\n", rec.Key, rec.Note, rec.Key)
	}
	fmt.Fprintf(&b, "%s\n## Backlogs\n\n", text)
	var backlogs []string
	for _, e := range live {
		if e.IsBacklog {
			backlogs = append(backlogs, e.Name)
		}
	}
	writeRows(&b, backlogs)

	rows := map[candidates.Kind][]string{}
	rec.Listed = map[string]listed{}
	for _, c := range candidates.List(project, live, archived, noGit(pf)) {
		address := c.Address.String()
		// Only an older follow-up can be the one this duplicates; the address
		// breaks a tie, and the judged one is not older than itself.
		if c.Kind == candidates.KindFollowUp &&
			cmp.Or(c.Ticket.CreatedAt.Compare(judged.Ticket.CreatedAt), cmp.Compare(address, rec.FollowUp)) >= 0 {
			continue
		}
		rows[c.Kind] = append(rows[c.Kind], address+": "+c.Ticket.Title)
		if _, ok := rec.Listed[address]; !ok {
			rec.Listed[address] = listed{Path: c.Ticket.FilePath(), Title: c.Ticket.Title}
		}
	}
	for _, section := range []struct {
		heading string
		kind    candidates.Kind
	}{
		{"Open follow-ups", candidates.KindFollowUp},
		{"Unbuilt tickets", candidates.KindUnbuilt},
		{"Open Backlog tickets", candidates.KindBacklog},
	} {
		fmt.Fprintf(&b, "\n## %s\n\n", section.heading)
		writeRows(&b, rows[section.kind])
	}

	chunks := split(b.String(), wirejudges.PartLimit-headingRoom)
	for i, chunk := range chunks {
		rec.Parts = append(rec.Parts, fmt.Sprintf("# Assignment, part %d of %d\n%s", i+1, len(chunks), chunk))
	}
	rec.Read = make([]bool, len(chunks))
	return nil
}

// noGit reports a project with no repo to read.
func noGit(pf config.ProjectFile) bool {
	return pf.Repo == nil || (pf.VCS != nil && *pf.VCS == config.VCSNone)
}

func writeRows(b *strings.Builder, rows []string) {
	if len(rows) == 0 {
		b.WriteString("None.\n")
	}
	for _, row := range rows {
		fmt.Fprintf(b, "- %s\n", row)
	}
}

// split cuts body into chunks of at most size bytes that join back to it. It
// cuts after a line where it can, and else between two characters.
func split(body string, size int) []string {
	var chunks []string
	for len(body) > size {
		cut := strings.LastIndexByte(body[:size], '\n') + 1
		if cut == 0 {
			cut = size
			for cut > size-utf8.UTFMax && !utf8.RuneStart(body[cut]) {
				cut--
			}
		}
		chunks = append(chunks, body[:cut])
		body = body[cut:]
	}
	return append(chunks, body)
}
