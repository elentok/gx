package ticketspec

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec/claimpath"
)

// ClaimKind is the shape a ticket-body name was sorted into.
type ClaimKind string

const (
	ClaimCommand     ClaimKind = "command"      // `gx tickets add --slug x`
	ClaimTestPattern ClaimKind = "test-pattern" // `-run 'TestX'`
	ClaimFileFunc    ClaimKind = "file-func"    // `tickets/x.go:Func`
	ClaimPath        ClaimKind = "path"         // `tickets/x.go`
	ClaimBareFile    ClaimKind = "bare-file"    // `x.go`: a file name with no directory
	ClaimLineRef     ClaimKind = "line-ref"     // `x.go:42` or prose "line 42"
	ClaimFlow        ClaimKind = "flow"         // prose "flow 3" / "new flow 3"
	ClaimRawTest     ClaimKind = "raw-test"     // "Scoped run: `go test ./x`"
	ClaimHeading     ClaimKind = "heading"      // `docs/a.md` then `### Name` on one line
	ClaimBanned      ClaimKind = "banned"       // `npx vitest`
	ClaimWideTree    ClaimKind = "wide-tree"    // `go test ./x/...`
)

// Claim is one name a ticket body asserts exists. Which fields are set
// depends on Kind.
type Claim struct {
	Kind    ClaimKind
	Text    string   // the span, or the matched prose
	Section string   // "## " heading it came from; "" for text before the first heading
	Words   []string // command: subcommand words after "gx"
	Flags   []string // command: --flags, without any =value
	Pattern string   // test pattern: the regexp
	File    string   // path, file-func, line-ref
	Func    string   // file-func
	Flow    int      // flow
	New     bool     // flow: written as "new flow N"
	Reason  string   // banned: why
	// InCommand marks a name read from a command's arguments. It is checked, but
	// it is not a file the ticket says it touches.
	InCommand bool
}

// Fixed lists for span classification. Every skip and extension rule lives here.
var (
	claimExtensions = []string{"go", "md", "yaml", "yml", "json", "ts", "tsx", "js", "py", "sh", "sql", "toml"}
	// A path, line-ref or file:func span containing any of these is never a claim.
	claimSkipMarkers = []string{"*", "~", "$", "://"}
)

var (
	inlineSpanRe = regexp.MustCompile("`([^`\n]+)`")
	runFormRe    = regexp.MustCompile(`^-run (?:'([^']*)'|"([^"]*)")$`)
	fileFuncRe   = regexp.MustCompile(`^([^:\s]+):([A-Za-z_]\w*(?:\.[A-Za-z_]\w*)?)$`)
	fileLineRe   = regexp.MustCompile(`^([^:\s]+):\d+(?:-\d+)?(?:,\d+(?:-\d+)?)*$`)
	proseFlowRe  = regexp.MustCompile(`(?i)\b(new )?flow (\d+)\b`)
	proseLineRe  = regexp.MustCompile(`(?i)\blines? (\d+)\b`)
	scopedRunRe  = regexp.MustCompile(`(?i)\bscoped runs?\b`)
	rawTestRe    = regexp.MustCompile(`\bgo\s+test\b|\bnpx\s+(-\S+\s+)*vitest\b`)
	// `go test -list` only checks a -run pattern; it runs nothing.
	testListRe = regexp.MustCompile(`\s-list\b`)
)

// ExtractClaims reads the backticked spans of every section of body, the
// arguments of the commands among them, plus the prose forms "flow N", "new flow
// N" and "line N", the "Spec: <path>" line, raw test commands on "scoped run"
// lines and banned commands. Fenced code blocks are skipped. topDirs are the
// repo's top-level directory names.
func ExtractClaims(body string, topDirs []string) []Claim {
	preamble, sections := schema.SplitSections(body)
	all := append([]schema.NamedSection{{Content: preamble}}, sections...)
	var claims []Claim
	// A spec path is claimed by its Spec: line alone, so it is reported once
	// however often the body also backticks it.
	specs := map[string]bool{}
	for _, s := range all {
		for _, path := range specPaths(s.Content) {
			if !specs[path] {
				specs[path] = true
				claims = append(claims, Claim{Kind: ClaimPath, Text: path, Section: s.Name, File: path})
			}
		}
	}
	for _, s := range all {
		text := stripFences(s.Content)
		local := claimpath.DropOtherRepoLines(text)
		for _, m := range inlineSpanRe.FindAllStringSubmatch(local, -1) {
			for _, c := range commandSpanClaims(strings.TrimSpace(m[1])) {
				c.Section = s.Name
				claims = append(claims, c)
			}
			if c, ok := classifySpan(m[1], topDirs); ok {
				if (c.Kind == ClaimPath || c.Kind == ClaimBareFile) && specs[c.File] {
					continue
				}
				c.Section = s.Name
				claims = append(claims, c)
			}
		}
		prose := inlineSpanRe.ReplaceAllString(text, " ")
		claims = append(claims, proseClaims(prose, s.Name)...)
		claims = append(claims, rawTestClaims(text, s.Name)...)
		claims = append(claims, headingClaims(local, s.Name, topDirs)...)
		claims = append(claims, bannedClaims(s.Content, s.Name)...)
	}
	if claims = slices.DeleteFunc(claims, outsideCheckout); len(claims) == 0 {
		return nil
	}
	return claims
}

