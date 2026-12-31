package spendstore

import (
	"database/sql"
	"path/filepath"
	"time"
)

// The outcomes of a Small task run. An open run has none.
const (
	SmallTaskMerged  = "merged"
	SmallTaskPR      = "pr"
	SmallTaskStopped = "stopped"
)

// The delivery of a Small task run: how its start flag says it ends.
const (
	SmallTaskDeliveryMerge = "merge"
	SmallTaskDeliveryPR    = "pr"
)

// The steps of a Small task run, as the gx-small-task skill declares them.
const (
	SmallTaskStepGrilling = "Grilling"
	SmallTaskStepWorktree = "Worktree"
	SmallTaskStepPlan     = "Plan"
	SmallTaskStepBuild    = "Build"
	SmallTaskStepCheck    = "Check"
	SmallTaskStepMerge    = "Merge"
	SmallTaskStepOpenPR   = "Open PR"
)

// SmallTaskRun is one `gx-small-task` run. Rows are kept for good.
type SmallTaskRun struct {
	ID      string
	Project string
	// ChatID is the chat's identity in the conversation records; "" when the
	// harness has reported no conversation yet.
	ChatID  string
	Harness string
	// Delivery is the start flag, a SmallTaskDelivery value. It is kept so that the
	// outcome of a finish is known after a server restart.
	Delivery string
	Start    time.Time
	// End is zero and Outcome "" while the run is open.
	End     time.Time
	Outcome string
	// AgentSeconds and Questions are nil while unknown.
	AgentSeconds *int64
	Questions    *int64
	Measured     bool
	// EndReported says a `finish` or `stop` report ended the run, not the loss
	// of its list.
	EndReported bool
	// ReplacedBy is the id of the Small task run whose list replaced this open
	// one; "" for none.
	ReplacedBy string
}

// SmallTasks reads and writes the Small task runs of an open Store, which stays
// the one to close.
type SmallTasks struct{ db *sql.DB }

// SmallTasksOf is the Small task runs of s.
func SmallTasksOf(s *Store) *SmallTasks { return &SmallTasks{db: s.db} }

// WithSmallTasks runs write on the store in stateDir, opening and closing it as
// KeepStepReport does. An empty stateDir keeps nothing.
func WithSmallTasks(stateDir string, write func(*SmallTasks) error) error {
	if stateDir == "" {
		return nil
	}
	s, err := Open(filepath.Join(stateDir, FileName))
	if err != nil {
		return err
	}
	defer s.Close()
	return write(SmallTasksOf(s))
}

// AddSmallTaskRun keeps a new open run; only the fields known at its start.
func (s *SmallTasks) AddSmallTaskRun(r SmallTaskRun) error {
	_, err := s.db.Exec(`INSERT INTO small_task_run(id, project, chat_id, harness, delivery, started_at)
		VALUES (?, ?, ?, ?, ?, ?)`, r.ID, r.Project, r.ChatID, r.Harness, r.Delivery, r.Start.UnixNano())
	return err
}

// StepSmallTaskRun records that the run is now at step. It reopens a stopped
// run, and leaves a delivered one as it is.
func (s *SmallTasks) StepSmallTaskRun(id, step string, at time.Time) error {
	return s.inTx(func(tx *sql.Tx) error {
		// The first statement writes, so the transaction holds the write lock
		// before it reads.
		if _, err := tx.Exec(`UPDATE small_task_run
			SET ended_at = NULL, outcome = NULL, measured = 0, agent_seconds = NULL, questions = NULL,
				end_reported = 0
			WHERE id = ? AND outcome = ?`, id, SmallTaskStopped); err != nil {
			return err
		}
		var here bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM small_task_stretch
				WHERE run_id = ?1 AND step = ?2 AND ended_at IS NULL)
			OR NOT EXISTS (SELECT 1 FROM small_task_run WHERE id = ?1 AND outcome IS NULL)`,
			id, step).Scan(&here); err != nil || here {
			return err
		}
		if err := closeStretch(tx, id, at); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO small_task_stretch(run_id, step, started_at) VALUES (?, ?, ?)`,
			id, step, at.UnixNano())
		return err
	})
}

// FinishSmallTaskRun ends an open run as its delivery says.
func (s *SmallTasks) FinishSmallTaskRun(id string, at time.Time) error {
	return s.endSmallTaskRun(id, at, `end_reported = 1, outcome = CASE delivery WHEN ? THEN ? ELSE ? END`,
		SmallTaskDeliveryMerge, SmallTaskMerged, SmallTaskPR)
}

// StopSmallTaskRun ends an open run as stopped, on the agent's `stop`.
func (s *SmallTasks) StopSmallTaskRun(id string, at time.Time) error {
	return s.endSmallTaskRun(id, at, `end_reported = 1, outcome = ?`, SmallTaskStopped)
}

