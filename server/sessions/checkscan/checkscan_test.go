package checkscan_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// start runs a server with project proj, whose repo is its trunk checkout, and
// project norepo, which has no repo.
func start(t *testing.T, opts ...func(*server.Config)) rigs.DesignsFixture {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	servertest.WriteTicket(t, store, "norepo", "plain", "01", "first", "")
	// No "repo" key at all: an empty one resolves the current folder.
	if err := os.WriteFile(filepath.Join(store, "norepo", "project.json"), []byte(`{"name":"norepo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return rigs.StartDesignsIn(t, store, opts...)
}

func scan(t *testing.T, f rigs.DesignsFixture, project string) wire.SessionResult {
	t.Helper()
	code, body := servertest.WebPostJSON(t, f.Base+"/v1/sessions/start-check-scan",
		`{"project":"`+project+`"}`, f.Ck, "", servertest.JSONPost(f.Base))
	var res wire.SessionResult
	if err := json.Unmarshal([]byte(body), &res); err != nil || code != http.StatusOK {
		t.Fatalf("start-check-scan = %d %q (%v)", code, body, err)
	}
	return res
}

func TestStartCheckScan_ChatInTrunkAndSecondStartReturnsIt(t *testing.T) {
	t.Parallel()
	for harness, prompt := range map[string]string{"claude": "/gx-project proj", "codex": "$gx-project proj"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			f := start(t, servertest.WithDefaultHarness(harness))

			first := scan(t, f, "proj")
			if first.Refused || first.Session == nil {
				t.Fatalf("start = %+v, want a session", first)
			}
			got, err := filepath.EvalSymlinks(first.Session.Dir)
			want, wantErr := filepath.EvalSymlinks(f.Repo)
			if err != nil || wantErr != nil || got != want {
				t.Errorf("dir = %s (%v), want the trunk checkout %s (%v)", got, err, want, wantErr)
			}
			if first.Session.Name != "check-scan-proj" || first.Session.Harness != harness {
				t.Errorf("session = %+v, want name check-scan-proj on %s", first.Session, harness)
			}
			if p := servertest.ReadMeta(t, f.H, first.Session.ID)["first_prompt"]; p != prompt {
				t.Errorf("first prompt = %v, want %q", p, prompt)
			}

			second := scan(t, f, "proj")
			if second.Refused || second.Session == nil || second.Session.ID != first.Session.ID {
				t.Errorf("second start = %+v, want session %s", second, first.Session.ID)
			}
			if live := f.Live(t); len(live) != 1 {
				t.Errorf("live sessions = %d, want 1", len(live))
			}
		})
	}
}

func TestStartCheckScan_Refusals(t *testing.T) {
	t.Parallel()
	f := start(t)
	for project, reason := range map[string]string{
		"no-such-project": wire.ReasonUnknownProject,
		"norepo":          wire.ReasonSessionBadRequest,
	} {
		if res := scan(t, f, project); !res.Refused || res.Reason != reason || res.Message == "" {
			t.Errorf("%s: start = %+v, want refusal %s with a message", project, res, reason)
		}
	}
	if live := f.Live(t); len(live) != 0 {
		t.Errorf("refusals started %d sessions", len(live))
	}
}

func TestStartCheckScan_PassesOnASessionCreateRefusal(t *testing.T) {
	t.Parallel()
	f := start(t, servertest.WithDefaultHarness("no-such-harness"))
	res := scan(t, f, "proj")
	if !res.Refused || res.Reason != wire.ReasonSessionUnknownHarness || !strings.Contains(res.Message, "no-such-harness") {
		t.Errorf("start = %+v, want session create's unknown-harness refusal", res)
	}
}
