package screen

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// repScanner finds each REP (CSI n b) in the output and the text it stands
// for. x/vt repeats only the last single-byte character, so after claude's "─"
// it repeats an older ASCII one. A second parser follows the same bytes, and so
// keeps its state across writes.
type repScanner struct {
	parser *ansi.Parser
	last   rune   // the preceding graphic character
	text   string // what the REP just parsed stands for
}

func newRepScanner() *repScanner {
	r := &repScanner{parser: ansi.NewParser()}
	// String contents are unused here, so keep next to none of them.
	r.parser.SetDataSize(1)
	r.parser.SetHandler(ansi.Handler{
		Print: func(c rune) {
			// A combining mark is part of the character before it.
			if ansi.StringWidth(string(c)) > 0 {
				r.last = c
			}
		},
		HandleCsi: func(cmd ansi.Cmd, params ansi.Params) {
			if cmd == 'b' && r.last != 0 {
				n, _, _ := params.Param(0, 1)
				r.text = strings.Repeat(string(r.last), n)
			}
		},
	})
	return r
}
