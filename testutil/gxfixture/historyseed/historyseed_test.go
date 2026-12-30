package historyseed

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func TestSeed_AgentsImagesSentRows(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	if err := Seed(state, spec.ImagesSentHistory(), imageseed.PNGBase64); err != nil {
		t.Fatal(err)
	}
	items, err := drafthistory.New(state).List(drafthistory.Sent)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, fmt.Sprintf("%q count=%d file=%v dropped=%v", it.Text, it.ImageCount, it.HasFile, it.ImagesDropped))
	}
	want := []string{
		`"Why does the upload fail? See the log." count=4 file=true dropped=false`,
		`"" count=2 file=true dropped=false`,
		`"Compare these traces" count=0 file=true dropped=true`,
		`"" count=1 file=false dropped=false`,
		`"" count=3 file=true dropped=false`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}
