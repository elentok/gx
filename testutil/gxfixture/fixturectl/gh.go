package fixturectl

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

// GHUsage is the usage line of the `gh` subcommand.
const GHUsage = "usage: gxfixture gh <scenario|pid> <action> [check]"

// pollTimeout bounds one watcher tick, which may open or mark a PR.
const pollTimeout = 60 * time.Second

// ghAction is one row of the action table. A nil edit only polls.
type ghAction struct {
	takesCheck bool
	edit       func(s *ghfake.State, pr *ghfake.PR, check string) error
}

var ghActions = map[string]ghAction{
	"fail":  {takesCheck: true, edit: finishCheck("FAILURE")},
	"pass":  {takesCheck: true, edit: finishCheck("SUCCESS")},
	"merge": {edit: setPRState("MERGED")},
	"close": {edit: setPRState("CLOSED")},
	"poll":  {},
}

func setPRState(state string) func(*ghfake.State, *ghfake.PR, string) error {
	return func(_ *ghfake.State, pr *ghfake.PR, _ string) error {
		pr.State = state
		return nil
	}
}

// finishCheck ends a check on the PR's head with conclusion, which is also the
// state of a legacy status.
func finishCheck(conclusion string) func(*ghfake.State, *ghfake.PR, string) error {
	return func(s *ghfake.State, pr *ghfake.PR, name string) error {
		checks := s.Checks[pr.HeadSHA]
		i := slices.IndexFunc(checks, func(c ghfake.Check) bool { return c.Name == name })
		if i < 0 {
			names := make([]string, len(checks))
			for j, c := range checks {
				names[j] = c.Name
			}
			return fmt.Errorf("no check %q (checks: %s)", name, strings.Join(names, ", "))
		}
		if checks[i].StatusState != "" {
			checks[i].StatusState = conclusion
		} else {
			checks[i].Status, checks[i].Conclusion = "COMPLETED", conclusion
		}
		return nil
	}
}

// parseGHAction checks an action and its check name without touching a fixture.
func parseGHAction(action, check string) (ghAction, error) {
	a, ok := ghActions[action]
	switch {
	case !ok:
		names := strings.Join(slices.Sorted(maps.Keys(ghActions)), ", ")
		return a, fmt.Errorf("unknown action %q (actions: %s)\n%s", action, names, GHUsage)
	case a.takesCheck && check == "":
		return a, fmt.Errorf("%s: needs a check name\n%s", action, GHUsage)
	case !a.takesCheck && check != "":
		return a, fmt.Errorf("%s: takes no check name, got %q\n%s", action, check, GHUsage)
	}
	return a, nil
}

// ParseGHArgs reads `<target> <action> [check]` into those three.
func ParseGHArgs(args []string) ([]string, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, errors.New(GHUsage)
	}
	parsed := []string{args[0], args[1], ""}
	if len(args) == 3 {
		parsed[2] = args[2]
	}
	if _, err := parseGHAction(parsed[1], parsed[2]); err != nil {
		return nil, err
	}
	return parsed, nil
}

// GH is the `gh` subcommand: it changes the fake GitHub of a running fixture and
// polls the PR.
func GH(target, action, check string) error {
	return withFixture("change the fake GitHub of", target, func(info output.Output) error {
		return ApplyGH(info, action, check)
	})
}

// ApplyGH is GH on an already found fixture, for a test that holds the
// fixture's output.
func ApplyGH(info output.Output, action, check string) error {
	a, err := parseGHAction(action, check)
	if err != nil {
		return err
	}
	if info.GHState == "" {
		return errors.New("the fixture has no fake GitHub (start a pr-flow scenario)")
	}
	if a.edit != nil {
		err := ghfake.Locked(filepath.Dir(info.GHState), func(s *ghfake.State) error {
			i := slices.IndexFunc(s.PRs, func(p ghfake.PR) bool { return p.State == "OPEN" })
			if i < 0 {
				return errors.New("the fake GitHub has no open PR")
			}
			return a.edit(s, &s.PRs[i], check)
		})
		if err != nil {
			return err
		}
	}
	if err := pollPRs(info.Socket); err != nil {
		if a.edit != nil {
			return fmt.Errorf("the fake GitHub was changed, but the PR was not polled: %w", err)
		}
		return fmt.Errorf("poll the PR: %w", err)
	}
	return nil
}

// pollPRs runs one watcher tick of the fixture's server. It dials the fixture's
// socket only, so it cannot reach another server.
func pollPRs(socket string) error {
	ctx, cancel := context.WithTimeout(context.Background(), pollTimeout)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://gx"+prflow.PollRoutePath, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return errors.New("the fixture's server has no poll route (was --gx built without -tags gxfixture?)")
	default:
		return fmt.Errorf("server answered %s", res.Status)
	}
}
