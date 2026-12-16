package ops

// The ops of NextPromptRequest.
const (
	NextOpEdit    = "edit"
	NextOpCancel  = "cancel"
	NextOpSendNow = "send-now"
)

// Next prompt refusal reasons.
const (
	// ReasonNextNone: no Next prompt is stored, which includes one already taken for delivery.
	ReasonNextNone = "no-next-prompt"
	// ReasonNextNotHeld refuses Send now on a waiting Next prompt.
	ReasonNextNotHeld = "next-prompt-not-held"
)

// NextPromptRequest is the body of POST /v1/sessions/next-prompt. Op is one of
// the NextOp constants.
type NextPromptRequest struct {
	ID string `json:"id"`
	Op string `json:"op"`
}
