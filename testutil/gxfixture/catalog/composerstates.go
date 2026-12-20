package catalog

import (
	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// composerStatesScenario holds the states the composer mock checks load: a Design
// session (held Working, as in nextPromptScenario), a Chat with three images
// whose last one is gone (a placeholder, the nearest server state to a failed
// upload; a request abort in the check makes the client-side failure), and a
// Chat with one tall image. Later tickets append their states to this builder.
func composerStatesScenario() scenario {
	sc := spec.DesignHold()
	sc.Chat = true
	sc.OpenDesigns = []string{project + ":design-epic"}
	sc.Sessions = []spec.SessionSpec{
		{Project: project, Prompt: "hello", ImageSet: imageseed.ComposerThree},
		{Project: project, Name: "tall image", Prompt: "hello", ImageSet: imageseed.ComposerTall},
	}
	return sc
}
