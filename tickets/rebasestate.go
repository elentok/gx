package tickets

// The values of Epic.RebaseState; empty means no rebase.
const (
	RebaseStateRebasing = "rebasing"
	RebaseStateFailed   = "failed"
)

// RebasePushRefused is the Epic.RebasePush value of a push the remote refused.
const RebasePushRefused = "refused"

// The Paused reasons an epic shows for each RebaseState.
const (
	RebaseReasonRebasing = "Rebasing on main"
	RebaseReasonFailed   = "Rebase on main failed"
)
