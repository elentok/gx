package server

import (
	"crypto/x509"
	"log/slog"
	"net/http"
	"slices"

	"github.com/elentok/gx/server/archive"
	"github.com/elentok/gx/server/budget"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/cleanup"
	"github.com/elentok/gx/server/designs"
	"github.com/elentok/gx/server/devbuild"
	"github.com/elentok/gx/server/diff"
	"github.com/elentok/gx/server/disk"
	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/epics/ticketdetail"
	"github.com/elentok/gx/server/findtext"
	"github.com/elentok/gx/server/followuplist"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/health"
	"github.com/elentok/gx/server/hostedfiles"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/merge/rebase"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/oneofflist"
	"github.com/elentok/gx/server/presentationlist"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	srvrecovery "github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/rest"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/scratchpad"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/chat/livereads"
	"github.com/elentok/gx/server/sessions/checkscan"
	"github.com/elentok/gx/server/sessions/fixagent"
	"github.com/elentok/gx/server/sessions/linkstar"
	"github.com/elentok/gx/server/sessions/linkwt"
	"github.com/elentok/gx/server/sessions/presentationchat"
	sessprogress "github.com/elentok/gx/server/sessions/progress"
	sessprompt "github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/sessions/startdesign"
	"github.com/elentok/gx/server/sessions/startinitiative"
	"github.com/elentok/gx/server/sessions/webattach"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/settingsapi"
	"github.com/elentok/gx/server/stats"
	"github.com/elentok/gx/server/ticketops"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/tips"
	"github.com/elentok/gx/server/web"
	"github.com/elentok/gx/server/webauth"
	"github.com/elentok/gx/server/webpush"
	"github.com/elentok/gx/server/webtls"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/workspaces"
)

