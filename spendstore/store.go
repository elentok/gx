// Package spendstore owns spend.db: one SQLite file in the state dir with one
// record per Claude response and per Codex request (ADR 0056). Several
// processes may open the file; WAL keeps readers off the writer.
package spendstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"time"

	"github.com/elentok/gx/tokenledger"
	_ "modernc.org/sqlite" // pure-Go driver, registers "sqlite"
)

// FileName is the store file inside the state dir.
const FileName = "spend.db"

// Harness names.
const (
	HarnessClaude = "claude"
	HarnessCodex  = "codex"
)

// Coverage of one local day.
const (
	CoverageObserved    = "observed"
	CoveragePartial     = "partial"
	CoverageUnavailable = "unavailable"
)

// Step states besides a step key. StepOld marks a row written before the step
// column existed; the file marks it, so no date guess is needed. StepNone is a
// new row without a step, and is the zero value. Keys are stored as given, so
// StepOld must never be a key.
const (
	StepNone = ""
	StepOld  = "~old"
)

// Whether a subagent made a record. SubagentUnknown is the zero value.
const (
	SubagentUnknown = ""
	SubagentYes     = "yes"
	SubagentNo      = "no"
)

// Record is one response (Claude) or request (Codex).
//
// ID is stable: Claude "<request id>/<message id>", Codex
// "<thread id>#<cumulative total_tokens>". Root, Project and Group are set at
// first sight and persist; a later upsert never changes them.
type Record struct {
	ID      string
	Harness string
	// At is the zero time for a record whose transcript is gone.
	At time.Time
	// Day is the local day (YYYY-MM-DD) the record counts in. Day totals use
	// it, so a record without At stays in its day.
	Day     string
	Root    string
	Project string
	// Cwd is the root rollout's working folder as the rollout names it. Codex
	// only; "" for Claude and imported rows. Kept as first seen, like Project.
	Cwd   string
	Group string
	// Reason says why a Claude record is in the Other group; "" elsewhere.
	Reason string
	Model  string // the raw model id; "" when unknown
	// Step is StepNone, StepOld or a step key. Set when the record is first
	// stored; a later Upsert keeps it, SetStep rewrites it.
	Step string
	// Subagent is SubagentUnknown, SubagentYes or SubagentNo.
	Subagent string

	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	Prompt     int64
	Dollars    float64
}

// GroupSum is the sum of one Agent group.
type GroupSum struct {
	Group      string
	Records    int64
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	Dollars    float64
}

// FileProgress is the checkpoint of one transcript or rollout.
type FileProgress struct {
	Size    int64
	ModTime time.Time
	Offset  int64
}

// Settings are the connection settings, read back from the file.
type Settings struct {
	JournalMode string
	Synchronous string // "NORMAL" when the mode is normal
	BusyTimeout time.Duration
}

const busyTimeout = 5 * time.Second

var bg = context.Background()

// Store is an open spend file. It is safe for concurrent use.
type Store struct {
	db *sql.DB
}

// Open opens (and creates) the store at path.
func Open(path string) (*Store, error) {
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeout.Milliseconds()))
	// Immediate transactions take the write lock up front, so the busy
	// timeout applies instead of a deadlock-style SQLITE_BUSY on upgrade.
	q.Set("_txlock", "immediate")
	u := url.URL{Scheme: "file", Opaque: escapePath(path), RawQuery: q.Encode()}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("spendstore: create schema: %w", err)
	}
	if err := s.addCwdColumn(); err != nil {
		db.Close()
		return nil, fmt.Errorf("spendstore: add cwd column: %w", err)
	}
	// Rows already in the file become old: the default is the marker.
	if err := s.addColumn("record", "step", "TEXT NOT NULL DEFAULT '"+StepOld+"'"); err != nil {
		db.Close()
		return nil, fmt.Errorf("spendstore: add step column: %w", err)
	}
	// Files made before these columns keep their ended runs as not reported.
	if err := s.addColumn("small_task_run", "end_reported", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		db.Close()
		return nil, fmt.Errorf("spendstore: add end_reported column: %w", err)
	}
	if err := s.addColumn("small_task_run", "replaced_by", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, fmt.Errorf("spendstore: add replaced_by column: %w", err)
	}
	if err := s.addSubagentColumn(); err != nil {
		db.Close()
		return nil, fmt.Errorf("spendstore: add subagent column: %w", err)
	}
	if _, err := db.Exec(coveringIndexes); err != nil {
		db.Close()
		return nil, fmt.Errorf("spendstore: create covering indexes: %w", err)
	}
	return s, nil
}

