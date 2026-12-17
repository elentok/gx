package limitseed

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/transcript"
)

// ClaudeTurn is one assistant response of a transcript. Its request and message
// IDs are derived from ID, so every turn is its own response, unless Request or
// Message is set to share that one component with another turn. The same ID in
// two files is two copies of one response.
type ClaudeTurn struct {
	At                                   time.Time
	ID, Model                            string
	Input, CacheWrite, CacheRead, Output int
	// Request and Message replace the derived component.
	Request, Message string
	// NoRequest writes the line without a request ID: a partial identity.
	NoRequest bool
}

// RequestID is the recorded request ID, "" for a partial identity.
func (t ClaudeTurn) RequestID() string {
	switch {
	case t.NoRequest:
		return ""
	case t.Request != "":
		return t.Request
	}
	return "req_" + t.ID
}

// MessageID is the recorded message ID.
func (t ClaudeTurn) MessageID() string {
	if t.Message != "" {
		return t.Message
	}
	return "msg_" + t.ID
}

// ClaudeTranscript is one Claude transcript file in recorded format. Project,
// Group and Reason are the expected attribution of its usage, for the test: the
// seed itself only writes the file.
type ClaudeTranscript struct {
	// Session is the root's session ID, the transcript's file name.
	Session string
	// Child, when set, makes this a subagent file of Session.
	Child string
	// Cwd names the project directory the file lives in.
	Cwd string
	// Opening is the plain-text first user line; empty writes none.
	Opening string
	// OpeningCwd is the directory the opening records.
	OpeningCwd string
	// Ticket maps the root to a ticket through session_ids ("epic/id"), "" for none.
	Ticket string
	// ViaConversation maps the root to the project through a conversation record.
	ViaConversation bool
	Project, Group  string
	Reason          string
	// Late files are written by the test after the server started.
	Late  bool
	Turns []ClaudeTurn
}

// ClaudeUsage is the Claude transcript data of a shape: the transcripts and the
// coverage the collector recorded for the days before the server started.
type ClaudeUsage struct {
	Transcripts []ClaudeTranscript
	Observed    []tokenledger.Interval
	Gaps        []tokenledger.Interval
}

// Path is where the transcript file lives under a Claude home.
func (t ClaudeTranscript) Path(home string) string {
	root := transcript.PathIn(home, t.Cwd, t.Session)
	if t.Child == "" {
		return root
	}
	return filepath.Join(filepath.Dir(root), t.Session, "subagents", "agent-"+t.Child+".jsonl")
}

// Write writes the transcript file, replacing an earlier one.
func (t ClaudeTranscript) Write(home string) error {
	var lines []any
	if t.Opening != "" {
		lines = append(lines, map[string]any{
			"type": "user", "cwd": t.OpeningCwd,
			"message": map[string]any{"role": "user", "content": t.Opening},
		})
	}
	for _, turn := range t.Turns {
		line := map[string]any{
			"type":      "assistant",
			"timestamp": turn.At.UTC().Format(time.RFC3339),
			"message": map[string]any{
				"id": turn.MessageID(), "model": turn.Model,
				"usage": map[string]any{
					"input_tokens": turn.Input, "output_tokens": turn.Output,
					"cache_creation_input_tokens": turn.CacheWrite, "cache_read_input_tokens": turn.CacheRead,
				},
			},
		}
		if id := turn.RequestID(); id != "" {
			line["requestId"] = id
		}
		lines = append(lines, line)
	}
	var out []byte
	for _, l := range lines {
		b, err := json.Marshal(l)
		if err != nil {
			return err
		}
		out = append(append(out, b...), '\n')
	}
	path := t.Path(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644)
}

