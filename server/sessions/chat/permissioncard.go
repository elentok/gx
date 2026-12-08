package chat

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript"
)

// Cards is the questions list of a session's chat response: the cards of every
// slot the session's class shows. dir is the session's state dir, read for a
// live blocker.
func (c *Chat) Cards(dir string, m Meta, snap Snapshot) []wire.QuestionCard {
	class := ClassOf(m)
	src := CardSources{SlotRound: RoundCard(snap.Round)}
	for _, slot := range classSlots[class] {
		if !slotApplies(slot, m) {
			continue
		}
		switch slot {
		case SlotLiveBlocker:
			src[slot] = permissionCards(c.log, c.cfg.Env, dir, m, snap)
		case SlotTicketAsk:
			if addr := askAddress(m); addr != "" {
				if q, state, ok := c.src.TicketAsk(addr); ok {
					src[slot] = TicketAskCard(addr, q, state)
				}
			}
		case SlotCodexQuestion:
			src[slot] = c.codexQuestionCards(m)
		case SlotClaudeDialog:
			if held := c.src.HeldAsks(m.ID); len(held) > 0 {
				src[slot] = ClaudeDialogCard(held[0])
			} else {
				src[slot] = c.claudeFallbackCards(dir, m, snap)
			}
		}
	}
	return BuildCards(class, src)
}

type codexQuestionRead struct {
	q  codexsession.OpenQuestion
	ok bool
}

// codexQuestionCards is the card of the open request_user_input call in the
// session's rollout, listed as soon as the call is on disk.
func (c *Chat) codexQuestionCards(m Meta) []wire.QuestionCard {
	path, ok := c.codexRollout(m.ID, m)
	if !ok {
		return nil
	}
	r, err := c.codexQuestions.Read(path, func(p string) (codexQuestionRead, error) {
		q, ok, err := codexsession.ReadOpenQuestion(p)
		return codexQuestionRead{q, ok}, err
	})
	if err != nil {
		c.log.Warn("read codex question", "session", m.ID, "err", err)
		return nil
	}
	if !r.ok {
		return nil
	}
	return CodexQuestionCard(r.q)
}

// permissionCards is the card of the permission dialog a Blocked Claude session
// shows, or none when it is not blocked on one or the screen does not parse.
// Codex approvals get no card.
func permissionCards(log *slog.Logger, env []string, dir string, m Meta, snap Snapshot) []wire.QuestionCard {
	if m.Status.State != wire.SessionBlocked || m.Status.Kind != "permission" || m.Harness == string(harness.Codex) {
		return nil
	}
	conn, err := holder.DialHolder(dir)
	if err != nil {
		return nil
	}
	rows, _, err := conn.Screen(0)
	if err != nil {
		log.Warn("read screen for permission card", "session", m.ID, "err", err)
		return nil
	}
	cards := PermissionCard(rows, personTurns(snap.Msgs), harness.LookupEnv(env, "HOME"))
	if ClassOf(m) == ClassQueueAgent {
		return approveDenyCard(rows, cards)
	}
	return cards
}

// approveDenyCard narrows the card of a Queue agent, which its loop owns, to
// Approve and Deny, and lists none for a dialog gx may not approve. The option
// ids are the agentrunner decisions.
func approveDenyCard(rows []string, cards []wire.QuestionCard) []wire.QuestionCard {
	if len(cards) == 0 || !claudeui.ReadDialog(rows).Approvable() {
		return nil
	}
	cards[0].Questions[0].Options = []wire.QuestionCardOption{
		{ID: string(agentrunner.DecisionAllow), Label: "Approve"},
		{ID: string(agentrunner.DecisionDeny), Label: "Deny"},
	}
	return cards
}

func personTurns(msgs []wire.SessionChatMessage) int {
	n := 0
	for _, m := range msgs {
		if m.Role == transcript.ChatRolePerson {
			n++
		}
	}
	return n
}