// outsideCheckout reports a file that no checkout is expected to hold: a
// generated one, or a ticket-store file named without a directory.
func outsideCheckout(c Claim) bool {
	return c.File == "ticket.md" || c.File == "project.json" || slices.Contains(strings.Split(c.File, "/"), "generated")
}

var headingSpanRe = regexp.MustCompile(`^#{2,4} \S`)

// headingClaims finds a heading span ("## " to "#### " then text) after a
// Markdown path span on the same line. The nearest path before it wins; a
// heading with no path before it is a ticket section name, not a claim.
func headingClaims(text, section string, topDirs []string) []Claim {
	var claims []Claim
	for line := range strings.SplitSeq(text, "\n") {
		file := ""
		for _, m := range inlineSpanRe.FindAllStringSubmatch(line, -1) {
			span := strings.TrimSpace(m[1])
			if headingSpanRe.MatchString(span) {
				if file != "" {
					claims = append(claims, Claim{Kind: ClaimHeading, Text: span, Section: section, File: file})
				}
				continue
			}
			if c, ok := classifySpan(span, topDirs); ok && (c.Kind == ClaimPath || c.Kind == ClaimBareFile) && strings.HasSuffix(c.File, ".md") {
				file = c.File
			}
		}
	}
	return claims
}

// rawTestClaims finds the code spans on a "scoped run" line, before or after
// the label, that run tests without gx brief. A label line with no backtick has
// wrapped, so the next line is read instead, unless that line has its own label
// and so is read for itself.
func rawTestClaims(text, section string) []Claim {
	var claims []Claim
	lines := strings.Split(text, "\n")
	// open reports that the next line starts inside a span wrapped from earlier
	// in its paragraph.
	open := false
	for i, line := range lines {
		startsOpen := open
		open = strings.TrimSpace(line) != "" && open != (strings.Count(line, "`")%2 == 1)
		if !scopedRunRe.MatchString(line) {
			continue
		}
		if !strings.Contains(line, "`") && i+1 < len(lines) && !scopedRunRe.MatchString(lines[i+1]) {
			line, startsOpen = lines[i+1], open
		}
		// Restores the opening backtick, so the odd/even split stays right.
		if startsOpen {
			line = "`" + line
		}
		// Odd parts are code spans, including one that wraps past the line end.
		for j, span := range strings.Split(line, "`") {
			if j%2 == 1 && rawTestRe.MatchString(span) && !testListRe.MatchString(span) {
				claims = append(claims, Claim{Kind: ClaimRawTest, Text: span, Section: section})
			}
		}
	}
	return claims
}

// stripFences drops fenced code blocks, except ```text fences: verify-plan
// wraps each copied Verification entry in one, and those spans must be linted.
func stripFences(text string) string {
	var out []string
	for fl := range fenceLines(text) {
		if !fl.InFence || fl.Info == "text" {
			out = append(out, fl.Text)
		}
	}
	return strings.Join(out, "\n")
}

// specPaths returns the values of the "Spec:" lines outside code fences that
// are a single path.
func specPaths(text string) []string {
	var paths []string
	for fl := range fenceLines(text) {
		value, ok := strings.CutPrefix(fl.Text, "Spec:")
		if !ok || fl.InFence {
			continue
		}
		path := strings.TrimSpace(strings.ReplaceAll(value, "`", ""))
		if strings.ContainsAny(path, " \t<") || slices.ContainsFunc(claimSkipMarkers, func(m string) bool { return strings.Contains(path, m) }) {
			continue
		}
		if strings.Contains(path, "/") || hasKnownExt(path) {
			paths = append(paths, path)
		}
	}
	return paths
}

