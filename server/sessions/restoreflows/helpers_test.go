package restoreflows_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// The servertest harness runs this test binary as its session holder; without
// that call the binary re-runs the suite in every child and forks without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

var (
	readMeta             = servertest.ReadMeta
	report               = servertest.Report
	killWhileDown        = servertest.KillWhileDown
	waitForHolder        = servertest.WaitForHolder
	startFakeSessionWith = servertest.StartFakeSessionWith
	stopFakeSession      = servertest.StopFakeSession
	stoppedCodexSession  = rigs.StoppedCodexSession
	registerProj         = rigs.RegisterProj
	writeCodexRollout    = rigs.WriteCodexRollout
	waitForSnapshot      = rigs.WaitForSnapshot
)

func resumeOnStart(c *server.Config) { c.AgentsResumeOnStart = true }

func editMeta(t *testing.T, h *servertest.Harness, id string, fields map[string]any) {
	t.Helper()
	meta := readMeta(t, h, id)
	maps.Copy(meta, fields)
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.SessionsDir, id, "meta.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func removeChat(ctx context.Context, t *testing.T, h *servertest.Harness, id string) {
	t.Helper()
	res, err := h.Client.Sessions.RemoveMany(ctx, []string{id}, false)
	if err != nil || len(res.Results) != 1 || res.Results[0].Refused() {
		t.Fatalf("remove = %+v, %v", res, err)
	}
}

// restoreRemoved restores the removed chat named by req and returns the id of
// its new session.
func restoreRemoved(ctx context.Context, t *testing.T, h *servertest.Harness, req wire.SessionResumeRequest) string {
	t.Helper()
	res, err := h.Client.Sessions.ResumeOnModel(ctx, req)
	if err != nil || res.Refused || res.Session == nil {
		t.Fatalf("restore %s = %+v, %v", req.ID, res, err)
	}
	return res.Session.ID
}
