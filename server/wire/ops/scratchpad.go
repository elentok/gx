package ops

// Scratchpad is the server's one plain-text note. Revision 0 with empty text
// is a note never saved.
type Scratchpad struct {
	Text     string `json:"text"`
	Revision int    `json:"revision"`
}

// ScratchpadSaveRequest replaces the text. Revision is the one the caller read;
// a stale one is refused with ReasonDraftRevisionConflict.
type ScratchpadSaveRequest struct {
	Text     string `json:"text"`
	Revision int    `json:"revision"`
}

// ScratchpadResult answers both Scratchpad routes. A stale save is a refusal
// that carries the stored pad, so the caller can offer a choice between the two.
type ScratchpadResult struct {
	Refused bool        `json:"refused,omitempty"`
	Reason  string      `json:"reason,omitempty"`
	Message string      `json:"message,omitempty"`
	Pad     *Scratchpad `json:"pad,omitempty"`
}

func (r ScratchpadResult) Refusal() (bool, string, string) { return r.Refused, r.Reason, r.Message }
