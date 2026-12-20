package mockresults

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// allowedParts is the parts that the implement tickets of the verify ticket's
// epic list in their "## Mock check" for r's mock, state and width. Another
// epic's tickets and the verify ticket's own results never count.
func (o AddOptions) allowedParts(r Result) ([]string, error) {
	issues := filepath.Dir(o.TicketPath)
	entries, err := os.ReadDir(issues)
	if err != nil {
		return nil, err
	}
	var parts []string
	for _, e := range entries {
		path := filepath.Join(issues, e.Name())
		if e.IsDir() || filepath.Ext(path) != ".md" || path == o.TicketPath {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if t, err := schema.ParseTicketFromRaw(string(raw), path); err != nil || t.Type != schema.TypeImplement {
			continue
		}
		for _, u := range mockmisses.Units(o.ProjectDir, schema.ParseBody(string(raw))) {
			if u.File == r.File && u.State == r.State && u.Width == r.Width {
				parts = append(parts, u.Parts...)
			}
		}
	}
	slices.Sort(parts)
	return slices.Compact(parts), nil
}

// settleRow writes the row's "## Results" line and "## Verified" entry once
// every allowed part of r's row is recorded in body, and rewrites them on a
// re-record. Until then body is returned as it is.
func (o AddOptions) settleRow(body string, r Result) (string, error) {
	allowed, err := o.allowedParts(r)
	if err != nil {
		return body, err
	}
	var got []schema.MockPartResult
	for line := range strings.Lines(schema.Section(body, Heading)) {
		p, ok := ParseLine(line)
		if !ok || p.File != r.File || p.State != r.State || p.Width != r.Width {
			continue
		}
		res := schema.MockPartResult{Part: p.Part, Verdict: p.Verdict, Note: p.Note}
		if p.Verdict == "fail" {
			for _, d := range Differences(p.Note) {
				if o.Approved == nil || !o.Approved(body, p.File, p.State, d.Part, d.Property) {
					res.Unapproved = append(res.Unapproved, d.Part+" "+d.Property)
				}
			}
		}
		got = append(got, res)
	}
	verdict, note, done := schema.MockRowVerdict(allowed, got)
	if !done {
		return body, nil
	}
	head, err := git.RevParse(o.WorktreeDir, "HEAD")
	if err != nil {
		return body, err
	}
	return schema.RecordMockRow(body, r.State, schema.MockRowLabel(r.File, r.State, r.Width), verdict, note, head)
}
