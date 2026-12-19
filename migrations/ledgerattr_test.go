package migrations

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/rootgroup"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tokenledger"
)

// attrStore is project "proj" with a ticket in a queue epic, one in one-offs,
// one aged out of each one-offs epic and one in a map epic, under an isolated
// data dir.
func attrStore(t *testing.T) (config.Dirs, string, string) {
	t.Helper()
	home := t.TempDir()
	dirs := config.DirsFrom([]string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
	})
	root := filepath.Join(t.TempDir(), "proj")
	ticket := func(sessions string) string {
		return "---\nid: \"01\"\nstatus: done\ntype: implement\nsession_ids: [" + sessions + "]\n---\nBody.\n"
	}
	testutil.WriteFile(t, root, "project.json", `{}`)
	testutil.WriteFile(t, root, "queued/issues/01-a.md", ticket("q1"))
	testutil.WriteFile(t, root, "one-offs/issues/01-b.md", ticket("o1"))
	testutil.WriteFile(t, root, "one-offs/issues/02-j.md", "---\nid: \"02\"\nstatus: done\ntype: judge\nsession_ids: [j1]\n---\nBody.\n")
	testutil.WriteFile(t, root, ".aged-out/2026-01/one-offs/issues/02-d.md", ticket("aged"))
	testutil.WriteFile(t, root, ".aged-out/2025-12/one-offs-archived/issues/01-e.md", ticket("aged-archived"))
	testutil.WriteFile(t, root, "mapped/ticket.md", "---\nstatus: open\nkind: map\n---\n")
	testutil.WriteFile(t, root, "mapped/issues/01-c.md", "---\nid: \"01\"\nstatus: done\ntype: grilling\nsession_ids: [m1]\n---\nBody.\n")
	data, err := dirs.DataDir()
	if err != nil {
		t.Fatal(err)
	}
	return dirs, root, data
}

func TestAttributeGroupSources(t *testing.T) {
	dirs, root, data := attrStore(t)
	recDir, _ := conversations.DirIn(dirs)
	for _, r := range []conversations.Record{
		{ID: "d1", Harness: "claude", Ticket: "proj:mapped/01", Design: true},
		{ID: "x1", Harness: "claude", Ticket: "proj:queued/01"},
		{ID: "far", Harness: "claude", Ticket: "other:e/01", Design: true},
	} {
		if err := conversations.Save(recDir, r); err != nil {
			t.Fatal(err)
		}
	}
	testutil.WriteFile(t, data, "sessions/s1/meta.json", `{"id":"meta-design","harness":"claude","project":"proj","design":true}`)
	testutil.WriteFile(t, data, "sessions/s2/meta.json", `{"id":"meta-triage","harness":"claude","project":"proj","flow":"triage"}`)

	got, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"q1": tokenledger.GroupQueueImplement, "o1": tokenledger.GroupOneOff, "j1": tokenledger.GroupJudge, "m1": tokenledger.GroupDesign,
		"aged": tokenledger.GroupOneOff, "aged-archived": tokenledger.GroupOneOff,
		"d1": tokenledger.GroupDesign, "meta-design": tokenledger.GroupDesign, "meta-triage": tokenledger.GroupTriage, "x1": tokenledger.GroupOther,
	}
	for id, group := range want {
		if a := got.Of(id); a.Group != group || a.Project != "proj" {
			t.Errorf("%s = %+v, want group %s in proj", id, a, group)
		}
	}
	if a := got.Of("far"); a.Project != "" || a.Group != tokenledger.GroupOther {
		t.Errorf("another project's record leaked: %+v", a)
	}
}

func TestAttributeNoProjectAndUnknown(t *testing.T) {
	dirs, root, data := attrStore(t)
	testutil.WriteFile(t, data, "sessions/s1/meta.json", `{"id":"loose","harness":"claude"}`)

	got, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	if ids := got.NoProject(); !slices.Equal(ids, []string{"loose"}) {
		t.Errorf("NoProject = %v", ids)
	}
	if a := got.Of("never-seen"); a != (Attribution{Group: tokenledger.GroupOther, Harness: "claude"}) {
		t.Errorf("unknown = %+v, want Other, no project, Claude", a)
	}
}

func TestAttributeCodexOnlyWhereNamed(t *testing.T) {
	dirs, root, data := attrStore(t)
	recDir, _ := conversations.DirIn(dirs)
	if err := conversations.Save(recDir, conversations.Record{ID: "q1", Harness: "codex", Ticket: "proj:queued/01"}); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, data, "sessions/s1/meta.json", `{"id":"cx","harness":"codex","project":"proj"}`)
	testutil.WriteFile(t, data, "sessions/s2/meta.json", `{"id":"cl","harness":"claude","project":"proj"}`)

	got, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	for id, h := range map[string]string{"q1": "codex", "cx": "codex", "cl": "claude", "o1": "claude", "never-seen": "claude"} {
		if a := got.Of(id); a.Harness != h {
			t.Errorf("%s harness = %s, want %s", id, a.Harness, h)
		}
	}
	if a := got.Of("q1"); a.Group != tokenledger.GroupQueueImplement {
		t.Errorf("harness upgrade changed the group: %+v", a)
	}
}

