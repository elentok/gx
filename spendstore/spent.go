package spendstore

import "time"

// Spent is the dollars of one timed record.
type Spent struct {
	At      time.Time
	Group   string
	Dollars float64
	Step    string
}

// SpentWindow lists the records of one harness with from <= At < to, oldest
// first. Records without At are never listed.
func (s *Store) SpentWindow(harness string, from, to time.Time) ([]Spent, error) {
	rows, err := s.db.Query(`SELECT at, grp, dollars, step FROM record WHERE harness = ? AND at >= ? AND at < ? ORDER BY at`, harness, from.UnixNano(), to.UnixNano())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Spent
	for rows.Next() {
		var at int64
		var r Spent
		if err := rows.Scan(&at, &r.Group, &r.Dollars, &r.Step); err != nil {
			return nil, err
		}
		r.At = time.Unix(0, at)
		out = append(out, r)
	}
	return out, rows.Err()
}