// TextRowLabel is the label of a plan dialog's row that takes typed feedback.
const TextRowLabel = "Tell Claude what to change"

// PermissionCard is the permission or plan dialog on rows as one single-select
// card with every option and no preselection, or no cards. Nothing is marked
// recommended: a standing grant such as "always allow" gets no hint. A
// permission id holds the dialog id, the turn and a hash of the whole block, so
// the same dialog on a later turn is a new card. A plan card carries the plan
// file's text and its id is the file name plus a hash of the block, so a new
// plan is a new card; its option labelled TextRowLabel is a text row. home
// resolves the "~" of the plan file path.
func PermissionCard(rows []string, turn int, home string) []wire.QuestionCard {
	v := claudeui.ReadDialog(rows)
	if v.Kind == claudeui.DialogUnreadable {
		return nil
	}
	q := wire.QuestionCardQuestion{
		Kind: "options", Title: v.Question, Body: cardBody(v),
	}
	for i, o := range v.Options {
		q.Options = append(q.Options, wire.QuestionCardOption{ID: strconv.Itoa(i + 1), Label: o, Text: v.Kind == claudeui.DialogPlan && o == TextRowLabel})
	}
	hashed := append([]string{v.Header, v.Body, v.Question}, v.Options...)
	id := fmt.Sprintf("%s-%d-", v.ID, turn)
	if v.Kind == claudeui.DialogPlan {
		path := claudeui.PlanFilePath(rows)
		q.Body = readPlanFile(path, home)
		hashed = append(hashed, q.Body, planBlock(rows))
		id = planFileName(path) + "-"
	}
	sum := sha256.Sum256([]byte(strings.Join(hashed, "\n")))
	return []wire.QuestionCard{{
		Source:    wire.CardSourcePermission,
		ID:        id + hex.EncodeToString(sum[:6]),
		DialogID:  v.ID,
		Questions: []wire.QuestionCardQuestion{q},
	}}
}

// cardBody is the dialog as Markdown: the header, then the command in a code
// block, so it keeps its lines and nothing in it renders. A dialog that does not
// box its command puts every row in the block.
func cardBody(v claudeui.DialogView) string {
	if v.Block == nil {
		if len(v.BodyLines) == 0 {
			return v.Header
		}
		return v.Header + "\n\n" + fenced(v.BodyLines)
	}
	parts := []string{v.Header}
	if len(v.Block.Before) > 0 {
		parts = append(parts, plainMarkdown(v.Block.Before))
	}
	parts = append(parts, fenced(v.Block.Lines))
	if len(v.Block.After) > 0 {
		parts = append(parts, plainMarkdown(v.Block.After))
	}
	return strings.Join(parts, "\n\n")
}

func fenced(lines []string) string {
	text := strings.Join(lines, "\n")
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + "\n" + text + "\n" + fence
}

var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "<", `\<`, "~", `\~`, "#", `\#`,
)

// plainMarkdown is the dialog's prose rows as Markdown that shows them as they
// are: a file name such as __init__.py must not turn bold.
func plainMarkdown(lines []string) string {
	return markdownEscaper.Replace(strings.Join(lines, " "))
}

// JoinDialogText is a dialog's header and body as one text.
func JoinDialogText(header, body string) string {
	return strings.TrimSpace(header + "\n" + body)
}

// planBlock is the screen text from the "Ready to code?" title down, which
// holds the part of the plan the dialog shows.
func planBlock(rows []string) string {
	rows = claudeui.CutPanel(rows)
	for i, r := range rows {
		if strings.TrimSpace(r) == "Ready to code?" {
			rows = rows[i:]
			break
		}
	}
	return strings.Join(rows, "\n")
}

func planFileName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".md")
}

// readPlanFile is the text of the plan file a dialog names, or "" when the
// path is not a Claude plan file or cannot be read.
func readPlanFile(path, home string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		path = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(path) || !strings.HasSuffix(path, ".md") || !strings.Contains(path, "/.claude/plans/") {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
