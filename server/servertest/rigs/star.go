package rigs

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// Star Stars key through the web-only route and fails the test on a refusal.
func (f DesignsFixture) Star(t *testing.T, key string) {
	t.Helper()
	body, _ := json.Marshal(wire.WorkspaceRequest{Targets: []string{key}})
	base := servertest.WebBase(f.Base)
	code, out := servertest.WebPostJSON(t, base+"/v1/workspaces/star", string(body), f.Ck, "", servertest.JSONPost(base))
	if code != http.StatusOK {
		t.Fatalf("POST star = %d %s", code, out)
	}
	var res wire.TargetsResult
	if err := json.Unmarshal([]byte(out), &res); err != nil || res.Results[0].Refused() {
		t.Fatalf("star %s = %s, %v", key, out, err)
	}
}

// StarredKeys reads the starred list from the state file.
func (f DesignsFixture) StarredKeys(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.H.StateDir, "workspaces.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Starred []string `json:"starred"`
	}
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	return st.Starred
}
