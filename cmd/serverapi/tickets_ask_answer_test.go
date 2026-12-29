package serverapi

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestAskCmd_ConfirmsTheRecordedQuestion(t *testing.T) {
	tests := []struct {
		name string
		res  wire.QueueResult
		want string
	}{
		{"numbered", wire.QueueResult{Question: &ticketlog.LogEvent{Seq: 4}}, "asked p:e/01 (question 4): Pick a look\n"},
		// A server older than the CLI replies without the event.
		{"no event", wire.QueueResult{}, "asked p:e/01: Pick a look\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/tickets/ask", func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(tc.res)
			})
			srv := &http.Server{Handler: mux}
			go func() { _ = srv.Serve(ln) }()
			t.Cleanup(func() { _ = srv.Close() })

			var out bytes.Buffer
			var d Deps
			d.NewClient = func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
			c := NewAskCmd(d)
			c.SetOut(&out)
			c.SetArgs([]string{"p:e/01", "--body", "## Question\nPick a look\n\n## Handoff\nnothing yet"})
			if err := c.Execute(); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tc.want {
				t.Errorf("output = %q; want %q", got, tc.want)
			}
		})
	}
}

func TestAskCmd_RefusesLongSummaryBeforeTheServerAndSavesTheBody(t *testing.T) {
	var d Deps
	d.NewClient = func() (*apiclient.Client, error) {
		t.Fatal("server dialed for an over-long summary")
		return nil, nil
	}
	body := "## Question\n" + strings.Repeat("x", 130) + "\n\n## Handoff\nnothing yet"
	c := NewAskCmd(d)
	c.SetArgs([]string{"p:e/01", "--body", body})
	c.SilenceUsage = true
	err := c.Execute()
	if err == nil {
		t.Fatal("over-long summary accepted")
	}
	msg := err.Error()
	if !strings.Contains(msg, "max 120") {
		t.Errorf("error = %q; want the limit", msg)
	}
	_, rest, ok := strings.Cut(msg, "saved to ")
	if !ok {
		t.Fatalf("error = %q; want a saved body path", msg)
	}
	path := strings.Fields(rest)[0]
	saved, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatal(rerr)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	if string(saved) != body {
		t.Errorf("saved body = %q; want the original", saved)
	}
}

func TestAskCmd_HelpStatesTheSummaryLimit(t *testing.T) {
	if long := NewAskCmd(Deps{}).Long; !strings.Contains(long, "120") {
		t.Errorf("Long = %q; want the 120-character limit", long)
	}
}

func TestAskCmd_HelpStatesWhereAMockKeyGoes(t *testing.T) {
	long := strings.Join(strings.Fields(NewAskCmd(Deps{}).Long), " ")
	for _, want := range []string{`"type: yes-no"`, `id is "approve"`, "top-level key of the block", "one per question"} {
		if !strings.Contains(long, want) {
			t.Errorf("Long = %q; want %q", long, want)
		}
	}
}

func TestAskCmd_HelpStatesThatWebDifferencesWaitForTheMockReview(t *testing.T) {
	if long := strings.Join(strings.Fields(NewAskCmd(Deps{}).Long), " "); !strings.Contains(long, "wait for the mock review") {
		t.Errorf("Long = %q; want the mock review rule", long)
	}
}

func TestBlockCmd(t *testing.T) {
	tests := []struct {
		name string
		res  wire.QueueResult
		want []string
	}{
		{"recorded", wire.QueueResult{}, []string{"p:e/01", "p:e/02", "end your turn now"}},
		{"refused", wire.QueueResult{Refused: true, Reason: wire.ReasonBlockerDone, Message: "it has landed"},
			[]string{wire.ReasonBlockerDone, "it has landed"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			var got wire.QueueRequest
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/tickets/block", func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&got)
				_ = json.NewEncoder(w).Encode(tc.res)
			})
			srv := &http.Server{Handler: mux}
			go func() { _ = srv.Serve(ln) }()
			t.Cleanup(func() { _ = srv.Close() })

			var out bytes.Buffer
			var d Deps
			d.NewClient = func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
			c := NewBlockCmd(d)
			c.SetOut(&out)
			c.SetArgs([]string{"p:e/01", "--on", "p:e/02"})
			c.SilenceUsage, c.SilenceErrors = true, true
			err = c.Execute()
			if (err != nil) != tc.res.Refused {
				t.Fatalf("err = %v", err)
			}
			if got.Address != "p:e/01" || got.On != "p:e/02" {
				t.Errorf("request = %+v", got)
			}
			text := out.String()
			if err != nil {
				text += err.Error()
			}
			for _, w := range tc.want {
				if !strings.Contains(text, w) {
					t.Errorf("output = %q; want %q in it", text, w)
				}
			}
		})
	}
}