// respLine is an assistant response of in input tokens; extra is more JSON
// fields of the record, such as its sessionId.
func respLine(req string, in int, extra string) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":"2026-01-02T10:00:00Z","requestId":"req_%s",%s"message":{"id":"msg_%s","model":"claude-sonnet-4-5","usage":{"input_tokens":%d,"output_tokens":0}}}`+"\n", req, extra, req, in)
}

func writeTranscript(t *testing.T, home, rel string, lines ...string) {
	t.Helper()
	testutil.WriteFile(t, home, filepath.Join(".claude/projects/p", rel), strings.Join(lines, ""))
}

// contributionTotals sums tokens by "group|reason|project".
func contributionTotals(cs []Contribution) map[string]int64 {
	out := map[string]int64{}
	for _, c := range cs {
		out[fmt.Sprintf("%s|%s|%s", c.Group, c.Reason, c.Project)] += c.Tokens
	}
	return out
}

func TestAttributeChildren(t *testing.T) {
	dirs, root, _ := attrStore(t)
	home, _ := dirs.Home()
	in := filepath.Join(home, "dev", "app")
	sid := func(id string) string { return `"sessionId":"` + id + `","isSidechain":true,` }
	ticket := "---\nid: \"09\"\nstatus: done\ntype: verify\nsession_ids: [pruned-root]\n---\nBody.\n"
	testutil.WriteFile(t, root, "queued/issues/02-v.md", ticket)

	writeTranscript(t, home, "root-design.jsonl", `{"type":"user","cwd":`+strconv.Quote(in)+`,`+cmdLine("gx-design")+"}\n", respLine("r1", 1, ""))
	// A child with its own meaningful text never supplies the root's group.
	writeTranscript(t, home, "root-design/subagents/agent-a.jsonl",
		`{"type":"user","isSidechain":true,`+userLine("build the thing")+"}\n", respLine("r2", 2, sid("root-design")))
	writeTranscript(t, home, "root-design/subagents/deep/agent-b.jsonl", respLine("r3", 4, sid("root-design")))
	// The main transcript was pruned; the root dir and its launch record remain.
	writeTranscript(t, home, "pruned-root/subagents/agent-c.jsonl", respLine("r4", 8, sid("pruned-root")))
	// One copy per root under two roots: the response is conflicted.
	writeTranscript(t, home, "root-x/subagents/a.jsonl", respLine("r5", 16, sid("root-x")))
	writeTranscript(t, home, "root-y/subagents/a.jsonl", respLine("r5", 16, sid("root-y")))
	// A second copy of r1 with no recorded identity still counts once.
	writeTranscript(t, home, "root-design/subagents/agent-e.jsonl", respLine("r1", 1, ""))
	// A copy whose recorded identity disagrees with its folder is conflicted.
	writeTranscript(t, home, "root-design/subagents/agent-d.jsonl", respLine("r6", 32, sid("root-z")))

	got, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	days, err := metrics.ClaudeSessionDays(home, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{
		"Design||":                              1 + 2 + 4,
		"Queue verify||proj":                    8,
		"Other|missing or conflicting lineage|": 16 + 32,
	}
	if g := contributionTotals(claudeContributions(got, days)); !reflect.DeepEqual(g, want) {
		t.Errorf("contributions = %v, want %v", g, want)
	}
}

func TestAttributeMissingLineageBeatsOpening(t *testing.T) {
	dirs, root, _ := attrStore(t)
	attr, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	cs := claudeContributions(attr, []metrics.SessionDay{{Day: "2026-01-02", Tokens: 5, Lineage: metrics.LineageMissing}})
	if len(cs) != 1 || cs[0].Group != tokenledger.GroupOther || cs[0].Reason != rootgroup.ReasonLineage {
		t.Errorf("missing lineage = %+v, want Other with the lineage reason", cs)
	}
}

func TestAttributeOtherReasons(t *testing.T) {
	dirs, root, data := attrStore(t)
	home, _ := dirs.Home()
	in := filepath.Join(home, "dev", "app")
	outside := filepath.Join(filepath.Dir(home), "elsewhere")
	queueWT := filepath.Join(home, "dev", "gx", "epic-item-01")
	testutil.WriteFile(t, root, "queued/issues/02-v.md", "---\nid: \"09\"\nstatus: done\ntype: verify\nsession_ids: [launch-noopen]\n---\nBody.\n")
	testutil.WriteFile(t, data, "sessions/s1/meta.json", `{"id":"unknown-proj","project":"proj"}`)
	user := func(cwd, extra, text string) string {
		return `{"type":"user","cwd":` + strconv.Quote(cwd) + `,` + extra + userLine(text) + "}\n"
	}
	writeTranscript(t, home, "launch-noopen.jsonl", respLine("a", 1, ""))
	writeTranscript(t, home, "no-opening.jsonl", respLine("b", 2, ""))
	writeTranscript(t, home, "sdk.jsonl", user(outside, `"entrypoint":"sdk-cli",`, "hello"), respLine("c", 4, ""))
	writeTranscript(t, home, "queue-text.jsonl", user(queueWT, "", "work on it"), respLine("d", 8, ""))
	writeTranscript(t, home, "unknown.jsonl", user(outside, "", "hello"), respLine("e", 16, ""))
	writeTranscript(t, home, "unknown-proj.jsonl", user(outside, "", "hello"), respLine("f", 32, ""))
	writeTranscript(t, home, "interactive.jsonl", user(in, "", "hello"), respLine("g", 64, ""))
	writeTranscript(t, home, "sdk-home.jsonl", user(in, `"entrypoint":"sdk-cli",`, "hello"), respLine("h", 128, ""))

	got, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	days, err := metrics.ClaudeSessionDays(home, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	cs := claudeContributions(got, days)
	want := map[string]int64{
		"Queue verify||proj":         1, // exact launch, no opening needed
		"Other|missing opening|":     2,
		"Other|unmarked automation|": 4 + 8 + 128,
		"Other|unknown launch|":      16,
		"Other|unknown launch|proj":  32, // Other keeps its project
		"Chat||":                     64,
	}
	if g := contributionTotals(cs); !reflect.DeepEqual(g, want) {
		t.Errorf("contributions = %v, want %v", g, want)
	}

	// A project filter claims only its own usage; All projects takes the rest.
	rows := ledgerRows(got, "proj", true, days, nil)
	var proj, none int64
	for _, r := range rows {
		if r.Project == "proj" {
			proj += r.Tokens
		} else {
			none += r.Tokens
		}
	}
	if proj != 1+32 || none != 2+4+8+16+64+128 {
		t.Errorf("project = %d, no project = %d", proj, none)
	}
}

// claudeRoot writes a root transcript under home whose records are lines.
func claudeRoot(t *testing.T, home, id, cwd string, lines ...string) {
	t.Helper()
	var b strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&b, "{\"type\":\"user\",\"cwd\":%s,%s}\n", strconv.Quote(cwd), l)
	}
	testutil.WriteFile(t, home, filepath.Join(".claude/projects/p", id+".jsonl"), b.String())
}

