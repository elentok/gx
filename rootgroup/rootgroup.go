// Package rootgroup assigns a Claude root conversation its Agent group. The
// ledger rebuild and ongoing collection share it, so both get the same answer
// from the same launch and transcript inputs.
package rootgroup

import (
	"path/filepath"
	"strings"

	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tokenledger"
)

// Source says what decided a root's group.
type Source string

const (
	// SourceLaunch is exact launch evidence tied to the native conversation ID.
	SourceLaunch Source = "launch"
	// SourceOpening is a recognized opening.
	SourceOpening Source = "opening"
	// SourceScope is an ordinary CLI opening in the measured Interactive scope.
	SourceScope Source = "scope"
	// SourceNone leaves the root unresolved; its group is Other.
	SourceNone Source = ""
)

// Opening is the first meaningful user record of a root.
type Opening struct {
	// Found is false when the root has no meaningful opening.
	Found bool
	// Command is the skill or command the opening invokes (a known command tag
	// or a literal slash command at its start), without the slash. "" for
	// ordinary text.
	Command string
	// Text is the opening's text, for the Judge signature and for evidence.
	Text string
	// Cwd is the directory the root ran in, "" when unrecorded.
	Cwd string
	// Entrypoint is how Claude was started, as the first record names it
	// ("cli", "sdk-cli", ...). "" when unrecorded.
	Entrypoint string
}

// Input is everything Classify reads.
type Input struct {
	// Launch is the group gx recorded for exactly this native conversation, ""
	// when gx recorded none.
	Launch  string
	Opening Opening
	// Home is the measured scope for Interactive.
	Home string
}

// Result is a root's group and what supports it.
type Result struct {
	Group  string
	Source Source
	// Evidence is what an Other reason assignment reads for an unresolved root.
	Evidence Evidence
}

// Evidence is the opening facts of an unresolved root.
type Evidence struct {
	HasOpening      bool
	Command         string
	Cwd             string
	InHome          bool
	InQueueWorktree bool
	// SDK is true when the root was started through the SDK.
	SDK bool
}

// openings is the spec's recognized openings table.
var openings = map[string]string{
	"gx-code-review":               tokenledger.GroupCodeReview,
	"gx-design":                    tokenledger.GroupDesign,
	"gx-start-design":              tokenledger.GroupDesign,
	"gx-evolve":                    tokenledger.GroupEvolve,
	"gx-initiative":                tokenledger.GroupInitiative,
	"gx-investigate":               tokenledger.GroupInvestigate,
	"gx-merge":                     tokenledger.GroupMerge,
	"gx-mock-review":               tokenledger.GroupCodeReview,
	"gx-resolving-merge-conflicts": tokenledger.GroupMerge,
	"gx-one-off":                   tokenledger.GroupOneOff,
	"gx-ci-fix":                    tokenledger.GroupQueueCIFix,
	"gx-implement":                 tokenledger.GroupQueueImplement,
	"gx-pr-text":                   tokenledger.GroupQueuePRText,
	"gx-verify-epic":               tokenledger.GroupQueueVerify,
	"newsletter":                   tokenledger.GroupScheduledSkill,
	"gx-triage-follow-ups":         tokenledger.GroupTriage,
	"gx-triage":                    tokenledger.GroupTriage,
}

// Classify gives a root one group. Exact launch evidence wins over a
// recognized opening, which wins over the Interactive scope. A root none of
// them settles is Other, with its evidence.
func Classify(in Input) Result {
	if in.Launch != "" {
		return Result{Group: in.Launch, Source: SourceLaunch}
	}
	op := in.Opening
	if g := openingGroup(op); g != "" {
		return Result{Group: g, Source: SourceOpening}
	}
	ev := Evidence{
		HasOpening:      op.Found,
		Command:         op.Command,
		Cwd:             op.Cwd,
		InHome:          inHome(in.Home, op.Cwd),
		InQueueWorktree: InQueueWorktree(op.Cwd),
		SDK:             strings.HasPrefix(op.Entrypoint, "sdk"),
	}
	if op.Found && ev.InHome && !ev.InQueueWorktree && !ev.SDK {
		return Result{Group: tokenledger.GroupChat, Source: SourceScope, Evidence: ev}
	}
	return Result{Group: tokenledger.GroupOther, Source: SourceNone, Evidence: ev}
}

func openingGroup(op Opening) string {
	if !op.Found {
		return ""
	}
	if op.Command != "" {
		return openings[op.Command]
	}
	if strings.HasPrefix(strings.TrimSpace(op.Text), skills.JudgeSignature) {
		return tokenledger.GroupJudge
	}
	return ""
}

// LaunchGroup is the group of a ticket type's exact launch, "" when the type
// does not fix one (the caller then uses the ticket's epic).
func LaunchGroup(t schema.TicketType) string {
	switch t {
	case schema.TypeJudge:
		return tokenledger.GroupJudge
	case schema.TypeConflictResolution, schema.TypeMerge:
		return tokenledger.GroupMerge
	case schema.TypeCodeReview, schema.TypeMockReview:
		return tokenledger.GroupCodeReview
	case schema.TypeVerify:
		return tokenledger.GroupQueueVerify
	case schema.TypeCIFix:
		return tokenledger.GroupQueueCIFix
	case schema.TypePRText:
		return tokenledger.GroupQueuePRText
	case schema.TypeEvolve:
		return tokenledger.GroupEvolve
	case schema.TypeInvestigate:
		return tokenledger.GroupInvestigate
	}
	return ""
}

func inHome(home, cwd string) bool {
	if home == "" || cwd == "" {
		return false
	}
	rel, err := filepath.Rel(home, cwd)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// InQueueWorktree reports whether cwd is a ralph-loop queue worktree: a
// directory named <epic>-item-<id> or one under a project's .worktrees.
func InQueueWorktree(cwd string) bool {
	for part := range strings.SplitSeq(filepath.ToSlash(cwd), "/") {
		if part == ".worktrees" || strings.Contains(part, "-item-") {
			return true
		}
	}
	return false
}
