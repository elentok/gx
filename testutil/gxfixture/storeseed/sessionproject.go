package storeseed

import "github.com/elentok/gx/server/sessions"

// ClearSessionProject empties the project of the stored session in dir.
// `gx agents create` refuses a chat with no project, so a chat with none is
// created in a project and cleared once it settles.
func ClearSessionProject(dir string) error {
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		return err
	}
	meta.Project = ""
	return sessions.WriteMeta(dir, meta)
}
