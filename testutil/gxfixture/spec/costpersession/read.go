package costpersession

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/chatcapture"
)

// Marked lists the groups of a Spend read that carry a warning, as
// "Harness:group".
func Marked(costs []statsspend.SessionCost) []string {
	var out []string
	for _, cost := range costs {
		for _, g := range cost.Groups {
			if len(g.Warnings) != 0 {
				out = append(out, cost.Harness+":"+g.Group)
			}
		}
	}
	return out
}

// CollectCodex is one of the server's later collection passes, run now.
func CollectCodex(home, stateDir string) error {
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		return err
	}
	defer st.Close()
	return spendcollect.FillCodex(filepath.Join(home, ".codex"), st, time.Local, nil, spendcollect.ProjectEvidence{})
}

// ShowsPartialDay reports whether cost holds the seeded day as partial.
func ShowsPartialDay(cost statsspend.SessionCost) bool {
	day := time.Now().AddDate(0, 0, partialDay+1-days).Format(time.DateOnly)
	return slices.Contains(cost.Days, statsspend.SessionCostCoverage{Day: day, Coverage: spendstore.CoveragePartial})
}

// SlackText is every message the capture got on Slack; each goes to Telegram too.
func SlackText(capture string) string {
	data, _ := os.ReadFile(capture)
	var text strings.Builder
	for line := range strings.SplitSeq(string(data), "\n") {
		var post chatcapture.Line
		if json.Unmarshal([]byte(line), &post) == nil && post.Transport == "slack" {
			fmt.Fprintln(&text, post.Text)
		}
	}
	return text.String()
}
