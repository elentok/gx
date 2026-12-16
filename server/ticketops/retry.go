package ticketops

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/backgroundtask"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/transcript"
)

// stopGateAgent stops the agent of a background-task-gate pause that names a
// live task, and its task's process, and confirms them gone. Attaching to an
// agent that waits on a hung task would do nothing, so Retry replaces it. It
// reports whether it stopped one. A gate pause naming no task (the
// dirty-worktree variant), or any other pause, is left alone.
func (o *Ops) stopGateAgent(address string) (bool, error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil || o.d.Registry == nil {
		return false, nil
	}
	dir, err := o.d.Projects.Dir(addr.Project)
	if err != nil {
		return false, nil
	}
	_, t, ok := o.d.Writer.FreshTicket(addr)
	if !ok {
		return false, nil
	}
	tk, err := schema.ParseTicket(t.Path)
	if err != nil || !tk.PausedAsking() || tk.PauseReason != schema.PauseBackgroundTaskGate {
		return false, nil
	}
	if taskID, err := pausedTaskID(queue.TicketRef{Addr: addr, ProjectDir: dir}); err != nil || taskID == "" {
		return false, err
	}
	if run, ok := o.d.Registry.Tracked(addr.String()); ok && run.Session.SessionID != "" && agent.AgentFor(run.Agent) == agent.AgentClaude {
		// Best effort: the agent is stopped next either way.
		if f, ok, err := o.taskFacts(run); err == nil && ok && f.Kind != transcript.BackgroundTaskAgent && f.Process.Alive {
			_ = backgroundtask.Stop(f.Process.PID, backgroundtask.StopGrace)
		}
	}
	anyLive := func(agentrunner.Runner, agentrunner.Session) bool { return true }
	_, _, err = o.SettleLive([]tickets.Address{addr}, true, wire.ReasonTicketLive, anyLive)
	return err == nil, err
}

// Retry serves the retry route. Retry on an answer-class pause whose agent is
// still running prompts that agent through the resume dispatch (status
// prompted); a live-task gate pause stops its agent and task tree and reopens
// the ticket through the same dispatch; every other retry relaunches. An
// investigator's retry always relaunches. A judge ticket's retry starts a new
// judge instead.
func (o *Ops) Retry(web bool) http.HandlerFunc {
	relaunch := queue.HandlerAs(web, o.d.Writer.Relaunch)
	resume := retryResumeHandler(o, web)
	retry := retryJudge(o.d)
	judgeHandler := func(retry func(wire.QueueRequest) (wire.QueueResult, error)) http.HandlerFunc {
		if web {
			// A cancelled judge has no pause round, so no state token. Judges refuses
			// a stale retry: only the current judge can be retried.
			return queue.HandlerWebStateless(retry)
		}
		return queue.Handler(retry)
	}
	judge := judgeHandler(requeueJudgeRetry(o, retry))
	investigatorJudge := judgeHandler(retry)
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var req struct {
			Address string `json:"address"`
		}
		parsed := json.Unmarshal(body, &req) == nil
		person := parsed && (web || r.Header.Get(wire.InvestigateHeader) == "")
		if parsed && isJudge(o.d.Writer, req.Address) {
			if person {
				judge(w, r)
			} else {
				investigatorJudge(w, r)
			}
			return
		}
		if person {
			stopped, err := o.stopGateAgent(req.Address)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if stopped {
				resume(w, r)
				return
			}
		}
		if person && o.PromptsOnRetry(req.Address) {
			resume(w, r)
			return
		}
		relaunch(w, r)
	}
}

// isJudge leaves an address that does not resolve to the other retries, which
// refuse it.
func isJudge(w *ticketwrite.Writer, address string) bool {
	ref, ok, err := w.FindTicket(address)
	return err == nil && ok && ref.Ticket.Type == string(schema.TypeJudge)
}

func retryJudge(d Deps) func(wire.QueueRequest) (wire.QueueResult, error) {
	return func(req wire.QueueRequest) (wire.QueueResult, error) {
		return d.Writer.ResolvedWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
			req.Address = ref.Addr.String()
			return d.Judges.Retry(req)
		})
	}
}
