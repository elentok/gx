package mockcapture

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/mockcheck"
)

// lookMergeRun runs Look into one directory that lasts for the whole test.
type lookMergeRun struct {
	file, out string
	// color is the built color of both parts; the mock's is black.
	color string
}

func newLookMergeRun(t *testing.T) *lookMergeRun {
	t.Helper()
	dir := t.TempDir()
	r := &lookMergeRun{file: filepath.Join(dir, "mock.html"), out: dir, color: "rgb(0, 0, 0)"}
	section := func(state string) string {
		return "<section data-mock-state='" + state + "' data-mock-width='1280'>" +
			"<div data-mock-part='card'></div><div data-mock-part='title'></div></section>"
	}
	if err := os.WriteFile(r.file, []byte(section("a")+section("b")), 0o600); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *lookMergeRun) look(req LookRequest) error {
	b := Browser{Run: func(_ string, _ ...string) ([]byte, []byte, error) {
		mock, built := lookTestValues(), lookTestValues()
		built["color"] = r.color
		pair := map[string]any{
			"mock":  map[string]any{"status": "present", "values": mock},
			"built": map[string]any{"status": "present", "values": built},
		}
		result, err := json.Marshal(map[string]any{"parts": map[string]any{"card": pair, "title": pair}})
		if err != nil {
			return nil, nil, err
		}
		reply, err := json.Marshal(map[string]any{"isError": false, "result": string(result)})
		return reply, nil, err
	}}
	req.File, req.Out = r.file, r.out
	return Look(b, req, io.Discard)
}

func (r *lookMergeRun) mustLook(t *testing.T, req LookRequest) string {
	t.Helper()
	if err := r.look(req); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(r.path())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (r *lookMergeRun) path() string { return filepath.Join(r.out, "look.tsv") }

func oneState(state string, parts ...string) LookRequest {
	return LookRequest{ShootRequest: ShootRequest{States: []string{state}, Parts: parts}}
}

// lookLines picks the lines of look.tsv that start with prefix.
func lookLines(file, prefix string) []string {
	var out []string
	for line := range strings.SplitSeq(file, "\n") {
		if strings.HasPrefix(line, prefix) {
			out = append(out, line)
		}
	}
	return out
}

func assertCoverage(t *testing.T, file, state, want string) {
	t.Helper()
	lines := lookLines(file, "\tstate\t"+state+"\t")
	if len(lines) != 1 || lines[0] != "\tstate\t"+state+"\t"+want {
		t.Errorf("coverage of %s = %q, want one %s line in:\n%s", state, lines, want, file)
	}
}

func TestLookMerge_KeepsEarlierStates(t *testing.T) {
	r := newLookMergeRun(t)
	first := r.mustLook(t, oneState("a"))
	merged := r.mustLook(t, oneState("b"))

	assertCoverage(t, merged, "a", "complete")
	assertCoverage(t, merged, "b", "complete")
	if got, want := lookLines(merged, "a\t"), lookLines(first, "a\t"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rows of a = %q, want %q", got, want)
	}
	problems, viewed := mockcheck.Validate("a: pass helper " + r.path() + " | [data-mock-state=a] | main\n")
	if len(problems) != 0 || len(viewed) == 0 {
		t.Errorf("helper pass for a: problems %q, viewed %q", problems, viewed)
	}
}

func TestLookMerge_RerunReplacesTheState(t *testing.T) {
	r := newLookMergeRun(t)
	r.color = "rgb(9, 0, 0)"
	r.mustLook(t, oneState("a"))
	r.mustLook(t, oneState("b"))
	r.color = "rgb(0, 0, 0)"
	merged := r.mustLook(t, oneState("a"))

	assertCoverage(t, merged, "a", "complete")
	if strings.Contains(strings.Join(lookLines(merged, "a\t"), "\n"), "\tdiff") {
		t.Errorf("a keeps a diff that became ok:\n%s", merged)
	}
	if !strings.Contains(strings.Join(lookLines(merged, "b\t"), "\n"), "\tdiff") {
		t.Errorf("b lost its diff:\n%s", merged)
	}
}

func TestLookMerge_PartRerunKeepsOtherParts(t *testing.T) {
	r := newLookMergeRun(t)
	r.color = "rgb(9, 0, 0)"
	r.mustLook(t, oneState("a"))
	r.color = "rgb(0, 0, 0)"
	merged := r.mustLook(t, oneState("a", "card"))

	assertCoverage(t, merged, "a", "filtered")
	if got := lookLines(merged, "a\tcard\tcolor\t"); len(got) != 1 || !strings.HasSuffix(got[0], "\tok") {
		t.Errorf("card color rows = %q, want one ok row", got)
	}
	if got := lookLines(merged, "a\ttitle\tcolor\t"); len(got) != 1 || !strings.HasSuffix(got[0], "\tdiff") {
		t.Errorf("title color rows = %q, want the earlier diff row", got)
	}
}

func TestLookMerge_OverwritesAnOldHeader(t *testing.T) {
	r := newLookMergeRun(t)
	old := "# gx-mock-look 1\nz\tcard\tcolor\tred\tblue\tdiff\n"
	if err := os.WriteFile(r.path(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	r.mustLook(t, oneState("a"))
	merged := r.mustLook(t, oneState("b"))

	if !strings.HasPrefix(merged, lookHeader) || len(lookLines(merged, "z\t")) != 0 {
		t.Errorf("the old file was not overwritten:\n%s", merged)
	}
	assertCoverage(t, merged, "a", "complete")
}

func TestLookMerge_UnreadableFileFails(t *testing.T) {
	r := newLookMergeRun(t)
	if err := os.WriteFile(r.path(), []byte(lookHeader), 0o200); err != nil {
		t.Fatal(err)
	}
	if err := r.look(oneState("a")); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("err = %v, want the read error", err)
	}
}
