// Package mapepics answers what the sessions need to know about the map epic
// behind a ticket address, and claims the map ticket a Design's run resolves.
package mapepics

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// MapEpics resolves ticket addresses to their map epics.
type MapEpics struct {
	Projects *projects.Registry
	// OnDesignStart is told the `project:epic` key of a Design whenever one of
	// its sessions starts or resumes (a held Design un-holds). Nil is a no-op.
	OnDesignStart func(key string)
}

// DesignStarted reports a Design session start to OnDesignStart.
func (me *MapEpics) DesignStarted(ticket string) {
	if me.OnDesignStart == nil {
		return
	}
	epic, _, _ := strings.Cut(ticket, "/")
	me.OnDesignStart(epic)
}

// StampDesignStart records the first design session on the map epic behind
// address. The stamp is write-once, so every later session leaves it.
func (me *MapEpics) StampDesignStart(address string, now time.Time) error {
	epicDir, ok, err := me.epicDir(address)
	if err != nil || !ok {
		return err
	}
	return epicstamp.StampEpicDesignStarted(epicDir, now)
}

// epicDir resolves address ("project:epic" or "project:epic/NN") to its epic
// directory; ok is false when the address names no epic.
func (me *MapEpics) epicDir(address string) (dir string, ok bool, err error) {
	project, rest, found := strings.Cut(address, ":")
	epic, _, _ := strings.Cut(rest, "/")
	if !found || epic == "" {
		return "", false, nil
	}
	projectDir, err := me.Projects.Dir(project)
	if err != nil {
		return "", false, err
	}
	return filepath.Join(projectDir, epic), true, nil
}

// DesignLaunchTier is the tier of a design-launched session on the map behind
// address: strongest while charting or while the destination is unconfirmed,
// worker at every later step. An unreadable map charts.
func (me *MapEpics) DesignLaunchTier(address string) agent.Tier {
	dir, ok, err := me.epicDir(address)
	if err != nil || !ok {
		return agent.TierStrongest
	}
	m := tickets.LoadEpicTicketMD(dir)
	if m.DestinationUnconfirmed || m.DesignStep == "" || m.DesignStep == string(tickets.StepChart) {
		return agent.TierStrongest
	}
	return agent.TierWorker
}

// OnMapEpic reports whether address ("project:epic" or "project:epic/NN")
// is on a map epic; an unknown project or epic is not.
func (me *MapEpics) OnMapEpic(address string) bool {
	dir, ok, err := me.epicDir(address)
	return err == nil && ok && tickets.IsMapEpic(dir)
}
