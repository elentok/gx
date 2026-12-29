package cleanup

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

const adviceFile = "cleanup-advice.json"

// adviceStore is the advice on disk, by row id. A row id names its project.
type adviceStore struct {
	mu sync.Mutex // held while the file is rewritten
}

// storedAdvice is one row's advice with the row token it was given for.
type storedAdvice struct {
	Token string `json:"token"`
	ops.CleanupAdvice
}

// advise records advice on an Unclear row. It reads the row's state from disk,
// not from the stored scan, so advice on work that has moved on is refused.
func advise(c *Cleanup, req ops.CleanupAdviseRequest) (ops.CleanupWriteResult, error) {
	var none ops.CleanupWriteResult
	reason := strings.TrimSpace(req.Reason)
	if req.Verdict != ops.CleanupVerdictSafe && req.Verdict != ops.CleanupAdviceKeep {
		return refuse(ops.ReasonCleanupBadAdvice, "the verdict is safe or keep"), nil
	}
	if reason == "" {
		return refuse(ops.ReasonCleanupBadAdvice, "the reason is empty"), nil
	}
	rows, err := rowsOnDisk(c, req.Project)
	if err != nil {
		return none, err
	}
	i := slices.IndexFunc(rows, func(r ops.CleanupRow) bool { return r.ID == req.Item })
	switch {
	case i >= 0 && rows[i].Verdict != ops.CleanupVerdictUnclear:
		return refuse(ops.ReasonCleanupNotUnclear, "the row is not Unclear"), nil
	case i < 0 || rows[i].Token != req.Token:
		// The caller's report may be behind the disk: scan again, so the next
		// report has a token that works.
		c.drop(req.Project)
		if i < 0 {
			return refuse(ops.ReasonCleanupUnknown, "no such row: "+req.Item), nil
		}
		return refuse(ops.ReasonCleanupChanged, "the row changed; read the report again"), nil
	}
	advice := storedAdvice{Token: req.Token, CleanupAdvice: ops.CleanupAdvice{Verdict: req.Verdict, Reason: reason}}
	if err := c.advice.store(c.d.StateDir, req.Item, advice); err != nil {
		return none, err
	}
	if c.d.Events != nil {
		c.d.Events.Publish(ops.EventCleanupAdviceChanged, req.Project)
	}
	return none, nil
}

func rowsOnDisk(c *Cleanup, project string) ([]ops.CleanupRow, error) {
	dir, err := tickets.ProjectDirByName(c.d.TicketStore, project)
	if err != nil {
		return nil, err
	}
	repo, err := repoPath(dir)
	if err != nil {
		return nil, err
	}
	var res cleanupscan.Result
	if repo != "" {
		if res, err = c.d.Scan(repo); err != nil {
			return nil, err
		}
	}
	sessions, err := c.sessions()
	if err != nil {
		return nil, err
	}
	return c.rows(project, res, sessions)
}

func readAdvice(stateDir string) (map[string]storedAdvice, error) {
	all := map[string]storedAdvice{}
	data, err := os.ReadFile(filepath.Join(stateDir, adviceFile))
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	return all, json.Unmarshal(data, &all)
}

func (s *adviceStore) store(stateDir, id string, advice storedAdvice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := readAdvice(stateDir)
	if err != nil {
		return err
	}
	all[id] = advice
	data, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(filepath.Join(stateDir, adviceFile), data)
}

// stampAdvice puts on each row the advice given for its current token.
func stampAdvice(stateDir string, rows []ops.CleanupRow) error {
	all, err := readAdvice(stateDir)
	if err != nil {
		return err
	}
	for i := range rows {
		if a, ok := all[rows[i].ID]; ok && a.Token == rows[i].Token {
			rows[i].Advice = &a.CleanupAdvice
		}
	}
	return nil
}
