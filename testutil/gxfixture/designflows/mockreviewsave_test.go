package designflows

import (
	"net/url"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire/mockreview"
)

// Large: the save meant to fail could succeed or store an answer; only a started server writes to the seeded store.
func TestMockReviewScenario_ASaveOnMockSaveFailsStoresNothing(t *testing.T) {
	t.Parallel()
	r := start(t, "mock-review")
	defer r.Stop(t)
	web := r.Web(t)
	save := func(epic string) (string, bool) {
		return web.Try(t, "/v1/mock-review/answer",
			mockreview.AnswerRequest{Address: project + ":" + epic, Group: "g1", Choice: mockreview.ChoiceFix})
	}

	// The same save on another epic shows that the request itself is good.
	if data, ok := save("bundle-epic"); !ok {
		t.Fatalf("save on bundle-epic refused: %s", data)
	}
	data, ok := save("mock-save-fails")
	if ok || !strings.HasPrefix(data, "500:") {
		t.Errorf("save on mock-save-fails = %s, want a failed write", data)
	}
	var review mockreview.Review
	web.Get(t, "/v1/mock-review?address="+url.QueryEscape(project+":mock-save-fails"), &review)
	if review.Total != 3 || review.Answered != 0 || review.Groups[0].Answer != nil {
		t.Errorf("after the failed save: %d of %d answered", review.Answered, review.Total)
	}
}
