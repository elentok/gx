package rowactions

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/wire"

	tea "charm.land/bubbletea/v2"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/ui/contextmenu"
	"github.com/elentok/gx/ui/notify"
	"github.com/elentok/gx/ui/tickets/preview"
	"github.com/elentok/gx/ui/tickets/tabapi"
)

// EpicPickMsg carries an epic Context menu pick back to Update. Status is
// set for a Status pick.
type EpicPickMsg struct {
	Target TicketTarget
	Action string
	Status schema.Status
}

const (
	ticketsNotDone        = "tickets not done"
	alreadyMerged         = "already merged"
	nothingToQueue        = "nothing to queue"
	followUpsNotQueueable = "follow-ups are not schedulable work"
	actionQueueEpic       = "queue-epic"
	actionEditEpic        = "edit-epic"
	actionYankEpic        = "yank-epic"
)

var epicDirectStatuses = []schema.Status{schema.StatusDraft, schema.StatusOpen}

// epicMenuInput is what epicMenuItems reads from an epic row.
type epicMenuInput struct {
	epic tickets.Epic
	// branch is the branch the epic merges into; "" when unknown.
	branch string
	// queueable is whether Add epic to queue has anything to send.
	queueable    bool
	serverReason string
	archived     bool
	// session is the design session Go to design session… opens; "" offers none.
	session string
	// actions are the verbs of the epic's blocked merge, from its server
	// summary; empty when the merge is not blocked.
	actions []string
}

// epicMenuItems lists every action for an epic, in the shape of
// ticketMenuItems: an action that applies is Suggested, one that doesn't is
// dim with the reason.
func epicMenuItems(in epicMenuInput) []contextmenu.Item[TicketTarget] {
	item := func(label, key string, group contextmenu.Group, disabled string, msg EpicPickMsg) contextmenu.Item[TicketTarget] {
		return contextmenu.Item[TicketTarget]{
			Label: label, Key: key, Group: group, Disabled: disabled,
			Run: func(t TicketTarget) tea.Cmd {
				msg := msg
				msg.Target = t
				return func() tea.Msg { return msg }
			},
		}
	}
	pick := func(label, key, action string, group contextmenu.Group, disabled string) contextmenu.Item[TicketTarget] {
		return item(label, key, group, disabled, EpicPickMsg{Action: action})
	}
	epic := in.epic

	var items []contextmenu.Item[TicketTarget]
	if epic.IsMap {
		if in.session != "" {
			items = append(items, GoToSessionItem(in.session))
		}
		items = append(items, pick(StartSessionLabel, "", ActionStartSession, contextmenu.Suggested, ""))
	}
	mergeWhy := firstReason(reasonIf(!epic.AllDone(), ticketsNotDone), reasonIf(!epic.MergedAt.IsZero(), alreadyMerged))
	mergeGroup := contextmenu.Server
	if mergeWhy == "" {
		mergeGroup = contextmenu.Suggested
	}
	mergeLabel := "Merge"
	if in.branch != "" {
		mergeLabel += " into " + in.branch
	}
	mergeItem := pick(mergeLabel, "", ActionMerge, mergeGroup, firstReason(in.serverReason, mergeWhy))
	if len(in.actions) == 0 {
		items = append(items, mergeItem)
	}
	// A blocked merge offers the verbs of its pause in place of plain Merge. The
	// server only sends them for a finished epic, so unfinished tickets in the
	// row (it may lag) don't dim them.
	blockedWhy := firstReason(in.serverReason, reasonIf(!epic.MergedAt.IsZero(), alreadyMerged))
	if len(in.actions) > 0 {
		mergeItem.Disabled, mergeItem.Group = blockedWhy, contextmenu.Suggested
	}
	for _, word := range in.actions {
		v, ok := schema.VerbOfWord(word)
		switch word {
		case wire.ActionStashMerge:
			it := pick(v.Label(), "", ActionStashMerge, contextmenu.Suggested, blockedWhy)
			it.Help = v.Tooltip()
			items = append(items, it)
		case wire.ActionMerge:
			if ok {
				info := schema.PauseReason(epic.MergeBlockKind).EpicVerbInfo(v, epic.PRNumber)
				mergeItem.Label, mergeItem.Help = info.Label, info.Tooltip
			}
			items = append(items, mergeItem)
		}
	}

	current := schema.Status(strings.ToLower(strings.TrimSpace(epic.Status)))
	for _, status := range epicDirectStatuses {
		items = append(items, item("Set "+string(status), "", contextmenu.Status,
			reasonIf(status == current, "already "+string(status)), EpicPickMsg{Status: status}))
	}

	items = append(items,
		pick("Add epic to queue", "", actionQueueEpic, contextmenu.Queue,
			firstReason(in.serverReason, queueWhy(epic, in.queueable))),
		pick("Edit ticket.md", "e e", actionEditEpic, contextmenu.EditCopy, ""),
		pick("Yank", "y y", actionYankEpic, contextmenu.EditCopy, ""))

	if in.archived {
		for i, it := range items {
			if it.Group != contextmenu.EditCopy {
				items[i].Disabled = archivedText
			}
		}
	}
	return items
}

