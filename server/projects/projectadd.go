package projects

import (
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/server/projects/builtin"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// ScratchProject is the built-in repo-less project; no registration may take
// its name.
const ScratchProject = builtin.Scratch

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
		return refuseAdd(ops.AddRefusedBadVCS, "--vcs only accepts \""+config.VCSNone+"\"")
	}
	home, _ := p.EnvHome()
	path := ExpandHome(req.Path, home)
	if !filepath.IsAbs(path) {
		return refuseAdd(ops.AddRefusedRelativePath, req.Path+" is not an absolute path")
	}
	repo := CanonicalDir(path)
	defaultName := filepath.Base(repo)
	if req.VCS == "" {
		info, err := git.FindRepo(path)
		if err != nil {
			return refuseAdd(ops.ProjectRefusedNotRepo, path+" is not a git repo")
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
		return refuseAdd(ops.ProjectRefusedReservedName, "\""+ScratchProject+"\" is reserved")
	}
	if !projectNameRe.MatchString(name) {
		return refuseAdd(ops.ProjectRefusedBadName, "project name "+name+" must be a slug of letters, digits, '.', '_' or '-'")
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
			pf, err := config.ReadProjectFile(dir)
			res, _ := refuseAdd(ops.ProjectRefusedNameTaken, "a project named "+name+" already exists")
			res.Name = name
			res.TakenTicketOnly = err == nil && pf.VCS != nil && *pf.VCS == config.VCSNone
			return res, nil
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
	changed(p)
	if err := migrations.WriteFullApplied(projectDir); err != nil {
		return ops.AddProjectResult{}, err
	}
	return ops.AddProjectResult{Name: name, Repo: repo}, nil
}

// ExpandHome expands a leading "~" or "~/" to home; "~user", absolute and
// relative paths, and an empty home come back unchanged.
func ExpandHome(path, home string) string {
	if home == "" {
		return path
	}
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return path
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
