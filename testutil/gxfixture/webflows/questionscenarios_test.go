package webflows

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestQuestionScenarios_OneOffQuestionIsPausedAgentAsk(t *testing.T) {
	t.Parallel()
	r := fixturetest.SharedView(t, "one-off-question")
	d := r.Detail(t, "demo:one-offs/01")
	if r.TicketStatus(t, "demo:one-offs/01") != askedStatus {
		t.Errorf("status = %q, want %q", r.TicketStatus(t, "demo:one-offs/01"), askedStatus)
	}
	if d.Latest.By != "agent" || len(d.Latest.Options) != 3 || d.Latest.Handoff == "" {
		t.Errorf("latest = %+v, want an agent ask with three options and a handoff", d.Latest)
	}
	for _, want := range []string{"answer", "resume"} {
		if !slices.Contains(d.Actions, want) {
			t.Errorf("actions = %v, want %s", d.Actions, want)
		}
	}
}

// Large: an answer could reach an agent blocked on a permission prompt; only a real blocked agent makes the route refuse.
func TestQuestionScenarios_PermissionBlocksAnAskedAgent(t *testing.T) {
	t.Parallel()
	r := start(t, "permission")
	const addr = "demo:permission-epic/01"
	r.WaitStatus(t, addr, askedStatus)
	d := r.WaitPermission(t, addr)
	if d.Latest.By != "agent" || len(d.Latest.Options) != 2 || d.Latest.Recommended == "" {
		t.Errorf("latest = %+v, want an agent ask with two options and a recommended one", d.Latest)
	}
	data, ok := r.Web(t).Try(t, "/v1/tickets/answer", map[string]any{"address": addr, "state": d.State, "choice": d.Latest.Recommended})
	if ok || !strings.Contains(data, "agent-not-ready") {
		t.Errorf("answer = %s (ok %v), want an agent-not-ready refusal", data, ok)
	}
	if got := r.TicketStatus(t, addr); got != askedStatus {
		t.Errorf("status after the refusal = %q, want %q: the round stays open", got, askedStatus)
	}
	r.Stop(t)
}

// waitOneChat polls session id's chat until ok accepts it.
func (r *running) waitOneChat(t *testing.T, id, what string, ok func(wire.SessionChatResponse) bool) (got wire.SessionChatResponse) {
	t.Helper()
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool {
		got = wire.SessionChatResponse{}
		return json.Unmarshal([]byte(r.Gx(t, "agents", "chat", id, "--json")), &got) == nil && ok(got)
	}) {
		t.Fatalf("chat never showed %s: %+v", what, got)
	}
	return got
}

// Large: the hook card could mix up previews and Other options across questions;
// only a real agent's chat shows it, and no flow uses this shape.
func TestQuestionScenarios_OptionPreviewMultiShapeMixesPreviewAndPlainQuestions(t *testing.T) {
	t.Parallel()
	r := startWith(t, "option-preview", nil, "--shape", "multi")
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil || len(list) != 1 {
		t.Fatalf("sessions = %d, %v, want 1", len(list), err)
	}
	chat := r.waitOneChat(t, list[0].ID, "the card", func(c wire.SessionChatResponse) bool { return len(c.Questions) > 0 })

	if len(chat.Questions) != 1 || len(chat.Questions[0].Questions) != 3 {
		t.Fatalf("cards = %+v, want one card with three questions", chat.Questions)
	}
	for i, want := range []struct {
		title   string
		preview bool
		options []string
	}{
		{"Which layout?", true, []string{"Sidebar", "Stacked", "Grid"}},
		{"Which header?", true, []string{"Compact", "Tall"}},
		{"Which color?", false, []string{"Red", "Blue", "Other"}},
	} {
		q := chat.Questions[0].Questions[i]
		var labels []string
		for _, o := range q.Options {
			labels = append(labels, o.Label)
			if (o.Preview != "") != want.preview {
				t.Errorf("%s / %s: preview = %q, want one: %v", want.title, o.Label, o.Preview, want.preview)
			}
		}
		if q.Title != want.title || !slices.Equal(labels, want.options) {
			t.Errorf("question %d = %s %v, want %s %v", i, q.Title, labels, want.title, want.options)
		}
	}
	r.Stop(t)
}

func TestQuestionScenarios_OptionPreviewUnknownShapeListsTheKnownOnes(t *testing.T) {
	t.Parallel()
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--shape", "nope", "option-preview").CombinedOutput()
	if err == nil || !strings.Contains(string(out), `unknown shape "nope"; known: all, multi`) {
		t.Errorf("err = %v, output:\n%s", err, out)
	}
}

func TestQuestionScenarios_LongAndShortAgentQuestions(t *testing.T) {
	t.Parallel()
	r := fixturetest.SharedView(t, "long-question")
	long := r.Detail(t, "demo:long-question-epic/01")
	short := r.Detail(t, "demo:long-question-epic/02")

	for name, d := range map[string]*struct {
		actions []string
		by      string
	}{
		"01": {long.Actions, long.Latest.By},
		"02": {short.Actions, short.Latest.By},
	} {
		if d.by != "agent" {
			t.Errorf("%s: question by %q, want agent", name, d.by)
		}
		for _, want := range []string{"answer", "resume"} {
			if !slices.Contains(d.actions, want) {
				t.Errorf("%s: actions = %v, want %s", name, d.actions, want)
			}
		}
	}

	if n := utf8.RuneCountInString(long.Latest.Summary); n <= 80 || n > ticketlog.MaxQuestionSummary {
		t.Errorf("long summary is %d characters, want 81 to %d", n, ticketlog.MaxQuestionSummary)
	}
	if long.Latest.Handoff == "" || len(long.Latest.Options) != 3 || long.Latest.Recommended != "b" {
		t.Errorf("long latest = %+v, want a handoff, three options, recommended b", long.Latest)
	}
	if len(long.Rounds) != 2 {
		t.Fatalf("long has %d earlier rounds, want 2", len(long.Rounds))
	}
	if len(short.Rounds) != 0 || utf8.RuneCountInString(short.Latest.Summary) > 40 {
		t.Errorf("short = %d rounds, summary %q; want none and a short title", len(short.Rounds), short.Latest.Summary)
	}
	if len(short.Latest.Options) != 3 || short.Latest.Recommended != "b" || short.Latest.Handoff == "" {
		t.Errorf("short latest = %+v, want the same options, recommended b and a handoff", short.Latest)
	}
}
