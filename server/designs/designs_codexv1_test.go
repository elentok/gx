package designs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// A map with no design_step launches on the strongest tier, so the Design model
// and the writer model differ.
var (
	designModel = config.DefaultAgentsConfig().Codex.Strongest.Model
	writerModel = config.DefaultAgentsConfig().Codex.Model
)

// startCodexDesigns is a server whose projects launch the fake Codex. Its one
// session is a chat, on the writer model.
func startCodexDesigns(t *testing.T) rigs.PromptFixture {
	t.Helper()
	return rigs.StartCodexPromptSessionAs(t, servertest.WithDefaultHarness("codex"), wire.CreateSessionRequest{})
}

// markV1 writes Codex's model list with models marked v1.
func markV1(t *testing.T, home string, models ...string) {
	t.Helper()
	entries := make([]string, len(models))
	for i, m := range models {
		entries[i] = fmt.Sprintf(`{"slug":%q,"multi_agent_version":"v1"}`, m)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	list := `{"models":[` + strings.Join(entries, ",") + `]}`
	if err := os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
}

func wantV1Refusal(t *testing.T, res wire.SessionResult, role, model string) {
	t.Helper()
	if !res.Refused || res.Reason != wire.ReasonSessionCodexV1 || res.Role != role || res.Model != model || !strings.Contains(res.Message, model) {
		t.Fatalf("result = %+v; want %s refusal of %s model %s", res, wire.ReasonSessionCodexV1, role, model)
	}
}

func TestDesignsOpen_V1DesignModelIsRefusedUntilUnmarked(t *testing.T) {
	t.Parallel()
	f := startCodexDesigns(t)
	markV1(t, f.CodexHome, designModel)

	wantV1Refusal(t, f.Open(t, "proj:map", false), wire.CodexRoleDesign, designModel)

	markV1(t, f.CodexHome, "some-other-model")
	if res := f.Open(t, "proj:map", false); res.Refused || res.Session == nil {
		t.Fatalf("open with an unlisted model = %+v", res)
	}
}

func TestDesignsOpen_V1WriterModelIsRefusedAndNamed(t *testing.T) {
	t.Parallel()
	f := startCodexDesigns(t)
	markV1(t, f.CodexHome, writerModel, designModel)

	res := f.Open(t, "proj:map", false)

	wantV1Refusal(t, res, wire.CodexRoleWorker, writerModel)
	if !strings.Contains(res.Message, "writer") {
		t.Errorf("message %q does not say it is the writer model", res.Message)
	}
}

func TestDesignsOpen_V1RefusalOfNewLeavesTheLiveSession(t *testing.T) {
	t.Parallel()
	f := startCodexDesigns(t)
	first := f.Open(t, "proj:map", false)
	if first.Session == nil {
		t.Fatalf("open = %+v", first)
	}
	markV1(t, f.CodexHome, designModel)

	wantV1Refusal(t, f.Open(t, "proj:map", true), wire.CodexRoleDesign, designModel)

	if res := f.Open(t, "proj:map", false); res.Session == nil || res.Session.ID != first.Session.ID || res.Session.Status.State == wire.SessionExited {
		t.Errorf("open after the refusal = %+v, want the live session %s", res, first.Session.ID)
	}
}

// The charting handoff restarts on the worker tier, so a v1 writer model must
// refuse it while the old agent still runs.
func TestChartingHandoff_V1WorkerModelRefusesBeforeStoppingTheOldAgent(t *testing.T) {
	t.Parallel()
	f := startCodexDesigns(t)
	res := f.Open(t, "proj:map", false)
	if res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	id := res.Session.ID
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	before := servertest.ReadMeta(t, f.H, id)
	rigs.SetMapStep(t, f.H.TicketStore, "resolve-tickets")
	markV1(t, f.CodexHome, writerModel)

	got, err := f.H.Client.Sessions.Prompt(f.Ctx, wire.SessionPromptRequest{ID: id, Continue: true})

	if err != nil {
		t.Fatal(err)
	}
	wantV1Refusal(t, got, wire.CodexRoleWorker, writerModel)
	after := servertest.ReadMeta(t, f.H, id)
	// Not conversation_id: the fake Codex reports its own thread id late.
	for _, k := range []string{"run", "tier"} {
		if after[k] != before[k] {
			t.Errorf("meta %s = %v, want %v kept", k, after[k], before[k])
		}
	}
}

func TestDesignsOpenNew_V1KeepsTheMapAndReportsTheModel(t *testing.T) {
	t.Parallel()
	f := startCodexDesigns(t)
	markV1(t, f.CodexHome, designModel)

	res := f.OpenNew(t, "fresh-idea", "an idea")

	if res.Refused || !res.EpicCreated || res.Session != nil || res.Reason != wire.ReasonSessionCodexV1 ||
		res.Role != wire.CodexRoleDesign || res.Model != designModel || !strings.Contains(res.StartError, designModel) {
		t.Fatalf("open = %+v; want the map kept with a codex v1 start error", res)
	}
	if _, err := os.Stat(filepath.Join(f.H.TicketStore, "proj", "fresh-idea", "ticket.md")); err != nil {
		t.Errorf("map missing: %v", err)
	}
}

func TestCreateSession_V1LeavesAChatAndAClaudeDesignAlone(t *testing.T) {
	t.Parallel()
	f := startCodexDesigns(t)
	claude := config.DefaultAgentsConfig().Claude
	markV1(t, f.CodexHome, writerModel, designModel, claude.Model, claude.Strongest.Model)

	for _, req := range []wire.CreateSessionRequest{
		{Harness: "codex"},
		{Harness: "claude", Ticket: "proj:map"},
	} {
		req.Project, req.Dir = "proj", t.TempDir()
		res, err := f.H.Client.Sessions.Create(f.Ctx, req)
		if err != nil || res.Reason == wire.ReasonSessionCodexV1 {
			t.Errorf("create %s %q = %+v, %v; want no codex v1 refusal", req.Harness, req.Ticket, res, err)
		}
	}
}
