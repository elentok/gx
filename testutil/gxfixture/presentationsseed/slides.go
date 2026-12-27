package presentationsseed

import "github.com/elentok/gx/presentations"

// The slides are those of the design prototype (branch
// prototype/presentations-page-view), in the stored format.

const (
	flowDiagram = `flowchart LR
  I[Idea] --> D[Design]
  D --> S[Spec]
  S --> T[Tickets]
  T --> Q[Queue]
  Q --> M[Merged]`

	ticketDiagram = `flowchart TD
  A[Ticket is ready] --> B[Agent works in a worktree]
  B --> C{Question?}
  C -->|yes| P[A person answers]
  P --> B
  C -->|no| M[gx merges the commits]`

	// brokenDiagram cannot be drawn, on purpose.
	brokenDiagram = "flowchart TD\n  A[Tag -->"
)

type (
	slide     = presentations.Slide
	component = presentations.Component
)

func opening(title, subtitle string) slide {
	return slide{Layout: "opening", Title: title, Subtitle: subtitle}
}

func content(title string, columns ...[]component) slide {
	return slide{Layout: "content", Title: title, Columns: columns}
}

func column(components ...component) []component { return components }

func text(s string) component { return component{Type: "text", Text: s} }

func list(items ...string) component { return component{Type: "list", Items: items} }

func diagram(source string) component { return component{Type: "diagram", Source: source} }

// epicSlides is the 11-slide "How gx builds an epic". image is the saved name of
// the screenshot.
func epicSlides(image string) []slide {
	screenshot := component{Type: "image", Src: image, Alt: "The Epics page of gx web"}
	captioned := screenshot
	captioned.Caption = "The Epics page, with sample data"
	ordered := list(
		"Its blockers finish, so it joins the frontier",
		"gx starts an Agent in the epic's worktree",
		"The Agent writes tests and code, then commits",
		"gx merges the commits into the epic's branch",
		"The next ticket starts in a new session",
	)
	ordered.Ordered = true
	return []slide{
		opening("How gx builds an epic", "From one idea to merged code, with a person making the decisions"),
		content("The idea in one minute", column(component{
			Type: "text",
			Lead: "A person describes what they want. gx turns it into a set of small tickets, and Agents build them one by one.",
			Text: "Each ticket gets a fresh Agent session. The ticket holds everything the Agent needs, so no session has to remember the one before it.",
		})),
		content("What happens to one ticket", column(ordered)),
		content("Three kinds of work", column(component{Type: "cards", Cards: []presentations.Card{
			{Title: "Design", Text: "A person and an Agent settle the open questions and write a spec."},
			{Title: "Epic", Text: "A set of tickets that depend on each other. Agents build it from the queue."},
			{Title: "One-off", Text: "A single prompt that makes no commits, such as a report or a check."},
		}})),
		content("Who acts on a ticket", column(component{
			Type: "table",
			Head: []string{"Status", "What it means", "Who acts next"},
			Rows: [][]string{
				{"Open", "Ready, or waiting for a blocker", "gx"},
				{"Claimed", "An Agent works on it now", "The Agent"},
				{"Paused", "It has a question or needs a repair", "A person"},
				{"Done", "Its commits are merged", "Nobody"},
				{"Cancelled", "It is no longer needed", "Nobody"},
			},
		})),
		content("From an idea to merged code", column(diagram(flowDiagram))),
		content("Every epic on one page", column(captioned)),
		content("Follow the work from any device",
			column(
				text("gx web shows running Agents, open questions and finished epics."),
				text("A person can answer a question from a phone, and the Agent goes on."),
			),
			column(screenshot),
		),
		content("When an Agent has a question",
			column(list(
				"The ticket pauses and keeps its work",
				"The person gets a notification",
				"The answer goes back to the Agent",
				"Other tickets keep running",
			)),
			column(diagram(ticketDiagram)),
		),
		content("What makes a good ticket", column(
			text("An Agent reads a ticket with no memory of the talks before it. The ticket has to carry the whole job."),
			list(
				"One goal that fits in a single Agent session",
				"The files and names the Agent will need, checked against the code",
				"The tests that prove the work, agreed before the build starts",
				"The tickets it waits for, so nothing starts too early",
				"The decisions already made, with a short reason for each one",
				"What to leave alone, so two tickets do not change the same part",
			),
		)),
		content("What makes a good ticket, with every detail", column(
			text("An Agent reads a ticket with no memory of the talks before it. The ticket has to carry the whole job, and a missing fact costs a whole session, because the Agent has to stop and ask or guess and get it wrong."),
			list(
				"One goal that fits in a single Agent session, with a clear end that the Agent can check without help",
				"The files and names the Agent will need, checked against the code on the day the ticket was written",
				"The tests that prove the work, agreed before the build starts, and the command that runs them",
				"The tickets it waits for, so nothing starts too early and no Agent builds on code that is not there",
				"The decisions already made, with a short reason for each one, so the Agent does not open them again",
				"What to leave alone, so two tickets do not change the same part at the same time",
				"The words a user will read, exactly as they must appear on the page",
				"A link to the mock, when the ticket changes something a person can see",
				"What to do when the plan turns out to be wrong, and who decides",
			),
		)),
	}
}
