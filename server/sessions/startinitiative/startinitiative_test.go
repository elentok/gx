package startinitiative_test

import (
	"errors"
	"testing"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/startinitiative"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

type fakeHost struct {
	harness string
	err     error
	created []wire.CreateSessionRequest
}

func (h *fakeHost) Epics(string) ([]tickets.Epic, error)         { return nil, nil }
func (h *fakeHost) ArchivedEpics(string) ([]tickets.Epic, error) { return nil, nil }
func (h *fakeHost) SessionMetas() ([]sessions.Meta, error)       { return nil, nil }

func (h *fakeHost) LaunchHarness(string) string { return h.harness }
func (h *fakeHost) TrunkCheckout(string) string { return "/trunk" }
func (h *fakeHost) Workspace(string) string     { return "default" }
func (h *fakeHost) SetMember(_, _ string) error { return nil }
func (h *fakeHost) Changed(string)              {}

func (h *fakeHost) CreateSession(req wire.CreateSessionRequest, _, _ string, _ int) (wire.SessionResult, error) {
	h.created = append(h.created, req)
	return wire.SessionResult{Session: &wire.SessionInfo{ID: "new"}}, h.err
}

func TestPrompt_UsesTheHarnessSkillForm(t *testing.T) {
	t.Parallel()
	for harness, want := range map[string]string{
		"claude": "/gx-initiative proj:x",
		"codex":  "$gx-initiative proj:x",
	} {
		if got := startinitiative.Prompt(harness, "proj", "x"); got != want {
			t.Errorf("Prompt(%s) = %q, want %q", harness, got, want)
		}
	}
}

func TestStart_SendsThePromptOfTheLaunchHarness(t *testing.T) {
	t.Parallel()
	h := &fakeHost{harness: "codex"}
	res := startinitiative.New(h).Start("proj", "x")
	if res.Refused || res.Session == nil {
		t.Fatalf("Start = %+v", res)
	}
	if len(h.created) != 1 || h.created[0].Prompt != "$gx-initiative proj:x" {
		t.Errorf("requests = %+v", h.created)
	}
}

// A holder that does not start is an error from the create, not a refusal.
func TestStart_CreateErrorIsARefusalWithItsText(t *testing.T) {
	t.Parallel()
	h := &fakeHost{harness: "claude", err: errors.New("holder did not start")}
	res := startinitiative.New(h).Start("proj", "x")
	if !res.Refused || res.Reason != wire.ReasonSessionBadRequest || res.Message != "holder did not start" || res.Session != nil {
		t.Errorf("Start = %+v", res)
	}
}
