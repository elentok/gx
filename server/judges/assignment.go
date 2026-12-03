package judges

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/elentok/gx/config"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/schema"
)

// headingRoom is what each part keeps free of PartLimit for its heading.
const headingRoom = 100

// build fills rec's parts and listed tickets from the store.
func (j *Judges) build(rec *record) error {
	followUp, err := tickets.ParseAddress(rec.FollowUp, tickets.AddressContext{})
	if err != nil {
		return err
	}
	found, err := surveyOf(j.d.Projects, followUp)
	if err != nil {
		return err
	}
	text, err := os.ReadFile(found.judged.Ticket.FilePath())
	if err != nil {
		return err
	}

	var b strings.Builder
	// The note opens the body, so no ticket text can come before it.
	if rec.Note != "" {
		fmt.Fprintf(&b, skills.PersonNoteStartFormat+"\n%s\n"+skills.PersonNoteEndFormat+"\n\n", rec.Key, rec.Note, rec.Key)
	}
	fmt.Fprintf(&b, "%s\n## Backlogs\n\n", asFiled(found.judged.Ticket, string(text)))
	for _, e := range found.live {
		if e.IsBacklog {
			rec.Backlogs = append(rec.Backlogs, e.Name)
		}
	}
	writeRows(&b, rec.Backlogs)

	rows := map[candidates.Kind][]string{}
	rec.Listed = map[string]listed{}
	for _, c := range found.duplicates {
		address := c.Address.String()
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

// asFiled is the follow-up of the raw ticket file as the Judge gets it: its
// filing date, category, title and body, and none of its other frontmatter.
func asFiled(t tickets.Ticket, raw string) string {
	var b strings.Builder
	if !t.CreatedAt.IsZero() {
		fmt.Fprintf(&b, "Filed: %s\n", t.CreatedAt.Format(time.RFC3339))
	}
	if t.Category != "" {
		fmt.Fprintf(&b, "Category: %s\n", t.Category)
	}
	b.WriteString("\n")
	body := strings.TrimLeft(schema.ParseBody(raw), "\r\n")
	if tickets.BodyTitle(body, t.Identifier) == "" {
		fmt.Fprintf(&b, "# %s\n\n", t.Title)
	}
	b.WriteString(body)
	return b.String()
}

// survey is what a project holds now for the Judge of one follow-up.
type survey struct {
	live   []tickets.Epic
	judged tickets.Location
	// duplicates are the rows the judged follow-up can be a duplicate of.
	duplicates []candidates.Candidate
}

func surveyOf(projects Projects, followUp tickets.Address) (survey, error) {
	var none survey
	rows, err := rowsOf(projects, followUp.Project)
	if err != nil {
		return none, err
	}
	judged, err := tickets.Locate(followUp.Project, rows.dir, rows.live, followUp)
	if err != nil {
		return none, err
	}
	// Only an older follow-up can be the one this duplicates; the address
	// breaks a tie, and the judged one is not older than itself.
	duplicates := slices.DeleteFunc(rows.all, func(c candidates.Candidate) bool {
		return c.Kind == candidates.KindFollowUp &&
			cmp.Or(c.Ticket.CreatedAt.Compare(judged.Ticket.CreatedAt), cmp.Compare(c.Address.String(), followUp.String())) >= 0
	})
	return survey{live: rows.live, judged: judged, duplicates: duplicates}, nil
}

// projectRows is the loaded epics of a project and its duplicate candidates.
type projectRows struct {
	dir  string
	live []tickets.Epic
	all  []candidates.Candidate
}

func rowsOf(projects Projects, project string) (projectRows, error) {
	var none projectRows
	dir, err := projects.Dir(project)
	if err != nil {
		return none, err
	}
	pf, err := projects.ProjectFile(dir)
	if err != nil {
		return none, err
	}
	live, err := tickets.LoadResolved(project, dir)
	if err != nil {
		return none, err
	}
	archived, err := tickets.LoadArchived(dir)
	if err != nil {
		return none, err
	}
	return projectRows{dir: dir, live: live, all: candidates.List(project, live, archived, noGit(pf))}, nil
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
