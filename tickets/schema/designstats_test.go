package schema

import (
	"reflect"
	"testing"
)

func TestDesignStepStatsOver_KeepsWhatWasNotMeasured(t *testing.T) {
	t.Parallel()
	seconds := 10
	saved := DesignStepStats{
		Spec:   &DesignStepStat{Seconds: &seconds, Cost: 9, Tokens: 9},
		Review: &DesignStepStat{Cost: 3, Tokens: 3},
	}
	got := DesignStepStats{Spec: &DesignStepStat{Cost: 1, Tokens: 2}}.Over(saved)
	want := DesignStepStats{
		Spec:   &DesignStepStat{Seconds: &seconds, Cost: 1, Tokens: 2},
		Review: saved.Review,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Over = spec %+v review %+v, want spec %+v review %+v", got.Spec, got.Review, want.Spec, want.Review)
	}
}
