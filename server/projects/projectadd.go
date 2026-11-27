package projects

import (
	"path/filepath"
	"regexp"
	"sync"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// ScratchProject is the built-in repo-less project; no registration may take
// its name.
const ScratchProject = "scratch"

// projectNameRe is what an address's first segment can hold (no ':', '/' or
// whitespace), minus a leading dot or dash.
var projectNameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// projectAddMu serializes adds, so two racing adds cannot claim one name.
var projectAddMu sync.Mutex

func refuseAdd(reason, msg string) (ops.AddProjectResult, error) {
	return ops.AddProjectResult{Refused: true, Reason: reason, Message: msg}, nil
}

func (p *Registry) Add(req ops.AddProjectRequest) (ops.AddProjectResult, error) {
	if req.VCS != "" && req.VCS != config.VCSNone {
		return refuseAdd(ops.ReasonBadVCS, "--vcs only accepts \""+config.VCSNone+"\"")
	}
	repo := CanonicalDir(req.Path)
	defaultName := filepath.Base(repo)
	if req.VCS == "" {
		info, err := git.FindRepo(req.Path)
		if err != nil {
			return refuseAdd(ops.ReasonNotRepo, req.Path+" is not a git repo (use --vcs none for a project without one)")
		}
		repo = CanonicalDir(info.Root)
		dir := repo
		if filepath.Base(dir) == ".bare" {
			dir = filepath.Dir(dir)
		}
		defaultName = filepath.Base(dir)
	}
	name := req.Name
	if name == "" {
		name = defaultName
	}
	if name == ScratchProject {
		return refuseAdd(ops.ReasonReservedName, "\""+ScratchProject+"\" is reserved")
	}
	if !projectNameRe.MatchString(name) {
		return refuseAdd(ops.ReasonBadName, "project name "+name+" must be a slug of letters, digits, '.', '_' or '-'")
	}

	projectAddMu.Lock()
	defer projectAddMu.Unlock()
	dirs, err := tickets.ProjectDirs(p.cfg().TicketStore)
	if err != nil {
		return ops.AddProjectResult{}, err
	}
	for _, dir := range dirs {
		pf, err := config.ReadProjectFile(dir)
		if err == nil && pf.Repo != nil && CanonicalDir(*pf.Repo) == repo {
			return ops.AddProjectResult{Name: tickets.ProjectName(dir), Repo: repo, Existing: true}, nil
		}
	}
	for _, dir := range dirs {
		if tickets.ProjectName(dir) == name {
			msg := "a project named " + name + " already exists"
			if pf, err := config.ReadProjectFile(dir); err == nil && pf.VCS != nil && *pf.VCS == config.VCSNone {
				msg += "; to turn that ticket-only project into this clone, run gx project set-path " + name + " <clone>"
			}
			return refuseAdd(ops.ReasonNameTaken, msg)
		}
	}
	pf := config.ProjectFile{Name: &name, Repo: &repo}
	if req.VCS != "" {
		pf.VCS = &req.VCS
	}
	projectDir := filepath.Join(p.cfg().TicketStore, name)
	if err := ticketmigrate.WriteProjectFile(projectDir, pf); err != nil {
		return ops.AddProjectResult{}, err
	}
	p.idx.ProjectCache().Invalidate()
	if err := migrations.WriteFullApplied(projectDir); err != nil {
		return ops.AddProjectResult{}, err
	}
	return ops.AddProjectResult{Name: name, Repo: repo}, nil
}

// CanonicalDir resolves symlinks so one directory has one identity; a path
// that cannot be resolved is compared as given.
func CanonicalDir(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return filepath.Clean(p)
}
