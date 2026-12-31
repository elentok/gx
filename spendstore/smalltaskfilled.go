package spendstore

import "database/sql"

// AddFilledSmallTaskRun stores an ended, measured run read from the history,
// with its stretches and conversations, in one transaction: a crash leaves no
// half run behind. A run whose id is kept already is not changed, and added is
// false.
func (s *SmallTasks) AddFilledSmallTaskRun(r SmallTaskRun, stretches []SmallTaskStretch, conversations []string) (added bool, err error) {
	err = s.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT OR IGNORE INTO small_task_run(id, project, chat_id, harness, delivery,
			started_at, ended_at, outcome, agent_seconds, questions, measured, end_reported)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 1)`,
			r.ID, r.Project, r.ChatID, r.Harness, r.Delivery, r.Start.UnixNano(), r.End.UnixNano(),
			r.Outcome, r.AgentSeconds, r.Questions)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		added = true
		for _, st := range stretches {
			if _, err := tx.Exec(`INSERT INTO small_task_stretch(run_id, step, started_at, ended_at)
				VALUES (?, ?, ?, ?)`, r.ID, st.Step, st.From.UnixNano(), st.To.UnixNano()); err != nil {
				return err
			}
		}
		for _, c := range conversations {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO small_task_conversation(run_id, conversation)
				VALUES (?, ?)`, r.ID, c); err != nil {
				return err
			}
		}
		return nil
	})
	return added, err
}
