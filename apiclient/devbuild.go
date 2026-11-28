package apiclient

import (
	"context"

	"github.com/elentok/gx/server/wire/ops"
)

// DevBuild reads the running Dev build or the last result.
func (a *Admin) DevBuild(ctx context.Context) (ops.DevBuildStatus, error) {
	var st ops.DevBuildStatus
	err := a.t.get(ctx, "/v1/dev-build", &st)
	return st, err
}

// DevBuildState reads only where the last Dev build stands, so the server runs
// no install target check. An older server runs it and answers the same.
func (a *Admin) DevBuildState(ctx context.Context) (ops.DevBuildState, error) {
	var st ops.DevBuildStatus
	err := a.t.get(ctx, "/v1/dev-build?"+ops.DevBuildStateOnlyParam+"=1", &st)
	return st.State, err
}

// CancelDevBuild asks the running Dev build to stop and returns at once. A
// refusal is a result with a nil error.
func (a *Admin) CancelDevBuild(ctx context.Context) (ops.DevBuildCancelResult, error) {
	var res ops.DevBuildCancelResult
	err := a.t.post(ctx, "/v1/dev-build/cancel", struct{}{}, &res)
	return res, err
}

// StartDevBuild starts a Dev build and returns while it runs. A refusal is a
// result (Refused set), not an error.
func (a *Admin) StartDevBuild(ctx context.Context) (ops.DevBuildStartResult, error) {
	var res ops.DevBuildStartResult
	err := a.t.post(ctx, "/v1/dev-build/start", struct{}{}, &res)
	return res, err
}
