package server

import (
	"testing"

	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
)

// A Server with no login must leave the field nil, not hold a nil pointer in it.
func TestClaudeLoginReachesTheQueueDeps(t *testing.T) {
	s := &Server{}
	s.initProjects()
	depsOf := func() any {
		return s.projects.DepsWith(&runnerfake.Runner{}, tickets.Address{}).ClaudeLogin
	}
	if got := depsOf(); got != nil {
		t.Errorf("ClaudeLogin = %#v before the login is built, want nil", got)
	}
	s.claudeLogin = &claudelogin.Login{}
	if got := depsOf(); got != any(s.claudeLogin) {
		t.Errorf("ClaudeLogin = %#v, want the server's login", got)
	}
}
