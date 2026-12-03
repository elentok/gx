package fixturectl

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

// ClaudeUsage is the usage line of the `claude` subcommand.
const ClaudeUsage = "usage: gxfixture claude <scenario|pid> <action> [value]"

// claudeAction is one control action. parse checks the value without touching
// the fixture, so a bad command fails before any fixture is looked up.
type claudeAction struct {
	parse func(value string) (func(output.Output) error, error)
}

// claudeActions is the one action table; a new action is a new row.
var claudeActions = map[string]claudeAction{
	"login": choice(map[string]func(output.Output) error{
		"ok":         editState(func(s *claudefake.State) { s.LoggedIn = true }),
		"logged-out": editState(func(s *claudefake.State) { s.LoggedIn = false }),
	}),
	// 36 is what the macOS `security` exits with on a locked keychain.
	"keychain": choice(map[string]func(output.Output) error{
		"locked":   editState(func(s *claudefake.State) { s.KeychainExit = 36 }),
		"unlocked": editState(func(s *claudefake.State) { s.KeychainExit = 0 }),
	}),
	"auth-method": choice(map[string]func(output.Output) error{
		"claude.ai": authMethod("claude.ai"),
		"api-key":   authMethod("api_key"),
		"missing":   hideClaude,
	}),
	"api": choice(apiValues(claudefake.APIOK, claudefake.APILoggedOut, claudefake.APIRefresh401,
		claudefake.APIEdge403, claudefake.APIUnreach, claudefake.APISaveRefuse)),
	// Read when `auth login` starts, so an open sign-in keeps its mode.
	"sign-in": choice(signInValues(claudefake.SignInOK, claudefake.SignInHoldLink, claudefake.SignInHoldCode,
		claudefake.SignInBadCode, claudefake.SignInRefusedCode, claudefake.SignInFail, claudefake.SignInNoLink)),
	"login-ends": {parse: parseLoginEnds},
	"advance":    {parse: parseAdvance},
	"turn":       {parse: parseTurn},
	"die":        ticketAgent(killAgent),
	"agent-fail": {parse: parseAgentFail},
	"restart":    {parse: parseRestart},
}

func choice(values map[string]func(output.Output) error) claudeAction {
	return claudeAction{parse: func(value string) (func(output.Output) error, error) {
		run, ok := values[value]
		if !ok {
			return nil, fmt.Errorf("unknown value %q", value)
		}
		return run, nil
	}}
}

func editState(edit func(*claudefake.State)) func(output.Output) error {
	return func(info output.Output) error { return claudefake.Edit(info.ClaudeLogin.StateDir, edit) }
}

func apiValues(values ...string) map[string]func(output.Output) error {
	m := map[string]func(output.Output) error{}
	for _, v := range values {
		m[v] = editState(func(s *claudefake.State) { s.API = v })
	}
	return m
}

func signInValues(modes ...string) map[string]func(output.Output) error {
	m := map[string]func(output.Output) error{}
	for _, mode := range modes {
		m[mode] = editState(func(s *claudefake.State) {
			s.SignIn = mode
			// The fake's own delay is too short to see the refusal before the exit.
			if mode == claudefake.SignInRefusedCode {
				s.SignInExitDelay = time.Second
			}
		})
	}
	return m
}

// hiddenClaude is the name `auth-method missing` gives the fake claude, so that
// PATH no longer finds it.
const hiddenClaude = "claude.hidden"

func hideClaude(info output.Output) error {
	c := info.ClaudeLogin
	return moveIfThere(filepath.Join(c.BinDir, "claude"), filepath.Join(c.BinDir, hiddenClaude))
}

// authMethod sets what the status names. Only claude.ai puts a hidden claude back.
func authMethod(method string) func(output.Output) error {
	return func(info output.Output) error {
		c := info.ClaudeLogin
		if method == "claude.ai" {
			if err := moveIfThere(filepath.Join(c.BinDir, hiddenClaude), filepath.Join(c.BinDir, "claude")); err != nil {
				return err
			}
		}
		return claudefake.Edit(c.StateDir, func(s *claudefake.State) { s.AuthMethod = method })
	}
}

func moveIfThere(from, to string) error {
	if err := os.Rename(from, to); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func parseLoginEnds(value string) (func(output.Output) error, error) {
	days, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("%q is not a number of days", value)
	}
	return func(info output.Output) error {
		c := info.ClaudeLogin
		offset, err := clockOffset(c.ClockFile)
		if err != nil {
			return err
		}
		ends := time.Now().Add(offset).AddDate(0, 0, days)
		return claudefake.Edit(c.StateDir, func(s *claudefake.State) { s.LoginExpiresAt = &ends })
	}, nil
}

func parseAdvance(value string) (func(output.Output) error, error) {
	by, err := time.ParseDuration(value)
	if err != nil {
		return nil, fmt.Errorf("%q is not a duration", value)
	}
	return func(info output.Output) error {
		c := info.ClaudeLogin
		offset, err := clockOffset(c.ClockFile)
		if err != nil {
			return err
		}
		// The server re-reads the file all the time, so it must never see half of it.
		tmp := c.ClockFile + ".tmp"
		if err := os.WriteFile(tmp, []byte((offset + by).String()), 0o644); err != nil {
			return err
		}
		return os.Rename(tmp, c.ClockFile)
	}, nil
}

// clockOffset reads the clock file; a missing one is no offset.
func clockOffset(path string) (time.Duration, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return time.ParseDuration(strings.TrimSpace(string(data)))
}

// ParseClaudeArgs reads `<target> <action> [value]` into those three. An action
// that takes no value gets the empty one.
func ParseClaudeArgs(args []string) ([]string, error) {
	// agent-fail alone takes two values: the ticket and on|off.
	if len(args) < 2 || len(args) > 3 && (len(args) > 4 || args[1] != "agent-fail") {
		return nil, errors.New(ClaudeUsage)
	}
	parsed := []string{args[0], args[1], strings.Join(args[2:], " ")}
	if _, err := parseClaudeAction(parsed[1], parsed[2]); err != nil {
		return nil, err
	}
	return parsed, nil
}

// parseClaudeAction checks an action and its value and returns what applies them.
func parseClaudeAction(action, value string) (func(output.Output) error, error) {
	a, ok := claudeActions[action]
	if !ok {
		names := make([]string, 0, len(claudeActions))
		for name := range claudeActions {
			names = append(names, name)
		}
		slices.Sort(names)
		return nil, fmt.Errorf("unknown action %q (actions: %s)\n%s", action, strings.Join(names, ", "), ClaudeUsage)
	}
	run, err := a.parse(value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w\n%s", action, err, ClaudeUsage)
	}
	return run, nil
}

// Claude is the `claude` subcommand: it changes what the fake Claude login of a
// running fixture reports, moves its login clock, or steers a ticket agent.
func Claude(target, action, value string) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	info, err := findFixture("steer the claude login of", target, worktree, roots, openTimeout, func() { <-time.After(openPoll) })
	if err != nil {
		return err
	}
	return ApplyClaude(info, action, value)
}

// ApplyClaude is Claude on an already found fixture, for a test that holds the
// fixture's output.
func ApplyClaude(info output.Output, action, value string) error {
	run, err := parseClaudeAction(action, value)
	if err != nil {
		return err
	}
	if info.ClaudeLogin == nil {
		return errors.New("the fixture has no fake Claude login (start the claude-login scenario)")
	}
	return run(info)
}
