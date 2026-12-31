package mockcapture

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed openstate.js
var openStateScript string

//go:embed settle.js
var stopChangingScript string

const (
	touchMaxWidth      = 744
	defaultSettleLimit = 20 * time.Second
	holdPrefix         = "hold:"
	answerPrefix       = "answer:"
	failPrefix         = "fail:"
)

// cannedAnswer is what an "answer:" entry of StateOpen.Clicks asks for.
type cannedAnswer struct {
	Text string `json:"text"`
	Body string `json:"body"`
}

// stateSessions numbers the sessions of this process's runs.
var stateSessions atomic.Int64

// StateOpen is one state to bring on screen.
type StateOpen struct {
	URL           string
	Width, Height int
	// Clicks are steps, run in order: a selector is clicked, "press:<key>"
	// presses a key or a combination, named as Playwright names keys, and
	// "type:<text>" types into the focused element. Three entries are no step and
	// hold from the opening of the page on: requests with the text of
	// "hold:<text>" in their URL are never answered, which keeps a loading state
	// on screen, those of "fail:<text>" fail, and those of
	// "answer:<text> <json>" get the JSON and never reach the server.
	Clicks []string
	// SignIn and Step are JavaScript functions of the page of the new context.
	// SignIn, which may be empty, runs before the URL is opened. Step runs once
	// the state has settled, and what it returns is the result.
	SignIn, Step string
	// Hide, which may be empty, is a function of the document. It runs on the
	// settled page before each click and before Step.
	Hide string
	// LeftOut is the parts Hide hides. A failed click then says whether only one
	// of them holds its target.
	LeftOut []string
	// Parts is the data-mock-part names to wait for, after the clicks. One that
	// never shows within SettleLimit is no failure.
	Parts []string
	// SettleLimit is how long the page may keep changing; 0 means 20s.
	SettleLimit time.Duration
}

// StateFailure is why a state did not open.
type StateFailure struct {
	// Kind is "sign-in", "open", "click", "settle", "step" or "names".
	Kind string `json:"kind"`
	// Click is the whole entry of a failed step.
	Click   string `json:"click"`
	Message string `json:"message"`
	// Unreachable says the failed click matches only inside StateOpen.LeftOut.
	Unreachable bool `json:"unreachable"`
}

func (f *StateFailure) Error() string {
	switch f.Kind {
	case "click":
		return fmt.Sprintf("click %q failed: %s", f.Click, f.Message)
	case "settle":
		return "the page did not settle: " + f.Message
	case "names":
		return f.Message
	}
	return f.Kind + " failed: " + f.Message
}

// Touch says whether a state of this width runs on a touch screen.
func Touch(width int) bool { return width <= touchMaxWidth }

// OpenState brings one state on screen with one run-code call, in a new browser
// context of its own session, and decodes what s.Step returned into result,
// which may be nil. b.Session is not used. A state that did not open is a
// *StateFailure. Cancelling ctx stops the run by closing its session: killing
// the client would leave the code running.
func OpenState(ctx context.Context, b Browser, s StateOpen, result any) (err error) {
	code, err := stateScript(s)
	if err != nil {
		return err
	}
	b, closeSession, err := openOwnSession(b)
	defer func() { err = errors.Join(err, closeSession()) }()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	var reply struct {
		Value   json.RawMessage `json:"value"`
		Failure *StateFailure   `json:"failure"`
	}
	done := make(chan error, 1)
	go func() { done <- b.RunCodeFile(code, &reply) }()
	select {
	case err := <-done:
		switch {
		case err != nil:
			return err
		case reply.Failure != nil:
			return reply.Failure
		case result == nil || reply.Value == nil:
			return nil
		}
		return json.Unmarshal(reply.Value, result)
	case <-ctx.Done():
		closeErr := closeSession()
		<-done
		return errors.Join(ctx.Err(), closeErr)
	}
}

// openOwnSession opens a new session on about:blank and returns b in it. The
// caller calls closeSession, also when the open failed; it closes only once.
func openOwnSession(b Browser) (own Browser, closeSession func() error, err error) {
	b.Session = fmt.Sprintf("gx-state-%d-%d", os.Getpid(), stateSessions.Add(1))
	closeSession = sync.OnceValue(func() error { return b.command("close") })
	return b, closeSession, b.command("open", "about:blank")
}

func stateScript(s StateOpen) (string, error) {
	settle := s.SettleLimit
	if settle == 0 {
		settle = defaultSettleLimit
	}
	signIn := s.SignIn
	if signIn == "" {
		signIn = "async () => {}"
	}
	hide := s.Hide
	if hide == "" {
		hide = "null"
	}
	clicks, holds, fails, answers := []string{}, []string{}, []string{}, []cannedAnswer{}
	for _, entry := range s.Clicks {
		if text, ok := strings.CutPrefix(entry, holdPrefix); ok {
			holds = append(holds, text)
		} else if rest, ok := strings.CutPrefix(entry, answerPrefix); ok {
			text, body, _ := strings.Cut(rest, " ")
			if text == "" || !json.Valid([]byte(body)) {
				return "", fmt.Errorf("entry %q: want %s<text> <json>", entry, answerPrefix)
			}
			answers = append(answers, cannedAnswer{Text: text, Body: body})
		} else if text, ok := strings.CutPrefix(entry, failPrefix); ok {
			fails = append(fails, text)
		} else {
			clicks = append(clicks, entry)
		}
	}
	job, err := json.Marshal(map[string]any{
		"url": s.URL, "width": s.Width, "height": s.Height, "touch": Touch(s.Width),
		"holds": holds, "fails": fails, "answers": answers, "clicks": clicks, "settleMs": settle.Milliseconds(), "leftOut": append([]string{}, s.LeftOut...),
		"parts": append([]string{}, s.Parts...),
	})
	if err != nil {
		return "", err
	}
	// One pass, so that nothing inside an inserted value is replaced again.
	return strings.NewReplacer("__JOB__", string(job), "__SIGN_IN__", signIn, "__STEP__", s.Step, "__HIDE__", hide, "__REACH__", reachScript, "__SETTLE__", stopChangingScript).
		Replace(openStateScript), nil
}
