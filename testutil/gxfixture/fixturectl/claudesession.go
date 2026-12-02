package fixturectl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/transcript"
)

// parseTurn takes a ticket (an address has a "/") or a session's name or id.
func parseTurn(target string) (func(output.Output) error, error) {
	if target == "" {
		return nil, errors.New("needs a ticket or a session")
	}
	run := turnSession
	if strings.Contains(target, "/") {
		run = turnAgent
	}
	return func(info output.Output) error { return run(info, target) }, nil
}

// turnSession sends a chat or design session one prompt and returns once its
// turn ended, on a reply or on an error line.
func turnSession(info output.Output, target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), turnTimeout)
	defer cancel()
	sessions := apiclient.New(info.Socket).Sessions
	list, err := sessions.List(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(s wire.SessionInfo) bool { return s.ID == target || s.Name == target })
	if i < 0 {
		return fmt.Errorf("no session %q", target)
	}
	session := list[i]
	if session.Harness != string(harness.Claude) {
		return fmt.Errorf("session %q is not a Claude session (%s)", target, session.Harness)
	}
	chat, err := sessions.Chat(ctx, session.ID)
	if err != nil {
		return err
	}
	path := transcript.PathIn(harness.LookupEnv(info.Env, "HOME"), session.Dir, chat.ConversationID)
	before, err := assistantLines(path)
	if err != nil {
		return err
	}

	if err := promptWhenIdle(ctx, sessions, session.ID); err != nil {
		return fmt.Errorf("prompt %q: %w", target, err)
	}

	var readErr error
	if !testutil.Poll(turnTimeout, agentPoll, func() bool {
		var after int
		after, readErr = assistantLines(path)
		status, _ := agentfake.PidStatusFor(info.Env, chat.ConversationID)
		return readErr == nil && after > before && status == agentfake.StatusIdle
	}) {
		return errors.Join(fmt.Errorf("the turn of %q did not end within %s", target, turnTimeout), readErr)
	}
	return nil
}

// promptWhenIdle retries a not-idle refusal: the server's status lags the
// fake's turn.
func promptWhenIdle(ctx context.Context, sessions *apiclient.Sessions, id string) error {
	var res wire.SessionResult
	var err error
	testutil.Poll(agentReadyTimeout, agentPoll, func() bool {
		res, err = sessions.Prompt(ctx, wire.SessionPromptRequest{ID: id, Text: "next turn"})
		return err != nil || res.Reason != wire.ReasonSessionNotIdle
	})
	if err != nil {
		return err
	}
	if res.Refused {
		return fmt.Errorf("%s: %s", res.Reason, res.Message)
	}
	return nil
}

// assistantLines counts the transcript's assistant lines; an error turn writes
// one too. A session with no turn yet has no transcript.
func assistantLines(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	n := 0
	for raw := range bytes.Lines(data) {
		var line struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &line) == nil && line.Type == "assistant" {
			n++
		}
	}
	return n, nil
}
