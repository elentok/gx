package closedchats

import (
	"log/slog"
	"strings"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/sessions/chattext"
)

// find reports whether a chat matches query, which is lower-cased: by its title,
// or else by a message of its conversations, whose matching line it returns.
func find(files chattext.FileIndex, query, title string, held []conversations.Record, log *slog.Logger) (line string, ok bool) {
	if strings.Contains(strings.ToLower(title), query) {
		return "", true
	}
	for _, r := range held {
		path := files.Path(r.Harness, r.ID)
		if path == "" {
			continue
		}
		texts, err := chattext.ReadWritten(r.Harness, path)
		if err != nil {
			log.Warn("search conversation", "path", path, "err", err)
			continue
		}
		if line, ok := chattext.MatchingLine(texts, query); ok {
			return line, true
		}
	}
	return "", false
}
