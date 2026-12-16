package spendstore

import (
	"database/sql"
	"errors"
	"path/filepath"
	"time"
)

// StepReport is one `gx agent step` report of a Design session. Reports are
// kept for good; the session's shown step is a separate, wiped value.
type StepReport struct {
	Session string
	// Conversation is the native conversation id the session had at the time;
	// "" when not known yet.
	Conversation string
	At           time.Time
	Step         string
}

// KeepStepReport keeps a report made now in the store in stateDir, opening and
// closing it: reports are rare, so no handle stays open between them. An empty
// stateDir keeps nothing.
func KeepStepReport(stateDir, session, conversation, step string) error {
	if stateDir == "" {
		return nil
	}
	s, err := Open(filepath.Join(stateDir, FileName))
	if err != nil {
		return err
	}
	defer s.Close()
	return s.AddStepReport(StepReport{Session: session, Conversation: conversation, At: time.Now(), Step: step})
}

// AddStepReport keeps one report.
func (s *Store) AddStepReport(r StepReport) error {
	_, err := s.db.Exec(`INSERT INTO step_report(session, conversation, at, step) VALUES (?, ?, ?, ?)`,
		r.Session, r.Conversation, r.At.UnixNano(), r.Step)
	return err
}

// LastStepReport returns the newest report at or before at whose gx session id
// or conversation id is id. ok is false when there is none.
func (s *Store) LastStepReport(id string, at time.Time) (r StepReport, ok bool, err error) {
	var ns int64
	err = s.db.QueryRow(`SELECT session, conversation, at, step FROM step_report
		WHERE (session = ? OR (conversation <> '' AND conversation = ?)) AND at <= ?
		ORDER BY at DESC, rowid DESC LIMIT 1`, id, id, at.UnixNano()).Scan(&r.Session, &r.Conversation, &ns, &r.Step)
	if errors.Is(err, sql.ErrNoRows) {
		return StepReport{}, false, nil
	}
	if err != nil {
		return StepReport{}, false, err
	}
	r.At = time.Unix(0, ns)
	return r, true, nil
}
