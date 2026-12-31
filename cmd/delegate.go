package cmd

import (
	"slices"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/brief"
)

// delegates reports whether args run `gx check`, `gx brief` or
// `gx tickets mock check|repair` work that belongs to the build of the gx
// checkout the caller is in. It parses flags on root's
// commands, so root must not be the tree that runs args afterwards.
func delegates(root *cobra.Command, args []string) bool {
	target, rest, err := root.Find(args)
	if err != nil || target == root {
		return false
	}
	top := target
	for top.Parent() != root {
		top = top.Parent()
	}
	switch top.Name() {
	case "check":
		return !asksForHelp(target, rest)
	case "brief":
		return briefDelegates(top, target, args[slices.Index(args, "brief")+1:], rest)
	case "tickets":
		switch target.CommandPath() {
		case "gx tickets mock check", "gx tickets mock repair":
			return !asksForHelp(target, rest)
		}
	}
	return false
}

// briefDelegates decides for `gx brief`. args follow "brief"; rest is what Find
// left for target.
func briefDelegates(briefCmd, target *cobra.Command, args, rest []string) bool {
	_, tool := brief.SplitCDir(args)
	// No tool: help, or the usage error of a -C with nothing after it.
	if len(tool) == 0 || slices.Equal(tool, []string{"-C"}) {
		return false
	}
	switch tool[0] {
	// conflicts needs no build, and must work in a half-merged checkout.
	case "-h", "--help", "conflicts":
		return false
	}
	direct := target != briefCmd && len(tool) == len(args)
	return !direct || !asksForHelp(target, rest)
}

// asksForHelp is whether cobra would answer c's args with its help text. A flag
// this gx does not know may exist in the checkout's build, so it is not help.
func asksForHelp(c *cobra.Command, args []string) bool {
	c.InitDefaultHelpFlag()
	if err := c.ParseFlags(args); err != nil {
		return false
	}
	help, err := c.Flags().GetBool("help")
	return err == nil && help
}
