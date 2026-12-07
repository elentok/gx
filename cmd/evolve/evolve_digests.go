package evolve

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/sessionlookup"
)

// Digest kinds.
const (
	digestMain     = "main"
	digestConflict = "conflict"
	digestSub      = "subagent"
)

// InputsDigest is one session's digest file. Source is a sessionlookup source;
// File is empty when missing.
type InputsDigest struct {
	Session string `json:"session"`
	Kind    string `json:"kind"`
	Source  string `json:"source"`
	File    string `json:"file,omitempty"`
}

// writeDigests writes a text-only digest per session of every row into dir and
// records them on the rows.
func writeDigests(env evolveEnv, t evolveTarget, dir string, table *InputsTable) error {
	// A conflict resolver runs as a fork, but its events are logged on the
	// parent, so the fork's own row is the session's owner.
	owned := map[string]bool{}
	for _, row := range table.Rows {
		for _, id := range row.Sessions {
			owned[id] = true
		}
	}
	for i := range table.Rows {
		row := &table.Rows[i]
		sessions := []struct{ id, kind string }{}
		for _, id := range row.Sessions {
			sessions = append(sessions, struct{ id, kind string }{id, digestMain})
		}
		for _, id := range row.ConflictSessions {
			if !owned[id] {
				sessions = append(sessions, struct{ id, kind string }{id, digestConflict})
			}
		}
		for _, s := range sessions {
			ds, err := digestSession(env, t, dir, *row, s.id, s.kind)
			if err != nil {
				// One unreadable session must not sink the epic's table.
				if env.stderr != nil {
					fmt.Fprintf(env.stderr, "warning: ticket %s session %s: %v\n", row.ID, s.id, err)
				}
				ds = []InputsDigest{{Session: s.id, Kind: s.kind, Source: sessionlookup.Missing}}
			}
			row.Digests = append(row.Digests, ds...)
		}
	}
	return nil
}

// minRedactedSecret keeps a short value from mangling ordinary digest text.
const minRedactedSecret = 6

// secretRedactor hides every configured secret, however it got into a
// transcript.
func secretRedactor(cfg config.Config) *strings.Replacer {
	values := config.SecretValues(cfg)
	// Longest first, so a secret that holds another is replaced whole.
	slices.SortFunc(values, func(a, b string) int { return len(b) - len(a) })
	var pairs []string
	for _, v := range values {
		if len(v) >= minRedactedSecret {
			pairs = append(pairs, v, "[redacted]")
		}
	}
	return strings.NewReplacer(pairs...)
}

// digestSession digests one session and its subagents.
func digestSession(env evolveEnv, t evolveTarget, dir string, row InputsRow, session, kind string) ([]InputsDigest, error) {
	ticket := row.ID
	agentDir := ""
	// A Design session is not a ralph-loop iteration, so it has no agent dir.
	if env.stateDir != "" && row.Type != typeDesignSession {
		label := worktree.IterationLabel(t.name, ticket)
		agentDir = filepath.Join(nativerunner.AgentsRoot(env.stateDir, t.project), label)
	}
	redact := secretRedactor(env.cfg)
	s, err := sessionlookup.Lookup(sessionlookup.Roots{Home: env.homeDir, CodexHome: env.codexHome}, agentDir, session, sessionlookup.Digest(redact))
	if err != nil {
		return nil, err
	}
	if s.Source == sessionlookup.Missing {
		return []InputsDigest{{Session: session, Kind: kind, Source: s.Source}}, nil
	}
	base := fmt.Sprintf("%s-%s", ticket, session)
	write := func(name, content string) (string, error) {
		return name, os.WriteFile(filepath.Join(dir, name), []byte(redact.Replace(content)), 0o644)
	}
	file, err := write(base+".md", s.Markdown)
	if err != nil {
		return nil, err
	}
	out := []InputsDigest{{Session: session, Kind: kind, Source: s.Source, File: file}}
	for _, sub := range s.Subagents {
		file, err := write(fmt.Sprintf("%s-sub-%s.md", base, sub.Name), sub.Markdown)
		if err != nil {
			return nil, err
		}
		out = append(out, InputsDigest{Session: session, Kind: digestSub, Source: s.Source, File: file})
	}
	return out, nil
}
