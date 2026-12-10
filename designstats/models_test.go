package designstats

import (
	"maps"
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func TestAddResponseSplitsCostByModel(t *testing.T) {
	var s schema.DesignStepStat
	addResponse(&s, response{model: "opus", cost: 2})
	addResponse(&s, response{model: "haiku", cost: 1})
	addResponse(&s, response{model: "opus", cost: 3})
	if want := (schema.ModelCosts{"opus": 5, "haiku": 1}); s.Cost != 6 || !maps.Equal(s.Models, want) {
		t.Errorf("cost = %v, models = %v, want 6 and %v", s.Cost, s.Models, want)
	}
}
