package limitseed

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

// The gaps shape's partial day reads partial after the startup import, whatever
// weekday the shape is built on.
func TestGapsSeed_PartialDayReadsPartialAfterImport(t *testing.T) {
	for k := range 7 {
		now := time.Now().AddDate(0, 0, -k)
		t.Run(now.Weekday().String(), func(t *testing.T) {
			h := t.TempDir()
			dirs := config.DirsFrom([]string{
				"HOME=" + h,
				"XDG_CONFIG_HOME=" + filepath.Join(h, ".config"),
				"XDG_DATA_HOME=" + filepath.Join(h, ".local", "share"),
				"XDG_STATE_HOME=" + filepath.Join(h, ".local", "state"),
			})
			root := filepath.Join(t.TempDir(), "proj")
			if err := os.MkdirAll(root, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "project.json"), []byte(`{}`), 0o644); err != nil {
				t.Fatal(err)
			}
			state := filepath.Join(t.TempDir(), "state")
			if err := os.MkdirAll(state, 0o755); err != nil {
				t.Fatal(err)
			}
			home, err := dirs.Home()
			if err != nil {
				t.Fatal(err)
			}
			seed := gapsSeed(now)
			if err := seed.Claude.Seed(home, state); err != nil {
				t.Fatal(err)
			}
			env := migrations.Env{Dirs: dirs, Root: root, LookupRoot: root, StateDir: state}
			if _, _, err := migrations.Run(env); err != nil {
				t.Fatal(err)
			}
			for _, tr := range seed.Claude.Transcripts {
				if tr.Late {
					if err := tr.Write(home); err != nil {
						t.Fatal(err)
					}
				}
			}
			for range 2 {
				c := migrations.ClaudeCollect{Dirs: dirs, Roots: []string{root}, StateDir: state, Now: time.Now(), Interval: time.Minute, Full: true}
				if _, err := migrations.CollectClaude(c); err != nil {
					t.Fatal(err)
				}
			}
			spend, err := spendstore.Open(filepath.Join(state, spendstore.FileName))
			if err != nil {
				t.Fatal(err)
			}
			defer spend.Close()
			g := GapDays(now)
			day := LocalMidnight(now).AddDate(0, 0, -g.Partial).Format(tokenledger.DayLayout)
			cov, err := spendcollect.Coverage(spend, day, day)
			if err != nil {
				t.Fatal(err)
			}
			if len(cov) != 1 || cov[0].Claude != spendstore.CoveragePartial {
				t.Errorf("claude on %s (%d days back) = %+v, want partial", day, g.Partial, cov)
			}
		})
	}
}
