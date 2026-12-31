package smalltaskpass

import (
	"slices"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/smalltaskpass/smalltaskmeasure"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/transcript"
)

// runChat is the conversations of one run and the transcripts they left.
type runChat struct {
	// ids is every conversation of the run, sorted.
	ids []string
	// claude and codex are the transcript paths of each harness. Both are empty
	// when the run's own transcript is gone.
	claude, codex []string
	// gone says a reported conversation left no transcript, so what the others
	// show of the run's work is only a part.
	gone bool
}

func (c runChat) paths() []string { return slices.Concat(c.claude, c.codex) }

// transcripts is the chat's files, without the CodexHome that only Measure needs.
func (c runChat) transcripts() smalltaskmeasure.Transcripts {
	return smalltaskmeasure.Transcripts{Claude: c.claude, Codex: c.codex}
}

// chatOf joins the conversations saved with r's reports to those recorded for
// its chat.
func (p *Pass) chatOf(st *spendstore.SmallTasks, r spendstore.SmallTaskRun) (runChat, error) {
	reported, err := st.SmallTaskConversations(r.ID)
	if err != nil {
		return runChat{}, err
	}
	harnessOf := map[string]string{}
	for _, id := range reported {
		harnessOf[id] = r.Harness
	}
	if r.ChatID != "" {
		records, err := conversations.ListReadable(p.cfg.ConversationsDir)
		if err != nil {
			p.cfg.Log.Warn("reading conversation records failed", "err", err)
		}
		for _, rec := range records {
			// A reported conversation is the run's harness's, whatever its
			// record says.
			if rec.ChatID == r.ChatID && !slices.Contains(reported, rec.ID) {
				harnessOf[rec.ID] = rec.Harness
			}
		}
	}
	var chat runChat
	for id := range harnessOf {
		chat.ids = append(chat.ids, id)
	}
	slices.Sort(chat.ids)
	found := false
	for _, id := range chat.ids {
		paths, err := p.transcriptsOf(harnessOf[id], id)
		if err != nil {
			return runChat{}, err
		}
		if slices.Contains(reported, id) {
			found = found || len(paths) > 0
			chat.gone = chat.gone || len(paths) == 0
		}
		switch harnessOf[id] {
		case string(harness.Claude):
			chat.claude = append(chat.claude, paths...)
		case string(harness.Codex):
			chat.codex = append(chat.codex, paths...)
		}
	}
	// The chat's other conversations cannot date a run whose own are gone.
	if len(reported) > 0 && !found {
		chat.claude, chat.codex = nil, nil
	}
	return chat, nil
}

func (p *Pass) transcriptsOf(name, id string) ([]string, error) {
	switch name {
	case string(harness.Claude):
		dir, err := harness.ClaudeProjectsDirIn(p.cfg.Env)
		if err != nil {
			return nil, err
		}
		return transcript.FindByIDIn(dir, id)
	case string(harness.Codex):
		home, err := p.cfg.CodexHome()
		if err != nil {
			return nil, err
		}
		path, _, ok, err := codexsession.RolloutByID(home, id)
		if err != nil || !ok {
			return nil, err
		}
		return []string{path}, nil
	}
	return nil, nil
}
