package server

import (
	"context"
	"time"

	"github.com/elentok/gx/server/broker"
)

// The web refetches the snapshot on every event, so the type only names the cause.
const (
	eventSnapshotBuildChanged = "snapshot-build-changed"
	snapshotBuildPoll         = 250 * time.Millisecond
)

// snapshotBuild is the web build the snapshot reports: Config.SnapshotBuild's
// text, else the real build. Everything else keeps Config.Build.
func snapshotBuild(cfg Config) string {
	if cfg.SnapshotBuild != nil {
		if build := cfg.SnapshotBuild(); build != "" {
			return build
		}
	}
	return cfg.Build
}

// watchSnapshotBuild publishes an event when read's text changes; a nil read
// watches nothing.
func watchSnapshotBuild(ctx context.Context, read func() string, events *broker.Broker) {
	if read == nil {
		return
	}
	tick := time.NewTicker(snapshotBuildPoll)
	defer tick.Stop()
	last := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if build := read(); build != last {
			last = build
			events.Publish(eventSnapshotBuildChanged, "")
		}
	}
}
