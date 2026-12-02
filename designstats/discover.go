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
)

// Homes are the directories a Design's transcripts are found in.
type Homes struct {
	// Claude is the home directory that holds .claude/projects.
	Claude string
	// Conversations is where the conversation records are, see conversations.DirIn.
	Conversations string
}

var cwdField = regexp.MustCompile(`"cwd":("(?:[^"\\]|\\.)*")`)

// Measure finds the transcripts of the Design map project:mapName and measures
// them.
func Measure(homes Homes, project, mapName string) (Stats, error) {
	mains, err := findMains(homes, project, mapName)
	if err != nil {
		return Stats{}, err
	}
	return MeasureClaude(mains, project, mapName)
}

// findMains returns the Design's main transcripts, each once: those of the
// sessions recorded against the map or its tickets, those run in the design
// worktree, and those that set the map's design step.
func findMains(homes Homes, project, mapName string) ([]string, error) {
	records, err := conversations.List(homes.Conversations)
	if err != nil {
		return nil, err
	}
	ref := project + ":" + mapName
	recorded := map[string]bool{}
	for _, r := range records {
		if r.Ticket == ref || strings.HasPrefix(r.Ticket, ref+"/") {
			recorded[r.ID] = true
		}
	}

	paths, err := filepath.Glob(filepath.Join(homes.Claude, ".claude", "projects", "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	var mains []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		cwd := firstCwd(raw)
		if strings.HasPrefix(cwd, "/tmp/") || strings.HasPrefix(cwd, "/private/tmp/") {
			continue
		}
		inProject := strings.Contains(cwd, "/"+project+"/")
		take := recorded[strings.TrimSuffix(filepath.Base(path), ".jsonl")] ||
			inProject && filepath.Base(cwd) == mapName+"-design"
		// The substring check spares parsing the transcripts that cannot match.
		if !take && bytes.Contains(raw, []byte("--design-step")) {
			refs := []string{ref}
			// A bare map name means the map of the project the session ran in.
			if inProject {
				refs = append(refs, mapName)
			}
			if take, err = setsDesignStep(path, refs); err != nil {
				return nil, err
			}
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

// setsDesignStep reports whether the transcript ran a command that sets the
// design step of one of refs.
func setsDesignStep(path string, refs []string) (bool, error) {
	a, err := readAgent(path)
	if err != nil {
		return false, err
	}
	for _, c := range a.calls {
		if c.name != "Bash" {
			continue
		}
		for _, words := range cmdrules.SimpleCommands(cmdrules.WithoutHeredocBodies(c.input.Command)) {
			words = gxArgs(words)
			if startsWith(words, "tickets", "set") && len(words) > 2 && slices.Contains(refs, words[2]) && designStep(words) != "" {
				return true, nil
			}
		}
	}
	return false, nil
}
