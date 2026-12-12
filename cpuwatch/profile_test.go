package cpuwatch

import (
	"os"
	"path/filepath"
	"strings"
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
			name: "diffuse profile still names the leader",
			samples: []*profile.Sample{
				{Location: []*profile.Location{kernel, config}, Value: []int64{1, 35}},
				{Location: []*profile.Location{runlog}, Value: []int64{1, 25}},
				{Location: []*profile.Location{kernel}, Value: []int64{1, 20}},
				{Location: []*profile.Location{kernel, resolver}, Value: []int64{1, 20}},
			},
			want: configFrame.Name,
		},
		{
			name: "runtime-only work gets one shared key",
			samples: []*profile.Sample{
				{Location: []*profile.Location{kernel}, Value: []int64{1, 40}},
				{Location: []*profile.Location{kernel, config}, Value: []int64{1, 30}},
				{Location: []*profile.Location{runlog}, Value: []int64{1, 30}},
			},
			want: RuntimeOnlyFrame,
		},
		{
			name: "no frame holds a quarter",
			samples: []*profile.Sample{
				{Location: []*profile.Location{kernel, config}, Value: []int64{1, 24}},
				{Location: []*profile.Location{runlog}, Value: []int64{1, 23}},
				{Location: []*profile.Location{kernel, resolver}, Value: []int64{1, 22}},
				{Location: []*profile.Location{kernel, scheduler}, Value: []int64{1, 15}},
				{Location: []*profile.Location{kernel}, Value: []int64{1, 16}},
			},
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

func TestProfileTop(t *testing.T) {
	t.Parallel()
	syscallFn := &profile.Function{ID: 1, Name: "syscall.rawsyscalln"}
	readFn := &profile.Function{ID: 2, Name: gxFramePrefix + "config.read"}
	rootFn := &profile.Function{ID: 3, Name: gxFramePrefix + "server.loop"}
	locs := []*profile.Location{
		{ID: 1, Line: []profile.Line{{Function: syscallFn}}},
		{ID: 2, Line: []profile.Line{{Function: readFn}}},
		{ID: 3, Line: []profile.Line{{Function: rootFn}}},
	}
	p := &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "cpu", Unit: "nanoseconds"}},
		Sample: []*profile.Sample{
			{Location: []*profile.Location{locs[0], locs[1], locs[2]}, Value: []int64{75}},
			{Location: []*profile.Location{locs[2]}, Value: []int64{25}},
		},
		Function: []*profile.Function{syscallFn, readFn, rootFn}, Location: locs,
	}
	path := filepath.Join(t.TempDir(), "cpu.pprof")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Write(f); err != nil {
		t.Fatal(err)
	}
	f.Close()
	got := profileTop(path)
	for _, want := range []string{"100.0%  server.loop", "75.0%  config.read", "75.0%  syscall.rawsyscalln", "25.0%  github.com/elentok/gx/server.loop"} {
		if !strings.Contains(got, want) {
			t.Errorf("digest lacks %q:\n%s", want, got)
		}
	}
	if profileTop(filepath.Join(t.TempDir(), "missing")) != "" {
		t.Error("a missing profile has no digest")
	}
}
