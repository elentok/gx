package apiclient

import (
	"context"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/progress"
)

// progressLists holds the Progress list methods of Sessions, which embeds it.
type progressLists struct {
	t *transport
}

// StartProgress declares a chat's Progress list. A refusal is a result
// (Refused set), not an error.
func (s *progressLists) StartProgress(ctx context.Context, req progress.ProgressStartRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/progress/start", req, &res)
	return res, err
}

// StepProgress reports the step of the list an agent starts. A refusal is a
// result (Refused set), not an error.
func (s *progressLists) StepProgress(ctx context.Context, req progress.ProgressStepRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/progress/step", req, &res)
	return res, err
}

// SkipProgress reports a step an agent passes over. A refusal is a result
// (Refused set), not an error.
func (s *progressLists) SkipProgress(ctx context.Context, req progress.ProgressSkipRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/progress/skip", req, &res)
	return res, err
}

// StopProgress reports why an agent stopped early. A refusal is a result
// (Refused set), not an error.
func (s *progressLists) StopProgress(ctx context.Context, req progress.ProgressStopRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/progress/stop", req, &res)
	return res, err
}

// FinishProgress reports that a list is done. A refusal is a result (Refused
// set), not an error.
func (s *progressLists) FinishProgress(ctx context.Context, id string) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/progress/finish", wire.SessionRequest{ID: id}, &res)
	return res, err
}

// SessionStart reports that a chat's conversation started. A refusal is a result
// (Refused set), not an error.
func (s *progressLists) SessionStart(ctx context.Context, req progress.SessionStartRequest) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/progress/session-start", req, &res)
	return res, err
}

// RemoveProgress takes the list off a session. A refusal is a result (Refused
// set), not an error.
func (s *progressLists) RemoveProgress(ctx context.Context, id string) (wire.SessionResult, error) {
	var res wire.SessionResult
	err := s.t.post(ctx, "/v1/sessions/progress/remove", wire.SessionRequest{ID: id}, &res)
	return res, err
}
