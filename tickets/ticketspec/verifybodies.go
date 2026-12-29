package ticketspec

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec/mocklist"
)

// VerifyTicket is a packed entry with its body.
type VerifyTicket struct {
	VerifyEntry
	Body string
}

// verifyBodyPrefix marks the manifest rows that verify-plan owns.
const verifyBodyPrefix = "verify-body-"

// BodyFileName is the body file written next to the manifest.
func (t VerifyTicket) BodyFileName() string { return verifyBodyPrefix + t.Slug + ".md" }

// BuildVerifyTickets packs the plan and writes each ticket's body from the
// spec. Verification entries, story texts and Mock states lines are copied word
// for word with `{{` escaped. Every problem is reported.
func BuildVerifyTickets(plan VerifyPlan, spec, specPath string) ([]VerifyTicket, error) {
	return BuildVerifyTicketBodies(plan, PackVerifyPlan(plan), spec, specPath, 1, nil)
}

// VerifyRecheck is a story's finding and its fix: a ticket or an inline commit.
type VerifyRecheck struct {
	Finding   string `yaml:"finding"`
	FixTicket string `yaml:"fix_ticket"`
	FixCommit string `yaml:"fix_commit"`
}

// BuildVerifyTicketBodies renders packed entries using the original spec text.
// Rechecks, when present, are keyed by story number.
func BuildVerifyTicketBodies(plan VerifyPlan, entries []VerifyEntry, spec, specPath string, round int, rechecks map[string]VerifyRecheck) ([]VerifyTicket, error) {
	stories, _ := SpecSection(spec, "User Stories")
	verification, ok := SpecSection(spec, "Verification")
	if !ok {
		return nil, fmt.Errorf("%s has no ## Verification section", specPath)
	}
	outOfScope, _ := SpecSection(spec, "Out of Scope")

	var errs []error
	byNumber := map[string]PlanStory{}
	for _, s := range plan.Stories {
		byNumber[s.Story] = s
	}
	lookup := func(s PlanStory) (text, entry string) {
		var ok bool
		if text, ok = SpecListItem(stories, s.Story); !ok {
			errs = append(errs, fmt.Errorf("story %s has no entry in ## User Stories of %s", s.Story, specPath))
		}
		if entry, ok = SpecVerificationEntry(verification, s.Story); !ok {
			errs = append(errs, fmt.Errorf("story %s has no entry in ## Verification of %s", s.Story, specPath))
		}
		return text, entry
	}

	// scenarioLine lists the distinct scenarios of a part's stories, in first-appearance order.
	scenarioLine := func(stories []string) string {
		var names []string
		for _, n := range stories {
			own := byNumber[n].Scenarios
			if len(own) == 0 {
				own = []string{plan.Scenario}
			}
			for _, name := range own {
				if name = strings.TrimSpace(name); name != "" && name != "none" && !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}
		return cmp.Or(strings.Join(names, ", "), "none")
	}
	var out []VerifyTicket
	for _, e := range entries {
		var b strings.Builder
		fmt.Fprintf(&b, "Round: %d\n", round)
		// A lone ticket's body has no Role line.
		if e.Role != RoleLone {
			fmt.Fprintf(&b, "Role: %s\n", e.Role)
		}
		switch e.Role {
		case RoleCollect:
			fmt.Fprintf(&b, "\nSpec: %s\n", specPath)
		default:
			fmt.Fprintf(&b, "\nSpec: %s\nFixture scenario: %s\n", specPath, scenarioLine(e.Stories))
			if e.Note != "" {
				fmt.Fprintf(&b, "\nNote: %s\n", e.Note)
			}
			var states, units []string
			var shared sharedBlocks
			var blocks strings.Builder
			for _, n := range e.Stories {
				units = append(units, schema.StoryKey(n))
				s := byNumber[n]
				text, entry := lookup(s)
				var verify string
				if _, numbered := SpecListItem(verification, n); numbered {
					verify = "Verification:\n\n" + fence(entry)
				} else {
					verify = fmt.Sprintf("Verification: Block %d in `%s`.", shared.add(entry, schema.StoryKey(n)), verificationBlocksHeading)
				}
				fmt.Fprintf(&blocks, "\n## Story %s (estimate %s)\n\nStory:\n\n%s\n\n%s\n", n, tokensK(storyTokens(s)), fence(text), verify)
				if recheck, ok := rechecks[n]; ok {
					finding := strings.ReplaceAll(EscapePlaceholders(recheck.Finding), "\n", "\n    ")
					fix := "Fix ticket: " + recheck.FixTicket
					if recheck.FixCommit != "" {
						fix = "Fix commit: " + recheck.FixCommit
					}
					fmt.Fprintf(&blocks, "\nFinding: %s\n\n%s\n", finding, fix)
				}
				fmt.Fprintf(&blocks, "\nRecord this story now, before the next one:\n\n%s\n",
					fence(schema.UnitRecordCommand("<addr>", schema.StoryKey(n))))
				for _, m := range s.MockStates {
					if !slices.Contains(states, m) {
						states = append(states, m)
					}
				}
			}
			if len(states) > 0 {
				blocks.WriteString("\n## Mock states\n")
				for _, m := range states {
					units = append(units, schema.MockStatesKey(m))
					lines := mocklist.Lines(verification, m)
					if len(lines) == 0 {
						errs = append(errs, fmt.Errorf("mock state %q has no line in the Mock states list of %s: "+
							"the list opens with a line starting %s and holds one `- ` bullet per state, "+
							"with the state name as its own comma or middle-dot field", m, specPath, mocklist.Marker))
					}
					fmt.Fprintf(&blocks, "\n(estimate %s)\n\n%s\n\nRecord this line now, before the next one:\n\n%s\n",
						tokensK(MockStateTokens), fence(strings.Join(lines, "\n")), fence(schema.UnitRecordCommand("<addr>", schema.MockStatesKey(m))))
				}
			}
			fmt.Fprintf(&b, "\n## Stories\n\n%s\n", schema.StoriesSection(units))
			shared.write(&b)
			b.WriteString(blocks.String())
		}
		if e.Role != RolePart && outOfScope != "" {
			fmt.Fprintf(&b, "\n## Out of Scope\n\n%s\n", EscapePlaceholders(outOfScope))
		}
		out = append(out, VerifyTicket{VerifyEntry: e, Body: b.String()})
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}

const verificationBlocksHeading = "## Verification blocks"

// sharedBlocks holds one ticket's group blocks, so each is printed once however
// many of its stories the ticket holds: part agents load the whole body.
type sharedBlocks []sharedBlock

type sharedBlock struct {
	text    string
	stories []string
}

// add records that story is covered by the block and returns the block's
// 1-based number in this ticket.
func (bs *sharedBlocks) add(text, story string) int {
	i := slices.IndexFunc(*bs, func(b sharedBlock) bool { return b.text == text })
	if i < 0 {
		i = len(*bs)
		*bs = append(*bs, sharedBlock{text: text})
	}
	(*bs)[i].stories = append((*bs)[i].stories, story)
	return i + 1
}

func (bs sharedBlocks) write(w *strings.Builder) {
	if len(bs) == 0 {
		return
	}
	fmt.Fprintf(w, "\n%s\n", verificationBlocksHeading)
	for i, b := range bs {
		heading, _, _ := strings.Cut(b.text, "\n")
		fmt.Fprintf(w, "\n### Block %d: %s\n\nCovers: %s\n\n%s\n",
			i+1, EscapePlaceholders(strings.Trim(heading, "# \t")), strings.Join(b.stories, ", "), fence(b.text))
	}
}

// rowValue is the value of key in a manifest row, or nil.
func rowValue(row *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(row.Content); i += 2 {
		if row.Content[i].Value == key {
			return row.Content[i+1]
		}
	}
	return nil
}

// rowSlice is the `slice` of a manifest row, or 0.
func rowSlice(row *yaml.Node) int {
	var n int
	if v := rowValue(row, "slice"); v != nil {
		_ = v.Decode(&n) // a bad value reads as no Slice
	}
	return n
}

// dropRows removes the rows of manifest that drop selects (it gets the row and
// its body, and may edit a row it keeps) and returns the body of each removed
// row.
func dropRows(manifest []byte, drop func(row *yaml.Node, body string) bool) (out []byte, bodies []string, err error) {
	doc, seq, err := parseEntryList(manifest)
	if err != nil || seq == nil {
		return manifest, nil, err
	}
	seq.Content = slices.DeleteFunc(seq.Content, func(item *yaml.Node) bool {
		if item.Kind != yaml.MappingNode {
			return false
		}
		var body string
		if v := rowValue(item, "body"); v != nil {
			body = v.Value
		}
		if !drop(item, body) {
			return false
		}
		bodies = append(bodies, body)
		return true
	})
	if len(seq.Content) == 0 && !isMappingForm(doc) {
		return nil, bodies, nil
	}
	out, err = yaml.Marshal(&doc)
	return out, bodies, err
}

// appendRows adds rows at the end of the entry list of manifest (possibly
// empty).
func appendRows(manifest []byte, rows []ManifestRow) ([]byte, error) {
	doc, seq, err := parseEntryList(manifest)
	if err != nil {
		return nil, err
	}
	if isMappingForm(doc) {
		if seq == nil {
			return nil, errors.New("manifest has no tickets list")
		}
		var add yaml.Node
		if err := add.Encode(rows); err != nil {
			return nil, err
		}
		seq.Content = append(seq.Content, add.Content...)
		seq.Style = 0 // an emptied list reads back as `[]`
		return yaml.Marshal(&doc)
	}
	// A bare list is extended as text, which leaves the earlier rows untouched.
	add, err := yaml.Marshal(rows)
	if err != nil {
		return nil, err
	}
	if len(manifest) > 0 && manifest[len(manifest)-1] != '\n' {
		manifest = append(manifest, '\n')
	}
	return append(manifest, add...), nil
}

// AppendManifest returns manifest (possibly empty) with one entry per ticket
// added at the end. The verify rows of the same Slice are dropped first, so a
// re-run replaces them instead of duplicating them. Without a split (Slice 0)
// every verify row is replaced; in a split, so is a verify row with no Slice.
func AppendManifest(manifest []byte, ts []VerifyTicket) ([]byte, error) {
	rows := make([]ManifestRow, 0, len(ts))
	slice := 0
	for _, t := range ts {
		slice = t.Slice
		rows = append(rows, ManifestRow{Slug: t.Slug, Type: t.Type, BlockedBy: t.BlockedBy, Slice: t.Slice, Window: t.ExpectedContextWindow, Body: t.BodyFileName()})
	}
	out, _, err := dropRows(manifest, func(row *yaml.Node, body string) bool {
		own := rowSlice(row)
		return strings.HasPrefix(body, verifyBodyPrefix) && (slice == 0 || own == 0 || own == slice)
	})
	if err != nil {
		return nil, err
	}
	return appendRows(out, rows)
}

// fence puts text in a code fence long enough to hold any backticks in it, so
// the text inside stays word for word. `{{` is escaped for publish.
func fence(text string) string {
	ticks := "```"
	for strings.Contains(text, ticks) {
		ticks += "`"
	}
	return ticks + "text\n" + EscapePlaceholders(text) + "\n" + ticks
}

func tokensK(n int) string { return fmt.Sprintf("%dK", n/1000) }
