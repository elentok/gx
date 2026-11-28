package ops

// EventDevBuildChanged announces a Dev build that started or ended, and, rate
// limited, one that printed output.
const EventDevBuildChanged = "dev-build-changed"

// DevBuildStateOnlyParam is the read's query parameter that skips the install
// target check, for a caller that needs State alone.
const DevBuildStateOnlyParam = "state-only"

// Dev build refusal reasons.
const (
	ReasonDevBuildNoCheckout = "no-checkout"
	ReasonDevBuildRunning    = "build-running"
	ReasonDevBuildNone       = "no-build"
	// The two target reasons are also the status's off codes.
	ReasonDevBuildTargetUnknown  = "target-unknown"
	ReasonDevBuildTargetMismatch = "target-mismatch"
)

// DevBuildState is where the last Dev build stands.
type DevBuildState string

const (
	DevBuildStateIdle    DevBuildState = "idle"
	DevBuildStateRunning DevBuildState = "running"
	DevBuildStateDone    DevBuildState = "done"
	DevBuildStateFailed  DevBuildState = "failed"
	// DevBuildStateCancelled carries no exit code and no reason.
	DevBuildStateCancelled DevBuildState = "cancelled"
)

// DevBuildStatus is the running Dev build, else the last result, else idle. The
// times are computed by the server, so a client's clock plays no part. They and
// ExitCode are pointers because 0 differs from absent.
type DevBuildStatus struct {
	State DevBuildState `json:"state"`
	// BuildID differs on every start; absent while idle.
	BuildID string `json:"build_id,omitempty"`
	// Checkout is the build's own, and the current one while idle.
	Checkout string `json:"checkout,omitempty"`
	// DurationMs is the elapsed time while running and the final time after.
	DurationMs *int64 `json:"duration_ms,omitempty"`
	// EndedAgoMs is the time since the build ended, on a result only.
	EndedAgoMs *int64 `json:"ended_ago_ms,omitempty"`
	// ExitCode is absent without a result, and on a failure that has a Reason.
	ExitCode *int   `json:"exit_code,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// LogPath is the file with the build's whole raw output; absent while idle,
	// and when the file could not be created.
	LogPath string `json:"log_path,omitempty"`
	// Output is the build's last lines, without colour codes or redrawn text.
	Output []string `json:"output,omitempty"`
	// InstallTarget is where `make install` in the checkout writes, and
	// RestartBinary what a restart starts, both with symlinks unresolved. Either
	// is absent when gx cannot find it, and both without a Dev checkout. While a
	// build runs they are the ones found at its start.
	InstallTarget string `json:"install_target,omitempty"`
	RestartBinary string `json:"restart_binary,omitempty"`
	// OffCode says why Build is off, absent when it is allowed, and OffReason
	// is the text to show for it. An earlier result stays beside them.
	OffCode   string `json:"off_code,omitempty"`
	OffReason string `json:"off_reason,omitempty"`
}

// DevBuildStartResult is the start route's answer. A refusal is a result, not an
// error.
type DevBuildStartResult struct {
	Refused bool   `json:"refused"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// DevBuildCancelResult is the cancel route's answer. Accepted means the stop has
// begun, not that the build has ended.
type DevBuildCancelResult struct {
	Refused bool   `json:"refused"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}
