// Package serverapi holds the `gx server` verbs that only call the server's
// API: reads, queue and ticket writes, web login admin and the repair verbs.
// They need wire types and apiclient, never the runtime server package.
package serverapi

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/serverapi/devbuild"
	"github.com/elentok/gx/cmd/serverapi/epicverbs"
	"github.com/elentok/gx/cmd/serverapi/judgeverbs"
	"github.com/elentok/gx/cmd/serverapi/oneoff"
	"github.com/elentok/gx/cmd/serverapi/presentations"
	"github.com/elentok/gx/cmd/serverapi/webadmin"
)

// Deps is what the API verbs need: the shared env and whether stdin is a
// terminal (the web password prompt reads it).
type Deps struct {
	cmdbase.Env
	StdinIsTerminal func() bool
}

// Commands returns the children of `gx server` that are API verbs. Root's
// server command registers them next to the process-control verbs.
func Commands(d Deps) []*cobra.Command {
	web := webadmin.Commands(webadmin.Deps{Env: d.Env, StdinIsTerminal: d.StdinIsTerminal})
	return append(web,
		newServerSnapshotCmd(d), newServerEventsCmd(d), newServerLocksCmd(d), newServerTicketsCmd(d),
		epicverbs.NewCmd(d.Env), newServerBacklogCmd(d), newServerInitiativesCmd(d), newServerInitiativeCmd(d), newServerStatsCmd(d), newServerDiffFilesCmd(d), newServerDiffPatchCmd(d), newServerDiffCommitsCmd(d), newServerDiffBlobCmd(d), newServerDiffWorktreeCmd(d), newServerDiffCommentsCmd(d), newServerTipsCmd(d), newServerIterationsCmd(d), newServerAgentsCmd(d),
		newServerQueueCmd(d), oneoff.NewCmd(d.Env), oneoff.NewListCmd(d.Env), presentations.NewCmd(d.Env), newServerFollowUpsCmd(d), newServerReloadConfigCmd(d), newServerConfigStatusCmd(d),
		newServerChecksCmd(d), newServerChecksSaveCmd(d), newServerDefaultHarnessCmd(d), newServerDefaultHarnessSetCmd(d), newServerSettingsCmd(d), newServerSettingsSetCmd(d),
		newServerCleanupCmd(d), newServerCleanupRemoveCmd(d), newServerCleanupRemoveUnmergedCmd(d), newServerCleanupArchiveCmd(d), newServerCleanupAddReviewCmd(d), newServerCleanupAgentCmd(d), newServerCleanupAdviseCmd(d), newServerCleanupDeleteCmd(d), newServerDiskCmd(d), newServerHealthCmd(d), newServerRestartCheckCmd(d), newServerRestartBlockersCmd(d), newServerRestartNowCmd(d),
		newServerCPUSpikeCmd(d),
		newServerWorkspacesCmd(d),
		newServerHoldCmd(d),
		newServerUnholdCmd(d),
		newServerFilesRootsCmd(d),
		devbuild.NewCmd(d.Env),
		judgeverbs.NewCmd(d.Env),
	)
}
