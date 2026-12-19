package spendstore

import (
	"database/sql"
	"time"
)

// SessionSpent is the dollars of one session (record root) in one group and
// step. Latest is zero when none of the records has a time.
type SessionSpent struct {
	Root    string
	Group   string
	Step    string
	Dollars float64
	Latest  time.Time
}

// SessionsWindow rolls the records of one harness with from <= At < to up by
// root, group and step.
func (s *Store) SessionsWindow(harness string, from, to time.Time) ([]SessionSpent, error) {
	return s.sessions(`at >= ? AND at < ?`, harness, from.UnixNano(), to.UnixNano())
}

// SessionsDay rolls the records of one harness on the local day up by root,
// group and step. It includes records without a time.
func (s *Store) SessionsDay(harness, day string) ([]SessionSpent, error) {
	return s.sessions(`day = ?`, harness, day)
}

func (s *Store) sessions(where string, harness string, args ...any) ([]SessionSpent, error) {
	rows, err := s.db.Query(`SELECT root, grp, step, SUM(dollars), MAX(at) FROM record WHERE harness = ? AND `+where+` GROUP BY root, grp, step ORDER BY root, grp, step`, append([]any{harness}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionSpent
	for rows.Next() {
		var r SessionSpent
		var at sql.NullInt64
		if err := rows.Scan(&r.Root, &r.Group, &r.Step, &r.Dollars, &at); err != nil {
			return nil, err
		}
		if at.Valid {
			r.Latest = time.Unix(0, at.Int64)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
