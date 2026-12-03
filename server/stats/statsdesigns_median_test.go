package stats

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/elentok/gx/server/wire/statsdesigns"
)

// rowMedians names every field by hand, so a new wire field could be left out
// and read as absent. The median of one row is that row, which shows it.
func TestRowMediansCoverEveryField(t *testing.T) {
	var next float64
	var values statsdesigns.StatsDesignValues
	var writer statsdesigns.StatsDesignWriter
	fillDistinct(t, reflect.ValueOf(&values).Elem(), &next)
	fillDistinct(t, reflect.ValueOf(&writer).Elem(), &next)

	gotValues, gotWriter := rowMedians([]statsdesigns.StatsDesignRow{
		{Values: values, Writers: []statsdesigns.StatsDesignWriter{writer}},
	})

	if !reflect.DeepEqual(gotValues, values) {
		t.Errorf("values medians:\n got %s\nwant %s", asJSON(t, gotValues), asJSON(t, values))
	}
	writer.Writer = 0 // absent in the medians
	if !reflect.DeepEqual(gotWriter, writer) {
		t.Errorf("writer medians:\n got %s\nwant %s", asJSON(t, gotWriter), asJSON(t, writer))
	}
}

// fillDistinct gives every *float64 field its own number, so two fields wired
// to each other do not compare equal.
func fillDistinct(t *testing.T, v reflect.Value, next *float64) {
	t.Helper()
	for i := range v.NumField() {
		field := v.Field(i)
		name := v.Type().Name() + "." + v.Type().Field(i).Name
		switch {
		case name == "StatsDesignWriter.Writer":
			field.SetInt(1)
		case field.Type() == reflect.TypeFor[*float64]():
			*next++
			n := *next
			field.Set(reflect.ValueOf(&n))
		case field.Kind() == reflect.Struct:
			fillDistinct(t, field, next)
		default:
			t.Fatalf("%s is a %s: give it a median in rowMedians and a value here", name, field.Type())
		}
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
