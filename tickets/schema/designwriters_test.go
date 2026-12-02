package schema

import (
	"reflect"
	"testing"
)

func TestDesignWriterStats_Over(t *testing.T) {
	t.Parallel()
	cost, oldCost := 0.0, 2.0
	tests := []struct {
		name               string
		measured, in, want DesignWriterStats
	}{
		{
			name:     "a measured zero replaces the saved value",
			measured: DesignWriterStats{{Writer: 1, Cost: &cost, ToolCalls: new(0)}},
			in:       DesignWriterStats{{Writer: 1, Cost: &oldCost, ToolCalls: new(7)}},
			want:     DesignWriterStats{{Writer: 1, Cost: &cost, ToolCalls: new(0)}},
		},
		{
			name:     "a count with no source keeps the saved value",
			measured: DesignWriterStats{{Writer: 1, Seconds: new(5)}},
			in:       DesignWriterStats{{Writer: 1, Tickets: new(2), Seconds: new(9), Cost: &oldCost, PeakContext: new(3), ToolCalls: new(4)}},
			want:     DesignWriterStats{{Writer: 1, Tickets: new(2), Seconds: new(5), Cost: &oldCost, PeakContext: new(3), ToolCalls: new(4)}},
		},
		{
			name:     "writers of either side stay, in number order",
			measured: DesignWriterStats{{Writer: 3}},
			in:       DesignWriterStats{{Writer: 1}, {Writer: 2}},
			want:     DesignWriterStats{{Writer: 1}, {Writer: 2}, {Writer: 3}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.measured.Over(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Over = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDesignFaults_Over(t *testing.T) {
	t.Parallel()
	saved := DesignFaults{
		FailedWriters: new(1), RestartedWriters: new(2), RefusedHandIns: new(3), SpecRedrafts: new(4),
		ReviewFindings: new(5), ScopeFindings: new(6), WrongClaims: new(7),
	}
	tests := []struct {
		name           string
		measured, want DesignFaults
	}{
		{name: "nothing measured keeps every saved count", want: saved},
		{
			name: "every measured zero replaces the saved count",
			measured: DesignFaults{
				FailedWriters: new(0), RestartedWriters: new(0), RefusedHandIns: new(0), SpecRedrafts: new(0),
				ReviewFindings: new(0), ScopeFindings: new(0), WrongClaims: new(0),
			},
			want: DesignFaults{
				FailedWriters: new(0), RestartedWriters: new(0), RefusedHandIns: new(0), SpecRedrafts: new(0),
				ReviewFindings: new(0), ScopeFindings: new(0), WrongClaims: new(0),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.measured.Over(saved); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Over = %+v, want %+v", got, tt.want)
			}
		})
	}
}
