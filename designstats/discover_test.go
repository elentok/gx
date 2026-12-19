package designstats_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/tickets/schema"
)

const otherCwd = "/code/demo/main"

// seedSession writes one session of the Claude home, run in cwd, whose one
// response starts the spec step and also makes calls: so the spec step is
// measured exactly when the session is taken.
func seedSession(t *testing.T, homes designstats.Homes, id, cwd, messageID string, calls ...line) {
	t.Helper()
	first := prompt(0)
	first["cwd"] = cwd
	calls = append([]line{bash("spec", "gx agent step spec")}, calls...)
	writeTranscript(t, filepath.Join(homes.Claude, ".claude", "projects", "slug", id+".jsonl"),
		first, response(10, messageID, calls...))
}

func seedRecord(t *testing.T, homes designstats.Homes, id, ticket string) {
	t.Helper()
	if err := conversations.Save(homes.Conversations, conversations.Record{ID: id, Harness: "claude", Ticket: ticket}); err != nil {
		t.Fatal(err)
	}
}

func newHomes(t *testing.T) designstats.Homes {
	t.Helper()
	return designstats.Homes{Claude: t.TempDir(), Conversations: t.TempDir()}
}

func measureDesign(t *testing.T, homes designstats.Homes) schema.DesignStats {
	t.Helper()
	got, err := designstats.Measure(homes, "demo", "shiny", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// designMain writes a main transcript recorded against demo:shiny.
func designMain(t *testing.T, homes designstats.Homes, id string, lines ...line) string {
	t.Helper()
	seedRecord(t, homes, id, "demo:shiny")
	return writeTranscript(t, filepath.Join(homes.Claude, ".claude", "projects", "p", id+".jsonl"), lines...)
}

func TestMeasure_TimedOnlyWithAPublishOrBranchMark(t *testing.T) {
	t.Parallel()
	for command, want := range map[string]bool{
		"ls":                            false,
		"gx tickets publish shiny-impl": true,
		"gx tickets set shiny --design-step branch": true,
	} {
		homes := newHomes(t)
		designMain(t, homes, "main",
			prompt(0),
			response(10, "m1", bash("c1", "gx agent step spec")),
			result(11, "c1"),
			response(20, "m2", bash("c2", "gx agent step create-tickets")),
			result(21, "c2"),
			response(30, "m3", bash("c3", command)),
			result(31, "c3"),
		)
		if got := measureDesign(t, homes).Timed; got != want {
			t.Errorf("%q: timed = %v, want %v", command, got, want)
		}
	}
}

func TestMeasure_SplitWritersGetAStandInNumber(t *testing.T) {
	t.Parallel()
	homes := newHomes(t)
	main := designMain(t, homes, "main",
		prompt(0),
		response(10, "m1", bash("c1", "gx agent step spec")),
		result(11, "c1"),
		response(500, "m2"),
	)
	writeSubagent(t, main, "agent-late", "split two ticket bodies", prompt(300), response(340, "late"))
	writeSubagent(t, main, "agent-w2", "writer 2", prompt(200), response(220, "w2"))
	writeSubagent(t, main, "agent-early", "split two ticket bodies", prompt(100), response(110, "early"))

	got := measureDesign(t, homes).Writers

	if len(got) != 3 {
		t.Fatalf("writers = %+v, want writer 2 and both splitters", got)
	}
	// The splitters follow the highest writer number, in start order.
	for i, want := range []struct{ writer, seconds int }{{2, 20}, {3, 10}, {4, 40}} {
		if got[i].Writer != want.writer || got[i].Seconds == nil || *got[i].Seconds != want.seconds {
			t.Errorf("writer %d = %+v, want number %d with %ds", i, got[i], want.writer, want.seconds)
		}
	}
}

func TestMeasure_FindsTheDesignsSessions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		cwd  string
		// ticket is the session's conversation record, none when empty.
		ticket  string
		command string
		taken   bool
	}{
		{name: "record of the map", cwd: otherCwd, ticket: "demo:shiny", taken: true},
		{name: "record of a map ticket", cwd: otherCwd, ticket: "demo:shiny/03", taken: true},
		{name: "record of another map", cwd: otherCwd, ticket: "demo:shinier"},
		{name: "record of another project", cwd: otherCwd, ticket: "other:shiny"},
		{name: "design worktree", cwd: "/code/demo/shiny-design", taken: true},
		{name: "another map's worktree", cwd: "/code/demo/other-design"},
		{name: "another project's worktree", cwd: "/code/other/shiny-design"},
		// The step set is spec: a review mark would move the response out of the
		// spec step the test reads.
		{name: "design step by address", cwd: "/code/elsewhere", command: "gx tickets set demo:shiny --design-step spec", taken: true},
		{name: "design step by name in the project", cwd: otherCwd, command: "gx tickets set shiny --status open --design-step=spec", taken: true},
		{name: "design step by name elsewhere", cwd: "/code/other/main", command: "gx tickets set shiny --design-step spec"},
		{name: "design step on another map", cwd: otherCwd, command: "gx tickets set demo:shinier --design-step spec"},
		{name: "design step only quoted", cwd: otherCwd, command: "echo 'gx tickets set demo:shiny --design-step spec'"},
		{name: "record under tmp", cwd: "/tmp/demo/main", ticket: "demo:shiny"},
		{name: "worktree under private tmp", cwd: "/private/tmp/demo/shiny-design"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			homes := newHomes(t)
			var calls []line
			if tt.command != "" {
				calls = append(calls, bash("c1", tt.command))
			}
			seedSession(t, homes, "s1", tt.cwd, "m1", calls...)
			if tt.ticket != "" {
				seedRecord(t, homes, "s1", tt.ticket)
			}

			got := measureDesign(t, homes)

			if !tt.taken {
				assertAbsent(t, "spec", got.Steps.Spec)
				return
			}
			assertStep(t, "spec", got.Steps.Spec, 0, 1)
		})
	}
}

func TestMeasure_SkipsAMarkedRecord(t *testing.T) {
	t.Parallel()
	homes := newHomes(t)
	seedSession(t, homes, "s1", otherCwd, "m1")
	before := measureDesign(t, homes)

	// The ticket is set only so that an unskipped record would take the session.
	err := conversations.Save(homes.Conversations, conversations.Record{ID: "s1", Harness: "claude", Ticket: "demo:shiny", Kind: conversations.KindSession})
	if err != nil {
		t.Fatal(err)
	}

	if after := measureDesign(t, homes); !reflect.DeepEqual(after, before) {
		t.Errorf("stats with a marked record = %+v, want %+v", after, before)
	}
}

func TestMeasure_ReadsASessionFoundTwiceOnce(t *testing.T) {
	t.Parallel()
	homes := newHomes(t)
	// No message id, so a second read would count the response again.
	seedSession(t, homes, "s1", "/code/demo/shiny-design", "",
		bash("c1", "gx tickets set demo:shiny --design-step review"))
	seedRecord(t, homes, "s1", "demo:shiny")

	got := measureDesign(t, homes)

	// The response is the review step's: its mark is at the same time.
	assertStep(t, "review", got.Steps.Review, 0, 1)
}
