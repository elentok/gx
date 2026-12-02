package fixturectl

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/tickets"
)

const pingTimeout = 10 * time.Second

// ReplaceQuestion is the `replace-question` subcommand: it answers the open
// question of a ticket of a running fixture, asks questionseed.Replacement and
// tells the server the ticket changed.
func ReplaceQuestion(target, address string) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	info, err := findFixture("replace a question in", target, worktree, roots, openTimeout, func() { <-time.After(openPoll) })
	if err != nil {
		return err
	}
	return replaceQuestion(info, address, func(socket, address string) error {
		ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
		defer cancel()
		return apiclient.New(socket).Tickets.Changed(ctx, address)
	})
}

func dataHome(info output.Output) (string, error) {
	for _, kv := range info.Env {
		if v, ok := strings.CutPrefix(kv, "XDG_DATA_HOME="); ok && v != "" {
			return v, nil
		}
	}
	return "", fmt.Errorf("the fixture's env has no XDG_DATA_HOME")
}

func replaceQuestion(info output.Output, address string, changed func(socket, address string) error) error {
	a, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return err
	}
	if a.Project == "" {
		return fmt.Errorf("%q names no project (want project:epic/NN)", address)
	}
	data, err := dataHome(info)
	if err != nil {
		return err
	}
	pattern := filepath.Join(data, "gx", "tickets", a.Project, a.Epic, "issues", a.ID+"-*.md")
	found, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}
	if len(found) != 1 {
		return fmt.Errorf("%s: %d ticket files match %s", a, len(found), pattern)
	}
	if err := questionseed.Replace(found[0], questionseed.Replacement); err != nil {
		return err
	}
	return changed(info.Socket, a.String())
}