// EpicSummaryActions is the Actions of the summary for address, nil when the
// server sent none.
func EpicSummaryActions(sums []wire.EpicSummary, address string) []string {
	for _, s := range sums {
		if s.Address == address {
			return s.Actions
		}
	}
	return nil
}

func openEpicContextMenu(menu contextmenu.Menu[TicketTarget], in epicMenuInput) contextmenu.Menu[TicketTarget] {
	// In server mode Name is the "project:epic" address the merge and start
	// session want; Path is what the selection is matched against.
	target := TicketTarget{Address: in.epic.Path, EpicName: in.epic.Name}
	return menu.Open(target, fmt.Sprintf("Epic %q", in.epic.Name), epicMenuItems(in))
}

// queueWhy is the reason Add epic to queue is dim, or "" when it applies.
func queueWhy(epic tickets.Epic, queueable bool) string {
	switch epic.QueueRefusal() {
	case tickets.QueueRefusalFollowUps:
		return followUpsNotQueueable
	case tickets.QueueRefusalNotOpen:
		return "epic is " + strings.TrimSpace(epic.Status) + ", not open"
	}
	return reasonIf(!queueable, nothingToQueue)
}

// EpicQueueable reports whether epic has an open ticket and no queue entry
// yet. It goes by the frontmatter status, not the rendered one, so blocked
// tickets count and the server decides on them.
func EpicQueueable(epic tickets.Epic, queue []string) bool {
	if epic.QueueRefusal() != tickets.QueueRefusalNone || slices.Contains(queue, epic.Path) {
		return false
	}
	return slices.ContainsFunc(epic.Tickets, func(t tickets.Ticket) bool {
		open := schema.Status(strings.ToLower(strings.TrimSpace(t.Status))) == schema.StatusOpen
		return open && !slices.Contains(queue, t.Path)
	})
}

// EpicQueuedMsg reports a finished Add epic to queue: how many addresses the
// server took and the refusals as "address: reason".
type EpicQueuedMsg struct {
	Queued   int
	Refusals []string
}

// Toast reports the queue outcome on the status line.
func (msg EpicQueuedMsg) Toast() tea.Cmd {
	return tabapi.QueuedToast(msg.Queued, msg.Refusals)
}

// cmdQueueEpic queues the epic as one entry and reports the outcome as an
// EpicQueuedMsg.
func cmdQueueEpic(q tabapi.QueueAPI, epicAddress string) tea.Cmd {
	return func() tea.Msg {
		queued, refusals := tabapi.QueueAddresses(context.Background(), q.Add, []string{epicAddress})
		return EpicQueuedMsg{Queued: queued, Refusals: refusals}
	}
}

// EpicFile is epic's ticket.md: resolved by address under store in server
// mode, else from its directory.
func EpicFile(store string, epic tickets.Epic) (string, error) {
	if project, name, ok := tickets.ParseEpicAddress(epic.Path); ok {
		return tickets.EpicTicketMDPath(filepath.Join(store, project), project, name)
	}
	if path, ok := preview.EpicTicketMDPath(epic); ok {
		return path, nil
	}
	return "", fmt.Errorf("epic %s has no ticket.md", epic.Name)
}

// cmdApplyEpicStatus is an Author write to the epic's own file, then a ping to
// a running server, like cmdApplyTicketStatus.
func cmdApplyEpicStatus(tix tabapi.TicketsAPI, store string, epic tickets.Epic, status schema.Status) tea.Cmd {
	return func() tea.Msg {
		file, err := EpicFile(store, epic)
		if err == nil {
			s := string(status)
			err = epicwrite.UpdateEpicFields(file, epicwrite.EpicUpdate{Status: &s})
		}
		if err != nil {
			return notify.Error(err.Error())()
		}
		if tix != nil {
			_ = tix.Changed(context.Background(), epic.Path)
		}
		return StatusChangedMsg{}
	}
}
