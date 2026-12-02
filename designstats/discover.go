package designstats

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/cmdrules"
	"github.com/elentok/gx/conversations"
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
func Measure(homes Homes, project, mapName, mapDir string) (Stats, error) {
	design, err := newDesignRef(homes.Conversations, project, mapName)
	if err != nil {
		return Stats{}, err
	}
	mains, err := findMains(homes.Claude, design)
	if err != nil {
		return Stats{}, err
	}
	agents, err := readAgents(mains)
	if err != nil {
		return Stats{}, err
	}
	codex, err := codexAgents(homes.Codex, design)
	if err != nil {
		return Stats{}, err
	}
	agents = append(agents, codex...)
	out := measureAgents(agents, project, mapName)

	progress, err := ticketspec.ReadProgress(filepath.Join(mapDir, ticketspec.DraftsDir, ticketspec.DraftManifestName))
	if err != nil {
		return Stats{}, err
	}
	marks := findMarks(agents, project, mapName)
	out.Writers = writerStats(agents, marks, progress)
	writerFaults(&out.Faults, progress)
	out.Faults.SpecRedrafts = specRedrafts(agents, marks)
	return out, mapFaults(&out.Faults, mapDir)
}

// designRef tells which sessions are a Design's main ones.
type designRef struct {
	project, mapName string
	// recorded holds the conversations recorded against the map or its tickets.
	recorded map[string]bool
}

func newDesignRef(records, project, mapName string) (designRef, error) {
	d := designRef{project: project, mapName: mapName, recorded: map[string]bool{}}
	all, err := conversations.List(records)
	if err != nil {
		return d, err
	}
	ref := project + ":" + mapName
	for _, r := range all {
		if r.Ticket == ref || strings.HasPrefix(r.Ticket, ref+"/") {
			d.recorded[r.ID] = true
		}
	}
	return d, nil
}

// takes reports whether the session id, started in cwd, is one of the Design's:
// recorded, run in the design worktree, or one that set the map's design step.
// A session under /tmp never is. raw and calls read the session only when the
// answer needs them.
func (d designRef) takes(id, cwd string, raw func() ([]byte, error), calls func() ([]toolCall, error)) (bool, error) {
	if strings.HasPrefix(cwd, "/tmp/") || strings.HasPrefix(cwd, "/private/tmp/") {
		return false, nil
	}
	inProject := strings.Contains(cwd, "/"+d.project+"/")
	if d.recorded[id] || inProject && filepath.Base(cwd) == d.mapName+"-design" {
		return true, nil
	}
	// The substring check spares parsing the transcripts that cannot match.
	content, err := raw()
	if err != nil || !bytes.Contains(content, []byte("--design-step")) {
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

// findMains returns the Design's Claude main transcripts, each once.
func findMains(home string, design designRef) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	var mains []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		take, err := design.takes(strings.TrimSuffix(filepath.Base(path), ".jsonl"), firstCwd(raw),
			func() ([]byte, error) { return raw, nil },
			func() ([]toolCall, error) {
				a, err := readAgent(path)
				return a.calls, err
			})
		if err != nil {
			return nil, err
		}
		if take {
			mains = append(mains, path)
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
