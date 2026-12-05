package promoter

// The map rules the Design code and a promote share. They live here as the
// Design code imports this package.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// UnchartedMap reports whether e is a map with no Destination and no tickets.
// It makes no live session check: a promote stops the session itself.
func UnchartedMap(e tickets.Epic) bool {
	return e.IsMap && schema.Section(e.Body, "Destination") == "" && len(e.Tickets) == 0
}

// SplitEpicAddr parses "project:epic", refusing anything else.
func SplitEpicAddr(addr string) (project, epic string, refused *wire.SessionResult) {
	project, epic, ok := strings.Cut(addr, ":")
	if !ok || project == "" || epic == "" || strings.Contains(epic, "/") {
		res := sessions.Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("%q is not an epic address (want project:epic)", addr))
		return "", "", &res
	}
	return project, epic, nil
}

// MapEpicDir returns the project dir of a map epic, or the refusal reason and
// message when the project or epic is unknown or the epic is not a map.
func MapEpicDir(reg *projects.Registry, project, epic string) (dir, reason, msg string) {
	dir, err := reg.Dir(project)
	if err != nil {
		return "", wire.ReasonDesignUnknownEpic, err.Error()
	}
	epicDir := filepath.Join(dir, epic)
	if fi, err := os.Stat(epicDir); err != nil || !fi.IsDir() {
		return "", wire.ReasonDesignUnknownEpic, fmt.Sprintf("no epic %s:%s", project, epic)
	}
	if !tickets.IsMapEpic(epicDir) {
		return "", wire.ReasonDesignNotMapEpic, fmt.Sprintf("%s:%s is not a map epic", project, epic)
	}
	return dir, "", ""
}
