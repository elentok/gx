package spec

import "github.com/elentok/gx/testutil/agentfake"

// ModelPickerModels is the Claude list of the session picker mock (08-picker-mock-review-update):
// the chat runs on Opus 4.8 (no tier names it, so the picker has no Settings line), Haiku 5.5,
// Opus 5.5, Sonnet 5.5 and Fable 5.2 are the newest of their families, and seven older models sit
// behind "More models (7)".
func ModelPickerModels() []agentfake.ProbeModel {
	all := []string{"low", "medium", "high", "xhigh"}
	row := func(id string) agentfake.ProbeModel {
		return agentfake.ProbeModel{Value: id, ID: id, Efforts: all, Harness: "claude"}
	}
	models := []agentfake.ProbeModel{{Value: "default", ID: "claude-sonnet-5-5", Efforts: all, Harness: "claude"}}
	for _, id := range []string{
		"claude-haiku-5-5", "claude-opus-5-5", "claude-sonnet-5-5", "claude-fable-5-2", "claude-opus-4-8",
		"claude-opus-4-7", "claude-opus-4-6", "claude-sonnet-5-4", "claude-sonnet-5-3",
		"claude-haiku-5-4", "claude-fable-5-1", "claude-fable-5-0",
	} {
		models = append(models, row(id))
	}
	return models
}

// ModelPickerScenario is the world of the session picker mock check: in demo, one idle Claude
// chat with no turns on Opus 4.8 and High effort, over ModelPickerModels. It matches the mock's
// model rows, "More models (7)" and effort, so `gx mock look` compares the same content.
func ModelPickerScenario() scenario {
	return scenario{
		Chat:       true,
		ModelFakes: true,
		Commands:   &agentfake.ProbeConfig{Models: ModelPickerModels()},
		// A chat with no turns shows the model and effort written on its meta: a reply would name the fake's own.
		Sessions: []sessionSpec{{Project: project, Model: "claude-opus-4-8", Effort: "high"}},
	}
}