// coveringIndexes answer the grouped reads (SumDays, SumWindow, SpentWindow)
// from the index alone, with no lookup of each row in the table. They hold
// step, so they run after the step column exists. The first two statements
// drop the indexes of earlier builds, which lacked step; a new name keeps
// CREATE INDEX IF NOT EXISTS from keeping them. One Exec is idempotent, so
// every open and a racing second handle may run it. record_model_day answers
// SumModelDays the same way.
const coveringIndexes = `
DROP INDEX IF EXISTS record_sum_day;
DROP INDEX IF EXISTS record_sum_at;
CREATE INDEX IF NOT EXISTS record_sum_day_step ON record(harness, day, project, grp, reason, step, input, output, cache_read, cache_write, dollars);
CREATE INDEX IF NOT EXISTS record_sum_at_step ON record(harness, at, grp, step, input, output, cache_read, cache_write, dollars);
CREATE INDEX IF NOT EXISTS record_model_day ON record(harness, day, project, model, dollars);
`

func (s *Store) addCwdColumn() error {
	return s.addColumn("record", "cwd", "TEXT NOT NULL DEFAULT ''")
}

// addSubagentColumn adds the column and fills the Codex rows from their ids
// ("<thread id>#<total>") in one transaction, so a stop between the two cannot
// leave them unfilled. An id without "#" stays unknown.
func (s *Store) addSubagentColumn() error {
	// The transaction is immediate, so no other handle can add the column
	// between the check and the alter.
	tx, err := s.db.BeginTx(bg, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	err = tx.QueryRow(`SELECT count(*) FROM pragma_table_info('record') WHERE name = 'subagent'`).Scan(&n)
	if err != nil || n > 0 {
		return err
	}
	if _, err := tx.Exec(`ALTER TABLE record ADD COLUMN subagent TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE record SET subagent = CASE WHEN substr(id, 1, instr(id, '#') - 1) = root THEN ? ELSE ? END
		WHERE harness = ? AND instr(id, '#') > 0 AND root <> ''`, SubagentNo, SubagentYes, HarnessCodex)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// addColumn upgrades a file made before the column existed. It is safe to run
// on every open.
func (s *Store) addColumn(table, name, def string) error {
	const has = `SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`
	var n int
	err := s.db.QueryRow(has, table, name).Scan(&n)
	if err != nil || n > 0 {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + name + ` ` + def)
	if err != nil {
		// A second handle may have added it between the check and the alter.
		if err2 := s.db.QueryRow(has, table, name).Scan(&n); err2 == nil && n > 0 {
			return nil
		}
	}
	return err
}

func escapePath(p string) string {
	return (&url.URL{Path: p}).EscapedPath()
}

// Close closes the file.
func (s *Store) Close() error { return s.db.Close() }

const schema = `
CREATE TABLE IF NOT EXISTS record (
	id          TEXT PRIMARY KEY,
	harness     TEXT NOT NULL,
	at          INTEGER, -- unix nanoseconds, NULL when unknown
	day         TEXT NOT NULL,
	root        TEXT NOT NULL,
	project     TEXT NOT NULL,
	cwd         TEXT NOT NULL DEFAULT '',
	grp         TEXT NOT NULL,
	reason      TEXT NOT NULL DEFAULT '',
	model      TEXT NOT NULL,
	step        TEXT NOT NULL DEFAULT '',
	subagent    TEXT NOT NULL DEFAULT '',
	input     INTEGER NOT NULL,
	output      INTEGER NOT NULL,
	cache_read  INTEGER NOT NULL,
	cache_write INTEGER NOT NULL,
	prompt      INTEGER NOT NULL,
	dollars     REAL NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS record_at ON record(at);
CREATE INDEX IF NOT EXISTS record_day ON record(day);
CREATE INDEX IF NOT EXISTS record_root ON record(root);
CREATE TABLE IF NOT EXISTS progress (
	path   TEXT PRIMARY KEY,
	size   INTEGER NOT NULL,
	mtime  INTEGER NOT NULL,
	off    INTEGER NOT NULL
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS coverage (
	harness TEXT NOT NULL,
	day     TEXT NOT NULL,
	state   TEXT NOT NULL,
	PRIMARY KEY (harness, day)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS step_report (
	session      TEXT NOT NULL,
	conversation TEXT NOT NULL,
	at           INTEGER NOT NULL, -- unix nanoseconds
	step         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS step_report_session ON step_report(session, at);
CREATE INDEX IF NOT EXISTS step_report_conversation ON step_report(conversation, at);
CREATE TABLE IF NOT EXISTS small_task_run (
	id            TEXT PRIMARY KEY,
	project       TEXT NOT NULL,
	chat_id       TEXT NOT NULL,
	harness       TEXT NOT NULL,
	delivery      TEXT NOT NULL,
	started_at    INTEGER NOT NULL, -- unix nanoseconds, as ended_at
	ended_at      INTEGER,
	outcome       TEXT,
	agent_seconds INTEGER,
	questions     INTEGER,
	measured      INTEGER NOT NULL DEFAULT 0,
	end_reported  INTEGER NOT NULL DEFAULT 0,
	replaced_by   TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS small_task_conversation (
	run_id       TEXT NOT NULL,
	conversation TEXT NOT NULL,
	PRIMARY KEY (run_id, conversation)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS small_task_stretch (
	run_id     TEXT NOT NULL,
	step       TEXT NOT NULL,
	started_at INTEGER NOT NULL, -- unix nanoseconds, as ended_at
	ended_at   INTEGER
);
CREATE INDEX IF NOT EXISTS small_task_stretch_run ON small_task_stretch(run_id, started_at);
`

// Settings reads the journal mode, synchronous mode and busy timeout back
// from a pooled connection.
func (s *Store) Settings() (Settings, error) {
	var out Settings
	conn, err := s.db.Conn(bg)
	if err != nil {
		return out, err
	}
	defer conn.Close()
	if err := conn.QueryRowContext(bg, "PRAGMA journal_mode").Scan(&out.JournalMode); err != nil {
		return out, err
	}
	var sync int
	if err := conn.QueryRowContext(bg, "PRAGMA synchronous").Scan(&sync); err != nil {
		return out, err
	}
	out.Synchronous = map[int]string{0: "OFF", 1: "NORMAL", 2: "FULL", 3: "EXTRA"}[sync]
	var ms int64
	if err := conn.QueryRowContext(bg, "PRAGMA busy_timeout").Scan(&ms); err != nil {
		return out, err
	}
	out.BusyTimeout = time.Duration(ms) * time.Millisecond
	return out, nil
}

func nullableAt(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UnixNano()
}

// Upsert writes r, replacing an earlier copy with the same ID.
//
// Claude: the replace keeps the earlier At and the copy with more output
// (a streamed response is re-logged with a growing output count), and the
// Day of the earlier copy. Codex replaces the counts. Root, Project and Group
// stay as first seen. See mergeSubagent for Subagent.
func (s *Store) Upsert(r Record) error {
	if r.ID == "" {
		return errors.New("spendstore: record without id")
	}
	tx, err := s.db.BeginTx(bg, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var (
		old    Record
		oldAt  sql.NullInt64
		exists = true
	)
	err = tx.QueryRow(`SELECT harness, at, day, root, project, cwd, grp, reason, model, step, subagent,
		input, output, cache_read, cache_write, prompt, dollars FROM record WHERE id = ?`, r.ID).
		Scan(&old.Harness, &oldAt, &old.Day, &old.Root, &old.Project, &old.Cwd, &old.Group, &old.Reason, &old.Model, &old.Step, &old.Subagent,
			&old.Input, &old.Output, &old.CacheRead, &old.CacheWrite, &old.Prompt, &old.Dollars)
	if errors.Is(err, sql.ErrNoRows) {
		exists = false
	} else if err != nil {
		return err
	}

	merged := r
	if exists {
		merged.Day, merged.Root, merged.Project, merged.Cwd, merged.Group, merged.Reason = old.Day, old.Root, old.Project, old.Cwd, old.Group, old.Reason
		merged.Step = old.Step
		if merged.Model == "" {
			merged.Model = old.Model
		}
		merged.Subagent = mergeSubagent(r.Harness, old.Subagent, r.Subagent)
		merged.At = mergeAt(oldAt, r.At)
		// The earliest copy of a streamed response sets its day.
		if r.Harness == HarnessClaude && oldAt.Valid && !r.At.IsZero() && r.At.UnixNano() < oldAt.Int64 && r.Day != "" {
			merged.Day = r.Day
		}
		if r.Harness == HarnessClaude && old.Output > r.Output {
			merged.Input, merged.Output, merged.CacheRead, merged.CacheWrite = old.Input, old.Output, old.CacheRead, old.CacheWrite
			merged.Prompt, merged.Dollars = old.Prompt, old.Dollars
		}
	}
	// A reread transcript sends back every response it holds; only a changed one
	// is worth a write and its commit.
	if exists && sameRecord(old, oldAt, merged) {
		return nil
	}
	_, err = tx.Exec(`INSERT OR REPLACE INTO record
		(id, harness, at, day, root, project, cwd, grp, reason, model, step, subagent, input, output, cache_read, cache_write, prompt, dollars)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		merged.ID, merged.Harness, nullableAt(merged.At), merged.Day, merged.Root, merged.Project, merged.Cwd, merged.Group, merged.Reason, merged.Model, merged.Step, merged.Subagent,
		merged.Input, merged.Output, merged.CacheRead, merged.CacheWrite, merged.Prompt, merged.Dollars)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// sameRecord reports whether merged would store what old (stored at oldAt)
// already holds.
func sameRecord(old Record, oldAt sql.NullInt64, merged Record) bool {
	if oldAt.Valid == merged.At.IsZero() || (oldAt.Valid && oldAt.Int64 != merged.At.UnixNano()) {
		return false
	}
	old.ID, old.At = merged.ID, merged.At
	return old == merged
}

// mergeSubagent never lets unknown replace a known mark. For Claude, no also
// beats yes: a copy in a main transcript wins in any read order, and one read
// may see only the subagent copy.
func mergeSubagent(harness, old, next string) string {
	if next == SubagentUnknown || (harness == HarnessClaude && old == SubagentNo) {
		return old
	}
	return next
}

// mergeAt keeps the earlier known time.
func mergeAt(old sql.NullInt64, next time.Time) time.Time {
	switch {
	case !old.Valid:
		return next
	case next.IsZero() || old.Int64 <= next.UnixNano():
		return time.Unix(0, old.Int64)
	default:
		return next
	}
}

// Get returns the record with id.
func (s *Store) Get(id string) (Record, bool, error) {
	var (
		r  Record
		at sql.NullInt64
	)
	err := s.db.QueryRow(`SELECT id, harness, at, day, root, project, cwd, grp, reason, model, step, subagent,
		input, output, cache_read, cache_write, prompt, dollars FROM record WHERE id = ?`, id).
		Scan(&r.ID, &r.Harness, &at, &r.Day, &r.Root, &r.Project, &r.Cwd, &r.Group, &r.Reason, &r.Model, &r.Step, &r.Subagent,
			&r.Input, &r.Output, &r.CacheRead, &r.CacheWrite, &r.Prompt, &r.Dollars)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	if at.Valid {
		r.At = time.Unix(0, at.Int64)
	}
	return r, true, nil
}

// NewestAt is the latest known time of a record of harness; ok is false when
// there is none.
func (s *Store) NewestAt(harness string) (t time.Time, ok bool, err error) {
	var at sql.NullInt64
	if err := s.db.QueryRow(`SELECT MAX(at) FROM record WHERE harness = ?`, harness).Scan(&at); err != nil {
		return time.Time{}, false, err
	}
	if !at.Valid {
		return time.Time{}, false, nil
	}
	return time.Unix(0, at.Int64), true, nil
}

// Count returns the number of stored records.
func (s *Store) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM record`).Scan(&n)
	return n, err
}

// SumWindow sums records of one harness with from <= At < to by Agent group,
// ordered by group. Records without At are never in a window.
func (s *Store) SumWindow(harness string, from, to time.Time) ([]GroupSum, error) {
	return s.sums(`WHERE harness = ? AND at >= ? AND at < ?`, harness, from.UnixNano(), to.UnixNano())
}

// SumDay sums every record of the local day, including those without At.
func (s *Store) SumDay(day string) ([]GroupSum, error) {
	return s.sums(`WHERE day = ?`, day)
}

func (s *Store) sums(where string, args ...any) ([]GroupSum, error) {
	rows, err := s.db.Query(`SELECT grp, COUNT(*), SUM(input), SUM(output), SUM(cache_read), SUM(cache_write), SUM(dollars)
		FROM record `+where+` GROUP BY grp ORDER BY grp`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GroupSum
	for rows.Next() {
		var g GroupSum
		if err := rows.Scan(&g.Group, &g.Records, &g.Input, &g.Output, &g.CacheRead, &g.CacheWrite, &g.Dollars); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// DaySum is the sum of one Agent group and project on one local day.
type DaySum struct {
	Day     string
	Project string
	Reason  string
	Step    string
	GroupSum
}

// SumDays sums the records of one harness for the local days from..to
// (inclusive) by day, project, group and reason, in one query.
func (s *Store) SumDays(harness, from, to string) ([]DaySum, error) {
	rows, err := s.db.Query(`SELECT day, project, grp, reason, step, COUNT(*), SUM(input), SUM(output), SUM(cache_read), SUM(cache_write), SUM(dollars)
		FROM record WHERE harness = ? AND day >= ? AND day <= ? GROUP BY day, project, grp, reason, step ORDER BY day, project, grp, reason, step`, harness, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DaySum
	for rows.Next() {
		var d DaySum
		if err := rows.Scan(&d.Day, &d.Project, &d.Group, &d.Reason, &d.Step, &d.Records, &d.Input, &d.Output, &d.CacheRead, &d.CacheWrite, &d.Dollars); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ModelDaySum is the dollars of one model and project on one local day.
type ModelDaySum struct {
	Day     string
	Project string
	Model   string // "" when unknown
	Dollars float64
}

// SumModelDays sums the dollars of one harness for the local days from..to
// (inclusive) by day, project and model.
func (s *Store) SumModelDays(harness, from, to string) ([]ModelDaySum, error) {
	rows, err := s.db.Query(`SELECT day, project, model, SUM(dollars)
		FROM record WHERE harness = ? AND day >= ? AND day <= ? GROUP BY day, project, model`, harness, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ModelDaySum
	for rows.Next() {
		var d ModelDaySum
		if err := rows.Scan(&d.Day, &d.Project, &d.Model, &d.Dollars); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Coverages returns the stored coverage state of harness for the local days
// from..to.
func (s *Store) Coverages(harness, from, to string) (map[string]string, error) {
	rows, err := s.db.Query(`SELECT day, state FROM coverage WHERE harness = ? AND day >= ? AND day <= ?`, harness, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var d, st string
		if err := rows.Scan(&d, &st); err != nil {
			return nil, err
		}
		out[d] = st
	}
	return out, rows.Err()
}

// UntimedDays lists the days that hold a record without At, so a caller can
// mark them partial.
func (s *Store) UntimedDays() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT day FROM record WHERE at IS NULL ORDER BY day`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RewriteGroup sets the group of every record of root and returns how many
// records changed. A second identical call returns 0. Only an Other group has
// a reason, so a record moved to another group loses it.
func (s *Store) RewriteGroup(root, group string) (int64, error) {
	query := `UPDATE record SET grp = ?, reason = '' WHERE root = ? AND grp <> ?`
	if group == tokenledger.GroupOther {
		query = `UPDATE record SET grp = ? WHERE root = ? AND grp <> ?`
	}
	res, err := s.db.Exec(query, group, root, group)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetStep sets the step of the record with id and reports whether it changed.
// An old record, an unknown id and a record that already holds step are left
// alone.
func (s *Store) SetStep(id, step string) (bool, error) {
	res, err := s.db.Exec(`UPDATE record SET step = ? WHERE id = ? AND step <> ? AND step <> ?`, step, id, step, StepOld)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RootRecord is the id, time and step of one stored record.
type RootRecord struct {
	ID       string
	At       time.Time
	Step     string
	Subagent string
	Dollars  float64
}

// RootRecords lists the timed records of root.
func (s *Store) RootRecords(root string) ([]RootRecord, error) {
	rows, err := s.db.Query(`SELECT id, at, step, subagent, dollars FROM record WHERE root = ? AND at IS NOT NULL`, root)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RootRecord
	for rows.Next() {
		var r RootRecord
		var ns int64
		if err := rows.Scan(&r.ID, &ns, &r.Step, &r.Subagent, &r.Dollars); err != nil {
			return nil, err
		}
		r.At = time.Unix(0, ns)
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetRootSteps sets, on each record of root, the step pick returns for it; ""
// leaves the record alone. Old rows are never touched. With onlyNone, a record
// that already has a step is left alone too; a Design restep passes false so
// Claim check and Spec grilling replace the step the report gave.
func (s *Store) SetRootSteps(root string, onlyNone bool, pick func(RootRecord) string) error {
	recs, err := s.RootRecords(root)
	if err != nil {
		return err
	}
	for _, r := range recs {
		if onlyNone && r.Step != StepNone {
			continue
		}
		if step := pick(r); step != "" {
			if _, err := s.SetStep(r.ID, step); err != nil {
				return err
			}
		}
	}
	return nil
}

// RewriteProject sets the project of every Codex record of root and returns how
// many records changed. A second identical call returns 0.
func (s *Store) RewriteProject(root, project string) (int64, error) {
	res, err := s.db.Exec(`UPDATE record SET project = ? WHERE harness = ? AND root = ? AND project <> ?`,
		project, HarnessCodex, root, project)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// OldCodexRoots maps each root of the Codex records that have no cwd yet to the
// project they hold, which before the cwd column was the working folder.
func (s *Store) OldCodexRoots() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT root, project FROM record WHERE harness = ? AND cwd = '' GROUP BY root`, HarnessCodex)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var root, project string
		if err := rows.Scan(&root, &project); err != nil {
			return nil, err
		}
		out[root] = project
	}
	return out, rows.Err()
}

// SetCodexCwd gives every Codex record of root that has no cwd the cwd and the
// project. Records that already have a cwd are left alone.
func (s *Store) SetCodexCwd(root, cwd, project string) error {
	_, err := s.db.Exec(`UPDATE record SET cwd = ?, project = ? WHERE harness = ? AND root = ? AND cwd = ''`,
		cwd, project, HarnessCodex, root)
	return err
}

// FillClaudeRoots gives Claude records with an empty root the session roots
// maps their id to, in chunks of about chunk rows. Each chunk selects with
// root = ” after the last id seen, so a rerun resumes and a record with no
// entry in roots is skipped, not retried. Every other column stays as stored.
func (s *Store) FillClaudeRoots(roots map[string]string, chunk int) error {
	return s.fillClaude("root", roots, chunk)
}

// FillClaudeModels is FillClaudeRoots for the model of records with none.
func (s *Store) FillClaudeModels(models map[string]string, chunk int) error {
	return s.fillClaude("model", models, chunk)
}

// fillClaude fills column, a fixed column name, where it is empty.
func (s *Store) fillClaude(column string, values map[string]string, chunk int) error {
	last := ""
	for {
		rows, err := s.db.Query(`SELECT id FROM record WHERE harness = ? AND `+column+` = '' AND id > ? ORDER BY id LIMIT ?`,
			HarnessClaude, last, chunk)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		for _, id := range ids {
			if v := values[id]; v != "" {
				if _, err := tx.Exec(`UPDATE record SET `+column+` = ? WHERE id = ? AND harness = ? AND `+column+` = ''`, v, id, HarnessClaude); err != nil {
					tx.Rollback()
					return err
				}
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		last = ids[len(ids)-1]
	}
}

// RenameGroup gives every record of group the name to.
func (s *Store) RenameGroup(from, to string) error {
	_, err := s.db.Exec(`UPDATE record SET grp = ? WHERE grp = ?`, to, from)
	return err
}

// RootGroup returns the group and project the store holds for root, so a
// later record of the same session keeps what the first one was given.
func (s *Store) RootGroup(root string) (group, project string, ok bool, err error) {
	err = s.db.QueryRow(`SELECT grp, project FROM record WHERE root = ? LIMIT 1`, root).Scan(&group, &project)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	return group, project, err == nil, err
}

// SetProgress stores the checkpoint of one file.
func (s *Store) SetProgress(path string, p FileProgress) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO progress (path, size, mtime, off) VALUES (?,?,?,?)`,
		path, p.Size, p.ModTime.UnixNano(), p.Offset)
	return err
}

// Progresses returns the checkpoint of every file, in one query.
func (s *Store) Progresses() (map[string]FileProgress, error) {
	rows, err := s.db.Query(`SELECT path, size, mtime, off FROM progress`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]FileProgress{}
	for rows.Next() {
		var (
			path  string
			p     FileProgress
			mtime int64
		)
		if err := rows.Scan(&path, &p.Size, &mtime, &p.Offset); err != nil {
			return nil, err
		}
		p.ModTime = time.Unix(0, mtime)
		out[path] = p
	}
	return out, rows.Err()
}

// Progress returns the checkpoint of one file.
func (s *Store) Progress(path string) (FileProgress, bool, error) {
	var (
		p     FileProgress
		mtime int64
	)
	err := s.db.QueryRow(`SELECT size, mtime, off FROM progress WHERE path = ?`, path).Scan(&p.Size, &mtime, &p.Offset)
	if errors.Is(err, sql.ErrNoRows) {
		return FileProgress{}, false, nil
	}
	if err != nil {
		return FileProgress{}, false, err
	}
	p.ModTime = time.Unix(0, mtime)
	return p, true, nil
}

// SetCoverage stores the coverage state of harness for one local day.
func (s *Store) SetCoverage(harness, day, state string) error {
	switch state {
	case CoverageObserved, CoveragePartial, CoverageUnavailable:
	default:
		return fmt.Errorf("spendstore: unknown coverage %q", state)
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO coverage (harness, day, state) VALUES (?,?,?)`, harness, day, state)
	return err
}

// CoverageFirstDay is the earliest day with a stored coverage of harness, ""
// when none.
func (s *Store) CoverageFirstDay(harness string) (string, error) {
	var day *string
	if err := s.db.QueryRow(`SELECT MIN(day) FROM coverage WHERE harness = ?`, harness).Scan(&day); err != nil {
		return "", err
	}
	if day == nil {
		return "", nil
	}
	return *day, nil
}

// FirstSpendDay is the earliest local day with a record or a stored coverage
// of harness, "" when there is none.
func (s *Store) FirstSpendDay(harness string) (string, error) {
	var day *string
	err := s.db.QueryRow(`SELECT MIN(d) FROM (SELECT MIN(day) AS d FROM record WHERE harness = ? UNION ALL SELECT MIN(day) FROM coverage WHERE harness = ?)`, harness, harness).Scan(&day)
	if err != nil || day == nil {
		return "", err
	}
	return *day, nil
}

// ClaudeCoverage is the Claude coverage rule: the stored state, else observed
// when the day holds records. A day absent from the result is unavailable.
func ClaudeCoverage(stored map[string]string, sums []DaySum) map[string]string {
	out := map[string]string{}
	for _, s := range sums {
		out[s.Day] = CoverageObserved
	}
	maps.Copy(out, stored)
	return out
}

// RootReason returns the Other reason the store holds for root.
func (s *Store) RootReason(root string) (string, error) {
	var reason string
	err := s.db.QueryRow(`SELECT reason FROM record WHERE root = ? LIMIT 1`, root).Scan(&reason)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return reason, err
}

// Coverage returns the coverage state of harness for one local day.
func (s *Store) Coverage(harness, day string) (string, bool, error) {
	var state string
	err := s.db.QueryRow(`SELECT state FROM coverage WHERE harness = ? AND day = ?`, harness, day).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return state, err == nil, err
}
