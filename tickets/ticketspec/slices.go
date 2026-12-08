package ticketspec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// DraftSlice is one Slice of a draft plan.
type DraftSlice struct {
	Title    string `yaml:"title"`
	Delivers string `yaml:"delivers"`
	// Stories are the user story numbers of the spec that the Slice completes.
	Stories  []string `yaml:"stories"`
	Refactor bool     `yaml:"refactor"`
	// Tickets are slugs of the plan.
	Tickets []string `yaml:"tickets"`
	// Reason keeps a Slice above the size limit whole.
	Reason string `yaml:"reason"`
	// Needs are the titles of the earlier Slices this one depends on.
	Needs []string `yaml:"needs"`
}

// SpecPath is the spec of a Design, relative to the checkout root.
func SpecPath(design string) string { return filepath.Join("docs", "specs", design+".md") }

// SpecStories lists the user story numbers of the Design's spec under root.
func SpecStories(root, design string) ([]string, error) {
	path := SpecPath(design)
	spec, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		return nil, fmt.Errorf("a split needs the Design's spec %s: %w", path, err)
	}
	section, ok := SpecSection(string(spec), "User Stories")
	if !ok {
		return nil, fmt.Errorf("%s has no ## User Stories section", path)
	}
	out := []string{} // non-nil: a section with no stories still has none to list
	for line := range strings.SplitSeq(section, "\n") {
		if m := specItemRe.FindStringSubmatch(line); m != nil {
			out = append(out, m[1])
		}
	}
	return out, nil
}

// SliceTickets returns the plan's tickets of Slice i.
func (p DraftPlan) SliceTickets(i int) []DraftTicket {
	var out []DraftTicket
	for _, t := range p.Tickets {
		if slices.Contains(p.Slices[i].Tickets, t.Slug) {
			out = append(out, t)
		}
	}
	return out
}

// SliceOf maps each ticket slug to the 1-based position of its Slice.
func (p DraftPlan) SliceOf() map[string]int {
	out := map[string]int{}
	for i, s := range p.Slices {
		for _, slug := range s.Tickets {
			out[slug] = i + 1
		}
	}
	return out
}

// Split is what the plan's manifest says about Slices.
func (p DraftPlan) Split() ManifestSplit {
	out := ManifestSplit{NoSplitReason: strings.TrimSpace(p.NoSplitReason)}
	for _, s := range p.Slices {
		out.Slices = append(out.Slices, SliceRecord{Title: s.Title, Delivers: s.Delivers, Stories: s.Stories, Refactor: s.Refactor, Reason: s.Reason})
	}
	return out
}

// CheckSlices reports every problem of the plan's split. stories are those of
// the spec; nil, when there is no spec to read, skips the story coverage.
func (p DraftPlan) CheckSlices(stories []string) error {
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if len(p.Slices) < 2 {
		fail("slices: a split has at least 2 Slices; leave `slices` out for one")
	}
	if strings.TrimSpace(p.NoSplitReason) != "" {
		fail("slices: drop no_split_reason: the plan is split")
	}

	planned := map[string]bool{}
	for _, t := range p.Tickets {
		planned[t.Slug] = true
	}
	inSlices := map[string]int{}
	listed := map[string]int{}
	titleAt := map[string]int{}
	sliceName := func(i int) string {
		if title := p.Slices[i].Title; strings.TrimSpace(title) != "" {
			return fmt.Sprintf("Slice %d %q", i+1, title)
		}
		return fmt.Sprintf("Slice %d", i+1)
	}
	for i, s := range p.Slices {
		name := sliceName(i)
		if strings.TrimSpace(s.Title) == "" {
			fail("%s: title is required", name)
		}
		for _, need := range s.Needs {
			if _, earlier := titleAt[need]; !earlier {
				fail("%s: needs %q, which is no earlier Slice", name, need)
			}
		}
		if at, taken := titleAt[s.Title]; taken {
			fail("%s: Slice %d has the same title", name, at)
		} else {
			titleAt[s.Title] = i + 1
		}
		if strings.TrimSpace(s.Delivers) == "" || strings.Contains(strings.TrimSpace(s.Delivers), "\n") {
			fail("%s: delivers is required, on one line", name)
		}
		switch {
		case s.Refactor && len(s.Stories) > 0:
			fail("%s: a refactor Slice lists no story", name)
		case !s.Refactor && len(s.Stories) == 0:
			fail("%s: list its stories, or set refactor: true", name)
		}
		for _, story := range s.Stories {
			listed[story]++
			if stories != nil && listed[story] == 1 && !slices.Contains(stories, story) {
				fail("%s: story %s is not in the spec", name, story)
			}
		}
		if len(s.Tickets) == 0 {
			fail("%s: names no ticket", name)
		}
		for _, slug := range s.Tickets {
			if !planned[slug] {
				fail("%s: the plan has no ticket %q", name, slug)
			}
			inSlices[slug]++
		}
		if size := EstimatePlanSize(p.SliceTickets(i)); size.Files > SplitLimitFiles && strings.TrimSpace(s.Reason) == "" {
			fail("%s: %s, over the limit of %d code files: split it, or give its reason", name, size, SplitLimitFiles)
		}
	}
	for _, story := range stories {
		switch n := listed[story]; {
		case n == 0:
			fail("story %s is in no Slice", story)
		case n > 1:
			fail("story %s is listed %d times", story, n)
		}
	}
	sliceOf := p.SliceOf()
	for _, t := range p.Tickets {
		switch n := inSlices[t.Slug]; {
		case n == 0:
			fail("%s is in no Slice", t.Slug)
		case n > 1:
			fail("%s is in %d Slices", t.Slug, n)
		}
		for _, ref := range t.BlockedBy {
			own, other := sliceOf[t.Slug], sliceOf[ref]
			switch {
			case own == 0 || other == 0 || other == own:
			case other > own:
				fail("%s is blocked by %s, a ticket of a later Slice", t.Slug, ref)
			case !slices.Contains(p.Slices[own-1].Needs, p.Slices[other-1].Title):
				fail("%s does not need %s, but its ticket %s is blocked by %s: add it to `needs`", sliceName(own-1), sliceName(other-1), t.Slug, ref)
			}
		}
	}
	return errors.Join(errs...)
}
