package rigs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

// LaunchPrompt is the slash first prompt a launch session starts with.
var LaunchPrompt = harness.SkillCommand("claude", "gx-implement", "gx:epic/01")

// LaunchFixture is a claude session started with a first prompt. Home holds the
// fake's transcript and Dir is the session's working directory.
type LaunchFixture struct {
	H         *servertest.Harness
	Ctx       context.Context
	Evs       <-chan wire.Event
	ID, Conv  string
	Home, Dir string
}

// StartLaunchSession starts a claude session whose "claude" is the TUI fake
// with env, found ahead of the caller's PATH. A non-nil tune edits the server
// config.
func StartLaunchSession(t *testing.T, path string, tune func(*server.Config), env ...string) LaunchFixture {
	t.Helper()
	bin, home := t.TempDir(), t.TempDir()
	// The fake writes its transcript under CLAUDE_CONFIG_DIR, where transcript.PathIn looks.
	config := filepath.Join(home, ".claude")
	exports := "export " + agentfake.TUIEnv + "=1"
	for _, e := range env {
		exports += " '" + e + "'"
	}
	script := "#!/bin/sh\n" + exports + "\nexec '" + os.Args[0] + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, t.TempDir(),
		servertest.WithTestHolder(),
		func(c *server.Config) {
			c.LaunchTimings.Grace = 6 * time.Second
			c.LaunchTimings.Window = 600 * time.Millisecond
			c.LaunchTimings.Poll = 20 * time.Millisecond
			c.LaunchTimings.RetypeEvery = 200 * time.Millisecond
			if tune != nil {
				tune(c)
			}
		},
		servertest.WithEnv("PATH="+bin+string(os.PathListSeparator)+path, "HOME="+home, "CLAUDE_CONFIG_DIR="+config),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: dir, Harness: "claude", Prompt: LaunchPrompt})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	id := res.Session.ID
	conv, _ := servertest.ReadMeta(t, h, id)["conversation_id"].(string)
	return LaunchFixture{H: h, Ctx: ctx, Evs: evs, ID: id, Conv: conv, Home: home, Dir: dir}
}

// LaunchRecords counts the transcript's person messages that are the launch command.
func (f LaunchFixture) LaunchRecords() int {
	msgs, _, _ := transcript.ReadChat(transcript.PathIn(f.Home, f.Dir, f.Conv), "")
	n := 0
	for _, m := range msgs {
		if m.Role == transcript.ChatRolePerson && m.Text == LaunchPrompt {
			n++
		}
	}
	return n
}

// WaitForUserRecord waits for the launch command to reach the transcript.
func (f LaunchFixture) WaitForUserRecord(t *testing.T) {
	t.Helper()
	servertest.WaitFor(t, 15*time.Second, "the launch command in the transcript", func() bool { return f.LaunchRecords() > 0 })
}
