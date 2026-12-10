package cpuwatch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/pprof/profile"
)

func TestProfileHotFrame(t *testing.T) {
	t.Parallel()
	runtimeFrame := &profile.Function{ID: 1, Name: "syscall.rawsyscalln"}
	configFrame := &profile.Function{ID: 2, Name: gxFramePrefix + "config.read"}
	logFrame := &profile.Function{ID: 3, Name: gxFramePrefix + "ralphloop/runlog.ReadEvents"}
	resolve := &profile.Function{ID: 4, Name: resolveFrame}
	judge := &profile.Function{ID: 5, Name: judgeFrame}
	functions := []*profile.Function{runtimeFrame, configFrame, logFrame, resolve, judge}
	var locations []*profile.Location
	for _, fn := range functions {
		locations = append(locations, &profile.Location{ID: fn.ID, Line: []profile.Line{{Function: fn}}})
	}
	kernel, config, runlog, resolver, scheduler := locations[0], locations[1], locations[2], locations[3], locations[4]
	for _, tc := range []struct {
		name    string
		samples []*profile.Sample
		want    string
	}{
		{
			name: "judge branches share a frame",
			samples: []*profile.Sample{
				{Location: []*profile.Location{kernel, config, resolver, scheduler}, Value: []int64{1, 30}},
				{Location: []*profile.Location{runlog, resolver, scheduler}, Value: []int64{1, 30}},
				{Location: []*profile.Location{kernel}, Value: []int64{9, 40}},
			},
			want: judgeFrame + " → " + resolveFrame,
		},
		{
			name: "gx caller of system code",
			samples: []*profile.Sample{
				{Location: []*profile.Location{kernel, config}, Value: []int64{1, 60}},
				{Location: []*profile.Location{runlog}, Value: []int64{1, 40}},
			},
			want: configFrame.Name,
		},
		{
			name: "unrelated or ambiguous stacks",
			samples: []*profile.Sample{
				{Location: []*profile.Location{kernel, resolver}, Value: []int64{1, 50}},
				{Location: []*profile.Location{kernel, scheduler}, Value: []int64{1, 50}},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &profile.Profile{
				SampleType: []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}},
				Sample:     tc.samples, Function: functions, Location: locations,
			}
			path := filepath.Join(t.TempDir(), "cpu.pprof")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			writeErr := p.Write(f)
			closeErr := f.Close()
			if writeErr != nil || closeErr != nil {
				t.Fatalf("write profile: %v, %v", writeErr, closeErr)
			}
			if got := profileHotFrame(path); got != tc.want {
				t.Fatalf("hot frame = %q, want %q", got, tc.want)
			}
		})
	}
}
