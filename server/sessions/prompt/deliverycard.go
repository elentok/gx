package prompt

import (
	"errors"
	"fmt"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript/slidecontext"
)

// deliveryCard is the card of a send of text that ended unrecovered. Its Kind
// says which of the three it is, so no client matches the reason text. A
// resend (Action) is offered unless the command may already have run. Action
// keeps the slide blocks of text; what a person reads or copies does not.
func deliveryCard(text string, err error) wire.SessionActionable {
	words, _ := slidecontext.Strip(text)
	reason, _ := slidecontext.Strip(err.Error())
	a := wire.SessionActionable{Kind: wire.DeliverySendFailed, Reason: reason, Action: []string{text}, CopyText: words, GxRaised: true}
	switch {
	case errors.Is(err, deliver.ErrMaybeUnsent):
		a.Kind, a.Action = wire.DeliveryMaybeSent, nil
		a.Reason = fmt.Sprintf("gx could not tell if %s ran. The agent's input still shows it. See the screen. gx does not resend: the command could run twice.", words)
	case errors.Is(err, agentrunner.ErrUnknownSkill):
		a.Kind = wire.DeliveryUnknownCommand
		var unknown *agentrunner.UnknownCommandError
		if errors.As(err, &unknown) {
			a.Reason = unknown.Marker + ". It did not run."
		} else {
			a.Reason = err.Error() + ". It did not run."
		}
	}
	return a
}
