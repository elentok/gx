package designstats

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/cmdrules"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Homes are the directories a Design's transcripts are found in.
type Homes struct {
	// Claude is the home directory that holds .claude/projects.
	Claude string
	// Conversations is where the conversation records are, see conversations.DirIn.
	Conversations string
	// Codex is the Codex home (CODEX_HOME), none when empty.
	Codex string
}

var cwdField = regexp.MustCompile(`"cwd":("(?:[^"\\]|\\.)*")`)

// Measure finds the Claude and Codex transcripts of the Design map
// project:mapName and measures them together. mapDir is the map's folder in the
// ticket store, which holds its progress file, findings and claim check.
func Measure(homes Homes, project, mapName, mapDir string) (schema.DesignStats, error) {
	return NewScanner(homes).Measure(project, mapName, mapDir)
}

// Scanner measures Designs, listing the conversation records and reading every
// Claude transcript for its owner only once however many Designs it measures.
type Scanner struct {
	homes Homes
	scan  sync.Once
	// records and sessions are what the one scan found, err why it failed.
	records  []conversations.Record
	sessions []session
	err      error
}

// session is what tells whether a main transcript is a Design's.
type session struct {
	path, cwd string
	// mentionsStep says whether the transcript can have set a design step; calls
	// are kept only then.
	mentionsStep bool
	calls        []toolCall
}

// NewScanner is a Scanner that has read nothing yet.
func NewScanner(homes Homes) *Scanner { return &Scanner{homes: homes} }

// Measure is the package's Measure over the scanner's one scan.
func (s *Scanner) Measure(project, mapName, mapDir string) (schema.DesignStats, error) {
	s.scan.Do(func() { s.err = s.read() })
	if s.err != nil {
		return schema.DesignStats{}, s.err
	}
	design := newDesignRef(s.records, project, mapName)
	mains, err := s.findMains(design)
	if err != nil {
		return schema.DesignStats{}, err
	}
	agents, err := readAgents(mains)
	if err != nil {
		return schema.DesignStats{}, err
	}
	codex, err := codexAgents(s.homes.Codex, design)
	if err != nil {
		return schema.DesignStats{}, err
	}
	agents = append(agents, codex...)
	m := findMarks(agents, project, mapName)
	m.tickets = ticketWindows(mapDir)
	out := measureAgents(agents, m)

	progress, err := ticketspec.ReadProgress(ticketspec.DraftManifestPath(mapDir))
	if err != nil {
		return schema.DesignStats{}, err
	}
	out.Writers = writerStats(agents, m, progress)
	writerFaults(&out.Faults, progress)
	out.Faults.SpecRedrafts = specRedrafts(agents, m)
	return out, mapFaults(&out.Faults, mapDir)
}

// designRef tells which sessions are a Design's main ones.
type designRef struct {
	project, mapName string
	// recorded holds the conversations recorded against the map or its tickets.
	recorded map[string]bool
}

func newDesignRef(records []conversations.Record, project, mapName string) designRef {
	d := designRef{project: project, mapName: mapName, recorded: map[string]bool{}}
	ref := project + ":" + mapName
	for _, r := range records {
		if r.Ticket == ref || strings.HasPrefix(r.Ticket, ref+"/") {
			d.recorded[r.ID] = true
		}
	}
	return d
}

// mentionsStep spares parsing the transcripts that cannot have set a design step.
func mentionsStep(raw []byte) bool { return bytes.Contains(raw, []byte("--design-step")) }

// takes reports whether the session id, started in cwd, is one of the Design's:
// recorded, run in the design worktree, or one that set the map's design step.
// A session under /tmp never is. mentions and calls read the session only when
// the answer needs them.
func (d designRef) takes(id, cwd string, mentions func() (bool, error), calls func() ([]toolCall, error)) (bool, error) {
	if strings.HasPrefix(cwd, "/tmp/") || strings.HasPrefix(cwd, "/private/tmp/") {
		return false, nil
	}
	inProject := strings.Contains(cwd, "/"+d.project+"/")
	if d.recorded[id] || inProject && filepath.Base(cwd) == d.mapName+"-design" {
		return true, nil
	}
	if mentioned, err := mentions(); err != nil || !mentioned {
		return false, err
	}
	refs := []string{d.project + ":" + d.mapName}
	// A bare map name means the map of the project the session ran in.
	if inProject {
		refs = append(refs, d.mapName)
	}
	all, err := calls()
	return setsDesignStep(all, refs), err
}

// read lists the conversation records and takes from each Claude main transcript
// what telling its Design needs.
func (s *Scanner) read() error {
	records, err := conversations.List(s.homes.Conversations)
	if err != nil {
		return err
	}
	s.records = slices.DeleteFunc(records, conversations.Record.IsSession)
	paths, err := filepath.Glob(filepath.Join(s.homes.Claude, ".claude", "projects", "*", "*.jsonl"))
	if err != nil {
		return err
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found := session{path: path, cwd: firstCwd(raw), mentionsStep: mentionsStep(raw)}
		if found.mentionsStep {
			a, err := readAgent(path)
			if err != nil {
				return err
			}
			found.calls = a.calls
		}
		s.sessions = append(s.sessions, found)
	}
	return nil
}

// findMains returns the Design's Claude main transcripts, each once.
func (s *Scanner) findMains(design designRef) ([]string, error) {
	var mains []string
	for _, found := range s.sessions {
		take, err := design.takes(strings.TrimSuffix(filepath.Base(found.path), ".jsonl"), found.cwd,
			func() (bool, error) { return found.mentionsStep, nil },
			func() ([]toolCall, error) { return found.calls, nil })
		if err != nil {
			return nil, err
		}
		if take {
			mains = append(mains, found.path)
		}
	}
	return mains, nil
}

// firstCwd is the directory the session started in, "" when no line names one.
func firstCwd(raw []byte) string {
	var cwd string
	if m := cwdField.FindSubmatch(raw); m != nil {
		// A value that does not decode leaves the cwd unknown.
		_ = json.Unmarshal(m[1], &cwd)
	}
	return cwd
}

// setsDesignStep reports whether one of calls sets the design step of one of
// refs.
func setsDesignStep(calls []toolCall, refs []string) bool {
	for _, c := range calls {
		if c.name != "Bash" {
			continue
		}
		for _, words := range cmdrules.SimpleCommands(cmdrules.WithoutHeredocBodies(c.input.Command)) {
			words = gxArgs(words)
			if startsWith(words, "tickets", "set") && len(words) > 2 && slices.Contains(refs, words[2]) && designStep(words) != "" {
				return true
			}
		}
	}
	return false
}
