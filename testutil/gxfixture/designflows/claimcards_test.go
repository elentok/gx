package designflows

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

func TestClaimCardsScenario_RoundHoldsOneQuestionPerWrongClaim(t *testing.T) {
	t.Parallel()
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			var flags []string
			if harness == "codex" {
				flags = []string{"--shape", "codex"}
			}
			r := startWith(t, "claim-cards", nil, flags...)

			var list []wire.SessionInfo
			if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(list, func(s wire.SessionInfo) bool { return s.Design })
			if i < 0 || list[i].Harness != harness || list[i].Ticket != "demo:claim-epic" {
				t.Fatalf("sessions = %+v, want a %s design session on demo:claim-epic", list, harness)
			}
			chat := r.waitChat(t, list[i].ID, func(c wire.SessionChatResponse) bool { return len(c.Messages) > 0 && len(c.Questions) > 0 })

			if len(chat.Questions) != 1 || len(chat.Questions[0].Questions) != 1 {
				t.Fatalf("questions = %+v, want one round of one question, the one wrong claim", chat.Questions)
			}
			card, err := json.Marshal(chat.Questions[0].Questions[0])
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(card), agentfake.WrongClaim) || strings.Contains(string(card), agentfake.UnverifiedClaim) {
				t.Errorf("question = %s, want the wrong claim and not the unverified one", card)
			}
			if !slices.ContainsFunc(chat.Messages, func(m wire.SessionChatMessage) bool { return strings.Contains(m.Text, agentfake.UnverifiedClaim) }) {
				t.Errorf("messages = %+v, want the not verified claim listed", chat.Messages)
			}

			claims := r.Gx(t, "tickets", "section", "demo:claim-epic", "Claim list")
			for _, want := range []string{
				"C1 (verified): " + agentfake.VerifiedClaim,
				"- [ ] C2 (wrong): " + agentfake.WrongClaim,
				"C3 (not verified): " + agentfake.UnverifiedClaim,
			} {
				if !strings.Contains(claims, want) {
					t.Errorf("claim list %q lacks %q", claims, want)
				}
			}
			r.Stop(t)
		})
	}
}