func userLine(content string) string {
	return `"message":{"role":"user","content":` + strconv.Quote(content) + `}`
}

func cmdLine(name string) string {
	return userLine("<command-message>" + strings.TrimPrefix(name, "/") + "</command-message>\n<command-name>/" + strings.TrimPrefix(name, "/") + "</command-name>")
}

func TestAttributeClaudeRoots(t *testing.T) {
	dirs, root, data := attrStore(t)
	home, _ := dirs.Home()
	in := filepath.Join(home, "dev", "app")
	queueWT := filepath.Join(home, "dev", "gx", "epic-item-01")
	ticket := func(typ, sessions string) string {
		return "---\nid: \"09\"\nstatus: done\ntype: " + typ + "\nsession_ids: [" + sessions + "]\n---\nBody.\n"
	}
	testutil.WriteFile(t, root, "queued/issues/02-v.md", ticket("verify", "launch-verify"))
	testutil.WriteFile(t, root, "queued/issues/03-c.md", ticket("conflict-resolution", "conf-bare, conf-opposed"))
	testutil.WriteFile(t, data, "sessions/s9/meta.json", `{"id":"via-session","conversation_id":"conv-new","harness":"claude","project":"proj","design":true}`)

	claudeRoot(t, home, "launch-verify", in, cmdLine("gx-design"))
	claudeRoot(t, home, "conf-opposed", in, cmdLine("gx-design"))
	claudeRoot(t, home, "conv-new", in, userLine("ordinary text"))
	claudeRoot(t, home, "mention-wt", queueWT, userLine("work on ticket 01 of proj"))
	claudeRoot(t, home, "quote-later", in, userLine("what does /gx-design do?"), cmdLine("gx-design"))
	claudeRoot(t, home, "continue-old", in, userLine("fix the bug"))
	claudeRoot(t, home, "continue-clear", in, cmdLine("clear"), cmdLine("gx-design"))
	claudeRoot(t, home, "chart-handoff", in, userLine("/gx-design"))
	claudeRoot(t, home, "judge", in, userLine(skills.JudgeSignature+"\nsubmit_result tool."))
	claudeRoot(t, home, "ordinary-home", in, userLine("hello"))
	claudeRoot(t, home, "outside-home", filepath.Join(filepath.Dir(home), "elsewhere"), userLine("hello"))
	claudeRoot(t, home, "no-opening", in, `"isMeta":true,`+userLine("<local-command-caveat>x</local-command-caveat>"))
	claudeRoot(t, home, "skips-noise", in,
		`"isMeta":true,`+userLine("caveat"),
		`"isCompactSummary":true,`+userLine("This session is being continued"),
		`"message":{"role":"user","content":[{"type":"tool_result","content":"x"}]}`,
		userLine("<task-notification>done</task-notification>"),
		cmdLine("new"),
		userLine("/gx-implement 03"))

	got, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"launch-verify":  tokenledger.GroupQueueVerify, // exact launch beats the opening
		"conf-bare":      tokenledger.GroupMerge,       // no transcript at all
		"conf-opposed":   tokenledger.GroupMerge,
		"conv-new":       tokenledger.GroupDesign, // current native ID of the session
		"mention-wt":     tokenledger.GroupOther,  // shared worktree and ticket join nothing
		"quote-later":    tokenledger.GroupChat,
		"continue-old":   tokenledger.GroupChat,
		"continue-clear": tokenledger.GroupDesign,
		"chart-handoff":  tokenledger.GroupDesign,
		"judge":          tokenledger.GroupJudge,
		"ordinary-home":  tokenledger.GroupChat,
		"outside-home":   tokenledger.GroupOther,
		"no-opening":     tokenledger.GroupOther,
		"skips-noise":    tokenledger.GroupQueueImplement,
	}
	for id, group := range want {
		if a := got.Of(id); a.Group != group {
			t.Errorf("%s = %+v, want %s", id, a, group)
		}
	}
	if a := got.Of("conv-new"); a.Project != "proj" || a.Source != rootgroup.SourceLaunch {
		t.Errorf("conv-new = %+v, want the launch join in proj", a)
	}
	if a := got.Of("outside-home"); a.Evidence.HasOpening != true || a.Evidence.InHome || a.Evidence.Cwd == "" {
		t.Errorf("unresolved root lost its evidence: %+v", a)
	}
	if a := got.Of("mention-wt"); !a.Evidence.InQueueWorktree {
		t.Errorf("queue worktree not in evidence: %+v", a)
	}
}

