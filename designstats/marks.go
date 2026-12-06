package designstats

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/cmdrules"
)

// marks are the times at which a Design's steps start and ticket writing ends,
// each zero when no transcript shows it.
type marks struct {
	spec, review, writing, end time.Time
	// timed says whether the marks bound the steps. Without a publish or branch
	// mark, end is the last transcript line, which unrelated later work moves.
	timed bool
}

// seen holds every time a transcript shows each kind of mark.
type seen struct {
	specAgent, specCommand, review, writing, publish, branch []time.Time
}

func findMarks(agents []agent, project, mapName string) marks {
	var s seen
	var last time.Time
	refs := []string{mapName, project + ":" + mapName}
	for _, a := range agents {
		if a.end().After(last) {
			last = a.end()
		}
		switch a.kind {
		case mainAgent:
			for _, c := range a.calls {
				s.addCall(c, a.results, refs)
			}
		case specAgent:
			s.specAgent = append(s.specAgent, a.start())
		case firstReviewAgent:
			s.review = append(s.review, a.start())
		case writerAgent:
			s.writing = append(s.writing, a.start())
		}
	}

	var m marks
	m.spec = cmp.Or(earliest(s.specAgent, time.Time{}), earliest(s.specCommand, time.Time{}))
	if m.spec.IsZero() {
		return m
	}
	m.writing = earliest(s.writing, m.spec)
	endFrom := cmp.Or(m.writing, m.spec)
	closed := cmp.Or(earliest(s.publish, endFrom), earliest(s.branch, endFrom))
	m.timed = !m.writing.IsZero() && closed.After(m.spec)
	m.end = cmp.Or(closed, last)
	m.review = earliest(s.review, m.spec)
	if !m.writing.IsZero() && !m.review.Before(m.writing) {
		m.review = time.Time{}
	}
	return m
}

// earliest is the first of times at or after notBefore, zero when there is none.
func earliest(times []time.Time, notBefore time.Time) time.Time {
	var first time.Time
	for _, t := range times {
		if !t.Before(notBefore) && (first.IsZero() || t.Before(first)) {
			first = t
		}
	}
	return first
}

// windows splits spec start..end between the steps that have a mark.
func (m marks) windows() []window {
	var out []window
	for _, w := range []window{
		{specStep, span{from: m.spec}},
		{reviewStep, span{from: m.review}},
		{writingStep, span{from: m.writing}},
	} {
		if w.from.IsZero() {
			continue
		}
		if len(out) > 0 {
			out[len(out)-1].to = w.from
		}
		w.to = m.end
		out = append(out, w)
	}
	return out
}

// addCall records the marks one main-session tool call shows.
func (s *seen) addCall(c toolCall, results map[string]toolResult, refs []string) {
	target := cmp.Or(c.input.FilePath, c.input.Skill, c.input.Command)
	if strings.Contains(target, "gx-to-tickets") && (c.name == "Read" || c.name == "Skill" || strings.Contains(target, "SKILL.md")) {
		s.writing = append(s.writing, c.at)
	}
	if c.name != "Bash" {
		return
	}
	result, hasResult := results[c.id]
	for _, words := range cmdrules.SimpleCommands(cmdrules.WithoutHeredocBodies(c.input.Command)) {
		words = gxArgs(words)
		switch {
		case startsWith(words, "agent", "step", "spec"):
			s.specCommand = append(s.specCommand, c.at)
		case startsWith(words, "agent", "step", "create-tickets"):
			s.writing = append(s.writing, c.at)
		case len(words) < 3 || words[0] != "tickets":
		case words[1] == "draft" && isMapOrImpl(words[2], refs):
			s.writing = append(s.writing, c.at)
		case words[1] == "publish" && isImpl(words[2], refs):
			if hasResult && !result.failed && !slices.Contains(words, "--dry-run") {
				s.publish = append(s.publish, result.at)
			}
		case words[1] == "set" && slices.Contains(refs, words[2]) && !result.failed:
			switch designStep(words) {
			case "review":
				s.review = append(s.review, c.at)
			case "create-tickets":
				s.writing = append(s.writing, c.at)
			case "branch":
				s.branch = append(s.branch, c.at)
			}
		}
	}
}

// gxArgs is the unquoted arguments of a simple command that runs gx, else nil.
func gxArgs(words []string) []string {
	words = cmdrules.WithoutCommandPrefixes(words)
	for len(words) > 0 && (words[0] == "rtk" || words[0] == "proxy") {
		words = words[1:]
	}
	if len(words) == 0 || words[0] != "gx" {
		return nil
	}
	args := make([]string, 0, len(words)-1)
	for _, w := range words[1:] {
		args = append(args, cmdrules.Unquote(w))
	}
	return args
}

func startsWith(words []string, prefix ...string) bool {
	return len(words) >= len(prefix) && slices.Equal(words[:len(prefix)], prefix)
}

// isImpl is the one literal "-impl" left in product runtime code: old session
// transcripts always hold that name, so the Slice list cannot replace it.
func isImpl(word string, refs []string) bool {
	name, ok := strings.CutSuffix(word, "-impl")
	return ok && slices.Contains(refs, name)
}

func isMapOrImpl(word string, refs []string) bool {
	return slices.Contains(refs, word) || isImpl(word, refs)
}

func designStep(words []string) string {
	for i, w := range words {
		if value, ok := strings.CutPrefix(w, "--design-step="); ok {
			return value
		}
		if w == "--design-step" && i+1 < len(words) {
			return words[i+1]
		}
	}
	return ""
}
