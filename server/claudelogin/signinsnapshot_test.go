package claudelogin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/claudefake"
)

// linkPart marks the sign-in link without its "&", which JSON escapes.
const linkPart = "claude.com/cai/oauth"

// queueTicket stores a ticket and queues it, with the queue paused so that
// nothing launches once the login works again.
func queueTicket(ctx context.Context, t *testing.T, h *servertest.Harness) {
	t.Helper()
	const address = "proj:e/01"
	servertest.WriteTicket(t, h.TicketStore, "proj", "e", "01", "first", "")
	servertest.SetProjectRepo(t, h.TicketStore, "proj", testutil.TempRepo(t))
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	// Refused until the server has indexed the new ticket.
	servertest.WaitState(t, wait, "queueing "+address, func() (bool, string) {
		res, err := h.Client.Queue.Add(ctx, address, "claude")
		return err == nil && !res.Refused, res.Message
	})
}

// noSignInSecrets fails when data, found in where, holds the link or a code.
func noSignInSecrets(t *testing.T, where string, data []byte, codes ...string) {
	t.Helper()
	for _, secret := range append([]string{linkPart}, codes...) {
		if bytes.Contains(data, []byte(secret)) {
			t.Errorf("%s holds %q", where, secret)
		}
	}
}

func snapshotBytes(ctx context.Context, t *testing.T, h *servertest.Harness) []byte {
	t.Helper()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestClaudeLoginRoutesLeaveNoLinkOrCodeBehind(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	fake := claudefake.New(t)
	w := startSignInWeb(t, fake, "ok")
	cookie := servertest.Login(t, w.h.StateDir, w.base)
	queueTicket(ctx, t, w.h)
	evs := events(ctx, t, w.h)
	var seen bytes.Buffer
	read := make(chan struct{})
	go func() {
		defer close(read)
		for ev := range evs {
			_ = json.NewEncoder(&seen).Encode(ev)
		}
	}()

	var codes []string
	var snapshots bytes.Buffer
	for _, tc := range []struct {
		mode string
		// code is empty where the run sends none.
		code string
		want loginwire.ClaudeSignInState
		// cancel is set where the sign-in stays open until a person ends it.
		cancel bool
	}{
		{claudefake.SignInBadCode, "bad-code#one", loginwire.ClaudeSignInStateBadCode, true},
		{claudefake.SignInRefusedCode, "refused-code#two", loginwire.ClaudeSignInStateFailed, false},
		{claudefake.SignInOK, "good-code#three", loginwire.ClaudeSignInStateSuccess, false},
		{claudefake.SignInFail, "", loginwire.ClaudeSignInStateFailed, false},
		{claudefake.SignInHoldCode, "cancelled-code#four", loginwire.ClaudeSignInStateChecking, true},
	} {
		fake.Update(func(s *claudefake.State) { s.SignIn = tc.mode })
		w.call(t, cookie, signInPath+"start", "{}")
		if tc.code != "" {
			codes = append(codes, tc.code)
			w.waitSignIn(t, cookie, loginwire.ClaudeSignInStateLink)
			w.call(t, cookie, signInPath+"code", `{"code":"`+tc.code+`"}`)
		}
		w.waitSignIn(t, cookie, tc.want)
		snapshots.Write(snapshotBytes(ctx, t, w.h))
		if tc.cancel {
			w.call(t, cookie, signInPath+"cancel", "{}")
			w.waitSignIn(t, cookie, loginwire.ClaudeSignInStateCancelled)
			snapshots.Write(snapshotBytes(ctx, t, w.h))
		}
	}
	if err := w.h.Stop(); err != nil {
		t.Fatal(err)
	}
	<-read

	if !bytes.Contains(seen.Bytes(), []byte(loginwire.EventClaudeLoginChanged)) {
		t.Fatalf("events = %q, want the login changes", seen.String())
	}
	noSignInSecrets(t, "the events", seen.Bytes(), codes...)
	noSignInSecrets(t, "a snapshot", snapshots.Bytes(), codes...)
	// The state dir holds the server log; the ticket store holds the run logs.
	if _, err := os.Stat(server.LogPath(w.h.StateDir)); err != nil {
		t.Fatalf("server log: %v", err)
	}
	for _, root := range []string{w.h.StateDir, w.h.TicketStore} {
		files := 0
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			files++
			data, err := os.ReadFile(path)
			noSignInSecrets(t, path, data, codes...)
			return err
		})
		if err != nil || files == 0 {
			t.Fatalf("reading %s: %d files, %v", root, files, err)
		}
	}
}
