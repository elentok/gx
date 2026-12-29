package tickets

// The Epic.RebaseState and RebasePush values, and each state's Paused reason.
const (
	RebaseStateRebasing  = "rebasing"
	RebaseStateFailed    = "failed"
	RebasePushPending    = "pending"
	RebasePushRefused    = "refused"
	RebaseReasonRebasing = "Rebasing on main"
	RebaseReasonFailed   = "Rebase on main failed"
)

// IsRebasing reports any rebase state set, a failed one too, not just "rebasing".
func (e Epic) IsRebasing() bool { return e.RebaseState != "" }

// RebaseFailed reports a failed rebase.
func (e Epic) RebaseFailed() bool { return e.RebaseState == RebaseStateFailed }

// PushRefused reports that the remote refused the push after a rebase.
func (e Epic) PushRefused() bool { return e.RebasePush == RebasePushRefused }
