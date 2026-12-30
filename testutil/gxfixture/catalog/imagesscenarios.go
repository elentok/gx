package catalog

import (
	"slices"

	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// agentsImagesScenario is the agents scenario with saved images in the chat of
// its first Claude session and its Codex session. The Codex one also has sent
// files, and a queued Next prompt with its own. The Sent messages history holds
// entries with images and files.
func agentsImagesScenario() scenario {
	sc := spec.AgentsScenario()
	sc.History = spec.ImagesSentHistory()
	sc.Sessions = slices.Clone(sc.Sessions)
	for i := range sc.Sessions {
		switch {
		case sc.Sessions[i].Harness == "codex":
			sc.Sessions[i].ImageSet = imageseed.ChatImagesFiles
			sc.Sessions[i].Next, sc.Sessions[i].NextAttached = "Also check the server log", true
		case i == 0:
			sc.Sessions[i].ImageSet = imageseed.ChatImages
		}
	}
	return sc
}
