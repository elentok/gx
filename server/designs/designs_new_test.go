package designs_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

func (f designsFixture) openNew(t *testing.T, slug, idea string) wire.SessionResult {
	t.Helper()
	return f.shared().OpenNew(t, slug, idea)
}

const pngMagic = "\x89PNG\r\n\x1a\n"

func (f designsFixture) mapPath(slug string) string {
	return filepath.Join(f.h.TicketStore, "proj", slug, "ticket.md")
}

func TestDesignsOpenNew_WritesTheMapThenStartsTheSession(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	res := f.openNew(t, "fresh-idea", "a thing\nwith lines")
	if res.Refused || res.Session == nil || res.EpicCreated {
		t.Fatalf("open = %+v", res)
	}
	meta := readMeta(t, f.h, res.Session.ID)
	dir, _ := meta["dir"].(string)
	want := map[string]any{"dir": dir, "name": "fresh-idea", "ticket": "proj:fresh-idea", "flow": "design", "first_prompt": "/gx-design proj:fresh-idea", "made_worktree": true}
	for k, v := range want {
		if meta[k] != v {
			t.Errorf("meta[%s] = %v, want %v", k, meta[k], v)
		}
	}
	if dir == f.repo || gitOut(t, dir, "rev-parse", "--abbrev-ref", "HEAD") != "fresh-idea-design" {
		t.Errorf("dir %s is not a fresh-idea-design worktree", dir)
	}
	raw, err := os.ReadFile(f.mapPath("fresh-idea"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, w := range []string{"kind: map", "status: open", "design_step: chart", "## Initial prompt\n\na thing\nwith lines"} {
		if !strings.Contains(got, w) {
			t.Errorf("map lacks %q:\n%s", w, got)
		}
	}
	if strings.Contains(got, "Destination") || strings.Count(got, "\n## ") != 1 {
		t.Errorf("map has more than Initial prompt:\n%s", got)
	}
}

// designStartedAt returns the design_started_at line of a map's ticket.md, or "".
func designStartedAt(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "design_started_at:") {
			return line
		}
	}
	return ""
}

func TestDesignsOpen_StampsTheDesignStartOnceAcrossSessions(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	path := filepath.Join(f.h.TicketStore, "proj", "map", "ticket.md")
	if got := designStartedAt(t, path); got != "" {
		t.Fatalf("stamp before any session: %q", got)
	}
	old := f.open(t, "proj:map", false).Session
	first := designStartedAt(t, path)
	if first == "" {
		t.Fatal("the first design session wrote no design_started_at")
	}
	waitForHolder(t, filepath.Join(f.h.SessionsDir, old.ID))
	if res := f.open(t, "proj:map", true); res.Refused || res.Session == nil {
		t.Fatalf("second open = %+v", res)
	}
	if got := designStartedAt(t, path); got != first {
		t.Errorf("stamp = %q after a second session, want %q", got, first)
	}
}

func TestDesignsOpenNew_StampsTheDesignStart(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	if res := f.openNew(t, "fresh-idea", "an idea"); res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	if designStartedAt(t, f.mapPath("fresh-idea")) == "" {
		t.Error("New Design wrote no design_started_at")
	}
}

func TestCreateSession_RefusedNameLeavesNoDesignStamp(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	req := func(ticket string) wire.CreateSessionRequest {
		return wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Name: "taken", UniqueName: true, Ticket: ticket, Harness: string(agentfake.HarnessKind)}
	}
	if res, err := f.h.Client.Sessions.Create(f.ctx, req("proj:plain")); err != nil || res.Session == nil {
		t.Fatalf("holder = %+v, %v", res, err)
	}
	res, err := f.h.Client.Sessions.Create(f.ctx, req("proj:map"))
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionNameTaken {
		t.Fatalf("second = %+v, %v; want %s", res, err, wire.ReasonSessionNameTaken)
	}
	if got := designStartedAt(t, f.mapPath("map")); got != "" {
		t.Errorf("a refused session left %q", got)
	}
}

