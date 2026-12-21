package wire

import (
	"time"

	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/server/wire/migrationstate"
	"github.com/elentok/gx/tickets/schema"
)

// TicketInfo is one ticket in the snapshot. Markdown stays the truth: this is
// a read-only projection rebuilt from the store scan.
type TicketInfo struct {
	Address string `json:"address"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	// RenderedStatus is tickets.Epic.RenderedStatus's word (blocked,
	// waiting-for-children, ...): the one status every client shows.
	RenderedStatus string   `json:"rendered_status"`
	Type           string   `json:"type"`
	BlockedBy      []string `json:"blocked_by,omitempty"`
	// Parent is the address of the ticket this one was forked from.
	Parent string `json:"parent,omitempty"`
	// File is the ticket's markdown path, for clients that edit content or
	// set a plain status directly (those are direct writes, not server ones).
	File string `json:"file,omitempty"`
	// ClaimedAt is when the server launched the claimed ticket's iteration;
	// filled in by the snapshot handler, zero while the ticket is not running.
	ClaimedAt time.Time `json:"claimed_at,omitzero"`
	// LaunchStep is the launch step of the claimed ticket's run; zero once the
	// launch ended.
	LaunchStep LaunchStep `json:"launch_step,omitzero"`
	// Recovery is RecoveryPending or RecoveryEscalated for a paused ticket that
	// recovery is working on or gave up on; filled in by the snapshot handler.
	Recovery string `json:"recovery,omitempty"`
	// The merging-time metrics the Queue header and the preview sum up; zero
	// until the ticket merges.
	ActualContextWindow   int     `json:"actual_context_window,omitempty"`
	ExpectedContextWindow int     `json:"expected_context_window,omitempty"`
	ElapsedTime           int     `json:"elapsed_time,omitempty"`
	ActualCost            float64 `json:"actual_cost,omitempty"`
	HadCodex              bool    `json:"had_codex,omitempty"`
	Compactions           int     `json:"compactions,omitempty"`

	// HarnessLabel is filled by the snapshot handler for open, blocked and claimed tickets.
	HarnessLabel `tstype:",extends"`
	Category     string    `json:"category,omitempty"`
	ExportedAt   time.Time `json:"exported_at,omitzero"`
	// Mutes is what the Context menu's "Unmute & Reopen" keys off.
	Mutes []schema.MuteRecord `json:"mutes,omitempty"`

	// EpicMergedAt is the ticket's epic's merged_at. It rides on every ticket
	// rather than in a separate epic list so a stamp reaches clients through
	// the same ticket-changed events as any other edit.
	EpicMergedAt time.Time `json:"epic_merged_at,omitzero"`
	// EpicIsMap is set on a wayfinder map epic's tickets, riding along like
	// EpicMergedAt.
	EpicIsMap bool `json:"epic_is_map,omitempty"`
	// EpicStatus is the epic's ticket.md status, riding along likewise.
	EpicStatus string `json:"epic_status,omitempty"`
	// EpicMergeTarget is the branch an epic merge merges on; filled in by the
	// snapshot handler, empty when the project has no repo or trunk.
	EpicMergeTarget string `json:"epic_merge_target,omitempty"`
}

// Snapshot is the /v1/snapshot payload: tickets sorted by address (so each
// epic's fork tree reads top-down via Parent) and the sequence number of the
// index state they were read at.
type Snapshot struct {
	Seq uint64 `json:"seq"`
	// Build is the server's own version, filled in by the handler. Empty from a
	// server that predates it.
	Build string `json:"build,omitempty"`
	// Instance is new on every server start; a restart is done when it changes.
	// Filled in by the handler.
	Instance string `json:"instance,omitempty"`
	// MigrationFailures are the saved failed migrations; filled in by the
	// handler, so a change to the record shows without a restart.
	MigrationFailures []migrationstate.MigrationFailure `json:"migration_failures,omitempty"`
	// Migrating is set until the start-up migration run ends; filled in by the handler.
	Migrating bool `json:"migrating,omitempty"`
	// MigrationProgress is nil between projects and before the first step is
	// known; filled in by the handler.
	MigrationProgress *migrationstate.MigrationProgress `json:"migration_progress,omitempty"`
	// Budget is today's spend, filled in by the handler.
	Budget BudgetStatus `json:"budget"`
	// ExtraUsage is set while the account auto-purchases extra usage, so the
	// enqueue confirm can warn; filled in by the handler.
	ExtraUsage bool `json:"extra_usage,omitempty"`
	// Disks lists the disks under the warn threshold; filled in by the handler.
	Disks []DiskStatus `json:"disks,omitempty"`
	// ClaudeLogin is absent while gx watches no login; filled in by the handler.
	ClaudeLogin *claudelogin.ClaudeLogin `json:"claude_login,omitempty"`
	// Health is the CPU, memory and disk meters; filled in by the handler.
	Health  Health       `json:"health"`
	Tickets []TicketInfo `json:"tickets"`
	// Pending is every queue entry with its explain verdict, so a client never
	// asks per row. Filled in by the handler.
	Pending []PendingRow `json:"pending"`
	// Mode is QueueModeRunning or QueueModePaused; filled in by the handler.
	// Empty from a server that predates it.
	Mode QueueMode `json:"mode,omitempty"`
	// AFK is set while AFK mode sends session banners to chat too; filled in by
	// the handler.
	AFK bool `json:"afk,omitempty"`
	// Rest is the Rest engine's status; filled in by the handler. A pointer so
	// a client built before it, or a canned snapshot, may leave it out.
	Rest *RestStatus `json:"rest,omitempty"`
	// ViEscape is config server.web.vi-escape, the key sequence that leaves
	// insert mode in vi editors; filled in by the handler. Empty means off.
	ViEscape string `json:"vi_escape,omitempty"`
	// LeaderKeyMac and LeaderKey are config server.web.leader-key-mac and
	// server.web.leader-key, the chord Leader keys per platform; filled in by
	// the handler. Empty means chords are off.
	LeaderKeyMac string `json:"leader_key_mac,omitempty"`
	LeaderKey    string `json:"leader_key,omitempty"`
	// Home is the server's home directory, so the web UI can show it as "~";
	// filled in by the handler. Empty when unknown.
	Home string `json:"home,omitempty"`
	// Dev is the Dev mode block; filled in by the handler.
	Dev DevStatus `json:"dev"`
	// Workspaces are the ordered workspaces; filled in by the handler.
	Workspaces []Workspace `json:"workspaces,omitempty"`
	// NeedsYouTotal counts every Needs-you card, One-off cards included; filled in
	// by the handler.
	NeedsYouTotal int `json:"needs_you_total,omitempty"`
	// Badge is the app icon badge count (Actionable sessions plus Paused
	// tickets); filled in by the handler.
	Badge int `json:"badge,omitempty"`
	// Held are the held Design and epic keys; filled in by the handler.
	Held []string `json:"held,omitempty"`
	// Placements say where each session sits, keyed by session id; filled in by
	// the handler.
	Placements []SessionPlacement `json:"placements,omitempty"`
	// DesignDrafts are the draft rows; filled in by the handler.
	DesignDrafts []DesignDraftRow `json:"design_drafts,omitempty"`
	// UnfinishedPromotes are ordered by address; filled in by the handler.
	UnfinishedPromotes []initiative.UnfinishedPromote `json:"unfinished_promotes,omitempty"`
	// ChatDrafts are the chat draft rows; filled in by the handler.
	ChatDrafts []ChatDraftRow `json:"chat_drafts,omitempty"`
	// SkillsInstallProblem is why the skill install `gx server start` ran
	// last did not finish; empty when it did. Filled in by the handler.
	SkillsInstallProblem string `json:"skills_install_problem,omitempty"`
	// NodeMissing is set while node is not on the server's PATH, so web
	// dependency installs fail; filled in by the handler.
	NodeMissing bool `json:"node_missing,omitempty"`
	// Sessions are the interactive sessions, oldest first; filled in by the
	// handler.
	Sessions []SessionInfo `json:"sessions"`
	// Epics summarizes every epic holding a queue item; filled in by the handler.
	Epics []EpicSummary `json:"epics"`
	// RecentlyFinished is the last completed loop epics, newest first; filled in
	// by the handler.
	RecentlyFinished []FinishedEpic `json:"recently_finished"`
}

// FinishedEpic is one entry of the snapshot's Recently finished list.
type FinishedEpic struct {
	Address     string    `json:"address"`
	Name        string    `json:"name"`
	Project     string    `json:"project"`
	Done        int       `json:"done"`
	Total       int       `json:"total"`
	CompletedAt time.Time `json:"completed_at"`
	// OneOff marks a ticket entry: Address is the ticket's, Done and Total are 0.
	OneOff bool `json:"one_off"`
}
