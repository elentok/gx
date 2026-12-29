package designflows

import (
	"image/png"
	"net/url"
	"slices"
	"testing"

	"github.com/elentok/gx/server/wire/mockreview"
)

// Large: the server could read the seeded review back without pictures, repairs or open differences;
// only a started server serves them.
func TestMockReviewScenario_BundleEpicReadsBack(t *testing.T) {
	t.Parallel()
	r := start(t, "mock-review")
	defer r.Stop(t)
	web := r.Web(t)
	client := r.WebClient(t, true)
	page, err := url.Parse(r.WebURL)
	if err != nil {
		t.Fatal(err)
	}

	var review mockreview.Review
	web.Get(t, "/v1/mock-review?address="+url.QueryEscape(project+":bundle-epic"), &review)

	// picture reads one picture and checks it against the size the review gave.
	picture := func(want mockreview.Picture) {
		t.Helper()
		resp, err := client.Get(page.Scheme + "://" + page.Host + want.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		cfg, err := png.DecodeConfig(resp.Body)
		if err != nil || want.Width == 0 || cfg.Width != want.Width || cfg.Height != want.Height {
			t.Errorf("%s: picture is %dx%d, %v, want %dx%d", want.URL, cfg.Width, cfg.Height, err, want.Width, want.Height)
		}
	}
	var titles []string
	for _, g := range review.Groups {
		titles = append(titles, g.Title)
		if g.Reason == "" || g.Recommendation == "" || len(g.Screens) != 2 {
			t.Errorf("group %q: reason %q, recommendation %q, %d screens", g.Title, g.Reason, g.Recommendation, len(g.Screens))
		}
		for _, s := range g.Screens {
			if s.Mock == nil || s.Built == nil {
				t.Errorf("group %q width %s has no picture", g.Title, s.Width)
				continue
			}
			picture(*s.Mock)
			picture(*s.Built)
		}
	}
	if len(titles) != 3 || titles[0] != buttonsTitle || titles[1] != cardTitle || titles[2] != switcherTitle {
		t.Errorf("group titles = %q", titles)
	}
	if len(review.Repairs) != 1 || review.Repairs[0].Title != widerTitle {
		t.Fatalf("repairs = %+v", review.Repairs)
	}
	picture(review.Repairs[0].Before)
	picture(review.Repairs[0].After)

	var open mockreview.Review
	web.Get(t, "/v1/mock-review?address="+url.QueryEscape(project+":mock-open"), &open)
	var got []string
	for _, s := range open.Open {
		for _, d := range s.Differences {
			got = append(got, s.State+" "+s.Width+" "+d.Part+" "+d.Property)
		}
	}
	slices.Sort(got)
	want := []string{"is-out-card 1280 out-card height", "is-out-card 390 out-card height"}
	if !slices.Equal(got, want) {
		t.Errorf("mock-open: open differences = %q, want %q", got, want)
	}
}