func TestAgentVerbs_ShortAddress(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)
	outside := t.TempDir()
	_, lookupErr := tickets.RootForDirs(config.DirsFrom(cmdtest.EnvFor(t)), outside)
	if lookupErr == nil {
		t.Fatal("the folder outside any project resolves to one")
	}
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var sent []string
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Address string `json:"address"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		sent = append(sent, req.Address)
		_ = json.NewEncoder(w).Encode(wire.QueueResult{})
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	verbs := []struct {
		name  string
		cmd   func(Deps) *cobra.Command
		flags []string
		// confirm is the confirmation line's text before the address; "" for a verb that prints none.
		confirm string
	}{
		{"ask", NewAskCmd, []string{"--body", "## Question\nPick a look\n\n## Handoff\nnothing yet"}, "asked "},
		{"block", NewBlockCmd, []string{"--on", "p:e/02"}, "recorded: "},
		{"answer", func(d Deps) *cobra.Command { return NewAnswerCmd(d, false) }, []string{"--choice", "yes"}, ""},
		{"mock-approve", NewMockApproveCmd, []string{"--question", "1"}, "question 1 on "},
	}
	run := func(t *testing.T, cwd, addr string, cmd func(Deps) *cobra.Command, flags []string) (string, error) {
		t.Helper()
		sent = nil
		var d Deps
		d.Env.Env = cmdtest.EnvFor(t)
		d.Getwd = func() (string, error) { return cwd, nil }
		d.Getenv = func(string) string { return "" }
		d.NewClient = func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
		var out bytes.Buffer
		c := cmd(d)
		c.SetOut(&out)
		c.SetArgs(append([]string{addr}, flags...))
		c.SilenceUsage, c.SilenceErrors = true, true
		err := c.Execute()
		return out.String(), err
	}
	check := func(t *testing.T, cwd, addr, want, confirm string, cmd func(Deps) *cobra.Command, flags []string) {
		t.Helper()
		out, err := run(t, cwd, addr, cmd, flags)
		if err != nil {
			t.Fatalf("%q: %v", addr, err)
		}
		if len(sent) != 1 || sent[0] != want {
			t.Errorf("%q: sent %q; want %q", addr, sent, want)
		}
		if confirm != "" && !strings.Contains(out, confirm+want) {
			t.Errorf("%q: output = %q; want %q", addr, out, confirm+want)
		}
	}

	for _, v := range verbs {
		t.Run(v.name, func(t *testing.T) {
			check(t, repo, "epic/06", "mine:epic/06", v.confirm, v.cmd, v.flags)
			check(t, outside, "other:epic/06", "other:epic/06", v.confirm, v.cmd, v.flags)
			// Not addresses here, so the server's own refusal answers them.
			check(t, repo, "06", "06", v.confirm, v.cmd, v.flags)
			check(t, repo, "no such", "no such", v.confirm, v.cmd, v.flags)
			check(t, repo, "no such", "no such", "", v.cmd, append([]string{"--json"}, v.flags...))

			if _, err := run(t, outside, "epic/06", v.cmd, v.flags); err == nil || err.Error() != lookupErr.Error() {
				t.Errorf("outside a project: err = %v; want the project lookup error", err)
			}
			if len(sent) != 0 {
				t.Errorf("outside a project: sent %q; want no server call", sent)
			}
		})
	}

	if err := git.CreateBranch(git.Repo{Root: repo}, "ralph-loop/epic-item-06"); err != nil {
		t.Fatal(err)
	}
	for _, v := range verbs {
		t.Run(v.name+" bare id on an iteration branch", func(t *testing.T) {
			check(t, repo, "6", "mine:epic/06", v.confirm, v.cmd, v.flags)
		})
	}
}

func TestAskAndAnswerCmds_ArgAndJSONFlag(t *testing.T) {
	cases := map[string]*cobra.Command{
		"ask":               NewAskCmd(Deps{}),
		"answer":            NewAnswerCmd(Deps{}, false),
		"answer serverTree": NewAnswerCmd(Deps{}, true),
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if c.Flags().Lookup("json") == nil {
				t.Fatal("missing --json")
			}
			if err := c.Args(c, nil); err == nil {
				t.Error("no argument accepted")
			}
			if err := c.Args(c, []string{"p:e/01"}); err != nil {
				t.Errorf("one argument refused: %v", err)
			}
			if err := c.Args(c, []string{"a", "b"}); err == nil {
				t.Error("two arguments accepted")
			}
		})
	}
	if NewAnswerCmd(Deps{}, false).Flags().Lookup("state") != nil {
		t.Error("tickets answer has --state")
	}
	if NewAnswerCmd(Deps{}, true).Flags().Lookup("state") == nil {
		t.Error("server tickets answer lacks --state")
	}
}