// DropSmallTaskRun ends as stopped an open run whose list went away.
// replacedBy is as SmallTaskRun.ReplacedBy.
func (s *SmallTasks) DropSmallTaskRun(id, replacedBy string, at time.Time) error {
	return s.endSmallTaskRun(id, at, `replaced_by = ?, outcome = ?`, replacedBy, SmallTaskStopped)
}

// SaveSmallTaskMeasure marks run measured with its new start and end and with
// run's AgentSeconds and Questions, and keeps its conversations. A run that
// changed since it was read is left as it is.
func (s *SmallTasks) SaveSmallTaskMeasure(run SmallTaskRun, start, end time.Time, conversations []string) error {
	return s.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE small_task_run SET started_at = ?, ended_at = ?, agent_seconds = ?,
			questions = ?, measured = 1 WHERE id = ? AND ended_at = ? AND measured = 0`,
			start.UnixNano(), end.UnixNano(), run.AgentSeconds, run.Questions, run.ID, run.End.UnixNano())
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		for _, c := range conversations {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO small_task_conversation(run_id, conversation)
				VALUES (?, ?)`, run.ID, c); err != nil {
				return err
			}
		}
		return nil
	})
}

// endSmallTaskRun leaves an ended run as it is. A run replaced as it starts
// could get a report time before its start, hence the MAX.
func (s *SmallTasks) endSmallTaskRun(id string, at time.Time, setSQL string, setArgs ...any) error {
	return s.inTx(func(tx *sql.Tx) error {
		args := append([]any{at.UnixNano()}, setArgs...)
		if _, err := tx.Exec(`UPDATE small_task_run SET ended_at = MAX(?, started_at), `+setSQL+`
			WHERE id = ? AND outcome IS NULL`, append(args, id)...); err != nil {
			return err
		}
		return closeStretch(tx, id, at)
	})
}

func (s *SmallTasks) inTx(write func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(bg, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func closeStretch(tx *sql.Tx, runID string, at time.Time) error {
	_, err := tx.Exec(`UPDATE small_task_stretch SET ended_at = MAX(?, started_at)
		WHERE run_id = ? AND ended_at IS NULL`, at.UnixNano(), runID)
	return err
}

// AddSmallTaskConversation saves a conversation the run was reported from. A
// repeat, or an unknown ("") conversation, adds nothing.
func (s *SmallTasks) AddSmallTaskConversation(runID, conversation string) error {
	if conversation == "" {
		return nil
	}
	_, err := s.db.Exec(`INSERT OR IGNORE INTO small_task_conversation(run_id, conversation) VALUES (?, ?)`,
		runID, conversation)
	return err
}

// SmallTaskRuns returns every run, oldest first.
func (s *SmallTasks) SmallTaskRuns() ([]SmallTaskRun, error) {
	rows, err := s.db.Query(`SELECT id, project, chat_id, harness, delivery, started_at,
		ended_at, outcome, agent_seconds, questions, measured, end_reported, replaced_by
		FROM small_task_run ORDER BY started_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SmallTaskRun
	for rows.Next() {
		var r SmallTaskRun
		var start int64
		var end sql.NullInt64
		var outcome sql.NullString
		if err := rows.Scan(&r.ID, &r.Project, &r.ChatID, &r.Harness, &r.Delivery, &start,
			&end, &outcome, &r.AgentSeconds, &r.Questions, &r.Measured,
			&r.EndReported, &r.ReplacedBy); err != nil {
			return nil, err
		}
		r.Start, r.Outcome = time.Unix(0, start), outcome.String
		if end.Valid {
			r.End = time.Unix(0, end.Int64)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SmallTaskStretch is one visit to a step of a run.
type SmallTaskStretch struct {
	Step string
	From time.Time
	// To is zero while the stretch is open.
	To time.Time
}

// SmallTaskStretches returns the run's stretches, oldest first.
func (s *SmallTasks) SmallTaskStretches(runID string) ([]SmallTaskStretch, error) {
	rows, err := s.db.Query(`SELECT step, started_at, ended_at FROM small_task_stretch
		WHERE run_id = ? ORDER BY started_at, rowid`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SmallTaskStretch
	for rows.Next() {
		var st SmallTaskStretch
		var from int64
		var to sql.NullInt64
		if err := rows.Scan(&st.Step, &from, &to); err != nil {
			return nil, err
		}
		st.From = time.Unix(0, from)
		if to.Valid {
			st.To = time.Unix(0, to.Int64)
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// SmallTaskConversations returns the run's conversation ids, sorted.
func (s *SmallTasks) SmallTaskConversations(runID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT conversation FROM small_task_conversation
		WHERE run_id = ? ORDER BY conversation`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
