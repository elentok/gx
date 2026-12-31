// Package findtext holds the wire types of Find text. They sit in a package of
// their own because server/wire is at its size limit.
package findtext

// ItemKind is what sort of item a row is.
type ItemKind string

const (
	ItemKindEpic        ItemKind = "epic"
	ItemKindTicket      ItemKind = "ticket"
	ItemKindInitiative  ItemKind = "initiative"
	ItemKindDesign      ItemKind = "design"
	ItemKindFollowUp    ItemKind = "follow_up"
	ItemKindChatDraft   ItemKind = "chat_draft"
	ItemKindDesignDraft ItemKind = "design_draft"
	ItemKindChat        ItemKind = "chat"
)

// Row is one matching item. The web builds its URL from the other fields.
type Row struct {
	Kind    ItemKind `json:"kind"`
	Name    string   `json:"name"`
	Project string   `json:"project"`
	// Address is "project:epic" for an epic, Initiative or Design,
	// "project:epic/id" for a ticket or follow-up, the draft's id for a draft,
	// and the session to open for a chat.
	Address string `json:"address"`
	// Line is the first matching line, uncut, "" when the name matched.
	Line string `json:"line"`
}

// Result is the answer to one search.
type Result struct {
	// Rows are the first matches, cut to the server's limit.
	Rows []Row `json:"rows"`
	// Total counts every matching item.
	Total int `json:"total"`
}
