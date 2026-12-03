package judgemcp

import (
	"bytes"
	"context"
	"encoding/json"

	wirejudges "github.com/elentok/gx/server/wire/judges"
)

// tool is what the command holds for one tool name the server may list.
type tool struct {
	description string
	schema      object
	// readOnly is listed as the MCP readOnlyHint.
	readOnly bool
	call     func(context.Context, *session, json.RawMessage) toolResult
}

var tools = map[string]tool{
	wirejudges.ToolReadAssignment: {
		description: "Read one part of your assignment. Each part says how many parts there are; read every part.",
		// The server's record of the parts read is gx's own bookkeeping.
		readOnly: true,
		schema: objectOf(object{
			"part": described("integer", "the part to read, counted from 1"),
		}, "part"),
		call: decoded(func(ctx context.Context, s *session, args struct {
			Part int `json:"part"`
		}) toolResult {
			res, err := s.judges.Assignment(ctx, wirejudges.AssignmentRequest{Judge: s.judge, Part: args.Part})
			return answered(res, err, said(res.Text))
		}),
	},
	wirejudges.ToolOpenTicket: {
		description: "Read one ticket your assignment lists, by its address.",
		schema: objectOf(object{
			"address": described("string", "the ticket's address"),
		}, "address"),
		call: decoded(func(ctx context.Context, s *session, args struct {
			Address string `json:"address"`
		}) toolResult {
			res, err := s.judges.OpenTicket(ctx, s.judge, args.Address)
			return answered(res, err, said(res.Text))
		}),
	},
	wirejudges.ToolGitHistory: {
		description: "Read-only git history of your checkout. Without `commit`: recent commits, optionally " +
			"of `paths`. With `commit`: its message and changed files, plus the diff when `patch` is set.",
		readOnly: true,
		schema: objectOf(object{
			"commit": described("string", "the hash of one commit to show"),
			"paths":  stringsOf("paths relative to the checkout"),
			"patch":  described("boolean", "with commit: include the diff"),
			"limit":  described("integer", "without commit: how many commits to list"),
		}),
		call: decoded(func(ctx context.Context, s *session, args struct {
			Commit string   `json:"commit"`
			Paths  []string `json:"paths"`
			Patch  bool     `json:"patch"`
			Limit  int      `json:"limit"`
		}) toolResult {
			res, err := s.judges.History(ctx, wirejudges.HistoryRequest{
				Judge: s.judge, Commit: args.Commit, Paths: args.Paths, Patch: args.Patch, Limit: args.Limit,
			})
			return answered(res, err, said(res.Text))
		}),
	},
	wirejudges.ToolSubmitResult: {
		description: "Save the one result of your follow-up. gx refuses a bad result with the reasons; " +
			"fix them and call again with the whole result.",
		schema: resultSchema(),
		call: decoded(func(ctx context.Context, s *session, result wirejudges.Result) toolResult {
			res, err := s.judges.Submit(ctx, wirejudges.SubmitRequest{Judge: s.judge, FollowUp: s.followUp, Result: result})
			return answered(res, err, said("saved"))
		}),
	},
}

// decoded decodes a call's arguments into A, refusing any field A does not have.
func decoded[A any](run func(context.Context, *session, A) toolResult) func(context.Context, *session, json.RawMessage) toolResult {
	return func(ctx context.Context, s *session, raw json.RawMessage) toolResult {
		var args A
		if len(raw) > 0 {
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&args); err != nil {
				return failed("bad arguments: " + err.Error())
			}
		}
		return run(ctx, s, args)
	}
}

// object is a JSON object of a schema.
type object = map[string]any

func objectOf(properties object, required ...string) object {
	schema := object{"type": "object", "additionalProperties": false, "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func described(kind, description string) object {
	return object{"type": kind, "description": description}
}

func oneOf[S ~string](values ...S) object {
	return object{"type": "string", "enum": values}
}

func arrayOf(items object, description string) object {
	return object{"type": "array", "items": items, "description": description}
}

func stringsOf(description string) object {
	return arrayOf(object{"type": "string"}, description)
}

// resultSchema mirrors wirejudges.Result.
func resultSchema() object {
	part := objectOf(object{
		"title": object{"type": "string"},
		"body": described("string",
			"the ticket body, with the sections What to build, Test seams, Where to look and Acceptance criteria"),
		"estimate":  described("integer", "tokens of work to implement this ticket, such as 35000"),
		"files":     stringsOf("the files the ticket concerns"),
		"blockedBy": arrayOf(object{"type": "integer"}, "positions, counted from 1, of earlier parts"),
	}, "title", "body", "estimate", "files")

	options := stringsOf("the answers to pick from")
	options["minItems"], options["maxItems"] = wirejudges.MinQuestionOptions, wirejudges.MaxQuestionOptions

	question := objectOf(object{
		"text":        object{"type": "string"},
		"options":     options,
		"recommended": described("string", "one of the options, word for word"),
	}, "text", "options", "recommended")
	question["description"] = "ready_question: what to ask the person"

	backlog := oneOf(wirejudges.BacklogGrilling, wirejudges.BacklogResearch)
	backlog["description"] = "backlog: the kind of ticket the follow-up becomes"

	return objectOf(object{
		"result": oneOf(wirejudges.ResultClose, wirejudges.ResultReady,
			wirejudges.ResultReadyQuestion, wirejudges.ResultBacklog),
		"evidence":      described("string", "the commit, file:line or ticket that proves the result"),
		"closeReason":   oneOf(wirejudges.CloseFixed, wirejudges.CloseObsolete, wirejudges.CloseDuplicate),
		"duplicateOf":   described("string", "close as duplicate: the address of the ticket that is kept"),
		"parts":         arrayOf(part, "ready and ready_question: the proposed tickets"),
		"sameCause":     described("string", "ready and ready_question: an older ready ticket with the same cause"),
		"decisions":     stringsOf("ready and ready_question: the choices you made alone, each with its answer"),
		"question":      question,
		"backlogType":   backlog,
		"backlog":       described("string", "backlog: the closest listed Backlog; omit only when the project has none"),
		"openQuestions": stringsOf("backlog: each open question with its options"),
	}, "result", "evidence")
}