func TestAttributeSkipsAMarkedRecord(t *testing.T) {
	dirs, root, _ := attrStore(t)
	home, _ := dirs.Home()
	claudeRoot(t, home, "sess", filepath.Join(home, "dev", "app"), userLine("hello"))
	before, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	recDir, _ := conversations.DirIn(dirs)
	if err := conversations.Save(recDir, conversations.Record{ID: "sess", Harness: "codex", Kind: conversations.KindSession}); err != nil {
		t.Fatal(err)
	}

	after, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := after.Of("sess"), before.Of("sess"); !reflect.DeepEqual(got, want) {
		t.Errorf("sess with a marked record = %+v, want %+v", got, want)
	}
}

func TestAttributeRecognizedOpenings(t *testing.T) {
	dirs, root, _ := attrStore(t)
	home, _ := dirs.Home()
	in := filepath.Join(home, "dev", "app")
	table := map[string]string{
		"gx-code-review": tokenledger.GroupCodeReview, "gx-design": tokenledger.GroupDesign,
		"gx-start-design": tokenledger.GroupDesign, "gx-evolve": tokenledger.GroupEvolve,
		"gx-initiative": tokenledger.GroupInitiative, "gx-investigate": tokenledger.GroupInvestigate,
		"gx-merge": tokenledger.GroupMerge, "gx-resolving-merge-conflicts": tokenledger.GroupMerge,
		"gx-one-off": tokenledger.GroupOneOff, "gx-ci-fix": tokenledger.GroupQueueCIFix,
		"gx-implement": tokenledger.GroupQueueImplement, "gx-pr-text": tokenledger.GroupQueuePRText,
		"gx-verify-epic": tokenledger.GroupQueueVerify, "newsletter": tokenledger.GroupScheduledSkill,
		"gx-triage-follow-ups": tokenledger.GroupTriage, "gx-triage": tokenledger.GroupTriage,
	}
	for cmd := range table {
		claudeRoot(t, home, "tag-"+cmd, in, cmdLine(cmd))
		claudeRoot(t, home, "slash-"+cmd, in, userLine("/"+cmd+" args"))
	}
	got, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	for cmd, group := range table {
		for _, id := range []string{"tag-" + cmd, "slash-" + cmd} {
			if a := got.Of(id); a.Group != group || a.Source != rootgroup.SourceOpening {
				t.Errorf("%s = %+v, want %s from the opening", id, a, group)
			}
		}
	}
}
