package findtext

import (
	"cmp"
	"slices"
	"strings"

	"github.com/elentok/gx/server/sessions/chattext"
	"github.com/elentok/gx/server/sessions/sessmeta"
	"github.com/elentok/gx/server/wire"
	wirefind "github.com/elentok/gx/server/wire/findtext"
)

// conversationFile is one conversation of an item; path is "" when it has no
// file.
type conversationFile struct{ kind, path string }

// chats adds the chats the sidebar shows, one row for each chat identity.
func (f *finder) chats(metas []sessmeta.Meta, place func([]wire.SessionInfo) []wire.SessionPlacement, metaFile func(id string) string) {
	infos := make([]wire.SessionInfo, len(metas))
	for i, m := range metas {
		infos[i] = m.Info()
	}
	shown := map[string]bool{}
	for _, p := range place(infos) {
		shown[p.Session] = p.Kind == wire.PlacementChat
	}
	for _, c := range chattext.Group(metas, f.look.records) {
		own := chattext.Chat{Sessions: slices.DeleteFunc(slices.Clone(c.Sessions), func(m sessmeta.Meta) bool { return !shown[m.ID] })}
		if len(own.Sessions) == 0 {
			continue
		}
		open := own.OpenSession("")
		name := cmp.Or(open.Name, open.Ticket, open.ID)
		details := []string{}
		for _, m := range own.Sessions {
			details = append(details, metaFile(m.ID))
		}
		c.SortHeld()
		files := []conversationFile{}
		for _, r := range c.Held {
			files = append(files, conversationFile{r.Harness, f.look.files.Path(r.Harness, r.ID)})
		}
		row := wirefind.Row{Kind: wirefind.ItemKindChat, Name: name, Project: open.Project, Address: open.ID}
		f.addWith(row, "", details, files)
	}
}

// designFiles are the conversations of the map at address and of its tickets.
// Queue, Fix and Triage agents leave no record under a ticket, so none is here.
func (f *finder) designFiles(address string) []conversationFile {
	files := []conversationFile{}
	for _, r := range f.look.records {
		if r.Ticket == address || strings.HasPrefix(r.Ticket, address+"/") {
			files = append(files, conversationFile{r.Harness, f.look.files.Path(r.Harness, r.ID)})
		}
	}
	return files
}
