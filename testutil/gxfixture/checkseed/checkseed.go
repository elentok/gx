// Package checkseed writes the check records of the check-stats scenarios: 14
// days of gx check runs of one project, ending today.
package checkseed

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/check"
)

// Shapes of the records. NoTests has runs and run times but no test counts.
const (
	Normal  = "normal"
	Gaps    = "gaps"
	New     = "new"
	Empty   = "empty"
	NoTests = "notests"
)

const days = 14

func noise(i, salt int) float64 {
	x := math.Sin(float64(i)*12.9898+float64(salt)*78.233) * 43758.5453
	return x - math.Floor(x)
}

// Seed writes project's records under dataDir, dated relative to now.
func Seed(dataDir, project, shape string, now time.Time) error {
	if shape == Empty {
		return nil
	}
	var out strings.Builder
	for i := range days {
		if shape == Gaps && (i%7 == 5 || i%7 == 6) {
			continue
		}
		// Noon, so that no run moves to another day in a nearby time zone.
		y, m, d := now.AddDate(0, 0, i-days+1).Date()
		at := time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
		old := shape == New && i < days-3
		for g, group := range []string{"changed", "auto", "full"} {
			salt := (g + 1) * 10
			r := func(k int) float64 { return noise(i, salt+k) }
			var runs, secs int
			share := 0.3
			switch group {
			case "changed":
				runs, secs, share = 90+int(r(1)*180), 25+int(r(4)*70), 0.22
			case "auto":
				runs, secs = 2+int(r(1)*6), 420+int(r(4)*960)
			default:
				runs, secs = 1+int(r(1)*2), 1100+int(r(4)*300)
			}
			failed := min(runs, int(math.Round(float64(runs)*share*r(2)*1.4)))
			perRun := 6.0
			if group == "changed" {
				perRun = 2
			}
			failedTests := int(math.Round(float64(failed) * r(3) * perRun))
			for n := range runs {
				rec := check.Record{
					Run:   fmt.Sprintf("%s-%s-%d", at.Format("20060102T150405"), group, n),
					Time:  at.Add(time.Duration(n) * time.Second).Format(time.RFC3339),
					Scope: "changed",
					Auto:  group == "auto",
				}
				switch group {
				case "auto":
					rec.Scope = "since"
				case "full":
					rec.Scope = "full"
				}
				kind := check.KindRecord{Kind: "test", Status: check.StatusPass}
				if n < failed {
					rec.Exit, kind.Status = check.ExitFail, check.StatusFail
				}
				// All of the day's failed tests are on its first failed run.
				if n == 0 && failed > 0 {
					for t := range failedTests {
						kind.Failed = append(kind.Failed, fmt.Sprintf("demo.Test%d", t))
					}
				}
				rec.Kinds = []check.KindRecord{kind}
				if !old {
					rec.RunMS = int64(secs) * 1000
				}
				if !old && shape != NoTests && group != "changed" {
					rec.TestsRun = 29700
					if group == "auto" {
						rec.TestsRun = 1800 + int(r(5)*r(5)*24000)
					}
				}
				line, err := json.Marshal(rec)
				if err != nil {
					return err
				}
				out.Write(line)
				out.WriteByte('\n')
			}
		}
	}
	path := check.RecordPath(dataDir, project)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(out.String()), 0o644)
}
