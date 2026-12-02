package recovery

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/server/ticketwrite"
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
		epicPath, err := rec.FollowUpsEpicPath(project)
		if err != nil {
			continue
		}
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
