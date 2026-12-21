package projects

import (
	"errors"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/config"
	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server/projects/builtin"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/checkstatus"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// Checks reads and saves a project's check configuration.
type Checks struct {
	cfg      func() Env
	projects *Registry
	guards   *runs.Guards
}

// checksStatus answers for one project, or for every registered project when
// project is empty.
func (c *Checks) Status(project string) (checkstatus.ChecksStatus, error) {
	st := checkstatus.ChecksStatus{Projects: []checkstatus.ProjectChecks{}}
	var dirs []string
	if project != "" {
		dir, err := tickets.ProjectDirByName(c.cfg().TicketStore, project)
		if err != nil {
			return st, err
		}
		dirs = []string{dir}
	} else {
		var err error
		if dirs, err = tickets.ProjectDirs(c.cfg().TicketStore); err != nil {
			return st, err
		}
	}
	daily := c.dailyCheckProjects()
	for _, dir := range dirs {
		st.Projects = append(st.Projects, c.Project(dir, daily))
	}
	return st, nil
}

// Project answers for the project in dir; daily is the set of projects with a
// Daily full check Schedule.
func (c *Checks) Project(dir string, daily map[string]bool) checkstatus.ProjectChecks {
	name := tickets.ProjectName(dir)
	pf, err := config.ReadProjectFile(dir)
	pc := checkstatus.ProjectChecks{Project: name, SaveTargets: []string{wire.SaveTargetRepo, wire.SaveTargetProjectJSON}, Kinds: []checkstatus.KindCheck{}}
	if err != nil {
		pc.Error = err.Error()
	}
	vcsNone := pf.VCS != nil && *pf.VCS == config.VCSNone
	if vcsNone {
		pc.SaveTargets = []string{wire.SaveTargetProjectJSON}
	}
	root := ticketgit.TrunkCheckout(c.cfg().TicketStore, name)
	if repo := ticketgit.ProjectRepoRoot(c.cfg().TicketStore, name); repo != "" {
		pc.Trunk, _ = ticketgit.Trunk(dir, repo)
	}

	cfg, repoPath, hasConfig, cfgErr := loadChecks(root, pf)
	if cfgErr != nil {
		pc.Error = cfgErr.Error()
	}
	// The built-in scratch project, and the gx-made repo-less outbox, have no
	// code to check.
	pc.Missing = !hasConfig && !builtin.Is(name, vcsNone) && pc.Error == ""

	var found map[string][]check.Candidate
	if root != "" {
		found = check.Detect(root)
	}
	for _, kind := range check.Kinds {
		kc := checkstatus.KindCheck{Kind: kind, State: checkstatus.KindStateDefault, Default: check.DefaultLineAt(kind, repoPath), Candidates: []check.Candidate{}}
		if c, ok := cfg[kind]; ok {
			kc.State = checkstatus.KindStateConfigured
			if c.Off {
				kc.State = checkstatus.KindStateOff
			}
		}
		if cands := found[kind]; len(cands) > 0 {
			kc.Recommended = &cands[0]
			kc.Candidates = cands[1:]
		}
		pc.Kinds = append(pc.Kinds, kc)
	}
	pc.AffectedVerify = "full"
	if v, err := check.EffectiveAffectedVerify(root, pf); err == nil && v != "" {
		pc.AffectedVerify = v
	}
	pc.HasDailyCheck = daily[name]
	return pc
}

// dailyCheckProjects lists the Schedules once and returns the projects with a
// Daily full check Schedule. A list error gives an empty set.
func (c *Checks) dailyCheckProjects() map[string]bool {
	set := map[string]bool{}
	items, err := schedrec.NewStore(c.cfg().TicketStore).List()
	if err != nil {
		return set
	}
	for _, it := range items {
		if it.Action.Normalized() == schedrec.ActionDailyFullCheck {
			set[it.Project] = true
		}
	}
	return set
}

// loadChecks reads the repo checks in root, else the project.json checks key.
// hasConfig is true when either exists, even when it is invalid or empty.
// repoPath is the repo file in force, if one is.
func loadChecks(root string, pf config.ProjectFile) (cfg check.Config, repoPath string, hasConfig bool, err error) {
	var repoData []byte
	if root != "" {
		repoPath, repoData, err = check.RepoChecks(root)
		if err != nil {
			return nil, "", true, err
		}
	}
	switch {
	case repoPath != "":
		// ParseConfig, not LoadConfig: the settings page shows a key this gx
		// does not know as an error, where a run only warns.
		cfg, err = check.ParseConfig(repoData)
		if err != nil {
			err = errors.New(repoPath + ": " + err.Error())
		}
	case len(pf.Checks) > 0:
		cfg, err = check.ParseConfig(pf.Checks)
		if err != nil {
			err = errors.New("project.json checks: " + err.Error())
		}
	default:
		return nil, "", false, nil
	}
	return cfg, repoPath, true, err
}
