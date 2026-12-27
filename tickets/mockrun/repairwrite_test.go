package mockrun_test

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
)

// writableMock stores states "down" and "up" in the form a repair rewrites.
const writableMock = `<body>
<section data-mock-state="down" data-mock-width="390" data-mock-height="844" data-mock-scenario="s">
  <iframe srcdoc='<b data-mock-part="pill">old</b><i data-mock-part="strip"></i>'></iframe>
</section>
<section data-mock-state="up" data-mock-width="390" data-mock-height="844" data-mock-scenario="s">
  <iframe srcdoc='<b data-mock-part="pill">up</b>'></iframe>
</section>
</body>
`

// capture fakes the browser of a repair. It runs midRun while the built page is
// captured.
func capture(midRun func()) mockcapture.Runner {
	return func(_ string, args ...string) ([]byte, []byte, error) {
		code := args[len(args)-1]
		if file, ok := strings.CutPrefix(code, "--filename="); ok {
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, nil, err
			}
			code = string(data)
		}
		var result any = true
		switch {
		case strings.Contains(code, "newContext"):
			midRun()
			result = map[string]any{"value": map[string]any{"doc": `<b data-mock-part="pill">new</b><i data-mock-part="strip"></i>`}}
		case strings.Contains(code, ".screenshot("):
			_, rest, _ := strings.Cut(code, "const job = ")
			var job struct{ Image string }
			if err := json.NewDecoder(strings.NewReader(rest)).Decode(&job); err != nil {
				return nil, nil, err
			}
			if err := os.WriteFile(job.Image, []byte("png"), 0o644); err != nil {
				return nil, nil, err
			}
			result = map[string]any{"hidden": []string{}}
		}
		inner, err := json.Marshal(result)
		if err != nil {
			return nil, nil, err
		}
		out, err := json.Marshal(map[string]any{"result": string(inner)})
		return out, nil, err
	}
}

func TestRepairAndUpdate_KeepAWriteMadeWhileTheyRun(t *testing.T) {
	t.Parallel()
	differences := []mockapprovals.Approval{{State: "down", Part: "pill", Property: "border-radius"}}
	writers := map[string]func(context.Context, mockrun.RepairOptions, mockrun.Deps) error{
		"repair": func(ctx context.Context, o mockrun.RepairOptions, d mockrun.Deps) error {
			o.Proofs = []string{"down | pill | border-radius=ticket demo:map/05"}
			o.FindTicket = func(string) (tickets.Ticket, bool, error) { return tickets.Ticket{Status: "done"}, true, nil }
			return mockrun.Repair(ctx, o, d)
		},
		"update": func(ctx context.Context, o mockrun.RepairOptions, d mockrun.Deps) error {
			_, err := mockrun.Update(ctx, o, differences, d)
			return err
		},
	}
	for name, write := range writers {
		for _, c := range []struct {
			name, from, to string
			refused        bool
		}{
			{"same state", ">old</b>", ">edited</b>", true},
			{"other state", ">up</b>", ">edited</b>", false},
		} {
			t.Run(name+" "+c.name, func(t *testing.T) {
				t.Parallel()
				p := newProject(t)
				testutil.WriteFile(t, p.repo, "webui/dist/index.html", "built")
				testutil.WriteFile(t, p.projectDir(), "demo/mocks/01.html", writableMock)
				edited := strings.Replace(writableMock, c.from, c.to, 1)
				midRun := func() { testutil.WriteFile(t, p.projectDir(), "demo/mocks/01.html", edited) }

				deps := p.repairDeps(nil, []mockreview.Difference{{Part: "pill", Property: "border-radius"}})
				deps.Repair = nil

				err := write(context.Background(), mockrun.RepairOptions{
					Options: mockrun.Options{
						TicketPath: p.ticket, ProjectDir: p.projectDir(),
						Browser: mockcapture.Browser{Dir: p.repo, Run: capture(midRun)}, Out: io.Discard,
					},
					Mock: p.mock, State: "down",
				}, deps)

				got := read(t, p.mock)
				if c.refused {
					if err == nil || !strings.Contains(err.Error(), "changed") {
						t.Errorf("err = %v, want a refusal that says the state changed", err)
					}
					if got != edited {
						t.Errorf("the write is lost:\n%s", got)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{">edited</b>", ">new</b>"} {
					if !strings.Contains(got, want) {
						t.Errorf("mock lacks %q:\n%s", want, got)
					}
				}
			})
		}
	}
}

func TestRepair_APartTheTicketDoesNotListNeedsAProof(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	testutil.WriteFile(t, p.projectDir(), "demo/mocks/01.html", writableMock)
	testutil.WriteFile(t, p.epic, "issues/02-t.md",
		"---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# T\n\n## Mock check\n\n- "+p.mock+", down, 390px, parts: pill\n")

	err := p.repair("ticket demo:map/05", tickets.Ticket{Status: "done"},
		mockreview.Difference{Part: "pill", Property: "border-radius", MockValue: "4px", BuiltValue: "8px"},
		mockreview.Difference{Part: "strip", Property: "color", MockValue: "red", BuiltValue: "blue"})

	want := `no proof for "down | strip | color": mock "red", built "blue"`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("repair = %v, want the line %q", err, want)
	}
}
