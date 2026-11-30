// Package hostedfiles serves the hosted-file routes: resolve, link, roots, and
// the raw and token file reads.
package hostedfiles

import (
	"encoding/json"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/files"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/settingsapi"
	"github.com/elentok/gx/server/web"
	"github.com/elentok/gx/server/webauth"
	"github.com/elentok/gx/server/webtls"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// Deps is what the hosted-file handlers read from the server.
type Deps struct {
	StateDir         string
	SessionsDir      string
	ConversationsDir string
	ConfigPath       string
	TicketStore      string
	Env              []string
	// UID owns the hosted temp files; nil means this process's user.
	UID            *uint32
	Settings       *settings.Holder
	SettingsWriter *settingsapi.Writer
	Web            *web.Web
	Sessions       *sessions.Manager
}

type hostedFiles struct{ d Deps }

// Routes lists the hosted-file routes. deps is read on each request, so the
// routes can be listed before the server exists.
func Routes(deps func() Deps) []wire.Route {
	on := func(handle func(hostedFiles, http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { handle(hostedFiles{deps()}, w, r) }
	}
	return []wire.Route{
		{Pattern: "POST /v1/hosted-files/resolve", Handler: on(hostedFiles.resolve), Web: wire.WebWrite},
		{Pattern: "POST /v1/hosted-files/url", Handler: on(hostedFiles.url)},
		{Pattern: "GET /v1/hosted-files/roots", Handler: on(hostedFiles.listRoots), Web: wire.WebRead},
		{Pattern: "POST /v1/hosted-files/roots/add", Handler: on(hostedFiles.addRoot), Web: wire.WebWrite},
		{Pattern: "POST /v1/hosted-files/roots/remove", Handler: on(hostedFiles.removeRoot), Web: wire.WebWrite},
		{Pattern: "GET " + webauth.FileTokenPrefix, Web: wire.WebReadPrefix, WebHandler: on(hostedFiles.token)},
		{Pattern: "GET /v1/files/", Web: wire.WebReadPrefix, WebHandler: on(hostedFiles.raw)},
	}
}

// checker snapshots the roots once, so a request with 200 candidates lists the
// worktrees once instead of per candidate.
func (h hostedFiles) checker() *files.Checker {
	cfg := h.d
	builtin := h.projectRoots()
	denied := []string{cfg.StateDir, cfg.SessionsDir, cfg.ConversationsDir}
	if cfg.ConfigPath != "" {
		denied = append(denied, filepath.Dir(cfg.ConfigPath))
	}
	uid := uint32(os.Getuid())
	if cfg.UID != nil {
		uid = *cfg.UID
	}
	c := &files.Checker{
		BuiltinRoots: func() []string { return builtin },
		ExtraRoots:   h.extraRoots,
		TempRoots:    files.DefaultTempRoots,
		DeniedDirs:   func() []string { return denied },
		TicketsStore: func() string { return cfg.TicketStore },
		UID:          uid,
	}
	if data, err := config.DirsFrom(cfg.Env).DataDir(); err == nil {
		c.DataDir = func() string { return data }
	}
	return c
}

// projectRoots lists the worktrees of every project repo and the tickets store.
func (h hostedFiles) projectRoots() []string {
	return append(h.worktreePaths(), h.d.TicketStore)
}

// worktreePaths lists every checked-out worktree of every project repo. A bare
// repo's own folder is left out: only its worktrees are hostable.
func (h hostedFiles) worktreePaths() []string {
	store := h.d.TicketStore
	dirs, err := tickets.ProjectDirs(store)
	if err != nil {
		return nil
	}
	var out []string
	for _, dir := range dirs {
		pf, err := config.ReadProjectFile(dir)
		if err != nil || pf.Repo == nil {
			continue
		}
		repo, err := git.FindRepo(*pf.Repo)
		if err != nil {
			continue
		}
		wts, _ := git.ListWorktrees(*repo)
		for _, wt := range wts {
			out = append(out, wt.Path)
		}
	}
	return out
}

func (h hostedFiles) resolve(w http.ResponseWriter, r *http.Request) {
	var req ops.HostedResolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	var res ops.HostedResolveResult
	if len(req.Candidates) > ops.MaxHostedCandidates {
		res = res.Refuse(ops.ResolveReasonTooManyCandidates, "too many paths: at most 200 per call")
		wire.WriteJSON(w, res)
		return
	}
	n := 0
	for _, b := range []string{req.Session, req.Project, req.Dir} {
		if b != "" {
			n++
		}
	}
	if n > 1 {
		res = res.Refuse(ops.ResolveReasonBadBase, "give at most one of a session, a project and a folder as the base")
		wire.WriteJSON(w, res)
		return
	}
	check := h.checker()
	base := h.base(check, req)
	home, _ := config.DirsFrom(h.d.Env).Home()
	res.Files = make([]ops.HostedResolved, 0, len(req.Candidates))
	for _, cand := range req.Candidates {
		out := ops.HostedResolved{Candidate: cand, Verdict: ops.HostedMissing}
		abs, ok := h.d.Web.ViewerLinkPath(cand)
		if !ok {
			abs, ok = joinCandidate(cand, base, home)
		}
		if ok {
			if hosted, ok := check.Check(abs); ok {
				out.Verdict = ops.HostedFound
				out.Path = hosted.Path
				out.Size = hosted.Size
				out.Kind = files.KindOf(hosted.Path)
				out.Modified = hosted.ModTime
			}
		}
		res.Files = append(res.Files, out)
	}
	wire.WriteJSON(w, res)
}

// url answers `gx files url`. Socket-only: the web UI builds its own links.
func (h hostedFiles) url(w http.ResponseWriter, r *http.Request) {
	var req ops.HostedURLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	var res ops.HostedURLResult
	base := h.d.Web.URL()
	if base == "" {
		off := web.OffInfo()
		wire.WriteJSON(w, res.Refuse(off.Reason, off.Message))
		return
	}
	if req.Host != "" {
		if !webtls.HostAllowed(req.Host, h.d.Settings.Load().WebAllowedHosts) {
			wire.WriteJSON(w, res.Refuse(ops.ReasonHostNotAllowed, "that host is not allowed: use an IP, localhost or a name in server.web.allowed-hosts"))
			return
		}
		u, err := neturl.Parse(base)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		base = "https://" + net.JoinHostPort(webtls.NormalizeHost(req.Host), u.Port())
	}
	hosted, ok := h.checker().Check(req.Path)
	if !ok || !files.HasRawLink(hosted.Path) {
		wire.WriteJSON(w, res.Refuse(ops.ReasonPathNotAllowed, "gx will not host that path"))
		return
	}
	if req.Raw {
		res.URL = files.RawURL(base, hosted.Path)
	} else {
		res.URL = files.ViewerURL(base, hosted.Path)
	}
	wire.WriteJSON(w, res)
}

// base is the folder relative candidates join onto, or "" when the request has
// none or its base cannot be resolved. An unresolvable base is not a refusal, so
// the verb cannot be used to probe which ids, projects and folders exist.
func (h hostedFiles) base(check *files.Checker, req ops.HostedResolveRequest) string {
	switch {
	case req.Session != "":
		_, meta, res, err := h.d.Sessions.SessionDir(req.Session)
		if err != nil || res.Refused {
			return ""
		}
		return meta.Dir
	case req.Project != "":
		return ticketgit.TrunkCheckout(h.d.TicketStore, req.Project)
	case req.Dir != "":
		if !filepath.IsAbs(req.Dir) || !check.InRoots(req.Dir) {
			return ""
		}
		return req.Dir
	}
	return ""
}

// joinCandidate turns one candidate into an absolute, cleaned path. A relative
// candidate with no base, and an empty one, cannot be joined.
func joinCandidate(cand, base, home string) (string, bool) {
	switch {
	case cand == "":
		return "", false
	case filepath.IsAbs(cand):
		return filepath.Clean(cand), true
	case cand == "~" || strings.HasPrefix(cand, "~/"):
		if home == "" {
			return "", false
		}
		return filepath.Join(home, cand[1:]), true
	case base == "":
		return "", false
	}
	return filepath.Join(base, cand), true
}