// assembleRoutes is the one route list: the root's own routes and the Routes()
// of every subsystem. It is also called with a nil Server to list patterns, so
// the handlers must not need one yet.
// A var so the assembly test can swap in a fake list.
var assembleRoutes = func(s *Server) []wire.Route {
	return slices.Concat(
		rootRoutes{s}.routes(),
		mockreview.Routes(func() string { return s.cfg.TicketStore }, func(event, id string) { s.events.Publish(event, id) }),
		claudelogin.Routes(func() *claudelogin.Login { return s.claudeLogin }),
		hostedfiles.Routes(func() hostedfiles.Deps {
			return hostedfiles.Deps{
				StateDir: s.cfg.StateDir, SessionsDir: s.cfg.SessionsDir, ConversationsDir: s.cfg.ConversationsDir,
				ConfigPath: s.cfg.ConfigPath, TicketStore: s.cfg.TicketStore, Env: s.cfg.Env, UID: s.cfg.HostedFilesUID,
				Settings: &s.settings, SettingsWriter: s.settingsWriter, Web: s.web, Sessions: s.sessions,
			}
		}),
		devHost{s}.devRoutes(),
		devbuild.Routes(func() *devbuild.Builder { return s.devBuild }),
		web.Routes(func() *web.Web { return s.web }),
		webtls.Routes(func() *x509.Certificate { return s.web.Certs().Root() }),
		webauth.Routes(func() *webauth.Gate { return s.web.Gate() }),
		webpush.Routes(func() *webpush.Service { return pushService(s) }),
		settings.Routes(func() *settings.Holder { return s.Settings() }),
		index.Routes(func() *index.Index { return s.idx }, func() <-chan struct{} { return s.migrator.Done() }),
		projects.Routes(func() *projects.Registry { return s.projects }, func() *projects.Migrator { return s.migrator }, func() *projects.Checks { return s.checks }),
		queue.Routes(func() *queue.Queue { return s.queue }, func() *queue.OneOffs { return s.oneOffs }, func() *queue.AFK { return s.afk }),
		rest.Routes(func() *rest.Runner { return s.rest }),
		workspaces.Routes(func() *workspaces.Store { return s.workspaces }, func() []wire.Workspace { ws, _ := s.workspacesWithNeedsYou(); return ws }),
		harnesschoice.Routes(func() *harnesschoice.Harness { return s.harness }),
		settingsapi.Routes(func() *settingsapi.Writer { return s.settingsWriter }, func() []string { return s.settings.Status().PendingRestart }, func() wire.ReloadResult { return s.settings.Reload(settings.TriggerWeb) }),
		cleanup.Routes(func() *cleanup.Cleanup { return s.cleanup }),
		archive.Routes(func() *archive.Archive { return s.archive }),
		disk.Routes(func() *disk.Disk { return s.disks }),
		health.Routes(func() *health.Health { return s.health }),
		limits.Routes(func() *limits.Limits { return s.limits }),
		budget.Routes(func() *budget.Budget { return s.budget }),
		stats.Routes(func() *stats.Stats { return s.stats }),
		diff.Routes(func() *diff.Diff { return s.diff }),
		tips.Routes(func() *tips.Tips { return s.tips }),
		judges.Routes(func() *judges.Judges { return s.judges }),
		chat.Routes(func() *chat.Chat { return s.sessionChat }),
		livereads.Routes(func() *livereads.Reads { return s.liveReads }),
		sessions.Routes(func() *sessions.Manager { return s.sessions }, func() *sessions.Resumer { return s.resumer }, func() *queue.Queue { return s.queue }),
		linkwt.Routes(func() *linkwt.Linker {
			return &linkwt.Linker{Sessions: s.sessions, Store: s.cfg.TicketStore, Changed: func(id string) { s.events.Publish(wire.EventSessionChanged, id) }}
		}),
		linkstar.Routes(func() *linkstar.Starrer {
			return &linkstar.Starrer{Sessions: s.sessions, Chat: s.sessionChat}
		}),
		sessprogress.Routes(func() *sessprogress.Reporter {
			return &sessprogress.Reporter{Sessions: s.sessions, StateDir: s.cfg.StateDir, Log: s.log}
		}),
		fixagent.Routes(func() *fixagent.FixAgent { return s.fixAgent }),
		startdesign.Routes(func() *startdesign.StartDesign { return s.startDesign }),
		checkscan.Routes(func() checkscan.Host { return projectChatHost{sessionHost{s}} }),
		startinitiative.Routes(func() *startinitiative.Starter { return s.initiativeStarter }),
		ticketwrite.Routes(func() *ticketwrite.Writer { return s.writer }),
		sliceReorderRoutes(s),
		ticketops.Routes(func() *ticketops.Ops { return s.ops }),
		srvrecovery.Routes(func() *srvrecovery.Recovery { return s.recovery }),
		ticketdetail.Routes(func() *ticketdetail.Details { return s.detail }),
		epics.Routes(func() *epics.Epics { return s.epics }),
		oneofflist.Routes(func() *oneofflist.Lister {
			return &oneofflist.Lister{ProjectCache: s.idx.ProjectCache(), Projects: s.projects, Prompts: s.epics, Log: s.log}
		}),
		presentationlist.Routes(func() error { return s.settings.FlushDocsCommits() },
			func(ev wire.Event) { s.events.PublishEvent(ev) },
			func(address, id string) error { return presentationchat.Record(s.sessions, address, id) },
			func(address string) (string, error) { return presentationchat.Latest(s.sessions, address) },
			func() (string, []string) { return s.cfg.TicketStore, s.cfg.Env }, func() *slog.Logger { return s.log }),
		followuplist.Routes(func() *followuplist.Lister { return followUpLister(s) }),
		findtext.Routes(func() *findtext.Searcher { return textSearcher(s) }),
		designs.Routes(func() *designs.Designs { return s.designs }),
		chatdrafts.Routes(func() *chatdrafts.ChatDrafts { return s.chatDrafts }),
		scratchpad.Routes(func() *scratchpad.Scratchpad { return s.scratchpad }),
		drafthistory.Routes(func() *drafthistory.Store { return s.draftHistory }),
		sessprompt.Routes(func() *sessprompt.Prompt { return s.prompt }),
		webattach.Routes(func() *webattach.Attaches { return s.webAttach }),
		merge.Routes(func() *merge.Merger { return s.merger }, func() *merge.Landing { return s.landing }),
		rebase.Routes(func() *rebase.Rebaser { return s.rebaser }),
		prflow.Routes(
			func() func(wire.QueueRequest) (wire.QueueResult, error) { return s.PR.CreatePR },
			func() func(wire.QueueRequest) (wire.QueueResult, error) { return s.PR.AttachPR },
			func() func(wire.QueueRequest) (wire.QueueResult, error) { return s.PR.TryAgain },
			func() func(wire.QueueRequest) (wire.QueueResult, error) { return s.merger.EpicMarkMerged },
			func() func(wire.QueueRequest) (wire.QueueResult, error) { return s.PR.StopOpeningPR },
		),
		prflow.PollRoutes(func() *prflow.Watcher { return s.prWatch }),
		schedules.Routes(func() *schedules.Schedules { return s.schedules }),
		sched.Routes(func() *sched.Scheduler { return s.scheduler }, func() *sched.Explainer { return s.explain }),
	)
}

// registerRoutes puts each route that has a socket handler on mux.
func registerRoutes(mux *http.ServeMux, routes []wire.Route) {
	for _, r := range routes {
		if r.Handler != nil {
			mux.HandleFunc(r.Pattern, r.Handler)
		}
	}
}

// RoutePatterns lists every registered "METHOD /path" pattern. cmd's parity
// test diffs it against the CLI command tree, so every route needs a `--json` verb.
func RoutePatterns() []string {
	var out []string
	for _, r := range assembleRoutes(nil) {
		if r.Handler != nil {
			out = append(out, r.Pattern)
		}
	}
	return out
}
