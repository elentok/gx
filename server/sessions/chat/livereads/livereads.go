// Package livereads holds the session reads the chat core never calls back
// into: the command list, the screen, the permission dialog, the live holder
// dial and the conversation usage.
package livereads

import (
	"net/http"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/commandlist"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript"
)

// Deps is what New needs. Config and Source are the ones Chat was built with.
type Deps struct {
	Config chat.Config
	Source chat.Source
	// Chat finds transcripts and owns the reported-usage cache.
	Chat *chat.Chat
}

// Reads serves the reads of this package.
type Reads struct {
	cfg  chat.Config
	src  chat.Source
	chat *chat.Chat

	// commandLists caches the harnesses' command lists.
	commandLists *commandlist.Cache
	// claudeUsage and codexUsage hold cumulative usage for the composer popover.
	claudeUsage *transcript.Follower[metrics.TranscriptFileUsage]
	codexUsage  *transcript.Follower[codexsession.ContextUsage]
	// keptUsage maps a transcript path to its last figures.
	keptUsage transcript.Idle[*keptUsage]
	// clock times the usage refresh and idle limits; nil means time.Now.
	clock func() time.Time
}

func (l *Reads) now() time.Time {
	if l.clock != nil {
		return l.clock()
	}
	return time.Now()
}

// New builds a Reads.
func New(d Deps) *Reads {
	l := &Reads{
		cfg: d.Config, src: d.Source, chat: d.Chat,
		commandLists: commandlist.NewCache(d.Config.CommandListAge, nil),
		claudeUsage:  metrics.NewUsageFollower(),
		codexUsage:   codexsession.NewUsageFollower(metrics.CodexRequestCostKinds),
	}
	l.claudeUsage.Clock, l.codexUsage.Clock = l.now, l.now
	return l
}

// Routes lists the endpoints. The getter is called per request, so a route can
// be listed before its Reads is built.
func Routes(get func() *Reads) []wire.Route {
	read := func(h func(*Reads, http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { h(get(), w, r) }
	}
	return []wire.Route{
		{Pattern: "GET /v1/sessions/screen", Web: wire.WebRead, Handler: read((*Reads).screenRead)},
		{Pattern: "GET /v1/sessions/commands", Web: wire.WebRead, Handler: read((*Reads).commandsRead)},
		{Pattern: "GET /v1/sessions/permission", Web: wire.WebRead, Handler: read((*Reads).permissionRead)},
	}
}

func refuse(reason, msg string) wire.SessionResult {
	return wire.SessionResult{Refused: true, Reason: reason, Message: msg}
}
