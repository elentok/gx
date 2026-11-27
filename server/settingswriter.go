package server

import (
	"github.com/elentok/gx/config/registry"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/settingsapi"
	"github.com/elentok/gx/tickets"
)

// newSettingsWriter is the writer over the global config file and the
// projects the registry lists. A project write drops cache's snapshot.
func newSettingsWriter(configPath string, reg *projects.Registry, cache *tickets.ProjectCache) *settingsapi.Writer {
	return &settingsapi.Writer{Registry: registry.Default(), GlobalPath: configPath, ProjectDir: reg.Dir, ProjectWritten: cache.Invalidate}
}
