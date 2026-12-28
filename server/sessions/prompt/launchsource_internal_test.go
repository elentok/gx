package prompt

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/transcript"
)

func TestLaunchSource_TranscriptUnderAnotherProjectFolder(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), t.TempDir()
	log := slog.New(slog.DiscardHandler)
	env := func() projects.Env { return projects.Env{Env: []string{"HOME=" + home}} }
	p := New(Deps{Log: log, Projects: projects.NewRegistry(env, log, nil, nil, nil, nil, nil)})
	if err := sessions.WriteMeta(dir, sessions.Meta{Dir: "/moved", ConversationID: "conv"}); err != nil {
		t.Fatal(err)
	}
	source := (&firstPrompt{dir: dir, p: p, log: log}).launchSource()

	// Written after the source counts, as a new chat's transcript is.
	path := transcript.PathIn(home, "/first", "conv")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	record := `{"type":"user","message":{"role":"user","content":"/fix"}}` + "\n"
	if err := os.WriteFile(path, []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}

	// The clock never moves past Grace: one read of the transcript decides.
	now := time.Now()
	proof := claudeui.LaunchProof{
		FirstUser: source,
		Pane:      func() (string, error) { return "", nil },
		Now:       func() time.Time { return now },
		Sleep:     func(d time.Duration) { now = now.Add(d) },
	}
	caps := claudeui.LaunchProofCaps{Grace: time.Second, UnknownGrace: time.Second, Poll: time.Second}
	if err := claudeui.CheckLaunchDelivered(context.Background(), proof, "/fix", caps); err != nil {
		t.Errorf("launch proof: %v", err)
	}
}
