package cleanup

import (
	"net/http"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

const scanTTL = time.Hour

// scanState is one project's stored git scan. Cleanup.mu guards it.
type scanState struct {
	done    bool // res and err answer a read
	res     cleanupscan.Result
	err     error
	at      time.Time
	running chan struct{} // closed when the running scan ends; nil when none runs
	stale   bool          // dropped while running, so scan again
	measure bool          // measure the worktree sizes when the scan ends
}

// repoPath is the repo named in the project file of dir, or "" for none. A
// project with no repo never gets a scanState.
func repoPath(dir string) (string, error) {
	pf, err := config.ReadProjectFile(dir)
	if err != nil || !pf.HasRepo() {
		return "", err
	}
	return *pf.Repo, nil
}

func (c *Cleanup) gitScan(path string) (cleanupscan.Result, error) {
	repo, err := git.FindRepo(path)
	if err != nil {
		return cleanupscan.Result{}, err
	}
	return cleanupscan.ScanIn(c.d.TicketStore, repo.Root)
}

// state returns project's entry. c.mu is held.
func (c *Cleanup) state(project string) *scanState {
	s := c.scans[project]
	if s == nil {
		s = &scanState{}
		c.scans[project] = s
	}
	return s
}

// fresh reports whether s still answers a read. A failure is kept as long as a
// result, so a broken repo is not scanned on every read. c.mu is held.
func (c *Cleanup) fresh(s *scanState) bool {
	return s.done && c.d.Now().Sub(s.at) < scanTTL
}

// start runs a scan of project unless one runs already, and returns the channel
// that closes when it ends. c.mu is held.
func (c *Cleanup) start(project, repo string, s *scanState) <-chan struct{} {
	if s.running == nil {
		s.running = make(chan struct{})
		go c.runScan(project, repo, s)
	}
	return s.running
}

func (c *Cleanup) runScan(project, repo string, s *scanState) {
	for {
		waitInFixture(project)
		var res cleanupscan.Result
		var err error
		// Only a held project with no repo gets a scan without one.
		if repo != "" {
			res, err = c.d.Scan(repo)
		}
		c.mu.Lock()
		if s.stale {
			s.stale = false
			c.mu.Unlock()
			continue
		}
		s.done, s.res, s.err, s.at = true, res, err, c.d.Now()
		measure := s.measure
		s.measure = false
		if c.job != nil && c.job.reopened {
			c.job = nil
		}
		close(s.running)
		s.running = nil
		c.mu.Unlock()
		if c.d.Events != nil {
			c.d.Events.Publish(ops.EventCleanupListChanged, project)
		}
		if measure {
			c.measureAll(project, res.Worktrees)
		}
		return
	}
}

// measureAll starts a size read of every worktree whose size is not cached.
func (c *Cleanup) measureAll(project string, worktrees []cleanupscan.WorktreeScan) {
	var missing []string
	for _, wt := range worktrees {
		_, missing = c.sizeOf(wt.Path, missing)
	}
	for _, p := range missing {
		go c.measure(project, p)
	}
}

// peek returns a copy of project's entry without waiting, and starts a scan
// when it is not fresh.
func (c *Cleanup) peek(project, repo string) scanState {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.state(project)
	if !c.fresh(s) {
		c.start(project, repo, s)
	}
	return *s
}

// await returns project's fresh scan, waiting for one when there is none.
func (c *Cleanup) await(project, repo string) (cleanupscan.Result, error) {
	for {
		c.mu.Lock()
		s := c.state(project)
		if c.fresh(s) {
			defer c.mu.Unlock()
			return s.res, s.err
		}
		running := c.start(project, repo, s)
		c.mu.Unlock()
		<-running
	}
}

// scanAll starts a scan of every project that has a repo.
func (c *Cleanup) scanAll() ([]string, error) {
	dirs, err := tickets.ProjectDirs(c.d.TicketStore)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, dir := range dirs {
		// An unreadable project file is the list's to report.
		repo, err := repoPath(dir)
		if err != nil || repo == "" {
			continue
		}
		name := tickets.ProjectName(dir)
		c.mu.Lock()
		s := c.state(name)
		s.measure = true
		c.start(name, repo, s)
		c.mu.Unlock()
		names = append(names, name)
	}
	return names, nil
}

// onDisk is the worktree records and local branches of the repo at path.
func onDisk(path string) (worktrees map[string]bool, branches map[string]string, err error) {
	repo, err := git.FindRepo(path)
	if err != nil {
		return nil, nil, err
	}
	list, err := git.ListWorktrees(*repo)
	if err != nil {
		return nil, nil, err
	}
	worktrees = map[string]bool{}
	for _, wt := range list {
		worktrees[wt.Path] = true
	}
	branches, err = history.BranchTips(repo.Root)
	return worktrees, branches, err
}

// stillThere is scans without what has no worktree record or branch any more. A
// branch that lost only its worktree stays, as a branch with none.
func stillThere(scans []cleanupscan.WorktreeScan, worktrees map[string]bool, branches map[string]string) []cleanupscan.WorktreeScan {
	// A new slice: readers hold the old one without the lock.
	kept := []cleanupscan.WorktreeScan{}
	for _, s := range scans {
		removed := s.Path != "" && !worktrees[s.Path]
		if s.Branch == "" {
			if !removed {
				kept = append(kept, s)
			}
			continue
		}
		if _, ok := branches[s.Branch]; !ok {
			continue
		}
		if removed {
			s.Path, s.Folder, s.Problem, s.ProblemDetail, s.FilesToken = "", "", "", "", ""
			s.Dirty, s.DirtyFiles, s.Locked, s.Main = false, 0, false, false
		}
		kept = append(kept, s)
	}
	return kept
}

// drop makes project's stored scan out of date and starts a new one. Until that
// ends, the list shows the stored rows without what is gone from the repo.
func (c *Cleanup) drop(project string) {
	dir, err := tickets.ProjectDirByName(c.d.TicketStore, project)
	if err != nil {
		return
	}
	repo, err := repoPath(dir)
	if err != nil || repo == "" {
		return
	}
	name := tickets.ProjectName(dir)
	worktrees, branches, err := onDisk(repo)
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.state(name)
	s.at = time.Time{}
	if err != nil {
		// Not known what is gone, so show no row.
		s.done = false
	} else {
		s.res.Worktrees = stillThere(s.res.Worktrees, worktrees, branches)
	}
	// A running scan may have read the repo before the change.
	s.stale = s.running != nil
	c.start(name, repo, s)
}

func (c *Cleanup) scanWrite(w http.ResponseWriter, _ *http.Request) {
	c.pageOpened()
	projects, err := c.scanAll()
	if err != nil {
		writeErr(w, err)
		return
	}
	wire.WriteJSON(w, ops.CleanupScanStarted{Projects: projects})
}
