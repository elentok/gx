// Package closedchat is the wire form of the closed chats list.
package closedchat

import "time"

// ChatState says how a chat closed. Not plain State: the web types of two
// packages must not share a name.
type ChatState string

const (
	ChatStateStopped ChatState = "Stopped"
	ChatStateRemoved ChatState = "Removed"
)

// NoConversationReason is why a chat with no conversation file cannot be used.
const NoConversationReason = "No conversation saved. It cannot be opened or restored."

// Chat is one stopped or removed plain chat.
type Chat struct {
	// ID is the chat identity: it stays the same as the chat moves between
	// conversations.
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Project  string    `json:"project"`
	Harness  string    `json:"harness"`
	State    ChatState `json:"state"`
	ClosedAt time.Time `json:"closed_at"`
	// Conversations are the chat's conversation ids, in last-used order.
	Conversations []string `json:"conversations"`
	// Dir is the folder of the last-used conversation, which the chat's page
	// finds relative file names in.
	Dir string `json:"dir,omitempty"`
	// Reason says why the chat cannot be opened or restored; empty when it can.
	Reason string `json:"reason,omitempty"`
	// ProjectGone reports that Project is empty or no longer registered, so a
	// Restore is refused.
	ProjectGone bool `json:"project_gone,omitempty"`
	// Match is the message line a search found the chat by; empty on a row
	// whose title matches and on a list with no search.
	Match string `json:"match,omitempty"`
}
