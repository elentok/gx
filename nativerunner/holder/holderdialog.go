package holder

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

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
	if d, ok := claudeui.ParseTrustDialog(rows); ok {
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
	// JSON follows pointers where %#v prints their address. It skips unexported
	// fields, so a field that must count has to be exported. The error is
	// ignored: the parsed values are plain data.
	b, _ := json.Marshal(found)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}
