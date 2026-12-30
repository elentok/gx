package spendstore

// SessionStart is one session of one harness (a record root and Agent group):
// the local day of its first record and the dollars of all its records.
type SessionStart struct {
	Root    string
	Group   string
	Day     string
	Dollars float64
}

// The "+" keeps the outer read off the harness indexes, which would walk every
// record of the harness instead of only the roots the range names.
const sessionsByStartQuery = `SELECT root, grp, MIN(day), SUM(dollars) FROM record
WHERE +harness = ? AND at IS NOT NULL AND root IN (
	SELECT root FROM record WHERE harness = ? AND day >= ? AND day <= ? AND root != '' AND at IS NOT NULL)
GROUP BY root, grp HAVING MIN(day) >= ? AND MIN(day) <= ?
ORDER BY root, grp`

// SessionsByStart lists the sessions whose first record is on a local day in
// from..to (inclusive). Records with no root or no time count nowhere.
func (s *Store) SessionsByStart(harness, from, to string) ([]SessionStart, error) {
	rows, err := s.db.Query(sessionsByStartQuery, harness, harness, from, to, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionStart
	for rows.Next() {
		var r SessionStart
		if err := rows.Scan(&r.Root, &r.Group, &r.Day, &r.Dollars); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