// Seed writes the non-late transcripts under home and the coverage of the days
// before the server started. home must be the string the server reads as its
// Claude home.
func (u *ClaudeUsage) Seed(home, stateDir string) error {
	for _, t := range u.Transcripts {
		if t.Late {
			continue
		}
		if err := t.Write(home); err != nil {
			return err
		}
	}
	return tokenledger.OpenClaude(stateDir).Commit(tokenledger.ClaudeCommit{Store: home, Observed: u.Observed, Gaps: u.Gaps})
}

// ClaudeDays are the local-day offsets the Claude seed puts usage on.
type ClaudeDays struct {
	// Boundary is the first day of a 30-day range.
	Boundary int
	// Saturday, Sunday and Monday surround the latest Sunday that is at least
	// two days ago, so a weekly bucket is partial.
	Saturday, Sunday, Monday int
	// ObservedZero has full coverage and no usage, Unavailable has neither;
	// Interrupted has usage and a gap.
	ObservedZero, Unavailable, Interrupted int
}

// ClaudeDaysAt places the days relative to now.
func ClaudeDaysAt(now time.Time) ClaudeDays {
	sunday := int(now.Weekday())
	if sunday < 2 {
		sunday += 7
	}
	d := ClaudeDays{Boundary: 29, Saturday: sunday + 1, Sunday: sunday, Monday: sunday - 1, ObservedZero: 20, Interrupted: 12}
	// The unavailable day sits alone in its week: the boundary, zero and
	// interrupted weeks hold no unavailable date.
	week := func(ago int) int { return (ago-sunday+13)/7 - 2 }
	for u := 1; u < d.Boundary; u++ {
		if week(u) != week(d.Boundary) && week(u) != week(d.ObservedZero) && week(u) != week(d.Interrupted) && !d.hasUsage(u) {
			d.Unavailable = u
			return d
		}
	}
	panic("limitseed: no day for the unavailable date")
}

// hasUsage reports whether the seed puts usage on the day that many days ago.
func (d ClaudeDays) hasUsage(ago int) bool {
	return ago == d.Boundary || ago == d.Saturday || ago == d.Sunday || ago == d.Monday || ago == d.Interrupted
}

// ObservedThrough is what the Claude collector observed for every local day
// from `from`'s day through today: one interval from local midnight of `from`'s
// day to the local midnight after today. Whole days with no gaps read as fully
// observed, so no day is hatched.
//
// The end is fixed at seed time (tomorrow's midnight then). A view after the
// next local midnight shows that new day as unobserved (claim C28, from a code
// read, not verified by a run).
func ObservedThrough(now, from time.Time) tokenledger.Interval {
	return tokenledger.Interval{Start: LocalMidnight(from), End: LocalMidnight(now).AddDate(0, 0, 1)}
}

// claudeAt is a time on the day that many days ago: noon, or its first minute
// when noon is still ahead.
func claudeAt(now time.Time, ago int) time.Time {
	midnight := LocalMidnight(now).AddDate(0, 0, -ago)
	if noon := midnight.Add(12 * time.Hour); !noon.After(now) {
		return noon
	}
	return midnight.Add(time.Minute)
}

// ClaudeSeed is the Claude usage of the stats-page and live shapes. Its late
// transcripts are for today. The model of one turn is unknown to the price
// table, which prices it as Sonnet.
func ClaudeSeed(now time.Time) *ClaudeUsage { return claudeSeed(now, false) }

// ClaudeSeedWithOpenings is ClaudeSeed plus roots that join no ticket but whose
// opening names a group. The live shape leaves them out: its flows expect all
// usage to be Other.
func ClaudeSeedWithOpenings(now time.Time) *ClaudeUsage { return claudeSeed(now, true) }

