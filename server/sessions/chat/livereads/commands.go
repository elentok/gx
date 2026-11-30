package livereads

import (
	"context"
	"net/http"
	"runtime"

	"github.com/elentok/gx/commandlist"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
)

// commandsRead serves the command menu of a session (session=) or of a
// project dir (project= and dir=, with an optional harness=), for kind "/"
// (default) or "$". The read starts the harness in the dir, which runs the
// person's hooks, so a project dir is checked like a new session's.
func (l *Reads) commandsRead(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind == "" {
		kind = "/"
	}
	id, project, dir, asked := q.Get("session"), q.Get("project"), q.Get("dir"), q.Get("harness")
	bySession := id != "" && project == "" && dir == ""
	byProject := id == "" && project != "" && dir != ""
	if (kind != "/" && kind != "$") || bySession == byProject || (bySession && asked != "") {
		chat.WriteRefusal(w, refuse(wire.ReasonSessionBadRequest, "want kind / or $, and either session or project with dir (and optionally harness)"))
		return
	}

	// A project read that names no harness lists Claude's. This default skips
	// commandHarness, which knows "claude" only as the chat harness.
	name := string(harness.Claude)
	noList := refuse(wire.ReasonPromptHarnessNotSupported, "this harness has no command list")
	if bySession {
		_, meta, res, err := l.src.SessionDir(id)
		if res.Refused || err != nil {
			writeCommandsFailure(w, res, err)
			return
		}
		var ok bool
		if name, ok = commandHarness(l.src, meta.Harness); !ok {
			chat.WriteRefusal(w, noList)
			return
		}
		dir = meta.Dir
	} else {
		if asked != "" {
			var ok bool
			if name, ok = commandHarness(l.src, asked); !ok {
				chat.WriteRefusal(w, noList)
				return
			}
		}
		refusal, err := l.src.CheckProjectDir(project, dir)
		if refusal != nil {
			writeCommandsFailure(w, *refusal, nil)
			return
		}
		if err != nil {
			writeCommandsFailure(w, wire.SessionResult{}, err)
			return
		}
	}

	wire.WriteJSON(w, l.commandList(r.Context(), name, kind, dir))
}

// commandHarness maps a harness name to the command-list harness: Codex, or
// Claude for the chat harness, which speaks the Claude format.
func commandHarness(src chat.Source, name string) (string, bool) {
	switch {
	case name == string(harness.Codex):
		return string(harness.Codex), true
	case src.HasChatReader(name):
		return string(harness.Claude), true
	}
	return "", false
}

// commandList is the menu for harnessName in dir. Claude has only "/", and
// Codex's "/" is its built-ins, so neither starts a probe for the other kind.
func (l *Reads) commandList(ctx context.Context, harnessName, kind, dir string) wire.SessionCommandsResponse {
	var res commandlist.Result
	switch {
	case harnessName == string(harness.Claude) && kind == "/":
		res = l.commandLists.Get(ctx, commandlist.Key{Harness: harnessName, Dir: dir, Kind: kind},
			func(ctx context.Context, dir string) ([]commandlist.Entry, error) {
				return commandlist.ProbeClaude(ctx, dir, l.cfg.Env)
			})
	case harnessName == string(harness.Codex) && kind == "$":
		res = l.commandLists.Get(ctx, commandlist.Key{Harness: harnessName, Dir: dir, Kind: kind},
			func(ctx context.Context, dir string) ([]commandlist.Entry, error) {
				return commandlist.ProbeCodexSkills(ctx, dir, l.cfg.Env)
			})
	case harnessName == string(harness.Codex):
		res.Entries = commandlist.BuiltinsFor(harnessName, runtime.GOOS).Entries
	}
	out := wire.SessionCommandsResponse{Entries: make([]wire.SessionCommandEntry, 0, len(res.Entries)), Degraded: res.Degraded}
	for _, e := range res.Entries {
		out.Entries = append(out.Entries, wire.SessionCommandEntry{
			Name: e.Name, ArgHint: e.ArgHint, Description: e.Description,
			Source: string(e.Source), Aliases: append([]string{}, e.Aliases...),
		})
	}
	return out
}

// writeCommandsFailure answers a refusal, or an internal error when err is set.
func writeCommandsFailure(w http.ResponseWriter, res wire.SessionResult, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	chat.WriteRefusal(w, res)
}
