package gitops

import (
	"fmt"
	"io"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ui"
	"github.com/elentok/gx/ui/program"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func runBump(args []string, d Deps, yes bool) error {
	skipConfirm := yes

	cwd, err := d.Getwd()
	if err != nil {
		return err
	}

	lastTag := git.LastTag(cwd)

	major, minor, patch, err := git.ParseVersion(lastTag)
	if err != nil {
		return err
	}

	var bump string
	if len(args) == 1 && (args[0] == "major" || args[0] == "minor" || args[0] == "patch") {
		bump = args[0]
	} else {
		bump, err = pickBump(lastTag, major, minor, patch, d.Stdin, d.Stdout)
		if err != nil {
			return err
		}
		if bump == "" {
			return nil // cancelled
		}
	}

	switch bump {
	case "major":
		major++
		minor = 0
		patch = 0
	case "minor":
		minor++
		patch = 0
	case "patch":
		patch++
	}

	newTag := fmt.Sprintf("v%d.%d.%d", major, minor, patch)
	fmt.Fprintf(d.Stdout, "Bumping %s → %s\n", lastTag, newTag)

	if err := git.CreateAnnotatedTag(cwd, newTag, "Release "+newTag); err != nil {
		return fmt.Errorf("failed to create tag: %w", err)
	}
	fmt.Fprintf(d.Stdout, "Created annotated tag %s\n\n", newTag)

	confirmed := skipConfirm
	if !skipConfirm {
		confirmed, err = d.ConfirmForce("Push commits and tag to origin?")
		if err != nil {
			return err
		}
	}
	if confirmed {
		if err := git.PushOrigin(cwd); err != nil {
			return err
		}
		if err := git.PushTag(cwd, newTag); err != nil {
			return err
		}
		fmt.Fprintln(d.Stdout, "Pushed.")
	} else {
		fmt.Fprintln(d.Stdout, "Skipped. To push manually:")
		fmt.Fprintln(d.Stdout, "  git push origin")
		fmt.Fprintf(d.Stdout, "  git push origin %s\n", newTag)
	}
	return nil
}

// pickBump shows an interactive menu and returns the chosen bump type, or ""
// if the user cancelled.
func pickBump(lastTag string, major, minor, patch int, in io.Reader, out io.Writer) (string, error) {
	m := bumpPickerModel{
		lastTag: lastTag,
		options: []bumpOption{
			{"patch", fmt.Sprintf("v%d.%d.%d", major, minor, patch+1)},
			{"minor", fmt.Sprintf("v%d.%d.%d", major, minor+1, 0)},
			{"major", fmt.Sprintf("v%d.%d.%d", major+1, 0, 0)},
		},
	}
	p := program.New(m, tea.WithInput(in), tea.WithOutput(out))
	final, err := p.Run()
	if err != nil {
		return "", err
	}
	return final.(bumpPickerModel).chosen, nil
}

type bumpOption struct {
	kind   string
	newTag string
}

type bumpPickerModel struct {
	lastTag string
	options []bumpOption
	cursor  int
	chosen  string
	done    bool
}

func (m bumpPickerModel) Init() tea.Cmd { return nil }

func (m bumpPickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.options)-1 {
				m.cursor++
			}
		case "enter":
			m.chosen = m.options[m.cursor].kind
			m.done = true
			return m, tea.Quit
		case "q", "ctrl+c", "esc":
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}

var (
	stylePickerSelected   = lipgloss.NewStyle().Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57")).Bold(true)
	stylePickerUnselected = lipgloss.NewStyle().Foreground(ui.ColorGray)
	stylePickerNewTag     = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	stylePickerOldTag     = lipgloss.NewStyle().Foreground(ui.ColorGray)
)

func (m bumpPickerModel) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	var b strings.Builder
	b.WriteString(ui.StyleBold.Render("gx bump"))
	b.WriteString("\n\n")
	b.WriteString("  Current: ")
	b.WriteString(stylePickerOldTag.Render(m.lastTag))
	b.WriteString("\n\n")
	for i, opt := range m.options {
		arrow := "  "
		label := fmt.Sprintf("%-7s  %s → %s", opt.kind, m.lastTag, opt.newTag)
		if i == m.cursor {
			b.WriteString(stylePickerSelected.Render("> " + label))
		} else {
			b.WriteString(arrow)
			b.WriteString(stylePickerUnselected.Render(fmt.Sprintf("%-7s  %s → ", opt.kind, m.lastTag)))
			b.WriteString(stylePickerNewTag.Render(opt.newTag))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(ui.StyleDim.Render("  " + ui.RenderInlineBindings(
		key.NewBinding(key.WithHelp("↑/↓ or j/k", "choose")),
		key.NewBinding(key.WithHelp("enter", "confirm")),
		key.NewBinding(key.WithHelp("q/esc", "cancel")),
	)))
	b.WriteString("\n")
	return tea.NewView(b.String())
}
