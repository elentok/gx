//go:build !gxfixture

package prflow

import "github.com/elentok/gx/server/wire"

// PollRoutes adds no route in a release build.
func PollRoutes(func() *Watcher) []wire.Route { return nil }
