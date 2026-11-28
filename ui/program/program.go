// Package program builds the Bubble Tea programs that gx runs.
package program

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// fps caps the renderer's frame rate. Bubble Tea's default ticker runs even
// when nothing happens and sets the idle CPU floor of every gx TUI (see
// docs/cpu-usage-findings.md). Input is not gated by the ticker, so the lower
// rate only delays paints. It is not a config setting on purpose.
const fps = 15

// New is tea.NewProgram with the frame-rate cap. gx code uses it for every
// program. Options in opts apply after the cap, so they can override it.
func New(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
	return tea.NewProgram(m, slices.Insert(opts, 0, tea.WithFPS(fps))...)
}