func proseClaims(prose, section string) []Claim {
	var claims []Claim
	for _, m := range proseFlowRe.FindAllStringSubmatch(prose, -1) {
		n, _ := strconv.Atoi(m[2])
		claims = append(claims, Claim{Kind: ClaimFlow, Text: m[0], Section: section, Flow: n, New: m[1] != ""})
	}
	for _, m := range proseLineRe.FindAllStringSubmatch(prose, -1) {
		claims = append(claims, Claim{Kind: ClaimLineRef, Text: m[0], Section: section})
	}
	return claims
}

func classifySpan(span string, topDirs []string) (Claim, bool) {
	span = strings.TrimSpace(span)
	isGx := strings.HasPrefix(span, "gx ")
	run := runFormRe.FindStringSubmatch(span)
	switch {
	case isGx:
		words, flags := commandParts(span)
		return Claim{Kind: ClaimCommand, Text: span, Words: words, Flags: flags}, true
	case run != nil:
		return Claim{Kind: ClaimTestPattern, Text: span, Pattern: run[1] + run[2]}, true
	}
	// Paths only. "<>" stays out of claimSkipMarkers: a draft entry with one is an unchecked literal.
	if strings.ContainsAny(span, " <>") || slices.ContainsFunc(claimSkipMarkers, func(m string) bool { return strings.Contains(span, m) }) {
		return Claim{}, false
	}
	if m := fileLineRe.FindStringSubmatch(span); m != nil && hasKnownExt(m[1]) {
		return Claim{Kind: ClaimLineRef, Text: span, File: m[1]}, true
	}
	if m := fileFuncRe.FindStringSubmatch(span); m != nil && hasKnownExt(m[1]) {
		return Claim{Kind: ClaimFileFunc, Text: span, File: m[1], Func: m[2]}, true
	}
	if isPathSpan(span, topDirs) {
		return Claim{Kind: ClaimPath, Text: span, File: span}, true
	}
	// A leading "_" or "." means a suffix with no stem, not a file's name.
	if !strings.Contains(span, "/") && !strings.HasPrefix(span, "_") && !strings.HasPrefix(span, ".") && hasKnownExt(span) {
		return Claim{Kind: ClaimBareFile, Text: span, File: span}, true
	}
	return Claim{}, false
}

// FileEntry is a draft plan entry that names a file rather than a symbol.
type FileEntry struct {
	File string
	Func string // "" for a plain file
	// Unchecked marks a literal path the claim lint passes over, so nothing
	// else reports it when File is missing.
	Unchecked bool
}

// ParseFileEntry sorts a draft plan entry: it names a file when its path part
// has a known extension or a "/". ok is false for a symbol.
func ParseFileEntry(entry string, topDirs []string) (e FileEntry, ok bool) {
	e.File = entry
	if m := fileFuncRe.FindStringSubmatch(entry); m != nil {
		e.File, e.Func = m[1], m[2]
	} else if m := fileLineRe.FindStringSubmatch(entry); m != nil {
		e.File = m[1]
	}
	if !hasKnownExt(e.File) && !strings.Contains(e.File, "/") {
		return FileEntry{}, false
	}
	c, claimed := classifySpan(entry, topDirs)
	literal := !strings.Contains(entry, " ") && !slices.ContainsFunc(claimSkipMarkers, func(m string) bool { return strings.Contains(entry, m) })
	e.Unchecked = literal && (!claimed || c.Kind == ClaimLineRef)
	return e, true
}

func hasKnownExt(name string) bool {
	i := strings.LastIndex(name, ".")
	return i >= 0 && slices.Contains(claimExtensions, name[i+1:])
}

func isPathSpan(span string, topDirs []string) bool {
	dir, _, hasSlash := strings.Cut(span, "/")
	if !hasSlash {
		return false
	}
	return hasKnownExt(span) || slices.Contains(topDirs, dir)
}

// commandParts splits "gx a b <x> --flag=v" into subcommand words (up to the
// first flag or placeholder) and the --flags.
func commandParts(span string) (words, flags []string) {
	inWords := true
	for _, tok := range strings.Fields(span)[1:] {
		switch {
		case strings.HasPrefix(tok, "--"):
			inWords = false
			flags = append(flags, strings.SplitN(tok, "=", 2)[0])
		case !inWords:
		case strings.ContainsAny(tok[:1], "-<[$\"'"):
			inWords = false
		default:
			words = append(words, tok)
		}
	}
	return words, flags
}
