package fixturectl

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/transcript"
)

// ParseAppendMessageArgs reads `<scenario|pid> <session> <text>`.
func ParseAppendMessageArgs(args []string) (target, session, text string, err error) {
	if len(args) != 3 {
		return "", "", "", errors.New("usage: gxfixture append-message <scenario|pid> <session> <text>")
	}
	return args[0], args[1], args[2], nil
}

// Add runs `add-results`, `add-ready-epic` or `append-message`; args[0] is the verb.
func Add(args []string) error {
	switch args[0] {
	case "append-message":
		return AppendMessage(args[1], args[2], args[3])
	case "add-ready-epic":
		return AddReadyEpic(args[1], args[2])
	}
	n, err := strconv.Atoi(args[2])
	if err != nil {
		return fmt.Errorf("add-results: %q is not a number", args[2])
	}
	return AddResults(args[1], n)
}

// AppendMessage is the `append-message` subcommand: it appends one assistant
// text message to a chat session of a running fixture. The server notices the
// transcript change itself, so there is no ping.
func AppendMessage(target, session, text string) error {
	return withFixture("append a message to", target, func(info output.Output) error {
		return appendMessage(info, session, text)
	})
}

func envValue(info output.Output, key string) string {
	for _, kv := range info.Env {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

func appendMessage(info output.Output, session, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("the message text is empty")
	}
	data, err := dataHome(info)
	if err != nil {
		return err
	}
	home := envValue(info, "HOME")
	if home == "" {
		return fmt.Errorf("the fixture's env has no HOME")
	}
	meta, err := sessions.ReadMeta(filepath.Join(data, "gx", "sessions", session))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("session %q not found", session)
	}
	if err != nil {
		return err
	}
	path := transcript.PathIn(home, meta.Dir, meta.ConversationID)
	return agentfake.AppendMessage(path, "assistant", []any{map[string]any{"type": "text", "text": text}})
}
