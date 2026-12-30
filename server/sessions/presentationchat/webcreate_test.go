package presentationchat_test

import (
	"encoding/json"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

func TestWebCreate_Presentation(t *testing.T) {
	t.Parallel()
	f := rigs.StartDesigns(t)
	// create starts a chat in the project's repo and returns its saved record.
	create := func(t *testing.T, fields map[string]any) map[string]any {
		t.Helper()
		fields["project"], fields["dir"] = "proj", f.Repo
		body, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		_, out := servertest.WebPostJSON(t, f.Base+"/v1/sessions/create", string(body), f.Ck, "", servertest.JSONPost(f.Base))
		var res wire.SessionResult
		if err := json.Unmarshal([]byte(out), &res); err != nil || res.Session == nil {
			t.Fatalf("create = %q, %v", out, err)
		}
		return servertest.ReadMeta(t, f.H, res.Session.ID)
	}
	slide := wire.SlideContext{Presentation: "web:deck", Number: 2, ID: "intro", Title: "Intro"}
	const block = "<gx-presentation-context>\nThe Person is looking at this slide.\n" +
		"Presentation: web:deck\nSlide number: 2\nSlide id: intro\nSlide title: Intro\n</gx-presentation-context>"

	t.Run("presentation and slide", func(t *testing.T) {
		meta := create(t, map[string]any{"prompt": "fix it", "presentation": "web:deck", "slide": slide})
		if m, _ := meta["presentations"].(map[string]any); m["web:deck"] == nil {
			t.Errorf("presentations = %v, want web:deck", meta["presentations"])
		}
		if got, want := meta["first_prompt"], "fix it\n\n"+block; got != want {
			t.Errorf("first_prompt = %q, want %q", got, want)
		}
	})
	t.Run("slash command takes no block", func(t *testing.T) {
		meta := create(t, map[string]any{"prompt": "/clear", "slide": slide})
		if got := meta["first_prompt"]; got != "/clear" {
			t.Errorf("first_prompt = %q, want /clear", got)
		}
	})
	t.Run("empty text stays empty", func(t *testing.T) {
		meta := create(t, map[string]any{"slide": slide})
		if got := meta["first_prompt"]; got != nil {
			t.Errorf("first_prompt = %q, want none", got)
		}
	})
	t.Run("neither field", func(t *testing.T) {
		meta := create(t, map[string]any{"prompt": "hello"})
		if meta["first_prompt"] != "hello" || meta["presentations"] != nil {
			t.Errorf("first_prompt = %q presentations = %v, want hello and none", meta["first_prompt"], meta["presentations"])
		}
	})
}
