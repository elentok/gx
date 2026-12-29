package claudeui

import "strings"

// gutterGlyphs sit between words when claude draws a bordered box or a
// message gutter, so they would split an anchor across a wrapped row.
var gutterGlyphs = strings.NewReplacer("│", " ", "⏺", " ")

// Normalize joins rows with a space, strips gutter glyphs and collapses
// whitespace, so text claude hard-wrapped across rows reads as one line.
func Normalize(rows ...string) string {
	return strings.Join(strings.Fields(gutterGlyphs.Replace(strings.Join(rows, " "))), " ")
}

// ScreenText is the text every screen rule matches: the scrollback tail plus
// the visible screen, normalized. Never match the raw PTY log: claude's
// cursor moves and redraws scatter a sentence across it.
func ScreenText(scrollbackTail, screen []string) string {
	return Normalize(append(append([]string{}, scrollbackTail...), screen...)...)
}

// Matches reports whether normalized screen text contains anchor. Keep
// anchors short and inside one paragraph so a narrow width can't split them
// around another element.
func Matches(text, anchor string) bool {
	return strings.Contains(text, Normalize(anchor))
}

// InputBox reports whether rows show claude's prompt input: a row starting
// with ❯ between two border rules. Dialog options also start with ❯ but sit
// under one rule at most, and an echoed prompt has no rule under it.
func InputBox(rows []string) bool {
	_, ok := InputBoxRows(rows)
	return ok
}

// InputBoxRows returns the rows of claude's prompt input: the ❯ row and the
// continuation rows of a wrapped or multi-line draft, between the two border
// rules. It is false when rows show no such box.
func InputBoxRows(rows []string) ([]string, bool) {
	for i := 1; i+1 < len(rows); i++ {
		if !strings.HasPrefix(strings.TrimSpace(rows[i]), "❯") || !isRule(rows[i-1]) {
			continue
		}
		for j := i + 1; j < len(rows); j++ {
			if isRule(rows[j]) {
				return rows[i:j], true
			}
		}
	}
	return nil, false
}

// PastedLines is the M of claude's "[Pasted text #N +M lines]" chip for a
// paste of text: its line breaks (claude 2.1.358; no "+M lines" when zero).
// The fake and the settle read both use this one function.
func PastedLines(text string) int { return strings.Count(text, "\n") }

// isRule reports whether row is a horizontal border: only ─ and spaces.
func isRule(row string) bool {
	row = strings.TrimSpace(row)
	return strings.Contains(row, "───") && strings.Trim(row, "─") == ""
}

// trustAnchors and trustV2Anchors each name one variant of claude's trust
// dialog (V2 is what claude 2.1.358 draws). Both anchors of a variant must show,
// so a prompt that merely quotes one doesn't pass for the dialog.
var (
	trustAnchors = []string{
		"Quick safety check: Is this a project you created or one you trust?",
		trustYes,
	}
	trustV2Anchors = []string{trustV2Title, trustYes}
)

const (
	trustYes     = "Yes, I trust this folder"
	trustV2Title = "Trust this folder?"
)

// addDirAnchors both show on claude's "Adding a new directory" dialog, which
// every launch with --add-dir raises for a directory the session hasn't
// worked in.
var addDirAnchors = []string{
	addDirTitle,
	addDirYes,
}

const addDirTitle = "Adding a new directory"

const addDirYes = "Yes, add it"

// TrustKey is the key that moves the trust dialog in rows toward trusting:
// Enter once the ❯ cursor is on the trust option, else Down. Claude selects
// DirDialogNo first, so a bare Enter would quit it.
func TrustKey(rows []string) string {
	for _, row := range rows {
		if strings.Contains(row, "❯") {
			if n := Normalize(row); Matches(n, trustYes) || Matches(n, addDirYes) {
				return "\r"
			}
			break
		}
	}
	return "\x1b[B"
}

// Startup is what a screen shows before claude writes its session pid file.
type Startup int

const (
	// StartupNoSession is any screen without a known pre-session dialog:
	// claude is still loading, or shows something gx can't answer (login,
	// onboarding), which a startup timeout reports.
	StartupNoSession Startup = iota
	// StartupTrust is the trust dialog, the one pre-session screen gx
	// answers by screen rule.
	StartupTrust
	// StartupAddDir is the "Adding a new directory" dialog. It refuses keys
	// for a while after it opens and after every key it refused, so gx must
	// type into it slowly: a key every few hundred ms keeps it shut forever.
	StartupAddDir
)

// ClassifyStartup reads a pre-session screen's normalized text.
func ClassifyStartup(text string) Startup {
	if matchesAll(text, trustAnchors) || matchesAll(text, trustV2Anchors) {
		return StartupTrust
	}
	if matchesAll(text, addDirAnchors) {
		return StartupAddDir
	}
	return StartupNoSession
}

func matchesAll(text string, anchors []string) bool {
	for _, a := range anchors {
		if !Matches(text, a) {
			return false
		}
	}
	return true
}
