package mockresults

import (
	"slices"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/schema"
)

// allowedParts is the parts VerifyUnits lists for r's mock, state and width. The
// verify ticket's own results never count.
func (o AddOptions) allowedParts(r Result) ([]string, error) {
	units, err := VerifyUnits(o.TicketPath, o.ProjectDir)
	if err != nil {
		return nil, err
	}
	for _, u := range units {
		if u.File == r.File && u.State == r.State && u.Width == r.Width {
			return u.Parts, nil
		}
	}
	return nil, nil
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
			diffs, err := RecordedDifferences(o.TicketPath, p)
			if err != nil {
				return body, err
			}
			for _, d := range diffs {
				name := d.Part + " " + d.Property
				if (o.Approved == nil || !o.Approved(body, p.File, p.State, d)) && !slices.Contains(res.Unapproved, name) {
					res.Unapproved = append(res.Unapproved, name)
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
