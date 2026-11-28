package holder

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/codexui"
)

// dialogSignal identifies the dialog or overlay on rows, "" when no parser
// reads one. It hashes whole parsed values, so any field a parser reads, such
// as the cursor, counts as a change. Each harness's parsers run on either
// harness's screen: their anchors do not overlap.
func dialogSignal(rows []string) string {
	var found []any
	if d := claudeui.ReadDialog(rows); d.Kind != claudeui.DialogUnreadable {
		found = append(found, d)
	}
	if d, ok := claudeui.ParseAskDialog(rows); ok {
		found = append(found, d)
	}
	if d, ok := claudeui.ParseAddDirDialog(rows); ok {
		found = append(found, d)
	}
	if o, ok := codexui.ParseOverlay(rows); ok {
		found = append(found, o)
	}
	if d := codexui.ParseDialog(rows); d.Header != "" {
		found = append(found, d)
	}
	if len(found) == 0 {
		return ""
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%#v", found))
	return hex.EncodeToString(sum[:8])
}
