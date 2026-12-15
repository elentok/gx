package designflows

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

func (r *running) epicList(t *testing.T) wire.EpicList {
	t.Helper()
	var list wire.EpicList
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "epics", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// Large: starting a design chat could print the backlog cards twice or leave the tickets unmoved, which only the live server and chat show together.
func TestBacklogScenario_StartDesignChatReprintsOnceThenMovesTheTickets(t *testing.T) {
	t.Parallel()
	r := startWith(t, "backlog", nil)
	var res wire.SessionResult
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "start-design", project+":sync", "--json")), &res); err != nil || res.Session == nil {
		t.Fatalf("start-design = %+v, %v", res, err)
	}
	id := res.Session.ID
	cards := func() int {
		var chat wire.SessionChatResponse
		if err := json.Unmarshal([]byte(r.Gx(t, "agents", "chat", id, "--json")), &chat); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, text := range agentTexts(chat) {
			n += strings.Count(text, "Start this Design?")
		}
		return n
	}
	waitCards := func(want int) {
		if !testutil.Poll(30*time.Second, 300*time.Millisecond, func() bool { return cards() == want }) {
			var chat wire.SessionChatResponse
			_ = json.Unmarshal([]byte(r.Gx(t, "agents", "chat", id, "--json")), &chat)
			t.Fatalf("cards printed = %d, want %d; messages %+v; texts %q", cards(), want, chat.Messages, agentTexts(chat))
		}
	}
	waitCards(1)
	r.promptWhenIdle(t, id, "drop 1")
	waitCards(2)
	r.promptWhenIdle(t, id, "yes")
	if !testutil.Poll(30*time.Second, 300*time.Millisecond, func() bool {
		for _, e := range r.epicList(t).Epics {
			if e.Project == project && e.Name == "sync-cleanup" {
				return e.Total == 4 // the five open tickets less the dropped one
			}
		}
		return false
	}) {
		t.Fatal("the yes created no map")
	}
}
