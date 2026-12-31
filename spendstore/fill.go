package spendstore

import (
	"database/sql"
	"errors"
)

// FillView is what the store holds when a fill plans its records.
type FillView struct {
	// Roots holds every non-empty stored root, of any harness.
	Roots map[string]bool
	// Unrooted holds the records of the filled harness without a root, except
	// those with a "history/" id.
	Unrooted []Record
}

// FillAbsent adds the records of plan whose ids are not stored, and stores the
// day of every record of plan as partial for harness, in one transaction. An
// existing record is never changed.
//
// plan runs while the write lock is held, so it must not write through the
// store: that write would wait for this one and fail.
func (s *Store) FillAbsent(harness string, plan func(FillView) []Record) error {
	tx, err := s.db.BeginTx(bg, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	view, err := fillView(tx, harness)
	if err != nil {
		return err
	}
	for _, r := range plan(view) {
		if r.ID == "" {
			return errors.New("spendstore: record without id")
		}
		_, err := tx.Exec(`INSERT INTO `+recordRow+`ON CONFLICT(id) DO NOTHING`, recordArgs(r)...)
		if err != nil {
			return err
		}
		// A skipped record marks its day too: a repeated fill must leave the same
		// states as the first.
		_, err = tx.Exec(`INSERT OR REPLACE INTO coverage (harness, day, state) VALUES (?,?,?)`, harness, r.Day, CoveragePartial)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func fillView(tx *sql.Tx, harness string) (FillView, error) {
	view := FillView{Roots: map[string]bool{}}

	roots, err := tx.Query(`SELECT DISTINCT root FROM record WHERE root <> ''`)
	if err != nil {
		return view, err
	}
	defer roots.Close()
	for roots.Next() {
		var root string
		if err := roots.Scan(&root); err != nil {
			return view, err
		}
		view.Roots[root] = true
	}
	if err := roots.Err(); err != nil {
		return view, err
	}

	// GLOB, not LIKE: LIKE ignores case.
	rows, err := tx.Query(selectRecord+`WHERE harness = ? AND root = '' AND id NOT GLOB 'history/*'`, harness)
	if err != nil {
		return view, err
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return view, err
		}
		view.Unrooted = append(view.Unrooted, r)
	}
	return view, rows.Err()
}
