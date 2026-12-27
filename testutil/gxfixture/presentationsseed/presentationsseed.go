// Package presentationsseed holds the fixture scenarios that start a server
// with presentations on disk.
package presentationsseed

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/projects/builtin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// epics.png is the screenshot of the design prototype's slides.
//
//go:embed epics.png
var screenshot []byte

const day = 24 * time.Hour

// deck is one presentation to write. The files are written straight to disk:
// `create` refuses the ones that are broken on purpose.
type deck struct {
	project, name, title string
	age                  time.Duration
	// slides gets the saved name of the screenshot when withImage is set.
	slides    func(image string) []slide
	withImage bool
}

func plain(slides ...slide) func(string) []slide {
	return func(string) []slide { return slides }
}

// excerpt is an opening slide followed by slides from to to of the epic deck.
// None of those hold an image.
func excerpt(project, name, title, subtitle string, age time.Duration, from, to int, extra ...slide) deck {
	slides := append([]slide{opening(title, subtitle)}, epicSlides("")[from:to]...)
	return deck{project: project, name: name, title: title, age: age, slides: plain(append(slides, extra...)...)}
}

func five() []deck {
	release := content("How a release goes out",
		column(list("Tag the version", "Build the binaries", "Publish the notes")),
		column(diagram(brokenDiagram)),
	)
	return []deck{
		{project: "gx", name: "epic", title: "How gx builds an epic", age: 2 * time.Hour, slides: epicSlides, withImage: true},
		excerpt("gx", "queue", "The queue, explained", "What runs next, and why", day, 1, 6),
		excerpt("pele", "release", "Releasing Pele 2", "What changes for people who draw diagrams", 3*day, 2, 4, release),
		excerpt(builtin.Scratch, "garden", "Planning a balcony garden", "Herbs, light and water", 5*day, 3, 5),
		excerpt("dotfiles", "onboarding", "Your first week on the team", "Tools, people and habits", 14*day, 1, 4),
	}
}

// roadmap has no title on its third slide, so it cannot be shown at all.
func roadmap() deck {
	return deck{project: "gx", name: "q3-roadmap", title: "Q3 roadmap", age: 4 * day, slides: plain(
		opening("Q3 roadmap", "What comes next"),
		content("Goals", column(list("Ship the Presentations page", "Make the queue faster"))),
		content("", column(text("This slide lost its title."))),
	)}
}

// tour has one part that cannot be shown beside a list, on its second slide.
func tour(name string, part component) deck {
	return deck{project: "gx", name: name, title: "A tour of gx web", age: time.Hour, slides: plain(
		opening("A tour of gx web", "What you can do in the browser"),
		content("Follow the work from any device",
			column(list("See every epic", "Answer an Agent", "Review the changes")),
			column(part),
		),
	)}
}

// older is n presentations, a day apart, all older than the five.
func older(n int) []deck {
	var out []deck
	for i := 1; i <= n; i++ {
		title := fmt.Sprintf("Weekly notes, week %d", i)
		out = append(out, deck{
			project: "gx", name: fmt.Sprintf("weekly-notes-%02d", i), title: title,
			age: time.Duration(14+i) * day, slides: plain(opening(title, "What happened this week")),
		})
	}
	return out
}

// Five is the "presentations" scenario.
func Five() spec.Scenario { return scenario(five()) }

// Damaged is the "presentations-damaged" scenario.
func Damaged() spec.Scenario { return scenario(append(five(), roadmap())) }

// Tour is the "presentations-tour" scenario.
func Tour() spec.Scenario {
	return scenario([]deck{
		tour("missing-image", component{Type: "image", Src: "img-1-00000000.png", Alt: "The Epics page of gx web"}),
		tour("unknown-part", component{Type: "unknown"}),
	})
}

// Many is the "presentations-many" scenario.
func Many() spec.Scenario { return scenario(append(five(), older(58)...)) }

// scenario is the decks beside one epic that is not queued, for the sidebar row.
func scenario(decks []deck) spec.Scenario {
	var projects []string
	for _, d := range decks {
		if !slices.Contains(projects, d.project) {
			projects = append(projects, d.project)
		}
	}
	return spec.Scenario{
		Projects: projects,
		Epics: []spec.Epic{{Project: limitseed.Project, Name: "ready-epic", Tickets: []spec.Ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		Presentations: func(dataDir string, now time.Time) error {
			for _, d := range decks {
				if err := write(dataDir, d, now); err != nil {
					return fmt.Errorf("seed presentation %s:%s: %w", d.project, d.name, err)
				}
			}
			return nil
		},
	}
}

// Seed writes the scenario's presentations, if it has any, under the data dir of
// a server run with env.
func Seed(env []string, sc spec.Scenario, now time.Time) error {
	if sc.Presentations == nil {
		return nil
	}
	dataDir, err := config.DirsFrom(env).DataDir()
	if err != nil {
		return err
	}
	return sc.Presentations(dataDir, now)
}

func write(dataDir string, d deck, now time.Time) error {
	path := presentations.File(dataDir, d.project, d.name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var image string
	if d.withImage {
		res, err := imagestore.Save(filepath.Join(filepath.Dir(path), "images"), screenshot)
		if err != nil {
			return err
		}
		if res.Refused {
			return fmt.Errorf("screenshot: %s", res.Message)
		}
		image = res.Name
	}
	p := presentations.Presentation{Version: 1, Title: d.title, Slides: d.slides(image)}
	for i := range p.Slides {
		s := &p.Slides[i]
		s.ID = fmt.Sprintf("s%d", i+1)
		// The columns are shared between decks, so the ids go on a copy.
		columns := make([][]component, len(s.Columns))
		for j, c := range s.Columns {
			columns[j] = slices.Clone(c)
			for k := range columns[j] {
				columns[j][k].ID = fmt.Sprintf("s%d-%d-%d", i+1, j+1, k+1)
			}
		}
		s.Columns = columns
	}
	data, err := p.Encode()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	at := now.Add(-d.age)
	return os.Chtimes(path, at, at)
}