func TestDesignsOpenNew_StartFailureIsOneResultWithStartError(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	repo := testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithChatHarness("no-such-harness"), servertest.WithDefaultHarness("no-such-harness"))
	res, err := h.Client.Sessions.OpenDesign(context.Background(), wire.DesignOpenRequest{Epic: "fresh-idea", NewDesign: true, Idea: "idea", Project: "proj"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Refused || !res.EpicCreated || res.StartError == "" || res.Session != nil {
		t.Fatalf("open = %+v, want epic_created with start_error and no refusal", res)
	}
	if _, err := os.Stat(filepath.Join(store, "proj", "fresh-idea", "ticket.md")); err != nil {
		t.Errorf("map missing: %v", err)
	}
}

func TestDesignsOpenNew_CopiesTheImagesIntoTheMap(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	src := t.TempDir()
	a, b := filepath.Join(src, "a.png"), filepath.Join(src, "b.png")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte(pngMagic+filepath.Base(p)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := f.h.Client.Sessions.OpenDesign(f.ctx, wire.DesignOpenRequest{Epic: "with-images", NewDesign: true, Idea: "an idea", Project: "proj", ImagePaths: []string{a, b}})
	if err != nil || res.Refused {
		t.Fatalf("open = %+v, %v", res, err)
	}
	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	imagesDir := filepath.Join(filepath.Dir(f.mapPath("with-images")), "images")
	raw, err := os.ReadFile(f.mapPath("with-images"))
	if err != nil {
		t.Fatal(err)
	}
	want := "Images:\n" + filepath.Join(imagesDir, "a.png") + "\n" + filepath.Join(imagesDir, "b.png")
	if !strings.Contains(string(raw), want) {
		t.Errorf("map lacks %q:\n%s", want, raw)
	}
	for _, name := range []string{"a.png", "b.png"} {
		if got, err := os.ReadFile(filepath.Join(imagesDir, name)); err != nil || string(got) != pngMagic+name {
			t.Errorf("copy %s = %q, %v", name, got, err)
		}
	}
}

func TestDesignsOpenNew_IdeaHeadingsStayInTheInitialPrompt(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	img := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(img, []byte(pngMagic), 0o644); err != nil {
		t.Fatal(err)
	}
	idea := "an idea\n\n## Destination"
	res, err := f.h.Client.Sessions.OpenDesign(f.ctx, wire.DesignOpenRequest{Epic: "headed", NewDesign: true, Idea: idea, Project: "proj", ImagePaths: []string{img}})
	if err != nil || res.Refused {
		t.Fatalf("open = %+v, %v", res, err)
	}
	raw, err := os.ReadFile(f.mapPath("headed"))
	if err != nil {
		t.Fatal(err)
	}
	var headings []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		if strings.HasPrefix(line, "## ") {
			headings = append(headings, line)
		}
	}
	if len(headings) != 1 || headings[0] != "## Initial prompt" {
		t.Errorf("## headings = %q, want only the Initial prompt:\n%s", headings, raw)
	}
	if !strings.Contains(string(raw), "\n### Destination\n") {
		t.Errorf("map lacks the demoted heading:\n%s", raw)
	}
	_, after, _ := strings.Cut(string(raw), "## Initial prompt")
	if !strings.Contains(after, "Images:\n") {
		t.Errorf("Images list is outside the Initial prompt section:\n%s", raw)
	}
}

func TestDesignsOpen_ImagePathRefusals(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	src := t.TempDir()
	good := filepath.Join(src, "a.png")
	twin := filepath.Join(src, "other", "a.png")
	locked := filepath.Join(src, "locked.png")
	if err := os.Mkdir(filepath.Dir(twin), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, mode := range map[string]os.FileMode{good: 0o644, twin: 0o644, locked: 0} {
		if err := os.WriteFile(p, []byte(pngMagic), mode); err != nil {
			t.Fatal(err)
		}
	}
	missing := filepath.Join(src, "missing.png")
	for name, tc := range map[string]struct {
		paths []string
		named string
	}{
		"relative":    {[]string{"a.png"}, "a.png"},
		"missing":     {[]string{good, missing}, missing},
		"unreadable":  {[]string{locked}, locked},
		"not regular": {[]string{src}, src},
		"duplicate":   {[]string{good, twin}, twin},
	} {
		res, err := f.h.Client.Sessions.OpenDesign(f.ctx, wire.DesignOpenRequest{Epic: "fresh-idea", NewDesign: true, Idea: "idea", Project: "proj", ImagePaths: tc.paths})
		if err != nil || !res.Refused || res.Reason != wire.ReasonSessionBadRequest || res.EpicCreated || !strings.Contains(res.Message, tc.named) {
			t.Errorf("%s: open = %+v, %v, want a refusal naming %s", name, res, err, tc.named)
		}
	}
	res, err := f.h.Client.Sessions.OpenDesign(f.ctx, wire.DesignOpenRequest{Epic: "proj:map", ImagePaths: []string{good}})
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
		t.Errorf("without new_design: open = %+v, %v, want a refusal", res, err)
	}
	body := fmt.Sprintf(`{"epic":"fresh-idea","new_design":true,"idea":"idea","project":"proj","image_paths":[%q]}`, good)
	if code, out := servertest.WebPostJSON(t, f.base+"/v1/designs/open", body, f.ck, "", servertest.JSONPost(f.base)); code != http.StatusOK || servertest.ReasonOf(t, out) != wire.ReasonSessionBadRequest {
		t.Errorf("web post = %d %s, want a refusal", code, out)
	}
	if _, err := os.Stat(filepath.Dir(f.mapPath("fresh-idea"))); err == nil {
		t.Error("a refusal left a map")
	}
	if got := len(f.live(t)); got != 0 {
		t.Errorf("live sessions = %d, want 0", got)
	}
}

func TestDesignsOpenNew_PromotedFromAChatStartsInItsWorkspace(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	if _, err := f.h.Client.Admin.CreateWorkspace(f.ctx, "Bugs"); err != nil {
		t.Fatal(err)
	}
	chat, err := f.h.Client.Sessions.Create(f.ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir()})
	if err != nil || chat.Session == nil {
		t.Fatalf("create chat = %+v, %v", chat, err)
	}
	if res, err := f.h.Client.Admin.MoveToWorkspace(f.ctx, "Bugs", chat.Session.ID); err != nil || res.Results[0].Refused() {
		t.Fatalf("move chat = %+v, %v", res, err)
	}
	open := func(slug, from string) {
		t.Helper()
		res, err := f.h.Client.Sessions.OpenDesign(f.ctx, wire.DesignOpenRequest{Epic: slug, NewDesign: true, Idea: "idea", Project: "proj", FromSession: from})
		if err != nil || res.Refused {
			t.Fatalf("open %s = %+v, %v", slug, res, err)
		}
	}
	open("from-chat", chat.Session.ID)
	open("from-nowhere", "no-such-session")
	open("from-none", "")
	l, err := f.h.Client.Reads.Workspaces(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The chat plus the one Design promoted from it; the other two land in Default.
	for _, w := range l.Workspaces {
		if want := map[string]int{"Bugs": 2}[w.Name]; w.Name == "Bugs" && w.Members != want {
			t.Errorf("Bugs members = %d, want %d", w.Members, want)
		}
	}
}

func TestDesignsOpenNew_FromADesignSessionStartsInThatDesignsWorkspace(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	if _, err := f.h.Client.Admin.CreateWorkspace(f.ctx, "Bugs"); err != nil {
		t.Fatal(err)
	}
	src := f.open(t, "proj:map", false)
	if src.Session == nil {
		t.Fatalf("open design = %+v", src)
	}
	if res, err := f.h.Client.Admin.MoveToWorkspace(f.ctx, "Bugs", "proj:map"); err != nil || res.Results[0].Refused() {
		t.Fatalf("move design = %+v, %v", res, err)
	}
	res, err := f.h.Client.Sessions.OpenDesign(f.ctx, wire.DesignOpenRequest{Epic: "from-design", NewDesign: true, Idea: "idea", Project: "proj", FromSession: src.Session.ID})
	if err != nil || res.Refused {
		t.Fatalf("open = %+v, %v", res, err)
	}
	l, err := f.h.Client.Reads.Workspaces(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range l.Workspaces {
		if w.Name == "Bugs" && w.Members != 2 {
			t.Errorf("Bugs members = %d, want 2", w.Members)
		}
	}
}

func TestDesignsOpenNew_WorkspaceNameDecidesWhereItLands(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	for _, name := range []string{"Bugs", "Other"} {
		if _, err := f.h.Client.Admin.CreateWorkspace(f.ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	chat, err := f.h.Client.Sessions.Create(f.ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir()})
	if err != nil || chat.Session == nil {
		t.Fatalf("create chat = %+v, %v", chat, err)
	}
	if res, err := f.h.Client.Admin.MoveToWorkspace(f.ctx, "Bugs", chat.Session.ID); err != nil || res.Results[0].Refused() {
		t.Fatalf("move chat = %+v, %v", res, err)
	}
	var members func() map[string]int
	open := func(req wire.DesignOpenRequest) {
		t.Helper()
		req.NewDesign, req.Idea, req.Project = true, "idea", "proj"
		if res, err := f.h.Client.Sessions.OpenDesign(f.ctx, req); err != nil || res.Refused {
			t.Fatalf("open %s = %+v, %v", req.Epic, res, err)
		}
	}
	members = func() map[string]int {
		l, err := f.h.Client.Reads.Workspaces(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, w := range l.Workspaces {
			out[w.Name] = w.Members
		}
		return out
	}
	open(wire.DesignOpenRequest{Epic: "named", Workspace: "Other"})
	open(wire.DesignOpenRequest{Epic: "missing"})
	open(wire.DesignOpenRequest{Epic: "unknown", Workspace: "No such workspace"})
	// Promote wins over the name: this Design joins its chat in Bugs.
	open(wire.DesignOpenRequest{Epic: "promoted", Workspace: "Other", FromSession: chat.Session.ID})
	// The chat's own membership can lapse when its session exits, so Bugs is
	// only checked for the promoted Design; Other holding just "named" is the
	// proof that Promote beat the name.
	got := members()
	if got["Other"] != 1 || got["Bugs"] < 1 {
		t.Errorf("members = %v, want Other 1 (named) and Bugs at least 1 (promoted)", got)
	}
	// Reopening an existing Design with another name never moves it.
	if _, err := f.h.Client.Sessions.OpenDesign(f.ctx, wire.DesignOpenRequest{Epic: "named", Workspace: "Bugs"}); err != nil {
		t.Fatal(err)
	}
	if again := members(); again["Other"] != 1 {
		t.Errorf("after reopen members = %v, want unchanged", again)
	}
}

func TestDesignsOpenNew_LinkingToItsOwnAddressKeepsDesign(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	res := f.openNew(t, "fresh-idea", "a thing")
	linked, err := f.h.Client.Sessions.Link(f.ctx, wire.LinkSessionRequest{ID: res.Session.ID, Ticket: "fresh-idea"})
	if err != nil || linked.Refused || !linked.Session.Design {
		t.Fatalf("link = %+v, %v; want Design kept", linked.Session, err)
	}
}

func TestDesignsOpenNew_SecondCallIsRefusedAsEpicExists(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	f.openNew(t, "fresh-idea", "one")
	if second := f.openNew(t, "fresh-idea", "two"); !second.Refused || second.Reason != wire.ReasonDesignEpicExists || second.EpicCreated {
		t.Fatalf("second = %+v, want epic-exists with no marker", second)
	}
	if got := len(f.live(t)); got != 1 {
		t.Errorf("live sessions = %d, want 1", got)
	}
}

func TestDesignsOpenNew_ArchivedNameIsRefused(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", ".archive/fresh-idea", "01", "first", "")
	f := startDesignsIn(t, store)
	res := f.openNew(t, "fresh-idea", "idea")
	if !res.Refused || res.Reason != wire.ReasonDesignEpicExists || !strings.Contains(res.Message, "in the archive") || res.EpicCreated {
		t.Fatalf("open = %+v, want epic-exists naming the archive", res)
	}
	if _, err := os.Stat(f.mapPath("fresh-idea")); err == nil {
		t.Error("map was written")
	}
}

func TestDesignsOpenNew_BranchClashLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "fresh-idea-design", "01", "first", "")
	f := startDesignsIn(t, store)
	res := f.openNew(t, "fresh-idea", "idea")
	if !res.Refused || res.Reason != wire.ReasonDesignBranchClash || !strings.Contains(res.Message, "fresh-idea-design") {
		t.Fatalf("open = %+v, want design-branch-clash naming fresh-idea-design", res)
	}
	if _, err := os.Stat(filepath.Join(store, "proj", "fresh-idea")); err == nil {
		t.Errorf("map was written")
	}
	if gitOut(t, f.repo, "branch", "--list", "fresh-idea-design") != "" {
		t.Errorf("branch was created")
	}
}

func TestDesignsOpenNew_Refusals(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	for name, tc := range map[string]struct{ slug, idea, want string }{
		"bad slug":     {"Bad Slug", "idea", wire.ReasonSessionBadRequest},
		"path slug":    {"a/b", "idea", wire.ReasonSessionBadRequest},
		"epic exists":  {"plain", "idea", wire.ReasonDesignEpicExists},
		"map exists":   {"map", "idea", wire.ReasonDesignEpicExists},
		"empty idea":   {"fresh-idea", " \n", wire.ReasonEmptyPrompt},
		"idea too big": {"fresh-idea", strings.Repeat("a", 32*1024+1), wire.ReasonPromptTextTooLong},
	} {
		if res := f.openNew(t, tc.slug, tc.idea); !res.Refused || res.Reason != tc.want || res.EpicCreated {
			t.Errorf("%s: open = %+v, want reason %q with no marker", name, res, tc.want)
		}
	}
	if got := len(f.live(t)); got != 0 {
		t.Errorf("live sessions = %d, want 0", got)
	}
	if _, err := os.Stat(f.mapPath("fresh-idea")); err == nil {
		t.Error("a refusal wrote the map")
	}
}
