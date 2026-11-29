package webflows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func TestMapPageScenario(t *testing.T) {
	t.Parallel()
	r := start(t, "map-page")
	defer r.Stop(t)
	get := func(v any, args ...string) {
		t.Helper()
		if err := json.Unmarshal([]byte(r.Gx(t, append(args, "--json")...)), v); err != nil {
			t.Fatal(err)
		}
	}
	store := filepath.Join(r.Root(), "data", "gx", "tickets", "demo")
	headings := []string{"Initial prompt", "Destination", "Notes", "Decisions so far",
		"Not yet specified", "Out of scope", "Forked out"}
	longLink := regexp.MustCompile(`\]\(demo:([\w-]+)/(\d+)\)`)
	fileLink := regexp.MustCompile(`\]\((issues/[\w-]+\.md)\)`)

	for _, c := range []struct{ verb, name, dir string }{
		{"detail", spec.MapPageLive, filepath.Join(store, spec.MapPageLive)},
		{"archived-detail", spec.MapPageArchived, filepath.Join(store, ".archive", spec.MapPageArchived)},
	} {
		var d wire.EpicDetail
		get(&d, "server", "epics", c.verb, "demo:"+c.name)
		var got []string
		body := ""
		for _, s := range d.Sections {
			got = append(got, s.Heading)
			body += s.Markdown + "\n"
		}
		if !slices.Equal(got, headings) {
			t.Errorf("%s sections = %q, want %q", c.name, got, headings)
		}

		long, file := longLink.FindStringSubmatch(body), fileLink.FindStringSubmatch(body)
		if long == nil || file == nil || !strings.Contains(body, "](https://") {
			t.Fatalf("%s: a link form is missing in:\n%s", c.name, body)
		}
		matches, err := filepath.Glob(filepath.Join(c.dir, "issues", long[2]+"-*.md"))
		if err != nil || long[1] != c.name || len(matches) != 1 {
			t.Errorf("%s: link %s matches %q (err %v), want one of its own tickets", c.name, long[0], matches, err)
		}
		if _, err := os.Stat(filepath.Join(c.dir, file[1])); err != nil {
			t.Errorf("%s: relative link: %v", c.name, err)
		}

		var images []wire.SessionImageResult
		get(&images, "designs", "images", "list", "demo:"+c.name)
		if len(images) != spec.MapPageImages {
			t.Errorf("%s images = %d, want %d", c.name, len(images), spec.MapPageImages)
		}
		for _, im := range images {
			if path := filepath.Join(c.dir, "images", im.Name); !strings.Contains(body, "\n"+path+"\n") {
				t.Errorf("%s: the Images list lacks %s", c.name, path)
			}
		}
	}

	for addr, want := range map[string]*wire.MapRef{
		spec.MapPageLive + "-impl":     {Address: "demo:" + spec.MapPageLive},
		spec.MapPageArchived + "-impl": {Address: "demo:" + spec.MapPageArchived, Archived: true},
		spec.MapPageNoImpl:             {Address: "demo:" + spec.MapPageNoImpl},
		spec.MapPageNoMap:              nil,
	} {
		verb := "detail"
		if want != nil && want.Archived {
			verb = "archived-detail"
		}
		var d wire.EpicDetail
		get(&d, "server", "epics", verb, "demo:"+addr)
		if (d.Map == nil) != (want == nil) || (want != nil && *d.Map != *want) {
			t.Errorf("%s map = %+v, want %+v", addr, d.Map, want)
		}
		if addr == spec.MapPageNoImpl && d.ImplAddress != "" {
			t.Errorf("%s impl = %q, want none", addr, d.ImplAddress)
		}
	}
}
