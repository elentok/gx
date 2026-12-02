package recovery

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/tickets"
)

// ReporterHookFile is the name of the fixture-only hook file: each project:epic
// line in it makes a reporter file a follow-up from that epic. Only a server
// given a hook dir (GX_FORK_HOOK_DIR) reads it.
const ReporterHookFile = "reporter-follow-up"

// ScanReporterHook files the follow-ups the hook file in dir asks for, then
// removes the file. An empty dir is off.
func (rec *Recovery) ScanReporterHook(dir string) {
	if dir == "" {
		return
	}
	path := filepath.Join(dir, ReporterHookFile)
	raw, err := os.ReadFile(path)
	if err != nil || os.Remove(path) != nil {
		return
	}
	for ref := range strings.FieldsSeq(string(raw)) {
		project, _, ok := strings.Cut(ref, ":")
		if !ok {
			continue
		}
		// The follow-ups epic of the source's own project, not the settings'
		// target: a fixture's target project may not exist.
		projectDir, err := rec.d.Projects.Dir(project)
		if err != nil {
			continue
		}
		epicPath := filepath.Join(projectDir, tickets.FollowUpsEpic)
		_, _ = WriteFollowUpIn(epicPath, "the reporter hook", ticketwrite.FollowUp{
			Slug:         "reporter-hook",
			Title:        "Reporter hook found a problem in " + ref,
			Source:       "The fixture's reporter hook.",
			Problem:      "A reporter filed this from " + ref + ".",
			SuggestedFix: "None; this is a fixture follow-up.",
			Key:          "reporter-hook/" + ref,
		}, ref)
	}
}
