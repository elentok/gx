package presentationlist

import (
	"cmp"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/elentok/gx/presentations"
	wirelist "github.com/elentok/gx/server/wire/presentationlist"
)

// List returns the presentations of every live project that q selects, read from
// the docs folder now. A project that cannot be read is logged and left out.
func List(storePath, dataDir string, q wirelist.ListQuery, log *slog.Logger) (wirelist.PresentationList, error) {
	out := wirelist.PresentationList{Presentations: []wirelist.PresentationRow{}}
	folders, err := presentations.Folders(storePath, dataDir, func(project string, err error) error {
		log.Warn("presentations list: read project", "project", project, "err", err)
		return nil
	})
	if err != nil {
		return out, err
	}
	search := strings.ToLower(q.Search)
	for _, f := range folders {
		if row, texts, ok := read(f); ok && slices.ContainsFunc(texts, func(t string) bool {
			return strings.Contains(strings.ToLower(t), search)
		}) {
			out.Presentations = append(out.Presentations, row)
		}
	}
	slices.SortFunc(out.Presentations, func(a, b wirelist.PresentationRow) int {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.Address, b.Address))
	})
	out.Total = len(out.Presentations)
	out.Presentations = out.Presentations[:min(out.Total, cmp.Or(q.Limit, wirelist.DefaultListLimit))]
	return out, nil
}

// read returns the row of the presentation in f and the texts a search looks in.
// ok is false when f holds no presentation.
func read(f presentations.Folder) (row wirelist.PresentationRow, texts []string, ok bool) {
	shown, err := presentations.ReadShown(f.Path, f.Name)
	if errors.Is(err, presentations.ErrNoPresentation) {
		return row, nil, false
	}
	row = wirelist.PresentationRow{
		Address: f.Project + ":" + f.Name, Project: f.Project, Name: f.Name,
		Title: shown.Title, UpdatedAt: shown.UpdatedAt,
		Unreadable: err != nil || shown.Reason != "",
	}
	if row.Unreadable {
		return row, []string{f.Name, f.Project}, true
	}
	row.SlideCount, row.FirstSlide = len(shown.Slides), &shown.Slides[0]
	texts = []string{row.Title, f.Project}
	for _, s := range shown.Slides {
		texts = append(texts, strings.Join(presentations.Words(s), " "))
	}
	return row, texts, true
}