func claudeSeed(now time.Time, openings bool) *ClaudeUsage {
	d := ClaudeDaysAt(now)
	const cwd = "/work/fixture"
	n := 0
	turn := func(ago int, model string, in, cw, cr, out int) ClaudeTurn {
		n++
		return ClaudeTurn{At: claudeAt(now, ago), ID: fmt.Sprintf("seed%02d", n), Model: model, Input: in, CacheWrite: cw, CacheRead: cr, Output: out}
	}
	const sonnet, unknown = "claude-sonnet-4-5", "claude-unheard-of-9"
	day := func(ago int) tokenledger.Interval {
		start := LocalMidnight(now).AddDate(0, 0, -ago)
		return tokenledger.Interval{Start: start, End: start.AddDate(0, 0, 1)}
	}
	// The overlap records sit on days that already hold usage, so no new day
	// changes its coverage. Saturday's last minute and Sunday's first minute
	// are two copies of one response across midnight.
	named := func(ago int, id, model string, out int) ClaudeTurn {
		return ClaudeTurn{At: claudeAt(now, ago), ID: id, Model: model, Input: 500, CacheWrite: 2_000, CacheRead: 9_000, Output: out}
	}
	sundayStart := LocalMidnight(now).AddDate(0, 0, -d.Sunday)
	midnight := named(d.Saturday, "midnight", sonnet, 330)
	midnight.At = sundayStart.Add(-time.Minute)
	midnightCopy := midnight
	midnightCopy.At = sundayStart.Add(time.Minute)
	dup := named(d.Monday, "dup", sonnet, 280)
	shared := named(d.Monday, "shared-a", sonnet, 120)
	sharedRequest := named(d.Monday, "shared-b", sonnet, 140)
	sharedRequest.Request = shared.RequestID()
	sharedMessage := named(d.Monday, "shared-c", sonnet, 160)
	sharedMessage.Message = shared.MessageID()
	partial := named(d.Interrupted, "partial", sonnet, 90)
	partial.NoRequest = true
	grow := named(d.Monday, "grow", sonnet, 100)
	grown := grow
	grown.Output = 400
	afterPrune := named(0, "after-prune", sonnet, 210)
	// Every other day is observed, so a week is flagged unavailable only when it holds the unavailable day. The
	// days with usage stay partial, except the boundary, which is observed.
	observed := []tokenledger.Interval{day(d.Boundary)}
	for ago := 1; ago < d.Boundary; ago++ {
		if ago != d.Unavailable && !d.hasUsage(ago) {
			observed = append(observed, day(ago))
		}
	}
	u := &ClaudeUsage{
		Transcripts: []ClaudeTranscript{
			{Session: "seed-dup", Cwd: cwd, Ticket: "checkout/01", Project: Project, Group: tokenledger.GroupQueueImplement, Turns: []ClaudeTurn{
				dup, shared, sharedRequest, sharedMessage, midnight, partial, grow,
			}},
			{Session: "seed-dup", Child: "copies", Cwd: cwd, Project: Project, Group: tokenledger.GroupQueueImplement, Turns: []ClaudeTurn{
				dup, midnightCopy,
			}},
			// The later, more complete copy of grow, and a response collected after the sources are pruned.
			{Session: "seed-dup", Child: "grown", Cwd: cwd, Late: true, Project: Project, Group: tokenledger.GroupQueueImplement, Turns: []ClaudeTurn{grown}},
			{Session: "seed-dup", Child: "after-prune", Cwd: cwd, Late: true, Project: Project, Group: tokenledger.GroupQueueImplement, Turns: []ClaudeTurn{afterPrune}},
			{Session: "seed-impl", Cwd: cwd, Ticket: "checkout/01", Project: Project, Group: tokenledger.GroupQueueImplement, Turns: []ClaudeTurn{
				turn(d.Boundary, sonnet, 1_200, 30_000, 90_000, 2_500),
				turn(d.Sunday, sonnet, 800, 12_000, 60_000, 1_900),
				turn(d.Interrupted, unknown, 500, 4_000, 20_000, 700),
			}},
			{Session: "seed-impl", Child: "helper", Cwd: cwd, Project: Project, Group: tokenledger.GroupQueueImplement, Turns: []ClaudeTurn{
				turn(d.Monday, sonnet, 300, 5_000, 25_000, 600),
			}},
			{Session: "seed-review", Cwd: cwd, Ticket: "checkout/02", Project: Project, Group: tokenledger.GroupCodeReview, Turns: []ClaudeTurn{
				turn(d.Saturday, sonnet, 900, 8_000, 40_000, 1_100),
			}},
			{Session: "seed-docs", Cwd: cwd, Ticket: "search/01", Project: "docs-site", Group: tokenledger.GroupQueueVerify, Turns: []ClaudeTurn{
				turn(d.Monday, sonnet, 700, 6_000, 30_000, 800),
			}},
			{Session: "seed-noopen", Cwd: cwd, ViaConversation: true, Project: Project, Group: tokenledger.GroupOther, Reason: "missing opening", Turns: []ClaudeTurn{
				turn(d.Monday, sonnet, 400, 3_000, 10_000, 500),
			}},
			{Session: "seed-unknown", Cwd: cwd, Opening: "hello there", OpeningCwd: "/work/elsewhere", ViaConversation: true, Project: Project, Group: tokenledger.GroupOther, Reason: "unknown launch", Turns: []ClaudeTurn{
				turn(d.Sunday, sonnet, 600, 2_000, 15_000, 450),
			}},
			{Session: "seed-orphan", Cwd: cwd, Opening: "who am I", OpeningCwd: "/work/elsewhere", Project: "", Group: tokenledger.GroupOther, Reason: "unknown launch", Turns: []ClaudeTurn{
				turn(d.Saturday, sonnet, 350, 1_500, 9_000, 300),
			}},
			{Session: "seed-late", Cwd: cwd, Ticket: "checkout/03", Late: true, Project: Project, Group: tokenledger.GroupQueueImplement, Turns: []ClaudeTurn{
				turn(0, sonnet, 1_000, 7_000, 35_000, 1_300),
			}},
			{Session: "seed-late", Child: "late-helper", Cwd: cwd, Late: true, Project: Project, Group: tokenledger.GroupQueueImplement, Turns: []ClaudeTurn{
				turn(0, sonnet, 250, 2_000, 8_000, 420),
			}},
		},
		Observed: observed,
		// The usage days stay partial. A gap on each also stretches the stored
		// coverage span to them; past the last observed day, a day with usage
		// would otherwise default to observed (on a Wednesday that is Saturday on).
		Gaps: []tokenledger.Interval{day(d.Interrupted), day(d.Saturday), day(d.Sunday), day(d.Monday)},
	}
	if !openings {
		return u
	}
	// Recognized openings attribute on the opening text alone: a Design Continue
	// (command tags), a Chart handoff (a fresh conversation that opens with the
	// plain slash command), a Judge signature and a finer group.
	open := func(session, opening, group string, t ClaudeTurn) ClaudeTranscript {
		return ClaudeTranscript{Session: session, Cwd: cwd, Opening: opening, OpeningCwd: cwd, Group: group, Turns: []ClaudeTurn{t}}
	}
	u.Transcripts = append(u.Transcripts,
		open("seed-design-continue", "<command-message>gx-design</command-message>\n<command-name>/gx-design</command-name>", tokenledger.GroupDesign, turn(d.Monday, sonnet, 520, 4_100, 21_000, 640)),
		open("seed-chart-handoff", "/gx-design", tokenledger.GroupDesign, turn(d.Sunday, sonnet, 430, 3_300, 17_000, 510)),
		open("seed-judge", skills.JudgeSignature+"\nsubmit_result tool.", tokenledger.GroupJudge, turn(d.Saturday, sonnet, 260, 2_700, 12_000, 390)),
		open("seed-investigate", "/gx-investigate why", tokenledger.GroupInvestigate, turn(d.Monday, sonnet, 310, 2_200, 11_000, 280)),
	)
	return u
}
