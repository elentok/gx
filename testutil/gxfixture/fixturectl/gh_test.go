package fixturectl

import (
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

// ghFixture is a fake GitHub with one open PR; its socket has no server.
func ghFixture(t *testing.T) output.Output {
	t.Helper()
	info := output.Output{GHState: t.TempDir() + "/state.json", Socket: t.TempDir() + "/none.sock"}
	ghEdit(t, info, func(s *ghfake.State) {
		s.PRs = []ghfake.PR{{Number: 1, State: "CLOSED", HeadSHA: "old"}, {Number: 2, State: "OPEN", HeadSHA: "abc"}}
		s.Checks = map[string][]ghfake.Check{"abc": {
			{Name: "vet", Status: "IN_PROGRESS"},
			{Name: "ci/legacy", StatusState: "PENDING"},
		}}
	})
	return info
}

func ghEdit(t *testing.T, info output.Output, edit func(*ghfake.State)) {
	t.Helper()
	dir := strings.TrimSuffix(info.GHState, "/state.json")
	if err := ghfake.Locked(dir, func(s *ghfake.State) error { edit(s); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestApplyGH_EditsTheState(t *testing.T) {
	t.Parallel()
	vet := ghfake.Check{Name: "vet", Status: "IN_PROGRESS"}
	legacy := ghfake.Check{Name: "ci/legacy", StatusState: "PENDING"}
	cases := []struct {
		action, check, state string
		checks               []ghfake.Check
	}{
		{"fail", "vet", "OPEN", []ghfake.Check{{Name: "vet", Status: "COMPLETED", Conclusion: "FAILURE"}, legacy}},
		{"pass", "vet", "OPEN", []ghfake.Check{{Name: "vet", Status: "COMPLETED", Conclusion: "SUCCESS"}, legacy}},
		{"fail", "ci/legacy", "OPEN", []ghfake.Check{vet, {Name: "ci/legacy", StatusState: "FAILURE"}}},
		{"pass", "ci/legacy", "OPEN", []ghfake.Check{vet, {Name: "ci/legacy", StatusState: "SUCCESS"}}},
		{"merge", "", "MERGED", []ghfake.Check{vet, legacy}},
		{"close", "", "CLOSED", []ghfake.Check{vet, legacy}},
		{"poll", "", "OPEN", []ghfake.Check{vet, legacy}},
	}
	for _, c := range cases {
		info := ghFixture(t)
		// The edit comes first, so it stands when the poll has no server to reach.
		err := ApplyGH(info, c.action, c.check)
		if err == nil || !strings.Contains(err.Error(), "poll") {
			t.Errorf("%s %s: err = %v, want the failed poll", c.action, c.check, err)
		} else if said := strings.Contains(err.Error(), "the fake GitHub was changed"); said != (c.action != "poll") {
			t.Errorf("%s %s: err = %v, says the fake GitHub was changed = %v", c.action, c.check, err, said)
		}
		ghEdit(t, info, func(s *ghfake.State) {
			if !reflect.DeepEqual(s.Checks["abc"], c.checks) || s.PRs[1].State != c.state || s.PRs[0].State != "CLOSED" {
				t.Errorf("%s %s: prs = %+v, checks = %+v", c.action, c.check, s.PRs, s.Checks["abc"])
			}
		})
	}
}

func TestApplyGH_Refusals(t *testing.T) {
	t.Parallel()
	noOpen := ghFixture(t)
	ghEdit(t, noOpen, func(s *ghfake.State) { s.PRs = s.PRs[:1] })
	cases := []struct {
		name, action, check, want string
		info                      output.Output
	}{
		{"unknown check", "fail", "nope", `no check "nope" (checks: vet, ci/legacy)`, ghFixture(t)},
		{"no fake GitHub", "poll", "", "no fake GitHub", output.Output{}},
		{"no open PR", "merge", "", "no open PR", noOpen},
		{"unknown action", "explode", "", `unknown action "explode"`, ghFixture(t)},
	}
	for _, c := range cases {
		if err := ApplyGH(c.info, c.action, c.check); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}
