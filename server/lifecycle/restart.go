package lifecycle

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"syscall"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server/wire/ops"
)

// RestartConfig is what the restart routes read from the server's Config.
type RestartConfig struct {
	Build    string
	StateDir string
	Env      []string
	// RestartBinary names the binary a restart would start; nil means this one.
	RestartBinary func() string
	// SpawnRestart replaces the real spawn; nil means spawn the checked binary.
	SpawnRestart func(bin string) (exited <-chan struct{}, err error)
}

// Restarter serves the restart check and the restart itself.
type Restarter struct {
	cfg RestartConfig
	// agents counts loop agents and live interactive sessions.
	agents func() int
	// blockers lists the work that refuses a restart.
	blockers func() []ops.RestartBlocker
	// instanceID is new on every start: a restart is done when it changes.
	instanceID string
	guard      Guard
}

// Guard is the one this Restarter claims, for the Dev build to claim too.
func (rs *Restarter) Guard() *Guard { return &rs.guard }

// NewRestarter returns a Restarter with a fresh instance id.
func NewRestarter(cfg RestartConfig, agents func() int, blockers func() []ops.RestartBlocker) *Restarter {
	return &Restarter{cfg: cfg, agents: agents, blockers: blockers, instanceID: newInstanceID()}
}

func newInstanceID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Instance is the id that changes on every server start.
func (rs *Restarter) Instance() string { return rs.instanceID }

// ServeWrite handles POST /v1/restart.
func (rs *Restarter) ServeWrite(w http.ResponseWriter, r *http.Request) {
	var req ops.RestartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// Claimed before the check: during a build it would run a half-written
	// binary. A started restart keeps the claim while its process runs, so a second
	// request cannot race the new server.
	if err := rs.guard.ClaimRestart(); err != nil {
		wire.WriteJSON(w, claimRefusal(err))
		return
	}
	res := rs.restart(r, req)
	if !res.Started {
		rs.guard.ReleaseRestart()
	}
	wire.WriteJSON(w, res)
}

func claimRefusal(err error) ops.RestartResult {
	if errors.Is(err, ErrBuildRunning) {
		return ops.RestartRefusedByDevBuild()
	}
	return ops.RestartResult{Refused: true, Reason: ops.ReasonRestartInProgress, Restarting: true,
		Message: "a restart is already running"}
}

func (rs *Restarter) restart(r *http.Request, req ops.RestartRequest) ops.RestartResult {
	rep := rs.Check(r.Context())
	if rep.Status != ops.RestartCheckOK {
		return ops.RestartResult{Refused: true, Reason: ops.ReasonRestartCheck, Report: &rep,
			Message: "the restart check failed: " + rep.Error}
	}
	if !restartConfirmed(req, rep) {
		return ops.RestartResult{Refused: true, Reason: ops.ReasonRestartChanged, Report: &rep,
			Message: "the check changed since you looked at it"}
	}
	// Last, so that work begun during the check is seen.
	if blockers := rs.blockers(); len(blockers) > 0 {
		return ops.RestartResult{Refused: true, Reason: ops.ReasonRestartBlocked, Message: blockedMessage(blockers)}
	}
	spawn := rs.cfg.SpawnRestart
	if spawn == nil {
		spawn = rs.spawnRestart
	}
	exited, err := spawn(rep.Binary)
	if err != nil {
		return ops.RestartResult{Refused: true, Reason: ops.ReasonRestartCheck, Report: &rep,
			Message: "could not start the restart: " + err.Error()}
	}
	go rs.releaseOnExit(exited)
	return ops.RestartResult{Started: true, Restarting: true, RestartLog: rep.RestartLog}
}

// releaseOnExit frees the claim when the restart process ends while this server
// is still up: it gave up, so a retry must be accepted. A restart that works
// stops this server first. A nil channel never closes.
func (rs *Restarter) releaseOnExit(exited <-chan struct{}) {
	if exited == nil {
		return
	}
	<-exited
	rs.guard.ReleaseRestart()
}

// restartConfirmed reports whether the fresh check still matches what the
// dialog showed.
func restartConfirmed(req ops.RestartRequest, rep ops.RestartCheckReport) bool {
	want := ops.NewRestartRequest(rep)
	return req.NewVersion == want.NewVersion && req.ConfigOK == want.ConfigOK &&
		slices.Equal(sortedCopy(req.FailingProjects), want.FailingProjects)
}

func sortedCopy(in []string) []string {
	out := append([]string{}, in...)
	slices.Sort(out)
	return out
}

// spawnRestart starts `gx server restart --continue` from the checked binary in
// its own session, so it outlives this server, which it stops. It logs to
// restart.log itself.
func (rs *Restarter) spawnRestart(bin string) (<-chan struct{}, error) {
	cmd := exec.Command(bin, "server", "restart", "--continue")
	cmd.Env = rs.cfg.Env
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		// The exit status is dropped: restart.log has the child's error.
		_ = cmd.Wait()
	}()
	return exited, nil
}
