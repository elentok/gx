package ticketsflow

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/spf13/cobra"
)

func TestNewEpicScopedCmd_ResolvesEpicArgAndInvokesRun(t *testing.T) {
	repoDir := testutil.TempRepo(t)
	epicDir := filepath.Join(cmdtest.StoreProjectFor(t, repoDir), "widget-epic")
	testutil.Mkdir(t, epicDir)

	var gotEpicPath string
	var gotArgs []string
	d := Deps{Env: cmdbase.Env{Getwd: func() (string, error) { return repoDir, nil }, Env: cmdtest.EnvFor(t)}}
	cmd := ticketref.NewEpicScopedCmd(d.Env, "widget <epic>", "test command", func(epicPath string, args []string, out io.Writer) error {
		gotEpicPath = epicPath
		gotArgs = args
		_, err := io.WriteString(out, "ok")
		return err
	})

	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetArgs([]string{"widget-epic"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if gotEpicPath != epicDir {
		t.Errorf("epicPath = %q, want %q", gotEpicPath, epicDir)
	}
	if len(gotArgs) != 1 || gotArgs[0] != "widget-epic" {
		t.Errorf("args = %v, want [widget-epic]", gotArgs)
	}
	if stdout.String() != "ok" {
		t.Errorf("stdout = %q, want %q", stdout.String(), "ok")
	}
}

func TestNewEpicScopedCmd_GetwdErrorPropagates(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("boom")
	d := Deps{Env: cmdbase.Env{Getwd: func() (string, error) { return "", wantErr }}}
	cmd := ticketref.NewEpicScopedCmd(d.Env, "widget <epic>", "test command", func(string, []string, io.Writer) error {
		t.Fatal("run should not be called when getwd fails")
		return nil
	})

	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"widget-epic"})
	err := cmd.Execute()
	if !errors.Is(err, wantErr) {
		t.Fatalf("Execute error = %v, want %v", err, wantErr)
	}
}

func TestNewEpicScopedCmd_RequiresExactlyOneArg(t *testing.T) {
	t.Parallel()
	d := Deps{Env: cmdbase.Env{Getwd: func() (string, error) { return "", nil }}}
	cmd := ticketref.NewEpicScopedCmd(d.Env, "widget <epic>", "test command", func(string, []string, io.Writer) error {
		t.Fatal("run should not be called with a missing arg")
		return nil
	})
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true

	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected an error for missing epic argument")
	}
}

func TestNewEpicScopedCmd_ValidArgsFunctionListsEpicNames(t *testing.T) {
	repoDir := testutil.TempRepo(t)
	project := cmdtest.StoreProjectFor(t, repoDir)
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "widget-epic"))
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "bugs-05"))

	d := Deps{Env: cmdbase.Env{Getwd: func() (string, error) { return repoDir, nil }, Env: cmdtest.EnvFor(t)}}
	cmd := ticketref.NewEpicScopedCmd(d.Env, "widget <epic>", "test command", func(string, []string, io.Writer) error { return nil })

	names, directive := cmd.ValidArgsFunction(cmd, nil, "")
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v, want ShellCompDirectiveNoFileComp", directive)
	}
	want := map[string]bool{"widget-epic": true, "bugs-05": true}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want exactly %v", names, want)
	}
	for _, n := range names {
		if !want[n] {
			t.Errorf("unexpected epic name %q", n)
		}
	}
}

func TestNewEpicScopedCmd_ValidArgsFunctionErrorsWhenGetwdFails(t *testing.T) {
	t.Parallel()
	d := Deps{Env: cmdbase.Env{Getwd: func() (string, error) { return "", errors.New("boom") }}}
	cmd := ticketref.NewEpicScopedCmd(d.Env, "widget <epic>", "test command", func(string, []string, io.Writer) error { return nil })

	_, directive := cmd.ValidArgsFunction(cmd, nil, "")
	if directive != cobra.ShellCompDirectiveError {
		t.Errorf("directive = %v, want ShellCompDirectiveError", directive)
	}
}

func epicDesign(t *testing.T, cwd, arg string) (string, error) {
	t.Helper()
	return runIn(t, cwd, "tickets", "epic", "design", arg)
}

func TestTicketsEpicDesign(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	add := func(arg, kind string) {
		t.Helper()
		if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, arg, kind, "open", "", io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	add("mine:m", "map")
	add("mine:m-impl", "loop")
	add("mine:plain", "loop")
	add("mine:multi-impl", "initiative")
	add("mine:old", "map")
	add("mine:old-impl", "loop")
	if err := designslices.Append(filepath.Join(project, "m"), 1, designslices.Entry{Epic: "m-two", Branch: "m-two"}); err != nil {
		t.Fatal(err)
	}
	add("mine:m-two", "loop")
	testutil.Mkdir(t, filepath.Join(project, ".archive"))
	for _, name := range []string{"old", "old-impl"} {
		if err := os.Rename(filepath.Join(project, name), filepath.Join(project, ".archive", name)); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct{ arg, want string }{
		{"mine:m-impl", "mine:m\n"},
		{"m-two", "mine:m\n"},
		{"mine:old-impl", "mine:old\n"},
		{"mine:plain", "mine:plain\n"},
		{"mine:m", "mine:m\n"},
		{"mine:multi-impl", "mine:multi-impl\n"},
	} {
		got, err := epicDesign(t, cwd, tc.arg)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v; want %q", tc.arg, got, err, tc.want)
		}
	}

	got, err := epicDesign(t, cwd, "mine:ghost")
	if err == nil || !strings.Contains(err.Error(), "ghost") || got != "" {
		t.Errorf("missing epic: got %q, %v", got, err)
	}
}

func TestTicketsEpicDesign_InitiativeWithDesignMulti(t *testing.T) {
	cwd, _ := setupEpicAddProject(t)
	for arg, kind := range map[string]string{"mine:multi": "map", "mine:multi-impl": "initiative"} {
		if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, arg, kind, "open", "", io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := epicDesign(t, cwd, "mine:multi-impl"); err != nil || got != "mine:multi-impl\n" {
		t.Errorf("got %q, %v", got, err)
	}
}
