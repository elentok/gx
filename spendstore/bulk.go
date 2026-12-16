package spendstore

// InsertAll writes every record in one transaction, replacing an earlier copy
// with the same ID as is. It is for loading a big seed fast; the live paths use
// Upsert, which merges.
func (s *Store) InsertAll(recs []Record) error {
	tx, err := s.db.BeginTx(bg, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO record
		(id, harness, at, day, root, project, grp, reason, model, step, input, output, cache_read, cache_write, prompt, dollars)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, r := range recs {
		_, err := stmt.Exec(r.ID, r.Harness, nullableAt(r.At), r.Day, r.Root, r.Project, r.Group, r.Reason, r.Model, r.Step,
			r.Input, r.Output, r.CacheRead, r.CacheWrite, r.Prompt, r.Dollars)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
