package ticketsdraft

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets/ticketspec"
)

var flowNumberRe = regexp.MustCompile(`^(\d+)\. `)

// runFacts is one line per distinct command that runs the ticket's test files,
// with the flow ids under each Playwright one. A file in a directory that does
// not exist yet gets none: the command would name a package or folder that the
// claim lint cannot find.
func runFacts(root string, t *ticketspec.DraftTicket) []string {
	var facts, seen []string
	add := func(command, note string, extra ...string) {
		if !slices.Contains(seen, command) {
			seen = append(seen, command)
			facts = append(append(facts, "run: `"+command+"`"+note), extra...)
		}
	}
	for _, entry := range t.TestFiles {
		file, _, _ := strings.Cut(entry, ":")
		file = path.Clean(file)
		dir := path.Dir(file)
		if st, err := os.Stat(filepath.Join(root, dir)); err != nil || !st.IsDir() {
			continue
		}
		if strings.HasSuffix(file, "_test.go") {
			pkg := "."
			if dir != "." {
				pkg = "./" + dir
			}
			// `gx brief go-test` adds the wrapper itself. It stays out of
			// backticks, which would count it as a file of the ticket.
			note := ""
			if _, err := os.Stat(filepath.Join(root, "scripts", "proc-cap")); err == nil {
				note = " (runs under the scripts/proc-cap wrapper)"
			}
			add("gx brief go-test "+pkg, note)
			continue
		}
		if !testFileRe.MatchString(file) {
			continue
		}
		web, ok := packageDir(root, dir)
		if !ok {
			continue
		}
		brief, rel := "gx brief ", file
		if web != "." {
			brief, rel = brief+"-C "+web+" ", strings.TrimPrefix(file, web+"/")
		}
		if !strings.HasSuffix(file, ".e2e.ts") {
			add(brief+"vitest "+rel, "")
			continue
		}
		flows := fileFlows(root, file, t.Playwright)
		command := brief + "playwright " + rel
		if len(flows) == 0 {
			add(command, "")
			continue
		}
		add(command+" "+strings.Join(flows, " "), "", "flow ids: "+strings.Join(flows, ", "))
	}
	return facts
}

// packageDir is the nearest directory at or above dir that has a package.json.
func packageDir(root, dir string) (string, bool) {
	for {
		if _, err := os.Stat(filepath.Join(root, dir, "package.json")); err == nil {
			return dir, true
		}
		if dir == "." || dir == "/" {
			return "", false
		}
		dir = path.Dir(dir)
	}
}

// fileFlows is the flow numbers the plan's playwright entries name for file,
// else the number of every numbered test title in it.
func fileFlows(root, file string, checks []ticketspec.PlaywrightCheck) []string {
	var flows []string
	add := func(n string) {
		if !slices.Contains(flows, n) {
			flows = append(flows, n)
		}
	}
	for _, p := range checks {
		if path.Join("webui/e2e", p.File) != file {
			continue
		}
		for _, n := range p.Flows {
			add(strconv.Itoa(n))
		}
	}
	if len(flows) > 0 {
		return flows
	}
	data, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		return nil
	}
	for _, title := range flowTitleRe.FindAllStringSubmatch(string(data), -1) {
		if m := flowNumberRe.FindStringSubmatch(title[1]); m != nil {
			add(m[1])
		}
	}
	return flows
}

// flowListed reports whether title is numbered as one of flows.
func flowListed(title string, flows []int) bool {
	m := flowNumberRe.FindStringSubmatch(title)
	return m != nil && slices.ContainsFunc(flows, func(f int) bool { return fmt.Sprint(f) == m[1] })
}
