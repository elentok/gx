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
	// start is the first line of the Design's main session, and resolve the
	// first time the Design moved to resolving tickets; both zero when no
	// transcript shows them.
	start, resolve time.Time
	// grills are the spans of the Person's answers, cut out of the steps they
	// fall in. tickets are the Design's own tickets' windows.
	grills  []window
	tickets []typedWindow
	// timed says whether the marks bound the steps. Without a publish or branch
	// mark, end is the last transcript line, which unrelated later work moves.
	timed bool
}

// seen holds every time a transcript shows each kind of mark.
type seen struct {
	specAgent, specCommand, review, writing, publish, branch []time.Time
	// stepSets is every design step the main sessions set, in call order.
	stepSets []stepSet
}

type stepSet struct {
	at   time.Time
	step string
}

// typedWindow is the time one of a Design's tickets was open.
type typedWindow struct {
	typ string
	span
}

func findMarks(agents []agent, project, mapName string) marks {
	var s seen
	var last, start time.Time
	refs := []string{mapName, project + ":" + mapName}
	for _, a := range agents {
		if a.end().After(last) {
			last = a.end()
		}
		switch a.kind {
		case mainAgent:
			if start.IsZero() || a.start().Before(start) {
				start = a.start()
			}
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
	if start.Before(m.spec) {
		m.start = start
		for _, set := range s.stepSets {
			if set.step == "resolve-tickets" && set.at.Before(m.spec) && (m.resolve.IsZero() || set.at.Before(m.resolve)) {
				m.resolve = set.at
			}
		}
	}
	m.grills = grillWindows(agents, s.stepSets, m)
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
	if len(out) > 0 && !m.start.IsZero() {
		chartTo := cmp.Or(m.resolve, m.spec)
		pre := []window{{chartStep, span{m.start, chartTo}}}
		if !m.resolve.IsZero() {
			pre = append(pre, window{ticketsStep, span{m.resolve, m.spec}})
		}
		out = append(pre, out...)
	}
	return carve(out, m.grills)
}

// carve cuts the spans of extra out of base, and adds them as windows of their
// own. The result is in time order.
func carve(base, extra []window) []window {
	var out []window
	for _, w := range base {
		pieces := []window{w}
		for _, x := range extra {
			var next []window
			for _, p := range pieces {
				if !x.to.After(p.from) || !x.from.Before(p.to) {
					next = append(next, p)
					continue
				}
				if x.from.After(p.from) {
					next = append(next, window{p.step, span{p.from, x.from}})
				}
				if x.to.Before(p.to) {
					next = append(next, window{p.step, span{x.to, p.to}})
				}
			}
			pieces = next
		}
		out = append(out, pieces...)
		for _, x := range extra {
			if in := x.within(w.span); in.to.After(in.from) {
				out = append(out, window{x.step, in})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b window) int { return a.from.Compare(b.from) })
	return out
}

// grillWindows finds the spans where the Person answered: the gaps between the
// spec writer's runs, before the review, and the time the design step was
// grill-findings.
func grillWindows(agents []agent, sets []stepSet, m marks) []window {
	var out []window
	if m.spec.IsZero() {
		return out
	}
	specEnd := cmp.Or(m.review, m.writing, m.end)
	var runs []span
	for _, a := range agents {
		if a.kind != specAgent {
			continue
		}
		runs = append(runs, span{a.start(), a.end()})
		for i := 1; i < len(a.lines); i++ {
			if a.lines[i].afterWait {
				out = append(out, window{specGrillStep, span{a.lines[i-1].at, a.lines[i].at}.within(span{m.spec, specEnd})})
			}
		}
	}
	slices.SortFunc(runs, func(a, b span) int { return a.from.Compare(b.from) })
	for i := 1; i < len(runs); i++ {
		if runs[i].from.After(runs[i-1].to) {
			out = append(out, window{specGrillStep, span{runs[i-1].to, runs[i].from}.within(span{m.spec, specEnd})})
		}
	}
	sorted := slices.Clone(sets)
	slices.SortStableFunc(sorted, func(a, b stepSet) int { return a.at.Compare(b.at) })
	for i, set := range sorted {
		if set.step != "grill-findings" {
			continue
		}
		to := cmp.Or(m.writing, m.end)
		for _, next := range sorted[i+1:] {
			if next.step != "grill-findings" {
				to = next.at
				break
			}
		}
		if in := (span{set.at, to}).within(span{m.spec, m.end}); in.to.After(in.from) {
			out = append(out, window{findingsGrillStep, in})
		}
	}
	return slices.DeleteFunc(out, func(w window) bool { return !w.to.After(w.from) })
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
			if step := designStep(words); step != "" {
				s.stepSets = append(s.stepSets, stepSet{c.at, step})
			}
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
